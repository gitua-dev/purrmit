# Real archives for the fetch code

One real, small archive per kind that `internal/fetch` reads, recorded on 2026-12-04 with
`scripts/capture_registries.sh extras` (User-Agent `purrmit/dev`, no token). `requests.tsv` here
holds file, status, method, address for each. They are test data: read, never executed.

| File | Kind | Source | Pinned | Licence |
|---|---|---|---|---|
| `github_mysql_mcp_server_943ce83.tar.gz` | GitHub tarball (codeload) | `designcomputer/mysql_mcp_server`, a small Python MCP server; also holds a binary `.mcpb` (a zip) so the binary count is exercised | commit `943ce83816372a03e5872be5424ebfcf252aa5ac` (named in the pax global header `comment` of the archive itself); first folder `mysql_mcp_server-943ce83.../` | MIT (`LICENSE` inside, Dana K. Williams) |
| `npm_server-filesystem-2.4.1.tgz` | npm tarball, `package/` prefix | `@modelcontextprotocol/server-filesystem` 2.4.1 (`versions[v].dist.tarball`) | version 2.4.1 | the package says `SEE LICENSE IN LICENSE` but the tarball ships no LICENSE file; the repository `modelcontextprotocol/servers` is MIT AND Apache-2.0 (licensing transition) |
| `pypi_mcp_server_fetch-2026.11.27.tar.gz` | PyPI source archive (sdist), first folder `mcp_server_fetch-2026.11.27/` | `mcp-server-fetch` 2026.11.27 (`urls[]`, `packagetype: sdist`) | version 2026.11.27 | MIT |
| `pypi_mcp_server_fetch-2026.11.27-py3-none-any.whl` | PyPI wheel (a zip), no common prefix | same release (`packagetype: bdist_wheel`) | version 2026.11.27 | MIT (`dist-info/licenses/LICENSE` inside) |

Archives of published versions never change, so these files stay byte-identical to a fresh
download of the same address.

Facts the code was written against (settled with real requests, 2026-12-04):

- A GitHub codeload tarball starts with a pax global header (`TypeXGlobalHeader`) whose
  `comment` record is the full 40-character commit hash. The root folder is `<repo>-<ref>/`
  (the ref as asked: `HEAD`, a branch or the full commit hash).
- `codeload.github.com` answers `404` with the plain-text body `404: Not Found` both for a missing
  repository and for a missing ref (`../registries/codeload_missing_*_404.txt` and `.headers`).
- npm: `versions[v].dist.tarball` is the tarball address; `dist` carries `unpackedSize` and
  `fileCount` but no packed size.
- PyPI: `urls[]` (the files of the latest release) and `releases[v][]` carry `packagetype`
  (`sdist`, `bdist_wheel`), `url`, `size`, `upload_time_iso_8601`, `yanked`.
