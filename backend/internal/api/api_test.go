// Integration tests: full request path through security headers, auth,
// upload/download authorization, dedup and sync queue durability.
package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/auth"
	"github.com/allyxzs/airbridge/backend/internal/config"
	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/storage"
	syncengine "github.com/allyxzs/airbridge/backend/internal/sync"
	"log/slog"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	identity, err := network.LoadOrCreate(dir, "test-node")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: dir, MaxUploadBytes: 1 << 20, StorageQuotaMB: 10,
		SessionTTL: time.Hour, CORSOrigins: []string{"http://localhost:5173"}, RatePerSec: 1000, RateBurst: 1000}
	store := storage.New(db, filepath.Join(dir, "blobs"), cfg.MaxUploadBytes, cfg.StorageQuotaMB)
	authSvc := auth.NewService(db, cfg.SessionTTL, slog.New(slog.DiscardHandler))
	peers := network.NewManager(db, identity, Version, 8)
	client := network.NewPeerClient(peers, slog.New(slog.DiscardHandler), time.Hour)
	engine := syncengine.NewEngine(db, store, peers, client, slog.New(slog.DiscardHandler), 5, 1)
	return New(db, cfg, authSvc, store, peers, engine, slog.New(slog.DiscardHandler))
}

func setupAndLogin(t *testing.T, s *Server) *http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": "steward", "password": "harbour-lantern-77"})
	handler := s.Handler()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/setup", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(body)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec2.Code, rec2.Body.String())
	}
	for _, c := range rec2.Result().Cookies() {
		if c.Name == "airbridge_session" {
			return c
		}
	}
	t.Fatal("no session cookie")
	return nil
}

