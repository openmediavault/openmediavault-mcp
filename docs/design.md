# Design

Architecture, decisions and OMV internals. See also [tools.md](tools.md) and [security.md](security.md).

## Implementation status and deviations from the original plan

Implemented: Go daemon (`mcpd/`: engined client, tool registry, bearer auth, full and read-only
server, tools in `internal/tools/*.go`), OMV side (datamodels, `Mcp` RPC, module, confdb,
workbench pages, salt state, systemd unit) and the `debian/` packaging (amd64, arm64, armhf).
Not yet tested on a real OMV system, see section 11.

Deviations:
- Create tools set their defaults in the handler instead of fetching them with `Mcp.getDataModel`:
  the RPC schema of a service often differs from its `conf.*` datamodel, so generic defaults
  would add fields the RPC rejects. `get_config_schema` still exposes schema and defaults so the
  LLM can fill `options`.
- No update helper yet. Add `RPC.Update` (get, merge, keep uuid, set) when the first update tool is needed.
- Groups and users are keyed by name, not uuid: `create_group` calls `UserMgmt.setGroup` directly.
- The first version used struct types (`RPCTool`, `CreateTool`) and a hand-written parameter
  validator. Replaced by handler functions with schema-derived inputs: shorter and easier to read.
- Helper RPC `Mcp.getDataModel` only accepts ids matching `^conf\.`.
- `omv-engined` logs RPC params when debug logging is on, so `verifyToken` then logs tokens.
  Never enable engined debug logging on a production system with MCP tokens.
- The Podman findings in the last sections are outdated: `openmediavault-filebrowser` already uses
  Quadlets in the current sources.

## 1. Goal

An openmediavault plugin `openmediavault-mcp` that exposes an MCP (Model Context
Protocol) server so administrators can manage their NAS from MCP clients running
on their own machine (Claude Code, Claude Desktop, VS Code, Cursor, Open WebUI/mcpo, …).

## 2. Decision log

