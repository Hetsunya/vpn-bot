#!/usr/bin/env python3
"""Linux host backup. No live restore, repository initialization or automatic unlock."""
import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import fcntl
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import uuid

from state import COMMON, MASTER, RECEIVER, Database, archive_config, digest, panel, require, run, snapshot

TAG = "vpn-dr-v1"
HEX = "[0-9a-f]{64}"
WORK = Path("/run/vpn-dr")
CONF = Path("/etc/vpn-dr")


def log(event, **fields):
    print(json.dumps(dict(event=event, utc=datetime.now(timezone.utc).isoformat(), **fields)), flush=True)


def private(path):
    stat = path.lstat()
    require(stat.st_uid == os.geteuid() and stat.st_mode & 0o077 == 0 and not path.is_symlink(),
            "private_path_required")


@contextmanager
def lock(work):
    private(work)
    with (work / "lock").open("a") as stream:
        fcntl.flock(stream, fcntl.LOCK_EX | fcntl.LOCK_NB)
        yield


def inventory(kind):
    names = {"panel.db", "host.tar.gz"}
    if kind == "master":
        names.update({"proof", "postgres.dump"})
    return names


def make_bundle(folder, cfg, root, database=None):
    started = int(time.time())
    folder.mkdir(mode=0o700)
    kind = cfg["kind"]
    manifest = dict(format=1, host=cfg["host"], kind=kind, started=started, run=uuid.uuid4().hex,
                    key_version=cfg["key_version"], panel_version=cfg["panel_version"])
    if "binaries" in cfg:
        manifest["binaries"] = cfg["binaries"]
    if kind == "master":
        manifest.update(image=cfg["image"], revision=cfg["revision"], pg_image=cfg["pg_image"])
        manifest["pg"] = database.dump(folder, root / "opt/vpn-bot/migrations")
        manifest["pg_end"] = int(time.time())
    manifest["panel"] = snapshot(root / "etc/x-ui/x-ui.db", folder / "panel.db")
    manifest["panel_end"] = int(time.time())
    manifest["paths"] = archive_config(root, folder / "host.tar.gz", kind)
    manifest["files"] = {name: digest(folder / name) for name in inventory(kind)}
    manifest["finished"] = int(time.time())
    (folder / "manifest.json").write_text(json.dumps(manifest, sort_keys=True))
    return manifest


def validate(folder, host, kind):
    require(folder.is_dir() and not folder.is_symlink(), "invalid_bundle")
    names = inventory(kind)
    require({p.name for p in folder.iterdir()} == names | {"manifest.json"} and
            all(p.is_file() and not p.is_symlink() and p.stat().st_size for p in folder.iterdir()),
            "incomplete_bundle")
    m = json.loads((folder / "manifest.json").read_bytes())
    require(isinstance(m, dict) and {"format", "host", "kind", "run", "key_version", "panel_version",
            "started", "panel_end", "finished", "paths", "panel", "files"} <= m.keys(),
            "incomplete_manifest")
    require(m["format"] == 1 and m["host"] == host and m["kind"] == kind and
            kind in ("master", "receiver") and re.fullmatch("[0-9a-f]{32}", m["run"]) and
            m["key_version"] and m["panel_version"] == "3.13.5" and
            0 < m["started"] <= m.get("pg_end", m["panel_end"]) <= m["panel_end"] <= m["finished"]
            <= time.time() + 30, "manifest_invalid")
    if kind == "master":
        require({"pg_end", "pg", "image", "pg_image", "revision"} <= m.keys(), "incomplete_manifest")
        require(m["pg"]["schema"] == 9 and m["pg"]["major"] == 16 and len(m["pg"]["migrations"]) == 9
                and re.fullmatch("[0-9a-f]{40}", m["revision"]) and
                all(re.fullmatch(r"[a-z0-9./:_-]+@sha256:" + HEX, m[k]) for k in ("image", "pg_image")),
                "release_metadata")
    require(m["files"] == {p: digest(folder / p) for p in names}, "checksum")
    require(panel(folder / "panel.db") == m["panel"], "panel_inventory")
    with tarfile.open(folder / "host.tar.gz", "r:gz") as tar:
        required = COMMON + (MASTER if kind == "master" else RECEIVER)
        require(set(required) <= set(m["paths"]) <= set(tar.getnames()), "missing_configuration")
    return m


