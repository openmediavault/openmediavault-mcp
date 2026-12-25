package engined

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"
)

// fake serves one request and replies with the given raw JSON.
func fake(t *testing.T, reply string) (sock string, got chan request) {
	t.Helper()
	sock = filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got = make(chan request, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		raw, _ := bufio.NewReader(conn).ReadBytes(0)
		var r request
		_ = json.Unmarshal(raw[:len(raw)-1], &r)
		got <- r
		_, _ = conn.Write(append([]byte(reply), 0))
	}()
	return
}

func TestCallSuccess(t *testing.T) {
	sock, got := fake(t, `{"response":{"hostname":"nas"},"error":null}`)
	c := &Client{Socket: sock, Timeout: time.Second}
	var out map[string]string
	if err := c.Call(context.Background(), "System", "getInformation", nil, &out); err != nil {
		t.Fatal(err)
	}
	if out["hostname"] != "nas" {
		t.Fatalf("unexpected result %v", out)
	}
	r := <-got
	if r.Service != "System" || r.Method != "getInformation" || r.Context["username"] != "admin" || r.Context["role"] != float64(1) {
		t.Fatalf("unexpected request %+v", r)
	}
}

func TestCallErrorDropsTrace(t *testing.T) {
	sock, _ := fake(t, `{"response":null,"error":{"message":"boom","code":5,"trace":"secret stack"}}`)
	c := &Client{Socket: sock, Timeout: time.Second}
	err := c.Call(context.Background(), "X", "y", nil, nil)
	if err == nil || err.Error() != "boom" {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestCallNoSocket(t *testing.T) {
	c := &Client{Socket: "/nonexistent", Timeout: time.Second}
	if err := c.Call(context.Background(), "X", "y", nil, nil); err == nil {
		t.Fatal("expected error")
	}
}
