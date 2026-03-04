package bench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildProvenanceRoundTrip(t *testing.T) {
	buildDir := t.TempDir()
	want := &BuildProvenance{
		MimallocBenchCommit: "0123456789abcdef0123456789abcdef01234567",
		BuiltAt:             "2026-03-01T12:00:00Z",
	}

	if err := WriteBuildProvenance(buildDir, want); err != nil {
		t.Fatalf("WriteBuildProvenance() error = %v", err)
	}

	got, err := ReadBuildProvenance(buildDir)
	if err != nil {
		t.Fatalf("ReadBuildProvenance() error = %v", err)
	}
	if got.MimallocBenchCommit != want.MimallocBenchCommit {
		t.Fatalf("MimallocBenchCommit = %q, want %q", got.MimallocBenchCommit, want.MimallocBenchCommit)
	}
	if got.BuiltAt != want.BuiltAt {
		t.Fatalf("BuiltAt = %q, want %q", got.BuiltAt, want.BuiltAt)
	}
}

func TestReadBuildProvenanceMissingFile(t *testing.T) {
	buildDir := t.TempDir()
	if _, err := ReadBuildProvenance(buildDir); err == nil {
		t.Fatal("ReadBuildProvenance() expected error for missing provenance file")
	}
}

func TestReadBuildProvenanceRejectsEmptyCommit(t *testing.T) {
	buildDir := t.TempDir()
	path := filepath.Join(buildDir, buildProvenanceFile)
	content, err := json.Marshal(&BuildProvenance{BuiltAt: "2026-03-01T12:00:00Z"})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	if _, err := ReadBuildProvenance(buildDir); err == nil {
		t.Fatal("ReadBuildProvenance() expected error for empty commit")
	}
}
