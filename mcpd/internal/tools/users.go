package tools

import "slices"

type membership struct {
	Group string `json:"group" jsonschema:"The name of the group."`
	User  string `json:"user" jsonschema:"The name of the user."`
}

// changeMembers changes the members of a group with change.
func changeMembers(rpc RPC, in membership, change func([]string) []string) (any, error) {
	var group struct {
		Name, Comment string
		GID           int
		Members       []string
	}
	if err := rpc.CallInto("UserMgmt", "getGroup", map[string]any{"name": in.Group}, &group); err != nil {
		return nil, err
	}
	return rpc.Stage("UserMgmt", "setGroup", map[string]any{
		"name": group.Name, "gid": group.GID, "comment": group.Comment,
		"members": append([]string{}, change(group.Members)...), // never null
	})
}

var usersTools = []Tool{
	Read("list_users",
		"List the user accounts managed by openmediavault (no system accounts) with name, UID, GID, groups, "+
			"comment, email, home directory, shell and SSH public keys.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("UserMgmt", "getUserList", map[string]any{"start": 0, "limit": -1, "detail": "full"})
		}),

	Read("get_user",
		"Get a user account by name with UID, GID, groups, comment, email, home directory, shell and SSH "+
			"public keys.",
		func(rpc RPC, in byUser) (any, error) {
			return rpc.Call("UserMgmt", "getUser", in)
		}),

	Read("list_groups",
		"List the groups managed by openmediavault (no system groups) with name, GID and members.",
		list("UserMgmt", "getGroupList")),

	Read("get_group",
		"Get a group by name with GID, comment and members.",
		func(rpc RPC, in byGroup) (any, error) {
			return rpc.Call("UserMgmt", "getGroup", in)
		}),

	Write("create_group",
		"Create a group. If a group with this name exists, its comment and members are replaced. The group "+
			"exists immediately; services like SMB/CIFS are updated by apply_pending_changes.",
		func(rpc RPC, in struct {
			Name    string   `json:"name" jsonschema:"The name of the group."`
			GID     int      `json:"gid,omitempty" jsonschema:"The group ID. Assigned automatically if omitted."`
			Members []string `json:"members,omitempty" jsonschema:"The names of the users that are members of the group."`
			Comment string   `json:"comment,omitempty" jsonschema:"A comment."`
		}) (any, error) {
			group := map[string]any{
				"name":    in.Name,
				"comment": in.Comment,
				"members": append([]string{}, in.Members...), // never null
			}
			if in.GID > 0 {
				group["gid"] = in.GID
			}
			return rpc.Stage("UserMgmt", "setGroup", group)
		}),

	Write("add_user_to_group",
		"Add a user to a group. The change is made immediately; services like SMB/CIFS are updated by "+
			"apply_pending_changes.",
		func(rpc RPC, in membership) (any, error) {
			return changeMembers(rpc, in, func(members []string) []string {
				if slices.Contains(members, in.User) {
					return members
				}
				return append(members, in.User)
			})
		}),

	Write("remove_user_from_group",
		"Remove a user from a group. The user account is not deleted. The change is made immediately; "+
			"services like SMB/CIFS are updated by apply_pending_changes.",
		func(rpc RPC, in membership) (any, error) {
			return changeMembers(rpc, in, func(members []string) []string {
				return slices.DeleteFunc(members, func(m string) bool { return m == in.User })
			})
		}),

	Destructive("delete_group",
		"Delete a group immediately. Only groups without members can be deleted, so remove the members "+
			"first with create_group and an empty member list. The user accounts are not deleted.",
		func(rpc RPC, in byGroup) (any, error) {
			return rpc.Stage("UserMgmt", "deleteGroup", in)
		}),

	Destructive("delete_user",
		"Delete a user account immediately. The home directory and the files of the user are kept.",
		func(rpc RPC, in byUser) (any, error) {
			return rpc.Stage("UserMgmt", "deleteUser", in)
		}),
}
