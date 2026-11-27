package auth

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := sql.Open("sqlite3", filepath.Join(dir, "auth.db")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, username TEXT UNIQUE NOT NULL, password_hash BLOB NOT NULL, role TEXT NOT NULL, created_at TEXT NOT NULL, disabled INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS sessions (token TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), expires_at TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS audit_events (id INTEGER PRIMARY KEY AUTOINCREMENT, actor TEXT NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestSetupCreatesFirstAdminAndBlocksSecond(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	u, err := s.Setup(context.Background(), "steward", "harbour-lantern-77")
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if u.Role != RoleAdmin {
		t.Fatalf("role = %q, want admin", u.Role)
	}
	if _, err := s.Setup(context.Background(), "second", "another-password-99"); !errors.Is(err, ErrAlreadySetup) {
		t.Fatalf("second setup err = %v, want ErrAlreadySetup", err)
	}
}

func TestSetupRejectsWeakInput(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	if _, err := s.Setup(context.Background(), "ab", "long-enough-password"); err == nil {
		t.Fatal("short username accepted")
	}
	if _, err := s.Setup(context.Background(), "steward", "short"); err == nil {
		t.Fatal("weak password accepted")
	}
}

func TestLoginLogoutRoundTrip(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	if _, err := s.Setup(context.Background(), "steward", "harbour-lantern-77"); err != nil {
		t.Fatal(err)
	}
	token, u, err := s.Login(context.Background(), "steward", "harbour-lantern-77")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if token == "" || u.ID == "" {
		t.Fatal("empty session result")
	}
	got, err := s.Authenticate(context.Background(), token)
	if err != nil || got.Username != "steward" {
		t.Fatalf("authenticate: %v %+v", err, got)
	}
	if err := s.Logout(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("revoked token err = %v, want ErrSessionExpired", err)
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	if _, err := s.Setup(context.Background(), "steward", "harbour-lantern-77"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(context.Background(), "steward", "wrong-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if _, _, err := s.Login(context.Background(), "ghost", "harbour-lantern-77"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user err = %v, want ErrInvalidCredentials", err)
	}
}

func TestSessionExpiry(t *testing.T) {
	db := testDB(t)
	s := NewService(db, -time.Minute, discardLogger()) // negative TTL: instant expiry
	if _, err := s.Setup(context.Background(), "steward", "harbour-lantern-77"); err != nil {
		t.Fatal(err)
	}
	token, _, err := s.Login(context.Background(), "steward", "harbour-lantern-77")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expired session err = %v, want ErrSessionExpired", err)
	}
}

func TestPasswordsAreHashed(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	if _, err := s.Setup(context.Background(), "steward", "harbour-lantern-77"); err != nil {
		t.Fatal(err)
	}
	var hash []byte
	if err := db.QueryRow("SELECT password_hash FROM users WHERE username='steward'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(hash), "harbour") {
		t.Fatal("password stored in plaintext")
	}
}
