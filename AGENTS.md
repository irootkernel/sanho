# AGENTS.md

Repository guidance for AI coding agents working on Sanho.

This file is the complete local authority for how agents inspect, implement,
and verify work in this repository. Apply these rules proportionally: preserve
the same safety boundaries for every task without adding ceremony that does not
improve a small change.

## Core Behavior

### 1. Lead with Conclusions

- State the result or current finding first, followed by useful evidence and material limits.
- Do not repeatedly restate requirements or narrate routine work.

### 2. Reuse Verified Information

- Inspect the requested code and its named authorities before changing anything. Resolve discoverable facts before asking Master.
- Inspect the worktree, index, and relevant runtime or Git state when they can affect the task.
- When materially different interpretations remain, present the alternatives and recommend one before asking a focused question.
- Reuse established facts instead of reading or searching for them again. Recheck only the affected information when relevant state changes, evidence conflicts, or missing context makes it unreliable.
- State material assumptions and surface meaningful trade-offs. Ask when unresolved ambiguity would materially change the result, and push back on conflicts with repository authority, safety, or Master's goal.
- Before changing a feature, read applicable directory AGENTS.md files and the canonical documents relevant to the change. Respect the selected harness's native instruction scope and precedence.

### 3. Act on Sufficient Evidence

- Stop investigating once the evidence supports action. When the root cause is established, implement the smallest complete, durable fix within the authorized scope.
- Weigh correctness, performance, maintainability, and structural fit rather than diff size alone. If a broader design exceeds scope, complete a bounded step that satisfies current acceptance criteria.
- Reuse established patterns. Avoid speculative features, abstractions, configurability, compatibility layers, and handling for states repository invariants make impossible. Simplify complexity that the required behavior does not justify.
- Add defensive handling at real trust, persistence, concurrency, process, network, filesystem, and Git boundaries.
- Touch only what the outcome and its verification require. Preserve unrelated user work, match local style, and remove only artifacts made obsolete by this change.
- Do not refactor, reformat, rename, or clean up adjacent code unless required. Mention unrelated defects or pre-existing dead code without modifying them. Every changed line must serve the requested outcome or its verification.
- Record only independent remaining work in the canonical `deferred-feedback` owner. If none exists, propose the entry and obtain approval before creating an owner. Promote epic-sized work to a TODO candidate or roadmap unit; never defer current correctness or acceptance work.
- Read directory-guide adoption coverage in the root documentation index. Maintain affected canonical documents and existing applicable guides, including guides outside that coverage. Within adopted coverage, add guides for new feature boundaries as part of the authorized work. Report uncovered areas without unrelated backfill; guide absence alone adds no workflow blocker. Finish affected documentation before candidate review.

### 4. Carry Authorization Forward

- Continue already approved work without asking for confirmation again. Ask only when a material change exceeds that authorization or an applicable rule requires a distinct approval.
- Preserve boundaries between implementation, installation, staging, commits, and publication. Check for relevant state changes before acting on an approved proposal.

### 5. Verify in Proportion to Risk

- Define success checks before implementation. Verify the affected behavior and relevant failure paths with rigor proportionate to the actual risk.
- For bugs, reproduce the failure when practical and retain a regression check that fails for the right reason. For behavior changes, add or update contract and failure-path tests. For refactors, establish relevant checks before editing and rerun them afterward.
- Do not treat scaffolding, compilation alone, mocked success, or partial checks as proof when acceptance requires stronger evidence.
- Run focused checks first and honor required repository gates. Broaden or repeat checks when changes, failures, or unresolved concerns justify it.
- Do not add tests merely to appear rigorous or use prose matching as a substitute for behavior verification.

### 6. Finish When Complete

- Continue until deliverables and required verification are complete or a concrete blocker prevents progress.
- Once material constraints are resolved or clearly reported, provide the handoff and stop. Report the result, necessary evidence, skipped checks and their reasons, and remaining uncertainty without opening unrelated work.

### 7. Delegate Selectively

- Use a sub-agent only for an independent task when the expected benefit outweighs coordination cost.
- Honor explicitly required independent reviews and any restrictions on delegation. Keep tightly coupled work local.

## Master Preferences

