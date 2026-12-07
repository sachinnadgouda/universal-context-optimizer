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
	if err := setLimit(&req, event.ToolInput.Limit); err != nil {
		return GateRequest{}, err
	}
	return req, nil
}

func HandleClaude(e *core.Engine, mode string, auditPath string, in io.Reader, out io.Writer) error {
	data, err := readEvent(mode, in)
	if err != nil {
		return err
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
