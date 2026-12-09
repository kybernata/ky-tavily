# BDS-296 — Toolsmith adoption

> Superseded: the release, visibility and private-distribution statements below predate the 2026-12 release-tracks decision (repository public, stable and unstable binary tracks; see ../tooling.md).

Design of record: Linear BDS-296 (explicitly started by Beau), the planning project's `docs/exploration-charter.md`, and the [Toolsmith assessment, stages 5–6](https://ampcode.com/artifacts/ky-tavily-toolsmith-assessment-a06d0038-4a00-49db-ab2c-125e732de771). This record implements that direction; it is not release authorization.

**Status:** Independent round 3 CLEAR, after two changes-requested outcomes. Beau's post-clear procedure authorized normal integration into the existing private repository's main branch. Beau subsequently selected MIT for the product; the narrow license follow-up independently cleared with no findings, authorizing normal private main integration. No release, daily installation or visibility change is authorized. Earlier local-only statements below describe their historical review checkpoints.

## D1 — Generate, then port

Actually cloned and built `procrastivity/toolsmith` at reviewed BDS-295 commit `26574ed4e3ebc80de2fcaaa53873ce3bf760bc95`, rather than copying a stale parent's chassis or calling old handwritten main conformant. Toolsmith version `v0.0.4-1-g26574ed`, commit `26574ed`, build date `2026-12-06T06:16:09Z`; binary SHA256 `3f181c3d98923dde69f42069870a230b6cbe6b4ad6e789de521eec430fa3e4b9`. Clean `git archive HEAD` SHA256 `f18e4b59ad1d067dbbc1288b0473b88cf4f6ccfdf439c3f5d5b638c0d13d6eba`.

Supported command, run from that Toolsmith checkout after `nix develop --command make build`:

```sh
./bin/toolsmith new ky-tavily --module github.com/kybernata/ky-tavily \
  --dir /home/user/workspace/repo/.amp/in/orb-backup/ky-tavily-generated --no-git
```

The generated sibling is retained separately for comparison. Fresh product main was fetched at `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3`; branch `beau/bds-296-toolsmith` is an ordinary feature replacement. Beau waived a separate planning/reboot repository and careful CLI/stamp backward compatibility; orphaning was permitted, not required. Retaining normal history is simpler and does not imply remote cutover permission.

## D2 — Shared ownership is generic; native layout is target policy

Use generated T40 ownership unchanged for private receipts, shared explicit file sets, exclusive trees, drift, scoped force/uninstall, locks and interrupted recovery. Ky's adapter declares exactly one direct config.d file and a private materialized skill tree. Pi declares its native skill tree. There is no private pseudo-projection root symlinked into Ky, custom second stamping engine or Ky backend edit. Uninstall resolves compiled roots/scope without re-reading tunable assets. No supported historical aliases are invented. Actual old projections require explicit old-uninstaller/manual reconciliation, not silently accepted stamps.

The manifest is the only command catalog. Research renders its deterministic command table from it; the Ky launch route requires the registered `mcp` control-plane verb and access-mode argument. Prose remains overrideable assets. No duplicate hand-maintained CLI table, official Tavily MCP runtime or owned LLM workflow.

## D3 — Toolchain and application seams

Generated Nix pin had an older Go/linter than the existing MCP SDK required. Use accepted Ky's actual nixpkgs revision `b7c2ada94fe99c15b0dbcf4d11fd7850b957a436`, Go 1.26.5 and golangci-lint 2.12.2; no downgrade or blanket lint disable. Generated Cobra errors/argument acceptance were tightened: version/manifest and runtime verbs reject undeclared positionals; required query is declared in the manifest. Anticipated client failures use shared validation/advisory envelopes; argument failures use the same renderer with exit 2. Bare multi-target install returns `install.findings-present`, exit 1, with per-target rows; targeted refusal remains exit 3. This applies C2.5 instead of silently carrying generated payload-on-refusal ambiguity.

