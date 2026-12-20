#!/usr/bin/env bash
# Targeted tests of the changed code by default; the full check on request.
#
#   scripts/run_tests.sh                    targeted: gofmt of changed files, go vet and go test -race of the
#                                           packages scripts/select_tests.py picks (changed + direct importers)
#   scripts/run_tests.sh --base <ref>       targeted against another base
#   scripts/run_tests.sh --full             full run: gofmt, go vet, licences, golangci-lint, go test -race ./...
#   scripts/run_tests.sh --force            full run even if this exact code was already green
#   scripts/run_tests.sh ./internal/cli/ -run TestRun     arguments go to `go test` as they are
#
# A green full run is remembered by a hash of the code (top-level documents excluded) in .git/test-green,
# so repeating it on unchanged code is skipped. Targeted runs are never skipped or remembered: the full
# run stays the gate of a candidate (indirect importers are caught only there).
set -euo pipefail
cd "$(dirname "$0")/.."

mode=targeted force="" base=()
case ${1:-} in
  --full) mode=full; shift ;;
  --force) mode=full; force=1; shift ;;
  --base) base=(--base "${2:?--base needs a ref}"); shift 2 ;;
esac

if [[ $mode == targeted ]]; then
  if [[ $# -gt 0 ]]; then
    exec go test "$@"
  fi
  rc=0
  pkgs=$(python3 scripts/select_tests.py "${base[@]}") || rc=$?
  if [[ $rc -eq 2 ]]; then
    echo "changed code maps to no package: run scripts/run_tests.sh --full, or name the package"
    exit 2
  elif [[ $rc -ne 0 ]]; then
    exit "$rc"
  fi
  if [[ -z $pkgs ]]; then
    echo "no Go code changed: nothing to test (scripts/run_tests.sh --full runs everything)"
    exit 0
  fi
  unformatted=$(git ls-files -co --exclude-standard -- '*.go' | xargs -r gofmt -l)
  if [[ -n $unformatted ]]; then echo "not formatted:"; echo "$unformatted"; exit 1; fi
  mapfile -t list <<<"$pkgs"
  echo "== go vet + go test -race on ${#list[@]} package(s)"
  go vet "${list[@]}"
  go test -race -timeout=25m "${list[@]}"
  echo "targeted run green (the full run is scripts/run_tests.sh --full)"
  exit 0
fi

code_key() {
  git ls-files -co --exclude-standard | while IFS= read -r f; do
    [[ $f =~ (^[^/]*\.md$|^docs/) || ! -f $f ]] || printf '%s %s\n' "$(git hash-object -- "$f")" "$f"
  done | LC_ALL=C sort -k2 | sha256sum | cut -c1-16
}
green_file="$(git rev-parse --git-dir)/test-green"
key=$(code_key)
if [[ -z $force ]] && grep -qx "$key" "$green_file" 2>/dev/null; then
  echo "full run already green on this code ($key), skipped; use --force to run anyway"
  exit 0
fi

lint="$(go env GOPATH)/bin/golangci-lint"
command -v golangci-lint >/dev/null 2>&1 && lint=golangci-lint

echo "== gofmt"
unformatted=$(git ls-files -co --exclude-standard -- '*.go' | xargs -r gofmt -l)
if [[ -n $unformatted ]]; then echo "not formatted:"; echo "$unformatted"; exit 1; fi
echo "== go vet"
go vet ./...
echo "== third-party licences"
licences=$(mktemp)
scripts/third_party_licenses.sh "$licences"
if ! cmp -s "$licences" THIRD_PARTY_LICENSES; then
  rm -f "$licences"
  echo "THIRD_PARTY_LICENSES is stale against go.mod: run scripts/third_party_licenses.sh and commit it"
  exit 1
fi
rm -f "$licences"
echo "== golangci-lint"
"$lint" run ./...
echo "== go test -race"
go test -race -timeout=25m ./...
echo "== go test, the long single-goroutine tests without -race"
# They skip under -race (envtest.SkipUnderRace, list in envtest.HeavySweeps): one goroutine, nothing to race, and
# under -race they kept a core busy for most of ten minutes.
sweeps=$(sed -n 's/^const HeavySweeps = "\(.*\)"$/\1/p' internal/env/envtest/race.go)
[[ -n $sweeps ]] || { echo "no HeavySweeps in internal/env/envtest/race.go"; exit 1; }
go test -count=1 -run "$sweeps" ./internal/tui/ ./internal/checks/

echo "$key" >> "$green_file"
echo "full run green ($key)"
