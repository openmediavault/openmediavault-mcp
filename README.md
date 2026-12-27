# openmediavault-mcp

An [openmediavault](https://www.openmediavault.org) plugin that exposes an
[MCP](https://modelcontextprotocol.io) server, so administrators can manage their NAS
from MCP clients such as Claude Code, Claude Desktop, VS Code, Cursor or Open WebUI.

## Features

| Area | Read | Change |
|------|------|--------|
| System | information, processes, services, logs, plugins, background jobs | reboot, shutdown, standby |
| Updates | available updates | update the package index, install updates |
| Storage | disks, S.M.A.R.T., filesystems, snapshots | – |
| Shared folders | folders, privileges | create folders, set privileges |
| SMB and NFS | shares, status | create, update and delete shares |
| Services | SSH status | enable or disable SMB, NFS, SSH and rsyncd |
| Users and groups | users, groups | delete users, create and delete groups, change members |
| Scheduled tasks and rsync | tasks, rsync jobs | create, update, delete and run tasks |
| Network | interfaces | – |

Creating users and setting passwords is deliberately not possible: secrets are never passed
through the model. See [docs/tools.md](docs/tools.md) for all tools.

## Screenshots

Ask Claude Code for the disks:

![List of disks, asked in Claude Code](./docs/assets/claude_disks.png)

The tools of the server in Claude Code:

![Tools of the omv server in Claude Code](./docs/assets/claude_tools.png)

Ask about the system information:

![System information of the NAS, asked in Open WebUI](./docs/assets/sysinfo.png)

List the disks:

![List of disks, asked in Open WebUI](./docs/assets/disks.png)

List the filesystems:

![List of filesystems, asked in Open WebUI](./docs/assets/filesystems.png)

List the shared folders:

![List of shared folders, asked in Open WebUI](./docs/assets/sharedfolders.png)

## Installation

The plugin requires openmediavault 8.9.5 or later. Build the
package (see [Development](#development)), copy it to your NAS and install it as root:

```sh
apt-get install ./openmediavault-mcp_<version>_<arch>.deb
```

## Usage

1. Enable the plugin in *Services → MCP → Settings* and apply the configuration changes.
2. Create a token in *Services → MCP → Tokens*. Copy it, it is shown only once.
   Use a **read-only** token for clients that must not change anything.
3. Configure your client, e.g. for Claude Code:

   ```sh
   claude mcp add --transport http omv https://<host>/mcp --header "Authorization: Bearer <token>"
   ```

   For [OpenCode](https://opencode.ai/docs/mcp-servers), add the server to `opencode.json`
   (project) or `~/.config/opencode/opencode.json` (global) and provide the token via the
   environment variable `OMV_MCP_TOKEN`. The syntax is for **OpenCode v2**, which expects
   server names under `mcp.servers`. OAuth must be disabled, because the server only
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

The `omv_*` targets of `debian/rules`, e.g. `omv_lint_go` and `omv_lint_php`, are provided by
[openmediavault-build-tools](https://github.com/openmediavault/openmediavault-build-tools).

The repository mirrors the target filesystem like all openmediavault plugins; the Go daemon
lives in `mcpd/`. See [CONTRIBUTING.md](CONTRIBUTING.md), [AGENTS.md](AGENTS.md) and [docs/](docs/):
`design.md` (architecture and decisions), `tools.md` (how to add a tool), `security.md`
(threat model).

## SUSE Hack Week

This project was created as part of SUSE Hack Week 25 and 26.
