"""Private JSON and HTTPS operations for the Bash node tools. No raw errors or response dumps."""
import fcntl
import http.client
import ipaddress
import json
import os
import re
import secrets
import socket
import sqlite3
import ssl
import stat
import subprocess
import sys
import tempfile
import time
from http.cookies import SimpleCookie
from pathlib import Path
from urllib.parse import urlencode, urlsplit

STATE = Path("/etc/vpn-node")
HOME = Path("/usr/local/x-ui")
DB = Path("/etc/x-ui/x-ui.db")


class Failure(Exception):
    pass


def require(ok, message):
    if not ok:
        raise Failure(message)


def read(path):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.geteuid() and not info.st_mode & 0o077,
            "Credential files must be owned by the caller with mode 0600 and no symlinks.")
    with path.open() as f:
        return json.load(f)


def create(path, value):
    # A crash cannot leave a truncated credential or replace an existing one.
    with tempfile.NamedTemporaryFile(dir=path.parent, mode="w") as f:
        json.dump(value, f)
        f.flush()
        os.fsync(f.fileno())
        os.link(f.name, path)


def preflight(ip, host, sni):
    addr = ipaddress.IPv4Address(ip)
    require(addr.is_global and not addr.is_multicast, "A public IPv4 address is required.")
    addresses = {v[4][0] for v in socket.getaddrinfo(host, 443, type=socket.SOCK_STREAM)}
    require(addresses == {ip}, "Panel DNS must resolve only to the node IPv4 for HTTP-01.")
    ctx = ssl.create_default_context()
    ctx.set_alpn_protocols(["h2"])
    with socket.create_connection((sni, 443), timeout=10) as raw:
        with ctx.wrap_socket(raw, server_hostname=sni) as tls:
            require(tls.version() == "TLSv1.3" and tls.selected_alpn_protocol() == "h2",
                    "REALITY target must support verified TLS 1.3 and HTTP/2.")


def initialize():
    # The panel CLI accepts passwords only in argv. Seed just the empty,
    # offline v3.13.5 SQLite install so no password appears in ps or journald.
    import bcrypt

    path = STATE / "admin.json"
    if not path.exists():
        require(not DB.exists(), "Existing database without bootstrap credentials. Refusing adoption.")
        create(path, {"username": secrets.token_hex(10), "password": secrets.token_urlsafe(32),
                      "basePath": "/" + secrets.token_hex(16) + "/"})
    admin = read(path)
    if not DB.exists():
        require(not (STATE / "initialized").exists(), "Missing panel database. Restore before retrying.")
        DB.parent.mkdir(mode=0o700, exist_ok=True)
        subprocess.run([HOME / "x-ui", "migrate"], cwd=HOME, check=True,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=90)
    settings = {"webPort": os.environ["panel_port"], "webBasePath": admin["basePath"],
                "webListen": "0.0.0.0", "subEnable": "false",
                "webCertFile": str(STATE / "tls/fullchain.pem"),
                "webKeyFile": str(STATE / "tls/privkey.pem")}
    with sqlite3.connect(f"file:{DB}?mode=rw", uri=True) as db:
        db.execute("BEGIN IMMEDIATE")
        rows = db.execute("SELECT username, password FROM users").fetchall()
        if rows:
            require(len(rows) == 1 and rows[0][0] == admin["username"]
                    and bcrypt.checkpw(admin["password"].encode(), rows[0][1].encode()),
                    "Existing administrator differs. Refusing replacement.")
            stored = dict(db.execute("SELECT key, value FROM settings"))
            require(settings.items() <= stored.items(), "Panel settings changed. Review the existing install.")
        else:
            require(not (STATE / "initialized").exists()
                    and not db.execute("SELECT 1 FROM inbounds LIMIT 1").fetchone(),
                    "Unexpected non-empty installation. Restore the original database.")
            hashed = bcrypt.hashpw(admin["password"].encode(), bcrypt.gensalt()).decode()
            db.execute("INSERT INTO users(username,password) VALUES (?,?)", (admin["username"], hashed))
            db.executemany("INSERT INTO settings(key,value) VALUES (?,?)", settings.items())
    (STATE / "initialized").touch()


