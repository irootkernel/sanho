# Sanho

![Sanho synchronizing application documentation with a canonical Git repository](.github/assets/sanho-hero.png)

Sanho keeps the `docs/` directories of multiple application repositories
synchronized with one canonical docs repository, and tells you early when they
have drifted apart.

The product is exactly one executable:

- `sanho`: a CLI used by developers and by Git hooks in application workspaces.

There is no daemon, no socket, no HTTP API, no Web UI, no browser terminal, and
no session runtime. Nothing to install, start, supervise, or lose.

## Why

Docs that live next to the code they describe get edited by whoever is holding
the code. Docs that live in one shared repository stay findable and reviewable.
Sanho lets you have both: you edit `docs/` as ordinary files in your application
repository, and Sanho publishes and reconciles that directory against a
canonical docs repository using nothing but git's own semantics.

Two sentences describe the whole model:

- **Publication happens at `git push`.** Commits are local and private, exactly
  as in plain git.
- **Detection happens at `git commit`.** The commit path reads local state only,
  warns about stale docs, and blocks unresolved conflict markers.

The commit path needs no network access. A clean `sanho sync` that changes docs
creates an ordinary commit with your Git identity, as does `sanho pull --commit`
when it changes docs. A conflicted sync uses the standard Git idiom: resolve,
`git add`, `git commit`, then `sanho sync --continue`.

## Requirements

- Go 1.27 or later — **to install only.** The installed binary does not need Go.
- Git. No minimum version is enforced; merge paths use `git merge-tree
  --write-tree`, which needs git 2.38 or newer in practice. Shared object reads
  also require `--no-lazy-fetch`, and unborn HEAD checks require
  `show-ref --exists`. Missing capabilities fail at the operation that needs them.
- macOS or Linux.
- Non-interactive credentials that can read and write the docs repository.
  Sanho never prompts: network operations run with `GIT_TERMINAL_PROMPT=0` and
  `ssh -o BatchMode=yes`, so a passphrase-protected key must be in ssh-agent.

Node.js and npm are not required. The only runtime dependency is cobra.

## Quickstart

### Install

```bash
go install github.com/irootkernel/sanho/cmd/sanho@v0.2.7
sanho version
```

Go writes the binary to `GOBIN`, or to `$(go env GOPATH)/bin` when `GOBIN` is
unset. That directory must be on your interactive `PATH` for the `sanho`
command. Hooks installed by Sanho record that binary's absolute path, so GUI
Git clients do not need to reproduce the shell's `PATH`.

From a checkout:

```bash
make toolchain-install # install pinned development tools locally
make cli-build     # bin/sanho
make install       # go install ./cmd/sanho
```

