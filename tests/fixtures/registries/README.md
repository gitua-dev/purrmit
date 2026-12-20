# Recorded answers of the public registries

Real, read-only answers recorded with `scripts/capture_registries.sh` (User-Agent `purrmit/dev`,
no token). `requests.tsv` maps each file to its request: file, status, method, address, body.
They are test data for `internal/fetch`. Maintainer e-mail fields are blanked after capture.

`../archives/` holds the real archives and has its own README.

## Not recorded: one shape from the documentation

`osv_paged_page1.json` and `osv_paged_page2.json` are **not** answers recorded from the
service and are **not** in `requests.tsv` (the capture script would drop them). OSV pages a
`/v1/query` answer only when it holds more than 1000 records or the query runs past 20 seconds;
two real tries on 2026-12-04 (`django` and `tensorflow` on PyPI, no version: 324 and 861
records, 0.9 MB and 4.4 MB) came back in one piece, with no `next_page_token`. So the paged
shape is coded against the documentation
(<https://google.github.io/osv.dev/post-v1-query/>, section "Pagination"): the answer carries
`next_page_token`, the next request repeats the query and adds `"page_token": <that token>`,
and the last answer has no token. The records inside are real ones cut from
`osv_postmark-mcp_malicious.json` (page 1) and `osv_server-filesystem_0.6.2_vulns.json`
(page 2); the token `CgwKCkdIU0EtaGM1NS1wNzM5LWo0OHc` is made up.

The documentation also says a page may hold only the token and no records; the test of the page
limit builds such pages itself.

Side finding of the same tries: an unversioned query of a popular package can be larger than
`MaxJSONBytes` (4.4 MB for `tensorflow`); `OSVQuery` then reports the registry as not working.
Queries with a version, which is what a check sends, are small.

## Packages a registry no longer serves (recorded 2026-12-06)

`npm_postmark-mcp_unpublished.json` is npm's answer for a package taken down after it was found
malicious (malicious sample `017`): no `versions` and no `dist-tags`, only `time.unpublished`.
`npm_mcp-server-github_security.json` is npm's placeholder for a malicious package (sample
`018`): the only version is `0.0.1-security`, described as "security holding package".
`osv_mcp-server-github_malicious.json` is recorded with one change: the attacker's endpoint in
the advisory text is replaced with `evil.example` (as in the corpus copy of sample `018`).

## Package metadata searches (recorded 2026-12-07)

The four `mcp-registry_package_*.json` files are public MCP Registry search responses from
`https://registry.modelcontextprotocol.io/v0/servers`. The filesystem results include multiple
releases and the unscoped search includes an unrelated package. Neither the github nor the
fetch search matched an entry.

## Licences

Most files hold facts (metadata, versions, error bodies). The npm and PyPI documents embed the
README of their package, and the OSV records carry the licence of their database. The sources
and licences are listed in `../THIRD_PARTY.md`.
