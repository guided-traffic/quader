# Item 9 · The open H gaps, planned as one effort

**State (2026-12-29): planned on 2026-12-21; seventy-nine of its 89 packages have landed, GAP-48 with chain 71 ("Ja, GAP-48 ist
freigegeben"), GAP-49 with chain 30, GAP-23 with chain 31, GAP-50 and GAP-39 with chain 33, GAP-13, GAP-14 and GAP-18 with chain
35, GAP-21 whole with chain 36, GAP-37, GAP-7, GAP-10, GAP-36 and GAP-41 with chain 39, GAP-35, GAP-74 and GAP-12 with chain 40,
GAP-6 with chain 42, GAP-24, GAP-25, GAP-15 and GAP-67 whole with chain 43, GAP-33 and GAP-9 with chain 44, GAP-38, GAP-65,
GAP-26 and GAP-3 with chain 45, GAP-17 whole and GAP-27 with chain 46, GAP-61, GAP-29 and GAP-19 with chain 47, GAP-16, GAP-59,
GAP-30 and GAP-44 with chain 48, GAP-45, GAP-62, GAP-77, GAP-34, GAP-5, GAP-68, GAP-58 and GAP-63 with chain 49, GAP-42, GAP-75,
GAP-2 and GAP-46 whole with chain 50, GAP-8, GAP-28, GAP-31, GAP-40, GAP-78 and GAP-57 with chain 51, GAP-81, GAP-82 and GAP-83
with chain 52, GAP-84, GAP-85 and GAP-86 with chain 53, GAP-32, GAP-56, GAP-87, GAP-88 and GAP-89 with chain 54, GAP-69 and
GAP-76 with chain 55, GAP-1 whole, GAP-11 and GAP-70 with chain 56, GAP-55 and GAP-66 with chain 57, GAP-52, GAP-72 and GAP-73,
the last two whole, with chain 58, GAP-71 whole with chain 59, GAP-4 whole with chain 60, and GAP-51 whole with chain 61. GAP-22
ended with its first part: the second is not built, by decision. Chain 33 also landed the parts GAP-22a and GAP-51a, chain 34
the part GAP-51c, chain 38 the parts GAP-4a and GAP-73a, chain 40 the part GAP-67a, chain 55 the part GAP-1a, chain 56 the part
GAP-72b, chain 59 the part GAP-20a, chain 60 the part GAP-79a and the first of GAP-43a's two changes, and chain 61 the part
GAP-53a. The triage of 2026-12-26 [added eight](#the-30-headings-triaged-on-2026-12-26), GAP-90 to GAP-97, of which GAP-90
landed with chain 35, GAP-94 with chain 52, GAP-92, GAP-93 and GAP-97 with chain 53, GAP-91 with chain 57 and GAP-96 with chain
60, and the owner pulled three more the same day, [GAP-98 to GAP-100](#g--pulled-by-the-owner-on-2026-12-26), of which GAP-98
landed with chain 36, GAP-99 with chain 37 and GAP-100 with chain 50. So 10 packages are left, about 17.5 builder-days [I]. The
owner released them into the current fix run on 2026-12-25** ("Ist hiermit teil der aktuellen Session. Plan das also in den
aktuellen fix lauf mit ein.", [step 4](#continue-in-a-separate-session)); 9 are to build, since the rest of GAP-47 goes into
packages of [the fix run](security-fixes-plan.md), of which the first two landed with chain 61. A planner took the count again
on 2026-12-25 (step 5) and placed them [beside the run's other packages](#read-against-main-on-2026-12-25). The 1,410 open `H-…`
headings of `05ce724f4` are triaged and consolidated: 1,045 ACCEPT, 215 CLOSE, 90 DORMANT, 36 DUP, 10 STALE, 9 OWNER, 5 PLANNED.
89 packages of 173.5 builder-days [I] (80 code packages of 163.5 days, 9 documentation packages of 10 days). The plan's one
question for the owner, on the parked items, [is answered](#questions-for-the-owner). Once every package has landed about 930
headings remain [I], namely the 829 accepted limits that stay, the 90 dormant gaps, the 3 OWNER rows that stay parked and 8
headings of other verdicts narrowed to their rest.

The owner, 2026-12-21: "Starte die Planung für die H-Lücken", and the same hour: "Das Ergebnis der H-Lücken muss unbedingt in einer
seperaten Datei dokumentiert werden, damit es in einer seperaten Session weiter bearbeitet weren kann." This file and the folder
[gaps-triage/](gaps-triage/) are that record: a session that starts here needs nothing from the session that wrote them. Item 9 of
[open.md](../open.md) points here; its origin is the owner's decision of 2026-12-17
([decisions.md](../decisions.md#2026-12-17--two-gaps-of-the-cargo-remote-now-every-other-gap-later-as-one-effort-after-the-new-registries)).

## Continue in a separate session

1. Read [CLAUDE.md](../../../CLAUDE.md), [rules.md](../rules.md) and this file whole. The triage files are read per package, not
   whole: a package's brief takes its section below and the triage rows of its gaps (their evidence carries the `file:line`).
2. The state line above says where the work stands. Since 2026-12-25 every package is released (step 4), and none waits for a
   discussion of its own. They are built in the order of [the current run](#read-against-main-on-2026-12-25), at most four
   builders at a time, by the rules of [rules.md](../rules.md) (briefs, landing, gate). A package may start once the packages it
   depends on have landed, and never beside a package of its "Not at once with" column (they change the same files). A package's
   **First step**, where it has one, settles a point the triage left open before its change is written; if the point turns out
   otherwise, the builder reports it and the package is re-cut here first.
3. A package that lands deletes its row and its section here, the closed gaps' headings on their spec and security pages, the links
   to them (`grep -rn 'H-<n>' docs/`), and their rows in the triage files, in the same change. A narrowed heading is rewritten to
   its rest, keeps its number, and keeps its row with a note. What a package changes in behaviour updates `docs/` and
   `docs/manual/` in the same change.
4. **The 88 packages are released into the current fix run** (the owner, 2026-12-25: "Ist hiermit teil der aktuellen Session.
   Plan das also in den aktuellen fix lauf mit ein. Wir wollen uns die ganze nächste Woche um die Fixes kümmern.",
   [decisions.md](../decisions.md#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)). They are planned
   into [the order of that run](security-fixes-plan.md#the-order-of-the-follow-ups), [lane by
   lane](#read-against-main-on-2026-12-25), and at most four builders work at once, as before. No package waits for a discussion
   of its own any more. What only he can decide is still put to him, one question at a time; the [question on the parked
   items](#questions-for-the-owner) is answered since 2026-12-26. What a package changes is shown to him as the finds on the way
   are. Until that day another rule held (the owner, 2026-12-21: "Punkt 9: Jede der 89 Lücken muss mit mir leider einzeln
   besprochen werden. Aber nicht jetzt. Bitte dokumentiere alles und fahre mit deinen anderen Aufgaben fort."): each package was
   to be discussed with him before it was built.
5. Before the first package, and again before the documentation packages, the [count](#count) is taken again on `main`. A heading
   added since `05ce724f4` is triaged with the columns of [gaps-triage/README.md](gaps-triage/README.md) into its group's file and
   planned here; a heading that went has its row deleted.
6. [SECURITY_REPORT.md](../SECURITY_REPORT.md) (on `main` since `fa7f1a7dd`), the security review of
   2026-12-21, is a separate effort: its findings are not folded into this plan, and this plan does not change it.

## Count

On `05ce724f4` (main of 2026-12-21) the spec and security pages hold **1,410** open `H-…` headings: 775 on spec pages, 635 on
security pages, 311 numbered H-4000 and above (75 on 2026-12-17). On 2026-12-17 there were 1,177. Counted as every line
`^#{2,4} H-[0-9]+` outside code fences in `docs/spec/**` and `docs/security/**` [V]; each number occurs once [V], and the six
triage files hold exactly one row for each of the 1,410 [V].

On `306fe391d` (main when this plan was written, four commits after `05ce724f4`) the count is the same: no heading added, none
removed, none retitled [V] ([changes](#changes-since-05ce724f4)).

## Read against main on 2026-12-25

A planner read this plan against `main` (`432039f96f`) and against the files of every bundle and package of [the fix
run](security-fixes-plan.md#the-order-of-the-follow-ups). Nothing was built or tested for it; hours are estimates [I].

**The count:** 1,527 open headings, 847 on spec pages and 680 on security pages, against 1,410 at the triage. 139 were added and
22 are gone. 58 of the added stand in [the changes](#changes-since-05ce724f4) already; 81 have no triage row. The planner
proposes 24 of them PLANNED, 19 ACCEPT, 7 DORMANT and 1 CLOSE (H-4987); the other 30
[were triaged on 2026-12-26](#the-30-headings-triaged-on-2026-12-26). Chain 29 removes H-4917 and H-5059 and adds H-5081,
H-5082, H-5083 and H-5085; chain 30 removes H-4283, H-4304, H-4775 and H-5055, narrows H-3304 and adds H-5086 and H-5089; chain
31 removes H-4066, H-4067, H-4069, H-4937 and H-5020 and adds H-5091; chain 32 removes H-5086, narrows H-4199, rewrites H-3048
and adds H-5094 and H-5096, which left 1,524 open headings; chain 33 removes H-650, H-1178, H-3761, H-4029, H-4053 and H-5054,
narrows or rewrites H-67, H-1177, H-1180, H-4354, H-4393 and H-5024, and adds H-5098 and H-5099, which left 1,520; chain 34
removes H-4014, H-4159, H-4162 and H-4163, extends H-4120, rewrites H-5018 and adds H-5101, which left 1,517; chain 35 removes
H-865, H-900, H-901, H-2473, H-3596 and H-4303, narrows H-3231, H-3233, H-4871 and H-5016, amends H-4057 and adds H-5100, H-5102
and H-5103, which left 1,514; chain 36 removes H-2170 and H-2720, narrows H-4003, changes H-4881 and H-5019 and adds H-5104 and
H-5105, which left 1,514; chain 37 removes H-891, changes H-2540, H-2541, H-3180, H-4057 and H-4836 and adds H-5107 and H-5110,
which left 1,515; chain 38 removes H-460 and H-2316, narrows H-428, H-2280, H-2927, H-2928 and H-3415, extends H-3427 and adds
H-5109, H-5111 and H-5112, which left 1,516; chain 39 removes H-78, H-436, H-445, H-592, H-641, H-2465, H-2481, H-3003, H-4506
and H-4560 and narrows H-2468 and H-2480, which left 1,506; chain 40 removes H-2468, H-2613, H-3644, H-4439, H-4511 and H-4520,
narrows H-628, widens H-2616, H-4433 and H-5065 and adds none, which left 1,500; chain 41 removes H-5098, changes H-313, H-2926,
H-4173, H-5100 and H-5101 and adds H-5117, H-5118, H-5120 and H-5121, which left 1,503; chain 42 removes H-3742, narrows H-1252
and H-558 and adds H-5124, H-5126 and H-5129, which left 1,505; chain 43 removes H-2541, H-2614, H-4028, H-4032 and H-5129,
narrows H-2540, H-2612 and H-4057, extends H-5118 and adds H-5128, which left 1,501; chain 44 removes H-93, H-328, H-416,
H-2521, H-2588, H-2731, H-3040 and H-3593, rewrites H-14 and adds none, which left 1,493; chain 45 removes H-566, H-768, H-3061
and H-4154, narrows H-51, H-3062 and H-4725 and adds H-5140 and H-5142, which left 1,491; chain 46 removes H-3046, H-3583,
H-3734 and H-3738, narrows H-3062 and H-3145, extends H-3180, H-3181 and H-4776 and adds H-5145, which left 1,488; chain 47
removes H-345, H-523, H-3575, H-4237, H-4279 and H-4321, narrows H-575, widens H-487, changes H-5145 and adds H-5150, which left
1,483; chain 48 removes H-811, H-1661, H-2260, H-2474, H-2840, H-4231, H-4236, H-4260, H-4273, H-4281 and H-4387, rewords H-1105
and H-1141 and adds H-5156, which left 1,473; chain 49 removes H-323, H-2221, H-2543, H-2878, H-3614, H-4134, H-4141, H-4441,
H-4541, H-4547, H-4343, H-4344, H-4395 and H-1390, narrows H-710, H-2282, H-2576, H-4133 and H-4886, extends H-2502 and H-1383
and adds H-5166, which left 1,460; chain 50 removes H-2310, H-2339, H-4135, H-4278, H-630, H-2120 and H-2141, narrows H-2263 and
H-5049, extends H-4742, rewords H-2311, H-2338, H-4050 and H-4051, which has a new title, and adds H-5114, H-5170 and H-5177,
which left 1,456; chain 51 removes H-1205, H-2476, H-2477, H-2478, H-2495, H-2500, H-2501, H-4009, H-4016, H-4018, H-4127,
H-4138, H-4147, H-4148, H-4179 and H-4456, narrows H-385 and H-1380, rewords H-2292, H-2491, H-2492 and H-2497 and adds H-5174,
H-5175, H-5176 and H-5179, which left 1,444; chain 52 removes H-442, H-567, H-2060, H-2800, H-4010, H-4011, H-4241, H-4987 and
H-5010 and joins twenty-nine more into the heading that names the same: H-3226 into H-4397, H-13 into H-552, H-43 into H-113 and
H-112, H-121 into H-3630, H-389 into H-2449, H-393 into H-282, H-478 into H-309, H-479 into H-40, H-487 and H-4276 into H-486,
H-1186 into H-1189, H-1341 into H-1301, H-1344 into H-1281, H-1380 into H-385 and H-1102, H-2272 into H-2290, H-2403 into
H-1108, H-2464 into H-155, H-2466 into H-209, H-2484 into H-385, H-2520 into H-383, H-3519 into H-2961, H-3565 into H-2981,
H-3566 into H-2982, H-3925 into H-2000, H-4049 into H-3303, H-4164 into H-4025, H-4180 into H-4183, H-4252 into H-3413 and
H-4435 into H-311; it writes twenty-two limits into the rule each limits, H-384, H-391, H-398, H-437, H-439, H-441, H-454,
H-557, H-1243, H-1247, H-1290, H-1325, H-1480, H-2274, H-2407, H-2578, H-2651, H-2810, H-2984, H-3032, H-3526 and H-3735; it
narrows H-555 and H-1194, gives H-486, H-1003, H-2314, H-3624, H-3630 and H-4183 a new title, moves H-2118 to the page of OCI
and adds H-5182, which left 1,385; chain 53 removes H-4988, and H-693 and H-4483, which do not hold, writes ninety-five limits
into the rule each limits, H-981, H-1176, H-1183, H-1184, H-1185, H-1204, H-1224, H-1238, H-1540, H-1541, H-1884, H-1975,
H-2022, H-2023, H-2031, H-2405, H-2630, H-2912, H-4268, H-320, H-504, H-804, H-879, H-980, H-1050, H-1051, H-1964, H-1995,
H-2001, H-2002, H-2082, H-2151, H-2152, H-2165, H-2240, H-2250, H-2251, H-2252, H-2253, H-2254, H-2265, H-2266, H-2267, H-2341,
H-2342, H-2343, H-2570, H-2610, H-2616, H-722, H-845, H-861, H-863, H-867, H-893, H-1971, H-2093, H-2094, H-2100, H-2121,
H-2122, H-2130, H-2131, H-2132, H-2134, H-2155, H-2164, H-2923, H-2924, H-3067, H-3335, H-3389, H-3410, H-3411, H-3413, H-3416,
H-3417, H-3420, H-3422, H-3423, H-3424, H-3427, H-3443, H-3505, H-3516, H-3523, H-3547, H-3599, H-3636, H-3690, H-3844, H-4250,
H-4251, H-4253 and H-4255, and narrows H-5007, H-5025 and H-5033, each with a new title, which left 1,287; chain 54 removes
H-3018, H-3021, H-3031, H-4012, H-4182 and H-4380, writes ninety-seven limits into the rule each limits, H-608, H-828, H-1680,
H-2091, H-2117, H-3110, H-3112, H-3113, H-3114, H-3140, H-3142, H-3195, H-3273, H-3312, H-3371, H-3571, H-3603, H-3770, H-4196,
H-4197, H-4198, H-4200, H-4203, H-4204, H-4205, H-4258, H-4320, H-4323, H-4324, H-4327, H-4330, H-4331, H-4394, H-4000, H-4002,
H-4006, H-4013, H-4015, H-4023, H-4026, H-4031, H-4043, H-4045, H-4052, H-4054, H-4059, H-4061, H-4062, H-4063, H-4065, H-4106,
H-4124, H-4131, H-4139, H-4140, H-4146, H-4188, H-4211, H-4212, H-4217, H-4222, H-4223, H-4341, H-4342, H-4348, H-4351, H-4402,
H-4403, H-4410, H-4415, H-4416, H-4417, H-4419, H-4420, H-4421, H-4423, H-4427, H-4430, H-4434, H-4438, H-4449, H-4451, H-4452,
H-4453, H-4455, H-4457, H-4458, H-4460, H-4461, H-4465, H-4507, H-4535, H-4539, H-4543, H-4548, H-4549 and H-4565, narrows
H-3022, with a new title, and adds H-5183, which left 1,185; chain 55 removes H-569, H-2661, H-2691, H-2700, H-4033, H-4091 and
H-4145 and adds none, which left 1,178; chain 56 removes H-792, H-793, H-885, H-1002, H-1848, H-1930, H-2143, H-2460 and H-3301,
narrows H-564, with a new title, and adds H-5180, which left 1,170; chain 57 removes H-1001, H-2650, H-2830, H-2831, H-4035 and
H-4969, narrows H-5081 and adds none, which left 1,164; chain 58 removes H-3141, H-4119, H-4218 and H-4325 and adds H-5185,
H-5186 and H-5187, which left 1,163; chain 59 removes H-713, H-2182, H-3426, H-3554, H-4266 and H-4285, narrows H-4036 and
H-4123, each with a new title, and adds H-5188, which left 1,158; chain 60 removes H-451 and H-4225, narrows H-2275, with a new
title, rewords H-5015 and H-5082 and adds H-5190, which left 1,157; chain 61 removes H-4055, narrows H-2927, H-2928, H-4632,
H-4044 and H-4113, the last two each with a new title, widens H-4042, rewords H-5145 and adds none, which leaves 1,156.

**The packages:** other work has finished none of them. GAP-47 was taken over by SRF-RANGEWAIT-1, which landed with chain 38;
its rest goes into SRF-RANGESTAGED-1, which landed with chain 61, and SRF-RANGEOTHERREPLICA-1. Nine are narrower than their
sections say (GAP-2, GAP-3, GAP-10, GAP-33, GAP-35, GAP-37, GAP-41, GAP-55 and GAP-77), 78 are unchanged. 87 are to build: 38 of
size S, 38 M and 11 L. The large ones (GAP-1, GAP-4, GAP-17, GAP-21, GAP-22, GAP-51, GAP-60, GAP-67, GAP-71, GAP-72 and GAP-73)
are cut into 23 parts, so there are 99 builds. The decisions of 2026-12-26 made two packages of GAP-18, which have both landed,
and a third part of GAP-21, whose three parts have landed too. Decided packages of the run take single gaps over:
SRF-LOGINNAMES-1 took H-2720 from GAP-10 and has landed, the bundles FAILWORDS and BOUNDWORDS H-4538 from GAP-41, which landed
without it, SRF-RPMBUILDSTREAM-1 and SRF-VIRTSHARED-1 H-4017 and H-4137 from GAP-55, which landed without them.
SRF-FORMATCACHE-1, which GAP-53, GAP-54, GAP-60 and GAP-20 waited for, landed with chain 60 and holds GAP-96.

**The time** [I]; no package of this plan had been built when it was read, so the first few show whether it holds. GAP-49,
planned with 1.5 builder-days, took one builder about an hour, without its part on H-4199, which SRF-UPSTREAMPACE-1 took. The
run without this plan: 87 items, 107 builder hours, 47 hours by the clock. With it: 186 items, 276 hours, 95 hours by the clock,
or 135 if everything takes half as long again. So these packages add about 2.0 to 3.4 days, and the whole run ends after about
4.0 to 5.6 days if it goes on through the nights. What limits it is the number of builders, not the landing.

**The lanes.** Packages that change the same files follow one another; the lanes run beside each other: fourteen when this was
read, five now, since the lanes of the sign-in, the endpoints and the limits, of the shared readers of archives, of the
documentation, of RPM and Debian, of the restore, the storage and the files, of RubyGems, npm, Maven and pub, of Alpine, of the
screens and of the Bastion are through. The order in a lane, with this plan's packages alone:

| Lane | Order |
|---|---|
| CI and tests | GAP-80 (in work), then SRF-RELOADSETTLE-1 of the fix run; GAP-64 |
| Malware, models, images, advisories | the second change of GAP-43a (built; it lands with SRF-SPELLEDMEMBER-1, built too, and SRF-SPELLEDGUARD-1, in work); then GAP-43b, a measurement that needs a quiet host |
| Single formats (only the packages of one format follow each other) | GAP-79b, which waits for the owner |
| Conda and CRAN | SRF-READINGWAITER-1 and SRF-ROWSNESTEDGATE-1 of the fix run, then GAP-53b and GAP-54; GAP-20b (built; a follow-up lands with it); the places of GAP-60b, GAP-95 and GAP-60a are not set yet |
| Downloads from a remote | the rest of GAP-47, inside SRF-RANGEOTHERREPLICA-1 (in work) |

**In work:** GAP-80 since 2026-12-28, and SRF-RANGEOTHERREPLICA-1, the last part of the rest of GAP-47, since 2026-12-29. Built,
each waiting for a follow-up that lands with it: GAP-20b, and the second change of GAP-43a with SRF-SPELLEDMEMBER-1 of the fix
run, whose follow-up SRF-SPELLEDGUARD-1 is in work. GAP-20 counts as landed only with GAP-20b, Conda's part, GAP-43 only with
that second change and the measurement GAP-43b, GAP-47 only with SRF-RANGEOTHERREPLICA-1, GAP-53 only with GAP-53b, and GAP-79
only with GAP-79b. The first steps of GAP-20 and GAP-79 are answered (their sections). GAP-22b was started on 2026-12-27 and is
not built, by the deciding agent's decision of that day ([its row](#decided-by-the-development-agent)). The first package of
each other lane that waits for nothing is free to start. The others start as soon as what they wait for stands in an assembled
chain.

**Decided by the deciding agent on 2026-12-28:** the frames of GAP-91, GAP-92, GAP-93, GAP-94 and GAP-97; what each of those
left says stands in [its section](#f--from-the-triage-of-2026-12-26), and no question of them waits for the owner. GAP-93
narrows H-5033, where the plan said it closes it. Both measurements were made on 2026-12-28. GAP-93's found no pair of packages
its rule would refuse, and it landed with chain 53. GAP-92's confirmed its rule on links, and which header records are refused
was decided again with it: GAP-92 became two packages, GAP-92b for the header records and GAP-92a for the links, which both
landed with chain 53. GAP-94 landed with chain 52, GAP-97 with chain 53 and GAP-91 with chain 57. The same day the age of the
newest base backup was decided, which the first part of GAP-11 had left: it is the part GAP-11b, and both landed with chain 56.
GAP-53 and GAP-79 were decided that day too, each in two parts, and so was the rest of GAP-47; what each says stands in its section.

**Decided by the deciding agent on 2026-12-26:** GAP-4a and GAP-73a, which both landed with chain 38. What the plan had
otherwise stands in the section of each package. No package is left to decide. What GAP-25 left of H-2540 inside a zip is the
row SRF-ZIPMEMBERKINDS-1 of [the fix run](security-fixes-plan.md#follow-ups-the-builders-reported). GAP-3 narrowed H-51 and did
not close it, as the plan had said: a restore still loses the npm versions newer than the backup, with the tags that named them,
and what had not reached the journal; both stay as accepted limits. The yanks and deprecations of eight more formats (H-5142)
are the row SRF-MARKSJOURNAL-1 there. GAP-27 narrowed H-3062 and H-3145; the plan had expected to close both.
[H-3062](../../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone)
lists what is still judged by ClamAV alone: a Keras file in the older form `.h5`; in an archive, a file the check cannot read to
its end; an archive in an archive in an archive, a 7z, a rar and an `ar`; what lies in archives past their bounds; a compressed
file that is neither a tar nor a pickle, and a pickle in zstd; a pickle of protocol 0 or 1 under another name than a pickle's;
and PyTorch's oldest format, a tar.
[H-3145](../../security/malware-scanning.md#h-3145--a-model-in-a-compressed-tar-above-clamavs-limits-stays-unscannable) keeps
the model in a compressed tar above ClamAV's limits: the model check finds a malicious file in it and vouches for none. Both
stay open with that rest; three rows of the fix run take single points (SRF-ARCHIVEBOUNDSAID-1, SRF-OLDJOBLIB-1 and
SRF-ZSTDPICKLE-1). GAP-29 narrowed H-575 and did not close it, as the plan had said.
[H-575](../../security/vulnerability-scanning.md#h-575--a-record-that-is-rejected-is-not-applied) keeps three cases: a record
that fails validation; one that a bound of its reading as a stream stops; and a version left out of a record that lists more
than `max_record_size` holds, where no range of the record covers it. Each is counted, logged and alerted.

**Built otherwise than planned, with chain 48:** GAP-16 asks whether another scanner can scan, not whether it is ready, since a
scanner that loads a signature set is not ready for that time;
[H-1105](../../security/malware-scanning.md#h-1105--a-taken-over-clamd-reaches-every-artifact-its-pod-scans-at-the-same-time)
holds what is left: the only scanner, or two that refuse, still put a set back. GAP-59 has a migration, where its triage named
none, and opens
[H-5156](../../spec/formats/rubygems.md#h-5156--a-virtuals-versions-names-a-gem-whose-last-version-is-gone-until-the-months-rewrite).
GAP-30's block sits in the file layer and not in the format's serve check, so a copy and a move of a blocked image are refused
too; and the releases of a Debian version stand in its package details and not on its grade card, since a suite's release
changes no grade. GAP-44 has no next folder to go on to for Debian, whose lookup names one suite: its notice says when a lookup
reads that suite again.

**Built otherwise than planned, with chain 49:** GAP-45 does not restart a replica whose memory its transfers hold, since a
restart would cut them, and its bound on the connections holds for the process and not for each listener. GAP-77 has a
migration, where the plan named none, and keeps
[H-4133](../../spec/formats/cargo.md#h-4133--a-virtuals-search-counts-the-crates-past-an-upstreams-page-as-the-upstream-does) as
an accepted limit: a virtual's search counts the crates past an upstream's page as the upstream does. GAP-34 counts an upload by
checksum as a download of its source always, and records it where downloads are recorded; its case stands in the integration
area `files`, not in `audit`. GAP-5 narrows
[H-2576](../../spec/bastion.md#h-2576--a-bastion-reports-its-cache-hits-per-registration-and-content-not-per-replica-and-file)
where the plan said it closes it, and the heading has a new text: the crash is covered, and the cases that heading held beside
it stay. GAP-68 has a screen, where the plan said none, and opens
[H-5166](../../spec/formats/oci.md#h-5166--a-charts-dependency-on-a-chart-of-the-other-kind-of-repository-is-not-under-used-by).
GAP-58 has two migrations and raises the format contract to version 39 (ADR-933), where the plan named neither; an unfinished
upload waits a fixed seven days, and the rule has the recipe revision as its unit
([Q-CONAN-10510](../../spec/formats/conan.md#q-conan-10510--a-rule-that-keeps-the-newest-revisions-has-the-recipe-revision-as-its-unit)).
GAP-63 reads every format through a virtual repository, not OCI and Debian alone, since 16 formats have such a route
([Q-BAS-22810](../../spec/bastion.md#q-bas-22810--check-21-reads-every-format-through-a-virtual-repository-over-a-host-of-its-own)).
It brought two access fixes with it: a caller who may read one NuGet package gets its symbol file through a virtual repository,
and one who may read one Alpine package its file. A review of the two was worked in before the package landed.

**Built otherwise than planned, with chain 50:** GAP-42 writes a newer check that found the same once an hour for the advisories
and at the next run for an image, after everything a change of access waits for
([Q-BAS-44950](../../spec/bastion.md#q-bas-44950--a-newer-check-for-vulnerabilities-writes-the-versions-states-once-an-hour-after-everything-else)).
Its index is bounded in bytes, not in entries, and leaves out the packages with the largest documentation
([Q-BAS-44960](../../spec/bastion.md#q-bas-44960--the-documentation-index-is-bounded-by-its-memory-and-leaves-out-the-packages-with-the-largest-documentation)).
GAP-75 has a migration, where the plan named none, and marks a crate or an archive Quader cannot read as unread, so that a copy
out of the remote is refused. What was stored before is described once it is stored again. GAP-2 leaves H-50 as it was, since
NuGet's half was built with chain 80; its text for a virtual repository changes a screen, and it opens
[H-5170](../../spec/formats/debian.md#h-5170--a-restore-takes-a-remotes-rollback-floor-back-to-the-backups). GAP-46's ceiling
counts upstream requests and not pulls
([Q-LIM-17251](../../spec/usage-and-limits.md#q-lim-17251--a-docker-hub-remote-without-an-account-starts-with-an-anonymous-ceiling));
two mends found on the way are in it: saving one ceiling leaves the other alone, and every change raises the version of both.
GAP-100 opens
[H-5114](../../spec/formats/ansible.md#h-5114--the-documentation-search-across-collections-does-not-find-the-entry-points-of-a-role-read-through-a-remote)
and [H-5177](../../spec/formats/ansible.md#h-5177--a-role-inside-a-collection-read-through-a-remote-shows-no-entry-points),
which the row SRF-COLLECTIONROLEDOC-1 of [the fix run](security-fixes-plan.md) builds.

**Built otherwise than planned, with chain 51:** GAP-8 changes no product code. The plan's premise had not held since
[Q-VULN-130](../../spec/vulnerability-scanning.md#q-vuln-130--every-change-of-the-evaluation-that-sets-a-download-block-records-vulnerabilityfindingstatus_changed-with-block-set-its-cause-and-the-journal-entry):
a download block that the evaluation of an advisory sets is a journaled event, and the feed carries it. The package adds the
test that shows it, and
[H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)
lists now which changes yield no entry, the enforcement switched on in the configuration file among them. GAP-28 has a
migration, where the plan named none: the end date is judged when a signature is read, and nothing is stored. It opens
[H-5175](../../security/artifact-signatures.md#h-5175--a-bastion-serves-a-gated-artifact-for-up-to-ten-minutes-after-its-signatures-end-date).
GAP-31 has a migration too and an addition to the format contract (ADR-935), whose version stays; a refusal ends once the
upstream sends what the remote accepts, and it opens
[H-5179](../../spec/formats/rpm.md#h-5179--a-remote-takes-an-older-signed-repomdxml-again). GAP-40 has a migration, and its
first gap was wider than its heading: a "not found" kept on one endpoint answered on the other as well
([Q-API-20900](../../spec/api-and-ui.md#q-api-20900--a-kept-badge-belongs-to-the-endpoint-it-was-asked-on)). H-2501 is closed
from reading, not from a run: only the default endpoint serves the web interface. GAP-78 names a release by the host's own and
any other directory as it is stored
([Q-APK-37450](../../spec/formats/alpine.md#q-apk-37450--the-setups-lines-name-the-directories-the-repository-holds-a-release-by-the-hosts));
it opens
[H-5174](../../spec/formats/alpine.md#h-5174--a-host-of-a-release-the-repository-holds-nothing-for-gets-a-line-without-an-index).
GAP-57 raises the interface of a Bastion to version 37, so that the main installation and a Bastion are upgraded together, and
adds to the format contract (ADR-936), whose version stays. Debian declares a pair too, `Release` with `Release.gpg`. It opens
[H-5176](../../spec/bastion.md#h-5176--two-replicas-with-a-cache-of-their-own-can-serve-the-halves-of-a-pair-from-two-generations).
No RPM, Debian or Hex client was run through a Bastion.

**Built otherwise than planned, with chain 52:** GAP-81 also removed H-4987, joined H-3226 into H-4397, and corrected on some
thirty further headings whether they are live or dormant, or a text the code had overtaken. With it Q-CONDA-73 stands with the
decisions of its page, which was the row SRF-CONDASPECPLACE-1 of [the fix run](security-fixes-plan.md). GAP-82 corrected two of
the texts it kept, where the code said otherwise: without Valkey a Bastion divides each limit by its replicas (H-2449), and a
caller of an unlisted file is served from a Bastion's cache for five minutes by default, not ten (H-385). H-4166 of the Conda
page names H-4183's mechanism too and was not in the section's table; it is the row SRF-CONDAFROZENGAP-1 there. GAP-83 merged
and renamed nothing. It corrected the rule on replacing a Bastion's token (R-BAS-006), which said that the screen shows which
replica uses which token: the replica's metric and its log line do, and a view of it is the row SRF-TOKENREPLICA-1 there. GAP-94
ends a wait by what is due before its end, measured on the database's clock (Q-API-28600), and opened no gap.

**Built otherwise than planned, with chain 53:** GAP-84, GAP-85 and GAP-86 moved 95 of the 97 headings of their sections. The
other two, H-693 and H-4483, are closed, since they do not hold: a connection held at the close is named by its borrower, and
the fetch H-4483 named runs through the engine's client and is recorded. No heading stayed for a risk. Each of the three also
corrected sentences the code does not bear. GAP-93 narrows H-5033, and an object store that fails while an archive is read no
longer ends the indexing of a symbol package for good. GAP-92 was built in two halves. GAP-92b, the header records, narrows
H-5007 where the plan said it closes it, and holds a rule of its own for CRAN and one for Alpine (Q-ARCH-48930). GAP-92a, the
links, closes H-4988; a link that cannot be followed, by its length or because it leads back into itself, is refused too
(Q-ARCH-56650). GAP-97 also pages the list of a repository's links in the API, which may answer a short page with a cursor
(Q-API-36300), and gives H-5025 a new title: the number of links has no bound.

**Built otherwise than planned, with chain 54:** GAP-87, GAP-88 and GAP-89 moved every heading of their sections, 97; none
stayed for a risk and none is closed. Terraform and RubyGems, which the sections named, had no row in them. The three also
corrected sentences the code does not bear. With them the documentation lane is through. GAP-56 moves the packages in the
repository's index job and not in a job of its own, so that no build meets a half-moved repository (Q-RPM-35380), and bounds the
cuts at three per replica (Q-RPM-35381). What H-4182 said of a cut file above the cache's bound is by design and stands in that
decision. GAP-32 narrows H-3022, where the plan said it closes it: two limits of a remote have a default of the server's that
may be a number, so the code cannot clear them. A stored secret carries the version its writer gave (Q-TFP-7780), and it opens
[H-5183](../../spec/terraform-provider.md#h-5183--a-secret-replaced-under-the-same-version-is-no-drift): a secret replaced under the same version shows no drift. The plan had no migration
for the theme's marker; it has one, 00394.

**Built otherwise than planned, with chain 55:** GAP-1 is built in two halves. GAP-1a closes H-569 and H-4033: the journal
carries each setting that somebody tightened and each upstream key that somebody took out, for every format that has such keys,
Hex included, which the plan did not name (Q-REPO-61150, Q-REPO-61180). A pull-through remote of Debian that is left without a
key is disabled too. GAP-1b, the levels and the members marked external, landed with chain 56, and with it GAP-1 is whole.
GAP-76 closes H-4145 with a job that reads the header of each package a remote stored, where the plan had the parse of the
metadata keep the entries of every package the upstream lists: so only what a remote holds is described, and the upstream is not
asked again (Q-RPM-43190). It has a migration, 00395, which the plan did not name, and it mends a test of GAP-56. GAP-69 closes
its four headings. An owner's ID, name and picture go only to whom the project names its people (Q-AUTHZ-9100), and the screen
of a project's members still reads every page, so that its sort by role stays exact (Q-UI-43630).

**Built otherwise than planned, with chain 56:** GAP-11 is built in two parts. H-793 was a fault and not a missing test:
Quader's signer kept the key it had derived, so after only the secret access key of an object store was replaced it went on
signing with the old one until the day ended or the pod restarted. It takes the new key at once now. H-792 is closed: the checks
that open a restore's session end after the connect timeout, and all of them within the retry budget. The plan had the platform
check warn when the newest base backup is older than the recovery window. That check cannot know it: PostgreSQL keeps no trace
of a base backup that was taken from a standby, one that only seeded a standby looks like a real one, and Quader holds no login
to the archive. So two alerts of the chart say it, from the metric of the backup tool: the newest base backup is older than the
window, or nothing tells its age (Q-HA-35010). They stand where a recovery window is declared. H-564 stays open under a new
title. The check of the lifecycle rules counts only rules that reach a connection's blobs or journal (Q-HA-27140), where the
plan had it look at rules for the whole bucket. GAP-1b closes H-2460, H-885 and H-1002 and opens H-5180, an account that is
younger than the restore point. Beyond its section it names a group's people when the group is marked after they joined, and it
replays an entry that takes more than 1,000 memberships away at once, which was skipped before (Q-AUTH-27980, Q-AUTHZ-9160).
GAP-72b closes H-3301 with a read of its own beside the chart's version and an optional interface of the format contract, since
the Helm format does not read OCI's names itself (Q-HELM-11660). Images that a chart names only in its templates or values are
not found; that is a limit of R-HELM-022. GAP-72a, the files in a tar layer, landed with chain 58. GAP-70 closes its three
headings. A signature check that failed is a state in words and no fifth badge, since the four badges are the owner's decision
(Q-SIG-36110). An image with more than a hundred other tags names those that are names before those that are a hash
(Q-API-51940).

**Built otherwise than planned, with chain 57:** GAP-55 closes H-4035 and narrows H-5081. It leaves RPM's H-4017 and H-4137 to
the two rows of [the fix run](security-fixes-plan.md) that took them. A connection test charges what it reads beyond its first
part for every format, and not for Alpine's alone (Q-REPO-69060). A refusal for want of memory is named as Quader's own in the
test, in CRAN's and Hex's stages too. The uploaded and the fetched v3 package and the copies of a merge are charged as planned
(Q-APK-45340, Q-APK-45341); the build of a local index is not, since it runs in a job outside a request. GAP-66 closes its four
headings. The count of a recursive change and the list of the sets a repository can choose are operations of their own
(Q-STOR-51500, Q-STOR-51501), the latter without where else a set is used. The built-in project `upstream` is left out once a
level is chosen (Q-API-52000). The effective read names the CI projects beside the mapping whose jobs own a name
(Q-AUTHZ-17000). GAP-91 closes H-4969. The evaluation is asked under which names the advisories know the stored versions of the
claimed packages (Q-VULN-32400); a version that a copy brought out of a remote is left out, since no claim decides it. A claim
that a first publish sets still queues nothing, for any format, which is the row SRF-AUTOCLAIMEVAL-1 there.

**Built otherwise than planned, with chain 58:** GAP-52 closes H-4119 and H-4218 and opens H-5185. A document's row in the table
holds the content served last, and not a date for each content: bytes that come back after others get a new date, where the plan
would have given them their old one (Q-APK-45390, Q-COMPOSER-15390). It also mends an answer of a single replica: a merge it had
kept came back with its old date after other bytes had been served. GAP-73b closes H-4325 and opens H-5186. The line for the
Flutter SDK stands in the generic remote's own setup, where the plan had it in pub's, and only while the repository can be read
without a token; the guide of a pub repository names that remote (Q-GENERIC-11750). GAP-72a closes H-3141 and opens H-5187. It
lists the files of uncompressed tar layers alone, read from the stored layer a page at a time, by an operation of its own; most
images have compressed layers (Q-OCI-21020). What the three left are rows of [the fix run](security-fixes-plan.md#the-queue):
SRF-GENERICGUIDEKEEP-1, SRF-FLUTTERLINE-1, SRF-FLUTTERRULES-1 and SRF-ONEFILELAYER-1.

**Built otherwise than planned, with chain 59:** GAP-71 closes its six headings. The versions a mirror leaves out are rows of a
table of their own, at most 1,000 a package, which the package's next plan replaces, and the API lists them (Q-REPO-69110); only
a mirror of container images leaves versions out today. **Moved to** links where the project holds the new artifact in a
repository the reader may read (Q-MVN-13650). Where a host takes no upload, one sentence stands in its place and names the hosts
that do, to a signed-in reader; an endpoint with exposure rules counts as none, and where no host is named the sentence leads to
an administrator (Q-EP-25990). A guarded NuGet name shows the versions of the pages the remote holds and says that they are a
part (Q-NUGET-42900). A name deleted at Hugging Face protects its commit no longer once the remote has learned of the deletion
(Q-HF-15490). GAP-20a narrows H-4036 and H-4123, where the plan said that it closes them; both have a new title. An Alpine
upload's own directory is asked for at the upstream, and no other (Q-APK-53340, ADR-940). A registry's lookup of a crate is
asked only for a name with two or more separators, since the two index files settle the others, and a registry without that
lookup is left (Q-CARGO-28420). What the two left are rows of [the fix run](security-fixes-plan.md#the-queue): SRF-SETUPHOST-1,
SRF-UPLOADBRIEFLY-1, SRF-SHADOWFORBIDDEN-1 and SRF-SHADOWFILLSHARE-1.

**Built otherwise than planned, with chain 60:** GAP-4b closes H-451. The plan had the whole verifying read at the first ranged
read "per validation"; since every request for a part is a validation, that would have been a whole read for each part. The
first read in parts of a kept file reads it whole once per replica and keeps the digests of its segments, and every part is
checked against them before a byte leaves (Q-BAS-60700). With a cache key the stored format did that already; new there is that
a refusal deletes the entry too. GAP-79a closes H-4225 and opens H-5190, since Quader checks the form of the address and not
that a mailbox stands behind it. The mark that a registry asks is a field of the format contract, whose version stays (ADR-943).
GAP-96 was built inside SRF-FORMATCACHE-1: a classic Conda index past the bound of one reading is kept in 16 parts, each read
when a file of it is first asked for (Q-CONDA-28100). H-5015 keeps its title with a new rest, readings that pass the budget of
all formats together, and a part that passes the bound itself, which is dormant. Of GAP-43a the first change landed: the
RateLimit field of a request that a download limit or a block refuses names no longer a wait than its `Retry-After` on the paths
of NuGet and Ansible Galaxy. It narrows H-2275 where the plan said that it closes it, since the fields of an upload and of an
endpoint's class are written elsewhere (SRF-RATELIMITCLASSES-1 of [the fix run](security-fixes-plan.md#the-queue)).

**Built otherwise than planned, with chain 61:** GAP-51b closes H-4055, and a record of a classic Conda index that does not read
costs only itself. Its file name still counts for the repository that lists it, so a virtual repository serves no other member's
file in its place; an index of which no record reads and one past the bounds of a whole index are still refused (Q-CONDA-36220).
The count stands in the log alone (SRF-CONDASKIPPEDSHOWN-1 of [the fix run](security-fixes-plan.md#the-queue)). GAP-53a narrows
H-4044 and H-4113, as planned. The fingerprint of what a caller may read is made with a key of the installation's key ring,
which the plan did not say: a change of the active key makes each client of a filtered index download it once more
(Q-ARCH-88660). An index too large to keep is filtered while it is sent, and an unchanged one is answered `304` all the same
(Q-CONDA-36150). Of the rest of GAP-47, SRF-RANGESTAGED-1 and SRF-WINDOWSHARE-1 landed: a large file that is staged in the
object store is read from a window of the replica's disk while it arrives (Q-REPO-77140, Q-REPO-77150). They narrow H-2927 and
H-2928, and H-4632 too, which the plan did not name.

**Two questions of this plan wait for the owner:** whether a remote of Anaconda's channels sends the header that says the terms
were accepted (GAP-79b, [open.md](../open.md#4--waiting-for-the-owner)). It holds no other package back. The second is whether
the two names of an official image are one image for every member of a virtual repository (GAP-43, SRF-SPELLEDMEMBER-1, the same
place); it holds nothing back. He decided GAP-46's second part on 2026-12-27
([decisions.md](../decisions.md#2026-12-27--a-docker-hub-remote-without-an-account-starts-with-a-limit-for-callers-who-are-not-signed-in)).
He answered on 2026-12-26: a measurement at a public registry may send a contact address
([decisions.md](../decisions.md#2026-12-26--a-contact-address-may-go-with-every-measurement-at-a-public-registry)), and
[the parked items](#questions-for-the-owner) are answered whole. H-46 (signed backups, built by the security fixes) and H-746
(landed) are no questions any more. Eleven parked headings are not asked and come back when he names one: H-1, H-2, H-803,
H-810, H-821, H-1188, H-1189, H-1192, H-1215, H-2081 and H-2200.

### The 30 headings triaged on 2026-12-26

One reader read the 30 headings that had no row on `main` (`3787abe478`); nothing was built or run for it. All of them stand: 9
CLOSE, 5 PLANNED, two of them in part, and 16 ACCEPT. No question for the owner came of them. Of the three that were to come
first because they name something real that Quader refuses, H-4871 gets a package, H-4986 is shown by the connection test, and
H-4973 stays as Q-GEMS-60 decided it: no real gem is known to be refused.

| Heading | Verdict | What follows |
|---|---|---|
| [H-4871](../../security/malware-scanning.md#h-4871--a-large-pytorch-archive-that-holds-more-than-torchsave-writes-stays-unscannable) | CLOSE | GAP-90 narrowed it with chain 35; its other two parts stay |
| H-4969 | CLOSE | closed by GAP-91 with chain 57 ([Q-VULN-32400](../../spec/vulnerability-scanning.md#q-vuln-32400--a-changed-claim-asks-the-evaluations-key-rule-which-advisories-name-the-claimed-packages)) |
| H-4988 | CLOSE | closed by GAP-92a with chain 53 ([Q-ARCH-56650](../../spec/architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)) |
| [H-5007](../../spec/architecture.md#h-5007--an-attribute-that-a-pax-record-sets-is-not-judged) | NARROW | narrowed by GAP-92b with chain 53 ([Q-ARCH-48930](../../spec/architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)); its new title says what stays |
| [H-5033](../../security/nuget-publish.md#h-5033--a-package-whose-own-assembly-names-another-packages-symbol-key-answers-it-first) | NARROW | narrowed by GAP-93 with chain 53; its new title says what stays |
| H-5010 | CLOSE | closed by GAP-94 with chain 52 |
| [H-4955](../../spec/formats/conda.md#h-4955--a-member-quader-does-not-check-can-keep-pixi-from-a-package) | CLOSE | GAP-95 |
| [H-5015](../../spec/formats/conda.md#h-5015--classic-indexes-past-a-replicas-bounds-are-read-again) | CLOSE | its first part by GAP-96 with chain 60 (Q-CONDA-28100); its text says what stays |
| [H-5025](../../security/file-links.md#h-5025--a-file-or-a-repository-may-have-any-number-of-links) | NARROW | the list by GAP-97 with chain 53; the missing bound is accepted and is its new title |
| [H-4815](../../security/api-edge.md#h-4815--a-process-without-client-endpoints-has-no-memory-guard) | PLANNED | SRF-MEM-2 |
| [H-4886](../../security/bastion.md#h-4886--the-bastion-tokens-of-several-registrations-add-up-in-a-replicas-work-memory) | PLANNED | SRF-CATSLOW-1 narrowed it with chain 49; what its new title says stays |
| [H-4983](../../security/connected-accounts.md#h-4983--a-link-in-a-text-a-publisher-wrote-starts-a-connect-from-quaders-own-page) | PLANNED | SRF-READMEAUTH-1 |
| [H-4986](../../spec/formats/rpm.md#h-4986--a-repository-whose-metadata-name-another-server-is-not-served) | PLANNED in part | SRF-RPMSTAGE-1 shows it in the connection test; the rest is accepted |
| [H-4805](../../spec/architecture.md#h-4805--no-check-finds-a-write-that-hands-the-database-foreign-text-as-it-came) | PLANNED in part | SRF-TEXT-3; the rest is accepted |
| [H-4776](../../security/malware-scanning.md#h-4776--a-burst-of-files-that-need-much-memory-holds-up-the-checks-behind-them), [H-4852](../../security/image-scanning.md#h-4852--a-runtime-that-reads-a-layer-by-a-second-description-or-with-another-reader-runs-what-the-scan-did-not-read), [H-4973](../../spec/formats/rubygems.md#h-4973--a-gem-whose-name-ends-in-a-version-and-a-platform-is-neither-stored-nor-proxied), [H-4981](../../security/command-line-login.md#h-4981--an-approval-given-while-the-approvers-credentials-are-withdrawn-still-mints-its-token), [H-5002](../../spec/formats/rpm.md#h-5002--a-form-of-primary-stored-while-no-snapshot-held-it-is-served-as-stored), [H-5017](../../spec/formats/huggingface.md#h-5017--a-small-shard-can-make-a-replica-write-a-file-of-the-largest-size), [H-5027](../../security/search.md#h-5027--a-long-path-glob-still-costs-up-to-ninety-times-a-usual-one), [H-5035](../../security/data-and-secret-flow.md#h-5035--the-helm-push-plugin-and-four-charts-of-the-dev-profile-are-fetched-without-a-digest-of-the-repositorys-own), [H-5037](../../spec/ci-federation.md#h-5037--an-issuer-created-again-has-forgotten-the-id-tokens-it-exchanged), [H-5045](../../security/repository-model.md#h-5045--a-name-first-published-at-the-bound-of-the-automatic-claims-is-not-claimed), [H-5047](../../security/agent.md#h-5047--what-a-turn-holds-in-memory-is-bounded-and-not-charged-to-the-replicas-memory-guard), [H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated), [H-5052](../../security/api-edge.md#h-5052--a-replay-does-not-ask-again-what-the-operation-asked-inside-its-change), [H-5060](../../spec/formats/ansible.md#h-5060--an-import-task-read-through-a-virtual-repository-asks-no-read-on-the-deployment-target), [H-5064](../../security/audit.md#h-5064--a-download-that-leaves-out-the-first-byte-or-is-cut-writes-no-download-event), [H-5065](../../security/remote-curation.md#h-5065--a-file-whose-name-does-not-carry-its-version-still-tells-a-reader-who-may-not-fill-whether-it-is-stored) | ACCEPT | they stay, each as a limit its page or a decision gives the reason for |

The nine CLOSE headings make eight packages, [GAP-90 to GAP-97](#f--from-the-triage-of-2026-12-26), in this order; all but
GAP-95 have landed. Their sizes are the reader's estimates, that of GAP-90 its decision's. None adds a leg, a set or a cost that
grows with the number of formats.

## Triage

Six read-only triagers read one group of pages each at `05ce724f4` and decided every heading: STALE (the code already closes it),
CLOSE (it needs code), PLANNED (an open package of another plan closes it), ACCEPT (a limit worth keeping), DORMANT (it cannot
happen today; the trigger is named), DUP (another heading names the same mechanism) or OWNER (only the owner can decide it). Every
STALE row and every CLOSE row of class security or data carries the `file:line` that shows it [V]. Every file's header says that
all its headings were read [V]. The counts below are after the consolidation; each file's corrected rows say so in their evidence.

| Group | Pages | Headings | Triage file, after the consolidation |
|---|---|---|---|
| G1 | Access edges: the bastion, CI federation, Terraform, delegated administration, SCIM | 222 | [G1.md](gaps-triage/G1.md): 172 ACCEPT, 30 CLOSE, 10 DORMANT, 8 DUP, 2 STALE; H-385 narrowed instead of deleted |
| G2 | Supply chain: malware and vulnerability scanning, signatures, curation | 205 | [G2.md](gaps-triage/G2.md): 165 ACCEPT, 24 CLOSE, 6 DORMANT, 7 DUP, 2 STALE, 1 PLANNED; H-1178 closes with G3's H-67 |
| G3 | Platform core: data, secrets, storage, transport, identity, authorization | 201 | [G3.md](gaps-triage/G3.md): 144 ACCEPT, 22 CLOSE, 24 DORMANT, 6 DUP, 3 STALE, 2 OWNER; H-67 DORMANT → CLOSE, H-567 ACCEPT → STALE |
| G4 | Platform features and surfaces: API and UI, endpoints, downloads, links, uploads, search, usage, the agent, repositories and proxy, operations, HA | 260 | [G4.md](gaps-triage/G4.md): 199 ACCEPT, 35 CLOSE, 24 DORMANT, 1 DUP, 1 STALE; H-4010 ACCEPT → STALE |
| G5 | Formats built before 2026-12-17 (Ansible, Debian, generic, Go, Helm, Hugging Face, Maven, npm, NuGet, OCI, Ollama, pub, PyPI, Terraform registry) and their security pages | 285 | [G5.md](gaps-triage/G5.md): 223 ACCEPT, 35 CLOSE, 10 DORMANT, 10 DUP, 7 OWNER; H-4475 OWNER → ACCEPT (the owner's Option B) |
| G6 | Formats of 2026-12-17 onward (Alpine, Cargo, Composer, Conan, Conda, CRAN, Hex, RPM, RubyGems, editor extensions) | 237 | [G6.md](gaps-triage/G6.md): 142 ACCEPT, 69 CLOSE, 16 DORMANT, 4 DUP, 2 STALE, 4 PLANNED; H-4459 OWNER → PLANNED (HEX-6); read while CRAN, the editor extensions and Hex are still being built |
| **All** | | **1,410** | 1,045 ACCEPT, 215 CLOSE, 90 DORMANT, 36 DUP, 10 STALE, 9 OWNER, 5 PLANNED |

**How the groups were reconciled.** Where two groups read one mechanism differently, the reading the code supports holds [V unless
marked]:

- **H-67 (G3, DORMANT) and H-1178 (G2, CLOSE)** are the same TLS handshake without a revocation list
  (`internal/httpserver/tls.go`; `client_ca_file` in `internal/config/endpoints.go:83-98`). G2 reads it as live once a client CA
  is configured, G3 as dormant by default; a configurable switch an operator sets is live by the rule every group applied, so
  both were CLOSE, in one package, GAP-39, which landed with chain 33: H-1178 is closed and H-67 narrowed.
- **H-385 (G1, CLOSE)** would have been deleted; its own row keeps two cases with the revalidation period, and a person's
  removal is journaled but yields no feed entry (`internal/bastionmain/feed.go:94`). GAP-8 narrowed it with chain 51; H-1380
  (G1) and H-2484 (G3), its duplicates, joined it with GAP-82 (chain 52).
- **H-4459 (G6, OWNER)** rested on "their pipelines publish with a Quader token today". The generic exchange R-CI-007
  (`docs/spec/ci-federation.md`, `internal/ci/exchange.go`) already trades a pipeline's OIDC token for a short-lived Quader token
  for every format, and npm's own exchange R-NPM-022 is built; what is open is a client's own exchange. Decided below, no question.
- **Duplicates across groups** (15 of the 36) go into the other group's heading, whose verdict holds: H-4033 (G6) is H-569's
  case (G3), and GAP-1a closed both (chain 55); H-2484 (G3) joins H-385 (G1); H-4049 (G6) is Helm's H-3303 (G5), H-4435 (G6) the
  platform's H-311 (G2), H-4164 (G2) Alpine's H-4025 (G6); H-585, H-606, H-629 and H-3203 (G5) were the journal's H-553 (G3) and
  ended with chain 82; [the count](#read-against-main-on-2026-12-25) names every pair GAP-82 joined with chain 52. Within G5,
  H-3204 (Ollama) was H-644's case; both ended with chain 79; H-4448 (G6) stays with VSX-11 of its own plan.
- **H-555 (G3, DUP)** is a duplicate only in its part (1), which is H-46; its parts (2) and (3) stay as an accepted limit. It is
  narrowed, not deleted.
- **No heading was left undecided.** The OWNER rows the brief of 2026-12-21 settled are written as decided: H-4475 (the owner's
  Option B) and H-4480 (Option A, DL-WHY-8); the rest are the parked items of the one question.

The six files proposed 82 candidate packages of about 161 builder-days [I]. This plan keeps their substance and cuts them again
so that each is one to three builder-days, owns its files, and comes in the order below.

## Decided by the development agent

Decided by the owner's rules, without a question to him; each can be revised by the development agent if the code shows otherwise.

| Question | Decision | Why |
|---|---|---|
| Which accepted limits stay under their heading, and which move into the normative text? | Every accepted limit on a security page stays. On a spec page, one of class security, data, availability or test stays; one of class ux, correctness, ops or doc becomes a sentence of the requirement it limits or of the page's `## Deferred`, and its heading goes (217 headings, GAP-83 to GAP-89, landed with the chains 52 to 54). The parked items and H-4475 stay as they are. | The spec's rule puts "security-relevant gaps that stay open" under `What this does not cover` (`docs/spec/README.md:463-468` [V]): a decided behaviour that carries no risk is a requirement's sentence. A security page lists every open gap of its mechanism (`docs/security/README.md:21-27` [V]). The parked items are "kept with a line in the docs" by the owner's choice (open.md); H-4475 stays by his Option B. |
| Trusted publishing beyond npm (G6's question on H-4459 and H-4448) | A client's own OIDC exchange is built over `internal/ci` as npm's R-NPM-022 is: Mix's in HEX-6, ovsx's in VSX-11; every other format's pipeline uses the generic exchange R-CI-007. H-4459 becomes PLANNED (HEX-6); H-4448 stays with VSX-11. The development agent puts this into the briefs of HEX-6 and VSX-11. | The triager's own recommendation (b). Its premise was narrower than the code: R-CI-007 already gives every pipeline a short-lived token (`internal/ci/exchange.go` [V]), so no long-lived token is forced on any format, and what is open is only a client's own endpoint. A decision at one format holds for every format ([rules.md](../rules.md#5--decisions-and-the-owners-answers)). |
| H-67 (G3, dormant) and H-1178 (G2, live): one verdict | Both CLOSE in GAP-39, landed with chain 33: one CRL file beside each client CA bundle, read and reloaded with it, a listed serial refused in the handshake. | The same handshake and the same missing check (`internal/httpserver/tls.go` [V]); live once an operator sets a client CA, which every group counts as live. |
| What a restore's replay does with a setting tightened after the snapshot (H-569) and an upstream key removed after it (H-4033) | A tightened setting disables the repository for an administrator's review; a removed upstream key is re-applied, for every format, by Debian's pattern (GAP-1a, landed with chain 55). | Disabling for review is what the replay already does where a re-application could widen (`internal/repository/narrowed.go:26-49` [V]); a key list is exact and only narrows, so Debian already re-applies it (`internal/repository/journal_replay.go:955-964` [V]). |
| Where the Bastion's mandatory signing key (H-1318) and the dev store's identities (G3-P5) go | H-1318 joined GAP-4, and stays open by the decision of 2026-12-26; the dev store's identities were a package of their own (GAP-38, landed with chain 45). | H-1318 is the same key in the same values file as H-460, which GAP-4a closed (`deploy/helm/quader-bastion/values.yaml:183-187` [V]); the dev store touches other files, so it can run beside it. |
| Is H-385 closed by feeding the automatic block? | No: narrowed (GAP-8, landed with chain 51); H-1380 and H-2484 joined it with GAP-82 (chain 52). | A person's removal is journaled but yields no feed entry (`internal/bastionmain/feed.go:94` [V]); an upstream removal and a member removal stay with the revalidation period, as G1's row says. |
| H-93: the default of the local administrator's sign-in | The binary's default of `auth.break_glass.enabled` becomes `false`, and `true` without `password_file` refuses the start; Q-AUTH-33 is revised in the same change (GAP-9, landed with chain 44; Q-AUTH-20120). | Q-AUTH-33 is a decision of the development agent (`docs/spec/identity-and-authentication.md`), not the owner's; the chart already renders `false` without its Secret (`deploy/helm/quader/values.yaml:812` [V]); R-AUTH-014 as written and "simple by default" agree. |
| Do the other searches get the ladder (H-2613) and an edit-distance rung (H-2614)? | Yes, CLOSE in GAP-67; H-2616 (eight similar words) stays accepted, since GAP-85 as a sentence of Q-API-500. H-2613 is closed by its part a, landed with chain 40; H-2614 by its part b, landed with chain 43. | The owner's bar of 2026-12-06 ("die best mögliche Suche") holds for every search (G4's rows); the edit-distance rung is measured once at 1,000,000 files before it lands, as a measurement and not a test. |
| H-2060, H-4010 and H-567: keep or delete? | Delete (GAP-81, landed with chain 52). | H-2060: the code redacts (`internal/observability/redact.go:108-116` [V]); what its text keeps is about the owner's installation, not the product. H-4010: a one-time step of an update, and the pre-alpha rule builds no migration path. H-567: tested once at the cheapest tier, as CLAUDE.md asks; G3's own row says the heading can go. |
| Do H-2927 (a follower waits without a byte) and H-2928 (a range waits for the whole) go together? | H-2927 CLOSE ([GAP-47](#gap-47--followers-stream)); H-2928 was to stay accepted. Changed with SRF-RANGEWAIT-1 (chain 38): on the replica that fetches, a further client and a request for a part both read the arriving file. Both headings are narrowed, and what is left of both is GAP-47's rest. | The last 64 KiB of a file leave only after its checks, to a part as to the whole (Q-REPO-13410), so what R-REPO-078 forbids stays forbidden for the end of the file. |
| Is a conda package's archive walked to its end (GAP-22b, H-4051)? | No. H-4051 stays an accepted limit with a title that names both file forms, and Q-CONDA-26 stands ([Q-CONDA-12060](../../spec/formats/conda.md#q-conda-12060--the-content-of-a-conda-package-beside-info-stays-unread)). SRF-READERDEADLINE-1 was built instead, landed with chain 50: a read ends when its time is up and says so. | The whole walk decodes the whole file inside the request; the largest real packages would be refused, and a remote's client would wait. A `.conda`'s pkg member stays unopened either way. The largest packages of two public channels begin with `info/` [measured 2026-12-27]. |
| CRAN, the editor extensions and Hex are still being built: whose are their gaps? | A gap that an open package of their plan closes stays PLANNED there (H-4518 VSX-7, H-4519 VSX-6, H-4533 HEX-8, H-4459 HEX-6). The packages here that touch those formats wait for the named packages (GAP-35, GAP-36, GAP-62 and GAP-57, landed since, [GAP-54](#gap-54--kept-rendering-cran-gems), GAP-55); their accepted limits moved last (GAP-89, landed with chain 54). | Two plans that change the same files at once conflict at landing; their plans' packages were cut first (the brief of 2026-12-21). |
| Where the fuzzing of the formats' readers runs (H-4154 and the like gaps of RPM, Conda and the editor extensions) | One job of the existing nightly workflow (`performance.yml`, scheduled `17 2 * * *` [V]) with a fixed total budget, rotating over every format's `Fuzz*` targets (GAP-65, landed with chain 45; Q-ARCH-33440). | A format adds a constant and no leg (CLAUDE.md "Tests stay runnable"); a fixed budget costs the same with 25 formats. |
| How a duplicate goes | The duplicate heading goes, a sentence only it held joins the heading it duplicates, and every link is pointed there (GAP-82, landed with chain 52). H-555 is narrowed instead: its part (1) is H-46, its parts (2) and (3) stay. | One mechanism, one heading with one number, linked from where it is needed ([docs/security/README.md](../../security/README.md)). |

## Packages

**Order.** Data and security first (A), then correctness and availability (B), then CI and tests (C), then screens (D), then the
documentation packages and the deletions of stale headings (E). Inside a tier: what is live before what is dormant, what another
package depends on before it, and the cheaper of two equal packages first. The builder-days are the triagers' sizes summed and
rounded [I]. CRAN's, the editor extensions' and Hex's gaps that a package of their own plan closes stay with that plan (PLANNED);
the packages here that touch those formats wait for the packages of those plans named in their "Depends on".

**Tests.** Each section names the tier, the run time and the data of its tests and the seconds each CI leg gains, by the rule
"Tests stay runnable" of [CLAUDE.md](../../../CLAUDE.md#tests-stay-runnable). No package adds a set or a leg; a format's case runs in
its own set. All times are estimates [I] until the package has run them.

| ID | Name | Gaps | Days [I] | Depends on | Not at once with |
|---|---|---|---|---|---|
| **A** | **Data and security** | | | | |
| [GAP-20](#gap-20--shadowing-asks-upstream) | SHADOWING-ASKS-UPSTREAM | H-4110 (H-4036 and H-4123 narrowed by GAP-20a) | 1 | — | — |
| **B** | **Correctness and availability** | | | | |
| [GAP-43](#gap-43--bastion-small) | BASTION-SMALL | H-2544, H-2276 (H-2275 narrowed by GAP-43a) | 1.5 | — | — |
| [GAP-47](#gap-47--followers-stream) | FOLLOWERS-STREAM | the rest of H-2927 and H-2928 | 2 | — | — |
| [GAP-53](#gap-53--kept-filtered-rendering) | KEPT-FILTERED-RENDERING | narrows H-4044, H-4113, H-4130 | 3 | — | — |
| [GAP-54](#gap-54--kept-rendering-cran-gems) | KEPT-RENDERING-CRAN-GEMS | H-4537, H-4238 | 3 | GAP-53a, landed, and SRF-READINGWAITER-1 | — |
| [GAP-60](#gap-60--conda-copy-and-specs) | CONDA-COPY-AND-SPECS | H-4040, H-4102, H-4150, H-4151 | 3 | — | — |
| **C** | **CI and tests** | | | | |
| [GAP-64](#gap-64--proofs-and-measurements) | PROOFS-AND-MEASUREMENTS | H-791, H-3923, H-2497, H-2264 | 2 | — | — |
| **D** | **Screens** | | | | |
| [GAP-79](#gap-79--preset-headers) | PRESET-HEADERS | H-4048 (H-4225 closed by GAP-79a) | 0.5 | the owner's answer | — |
| [GAP-80](#gap-80--render-and-lint-checks) | RENDER-AND-LINT-CHECKS | H-4143, H-4144 | 1 | — | — |
| **F** | **From the triage of 2026-12-26** | | | | |
| [GAP-95](#gap-95--conda-record-content) | CONDA-RECORD-CONTENT | narrows H-4955 | 0.5 | GAP-60b | — |

### A · Data and security

<details><summary>1 package left, 1 builder-day [I], of 41 in GAP-1 to GAP-41</summary>

#### GAP-20 · SHADOWING-ASKS-UPSTREAM

The shadowing check asks the upstream where a remote stored nothing yet.

- **Closes:** [H-4036](../../spec/formats/alpine.md#h-4036--the-shadowing-check-asks-the-upstream-for-the-uploads-own-directory-alone), [H-4110](../../spec/formats/conda.md#h-4110--a-remote-that-has-read-no-index-of-a-subdir-does-not-stop-a-first-publish-of-a-name-it-serves), [H-4123](../../spec/formats/cargo.md#h-4123--a-crate-name-of-mixed-spellings-is-not-found-at-a-registry-without-the-crate-lookup).
- **Change:** Where a remote member stored no index for the publish's directory (apk) or subdir (conda), the check fetches it through the remote. Cargo's check asks the registry's lookup of the crate when its index files answer `404`.
- **First step, answered on 2026-12-28:** crates.io's API lookup folds `-` and `_` and the case, and names the crate as it is written there; its sparse index answers the other spelling with `404`.
- **Landed, GAP-20a** (Q-APK-53340, Q-CARGO-28420, ADR-940), with chain 59: Alpine's and Cargo's part. Where a remote stored no index of an Alpine upload's directory, the check has it fetched, verified and stored, and its rows decide; a crate's name with two or more separators is asked of the registry's lookup too. Neither reads a remembered `404`.
- **Built, GAP-20b:** Conda's part (H-4110); a follow-up that is decided next lands with it. Conda implements `NameIndexes` for the index files of the upload's subdirectory, and its `ServesName` answers "not known" where none of them is stored and the remote is online; the formats' host does the rest (ADR-940).
- **Files:** `internal/formats/conda/shadow.go`; spec `formats/conda.md`.
- **Tests:** integration `condavirtual`: one case against its stub, about 1 s, a few hundred bytes.
- **What CI gains:** integration +1 s.
- **Builder-days [I]:** 1. **Depends on:** —.
- **From:** G6 · P-SHADOW.

</details>

### B · Correctness and availability

<details><summary>5 packages left, 12.5 builder-days [I], of 21 in GAP-42 to GAP-62</summary>

#### GAP-43 · BASTION-SMALL

Three small Bastion and limits fixes.

- **Closes:** [H-2544](../../security/bastion.md#h-2544--through-a-virtual-repository-an-official-image-of-docker-hub-typed-short-names-two-packages), [H-2276](../../spec/bastion.md#h-2276--a-dotnet-restore-of-more-than-1000-packages-from-one-address-meets-the-edges-defaults). **Narrows:** [H-2275](../../spec/bastion.md#h-2275--the-ratelimit-field-of-the-write-and-endpoint-classes-names-more-than-a-nuget-or-galaxy-clients-longest-wait).
- **Cut on 2026-12-28:** GAP-43a is the two changes of the code (H-2544, H-2275), GAP-43b the measurement (H-2276).
- **Landed, the first change of GAP-43a** (R-LIM-020), with chain 60: the `t` of the download limits' RateLimit members, a block's included, is at most the longest wait the path's format declares, as `Retry-After` is. The fields of an upload and of an endpoint's class are left (SRF-RATELIMITCLASSES-1).
- **Built, the second change of GAP-43a** (H-2544): it lands together with SRF-SPELLEDMEMBER-1 of [the fix run](security-fixes-plan.md#the-queue), which is built too, and its follow-up SRF-SPELLEDGUARD-1, which is in work. SRF-SPELLEDMEMBER-1 reads a rule on the virtual repository, for each member, in that member's own names. A [question for the owner](../open.md#4--waiting-for-the-owner) belongs to it and holds nothing back.
- **Left, GAP-43b:** the measurement, on a quiet host.
- **Change, as planned:** A virtual OCI repository decides an official image's short name as the one package `library/<name>` when a member is a Docker Hub remote (Q-OCI-279). The limits' writer caps the RateLimit `t` at the format's `Retry-After` cap. One measurement, run once on a quiet host and written into the page: a signed-in `dotnet restore` of 1,000 packages through a Bastion behind its edge; the default rises if it passes 2,500 a second.
- **Files:** `internal/formats/oci/` (the virtual's decision), `internal/bastionmain/shape.go`, `internal/limits/httplimit/httplimit.go`, `deploy/helm/quader-bastion/values.yaml`; spec `bastion.md`, `formats/oci.md`; `docs/developer/bastion.md`.
- **Tests:** unit (ms) each; the measurement is no test (about 10 minutes once; it counts as a builder while it loads the host).
- **What CI gains:** `make test` under 1 s.
- **Builder-days [I]:** 1.5. **Depends on:** —.
- **From:** G1 · BAS-SMALL.

#### GAP-47 · FOLLOWERS-STREAM

What is left of the waits for a file that another client is fetching.

- **Narrows** (the heading stays with its rest): [H-2927](../../spec/repositories-and-proxy.md#h-2927--a-client-waits-without-a-byte-for-an-artifact-another-client-is-fetching-or-any-fetch-is-committing), [H-2928](../../spec/repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact).
- **Landed with SRF-RANGEWAIT-1** (chain 38; Q-REPO-13400, Q-REPO-13410, Q-REPO-13420): on the replica that fetches a file, a request for a part of it and every further client read it as it arrives. Its last 64 KiB leave only once it is checked and stored.
- **Landed with SRF-RANGESTAGED-1 and SRF-WINDOWSHARE-1** (chain 61; Q-REPO-77140, Q-REPO-77150): a file above 16 MiB that no check of its format reads is read from a window of the replica's disk while it arrives, by requests for a part of it and by further clients. The setting is `proxy.staged_fills.read_window`.
- **What is left, as a row of [the fix run](security-fixes-plan.md):** a request that reaches another replica still waits up to 120 seconds and then fetches the file again (SRF-RANGEOTHERREPLICA-1, in work).
- **Decided by the deciding agent on 2026-12-28:** both rows, SRF-RANGESTAGED-1 first. Neither closes a heading: GAP-47 has landed once SRF-RANGEOTHERREPLICA-1 has narrowed the two further.
- **Changed:** H-2928, which this plan left as an accepted limit, is narrowed with H-2927, since a part is held to the same end of the file as the whole.
- **Files:** `internal/proxy/` (`arriving.go`, the flights), `internal/blob/` (`arrival.go`, `spool.go`); spec `repositories-and-proxy.md`, `storage.md`.
- **Tests:** unit with a slow stub (ms, KiB); one case in the area `proxy` for two replicas (about 1 s).
- **What CI gains:** `make test` under 1 s; integration +1 s.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-10.

#### GAP-53 · KEPT-FILTERED-RENDERING

A caller's filtered rendering is kept and shared by callers of one read set.

- **Narrows:** [H-4044](../../spec/formats/conda.md#h-4044--a-caller-whose-read-depends-on-the-name-gets-a-large-classic-index-filtered-per-request), [H-4113](../../spec/formats/conda.md#h-4113--a-caller-whose-read-depends-on-the-name-gets-the-shard-index-rendered-per-request), [H-4130](../../spec/formats/conda.md#h-4130--a-caller-who-may-not-read-every-member-of-a-virtual-gets-its-classic-index-merged-per-request).
- **Change:** The rendition cache takes a key of the caller's read set (the grant set's fingerprint) beside the source's digest, so name-scoped callers share a rendering; conda's classic index, shard index and per-request merge use it.
- **Decided by the deciding agent on 2026-12-28:** the package uses the rendition cache that exists (`cache.rendition_bytes`), and the formats' contract gets a method that hands out a fingerprint of what a caller may read. The filter that renders is the evaluation of the same rows, so equal fingerprints are equal filters, and the `ETag` is the same on every replica. Where no such rows can be stated, for a CI identity or an exposure rule with a version range, the index is filtered per request as today. So the three headings get narrower and none closes. Two parts: GAP-53a, the contract, a remote's shard index and its classic index; and after it GAP-53b, a virtual's, which also mends that a changed claim does not move the validator of a virtual's merge per request.
- **Landed, GAP-53a** (Q-CONDA-36150, Q-ARCH-80570, ADR-944) with SRF-READSETVALIDATOR-1 (Q-ARCH-88660, Q-CONDA-44240), with chain 61: a remote's shard index and its classic index. It narrows H-4044 and H-4113.
- **Left, GAP-53b:** a virtual repository's index (H-4130), after SRF-READINGWAITER-1 and SRF-ROWSNESTEDGATE-1 of [the fix run](security-fixes-plan.md#the-queue).
- **Files:** the rendition cache of the formats' host, `internal/formats/conda/filter.go`, `handlers_built.go`, `virtual.go`; spec `formats/conda.md`, `architecture.md`.
- **Tests:** unit: two callers of one read set hit one rendering (0.2 s); integration `condaremote`: a name-scoped caller twice (about 1 s, a stub channel of a few names).
- **What CI gains:** `make test` +0.2 s; integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** — (SRF-FORMATCACHE-1 landed with chain 60).
- **From:** G6 · P-RENDER-1.

#### GAP-54 · KEPT-RENDERING-CRAN-GEMS

CRAN and RubyGems serve the kept filtered rendering with its ETag.

- **Closes:** [H-4537](../../spec/formats/cran.md#h-4537--a-caller-whose-read-depends-on-the-name-renders-each-list), [H-4238](../../spec/formats/rubygems.md#h-4238--a-caller-with-hidden-names-fetches-the-whole-versions-on-every-run).
- **Change:** CRAN's filtered index and `archive.rds`, and RubyGems' `versions`, come from GAP-53's cache with their ETag, so `304` and Bundler's `Range` work for a name-scoped caller.
- **Files:** `internal/formats/cran/filter.go`, `render.go`, `internal/formats/rubygems/handlers_remote.go`, `handlers_built.go`; spec `formats/cran.md`, `formats/rubygems.md`.
- **Tests:** integration `cranlocal`, `rubygemsremote`: a name-scoped caller asks twice (about 1 s each).
- **What CI gains:** integration +2 s.
- **Builder-days [I]:** 3. **Depends on:** GAP-53a, which landed with chain 61, and SRF-READINGWAITER-1 of [the fix run](security-fixes-plan.md#the-queue).
- **From:** G6 · P-RENDER-2.

#### GAP-60 · CONDA-COPY-AND-SPECS

Conda's reserved key, copy, match specs and facts.

- **Closes:** [H-4040](../../spec/formats/conda.md#h-4040--a-project-with-the-key-t-cannot-carry-a-channel-conda-reads), [H-4102](../../spec/formats/conda.md#h-4102--a-copy-or-a-move-into-a-conda-repository-is-refused), [H-4150](../../spec/formats/conda.md#h-4150--a-match-spec-with-parentheses-or-a-pattern-is-read-as-unknown), [H-4151](../../spec/formats/conda.md#h-4151--the-facts-of-aboutjson-are-those-of-the-last-file-that-had-any).
- **Change:** The project key `t` is reserved. A copy into a channel reads the file before the commit and writes its record. The match spec reads parentheses and an inner `*`. A version's facts are recomputed on a removal and a restore.
- **Files:** the project key rules, `internal/formats/conda/copy.go`, `version`, `hooks.go`; spec `formats/conda.md`, `api-and-ui.md` (the reserved keys).
- **Tests:** unit: conda's own match-spec cases as a table, the facts (0.3 s); integration `condalocal`: a copy between channels (about 1 s).
- **What CI gains:** `make test` +0.3 s; integration +1 s.
- **Builder-days [I]:** 3. **Depends on:** —.
- **From:** G6 · P-CONDA.

</details>

### C · CI and tests

<details><summary>1 package left, 2 builder-days [I], of 3 in GAP-63 to GAP-65</summary>

#### GAP-64 · PROOFS-AND-MEASUREMENTS

Proofs of an alert and of Podman's mirror, and two measurements written down.

- **Closes:** [H-791](../../spec/ha-and-helm.md#h-791--the-sentinel-alert-is-tested-as-a-rule-not-as-an-alert-of-a-running-installation), [H-3923](../../spec/endpoints.md#h-3923--a-pull-through-mirror-with-a-path-is-shown-by-its-requests-not-by-containerd-podman-or-cri-o), [H-2497](../../security/status-badges.md#h-2497--what-githubs-image-proxy-does-with-the-answer-is-not-known-here), [H-2264](../../spec/usage-and-limits.md#h-2264--the-upstream-cost-of-an-act-was-counted-at-the-test-stubs-not-at-the-public-registries).
- **Change:** `TestAlerts_R_OPS_046_ValkeyOutage` waits for `QuaderValkeySentinelsDegraded` firing. One case in the OCI set: Podman pulls through a path mirror. One measurement each, run once on a quiet host and written into the pages: GitHub's image proxy against a badge, and each format's first act against its public registry.
- **Files:** `test/e2e` sets `alerts` and OCI; security `status-badges.md`; spec `usage-and-limits.md`, `operations-and-observability.md`.
- **Tests:** nightly `alerts`: +1 to 2 minutes; the OCI leg: about +20 s (one small image, Podman does it differently); the measurements are no tests.
- **What CI gains:** OCI e2e leg +20 s; nightly +2 minutes; no other format's leg.
- **Builder-days [I]:** 2. **Depends on:** —.
- **From:** G4 · G4-13.

</details>

### D · Screens

<details><summary>2 packages left, 1.5 builder-days [I], of 15 in GAP-66 to GAP-80</summary>

#### GAP-79 · PRESET-HEADERS

A preset sends what its upstream asks (Packagist's contact, Anaconda's terms header).

- **Closes:** H-4225 (closed by GAP-79a with chain 60), [H-4048](../../spec/formats/conda.md#h-4048--anacondas-acceptance-header-does-not-reach-anaconda-through-a-remote).
- **Change:** `upstream/packagist` sends a contact from an installation setting. A remote of `repo.anaconda.com` made from the preset whose terms were accepted (Q-CONDA-13) sends `Anaconda-ToS-Accept`.
- **First step, answered on 2026-12-28:** Anaconda's channel does not refuse a request without the header today. A whole file and other channels were not asked.
- **Decided by the deciding agent on 2026-12-28:** two parts. GAP-79a: one contact address of the installation, which an administrator sets under **Settings** › **General** and which is empty by default, goes with the requests to the own hosts of a registry whose preset says that it asks every client for one, today Packagist's, and to no other host. It closes H-4225. GAP-79b, Anaconda's header, is the owner's choice ([open.md](../open.md#4--waiting-for-the-owner)).
- **Landed, GAP-79a** (R-REPO-11280, Q-REPO-77070, ADR-943), with chain 60: Packagist's part, as decided. It opens H-5190, since the address is not confirmed.
- **Left, GAP-79b:** Anaconda's header, if the owner wants it.
- **Files:** the presets of `internal/formats/conda`; spec `formats/conda.md`.
- **Tests:** unit: the request's headers (0.2 s).
- **What CI gains:** `make test` +0.2 s.
- **Builder-days [I]:** 0.5. **Depends on:** the owner's answer.
- **From:** G6 · P-PRESET-HEADERS.

#### GAP-80 · RENDER-AND-LINT-CHECKS

A render check for the space after a list, and an i18n lint for a label after a colon.

- **Closes:** [H-4143](../../spec/api-and-ui.md#h-4143--an-action-against-the-box-above-it-is-found-by-no-check), [H-4144](../../spec/api-and-ui.md#h-4144--a-label-and-its-count-in-a-template-are-kept-by-hand).
- **Change:** A render check that an action or box after a list or card keeps the paragraph space. The i18n lint fails a template label whose interpolation follows a colon and a plain space.
- **Files:** the render checks, the i18n lint; spec `api-and-ui.md`.
- **Tests:** unit of each check on fixtures (ms).
- **What CI gains:** `make test` under 1 s; the layout legs run the new check.
- **Builder-days [I]:** 1. **Depends on:** — (the screens of GAP-69 and GAP-70, which pass first, landed with chains 55 and 56).
- **From:** G4 · G4-16.

</details>

### E · Documentation and stale headings

All nine packages, GAP-81 to GAP-89, have landed: three with each of the chains 52, 53 and 54.

### F · From the triage of 2026-12-26

What was read and decided stands [above](#the-30-headings-triaged-on-2026-12-26). Days and sizes are estimates [I].

<details><summary>1 package left, half a builder-day [I], of 7 in GAP-91 to GAP-97</summary>

#### GAP-95 · CONDA-RECORD-CONTENT

The members of a conda record that the heading names are checked by their content too.

- **Narrows:** [H-4955](../../spec/formats/conda.md#h-4955--a-member-quader-does-not-check-can-keep-pixi-from-a-package).
- **Change, size S:** Each check is held against the public indexes first, so that it refuses nothing real. The heading is narrowed to its rest.
- **Order:** after GAP-60b.
- **Tests:** unit, milliseconds.
- **Builder-days [I]:** 0.5. **Depends on:** GAP-60b.

</details>

### G · Pulled by the owner on 2026-12-26

His answers stand in [decisions.md](../decisions.md#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked). All three have landed: GAP-98 with chain 36, GAP-99 with chain 37 and GAP-100 with chain 50.

## Dormant triggers

The 90 dormant gaps stay as they are written. Each turns live when its trigger happens; the change that makes it happen reads this
table and either closes the gap in the same change or marks the heading live. Triggers are the triagers' [I] unless the row says
[V].

<details><summary>90 dormant gaps and their triggers</summary>

| Gap | Page | Trigger: what makes it live |
|---|---|---|
| [H-2309](../../security/bastion.md#h-2309--the-strip-knows-the-members-the-main-installation-writes-today) | `security/bastion.md` | a new member naming an internal identity in a package, version or signatures answer; not happened: unit and integration tests scan for the fixtures' principals and hosts [I] |
| [H-2315](../../security/bastion.md#h-2315--a-replica-holds-the-catalogues-map-of-paths-and-its-index-in-memory) | `security/bastion.md` | a public catalogue of about 100,000 versions (about 200 MB); no installation has one [I] |
| [H-2317](../../security/bastion.md#h-2317--a-catalogue-above-its-share-is-kept-and-the-cache-may-pass-its-size) | `security/bastion.md` | more than about 290,000 public versions at the 4 GiB default; alert `QuaderBastionCatalogueOverBound` [I] |
| [H-2325](../../security/bastion.md#h-2325--the-web-interface-shares-its-origin-with-the-package-api) | `security/bastion.md` | author HTML that runs on the page (H-2327's three layers failing); a host of its own needs several base URLs per Bastion (deferred) |
| [H-2327](../../security/bastion.md#h-2327--authors-html-is-shown-on-the-bastions-origin) | `security/bastion.md` | a flaw in the server allowlist, Angular's sanitizer and Trusted Types together; the salt re-renders on any renderer change (R-BAS-124) |
| [H-2335](../../security/bastion.md#h-2335--the-readme-in-a-pages-text-is-the-catalogues-stored-html-inserted-as-it-was-rendered) | `security/bastion.md` | a flaw in the main installation's allowlist plus a way past the page's CSP and Trusted Types |
| [H-468](../../spec/bastion.md#h-468--the-download-budget-is-per-registration-so-many-registrations-at-their-budget-still-fill-the-audit-buffer) | `spec/bastion.md` | many registrations reporting at their budget together; not happened (no installation has several) [I] |
| [H-1383](../../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21) | `spec/bastion.md` | a route that decides another package after its status line and that no fixture exercises; every format passes check 21 [I] |
| [H-411](../../security/ci-federation.md#h-411--an-issuer-administrator-can-probe-addresses-that-the-egress-policy-allows) | `security/ci-federation.md` | an `allow_cidrs` entry over an internal range; not set by default [I]. Same class as H-282 and H-3924 (egress.md, other group) |
| [H-2885](../../spec/ci-federation.md#h-2885--github-may-send-fork-pull-requests-of-a-private-repository-a-token) | `spec/ci-federation.md` | a repository owner turns on GitHub's setting for fork pull requests and a mapping matches `pull_request`; not observed [I] |
| [H-3087](../../security/malware-scanning.md#h-3087--a-subclass-of-joblibs-array-wrapper-makes-joblib-read-bytes-the-walk-reads-as-opcodes) | `security/malware-scanning.md` | a library that subclasses `NumpyArrayWrapper`; none is known [I] |
| [H-1141](../../spec/malware-scanning.md#h-1141--a-version-clamd-refuses-at-a-malware-scanners-start-keeps-that-pod-unready) | `spec/malware-scanning.md` | a set `clamd` refuses at load; none seen outside the tests. If it happens, the fix is S: the loader reports a refusal at start as the job does [I: from the gap's text and the decision or plan it names, read in docs/] |
| [H-1163](../../security/clamav-definitions.md#h-1163--quader-checks-the-legacy-signature-and-not-the-detached-one) | `security/clamav-definitions.md` | ClamAV publishing without the legacy signature, or an MD5 second preimage; then CLOSE M (verify `.cvd.sign`) |
| [H-816](../../security/image-scanning.md#h-816--a-narrowed-read-grant-does-not-reach-an-images-findings) | `security/image-scanning.md` | exposure rules for OCI, still deferred (Q-OCI-23 (a)); fails closed until then |
| [H-1233](../../security/artifact-signatures.md#h-1233--a-timestamp-of-a-sigstore-bundle-or-a-notation-signature-whose-authority-names-its-signer-by-its-key-is-not-read) | `security/artifact-signatures.md` | a timestamp authority answering with `SignerInfo` version 3 and a signing tool that does not parse it; the tools share the readers [I] |
| [H-2034](../../spec/remote-curation.md#h-2034--a-dispatch-without-the-remote-engine-does-not-see-that-a-repository-is-offline) | `spec/remote-curation.md` | a role that claims the queue `dispatch` without the engine; only a worker and `all` claim it (wire_remote_downloads.go:345-347 [V]) |
| [H-70](../../security/data-and-secret-flow.md#h-70--the-standard-output-log-carries-every-record-in-full) | `security/data-and-secret-flow.md` | a new log attribute with unclipped client data or a value no scrubber pattern matches. requestlog clips UA/path/host today [I] |
| [H-530](../../security/data-and-secret-flow.md#h-530--the-mirror-status-shows-the-engines-failure-text-as-stored) | `security/data-and-secret-flow.md` | an engine message built from an upstream's answer with a secret the scrubber does not know. Engine builds messages from hosts (R-REPO-056) [I] |
| [H-1961](../../security/data-and-secret-flow.md#h-1961--a-credential-in-a-query-parameter-of-another-name-is-shown) | `security/data-and-secret-flow.md` | a UI call that authenticates by its query. None found: no `token=`/`access_token` query in `web/src/app/api` (grep) [V] |
| [H-2000](../../security/data-and-secret-flow.md#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown) | `security/data-and-secret-flow.md` | an upstream or proxy reflecting `Authorization` cut, re-encoded or derived. None known [I] |
| [H-2061](../../security/data-and-secret-flow.md#h-2061--a-credential-in-a-relative-address-under-a-name-off-the-list-is-shown-in-free-text) | `security/data-and-secret-flow.md` | an error text naming an upstream's address relative to its host with a credential in its query [I] |
| [H-2062](../../security/data-and-secret-flow.md#h-2062--an-address-an-upstream-named-and-quader-asked-first-keeps-the-values-of-quaders-own-parameter-names) | `security/data-and-secret-flow.md` | an upstream signing addresses under `name`/`q`/`scope`. None of the formats' upstreams known to [I] |
| [H-2063](../../security/data-and-secret-flow.md#h-2063--a-problems-detail-that-an-upstreams-text-went-into-is-scrubbed-where-it-is-composed-not-where-it-is-written) | `security/data-and-secret-flow.md` | a new detail built from `err.Error()` after a redirect [I] |
| [H-2064](../../security/data-and-secret-flow.md#h-2064--the-address-of-a-file-an-upstreams-document-named-is-kept-whole-for-its-fetch) | `security/data-and-secret-flow.md` | a private registry signing tarball addresses in its documents; the stored document holds the same address anyway [I] |
| [H-3730](../../security/data-and-secret-flow.md#h-3730--a-dependencys-profiling-label-stands-in-a-crashs-traceback-on-standard-error) | `security/data-and-secret-flow.md` | a dependency labelling a goroutine with handed data, plus a panic in it. Not happened: no `pprof.Do`/`SetGoroutineLabels` outside the archtest fixture (`internal/archtest/pproflabels.go:16`, grep of `internal`/`cmd`) [V] |
| [H-1255](../../security/object-store-connections.md#h-1255--a-store-that-applies-a-delete-after-acknowledging-it-is-not-proven-harmless-to-a-later-write) | `security/object-store-connections.md` | a store seen to apply a queued delete to an object written after the acknowledgement; self-heals via fall-over and reconciliation [I] |
| [H-1260](../../security/object-store-connections.md#h-1260--a-store-that-applies-an-overwrite-late-can-hide-a-second-installations-marker) | `security/object-store-connections.md` | two installations on one bucket/prefix whose first starts overlap within seconds on an eventually consistent store [I] |
| [H-2437](../../security/object-store-connections.md#h-2437--a-year-of-the-history-is-read-in-the-worst-case-from-tens-of-thousands-of-rows) | `security/object-store-connections.md` | months of constant failures; bounded at 100 intervals per connection, replica and day [I] |
| [H-1307](../../security/stored-content-keys.md#h-1307--a-leaked-storage-key-is-answered-by-a-refill-that-takes-as-long-as-the-data) | `security/stored-content-keys.md` | a storage key leaks [I] |
| [H-1310](../../security/stored-content-keys.md#h-1310--a-database-restored-to-a-point-before-a-generation-was-drawn-cannot-read-that-generations-objects-without-the-export) | `security/stored-content-keys.md` | a generation drawn after the last backup and a restore before it; the command reminds to export [I] |
| [H-1373](../../security/stored-content-keys.md#h-1373--the-check-of-the-backups-sees-only-the-newest-listing-of-the-configured-target) | `security/stored-content-keys.md` | an operator moved the backup target or keeps backups made by other means, then destroys keys [I] |
| [H-1301](../../security/stored-content-format.md#h-1301--a-holder-of-a-storage-key-can-write-objects-that-authenticate) | `security/stored-content-format.md` | a storage key leaks; whole reads still refuse at the digest [I] |
| [H-1302](../../security/stored-content-format.md#h-1302--the-commitment-binds-a-record-to-one-data-key-not-a-body-to-one-record) | `security/stored-content-format.md` | a body read under more than one record (keys per project, decision 3) [I] |
| [H-568](../../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill) | `spec/backup-and-restore.md` | the first stable release; before it a changed migration needs a new database (Q-ARCH-340) [I] |
| [H-3170](../../spec/storage.md#h-3170--a-hugging-face-file-in-git-above-one-part-is-refused-when-the-part-size-is-lowered) | `spec/storage.md` | `storage.uploads.part_size` set between 5 and 10 MiB (default 16 MiB). Cheap close if it fires: hash `blob <size>\0`+content in the staging pass [I] |
| [H-102](../../security/permissions.md#h-102--a-caller-that-decides-several-coordinates-without-begin-can-straddle-an-index-swap) | `security/permissions.md` | new code calling `Decide` more than once per request; today's callers begin one index (`internal/api/edge/access.go`, `internal/formathost/state.go`) [I] |
| [H-686](../../security/permissions.md#h-686--a-removal-refused-for-a-file-its-route-does-not-name-tells-that-the-file-exists) | `security/permissions.md` | a format storing more files under a version's folder (R-NUGET-021's symbols); reveals existence, never content [I] |
| [H-2475](../../security/permissions.md#h-2475--a-user-declared-before-anyone-signed-in-is-bound-to-whoever-signs-in-first-with-that-username) | `security/permissions.md` | a declaration of a user who has not signed in, at a provider whose users choose their username claim; the same trust as H-2881 [I] |
| [H-3010](../../spec/authorization.md#h-3010--a-narrowed-choice-is-bound-by-the-project-of-the-path) | `spec/authorization.md` | a provisioning operation that takes a second project in its body. Cheap guard if wanted: a spec-driven unit test over `openapi.yaml` that fails on such an operation [I] |
| [H-881](../../security/visibility.md#h-881--anyone-can-make-a-public-remote-repository-fetch-from-its-upstream) | `security/visibility.md` | a `public` remote with `cacheFillAction: read`; the write warns `public_populates_remote` [I] |
| [H-3936](../../security/agent.md#h-3936--a-secret-under-a-name-that-says-nothing-in-the-free-content-of-an-answer) | `security/agent.md` | one of the 23 free objects of a JSON GET carries a secret under a neutral name; none known (count of 2026-12-16 in the gap); stored secrets read back as `{"set": true}` [I] |
| [H-115](../../security/api-edge.md#h-115--nothing-detects-an-operation-that-returns-a-secret-other-than-a-quader-token-without-declaring-it) | `security/api-edge.md` | an operation that returns a generated password or key behind `Idempotency-Key`; none today (gap text) [I]; a closing check would join the answer stage's `x-quader-secret` mark to `Outcome.SecretID` |
| [H-809](../../security/api-edge.md#h-809--a-background-writer-that-does-not-mark-itself-is-not-refused-in-the-read-only-mode) | `security/api-edge.md` | a background task that deletes or rewrites content without `Mutating` (`internal/jobs/kinds.go:72-75`); 16 of the specs set it, the others were not read [I]. Settle by reading each `TaskSpec` without it |
| [H-3623](../../security/api-edge.md#h-3623--a-handler-cut-off-by-its-bound-runs-on-outside-the-in-flight-limit-and-the-memory-guard) | `security/api-edge.md` | a `/api/v1/` handler that computes ≥ 30 s without a context check; none known (gap text) [I]; settle by a grep of CPU-bound handlers |
| [H-3624](../../security/api-edge.md#h-3624--a-secret-under-a-neutral-name-is-compressed-with-its-answer) | `security/api-edge.md` | a secret under a neutral name, H-3936's mechanism, as its title says since GAP-81; a property whose name says secret and carries no mark already fails `TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked` [V] |
| [H-166](../../security/endpoints-and-exposure.md#h-166--a-job-that-acts-on-behalf-of-a-request-decides-without-the-requests-endpoint) | `security/endpoints-and-exposure.md` | a job that serves a request's content later without the endpoint in its subject; the one such job (item delete) carries it (gap text, `authz.JobSubject`) [I] |
| [H-295](../../security/endpoints-and-exposure.md#h-295--a-version-list-no-kit-fixture-names-is-filtered-only-where-its-handler-calls-the-filter) | `security/endpoints-and-exposure.md` | a document route added without a fixture entry; every narrowing format's lists are in a fixture (gap text, LO-98 landed) [I] |
| [H-529](../../security/mirror.md#h-529--the-message-of-a-failed-attempt-is-reduced-for-urls-only) | `security/mirror.md` | a format or host that puts an upstream's body or a header into an error text; none known (gap text) [I] |
| [H-303](../../security/repository-model.md#h-303--a-format-setting-is-stored-and-returned-as-given-so-a-formats-schema-must-not-hold-a-secret) | `security/repository-model.md` | an unmarked credential in a `settings.schema.json`; of the 13 schemas only ansible's (a token endpoint URL, a client ID) and npm's (an audit registry address) name such words, none holds a secret (grep) [V] |
| [H-329](../../security/repository-model.md#h-329--a-format-that-reads-a-member-without-rqmember-skips-the-per-member-read-check) | `security/repository-model.md` | a format that reads a member's content in one of its twenty loops over `rq.Repo.Members()` without the member read check (`rq.Member` does not authorize, `internal/formats/route.go:619-631` [V]); only pypi's loop was read, and it decides per path [V]. Settle by reading each loop |
| [H-877](../../spec/api-and-ui.md#h-877--the-oci-logo-rests-on-a-non-commercial-use-under-the-linux-foundations-terms) | `spec/api-and-ui.md` | Quader sold or run as a paid service, or a request of the Linux Foundation (gap text; the leftover sweep's P5 for H-3336) [V] |
| [H-878](../../spec/api-and-ui.md#h-878--the-owner-and-the-terms-of-the-nuget-mark-are-not-published) | `spec/api-and-ui.md` | a holder stating the logo needs a licence; then Quader's own icon (gap text) [I] |
| [H-1860](../../spec/api-and-ui.md#h-1860--a-heading-narrower-than-20-letters-and-a-heading-of-a-screen-outside-the-german-pass-are-held-by-no-check) | `spec/api-and-ui.md` | a heading in a column under 250 px; none in the survey of 2026-11-25 (gap text) [I] |
| [H-1965](../../spec/api-and-ui.md#h-1965--the-rule-of-a-kept-failure-reads-text-not-types) | `spec/api-and-ui.md` | a screen that brings a failure to its notice another way; none on 2026-11-25 (gap text) [I] |
| [H-2005](../../spec/api-and-ui.md#h-2005--the-command-menus-of-nuget-ansible-galaxy-and-generic-files-are-not-pictured) | `spec/api-and-ui.md` | a command of a third form or a panel taller than a phone's window (gap text) [I] |
| [H-2050](../../spec/api-and-ui.md#h-2050--a-busy-button-without-a-flag-takes-its-act-from-the-apps-calls) | `spec/api-and-ui.md` | an act that writes on a timer after a button's press; no screen does (gap text) [I] |
| [H-2052](../../spec/api-and-ui.md#h-2052--the-first-paints-sentence-is-outside-the-translation-files) | `spec/api-and-ui.md` | a third language; English and German only [I] |
| [H-2391](../../spec/api-and-ui.md#h-2391--a-screens-first-load-is-measured-only-where-a-walk-holds-it) | `spec/api-and-ui.md` | a screen that puts its page-size load deeper than two hosts; none of the 41 does (gap text) [I] |
| [H-3336](../../spec/api-and-ui.md#h-3336--the-helm-logo-rests-on-the-linux-foundations-terms-alone) | `spec/api-and-ui.md` | Quader sold or a paid service, or a request of the LF or CNCF (leftover-plan.md P5) [V] |
| [H-4189](../../spec/api-and-ui.md#h-4189--why-a-call-a-walk-routes-went-unanswered-and-reached-the-server-is-not-known) | `spec/api-and-ui.md` | the next occurrence, which since Q-UI-2381 fails its screen at once with `egress_denied`; no registry is reached either way (gap text) [I] |
| [H-1470](../../spec/architecture.md#h-1470--a-stack-of-the-in-process-harness-carries-what-the-templates-migration-wrote-with-the-time-of-its-run) | `spec/architecture.md` | a test that asserts a seeded row's age or compares built-in profile ids across stacks; none known (gap text) [I] |
| [H-1891](../../spec/architecture.md#h-1891--the-ui-development-profiles-malware-scanner-is-proven-on-docker-desktop-for-macos-only) | `spec/architecture.md` | a developer running the profile on Linux; nobody does (gap text) [I] |
| [H-3703](../../spec/architecture.md#h-3703--a-version-bump-of-an-amd64-only-image-takes-its-index-when-renovate-cannot-read-the-current-digest) | `spec/architecture.md` | a registry that fails Renovate's read of the current digest; both pins are amd64 manifests (checked 2026-12-15, gap text) [I] |
| [H-42](../../spec/operations-and-observability.md#h-42--secret-masking-in-the-delivery-log-matches-known-encodings-only) | `spec/operations-and-observability.md` | webhooks built; the outbox waits for them (`internal/audit/events_proxy.go:13-17`) [V] |
| [H-842](../../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service) | `spec/formats/ansible.md` | a remote pointed at Automation Hub; not happened: waits on the owner's Red Hat offline token (open.md §4) |
| [H-846](../../spec/formats/ansible.md#h-846--the-size-of-a-full-mirror-of-the-public-galaxy-is-not-measured) | `spec/formats/ansible.md` | an operator configures an unbounded mirror; a measurement, run once when it is wanted |
| [H-850](../../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself) | `spec/formats/ansible.md` | a realm that limits sessions, unknown until H-842's run with the owner's token (open.md §4) |
| [H-858](../../spec/formats/ansible.md#h-858--the-role-archive-limit-is-one-value-per-process) | `spec/formats/ansible.md` | replicas of different limits in one process (tests only) |
| [H-3517](../../spec/formats/huggingface.md#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs) | `spec/formats/huggingface.md` | an hf_xet release that checks Xet hashes on download; xet-core 1.8.2 checks lengths only [V-code, on the page]; Q-HF-67 (b) is the answer; whether a newer release checks was not read [I] |
| [H-3414](../../spec/formats/maven.md#h-3414--a-sigstore-bundle-beside-a-file-is-not-verified) | `spec/formats/maven.md` | Maven Central or Maven's tools adopting Sigstore bundles; whether Central serves them today was not read [I]; the generic format's verifier (R-GENERIC-023) is the part to reuse |
| [H-2891](../../spec/formats/nuget.md#h-2891--a-reader-fix-does-not-reach-a-remotes-cached-nuget-packages) | `spec/formats/nuget.md` | a release that changes a cached package's facts while an installation is in use |
| [H-4201](../../spec/formats/nuget.md#h-4201--a-module-or-a-chocolatey-package-of-a-local-repository-can-show-a-nugetorg-advisory) | `spec/formats/nuget.md` | a module ID equal to a nuget.org ID with an OSV advisory; no data source separates them |
| [H-645](../../spec/formats/oci.md#h-645--a-list-with-more-than-10000-consecutive-tags-or-names-the-caller-may-not-read-is-refused) | `spec/formats/oci.md` | a grant that hides 10,000 consecutive tags of one name or catalog names |
| [H-3740](../../spec/formats/oci.md#h-3740--a-foreign-layer-the-manifests-row-does-not-record-is-not-seen-when-the-manifest-is-served) | `spec/formats/oci.md` | data stored before R-OCI-056 or restored from an older backup; pre-alpha, no installation is in use |
| [H-4030](../../spec/formats/alpine.md#h-4030--an-index-signed-by-another-key-kind-than-rsa-or-ecdsa-p-256-is-not-verified) | `spec/formats/alpine.md` | an upstream that signs `Packages.adb` with another curve or Ed25519; none known (Alpine RSA, OpenWrt P-256) [I] |
| [H-4213](../../spec/formats/composer.md#h-4213--one-credential-per-remote-githubs-api-limit-cannot-be-raised-apart) | `spec/formats/composer.md` | GitHub counting archive redirects against the anonymous limit; not observed (page's V-live: `x-ratelimit-used: 0`) |
| [H-4220](../../spec/formats/composer.md#h-4220--a-dist-other-than-zip-or-tar-is-left-out) | `spec/formats/composer.md` | an entry of type `gzip`, `xz`, `phar`, `rar` or `7z`; none seen (page's V-live) |
| [H-4284](../../spec/formats/composer.md#h-4284--an-archive-the-screen-cannot-read-and-whose-composerjson-names-no-version-cannot-be-uploaded-on-the-screen) | `spec/formats/composer.md` | a zip the browser cannot read whose `composer.json` names no version; `composer archive` writes neither (page) |
| [H-4400](../../spec/formats/conan.md#h-4400--a-remote-whose-search-answers-404-shadows-nothing) | `spec/formats/conan.md` | a Conan server used as a remote that serves no search; ConanCenter serves it (page's V-live 2026-12-20) |
| [H-4047](../../spec/formats/conda.md#h-4047--sigstore-attestations-of-conda-files-are-neither-kept-nor-served) | `spec/formats/conda.md` | conda-forge publishing attestations; none published (page's V-live) |
| [H-4103](../../spec/formats/conda.md#h-4103--a-channel-whose-classic-index-names-a-base_url-is-not-served-to-a-client-without-shards) | `spec/formats/conda.md` | a channel used through a remote that writes `base_url` (CEP-15); none of the presets does [I] |
| [H-4411](../../spec/formats/cran.md#h-4411--a-remote-of-a-service-that-chooses-its-bytes-by-the-clients-agent-stores-what-quader-is-sent) | `spec/formats/cran.md` | a remote of a service that picks Linux binaries by the agent (none of the presets) [I] |
| [H-4490](../../spec/formats/cran.md#h-4490--a-description-r-reads-with-a-repeated-field-or-an-unusual-field-name-is-refused) | `spec/formats/cran.md` | such a file uploaded or listed upstream; `R CMD build` writes none [I] |
| [H-4491](../../spec/formats/cran.md#h-4491--a-dependency-on-a-revision-of-rs-sources-is-not-read) | `spec/formats/cran.md` | a package with `R (>= r<rev>)` arrives [I] |
| [H-4561](../../spec/formats/cran.md#h-4561--an-upstream-file-of-a-version-r-holds-equal-to-a-stored-one-is-refused) | `spec/formats/cran.md` | an upstream directory with `1.0-1` and `1.0.1` of one name [I] |
| [H-4564](../../spec/formats/cran.md#h-4564--a-dependency-field-r-refuses-names-no-dependency) | `spec/formats/cran.md` | a stored file whose dependency field the reader refuses (H-4491) [I] |
| [H-4463](../../spec/formats/hex.md#h-4463--quaders-files-carry-no-freshness) | `spec/formats/hex.md` | a path between client and Quader without TLS that replays older signed files [I] |
| [H-4522](../../spec/formats/hex.md#h-4522--a-metadataconfig-with-an-atom-the-client-does-not-know-is-taken) | `spec/formats/hex.md` | a hand-made tarball with another atom; Hex's writer writes `true`, `false`, `undefined` only (Q-HEX-41) [I] |
| [H-4532](../../spec/formats/hex.md#h-4532--a-registry-key-of-a-family-other-than-ecdsa-is-skipped) | `spec/formats/hex.md` | hex.pm adding a key of another family; every key is ECDSA P-384 (page's V-live 2026-12-21) |
| [H-4177](../../spec/formats/rpm.md#h-4177--a-record-of-rocky-linux-that-names-its-cves-in-related-only-carries-no-kev-or-epss-flag) | `spec/formats/rpm.md` | the catalog listing one of the 26 records' CVEs; none on 2026-12-18 (page's V) [I whether since] |

</details>

## Accepted limits

The 1,045 accepted limits are split by one rule, which the development agent decided under the owner's documentation rules
([its row](#decided-by-the-development-agent)):

| Where it goes | Count | Which |
|---|---|---|
| Stays a documented gap under its heading | 494 | every accepted limit on a security page: the page lists the open gaps of its mechanism ([docs/security/README.md](../../security/README.md)) |
| Stays a documented gap under its heading | 335 | an accepted limit on a spec page of class security, data, availability or test: a risk or a missing proof a reader must weigh; and the five that the owner's choices keep as they are (H-2200, H-2081, H-821, H-803 parked, H-4475 by his Option B) |
| Moves into the normative text; the heading goes | 216 | an accepted limit on a spec page of class ux, correctness, ops or doc: a decided behaviour, written as a sentence of the requirement it limits or into the page's `## Deferred` (37 spec pages have one [V]) |

The 216 went to seven documentation packages, one per area: GAP-83 (landed with chain 52), GAP-84, GAP-85 and GAP-86 (landed
with chain 53), GAP-87, GAP-88 and GAP-89 (landed with chain 54). No heading was kept for a risk a reader must weigh;
[the count](#read-against-main-on-2026-12-25) names each that moved.

## Questions for the owner

One is open since 2026-12-28, GAP-79b's ([open.md](../open.md#4--waiting-for-the-owner)). The one question the plan began with,
whether item 9 pulls any of the parked items, was answered whole on 2026-12-26, one item at a time
([decisions.md](../decisions.md#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked)). H-46 was built by the
security fixes, and H-746 landed with chain 71 after his word of 2026-12-21 ("Ja, H-746 reinnehmen, nach GAP-48 einplanen").

| Parked item | His answer | What follows |
|---|---|---|
| #126 H-2170, closed by GAP-98 | to be built: "Hinweis oben und Text in den Details, bitte bauen" | landed with chain 36 |
| #120 H-891, closed by GAP-99 | to be built, in option (b) | landed with chain 37 |
| #125 H-2120 and H-2141, closed by GAP-100 | to be built, against the recommendation | landed with chain 50 |
| #118 [H-2183](../../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files), #37 [H-35](../../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest), #31 [H-22](../../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes) | stay parked | the headings stay as they are |

These stay under "Parked, pulled only when he names one" in [open.md](../open.md), each for the reason given:

| Parked item | Gap | Cost if pulled [I] | Why it stays |
|---|---|---|---|
| #31 two-person rule | [H-22](../../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes) | L: pending changes approved by a second administrator | keep: an approval step in every permission change goes against "simple by default" |
| #33 spool encryption | [H-2](../../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader) | — | keep: the node's disk encryption covers it |
| #34 parser sandbox | [H-1](../../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation) | L [I] | keep: the `scanner` role already isolates image analysis, and R-ARCH-028 bounds memory, time and expansion |
| #47 to #50 signing keys and attestations | [H-1188](../../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database), [H-1215](../../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api), [H-1189](../../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim), [H-1192](../../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware) | L each [I] | keep: each is a policy beyond the default (a time witness, keys in hardware, Quader's receipt among a remote's referrers), and the Helm way already avoids H-1188 (its own text) |
| #101 the reference environment | [H-821](../../spec/architecture.md#h-821--most-targets-of-r-arch-027-are-not-measured-because-the-reference-environment-does-not-exist), [H-803](../../spec/ha-and-helm.md#h-803--the-sizing-profiles-are-not-measured) | money: a reference cluster | keep: it costs money only he can spend |
| #37 NuGet upstream digest | [H-35](../../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest) | L, one upstream request per miss | keep: every package of nuget.org carries its repository signature, which Quader verifies (R-SIG-029) and the signature gate enforces |
| #41 Java archives in the image scan | [H-810](../../security/image-scanning.md#h-810--java-archives-are-not-analysed) | — | keep: the default tool, Grype, reads them (`deploy/helm/quader/values.yaml:226-229` [V]); only a Trivy image lacks them |
| #110 OCI, Debian and generic documentation | [H-2081](../../spec/api-and-ui.md#h-2081--documentation-that-belongs-to-oci-debian-and-generic-files-is-not-shown-as-documentation) | M each kind [I] | keep: each kind of documentation needs a reader of its own and his decision whether it is regularly present (its own text) |
| #118 Galaxy import checks | [H-2183](../../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files) | M, and an SPDX list to keep current | keep: the checks refuse or warn about nothing a client needs |
| #127 Debian upstream descriptions | [H-2200](../../spec/remote-curation.md#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations) | M [I], with a schema change and the parse of `Translation-en` | keep: the tab already says these are shown once a version is stored (its own text) |

## Spot checks

57 rows read against the code at `05ce724f4` (the files named are unchanged on `306fe391d` unless the row says otherwise),
weighted to STALE and to CLOSE of class security and data, and every row the first ten packages rest on. Where a row disagreed, its
triage file is corrected and says so.

| Row | What was read | Where | Result |
|---|---|---|---|
| H-569 | the diff a repository update writes | `internal/repository/narrowed.go:26-49` | agreed; closed by GAP-1a with chain 55 [V] |
| H-4033 | the key part of the replay | `internal/repository/journal_replay.go:955-964` | agreed: Debian's alone; extended to every format by GAP-1a with chain 55 [V] |
| H-885 | the journaled visibility events | `internal/visibility/visibility.go:320-327` | agreed (also H-1002); both closed by GAP-1b with chain 56 [V] |
| H-2460 | the principal's replay | `internal/auth/principal/journal_replay.go:24` | agreed; closed by GAP-1b with chain 56 [V] |
| [H-50](../../spec/formats/nuget.md#h-50--a-restore-revives-nuget-versions-deleted-after-the-backups-snapshot-and-can-free-lost-version-numbers) | NuGet's replay | `internal/formatdata/nuget/journal_replay.go:16-20`, `:236-242` | agreed; narrowed with chain 80 [V] |
| H-630, closed by GAP-2 | the release record and the restore's fixup | `internal/meta/postgres/migrations/00062_deb_remote.sql:9-19`, `internal/backup/fixup/deb.go:17-20` | agreed [V] |
| H-644 (ended with chain 79) | OCI's replay | `internal/formatdata/oci/journal_replay.go:30` | agreed [V] |
| H-3204 (ended with chain 79) | Ollama's replay | `internal/formatdata/ollama/journal_replay.go:26-31` | agreed: it registers only the deletion [V] |
| [H-51](../../spec/formats/npm.md#h-51--a-restore-loses-the-npm-versions-newer-than-the-backup-and-the-acts-its-journal-does-not-hold) | npm's replay | `internal/formatdata/npm/journal_replay.go:27-33` | agreed; narrowed by GAP-3 with chain 45 [V] |
| H-460, closed by GAP-4a | the Bastion role's key rule and the chart | `internal/config/bastion_role.go:397-398`, `deploy/helm/quader-bastion/values.yaml:183-184` | agreed (also H-2316) [V] |
| H-451 (closed by GAP-4b with chain 60) | the xorb read and the cache's range read | `internal/bastion/engine/xet.go:185-196`, `internal/bastion/cache/store.go:370-373` | agreed on the mechanism; the heading's sentence on `OpenRange` is wrong for xorb reads, corrected by GAP-81 with chain 52 [V] |
| [H-428](../../spec/bastion.md#h-428--the-ops-listener-of-a-bastion-serves-its-metrics-without-authentication) | the role's validation | `internal/config/bastion_role.go:452-457` | agreed [V] |
| [H-1318](../../security/stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key) | the chart's key values | `deploy/helm/quader-bastion/values.yaml:186-187` | agreed; merged into GAP-4 [V] |
| [H-2576](../../spec/bastion.md#h-2576--a-bastion-reports-its-cache-hits-per-registration-and-content-not-per-replica-and-file) | the usage buffer | `internal/bastion/usage/usage.go:61` | agreed: held in memory only; narrowed by GAP-5 with chain 49 [V] |
| [H-2282](../../security/bastion.md#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word) | the usage report's shape | `internal/bastion/iface/usage.go:27-31` | agreed: it had no number; narrowed by GAP-5 with chain 49 to the Bastion's word [V] |
| H-2481, closed by GAP-7 | the forward's credential | `internal/bastion/engine/forward.go:321-327`, `internal/bastion/engine/credential.go:53` | agreed [V] |
| [H-2480](../../security/bastion.md#h-2480--a-stolen-bastion-token-counts-as-one-more-deployment-through-another-base-url-of-the-main-installation) | the main installation's contact | `internal/bastionmain/contact.go:110-128` | agreed [V] |
| H-445, closed by GAP-7 | the link's check and the feed | `internal/bastion/link/link.go:492-496`, `internal/bastionmain/feed.go:670` | agreed [V] |
| H-436, closed by GAP-7 | the identity and Bastion tables, the registration | `internal/meta/postgres/migrations/00007_identity.sql:139`, `00032_bastion.sql:22`, `internal/bastionmain/registrations.go:830` | agreed [V] |
| [H-385](../../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period) | the feed's events and what yields no entry | `internal/bastionmain/feed.go:64`, `:94`, `:265-266` | **corrected**: narrowed, not deleted (a person's removal yields no entry); G1.md says so [V] |
| H-1380, joined into H-385 by GAP-82 | as H-385 | `internal/bastionmain/feed.go:94` | **corrected** with H-385: went into its rest [V] |
| H-93, closed by GAP-9 | the binary default and the password file | `internal/config/login.go:396`, `internal/auth/oidc/breakglass.go:106-107` | agreed [V] |
| H-3593, closed by GAP-9 | the session's idle deadline | `internal/auth/session/store.go:288-300` | agreed [V] |
| H-2588, closed by GAP-9 | the security key's counter | `internal/auth/oidc/securitykey.go:136-138` | agreed [V] |
| H-2521, closed by GAP-9 | the removal of login providers at start | `internal/app/migrate_declared.go:60` | agreed [V] |
| H-328, closed by GAP-9 | the session branch of the stage and the throttle | `internal/auth/stage.go:649-655` (no count on `ErrInvalid`), `:541` (the throttle on tokens only) | agreed [V] |
| H-3742, closed by GAP-6 | the copy's charge and the job's caller | `internal/files/copy.go:446-450`, `:723`; `internal/api/v1/copy_api.go:88` | agreed: the job's caller carries no charge [V] |
| H-3003, closed by GAP-10 | the download grant | `internal/auth/downloadgrant/grant.go:208-215` | agreed [V] |
| H-2720, closed by SRF-LOGINNAMES-1 | npm's routes | `internal/formats/npm/routes.go:107-113` | agreed; where the `404` is answered is not traced (GAP-10's first step) [V] |
| H-78, closed by GAP-10 | the outbound policy | `internal/config/outbound.go:173-175`, `internal/outbound/policy.go:131-136` | agreed [V] |
| [H-1252](../../security/object-store-connections.md#h-1252--a-server-side-copy-or-an-adopted-object-counts-as-present-before-it-is-read) | the order of a ranged read | `internal/blob/connections.go:300-320` | agreed [V] |
| [H-2314](../../security/bastion.md#h-2314--a-narrowing-the-builder-renders-late-reaches-a-bastions-pages-at-the-next-poll) | the catalogue's record (STALE) | `internal/bastion/catalogue/catalogue.go:121-123` | agreed; narrowed by GAP-81 with chain 52 [V] |
| H-442, closed by GAP-81 | the read flow (STALE) | `internal/bastion/engine/readflow.go:257-266` | agreed: delete [V] |
| [H-1003](../../security/image-scanning.md#h-1003--with-trivy-the-analyser-is-the-publishers-build-with-the-flaws-of-its-day) | the scanner default (STALE) | `deploy/helm/quader/values.yaml:226-229` | agreed; narrowed to Trivy by GAP-81 with chain 52 [V] |
| [H-1194](../../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed) | npm's and PyPI's signature checks (STALE) | `internal/formats/npm/signatures.go:260-267`, `internal/formats/pypi/signatures.go:92-97` | agreed; narrowed by GAP-81 with chain 52 [V] |
| H-2060, closed by GAP-81 | the redaction (STALE) | `internal/observability/redact.go:108-116` | agreed: delete; its rest is about the owner's installation [V] |
| H-2800, closed by GAP-81 | the deletions' maintenance (STALE) | `internal/maintenance/deletions.go:48-56` | agreed: delete [V] |
| H-4011, closed by GAP-81 | RPM's index wiring (STALE) | `internal/app/wire_rpm_index.go:168-175` | agreed: delete [V] |
| H-4241, closed by GAP-81 | RubyGems' build (STALE) | `internal/formats/rubygems/build.go:37-48` | agreed: delete; the heading itself says closed [V] |
| H-4028, closed by GAP-15 | apk's decoder | `internal/formats/apk/adb/decode.go:28-32` | agreed [V] |
| [H-3231](../../spec/formats/generic.md#h-3231--a-generic-remote-can-serve-a-file-its-upstream-has-replaced) | the generic remote | `internal/formats/generic/remote.go:17-19` | agreed; narrowed by GAP-14 with chain 35 [V] |
| H-900, closed by GAP-13 | the Ansible remote's queries | `internal/meta/postgres/queries/ansible_remote.sql:88-99` | agreed [V] |
| [H-564](../../spec/ha-and-helm.md#h-564--the-base-backup-alerts-are-tested-as-rules-on-a-metric-of-the-backup-tool-and-nothing-shows-that-a-restore-works) | the platform backup | `internal/backup/platform/platform.go:28-34` | agreed; narrowed by GAP-11 and GAP-11b with chain 56, with a new title [V] |
| H-3761, closed by GAP-18b | Go's verification | `internal/formats/go/verify.go:130-145` | agreed [V] |
| H-3734, closed by GAP-17a | the Terraform git pack and `go.mod` | `internal/formats/terraform/git_pack.go:10`, `:109`; no `sha1cd` in `go.mod` then | agreed [V] |
| H-3575, closed by GAP-19 | NuGet's upstream vulnerability page | `internal/formats/nuget/vuln_upstream.go:313-316` | agreed [V] |
| H-811, closed by GAP-30 | OCI's manifest handler and serve check | `internal/formats/oci/handlers_manifest.go:188-192`; `internal/formats/oci/servecheck.go` had no refusal of a blocked image's files | agreed; a unit test proved it before the change [V] |
| H-2541, closed by GAP-24 | the malware unpacker | `internal/malware/unpack/unpack.go:185` | agreed [V] |
| [H-4123](../../spec/formats/cargo.md#h-4123--a-crate-name-of-mixed-spellings-is-not-found-at-a-registry-without-the-crate-lookup) | Cargo's catalogue | `internal/formats/cargo/catalogue.go:171-176` | agreed; narrowed by GAP-20a with chain 59 [V] |
| [H-1277](../../security/download-links.md#h-1277--a-links-bytes-are-checked-by-the-client-alone) | pub's e2e case | `test/e2e/pub_test.go:391` | agreed: the case exists; the heading's sentence was corrected by GAP-81 with chain 52 [V] |
| [H-67](../../security/transport-encryption.md#h-67--a-revoked-client-certificate-is-refused-only-from-a-list-the-operator-delivers) | the TLS handshake and the client CA setting | `internal/httpserver/tls.go`, `internal/config/endpoints.go:83-98` | **corrected**: DORMANT → CLOSE, with H-1178 (G3.md, G2.md say so) [V] |
| [H-4459](../../spec/formats/hex.md#h-4459--publishing-with-a-workload-identity-is-not-served) | the generic CI exchange | `docs/spec/ci-federation.md:14`, `internal/ci/exchange.go` | **corrected**: the premise; OWNER → PLANNED (HEX-6) [V] |
| H-567, closed by GAP-81 | G3's own row | — | **corrected**: ACCEPT → STALE [I] |
| H-4010, closed by GAP-81 | G4's own row | — | **corrected**: ACCEPT → STALE [I]; whether the owner's installation has its keys is not checked |
| [H-4475](../../spec/formats/nuget.md#h-4475--nugetorgs-terms-name-microsofts-own-offerings-for-microsofts-products-only) | the owner's answer of 2026-12-21 | — | **corrected**: OWNER → ACCEPT (his Option B) [V] |

## Changes since `05ce724f4`

`main` is at `306fe391d`, four commits later [V]:

| Commit | What | Effect on the headings |
|---|---|---|
| `1c0ad4649` | the plans of failed downloads and CRAN drop the packages that landing brought | none; CRAN's plan no longer lists CRAN-7 and CRAN-10 |
| `fa7f1a7dd` | the security review's report (SECURITY_REPORT.md) | none (a separate effort, [step 6](#continue-in-a-separate-session)) |
| `d89eecd3e` | the translation files follow the sources of the landed screens | none |
| `306fe391d` | a CRAN remote names an index or `archive.rds` past its bound as Quader's refusal | none added or removed; it changes the bounds GAP-55 waited for |

Chain 65 (DL-WHY-6, CRAN-9, CRAN-8), brought to `main` with this plan, changes two headings [V]: CRAN-8 withdrew
H-4413 (an R-universe remote needs its file host as an extra host: a remote follows a redirect to any host the egress rules admit,
[Q-CRAN-78](../../spec/formats/cran.md#q-cran-78--no-hint-names-a-file-host-a-remote-follows-a-redirect-to-any-host)), so its row is
deleted; CRAN-8 added
[H-4571](../../spec/formats/cran.md#h-4571--the-connection-test-fetches-one-package-file) (the connection test fetches one package
file, up to 64 MiB, into the upstream's traffic), triaged ACCEPT that stays: the test proves the file path once, and every file the
remote fetches is held to its sum at its first install (R-CRAN-017). The count stays 1,410.

Chain 66 (VSX-7, VSX-6, DL-WHY-8, SWITCH-1, SIG-WORDS), brought to `main` with the owner's word that every package is discussed
with him, changes nine headings [V]. Removed, their rows deleted: H-4480 (DL-WHY-8, the PLANNED row), H-4518 (VSX-7) and H-4519
(VSX-6), both PLANNED, and H-4540 (VSX-7 split the asset route: a version's documents and web resources are metadata, the
`.vsix` alone a download), which GAP-35 (landed with chain 40) no longer closed. Added, triaged here into
[G6.md](gaps-triage/G6.md) and [G2.md](gaps-triage/G2.md): H-4577 ACCEPT (a publisher blocked but for one extension is not in
the control manifest, which makes an editor remove all it names), H-4578 ACCEPT until VSX-9 or VSX-10 measures VS Code for the
Web (a web resource's first read fills the `.vsix` under the metadata limits), H-4579 ACCEPT (the release age counts from the
upstream's own timestamp), H-4580 PLANNED by VSX-8 (re-check a stored `no_key` signature when its key arrives), H-4583 PLANNED
by DL-WHY-9 (the tab **Upstream** names an internal upstream's host to every reader). The count is 1,411.

Chain 67 (CRAN-11, HEX-3, HEX-5, HEX-1) and chain 68 (CRAN-FIX, DL-WHY-9) change six headings [V]. Removed, its row deleted:
H-4583 (DL-WHY-9 withholds an internal upstream's host from a plain reader). Added, triaged into [G6.md](gaps-triage/G6.md) and
[G4.md](gaps-triage/G4.md): H-4590 PLANNED (CRAN's Current mark on a remote, a follow-up in CRAN's plan), H-4591 ACCEPT (an online
remote that cannot reach its upstream fails closed beside a first upload, R-REPO-048), H-4592 PLANNED by OFFLINE-NAMES (an offline
Debian or RPM remote with no stored index still refuses a first upload beside it), H-4600 PLANNED (HEX-11 decides whether an
exposure by requirement admits Mix's pre-releases), H-4601 PLANNED (HEX-8 measures hard links and devices in real tarballs before
the refusal is kept or eased). None of the six belongs to a GAP package. The count is 1,415.

Chain 69 (BLOB-WHY, BLOB-WHY-2, VSX-8, CRAN-12) changes three headings [V]. Retitled: H-4580, which VSX-8 narrowed to a key added
as a trust anchor later (a key document the remote stores re-queues its `no_key` signatures), now ACCEPT. Added, triaged into
[G6.md](gaps-triage/G6.md): H-4613 ACCEPT (renv sends a package's name and version to `crandb.r-pkg.org` on a restore of an archived
version, a private package's too; only the user's egress rules can stop a client's own request) and H-4614 ACCEPT (pak fetches
Bioconductor's system requirements from github.com). The count is 1,417.

Chain 70 (HEX-6, VSX-9, RED-67, SIG-ROOT-AGE, DL-PROGRESS) adds seven headings [V], triaged into [G6.md](gaps-triage/G6.md) and
[G4.md](gaps-triage/G4.md): H-4581 ACCEPT (a remote's extension shows its readme and icon once its `.vsix` is stored), H-4582 ACCEPT
(no list of the extensions that name one), H-4602 PLANNED by ANON-ROUTE (Mix's daily version check has no credential), H-4603
PLANNED after HEX-11 (Hex signs its registry documents at every read), H-4607 PLANNED (Open VSX's pre-release mark in the lists of
versions), H-4608 PLANNED by VSX-11 (an extension repository's own wiki level) and H-4619 PLANNED by LIST-JUMP (a stacked list
moves its opened details 200 ms after a measurement). The owner's words of the same day change two verdicts: H-3144 from ACCEPT to
PLANNED by FILL-RESUME, H-746 from OWNER to PLANNED by DEB-RESUME ([open.md](../open.md#1--next-in-this-order), item 8). None of the
nine belongs to a GAP package. The count is 1,424.

Chain 71 (VSX-10, GAP-48, DEB-RESUME, FILL-RESUME, WORKER-SLOTS) changes nine headings [V]. Removed, their rows deleted: H-2467,
H-726, H-742 (GAP-48), H-746 (DEB-RESUME) and H-3144 (FILL-RESUME). Added, triaged into [G6.md](gaps-triage/G6.md),
[G5.md](gaps-triage/G5.md) and [G3.md](gaps-triage/G3.md): H-4626 ACCEPT (code-server reads a private repository's control manifest
without its token; naming the blocked extensions to everybody would tell more), H-4630 ACCEPT (a Debian mirror that keeps only the
newest versions stores its first package after its last index), H-4632 ACCEPT (a client whose request continues a cut fill waits until
the file is whole; the fill goes on when it gives up) and H-4633 ACCEPT (an upstream without a length, a strong validator and a known
digest is fetched again from its first byte, since joined parts could mix two versions). The count is 1,423.

Chain 72 (VSX-11, VSX-12, HEX-7, HEX-8, HEX-9, HEX-11) changes thirteen headings [V]. Removed, their rows deleted: H-4608 (VSX-11: an
extension repository has a wiki level of its own), H-4533 (HEX-8 keeps the key lists) and H-4600 (HEX-11: a range is read as Mix reads
it). Added, triaged into [G6.md](gaps-triage/G6.md): H-4637, H-4638, H-4647, H-4648, H-4650, H-4657 and H-4658 ACCEPT, H-4640 PLANNED by
HEX-12, H-4644 and H-4645 PLANNED by HEX-REPLACE (the owner's answers of the same evening). H-4601 goes from PLANNED to
ACCEPT with HEX-8's measurement. None of them belongs to a GAP package. The count is 1,430.

Chain 73 (DOCS-WEBP, VSX-13, HEX-10, HEX-REPLACE, ANON-ROUTE, HEX-CACHE, OFFLINE-NAMES, LIST-JUMP, NUM-WHY) changes fourteen headings
[V]. Removed, their rows deleted: H-4590 and H-4619 (LIST-JUMP), H-4592 (OFFLINE-NAMES), H-4602 (ANON-ROUTE), H-4603 (HEX-CACHE) and
H-4644 (HEX-REPLACE, the owner's "Option C"). Retitled: H-4645, now the outage that HEX-REPLACE leaves, ACCEPT by the owner's answer.
Added: H-4661, H-4662, H-4669 and H-4675 ACCEPT and H-4660 PLANNED as a follow-up in [G6.md](gaps-triage/G6.md), H-4665 and H-4673
ACCEPT in [G4.md](gaps-triage/G4.md). None of them belongs to a GAP package. The count is 1,431.

Chain 74 (HEX-12, HEX-13, SIGN-PORT, VSX-TRUST, VSX-TOKENURL, FILL-TRUTH, PRE-MARK, SETTING-WORDS, CONAN-12, MIRROR-PRE, POLISH-1) changes
thirteen headings [V]. Removed, its row deleted: H-4607 (PRE-MARK). Retitled: H-4448 (VSX-TRUST served trusted publishing; the publish
checks are left, ACCEPT) and H-4640 (HEX-12 decided it, ACCEPT). Added: H-4679 and H-4680 ACCEPT in [G2.md](gaps-triage/G2.md), H-4671
and H-4672 PLANNED for WORDS-2 in [G4.md](gaps-triage/G4.md), H-4678, H-4684, H-4686, H-4687 and H-4695 ACCEPT and H-4685 OWNER in
[G6.md](gaps-triage/G6.md). H-4677 (VSX-TRUST) and H-4688 (PRE-MARK) came and went inside the chain. H-4660 keeps its heading, closed by
POLISH-1 but for a Bastion that hides repositories: its row is ACCEPT. None of them belongs to a GAP package. The count is 1,440.

Chain 75 (MAVEN-STREAM, CAT-PRE, CONAN-13, POLISH-2, VSX-CRED, TIDY-1, HEX-14, WORDS-2, RENDER-TOOLS, WORDS-3, TIDY-2, WORDS-4,
RENDER-FIX, RESTORE-KEYS, REPLAY-KINDS, POLISH-3) changes ten headings [V]. Removed, their rows deleted: H-4672 (WORDS-3) and H-4686
(HEX-14). Narrowed: H-4671 (WORDS-2, ACCEPT) and H-3800 (REPLAY-KINDS: the replay queues the reindex, a window is left, ACCEPT).
Added: H-4681 ACCEPT and H-4682 and H-4689 PLANNED for RENDER-CHECKS in [G4.md](gaps-triage/G4.md), H-4674 and H-4696 ACCEPT in
[G6.md](gaps-triage/G6.md), H-4698 ACCEPT in [G3.md](gaps-triage/G3.md). H-4697 (TIDY-2) came and went inside the chain. H-4685 is
ACCEPT on the owner's word of 2026-12-22. None of them belongs to a GAP package. The count is 1,444.

Chain 76 (ANSIBLE-TOMB, CODES-SYNC, STATUS-422) adds two headings [V]: H-4699 PLANNED for STATUS-RULES in [G4.md](gaps-triage/G4.md)
and H-4700 PLANNED for ANSIBLE-JOURNAL in [G5.md](gaps-triage/G5.md). Neither belongs to a GAP package. The count is 1,446.

Chain 77 (ANSIBLE-JOURNAL, JOURNAL-NPM, RENDER-CHECKS, STATUS-RULES, POLISH-4) changes eight headings [V]. Removed, their rows deleted:
H-4682 and H-4689 (RENDER-CHECKS) and H-4700 (ANSIBLE-JOURNAL). Narrowed: H-4699 (STATUS-RULES, ACCEPT). Added: H-4701 ACCEPT and H-4702
PLANNED for POLISH-5 in [G4.md](gaps-triage/G4.md), H-4704 and H-4705 PLANNED for JOURNAL-DEB and its successors in
[G3.md](gaps-triage/G3.md), H-4708 DUP of H-553 in [G5.md](gaps-triage/G5.md). None of them belongs to a GAP package; H-51 of GAP-3 lost its
part on moves to JOURNAL-NPM. The count is 1,448.

Chain 78 (JOURNAL-DEB, CLIENT-KEYS, POLISH-5, INDEX-WAIT, BASTION-MENU) changes four headings [V]. Added: H-4709 DUP of H-553 in
[G5.md](gaps-triage/G5.md), H-4711 ACCEPT and H-4716 PLANNED for INDEX-WAIT-2 in [G4.md](gaps-triage/G4.md). Retitled and narrowed: H-4702
(POLISH-5, six codes instead of nine, ACCEPT). H-4710 (JOURNAL-DEB) came and went inside the chain. None of them belongs to a GAP package.
The count is 1,451.

Chain 79 (JOURNAL-OCI, INDEX-WAIT-2, PG-INIT, POLISH-6, RESTORE-FULL, JOURNAL-OLLAMA) changes six headings [V]. Removed, their rows deleted:
H-644 and H-3204 of GAP-3, which keeps H-51 (JOURNAL-OCI, JOURNAL-OLLAMA), and H-4716 (INDEX-WAIT-2). Added: H-4714 and H-4723 DUP of H-553
and H-4722 PLANNED in [G5.md](gaps-triage/G5.md). H-4715 (JOURNAL-OCI) came and went inside the chain. The count is 1,451.

Chain 80 (JOURNAL-NUGET, POLISH-7, SHARED-LAYER, POLISH-8, SYMBOL-PUSH, FILL-TWICE) changes seven headings [V]. Removed, their rows deleted: H-4705
(JOURNAL-NUGET) and H-4722 (SHARED-LAYER). Added: H-4725 PLANNED for GAP-3 (NuGet's counterpart of H-51), H-4731 (Ollama's counterpart of
H-643), H-4732 and H-4735 in [G5.md](gaps-triage/G5.md). H-4726 (JOURNAL-NUGET) came and went inside the chain. Added too: H-4742
PLANNED for TAKEOVER, its row with the other gaps of repositories-and-proxy.md. The count is 1,454.

With chain 81 (2026-12-22): H-4747 (HELD-WAIT) ACCEPT in [G4.md](gaps-triage/G4.md); H-4742 and H-4735 are narrowed. H-4736
(TRASH-TWICE) and H-4743 (TAKEOVER) came and went inside the chain. The count is 1,455.

With chain 82 (2026-12-23): JOURNAL-SIGN (the owner's "B") ended H-585, H-606, H-629, H-1375, H-3203, H-4708, H-4709, H-4714 and H-4723
and narrowed H-553. Added, all ACCEPT: H-4749, H-4750 and H-4751 (JOURNAL-SIGN) in [G3.md](gaps-triage/G3.md), H-4740 (POLISH-9, which
narrowed H-4701) in [G4.md](gaps-triage/G4.md). Four of the ended ones were pairs of GAP-82 and left its table. The count is 1,450.

What the chains of the fix run changed since stands under [the count of 2026-12-25](#read-against-main-on-2026-12-25). Headings
otherwise added, removed or retitled: none [V]. The first package's builder takes the count again ([step
5](#continue-in-a-separate-session)).

## Stale plan state lines

The triagers found these plans' state lines behind `main`. They are not edited here; the development agent corrects them in a
change of their own.

| Plan | Its state line says | What `main` shows |
|---|---|---|
| [sbt-plan.md](sbt-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 36 (open.md's resume [V]) |
| [nuget2-plan.md](nuget2-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 35 (open.md's resume [V]) |
| [composer-plan.md](composer-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 36 (open.md's resume [V]) |
| [rubygems-plan.md](rubygems-plan.md) | (2026-12-18) specified, nothing built | built whole with chain 37 (open.md's resume [V]) |
| [formats-completion-plan.md](formats-completion-plan.md) | (2026-12-14) being built | every FC package landed (G4's notes) [I] |
| [leftover-plan.md](leftover-plan.md) | in work since 2026-12-15 | every LO package landed (G4's notes) [I]; LO-111 is live (H-3742 [V], closed since by GAP-6) |
| [cran-plan.md](cran-plan.md) | listed CRAN-7 and CRAN-10, which had landed | corrected on `main` by `1c0ad4649` [V] |

Beside these, [open.md](../open.md)'s "Global features kept for later" still lists npm trusted publishing, which is built (R-NPM-022);
open.md is not edited by this plan.
