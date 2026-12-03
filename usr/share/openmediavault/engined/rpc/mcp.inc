<?php

/**
 * This file is part of OpenMediaVault.
 *
 * @license   https://www.gnu.org/licenses/gpl.html GPL Version 3
 * @author    Volker Theile <volker.theile@openmediavault.org>
 * @copyright Copyright (c) 2009-2026 Volker Theile
 *
 * OpenMediaVault is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * any later version.
 *
 * OpenMediaVault is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with OpenMediaVault. If not, see <https://www.gnu.org/licenses/>.
 */

namespace Engined\Rpc;

/**
 * RPC service used by the web UI and by the omv-mcpd daemon.
 * All methods are restricted to administrators.
 */
class OMVRpcServiceMcp extends \OMV\Rpc\ServiceAbstract
{
    public function getName()
    {
        return "Mcp";
    }

    public function initialize()
    {
        $this->registerMethod("get");
        $this->registerMethod("set");
        $this->registerMethod("getTokenList");
        $this->registerMethod("generateToken");
        $this->registerMethod("setToken");
        $this->registerMethod("deleteToken");
        $this->registerMethod("verifyToken");
        $this->registerMethod("getDataModel");
        $this->registerMethod("getPendingChanges");
    }

    private function assertAdmin($context)
    {
        $this->validateMethodContext($context, [
            "role" => OMV_ROLE_ADMINISTRATOR
        ]);
    }

    public function get($params, $context)
    {
        $this->assertAdmin($context);
        $db = \OMV\Config\Database::getInstance();
        $object = $db->get("conf.service.mcp");
        // The tokens are managed by their own RPC methods.
        $object->remove("tokens");
        return $object->getAssoc();
    }

    public function set($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.mcp.setsettings");
        $db = \OMV\Config\Database::getInstance();
        $object = $db->get("conf.service.mcp");
        $object->setAssoc($params);
        $db->set($object);
        $object->remove("tokens");
        return $object->getAssoc();
    }

    /**
     * Get the list of access tokens. The token hash is never returned.
     */
    public function getTokenList($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.common.getlist");
        $db = \OMV\Config\Database::getInstance();
        $result = [];
        foreach ($db->get("conf.service.mcp.token") as $object) {
            $object->remove("hash");
            $result[] = $object->getAssoc();
        }
        return $this->applyFilter(
            $result,
            $params['start'],
            $params['limit'],
            $params['sortfield'],
            $params['sortdir']
        );
    }

    /**
     * Generate a new token (256 bit). It is shown once in the web UI and
     * posted back to setToken, which stores only its hash.
     */
    public function generateToken($params, $context)
    {
        $this->assertAdmin($context);
        $token = "omvmcp_" . rtrim(strtr(
            base64_encode(random_bytes(32)),
            "+/",
            "-_"
        ), "=");
        return [
            "name" => "",
            "readonly" => true,
            "token" => $token
        ];
    }

    public function setToken($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.mcp.settoken");
        $object = new \OMV\Config\ConfigObject("conf.service.mcp.token");
        $object->setNew();
        $object->set("name", $params['name']);
        $object->set("hash", hash("sha256", $params['token']));
        $object->set("readonly", $params['readonly']);
        $object->set("created", time());
        $db = \OMV\Config\Database::getInstance();
        $db->assertIsUnique($object, "name", sprintf(
            "A token with the name '%s' already exists.",
            $object->get("name")
        ));
        $db->set($object);
        $object->remove("hash");
        return $object->getAssoc();
    }

    public function deleteToken($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.common.objectuuid");
        $db = \OMV\Config\Database::getInstance();
        $object = $db->get("conf.service.mcp.token", $params['uuid']);
        $db->delete($object);
        $object->remove("hash");
        return $object->getAssoc();
    }

    /**
     * Check a token. Called by omv-mcpd for every MCP request, so that
     * revoking a token takes effect immediately.
     * @return array The token name and whether it is read-only.
     */
    public function verifyToken($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.mcp.verifytoken");
        $db = \OMV\Config\Database::getInstance();
        try {
            // The hash is a hex string, so it is safe to use in the query.
            $object = $db->getByFilter("conf.service.mcp.token", [
                "operator" => "stringEquals",
                "arg0" => "hash",
                "arg1" => hash("sha256", $params['token'])
            ], 1);
        } catch (\OMV\Config\DatabaseException $e) {
            throw new \OMV\Exception("Invalid token.");
        }
        return [
            "name" => $object->get("name"),
            "readonly" => $object->get("readonly")
        ];
    }

    /**
     * Get the schema and the default values of a configuration object.
     */
    public function getDataModel($params, $context)
    {
        $this->assertAdmin($context);
        $this->validateMethodParams($params, "rpc.mcp.getdatamodel");
        $model = \OMV\DataModel\Manager::getInstance()->getModel($params['id']);
        $object = new \OMV\Config\ConfigObject($params['id']);
        return [
            "id" => $params['id'],
            "schema" => $model->getPropertiesSchema()->getAssoc(),
            "defaults" => $object->getDefaultsAssoc()
        ];
    }

    /**
     * Get the names of the modules with unapplied configuration changes.
     */
    public function getPendingChanges($params, $context)
    {
        $this->assertAdmin($context);
        $moduleMngr = \OMV\Engine\Module\Manager::getInstance();
        return $moduleMngr->getDirtyModules();
    }
}