MCP reads injected closable stdin as well as injected stdout/stderr. Shutdown closes input to unblock reads, not the process's output writer. Main owns signal context; MCP receives the same build identity as version/manifest. Native MCP cancellation/reuse is tested over IOTransport, in addition to actual executable initialization/list/call/error/reuse and successful actual Ky keyless calls. No production fault-injection environment or endpoint override was introduced to make tests easy.

Round 1 independent review confirmed that Cobra's early failure could hide a later global `--json` or `--json=false`. A red-before executable regression reproduced five failures, including both reported unknown-flag/invalid-integer cases. That repair passed the exact argument vector from main and separately selected usage-error output with pflag `ParseAll`, using actual command flag metadata without setting values or doing domain conversion. It passed all 16 before/after/false/terminator/value controls, but round 2 found that malformed long syntax still stopped this secondary parser. The round-1 evidence remains historical, not a claim that it covered this later-discovered case.

Round 2 replaces the secondary validating parser with an arity-only walk over the selected command's declared flags. It neither edits argv nor strips suspicious tokens: required flag values are consumed intact (even `---...`, `--=...`, `--` or selector-like text), optional/attached values and short clusters are respected, and standalone `--` ends selection. Unknown/malformed options cannot stop the walk. Only actual `--json` flags with valid boolean values update output mode; Cobra alone still validates the untouched argv and supplies its original message/exit 2. Public executable red-before: 21 failed / 83 passing cases; green-after: 104 passing across seven malformed-syntax spellings plus the prior/opaque/command-valued/admin/MCP controls. No new dependencies, provider calls or native behavior changes.

## D4 — Boundaries and unresolved shipping choices

Default keyed auth and explicit keyless behavior are preserved with no retries/fallback. Actual public keyless CLI and Ky acceptance are authorized; native key/account collection and billing changes are not needed. Deterministic inference evidence is not a live-model evaluation; Pi projection is not a Pi-account trial; Darwin crossbuild is not native runtime evidence.

Beau explicitly selected MIT for Ky-Tavily: “Let's use MIT license”. The product `LICENSE` records `Copyright (c) 2026 Beau Simensen`: both product commits through `2383a8fb28542f69192eaa9d60cd147ff18144bd` identify Beau Simensen as author and are dated 2026, and the retained upstream notice independently uses that exact name/year. This is an explicit product decision, not a license inferred from generation. The upstream MIT notice stays unchanged in `LICENSE.toolsmith`, Toolsmith attribution remains in `NOTICE`, and vendor notices are untouched. Workable private distribution remains an owner decision **before shipping**; selecting MIT does not change repository visibility or authorize release. Generated tag/release scaffolding exists but was not run. No remote tags, publication, default-branch change or daily profile install.

WIP is coordination only: local planning Matter `bds-296` (`01M94ZWY0EVNV1MM08M352YQYF`) was planned and started before implementation, then findings appended and paused for independent review. No matching server Repo existed for planning or ky-tavily in the account-wide listing; the existing Ky binding is unrelated and must not be reused. Exactly one turn-end `sync run --connection orb --json` followed the original adoption turn's WIP verbs: exit 1, `sync.failed`, `Repo is not actively paired`. Rounds 1 and 2 each resumed the same matter, recorded the repair and paused for re-review; each turn's single sync had the same unpaired result. No server project/account or binding was created. This unavailable route is not a Toolsmith prerequisite.

## D5 — Deliberate contract reconciliation (v1.7)

Every clause below was read, including additions through v1.7. The emitted `contractReconciledMinor: 7` means this reading occurred, not an assertion that the checker proves semantics. [Port spec](port-spec.md) and [verification record](../../evidence/verification.md) provide runtime evidence beyond static presence.

