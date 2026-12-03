# Security


Threat model: the MCP server runs with effectively root privileges (engined trusts the context).
Attackers: anyone on the network, other local processes/users, a leaked token, and
**prompt injection** via NAS data (file/share names, comments, log lines) steering the LLM.

| Risk | Mitigation |
|------|-----------|
| Unauthenticated access | Bearer token required on every request; Go listens on 127.0.0.1 only. |
| Token theft from storage | Only SHA-256 hashes stored (separate datamodel), list RPC never returns hashes, plain token shown once. |
| Weak tokens | Server-generated 256-bit tokens; RPC schema enforces format. |
| Token over plain HTTP | Static warning hint (D8); "force SSL only" in OMV covers `/mcp`. |
| Token in logs | Go never logs tokens or tool arguments; audit log = token name + tool + ok/error. |
| Brute force | 256-bit entropy ⇒ no rate limit needed; 401s are in nginx access log (fail2ban possible). |
| Leaked token | Revocation is immediate (verified live per request); read-only tokens limit impact. |
| Read-only bypass | Read-only server never contains write tools (D12); unit tests check that a read-only token only lists read-only tools and that every read-only tool only calls RPC methods matching `^(get|enumerate|is)`; no generic RPC tool (D15). |
| Secrets sent to LLM provider | Central redaction of string values whose key contains `password`, `passphrase`, `secret`, `privatekey` or `psk` in all results (D14); no secrets as inputs (D16). |
| Prompt injection → destructive actions | `destructiveHint` on deletes/power/apply/revert so clients ask for confirmation; writes only stage changes, `apply_pending_changes` is a separate confirmable step. Confirmation is the client's job (human in the loop, MCP standard); the server does not ask itself. Unattended agents are allowed by the operator in the client's permission settings, or limited with a read-only token. Documented for users. |
| Arbitrary command execution | `create_scheduled_task` and `update_scheduled_task` store a shell command that runs as any user (also root) once `apply_pending_changes` is called. Only available with a read-write token; like every write it stays staged until applied, so apply is the point of review. |
| Create or update overwriting other objects | `RPC.Create` forces `uuid = NEW_UUID` after merging `options`; `RPC.Update` and `update_scheduled_task` restore the uuid of the object being updated. |
| Info leak via errors | Only OMV `message` passed to the LLM, stack `trace` dropped. |
| DNS rebinding / browser attacks | go-sdk localhost protection on; no CORS; exact nginx location. |
| Large/slow requests | `http.MaxBytesHandler` 1 MiB, nginx `client_max_body_size 1m`, `ReadHeaderTimeout`. |
| Process compromise | Minimal code, no shell exec; systemd: `DynamicUser=yes`, `SupplementaryGroups=openmediavault-engined`, `ProtectSystem=strict`, `ProtectHome=yes`, `PrivateTmp=yes`, `PrivateDevices=yes`, `NoNewPrivileges=yes`, `RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6`, `CapabilityBoundingSet=`, `SystemCallFilter=@system-service`, `MemoryDenyWriteExecute=yes`. (Limits the process, not what engined does on its behalf.) |
| Supply chain | Official SDK only; `go.sum`; `govulncheck ./...` before each release. |

