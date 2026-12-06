# BDS-296 verification — 2026-12-06

This record preserves the original local implementation and repair checkpoints; the post-clear section records the authorized integration checks. Fresh base product main: `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3`. Fresh Ky acceptance main: `8d0e962ef601d1a534bdb444f14fa7378bec36d9`, built with its own Nix shell, clean/unmodified. Actual generation identity and complete v1.7 reconciliation: [decisions](../docs/toolsmith-adoption/decisions.md). No parent stale checkout was used as a current base.

**Later license decision:** Beau selected MIT for the product after adoption landed at `2383a8fb28542f69192eaa9d60cd147ff18144bd`. The license/metadata/docs follow-up independently cleared exact tree `5c772bc35fcfdfca8ed586460e6802e108827fb2` with no findings; normal private main integration is authorized. Private distribution remains undecided and the repository remains private. Licensing-undecided statements in the dated implementation/repair checkpoints below describe their historical state, not the current decision. No historical test result or native attribution was changed for this follow-up. Exact landed identity and proportionate check/CI evidence accompany the delivery handoff; no runtime changes or new native calls were needed.

## Executed checks

| Command / scenario | Observed result |
|---|---|
| `nix develop --command make check race build` | Exit 0; ShellCheck passes, golangci-lint **0 issues**, all packages pass normal and race tests, static binary built. See `check-race-build.log`. |
| `nix develop --command go test -race -count=5 ./internal/tavily ./internal/server` | Exit 0; repeated cancellation/credential/redaction tests pass. |
| `nix build --no-link --print-out-paths` | Exit 0; package tests/build complete. Actual packaged ELF is statically linked Linux x86-64. Share `agent-guidance.md` exists, `assets.go` absent; packaged manifest executes. |
| `nix develop --command make cross-compile` | Exit 0; Linux amd64 and Darwin arm64 compile. **Not** Darwin runtime verification. |
| `nix develop --command make hooks` | Exit 0; local pre-commit and commit-msg hooks both installed. Release scripts/installer fixture tests run as part of Go suite; no real release invocation. |
| Actual built Toolsmith `check --json .`, run inside product Nix shell | Exit 0, `findings: []`; audits exactly C1.1, C1.2, C1.6, C2.1, C3.1, C3.10, C3.4, C3.6, C6.2, C6.3, C6.5, C6.6, C6.7, C7.5. **Not** runtime C4 proof or full semantic conformance. |

Original adoption native-test binary SHA256: `d67be17c4e5e14c857df0bf3818d6276bb4397c4f73ccab08ee0d3b3c51ee873`. Its build identity: version `d6aeec1-dirty`, commit `d6aeec1`, build date `2026-12-06T06:37:08Z`. This is historical native-test attribution, not the later round-1 repair binary. Dirty attribution is deliberate: source is uncommitted pending independent review, not a claimed release. The package differs in build attribution (fixed epoch/commit stamp), as documented in the flake.

## Independent review round 1 — trailing usage-output selector

Parent review outcome: **changes requested 1/5**, one confirmed P2. Reconstructed original source tree `caa0cda2fbed5417f9eab744cefb35cc7bee22f7`; no other blocker reported. `search --bogus --json` and `search --query public --max-results x --json=true` returned plain stderr because Cobra stopped before setting the global selector. `search --json --bogus` was a passing control.

Added `TestUsageErrorOutputSelection` through the public executable, then ran it **before** production edits: exit 1, five failed cases, eleven passing controls (`round1-selector-red.log`). The two reported trailing-selector cases and false/true overrides failed, demonstrating the regression rather than assuming it.

Repair: main passes one exact args vector to Execute; a separate, non-mutating pflag `ParseAll` pass uses the selected command's real flag metadata, with unknown flags tolerated and no domain value conversion. Only actual json flags select output. It respects explicit false, repeat precedence, `--`, attached values and values that happen to spell `--json` or `--json=false`. It does not set registered flag values, execute a verb, or replace Cobra's original validation/error/exit code. No token-text scan, HTTP request or new dependency.