| # | Decision | Why |
|---|----------|-----|
| D1 | **Go** with the official SDK `github.com/modelcontextprotocol/go-sdk` (v1.9.0) | Single static binary, no container, cross-compiles to arm64/armhf on amd64 without QEMU (`CGO_ENABLED=0`), stable API (FastMCP had 2 major releases in 2026), tiny footprint. |
| D2 | **Native .deb, no Podman** | Container = registry, multi-arch images, image updates, pull failures, two-layer debugging; engined socket cannot be bind-mounted reliably (engined unlinks/recreates it on restart). |
| D3 | **Talk to OMV via the engined Unix socket**, not `rpc.php` | No stored admin password, no web session timeout, no clash with 2FA plugins, no TLS to localhost. |
| D4 | **Bearer tokens** for inbound auth | Clients run on the user's host; all relevant clients support custom headers. OAuth not needed. |
| D5 | **Admins only** – tokens are not bound to users, every RPC runs in admin context | Non-admin OMV role can do almost nothing via RPC; MCP is an administration tool. |
| D6 | **Read-only tokens** | Per-token flag. Limits blast radius of a leaked token. |
| D7 | **TLS via OMV's nginx** (`location = /mcp` in the existing web UI server block) | Reuses OMV certificate/port, no extra port, no Caddy. |
| D8 | **HTTPS not enforced** – service page shows a static warning hint only | Keeps get/set RPC trivial. |
| D9 | **Build on the developer host** (`dpkg-buildpackage`), no CI/pbuilder for now | Dev host has Go ≥ 1.25. Static binary ⇒ host distro irrelevant. No `vendor/` (`go.sum` pins integrity); add it if an offline build is introduced. |
| D10 | **Plugin lives in this repo** (Go code + `debian/` + OMV files) | – |
| D11 | Python prototype, Dockerfile, docker-compose, package.json, `.idea/` are **removed** | History stays in git (commit 130e1ba). |
| D12 | **Two prebuilt MCP servers** (full, read-only) selected per request by token flag | Read-only server simply does not contain write tools ⇒ no per-call checks needed. |
| D13 | **`DynamicUser=yes` + `SupplementaryGroups=openmediavault-engined`** | No user creation in postinst, strong default sandboxing. |
| D14 | **Central secret redaction** of all tool results | Tool output goes to a third-party LLM provider (see §6). |
| D15 | **No generic "call any RPC" tool**, ever | It would bypass the read-only/destructive classification. |
| D16 | **Secrets are never tool inputs** (no passwords via the LLM) ⇒ `create_user` dropped from v1 | Prompts and tool args are stored by LLM providers/clients. |
| D17 | **Tokens have their own iterable datamodel** `conf.service.mcp.token` (`.//services/mcp/tokens/item`), also defined in the parent `conf.service.mcp` as `tokens.item[]` | OMV data model conventions (see `AGENTS.md` of the openmediavault repo): iterable models are part of their parent model and new models use the element name `item`. Token CRUD notifies `org.openmediavault.conf.service.mcp.token`; listeners match the ID exactly, so it does not mark the `mcp` module dirty, and tokens are read live. `Mcp.get` removes `tokens` so no hashes reach the UI. |
| D18 | `apply_pending_changes` calls `Config.applyChanges` **synchronously** (long timeout) | No background-job/filename handling (Exec.getOutput accepts arbitrary paths – must not be LLM-controlled). If the client times out, the apply continues; `get_pending_changes` shows the outcome. |
| D19 | **No tools for other plugins** (e.g. md RAID, nut, podman) for now | Only core RPCs, which exist on every system. Plugin tools would need detection of installed plugins and a daemon restart after plugin installs. Core tools may still show plugin data (e.g. `list_services`, `get_log`, `list_plugins`). |
| D20 | **Stay stateless and use the newest MCP features** (multi round-trip requests, MCP 2026-07-28) | The specification moves to sessionless servers (SEP-2567); MRTR (SEP-2322) lets the server ask the user (elicitation) without a session. Stateless means no session table, nothing lost when `omv-mcpd` restarts (every deploy/upgrade), no session ids to protect. Clients that do not support the new revision simply get the fallback (an error that lists valid values); no session mode is built for them. |

### Rejected alternatives (keep for reference)
- **Python from Debian packages**: impossible on trixie. `fastmcp` not in Debian at all;
  `python-mcp` 2.3.0 only in sid; FastMCP 4.2.6 needs pydantic ≥2.12 (trixie 2.10.6),
  starlette ≥1.0.1 (trixie 0.46.1), sse-starlette ≥3 (trixie 2.3.4), httpx2 (not packaged).
- **Python/FastMCP in a container (Quadlet)**: works, but see D2/D3.
- **Python venv inside the .deb (dh-virtualenv)**: ~60 PyPI deps to maintain, arch-specific (pydantic-core).
- **PHP inside OMV (`modelcontextprotocol/php-sdk` v0.10)**: pre-1.0, many composer deps, php-fpm streaming limits.
- **Popularity** (2026-12): Python/TS dominate (python-sdk 25k★, fastmcp 28.8k★, PyPI `mcp` ~350M/month,
  npm sdk ~379M/month); Go third (go-sdk 5.4k★, mark3labs/mcp-go 9.3k★) but used by
  github/github-mcp-server (34.9k★). Not decisive: our server is a thin RPC wrapper.
- **Background apply + `get_task_status` tool**: needs the bg status filename round-tripped through
  the LLM into `Exec.getOutput` (arbitrary file path) – rejected (D18).
- **Token cache in the Go server**: not needed until measured slow; would delay revocation.

## 3. Architecture

