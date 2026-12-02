// wiring.go — constructor, dependency fields and shared helpers of the API server.
package api

import (
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/auth"
	"github.com/allyxzs/airbridge/backend/internal/config"
	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
	"github.com/allyxzs/airbridge/backend/internal/security"
	"github.com/allyxzs/airbridge/backend/internal/storage"
	syncengine "github.com/allyxzs/airbridge/backend/internal/sync"
)

// Server carries the assembled application (fields in wiring.go, handlers in server.go).
type Server struct {
	DB         *sql.DB
	Cfg        config.Config
	Auth       *auth.Service
	Store      *storage.Store
	Peers      *network.Manager
	PeerClient *network.PeerClient
	Sync       *syncengine.Engine
	Log        *slog.Logger

	limiter      *security.Limiter
	loginLimiter *security.Limiter
	hub          *wsHub
	started      time.Time
}

// New assembles a Server from its modules.
func New(db *sql.DB, cfg config.Config, authSvc *auth.Service, store *storage.Store, peers *network.Manager, engine *syncengine.Engine, log *slog.Logger) *Server {
	return &Server{
		DB: db, Cfg: cfg, Auth: authSvc, Store: store, Peers: peers, Sync: engine, Log: log,
		limiter:      security.NewLimiter(cfg.RatePerSec, cfg.RateBurst),
		loginLimiter: security.NewLimiter(0.2, 5), // ~1 login per 5s per IP, burst 5
		hub:          newHub(),
		started:      time.Now(),
	}
}

// NewNode is the full node assembly used by cmd/airbridge.
func NewNode(cfg config.Config, log *slog.Logger) (*Server, func(), error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("data dir: %w", err)
	}
	db, err := database.Open(filepath.Join(cfg.DataDir, "airbridge.db"))
	if err != nil {
		return nil, nil, err
	}
	if err := database.Migrate(db, log); err != nil {
		db.Close()
		return nil, nil, err
	}
	identity, err := network.LoadOrCreate(cfg.DataDir, cfg.NodeName)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	store := storage.New(db, filepath.Join(cfg.DataDir, "blobs"), cfg.MaxUploadBytes, cfg.StorageQuotaMB)
	authSvc := auth.NewService(db, cfg.SessionTTL, log)
	peers := network.NewManager(db, identity, Version, cfg.MaxConcurrent+8)
	client := network.NewPeerClient(peers, log, time.Duration(cfg.HeartbeatSecs)*time.Second)
	engine := syncengine.NewEngine(db, store, peers, client, log, cfg.MaxAttempts, cfg.MaxConcurrent)
	srv := New(db, cfg, authSvc, store, peers, engine, log)
	srv.PeerClient = client

	stop := func() {
		client.Stop()
		_ = db.Close()
	}
	return srv, stop, nil
}

// ownerCache keeps library item owners for resource-level authorization checks.
type ownerCache struct {
	mu    sync.RWMutex
	items map[string]string
}

var owners = &ownerCache{items: map[string]string{}}

func (c *ownerCache) set(id, owner string) {
	c.mu.Lock()
	c.items[id] = owner
	c.mu.Unlock()
}