Checkout development uses exact Go and Python versions from `mise.toml` and
artifacts locked in `mise.lock`. These are separate from the minimum Go version
in `go.mod` and module dependencies. System upgrades do not select a different
compiler. See [toolchain commands](docs/deployment.md#project-toolchains).

### Optional: configure an AI coding agent

Installing Sanho does not modify a project's `AGENTS.md` and does not install
an agent skill. Sanho works normally without either integration. You may use
the template below, the source-distributed skill, both together, or neither.

Copy only these essential project-wide rules into the applicable `AGENTS.md`:

```markdown
## Sanho

This repository uses Sanho to synchronize `docs/` with a canonical Git repository.

- Do not invoke Sanho for routine editing, review, build, or test work.
- Before an authorized commit, run `sanho status --json`. Before an authorized push, run `sanho status --refresh --json`; derive any next step from that current state.
- Let Git run the installed Sanho hooks. Never bypass them with `--no-verify`, a safety-evading force operation, or manual edits to Sanho-managed state.
- Sanho status never grants permission to commit or push. Re-read status after a Sanho, commit, or push mutation and report only what the resulting evidence proves.
- Require explicit user intent before `sanho init`, `sanho clean`, `sanho migrate`, `sanho sync --abort`, `sanho sync --rebase-onto`, `sanho doctor --fix`, or `sanho project` changes.
```

For fuller conditional guidance, use the complete
[`use-sanho` skill directory](skills/use-sanho/). For Codex, install user-scoped
skills under `$HOME/.agents/skills`. Other agents may use different discovery
paths, so consult their documentation before choosing a destination. From the
root of the checkout you reviewed, copy the whole directory, including its
references; do not replace an installed copy without choosing to upgrade it:

```bash
(
  set -eu
  sanho_skill_parent="${HOME}/.agents/skills"
  mkdir -p "$sanho_skill_parent"
  sanho_skill_target="$sanho_skill_parent/use-sanho"
  test ! -e "$sanho_skill_target"
  test ! -L "$sanho_skill_target"
  cp -R skills/use-sanho "$sanho_skill_target"
)
```

To download this layout instead, set `SANHO_SKILL_REF` to a published full
commit ID or release tag containing all five files below. The `v0.2.7` skill
predates `references/inspection.md`; use a reviewed checkout for these changes
until a containing revision is published. Do not mix files from different
revisions.

```bash
(
  set -eu
  sanho_skill_parent="${HOME}/.agents/skills"
  sanho_skill_ref="${SANHO_SKILL_REF:?Set a published revision containing this skill layout}"
  mkdir -p "$sanho_skill_parent"
  sanho_skill_target="$sanho_skill_parent/use-sanho"
  test ! -e "$sanho_skill_target"
  test ! -L "$sanho_skill_target"
  sanho_skill_tmp="$(mktemp -d "$sanho_skill_parent/.use-sanho.XXXXXX")"
  trap 'rm -rf "$sanho_skill_tmp"' EXIT
  mkdir -p "$sanho_skill_tmp/use-sanho/references"
  sanho_skill_url="https://raw.githubusercontent.com/irootkernel/sanho/$sanho_skill_ref/skills/use-sanho"
  curl -fsSLo "$sanho_skill_tmp/use-sanho/SKILL.md" "$sanho_skill_url/SKILL.md"
  for reference in lifecycle authoring recovery inspection; do
    curl -fsSLo "$sanho_skill_tmp/use-sanho/references/$reference.md" \
      "$sanho_skill_url/references/$reference.md"
  done
  mv "$sanho_skill_tmp/use-sanho" "$sanho_skill_target"
)
```

The skill is source-distributed: a source archive made from a revision that
contains it includes the directory. Earlier tags, including `v0.2.4`, do not
contain the skill.
`go install` installs only the `sanho` binary and does not copy or register the
skill.

### Initialize a workspace

Run this at the **root** of an application Git repository:

```bash
sanho init \
  --project example \
  --docs-repo-url git@github.com:example/example-docs.git
```

If `example` was already registered with `sanho project add` or by another
workspace in the same `SANHO_HOME`, the URL may be reused:

```bash
sanho init --project example
```

An explicit URL must match the registered value.

`init` registers the project, writes `.sanho.json`, creates a private clone of
the docs repository inside `.git/sanho/canonical`, installs six Git hooks, and
adds Sanho's state files to `.gitignore`. Then, depending on what it finds:

- Canonical has content and you have no local `docs/` — canonical's docs are
  checked out and staged. You make the commit.
- Canonical is empty — no base is recorded, and your first push publishes.
- You already have local `docs/` — the base is derived from the provenance
  already in your repository's history. Your files are never touched.

#### What belongs in Git

Commit the `.gitignore` update made by `sanho init`, but do not commit Sanho's
workspace state. Files such as `.sanho.json`, `.sanho_base.json`, the legacy
`.sanho_docs_hash`, their backups, pending-operation files, and atomic-write
temporary files describe one local checkout and remain ignored.

In particular, `.sanho.json` is not a shared project configuration file. It
contains checkout-specific identity, actor, and hook-placement information in
addition to the project name, docs repository URL, and docs directory. Removing
it from `.gitignore` or copying it between clones would make distinct
workspaces claim the same local identity and assumptions.

Each independent clone is therefore initialized separately with `sanho init`,
even when it belongs to the same project. Linked Git worktrees are the narrow
exception: they share the main worktree's configuration and private canonical
clone through the common Git directory while retaining worktree-local sync and
base state.

To give every contributor the same onboarding inputs, record the standard
`sanho init --project ... --docs-repo-url ...` command in the project's README
or `AGENTS.md`; do not publish Sanho's generated state as configuration. What
the repository shares is the tracked `docs/` tree and its Sanho provenance in
Git history, not a workspace's local Sanho state.

For a repository-local custom `core.hooksPath` or a recognized Husky 9 layout,
add `--manage-custom-hooks`. This explicit opt-in preserves existing scripts
and uses portable `sanho` invocations; global or repository-external hook paths
remain unsupported.

### The daily loop

```bash
sanho status     # where am I
sanho diff       # inspect incoming cached canonical changes
sanho log        # what changed in canonical, and which repository sent it
sanho show <commit> # what one canonical commit publishes, and what it said
sanho preview    # what `git push` would publish, without pushing
sanho check      # enforce explicit local/current/published policies
sanho sync       # reconcile with upstream
sanho pull       # just take canonical's docs (no local edits)
git push         # publish — there is no `sanho push`
```

Status separates the committed-tree merge preview from local command
readiness. A clean preview says how `HEAD` would merge; `sync now` and `pull
now` say whether the docs working copy passes those commands' current local
guards. They do not predict network availability or a later fetch.

`sanho log` answers the other question — where a document came from. Every
publication records its source repository, branch, workspace and application
commit, and `log` reads them back:

```text
9a41f2cbbbbb  2026-08-14  [SANHO] Publish docs from app/main (2 app commits)
              from product:/Users/me/work/app @ 3f0d1a5c7e21
                - docs: update the API guide
                - docs: fix a typo
5a2b0c1d4e6f  2026-08-12  docs: reworded upstream
```

The second line is absent for a commit made directly in the canonical
repository; `--json` reports those as `"kind": "external"` with a null `source`.
`--path <document>` narrows the listing to one file, and `--repository` /
`--workspace` narrow it to what one application repository or one checkout
sent — the question a docs repository shared by ten repositories actually
raises. Only publications carry a source, so a commit written directly in
canonical never matches either. Like `status` and `diff`,
`log` reads the last fetched snapshot unless you pass `--refresh`, and unlike
`diff` it needs no recorded base — it is what the rewrite-recovery message
tells you to run when the base can no longer be resolved.

`sanho show` reads a commit the listing named. That matters where provenance
runs out: a commit written directly in the canonical repository has none, so
only its contents can tell you whether it is the anchor you want.

```bash
sanho show 9a41f2cbbbbb                  # the documents it publishes
sanho show 9a41f2cbbbbb --path api.md    # one of them, as of that commit
```

It accepts the same revisions as `sanho sync --rebase-onto`, needs no recorded
base, and prints a binary document's size rather than its bytes.

`sanho preview` answers the other direction: what your next `git push` would
do, before you do it.

```text
sanho: pushing main would publish docs to canonical (fast_forward)
```

```text
sanho: pushing main would be rejected — canonical has moved and these docs
must be reconciled first (sync_required)
  docs/api.md
```

It runs the same evaluation the pre-push hook does and stops before anything is
written — no canonical commit, no ref, no local state. A rejection is a verdict,
not a failure, so preview exits 0 either way; `sanho check` is the command that
gates. The verdict is decided against the last fetched snapshot, so pass
`--refresh` when it has to be current.

A stale docs base produces a non-blocking freshness warning:

```text
sanho: docs base is 2 commits behind — 'sanho sync' will merge cleanly
```

The warning does not establish whether Git ultimately committed: another hook
or Git itself can still fail. Check the actual Git result before retrying, and
do not repeat a successful commit because of the warning. Use status to inspect
freshness rather than inferring it from silence. When you choose to reconcile,
`sanho sync` writes one `[SANHO] Sync docs to <oid12>` commit on a clean merge
that changes docs, using your Git identity:

```text
sanho: synced docs to 9a41f2cbbbbb (commit 3f0d1a5c7e21)
```

Then push as usual:

```text
sanho: published docs 9a41f2cbbbbb (fast_forward)
```

If Sanho rejects the push during pre-push validation, no remote ref is changed
by that attempt. Follow its complete recovery sequence, then retry the same
`git push`. A later application-remote rejection can occur after canonical
publication; inspect current state before treating a failed push as unchanged.

## The conflict idiom

A conflicted `sanho sync` is a **success**, not a failure. It did what it was
asked to do, the markers are in your worktree, and the exit code is 0.

```text
sanho: merged docs with upstream — 2 files have conflicts:
  docs/api.md
  docs/schema.md
Resolve the markers, then:  git add docs/ && git commit
Then complete the sync:     sanho sync --continue
To undo this sync:          sanho sync --abort
```

Markers are labeled by name, not by temp path:

```text
<<<<<<< sanho-ours
my sentence
=======
the upstream sentence
>>>>>>> sanho-upstream
```

Resolve it exactly as you would any merge conflict, then say so — the same
shape as `git rebase --continue`:

```bash
$EDITOR docs/api.md docs/schema.md
git add docs/
git commit -m "docs: resolve sync conflicts"
sanho sync --continue
git push
```

The commit is ordinary git work; `sanho sync --continue` is what ends the sync.
It clears the sync note and moves the docs base to the merge target — no commit,
no network — and until you run it, `git push` is refused and says so. Continue
allows any resolution on the paths that conflicted, including taking your side
unchanged. It refuses to advance the base if the resolution also changed or
omitted a non-conflicting upstream path; abort and run sync again in that case.

Or undo it:

```bash
sanho sync --abort
```

`sanho sync --abort` moves no application ref and creates no commit. It discards
uncommitted docs changes by restoring docs from current `HEAD`, preserving any
resolution commit. It restores the previous base recorded by the sync, or
clears the base when it cannot safely restore it. After an interruption,
inspect current state before retrying the same intended abort; do not assume
it failed or completed.

Every next-step command Sanho prints actually succeeds in the state where it is
printed. When no command can succeed, Sanho prints "manual intervention
required" plus diagnostics instead of a command that would fail.

## Command surface

```bash
sanho init      # register this repository as a workspace
sanho status    # base vs canonical, sync preview, siblings   (--refresh, --json)
sanho diff      # inspect incoming or local docs changes       (--refresh, --local, --stat, --name-only)
sanho log       # canonical history and its publication source (--refresh, -n, --path, --repository, --workspace, --json)
sanho show <commit> # what one canonical commit publishes       (--path, --refresh, --json)
sanho preview   # what a git push would publish                (--branch, --refresh, --json)
sanho check     # explicit CI policy checks                    (--require-clean, --require-current, --require-published, --json)
sanho state     # registered projects and workspaces          (--all, --json)
sanho sync      # reconcile   (--continue, --abort, --rebase-onto <oid>, --json)
sanho pull      # fast-forward consume                        (--commit, --json)
sanho clean     # remove Sanho from this workspace  (--dry-run, --remove-docs, -y)
sanho doctor    # check this workspace                        (--fix, --json)
sanho project   # add | delete a project registration
sanho workspace # forget a stale workspace registration
sanho migrate   # legacy workspace conversion (compatibility only)
sanho hook      # hook entry points (invoked by git, not by hand)
sanho version   # (--json)
```

Exit codes: `0` success · `1` a state you can act on · `2` a bug in Sanho.

`sanho doctor` exits 0 even when it finds warnings — a diagnostic command that
fails whenever it finds a problem cannot be used to investigate one.

## Installed Git hooks

| Hook | Role | Blocks? |
|---|---|---|
| `pre-commit` | Staged marker gate, local freshness warning | Markers only |
| `commit-msg` | Stamp `docs-base` / `docs-base-tree` trailers | Never |
| `pre-push` | Publish to canonical, marker gate, sync gate | Yes |
| `post-checkout` | Re-derive the docs base after HEAD moved | Never |
| `post-merge` | Same | Never |
| `post-rewrite` | Same (amend, rebase) | Never |

Hook lines are matched by **exact line**, so foreign hook content is preserved
verbatim on install and on removal.

## Validation

```bash
make test
make test-deploy
```

`make test` runs the routine gate: `test-prepare`, `test-unit`, `test-int`,
and `test-e2e` in that order (skipping `^TestDeploy`). `test-prepare` covers
toolchain checks, generation, formatting, module verification,
`scripts/docs-check.py`, package ownership, the `go/ast` architecture
guardrail, vet, and lint. `test-unit` runs pure zero-subprocess packages under
`-race` and `NO_NETWORK_ENV`. `test-int` runs real-Git adapters,
`test/docsync`, and in-process `test/cli/integration` (`cli.RunWithEnv` with
`TestMain` hook/`PATH`-shim re-exec) under `-race` and `NO_NETWORK_ENV`, with
no `cli-build`. `test-e2e` builds `bin/sanho` and drives it as a black box
against throwaway git repositories.

`make test-deploy` runs the disjoint closeout and release gate:
`test-deploy-unit`, `test-deploy-int`, and `test-deploy-e2e` (`-run '^TestDeploy'`).
It covers boundary and stress tests, the `TestDeployGuidanceClosure` matrix,
`test/install`, and unskipped `test/scale` (`SANHO_SCALE=1 make test-scale`
remains a focused alias). Failing fixture runs preserve redacted diagnostics
under `tmp/test-failures/`; passing runs leave no files.

Guidance closure is enforced, not aspirational. Every message that names a next
command lives in one catalog; a unit test parses the message file as source and
fails the build when a message is added without a catalog entry; and
`TestDeployGuidanceClosure` in `test/cli/e2e` (run by `make test-deploy-e2e`)
reaches each advising state, asserts the message appears, then runs the command
it names in that state and requires success.

Release checks that need real remotes, branch protection rules, or multiple
machines are documented in the
[hands-on test checklist](docs/hands-on-testing.md).

## Documentation

- [Documentation index](docs/README.md) — maintainer ownership, authority,
  roadmap identity, and contribution routing.
- [Architecture](docs/architecture.md) — the implementation authority: runtime,
  Git, provenance, publication, sync, persistence, concurrency, and safety
  contracts.
- [Operations](docs/operations.md) — daily flows and failure response.
- [Recovery procedures](docs/recovery.md) — what to do when something is stuck.
- [Deployment rules](docs/deployment.md) — install, onboard, upgrade, remove.
- [CLI JSON output](docs/cli-json.md) — `--json` schemas and agent automation
  norms.
- [Hands-on test checklist](docs/hands-on-testing.md) — pre-release manual
  verification.
- [Changelog](CHANGELOG.md)

All repository documentation is written in English. `docs/architecture.md` is
the current implementation authority; release history lives in the changelog
and Git history.
