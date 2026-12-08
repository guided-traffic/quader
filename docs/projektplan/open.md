# Quader · What is open

Only what is open, as of 2026-12-08. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. Plans under `.dev/` are local to the owner's office machine and not in git:
an item that depends on one says so.

## 1 · Next, in this order

1. **W99-S, the package split of the Bastion binary** (the last package of #99; A and B landed). The Bastion's closure still
   links `github.com/jackc` and `filippo.io/age`, held by name in `bastionModuleHeld` of
   [bastion.go](../../internal/archtest/bastion.go). Split `cluster` → `cluster/kv`, `httpserver` → `httpserver/caller`,
   `blob/objects.go` → `blob/object`, the backup half of `blob/s3` → `blob/s3/s3target`; delete the held entries and
   `bastionTransitive`; rewrite the doc links; close [H-473](../spec/bastion.md#h-473--the-bastions-binary-links-packages-of-the-main-installation-it-never-starts)
   where it is recorded and measure the binary again. The `config` remainder stays a gap
   ([H-2585](../spec/bastion.md#h-2585--the-bastions-binary-carries-the-main-installations-configuration-types-and-their-validation)).
   Detailed plan and its rewrite tool: `.dev/w99-plan.md`, `.dev/w99/movedecl` (not in git; the plan is re-derivable from H-473).
2. **Read the nightly** `HA and Performance (nightly)` on `fa936e8d0` (run 48069772257). The one of 2026-12-07 had seven red legs
   from three causes: the drain upload probes under W68-C's per-caller spool share (each probe now runs as its own service
   account, [drain_transfers_test.go](../../test/e2e/drain_transfers_test.go), not yet run on kind); neighbours taking the CPU in
   `ha-suite`, `drain-load-pooler` and `nuget-ha`'s p99; `npm-ha`'s clearing after the Valkey outage (R-HA-057) at 15.03 s against
   15 s (earlier 10.3 to 14.4 s: a recurrence read, not a change).
3. **R-CI-024, grants derived from the job's subject**: not built
   ([R-CI-024](../spec/ci-federation.md#r-ci-024--grants-derived-from-the-jobs-subject)). Each kind (`triggering_user`,
   `service_accounts`, `groups_from_claim`) needs machinery that does not exist (a use-time subject of another principal, the live
   groups of a service account, the `value` template source, a group lookup at exchange time); a mapping that names one is refused
   with 400. Plan it as a package; present only what his rules do not answer.
4. **Before the first new format (Thursday 2026-12-10)**, by the development agent's decision of 2026-11-22/23
   ([Q-ARCH-1063](../spec/architecture.md#q-arch-1063--where-the-minutes-of-the-suite-are-each-of-the-six-ranked-costs-decided)):
   the kit move (packages 2 to 9: the formats' repeated integration tests into the format contract's kit) and the case runner (one
   installation per new format's area), so that a format adds a constant ([CLAUDE.md](../../CLAUDE.md), "Tests stay runnable").
   Their plans were scratch files and are lost; [test-cost.md](../developer/test-cost.md) holds the first step and the measurement.
5. **New formats from 2026-12-10** ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). The order is
   [FULL.md](FULL.md): block L (local LLM models: Hugging Face first, research in [llm-models.md](llm-models.md)) before every other
   block ([decisions.md](decisions.md#2026-11-28--local-llm-models-first-after-the-beta-features)), then block B's order (generic
   remote and virtual, PyPI, Helm, OCI/Docker, Go, Maven). Each format is a phase: its spec page from its catalog page, FULL.md 🟡
   then 🟢, one row in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`. When FULL.md is opened again, bring its
   statuses up to date first: block C's items built 2026-12-06/07 and the part of M12 that T-24 built still read ⚪.

## 2 · Open work, not started

- **NuGet metadata reindex** ([R-NUGET-025](../spec/formats/nuget.md#r-nuget-025--metadata-reindex)): the re-parse of every
  stored `.nupkg` is not built, and the reindex has no screen (API only; Debian's index state has the action).
- **npm deploy without the npm client** ([R-NPM-036](../spec/formats/npm.md#r-npm-036--deploy-a-tarball-without-the-npm-client)):
  `PUT /files/…` with a `.tgz` and the deploy dialog; `/files/` answers 409 for npm today.
- **Permission explainer, the rest** ([R-UI-028](../spec/api-and-ui.md#r-ui-028--effective-permission-explainer)): the entry
  point in a file's Details, the no-access state, the claim tester.
- **Remote curation, the rest of T-24**: Debian's long descriptions and **Read the index**
  ([Q-CUR-62](../spec/remote-curation.md#q-cur-62--debian-searches-the-name-provides-and-the-short-description-the-long-descriptions-and-read-the-index-wait)),
  and the gauge `quader_remote_delivery_requests_open` (only a query exists).
- **Debian vulnerability matching**: the development agent's deferral, not his choice
  ([Q-DEB-26](../spec/formats/debian.md#q-deb-26--no-exposure-rules-no-bastion-and-no-vulnerability-matching-for-the-format-in-this-phase)).
  Debian's advisories name source packages and releases; match a `.deb` by both.
- **Debian upload dialog**: a `.deb` is uploaded only by `PUT upload/<file>?distribution=&component=`; the screens have upload
  dialogs for NuGet and Ansible only. Low priority.
- **The platform matrix starts no pod**: [R-HA-049](../spec/ha-and-helm.md#r-ha-049--platform-prerequisites-and-network-locality)
  is partly built ([H-805](../spec/ha-and-helm.md#h-805--the-platform-matrix-installs-the-chart-and-starts-no-pod)); the smoke
  subset of R-HA-052 on the `k8s-matrix` legs is missing. The beta's one exit criterion named as not met.
- **`make npm-reference-check` runs in no CI job**: wire it into a workflow or drop the target.
- **A glossary check**: a unit test that fails when one thing has two words in the translations (seven pairs seen on 2026-11-25;
  `web/scripts/i18n-check.mjs` checks long compounds only).
- **`/docs` errors**: an error other than 401 still answers as a problem body, not a page.
- **Manual examples put a token on the command line** (visible in the process list): `docs/manual/formats/apt-packages.md`,
  `formats/ansible-collections.md`, `security/vulnerability-sources.md`, `formats/nuget.md`, `use/ci-jobs.md`. Use the
  `curl --config -` form of `formats/files.md`; for NuGet's `--api-key` decide whether `nuget.config` is the better form.
- **The vulnerability coverage line says "N not covered" without a reason** (usually a format with no adapter:
  [report-summary.ts](../../web/src/app/features/vulnerabilities/report-summary.ts)).
- **Self-refreshing lists' sort keys**: after the job list's double row, the other sixteen lists that page and refresh themselves
  were never checked for a stable keyset order.
- **Signature repairs' leftovers**: a refreshed public Sigstore root raises the anchor epoch but computes no `log_entry_invalid`
  verdict again; removing a block a check names fails on the foreign key and is retried; the lock order's freedom from deadlock is
  reasoned, not shown against PostgreSQL.
- **UI points builders reported and nobody reworked**: a refused version's install box still offers its command beside the banner
  (malware or signature refusal); dashboard rows show the storage path under the name; a previous signing identity's expiry is grey
  where an expired anchor's date is amber; the System repositories' Format and Class columns sit about 120 px right of the list's;
  the project switcher lists Upstream under **Your projects**. Check each on the current screens, rework what holds.
- **Stale spec lines**: [Q-NUGET-72](../spec/formats/nuget.md#q-nuget-72--the-windows-row-of-e31-and-the-visual-studio-checklist-run-in-the-owner-walkthrough-not-on-a-ci-runner)
  still sends the Windows row to the walkthrough that does not take place; Q-BAS-167 still says "built as (a) until R-BAS-080 to
  R-BAS-088 are", which are built; the status line of [api-and-ui.md](../spec/api-and-ui.md) still lists R-API-043's stop of every
  open run and R-API-046 (SCIM) as not built.

## 3 · Findings of tests and CI

- **`TestValkeyClientFollowsASentinelFailover` flakes**: red twice (a landing gate; run 47547099617 on 2026-12-05), each time the
  old primary not back as a replica within 60 s; green alone and on the next run. Not chased.
- **Timing assertions that fail only under host load**: `mirror-status.spec.ts` ("expected 2 to be greater than 2"),
  `search-field.spec.ts` (3993 ms against ≥ 3995), `bastions.spec.ts` (R-BAS-075); and the wall-clock bounds left in
  `internal/cluster` (`TestFlightLockUnavailable` 250 ms, `valkey_negative_test.go` 10 s, `valkey_test.go` 5 s,
  `replica_registry_stop_test.go` 2 s). Make them wait for the state they stand for.
- **R-STOR-049's test helpers** (`create`, `member`, `fold`, `logical`, `overviewArtifacts`) fail through the parent `t` when a
  subtest calls them.
- **The render `audit-search`, state `month`**: the light picture is taken at the window's first height (a tooltip overlay
  probably stops it growing); every screen pays at least five settles per state.
- **Measurements to repeat on a quiet host**: `TestMeasureUsedBy` (measured at load 43 to 45); `TestHeldDownloadCost` measured
  707 KiB against 704 once.
- **Seen once, watched for a recurrence** (report again with the name and the output): F-95, one Angular unit test of 1,080
  failed, its name not recorded; `npm ci` "Cannot find native binding" in the image job (not in 31 runs since); `e2e (bastion)`
  could not fetch `haproxy-ingress-0.16.3.tgz` from github.com (a second time makes the chart archives a cache entry).
- **The runners' image lacks the browser libraries** of Firefox and WebKit, so the layout job falls back to apt (F-150, F-154) and
  an apt outage turns it red. The fix is in the owner's runner image (`container-images`, his word per commit).

## 4 · Waiting for the owner

Decisions to present, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)), after deciding by his rules
whatever they already answer:

- **The security gaps left to him on 2026-12-01**:
  [H-2513](../security/file-links.md#h-2513--a-link-outlives-the-token-and-the-access-of-whoever-created-it) (what ends a file
  link), [H-2514](../security/visibility.md#h-2514--an-external-project-owner-issues-a-credential-that-reads-every-internal-repository),
  [H-2515](../security/data-and-secret-flow.md#h-2515--a-stored-upstream-credential-follows-a-change-of-only-the-remotes-url),
  [H-2516](../security/login-and-sessions.md#h-2516--a-pending-account-is-claimed-by-its-username-alone) (extended to SCIM users
  linked by name; its proof tests are only in `.dev/branch-archive-2026-12-02.bundle`),
  [H-2517](../security/oci-registry.md#h-2517--a-registry-token-is-valid-on-a-second-installation-that-holds-the-same-key-ring-and-token-row),
  [H-2518](../security/vulnerability-scanning.md#h-2518--a-signed-in-caller-learns-which-advisories-a-scan-of-any-image-found),
  [H-2519](../security/data-and-secret-flow.md#h-2519--a-credential-in-the-query-of-a-remotes-url-is-shown-to-every-reader-of-the-configuration).
- **"Cache leeren" for a switched-off upstream registry**: asked on 2026-12-03, never answered. The status sentence says the cache
  "could be deleted", no action offers it (R-UI-011 is not built); the cleanup rules on remotes may make the answer simpler.
- **The Helm chart repository still runs on GitHub Pages** (`helm repo add quader https://guided-traffic.github.io/quader/`),
  against his rule on GitHub. Options: Quader serving charts over OCI (FULL.md F5) or a container on his cluster, as the docs
  site does ([Q-ARCH-1076](../spec/architecture.md#q-arch-1076--the-documentation-on-the-internet-is-an-image-of-its-own-per-release-versions-from-the-stable-release)).
- **A CI job for Windows clients** (the stack under the Windows subsystem for Linux, half a day to a day and a half, hosted
  runners) is not built without his word.

Acts only he can do:

- **A person on Windows** for the NuGet rows nobody ran: nuget.exe and the .NET SDK on Windows, the Visual Studio 2022 checklist
  ([R-NUGET-027](../spec/formats/nuget.md#r-nuget-027--acceptance-test-suite)), Visual Studio and WinDbg against the symbol server
  ([H-2855](../spec/formats/nuget.md#h-2855--visual-studio-and-windbg-were-not-run-against-the-symbol-server)).
- **A Red Hat offline token** with Automation Hub access, entered as a remote's credential on his installation
  ([H-842](../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service),
  [H-850](../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself)).
- **Facts of his installation**: is a CI issuer public, does a mapping admit fork pipelines
  ([H-1052](../security/visibility.md#h-1052--a-technical-token-or-a-ci-token-reads-every-internal-repository-not-only-what-it-was-made-for));
  does his company CA issue ECDSA P-256 code-signing certificates
  ([Q-SIG-53](../spec/signatures.md#q-sig-53--the-signing-key-is-ecdsa-p-256-with-a-code-signing-certificate); nothing is signed there
  until it has a signing identity); where his Alertmanager sends an alert.
- **His cluster**: the object gateway (Ceph 19.2.3) must be at 19.2.7 or newer, and reachable from the DMZ, before signed links are
  switched on there; the old database `quader` and the objects under `quader-blobs/quader/` are deleted only on his word; the three
  unused certificate Secrets of the old scanner kinds are his to delete; a second store connection and a measurement against his
  provider's bucket come later ("Machen wir ggf. später.", 2026-11-22: one run of `quader admin storage check`).
- **Later, by his word**: the upload limit figures
  ([Q-LIM-27](../spec/usage-and-limits.md#q-lim-27--uploads-stay-under-package_write-in-enforce-until-the-upload-figures-exist));
  the logo requests to npm, Inc. and Red Hat ([decisions.md](decisions.md#2026-11-20--format-logos)); vulnerability checks for
  Ansible collections, which he reopens himself ([decisions.md](decisions.md#2026-11-25--ansible-collections-stay-not-checked-for-vulnerabilities));
  Microsoft updates, W-42 ([decisions.md](decisions.md#2026-12-02--microsoft-updates-for-isolated-windows-servers-w-42-parked));
  Entra ("Entra kann ich im Moment nicht bieten", 2026-12-05: no real Entra issuer for the CI provider connections).
- **Runner evidence** from his runners' cluster: the last readings of a runner evicted for its storage limit, and the listener that
  loses its job assignment (P-13). Only its logs and pod events show them, so no job-side disk watcher is built.

## Global features kept for later

By his word of 2026-12-06 ([decisions.md](decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first)): "Wir
dürfen sie nicht vergessen und kommen darauf zurück." They come back after the new formats have started; none is started yet.

- webhooks with signed payloads, retries and a delivery log;
- configuration as code (repositories, policies, CI mappings declared);
- build metadata (spec page `builds.md` to write);
- notifications (needs SMTP), with the e-mail invitation he set to later ("Option c, aber erst später");
- a trash can; copy and move of files and packages;
- curation policies at the remote boundary (spec page to write; Q-VULN-20's severity threshold) and further risk facts for
  curation (licences, project health);
- a separate content origin in the browser;
- repository caps beside the cleanup rules ("vielleicht sprechen wir ein andermal nochmal darüber",
  [Q-STOR-643](../spec/storage.md#q-stor-643--no-repository-caps-a-cleanup-rules-keepnewest-is-the-one-way-to-bound-versions));
- the format-specific rest of M6: npm search, external dependency rewrite, metadata recalculation, npm trusted publishing and
  provenance (npm login, NuGet autocomplete and the symbol server are built);
- GitLab subgroup IDs (his "to be discussed").

## Parked, pulled only when he names one

- **Nine hardenings**, kept with a line in the docs (his choice of 2026-12-06):
  #29 signed backup manifests ([H-46](../spec/backup-and-restore.md#h-46--backup-integrity-is-not-authenticated)),
  #31 two-person rule ([H-22](../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes)),
  #33 spool encryption ([H-2](../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader)),
  #34 parser sandbox ([H-1](../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation)),
  #47 to #50 signing keys and attestations
  ([H-1188](../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database),
  [H-1215](../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api),
  [H-1189](../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim),
  [H-1192](../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware)),
  #101 the reference environment ([H-821](../spec/architecture.md#h-821--most-targets-of-r-arch-027-are-not-measured-because-the-reference-environment-does-not-exist),
  [H-803](../spec/ha-and-helm.md#h-803--the-sizing-profiles-are-not-measured)).
- **Format features**: #37 NuGet upstream digest ([H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest)),
  #41 Java archives in the image scan ([H-810](../security/image-scanning.md#h-810--java-archives-are-not-analysed)),
  #76 Debian mirror index pass ([H-746](../security/deb-mirror.md#h-746--the-index-step-parses-every-index-of-the-scope-before-the-first-name-of-a-pass)),
  #110 documentation of OCI, Debian and generic files ([H-2081](../spec/api-and-ui.md#h-2081--documentation-that-belongs-to-oci-debian-and-generic-files-is-not-shown-as-documentation)),
  #118 Galaxy import checks ([H-2183](../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files)),
  #120 merged doc fragments ([H-891](../spec/formats/ansible.md#h-891--fragments-of-ansiblebuiltin-and-of-other-collections-are-not-merged-into-a-generated-entry); a licence question for him if built),
  #125 role metadata ([H-2120](../spec/formats/ansible.md#h-2120--a-roles-minimum-ansible-version-platforms-and-licence-are-not-shown),
  [H-2141](../spec/formats/ansible.md#h-2141--a-remotes-role-has-no-entry-points)),
  #126 Debian maintainer scripts ([H-2170](../spec/formats/debian.md#h-2170--a-packages-maintainer-scripts-are-not-read-so-its-page-cannot-say-that-it-runs-code-on-install)),
  #127 Debian upstream descriptions ([H-2200](../spec/remote-curation.md#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations)).
- **Everything of [FULL.md](FULL.md)**: parked is not decided ([rules.md](rules.md#5--decisions-and-the-owners-answers)).

## Not verified

What no test shows; each needs a person, a real system or a decision to build a leg. Written down so that nobody assumes it.

- Windows clients and Visual Studio 2022 (above); a sign-in provider other than the two of the tests; a real GitLab
  (Q-CI-25); the real advisory feed (tests use a double); a cluster of several real nodes; the backup CronJob firing on its own
  schedule; E0.3's "dev-up in 15 minutes"; the return to the page after a sign-in from `/docs`.
- A restore across releases and across PostgreSQL majors
  ([H-568](../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill));
  a restore of a backup taken before migrations 00172, 00175 and 00176; case folding on PostgreSQL 16 and 17 and at large scale.
- Stores: MinIO's and Ceph's "store full" codes against the products (only a fake answered them); the capacity guard against a store
  that fills ([H-2422](../security/object-store-connections.md#h-2422--a-connections-capacity-is-the-operators-statement)); a
  managed Valkey ([H-2641](../spec/ha-and-helm.md#h-2641--no-test-runs-against-a-managed-valkey)).
- SCIM against a live Entra ID or Okta, and whether Entra's on-premises agent reaches an internal URL
  ([H-2731](../security/scim-provisioning.md#h-2731--the-scim-endpoint-must-be-reachable-from-the-identity-provider)).
- On his installation: a push through the whole app with the real binary; a drain or a worker's loss; a client pull through his
  Bastion from outside with a token; an unlisted generic repository through a real Bastion; that his Bastion reaches the main
  installation from the registered pod network; which ClamAV `daily` file his repository holds and the first take of a new set;
  the signature screens with real state, and their German texts in a browser.
- The drain test rule's negative sample (R-HA-059 rule 4) on a cluster; the Docker Compose setup on amd64 (run on Docker 28.4
  arm64 only).
- The security pass before the beta read a third to a half of each package's lines (E5.7); a second pass over the rest is not
  planned. Most journey screens are checked in the light scheme only.
</content>
</invoke>
