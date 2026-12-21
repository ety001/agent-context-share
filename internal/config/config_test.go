package config

import (
	"encoding/hex"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

// env returns an envSource backed by m.
func env(m map[string]string) envSource {
	return func(key string) string { return m[key] }
}

// baseEnv returns the minimal valid environment (required variable only).
func baseEnv() map[string]string {
	return map[string]string{
		"ACS_DATABASE_URL": "postgres://acs@127.0.0.1:5433/acs?sslmode=disable",
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(env(baseEnv()))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"ListenAddr", cfg.ListenAddr, DefaultListenAddr},
		{"BaseURL", cfg.BaseURL, DefaultBaseURL},
		{"DailyMax", cfg.DailyMax, DefaultDailyMax},
		{"IPHourlyMax", cfg.IPHourlyMax, DefaultIPHourlyMax},
		{"ShareTTL", cfg.ShareTTL, DefaultShareTTL},
		{"MaxContentBytes", cfg.MaxContentBytes, DefaultMaxContentBytes},
		{"CleanupInterval", cfg.CleanupInterval, DefaultCleanupInterval},
		{"ClientIPHeader", cfg.ClientIPHeader, DefaultClientIPHeader},
		{"GitHubURL", cfg.GitHubURL, DefaultGitHubURL},
		{"LogLevel", cfg.LogLevel, DefaultLogLevel},
		{"GAID", cfg.GAID, ""},
		{"HSTS", cfg.HSTS, false},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if len(cfg.IPHashKey) != 32 {
		t.Errorf("random IPHashKey length = %d, want 32", len(cfg.IPHashKey))
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Errorf("TrustedProxies count = %d, want 2 (IPv4 and IPv6 loopback)", len(cfg.TrustedProxies))
	}
}

func TestLoadFullOverride(t *testing.T) {
	m := map[string]string{
		"ACS_LISTEN_ADDR":         "0.0.0.0:9000",
		"ACS_DATABASE_URL":        "postgresql://acs@127.0.0.1:5433/acs",
		"ACS_BASE_URL":            "https://example.com/",
		"ACS_DAILY_MAX":           "10",
		"ACS_IP_HOURLY_MAX":       "2",
		"ACS_SHARE_TTL":           "30s",
		"ACS_MAX_CONTENT_BYTES":   "1024",
		"ACS_CLEANUP_INTERVAL":    "1m",
		"ACS_TRUSTED_PROXY_CIDRS": "10.0.0.0/8, 192.0.2.1",
		"ACS_CLIENT_IP_HEADER":    "x-real-ip",
		"ACS_IP_HASH_KEY":         hex.EncodeToString(make([]byte, 32)),
		"ACS_GA_ID":               "  G-TESTID  ",
		"ACS_GITHUB_URL":          "https://github.com/example/acs",
		"ACS_LOG_LEVEL":           "DEBUG",
	}
	cfg, err := load(env(m))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if cfg.ListenAddr != "0.0.0.0:9000" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr)
	}
	if cfg.BaseURL != "https://example.com" {
		t.Errorf("BaseURL = %q, want trailing slash stripped", cfg.BaseURL)
	}
	if !cfg.HSTS {
		t.Error("HSTS = false, want true for https base URL")
	}
	if cfg.DailyMax != 10 || cfg.IPHourlyMax != 2 || cfg.MaxContentBytes != 1024 {
		t.Errorf("limits not parsed: %v %v %v", cfg.DailyMax, cfg.IPHourlyMax, cfg.MaxContentBytes)
	}
	if cfg.ShareTTL != 30*time.Second || cfg.CleanupInterval != time.Minute {
		t.Errorf("durations not parsed: %v %v", cfg.ShareTTL, cfg.CleanupInterval)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Errorf("TrustedProxies count = %d, want 2", len(cfg.TrustedProxies))
	}
	if cfg.ClientIPHeader != "X-Real-Ip" {
		t.Errorf("ClientIPHeader = %q, want canonicalized X-Real-Ip", cfg.ClientIPHeader)
	}
	if cfg.GAID != "G-TESTID" {
		t.Errorf("GAID = %q, want trimmed value", cfg.GAID)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want lowercased value", cfg.LogLevel)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	_, err := load(env(map[string]string{}))
	if err == nil {
		t.Fatal("load succeeded without ACS_DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "ACS_DATABASE_URL") {
		t.Errorf("error %q does not name ACS_DATABASE_URL", err)
	}
}

func TestLoadInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		key  string
		val  string
	}{
		{"bad share TTL", "ACS_SHARE_TTL", "abc"},
		{"negative share TTL", "ACS_SHARE_TTL", "-1h"},
		{"zero share TTL", "ACS_SHARE_TTL", "0"},
		{"bad daily max", "ACS_DAILY_MAX", "abc"},
		{"zero daily max", "ACS_DAILY_MAX", "0"},
		{"bad ip hourly max", "ACS_IP_HOURLY_MAX", "5x"},
		{"bad content bytes", "ACS_MAX_CONTENT_BYTES", "-5"},
		{"bad cleanup interval", "ACS_CLEANUP_INTERVAL", "soon"},
		{"bad listen addr", "ACS_LISTEN_ADDR", "no-port"},
		{"bad port", "ACS_LISTEN_ADDR", "127.0.0.1:99999"},
		{"bad base url scheme", "ACS_BASE_URL", "ftp://example.com"},
		{"bad base url host", "ACS_BASE_URL", "http://"},
		{"bad trusted cidrs", "ACS_TRUSTED_PROXY_CIDRS", "10.0.0.0/33"},
		{"bad ip hash key", "ACS_IP_HASH_KEY", "not-hex!"},
		{"short ip hash key", "ACS_IP_HASH_KEY", "aabb"},
		{"bad log level", "ACS_LOG_LEVEL", "verbose"},
		{"bad github url", "ACS_GITHUB_URL", "git://example.com/x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := baseEnv()
			m[tc.key] = tc.val
			_, err := load(env(m))
			if err == nil {
				t.Fatalf("%s=%q accepted", tc.key, tc.val)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("error %q does not name %s", err, tc.key)
			}
		})
	}
}

