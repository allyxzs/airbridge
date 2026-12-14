// Package auth implements local user accounts (bcrypt), HttpOnly session
// cookies, role checks, audit logging and first-admin setup protection.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

// Roles supported by the RBAC model.
const (
	RoleAdmin     = "admin"
	RoleOperator  = "operator"
	RoleModerator = "moderator"
	RoleUser      = "user"
	RoleVisitor   = "visitor"
)

// Errors returned by the service.
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrSessionExpired     = errors.New("session expired")
	ErrAlreadySetup       = errors.New("setup already completed")
	ErrSetupRace          = errors.New("setup in progress")
	ErrDisabled           = errors.New("account disabled")
)

type ctxKey string

// User is the authenticated principal.
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type ctxUser struct{}

// From returns the user in the request context (zero value when absent).
func From(r *http.Request) User {
	u, _ := r.Context().Value(ctxUser{}).(User)
	return u
}

// Service manages users, sessions and audit records.
type Service struct {
	db  *sql.DB
	ttl time.Duration
	log *slog.Logger
}

// NewService builds the auth service.
func NewService(db *sql.DB, ttl time.Duration, log *slog.Logger) *Service {
	return &Service{db: db, ttl: ttl, log: log}
}

// SetupStatus reports whether an administrator still needs to be created.
func (s *Service) SetupStatus(ctx context.Context) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		return false, err
	}
	return n == 0, nil
}

// Setup creates the first administrator using a transaction so concurrent
// first-setup requests cannot both succeed.
func (s *Service) Setup(ctx context.Context, username, password string) (User, error) {
	username = strings.TrimSpace(username)
	if !validUsername(username) || len(password) < 10 {
		return User{}, errors.New("username (3-64 chars, no spaces) or password (min 10 chars) requirements not met")
	}
	hash, err := bcrypt.GenerateFromPassword(passwordMaterial(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	id := newID()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	// Single-row guard: two concurrent first setups cannot both create an
	// administrator, even on a multi-connection database.
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS setup_guard (id INTEGER PRIMARY KEY CHECK(id=1))`); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO setup_guard(id) VALUES(1)`); err != nil {
		return User{}, ErrAlreadySetup
	}
	// Guard inside the transaction: only zero-user databases proceed.
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		return User{}, err
	}
	if n > 0 {
		return User{}, ErrAlreadySetup
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO users(id,username,password_hash,role,created_at) VALUES(?,?,?,?,?)", id, username, hash, RoleAdmin, Now()); err != nil {
		return User{}, err
	}
	s.audit(ctx, tx, id, "user.setup", username, "first administrator created")
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: id, Username: username, Role: RoleAdmin}, nil
}

// Login verifies credentials and creates a session.
func (s *Service) Login(ctx context.Context, username, password string) (token string, u User, err error) {
	username = strings.TrimSpace(username)
	var id, role string
	var hash []byte
	var disabled int
	row := s.db.QueryRowContext(ctx, "SELECT id,password_hash,role,COALESCE(disabled,0) FROM users WHERE username=?", username)
	if err := row.Scan(&id, &hash, &role, &disabled); err != nil {
		// Constant-ish behavior: still hash to resist timing probes.
		bcrypt.CompareHashAndPassword([]byte("$2a$10$7EqJtq98hPqEX7fNZaFWoOhi5B0S4Z0eO1u8yqGv0yPQa9V1cXK6a"), passwordMaterial(password))
		return "", User{}, ErrInvalidCredentials
	}
	if bcrypt.CompareHashAndPassword(hash, passwordMaterial(password)) != nil {
		return "", User{}, ErrInvalidCredentials
	}
	if disabled == 1 {
		return "", User{}, ErrDisabled
	}
	token, err = s.createSession(ctx, id)
	if err != nil {
		return "", User{}, err
	}
	s.audit(ctx, nil, id, "user.login", username, "")
	return token, User{ID: id, Username: username, Role: role}, nil
}

// Logout revokes the session token.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token IN (?,?)", tokenHash(token), token)
	return err
}

