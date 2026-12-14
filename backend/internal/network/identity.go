// Package network implements authenticated node-to-node communication over
// HTTP with Ed25519-signed hello/handshake, heartbeats and peer state.
package network

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Identity is the persistent node identity: a 32-byte hex ID derived
// from the Ed25519 public key stored on disk.
type Identity struct {
	ID     string
	Name   string
	priv   ed25519.PrivateKey
	pubHex string
}

// LoadOrCreate loads the persistent identity from disk or creates one.
func LoadOrCreate(dataDir, name string) (*Identity, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dataDir, "node.key")
	if data, err := os.ReadFile(keyPath); err == nil {
		// A corrupt key must surface as an error, never silently mint a
		// new identity that peers no longer recognize.
		if len(data) != ed25519.PrivateKeySize {
			return nil, errors.New("node key is corrupt (wrong size); restore it or delete node.key to regenerate a new identity")
		}
		_ = os.Chmod(keyPath, 0o600)
		return identityFromKey(ed25519.PrivateKey(data), name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	// Atomic create: write a temp file in the same directory, then rename.
	tmp, err := os.CreateTemp(dataDir, "node.key-*")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return nil, err
	}
	if _, err := tmp.Write(priv); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpName, keyPath); err != nil {
		return nil, err
	}
	return identityFromKey(priv, name)
}

func identityFromKey(priv ed25519.PrivateKey, name string) (*Identity, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, errors.New("node key truncated; delete node.key to regenerate")
	}
	// The stored public half must match the seed, otherwise signatures
	// would never verify against the advertised public key.
	derived := ed25519.NewKeyFromSeed(priv.Seed())
	pub := derived.Public().(ed25519.PublicKey)
	if hex.EncodeToString(pub) != hex.EncodeToString(priv.Public().(ed25519.PublicKey)) {
		return nil, errors.New("node key is corrupt (public half does not match seed); restore it or delete node.key to regenerate")
	}
	sum := sha256.Sum256(pub)
	return &Identity{ID: hex.EncodeToString(sum[:16]), Name: name, priv: priv, pubHex: hex.EncodeToString(pub)}, nil
}

// Sign returns a detached Ed25519 signature over the message.
func (id *Identity) Sign(msg []byte) []byte { return ed25519.Sign(id.priv, msg) }

// PubKeyHex exposes the public key for peer verification.
func (id *Identity) PubKeyHex() string { return id.pubHex }

// Verify checks a signature against a peer public key (hex).
func Verify(pubHex string, msg []byte, sigHex string) bool {
	pub, err := hex.DecodeString(pubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), msg, sig)
}

// Envelope is the signed unit exchanged between peers.
type Envelope struct {
	NodeID string `json:"node_id"`
	Name   string `json:"name"`
	PubKey string `json:"pubkey"`
	Nonce  string `json:"nonce"`
	Sig    string `json:"sig"`
}

// NewNonce returns a random hex nonce for handshake challenges.
func NewNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SignEnvelope signs node_id|name|pubkey|nonce with the node key.
func (id *Identity) SignEnvelope(nonce string) Envelope {
	msg := []byte(id.ID + "|" + id.Name + "|" + id.pubHex + "|" + nonce)
	return Envelope{NodeID: id.ID, Name: id.Name, PubKey: id.pubHex, Nonce: nonce, Sig: hex.EncodeToString(id.Sign(msg))}
}

// VerifyEnvelope checks an envelope against the expected nonce.
func VerifyEnvelope(e Envelope, wantNonce string) bool {
	if e.NodeID == "" || e.PubKey == "" || e.Nonce != wantNonce {
		return false
	}
	msg := []byte(e.NodeID + "|" + e.Name + "|" + e.PubKey + "|" + e.Nonce)
	return Verify(e.PubKey, msg, e.Sig)
}

