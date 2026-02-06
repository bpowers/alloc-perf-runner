package machine

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCollect(t *testing.T) {
	info, err := Collect()
	if err != nil {
		t.Fatalf("Collect(): %v", err)
	}
	if info.CPU == "" {
		t.Error("CPU is empty")
	}
	if info.Arch == "" {
		t.Error("Arch is empty")
	}
	if info.Kernel == "" {
		t.Error("Kernel is empty")
	}
	if info.Hostname == "" {
		t.Error("Hostname is empty")
	}
	if info.RAMGB <= 0 {
		t.Errorf("RAMGB = %d, want > 0", info.RAMGB)
	}
	if info.NumCPU <= 0 {
		t.Errorf("NumCPU = %d, want > 0", info.NumCPU)
	}
	if info.GoOS != runtime.GOOS {
		t.Errorf("GoOS = %q, want %q", info.GoOS, runtime.GOOS)
	}
	if info.GoArch != runtime.GOARCH {
		t.Errorf("GoArch = %q, want %q", info.GoArch, runtime.GOARCH)
	}
}

func TestParseCPUModel(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name: "amd",
			content: `processor	: 0
vendor_id	: AuthenticAMD
cpu family	: 25
model		: 97
model name	: AMD Ryzen 9 9950X 16-Core Processor
stepping	: 2
microcode	: 0xa601206
cpu MHz		: 4300.000
processor	: 1
vendor_id	: AuthenticAMD
model name	: AMD Ryzen 9 9950X 16-Core Processor
`,
			want: "AMD Ryzen 9 9950X 16-Core Processor",
		},
		{
			name: "intel",
			content: `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Core(TM) i9-13900K
stepping	: 1
`,
			want: "Intel(R) Core(TM) i9-13900K",
		},
		{
			name: "no model name",
			content: `processor	: 0
vendor_id	: AuthenticAMD
cpu family	: 25
`,
			want: "",
		},
		{
			name: "empty file",
			content: "",
			want:    "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseCPUModel(tt.content)
			if got != tt.want {
				t.Errorf("parseCPUModel() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseMemTotal(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
		wantErr bool
	}{
		{
			name: "64GB",
			content: `MemTotal:       65536000 kB
MemFree:        32768000 kB
MemAvailable:   50000000 kB
`,
			want: 62,
		},
		{
			name: "128GB",
			content: `MemTotal:       131072000 kB
MemFree:         1024000 kB
`,
			want: 125,
		},
		{
			name:    "missing memtotal",
			content: "MemFree:  1024000 kB\n",
			wantErr: true,
		},
		{
			name:    "empty",
			content: "",
			wantErr: true,
		},
		{
			name:    "malformed value",
			content: "MemTotal:       notanumber kB\n",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseMemTotalGB(tt.content)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseMemTotalGB() err = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("parseMemTotalGB() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCollectWithProcPaths(t *testing.T) {
	dir := t.TempDir()

	cpuinfo := filepath.Join(dir, "cpuinfo")
	meminfo := filepath.Join(dir, "meminfo")

	os.WriteFile(cpuinfo, []byte(`processor	: 0
model name	: Test CPU Model X
`), 0o644)

	os.WriteFile(meminfo, []byte(`MemTotal:       32768000 kB
MemFree:         1024000 kB
`), 0o644)

	info, err := collectWithPaths(cpuinfo, meminfo)
	if err != nil {
		t.Fatalf("collectWithPaths(): %v", err)
	}

	if info.CPU != "Test CPU Model X" {
		t.Errorf("CPU = %q, want %q", info.CPU, "Test CPU Model X")
	}
	if info.RAMGB != 31 {
		t.Errorf("RAMGB = %d, want 31", info.RAMGB)
	}
	if info.NumCPU != runtime.NumCPU() {
		t.Errorf("NumCPU = %d, want %d", info.NumCPU, runtime.NumCPU())
	}
}
