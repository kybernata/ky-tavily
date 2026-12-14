package scripts

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// contrib/release, run against a real git repository with a local bare
// repository for origin (no network). The gate tools are fakes that succeed,
// make is real and runs a three-target Makefile, and promote-stable is a stub
// that records its arguments, so a case shows only which tag the script
// computed, where it pushed it, and how long it asked promote-stable to wait.
// Needs bash, git and make on PATH, and jq for the run-watch cases (the gh
// shim applies the script's --jq filter to canned JSON with it). The nix
// build never runs this test (flake.nix builds only subPackages, so the
// checkPhase skips scripts/).
//
// gh is a PATH shim too (see ghShim), so no case reaches GitHub: by default
// it fails like a gh that is not logged in.

type releaseRepo struct {
	t      *testing.T
	env    []string
	work   string
	origin string
	log    string // promote-stable's recorded arguments
	bin    string // the PATH shims
	state  string // the gh shim's answers and call log
}

// releaseFakeTools are the precondition tools contrib/release checks for,
// except git and make, which the tests run for real.
var releaseFakeTools = []string{"git-cliff", "go", "gofumpt", "golangci-lint", "shellcheck", "pre-commit", "curl", "nix"}

func newReleaseRepo(t *testing.T) *releaseRepo {
	t.Helper()
	for _, tool := range []string{"bash", "git", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range releaseFakeTools {
		writeExecutable(t, filepath.Join(bin, tool), "#!/bin/sh\nexit 0\n")
	}
	r := &releaseRepo{
		t:      t,
		work:   filepath.Join(root, "work"),
		origin: filepath.Join(root, "origin.git"),
		log:    filepath.Join(root, "promote.log"),
		bin:    bin,
		state:  filepath.Join(root, "shim"),
	}
	if err := os.MkdirAll(r.state, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(bin, "gh"), ghShim)
	r.env = append(gitTestEnv(root), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"SHIM_STATE="+r.state, "SHIM_ORIGIN="+r.origin, "RELEASE_LOOKUP_TRIES=3", "RELEASE_LOOKUP_DELAY=0")
	git(t, r.env, root, "init", "-q", "--bare", "-b", "main", r.origin)
	git(t, r.env, root, "init", "-q", "-b", "main", r.work)
	git(t, r.env, r.work, "remote", "add", "origin", r.origin)

	script, err := os.ReadFile(filepath.Join("..", "contrib", "release"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.work, "contrib"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, filepath.Join(r.work, "contrib", "release"), string(script))
	// With $SHIM_STATE/promote.sleep the stub then waits, so a test can
	// interrupt it.
	writeExecutable(t, filepath.Join(r.work, "contrib", "promote-stable"),
		"#!/bin/sh\necho \"$*\" >> '"+r.log+"'\n[ ! -f \"$SHIM_STATE/promote.sleep\" ] || sleep 30\n")
	// release-notes must write $(DIST)/RELEASE_NOTES.md for the tag message.
	makefile := "DIST ?= dist\n.PHONY: check race release-notes\ncheck race:\n\t@true\n" +
		"release-notes:\n\t@mkdir -p $(DIST) && echo '## [$(TAG)] notes' > $(DIST)/RELEASE_NOTES.md\n"
	if err := os.WriteFile(filepath.Join(r.work, "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.work, ".gitignore"), []byte("dist/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r.env, r.work, "add", "-A")
	r.commit("chore: start")
	git(t, r.env, r.work, "push", "-q", "origin", "main")
	return r
}

func (r *releaseRepo) commit(msg string) {
	r.t.Helper()
	git(r.t, r.env, r.work, "commit", "-q", "--allow-empty", "-m", msg)
}

func (r *releaseRepo) release(args ...string) (string, int) {
	r.t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join("contrib", "release")}, args...)...)
	cmd.Dir = r.work
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return string(out), 0
}

func (r *releaseRepo) localTags() []string {
	return strings.Fields(git(r.t, r.env, r.work, "tag", "--list"))
}

func (r *releaseRepo) originTags() []string {
	return strings.Fields(git(r.t, r.env, r.work, "--git-dir", r.origin, "tag", "--list"))
}