```
MCP client (user host)
  └─ HTTPS, Authorization: Bearer <token>
     └─ OMV nginx: location = /mcp   (/etc/nginx/openmediavault-webgui.d/openmediavault-mcp.conf)
        └─ http://127.0.0.1:8511   omv-mcpd (Go, systemd: openmediavault-mcpd.service)
           ├─ auth middleware ─► engined.sock: Mcp.verifyToken {token} → {name, readonly}
           ├─ getServer(req)   ─► full server | read-only server
           └─ tool call        ─► engined.sock: <Service>.<method>, admin context
```

### Repo layout
Same convention as all plugins in `/home/vot/git/openmediavault/deb/*` (e.g. `openmediavault-usbbackup`):
the repo root mirrors the **target filesystem** (`usr/`, `srv/`), `debian/` next to it.
Source code that must be built lives in a **component-named directory at the root**, exactly like
core's `deb/openmediavault/workbench/` (Angular source, built in `override_dh_auto_build`,
installed with `dh_install`). For us that is `mcpd/` = a self-contained Go module.
Naming follows core: daemon `usr/sbin/omv-engined` ↔ `openmediavault-engined.service`
⇒ ours `usr/sbin/omv-mcpd` ↔ `openmediavault-mcpd.service`.

```
openmediavault-mcp/                       (repo root = plugin root)
├── AGENTS.md  README.md  LICENSE  .editorconfig  .gitignore
├── docs/                                 design.md, tools.md, security.md   (not packaged)
├── debian/
│   ├── changelog  compat(12)  control  copyright  rules  source/format  .gitignore
│   ├── openmediavault-mcp.install        usr/share/openmediavault/* + srv/*
│   ├── openmediavault-mcp.openmediavault-mcpd.service
│   ├── openmediavault-mcp.postinst  .postrm  .prerm  .triggers
├── mcpd/                                 Go module (not packaged as source)
│   ├── go.mod  go.sum                    module github.com/openmediavault/openmediavault-mcp/mcpd
│   ├── cmd/omv-mcpd/main.go              flags: -listen 127.0.0.1:8511, -socket /var/lib/openmediavault/engined.sock
│   └── internal/
│       ├── engined/   client.go client_test.go
│       ├── tools/     tool.go rpc.go config.go redact.go + system.go storage.go shares.go users.go network.go (+ _test.go)
│       └── server/    server.go server_test.go
├── srv/salt/omv/deploy/mcp/
│   ├── init.sls  default.sls  files/openmediavault-mcp.conf.j2
└── usr/share/openmediavault/
    ├── confdb/create.d/conf.service.mcp.sh
    ├── datamodels/conf.service.mcp.json  conf.service.mcp.token.json  rpc.mcp.json
    ├── engined/module/mcp.inc  engined/rpc/mcp.inc
    ├── locale/                            (pot/po later, via omv_build_pot)
    └── workbench/component.d/ navigation.d/ route.d/   (services.mcp*.yaml, omv-services-mcp-*.yaml)
```
Why not `src/` or `pkg/`: `pkg/` in Go means "importable library packages for other modules"
(we use `internal/`); `src/` works but says nothing. A component name matches core (`workbench/`).

### Build: mcpd/Makefile and debian/rules
`mcpd/Makefile` is the single place that knows how to build the daemon:
`make build` (static binary `mcpd/build/omv-mcpd`, `CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"`),
`make test` (`go vet` + `go test`), `make fix` (`go fmt` + `go mod tidy`), `make clean`.
It lives in `mcpd/`, not in the repo root, because dh would run a root `Makefile` on its own and
the root mirrors the target filesystem.

`debian/rules` only maps `DEB_HOST_ARCH` to `GOARCH` (armhf → `arm` + `GOARM=7`, unsupported
arches fail) and calls `$(MAKE) -C mcpd build|test|clean`. Tests always run natively
(`env -u GOARCH -u GOARM`), also when cross building. strip/dwz/shlibdeps are skipped (static
binary, no cross binutils needed). `-include ../openmediavault.mk` plus an empty rule for it makes the
shared helper targets available when the repo is cloned into `openmediavault/deb/`.

