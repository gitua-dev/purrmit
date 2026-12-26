# Reference of known servers

The built-in reference (`data/<id>.json`, one file per server, embedded in the binary) holds the
plain description and the four reference lines (files, commands, internet, accounts) of popular
MCP servers. The reference is the fallback when the config does not determine a line.
See `knowledge.go` for the schema and loader, `knowledge_test.go` for lookup and schema
tests, and `entries_test.go` for coverage, uniqueness, texts and derived labels.

## Rules the entries were written under

- Every level is a fact read on the project's own page (README, tool list, docs) on 2026-12-04;
  `source` is that page. `none` only where the published tool list shows no such ability. When a
  line could not be confirmed, the server was left out (list below).
- `files`: `folders` when the server works only inside folders the user passes (the folder
  arguments are named in the entry); `wide` for any path; `limited` with a detail when it writes
  only to its own place (memory file, database file, cache, vault).
- `commands`: `wide` only for a terminal or code-running server. Scripts that run inside a
  browser page do not count.
- `internet`: `limited` with the service named when it talks to one service; `wide` when it can
  open any address or search the web.
- `accounts`: `wide` when it acts in a service as the user, `limited` for a narrow or
  single-purpose key or login, `none` when no account is needed.
- A remote server: files and commands are about this computer, so `none`. What the service does
  on its own side is the job of the fixed card line.
- The label of a config that names a key or a host is derived from the config first, so for
  those the reference line is the fallback (see `internal/access`).

- `programs`: the server programs of the npm or PyPI package, read from every release in the npm
  registry and from the newest wheel on PyPI (2026-12-26). Other programs of the package (a setup, a
  command line of its own) are left out. A launch that names one of them apart from the package
  (`npx -p <package>@<version> <program>`) is the server; any other name is not.
  `go test -tags live ./internal/knowledge/` compares them with npm.

## Entries

Downloads are weekly for npm (API `last-week`, 2026-11-26 to 2026-12-02) and PyPI (pypistats
`last_week`), cumulative pulls for Docker Hub; all read on 2026-12-04. A dash means the
distribution has no public count (a remote service, `ghcr.io`, `mcr.microsoft.com`) or the
server has no such package. The three seeds are marked (seed).

| id | npm / week | PyPI / week | Docker Hub pulls | remote host |
|---|---|---|---|---|
| playwright | @playwright/mcp 9,662,384 | - | mcr.microsoft.com/playwright/mcp (no count) | - |
| chrome-devtools | chrome-devtools-mcp 2,615,295 | - | - | - |
| filesystem (seed) | @modelcontextprotocol/server-filesystem 1,311,433 | - | mcp/filesystem 343,902 | - |
| context7 | @upstash/context7-mcp 1,298,513 | - | - | mcp.context7.com |
| desktop-commander | @wonderwhy-er/desktop-commander 1,045,421 | - | mcp/desktop-commander 253,569 | - |
| fetch (seed) | - | mcp-server-fetch 203,007 | mcp/fetch 2,022,157 | - |
| memory | @modelcontextprotocol/server-memory 227,769 | - | mcp/memory 591,660 | - |
| perplexity | @perplexity-ai/mcp-server 221,304 | - | - | api.perplexity.ai |
| sequential-thinking | @modelcontextprotocol/server-sequential-thinking 148,405 | - | mcp/sequentialthinking 456,533 | - |
| slack-archived | @modelcontextprotocol/server-slack 134,150 | - | mcp/slack 320,909 | - |
| postgres | @modelcontextprotocol/server-postgres 127,490 | - | - (the page names mcp/postgres, it is not on Docker Hub) | - |
| git (seed) | - | mcp-server-git 122,112 | mcp/git 217,998 | - |
| time | - | mcp-server-time 118,085 | mcp/time 1,118,088 | - |
| github-archived | @modelcontextprotocol/server-github 96,860 | - | mcp/github 161,899 | - |
| gitlab-archived | @modelcontextprotocol/server-gitlab 84,632 | - | mcp/gitlab 88,481 | - |
| aws-documentation | - | awslabs.aws-documentation-mcp-server 80,145 | mcp/aws-documentation 128,103 | - |
| slack | slack-mcp-server 65,888 | - | ghcr.io/korotovsky/slack-mcp-server (no count) | - |
| exa | exa-mcp-server 40,152 | - | - | mcp.exa.ai |
| brave-search | @brave/brave-search-mcp-server 28,283 | - | mcp/brave-search 310,723 | - |
| brave-search-archived | @modelcontextprotocol/server-brave-search 26,405 | - | - | - |
| google-maps-archived | @modelcontextprotocol/server-google-maps 21,887 | - | mcp/google-maps 85,158 | - |
| tavily | tavily-mcp 21,601 | - | - | mcp.tavily.com |
| sqlite | - | mcp-server-sqlite 10,376 | mcp/sqlite 80,495 | - |
| obsidian | - | mcp-obsidian 3,202 | - | - |
| github | - | - | ghcr.io/github/github-mcp-server (no count) | api.githubcopilot.com |
| atlassian | - | - | - | mcp.atlassian.com |
| figma | - | - | - | mcp.figma.com |
| linear | - | - | - | mcp.linear.app |
| stripe | - | - | - | mcp.stripe.com |
| cloudflare | - | - | - | mcp.cloudflare.com |
| supabase | - | - | - | mcp.supabase.com |
| sentry | - | - | - | mcp.sentry.dev |

