import contextlib
import io
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import tempfile
import time
import unittest
from unittest.mock import patch

import backup
import drill
import state


class BackupTest(unittest.TestCase):
    def setUp(self):
        old = os.umask(0o077)
        self.addCleanup(os.umask, old)
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def test_wal_consistent(self):
        source = self.root / "source"
        with contextlib.closing(sqlite3.connect(source)) as db:
            db.execute("pragma journal_mode=wal")
            db.execute("pragma wal_autocheckpoint=0")
            for name in ("clients", "client_inbounds", "inbounds", "nodes", "settings",
                         "node_pending_client_deletes", "node_pending_inbound_deletes",
                         "node_pending_replica_retirements"):
                db.execute("create table " + name + "(id int)")
            db.execute("insert into clients values(1)")
            db.commit()
            db.execute("insert into clients values(2)")
            self.assertGreater((self.root / "source-wal").stat().st_size, 0)
            self.assertEqual(state.snapshot(source, self.root / "copy")["clients"], 1)

    def test_lock_permissions_and_age(self):
        with backup.lock(self.root):
            with self.assertRaises(BlockingIOError), backup.lock(self.root):
                self.fail()
        with backup.lock(self.root):
            pass
        self.root.chmod(0o755)
        with self.assertRaisesRegex(ValueError, "private_path_required"):
            backup.private(self.root)
        for t in (int(time.time()) - 901, int(time.time()) + 3600):
            with self.assertRaises(ValueError):
                backup.age({"started": t}, 900)

    @patch("backup.time.sleep")
    def test_failure_retry_and_partial_upload(self, sleep):
        repo = object.__new__(backup.Repository)
        repo.host = "fixture"
        error = subprocess.CalledProcessError(1, ["secret-value"], stderr=b"secret-value")
        out = io.StringIO()
        with contextlib.redirect_stdout(out), patch.object(repo, "exec", side_effect=error) as call:
            with self.assertRaises(subprocess.CalledProcessError):
                repo.publish(self.root, {})
            self.assertEqual(call.call_count, 3)
            self.assertEqual([x.args[0] for x in sleep.call_args_list], [2, 4])
            error.returncode = 3
            with self.assertRaises(subprocess.CalledProcessError):
                repo.publish(self.root, {})
            self.assertEqual(call.call_count, 4)
            error.returncode = 1
            with patch.object(repo, "exec", side_effect=[error, b""]), patch.object(repo, "restore", return_value={}):
                repo.publish(self.root, {})
        self.assertNotIn("secret-value", out.getvalue())

    def test_retention_and_repository_fencing(self):
        repo = drill.config(self.root, "unused", "receiver")
        conf = self.root / "conf-receiver"
        with self.assertRaisesRegex(ValueError, "wrong_repository"):
            backup.Repository(conf, dict(repo.cfg, repository_id="a" * 64))
        payload = self.root / "bundle"
        payload.mkdir()
        (payload / "file").write_text("private-fixture-bearer")
        for date in ["2020-01-01 10:00:00", "2020-01-01 10:01:00", "2020-01-01 10:02:00", None]:
            extra = ["--time", date] if date else []
            repo.exec("backup", "--host", repo.host, "--tag", backup.TAG, *extra, "bundle", cwd=self.root)
        for f in (self.root / "encrypted-receiver").rglob("*"):
            if f.is_file():
                self.assertNotIn(b"private-fixture-bearer", f.read_bytes())
        with patch.object(repo, "restore", return_value={"started": int(time.time())}):
            repo.maintain(self.root, False)
            self.assertEqual(len(repo.snapshots()), 4)
            with self.assertRaisesRegex(ValueError, "retention_locked"):
                repo.maintain(self.root, True)
            repo.cfg["allow_forget"] = True
            repo.cfg["hours"] = 1
            with self.assertRaisesRegex(ValueError, "unsafe_retention"):
                repo.maintain(self.root, True)
            repo.cfg["hours"] = 48
            repo.maintain(self.root, True)
            # Restic retains the oldest available snapshot for an unfilled calendar bucket.
            remaining = repo.snapshots()
            self.assertEqual(len(remaining), 3)
            self.assertIn("10:02:00", remaining[1]["time"])
            self.assertIn("10:00:00", remaining[2]["time"])
        repo.exec("backup", "--host", "other", "bundle", cwd=self.root)
        with self.assertRaisesRegex(ValueError, "mixed_repository"):
            repo.snapshots()
        with self.assertRaisesRegex(ValueError, "destination_exists"):
            repo.restore(payload)
        data = next(p for p in (self.root / "encrypted-receiver/data").rglob("*") if p.is_file())
        data.chmod(0o600)  # Only this disposable restic pack, normally read-only.
        # A same-size damaged pack exercises authenticated reads, not transport retries for short reads.
        damaged = bytearray(data.read_bytes())
        damaged[0] ^= 1
        data.write_bytes(damaged)
        with self.assertRaises(subprocess.CalledProcessError):
            repo.exec("check", "--read-data")

    def test_missing_and_corrupt_payload(self):
        with self.assertRaisesRegex(ValueError, "incomplete_bundle"):
            backup.validate(self.root, "site", "receiver")
        for p in ("host.tar.gz", "panel.db"):
            (self.root / p).write_text("corrupt")
        (self.root / "manifest.json").write_text('{"format":1}')
        with self.assertRaisesRegex(ValueError, "incomplete_manifest"):
            backup.validate(self.root, "site", "receiver")
        m = dict(host="site", kind="receiver", format=1, key_version="1", panel_version="3.13.5",
                 run="0" * 32, started=1, panel_end=2, finished=3, files={}, paths=[], panel={})
        (self.root / "manifest.json").write_text(json.dumps(m))
        with self.assertRaisesRegex(ValueError, "checksum"):
            backup.validate(self.root, "site", "receiver")

    def test_isolation_guard(self):
        with self.assertRaisesRegex(ValueError, "pin_postgres"), state.sandbox("postgres:latest", "a", "b"):
            self.fail()
        with self.assertRaisesRegex(ValueError, "reserved"), state.sandbox("sha256:" + "a" * 64, "postgres", "b"):
            self.fail()


if __name__ == "__main__":
    unittest.main(verbosity=2)
