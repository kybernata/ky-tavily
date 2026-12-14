# Release tooling

Binary release tracks for ky-tavily, ported from `kybernata/ky`. The development shell, `make` targets and hooks are described in the [README](../README.md) and the Makefile.

## Releases

A release is a `vX.Y.Z` tag on GitHub, a GitHub Release with its assets, and then a binary-only nix flake for that release (the [stable track](#stable-track)).

1. A maintainer runs `contrib/release vX.Y.Z` (or `--major`, `--minor`, `--patch`, which bump the newest release tag). The first release must name its tag: `contrib/release v0.0.0`. The script refuses a dirty tree, an existing tag, and a tree with no commits since the latest release. It also refuses a branch that is behind or diverged from its origin counterpart, and deletes the local tag if either push fails. It runs `make check` and `make race`, writes the git-cliff notes for the tag to `dist/RELEASE_NOTES.md`, creates an annotated tag whose message is those notes, and pushes the branch and then the tag. It then finds the `release.yml` run for the tag with `gh`, prints its URL, and watches it with `gh run watch --exit-status`. A failed run stops the script at once and `stable` does not move. For a release from `main`, the script prints the `contrib/promote-stable` command to resume with. Ctrl-C stops the watch, not the run. `--no-watch` skips the watch. The script also skips it when `gh` is missing, is not logged in, or cannot find or watch the run.
2. The tag push starts `.github/workflows/release.yml`. Its trigger is the exact pattern `v[0-9]+.[0-9]+.[0-9]+`, so `bin-v*` tags and `unstable-*` tags never start it. It runs `pre-commit run --all-files`, `make check`, `make race`, `make cross-compile`, copies `scripts/install.sh` to `ky-tavily-install.sh`, writes `CHANGELOG.md` and the release notes, writes `SHA256SUMS` over the two binaries, and runs `gh release create --verify-tag` with the assets named one by one: `ky-tavily-linux-amd64`, `ky-tavily-darwin-arm64`, `ky-tavily-install.sh`, `SHA256SUMS`, `CHANGELOG.md`. The installer is not listed in `SHA256SUMS`. The workflow never pushes a branch or tag.
3. For a release from `main`, `contrib/release` then runs `contrib/promote-stable --wait 120 vX.Y.Z` on the maintainer's machine after a run that passed, or `--wait 1800` when it did not watch the run. It polls until the assets download, then proceeds as in the stable track. A release from another branch does not move `stable`; run `contrib/promote-stable --tag-only vX.Y.Z` to give it a `bin-` tag alone. If the wait runs out or is interrupted, nothing is pushed; run `contrib/promote-stable vX.Y.Z` once the release has finished.

The version stamp comes from `git describe` over tags matching `vX.Y.Z` only; `bin-v*` tags and tags with a suffix are invisible to it and to git-cliff.

Dry runs, which push nothing:

- `make cross-compile VERSION=v0.0.0` builds the two binaries into `dist` with a chosen version stamp.
- `make release-notes TAG=vX.Y.Z` writes the notes for a tag that does not exist yet.
- `contrib/promote-stable --dry-run vX.Y.Z` does everything but push, for a tag that is already released.
- `contrib/promote-stable --dry-run --assets-dir dist vX.Y.Z` tests the binary flake before any release exists. Put the two binaries and a `SHA256SUMS` (as the workflow writes it: `cd dist && sha256sum ky-tavily-darwin-arm64 ky-tavily-linux-amd64 > SHA256SUMS`) in the directory. It skips the origin, tag and `stable` checks, reads the nixpkgs pin from HEAD's `flake.lock`, renders and builds the flake, checks that `ky-tavily` reports `vX.Y.Z`, and prints the rendered flake's directory. It is valid only with `--dry-run`.

The project-specific names (`ky-tavily`, `kybernata/ky-tavily`, the asset names) are kept in a few variables at the top of `contrib/release`, `contrib/promote-stable` and `contrib/lib/binary-flake.sh`, and in `contrib/binary-flake.nix.in`, so the files can be reused.

`scripts/release_test.go` runs `contrib/release` against local bare repositories with a fake `gh` and a stub `contrib/promote-stable`. It covers the tag arithmetic, the run watch and its fallback, and touches no network.

## Stable track

`contrib/promote-stable` gives a published release a nix flake that installs the release binaries and compiles nothing. A release tag's own flake builds from source: a flake that fetches a binary must carry that binary's hash, the binaries exist only after the workflow builds them from the pushed tag, and each binary embeds its commit. So the binary flake is a generated commit beside the release: `flake.nix` (rendered from `contrib/binary-flake.nix.in`), its `flake.lock` and a README.

The script downloads `SHA256SUMS` and both binaries from `https://github.com/kybernata/ky-tavily/releases/download/vX.Y.Z`, checks each binary against `SHA256SUMS`, renders the flake with the hashes and the nixpkgs revision locked in the release's `flake.lock`, builds it, and checks that `ky-tavily` prints `vX.Y.Z` as its identity line. Then it pushes atomically, in one `git push --atomic`:

- the tag `bin-vX.Y.Z`, always, on the generated commit; and
- the branch `stable`, as a child of its previous tip, so it is always a fast-forward and the script never forces.

The forge is taken from the origin URL: `github.com` is GitHub, and a `gitlab.*`, `*.gitlab.*` or `gitlab-*` host is GitLab. Any other host (for example an ssh alias) stops the script, unless `KY_FORGE=github|gitlab` is set (these `KY_` names are kept from ky), with `KY_FORGE_HOST` and `KY_REPO_PATH` to replace an aliased host or path. It refuses a tag that is not on `origin/main`, a tag not newer than the version `stable` names, and a `bin-` tag that already exists. `--tag-only` writes only the `bin-` tag (and reuses `stable`'s tip when that already installs the release). CI never pushes `stable` or `bin-v*`.

Packages are `packages.<system>.default` for `x86_64-linux` and `aarch64-darwin`, and `overlays.default` (which adds `ky-tavily`). Other systems get no package from this flake and must build from source.

```sh
nix profile install github:kybernata/ky-tavily/stable          # the latest release
nix profile install github:kybernata/ky-tavily/bin-vX.Y.Z     # one release
```

## Unstable track

The unstable track installs prebuilt binaries of `main` without waiting for a release:

```sh
nix profile install github:kybernata/ky-tavily/unstable
nix profile upgrade --all    # or name the profile entry
```

`.github/workflows/unstable.yml` runs `contrib/publish-unstable` daily (05:17 UTC) and on demand, only on `main`. The script resolves HEAD and fetches `origin/unstable`. When that branch's `SOURCE` file already records HEAD, it prints `Unchanged since <release>` and stops, so a day without commits builds nothing. Otherwise it runs `make check`, `make race` and `make cross-compile`, writes `SHA256SUMS`, and creates a GitHub prerelease named `unstable-<yyyymmddHHMM>-<sha7>` (UTC) with `gh release create --prerelease --latest=false --target <sha>`. The prerelease holds the two binaries and `SHA256SUMS`. The script then downloads and checks every asset anonymously, renders `contrib/binary-flake.nix.in`, builds the flake, and pushes a commit to `unstable` as a child of its previous tip, so the push is always a fast-forward and the script never forces. If that push fails, the script deletes the prerelease it just created. After a good push it deletes the `unstable-` prereleases beyond the newest 10 (`KY_UNSTABLE_KEEP`), together with their tags. A failed prune only prints a warning. It never touches releases that are not prereleases, or other tags.

The version stamp is `git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --exclude 'v*[!0-9.]*'`, for example `v0.0.0-3-gabc1234` (`dev` before the first release tag); the binary prints it as its identity line. When `main` is exactly at a release tag, the stamp equals that tag (`v0.0.0`) and the unstable binaries differ from the release only in the commit field. The `unstable` branch holds `flake.nix`, `flake.lock`, `README.md` and `SOURCE`. `SOURCE` has three lines: `ky-tavily <full sha>`, `version <stamp>` and `release <tag>`. The change gate reads the `ky-tavily` line. A branch without `SOURCE` is an error, not a branch to overwrite.

The unstable track is not a release. The prerelease is never Latest, so `releases/latest` and the installer stay on the stable track. There is no `v` tag and no changelog, and the `unstable-` prefix keeps these tags out of `git describe`, git-cliff and `release.yml`. Only the newest 10 builds stay downloadable: an older `unstable` flake no longer installs. To keep a pin working, pin `stable` or a `bin-vX.Y.Z` tag.

Manual runs:

- `contrib/release --unstable` runs `gh workflow run unstable.yml --ref main`, and `contrib/release --force-unstable` adds `-f force=true` to build even when `unstable` has HEAD. It tags and pushes nothing, and warns when local `main` is ahead of `origin/main` (CI builds `origin/main`). It then finds the run with `gh`, prints its URL, and watches it; a failed run makes the script exit with an error. When `gh` finds the run but cannot tell how it ended, the script prints a note with the run URL (the run keeps going) and exits 0. With `--no-watch`, or when `gh` cannot find the run, it prints the Actions URL and exits.
- `gh workflow run unstable.yml --ref main [-f force=true]`, or the Actions tab, Unstable, Run workflow (with the `force` box).
- `contrib/publish-unstable --dry-run [--force]` runs outside CI. It builds into `dist`, uses `file://` asset URLs (each asset is added to the nix store first, so `fetchurl` resolves), builds the rendered flake, checks that `ky-tavily` reports the stamp, and copies the flake to `dist/unstable-flake`. It creates, pushes and prunes nothing. Outside a dry run the script refuses to run unless `GITHUB_ACTIONS=true`, `GITHUB_REF` is `refs/heads/$KY_DEFAULT_BRANCH`, `GH_TOKEN` is set and the tracked tree is clean.

GitHub disables scheduled workflows in a repository that has had no activity for 60 days. When that happens, the daily build stops silently: re-enable the workflow in the Actions tab. `workflow_dispatch` runs are not affected.

The names (`ky-tavily`, `unstable`, `unstable-`, `kybernata/ky-tavily`, `dist`) are variables at the top of `contrib/publish-unstable`; it shares `contrib/lib/binary-flake.sh` and the flake template with `contrib/promote-stable`. `scripts/publish_unstable_test.go` covers the change gate with local bare repositories and fake tools, and binds no socket.

## Repository setup

A maintainer sets these up on GitHub once, before the first release. They are settings, not files, so nothing in the repository enforces them.

- The repository must stay public. The generated flake fetches the release assets anonymously, so a private repository breaks `nix profile install` for everyone but its collaborators.
- Settings, Actions, General, Workflow permissions: `release.yml` and `unstable.yml` declare `permissions: contents: write` themselves, which is enough when the setting allows it. If the first release fails to create the GitHub Release with a permission error, set the default to read and write permissions.
- Rulesets:
  - `stable` branch: block force pushes and block deletion. Do not restrict updates: `contrib/promote-stable` pushes to it with an ordinary fast-forward.
  - `v*` tags: block updates and deletion, so a published release tag never moves.
  - `bin-v*` tags: block updates and deletion, for the same reason.
  - `unstable` branch: block force pushes and block deletion, and nothing else. The workflow pushes with `GITHUB_TOKEN`, which must still be able to fast-forward the branch, so do not restrict updates, require a pull request or require status checks.
  - `unstable-*` tags must stay unprotected: the unstable track deletes old ones with `gh release delete --cleanup-tag`.
  - Do not add a ruleset that blocks tag creation for the maintainer who runs `contrib/release`, or that requires a pull request on `stable`.
