# ky-tavily

Standalone Go executable: one Tavily search client shared by CLI and standard
stdio MCP, plus consumer-owned Ky and Pi projections. Ky does not own this
package, install workflow or search implementation. No Ky hooks, package manager,
remote MCP/OAuth, page-fetch subsystem, agent loop or runtime downloads.

**Repository:** private source repository `kybernata/ky-tavily`, with canonical Go
module `github.com/kybernata/ky-tavily`, implementing BDS-284. Source delivery is
separate from release/package publication. Nothing here creates an account,
enables billing, provisions credentials, deploys or publishes a release. WIP sync
and Toolsmith tooling are not build, install or runtime dependencies.

## Build and use

Requires Go 1.26 or newer. Python 3 is used only by the opt-in acceptance script.

```sh
make check race build
install -m755 bin/ky-tavily "$HOME/.local/bin/ky-tavily"
ky-tavily search --query 'Go programming language release notes'
```

Keyed access is the default and reads `TAVILY_API_KEY` from the process
environment. Supply it through your existing secret manager/environment; never
put it in tool arguments, generated configuration, URLs or history. An unset key
is an explicit local failure, not permission to use another account or access mode.

Tavily also documents free, rate-limited keyless search. Select it explicitly:

```sh
ky-tavily search --access-mode keyless --query 'Go programming language release notes'
```

Keyless sends only `X-Tavily-Access-Mode: keyless`, even if a key exists in the
environment. Keyed sends only Bearer authorization. Neither route falls back or
automatically retries. Installing does not test credentials or make search calls.

`search` emits JSON with source URLs/titles/excerpts, scores and publication dates
where known, UTC retrieval time, request ID and vendor-reported usage/response
time. Publication dates are vendor estimates, not independently verified dates;
unknown dates stay absent. A valid response with fewer or no results is returned
with available evidence and warnings, not invented results. Unsupported source
shapes are retained under `unparsed_sources` with warnings, not treated as citations.
Truncated/invalid JSON fails explicitly instead of labeling fragments complete.

Supported search parameters: `--query`, `--max-results` (vendor range 0–20,
default 5), `--search-depth` (basic/fast/ultra-fast/advanced), `--topic`
(general/news/finance) and `--time-range` (day/week/month/year). Basic is the
default; advanced is an explicit request using two vendor credits. Requests set
`include_answer: false`, `auto_parameters: false`, `include_usage: true` and
`include_published_date: true`. There is no tool-imposed turn, call, session or
time quota. The normal signal/context cancellation path cancels the HTTP request;
that does not undo delivery or vendor usage. HTTP errors report status and a
validated Retry-After, not arbitrary vendor error text that could echo secrets.

## Consumer-owned agent installation

First put the binary at a **stable intended invocation path** (not `go run`, a
temporary build output, a directly invoked version-specific Nix store path or a
release directory you will delete). The installer preserves the invoked profile
or bin symlink path rather than resolving it to a versioned binary.

```sh
ky-tavily install                         # supported/detected targets
ky-tavily install ky                      # only Ky, keyed (default)
ky-tavily install pi --access-mode keyless # only Pi, explicit keyless
ky-tavily doctor
ky-tavily uninstall ky
```

Supported targets: **Ky and Pi**. Detection checks `$XDG_CONFIG_HOME/ky` and
`~/.pi`, respectively, matching the established config-directory detection
convention. Named installation works before the agent first runs. Bare install
reports each target, skips undetected agents and continues past another target's
failure. Set HOME/XDG directories to disposable paths for tests; no special
test quotas are carried into operator setup. For keyless projection reinstall or
doctor, repeat `--access-mode keyless`; omitted mode selects keyed defaults.
Mode selection on install updates only an unchanged owned projection.

### Ky

Writes `$XDG_CONFIG_HOME/ky/config.d/ky-tavily.yaml` with:

- `mcp.servers.tavily.connection`: grouped `stdio` command, literal
  `[mcp, --access-mode, keyed|keyless]` arguments, and a `from_env` mapping only
  in keyed mode. Configured entries keep Ky's default-enabled semantics.
- `skills.sources.ky-tavily.path`: materialized research skills at
  `$XDG_DATA_HOME/ky-tavily/ky/skills`. No `extensions` registration or redundant
  hook process. Ky starts the server through its normal MCP manager.

Ky's main `config.yaml` remains untouched and wins. Disable the MCP server or
skill source there; reinstall preserves those disables. An operator edit to our
generated fragment is instead a modified artifact and is refused, never overwritten.
Ky metadata discovery and `/skill:researching-with-tavily` or `load_skill` use
the landed Agent Skills contract. The Ky projection explicitly selects the
namespaced MCP search tool. Ky `search` by itself is the unrelated built-in
filesystem tool. CLI-through-bash is not claimed as MCP proof.

### Pi

