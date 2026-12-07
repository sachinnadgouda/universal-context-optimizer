package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/sachinnadgouda/universal-context-optimizer/internal/core"
)

type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}
type Server struct{ Engine *core.Engine }

func tool(name, desc string, properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{"name": name, "description": desc, "inputSchema": schema}
}
func (s Server) Handle(req Request) any {
	switch req.Method {
	case "initialize":
		return map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "universal-context-optimizer", "version": "0.2.0"}}
	case "ping":
		return map[string]any{}
	case "tools/list":
		return map[string]any{"tools": []any{
			tool("read_bounded", "Read bounded workspace lines; secret-like lines redacted", map[string]any{"path": map[string]string{"type": "string"}, "start": map[string]string{"type": "integer"}, "end": map[string]string{"type": "integer"}}, "path"),
			tool("filter_command_output", "Lossy deterministic diagnostic extraction; supply text, preserve original externally", map[string]any{"text": map[string]string{"type": "string"}}, "text"),
			tool("optimizer_help", "Describe capabilities and limitations", map[string]any{}),
		}}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return errResult(err.Error())
		}
		switch p.Name {
		case "read_bounded":
			var a struct {
				Path  string `json:"path"`
				Start int    `json:"start"`
				End   int    `json:"end"`
			}
			if err := json.Unmarshal(p.Arguments, &a); err != nil {
				return errResult(err.Error())
			}
			r, err := s.Engine.Read(a.Path, a.Start, a.End)
			if err != nil {
				return errResult(err.Error())
			}
			return textResult(r)
		case "filter_command_output":
			var a struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(p.Arguments, &a); err != nil {
				return errResult(err.Error())
			}
			if len(a.Text) > int(core.MaxInputBytes) {
				return errResult("input too large")
			}
			return textResult(s.Engine.Filter(a.Text))
		case "optimizer_help":
			return textResult(map[string]any{"usage": "Use read_bounded for targeted source lines; filter_command_output for logs; filtering is lossy; no automatic interception via MCP", "security": "local-only, no execution or delegation"})
		default:
			return errResult("unknown tool")
		}
	default:
		return map[string]any{}
	}
}
func textResult(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return errResult("failed to encode tool result: " + err.Error())
	}
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(b)}}}
}
func errResult(msg string) any {
	return map[string]any{"isError": true, "content": []map[string]string{{"type": "text", "text": msg}}}
}
func (s Server) Serve(r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 16<<20)
	for scanner.Scan() {
		var req Request
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			fmt.Fprintf(os.Stderr, "uco: ignoring invalid MCP request: %v\n", err)
			continue
		}
		if req.Method == "notifications/initialized" {
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		res := s.Handle(req)
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": res}
		b, err := json.Marshal(reply)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintln(w, string(b)); err != nil {
			return err
		}
	}
	return scanner.Err()
}
func Run(e *core.Engine) error { return (Server{Engine: e}).Serve(os.Stdin, os.Stdout) }
