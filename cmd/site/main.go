package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bpowers/alloc-perf-runner/internal/config"
)

type SiteData struct {
	Machines map[string]*MachineData `json:"machines"`
}

type MachineData struct {
	Allocators map[string]*AllocatorData `json:"allocators"`
}

type AllocatorData struct {
	Commits []CommitData `json:"commits"`
}

type CommitData struct {
	SHA        string          `json:"sha"`
	Date       string          `json:"date"`
	Benchmarks json.RawMessage `json:"benchmarks"`
	sortDate   time.Time       `json:"-"`
}

type metadataFile struct {
	MachineID  string `json:"machine_id"`
	Commit     string `json:"commit"`
	CommitDate string `json:"commit_date"`
	Date       string `json:"date"`
	Allocator  string `json:"allocator"`
}

func main() {
	if len(os.Args) < 2 || os.Args[1] != "generate" {
		fmt.Fprintf(os.Stderr, "usage: site generate\n")
		os.Exit(1)
	}

	repoRoot, err := config.FindRepoRoot(mustGetwd())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	output, err := generate(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	outPath := filepath.Join(repoRoot, "site", "data", "benchmarks.json")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "error: creating output directory: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(outPath, []byte(output), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "error: writing %s: %v\n", outPath, err)
		os.Exit(1)
	}

	fmt.Printf("wrote %s\n", outPath)
}

func generate(repoRoot string) (string, error) {
	dataDir := filepath.Join(repoRoot, "data")

	result := &SiteData{
		Machines: make(map[string]*MachineData),
	}

	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		return marshalDeterministic(result)
	}

	machineEntries, err := os.ReadDir(dataDir)
	if err != nil {
		return "", fmt.Errorf("reading data directory: %w", err)
	}

	for _, machineEntry := range machineEntries {
		if !machineEntry.IsDir() {
			continue
		}
		machineID := machineEntry.Name()

		allocEntries, err := os.ReadDir(filepath.Join(dataDir, machineID))
		if err != nil {
			return "", fmt.Errorf("reading machine directory %s: %w", machineID, err)
		}

		for _, allocEntry := range allocEntries {
			if !allocEntry.IsDir() {
				continue
			}
			allocator := allocEntry.Name()

			commitEntries, err := os.ReadDir(filepath.Join(dataDir, machineID, allocator))
			if err != nil {
				return "", fmt.Errorf("reading allocator directory %s/%s: %w", machineID, allocator, err)
			}

			for _, commitEntry := range commitEntries {
				if !commitEntry.IsDir() {
					continue
				}
				if shouldSkipCommitDir(commitEntry.Name()) {
					continue
				}
				commitDir := filepath.Join(dataDir, machineID, allocator, commitEntry.Name())

				metaPath := filepath.Join(commitDir, "metadata.json")
				benchPath := filepath.Join(commitDir, "bench.txt")

				if _, err := os.Stat(metaPath); err != nil {
					if os.IsNotExist(err) {
						return "", fmt.Errorf("incomplete run directory %s: missing metadata.json", commitDir)
					}
					return "", fmt.Errorf("stating %s: %w", metaPath, err)
				}
				if _, err := os.Stat(benchPath); err != nil {
					if os.IsNotExist(err) {
						return "", fmt.Errorf("incomplete run directory %s: missing bench.txt", commitDir)
					}
					return "", fmt.Errorf("stating %s: %w", benchPath, err)
				}

				metaData, err := os.ReadFile(metaPath)
				if err != nil {
					return "", fmt.Errorf("reading %s: %w", metaPath, err)
				}

				var meta metadataFile
				if err := json.Unmarshal(metaData, &meta); err != nil {
					return "", fmt.Errorf("parsing %s: %w", metaPath, err)
				}
				if err := validateMetadataPath(metaPath, meta, machineID, allocator, commitEntry.Name()); err != nil {
					return "", err
				}
				commitTime, err := effectiveCommitTime(metaPath, meta)
				if err != nil {
					return "", err
				}

				benchData, err := os.ReadFile(benchPath)
				if err != nil {
					return "", fmt.Errorf("reading %s: %w", benchPath, err)
				}

				benchmarks := parseBenchTxt(string(benchData))
				benchJSON, err := json.Marshal(benchmarks)
				if err != nil {
					return "", fmt.Errorf("marshaling benchmarks from %s: %w", benchPath, err)
				}

				if result.Machines[machineID] == nil {
					result.Machines[machineID] = &MachineData{
						Allocators: make(map[string]*AllocatorData),
					}
				}
				if result.Machines[machineID].Allocators[allocator] == nil {
					result.Machines[machineID].Allocators[allocator] = &AllocatorData{}
				}

				result.Machines[machineID].Allocators[allocator].Commits = append(
					result.Machines[machineID].Allocators[allocator].Commits,
					CommitData{
						SHA:        meta.Commit,
						Date:       commitTime.Format(time.RFC3339),
						Benchmarks: benchJSON,
						sortDate:   commitTime,
					},
				)
			}
		}
	}

	for _, machineData := range result.Machines {
		for _, allocData := range machineData.Allocators {
			sort.Slice(allocData.Commits, func(i, j int) bool {
				if allocData.Commits[i].sortDate.Equal(allocData.Commits[j].sortDate) {
					return allocData.Commits[i].SHA < allocData.Commits[j].SHA
				}
				return allocData.Commits[i].sortDate.Before(allocData.Commits[j].sortDate)
			})
		}
	}

	return marshalDeterministic(result)
}

func shouldSkipCommitDir(name string) bool {
	return strings.HasSuffix(name, ".old")
}

type benchResult struct {
	Name  string   `json:"name"`
	Lines []string `json:"lines"`
}

func parseBenchTxt(content string) []benchResult {
	var results []benchResult
	byName := make(map[string]int)

	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		name := strings.TrimPrefix(fields[0], "Benchmark")

		idx, ok := byName[name]
		if !ok {
			idx = len(results)
			byName[name] = idx
			results = append(results, benchResult{Name: name})
		}
		results[idx].Lines = append(results[idx].Lines, line)
	}

	return results
}

func effectiveCommitTime(metaPath string, meta metadataFile) (time.Time, error) {
	raw := strings.TrimSpace(meta.CommitDate)
	if raw == "" {
		raw = strings.TrimSpace(meta.Date)
	}
	if raw == "" {
		return time.Time{}, fmt.Errorf("%s: both commit_date and date are empty", metaPath)
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parsing timestamp %q in %s: %w", raw, metaPath, err)
	}
	return t.UTC(), nil
}

func validateMetadataPath(metaPath string, meta metadataFile, machineID, allocator, commitDir string) error {
	metaMachine := strings.TrimSpace(meta.MachineID)
	metaAllocator := strings.TrimSpace(meta.Allocator)
	metaCommit := strings.TrimSpace(meta.Commit)

	if metaMachine == "" || metaAllocator == "" || metaCommit == "" {
		return fmt.Errorf("%s: metadata mismatch: machine_id/allocator/commit must be non-empty", metaPath)
	}
	if metaMachine != machineID || metaAllocator != allocator || metaCommit != commitDir {
		return fmt.Errorf("%s: metadata mismatch: path is %s/%s/%s but metadata is %s/%s/%s", metaPath, machineID, allocator, commitDir, metaMachine, metaAllocator, metaCommit)
	}
	return nil
}

func marshalDeterministic(data *SiteData) (string, error) {
	buf, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshaling site data: %w", err)
	}
	return string(buf) + "\n", nil
}

func mustGetwd() string {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: getting working directory: %v\n", err)
		os.Exit(1)
	}
	return dir
}
