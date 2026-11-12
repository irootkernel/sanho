# Sanho Deployment

Sanho v0.2 is a single CLI. There is no daemon, service registration, socket,
container image, or frontend asset to deploy.

## Requirements

- Go 1.27 or newer to build. On macOS, the Go 1.27 toolchain requires macOS 13
  Ventura or newer.
- Git at runtime. No minimum is enforced; merge paths require Git 2.38 or newer
  in practice. Shared object reads also require `--no-lazy-fetch`, and unborn
  HEAD checks require `show-ref --exists`. Missing capabilities fail at the
  operation that needs them.
- Read/write credentials for the canonical docs repository.
- Non-interactive SSH access for hook execution.

Network Git commands disable terminal prompts and use SSH BatchMode. Validate
credentials before onboarding:

```bash
GIT_TERMINAL_PROMPT=0 git ls-remote <docs-repo-url> refs/heads/main
```

## Install

Use a pinned release for reproducibility:

```bash
go install github.com/irootkernel/sanho/cmd/sanho@v0.2.7
sanho version
command -v sanho
```

For checkout development:

```bash
make toolchain-install
make cli-build       # bin/sanho
make cli-install
```

## Project toolchains

`mise.toml` owns exact Go and Python execution versions. `mise.lock` records
archives and checksums for macOS and Linux on arm64 and amd64.
`scripts/mise-bootstrap.txt` pins mise itself. The Go minimum in `go.mod`,
module dependencies, and linter version remain separate contracts.

| Command | Purpose |
|---|---|
| `make help` | List development commands without installing tools |
| `make toolchain-install` | Install pinned mise, Go, and Python under `bin/.toolchains/` |
| `make toolchain-check` | Show actual versions and resolved executable paths |
| `make toolchain-check FORMAT=json` | Emit the successful identity report as JSON |
| `make toolchain-update TOOL=go VERSION=1.27.5` | Change an exact language version and refresh its platform locks |
| `./scripts/toolchain go test ./internal/buildinfo` | Run a selected Go command |
| `./scripts/toolchain python /path/to/helper.py` | Run a documentation or release helper with pinned Python |

For an upgrade, specify a patch version with the update command, inspect the
`mise.toml` and `mise.lock` diff, run `make toolchain-install`, then run affected
checks and the required repository gate. `TOOL` accepts `go` or `python`;
ranges and `latest` are rejected. Updating versions does not install them or
raise the minimum Go version. To revert, restore both files from the reviewed
revision and install those versions again.

Builds and tests never install tools or fall back to system interpreters.
Missing or mismatched tools fail with recovery guidance on stderr. Each Go
command exports its selected bin directory and `GOTOOLCHAIN=local` to children;
`GOBIN` and `GOPATH` retain their normal installation meaning. Python commands
ignore user Python paths and virtual environments. Personal mise configuration
is excluded. Go commands require only Go; Python helpers require only Python.
The full preparation suite also verifies the toolchain contract.

Use the Python wrapper for Aquarium documentation and release scripts; do not
edit the installed plugin or run its scripts through bare `python3`. The
checked helpers use the standard library. Other external helpers retain their
own package/environment requirements; missing packages require explicit setup.

The installed Sanho binary needs no language runtime. CI uses shell checkout
and these same installation commands, with no JavaScript Actions, TypeScript
compiler, or JavaScript package manager. Rust and Ruby toolchains are not used.
Tool installation changes only the ignored project directory, without changing
the global shell or installing the Sanho product binary.

The source tree also distributes an optional `use-sanho` agent skill under
`skills/use-sanho/` for AI coding agents. It is documentation, not a deployed
artifact: installing the binary never installs or registers it.

