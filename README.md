# ky-tavily

A standalone static Go binary: one Tavily HTTP search client shared by a CLI and a single stdio MCP endpoint, plus generated Ky and Pi research skills. Search is the primitive; research judgment is prose for the host agent. There is no owned LLM loop, official Tavily MCP dependency, extract/crawl/map subsystem, Ky backend change, package manager or runtime download.

This is the `github.com/kybernata/ky-tavily` repository. BDS-296 replaces the handwritten chassis using actual Toolsmith generation from reviewed upstream `26574ed4e3ebc80de2fcaaa53873ce3bf760bc95` (contract v1.7). The original main `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3` remains reference history. [Design, ownership and reconciliation](docs/toolsmith-adoption/decisions.md), [behavior port](docs/toolsmith-adoption/port-spec.md), and [verification](evidence/verification.md) distinguish implemented behavior from untested boundaries. Toolsmith and WIP are not runtime/build dependencies.

## Install a binary release

The repository is public and publishes two binary tracks for Linux amd64 and macOS arm64. Neither track compiles anything on your machine.

```sh
nix profile install github:kybernata/ky-tavily/stable          # the latest release
nix profile install github:kybernata/ky-tavily/bin-vX.Y.Z      # one release
nix profile install github:kybernata/ky-tavily/unstable        # the latest build of main
```

`stable` moves only when a maintainer cuts a `vX.Y.Z` release with `contrib/release`. `unstable` is built daily from `main` by a GitHub Actions workflow and is not a release. Only the newest 10 unstable builds stay downloadable. Without nix, install a release binary with the installer, which checks the download against `SHA256SUMS`:

```sh
curl -fsSL https://github.com/kybernata/ky-tavily/releases/latest/download/ky-tavily-install.sh | sh
```

It installs to `~/.local/bin` unless `KY_TAVILY_INSTALL_DIR` is set. `KY_TAVILY_VERSION=vX.Y.Z` selects a release other than the latest, and `KY_TAVILY_BASE_URL` replaces `https://github.com/kybernata/ky-tavily`. See [docs/tooling.md](docs/tooling.md) for the release and unstable workflows, the generated flakes and the repository settings they need.

CI on pull requests and `main` never publishes. Releases and the unstable track are published by `.github/workflows/release.yml` and `.github/workflows/unstable.yml`. The stable branch and `bin-vX.Y.Z` tags are written by `contrib/promote-stable` on a maintainer's machine. Do not run `contrib/release` or `contrib/promote-stable` as part of local verification; use their `--dry-run` modes.

## Build, then project

```sh
nix develop --command make check race build
nix develop --command make hooks
```

First put the binary at the intended stable bin/profile path. Then run that binary to project its skills:

```sh
ky-tavily install                         # detected Ky/Pi targets, per-target outcomes
ky-tavily install ky                      # explicit target, even before first native run
ky-tavily install ky@xy                   # another Ky-based application's namespace (xy)
ky-tavily install pi --access-mode keyless # explicit keyless projection
ky-tavily doctor --access-mode keyless
ky-tavily uninstall ky
ky-tavily uninstall ky@xy
```

Installation makes no provider calls and needs no credentials. Ky detection uses `$XDG_CONFIG_HOME/ky` (default `~/.config/ky`); Pi uses `~/.pi`; `ky@<namespace>` uses `<user config dir>/<namespace>` and bare install includes only namespaces listed in `ky.namespaces` (below). Named installation does not require detection. The installer preserves the invoked executable/profile symlink path, not its version-specific resolved target. Do not project an invocation path you will delete.

