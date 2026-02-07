//go:build integration

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bpowers/alloc-perf-runner/internal/bench"
	"github.com/bpowers/alloc-perf-runner/internal/build"
	"github.com/bpowers/alloc-perf-runner/internal/collect"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root := os.Getenv("ALLOC_PERF_REPO_ROOT")
	if root == "" {
		t.Skip("ALLOC_PERF_REPO_ROOT not set")
	}
	return root
}

func TestIntegrationMeshBenchmarkEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping end-to-end mesh benchmark in short mode")
	}

	root := repoRoot(t)
	meshDir := filepath.Join(root, "mesh")
	if _, err := os.Stat(filepath.Join(meshDir, ".git")); err != nil {
		t.Skipf("mesh submodule not populated: %v", err)
	}

	benchDir := filepath.Join(root, "_build", "mimalloc-bench")
	if _, err := os.Stat(filepath.Join(benchDir, "cfrac")); err != nil {
		t.Skipf("mimalloc-bench not built (run 'go run ./cmd/runner setup' first): %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	builder := build.NewMeshBuilder(meshDir)
	result, err := builder.Build(ctx, "HEAD")
	if err != nil {
		t.Fatalf("building mesh: %v", err)
	}
	defer result.Cleanup()

	suite, err := bench.FilterBenchmarks(bench.MeshSuite(), []string{"cfrac"})
	if err != nil {
		t.Fatalf("filtering benchmarks: %v", err)
	}

	cfg := bench.RunConfig{
		BenchDir:  benchDir,
		RepoRoot:  root,
		SharedLib: result.SharedLib,
		Timeout:   5 * time.Minute,
		Nproc:     2,
	}

	iterResult, err := bench.RunIteration(ctx, cfg, suite[0])
	if err != nil {
		t.Fatalf("running cfrac with mesh: %v", err)
	}

	timing, err := collect.ParseTimeOutput(iterResult.TimeOutput)
	if err != nil {
		t.Fatalf("parsing timing: %v", err)
	}

	if timing.ElapsedNS <= 0 {
		t.Error("elapsed time should be positive")
	}
	if timing.RSSB <= 0 {
		t.Error("RSS should be positive")
	}
}
