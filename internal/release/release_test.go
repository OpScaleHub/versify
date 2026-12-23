package release

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/OpScaleHub/versify/internal/config"
	"github.com/OpScaleHub/versify/internal/testutil"
)

func compute(t *testing.T, cfg config.Config, opts Options) Result {
	t.Helper()
	opts.Stderr = &bytes.Buffer{}
	res, err := Compute(cfg, opts)
	if err != nil {
		t.Fatalf("Compute: %v", err)
	}
	return res
}

func TestComputeNoTags(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: bootstrap")
	res := compute(t, config.Default(), Options{Dir: dir})
	if res.NewVersion != "v0.0.0" || res.Bump != "none" || res.ShouldBump {
		t.Errorf("chore-only repo: %+v", res)
	}

	testutil.Commit(t, dir, "feat: first feature")
	res = compute(t, config.Default(), Options{Dir: dir})
	if res.NewVersion != "v0.1.0" || res.Bump != "minor" || !res.ShouldBump || res.PreviousTag != "" {
		t.Errorf("first feat: %+v", res)
	}
	if !strings.Contains(res.ReleaseNotes, "feat: first feature") {
		t.Errorf("release notes missing feat: %q", res.ReleaseNotes)
	}
}

func TestComputeBumpsAndNoChange(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "v1.2.3")

	cfg := config.Default()
	res := compute(t, cfg, Options{Dir: dir})
	if res.NewVersion != "v1.2.3" || res.Bump != "none" || res.ShouldBump || res.PreviousTag != "v1.2.3" {
		t.Errorf("no new commits: %+v", res)
	}

	testutil.Commit(t, dir, "fix: correct off-by-one")
	res = compute(t, cfg, Options{Dir: dir})
	if res.NewVersion != "v1.2.4" || res.Bump != "patch" || !res.ShouldBump {
		t.Errorf("fix: %+v", res)
	}
	testutil.Tag(t, dir, "v1.2.4")

	testutil.Commit(t, dir, "feat(api): add endpoint")
	res = compute(t, cfg, Options{Dir: dir})
	if res.NewVersion != "v1.3.0" || res.Bump != "minor" || !res.ShouldBump {
		t.Errorf("feat: %+v", res)
	}
	testutil.Tag(t, dir, "v1.3.0")

	testutil.Commit(t, dir, "refactor(api): drop legacy\n\nBREAKING CHANGE: v1 removed")
	res = compute(t, cfg, Options{Dir: dir})
	if res.NewVersion != "v2.0.0" || res.Bump != "major" || !res.ShouldBump {
		t.Errorf("breaking: %+v", res)
	}
}

func TestComputePrereleaseTagIsNotBaseline(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "v0.3.0")
	testutil.Commit(t, dir, "feat: new")
	testutil.Tag(t, dir, "v0.4.0-20251114193926")

	res := compute(t, config.Default(), Options{Dir: dir})
	if res.PreviousTag != "v0.3.0" || res.PreviousVersion != "v0.3.0" || res.NewVersion != "v0.4.0" {
		t.Errorf("prerelease tag corrupted baseline: %+v", res)
	}
}

func TestComputePrereleaseSuffixAndMetadata(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "v0.1.0")
	testutil.Commit(t, dir, "feat: shiny")

	cfg := config.Default()
	cfg.AddSuffix = true
	cfg.SuffixFormat = "short-hash"
	cfg.Prerelease = "rc"
	cfg.BuildMetadata = "build.7"
	res := compute(t, cfg, Options{Dir: dir})
	if !strings.HasPrefix(res.NewVersion, "v0.2.0-rc.") || !strings.HasSuffix(res.NewVersion, "+build.7") {
		t.Errorf("unexpected version with prerelease/suffix: %q", res.NewVersion)
	}
	if !res.ShouldBump {
		t.Error("expected should_bump=true for new prerelease version")
	}

	cfg.Prerelease = ""
	cfg.BuildMetadata = ""
	cfg.AddSuffix = false
	cfg.SuffixFormat = "datetime"
	cfg.AddSuffix = true
	res = compute(t, cfg, Options{Dir: dir})
	if !regexp.MustCompile(`^v0\.2\.0-\d{14}$`).MatchString(res.NewVersion) {
		t.Errorf("unexpected datetime suffix version: %q", res.NewVersion)
	}
}

