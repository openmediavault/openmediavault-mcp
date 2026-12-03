// omv-mcpd is the MCP server of the openmediavault-mcp plugin.
package main

import (
	"flag"
	"log"
	"log/slog"
	"net/http"
	"time"

	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/engined"
	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/server"
	"github.com/openmediavault/openmediavault-mcp/mcpd/internal/tools"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8511", "address to listen on, keep it on localhost (TLS is done by nginx)")
	socket := flag.String("socket", engined.DefaultSocket, "path to the engined socket")
	flag.Parse()

	rpc := &engined.Client{Socket: *socket, Timeout: 30 * time.Second}
	srv := &http.Server{
		Addr:              *listen,
		Handler:           server.New(rpc, tools.NewRegistry(rpc, tools.Catalogue()...)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	slog.Info("listening", "addr", *listen)
	log.Fatal(srv.ListenAndServe())
}
