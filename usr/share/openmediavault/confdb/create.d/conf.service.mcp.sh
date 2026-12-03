#!/usr/bin/env dash
#
# This file is part of OpenMediaVault.
#
# @license   https://www.gnu.org/licenses/gpl.html GPL Version 3
# @author    Volker Theile <volker.theile@openmediavault.org>
# @copyright Copyright (c) 2009-2026 Volker Theile
#
# OpenMediaVault is free software: you can redistribute it and/or modify
# it under the terms of the GNU General Public License as published by
# the Free Software Foundation, either version 3 of the License, or
# any later version.
#
# OpenMediaVault is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU General Public License for more details.
#
# You should have received a copy of the GNU General Public License
# along with OpenMediaVault. If not, see <https://www.gnu.org/licenses/>.

set -e

. /usr/share/openmediavault/scripts/helper-functions

########################################################################
# <config>
#   <services>
#     <mcp>
#       <enable>0|1</enable>
#       <tokens>
#         <item>
#           <uuid>xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx</uuid>
#           <name>xxx</name>
#           <hash>sha256 hex</hash>
#           <readonly>0|1</readonly>
#           <created>unix timestamp</created>
#         </item>
#       </tokens>
#     </mcp>
#   </services>
# </config>
########################################################################
if ! omv_config_exists "/config/services/mcp"; then
	omv_config_add_node "/config/services" "mcp"
	omv_config_add_key "/config/services/mcp" "enable" "0"
	omv_config_add_node "/config/services/mcp" "tokens"
fi

exit 0
