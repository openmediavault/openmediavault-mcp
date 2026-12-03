package tools

import (
	"fmt"
	"strings"
)

// Catalogue returns all tools. Add new tools to the file of their area.
func Catalogue() []Tool {
	var all []Tool
	for _, area := range [][]Tool{systemTools, storageTools, sharesTools, usersTools, networkTools} {
		all = append(all, area...)
	}
	return all
}

// Arguments shared by several tools.
type (
	none   struct{}
	byUser struct {
		Name string `json:"name" jsonschema:"The name of the user, see list_users."`
	}
	byGroup struct {
		Name string `json:"name" jsonschema:"The name of the group, see list_groups."`
	}
	byDevice struct {
		Devicefile string `json:"devicefile" jsonschema:"The device file of the disk, e.g. /dev/sda or the devicefile value returned by list_disks."`
	}
)

// everything are the parameters of getList RPCs to get all entries.
var everything = map[string]any{"start": 0, "limit": -1}

// call returns a handler for an RPC without parameters.
func call(service, method string) func(RPC, none) (any, error) {
	return func(rpc RPC, _ none) (any, error) {
		return rpc.Call(service, method, nil)
	}
}

// list returns a handler for a getList RPC that returns all entries.
func list(service, method string) func(RPC, none) (any, error) {
	return func(rpc RPC, _ none) (any, error) {
		return rpc.Call(service, method, everything)
	}
}

// head returns the first lines of a text. Some RPCs return the complete
// output of commands like dumpe2fs or top, which can be very large.
func head(text string, lines int) string {
	all := strings.Split(text, "\n")
	if len(all) <= lines {
		return text
	}
	return strings.Join(all[:lines], "\n") + fmt.Sprintf("\n[%d more lines omitted]", len(all)-lines)
}