The same test after repair exits 0: **16/16 pass** (`round1-selector-green.log`). Full `nix develop --command make check race build` plus actual Toolsmith checker pass, **0 lint issues**, checker `findings: []` (`round1-full-check.log`). Nix package and both crossbuilds pass again (`round1-package.log`, `round1-cross-build.log`), with static ELF, share assets and packaged manifest checked. Repair binary SHA256 `af205f00e7ee97cd3c25c9691c5e6645573e853fe4e9032af8a666173269794d`, build date `2026-12-06T06:54:51Z` (same dirty/base attribution). Original `live-cli.json`, `ky-native-summary.json` and native-history evidence remain unchanged; no new vendor/model calls. The existing native evidence archive SHA256 remains `4b20cd160cd56c5d5570d478eaceca0504b59c5fa05fd78392691b638c150c26`.

This repair affects offline CLI usage-error presentation only, not search/MCP behavior, ownership, guidance, credential policy or native integration. Native inference remains deterministic, Pi projection is not a Pi-account trial, Darwin crossbuild is not runtime, and hosted new-app CI awaits authorization to push. Still uncommitted/unpushed; no landing or publication authorized. Product license/private distribution remain pre-shipping decisions.

WIP was resumed for the round-1 repair, findings appended and paused again for re-review. Exactly one sync pass followed this turn's WIP verbs: exit 1, `sync.failed: Repo is not actively paired`. No mapping/account/server project change.

## Independent review round 2 — malformed long-option syntax

Parent review outcome: **changes requested 2/5**, one remaining confirmed P2, round-1 source tree `eb74f39438dff816052e582bb580841277b5fb41` independently reconstructed. Parent's 32-case offline matrix and full Nix checks passed; no other issue confirmed in the repair delta. `ParseAll`'s unknown-flag allowance did not include invalid long syntax: `search ---bogus --json` and `search --=bogus --json` returned plain stderr, while a trailing `--json=false` after such a token could not undo an earlier true selector.

Before production edits, added executable cases spanning both invalid-name prefix families, seven spellings with/without attached text, selectors before/after, trailing false/repeated selectors, terminators, declared string/integer values containing malformed-looking bytes, and selector-like values after a malformed token. Added explicit opaque query, command-valued query and MCP/install value controls. The unchanged round-1 code gave **21 failures / 83 passing controls** (`round2-selector-red.log`), not just the two reported names.

Repair: replace the secondary `ParseAll` call with a non-validating, metadata-driven arity walk. It skips only actual declared values, honors attached/optional values and short-flag clusters, and stops at a standalone `--`. It never deletes/reorders tokens or sets command flag values. Unknown or malformed options do not terminate output selection. Cobra receives the unchanged argv and remains the only authority for validation, original error messages and exit 2. JSON selection still uses boolean conversion and last valid explicit selection, not substring matching.

The same focused executable matrix after repair: **104/104 pass** (`round2-selector-green.log`), including preserved human/JSON diagnostics, empty stdout, the original unknown/typed/repeated/terminator/value controls and opaque/command-value/admin/MCP controls. Malformed-looking **declared values** remain values: tests assert Cobra's original unknown-flag or invalid-integer error rather than treating these values as bad option syntax. No external calls are needed or performed; original native acceptance attribution and archive remain unchanged.

Full `nix develop --command make check race build` passes with **0 lint issues**; actual Toolsmith checker has `findings: []` (`round2-full-check.log`). Round-2 local binary SHA256 `25edf2fcff8838c6925da09509c1a30d616138cf9d482117668b5d947774aec1`, build date `2026-12-06T07:06:44Z`, with unchanged dirty/base attribution. This is offline repair attribution, not a new native/provider acceptance claim. Source and complete replacement patch remain against original product base `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3`; no commit, push or landing. License/private distribution remain pre-shipping choices, and previous native-inference/Pi-account/Darwin-runtime/hosted-CI limitations remain.

