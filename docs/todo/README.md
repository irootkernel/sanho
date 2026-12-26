# TODO

This index owns future epic-sized candidates and temporary dossiers retained
while adopted Epics are active. It does not own roadmap identity, ordering, or
status.

## Future candidates

- **Wave 4A `sanho v0.3.0` (`TIDE` & single-pass Git observation alignment)**:
  Consolidate status and inspection Git plumbing onto a single-pass read model
  (reducing per-read Git subprocess invocations from `48-67` to `6-10`), retire
  the legacy `v0.1` `sanhod` migration stack, align state paths with
  `${SANHO_HOME:-${ROOT_KERNEL_HOME:-~/.root-kernel}/sanho}`, adopt
  `aquarium-test-contract/v2` Mode 1, and align open-root `TIDE-1A` observation
  with post-`INIT-08` Gul (`I4`). Keep unadopted until `Gul INIT-08` and the
  consolidated `sanho v0.2.11` Sync Window 1 release complete.

An unadopted `TODO-*.md` file represents one epic-sized idea. It has no Epic or
Task identity until it is explicitly adopted into the canonical roadmap.

## Adopted dossiers

No active dossiers are currently registered.

When a candidate is adopted with Tasks, retain its file here as the Epic's
temporary dossier, identify the Epic in the dossier, register it in this
section, and link it from the roadmap with `Detailed SOT`. Before Epic
completion, promote durable content to its canonical owner, remove the index
entry and dossier, and replace `Detailed SOT` with `Canonical Outcomes` links.
