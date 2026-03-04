package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	t.Run("produces deterministic output", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestData(t, repoRoot)

		out1, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("first generate: %v", err)
		}
		out2, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("second generate: %v", err)
		}
		if out1 != out2 {
			t.Error("generate produced non-deterministic output")
		}
	})

	t.Run("parses structure correctly", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestData(t, repoRoot)

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		machine, ok := result.Machines["test-machine"]
		if !ok {
			t.Fatal("expected machine 'test-machine' in output")
		}
		alloc, ok := machine.Allocators["mesh"]
		if !ok {
			t.Fatal("expected allocator 'mesh' in output")
		}
		if len(alloc.Commits) != 1 {
			t.Fatalf("expected 1 commit, got %d", len(alloc.Commits))
		}
		if alloc.Commits[0].SHA != "abc123" {
			t.Errorf("commit sha = %q, want %q", alloc.Commits[0].SHA, "abc123")
		}
	})

	t.Run("multiple allocators sorted", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestData(t, repoRoot)
		setupExtraAllocator(t, repoRoot, "glibc", "def456")

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		machine := result.Machines["test-machine"]
		if len(machine.Allocators) != 2 {
			t.Fatalf("expected 2 allocators, got %d", len(machine.Allocators))
		}
		if _, ok := machine.Allocators["glibc"]; !ok {
			t.Error("expected allocator 'glibc' in output")
		}
	})

	t.Run("empty data directory", func(t *testing.T) {
		repoRoot := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repoRoot, "data"), 0o755); err != nil {
			t.Fatal(err)
		}

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}
		if len(result.Machines) != 0 {
			t.Errorf("expected 0 machines, got %d", len(result.Machines))
		}
	})

	t.Run("no data directory", func(t *testing.T) {
		repoRoot := t.TempDir()

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}
		if len(result.Machines) != 0 {
			t.Errorf("expected 0 machines, got %d", len(result.Machines))
		}
	})

	t.Run("commits sorted by date", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestDataWithDate(t, repoRoot, "mesh", "older111", "2024-01-01T00:00:00Z")
		setupTestDataWithDate(t, repoRoot, "mesh", "newer222", "2024-06-01T00:00:00Z")

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		commits := result.Machines["test-machine"].Allocators["mesh"].Commits
		if len(commits) != 2 {
			t.Fatalf("expected 2 commits, got %d", len(commits))
		}
		if commits[0].SHA != "older111" {
			t.Errorf("first commit sha = %q, want %q", commits[0].SHA, "older111")
		}
		if commits[1].SHA != "newer222" {
			t.Errorf("second commit sha = %q, want %q", commits[1].SHA, "newer222")
		}
	})

	t.Run("commits sorted by absolute time across timezones", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestDataWithDates(t, repoRoot, "mesh", "earlier-local", "2024-01-01T00:30:00+02:00", "2024-01-01T00:30:00+02:00")
		setupTestDataWithDates(t, repoRoot, "mesh", "later-utc", "2023-12-31T23:00:00Z", "2023-12-31T23:00:00Z")

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		commits := result.Machines["test-machine"].Allocators["mesh"].Commits
		if len(commits) != 2 {
			t.Fatalf("expected 2 commits, got %d", len(commits))
		}
		if commits[0].SHA != "earlier-local" {
			t.Errorf("first commit sha = %q, want %q", commits[0].SHA, "earlier-local")
		}
		if commits[1].SHA != "later-utc" {
			t.Errorf("second commit sha = %q, want %q", commits[1].SHA, "later-utc")
		}
		if commits[0].Date != "2023-12-31T22:30:00Z" {
			t.Errorf("first commit date = %q, want normalized UTC", commits[0].Date)
		}
	})

	t.Run("falls back to run date when commit date is empty", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestDataWithDates(t, repoRoot, "glibc", "system", "", "2024-03-15T12:00:00Z")

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		commits := result.Machines["test-machine"].Allocators["glibc"].Commits
		if len(commits) != 1 {
			t.Fatalf("expected 1 commit, got %d", len(commits))
		}
		if commits[0].Date != "2024-03-15T12:00:00Z" {
			t.Errorf("commit date = %q, want run date fallback", commits[0].Date)
		}
	})

	t.Run("ignores backup directories ending in .old", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestDataWithDate(t, repoRoot, "mesh", "live111", "2024-03-15T10:00:00Z")
		setupTestDataWithDate(t, repoRoot, "mesh", "stale222", "2024-02-15T10:00:00Z")

		staleDir := filepath.Join(repoRoot, "data", "test-machine", "mesh", "stale222")
		if err := os.Rename(staleDir, staleDir+".old"); err != nil {
			t.Fatalf("renaming stale directory to .old: %v", err)
		}

		out, err := generate(repoRoot)
		if err != nil {
			t.Fatalf("generate: %v", err)
		}

		var result SiteData
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatalf("parsing output JSON: %v", err)
		}

		commits := result.Machines["test-machine"].Allocators["mesh"].Commits
		if len(commits) != 1 {
			t.Fatalf("expected 1 commit after filtering .old dir, got %d", len(commits))
		}
		if commits[0].SHA != "live111" {
			t.Fatalf("remaining commit = %q, want %q", commits[0].SHA, "live111")
		}
	})

	t.Run("fails on incomplete run directory missing bench.txt", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestData(t, repoRoot)

		benchPath := filepath.Join(repoRoot, "data", "test-machine", "mesh", "abc123", "bench.txt")
		if err := os.Remove(benchPath); err != nil {
			t.Fatalf("removing bench.txt: %v", err)
		}

		_, err := generate(repoRoot)
		if err == nil {
			t.Fatal("generate() expected error for incomplete run directory")
		}
		if !strings.Contains(err.Error(), "incomplete run directory") {
			t.Fatalf("error = %v, want incomplete run directory message", err)
		}
	})

	t.Run("fails on metadata path mismatch", func(t *testing.T) {
		repoRoot := t.TempDir()
		setupTestData(t, repoRoot)

		metaPath := filepath.Join(repoRoot, "data", "test-machine", "mesh", "abc123", "metadata.json")
		meta := `{
  "machine_id": "other-machine",
  "cpu": "Test CPU",
  "arch": "amd64",
  "kernel": "6.1.0",
  "hostname": "testhost",
  "ram_gb": 64,
  "allocator": "mesh",
  "commit": "abc123",
  "commit_date": "2024-03-15T10:00:00Z",
  "date": "2024-03-15T12:00:00Z",
  "iterations": 10,
  "cpu_governor": "performance",
  "turbo_boost": false,
  "aslr": false,
  "benchmarks": ["cfrac"]
}
`
		if err := os.WriteFile(metaPath, []byte(meta), 0o644); err != nil {
			t.Fatalf("writing mismatched metadata: %v", err)
		}

		_, err := generate(repoRoot)
		if err == nil {
			t.Fatal("generate() expected error for metadata mismatch")
		}
		if !strings.Contains(err.Error(), "metadata mismatch") {
			t.Fatalf("error = %v, want metadata mismatch message", err)
		}
	})
}

