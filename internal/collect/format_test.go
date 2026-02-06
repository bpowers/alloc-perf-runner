package collect

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBenchstatName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"cfrac", "Cfrac"},
		{"alloc-test", "AllocTest"},
		{"cache-scratch", "CacheScratch"},
		{"malloc-large", "MallocLarge"},
		{"sh6bench", "Sh6bench"},
		{"xmalloc-test", "XmallocTest"},
		{"mstress", "Mstress"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := benchstatName(tt.input); got != tt.want {
				t.Errorf("benchstatName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatBenchstat(t *testing.T) {
	cfg := FormatConfig{
		GoOS:      "linux",
		GoArch:    "amd64",
		CPU:       "AMD Ryzen 9 9950X 16-Core Processor",
		Allocator: "mesh",
	}

	results := []BenchmarkRun{
		{
			Name: "cfrac",
			Iterations: []TimingResult{
				{ElapsedNS: 1234000000, RSSB: 12345000, UserNS: 1010000000, SystemNS: 200000000, PageFaults: 100, PageReclaims: 5000},
				{ElapsedNS: 1240000000, RSSB: 12346000, UserNS: 1015000000, SystemNS: 198000000, PageFaults: 101, PageReclaims: 5010},
			},
		},
		{
			Name: "alloc-test",
			Iterations: []TimingResult{
				{ElapsedNS: 500000000, RSSB: 8000000, UserNS: 450000000, SystemNS: 50000000, PageFaults: 10, PageReclaims: 2000},
			},
		},
	}

	var buf bytes.Buffer
	if err := FormatBenchstat(&buf, cfg, results); err != nil {
		t.Fatalf("FormatBenchstat() error = %v", err)
	}

	golden := filepath.Join("testdata", "bench_golden.txt")
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("reading golden file: %v", err)
	}

	if buf.String() != string(want) {
		t.Errorf("output does not match golden file.\ngot:\n%s\nwant:\n%s", buf.String(), string(want))
	}
}

func TestFormatBenchstatEmpty(t *testing.T) {
	cfg := FormatConfig{
		GoOS:      "linux",
		GoArch:    "amd64",
		CPU:       "Test CPU",
		Allocator: "glibc",
	}

	var buf bytes.Buffer
	if err := FormatBenchstat(&buf, cfg, nil); err != nil {
		t.Fatalf("FormatBenchstat() error = %v", err)
	}

	got := buf.String()
	if !bytes.Contains([]byte(got), []byte("goos: linux")) {
		t.Error("missing goos header")
	}
	if !bytes.Contains([]byte(got), []byte("pkg: alloc-perf-runner/glibc")) {
		t.Error("missing pkg header")
	}
	if bytes.Contains([]byte(got), []byte("Benchmark")) {
		t.Error("should have no benchmark lines for empty results")
	}
}
