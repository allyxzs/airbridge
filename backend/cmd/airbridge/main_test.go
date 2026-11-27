// AirBridge Go tests: persistence, identity, hash-addressed storage, auth and sync durability.
// These tests were authored in an environment without command execution; run with `go test ./...`.
package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorilla/websocket"
)

func testApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite3", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := initDB(db); err != nil {
		t.Fatalf("initDB: %v", err)
	}
	nodeID, err := loadNodeIdentity(db)
	if err != nil {
		t.Fatalf("identity: %v", err)
	}
	app := &App{db: db, dataDir: dir, nodeID: nodeID, nodeName: "test-node", maxUpload: 1 << 20,
		clients: map[*websocket.Conn]struct{}{}, limiter: NewLimiter(1000, 1000)}
	return app
}

func TestNodeIdentityPersists(t *testing.T) {
	app := testApp(t)
	second, err := loadNodeIdentity(app.db)
	if err != nil {
		t.Fatalf("reload identity: %v", err)
	}
	if second != app.nodeID {
		t.Fatalf("identity changed across reloads: %s vs %s", app.nodeID, second)
	}
}

func TestSetupCreatesOnlyFirstAdmin(t *testing.T) {
	app := testApp(t)
	body, _ := json.Marshal(map[string]string{"username": "steward", "password": "harbour-lantern-77"})
	rec := httptest.NewRecorder()
	app.setup(rec, httptest.NewRequest("POST", "/api/v1/auth/setup", bytes.NewReader(body)))
	if rec.Code != 201 {
		t.Fatalf("first setup: got %d want 201", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	app.setup(rec2, httptest.NewRequest("POST", "/api/v1/auth/setup", bytes.NewReader(body)))
	if rec2.Code != 409 {
		t.Fatalf("second setup: got %d want 409", rec2.Code)
	}
}

func TestLoginRequiresValidPassword(t *testing.T) {
	app := testApp(t)
	body, _ := json.Marshal(map[string]string{"username": "steward", "password": "harbour-lantern-77"})
	app.setup(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/auth/setup", bytes.NewReader(body)))

	bad, _ := json.Marshal(map[string]string{"username": "steward", "password": "wrong-password"})
	rec := httptest.NewRecorder()
	app.login(rec, httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(bad)))
	if rec.Code != 401 {
		t.Fatalf("bad login: got %d want 401", rec.Code)
	}

	good, _ := json.Marshal(map[string]string{"username": "steward", "password": "harbour-lantern-77"})
	rec2 := httptest.NewRecorder()
	app.login(rec2, httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(good)))
	if rec2.Code != 200 {
		t.Fatalf("good login: got %d want 200", rec2.Code)
	}
}

func TestBlobUploadDeduplicatesByHash(t *testing.T) {
	app := testApp(t)
	payload := []byte("community knowledge is shared knowledge")
	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	app.blobs(rec, req)
	if rec.Code != 201 {
		t.Fatalf("first upload: got %d want 201", rec.Code)
	}
	var out struct{ SHA256 string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	sum := sha256.Sum256(payload)
	if out.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash mismatch: %s", out.SHA256)
	}

	rec2 := httptest.NewRecorder()
	app.blobs(rec2, httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(payload)))
	if rec2.Code != 201 {
		t.Fatalf("dedup upload: got %d want 201", rec2.Code)
	}
	var blobs int
	if err := app.db.QueryRow("SELECT count(*) FROM blobs").Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if blobs != 1 {
		t.Fatalf("expected deduplicated single blob, got %d", blobs)
	}
	if _, err := os.Stat(filepath.Join(app.dataDir, "blobs", out.SHA256[:2], out.SHA256)); err != nil {
		t.Fatalf("blob not committed to store: %v", err)
	}
}

func TestBlobDownloadServesStoredContent(t *testing.T) {
	app := testApp(t)
	payload := []byte("offline reading material")
	req := httptest.NewRequest("POST", "/api/v1/blobs", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	app.blobs(rec, req)
	var out struct{ SHA256 string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)

	dl := httptest.NewRecorder()
	app.blobDownload(dl, httptest.NewRequest("GET", "/api/v1/blobs/"+out.SHA256, nil))
	if dl.Code != 200 || !bytes.Equal(dl.Body.Bytes(), payload) {
		t.Fatalf("download: code=%d body=%q", dl.Code, dl.Body.String())
	}

	notFound := httptest.NewRecorder()
	app.blobDownload(notFound, httptest.NewRequest("GET", "/api/v1/blobs/"+string(make([]byte, 64)), nil))
	if notFound.Code != 404 {
		t.Fatalf("unknown hash: got %d want 404", notFound.Code)
	}
}

func TestSyncOperationSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "restart.db")

	open := func() *sql.DB {
		db, err := sql.Open("sqlite3", dbPath)
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		if err := initDB(db); err != nil {
			t.Fatalf("init: %v", err)
		}
		return db
	}

	first := &App{db: open(), dataDir: dir, nodeID: "test", nodeName: "n", maxUpload: 1 << 20,
		clients: map[*websocket.Conn]struct{}{}, limiter: NewLimiter(1000, 1000)}
	body, _ := json.Marshal(map[string]any{"kind": "library.publish", "payload": map[string]string{"title": "health basics"}, "priority": 1})
	rec := httptest.NewRecorder()
	first.sync(rec, httptest.NewRequest("POST", "/api/v1/sync", bytes.NewReader(body)))
	if rec.Code != 202 {
		t.Fatalf("enqueue: got %d want 202", rec.Code)
	}
	first.db.Close() // simulate process stop

	second := &App{db: open(), dataDir: dir, nodeID: "test", nodeName: "n", maxUpload: 1 << 20,
		clients: map[*websocket.Conn]struct{}{}, limiter: NewLimiter(1000, 1000)}
	defer second.db.Close()
	var pending int
	if err := second.db.QueryRow("SELECT count(*) FROM sync_operations WHERE status='pending'").Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("operation lost across restart: pending=%d", pending)
	}
}

func TestAuthRejectsMissingSession(t *testing.T) {
	app := testApp(t)
	handler := app.auth(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/nodes", nil))
	if rec.Code != 401 {
		t.Fatalf("missing session: got %d want 401", rec.Code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	app := testApp(t)
	rec := httptest.NewRecorder()
	app.health(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("health: got %d want 200", rec.Code)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("health body: %v", err)
	}
	if out["status"] != "ok" || out["version"] != version {
		t.Fatalf("unexpected health payload: %v", out)
	}
}
