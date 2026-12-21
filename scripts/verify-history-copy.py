"""Verify startup/migrations against an isolated online backup of a historical DB.

The source is opened read-only. No VPN/capture lifecycle endpoint is called.
Only counts and digests are reported; record bodies and credentials stay local.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import socket
import sqlite3
import subprocess
import time
import urllib.request


def metadata(db):
    result = {}
    for kind in ("experiment", "capture", "vpn_profile", "vpn_session"):
        rows = db.execute(
            "SELECT id,created,body FROM records WHERE kind=? ORDER BY id", (kind,)
        ).fetchall()
        result[kind] = {
            "Count": len(rows),
            "SHA256": hashlib.sha256(json.dumps(rows).encode()).hexdigest(),
        }
    rows = db.execute("SELECT key,value FROM settings ORDER BY key").fetchall()
    result["settings"] = {
        "Count": len(rows),
        "SHA256": hashlib.sha256(json.dumps(rows).encode()).hexdigest(),
    }
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    source = args.source.resolve(strict=True)
    destination = root / ".cache" / ("qa-history-copy-" + str(time.time_ns()))
    destination.mkdir(parents=True)
    with sqlite3.connect(source.as_uri() + "?mode=ro", uri=True) as original:
        with sqlite3.connect(destination / "medodpi.db") as copy:
            original.backup(copy)
            before = metadata(copy)
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    base = "http://127.0.0.1:" + str(port)
    binary = root / "bin" / ("medodpi.exe" if os.name == "nt" else "medodpi")
    with (destination / "server.log").open("wb") as log:
        app = subprocess.Popen(
            [str(binary), "--open=false", "--listen=127.0.0.1:" + str(port),
             "--data=" + str(destination)],
            cwd=root, stdout=log, stderr=log,
            creationflags=subprocess.CREATE_NO_WINDOW if os.name == "nt" else 0,
        )
        try:
            for _ in range(100):
                if app.poll() is not None:
                    raise RuntimeError("isolated backend exited before readiness")
                try:
                    with urllib.request.urlopen(base + "/api/v1/health", timeout=1) as response:
                        assert json.load(response)["Status"] == "ok"
                    break
                except (OSError, ValueError):
                    time.sleep(0.05)
            else:
                raise RuntimeError("isolated backend did not become ready")
            with urllib.request.urlopen(base + "/api/v1/session", timeout=5) as response:
                token = json.load(response)["Token"]
            request = urllib.request.Request(base + "/api/v1/methods", headers={"X-Medo-Token": token})
            with urllib.request.urlopen(request, timeout=5) as response:
                assert len(json.load(response)) == 57
            with sqlite3.connect(destination / "medodpi.db") as copy:
                after = metadata(copy)
                integrity = copy.execute("PRAGMA integrity_check").fetchone()[0]
            assert before == after, "historical metadata changed during startup/migration"
            assert integrity == "ok", integrity
        finally:
            app.terminate()
            try:
                app.wait(timeout=5)
            except subprocess.TimeoutExpired:
                app.kill()
                app.wait(timeout=5)
    report = {
        "Status": "PASS", "Source": str(source.relative_to(root)),
        "Copy": str(destination.relative_to(root)), "PreservedMetadata": after,
        "IntegrityCheck": integrity, "ActiveMethods": 57,
        "Limitations": "DB-only copy; historical packet files were not relocated. No VPN connection changes.",
    }
    output = root / "docs" / "qa" / "history-copy-20261205.json"
    output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
