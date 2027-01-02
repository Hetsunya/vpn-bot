"""Capture the two authorities independently. Never start a restored panel."""
from contextlib import closing, contextmanager
import hashlib
import json
from pathlib import Path
import re
import sqlite3
import subprocess
import tarfile
import time


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def run(*args, data=None, cwd=None, timeout=100, env=None):
    return subprocess.run(args, input=data, capture_output=True, check=True, cwd=cwd,
                          timeout=timeout, env=env).stdout


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def panel(path):
    with closing(sqlite3.connect(path.resolve().as_uri() + "?mode=ro&immutable=1", uri=True)) as db:
        require(db.execute("pragma integrity_check").fetchall() == [("ok",)], "sqlite_integrity")
        tables = ("clients", "client_inbounds", "inbounds", "nodes", "settings",
                  "node_pending_client_deletes", "node_pending_inbound_deletes",
                  "node_pending_replica_retirements")
        return {t: db.execute("select count(*) from " + t).fetchone()[0] for t in tables}


def snapshot(source, target):
    require(not target.exists(), "target_exists")
    with closing(sqlite3.connect(source.resolve().as_uri() + "?mode=ro", uri=True)) as src:
        with closing(sqlite3.connect(target)) as dst:
            src.backup(dst)
            dst.execute("pragma journal_mode=delete")
    return panel(target)


TABLES = ("schema_migrations", "servers", "users", "subscriptions", "node_clients",
          "subscription_actions", "payments", "payment_applications", "payment_receipts",
          "settlement_cursor", "settlement_review", "settlement_evidence")
# The aggregate is inside the encrypted package. Hash complete rows in deterministic order.
PROOF = "SET TIME ZONE 'UTC';\n" + "\n".join(
    f"""select '{t}',count(*),encode(sha256(convert_to(coalesce(string_agg(h,'' order by h collate "C"),''),'UTF8')),'hex')
    from (select encode(sha256(convert_to(to_jsonb(r)::text,'UTF8')),'hex') h from public.{t} r) x;"""
    for t in TABLES)
PROOF += """
select version,checksum from schema_migrations order by version;
select current_user, current_setting('server_version_num')::integer / 10000,
       rolcanlogin and not (rolsuper or rolcreatedb or rolcreaterole or rolreplication or rolbypassrls)
       and has_schema_privilege('public','USAGE') and has_schema_privilege('public','CREATE')
       and not exists(select from pg_tables where schemaname='public' and tableowner<>current_user)
from pg_roles where rolname=current_user;
"""


class Database:
    def __init__(self, container, user, name):
        require(all(re.fullmatch("[a-z_][a-z0-9_]{0,62}", x) for x in (user, name)), "database_names")
        self.container, self.user, self.name = container, user, name
        self.cmd = ["docker", "exec", "-i", container]
        self.login = ["-w", "-U", user, "-d", name]
        self.psql = self.cmd + ["psql", "-XqAt", "-v", "ON_ERROR_STOP=1"] + self.login

    def query(self, sql):
        return run(*self.psql, data=sql.encode()).decode().strip()

    def dump(self, folder, migrations):
        # Keep one read-only snapshot for both pg_dump and the independent row proof.
        with subprocess.Popen(self.psql, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                              stderr=subprocess.DEVNULL) as p:
            try:
                p.stdin.write(b"begin isolation level repeatable read read only;\n"
                              b"set idle_in_transaction_session_timeout='120s';\n"
                              b"select pg_export_snapshot();\n")
                p.stdin.flush()
                sid = p.stdout.readline().strip().decode()
                require(re.fullmatch("[A-Fa-f0-9-]+", sid), "export_snapshot")
                archive = run(*self.cmd, "pg_dump", *self.login, "-Fc", "--no-acl", "--snapshot", sid)
                proof, _ = p.communicate((PROOF + "commit;\n").encode(), timeout=60)
                require(p.returncode == 0, "row_proof")
            finally:
                if p.poll() is None:
                    p.kill()
        run(*self.cmd, "pg_restore", "-f", "/dev/null", data=archive)
        files = sorted(migrations.glob("*.up.sql"))
        schema = [f.name + "|" + hashlib.sha256(f.read_bytes().replace(b"\r\n", b"\n")).hexdigest()
                  for f in files]
        lines = proof.decode().splitlines()
        require(len(files) == 9 and lines[len(TABLES):-1] == schema, "migration_mismatch")
        require(lines[-1] == self.user + "|16|t", "ownership_or_version")
        (folder / "postgres.dump").write_bytes(archive)
        (folder / "proof").write_bytes(proof)
        return dict(role=self.user, database=self.name, major=16, schema=9, migrations=schema)

    def restore(self, folder):
        run(*self.cmd, "pg_restore", *self.login, "--no-owner", "--no-acl", "--exit-on-error",
            "--single-transaction", data=(folder / "postgres.dump").read_bytes())
        require(self.query(PROOF) == (folder / "proof").read_text().strip(), "row_or_migration_drift")