Nix package build/static ELF/share-assets/packaged-manifest checks and Linux amd64/Darwin arm64 crossbuilds also pass again (`round2-package.log`, `round2-cross-build.log`, `round2-package-manifest.json`). No claim of native Darwin execution. WIP was resumed, repair findings appended and paused for the same reviewer's re-review. This turn's single sync pass after WIP verbs again exited 1, `sync.failed: Repo is not actively paired`; no unrelated binding or account/project creation.

## Independent round 3 CLEAR and post-clear integration

Parent reported independent round 3 **CLEAR**, with **2/5 changes-requested outcomes**. Its reviewer reconstructed complete tree `39a1d4bd9a19aa3c9359d9d5c619c84b14816f4a`, verified archive equality, reran full check/race/build with zero lint issues, the uncached 104-case selector suite and a separate 97-case executable matrix. Those independent results are attributed to the parent reviewer, not claimed as this checkout's additional matrix.

Post-clear fetch found product `origin/main` still at the exact original base; staging this checkout reconstructed the same cleared tree. No runtime, test, asset, dependency or ownership changes were needed to integrate it. Only this verification record and the decisions record were updated for the new review/authorization state.

This checkout reran `nix develop --command make check race build`, followed by uncached verbose CLI and server suites (public CLI errors/manifest/assets, all disposable Ky/Pi ownership/recovery cases, executable stdio initialize/list/call/reuse and fixture cancellation/reuse). All passed, with **0 lint issues**. `pre-commit run --all-files`, both crossbuilds and the actual Toolsmith checker also passed (`findings: []`). Full integration/package logs and exact committed-head package identity accompany the final source handoff rather than being mislabeled as historical native evidence.

No new public Tavily or live-model calls were made for this unchanged offline selector. Original native-test binary, request IDs, history hash and deterministic-inference attribution below remain unchanged. Crossbuilds do not establish Darwin runtime; Pi projection does not establish Pi-account execution. Licensing/private distribution remain pre-release choices. Normal private code integration does not authorize a release, deployment, daily installation, visibility change or history rewrite.

## Disposable lifecycle, real executable

`internal/cli/e2e_test.go` builds the actual application once, then uses isolated HOME plus **all** XDG roots and empty Tavily key. No daily installation is read or changed.

- Ky and Pi: missing → installed/current; no-write current under force (same output inode and same receipt inode/mtime); version-only receipt attribution does not make content stale; access-mode upgrade changes desired output without changing operator main config; doctor default keyed correctly sees keyless output stale.
- Modified owned skill and missing owned member refuse normal install and uninstall; explicit scoped force repairs. Identical unreceipted output is still `unowned_conflict`; invalid receipt becomes `incompatible` and refuses even force. Successful uninstall removes only recorded outputs, returns to missing and preserves neighbors/main disables byte-for-byte.
- Destination and ancestor symlinks refuse without altering external bytes. A forged receipt naming `other.yaml` cannot expand compiled scope or delete its foreign content. Bare autodetection skips absent targets, continues from a refused Ky to successful Pi, and emits `install.findings-present` rather than hiding either outcome. Named installation works without discovery.
- Required query, unsupported extra positionals, invalid mode/count, human and JSON error paths, literal argument usage, manifest kinds/required metadata, independent canonical digest calculation and repeatability. Asset override materializes into installed prose; invalid multiline description refuses rather than corrupting frontmatter.

`internal/cli/recovery_test.go` exercises these same app targets with a **build-only Go overlay**. Injected errors occur after durable pending creation, a real member write, full member boundary, committed receipt before cleanup, and uninstall removal. Doctor retains incomplete-operation evidence; normal force cannot bypass it; wrong-verb recovery refuses; explicit same-verb recovery finishes without replaying unrelated effects. An intervening operator edit refuses even recover+force and remains intact. This is a narrow test seam, not shipped environment behavior. Generic generated ownership code is retained (only import ordering formatted); its ordinary local lock/scope semantics do not promise a cross-root transaction or protection from arbitrary adversarial writers.

