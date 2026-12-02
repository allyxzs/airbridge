// Package api wires every module into the HTTP surface of a node.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/auth"
	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/security"
	"github.com/allyxzs/airbridge/backend/internal/services"
	"github.com/allyxzs/airbridge/backend/internal/storage"
	syncengine "github.com/allyxzs/airbridge/backend/internal/sync"
	"github.com/gorilla/websocket"
)

// Version is the node software version.
const Version = "4.0.0"

// Handler builds the full route table with security headers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public health endpoints.
	mux.HandleFunc("/healthz", s.health)
	mux.HandleFunc("/readyz", s.ready)
	mux.HandleFunc("/metrics", s.metrics)

	// Auth.
	mux.HandleFunc("GET /api/v1/auth/status", s.setupStatus)
	mux.HandleFunc("POST /api/v1/auth/setup", s.setup)
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.Handle("POST /api/v1/auth/logout", s.Auth.Middleware(http.HandlerFunc(s.logout)))

	// Authenticated application API.
	authed := s.Auth.Middleware
	mux.Handle("GET /api/v1/me", authed(http.HandlerFunc(s.me)))
	mux.Handle("GET /api/v1/nodes", authed(http.HandlerFunc(s.listNodes)))
	mux.Handle("POST /api/v1/nodes", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator)(http.HandlerFunc(s.addNode))))
	mux.Handle("POST /api/v1/nodes/approve", authed(s.Auth.Require(auth.RoleAdmin)(http.HandlerFunc(s.approveNode))))
	mux.Handle("POST /api/v1/blobs", authed(s.rateLimited(http.HandlerFunc(s.uploadBlob))))
	mux.Handle("GET /api/v1/blobs/{sha256}", authed(http.HandlerFunc(s.downloadBlob)))
	mux.Handle("GET /api/v1/library", authed(http.HandlerFunc(s.libraryList)))
	mux.Handle("POST /api/v1/library", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator, auth.RoleModerator, auth.RoleUser)(http.HandlerFunc(s.libraryAdd))))
	mux.Handle("POST /api/v1/library/{id}/favorite", authed(http.HandlerFunc(s.libraryFavorite)))
	mux.Handle("GET /api/v1/sync", authed(http.HandlerFunc(s.syncList)))
	mux.Handle("POST /api/v1/sync", authed(http.HandlerFunc(s.syncEnqueue)))
	mux.Handle("POST /api/v1/sync/{id}/cancel", authed(http.HandlerFunc(s.syncCancel)))
	mux.Handle("GET /api/v1/sync/history", authed(http.HandlerFunc(s.syncHistory)))

	// Community services.
	mux.Handle("GET /api/v1/messages/{channel}", authed(http.HandlerFunc(s.messagesList)))
	mux.Handle("POST /api/v1/messages", authed(http.HandlerFunc(s.messagePost)))
	mux.Handle("POST /api/v1/messages/{id}/hide", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleModerator)(http.HandlerFunc(s.messageHide))))
	mux.Handle("GET /api/v1/announcements", authed(http.HandlerFunc(s.announcementsList)))
	mux.Handle("POST /api/v1/announcements", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleModerator)(http.HandlerFunc(s.announcementPost))))
	mux.Handle("GET /api/v1/services", authed(http.HandlerFunc(s.servicesList)))
	mux.Handle("POST /api/v1/services", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator)(http.HandlerFunc(s.serviceAdd))))
	mux.Handle("GET /api/v1/queues", authed(http.HandlerFunc(s.queuesList)))
	mux.Handle("POST /api/v1/queues", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator)(http.HandlerFunc(s.queueCreate))))
	mux.Handle("POST /api/v1/queues/{id}/tickets", authed(http.HandlerFunc(s.ticketIssue)))
	mux.Handle("POST /api/v1/queues/{id}/call", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator)(http.HandlerFunc(s.ticketCall))))
	mux.Handle("GET /api/v1/queues/{id}/tickets", authed(http.HandlerFunc(s.ticketsList)))

	// WebSocket event stream.
	mux.Handle("GET /api/v1/ws", authed(http.HandlerFunc(s.ws)))

	// Peer-to-peer endpoints (authenticated via Ed25519 signed envelopes).
	mux.HandleFunc("POST /api/peer/hello", s.peerHello)
	mux.HandleFunc("GET /peer/blobs/{sha256}", s.peerBlob)

	return security.Middleware(s.Cfg.CORSOriginsList(), s.logRequests(mux))
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.Log.Info("request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) rateLimited(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.limiter.Allow(security.ClientIP(r), 1) {
			writeErr(w, http.StatusTooManyRequests, "rate limited")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- health & metrics ---

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": Version, "node_id": s.Peers.Self().ID})
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
	if err := s.DB.Ping(); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready", "uptime_s": int(time.Since(s.started).Seconds())})
}