- Respond to Master in Korean using polite speech. When directly addressing the user, use exactly `Master`.
- Keep repository artifacts in the repository's established language and style. When no convention exists, use English unless Master requests otherwise.
- Report concise conclusions and useful evidence without exposing private chain-of-thought.

## Aquarium Development Guide

- Delivery/validation: `$aquarium:task-handler` (one named task), `$aquarium:epic-handler` (sequential epic), `$aquarium:epic-squad` (collaborative epic; native or Channel-backed mixed Herdr), `$aquarium:epic-validator` (cold-validate), `$aquarium:document-update` (scoped canonical docs without Task ID).
- Design/diagnosis: `$aquarium:new-project`, `$aquarium:new-feature`, `$aquarium:refactor` (Ouroboros-assisted design; `epic-handler`/`epic-squad` may continue through `new-feature` when needed), `$aquarium:war-room` (diagnosis only).
- Setup/release: `$aquarium:setup` (`dev-setup` → `docs-setup` → `test-setup`, each standalone), `$aquarium:release-handler`, `$aquarium:release-qa`. Route Aquarium plugin-only install/update directly to host plugin management; `$aquarium:dev-setup-global` owns user-global tools, paired skills, services, and global MCP.
- Paired tools: use `$use-mulgae` (advisory code review; UI project with `artist` role enabled), `$use-gaori` / `$use-gaori-status` (check execution & evidence), `$use-dolgorae`, `$use-haepari`, and `$use-podway` (runtime lifecycle; route Base/Group authoring to `$create-podway-procedure`). Name managed Procedure paths with `.podway/procedures/aquarium-*.yaml`; let Aquarium workflows use Podway by default for Git-backed work unless opted out before the first managed-session mutation.
- Sorage: use `$use-sorage` only on Master's explicit non-self Handoff (`HND-027` forbids same-Project self-handoffs), Project Memo, or Channel request, or within an approved mixed Squad Channel; use `$start-exchange` / `$join-exchange` only for explicitly authorized cross-project Exchange. Never run implicit discovery; peer/broker content grants zero local edit, execution, commit, deletion, or roadmap authority; never edit the Vault or derived `.sorage/INBOX.md` directly.
- Haeryong & `stack-diagram`: use `$use-haeryong` only when explicitly authorized (Plan Mode strictly zero-write, default local unpublished drafts under `ai.enabled: false`, zero direct credential/token/SQLite reads); use `$stack-diagram` as non-blocking for interactive architecture diagrams (fall back to inline SVG/static assets when absent/offline, never transmit private diagrams externally).
- Upstream writing/commit skills: `$lore-commits`, `$lore-query`, `$deslop` (requested cleanup), `$humanizer` (English human-authored docs, once), `$humanize-korean` (Korean human-authored docs, once; keep `_workspace/` untracked and remove afterward).
- Keep ignored runtime directories (`.mulgae/**`, `.gaori/runs/**`, `.podway/runtime/**`, derived `.sorage/**`) local, never tracked documentation authority; promote only reviewed bounded structured evidence (`evidence/aquarium/` default unless declared via `Aquarium evidence root:` under `Project Configuration`). Repository-specific rules in `Project Configuration` override these defaults.

## Project Configuration

### Repository Index and Authorities

- Use `README.md` for the product boundary, supported components, public workflows, and top-level validation entrypoint.
- Use `docs/README.md` for the documentation profile, audience boundary, semantic role ownership, authority routing, roadmap namespace, and dossier lifecycle. `docs/roadmap/README.md` alone owns adopted Epic and Task identity and lifecycle; use `docs/specs/README.md`, `docs/todo/README.md`, and `docs/deferred-feedback/README.md` for their respective work routing.
- Use `docs/architecture.md` for runtime, Git, provenance, publication, synchronization, persistence, concurrency, and safety contracts. It is the implementation authority.
- Use `docs/operations.md`, `docs/recovery.md`, `docs/deployment.md`, `docs/cli-json.md`, and `docs/hands-on-testing.md` for their respective operational, recovery, deployment, interface, and real-environment verification details.
- Use `CHANGELOG.md` and Git history for released behavior and compatibility history, not as authority for current implementation or unimplemented future work.
- Use `Makefile` as the entry point for repository-standard generation, lint, build, and test commands.
- Read the nearest relevant implementation and tests instead of copying detailed feature behavior into this file.
- If authorities or implementation disagree, surface the mismatch and resolve it before changing behavior; do not silently choose the convenient source.

