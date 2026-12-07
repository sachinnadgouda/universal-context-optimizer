package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/hooks"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/mcp"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "uco:", err)
		os.Exit(1)
	}
}
func run(args []string) error {
	if len(args) == 0 {
		args = []string{"help"}
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	root := fs.String("root", ".", "trusted workspace root")
	max := fs.Int("max-lines", core.DefaultMaxLines, "maximum returned lines")
	start := fs.Int("start", 1, "first line")
	end := fs.Int("end", 0, "last line")
	metrics := fs.String("metrics", "", "opt-in JSONL metrics file")
	agent := fs.String("agent", "claude", "hook agent: claude or copilot")
	mode := fs.String("mode", "observe", "hook mode: observe or enforce")
	audit := fs.String("audit", "", "hook audit JSONL path")
	scope := fs.String("scope", "workspace", "installation scope")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if cmd == "help" {
		_, err := fmt.Println("uco v0.2: install-hook | uninstall-hook | serve | read [--start N --end N] PATH | filter (stdin) | hook (stdin; Claude Code experimental) | doctor | help\nAll file access is workspace-bounded. No network, command execution or external delegation.")
		return err
	}
	e, err := core.New(*root, *max)
	if err != nil {
		return err
	}
	if *metrics != "" {
		p, err := filepath.Abs(*metrics)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(e.Root, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("metrics must be within workspace")
		}
		e.MetricsPath = p
	}
	switch cmd {
	case "serve":
		return mcp.Run(e)
	case "doctor":
		_, err := fmt.Printf("workspace=%s\nmax_lines=%d\nnetwork=disabled\ndelegation=disabled\nmetrics=%v\n", e.Root, e.MaxLines, e.MetricsPath != "")
		return err
	case "read":
		if fs.NArg() != 1 {
			return fmt.Errorf("read requires a path")
		}
		r, err := e.Read(fs.Arg(0), *start, *end)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(r)
	case "filter":
		b, err := io.ReadAll(io.LimitReader(os.Stdin, core.MaxInputBytes+1))
		if err != nil {
			return err
		}
		if len(b) > int(core.MaxInputBytes) {
			return fmt.Errorf("input too large")
		}
		return json.NewEncoder(os.Stdout).Encode(e.Filter(string(b)))
	case "hook":
		if *agent == "copilot" {
			return hooks.HandleCopilot(e, *mode, *audit, os.Stdin, os.Stdout)
		}
		if *agent != "claude" {
			return fmt.Errorf("unsupported hook agent %q", *agent)
		}
		return hooks.HandleClaude(e, *mode, *audit, os.Stdin, os.Stdout)
	case "install-hook":
		if *agent != "copilot" || *scope != "workspace" {
			return fmt.Errorf("only --agent copilot --scope workspace is supported")
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		path, err := hooks.Install(e.Root, exe, *mode)
		if err != nil {
			return err
		}
		_, err = fmt.Println("installed:", path)
		return err
	case "uninstall-hook":
		if *agent != "copilot" || *scope != "workspace" {
			return fmt.Errorf("only --agent copilot --scope workspace is supported")
		}
		return hooks.Uninstall(e.Root)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}