func TestComputeBaselineVersionAndRef(t *testing.T) {
	dir := testutil.NewRepo(t)
	init := testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "v1.0.0")
	testutil.Commit(t, dir, "feat: early")
	testutil.Tag(t, dir, "v1.1.0")
	testutil.Commit(t, dir, "fix: later")

	// Baseline by version string: commits since v1.0.0, starting from 1.0.0.
	res := compute(t, config.Default(), Options{Dir: dir, Baseline: "1.0.0"})
	if res.NewVersion != "v1.1.0" || res.Bump != "minor" || res.PreviousTag != "" {
		t.Errorf("baseline 1.0.0: %+v", res)
	}

	// Baseline by prefixed version string.
	res = compute(t, config.Default(), Options{Dir: dir, Baseline: "v1.1.0"})
	if res.NewVersion != "v1.1.1" || res.Bump != "patch" {
		t.Errorf("baseline v1.1.0: %+v", res)
	}

	// Baseline by commit hash: highest tag at that commit is v1.0.0.
	res = compute(t, config.Default(), Options{Dir: dir, Baseline: init})
	if res.NewVersion != "v1.1.0" || res.Bump != "minor" {
		t.Errorf("baseline commit ref: %+v", res)
	}

	if _, err := Compute(config.Default(), Options{Dir: dir, Baseline: "9.9.9", Stderr: io.Discard}); err == nil {
		t.Error("expected error for missing baseline tag")
	}
}

func TestComputeConfigAndPath(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: init")
	testutil.Tag(t, dir, "k8s-2.0.0")
	if err := os.WriteFile(filepath.Join(dir, ".versify.yaml"), []byte("prefix: k8s-\npath: svc\ntypes:\n  perf: patch\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "svc"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "svc", "x.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	testutil.Run(t, dir, "add", "svc/x.txt")
	testutil.Run(t, dir, "commit", "-q", "-m", "perf(svc): speed up")

	loaded, err := config.Load("", dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	res := compute(t, loaded, Options{Dir: dir})
	if res.NewVersion != "k8s-2.0.1" || !res.ShouldBump {
		t.Errorf("config-driven version: %+v", res)
	}

	// Overriding path to something untouched yields no bump.
	loaded.Path = "other"
	res = compute(t, loaded, Options{Dir: dir})
	if res.NewVersion != "k8s-2.0.0" || res.ShouldBump {
		t.Errorf("path-scoped no-change: %+v", res)
	}
}

func TestComputeErrors(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	if _, err := Compute(cfg, Options{Dir: dir, Stderr: io.Discard}); err == nil {
		t.Error("expected error outside a Git repository")
	}
	if _, err := Compute(config.Config{}, Options{Dir: dir, Stderr: io.Discard}); err == nil {
		t.Error("expected error for empty prefix config")
	}
}

func TestWriteGitHubOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "github_output")
	result := Result{
		NewVersion:      "v1.2.3",
		ShouldBump:      true,
		Bump:            "minor",
		PreviousVersion: "v1.1.0",
		PreviousTag:     "v1.1.0",
		ReleaseNotes:    "### Features\n- feat: one\nVERSIFY_EOF\n- feat: two",
	}
	if err := WriteGitHubOutput(result, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		"new_version=v1.2.3\n",
		"should_bump=true\n",
		"bump=minor\n",
		"current_version=v1.1.0\n",
		"previous_version=v1.1.0\n",
		"release_notes<<VERSIFY_EOF_1\n",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("output missing %q:\n%s", want, content)
		}
	}
}