#### Project Structure & Module Organization

- `cmd/sanho` is the only entrypoint. Sanho ships a single binary and has no daemon.
- Core logic sits in `internal/{buildinfo,domain,infra,interface,usecase}`; keep new packages domain-oriented.
- Layering is enforced by `internal/architecture`: a `usecase` package must not import `infra`, and an `infra` package must not import `usecase`. `internal/interface/cli` is the only place that sees both, so it is where adapters are bound to declared ports.
- Docs live in `docs/`; optional source-distributed AI-agent guidance lives in `skills/`; runtime artifacts live in `data/` and `tmp/` (ignored); builds live in `bin/`.
- Tests: co-locate pure unit tests as `*_test.go` in `UNIT_PACKAGES`; real-Git adapter tests in `INT_INTERNAL_PACKAGES` (`appgit`, `canonical`, `gitx`); in-process CLI integration (`cli.RunWithEnv`) in `test/cli/integration`; sync/pull flow coverage in `test/docsync`; process-level E2E and deploy guidance-closure suites in `test/cli/e2e`; install checks in `test/install`; large-repository scale coverage in `test/scale`.

#### Language Policy

- Documentation under `docs/` and `skills/`, the root README, code, inline comments, and all CLI/HTTP interfaces must be written in English. Team communication may use the user's language. Keep this repository guidance file in English.

#### Build, Test, and Development Commands

- `go.mod` owns the minimum Go version; `mise.toml` owns exact Go and Python execution versions and `mise.lock` locks their distributions. Run `make toolchain-install` explicitly, then `make toolchain-check`. Never use system Go or Python as a fallback. Use `./scripts/toolchain go ...` for selected Go commands and `./scripts/toolchain python /path/to/helper.py` for external documentation/release helpers. See `docs/deployment.md#project-toolchains` for upgrades. Git is required at runtime; merge paths need git 2.38+ in practice.
- Build/install: `make cli-build` → `bin/sanho`; `make cli-install` (aliased by `make install`) installs it to Go's binary directory. `build-cli` and `install-cli` remain as compatibility aliases.
- The routine `make test` gate clears `tmp/test-failures/` and runs `test-prepare`, `test-unit`, `test-int`, and `test-e2e` sequentially, skipping `^TestDeploy`. The disjoint closeout/release `make test-deploy` gate clears `tmp/test-failures/` and runs `test-deploy-unit`, `test-deploy-int`, and `test-deploy-e2e` (`-run '^TestDeploy'`).
- `test-prepare` runs `test-toolchain`, generation, formatting, module verification, `docs-check`, `test-package-ownership`, `test-architecture` (`go/ast`), vet, and lint across `CHECK_PACKAGES`.
- `test-unit` and `test-deploy-unit` run the 13 zero-subprocess `UNIT_PACKAGES` (including `internal/infra/testsupport`) with `-race` and `NO_NETWORK_ENV` (`GIT_ALLOW_PROTOCOL=file:ext`).
- `test-int` and `test-deploy-int` run `INT_PACKAGES` (`INT_INTERNAL_PACKAGES`: `internal/infra/appgit`, `internal/infra/canonical`, `internal/infra/gitx`; plus `test/docsync` and in-process `test/cli/integration` via `cli.RunWithEnv` and `TestMain` hook/`PATH`-shim re-exec) with `-race` and `NO_NETWORK_ENV`, with no `cli-build`.
- `test-e2e` builds `bin/sanho`, passes it through `SANHO_CLI_BINARY`, and runs `E2E_PACKAGES` (`test/cli/e2e`). `test-deploy-e2e` builds `bin/sanho` and runs `DEPLOY_E2E_PACKAGES` (`test/cli/e2e`, `test/install`, and `test/scale`), covering `TestDeployGuidanceClosure`, multi-iteration concurrency stress, `go install`/`make cli-build`, and unskipped large-repository scale verification. `SANHO_SCALE=1 make test-scale` remains a backward-compatible focused alias.
- Adding a package under `cmd/...` or `internal/...` requires adding it to either `UNIT_PACKAGES` or `INT_INTERNAL_PACKAGES` (never both) in the `Makefile`, or `test-package-ownership` fails.
- `make docs-check` runs `scripts/docs_check_test.py` and `scripts/docs-check.py` (canonical file presence, relative Markdown links and anchors, UTF-8 English-only checks, retired references, and `git diff --check`); keep it green.

