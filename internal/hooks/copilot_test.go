package hooks

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

func TestToolArgsFormats(t *testing.T) {
	for _, data := range []string{`{"toolName":"view","toolArgs":{"path":"A.java"}}`, `{"toolName":"view","toolArgs":"{\"path\":\"A.java\"}"}`} {
		_, r, err := ParseCopilot([]byte(data))
		if err != nil || r.Path != "A.java" {
			t.Fatalf("parse %s: %+v %v", data, r, err)
		}
	}
}
func TestObserveAndEnforce(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Big.java"), []byte(strings.Repeat("line\n", 400)), 0600); err != nil {
		t.Fatal(err)
	}
	e, _ := core.New(root, 350)
	for _, tc := range []struct {
		mode string
		deny bool
	}{{"observe", false}, {"enforce", true}} {
		var out bytes.Buffer
		audit := filepath.Join(root, "audit.jsonl")
		err := HandleCopilot(e, tc.mode, audit, strings.NewReader(`{"toolName":"view","toolArgs":"{\"path\":\"Big.java\"}"}`), &out)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Contains(out.String(), `"permissionDecision":"deny"`)
		if got != tc.deny {
			t.Fatalf("mode %s output %s", tc.mode, out.String())
		}
	}
	b, _ := os.ReadFile(filepath.Join(root, "audit.jsonl"))
	if !strings.Contains(string(b), `"would_deny":true`) {
		t.Fatal("audit missing would_deny")
	}
	if strings.Contains(string(b), "Big.java") {
		t.Fatal("audit exposed path")
	}
	if !strings.Contains(string(b), `"agent":"copilot"`) {
		t.Fatal("audit missing copilot agent")
	}
}
func TestAuditWorkspaceAliasAndOutside(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "workspace")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	e, err := core.New(root, 350)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(base, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	inside := filepath.Join(alias, "workspace", "audit.jsonl")
	if err := audit(e, inside, "view", GateRequest{}, Decision{}, "observe"); err != nil {
		t.Fatalf("audit through workspace alias: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "audit.jsonl")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(alias, "outside.jsonl")
	if err := audit(e, outside, "view", GateRequest{}, Decision{}, "observe"); err == nil {
		t.Fatal("audit outside workspace was allowed")
	}
	if _, err := os.Stat(filepath.Join(base, "outside.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("unexpected outside audit file or stat error: %v", err)
	}
}
func TestBoundedAndOutside(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "Big.java"), []byte(strings.Repeat("line\n", 400)), 0600)
	e, _ := core.New(root, 350)
	_, bounded, _ := ParseCopilot([]byte(`{"toolName":"view","toolArgs":{"path":"Big.java","startLine":1,"endLine":30}}`))
	if Evaluate(e, bounded).WouldDeny {
		t.Fatal("bounded read blocked")
	}
	_, missing, _ := ParseCopilot([]byte(`{"toolName":"view","toolArgs":{"path":"DoesNotExist.java"}}`))
	if Evaluate(e, missing).WouldDeny {
		t.Fatal("missing file inside workspace should not be denied")
	}
	_, outside, _ := ParseCopilot([]byte(`{"toolName":"view","toolArgs":{"path":"../outside"}}`))
	if !Evaluate(e, outside).WouldDeny {
		t.Fatal("outside path not denied")
	}
}
func TestMalformedAndUnknown(t *testing.T) {
	root := t.TempDir()
	e, _ := core.New(root, 350)
	var out bytes.Buffer
	if err := HandleCopilot(e, "observe", "", strings.NewReader(`{"toolName":"view","toolArgs":"{bad"}`), &out); err != nil {
		t.Fatalf("observe mode should not return error: %v", err)
	}

	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatal(out.String())
	}
	out.Reset()
	if err := HandleCopilot(e, "enforce", "", strings.NewReader(`{"toolName":"view","toolArgs":"{bad"}`), &out); err == nil {
		t.Fatal("expected enforce parse error")
	}
	if strings.TrimSpace(out.String()) != "{}" {
		t.Fatal(out.String())
	}
	_, req, _ := ParseCopilot([]byte(`{"toolName":"run","toolArgs":{"command":"cat Big.java"}}`))
	if Evaluate(e, req).WouldDeny {
		t.Fatal("unknown tool denied")
	}
}

type errorWriter struct{ err error }

func (w errorWriter) Write([]byte) (int, error) { return 0, w.err }

func TestCopilotOverflowAndWriteFailure(t *testing.T) {
	payload := fmt.Sprintf(`{"toolName":"view","toolArgs":{"offset":%d,"limit":2}}`, math.MaxInt)
	if _, _, err := ParseCopilot([]byte(payload)); err == nil {
		t.Fatal("expected overflowing range to be rejected")
	}
	e, err := core.New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("write failure")
	err = HandleCopilot(e, "observe", "", strings.NewReader("{"), errorWriter{want})
	if !errors.Is(err, want) {
		t.Fatalf("expected write error, got %v", err)
	}
}
