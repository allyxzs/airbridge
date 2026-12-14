package config

import "testing"

func TestLoadClampsInvalidValues(t *testing.T) {
	t.Setenv("AIRBRIDGE_SESSION_TTL_HOURS", "-5")
	t.Setenv("AIRBRIDGE_UPLOAD_MAX_BYTES", "0")
	t.Setenv("AIRBRIDGE_RATE_PER_SEC", "-1")
	t.Setenv("AIRBRIDGE_MAX_CONCURRENT_TRANSFERS", "0")
	t.Setenv("AIRBRIDGE_MAX_ATTEMPTS", "9999")
	t.Setenv("AIRBRIDGE_STORAGE_QUOTA_MB", "-2")
	t.Setenv("AIRBRIDGE_BEACON_PORT", "70000")
	t.Setenv("AIRBRIDGE_HEARTBEAT_SECS", "0")
	t.Setenv("AIRBRIDGE_HTTP_ADDR", "not-an-address")
	t.Setenv("AIRBRIDGE_NODE_NAME", "  node with spaces and a very long name that keeps going and going  ")
	c := Load()
	if c.SessionTTL <= 0 || c.MaxUploadBytes <= 0 || c.RatePerSec <= 0 || c.RateBurst <= 0 ||
		c.MaxConcurrent < 1 || c.MaxConcurrent > 16 || c.MaxAttempts < 1 || c.MaxAttempts > 20 ||
		c.StorageQuotaMB < 1 || c.BeaconPort < 1 || c.BeaconPort > 65535 || c.HeartbeatSecs < 5 {
		t.Fatalf("unclamped config: %+v", c)
	}
	if c.HTTPAddr != "0.0.0.0:8080" {
		t.Fatalf("invalid addr kept: %s", c.HTTPAddr)
	}
	if len(c.NodeName) > 64 {
		t.Fatalf("node name too long: %q", c.NodeName)
	}
}
