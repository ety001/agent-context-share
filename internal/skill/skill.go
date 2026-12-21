// Package skill serves the agent skill bundled with the binary: individual
// files from the embedded skill directory, a tar.gz archive of the whole
// skill and the generated install script. These endpoints back the
// one-line installation command shown on the front page.
package skill

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	_ "embed" // for the //go:embed install.sh.tmpl directive
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	root "github.com/ety001/agent-context-share"
	"github.com/ety001/agent-context-share/internal/httpx"
)

//go:embed install.sh.tmpl
var installTemplate string

// Route paths, the embedded skill root inside root.SkillFS and the archive
// top-level directory name.
const (
	installPath   = "/skill/install.sh"
	archivePath   = "/skill/agent-context-share.tar.gz"
	filesPrefix   = "/skill/agent-context-share/"
	skillRoot     = "skills/agent-context-share"
	archiveTopDir = "agent-context-share"

	// baseURLPlaceholder in the install script template is replaced with
	// the configured public base URL when the handler is built.
	baseURLPlaceholder = "__ACS_BASE_URL__"
)

// Handler serves the embedded skill files, the archive and the install
// script. It is mounted on /skill/.
type Handler struct {
	files       fs.FS
	archive     []byte
	installFile []byte
}

// New builds the handler from the embedded skill assets. The archive and
// the rendered install script are generated once per process.
func New(baseURL string) *Handler {
	files, err := fs.Sub(root.SkillFS, skillRoot)
	if err != nil {
		// Impossible: the //go:embed directive guarantees the root exists.
		panic("skill: embedded root " + skillRoot + " missing: " + err.Error())
	}
	archive, err := buildArchive(files)
	if err != nil {
		panic("skill: cannot build embedded archive: " + err.Error())
	}
	return &Handler{
		files:       files,
		archive:     archive,
		installFile: []byte(strings.ReplaceAll(installTemplate, baseURLPlaceholder, baseURL)),
	}
}

// ServeHTTP dispatches /skill/* requests to the three endpoints; every
// other path is a 404.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == installPath:
		h.install(w, r)
	case r.URL.Path == archivePath:
		h.serveArchive(w, r)
	case strings.HasPrefix(r.URL.Path, filesPrefix):
		h.file(w, r)
	default:
		notFound(w)
	}
}

// install handles GET /skill/install.sh: the install script with the
// service base URL baked in, served as plain text.
func (h *Handler) install(w http.ResponseWriter, r *http.Request) {
	if !h.getMethod(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(h.installFile)
}

// serveArchive handles GET /skill/agent-context-share.tar.gz: the skill
// directory as a gzip-compressed tar archive with an agent-context-share/
// top-level directory, generated once at startup.
func (h *Handler) serveArchive(w http.ResponseWriter, r *http.Request) {
	if !h.getMethod(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	_, _ = w.Write(h.archive)
}

// file handles GET /skill/agent-context-share/<file>: one file of the
// embedded skill directory. Only files that exist in the embed FS are
// served; unknown names, directories and anything outside the embedded
// tree get a 404.
func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	if !h.getMethod(w, r) {
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, filesPrefix)
	if rel == "" || !fs.ValidPath(rel) {
		notFound(w)
		return
	}
	f, err := h.files.Open(rel)
	if err != nil {
		notFound(w)
		return
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", fileContentType(rel))
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, info.Name(), time.Time{}, rs)
		return
	}
	_, _ = io.Copy(w, f)
}

// getMethod rejects non-GET requests with a 405 that advertises GET.
func (h *Handler) getMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", http.MethodGet)
	httpx.WriteJSON(w, http.StatusMethodNotAllowed, httpx.ErrorBody{
		Error:   "method_not_allowed",
		Message: "method not allowed, use GET",
	})
	return false
}

// notFound writes the unified JSON error body for unknown skill resources.
func notFound(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusNotFound, httpx.ErrorBody{
		Error:   "not_found",
		Message: "unknown skill resource",
	})
}

// fileContentType maps skill file names to response content types.
func fileContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".md"):
		return "text/markdown; charset=utf-8"
	case strings.HasSuffix(name, ".sh"):
		return "text/x-shellscript; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// buildArchive renders the skill tar.gz from the embedded FS with an
// agent-context-share/ top-level directory. Entries are written in lexical
// order with fixed modes and a zero timestamp, so output is deterministic.
// Executable mode is kept for shell scripts.
func buildArchive(fsys fs.FS) ([]byte, error) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	modTime := time.Unix(0, 0).UTC()

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		name := archiveTopDir + "/" + path
		if d.IsDir() {
			return tw.WriteHeader(&tar.Header{
				Typeflag: tar.TypeDir,
				Name:     name + "/",
				Mode:     0o755,
				ModTime:  modTime,
			})
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		mode := int64(0o644)
		if strings.HasSuffix(path, ".sh") {
			mode = 0o755
		}
		if err := tw.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg,
			Name:     name,
			Mode:     mode,
			Size:     int64(len(data)),
			ModTime:  modTime,
		}); err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gzw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
