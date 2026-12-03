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

# Deployed with the nginx module: nginx only reads its include directory when
# it is restarted, so a changed endpoint file must trigger the nginx service.

{% set config = salt['omv_conf.get']('conf.service.mcp') %}
{% set include_file = salt['pillar.get']('default:OMV_NGINX_SITE_WEBGUI_INCLUDE_DIR', '/etc/nginx/openmediavault-webgui.d') ~ '/openmediavault-mcp.conf' %}

{% if config.enable | to_bool %}

configure_nginx_mcp:
  file.managed:
    - name: "{{ include_file }}"
    - source:
      - salt://omv/deploy/mcp/files/openmediavault-mcp.conf.j2
    - template: jinja
    - user: root
    - group: root
    - mode: '0644'
    - watch_in:
      - service: restart_nginx_service

{% else %}

remove_nginx_mcp:
  file.absent:
    - name: "{{ include_file }}"
    - watch_in:
      - service: restart_nginx_service

{% endif %}
