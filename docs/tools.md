# Tools


### Conventions
- Names `snake_case`, verb first (`list_`, `get_`, `create_`, `update_`, `delete_`, `apply_`).
- Annotations: `readOnlyHint` for reads; `destructiveHint` for deletes, power, apply/revert;
  `openWorldHint: false` everywhere; `idempotentHint` where true.
- Inputs use **names**, not UUIDs; resolvers map names → UUIDs and on failure return valid candidates.
- Lists: `{start: 0, limit: -1}`; logs: default limit 100, max 1000.
- Write results include `pending_changes` and a hint to call `apply_pending_changes`.

### "Defaults + overrides" for complex objects (long-term: shares, services)
1. Curated params – only what a human decides (shared folder: `name`, `filesystem`, optional `comment`, `mode`).
2. Optional `options` map for any other datamodel field; OMV validates.
3. Create = defaults (`Mcp.getDataModel`) ← curated ← options ← `uuid = NEW_UUID` → service `set`.
4. Update = service `get` ← provided fields ← options (uuid kept) → service `set`.
5. Discovery: read-only `get_config_schema {id}` returns schema + defaults (incl. plugin datamodels).
6. Never applied implicitly (see pending changes).
7. Only core RPCs are used. Tools for the RPCs of other plugins are out of scope (D19).

### Asking the user (elicitation)
If an argument is missing and the user has to choose, the handler returns `Choose(argument, question, options)`
instead of guessing (example: `get_log` without `id`). The Registry turns it into:
- **Clients with elicitation (MCP 2026-07-28):** a multi round-trip result with an `elicitation/create`
  form (single select, `oneOf` with `const`/`title`). The client shows it, then repeats the call with the
  answer in `inputResponses`; the Registry merges the chosen value into the arguments and runs the handler
  again. No state is kept on the server, so restarts and several instances are no problem (D20).
- **All other clients:** an error `missing argument "id" ... Valid values: ...`, so the LLM asks in the chat.

How the server knows: `req.ClientCapabilities().Elicitation` (per request `_meta` in 2026-07-28). Clients
on older revisions send their capabilities in `initialize`, which a stateless server does not keep, so they
always get the error. The user declining the question ends the call with an error. Use the same mechanism
for confirmations and choices in future tools; never ask for secrets (D16).

### v1 catalogue
The descriptions in the code are the documentation for the LLM: they say what a tool returns, the
important fields and units, and which other tool provides the input values. Keep them precise when
the backend changes. All RPC parameters were verified against the datamodels in
`openmediavault/usr/share/openmediavault/datamodels/rpc.*.json` and on a test system.

Read-only:
| Tool | RPC | Notes |
|------|-----|-------|
| get_system_information | System.getInformation | |
| get_top_processes | System.getTopInfo | first 40 lines of `top` |
| list_services | Services.getStatus | |
| get_pending_changes | Mcp.getPendingChanges | |
| get_config_schema | Mcp.getDataModel | only `conf.*` ids |
| get_log | LogFile.getList | newest first, 1–1000 entries; without `id` the user is asked which log (core logs listed in `system.go`, from `engined/inc/90logfilespec.inc`, there is no RPC to enumerate them) |
| list_available_updates | Apt.getUpgradedList | |
| list_plugins | Plugin.getList | all plugins; the LLM filters on `installed` |
| list_background_jobs / get_job_output | Exec.enumerate / Exec.getOutput | the job name is the status file returned by tools that start a job; `get_job_output` only accepts `/tmp/bgstatus…` names and reads 16 KiB per call (`pos`) |
| list_scheduled_tasks | Cron.getList | `type` is required: all four types are requested |
| list_rsync_jobs | Rsync.getList | |
| list_disks | DiskMgmt.getList | |
| list_filesystems | FileSystemMgmt.getList | |
| get_filesystem_details | FileSystemMgmt.getDetails | param `devicefile`; first 200 lines (dumpe2fs can be >400 KB) |
| list_smart_status | Smart.getList | |
| get_smart_identity / get_smart_attributes / get_smart_selftest_logs | Smart.getInformation / getAttributes / getSelfTestLogs | param `devicefile` |
| list_shared_folders | ShareMgmt.getList | |
| list_shared_folder_filesystems | ShareMgmt.getCandidates | |
| get_shared_folder_privileges | ShareMgmt.getList (name → uuid) → getPrivileges | |
| list_snapshots | ShareMgmt.enumerateAllSnapshots | |
| list_smb_shares / get_smb_status | SMB.getShareList / getStats | getStats = `smbstatus` |
| list_nfs_shares / get_nfs_status | NFS.getShareList / getStats | getStats = `exportfs -v` |
| list_users / get_user / list_groups / get_group | UserMgmt.* | |
| list_network_interfaces | Network.enumerateDevicesList | live state + configuration |
| get_ssh_status | SSH.getStats | `who -u` + established connections |

