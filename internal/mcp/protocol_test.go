package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func newTestServer() *Server {
	s := NewServer("test", "0.1.0")
	s.Register("echo", "echoes its arg", map[string]any{"type": "object"},
		func(args json.RawMessage) (any, error) {
			var a struct{ Msg string }
			_ = json.Unmarshal(args, &a)
			return map[string]any{"echo": a.Msg}, nil
		})
	return s
}

func TestInitialize(t *testing.T) {
	resp := newTestServer().Handle(Request{JSONRPC: "2.0", ID: 1, Method: "initialize"})
	if resp.Error != nil {
		t.Fatalf("initialize errored: %v", resp.Error)
	}
	res := resp.Result.(map[string]any)
	if res["protocolVersion"] != "2024-11-05" {
		t.Fatalf("unexpected protocol version: %v", res["protocolVersion"])
	}
}

func TestToolsListHasRegisteredTool(t *testing.T) {
	resp := newTestServer().Handle(Request{JSONRPC: "2.0", ID: 2, Method: "tools/list"})
	res := resp.Result.(map[string]any)
	list := res["tools"].([]map[string]any)
	if len(list) != 1 || list[0]["name"] != "echo" {
		t.Fatalf("tools/list did not return the echo tool: %v", list)
	}
}

func TestToolsCallReturnsContent(t *testing.T) {
	params, _ := json.Marshal(map[string]any{"name": "echo", "arguments": map[string]any{"Msg": "hi"}})
	resp := newTestServer().Handle(Request{JSONRPC: "2.0", ID: 3, Method: "tools/call", Params: params})
	if resp.Error != nil {
		t.Fatalf("tools/call errored: %v", resp.Error)
	}
	res := resp.Result.(map[string]any)
	content := res["content"].([]map[string]any)
	if !strings.Contains(content[0]["text"].(string), "hi") {
		t.Fatalf("echo content missing: %v", content)
	}
}

func TestUnknownToolErrors(t *testing.T) {
	params, _ := json.Marshal(map[string]any{"name": "nope"})
	resp := newTestServer().Handle(Request{JSONRPC: "2.0", ID: 4, Method: "tools/call", Params: params})
	if resp.Error == nil || resp.Error.Code != -32602 {
		t.Fatalf("expected -32602 for unknown tool, got %v", resp.Error)
	}
}

func TestUnknownMethodErrors(t *testing.T) {
	resp := newTestServer().Handle(Request{JSONRPC: "2.0", ID: 5, Method: "frobnicate"})
	if resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("expected -32601 for unknown method, got %v", resp.Error)
	}
}

func TestServeRoundTrip(t *testing.T) {
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n"
	var out strings.Builder
	if err := newTestServer().Serve(strings.NewReader(in), &out); err != nil {
		t.Fatalf("serve error: %v", err)
	}
	if !strings.Contains(out.String(), "serverInfo") {
		t.Fatalf("serve output missing serverInfo: %s", out.String())
	}
}
