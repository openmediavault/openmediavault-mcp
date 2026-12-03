package tools

import (
	"cmp"
	"fmt"
	"strings"
)

var sharesTools = []Tool{
	Read("list_shared_folders",
		"List the shared folders. A shared folder is a directory on a filesystem that is used by SMB, NFS, "+
			"rsync and other services. Returns name, absolute path, device, comment, whether it is in use "+
			"and its status.",
		list("ShareMgmt", "getList")),

	Read("list_shared_folder_filesystems",
		"List the mounted filesystems on which a shared folder can be created, with uuid and description "+
			"(device, type, used and available space).",
		call("ShareMgmt", "getCandidates")),

	Read("get_shared_folder_privileges",
		"Get the access privileges of the users and groups for a shared folder. perms is 7 for read/write, "+
			"5 for read-only, 0 for no access and null if not set.",
		func(rpc RPC, in struct {
			Name string `json:"name" jsonschema:"The name of the shared folder, see list_shared_folders."`
		}) (any, error) {
			uuid, err := findSharedFolder(rpc, in.Name)
			if err != nil {
				return nil, err
			}
			return rpc.Call("ShareMgmt", "getPrivileges", map[string]any{"uuid": uuid})
		}),

	Read("list_snapshots",
		"List the snapshots of all shared folders on btrfs filesystems.",
		call("ShareMgmt", "enumerateAllSnapshots")),

	Read("list_smb_shares",
		"List the SMB/CIFS (Windows file sharing) shares with the shared folder name and their settings, "+
			"e.g. enabled, guest access, read-only, browseable, recycle bin and Time Machine support.",
		list("SMB", "getShareList")),

	Read("get_smb_status",
		"Get the output of 'smbstatus': connected SMB/CIFS clients, the shares they use and their locked "+
			"files. Returns 'Service disabled' if SMB/CIFS is not enabled.",
		call("SMB", "getStats")),

	Read("list_nfs_shares",
		"List the NFS shares with the shared folder name, the allowed clients and the NFS options.",
		list("NFS", "getShareList")),

	Read("get_nfs_status",
		"Get the output of 'exportfs -v': the directories currently exported via NFS with clients and "+
			"options. Returns 'Service disabled' if NFS is not enabled.",
		call("NFS", "getStats")),

	Write("create_shared_folder",
		"Create a shared folder, i.e. a directory on a filesystem that can then be shared via SMB, NFS or "+
			"rsync. Services that use it are updated when apply_pending_changes is called.",
		func(rpc RPC, in struct {
			Name       string         `json:"name" jsonschema:"The name of the shared folder. It is also used as the directory name."`
			Filesystem string         `json:"filesystem" jsonschema:"The uuid or description of a filesystem returned by list_shared_folder_filesystems."`
			Comment    string         `json:"comment,omitempty" jsonschema:"A comment."`
			Mode       string         `json:"mode,omitempty" jsonschema:"Permissions of the directory: 700, 750, 755, 770, 775 or 777. Defaults to 775."`
			Options    map[string]any `json:"options,omitempty" jsonschema:"Additional fields of the configuration object, see get_config_schema for conf.system.sharedfolder."`
		}) (any, error) {
			mntentref, err := findFilesystem(rpc, in.Filesystem)
			if err != nil {
				return nil, err
			}
			return rpc.Create("ShareMgmt", "set", map[string]any{
				"name":       in.Name,
				"reldirpath": in.Name + "/",
				"mntentref":  mntentref,
				"comment":    in.Comment,
				"mode":       cmp.Or(in.Mode, "775"),
			}, in.Options)
		}),

	Write("create_smb_share",
		"Share a shared folder via SMB/CIFS (Windows file sharing). The share is enabled. It becomes active "+
			"when apply_pending_changes is called and requires the SMB/CIFS service to be enabled, see "+
			"set_service_enabled.",
		func(rpc RPC, in struct {
			Folder  string         `json:"folder" jsonschema:"The name of the shared folder to share, see list_shared_folders."`
			Comment string         `json:"comment,omitempty" jsonschema:"A comment."`
			Options map[string]any `json:"options,omitempty" jsonschema:"Additional fields of the share, e.g. guest, readonly, browseable, recyclebin, timemachine. See get_config_schema for conf.service.smb.share."`
		}) (any, error) {
			uuid, err := findSharedFolder(rpc, in.Folder)
			if err != nil {
				return nil, err
			}
			share, err := rpc.Defaults("conf.service.smb.share")
			if err != nil {
				return nil, err
			}
			share["enable"], share["sharedfolderref"], share["comment"] = true, uuid, in.Comment
			return rpc.Create("SMB", "setShare", share, in.Options)
		}),

	Write("update_smb_share",
		"Change fields of an SMB/CIFS share. Fields that are not named stay unchanged. The change becomes "+
			"active when apply_pending_changes is called.",
		func(rpc RPC, in shareUpdate) (any, error) {
			return rpc.Update("SMB", "getShare", "setShare", map[string]any{"uuid": in.UUID}, in.Options)
		}),

	Destructive("delete_smb_share",
		"Stop sharing a shared folder via SMB/CIFS. The shared folder and its files are kept. The change "+
			"becomes active when apply_pending_changes is called.",
		func(rpc RPC, in shareKey) (any, error) {
			return rpc.Stage("SMB", "deleteShare", in)
		}),

	Write("create_nfs_share",
		"Share a shared folder via NFS. It becomes active when apply_pending_changes is called and requires "+
			"the NFS service to be enabled, see set_service_enabled. One share has exactly one client, so "+
			"create one share per client.",
		func(rpc RPC, in struct {
			Folder  string         `json:"folder" jsonschema:"The name of the shared folder to share, see list_shared_folders."`
			Client  string         `json:"client" jsonschema:"The hosts that may mount the share, e.g. 192.168.1.0/24, a host name or *."`
			Write   bool           `json:"write,omitempty" jsonschema:"True to allow writing. Read-only if omitted."`
			Comment string         `json:"comment,omitempty" jsonschema:"A comment."`
			Options map[string]any `json:"options,omitempty" jsonschema:"Additional fields of the share, e.g. extraoptions. See get_config_schema for conf.service.nfs.share."`
		}) (any, error) {
			uuid, err := findSharedFolder(rpc, in.Folder)
			if err != nil {
				return nil, err
			}
			return rpc.Create("NFS", "setShare", map[string]any{
				"sharedfolderref": uuid,
				"mntentref":       newUUID, // replaced by openmediavault with the export mount point
				"client":          in.Client,
				"options":         map[bool]string{false: "ro", true: "rw"}[in.Write],
				"extraoptions":    "subtree_check,insecure",
				"comment":         in.Comment,
			}, in.Options)
		}),

	Write("update_nfs_share",
		"Change fields of an NFS share, e.g. client, options (ro or rw) or extraoptions. Fields that are not "+
			"named stay unchanged. The change becomes active when apply_pending_changes is called.",
		func(rpc RPC, in shareUpdate) (any, error) {
			return rpc.Update("NFS", "getShare", "setShare", map[string]any{"uuid": in.UUID}, in.Options)
		}),

	Destructive("delete_nfs_share",
		"Stop sharing a shared folder via NFS. The shared folder and its files are kept. The change becomes "+
			"active when apply_pending_changes is called.",
		func(rpc RPC, in shareKey) (any, error) {
			return rpc.Stage("NFS", "deleteShare", in)
		}),

	Write("set_shared_folder_privilege",
		"Set the access of one user or group to a shared folder. The privileges of all others are kept. The "+
			"change becomes active when apply_pending_changes is called.",
		func(rpc RPC, in struct {
			Folder string `json:"folder" jsonschema:"The name of the shared folder."`
			Type   string `json:"type" jsonschema:"user or group."`
			Name   string `json:"name" jsonschema:"The name of the user or group."`
			Perms  int    `json:"perms" jsonschema:"7 for read/write, 5 for read-only, 0 for no access."`
		}) (any, error) {
			uuid, err := findSharedFolder(rpc, in.Folder)
			if err != nil {
				return nil, err
			}
			var current []struct {
				Type, Name string
				Perms      *int
			}
			if err := rpc.CallInto("ShareMgmt", "getPrivileges", map[string]any{"uuid": uuid}, &current); err != nil {
				return nil, err
			}
			privileges := []map[string]any{{"type": in.Type, "name": in.Name, "perms": in.Perms}}
			for _, c := range current {
				if c.Perms != nil && (c.Type != in.Type || c.Name != in.Name) { // null: no privilege set
					privileges = append(privileges, map[string]any{"type": c.Type, "name": c.Name, "perms": *c.Perms})
				}
			}
			return rpc.Stage("ShareMgmt", "setPrivileges", map[string]any{"uuid": uuid, "privileges": privileges})
		}),
}

