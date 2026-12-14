package services

import (
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/allyxzs/airbridge/backend/internal/database"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(db, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestTicketFlowAndUnknownQueue(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	if _, err := IssueTicket(ctx, db, "nope", "ana"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown queue err = %v", err)
	}
	q, err := CreateQueue(ctx, db, "  Clinic  ")
	if err != nil {
		t.Fatal(err)
	}
	if q.Name != "Clinic" {
		t.Fatalf("queue name not trimmed: %q", q.Name)
	}
	t1, _ := IssueTicket(ctx, db, q.ID, "ana")
	t2, _ := IssueTicket(ctx, db, q.ID, "bob")
	if t1.Number != 1 || t2.Number != 2 {
		t.Fatalf("numbers %d %d", t1.Number, t2.Number)
	}
	c1, err := CallTicket(ctx, db, q.ID)
	if err != nil || c1.Number != 1 {
		t.Fatalf("call1 %+v %v", c1, err)
	}
	c2, err := CallTicket(ctx, db, q.ID)
	if err != nil || c2.Number != 2 {
		t.Fatalf("call2 %+v %v", c2, err)
	}
	tickets, _ := Tickets(ctx, db, q.ID)
	if tickets[0].Status != "done" || tickets[0].Done == "" {
		t.Fatalf("previous ticket not finished: %+v", tickets[0])
	}
	if _, err := CallTicket(ctx, db, q.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty call err = %v", err)
	}
}

func TestServiceUpsertUpdatesInsteadOfDuplicating(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	e1, err := UpsertService(ctx, db, DirectoryEntry{Name: "Library desk", NodeID: "n1", Status: "available"})
	if err != nil {
		t.Fatal(err)
	}
	e2, err := UpsertService(ctx, db, DirectoryEntry{Name: "Library desk", NodeID: "n1", Status: "maintenance", Details: "back Monday"})
	if err != nil {
		t.Fatal(err)
	}
	if e1.ID != e2.ID {
		t.Fatal("upsert created a duplicate entry")
	}
	list, _ := Services(ctx, db, "")
	if len(list) != 1 || list[0].Status != "maintenance" {
		t.Fatalf("list %+v", list)
	}
	if _, err := UpsertService(ctx, db, DirectoryEntry{Name: "X", Status: "bogus"}); err == nil {
		t.Fatal("bogus status accepted")
	}
}

func TestMessageChannelValidation(t *testing.T) {
	db := testDB(t)
	for _, ch := range []string{"", "has space", "a/b", "../etc", "emoji-😀"} {
		if _, err := PostMessage(t.Context(), db, ch, "ana", "hi"); err == nil {
			t.Fatalf("channel %q accepted", ch)
		}
	}
	if _, err := PostMessage(t.Context(), db, "general-1", "ana", "  hi  "); err != nil {
		t.Fatal(err)
	}
}

func TestAnnouncementDefaultsAndClamp(t *testing.T) {
	db := testDB(t)
	a, err := PublishAnnouncement(t.Context(), db, Announcement{Title: " T ", Body: "B", Priority: 999})
	if err != nil {
		t.Fatal(err)
	}
	if a.Title != "T" || a.Category != "general" || a.Priority > 5 {
		t.Fatalf("announcement not normalized: %+v", a)
	}
}
