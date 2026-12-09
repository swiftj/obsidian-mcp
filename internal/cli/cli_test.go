package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swiftj/obsidian-mcp/internal/mcpserver"
	"github.com/swiftj/obsidian-mcp/internal/testutil"
)

// result is one command's outcome.
type result struct {
	code           int
	stdout, stderr string
}

// harness runs commands against a copy of the basic vault.
type harness struct {
	t     *testing.T
	dir   string
	env   map[string]string
	wd    string
	flags []string // flags before the command
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := testutil.CopyVault(t, "basic")
	return &harness{t: t, dir: dir, wd: dir, env: map[string]string{
		"OBS_MCP_JOURNAL": filepath.Join(t.TempDir(), "journal"),
	}}
}

func (h *harness) run(stdin string, args ...string) result {
	h.t.Helper()
	getenv := func(k string) string { return h.env[k] }
	cfg, rest, err := mcpserver.ParseFlags(append(slices.Clone(h.flags), args...), getenv)
	if err != nil {
		h.t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := Run(context.Background(), cfg, rest, Env{
		Getenv: getenv, Getwd: func() (string, error) { return h.wd, nil },
		Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errb, Version: "test",
	})
	return result{code, out.String(), errb.String()}
}

// etag reads a note's etag through the CLI.
func (h *harness) etag(p string) string {
	h.t.Helper()
	r := h.run("", "read-note", p, "--json")
	var v struct {
		ETag string `json:"etag"`
	}
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &v) != nil || v.ETag == "" {
		h.t.Fatalf("read-note %s: %+v", p, r)
	}
	return v.ETag
}

