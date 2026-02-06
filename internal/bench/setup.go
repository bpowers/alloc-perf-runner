package bench

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
)

func Setup(ctx context.Context, repoRoot string) error {
	buildDir := filepath.Join(repoRoot, "_build", "mimalloc-bench")
	srcDir := filepath.Join(repoRoot, "third_party", "mimalloc-bench", "bench")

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

	return nil
}
