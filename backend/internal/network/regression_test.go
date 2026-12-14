package network

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCorruptNodeKeyIsNotSilentlyRegenerated(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "node.key"), []byte("truncated"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir, "n"); err == nil {
		t.Fatal("corrupt key silently replaced with a new identity")
	}
	// 64 random bytes whose public half does not match the seed are also corrupt.
	if err := os.WriteFile(filepath.Join(dir, "node.key"), []byte(strings.Repeat("A", 64)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir, "n"); err == nil {
		t.Fatal("mismatched key halves accepted")
	}
}

func TestUpsertRejectsMismatchedIDAndBadAddress(t *testing.T) {
	m := testManager(t)
	peer, err := LoadOrCreate(t.TempDir(), "peer")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Upsert(t.Context(), strings.Repeat("0", 32), "peer", "http://127.0.0.1:8080", peer.PubKeyHex()); err == nil {
		t.Fatal("id not derived from pubkey accepted")
	}
	for _, addr := range []string{"ftp://x", "http://", "javascript:alert(1)", "http://user:pass@host:8080", "http://host:8080/path?x=1", "not a url"} {
		if err := m.Upsert(t.Context(), peer.ID, "peer", addr, peer.PubKeyHex()); err == nil {
			t.Fatalf("bad peer address accepted: %q", addr)
		}
	}
	if err := m.Upsert(t.Context(), peer.ID, "peer", "http://127.0.0.1:8080/", peer.PubKeyHex()); err != nil {
		t.Fatal(err)
	}
	peers, _ := m.List(t.Context())
	if len(peers) != 1 || peers[0].Address != "http://127.0.0.1:8080" {
		t.Fatalf("address not normalized: %+v", peers)
	}
}

func TestBeaconAnnouncesOnConfiguredPort(t *testing.T) {
	self, err := LoadOrCreate(t.TempDir(), "self")
	if err != nil {
		t.Fatal(err)
	}
	other, err := LoadOrCreate(t.TempDir(), "other")
	if err != nil {
		t.Fatal(err)
	}
	const port = 15387
	listener, err := NewBeacon(self, port, 8080, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Skipf("udp unavailable: %v", err)
	}
	defer listener.Close()
	sender, err := NewBeacon(other, port, 9090, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Skipf("udp unavailable: %v", err)
	}
	defer sender.Close()
	got := make(chan BeaconAnnouncement, 1)
	go func() { _ = listener.Listen(func(m BeaconAnnouncement) { got <- m }) }()
	deadline := time.After(3 * time.Second)
	for {
		sender.Announce()
		select {
		case m := <-got:
			if m.NodeID != other.ID || m.APIPort != 9090 {
				t.Fatalf("bad announcement %+v", m)
			}
			return
		case <-deadline:
			t.Fatal("announcement never arrived on configured port")
		case <-time.After(200 * time.Millisecond):
		}
	}
}