Write:
| Tool | Declared as | RPC | Notes |
|------|-------------|-----|-------|
| reboot / shutdown / standby | Destructive | System.* | `delay: 0` |
| create_group | Write | UserMgmt.setGroup | immediate; replaces comment and members of an existing group |
| delete_group | Destructive | UserMgmt.deleteGroup | immediate; only empty groups (`delgroup --only-if-empty`) |
| delete_user | Destructive | UserMgmt.deleteUser | immediate; `userdel --force`, home directory kept |
| create_shared_folder | Write | ShareMgmt.getCandidates (resolve) → ShareMgmt.set via `RPC.Create` | |
| set_shared_folder_privilege | Write | ShareMgmt.getPrivileges → setPrivileges | `setPrivileges` replaces all entries, so the tool merges one entry into the current list (entries with `perms` null are dropped) |
| create_smb_share / create_nfs_share | Write | SMB.setShare / NFS.setShare via `RPC.Create` | SMB starts from the data model defaults (`RPC.Defaults`); NFS sends `mntentref` = new uuid, openmediavault replaces it |
| update_smb_share / update_nfs_share | Write | getShare → setShare via `RPC.Update` | the set RPCs need every field, so `RPC.Update` reads the object, applies `options` and stores it |
| delete_smb_share / delete_nfs_share | Destructive | SMB.deleteShare / NFS.deleteShare | configuration only, the shared folder is kept |
| set_service_enabled | Write | SMB / NFS / SSH / Rsyncd getSettings → setSettings via `RPC.Update` | only these core services (`services` in `system.go`) |
| add_user_to_group / remove_user_from_group | Write | UserMgmt.getGroup → setGroup | immediate |
| create_scheduled_task / update_scheduled_task | Write | Cron.set via `RPC.Create` / Cron.get → set | `Cron.set` wants the schedule fields as lists but `getList`/`get` return comma separated strings; `cronLists` converts. `create_scheduled_task` runs arbitrary commands as any user |
| delete_scheduled_task | Destructive | Cron.delete | |
| run_scheduled_task | Destructive | Cron.execute via `RPC.Job` | background job; OMV refuses it while the `cron` module is dirty |
| update_package_index / upgrade_packages | Write / Destructive | Apt.update / Apt.upgrade via `RPC.Job` | background jobs; result is `job`, read it with `get_job_output` |
| apply_pending_changes | Destructive | Config.applyChanges | 15 min timeout |
| revert_pending_changes | Destructive | Config.revertChanges | |

Note: user and group changes take effect immediately (useradd/groupadd/delgroup); only dependent
services (e.g. samba) are marked dirty. `RPC.Stage` therefore reports `pending_changes` instead of
claiming that everything is staged.

### Ideas for further tools (from the RPC analysis)
- Read-only: quota (`Quota.get`), certificates (`CertificateMgmt.getList`), notification settings.
- Jobs: run rsync job / scheduled task / SMART self-test, apt update/upgrade. These RPCs run in the
  background and return a status file name; `omv-mcpd` must keep that name internally and hand out an
  opaque job id (D18), plus a `get_job_output(job_id)` tool.
- Configuration: SMB/NFS shares (create/update/delete), shared folder privileges, enable/disable
  services, add/remove group members, scheduled tasks. Needs `RPC.Update`.
- Not planned: `System.getDiagnosticReport` (very large, contains configuration details the key-based
  redaction does not catch), `create_user` (D16).

### How to add a tool
1. Pick the catalogue file of the area (`mcpd/internal/tools/*.go`).
2. Add `Read(...)`, `Write(...)` or `Destructive(...)` with name, description and handler.
3. Arguments: an inline struct (or a shared one like `byName`, `byDevice`) with `json` and
   `jsonschema` tags; `omitempty` makes a field optional. Never take secrets as arguments.
4. Writes use `rpc.Stage` (or `rpc.Create` for new objects) so the result lists pending changes.
5. `make -C mcpd fix test` – the tests check that read-only tools only call read RPCs.

### Roadmap
SMB/NFS shares (create/update/delete) · enable/configure services (SMB, NFS, SSH, rsyncd) ·
shared folder privileges · rsync jobs · scheduled tasks · start SMART tests ·
updates/plugins install (needs a safe background-job design first, see D18).

