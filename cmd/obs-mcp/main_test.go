package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/swiftj/obsidian-mcp/internal/testutil"
)

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func TestStdoutIsProtocolOnly(t *testing.T) {
	// X-SRV-01: stdout carries only JSON-RPC; logs go to stderr.
	dir := testutil.CopyVault(t, "basic")
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr syncBuffer
	env := map[string]string{"OBS_MCP_JOURNAL": filepath.Join(t.TempDir(), "j")}
	done := make(chan int)
	go func() {
		done <- run(context.Background(), []string{dir}, func(k string) string { return env[k] }, inR, outW, &stderr)
		_ = outW.Close()
	}()
	sc := bufio.NewScanner(outR)
	sc.Buffer(nil, 1<<20)
	for _, req := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read_note","arguments":{"path":"Welcome.md"}}}`,
	} {
		if _, err := io.WriteString(inW, req+"\n"); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(req, `"id"`) {
			continue
		}
		if !sc.Scan() {
			t.Fatalf("no response to %s; stderr:\n%s", req, stderr.String())
		}
		var msg struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil || msg.JSONRPC != "2.0" || len(msg.ID) == 0 {
			t.Fatalf("X-SRV-01 non-protocol line on stdout: %q", sc.Text())
		}
	}
	_ = inW.Close()
	for sc.Scan() {
		t.Errorf("X-SRV-01 extra stdout: %q", sc.Text())
	}
	if code := <-done; code != 0 {
		t.Errorf("exit %d; stderr:\n%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "tool=read_note") {
		t.Errorf("X-SRV-01 stderr:\n%s", stderr.String())
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestBadConfig(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), nil, func(string) string { return "" }, io.NopCloser(strings.NewReader("")), nopCloser{&stdout}, &stderr); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "no vault") {
		t.Errorf("no vault: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	stderr.Reset()
	if code := run(context.Background(), []string{"/does/not/exist"}, func(k string) string { return map[string]string{"OBS_MCP_JOURNAL": "off"}[k] }, io.NopCloser(strings.NewReader("")), nopCloser{&stdout}, &stderr); code != 1 || stdout.Len() != 0 {
		t.Errorf("missing folder: exit %d, stderr %q", code, stderr.String())
	}
	stdout.Reset()
	if code := run(context.Background(), []string{"--version"}, nil, nil, nopCloser{&stdout}, &stderr); code != 0 || !strings.HasPrefix(stdout.String(), "obs-mcp ") {
		t.Errorf("version: %d %q", code, stdout.String())
	}
}

// initialize sends one initialize request to run with args and returns the
// first stdout line and the exit code.
func initialize(t *testing.T, args []string, env map[string]string) (string, int) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var stderr syncBuffer
	done := make(chan int)
	go func() {
		done <- run(context.Background(), args, func(k string) string { return env[k] }, inR, outW, &stderr)
		_ = outW.Close()
	}()
	if _, err := io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`+"\n"); err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(outR)
	sc.Buffer(nil, 1<<20)
	line := ""
	if sc.Scan() {
		line = sc.Text()
	}
	_ = inW.Close()
	for sc.Scan() {
		t.Errorf("extra stdout: %q", sc.Text())
	}
	return line, <-done
}

func TestServeForms(t *testing.T) {
	// X-CLI-04: serve, the bare-vault form Claude Desktop starts, and
	// -vault-dir all serve MCP, with only the protocol on stdout.
	dir := testutil.CopyVault(t, "basic")
	env := map[string]string{"OBS_MCP_JOURNAL": filepath.Join(t.TempDir(), "j")}
	for name, args := range map[string][]string{
		"legacy":       {dir},
		"desktop":      {"--", dir},
		"legacy flags": {"-read-only", "-deny", "Private/**", "Work=" + dir},
		"serve":        {"serve", dir},
		"serve flags":  {"-log-level", "warn", "serve", "Work=" + dir},
		"vault-dir":    {"-vault-dir", dir, "serve"},
	} {
		line, code := initialize(t, args, env)
		if code != 0 || !strings.Contains(line, `"serverInfo"`) || !strings.Contains(line, `"obs-mcp"`) {
			t.Errorf("%s: exit %d, stdout %q", name, code, line)
		}
	}
}

func TestCommandDispatch(t *testing.T) {
	// X-CLI-04: a command runs once and exits; it never waits for MCP input.
	dir := testutil.CopyVault(t, "basic")
	env := map[string]string{"OBS_MCP_JOURNAL": filepath.Join(t.TempDir(), "j")}
	runCmd := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := run(context.Background(), args, func(k string) string { return env[k] },
			io.NopCloser(strings.NewReader("")), nopCloser{&out}, &errb)
		return code, out.String(), errb.String()
	}
	if code, out, _ := runCmd("-vault-dir", dir, "read-note", "Welcome.md"); code != 0 || !strings.Contains(out, "NOTE-CONTENT") {
		t.Errorf("read-note: exit %d, %q", code, out)
	}
	if code, out, _ := runCmd("-vault-dir", dir, "read_note", "Nope.md", "--json"); code != 4 || !strings.Contains(out, `"not_found"`) {
		t.Errorf("read_note Nope.md: exit %d, %q", code, out)
	}
	if code, out, _ := runCmd("version"); code != 0 || out != "obs-mcp "+version+"\n" {
		t.Errorf("version: exit %d, %q", code, out)
	}
	if code, out, _ := runCmd("--version"); code != 0 || out != "obs-mcp "+version+"\n" {
		t.Errorf("--version: exit %d, %q", code, out)
	}
	// A command's own --version-like flags are not the global one.
	if code, _, errb := runCmd("-vault-dir", dir, "read-note", "Welcome.md", "--version"); code != 2 || !strings.Contains(errb, "no flag") {
		t.Errorf("read-note --version: exit %d, %q", code, errb)
	}
	if code, _, errb := runCmd("serch", "x"); code != 1 || !strings.Contains(errb, "neither a command nor a vault") {
		t.Errorf("mistyped command: exit %d, %q", code, errb)
	}
	if code, _, errb := runCmd(); code != 2 || !strings.Contains(errb, "no vault given") {
		t.Errorf("no arguments: exit %d, %q", code, errb)
	}
	if code, _, errb := runCmd("-h"); code != 0 || !strings.Contains(errb, "obs-mcp [flags] COMMAND") {
		t.Errorf("-h: exit %d, %q", code, errb)
	}
}
