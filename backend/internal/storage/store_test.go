// Storage tests: deduplication, integrity, quota/LRU, protection and orphans.
package storage

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/database"
)

func testStore(t *testing.T, quotaMB int64) *Store {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return New(db, filepath.Join(dir, "blobs"), 1<<20, quotaMB)
}

func TestPutVerifiesHashAndDeduplicates(t *testing.T) {
	s := testStore(t, 10)
	payload := []byte("the same river twice")
	b1, err := s.Put(bytes.NewReader(payload), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := s.Put(bytes.NewReader(payload), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if b1.SHA256 != b2.SHA256 {
		t.Fatal("dedup failed: different hashes for identical content")
	}
	if s.UsedBytes() != int64(len(payload)) {
		t.Fatalf("used = %d, want %d", s.UsedBytes(), len(payload))
	}
	// Content on disk must hash back to the same digest.
	bad, err := s.Verify(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(bad) != 0 {
		t.Fatalf("integrity check failed for %v", bad)
	}
}

func TestPutRejectsOversize(t *testing.T) {
	s := testStore(t, 10)
	if _, err := s.Put(bytes.NewReader(make([]byte, 2<<20)), "application/octet-stream"); err != ErrTooLarge {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestQuotaEvictsLRUButKeepsProtected(t *testing.T) {
	s := testStore(t, 1) // 1MB quota
	keep := bytes.Repeat([]byte("K"), 400*1024)
	old := bytes.Repeat([]byte("O"), 300*1024)
	incoming := bytes.Repeat([]byte("D"), 500*1024)
	bKeep, err := s.Put(bytes.NewReader(keep), "application/octet-stream")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetProtection(bKeep.SHA256, true); err != nil {
		t.Fatal(err)
	}
	bOld, err := s.Put(bytes.NewReader(old), "application/octet-stream")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(bytes.NewReader(incoming), "application/octet-stream"); err != nil {
		t.Fatalf("put should fit after evicting the unprotected blob, got %v", err)
	}
	if _, err := s.Get(bKeep.SHA256); err != nil {
		t.Fatal("protected blob was evicted")
	}
	if _, err := s.Get(bOld.SHA256); err != ErrNotFound {
		t.Fatalf("unprotected LRU blob should have been evicted, got %v", err)
	}
}

func TestDeleteRefusesProtected(t *testing.T) {
	s := testStore(t, 10)
	b, err := s.Put(bytes.NewReader([]byte("protected")), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetProtection(b.SHA256, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(b.SHA256); err == nil || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("err = %v, want protection error", err)
	}
	if err := s.SetProtection(b.SHA256, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(b.SHA256); err != nil {
		t.Fatalf("delete after unprotect: %v", err)
	}
}

func TestRemoveOrphansCleansUntrackedFiles(t *testing.T) {
	s := testStore(t, 10)
	shard := filepath.Join(s.root, "de")
	if err := os.MkdirAll(shard, 0o700); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(shard, "deadbeef"+strings.Repeat("0", 56))
	if err := os.WriteFile(orphan, []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(orphan, old, old); err != nil {
		t.Fatal(err)
	}
	n, err := s.RemoveOrphans()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("orphans removed = %d, want 1", n)
	}
}

func TestOpenPathRejectsUnknownHash(t *testing.T) {
	s := testStore(t, 10)
	if _, _, _, err := s.OpenPath(strings.Repeat("a", 64)); err == nil {
		t.Fatal("unknown hash must not open")
	}
}