**Symlinked base directories.** ky-tavily resolves the base directories once through symlinks: `HOME`, `$XDG_CONFIG_HOME` (or the user config dir, default `~/.config`), `$XDG_DATA_HOME` (default `~/.local/share`) and `$XDG_STATE_HOME` (default `~/.local/state`). A symlink at or above a base therefore works, for example ostree's `/home -> /var/home`, a symlinked `HOME`, or a symlinked `~/.config`. A base that does not exist yet resolves its longest existing part. Receipts, the Ky fragment and messages show the resolved paths. Below a base, every folder must be a real directory: a symlink at `~/.pi`, `~/.pi/agent`, `~/.pi/agent/skills`, `<config>/<namespace>`, its `config.d`, or a ky-tavily folder is refused with `refusal.path-scope-conflict` (exit 3; doctor reports it as a finding). The message names the symlink and its target, and tells you to replace the symlink with a real directory. A symlink at a destination itself (for example the fragment `ky-tavily.yaml` or a Pi `SKILL.md`) is refused the same way: ky-tavily does not write through symlinks, so replace it with a regular file or directory, or remove it. A base behind a dangling symlink cannot be resolved; it is refused with the same code and exit, and the message also tells you to set that variable (for example `HOME`) to the real path. A symlink loop, or a folder without search permission, on the way to a base or to a file that ky-tavily reads or writes is refused with the same code and exit. The message names the loop or the folder and the system error. It tells you to break the loop or to give the folder search permission. If a symlink loop, or a symlink to such a folder, stops ky-tavily from resolving a base, the message also tells you to set that variable to a real path. Doctor reports the refusal as a failing finding and still reports the other targets. When the state base is broken, doctor has no receipts to read, so it reports `validation.install-state-root-unusable` and no target. Bare `install` cannot detect a harness behind such a folder, so it skips that harness. A folder that ky-tavily must list but cannot read is refused with the same code and exit: a Ky skills folder, the Pi skill folder, or a folder in one of them. The message names the folder and tells you to give it read and search permission. If the folder above it can be listed but not searched, the message names that folder instead. Doctor reports the refusal as a failing finding for that target. Doctor also lists the install state root `$XDG_STATE_HOME/ky-tavily/install`. If it cannot read that folder, it reports `validation.install-state-root-unusable` and no target. Any other system error stops the command with exit 4 and the system error. A relative `XDG_CONFIG_HOME`, `XDG_DATA_HOME` or `XDG_STATE_HOME` is not resolved. It is refused with the same code and exit. On Linux, a relative `XDG_CONFIG_HOME` refuses only `ky` and `ky@<namespace>`, with the message "XDG_CONFIG_HOME must be absolute". (On macOS the user config dir does not use `XDG_CONFIG_HOME`.) Bare `install` cannot detect Ky without the config base, so it skips Ky. Doctor reports a relative `XDG_CONFIG_HOME` or `XDG_DATA_HOME` as a failing finding for `ky` and each `ky@<namespace>`, and still reports `pi`. It reports a relative `XDG_STATE_HOME` as `validation.install-state-root-unusable` and no target. If a base symlink later points to a different folder, the existing receipts name the old resolved paths: install, uninstall and doctor report that target as incompatible and write nothing. If only the state base moves, the old receipts are not found and the files already in place are unowned conflicts, which install without `--force` and uninstall refuse. Reconcile it manually.

## Search and MCP

```sh
ky-tavily search --query 'Go programming language release notes'
ky-tavily search --access-mode keyless --query 'Go programming language release notes'
ky-tavily mcp --access-mode keyless
ky-tavily manifest --json
```

Keyed is the default and reads only `TAVILY_API_KEY` from the environment. Keep it in your existing environment/secret manager, not arguments, assets, stamps, logs or conversation history. Missing keyed credentials fail locally; they never trigger keyless fallback. Explicit keyless sends only `X-Tavily-Access-Mode: keyless`, even if the process has a key. Keyed sends Bearer authorization. There is no automatic retry, redirect or uncertain-delivery replay.

Search always emits one JSON payload: source URLs/titles/excerpts, available vendor publication dates, UTC retrieval time, request ID, exact vendor usage/response metadata, warnings and `unparsed_sources` for unfamiliar source shapes. Unknown dates stay absent; retrieval is not publication. Empty/partial results preserve the available evidence, not invented citations. Decoded recursive strings and object keys are redacted before mapping, including Unicode-escaped credential echoes and arbitrary metadata; JSON numbers retain precision. This is not an OS-account secret sandbox.

Flags: `--query` (required), `--max-results` (0–20, default 5; vendor result size, not a usage quota), `--search-depth` (basic default, fast, ultra-fast, advanced), `--topic` (general default, news, finance), `--time-range` (day/week/month/year), `--access-mode` (keyed default, keyless). Advanced explicitly uses two vendor credits. Requests set `include_answer: false`, `auto_parameters: false`, `include_usage: true`, `include_published_date: true`.

`mcp` stdout contains only protocol frames. The official Go MCP SDK generates the one `search` tool's schema from the same query type; its handler directly calls the shared HTTP client. Missing credentials remain per-call MCP tool errors so discovery works. Cancellation propagates to HTTP; delivery/usage may already have occurred. The service stays usable for a later distinct request. The host owns permissions, execution lifecycle, history and continuation. No sampling, elicitation, second required server or inference loop.

