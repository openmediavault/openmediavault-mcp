package tools

var storageTools = []Tool{
	Read("list_disks",
		"List the disks (block devices) with device name, device file, model, vendor, serial number, size in "+
			"bytes, temperature, power mode and whether it is the system disk (isroot) or hot-pluggable.",
		list("DiskMgmt", "getList")),

	Read("list_filesystems",
		"List the filesystems with type (e.g. ext4, btrfs, xfs), label, UUID, device file, whether it is "+
			"mounted, mount point, size, available and used space, usage in percent and status.",
		list("FileSystemMgmt", "getList")),

	Read("get_filesystem_details",
		"Get low-level details of a filesystem as text, e.g. the output of dumpe2fs for ext2/3/4 or "+
			"'btrfs filesystem show' for btrfs. Supported for ext2/3/4, btrfs, xfs and jfs.",
		func(rpc RPC, in struct {
			Devicefile string `json:"devicefile" jsonschema:"The device file of the filesystem, i.e. the devicefile value returned by list_filesystems."`
		}) (any, error) {
			var details string
			err := rpc.CallInto("FileSystemMgmt", "getDetails", in, &details)
			return head(details, 200), err
		}),

	Read("list_smart_status",
		"List the disks that support S.M.A.R.T. with model, serial number, temperature, whether monitoring "+
			"is enabled and the overall health (overallstatus: GOOD, BAD_ATTRIBUTE_NOW, "+
			"BAD_ATTRIBUTE_IN_THE_PAST, BAD_SECTOR, BAD_SECTOR_MANY or BAD_STATUS). Start here to check "+
			"the health of the disks.",
		list("Smart", "getList")),

	Read("get_smart_identity",
		"Get the S.M.A.R.T. identity of a disk: model, serial number, firmware version, capacity and WWN.",
		func(rpc RPC, in byDevice) (any, error) {
			return rpc.Call("Smart", "getInformation", in)
		}),

	Read("get_smart_attributes",
		"Get the S.M.A.R.T. attributes of a disk, e.g. Reallocated_Sector_Ct, Current_Pending_Sector, "+
			"Power_On_Hours or Temperature_Celsius, with value, worst, threshold, raw value and assessment. "+
			"Use it to investigate a disk that is not GOOD in list_smart_status.",
		func(rpc RPC, in byDevice) (any, error) {
			return rpc.Call("Smart", "getAttributes", in)
		}),

	Read("get_smart_selftest_logs",
		"Get the results of the S.M.A.R.T. self-tests of a disk: test type, status, remaining percent, "+
			"lifetime hours and the LBA of the first error.",
		func(rpc RPC, in byDevice) (any, error) {
			return rpc.Call("Smart", "getSelfTestLogs", in)
		}),
}