### Integration with the openmediavault repo (separate repo, always `main`)
The plugin stays in its own repo (`github.com/openmediavault/openmediavault-mcp`). To build it together
with the other plugins, use a **nested clone** that the parent repo ignores – no gitlink, no SHA to update:
```sh
cd ~/git/openmediavault/deb
git clone git@github.com:openmediavault/openmediavault-mcp.git openmediavault-mcp
echo "/deb/openmediavault-mcp/" >> ../.git/info/exclude      # local only; or commit it to ../.gitignore
cd openmediavault-mcp && git pull                            # = "always main"
```
- `deb/Makefile` picks it up (`find . -maxdepth 1 -name 'openmediavault*' -type d`) for `binary`,
  `omv_build_pot`, `omv_fix_php`; `-include ../openmediavault.mk` resolves.
- Standalone (outside `deb/`): `-include` silently skips the mk file; `dpkg-buildpackage` still works,
  only the translation/php-cs-fixer helper targets are missing.
- Optional convenience: `ln -s ~/git/openmediavault/deb/openmediavault-mcp ~/git/openmediavault-mcp`
  (symlink *to* the nested clone, never the other way round).
- Transifex: one-time entry in `deb/.tx/config` (like `openmediavault-usbbackup`, L161–165).
- Rejected: **submodule** (parent always pins a SHA, even with `branch = main`; `update --remote`
  leaves the parent dirty until committed), **subtree** (copies + manual pull/commit),
  **symlink inside `deb/`** (`..` resolves physically ⇒ `../openmediavault.mk` not found;
  `find -type d` skips symlinks).

## 4. Code design

### engined
```go
type Client struct { Socket string; Timeout time.Duration }
// Call sends {service, method, params, context:{username:"admin", role:1}} + "\0",
// reads until "\0", returns response or *Error{Message, Code} (stack trace dropped).
func (c *Client) Call(ctx context.Context, service, method string, params, out any) error
```
One connection per call (engined forks per connection, socket is recreated on engined restart).

### tools
A tool is a value created by `Read`, `Write` or `Destructive` (annotations and read-only flag) with a
name, a description and a handler `func(rpc RPC, in In) (any, error)`. The input schema is derived
from the struct `In` with `github.com/google/jsonschema-go` (`json` tag = name, `omitempty` = optional,
`jsonschema` tag = description, unknown fields rejected). `RPC` wraps the openmediavault RPC calls of one tool call:
`Call`, `CallInto`, `Stage` (call + pending changes), `Create` (fields ← options ← forced
`uuid = NEW_UUID`, then `Stage`), `WithTimeout`. Helpers `call(service, method)` and
`list(service, method)` cover RPCs without arguments.

```go
Read("get_user", "Get a user account by name.",
    func(rpc RPC, in byName) (any, error) {
        return rpc.Call("UserMgmt", "getUser", in)
    }),
```

`Registry.Server(readOnly)` registers the tools (the read-only server only gets `Read` tools) and
wraps every handler: schema validation → handler → redaction → audit log (token name, tool, ok).
OMV errors become `IsError` results. Extending = add a value to the catalogue file of the area
(`system.go`, `storage.go`, `shares.go`, `users.go`, `network.go`).

### server
- `auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})`;
  verifier calls `Mcp.verifyToken`, returns `TokenInfo{UserID: name, Scopes: ["read"] | ["read","write"]}`.
- `mcp.NewStreamableHTTPHandler(func(r) *mcp.Server { … full or readOnly by scope … },
  &mcp.StreamableHTTPOptions{Stateless: true, MaxRequestBodyBytes: 1 << 20})`.
- `http.Server{ReadHeaderTimeout: 10s, IdleTimeout: 60s}`; no CORS headers (no browser clients).

