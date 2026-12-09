// Command obs-mcp works on Obsidian vaults: as an MCP server over stdio, or
// as a command that runs one tool.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/swiftj/obsidian-mcp/internal/cli"
	"github.com/swiftj/obsidian-mcp/internal/mcpserver"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run runs a CLI command, or serves MCP on stdin and stdout until stdin
// closes or ctx ends. When serving, only the protocol goes to stdout; logs
// and errors go to stderr (X-SRV-01).
func run(ctx context.Context, args []string, getenv func(string) string, stdin io.ReadCloser, stdout io.WriteCloser, stderr io.Writer) int {
	for _, a := range args {
		if a == "-version" || a == "--version" {
			_, _ = fmt.Fprintln(stdout, "obs-mcp", version)
			return 0
		}
		if !strings.HasPrefix(a, "-") {
			break // a command's own flags are not ours
		}
	}
	cfg, rest, err := mcpserver.ParseFlags(args, getenv)
	if errors.Is(err, mcpserver.ErrUsage) {
		_, _ = fmt.Fprint(stderr, mcpserver.Usage)
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "obs-mcp: %v\n\n%s", err, mcpserver.Usage)
		return 2
	}
	// A command runs once and exits. Anything else is a vault to serve: the
	// form Claude Desktop starts (X-CLI-04). Desktop puts "--" before its
	// vaults, so whatever follows one is a vault, whatever its name.
	afterDash := len(args) > len(rest) && args[len(args)-len(rest)-1] == "--"
	switch {
	case afterDash || len(rest) == 0:
	case rest[0] == "serve":
		rest = rest[1:]
	case cli.IsCommand(rest[0]):
		return cli.Run(ctx, cfg, rest, cli.Env{
			Getenv: getenv, Getwd: os.Getwd,
			Stdin: stdin, Stdout: stdout, Stderr: stderr, Version: version,
		})
	}
	for _, a := range rest {
		if err := cfg.AddVault(a); err != nil {
			_, _ = fmt.Fprintf(stderr, "obs-mcp: %v\n\n%s", err, mcpserver.Usage)
			return 2
		}
	}
	if len(cfg.Vaults) == 0 {
		_, _ = fmt.Fprintf(stderr, "obs-mcp: no vault given\n\n%s", mcpserver.Usage)
		return 2
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	s, err := mcpserver.New(ctx, cfg, log, version)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "obs-mcp: %v\n", err)
		if _, statErr := os.Stat(cfg.Vaults[0].Path); statErr != nil { //nolint:gosec // the owner's own argument, only checked for existence
			_, _ = fmt.Fprintf(stderr, "%q is neither a command nor a vault folder; run obs-mcp help\n", cfg.Vaults[0].Path)
		}
		return 1
	}
	defer func() { _ = s.Close() }()
	log.Info("obs-mcp started", "version", version, "vaults", len(cfg.Vaults), "read_only", cfg.ReadOnly)
	err = s.MCP().Run(ctx, &mcp.IOTransport{Reader: stdin, Writer: stdout})
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) {
		log.Error("obs-mcp stopped", "err", err)
		return 1
	}
	return 0
}
