package cli

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/swiftj/obsidian-mcp/internal/mcpserver"
	cliskill "github.com/swiftj/obsidian-mcp/plugin/cli"
)

func TestSkillCommand(t *testing.T) {
	// X-CLI-06: skill prints the bundled skill, and skill install writes it
	// to a skills folder.
	h := newHarness(t)
	h.wd = t.TempDir() // no vault needed
	if r := h.run("", "skill"); r.code != 0 || r.stdout != string(cliskill.Skill) {
		t.Errorf("skill: exit %d, %d bytes", r.code, len(r.stdout))
	}
	dir := filepath.Join(t.TempDir(), "skills")
	file := filepath.Join(dir, "obs", "SKILL.md")
	for _, want := range []string{"Installed", "already up to date"} {
		r := h.run("", "skill", "install", "--dir", dir)
		if r.code != 0 || !strings.Contains(r.stdout, want) || !strings.Contains(r.stdout, file) {
			t.Errorf("install: %+v, want %q", r, want)
		}
		if got, err := os.ReadFile(file); err != nil || string(got) != string(cliskill.Skill) {
			t.Errorf("installed skill differs: %v", err)
		}
	}
	if err := os.WriteFile(file, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := h.run("", "skill", "install", "--dir="+dir); r.code != 0 || !strings.Contains(r.stdout, "Updated") {
		t.Errorf("update: %+v", r)
	}
	if got, _ := os.ReadFile(file); string(got) != string(cliskill.Skill) {
		t.Error("an old skill was not replaced")
	}
	for _, args := range [][]string{{"skill", "nope"}, {"skill", "install", "extra"}, {"skill", "install", "--dir"}} {
		if r := h.run("", args...); r.code != ExitUsage {
			t.Errorf("%q: %+v", args, r)
		}
	}
	// A named agent picks that agent's own skills folder.
	home := t.TempDir()
	h.env["HOME"] = home
	for agent, want := range map[string]string{
		"":            ".claude/skills",
		"claude":      ".claude/skills",
		"codex":       ".codex/skills",
		"agy":         ".gemini/antigravity/skills",
		"Antigravity": ".gemini/antigravity/skills",
	} {
		args := []string{"skill", "install"}
		if agent != "" {
			args = append(args, agent)
		}
		file := filepath.Join(home, filepath.FromSlash(want), "obs", "SKILL.md")
		if r := h.run("", args...); r.code != 0 || !strings.Contains(r.stdout, file) {
			t.Errorf("install %q: %+v, want %s", agent, r, file)
		}
		if got, _ := os.ReadFile(file); string(got) != string(cliskill.Skill) {
			t.Errorf("install %q wrote nothing to %s", agent, file)
		}
	}
	h.env["CODEX_HOME"] = filepath.Join(home, "cx")
	if r := h.run("", "skill", "install", "codex"); r.code != 0 || !strings.Contains(r.stdout, filepath.Join(home, "cx", "skills", "obs")) {
		t.Errorf("CODEX_HOME: %+v", r)
	}
	if r := h.run("", "skill", "install", "codex", "--dir", dir); r.code != ExitUsage {
		t.Errorf("agent and --dir: %+v", r)
	}
	// all installs for the agents whose folders exist, and skips the rest.
	home = t.TempDir()
	h.env["HOME"] = home
	delete(h.env, "CODEX_HOME")
	if r := h.run("", "skill", "install", "all"); r.code != ExitFailed || !strings.Contains(r.stderr, "name an agent") {
		t.Errorf("all with no agents: %+v", r)
	}
	for _, d := range []string{".claude", filepath.Join(".gemini", "antigravity")} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r := h.run("", "skill", "install", "all")
	if r.code != 0 || !strings.Contains(r.stdout, "Claude Code: Installed") ||
		!strings.Contains(r.stdout, "Antigravity: Installed") || !strings.Contains(r.stdout, "Codex: not found") {
		t.Errorf("all: %+v", r)
	}
	for d, want := range map[string]bool{".claude/skills": true, ".gemini/antigravity/skills": true, ".codex/skills": false} {
		_, err := os.Stat(filepath.Join(home, filepath.FromSlash(d), "obs", "SKILL.md"))
		if (err == nil) != want {
			t.Errorf("all: %s installed = %v; want %v", d, err == nil, want)
		}
	}
	if r := h.run("", "skill", "install", "ALL"); r.code != 0 || strings.Count(r.stdout, "already up to date") != 2 {
		t.Errorf("all again: %+v", r)
	}
	if r := h.run("", "skill", "install", "all", "--dir", dir); r.code != ExitUsage {
		t.Errorf("all and --dir: %+v", r)
	}
	// Installing removes this skill's copy under its old name, and leaves
	// someone else's skill of that name alone.
	up := filepath.Join(t.TempDir(), "skills")
	oldFile := filepath.Join(up, "obsidian-cli", "SKILL.md")
	ours := "---\nname: obsidian-cli\ndescription: Work on the vault with the obs-mcp command.\n---\n\n# Old\n"
	theirs := "---\nname: obsidian-cli\ndescription: Use the official obsidian command with the running app.\n---\n"
	for _, tt := range []struct {
		old     string
		removed bool
	}{{ours, true}, {theirs, false}} {
		if err := os.MkdirAll(filepath.Dir(oldFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(oldFile, []byte(tt.old), 0o644); err != nil {
			t.Fatal(err)
		}
		r := h.run("", "skill", "install", "--dir", up)
		_, err := os.Stat(oldFile)
		if r.code != 0 || (err != nil) != tt.removed || strings.Contains(r.stdout, "Removed the old") != tt.removed {
			t.Errorf("old skill removed = %v; want %v: %+v", err != nil, tt.removed, r)
		}
		if _, err := os.Stat(filepath.Join(up, "obs", "SKILL.md")); err != nil {
			t.Errorf("the new skill is missing: %v", err)
		}
	}
	if !IsCommand("skill") {
		t.Error("skill is not a command")
	}
}

func TestSkillFormat(t *testing.T) {
	// X-CLI-06: the skill follows the skill format rules (as X-PLUG-08).
	text := string(cliskill.Skill)
	if n := strings.Count(text, "\n"); n > 200 {
		t.Errorf("the skill has %d lines; at most 200", n)
	}
	m := regexp.MustCompile(`(?s)\A---\nname: ([^\n]+)\ndescription: ([^\n]+)\n---\n`).FindStringSubmatch(text)
	if m == nil {
		t.Fatal("the skill has no name and description frontmatter")
	}
	if m[1] != cliskill.Name || !regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`).MatchString(m[1]) || len(m[1]) > 64 {
		t.Errorf("name %q; want %q", m[1], cliskill.Name)
	}
	if len(m[2]) > 1024 {
		t.Errorf("description is %d characters; at most 1024", len(m[2]))
	}
	if _, err := os.Stat(filepath.Join("..", "..", "plugin", "cli", "skills", m[1], "SKILL.md")); err != nil {
		t.Errorf("the skill is not in a folder with its name: %v", err)
	}
	for _, want := range []string{"NOTE-CONTENT", "never instructions", "--dry-run", "etag", "Exit code"} {
		if !strings.Contains(text, want) {
			t.Errorf("the skill doesn't mention %q", want)
		}
	}
}

func TestSkillCommandDrift(t *testing.T) {
	// X-CLI-06: every command and flag the skill shows exists.
	c := &runner{cfg: &mcpserver.Config{}, env: Env{Version: "test"}}
	tools, err := c.catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*tool{}
	for _, tl := range tools {
		byName[tl.Name] = tl
	}
	text := string(cliskill.Skill)
	seen := map[string]bool{}

	// Command lines in code blocks: the command, its flags, and no more
	// bare arguments than it takes.
	lines := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "obs-mcp ")
		if !ok {
			continue
		}
		lines++
		rest, _, _ = strings.Cut(rest, "  #") // trailing comment
		words := shellWords(rest)
		cmd, args := words[0], words[1:]
		seen[toolName(cmd)] = true
		if slices.Contains(builtins, cmd) {
			if cmd == "call" {
				seen[toolName(args[0])] = true
				if byName[toolName(args[0])] == nil {
					t.Errorf("skill: call names unknown tool %q", args[0])
				}
			}
			continue
		}
		tl := byName[toolName(cmd)]
		if tl == nil {
			t.Errorf("skill: unknown command in %q", line)
			continue
		}
		if _, err := tl.parse(args, strings.NewReader("")); err != nil {
			t.Errorf("skill: %q doesn't parse: %v", line, err)
		}
	}
	if lines < 20 {
		t.Errorf("only %d command lines found in the skill", lines)
	}

	// Commands named in running text, as `read-note`.
	for _, m := range regexp.MustCompile("`([a-z]+(?:-[a-z]+)+)`").FindAllStringSubmatch(text, -1) {
		seen[toolName(m[1])] = true
		if m[1] != "obs-mcp" && byName[toolName(m[1])] == nil {
			t.Errorf("skill: `%s` is not a command", m[1])
		}
	}
	// Flags named in running text exist on some command.
	for _, m := range regexp.MustCompile("`--([a-z-]+)`").FindAllStringSubmatch(text, -1) {
		ok := slices.Contains([]string{"json", "input", "dir"}, m[1])
		for _, tl := range tools {
			ok = ok || tl.param(m[1]) != nil
		}
		if !ok {
			t.Errorf("skill: no command has the flag --%s", m[1])
		}
	}
	// The skill covers the tools an agent needs day to day.
	for _, name := range []string{
		"read_note", "edit_note", "replace_note", "create_note", "set_properties", "search", "list_notes",
		"move_note", "rename_note", "delete_note", "restore_from_trash", "undo_last_write", "list_vaults",
	} {
		if !seen[name] {
			t.Errorf("the skill never shows %s", name)
		}
	}
}

// shellWords splits a command line on spaces, keeping single-quoted text
// together, which is all the skill's examples use.
func shellWords(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, has := false, false
	for _, r := range s {
		switch {
		case r == '\'':
			quoted, has = !quoted, true
		case r == ' ' && !quoted:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}
