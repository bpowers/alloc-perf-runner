package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bpowers/alloc-perf-runner/internal/bench"
	"github.com/bpowers/alloc-perf-runner/internal/collect"
	"github.com/bpowers/alloc-perf-runner/internal/config"
	"github.com/bpowers/alloc-perf-runner/internal/machine"
)

func TestFindRepoRoot(t *testing.T) {
	t.Run("finds repo root from subdirectory", func(t *testing.T) {
		tmp := t.TempDir()
		if err := os.Mkdir(filepath.Join(tmp, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		sub := filepath.Join(tmp, "a", "b", "c")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}

		got, err := config.FindRepoRoot(sub)
		if err != nil {
			t.Fatalf("FindRepoRoot(%q) error: %v", sub, err)
		}
		if got != tmp {
			t.Errorf("FindRepoRoot(%q) = %q, want %q", sub, got, tmp)
		}
	})

	t.Run("finds repo root at current directory", func(t *testing.T) {
		tmp := t.TempDir()
		if err := os.Mkdir(filepath.Join(tmp, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}

		got, err := config.FindRepoRoot(tmp)
		if err != nil {
			t.Fatalf("FindRepoRoot(%q) error: %v", tmp, err)
		}
		if got != tmp {
			t.Errorf("FindRepoRoot(%q) = %q, want %q", tmp, got, tmp)
		}
	})

	t.Run("error when no .git found", func(t *testing.T) {
		tmp := t.TempDir()
		sub := filepath.Join(tmp, "a", "b")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}

		_, err := config.FindRepoRoot(sub)
		if err == nil {
			t.Fatal("expected error when no .git directory exists")
		}
	})
}

func TestAtomicPublish(t *testing.T) {
	t.Run("success moves staging to final", func(t *testing.T) {
		tmp := t.TempDir()
		staging := filepath.Join(tmp, "staging")
		if err := os.Mkdir(staging, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(staging, "bench.txt"), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}

		final := filepath.Join(tmp, "data", "machine1", "mesh", "abc123")
		if err := atomicPublish(staging, final); err != nil {
			t.Fatalf("atomicPublish error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(final, "bench.txt"))
		if err != nil {
			t.Fatalf("reading published file: %v", err)
		}
		if string(data) != "data" {
			t.Errorf("published content = %q, want %q", data, "data")
		}

		if _, err := os.Stat(staging); !os.IsNotExist(err) {
			t.Error("staging directory should not exist after publish")
		}
	})

	t.Run("replaces existing directory", func(t *testing.T) {
		tmp := t.TempDir()

		final := filepath.Join(tmp, "data", "machine1", "mesh", "abc123")
		if err := os.MkdirAll(final, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(final, "old.txt"), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}

		staging := filepath.Join(tmp, "staging")
		if err := os.Mkdir(staging, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(staging, "new.txt"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := atomicPublish(staging, final); err != nil {
			t.Fatalf("atomicPublish error: %v", err)
		}

		if _, err := os.Stat(filepath.Join(final, "old.txt")); !os.IsNotExist(err) {
			t.Error("old file should not exist after replacement")
		}
		data, err := os.ReadFile(filepath.Join(final, "new.txt"))
		if err != nil {
			t.Fatalf("reading new file: %v", err)
		}
		if string(data) != "new" {
			t.Errorf("new content = %q, want %q", data, "new")
		}
	})

	t.Run("rolls back when publish rename fails", func(t *testing.T) {
		tmp := t.TempDir()

		final := filepath.Join(tmp, "data", "machine1", "mesh", "abc123")
		if err := os.MkdirAll(final, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(final, "old.txt"), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}

		staging := filepath.Join(tmp, "staging")
		if err := os.Mkdir(staging, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(staging, "new.txt"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}

		simulatedErr := errors.New("simulated rename failure")
		var renameCalls int
		ops := publishOps{
			mkdirAll: os.MkdirAll,
			removeAll: func(path string) error {
				return os.RemoveAll(path)
			},
			rename: func(oldpath, newpath string) error {
				renameCalls++
				if oldpath == staging && newpath == final {
					return simulatedErr
				}
				return os.Rename(oldpath, newpath)
			},
		}

		err := atomicPublishWithOps(staging, final, ops)
		if err == nil {
			t.Fatal("atomicPublishWithOps should fail when final rename fails")
		}
		if !errors.Is(err, simulatedErr) {
			t.Fatalf("error = %v, want wrapped simulated error", err)
		}
		if renameCalls < 2 {
			t.Fatalf("expected at least 2 rename calls, got %d", renameCalls)
		}

		oldData, err := os.ReadFile(filepath.Join(final, "old.txt"))
		if err != nil {
			t.Fatalf("reading rolled-back old file: %v", err)
		}
		if string(oldData) != "old" {
			t.Errorf("old file content = %q, want %q", oldData, "old")
		}

		if _, err := os.Stat(filepath.Join(final, "new.txt")); !os.IsNotExist(err) {
			t.Error("new file should not exist after rollback")
		}

		if _, err := os.Stat(staging); err != nil {
			t.Fatalf("staging directory should still exist after failed publish: %v", err)
		}
	})
}

func TestParseRunFlags(t *testing.T) {
	t.Run("required allocator flag", func(t *testing.T) {
		_, err := parseRunFlags([]string{})
		if err == nil {
			t.Fatal("expected error when --allocator not provided")
		}
	})

	t.Run("defaults", func(t *testing.T) {
		flags, err := parseRunFlags([]string{"--allocator", "mesh"})
		if err != nil {
			t.Fatalf("parseRunFlags error: %v", err)
		}
		if flags.allocator != "mesh" {
			t.Errorf("allocator = %q, want %q", flags.allocator, "mesh")
		}
		if flags.ref != "HEAD" {
			t.Errorf("ref = %q, want %q", flags.ref, "HEAD")
		}
		if flags.iterations != 10 {
			t.Errorf("iterations = %d, want %d", flags.iterations, 10)
		}
		if flags.benchTimeout.String() != "10m0s" {
			t.Errorf("benchTimeout = %s, want 10m0s", flags.benchTimeout)
		}
		if flags.machineID != "" {
			t.Errorf("machineID = %q, want empty", flags.machineID)
		}
		if flags.benchmarks != "" {
			t.Errorf("benchmarks = %q, want empty", flags.benchmarks)
		}
	})

	t.Run("all flags", func(t *testing.T) {
		flags, err := parseRunFlags([]string{
			"--allocator", "glibc",
			"--ref", "v1.0",
			"--iterations", "5",
			"--bench-timeout", "5m",
			"--machine-id", "my-machine",
			"--benchmarks", "cfrac,espresso",
		})
		if err != nil {
			t.Fatalf("parseRunFlags error: %v", err)
		}
		if flags.allocator != "glibc" {
			t.Errorf("allocator = %q, want %q", flags.allocator, "glibc")
		}
		if flags.ref != "v1.0" {
			t.Errorf("ref = %q, want %q", flags.ref, "v1.0")
		}
		if flags.iterations != 5 {
			t.Errorf("iterations = %d, want %d", flags.iterations, 5)
		}
		if flags.benchTimeout.String() != "5m0s" {
			t.Errorf("benchTimeout = %s, want 5m0s", flags.benchTimeout)
		}
		if flags.machineID != "my-machine" {
			t.Errorf("machineID = %q, want %q", flags.machineID, "my-machine")
		}
		if flags.benchmarks != "cfrac,espresso" {
			t.Errorf("benchmarks = %q, want %q", flags.benchmarks, "cfrac,espresso")
		}
	})

	t.Run("rejects non-positive iterations", func(t *testing.T) {
		_, err := parseRunFlags([]string{"--allocator", "mesh", "--iterations", "0"})
		if err == nil {
			t.Fatal("expected error for --iterations=0")
		}
	})

	t.Run("rejects non-positive bench-timeout", func(t *testing.T) {
		_, err := parseRunFlags([]string{"--allocator", "mesh", "--bench-timeout", "0s"})
		if err == nil {
			t.Fatal("expected error for --bench-timeout=0s")
		}
	})

	t.Run("rejects invalid machine-id override", func(t *testing.T) {
		_, err := parseRunFlags([]string{"--allocator", "mesh", "--machine-id", "../escape"})
		if err == nil {
			t.Fatal("expected error for invalid --machine-id")
		}
	})
}

func TestMallocStatsTimeout(t *testing.T) {
	tests := []struct {
		name         string
		benchTimeout time.Duration
		want         time.Duration
	}{
		{
			name:         "default bench timeout uses minimum",
			benchTimeout: 10 * time.Minute,
			want:         time.Hour,
		},
		{
			name:         "larger bench timeout scales by factor",
			benchTimeout: 25 * time.Minute,
			want:         75 * time.Minute,
		},
		{
			name:         "very small timeout still uses minimum",
			benchTimeout: time.Second,
			want:         time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mallocStatsTimeout(tt.benchTimeout); got != tt.want {
				t.Fatalf("mallocStatsTimeout(%s) = %s, want %s", tt.benchTimeout, got, tt.want)
			}
		})
	}
}

func TestBuildRunMetadataUsesObservedSettings(t *testing.T) {
	info := &machine.Info{
		CPU:      "Test CPU",
		Arch:     "amd64",
		Kernel:   "6.0.0-test",
		Hostname: "perfbox",
		RAMGB:    32,
		NumCPU:   24,
	}
	settings := &machine.Settings{
		CPUGovernor: "powersave",
		TurboBoost:  true,
		ASLR:        true,
	}
	provenance := &runProvenance{
		GoVersion:           "go1.25.1",
		RunnerCommit:        "runnerdeadbeef",
		RunnerDirty:         true,
		MimallocBenchCommit: "benchcafebabe",
		Compiler:            "gcc (GCC) 14.2.1",
		BazelVersion:        "bazel 7.4.1",
		CMakeVersion:        "cmake version 3.30.1",
		GNUTimeVersion:      "time (GNU Time) 1.9",
		BuildConfig:         "bazel build -c opt //src:libmesh.so //src:fragmenter",
	}

	benchmarks := []string{"cfrac", "malloc-large"}
	commitDate := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	runDate := time.Date(2026, 1, 3, 4, 5, 6, 0, time.UTC)

	got := buildRunMetadata("machine-a", "mesh", "deadbeef", commitDate, runDate, 7, 12, benchmarks, info, settings, provenance)
	want := &collect.Metadata{
		MachineID:           "machine-a",
		CPU:                 "Test CPU",
		Arch:                "amd64",
		Kernel:              "6.0.0-test",
		Hostname:            "perfbox",
		RAMGB:               32,
		NumCPU:              24,
		Nproc:               12,
		Allocator:           "mesh",
		Commit:              "deadbeef",
		CommitDate:          "2026-01-02T03:04:05Z",
		Date:                "2026-01-03T04:05:06Z",
		Iterations:          7,
		CPUGovernor:         "powersave",
		TurboBoost:          true,
		ASLR:                true,
		GoVersion:           "go1.25.1",
		RunnerCommit:        "runnerdeadbeef",
		RunnerDirty:         true,
		MimallocBenchCommit: "benchcafebabe",
		Compiler:            "gcc (GCC) 14.2.1",
		BazelVersion:        "bazel 7.4.1",
		CMakeVersion:        "cmake version 3.30.1",
		GNUTimeVersion:      "time (GNU Time) 1.9",
		BuildConfig:         "bazel build -c opt //src:libmesh.so //src:fragmenter",
		Benchmarks:          []string{"cfrac", "malloc-large"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildRunMetadata mismatch:\n got: %#v\nwant: %#v", got, want)
	}
}

func TestRunMallocStatsUsesIsolatedTempDir(t *testing.T) {
	repoRoot := t.TempDir()
	benchDir := t.TempDir()
	staging := t.TempDir()

	scriptPath := filepath.Join(benchDir, "statsbench.sh")
	script := "#!/bin/sh\n" +
		"echo PWD=$PWD\n" +
		"echo MALLOCSTATS=$MALLOCSTATS\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake benchmark: %v", err)
	}

	suite := []bench.Benchmark{
		{
			Name:       "statsbench",
			Executable: "statsbench.sh",
			Args:       func(int) []string { return nil },
		},
	}
	cfg := bench.RunConfig{
		BenchDir: benchDir,
		RepoRoot: repoRoot,
		Timeout:  time.Minute,
		Nproc:    1,
	}

	if err := runMallocStats(context.Background(), staging, cfg, suite); err != nil {
		t.Fatalf("runMallocStats() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(staging, "mallocstats.txt"))
	if err != nil {
		t.Fatalf("reading mallocstats.txt: %v", err)
	}
	out := string(data)
	if !strings.Contains(out, "MALLOCSTATS=1") {
		t.Fatalf("mallocstats output missing MALLOCSTATS=1: %q", out)
	}
	if strings.Contains(out, "PWD="+os.TempDir()+"\n") {
		t.Fatalf("mallocstats ran in shared os.TempDir(): %q", out)
	}
}

func TestRunMallocStatsPropagatesBenchmarkFailure(t *testing.T) {
	benchDir := t.TempDir()
	staging := t.TempDir()

	scriptPath := filepath.Join(benchDir, "failing.sh")
	script := "#!/bin/sh\n" +
		"echo fail\n" +
		"exit 9\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake benchmark: %v", err)
	}

	suite := []bench.Benchmark{
		{
			Name:       "failing",
			Executable: "failing.sh",
			Args:       func(int) []string { return nil },
		},
	}
	cfg := bench.RunConfig{
		BenchDir: benchDir,
		RepoRoot: t.TempDir(),
		Timeout:  time.Minute,
		Nproc:    1,
	}

	if err := runMallocStats(context.Background(), staging, cfg, suite); err == nil {
		t.Fatal("runMallocStats() expected error when benchmark command fails")
	}
}

func TestNormalizeBenchmarkNames(t *testing.T) {
	t.Run("empty input", func(t *testing.T) {
		got, err := normalizeBenchmarkNames("")
		if err != nil {
			t.Fatalf("normalizeBenchmarkNames() error = %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("len(got) = %d, want 0", len(got))
		}
	})

	t.Run("trims and dedupes", func(t *testing.T) {
		got, err := normalizeBenchmarkNames("cfrac, espresso,cfrac, malloc-large ,,espresso")
		if err != nil {
			t.Fatalf("normalizeBenchmarkNames() error = %v", err)
		}
		want := []string{"cfrac", "espresso", "malloc-large"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("normalizeBenchmarkNames() = %#v, want %#v", got, want)
		}
	})

	t.Run("rejects separators without names", func(t *testing.T) {
		if _, err := normalizeBenchmarkNames(" ,, "); err == nil {
			t.Fatal("normalizeBenchmarkNames() expected error")
		}
	})
}

func TestNewSignalContextCancelsOnStop(t *testing.T) {
	ctx, stop := newSignalContext()
	stop()

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("context was not canceled after stop()")
	}
}