### PHP (OMV side, already OO: `\OMV\Rpc\ServiceAbstract`)
`class Mcp extends \OMV\Rpc\ServiceAbstract`, all methods admin-only:
| Method | Purpose |
|--------|---------|
| `get` / `set` | `enable` only |
| `getTokenList` | `{uuid, name, readonly, created}` – **never the hash** |
| `generateToken` | form `get`: fresh `omvmcp_` + 32 random bytes base64url (`random_bytes`) |
| `setToken` | `{name, readonly, token}` → store SHA-256 hash; token format enforced by RPC schema pattern `^omvmcp_[A-Za-z0-9_-]{43}$` |
| `deleteToken` | revoke |
| `verifyToken` | `{token}` → `{name, readonly}`; compare with `hash_equals` |
| `getDataModel` | `{id}` → `{properties schema, defaults}` via `new \OMV\Config\ConfigObject($id)` |
| `getPendingChanges` | `Module\Manager::getInstance()->getDirtyModules()` |

`generateToken`/`setToken` mirrors the existing 2fa-totp pattern (`preEnableByContext` generates
the secret, the form posts it back).

## 5. OMV internals reference (verified in /home/vot/git/openmediavault, OMV 8.8.1, Debian trixie)

### engined socket
- Path `/var/lib/openmediavault/engined.sock`, mode 0770, group `openmediavault-engined`
  (`usr/sbin/omv-engined` ~L454–480).
- **engined trusts the `context` sent by the peer** (`omv-engined` ~L592–605). Socket access ⇒ root-equivalent.
- Protocol (`usr/share/php/openmediavault/rpc/rpc.inc` L204–268): write
  `json({"service","method","params","context"}) + "\0"`, read until trailing `"\0"`.
  Response: `{"response": …, "error": null | {"message","code","trace","http_status_code"}}`.
- Context: `{"username": "admin", "role": 1}`; `OMV_ROLE_ADMINISTRATOR=0x1`, `OMV_ROLE_USER=0x2`.
- PHP defaults: send timeout 10 s, receive timeout 180 s; our client: 30 s default, 15 min for applyChanges.

### Config objects & defaults
- New object marker: `OMV_CONFIGOBJECT_NEW_UUID = fa4b1c66-ef79-11e5-87a0-0002b3a176b4`.
- Datamodels: `/usr/share/openmediavault/datamodels/conf.*.json` (storage schema + `default`s),
  `rpc.*.json` (RPC param schemas). Plugins ship theirs in the same dir.
- `new \OMV\Config\ConfigObject($id)` fills every property with its default
  (`config/datamodel.inc::getPropertyDefault`: explicit `default`, else type default).
- Service `set` RPCs use the conf datamodel field names (e.g. `rpc.smb.setshare` ↔ `conf.service.smb.share`).
- Never use generic `Config.set` for writes – it bypasses service logic. Use the service RPC.

### Pending changes
- Writes mark modules dirty (`/var/lib/openmediavault/dirtymodules.json`); applied by
  `Config.applyChanges {modules: [], force: false}`; discarded by `Config.revertChanges`.
- `omv-salt deploy run` deploys all modules in one `state.orchestrate`; `failhard` aborts all and
  dirty flags stay set (`usr/sbin/omv-salt` ~L170–190).

### Background jobs (not used, see D18)
`Exec.getOutput {filename, pos}` reads `\OMV\Rpc\BgStatusFile($filename)` – arbitrary path, admin-only.

### nginx
- `deb/openmediavault/srv/salt/omv/deploy/nginx/files/site-webgui.j2`: one `server` block for
  HTTP and HTTPS, ends with `include /etc/nginx/openmediavault-webgui.d/*.conf;`.
  "Force SSL only" redirect applies to `/mcp` automatically.
- Our include:
  ```nginx
  location = /mcp {
      proxy_pass http://127.0.0.1:8511;
      proxy_http_version 1.1;
      proxy_buffering off;
      proxy_read_timeout 1h;
      client_max_body_size 1m;
  }
  ```
  `location =` (exact) so `/mcpX` is not proxied. Do **not** set `proxy_set_header Host $host`
  (go-sdk DNS-rebinding protection rejects non-localhost Host on 127.0.0.1).
  nginx does not log the Authorization header by default.