// Peer represents an authorized remote node.
type Peer struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	PubKey    string `json:"pubkey"`
	Approved  bool   `json:"approved"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	Version   string `json:"version"`
	LastSeen  string `json:"last_seen"`
}

// Manager tracks authorized peers, enforces a connection limit and
// coordinates concurrent state updates.
type Manager struct {
	db       *sql.DB
	self     *Identity
	version  string
	mu       sync.Mutex
	inflight int
	maxPeers int
}

// NewManager builds the peer manager.
func NewManager(db *sql.DB, self *Identity, version string, maxPeers int) *Manager {
	if maxPeers < 1 {
		maxPeers = 1
	}
	return &Manager{db: db, self: self, version: version, maxPeers: maxPeers}
}

// NodeIDForPubKey derives the node ID for a hex Ed25519 public key.
func NodeIDForPubKey(pubKeyHex string) (string, error) {
	pub, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(pubKeyHex)))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return "", errors.New("pubkey must be 64 hex characters")
	}
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:16]), nil
}

// ValidatePeerAddress normalizes a peer base URL (http/https, host, no
// credentials, query or fragment).
func ValidatePeerAddress(address string) (string, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	if len(address) > 512 {
		return "", errors.New("peer address too long")
	}
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("peer address must be an http(s) base URL like http://192.168.1.20:8080")
	}
	return address, nil
}

// Self returns this node's identity.
func (m *Manager) Self() *Identity { return m.self }

// Upsert registers or refreshes an authorized peer. Authentication to that
// peer later uses Ed25519 challenge-signatures against the stored public key;
// only a SHA-256 fingerprint of the key is kept as an integrity record.
func (m *Manager) Upsert(ctx context.Context, id, name, address, pubKeyHex string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	name = strings.TrimSpace(name)
	pubKeyHex = strings.ToLower(strings.TrimSpace(pubKeyHex))
	if id == "" || name == "" || address == "" || pubKeyHex == "" {
		return errors.New("id, name, address and pubkey are required")
	}
	if len([]rune(name)) > 64 {
		return errors.New("peer name too long (max 64)")
	}
	derived, err := NodeIDForPubKey(pubKeyHex)
	if err != nil {
		return err
	}
	if derived != id {
		return fmt.Errorf("node id does not match public key (expected %s)", derived)
	}
	if m.self != nil && id == m.self.ID {
		return errors.New("cannot register this node as its own peer")
	}
	normalized, err := ValidatePeerAddress(address)
	if err != nil {
		return err
	}
	address = normalized
	sum := sha256.Sum256([]byte(pubKeyHex))
	_, err = m.db.ExecContext(ctx, `INSERT INTO nodes(id,name,address,token_hash,approved,status,pubkey,created_at) VALUES(?,?,?,?,'1','authorized',?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, address=excluded.address, token_hash=excluded.token_hash, pubkey=excluded.pubkey, approved='1'`,
		id, name, address, sum[:], pubKeyHex, Now())
	return err
}

// List returns all known peers without secrets.
func (m *Manager) List(ctx context.Context) ([]Peer, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id,name,address,COALESCE(pubkey,''),approved,status,COALESCE(latency_ms,0),COALESCE(version,''),COALESCE(last_seen,'') FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Peer{}
	for rows.Next() {
		var p Peer
		var approved int
		if err := rows.Scan(&p.ID, &p.Name, &p.Address, &p.PubKey, &approved, &p.Status, &p.LatencyMs, &p.Version, &p.LastSeen); err != nil {
			return nil, err
		}
		p.Approved = approved == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// MarkSeen updates status, latency and pubkey after successful contact.
func (m *Manager) MarkSeen(id, pubkey, status string, latencyMs int64) {
	_, _ = m.db.Exec(`UPDATE nodes SET status=?, latency_ms=?, pubkey=CASE WHEN COALESCE(pubkey,'')='' AND ?<>'' THEN ? ELSE pubkey END, last_seen=? WHERE id=?`,
		status, latencyMs, pubkey, pubkey, Now(), id)
}

// MarkSeenVersion records the peer software version from its hello reply.
func (m *Manager) MarkSeenVersion(id, version string) {
	if version == "" || len(version) > 32 {
		return
	}
	_, _ = m.db.Exec(`UPDATE nodes SET version=? WHERE id=?`, version, id)
}

// MarkUnavailable flags a peer as unreachable.
func (m *Manager) MarkUnavailable(id string) { m.MarkSeen(id, "", "unreachable", 0) }

// Approve flips the approved flag on a pending peer.
func (m *Manager) Approve(ctx context.Context, id string) error {
	res, err := m.db.ExecContext(ctx, "UPDATE nodes SET approved='1' WHERE id=?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errors.New("peer not found")
	}
	return nil
}

// Reject removes a peer record.
func (m *Manager) Reject(ctx context.Context, id string) error {
	_, err := m.db.ExecContext(ctx, "DELETE FROM nodes WHERE id=?", id)
	return err
}

// Count returns the number of approved peers.
func (m *Manager) Count(ctx context.Context) (int, error) {
	var n int
	err := m.db.QueryRowContext(ctx, "SELECT count(*) FROM nodes WHERE approved='1'").Scan(&n)
	return n, err
}

// AllowInbound enforces the simultaneous-peer limit for incoming handshakes.
func (m *Manager) AllowInbound() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inflight >= m.maxPeers {
		return false
	}
	m.inflight++
	return true
}

// ReleaseInbound frees an inbound slot.
func (m *Manager) ReleaseInbound() {
	m.mu.Lock()
	if m.inflight > 0 {
		m.inflight--
	}
	m.mu.Unlock()
}

// Now is the shared timestamp format.
func Now() string { return time.Now().UTC().Format(time.RFC3339) }
