// Package storage implements the content-addressed blob store with
// SHA-256 verification, deduplication, LRU eviction and quota control.
package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Errors surfaced by the store.
var (
	ErrTooLarge     = errors.New("content exceeds configured upload limit")
	ErrQuotaFull    = errors.New("storage quota reached")
	ErrNotFound     = errors.New("content not found")
	ErrHashMismatch = errors.New("content hash mismatch")
)

// Blob describes stored content.
type Blob struct {
	SHA256    string
	Size      int64
	Mime      string
	Path      string
	Priority  int
	Protected bool
	OwnerID   string
	CreatedAt string
	LastUsed  string
}

// Store is the content-addressed store.
type Store struct {
	db      *sql.DB
	root    string
	maxSize int64
	quotaMB int64
	// mu serializes the commit section (dedup check, quota eviction,
	// rename, insert) so concurrent puts of the same content cannot
	// delete each other's file.
	mu sync.Mutex
}

// New builds a store rooted at dir.
func New(db *sql.DB, dir string, maxSize, quotaMB int64) *Store {
	return &Store{db: db, root: dir, maxSize: maxSize, quotaMB: quotaMB}
}

// Put streams content, verifies SHA-256, commits atomically and deduplicates.
func (s *Store) Put(r io.Reader, mimeType string) (Blob, error) {
	return s.put(r, mimeType, "", "")
}

// PutOwned is Put with the uploading user recorded as blob owner.
func (s *Store) PutOwned(r io.Reader, mimeType, owner string) (Blob, error) {
	return s.put(r, mimeType, owner, "")
}

// PutExpected stores content only if it hashes to wantSHA; mismatched
// transfers are discarded instead of polluting the store.
func (s *Store) PutExpected(r io.Reader, mimeType, owner, wantSHA string) (Blob, error) {
	return s.put(r, mimeType, owner, strings.ToLower(wantSHA))
}

