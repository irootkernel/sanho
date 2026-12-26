# Sanho Roadmap

This file is the sole owner of adopted Epic and Task identity, ordering,
dependencies, lifecycle vocabulary, and current status for the Sanho delivery
scope.

## Identity policy

- Epic IDs match `EPIC-[0-9]{3,}`.
- Task IDs match `TASK-[0-9]{3,}`.
- Epic and Task sequences are independent and monotonic in this roadmap.
- New IDs use the greatest number ever allocated for their kind plus one.
- IDs are never reused after completion, deletion, deferral, or migration.
- Identity does not encode execution order; roadmap order and dependencies do.

## Lifecycle

The lifecycle values are `Planned`, `In Progress`, `In Review`, `Completed`,
`Deferred`, and `Blocked`. Epic status remains independent from child Task
status and changes only after explicit Epic acceptance.

An active Epic with member Tasks links one scope-local dossier through the
`Detailed SOT` field. Closeout promotes durable outcomes, removes the dossier,
replaces that field with `Canonical Outcomes` links, and then transitions the
Epic.

## Epic summary

| Epic | Title | Status |
|---|---|---|
| EPIC-001 | [Sanho skill modernization for GPT-6 Astra](#epic-001-sanho-skill-modernization-for-gpt-6-astra) | Completed |
| EPIC-002 | [Integrate Sanho with the Aquarium development channel](#epic-002-integrate-sanho-with-the-aquarium-development-channel) | Completed |
| EPIC-003 | [Structured diagnostics and sync inspection](#epic-003-structured-diagnostics-and-sync-inspection) | Completed |
| EPIC-004 | [Aquarium cockpit observation](#epic-004-aquarium-cockpit-observation) | Completed |
| EPIC-005 | [Test suite architecture and testability seam overhaul](#epic-005-test-suite-architecture-and-testability-seam-overhaul) | Completed |

## EPIC-001: Sanho skill modernization for GPT-6 Astra

- Status: Completed
- Objective: Make the source-distributed Sanho skill concise and conditional
  while preserving current Git, synchronization, and authorization contracts.
- Canonical Outcomes: [Sanho skill](../../skills/use-sanho/SKILL.md),
  [distribution guidance](../deployment.md),
  [agent verification and Aquarium intake](../implementation-tips/agent-skill-verification.md)
- Dependencies: None. Aquarium integration consumes the resulting local source
  and does not block this Epic.
- External mapping: Aquarium's proposal label `SKILL-07` maps to this Epic and
  its single member Task. It is not a Sanho roadmap identifier.

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-001 | Restructure and verify the Sanho skill for GPT-6 Astra | Completed | None |

TASK-001 delivers the skill, affected references and distribution guidance,
directly related documentation corrections, and prepared agent verification.
Master explicitly accepted Epic closeout with the manual Astra scenarios
unperformed. Those scenarios remain available in the canonical verification
guide; completion does not claim observed agent behavior or performance gains.

## EPIC-002: Integrate Sanho with the Aquarium development channel

- Status: Completed
- Objective: Build Sanho from an exact local commit, integrate its foreground
  executable with `~/.aquarium-dev`, and return verified candidate evidence to
  Aquarium while preserving production installation and native Git behavior.
- Canonical Outcomes: [verbose version contract](../cli-json.md)
- Historical sources:
  [historical producer and verification targets](https://github.com/irootkernel/sanho/blob/857c8b2ea1ef81bbe2f61e2e2c0d4108422f565a/Makefile),
  [historical runtime and build contract](https://github.com/irootkernel/sanho/blob/857c8b2ea1ef81bbe2f61e2e2c0d4108422f565a/docs/architecture.md),
  [historical development deployment guidance](https://github.com/irootkernel/sanho/blob/857c8b2ea1ef81bbe2f61e2e2c0d4108422f565a/docs/deployment.md),
  [historical Aquarium consumer tests](https://github.com/irootkernel/sanho/tree/857c8b2ea1ef81bbe2f61e2e2c0d4108422f565a/test/aquariumdev)
- Dependencies: Aquarium's existing foreground producer contract and native
  development manager. EPIC-001 remains completed and is not reopened.
- External mapping: Aquarium EPIC-002 / TASK-014 owns consumer integration
  acceptance; Aquarium TASK-015 owns final cross-project cold validation.
  Those identifiers belong to Aquarium's separate roadmap namespace.

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-002 | Implement the Aquarium foreground producer and build identity | Completed | None |
| TASK-003 | Verify exact-commit builds and publication failure boundaries | Completed | TASK-002 |
| TASK-004 | Integrate the canonical checkout and hand off the verified candidate | Completed | TASK-003 |

Master explicitly accepted Epic closeout after all three Tasks completed. This
Epic delivered the producer, isolated and native-consumer verification,
approved host integration, and return handoff. Completing it does not complete
Aquarium TASK-014 or TASK-015. TASK-011 retires the development-channel
integration while preserving this accepted historical outcome; the historical
links above retain the pre-retirement source.

## EPIC-003: Structured diagnostics and sync inspection

- Status: Completed
- Objective: Combine structured recovery diagnoses and read-only active-sync
  inspection so operators and agents can understand the actual local Continue
  guards without parsing human error messages or retrying mutations.
- Canonical Outcomes: [CLI JSON](../cli-json.md#sync-inspection),
  [assessment architecture](../architecture.md#structured-diagnostics-and-sync-inspection),
  [operations](../operations.md), [recovery](../recovery.md),
  [source guidance](../../skills/use-sanho/SKILL.md),
  [inspection scenarios](../../test/cli/e2e/inspection_parity_test.go),
  [agent verification](../implementation-tips/agent-skill-verification.md#structured-completion-diagnostics)
- Dependencies: Existing sync completion guards, CLI guidance catalog, and Git
  adapters. No new external service or runtime dependency. TASK-005's existing
  recovery wording must be preserved and reconciled, but its separate review
  status is not changed or made a runtime implementation dependency.
- Scope: Additive typed error details, one shared completion assessment,
  `sanho sync --inspect [--json]`, strict inspection reader admission,
  HEAD/object-read correctness fixes, safety/compatibility regression coverage,
  and source guidance. No automatic recovery, publication preview expansion,
  workspace-wide scanner, state migration, or release-version change.
- Execution order: TASK-006, TASK-007, TASK-008, TASK-009, then TASK-010.

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-006 | Extract the shared read-only completion assessment | Completed | None |
| TASK-007 | Add structured error details through the guidance catalog | Completed | TASK-006 |
| TASK-008 | Deliver local read-only sync inspection | Completed | TASK-007 |
| TASK-009 | Verify cross-surface parity and failure boundaries | Completed | TASK-008 |
| TASK-010 | Update consumer guidance and prepare Epic acceptance | Completed | TASK-009 |

The five Tasks delivered additive typed diagnoses, shared completion assessment,
read-only sync inspection, real Git and CLI failure-boundary coverage, and
conditional consumer guidance. Focused checks and the complete `make test`
gate passed. Whole-Epic validation reconciled the requirements, canonical
contracts, tests, and independent six-role review.

Master accepted Epic closeout with manual agent cases SDI-M1 through SDI-M5
unperformed. Automatic fixtures verify CLI behavior; they do not establish
observed agent decisions or older-installed-binary behavior. The manual
verification guide retains those scenarios for later observation. Independent
follow-ups remain in [deferred feedback](../deferred-feedback/README.md).
No release, installation, activation, push, or real-remote operation is part
of this closeout.

## EPIC-004: Aquarium cockpit observation

- Status: Completed
- Objective: Give Gul, the Aquarium cockpit, a declared and poll-safe
  read-only way to observe Sanho without depending on the working directory,
  on human error text, or on undeclared read effects.
- Canonical Outcomes: [CLI JSON contract](../cli-json.md#cockpit-observation-contract),
  [architecture](../architecture.md#cockpit-observation-execution),
  [operations](../operations.md),
  [deferred feedback](../deferred-feedback/README.md),
  [Sanho skill](../../skills/use-sanho/SKILL.md),
  [inspection reference](../../skills/use-sanho/references/inspection.md),
  [E2E observation contract suite](../../test/cli/e2e/observation_contract_test.go),
  [changelog](../../CHANGELOG.md)
- Dependencies: Existing CLI JSON documents, error codes, workspace discovery,
  registry, and Git adapters. No new external service or runtime dependency.
  Gul may read v0.2.10 output first; only its switch to the handshake, `-C`,
  and background polling waits for this Epic (Gul gate K4). Until
  TASK-015 ships, Gul runs `status` and every other read that opens the
  registry only on an explicit user request; background polling of those
  reads opens with TASK-015 (decision D34 of the specification below).
- External mapping: The Gul repository (`irootkernel/gul`),
  `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1",
  Rev 1.5.0, commit `6c9ee96a9120ca8d4f7f56a203d8e4811dc0e39c`, defines the
  CLI observation profile, error-table rule, and tool registration this Epic
  implements.
  Gul's own roadmap owns the consumer work; its identifiers are not Sanho
  roadmap identifiers.
- Scope: The declared read set with schema names, a static per-code error
  table, field sensitivity, and declared read effects; `-C <path>` with one
  workspace discovery implementation; the `sanho version --contract --json`
  handshake; poll-safe reads; and consumer guidance. No daemon, Aquarium
  envelope, context refs, refresh or mutation path for Gul, change to the
  existing version documents, state migration, or release-version change.
- Execution order: TASK-012, TASK-013, TASK-014, TASK-015, then TASK-016.

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-012 | Define the cockpit observation contract | Completed | None |
| TASK-013 | Add explicit target selection and converge workspace discovery | Completed | TASK-012 |
| TASK-014 | Publish the contract handshake | Completed | TASK-013 |
| TASK-015 | Make observation reads poll-safe | Completed | TASK-014 |
| TASK-016 | Verify the contract end to end and update consumer guidance | Completed | TASK-015 |

The five Tasks and assembled-Epic integration validation delivered the
Rev 1.5.0 cockpit observation contract, `-C <path>` / `--directory <path>`
target selection with converged single workspace discovery, the
`sanho version --contract --json` handshake publishing 7 `read_schemas`,
18 static `errors`, and root `observation_reads_hardened: true`, poll-safe
read-only Git and registry execution (`siblings_status` on `status --json`
with unchanged existing `version --json` and `version --verbose --json`
outputs), fresh-binary E2E and integration verification, and English-only
source skill guidance. The complete `make test` gate passed on the final
remediated candidate.

Master accepted Epic closeout with automated structural verification of
`skills/use-sanho/` completed and manual host-agent scenario checks
unperformed, and with `base_not_corroborated` verified through handshake
metadata and unit guard/renderer coverage. Gul owns downstream consumer
adoption and polling activation against `observation_reads_hardened: true`.
No release, host installation, push, or real-remote operation is part of
this closeout.

## EPIC-005: Test suite architecture and testability seam overhaul

- Status: Completed
- Objective: Realign Sanho's automated verification into a non-overlapping,
  deterministic pyramid split across routine development (`make test`:
  `test-prepare` -> `test-unit` -> `test-int` -> `test-e2e`) and closeout/release
  verification (`make test-deploy`: `test-deploy-unit` -> `test-deploy-int` ->
  `test-deploy-e2e`), enforcing network-free `unit` and `int` layers, narrow
  internal testability seams, default failure-artifact preservation, and zero
  prose-matching tests while keeping every public CLI, JSON, Git, and
  persistence contract unchanged.
- Canonical Outcomes: [Makefile](../../Makefile),
  [Gaori config](../../.gaori/tester.yaml),
  [CI workflow](../../.github/workflows/test.yml),
  [documentation check](../../scripts/docs-check.py),
  [testsupport package](../../internal/infra/testsupport/),
  [repository guidance](../../AGENTS.md),
  [README validation](../../README.md#validation),
  [architecture](../architecture.md),
  [operations](../operations.md),
  [hands-on testing](../hands-on-testing.md),
  [deferred feedback](../deferred-feedback/README.md)
- Dependencies: Existing CLI commands, guidance catalog, architecture checks,
  Git/filesystem adapters, and `.gaori/tester.yaml`. No new external runtime
  dependency or persistent schema change.
- Scope: Marker-delimited inline CI checkout testing (`# ci-checkout:begin` /
  `# ci-checkout:end`), UTF-8-safe structural `docs-check`, and `go/ast`
  architecture checks; stdlib-only failure-forensics and `TestMain`-lifetime
  pre-`init` golden-template support (`internal/infra/testsupport`); narrow
  internal seams (`cli.RunWithEnv`, localized `verbose`, lazy `cli.Catalog()`,
  shared `Env`-applying CLI constructors across all `gitx`/`appgit`/`canonical`
  call sites, `fsx.WithFlockOptions`, `gitx.WithBaseEnv`,
  `appgit.Repo.WithExecutable` / `WithMaxScanSize`, and `canonical.Options`);
  1:1 conversion of prose/help/source string-matching tests to behavioral and
  structural checks; unconditional `NO_NETWORK_ENV` (`file:ext`) across `unit`
  and `int`; disjoint routine (`-skip '^TestDeploy'`) vs. closeout/release
  (`-run '^TestDeploy'`) execution with in-process `-race` CLI integration
  (`TestMain` hook and `PATH`-shim re-exec), process-level `sync --inspect`
  `"state": "changed"` barrier coverage in `test-e2e`, flaky-free E2E
  environment isolation, and `.gaori/tester.yaml` / JavaScript-Action-free CI /
  canonical release-gate documentation alignment. Zero quantitative latency
  assertions or percentage-speedup gates; CLI lifecycle extraction to
  `internal/usecase` and unrelated deferred feedback items remain out of scope.
- Execution order: TASK-017, TASK-018, TASK-019, TASK-020, TASK-021, then
  TASK-022.

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-017 | Toolchain, static checks, and stdlib-only failure-forensics harness foundation | Completed | None |
| TASK-018 | Open narrow internal testability seams across CLI and infrastructure adapters | Completed | TASK-017 |
| TASK-019 | Eliminate prose/help/source string-matching tests and partition `test-unit` vs. `test-deploy-unit` | Completed | TASK-018 |
| TASK-020 | Realign integration tier (`test-int` vs. `test-deploy-int`) with in-process CLI composition and network-free golden Git fixtures | Completed | TASK-019 |
| TASK-021 | Streamline E2E suites (`test-e2e` vs. `test-deploy-e2e`) for flaky-free process isolation and cadence separation | Completed | TASK-020 |
| TASK-022 | Align Gaori, CI triggers, and canonical release/validation documentation, and run full Epic verification | Completed | TASK-021 |

Each Task updates its own tier's `Makefile` targets as needed so `make test`
stays green at every Task boundary without modifying public CLI, JSON, Git, or
persistence contracts. `TASK-017` establishes UTF-8-safe documentation checks,
`go/ast` architecture checks, and stdlib-only failure artifact preservation;
`TASK-018` opens zero-value-compatible internal seams; `TASK-019` through
`TASK-021` realign the `unit`, `int`, and `e2e` tiers across routine and deploy
cadences while resolving the adopted fixture-cleanup and inspection-change
items; and `TASK-022` aligns `.gaori/tester.yaml`, CI tag/`workflow_dispatch`
triggers, and canonical release-gate documentation (`AGENTS.md`, `README.md`,
and `docs/`).

The six Tasks delivered marker-delimited inline CI checkout extraction,
UTF-8-safe link/anchor `docs-check.py` with unit tests, `go/ast` architecture
guards in unified `CHECK_PACKAGES`, stdlib-only `internal/infra/testsupport`,
zero-value-compatible internal testability seams across CLI and infrastructure
adapters, partitioned zero-subprocess network-free `UNIT_PACKAGES` and
in-process `-race` `INT_PACKAGES` with `TestMain` re-exec, disjoint routine
(`-skip '^TestDeploy'`) vs. closeout/release (`-run '^TestDeploy'`) cadences
including process-level `sync --inspect --json` `"state": "changed"` barrier
coverage, aligned `.gaori/tester.yaml` (9 commands) and JavaScript-Action-free
`.github/workflows/test.yml` (`v*` tag / `workflow_dispatch` triggers and
shell-only `if: failure()` summary output), and reconciled canonical
release-gate documentation (retiring the two adopted deferred-feedback items
while preserving the five remaining items verbatim).

All nine Gaori commands (`prepare`, `unit`, `integration`, `e2e`,
`deploy-unit`, `deploy-int`, `deploy-e2e`, `all`, `deploy`) passed with zero
failures, zero skips, and zero overlap across 682 unique top-level tests parsed
from the raw Go test logs. Whole-Epic independent evaluation and technical
review accepted all TSO-01 through TSO-14 requirements with zero blocking
findings. Master explicitly accepted Epic closeout with non-blocking Low
follow-up observations left as-is, with durable no-latency-gate and
`SANHO_TEST_ARTIFACTS_DIR` rules promoted to `AGENTS.md`, and with hosted
GitHub Actions execution (`v*` tag, `workflow_dispatch`, `if: failure()`
summary output) remaining `runtime unverified`. No release, host installation,
push, or real-remote operation is part of this closeout.

## Standalone tasks

| Task | Title | Status | Dependencies |
|---|---|---|---|
| TASK-005 | Correct Sanho skill recovery guidance for rejected sync and push outcomes | Completed | None |
| TASK-011 | Remove aquarium-dev integration | Completed | None |
| TASK-023 | Unify read-only LFS inspection admission and CLI edge guards for v0.2.11 | Completed | None |

TASK-005 checks Aquarium's Low review findings R8-06, R8-13, and R8-14 against
current Sanho behavior. It clarifies the existing refresh authorization, the
distinct `sync --continue` refusals, and a failed application push after docs
publication. Acceptance requires source guidance consistent with native CLI
recovery, structural checks, and explicit reporting of unperformed agent
scenarios. The review IDs are external findings, not Sanho roadmap IDs.

### TASK-011: Remove aquarium-dev integration

- Parent Epic: None (standalone task).
- Objective: Remove aquarium-dev-only producer targets, tests, and current
  guidance while preserving supported Sanho builds and public CLI contracts.
- Requirements: Preserve historical release notes and accepted EPIC-002 work;
  verify normal build and CLI behavior; report unsupported host detachment to
  Aquarium as a remaining shared dependency without editing managed records.
- Acceptance: Complete repository checks and the six-role Mulgae review pass;
  source changes and host detachment gaps are reported separately to Aquarium.
  Final Task acceptance remains a separate Master decision.
- Dependencies: None. Shared-manager retirement remains owned by Aquarium.

### TASK-023: Unify read-only LFS inspection admission and CLI edge guards for v0.2.11

- Parent Epic: None (standalone task).
- Objective: Eliminate the false global `git-lfs` rejection in
  `sanho sync --inspect` and align CLI environment/flag edge cases ahead of the
  consolidated `sanho v0.2.11` Sync Window 1 release while preserving backward
  compatibility for `sanho version --contract --json`.
- Requirements: Replace `admitWorktreeRead`'s blanket global `filter.*.clean` /
  `filter.*.process` refusal in `internal/infra/appgit/inspection.go` (and align
  `worktreeReader` across `internal/infra/appgit/inspection.go` and
  `internal/infra/appgit/observation.go`) with the `docs/`-scoped
  `git check-attr` inspection and
  `-c filter.<driver>.clean= -c filter.<driver>.process= -c filter.<driver>.required=false`
  neutralization policy already proven in `observation.go`, updating affected
  canonical filter-refusal documentation (`docs/architecture.md`,
  `docs/cli-json.md`, `skills/use-sanho/references/inspection.md`,
  `docs/implementation-tips/agent-skill-verification.md`) and
  `TestInspectionConfigurationAdmission`; honor explicit Git author environment
  precedence (`GIT_AUTHOR_EMAIL`, falling back to `git config` `author.email` /
  `user.email` while continuing to fail closed when unset without consulting
  `GIT_COMMITTER_EMAIL` or guessed `git var GIT_AUTHOR_IDENT` fallbacks) in
  `internal/interface/cli/init.go` (`gitUserEmail`); normalize mutually
  exclusive `--abort` / `--continue` / `--rebase-onto` flag conflicts in
  `internal/interface/cli/sync.go` (`syncFlags.mode()`) to `invalid_arguments`
  while keeping human error text unchanged (adopting and retiring
  `docs/deferred-feedback/README.md`'s `Legacy sync mode error codes` entry);
  and leave host `~/.local/bin/sanho` untouched while `Gul INIT-08` is active.
- Acceptance: `make test` and `make test-deploy` pass with regression tests
  covering global `git-lfs` hosts, real `docs/` filter rejection, explicit
  `GIT_AUTHOR_EMAIL` precedence with fail-closed missing-email refusal, and
  `invalid_arguments` flag-conflict parity; `make docs-check` and
  `git --no-pager diff --check` pass with zero errors.
- Dependencies: None.