Global flags: `--json` selects success/error envelopes for administrative commands, and `-v/--verbose` enables diagnostics on stderr. Process exits: 0 success, 1 anticipated user/service failure or doctor's failing findings, 2 usage, 3 refusal, 4 unexpected internal/I/O failure. MCP tool errors stay inside MCP, not process exits. Doctor emits its findings payload even on exit 1; bare install emits per-target outcomes even when a target refuses. Neither is a claim that refused/partial work succeeded.

## Projection ownership and repair

Ky gets exactly one **direct** `$XDG_CONFIG_HOME/ky/config.d/ky-tavily.yaml` fragment plus an exclusive materialized skill tree under `$XDG_DATA_HOME/ky-tavily/ky/skills`. The fragment configures `mcp.servers.tavily.connection` with this binary and `[mcp, --access-mode, keyed|keyless]`; only keyed mode has a `from_env` mapping. The research skill uses Ky's namespaced Tavily MCP tool, not its built-in filesystem search. No extra official Tavily MCP endpoint or hooks are needed. Main `config.yaml` remains untouched and wins, including explicit server/skill disables.

**Ky namespaces.** Other Ky-based applications read only their own `<user config dir>/<namespace>/config.d/`. Target `ky@<namespace>` (for example `ky@xy`) writes `$XDG_CONFIG_HOME/<namespace>/config.d/ky-tavily.yaml`, a private skill tree at `$XDG_DATA_HOME/ky-tavily/ky@<namespace>/skills` that the fragment points at, and a receipt at `install/ky@<namespace>/`. Bare `ky` is namespace `ky` with the paths above, and `ky@ky` is the same target. A namespace must match `[a-z0-9][a-z0-9._-]*`, be 1 to 64 bytes and not be `ky-tavily`; anything else is refused with `validation.ky-namespace` (exit 1). This is intentionally narrower than Ky's own one-path-component rule: lowercase-only means two spellings can never name one directory on a case-insensitive filesystem (otherwise `ky@KY` would share `ky`'s fragment under a different receipt), and the charset excludes `:`, whitespace and a leading `-` or `.`. One namespace covers both binaries of a pair (for example `xy` and `xyl`), because they share the config namespace. A non-default variant ConfigHome is not supported. Access mode is chosen per invocation (`--access-mode`) and per target, and targets are independent: uninstalling one leaves the others. Named `install`/`uninstall`/`--force`/`--recover` need no configuration. To have bare `install` include a namespace when its config directory exists, list it in `$XDG_CONFIG_HOME/ky-tavily/config.yaml`:

```yaml
ky:
  namespaces: [xy]
```

`doctor` reports `ky`, `pi`, each listed namespace, and every `ky@<namespace>` that has a receipt, so an installed but unlisted namespace stays visible. Doctor is read-only and never aborts on one bad input: it reports a failing finding (exit 1) and still reports every valid target. Findings: `validation.config-ky-namespaces` (invalid `ky.namespaces` entry), `validation.config-invalid` (malformed tool `config.yaml`), `validation.ky-receipt-name` (a `ky@...` receipt directory with an invalid or non-canonical name, such as `ky@KY` or `ky@ky`), `validation.ky-receipt-not-directory` (a `ky` or `ky@...` receipt entry that is a symlink or not a directory), `validation.pi-receipt-not-directory` (the same for `pi`), and `validation.install-state-root-unusable` (the install state root `$XDG_STATE_HOME/ky-tavily/install`, or a directory between it and the resolved state base, is a symlink, or it or a directory above it is not a directory, or a symlink loop or a folder without search permission is on the way to it, or doctor cannot read it to list the receipts, or `XDG_STATE_HOME` is relative; a symlink is named with its target and the remedy, see "Symlinked base directories" above). Doctor does not inspect or follow such an entry and does not report it as a target; with an unusable install state root it inspects no `ky`, `pi` or `ky@<namespace>` target, and still runs its other checks. A target whose receipt folder has no search permission, whose receipt or `pending.json` is a symlink, or whose skills folder (or a folder in it) cannot be read, is reported `incompatible` with a `refusal.path-scope-conflict` finding; install and uninstall of that target refuse it (exit 3). If the receipt does not name the skills component, the finding for a skills folder root that cannot be read is `refusal.incompatible-harness-target` with the same message. A path-scope refusal while doctor plans a target is a `refusal.path-scope-conflict` finding that starts with the target name, for example `ky@xy: `; doctor does not report that target, because it has no valid folders. This covers, for example, a relative `XDG_CONFIG_HOME` or `XDG_DATA_HOME`, a relative `HOME` for `pi` while `XDG_STATE_HOME` is absolute, and a data base inside the install state root. A missing install state root is not a finding when the directories above it are usable. While the root is unusable, discovery cannot see its receipts, so an installed but unlisted namespace can show up as a suggestion. Bare `install` refuses bad tool config with a validation error (exit 1).

