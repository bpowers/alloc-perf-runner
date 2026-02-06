package machine

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type Info struct {
	CPU      string
	Arch     string
	Kernel   string
	Hostname string
	RAMGB    int
	NumCPU   int
	GoOS     string
	GoArch   string
}

func Collect() (*Info, error) {
	return collectWithPaths("/proc/cpuinfo", "/proc/meminfo")
}

func collectWithPaths(cpuinfoPath, meminfoPath string) (*Info, error) {
	cpuinfoData, err := os.ReadFile(cpuinfoPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", cpuinfoPath, err)
	}

	meminfoData, err := os.ReadFile(meminfoPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", meminfoPath, err)
	}

	ramGB, err := parseMemTotalGB(string(meminfoData))
	if err != nil {
		return nil, fmt.Errorf("parsing memory info: %w", err)
	}

	hostname, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("getting hostname: %w", err)
	}

	return &Info{
		CPU:      parseCPUModel(string(cpuinfoData)),
		Arch:     runtime.GOARCH,
		Kernel:   kernelVersion(),
		Hostname: hostname,
		RAMGB:    ramGB,
		NumCPU:   runtime.NumCPU(),
		GoOS:     runtime.GOOS,
		GoArch:   runtime.GOARCH,
	}, nil
}

func parseCPUModel(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "model name") {
			if _, value, ok := strings.Cut(line, ":"); ok {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func parseMemTotalGB(content string) (int, error) {
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return 0, fmt.Errorf("malformed MemTotal line: %q", line)
			}
			kb, err := strconv.ParseInt(fields[1], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("parsing MemTotal value %q: %w", fields[1], err)
			}
			return int(kb / (1024 * 1024)), nil
		}
	}
	return 0, fmt.Errorf("MemTotal not found in meminfo")
}

func kernelVersion() string {
	var uname syscall.Utsname
	if err := syscall.Uname(&uname); err != nil {
		return ""
	}
	return int8ToString(uname.Release[:])
}

func int8ToString(b []int8) string {
	buf := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		buf = append(buf, byte(c))
	}
	return string(buf)
}
