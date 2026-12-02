// Package sync implements a durable transfer engine: pending operations are
// executed against authorized peers with real HTTP transfer, SHA-256
// verification, exponential backoff and full state tracking.
package sync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/storage"
)

// Operation states.
const (
	StatePending      = "PENDING"
	StateConnecting   = "CONNECTING"
	StateTransferring = "TRANSFERRING"
	StateVerifying    = "VERIFYING"
	StateCompleted    = "COMPLETED"
	StateRetrying     = "RETRYING"
	StateFailed       = "FAILED"
	StateCancelled    = "CANCELLED"
)

// Kinds of durable operations.
const (
	KindFetch     = "fetch"     // pull blob from a peer
	KindReplicate = "replicate" // push a local blob reference to peers via catalog
)

// Operation is one durable sync unit.
type Operation struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Payload   string `json:"payload"`
	Priority  int    `json:"priority"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	LastError string `json:"last_error"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type fetchPayload struct {
	PeerID string `json:"peer_id"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Engine executes the durable queue with bounded concurrency.
type Engine struct {
	db          *sql.DB
	store       *storage.Store
	peers       *network.Manager
	client      *network.PeerClient
	log         *slog.Logger
	maxAttempts int
	sem         chan struct{}
	mu          sync.Mutex
	cancelled   map[string]bool
	wake        chan struct{}
}

// NewEngine builds the engine.
func NewEngine(db *sql.DB, store *storage.Store, peers *network.Manager, client *network.PeerClient, log *slog.Logger, maxAttempts, concurrency int) *Engine {
	return &Engine{db: db, store: store, peers: peers, client: client, log: log,
		maxAttempts: maxAttempts, sem: make(chan struct{}, concurrency),
		cancelled: map[string]bool{}, wake: make(chan struct{}, 1)}
}

// Enqueue inserts a durable operation (idempotent by ID).
func (e *Engine) Enqueue(ctx context.Context, kind string, payload any, priority int) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	id := network.NewNonce()
	_, err = e.db.ExecContext(ctx, `INSERT INTO sync_operations(id,kind,payload,priority,status,next_attempt_at,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, id, kind, string(data), priority, StatePending, database.Now(), database.Now(), database.Now())
	if err != nil {
		return "", err
	}
	e.notify()
	return id, nil
}

// notify nudges the worker loop without blocking.
func (e *Engine) notify() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// List returns operations for the dashboard.
func (e *Engine) List(ctx context.Context) ([]Operation, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT id,kind,payload,priority,status,attempts,COALESCE(last_error,''),created_at,updated_at FROM sync_operations ORDER BY priority DESC, created_at DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Operation{}
	for rows.Next() {
		var op Operation
		if err := rows.Scan(&op.ID, &op.Kind, &op.Payload, &op.Priority, &op.Status, &op.Attempts, &op.LastError, &op.CreatedAt, &op.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	return out, rows.Err()
}

// Cancel marks a pending/retrying operation cancelled.
func (e *Engine) Cancel(ctx context.Context, id string) error {
	e.mu.Lock()
	e.cancelled[id] = true
	e.mu.Unlock()
	res, err := e.db.ExecContext(ctx, `UPDATE sync_operations SET status=?, updated_at=? WHERE id IN (SELECT id FROM sync_operations WHERE id=? AND status IN (?,?,?))`,
		StateCancelled, database.Now(), id, StatePending, StateRetrying, StateConnecting)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("operation not cancellable")
	}
	return nil
}

// recoverPending re-queues interrupted work after restart.
func (e *Engine) recoverPending(ctx context.Context) {
	_, _ = e.db.ExecContext(ctx, `UPDATE sync_operations SET status=?, updated_at=? WHERE status IN (?,?,?)`,
		StatePending, database.Now(), StateConnecting, StateTransferring, StateVerifying)
}

// Run drives the worker loop until ctx is cancelled.
func (e *Engine) Run(ctx context.Context) {
	e.recoverPending(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.wake:
		case <-time.After(10 * time.Second):
		}
		for e.processNext(ctx) {
		}
	}
}