func (s *Store) put(r io.Reader, mimeType, owner, wantSHA string) (Blob, error) {
	if s.maxSize <= 0 {
		return Blob{}, ErrTooLarge
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return Blob{}, err
	}
	tmp, err := os.CreateTemp(s.root, "incoming-*")
	if err != nil {
		return Blob{}, err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	lr := io.LimitReader(r, s.maxSize+1)
	n, err := io.Copy(io.MultiWriter(tmp, h), lr)
	if err != nil {
		tmp.Close()
		return Blob{}, err
	}
	if n > s.maxSize {
		tmp.Close()
		return Blob{}, ErrTooLarge
	}
	if err := tmp.Close(); err != nil {
		return Blob{}, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if wantSHA != "" && sum != wantSHA {
		return Blob{}, ErrHashMismatch
	}
	mimeType = SanitizeMime(mimeType)

	s.mu.Lock()
	defer s.mu.Unlock()

	dir := filepath.Join(s.root, sum[:2])
	dst := filepath.Join(dir, sum)

	// Deduplication: existing content is kept and metadata refreshed. If
	// the file vanished or was truncated, restore it from this upload
	// instead of reporting success for content that cannot be served.
	if existing, err := s.Get(sum); err == nil {
		if st, statErr := os.Stat(existing.Path); statErr != nil || st.Size() != existing.Size {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return Blob{}, err
			}
			if err := os.Rename(tmp.Name(), dst); err != nil {
				return Blob{}, err
			}
			if _, err := s.db.Exec("UPDATE blobs SET path=?, size=?, last_accessed=? WHERE sha256=?", dst, n, Now(), sum); err != nil {
				return Blob{}, err
			}
		} else if _, err := s.db.Exec("UPDATE blobs SET last_accessed=? WHERE sha256=?", Now(), sum); err != nil {
			return Blob{}, err
		}
		return s.Get(sum)
	} else if !errors.Is(err, ErrNotFound) {
		return Blob{}, err
	}

	if err := s.enforceQuota(n); err != nil {
		return Blob{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Blob{}, err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return Blob{}, err
	}
	_, err = s.db.Exec(`INSERT INTO blobs(sha256,size,mime,path,priority,owner_id,created_at,last_accessed) VALUES(?,?,?,?,0,?,?,?)
		ON CONFLICT(sha256) DO UPDATE SET last_accessed=excluded.last_accessed`,
		sum, n, mimeType, dst, owner, Now(), Now())
	if err != nil {
		os.Remove(dst)
		return Blob{}, err
	}
	return s.Get(sum)
}

// SanitizeMime normalizes a client-supplied content type and downgrades
// types that would execute in the browser (stored XSS) to a download.
func SanitizeMime(mimeType string) string {
	mt, _, err := mime.ParseMediaType(strings.TrimSpace(mimeType))
	if err != nil || mt == "" {
		return "application/octet-stream"
	}
	switch mt {
	case "text/html", "application/xhtml+xml", "image/svg+xml",
		"text/javascript", "application/javascript", "text/x-html":
		return "application/octet-stream"
	}
	return mt
}

// Get returns blob metadata.
func (s *Store) Get(sha string) (Blob, error) {
	var b Blob
	var protected int
	err := s.db.QueryRow(`SELECT sha256,size,mime,COALESCE(path,''),priority,COALESCE(protected,0),COALESCE(owner_id,''),created_at,last_accessed FROM blobs WHERE sha256=?`, sha).
		Scan(&b.SHA256, &b.Size, &b.Mime, &b.Path, &b.Priority, &protected, &b.OwnerID, &b.CreatedAt, &b.LastUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return Blob{}, ErrNotFound
	}
	b.Protected = protected == 1
	return b, err
}

// OpenPath returns a read-only file handle for verified content.
func (s *Store) OpenPath(sha string) (*os.File, string, int64, error) {
	b, err := s.Get(sha)
	if err != nil {
		return nil, "", 0, err
	}
	// Defense in depth: the stored path must stay inside the store root
	// (a sibling like blobs-evil must not pass a prefix check, and
	// symlinks must not escape either).
	if !s.insideRoot(b.Path) {
		return nil, "", 0, ErrNotFound
	}
	f, err := os.Open(b.Path)
	if err != nil {
		return nil, "", 0, ErrNotFound
	}
	return f, b.Mime, b.Size, nil
}

func (s *Store) insideRoot(p string) bool {
	root, err := filepath.Abs(s.root)
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
		if resolvedRoot, err := filepath.EvalSymlinks(root); err == nil {
			root = resolvedRoot
		}
	}
	rel, err := filepath.Rel(root, abs)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Touch refreshes last_accessed for LRU accounting.
func (s *Store) Touch(sha string) {
	_, _ = s.db.Exec("UPDATE blobs SET last_accessed=? WHERE sha256=?", Now(), sha)
}

// SetProtection marks essential content exempt from eviction.
func (s *Store) SetProtection(sha string, protected bool) error {
	v := 0
	if protected {
		v = 1
	}
	res, err := s.db.Exec("UPDATE blobs SET protected=? WHERE sha256=?", v, sha)
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return err
}

// SetPriority orders eviction preference (higher survives longer).
func (s *Store) SetPriority(sha string, priority int) error {
	res, err := s.db.Exec("UPDATE blobs SET priority=? WHERE sha256=?", priority, sha)
	if err == nil {
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return err
}

// UsedBytes reports total stored size.
func (s *Store) UsedBytes() int64 {
	var total sql.NullInt64
	_ = s.db.QueryRow("SELECT COALESCE(sum(size),0) FROM blobs").Scan(&total)
	return total.Int64
}

// enforceQuota evicts LRU unprotected blobs until the new blob fits.
func (s *Store) enforceQuota(incoming int64) error {
	quota := s.quotaMB * 1024 * 1024
	if quota <= 0 || incoming > quota {
		// It can never fit: fail without evicting the whole store first.
		return ErrQuotaFull
	}
	for s.UsedBytes()+incoming > quota {
		victim, err := s.lruVictim()
		if err != nil {
			return ErrQuotaFull
		}
		if err := s.Delete(victim); err != nil {
			return ErrQuotaFull
		}
	}
	return nil
}

func (s *Store) lruVictim() (string, error) {
	var sha string
	err := s.db.QueryRow(`SELECT sha256 FROM blobs WHERE COALESCE(protected,0)=0 AND NOT EXISTS (SELECT 1 FROM library_items WHERE blob_sha256=blobs.sha256) ORDER BY priority ASC,last_accessed ASC LIMIT 1`).Scan(&sha)
	return sha, err
}

// Delete removes a blob (refusing protected content unless force is set).
func (s *Store) Delete(sha string) error {
	b, err := s.Get(sha)
	if err != nil {
		return err
	}
	if b.Protected {
		return errors.New("content is protected; unset protection first")
	}
	if _, err := s.db.Exec("DELETE FROM blobs WHERE sha256=?", sha); err != nil {
		return err
	}
	if p := b.Path; s.insideRoot(p) {
		_ = os.Remove(p)
		dir := filepath.Dir(p)
		if empty, _ := dirEmpty(dir); empty && dir != s.root {
			_ = os.Remove(dir)
		}
	}
	return nil
}

// Verify re-hashes stored content to detect corruption; returns mismatched hashes.
func (s *Store) Verify(limit int) ([]string, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 10000 {
		limit = 10000
	}
	rows, err := s.db.Query("SELECT sha256,path FROM blobs ORDER BY last_accessed ASC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bad []string
	for rows.Next() {
		var sha, path string
		if err := rows.Scan(&sha, &path); err != nil {
			return bad, err
		}
		if !s.insideRoot(path) {
			bad = append(bad, sha)
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			bad = append(bad, sha)
			continue
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			bad = append(bad, sha)
			continue
		}
		f.Close()
		if hex.EncodeToString(h.Sum(nil)) != sha {
			bad = append(bad, sha)
		}
	}
	return bad, rows.Err()
}

// RemoveOrphans deletes files in the store root with no database record.
func (s *Store) RemoveOrphans() (int, error) {
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return 0, err
	}
	removed := 0
	err := filepath.WalkDir(s.root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		base := filepath.Base(p)
		if len(base) != 64 || len(filepath.Base(filepath.Dir(p))) != 2 {
			return nil // only shard files; temp files are cleaned separately
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if info, err := d.Info(); err != nil || time.Since(info.ModTime()) < time.Hour {
			return nil // possibly an in-flight commit; leave young files alone
		}
		var n int
		if err := s.db.QueryRow("SELECT count(*) FROM blobs WHERE sha256=?", base).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if os.Remove(p) == nil {
				removed++
			}
		}
		return nil
	})
	return removed, err
}

func dirEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// Now is the shared timestamp format.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }
