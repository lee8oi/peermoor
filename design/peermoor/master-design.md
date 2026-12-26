# Peermoor — master design (split 2026-12-26)

This file has been split into per-section files. The design authority is
now:

- **`design/peermoor/INDEX.md`** — status header, section map, and the
  compatibility line for old "master-design §N" references.
- **`design/peermoor/sections/`** — one file per section:
  `1-vocabulary.md`, `2-events.md`, `3-verbs.md`, `4-persistence.md`,
  `5-text-protocol.md`, `6-browser.md`, `7-builder.md`,
  `8-implementation.md`.

Section and sub-section numbers (§1.1, §4.15, §5.6, §7.5, …) are
unchanged; old references of the form "master-design §N.M" resolve to
`sections/N-*.md §N.M`. The pre-split single file is in git history
(commit 37e3472, amended by the §4.15 additions).
