package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpScaleHub/versify/internal/release"
	"github.com/OpScaleHub/versify/internal/testutil"
)

func TestRunCLI(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "v0.1.0")
	testutil.Commit(t, dir, "feat: new CLI")

	var stdout, stderr bytes.Buffer
	if err := run([]string{"--dir", dir}, &stdout, &stderr); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "v0.2.0" {
		t.Errorf("stdout = %q, want v0.2.0", got)
	}
	if !strings.Contains(stderr.String(), "Determined BUMP: MINOR") {
		t.Errorf("stderr missing bump log: %s", stderr.String())
	}

	// JSON output plus GitHub outputs in a single invocation.
	outputFile := filepath.Join(t.TempDir(), "github_output")
	t.Setenv("GITHUB_OUTPUT", outputFile)
	stdout.Reset()
	if err := run([]string{"--dir", dir, "--json", "--github-output", "--verbose"}, &stdout, &stderr); err != nil {
		t.Fatalf("run --json --github-output: %v", err)
	}
	var result release.Result
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON output %q: %v", stdout.String(), err)
	}
	if result.NewVersion != "v0.2.0" || result.Bump != "minor" || !result.ShouldBump || len(result.Commits) != 1 {
		t.Errorf("JSON result = %+v", result)
	}
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"new_version=v0.2.0", "should_bump=true", "bump=minor"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("GITHUB_OUTPUT missing %q:\n%s", want, data)
		}
	}
	if !strings.Contains(stderr.String(), "feat: new CLI") {
		t.Errorf("--verbose did not log commits: %s", stderr.String())
	}
}

func TestRunFlagOverridesConfig(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "rel-1.0.0")
	testutil.Commit(t, dir, "feat: work")
	if err := os.WriteFile(filepath.Join(dir, ".versify.yaml"), []byte("prefix: rel-\nadd-suffix: true\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"--dir", dir, "--no-config"}, &stdout, &stderr); err != nil {
		t.Fatalf("run --no-config: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "v0.1.0" {
		t.Errorf("--no-config stdout = %q, want v0.1.0", got)
	}

	stdout.Reset()
	if err := run([]string{"--dir", dir, "--add-suffix=false"}, &stdout, &stderr); err != nil {
		t.Fatalf("run --add-suffix=false: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "rel-1.1.0" {
		t.Errorf("override stdout = %q, want rel-1.1.0", got)
	}
}

func TestRunErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run([]string{"--dir", t.TempDir()}, &stdout, &stderr); err == nil {
		t.Error("expected error outside a Git repository")
	}
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "feat: initial")
	if err := run([]string{"--dir", dir, "--prerelease", "01"}, &stdout, &stderr); err == nil {
		t.Error("expected error for invalid prerelease")
	}
	t.Setenv("GITHUB_OUTPUT", "")
	if err := run([]string{"--dir", dir, "--github-output"}, &stdout, &stderr); err == nil {
		t.Error("expected error when GITHUB_OUTPUT is unset")
	}
}
