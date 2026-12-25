// Package tools contains the MCP tools.
//
// A tool is declared with Read, Write or Destructive, a name, a description
// and a handler. The handler gets the validated arguments as a struct, whose
// fields and `jsonschema` tags define the input schema:
//
//	Read("get_user", "Get a user account by name.",
//		func(rpc RPC, in byUser) (any, error) {
//			return rpc.Call("UserMgmt", "getUser", in)
//		})
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Caller executes an openmediavault RPC. *engined.Client implements it.
type Caller interface {
	Call(ctx context.Context, service, method string, params, out any) error
}

type Tool struct {
	Name     string
	ReadOnly bool // only read-only tools are available with a read-only token
	spec     *mcp.Tool
	schema   *jsonschema.Resolved
	run      func(rpc RPC, args json.RawMessage) (any, error)
}

// Read declares a tool that does not change anything.
func Read[In any](name, description string, handler func(RPC, In) (any, error)) Tool {
	return newTool(name, description, &mcp.ToolAnnotations{ReadOnlyHint: true}, handler)
}

// Write declares a tool that changes the configuration.
func Write[In any](name, description string, handler func(RPC, In) (any, error)) Tool {
	return newTool(name, description, &mcp.ToolAnnotations{DestructiveHint: ptr(false)}, handler)
}

// Destructive declares a tool that deletes data or affects the running
// system. Clients ask the user for confirmation before they call it.
func Destructive[In any](name, description string, handler func(RPC, In) (any, error)) Tool {
	return newTool(name, description, &mcp.ToolAnnotations{DestructiveHint: ptr(true)}, handler)
}

func newTool[In any](name, description string, annotations *mcp.ToolAnnotations, handler func(RPC, In) (any, error)) Tool {
	// Errors here are programming errors in the catalogue, so fail at startup.
	schema := must(jsonschema.For[In](nil))
	annotations.OpenWorldHint = ptr(false)
	return Tool{
		Name:     name,
		ReadOnly: annotations.ReadOnlyHint,
		spec:     &mcp.Tool{Name: name, Description: description, InputSchema: schema, Annotations: annotations},
		schema:   must(schema.Resolve(nil)),
		run: func(rpc RPC, args json.RawMessage) (any, error) {
			var in In
			if len(args) > 0 {
				if err := json.Unmarshal(args, &in); err != nil {
					return nil, err
				}
			}
			return handler(rpc, in)
		},
	}
}

// Version is set by the linker, see mcpd/Makefile.
var Version = "dev"

// Registry builds the MCP servers from a list of tools.
type Registry struct {
	caller Caller
	tools  []Tool
}

func NewRegistry(caller Caller, tools ...Tool) *Registry {
	return &Registry{caller: caller, tools: tools}
}

// Server returns a new MCP server. The read-only server does not contain any
// write tool at all, so no per-call permission check can be forgotten.
func (r *Registry) Server(readOnly bool) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "openmediavault-mcp", Version: Version}, nil)
	for _, t := range r.tools {
		if readOnly && !t.ReadOnly {
			continue
		}
		s.AddTool(t.spec, r.handler(t))
	}
	return s
}

func (r *Registry) handler(t Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		text, err := r.call(ctx, t, req.Params.Arguments, req)
		// The audit log never contains arguments, they may hold sensitive data.
		slog.Info("tool call", "token", tokenName(req), "tool", t.Name, "ok", err == nil,
			"client", clientName(req), "elicitation", canElicit(req), "answered", len(req.Params.InputResponses) > 0)

		var ask *choice
		switch {
		case errors.As(err, &ask) && canElicit(req) && len(req.Params.InputResponses) == 0:
			return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{answerKey: ask.elicitation()}}, nil
		case err != nil:
			return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
	}
}

// call runs a tool. If req carries the answer of an elicitation, the chosen
// values are added to the arguments.
func (r *Registry) call(ctx context.Context, t Tool, raw json.RawMessage, req *mcp.CallToolRequest) (string, error) {
	args, err := parseArguments(raw)
	if err != nil {
		return "", err
	}
	chosen, err := answer(req)
	if err != nil {
		return "", err
	}
	maps.Copy(args, chosen)
	if err := t.schema.Validate(args); err != nil {
		return "", err
	}
	merged, err := json.Marshal(args)
	if err != nil {
		return "", err
	}
	result, err := t.run(RPC{ctx: ctx, caller: r.caller}, merged)
	if err != nil {
		return "", err
	}
	text, err := Redact(result)
	return string(text), err
}

func parseArguments(raw json.RawMessage) (map[string]any, error) {
	args := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
	}
	if args == nil { // the JSON value null
		args = map[string]any{}
	}
	return args, nil
}

func clientName(req *mcp.CallToolRequest) string {
	if info := req.ClientInfo(); info != nil {
		return info.Name + "/" + info.Version
	}
	return "unknown"
}

func tokenName(req *mcp.CallToolRequest) string {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return "unknown"
	}
	return req.Extra.TokenInfo.UserID
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func ptr[T any](v T) *T { return &v }
