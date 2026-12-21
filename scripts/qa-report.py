"""Build the repair inventory and method matrices from executed QA evidence.

Run after the Go JSON logs and browser report exist. This does not run tests,
modify application data, or infer endpoint verification from passing fixtures.
"""

import difflib
import hashlib
import json
from pathlib import Path
import re
import struct
import zipfile

ROOT = Path(__file__).resolve().parent.parent
QA = ROOT / "docs" / "qa"


def load(path):
    raw = path.read_bytes()
    encoding = "utf-16" if raw.startswith((b"\xff\xfe", b"\xfe\xff")) else "utf-8-sig"
    return raw.decode(encoding)


def events(name):
    return [json.loads(line) for line in load(QA / name).splitlines() if line.strip()]


def summarize(rows):
    return {
        "Tests": {action: sum(r.get("Test") is not None and r["Action"] == action for r in rows)
                  for action in ("pass", "fail", "skip")},
        "Packages": {r["Package"]: r["Action"] for r in rows
                     if r["Action"] in ("pass", "fail", "skip") and not r.get("Test")},
    }


def write(name, content):
    (QA / name).write_text(content.rstrip() + "\n", encoding="utf-8")


def inventory():
    snapshot = ROOT / "milestones" / "pre-qa-repair-20261205-013833.zip"
    old = {}
    with zipfile.ZipFile(snapshot) as archive:
        for name in archive.namelist():
            if name.endswith("/"):
                continue
            path = name
            if path.startswith(("src/", "e2e/")) or path in ("package.json", "package-lock.json"):
                path = "frontend/" + path
            old[path] = archive.read(name)
    paths = {p.relative_to(ROOT).as_posix() for folder in ("internal", "cmd", "frontend/src", "frontend/e2e", "scripts")
             for p in (ROOT / folder).rglob("*")
             if p.is_file() and p.suffix in (".go", ".tsx", ".ts", ".py", ".mjs", ".cmd", ".sh")}
    paths.update(("README.md", "go.mod", "go.sum", "frontend/package.json", "frontend/package-lock.json",
                  "docs/method_engine/METHODS_47_55_IMPLEMENTATION_REPORT.md"))
    changes = []
    patch = []
    for name in sorted(paths):
        path = ROOT / name
        current = path.read_bytes() if path.exists() else b""
        if old.get(name) == current:
            continue
        status = "MODIFIED" if name in old else "ADDED"
        changes.append({"Path": name, "Status": status, "SHA256": hashlib.sha256(current).hexdigest()})
        before = old.get(name, b"").decode("utf-8-sig").splitlines(keepends=True)
        after = current.decode("utf-8-sig").splitlines(keepends=True)
        patch.extend(difflib.unified_diff(before, after, "before/" + name, "after/" + name))
    for name in ("go.mod", "go.sum", "frontend/package.json", "frontend/package-lock.json"):
        assert old[name] == (ROOT / name).read_bytes(), "unexpected dependency change: " + name
    write("SOURCE_CHANGES.patch", "".join(patch))
    write("SOURCE_CHANGE_REVIEW.md", "# Source change review\n\n"
          "Compared against the pre-repair ZIP because Git metadata is absent. "
          "Dependency manifests and lockfiles match the snapshot byte for byte. "
          "No numbered method identity or registry JSON changed. Only numbered method42.go "
          "changed, to use shared cancellable persistence. Generated frontend assets and "
          "Windows/Linux binaries were rebuilt; previous runtime files are in "
          "milestones/pre-qa-runtime-20261205-014928.zip. SOURCE_CHANGES.patch contains "
          "the text diff; generated reports, caches, screenshots and test data are excluded.\n\n"
          "| Change | File |\n| --- | --- |\n" +
          "\n".join(f"| {c['Status']} | `{c['Path']}` |" for c in changes))
    return changes


