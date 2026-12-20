#!/usr/bin/env python3
"""select_tests.py: the Go packages to test for the files changed against a base.

Deterministic:
  base     = --base REF; otherwise the merge-base with main (on a feature branch) or with the
             upstream (on main); with neither, HEAD (uncommitted changes only);
  changes  = diff base..working tree (commits + uncommitted) + new files not ignored;
  packages = the package of each changed file + the packages that import it directly (also from
             tests). A changed _test.go file or testdata file selects only its own package.
Indirect consumers (A imports B, B imports the changed package) are left out on purpose: one full
run of the final candidate catches them. Shared files (go.mod, go.sum) and data outside every
package (tests/fixtures/...) map to nothing: they are reported, and a full run is advised.

Output: stdout = package paths (./dir), one per line; stderr = what changed and what it maps to.
Exit code: 0 = a selection, or no code changed; 2 = code changed and no package was found
(run_tests.sh stops then instead of running everything in silence).
"""
from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path, PurePosixPath

IGNORED = re.compile(r"(\.md$|^docs/|^\.github/)")
# Paths kept out of the published tree (one per line, a folder ends with /) hold no Go code either.
EXCLUDE_LIST = Path("scripts/public/exclude.txt")


def excluded() -> list[str]:
    if not EXCLUDE_LIST.is_file():
        return []
    lines = (l.strip() for l in EXCLUDE_LIST.read_text(encoding="utf-8").splitlines())
    return [l for l in lines if l and not l.startswith("#")]


def is_excluded(f: str, paths: list[str]) -> bool:
    return any(f.startswith(p) if p.endswith("/") else f == p for p in paths)
SHARED = re.compile(r"(^|/)(go\.mod|go\.sum)$")
LINT_ONLY = re.compile(r"(^|/)(\.golangci\.ya?ml|\.editorconfig|\.gitignore|\.goreleaser\.ya?ml)$|^scripts/")


def git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def git_ok(*args: str) -> str | None:
    r = subprocess.run(["git", *args], capture_output=True, text=True)
    return r.stdout.strip() if r.returncode == 0 else None


def pick_base(explicit: str | None) -> tuple[str, str]:
    if explicit:
        sha = git_ok("merge-base", "HEAD", explicit) or git_ok("rev-parse", explicit)
        if not sha:
            sys.exit(f"select_tests: unknown ref {explicit}")
        return sha, explicit
    branch = git_ok("branch", "--show-current") or ""
    if branch not in ("main", "master"):
        for trunk in ("main", "master", "origin/main", "origin/master"):
            sha = git_ok("merge-base", "HEAD", trunk)
            if sha:
                return sha, f"merge-base with {trunk}"
    up = git_ok("rev-parse", "--abbrev-ref", "@{upstream}")
    if up:
        sha = git_ok("merge-base", "HEAD", up)
        if sha:
            return sha, f"merge-base with {up} (unpushed + uncommitted)"
    return git("rev-parse", "HEAD").strip(), "HEAD (uncommitted only)"


def changed_files(base: str) -> list[str]:
    tracked = git("diff", "-z", "--name-only", "--no-renames", base).split("\0")
    untracked = git("ls-files", "-z", "-o", "--exclude-standard").split("\0")
    return sorted((set(tracked) | set(untracked)) - {""})


def go_packages() -> list[dict]:
    out = subprocess.run(["go", "list", "-e", "-json", "./..."], check=True, capture_output=True, text=True).stdout
    pkgs, dec, i = [], json.JSONDecoder(), 0
    while i < len(out):
        while i < len(out) and out[i].isspace():
            i += 1
        if i >= len(out):
            break
        obj, i = dec.raw_decode(out, i)
        pkgs.append(obj)
    return pkgs


def select(changed: list[str]) -> tuple[list[str], list[str], dict[str, list[str]]]:
    pkgs = go_packages()
    root = Path.cwd().resolve()
    rel = {p["ImportPath"]: str(Path(p["Dir"]).resolve().relative_to(root)) for p in pkgs}
    by_dir = {rel[p["ImportPath"]]: p for p in pkgs}
    importers: dict[str, set[str]] = {}
    for p in pkgs:
        for imp in set(p.get("Imports", []) + p.get("TestImports", []) + p.get("XTestImports", [])):
            importers.setdefault(imp, set()).add(p["ImportPath"])

    selected: set[str] = set()
    unmapped: list[str] = []
    why: dict[str, list[str]] = {}
    skip = excluded()
    for f in changed:
        if IGNORED.search(f) or LINT_ONLY.search(f) or is_excluded(f, skip):
            continue
        if SHARED.search(f):
            unmapped.append(f"{f}  (shared file: only a full run checks it)")
            continue
        d = PurePosixPath(f).parent
        while str(d) not in by_dir and str(d) != ".":
            d = d.parent
        pkg = by_dir.get(str(d))
        if not pkg:
            unmapped.append(f"{f}  (outside every package: a full run, or name the package)")
            continue
        own = pkg["ImportPath"]
        code = f.endswith(".go") and not f.endswith("_test.go")
        hit = ({own} | importers.get(own, set())) if code else {own}
        dirs = {"./" + rel[h] if rel[h] != "." else "." for h in hit if h in rel}
        selected |= dirs
        why[f] = sorted(dirs)
    return sorted(selected), unmapped, why


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--base", help="git ref to compare against (default: see above)")
    args = ap.parse_args()

    base, how = pick_base(args.base)
    changed = changed_files(base)
    selected, unmapped, why = select(changed)

    err = sys.stderr
    print(f"[select_tests] base {base[:10]} ({how}); changed files: {len(changed)}", file=err)
    for f, hit in why.items():
        shown = ", ".join(hit[:4]) + (f" ... +{len(hit) - 4}" if len(hit) > 4 else "")
        print(f"  {f} -> {shown}", file=err)
    for u in unmapped:
        print(f"  NOT MAPPED: {u}", file=err)
    for s in selected:
        print(s)
    if not selected and unmapped:
        return 2
    return 0


if __name__ == "__main__":
    sys.exit(main())
