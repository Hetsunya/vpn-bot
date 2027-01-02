"""Synthetic Linux drill. Requires pre-pulled images, checksum-verified panel and restic."""
from contextlib import contextmanager, closing
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tarfile
import tempfile
import time
import uuid

import assess
from backup import Repository, log, make_bundle, validate
from state import COMMON, MASTER, PROOF, require, run, sandbox

BASE = Path(__file__).resolve().parents[2]
REV = "680aaeff30e1a40ca646fd0c0320395818e5551e"
BOT = "ghcr.io/hetsunya/vpn-bot@sha256:f1821c59a2ae9ee879a2cb7ba3f2a7b84f798973f8cb85b41283cfaede8ae389"
CANDIDATE = "ghcr.io/hetsunya/vpn-bot@sha256:4fbbeddddffbb9775af09f49e4d25abaa0d38b6f4b3785984dc8b5e7c9f5e999"
TARGETS = "1=fra.example:443,2=ams.example:443"
ADMIN = "https://127.0.0.1:2053/manage"
SUB = "https://127.0.0.1:2096/sub"
CATALOG = hashlib.sha256(f"combined|{TARGETS}|{ADMIN}|{SUB}[1]".encode()).hexdigest()
ENV = ["BOT_TOKEN=synthetic", "BOT_USERNAME=fixture_bot", "CRYPTO_ENABLED=false",
       "DB_HOST=127.0.0.1", "DB_NAME=vpn", "DB_USER=owner", "DB_PASSWORD=synthetic",
       "DB_SSL_MODE=disable", "DB_PORT=5432", "DEFAULT_SUB_PRICE=1.00",
       "PUBLIC_BASE_URL=https://vpn.example:8443", "MASTER_TOPOLOGY=combined",
       "MASTER_TARGETS=" + TARGETS, "MASTER_SUB_URL=" + SUB, "WEBHOOK_ADDR=:8080",
       "PANEL_KEY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="]
CLIENT = str(uuid.uuid4())
TOKEN = str(uuid.uuid4())
DEADLINE = (int(time.time()) + 86400) * 1000
CONFIRMED = [["cryptobot", "fixture", "42"]]
POLICY = dict(node=dict(id=1, address="ams.example", port=2053),
              targets={"1": dict(node=None, host="fra.example", port=443),
                       "2": dict(node=1, host="ams.example", port=443)})


def write(root, path, value="fixture"):
    dest = root / path
    dest.parent.mkdir(parents=True, exist_ok=True)
    dest.write_text(value)


