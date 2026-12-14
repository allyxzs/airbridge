package auth

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLongPassphraseBeyondBcryptLimit(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	pass := strings.Repeat("correct-horse-", 10) // 140 bytes > bcrypt 72
	if _, err := s.Setup(context.Background(), "steward", pass); err != nil {
		t.Fatalf("setup with long passphrase: %v", err)
	}
	if _, _, err := s.Login(context.Background(), "steward", pass); err != nil {
		t.Fatalf("login with long passphrase: %v", err)
	}
	if _, _, err := s.Login(context.Background(), "steward", pass+"x"); err == nil {
		t.Fatal("wrong long passphrase accepted")
	}
}

func TestUsernameValidationAndSessionTokenHashedAtRest(t *testing.T) {
	db := testDB(t)
	s := NewService(db, time.Hour, discardLogger())
	if _, err := s.Setup(context.Background(), "bad name", "harbour-lantern-77"); err == nil {
		t.Fatal("username with space accepted")
	}
	if _, err := s.Setup(context.Background(), " steward ", "harbour-lantern-77"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	token, u, err := s.Login(context.Background(), "steward", "harbour-lantern-77")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "steward" {
		t.Fatalf("username not trimmed: %q", u.Username)
	}
	var stored string
	if err := db.QueryRow("SELECT token FROM sessions").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == token {
		t.Fatal("session token stored in plaintext")
	}
	if _, err := s.Authenticate(context.Background(), token); err != nil {
		t.Fatalf("authenticate hashed session: %v", err)
	}
	if err := s.Logout(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(context.Background(), token); err == nil {
		t.Fatal("session still valid after logout")
	}
}
