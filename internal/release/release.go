// Package release orchestrates version calculation from Git history and
// Conventional Commits.
package release

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/OpScaleHub/versify/internal/config"
	"github.com/OpScaleHub/versify/internal/conventional"
	"github.com/OpScaleHub/versify/internal/git"
	"github.com/OpScaleHub/versify/internal/semver"
)

// Options holds runtime settings that are not part of the config file.
type Options struct {
	Dir      string
	Baseline string
	Verbose  bool
	Stderr   io.Writer
}

// Result is the machine-readable outcome of a version calculation.
type Result struct {
	PreviousTag     string                `json:"previous_tag"`
	PreviousVersion string                `json:"previous_version"`
	NewVersion      string                `json:"new_version"`
	Bump            string                `json:"bump"`
	ShouldBump      bool                  `json:"should_bump"`
	ReleaseNotes    string                `json:"release_notes"`
	Commits         []conventional.Parsed `json:"commits"`
}

// Compute determines the next version for the repository in opts.Dir.
func Compute(cfg config.Config, opts Options) (Result, error) {
	result := Result{Commits: []conventional.Parsed{}}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	if err := cfg.Validate(); err != nil {
		return result, err
	}
	r := &git.CLI{Dir: opts.Dir}
	if err := git.CheckRepo(r); err != nil {
		return result, err
	}

	fmt.Fprintln(stderr, "--- SemVer Version Bumper (Conventional Commits) ---")

	baseVersion, previousTag, sinceRef, err := resolveBaseline(r, cfg, opts.Baseline)
	if err != nil {
		return result, err
	}
	result.PreviousTag = previousTag
	result.PreviousVersion = cfg.Prefix + baseVersion.Core()
	if previousTag == "" {
		fmt.Fprintf(stderr, "No SemVer tags with prefix '%s' found. Starting from %s%s.\n", cfg.Prefix, cfg.Prefix, baseVersion.Core())
	} else {
		fmt.Fprintf(stderr, "Last released version: %s%s\n", cfg.Prefix, baseVersion.Core())
	}

	commits, err := git.CommitsSince(r, sinceRef, cfg.Path)
	if err != nil {
		return result, err
	}
	if sinceRef == "" {
		fmt.Fprintln(stderr, "Analyzing all commits (no previous tag found).")
	} else {
		fmt.Fprintf(stderr, "Analyzing commits since %s...\n", sinceRef)
	}
	if opts.Verbose {
		for _, c := range commits {
			fmt.Fprintf(stderr, "  %s %s\n", shortHash(c.Hash), c.Subject)
		}
	}

	convCfg := conventional.Config{Types: cfg.Types, Ignore: cfg.Ignore}
	bump, parsed := conventional.Analyze(commits, convCfg)
	result.Bump = bump.String()
	if parsed == nil {
		parsed = []conventional.Parsed{}
	}
	result.Commits = parsed
	if opts.Verbose {
		for _, p := range parsed {
			if p.Ignored {
				continue
			}
			fmt.Fprintf(stderr, "    -> type=%q breaking=%t bump=%s\n", p.Type, p.Breaking, p.Bump)
		}
	}

	newVersion := baseVersion.Apply(bump)
	suffix := ""
	if cfg.AddSuffix {
		switch cfg.SuffixFormat {
		case "datetime":
			suffix = time.Now().UTC().Format("20060102150405")
		default:
			suffix, err = git.ShortHash(r)
			if err != nil {
				return result, err
			}
		}
		if !semver.ValidPrerelease(suffix) {
			return result, fmt.Errorf("invalid suffix %q", suffix)
		}
	}
	prerelease := cfg.Prerelease
	if suffix != "" {
		if prerelease != "" {
			prerelease += "." + suffix
		} else {
			prerelease = suffix
		}
	}
	newVersion.Prerelease = prerelease
	newVersion.Build = cfg.BuildMetadata
	if !semver.ValidPrerelease(newVersion.Prerelease) && newVersion.Prerelease != "" {
		return result, fmt.Errorf("invalid prerelease %q", newVersion.Prerelease)
	}
	if !semver.ValidBuild(newVersion.Build) && newVersion.Build != "" {
		return result, fmt.Errorf("invalid build metadata %q", newVersion.Build)
	}

	versionString := cfg.Prefix + newVersion.String()
	result.NewVersion = versionString
	result.ReleaseNotes = conventional.ReleaseNotes(parsed)

	switch bump {
	case semver.BumpMajor:
		fmt.Fprintln(stderr, "\nDetermined BUMP: MAJOR (Found BREAKING CHANGE or ! commit)")
	case semver.BumpMinor:
		fmt.Fprintln(stderr, "\nDetermined BUMP: MINOR (Found 'feat:' commit)")
	case semver.BumpPatch:
		fmt.Fprintln(stderr, "\nDetermined BUMP: PATCH (Found 'fix:' commit)")
	case semver.BumpNone:
		fmt.Fprintln(stderr, "\nDetermined BUMP: NONE")
	}
	if suffix != "" {
		fmt.Fprintln(stderr, "Suffix added.")
	}

	shouldBump := len(commits) > 0 && versionString != previousTag &&
		(bump != semver.BumpNone || newVersion.Prerelease != "" || newVersion.Build != "")
	if shouldBump {
		tagExists, err := git.TagExists(r, versionString)
		if err != nil {
			return result, err
		}
		shouldBump = !tagExists
	}
	result.ShouldBump = shouldBump
	if !shouldBump {
		fmt.Fprintln(stderr, "No change detected.")
	}
	return result, nil
}

