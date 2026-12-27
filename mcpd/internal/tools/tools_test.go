package tools

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type rpcCall struct {
	Service, Method string
	Params          any
}

// fakeRPC records the calls and answers with canned JSON.
type fakeRPC struct {
	calls   []rpcCall
	replies map[string]string   // "Service.method" -> JSON
	next    map[string][]string // "Service.method" -> queued replies, consumed in order
	fail    string              // "Service.method" that returns an error
}

func (f *fakeRPC) Call(_ context.Context, service, method string, params, out any) error {
	f.calls = append(f.calls, rpcCall{service, method, params})
	key := service + "." + method
	if f.fail == key {
		return errors.New("failed")
	}
	if queue := f.next[key]; len(queue) > 0 {
		reply := queue[0]
		f.next[key] = queue[1:]
		return json.Unmarshal([]byte(reply), out)
	}
	reply, ok := f.replies[key]
	if !ok {
		reply = "null"
	}
	return json.Unmarshal([]byte(reply), out)
}

func find(t *testing.T, name string) Tool {
	for _, tool := range Catalogue() {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("no tool %s", name)
	return Tool{}
}

func TestReadOnlyToolsOnlyRead(t *testing.T) {
	readMethod := regexp.MustCompile(`^(get|enumerate|is)`)
	seen := map[string]bool{}
	for _, tool := range Catalogue() {
		if seen[tool.Name] {
			t.Errorf("duplicate tool %s", tool.Name)
		}
		seen[tool.Name] = true
		if !tool.ReadOnly {
			continue
		}
		fake := &fakeRPC{}
		_, _ = tool.run(RPC{ctx: context.Background(), caller: fake}, json.RawMessage(`{}`))
		for _, c := range fake.calls {
			if !readMethod.MatchString(c.Method) {
				t.Errorf("read-only tool %s calls %s.%s", tool.Name, c.Service, c.Method)
			}
		}
	}
}

func request(arguments string) *mcp.CallToolRequest {
	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(arguments)}}
}

func TestValidation(t *testing.T) {
	r := NewRegistry(&fakeRPC{}, Catalogue()...)
	ctx := context.Background()
	for _, args := range []string{`{"id":1}`, `{"id":"syslog","evil":1}`, `{"id":"syslog","limit":5000}`} {
		if _, err := r.call(ctx, find(t, "get_log"), json.RawMessage(args), request(args)); err == nil {
			t.Errorf("invalid arguments %s accepted", args)
		}
	}
	args := `{"id":"syslog"}`
	if _, err := r.call(ctx, find(t, "get_log"), json.RawMessage(args), request(args)); err != nil {
		t.Errorf("valid arguments rejected: %v", err)
	}
}

func TestChoose(t *testing.T) {
	r := NewRegistry(&fakeRPC{}, Catalogue()...)
	ctx := context.Background()

	// No log chosen: the handler asks.
	_, err := r.call(ctx, find(t, "get_log"), json.RawMessage(`{}`), request(`{}`))
	var ask *choice
	if !errors.As(err, &ask) || ask.argument != "id" || !strings.Contains(err.Error(), "dmesg") {
		t.Fatalf("expected a choice for id, got %v", err)
	}

	// The answer of the user is added to the arguments.
	req := request(`{}`)
	req.Params.InputResponses = mcp.InputResponseMap{
		answerKey: &mcp.ElicitResult{Action: "accept", Content: map[string]any{"id": "dmesg"}},
	}
	if _, err := r.call(ctx, find(t, "get_log"), json.RawMessage(`{}`), req); err != nil {
		t.Fatalf("answered call failed: %v", err)
	}

	// The user declined.
	req.Params.InputResponses = mcp.InputResponseMap{answerKey: &mcp.ElicitResult{Action: "decline"}}
	if _, err := r.call(ctx, find(t, "get_log"), json.RawMessage(`{}`), req); err == nil {
		t.Fatal("declined choice accepted")
	}
}

