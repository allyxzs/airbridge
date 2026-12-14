// Package api wires every module into the HTTP surface of a node.
package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/auth"
	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/security"
	"github.com/allyxzs/airbridge/backend/internal/services"
	"github.com/allyxzs/airbridge/backend/internal/storage"
	syncengine "github.com/allyxzs/airbridge/backend/internal/sync"
)

// Version is the node software version.
const Version = "10.0.0"

// Handler builds the full route table with security headers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public health endpoints.
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /metrics", s.metrics)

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
	mux.Handle("POST /api/v1/blobs", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator, auth.RoleModerator, auth.RoleUser)(s.rateLimited(http.HandlerFunc(s.uploadBlob)))))
	mux.Handle("GET /api/v1/blobs/{sha256}", authed(http.HandlerFunc(s.downloadBlob)))
	mux.Handle("GET /api/v1/library", authed(http.HandlerFunc(s.libraryList)))
	mux.Handle("POST /api/v1/library", authed(s.Auth.Require(auth.RoleAdmin, auth.RoleOperator, auth.RoleModerator, auth.RoleUser)(http.HandlerFunc(s.libraryAdd))))
	mux.Handle("POST /api/v1/library/{id}/favorite", authed(http.HandlerFunc(s.libraryFavorite)))
	mux.Handle("GET /api/v1/sync", authed(http.HandlerFunc(s.syncList)))
	mux.Handle("POST /api/v1/sync", authed(http.HandlerFunc(s.syncEnqueue)))
	mux.Handle("POST /api/v1/sync/{id}/cancel", authed(http.HandlerFunc(s.syncCancel)))
	mux.Handle("GET /api/v1/sync/history", authed(http.HandlerFunc(s.syncHistory)))
	mux.Handle("GET /api/v1/peer-catalog", authed(http.HandlerFunc(s.peerCatalog)))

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
	self := s.Peers.Self()
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": Version, "node_id": self.ID, "name": self.Name, "pubkey": self.PubKeyHex()})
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

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Auth.SetupStatus(r.Context())
	if err != nil {
		writeErr(w, 500, "database unavailable")
		return
	}
	writeJSON(w, 200, map[string]bool{"setup_required": needed})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, err := s.Auth.Setup(r.Context(), in.Username, in.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, auth.ErrAlreadySetup) {
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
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
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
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
	writeJSON(w, 200, map[string]any{"user": auth.From(r), "node": map[string]string{"id": s.Peers.Self().ID, "name": s.Peers.Self().Name, "version": Version, "pubkey": s.Peers.Self().PubKeyHex()}})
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
	var in struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Address string `json:"address"`
		PubKey  string `json:"pubkey"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Name == "" || in.Address == "" || len(in.PubKey) != 64 || len(in.ID) != 32 {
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
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ID == "" {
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
	blob, err := s.Store.PutOwned(r.Body, r.Header.Get("Content-Type"), auth.From(r).Username)
	if err != nil {
		status := 500
		var maxBytesErr *http.MaxBytesError
		if errors.Is(err, storage.ErrTooLarge) || errors.As(err, &maxBytesErr) {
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

func validSHA256(sha string) bool {
	if len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

// blobVisibleTo reports whether user may read a blob: community/public
// library material is readable by any signed-in user; private or
// unregistered material only by its owner or an admin.
func (s *Server) blobVisibleTo(ctx context.Context, sha string, u auth.User) bool {
	if u.Role == auth.RoleAdmin {
		return true
	}
	blob, err := s.Store.Get(sha)
	if err != nil {
		return false
	}
	if blob.OwnerID != "" && blob.OwnerID == u.Username {
		return true
	}
	var shared int
	_ = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM library_items WHERE blob_sha256=? AND visibility IN ('public','community') AND status='published'`, sha).Scan(&shared)
	if shared > 0 {
		return true
	}
	// Legacy unowned blobs with no private registration stay readable.
	if blob.OwnerID == "" {
		var priv int
		_ = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM library_items WHERE blob_sha256=? AND visibility='private'`, sha).Scan(&priv)
		return priv == 0
	}
	return false
}

func (s *Server) downloadBlob(w http.ResponseWriter, r *http.Request) {
	sha := strings.ToLower(r.PathValue("sha256"))
	if !validSHA256(sha) {
		writeErr(w, 400, "invalid hash")
		return
	}
	if !s.blobVisibleTo(r.Context(), sha, auth.From(r)) {
		http.NotFound(w, r)
		return
	}
	f, mimeType, _, err := s.Store.OpenPath(sha)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s.Store.Touch(sha)
	blob, _ := s.Store.Get(sha)
	modTime, _ := time.Parse(time.RFC3339, blob.CreatedAt)
	w.Header().Set("Content-Type", storage.SanitizeMime(mimeType))
	w.Header().Set("Content-Disposition", "attachment; filename=\""+sha+"\"")
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, sha, modTime, f)
}

// --- library ---

func (s *Server) libraryList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		q = q[:200]
	}
	// Escape LIKE wildcards so searching "100%" does not match "1000".
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	pattern := "%" + esc + "%"
	u := auth.From(r)
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id,title,COALESCE(description,''),COALESCE(category,''),COALESCE(tags,''),COALESCE(version,'1'),available_offline,blob_sha256,COALESCE(visibility,'community'),COALESCE(owner_id,'')
		FROM library_items WHERE status='published'
		AND (title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\' OR tags LIKE ? ESCAPE '\')
		AND (visibility<>'private' OR owner_id=? OR ?='admin')
		ORDER BY created_at DESC LIMIT 500`, pattern, pattern, pattern, u.Username, u.Role)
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
		items = append(items, map[string]any{"id": id, "title": title, "description": desc, "category": cat, "tags": tags, "version": ver, "available_offline": off == 1, "sha256": sha, "visibility": vis, "owner": owner})
	}
	if err := rows.Err(); err != nil {
		writeErr(w, 500, "database error")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) libraryAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title       string `json:"title"`
		BlobSHA256  string `json:"blob_sha256"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Tags        string `json:"tags"`
		Visibility  string `json:"visibility"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	in.BlobSHA256 = strings.ToLower(strings.TrimSpace(in.BlobSHA256))
	if in.Title == "" || len(in.Title) > 300 || len(in.Description) > 4000 || len(in.Category) > 64 || len(in.Tags) > 500 || !validSHA256(in.BlobSHA256) {
		writeErr(w, 400, "title (<=300) and 64-char hex blob sha256 are required")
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
	blob, err := s.Store.Get(in.BlobSHA256)
	if err != nil {
		writeErr(w, 404, "blob not found; upload content first")
		return
	}
	u := auth.From(r)
	// Registering the same material twice returns the existing entry.
	var existingID string
	if err := s.DB.QueryRowContext(r.Context(), `SELECT id FROM library_items WHERE blob_sha256=? AND owner_id=? AND visibility=? AND status='published' LIMIT 1`,
		in.BlobSHA256, u.Username, vis).Scan(&existingID); err == nil {
		writeJSON(w, 200, map[string]string{"id": existingID, "sha256": in.BlobSHA256})
		return
	}
	if !s.blobVisibleTo(r.Context(), in.BlobSHA256, u) {
		writeErr(w, 403, "this material belongs to another user")
		return
	}
	_ = blob
	id := network.NewNonce()
	if _, err := s.DB.ExecContext(r.Context(), `INSERT INTO library_items(id,blob_sha256,title,description,category,tags,visibility,owner_id,created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, in.BlobSHA256, in.Title, in.Description, in.Category, in.Tags, vis, u.Username, database.Now()); err != nil {
		writeErr(w, 500, "could not register material")
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "sha256": in.BlobSHA256})
}

func (s *Server) libraryFavorite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	u := auth.From(r)
	var vis, owner string
	err := s.DB.QueryRowContext(r.Context(), `SELECT COALESCE(visibility,'community'),COALESCE(owner_id,'') FROM library_items WHERE id=? AND status='published'`, id).Scan(&vis, &owner)
	if err != nil || (vis == "private" && owner != u.Username && u.Role != auth.RoleAdmin) {
		writeErr(w, 404, "material not found")
		return
	}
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
	if !decode(w, r, &in) {
		return
	}
	if in.Kind != syncengine.KindFetch && in.Kind != syncengine.KindReplicate {
		writeErr(w, 400, "kind must be fetch or replicate")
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
		if json.Unmarshal(in.Payload, &fp) != nil || !validSHA256(strings.ToLower(fp.SHA256)) || fp.PeerID == "" {
			writeErr(w, 400, "fetch requires peer_id and 64-char sha256")
			return
		}
	}
	id, err := s.Sync.Enqueue(r.Context(), in.Kind, payload, in.Priority)
	if err != nil {
		writeErr(w, 400, err.Error())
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

// peerCatalog lists material authorized peers advertised in their hello
// catalogs, so the UI can offer one-tap fetch operations.
func (s *Server) peerCatalog(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT c.peer_id,COALESCE(n.name,''),c.sha256,c.size,c.seen_at,
		EXISTS(SELECT 1 FROM blobs b WHERE b.sha256=c.sha256)
		FROM peer_catalog c LEFT JOIN nodes n ON n.id=c.peer_id
		ORDER BY c.seen_at DESC LIMIT 500`)
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	defer rows.Close()
	entries := []map[string]any{}
	for rows.Next() {
		var peerID, peerName, sha, seen string
		var size int64
		var have int
		if err := rows.Scan(&peerID, &peerName, &sha, &size, &seen, &have); err != nil {
			writeErr(w, 500, "database error")
			return
		}
		entries = append(entries, map[string]any{"peer_id": peerID, "peer_name": peerName, "sha256": sha, "size": size, "seen_at": seen, "stored_locally": have == 1})
	}
	writeJSON(w, 200, map[string]any{"entries": entries})
}

