package skill_test

// Unit tests for the pre-publish secret scan in acs-share.sh. They run the
// script as a subprocess but never need a server: the scan happens before
// any network access, which the unreachable-endpoint case below proves.

import (
	"strconv"
	"strings"
	"testing"
)

// secretFixture is one scan pattern name with a content snippet that must
// trip exactly that pattern and the line the match sits on.
type secretFixture struct {
	name    string
	content string
	line    int
}

// secretFixtures covers every high-confidence pattern of the scan. Values
// are deliberately fake and shaped so that only the named pattern fires.
func secretFixtures() []secretFixture {
	return []secretFixture{
		{"private_key_block", "\n-----BEGIN RSA PRIVATE KEY-----\n", 2},
		{"aws_access_key_id", "aws id AKIAIOSFODNN7EXAMPLE more\n", 1},
		{"github_token", "token ghp_1234567890abcdefghij12\n", 1},
		{"slack_token", "slack xoxb-123456-slacktoken\n", 1},
		{"stripe_live_key", "card key sk_live_abc123def456\n", 1},
		{"google_api_key", "AIzaSyA1234567890abcdefghijklmnopqrstu\n", 1},
		{"cloudflare_token", "cfk_v1_abcdefghij1234567890\n", 1},
		{"jwt_token", "auth eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig\n", 1},
		{"bearer_header", "Authorization: Bearer abcdefghijklmnopqrstuvwxyz12\n", 1},
		{"credential_assignment", "database password = hunter2hunter2\n", 1},
	}
}

// cleanTechnicalDoc is a realistic document full of near-miss wording that
// must NOT trip the scan: the words token/password/secret in prose, a
// placeholder behind "Bearer", version numbers and an email-style alias.
const cleanTechnicalDoc = `# Deployment notes

The service runs behind a reverse proxy; clients authenticate with a bearer
token (see RFC 6750). The word "Bearer" followed by a placeholder like
Bearer <token> is not a credential. Configuration keys are read from the
environment: password is optional, token is optional, secret_key is optional.

Version numbers like 1.2.3.4 appear in changelogs. Contact the admin via the
admin@ alias in the internal directory.

## Config reference

| key | default |
|---|---|
| listen | :8080 |

secret_key defaults to unset; token timeout is 3600 seconds.

Sanitized config lines use the placeholder convention and must pass:
db_password: <secret>
api_token = <secret>
Slack webhook token: ` + "`<secret>`" + `.
`

// TestScriptCheckDetectsEachSecretPattern: with --check, every fixture exits
// 4, prints nothing on stdout and names its pattern and line on stderr.
func TestScriptCheckDetectsEachSecretPattern(t *testing.T) {
	for _, fx := range secretFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			code, stdout, stderr := runScript(t, []string{"--check", "-"}, fx.content)
			if code != 4 {
				t.Fatalf("exit = %d, want 4 (stderr: %s)", code, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, fx.name) {
				t.Errorf("stderr = %q, want it to name the pattern %q", stderr, fx.name)
			}
			if !strings.Contains(stderr, "at line "+strconv.Itoa(fx.line)) {
				t.Errorf("stderr = %q, want it to report line %d", stderr, fx.line)
			}
			// The matched text itself must not be echoed back.
			trimmed := strings.TrimSpace(fx.content)
			if strings.Contains(stderr, trimmed) {
				t.Errorf("stderr = %q, must not repeat the matched text", stderr)
			}
		})
	}
}

// TestScriptCheckCleanTechnicalDoc: near-miss wording must pass with exit 0.
func TestScriptCheckCleanTechnicalDoc(t *testing.T) {
	code, stdout, stderr := runScript(t, []string{"--check", "-"}, cleanTechnicalDoc)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if strings.Contains(stderr, "secret detected") {
		t.Errorf("stderr = %q, want no hit reports", stderr)
	}
}

// TestScriptCheckRepoDocs: the skill's own documentation is part of the
// no-false-positive contract — both files must pass the scan. make skill
// asserts the same thing outside of Go tests.
func TestScriptCheckRepoDocs(t *testing.T) {
	for _, doc := range []string{
		"../../skills/agent-context-share/SKILL.md",
		"../../README.md",
	} {
		code, stdout, stderr := runScript(t, []string{"--check", doc}, "")
		if code != 0 {
			t.Errorf("%s: exit = %d, want 0 (stderr: %s)", doc, code, stderr)
		}
		if stdout != "" {
			t.Errorf("%s: stdout = %q, want empty", doc, stdout)
		}
	}
}

// TestScriptPublishBlockedBeforeNetwork: a plain publish with a secret in
// the content must exit 4 without attempting the request — the endpoint here
// is a closed port, so any network attempt would surface as exit 1 instead.
func TestScriptPublishBlockedBeforeNetwork(t *testing.T) {
	code, stdout, stderr := runScript(t, []string{"-u", "http://127.0.0.1:1", "-"}, "database password = hunter2hunter2\n")
	if code != 4 {
		t.Fatalf("exit = %d, want 4 (exit 1 would mean the request was attempted) (stderr: %s)", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "refusing to post") {
		t.Errorf("stderr = %q, want the refusal hint", stderr)
	}
	if !strings.Contains(stderr, "credential_assignment") {
		t.Errorf("stderr = %q, want the matched pattern name", stderr)
	}
}

// TestScriptAllowSecretsFlagParsesOnlyWithPublish: --allow-secrets alone
// must not weaken --check — the scan still runs and still refuses.
func TestScriptAllowSecretsFlagParsesOnlyWithPublish(t *testing.T) {
	code, _, stderr := runScript(t, []string{"--check", "--allow-secrets", "-"}, "database password = hunter2hunter2\n")
	if code != 4 {
		t.Fatalf("exit = %d, want 4 (--check overrides --allow-secrets) (stderr: %s)", code, stderr)
	}
	if strings.Contains(stderr, "refusing to post") {
		t.Errorf("stderr = %q, want scan-only diagnostics in --check mode", stderr)
	}
}

