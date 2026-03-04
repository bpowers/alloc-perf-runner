package build

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupTestRepo creates a temporary git repo with a single commit.
// Returns the repo directory and the commit SHA.
func setupTestRepo(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()

	cmds := []struct {
		args []string
		dir  string
	}{
		{[]string{"git", "init"}, dir},
		{[]string{"git", "config", "user.email", "test@test.com"}, dir},
		{[]string{"git", "config", "user.name", "Test"}, dir},
	}
	for _, c := range cmds {
		cmd := exec.Command(c.args[0], c.args[1:]...)
		cmd.Dir = c.dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("running %v: %v\n%s", c.args, err, out)
		}
	}

	// Create a file and commit it
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "add", "file.txt"},
		{"git", "commit", "-m", "initial commit"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("running %v: %v\n%s", args, err, out)
		}
	}

	// Get the commit SHA
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	sha := strings.TrimSpace(string(out))

	return dir, sha
}

func TestMeshBuilderName(t *testing.T) {
	b := NewMeshBuilder("/nonexistent")
	if got := b.Name(); got != "mesh" {
		t.Errorf("Name() = %q, want %q", got, "mesh")
	}
}

func TestMeshBuilderResolveRef(t *testing.T) {
	dir, fullSHA := setupTestRepo(t)
	b := NewMeshBuilder(dir)

	tests := []struct {
		name string
		ref  string
	}{
		{"HEAD", "HEAD"},
		{"full SHA", fullSHA},
		{"short SHA", fullSHA[:8]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sha, err := b.resolveRef(context.Background(), tt.ref)
			if err != nil {
				t.Fatalf("resolveRef(%q) error = %v", tt.ref, err)
			}
			if sha != fullSHA {
				t.Errorf("resolveRef(%q) = %q, want %q", tt.ref, sha, fullSHA)
			}
		})
	}
}

func TestMeshBuilderResolveRefInvalid(t *testing.T) {
	dir, _ := setupTestRepo(t)
	b := NewMeshBuilder(dir)

	_, err := b.resolveRef(context.Background(), "nonexistent-ref-xyz")
	if err == nil {
		t.Fatal("resolveRef(invalid) should return error")
	}
}

func TestMeshBuilderCommitDate(t *testing.T) {
	dir, sha := setupTestRepo(t)
	b := NewMeshBuilder(dir)

	date, err := b.commitDate(context.Background(), sha)
	if err != nil {
		t.Fatalf("commitDate() error = %v", err)
	}
	if date.IsZero() {
		t.Fatal("commitDate() returned zero time")
	}
	// The commit should have been made recently (within the last minute)
	if time.Since(date) > time.Minute {
		t.Errorf("commitDate() = %v, expected recent time", date)
	}
}

func TestMeshBuilderWorktree(t *testing.T) {
	dir, sha := setupTestRepo(t)
	b := NewMeshBuilder(dir)

	worktreeDir, cleanup, err := b.createWorktree(context.Background(), sha)
	if err != nil {
		t.Fatalf("createWorktree() error = %v", err)
	}

	// Verify the worktree directory exists and contains our file
	if _, err := os.Stat(filepath.Join(worktreeDir, "file.txt")); err != nil {
		t.Errorf("worktree missing file.txt: %v", err)
	}

	// Verify HEAD in worktree matches expected SHA
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = worktreeDir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse in worktree: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != sha {
		t.Errorf("worktree HEAD = %q, want %q", got, sha)
	}

	// Cleanup should remove the worktree
	cleanup()

	if _, err := os.Stat(worktreeDir); !os.IsNotExist(err) {
		t.Errorf("worktree directory still exists after cleanup")
	}

	// Cleanup should be safe to call multiple times
	cleanup()
}

func TestMeshBuilderWorktreeContextCanceled(t *testing.T) {
	dir, sha := setupTestRepo(t)
	b := NewMeshBuilder(dir)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := b.createWorktree(ctx, sha)
	if err == nil {
		t.Fatal("createWorktree with canceled context should return error")
	}
}

func TestMeshBuilderFindBazelPrefersWorktreeWrapper(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	worktree := filepath.Join(root, "worktree")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}

	parentBazel := filepath.Join(parent, "bazel")
	worktreeBazelisk := filepath.Join(worktree, "bazelisk")
	if err := os.WriteFile(parentBazel, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worktreeBazelisk, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	b := NewMeshBuilder(parent)
	got := b.findBazel(worktree)
	if got != worktreeBazelisk {
		t.Fatalf("findBazel() = %q, want %q", got, worktreeBazelisk)
	}
}

func TestMeshBuilderFindBazelDoesNotFallBackToParentCheckout(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	worktree := filepath.Join(root, "worktree")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}

	parentBazel := filepath.Join(parent, "bazel")
	if err := os.WriteFile(parentBazel, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	b := NewMeshBuilder(parent)
	got := b.findBazel(worktree)
	if got != "bazel" {
		t.Fatalf("findBazel() = %q, want bazel", got)
	}
}
