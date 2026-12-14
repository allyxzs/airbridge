// Package security provides shared hardening primitives: token-bucket rate
// limiting, path validation and strict security headers.
package security

import (
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// Limiter is a per-key token bucket with lazy refill.
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    float64 // tokens per second
	burst   float64
}

type bucket struct {
	tokens float64
	at     time.Time
}

// NewLimiter creates a limiter granting burst tokens, refilled at rate/sec.
func NewLimiter(rate, burst float64) *Limiter {
	if rate <= 0 {
		rate = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &Limiter{buckets: map[string]*bucket{}, rate: rate, burst: burst}
}

// Allow consumes cost tokens for key.
func (l *Limiter) Allow(key string, cost float64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	// Opportunistic sweep so the bucket map cannot grow without bound
	// under many distinct client IPs.
	if len(l.buckets) > 10000 {
		for k, old := range l.buckets {
			if now.Sub(old.at) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, at: now}
		l.buckets[key] = b
	}
	b.tokens += now.Sub(b.at).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.at = now
	if b.tokens < cost {
		return false
	}
	b.tokens -= cost
	return true
}

// Sweep removes idle buckets to bound memory.
func (l *Limiter) Sweep(olderThan time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, b := range l.buckets {
		if time.Since(b.at) > olderThan {
			delete(l.buckets, k)
		}
	}
}

// ClientIP extracts the remote address without trusting proxy headers.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// SafePath joins base and name, rejecting traversal outside base.
func SafePath(base, name string) (string, bool) {
	base = path.Clean(base)
	clean := path.Clean("/" + name)
	full := path.Join(base, clean)
	return full, full == base || strings.HasPrefix(full, base+"/")
}

// Middleware installs strict security headers and CORS restricted to allow-listed origins.
func Middleware(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range allowedOrigins {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data:; style-src 'self' 'unsafe-inline'")
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Add("Vary", "Origin")
			if allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
			// Only a real CORS preflight is answered here; a plain OPTIONS
			// request belongs to the application routes.
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(204)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
