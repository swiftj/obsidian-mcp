package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swiftj/obsidian-mcp/vault"
)

// lockedDir returns a folder nothing can be created in, as a sandbox
// leaves the home folder.
func lockedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil { //nolint:gosec // read-only on purpose
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) }) //nolint:gosec // so the test folder can be removed
	if f, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		_ = f.Close()
		t.Skip("this user can write to a read-only folder")
	}
	return dir
}

func TestJournalInASandbox(t *testing.T) {
	// V-JRN-05: where the journal folder can't be written, reads work,
	// and changes keep their undo history in the temp folder.
	t.Setenv("HOME", lockedDir(t))
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	h := newHarness(t)
	delete(h.env, "OBS_MCP_JOURNAL")
	note := filepath.Join(h.dir, "Other.md")
	orig, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"read-note", "Other.md"}, {"list-notes"}, {"search", "--query", "welcome"}, {"backlinks", "Other.md"}} {
		if r := h.run("", args...); r.code != ExitOK || r.stderr != "" {
			t.Errorf("V-JRN-05 %q in a sandbox: %+v", args, r)
		}
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Errorf("V-JRN-05 reading made %d entries in the temp folder", len(ents))
	}

	r := h.run("", "edit-note", "Other.md", h.etag("Other.md"), "--ops", `[{"op":"append","text":"more\n"}]`)
	if r.code != ExitOK || !strings.Contains(r.stderr, "temp folder") || !strings.Contains(r.stderr, vault.TempJournalDir()) {
		t.Fatalf("V-JRN-05 edit in a sandbox: %+v", r)
	}
	if got, _ := os.ReadFile(note); !strings.Contains(string(got), "more\n") {
		t.Errorf("edit wrote %q", got)
	}
	if r := h.run("", "undo-last-write"); r.code != ExitOK {
		t.Fatalf("V-JRN-05 undo from the temp journal: %+v", r)
	}
	if got, _ := os.ReadFile(note); string(got) != string(orig) {
		t.Errorf("undo left %q", got)
	}
}

func TestJournalNowhere(t *testing.T) {
	// V-JRN-05: with no usable journal folder a change is refused, with
	// the way out; a folder the owner named is never replaced.
	t.Setenv("HOME", lockedDir(t))
	t.Setenv("TMPDIR", lockedDir(t))
	h := newHarness(t)
	note := filepath.Join(h.dir, "Other.md")
	orig, _ := os.ReadFile(note)
	edit := func() result {
		return h.run("", "edit-note", "Other.md", h.etag("Other.md"), "--ops", `[{"op":"append","text":"more\n"}]`)
	}

	delete(h.env, "OBS_MCP_JOURNAL")
	if r := edit(); r.code != ExitFailed || !strings.Contains(r.stderr, "OBS_MCP_JOURNAL") || !strings.Contains(r.stderr, "temp folder failed too") {
		t.Errorf("V-JRN-05 no journal anywhere: %+v", r)
	}

	// A named folder that fails: no fallback, even with a temp folder.
	t.Setenv("TMPDIR", t.TempDir())
	h.env["OBS_MCP_JOURNAL"] = filepath.Join(lockedDir(t), "journal")
	if r := edit(); r.code != ExitFailed || !strings.Contains(r.stderr, "OBS_MCP_JOURNAL") || strings.Contains(r.stderr, "temp folder") {
		t.Errorf("V-JRN-05 a named journal folder that fails: %+v", r)
	}
	if _, err := os.Stat(vault.TempJournalDir()); err == nil {
		t.Error("V-JRN-05 a named journal folder was replaced by the temp folder")
	}
	if got, _ := os.ReadFile(note); string(got) != string(orig) {
		t.Error("V-JRN-05 the note changed though the journal failed")
	}
	if r := h.run("", "read-note", "Other.md"); r.code != ExitOK {
		t.Errorf("V-JRN-05 read with a broken journal: %+v", r)
	}

	// Off: changes go through, with no undo.
	h.env["OBS_MCP_JOURNAL"] = "off"
	if r := edit(); r.code != ExitOK {
		t.Errorf("journal off: %+v", r)
	}
}