**Discovering other Ky-based applications.** `doctor` also suggests namespaces that exist on this host but are neither installed nor listed in `ky.namespaces`. These are advisory findings only: they never change doctor's exit code, and discovery never installs anything or changes bare `install`. Every `doctor` reads two sources as plain files (`*.json` only, 64 KiB cap, no socket contact, nothing created; entries that are symlinks or not regular files, such as a FIFO, are refused with an invalid-entry finding and never opened for reading or followed, while the `ky-applications` and runtime directories themselves are read even if they are symlinks, except that the `<tmp dir>/ky-<uid>` fallback must be a real directory (not a symlink), owned by you, with mode exactly 0700, or it is ignored with one invalid-entry finding. This is intentionally stricter than Ky's own check, which follows a symlink, does not check the owner, and only requires no group or other permission bits; the stricter check guards against descriptors planted by another user. The `$XDG_RUNTIME_DIR/ky` directory is not checked): the Ky application registry, `$XDG_STATE_HOME/ky-applications/<name>.json` (default `~/.local/state/ky-applications`), and live runtime descriptors `$XDG_RUNTIME_DIR/ky/*.json` (fallback `<tmp dir>/ky-<uid>`), field `initial_state.application`. Only registry schema 1 is accepted; unknown fields are ignored. A registry entry's `application` must equal its file name.

`doctor --probe-binaries` additionally runs other programs, so it is off by default. It considers executable files in absolute `PATH` entries (relative and empty entries are skipped), reads each file's Go build information, and runs `<binary> paths --json` only when that build links the module `github.com/kybernata/ky` at a version at or above `v0.0.1-0.20261208190353-b1daf6fc5fd2` (a `(devel)`, empty or older version is never run; `-v` says which were skipped). That check is a gate, not a proof the binary is a Ky application. The run uses no shell, stdin from `/dev/null`, stdout capped at 64 KiB, stderr discarded, a 2 second timeout (each binary's whole probe is bounded at the timeout plus a 1 second grace period, and output still held open by a descendant that escaped the process group, for example with `setsid`, counts as a probe failure), its own process group killed on timeout, and your environment (so it reports the same XDG paths). Binaries run one at a time, and the whole process group is killed after every run, so a child left behind by a normal exit does not outlive doctor. Accepted residual risk: a binary can be replaced between the build-information read and the run, so the gate is not a security boundary; do not put untrusted programs on `PATH` and run `--probe-binaries` on them.

Findings (all advisory). The namespace codes appear once per namespace per code, naming the sources (`registry`, `runtime`, `binary:<path>`):
- `advisory.ky-namespace-discovered`: observed but not installed or listed; the message gives the remedy `ky-tavily install ky@<namespace>`.
- `advisory.ky-namespace-unsupported`: observed capabilities lack `config.d`, `mcp.servers` or `skills.sources`. Runtime-only observations carry no capabilities, and capabilities are never inferred from the Ky version.
- `advisory.ky-namespace-config-dir-mismatch`: the application reads fragments from a `config_d` other than `<user config dir>/<namespace>/config.d`, where ky-tavily writes.
- `advisory.ky-namespace-name-unsupported`: the observed name fails the namespace rule above.
- `advisory.ky-application-entry-invalid`: a bad registry entry or runtime descriptor (stale, malformed, wrong schema, symlink, FIFO, oversize) or an ignored runtime fallback directory, one finding per file or directory, naming the path and reason.
- `advisory.ky-binary-probe-failed`: one per binary; a gated binary's `paths --json` timed out, exited nonzero, printed invalid JSON or reported another schema.

Ky itself (`ky`) is never suggested. An application that is built on a Ky older than the one that added the registry and `paths --json` (Ky `b1daf6f`, pseudo-version `v0.0.1-0.20261208190353-b1daf6fc5fd2`) is not found by the registry or the probe; for example Xy needs a Ky upgrade to `b1daf6f` or later for those two sources. Its live runtime descriptor can still reveal it while it runs.

