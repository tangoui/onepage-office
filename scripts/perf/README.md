# OnePage Office performance baseline

Run the same suite on both revisions with the same corpus and display setup.

```sh
sh scripts/perf/run.sh /path/to/corpus /path/to/results 7
```

The optional final argument launches that many fresh background OnePage Office processes and records the home window's first presentation submission, idle CPU and process memory. The macOS path uses the desktop session and records display feedback when Metal provides it. Windows uses a non-activating panel. Linux requires Xvfb and runs in a private X11 display. Set the argument to zero or omit it for an offscreen-only run.

The offscreen suite uses the normal shell and a 1400 × 900 Tango driver at 1× with a fixed light theme. It picks the lower median and largest file by byte size and filename for each of the four format subdirectories. The report records SHA-256, seven opens per case, 100 wheel frames, Ctrl+wheel zoom, tab and ribbon switching, and typing in the three editors. PPT wheel events target the thumbnails. The separate PDF zoom probe waits for an exact-resolution bitmap. Times end at CPU rendering or native presentation submission, as specified by each metric. Allocation counts include processing by background Go workers. Document memory uses a fresh shell in the same benchmark process.

The test writes JSON in nanoseconds and a Markdown summary in milliseconds. Extra flags can be passed directly to `go test` using `-args`. Where `XTEST_ARTIFACT_DIR` is set, reports use that directory by default.

Generate deterministic document content for the stress run with `go run ./cmd/perffixtures OUTPUT_DIR`. Pass the resulting directory to `TestPerfBatch` using `-perf-stress=OUTPUT_DIR`. Use `-perf-format=pdf` for an isolated PDF run. With `-perf-probe`, PDF timings include engine initialization, decode, render queue, rasterization, bitmap copy and UI posting. A fresh `xtest` state uses an isolated user cache, so the first PDF can take the interpreter path.

For Windows and WSL, stage the selected corpus fixture pair for each format in an untracked directory that `xtest` can snapshot. Keep the corpus out of version control.

`xtest` uses the default Windows test host. That host has no WSL, so the `--linux`
run needs `XTEST_HOST` set to a Windows machine with Ubuntu 24.04 under WSL.

```sh
xtest -- ./internal/ui/shell \
    -run '^TestPerfBatch$' -count=1 -timeout=12m -v -args \
    -perf-corpus=testdata/xtest-perf-corpus -perf-probe
xtest --gui -- . \
    -run '^TestPerfNative$' -count=1 -timeout=5m -v -args -perf-native-runs=7
XTEST_HOST=WSL_HOST xtest --linux -- . \
    -run '^TestPerfNative$' -count=1 -timeout=5m -v -args -perf-native-runs=7
```

## Paired DOCX regression checks

From separate source directories, build a test executable for each revision
with the same Go toolchain and target settings. Use
`CGO_ENABLED=0 go test -c -o PATH ./internal/ui/shell`. Run the executables on
the target OS with the same generated DOCX fixture and arguments.

```sh
PATH_TO_TEST -test.run '^TestPerfBatch$' -test.count=1 -perf-format=docx \
    -perf-stress=FIXTURE_DIR -perf-opens=5 -perf-frames=100 \
    -perf-output=UNIQUE_ROUND_OUTPUT
```

After building both executables, run at least five sequential A/B pairs on
each platform. Use a new process and result directory per run. Record the
fixture hash, per-run P50 and P95, each revision's median across runs, and the
median of the per-pair differences. Keep compiler and profiler workloads off
the target during measurement. Collect wall-clock phase probes in a separate
run because their overhead is part of the timed frame.

## Paired release startup and first use

Build the two ordinary release executables first and record their sizes.
For timing, add `scripts/perf/testdata/release_probe.go` to each revision's
root package with a Go build overlay. Use the same probe file and Go toolchain.
From each source root, with `PROBE_SOURCE` and `OUTPUT_DIR` set to absolute paths:

```sh
jq -n --arg file "$PWD/zz_release_probe.go" --arg probe "$PROBE_SOURCE" \
    '{Replace:{($file):$probe}}' > "$OUTPUT_DIR/overlay.json"
GOFLAGS="-overlay=$OUTPUT_DIR/overlay.json" \
    tan build -platform windows/amd64 -o "$OUTPUT_DIR"
```

Stage both executables on the target with equal filenames in separate
directories. Stage `internal/core/pdf/testdata/simple.pdf` and the verified
English OCR model as `FIXTURE_DIR/simple.pdf` and
`FIXTURE_DIR/models/eng.traineddata`. The probe uses the local model.
Run the following test via `xtest --gui --` on Windows, `xtest --linux --`
on WSL, or directly with `go test` on macOS:

```sh
go test . -run '^TestPerfReleasePair$' -count=1 -timeout=12m -v -args \
    -perf-startup-pairs=5 -perf-startup-baseline=BASELINE_EXE \
    -perf-startup-candidate=CANDIDATE_EXE -perf-release-fixtures=FIXTURE_DIR \
    -perf-native-output=RESULT_DIR
```

Omit the output flag to use `XTEST_ARTIFACT_DIR`. On Linux the test uses
the CPU renderer in private Xvfb. Use `-perf-release-tcp-display=97` with
`xauth` installed on WSL if Xvfb cannot create a Unix socket.
Windows and Linux receive a new user cache
directory for each arm of each pair. macOS uses the normal user cache.
The home probe measures submission into a non-activating window. The
first-use probe checks PDF raster hashes, CJK annotation raster hashes and
OCR text within each platform. Run one measurement at a time on the target.

## First-open UI and Windows D3D11

Build the shell test executable on each revision and run
`-test.run '^TestPerfFirstOpen$' -perf-first-open -perf-stress=FIXTURE_DIR`
with a separate `-perf-output` directory per process. The report records
first-open wall time, shell build time, process memory, and hashes of the
offscreen RGBA pixels. Set `ONEPAGE_RIBBON_AUDIT=RESULT_DIR` while running
the functional ribbon audits and `TestPDFDropdownInventory` to add the
timings for those inventories.

Stage the four stress fixtures under `testdata/xtest-perf-stress` in the
xtest snapshot before running the Windows desktop probes.

```sh
xtest --gui -- . \
    -run '^TestPerfNative$' -count=1 -timeout=5m -v -args \
    -perf-native-runs=7 -perf-native-renderer=gpu
xtest --gui -- ./internal/ui/shell \
    -run '^TestPerfNativeStress$' -count=1 -timeout=20m -v -args \
    -perf-native-stress-pairs=5 -perf-stress=../../../testdata/xtest-perf-stress
```

The document probe alternates new offscreen and D3D11 processes with the
same fixture and input sequence. The Windows panel stays non-activating.
The native interaction clock ends after the host frame returns to the
desktop event loop. It includes host scheduling, rendering, and
presentation submission. Tango v0.8.3 exposes no Windows display feedback
for this path. Wait for other benchmarks on the same host before timing.

These probes run inside Go test binaries. Tango turns on GPU verify mode
whenever `testing.Testing()` is true: each partial redraw is also drawn as
a full frame and both are read back synchronously. That adds roughly 20 ms
to the D3D11 typing P95 and more to large partial updates, so the native
numbers here are only valid for comparing two revisions or checking
equivalence. To measure what users see, build a release binary with the
same page and input sequence (run it on the main thread as `TestMain`
does). Tango builds after v0.8.3 that include `TANGO_FRAME_TRACE=windows`
print per-frame input, build, render, Present1 and DXGI feedback phases.