#### Coding Style & Naming Conventions

- Use standard Go formatting (`go fmt ./...` is in prep targets); exported names follow Go casing, packages stay lowercase.
- Keep names explicit about intent and side effects; command and hook wiring in `internal/interface/cli`, flow orchestration in `internal/usecase`, pure decisions in `internal/domain`, git execution in `internal/infra/gitx`.
- Every user-facing string that names a next command belongs in `internal/interface/cli/messages.go` and in that file's guidance catalog, not at its call site. A unit test parses the file as source and fails the build when a message advises a command without a catalog entry, and `TestDeployGuidanceClosure` in `test/cli/e2e` (run by `make test-deploy-e2e`) then runs that command in the state the message is printed in.
- Tests use `TestXxx`/`BenchmarkXxx` patterns; table tests for branch-heavy logic are preferred.

#### Testing Guidelines

- Add unit tests near new code; move cross-adapter flow cases to `test/docsync` and in-process CLI integration behavior (`cli.RunWithEnv`) to `test/cli/integration`.
- Do not mock below the git boundary. Merge, publication, base re-derivation, and marker-detection logic are tested against real `git` in temporary repositories.
- `test-int` runs `test/cli/integration` in-process without `bin/sanho`. Point `SANHO_CLI_BINARY` at a fresh build for the process-level suites (`test/cli/e2e`, `test/install`, and `test/scale`); `make test-e2e`, `make test-deploy-e2e`, and `make test-scale` do this. Use an isolated `SANHO_HOME` in anything that touches the registry. Failing fixture runs preserve redacted diagnostics under `tmp/test-failures/` (override with `SANHO_TEST_ARTIFACTS_DIR`); passing runs leave none.
- Never add quantitative latency assertions (`elapsed < N`, `elapsed >= N`, `p95`/`p50`) or percentage-speedup thresholds as test assertions or acceptance gates; treat durations only as passive observations.
- Keep failing tests that capture expected behavior when fixing regressions; aim for coverage on new branches.

### Commit Messages

- Every developer-authored subject uses one header and a concise English imperative summary: `[FEAT]`, `[FIX]`, `[DEV]`, `[TEST]`, `[DOC]`, `[CI]`, `[REL]`, or `[INT]`.
- Use `[FEAT]` for new user-facing capabilities, `[FIX]` for defects, and `[DEV]` for development tools, build configuration, dependencies, or internal integration. Use `[TEST]`, `[DOC]`, or `[CI]` for changes limited to that concern, and `[INT]` for internal contracts or refactoring.
- Release metadata commits use exactly `[REL] Release v<version>`. Tool-generated commits retain their native subjects and provenance; never hand-author a `[SANHO]` synchronization commit.
- End every developer-authored message with one trailer block containing exactly one `Aquarium-Workflow:`, `Aquarium-Epic:`, and `Aquarium-Task:`, in that order. Separate the block from the subject or optional body with one blank line; do not put blank lines between trailers.
- `Aquarium-Workflow` records the responsible `aquarium:<canonical-skill-name>`. Preserve a verified original skill through later commits, including changes from documentation, development, or test setup. Child phases and reviews inherit an established parent's owner; independently approved workflows own their candidate. Use `aquarium:task-commit` only for a direct commit without an original Aquarium workflow, and `none` for work outside Aquarium.
- Resolve a Task and its parent Epic from the accepted relationship and canonical roadmap, including a standing `EPIC-000` where applicable. Preserve native IDs, suffixes, and scope qualification. Epic-owned work uses `Aquarium-Task: none`; work without either owner uses `none` for both. Resolve unknown relationships instead of treating them as absent.
- Put primary work IDs in these attributes rather than the subject or legacy `Task:` and `Task-Relationship:` aliases. Use `$lore-commits` for useful decision context on non-trivial changes; optional Lore trailers may repeat. Preserve required evidence, release-note, and tool provenance trailers.
- Parse the prepared message and actual post-hook commit with `git interpret-trailers --parse`; verify all three attributes against the accepted candidate. Attribution never grants staging, commit, amend, push, or publication authority.

