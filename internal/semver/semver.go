// Package semver implements strict Semantic Versioning 2.0.0 parsing,
// ordering and bumping without external dependencies.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version represents a Semantic Version 2.0.0 version (without a tag prefix).
type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Build      string
}

// Parse parses a strict X.Y.Z[-prerelease][+build] version string.
// A leading "v" or other prefix is not accepted; callers strip their prefix first.
func Parse(s string) (Version, error) {
	var v Version
	s = strings.TrimSpace(s)
	if s == "" {
		return v, fmt.Errorf("empty version")
	}

	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		v.Build = s[idx+1:]
		s = s[:idx]
		if !validDotIdentifiers(v.Build, false) {
			return Version{}, fmt.Errorf("invalid build metadata in %q", v.Build)
		}
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		v.Prerelease = s[idx+1:]
		s = s[:idx]
		if !validDotIdentifiers(v.Prerelease, true) {
			return Version{}, fmt.Errorf("invalid prerelease in %q", v.Prerelease)
		}
	}

	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("invalid SemVer version %q: expected MAJOR.MINOR.PATCH", s)
	}

	var err error
	v.Major, err = parseNumeric(parts[0])
	if err != nil {
		return Version{}, fmt.Errorf("invalid major version in %q: %w", s, err)
	}
	v.Minor, err = parseNumeric(parts[1])
	if err != nil {
		return Version{}, fmt.Errorf("invalid minor version in %q: %w", s, err)
	}
	v.Patch, err = parseNumeric(parts[2])
	if err != nil {
		return Version{}, fmt.Errorf("invalid patch version in %q: %w", s, err)
	}
	return v, nil
}

// MustParse is like Parse but panics on invalid input. Intended for tests and
// constant defaults.
func MustParse(s string) Version {
	v, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return v
}

// Core returns MAJOR.MINOR.PATCH without prerelease or build metadata.
func (v Version) Core() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// String returns the full SemVer string including prerelease and build metadata.
func (v Version) String() string {
	s := v.Core()
	if v.Prerelease != "" {
		s += "-" + v.Prerelease
	}
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}

// IsRelease reports whether the version is a stable release (no prerelease).
func (v Version) IsRelease() bool {
	return v.Prerelease == ""
}

// Compare returns -1, 0 or 1 according to SemVer 2.0.0 precedence.
// Build metadata is ignored, as required by the specification.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	if a.Prerelease == b.Prerelease {
		return 0
	}
	if a.Prerelease == "" {
		return 1
	}
	if b.Prerelease == "" {
		return -1
	}

	aParts := strings.Split(a.Prerelease, ".")
	bParts := strings.Split(b.Prerelease, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		if aParts[i] == bParts[i] {
			continue
		}
		aNum, aErr := strconv.Atoi(aParts[i])
		bNum, bErr := strconv.Atoi(bParts[i])
		switch {
		case aErr == nil && bErr == nil:
			return cmpInt(aNum, bNum)
		case aErr == nil:
			return -1 // numeric identifiers have lower precedence
		case bErr == nil:
			return 1
		default:
			if aParts[i] < bParts[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(aParts), len(bParts))
}

// Bump represents the type of version increment required by commits.
type Bump int

const (
	BumpNone Bump = iota
	BumpPatch
	BumpMinor
	BumpMajor
)

// String returns the lowercase name of the bump.
func (b Bump) String() string {
	switch b {
	case BumpNone:
		return "none"
	case BumpPatch:
		return "patch"
	case BumpMinor:
		return "minor"
	case BumpMajor:
		return "major"
	default:
		return "unknown"
	}
}

// ParseBump converts a bump name ("none", "patch", "minor", "major") to a Bump.
func ParseBump(s string) (Bump, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return BumpNone, nil
	case "patch":
		return BumpPatch, nil
	case "minor":
		return BumpMinor, nil
	case "major":
		return BumpMajor, nil
	default:
		return BumpNone, fmt.Errorf("invalid bump %q (expected none, patch, minor or major)", s)
	}
}

// Apply returns a new version with the given bump applied. Prerelease and build
// metadata are cleared so the bumped version starts clean; callers can set them
// afterwards.
func (v Version) Apply(b Bump) Version {
	v.Prerelease = ""
	v.Build = ""
	switch b {
	case BumpMajor:
		v.Major++
		v.Minor = 0
		v.Patch = 0
	case BumpMinor:
		v.Minor++
		v.Patch = 0
	case BumpPatch:
		v.Patch++
	}
	return v
}

// ValidPrerelease reports whether s is a valid dot-separated SemVer prerelease
// identifier string.
func ValidPrerelease(s string) bool {
	return validDotIdentifiers(s, true)
}

// ValidBuild reports whether s is a valid dot-separated SemVer build metadata
// string.
func ValidBuild(s string) bool {
	return validDotIdentifiers(s, false)
}

func validDotIdentifiers(s string, numericNoLeadingZero bool) bool {
	if s == "" {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			isDigit := c >= '0' && c <= '9'
			isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
			if !isDigit && !isLetter && c != '-' {
				return false
			}
		}
		if numericNoLeadingZero && isAllDigits(part) && len(part) > 1 && part[0] == '0' {
			return false
		}
	}
	return true
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseNumeric(s string) (int, error) {
	if s == "" || !isAllDigits(s) || (len(s) > 1 && s[0] == '0') {
		return 0, fmt.Errorf("not a non-negative integer without leading zeros")
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
