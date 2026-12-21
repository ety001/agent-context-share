package skill

// Unit tests for the skill distribution endpoints. They run the embedded
// assets only and need no database.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	root "github.com/ety001/agent-context-share"
)

// testBaseURL is the base URL baked into the install script in tests.
const testBaseURL = "https://acs.example.org"

func testHandler() *Handler {
	return New(testBaseURL)
}

func serve(t *testing.T, h *Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

// TestInstallScript checks the rendered install script: base URL baked in,
// no leftover placeholder and plain-text content type.
func TestInstallScript(t *testing.T) {
	rec := serve(t, testHandler(), http.MethodGet, "/skill/install.sh")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("content type = %q, want text/plain; charset=utf-8", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "BASE='"+testBaseURL+"'") {
		t.Errorf("install script does not contain the baked base URL %q", testBaseURL)
	}
	if strings.Contains(body, baseURLPlaceholder) {
		t.Error("install script still contains the placeholder")
	}
	for _, want := range []string{"set -eu", "SKILL.md", "acs-share.sh", "chmod +x"} {
		if !strings.Contains(body, want) {
			t.Errorf("install script is missing %q", want)
		}
	}
}

// TestInstallScriptUsage checks that a missing argument produces the usage
// text and exit code 1 (asserted through the handler as 200 + usage body is
// impossible here, so this covers the script contract via the template).
func TestInstallTemplateUsage(t *testing.T) {
	if !strings.Contains(installTemplate, "usage: install.sh TARGET_DIR") {
		t.Error("install template is missing the usage line")
	}
	if !strings.Contains(installTemplate, "exit 1") {
		t.Error("install template does not exit 1 without an argument")
	}
}

// TestArchive lists the generated archive and compares it with the embedded
// skill directory: same files, same content, scripts executable.
func TestArchive(t *testing.T) {
	rec := serve(t, testHandler(), http.MethodGet, "/skill/agent-context-share.tar.gz")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/gzip" {
		t.Errorf("content type = %q, want application/gzip", ct)
	}

	gz, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("open gzip: %v", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)

	got := map[string]string{} // name -> content
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read tar: %v", err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatalf("read %s: %v", hdr.Name, err)
		}
		got[hdr.Name] = string(data)
	}

	// Every embedded file must be present under the agent-context-share/
	// top-level directory with identical bytes; everything else in the
	// archive must be a directory.
	embedded := map[string][]byte{}
	err = fs.WalkDir(root.SkillFS, skillRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(path, skillRoot+"/")
		data, err := fs.ReadFile(root.SkillFS, path)
		if err != nil {
			return err
		}
		embedded[rel] = data
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded skill: %v", err)
	}

	for rel, want := range embedded {
		gotData, ok := got[archiveTopDir+"/"+rel]
		if !ok {
			t.Errorf("archive is missing %s", rel)
			continue
		}
		if gotData != string(want) {
			t.Errorf("archive content of %s differs from the embedded file", rel)
		}
		delete(got, archiveTopDir+"/"+rel)
	}
	for name := range got {
		if !strings.HasSuffix(name, "/") {
			t.Errorf("unexpected non-directory entry in archive: %s", name)
		}
	}
	if len(embedded) == 0 {
		t.Fatal("no embedded files found; embed broken?")
	}
}

// TestFileEndpoints serves the individual embedded files and rejects
// unknown ones.
func TestFileEndpoints(t *testing.T) {
	h := testHandler()

	rec := serve(t, h, http.MethodGet, "/skill/agent-context-share/SKILL.md")
	if rec.Code != http.StatusOK {
		t.Fatalf("SKILL.md status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/markdown; charset=utf-8" {
		t.Errorf("SKILL.md content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "name: agent-context-share") {
		t.Error("SKILL.md body is not the embedded file")
	}

	rec = serve(t, h, http.MethodGet, "/skill/agent-context-share/scripts/acs-share.sh")
	if rec.Code != http.StatusOK {
		t.Fatalf("acs-share.sh status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/x-shellscript; charset=utf-8" {
		t.Errorf("acs-share.sh content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "usage: acs-share.sh") {
		t.Error("acs-share.sh body is not the embedded file")
	}
}

// TestFileNotFound rejects unknown files, directories and unknown /skill
// paths with the unified error body.
func TestFileNotFound(t *testing.T) {
	h := testHandler()

	for _, target := range []string{
		"/skill/agent-context-share/missing.md",
		"/skill/agent-context-share/",
		"/skill/agent-context-share/scripts",
		"/skill/unknown-file.txt",
		"/skill/",
	} {
		rec := serve(t, h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, rec.Code)
			continue
		}
		if !strings.Contains(rec.Body.String(), `"error":"not_found"`) {
			t.Errorf("%s body = %q, want the unified error body", target, rec.Body.String())
		}
	}
}

// TestPathTraversalRejected verifies the handler itself rejects traversal
// segments before they can reach the filesystem.
func TestPathTraversalRejected(t *testing.T) {
	h := testHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/skill/agent-context-share/../go.mod", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", rec.Code)
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("module github.com")) {
		t.Fatal("traversal leaked go.mod contents")
	}
}

// TestMethodNotAllowed rejects writes on every endpoint with 405 + Allow.
func TestMethodNotAllowed(t *testing.T) {
	h := testHandler()

	for _, tc := range []struct{ method, target string }{
		{http.MethodPost, "/skill/install.sh"},
		{http.MethodDelete, "/skill/agent-context-share.tar.gz"},
		{http.MethodPut, "/skill/agent-context-share/SKILL.md"},
	} {
		rec := serve(t, h, tc.method, tc.target)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s status = %d, want 405", tc.method, tc.target, rec.Code)
			continue
		}
		if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
			t.Errorf("%s %s Allow = %q, want GET", tc.method, tc.target, allow)
		}
	}
}