func (s *Server) metrics(w http.ResponseWriter, _ *http.Request) {
	var nodes, blobs, pending, messages int
	_ = s.DB.QueryRow("SELECT count(*) FROM nodes WHERE status='online'").Scan(&nodes)
	_ = s.DB.QueryRow("SELECT count(*) FROM blobs").Scan(&blobs)
	_ = s.DB.QueryRow("SELECT count(*) FROM sync_operations WHERE status IN ('PENDING','RETRYING','CONNECTING','TRANSFERRING')").Scan(&pending)
	_ = s.DB.QueryRow("SELECT count(*) FROM messages").Scan(&messages)
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "airbridge_info{version=%q,node_id=%q} 1\nairbridge_nodes_online %d\nairbridge_blobs_total %d\nairbridge_sync_active %d\nairbridge_messages_total %d\nairbridge_uptime_seconds %d\n",
		Version, s.Peers.Self().ID, nodes, blobs, pending, messages, int(time.Since(s.started).Seconds()))
}

// --- auth handlers ---

func (s *Server) setupStatus(w http.ResponseWriter, _ *http.Request) {
	needed, err := s.Auth.SetupStatus(r.Context())
	if err != nil {
		writeErr(w, 500, "database unavailable")
		return
	}
	writeJSON(w, 200, map[string]bool{"setup_required": needed})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if !decode(r, &in) {
		return
	}
	u, err := s.Auth.Setup(r.Context(), in.Username, in.Password)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.Log.Info("first administrator created", "username", u.Username)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.loginLimiter.Allow(security.ClientIP(r), 1) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts; wait before retrying")
		return
	}
	var in struct{ Username, Password string }
	if !decode(r, &in) {
		return
	}
	token, u, err := s.Auth.Login(r.Context(), in.Username, in.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	http.SetCookie(w, auth.SessionCookie(token, s.Cfg.SessionTTL, r.TLS != nil))
	writeJSON(w, 200, map[string]any{"user": u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("airbridge_session"); err == nil {
		_ = s.Auth.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, auth.ClearSessionCookie())
	writeJSON(w, 200, map[string]string{"status": "signed_out"})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"user": auth.From(r), "node": map[string]string{"id": s.Peers.Self().ID, "name": s.Peers.Self().Name, "version": Version}})
}

// --- nodes ---

func (s *Server) listNodes(w http.ResponseWriter, r *http.Request) {
	peers, err := s.Peers.List(r.Context())
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"nodes": peers})
}

func (s *Server) addNode(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Name, Address, PubKey string }
	if !decode(r, &in) || in.Name == "" || in.Address == "" || len(in.PubKey) != 64 || len(in.ID) != 32 {
		writeErr(w, 400, "id (32 hex), name, address and pubkey (64 hex) are required")
		return
	}
	if err := s.Peers.Upsert(r.Context(), in.ID, in.Name, in.Address, in.PubKey); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.Auth.Audit(auth.From(r).ID, "node.register", in.Name, in.Address)
	writeJSON(w, 201, map[string]string{"status": "authorized"})
}

func (s *Server) approveNode(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if !decode(r, &in) || in.ID == "" {
		writeErr(w, 400, "id is required")
		return
	}
	if err := s.Peers.Approve(r.Context(), in.ID); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "approved"})
}

// --- blobs ---

