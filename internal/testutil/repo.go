// Package testutil provides small helpers for creating temporary Git
// repositories in tests.
package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// NewRepo creates an isolated Git repository with an initial empty main branch.
func NewRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	Run(t, dir, "init", "-q", "-b", "main")
	Run(t, dir, "config", "user.name", "Versify Test")
	Run(t, dir, "config", "user.email", "test@example.com")
	return dir
}

// Commit creates a commit with the given message (subject and optional body)
// and returns its hash.
func Commit(t *testing.T, dir, message string) string {
	t.Helper()
	name := fmt.Sprintf("file-%d.txt", len(CommitFiles(dir))+1)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	Run(t, dir, "add", "-A")
	cmd := exec.Command("git", "commit", "-q", "-F", "-")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(message)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit %q: %v: %s", message, err, out)
	}
	return strings.TrimSpace(Run(t, dir, "rev-parse", "HEAD"))
}

// CommitFiles returns the names of tracked files in the work tree root.
func CommitFiles(dir string) []string {
	entries, err := filepath.Glob(filepath.Join(dir, "file-*.txt"))
	if err != nil {
		return nil
	}
	return entries
}

// Tag creates a tag at HEAD.
func Tag(t *testing.T, dir, name string) {
	t.Helper()
	Run(t, dir, "tag", name)
}

// Run executes a git command in dir and returns stdout, failing the test on error.
func Run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
