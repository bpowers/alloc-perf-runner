package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const buildProvenanceFile = "build_provenance.json"

type BuildProvenance struct {
	MimallocBenchCommit string `json:"mimalloc_bench_commit"`
	BuiltAt             string `json:"built_at"`
}

func WriteBuildProvenance(buildDir string, p *BuildProvenance) error {
	if p == nil {
		return fmt.Errorf("build provenance is nil")
	}
	if strings.TrimSpace(p.MimallocBenchCommit) == "" {
		return fmt.Errorf("mimalloc-bench commit is empty")
	}

	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling build provenance: %w", err)
	}
	data = append(data, '\n')

	path := filepath.Join(buildDir, buildProvenanceFile)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing build provenance %s: %w", path, err)
	}
	return nil
}

func ReadBuildProvenance(buildDir string) (*BuildProvenance, error) {
	path := filepath.Join(buildDir, buildProvenanceFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading build provenance %s: %w", path, err)
	}

	var p BuildProvenance
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parsing build provenance %s: %w", path, err)
	}
	if strings.TrimSpace(p.MimallocBenchCommit) == "" {
		return nil, fmt.Errorf("build provenance %s has empty mimalloc_bench_commit", path)
	}
	return &p, nil
}
