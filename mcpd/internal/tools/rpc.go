package tools

import (
	"context"
	"maps"
	"time"
)

// newUUID makes openmediavault create a new configuration object instead of
// updating an existing one.
const newUUID = "fa4b1c66-ef79-11e5-87a0-0002b3a176b4"

// RPC executes the openmediavault RPCs of one tool call.
type RPC struct {
	ctx    context.Context
	caller Caller
}

// Call executes an RPC and returns its result.
func (rpc RPC) Call(service, method string, params any) (any, error) {
	var result any
	err := rpc.caller.Call(rpc.ctx, service, method, params, &result)
	return result, err
}

// CallInto executes an RPC and decodes the result into out.
func (rpc RPC) CallInto(service, method string, params, out any) error {
	return rpc.caller.Call(rpc.ctx, service, method, params, out)
}

// WithTimeout returns an RPC whose RPCs may run up to d. Use it for RPCs that
// take longer than the default timeout of the engined client.
func (rpc RPC) WithTimeout(d time.Duration) (RPC, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(rpc.ctx, d)
	return RPC{ctx: ctx, caller: rpc.caller}, cancel
}

// Stage executes an RPC that changes the configuration and adds the modules
// with pending changes to the result, so the LLM knows what is left to apply.
// If only reading the pending changes fails, the change itself was made, so
// this is not an error: the LLM would repeat the call.
func (rpc RPC) Stage(service, method string, params any) (any, error) {
	result, err := rpc.Call(service, method, params)
	if err != nil {
		return nil, err
	}
	pending, err := rpc.Call("Mcp", "getPendingChanges", nil)
	if err != nil {
		return map[string]any{
			"result": result,
			"hint":   "The change was made, do not repeat it. Reading the pending changes failed: " + err.Error() + ". Call get_pending_changes to see what is left to apply.",
		}, nil
	}
	return map[string]any{
		"result":          result,
		"pending_changes": pending,
		"hint":            "The modules in pending_changes are not deployed yet. Call apply_pending_changes to activate them or revert_pending_changes to discard them.",
	}, nil
}

// Create creates a configuration object. The options chosen by the LLM may
// override fields, but never the uuid, so an existing object cannot be
// overwritten.
func (rpc RPC) Create(service, method string, fields, options map[string]any) (any, error) {
	object := maps.Clone(fields)
	maps.Copy(object, options)
	object["uuid"] = newUUID
	return rpc.Stage(service, method, object)
}

// Defaults returns the default values of a configuration object type. Use
// them as base of Create for objects whose RPC requires every field.
func (rpc RPC) Defaults(model string) (map[string]any, error) {
	var m struct{ Defaults map[string]any }
	err := rpc.CallInto("Mcp", "getDataModel", map[string]any{"id": model}, &m)
	return m.Defaults, err
}

// Update changes fields of an existing configuration object or of the
// settings of a service. The RPCs require every field, so the current object
// is read with get and key, the options are applied and the object is stored
// with set. The options never override key, so no other object is overwritten.
func (rpc RPC) Update(service, get, set string, key, options map[string]any) (any, error) {
	var object map[string]any
	if err := rpc.CallInto(service, get, key, &object); err != nil {
		return nil, err
	}
	maps.Copy(object, options)
	maps.Copy(object, key)
	return rpc.Stage(service, set, object)
}

// Job executes an RPC that starts a background job. The RPC returns the name
// of the job, which get_job_output uses to read the output.
func (rpc RPC) Job(service, method string, params any) (any, error) {
	job, err := rpc.Call(service, method, params)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"job":  job,
		"hint": "The job runs in the background. Call get_job_output with this job and the argument wait=10 until running is false; the call returns as soon as there is new output or the job ends.",
	}, nil
}