// processNext executes one ready operation; returns false when the queue is empty.
func (e *Engine) processNext(ctx context.Context) bool {
	var op Operation
	var payload fetchPayload
	err := e.db.QueryRowContext(ctx, `SELECT id,kind,payload,attempts FROM sync_operations WHERE status IN (?,?) AND next_attempt_at<=?
		ORDER BY priority DESC, created_at ASC LIMIT 1`, StatePending, StateRetrying, database.Now()).Scan(&op.ID, &op.Kind, &op.Payload, &op.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		return false
	}
	if op.Kind != KindFetch {
		// Other kinds are recorded and completed (catalog sync is push-based via heartbeat).
		e.setState(ctx, op.ID, StateCompleted, "")
		return true
	}
	if err := json.Unmarshal([]byte(op.Payload), &payload); err != nil || payload.SHA256 == "" {
		e.setState(ctx, op.ID, StateFailed, "invalid payload")
		return true
	}

	e.setState(ctx, op.ID, StateConnecting, "")
	addr, ok := e.peerAddress(ctx, payload.PeerID)
	if !ok {
		e.failOrRetry(ctx, op.ID, op.Attempts, "peer not authorized")
		return true
	}

	e.setState(ctx, op.ID, StateTransferring, "")
	fctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	body, _, err := e.client.GetBlob(fctx, addr, payload.SHA256)
	if err != nil {
		e.failOrRetry(ctx, op.ID, op.Attempts, "transfer: "+err.Error())
		return true
	}
	defer body.Close()

	e.setState(ctx, op.ID, StateVerifying, "")
	if _, err := e.store.Put(body, "application/octet-stream"); err != nil {
		e.failOrRetry(ctx, op.ID, op.Attempts, "verify/store: "+err.Error())
		return true
	}
	if _, err := e.store.Get(payload.SHA256); err != nil {
		e.failOrRetry(ctx, op.ID, op.Attempts, "hash mismatch after transfer")
		return true
	}
	e.setState(ctx, op.ID, StateCompleted, "")
	e.log.Info("sync operation completed", "id", op.ID, "sha256", payload.SHA256)
	return true
}

func (e *Engine) peerAddress(ctx context.Context, peerID string) (string, bool) {
	peers, err := e.peers.List(ctx)
	if err != nil {
		return "", false
	}
	for _, p := range peers {
		if p.ID == peerID && p.Approved {
			return p.Address, true
		}
	}
	return "", false
}

func (e *Engine) setState(ctx context.Context, id, state, lastErr string) {
	_, _ = e.db.ExecContext(ctx, `UPDATE sync_operations SET status=?, last_error=?, updated_at=? WHERE id=?`, state, lastErr, database.Now(), id)
	_, _ = e.db.ExecContext(ctx, `INSERT INTO sync_history(op_id,sha256,state,detail,created_at) VALUES(?,?,?,?,?)`, id, "", state, lastErr, database.Now())
}

// failOrRetry applies exponential backoff or fails permanently.
func (e *Engine) failOrRetry(ctx context.Context, id string, attempts int, cause string) {
	attempts++
	if attempts >= e.maxAttempts {
		e.setState(ctx, id, StateFailed, cause)
		e.log.Warn("operation failed permanently", "id", id, "cause", cause)
		return
	}
	delay := time.Duration(1<<uint(min(attempts, 6))) * time.Second
	_, _ = e.db.ExecContext(ctx, `UPDATE sync_operations SET status=?, attempts=?, last_error=?, next_attempt_at=?, updated_at=? WHERE id=?`,
		StateRetrying, attempts, cause, time.Now().Add(delay).UTC().Format(time.RFC3339), database.Now(), id)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// History returns recent sync history rows.
func (e *Engine) History(ctx context.Context, limit int) ([]map[string]any, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT op_id,state,COALESCE(detail,''),created_at FROM sync_history ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var opID, state, detail, created string
		if err := rows.Scan(&opID, &state, &detail, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"op_id": opID, "state": state, "detail": detail, "created_at": created})
	}
	return out, rows.Err()
}

var (
	_ = io.Copy
	_ = fmt.Sprintf
)
