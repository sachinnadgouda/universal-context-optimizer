package mcp

import (
	"bytes"
	"encoding/json"
	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
	"strings"
	"testing"
)

func TestMCP(t *testing.T) {
	e, _ := core.New(t.TempDir(), 350)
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
