import copy
import unittest
from unittest.mock import patch

from check_public import check

from release_check import validate, CheckFailed


class ReleaseCheck(unittest.TestCase):
    def test_isolated_release(self):
        ref = "ghcr.io/hetsunya/vpn-bot@sha256:" + "a" * 64
        rev = "b" * 40
        image = {"RepoDigests": [ref], "Config": {"Labels": {"org.opencontainers.image.revision": rev}}}
        bot = {"image": ref, "ports": [{"host_ip": "127.0.0.1", "target": 8080}],
               "environment": {"DB_USER": "app", "DB_PASSWORD": "sample", "MASTER_TARGETS": "2=ams.example:443",
                               "MASTER_TOPOLOGY": "remote-only", "MASTER_SUB_URL": "https://master.example/sub",
                               "PUBLIC_BASE_URL": "https://vpn.example"}}
        services = {"bot": bot, "postgres": {"environment": {"POSTGRES_USER": "admin", "POSTGRES_PASSWORD": "fixture"}}}
        validate(services, ref, rev, image)
        for key, field, value in (("bot", "image", "latest"), ("bot", "build", "."),
                                  ("bot", "network_mode", "host"), ("postgres", "ports", [5432]),
                                  ("bot", "ports", [{"target": 8080, "host_ip": "0.0.0.0"}])):
            bad = copy.deepcopy(services)
            bad[key][field] = value
            with self.assertRaises(CheckFailed):
                validate(bad, ref, rev, image)
        with self.assertRaises(CheckFailed):
            validate(services, ref, "c" * 40, image)
        for key, value in (("DB_USER", "admin"), ("DB_PASSWORD", "fixture"), ("MASTER_TARGETS", ""),
                           ("MASTER_TOPOLOGY", ""), ("PUBLIC_BASE_URL", "http://vpn.example")):
            bad = copy.deepcopy(services)
            bad["bot"]["environment"][key] = value
            with self.assertRaises(CheckFailed):
                validate(bad, ref, rev, image)

    @patch("check_public.time.sleep")
    @patch("check_public.http.client.HTTPSConnection")
    def test_public_smoke(self, connection, _sleep):
        url = "https://vpn.example:8443/subscription/00000000-0000-4000-8000-000000000042"
        response = connection.return_value.getresponse.return_value
        response.getheader.side_effect = {"Cache-Control": "no-store", "Referrer-Policy": "no-referrer",
                                          "Content-Security-Policy": "default-src 'none'"}.get
        guide = (url + " happ://add/").encode()
        response.read.side_effect = [b"vless://id@one.example:443\nvless://id@two.example:443", guide, guide]
        routes = [200, 200, 200, 404, 404, 404]
        calls = []

        def request(method, path):
            calls.append((method, path))
            response.status = routes.pop(0)
        connection.return_value.request.side_effect = request
        check(url, 2)
        self.assertEqual(calls[1], calls[2])
        self.assertTrue(calls[1][1].startswith("/connect/"))
        routes.append(503)
        with self.assertRaises(ValueError):
            check(url, 2)
        with self.assertRaises(ValueError):
            check(url.replace("https:", "http:"), 2)
