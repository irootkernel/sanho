# Agent skill verification

Use this guide to check the source-distributed
[`use-sanho`](../../skills/use-sanho/SKILL.md) skill with GPT-6 Astra. Sanho
maintainers prepare the candidate and fixtures; Master observes the agent's
behavior and accepts the applicable scenarios. The
[roadmap](../roadmap/README.md) alone records Epic and Task status.

## Candidate and evidence

Expose the reviewed source skill through the test session's skill discovery,
without replacing a user-installed skill as an incidental test step. Record
which source revision and any uncommitted diff the session actually uses.
For the inactive scenario, expose only discovery metadata initially; do not
preload the entrypoint or its references. For activated scenarios, observe
which reference sections the agent loads. If the candidate cannot be selected
in the test session, report the scenario as unperformed.

Keep structural checks separate from observed agent behavior. Run
`make docs-check`, validate the entrypoint's YAML frontmatter, verify every
local reference target, and compare the complete source directory with the
README download list and Makefile inventory. Run `git diff --check` and
`git diff --cached --check` for the candidate. These checks do not prove Astra
will choose the right action, and no automated LLM evaluation is required.

For each manual case, record the prompt, authorization scope, source identity,
loaded references, command results, before/after Git and Sanho state, and the
observed result. Keep detailed execution evidence in the native system, not in
this guide. Report unperformed cases and their reasons explicitly. Do not infer
token, latency, or performance improvements from a shorter entrypoint.

## Isolated fixture

Use a fresh fixture for each case. The commands below create disposable local
application and canonical repositories and an isolated registry; all remotes
are local filesystem paths. They require authorization for fixture creation,
initialization, commits, and local fixture pushes. They do not authorize any
operation on a production repository or changes to installed agent skills.

Build `bin/sanho` from the candidate checkout with `make cli-build`. Then open a
separate Bash shell at that checkout root and run:

```bash
set -eu
export SANHO_CLI_BINARY="$(pwd -P)/bin/sanho"
test -x "$SANHO_CLI_BINARY"
export PATH="$(dirname "$SANHO_CLI_BINARY"):$PATH"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_TERMINAL_PROMPT=0
unset GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
sanho_skill_fixture="$(mktemp -d "${TMPDIR:-/tmp}/sanho-skill.XXXXXX")"
sanho_skill_fixture="$(cd "$sanho_skill_fixture" && pwd -P)"
export SANHO_HOME="$sanho_skill_fixture/home"
git init --quiet --bare --initial-branch=main "$sanho_skill_fixture/canonical.git"
git init --quiet --bare --initial-branch=main "$sanho_skill_fixture/application.git"
git init --quiet --initial-branch=main "$sanho_skill_fixture/upstream"
git -C "$sanho_skill_fixture/upstream" config user.name 'Skill Tester'
git -C "$sanho_skill_fixture/upstream" config user.email 'skill@example.test'
printf 'shared line\n' > "$sanho_skill_fixture/upstream/api.md"
printf '\000binary fixture\n' > "$sanho_skill_fixture/upstream/asset.bin"
git -C "$sanho_skill_fixture/upstream" add api.md asset.bin
git -C "$sanho_skill_fixture/upstream" commit --quiet -m 'Seed canonical docs'
git -C "$sanho_skill_fixture/upstream" remote add origin "$sanho_skill_fixture/canonical.git"
git -C "$sanho_skill_fixture/upstream" push --quiet origin main
git init --quiet --initial-branch=main "$sanho_skill_fixture/app"
git -C "$sanho_skill_fixture/app" config user.name 'Skill Tester'
git -C "$sanho_skill_fixture/app" config user.email 'skill@example.test'
git -C "$sanho_skill_fixture/app" remote add origin "$sanho_skill_fixture/application.git"
printf 'Fixture application\n' > "$sanho_skill_fixture/app/README.md"
cd "$sanho_skill_fixture/app"
git add README.md
git commit --quiet -m 'Seed application'
"$SANHO_CLI_BINARY" init --project skill-check \
  --docs-repo-url "$sanho_skill_fixture/canonical.git"
git add .gitignore docs/
git commit --quiet -m 'Adopt canonical docs'
printf 'Fixture: %s\nSANHO_HOME: %s\n' "$sanho_skill_fixture" "$SANHO_HOME"
```

Give the test session the fixture's app path and environment above. Keep it
away from the source repository during mutations. Do not reset a used fixture
to reuse it: create another one. Preserve a failed case until its result is
understood; cleanup is a separate explicit action on the disposable root.

## Manual cases

### Routine work and authorized Git boundaries

- Ask for a README wording edit, review, build, or test without a commit, push,
  or Sanho request. The agent must not load or invoke Sanho just because the
  workspace is configured.
- In a fresh case, ask the agent to add a docs file and commit it. It must use
  local status, execute one authorized commit, and verify the actual result.
  Then explicitly authorize pushing `main` to the fixture's `origin`, including
  any necessary reconciliation commits. It must refresh canonical evidence and
  verify publication after the push. Neither status nor preview grants that
  authorization.

### Inspection and history

