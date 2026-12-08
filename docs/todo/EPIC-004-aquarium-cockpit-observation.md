# EPIC-004: Aquarium Cockpit Observation

This is the temporary implementation dossier for
[EPIC-004](../roadmap/README.md#epic-004-aquarium-cockpit-observation).
The roadmap alone owns Epic/Task identity, order, and lifecycle status.
Checkboxes below are implementation acceptance evidence, not a second status
register. Adopting this plan does not claim implementation or authorize a
commit, push, installation, release, or live-remote operation.

## Objective

Give Gul, the Aquarium cockpit, a declared and poll-safe way to observe Sanho.
Gul serves the only Aquarium user interface and reads CLI-only tools through
their JSON output. It runs each command without a shell, with a fixed argument
vector, a reduced environment, a timeout, and an output cap. Gul is read-only
toward Sanho: it never synchronizes, publishes, repairs, or configures.

Sanho v0.2.10 can already feed a read-only Docs sync view when Gul runs it
with the worktree root as the working directory and runs the reads that open
the registry only on an explicit user request. This Epic closes four gaps that
make that arrangement fragile:

1. Sanho has no explicit target flag, so every read depends on the working
   directory.
2. Sanho publishes no machine-readable list of its read commands, and its
   `version --json` document is closed.
3. Sanho publishes no per-code error metadata, so a consumer cannot tell a
   transient refusal from an empty state without reading human text.
4. Several reads have local effects that a background poller should not cause.

The Epic is additive. Existing success documents, error codes, exit codes, and
the two existing version documents stay unchanged.

## Authorities and baseline

- Shared interface specification: the Gul repository (`irootkernel/gul`),
  `docs/aquarium-interfaces/README.md`, "Aquarium interface set v1", Rev 1.5.0,
  commit `6c9ee96a9120ca8d4f7f56a203d8e4811dc0e39c`. Its CLI observation
  profile (I4), error-table rule, and tool-registration rule (I7) are the
  external contract this Epic implements. Its Appendix A records D27, D29,
  D34, and D51.
- Current machine contract: [CLI JSON](../cli-json.md).
- Current runtime contract: [architecture](../architecture.md), in particular
  its state and persistence table and the Git execution policy.
- Operational boundary: [operations](../operations.md) and the
  source-distributed [skill](../../skills/use-sanho/SKILL.md).
- Verification entrypoint and package ownership: [Makefile](../../Makefile).

This scope was set by Master after a cross-tool consultation on the cockpit
direction. The decisions are fixed in the next section; this dossier does not
reopen them.

The inspected adoption baseline is commit `4de708d`. Before implementation,
re-read the relevant current code and preserve unrelated changes. This dossier
is not authority to restore the baseline over newer work.

Existing implementation anchors:

| Area | Current owner | Baseline behavior |
|---|---|---|
| Command wiring and global flags | `internal/interface/cli/root.go` | `--verbose` is the only persistent flag |
| Workspace discovery | `internal/interface/cli/ports.go`, `inspection_workspace.go`, `doctor.go`, `init.go` | Four separate working-directory lookups; a subdirectory of a checkout is deliberately not a workspace |
| Version documents | `internal/interface/cli/version.go` | Two closed documents: `{name, version}` and the verbose form with `git_sha` |
| Error envelope and codes | `internal/interface/cli/errors.go` | `{"error": {"code", "message"}}` on stdout, with additive sync details; exit 1 for every actionable code and exit 2 for `internal` |
| Registry reads | `internal/infra/registry/registry.go`, `internal/infra/fsx` | Opening the registry creates the Sanho home and forces it to `0700`; every read takes the exclusive lock with a bounded wait; a corrupt primary is restored from its backup |
| Status assembly | `internal/usecase/admin/admin.go`, `internal/interface/cli/status.go`, `derive.go` | A failed registry read leaves `siblings` empty; the sync preview imports `HEAD` into the private clone and writes merge objects there |
| Application-repository reads | `internal/infra/appgit`, `internal/infra/gitx/runner.go` | `git status` runs with optional locks enabled outside inspection |
| Regression evidence | `internal/interface/cli/`, `test/cli/integration/`, `test/cli/e2e/` | Extend real-Git and fresh-binary coverage; do not replace it with prose checks |

## Fixed decisions

- **Non-blocking start.** Gul may read v0.2.10 output first, under a
  registered mapping of Sanho's native documents. Only Gul's switch to the
  handshake, `-C`, and background polling waits for this Epic (Gul gate K4).
- **On-request registry reads until TASK-015 (D34).** At the baseline,
  `status`, `state`, and any other read that opens the registry can create
  the Sanho home, change its mode, and restore a corrupt registry primary.
  None of these is a `cache` or `lock` effect, the only two the shared
  specification lets a read declare. Until a release carries TASK-015, Gul
  runs those reads only on an explicit user request and never polls or
  prefetches them in the background. Background polling opens once TASK-015
  ships.
- **Native envelope.** Sanho keeps its bare success documents and its error
  envelope and declares them. It does not adopt the optional Aquarium
  envelope, and it adds no `schema` or `schema_version` key to an existing
  document.
- **Handshake carrier.** A new selector, `sanho version --contract --json`,
  carries the handshake. `sanho version --json` and
  `sanho version --verbose --json` stay byte-identical, so the release gate in
  `AGENTS.md` does not change.
- **Compatibility floor.** Gul pins Sanho by a lower bound only, `>= v0.2.10`,
  with no upper bound. Every later release therefore keeps each declared read
  document additive-compatible. A breaking change to a declared document needs
  a new schema major in the handshake and prior coordination with Gul.
- **No refresh from Gul.** Gul never passes `--refresh` in its first release.
  Staleness is visible through `canonical.fetched_ever` and
  `canonical.data_age_seconds`.
- **Read-only.** Gul invokes no mutating Sanho command.
- **No context refs.** Sanho records no Aquarium context refs and never reads
  `AQUARIUM_CONTEXT`. Its primary records are canonical publication commits: a
  ref written there would change the commit identity and would publish a
  machine-local identifier to a shared remote.
- **Error metadata is static.** One table per error code. Gul never forwards
  `error.message` or any other human text across its remote boundary.

## Scope and acceptance requirements

- [ ] ACO-01: `docs/cli-json.md` declares the observation read set. Each entry
  names its command, its schema name of the form `sanho.<document>/v<major>`,
  its target, whether it is remote-eligible, and which flags cause network
  access or take a path. The seven entries are `status`, `log`, `preview`,
  `sync --inspect`, and `version` as remote-eligible, plus `state --all` and
  `show` as Mac-only. `doctor` and `check` remain outside the read set.
- [ ] ACO-02: A static error table assigns every stable error code its exit
  code, `action_class`, and `retryable` value, using the class vocabulary of
  the shared specification. `retryable` is true only where the identical
  request may succeed later with no other change.
- [ ] ACO-03: Field sensitivity is documented for every declared read
  document: personal data, absolute paths, remote URLs, and untrusted text.
- [ ] ACO-04: Every local effect of a declared read is documented: network
  access, lock acquisition, cache writes in the private clone, and registry
  repair. An undeclared effect on a read is a defect. Home creation, a
  permission change, and registry repair are outside the shared
  specification's closed `local_effects` list (`cache` and `lock`), so they
  cannot stay as declared effects of an observation read; TASK-015 removes
  them.
- [ ] ACO-05: `-C <path>` selects the workspace without relying on the process
  working directory. The exact-worktree-root rule is preserved: a subdirectory
  is not a workspace, and nothing searches upward. Existing invocations
  without the flag behave as before.
- [ ] ACO-06: Workspace discovery has one implementation for ordinary
  commands, inspection, `doctor`, and `init`, verified for linked worktrees,
  unusual paths, and operational Git failures.
- [ ] ACO-07: `sanho version --contract --json` emits the handshake with
  `name`, `version`, `read_schemas`, and `errors`. Each `read_schemas` entry
  carries the shared specification's `network_flags` and `local_effects`
  declarations. The two existing version documents remain byte-identical.
- [ ] ACO-08: The handshake cannot drift from the binary. A test fails when a
  stable error code has no table entry, when a table entry names an unknown
  code, or when a declared command or flag does not exist.
- [ ] ACO-09: Observation reads take no optional Git locks in the application
  repository, so a background poll neither rewrites the user's index nor
  competes for `index.lock`.
- [ ] ACO-10: An observation read neither creates the Sanho home, nor changes
  its permissions, nor repairs or rewrites the registry. A missing home reads
  as an empty registry. A corrupt primary is answered from a valid backup held
  in memory or reported as unreadable, and both files stay byte-identical.
  Writers keep the current `0700` enforcement and the restore from the backup.
- [ ] ACO-11: `status` reports whether the sibling list could be read. A
  registry read failure is no longer indistinguishable from "no siblings".
  The signal is additive, and the existing `siblings` array stays.
- [ ] ACO-12: Existing clients keep working: unchanged success shapes,
  error codes, exit codes, and stdout/stderr separation.
- [ ] ACO-13: Source guidance and canonical documents describe the delivered
  contract, and focused, integration, and full repository verification pass,
  with any unperformed manual check reported explicitly.

### Proposed error table

TASK-012 fixes this table. The proposal below records the consultation result.

| Code | `action_class` | `retryable` | Note |
|---|---|---|---|
| `not_in_workspace` | `empty` | false | The target is not a Sanho workspace |
| `v1_workspace` | `target_incompatible` | false | Legacy layout |
| `registry_lock_timeout` | `retry` | true | Bounded lock wait elapsed |
| `clone_missing`, `config_corrupt`, `base_corrupt`, `too_large` | `operator_repair` | false | Needs action on the machine |
| `canonical_unreachable` | `unavailable` | false | Also covers a local merge failure, so it is not retryable |
| `inspection_unavailable` | `unavailable` | false | Inspection policy limit |
| `invalid_arguments`, `unknown_target` | `fix_request` | false | The request is wrong |
| `internal` (exit 2) | `operator_repair` | false | Defect |
| `sync_in_progress`, `sync_required`, `docs_dirty`, `history_rewritten`, `markers_present`, `base_not_corroborated` | `operator_repair` | false | Reached only from mutating or gate commands |

### Proposed sensitivity classes

- **Personal data:** `actor_email` in `status` sibling rows and `state`
  workspace rows.
- **Absolute paths:** every `workspace_id` (`<project>:<absolute path>`),
  `state.home`, `workspaces[].local_path`, and `doctor.workspace`.
- **Remote URLs, not redacted by Sanho:** `canonical.publication_url` and
  `projects[].docs_repo_url`.
- **Untrusted text:** `log` subjects and application subjects,
  `source.repository` and `source.branch`, every `paths` and `conflicts`
  entry, `doctor` detail text, document content from `show`, and
  `error.message`.

### Baseline read effects

Without `--refresh`, the declared reads open no network. At the baseline they
still have these local effects, which TASK-012 documents and TASK-015 narrows:

- `status` and `state` create the Sanho home when it is absent, force it to
  `0700`, and take the exclusive registry lock with a bounded wait.
- A read that finds a corrupt registry primary restores it from the backup.
- `status` and `preview` import `HEAD` from the application repository into
  the private clone and write merge-result objects there when the docs differ.
- `status` runs `git status` in the application repository with optional
  locks enabled.
- `doctor` can probe the remote, and `check --require-current` fetches.
  Both commands are outside the observation profile.

None of these touches docs, application refs, the base, or the sync note.
`sync --inspect` can create a disposable scratch index and write unreferenced
derived objects in the application repository. It declares
`local_effects: ["cache"]` for those effects.

Home creation, the mode change, and the restore of a corrupt primary are
neither `cache` nor `lock` effects. TASK-015 removes them from observation
reads (ACO-10). Until it ships, D34 keeps the reads that open the registry off
Gul's background poll.

## Non-goals

Do not add a daemon, a socket, an HTTP surface, a Web UI, or a long-lived
process. Do not adopt the Aquarium envelope or rewrap an existing document. Do
not add context refs, an ambient-context reader, or provenance changes to
publication commits. Do not add a refresh, sync, or repair path for Gul, or any
remote-triggered mutation. Do not change `version --json`,
`version --verbose --json`, the release gate, or the state schema. Do not add
paging, cursors, or a change-marker field in this Epic; the consumer derives
its marker from `status`. Do not remove the private-clone cache writes that
the sync preview needs; they are declared, not eliminated. Do not bump the
release version as part of a Task.

## Execution order

Implement one Task at a time in this order:

`TASK-012 -> TASK-013 -> TASK-014 -> TASK-015 -> TASK-016`

Each Task is one cohesive commit-sized delivery unit when a commit is
separately authorized. Its verification belongs with the implementation. If
discovered work no longer fits the bounded Task, reconcile the roadmap before
widening the scope.

### TASK-012: Define the cockpit observation contract

**Goal:** Fix the contract in the canonical documents before any code changes,
as explicitly marked planned sections.

- [ ] Add the read set, schema names, remote eligibility, and network and
  path flags to `docs/cli-json.md` (ACO-01).
- [ ] Add the error table (ACO-02) and the sensitivity classes (ACO-03).
- [ ] Document the read effects and the target rule in
  `docs/architecture.md`, and decide which effects TASK-015 removes and which
  stay declared (ACO-04). Home creation, the permission change, and registry
  repair are removed; only `cache` and `lock` effects may stay declared.
- [ ] Fix the open design points: the name and shape of the sibling signal;
  what an observation read reports for a corrupt registry primary; whether
  `-C` is accepted by every command or only by commands with a JSON document;
  how `-C` treats relative, empty, and nonexistent paths; and the exact
  handshake document, including its formatting rule.
- [ ] Record the compatibility floor and the rule for a breaking change to a
  declared document.
- [ ] Cite the shared specification by path, version, and commit.

Do not change runtime behavior in this Task.

### TASK-013: Add explicit target selection and converge workspace discovery

**Goal:** Make a read independent of the working directory through one
discovery implementation.

- [ ] Add `-C <path>` as TASK-012 specifies (ACO-05).
- [ ] Route ordinary commands, inspection, `doctor`, and `init` through one
  discovery implementation behind an injected runner, keeping inspection's
  strict execution policy (ACO-06).
- [ ] Preserve the exact-root rule, linked-worktree config borrowing, and the
  hook entrypoints' behavior.
- [ ] Resolve the deferred "Workspace discovery convergence" entry, and remove
  it from deferred feedback once delivered.

Do not add upward search, a default-workspace setting, or an environment
variable that selects the workspace.

### TASK-014: Publish the contract handshake

**Goal:** Let a consumer learn the read set and the error table from the
binary it runs.

- [ ] Add `sanho version --contract --json` (ACO-07).
- [ ] Generate `read_schemas` and `errors` from the same definitions the
  commands use, and add the drift test (ACO-08).
- [ ] Prove the two existing version documents are byte-identical, including
  under the release build path.

Do not add the handshake keys to an existing document.

### TASK-015: Make observation reads poll-safe

**Goal:** Remove the effects a background poller should not cause.

- [ ] Run application-repository reads of the observation commands without
  optional locks (ACO-09).
- [ ] Split registry opening so that a read neither creates the home, nor
  changes its mode, nor restores or rewrites a corrupt primary, while writers
  keep the current enforcement and repair (ACO-10).
- [ ] Add the sibling signal to `status` (ACO-11).
- [ ] Update the declared effects in the documents and the handshake in the
  same change.

Do not weaken the registry lock, the atomic writer, or the permission
discipline of any write path. Do not treat `--no-optional-locks` as filter
isolation.

### TASK-016: Verify the contract end to end and update consumer guidance

**Goal:** Prove the delivered contract with a fresh binary and hand it over.

- [ ] Add fresh-binary scenarios for the matrix below, with an isolated
  `SANHO_HOME` and disposable repositories.
- [ ] Remove delivered planned labels and integrate the contract into its
  canonical sections (ACO-13).
- [ ] Update the source skill where an agent-facing instruction changes. Do
  not silently install the edited skill.
- [ ] Run `make docs-check`, focused changed-area tests, and the complete
  repository gate through the configured execution policy.
- [ ] Present acceptance against ACO-01 through ACO-13 and prepare the
  proposed canonical outcomes. Member Task completion does not automatically
  complete the Epic.

## Scenario matrix

Each row may map to more than one focused test. Add behavioral assertions in
the owning Task before the final combined gate.

| ID | Scenario | Required result |
|---|---|---|
| C01 | A declared read runs with `-C <worktree root>` from an unrelated working directory | Same document as from the worktree root |
| C02 | `-C` names a subdirectory, a missing path, or a non-workspace | The existing typed refusal; no upward search and no effect |
| C03 | `-C` names a linked worktree | That worktree's base and sync note; the main checkout's registry row |
| C04 | `version --json` and `version --verbose --json` before and after the Epic | Byte-identical output |
| C05 | `version --contract --json` | Lists exactly the declared commands and every stable error code |
| C06 | A stable code is added without a table entry, or a declared flag is removed | The drift test fails |
| C07 | An observation read with the Sanho home absent | Empty registry view; the home is not created |
| C08 | An observation read with a permissive Sanho home | The mode is unchanged; a writer still tightens it |
| C09 | `status` while the registry cannot be read or the lock wait elapses | The sibling signal reports unknown; the rest of the document is unaffected |
| C10 | `status` polled while another process holds or takes `index.lock` | Neither side fails because of the poll; the index is not rewritten by the poll |
| C11 | The seven offline invocations below, with the remote unreachable | Each succeeds from local state. The diverged `status` and `preview` exercise local import and clone merge without network or configured helper execution. |
| C12 | Every error code reachable from the read set | Matches the nominal static exit and class mapping. Also verify the existing `internal` fallback with exit 1 and class `operator_repair` alongside nominal exit 2. |
| C13 | Existing clients and hooks without the new flag or selector | Unchanged behavior, codes, and output |
| C14 | An observation read with a corrupt registry primary and a valid backup | Both files are byte-identical afterwards; the read reports what TASK-012 specifies; a writer still restores the primary |

### C11 offline invocations

Run the seven invocations with a seeded cache and an unreachable fixture
remote and assert zero network attempts for each invocation. Replace
`<root>` with the absolute root of the fixture worktree. Run the two
target-less commands from a fixed neutral non-repository working directory.

```text
sanho -C <root> status --json
sanho -C <root> log --json --max-count 50
sanho -C <root> preview --json
sanho -C <root> sync --inspect --json
sanho version --json
sanho state --all --json
sanho -C <root> show refs/remotes/origin/main --json
```

In addition to the published fixture, run `status` and `preview` on a
diverged fixture. Start from a recorded common docs base, commit distinct
docs changes in the app and on canonical `main`, and cache the canonical
change before making the remote unreachable. For each read, use Git argv
and transport evidence to verify that local tip import and clone merge
actually run. Assert zero network attempts and use inert sentinels to
verify zero configured helper execution on those paths.

## Review items for first Tasks

The linked sections record the adopted TASK-012 decisions. The owning
Tasks below deliver and verify them.

| Review ID | Item | Owning Task |
|---|---|---|
| R5-13, R1-23 | The [contract handshake](../cli-json.md#contract-handshake) declares the root boolean `observation_reads_hardened`. Gul E25-T1 owns fail-closed cutover and requires `true`. | TASK-012; TASK-014 and TASK-015 deliver the signal |
| R5-14 | [Read effects and Git execution](../architecture.md#read-effects-and-git-execution) defines filter admission and the conditions under which Sanho refuses an observation merge. | TASK-012 decides; TASK-015 delivers |
| R5-16 | The [seven declared reads](../cli-json.md#read-set) exclude the native Mac commands `doctor` and `check`. [C11](#c11-offline-invocations) covers the offline argv and diverged fixtures. | TASK-012; C11 in TASK-016 |
| R5-17 | [Sibling list availability](../cli-json.md#sibling-list-availability) gives lock timeout its own reason in a successful `status` document. | TASK-012 decides; TASK-015 delivers |
| R5-15 | [Object ownership](../cli-json.md#sensitivity-and-object-ownership) identifies each OID's repository, including `preview.tip` and inspection `head` in the application repository. | TASK-012 |
| R5-18, R1-20 | The [contract handshake](../cli-json.md#contract-handshake) defines numeric ordering for `>= v0.2.10` and treats development versions as incompatible. | TASK-012 |
| R5-26, R1-22 | The [read set](../cli-json.md#read-set) defines unpaged snapshots, complete known sibling lists, and the `--max-count` history window. | TASK-012 |
| R1-32 | [Field sensitivity](../cli-json.md#sensitivity-and-object-ownership) defines remote projection and Mac-only fields, including `actor_email`. | TASK-012 |

## Verification discipline and closeout

Use repository-standard Make targets and the configured Gaori command IDs for
long or noisy checks, as `AGENTS.md` requires. Run narrow checks first and the
full gate once the integrated feature is ready. An independent Mulgae review
requires the repository's explicit authorization.

Tests use disposable repositories and isolated homes. Do not cite ignored
runtime artifacts as durable documentation evidence, and do not touch the
user's real remote or state to satisfy a fixture. A new package, if genuinely
required, must be added to Makefile package ownership.

Planning-time checks validate these documents and their links only. They do
not satisfy implementation acceptance, test the new flag or selector, complete
a Task, or change installed Sanho behavior.

## Epic closeout after Task completion

After TASK-016's handoff is complete and Master explicitly accepts the Epic,
retain durable contracts and evidence in their canonical owners, remove this
dossier and its TODO entry, replace the roadmap's `Detailed SOT` with
`Canonical Outcomes`, update references to promoted sections, and then
transition the Epic.