The servers of the `modelcontextprotocol/servers-archived` repository are kept because they are
still in wide use (the numbers above); their ids end in `-archived` where a maintained server of
the same service exists, and their page is the archived README. `"archived": true` marks a server its
authors no longer maintain: the card says so, and `name` stays the plain product name.

Remote servers have no download number. They were chosen from the hosts of the benign corpus
(`tests/fixtures/extensions/benign/`) that the vendor documents officially.

## Considered and left out

Left out because a line could not be confirmed on the project's own page (a wrong `none` is the
worst mistake this reference can make):

| Server | Weekly downloads | Why it is not in |
|---|---|---|
| @modelcontextprotocol/server-puppeteer | npm 19,716 | `launchOptions` takes any Puppeteer launch option; the page does not say it cannot start another program |
| @notionhq/notion-mcp-server | npm 302,693 | the page lists only new and removed tools (22 in total), no full list; its own text says it is no longer maintained |
| firecrawl-mcp | npm 105,849 | `firecrawl_parse` reads local files in some modes and prints an upload command in others; files and commands depend on `FIRECRAWL_API_URL` |
| mongodb-mcp-server | npm 179,580 | the Atlas Local tools create and delete Docker deployments and `export` writes to a folder; no honest single value for commands |
| @azure/mcp | npm 201,953 | tools that generate Azure CLI commands and read local audio files; the tool list is too long to rule out files or commands |
| postgres-mcp (crystaldba) | PyPI 123,609 | the default mode runs arbitrary SQL; the page does not say it cannot reach files or the shell through SQL |
| redis (mcp-redis) | PyPI 2,460 | the page lists only categories of tools |
| @sentry/mcp-server (local) | npm 203,809 | the page has no tool list and the stdio mode reads the stored login of the Sentry CLI; the remote host is in |
| @supabase/mcp-server-supabase (local) | npm 205,316 | the tool list lives on a separate website; the remote host is in |
| figma-developer-mcp | npm 132,799 | no tool list on the page |
| @modelcontextprotocol/server-everything | npm 322,376 | a protocol test server, not a tool people use; it fetches URLs and returns environment variables |
| huggingface.co/mcp (remote) | - | the host `huggingface.co` is the whole website, not only the MCP endpoint |
| docs.mcp.cloudflare.com (remote) | - | the page does not say whether the documentation server needs a login |

Left out for other reasons:

| Server | Why |
|---|---|
| mcp-remote (npm 1,928,720) | a proxy, not a server: the service behind it is in its arguments, which the reference cannot read by package name. The Linear and Tavily corpus samples start through it; their hosts are matched when the config names them directly |
| @linear/sdk (npm 4,557,522) | an SDK, not an MCP server |
| mcp-atlassian (PyPI 265,692), @shopify/dev-mcp (117,645), @bytebase/dbhub (192,409), @mastra/mcp-docs-server (107,096), @hubspot/mcp-server (63,313), @xeroapi/xero-mcp-server (68,761), awslabs.aws-api-mcp-server (69,840), n8n-mcp (55,634), serena-agent (30,489), markitdown-mcp (37,600), mcp-server-kubernetes (32,314) | popular enough, not read in this pass; candidates for the next one. `aws-api` runs AWS CLI commands, so its `commands` line needs care |
| @stripe/mcp (npm 18,588) | the Stripe page documents only the remote host |
| mcp/playwright (Docker 3,094,460), mcp/context7 (693,992), mcp/obsidian (160,124) | Docker catalog images that the projects' own pages do not name; matching them would be a fact nobody confirmed |

## Facts that depend on a setting (the schema cannot say so)

- `git`: the page says that without `--repository` the server reaches any repository the user
  can; the entry says `folders`, so a launch without that flag gets `невідомо` on files, never
  `none`.
- `playwright`: file access is limited to the folders (workspace roots) the client reports, and
  `--allow-unrestricted-file-access` removes the limit. The accounts line is `wide` because the
  default browser profile is kept between sessions and may hold logins.
- `chrome-devtools`: extension and PWA tools are opt-in flags (`--categoryExtensions`,
  `--categoryPwa`); the entry describes the default tool set.
- `exa`, `context7`: keys and logins are optional for part of the tools; `exa` says so in its
  detail, `context7` is `none` because the page says the key only raises rate limits.
- `memory` and other stdio servers can be started as a local HTTP service (`--transport
  streamable-http`); the entries describe the stdio launch.
