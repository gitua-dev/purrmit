#!/usr/bin/env bash
# Gate on real plugins: lists a folder of real Codex plugin caches (as ~/.codex/plugins/cache
# holds them) in a sandbox home, three times, and fails on anything bad, on more records worth a
# look than allowed, or when the median time is over the limit. The plugins are not part of this
# repository (their licences are their authors'); keep a copy outside it.
#
#   scripts/real_plugins.sh [cache-dir] [max-worth-a-look] [max-seconds]
#   default: ~/.cache/purrmit-real/codex-cache 0 3
set -euo pipefail
cd "$(dirname "$0")/.."
cache=${1:-$HOME/.cache/purrmit-real/codex-cache}
max_look=${2:-0}
max_secs=${3:-3}
[ -d "$cache" ] || { echo "real_plugins: no cache at $cache (skipped)"; exit 0; }
go build -o bin/purrmit ./cmd/purrmit
bin=$PWD/bin/purrmit
script=$(mktemp)
trap 'rm -f "$script"' EXIT
cat > "$script" <<SCRIPT
/usr/bin/mkdir -p "\$HOME/.codex/plugins"
/usr/bin/cp -r "$cache" "\$HOME/.codex/plugins/cache"
for n in 1 2 3; do
  s=\$EPOCHREALTIME; "$bin" list --json > "\$HOME/out.json" 2>/dev/null || true; e=\$EPOCHREALTIME
  echo "time \$s \$e"
done
/usr/bin/python3 -I -c '
import json, sys, collections
c = collections.Counter()
def walk(o):
    if isinstance(o, dict):
        if "outcome" in o and "kind" in o:
            c[o.get("verdict", "")] += 1
        for v in o.values(): walk(v)
    elif isinstance(o, list):
        for v in o: walk(v)
walk(json.load(open(sys.argv[1])))
print("verdicts", c.get("ok", 0), c.get("worth-a-look", 0), c.get("bad", 0))
' "\$HOME/out.json"
SCRIPT
out=$(scripts/sandbox.sh empty -- /bin/bash "$script")
median=$(echo "$out" | awk '/^time/ {print $3-$2}' | sort -n | sed -n 2p)
read -r ok look bad < <(echo "$out" | awk '/^verdicts/ {print $2, $3, $4}')
echo "real plugins: ok $ok, worth a look $look, bad $bad, median ${median}s"
fail=0
[ "$bad" -eq 0 ] || { echo "real_plugins: something bad on real plugins"; fail=1; }
[ "$look" -le "$max_look" ] || { echo "real_plugins: worth a look $look > $max_look"; fail=1; }
awk -v m="$median" -v l="$max_secs" 'BEGIN { exit !(m <= l) }' || { echo "real_plugins: median ${median}s > ${max_secs}s"; fail=1; }
exit $fail
