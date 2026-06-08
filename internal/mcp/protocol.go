// Package mcp is a minimal Model Context Protocol server over JSON-RPC on stdio.
//
// It implements the three methods a tool server needs: initialize, tools/list,
// and tools/call. Tools are registered with a JSON input schema and a handler.
package mcp

import (
	"bufio"
	"encoding/json"
	"io"
)

// Request is a JSON-RPC 2.0 request.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string  `json:"jsonrpc"`
	ID      any     `json:"id,omitempty"`
	Result  any     `json:"result,omitempty"`
	Error   *RPCErr `json:"error,omitempty"`
}

// RPCErr is a JSON-RPC error object.
type RPCErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Handler executes a tool call given its JSON arguments.
type Handler func(args json.RawMessage) (any, error)

// Tool is a registered tool definition.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	handler     Handler
}

// Server holds the registered tools and dispatches requests.
type Server struct {
	Name    string
	Version string
	tools   map[string]*Tool
	order   []string
}

// NewServer creates an MCP server.
func NewServer(name, version string) *Server {
	return &Server{Name: name, Version: version, tools: map[string]*Tool{}}
}

// Register adds a tool.
func (s *Server) Register(name, desc string, schema map[string]any, h Handler) {
	s.tools[name] = &Tool{Name: name, Description: desc, InputSchema: schema, handler: h}
	s.order = append(s.order, name)
}

// Tools returns the registered tool names in registration order.
func (s *Server) Tools() []string { return s.order }

// Handle dispatches a single request to a response.
func (s *Server) Handle(req Request) Response {
	switch req.Method {
	case "initialize":
		return ok(req.ID, map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		})
	case "tools/list":
		list := make([]map[string]any, 0, len(s.order))
		for _, n := range s.order {
			t := s.tools[n]
			list = append(list, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
		}
		return ok(req.ID, map[string]any{"tools": list})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		t, found := s.tools[p.Name]
		if !found {
			return fail(req.ID, -32602, "unknown tool: "+p.Name)
		}
		res, err := t.handler(p.Arguments)
		if err != nil {
			return fail(req.ID, -32603, err.Error())
		}
		payload, _ := json.Marshal(res)
		return ok(req.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": string(payload)}}})
	default:
		return fail(req.ID, -32601, "method not found: "+req.Method)
	}
}

func ok(id any, result any) Response { return Response{JSONRPC: "2.0", ID: id, Result: result} }
func fail(id any, code int, msg string) Response {
	return Response{JSONRPC: "2.0", ID: id, Error: &RPCErr{Code: code, Message: msg}}
}

// Serve reads newline-delimited JSON-RPC requests from r and writes responses to w.
func (s *Server) Serve(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req Request
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(fail(nil, -32700, "parse error: "+err.Error()))
			continue
		}
		if err := enc.Encode(s.Handle(req)); err != nil {
			return err
		}
	}
	return sc.Err()
}