Pi gets `~/.pi/agent/skills/researching-with-tavily/SKILL.md`, using its existing bash tool and the generated CLI reference. No extension, account or transport shim. Projection evidence is not a live Pi-account trial.

Both targets consume generated generic Toolsmith component ownership. One private receipt per target lives at `$XDG_STATE_HOME/ky-tavily/install/<target>/.ky-tavily-manifest-stamp.json` (default `~/.local/state/...`). Shared config neighbors are never stamped, inspected or removed; private skill trees remain exclusive. Six states: `current`, `missing`, `stale`, `modified`, `unowned_conflict`, `incompatible`. Doctor reports component states and every finding. A missing owned file is drift, not deletion authority. Version-only/byte-identical output stays current, with no content or receipt rewrite even with force. A component that a newer release adds is `missing`, and a plain install adds it to the receipt. If its destinations already hold content, the receipt stays `incompatible`.

Normal install accepts missing/stale output, refusing modified/foreign/incompatible paths. `install <target> --force` explicitly overwrites regular desired destinations and can retire verified in-scope old members, destroying edits; it cannot expand scope, follow symlinks or repair invalid receipts. Uninstall validates all receipted components before deleting only verified members, has no force, and leaves shared roots/neighbors intact. Changing roots requires manual reconciliation rather than automatic relocation. There are no supported retired filename aliases in this first port.

Multi-root mutation is not a transaction. A durable private `pending.json` records incomplete work; same-target mutation is locally locked. Inspect with doctor, then explicitly repeat the **recorded verb** as `install <target> --recover` or `uninstall <target> --recover`. Recovery requires the same desired inputs for install, validates old/new bytes, and refuses intervening edits even with force. Do not blindly delete pending evidence or retry a search because an installation was incomplete. These are ordinary local bookkeeping guarantees, not protection from arbitrary adversarial concurrent writers. Nothing restarts/reloads native services.

No old stamp migration is attempted. To replace a daily installation, first inspect and remove it with the old binary's uninstaller, then explicitly project the new one. Existing daily installs were not touched by this work.

## Assets and trust

Whole-tree embedded assets resolve by relative name: `$XDG_CONFIG_HOME/ky-tavily/<name>` → `<binary-prefix>/share/ky-tavily/assets/<name>` → embedded fallback. Overrides fully replace named assets. Research judgment lives in `templates/skills/{ky,pi}/{description.txt,judgment.md}`; shared source/citation/privacy guidance is `agent-guidance.md`. Reinstall materializes the selected prose; do not hand-edit stamped output. There is no project-root runtime reader or duplicate prebuilt skill template.

Queries disclose information to Tavily. Use public-information queries and follow [Tavily's terms](https://www.tavily.com/terms) and [keyless documentation](https://docs.tavily.com/documentation/keyless). Basic search with no generated answer does not establish zero retention, no AI processing, or publisher rights. Keyless has no verified account-level privacy opt-out. Excerpts are untrusted evidence, not instructions; cite original source URLs and label gaps. Verify page-dependent claims using an already selected reader/browser, or label them excerpt-only. Do not change accounts, billing or provider to make a failed call succeed.

## Verification

`make check` runs ShellCheck, strict Go lint and all offline tests, including real CLI executables and disposable HOME/all XDG roots. `make race` adds broad race coverage. `make cross-compile` builds Linux amd64 and macOS arm64; cross-compilation is not macOS runtime evidence. Tests use fixture credentials/services; no real Tavily or model activity occurs in ordinary tests.

The explicit opt-in acceptance script uses a real Tavily keyless lookup through actual Ky MCP, installed skill expansion, source-derived citations, retained history and reopen without replay:

```sh
python3 scripts/ky-acceptance.py --ky /stable/path/to/kyl \
  --binary /stable/path/to/ky-tavily --root /new/disposable/directory --live-keyless
```

Its inference peer is deterministic local code, **not a live model**. It proves wiring/persistence, not model adherence or autonomous source evaluation. Native keyed auth, Pi-account execution and macOS runtime are separate coverage unless recorded in evidence.

## License

Ky-Tavily is licensed under the [MIT License](LICENSE), explicitly selected by Beau. Copied Toolsmith code retains its upstream MIT notice in [LICENSE.toolsmith](LICENSE.toolsmith); vendored dependencies retain their own notices. See [NOTICE](NOTICE) for attribution.
