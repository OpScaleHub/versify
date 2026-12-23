package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpScaleHub/versify/internal/testutil"
)

func TestReleaseTagsAndCommitsSince(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: initial")
	testutil.Tag(t, dir, "v0.1.0")
	testutil.Commit(t, dir, "feat: add\n\nBREAKING CHANGE: removes old endpoint\n")
	testutil.Tag(t, dir, "v0.2.0")
	testutil.Tag(t, dir, "v0.3.0-20251114193926") // prerelease must be ignored
	testutil.Commit(t, dir, "fix: patch something")
	testutil.Commit(t, dir, "docs: update\n\nnotes with\n\nblank lines and 🐛")

	r := &CLI{Dir: dir}
	if err := CheckRepo(r); err != nil {
		t.Fatalf("CheckRepo: %v", err)
	}

	tags, err := ReleaseTags(r, "v", "HEAD")
	if err != nil {
		t.Fatalf("ReleaseTags: %v", err)
	}
	if len(tags) != 2 || tags[0].Name != "v0.2.0" || tags[1].Name != "v0.1.0" {
		t.Fatalf("ReleaseTags = %+v, want [v0.2.0 v0.1.0]", tags)
	}

	commits, err := CommitsSince(r, "v0.2.0", "")
	if err != nil {
		t.Fatalf("CommitsSince: %v", err)
	}
	if len(commits) != 2 {
		t.Fatalf("len(commits) = %d, want 2: %+v", len(commits), commits)
	}
	if commits[0].Subject != "docs: update" || commits[1].Subject != "fix: patch something" {
		t.Errorf("unexpected subjects: %+v", commits)
	}
	if !strings.Contains(commits[0].Body, "blank lines and 🐛") {
		t.Errorf("body lost content: %q", commits[0].Body)
	}

	all, err := CommitsSince(r, "", "")
	if err != nil || len(all) != 4 {
		t.Fatalf("CommitsSince(all) = %d commits, %v; want 4", len(all), err)
	}

	exists, err := TagExists(r, "v0.2.0")
	if err != nil || !exists {
		t.Errorf("TagExists(v0.2.0) = %t, %v", exists, err)
	}
	exists, err = TagExists(r, "v9.9.9")
	if err != nil || exists {
		t.Errorf("TagExists(v9.9.9) = %t, %v", exists, err)
	}

	hash, err := ResolveRef(r, "v0.1.0")
	if err != nil || hash == "" {
		t.Errorf("ResolveRef(v0.1.0) = %q, %v", hash, err)
	}
	hash, err = ResolveRef(r, "nonexistent-ref")
	if err != nil || hash != "" {
		t.Errorf("ResolveRef(nonexistent-ref) = %q, %v", hash, err)
	}

	shortHash, err := ShortHash(r)
	if err != nil || shortHash == "" {
		t.Errorf("ShortHash = %q, %v", shortHash, err)
	}
}

func TestCommitsSincePathScoping(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, "chore: root")
	if err := writeFile(dir, "svc/a.txt", "a"); err != nil {
		t.Fatal(err)
	}
	testutil.Run(t, dir, "add", "svc/a.txt")
	testutil.Run(t, dir, "commit", "-q", "-m", "feat(svc): add service")
	if err := writeFile(dir, "other/b.txt", "b"); err != nil {
		t.Fatal(err)
	}
	testutil.Run(t, dir, "add", "other/b.txt")
	testutil.Run(t, dir, "commit", "-q", "-m", "fix(other): unrelated")

	commits, err := CommitsSince(&CLI{Dir: dir}, "", "svc")
	if err != nil {
		t.Fatalf("CommitsSince with path: %v", err)
	}
	if len(commits) != 1 || commits[0].Subject != "feat(svc): add service" {
		t.Errorf("path-scoped commits = %+v, want only the svc commit", commits)
	}
}

func writeFile(dir, rel, content string) error {
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0644)
}
