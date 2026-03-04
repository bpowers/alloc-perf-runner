package bench

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildArgs(t *testing.T) {
	cfg := RunConfig{
		BenchDir: "/build/mimalloc-bench",
		RepoRoot: "/repo",
		Nproc:    8,
	}

	t.Run("cfrac", func(t *testing.T) {
		bench := Benchmark{
			Name:       "cfrac",
			Executable: "cfrac",
			Args:       func(nproc int) []string { return []string{"17545186520507317056371138836327483792789528"} },
		}
		got := buildArgs(cfg, bench, "/build/mimalloc-bench/cfrac")
		want := []string{"-f", timeFormat, "/build/mimalloc-bench/cfrac", "17545186520507317056371138836327483792789528"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("espresso resolves path", func(t *testing.T) {
		bench := Benchmark{
			Name:       "espresso",
			Executable: "espresso",
			Args: func(nproc int) []string {
				return []string{"third_party/mimalloc-bench/bench/espresso/largest.espresso"}
			},
		}
		got := buildArgs(cfg, bench, "/build/mimalloc-bench/espresso")
		want := []string{"-f", timeFormat, "/build/mimalloc-bench/espresso", "/repo/third_party/mimalloc-bench/bench/espresso/largest.espresso"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("larson with nproc", func(t *testing.T) {
		bench := Benchmark{
			Name:       "larson",
			Executable: "larson",
			Args:       func(nproc int) []string { return []string{"5", "8", "1000", "5000", "100", "4141", itoa(nproc)} },
		}
		got := buildArgs(cfg, bench, "/build/mimalloc-bench/larson")
		want := []string{"-f", timeFormat, "/build/mimalloc-bench/larson", "5", "8", "1000", "5000", "100", "4141", "8"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("no args", func(t *testing.T) {
		bench := Benchmark{
			Name:       "malloc-large",
			Executable: "malloc-large",
			Args:       func(nproc int) []string { return nil },
		}
		got := buildArgs(cfg, bench, "/build/mimalloc-bench/malloc-large")
		want := []string{"-f", timeFormat, "/build/mimalloc-bench/malloc-large"}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

func TestBuildEnv(t *testing.T) {
	t.Run("with shared lib", func(t *testing.T) {
		t.Setenv("LD_PRELOAD", "/tmp/old-preload.so")
		t.Setenv("MALLOCSTATS", "1")
		t.Setenv("MIMALLOC_VERBOSE", "1")
		t.Setenv("MESH_DIAG", "1")
		t.Setenv("TCMALLOC_SAMPLE_PARAMETER", "1")
		t.Setenv("JE_MALLOC_CONF", "junk")
		t.Setenv("LANG", "fr_FR.UTF-8")
		t.Setenv("LC_ALL", "fr_FR.UTF-8")

		env := buildEnv("/path/to/libmesh.so")

		envMap := envAsMap(env)
		if envMap["LD_PRELOAD"] != "/path/to/libmesh.so" {
			t.Fatalf("LD_PRELOAD = %q, want %q", envMap["LD_PRELOAD"], "/path/to/libmesh.so")
		}
		if envMap["LC_ALL"] != "C" {
			t.Fatalf("LC_ALL = %q, want %q", envMap["LC_ALL"], "C")
		}
		if envMap["LANG"] != "C" {
			t.Fatalf("LANG = %q, want %q", envMap["LANG"], "C")
		}

		for _, key := range []string{"MALLOCSTATS", "MIMALLOC_VERBOSE", "MESH_DIAG", "TCMALLOC_SAMPLE_PARAMETER", "JE_MALLOC_CONF"} {
			if _, ok := envMap[key]; ok {
				t.Errorf("%s should be removed from env", key)
			}
		}
	})

	t.Run("without shared lib", func(t *testing.T) {
		t.Setenv("LD_PRELOAD", "/tmp/old-preload.so")
		env := buildEnv("")
		envMap := envAsMap(env)
		if _, ok := envMap["LD_PRELOAD"]; ok {
			t.Error("LD_PRELOAD should not be set when SharedLib is empty")
		}
		if envMap["LC_ALL"] != "C" {
			t.Fatalf("LC_ALL = %q, want %q", envMap["LC_ALL"], "C")
		}
		if envMap["LANG"] != "C" {
			t.Fatalf("LANG = %q, want %q", envMap["LANG"], "C")
		}
	})
}

func envAsMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		m[k] = v
	}
	return m
}

func TestExtractTimeOutput(t *testing.T) {
	tests := []struct {
		name     string
		stderr   string
		wantTime string
		wantRest string
	}{
		{
			name:     "time output only",
			stderr:   "1.23 12345 1.01 0.20 100 5000\n",
			wantTime: "1.23 12345 1.01 0.20 100 5000",
			wantRest: "",
		},
		{
			name:     "benchmark output then time",
			stderr:   "some benchmark output\nmore output\n1.23 12345 1.01 0.20 100 5000\n",
			wantTime: "1.23 12345 1.01 0.20 100 5000",
			wantRest: "some benchmark output\nmore output",
		},
		{
			name:     "no time output",
			stderr:   "just some benchmark output\n",
			wantTime: "",
			wantRest: "just some benchmark output",
		},
		{
			name:     "empty stderr",
			stderr:   "",
			wantTime: "",
			wantRest: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotTime, gotRest := extractTimeOutput(tt.stderr)
			if gotTime != tt.wantTime {
				t.Errorf("timeLine = %q, want %q", gotTime, tt.wantTime)
			}
			if gotRest != tt.wantRest {
				t.Errorf("rest = %q, want %q", gotRest, tt.wantRest)
			}
		})
	}
}
