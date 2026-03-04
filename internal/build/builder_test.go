package build

import (
	"context"
	"testing"
)

func TestGlibcBuilderName(t *testing.T) {
	b := &GlibcBuilder{}
	if got := b.Name(); got != "glibc" {
		t.Errorf("Name() = %q, want %q", got, "glibc")
	}
}

func TestGlibcBuilderBuild(t *testing.T) {
	b := &GlibcBuilder{}
	result, err := b.Build(context.Background(), "anything")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if result.SharedLib != "" {
		t.Errorf("SharedLib = %q, want empty string", result.SharedLib)
	}
	if len(result.ExtraBinaries) != 0 {
		t.Errorf("ExtraBinaries = %v, want empty", result.ExtraBinaries)
	}
	if result.CommitSHA != "" {
		t.Errorf("CommitSHA = %q, want empty string", result.CommitSHA)
	}
	if !result.CommitDate.IsZero() {
		t.Errorf("CommitDate = %v, want zero", result.CommitDate)
	}
	if result.BuildConfig != "system allocator (no build)" {
		t.Errorf("BuildConfig = %q, want %q", result.BuildConfig, "system allocator (no build)")
	}
	if result.Cleanup == nil {
		t.Fatal("Cleanup should not be nil")
	}
	// Cleanup should be safe to call
	result.Cleanup()
	result.Cleanup()
}
