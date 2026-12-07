package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

type CopilotEvent struct {
	ToolName string          `json:"toolName"`
	ToolArgs json.RawMessage `json:"toolArgs"`
}
type GateRequest struct {
	Agent     string `json:"agent"`
	Tool      string `json:"tool"`
	Path      string `json:"path,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	HasRange  bool   `json:"has_range"`
}
type Decision struct {
	WouldDeny  bool   `json:"would_deny"`
	Reason     string `json:"reason,omitempty"`
	Lines      int    `json:"lines,omitempty"`
	Recognized bool   `json:"recognized"`
}

func ParseCopilot(data []byte) (CopilotEvent, GateRequest, error) {
	var ev CopilotEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return ev, GateRequest{}, err
	}
	if ev.ToolName == "" {
		return ev, GateRequest{}, errors.New("missing toolName")
	}
	req := GateRequest{Agent: "copilot", Tool: ev.ToolName}
	raw := bytes.TrimSpace(ev.ToolArgs)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ev, req, nil
	}
	if raw[0] == '"' {
		var encoded string
		if err := json.Unmarshal(raw, &encoded); err != nil {
			return ev, req, err
		}
		raw = []byte(encoded)
	}
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return ev, req, fmt.Errorf("invalid toolArgs: %w", err)
	}
	for _, key := range []string{"path", "filePath", "file_path", "absolutePath"} {
		if v, ok := args[key]; ok {
			var s string
			if json.Unmarshal(v, &s) == nil {
				req.Path = s
				break
			}
		}
	}
	for _, key := range []string{"startLine", "start_line", "offset"} {
		if v, ok := args[key]; ok {
			var n int
			if json.Unmarshal(v, &n) == nil && n > 0 {
				req.StartLine = n
				req.HasRange = true
				break
			}
		}
	}
	for _, key := range []string{"endLine", "end_line"} {
		if v, ok := args[key]; ok {
			var n int
			if json.Unmarshal(v, &n) == nil && n > 0 {
				req.EndLine = n
				req.HasRange = true
				break
			}
		}
	}
	if v, ok := args["limit"]; ok {
		var n int
		if json.Unmarshal(v, &n) == nil && n > 0 {
			if err := setLimit(&req, n); err != nil {
				return ev, GateRequest{}, err
			}
		}
	}
	if v, ok := args["range"]; ok {
		var nums []int
		if json.Unmarshal(v, &nums) == nil && len(nums) == 2 && nums[0] > 0 && nums[1] >= nums[0] {
			req.StartLine = nums[0]
			req.EndLine = nums[1]
			req.HasRange = true
		}
	}
	return ev, req, nil
}
func Evaluate(e *core.Engine, req GateRequest) Decision {
	tool := strings.ToLower(req.Tool)
	if tool != "view" && tool != "read" && tool != "read_file" && tool != "readfile" {
		return Decision{}
	}
	if req.Path == "" {
		return Decision{}
	}
	// Resolve failures are not automatically allowed: the native tool still applies its own policy.
	if _, err := e.Resolve(req.Path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Decision{Recognized: true}
		}
		return Decision{Recognized: true, WouldDeny: true, Reason: "UCO: requested path failed workspace/security validation"}
	}
	n, err := e.Count(req.Path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "uco: unable to count requested file; deferring to native tool: %v\n", err)
		return Decision{Recognized: true}
	}
	d := Decision{Recognized: true, Lines: n}
	if req.HasRange && req.EndLine >= req.StartLine && req.StartLine > 0 && req.EndLine-req.StartLine < e.MaxLines {
		return d
	}
	if n > e.MaxLines {
		d.WouldDeny = true
		d.Reason = fmt.Sprintf("UCO: %d-line file exceeds %d-line bounded-read policy. Read a targeted range; expand if needed.", n, e.MaxLines)
	}
	return d
}

// HandleCopilot prints exactly one JSON object. Observe never denies. The audit excludes raw arguments and source content.
func HandleCopilot(e *core.Engine, mode string, auditPath string, in io.Reader, out io.Writer) error {
	data, err := readEvent(mode, in)
	if err != nil {
		return err
	}
	ev, req, err := ParseCopilot(data)
	if err != nil {
		if _, writeErr := io.WriteString(out, "{}\n"); writeErr != nil {
			return fmt.Errorf("write copilot hook response: %w", writeErr)
		}
		if mode == "observe" {
			fmt.Fprintf(os.Stderr, "uco: ignoring invalid copilot hook event in observe mode: %v\n", err)
			return nil
		}
		return fmt.Errorf("invalid copilot hook event: %w", err)
	}
	d := Evaluate(e, req)
	if auditPath != "" {
		if err := audit(e, auditPath, ev.ToolName, req, d, mode); err != nil {
			return err
		}
	}
	result := map[string]any{}
	if mode == "enforce" && d.WouldDeny {
		result["permissionDecision"] = "deny"
		result["permissionDecisionReason"] = d.Reason
	}
	return json.NewEncoder(out).Encode(result)
}
func audit(e *core.Engine, path, tool string, req GateRequest, d Decision, mode string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	// Only create the audit file in an existing non-symlink directory; don't trust repo-supplied log paths.
	parent := filepath.Dir(abs)
	fi, err := os.Lstat(parent)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return errors.New("invalid audit directory")
	}
	realParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	realAbs := filepath.Join(realParent, filepath.Base(abs))
	rel, err := filepath.Rel(e.Root, realAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return errors.New("audit file must be inside workspace")
	}
	if fi, err := os.Lstat(realAbs); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			return errors.New("invalid audit file")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect audit file: %w", err)
	}
	f, err := os.OpenFile(realAbs, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	// Avoid logging absolute source paths or raw arguments, which may contain secrets.
	record := map[string]any{"time": time.Now().UTC().Format(time.RFC3339Nano), "agent": req.Agent, "tool_name": tool, "recognized": d.Recognized, "would_deny": d.WouldDeny, "mode": mode, "line_count": d.Lines, "has_range": req.HasRange}
	writeErr := json.NewEncoder(f).Encode(record)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("write audit record: %w", err)
	}
	return nil
}
