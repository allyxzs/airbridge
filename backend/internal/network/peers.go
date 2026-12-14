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
	"sync"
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
	blobHTTP  *http.Client
	log       *slog.Logger
	heartbeat time.Duration
	stop      chan struct{}
	stopOnce  sync.Once
}

// NewPeerClient builds the client with conservative timeouts.
func NewPeerClient(mgr *Manager, log *slog.Logger, heartbeat time.Duration) *PeerClient {
	if heartbeat < 5*time.Second {
		heartbeat = 5 * time.Second
	}
	transport := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	return &PeerClient{
		mgr:    mgr,
		client: &http.Client{Timeout: 10 * time.Second, Transport: transport},
		// Blob transfers get no total timeout (a 500 MB material on a slow
		// LAN link legitimately takes minutes); the caller's context bounds it.
		blobHTTP:  &http.Client{Transport: transport},
		log:       log,
		heartbeat: heartbeat,
		stop:      make(chan struct{}),
	}
}

// Hello performs a signed challenge/response against a peer and returns its
// catalog. The reply must come from the registered identity (expectID /
// expectPubKey): a valid signature from some other key is not enough.
func (c *PeerClient) Hello(ctx context.Context, address, expectID, expectPubKey string) (*HelloResponse, error) {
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
	// Verify the reply signature binds the nonce we chose (replay defense)
	// and that it was made by the registered peer identity.
	if !VerifyEnvelope(out.Envelope, nonce) {
		return nil, errors.New("peer hello signature verification failed")
	}
	if expectID != "" && out.NodeID != expectID {
		return nil, errors.New("peer hello came from an unexpected node id")
	}
	if expectPubKey != "" && !strings.EqualFold(out.PubKey, expectPubKey) {
		return nil, errors.New("peer hello public key does not match the registered peer")
	}
	out.Catalog = SanitizeCatalog(out.Catalog)
	return &out, nil
}

// SanitizeCatalog drops malformed entries a peer might advertise.
func SanitizeCatalog(in []CatalogEntry) []CatalogEntry {
	out := []CatalogEntry{}
	seen := map[string]bool{}
	for _, e := range in {
		sha := strings.ToLower(strings.TrimSpace(e.SHA256))
		if len(sha) != 64 || e.Size < 0 || seen[sha] {
			continue
		}
		if _, err := hex.DecodeString(sha); err != nil {
			continue
		}
		seen[sha] = true
		out = append(out, CatalogEntry{SHA256: sha, Size: e.Size})
		if len(out) >= 1000 {
			break
		}
	}
	return out
}

// BlobRequestMessage is the canonical string signed for peer downloads.
func BlobRequestMessage(sha, nonce, timestamp string) string {
	return "GET\n/peer/blobs/" + sha + "\n" + nonce + "\n" + timestamp
}

// GetBlob fetches raw content from a peer for the given hash, signed with
// this node's Ed25519 identity so the peer can authorize the request.
func (c *PeerClient) GetBlob(ctx context.Context, address, sha string) (io.ReadCloser, int64, error) {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) != 64 {
		return nil, 0, errors.New("invalid sha256")
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return nil, 0, errors.New("invalid sha256")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(address, "/")+"/peer/blobs/"+sha, nil)
	if err != nil {
		return nil, 0, err
	}
	nonce := NewNonce()
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	self := c.mgr.Self()
	req.Header.Set("X-AirBridge-Node", self.ID)
	req.Header.Set("X-AirBridge-Nonce", nonce)
	req.Header.Set("X-AirBridge-Timestamp", ts)
	req.Header.Set("X-AirBridge-Signature", hex.EncodeToString(self.Sign([]byte(BlobRequestMessage(sha, nonce, ts)))))
	resp, err := c.blobHTTP.Do(req)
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
		c.pingAll(ctx, onCatalog) // first contact now, not after one interval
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
		hello, err := c.Hello(hctx, p.Address, p.ID, p.PubKey)
		cancel()
		latency := time.Since(start).Milliseconds()
		if err != nil {
			c.mgr.MarkUnavailable(p.ID)
			c.log.Warn("peer unreachable", "peer", p.Name, "error", err)
			continue
		}
		c.mgr.MarkSeen(p.ID, "", "online", latency)
		c.mgr.MarkSeenVersion(p.ID, hello.Version)
		if onCatalog != nil {
			onCatalog(p.ID, hello.Catalog)
		}
	}
}

// Stop terminates the heartbeat loop.
func (c *PeerClient) Stop() { c.stopOnce.Do(func() { close(c.stop) }) }

// --- UDP beacon discovery (works on plain LANs; mDNS-equivalent for our scope) ---

const beaconMagic = "AIRBRIDGE-V3"

// Beacon announces this node on the local network and listens for peers.
type Beacon struct {
	conn       *net.UDPConn
	self       *Identity
	port       int
	listenPort int
	log        *slog.Logger
}

// BeaconAnnouncement is the UDP payload.
type BeaconAnnouncement struct {
	Magic     string `json:"magic"`
	NodeID    string `json:"node_id"`
	Name      string `json:"name"`
	PubKey    string `json:"pubkey"`
	APIPort   int    `json:"api_port"`
	Timestamp int64  `json:"ts"`
	Sig       string `json:"sig"`
}

// NewBeacon opens the beacon socket on the given port.
func NewBeacon(self *Identity, port int, apiPort int, log *slog.Logger) (*Beacon, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, err
	}
	return &Beacon{conn: conn, self: self, port: apiPort, listenPort: port, log: log}, nil
}

// Announce broadcasts a signed announcement to the LAN broadcast address.
func (b *Beacon) Announce() {
	msg := BeaconAnnouncement{Magic: beaconMagic, NodeID: b.self.ID, Name: b.self.Name, PubKey: b.self.PubKeyHex(), APIPort: b.port, Timestamp: time.Now().Unix()}
	msg.Sig = hex.EncodeToString(b.self.Sign(beaconPayload(msg)))
	data, _ := json.Marshal(msg)
	// Announce on the configured port (peers listen there), not a hardcoded one.
	for _, bc := range []string{"255.255.255.255", "192.168.255.255"} {
		addr, err := net.ResolveUDPAddr("udp4", bc+":"+strconv.Itoa(b.listenPort))
		if err != nil {
			continue
		}
		_, _ = b.conn.WriteToUDP(data, addr)
	}
}

// beaconPayload is the signed announcement body; it covers the API port and
// timestamp so neither can be altered or replayed later.
func beaconPayload(m BeaconAnnouncement) []byte {
	return []byte(m.NodeID + "|" + m.Name + "|" + m.PubKey + "|" + beaconMagic + "|" +
		strconv.Itoa(m.APIPort) + "|" + strconv.FormatInt(m.Timestamp, 10))
}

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
		if msg.APIPort < 1 || msg.APIPort > 65535 || len([]rune(msg.Name)) > 64 {
			continue
		}
		if delta := time.Now().Unix() - msg.Timestamp; delta > 300 || delta < -300 {
			continue // stale or future announcement (replay defense)
		}
		if derived, err := NodeIDForPubKey(msg.PubKey); err != nil || derived != msg.NodeID {
			continue
		}
		if !Verify(msg.PubKey, beaconPayload(msg), msg.Sig) {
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
