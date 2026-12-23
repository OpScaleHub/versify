package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpScaleHub/versify/internal/semver"
)

func TestParse(t *testing.T) {
	yaml := `# Versify configuration
prefix: k8s-
initial-version: 1.0.0
path: services/api
add-suffix: true
suffix-format: datetime
prerelease: rc
build-metadata: ci.1

types:
  perf: patch
  feat!: major   # invalid type name is rejected below
ignore:
  - "^chore\\(deps\\)"
  - '^Merge tag'
`
	// Remove the intentionally invalid line for the happy path test.
	yaml = strings.Replace(yaml, "  feat!: major   # invalid type name is rejected below\n", "", 1)

	cfg, err := Parse(strings.NewReader(yaml))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Prefix != "k8s-" || cfg.InitialVersion != "1.0.0" || cfg.Path != "services/api" ||
		!cfg.AddSuffix || cfg.SuffixFormat != "datetime" || cfg.Prerelease != "rc" || cfg.BuildMetadata != "ci.1" {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if cfg.Types["perf"] != semver.BumpPatch || cfg.Types["feat"] != semver.BumpMinor || cfg.Types["fix"] != semver.BumpPatch {
		t.Errorf("unexpected types map: %+v", cfg.Types)
	}
	if len(cfg.Ignore) != 3 { // default merge-ignore plus two custom patterns
		t.Errorf("len(Ignore) = %d, want 3", len(cfg.Ignore))
	}
	if !cfg.Ignore[1].MatchString("chore(deps): bump") {
		t.Error("custom ignore regex did not match")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []string{
		"unknown-key: value\n",
		"add-suffix: maybe\n",
		"suffix-format: uuid\n",
		"initial-version: 1.2\n",
		"prerelease: 01\n",
		"build-metadata: bad_meta\n",
		"prefix: \"unterminated\n",
		"types:\n  feat!: major\n",
		"types:\n  feat: gigantic\n",
		"ignore:\n  - '[invalid'\n",
		"  unexpected: indent\n",
	}
	for _, input := range cases {
		if _, err := Parse(strings.NewReader(input)); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", input)
		}
	}
}

func TestLoadAutoDiscoveryAndOverride(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load("", dir)
	if err != nil {
		t.Fatalf("Load with no file: %v", err)
	}
	if cfg.Prefix != "v" || cfg.InitialVersion != "0.0.0" {
		t.Errorf("defaults = %+v", cfg)
	}

	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("prefix: rel-\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load("", dir)
	if err != nil {
		t.Fatalf("Load discovered file: %v", err)
	}
	if cfg.Prefix != "rel-" {
		t.Errorf("prefix = %q, want rel-", cfg.Prefix)
	}

	if _, err := Load(filepath.Join(dir, "missing.yaml"), dir); err == nil {
		t.Error("Load with explicit missing path succeeded, want error")
	}
}
