//go:build integration

package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func meshDir(t *testing.T) string {
	t.Helper()
	repoRoot := os.Getenv("ALLOC_PERF_REPO_ROOT")
	if repoRoot == "" {
		t.Skip("ALLOC_PERF_REPO_ROOT not set")
	}
	dir := filepath.Join(repoRoot, "mesh")
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Skipf("mesh submodule not populated: %v", err)
	}
	return dir
}

func TestIntegrationMeshResolveHEAD(t *testing.T) {
	dir := meshDir(t)
	b := NewMeshBuilder(dir)

	sha, err := b.resolveRef(context.Background(), "HEAD")
	if err != nil {
		t.Fatalf("resolveRef(HEAD) error: %v", err)
	}
	if len(sha) != 40 {
		t.Errorf("expected 40-char SHA, got %q (len=%d)", sha, len(sha))
	}
}

func TestIntegrationMeshCommitDate(t *testing.T) {
	dir := meshDir(t)
	b := NewMeshBuilder(dir)

	sha, err := b.resolveRef(context.Background(), "HEAD")
	if err != nil {
		t.Fatalf("resolveRef: %v", err)
	}

	date, err := b.commitDate(context.Background(), sha)
	if err != nil {
		t.Fatalf("commitDate: %v", err)
	}
	if date.IsZero() {
		t.Fatal("commitDate returned zero time")
	}
	if date.After(time.Now()) {
		t.Errorf("commit date %v is in the future", date)
	}
}

func TestIntegrationMeshBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full mesh build in short mode")
	}
	dir := meshDir(t)
	b := NewMeshBuilder(dir)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := b.Build(ctx, "HEAD")
	if err != nil {
		t.Fatalf("Build(HEAD) error: %v", err)
	}
	defer result.Cleanup()

	if result.SharedLib == "" {
		t.Fatal("SharedLib is empty")
	}
	if _, err := os.Stat(result.SharedLib); err != nil {
		t.Fatalf("SharedLib %s does not exist: %v", result.SharedLib, err)
	}

	fragPath, ok := result.ExtraBinaries["fragmenter"]
	if !ok {
		t.Fatal("ExtraBinaries missing fragmenter")
	}
	if _, err := os.Stat(fragPath); err != nil {
		t.Fatalf("fragmenter %s does not exist: %v", fragPath, err)
	}

	if len(result.CommitSHA) != 40 {
		t.Errorf("CommitSHA = %q, expected 40-char hex", result.CommitSHA)
	}
	if result.CommitDate.IsZero() {
		t.Error("CommitDate is zero")
	}
}

func TestIntegrationMeshBuildCleanup(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full mesh build in short mode")
	}
	dir := meshDir(t)
	b := NewMeshBuilder(dir)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := b.Build(ctx, "HEAD")
	if err != nil {
		t.Fatalf("Build(HEAD) error: %v", err)
	}

	soDir := filepath.Dir(result.SharedLib)
	worktreeDir := filepath.Dir(filepath.Dir(soDir))

	result.Cleanup()

	if _, err := os.Stat(worktreeDir); !os.IsNotExist(err) {
		t.Errorf("worktree directory %s still exists after Cleanup", worktreeDir)
	}
}
