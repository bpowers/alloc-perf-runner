package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/bpowers/alloc-perf-runner/internal/bench"
	"github.com/bpowers/alloc-perf-runner/internal/build"
	"github.com/bpowers/alloc-perf-runner/internal/collect"
	"github.com/bpowers/alloc-perf-runner/internal/config"
	"github.com/bpowers/alloc-perf-runner/internal/machine"
)

const (
	commandTerminationGrace  = 2 * time.Second
	mallocStatsTimeoutFactor = 3
	mallocStatsTimeoutMin    = time.Hour
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: runner <setup|validate|run> [flags]\n")
		os.Exit(1)
	}

	ctx, stop := newSignalContext()
	defer stop()
	var err error

	switch os.Args[1] {
	case "setup":
		err = cmdSetup(ctx)
	case "validate":
		err = cmdValidate()
	case "run":
		err = cmdRun(ctx, os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func cmdSetup(ctx context.Context) error {
	repoRoot, err := config.FindRepoRoot(mustGetwd())
	if err != nil {
		return err
	}
	if err := bench.Setup(ctx, repoRoot); err != nil {
		return fmt.Errorf("setting up mimalloc-bench: %w", err)
	}
	fmt.Println("mimalloc-bench benchmarks built successfully")
	return nil
}

func cmdValidate() error {
	errs := machine.Validate("/")
	if len(errs) == 0 {
		fmt.Println("all machine checks passed")
		return nil
	}
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "  - %v\n", e)
	}
	return fmt.Errorf("%d machine validation check(s) failed", len(errs))
}

type runFlags struct {
	allocator    string
	ref          string
	iterations   int
	benchTimeout time.Duration
	machineID    string
	benchmarks   string
}

func parseRunFlags(args []string) (*runFlags, error) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	f := &runFlags{}
	fs.StringVar(&f.allocator, "allocator", "", "allocator to benchmark (required)")
	fs.StringVar(&f.ref, "ref", "HEAD", "git ref to build")
	fs.IntVar(&f.iterations, "iterations", 10, "iterations per benchmark")
	fs.DurationVar(&f.benchTimeout, "bench-timeout", 10*time.Minute, "per-iteration timeout")
	fs.StringVar(&f.machineID, "machine-id", "", "override machine ID from runner.toml")
	fs.StringVar(&f.benchmarks, "benchmarks", "", "comma-separated benchmark subset")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if f.allocator == "" {
		return nil, fmt.Errorf("--allocator is required")
	}
	if f.iterations <= 0 {
		return nil, fmt.Errorf("--iterations must be > 0 (got %d)", f.iterations)
	}
	if f.benchTimeout <= 0 {
		return nil, fmt.Errorf("--bench-timeout must be > 0 (got %s)", f.benchTimeout)
	}
	if f.machineID != "" {
		if err := config.ValidateMachineID(f.machineID); err != nil {
			return nil, fmt.Errorf("invalid --machine-id %q: %w", f.machineID, err)
		}
	}
	return f, nil
}

