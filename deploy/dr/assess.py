#!/usr/bin/env python3
"""Read only pre-cutover checks for the current two-host site. Never activate writers."""
import argparse
from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import sys
from urllib.parse import urlsplit, parse_qs

from backup import log, private, validate
from state import require, sandbox


GRANTS = """
select coalesce(json_agg(g),'[]') from (
select s.panel_client_id uuid,n.client_email email,n.native_id native,
floor(extract(epoch from s.expires_at)*1000)::bigint deadline,
s.is_active and not s.suspended and s.status='active' and s.expires_at>timezone('UTC',now()) entitled,
n.panel_client_id=s.panel_client_id and n.desired_revision=n.delivered_revision and
n.lease_owner is null and n.pending_since is null and n.consecutive_failures=0 settled,
n.status,n.config_uri feed,
n.validated_at between now()-interval '3 hours' and now() and n.delivered_until>now()
and n.delivered_until=s.expires_at at time zone 'UTC' and n.revoked_at is null and
n.catalog_id is not null and n.delivered_revision>0 fresh
from subscriptions s left join node_clients n on n.subscription_id=s.id) g
"""
LEDGER = """
select coalesce(json_agg(g),'[]') from (
select p.provider,p.provider_account account,p.invoice_id invoice,p.status,
a.payment_id is not null applied,
e.payment_id is not null and (p.invoice_id,p.provider,p.provider_account,p.amount,p.asset,p.user_tg_id,p.duration_days)
is distinct from (e.invoice,e.provider,e.account,e.amount,e.asset,e.user_tg_id,e.term_days) mismatch,
p.order_version>0 and a.payment_id is not null and e.payment_id is null missing
from payments p left join payment_applications a on a.payment_id=p.id
left join settlement_evidence e on e.payment_id=p.id) g
"""


def read_panel(folder, expected, problems):
    path = (folder / "panel.db").resolve().as_uri() + "?immutable=1&mode=ro"
    keys = {}
    with closing(sqlite3.connect(path, uri=True)) as db:
        rows = db.execute("select id,uuid,email,sub_id,expiry_time,enable from clients").fetchall()
        ids = {i for i, *_ in rows}
        if {(u, e, s, t, on) for _, u, e, s, t, on in rows} != expected or len(rows) != len(expected):
            problems.add("client_identity_or_deadline")
        for i, node, port, proto, enabled, stream in db.execute(
                "select id,node_id,port,protocol,enable,stream_settings from inbounds"):
            settings = json.loads(stream)
            r = settings["realitySettings"]
            if not (proto == "vless" and enabled and settings["network"] == "tcp"
                    and settings["security"] == "reality" and r["shortIds"] and r["serverNames"]
                    and r.get("privateKey") and r["settings"]["publicKey"]):
                problems.add("inbound_configuration")
            keys[i] = (node, port, r["settings"]["publicKey"], r["privateKey"],
                       tuple(r["shortIds"]), tuple(r["serverNames"]), r["target"])
        links = db.execute("select client_id,inbound_id from client_inbounds").fetchall()
        if sorted(links) != sorted((c, i) for c in ids for i in keys):
            problems.add("membership")
        nodes = db.execute("select id,address,port,enable,length(api_token)>0 from nodes").fetchall()
    return keys, nodes