@contextmanager
def fixture(root, binary, pg):
    for p in COMMON + MASTER + ["etc/systemd/system/x-ui.service", "etc/ufw/user.rules",
                               "etc/ufw/user6.rules", "etc/vpn-node/config", "etc/vpn-node/admin.json",
                               "etc/vpn-node/node.json", "etc/vpn-node/renew.sh", "etc/vpn-node/tls/privkey.pem",
                               "etc/vpn-node/tls/fullchain.pem"]:
        if p not in ("etc/systemd/system", "etc/ufw", "etc/nginx", "root/cert/ip",
                     "opt/vpn-bot/migrations", "opt/vpn-bot/deploy"):
            write(root, p)
    shutil.copytree(BASE / "migrations", root / "opt/vpn-bot/migrations")
    write(root, "opt/vpn-bot/deploy/version", REV)
    write(root, "etc/nginx/conf.d/default.conf", (BASE / "deploy/nginx-staging.conf").read_text())
    cert = root / "root/cert/ip"
    cert.mkdir(parents=True)
    run("openssl", "req", "-x509", "-nodes", "-newkey", "rsa:2048", "-days", "1",
        "-subj", "/CN=vpn.example", "-keyout", cert / "privkey.pem", "-out", cert / "fullchain.pem")
    panel = root / "etc/x-ui"
    panel.mkdir()
    run("docker", "run", "--pull=never", "--network", "none", "--rm", "--user", str(os.getuid()),
        "-v", f"{panel}:/etc/x-ui", "-v", f"{binary}:/x-ui:ro", "-w", "/tmp",
        "ubuntu:24.04", "/x-ui", "migrate")
    with closing(sqlite3.connect(panel / "x-ui.db")) as db:
        db.execute("pragma journal_mode=WAL")
        db.execute("insert or replace into settings(key,value) values('webPort','2053')")
        db.execute("insert into clients(id,email,uuid,sub_id,expiry_time,enable) values(1,'fixture',?,'private',?,1)",
                   (CLIENT, DEADLINE))
        db.execute("""insert into nodes(id,name,address,port,api_token,enable,guid)
                   values(1,'receiver','ams.example',2053,'fixture',1,'fixture')""")
        links = []
        for i, host in enumerate(["fra.example", "ams.example"], start=1):
            stream = dict(network="tcp", security="reality", realitySettings=dict(
                privateKey=f"private{i}", settings=dict(publicKey=f"public{i}"), shortIds=["abcd"],
                target="example.org:443", serverNames=["example.org"]))
            db.execute("""insert into inbounds(id,port,protocol,tag,enable,node_id,stream_settings)
                       values(?,443,'vless',?,1,?,?)""",
                       (i, host, None if i == 1 else 1, json.dumps(stream)))
            db.execute("insert into client_inbounds(client_id,inbound_id) values(1,?)", (i,))
            links.append(f"vless://{CLIENT}@{host}:443?type=tcp&security=reality&pbk=public{i}"
                         "&sid=abcd&sni=example.org&encryption=none")
        db.commit()
    with sandbox(pg, "owner", "vpn") as db:
        init = dict(Name="fixture", PanelURL=ADMIN, PanelUsername="synthetic",
                    PanelPassword="fake", InboundIDs=[1])
        run(*bot(db), "--rm", "-i", BOT, "-init-controller", data=json.dumps(init).encode())
        feed = "\n".join(links)
        db.query(f"""
        insert into users(tg_id) values(42);
        insert into subscriptions(user_tg_id,client_email,panel_client_id,subscription_token,subscription_url,expires_at)
        values(42,'fixture','{CLIENT}','{TOKEN}','https://vpn.example:8443/subscription/{TOKEN}',
               to_timestamp({DEADLINE}/1000) at time zone 'UTC');
        update node_clients set client_email='fixture', native_id='private',status='provisioned',
          config_uri='{feed}',delivered_until=to_timestamp({DEADLINE}/1000),validated_at=now(),
          delivered_revision=desired_revision,pending_since=null,catalog_id='{CATALOG}',next_sync_at=now();
        insert into payments(user_tg_id,provider,provider_account,invoice_id,amount,asset,status,duration_days,order_version)
        values(42,'cryptobot','fixture','42',1,'USD','applied',30,1);
        insert into payment_applications(payment_id,subscription_id,sync_status)
        select p.id,s.id,'synced' from payments p,subscriptions s;
        insert into settlement_evidence(payment_id,provider,account,invoice,user_tg_id,amount,asset,term_days,paid_through,order_version)
        select p.id,p.provider,p.provider_account,p.invoice_id,p.user_tg_id,p.amount,p.asset,30,s.expires_at,1
        from payments p,subscriptions s;
        insert into settlement_review(provider,account,invoice,reason)
        select 'cryptobot','fixture',i::text,case when i=1 then 'historical' else 'unmatched' end
        from generate_series(1,40) i;
        """)
        yield db


def bot(db):
    return ["docker", "run", "--pull=never", "--network", "container:" + db.container, "--read-only",
            "--cap-drop=ALL", "--security-opt=no-new-privileges"] + [x for e in ENV for x in ("-e", e)]


@contextmanager
def process(*command):
    cid = run(*command).decode().strip()
    try:
        yield cid
    finally:
        run("docker", "rm", "-f", cid)


def elapsed(start):
    return round(time.monotonic() - start, 3)


def config(root, pg, kind):
    conf = root / ("conf-" + kind)
    conf.mkdir(mode=0o700)
    write(conf, "password", uuid.uuid4().hex)
    write(conf, "repository", str(root / ("encrypted-" + kind)))
    cmd = ["restic", "--password-file", conf / "password", "--repository-file", conf / "repository"]
    run(*cmd, "init")
    cfg = dict(repository_id=json.loads(run(*cmd, "cat", "config"))["id"], kind=kind, host=kind,
               pg_image=pg, revision=REV, image=BOT, panel_version="3.13.5", key_version="fixture",
               max_age=900, hours=48, daily=14, weekly=8, monthly=6)
    return Repository(conf, cfg)