def age(m, limit):
    seconds = int(time.time()) - m["started"]
    require(0 <= seconds <= limit, "stale_or_clock_skew")
    return seconds


class Repository:
    def __init__(self, conf, cfg):
        for path in (conf, conf / "repository", conf / "password"):
            private(path)
        self.command = ("restic", "--no-cache", "--repository-file", conf / "repository",
                        "--password-file", conf / "password")
        self.cfg = cfg
        self.host = cfg["host"]
        require(re.fullmatch("[a-z][a-z0-9-]{0,40}", self.host) and cfg["kind"] in ("master", "receiver")
                and re.fullmatch(HEX, cfg["repository_id"]), "invalid_configuration")
        require(json.loads(self.exec("cat", "config"))["id"] == cfg["repository_id"], "wrong_repository")

    def exec(self, *args, cwd=None, timeout=100):
        env = {k: v for k, v in os.environ.items() if k in
               {"PATH", "HOME", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
                "AWS_DEFAULT_REGION", "SSH_AUTH_SOCK", "TMPDIR"}}
        env.update(TZ="UTC", GOMAXPROCS="2")
        return run(*self.command, *args, env=env, cwd=cwd, timeout=timeout)

    def snapshots(self):
        items = json.loads(self.exec("snapshots", "--json")) or []
        require(all(s["hostname"] == self.host and TAG in (s.get("tags") or [])
                    and re.fullmatch(HEX, s["id"]) for s in items), "mixed_repository")
        return sorted(items, key=lambda s: datetime.fromisoformat(s["time"]), reverse=True)

    def restore(self, dest, sid=None):
        require(not dest.exists() and not dest.is_symlink(), "destination_exists")
        private(dest.parent)
        items = self.snapshots()
        require(items and (sid is None or any(s["id"] == sid for s in items)), "snapshot_missing")
        sid = sid or items[0]["id"]
        dest.mkdir(mode=0o700)
        self.exec("restore", sid, "--target", dest)
        require([p.name for p in dest.iterdir()] == ["bundle"], "unexpected_paths")
        return validate(dest / "bundle", self.host, self.cfg["kind"])

    def publish(self, parent, expected):
        for attempt in range(3):
            try:
                self.exec("backup", "--host", self.host, "--tag", TAG, "bundle", cwd=parent)
                break
            except (subprocess.CalledProcessError, subprocess.TimeoutExpired) as e:
                if attempt == 2 or getattr(e, "returncode", 1) == 3:
                    raise
                log("upload_retry", attempt=attempt + 1)
                time.sleep(2 ** (attempt + 1))
        require(self.restore(parent / "readback") == expected, "readback_mismatch")

    def maintain(self, tmp, apply):
        cfg = self.cfg
        before = self.snapshots()
        require(len(before) >= 2, "too_few_snapshots")
        age(self.restore(tmp / "latest"), cfg["max_age"])
        policy = [cfg[k] for k in ("hours", "daily", "weekly", "monthly")]
        require(all(type(n) is int and 1 <= n <= 730 for n in policy) and policy[0] >= 24,
                "unsafe_retention")
        args = ["forget", "--group-by", "host", "--host", self.host, "--tag", TAG,
                "--keep-within", f"{policy[0]}h", "--keep-daily", str(policy[1]),
                "--keep-weekly", str(policy[2]), "--keep-monthly", str(policy[3])]
        plan = json.loads(self.exec(*args, "--dry-run", "--json"))
        removed = sum(len(group.get("remove") or []) for group in plan)
        log("retention_plan", snapshots=len(before), remove=removed)
        if apply and removed:
            require(cfg.get("allow_forget") is True and len(before) - removed >= 2, "retention_locked")
            self.exec("check", "--read-data", timeout=1800)
            require(self.snapshots() == before, "repository_changed")
            self.exec(*args)


