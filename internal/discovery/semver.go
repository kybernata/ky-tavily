package discovery

import (
	"strconv"
	"strings"
)

// MinPathsVersion is the first Ky module version whose binaries answer
// `paths --json` (Ky b1daf6f).
const MinPathsVersion = "v0.0.1-0.20261208190353-b1daf6fc5fd2"

type semver struct {
	core [3]uint64
	pre  []string
}

// parseSemver accepts a Go-style "vMAJOR.MINOR.PATCH[-prerelease][+build]"
// version. Build metadata is dropped, as semver precedence ignores it.
func parseSemver(v string) (semver, bool) {
	var s semver
	if !strings.HasPrefix(v, "v") {
		return s, false
	}
	v = v[1:]
	if i := strings.IndexByte(v, '+'); i >= 0 {
		if !validIdentifiers(v[i+1:], false) {
			return s, false
		}
		v = v[:i]
	}
	core, pre, hasPre := strings.Cut(v, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return s, false
	}
	for i, p := range parts {
		n, ok := numeric(p)
		if !ok {
			return s, false
		}
		s.core[i] = n
	}
	if hasPre {
		if !validIdentifiers(pre, true) {
			return s, false
		}
		s.pre = strings.Split(pre, ".")
	}
	return s, true
}

func numeric(p string) (uint64, bool) {
	if p == "" || (len(p) > 1 && p[0] == '0') {
		return 0, false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(p, 10, 64)
	return n, err == nil
}

func allDigits(p string) bool {
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return p != ""
}

func validIdentifiers(s string, prerelease bool) bool {
	if s == "" {
		return false
	}
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		for _, c := range id {
			if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '-' {
				return false
			}
		}
		if prerelease && allDigits(id) && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

// compareSemver orders by semver precedence: core, then prerelease (a version
// with a prerelease is lower than the same core without one).
func compareSemver(a, b semver) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			if a.core[i] < b.core[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		if x == y {
			continue
		}
		xn, yn := allDigits(x), allDigits(y)
		switch {
		case xn && yn:
			// Compare by length, then text: exact for arbitrarily long digits.
			if len(x) != len(y) {
				if len(x) < len(y) {
					return -1
				}
				return 1
			}
		case xn:
			return -1
		case yn:
			return 1
		}
		if x < y {
			return -1
		}
		return 1
	}
	switch {
	case len(a.pre) < len(b.pre):
		return -1
	case len(a.pre) > len(b.pre):
		return 1
	}
	return 0
}

// AtLeastMin reports whether v is a valid version at or above MinPathsVersion.
func AtLeastMin(v string) bool {
	got, ok := parseSemver(v)
	if !ok {
		return false
	}
	floor, _ := parseSemver(MinPathsVersion)
	return compareSemver(got, floor) >= 0
}
