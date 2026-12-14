package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPutRestoresMissingFileOnDedup(t *testing.T) {
	s := testStore(t, 10)
	b, err := s.Put(strings.NewReader("hello"), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(b.Path); err != nil {
		t.Fatal(err)
	}
	b2, err := s.Put(strings.NewReader("hello"), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b2.Path); err != nil {
		t.Fatalf("dedup did not restore missing file: %v", err)
	}
}

func TestQuotaOversizeIncomingDoesNotEvictEverything(t *testing.T) {
	s := testStore(t, 1) // 1 MiB quota
	s.maxSize = 4 << 20
	keep, err := s.Put(strings.NewReader(strings.Repeat("k", 1000)), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(strings.NewReader(strings.Repeat("x", 2<<20)), "text/plain"); err == nil {
		t.Fatal("oversize-for-quota put succeeded")
	}
	if _, err := s.Get(keep.SHA256); err != nil {
		t.Fatal("existing blob evicted by a put that could never fit")
	}
}

func TestQuotaEvictionSkipsLibraryReferenced(t *testing.T) {
	s := testStore(t, 1)
	db := s.db
	lib, err := s.Put(strings.NewReader(strings.Repeat("L", 600_000)), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO library_items(id,blob_sha256,title,created_at) VALUES('i1',?,'t','2026-01-01T00:00:00Z')`, lib.SHA256); err != nil {
		t.Fatal(err)
	}
	// 600k library + 600k new > 1MiB: must fail rather than evict library content.
	if _, err := s.Put(strings.NewReader(strings.Repeat("n", 600_000)), "text/plain"); err == nil {
		t.Fatal("put succeeded by evicting library-referenced blob")
	}
	if _, err := os.Stat(lib.Path); err != nil {
		t.Fatal("library blob file evicted")
	}
}

func TestOpenPathRejectsSiblingPrefix(t *testing.T) {
	s := testStore(t, 10)
	db := s.db
	b, err := s.Put(strings.NewReader("data"), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	evil := filepath.Join(filepath.Dir(s.root), filepath.Base(s.root)+"-evil")
	if err := os.MkdirAll(evil, 0o700); err != nil {
		t.Fatal(err)
	}
	evilFile := filepath.Join(evil, b.SHA256)
	if err := os.WriteFile(evilFile, []byte("evil"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE blobs SET path=? WHERE sha256=?", evilFile, b.SHA256); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.OpenPath(b.SHA256); err == nil {
		t.Fatal("sibling-prefix path outside store accepted")
	}
}

func TestPutSanitizesDangerousMime(t *testing.T) {
	s := testStore(t, 10)
	b, err := s.Put(strings.NewReader("<b>x</b>"), "text/html; charset=utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.Mime, "html") {
		t.Fatalf("dangerous mime stored: %s", b.Mime)
	}
}
