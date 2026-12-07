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
	"testing"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

func TestParseClaude(t *testing.T) {
	tests := []struct {
		name string
		data string
		want GateRequest
		err  bool
	}{
		{"unbounded", `{"tool_name":"Read","tool_input":{"file_path":"file.go"}}`, GateRequest{Agent: "claude", Tool: "Read", Path: "file.go"}, false},
		{"bounded", `{"tool_name":"Read","tool_input":{"file_path":"file.go","offset":10,"limit":20}}`, GateRequest{Agent: "claude", Tool: "Read", Path: "file.go", StartLine: 10, EndLine: 29, HasRange: true}, false},
		{"limit only", `{"tool_name":"Read","tool_input":{"limit":5}}`, GateRequest{Agent: "claude", Tool: "Read", StartLine: 1, EndLine: 5, HasRange: true}, false},
		{"offset only", `{"tool_name":"Read","tool_input":{"offset":5}}`, GateRequest{Agent: "claude", Tool: "Read", StartLine: 5, HasRange: true}, false},
		{"unknown tool", `{"tool_name":"Bash","tool_input":{"command":"ls"}}`, GateRequest{Agent: "claude", Tool: "Bash"}, false},
		{"missing tool", `{}`, GateRequest{}, true},
		{"invalid input", `{"tool_name":"Read","tool_input":{"limit":"10"}}`, GateRequest{}, true},
		{"overflow", fmt.Sprintf(`{"tool_name":"Read","tool_input":{"offset":%d,"limit":2}}`, int(^uint(0)>>1)), GateRequest{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseClaude([]byte(tt.data))
			if (err != nil) != tt.err || got != tt.want {
				t.Fatalf("ParseClaude() = %+v, %v; want %+v, error=%v", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestHandleClaudeDecisions(t *testing.T) {
	root := t.TempDir()
	for name, lines := range map[string]int{"Small.java": 10, "Big.java": 400} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.Repeat("line\n", lines)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	e, err := core.New(root, 350)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, mode, input string
		deny              bool
	}{
		{"small", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"Small.java"}}`, false},
		{"big observe", "observe", `{"tool_name":"Read","tool_input":{"file_path":"Big.java"}}`, false},
		{"big enforce", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"Big.java"}}`, true},
		{"bounded at limit", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"Big.java","offset":10,"limit":350}}`, false},
		{"oversized limit", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"Big.java","offset":1,"limit":351}}`, true},
		{"offset only", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"Big.java","offset":10}}`, true},
		{"missing", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"missing.java"}}`, false},
		{"outside", "enforce", `{"tool_name":"Read","tool_input":{"file_path":"../outside"}}`, true},
		{"unknown tool", "enforce", `{"tool_name":"Bash","tool_input":{"command":"cat Big.java"}}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := HandleClaude(e, tt.mode, "", strings.NewReader(tt.input), &out); err != nil {
				t.Fatal(err)
			}
			if !tt.deny {
				if out.Len() != 0 {
					t.Fatalf("expected no output, got %q", out.String())
				}
				return
			}
			var result struct {
				HookSpecificOutput struct {
					HookEventName            string `json:"hookEventName"`
					PermissionDecision       string `json:"permissionDecision"`
					PermissionDecisionReason string `json:"permissionDecisionReason"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			got := result.HookSpecificOutput
			if got.HookEventName != "PreToolUse" || got.PermissionDecision != "deny" || got.PermissionDecisionReason == "" {
				t.Fatalf("invalid denial: %+v", got)
			}
		})
	}
}

func TestHandleClaudeMalformed(t *testing.T) {
	e, err := core.New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStderr := os.Stderr
	os.Stderr = writer
	t.Cleanup(func() { os.Stderr = oldStderr })
	var out bytes.Buffer
	observeErr := HandleClaude(e, "observe", "", strings.NewReader(`{"tool_name":`), &out)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stderr = oldStderr
	warning, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if observeErr != nil || out.Len() != 0 || !strings.Contains(string(warning), "invalid claude hook event") {
		t.Fatalf("observe: error=%v output=%q warning=%q", observeErr, out.String(), warning)
	}
	if err := HandleClaude(e, "enforce", "", strings.NewReader(`{"tool_name":`), &out); err == nil || out.Len() != 0 {
		t.Fatalf("enforce: error=%v output=%q", err, out.String())
	}
}

func TestHandleClaudeInputLimits(t *testing.T) {
	e, err := core.New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"tool_name":"Read"}`
	exact := payload + strings.Repeat(" ", (1<<20)-len(payload))
	var out bytes.Buffer
	if err := HandleClaude(e, "observe", "", strings.NewReader(exact), &out); err != nil {
		t.Fatalf("exactly 1 MiB: %v", err)
	}
	for _, mode := range []string{"observe", "enforce"} {
		if err := HandleClaude(e, mode, "", strings.NewReader(exact+" "), &out); err == nil {
			t.Errorf("%s: expected oversized input error", mode)
		}
	}
	if err := HandleClaude(e, "invalid", "", strings.NewReader(payload), &out); err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestHandleClaudeAudit(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Big.java"), []byte(strings.Repeat("line\n", 400)), 0600); err != nil {
		t.Fatal(err)
	}
	e, err := core.New(root, 350)
	if err != nil {
		t.Fatal(err)
	}
	auditPath := filepath.Join(root, "audit.jsonl")
	input := `{"tool_name":"Read","tool_input":{"file_path":"Big.java"}}`
	for _, mode := range []string{"observe", "enforce"} {
		var out bytes.Buffer
		if err := HandleClaude(e, mode, auditPath, strings.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("Big.java")) || bytes.Contains(data, []byte(root)) || bytes.Contains(data, []byte("file_path")) {
		t.Fatalf("audit leaked input: %s", data)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	for _, mode := range []string{"observe", "enforce"} {
		var entry struct {
			Agent      string `json:"agent"`
			Tool       string `json:"tool_name"`
			Mode       string `json:"mode"`
			WouldDeny  bool   `json:"would_deny"`
			Recognized bool   `json:"recognized"`
		}
		if err := decoder.Decode(&entry); err != nil {
			t.Fatal(err)
		}
		if entry.Agent != "claude" || entry.Tool != "Read" || entry.Mode != mode || !entry.WouldDeny || !entry.Recognized {
			t.Fatalf("unexpected audit entry: %+v", entry)
		}
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("expected exactly two audit entries, got %v, %v", extra, err)
	}
}