class Panel:
    def __init__(self, host, port, prefix, token=None, local=False):
        require(host and 0 < port <= 65535 and re.fullmatch(r"/(?:[A-Za-z0-9._~-]+/)*", prefix)
                and ".." not in prefix and not re.search(r"[\s/@?#]", host), "Invalid panel address or base path.")
        self.host, self.port, self.prefix = host, port, prefix
        self.headers = {"Accept": "application/json"}
        self.cookies = SimpleCookie()
        self.local = local
        if token is not None:
            require(isinstance(token, str) and token.strip(), "Empty API token.")
            self.headers["Authorization"] = "Bearer " + token

    def request(self, path, data=None, form=False):
        headers = self.headers.copy()
        body = None
        if data is not None:
            body = urlencode(data).encode() if form else json.dumps(data).encode()
            headers["Content-Type"] = "application/x-www-form-urlencoded" if form else "application/json"
        if self.cookies:
            headers["Cookie"] = "; ".join(f"{k}={v.value}" for k, v in self.cookies.items())
        conn = http.client.HTTPSConnection(self.host, self.port, timeout=25)
        try:
            if self.local:
                raw = socket.create_connection(("127.0.0.1", self.port), timeout=5)
                conn.sock = ssl.create_default_context().wrap_socket(raw, server_hostname=self.host)
            conn.request("GET" if body is None else "POST", self.prefix + path, body, headers)
            response = conn.getresponse()
            require(response.status == 200, f"Panel HTTP {response.status}. Check prefix, scope and session.")
            for cookie in response.headers.get_all("Set-Cookie", []):
                self.cookies.load(cookie)
            raw = response.read(8 * 1024 * 1024 + 1)
            require(len(raw) <= 8 * 1024 * 1024, "Panel reply too large.")
            if not path:
                return raw
            reply = json.loads(raw)
            require(reply.get("success") is True, "Panel rejected request. Check access, version and panel state.")
            return reply.get("obj")
        finally:
            conn.close()

    def login(self, admin):
        for attempt in range(30):
            try:
                page = self.request("")
                break
            except ConnectionRefusedError:
                if attempt == 29:
                    raise Failure("Panel did not start. Check systemctl status x-ui.") from None
                time.sleep(1)
        match = re.search(rb'<meta\s+name="csrf-token"\s+content="([^"]+)"', page)
        require(match, "Missing login form CSRF token.")
        self.headers["X-CSRF-Token"] = match[1].decode()
        self.request("login", {k: admin[k] for k in ("username", "password")}, form=True)
        token = self.request("csrf-token")
        require(isinstance(token, str) and token, "Missing authenticated CSRF token.")
        self.headers["X-CSRF-Token"] = token

    def api(self, path, data=None):
        return self.request("panel/api/" + path, data)


def inbound(name, port, sni):
    result = subprocess.run([HOME / "bin" / ("xray-linux-" + os.environ["arch"]), "x25519"],
                            capture_output=True, text=True, check=True, timeout=10)
    keys = dict(line.split(": ", 1) for line in result.stdout.splitlines())
    private, public = keys["PrivateKey"], keys["Password (PublicKey)"]
    require(all(re.fullmatch(r"[\w-]{43}", k) for k in (private, public)), "Invalid Xray key output.")
    reality = {"target": sni + ":443", "serverNames": [sni], "shortIds": [secrets.token_hex(8)],
               "privateKey": private, "settings": {"publicKey": public, "fingerprint": "chrome",
                                                    "serverName": sni, "spiderX": "/"}}
    return {"remark": name, "protocol": "vless", "enable": True, "port": port, "listen": "0.0.0.0",
            "settings": json.dumps({"decryption": "none", "clients": []}),
            "streamSettings": json.dumps({"network": "tcp", "security": "reality", "realitySettings": reality}),
            "sniffing": json.dumps({"enabled": True, "destOverride": ["http", "tls", "quic"], "routeOnly": True})}


def obj(value):
    return json.loads(value) if isinstance(value, str) else value


def check_inbound(rows, name, port, sni):
    require(isinstance(rows, list) and len(rows) == 1, "Expected one dedicated inbound. Review panel manually.")
    row = rows[0]
    stream = obj(row["streamSettings"])
    reality = stream["realitySettings"]
    require(row["remark"] == name and row["protocol"] == "vless" and row["port"] == port and row["enable"]
            and row["id"] > 0 and row["tag"] and stream["network"] == "tcp" and stream["security"] == "reality"
            and reality["serverNames"][0] == sni and reality["target"] == sni + ":443"
            and reality["settings"]["publicKey"] and reality["shortIds"][0],
            "Existing inbound differs. No automatic edits or key rotation.")
    return row