// The first release is explicit: a bump with no release tag refuses, and
// names the explicit form. Tags outside the release namespace (a milestone,
// an rc, the stable branch's bin- tag) are not release tags.
func TestReleaseBumpRefusesWithoutReleaseTag(t *testing.T) {
	for _, flag := range []string{"--major", "--minor", "--patch"} {
		t.Run(flag, func(t *testing.T) {
			r := newReleaseRepo(t)
			for _, tag := range []string{"phase-1", "v1.0.0-rc1", "bin-v1.0.0"} {
				git(t, r.env, r.work, "tag", tag)
			}
			r.commit("feat: more")
			before := r.localTags()
			out, code := r.release(flag)
			if code != 1 {
				t.Fatalf("exit %d, want 1:\n%s", code, out)
			}
			if !strings.Contains(out, "no release tag exists yet") || !strings.Contains(out, "contrib/release v0.0.0") {
				t.Errorf("refusal does not name the explicit first release:\n%s", out)
			}
			if got := r.localTags(); strings.Join(got, " ") != strings.Join(before, " ") {
				t.Errorf("tags changed: %v -> %v", before, got)
			}
			if got := r.originTags(); len(got) != 0 {
				t.Errorf("origin got tags: %v", got)
			}
		})
	}
}

func TestReleaseUsage(t *testing.T) {
	r := newReleaseRepo(t)
	out, code := r.release("--help")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "contrib/release v0.0.0", "[--no-watch]", "Ctrl-C stops the watch, not the run.")
}

// The explicit form cuts the first release. gh is not logged in, so the
// script does not watch and promote-stable waits the full asset poll.
func TestReleaseExplicitFirstRelease(t *testing.T) {
	r := newReleaseRepo(t)
	out, code := r.release("v0.0.0")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if got := r.originTags(); strings.Join(got, " ") != "v0.0.0" {
		t.Errorf("origin tags = %v, want [v0.0.0]", got)
	}
	if got := r.promoteLog(); got != "--wait 1800 v0.0.0" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 1800 v0.0.0")
	}
}

// A baseline v0.0.0 that exists only locally counts as the latest release,
// so --patch cuts v0.0.1; only the new tag is pushed.
func TestReleaseBumpFromLocalBaseline(t *testing.T) {
	r := newReleaseRepo(t)
	git(t, r.env, r.work, "tag", "v0.0.0")
	r.commit("feat: first change")
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "Releasing v0.0.0 -> v0.0.1") {
		t.Errorf("did not bump from the baseline:\n%s", out)
	}
	if got := r.originTags(); strings.Join(got, " ") != "v0.0.1" {
		t.Errorf("origin tags = %v, want only [v0.0.1] (the baseline stays local)", got)
	}
	if logged, _ := os.ReadFile(r.log); !strings.Contains(string(logged), "v0.0.1") {
		t.Errorf("promote-stable was not run for v0.0.1: %q", logged)
	}
}

// rc and bin- tags are not release tags, so a bump counts from the newest
// plain vX.Y.Z even when an rc tag is newer.
func TestReleaseBumpIgnoresRcAndBinTags(t *testing.T) {
	r := newReleaseRepo(t)
	git(t, r.env, r.work, "tag", "v0.1.0")
	r.commit("feat: next")
	git(t, r.env, r.work, "tag", "v0.2.0-rc1")
	git(t, r.env, r.work, "tag", "bin-v0.3.0")
	out, code := r.release("--minor")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	if !strings.Contains(out, "Releasing v0.1.0 -> v0.2.0") {
		t.Errorf("rc or bin- tag was taken for the latest release:\n%s", out)
	}
}

// An explicit tag must be plain vX.Y.Z (cliff's tag_pattern and the stamp
// agree on that namespace).
func TestReleaseExplicitTagMustBePlain(t *testing.T) {
	for _, tag := range []string{"v1.2.3-rc1", "v1.2"} {
		t.Run(tag, func(t *testing.T) {
			r := newReleaseRepo(t)
			out, code := r.release(tag)
			if code != 1 {
				t.Fatalf("exit %d, want 1:\n%s", code, out)
			}
			if !strings.Contains(out, "Usage: contrib/release") {
				t.Errorf("no usage text:\n%s", out)
			}
			if got := r.localTags(); len(got) != 0 {
				t.Errorf("tags created: %v", got)
			}
		})
	}
}

// --- Watching the CI run ---