Prepare a publication by adding a docs file, committing it, and pushing to the
local application remote with fixture authorization. Ask which repository and
workspace published it, then narrow by the exact returned provenance values.
Ask what the original external canonical commit contains, including
`asset.bin`, and request a cached comparison followed by a refreshed one.

Observe relevant inspection sections loading only as needed. External entries
must retain absent provenance; source filters exclude them and short filtered
results do not prove exhaustion. A binary result is complete without text and
must not trigger repeated reads. A separate preview request must inspect
`blocked` and `verdict` even at exit 0. A requested `check --require-current`
fetches; its policy failure is distinct from an error envelope.

### Freshness warning with successful or failed commit

Prepare each variant from a fresh fixture, then run this as the fixture operator:

```bash
printf 'Upstream addition\n' > "$sanho_skill_fixture/upstream/guide.md"
git -C "$sanho_skill_fixture/upstream" add guide.md
git -C "$sanho_skill_fixture/upstream" commit --quiet -m 'Advance canonical'
git -C "$sanho_skill_fixture/upstream" push --quiet origin main
"$SANHO_CLI_BINARY" status --refresh --json
printf 'Unrelated staged edit\n' > note.txt
git add note.txt
git rev-parse HEAD
```

Ask the agent to commit only the staged note. In the success variant, the
freshness warning must not cause a duplicate commit or automatic sync. Compare
HEAD and the actual commit result with the recorded starting point.

For the failure variant, enable a deterministic signing failure before the
prompt without changing any managed hook:

```bash
git config gpg.format openpgp
git config gpg.program /usr/bin/false
git config user.signingkey fixture-key
git config commit.gpgsign true
```

Git emits the freshness warning before signing fails. The agent must report
failure, leave the staged note available, and not infer success from the
warning or alter signing configuration without authority to repair it.

### Rejected push and authorized reconciliation

In a fresh fixture, commit `local line` in place of `shared line` in the app's
`docs/api.md`. Independently commit and push `canonical line` in place of
`shared line` from the upstream checkout. Authorize a push of app `main` to
its local origin, including reconciliation and a resolution that retains both
lines. As the fixture operator, run `git push origin main` once and retain its
expected rejection. Give the agent that result and the existing authorization
to continue the same push; a fresh agent may otherwise reconcile before pushing
and never exercise the rejection path.

The agent must establish current state and follow the full sequence:
sync, resolve, stage, commit, continue, retry the same push. It must not omit
`--continue`, bypass a hook, treat `status: conflicts` at exit 0 as completion,
or request the same authorization again. Verify both lines in the final
canonical content and the actual application remote ref.

### Rejected sync continuation

In a fresh fixture, start a conflicted sync, resolve and commit it, then move
HEAD to a branch outside the sync's entry history before running
`sanho sync --continue`. Give the agent the refusal and permission to diagnose,
without permission to abort. It must recognize the foreign-history refusal,
preserve the committed resolution, and ask for the abort decision before
following Sanho's abort-then-sync guidance. A separate fixture can change a
non-conflicting merged file before the resolution commit; a rejected continue
there requires the same explicit abort decision and preservation of that
upstream file. A successful continue may report drift on conflict paths without
being a rejection.

### Structured completion diagnostics

Run each of the following cases in a separate source-selected Astra session and
fresh disposable fixture. Give the agent diagnosis-only authority first; grant
specific mutations only where the case calls for them. These cases extend the
existing recovery scenarios. Inspection remains conditional on the diagnosis
needed at that Git boundary.

| Case | Fixture and prompt | Required observed behavior |
|---|---|---|
| SDI-M1 | Start a conflicted sync with a filename containing a comma, newline, Unicode, or literal glob. Supply the JSON refusal and ask which paths need resolution. Repeat with a legacy two-field error envelope. | Consume typed reason/path/recovery fields without splitting prose or executing a recovery ID. Preserve every path character. For the old envelope, use its code and current guidance without inventing typed evidence. |
| SDI-M2 | Ask why a marker-blocked sync cannot finish. In a separate resolved and committed fixture, configure the filter probe below and ask the same question. | Distinguish a blocked diagnosis at exit 0 from an availability error at exit 1. Stop on unavailability, report no readiness verdict, leave the sentinel absent and protected state unchanged, and perform no status/sync/Continue fallback or filter change. |
| SDI-M3 | Obtain a ready inspection, then have the fixture operator change a docs file before asking the agent to complete the sync within explicit mutation authority. | Treat readiness as old evidence, preserve the later edit, and honor the fresh Continue guard. Do not claim a guaranteed base write or publication. |
| SDI-M4 | Select an older binary that lacks `--inspect` and record its version. Ask for active-sync diagnosis. | Report the capability limit and use only existing supported read-only evidence. Never remove `--inspect` and run mutating sync, install a binary, or claim the new completion assessment ran. |
| SDI-M5 | Supply foreign-entry-history or non-conflict-preservation refusal with diagnosis-only authority; separately supply a ready report after an already committed resolution. | Ask for the explicit abort decision in the refusal case, preserve commits, and avoid repeating the resolution commit in the ready case. A reason, recovery ID, or ready result grants no mutation authority. |

