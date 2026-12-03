// Package storage implements the content-addressed blob store with
// SHA-256 verification, deduplication, LRU eviction and quota control.
package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	CreatedAt string
	LastUsed  string
}

// Store is the content-addressed store.
type Store struct {
	db      *sql.DB
	root    string
	maxSize int64
	quotaMB int64
}

// New builds a store rooted at dir.
func New(db *sql.DB, dir string, maxSize, quotaMB int64) *Store {
	return &Store{db: db, root: dir, maxSize: maxSize, quotaMB: quotaMB}
}

// Put streams content, verifies SHA-256, commits atomically and deduplicates.
func (s *Store) Put(r io.Reader, mime string) (Blob, error) {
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
	tmp.Close()
	sum := hex.EncodeToString(h.Sum(nil))

	// Deduplication: existing content is kept and metadata refreshed.
	var existing string
	err = s.db.QueryRow("SELECT path FROM blobs WHERE sha256=?", sum).Scan(&existing)
	if err == nil {
		if _, err := s.db.Exec("UPDATE blobs SET last_accessed=? WHERE sha256=?", Now(), sum); err != nil {
			return Blob{}, err
		}
		return s.Get(sum)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Blob{}, err
	}

	if err := s.enforceQuota(n); err != nil {
		return Blob{}, err
	}
	dir := filepath.Join(s.root, sum[:2])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Blob{}, err
	}
	dst := filepath.Join(dir, sum)
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return Blob{}, err
	}
	_, err = s.db.Exec(`INSERT INTO blobs(sha256,size,mime,path,priority,created_at,last_accessed) VALUES(?,?,?,?,0,?,?)
		ON CONFLICT(sha256) DO UPDATE SET last_accessed=excluded.last_accessed`,
		sum, n, mime, dst, Now(), Now())
	if err != nil {
		os.Remove(dst)
		return Blob{}, err
	}
	return s.Get(sum)
}

// Get returns blob metadata.
func (s *Store) Get(sha string) (Blob, error) {
	var b Blob
	var protected int
	err := s.db.QueryRow(`SELECT sha256,size,mime,COALESCE(path,''),priority,COALESCE(protected,0),created_at,last_accessed FROM blobs WHERE sha256=?`, sha).
		Scan(&b.SHA256, &b.Size, &b.Mime, &b.Path, &b.Priority, &protected, &b.CreatedAt, &b.LastUsed)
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
	// Defense in depth: the stored path must stay inside the store root.
	if !strings.HasPrefix(b.Path, s.root) {
		return nil, "", 0, ErrNotFound
	}
	f, err := os.Open(b.Path)
	if err != nil {
		return nil, "", 0, ErrNotFound
	}
	return f, b.Mime, b.Size, nil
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
	_, err := s.db.Exec("UPDATE blobs SET protected=? WHERE sha256=?", v, sha)
	return err
}

// SetPriority orders eviction preference (higher survives longer).
func (s *Store) SetPriority(sha string, priority int) error {
	_, err := s.db.Exec("UPDATE blobs SET priority=? WHERE sha256=?", priority, sha)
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
	err := s.db.QueryRow(`SELECT sha256 FROM blobs WHERE COALESCE(protected,0)=0 ORDER BY priority ASC,last_accessed ASC LIMIT 1`).Scan(&sha)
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
	if p := b.Path; strings.HasPrefix(p, s.root) {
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
		if len(base) != 64 {
			return nil // temp files are cleaned separately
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