@contextmanager
def sandbox(image, user, name):
    """Only restore into a newly allocated container with no network or persistent data."""
    require(re.fullmatch(r"(?:[a-z0-9./:_-]+@)?sha256:[a-f0-9]{64}", image), "pin_postgres")
    require(user != "postgres" and name not in ("postgres", "template0", "template1"), "reserved")
    cid = run("docker", "run", "--pull=never", "--network", "none", "-d", "--rm",
              "--tmpfs", "/var/lib/postgresql/data:rw,nosuid,nodev,size=512m",
              "-e", "POSTGRES_HOST_AUTH_METHOD=trust", image, "postgres", "-c",
              "listen_addresses=127.0.0.1").decode().strip()
    require(re.fullmatch("[0-9a-f]{64}", cid), "unexpected_container")
    try:
        db = Database(cid, user, name)
        for _ in range(60):
            try:
                run(*db.cmd, "pg_isready", "-h", "127.0.0.1", "-U", "postgres")
                break
            except subprocess.CalledProcessError:
                time.sleep(0.5)
        else:
            raise TimeoutError()
        run(*db.cmd, "psql", "-Xq", "-v", "ON_ERROR_STOP=1", "-U", "postgres",
            data=f'CREATE ROLE "{user}" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;\n'
                 f'CREATE DATABASE "{name}" OWNER "{user}";\n'.encode())
        yield db
    finally:
        run("docker", "rm", "-f", cid)


COMMON = ["usr/local/x-ui/bin/config.json", "etc/systemd/system", "etc/default/ufw", "etc/ufw",
          "etc/ssh/sshd_config", "etc/os-release"]
MASTER = ["opt/vpn-bot/" + f for f in (".env", "docker-compose.yml", "docker-compose.release.yml",
                                       "migrations", "deploy")]
MASTER += ["etc/nginx", "root/cert/ip", "root/.acme.sh", "var/spool/cron/crontabs/root"]
RECEIVER = ["etc/vpn-node"]
OPTIONAL = ["etc/x-ui/install-result.env", "etc/ssh/sshd_config.d", "etc/docker/daemon.json",
            "etc/cron.d", "etc/sysctl.d", "usr/local/lib/vpn-dr"]


def archive_config(root, target, kind):
    paths = COMMON + (MASTER if kind == "master" else RECEIVER)
    paths += [p for p in OPTIONAL if (root / p).exists()]
    for p in ["etc/systemd/system/x-ui.service", "etc/ufw/user.rules", "etc/ufw/user6.rules"]:
        require((root / p).is_file(), "missing_configuration")
    tls = root / ("root/cert/ip" if kind == "master" else "etc/vpn-node/tls")
    for filename in ("privkey.pem", "fullchain.pem"):
        key = tls / filename
        tree = root / ("root/cert/ip" if kind == "master" else "etc/vpn-node")
        require(not tree.is_symlink() and key.resolve().is_relative_to(tree.resolve()) and key.is_file()
                and key.stat().st_size, "missing_tls_material")
    if kind == "receiver":
        for p in ("config", "admin.json", "node.json", "renew.sh", "tls"):
            require((root / "etc/vpn-node" / p).exists(), "missing_receiver")
    with tarfile.open(target, "x:gz", compresslevel=2, dereference=False) as tar:
        for path in paths:
            tar.add(root / path, arcname=path, filter=lambda item: None if
                    item.name in ("etc/vpn-node/lego", "etc/vpn-node/renew.lock") else item)
    return paths
