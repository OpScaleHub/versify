// Package conventional parses Conventional Commits and determines the SemVer
// bump required by a set of commits.
package conventional

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/OpScaleHub/versify/internal/commit"
	"github.com/OpScaleHub/versify/internal/semver"
)

var (
	// An optional leading emoji/symbol is tolerated to stay compatible with
	// commit styles like "✨ feat(ci): ...".
	subjectRegex        = regexp.MustCompile(`^(?:[^\p{L}\p{N}_\s]+\s*)?([a-zA-Z][a-zA-Z0-9_-]*)(?:\(([^)]+)\))?(!)?:\s*(.+)$`)
	breakingFooterRegex = regexp.MustCompile(`(?im)^\s*BREAKING[ -]CHANGE\s*[:#]`)
)

// Config controls which commit types cause bumps and which commits are ignored.
type Config struct {
	// Types maps a conventional commit type to the bump it causes.
	// Types absent from the map do not cause a bump.
	Types map[string]semver.Bump
	// Ignore contains regular expressions; a commit whose message matches any
	// of them is excluded from both bump analysis and release notes.
	Ignore []*regexp.Regexp
}

// DefaultConfig returns the zero-configuration defaults: feat -> minor,
// fix -> patch, all other conventional types -> none, and merge commits ignored
// (their underlying commits are analyzed individually).
func DefaultConfig() Config {
	return Config{
		Types: map[string]semver.Bump{
			"feat":     semver.BumpMinor,
			"fix":      semver.BumpPatch,
			"chore":    semver.BumpNone,
			"docs":     semver.BumpNone,
			"style":    semver.BumpNone,
			"refactor": semver.BumpNone,
			"perf":     semver.BumpNone,
			"test":     semver.BumpNone,
			"build":    semver.BumpNone,
			"ci":       semver.BumpNone,
			"revert":   semver.BumpNone,
		},
		Ignore: []*regexp.Regexp{
			regexp.MustCompile(`(?i)^Merge (pull request|branch|remote-tracking branch)`),
		},
	}
}

// Parsed is the analysis result for a single commit.
type Parsed struct {
	Hash         string `json:"hash,omitempty"`
	Subject      string `json:"subject"`
	Type         string `json:"type,omitempty"`
	Scope        string `json:"scope,omitempty"`
	Description  string `json:"description,omitempty"`
	Breaking     bool   `json:"breaking"`
	Conventional bool   `json:"conventional"`
	Bump         string `json:"bump"`
	Ignored      bool   `json:"ignored"`
}

// Parse analyzes a single commit according to cfg.
func Parse(c commit.Commit, cfg Config) Parsed {
	p := Parsed{
		Hash:    c.Hash,
		Subject: c.Subject,
		Bump:    semver.BumpNone.String(),
	}
	message := c.Message()
	for _, re := range cfg.Ignore {
		if re.MatchString(message) {
			p.Ignored = true
			return p
		}
	}

	p.Breaking = breakingFooterRegex.MatchString(message)
	match := subjectRegex.FindStringSubmatch(strings.TrimSpace(c.Subject))
	if len(match) > 0 {
		p.Conventional = true
		p.Type = match[1]
		p.Scope = match[2]
		if match[3] == "!" {
			p.Breaking = true
		}
		p.Description = strings.TrimSpace(match[4])
	}

	bump := semver.BumpNone
	if p.Breaking {
		bump = semver.BumpMajor
	} else if p.Conventional {
		if configured, ok := cfg.Types[p.Type]; ok {
			bump = configured
		}
	}
	p.Bump = bump.String()
	return p
}

// Analyze parses all commits and returns the highest required bump along with
// the parsed details of every non-ignored commit.
func Analyze(commits []commit.Commit, cfg Config) (semver.Bump, []Parsed) {
	required := semver.BumpNone
	var parsed []Parsed
	for _, c := range commits {
		p := Parse(c, cfg)
		if p.Ignored {
			continue
		}
		parsed = append(parsed, p)
		bump, err := semver.ParseBump(p.Bump)
		if err == nil && bump > required {
			required = bump
		}
	}
	return required, parsed
}

// ReleaseNotes renders a grouped Markdown changelog for the parsed commits.
// It returns an empty string when there are no commits to report.
func ReleaseNotes(parsed []Parsed) string {
	if len(parsed) == 0 {
		return ""
	}

	var breaking, features, fixes, other []Parsed
	for _, p := range parsed {
		switch {
		case p.Breaking:
			breaking = append(breaking, p)
		case p.Type == "feat":
			features = append(features, p)
		case p.Type == "fix":
			fixes = append(fixes, p)
		default:
			other = append(other, p)
		}
	}

	var b strings.Builder
	writeSection(&b, "Breaking Changes", breaking, true)
	writeSection(&b, "Features", features, false)
	writeSection(&b, "Bug Fixes", fixes, false)
	writeSection(&b, "Other Changes", other, false)
	return strings.TrimSpace(b.String())
}

func writeSection(b *strings.Builder, title string, items []Parsed, markBreaking bool) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "### %s\n", title)
	for _, p := range items {
		line := p.Subject
		if !strings.Contains(strings.ToLower(line), "breaking change") && (p.Breaking || markBreaking) {
			line = "**BREAKING** " + line
		}
		if p.Hash != "" {
			line += fmt.Sprintf(" (%s)", shortHash(p.Hash))
		}
		fmt.Fprintf(b, "- %s\n", line)
	}
	b.WriteString("\n")
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
