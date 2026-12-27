# AGENTS.md

openmediavault plugin that exposes an MCP server for administrators.
Go daemon `omv-mcpd` (`mcpd/`) talks to OMV through the engined Unix socket;
nginx (OMV web UI) proxies `/mcp` to it. Tokens are managed in the OMV web UI.

Read first: `docs/design.md` (decisions D1–D20, OMV internals), `docs/tools.md`
(tool conventions, how to add a tool), `docs/security.md` (threat model).

## Layout
Repo root mirrors the target filesystem like every OMV plugin (`usr/`, `srv/`, `debian/`).
Go code lives in `mcpd/` (own module, built by `debian/rules`, not shipped as source).

## Rules
- Keep it simple, extend by adding a value to a catalogue file in `mcpd/internal/tools/`.
- Secrets are never tool inputs; results are redacted centrally.
- Read-only server must not contain write tools; no generic "call any RPC" tool.
- Docs and code comments in English.
- A release that changes the daemon marks the module dirty in `debian/*.postinst`
  (`if dpkg --compare-versions "$2" lt-nl "<version>"; then omv_module_set_dirty mcp; fi`).

## Commands
- Test: `make -C mcpd test` · format: `make -C mcpd fix` · build: `make -C mcpd build`
- Build package: `dpkg-buildpackage -us -uc -b` (arm64: `-a arm64 -d`)
- Lint: `fakeroot debian/rules omv_lint_go` (also `omv_lint_php`, `omv_lint_i18n`, `omv_lint_salt`), needs openmediavault-build-tools
- OMV core sources for reference: https://github.com/openmediavault/openmediavault
- Contribution rules and coding guidelines: https://github.com/openmediavault/openmediavault/blob/master/CONTRIBUTING.md