func TestRedact(t *testing.T) {
	b, err := Redact(map[string]any{
		"a":                      []any{map[string]any{"password": "x", "name": "n", "empty": ""}},
		"secret":                 "s",
		"ftppassword":            "f",
		"passwordauthentication": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, `"x"`) || strings.Contains(s, `"s"`) || strings.Contains(s, `"f"`) || !strings.Contains(s, `"n"`) || !strings.Contains(s, `"passwordauthentication":true`) {
		t.Fatalf("unexpected %s", s)
	}
}

func TestCreateForcesNewUUID(t *testing.T) {
	fake := &fakeRPC{replies: map[string]string{
		"ShareMgmt.getCandidates": `[{"uuid":"mnt-1","description":"sda1"}]`,
		"Mcp.getPendingChanges":   `["sharedfolder"]`,
	}}
	rpc := RPC{ctx: context.Background(), caller: fake}
	tool := find(t, "create_shared_folder")

	result, err := tool.run(rpc, json.RawMessage(`{"name":"data","filesystem":"sda1","options":{"uuid":"evil","comment":"from options"}}`))
	if err != nil {
		t.Fatal(err)
	}
	set := fake.calls[1].Params.(map[string]any)
	if set["uuid"] != newUUID || set["comment"] != "from options" || set["mntentref"] != "mnt-1" ||
		set["reldirpath"] != "data/" || set["mode"] != "775" {
		t.Fatalf("unexpected set params %v", set)
	}
	if result.(map[string]any)["pending_changes"] == nil {
		t.Fatal("no pending changes in result")
	}
	if _, err := tool.run(rpc, json.RawMessage(`{"name":"d","filesystem":"nope"}`)); err == nil {
		t.Fatal("unknown filesystem accepted")
	}
}

func TestHead(t *testing.T) {
	if got := head("a\nb\nc", 2); got != "a\nb\n[1 more lines omitted]" {
		t.Errorf("unexpected %q", got)
	}
	if got := head("a\nb", 2); got != "a\nb" {
		t.Errorf("unexpected %q", got)
	}
}

func run(t *testing.T, fake *fakeRPC, tool, args string) error {
	t.Helper()
	_, err := find(t, tool).run(RPC{ctx: context.Background(), caller: fake}, json.RawMessage(args))
	return err
}

func lastParams(t *testing.T, fake *fakeRPC, method string) string {
	t.Helper()
	for i := len(fake.calls) - 1; i >= 0; i-- {
		if fake.calls[i].Method == method {
			b, _ := json.Marshal(fake.calls[i].Params)
			return string(b)
		}
	}
	t.Fatalf("%s not called", method)
	return ""
}

func TestGroupMembership(t *testing.T) {
	fake := &fakeRPC{replies: map[string]string{"UserMgmt.getGroup": `{"name":"g","gid":1001,"comment":"c","members":["a","b"]}`}}
	if err := run(t, fake, "add_user_to_group", `{"group":"g","user":"c"}`); err != nil {
		t.Fatal(err)
	}
	if got := lastParams(t, fake, "setGroup"); !strings.Contains(got, `"members":["a","b","c"]`) || !strings.Contains(got, `"gid":1001`) {
		t.Errorf("unexpected %s", got)
	}
	if err := run(t, fake, "remove_user_from_group", `{"group":"g","user":"a"}`); err != nil {
		t.Fatal(err)
	}
	if got := lastParams(t, fake, "setGroup"); !strings.Contains(got, `"members":["b"]`) {
		t.Errorf("unexpected %s", got)
	}
}

func TestSetPrivilegeKeepsOthers(t *testing.T) {
	fake := &fakeRPC{replies: map[string]string{
		"ShareMgmt.getList": `{"data":[{"uuid":"u1","name":"data"}]}`,
		"ShareMgmt.getPrivileges": `[{"type":"user","name":"a","perms":7},{"type":"user","name":"b","perms":null},` +
			`{"type":"group","name":"g","perms":5}]`,
	}}
	if err := run(t, fake, "set_shared_folder_privilege", `{"folder":"data","type":"group","name":"g","perms":0}`); err != nil {
		t.Fatal(err)
	}
	want := `"privileges":[{"name":"g","perms":0,"type":"group"},{"name":"a","perms":7,"type":"user"}]`
	if got := lastParams(t, fake, "setPrivileges"); !strings.Contains(got, want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestUpdateKeepsFields(t *testing.T) {
	fake := &fakeRPC{replies: map[string]string{"SMB.getSettings": `{"enable":false,"workgroup":"WG"}`}}
	if err := run(t, fake, "set_service_enabled", `{"name":"samba","enabled":true}`); err != nil {
		t.Fatal(err)
	}
	if got := lastParams(t, fake, "setSettings"); got != `{"enable":true,"workgroup":"WG"}` {
		t.Errorf("unexpected %s", got)
	}
	if err := run(t, fake, "set_service_enabled", `{"name":"mcp","enabled":false}`); err == nil {
		t.Error("unknown service accepted")
	}
}

func TestUpdateKeepsUUID(t *testing.T) {
	for tool, methods := range map[string][2]string{
		"update_smb_share":      {"SMB.getShare", "setShare"},
		"update_nfs_share":      {"NFS.getShare", "setShare"},
		"update_scheduled_task": {"Cron.get", "set"},
	} {
		fake := &fakeRPC{replies: map[string]string{methods[0]: `{"uuid":"u1","comment":"old"}`}}
		if err := run(t, fake, tool, `{"uuid":"u1","options":{"uuid":"other","comment":"new"}}`); err != nil {
			t.Fatal(err)
		}
		if got := lastParams(t, fake, methods[1]); got != `{"comment":"new","uuid":"u1"}` {
			t.Errorf("%s: unexpected %s", tool, got)
		}
	}
}

func TestStageErrors(t *testing.T) {
	// The change was made, so a failure afterwards must not look like a failed change.
	rpc := RPC{ctx: context.Background(), caller: &fakeRPC{fail: "Mcp.getPendingChanges", replies: map[string]string{"SMB.deleteShare": `"done"`}}}
	result, err := rpc.Stage("SMB", "deleteShare", nil)
	if err != nil || result.(map[string]any)["result"] != "done" {
		t.Errorf("unexpected %v, %v", result, err)
	}
	rpc.caller = &fakeRPC{fail: "SMB.deleteShare"}
	if _, err := rpc.Stage("SMB", "deleteShare", nil); err == nil {
		t.Error("failed change reported as success")
	}
}

func TestJobName(t *testing.T) {
	fake := &fakeRPC{}
	for _, job := range []string{"/etc/passwd", "/tmp/bgstatus/../../etc/shadow", "/tmp/bgstatusAb1/x"} {
		if err := run(t, fake, "get_job_output", `{"job":"`+job+`"}`); err == nil {
			t.Errorf("job %s accepted", job)
		}
	}
	if err := run(t, fake, "get_job_output", `{"job":"/tmp/bgstatusAb12Cd"}`); err != nil {
		t.Error(err)
	}
}

func TestJobWait(t *testing.T) {
	const job = "/tmp/bgstatusAb12Cd"
	for _, wait := range []string{`-1`, `16`} {
		if err := run(t, &fakeRPC{}, "get_job_output", `{"job":"`+job+`","wait":`+wait+`}`); err == nil {
			t.Errorf("wait %s accepted", wait)
		}
	}

	// Output arrived or the job ended: return immediately and only once. A
	// second call after the end would fail, the status file is removed then.
	for _, reply := range []string{
		`{"filename":"` + job + `","running":true,"output":"hi","pos":2,"pendingOutput":false}`,
		`{"filename":"` + job + `","running":false,"output":"","pos":0,"pendingOutput":false}`,
	} {
		fake := &fakeRPC{replies: map[string]string{"Exec.getOutput": reply}}
		if err := run(t, fake, "get_job_output", `{"job":"`+job+`","wait":15}`); err != nil {
			t.Fatal(err)
		}
		if len(fake.calls) != 1 {
			t.Errorf("%d calls for %s", len(fake.calls), reply)
		}
	}

	// Running without output: poll with the same pos until new output arrives.
	fake := &fakeRPC{next: map[string][]string{"Exec.getOutput": {
		`{"filename":"` + job + `","running":true,"output":"","pos":3,"pendingOutput":false}`,
		`{"filename":"` + job + `","running":true,"output":"new","pos":6,"pendingOutput":false}`,
	}}}
	result, err := find(t, "get_job_output").run(RPC{ctx: context.Background(), caller: fake},
		json.RawMessage(`{"job":"`+job+`","pos":3,"wait":5}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 2 || result.(jobOutput).Output != "new" {
		t.Fatalf("unexpected %d calls, result %v", len(fake.calls), result)
	}
	for _, call := range fake.calls {
		params := call.Params.(map[string]any)
		if params["pos"] != 3 || params["length"] != 16384 {
			t.Errorf("unexpected params %v", params)
		}
	}
}

func TestJobWaitTimeout(t *testing.T) {
	defer func(d time.Duration) { jobPollInterval = d }(jobPollInterval)
	jobPollInterval = 10 * time.Millisecond
	fake := &fakeRPC{replies: map[string]string{
		"Exec.getOutput": `{"running":true,"output":"","pos":0,"pendingOutput":false}`,
	}}
	start := time.Now()
	result, err := find(t, "get_job_output").run(RPC{ctx: context.Background(), caller: fake},
		json.RawMessage(`{"job":"/tmp/bgstatusAb12Cd","wait":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("waited only %v, want 1s", elapsed)
	}
	if len(fake.calls) < 2 || !result.(jobOutput).Running {
		t.Fatalf("unexpected %d calls, result %v", len(fake.calls), result)
	}
}

func TestScheduledTask(t *testing.T) {
	fake := &fakeRPC{replies: map[string]string{
		"Cron.get": `{"uuid":"u1","minute":"29","hour":"11","month":"*","dayofmonth":"*","dayofweek":"*","command":"x"}`,
	}}
	if err := run(t, fake, "update_scheduled_task", `{"uuid":"u1","options":{"hour":"1,2","enable":false}}`); err != nil {
		t.Fatal(err)
	}
	got := lastParams(t, fake, "set")
	for _, want := range []string{`"hour":["1","2"]`, `"minute":["29"]`, `"enable":false`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing in %s", want, got)
		}
	}
	if err := run(t, fake, "create_scheduled_task", `{"command":"c","username":"root","execution":"exactly","minute":"15,45","hour":"1,2","options":{"dayofweek":"1"}}`); err != nil {
		t.Fatal(err)
	}
	got = lastParams(t, fake, "set")
	for _, want := range []string{`"minute":["15","45"]`, `"hour":["1","2"]`, `"dayofweek":["1"]`, newUUID} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing in %s", want, got)
		}
	}
}
