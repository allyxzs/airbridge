package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLimiterClampsInvalidRates(t *testing.T) {
	l := NewLimiter(-1, 0)
	if !l.Allow("ip", 1) {
		t.Fatal("limiter with invalid config denies everything")
	}
}

func TestSafePathSiblingPrefix(t *testing.T) {
	// Traversal is neutralized inside the base, never escaping to a sibling.
	full, ok := SafePath("/data/blobs", "../blobs-evil/x")
	if !ok || full != "/data/blobs/blobs-evil/x" {
		t.Fatalf("traversal not contained: %s %v", full, ok)
	}
	if _, ok := SafePath("/data/blobs", "ab/cd"); !ok {
		t.Fatal("inside path rejected")
	}
}

func TestCORSOptionsWithoutPreflightPassesThrough(t *testing.T) {
	called := false
	h := Middleware([]string{"http://ok.example"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(200)
	}))
	r := httptest.NewRequest("OPTIONS", "/api/v1/me", nil)
	r.Header.Set("Origin", "http://ok.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if !called {
		t.Fatal("plain OPTIONS swallowed by CORS middleware")
	}
	r = httptest.NewRequest("OPTIONS", "/api/v1/me", nil)
	r.Header.Set("Origin", "http://ok.example")
	r.Header.Set("Access-Control-Request-Method", "POST")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "http://ok.example" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}
}