## Search and stdio

Retained client tests exercise both authentication modes, no fallback/retry, cancellation, source citations, escaped recursive redaction (object keys and values), exact `9007199254740993` metadata, unknown source shapes, sanitized error content, and response metadata preservation. These use deterministic fixture HTTP services, not a live Tavily key.

`TestExecutableMCPMissingKeyAndReuse` drives the actual binary using SDK CommandTransport: initialize, list the one search tool, call twice with different queries, receive missing-key **tool** errors and keep discovery usable, with no process error/stderr noise. `TestMCPCancellationKeepsServerUsable` uses injected IOTransport pipes and fixture HTTP: cancellation reaches HTTP; a later distinct request succeeds; exactly two HTTP calls, no replay. `TestMCPDiscoveryCallAndMissingCredentials` additionally covers success/schema/discovery and local keyed rejection. Actual successful executable MCP use is covered below through Ky.

## Authorized public CLI and actual Ky

CLI keyless public lookup completed with three source records and request ID `fede70f3-6dae-42bf-922d-2fae98945ebb`; raw sanitized result is `live-cli.json`. It was an explicit keyless CLI request, not a fixture or claim about a keyed account.

After final chassis/error/reconciliation changes, ran:

```sh
python3 scripts/ky-acceptance.py \
  --ky /home/user/workspace/repo/.amp/in/orb-backup/ky-bds296/.amp/bin/kyl \
  --binary /home/user/workspace/repo/.amp/in/orb-backup/ky-tavily-bds296/bin/ky-tavily \
  --root /home/user/workspace/repo/.amp/in/orb-backup/bds296-final-native --live-keyless
```

Exit 0, status `passed`; session `1c5873f1f6c8781db221a066`, Tavily request `4e3f073d-d67f-4a11-858b-41d0a50de330`. The installed direct fragment was accepted by real Ky, its installed skill expanded into native history, the namespaced MCP tool executed this binary, and actual Tavily evidence produced an original-source citation. Native main-file explicit server/skill disables were checked using Ky's effective config. No Ky source/backend change.

Reopen rendered retained citation without another tool/inference request. Inference peer requests stayed exactly 2 for the original tool-call/result cycle; history SHA256 stayed `6f50a1fa100966c05ce540758a452277d68e86320488a26aff0496ef7d5eb108`. The complete disposable root (effective config, native history, transcript/reopen and sanitized live result) remains in this thread's scratch backup and is included in the review evidence archive. An earlier successful same-implementation acceptance is reference only; the final run above is current-binary evidence.

**Limits:** inference is deterministic local code, not a live model; it proves tool/skill/content/persistence wiring, not model judgment or adherence. No Pi-account run or native keyed-auth trial, no Darwin runtime, no hosted new-app CI until authorized push, and no publisher-page verification. Cross-platform fixture/package tests are not substituted for those claims. No accounts, secret collection, provider/billing changes, daily installation, remote branch/history/default change, publication or release occurred. Existing operator services were not restarted. Test-owned subprocesses ended normally; retained histories/evidence were not deleted.

## Delivery and next boundary

The parent cleared the implementation and authorized normal commit/push to the existing private main branch under Beau's post-clear procedure. Exact landed commit, remote/CI identity, complete patch/source hashes and final WIP state accompany the final handoff; this source record does not predict those external results. MIT upstream notices are retained; Beau subsequently selected product MIT, while private distribution remains an explicit pre-shipping decision. Historical C6.6 commit-one exception is recorded rather than erased. Local WIP planning matter `bds-296` was resumed for integration, with finish and exactly one final sync to follow delivery. Previous sync attempts returned `sync.failed: Repo is not actively paired`; account-wide listing had no matching planning/ky-tavily Repo. No unrelated Ky mapping or server account/project is created to bypass that limitation. Vendored upstream whitespace is preserved verbatim; `git diff --check HEAD -- . ':!vendor'` passes.
