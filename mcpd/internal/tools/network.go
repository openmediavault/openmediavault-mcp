package tools

var networkTools = []Tool{
	Read("list_network_interfaces",
		"List the network interfaces (ethernet, bond, VLAN, bridge, wireless) with link state, speed, MAC "+
			"address, current IPv4 and IPv6 addresses and, if configured in openmediavault, the method "+
			"(dhcp or static), gateway, DNS servers and MTU.",
		list("Network", "enumerateDevicesList")),

	Read("get_ssh_status",
		"Get the logged-in users (output of 'who -u') and the established SSH connections. Returns "+
			"'Service disabled' if SSH is not enabled.",
		call("SSH", "getStats")),
}