func TestEveryToolIsACommand(t *testing.T) {
	// X-CLI-01: every MCP tool is a command, in both spellings, and its
	// input schema is offered to agents.
	h := newHarness(t)
	r := h.run("", "tools", "--json")
	if r.code != 0 {
		t.Fatalf("tools: %+v", r)
	}
	var tools []struct {
		Name, Command string
		InputSchema   map[string]any `json:"input_schema"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &tools); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools {
		names = append(names, tl.Name)
		if tl.InputSchema["type"] != "object" {
			t.Errorf("%s: no input schema", tl.Name)
		}
		if !IsCommand(tl.Name) || !IsCommand(tl.Command) || strings.Contains(tl.Command, "_") {
			t.Errorf("%s / %s is not a command", tl.Name, tl.Command)
		}
		if hr := h.run("", tl.Command, "--help"); hr.code != 0 || !strings.Contains(hr.stdout, "usage: obs-mcp "+tl.Command) {
			t.Errorf("%s --help: %+v", tl.Command, hr)
		}
	}
	want := mcpserver.ToolNames()
	slices.Sort(want)
	slices.Sort(names)
	if !slices.Equal(names, want) || len(names) < 42 {
		t.Errorf("commands = %v\nwant %v", names, want)
	}
	for _, b := range builtins {
		if !IsCommand(b) {
			t.Errorf("%s is not a command", b)
		}
	}
	if IsCommand("serve") || IsCommand("/Users/me/Vault") || IsCommand("Vault") {
		t.Error("a vault or serve was taken for a command")
	}
}

func TestCallMatchesCommand(t *testing.T) {
	// X-CLI-01: call takes the tool's MCP input as JSON, and gives the same
	// result as the flag form.
	h := newHarness(t)
	flags := h.run("", "read-note", "Welcome.md", "--start-line", "1", "--end-line=2", "--json")
	for name, r := range map[string]result{
		"argument": h.run("", "call", "read_note", `{"path":"Welcome.md","start_line":1,"end_line":2}`, "--json"),
		"stdin":    h.run(`{"path":"Welcome.md","start_line":1,"end_line":2}`, "call", "read-note", "--input", "-", "--json"),
		"snake":    h.run("", "read_note", "--path", "Welcome.md", "--start_line=1", "--end_line", "2", "--json"),
	} {
		if flags.code != 0 || r != flags {
			t.Errorf("%s: %+v\nflags: %+v", name, r, flags)
		}
	}
	f := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(f, []byte(`{"path":"Welcome.md"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := h.run("", "call", "read_note", "--input", f); r.code != 0 || !strings.Contains(r.stdout, "NOTE-CONTENT") {
		t.Errorf("--input file: %+v", r)
	}
	if r := h.run("", "call", "read_note", "[1]"); r.code != ExitUsage {
		t.Errorf("non-object input: %+v", r)
	}
}

func TestParseFlags(t *testing.T) {
	// X-CLI-01: flags come from the tool's input schema.
	h := newHarness(t)
	c := &runner{cfg: &mcpserver.Config{}, env: Env{Version: "test"}}
	_ = h
	tool := func(name string) *tool {
		tl, err := c.tool(context.Background(), name)
		if err != nil {
			t.Fatal(err)
		}
		return tl
	}
	tests := []struct {
		tool  string
		args  []string
		stdin string
		want  map[string]any
	}{
		{"read-note", []string{"A.md", "--heading", "Tasks", "--start-line", "3"},
			"", map[string]any{"path": "A.md", "heading": "Tasks", "start_line": int64(3)}},
		{"search", []string{"--query=a b", "--tags", "x", "--tags", "y/z", "--properties", `{"status":"open"}`, "--limit", "5"},
			"", map[string]any{"query": "a b", "tags": []string{"x", "y/z"}, "properties": map[string]any{"status": "open"}, "limit": int64(5)}},
		{"list-notes", []string{"--recursive=false", "--folder", "Folder"},
			"", map[string]any{"recursive": false, "folder": "Folder"}},
		{"edit-note", []string{"A.md", "abc", "--ops", "-", "--dry-run"},
			`[{"op":"append","text":"x"}]`, map[string]any{"path": "A.md", "etag": "abc", "dry_run": true,
				"ops": []any{map[string]any{"op": "append", "text": "x"}}}},
		{"create-note", []string{"--content", "-", "A.md"},
			"body\n", map[string]any{"path": "A.md", "content": "body\n"}},
		{"move-note", []string{"--to", "B.md", "A.md"},
			"", map[string]any{"path": "A.md", "to": "B.md"}},
		{"append-to-daily-note", []string{"- [ ] Call Sam", "--date", "2026-03-01"},
			"", map[string]any{"text": "- [ ] Call Sam", "date": "2026-03-01"}},
		{"create-note", []string{"A.md", "--content=line one\n--not-a-flag\n"},
			"", map[string]any{"path": "A.md", "content": "line one\n--not-a-flag\n"}},
		{"read-note", []string{"--", "-odd.md"},
			"", map[string]any{"path": "-odd.md"}},
		{"find-by-property", []string{"status", "--value", "3"},
			"", map[string]any{"name": "status", "value": "3"}},
	}
	for _, tt := range tests {
		p, err := tool(tt.tool).parse(tt.args, strings.NewReader(tt.stdin))
		if err != nil || !reflect.DeepEqual(p.input, tt.want) {
			t.Errorf("%s %q = %#v, %v\nwant %#v", tt.tool, tt.args, p, err, tt.want)
		}
	}
	bad := []struct {
		tool string
		args []string
	}{
		{"read-note", []string{"A.md", "--bogus"}},
		{"read-note", []string{"A.md", "B.md"}},
		{"read-note", []string{"A.md", "--start-line", "two"}},
		{"read-note", []string{"A.md", "--heading"}},
		{"list-notes", []string{"--recursive=maybe"}},
		{"edit-note", []string{"A.md", "abc", "--ops", "{not json"}},
		{"create-note", []string{"-", "--content", "-"}},
	}
	for _, tt := range bad {
		var ue *usageError
		if _, err := tool(tt.tool).parse(tt.args, strings.NewReader("x")); err == nil || !asUsage(err, &ue) {
			t.Errorf("%s %q: err = %v, want a usage error", tt.tool, tt.args, err)
		}
	}
	if r := h.run("", "read-note", "A.md", "--bogus"); r.code != ExitUsage || !strings.Contains(r.stderr, "--heading") {
		t.Errorf("unknown flag should list the flags: %+v", r)
	}
}

func asUsage(err error, ue **usageError) bool {
	u, ok := err.(*usageError)
	*ue = u
	return ok
}

func TestHelp(t *testing.T) {
	// X-CLI-01: help describes a command from the tool's own description.
	h := newHarness(t)
	h.wd = t.TempDir() // help needs no vault
	r := h.run("", "help", "edit-note")
	for _, want := range []string{
		"Edit a note in place",
		"usage: obs-mcp edit-note PATH ETAG [flags]",
		"--ops JSON",
		"--dry-run",
		"(required)",
		"obs-mcp call edit_note",
	} {
		if r.code != 0 || !strings.Contains(r.stdout, want) {
			t.Errorf("help edit-note lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
	if r := h.run("", "help"); r.code != 0 || !strings.Contains(r.stdout, "obs-mcp [flags] COMMAND") {
		t.Errorf("help: %+v", r)
	}
	if r := h.run(""); r.code != 0 || !strings.Contains(r.stdout, "obs-mcp [flags] COMMAND") {
		t.Errorf("no command: %+v", r)
	}
	if r := h.run("", "tools"); r.code != 0 || !strings.Contains(r.stdout, "read-note") {
		t.Errorf("tools: %+v", r)
	}
	if r := h.run("", "help", "nope"); r.code != ExitUsage {
		t.Errorf("help nope: %+v", r)
	}
	if r := h.run("", "version"); r.stdout != "obs-mcp test\n" {
		t.Errorf("version: %+v", r)
	}
}

func TestOutputAndExitCodes(t *testing.T) {
	// X-CLI-02: text or JSON on stdout, errors on stderr, and an exit code
	// per kind of failure.
	h := newHarness(t)
	r := h.run("", "read-note", "Other.md")
	if r.code != ExitOK || !strings.Contains(r.stdout, "<<<NOTE-CONTENT") || r.stderr != "" {
		t.Errorf("read: %+v", r)
	}
	old := h.etag("Other.md")
	ops := `[{"op":"append","text":"more\n"}]`
	if r := h.run("", "edit-note", "Other.md", old, "--ops", ops); r.code != ExitOK || !strings.Contains(r.stdout, "edited") {
		t.Fatalf("edit: %+v", r)
	}
	tests := []struct {
		name string
		args []string
		code int
		kind string
	}{
		{"stale etag", []string{"edit-note", "Other.md", old, "--ops", ops}, ExitConflict, "conflict"},
		{"exists", []string{"create-note", "Other.md", "--content", "x"}, ExitConflict, "conflict"},
		{"missing", []string{"read-note", "Nope.md"}, ExitNotFound, "not_found"},
		{"sandbox", []string{"read-note", ".obsidian/app.json"}, ExitRefused, "path"},
		{"traversal", []string{"read-note", "../x.md"}, ExitRefused, "path"},
		{"no etag", []string{"call", "replace_note", `{"path":"Other.md","etag":"","content":"x"}`}, ExitUsage, "etag_required"},
		{"bad type", []string{"call", "read_note", `{"path":5}`}, ExitUsage, "invalid_arguments"},
		{"missing arg", []string{"read-note"}, ExitUsage, "invalid_arguments"},
		{"unknown vault", []string{"read-note", "Other.md", "--vault", "nope"}, ExitFailed, "other"},
		{"edit miss", []string{"edit-note", "Other.md", h.etag("Other.md"), "--ops", `[{"op":"replace_section","heading":"None","text":"x"}]`}, ExitFailed, "edit"},
	}
	for _, tt := range tests {
		r := h.run("", tt.args...)
		if r.code != tt.code || r.stdout != "" || !strings.HasPrefix(r.stderr, "obs-mcp: ") {
			t.Errorf("%s: %+v, want exit %d", tt.name, r, tt.code)
		}
		r = h.run("", append(tt.args, "--json")...)
		var e struct{ Error, Kind string }
		if err := json.Unmarshal([]byte(r.stdout), &e); err != nil || r.code != tt.code || e.Kind != tt.kind || e.Error == "" || r.stderr != "" {
			t.Errorf("%s --json: %+v, want kind %s", tt.name, r, tt.kind)
		}
	}
	if r := h.run("", "nope"); r.code != ExitUsage {
		t.Errorf("unknown command: %+v", r)
	}
	// The vault was not touched by the failures.
	if r := h.run("", "read-note", "Other.md"); !strings.Contains(r.stdout, "Other note.\nmore\n") {
		t.Errorf("after failures: %+v", r)
	}
}

func TestWritesAndUndoAcrossRuns(t *testing.T) {
	// X-CLI-01: writes keep their MCP behaviour: dry runs change nothing,
	// deletes go to the trash, and a later run can undo an earlier one.
	h := newHarness(t)
	before, err := os.ReadFile(filepath.Join(h.dir, "Other.md"))
	if err != nil {
		t.Fatal(err)
	}
	tag := h.etag("Other.md")
	if r := h.run("", "replace-note", "Other.md", tag, "--content", "new\n", "--dry-run"); r.code != 0 || !strings.Contains(r.stdout, "Dry run") {
		t.Fatalf("dry run: %+v", r)
	}
	if got, _ := os.ReadFile(filepath.Join(h.dir, "Other.md")); !bytes.Equal(got, before) {
		t.Fatal("a dry run wrote")
	}
	if r := h.run("new\n", "replace-note", "Other.md", tag, "--content", "-"); r.code != 0 {
		t.Fatalf("replace: %+v", r)
	}
	if r := h.run("", "undo-last-write"); r.code != 0 {
		t.Fatalf("undo: %+v", r)
	}
	if got, _ := os.ReadFile(filepath.Join(h.dir, "Other.md")); !bytes.Equal(got, before) {
		t.Errorf("undo left %q", got)
	}
	if r := h.run("", "delete-note", "Other.md", "--etag", tag); r.code != 0 {
		t.Fatalf("delete: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(h.dir, ".trash", "Other.md")); err != nil {
		t.Errorf("not in the trash: %v", err)
	}
	if r := h.run("", "restore-from-trash", "--trash-path", "Other.md"); r.code != 0 {
		t.Fatalf("restore: %+v", r)
	}
}

func TestVaultSelection(t *testing.T) {
	// X-CLI-03: -vault-dir, then OBS_MCP_VAULTS, then the vault around the
	// working directory.
	h := newHarness(t)
	other := testutil.CopyVault(t, "basic")
	folder := func(r result) string {
		h.t.Helper()
		var v struct {
			Vaults []struct{ Name, Folder string }
		}
		if err := json.Unmarshal([]byte(r.stdout), &v); err != nil || len(v.Vaults) == 0 {
			t.Fatalf("list-vaults: %+v", r)
		}
		return v.Vaults[0].Name + "=" + v.Vaults[0].Folder
	}
	same := func(got, name, dir string) bool {
		a, _ := filepath.EvalSymlinks(strings.TrimPrefix(got, name+"="))
		b, _ := filepath.EvalSymlinks(dir)
		return strings.HasPrefix(got, name+"=") && a == b
	}

	h.wd = filepath.Join(h.dir, "Folder")
	if got := folder(h.run("", "list-vaults", "--json")); !same(got, filepath.Base(h.dir), h.dir) {
		t.Errorf("discovered %s, want %s", got, h.dir)
	}
	h.env["OBS_MCP_VAULTS"] = "Env=" + other + string(filepath.ListSeparator) + h.dir
	if got := folder(h.run("", "list-vaults", "--json")); !same(got, "Env", other) {
		t.Errorf("OBS_MCP_VAULTS gave %s", got)
	}
	if r := h.run("", "read-note", "Welcome.md", "--vault", filepath.Base(h.dir)); r.code != 0 {
		t.Errorf("second vault by name: %+v", r)
	}
	h.flags = []string{"-vault-dir", "Flag=" + h.dir}
	if got := folder(h.run("", "list-vaults", "--json")); !same(got, "Flag", h.dir) {
		t.Errorf("-vault-dir gave %s", got)
	}

	h.flags, h.wd = nil, t.TempDir()
	delete(h.env, "OBS_MCP_VAULTS")
	if r := h.run("", "list-vaults"); r.code != ExitUsage || !strings.Contains(r.stderr, "-vault-dir") {
		t.Errorf("no vault: %+v", r)
	}
}

func TestReadOnlyAndDeny(t *testing.T) {
	// X-CLI-05: read-only mode and the deny list bind commands as they bind
	// the server.
	h := newHarness(t)
	h.flags = []string{"-read-only"}
	if r := h.run("", "create-note", "X.md", "--content", "x"); r.code != ExitUsage || !strings.Contains(r.stderr, "read-only") {
		t.Errorf("read-only create: %+v", r)
	}
	if r := h.run("", "call", "delete_note", `{"path":"Other.md"}`); r.code != ExitUsage {
		t.Errorf("read-only call: %+v", r)
	}
	if r := h.run("", "tools"); strings.Contains(r.stdout, "create-note") || !strings.Contains(r.stdout, "read-note") {
		t.Errorf("read-only tools: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "X.md")); err == nil {
		t.Error("read-only mode wrote")
	}
	h.flags = nil
	h.env["OBS_MCP_DENY"] = "Folder/**"
	if r := h.run("", "list-notes", "--folder", "Folder"); r.code == 0 {
		t.Errorf("denied folder listed: %+v", r)
	}
	if r := h.run("", "list-notes"); r.code != 0 || strings.Contains(r.stdout, "Folder/") {
		t.Errorf("denied folder visible: %+v", r)
	}
}