Distribute the complete directory from one reviewed revision: `SKILL.md` and
the `authoring.md`, `inspection.md`, `lifecycle.md`, and `recovery.md` references.
The [agent setup instructions](../README.md#optional-configure-an-ai-coding-agent)
cover checkout copies and downloads into an agent-specific skill directory.
Use a checkout until a revision containing the new layout is published;
`v0.2.7` does not include the inspection reference. Copying source, releasing
Sanho, installing the binary, and activating an agent skill are separate steps.

## Retire an Aquarium development selection

The aquarium-dev producer targets and consumer verification are no longer
supported. Use the checkout build above or a pinned Sanho release.

Existing host selections require a separate retirement by Aquarium, which owns
the shared manager and its state. Before retirement, identify the enrolled
checkout and exact owned hook block, settle queued or active builds, and check
whether a development command is still selected. Preserve foreign hook content,
production binaries and state, paired skills, and other producers' selections.
Use an Aquarium-supported ownership-checked detachment procedure; do not edit
managed enrollment records or remove selected artifacts by hand. If that
procedure is unavailable, report the remaining connection to Aquarium and keep
host detachment explicitly incomplete. Source cleanup alone does not detach a
host. Final shared-manager removal remains Aquarium's responsibility.

## Onboard a workspace

Run from the application repository root:

```bash
sanho init \
  --project example \
  --docs-repo-url git@github.com:example/example-docs.git
```

| Flag | Default | Purpose |
|---|---|---|
| `--project` | required | Registry project name |
| `--docs-repo-url` | registered project URL | Canonical docs repository; required when the project is not registered |
| `--docs-dir` | `docs` | Repository-relative docs directory |
| `--actor-email` | Git user email | Canonical commit identity |
| `--manage-custom-hooks` | off | Opt in to repository-local custom/Husky hooks |
| `--force` | off | Replace existing docs from canonical; requires `-y` |
| `-y`, `--yes` | off | Confirm destructive behavior |

Init registers the project and workspace, writes v2 config, creates the private
clone, derives a safe base, installs six hooks, and updates `.gitignore`.

After an explicit project registration, later workspaces sharing the same
`SANHO_HOME` can omit the URL:

```bash
sanho project add example --docs-repo-url git@github.com:example/example-docs.git
sanho init --project example
```

Supplying a different URL for an existing project is rejected before workspace
state is written.

If canonical has content and local docs do not exist, init checks out and stages
the canonical docs; the user makes the commit. If canonical is empty, the first
application push publishes. Existing local docs require provenance; Sanho never
guesses their base.

### Custom hooks and Husky

A non-default `core.hooksPath` is rejected before any workspace write unless the
user passes `--manage-custom-hooks`. Only a normalized repository-local path or
a recognized Husky 9 `.husky/_` layout is accepted. Global, external,
unrecognized, and symlinked paths remain unsupported.

Default hooks call the installed binary by canonical absolute path. Managed
custom/Husky scripts use portable `sanho` lookup because they may be tracked.
Husky generated shims are never modified.

Verify onboarding:

```bash
sanho status
sanho doctor
git status
```

## State layout

```text
~/.sanho/                         0700
  state.json                      0600
  state.json.bak                  0600
  state.lock                      0600

<application>/
  .sanho.json                     0644, ignored
  .sanho_base.json                0644, ignored
  <git-common-dir>/sanho/canonical/ 0700
  <git-dir>/sanho/sync.json       active conflicts only
```

The private clone is under the Git common directory so linked worktrees share
it. The sync note is worktree-specific.

## Upgrade within v0.2

```bash
go install github.com/irootkernel/sanho/cmd/sanho@vX.Y.Z
sanho version
sanho doctor
```

Replacing a binary at the same installed path activates default hooks without
rewriting them. Custom/Husky hooks resolve `sanho` through PATH. Run `doctor` to
confirm both modes after an upgrade. Follow release-note instructions when a
release adds an idempotent workspace repair.

`sanho migrate` remains a compatibility command for legacy workspace state; it
is not part of normal v0.2 deployment. Released compatibility history is in
`CHANGELOG.md`.

## Remove

Preview first:

```bash
sanho clean --dry-run
sanho clean -y
```

Clean removes only recognized Sanho hook lines, workspace state, the private
clone when no managed linked worktree still owns it, and the registry entry.
Foreign hook content and application docs remain. Use `--remove-docs` only with
explicit authorization to remove the working docs directory.

Project registration can be removed after its workspaces are clean:

```bash
sanho project delete <project>
```

If a checkout directory was deleted without cleaning it first, remove its
stale registry row with `sanho workspace forget <workspace-id>`. This does not
replace `sanho clean` for a live checkout.

After every workspace is removed:

```bash
rm "$(go env GOPATH)/bin/sanho"
```

Inspect `~/.sanho` before deleting it. It contains registry state, not canonical
document data.