// --- community services ---

func (s *Server) messagesList(w http.ResponseWriter, r *http.Request) {
	channel := strings.ToLower(r.PathValue("channel"))
	if !services.ValidChannel(channel) {
		writeErr(w, 400, "invalid channel")
		return
	}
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
	var in struct {
		Channel string `json:"channel"`
		Body    string `json:"body"`
	}
	if !decode(w, r, &in) {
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
	var in struct {
		Hidden bool `json:"hidden"`
	}
	if !decode(w, r, &in) {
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
	if !decode(w, r, &in) {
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
	if !decode(w, r, &in) {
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
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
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
	if errors.Is(err, services.ErrNotFound) {
		writeErr(w, 404, "queue not found")
		return
	}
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
	s.serveWebSocket(w, r)
}

// --- peer endpoints ---

func (s *Server) peerHello(w http.ResponseWriter, r *http.Request) {
	if !s.Peers.AllowInbound() {
		writeErr(w, 429, "peer limit reached")
		return
	}
	defer s.Peers.ReleaseInbound()
	var in network.HelloRequest
	if !decode(w, r, &in) {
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
	if !strings.EqualFold(known.PubKey, in.PubKey) {
		writeErr(w, 401, "pubkey does not match registered peer")
		return
	}
	reply := s.Peers.Self().SignEnvelope(in.Nonce)
	s.Peers.MarkSeen(in.NodeID, "", "online", 0)
	writeJSON(w, 200, network.HelloResponse{Envelope: reply, Version: Version, Catalog: s.catalogSnapshot(r.Context())})
}

func (s *Server) catalogSnapshot(ctx context.Context) []network.CatalogEntry {
	// Only material published to the community is advertised to peers;
	// private or unregistered blobs never leave this node.
	rows, err := s.DB.QueryContext(ctx, `SELECT b.sha256,b.size FROM blobs b
		WHERE EXISTS (SELECT 1 FROM library_items li WHERE li.blob_sha256=b.sha256
			AND li.visibility IN ('public','community') AND li.status='published')
		ORDER BY b.last_accessed DESC LIMIT 1000`)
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

// peerReplay remembers recently used peer-download nonces.
var peerReplay = struct {
	sync.Mutex
	seen map[string]time.Time
}{seen: map[string]time.Time{}}

func peerNonceFresh(nodeID, nonce string) bool {
	peerReplay.Lock()
	defer peerReplay.Unlock()
	now := time.Now()
	for k, at := range peerReplay.seen {
		if now.Sub(at) > 10*time.Minute {
			delete(peerReplay.seen, k)
		}
	}
	key := nodeID + "|" + nonce
	if _, ok := peerReplay.seen[key]; ok {
		return false
	}
	peerReplay.seen[key] = now
	return true
}

// peerBlob serves community material to an authorized peer that proves its
// identity with an Ed25519 signature over the request (node, nonce and
// timestamp headers; replays are rejected).
func (s *Server) peerBlob(w http.ResponseWriter, r *http.Request) {
	sha := strings.ToLower(r.PathValue("sha256"))
	if !validSHA256(sha) {
		writeErr(w, 400, "invalid hash")
		return
	}
	nodeID := strings.ToLower(r.Header.Get("X-AirBridge-Node"))
	nonce := r.Header.Get("X-AirBridge-Nonce")
	tsRaw := r.Header.Get("X-AirBridge-Timestamp")
	sig := r.Header.Get("X-AirBridge-Signature")
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if nodeID == "" || nonce == "" || sig == "" || err != nil {
		writeErr(w, 401, "signed peer request required")
		return
	}
	if delta := time.Now().Unix() - ts; delta > 300 || delta < -300 {
		writeErr(w, 401, "peer request timestamp out of range")
		return
	}
	peers, err := s.Peers.List(r.Context())
	if err != nil {
		writeErr(w, 500, "database error")
		return
	}
	var known *network.Peer
	for i := range peers {
		if peers[i].ID == nodeID {
			known = &peers[i]
		}
	}
	if known == nil || !known.Approved {
		writeErr(w, 401, "peer not authorized")
		return
	}
	if !network.Verify(known.PubKey, []byte(network.BlobRequestMessage(sha, nonce, tsRaw)), sig) {
		writeErr(w, 401, "signature verification failed")
		return
	}
	if !peerNonceFresh(nodeID, nonce) {
		writeErr(w, 401, "replayed peer request")
		return
	}
	// Only community/public material is shared with peers.
	var shared int
	_ = s.DB.QueryRowContext(r.Context(), `SELECT count(*) FROM library_items WHERE blob_sha256=? AND visibility IN ('public','community') AND status='published'`, sha).Scan(&shared)
	if shared == 0 {
		http.NotFound(w, r)
		return
	}
	f, mimeType, _, err := s.Store.OpenPath(sha)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	s.Store.Touch(sha)
	blob, _ := s.Store.Get(sha)
	modTime, _ := time.Parse(time.RFC3339, blob.CreatedAt)
	w.Header().Set("Content-Type", storage.SanitizeMime(mimeType))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, sha, modTime, f)
}

// --- helpers ---

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, 413, "request body too large")
		} else {
			writeErr(w, 400, "invalid JSON body")
		}
		return false
	}
	if dec.More() {
		writeErr(w, 400, "invalid JSON body")
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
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
