package skill_test

// Integration tests: the full handler chain (via internal/api) against a
// real PostgreSQL, with the acs-share.sh script executed as a subprocess —
// exactly how an agent would drive it. They run only when
// ACS_TEST_DATABASE_URL is set (CI provides a service container; locally
// use the compose database). Every test gets its own schema. The test lives
// in the external skill_test package because internal/api embeds
// internal/skill.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ety001/agent-context-share/internal/api"
	"github.com/ety001/agent-context-share/internal/config"
	"github.com/ety001/agent-context-share/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// scriptPath locates acs-share.sh relative to this package directory.
const scriptPath = "../../skills/agent-context-share/scripts/acs-share.sh"

// env connects to the integration database, builds a migrated store on an
// isolated schema, wires the full handler chain and serves it on a local
// HTTP server. The server address is known before the handler is built so
// the config base URL (and with it the rendered install script) matches.
func env(t *testing.T, mutate func(*config.Config)) (serverURL string) {
	t.Helper()
	databaseURL := os.Getenv("ACS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACS_TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect admin pool: %v", err)
	}
	schema := "acs_test_" + randomSuffix(t)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("create schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	poolURL := withSearchPath(t, databaseURL, schema)
	st, err := store.New(ctx, poolURL)
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	serverURL = "http://" + listener.Addr().String()

	cfg := testConfig()
	cfg.BaseURL = serverURL
	if mutate != nil {
		mutate(cfg)
	}

	srv := &http.Server{
		Handler:           api.New(cfg, st, discardLogger()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	})
	return serverURL
}

