// Package config loads node configuration from environment variables.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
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
	SeedPeers      []string
	BeaconEnabled  bool
	BeaconPort     int
	HeartbeatSecs  int
}

// Load reads configuration; every value has a safe default.
func Load() Config {
	return Config{
		DataDir:        env("AIRBRIDGE_DATA_DIR", "./data"),
		HTTPAddr:       env("AIRBRIDGE_HTTP_ADDR", "0.0.0.0:8080"),
		NodeName:       env("AIRBRIDGE_NODE_NAME", "airbridge-node"),
		SessionTTL:     time.Duration(envInt("AIRBRIDGE_SESSION_TTL_HOURS", 12)) * time.Hour,
		MaxUploadBytes: int64(envInt("AIRBRIDGE_UPLOAD_MAX_BYTES", 524288000)),
		CORSOrigins:    envList("AIRBRIDGE_CORS_ORIGINS", "http://localhost:5173"),
		RatePerSec:     float64(envInt("AIRBRIDGE_RATE_PER_SEC", 8)),
		RateBurst:      float64(envInt("AIRBRIDGE_RATE_BURST", 16)),
		MaxConcurrent:  envInt("AIRBRIDGE_MAX_CONCURRENT_TRANSFERS", 2),
		MaxAttempts:    envInt("AIRBRIDGE_MAX_ATTEMPTS", 8),
		StorageQuotaMB: int64(envInt("AIRBRIDGE_STORAGE_QUOTA_MB", 2048)),
		SeedPeers:      envList("AIRBRIDGE_SEED_PEERS", ""),
		BeaconEnabled:  env("AIRBRIDGE_BEACON", "true") == "true",
		BeaconPort:     envInt("AIRBRIDGE_BEACON_PORT", 5387),
		HeartbeatSecs:  envInt("AIRBRIDGE_HEARTBEAT_SECS", 30),
	}
}

// CORSOriginsList returns the configured origins, trimmed.
func (c Config) CORSOriginsList() []string { return c.CORSOrigins }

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
