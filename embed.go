// Package acs exposes assets that live at the repository root to the rest
// of the module. //go:embed can only reference files inside its own package
// directory, so assets stored at the module root (currently the distributable
// skill) are embedded here and re-exported.
package acs

import "embed"

// SkillFS holds the distributable skill sources under
// skills/agent-context-share (SKILL.md and scripts/acs-share.sh).
//
//go:embed skills/agent-context-share
var SkillFS embed.FS
