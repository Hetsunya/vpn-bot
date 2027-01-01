"""Read-only preflight for an already provisioned, schema-compatible control host."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys


class CheckFailed(Exception):
    pass


def require(condition, message):
    if not condition:
        raise CheckFailed(message)


def validate(services, ref, revision, image):
    require(re.fullmatch(r"ghcr\.io/hetsunya/vpn-bot@sha256:[0-9a-f]{64}", ref)
            and re.fullmatch("[0-9a-f]{40}", revision), "Expected full GHCR digest and commit")
    bot, pg = services["bot"], services["postgres"]
    require(bot.get("image") == ref and not bot.get("build"), "Wrong image or build enabled")
    require(ref in image["RepoDigests"] and image["Config"]["Labels"].get(
        "org.opencontainers.image.revision") == revision, "Local image differs from approved release")
    ports = bot.get("ports", [])
    require(not pg.get("ports") and len(ports) == 1 and ports[0].get("host_ip") == "127.0.0.1"
            and ports[0]["target"] == 8080 and not any(s.get("network_mode") == "host"
            for s in (bot, pg)), "Database or HTTP exposure")
    env, admin = bot["environment"], pg["environment"]
    require(env["DB_USER"] and env["DB_PASSWORD"] and env["DB_USER"] != admin["POSTGRES_USER"]
            and env["DB_PASSWORD"] != admin["POSTGRES_PASSWORD"], "Separate application login required")
    require(env["MASTER_TOPOLOGY"] in ("combined", "remote-only") and env["MASTER_TARGETS"].strip()
            and env["MASTER_SUB_URL"].startswith("https://") and env["PUBLIC_BASE_URL"].startswith("https://"),
            "Missing native policy or HTTPS origin")


def output(*cmd):
    # Compose and Docker inspection include credentials. Never forward output on failure.
    return subprocess.run(cmd, check=True, capture_output=True, text=True, timeout=30).stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project")
    parser.add_argument("revision")
    parser.add_argument("digest", help="full ghcr.io/...@sha256:... from the reviewed CI publication")
    parser.add_argument("--live", action="store_true", help="also check the running containers")
    args = parser.parse_args()
    dc = ["docker", "compose", "-p", args.project, "-f", "docker-compose.yml",
          "-f", "docker-compose.release.yml"]
    require(output("git", "rev-parse", "HEAD").strip() == args.revision, "Checkout revision mismatch")
    require(not output("git", "status", "--porcelain", "--", "docker-compose.yml",
                       "docker-compose.release.yml", "migrations"), "Changed release inputs")
    services = json.loads(output(*dc, "config", "--format", "json"))["services"]
    image = json.loads(output("docker", "image", "inspect", args.digest))[0]
    validate(services, args.digest, args.revision, image)
    sql = "SELECT version,checksum FROM schema_migrations ORDER BY version"
    rows = output(*dc, "exec", "-T", "postgres", "sh", "-c",
                  'exec psql -X -w -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -v ON_ERROR_STOP=1 -c "$1"',
                  "check", sql)
    files = sorted(Path("migrations").glob("*.up.sql"))
    expected = [f.name + "|" + hashlib.sha256(f.read_bytes().replace(b"\r\n", b"\n")).hexdigest()
                for f in files]
    require(expected and rows.splitlines() == expected, "Schema mismatch. Use the rehearsed migration procedure")
    if args.live:
        for name in ("postgres", "bot"):
            ids = output(*dc, "ps", "-q", name).splitlines()
            require(len(ids) == 1, "Expected exactly one running container per service")
            current = json.loads(output("docker", "inspect", ids[0]))[0]
            require(current["State"]["Health"]["Status"] == "healthy", "Container unhealthy")
            bindings = current["NetworkSettings"]["Ports"] or {}
            if name == "postgres":
                require(not any(bindings.values()), "PostgreSQL port published")
                continue
            require(current["Image"] == image["Id"] and current["Config"]["Image"] == args.digest,
                    "Running image drift")
            require([v["HostIp"] for values in bindings.values() if values for v in values]
                    == ["127.0.0.1"], "Unexpected HTTP binding")
            actual = dict(item.split("=", 1) for item in current["Config"]["Env"])
            require(all(actual.get(k) == v for k, v in services["bot"]["environment"].items()),
                    "Bot runtime environment drift")
    print("Release checks passed", "including live state" if args.live else "before deployment")


if __name__ == "__main__":
    try:
        main()
    except CheckFailed as exc:
        sys.exit(str(exc))
    except Exception:
        sys.exit("Release check failed. Verify checkout, Compose inputs, image, history and live state.")