// tokenHash is what is stored at rest: a database leak must not hand out
// live session cookies.
func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// passwordMaterial lets passphrases exceed bcrypt's 72-byte input limit:
// long passwords are pre-hashed (existing <=72-byte hashes keep verifying
// against the raw password, so nobody is locked out by the upgrade).
func passwordMaterial(password string) []byte {
	if len(password) <= 72 {
		return []byte(password)
	}
	sum := sha256.Sum256([]byte(password))
	return []byte(base64.StdEncoding.EncodeToString(sum[:]))
}

func validUsername(username string) bool {
	if len([]rune(username)) < 3 || len([]rune(username)) > 64 {
		return false
	}
	for _, r := range username {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Authenticate resolves a session cookie to a user, enforcing expiry.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrSessionExpired
	}
	var u User
	var expires, storedToken string
	err := s.db.QueryRowContext(ctx,
		`SELECT u.id,u.username,u.role,s.expires_at,s.token FROM sessions s JOIN users u ON u.id=s.user_id
		 WHERE s.token IN (?,?) AND COALESCE(u.disabled,0)=0`, tokenHash(token), token).Scan(&u.ID, &u.Username, &u.Role, &expires, &storedToken)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrSessionExpired
	}
	if err != nil {
		return User{}, err
	}
	exp, err := time.Parse(time.RFC3339, expires)
	if err != nil || time.Now().After(exp) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token=?", storedToken)
		return User{}, ErrSessionExpired
	}
	if storedToken == token {
		// Legacy plaintext session from before v10: upgrade it in place.
		_, _ = s.db.ExecContext(ctx, "UPDATE sessions SET token=? WHERE token=?", tokenHash(token), token)
	}
	return u, nil
}

func (s *Service) createSession(ctx context.Context, userID string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	exp := time.Now().Add(s.ttl).UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires_at,created_at) VALUES(?,?,?,?)", tokenHash(token), userID, exp, Now()); err != nil {
		return "", err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=? AND token NOT IN
		(SELECT token FROM sessions WHERE user_id=? ORDER BY created_at DESC, rowid DESC LIMIT 10)`, userID, userID)
	return token, nil
}

// Audit records an audit event; failures never break the request path.
func (s *Service) Audit(actor, action, target, detail string) {
	s.audit(context.Background(), nil, actor, action, target, detail)
}

func (s *Service) audit(ctx context.Context, tx *sql.Tx, actor, action, target, detail string) {
	exec := s.db.ExecContext
	if tx != nil {
		exec = tx.ExecContext
	}
	_, _ = exec(ctx, "INSERT INTO audit_events(actor,action,target,detail,created_at) VALUES(?,?,?,?,?)", actor, action, target, detail, Now())
}

// HasRole checks membership in a role set.
func HasRole(u User, roles ...string) bool {
	for _, r := range roles {
		if u.Role == r {
			return true
		}
	}
	return false
}

// Middleware authenticates the request, injecting the user into context.
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("airbridge_session")
		if err != nil || c.Value == "" {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		u, err := s.Authenticate(r.Context(), c.Value)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "session expired or invalid")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxUser{}, u)))
	})
}

// Require returns a middleware that enforces one of the given roles.
func (s *Service) Require(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := From(r)
			if u.ID == "" {
				writeErr(w, http.StatusUnauthorized, "authentication required")
				return
			}
			if len(roles) > 0 && !HasRole(u, roles...) {
				writeErr(w, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SessionCookie builds the HttpOnly session cookie with SameSite and Secure flags.
func SessionCookie(token string, ttl time.Duration, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     "airbridge_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	}
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie() *http.Cookie {
	return &http.Cookie{Name: "airbridge_session", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":` + jsonString(msg) + `}`))
}

func jsonString(s string) string {
	b, _ := jsonMarshal(s)
	return string(b)
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Now is the canonical timestamp helper (exported for reuse across packages).
func Now() string { return time.Now().UTC().Format(time.RFC3339) }
