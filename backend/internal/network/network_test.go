// Network tests: identity persistence, envelope signing and peer manager rules.
// Authored without command execution; run with `go test ./internal/network/...`.
package network

import (
	"path/filepath"
	"testing"

	"github.com/allyxzs/airbridge/backend/internal/database"
	"log/slog"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	id, err := LoadOrCreate(dir, "self-node")
	if err != nil {
		t.Fatal(err)
	}
	return NewManager(db, id, "10.0.0", 8)
}

func TestIdentityPersistsAcrossLoads(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreate(dir, "n1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreate(dir, "n1")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID || a.PubKeyHex() != b.PubKeyHex() {
		t.Fatal("identity changed between loads")
	}
	if len(a.ID) != 32 {
		t.Fatalf("node ID length = %d, want 32 hex chars", len(a.ID))
	}
}

func TestEnvelopeSignAndVerify(t *testing.T) {
	m := testManager(t)
	nonce := NewNonce()
	env := m.Self().SignEnvelope(nonce)
	if !VerifyEnvelope(env, nonce) {
		t.Fatal("valid envelope rejected")
	}
	if VerifyEnvelope(env, "different-nonce") {
		t.Fatal("replayed envelope accepted with wrong nonce")
	}
	env.Sig = "deadbeef"
	if VerifyEnvelope(env, nonce) {
		t.Fatal("tampered signature accepted")
	}
}

func TestUpsertValidatesAndStores(t *testing.T) {
	m := testManager(t)
	ctx := t.Context()
	if err := m.Upsert(ctx, "", "peer", "http://x", "abc"); err == nil {
		t.Fatal("empty id accepted")
	}
	peer, err := LoadOrCreate(t.TempDir(), "peer")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Upsert(ctx, peer.ID, "peer", "http://10.0.0.9:8080", peer.PubKeyHex()); err != nil {
		t.Fatalf("valid upsert: %v", err)
	}
	if err := m.Upsert(ctx, "22222222222222222222222222222222", "bad", "http://x", "zz"); err == nil {
		t.Fatal("invalid hex key accepted")
	}
	peers, err := m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(peers) != 1 || peers[0].Approved != true {
		t.Fatalf("peers = %+v", peers)
	}
}

func TestInboundLimitEnforced(t *testing.T) {
	m := testManager(t)
	m.maxPeers = 1
	if !m.AllowInbound() {
		t.Fatal("first inbound should pass")
	}
	if m.AllowInbound() {
		t.Fatal("second inbound should be rejected at limit")
	}
	m.ReleaseInbound()
	if !m.AllowInbound() {
		t.Fatal("inbound should pass after release")
	}
}
