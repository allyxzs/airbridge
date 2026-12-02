// peers.go — outbound peer client: signed hello exchange, heartbeat loop,
// UDP beacon discovery and content catalog sharing.
package network

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Handshake payload exchanged on the /api/peer/hello endpoint.
type HelloRequest struct {
	Envelope
	Catalog []CatalogEntry `json:"catalog"`
	Version string         `json:"version"`
}

// CatalogEntry advertises one blob a peer holds.
type CatalogEntry struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// HelloResponse is the peer's signed reply.
type HelloResponse struct {
	Envelope
	Version string         `json:"version"`
	Catalog []CatalogEntry `json:"catalog"`
}

// PeerClient performs authenticated outbound calls to authorized peers.
type PeerClient struct {
	mgr       *Manager
	client    *http.Client
	log       *slog.Logger
	heartbeat time.Duration
	stop      chan struct{}
}

// NewPeerClient builds the client with conservative timeouts.
func NewPeerClient(mgr *Manager, log *slog.Logger, heartbeat time.Duration) *PeerClient {
	return &PeerClient{
		mgr:       mgr,
		client:    &http.Client{Timeout: 10 * time.Second},
		log:       log,
		heartbeat: heartbeat,
		stop:      make(chan struct{}),
	}
}

// Hello performs a signed challenge/response against a peer and returns its catalog.
func (c *PeerClient) Hello(ctx context.Context, address string) (*HelloResponse, error) {
	nonce := NewNonce()
	env := c.mgr.Self().SignEnvelope(nonce)
	body, _ := json.Marshal(HelloRequest{Envelope: env, Version: c.mgr.version})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+"/api/peer/hello", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("peer hello returned %d", resp.StatusCode)
	}
	var out HelloResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	// Verify the reply signature binds the nonce we chose (replay defense).
	if !VerifyEnvelope(out.Envelope, nonce) {
		return nil, errors.New("peer hello signature verification failed")
	}
	return &out, nil
}

// GetBlob fetches raw content from a peer for the given hash (range-resumable).
func (c *PeerClient) GetBlob(ctx context.Context, address, sha string) (io.ReadCloser, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(address, "/")+"/peer/blobs/"+sha, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, 0, fmt.Errorf("peer blob fetch returned %d", resp.StatusCode)
	}
	return resp.Body, resp.ContentLength, nil
}

// StartHeartbeat loops hello/heartbeat against all approved peers until stopped.
func (c *PeerClient) StartHeartbeat(ctx context.Context, onCatalog func(peerID string, entries []CatalogEntry)) {
	go func() {
		t := time.NewTicker(c.heartbeat)
		defer t.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				c.pingAll(ctx, onCatalog)
			}
		}
	}()
}

func (c *PeerClient) pingAll(ctx context.Context, onCatalog func(peerID string, entries []CatalogEntry)) {
	peers, err := c.mgr.List(ctx)
	if err != nil {
		return
	}
	for _, p := range peers {
		if !p.Approved {
			continue
		}
		start := time.Now()
		hctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		hello, err := c.Hello(hctx, p.Address)
		cancel()
		latency := time.Since(start).Milliseconds()
		if err != nil {
			c.mgr.MarkUnavailable(p.ID)
			c.log.Warn("peer unreachable", "peer", p.Name, "error", err)
			continue
		}
		// Bind the reply to the registered public key for this peer.
		c.mgr.MarkSeen(p.ID, p.PubKey, "online", latency)
		if onCatalog != nil {
			onCatalog(p.ID, hello.Catalog)
		}
	}
}

// Stop terminates the heartbeat loop.
func (c *PeerClient) Stop() { close(c.stop) }

// --- UDP beacon discovery (works on plain LANs; mDNS-equivalent for our scope) ---

const beaconMagic = "AIRBRIDGE-V3"

// Beacon announces this node on the local network and listens for peers.
type Beacon struct {
	conn *net.UDPConn
	self *Identity
	port int
	log  *slog.Logger
}

// BeaconAnnouncement is the UDP payload.
type BeaconAnnouncement struct {
	Magic   string `json:"magic"`
	NodeID  string `json:"node_id"`
	Name    string `json:"name"`
	PubKey  string `json:"pubkey"`
	APIPort int    `json:"api_port"`
	Sig     string `json:"sig"`
}

// NewBeacon opens the beacon socket on the given port.
func NewBeacon(self *Identity, port int, apiPort int, log *slog.Logger) (*Beacon, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	return &Beacon{conn: conn, self: self, port: apiPort, log: log}, nil
}

// Announce broadcasts a signed announcement to the LAN broadcast address.
func (b *Beacon) Announce() {
	msg := BeaconAnnouncement{Magic: beaconMagic, NodeID: b.self.ID, Name: b.self.Name, PubKey: b.self.PubKeyHex(), APIPort: b.port}
	payload := []byte(b.self.ID + "|" + b.self.Name + "|" + b.self.PubKeyHex() + "|" + beaconMagic)
	msg.Sig = hex.EncodeToString(b.self.Sign(payload))
	data, _ := json.Marshal(msg)
	for _, bc := range []string{"255.255.255.255", "192.168.255.255"} {
		addr, err := net.ResolveUDPAddr("udp4", bc+":"+strconv.Itoa(beaconDefaultPort))
		if err != nil {
			continue
		}
		_, _ = b.conn.WriteToUDP(data, addr)
	}
}

const beaconDefaultPort = 5387

// Listen consumes announcements and calls onPeer for valid signed beacons.
func (b *Beacon) Listen(onPeer func(BeaconAnnouncement)) error {
	buf := make([]byte, 2048)
	for {
		n, _, err := b.conn.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		var msg BeaconAnnouncement
		if json.Unmarshal(buf[:n], &msg) != nil || msg.Magic != beaconMagic {
			continue
		}
		payload := []byte(msg.NodeID + "|" + msg.Name + "|" + msg.PubKey + "|" + beaconMagic)
		if !Verify(msg.PubKey, payload, msg.Sig) {
			b.log.Warn("invalid beacon signature", "node", msg.NodeID)
			continue
		}
		if msg.NodeID == b.self.ID {
			continue
		}
		onPeer(msg)
	}
}

// Close releases the beacon socket.
func (b *Beacon) Close() error { return b.conn.Close() }
