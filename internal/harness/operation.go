package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"syscall"

	"github.com/kybernata/ky-tavily/internal/kytavilyerr"
	"github.com/kybernata/ky-tavily/internal/manifest"
)

type memberChange struct {
	Component string `json:"component"`
	Path      string `json:"path"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

type operation struct {
	Format  int            `json:"format"`
	Verb    string         `json:"verb"`
	Old     *Receipt       `json:"old"`
	New     *Receipt       `json:"new"`
	Members []memberChange `json:"members"`
}

// Session holds the same-target process lock across inspection, policy and
// execution. Distinct tools/targets have distinct locks, even in shared roots.
type Session struct {
	Target *Target
	lock   *os.File
	op     *operation
}

// Begin serializes mutations with a nonblocking kernel lock. The persistent
// lock file is not an operation marker and survives normal/crashed processes.
func (t *Target) Begin() (*Session, error) {
	p := filepath.Join(t.Dir, "lock")
	if err := safePath(p); err != nil {
		return nil, err
	}
	info, err := os.Lstat(p)
	if err == nil && !info.Mode().IsRegular() {
		return nil, scopeError(p, "lock is not a regular file")
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := t.preflight(); err != nil {
		return nil, err
	}
	if err := durableDirs(t.Dir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		closeErr := f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, kytavilyerr.New("refusal.target-busy", fmt.Sprintf("%s is already being mutated; retry after the other invocation finishes", t.Name))
		}
		return nil, errors.Join(err, closeErr)
	}
	return &Session{Target: t, lock: f}, nil
}

// preflight repeats, read-only, the path checks Session.Inspect makes, so a
// path-scope refusal leaves no state directory or lock behind. It returns only
// the path-scope refusal that locked inspection would return first (receipt,
// pending record, then components in plan order); any other outcome is left to
// that inspection, which still runs every check. It is an early exit, not a
// security boundary.
func (t *Target) preflight() error {
	// readEvidence, as inspection and prepare read it: a receipt that lacks a
	// component with content at its destinations is incompatible (T45), so
	// none of its path checks may refuse here first.
	r, _, invalid, err := t.readEvidence()
	if err != nil {
		return scopeOnly(err)
	}
	// An undecodable pending record is pending work, not an error, to inspection.
	if _, _, err := readJSON[operation](filepath.Join(t.Dir, pendingName)); err != nil && !decodeError(err) {
		return scopeOnly(err)
	}
	if invalid != nil {
		return nil // Inspection refuses an invalid receipt as incompatible.
	}
	var first error
	for _, c := range t.Components {
		if _, err := componentSums(c, receiptFiles(r, c.ID)); err != nil {
			if scopeOnly(err) == nil {
				return nil // Inspection returns this error before any conflict.
			}
			if first == nil {
				first = err
			}
		}
	}
	return first
}

// scopeOnly passes a path-scope refusal through and drops any other error.
func scopeOnly(err error) error {
	if _, ok := scopeFindings(err); ok {
		return err
	}
	return nil
}

// Close releases the kernel lock; the lock inode must never be unlinked.
func (s *Session) Close() error { return s.lock.Close() }

// Inspect captures the pre-mutation snapshot before the verb makes its policy
// decision. Apply rechecks it, rather than accepting an intervening edit as a
// newly authorized overwrite. Pending recovery uses its durable snapshot.
func (s *Session) Inspect(uninstall bool) (Inspection, error) {
	op, prepareErr := s.Target.prepare("", uninstall)
	inspection, err := s.Target.Inspect()
	if err != nil {
		return inspection, err
	}
	if prepareErr != nil && !slices.ContainsFunc(inspection.Findings, func(f Finding) bool { return f.Code == CodeIncompatible }) {
		return inspection, prepareErr
	}
	if prepareErr == nil {
		s.op = &op
	}
	return inspection, nil
}

// Apply executes a plan after its verb has accepted the inspection. uninstall
// selects removal without rendering output. recoverOperation explicitly resumes only
// the recorded verb/content, never a newly inferred operation. No force policy
// is hidden here: the caller decides which inspection states it accepts.
func (s *Session) Apply(version string, uninstall, recoverOperation bool) error {
	t := s.Target
	p := filepath.Join(t.Dir, pendingName)
	op, exists, err := readJSON[operation](p)
	if err != nil {
		return incomplete(p, err)
	}
	verb := "install"
	if uninstall {
		verb = "uninstall"
	}
	if exists {
		if !recoverOperation {
			return incomplete(p, errors.New("repeat the recorded verb with --recover after inspection"))
		}
		if op.Verb != verb {
			return incomplete(p, fmt.Errorf("pending %s must be recovered with that verb", op.Verb))
		}
	} else {
		if recoverOperation {
			return kytavilyerr.New("refusal.no-pending-operation", fmt.Sprintf("no pending operation at %s; --recover cannot begin a new %s; omit --recover to request a normal operation", p, verb))
		}
		if s.op == nil || s.op.Verb != verb {
			return errors.New("operation requires a locked inspection first")
		}
		op = *s.op
		if op.New != nil {
			op.New.Version = version
		}
	}
	if err := t.validateOperation(op); err != nil {
		return incomplete(p, err)
	}
	// Validate every affected file before writing, including unchanged members.
	if err := t.checkOperation(op, exists); err != nil {
		return incomplete(p, err)
	}
	if !exists {
		if err := writeJSON(p, op); err != nil {
			return incomplete(p, err)
		}
	}
	if err := t.execute(op); err != nil {
		return incomplete(p, err)
	}
	if err := os.Remove(p); err != nil {
		return incomplete(p, err)
	}
	return syncDir(t.Dir)
}

func incomplete(p string, err error) error {
	return kytavilyerr.New("refusal.incomplete-operation", fmt.Sprintf("incomplete operation at %s: %v; inspect with doctor and explicitly recover the recorded verb with --recover; reconcile intervening edits manually", p, err))
}

func (t *Target) prepare(version string, uninstall bool) (operation, error) {
	r, exists, invalid, err := t.readEvidence()
	if err != nil {
		return operation{}, err
	}
	if invalid != nil {
		return operation{}, invalid
	}
	op := operation{Format: 1, Verb: "install"}
	if exists {
		op.Old = &r
	}
	if uninstall {
		op.Verb = "uninstall"
	} else {
		next := t.desired(version)
		op.New = &next
	}
	for _, c := range t.Components {
		actual, err := componentSums(c, receiptFiles(r, c.ID))
		if err != nil {
			return op, err
		}
		after := map[string]string{}
		if op.New != nil {
			after = receiptFiles(*op.New, c.ID)
		}
		paths := maps.Clone(actual)
		maps.Copy(paths, receiptFiles(r, c.ID))
		maps.Copy(paths, after)
		for _, p := range slices.Sorted(maps.Keys(paths)) {
			op.Members = append(op.Members, memberChange{c.ID, p, actual[p], after[p]})
		}
	}
	// New names are installed before old names are retired. This deliberately
	// permits temporary overlap, not an atomic consumer configuration switch.
	slices.SortStableFunc(op.Members, func(a, b memberChange) int {
		if (a.After == "") == (b.After == "") {
			return 0
		}
		if a.After == "" {
			return 1
		}
		return -1
	})
	return op, nil
}

func (t *Target) validateOperation(op operation) error {
	if op.Format != 1 || (op.Verb != "install" && op.Verb != "uninstall") || (op.Verb == "install") != (op.New != nil) || op.Verb == "uninstall" && op.Old == nil {
		return errors.New("invalid pending operation format or verb")
	}
	for _, r := range []*Receipt{op.Old, op.New} {
		if r != nil {
			if err := t.validateReceipt(*r); err != nil {
				return err
			}
		}
	}
	if op.New != nil && !sameContent(*op.New, t.desired(op.New.Version)) {
		return errors.New("pending output differs from this binary; use the binary/inputs that began the operation")
	}
	seen := map[string]bool{}
	for _, m := range op.Members {
		c, ok := t.component(m.Component)
		key := m.Component + "/" + m.Path
		if !ok || !allowed(c, m.Path) || seen[key] || m.Before != "" && !validSum(m.Before) || m.After != "" && !validSum(m.After) {
			return scopeError(m.Path, "invalid or duplicate pending member")
		}
		seen[key] = true
		after, old := "", ""
		if op.New != nil {
			after = receiptFiles(*op.New, c.ID)[m.Path]
		}
		if op.Old != nil {
			old = receiptFiles(*op.Old, c.ID)[m.Path]
		}
		if m.After != after || c.Kind == Files && old == "" && after == "" {
			return scopeError(m.Path, "pending record cannot authorize an unreceipted retirement")
		}
	}
	for _, r := range []*Receipt{op.Old, op.New} {
		if r != nil {
			for _, c := range r.Components {
				for p := range c.Files {
					if !seen[c.ID+"/"+p] {
						return scopeError(p, "pending operation omitted a receipt member")
					}
				}
			}
		}
	}
	return nil
}

func sameContent(a, b Receipt) bool {
	a.Version, b.Version = "", ""
	return reflect.DeepEqual(a, b)
}

func (t *Target) checkOperation(op operation, recovering bool) error {
	r, exists, invalid, err := t.readReceipt()
	if err != nil {
		return err
	}
	if invalid != nil {
		return invalid
	}
	match := func(want *Receipt) bool { return exists == (want != nil) && (want == nil || sameContent(r, *want)) }
	if !match(op.Old) && (!recovering || !match(op.New)) {
		return errors.New("receipt changed since operation preparation")
	}
	seen := map[string]bool{}
	for _, m := range op.Members {
		c, _ := t.component(m.Component)
		p := filepath.Join(c.Root, filepath.FromSlash(m.Path))
		actual, err := fileSum(p)
		if err != nil {
			return err
		}
		if actual != m.Before && (!recovering || actual != m.After) {
			return fmt.Errorf("%s changed since preparation (neither recorded old nor new content)", p)
		}
		seen[c.ID+"/"+m.Path] = true
	}
	for _, c := range t.Components {
		if c.Kind == Tree {
			actual, err := componentSums(c, nil)
			if err != nil {
				return err
			}
			for p := range actual {
				if !seen[c.ID+"/"+p] {
					return fmt.Errorf("%s appeared since preparation", filepath.Join(c.Root, p))
				}
			}
		}
	}
	return nil
}

func (t *Target) execute(op operation) error {
	for _, m := range op.Members {
		c, _ := t.component(m.Component)
		p := filepath.Join(c.Root, filepath.FromSlash(m.Path))
		sum, err := fileSum(p)
		if err != nil {
			return err
		}
		if sum == m.After {
			continue // An unchanged member, or an already completed recovery step.
		}
		if sum != m.Before {
			return fmt.Errorf("%s changed before mutation", p)
		}
		if m.After != "" {
			if err := atomicWrite(p, c.Output[m.Path], 0o644); err != nil {
				return fmt.Errorf("writing %s: %w", p, err)
			}
		} else if err := removeFile(p); err != nil {
			return err
		}
	}
	// Verify the full boundary again before committing ownership. An external
	// writer must not be silently certified by the new receipt.
	if err := t.checkOperation(op, true); err != nil {
		return err
	}
	for _, m := range op.Members {
		c, _ := t.component(m.Component)
		p := filepath.Join(c.Root, filepath.FromSlash(m.Path))
		sum, err := fileSum(p)
		if err != nil {
			return err
		}
		if sum != m.After {
			return fmt.Errorf("%s changed before receipt commit", p)
		}
	}
	if op.New != nil {
		committed, exists, invalid, err := t.readReceipt()
		if err != nil {
			return err
		}
		if invalid != nil {
			return invalid
		}
		if !exists || !sameContent(committed, *op.New) {
			if err := writeJSON(filepath.Join(t.Dir, manifest.StampFileName), op.New); err != nil {
				return err
			}
		}
	} else {
		if err := removeFile(filepath.Join(t.Dir, manifest.StampFileName)); err != nil {
			return err
		}
		for _, c := range t.Components {
			if c.Kind == Tree {
				// Remove only empty owned directories, never RemoveAll: a late
				// external addition remains visible rather than being swept away.
				for _, m := range op.Members {
					if m.Component == c.ID {
						for dir := filepath.Dir(filepath.Join(c.Root, m.Path)); containsPath(c.Root, dir); dir = filepath.Dir(dir) {
							if err := os.Remove(dir); err != nil {
								break
							}
						}
					}
				}
			}
		}
	}
	return nil
}

func removeFile(p string) error {
	if err := safePath(p); err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing %s: %w", p, err)
	}
	return syncDir(filepath.Dir(p))
}
