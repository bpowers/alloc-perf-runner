package bench

import (
	"fmt"
	"strings"
	"testing"
)

func TestValidateIterationOutputUsesCustomValidator(t *testing.T) {
	bench := Benchmark{
		Name: "custom",
		Validate: func(iter *IterationResult) error {
			if !strings.Contains(string(iter.Stdout), "ok") {
				return fmt.Errorf("missing ok marker")
			}
			return nil
		},
	}
	iter := &IterationResult{Stdout: []byte("ok")}
	if err := ValidateIterationOutput(bench, iter); err != nil {
		t.Fatalf("ValidateIterationOutput() error = %v", err)
	}

	iter.Stdout = []byte("bad")
	if err := ValidateIterationOutput(bench, iter); err == nil {
		t.Fatal("ValidateIterationOutput() expected custom validation error")
	}
}

func TestValidateIterationOutputDetectsCrashMarkers(t *testing.T) {
	bench := Benchmark{Name: "cfrac"}
	iter := &IterationResult{Stderr: []byte("Segmentation fault")}
	if err := ValidateIterationOutput(bench, iter); err == nil {
		t.Fatal("ValidateIterationOutput() expected crash marker error")
	}
}

func TestValidateIterationOutputAllowsCleanOutput(t *testing.T) {
	bench := Benchmark{Name: "cfrac"}
	iter := &IterationResult{Stdout: []byte("done"), Stderr: []byte("")}
	if err := ValidateIterationOutput(bench, iter); err != nil {
		t.Fatalf("ValidateIterationOutput() unexpected error = %v", err)
	}
}
