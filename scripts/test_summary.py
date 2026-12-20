"""Counts of a `go test -json` stream: passed, skipped and failed tests, and the failures by name.

Used by CI on Windows and macOS, where many tests that simulate another system's layout skip;
the counts say how much of the suite really ran there. The output of each failed test follows
its name (bounded), so a failure on a runner can be read from the log. Exits 1 if any test failed.
"""
import json
import sys

counts = {"pass": 0, "skip": 0, "fail": 0}
failed = []
pkg_failed = []
output = {}  # (package, test) -> lines it printed
MAX_LINES = 60
for line in sys.stdin:
    try:
        ev = json.loads(line)
    except ValueError:
        continue
    if ev.get("Action") == "output":
        output.setdefault((ev.get("Package", ""), ev.get("Test", "")), []).append(ev.get("Output", ""))
    if not ev.get("Test"):
        # A package that fails without a failing test (a build error, a panic, a timeout).
        if ev.get("Action") == "fail" and ev.get("Package"):
            pkg_failed.append(ev["Package"])
        continue
    if ev.get("Action") not in counts:
        continue
    counts[ev["Action"]] += 1
    if ev["Action"] == "fail":
        failed.append((ev["Package"], ev["Test"]))
print(f"tests and subtests: {counts['pass']} passed, {counts['skip']} skipped, {counts['fail']} failed")
for pkg, test in failed:
    print("FAIL", pkg.removeprefix("github.com/gitua-dev/purrmit/"), test)
    lines = [l for l in output.get((pkg, test), []) if not l.startswith(("=== ", "--- "))]
    for l in lines[:MAX_LINES]:
        print("    " + l.rstrip("\n"))
    if len(lines) > MAX_LINES:
        print(f"    ... {len(lines) - MAX_LINES} more lines")
for pkg in pkg_failed:
    print("FAIL package", pkg.removeprefix("github.com/gitua-dev/purrmit/"))
    for l in output.get((pkg, ""), [])[-MAX_LINES:]:
        print("    " + l.rstrip("\n"))
sys.exit(1 if counts["fail"] or pkg_failed else 0)
