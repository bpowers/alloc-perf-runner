package bench

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func Setup(ctx context.Context, repoRoot string) error {
	buildDir := filepath.Join(repoRoot, "_build", "mimalloc-bench")
	srcDir := filepath.Join(repoRoot, "third_party", "mimalloc-bench", "bench")
	mimallocBenchDir := filepath.Join(repoRoot, "third_party", "mimalloc-bench")

	configure := exec.CommandContext(ctx, "cmake", "-B", buildDir, srcDir)
	configure.Dir = repoRoot
	if out, err := configure.CombinedOutput(); err != nil {
		return fmt.Errorf("cmake configure: %w\n%s", err, out)
	}

	nproc := strconv.Itoa(runtime.NumCPU())
	build := exec.CommandContext(ctx, "cmake", "--build", buildDir, "-j"+nproc)
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("cmake build: %w\n%s", err, out)
	}

	commit, err := gitCommit(ctx, mimallocBenchDir)
	if err != nil {
		return fmt.Errorf("resolving mimalloc-bench commit in %s: %w", mimallocBenchDir, err)
	}

	provenance := &BuildProvenance{
		MimallocBenchCommit: commit,
		BuiltAt:             time.Now().UTC().Format(time.RFC3339),
	}
	if err := WriteBuildProvenance(buildDir, provenance); err != nil {
		return fmt.Errorf("writing mimalloc-bench build provenance: %w", err)
	}

	return nil
}

func gitCommit(ctx context.Context, repoDir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "rev-parse", "HEAD")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("running git rev-parse HEAD: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}