// ghShim stands in for gh. A call is keyed by its first two arguments
// (run-list, run-watch, workflow-run, ...) and its whole argv is appended to
// $SHIM_STATE/calls. The key's answers are the files $SHIM_STATE/KEY.1,
// KEY.2, ... holding what the real gh would print: call N prints file N (the
// last file repeats), through jq -r when the call has a --jq argument, so the
// script's own filter runs against real-shaped JSON. It then exits with
// KEY.rc (default 0). A key with no files and no .rc exits 1, like a gh that
// is not logged in. KEY.sleep makes the call wait first, so a test can
// interrupt it. Each call also records the tags origin has at that moment in
// $SHIM_STATE/origin-tags, to show what came before the push.
const ghShim = `#!/bin/sh
d="$SHIM_STATE"
key="$1-$2"
echo "$(basename "$0") $*" >> "$d/calls"
echo "$key $(git --git-dir="$SHIM_ORIGIN" tag --list | tr '\n' ' ')" >> "$d/origin-tags"
n=$(cat "$d/$key.count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$d/$key.count"
m=$(ls "$d" | grep -c "^$key\\.[0-9][0-9]*$")
if [ "$m" -eq 0 ] && [ ! -f "$d/$key.rc" ]; then exit 1; fi
[ "$n" -le "$m" ] || n=$m
filter=""
prev=""
for a in "$@"; do
	[ "$prev" != "--jq" ] || filter="$a"
	prev="$a"
done
[ ! -f "$d/$key.sleep" ] || sleep "$(cat "$d/$key.sleep")"
if [ -f "$d/$key.$n" ]; then
	if [ -n "$filter" ]; then jq -r "$filter" < "$d/$key.$n" || exit 1; else cat "$d/$key.$n"; fi
fi
if [ -f "$d/$key.rc" ]; then exit "$(cat "$d/$key.rc")"; fi
exit 0
`

// dispatchOut is what gh workflow run prints when it is not on a terminal.
const dispatchOut = "https://github.com/own/tool/actions/runs/777\n"

func needJQ(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not on PATH")
	}
}

// shim sets the answers of one shim call key (see ghShim).
func (r *releaseRepo) shim(key string, answers ...string) {
	r.t.Helper()
	for i, a := range answers {
		r.shimFile(key, fmt.Sprint(i+1), a)
	}
}

func (r *releaseRepo) shimFile(key, ext, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.state, key+"."+ext), []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *releaseRepo) shimRC(key, rc string)      { r.t.Helper(); r.shimFile(key, "rc", rc) }
func (r *releaseRepo) shimSleep(key, secs string) { r.t.Helper(); r.shimFile(key, "sleep", secs) }

// runs is a gh run list answer, newest first, as gh prints it.
func runs(ids ...int) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf(`{"databaseId":%d,"url":"https://github.com/own/tool/actions/runs/%d","createdAt":"2026-12-10T12:00:00Z"}`, id, id))
	}
	return "[" + strings.Join(parts, ",") + "]\n"
}

func runView(conclusion string) string {
	return `{"status":"completed","conclusion":"` + conclusion + `"}` + "\n"
}

// watchPass, watchFail, watchLost and watchHang set what gh run watch (and
// the gh run view it falls back to) answer.
func (r *releaseRepo) watchPass() { r.shimRC("run-watch", "0") }

func (r *releaseRepo) watchFail() {
	r.shimRC("run-watch", "1")
	r.shim("run-view", runView("failure"))
}

func (r *releaseRepo) watchLost() {
	r.shimRC("run-watch", "1")
	r.shimRC("run-view", "1")
}

func (r *releaseRepo) watchHang() {
	r.shimRC("run-watch", "0")
	r.shimSleep("run-watch", "30")
}

func (r *releaseRepo) calls() string {
	b, _ := os.ReadFile(filepath.Join(r.state, "calls"))
	return string(b)
}

// watchCalled reports whether the script called gh run watch.
func (r *releaseRepo) watchCalled() bool {
	return strings.Contains(r.calls(), "gh run watch ")
}

