// Package config loads node configuration from environment variables.
// Invalid values fall back to safe defaults instead of breaking the node
// (a negative session TTL or a zero heartbeat used to make it unusable).
package config

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Config holds every tunable of an AirBridge node.
type Config struct {
	DataDir        string
	HTTPAddr       string
	NodeName       string
	SessionTTL     time.Duration
	MaxUploadBytes int64
	CORSOrigins    []string
	RatePerSec     float64
	RateBurst      float64
	MaxConcurrent  int
	MaxAttempts    int
	StorageQuotaMB int64
	BeaconEnabled  bool
	BeaconPort     int
	HeartbeatSecs  int
}

// Load reads configuration; every value has a safe default and is clamped
// to a sane range.
func Load() Config {
	return Config{
		DataDir:        env("AIRBRIDGE_DATA_DIR", "./data"),
		HTTPAddr:       validAddr(env("AIRBRIDGE_HTTP_ADDR", "0.0.0.0:8080")),
		NodeName:       cleanName(env("AIRBRIDGE_NODE_NAME", "airbridge-node")),
		SessionTTL:     time.Duration(clamp(envInt("AIRBRIDGE_SESSION_TTL_HOURS", 12), 1, 720)) * time.Hour,
		MaxUploadBytes: int64(clamp(envInt("AIRBRIDGE_UPLOAD_MAX_BYTES", 524288000), 1024, 1<<31-1)),
		CORSOrigins:    envList("AIRBRIDGE_CORS_ORIGINS", "http://localhost:5173"),
		RatePerSec:     float64(clamp(envInt("AIRBRIDGE_RATE_PER_SEC", 8), 1, 10000)),
		RateBurst:      float64(clamp(envInt("AIRBRIDGE_RATE_BURST", 16), 1, 10000)),
		MaxConcurrent:  clamp(envInt("AIRBRIDGE_MAX_CONCURRENT_TRANSFERS", 2), 1, 16),
		MaxAttempts:    clamp(envInt("AIRBRIDGE_MAX_ATTEMPTS", 8), 1, 20),
		StorageQuotaMB: int64(clamp(envInt("AIRBRIDGE_STORAGE_QUOTA_MB", 2048), 1, 1<<20)),
		BeaconEnabled:  env("AIRBRIDGE_BEACON", "true") == "true",
		BeaconPort:     clamp(envInt("AIRBRIDGE_BEACON_PORT", 5387), 1, 65535),
		HeartbeatSecs:  clamp(envInt("AIRBRIDGE_HEARTBEAT_SECS", 30), 5, 3600),
	}
}

// CORSOriginsList returns the configured origins, trimmed.
func (c Config) CORSOriginsList() []string { return c.CORSOrigins }

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func validAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "0.0.0.0:8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return "0.0.0.0:8080"
	}
	if host != "" && net.ParseIP(host) == nil && host != "localhost" {
		return "0.0.0.0:8080"
	}
	return addr
}

func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '|' {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" {
		return "airbridge-node"
	}
	if runes := []rune(name); len(runes) > 64 {
		name = string(runes[:64])
	}
	return name
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envList(key, def string) []string {
	raw := env(key, def)
	out := []string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, strings.TrimRight(part, "/"))
		}
	}
	return out
}
