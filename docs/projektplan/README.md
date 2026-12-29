# Quader · Project plan

Where a development session starts, on any machine with a checkout. Everything here is in git; nothing binding lives in a local
directory or a local memory ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)).

## Read first

1. [CLAUDE.md](../../CLAUDE.md): the stage rules (pre-alpha, CI until the first stable release, tests stay runnable, product and
   naming rules).
2. [rules.md](rules.md): how the work runs (mandate, hard rules, builders and the lander's gate, push and release, decisions, the
   owner's installation).
3. [open.md](open.md): what is open, the next items in order.

## The files

| File | What it is | Kept how |
|---|---|---|
| [promt.md](promt.md) | The file a new session is pointed at: the task in short and where to start | Holds only references, so it changes only when a file it names moves |
| [rules.md](rules.md) | Every rule that governs the work, with the owner's words and dates | A new rule or a changed one in the same step he gives it |
| [open.md](open.md) | Open work, findings, what waits for the owner, the list for later, what is not verified | Every landing, finding and decision in the same step; closed items are deleted |
| [decisions.md](decisions.md) | The owner's words that decide plan or process and have no spec decision block | An entry moves to the spec once a decision block holds it |
| [decision-pipeline.md](decision-pipeline.md) | How an open question is decided without the owner: the stages, the yardstick, what follows a verdict; the page the owner means by "Entscheidungspipeline" | When he changes the procedure |
| [`builder-brief.md`](builder-brief.md) | The rule block every builder brief carries | With the gate or the brief it describes |
| [SECURITY_REPORT.md](SECURITY_REPORT.md), [security-review/](security-review/) | The security review of 2026-12-23: every finding (`SR-<n>`) and what became of it, 319 of 329 fixed; one file per module and per sweep | A finding's row and text change only in the run that fixes it |
| [FULL.md](FULL.md) | Everything after the beta: the formats still to come and the platform blocks; parked ideas are not decided | Statuses when a block starts or ends |
| [llm-models.md](llm-models.md) | Research behind FULL.md's block L, local LLM models (2026-11-27) | Read when block L is planned |

The beta is closed (2026-12-01); its plan is in git history, its exit criteria and evidence in the
[roadmap](../coverage/roadmap.md). The requirements, decisions and gaps are in the [spec](../spec/README.md) and on the
[security pages](../security/README.md); the decision log is [docs/decisions.md](../decisions.md).

## The order of work

1. Start of a run: sweep worktrees, read [ClamAV issue 725](rules.md#6--the-owners-installation-and-repositories), read the last
   CI and nightly runs, and the owner's installation.
2. Blockers first: `main` red, data that can be lost.
3. [open.md](open.md) section 1, in its order: what is in work, then the next package.
4. Up to four builders on whole features; planners and researches beside them. Each lands through the
   [lander's gate](rules.md#the-landers-gate), pushed, CI watched per job, the release followed to the owner's installation.
5. Findings that do not block: a small one in the package's own files is mended before the package lands; another gets a row
   once a failing test or a run shows it ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)).
6. A question: decided by the [decision pipeline](decision-pipeline.md) and recorded; only what he alone can do or reverse goes
   to him, one at a time.
7. End of a run: everything landed, open.md current, a short German report.
