package conventional

import (
	"regexp"
	"strings"
	"testing"

	"github.com/OpScaleHub/versify/internal/commit"
	"github.com/OpScaleHub/versify/internal/semver"
)

func TestAnalyzeCommits_SpecialCharsAndEmojis(t *testing.T) {
	tests := []struct {
		name    string
		commits []commit.Commit
		want    semver.Bump
	}{
		{"feat simple", []commit.Commit{{Subject: "feat: add new feature"}}, semver.BumpMinor},
		{"fix simple", []commit.Commit{{Subject: "fix: fix a bug"}}, semver.BumpPatch},
		{"chore only", []commit.Commit{{Subject: "chore: housekeeping"}}, semver.BumpNone},
		{"breaking in body", []commit.Commit{{Subject: "chore: update", Body: "BREAKING CHANGE: alters API"}}, semver.BumpMajor},
		{"feat with emoji", []commit.Commit{{Subject: "feat: add ✨ new feature"}}, semver.BumpMinor},
		{"emoji-prefixed feat", []commit.Commit{{Subject: "✨ feat(ci): add GitHub Action entrypoint"}}, semver.BumpMinor},
		{"emoji-prefixed breaking", []commit.Commit{{Subject: "💥 feat(api)!: drop v1"}}, semver.BumpMajor},
		{"fix with emoji and special chars", []commit.Commit{{Subject: "fix(parser): handle 🐛 & ☠️"}}, semver.BumpPatch},
		{"exclamation breaking", []commit.Commit{{Subject: "feat!: big change that breaks things"}}, semver.BumpMajor},
		{"scoped exclamation breaking", []commit.Commit{{Subject: "feat(api)!: drop v1 endpoints"}}, semver.BumpMajor},
		{"lowercase breaking change", []commit.Commit{{Subject: "refactor: reshape", Body: "breaking change: lower-case marker"}}, semver.BumpMajor},
		{"breaking-change hyphen", []commit.Commit{{Subject: "refactor: reshape", Body: "BREAKING-CHANGE: renamed flag"}}, semver.BumpMajor},
		{"highest bump wins", []commit.Commit{
			{Subject: "fix: bug"},
			{Subject: "feat: feature"},
			{Subject: "docs: mention BREAKING CHANGE policy"},
		}, semver.BumpMinor},
		{"breaking footer token required", []commit.Commit{
			{Subject: "docs: explain BREAKING CHANGE policy"},
			{Subject: "chore: update BREAKING CHANGE guidelines"},
		}, semver.BumpNone},
		{"merge commit ignored", []commit.Commit{
			{Subject: "Merge pull request #8 from OpScaleHub/feature"},
			{Subject: "feat: real feature"},
		}, semver.BumpMinor},
		{"empty", nil, semver.BumpNone},
	}

	cfg := DefaultConfig()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, parsed := Analyze(tt.commits, cfg)
			if got != tt.want {
				t.Fatalf("Analyze() = %v, want %v for commits: %#v", got, tt.want, tt.commits)
			}
			for _, p := range parsed {
				if p.Ignored {
					t.Errorf("unexpected ignored commit in parsed output: %#v", p)
				}
			}
		})
	}
}

func TestConfigurableTypesAndIgnores(t *testing.T) {
	cfg := DefaultConfig()
	bump, err := semver.ParseBump("patch")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Types["perf"] = bump
	cfg.Ignore = append(cfg.Ignore, mustRegex("^chore\\(release\\)"))

	got, parsed := Analyze([]commit.Commit{
		{Subject: "perf(parser): faster lookup"},
		{Subject: "chore(release): bump files"},
	}, cfg)
	if got != semver.BumpPatch {
		t.Errorf("got bump %v, want patch", got)
	}
	if len(parsed) != 1 || parsed[0].Type != "perf" {
		t.Errorf("parsed = %#v, want only the perf commit", parsed)
	}
}

func TestReleaseNotes(t *testing.T) {
	commits := []commit.Commit{
		{Hash: "abcdef1234567890", Subject: "feat(ui): add dark mode"},
		{Hash: "1234567890abcdef", Subject: "fix: prevent crash"},
		{Hash: "fedcba0987654321", Subject: "refactor(core)!: remove legacy API"},
		{Hash: "0987654321fedcba", Subject: "docs: update README"},
		{Hash: "aaaaaaa000000000", Subject: "Merge pull request #1 from foo/bar"},
	}
	_, parsed := Analyze(commits, DefaultConfig())
	notes := ReleaseNotes(parsed)
	for _, want := range []string{
		"### Breaking Changes", "**BREAKING** refactor(core)!: remove legacy API (fedcba0)",
		"### Features", "- feat(ui): add dark mode (abcdef1)",
		"### Bug Fixes", "- fix: prevent crash (1234567)",
		"### Other Changes", "- docs: update README (0987654)",
	} {
		if !contains(notes, want) {
			t.Errorf("release notes missing %q:\n%s", want, notes)
		}
	}
	if contains(notes, "Merge pull request") {
		t.Errorf("release notes should exclude ignored merge commits:\n%s", notes)
	}
	if ReleaseNotes(nil) != "" {
		t.Error("ReleaseNotes(nil) should be empty")
	}
}

func mustRegex(s string) *regexp.Regexp {
	return regexp.MustCompile(s)
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}