// resolveBaseline finds the starting version, the previous release tag (empty
// when none), and the Git ref to read commits from.
func resolveBaseline(r git.Runner, cfg config.Config, baseline string) (semver.Version, string, string, error) {
	if baseline == "" {
		tags, err := git.ReleaseTags(r, cfg.Prefix, "HEAD")
		if err != nil {
			return semver.Version{}, "", "", err
		}
		if len(tags) > 0 {
			return tags[0].Version, tags[0].Name, tags[0].Name, nil
		}
		v, err := semver.Parse(cfg.InitialVersion)
		return v, "", "", err
	}

	// A baseline may be a SemVer (with or without the prefix) or any Git ref.
	candidate := strings.TrimPrefix(strings.TrimSpace(baseline), cfg.Prefix)
	v, parseErr := semver.Parse(candidate)
	if parseErr == nil {
		tagName := cfg.Prefix + v.String()
		ref, err := git.ResolveRef(r, baseline)
		if err != nil {
			return semver.Version{}, "", "", err
		}
		if ref == "" {
			ref, err = git.ResolveRef(r, tagName)
			if err != nil {
				return semver.Version{}, "", "", err
			}
		}
		if ref == "" {
			ref, err = git.ResolveRef(r, v.Core())
			if err != nil {
				return semver.Version{}, "", "", err
			}
		}
		if ref == "" {
			return semver.Version{}, "", "", fmt.Errorf("baseline %q does not resolve to a commit or tag", baseline)
		}
		return v, "", ref, nil
	}

	ref, err := git.ResolveRef(r, baseline)
	if err != nil {
		return semver.Version{}, "", "", err
	}
	if ref == "" {
		return semver.Version{}, "", "", fmt.Errorf("invalid baseline %q: not a SemVer version or Git ref", baseline)
	}
	tags, err := git.ReleaseTags(r, cfg.Prefix, ref)
	if err != nil {
		return semver.Version{}, "", "", err
	}
	if len(tags) > 0 {
		return tags[0].Version, "", ref, nil
	}
	v, err = semver.Parse(cfg.InitialVersion)
	return v, "", ref, err
}

// WriteGitHubOutput appends the result as GitHub Actions step outputs. Values
// containing newlines are written using heredoc delimiters as required by
// GITHUB_OUTPUT.
func WriteGitHubOutput(result Result, path string) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open GITHUB_OUTPUT %s: %w", path, err)
	}
	defer f.Close()

	values := []struct{ key, value string }{
		{"new_version", result.NewVersion},
		{"should_bump", fmt.Sprintf("%t", result.ShouldBump)},
		{"bump", result.Bump},
		{"current_version", result.PreviousVersion},
		{"previous_version", result.PreviousTag},
		{"release_notes", result.ReleaseNotes},
	}
	for _, v := range values {
		if err := writeOutput(f, v.key, v.value); err != nil {
			return err
		}
	}
	return nil
}

func writeOutput(w io.Writer, key, value string) error {
	if strings.ContainsAny(value, "\r\n") {
		delim := "VERSIFY_EOF"
		for i := 1; strings.Contains(value, delim); i++ {
			delim = fmt.Sprintf("VERSIFY_EOF_%d", i)
		}
		_, err := fmt.Fprintf(w, "%s<<%s\n%s\n%s\n", key, delim, value, delim)
		return err
	}
	_, err := fmt.Fprintf(w, "%s=%s\n", key, value)
	return err
}

func shortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