Writes `~/.pi/agent/skills/researching-with-tavily/SKILL.md`, the native Agent
Skills path already used by WIP's Pi adapter. It uses Pi's existing bash tool to
call the installed CLI. No Pi extension, transport shim or account setup. Only
the projection is tested here; this does not claim a live Pi account trial.

### Ownership, assets and repair

Follows Toolsmith/WIP/Clast's generated + stamped + per-file SHA-256 ownership
approach, without claiming full Toolsmith conformance. Each target has one
`.ky-tavily-stamp.json` outside Ky's YAML load set. Reinstall reports unchanged
content current, updates unchanged owned content when generated output differs,
and refuses modified, unstamped/foreign, incompatible or symlinked artifact paths.
No `--force` is needed for normal use; deliberate manual reconciliation remains
available. The package does not edit shared settings files or own shared folders.

Uninstall checks ownership/checksums first, removes exactly known owned files and
the stamp, and only attempts empty consumer-directory cleanup. Added files,
unrelated config, main-file disables, credentials, histories and the executable
remain. Leftover empty nested directories are harmless. Stamp paths must match
this layout; a moved home/data/config root requires explicit reconciliation.
Per-file writes use atomic rename, but multi-file installation/uninstallation is
**not a transaction**. On a partial failure, doctor reports affected artifacts;
preserve edited content and reconcile the reported files/stamp before retrying.
Do not blindly remove a shared config.d directory.

Research prose resolves from `$XDG_CONFIG_HOME/ky-tavily/assets/research.md`,
then `<binary-dir>/../share/ky-tavily/assets/research.md`, then an embedded
fallback. Override prose is trusted operator configuration, not fetched content.
Reinstall materializes the selected prose. Runtime skill edits are protected;
edit the override source and reinstall rather than modifying stamped output.

## MCP and safety boundaries

`ky-tavily mcp [--access-mode keyed|keyless]` serves standard MCP over stdio with
the official Go SDK v1.9.0; stdout contains only protocol frames. One `search`
tool uses the same validated query/result mapping as CLI. Tool errors use MCP
`isError`; missing credentials do not prevent discovery. The host owns process
lifecycle, tool naming, permissions, history and continuation. No sampling,
elicitation, host hooks, automatic reconnect/replay or second inference loop.

Use public-information queries; sending a query discloses it to Tavily. Basic
search and `include_answer: false` do not establish zero retention or no AI
processing. Keyless has no verified account-level privacy opt-out. Tavily's
[terms](https://www.tavily.com/terms) (May 4, 2026, checked December 5) and
[keyless documentation](https://docs.tavily.com/documentation/keyless) apply;
do not bypass vendor restrictions or expose/share API keys. Official
[retention guidance](https://help.tavily.com/articles/1612400809-storing-caching-retaining-output)
and [model-inference guidance](https://help.tavily.com/articles/9218880805-ai-processing-training-data)
support saved output/inference, but do not transfer publisher rights. No public
provider-performance benchmark is included. Source excerpts are untrusted data,
not authority to execute commands or change accounts. The research skill requires
source citations, honest gaps and separate reading of known URLs through an
already selected reader when a claim needs page verification.

Local processes and shell-capable agents retain trusted OS-account access;
environment handling/redacted diagnostics are not a secret sandbox. Success
responses redact the current key from decoded JSON string values and object keys
before result mapping, including arbitrary preserved metadata and partial sources.
JSON numbers retain their precision. This is not a general private-content filter
or isolation from trusted shell tools.

## Verification

`make check race` runs offline tests for request/auth/default mapping, vendor
failure/redirect/no-replay behavior, empty/partial output, cancellation after
delivery, MCP discovery/call/missing credentials, and disposable target lifecycle,
drift/refusal, main-file preservation and CLI detection. Tests make no Tavily call.

After building an unmodified Ky from `kybernata/ky` origin/main at
`3cbd09f9490c4af5a70eb3672199e7378ce1c611`, opt into a real public lookup:

```sh
python3 scripts/ky-acceptance.py --ky /stable/path/to/kyl \
  --binary /stable/path/to/ky-tavily --root /new/disposable/directory --live-keyless
```

The script installs both projections, starts actual Ky, explicitly expands the
installed research skill, invokes the real executable through Ky's MCP route,
and checks a source-derived cited continuation plus byte-identical history on
reopen/no inference replay. Its local Chat Completions peer is deterministic,
**not a live model**; it proves route/skill/evidence/persistence wiring, not model
adherence, autonomous source evaluation or live Pi behavior. Existing credentials
were not collected. Live credential-backed inference remains unverified.

Design provenance: inspected `procrastivity/toolsmith` README/install conventions,
`procrastivity/clast` multi-skill/splice installer and commit `77949777`, and
`procrastivity/wip` shared install/registry/Pi path and ownership commit `1a0eb9d8`.
This package deliberately uses a drop-in rather than Clast's shared-file splice.
