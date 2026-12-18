# Open plans

Plans and screens whose work is not finished, moved from the development machine's untracked `.dev/` on 2026-12-08 so they travel
with the repository. Each file starts with its state. A finished plan leaves this directory in the change that finishes it; the
record of what was built is in the git history of the former `promt.md` and in the spec.

| File | What is open |
|---|---|
| [w42-plan.md](w42-plan.md) | Microsoft updates for isolated Windows Servers, parked until the owner's go |
| [decisions-queue.md](decisions-queue.md) | The decision queue of the class B gaps; its decided positions are built |
| [decisions-13-plus.md](decisions-13-plus.md) | The screen of positions #13 to #53: ten parked features |
| [decisions-54-plus.md](decisions-54-plus.md) | The screen of positions #54 to #131: eight parked features |
| [full-c-audit.md](full-c-audit.md) | FULL.md block C against `main` of 2026-12-06: the global features kept for later |
| [generic-plan.md](generic-plan.md) | FULL.md F1, the generic format's remote and virtual class: built whole on 2026-12-12; no package open |
| [pypi-plan.md](pypi-plan.md) | FULL.md F2, PyPI in the three classes, with PEP 740 attestations: built whole on 2026-12-13; no package open |
| [helm-plan.md](helm-plan.md) | FULL.md F3, Helm chart repositories in the three classes: built whole on 2026-12-12; no package open |
| [oci-plan.md](oci-plan.md) | FULL.md F4's rest and F5 (build caches, WebAssembly, exposure, a tag's earlier images, Helm charts as OCI artifacts): built; promotion (OC-P2, OC-8) waits for M8's copy and move (the owner, 2026-12-12) |
| [go-plan.md](go-plan.md) | FULL.md F6, Go modules in the three classes: built whole on 2026-12-13 (GO-1 to GO-11); the owner's question answered (a publish from CI, Q-GO-9) |
| [m8-plan.md](m8-plan.md) | FULL.md M7's trash can and M8's copy and move, with promotion (OCI's OC-P2 and OC-8, Maven's copy): planned on 2026-12-13, eighteen packages, 39 builder-days; no question for the owner |
| [formats-completion-plan.md](formats-completion-plan.md) | Every begun format built whole, Hugging Face's L3 included: planned on 2026-12-13, 40 packages, 76 builder-days; one question for the owner (Q-NPM-68) |
| [rest-plan.md](rest-plan.md) | The platform's, the operations' and the test machinery's open rest outside the formats and M8: planned on 2026-12-13, 25 packages, 50 builder-days; no question for the owner |
| [sweep-plan.md](sweep-plan.md) | The sweep of 2026-12-14: open features and bugs of the existing components, found by four read-only searchers; 22 packages, about 39 builder-days; the owner's three answers of 2026-12-14 |
| [leftover-plan.md](leftover-plan.md) | The leftover sweep of 2026-12-15: every point left, accepted or not run, checked against the code; about 75 packages LO-1 to LO-140, the owner's 22 answers of the same day, his rule that no client is sent outside Quader |
| [agent-plan.md](agent-plan.md) | The agent harness: a chat in Quader that prepares what the user saves, and the manual's search for every agent: worked out with the owner on 2026-12-14: built whole on 2026-12-16 (AG-1 to AG-12); no package open |
| [connection-test-plan.md](connection-test-plan.md) | Every connection test an administrator starts shows its stages (the owner's rule of 2026-12-17, R-UI-288): built whole on 2026-12-17; no package open |
| [maven-plan.md](maven-plan.md) | FULL.md F7, Maven with Gradle's basics in the three classes: built whole on 2026-12-13 (MVN-P1, MVN-1 to MVN-11), promotion waits for M8; the owner's question answered (the sweep off by default, 7 days, Q-MVN-27) |
| [rpm-plan.md](rpm-plan.md) | RPM for dnf, yum and zypper in the three classes, with the signing keys and index builds every signing format shares (RPM-1, RPM-2; Debian moves onto them): planned on 2026-12-17 by the owner's order "Ja, RPM, Alpine, Conda, Cargo passt mir. Schreib den Plan dafür.", thirteen packages, 36 builder-days, built whole on 2026-12-18 (RPM-1 to RPM-13), no package open; no question for the owner, three choices shown to him (`gpgcheck=0` for local and virtual, rotation without co-signing, Debian's key and index routes shared) |
| [apk-plan.md](apk-plan.md) | Alpine and OpenWrt apk repositories (format `apk`) in the three classes, on RPM-1 and RPM-2: planned on 2026-12-17, ten packages, 24.5 builder-days, built whole on 2026-12-18 (APK-1 to APK-10), no package open; OpenWrt in this phase by the owner's word the same day (Q-APK-16) |
| [conda-plan.md](conda-plan.md) | Conda channels in the three classes, sharded and classic indexes, `.netrc` or Bearer only: planned on 2026-12-17, fourteen packages, 31 builder-days, built whole on 2026-12-18 (CONDA-1 to CONDA-14), no package open; Anaconda's channels presets with their terms by the owner's word the same day (Q-CONDA-13) |
| [cargo-plan.md](cargo-plan.md) | Cargo registries (sparse index) in the three classes: planned on 2026-12-17, ten packages, 21.5 builder-days, built whole on 2026-12-18 (CARGO-1 to CARGO-10, ADR-693), no package open; no question for the owner |
| [nuget2-plan.md](nuget2-plan.md) | NuGet v2, the OData feed for PowerShell and Chocolatey clients, as a second protocol of the format `nuget` (Q-NUGET-216): planned on 2026-12-18 by the owner's choice of that day, eight packages NV2-1 to NV2-8, 23.5 builder-days, about 13.5 days on the longest chain; no question for the owner (Chocolatey's terms on its preset, Q-NUGET-225, decided by the development agent) |
| [composer-plan.md](composer-plan.md) | Composer repositories (Composer 2 only) in the three classes: planned on 2026-12-18, ten packages COMPOSER-1 to COMPOSER-10, 24 builder-days, about 15 days on the longest chain; no question for the owner |
| [rubygems-plan.md](rubygems-plan.md) | RubyGems sources in the three classes, the compact and the classic index: planned on 2026-12-18, eleven packages GEMS-1 to GEMS-11 (GEMS-1 and GEMS-2 change the platform: `bare_token`, the tail refresh of append-only documents), 28 builder-days, about 17 days on the longest chain; no question for the owner |
| [sbt-plan.md](sbt-plan.md) | sbt as a client of the format `maven` in the Maven 2 layout; Quader stamps a base-version snapshot deploy (Q-MVN-54, H-3412 closes with SBT-2); Ivy layouts stay later (H-3413): planned on 2026-12-18, five packages SBT-1 to SBT-5, 9 builder-days; no question for the owner |