// originTagsAtCalls returns, for each shim call of key, the tags origin had
// when it was made.
func (r *releaseRepo) originTagsAtCalls(key string) []string {
	b, _ := os.ReadFile(filepath.Join(r.state, "origin-tags"))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(l, key+" "); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

func (r *releaseRepo) promoteLog() string {
	b, _ := os.ReadFile(r.log)
	return strings.TrimSpace(string(b))
}

func (r *releaseRepo) sha(rev string) string {
	r.t.Helper()
	return strings.TrimSpace(git(r.t, r.env, r.work, "rev-parse", rev+"^{commit}"))
}

// stableRepo is a repository one commit past a local v0.0.0, ready for
// --patch (which cuts v0.0.1). The shim lists run 4100 before the push (the
// floor) and 4242 after it: the release run.
func stableRepo(t *testing.T) *releaseRepo {
	t.Helper()
	needJQ(t)
	r := newReleaseRepo(t)
	git(t, r.env, r.work, "tag", "v0.0.0")
	r.commit("feat: first change")
	r.shim("run-list", runs(4100), runs(4242, 4100))
	return r
}

func wantContains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

func wantAbsent(t *testing.T, out string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(out, n) {
			t.Errorf("output has %q:\n%s", n, out)
		}
	}
}

// A release whose run passes prints the run block, watches, and then asks
// promote-stable for a short wait: only CDN lag is left. The lookup names
// the tag's commit and ref, and takes only a run newer than the one that
// existed before the push.
func TestReleaseWatchSuccess(t *testing.T) {
	r := stableRepo(t)
	r.watchPass()
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "Release run (release.yml on v0.0.1)", "web: https://github.com/own/tool/actions/runs/4242",
		"gh run watch 4242", "Watching the release run. Ctrl-C stops the watch, not the run.", "The watch ended after 0s.")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 120 v0.0.1")
	}
	calls := r.calls()
	wantContains(t, calls, "--workflow release.yml", "--event push --branch v0.0.1", "--commit "+r.sha("v0.0.1"),
		"run watch 4242 --exit-status --compact --interval 15")
	// The floor query comes first, before the tag exists on origin; the
	// lookup comes after the push.
	at := r.originTagsAtCalls("run-list")
	if len(at) < 2 {
		t.Fatalf("want a floor query and a lookup, got %d list calls:\n%s", len(at), calls)
	}
	if at[0] != "" {
		t.Errorf("the floor was taken after the tag push (origin had %q)", at[0])
	}
	if at[len(at)-1] != "v0.0.1" {
		t.Errorf("the lookup ran before the tag push (origin had %q)", at[len(at)-1])
	}
}

// With no earlier run (the first release of a new tool) the floor query
// prints nothing, the floor is 0, and the first run is found.
func TestReleaseWatchWithNoEarlierRun(t *testing.T) {
	r := stableRepo(t)
	r.shim("run-list", "[]\n", runs(4242))
	r.watchPass()
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "Release run (release.yml on v0.0.1)", "4242")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 120 v0.0.1")
	}
}

// A failed run stops the script at once: no promote-stable, an error with
// the run, the log command and the resume command; the tag stays pushed.
func TestReleaseWatchFailure(t *testing.T) {
	r := stableRepo(t)
	r.watchFail()
	out, code := r.release("--patch")
	if code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", code, out)
	}
	wantContains(t, out, "error: release.yml failed for v0.0.1; stable was not moved.", "web: https://", "4242",
		"log: gh run view 4242 --log-failed", "The tag v0.0.1 is pushed.", "contrib/promote-stable --wait 1800 v0.0.1")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after a failed run: %q", got)
	}
	if got := r.originTags(); strings.Join(got, " ") != "v0.0.1" {
		t.Errorf("origin tags = %v, want [v0.0.1]", got)
	}
}

// gh run watch also exits non-zero when it cannot watch (a token with no
// checks:read). When gh run view then reports a run that passed, it is a
// pass: the short wait, exit 0.
func TestReleaseWatchNonZeroButRunPassed(t *testing.T) {
	r := stableRepo(t)
	r.shimRC("run-watch", "1")
	r.shim("run-view", runView("success"))
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantAbsent(t, out, "stable was not moved", "could not tell")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want %q", got, "--wait 120 v0.0.1")
	}
}

// The run lookup retries while the answer has no newer run, then finds it.
func TestReleaseWatchLookupRetries(t *testing.T) {
	r := stableRepo(t)
	r.shim("run-list", runs(4100), runs(4100), runs(4242, 4100))
	r.watchPass()
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "Release run (release.yml on v0.0.1)")
	if got := r.promoteLog(); got != "--wait 120 v0.0.1" {
		t.Errorf("promote-stable ran as %q", got)
	}
}

