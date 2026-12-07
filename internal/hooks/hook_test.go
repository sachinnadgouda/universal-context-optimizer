package hooks

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }

func TestHookInputErrors(t *testing.T) {
	e, err := core.New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	handlers := map[string]func(*core.Engine, string, string, io.Reader, io.Writer) error{
		"claude": HandleClaude, "copilot": HandleCopilot,
	}
	want := errors.New("input failure")
	for name, handler := range handlers {
		t.Run(name, func(t *testing.T) {
			if err := handler(e, "observe", "", errorReader{want}, io.Discard); !errors.Is(err, want) {
				t.Fatalf("expected wrapped input error, got %v", err)
			}
			if err := handler(e, "enforce", "", strings.NewReader(strings.Repeat(" ", maxEventBytes+1)), io.Discard); err == nil {
				t.Fatal("expected input size error")
			}
			if err := handler(e, "invalid", "", bytes.NewReader(nil), io.Discard); err == nil {
				t.Fatal("expected invalid mode error")
			}
		})
	}
}

func TestSetLimitBoundary(t *testing.T) {
	req := GateRequest{StartLine: math.MaxInt}
	if err := setLimit(&req, 1); err != nil || req.EndLine != math.MaxInt || !req.HasRange {
		t.Fatalf("expected valid maximum range: %+v, %v", req, err)
	}
	if err := setLimit(&req, 2); err == nil {
		t.Fatal("expected overflow error")
	}
}
