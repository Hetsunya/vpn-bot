"""Exercise the actual TLS listener against a private, synthetic echo upstream."""
import http.client
import json
from pathlib import Path
import ssl
import subprocess
import tempfile
import time
import uuid


def run(*args):
    return subprocess.check_output(args, text=True).strip()


def check(port, cert):
    ctx = ssl.create_default_context(cafile=str(cert))
    token = str(uuid.uuid4())

    def request(path, status, method="GET"):
        conn = http.client.HTTPSConnection("127.0.0.1", port, context=ctx, timeout=5)
        try:
            conn.request(method, path, headers={"X-Forwarded-For": "spoofed"})
            res = conn.getresponse()
            body = res.read()
            if res.status != status or res.getheader("Location"):
                raise RuntimeError(f"Expected {status}, got {res.status} for {method}")
            if status == 200:
                if body.decode() != path + "|https" or res.getheader("Cache-Control") != "no-store":
                    raise RuntimeError("Proxy rewrote the path or lost private response headers")
        finally:
            conn.close()

    for name in ("subscription", "connect"):
        path = "/" + name + "/" + token
        request(path, 200)
        request(path, 200)
        for method in ("HEAD", "POST", "PUT", "DELETE"):
            request(path, 405, method)
        request(path + "/more", 404)
        request("/" + name + "/" + "-" * 36, 404)
    for path in ("/", "/connect", "/healthz", "/workersz", "/livez", "/panel/api",
                 "/admin", "/webhook/cryptobot", "//connect/" + token, "/a/../connect/" + token, "/connect/%61" + token[1:]):
        request(path, 404)
    # Both paths must consume one shared per-IP budget.
    for index in range(24):
        conn = http.client.HTTPSConnection("127.0.0.1", port, context=ctx, timeout=5)
        try:
            conn.request("GET", ("/subscription/" if index % 2 else "/connect/") + token)
            res = conn.getresponse()
            res.read()
            if res.status == 429:
                return token
            if res.status != 200:
                raise RuntimeError("Unexpected throttle response")
        finally:
            conn.close()
    raise RuntimeError("Rate limiting missing")


def main():
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        cert = root / "fullchain.pem"
        subprocess.run(["openssl", "req", "-x509", "-nodes", "-newkey", "rsa:2048",
                        "-days", "1", "-subj", "/CN=127.0.0.1", "-addext",
                        "subjectAltName=IP:127.0.0.1", "-keyout", root / "privkey.pem",
                        "-out", cert], check=True, stderr=subprocess.DEVNULL)
        (root / "echo.conf").write_text("""
server {
    listen 127.0.0.1:8080;
    # Like Go, the fixture must not independently log the upstream bearer.
    # Leave logging defaults intact for the public template under test.
    access_log off;
    location / {
        if ($http_x_forwarded_for != $http_x_real_ip) { return 400; }
        add_header Cache-Control no-store;
        return 200 "$request_uri|$http_x_forwarded_proto";
    }
}
""")
        template = Path(__file__).with_name("nginx-staging.conf").resolve()
        name = "vpn-ingress-" + uuid.uuid4().hex
        run("docker", "run", "-d", "--name", name, "-p", "127.0.0.1::8443",
            "-v", f"{root}:/root/cert/ip:ro",
            "-v", f"{template}:/etc/nginx/conf.d/default.conf:ro",
            "-v", f"{root}/echo.conf:/etc/nginx/conf.d/echo.conf:ro", "nginx:alpine")
        try:
            ports = json.loads(run("docker", "inspect", name))[0]["NetworkSettings"]["Ports"]
            port = int(ports["8443/tcp"][0]["HostPort"])
            run("docker", "exec", name, "nginx", "-t")
            for attempt in range(20):
                try:
                    token = check(port, cert)
                    break
                except (ConnectionRefusedError, ConnectionResetError):
                    if attempt == 19:
                        raise
                    time.sleep(0.25)
            if token in subprocess.check_output(["docker", "logs", name],
                                                 stderr=subprocess.STDOUT, text=True):
                raise RuntimeError("Synthetic bearer in proxy logs")
            print("TLS, both reusable paths, methods, headers, isolation and throttle passed")
        finally:
            run("docker", "rm", "-f", name)


if __name__ == "__main__":
    main()
