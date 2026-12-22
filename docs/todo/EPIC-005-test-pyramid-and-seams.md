# EPIC-005: Test Suite Architecture and Testability Seam Overhaul

This is the temporary implementation dossier for
[EPIC-005](../roadmap/README.md#epic-005-test-suite-architecture-and-testability-seam-overhaul).
The roadmap alone owns Epic/Task identity, order, and lifecycle status.
Checkboxes below are implementation acceptance evidence, not a second status
register. Adopting this plan does not claim implementation or authorize a
commit, push, installation, release, or live-remote operation.

## Objective

Realign Sanho's automated verification into a deterministic, non-overlapping
four-tier test pyramid (`prepare` -> `unit` -> `int` -> `e2e`) partitioned
cleanly across two execution cadences:

1. **Routine development (`make test`):** Runs `test-prepare`, `test-unit`,
   `test-int`, and `test-e2e` sequentially for fast, high-signal verification
   on every code change and pull request.
2. **Epic/initiative closeout and version release (`make test-deploy`):** Runs
   heavy, exhaustive-matrix, multi-iteration concurrency stress, installation
   compilation, and large-repository scale tests in tier order
   (`test-deploy-unit` -> `test-deploy-int` -> `test-deploy-e2e`), completely
   disjoint from `make test`.

At the same time, open narrow internal testability seams inside `internal/` so
in-process CLI and adapter tests run concurrently under `-race` without
mutating global process state or waiting on multi-second production timeouts;
eliminate brittle prose, `--help`, fixed-offset YAML-slicing, and raw `.go`
substring tests in favor of behavioral and AST checks; enforce unconditional
external-network isolation on `unit` and `int`; and preserve redacted
post-mortem artifacts whenever any test fails while keeping passing runs 100%
clean.

Every public CLI flag, exit code (`0`, `1`, `2`), JSON document and handshake
schema, Git execution policy, JavaScript-Action-free CI policy, file permission
mode, and security invariant remains unchanged.

## Authorities and baseline

- Operating and testing rules: [`AGENTS.md`](../../AGENTS.md) (*"Do not mock
  below the git boundary"*, concurrency discipline, Release Verification, and
  Gaori execution rules).
- Product overview and validation summary: [`README.md`](../../README.md).
- Runtime and layer authority: [`docs/architecture.md`](../architecture.md).
- Machine-readable CLI contract: [`docs/cli-json.md`](../cli-json.md).
- Deployment and CI runtime boundary: [`docs/deployment.md`](../deployment.md)
  (*"no JavaScript Actions"*).
- Operational and release verification guides:
  [`docs/operations.md`](../operations.md) and
  [`docs/hands-on-testing.md`](../hands-on-testing.md).
- Deferred findings register:
  [`docs/deferred-feedback/README.md`](../deferred-feedback/README.md).
- Build, lint, and test orchestration: [`Makefile`](../../Makefile),
  [`.golangci.yml`](../../.golangci.yml),
  [`.gaori/tester.yaml`](../../.gaori/tester.yaml), and
  [`.github/workflows/test.yml`](../../.github/workflows/test.yml).

The inspected adoption baseline is commit `7ecf7ee`. Master settled the six
governing architectural decisions recorded below; this dossier does not reopen
them.

### Fixed architectural decisions

1. **Production seam scope (Option B):** Open narrow, zero-value-compatible
   internal seams inside `internal/` (`cli.RunWithEnv`, localized `verbose`,
   lazy `cli.Catalog()`, `Env`-routed CLI constructors for all `gitx`, `appgit`,
   and `canonical` handles, `fsx.WithFlockOptions`, `gitx.WithBaseEnv`,
   `appgit.Repo.WithExecutable` / `WithMaxScanSize`, and `canonical.Options`).
   Do not extract CLI lifecycle commands (`init`, `clean`, `migrate`, `doctor`)
   into `internal/usecase`.
2. **Tier package ownership (Option A):** Partition `UNIT_PACKAGES` and
   `INT_PACKAGES` into mutually exclusive package sets. Move the real-Git
   adapter packages (`internal/infra/gitx`, `internal/infra/appgit`,
   `internal/infra/canonical`) to `INT_PACKAGES`, promote pure commit-trailer
   log parsing to `internal/domain/provenance`, and migrate
   `test/cli/integration` from black-box `bin/sanho` execution to in-process
   `cli.RunWithEnv` + a `TestMain` re-exec hook/PATH helper under `-race` with
   zero `cli-build` dependency.
3. **Prose-matching elimination (Option A):** Align strictly with
   `docs/architecture.md`. Remove prose, `--help` paragraph, retired
   design-draft template wording, fixed-column workflow YAML slicing,
   `H01..H08` heading-number grep, and raw `.go` substring checks, replacing
   every one with behavioral, command-token/JSON, `go/ast`, or UTF-8
   link/anchor checks per the Section 3.1 traceability matrix.
4. **Failure diagnostics preservation (Option A):** Enable `PreserveOnFailure`
   by default across all fixture harnesses (`SANHO_TEST_ARTIFACTS_DIR` or
   `tmp/test-failures/<pkg>/<test>/`), clearing stale `tmp/test-failures/` at
   the start of top-level `make test` / `make test-deploy`, redacting
   credentials, printing redacted summaries in CI via a shell-only
   `if: failure()` step, and leaving zero files on passing runs (no timestamp
   rotation or cross-process `RUN_ID` protocol).
5. **Cadence split (`make test` vs. `make test-deploy`) and network policy
   (Option A):** Retire `make test-offline` in favor of unconditional
   `NO_NETWORK_ENV` (`GIT_ALLOW_PROTOCOL=file:ext`) enforcement on all `unit`
   and `int` runs (`test-unit`, `test-int`, `test-deploy-unit`,
   `test-deploy-int`). Separate routine `make test` (`-skip '^TestDeploy'`)
   from closeout/release `make test-deploy` (`test-deploy-unit` ->
   `test-deploy-int` -> `test-deploy-e2e` via `-run '^TestDeploy'`) with zero
   duplicate execution, moving the 67-world `TestGuidanceClosure` matrix,
   multi-iteration race stress, `10 MiB` real size-cap tests, `test/install`,
   and `test/scale` into `make test-deploy` without conditional PR path-filter
   overrides.
6. **Zero quantitative time gates:** Never add `p95`/`p50`, hard elapsed-time
   assertions, or percentage-speedup thresholds as acceptance gates or test
   assertions, and do not require pre-implementation benchmark runs. Remove
   existing wall-clock `elapsed >=` assertions and treat Gaori durations only
   as passive observations.

## Scope and acceptance requirements

- [x] TSO-01: Zero quantitative latency assertions (`elapsed < N`,
  `elapsed >= N`, `p95`/`p50`, or percentage-speedup targets) exist anywhere in
  test code, `Makefile`, CI workflows, or acceptance checks. Existing
  wall-clock elapsed assertions and fixed `time.Sleep` synchronization waits in
  `fsx_test.go`, `gitx/runner_test.go`, and `observation_test.go` are replaced
  with deterministic channel/FIFO barriers and configurable lock options.
- [x] TSO-02: Every external contract remains invariant: CLI flags/syntax, exit
  codes (`0`, `1`, `2`), stdout/stderr separation, `version --json`,
  `version --verbose --json`, `version --contract --json` (5 root keys, 7
  `read_schemas`, 18 `errors`, `observation_reads_hardened: true`), persistent
  file schemas and modes (`0700`/`0600`/`0644`), `basewrite.go` single guarded
  base writer, `.golangci.yml` `depguard` boundaries, and JavaScript-Action-free
  CI execution (`docs/deployment.md:80`).
- [x] TSO-03: `internal/infra/testsupport` imports **only the Go standard
  library** (zero `os/exec` imports to satisfy `.golangci.yml` `depguard`, and
  zero `internal/infra/*` imports to avoid import cycles in `gitx`,
  `canonical`, and `appgit` internal tests). It provides:
  (a) default-on `PreserveOnFailure` using direct filesystem reads (no `git`
  subprocesses) to write redacted state, hook, `.git/HEAD` and `refs`,
  `commands.log`, and `failure-summary.txt` into `SANHO_TEST_ARTIFACTS_DIR` or
  `tmp/test-failures/<pkg>/<test>/` on failure while writing zero files on pass;
  (b) `HermeticGitEnv` (`GIT_CONFIG_NOSYSTEM=1`, dedicated `GIT_CONFIG_GLOBAL`,
  `gc.auto=0`, `gc.autoDetach=false`, `maintenance.auto=false`); and
  (c) `GoldenTemplate` storing its `sync.Once` seed directory in a
  package-lifetime `os.MkdirTemp` directory cleaned up from `TestMain` (**never**
  inside a single test's `t.TempDir()`), executing a caller-supplied
  `build(dir) error` callback for pre-`sanho init` seed repositories, and
  copying files/symlinks/modes into each test's `t.TempDir()`.
- [x] TSO-04: Narrow internal seams preserve exact production defaults on
  zero/nil values and enable race-free concurrent `t.Parallel()` execution:
  `cli.Env` + `cli.RunWithEnv`, per-invocation `verbose` eliminating
  package-global `var verbose bool` (`root.go:147`), lazy `sync.OnceValue`
  `cli.Catalog()` (`messages.go:1041`, updating `catalog_test.go`'s
  `catalogInfrastructure` and `TestEveryAdvisingMessageIsInTheCatalog`), fast
  non-repo `.git` precheck in `openWorkspaceWithPolicy`, shared `Env`-applying
  CLI constructors covering **every** `gitx.New`, `gitx.NewInspection`,
  `appgit.New` / `NewObservation` / `NewInspection`, and `canonical` call across
  `internal/interface/cli` (including `init.go`, `migrate.go`, `doctor.go`,
  `clean.go`, `diff.go`, `sync.go`, `workspace_discovery.go`, and
  `inspection_workspace.go`), `fsx.WithFlockOptions` / `registry.OpenWithOptions`
  / `ObserveWithOptions`, `gitx.WithBaseEnv` (accepted by `gitx.NewInspection`
  via `opts ...Option`), `appgit.Repo.WithExecutable` (`hooks.go:518`) /
  `WithMaxScanSize`, and `canonical.Options{BaseEnv, Now, Lock, MaxScanSize}`
  via `EnsureWithOptions` / `OpenWithOptions` / `OpenObservationWithOptions`.
- [x] TSO-05: Every prose, `--help` paragraph, retired template wording,
  fixed-column CI YAML text-slicing, `Makefile` heading-number/locale-fragile
  `grep`, raw `.go` `strings.Contains`, below-Git-boundary argv mock
  (`discoveryGitFunc`), in-unit real-Git test (`sync_inspect_test.go`), and
  read-order trace mock (`journal.trace()`) listed in Section 3.1 is removed or
  converted 1:1 to behavioral, command-token/JSON, `go/ast`, or UTF-8
  structural link/anchor verification without dropping coverage.
- [x] TSO-06: `test-unit` and `test-deploy-unit` spawn zero external `git` or
  `sanho` subprocesses (proven via `go test -exec 'env PATH=/nonexistent'`) and
  run with `-race` and `NO_NETWORK_ENV`.
- [x] TSO-07: `test-int` and `test-deploy-int` exercise real `git` adapters
  (`gitx`, `appgit`, `canonical`), `test/docsync`, and in-process
  `test/cli/integration` (`cli.RunWithEnv`) under `-race` and `NO_NETWORK_ENV`
  (`GIT_ALLOW_PROTOCOL=file:ext`) without `cli-build` or `bin/sanho`. Real
  `git commit` / `git push` hook callbacks -- and any `test/cli/integration`
  test that overrides `git` on `PATH` (with a positive control proving wrapper
  interception) -- execute `<binDir>/sanho`
  (`SANHO_INTEGRATION_HELPER=1 exec <test-binary> "$@"`) handled at the top of
  `TestMain` before `m.Run()`, avoiding test-binary recursion, satisfying
  `hooks.go:737` (`base == "sanho"`), and keeping execution `-race`
  instrumented.
- [x] TSO-08: Routine `test-e2e` (`test/cli/e2e/inspection_execution_test.go`)
  adds a deterministic Git-wrapper barrier test proving process-level
  `sanho sync --inspect --json` exits `0` with `"state": "changed"` when `HEAD`
  or `sync.json` changes mid-assessment, resolving the deferred
  *"Changed inspection process coverage"* item.
- [x] TSO-09: `test/cli/e2e` eliminates detached background `git gc`
  `.git/objects/info/packs` cleanup races via `HermeticGitEnv` (resolving the
  deferred *"Intermittent E2E fixture cleanup"* item), eliminates
  process-global `os.Unsetenv` / `t.Setenv` mutations in
  `observation_contract_test.go`, fails closed (`os.Exit(1)`) when
  `SANHO_CLI_BINARY` is unset, and removes the `SANHO_SCALE` skip guard in
  `test/scale` so deploy runs never pass vacuously.
- [x] TSO-10: `make test` (`test-prepare` -> `test-unit` -> `test-int` ->
  `test-e2e` with `-skip '^TestDeploy'`) and `make test-deploy`
  (`test-deploy-unit` -> `test-deploy-int` -> `test-deploy-e2e` with
  `-run '^TestDeploy'`) partition all tests with **zero overlapping test
  executions** and **zero build-tag lint/vet blindness** (`CHECK_PACKAGES`
  includes `./internal/architecture` and `./test/scale`).
- [x] TSO-11: `test-package-ownership` enforces complete, non-overlapping union
  coverage of `./cmd/...` and `./internal/...` (excluding `architecture`)
  across `UNIT_PACKAGES` and `INT_INTERNAL_PACKAGES`, and `test-deploy-unit` /
  `test-deploy-int` run `-run '^TestDeploy'` directly over `$(UNIT_PACKAGES)` /
  `$(INT_PACKAGES)` so no `TestDeploy*` test can ever be orphaned without
  maintaining duplicate package lists.
- [x] TSO-12: Each `go-test` Make target (`test-unit`, `test-int`, `test-e2e`,
  `test-deploy-unit`, `test-deploy-int`, `test-deploy-e2e`) emits a single
  `go test -count=1 -v` stream aligned 1:1 with `.gaori/tester.yaml`
  (`prepare`, `unit`, `integration`, `e2e`, `all`, `deploy-unit`, `deploy-int`,
  `deploy-e2e`, `deploy`, with Gaori timeouts exceeding Go `-timeout` flags),
  while retaining `make test-scale` as a backward-compatible focused alias.
- [x] TSO-13: `.github/workflows/test.yml` retains its inline shell bootstrap
  checkout delimited by `# ci-checkout:begin` / `# ci-checkout:end` markers (no
  external checkout script required before checkout and zero JavaScript
  Actions), runs `make test` on branch pushes and pull requests, runs
  `make test` followed by `make test-deploy` on `push.tags: ["v*"]` and
  `workflow_dispatch` (omitting duplicate `release` triggers and updating stale
  comments), and prints redacted `tmp/test-failures/*/*/failure-summary.txt`
  files to the job log in a shell-only `if: failure()` step.
- [x] TSO-14: Canonical documentation (`AGENTS.md`, `README.md`,
  `docs/architecture.md`, `docs/operations.md`, `docs/hands-on-testing.md`,
  `docs/deferred-feedback/README.md`) is reconciled with the delivered
  `make test` + `make test-deploy` release/closeout gate, and both `make test`
  and `make test-deploy` pass end to end.

## Non-goals

Do not change any CLI command, flag, exit code, JSON field, error code, hook
script format, or persistent file layout. Do not extract CLI lifecycle commands
(`init`, `clean`, `migrate`, `doctor`) into `internal/usecase`. Do not memoize
or weaken `scripts/toolchain` checksum/version verification. Do not introduce
any JavaScript GitHub Action (such as `actions/checkout` or
`actions/upload-artifact`). Do not resolve out-of-scope deferred items
(*"Shared object verification cost"*, *"Structured diagnostic documentation drift"*,
*"Legacy sync mode error codes"*, *"Completion observation provenance"*, or
*"Version and build guidance drift"*). Do not introduce `make test-offline`, UI
E2E sub-targets, custom `//go:build` tags, conditional PR path-filter overrides
for `test-deploy-e2e`, timestamped artifact rotation / `RUN_ID` protocols, or
`DEPLOY_*_PACKAGES` AST Makefile parsers. Do not add wall-clock timing gates or
bump the release version.

## 1. Current State Diagnosis

### 1.1 Baseline Suite Inventory (21 Go Packages: 650 `Test*` / 32,768 Lines + 9 Python Tests)

| Current Tier | Package | Files | `Test*` | Lines | External `git`/`sh` | `t.Parallel()` | Key Structural Finding |
|---|---|---:|---:|---:|---|---|---|
| `prepare` | `scripts/toolchain_test.py` | 1 | 9 | 126 | Yes | No | Hardcodes `dir="/tmp"`, runs mutating `install` on symlinked `data`, slices `.github/workflows/test.yml` via `line[10:]` and step-order splits |
| `prepare` | `internal/architecture` | 1 | 4 | 310 | Yes (`go list`) | No | Duplicate `go vet` & `golangci-lint`; uses raw `strings.Contains` on `.go` source text |
| `unit` | `cmd/sanho`, `internal/buildinfo` | 2 | 2 | 39 | No | No | Pure build identity helpers |
| `unit` | `internal/domain/{markers,provenance,publish}` | 3 | 18 | 990 | No | No | Pure domain logic; missing `t.Parallel()` |
| `unit` | `internal/infra/{fsx,registry,wsstate}` | 4 | 47 | 1,429 | No | No | `fsx_test.go` has `75ms`/`50ms` sleeps and wall-clock `elapsed >=` assertions |
| `unit` | `internal/infra/{gitx,appgit,canonical}` | 17 | 190 | 7,721 | **Yes** | **No** | Real-Git adapters misclassified in `test-unit`; 6 tests write >10 MiB blobs; 20-iteration race loops run on every edit; omits `gc.auto=0` |
| `unit` | `internal/usecase/{admin,docsync,publish}` | 6 | 102 | 4,177 | No | No | Pure port tests; `docsync/doubles_test.go` couples to read-call order via `journal.trace()` |
| `unit` | `internal/interface/cli` | 18 | 85 | 3,270 | 1 test (`sync_inspect_test.go`) | **No** | Global `var verbose bool` race; eager `var Catalog` init; `--help` & prose matching; `discoveryGitFunc` mocks raw git argv; `sync_inspect_test.go` spawns real `git` |
| `int` | `test/docsync` | 5 | 24 | 1,705 | Yes | No | In-process `usecase/docsync` + real Git; cold per-test repo init; missing `-v` in `Makefile` |
| `int` | `test/cli/integration` | 8 | 78 | 4,303 | **Yes (+ `bin/sanho`)** | **No** | Spawns external `bin/sanho` (`-race` misses `sanho` binary); `version_test.go` rebuilds binary; `observation_test.go` waits 2x5s = 10s on lock timeout |
| `e2e` | `test/cli/e2e` | 18 | 102 | 8,518 | Yes (+ `bin/sanho`) | Partial | ~230+ cold worlds (~67 in `TestGuidanceClosure`); `harness_test.go` exits `0` when `SANHO_CLI_BINARY` is unset; `observation_contract_test.go` mutates process env via `os.Unsetenv`; omits `gc.auto=0` |
| `e2e` | `test/install` | 1 | 2 | 114 | Yes (`go`, `make`) | No | Compiles `./cmd/sanho` 3 extra times on every `make test`; missing `-v` in `Makefile` |
| `opt-in` | `test/scale` | 1 | 1 | 192 | Yes (+ `bin/sanho`) | No | 1,000 files (~52 MiB) + 500 commits; omitted from `CHECK_PACKAGES`, isolated behind manual `SANHO_SCALE=1 make test-scale`, unmapped in `.gaori/tester.yaml` |

### 1.2 Verified Structural Bottlenecks and Sporadic Hazards

1. **Prepare Duplication & `CHECK_PACKAGES` Gaps:** `internal/architecture` runs separate `go vet` and `golangci-lint` invocations outside `CHECK_PACKAGES`, and `./test/scale` is omitted from `CHECK_PACKAGES` entirely.
2. **6x Redundant `cmd/sanho` Builds in `make test`:** `test-int: cli-build` (1), `test/cli/integration/version_test.go:20` (2), `test-e2e: cli-build` (3), and `test/install/install_test.go` `go install` + 2 `make cli-build` subtests (4, 5, 6).
3. **Heavy Stress/Matrix Work Inside Routine `make test`:** >60 MiB of `MaxScanSize + 1` disk/Git writes across 6 `appgit`/`canonical` tests, 2x20-iteration `merge-tree` worktree race loops, ~67-world `TestGuidanceClosure` shell matrix, and `go install` compilations run on every edit, whereas `test/scale` sits excluded from automated closeout gates.
4. **Hardcoded 5s Lock Waits & Sleeps:** `fsx.DefaultLockTimeout = 5s` causes 10s/5s waits in `observation_test.go:118` and `reviewwave_test.go:704`; `fsx_test.go:179,226,248,263` and `gitx/runner_test.go:594,609,627` rely on `time.Sleep` and brittle `elapsed >=` assertions.
5. **Detached `git gc` Cleanup Flake (`docs/deferred-feedback/README.md`):** Git 2.38+ detaches `git gc --auto` (`gc.autoDetach=true`), writing `.git/objects/info/packs` after foreground `git` returns and racing `t.TempDir()` removal because fixtures omit `gc.auto=0` / `maintenance.auto=false`.
6. **Global Env, Vacuous Pass, & Locale Hazards:** `observation_contract_test.go:19-29` mutates process env via `os.Unsetenv` in a parallel package; `e2e/harness_test.go:45` exits `0` when `SANHO_CLI_BINARY` is empty; `gitx/runner_test.go` and `version_test.go` leak `~/.gitconfig`; `Makefile:82` BSD `grep` Hangul range fails false-positively on UTF-8 punctuation when `LC_ALL=C` or unset.
7. **Zero Failure Forensics:** Immediate `t.TempDir()` deletion wipes all workspace, registry, hook, and command state on failure.

## 2. Production Testability Seam Specifications (`TASK-018`)

| Dimension | Option A (Test-Only) | Option B (Approved: Narrow Internal Seams) |
|---|---|---|
| `internal/interface/cli` `t.Parallel()` | Blocked by global `var verbose` race & process cwd/env | Enabled via per-invocation `verbose` & `cli.RunWithEnv` |
| `test/cli/integration` `-race` & speed | Spawns `bin/sanho`; `-race` misses binary; needs `cli-build` | In-process `cli.RunWithEnv` + `TestMain` hook/PATH re-exec with full `-race` & zero `cli-build` |
| Lock timeout & 10 MiB boundary tests | 5s/10s waits & >60 MiB disk writes on every routine run | Millisecond `fsx.LockOptions` & KiB `WithMaxScanSize` in `test-int` (real 10 MiB in `test-deploy`) |
| Default hook & 24h fetch-age tests | Needs compiled binary & file timestamp hacks | Controlled via `appgit.WithExecutable` & `canonical.Options.Now` |

Exact internal symbols (zero/nil values preserve existing production behavior):

1. **`internal/interface/cli` (`root.go`, `version.go`, `ports.go`, `workspace_discovery.go`, `inspection_workspace.go`, `hook.go`, `init.go`, `migrate.go`, `doctor.go`, `clean.go`, `diff.go`, `sync.go`, `registry.go`, `messages.go`):**
   - Remove package-global `var verbose bool` (`root.go:147`); store `verbose` in per-invocation state bound to `newRootCmd` / `newVersionCmd`.
   - Add `type Env struct { Stdin io.Reader; WorkDir string; LookupEnv func(string) (string, bool); Environ func() []string; Executable func() (string, error); UserHomeDir func() (string, error); Now func() time.Time; LockTimeout time.Duration }` and `func RunWithEnv(info BuildInfo, env Env, args []string, stdout, stderr io.Writer) int`. Keep `Execute` and `Run` unchanged (`Run` delegates with `Env{}`).
   - Route **every** `gitx`, `appgit`, and `canonical` construction site in `internal/interface/cli` -- not only `bindWorkspaceWithPolicy`, but also `init.go`, `migrate.go` (`runMigrate`, `newMigrationSite`, `refuseOnLiveV1State`, `commitTreeInClone`), `doctor.go` (`degradeWorkspace`, `checkGitVersion`, `checkOriginReachable`), `clean.go`, `diff.go`, `sync.go`, `workspace_discovery.go`, and `inspection_workspace.go` -- through shared `ctx`-aware CLI helpers (`newGitRunner`, `newInspectionRunner`, `newAppRepo`, `ensureCanonical`, `openCanonical`) that apply `Env.Environ`, `Env.Executable`, `Env.Now`, and `Env.LockTimeout`.
   - Thread `Env` via command context into `resolveWorkspaceTarget` (`WorkDir`), `resolveHome` / `openRegistry` (`LookupEnv`, `UserHomeDir`, `LockTimeout`), `hook.go` (`Stdin`, `SANHO_ALLOW_DOCS_DELETION`), and `SaveSyncNote` / `registry` / `migrate` (`Now`).
   - In `openWorkspaceWithPolicy` (`ports.go:65-78`), fail fast on missing `.git` for implicit non-repo directories without `.sanho.json` before `newInspectionRunner` spawns `git --version`, preserving linked-worktree and explicit `-C` semantics.
   - Replace eager `var Catalog = []CatalogEntry{...}` (`messages.go:1041`) with lazy `sync.OnceValue` `func Catalog() []CatalogEntry` (adding the builder helper symbol to `catalog_test.go`'s `catalogInfrastructure` exclusion set so `TestEveryAdvisingMessageIsInTheCatalog` stays exact).
2. **`internal/infra/fsx` & `internal/infra/registry`:**
   - Add `fsx.LockOptions{Timeout, PollInterval}` and `fsx.WithFlockOptions(ctx, lockPath, opts, fn)` (`<= 0` defaults to `5s` and `20ms`); add `registry.Options{Lock fsx.LockOptions}`, `OpenWithOptions`, and `ObserveWithOptions`.
3. **`internal/infra/gitx`:**
   - Add `gitx.WithBaseEnv(environ []string) Option` (`nil` uses `os.Environ()`; `WithInheritedIndexFile` checks `baseEnv` first), and change `NewInspection(ctx context.Context, dir string, opts ...Option) (*Runner, error)` so `WithBaseEnv` applies before the `git --version` probe.
4. **`internal/infra/appgit` & `internal/infra/canonical`:**
   - Add `(r *Repo) WithExecutable(fn func() (string, error)) *Repo` (`hooks.go:518`), `(r *Repo) WithMaxScanSize(limit int64) *Repo`, and `opts ...gitx.Option` on `appgit.NewInspection`.
   - Add `canonical.Options{BaseEnv []string; Now func() time.Time; Lock fsx.LockOptions; MaxScanSize int64}` with `EnsureWithOptions`, `OpenWithOptions`, and `OpenObservationWithOptions` (existing `Ensure`, `Open`, and `OpenObservation` delegate with `Options{}`). `Store` retains `Options` so every internal `gitx.New` call uses `BaseEnv`, `Ensure`'s initial `recordFetch()` and `Age()` use `Now`, `cloneLockName` / `mergeLockName` acquisitions use `Lock`, and `ReadDocument` uses `MaxScanSize` (`<= 0` defaults to `markers.MaxScanSize` = `10 MiB`).

## 3. Traceability Matrix, Cadence Partition, and Target Architecture

### 3.1 Complete 1:1 Traceability Matrix

| Existing File & Test / Target | Defect / Cost Class | Action | Replacement Coverage & Owning Target |
|---|---|---|---|
| `scripts/toolchain_test.py:92-122` (`test_checkout_fetches_event_history...`) | Slices `.github/workflows/test.yml` by fixed column `line[10:]` and step-order `.split("\n      - name:")` | **Convert** | Delimit inline bootstrap checkout in `.github/workflows/test.yml` with `# ci-checkout:begin` / `# ci-checkout:end`, extract via `textwrap.dedent`, and execute directly via `bash -c` (`test-prepare`) |
| `scripts/toolchain_test.py:16,80` (`dir="/tmp"`, `test_install_is_idempotent...`) | Shared `/tmp` & mutates symlinked `bin/.toolchains/data` | **Fix** | `TMPDIR`-aware `TemporaryDirectory` + isolated `data` stub (`test-prepare`) |
| `Makefile:72-104` (`docs-check` `^## H01\.`..`H08\.` & BSD `grep` range) | Heading-number lock & `LC_ALL=C` UTF-8 false positives | **Convert** | `scripts/docs-check.py`: canonical file presence, relative Markdown links & `#anchor` targets, UTF-8 codepoint Hangul check, retired-token hygiene, `git diff --check` (`test-prepare`) |
| `internal/architecture/architecture_test.go:108-193` | Raw `strings.Contains` on `.go` files | **Convert** | `go/ast` import-resolved `SaveBase` call guard and interface-layer state-machine declaration guard (`test-prepare`) |
| `internal/interface/cli/contract_drift_test.go:68-127` | Re-parses `"errors.go"` via `go/parser` | **Convert** | In-package `allMachineErrorCodes` bijection with `contractErrorMetadata`, exhaustive `machineErrorCode` unit table, and `version --contract --json` (`test-unit`) |
| `internal/interface/cli/root_test.go:48-73` & `workspace_discovery_test.go:18-35` | Matches `--help` English prose paragraphs | **Convert** | Verify exit `0`, empty `stderr`, subcommand tree registration, and `pull --commit` flag presence (`test-unit`) |
| `internal/interface/cli/messages_test.go:16-222`, `wave4_test.go:108-156`, `preview_test.go:147-180` | Retired template exact-prose checks & English clause `Contains` | **Convert** | Assert structural contracts (configured `docsDir`, 12-char OIDs, ordered command tokens, no `(none)` on absent base, inline `SANHO_ALLOW_DOCS_DELETION=1 git push`, `msgPushRejectedTrailer`, `preview` verdict token with zero advised commands, JSON `recovery_id`/`reason`) (`test-unit`) + `TestDeployGuidanceClosure` (`test-deploy-e2e`) |
| `internal/interface/cli/workspace_discovery_test.go:78-190` (`discoveryGitFunc`) | Mocks raw `git` argv below the Git boundary | **Split & Convert** | Pure NUL-porcelain parser test in `test-unit`; real `gitx` linked-worktree/bare/symlink/Unicode discovery tests in `test/cli/integration` (`test-int`) |
| `internal/interface/cli/sync_inspect_test.go:30-95` (`TestInspectionInvalidatesChangedObservation`) | Spawns real `git` inside `UNIT_PACKAGES` | **Convert & Extend** | Replace real `gitx`/`appgit` setup in `sync_inspect_test.go` with an in-memory `docsync.CompletionReader` fake + `t.TempDir()` `sync.json` mutations (`test-unit`); add process-level Git-wrapper barrier test for `"state": "changed"` in `test/cli/e2e/inspection_execution_test.go` (`test-e2e`) |
| `internal/usecase/docsync/doubles_test.go:29` (`journal.trace()`) | Over-couples to internal read-port call ordering | **Refactor** | Assert state mutations and typed assessment findings/errors (`test-unit`) |
| `internal/infra/appgit/trailers_test.go` | Pure NUL-log parser tests inside real-Git `appgit` | **Relocate** | Promote `ParseCommitTrailerLog` + 6 unit tests to `internal/domain/provenance` (`test-unit`) |
| `fsx_test.go:179,226,248,263` & `gitx/runner_test.go:594,609,627` | Fixed `time.Sleep` & wall-clock `elapsed >=` assertions | **Convert** | Channel/pipe barriers + millisecond `LockOptions`; delete all `elapsed >=` checks (`test-unit` / `test-int`) |
| `test/cli/integration/version_test.go:14-75` | Rebuilds `sanho-release` binary inside `test-int` | **Convert & Split** | In-process `cli.RunWithEnv` `BuildInfo` matrix (`test-unit` / `test-int`); real `LDFLAGS` link check once in `test/install` (`test-deploy-e2e`) |
| `appgit` (4 files) & `canonical` (1 file) >10 MiB blob tests | Allocates & hashes >60 MiB on every routine run | **Split** | KiB-cap `WithMaxScanSize` / `canonical.Options{MaxScanSize: 16 << 10}` tests in `test-int`; real `10 MiB + 1` tests as `TestDeploy*` in `test-deploy-int` (plus `TestDeployScanAtMaxScanSizeBoundary` in `test-deploy-unit`) |
| `canonical/merge_race_test.go` (2x20 loops) & `clone_race_test.go` (multi-racer/watcher) | Heavy multi-iteration Git race stress on every edit | **Relocate** | Rename race loops to `TestDeploy*` (`test-deploy-int`); keep deterministic stale-ref, upward-resolution, and leftover-cleanup tests in `test-int` |
| `test/cli/e2e/closure_test.go` (`TestGuidanceClosure`, ~67 worlds) | Exhaustive ~67-world shell matrix on every edit | **Relocate** | Rename to `TestDeployGuidanceClosure` (`test-deploy-e2e`); static catalog AST guard (`TestEveryAdvisingMessageIsInTheCatalog`) in `test-unit` + core lifecycle/hooks/observation E2E in `test-e2e` |
| `test/cli/e2e/concurrency_test.go` (`TestC1...`, `TestC2TwoWorkspacesRacing...` 5x) | Multi-process OS lock hammering & 5x CAS race loop | **Relocate** | Rename `TestC1` and 5x `TestC2` to `TestDeploy*` (`test-deploy-e2e`); keep single-pass `TestC2SameLine...` and `TestC3...` in `test-e2e` |
| `test/install/install_test.go` & `test/scale/scale_test.go` | Full `go install`/`make cli-build` & 1,000-file/500-commit scale test | **Relocate** | Rename to `TestDeploy*` in `test-deploy-e2e` without `SANHO_SCALE` skip guard (keeping `make test-scale` alias) |

### 3.2 Disjoint `TestDeploy*` Partition, Hook/PATH Re-Exec, and Tier Network Policy

- **No Custom Build Tags or Duplicate Deploy Package Lists:** All `TestDeploy*`
  functions live in normal `*_deploy_test.go` files without custom `//go:build`
  tags so `test-prepare`'s `go vet` and `golangci-lint` always typecheck them.
  Routine targets (`test-unit`, `test-int`, `test-e2e`) pass
  `-skip '^TestDeploy'`; closeout/release targets (`test-deploy-unit`,
  `test-deploy-int`, `test-deploy-e2e`) pass `-run '^TestDeploy'` directly over
  `$(UNIT_PACKAGES)`, `$(INT_PACKAGES)`, and `$(DEPLOY_E2E_PACKAGES)` so no
  `TestDeploy*` function can ever be orphaned.
- **In-Process Hook and `PATH`-Intercept Re-Exec in `test/cli/integration`:**
  Because real `git commit` and `git push` execute `.git/hooks/*` as external
  processes (`hooks.go:737` requires the binary basename to be `sanho`), and
  because Go's `exec.Command("git")` resolves `PATH` from the parent process
  rather than `cmd.Env`, `test/cli/integration`'s `TestMain` checks
  `os.Getenv("SANHO_INTEGRATION_HELPER") == "1"` before `m.Run()` and runs
  `os.Exit(cli.Run(...))`. Each fixture's `<binDir>/sanho` shell script sets
  `SANHO_INTEGRATION_HELPER=1` and `exec`s `os.Executable()`;
  `cli.Env.Executable` returns `<binDir>/sanho`, and any integration test that
  substitutes a `<binDir>/git` shim on `PATH` (`TestShowObservationDoesNotLazilyFetch`,
  `TestExplicitTargetRefusals` `probe`) invokes `<binDir>/sanho` as a child
  process with a 1-line positive control proving wrapper interception.
- **Unconditional `unit` & `int` Network Ban (`NO_NETWORK_ENV`):**
  `GIT_CONFIG_NOSYSTEM=1 GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=file:ext GIT_SSH_COMMAND=/usr/bin/false GOPROXY=off GONOSUMDB='*'`
  is applied to `test-unit`, `test-int`, `test-deploy-unit`, and
  `test-deploy-int`. `file:ext` preserves repo-local `ext::` lazy-fetch
  sentinel fixtures while blocking `http`, `https`, `ssh`, `git://`, and `ftp`.
  Only `e2e` targets omit the blanket network block.

### 3.3 Target `Makefile`, `.gaori/tester.yaml`, and CI Layout

```makefile
NO_NETWORK_ENV := \
	GIT_CONFIG_NOSYSTEM=1 \
	GIT_TERMINAL_PROMPT=0 \
	GIT_ALLOW_PROTOCOL=file:ext \
	GIT_SSH_COMMAND=/usr/bin/false \
	GOPROXY=off \
	GONOSUMDB='*'

UNIT_PACKAGES := \
	./cmd/sanho \
	./internal/buildinfo \
	./internal/domain/markers \
	./internal/domain/provenance \
	./internal/domain/publish \
	./internal/infra/fsx \
	./internal/infra/registry \
	./internal/infra/testsupport \
	./internal/infra/wsstate \
	./internal/interface/cli \
	./internal/usecase/admin \
	./internal/usecase/docsync \
	./internal/usecase/publish

INT_INTERNAL_PACKAGES := \
	./internal/infra/appgit \
	./internal/infra/canonical \
	./internal/infra/gitx

INT_PACKAGES := $(INT_INTERNAL_PACKAGES) \
	./test/docsync \
	./test/cli/integration

E2E_PACKAGES := \
	./test/cli/e2e

DEPLOY_E2E_PACKAGES := \
	./test/cli/e2e \
	./test/install \
	./test/scale

CHECK_PACKAGES := \
	./internal/architecture \
	$(UNIT_PACKAGES) \
	$(INT_PACKAGES) \
	$(DEPLOY_E2E_PACKAGES)
```

- `test`: Clears `tmp/test-failures/`, then runs `test-prepare` -> `test-unit`
  -> `test-int` -> `test-e2e`.
- `test-deploy`: Clears `tmp/test-failures/`, then runs `test-deploy-unit` ->
  `test-deploy-int` -> `test-deploy-e2e`.
- `test-unit` / `test-deploy-unit`: `$(NO_NETWORK_ENV) $(GO) test $(UNIT_PACKAGES)`
  with `-skip '^TestDeploy'` / `-run '^TestDeploy'` and `-count=1 -v -race`.
- `test-int` / `test-deploy-int`: `$(NO_NETWORK_ENV) $(GO) test $(INT_PACKAGES)`
  with `-skip '^TestDeploy'` / `-run '^TestDeploy'` and `-count=1 -v -race`
  (zero `cli-build`).
- `test-e2e`: Depends on `cli-build`; runs `$(E2E_PACKAGES)` with
  `-skip '^TestDeploy' -count=1 -v -timeout 20m`.
- `test-deploy-e2e`: Depends on `cli-build`; runs `$(DEPLOY_E2E_PACKAGES)` with
  `-run '^TestDeploy' -count=1 -v -timeout 30m`.
- `test-scale`: Backward-compatible focused alias running `./test/scale` with
  `-run '^TestDeploy' -count=1 -v -timeout 30m` when `SANHO_SCALE=1`.
- `.gaori/tester.yaml`: `prepare` (`generic`, `900`), `unit` (`go-test`, `900`),
  `integration` (`go-test`, `900`), `e2e` (`go-test`, `1800`), `all` (`generic`,
  `3600`), `deploy-unit` (`go-test`, `900`), `deploy-int` (`go-test`, `1200`),
  `deploy-e2e` (`go-test`, `2400`), `deploy` (`generic`, `4500`).
- `.github/workflows/test.yml`: `on: push: { branches: ["**"], tags: ["v*"] }`,
  `pull_request:`, `workflow_dispatch:`. Keeps JavaScript-Action-free inline
  bootstrap checkout marked by `# ci-checkout:begin` / `# ci-checkout:end`;
  runs `make test` always; runs `make test-deploy` when
  `github.event_name == 'workflow_dispatch' || startsWith(github.ref, 'refs/tags/v')`;
  prints redacted `tmp/test-failures/*/*/failure-summary.txt` files to the job
  log in a shell-only `if: failure()` step.

## Execution order

Implement one Task at a time in this order:

`TASK-017 -> TASK-018 -> TASK-019 -> TASK-020 -> TASK-021 -> TASK-022`

Each Task updates its own tier's `Makefile` wiring as needed so `make test`
stays green and directly runnable at every Task boundary. Do not cut a release
between `TASK-021` (which moves `closure` and `install` into `make test-deploy`)
and `TASK-022` (which updates `AGENTS.md`'s release gate).

### TASK-017: Toolchain, static checks, and stdlib-only failure-forensics harness foundation

**Goal:** Eliminate `test-prepare` fragility and build the stdlib-only
failure-forensics and golden-template package.

- [x] Wrap the inline bootstrap checkout script in
  `.github/workflows/test.yml` with `# ci-checkout:begin` and
  `# ci-checkout:end` comments, and update `scripts/toolchain_test.py` to
  extract that block via `textwrap.dedent` and execute it directly with
  `bash -c` (removing fixed-column `line[10:]` and step-order slicing), drop
  `dir="/tmp"`, and isolate `data` in the install idempotency test (TSO-05,
  TSO-13).
- [x] Add `scripts/docs-check.py` (invoked by `docs-check`) validating canonical
  file presence, relative Markdown links and `#heading-anchor` targets across
  `README.md`, `docs/`, and `skills/`, UTF-8 codepoint Hangul rejection (fixing
  `LC_ALL=C` BSD `grep` false positives), retired-reference hygiene, and
  `git diff --check` (TSO-05).
- [x] Upgrade `internal/architecture/architecture_test.go` from raw
  `strings.Contains` to `go/ast` (`TestBaseWritesGoThroughTheGuard`,
  `TestStateMachinesLiveOutsideInterface`), and unify `./internal/architecture`
  plus `./test/scale` into `CHECK_PACKAGES` for single-pass `go vet` and
  `golangci-lint` (TSO-02, TSO-05, TSO-10).
- [x] Create stdlib-only `internal/infra/testsupport` (zero `os/exec`, zero
  `internal/infra/*` imports) providing `PreserveOnFailure`
  (`tmp/test-failures/<pkg>/<test>/` with credential redaction and direct file
  reads), `HermeticGitEnv` (`gc.auto=0`, `gc.autoDetach=false`,
  `maintenance.auto=false`), and callback-driven pre-`sanho init`
  `GoldenTemplate` backed by a package-lifetime `os.MkdirTemp` root cleaned up
  in `TestMain` (never inside a test's `t.TempDir()`), plus unit tests in
  `UNIT_PACKAGES` (TSO-03).

Do not extract `.github/workflows/test.yml`'s bootstrap checkout into a
repo-resident script, and do not alter `scripts/toolchain` verification logic
or CLI runtime behavior.

### TASK-018: Open narrow internal testability seams across CLI and infrastructure adapters

**Goal:** Enable race-free concurrent in-process CLI/adapter testing without
changing any external contract or production default.

- [x] Localize `verbose` per invocation (`root.go:147`), implement `cli.Env`
  and `cli.RunWithEnv`, route **every** `gitx`, `appgit`, and `canonical`
  construction across `internal/interface/cli` (including `init.go`,
  `migrate.go`, `doctor.go`, `clean.go`, `diff.go`, `sync.go`,
  `workspace_discovery.go`, and `inspection_workspace.go`) through shared
  `Env`-applying helpers, convert `Catalog` (`messages.go:1041`) to lazy
  `sync.OnceValue` `cli.Catalog()` (updating `catalog_test.go`'s
  `catalogInfrastructure`), and add the fast non-repo `.git` precheck in
  `openWorkspaceWithPolicy` (TSO-02, TSO-04).
- [x] Implement `fsx.LockOptions` / `fsx.WithFlockOptions` and
  `registry.Options` / `OpenWithOptions` / `ObserveWithOptions` (TSO-04).
- [x] Implement `gitx.WithBaseEnv` (and `opts ...Option` on
  `gitx.NewInspection`), `appgit.Repo.WithExecutable` (`hooks.go:518`) /
  `WithMaxScanSize` (and `opts ...gitx.Option` on `appgit.NewInspection`), and
  `canonical.Options{BaseEnv, Now, Lock, MaxScanSize}` (`EnsureWithOptions`,
  `OpenWithOptions`, `OpenObservationWithOptions`) applied consistently across
  all internal `Store` operations (TSO-04).
- [x] Add seam parity, concurrent `-race` `cli.RunWithEnv`, and hook-target
  tests proving: (a) zero-value defaults and byte-identical `version --json`,
  `version --verbose --json`, and `version --contract --json` outputs, and (b)
  `init`, `migrate`, and `doctor --fix` write `Env.Executable` into every
  installed default-mode hook file (TSO-02, TSO-04).

Do not change public exit codes, JSON schemas, hook script lines, or file
permissions.

### TASK-019: Eliminate prose/help/source string-matching tests and partition `test-unit` vs. `test-deploy-unit`

**Goal:** Partition `UNIT_PACKAGES` vs. `INT_INTERNAL_PACKAGES` in `Makefile`
and make `test-unit` / `test-deploy-unit` pure, parallel, zero-subprocess,
network-free suites.

- [x] Split `UNIT_PACKAGES` and `INT_INTERNAL_PACKAGES` in `Makefile`, update
  `test-package-ownership` to enforce complete union and empty intersection, add
  `NO_NETWORK_ENV` and `-skip '^TestDeploy'` to `test-unit`, and add
  `test-deploy-unit` (`-run '^TestDeploy'`) (TSO-10, TSO-11).
- [x] Convert all `unit`-tier prose, `--help`, retired template wording,
  `errors.go` re-parsing, `discoveryGitFunc`, `sync_inspect_test.go` (to an
  in-memory `CompletionReader` fake), and `journal.trace()` tests per Section
  3.1 (TSO-05, TSO-06).
- [x] Promote pure commit-trailer NUL-log parsing (`ParseCommitTrailerLog`) and
  its 6 tests from `internal/infra/appgit` to `internal/domain/provenance`
  (TSO-06).
- [x] Replace `time.Sleep` and `elapsed >=` assertions in `fsx_test.go` with
  deterministic channels and millisecond `LockOptions` (TSO-01).
- [x] Add `TestDeployScanAtMaxScanSizeBoundary` (`markers_deploy_test.go`) and
  `TestDeployConcurrentRunWithEnvStress` (`concurrency_deploy_test.go`), replace
  any remaining `t.Setenv` with `cli.Env`, and enable `t.Parallel()` across
  `UNIT_PACKAGES` (TSO-06, TSO-10).

Verify `make test-unit`, `make test-deploy-unit`, and
`./scripts/toolchain go test $(UNIT_PACKAGES) -exec 'env PATH=/nonexistent' -count=1 -race`.

### TASK-020: Realign integration tier (`test-int` vs. `test-deploy-int`) with in-process CLI composition and network-free golden Git fixtures

**Goal:** Run all multi-component and real-Git adapter integration tests
in-process under `-race` and `NO_NETWORK_ENV` (`GIT_ALLOW_PROTOCOL=file:ext`)
without `bin/sanho`.

- [x] Update `Makefile` `test-int` (dropping `cli-build`, adding `NO_NETWORK_ENV`
  with `GIT_ALLOW_PROTOCOL=file:ext` and `-skip '^TestDeploy'`) and add
  `test-deploy-int` (`-run '^TestDeploy'`) (TSO-07, TSO-10).
- [x] Migrate `test/cli/integration` from `exec.Command(cliBinary)` to
  in-process `cli.RunWithEnv` plus the `TestMain` `SANHO_INTEGRATION_HELPER=1`
  re-exec dispatcher and `<binDir>/sanho` wrapper; run `PATH` `git`-shim tests
  (`TestShowObservationDoesNotLazilyFetch` and `TestExplicitTargetRefusals`
  `probe`) through `<binDir>/sanho` as a child process with a positive control
  proving wrapper interception, and remove `version_test.go`'s redundant
  `go build` (TSO-03, TSO-05, TSO-07).
- [x] Wire `GoldenTemplate` (package-lifetime `TestMain` temp dir, pre-`sanho init`
  seeds), `HermeticGitEnv`, `PreserveOnFailure`, and millisecond `LockOptions`
  across `internal/infra/{gitx,appgit,canonical}`, `test/docsync`, and
  `test/cli/integration`; replace existing `t.Setenv` calls (`observation_test.go`,
  `surface_test.go`, `workspace_target_test.go`) with fixture-scoped `cli.Env`
  before enabling `t.Parallel()` (TSO-03, TSO-07).
- [x] Use `16 << 10` `MaxScanSize` options for routine `test-int` size-limit
  tests and move real `10 MiB + 1` blob tests plus 20-iteration / multi-racer
  loops in `canonical/{merge_race_test.go,clone_race_test.go}` to `TestDeploy*`
  (`test-deploy-int`) (TSO-10).
- [x] Remove `time.Sleep` and `elapsed >=` assertions in `gitx/runner_test.go`
  and `observation_test.go`, and add real `gitx` linked-worktree/bare/symlink
  discovery coverage replacing `discoveryGitFunc` (TSO-01, TSO-05).

Verify `rm -f bin/sanho && make test-int && make test-deploy-int`.

### TASK-021: Streamline E2E suites (`test-e2e` vs. `test-deploy-e2e`) for flaky-free process isolation and cadence separation

**Goal:** Eliminate E2E cleanup/env/vacuous-pass defects, add process-level
`"state": "changed"` inspection coverage, and separate routine `test-e2e` from
`test-deploy-e2e` / `make test-deploy`.

- [x] Update `Makefile` `test-e2e` (`-skip '^TestDeploy'`), add
  `test-deploy-e2e` (`-run '^TestDeploy'`) and `test-deploy`, clear stale
  `tmp/test-failures/` at top-level `test` / `test-deploy` entry, and update
  `test-scale` as a focused alias (TSO-10, TSO-12).
- [x] Wire `HermeticGitEnv` (`gc.auto=0`, `gc.autoDetach=false`,
  `maintenance.auto=false`), `TestMain`-managed pre-`sanho init`
  `GoldenTemplate`, and `PreserveOnFailure` into `test/cli/e2e/harness_test.go`,
  and change empty `SANHO_CLI_BINARY` handling from `os.Exit(0)` to `os.Exit(1)`
  (TSO-03, TSO-09).
- [x] Replace process-global `t.Setenv` / `os.Unsetenv` in
  `test/cli/e2e/observation_contract_test.go` with per-command child
  `exec.Cmd.Env` slices and enable `t.Parallel()` (TSO-09).
- [x] Add a deterministic Git-wrapper barrier test in
  `test/cli/e2e/inspection_execution_test.go` proving process-level
  `sanho sync --inspect --json` exits `0` with `"state": "changed"` when `HEAD`
  or `sync.json` mutates mid-inspection (TSO-08).
- [x] Keep core lifecycle, 6-hook (Husky v9 coverage lives in
  `test/cli/integration/migrate_test.go`), conflict/continue/inspection,
  cockpit observation `C01`..`C13`, single-pass conflict race, and exit-code `2`
  boundaries in `test-e2e` (retaining `TestS11JSONSchemasAndErrorChannel` and
  `TestTheThreeSyncModesAreMutuallyExclusive` intentionally for process-level
  coverage), and rename `TestGuidanceClosure`, `TestC1...`, 5x
  `TestC2TwoWorkspacesRacing...`, `test/install`, and `test/scale` (removing its
  `SANHO_SCALE` skip guard) to `TestDeploy*` for `test-deploy-e2e` (TSO-09,
  TSO-10).

Verify zero `os.Setenv`/`os.Unsetenv`/`t.Setenv` calls in `test/cli/e2e`, zero
`.git/objects/info/packs` cleanup races across `-count=3` stress checks, and
passing `make test-e2e` + `make test-deploy`. Do not cut a release before
`TASK-022` updates `AGENTS.md`.

### TASK-022: Align Gaori, JavaScript-Action-free CI triggers, and canonical release/validation documentation, and run full Epic verification

**Goal:** Align `.gaori/tester.yaml`, `.github/workflows/test.yml`, and all
canonical documentation with the delivered `make test` + `make test-deploy`
gates, and verify both pipelines end to end.

- [x] Update `.gaori/tester.yaml` (9 commands: `prepare`, `unit`, `integration`,
  `e2e`, `all`, `deploy-unit`, `deploy-int`, `deploy-e2e`, `deploy` with
  `deploy-e2e: 2400` and `deploy: 4500`) and `.github/workflows/test.yml`
  (`tags: ["v*"]` and `workflow_dispatch` running `make test` +
  `make test-deploy`, updated comments, zero JavaScript Actions, and a
  shell-only `if: failure()` step printing redacted
  `tmp/test-failures/*/*/failure-summary.txt` files to the job log) (TSO-12,
  TSO-13).
- [x] Reconcile `AGENTS.md` (updating project test descriptions, Gaori command
  IDs, Release Verification Full Gate to require both `make test` and
  `make test-deploy` / Gaori `all` + `deploy`, and Reduced Gate prerequisites),
  `README.md` (`Validation`), `docs/architecture.md`, `docs/operations.md`, and
  `docs/hands-on-testing.md` (promoting `(planned)` notes) (TSO-14).
- [x] Remove the two delivered entries (*"Intermittent E2E fixture cleanup"* and
  *"Changed inspection process coverage"*) from
  `docs/deferred-feedback/README.md` (TSO-14).
- [x] Run `make test` and `make test-deploy` (via Gaori when available), record
  passive test-count and duration observations without timing thresholds, and
  prepare Epic acceptance evidence against TSO-01 through TSO-14 (TSO-01,
  TSO-14). (Coordinator owns final Gaori verification runs.)

## Scenario matrix

| ID | Scenario | Required result |
|---|---|---|
| S01 | `LC_ALL=C make test-prepare` and `LC_ALL=en_US.UTF-8 make test-prepare` | Both pass; marker-extracted CI checkout test passes; relative Markdown links/anchors resolve; Hangul bytes fail; UTF-8 punctuation in English docs succeeds |
| S02 | Production `.go` file calls an aliased `wsstate.SaveBase` outside `basewrite.go`, or comment mentions `wsstate.SaveBase(` | `go/ast` guard rejects the aliased call and ignores the comment |
| S03 | A simulated test fails vs. passes under `PreserveOnFailure` | Failing test writes redacted bundle + `failure-summary.txt` under `tmp/test-failures/<pkg>/<test>/` without spawning `git`; passing test leaves zero files |
| S04 | `version --json`, `version --verbose --json`, and `version --contract --json` before and after `TASK-018`; `init`, `migrate`, and `doctor --fix` run with custom `Env.Executable` | Version outputs are byte-identical; every installed default hook file points to `Env.Executable` |
| S05 | Concurrent `cli.RunWithEnv` goroutines alternate `--verbose`, `-C`, `WorkDir`, and `SANHO_HOME` under `-race` | Zero data races and zero host `cwd`/env mutations |
| S06 | `UNIT_PACKAGES` run with `-exec 'env PATH=/nonexistent'` and `NO_NETWORK_ENV` | 100% pass; zero external subprocesses or network attempts |
| S07 | Non-normative English wording in a CLI message or `--help` paragraph is edited while preserving command tokens, OIDs, and JSON codes | Unit tests continue to pass without prose-lock breakage |
| S08 | `test-int` and `test-deploy-int` run under `NO_NETWORK_ENV` (`file:ext`) and `-race` after `rm -f bin/sanho`, exercising real `git commit`/`git push` hooks, `migrate` hooks, `ext::` lazy-fetch sentinels, and `PATH` `git`-shim probes | 100% pass via `<binDir>/sanho` `TestMain` re-exec with positive wrapper-interception proof, zero recursion, and `-race` coverage |
| S09 | `HEAD` or `sync.json` changes at a deterministic Git-wrapper barrier mid-`sanho sync --inspect --json` in `test-e2e` | Exits `0` with `"state": "changed"`, invalidated checks, `recovery: null`, and zero unintended writes |
| S10 | Registry or clone lock is held by another holder during `status` / `state` / `EnsureWithOptions` in `test-int` | Millisecond `LockOptions` deterministically exercises `registry_lock_timeout` / clone lock contention with zero 5s sleeps |
| S11 | `test/cli/e2e` runs repeatedly (`-count=3`) with parallel `TestObservationContract`, and runs once with `SANHO_CLI_BINARY` unset | Zero `.git/objects/info/packs` cleanup errors and zero global env mutations; unset `SANHO_CLI_BINARY` fails closed with exit `1` |
| S12 | `make test` runs end to end | Executes `test-prepare` -> `test-unit` -> `test-int` -> `test-e2e`, skipping all `TestDeploy*` functions |
| S13 | `make test-deploy` runs end to end | Executes `test-deploy-unit` -> `test-deploy-int` -> `test-deploy-e2e` (`TestDeployGuidanceClosure`, race loops, 10 MiB caps, `install`, unskipped `scale`) with zero overlap with `make test` |
| S14 | An internal Go package is added without being listed in `UNIT_PACKAGES` or `INT_INTERNAL_PACKAGES` (or listed in both) | `test-package-ownership` fails in `test-prepare` |
| S15 | Gaori parses `unit`, `integration`, `e2e`, `deploy-unit`, `deploy-int`, and `deploy-e2e` | Single `go test -count=1 -v` stream per command yields exact test counts without premature Gaori timeout |

## Verification discipline and closeout

Use repository-standard Make targets and the configured Gaori command IDs for
long or noisy checks, as `AGENTS.md` requires. Run narrow package checks first,
run `make test` at every Task boundary, and run both `make test` and
`make test-deploy` in `TASK-022`. An independent Mulgae review requires the
repository's explicit authorization.

Tests use disposable repositories and isolated homes. Never touch real user
remotes or `~/.sanho`, and never cite ignored `tmp/test-failures/` artifacts as
durable documentation evidence.

Planning-time checks validate these documents, formatting, and relative
links/anchors only. They do not satisfy implementation acceptance, complete a
Task, or alter Sanho runtime behavior.

## Epic closeout after Task completion

After `TASK-022` completes and Master explicitly accepts the Epic, retain
durable verification rules and operational guidance in their canonical owners,
remove this temporary dossier and its `docs/todo/README.md` entry, replace the
roadmap's `Detailed SOT` link with `Canonical Outcomes`, and transition
`EPIC-005` to `Completed`.