def live(cfg):
    """Use only the existing running service and the unprivileged database owner."""
    require(run("/usr/local/x-ui/x-ui", "-v").decode().strip() == cfg["panel_version"], "panel_version")
    bins = [Path("/usr/local/x-ui/x-ui"), *Path("/usr/local/x-ui/bin").glob("xray-linux-*")]
    require(len(bins) >= 2, "xray_missing")
    cfg["binaries"] = {p.name: digest(p) for p in bins if p.is_file()}
    if cfg["kind"] == "receiver":
        return None
    root = Path("/opt/vpn-bot")
    project = cfg["project"]
    run(sys.executable, "-B", Path(__file__).resolve().parents[1] / "release_check.py",
        project, cfg["revision"], cfg["image"], "--live", cwd=root)
    ids = {}
    for service in ("bot", "postgres"):
        cid = run("docker", "compose", "-p", project, "-f", "docker-compose.yml",
                  "-f", "docker-compose.release.yml", "ps", "-q", service, cwd=root).decode().strip()
        ids[service] = json.loads(run("docker", "inspect", cid))[0]
    pg = ids["postgres"]
    require(cfg["pg_image"] in json.loads(run("docker", "image", "inspect", pg["Image"]))[0]["RepoDigests"],
            "pg_image_drift")
    env = dict(item.split("=", 1) for item in ids["bot"]["Config"]["Env"])
    return Database(pg["Id"], env["DB_USER"], env["DB_NAME"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["backup", "fresh", "check", "plan", "retain", "recover"])
    parser.add_argument("--snapshot")
    parser.add_argument("--target", type=Path)
    args = parser.parse_args()
    private(CONF)
    private(CONF / "host.json")
    if (CONF / "backend.env").exists() or (CONF / "backend.env").is_symlink():
        private(CONF / "backend.env")
    cfg = json.loads((CONF / "host.json").read_text())
    require(0 < cfg["max_age"] <= 86400, "invalid_max_age")
    require(cfg["panel_version"] == "3.13.5", "unqualified_panel")
    WORK.mkdir(mode=0o700, exist_ok=True)
    start = time.monotonic()
    with lock(WORK), tempfile.TemporaryDirectory(dir=WORK) as tmp:
        parent = Path(tmp)
        os.environ["TMPDIR"] = tmp
        repo = Repository(CONF, cfg)
        if args.action == "backup":
            repo.snapshots()
            folder = parent / "bundle"
            m = make_bundle(folder, cfg, Path("/"), live(cfg))
            validate(folder, cfg["host"], cfg["kind"])
            repo.publish(parent, m)
            log("verified", age=age(m, cfg["max_age"]), bytes=sum(p.stat().st_size for p in folder.iterdir()))
        elif args.action == "fresh":
            log("fresh", age=age(repo.restore(parent / "verify"), cfg["max_age"]))
        elif args.action == "check":
            repo.exec("check", "--read-data", timeout=1800)
        elif args.action == "recover":
            require(args.target and args.target.is_absolute() and args.snapshot, "explicit_target_and_id")
            repo.restore(args.target, args.snapshot)
        else:
            repo.maintain(parent, args.action == "retain")
    log("complete", action=args.action, duration_s=round(time.monotonic() - start, 2))


def interrupted(*_):
    raise InterruptedError()


if __name__ == "__main__":
    os.umask(0o077)
    signal.signal(signal.SIGTERM, interrupted)
    try:
        main()
    except BlockingIOError:
        log("locked")
        sys.exit(75)
    except Exception as error:
        # Child output, URLs, paths and provider errors can contain credentials.
        code = str(error) if type(error) is ValueError and re.fullmatch("[a-z_]+", str(error)) else type(error).__name__
        log("failed", reason=code)
        sys.exit(1)
