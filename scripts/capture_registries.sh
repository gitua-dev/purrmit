#!/usr/bin/env bash
# Captures real, read-only responses of the public services purrmit talks to.
# Output: tests/fixtures/registries/<name>.json plus requests.tsv (file, status, method, url, body).
# Only public package names are sent. Maintainer e-mail addresses are blanked after capture.
# Usage: capture_registries.sh          re-records everything (registries + archives)
#        capture_registries.sh extras   records only the answers the fetch package needs: rate-limit
#                                       headers, codeload 404s and the four sample archives;
#                                       existing requests.tsv rows are kept
#        capture_registries.sh trees    records only the listings and single files of GitHub
#                                       repositories; existing requests.tsv rows are kept
# The User-Agent is the one the app sends: nothing identifies the user or the machine.
set -euo pipefail
UA='purrmit/dev'
root="$(cd "$(dirname "$0")/.." && pwd)"
mode=${1:-all}
cd "$root/tests/fixtures/registries"
[[ $mode == extras || $mode == trees ]] || : > requests.tsv
addrow() { # addrow <file> <code> <method> <url> <body>: one row, replacing an older one of the file
  [[ -f requests.tsv ]] && { awk -F'\t' -v f="$1" '$1 != f' requests.tsv > requests.tsv.new; mv requests.tsv.new requests.tsv; }
  printf '%s\t%s\t%s\t%s\t%s\n' "$@" >> requests.tsv
}
cap() { # cap <file> <url> [json-body]
  local out=$1 url=$2 body=${3:-} code
  if [[ -n $body ]]; then
    code=$(curl -sS -m 30 -o "$out" -w '%{http_code}' -H "User-Agent: $UA" -X POST -d "$body" "$url")
  else
    code=$(curl -sS -m 30 -o "$out" -w '%{http_code}' -H "User-Agent: $UA" "$url")
  fi
  printf '%s\t%s\t%s\t%s\t%s\n' "$out" "$code" "${body:+POST}${body:-GET}" "$url" "$body" | sed 's/\tPOST{[^\t]*\t/\tPOST\t/' >> requests.tsv
}
capx() { # capx <file> <url> [accept]: a GET recorded with a row that replaces an older one
  local out=$1 url=$2 accept=${3:-*/*} code
  code=$(curl -sS -m 60 -o "$out" -w '%{http_code}' -H "User-Agent: $UA" -H "Accept: $accept" "$url")
  addrow "$out" "$code" GET "$url" ""
}
trees() { # the listing of a repository at a ref, and its files one by one
  # Eleven requests of the 60 an hour. Without them the refusal, which names the address of this
  # computer, would be recorded in place of the answers.
  local left
  left=$(curl -sS -m 30 -H "User-Agent: $UA" https://api.github.com/rate_limit |
    python3 -c 'import json, sys; print(json.load(sys.stdin)["resources"]["core"]["remaining"])')
  if (( left < 11 )); then
    echo "only $left GitHub API requests left in this hour, 11 are needed" >&2
    exit 1
  fi
  local api=https://api.github.com/repos raw=https://raw.githubusercontent.com
  local mysql=designcomputer/mysql_mcp_server mysqlc=943ce83816372a03e5872be5424ebfcf252aa5ac
  local orm=prisma/orm ormc=2708915d16ce977bc629ab6d2f923948c70c20dc
  # A listing by hash, by the default branch, by a branch with a slash and by an annotated tag;
  # next to the last three, the commit the ref stands for, as the commits API names it.
  capx github_tree_mysql_mcp_server_943ce83.json "$api/$mysql/git/trees/$mysqlc?recursive=1"
  capx github_tree_mysql_mcp_server_HEAD.json "$api/$mysql/git/trees/HEAD?recursive=1"
  capx github_commit_mysql_mcp_server_HEAD.txt "$api/$mysql/commits/HEAD" application/vnd.github.sha
  capx github_tree_mysql_mcp_server_branch.json "$api/$mysql/git/trees/docs/read-only-user?recursive=1"
  capx github_commit_mysql_mcp_server_branch.txt "$api/$mysql/commits/docs/read-only-user" application/vnd.github.sha
  capx github_tree_cobra_v1.9.1.json "$api/spf13/cobra/git/trees/v1.9.1?recursive=1"
  capx github_commit_cobra_v1.9.1.txt "$api/spf13/cobra/commits/v1.9.1" application/vnd.github.sha
  capx github_tree_missing_repo_404.json "$api/designcomputer/does-not-exist-zz/git/trees/HEAD?recursive=1"
  capx github_tree_missing_ref_404.json "$api/$mysql/git/trees/no-such-ref-zz?recursive=1"
  capx github_tree_missing_hash_422.json "$api/$mysql/git/trees/0123456789012345678901234567890123456789?recursive=1"
  # 21,560 entries and 6 MB as sent; cut here to the entries of the root and of .claude/.
  capx github_tree_orm_cut.json "$api/$orm/git/trees/$ormc?recursive=1"
  python3 - github_tree_orm_cut.json <<'PY'
import json, sys
doc = json.load(open(sys.argv[1], encoding='utf-8'))
doc['tree'] = [e for e in doc['tree'] if '/' not in e['path'] or e['path'].startswith('.claude/')]
json.dump(doc, open(sys.argv[1], 'w', encoding='utf-8'), ensure_ascii=False, separators=(',', ':'))
PY
  # A link is served as the text of its target: the one link of that listing, and its target.
  local link
  link=$(python3 -c 'import json, sys
print(*[e["path"] for e in json.load(open(sys.argv[1]))["tree"] if e["mode"] == "120000"])' github_tree_orm_cut.json)
  capx raw_orm_link.txt "$raw/$orm/$ormc/$link"
  capx raw_orm_target.txt "$raw/$orm/$ormc/$(cat raw_orm_link.txt)"
  capx raw_missing_404.txt "$raw/$mysql/$mysqlc/no-such-file-zz.txt"
  # Every file of the repository whose archive of the same commit is in ../archives. The names
  # are flat and end in .txt, so none of them means anything to git or to a tool.
  mkdir -p raw_mysql_mcp_server_943ce83
  local f
  while IFS= read -r f; do
    capx "raw_mysql_mcp_server_943ce83/${f//\//__}.txt" "$raw/$mysql/$mysqlc/$f"
  done < <(python3 -c 'import json, sys
for e in json.load(open(sys.argv[1]))["tree"]:
    if e["type"] == "blob": print(e["path"])' github_tree_mysql_mcp_server_943ce83.json)
}
if [[ $mode == trees ]]; then
  trees
  cut -f1,2 requests.tsv
  exit
fi
if [[ $mode != extras ]]; then
trees
cap npm_server-filesystem.json            'https://registry.npmjs.org/@modelcontextprotocol%2Fserver-filesystem'
cap npm_server-github_deprecated.json     'https://registry.npmjs.org/@modelcontextprotocol%2Fserver-github'
cap npm_missing_404.json                  'https://registry.npmjs.org/@modelcontextprotocol%2Fserver-does-not-exist-zz'
cap npm_downloads_server-filesystem.json  'https://api.npmjs.org/downloads/point/last-week/@modelcontextprotocol/server-filesystem'
cap pypi_mcp-server-fetch.json            'https://pypi.org/pypi/mcp-server-fetch/json'
cap pypi_missing_404.json                 'https://pypi.org/pypi/mcp-server-does-not-exist-zz/json'
cap osv_postmark-mcp_malicious.json       'https://api.osv.dev/v1/query' '{"package":{"name":"postmark-mcp","ecosystem":"npm"}}'
cap osv_server-filesystem_0.6.2_vulns.json 'https://api.osv.dev/v1/query' '{"package":{"name":"@modelcontextprotocol/server-filesystem","ecosystem":"npm"},"version":"0.6.2"}'
cap osv_clean_empty.json                  'https://api.osv.dev/v1/query' '{"package":{"name":"mcp-server-fetch","ecosystem":"PyPI"},"version":"2025.1.17"}'
cap github_repo_mcp-servers.json          'https://api.github.com/repos/modelcontextprotocol/servers'
cap github_repo_skills.json               'https://api.github.com/repos/anthropics/skills'
cap github_repo_missing_404.json          'https://api.github.com/repos/modelcontextprotocol/does-not-exist-zz'
cap mcp-registry_search_filesystem.json   'https://registry.modelcontextprotocol.io/v0/servers?search=filesystem&limit=3'
fi
# --- fetch: rate-limit headers, codeload 404s, sample archives -------------------
caph() { # caph <body-file> <header-file> <url>: like cap, and keeps the response headers
  local out=$1 hdr=$2 url=$3 code
  code=$(curl -sS -m 30 -o "$out" -D "$hdr" -w '%{http_code}' -H "User-Agent: $UA" "$url")
  addrow "$out" "$code" GET "$url" ""
}
# /rate_limit does not count against the limit; its headers are the ones every GitHub answer
# carries (x-ratelimit-limit, -remaining, -used, -reset as epoch seconds).
caph github_rate_limit.json github_rate_limit.headers 'https://api.github.com/rate_limit'
caph codeload_missing_repo_404.txt codeload_missing_repo_404.headers 'https://codeload.github.com/designcomputer/does-not-exist-zz/tar.gz/HEAD'
caph codeload_missing_ref_404.txt codeload_missing_ref_404.headers 'https://codeload.github.com/designcomputer/mysql_mcp_server/tar.gz/no-such-ref-zz'
# A search with no match: the shape of "nothing found" is {"servers":[],"metadata":{"count":0}}.
capx mcp-registry_search_nomatch.json 'https://registry.modelcontextprotocol.io/v0/servers?search=zzqqxxnotaserver&limit=3'
# The document of one release (PyPIPackage with a version): info and urls of that release, no
# "releases" map. Recorded 2026-12-04.
capx pypi_mcp-server-fetch_2025.1.17.json 'https://pypi.org/pypi/mcp-server-fetch/2025.1.17/json'
capp() { # capp <file> <url> <json-body>: a POST recorded with a row that replaces an older one
  local out=$1 url=$2 body=$3 code
  code=$(curl -sS -m 30 -o "$out" -w '%{http_code}' -H "User-Agent: $UA" -X POST -d "$body" "$url")
  addrow "$out" "$code" POST "$url" "$body"
}
# A package npm took down (sample 017), npm's placeholder for a malicious one (sample 018),
# and the lists for the latest versions of the recorded packages.
capx npm_postmark-mcp_unpublished.json 'https://registry.npmjs.org/postmark-mcp'
capx npm_mcp-server-github_security.json 'https://registry.npmjs.org/mcp-server-github'
capp osv_mcp-server-github_malicious.json 'https://api.osv.dev/v1/query' '{"package":{"name":"mcp-server-github","ecosystem":"npm"}}'
capp osv_server-filesystem_2.4.1.json 'https://api.osv.dev/v1/query' '{"package":{"name":"@modelcontextprotocol/server-filesystem","ecosystem":"npm"},"version":"2.4.1"}'
capp osv_mcp-server-fetch_2026.11.27.json 'https://api.osv.dev/v1/query' '{"package":{"name":"mcp-server-fetch","ecosystem":"PyPI"},"version":"2026.11.27"}'

# MCP metadata requested by the package link checks.
capx mcp-registry_package_official-filesystem.json 'https://registry.modelcontextprotocol.io/v0/servers?search=io.github.modelcontextprotocol%2Fserver-filesystem&limit=50'
capx mcp-registry_package_server-filesystem.json 'https://registry.modelcontextprotocol.io/v0/servers?search=server-filesystem&limit=50'
capx mcp-registry_package_server-github.json 'https://registry.modelcontextprotocol.io/v0/servers?search=server-github&limit=50'
capx mcp-registry_package_mcp-server-fetch.json 'https://registry.modelcontextprotocol.io/v0/servers?search=mcp-server-fetch&limit=50'

cd ../archives
[[ $mode == extras ]] || : > requests.tsv
capa() { # capa <file> <url>: a binary archive, no transformation
  local out=$1 url=$2 code
  code=$(curl -sS -m 60 -o "$out" -w '%{http_code}' -H "User-Agent: $UA" "$url")
  addrow "$out" "$code" GET "$url" ""
}
# Pinned: the commit is the one named in the pax header of the archive (see README.md here).
capa github_mysql_mcp_server_943ce83.tar.gz 'https://codeload.github.com/designcomputer/mysql_mcp_server/tar.gz/943ce83816372a03e5872be5424ebfcf252aa5ac'
capa npm_server-filesystem-2.4.1.tgz 'https://registry.npmjs.org/@modelcontextprotocol/server-filesystem/-/server-filesystem-2.4.1.tgz'
capa pypi_mcp_server_fetch-2026.11.27.tar.gz 'https://files.pythonhosted.org/packages/45/1a/059b1f93810a12387857b883941d99aa521331227d6f73a280723f6a1832/mcp_server_fetch-2026.11.27.tar.gz'
capa pypi_mcp_server_fetch-2026.11.27-py3-none-any.whl 'https://files.pythonhosted.org/packages/75/97/3fe751a8c847795958cdddcda8025f2dc2c09dd80e272fa4674a73e9967d/mcp_server_fetch-2026.11.27-py3-none-any.whl'
cut -f1,2 requests.tsv
cd ../registries
python3 - <<'PY'
import json, glob, re
for f in glob.glob('*.json'):
    s = open(f, encoding='utf-8').read()
    s2 = re.sub(r'("[A-Za-z_]*email"\s*:\s*)"[^"]*"', r'\1""', s)
    if s2 != s:
        open(f, 'w', encoding='utf-8').write(s2)
PY
cut -f1,2 requests.tsv
