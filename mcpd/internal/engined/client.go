// Package engined is a client for the openmediavault-engined RPC socket.
package engined

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

const DefaultSocket = "/var/lib/openmediavault/engined.sock"

// Error is an RPC error reported by engined. The remote stack trace is
// dropped on purpose, it must not reach the LLM.
type Error struct {
	Message string `json:"message"`
	Code    int    `json:"code"`
}

func (e *Error) Error() string { return e.Message }

// Client calls RPC methods as administrator. engined trusts the context sent
// by the peer, so access to the socket is root-equivalent.
type Client struct {
	Socket  string
	Timeout time.Duration // used when the context has no deadline
}

type request struct {
	Service string         `json:"service"`
	Method  string         `json:"method"`
	Params  any            `json:"params"`
	Context map[string]any `json:"context"`
}

type response struct {
	Response json.RawMessage `json:"response"`
	Error    *Error          `json:"error"`
}

// Call executes service.method. The result is decoded into out (may be nil).
// A new connection is used per call because engined serves one request per connection.
func (c *Client) Call(ctx context.Context, service, method string, params, out any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return fmt.Errorf("connect to engined: %w", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)

	req, err := json.Marshal(request{service, method, params, map[string]any{"username": "admin", "role": 1}})
	if err != nil {
		return err
	}
	if _, err = conn.Write(append(req, 0)); err != nil {
		return fmt.Errorf("write to engined: %w", err)
	}
	raw, err := bufio.NewReader(conn).ReadBytes(0)
	if err != nil {
		return fmt.Errorf("read from engined: %w", err)
	}
	var resp response
	if err = json.Unmarshal(raw[:len(raw)-1], &resp); err != nil {
		return fmt.Errorf("invalid engined response: %w", err)
	}
	if resp.Error != nil {
		return resp.Error
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(resp.Response, out)
}
