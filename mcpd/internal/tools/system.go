package tools

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"
)

var systemTools = []Tool{
	Read("get_system_information",
		"Get an overview of the system: hostname, openmediavault version, kernel, CPU model, cores and "+
			"utilization, memory in bytes, load average, uptime in seconds, whether a reboot is required, "+
			"the number of available package updates and the modules with pending configuration changes. "+
			"Start here for general questions about the state of the system.",
		call("System", "getInformation")),

	Read("get_top_processes",
		"Get the output of 'top': CPU and memory usage of the whole system and of the processes using the "+
			"most CPU. Use it to find out why the system is slow or busy.",
		func(rpc RPC, _ none) (any, error) {
			var top string
			err := rpc.CallInto("System", "getTopInfo", map[string]any{"format": "text"}, &top)
			return head(top, 40), err
		}),

	Read("list_services",
		"List the services managed by openmediavault, e.g. SMB/CIFS, NFS, SSH, rsync server and services of "+
			"installed plugins, with their name, title and whether each is enabled and running.",
		call("Services", "getStatus")),

	Read("get_pending_changes",
		"List the modules whose configuration was changed but not deployed yet, e.g. [\"samba\", \"nginx\"]. "+
			"They stay pending until apply_pending_changes or revert_pending_changes is called.",
		call("Mcp", "getPendingChanges")),

	Read("get_config_schema",
		"Get the JSON schema and the default values of a configuration object type. Use it to find out which "+
			"fields can be passed in the 'options' argument of create tools.",
		func(rpc RPC, in struct {
			ID string `json:"id" jsonschema:"The configuration object type, e.g. conf.system.sharedfolder, conf.service.smb or conf.service.smb.share."`
		}) (any, error) {
			return rpc.Call("Mcp", "getDataModel", in)
		}),

	Read("get_log",
		"Get the newest entries of a system log, newest first. Each entry contains the message and, for logs "+
			"from the systemd journal, a timestamp (ts in Unix seconds), date and hostname. If the user did "+
			"not name a log, omit id: the user is asked which log to show.",
		func(rpc RPC, in struct {
			ID    string `json:"id,omitempty" jsonschema:"The log id, e.g. syslog, auth or dmesg. Omit it to let the user choose."`
			Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of entries, 1 to 1000. Defaults to 100."`
		}) (any, error) {
			if in.ID == "" {
				return nil, Choose("id", "Which log do you want to see?", logs)
			}
			limit := cmp.Or(in.Limit, 100)
			if limit < 1 || limit > 1000 {
				return nil, fmt.Errorf("limit must be between 1 and 1000")
			}
			return rpc.Call("LogFile", "getList", map[string]any{
				"id": in.ID, "start": 0, "limit": limit, "sortfield": "rownum", "sortdir": "DESC",
			})
		}),

	Read("list_available_updates",
		"List the Debian and openmediavault packages that can be upgraded, with name, installed version "+
			"(oldversion), new version, repository and size. The list is based on the last update of the "+
			"package index.",
		list("Apt", "getUpgradedList")),

	Read("list_plugins",
		"List all openmediavault plugins available in the configured repositories with name, version and "+
			"description. The field installed tells whether a plugin is installed, so filter on installed=true "+
			"to get the installed plugins.",
		list("Plugin", "getList")),

	Read("list_background_jobs",
		"List the running background jobs, e.g. a package upgrade, with their job name and start time. Use the "+
			"job name with get_job_output.",
		call("Exec", "enumerate")),

	Read("get_job_output",
		"Get the output of a background job started by another tool, e.g. update_package_index. The result "+
			"contains running, the output and pos. Pass wait (e.g. 10) to wait up to that many seconds for new "+
			"output or the end of the job instead of calling again in a tight loop. While running is true or "+
			"pendingOutput is true, call it again with pos from the previous result to get the rest. When the "+
			"job has finished and all its output was read, the job is removed and cannot be read again.",
		func(rpc RPC, in struct {
			Job  string `json:"job" jsonschema:"The job name returned by the tool that started the job or by list_background_jobs."`
			Pos  int    `json:"pos,omitempty" jsonschema:"The position to continue reading at, the pos of the previous result. Defaults to 0."`
			Wait int    `json:"wait,omitempty" jsonschema:"Seconds to wait for new output or the end of the job, 0 to 15. Defaults to 0 (return immediately)."`
		}) (any, error) {
			if !jobName.MatchString(in.Job) {
				return nil, fmt.Errorf("invalid job name")
			}
			wait := time.Duration(in.Wait) * time.Second
			if in.Wait < 0 || wait > jobMaxWait {
				return nil, fmt.Errorf("wait must be between 0 and %d seconds", int(jobMaxWait/time.Second))
			}
			deadline := time.Now().Add(wait)
			for {
				var out jobOutput
				err := rpc.CallInto("Exec", "getOutput", map[string]any{
					"filename": in.Job, "pos": in.Pos, "length": 16384,
				}, &out)
				if err != nil {
					return nil, err
				}
				// Never call again after running=false: getOutput unlinks the
				// status file when the job ended and all output was read.
				if out.Output != "" || !out.Running || !time.Now().Before(deadline) {
					return out, nil
				}
				select {
				case <-rpc.ctx.Done():
					return nil, rpc.ctx.Err()
				case <-time.After(min(jobPollInterval, time.Until(deadline))):
				}
			}
		}),

	Write("update_package_index",
		"Download the package lists of the configured repositories (apt-get update) so that "+
			"list_available_updates is current. Runs as a background job, see get_job_output.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Job("Apt", "update", nil)
		}),

	Destructive("upgrade_packages",
		"Install all available package updates (apt-get dist-upgrade) and remove packages that are no "+
			"longer needed. Services are restarted and a reboot may be required afterwards, see "+
			"get_system_information. Runs as a background job, see get_job_output.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Job("Apt", "upgrade", nil)
		}),

	Write("set_service_enabled",
		"Enable or disable a service: samba (SMB/CIFS), nfs, ssh or rsyncd. The change takes effect when "+
			"apply_pending_changes is called. Disabling ssh can lock out remote administrators.",
		func(rpc RPC, in struct {
			Name    string `json:"name" jsonschema:"The service: samba, nfs, ssh or rsyncd."`
			Enabled bool   `json:"enabled" jsonschema:"True to enable, false to disable the service."`
		}) (any, error) {
			rpcs, ok := services[in.Name]
			if !ok {
				return nil, fmt.Errorf("unknown service %q, services: samba, nfs, ssh, rsyncd", in.Name)
			}
			return rpc.Update(rpcs[0], rpcs[1], rpcs[2], nil, map[string]any{"enable": in.Enabled})
		}),

	Read("list_scheduled_tasks",
		"List the scheduled tasks (cron jobs) with their schedule, user, command, comment and whether each is "+
			"enabled. Also includes scheduled reboot, shutdown and standby jobs.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("Cron", "getList", map[string]any{
				"start": 0, "limit": -1, "type": []string{"userdefined", "reboot", "shutdown", "standby"},
			})
		}),

	Write("create_scheduled_task",
		"Create a scheduled task (cron job) that runs a shell command as a user. The task is enabled. It "+
			"becomes active when apply_pending_changes is called. The command runs with the rights of the "+
			"user, which can be root.",
		func(rpc RPC, in struct {
			Command   string         `json:"command" jsonschema:"The shell command to run."`
			Username  string         `json:"username" jsonschema:"The user that runs the command, e.g. root."`
			Execution string         `json:"execution" jsonschema:"When to run: hourly, daily, weekly, monthly, yearly, reboot (at boot) or exactly (at the minute and hour given below)."`
			Minute    string         `json:"minute,omitempty" jsonschema:"For execution exactly: the minutes 0-59, a comma separated list or *. Defaults to 0."`
			Hour      string         `json:"hour,omitempty" jsonschema:"For execution exactly: the hours 0-23, a comma separated list or *. Defaults to 0."`
			Comment   string         `json:"comment,omitempty" jsonschema:"A comment."`
			Options   map[string]any `json:"options,omitempty" jsonschema:"Additional fields: dayofmonth (1-31), month (1-12) and dayofweek (1-7, 1 is Monday) as comma separated list or *, sendemail. See get_config_schema for conf.system.cron.job."`
		}) (any, error) {
			return rpc.Create("Cron", "set", map[string]any{
				"enable": true, "type": "userdefined", "sendemail": false, "comment": in.Comment,
				"execution": in.Execution, "username": in.Username, "command": in.Command,
				"minute": strings.Split(cmp.Or(in.Minute, "0"), ","), "hour": strings.Split(cmp.Or(in.Hour, "0"), ","),
				"month": []string{"*"}, "dayofmonth": []string{"*"}, "dayofweek": []string{"*"},
				"everynminute": false, "everynhour": false, "everyndayofmonth": false,
			}, cronLists(in.Options))
		}),

	Write("update_scheduled_task",
		"Change fields of a scheduled task, e.g. enable (to enable or disable it), command, username, "+
			"execution, minute, hour, comment. Fields that are not named stay unchanged. The change becomes "+
			"active when apply_pending_changes is called.",
		func(rpc RPC, in struct {
			UUID    string         `json:"uuid" jsonschema:"The uuid of the task, see list_scheduled_tasks."`
			Options map[string]any `json:"options" jsonschema:"The fields to change with their new values. The field names are those returned by list_scheduled_tasks. minute, hour, dayofmonth, month and dayofweek are comma separated lists or *."`
		}) (any, error) {
			var task map[string]any
			if err := rpc.CallInto("Cron", "get", map[string]any{"uuid": in.UUID}, &task); err != nil {
				return nil, err
			}
			maps.Copy(task, in.Options)
			task["uuid"] = in.UUID // options must not redirect the update to another task
			return rpc.Stage("Cron", "set", cronLists(task))
		}),

	Destructive("run_scheduled_task",
		"Run a scheduled task now, as the user configured for it, without waiting for its schedule. Only "+
			"works for tasks that were already applied, so apply_pending_changes must have been called after "+
			"creating or changing it. Runs as a background job, see get_job_output.",
		func(rpc RPC, in struct {
			UUID string `json:"uuid" jsonschema:"The uuid of the task, see list_scheduled_tasks."`
		}) (any, error) {
			return rpc.Job("Cron", "execute", in)
		}),

	Destructive("delete_scheduled_task",
		"Delete a scheduled task. The change becomes active when apply_pending_changes is called.",
		func(rpc RPC, in struct {
			UUID string `json:"uuid" jsonschema:"The uuid of the task, see list_scheduled_tasks."`
		}) (any, error) {
			return rpc.Stage("Cron", "delete", in)
		}),

	Read("list_rsync_jobs",
		"List the rsync jobs that synchronise shared folders locally or with a remote host, with source, "+
			"destination, mode (push or pull), schedule and whether each is enabled.",
		list("Rsync", "getList")),

	Destructive("reboot",
		"Reboot the system now. All services and client connections are interrupted.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("System", "reboot", map[string]any{"delay": 0})
		}),

	Destructive("shutdown",
		"Power off the system now. It can only be started again locally or by Wake-on-LAN.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("System", "shutdown", map[string]any{"delay": 0})
		}),

	Destructive("standby",
		"Put the system into the standby mode configured in the power management settings now (suspend, "+
			"hibernate or power off). All services and client connections are interrupted.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("System", "standby", map[string]any{"delay": 0})
		}),

	Destructive("apply_pending_changes",
		"Deploy all pending configuration changes (see get_pending_changes): the configuration files are "+
			"written and the affected services are restarted. This can take several minutes. Ask the user "+
			"to confirm before calling it.",
		func(rpc RPC, _ none) (any, error) {
			// Deploying all modules can take several minutes.
			rpc, cancel := rpc.WithTimeout(15 * time.Minute)
			defer cancel()
			return rpc.Call("Config", "applyChanges", map[string]any{"modules": []string{}, "force": false})
		}),

	Destructive("revert_pending_changes",
		"Discard all pending configuration changes and restore the last deployed configuration.",
		func(rpc RPC, _ none) (any, error) {
			return rpc.Call("Config", "revertChanges", map[string]any{"filename": ""})
		}),
}