| Clause | Disposition and evidence |
|---|---|
| C1.1 | Static Cobra binary, CGO=0 in make/CI/Nix. Linux executable plus Linux amd64/Darwin arm64 builds. |
| C1.2 | Main only constructs injected streams/build identity, signal context and executes root. |
| C1.3 | Root is the sole verb-package registration/import point; no init registration. |
| C1.4 | One package per verb; client/server/ownership domain packages are siblings. |
| C1.5 | Deliberate existing official Go MCP SDK plus Cobra and YAML; no official Tavily server dependency. Vendored closure, no runtime manager. |
| C1.6 | Generated .envrc/Nix buildGoModule/flake-utils; actual asset share tree, assets.go excluded. Pinned usable nixpkgs, not additional runtime dependencies. |
| C1.7 | Make tag-derived version, Nix commit-derived identity; no VERSION file; flake documents distinction. |
| C2.1 | Streams threaded through all verbs, including MCP stdin; forbidigo enforced. |
| C2.2 | Payload-only stdout; errors stderr. Doctor and bare install use sanctioned findings verdicts. MCP owns framed protocol stdout. |
| C2.3 | Only global json/verbose; unused generated project-root exposure removed. |
| C2.4 | Closed 0–4 table; tests distinguish validation/usage/refusal/internal; no new exit number. |
| C2.5 | One shared typed error/renderer; query/service and usage failures mapped deliberately. Findings-present is not a success claim. |
| C2.6 | Standard HOME/XDG roots isolate actual binaries; HTTP fixtures and injected IO use real dependency APIs, no test-only production interfaces/env quotas. |
| C2.7 | CLI TestMain builds actual binary; complete HOME/XDG isolation and empty fixture key. |
| C3.1 | Actual manifest JSON identity/schema/verbs/assets verified from executable. |
| C3.2 | search/administration plumbing; MCP control-plane; hard error on missing annotation. No llm kind. |
| C3.3 | Resolved whole asset tree/checksums; independent override and digest tests. |
| C3.4 | Independently blank emitted digest bytes and hash exact canonical JSON. |
| C3.5 | Manifest means self-description; ownership data called stamp/receipt. Generated historical stamp basename retained, not a second self-description. |
| C3.6 | Declares toolsmith/v1; check report has explicitly bounded coverage. |
| C3.7 | No speculative output schemas; MCP inferred input/output from the shared domain types. |
| C3.8 | Cobra Use's literal positional usage exposed; runtime verbs reject extras; required query flag emitted. |
| C3.9 | Not applicable: no alias/split pairs or namespace. |
| C3.10 | Minor 7 records this full reconciliation; no dependency-version pin masquerading as semantic proof. |
| C4.1 | Binary first, projection second; stable invoked profile path preserved. No daily installation performed. |
| C4.2 | One Ky/Pi registry; both use compiled Plan roots/member scopes; nil manifest for uninstall. |
| C4.3 | Native adapters render only; generated engine/verbs enforce policy. Files are materialized, not linked. Only plumbing table projects; MCP launch references control-plane explicitly. |
| C4.4 | One private versioned receipt per target, compiled scope checked; generated guidance stamped; credentials absent. |
| C4.5 | All six states exercised on disposable real executable Ky/Pi targets; active native sessions are not silently reloaded. |
| C4.6 | Disk/receipt versus desired/receipt checks distinct; all findings; current no content/receipt writes, including version-only and force. |
| C4.7 | Verified whole-target uninstall before deletion, no force, neighbors/main disables preserved; doctor emits exhaustive flat findings. |
| C4.8 | Actual mixed files/tree plan. Symlink/root-scope rejection, partial operations/explicit recovery and intervening edit refusal tested with build-only overlay after durable boundaries. No splice/emit-only target is needed. No cross-root atomicity claim. |
| C4.9 | Ky's private XDG data skill tree is generated/stamped, separate from read-side assets. |
| C4.10 | No lifecycle shim necessary; no invented hook verb. |
| C5.1 | XDG override → executable-relative share → embedded whole tree; research prose is assets. |
| C5.2 | Full replacement by relative name; generated config reader's key merge remains separate. |
| C5.3 | Asset code only reads; no reverse parsing skills into behavior. Receipt reads are state, not assets. |
| C5.4 | No new large/encumbered embed; vendor notices preserved. Product MIT license explicitly selected by Beau, not inferred. |
| C5.5 | Not enabled: no project-aware runtime reader. Generated internal resolver/tests remain, but no misleading global selector. |
| C6.1 | Generated annotated-tag release model retained; no tag/release triggered. Private distribution still pre-shipping. |
| C6.2 | Make git describe match and cliff tag pattern agree; actual version stamped from current source. |
| C6.3 | No committed CHANGELOG; generated changelog/release-note targets retained. |
| C6.4 | Tag workflow gates check, crossbuilds, explicitly names assets/checksums. Static scaffold, not exercised publication. |
| C6.5 | SHA-pinned separate CI lint/test/race/Nix/crossbuild jobs; all build commands use Nix shell; no CI publication. New-app hosted CI awaits authorized push. |
| C6.6 | **Historical exception:** existing root commit `Add standalone multi-agent Tavily integration` is not conventional. New hook + both-stage installation enforce going forward. Do not claim commit-one compliance or rewrite history to manufacture it. Beau waived reboot; ordinary replacement preserves audit history. |
| C6.7 | Strict schema-v2 lint enables required analyzers/formatter; 0 issues after mechanical fixes, no broad suppression. |
| C6.8 | Generated ignore posture covers local guidance/build/Nix, vendored tree explicitly included. No new production per-clone state directory. |
| C7.1 | This decisions record names design of record/status and ends with current boundary. |
| C7.2 | Port spec included in source handoff for eventual approved commit; retained-source behaviors and changes are explicit. |
| C7.3 | Evidence committed alongside implementation on eventual approved delivery, not claimed already committed now. Raw disposable native roots retained outside source. |
| C7.4 | Constraint comments cite contract/port policy; no unrelated comment rewrite. |
| C7.5 | README explains purpose/two-step projection/design/evidence and honest private-distribution limit. |
| C8.1 | **Not an owned shape:** search primitive plus host-agent judgment, no CLI LLM endpoint/loop; no fabricated dual-flow promise. |
| C8.2 | Search deterministic work shared directly by CLI/MCP, no hidden second research engine. No shape-private logic. |
| C8.3 | Namespace adoption is optional for this no-shape tool. Keep flat CLI; no compatibility-driven duplicate tree. |
| C8.4 | No shape document/name required or falsely added. |
| C8.5 | No paired verbs; no alias-of claims to test. |