func cmdRun(ctx context.Context, args []string) error {
	flags, err := parseRunFlags(args)
	if err != nil {
		return err
	}

	repoRoot, err := config.FindRepoRoot(mustGetwd())
	if err != nil {
		return err
	}

	cfg, err := config.Load(repoRoot)
	if err != nil {
		return err
	}
	machineID := cfg.Machine.ID
	if flags.machineID != "" {
		machineID = flags.machineID
	}
	if err := config.ValidateMachineID(machineID); err != nil {
		return fmt.Errorf("invalid machine ID %q: %w", machineID, err)
	}

	if err := machine.ValidateErr("/"); err != nil {
		return fmt.Errorf("machine validation failed: %w", err)
	}
	settings, err := machine.CurrentSettings("/")
	if err != nil {
		return fmt.Errorf("collecting machine settings: %w", err)
	}

	info, err := machine.Collect()
	if err != nil {
		return fmt.Errorf("collecting machine info: %w", err)
	}

	builder, err := createBuilder(flags.allocator, repoRoot)
	if err != nil {
		return err
	}

	fmt.Printf("building %s at %s...\n", flags.allocator, flags.ref)
	result, err := builder.Build(ctx, flags.ref)
	if err != nil {
		return fmt.Errorf("building %s at %s: %w", flags.allocator, flags.ref, err)
	}
	defer result.Cleanup()
	if result.CommitSHA != "" {
		fmt.Printf("built %s at %s\n", flags.allocator, result.CommitSHA[:12])
	} else {
		fmt.Printf("using system %s\n", flags.allocator)
	}

	suite := bench.DefaultSuite()
	if flags.allocator == "mesh" {
		suite = bench.MeshSuite()
	}

	names, err := normalizeBenchmarkNames(flags.benchmarks)
	if err != nil {
		return err
	}
	if len(names) > 0 {
		suite, err = bench.FilterBenchmarks(suite, names)
		if err != nil {
			return err
		}
	}

	benchDir := filepath.Join(repoRoot, "_build", "mimalloc-bench")
	benchProvenance, err := bench.ReadBuildProvenance(benchDir)
	if err != nil {
		return fmt.Errorf("reading mimalloc-bench build provenance: %w (run 'go run ./cmd/runner setup')", err)
	}

	runCfg := bench.RunConfig{
		BenchDir:  benchDir,
		RepoRoot:  repoRoot,
		SharedLib: result.SharedLib,
		Timeout:   flags.benchTimeout,
		Nproc:     runtime.NumCPU(),
	}

	// For allocator-specific benchmarks (e.g., mesh's fragmenter), the binary
	// comes from the allocator build, not the mimalloc-bench build directory.
	// Store the override directory so RunIteration can find the executable.
	extraBinDirs := make(map[string]string)
	for i, b := range suite {
		if b.AllocatorSpecific {
			if binPath, ok := result.ExtraBinaries[b.Executable]; ok {
				extraBinDirs[b.Name] = filepath.Dir(binPath)
				suite[i].Executable = filepath.Base(binPath)
			}
		}
	}

	staging, err := os.MkdirTemp(repoRoot, ".bench-staging-*")
	if err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	var runs []collect.BenchmarkRun
	for _, b := range suite {
		run := collect.BenchmarkRun{Name: b.Name}
		for iter := range flags.iterations {
			fmt.Printf("  %s [%d/%d]\n", b.Name, iter+1, flags.iterations)

			iterCfg := runCfg
			if dir, ok := extraBinDirs[b.Name]; ok {
				iterCfg.BenchDir = dir
			}

			iterResult, err := bench.RunIteration(ctx, iterCfg, b)
			if err != nil {
				return fmt.Errorf("benchmark %s iteration %d: %w", b.Name, iter+1, err)
			}
			if err := bench.ValidateIterationOutput(b, iterResult); err != nil {
				return fmt.Errorf("benchmark %s iteration %d: %w", b.Name, iter+1, err)
			}

			timing, err := collect.ParseTimeOutput(iterResult.TimeOutput)
			if err != nil {
				return fmt.Errorf("parsing timing for %s iteration %d: %w", b.Name, iter+1, err)
			}

			run.Iterations = append(run.Iterations, *timing)
		}
		runs = append(runs, run)
	}

	var benchTxt bytes.Buffer
	fmtCfg := collect.FormatConfig{
		GoOS:      info.GoOS,
		GoArch:    info.GoArch,
		CPU:       info.CPU,
		Allocator: flags.allocator,
	}
	if err := collect.FormatBenchstat(&benchTxt, fmtCfg, runs); err != nil {
		return fmt.Errorf("formatting benchstat output: %w", err)
	}

	if err := os.WriteFile(filepath.Join(staging, "bench.txt"), benchTxt.Bytes(), 0o644); err != nil {
		return fmt.Errorf("writing bench.txt: %w", err)
	}

	benchNames := make([]string, len(suite))
	for i, b := range suite {
		benchNames[i] = b.Name
	}

	commitID := result.CommitSHA
	if commitID == "" {
		commitID = "system"
	}

	provenance := collectRunProvenance(ctx, repoRoot, flags.allocator, result.BuildConfig, benchProvenance.MimallocBenchCommit)
	meta := buildRunMetadata(machineID, flags.allocator, commitID, result.CommitDate, time.Now().UTC(), flags.iterations, runCfg.Nproc, benchNames, info, settings, provenance)

	metaFile, err := os.Create(filepath.Join(staging, "metadata.json"))
	if err != nil {
		return fmt.Errorf("creating metadata.json: %w", err)
	}
	if err := collect.WriteMetadata(metaFile, meta); err != nil {
		metaFile.Close()
		return fmt.Errorf("writing metadata.json: %w", err)
	}
	metaFile.Close()

	if flags.allocator == "mesh" {
		if err := runMallocStats(ctx, staging, runCfg, suite); err != nil {
			return fmt.Errorf("MALLOCSTATS run failed: %w", err)
		}
	}

	finalDir := filepath.Join(repoRoot, "data", machineID, flags.allocator, commitID)
	if err := atomicPublish(staging, finalDir); err != nil {
		return fmt.Errorf("publishing results: %w", err)
	}

	fmt.Printf("results written to %s\n", finalDir)
	return nil
}

