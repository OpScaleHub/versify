package semver

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"0.0.0", "0.0.0"},
		{"1.2.3", "1.2.3"},
		{"1.2.3-rc.1", "1.2.3-rc.1"},
		{"1.2.3-0a", "1.2.3-0a"},
		{"1.2.3-alpha.1+build.2025", "1.2.3-alpha.1+build.2025"},
	}
	for _, tt := range tests {
		v, err := Parse(tt.input)
		if err != nil {
			t.Errorf("Parse(%q) error: %v", tt.input, err)
			continue
		}
		if v.String() != tt.want {
			t.Errorf("Parse(%q).String() = %q, want %q", tt.input, v.String(), tt.want)
		}
	}

	invalid := []string{
		"", "v1.2.3", "1.2", "1.2.3.4", "01.2.3", "1.02.3", "1.2.03",
		"1.2.3-01", "1.2.3-rc..1", "1.2.3-", "1.2.3+", "1.2.3-rc.1+bad_underscore",
		"1.2.x", "-1.2.3",
	}
	for _, s := range invalid {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", s)
		}
	}
	// Prerelease tags are valid SemVer but are not stable releases.
	pre := MustParse("0.3.0-20251114193926")
	if pre.Patch != 0 || pre.IsRelease() {
		t.Errorf("prerelease parsed incorrectly: %+v", pre)
	}
}

func TestCompare(t *testing.T) {
	ordered := []string{
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
		"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11",
		"1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0",
	}
	for i := 0; i < len(ordered)-1; i++ {
		a, b := MustParse(ordered[i]), MustParse(ordered[i+1])
		if got := Compare(a, b); got != -1 {
			t.Errorf("Compare(%q, %q) = %d, want -1", ordered[i], ordered[i+1], got)
		}
		if got := Compare(b, a); got != 1 {
			t.Errorf("Compare(%q, %q) = %d, want 1", ordered[i+1], ordered[i], got)
		}
		if got := Compare(a, a); got != 0 {
			t.Errorf("Compare(%q, %q) = %d, want 0", ordered[i], ordered[i], got)
		}
	}
	// Build metadata is ignored in precedence.
	if got := Compare(MustParse("1.0.0+build.1"), MustParse("1.0.0+build.2")); got != 0 {
		t.Errorf("Compare with different build metadata = %d, want 0", got)
	}
}

func TestApplyAndParseBump(t *testing.T) {
	v := MustParse("1.2.3-rc.1+build.9")
	cases := []struct {
		bump Bump
		want string
	}{
		{BumpNone, "1.2.3"},
		{BumpPatch, "1.2.4"},
		{BumpMinor, "1.3.0"},
		{BumpMajor, "2.0.0"},
	}
	for _, tt := range cases {
		if got := v.Apply(tt.bump).String(); got != tt.want {
			t.Errorf("Apply(%s) = %q, want %q", tt.bump, got, tt.want)
		}
		parsed, err := ParseBump(tt.bump.String())
		if err != nil || parsed != tt.bump {
			t.Errorf("ParseBump(%q) = %v, %v; want %v", tt.bump, parsed, err, tt.bump)
		}
	}
	if _, err := ParseBump("huge"); err == nil {
		t.Error("ParseBump(huge) succeeded, want error")
	}
}