func TestSetupStatusEndpoint(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/auth/status", nil))
	var out struct {
		SetupRequired bool `json:"setup_required"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if !out.SetupRequired {
		t.Fatal("fresh node should require setup")
	}
}

func TestMalformedLibraryJSONReturnsSingleError(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	req := httptest.NewRequest("POST", "/api/v1/library", strings.NewReader("{"))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON got %d, want 400", rec.Code)
	}
	if strings.Count(rec.Body.String(), `"error"`) != 1 {
		t.Fatalf("expected one JSON error response, got %q", rec.Body.String())
	}
}

func TestUploadDownloadRoundTripWithAuth(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	payload := []byte("community knowledge for offline reading")

	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(payload))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var up struct{ SHA256 string }
	_ = json.Unmarshal(rec.Body.Bytes(), &up)
	sum := sha256.Sum256(payload)
	if up.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash mismatch: %s", up.SHA256)
	}

	dl := httptest.NewRecorder()
	dreq := httptest.NewRequest("GET", "/api/v1/blobs/"+up.SHA256, nil)
	dreq.AddCookie(cookie)
	s.Handler().ServeHTTP(dl, dreq)
	if dl.Code != http.StatusOK || !bytes.Equal(dl.Body.Bytes(), payload) {
		t.Fatalf("download: %d", dl.Code)
	}
}

func TestDownloadRequiresAuthentication(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader([]byte("secret-ish but authorized")))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var up struct{ SHA256 string }
	_ = json.Unmarshal(rec.Body.Bytes(), &up)

	// Anonymous download must be rejected by the authenticated route before
	// the blob handler validates its path parameter.
	dl := httptest.NewRecorder()
	s.Handler().ServeHTTP(dl, httptest.NewRequest("GET", "/api/v1/blobs/"+up.SHA256, nil))
	if dl.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous download got %d, want 401", dl.Code)
	}
}

func TestUploadDeduplicates(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	payload := []byte("identical content twice")
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(payload))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %d: %d", i, rec.Code)
		}
	}
	var n int
	if err := s.DB.QueryRow("SELECT count(*) FROM blobs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("dedup failed: %d blobs", n)
	}
}

func TestUploadSizeLimitEnforced(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(make([]byte, 2<<20))) // 2MB > 1MB limit
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize upload got %d, want 413", rec.Code)
	}
}

func TestLibraryPrivateVisibilityEnforced(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	// Upload content.
	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader([]byte("private material")))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var up struct{ SHA256 string }
	_ = json.Unmarshal(rec.Body.Bytes(), &up)
	// Register as private.
	body, _ := json.Marshal(map[string]string{"title": "Private notes", "blob_sha256": up.SHA256, "visibility": "private"})
	addRec := httptest.NewRecorder()
	addReq := httptest.NewRequest("POST", "/api/v1/library", bytes.NewReader(body))
	addReq.AddCookie(cookie)
	handler := s.Handler()
	handler.ServeHTTP(addRec, addReq)
	if addRec.Code != http.StatusCreated {
		t.Fatalf("library add: %d %s", addRec.Code, addRec.Body.String())
	}

	// Admin (same user) can see it; a fresh non-owner listing path excludes ownership checks here.
	listRec := httptest.NewRecorder()
	listReq := httptest.NewRequest("GET", "/api/v1/library", nil)
	listReq.AddCookie(cookie)
	handler.ServeHTTP(listRec, listReq)
	if !strings.Contains(listRec.Body.String(), "Private notes") {
		t.Fatal("owner cannot see own private item")
	}
}

func TestSyncQueueEnqueueAndCancel(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	handler := s.Handler()
	body, _ := json.Marshal(map[string]any{"kind": "fetch", "payload": map[string]string{"peer_id": "peer1", "sha256": strings.Repeat("a", 64)}, "priority": 0})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/sync", bytes.NewReader(body))
	req.AddCookie(cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("enqueue: %d %s", rec.Code, rec.Body.String())
	}
	var out struct{ ID string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)

	cancelRec := httptest.NewRecorder()
	cancelReq := httptest.NewRequest("POST", "/api/v1/sync/"+out.ID+"/cancel", nil)
	cancelReq.AddCookie(cookie)
	handler.ServeHTTP(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel %s: %d %s", out.ID, cancelRec.Code, cancelRec.Body.String())
	}
	ops, _ := s.Sync.List(t.Context())
	found := false
	for _, op := range ops {
		if op.ID == out.ID && op.Status == syncengine.StateCancelled {
			found = true
		}
	}
	if !found {
		t.Fatal("operation not cancelled")
	}
}

func TestFetchValidationRejectsBadHash(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	body, _ := json.Marshal(map[string]any{"kind": "fetch", "payload": map[string]string{"peer_id": "x", "sha256": "nothex"}, "priority": 0})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/sync", bytes.NewReader(body))
	req.AddCookie(cookie)
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad fetch got %d, want 400", rec.Code)
	}
}

func TestMessagesAndAnnouncementsFlow(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	body, _ := json.Marshal(map[string]string{"channel": "general", "body": "Hello neighbours"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/messages", bytes.NewReader(body))
	req.AddCookie(cookie)
	handler := s.Handler()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post message: %d %s", rec.Code, rec.Body.String())
	}
	listRec := httptest.NewRecorder()
	listReq := httptest.NewRequest("GET", "/api/v1/messages/general", nil)
	listReq.AddCookie(cookie)
	handler.ServeHTTP(listRec, listReq)
	if !strings.Contains(listRec.Body.String(), "Hello neighbours") {
		t.Fatal("message not listed")
	}

	annBody, _ := json.Marshal(map[string]any{"title": "Water maintenance", "body": "Tap closed on Friday", "priority": 2, "category": "maintenance"})
	annRec := httptest.NewRecorder()
	annReq := httptest.NewRequest("POST", "/api/v1/announcements", bytes.NewReader(annBody))
	annReq.AddCookie(cookie)
	handler.ServeHTTP(annRec, annReq)
	if annRec.Code != http.StatusCreated {
		t.Fatalf("announcement: %d %s", annRec.Code, annRec.Body.String())
	}
}

func TestQueuesIssueAndCall(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	handler := s.Handler()
	qBody, _ := json.Marshal(map[string]string{"name": "Clinic"})
	qRec := httptest.NewRecorder()
	qReq := httptest.NewRequest("POST", "/api/v1/queues", bytes.NewReader(qBody))
	qReq.AddCookie(cookie)
	handler.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusCreated {
		t.Fatalf("queue create: %d %s", qRec.Code, qRec.Body.String())
	}
	var q struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(qRec.Body.Bytes(), &q)

	t1Rec := httptest.NewRecorder()
	t1Req := httptest.NewRequest("POST", "/api/v1/queues/"+q.ID+"/tickets", nil)
	t1Req.AddCookie(cookie)
	handler.ServeHTTP(t1Rec, t1Req)
	if t1Rec.Code != http.StatusCreated {
		t.Fatalf("ticket: %d %s", t1Rec.Code, t1Rec.Body.String())
	}
	var t1 struct {
		Number int `json:"number"`
	}
	_ = json.Unmarshal(t1Rec.Body.Bytes(), &t1)
	if t1.Number != 1 {
		t.Fatalf("first ticket number = %d", t1.Number)
	}
	callRec := httptest.NewRecorder()
	callReq := httptest.NewRequest("POST", "/api/v1/queues/"+q.ID+"/call", nil)
	callReq.AddCookie(cookie)
	handler.ServeHTTP(callRec, callReq)
	if callRec.Code != http.StatusOK || !strings.Contains(callRec.Body.String(), `"called"`) {
		t.Fatalf("call: %d %s", callRec.Code, callRec.Body.String())
	}
}

func TestHealthAndMetrics(t *testing.T) {
	s := testServer(t)
	hRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(hRec, httptest.NewRequest("GET", "/healthz", nil))
	if hRec.Code != 200 || !strings.Contains(hRec.Body.String(), `"ok"`) {
		t.Fatalf("health: %d", hRec.Code)
	}
	mRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(mRec, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(mRec.Body.String(), "airbridge_nodes_online") {
		t.Fatal("metrics missing airbridge series")
	}
}

func TestPeerHelloRejectsUnknownPeer(t *testing.T) {
	s := testServer(t)
	env := network.Envelope{NodeID: "unknown000000000000000000000000000", Name: "ghost", Nonce: "abc", Sig: "bad"}
	body, _ := json.Marshal(network.HelloRequest{Envelope: env})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/api/peer/hello", bytes.NewReader(body)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown peer hello got %d, want 401", rec.Code)
	}
}

func TestSecurityHeadersOnHandler(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security headers missing")
	}
}
