# alloc-perf-runner

Benchmarking harness and performance tracker for memory allocators, with
a primary focus on [Mesh](https://github.com/plasma-umass/mesh), a
memory allocator that automatically reduces the memory footprint of C/C++
applications through compaction without relocation.

Given an allocator and a git commit, this tool builds the allocator, runs
a curated benchmark suite, collects structured results in Go's
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) format,
and stores them for comparison and visualization. Results are checked
into the repository and published as a static site to
[mesh.bpowers.net](https://mesh.bpowers.net).


## Architecture

### Data Flow

```
                     +-----------+
                     | allocator |
                     | + git ref |
                     +-----+-----+
                           |
                           v
                  +------------------+
                  | build allocator  |
                  | (git worktree +  |
                  |  bazel/cmake)    |
                  +--------+---------+
                           |
                           v
              +------------------------+
              | run benchmark suite    |
              | (LD_PRELOAD + GNU time |
              |  + MALLOCSTATS)        |
              | 10 iterations each     |
              +----------+-------------+
                         |
                         v
              +------------------------+
              | collect & format       |
              | results as Go          |
              | benchstat format       |
              +----------+-------------+
                         |
              +----------+-------------+
              |                        |
              v                        v
     +-----------------+     +-------------------+
     | data/<machine>/ |     | benchstat old new |
     | checked in to   |     | for comparison    |
     | version control |     +-------------------+
     +---------+-------+
               |
               v
     +----------------------------+
     | go run ./cmd/site generate |
     | generates JSON             |
     +--------+----------+
              |
              v
     +-----------------+
     | hugo builds     |
     | static site     |
     +-----------------+
              |
              v
     +-----------------+
     | mesh.bpowers.net|
     | (GitHub Pages)  |
     +-----------------+
```

### Run Identity

Every benchmark run is identified by three components:

- **Machine ID**: A human-readable slug for the physical host, e.g.
  `ryzen-9950x`. Set once per machine in a config file. This is the
  primary dimension for isolating results -- absolute numbers are never
  comparable across different hardware.
- **Allocator name**: `mesh`, `mesh-rs`, `glibc`, `mimalloc`, etc.
- **Commit SHA**: The full git commit hash of the allocator being tested.

The build environment (compiler version, Bazel version, kernel version,
build flags) is captured as metadata in each run's `metadata.json` but
is not part of the primary key. The rationale: compiler upgrades happen
infrequently on a given machine and don't warrant re-baselining all
historical results, but the information should be preserved for auditing
anomalies.

The recorded `commit_date` is the **committer timestamp** (`git show
--format=%cI`) in RFC3339 format. We use committer time (not author
time) so timeline ordering matches repository history after rebases and
cherry-picks.

For `glibc`, we intentionally use a single mutable commit key:
`data/<machine>/glibc/system/`. Re-running the glibc baseline replaces
that directory in place. This is a current design choice to keep the
baseline simple and comparable to "today's system allocator"; it is not
an append-only history key.


### Benchmark Suite

We run two categories of benchmarks:

**mimalloc-bench core suite** (from `third_party/mimalloc-bench`):

| Benchmark      | What it tests |
|----------------|---------------|
| cfrac          | Many small allocations (continued fraction factorization) |
| espresso       | PLA optimization with varied allocation sizes |
| barnes         | Multi-threaded N-body simulation |
| larson         | Server workload simulation (100 threads, producer/consumer) |
| alloc-test     | Pareto-distributed allocation sizes, 100M allocs/thread |
| cache-scratch  | Passive false sharing of cache lines |
| cache-thrash   | Heap cache locality |
| xmalloc-test   | 100 allocating + 100 deallocating threads |
| mstress        | Server-like patterns with thread migration |
| rptest         | High-throughput allocation/deallocation |
| sh6bench       | LIFO and reverse-order freeing patterns |
| sh8bench       | Multi-threaded variant of sh6bench |
| malloc-large   | Large (MiB-sized) allocations |

These benchmarks are allocator-agnostic: the same compiled binary is
used for every allocator, with the allocator injected via `LD_PRELOAD`.
This means benchmark binaries only need to be built once per machine.

**Mesh-specific benchmarks**:

| Benchmark   | What it tests |
|-------------|---------------|
| fragmenter  | Memory fragmentation reduction via meshing (mesh's core value prop) |

The fragmenter is built from the mesh source tree and measures mesh's
unique ability to compact fragmented memory.

**Metrics captured per benchmark per iteration:**

| Metric         | Source     | Unit         |
|----------------|------------|--------------|
| Elapsed time   | GNU time   | nanoseconds  |
| Peak RSS       | GNU time   | bytes        |
| User CPU time  | GNU time   | nanoseconds  |
| System CPU time| GNU time   | nanoseconds  |
| Page faults    | GNU time   | count        |
| Page reclaims  | GNU time   | count        |
| Mesh stats     | MALLOCSTATS| structured   |

Mesh-specific stats (meshing count, arena utilization, etc.) are captured
via `MALLOCSTATS=1` in an additional run and stored as a sidecar file.


### Data Format

Results are stored in Go's
[benchmark data format](https://go.googlesource.com/proposal/+/master/design/14313-benchmark-format.md),
which is the native input format for `benchstat`. This is a simple text
format where each line is either a key-value configuration header or a
benchmark result.

Example `bench.txt` for one run (10 iterations of each benchmark):

```
goos: linux
goarch: amd64
cpu: AMD Ryzen 9 9950X 16-Core Processor
pkg: alloc-perf-runner/mesh
Unit rss-bytes assume=nothing better=lower
Unit user-ns/op assume=nothing better=lower
Unit sys-ns/op assume=nothing better=lower
Unit page-faults assume=nothing better=lower
Unit page-reclaims assume=nothing better=lower

BenchmarkCfrac 1 1234000000 ns/op 12345000 rss-bytes 1010000000 user-ns/op 200000000 sys-ns/op 100 page-faults 5000 page-reclaims
BenchmarkCfrac 1 1245000000 ns/op 12340000 rss-bytes 1020000000 user-ns/op 190000000 sys-ns/op 102 page-faults 5010 page-reclaims
BenchmarkCfrac 1 1238000000 ns/op 12348000 rss-bytes 1015000000 user-ns/op 195000000 sys-ns/op 99 page-faults 4998 page-reclaims
... (10 lines per benchmark)
BenchmarkEspresso 1 2345000000 ns/op 23456000 rss-bytes ...
...
```

Each benchmark has 10 result lines (one per iteration). `benchstat`
computes medians, confidence intervals, and statistical significance
(Mann-Whitney U-test) across these samples.

The `pkg` field is stable per allocator (`alloc-perf-runner/<allocator>`).
It must **not** include commit SHA or run-specific data; otherwise
`benchstat` treats each file as a separate group and cannot produce
old-vs-new comparison tables. Commit identity belongs in `metadata.json`
and the directory path (`data/<machine>/<allocator>/<sha>/`).


### Result Storage

```
data/
└── <machine-id>/
    └── <allocator>/
        └── <commit-sha>/
            ├── bench.txt          # Go benchstat format, all iterations
            ├── metadata.json      # Full run metadata (see below)
            └── mallocstats.txt    # Raw MALLOCSTATS=1 output (mesh only)
```

Results are checked into the repository. At ~2KB per benchmark per 10
iterations, a full suite run produces roughly 30-40KB of data.
Thousands of runs would still be well under a megabyte.

The directory hierarchy ensures no merge conflicts when running on
multiple machines or testing different allocators concurrently: each
combination of machine/allocator/commit writes to a unique directory.

`metadata.json` captures the full context of a run:

```json
{
  "machine_id": "ryzen-9950x",
  "cpu": "AMD Ryzen 9 9950X 16-Core Processor",
  "arch": "amd64",
  "kernel": "6.18.8-200.fc43.x86_64",
  "hostname": "perfbox",
  "ram_gb": 64,
  "allocator": "mesh",
  "commit": "a12ccdf...",
  "commit_date": "2026-02-02T...",
  "date": "2026-02-06T12:00:00Z",
  "go_version": "go1.25.1",
  "runner_commit": "9f3e2c1...",
  "runner_dirty": false,
  "mimalloc_bench_commit": "4b7a9d...",
  "compiler": "gcc 14.2.1",
  "bazel_version": "7.4.1",
  "cmake_version": "cmake version 3.30.5",
  "gnu_time_version": "time (GNU Time) 1.9",
  "build_config": "bazel build -c opt //src:libmesh.so //src:fragmenter",
  "iterations": 10,
  "cpu_governor": "performance",
  "turbo_boost": false,
  "aslr": false,
  "benchmarks": ["cfrac", "espresso", "barnes", ...]
}
```


### Website

The website at mesh.bpowers.net is a static site built with
[Hugo](https://gohugo.io/) and deployed to GitHub Pages.

The generation pipeline:

1. `go run ./cmd/site generate` reads all `data/**/bench.txt` files and
   produces
   a consolidated JSON data file at `site/data/benchmarks.json`.
2. Hugo builds the site from `site/`, using JavaScript (Chart.js or
   similar) to render interactive charts from the JSON data.
3. The built site is deployed to the `gh-pages` branch.

The site shows:

- **Overview page**: Per-machine timeline charts showing key metrics
  (elapsed time, RSS) for each benchmark across allocator versions.
  Time flows left-to-right by commit date.
- **Benchmark detail pages**: Click into any benchmark for full metric
  breakdowns, iteration distributions, and cross-version comparison
  tables.
- **Machine selector**: Switch between testbeds (when multiple machines
  are active).

Since the data is small and checked in, the site can be regenerated
from scratch at any time. There is no database, no service, no state
beyond what's in the git repository.


## Getting Started

### Prerequisites

- Go 1.25+
- Bazel (for building mesh; managed via the `bazel` wrapper in the mesh submodule)
- CMake and a C/C++ toolchain (for building mimalloc-bench benchmarks)
- GNU time (`/usr/bin/time`, not the shell builtin)
- Hugo (for site generation)
- Linux x86_64 (primary target; aarch64 planned)

### Machine Setup

Before running benchmarks, configure the host for low-noise
measurements. The `scripts/setup-machine.sh` script handles this:

```bash
./scripts/setup-machine.sh
```

The script uses `sudo` internally for the specific sysfs/procfs writes
that require it (see CLAUDE.md for the required sudoers entries). It
does not require the script itself to be run as root.

It applies the following settings and then validates them:

1. **Sets CPU governor to `performance`** on all cores -- prevents
   dynamic frequency scaling from introducing variance.
2. **Disables turbo boost / precision boost** -- turbo frequencies are
   thermally dependent and cause measurements to drift over time as the
   CPU heats up. On AMD: writes `0` to
   `/sys/devices/system/cpu/cpufreq/boost`. On Intel: writes `1` to
   `/sys/devices/system/cpu/intel_pstate/no_turbo`.
3. **Disables ASLR** -- address space layout randomization changes
   memory layout between runs, affecting cache behavior.

These settings persist until reboot. The script is idempotent.

Without this setup, expect 2-10% run-to-run variance on allocator
benchmarks. With it, variance drops below 1% for most benchmarks, and
the Mann-Whitney U-test in benchstat can reliably detect 2-3%
regressions with 10 iterations.


### Initial Build

Build the mimalloc-bench benchmark binaries (one-time, or after
updating the mimalloc-bench submodule):

```bash
go run ./cmd/runner setup
```

This builds the benchmark binaries from `third_party/mimalloc-bench/bench/`
via CMake into a build directory. The binaries are allocator-agnostic
and do not need to be rebuilt when testing different allocators.
`setup` also writes a provenance stamp recording the exact
`third_party/mimalloc-bench` commit used to produce those binaries.
`run` requires this stamp and will fail with instructions to rerun
`setup` if it is missing.


### Running Benchmarks

Run the full benchmark suite for mesh at its current HEAD:

```bash
go run ./cmd/runner run --allocator=mesh
```

Run at a specific commit:

```bash
go run ./cmd/runner run --allocator=mesh --ref=a12ccdf
```

Run at a tag or branch:

```bash
go run ./cmd/runner run --allocator=mesh --ref=v1.0-pldi19
```

The runner will:

1. Validate that machine setup is correct (governor, turbo, ASLR).
2. Resolve the git ref to a full SHA.
3. Create a temporary git worktree for the allocator at that SHA.
4. Build the allocator (for mesh: `bazel build -c opt //src:libmesh.so`
   and `bazel build -c opt //src:fragmenter`).
5. Run each benchmark 10 times with `LD_PRELOAD`, collecting metrics
   via GNU `time`.
6. Run one additional iteration with `MALLOCSTATS=1` for mesh-specific
   stats. If this MALLOCSTATS run fails, the entire benchmark run fails.
7. Stage output into a temporary run directory under `data/`.
8. If all benchmarks (including MALLOCSTATS for mesh) succeed,
   atomically replace
   `data/<machine-id>/mesh/<sha>/` with the staged output.
9. Clean up the temporary worktree and any temporary output directories.

Runtime artifacts (worktrees, temp files) are cleaned up automatically.
The only persistent output is the result files in `data/`.

Execution semantics:

- Each benchmark iteration runs with a hard timeout (default: `10m`,
  configurable via `--bench-timeout`).
- No automatic retries are performed. Any failed iteration aborts the
  run to avoid mixing partial data and to prevent selective re-runs.
- Failed runs do not update `data/<machine-id>/<allocator>/<sha>/`.
- For mesh, MALLOCSTATS is mandatory; any MALLOCSTATS failure aborts
  the run with no publish.

The machine ID is read from `runner.toml` in the repository root:

```toml
[machine]
id = "ryzen-9950x"
```


### Comparing Results

Use `benchstat` directly to compare any two runs:

```bash
go tool benchstat \
  data/ryzen-9950x/mesh/abc1234/bench.txt \
  data/ryzen-9950x/mesh/def5678/bench.txt
```

benchstat will output a table with medians, confidence intervals, and
p-values from the Mann-Whitney U-test for each benchmark and metric.
A `~` indicates no statistically significant difference; a percentage
with p-value indicates a detected change.

To compare more than two versions (e.g. to see a trend):

```bash
go tool benchstat \
  data/ryzen-9950x/mesh/oldest/bench.txt \
  data/ryzen-9950x/mesh/middle/bench.txt \
  data/ryzen-9950x/mesh/newest/bench.txt
```


### Generating the Website

```bash
go run ./cmd/site generate
cd site && hugo
```

The built site is in `site/public/` and can be deployed to GitHub Pages.
`site generate` is strict: incomplete run directories (missing
`bench.txt` or `metadata.json`) and metadata/path mismatches are hard
errors.


## Noise Reduction

Allocator benchmarks are sensitive to system-level noise. A 2-5%
regression in an allocator is meaningful and worth catching, but
stock Linux configurations produce 2-10% variance between runs.

Our noise reduction strategy follows
[LLVM's benchmarking guidelines](https://llvm.org/docs/Benchmarking.html),
adapted for our environment:

| Technique | Why | How |
|-----------|-----|-----|
| Fixed CPU frequency | Eliminates frequency scaling drift | `scaling_governor = performance` |
| No turbo/boost | Removes thermal-dependent frequency changes | Disable via sysfs |
| No ASLR | Removes memory layout variation | `randomize_va_space = 0` |
| Multiple iterations | Statistical power for significance tests | 10 iterations per benchmark |
| Median, not mean | Robust to outlier runs | benchstat uses medians |
| Mann-Whitney U-test | Non-parametric, no distribution assumptions | benchstat default |
| Metadata capture | Diagnose anomalies after the fact | metadata.json per run |

We chose 10 iterations as the default because it is the minimum sample
size that gives the Mann-Whitney U-test enough statistical power to
detect ~3% changes at p < 0.05. More iterations improve power for
detecting smaller changes; the `--iterations` flag allows increasing
this.

**Not yet implemented** (potential future improvements):
- CPU core isolation via `cpuset` / `isolcpus` boot parameter
- SMT/hyperthreading disabled on benchmark cores
- `numactl` for NUMA-aware pinning

These would further reduce variance to <0.1% (per LLVM's experience)
but add operational complexity. We start without them and add if our
variance is too high.


## Adding New Allocators

The runner supports multiple allocators through a builder interface.
Each allocator needs:

1. **A builder**: knows how to check out a specific commit and produce
   a shared library (`.so`). For mesh, this is `git worktree` + `bazel
   build`. For a hypothetical Rust allocator, it might be `cargo build
   --release`.

2. **LD_PRELOAD compatibility**: the allocator must work as a drop-in
   malloc replacement via `LD_PRELOAD`. This is how mimalloc-bench
   injects allocators and is the standard mechanism for benchmarking
   allocators on Linux.

3. **A name and source repository**: registered in the runner's
   allocator configuration.

To add a new allocator, implement the builder interface in
`internal/build/` and register it. The benchmark suite, result
collection, and comparison infrastructure work unchanged -- only the
build step differs per allocator.

Planned allocators beyond mesh:
- **mesh-rs**: Rust reimplementation (separate repo, cargo-based build)
- **glibc**: System allocator baseline (no build step, no LD_PRELOAD)
- **mimalloc, tcmalloc, jemalloc, hoard**: For competitive comparison


## Historical Runs and Backfill

### Running Old Commits

To benchmark a historical version of mesh (e.g. the camera-ready PLDI
2019 evaluation):

```bash
go run ./cmd/runner run --allocator=mesh --ref=<pldi19-sha>
```

The result appears in `data/<machine>/mesh/<sha>/` like any other run.
On the website timeline, it is positioned by its commit date, appearing
to the left of more recent commits.

Old commits may require build adjustments (older Bazel versions,
different dependencies). The builder should handle common compatibility
issues; truly ancient commits may need manual intervention.

### Backfill on New Hardware

When a new machine is added (e.g., an aarch64 host, or new Intel
hardware in 3 years):

1. Set up the new machine and assign it a machine ID.
2. Run the benchmark suite for a set of historical mesh commits on the
   new machine.
3. Commit the results under `data/<new-machine>/`.

This gives the new machine its own performance baseline. The website
shows separate per-machine timelines. There is no attempt to normalize
across hardware -- absolute numbers from different machines are not
comparable, and attempting to make them so introduces more confusion
than clarity.

The set of commits to backfill is a judgment call: at minimum, run the
current HEAD and the camera-ready SHA. For a richer timeline, run key
commits at major version boundaries or feature additions.


## Future Work

### PR Comment Integration

When a pull request is opened on the mesh repository, a webhook or
GitHub Action triggers this runner on a dedicated benchmark host. The
flow:

1. PR opened on `plasma-umass/mesh`.
2. GitHub Action (or webhook) triggers the runner on the benchmark host.
3. Runner builds the PR branch and `origin/master`.
4. Runs the benchmark suite for both.
5. Compares with `benchstat` and checks for statistically significant
   regressions.
6. Posts a comment on the PR with the comparison table and a summary
   (e.g., "no significant regressions detected" or "cfrac elapsed time
   regressed by 4.2%, p=0.003").

The comparison target would be `origin/master` at the time of the PR,
benchmarked fresh to ensure a fair comparison on the same hardware in
the same conditions. Recent master results could be cached (valid for
some time window) to avoid redundant runs.

### mesh-rs Support

A Rust reimplementation of mesh is in development. Adding it requires
implementing a cargo-based builder and registering it as a new
allocator. The benchmark suite and comparison infrastructure are
allocator-agnostic and require no changes.

### Multi-Architecture Support

The initial target is x86_64 (AMD Ryzen). aarch64 support (e.g., AWS
Graviton, Apple Silicon Linux VMs) requires:

- Ensuring mimalloc-bench benchmarks build on aarch64 (they should,
  as they are standard C/C++).
- Using mesh's `--config=modern-arm64` Bazel config.
- Assigning a distinct machine ID for the aarch64 host.

No architectural changes are needed -- the per-machine data model
already handles this.

### Variance Gating

Automatically detect when a run has unusually high variance (e.g., due
to a background process or thermal event) and either warn or re-run.
This could be as simple as computing the coefficient of variation for
each benchmark and flagging runs where it exceeds a threshold.

### Expanded Benchmark Suite

Additional benchmarks that may be worth adding:

- **redis**: Real-world server workload with ops/sec throughput metric.
- **lean**: Lean theorem prover compilation -- large real-world C++
  application.
- **rocksdb**: Database engine with mixed allocation patterns.
- **Linux kernel build**: The ultimate real-world stress test.

These are heavier to set up and run but provide more realistic
workload coverage. They are supported by mimalloc-bench and could be
enabled with additional setup.