// runScript executes acs-share.sh with the given arguments and stdin and
// returns the exit code, stdout and stderr.
func runScript(t *testing.T, args []string, stdin string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("sh", scriptPath)
	cmd.Args = append(cmd.Args, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run script: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

// randomSuffix returns a short random lowercase identifier for schema names.
func randomSuffix(t *testing.T) string {
	t.Helper()
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		t.Fatalf("generate random suffix: %v", err)
	}
	return hex.EncodeToString(buf[:])
}

// withSearchPath appends a search_path runtime parameter to a database URL.
func withSearchPath(t *testing.T, databaseURL, schema string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse ACS_TEST_DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func testConfig() *config.Config {
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	return &config.Config{
		ListenAddr:      "127.0.0.1:0",
		DatabaseURL:     "postgres://acs@127.0.0.1:5433/acs?sslmode=disable",
		BaseURL:         "http://localhost:8080",
		DailyMax:        config.DefaultDailyMax,
		IPHourlyMax:     config.DefaultIPHourlyMax,
		ShareTTL:        config.DefaultShareTTL,
		MaxContentBytes: config.DefaultMaxContentBytes,
		CleanupInterval: config.DefaultCleanupInterval,
		TrustedProxies:  []*net.IPNet{loopback},
		ClientIPHeader:  "X-Forwarded-For",
		IPHashKey:       bytes.Repeat([]byte{0x03}, 32),
		GAID:            "",
		GitHubURL:       config.DefaultGitHubURL,
		LogLevel:        "info",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

// TestScriptStdinShare runs the script in stdin mode and verifies the full
// contract: one URL line on stdout, exit 0, the share readable at
// /api/shares/{id}.
func TestScriptStdinShare(t *testing.T) {
	baseURL := env(t, nil)

	code, stdout, stderr := runScript(t, []string{"-u", baseURL, "-"}, "# hi from acs-share.sh\n")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	urlStr := strings.TrimRight(stdout, "\n")
	if strings.Count(stdout, "\n") != 1 || urlStr == "" {
		t.Fatalf("stdout = %q, want exactly one URL line", stdout)
	}
	if !strings.HasPrefix(urlStr, baseURL+"/share/") {
		t.Fatalf("url = %q, want it under %s/share/", urlStr, baseURL)
	}
	id := strings.TrimPrefix(urlStr, baseURL+"/share/")
	if len(id) != 8 {
		t.Fatalf("share id %q is not 8 characters", id)
	}

	resp, err := http.Get(baseURL + "/api/shares/" + id)
	if err != nil {
		t.Fatalf("get share: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("share status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode share body: %v", err)
	}
	if body.Content != "# hi from acs-share.sh\n" {
		t.Errorf("content = %q, want the stdin input", body.Content)
	}
}

// TestScriptFileShare runs the script in file mode.
func TestScriptFileShare(t *testing.T) {
	baseURL := env(t, nil)

	file := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(file, []byte("# note from file\n\nbody"), 0o600); err != nil {
		t.Fatalf("write note: %v", err)
	}

	code, stdout, stderr := runScript(t, []string{"-u", baseURL, file}, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	urlStr := strings.TrimRight(stdout, "\n")
	if strings.Count(stdout, "\n") != 1 || urlStr == "" {
		t.Fatalf("stdout = %q, want exactly one URL line", stdout)
	}
	// Read back through the API (the /share/ page is built in a later
	// stage); the URL must point at this server.
	if !strings.HasPrefix(urlStr, baseURL+"/share/") {
		t.Fatalf("url = %q, want it under %s/share/", urlStr, baseURL)
	}
	id := strings.TrimPrefix(urlStr, baseURL+"/share/")
	resp, err := http.Get(baseURL + "/api/shares/" + id)
	if err != nil {
		t.Fatalf("get share: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("share status = %d, want 200", resp.StatusCode)
	}
}

// TestScriptRateLimited covers the 429 contract with ACS_IP_HOURLY_MAX=1:
// the second run must exit 3, print nothing on stdout and mention
// retry_after on stderr.
func TestScriptRateLimited(t *testing.T) {
	baseURL := env(t, func(cfg *config.Config) { cfg.IPHourlyMax = 1 })

	code, _, stderr := runScript(t, []string{"-u", baseURL, "-"}, "# first\n")
	if code != 0 {
		t.Fatalf("first run exit = %d, want 0 (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runScript(t, []string{"-u", baseURL, "-"}, "# second\n")
	if code != 3 {
		t.Fatalf("second run exit = %d, want 3", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty on rate limit", stdout)
	}
	if !strings.Contains(stderr, "retry_after") {
		t.Errorf("stderr = %q, want it to mention retry_after", stderr)
	}
	if !strings.Contains(stderr, "429") {
		t.Errorf("stderr = %q, want it to mention 429", stderr)
	}
}

// TestScriptUsageErrors checks argument and input validation paths.
func TestScriptUsageErrors(t *testing.T) {
	baseURL := env(t, nil)

	// Unknown file.
	code, stdout, _ := runScript(t, []string{"-u", baseURL, "/definitely/not/here.md"}, "")
	if code != 1 {
		t.Errorf("missing file exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("missing file stdout = %q, want empty", stdout)
	}

	// Empty stdin.
	code, _, _ = runScript(t, []string{"-u", baseURL, "-"}, "")
	if code != 1 {
		t.Errorf("empty stdin exit = %d, want 1", code)
	}

	// Missing -u argument value.
	code, _, _ = runScript(t, []string{"-u"}, "")
	if code != 1 {
		t.Errorf("dangling -u exit = %d, want 1", code)
	}
}

// TestScriptNetworkError: unreachable service must exit 1.
func TestScriptNetworkError(t *testing.T) {
	env(t, nil) // keep the skip semantics identical to the other tests

	// Port 1 on loopback is closed; nothing else may claim it.
	code, stdout, _ := runScript(t, []string{"-u", "http://127.0.0.1:1", "-"}, "# unreachable\n")
	if code != 1 {
		t.Fatalf("unreachable exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
}

// TestInstallScriptEndToEnd downloads install.sh from the server and runs
// it against a fresh target directory, then uses the installed script to
// create a share.
func TestInstallScriptEndToEnd(t *testing.T) {
	baseURL := env(t, nil)

	resp, err := http.Get(baseURL + "/skill/install.sh")
	if err != nil {
		t.Fatalf("download install.sh: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("install.sh status = %d, want 200", resp.StatusCode)
	}
	scriptBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read install.sh: %v", err)
	}
	if !strings.Contains(string(scriptBytes), "BASE='"+baseURL+"'") {
		t.Fatalf("install.sh was not rendered with base URL %s", baseURL)
	}

	scriptFile := filepath.Join(t.TempDir(), "install.sh")
	if err := os.WriteFile(scriptFile, scriptBytes, 0o600); err != nil {
		t.Fatalf("write install.sh: %v", err)
	}

	target := filepath.Join(t.TempDir(), "skills")
	cmd := exec.Command("sh", scriptFile, target)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("run install.sh: %v (%s)", err, out.String())
	}

	skillScript := filepath.Join(target, "agent-context-share", "scripts", "acs-share.sh")
	info, err := os.Stat(skillScript)
	if err != nil {
		t.Fatalf("installed script missing: %v", err)
	}
	if info.Mode()&0o100 == 0 {
		t.Errorf("installed script mode = %v, want owner executable", info.Mode())
	}
	if _, err := os.Stat(filepath.Join(target, "agent-context-share", "SKILL.md")); err != nil {
		t.Errorf("installed SKILL.md missing: %v", err)
	}
	if !strings.Contains(out.String(), "agent-context-share") {
		t.Errorf("install output = %q, want it to name the install path", out.String())
	}

	// The installed script must work against the same server.
	code, stdout, stderr := runScript(t, []string{"-u", baseURL, "-"}, "# installed\n")
	if code != 0 {
		t.Fatalf("installed script exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), baseURL+"/share/") {
		t.Errorf("installed script stdout = %q, want a share URL", stdout)
	}
}

// TestSkillFilesThroughAPI checks the endpoints as mounted by the API mux,
// including the ServeMux redirect for unclean traversal paths.
func TestSkillFilesThroughAPI(t *testing.T) {
	baseURL := env(t, nil)

	resp, err := http.Get(baseURL + "/skill/install.sh")
	if err != nil {
		t.Fatalf("get install.sh: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("install.sh status = %d, want 200", resp.StatusCode)
	}

	resp2, err := http.Get(baseURL + "/skill/agent-context-share/SKILL.md")
	if err != nil {
		t.Fatalf("get SKILL.md: %v", err)
	}
	defer func() { _ = resp2.Body.Close() }()
	if resp2.StatusCode != http.StatusOK {
		t.Errorf("SKILL.md status = %d, want 200", resp2.StatusCode)
	}

	// net/http keeps the dot segments in the request line; ServeMux answers
	// with a redirect to the cleaned path, which must not be a skill file.
	client := &http.Client{}
	resp3, err := client.Get(baseURL + "/skill/agent-context-share/../go.mod")
	if err != nil {
		t.Fatalf("get traversal path: %v", err)
	}
	defer func() { _ = resp3.Body.Close() }()
	body, _ := io.ReadAll(resp3.Body)
	if resp3.StatusCode != http.StatusNotFound {
		t.Errorf("traversal status = %d, want 404 (body %q)", resp3.StatusCode, body)
	}
	if bytes.Contains(body, []byte("module github.com")) {
		t.Error("traversal leaked go.mod contents")
	}
}

// TestScriptAllowSecretsPublishes: --allow-secrets skips the secret scan and
// posts content the scan would otherwise refuse; the stored content is
// unchanged.
func TestScriptAllowSecretsPublishes(t *testing.T) {
	baseURL := env(t, nil)

	content := "# incident note\n\ndatabase password = hunter2hunter2\n"
	code, stdout, stderr := runScript(t, []string{"--allow-secrets", "-u", baseURL, "-"}, content)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	urlStr := strings.TrimRight(stdout, "\n")
	if !strings.HasPrefix(urlStr, baseURL+"/share/") {
		t.Fatalf("url = %q, want it under %s/share/", urlStr, baseURL)
	}

	id := strings.TrimPrefix(urlStr, baseURL+"/share/")
	resp, err := http.Get(baseURL + "/api/shares/" + id)
	if err != nil {
		t.Fatalf("get share: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("share status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode share body: %v", err)
	}
	if body.Content != content {
		t.Errorf("content = %q, want the stdin input", body.Content)
	}
}

// TestScriptCleanTechnicalDocPublishes: a realistic document with near-miss
// wording passes the scan and is posted unmodified (201 contract intact).
func TestScriptCleanTechnicalDocPublishes(t *testing.T) {
	baseURL := env(t, nil)

	code, _, stderr := runScript(t, []string{"--check", "-"}, cleanTechnicalDoc)
	if code != 0 {
		t.Fatalf("--check exit = %d, want 0 (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runScript(t, []string{"-u", baseURL, "-"}, cleanTechnicalDoc)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	urlStr := strings.TrimRight(stdout, "\n")
	if !strings.HasPrefix(urlStr, baseURL+"/share/") {
		t.Fatalf("url = %q, want it under %s/share/", urlStr, baseURL)
	}

	id := strings.TrimPrefix(urlStr, baseURL+"/share/")
	resp, err := http.Get(baseURL + "/api/shares/" + id)
	if err != nil {
		t.Fatalf("get share: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("share status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode share body: %v", err)
	}
	if body.Content != cleanTechnicalDoc {
		t.Errorf("content = %q, want the stdin input", body.Content)
	}
}
