"""Offline tests of the registration and panel boundaries. No live credentials."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import panel


class NodeTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.master = Path(directory.name) / "master.json"
        self.node = Path(directory.name) / "node.json"
        self.payload = {"address": "node.example.org", "name": "edge", "remark": "Test",
                        "port": 2053, "basePath": "/fixture/", "inboundId": 7,
                        "tag": "inbound-443", "token": "fixture-node-secret"}
        panel.create(self.node, self.payload)
        panel.create(self.master, {"url": "https://master.example.org/test/", "token": "fixture-admin-secret"})
        self.nodes = []
        self.clients = []
        self.online = True

    def api(self, endpoint, data=None):
        if endpoint == "inbounds/list":
            return [{"id": 7, "tag": "inbound-443", "enable": True, "settings": {"clients": self.clients}}]
        if endpoint == "nodes/list":
            return self.nodes
        if endpoint == "nodes/add":
            self.assertEqual(data["tlsVerifyMode"], "verify")
            self.assertEqual(data["inboundTags"], ["inbound-443"])
            self.assertFalse(data["allowPrivateAddress"])
            self.assertEqual(data.pop("apiToken"), self.payload["token"])
            self.nodes.append(dict(data, id=3, hasApiToken=True))
            return self.nodes[0]
        if endpoint == "nodes/probe/3":
            return {"status": "online" if self.online else "offline"}
        raise AssertionError(endpoint)

    def register(self):
        with patch.object(panel.Panel, "api", side_effect=self.api):
            panel.register(self.master, self.node, False)

    def test_registration_readback_replay_and_offline(self):
        self.online = False
        with self.assertRaises(panel.Failure):
            self.register()
        self.online = True
        self.register()
        self.clients.append({"email": "already-assigned"})
        self.register()
        self.assertEqual(len(self.nodes), 1)
        self.nodes[0]["port"] = 2054
        with self.assertRaises(panel.Failure):
            self.register()
        self.assertEqual(len(self.nodes), 1)

    def test_nonempty_node_must_not_be_enrolled(self):
        self.clients.append({"email": "existing"})
        with self.assertRaises(panel.Failure):
            self.register()
        self.assertFalse(self.nodes)

    def test_dry_run_is_private_and_requires_restricted_files(self):
        def run():
            result = subprocess.run(["bash", "register-node.sh", "--dry-run", "--node-file", self.node,
                                     "--master-file", self.master], capture_output=True, text=True, check=False)
            for value in ("fixture-node-secret", "fixture-admin-secret", "/fixture/"):
                self.assertNotIn(value, result.stdout + result.stderr)
            return result.returncode
        self.assertEqual(run(), 0)
        self.node.chmod(0o644)
        self.assertNotEqual(run(), 0)
        self.node.chmod(0o600)
        with self.assertRaises(FileExistsError):
            panel.create(self.node, {})
        self.assertEqual(panel.read(self.node), self.payload)
        self.master.write_text(json.dumps({"url": "http://master.example.org/", "token": "fixture"}))
        self.assertNotEqual(run(), 0)

    def test_new_inbound_and_drift(self):
        generated = subprocess.CompletedProcess([], 0, "PrivateKey: " + "a"*43 +
                                                "\nPassword (PublicKey): " + "b"*43 + "\nHash32: unused")
        with patch.dict(os.environ, arch="amd64"), patch.object(panel.subprocess, "run", return_value=generated):
            row = panel.inbound("edge", 443, "test.example.org")
        self.assertEqual(panel.obj(row["settings"])["clients"], [])
        row.update(id=7, tag="inbound-443")
        for value in (row["streamSettings"], panel.obj(row["streamSettings"])):
            row["streamSettings"] = value
            self.assertEqual(panel.check_inbound([row], "edge", 443, "test.example.org"), row)
        with self.assertRaises(panel.Failure):
            panel.check_inbound([row], "edge", 444, "test.example.org")
        with self.assertRaises(panel.Failure):
            panel.check_inbound([row, row], "edge", 443, "test.example.org")

    def test_no_recreate_after_registration_or_ambiguous_lookup(self):
        with patch.object(panel, "STATE", self.node.parent), patch.dict(
            os.environ, name="edge", location="Test", host="node.example.org",
            panel_port="2053", xray_port="443", sni="test.example.org"
        ), patch.object(panel.Panel, "login"), patch.object(panel.Panel, "api") as api:
            panel.create(self.node.parent / "admin.json", {"basePath": "/fixture/"})
            for response in ([], None, {"error": "unavailable"}):
                api.reset_mock()
                api.return_value = response
                with self.assertRaises(panel.Failure):
                    panel.provision(False)
                api.assert_called_once_with("inbounds/list")
