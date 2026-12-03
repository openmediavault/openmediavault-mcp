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

{% set config = salt['omv_conf.get']('conf.service.mcp') %}

{% if config.enable | to_bool %}

enable_mcp_service:
  service.enabled:
    - name: openmediavault-mcpd

restart_mcp_service:
  module.run:
    - service.restart:
      - name: openmediavault-mcpd

{% else %}

stop_mcp_service:
  service.dead:
    - name: openmediavault-mcpd
    - enable: False

{% endif %}
