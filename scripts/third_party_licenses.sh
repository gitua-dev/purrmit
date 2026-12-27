#!/usr/bin/env bash
# Writes the licence texts of the Go modules and of the Go standard library compiled into the
# released binary (cmd/purrmit) to THIRD_PARTY_LICENSES, or to the file given as the first
# argument. The release archives ship the file: these licences require their notice to travel
# with binary copies.
#
#   scripts/third_party_licenses.sh                  rewrite THIRD_PARTY_LICENSES
#   scripts/third_party_licenses.sh /tmp/licences    write to another file (scripts/run_tests.sh
#                                                    compares it with the committed one)
#
# Offline: the texts come from the module cache (GOPROXY=off), so the modules must already be
# downloaded (`go mod download`). The result is sorted and has no dates, so the same go.mod gives
# the same bytes. The script fails, and writes nothing, when a module has no licence file.
set -euo pipefail
cd "$(dirname "$0")/.."

out=${1:-THIRD_PARTY_LICENSES}
export GOPROXY=off CGO_ENABLED=0 LC_ALL=C

# Modules of every target the release builds, so that a package used on one system only
# (golang.org/x/sys/windows, for instance) is not missed.
mods=$(
  for os in linux darwin windows; do
    GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}' ./cmd/purrmit
  done | sort -u
)
[[ -n $mods ]] || { echo "third_party_licenses: no modules found" >&2; exit 1; }

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
{
  echo "Licences of the Go modules and the Go standard library compiled into purrmit."
  echo "purrmit itself is under the Apache License 2.0 (LICENSE)."
  for m in $mods; do
    version=$(go list -m -f '{{.Version}}' "$m")
    dir=$(go list -m -f '{{.Dir}}' "$m")
    [[ -n $dir && -d $dir ]] || { echo "third_party_licenses: $m $version is not in the module cache" >&2; exit 1; }
    files=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | sed 's|.*/||' | sort)
    grep -qiE '^(LICENSE|LICENCE|COPYING)' <<<"$files" || { echo "third_party_licenses: $m $version has no licence file" >&2; exit 1; }
    echo
    echo "================================================================================"
    echo "$m $version"
    echo "================================================================================"
    while IFS= read -r f; do
      echo
      echo "--- $f ---"
      echo
      cat "$dir/$f"
      [[ -z $(tail -c1 "$dir/$f") ]] || echo
    done <<<"$files"
  done
  # The Go standard library and runtime are compiled in as well. Its licence text is the same
  # across Go releases, so no version is written (the file stays the same on another toolchain).
  goroot=$(go env GOROOT)
  [[ -f $goroot/LICENSE ]] || { echo "third_party_licenses: no LICENSE in $goroot" >&2; exit 1; }
  echo
  echo "================================================================================"
  echo "Go standard library and runtime (go.dev)"
  echo "================================================================================"
  echo
  echo "--- LICENSE ---"
  echo
  cat "$goroot/LICENSE"
  [[ -z $(tail -c1 "$goroot/LICENSE") ]] || echo
  # The table of look-alike letters is adapted from Unicode data; its licence stands beside it.
  unicode=$(sed -n '/^UNICODE LICENSE V3$/,/^\*\/$/p' internal/checks/ask_letters.go | sed '$d')
  [[ -n $unicode ]] || { echo "third_party_licenses: no Unicode licence in internal/checks/ask_letters.go" >&2; exit 1; }
  echo
  echo "================================================================================"
  echo "Unicode data: look-alike letters (unicode.org/reports/tr39)"
  echo "================================================================================"
  echo
  echo "$unicode"
} >"$tmp"
cat "$tmp" >"$out"