def compare(db, master, receiver, policy, confirmed=None):
    problems = set()
    grants = json.loads(db.query(GRANTS))
    expected = set()
    for g in grants:
        if not g["settled"] or g["status"] != ("provisioned" if g["entitled"] else "revoked"):
            problems.add("revision_or_pending")
        if g["entitled"]:
            if not g["fresh"] or not g["feed"] or not g["native"]:
                problems.add("stale_snapshot")
            expected.add((g["uuid"], g["email"], g["native"], g["deadline"], 1))
    keys, nodes = read_panel(master, expected, problems)
    remote, children = read_panel(receiver, expected, problems)
    node = policy["node"]
    if nodes != [(node["id"], node["address"], node["port"], 1, 1)] or children:
        problems.add("registration")
    targets = {int(k): v for k, v in policy["targets"].items()}
    if (not keys or keys.keys() != targets.keys() or len({v[2] for v in keys.values()}) != len(keys)
            or any((targets[i]["node"], targets[i]["port"]) != v[:2] for i, v in keys.items())):
        problems.add("catalog")
    expected_remote = [v[1:] for v in keys.values() if v[0] == node["id"]]
    if (not remote or any(v[0] for v in remote.values()) or
            sorted(expected_remote) != sorted(v[1:] for v in remote.values())):
        problems.add("receiver_reality")
    for g in grants:
        if not g["entitled"]:
            continue
        seen = set()
        for line in (g["feed"] or "").splitlines():
            u = urlsplit(line)
            q = parse_qs(u.query, keep_blank_values=True)
            match = [i for i, (n, port, key, _, short, names, _) in keys.items()
                     if i in targets and targets[i]["node"] == n and targets[i]["host"] == u.hostname
                     and targets[i]["port"] == port == u.port and q.get("pbk") == [key]
                     and q.get("sid", [None])[0] in short and q.get("sni", [None])[0] in names]
            if (len(match) != 1 or match[0] in seen or u.scheme != "vless" or u.username != g["uuid"]
                    or q.get("type") != ["tcp"] or q.get("security") != ["reality"]):
                problems.add("snapshot_destination")
            else:
                seen.add(match[0])
        if seen != set(targets):
            problems.add("incomplete_feed")
    applied = set()
    for p in json.loads(db.query(LEDGER)):
        if p["applied"] != (p["status"] == "applied") or p["mismatch"] or p["missing"]:
            problems.add("payment_evidence")
        if p["applied"]:
            applied.add((p["provider"], p["account"], p["invoice"]))
    if confirmed is None:
        problems.add("external_ledger_unverified")
    elif any(tuple(item) not in applied for item in confirmed):
        problems.add("confirmed_without_application")
    reviews = int(db.query("select count(*) from settlement_review where resolved_at is null"))
    log("offline_comparison", conflicts=sorted(problems), open_reviews=reviews,
        grants=len(grants), applied=len(applied), activation="manual_only")
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("master", "receiver", "policy"):
        parser.add_argument(name, type=Path)
    parser.add_argument("--confirmed", type=Path, help="protected JSON array of verified provider/account/invoice triples")
    args = parser.parse_args()
    for f in (args.master, args.receiver, args.policy):
        private(f)
    cfg = json.loads(args.policy.read_text())
    confirmed = None
    if args.confirmed:
        private(args.confirmed)
        confirmed = json.loads(args.confirmed.read_text())
        require(isinstance(confirmed, list) and all(isinstance(t, list) and len(t) == 3 and
                all(isinstance(s, str) and s for s in t) for t in confirmed), "ledger_format")
    m = validate(args.master, cfg["master"], "master")
    r = validate(args.receiver, cfg["receiver"], "receiver")
    require(m["pg_image"] == cfg["pg_image"], "unapproved_image")
    pending = any(count for manifest in (m, r) for name, count in manifest["panel"].items()
                  if name.startswith("node_pending"))
    skew = max(m["finished"], r["finished"]) - min(m["started"], r["started"])
    log("capture_span", seconds=skew, pending_native=bool(pending))
    with sandbox(cfg["pg_image"], m["pg"]["role"], m["pg"]["database"]) as db:
        db.restore(args.master)
        issues = compare(db, args.master, args.receiver, cfg, confirmed)
    if pending or issues or skew > 900:
        sys.exit(2)


if __name__ == "__main__":
    os.umask(0o077)
    try:
        main()
    except Exception as error:
        log("assessment_failed", reason=type(error).__name__)
        sys.exit(1)
