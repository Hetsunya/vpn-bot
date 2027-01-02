"""Read-only staging smoke. Prompt for the feed URL on a private terminal."""
import argparse
from getpass import GetPassWarning, getpass
import html
import http.client
import re
import sys
import time
import warnings
from urllib.parse import urlsplit


def check(url, expected):
    base = urlsplit(url)
    match = re.fullmatch(r"/subscription/([a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12})", base.path)
    if (base.scheme != "https" or not base.hostname or base.username is not None
            or base.query or base.fragment or not match or expected < 1):
        raise ValueError("Invalid staging URL or expected count")
    for route in ("subscription", "connect", "connect", "healthz", "workersz", "admin"):
        private = route in ("subscription", "connect")
        path = "/" + route + ("/" + match[1] if private else "")
        conn = http.client.HTTPSConnection(base.hostname, base.port, timeout=10)
        try:
            conn.request("GET", path)
            res = conn.getresponse()
            print(route, res.status)
            if res.status != (200 if private else 404) or res.getheader("Location"):
                raise ValueError("Unexpected status or redirect")
            if private:
                body = res.read(1048577)
                if len(body) > 1048576 or res.getheader("Cache-Control") != "no-store":
                    raise ValueError("Response size or cache policy")
                text = body.decode()
                if route == "subscription":
                    rows = [urlsplit(line) for line in text.splitlines()]
                    if (len(rows) != expected or any(r.scheme != "vless" or not r.username
                            or not r.hostname or not r.port for r in rows)
                            or len({r.username for r in rows}) != 1
                            or len({(r.hostname, r.port) for r in rows}) != expected):
                        raise ValueError("Unexpected unified subscription")
                elif (res.getheader("Referrer-Policy") != "no-referrer"
                      or "default-src 'none'" not in (res.getheader("Content-Security-Policy") or "")
                      or url not in html.unescape(text) or "history.replaceState" in text
                      or "happ://add/" not in text or "vless://" in text):
                    raise ValueError("Guide privacy or import regression")
        finally:
            conn.close()
        time.sleep(0.55)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("count", type=int, help="number of approved locations")
    args = parser.parse_args()
    if not sys.stdin.isatty():
        sys.exit("Use a private terminal")
    try:
        warnings.simplefilter("error", GetPassWarning)
        check(getpass("Authorized public feed URL (hidden): "), args.count)
    except Exception:
        sys.exit("Public check failed. Check ingress, delivery diagnostics and approved targets.")
