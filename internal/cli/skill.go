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

// skillOrder lists the agents that "all" looks for.
var skillOrder = []struct{ name, title string }{
	{"claude", "Claude Code"},
	{"codex", "Codex"},
	{"agy", "Antigravity"},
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
		"                agy (Antigravity; ~/.gemini/antigravity/skills), or\n" +
		"                all: each of those found on this machine\n" +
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
		case agent == "" && (strings.EqualFold(a, "all") || skillAgents[strings.ToLower(a)] != nil):
			agent = strings.ToLower(a)
		default:
			return usagef("unexpected argument %q\n%s", a, usage)
		}
	}
	if dir != "" && agent != "" {
		return usagef("give an agent or --dir, not both\n%s", usage)
	}
	if agent == "all" {
		return c.installAll()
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
	return c.installSkill(dir)
}

// installAll installs the skill for every agent found on this machine: one
// whose own folder, the parent of its skills folder, exists.
func (c *runner) installAll() error {
	found := 0
	for _, a := range skillOrder {
		dir, err := c.skillDir(a.name)
		if err != nil {
			return err
		}
		if st, err := os.Stat(filepath.Dir(dir)); err != nil || !st.IsDir() {
			if _, err := fmt.Fprintf(c.env.Stdout, "%s: not found (%s), skipped.\n", a.title, filepath.Dir(dir)); err != nil {
				return err
			}
			continue
		}
		found++
		if _, err := fmt.Fprintf(c.env.Stdout, "%s: ", a.title); err != nil {
			return err
		}
		if err := c.installSkill(dir); err != nil {
			return err
		}
	}
	if found == 0 {
		return errors.New("found no Claude Code, Codex or Antigravity folder; name an agent (obs-mcp skill install claude) or pass --dir")
	}
	return nil
}

// installSkill writes the skill to dir/<name>/SKILL.md.
func (c *runner) installSkill(dir string) error {
	if err := c.removeOldSkill(dir); err != nil {
		return err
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

// removeOldSkill deletes the copy of this skill installed under its old
// name, so an upgrade doesn't leave two. Other projects ship a skill of
// that name for a different tool, so only a SKILL.md that is ours, by its
// name line and its mention of obs-mcp, is removed.
func (c *runner) removeOldSkill(dir string) error {
	folder := filepath.Join(dir, cliskill.OldName)
	file := filepath.Join(folder, "SKILL.md")
	b, err := os.ReadFile(file) //nolint:gosec // the skills folder the caller named
	if err != nil {
		return nil //nolint:nilerr // nothing there to remove
	}
	head, _, _ := strings.Cut(strings.TrimPrefix(string(b), "---\n"), "\n---")
	if !strings.Contains(head, "name: "+cliskill.OldName+"\n") || !strings.Contains(head, "obs-mcp") {
		return nil
	}
	if err := os.Remove(file); err != nil {
		return err
	}
	_ = os.Remove(folder) // only when nothing else is in it
	_, err = fmt.Fprintf(c.env.Stdout, "Removed the old %s skill: %s\n", cliskill.OldName, file)
	return err
}
