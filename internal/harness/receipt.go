package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

const pendingName = "pending.json"

// Inspect reads only declared/stamped file members and exclusive trees. It
// never creates state directories or locks, so doctor is read-only.
func (t *Target) Inspect() (Inspection, error) {
	r, exists, invalid, err := t.readEvidence()
	if err != nil {
		return Inspection{}, err
	}
	result := Inspection{State: Missing}
	if invalid != nil {
		result.State = Incompatible
		result.Findings = append(result.Findings, Finding{CodeIncompatible, invalid.Error()})
	}
	_, pending, err := readJSON[operation](filepath.Join(t.Dir, pendingName))
	if err != nil {
		if !decodeError(err) {
			return result, err
		}
		pending = true
	}
	if pending {
		result.Pending = true
		result.Findings = append(result.Findings, Finding{"refusal.incomplete-operation", fmt.Sprintf("%s has a pending operation at %s; inspect it, then explicitly repeat its verb with --recover", t.Name, t.Dir)})
	}
	var problems map[string]error
	if invalid != nil {
		problems, _ = t.evidenceProblems(r)
	}
	for _, c := range t.Components {
		if invalid != nil && (problems == nil || problems[c.ID] != nil) {
			// Never inspect paths from an invalid binding. Other components
			// may still have independently valid evidence worth comparing.
			result.Components = append(result.Components, ComponentState{c.ID, c.Root, Incompatible})
			result.Findings = append(result.Findings, Finding{CodeIncompatible, fmt.Sprintf("%s/%s: receipt invalid; ownership comparison unavailable at %s", t.Name, c.ID, c.Root)})
			continue
		}
		old := receiptFiles(r, c.ID)
		actual, err := componentSums(c, old)
		// A component absent from a valid receipt owns nothing yet (T45): it
		// is missing, like every component before a first install.
		receipted := exists && receiptHas(r, c.ID)
		state := Missing
		if receipted {
			state = Current
		}
		if err != nil {
			fs, ok := scopeFindings(err)
			if !ok {
				return result, err
			}
			state = Incompatible
			result.Findings = append(result.Findings, fs...)
		}
		for _, d := range manifest.Drift(actual, manifest.Stamp{Files: old}) {
			code := "advisory.modified-harness-target"
			s := Modified
			_, desired := c.Output[d.Path]
			if _, owned := old[d.Path]; !owned && actual[d.Path] != "" && (!exists || desired) {
				code, s = "advisory.unowned-harness-target", UnownedConflict
			}
			state = aggregate(state, s)
			result.Findings = append(result.Findings, Finding{code, fmt.Sprintf("%s/%s: disk versus receipt: %s %s", t.Name, c.ID, d.Reason, filepath.Join(c.Root, d.Path))})
		}
		if exists && c.Output != nil {
			for _, d := range manifest.Drift(manifest.ChecksumFiles(c.Output), manifest.Stamp{Files: old}) {
				if receipted {
					state = aggregate(state, Stale)
				}
				result.Findings = append(result.Findings, Finding{"advisory.stale-harness-artifact", fmt.Sprintf("%s/%s: desired versus receipt: %s %s", t.Name, c.ID, d.Reason, filepath.Join(c.Root, d.Path))})
			}
		}
		result.Components = append(result.Components, ComponentState{c.ID, c.Root, state})
	}
	if invalid == nil && len(result.Components) > 0 {
		result.State = result.Components[0].State
	}
	for _, c := range result.Components {
		result.State = aggregate(result.State, c.State)
	}
	return result, nil
}

// RefusedInspection is doctor's view of a target that Inspect refused with a
// path-scope conflict, for example a receipt directory without search
// permission or a symlinked receipt or pending record: the refusal is the
// target's failing finding and every component is incompatible, so doctor
// still reports the other targets. ok is false for any other error, which
// stays an I/O failure. Install and uninstall keep the refusal.
func (t *Target) RefusedInspection(err error) (Inspection, bool) {
	findings, ok := scopeFindings(err)
	if !ok {
		return Inspection{}, false
	}
	result := Inspection{State: Incompatible, Findings: findings}
	for _, c := range t.Components {
		result.Components = append(result.Components, ComponentState{c.ID, c.Root, Incompatible})
	}
	return result, true
}

func aggregate(a, b State) State {
	for _, state := range []State{Incompatible, UnownedConflict, Modified, Stale} {
		if a == state || b == state {
			return state
		}
	}
	if a != b {
		return Stale
	}
	return a
}

func receiptHas(r Receipt, id string) bool {
	return slices.ContainsFunc(r.Components, func(c ReceiptComponent) bool { return c.ID == id })
}

func receiptFiles(r Receipt, id string) map[string]string {
	for _, c := range r.Components {
		if c.ID == id {
			return c.Files
		}
	}
	return map[string]string{}
}