// A tag deleted and cut again on the same commit has an older run on that
// commit. The lookup must not take it for the new run: it sees only runs
// newer than the floor, so with no new run it falls back to the asset poll.
func TestReleaseWatchIgnoresOlderRunOfTheSameCommit(t *testing.T) {
	r := stableRepo(t)
	// The old run 4100 is the newest run before the push and is still the
	// only run the lookup sees.
	r.shim("run-list", runs(4100), runs(4100))
	r.watchFail() // would fail the release, if the old run were taken
	out, code := r.release("--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "could not find the release run")
	wantAbsent(t, out, "Release run (release.yml on", "stable was not moved")
	if r.watchCalled() {
		t.Errorf("the old run was watched:\n%s", r.calls())
	}
	if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want the long wait", got)
	}
}

// When gh cannot give the run, the asset poll decides alone, as before the
// script watched: the long wait, a note, and no watch.
func TestReleaseWatchFallsBackToAssetPoll(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, r *releaseRepo)
		note  string
	}{
		{"lookup miss", func(_ *testing.T, r *releaseRepo) { r.shim("run-list", runs(4100), "") }, "could not find the release run"},
		{"floor query error (not logged in)", func(_ *testing.T, r *releaseRepo) { r.shimRC("run-list", "1") }, "could not find the release run"},
		{"gh missing", func(t *testing.T, r *releaseRepo) {
			// PATH with the real tools but no gh.
			dir := t.TempDir()
			for _, tool := range []string{"bash", "sh", "git", "make", "sed", "grep", "date", "sleep", "cat", "dirname", "basename", "mkdir", "rm", "mktemp", "tr", "ls", "env", "uname", "true", "false"} {
				if p, err := exec.LookPath(tool); err == nil {
					_ = os.Symlink(p, filepath.Join(dir, tool))
				}
			}
			for _, tool := range releaseFakeTools {
				_ = os.Symlink(filepath.Join(r.bin, tool), filepath.Join(dir, tool))
			}
			r.env = append(r.env, "PATH="+dir)
		}, "'gh' not found on PATH"},
		{"watch cannot tell", func(_ *testing.T, r *releaseRepo) { r.watchLost() }, "could not tell how the run ended"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := stableRepo(t)
			c.setup(t, r)
			out, code := r.release("--patch")
			if code != 0 {
				t.Fatalf("exit %d, want 0:\n%s", code, out)
			}
			wantContains(t, out, c.note, "Once released:")
			if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
				t.Errorf("promote-stable ran as %q, want the long wait", got)
			}
		})
	}
}

// --no-watch never calls gh and keeps the long asset poll.
func TestReleaseNoWatch(t *testing.T) {
	r := stableRepo(t)
	r.watchFail()
	out, code := r.release("--no-watch", "--patch")
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	wantContains(t, out, "Watch the workflow:", "https://github.com/kybernata/ky-tavily/actions")
	wantAbsent(t, out, "Watching the release run")
	if c := r.calls(); c != "" {
		t.Errorf("--no-watch called gh:\n%s", c)
	}
	if got := r.promoteLog(); got != "--wait 1800 v0.0.1" {
		t.Errorf("promote-stable ran as %q, want the long wait", got)
	}
}

// Only a release from main can resume with promote-stable, which refuses a
// tag that is not on main. A release from a side branch is still watched,
// but prints no resume command and never promotes.
func TestReleaseWatchFromSideBranch(t *testing.T) {
	for _, outcome := range []string{"fails", "passes"} {
		t.Run(outcome, func(t *testing.T) {
			r := stableRepo(t)
			git(t, r.env, r.work, "checkout", "-q", "-b", "side")
			if outcome == "fails" {
				r.watchFail()
			} else {
				r.watchPass()
			}
			out, code := r.release("--patch")
			wantAbsent(t, out, "resume", "Resume", "contrib/promote-stable")
			wantContains(t, out, "Release run (release.yml on v0.0.1)", "Watching the release run")
			if got := r.promoteLog(); got != "" {
				t.Errorf("promote-stable ran for a side-branch release: %q", got)
			}
			if outcome == "fails" {
				if code != 1 {
					t.Fatalf("exit %d, want 1:\n%s", code, out)
				}
				wantContains(t, out, "Stable does not move for a release from 'side'.")
			} else {
				if code != 0 {
					t.Fatalf("exit %d, want 0:\n%s", code, out)
				}
				wantContains(t, out, "released from 'side', not main, so stable was not moved")
			}
		})
	}
}

