// Package server provides the HTTP handler: bearer token authentication and
// selection of the full or read-only MCP server.
package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/engined"
	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/tools"
)

const maxBodyBytes = 1 << 20

var tokenFormat = regexp.MustCompile(`^omvmcp_[A-Za-z0-9_-]{43}$`)

// New returns the handler for /mcp.
func New(rpc tools.Caller, reg *tools.Registry) http.Handler {
	full, readOnly := reg.Server(false), reg.Server(true)
	h := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		// Fail-safe: anything but an explicit write scope gets the read-only server.
		if ti := auth.TokenInfoFromContext(r.Context()); ti != nil && slices.Contains(ti.Scopes, "write") {
			return full
		}
		return readOnly
	}, &mcp.StreamableHTTPOptions{Stateless: true})
	protected := auth.RequireBearerToken(verifier(rpc), &auth.RequireBearerTokenOptions{
		AllowMissingExpiration: true, // tokens do not expire, they are revoked in the web UI
	})(h)
	mux := http.NewServeMux()
	mux.Handle("/mcp", http.MaxBytesHandler(protected, maxBodyBytes))
	return mux
}

// verifier checks the token live via the Mcp.verifyToken RPC, so revoking a
// token in the web UI takes effect immediately.
func verifier(rpc tools.Caller) auth.TokenVerifier {
	return func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		if !tokenFormat.MatchString(token) {
			return nil, auth.ErrInvalidToken
		}
		var r struct {
			Name     string `json:"name"`
			Readonly bool   `json:"readonly"`
		}
		err := rpc.Call(ctx, "Mcp", "verifyToken", map[string]any{"token": token}, &r)
		var rpcErr *engined.Error
		switch {
		case errors.As(err, &rpcErr):
			return nil, auth.ErrInvalidToken
		case err != nil:
			return nil, errors.New("token verification unavailable")
		}
		scopes := []string{"read"}
		if !r.Readonly {
			scopes = append(scopes, "write")
		}
		return &auth.TokenInfo{UserID: r.Name, Scopes: scopes}, nil
	}
}
