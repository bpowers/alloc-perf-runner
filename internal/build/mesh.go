package build

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type MeshBuilder struct {
	meshDir string
}

func NewMeshBuilder(meshDir string) *MeshBuilder {
	return &MeshBuilder{meshDir: meshDir}
}

func (b *MeshBuilder) Name() string {
	return "mesh"
}

func (b *MeshBuilder) Build(ctx context.Context, ref string) (*BuildResult, error) {
	sha, err := b.resolveRef(ctx, ref)
	if err != nil {
		return nil, err
	}

	date, err := b.commitDate(ctx, sha)
	if err != nil {
		return nil, err
	}

	worktreeDir, cleanupWorktree, err := b.createWorktree(ctx, sha)
	if err != nil {
		return nil, err
	}

	bazel := b.findBazel(worktreeDir)

	if err := b.bazelBuild(ctx, bazel, worktreeDir, "//src:libmesh.so"); err != nil {
		cleanupWorktree()
		return nil, err
	}

	if err := b.bazelBuild(ctx, bazel, worktreeDir, "//src:fragmenter"); err != nil {
		cleanupWorktree()
		return nil, err
	}

	soPath := filepath.Join(worktreeDir, "bazel-bin", "src", "libmesh.so")
	fragPath := filepath.Join(worktreeDir, "bazel-bin", "src", "fragmenter")

	if _, err := os.Stat(soPath); err != nil {
		cleanupWorktree()
		return nil, fmt.Errorf("locating built libmesh.so at %s: %w", soPath, err)
	}
	if _, err := os.Stat(fragPath); err != nil {
		cleanupWorktree()
		return nil, fmt.Errorf("locating built fragmenter at %s: %w", fragPath, err)
	}

	return &BuildResult{
		SharedLib:     soPath,
		ExtraBinaries: map[string]string{"fragmenter": fragPath},
		CommitSHA:     sha,
		CommitDate:    date,
		BuildConfig:   "bazel build -c opt //src:libmesh.so //src:fragmenter",
		Cleanup:       cleanupWorktree,
	}, nil
}

func (b *MeshBuilder) resolveRef(ctx context.Context, ref string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", b.meshDir, "rev-parse", ref)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("resolving ref %q in %s: %s", ref, b.meshDir, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

func (b *MeshBuilder) commitDate(ctx context.Context, sha string) (time.Time, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", b.meshDir, "show", "-s", "--format=%cI", sha)
	out, err := cmd.Output()
	if err != nil {
		return time.Time{}, fmt.Errorf("getting commit date for %s: %w", sha, err)
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(out)))
	if err != nil {
		return time.Time{}, fmt.Errorf("parsing commit date for %s: %w", sha, err)
	}
	return t, nil
}

func (b *MeshBuilder) createWorktree(ctx context.Context, sha string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "mesh-worktree-")
	if err != nil {
		return "", nil, fmt.Errorf("creating temp dir for worktree: %w", err)
	}

	// MkdirTemp creates the directory, but git worktree add needs it to not exist
	if err := os.Remove(dir); err != nil {
		return "", nil, fmt.Errorf("removing temp dir for worktree: %w", err)
	}

	cmd := exec.CommandContext(ctx, "git", "-C", b.meshDir, "worktree", "add", "--detach", dir, sha)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", nil, fmt.Errorf("creating worktree at %s: %s", sha, strings.TrimSpace(string(out)))
	}

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			rmCmd := exec.Command("git", "-C", b.meshDir, "worktree", "remove", "--force", dir)
			rmCmd.Run()
			os.RemoveAll(dir)
		})
	}

	return dir, cleanup, nil
}

func (b *MeshBuilder) findBazel(worktreeDir string) string {
	for _, name := range []string{"bazelisk", "bazel"} {
		candidate := filepath.Join(worktreeDir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "bazel"
}

func (b *MeshBuilder) bazelBuild(ctx context.Context, bazel, worktreeDir, target string) error {
	cmd := exec.CommandContext(ctx, bazel, "build", "-c", "opt", target)
	cmd.Dir = worktreeDir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("bazel build %s in %s: %s", target, worktreeDir, strings.TrimSpace(string(out)))
	}
	return nil
}