func setupTestData(t *testing.T, repoRoot string) {
	t.Helper()
	setupTestDataWithDate(t, repoRoot, "mesh", "abc123", "2024-03-15T10:00:00Z")
}

func setupExtraAllocator(t *testing.T, repoRoot, allocator, sha string) {
	t.Helper()
	setupTestDataWithDate(t, repoRoot, allocator, sha, "2024-03-15T10:00:00Z")
}

func setupTestDataWithDate(t *testing.T, repoRoot, allocator, sha, date string) {
	t.Helper()
	setupTestDataWithDates(t, repoRoot, allocator, sha, date, "2024-03-15T12:00:00Z")
}

func setupTestDataWithDates(t *testing.T, repoRoot, allocator, sha, commitDate, runDate string) {
	t.Helper()
	dir := filepath.Join(repoRoot, "data", "test-machine", allocator, sha)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	benchTxt := `goos: linux
goarch: amd64
cpu: Test CPU
pkg: alloc-perf-runner/` + allocator + `
BenchmarkCfrac 1 500000000 ns/op 10240 rss-bytes 400000000 user-ns/op 50000000 sys-ns/op 100 page-faults 5000 page-reclaims
`
	if err := os.WriteFile(filepath.Join(dir, "bench.txt"), []byte(benchTxt), 0o644); err != nil {
		t.Fatal(err)
	}

	metadata := `{
  "machine_id": "test-machine",
  "cpu": "Test CPU",
  "arch": "amd64",
  "kernel": "6.1.0",
  "hostname": "testhost",
	  "ram_gb": 64,
	  "allocator": "` + allocator + `",
	  "commit": "` + sha + `",
	  "commit_date": "` + commitDate + `",
	  "date": "` + runDate + `",
	  "iterations": 10,
	  "cpu_governor": "performance",
  "turbo_boost": false,
  "aslr": false,
  "benchmarks": ["cfrac"]
}
`
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte(metadata), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHeadTemplateUsesLocalChartAssets(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	headPath := filepath.Join(repoRoot, "site", "layouts", "partials", "head.html")

	data, err := os.ReadFile(headPath)
	if err != nil {
		t.Fatalf("reading %s: %v", headPath, err)
	}
	content := string(data)
	if strings.Contains(content, "https://cdn.jsdelivr.net/") {
		t.Fatalf("head template should not load chart dependencies from CDN: %s", headPath)
	}
	if !strings.Contains(content, "vendor/chart.umd.min.js") {
		t.Fatalf("head template missing local Chart.js asset include: %s", headPath)
	}
	if !strings.Contains(content, "vendor/chartjs-adapter-date-fns.bundle.min.js") {
		t.Fatalf("head template missing local date adapter asset include: %s", headPath)
	}
}
