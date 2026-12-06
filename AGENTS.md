# AGENTS.md

When using Bend:
- run `bend guide` to learn it
- use `LAWS.bend` to keep important rules
- run `bend PROOF.bend` before committing
- parallelize the code whenever possible

## How tidybin is verified

- `spec/model.bend` is tidybin's decision core: the planner (what to run for
  tidy/update, with which privileges), dry-run semantics, sudo decisions, and
  the braille spinner.
- `LAWS.bend` states the rules. **Humans own it.** Do not weaken, delete or
  reword a law to make a proof pass; the pre-commit hook refuses changes to
  it unless `TIDYBIN_LAWS_OK=1` is set by a human who reviewed the diff.
- `PROOF.bend` proves each law. Agents write and maintain it.
- `internal/plan` and `internal/spin` are Go ports of the model.
  `internal/plan/conformance_test.go` runs the Bend model and the Go code on
  the whole finite input domain and requires identical output.

## Adding a feature

1. If it makes a decision (what to delete, when to escalate, what a dry run
   does), model it in `spec/model.bend` first.
2. Ask the human for a law in `LAWS.bend`, or propose one for review.
3. Prove it in `PROOF.bend` (`make verify`).
4. Port it to Go and extend the conformance test (`make conformance`).
5. `make check` must pass; the pre-commit hook (`make hooks`) enforces it.

I/O code (scanning, resolvers, the executor, the TUI) is not modeled in Bend;
it is covered by Go tests and must carry out the plan faithfully
(`internal/act/act_test.go: TestBuildFollowsPlan`).

## Conventions

- Bubble Tea v2 (`charm.land/bubbletea/v2`): `View() tea.View`, `tea.KeyPressMsg`.
- Run independent work concurrently (directory scans, resolver stages,
  pkgutil queries); the Bend conformance harness renders with parallel calls.
- Never delete: move to the trash and journal it.
- Never run brew under sudo. Never touch SIP paths.
