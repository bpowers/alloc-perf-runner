package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bpowers/alloc-perf-runner/internal/config"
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
}
