package bench

import (
	"fmt"
	"strings"
)

var crashMarkers = []string{
	"segmentation fault",
	"assertion failed",
	"addresssanitizer",
	"threadsanitizer",
	"double free",
	"invalid pointer",
	"fatal error",
}

func ValidateIterationOutput(bench Benchmark, iter *IterationResult) error {
	if iter == nil {
		return fmt.Errorf("benchmark %s: iteration result is nil", bench.Name)
	}
	if bench.Validate != nil {
		if err := bench.Validate(iter); err != nil {
			return fmt.Errorf("benchmark %s output validation failed: %w", bench.Name, err)
		}
		return nil
	}

	combined := strings.ToLower(string(iter.Stdout) + "\n" + string(iter.Stderr))
	for _, marker := range crashMarkers {
		if strings.Contains(combined, marker) {
			return fmt.Errorf("benchmark %s output contains crash marker %q", bench.Name, marker)
		}
	}
	return nil
}
