package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/kybernata/ky-tavily/internal/basedir"
	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

// Ownership declares whether a component owns an exclusive tree or only
// enumerated complete files in a shared directory.
type Ownership string

const (
	// Tree includes every member below Root; unexpected files are drift.
	Tree Ownership = "tree"
	// Files excludes neighbors, even when they change during installation.
	Files Ownership = "files"
)

// Component is a resolved ownership boundary. Allowed lists every supported
// current and historical path for Files. Keep retired components with empty
// Output until their old receipts no longer need to be supported. A nil Output
// means inspection for uninstall, not an empty desired projection.
type Component struct {
	ID      string
	Kind    Ownership
	Root    string
	Allowed []string
	Output  map[string][]byte
}

// Receipt is independent of the public command manifest and legacy tree stamp.
// Paths are evidence only: every read is checked against compiled Components.
type Receipt struct {
	Format     int                `json:"format"`
	Tool       string             `json:"tool"`
	Target     string             `json:"target"`
	Version    string             `json:"toolVersion"`
	Components []ReceiptComponent `json:"components"`
}

// ReceiptComponent records one component's resolved binding and member hashes.
type ReceiptComponent struct {
	ID    string            `json:"id"`
	Kind  Ownership         `json:"kind"`
	Root  string            `json:"root"`
	Files map[string]string `json:"files"`
}

// Finding is a flat doctor diagnostic. Comparison names distinguish disk from
// desired drift, including when both comparisons fail for the same path.
type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ComponentState exposes each component independently of summary precedence.
type ComponentState struct {
	ID    string `json:"id"`
	Root  string `json:"root"`
	State State  `json:"state"`
}

// Inspection is a complete target observation; Pending requires an explicit
// recovery operation even when the ordinary content state is current.
type Inspection struct {
	State      State            `json:"state"`
	Components []ComponentState `json:"components"`
	Findings   []Finding        `json:"findings"`
	Pending    bool             `json:"pending"`
}

// Target is a validated plan plus its private bookkeeping location. Construct
// it with NewTarget; the static registry supplies name, never a CLI path.
type Target struct {
	Name       string
	Components []Component
	Dir        string
}

// installStateRoot is below the resolved state base (basedir), so a
// symlinked HOME or XDG_STATE_HOME is trusted and everything below stays
// strict. A relative XDG_STATE_HOME is refused; the root is still returned,
// for doctor to name the unusable root.
func installStateRoot() (string, error) {
	state, err := basedir.State()
	if err != nil {
		return "", err
	}
	root := filepath.Join(state, "ky-tavily", "install")
	if !filepath.IsAbs(state) {
		return root, scopeError(state, "XDG_STATE_HOME must be absolute")
	}
	return root, nil
}

// ReceiptEntry is one entry under the install state root; Dir is false for a
// symlink or any non-directory.
type ReceiptEntry struct {
	Name string
	Dir  bool
}

// UnusableRootError reports an install state root that cannot be listed
// safely: it, or an ancestor, is a symlink or not a directory, it cannot be
// read, or XDG_STATE_HOME is relative. No receipt below it can be inspected.
type UnusableRootError struct {
	Root string
	Err  error
}

func (e *UnusableRootError) Error() string {
	return fmt.Sprintf("install state root %q is unusable: %v", e.Root, e.Err)
}

func (e *UnusableRootError) Unwrap() error { return e.Err }

// unusableRoot wraps a refusal or ENOTDIR for root; any other error is an
// I/O failure and passes through.
func unusableRoot(root string, err error) error {
	var typed *kytavilyerr.Error
	if errors.Is(err, syscall.ENOTDIR) || (errors.As(err, &typed) && typed.Code == "refusal.path-scope-conflict") {
		return &UnusableRootError{Root: root, Err: err}
	}
	return err
}

// ReceiptTargetNames lists the entries under the install state root,
// read-only; a missing root yields none. The root is checked with the same
// rule as every write (safeDir) and never read through a symlink; an
// unusable root is an *UnusableRootError.
func ReceiptTargetNames() ([]ReceiptEntry, error) {
	root, err := installStateRoot()
	if err != nil {
		return nil, unusableRoot(root, err)
	}
	if err := safeDir(root); err != nil {
		return nil, unusableRoot(root, err)
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, unusableRoot(root, listError(root, err))
	}
	var names []ReceiptEntry
	for _, e := range entries {
		names = append(names, ReceiptEntry{Name: e.Name(), Dir: e.IsDir()})
	}
	return names, nil
}