def panel_start(folder, binary):
    # Only an expendable copy of a synthetic DB is ever opened by the real panel.
    scratch = folder.parent / "panel-runtime"
    scratch.mkdir()
    shutil.copyfile(folder / "panel.db", scratch / "x-ui.db")
    with process("docker", "run", "--pull=never", "-d", "--network", "none",
                 "--user", str(os.getuid()), "-v", f"{scratch}:/etc/x-ui",
                 "-v", f"{binary.parent}:/usr/local/x-ui", "-w", "/usr/local/x-ui",
                 "ubuntu:24.04", "./x-ui") as cid:
        for _ in range(20):
            listening = run("docker", "exec", cid, "cat", "/proc/net/tcp", "/proc/net/tcp6")
            if any(line.split()[1].endswith(b":0805") and line.split()[3] == b"0A"
                   for line in listening.splitlines() if len(line.split()) >= 4):
                log("isolated_panel_listener", kind=folder.parent.name)
                return
            time.sleep(0.5)
        raise RuntimeError("panel_start")


def test_service(db, folder):
    proxy = folder.parent / "proxy"
    with tarfile.open(folder / "host.tar.gz") as tar:
        for path in ["etc/nginx/conf.d/default.conf", "root/cert/ip/privkey.pem", "root/cert/ip/fullchain.pem"]:
            write(proxy, path, tar.extractfile(path).read().decode())
    # A same-schema upgrade preflight cannot change the payment or entitlement proof.
    run(*bot(db), "--rm", CANDIDATE, "-migrate-only")
    require(db.query(PROOF) == (folder / "proof").read_text().strip(), "schema_or_data_changed")
    # An unreachable synthetic master causes only delivery retry bookkeeping.
    stable_job = """select to_jsonb(n) - array['status','sync_attempts','last_sync_error',
        'consecutive_failures','pending_since','next_sync_at','updated_at'] from node_clients n"""
    expected_job = db.query(stable_job)
    expected = [r for r in db.query(PROOF).splitlines() if not r.startswith("node_clients|")]
    for image, phase in [(CANDIDATE, "candidate"), (BOT, "rollback")]:
        serve(db, proxy, image, phase)
        actual = [r for r in db.query(PROOF).splitlines() if not r.startswith("node_clients|")]
        require(actual == expected and db.query(stable_job) == expected_job, "unintended_mutation")
        log("routes_and_state_verified", phase=phase)


def serve(db, proxy, image, phase):
    started = time.monotonic()
    with process(*bot(db), "-d", image) as cid:
        for _ in range(35):
            try:
                run("docker", "exec", cid, "/app/vpn-bot", "-healthcheck")
                break
            except subprocess.CalledProcessError:
                time.sleep(1)
        else:
            raise RuntimeError("health")
        log("application_ready", phase=phase, seconds=elapsed(started))
        with process("docker", "run", "--pull=never", "--network", "container:" + db.container, "-d",
                     "-v", f"{proxy}/etc/nginx/conf.d:/etc/nginx/conf.d:ro",
                     "-v", f"{proxy}/root/cert:/root/cert:ro", "nginx:alpine") as nginx:
            for _ in range(30):
                if db.query("select status='retry' and consecutive_failures>0 from node_clients") == "t":
                    break
                time.sleep(1)
            else:
                raise RuntimeError("isolated_worker")
            for route in ["subscription", "connect"]:
                response = run("docker", "exec", nginx, "curl", "--retry", "5", "--retry-connrefused",
                               "-fsSk", "-w", "%{http_code}", f"https://127.0.0.1:8443/{route}/{TOKEN}")
                require(response.endswith(b"200"), "route_status")
                body = response[:-3]
                if route == "connect":
                    require(TOKEN.encode() in body, "guide_token")
                else:
                    require(body and b"private" not in body, "subscription_content")
                    lines = body.decode().strip().splitlines()
                    require(len(lines) == 2 and all(v.startswith("vless://" + CLIENT + "@") for v in lines),
                            "identity")
    require(db.query("select count(*) from settlement_review where resolved_at is null") == "40", "review")
    require(db.query("select count(*) from payment_applications") == "1", "applications")


