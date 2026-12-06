# BDS-296 port spec

Reference: original main `d6aeec1024ff3dab69cd458f6f5351f5b2a9f3f3`. Destination: actual Toolsmith generation at `26574ed4e3ebc80de2fcaaa53873ce3bf760bc95`, ordinary feature replacement. See [decisions](decisions.md) for authority and exceptions.

## 1. Retained core

Retain `internal/tavily`: one direct POST search client shared with `internal/server`. Keyed default; explicit keyless ignores key; missing keyed key refuses locally. Query validation and vendor flags preserve basic/no-answer/manual-parameters/usage/publication-date behavior. No HTTP retry, redirect, provider switch or automatic uncertain replay. Vendor result-count/depth flags are request semantics, not new lifetime/model/tool quotas.

Retain decoded recursive redaction before conversion (including keys/escaped echoes), exact JSON-number handling, arbitrary response metadata, unfamiliar source retention, original URLs/citation evidence and distinct retrieval/publication times. Retain cancellation propagation to HTTP; service remains usable after an interrupted call. CLI and MCP consume the same Query/Result, not duplicated implementations. Mechanical gofumpt/revive fixes are not behavior changes.

## 2. New chassis boundary

Replace handwritten main/projection with generated Cobra, manifest/digest, assets, injected streams, error/exit mapping, registry, generic component receipts and tests, Nix/Make/CI/release/hook scaffolding. Root alone registers commands; domain packages do not import verb packages. MCP receives build identity and injected closable input. `manifest`, `version`, search and MCP reject undeclared positional arguments. Search query is marked required. Anticipated failures are not internal crashes; usage JSON shares the renderer while retaining exit 2.

CLI/stamp backward compatibility is explicitly waived. No old-stamp adoption, auto daily-upgrade or hidden migration. Generated shared engine remains source of truth, not layered with old projection policy. Original old main tests are replaced by public executable lifecycle/manifest/argument tests; original client safety tests remain.

## 3. Native ownership

Ky: explicit `config` files component allows only `ky-tavily.yaml` directly in its config.d; `skills` exclusive tree in XDG data. Main overrides and operator disables remain untouched. Foreign neighbors are not examined/stamped/deleted. Pi: native researching-with-tavily exclusive tree. One private state receipt per target; nil-manifest plans permit uninstall even with invalid current prose. Same-target locks and pending recovery are generic upstream behavior, not global coordination.

Normal missing/stale installs, no-write current (also force/version-only), modified/foreign/incompatible refusals, scoped force, all-target inspection before mutation, verified uninstall, symlink/root binding refusal and interrupted recovery must remain observable through the executable. No-force uninstall; no forged receipt expands compiled scope. Test-only build overlays inject partial failures; no production fault variable.

## 4. Research and manifest

Shared guidance moves from old research.md to overrideable `agent-guidance.md`; harness description/judgment assets supply only native interaction differences. The command table derives from the manifest plumbing members. Ky's config launch verifies the registered MCP endpoint. No generated-copy flow file, research CLI LLM loop, duplicate official MCP, extra hook or account abstraction.

## 5. Acceptance and limits

Preserve existing deterministic inference acceptance logic, point it at the actual new binary and actual freshly built Ky main including `8d0e962`. Disposable HOME/XDG/history roots only. Real public CLI keyless lookup is distinct from Ky MCP lookup. Acceptance checks effective native config, discovery, installed skill text, returned metadata/citations and history/reopen without another Tavily replay; operator main disables win. The inference peer remains deterministic, not live-model proof. Pi projection is not Pi account execution. Crossbuild is not native Darwin execution. No daily/native shared service replacement or persistent account change.