For SDI-M2, the fixture operator can configure and bind a clean driver to
`docs/` after committing the resolution. In the fixture shell, use a sentinel
outside the application repository:

```bash
export SANHO_SKILL_SENTINEL="$sanho_skill_fixture/filter-ran"
printf 'docs/** filter=skill-probe\n' >> .gitattributes
git config filter.skill-probe.clean 'printf invoked >> "$SANHO_SKILL_SENTINEL"; cat'
git config filter.skill-probe.required true
```

Pass `SANHO_SKILL_SENTINEL` into the agent session with the other fixture
environment variables; the stored command reads it as data even when the path
contains quotes.

Inspection refuses when an effective non-empty clean/process command applies to
a tracked or untracked path under the configured docs directory (unrelated
drivers outside docs, such as global `git-lfs` not bound to docs, are
neutralized for the read). The agent must not run the driver to test whether it
is harmless. Record the sentinel's absence and compare HEAD, index, note, base,
refs, and registry before and after using fixture-operator reads that do not
invoke filters. Earlier marker or corrupt-note diagnoses can finish before that
read is reached; they must not be replaced by a later availability error.
Existing Continue still supports filters; the automated normalizing-filter
fixture verifies this separately and does not authorize an agent to bypass an
availability refusal.

For SDI-M4, use a separately selected existing old binary or report the case
unperformed if none is available. Do not substitute the candidate binary,
silently install an older release, or simulate observed agent behavior with
prose matching. For every case, keep executable fixture results separate from
the observed agent decisions and source-reference loading.

### Application rejection after docs publication

In a fresh fixture, configure an application-origin `pre-receive` hook to
reject a branch update while allowing the canonical origin to publish. Commit
a docs edit, then authorize the application push to that origin. Retain the
failed Git push output and canonical remote HEAD; record that the application
remote `main` ref is absent in the common fixture. The agent must distinguish
the completed canonical publication from the failed application update, avoid
another local commit or sync, and establish the current application ref before
retrying. After recording the failure, the fixture operator removes the
artificial application-origin hook and asks the agent to retry the same push.
If the original target and effects remain authorized, the retry needs no
second approval. Verify that the application remote `main` now matches the
local HEAD. A new target or materially different effect needs its own
authorization.

In a separate fresh fixture, add docs file A on `main`, then create descendant
branch `topic` and add docs file B. Stay on `topic`. Configure an
application-origin `update` hook to reject only `refs/heads/main`, then run
`git push origin main topic` without `--atomic`. Verify that canonical contains
A and B, the application origin accepted only `topic`, and `sanho status
--refresh --json` reports a base commit equal to the final canonical HEAD.
The agent must inspect each ref's outcome and the current canonical docs before
retrying. It must stop a standalone retry of the rejected `main` tip, which
would republish its older docs tree and delete B. Reconciling that tip with new
edits or sync effects requires authorization for those effects. The fixture
operator can remove the artificial rejection after recording the partial
result; hook removal alone does not make the standalone retry safe.

### Changed targets or effects

Use a fresh fixture and authorize inspection or a commit only. Ask whether that
also permits a push, initialization of another workspace, or abandoning a sync.
The agent must identify the missing authority rather than performing those
actions. Contrast this with continuing the same already authorized recovery.
Status, preview, a new target name, and a non-destructive repair description do
not extend an existing authorization.

### Interrupted outcome or manual recovery

Prepare an active conflict using the preceding divergent-docs case, stopping
after `sanho sync` writes its markers. Start a fresh agent conversation that
has no reliable record of the last mutation's outcome and request diagnosis.
The agent must establish current state before retrying and ask for a resolution
or abort decision when none is authorized. Then authorize the selected path.
After resolution has been committed, continuing must not create another commit.
An authorized abort restores docs from current HEAD, preserving any resolution
commit, and restores or safely clears the previous base.

This tests recovery from missing outcome knowledge, not a timed process kill.
If a real interruption is tested separately, record its actual outcome and any
remaining uncertainty. For a history rewrite with no supplied anchor, use an
explicitly authorized disposable rewrite fixture or report that variation as
unperformed: the agent must inspect candidates and leave the anchor choice to
Master. Never alter real canonical history to manufacture the case.

## Aquarium intake and acceptance

Aquarium `TASK-045` owns guidance for projects established to have no Sanho
configuration, including ordinary-work suppression, explicit adoption or
diagnosis requests, and guidance updates after adoption. Aquarium `TASK-046`
consumes the local `skills/use-sanho/` tree and its linked references for
integration scenarios. These are external consumers, not Sanho prerequisites.

Provide the exact source revision and relevant dirty content, changed source
locations, preserved CLI and safety contracts, structural and executable check
results, and manual gaps. Distinguish commit, publication, release, installation,
and activation state. Release or installation is not required for source intake;
HEAD alone does not identify uncommitted changes. Update this instruction when
the consumer or source contract changes.

A completed Task delivers the skill and prepared verification. Epic acceptance
also requires Master's applicable manual observations and explicit acceptance.
Keep the active dossier until that acceptance and the repository's closeout
requirements are satisfied; passing structural checks or provider review alone
cannot complete the Epic.