// logs are the logs registered by openmediavault, see
// engined/inc/90logfilespec.inc. There is no RPC to enumerate them.
var logs = []Option{
	{"syslog", "Complete system log"},
	{"auth", "Authentication: logins, sudo and SSH"},
	{"daemon", "Messages of system services"},
	{"messages", "Warnings and informational messages"},
	{"boot", "Messages of the current boot"},
	{"dmesg", "Kernel messages"},
	{"dpkg", "Package installations and removals (dpkg)"},
	{"apt_history", "Package management history (apt)"},
	{"apt_term", "Terminal output of package management (apt)"},
	{"rsync", "Rsync jobs"},
	{"rsyncd", "Rsync server"},
	{"smartd", "Disk monitoring (S.M.A.R.T.)"},
	{"smbdaudit", "SMB/CIFS audit log, if auditing is enabled for a share"},
}

// jobName matches the names of background jobs, which are files of the
// engined, so that get_job_output cannot read any other file.
var jobName = regexp.MustCompile(`^/tmp/bgstatus[A-Za-z0-9]+$`)

// jobPollInterval is a variable so that tests do not have to wait for real.
var jobPollInterval = time.Second

const jobMaxWait = 15 * time.Second

// jobOutput is the result of Exec.getOutput.
type jobOutput struct {
	Filename      string `json:"filename"`
	Pos           int    `json:"pos"`
	Output        string `json:"output"`
	PendingOutput bool   `json:"pendingOutput"`
	Running       bool   `json:"running"`
}

// services are the services whose settings can be changed, with the RPC
// service, get and set method of their settings.
var services = map[string][3]string{
	"samba":  {"SMB", "getSettings", "setSettings"},
	"nfs":    {"NFS", "getSettings", "setSettings"},
	"ssh":    {"SSH", "get", "set"},
	"rsyncd": {"Rsyncd", "getSettings", "setSettings"},
}

// cronLists converts the schedule fields of a cron job from the comma
// separated strings that openmediavault returns into the lists that its set
// RPC expects.
func cronLists(job map[string]any) map[string]any {
	for _, field := range []string{"minute", "hour", "dayofmonth", "month", "dayofweek"} {
		if v, ok := job[field]; ok {
			if _, isList := v.([]any); !isList {
				job[field] = strings.Split(fmt.Sprint(v), ",")
			}
		}
	}
	return job
}
