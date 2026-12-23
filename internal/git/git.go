// Package git wraps the git CLI commands Versify needs. All commands run in a
// configurable working directory and use NUL-delimited output so commit
// subjects and bodies (including blank lines and emojis) parse reliably.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/OpScaleHub/versify/internal/commit"
	"github.com/OpScaleHub/versify/internal/semver"
)

// Runner executes git commands. It exists so callers can substitute a fake in
// tests.
type Runner interface {
	Output(args ...string) (string, error)
}

// CLI implements Runner using the git binary.
type CLI struct {
	Dir string
}

// Output runs git with args and returns stdout, wrapping any error with stderr.
func (c *CLI) Output(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if c.Dir != "" {
		cmd.Dir = c.Dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s: %w", strings.Join(args, " "), msg, err)
	}
	return stdout.String(), nil
}

// CheckRepo verifies that Dir is inside a Git work tree.
func CheckRepo(r Runner) error {
	out, err := r.Output("rev-parse", "--is-inside-work-tree")
	if err != nil {
		return fmt.Errorf("not a Git repository: %w", err)
	}
	if strings.TrimSpace(out) != "true" {
		return fmt.Errorf("not a Git work tree")
	}
	return nil
}

// ShortHash returns the abbreviated hash of HEAD.
func ShortHash(r Runner) (string, error) {
	out, err := r.Output("rev-parse", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("error getting short commit hash: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// ResolveRef resolves ref to a commit hash, or returns ("", nil) if it does not
// exist.
func ResolveRef(r Runner, ref string) (string, error) {
	if ref == "" {
		return "", fmt.Errorf("empty ref")
	}
	out, err := r.Output("rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(out), nil
}

// TagExists reports whether tag exists as a Git tag.
func TagExists(r Runner, tag string) (bool, error) {
	_, err := r.Output("rev-parse", "--verify", "--quiet", "--end-of-options", "refs/tags/"+tag)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil // git exits 1 when the ref does not exist
	}
	return false, err
}

// Tag is a Git tag whose name is <prefix><strict SemVer>.
type Tag struct {
	Name    string
	Version semver.Version
}

// ReleaseTags returns all stable SemVer tags reachable from ref (default HEAD)
// that start with prefix, sorted by descending SemVer precedence. Prerelease
// tags are excluded so a suffix build never becomes the baseline for the next
// release.
func ReleaseTags(r Runner, prefix, ref string) ([]Tag, error) {
	if ref == "" {
		ref = "HEAD"
	}
	out, err := r.Output("tag", "--merged", ref, "--format=%(refname:short)")
	if err != nil {
		return nil, fmt.Errorf("error listing tags: %w", err)
	}
	var tags []Tag
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || !strings.HasPrefix(name, prefix) {
			continue
		}
		versionStr := strings.TrimPrefix(name, prefix)
		v, err := semver.Parse(versionStr)
		if err != nil || !v.IsRelease() {
			continue
		}
		tags = append(tags, Tag{Name: name, Version: v})
	}
	sort.Slice(tags, func(i, j int) bool {
		return semver.Compare(tags[i].Version, tags[j].Version) > 0
	})
	return tags, nil
}

// CommitsSince returns commits reachable from HEAD but not from ref. When ref
// is empty, all commits reachable from HEAD are returned. If path is non-empty,
// only commits touching that path are included.
func CommitsSince(r Runner, ref, path string) ([]commit.Commit, error) {
	args := []string{"log", "--pretty=format:%H%x00%s%x00%b%x00"}
	if ref != "" {
		args = append(args, ref+"..HEAD")
	}
	if path != "" {
		args = append(args, "--", path)
	}
	out, err := r.Output(args...)
	if err != nil {
		return nil, fmt.Errorf("error running git log: %w", err)
	}
	if out == "" {
		return []commit.Commit{}, nil
	}

	fields := strings.Split(out, "\x00")
	var commits []commit.Commit
	// Each record is hash, subject, body followed by a NUL terminator.
	for i := 0; i+2 < len(fields); i += 3 {
		hash := strings.TrimSpace(fields[i])
		subject := strings.TrimSpace(fields[i+1])
		body := strings.TrimSpace(fields[i+2])
		if hash == "" && subject == "" && body == "" {
			continue
		}
		commits = append(commits, commit.Commit{Hash: hash, Subject: subject, Body: body})
	}
	return commits, nil
}
