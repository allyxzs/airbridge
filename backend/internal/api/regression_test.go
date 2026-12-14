package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/network"
)

func doReq(t *testing.T, s *Server, method, path string, body []byte, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	return rec
}

func uploadAndRegister(t *testing.T, s *Server, cookie *http.Cookie, content, title, visibility string) string {
	t.Helper()
	rec := doReq(t, s, "POST", "/api/v1/blobs", []byte(content), cookie)
	if rec.Code != 201 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var up struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"title": title, "blob_sha256": up.SHA256, "visibility": visibility})
	rec = doReq(t, s, "POST", "/api/v1/library", body, cookie)
	if rec.Code != 201 {
		t.Fatalf("library add: %d %s", rec.Code, rec.Body.String())
	}
	return up.SHA256
}

func secondUserCookie(t *testing.T, s *Server) *http.Cookie {
	t.Helper()
	if _, err := s.DB.Exec(`INSERT INTO users(id,username,password_hash,role,created_at)
		SELECT 'user2id','other',password_hash,'user',created_at FROM users WHERE username='steward'`); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"username": "other", "password": "harbour-lantern-77"})
	rec := doReq(t, s, "POST", "/api/v1/auth/login", body, nil)
	if rec.Code != 200 {
		t.Fatalf("second login: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "airbridge_session" {
			return c
		}
	}
	t.Fatal("no cookie")
	return nil
}

func TestPeerHelloCatalogAndSignedBlobDownload(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	sha := uploadAndRegister(t, s, cookie, "community material", "Guide", "community")
	privSha := uploadAndRegister(t, s, cookie, "secret material", "Secret", "private")

	peer, err := network.LoadOrCreate(t.TempDir(), "peer-node")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Peers.Upsert(t.Context(), peer.ID, peer.Name, "http://127.0.0.1:9999", peer.PubKeyHex()); err != nil {
		t.Fatal(err)
	}
	hello, _ := json.Marshal(network.HelloRequest{Envelope: peer.SignEnvelope(network.NewNonce()), Version: Version})
	rec := doReq(t, s, "POST", "/api/peer/hello", hello, nil)
	if rec.Code != 200 {
		t.Fatalf("hello: %d %s", rec.Code, rec.Body.String())
	}
	var resp network.HelloResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range resp.Catalog {
		if e.SHA256 == sha {
			found = true
		}
		if e.SHA256 == privSha {
			t.Fatal("private blob advertised in peer catalog")
		}
	}
	if !found {
		t.Fatalf("community blob missing from catalog: %+v", resp.Catalog)
	}

	// Signed peer download of the community blob works; private and unsigned do not.
	sign := func(target string) *http.Request {
		nonce := network.NewNonce()
		ts := fmt.Sprint(time.Now().Unix())
		msg := "GET\n/peer/blobs/" + target + "\n" + nonce + "\n" + ts
		r := httptest.NewRequest("GET", "/peer/blobs/"+target, nil)
		r.Header.Set("X-AirBridge-Node", peer.ID)
		r.Header.Set("X-AirBridge-Nonce", nonce)
		r.Header.Set("X-AirBridge-Timestamp", ts)
		r.Header.Set("X-AirBridge-Signature", hex.EncodeToString(peer.Sign([]byte(msg))))
		return r
	}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, sign(sha))
	if rec.Code != 200 || rec.Body.String() != "community material" {
		t.Fatalf("peer download: %d %q", rec.Code, rec.Body.String())
	}
	// Replay of the same signed request is rejected.
	replay := sign(sha)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, replay)
	if rec.Code != 200 {
		t.Fatalf("fresh signed request: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, replay)
	if rec.Code == 200 {
		t.Fatal("replayed peer request accepted")
	}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, sign(privSha))
	if rec.Code == 200 {
		t.Fatal("private blob served to peer")
	}
	rec = doReq(t, s, "GET", "/peer/blobs/"+sha, nil, nil)
	if rec.Code == 200 {
		t.Fatal("unsigned peer download accepted")
	}
}

