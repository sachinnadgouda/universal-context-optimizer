package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/hooks"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/mcp"
	"io"
	"os"
	"path/filepath"
	"strings"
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
	audit := fs.String("audit", "", "copilot audit JSONL path")
	scope := fs.String("scope", "workspace", "installation scope")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if cmd == "help" {
		fmt.Println("uco v0.2: install-hook | uninstall-hook | serve | read [--start N --end N] PATH | filter (stdin) | hook (stdin; Claude Code experimental) | doctor | help\nAll file access is workspace-bounded. No network, command execution or external delegation.")
		return nil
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
		fmt.Printf("workspace=%s\nmax_lines=%d\nnetwork=disabled\ndelegation=disabled\nmetrics=%v\n", e.Root, e.MaxLines, e.MetricsPath != "")
		return nil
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
		return claudeHook(e)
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
		fmt.Println("installed:", path)
		return nil
	case "uninstall-hook":
		if *agent != "copilot" || *scope != "workspace" {
			return fmt.Errorf("only --agent copilot --scope workspace is supported")
		}
		return hooks.Uninstall(e.Root)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// Experimental Claude Code PreToolUse policy. Hook stdout is a decision, not an automatic redirect.
func claudeHook(e *core.Engine) error {
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil {
		return err
	}
	var event struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			FilePath string `json:"file_path"`
			Offset   int    `json:"offset"`
			Limit    int    `json:"limit"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(b, &event); err != nil {
		return err
	}
	req := hooks.GateRequest{Agent: "claude", Tool: event.ToolName, Path: event.ToolInput.FilePath}
	if event.ToolInput.Offset > 0 {
		req.StartLine = event.ToolInput.Offset
		req.HasRange = true
	}
	if event.ToolInput.Limit > 0 {
		if req.StartLine == 0 {
			req.StartLine = 1
		}
		req.EndLine = req.StartLine + event.ToolInput.Limit - 1
		req.HasRange = true
	}
	d := hooks.Evaluate(e, req)
	if !d.WouldDeny {
		return nil
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "deny",
			"permissionDecisionReason": d.Reason,
		},
	})
}