func componentSums(c Component, old map[string]string) (map[string]string, error) {
	if err := safeDir(c.Root); err != nil {
		return nil, err
	}
	paths := map[string]string{}
	maps.Copy(paths, old)
	for p := range c.Output {
		paths[p] = ""
	}
	if c.Kind == Tree {
		err := filepath.WalkDir(c.Root, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p == c.Root {
				return nil
			}
			if err != nil {
				return listError(p, err)
			}
			if d.IsDir() {
				return nil
			}
			if p == c.Root {
				return scopeError(p, "tree root is not a directory")
			}
			rel, err := filepath.Rel(c.Root, p)
			if err != nil {
				return err
			}
			paths[filepath.ToSlash(rel)] = ""
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	actual := map[string]string{}
	var conflicts []error
	for _, p := range slices.Sorted(maps.Keys(paths)) {
		sum, err := fileSum(filepath.Join(c.Root, filepath.FromSlash(p)))
		if err != nil {
			if _, ok := scopeFindings(err); !ok {
				return nil, err
			}
			conflicts = append(conflicts, err)
			continue
		}
		if sum != "" {
			actual[p] = sum
		}
	}
	return actual, errors.Join(conflicts...)
}

func scopeFindings(err error) ([]Finding, bool) {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var all []Finding
		for _, e := range joined.Unwrap() {
			fs, ok := scopeFindings(e)
			if !ok {
				return nil, false
			}
			all = append(all, fs...)
		}
		return all, true
	}
	var typed *kytavilyerr.Error
	if errors.As(err, &typed) && typed.Code == "refusal.path-scope-conflict" {
		return []Finding{{Code: typed.Code, Message: typed.Message}}, true
	}
	return nil, false
}

func (t *Target) readReceipt() (Receipt, bool, error, error) {
	r, exists, err := readJSON[Receipt](filepath.Join(t.Dir, manifest.StampFileName))
	if err != nil {
		if decodeError(err) {
			// A type error can leave apparently valid fields populated.
			// No component of a failed decode is ownership evidence.
			return Receipt{}, true, fmt.Errorf("incompatible receipt: %w", err), nil
		}
		return r, false, nil, err
	}
	if exists {
		return r, true, t.validateReceipt(r), nil
	}
	return r, false, nil, nil
}

// readEvidence is readReceipt for a pre-mutation snapshot: a structurally
// valid receipt must also not be contradicted by disk (T45).
func (t *Target) readEvidence() (Receipt, bool, error, error) {
	r, exists, invalid, err := t.readReceipt()
	if err == nil && exists && invalid == nil {
		invalid = t.validateEvidence(r)
	}
	return r, exists, invalid, err
}

// decodeError reports a JSON syntax or type error: the file exists but its
// content is unusable, as opposed to a path or I/O failure.
func decodeError(err error) bool {
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	return errors.As(err, &syntax) || errors.As(err, &typed)
}

func readJSON[T any](p string) (T, bool, error) {
	var value T
	if err := safePath(p); err != nil {
		return value, false, err
	}
	info, err := os.Lstat(p)
	if err == nil && !info.Mode().IsRegular() {
		return value, false, scopeError(p, "bookkeeping is not a regular file")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return value, false, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}
	err = json.Unmarshal(b, &value)
	return value, true, err
}

// atomicWrite places a regular file through a same-directory temporary. Both
// content and directory entries are synced before the operation advances.
func atomicWrite(p string, b []byte, mode fs.FileMode) (err error) {
	if err := safePath(p); err != nil {
		return err
	}
	if err := durableDirs(filepath.Dir(p)); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".ky-tavily-write-*")
	if err != nil {
		return err
	}
	defer func() {
		closeErr := f.Close()
		removeErr := os.Remove(f.Name())
		if err == nil && closeErr != nil && !errors.Is(closeErr, fs.ErrClosed) {
			err = closeErr
		}
		if err == nil && removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = removeErr
		}
	}()
	if err := f.Chmod(mode); err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := safePath(p); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), p); err != nil {
		return err
	}
	return syncDir(filepath.Dir(p))
}

func writeJSON(p string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(p, b, 0o600)
}

// durableDirs also syncs the parents of newly created directories, so a
// durable pending file cannot lose its enclosing path on a power failure.
func durableDirs(p string) error {
	var created []string
	for dir := p; ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(dir)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		created = append(created, dir)
	}
	if err := os.MkdirAll(p, 0o700); err != nil {
		return err
	}
	for _, dir := range created {
		if err := syncDir(filepath.Dir(dir)); err != nil {
			return err
		}
	}
	return nil
}

func syncDir(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	err = f.Sync()
	return errors.Join(err, f.Close())
}