### Workbench
- Warning hint: `- type: hint` / `hintType: warning` / `text: _("…")` (2fa-totp uses `info`).
- Secret display: `passwordInput` with `disabled: true`, `hasCopyToClipboardButton: true`
  (2fa-totp `omv-account-tfatotp-enable-form-page.yaml`).
- Plugin pattern to copy: `deb/openmediavault-filebrowser`.

### Secret-bearing datamodel fields (grep of all conf.*.json incl. plugins)
`password` (16×: rsync jobs, rsyncd, proxy, email, …), `privatekey` (ssh/ssl certs),
`secret` (2fa-totp), `wpapsk` (wifi). Booleans like `passwordauthentication` are not secrets.

### RPC services in core
Apt, CertificateMgmt, Config, Cron, DiskMgmt, EnvVars, Exec, FileSystemMgmt, FolderBrowser, FsTab,
Iptables, LogFile, Network, NFS, Notification, PerfStats, Plugin, PowerMgmt, Quota, Rrd, Rsyncd,
Rsync, Services, ShareMgmt, Smart, SMB, SSH, Syslog, System, UserMgmt, WebGui.
Regenerate: `for f in deb/openmediavault/usr/share/openmediavault/engined/rpc/*.inc; do grep -o 'registerMethod("[A-Za-z]*"' $f; done`
`LogFile.getList` params: `{id, start, limit, sortfield?, sortdir?}`.

## 8. Plugin OMV side
- Datamodels: `conf.service.mcp` `{enable, tokens.item[]}`; `conf.service.mcp.token` (iterable, xpath `.//services/mcp/tokens/item`, idproperty uuid)
  `{uuid, name, hash, readonly, created}`.
- confdb `create.d/conf.service.mcp.sh`.
- RPC `Mcp` see §4. RPC schemas in `datamodels/rpc.mcp.json`.
- Module `engined/module/mcp.inc`: dirty on `org.openmediavault.conf.service.mcp` only;
  `getStatus()` → `SystemCtl("openmediavault-mcpd")`.
- Workbench: navigation entry under Services; settings form page (enable + static HTTPS warning hint);
  token datatable (name, read-only, created; add, delete); add-token form page
  (`get: generateToken`, `post: setToken`; token field `passwordInput` disabled + copy button,
  field hint "Make sure to copy the token now. ...").
- Salt `omv.deploy.mcp` only starts/stops `openmediavault-mcpd` (enable/disable). The module
  declares `deployAfter() = ["nginx"]`, so nginx is up before the daemon starts.
- nginx only reads its include directory on (re)start and does not watch it. Therefore the endpoint
  file is managed by `srv/salt/omv/deploy/nginx/20mcp.sls`, which the core nginx state picks up
  automatically (it includes every `*.sls` in its directory) and which triggers
  `restart_nginx_service` through `watch_in`. The module marks `nginx` dirty when
  `conf.service.mcp` changes, so enabling/disabling deploys the nginx state as well.
  Same plugin-contributes-a-state pattern as `deploy/avahi/services/filebrowser.sls`.
  No `failhard`.
- systemd unit shipped static (`dh_installsystemd -r --no-start --no-enable`, like the core package
  plus `--no-enable` because Salt enables it), hardening see §6. An upgrade does not stop or restart
  the daemon. Salt restarts it on every deploy (`service.enabled` + `module.run: service.restart`,
  like core `rsyslog`).
- **Every release that changes the daemon** must mark the module dirty in `postinst`, so the new
  binary is started when the admin applies the changes (same as all plugins):
  `if dpkg --compare-versions "$2" lt-nl "<version>"; then omv_module_set_dirty mcp; fi`
- postinst: confdb create/migrate, workbench trigger. postrm purge: delete config. prerm remove: stop service.