// interrupt starts contrib/release in its own process group, waits until
// ready reports true, sends SIGINT to the group (as a terminal does) and
// returns the output and the exit code.
func (r *releaseRepo) interrupt(ready func(out string) bool, args ...string) (string, int) {
	r.t.Helper()
	outFile := filepath.Join(r.t.TempDir(), "out")
	of, err := os.Create(outFile)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = of.Close() }()
	cmd := exec.Command("bash", append([]string{filepath.Join("contrib", "release")}, args...)...)
	cmd.Dir = r.work
	cmd.Env = r.env
	cmd.Stdout, cmd.Stderr = of, of
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		r.t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.Now().Add(30 * time.Second)
	for {
		b, _ := os.ReadFile(outFile)
		if ready(string(b)) {
			break
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			r.t.Fatalf("the script never got ready:\n%s", b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err != nil {
		r.t.Fatal(err)
	}
	code := 0
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			r.t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		r.t.Fatal("the script ignored SIGINT")
	}
	b, _ := os.ReadFile(outFile)
	return string(b), code
}

// Ctrl-C during the watch stops the script, says the run keeps going, and
// prints the resume command. SIGINT goes to the whole process group, as a
// terminal sends it.
func TestReleaseWatchInterrupt(t *testing.T) {
	r := stableRepo(t)
	r.watchHang()
	out, code := r.interrupt(func(out string) bool {
		return strings.Contains(out, "Watching the release run") && r.watchCalled()
	}, "--patch")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "contrib/promote-stable --wait 1800 v0.0.1")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after Ctrl-C: %q", got)
	}
}

// Ctrl-C during the run lookup, which can take a minute after the push,
// prints the same message.
func TestReleaseInterruptDuringLookup(t *testing.T) {
	r := stableRepo(t)
	r.shim("run-list", runs(4100), runs(4100))
	r.env = append(r.env, "RELEASE_LOOKUP_TRIES=5", "RELEASE_LOOKUP_DELAY=30")
	out, code := r.interrupt(func(string) bool {
		return strings.Count(r.calls(), " list ") >= 2
	}, "--patch")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "contrib/promote-stable --wait 1800 v0.0.1")
	if got := r.promoteLog(); got != "" {
		t.Errorf("promote-stable ran after Ctrl-C: %q", got)
	}
}

// Ctrl-C during promote-stable, after the watch (or the lookup that found
// nothing), is not a Ctrl-C of the watch: the script must not say the run
// keeps going.
func TestReleaseInterruptDuringPromote(t *testing.T) {
	cases := []struct {
		name  string
		setup func(r *releaseRepo)
	}{
		{"after a watched run passed", func(r *releaseRepo) { r.watchPass() }},
		{"after the lookup found nothing", func(r *releaseRepo) { r.shim("run-list", runs(4100), runs(4100)) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := stableRepo(t)
			c.setup(r)
			r.shimFile("promote", "sleep", "")
			out, _ := r.interrupt(func(string) bool { return r.promoteLog() != "" }, "--patch")
			wantAbsent(t, out, "Stopped watching", "keeps going")
		})
	}
}

