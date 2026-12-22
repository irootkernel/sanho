# TODO

This index owns future epic-sized candidates and temporary dossiers retained
while adopted Epics are active. It does not own roadmap identity, ordering, or
status.

## Future candidates

No future candidates are currently registered.

An unadopted `TODO-*.md` file represents one epic-sized idea. It has no Epic or
Task identity until it is explicitly adopted into the canonical roadmap.

## Adopted dossiers

- [EPIC-005: Test suite architecture and testability seam overhaul](EPIC-005-test-pyramid-and-seams.md)
  defines the approved four-tier pyramid (`prepare`, `unit`, `int`, `e2e`),
  routine `make test` vs. closeout/release `make test-deploy` partition,
  network-free `unit` and `int` rules, internal testability seams, prose-test
  conversions, and sequential Task gates. Consult the
  [roadmap](../roadmap/README.md#epic-005-test-suite-architecture-and-testability-seam-overhaul)
  for its lifecycle status.

When a candidate is adopted with Tasks, retain its file here as the Epic's
temporary dossier, identify the Epic in the dossier, register it in this
section, and link it from the roadmap with `Detailed SOT`. Before Epic
completion, promote durable content to its canonical owner, remove the index
entry and dossier, and replace `Detailed SOT` with `Canonical Outcomes` links.