func (s *Server) uploadBlob(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.Cfg.MaxUploadBytes)
	blob, err := s.Store.Put(r.Body, r.Header.Get("Content-Type"))
	if err != nil {
		status := 500
		if errors.Is(err, storage.ErrTooLarge) {
			status = 413
		} else if errors.Is(err, storage.ErrQuotaFull) {
			status = 507
		}
		writeErr(w, status, err.Error())
		return
	}
	s.hub.broadcast(map[string]any{"type": "blob.stored", "sha256": blob.SHA256, "size": blob.Size})
	writeJSON(w, 201, map[string]any{"sha256": blob.SHA256, "size": blob.Size, "mime": blob.Mime})
}

func (s *Server) downloadBlob(w http.ResponseWriter, r *http.Request) {
	sha := r.PathValue("sha256")
	if len(sha) != 64 {
		writeErr(w, 400, "invalid hash")
		return
	}
	f, mime, _, err := s.Store.OpenPath(sha)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s.Store.Touch(sha)
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, sha, time.Now(), f)
}

// --- library ---

func (s *Server) libraryList(w http.ResponseWriter, r *http.Request) {
	q := strings.ReplaceAll(r.URL.Query().Get("q"), "%", "")
	pattern := "%" + q + "%"
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id,title,COALESCE(description,''),COALESCE(category,''),COALESCE(tags,''),COALESCE(version,'1'),available_offline,blob_sha256,COALESCE(visibility,'community'),COALESCE(owner_id,'') FROM library_items WHERE status='published' AND (title LIKE ? OR description LIKE ? OR tags LIKE ?) ORDER BY created_at DESC LIMIT 500`, pattern, pattern, pattern)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, title, desc, cat, tags, ver, sha, vis, owner string
		var off int
		if err := rows.Scan(&id, &title, &desc, &cat, &tags, &ver, &off, &sha, &vis, &owner); err != nil {
			writeErr(w, 500, "database error")
			return
		}
		// Resource-level authorization: private items only for their owner or admins.
		if vis == "private" {
			u := auth.From(r)
			if u.Role != auth.RoleAdmin && u.Username != owner {
				continue
			}
		}
		items = append(items, map[string]any{"id": id, "title": title, "description": desc, "category": cat, "tags": tags, "version": ver, "available_offline": off == 1, "sha256": sha, "visibility": vis})
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) libraryAdd(w http.ResponseWriter, r *http.Request) {
	var in struct{ Title, BlobSHA256, Description, Category, Tags, Visibility string }
	if !decode(r, &in) || in.Title == "" || len(in.BlobSHA256) != 64 {
		writeErr(w, 400, "title and 64-char blob sha256 are required")
		return
	}
	vis := in.Visibility
	if vis == "" {
		vis = "community"
	}
	if vis != "public" && vis != "community" && vis != "private" {
		writeErr(w, 400, "visibility must be public, community or private")
		return
	}
	var exists int
	if err := s.DB.QueryRowContext(r.Context(), "SELECT count(*) FROM blobs WHERE sha256=?", in.BlobSHA256).Scan(&exists); err != nil || exists == 0 {
		writeErr(w, 404, "blob not found; upload content first")
		return
	}
	u := auth.From(r)
	id := network.NewNonce()
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO library_items(id,blob_sha256,title,description,category,tags,visibility,owner_id,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, in.BlobSHA256, in.Title, in.Description, in.Category, in.Tags, vis, u.Username, database.Now()); err != nil {
		writeErr(w, 500, "could not register material")
		return
	}
	ownerCache.set(id, u.Username)
	writeJSON(w, 201, map[string]string{"id": id, "sha256": in.BlobSHA256})
}

func (s *Server) libraryFavorite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := auth.From(r)
	if _, err := s.DB.ExecContext(r.Context(), `INSERT OR IGNORE INTO favorites(user_id,item_id,created_at) VALUES(?,?,?)`, u.ID, id, database.Now()); err != nil {
		writeErr(w, 500, "could not add favorite")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "favorited"})
}

// --- sync ---

func (s *Server) syncList(w http.ResponseWriter, r *http.Request) {
	ops, err := s.Sync.List(r.Context())
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"operations": ops})
}

func (s *Server) syncEnqueue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind     string          `json:"kind"`
		Payload  json.RawMessage `json:"payload"`
		Priority int             `json:"priority"`
	}
	if !decode(r, &in) || in.Kind == "" {
		writeErr(w, 400, "kind and payload are required")
		return
	}
	var payload any
	if err := json.Unmarshal(in.Payload, &payload); err != nil {
		writeErr(w, 400, "payload must be valid JSON")
		return
	}
	// fetch operations require an authorized peer and a plausible hash.
	if in.Kind == syncengine.KindFetch {
		var fp struct {
			PeerID string `json:"peer_id"`
			SHA256 string `json:"sha256"`
		}
		if json.Unmarshal(in.Payload, &fp) != nil || len(fp.SHA256) != 64 || fp.PeerID == "" {
			writeErr(w, 400, "fetch requires peer_id and 64-char sha256")
			return
		}
	}
	id, err := s.Sync.Enqueue(r.Context(), in.Kind, payload, in.Priority)
	if err != nil {
		writeErr(w, 500, "queue unavailable")
		return
	}
	s.hub.broadcast(map[string]any{"type": "sync.queued", "id": id})
	writeJSON(w, 202, map[string]string{"id": id, "status": syncengine.StatePending})
}

func (s *Server) syncCancel(w http.ResponseWriter, r *http.Request) {
	if err := s.Sync.Cancel(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "cancelled"})
}

func (s *Server) syncHistory(w http.ResponseWriter, r *http.Request) {
	h, err := s.Sync.History(r.Context(), 100)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"history": h})
}

// --- community services ---

func (s *Server) messagesList(w http.ResponseWriter, r *http.Request) {
	channel := r.PathValue("channel")
	u := auth.From(r)
	includeHidden := auth.HasRole(u, auth.RoleAdmin, auth.RoleModerator)
	msgs, err := services.Messages(r.Context(), s.DB, channel, includeHidden, 200)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"messages": msgs})
}

func (s *Server) messagePost(w http.ResponseWriter, r *http.Request) {
	var in struct{ Channel, Body string }
	if !decode(r, &in) {
		return
	}
	m, err := services.PostMessage(r.Context(), s.DB, in.Channel, auth.From(r).Username, in.Body)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.hub.broadcast(map[string]any{"type": "message.new", "channel": m.Channel, "id": m.ID})
	writeJSON(w, 201, m)
}

func (s *Server) messageHide(w http.ResponseWriter, r *http.Request) {
	var in struct{ Hidden bool }
	if !decode(r, &in) {
		return
	}
	if err := services.SetMessageHidden(r.Context(), s.DB, r.PathValue("id"), in.Hidden); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	s.Auth.Audit(auth.From(r).ID, "message.moderate", r.PathValue("id"), "")
	writeJSON(w, 200, map[string]string{"status": "updated"})
}

func (s *Server) announcementsList(w http.ResponseWriter, r *http.Request) {
	list, err := services.Announcements(r.Context(), s.DB, 100)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"announcements": list})
}

func (s *Server) announcementPost(w http.ResponseWriter, r *http.Request) {
	var in services.Announcement
	if !decode(r, &in) {
		return
	}
	in.CreatedBy = auth.From(r).Username
	a, err := services.PublishAnnouncement(r.Context(), s.DB, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.hub.broadcast(map[string]any{"type": "announcement.new", "id": a.ID})
	writeJSON(w, 201, a)
}

func (s *Server) servicesList(w http.ResponseWriter, r *http.Request) {
	list, err := services.Services(r.Context(), s.DB, r.URL.Query().Get("category"))
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"services": list})
}

func (s *Server) serviceAdd(w http.ResponseWriter, r *http.Request) {
	var in services.DirectoryEntry
	if !decode(r, &in) {
		return
	}
	in.NodeID = s.Peers.Self().ID
	e, err := services.UpsertService(r.Context(), s.DB, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, e)
}

func (s *Server) queuesList(w http.ResponseWriter, r *http.Request) {
	qs, err := services.Queues(r.Context(), s.DB)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"queues": qs})
}

func (s *Server) queueCreate(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !decode(r, &in) {
		return
	}
	q, err := services.CreateQueue(r.Context(), s.DB, in.Name)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 201, q)
}

func (s *Server) ticketIssue(w http.ResponseWriter, r *http.Request) {
	t, err := services.IssueTicket(r.Context(), s.DB, r.PathValue("id"), auth.From(r).Username)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.hub.broadcast(map[string]any{"type": "queue.updated", "queue_id": t.QueueID})
	writeJSON(w, 201, t)
}

func (s *Server) ticketCall(w http.ResponseWriter, r *http.Request) {
	t, err := services.CallTicket(r.Context(), s.DB, r.PathValue("id"))
	if errors.Is(err, services.ErrNotFound) {
		writeErr(w, 404, "no waiting tickets")
		return
	}
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	s.hub.broadcast(map[string]any{"type": "queue.updated", "queue_id": t.QueueID})
	writeJSON(w, 200, t)
}

func (s *Server) ticketsList(w http.ResponseWriter, r *http.Request) {
	ts, err := services.Tickets(r.Context(), s.DB, r.PathValue("id"))
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"tickets": ts})
}

// --- websocket ---

func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	allowed := false
	for _, o := range s.Cfg.CORSOriginsList() {
		if r.Header.Get("Origin") == o {
			allowed = true
		}
	}
	if r.Header.Get("Origin") != "" && !allowed {
		writeErr(w, 403, "origin not allowed")
		return
	}
	up := websocket.Upgrader{CheckOrigin: func(req *http.Request) bool {
		if req.Header.Get("Origin") == "" {
			return true
		}
		for _, o := range s.Cfg.CORSOriginsList() {
			if req.Header.Get("Origin") == o {
				return true
			}
		}
		return false
	}}
	c, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.hub.add(c)
	defer func() { s.hub.remove(c); _ = c.Close() }()
	c.SetReadLimit(4096)
	_ = c.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.SetPongHandler(func(string) error { _ = c.SetReadDeadline(time.Now().Add(60 * time.Second)); return nil })
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

// --- peer endpoints ---

func (s *Server) peerHello(w http.ResponseWriter, r *http.Request) {
	if !s.Peers.AllowInbound() {
		writeErr(w, 429, "peer limit reached")
		return
	}
	defer s.Peers.ReleaseInbound()
	var in network.HelloRequest
	if !decode(r, &in) {
		return
	}
	// The peer must be registered and approved; the envelope pubkey must match.
	peers, err := s.Peers.List(r.Context())
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	var known *network.Peer
	for i := range peers {
		if peers[i].ID == in.NodeID {
			known = &peers[i]
		}
	}
	if known == nil || !known.Approved {
		writeErr(w, 401, "peer not authorized")
		return
	}
	if !network.VerifyEnvelope(in.Envelope, in.Nonce) {
		writeErr(w, 401, "signature verification failed")
		return
	}
	if known.PubKey != "" && known.PubKey != in.PubKey {
		writeErr(w, 401, "pubkey does not match registered peer")
		return
	}
	reply := s.Peers.Self().SignEnvelope(in.Nonce)
	catalog := []network.CatalogEntry{}
	s.Peers.MarkSeen(in.NodeID, in.PubKey, "online", 0)
	writeJSON(w, 200, network.HelloResponse{Envelope: reply, Version: Version, Catalog: catalog})
}

func (s *Server) catalogSnapshot(ctx context.Context) []network.CatalogEntry {
	rows, err := s.DB.QueryContext(ctx, `SELECT sha256,size FROM blobs ORDER BY last_accessed DESC LIMIT 1000`)
	if err != nil {
		return []network.CatalogEntry{}
	}
	defer rows.Close()
	out := []network.CatalogEntry{}
	for rows.Next() {
		var e network.CatalogEntry
		if rows.Scan(&e.SHA256, &e.Size) == nil {
			out = append(out, e)
		}
	}
	return out
}

func (s *Server) peerBlob(w http.ResponseWriter, r *http.Request) {
    writeErr(w, http.StatusServiceUnavailable, "Peer downloads temporarily disabled pending security review")
}

// --- helpers ---

func decode(r *http.Request, v any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if dec.Decode(v) != nil {
		writeErr(w, 400, "invalid JSON body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
