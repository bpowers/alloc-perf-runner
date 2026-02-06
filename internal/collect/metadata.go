package collect

import (
	"encoding/json"
	"io"
)

type Metadata struct {
	MachineID   string   `json:"machine_id"`
	CPU         string   `json:"cpu"`
	Arch        string   `json:"arch"`
	Kernel      string   `json:"kernel"`
	Hostname    string   `json:"hostname"`
	RAMGB       int      `json:"ram_gb"`
	Allocator   string   `json:"allocator"`
	Commit      string   `json:"commit"`
	CommitDate  string   `json:"commit_date"`
	Date        string   `json:"date"`
	Iterations  int      `json:"iterations"`
	CPUGovernor string   `json:"cpu_governor"`
	TurboBoost  bool     `json:"turbo_boost"`
	ASLR        bool     `json:"aslr"`
	Benchmarks  []string `json:"benchmarks"`
}

func WriteMetadata(w io.Writer, m *Metadata) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}