def drill(root, binary):
    pg = json.loads(run("docker", "image", "inspect", "postgres:16-alpine"))[0]["RepoDigests"][0]
    for image, rev in [(BOT, REV), (CANDIDATE, "33ad764df9ecc92927d37acefde0b01943bcf348")]:
        info = json.loads(run("docker", "image", "inspect", image))[0]
        require(image in info["RepoDigests"] and
                info["Config"]["Labels"]["org.opencontainers.image.revision"] == rev, "bot_image")
    repos = {kind: config(root, pg, kind) for kind in ("master", "receiver")}
    source = root / "source"
    with fixture(source, binary, pg) as db:
        for kind, repo in repos.items():
            parent = root / kind
            parent.mkdir()
            start = time.monotonic()
            folder = parent / "bundle"
            if kind == "receiver":
                with closing(sqlite3.connect(source / "etc/x-ui/x-ui.db")) as con:
                    con.executescript("""delete from client_inbounds where inbound_id=1;
                    delete from inbounds where id=1; update inbounds set node_id=null; delete from nodes;""")
            m = make_bundle(folder, repo.cfg, source, db)
            validate(folder, kind, kind)
            repo.publish(parent, m)
            repo.exec("check", "--read-data")
            log("backup", kind=kind, seconds=elapsed(start),
                bytes=sum(f.stat().st_size for f in folder.iterdir()),
                repository_bytes=sum(f.stat().st_size for f in (root / ("encrypted-" + kind)).rglob("*") if f.is_file()))
            shutil.rmtree(parent)
    shutil.rmtree(source)
    start = time.monotonic()
    for kind, repo in repos.items():
        repo.restore(root / kind)
    log("both_restored", seconds=elapsed(start))
    master = root / "master/bundle"
    receiver = root / "receiver/bundle"
    for folder in (master, receiver):
        panel_start(folder, binary)
    tick = time.monotonic()
    with sandbox(pg, "owner", "vpn") as db:
        db.restore(master)
        log("database_restored", seconds=elapsed(tick))
        require(not assess.compare(db, master, receiver, POLICY, CONFIRMED), "comparison")
        require("external_ledger_unverified" in assess.compare(db, master, receiver, POLICY), "missing_export")
        with tempfile.TemporaryDirectory(dir=root) as tmp:
            copy = Path(tmp) / "panel.db"
            shutil.copyfile(receiver / "panel.db", copy)
            with closing(sqlite3.connect(copy)) as con:
                con.executescript("delete from client_inbounds; update inbounds set port=8443;")
            issues = assess.compare(db, master, Path(tmp), POLICY, CONFIRMED)
            require({"membership", "receiver_reality"} <= issues, "receiver_drift")
        for table in ("payments", "payment_applications"):
            cols = "user_tg_id,provider,invoice_id,amount,asset" if table == "payments" else "payment_id,subscription_id"
            require(db.query(f"with attempted as (insert into {table}({cols}) select {cols} from {table}"
                             " on conflict do nothing returning 1) select count(*) from attempted") == "0", "duplicate")
        test_service(db, master)
        log("validated", seconds=elapsed(start))
        db.query("update subscriptions set suspended=true")
        issues = assess.compare(db, master, receiver, POLICY, [["cryptobot", "fixture", "missing"]])
        require({"revision_or_pending", "client_identity_or_deadline", "confirmed_without_application"} <= issues,
                "conflict_not_detected")


if __name__ == "__main__":
    os.umask(0o077)
    try:
        with tempfile.TemporaryDirectory() as work:
            drill(Path(work), Path(sys.argv[1]).resolve())
    except subprocess.SubprocessError as exc:
        # Docker arguments can include synthetic credentials and bearer paths.
        log("drill_command_failed", reason=type(exc).__name__, line=exc.__traceback__.tb_next.tb_lineno)
        sys.exit(1)
