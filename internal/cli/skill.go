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

// skill prints the bundled agent skill, or installs it into a skills
// folder (X-CLI-06).
func (c *runner) skill(args []string) error {
	const usage = "usage: obs-mcp skill                    print the skill\n" +
		"       obs-mcp skill install [--dir DIR]  write it to DIR/" + cliskill.Name + "/SKILL.md (default ~/.claude/skills)"
	if len(args) == 0 {
		_, err := c.env.Stdout.Write(cliskill.Skill)
		return err
	}
	if args[0] != "install" {
		return usagef("unknown skill command %q\n%s", args[0], usage)
	}
	dir := ""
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
		default:
			return usagef("unexpected argument %q\n%s", a, usage)
		}
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return usagef("can't find the home folder (%v); pass --dir", err)
		}
		dir = filepath.Join(home, ".claude", "skills")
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
