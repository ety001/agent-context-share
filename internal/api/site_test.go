package api

import (
	"net/http"
	"testing"
)

func TestSiteReturnsConfigurationFacts(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	rec := do(t, h, http.MethodGet, "/api/site")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store, no-transform" {
		t.Fatalf("cache control = %q, want no-store, no-transform", cc)
	}

	body := decodeBody(t, rec)
	if body["base_url"] != "http://localhost:8080" {
		t.Fatalf("base_url = %v", body["base_url"])
	}
	if body["github_url"] != "https://github.com/ety001/agent-context-share" {
		t.Fatalf("github_url = %v", body["github_url"])
	}
	if body["ga_enabled"] != false {
		t.Fatalf("ga_enabled = %v, want false for an empty ACS_GA_ID", body["ga_enabled"])
	}

	limits, ok := body["limits"].(map[string]any)
	if !ok {
		t.Fatalf("limits missing or malformed: %v", body["limits"])
	}
	if limits["daily_max"] != float64(100000) {
		t.Fatalf("daily_max = %v", limits["daily_max"])
	}
	if limits["ip_hourly_max"] != float64(5) {
		t.Fatalf("ip_hourly_max = %v", limits["ip_hourly_max"])
	}
	if limits["share_ttl_seconds"] != float64(86400) {
		t.Fatalf("share_ttl_seconds = %v", limits["share_ttl_seconds"])
	}
	if limits["max_content_bytes"] != float64(65536) {
		t.Fatalf("max_content_bytes = %v", limits["max_content_bytes"])
	}
}

func TestSiteGAEnabledFlagFollowsConfig(t *testing.T) {
	cfg := testConfig()
	cfg.GAID = "G-TESTID"
	h := New(cfg, nil, discardLogger())
	rec := do(t, h, http.MethodGet, "/api/site")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["ga_enabled"] != true {
		t.Fatalf("ga_enabled = %v, want true when ACS_GA_ID is set", body["ga_enabled"])
	}
}

func TestSiteRejectsNonGet(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	rec := do(t, h, http.MethodPost, "/api/site")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("allow = %q, want GET", allow)
	}
}