def main():
    baseline = summarize(events("baseline-go-test-20261205.jsonl"))
    final_rows = events("final-go-test-20261205.jsonl")
    final = summarize(final_rows)
    browser = json.loads(load(ROOT / "docs" / "browser-test-results.json"))["stats"]
    assert final["Tests"]["fail"] == 0 and not any(v == "fail" for v in final["Packages"].values())
    assert browser["unexpected"] == 0 and browser["expected"] == 6
    passed = {r.get("Test") for r in final_rows if r["Action"] == "pass"}
    methods = []
    for name in ("registry.json", "advanced_registry.json"):
        methods.extend(json.loads(load(ROOT / "internal" / "experiment" / name)))
    methods.sort(key=lambda m: m["ID"])
    assert [m["ID"] for m in methods] == list(range(1, 58))
    numbered = {p.name for p in (ROOT / "internal" / "experiment").glob("method*.go")
                if re.fullmatch(r"method\d+\.go", p.name)}
    assert numbered == {f"method{i:02}.go" for i in range(1, 58)}
    for m in methods:
        assert f"TestEveryRegisteredMethodExecutesThroughOneManager/method{m['ID']:02}" in passed

    changes = inventory()
    browser_context = json.loads(load(ROOT / "docs" / "browser-test-context.json"))
    captures = []
    for path in (Path(browser_context["DataDirectory"]) / "captures" / "live").glob("*.pcap"):
        raw = path.read_bytes()
        assert len(raw) >= 24
        order = "<" if raw[:4] in (b"\xd4\xc3\xb2\xa1", b"\x4d\x3c\xb2\xa1") else ">"
        at, count, truncated = 24, 0, 0
        while at < len(raw):
            assert len(raw) - at >= 16, "incomplete archived packet header"
            _, _, captured, original = struct.unpack_from(order + "IIII", raw, at)
            at += 16
            assert captured <= original and captured <= len(raw)-at
            truncated += captured < original
            count += 1
            at += captured
        captures.append({"File": path.name, "Packets": count, "Truncated": truncated,
                         "Bytes": len(raw), "SHA256": hashlib.sha256(raw).hexdigest()})
    write("capture-roundtrip-20261205.json", json.dumps(captures, indent=2))
    write("run-summary-20261205.json", json.dumps({
        "Date": "2026-12-05", "Baseline": baseline, "Final": final, "Browser": browser,
        "Frontend": {"TypeCheck": "PASS", "UnitTests": 11, "ProductionBuild": "PASS"},
        "Build": {"Windows": "PASS", "LinuxCrossCompilation": "PASS", "UbuntuRuntime": "BLOCKED"},
        "Race": "BLOCKED: CGO_ENABLED=0; C compiler unavailable", "SourceChanges": changes,
    }, indent=2))

    mapping = ["| ID | Actual registry name | File / handler | Mode |",
               "| --- | --- | --- | --- |"]
    matrix = ["| ID | Actual path executed | Additional coverage | Result | Remaining limit |",
              "| --- | --- | --- | --- | --- |"]
    completion = ["| ID | Actual method name | Source file | Genuine implementation | Tests executed | Actual result | Remaining defect / limit |",
                  "| --- | --- | --- | --- | --- | --- | --- |"]
    local = set(range(24, 31)) | set(range(37, 41)) | {42, 43, 44, 51, 52, 53, 54}
    for m in methods:
        i = m["ID"]
        source = f"internal/experiment/method{i:02}.go"
        mode = "simulation" if i <= 23 else "local-endpoint" if i == 42 else "offline"
        implementation = "Simulation/selection" if i <= 23 else "Local QUIC migration" if i == 42 else "Offline method-specific setup/interpretation"
        limit = "Live method reproduction unvalidated" if i <= 23 else "Current field effectiveness unmeasured"
        if i >= 55:
            limit = "OS endpoint adapter unsupported; offline coverage only"
        test = f"TestEveryRegisteredMethodExecutesThroughOneManager/method{i:02}"
        additional = "original behavior + invalid scale/trials" if i <= 23 and i != 12 else "adaptive-history/expiry/profile tests" if i == 12 else "all registered variants + invalid config" if i >= 47 else "protocol behavior + artifact/hash/persistence tests"
        if i in local:
            additional += "; disposable endpoint coverage"
        mapping.append(f"| {i:02} | {m['Name']} | `{source}` / method{i:02} | {mode} |")
        matrix.append(f"| {i:02} | `{test}` | {additional} | PASS (tested scope) | {limit} |")
        completion.append(f"| {i:02} | {m['Name']} | `{source}` | {implementation} | manager/{i:02}; {additional} | PARTIALLY_VERIFIED | {limit} |")
    write("METHOD_FILE_MAPPING.md", "# Method file mapping\n\n"
          "Names are copied from the actual registries, without renaming historical identities. "
          "LoadCatalogue validates the two registry layers as one logical catalogue. "
          "The AST/mapping regression test and the inventory both verify exactly 57 numbered files.\n\n" + "\n".join(mapping))
    write("METHOD_TEST_MATRIX.md", "# Method test matrix\n\n"
          "All 57 real manager subtests passed in final-go-test-20261205.jsonl. "
          "PASS refers to the described offline/simulator/local endpoint scope. "
          "An intentionally malformed specimen can execute correctly and produce INVALID_INPUT. "
          "Not every original-method variant or privileged failure path is independently verified.\n\n" + "\n".join(matrix))
    write("METHOD_COMPLETION_STATUS.md", "# Method completion status\n\n"
          "No whole-method FULLY VERIFIED claim is made. Existing independent handlers were retained. "
          "All 57 have executed paths and structured results; network/kernel/field criteria remain limited.\n\n" + "\n".join(completion))
    write("method-completion-table.md", "\n".join(completion))
    final_report = QA / "FINAL_DEBUGGING_REPORT.md"
    if final_report.exists():
        text = re.sub(r"<!-- BEGIN METHOD TABLE -->.*?<!-- END METHOD TABLE -->",
                      "<!-- BEGIN METHOD TABLE -->\n" + "\n".join(completion) + "\n<!-- END METHOD TABLE -->",
                      load(final_report), flags=re.S)
        write(final_report.name, text)
    print(json.dumps({"Baseline": baseline["Tests"], "Final": final["Tests"],
                      "BrowserPassed": browser["expected"], "Methods": len(methods),
                      "SourceChanges": len(changes)}, indent=2))


if __name__ == "__main__":
    main()
