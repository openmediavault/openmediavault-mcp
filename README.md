# openmediavault-mcp

An [openmediavault](https://www.openmediavault.org) 8 plugin that exposes an
[MCP](https://modelcontextprotocol.io) server, so administrators can manage their NAS
from MCP clients such as Claude Code, Claude Desktop, VS Code, Cursor or Open WebUI.

![sysinfo](./docs/assets/sysinfo.png)
![filesystems](./docs/assets/filesystems.png)
![sharedfolders](./docs/assets/sharedfolders.png)

## Usage

1. Install the plugin and enable it in *Services → MCP → Settings*.
2. Create a token in *Services → MCP → Tokens*. Copy it, it is shown only once.
   Use a **read-only** token for clients that must not change anything.
3. Configure your client, e.g. for Claude Code:

   ```sh
   claude mcp add --transport http omv https://<host>/mcp --header "Authorization: Bearer <token>"
   ```

   For [OpenCode](https://opencode.ai/docs/mcp-servers), add the server to `opencode.json`
   (project) or `~/.config/opencode/opencode.json` (global) and provide the token via the
   environment variable `OMV_MCP_TOKEN`. OAuth must be disabled, because the server only
   accepts bearer tokens:

   ```jsonc
   {
     "$schema": "https://opencode.ai/config.json",
     "mcp": {
       "servers": {
         "omv": {
           "type": "remote",
           "url": "https://<host>/mcp",
           "oauth": false,
           "headers": { "Authorization": "Bearer {env:OMV_MCP_TOKEN}" }
         }
       }
     }
   }
   ```

   Check the connection with `opencode mcp list`.

The endpoint is `/mcp` on the port of the web interface. Use HTTPS, the token is sent with
every request.

Writing tools only **stage** configuration changes. They take effect when the client calls
`apply_pending_changes`, which clients should ask you to confirm.

## Development

```sh
make -C mcpd fix test                    # format and test, needs Go >= 1.25
dpkg-buildpackage -us -uc -b             # amd64 package
dpkg-buildpackage -us -uc -b -a arm64 -d # cross build (also armhf)
```

The repository mirrors the target filesystem like all openmediavault plugins; the Go daemon
lives in `mcpd/`. See [AGENTS.md](AGENTS.md) and [docs/](docs/): `design.md` (architecture and
decisions), `tools.md` (how to add a tool), `security.md` (threat model).

## History

This started as a Python/FastMCP prototype created during SUSE HackWeek 25 (see git history).