def provision(check_only):
    admin = read(STATE / "admin.json")
    name, host, sni = (os.environ[k] for k in ("name", "host", "sni"))
    port, xray = int(os.environ["panel_port"]), int(os.environ["xray_port"])
    panel = Panel(host, port, admin["basePath"], local=True)
    panel.login(admin)
    path = STATE / "node.json"
    rows = panel.api("inbounds/list")
    if rows == [] and not check_only and not path.exists():
        panel.api("inbounds/add", inbound(name, xray, sni))
        rows = panel.api("inbounds/list")
    row = check_inbound(rows, name, xray, sni)
    expected = {"name": name, "remark": os.environ["location"], "address": host, "port": port,
                "basePath": admin["basePath"], "tag": row["tag"], "inboundId": row["id"]}
    tokens = panel.api("setting/apiTokens")
    label = "vpn-node-sync"
    if not path.exists() and not check_only:
        require(not any(t["name"] == label for t in tokens),
                "Existing sync token has no local file. Recover it manually. No token was rotated.")
        token = panel.api("setting/apiTokens/create", {"name": label, "scope": "node-sync"})
        require(token.get("token") and token["scope"] == "node-sync", "Check sync token in panel.")
        create(path, dict(expected, token=token["token"]))
    saved = read(path)
    require(expected.items() <= saved.items(), "Registration file and panel disagree.")
    sync = Panel(host, port, saved["basePath"], saved["token"], local=True)
    require(any(r["tag"] == row["tag"] for r in sync.api("inbounds/list")), "Sync token test failed.")
    print(f"Panel TLS, login and node-sync verified. Inbound ID {row['id']}.")


def register(master_file, node_file, dry):
    with master_file.open("rb") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        master = read(master_file)
        node = read(node_file)
        url = urlsplit(master["url"])
        require(url.scheme == "https" and not (url.username or url.password or url.query or url.fragment),
                "Master requires an HTTPS URL without embedded credentials.")
        panel = Panel(url.hostname, url.port or 443, url.path or "/", master["token"])
        remote = Panel(node["address"], node["port"], node["basePath"], node["token"])
        require((remote.host, remote.port) != (panel.host, panel.port) and node["tag"] and node["name"],
                "Expected a distinct node endpoint, name and inbound tag.")
        desired = {k: node[k] for k in ("name", "remark", "address", "port", "basePath")}
        desired.update(scheme="https", tlsVerifyMode="verify", enable=True, allowPrivateAddress=False,
                       inboundSyncMode="selected", inboundTags=[node["tag"]])
        if dry:
            print("DRY RUN: protected files validated. Would verify node access and register one selected tag.")
            return
        rows = remote.api("inbounds/list")
        require(isinstance(rows, list) and len(rows) == 1 and rows[0]["tag"] == node["tag"]
                and rows[0]["id"] == node["inboundId"] and rows[0]["enable"],
                "Remote inbound changed. Check the protected registration file.")
        nodes = panel.api("nodes/list")
        require(isinstance(nodes, list), "Unexpected master node list.")
        matches = [n for n in nodes if n["name"] == node["name"] or
                   (n["address"], n["port"]) == (remote.host, remote.port)]
        if not matches:
            require(obj(rows[0]["settings"]).get("clients") == [] and not rows[0].get("clientStats"),
                    "Refusing to enroll a node with existing clients. Inspect manually.")
            panel.api("nodes/add", dict(desired, apiToken=node["token"]))
            matches = [n for n in panel.api("nodes/list") if n["name"] == node["name"]]
        require(len(matches) == 1 and not matches[0].get("transitive") and matches[0].get("hasApiToken")
                and all(matches[0].get(k) == v for k, v in desired.items()),
                "Master node mismatch. Inspect Nodes before retrying. No existing record was modified.")
        probe = panel.api("nodes/probe/" + str(int(matches[0]["id"])), {})
        require(probe["status"] == "online", "Master saved the node but its probe is offline. Check controller reachability.")
        print("One verified master registration. Check inbound adoption and client sync separately.")


if __name__ == "__main__":
    os.umask(0o077)
    try:
        op = sys.argv[1]
        if op == "preflight":
            preflight(*sys.argv[2:])
        elif op == "init":
            initialize()
        elif op in ("check", "provision"):
            provision(op == "check")
        elif op in ("plan", "register"):
            register(Path(sys.argv[2]), Path(sys.argv[3]), op == "plan")
        else:
            raise Failure("Unknown operation.")
    except Failure as exc:
        sys.exit(str(exc))
    except ssl.SSLCertVerificationError:
        sys.exit("TLS verification failed. Check hostname, CA chain and clock.")
    except Exception as exc:
        sys.exit(f"Node operation failed ({type(exc).__name__}). Check files, network and pinned API version.")