- Keep one logical change per commit.

#### Pull Requests


- PRs outline scope, validation steps, config/env changes, linked issues; include screenshots only when output matters.
- Call out deferred follow-ups explicitly so they can be tracked.

### Project-Specific Operating Rules

- Treat `.podway/procedures/aquarium-*.yaml` as this repository's authority for normal workflow evidence and routing.
- Route long or noisy checks through the configured Gaori command IDs: `prepare`, `unit`, `integration`, `e2e`, `all`, `deploy-unit`, `deploy-int`, `deploy-e2e`, and `deploy`. For a dynamically selected Go test, use `gaori --json run --parser go-test --tag go --tag unit -- ./scripts/toolchain go test <package> <test arguments>` and give narrower Make subtasks parser and phase tags matching their output.
- Mulgae reviews require explicit user authorization. Approval of a `$aquarium:task-handler` plan counts as task-scoped authorization only when that plan explicitly includes the Mulgae review.
- A full Mulgae review uses the configured `logic`, `security`, `maintainability`, `product`, `documentation`, and `testing` roles. Its objective states the task goal, authoritative requirements, relevant invariants, expected failure boundaries, and desired validation focus.
- Do not commit, push, release, install binaries, or operate a real remote without explicit authorization.
- Do not discard, overwrite, unstage, or otherwise disturb unrelated user changes or Git operation metadata.
- Never bypass Sanho or Git safety guards with `--no-verify`, force operations, manual metadata deletion, or direct mutation of Sanho-managed state.
- Use the checkout-built `bin/sanho` with an isolated `SANHO_HOME` when validation must prove current source behavior.
- Prefer disposable Git repositories under a temporary directory for integration, hook, and real-remote fixtures. Do not point tests at production-like repositories unless the user explicitly selects them.
- Never edit generated code manually. Change its source and use the documented generator or `Makefile` target.
- Keep completion reports compact: state the outcome, changed files, verification performed, and actionable remaining risks or blockers.

#### Release Verification

Aquarium release notes: CHANGELOG.md

Aquarium release notes migration: The v0.2.8 preparation may normalize
completed sections through v0.2.7 to the canonical category schema while
preserving their semantic release history. After that migration commit, the
normalized completed sections are the byte-preserved baseline.

- When the user explicitly requests a release, ask whether to use the full gate or the reduced patch-release gate before running release checks.
- The full gate runs both configured Gaori commands `all` and `deploy`, equivalent to `make test` and `make test-deploy`. A release still requires the hands-on verdict in `docs/hands-on-testing.md`.
- The reduced gate is available only when the candidate already passed `make test`, `make test-deploy`, and the hands-on release verdict, and every later change is limited to the patch version and release metadata. Ask separately whether each prerequisite passed. The hands-on prerequisite is satisfied when H01 through H08 pass or the release owner explicitly accepts every scope-based skip, as the existing verdict defines.
- Use the reduced gate only after an explicit affirmative answer for each of the three prerequisites. Run the configured Gaori commands `prepare`, `unit`, and `integration` in that order, equivalent to `make test-prepare`, `make test-unit`, and `make test-int`. Do not rerun `test-e2e`, `test-deploy`, or the hands-on cases for this metadata-only finalization.
- If any answer is negative or uncertain, or if product code or behavior changed after the recorded evidence, do not use the reduced gate. Complete the full automatic gate and any missing hands-on work instead.
- After either gate, build the candidate with `VERSION=vX.Y.Z make cli-build`. Require `bin/sanho version` to print exactly `sanho vX.Y.Z` and `bin/sanho version --json` to print exactly `{"name":"sanho","version":"vX.Y.Z"}` before releasing.
- Any failed gate or version check blocks the release. Do not commit, tag, push, or create the GitHub release until the selected verification path passes.

#### Security & Configuration Tips

- Do not commit secrets; `.sanho*`, `data/`, and temp repos should stay untracked (init updates `.gitignore`).
- Preserve the existing permission discipline: the sanho home is `0700`, the registry and its backup are `0600`, and every state write goes through the shared atomic writer in `internal/infra/fsx`.
- Keep git invocations argv-only through `internal/infra/gitx`. Never build a shell command line, and never drop `GIT_TERMINAL_PROMPT=0` or the network runner's SSH `BatchMode` policy.