type shareKey struct {
	UUID string `json:"uuid" jsonschema:"The uuid of the share, see list_smb_shares or list_nfs_shares."`
}

type shareUpdate struct {
	shareKey
	Options map[string]any `json:"options" jsonschema:"The fields to change with their new values. The field names are those returned by the list tool."`
}

// findFilesystem returns the UUID of the shared folder candidate with the
// given UUID or description.
func findFilesystem(rpc RPC, filesystem string) (string, error) {
	var candidates []struct{ UUID, Description string }
	if err := rpc.CallInto("ShareMgmt", "getCandidates", nil, &candidates); err != nil {
		return "", err
	}
	var descriptions []string
	for _, c := range candidates {
		if filesystem == c.UUID || filesystem == c.Description {
			return c.UUID, nil
		}
		descriptions = append(descriptions, c.Description)
	}
	return "", fmt.Errorf("unknown filesystem %q, candidates: %s", filesystem, strings.Join(descriptions, ", "))
}

// findSharedFolder returns the UUID of the shared folder with the given name.
func findSharedFolder(rpc RPC, name string) (string, error) {
	var folders struct {
		Data []struct{ UUID, Name string }
	}
	if err := rpc.CallInto("ShareMgmt", "getList", everything, &folders); err != nil {
		return "", err
	}
	var names []string
	for _, f := range folders.Data {
		if f.Name == name {
			return f.UUID, nil
		}
		names = append(names, f.Name)
	}
	return "", fmt.Errorf("unknown shared folder %q, shared folders: %s", name, strings.Join(names, ", "))
}