## 9. Build & test
- Go tests: engined client vs fake socket (success, OMV error → message without trace);
  schema validation; create merge order + forced NEW_UUID; redaction; read-only tools only call
  `get*`/`enumerate*`/`is*` RPCs (each read tool runs against a recording fake);
  HTTP: missing/invalid token → 401, read-only token cannot call write tool.
- `debian/rules` → `mcpd/Makefile`, see "Build" in section 3.
- Build: `dpkg-buildpackage -us -uc -b` and `dpkg-buildpackage -us -uc -b -a arm64 -d`.
- `debian/control`: `Architecture: any`, `Build-Depends: debhelper (>= 12), gettext, golang-go (>= 2:1.25~)`,
  `Depends: openmediavault (>= 8.8.1), ${misc:Depends}`, `XB-Plugin-Architecture: amd64, arm64, armhf`.
- Release check: `govulncheck ./...`.
- Acceptance on an OMV 8 VM: MCP Inspector + Claude Code with full and read-only token; revoke token ⇒ 401;
  disable plugin ⇒ `/mcp` 404; secrets redacted (e.g. rsync job with password).

## 10. Implementation order
1. Docs: `AGENTS.md` (short, points to docs), `docs/design.md` (§2–§5, §8), `docs/tools.md`
   (§7 + "how to add a tool"), `docs/security.md` (§6).
2. Remove prototype files; `go mod init`; engined client + tests.
3. tools package: Read/Write/Destructive, Registry, redaction + tests; read tools.
4. server package: auth, two servers, HTTP handler + tests; `mcpd/cmd/omv-mcpd`.
5. Write tools (`RPC.Stage`, `RPC.Create`), apply/revert.
6. OMV side: datamodels, RPC, module, workbench, salt, confdb.
7. `debian/` packaging; build amd64 + arm64.
8. Acceptance test on VM; README rewrite.

## 11. To verify on a real OMV system
- Workbench add-token form page with `get`/`post` (pattern from 2fa-totp) and `hintType: warning` rendering.
- `ShareMgmt.getCandidates` output fields; `ShareMgmt.set` required fields (`reldirpath`, `mntentref`, `mode`).
- `UserMgmt.setGroup` for create with NEW_UUID vs. name-keyed groups (groups have no uuid? check `conf.system.usermngmnt.group`).
- That `Config.applyChanges` completes when the socket client disconnects (client timeout case).
- `verifyToken` latency per request (engined forks); add a short cache only if measured slow.
- `jsonschema-go` tag syntax for descriptions; `mcp.ToolAnnotations` field types (pointer bools?).

## 12. Side finding: other Podman-based plugins (filebrowser, wetty, photoprism, owntone)
Not part of this plugin, recorded for later:
- `failhard: True` on `podman pull` aborts the whole `omv-salt deploy run` (all modules); dirty flags stay set.
- Pod unit `Requires=`+`Before=` containers ⇒ pod stays active when the app container fails;
  OMV status (`SystemCtl("pod-…")->isActive()`) lies.
- Units use the deprecated `podman generate systemd` style (`Type=forking`, pid files).
- Fix: Quadlet (`/etc/containers/systemd/*.pod|*.container`, trixie podman 5.4.2 ships it),
  `Pull=missing` in the unit, no `failhard`, no `systemctl enable` for generated units
  (use `[Install]` + daemon-reload), status from the app container unit.
- Optional core change: `omv-salt` deploys modules one by one and resets dirty flags per successful module.

## 13. Bugs in the removed Python prototype (do not reintroduce)
- `obfuscate(None)` crashed every RPC without params (getInformation, reboot, shutdown, standby, logout).
- `rpc.url` had no env var and defaulted to `None`; compose env names mismatched; shallow config merge; port as string.
- Single login session, no re-login after OMV web session timeout; failed with 2FA.
- `raise_for_status()` dropped OMV's error message; `verify=False`; plaintext admin password.
- No endpoint auth + `CORS *` with credentials.
- Wrong annotations (`openWorldHint: true`, missing `readOnlyHint`, reboot/shutdown not destructive).
