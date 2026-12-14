package sync

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/storage"
)

func testEngine(t *testing.T) (*Engine, *storage.Store) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "e.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	log := slog.New(slog.DiscardHandler)
	if err := database.Migrate(db, log); err != nil {
		t.Fatal(err)
	}
	id, err := network.LoadOrCreate(dir, "self")
	if err != nil {
		t.Fatal(err)
	}
	peers := network.NewManager(db, id, "test", 8)
	store := storage.New(db, filepath.Join(dir, "blobs"), 1<<20, 10)
	client := network.NewPeerClient(peers, log, time.Hour)
	return NewEngine(db, store, peers, client, log, 3, 2), store
}

func TestEnqueueValidatesAndDeduplicatesFetch(t *testing.T) {
	e, _ := testEngine(t)
	ctx := context.Background()
	if _, err := e.Enqueue(ctx, "explode", map[string]any{}, 1); err == nil {
		t.Fatal("unknown kind enqueued")
	}
	sha := strings.Repeat("a", 64)
	id1, err := e.Enqueue(ctx, KindFetch, map[string]any{"peer_id": "p1", "sha256": sha}, 99)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := e.Enqueue(ctx, KindFetch, map[string]any{"peer_id": "p1", "sha256": sha}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Fatal("duplicate active fetch created a second operation")
	}
	ops, _ := e.List(ctx)
	if len(ops) != 1 || ops[0].Priority > 10 {
		t.Fatalf("ops %+v", ops)
	}
}

func TestReplicateRequiresLocalBlobAndCompletes(t *testing.T) {
	e, store := testEngine(t)
	ctx := context.Background()
	b, err := store.Put(strings.NewReader("material"), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	id, err := e.Enqueue(ctx, KindReplicate, map[string]any{"sha256": b.SHA256}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !e.processNext(ctx) {
		t.Fatal("nothing processed")
	}
	ops, _ := e.List(ctx)
	if ops[0].ID != id || ops[0].Status != StateCompleted {
		t.Fatalf("replicate op %+v", ops[0])
	}
	missing := strings.Repeat("b", 64)
	if _, err := e.Enqueue(ctx, KindReplicate, map[string]any{"sha256": missing}, 1); err != nil {
		t.Fatal(err)
	}
	e.processNext(ctx)
	ops, _ = e.List(ctx)
	for _, op := range ops {
		if op.Status == StateCompleted && strings.Contains(op.Payload, missing) {
			t.Fatal("replicate of missing blob marked completed")
		}
	}
}

func TestFetchAlreadyStoredCompletesWithoutPeer(t *testing.T) {
	e, store := testEngine(t)
	ctx := context.Background()
	b, _ := store.Put(strings.NewReader("already here"), "text/plain")
	if _, err := e.Enqueue(ctx, KindFetch, map[string]any{"peer_id": "ghost", "sha256": b.SHA256}, 1); err != nil {
		t.Fatal(err)
	}
	e.processNext(ctx)
	ops, _ := e.List(ctx)
	if ops[0].Status != StateCompleted {
		t.Fatalf("fetch of stored blob: %+v", ops[0])
	}
}
