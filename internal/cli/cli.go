// Package cli runs the obs-mcp tools as terminal commands. It is an MCP
// client of the server in the same process, so a command validates and
// behaves exactly as the tool does over MCP (X-CLI-01).
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/swiftj/obsidian-mcp/internal/mcpserver"
)

// Exit codes (X-CLI-02).
const (
	ExitOK       = 0
	ExitFailed   = 1 // the tool failed for another reason
	ExitUsage    = 2 // bad command line or invalid arguments
	ExitConflict = 3 // etag mismatch, or the file already exists
	ExitNotFound = 4
	ExitRefused  = 5 // refused by the path sandbox
)

// Env is the process environment a command runs in.
type Env struct {
	Getenv  func(string) string
	Getwd   func() (string, error)
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Version string
}

// builtins are the commands that are not tools.
var builtins = []string{"help", "tools", "call", "skill", "version"}

// IsCommand reports whether name is a CLI command: a builtin or a tool, in
// either spelling (read-note or read_note).
func IsCommand(name string) bool {
	return slices.Contains(builtins, name) || slices.Contains(mcpserver.ToolNames(), toolName(name))
}

// toolName turns a command spelling into the tool's name.
func toolName(cmd string) string { return strings.ReplaceAll(cmd, "-", "_") }

// commandName turns a tool or parameter name into its command-line spelling.
func commandName(name string) string { return strings.ReplaceAll(name, "_", "-") }

// usageError is a command-line mistake: exit code 2.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{fmt.Sprintf(format, a...)} }

// Run runs the command in args (the command name first) and returns the
// exit code. cfg holds the flags that came before the command.
func Run(ctx context.Context, cfg *mcpserver.Config, args []string, env Env) int {
	c := &runner{cfg: cfg, env: env}
	err := c.run(ctx, args)
	var ue *usageError
	switch {
	case err == nil:
		return c.code
	case errors.As(err, &ue):
		_, _ = fmt.Fprintf(env.Stderr, "obs-mcp: %v\n", err)
		return ExitUsage
	default:
		_, _ = fmt.Fprintf(env.Stderr, "obs-mcp: %v\n", err)
		return ExitFailed
	}
}

type runner struct {
	cfg  *mcpserver.Config
	env  Env
	code int
}

func (c *runner) run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		args = []string{"help"}
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "version":
		_, err := fmt.Fprintln(c.env.Stdout, "obs-mcp", c.env.Version)
		return err
	case "help":
		if len(rest) == 0 {
			_, err := io.WriteString(c.env.Stdout, mcpserver.Usage)
			return err
		}
		if slices.Contains(builtins, rest[0]) {
			return usagef("%s is described by: obs-mcp help", rest[0])
		}
		t, err := c.tool(ctx, rest[0])
		if err != nil {
			return err
		}
		_, err = io.WriteString(c.env.Stdout, t.help())
		return err
	case "tools":
		return c.listTools(ctx, rest)
	case "skill":
		return c.skill(rest)
	case "call":
		return c.call(ctx, rest)
	}
	t, err := c.tool(ctx, cmd)
	if err != nil {
		return err
	}
	p, err := t.parse(rest, c.env.Stdin)
	if err != nil {
		return err
	}
	if p.help {
		_, err := io.WriteString(c.env.Stdout, t.help())
		return err
	}
	return c.invoke(ctx, t.Name, p.input, p.json)
}

// catalog lists the tools from a server with no vaults, so help and argument
// parsing work anywhere.
func (c *runner) catalog(ctx context.Context) ([]*tool, error) {
	s, err := mcpserver.New(ctx, &mcpserver.Config{ReadOnly: c.cfg.ReadOnly, Journal: "off"}, nil, c.env.Version)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.Close() }()
	cs, done, err := connect(ctx, s, c.env.Version)
	if err != nil {
		return nil, err
	}
	defer done()
	var out []*tool
	for mt, err := range cs.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		t, err := newTool(mt)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// tool finds the tool a command names.
func (c *runner) tool(ctx context.Context, cmd string) (*tool, error) {
	tools, err := c.catalog(ctx)
	if err != nil {
		return nil, err
	}
	name := toolName(cmd)
	for _, t := range tools {
		if t.Name == name {
			return t, nil
		}
	}
	if c.cfg.ReadOnly && slices.Contains(mcpserver.ToolNames(), name) {
		return nil, usagef("%s changes the vault, and read-only mode is on", cmd)
	}
	return nil, usagef("unknown command %q; run obs-mcp tools for the list", cmd)
}

