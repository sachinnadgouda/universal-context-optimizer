package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

func ParseClaude(data []byte) (GateRequest, error) {
	var event struct {
		ToolName  string `json:"tool_name"`
		ToolInput struct {
			FilePath string `json:"file_path"`
			Offset   int    `json:"offset"`
			Limit    int    `json:"limit"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return GateRequest{}, err
	}
	if event.ToolName == "" {
		return GateRequest{}, errors.New("missing tool_name")
	}
	req := GateRequest{Agent: "claude", Tool: event.ToolName, Path: event.ToolInput.FilePath}
	if event.ToolInput.Offset > 0 {
		req.StartLine = event.ToolInput.Offset
		req.HasRange = true
	}
	if event.ToolInput.Limit > 0 {
		if req.StartLine == 0 {
			req.StartLine = 1
		}
		if event.ToolInput.Limit-1 > int(^uint(0)>>1)-req.StartLine {
			return GateRequest{}, errors.New("read range exceeds maximum integer")
		}
		req.EndLine = req.StartLine + (event.ToolInput.Limit - 1)
		req.HasRange = true
	}
	return req, nil
}

func HandleClaude(e *core.Engine, mode string, auditPath string, in io.Reader, out io.Writer) error {
	if mode != "observe" && mode != "enforce" {
		return errors.New("mode must be observe or enforce")
	}
	data, err := io.ReadAll(io.LimitReader(in, 1<<20+1))
	if err != nil {
		return err
	}
	if len(data) > 1<<20 {
		return errors.New("hook event too large")
	}
	req, err := ParseClaude(data)
	if err != nil {
		if mode == "observe" {
			fmt.Fprintf(os.Stderr, "uco: ignoring invalid claude hook event in observe mode: %v\n", err)
			return nil
		}
		return fmt.Errorf("invalid claude hook event: %w", err)
	}
	d := Evaluate(e, req)
	if auditPath != "" {
		if err := audit(e, auditPath, req.Tool, req, d, mode); err != nil {
			return err
		}
	}
	if mode != "enforce" || !d.WouldDeny {
		return nil
	}
	return json.NewEncoder(out).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":            "PreToolUse",
			"permissionDecision":       "deny",
			"permissionDecisionReason": d.Reason,
		},
	})
}
