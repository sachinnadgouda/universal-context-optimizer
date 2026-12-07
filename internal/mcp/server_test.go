package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

func TestMCP(t *testing.T) {
	e, err := core.New(t.TempDir(), 350)
	if err != nil {
		t.Fatal(err)
	}
	s := Server{Engine: e}
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}` + "\n"
	var out bytes.Buffer
	if err := s.Serve(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatal(out.String())
	}
	for _, line := range lines {
		var x map[string]any
		if err := json.Unmarshal([]byte(line), &x); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTextResultMarshalError(t *testing.T) {
	result := textResult(make(chan int)).(map[string]any)
	if result["isError"] != true {
		t.Fatalf("expected error result, got %v", result)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestServeWriteError(t *testing.T) {
	want := errors.New("write failure")
	err := (Server{}).Serve(strings.NewReader("{\"id\":1,\"method\":\"ping\"}\n"), failingWriter{want})
	if !errors.Is(err, want) {
		t.Fatalf("expected write error, got %v", err)
	}
	if err := (Server{}).Serve(strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
}