func (c *runner) listTools(ctx context.Context, args []string) error {
	asJSON := false
	for _, a := range args {
		switch a {
		case "--json", "-json":
			asJSON = true
		default:
			return usagef("tools takes only --json, not %q", a)
		}
	}
	tools, err := c.catalog(ctx)
	if err != nil {
		return err
	}
	if asJSON {
		type entry struct {
			Name        string `json:"name"`
			Command     string `json:"command"`
			Description string `json:"description"`
			ReadOnly    bool   `json:"read_only"`
			InputSchema any    `json:"input_schema"`
		}
		out := make([]entry, 0, len(tools))
		for _, t := range tools {
			out = append(out, entry{t.Name, commandName(t.Name), t.Description, t.ReadOnly, t.InputSchema})
		}
		return writeJSON(c.env.Stdout, out)
	}
	width := 0
	for _, t := range tools {
		width = max(width, len(t.Name))
	}
	for _, t := range tools {
		if _, err := fmt.Fprintf(c.env.Stdout, "%-*s  %s\n", width, commandName(t.Name), firstSentence(t.Description)); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(c.env.Stdout, "\nobs-mcp help COMMAND shows a command's flags.")
	return err
}

// call runs a tool with the JSON input it takes over MCP.
func (c *runner) call(ctx context.Context, args []string) error {
	const usage = "usage: obs-mcp call TOOL [JSON | --input FILE|-] [--json]"
	var name, src string
	var raw []byte
	asJSON, haveRaw := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json" || a == "-json":
			asJSON = true
		case a == "--input" || a == "-input":
			if i++; i == len(args) {
				return usagef("--input needs a file, or - for stdin\n%s", usage)
			}
			src = args[i]
		case strings.HasPrefix(a, "--input="):
			src = strings.TrimPrefix(a, "--input=")
		case name == "":
			name = a
		case !haveRaw:
			raw, haveRaw = []byte(a), true
		default:
			return usagef("unexpected argument %q\n%s", a, usage)
		}
	}
	if name == "" {
		return usagef("call needs a tool name\n%s", usage)
	}
	if src != "" {
		if haveRaw {
			return usagef("give the input as an argument or with --input, not both")
		}
		var err error
		if src == "-" {
			raw, err = io.ReadAll(c.env.Stdin)
		} else {
			raw, err = os.ReadFile(src) //nolint:gosec // the input file the caller named
		}
		if err != nil {
			return usagef("--input: %v", err)
		}
	}
	input := map[string]any{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &input); err != nil {
			return usagef("the input must be a JSON object: %v", err)
		}
	}
	t, err := c.tool(ctx, name)
	if err != nil {
		return err
	}
	return c.invoke(ctx, t.Name, input, asJSON)
}

// invoke calls the tool on the configured vaults and prints its result.
func (c *runner) invoke(ctx context.Context, name string, input map[string]any, asJSON bool) error {
	if err := c.resolveVaults(); err != nil {
		return err
	}
	level := slog.LevelWarn
	if c.cfg.LogLevelSet {
		level = c.cfg.LogLevel
	}
	log := slog.New(slog.NewTextHandler(c.env.Stderr, &slog.HandlerOptions{Level: level}))
	s, err := mcpserver.New(ctx, c.cfg, log, c.env.Version)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	var toolErr error
	s.OnToolError(func(_ string, err error) { toolErr = err })
	cs, done, err := connect(ctx, s, c.env.Version)
	if err != nil {
		return err
	}
	defer done()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: input})
	if err != nil {
		return err
	}
	var text strings.Builder
	for _, part := range res.Content {
		if tc, ok := part.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	if !res.IsError {
		if asJSON {
			return writeJSON(c.env.Stdout, res.StructuredContent)
		}
		return writeText(c.env.Stdout, text.String())
	}
	// A failure the handler never saw was refused by the input schema.
	kind := "invalid_arguments"
	c.code = ExitUsage
	if toolErr != nil {
		kind = mcpserver.ErrorKind(toolErr)
		switch kind {
		case "conflict":
			c.code = ExitConflict
		case "not_found":
			c.code = ExitNotFound
		case "path":
			c.code = ExitRefused
		case "etag_required":
			c.code = ExitUsage
		default:
			c.code = ExitFailed
		}
	}
	if asJSON {
		return writeJSON(c.env.Stdout, map[string]string{"error": text.String(), "kind": kind})
	}
	return writeText(c.env.Stderr, "obs-mcp: "+text.String())
}

// resolveVaults fills the vaults when no -vault-dir was given: from
// OBS_MCP_VAULTS, then from the vault around the working directory
// (X-CLI-03).
func (c *runner) resolveVaults() error {
	if len(c.cfg.Vaults) > 0 {
		return nil
	}
	if list := c.env.Getenv("OBS_MCP_VAULTS"); list != "" {
		for _, a := range filepath.SplitList(list) {
			if a == "" {
				continue
			}
			if err := c.cfg.AddVault(a); err != nil {
				return usagef("OBS_MCP_VAULTS: %v", err)
			}
		}
		if len(c.cfg.Vaults) > 0 {
			return nil
		}
	}
	if wd, err := c.env.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			if fi, err := os.Stat(filepath.Join(dir, ".obsidian")); err == nil && fi.IsDir() {
				return c.cfg.AddVault(dir)
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	return usagef("no vault: pass -vault-dir FOLDER before the command, set OBS_MCP_VAULTS, or run inside a vault (a folder with .obsidian)")
}

// connect joins a client to s in memory. done closes both ends.
func connect(ctx context.Context, s *mcpserver.Server, version string) (*mcp.ClientSession, func(), error) {
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.MCP().Connect(ctx, st, nil)
	if err != nil {
		return nil, nil, err
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "obs-mcp-cli", Version: version}, nil).Connect(ctx, ct, nil)
	if err != nil {
		_ = ss.Close()
		return nil, nil, err
	}
	return cs, func() {
		_ = cs.Close()
		_ = ss.Wait()
	}, nil
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// writeText writes s, ending with one newline.
func writeText(w io.Writer, s string) error {
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	_, err := io.WriteString(w, s)
	return err
}

// firstSentence returns the first sentence of a tool description.
func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i+1]
	}
	return s
}