func runMallocStats(ctx context.Context, staging string, cfg bench.RunConfig, suite []bench.Benchmark) error {
	fmt.Println("  running MALLOCSTATS=1 iteration...")

	var statsBench bench.Benchmark
	found := false
	for _, b := range suite {
		if !b.AllocatorSpecific {
			statsBench = b
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("no non-allocator-specific benchmark available for MALLOCSTATS run")
	}

	executable := filepath.Join(cfg.BenchDir, statsBench.Executable)
	args := statsBench.Args(cfg.Nproc)

	resolvedArgs := make([]string, len(args))
	for i, arg := range args {
		if strings.HasPrefix(arg, "third_party/") {
			resolvedArgs[i] = filepath.Join(cfg.RepoRoot, arg)
		} else {
			resolvedArgs[i] = arg
		}
	}

	allArgs := append([]string{executable}, resolvedArgs...)
	timeout := mallocStatsTimeout(cfg.Timeout)
	statsCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tmpDir, err := os.MkdirTemp("", "mallocstats-run-*")
	if err != nil {
		return fmt.Errorf("creating temp dir for MALLOCSTATS run: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	cmd := exec.Command(allArgs[0], allArgs[1:]...)
	cmd.Dir = tmpDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	cmd.Env = bench.BuildEnv(cfg.SharedLib, map[string]string{"MALLOCSTATS": "1"})

	if statsBench.StdinFile != "" {
		f, err := os.Open(filepath.Join(cfg.RepoRoot, statsBench.StdinFile))
		if err != nil {
			return fmt.Errorf("opening stdin for MALLOCSTATS: %w", err)
		}
		defer f.Close()
		cmd.Stdin = f
	}

	output, err := runCombinedOutputWithTimeout(statsCtx, cmd, commandTerminationGrace)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("MALLOCSTATS run timed out after %s", timeout)
		}
		if errors.Is(err, context.Canceled) {
			return fmt.Errorf("MALLOCSTATS run canceled: %w", err)
		}
		return fmt.Errorf("running MALLOCSTATS benchmark %s: %w\noutput: %s", statsBench.Name, err, string(output))
	}

	return os.WriteFile(filepath.Join(staging, "mallocstats.txt"), output, 0o644)
}

func mallocStatsTimeout(benchTimeout time.Duration) time.Duration {
	timeout := benchTimeout * mallocStatsTimeoutFactor
	if timeout < mallocStatsTimeoutMin {
		return mallocStatsTimeoutMin
	}
	return timeout
}

func runCombinedOutputWithTimeout(ctx context.Context, cmd *exec.Cmd, gracePeriod time.Duration) ([]byte, error) {
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return output.Bytes(), err
	case <-ctx.Done():
		terminateProcessGroup(cmd.Process.Pid, done, gracePeriod)
		return output.Bytes(), ctx.Err()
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

func createBuilder(allocator, repoRoot string) (build.Builder, error) {
	switch allocator {
	case "mesh":
		meshDir := filepath.Join(repoRoot, "mesh")
		return build.NewMeshBuilder(meshDir), nil
	case "glibc":
		return &build.GlibcBuilder{}, nil
	default:
		return nil, fmt.Errorf("unknown allocator %q", allocator)
	}
}

func atomicPublish(staging, finalDir string) error {
	parentDir := filepath.Dir(finalDir)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return fmt.Errorf("creating parent directory %s: %w", parentDir, err)
	}

	lockPath := finalDir + ".lock"
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("opening publish lock %s: %w", lockPath, err)
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("acquiring publish lock %s: %w", lockPath, err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)

	return atomicPublishWithOps(staging, finalDir, publishOps{
		mkdirAll: os.MkdirAll,
		removeAll: func(path string) error {
			return os.RemoveAll(path)
		},
		rename: os.Rename,
	})
}

type publishOps struct {
	mkdirAll  func(path string, perm os.FileMode) error
	removeAll func(path string) error
	rename    func(oldpath, newpath string) error
}

func atomicPublishWithOps(staging, finalDir string, ops publishOps) error {
	parentDir := filepath.Dir(finalDir)
	if err := ops.mkdirAll(parentDir, 0o755); err != nil {
		return fmt.Errorf("creating parent directory %s: %w", parentDir, err)
	}

	backupDir := finalDir + ".old"
	if err := ops.removeAll(backupDir); err != nil {
		return fmt.Errorf("removing backup directory %s: %w", backupDir, err)
	}

	if _, err := os.Stat(finalDir); err == nil {
		if err := ops.rename(finalDir, backupDir); err != nil {
			return fmt.Errorf("moving existing directory %s to backup %s: %w", finalDir, backupDir, err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stating existing directory %s: %w", finalDir, err)
	}

	if err := ops.rename(staging, finalDir); err != nil {
		if _, statErr := os.Stat(backupDir); statErr == nil {
			if rollbackErr := ops.rename(backupDir, finalDir); rollbackErr != nil {
				return fmt.Errorf("moving staging to %s: %w (rollback failed: restoring %s from %s: %v)", finalDir, err, finalDir, backupDir, rollbackErr)
			}
		}
		return fmt.Errorf("moving staging to %s: %w", finalDir, err)
	}

	if err := ops.removeAll(backupDir); err != nil {
		return fmt.Errorf("removing backup directory %s: %w", backupDir, err)
	}

	return nil
}

func formatCommitDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

type runProvenance struct {
	GoVersion           string
	RunnerCommit        string
	RunnerDirty         bool
	MimallocBenchCommit string
	Compiler            string
	BazelVersion        string
	CMakeVersion        string
	GNUTimeVersion      string
	BuildConfig         string
}

const provenanceCommandTimeout = 5 * time.Second

func collectRunProvenance(ctx context.Context, repoRoot, allocator, buildConfig, mimallocBenchCommit string) *runProvenance {
	p := &runProvenance{
		GoVersion:           runtime.Version(),
		BuildConfig:         buildConfig,
		MimallocBenchCommit: strings.TrimSpace(mimallocBenchCommit),
	}

	if commit, err := gitRevParse(ctx, repoRoot, "HEAD"); err == nil {
		p.RunnerCommit = commit
	}
	if dirty, err := gitDirty(ctx, repoRoot); err == nil {
		p.RunnerDirty = dirty
	}
	p.Compiler = detectCompilerVersion(ctx)

	if version, err := commandVersionLine(ctx, "", "cmake", "--version"); err == nil {
		p.CMakeVersion = version
	}
	if version, err := commandVersionLine(ctx, "", "/usr/bin/time", "--version"); err == nil {
		p.GNUTimeVersion = version
	}
	if allocator == "mesh" {
		p.BazelVersion = detectBazelVersion(ctx, filepath.Join(repoRoot, "mesh"))
	}

	return p
}

func gitRevParse(ctx context.Context, repoDir, ref string) (string, error) {
	out, err := commandOutput(ctx, "", "git", "-C", repoDir, "rev-parse", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitDirty(ctx context.Context, repoDir string) (bool, error) {
	out, err := commandOutput(ctx, "", "git", "-C", repoDir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) != "", nil
}

func detectCompilerVersion(ctx context.Context) string {
	for _, compiler := range []string{"cc", "gcc", "clang"} {
		if version, err := commandVersionLine(ctx, "", compiler, "--version"); err == nil {
			return version
		}
	}
	return ""
}

func detectBazelVersion(ctx context.Context, meshDir string) string {
	candidates := []string{
		filepath.Join(meshDir, "bazelisk"),
		filepath.Join(meshDir, "bazel"),
		"bazelisk",
		"bazel",
	}
	for _, candidate := range candidates {
		if filepath.IsAbs(candidate) {
			info, err := os.Stat(candidate)
			if err != nil || info.IsDir() {
				continue
			}
		}
		if version, err := commandVersionLine(ctx, "", candidate, "--version"); err == nil {
			return version
		}
	}
	return ""
}

func commandVersionLine(ctx context.Context, dir, name string, args ...string) (string, error) {
	out, err := commandOutput(ctx, dir, name, args...)
	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(string(out), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed, nil
		}
	}
	return "", fmt.Errorf("command %s produced empty output", name)
}

func commandOutput(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, provenanceCommandTimeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		if cmdCtx.Err() != nil {
			return nil, cmdCtx.Err()
		}
		return nil, fmt.Errorf("running %s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func buildRunMetadata(machineID, allocator, commitID string, commitDate, runDate time.Time, iterations, nproc int, benchNames []string, info *machine.Info, settings *machine.Settings, provenance *runProvenance) *collect.Metadata {
	meta := &collect.Metadata{
		MachineID:   machineID,
		CPU:         info.CPU,
		Arch:        info.Arch,
		Kernel:      info.Kernel,
		Hostname:    info.Hostname,
		RAMGB:       info.RAMGB,
		NumCPU:      info.NumCPU,
		Nproc:       nproc,
		Allocator:   allocator,
		Commit:      commitID,
		CommitDate:  formatCommitDate(commitDate),
		Date:        runDate.Format(time.RFC3339),
		Iterations:  iterations,
		CPUGovernor: settings.CPUGovernor,
		TurboBoost:  settings.TurboBoost,
		ASLR:        settings.ASLR,
		Benchmarks:  benchNames,
	}
	if provenance != nil {
		meta.GoVersion = provenance.GoVersion
		meta.RunnerCommit = provenance.RunnerCommit
		meta.RunnerDirty = provenance.RunnerDirty
		meta.MimallocBenchCommit = provenance.MimallocBenchCommit
		meta.Compiler = provenance.Compiler
		meta.BazelVersion = provenance.BazelVersion
		meta.CMakeVersion = provenance.CMakeVersion
		meta.GNUTimeVersion = provenance.GNUTimeVersion
		meta.BuildConfig = provenance.BuildConfig
	}
	return meta
}

func normalizeBenchmarkNames(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	parts := strings.Split(raw, ",")
	names := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("--benchmarks must include at least one non-empty benchmark name")
	}
	return names, nil
}

func mustGetwd() string {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: getting working directory: %v\n", err)
		os.Exit(1)
	}
	return dir
}

func newSignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}