// The unstable track: start the run, find it, watch it.
func TestReleaseUnstableWatch(t *testing.T) {
	cases := []struct {
		name     string
		setup    func(r *releaseRepo)
		args     []string
		code     int
		want     []string
		not      []string
		watch    bool
		dispatch string // the gh workflow run arguments
	}{
		{
			"success", func(r *releaseRepo) { r.shim("workflow-run", dispatchOut); r.watchPass() }, nil, 0,
			[]string{"Unstable run (unstable.yml on main)", "777", "The watch ended after", "The unstable run passed.", "Published:", "newest unstable-"},
			nil, true, "workflow run unstable.yml --ref main\n",
		},
		{
			"failure", func(r *releaseRepo) { r.shim("workflow-run", dispatchOut); r.watchFail() }, nil, 1,
			[]string{"error: unstable.yml failed for origin/main", "nothing was published", "web: https://", "log: gh run view 777 --log-failed"},
			[]string{"Published:"},
			true, "",
		},
		{
			"watch cannot tell", func(r *releaseRepo) { r.shim("workflow-run", dispatchOut); r.watchLost() }, nil, 0,
			[]string{"could not tell how", "keeps going. See https://"},
			[]string{"Published:"},
			true, "",
		},
		{"run found by lookup, newer than the floor", func(r *releaseRepo) {
			r.shim("workflow-run", "")
			r.shim("run-list", runs(4100), runs(4242, 4100))
			r.watchPass()
		}, []string{"--force-unstable"}, 0, []string{"Unstable run", "4242", "Published:"}, nil, true, "workflow run unstable.yml --ref main -f force=true\n"},
		{"only an older run exists", func(r *releaseRepo) {
			r.shim("workflow-run", "")
			r.shim("run-list", runs(4100), runs(4100))
			r.watchFail()
		}, nil, 0, []string{"could not find the", "Started the unstable ", "Watch it:"}, []string{"Published:", "4100"}, false, ""},
		{"floor query fails", func(r *releaseRepo) {
			r.shim("workflow-run", "")
			r.shimRC("run-list", "1")
		}, nil, 0, []string{"could not find the", "Started the unstable ", "Watch it:"}, []string{"Published:"}, false, ""},
		{
			"--no-watch starts and exits", func(r *releaseRepo) { r.shim("workflow-run", dispatchOut); r.watchFail() },
			[]string{"--no-watch"},
			0,
			[]string{"Started the unstable ", "Watch it:", "https://github.com/kybernata/ky-tavily/actions/workflows/unstable.yml", dispatchOut},
			[]string{"Published:", "Watching"},
			false, "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			needJQ(t)
			r := newReleaseRepo(t)
			c.setup(r)
			args := c.args
			if len(args) == 0 || args[0] == "--no-watch" {
				args = append(append([]string{}, args...), "--unstable")
			}
			out, code := r.release(args...)
			if code != c.code {
				t.Fatalf("exit %d, want %d:\n%s", code, c.code, out)
			}
			wantContains(t, out, c.want...)
			wantAbsent(t, out, c.not...)
			if watched := r.watchCalled(); watched != c.watch {
				t.Errorf("watched = %v, want %v:\n%s", watched, c.watch, r.calls())
			}
			if c.dispatch != "" {
				wantContains(t, r.calls(), "gh "+c.dispatch)
			}
			if c.name == "--no-watch starts and exits" {
				if got := strings.TrimSpace(r.calls()); got != "gh workflow run unstable.yml --ref main" {
					t.Errorf("--no-watch made other gh calls:\n%s", got)
				}
			}
			if got := r.originTags(); len(got) != 0 {
				t.Errorf("--unstable pushed tags: %v", got)
			}
		})
	}
}

// The unstable lookup asks only for dispatch runs on main of the unstable
// workflow, and takes the floor before it starts the run.
func TestReleaseUnstableLookupFlags(t *testing.T) {
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim("workflow-run", "")
	r.shim("run-list", runs(4100), runs(4242, 4100))
	r.watchPass()
	if out, code := r.release("--unstable"); code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	calls := r.calls()
	wantContains(t, calls, "run list --workflow unstable.yml --limit 1", "run list --workflow unstable.yml --event workflow_dispatch --branch main")
	floor := strings.Index(calls, "run list --workflow unstable.yml --limit 1")
	start := strings.Index(calls, "workflow run unstable.yml")
	if floor < 0 || start < 0 || floor > start {
		t.Errorf("the floor was not taken before the run was started:\n%s", calls)
	}
}

// Ctrl-C during the floor query, before the run is started, must not say a
// run keeps going: nothing has started.
func TestReleaseUnstableInterruptBeforeDispatch(t *testing.T) {
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim("workflow-run", dispatchOut)
	r.shim("run-list", runs(4100))
	r.shimSleep("run-list", "30")
	out, _ := r.interrupt(func(string) bool {
		return strings.Contains(r.calls(), " list ")
	}, "--unstable")
	wantAbsent(t, out, "keeps going", "Stopped watching")
	if strings.Contains(r.calls(), "gh workflow run") {
		t.Errorf("the run was started after Ctrl-C:\n%s", r.calls())
	}
}

// Ctrl-C on --unstable says the run keeps going and prints where it is.
func TestReleaseUnstableInterrupt(t *testing.T) {
	needJQ(t)
	r := newReleaseRepo(t)
	r.shim("workflow-run", dispatchOut)
	r.watchHang()
	out, code := r.interrupt(func(out string) bool {
		return strings.Contains(out, "Watching the unstable") && r.watchCalled()
	}, "--unstable")
	if code != 130 {
		t.Errorf("exit = %d, want 130:\n%s", code, out)
	}
	wantContains(t, out, "Stopped watching. The run keeps going.", "/777")
}
