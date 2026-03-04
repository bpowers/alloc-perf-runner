package collect

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWriteMetadata(t *testing.T) {
	m := &Metadata{
		MachineID:   "ryzen-9950x",
		CPU:         "AMD Ryzen 9 9950X 16-Core Processor",
		Arch:        "amd64",
		Kernel:      "6.12.0-0.rc5.20241030gitb8a99755a397.fc42.x86_64",
		Hostname:    "benchhost",
		RAMGB:       64,
		NumCPU:      16,
		Nproc:       16,
		Allocator:   "mesh",
		Commit:      "abc123def456",
		CommitDate:  "2024-01-15T10:30:00-05:00",
		Date:        "2024-11-01T14:00:00Z",
		Iterations:  10,
		CPUGovernor: "performance",
		TurboBoost:  false,
		ASLR:        false,
		Benchmarks:  []string{"cfrac", "espresso", "barnes"},
	}

	var buf bytes.Buffer
	if err := WriteMetadata(&buf, m); err != nil {
		t.Fatalf("WriteMetadata() error = %v", err)
	}

	var decoded Metadata
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}

	if decoded.MachineID != m.MachineID {
		t.Errorf("MachineID = %q, want %q", decoded.MachineID, m.MachineID)
	}
	if decoded.Allocator != m.Allocator {
		t.Errorf("Allocator = %q, want %q", decoded.Allocator, m.Allocator)
	}
	if decoded.Iterations != m.Iterations {
		t.Errorf("Iterations = %d, want %d", decoded.Iterations, m.Iterations)
	}
	if decoded.NumCPU != m.NumCPU {
		t.Errorf("NumCPU = %d, want %d", decoded.NumCPU, m.NumCPU)
	}
	if decoded.Nproc != m.Nproc {
		t.Errorf("Nproc = %d, want %d", decoded.Nproc, m.Nproc)
	}
	if len(decoded.Benchmarks) != len(m.Benchmarks) {
		t.Errorf("Benchmarks len = %d, want %d", len(decoded.Benchmarks), len(m.Benchmarks))
	}
}

func TestWriteMetadataDeterministic(t *testing.T) {
	m := &Metadata{
		MachineID:   "test-machine",
		CPU:         "Test CPU",
		Arch:        "amd64",
		Kernel:      "6.12.0",
		Hostname:    "host",
		RAMGB:       32,
		Allocator:   "glibc",
		Commit:      "deadbeef",
		CommitDate:  "2024-01-01T00:00:00Z",
		Date:        "2024-11-01T00:00:00Z",
		Iterations:  5,
		CPUGovernor: "performance",
		TurboBoost:  false,
		ASLR:        false,
		Benchmarks:  []string{"cfrac", "larson"},
	}

	var buf1, buf2 bytes.Buffer
	if err := WriteMetadata(&buf1, m); err != nil {
		t.Fatalf("first WriteMetadata() error = %v", err)
	}
	if err := WriteMetadata(&buf2, m); err != nil {
		t.Fatalf("second WriteMetadata() error = %v", err)
	}

	if buf1.String() != buf2.String() {
		t.Errorf("output is not deterministic:\nfirst:\n%s\nsecond:\n%s", buf1.String(), buf2.String())
	}
}

func TestWriteMetadataIsIndented(t *testing.T) {
	m := &Metadata{
		MachineID: "test",
		Allocator: "glibc",
	}

	var buf bytes.Buffer
	if err := WriteMetadata(&buf, m); err != nil {
		t.Fatalf("WriteMetadata() error = %v", err)
	}

	if !bytes.Contains(buf.Bytes(), []byte("  ")) {
		t.Error("output should be indented")
	}
}
