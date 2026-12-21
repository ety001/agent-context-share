// Package config loads and validates service configuration from
// ACS_-prefixed environment variables. Invalid values abort startup with an
// error that names the offending variable.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/textproto"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Defaults for every optional variable; see the deployment documentation for
// the full table.
const (
	DefaultListenAddr      = "127.0.0.1:8080"
	DefaultBaseURL         = "http://localhost:8080"
	DefaultDailyMax        = 100000
	DefaultIPHourlyMax     = 5
	DefaultShareTTL        = 24 * time.Hour
	DefaultMaxContentBytes = 65536
	DefaultCleanupInterval = 10 * time.Minute
	DefaultTrustedCIDRs    = "127.0.0.1/8,::1"
	DefaultClientIPHeader  = "X-Forwarded-For"
	DefaultGitHubURL       = "https://github.com/ety001/agent-context-share"
	DefaultLogLevel        = "info"

	// minIPHashKeyBytes is the minimum decoded length accepted for the HMAC
	// key used to hash client IP addresses.
	minIPHashKeyBytes = 16
)

// Config holds the validated runtime configuration of the service.
type Config struct {
	ListenAddr      string        // ACS_LISTEN_ADDR
	DatabaseURL     string        // ACS_DATABASE_URL (required)
	BaseURL         string        // ACS_BASE_URL, without a trailing slash
	DailyMax        int           // ACS_DAILY_MAX
	IPHourlyMax     int           // ACS_IP_HOURLY_MAX
	ShareTTL        time.Duration // ACS_SHARE_TTL
	MaxContentBytes int           // ACS_MAX_CONTENT_BYTES
	CleanupInterval time.Duration // ACS_CLEANUP_INTERVAL
	TrustedProxies  []*net.IPNet  // ACS_TRUSTED_PROXY_CIDRS, may be empty
	ClientIPHeader  string        // ACS_CLIENT_IP_HEADER
	IPHashKey       []byte        // ACS_IP_HASH_KEY decoded, random when unset
	GAID            string        // ACS_GA_ID, empty disables analytics
	GitHubURL       string        // ACS_GITHUB_URL
	LogLevel        string        // ACS_LOG_LEVEL: debug|info|warn|error

	// HSTS is true when BaseURL uses https and the server must emit
	// Strict-Transport-Security.
	HSTS bool
}

// Load reads configuration from the process environment.
func Load() (*Config, error) {
	return load(os.Getenv)
}

// envSource abstracts environment access so tests can supply their own map.
type envSource func(string) string

func load(getenv envSource) (*Config, error) {
	cfg := &Config{}

	var err error
	if cfg.ListenAddr, err = listenAddr(getenv); err != nil {
		return nil, err
	}
	if cfg.DatabaseURL, err = databaseURL(getenv); err != nil {
		return nil, err
	}
	if cfg.BaseURL, err = baseURL(getenv); err != nil {
		return nil, err
	}
	cfg.HSTS = strings.HasPrefix(strings.ToLower(cfg.BaseURL), "https://")
	if cfg.DailyMax, err = positiveInt(getenv, "ACS_DAILY_MAX", DefaultDailyMax); err != nil {
		return nil, err
	}
	if cfg.IPHourlyMax, err = positiveInt(getenv, "ACS_IP_HOURLY_MAX", DefaultIPHourlyMax); err != nil {
		return nil, err
	}
	if cfg.ShareTTL, err = positiveDuration(getenv, "ACS_SHARE_TTL", DefaultShareTTL); err != nil {
		return nil, err
	}
	if cfg.MaxContentBytes, err = positiveInt(getenv, "ACS_MAX_CONTENT_BYTES", DefaultMaxContentBytes); err != nil {
		return nil, err
	}
	if cfg.CleanupInterval, err = positiveDuration(getenv, "ACS_CLEANUP_INTERVAL", DefaultCleanupInterval); err != nil {
		return nil, err
	}
	if cfg.TrustedProxies, err = trustedCIDRs(getenv); err != nil {
		return nil, err
	}
	if cfg.ClientIPHeader, err = clientIPHeader(getenv); err != nil {
		return nil, err
	}
	if cfg.IPHashKey, err = ipHashKey(getenv); err != nil {
		return nil, err
	}
	cfg.GAID = strings.TrimSpace(getenv("ACS_GA_ID"))
	if cfg.GitHubURL, err = genericURL(getenv, "ACS_GITHUB_URL", DefaultGitHubURL); err != nil {
		return nil, err
	}
	if cfg.LogLevel, err = logLevel(getenv); err != nil {
		return nil, err
	}
	return cfg, nil
}

// listenAddr parses ACS_LISTEN_ADDR as host:port.
func listenAddr(getenv envSource) (string, error) {
	raw := orDefault(getenv("ACS_LISTEN_ADDR"), DefaultListenAddr)
	if _, port, err := net.SplitHostPort(raw); err != nil {
		return "", fmt.Errorf("ACS_LISTEN_ADDR: expected host:port, got %q", raw)
	} else if n, portErr := strconv.Atoi(port); portErr != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("ACS_LISTEN_ADDR: invalid port %q", port)
	}
	return raw, nil
}