func TestPrivateBlobHiddenFromOtherUsers(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	sha := uploadAndRegister(t, s, cookie, "my secret", "Secret", "private")
	other := secondUserCookie(t, s)
	rec := doReq(t, s, "GET", "/api/v1/blobs/"+sha, nil, other)
	if rec.Code != 404 {
		t.Fatalf("other user downloaded private blob: %d", rec.Code)
	}
	body, _ := json.Marshal(map[string]string{"title": "Stolen", "blob_sha256": sha, "visibility": "community"})
	rec = doReq(t, s, "POST", "/api/v1/library", body, other)
	if rec.Code == 201 {
		t.Fatal("other user re-registered private blob as community")
	}
	// Owner still can download.
	rec = doReq(t, s, "GET", "/api/v1/blobs/"+sha, nil, cookie)
	if rec.Code != 200 {
		t.Fatalf("owner download: %d", rec.Code)
	}
}

func TestSyncRejectsUnknownKindAndFavoriteUnknown(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	body, _ := json.Marshal(map[string]any{"kind": "explode", "payload": map[string]any{}, "priority": 1})
	if rec := doReq(t, s, "POST", "/api/v1/sync", body, cookie); rec.Code != 400 {
		t.Fatalf("unknown sync kind: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, "POST", "/api/v1/library/nope/favorite", nil, cookie); rec.Code != 404 {
		t.Fatalf("favorite unknown item: %d", rec.Code)
	}
}

func TestLibrarySearchEscapesLikeWildcards(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	uploadAndRegister(t, s, cookie, "a", "100% real", "community")
	uploadAndRegister(t, s, cookie, "b", "1000 real", "community")
	rec := doReq(t, s, "GET", "/api/v1/library?q=100%25", nil, cookie)
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	var out struct {
		Items []struct{ Title string } `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 || out.Items[0].Title != "100% real" {
		t.Fatalf("LIKE wildcard not escaped: %+v", out.Items)
	}
}

func TestHealthIncludesIdentityForPeerRegistration(t *testing.T) {
	s := testServer(t)
	rec := doReq(t, s, "GET", "/healthz", nil, nil)
	var h map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &h)
	if h["pubkey"] != s.Peers.Self().PubKeyHex() || h["node_id"] != s.Peers.Self().ID {
		t.Fatalf("health missing identity: %v", h)
	}
	if rec := doReq(t, s, "POST", "/healthz", nil, nil); rec.Code != 405 {
		t.Fatalf("POST /healthz: %d", rec.Code)
	}
}

func TestDecodeRejectsTrailingDataAndUnknownFields(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	rec := doReq(t, s, "POST", "/api/v1/queues", []byte(`{"name":"x"} {"name":"y"}`), cookie)
	if rec.Code != 400 {
		t.Fatalf("trailing JSON accepted: %d", rec.Code)
	}
	rec = doReq(t, s, "POST", "/api/v1/queues", []byte(`{"name":"x","admin":true}`), cookie)
	if rec.Code != 400 {
		t.Fatalf("unknown field accepted: %d", rec.Code)
	}
}

func TestUploadedHTMLIsNotServedAsHTML(t *testing.T) {
	s := testServer(t)
	cookie := setupAndLogin(t, s)
	r := httptest.NewRequest("POST", "/api/v1/blobs", strings.NewReader("<script>alert(1)</script>"))
	r.Header.Set("Content-Type", "text/html")
	r.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, r)
	if rec.Code != 201 {
		t.Fatalf("upload: %d", rec.Code)
	}
	sum := sha256.Sum256([]byte("<script>alert(1)</script>"))
	rec = doReq(t, s, "GET", "/api/v1/blobs/"+hex.EncodeToString(sum[:]), nil, cookie)
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "text/html") {
		t.Fatalf("stored XSS content type served: %s", ct)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("blob download is not an attachment")
	}
}
