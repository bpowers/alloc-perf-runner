package collect

import (
	"encoding/json"
	"io"
)

type Metadata struct {
	MachineID           string   `json:"machine_id"`
	CPU                 string   `json:"cpu"`
	Arch                string   `json:"arch"`
	Kernel              string   `json:"kernel"`
	Hostname            string   `json:"hostname"`
	RAMGB               int      `json:"ram_gb"`
	NumCPU              int      `json:"num_cpu"`
	Nproc               int      `json:"nproc"`
	Allocator           string   `json:"allocator"`
	Commit              string   `json:"commit"`
	CommitDate          string   `json:"commit_date"`
	Date                string   `json:"date"`
	Iterations          int      `json:"iterations"`
	CPUGovernor         string   `json:"cpu_governor"`
	TurboBoost          bool     `json:"turbo_boost"`
	ASLR                bool     `json:"aslr"`
	GoVersion           string   `json:"go_version,omitempty"`
	RunnerCommit        string   `json:"runner_commit,omitempty"`
	RunnerDirty         bool     `json:"runner_dirty,omitempty"`
	MimallocBenchCommit string   `json:"mimalloc_bench_commit,omitempty"`
	Compiler            string   `json:"compiler,omitempty"`
	BazelVersion        string   `json:"bazel_version,omitempty"`
	CMakeVersion        string   `json:"cmake_version,omitempty"`
	GNUTimeVersion      string   `json:"gnu_time_version,omitempty"`
	BuildConfig         string   `json:"build_config,omitempty"`
	Benchmarks          []string `json:"benchmarks"`
}

func WriteMetadata(w io.Writer, m *Metadata) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}
