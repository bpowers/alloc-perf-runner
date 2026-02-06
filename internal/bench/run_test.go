package bench

import (
	"slices"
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
		env := buildEnv("/path/to/libmesh.so")
		found := false
		for _, e := range env {
			if e == "LD_PRELOAD=/path/to/libmesh.so" {
				found = true
				break
			}
		}
		if !found {
			t.Error("LD_PRELOAD not found in env")
		}
	})

	t.Run("without shared lib", func(t *testing.T) {
		env := buildEnv("")
		for _, e := range env {
			if len(e) > 10 && e[:11] == "LD_PRELOAD=" {
				t.Error("LD_PRELOAD should not be set when SharedLib is empty")
			}
		}
	})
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