// NewTarget resolves private XDG state and rejects ambiguous destinations
// before inspection or mutation. It performs no writes.
func NewTarget(name string, components []Component) (*Target, error) {
	if !memberPath(name) || strings.Contains(name, "/") || len(components) == 0 {
		return nil, scopeError(name, "invalid target name or empty plan")
	}
	root, err := installStateRoot()
	if err != nil {
		return nil, err
	}
	t := &Target{Name: name, Components: components, Dir: filepath.Join(root, name)}
	ids := map[string]bool{}
	var destinations []string
	for _, c := range components {
		if !memberPath(c.ID) || strings.Contains(c.ID, "/") || ids[c.ID] || (c.Kind != Tree && c.Kind != Files) || !filepath.IsAbs(c.Root) || filepath.Clean(c.Root) != c.Root || c.Root == string(filepath.Separator) {
			return nil, scopeError(c.Root, "invalid component ID, kind or root")
		}
		ids[c.ID] = true
		for _, p := range c.Allowed {
			if !memberPath(p) {
				return nil, scopeError(p, "invalid allowed path")
			}
		}
		for p := range c.Output {
			if !allowed(c, p) {
				return nil, scopeError(p, "output outside declared scope")
			}
			for other := range c.Output {
				if other != p && containsPath(p, other) {
					return nil, scopeError(p, "overlapping output members: "+other)
				}
			}
		}
		if c.Kind == Tree {
			destinations = append(destinations, c.Root)
		} else {
			for _, p := range c.Allowed {
				destinations = append(destinations, filepath.Join(c.Root, filepath.FromSlash(p)))
			}
		}
	}
	for i, a := range destinations {
		if containsPath(a, t.Dir) || containsPath(t.Dir, a) {
			return nil, scopeError(a, "component overlaps private bookkeeping")
		}
		for _, b := range destinations[:i] {
			if containsPath(a, b) || containsPath(b, a) {
				return nil, scopeError(a, "duplicate or overlapping destinations: "+b)
			}
		}
	}
	return t, nil
}

func memberPath(p string) bool {
	return fs.ValidPath(p) && p != "." && !strings.Contains(p, "\\") && !strings.Contains(p, ":")
}

func allowed(c Component, p string) bool {
	return memberPath(p) && (c.Kind == Tree || slices.Contains(c.Allowed, p))
}

func containsPath(root, p string) bool {
	return root == p || strings.HasPrefix(p, root+string(filepath.Separator))
}

func scopeError(path, reason string) error {
	return kytavilyerr.New("refusal.path-scope-conflict", fmt.Sprintf("path-scope conflict at %q: %s", path, reason))
}

// safePath checks only this destination and its ancestors, never neighboring
// files. Recheck immediately before each mutation; this is not protection
// against an adversarial process swapping ancestors between syscalls.
// Destinations are built below resolved base directories (basedir), so the
// walk to "/" passes above the base and refuses any symlink below it.
func safePath(p string) error { return checkPath(p, false) }

// safeDir is safePath for a root that is a directory (a component root or
// the install state root): a symlink there gets the directory remedy, not
// the destination-file one. The checks are the same.
func safeDir(p string) error { return checkPath(p, true) }

func checkPath(p string, dir bool) error {
	// blocked is the ELOOP or EACCES met below current: the nearest
	// ancestor that lstat can read is the symlink loop or the directory
	// without search permission, and the refusal names it.
	var blocked error
	for current := p; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		// ENOTDIR means some ancestor is not a directory; keep walking so
		// the ancestor check below names it.
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EACCES) {
			blocked = err
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return err
		}
		if err == nil && blocked != nil {
			return blockedError(current, info, blocked)
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return symlinkError(current, current == p && !dir)
		}
		if err == nil && current != p && !info.IsDir() {
			return scopeError(current, "symlink or non-directory ancestor")
		}
		if filepath.Dir(current) == current {
			if blocked != nil {
				// No ancestor could be read (a relative path in a
				// working directory without search permission): refuse,
				// never pass unchecked.
				return scopeError(current, "cannot be read ("+errnoText(blocked)+")")
			}
			return nil
		}
	}
}

