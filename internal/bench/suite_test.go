package bench

import (
	"slices"
	"testing"
)

func TestDefaultSuiteCount(t *testing.T) {
	suite := DefaultSuite()
	if got := len(suite); got != 13 {
		t.Errorf("DefaultSuite() has %d benchmarks, want 13", got)
	}
}

func TestDefaultSuiteNoAllocatorSpecific(t *testing.T) {
	for _, b := range DefaultSuite() {
		if b.AllocatorSpecific {
			t.Errorf("DefaultSuite() includes allocator-specific benchmark %q", b.Name)
		}
	}
}

func TestMeshSuiteIncludesFragmenter(t *testing.T) {
	suite := MeshSuite()
	found := slices.ContainsFunc(suite, func(b Benchmark) bool {
		return b.Name == "fragmenter"
	})
	if !found {
		t.Error("MeshSuite() does not include fragmenter")
	}
}

func TestMeshSuiteCount(t *testing.T) {
	suite := MeshSuite()
	if got := len(suite); got != 14 {
		t.Errorf("MeshSuite() has %d benchmarks, want 14", got)
	}
}

func TestDefaultSuiteReturnsCopy(t *testing.T) {
	s1 := DefaultSuite()
	s2 := DefaultSuite()
	s1[0].Name = "modified"
	if s2[0].Name == "modified" {
		t.Error("DefaultSuite() returns shared slice, not a copy")
	}
}

func TestFilterBenchmarks(t *testing.T) {
	suite := DefaultSuite()

	t.Run("empty filter returns all", func(t *testing.T) {
		got, err := FilterBenchmarks(suite, nil)
		if err != nil {
			t.Fatalf("FilterBenchmarks() error = %v", err)
		}
		if len(got) != len(suite) {
			t.Errorf("got %d benchmarks, want %d", len(got), len(suite))
		}
	})

	t.Run("single filter", func(t *testing.T) {
		got, err := FilterBenchmarks(suite, []string{"cfrac"})
		if err != nil {
			t.Fatalf("FilterBenchmarks() error = %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("got %d benchmarks, want 1", len(got))
		}
		if got[0].Name != "cfrac" {
			t.Errorf("got benchmark %q, want %q", got[0].Name, "cfrac")
		}
	})

	t.Run("multiple filters", func(t *testing.T) {
		got, err := FilterBenchmarks(suite, []string{"cfrac", "larson", "mstress"})
		if err != nil {
			t.Fatalf("FilterBenchmarks() error = %v", err)
		}
		if len(got) != 3 {
			t.Fatalf("got %d benchmarks, want 3", len(got))
		}
		names := []string{got[0].Name, got[1].Name, got[2].Name}
		want := []string{"cfrac", "larson", "mstress"}
		if !slices.Equal(names, want) {
			t.Errorf("got %v, want %v", names, want)
		}
	})

	t.Run("unknown benchmark", func(t *testing.T) {
		_, err := FilterBenchmarks(suite, []string{"nonexistent"})
		if err == nil {
			t.Error("FilterBenchmarks() expected error for unknown benchmark")
		}
	})
}

func TestBenchmarkArgs(t *testing.T) {
	nproc := 16

	tests := []struct {
		name string
		want []string
	}{
		{"cfrac", []string{"17545186520507317056371138836327483792789528"}},
		{"espresso", []string{"third_party/mimalloc-bench/bench/espresso/largest.espresso"}},
		{"barnes", nil},
		{"larson", []string{"5", "8", "1000", "5000", "100", "4141", "16"}},
		{"alloc-test", []string{"16"}},
		{"cache-scratch", []string{"16", "1000", "1", "2000000", "16"}},
		{"cache-thrash", []string{"16", "1000", "1", "2000000", "16"}},
		{"xmalloc-test", []string{"-w", "16", "-t", "5", "-s", "64"}},
		{"mstress", []string{"16", "50", "25"}},
		{"rptest", []string{"16", "0", "1", "2", "500", "1000", "100", "8", "16000"}},
		{"sh6bench", []string{"2000000"}},
		{"sh8bench", []string{"2000000", "16"}},
		{"malloc-large", nil},
	}

	suite := DefaultSuite()
	byName := make(map[string]Benchmark, len(suite))
	for _, b := range suite {
		byName[b.Name] = b
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, ok := byName[tt.name]
			if !ok {
				t.Fatalf("benchmark %q not found in DefaultSuite", tt.name)
			}
			got := b.Args(nproc)
			if !slices.Equal(got, tt.want) {
				t.Errorf("Args(%d) = %v, want %v", nproc, got, tt.want)
			}
		})
	}
}

func TestBarnesHasStdinFile(t *testing.T) {
	for _, b := range DefaultSuite() {
		if b.Name == "barnes" {
			if b.StdinFile != "third_party/mimalloc-bench/bench/barnes/input" {
				t.Errorf("barnes StdinFile = %q, want %q", b.StdinFile, "third_party/mimalloc-bench/bench/barnes/input")
			}
			return
		}
	}
	t.Fatal("barnes not found in DefaultSuite")
}

func TestEspressoArgUsesAbsolutePath(t *testing.T) {
	for _, b := range DefaultSuite() {
		if b.Name == "espresso" {
			args := b.Args(1)
			if len(args) != 1 {
				t.Fatalf("espresso args len = %d, want 1", len(args))
			}
			if args[0] != "third_party/mimalloc-bench/bench/espresso/largest.espresso" {
				t.Errorf("espresso arg = %q", args[0])
			}
			return
		}
	}
	t.Fatal("espresso not found in DefaultSuite")
}

func TestFragmenterIsAllocatorSpecific(t *testing.T) {
	for _, b := range MeshSuite() {
		if b.Name == "fragmenter" {
			if !b.AllocatorSpecific {
				t.Error("fragmenter should be allocator-specific")
			}
			return
		}
	}
	t.Fatal("fragmenter not found in MeshSuite")
}
