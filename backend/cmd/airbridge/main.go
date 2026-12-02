// Command airbridge runs one AirBridge community network node.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/allyxzs/airbridge/backend/internal/api"
	"github.com/allyxzs/airbridge/backend/internal/config"
	"github.com/allyxzs/airbridge/backend/internal/database"
	"github.com/allyxzs/airbridge/backend/internal/network"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	node, stop, err := api.NewNode(cfg, logger)
	if err != nil {
		logger.Error("node assembly failed", "error", err)
		os.Exit(1)
	}
	defer stop()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go node.Sync.Run(ctx)

	// UDP beacon for LAN discovery (best effort; manual peers still work).
	if cfg.BeaconEnabled {
		if beacon, err := network.NewBeacon(node.Peers.Self(), cfg.BeaconPort, portOf(cfg.HTTPAddr), logger); err == nil {
			go func() {
				t := time.NewTicker(15 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						beacon.Announce()
					}
				}
			}()
			go func() {
				_ = beacon.Listen(func(msg network.BeaconAnnouncement) {
					logger.Info("peer discovered via beacon", "node", msg.Name, "node_id", msg.NodeID)
				})
			}()
			defer beacon.Close()
		} else {
			logger.Warn("beacon unavailable", "error", err)
		}
	}

	node.PeerClient.StartHeartbeat(ctx, func(peerID string, entries []network.CatalogEntry) {
		store := node.Store
		for _, e := range entries {
			_, _ = node.DB.Exec(`INSERT INTO peer_catalog(peer_id,sha256,size,seen_at) VALUES(?,?,?,?)
				ON CONFLICT(peer_id,sha256) DO UPDATE SET seen_at=excluded.seen_at`, peerID, e.SHA256, e.Size, database.Now())
		}
		_ = store
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           node.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	done := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		logger.Info("graceful shutdown started")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()
		_ = server.Shutdown(shutdownCtx)
		cancel()
		close(done)
	}()

	logger.Info("airbridge node starting", "version", api.Version, "node_id", node.Peers.Self().ID, "addr", cfg.HTTPAddr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
	<-done
	logger.Info("node stopped cleanly")
}

func portOf(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return 8080
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return 8080
	}
	return n
}
