// Package cliskill holds the agent skill that ships inside the obs-mcp
// binary: how to use the commands safely (X-CLI-06).
package cliskill

import _ "embed"

// Name is the skill's name and the folder it is installed in.
const Name = "obsidian-cli"

// Skill is the skill's SKILL.md.
//
//go:embed skills/obsidian-cli/SKILL.md
var Skill []byte
