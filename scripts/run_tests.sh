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

# The parts below do not depend on each other and run side by side, each with its own log; the first
# failure does not stop the rest, and the run is green only when every part is.
logs=$(mktemp -d)
names=() pids=()
part() { # part <name> <command...>
  local name=$1; shift
  ("$@") >"$logs/$name" 2>&1 &
  names+=("$name"); pids+=($!)
}
finish() { # waits for the parts started so far
  local i bad=0
  for i in "${!pids[@]}"; do
    if wait "${pids[$i]}"; then
      echo "ok    ${names[$i]}"
    else
      bad=1
      echo "FAIL  ${names[$i]}"
      tail -n 60 "$logs/${names[$i]}"
    fi
  done
  names=() pids=()
  if [[ $bad -ne 0 ]]; then echo "logs: $logs"; exit 1; fi
}

check_format() {
  local unformatted
  unformatted=$(git ls-files -co --exclude-standard -- '*.go' | xargs -r gofmt -l)
  if [[ -n $unformatted ]]; then echo "not formatted:"; echo "$unformatted"; return 1; fi
}
check_licences() {
  scripts/third_party_licenses.sh "$logs/THIRD_PARTY" || return 1
  cmp -s "$logs/THIRD_PARTY" THIRD_PARTY_LICENSES && return 0
  echo "THIRD_PARTY_LICENSES is stale against go.mod: run scripts/third_party_licenses.sh and commit it"
  return 1
}
# shard <package> <n> <i>: the i-th of n parts of the tests of a package, from its test binary built with -race.
shard() {
  local bin="$logs/$1.test" tests
  tests=$("$bin" -test.list . | grep -E '^(Test|Example|Fuzz)' | grep -vxE "$timed" | awk -v n="$2" -v i="$3" 'NR % n == i { printf "%s%s", s, $0; s = "|" }') || return 1
  [[ -n $tests ]] || return 0
  cd "internal/$1" && "$bin" -test.timeout=45m -test.run "^($tests)\$"
}

# These packages have long tests that run one after another: several processes share them.
declare -A shards=([tui]=3 [actions]=3 [cli]=3)
# These tests hold the clock against a bound of a second: they run
# after the rest, on a quiet machine.
timed="TestFirstFrame200|TestTwoHundredServers"
cores=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)

echo "== gofmt, go vet, licences, golangci-lint"
part gofmt check_format
part vet go vet ./...
part licences check_licences
part golangci-lint "$lint" run ./...
finish

echo "== go test -race, and the long single-goroutine tests without it"
# They skip under -race (envtest.SkipUnderRace, list in envtest.HeavySweeps): one goroutine, nothing to race, and
# under -race they kept a core busy for most of ten minutes.
sweeps=$(sed -n 's/^const HeavySweeps = "\(.*\)"$/\1/p' internal/env/envtest/race.go)
[[ -n $sweeps ]] || { echo "no HeavySweeps in internal/env/envtest/race.go"; exit 1; }
for pkg in "${!shards[@]}"; do go test -race -c -o "$logs/$pkg.test" "./internal/$pkg"; done
mapfile -t others < <(go list ./... | grep -vE "/internal/($(IFS='|'; echo "${!shards[*]}"))\$")
export GOMAXPROCS=$((cores > 4 ? 2 : 1))
part race-others go test -race -timeout=45m -p $((cores > 4 ? 3 : 2)) "${others[@]}"
for pkg in "${!shards[@]}"; do
  for ((i = 0; i < shards[$pkg]; i++)); do part "race-$pkg-$i" shard "$pkg" "${shards[$pkg]}" "$i"; done
done
part sweeps go test -count=1 -timeout=45m -run "$sweeps" ./internal/tui/ ./internal/checks/ ./internal/check/ ./internal/cli/
finish
unset GOMAXPROCS
part timed go test -race -count=1 -run "^($timed)\$" ./internal/tui/ ./internal/cli/
finish
rm -rf -- "${logs:?}"

echo "$key" >> "$green_file"
echo "full run green ($key)"
