package collect

import (
	"fmt"
	"io"
	"strings"
)

type FormatConfig struct {
	GoOS      string
	GoArch    string
	CPU       string
	Allocator string
}

type BenchmarkRun struct {
	Name       string
	Iterations []TimingResult
}

func FormatBenchstat(w io.Writer, cfg FormatConfig, results []BenchmarkRun) error {
	var b strings.Builder

	fmt.Fprintf(&b, "goos: %s\n", cfg.GoOS)
	fmt.Fprintf(&b, "goarch: %s\n", cfg.GoArch)
	fmt.Fprintf(&b, "cpu: %s\n", cfg.CPU)
	fmt.Fprintf(&b, "pkg: alloc-perf-runner/%s\n", cfg.Allocator)
	b.WriteString("Unit rss-bytes assume=nothing better=lower\n")
	b.WriteString("Unit user-ns/op assume=nothing better=lower\n")
	b.WriteString("Unit sys-ns/op assume=nothing better=lower\n")
	b.WriteString("Unit page-faults assume=nothing better=lower\n")
	b.WriteString("Unit page-reclaims assume=nothing better=lower\n")

	for _, run := range results {
		benchName := benchstatName(run.Name)
		for _, iter := range run.Iterations {
			fmt.Fprintf(&b, "Benchmark%s 1 %d ns/op %d rss-bytes %d user-ns/op %d sys-ns/op %d page-faults %d page-reclaims\n",
				benchName, iter.ElapsedNS, iter.RSSB, iter.UserNS, iter.SystemNS, iter.PageFaults, iter.PageReclaims)
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func benchstatName(name string) string {
	parts := strings.Split(name, "-")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}
