package bench

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type RunConfig struct {
	BenchDir  string
	RepoRoot  string
	SharedLib string
	Timeout   time.Duration
	Nproc     int
}

type IterationResult struct {
	BenchmarkName string
	TimeOutput    string
	Stdout        []byte
	Stderr        []byte
}

const timeFormat = "%e %M %U %S %F %R"
const processTerminationGrace = 2 * time.Second

func RunIteration(ctx context.Context, cfg RunConfig, bench Benchmark) (*IterationResult, error) {
	executable := filepath.Join(cfg.BenchDir, bench.Executable)

	args := buildArgs(cfg, bench, executable)
	cmdCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()

	cmd := exec.Command("/usr/bin/time", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	tmpDir, err := os.MkdirTemp("", "bench-run-*")
	if err != nil {
		return nil, fmt.Errorf("creating temp dir for benchmark %s: %w", bench.Name, err)
	}
	defer os.RemoveAll(tmpDir)

	cmd.Dir = tmpDir
	cmd.Env = buildEnv(cfg.SharedLib)

	if bench.StdinFile != "" {
		stdinPath := filepath.Join(cfg.RepoRoot, bench.StdinFile)
		f, err := os.Open(stdinPath)
		if err != nil {
			return nil, fmt.Errorf("opening stdin file for %s: %w", bench.Name, err)
		}
		defer f.Close()
		cmd.Stdin = f
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := runCommandWithTimeout(cmdCtx, cmd, processTerminationGrace); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("benchmark %s timed out after %s", bench.Name, cfg.Timeout)
		}
		if errors.Is(err, context.Canceled) {
			return nil, fmt.Errorf("benchmark %s canceled: %w", bench.Name, err)
		}
		return nil, fmt.Errorf("running benchmark %s: %w\nstderr: %s", bench.Name, err, stderr.String())
	}

	timeOutput, benchStderr := extractTimeOutput(stderr.String())
	if timeOutput == "" {
		return nil, fmt.Errorf("benchmark %s: no GNU time output found in stderr", bench.Name)
	}

	return &IterationResult{
		BenchmarkName: bench.Name,
		TimeOutput:    timeOutput,
		Stdout:        stdout.Bytes(),
		Stderr:        []byte(benchStderr),
	}, nil
}

func runCommandWithTimeout(ctx context.Context, cmd *exec.Cmd, gracePeriod time.Duration) error {
	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		terminateProcessGroup(cmd.Process.Pid, done, gracePeriod)
		return ctx.Err()
	}
}

func terminateProcessGroup(pid int, done <-chan error, gracePeriod time.Duration) {
	target := processGroupTarget(pid)
	_ = syscall.Kill(target, syscall.SIGTERM)

	timer := time.NewTimer(gracePeriod)
	defer timer.Stop()

	select {
	case <-done:
		return
	case <-timer.C:
		_ = syscall.Kill(target, syscall.SIGKILL)
		<-done
	}
}

func processGroupTarget(pid int) int {
	pgid, err := syscall.Getpgid(pid)
	if err != nil || pgid <= 0 {
		return -pid
	}
	return -pgid
}

func buildArgs(cfg RunConfig, bench Benchmark, executable string) []string {
	args := []string{"-f", timeFormat, executable}
	if benchArgs := bench.Args(cfg.Nproc); len(benchArgs) > 0 {
		resolved := make([]string, len(benchArgs))
		for i, arg := range benchArgs {
			if strings.HasPrefix(arg, "third_party/") {
				resolved[i] = filepath.Join(cfg.RepoRoot, arg)
			} else {
				resolved[i] = arg
			}
		}
		args = append(args, resolved...)
	}
	return args
}

func buildEnv(sharedLib string) []string {
	return BuildEnv(sharedLib, nil)
}

var strippedEnvKeys = map[string]struct{}{
	"GLIBC_TUNABLES": {},
	"JE_MALLOC_CONF": {},
	"JEMALLOC_CONF":  {},
	"LANG":           {},
	"LC_ALL":         {},
	"LD_PRELOAD":     {},
	"MALLOC_CONF":    {},
	"MALLOCSTATS":    {},
}

var strippedEnvPrefixes = []string{
	"HOARD_",
	"JEMALLOC_",
	"MESH_",
	"MIMALLOC_",
	"TCMALLOC_",
}

func BuildEnv(sharedLib string, extra map[string]string) []string {
	base := make([]string, 0, len(os.Environ())+len(extra)+4)
	for _, kv := range os.Environ() {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if shouldStripEnvKey(key) {
			continue
		}
		base = append(base, kv)
	}
	base = append(base, "LC_ALL=C", "LANG=C")
	if sharedLib != "" {
		base = append(base, "LD_PRELOAD="+sharedLib)
	}
	if len(extra) == 0 {
		return base
	}

	keys := make([]string, 0, len(extra))
	for key := range extra {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		base = append(base, key+"="+extra[key])
	}
	return base
}

func shouldStripEnvKey(key string) bool {
	if _, ok := strippedEnvKeys[key]; ok {
		return true
	}
	for _, prefix := range strippedEnvPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

// extractTimeOutput splits stderr into the GNU time line (last line matching
// our expected format of 6 space-separated values) and the remaining
// benchmark stderr output.
func extractTimeOutput(stderr string) (timeLine, rest string) {
	stderr = strings.TrimRight(stderr, "\n")
	lines := strings.Split(stderr, "\n")

	for i := len(lines) - 1; i >= 0; i-- {
		fields := strings.Fields(lines[i])
		if len(fields) == 6 {
			timeLine = lines[i]
			rest = strings.Join(append(lines[:i], lines[i+1:]...), "\n")
			return timeLine, rest
		}
	}
	return "", stderr
}
