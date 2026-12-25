package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/engined"
	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/tools"
)

const (
	rwToken = "omvmcp_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	roToken = "omvmcp_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

type fakeRPC struct{}

func (fakeRPC) Call(_ context.Context, service, method string, params, out any) error {
	if method == "verifyToken" {
		switch params.(map[string]any)["token"] {
		case rwToken:
			return json.Unmarshal([]byte(`{"name":"rw","readonly":false}`), out)
		case roToken:
			return json.Unmarshal([]byte(`{"name":"ro","readonly":true}`), out)
		}
		return &engined.Error{Message: "invalid token"}
	}
	return json.Unmarshal([]byte(`{}`), out)
}

func post(h http.Handler, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestAuthAndToolSelection(t *testing.T) {
	h := New(fakeRPC{}, tools.NewRegistry(fakeRPC{}, tools.Catalogue()...))
	for _, tok := range []string{"", "garbage", "omvmcp_CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"} {
		if w := post(h, tok, list); w.Code != http.StatusUnauthorized {
			t.Errorf("token %q: got %d", tok, w.Code)
		}
	}
	rw, ro := post(h, rwToken, list), post(h, roToken, list)
	if rw.Code != 200 || ro.Code != 200 {
		t.Fatalf("got %d %d: %s", rw.Code, ro.Code, rw.Body)
	}
	if !strings.Contains(rw.Body.String(), `"reboot"`) {
		t.Error("full server lacks write tool")
	}
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"reboot","arguments":{}}}`
	if w := post(h, roToken, call); !strings.Contains(w.Body.String(), "unknown tool") {
		t.Errorf("read-only token could call reboot: %s", w.Body)
	}
}

func TestReadOnlyServerHasOnlyReadTools(t *testing.T) {
	srv := httptest.NewServer(New(fakeRPC{}, tools.NewRegistry(fakeRPC{}, tools.Catalogue()...)))
	defer srv.Close()
	result, err := connect(t, srv.URL, nil).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, tool := range result.Tools {
		listed[tool.Name] = true
	}
	for _, tool := range tools.Catalogue() {
		if listed[tool.Name] != tool.ReadOnly {
			t.Errorf("%s: listed %v, read-only %v", tool.Name, listed[tool.Name], tool.ReadOnly)
		}
	}
}

// bearer adds the token to every request of a real MCP client.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func connect(t *testing.T, url string, options *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, options)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   url + "/mcp",
		HTTPClient: &http.Client{Transport: bearer{roToken}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestElicitation(t *testing.T) {
	srv := httptest.NewServer(New(fakeRPC{}, tools.NewRegistry(fakeRPC{}, tools.Catalogue()...)))
	defer srv.Close()
	call := &mcp.CallToolParams{Name: "get_log", Arguments: map[string]any{}}

	// A client that can ask the user is asked which log to show.
	var asked *mcp.ElicitParams
	session := connect(t, srv.URL, &mcp.ClientOptions{
		ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			asked = req.Params
			return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"id": "dmesg"}}, nil
		},
	})
	result, err := session.CallTool(context.Background(), call)
	if err != nil || result.IsError {
		t.Fatalf("call with elicitation failed: %v %+v", err, result)
	}
	if asked == nil || !strings.Contains(asked.Message, "Which log") || !strings.Contains(fmt.Sprint(asked.RequestedSchema), "dmesg") {
		t.Fatalf("unexpected question %+v", asked)
	}

	// Null arguments must not crash the daemon when the answer is merged.
	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_log", Arguments: json.RawMessage("null")})
	if err != nil || result.IsError {
		t.Fatalf("call with null arguments failed: %v %+v", err, result)
	}

	// A client without elicitation gets the valid values to ask in the chat.
	session = connect(t, srv.URL, nil)
	result, err = session.CallTool(context.Background(), call)
	if err != nil || !result.IsError || !strings.Contains(result.Content[0].(*mcp.TextContent).Text, "Valid values") {
		t.Fatalf("expected an error with the valid values, got %v %+v", err, result)
	}
}
