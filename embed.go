// Package acs exposes assets that live at the repository root to the rest
// of the module. //go:embed can only reference files inside its own package
// directory, so assets stored at the module root (the distributable skill
// and the built frontend) are embedded here and re-exported.
package acs

import "embed"

// SkillFS holds the distributable skill sources under
// skills/agent-context-share (SKILL.md and scripts/acs-share.sh).
//
//go:embed skills/agent-context-share
var SkillFS embed.FS

// WebFS holds the built frontend output under web/dist (the Vite build
// products consumed by internal/web). The repository always contains
// web/dist/.gitkeep, so the embed resolves even before the frontend is
// built; the handlers degrade gracefully in that state.
//
//go:embed all:web/dist
var WebFS embed.FS