## D6 — Ky namespaces as `ky@<namespace>` targets

Other Ky-based applications (for example Xy, namespace `xy`) read only `<UserConfigDir>/<namespace>/config.d/*.yaml`, so the hard-coded `ky` namespace projected nothing for them. The target spelling is `ky@<namespace>`; bare `ky` stays namespace `ky`, and `ky@ky` normalizes to `ky`, so the existing receipt, fragment and skill paths do not change. One string is the target name everywhere: the positional argument, the receipt directory `install/ky@<namespace>/`, doctor output, JSON `harness` fields and remedy text. There is no `--namespace` flag. A namespace must match `[a-z0-9][a-z0-9._-]*`, be 1 to 64 bytes and not be `ky-tavily` (this tool's own config directory); anything else is `validation.ky-namespace` (exit 1, like unknown harness). This is deliberately narrower than Ky's `asset.New` one-path-component rule: lowercase-only prevents case collisions on case-insensitive filesystems (`ky@KY` would otherwise write `ky`'s fragment under a different receipt, so force plus uninstall could delete it); the charset also removes `:` (refused later by the receipt layer), whitespace that splits doctor text, and leading `-` or `.`; the cap turns an I/O failure on very long names into validation. `pi@x` and `foo@x` are unknown harnesses.

Each target owns its own skill tree, `$XDG_DATA_HOME/ky-tavily/<target>/skills`, and its fragment's `skills.sources.ky-tavily.path` points at that tree, so uninstalling one namespace never touches another. The Ky skill templates are reused unchanged for every namespace, with host-neutral wording. Access mode stays a per-invocation choice.

Tool-config key `ky.namespaces` lists extra namespaces. Bare `install` adds each listed namespace that is Available (its config directory exists). Doctor reports `ky`, `pi`, each listed namespace and every `ky@<namespace>` with a receipt directory, so an installed namespace missing from config is never invisible; doctor stays read-only and never aborts on one bad input: an invalid `ky.namespaces` entry (`validation.config-ky-namespaces`), a malformed tool config (`validation.config-invalid`), an invalid or non-canonical `ky@...` receipt directory (`validation.ky-receipt-name`), a symlinked or non-directory `ky` or `ky@...` receipt entry (`validation.ky-receipt-not-directory`) and the same for `pi` (`validation.pi-receipt-not-directory`) are failing findings while every valid target is still reported; such an entry is neither inspected nor followed. An install state root that is, or sits below, a symlink or non-directory (the `safePath` rule) is one failing finding, `validation.install-state-root-unusable`; every receipt lives below that root, so doctor inspects no target and still runs its other checks. A missing root below usable directories means no receipts; while the root is unusable, discovery may suggest an installed but unlisted namespace. Bare install refuses bad tool config as a validation error. Named install, uninstall, `--force` and `--recover` need no config entry. A non-default variant ConfigHome is not supported.

## D7 — Advisory variant discovery in doctor

`ky@<namespace>` (D6) needs the user to know which namespaces exist. Doctor now suggests them; it does not install, and bare `install` and every install path are unchanged. The surface is `doctor` only, as advisory findings that never change the exit code, so no new verb was added. Two cheap sources run on every doctor and are plain file reads (`*.json` only, 64 KiB cap, no socket, nothing created; entries open with `O_NOFOLLOW|O_NONBLOCK` and must be regular files, so symlinks and FIFOs are refused as invalid entries; the registry and runtime directories themselves are read even through a symlink, but the `<tmp>/ky-<uid>` fallback must be a real directory (not a symlink), owned by the user, with mode exactly 0700, or it is ignored with one finding. This is intentionally stricter than Ky's own check, which follows a symlink, does not check the owner and only requires no group or other bits, to guard against descriptors planted by another user; `$XDG_RUNTIME_DIR/ky` is not checked): Ky's application registry `$XDG_STATE_HOME/ky-applications/<name>.json` (schema 1 only; the entry's `application` must equal the file stem) and live runtime descriptors `$XDG_RUNTIME_DIR/ky/*.json` (fallback `<tmp>/ky-<uid>`, the same as Ky) with `initial_state.application`, absent meaning `ky`.

The third source, `doctor --probe-binaries`, runs other programs and is therefore opt-in. Candidates are executable regular files in absolute `PATH` entries, deduplicated by resolved path. A candidate is run as `<path> paths --json` only if its Go build information shows the `github.com/kybernata/ky` module (the replacement's version when replaced) at a valid semantic version at or above `v0.0.1-0.20261208190353-b1daf6fc5fd2`, Ky `b1daf6f`; `(devel)`, empty and older versions are not run. Reason: a binary that links the Ky module is not necessarily a Ky application, and older Ky is only known to refuse a positional argument. The run uses no shell, stdin `/dev/null`, stdout capped at 64 KiB, stderr discarded, a 2 second timeout (the whole probe of one binary is bounded at the timeout plus a 1 second grace period; output held open by a descendant that escaped the group, such as by `setsid`, is a probe failure), its own process group killed on timeout, and the inherited environment; the process group is killed after every run, not only on timeout. Accepted residual risk: a binary can change between the build-information read and the run, so the gate is not a security boundary. The small semantic-version precedence compare is implemented in the package with tests, because no new module dependency is allowed.

Observations are merged per namespace across sources (`registry`, `runtime`, `binary:<path>`), skipping `ky`, and rendered as one advisory finding per namespace per code (the entry-invalid and probe-failed codes are per file and per binary): `advisory.ky-namespace-discovered`, `-unsupported` (observed capabilities lack `config.d`, `mcp.servers` or `skills.sources`; never inferred from the version), `-config-dir-mismatch` (observed `config_d` differs from where ky-tavily writes), `-name-unsupported` (fails the D6 rule), plus `advisory.ky-application-entry-invalid` (one per bad file) and `advisory.ky-binary-probe-failed` (timeout, nonzero exit, invalid JSON or other schema). Doctor remains read-only for ky-tavily's own state and creates nothing anywhere. Every field is self-reported by the application, so findings are suggestions, not identity proof. An application built on a Ky older than registry/`paths --json` is invisible to those two sources until it upgrades (Xy needs Ky `b1daf6f` or later).

## D8 — Resolved base directories are the trust boundary

`safePath` refused any symlink at or above a destination, up to `/`. A symlinked `/home` (ostree: `/home -> /var/home`), `HOME` or XDG base therefore refused every install and uninstall, and doctor reported `validation.install-state-root-unusable`. Now the base directories are resolved once with `filepath.EvalSymlinks` (`internal/basedir`): `HOME`, the user config dir (`$XDG_CONFIG_HOME` or its default), `$XDG_DATA_HOME` and `$XDG_STATE_HOME`, defaults included. The install receipt root, Ky's `config.d` and skill tree, and Pi's skill tree are built from the resolved base. Because the resolved base has no symlink above it, `safePath` keeps its walk to `/` and needs no trust parameter. A base that does not exist yet resolves its longest existing part. A base that cannot be resolved (dangling symlink, loop, permission) is left unresolved. Then a dangling symlink is a `safePath` refusal as before; a loop or a permission error stops the walk at `lstat` with exit 4 and the raw system error, also in doctor (unchanged from before; a backlog item). Relative XDG values are not resolved and keep their refusal. For real paths, resolution changes nothing.

Below the base the rule stays strict: host folders (`<config>/<namespace>`, its `config.d`, `~/.pi`, `~/.pi/agent`, `~/.pi/agent/skills`) and ky-tavily's own folders must be real directories, and nothing below the base is resolved. A symlink refusal names the symlink and its target and gives one remedy by position. Below the base: replace the symlink with a real directory. At a destination file itself (a fragment, a skill file or a bookkeeping file; component and install roots get the directory remedy): ky-tavily does not write through symlinks, so replace it with a regular file or directory, or remove it. At or above a base that could not be resolved (a dangling base): replace it with a real directory, or set the named variable (`HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME` or `XDG_STATE_HOME`) to the real path; only there does the environment help. It keeps the prefix `path-scope conflict at "<path>"`, the code and the exit; a non-directory keeps its wording. `validation.install-state-root-unusable` wraps the same message.

Receipts, fragments and messages show resolved paths. If a base symlink later points to a different folder, the receipt roots no longer equal the compiled roots: doctor reports the target as incompatible, and install (also `--force` and `--recover`) and uninstall refuse with exit 3 and write nothing. If only the state base moves, the old receipts are not found, and existing destination files are unowned conflicts: install without `--force` and uninstall refuse, and only the empty lock of the locked inspection is created under the new state root. No automatic relocation is added: as for any changed root, reconciliation is manual. Discovery (D7) still reads its directories through symlinks; only `-config-dir-mismatch` compares against the resolved config base and accepts a `config_d` that names the same folder before or after resolution. So a `config_d` that reaches the real config folder through an alias symlink is no longer a mismatch, also for users whose bases are real paths. Tool config and asset overrides only read and follow symlinks, so they are not resolved.

## Where this stands

The native read/write boundaries requested here are implemented in the existing private repository, not in the planning project or Ky backend. Independent round 3 cleared source tree `39a1d4bd9a19aa3c9359d9d5c619c84b14816f4a`, including an independently reconstructed archive and an additional 97-case executable matrix. A fresh post-clear fetch found main unchanged at `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3`; there was no concurrent product delta to reconcile. The adoption landed at `2383a8fb28542f69192eaa9d60cd147ff18144bd` with only review/delivery documentation changes after CLEAR. Combined local checks are recorded in the verification record. The later MIT follow-up changes only license/metadata/documentation; independent review cleared exact source tree `5c772bc35fcfdfca8ed586460e6802e108827fb2` with no findings. A fresh fetch still found main at the adoption commit, so no concurrent delta needed reconciliation. Only review-status wording changed after license CLEAR. Publication, visibility/default-branch changes and expansion into an inference platform are not authorized; private distribution remains undecided.
