// Package assets embeds the skills and the AGENTS.md block installed by `loom sync`.
package assets

import "embed"

// FS holds agents_block.md and skills/<name>/SKILL.md.
//
//go:embed agents_block.md skills
var FS embed.FS