// databaseURL reads the required ACS_DATABASE_URL.
func databaseURL(getenv envSource) (string, error) {
	raw := strings.TrimSpace(getenv("ACS_DATABASE_URL"))
	if raw == "" {
		return "", fmt.Errorf("ACS_DATABASE_URL: required, no PostgreSQL connection string set")
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "postgres://") && !strings.HasPrefix(lower, "postgresql://") {
		return "", fmt.Errorf("ACS_DATABASE_URL: must be a postgres:// or postgresql:// URL")
	}
	return raw, nil
}

// baseURL parses ACS_BASE_URL and strips a trailing slash.
func baseURL(getenv envSource) (string, error) {
	raw := orDefault(strings.TrimSpace(getenv("ACS_BASE_URL")), DefaultBaseURL)
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("ACS_BASE_URL: invalid URL %q", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("ACS_BASE_URL: scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("ACS_BASE_URL: missing host in %q", raw)
	}
	return strings.TrimSuffix(raw, "/"), nil
}

// positiveInt parses an optional positive integer variable.
func positiveInt(getenv envSource, key string, def int) (int, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q", key, raw)
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s: must be a positive integer, got %d", key, n)
	}
	return n, nil
}

// positiveDuration parses an optional positive duration variable.
func positiveDuration(getenv envSource, key string, def time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q", key, raw)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: must be a positive duration, got %s", key, d)
	}
	return d, nil
}

// trustedCIDRs parses ACS_TRUSTED_PROXY_CIDRS as a comma-separated CIDR list.
// The literal value "none" disables proxy trust. Unset or empty yields the
// loopback default.
func trustedCIDRs(getenv envSource) ([]*net.IPNet, error) {
	raw := strings.TrimSpace(getenv("ACS_TRUSTED_PROXY_CIDRS"))
	if raw == "" {
		raw = DefaultTrustedCIDRs
	}
	if strings.EqualFold(raw, "none") {
		return nil, nil
	}
	var out []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("ACS_TRUSTED_PROXY_CIDRS: empty entry in %q", raw)
		}
		ipNet, err := parseCIDROrIP(entry)
		if err != nil {
			return nil, fmt.Errorf("ACS_TRUSTED_PROXY_CIDRS: %v", err)
		}
		out = append(out, ipNet)
	}
	return out, nil
}

// parseCIDROrIP accepts either a CIDR block or a bare IP address.
func parseCIDROrIP(entry string) (*net.IPNet, error) {
	if strings.Contains(entry, "/") {
		_, ipNet, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q", entry)
		}
		return ipNet, nil
	}
	ip := net.ParseIP(entry)
	if ip == nil {
		return nil, fmt.Errorf("invalid CIDR or IP %q", entry)
	}
	bits := 32
	if ip.To4() == nil {
		bits = 128
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}, nil
}

// clientIPHeader validates ACS_CLIENT_IP_HEADER.
func clientIPHeader(getenv envSource) (string, error) {
	raw := orDefault(strings.TrimSpace(getenv("ACS_CLIENT_IP_HEADER")), DefaultClientIPHeader)
	if strings.ContainsFunc(raw, func(r rune) bool { return r == ' ' || r == '\t' || r < 0x20 || r == 0x7f }) {
		return "", fmt.Errorf("ACS_CLIENT_IP_HEADER: invalid header name %q", raw)
	}
	return textproto.CanonicalMIMEHeaderKey(raw), nil
}

// ipHashKey decodes ACS_IP_HASH_KEY from hex; when unset a random key is
// generated (hashes then change across restarts).
func ipHashKey(getenv envSource) ([]byte, error) {
	raw := strings.TrimSpace(getenv("ACS_IP_HASH_KEY"))
	if raw == "" {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("ACS_IP_HASH_KEY: random key generation failed: %v", err)
		}
		return key, nil
	}
	key, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("ACS_IP_HASH_KEY: not a valid hex string")
	}
	if len(key) < minIPHashKeyBytes {
		return nil, fmt.Errorf("ACS_IP_HASH_KEY: decoded key is %d bytes, need at least %d", len(key), minIPHashKeyBytes)
	}
	return key, nil
}

// genericURL validates an optional http(s) URL variable.
func genericURL(getenv envSource, key, def string) (string, error) {
	raw := orDefault(strings.TrimSpace(getenv(key)), def)
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s: invalid URL %q", key, raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%s: scheme must be http or https, got %q", key, u.Scheme)
	}
	return strings.TrimSuffix(raw, "/"), nil
}

// logLevel validates ACS_LOG_LEVEL.
func logLevel(getenv envSource) (string, error) {
	raw := strings.ToLower(orDefault(strings.TrimSpace(getenv("ACS_LOG_LEVEL")), DefaultLogLevel))
	switch raw {
	case "debug", "info", "warn", "error":
		return raw, nil
	default:
		return "", fmt.Errorf("ACS_LOG_LEVEL: must be one of debug, info, warn, error, got %q", raw)
	}
}

// orDefault returns def when raw is empty.
func orDefault(raw, def string) string {
	if raw == "" {
		return def
	}
	return raw
}
