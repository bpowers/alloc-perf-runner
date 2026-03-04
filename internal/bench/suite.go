package bench

import (
	"fmt"
	"strconv"
)

type Benchmark struct {
	Name              string
	Executable        string
	Args              func(nproc int) []string
	StdinFile         string
	AllocatorSpecific bool
	Validate          func(iter *IterationResult) error
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

var allBenchmarks = []Benchmark{
	{
		Name:       "cfrac",
		Executable: "cfrac",
		Args:       func(nproc int) []string { return []string{"17545186520507317056371138836327483792789528"} },
	},
	{
		Name:       "espresso",
		Executable: "espresso",
		Args: func(nproc int) []string {
			return []string{"third_party/mimalloc-bench/bench/espresso/largest.espresso"}
		},
	},
	{
		Name:       "barnes",
		Executable: "barnes",
		Args:       func(nproc int) []string { return nil },
		StdinFile:  "third_party/mimalloc-bench/bench/barnes/input",
	},
	{
		Name:       "larson",
		Executable: "larson",
		Args:       func(nproc int) []string { return []string{"5", "8", "1000", "5000", "100", "4141", itoa(nproc)} },
	},
	{
		Name:       "alloc-test",
		Executable: "alloc-test",
		Args:       func(nproc int) []string { return []string{itoa(nproc)} },
	},
	{
		Name:       "cache-scratch",
		Executable: "cache-scratch",
		Args:       func(nproc int) []string { return []string{itoa(nproc), "1000", "1", "2000000", itoa(nproc)} },
	},
	{
		Name:       "cache-thrash",
		Executable: "cache-thrash",
		Args:       func(nproc int) []string { return []string{itoa(nproc), "1000", "1", "2000000", itoa(nproc)} },
	},
	{
		Name:       "xmalloc-test",
		Executable: "xmalloc-test",
		Args:       func(nproc int) []string { return []string{"-w", itoa(nproc), "-t", "5", "-s", "64"} },
	},
	{
		Name:       "mstress",
		Executable: "mstress",
		Args:       func(nproc int) []string { return []string{itoa(nproc), "50", "25"} },
	},
	{
		Name:       "rptest",
		Executable: "rptest",
		Args: func(nproc int) []string {
			return []string{itoa(nproc), "0", "1", "2", "500", "1000", "100", "8", "16000"}
		},
	},
	{
		Name:       "sh6bench",
		Executable: "sh6bench",
		Args:       func(nproc int) []string { return []string{"2000000"} },
	},
	{
		Name:       "sh8bench",
		Executable: "sh8bench",
		Args:       func(nproc int) []string { return []string{"2000000", itoa(nproc)} },
	},
	{
		Name:       "malloc-large",
		Executable: "malloc-large",
		Args:       func(nproc int) []string { return nil },
	},
}

var fragmenter = Benchmark{
	Name:              "fragmenter",
	Executable:        "fragmenter",
	Args:              func(nproc int) []string { return nil },
	AllocatorSpecific: true,
}

func DefaultSuite() []Benchmark {
	out := make([]Benchmark, len(allBenchmarks))
	copy(out, allBenchmarks)
	return out
}

func MeshSuite() []Benchmark {
	out := DefaultSuite()
	return append(out, fragmenter)
}

func FilterBenchmarks(suite []Benchmark, names []string) ([]Benchmark, error) {
	if len(names) == 0 {
		return suite, nil
	}

	byName := make(map[string]Benchmark, len(suite))
	for _, b := range suite {
		byName[b.Name] = b
	}

	out := make([]Benchmark, 0, len(names))
	for _, name := range names {
		b, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown benchmark %q", name)
		}
		out = append(out, b)
	}
	return out, nil
}
