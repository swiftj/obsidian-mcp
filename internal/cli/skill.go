package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	cliskill "github.com/swiftj/obsidian-mcp/plugin/cli"
)

// skillAgents maps an agent's name to its personal skills folder, below
// the home folder. Each reads <folder>/<skill name>/SKILL.md.
var skillAgents = map[string][]string{
	"claude":      {".claude", "skills"},
	"claude-code": {".claude", "skills"},
	"codex":       {".codex", "skills"},
	"agy":         {".gemini", "antigravity", "skills"},
	"antigravity": {".gemini", "antigravity", "skills"},
}

// skillDir is the skills folder of the named agent.
func (c *runner) skillDir(agent string) (string, error) {
	if agent == "codex" {
		if d := c.env.Getenv("CODEX_HOME"); d != "" {
			return filepath.Join(d, "skills"), nil
		}
	}
	home := c.env.Getenv("HOME")
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", usagef("can't find the home folder (%v); pass --dir", err)
		}
		home = h
	}
	return filepath.Join(append([]string{home}, skillAgents[agent]...)...), nil
}

// skill prints the bundled agent skill, or installs it into a skills
// folder (X-CLI-06).
func (c *runner) skill(args []string) error {
	const usage = "usage: obs-mcp skill                          print the skill\n" +
		"       obs-mcp skill install [AGENT] [--dir DIR]\n" +
		"         AGENT  claude (default; ~/.claude/skills), codex (~/.codex/skills)\n" +
		"                or agy (Antigravity; ~/.gemini/antigravity/skills)\n" +
		"         --dir  any other skills folder; writes DIR/" + cliskill.Name + "/SKILL.md"
	if len(args) == 0 {
		_, err := c.env.Stdout.Write(cliskill.Skill)
		return err
	}
	if args[0] != "install" {
		return usagef("unknown skill command %q\n%s", args[0], usage)
	}
	dir, agent := "", ""
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dir" || a == "-dir":
			if i++; i == len(args) {
				return usagef("--dir needs a folder\n%s", usage)
			}
			dir = args[i]
		case strings.HasPrefix(a, "--dir="):
			dir = strings.TrimPrefix(a, "--dir=")
		case agent == "" && skillAgents[strings.ToLower(a)] != nil:
			agent = strings.ToLower(a)
		default:
			return usagef("unexpected argument %q\n%s", a, usage)
		}
	}
	if dir != "" && agent != "" {
		return usagef("give an agent or --dir, not both\n%s", usage)
	}
	if dir == "" {
		if agent == "" {
			agent = "claude"
		}
		d, err := c.skillDir(agent)
		if err != nil {
			return err
		}
		dir = d
	}
	file := filepath.Join(dir, cliskill.Name, "SKILL.md")
	old, err := os.ReadFile(file) //nolint:gosec // the skills folder the caller named
	verb := "Updated"
	switch {
	case errors.Is(err, fs.ErrNotExist):
		verb = "Installed"
	case err != nil:
		return err
	case bytes.Equal(old, cliskill.Skill):
		_, err := fmt.Fprintf(c.env.Stdout, "%s is already up to date.\n", file)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // skills are meant to be readable
		return err
	}
	if err := os.WriteFile(file, cliskill.Skill, 0o644); err != nil { //nolint:gosec // as above
		return err
	}
	_, err = fmt.Fprintf(c.env.Stdout, "%s the %s skill: %s\n", verb, cliskill.Name, file)
	return err
}