func TestLoadNoHSTSForHTTP(t *testing.T) {
	m := baseEnv()
	m["ACS_BASE_URL"] = "http://localhost:8080"
	cfg, err := load(env(m))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if cfg.HSTS {
		t.Error("HSTS = true, want false for http base URL")
	}
}

func TestTrustedCIDRsNone(t *testing.T) {
	m := baseEnv()
	m["ACS_TRUSTED_PROXY_CIDRS"] = "none"
	cfg, err := load(env(m))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("TrustedProxies = %v, want empty for \"none\"", cfg.TrustedProxies)
	}
}

func TestTrustedCIDRsBareIP(t *testing.T) {
	m := baseEnv()
	m["ACS_TRUSTED_PROXY_CIDRS"] = "::1"
	cfg, err := load(env(m))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if len(cfg.TrustedProxies) != 1 {
		t.Fatalf("TrustedProxies count = %d, want 1", len(cfg.TrustedProxies))
	}
	if !cfg.TrustedProxies[0].Contains(net.ParseIP("::1")) {
		t.Error("trusted networks do not contain ::1")
	}
}

func TestIPHashKeyExplicit(t *testing.T) {
	raw := strings.Repeat("ab", 32) // 32 bytes of 0xaa
	m := baseEnv()
	m["ACS_IP_HASH_KEY"] = raw
	cfg, err := load(env(m))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	want, _ := hex.DecodeString(raw)
	if string(cfg.IPHashKey) != string(want) {
		t.Error("IPHashKey does not match the configured hex value")
	}
}

func TestRandomIPHashKeyDiffers(t *testing.T) {
	a, err := load(env(baseEnv()))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	b, err := load(env(baseEnv()))
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if string(a.IPHashKey) == string(b.IPHashKey) {
		t.Error("random keys from two loads are identical")
	}
}
