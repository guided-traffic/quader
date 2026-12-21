# Item 9 · The open H gaps, planned as one effort

**State: in planning since 2026-12-21.** The owner, 2026-12-21: "Starte die Planung für die H-Lücken", and the same hour: "Das
Ergebnis der H-Lücken muss unbedingt in einer seperaten Datei dokumentiert werden, damit es in einer seperaten Session weiter
bearbeitet weren kann." This file and the folder [gaps-triage/](gaps-triage/) are that record: a session that starts here needs
nothing from the session that wrote them. Item 9 of [open.md](../open.md) points here; its origin is the owner's decision of
2026-12-17 ([decisions.md](../decisions.md#2026-12-17--two-gaps-of-the-cargo-remote-now-every-other-gap-later-as-one-effort-after-the-new-registries)).

## Continue in a separate session

1. Read [CLAUDE.md](../../../CLAUDE.md), [rules.md](../rules.md) and this file whole. The triage files are read per package, not
   whole.
2. The state line above says where the work stands. While it says **in planning**, the six groups are triaged (the table below
   links each file) and the consolidating planner has not yet written the packages and the questions.
3. Once planned, the packages below are built in their order, at most four builders at a time, by the rules of
   [rules.md](../rules.md) (briefs, landing, gate). A package that lands deletes its row here, the closed gaps' headings on their
   spec and security pages, and their rows in the triage files, in the same change.
4. The owner's questions are put to him one at a time, each with options and a recommendation; his answer is written here and in
   [decisions.md](../decisions.md) before it is built.

## Count

On `05ce724f4` (main of 2026-12-21) the spec and security pages hold **1,410** open `H-…` headings: 775 on spec pages, 635 on
security pages, 311 numbered H-4000 and above (75 on 2026-12-17). On 2026-12-17 there were 1,177.

## Triage

Six read-only triagers read one group of pages each at `05ce724f4` and decide every heading: STALE (the code already closes it),
CLOSE (it needs code), PLANNED (an open package of another plan closes it), ACCEPT (a limit worth keeping), DORMANT (it cannot
happen today; the trigger is named), DUP (another heading names the same mechanism) or OWNER (only the owner can decide it). Every
STALE row and every CLOSE row of class security or data carries the `file:line` that shows it [V].

| Group | Pages | Headings | Triage file |
|---|---|---|---|
| G1 | Access edges: the bastion, CI federation, Terraform, delegated administration, SCIM | 222 | [G1.md](gaps-triage/G1.md): 172 ACCEPT, 30 CLOSE (24 S, 6 M; ten candidate packages, about 20.5 builder-days [I]), 10 DORMANT, 8 DUP, 2 STALE, no OWNER |
| G2 | Supply chain: malware and vulnerability scanning, signatures, curation | 205 | [G2.md](gaps-triage/G2.md): 165 ACCEPT, 24 CLOSE (18 S, 4 M, 2 L; 11 candidate packages, about 19.5 builder-days [I]), 7 DUP, 6 DORMANT, 2 STALE (narrowings), 1 PLANNED (H-4480 by DL-WHY-8), no OWNER |
| G3 | Platform core: data, secrets, storage, transport, identity, authorization | 201 | [G3.md](gaps-triage/G3.md): 145 ACCEPT, 21 CLOSE (20 S, 1 M; six candidate packages, about 11.5 builder-days [I]), 25 DORMANT, 6 DUP, 2 STALE, 2 OWNER (H-46, H-22: parked hardenings) |
| G4 | Platform features and surfaces: API and UI, endpoints, downloads, links, uploads, search, usage, the agent, repositories and proxy, operations, HA | 260 | [G4.md](gaps-triage/G4.md): 200 ACCEPT, 35 CLOSE (29 S, 5 M, 1 L; 16 candidate packages, about 24.5 builder-days [I]), 24 DORMANT, 1 DUP, no STALE, PLANNED or OWNER |
| G5 | Formats built before 2026-12-17 (Ansible, Debian, generic, Go, Helm, Hugging Face, Maven, npm, NuGet, OCI, Ollama, pub, PyPI, Terraform registry) and their security pages | 285 | [G5.md](gaps-triage/G5.md): 222 ACCEPT, 35 CLOSE (23 S, 12 M; 12 candidate packages, about 27.5 builder-days [I]), 10 DUP, 10 DORMANT, 8 OWNER (six parked features, H-4475), no STALE or PLANNED |
| G6 | Formats of 2026-12-17 onward (Alpine, Cargo, Composer, Conan, Conda, CRAN, Hex, RPM, RubyGems, VS Code extensions) | 237 | [G6.md](gaps-triage/G6.md): 142 ACCEPT, 69 CLOSE (43 S, 26 M; 27 candidate packages, about 57.5 builder-days [I]), 16 DORMANT, 4 DUP, 3 PLANNED, 2 STALE, 1 OWNER (H-4459: trusted publishing beyond npm); read against main while CRAN, VSX and Hex are still being built |

## Packages

Written by the consolidating planner once the six triage files are complete.

## Questions for the owner

Written by the consolidating planner once the six triage files are complete.
