# Triage of the open H gaps, per group

One file per group of [gaps-plan.md](../gaps-plan.md), written by a read-only triager against `05ce724f4` (main of 2026-12-21)
and kept as written, except the rows the consolidating plan corrected on 2026-12-21: each says so in its evidence
(`Consolidation, 2026-12-21: …`), each file says which below its title, and gaps-plan.md's
[spot checks](../gaps-plan.md#spot-checks) say why. A package that closes gaps deletes their rows here in the same change, so these
files show only what is open.

Each file has five parts: a header (headings read against the group's total, counts per verdict, class and size), the triage
table, candidate packages, questions for the owner, and notes.

The table's columns: `| H-<n> | page | title | state | verdict | class | size | area | evidence |`.

- **state:** what the gap's text says (`live`, `dormant`, `unmarked`), `→ <the triager's>` where it disagrees.
- **verdict:** STALE (the code already closes it; delete or narrow the heading), CLOSE (it needs code), PLANNED (an open package
  of another plan closes it), ACCEPT (a limit worth keeping), DORMANT (it cannot happen today; the trigger is named), DUP (another
  heading names the same mechanism), OWNER (only the owner can decide it).
- **class:** security, data, correctness, availability, ux, ops, test, doc.
- **size** of a CLOSE row: S (up to half a builder-day), M (up to one and a half), L (up to three), XL (to be split).
- **evidence:** **[V]** read in the code, with `file:line`; **[R]** read from a run or a log; **[I]** inferred, with the reason.