// errnoText is err's system error alone, without the operation and path.
func errnoText(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// symlinkError names the symlink, its target and the repair. A symlink at or
// above a base directory is resolved before this check, so one seen here is
// the destination itself, an ancestor below the base, or at or above a base
// that could not be resolved; only the last can be fixed by the environment.
func symlinkError(p string, destination bool) error {
	target, err := os.Readlink(p)
	if err != nil {
		target = "unreadable: " + err.Error()
	}
	var remedy string
	switch vars := basedir.UnresolvedBelow(p); {
	case len(vars) == 1:
		remedy = vars[0] + " could not be resolved through it: replace the symlink with a real directory, or set " + vars[0] + " to the real path"
	case len(vars) > 1:
		names := strings.Join(vars, " and ")
		remedy = names + " could not be resolved through it: replace the symlink with a real directory, or set " + names + " to their real paths"
	case destination:
		remedy = "ky-tavily does not write through symlinks: replace the symlink with a regular file or directory, or remove it"
	default:
		remedy = "symlinks below HOME and the XDG base directories are not followed: replace the symlink with a real directory"
	}
	return scopeError(p, fmt.Sprintf("symlink to %q; %s", target, remedy))
}

// blockedError refuses p, the nearest readable ancestor of a path that lstat
// failed on with err (ELOOP or EACCES): a symlink loop, or a directory
// without search permission. lstat does not follow p's child itself, so only
// a symlink p can loop, and a directory p is the one without search
// permission. Only for a symlink p does the message name a variable to set,
// like symlinkError, when a base at or below p could not be resolved through
// it: below a plain directory the base path is already real unless a symlink
// hides behind it, so setting the variable does not help.
func blockedError(p string, info fs.FileInfo, err error) error {
	if info.Mode()&os.ModeSymlink == 0 {
		return scopeError(p, "directory without search permission (permission denied); give the directory search permission")
	}
	target, rerr := os.Readlink(p)
	if rerr != nil {
		target = "unreadable: " + rerr.Error()
	}
	fact, fix := fmt.Sprintf("symlink to %q leads to a directory without search permission (permission denied)", target), "give that directory search permission"
	if errors.Is(err, syscall.ELOOP) {
		fact, fix = fmt.Sprintf("symlink to %q is a loop (too many levels of symbolic links)", target), "break the symlink loop"
	}
	switch vars := basedir.UnresolvedBelow(p); {
	case len(vars) == 1:
		fix = vars[0] + " could not be resolved through it: " + fix + ", or set " + vars[0] + " to a real path"
	case len(vars) > 1:
		names := strings.Join(vars, " and ")
		fix = names + " could not be resolved through it: " + fix + ", or set " + names + " to real paths"
	}
	return scopeError(p, fact+"; "+fix)
}

// listError is err from listing the directory p, which ky-tavily must read.
// EACCES is a path-scope refusal: checkPath names an ancestor without search
// permission (a parent at mode 0600 hides p), else p itself cannot be read
// (mode 000 or 0300). Any other error is an I/O failure and passes through.
func listError(p string, err error) error {
	if !errors.Is(err, syscall.EACCES) {
		return err
	}
	if cerr := safeDir(p); cerr != nil {
		return cerr
	}
	return scopeError(p, "directory that cannot be read (permission denied); give the directory read and search permission")
}

func fileSum(p string) (string, error) {
	if err := safePath(p); err != nil {
		return "", err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", scopeError(p, "destination is not a regular file")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return manifest.Checksum(b), nil
}

func (t *Target) desired(version string) Receipt {
	r := Receipt{Format: 1, Tool: "ky-tavily", Target: t.Name, Version: version}
	for _, c := range t.Components {
		r.Components = append(r.Components, ReceiptComponent{ID: c.ID, Kind: c.Kind, Root: c.Root, Files: manifest.ChecksumFiles(c.Output)})
	}
	return r
}

func (t *Target) validateReceipt(r Receipt) error {
	return t.joinProblems(t.receiptProblems(r))
}

// validateEvidence is validateReceipt plus the disk check of evidenceProblems.
func (t *Target) validateEvidence(r Receipt) error {
	return t.joinProblems(t.evidenceProblems(r))
}

func (t *Target) joinProblems(problems map[string]error, err error) error {
	for _, c := range t.Components {
		err = errors.Join(err, problems[c.ID])
	}
	return err
}

// receiptProblems separates globally unusable evidence from independently
// invalid components. Doctor can inspect valid siblings, but mutation still
// requires the entire receipt to validate. A nil map means no component's
// receipt can be trusted, even if JSON decoding populated some fields.
// A compiled component absent from the receipt is not a structural problem;
// evidenceProblems decides whether disk contradicts it (T45).
func (t *Target) receiptProblems(r Receipt) (map[string]error, error) {
	if r.Format != 1 || r.Tool != "ky-tavily" || r.Target != t.Name {
		return nil, errors.New("unsupported receipt format or owner")
	}
	problems := map[string]error{}
	var err error
	for _, rc := range r.Components {
		if _, ok := t.component(rc.ID); !ok {
			err = errors.Join(err, scopeError(rc.ID, "unknown receipt component"))
		}
	}
	for _, c := range t.Components {
		var rc ReceiptComponent
		count := 0
		for _, candidate := range r.Components {
			if candidate.ID == c.ID {
				rc = candidate
				count++
			}
		}
		switch {
		case count > 1:
			problems[c.ID] = scopeError(c.Root, "duplicate receipt component: "+c.ID)
		case count == 0:
			// Absent: it owns nothing, and evidenceProblems checks its destinations.
		case rc.Kind != c.Kind || rc.Root != c.Root || rc.Files == nil:
			problems[c.ID] = scopeError(rc.Root, "receipt component binding differs from compiled plan")
		default:
			for _, p := range slices.Sorted(maps.Keys(rc.Files)) {
				if !allowed(c, p) || !validSum(rc.Files[p]) {
					problems[c.ID] = errors.Join(problems[c.ID], scopeError(p, "receipt member outside declared scope or invalid checksum"))
				}
			}
		}
	}
	return problems, err
}

// evidenceProblems adds the disk check of T45 to receiptProblems. A compiled
// component absent from the receipt owns nothing, like a first install of that
// component, only while none of its destinations hold content. A release that
// adds a component therefore upgrades a receipt that predates it; content
// already there keeps the receipt invalid, as T40 has it. Only the
// pre-mutation snapshot (doctor, Begin's preflight and prepare) applies this
// check: an operation in progress writes those destinations itself, and its
// pending record, not this check, verifies them.
func (t *Target) evidenceProblems(r Receipt) (map[string]error, error) {
	problems, err := t.receiptProblems(r)
	if problems == nil {
		return nil, err
	}
	for _, c := range t.Components {
		if problems[c.ID] != nil || receiptHas(r, c.ID) {
			continue
		}
		present, perr := presentDestination(c)
		if perr != nil {
			problems[c.ID] = perr
		} else if present != "" {
			problems[c.ID] = scopeError(present, "receipt lacks component with content at its destinations: "+c.ID)
		}
	}
	return problems, err
}

// presentDestination returns a destination of c that holds content, or "" when
// none does: an absent or empty tree root, or no Allowed file-set path. Only
// declared destinations are read, never shared neighbors. An unreadable
// destination is an error, never proof of absence. A tree root is checked as a
// directory (safeDir), a file-set path as a destination file (safePath).
func presentDestination(c Component) (string, error) {
	if c.Kind == Tree {
		if err := safeDir(c.Root); err != nil {
			return "", err
		}
		info, err := os.Lstat(c.Root)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return c.Root, nil
		}
		entries, err := os.ReadDir(c.Root)
		if err != nil {
			return "", listError(c.Root, err)
		}
		if len(entries) > 0 {
			return c.Root, nil
		}
		return "", nil
	}
	for _, a := range c.Allowed {
		p := filepath.Join(c.Root, filepath.FromSlash(a))
		if err := safePath(p); err != nil {
			return "", err
		}
		_, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return p, nil
	}
	return "", nil
}

func validSum(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, ch := range s {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func (t *Target) component(id string) (Component, bool) {
	for _, c := range t.Components {
		if c.ID == id {
			return c, true
		}
	}
	return Component{}, false
}
