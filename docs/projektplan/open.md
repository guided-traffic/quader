# Quader · What is open

Only what is open, as of 2026-12-09. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

1. **The [format readiness plan](plans/format-readiness-plan.md), step by step in its order** (the owner, 2026-12-08: new formats
   only after the work before them is done). It holds the green base (the four red legs of the nightly 48069772257 and the flakes),
   the harness regression of 2026-11-29, the kit move, CI that grows by a rule, the format onboarding, W99-S and the
   FULL.md statuses, and the gate that ends it.
2. **The security gaps of 2026-12-01, to close** (the owner, 2026-12-09: "können jetzt bearbeitet und geschlossen werden"),
   with H-1052 (a) after his answer below, in the packages of
   [plans/security-gaps-plan.md](plans/security-gaps-plan.md): P-PUB after his answer. H-2513, H-2515, H-2516, H-2519, H-2517,
   H-2463, H-1052 (b), H-2514, H-2518 and Q-SIG-53 closed on 2026-12-09 (P-LNK, P-REM, P-PEND, P-RGT, P-FORK, P-EXT, P-ADV,
   P-SIG).
3. **New formats once the plan's gate holds** ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). The order is
   [FULL.md](FULL.md): block L (local LLM models: Hugging Face first, research in [llm-models.md](llm-models.md)) before every other
   block ([decisions.md](decisions.md#2026-11-28--local-llm-models-first-after-the-beta-features)), then block B's order (generic
   remote and virtual, PyPI, Helm, OCI/Docker, Go, Maven). Each format is a phase: its spec page from its catalog page, FULL.md 🟡
   then 🟢, one row in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.

## 2 · Open work, not started

- **NuGet metadata reindex** ([R-NUGET-025](../spec/formats/nuget.md#r-nuget-025--metadata-reindex)): the re-parse of every
  stored `.nupkg` is not built, and the reindex has no screen (API only; Debian's index state has the action).
- **npm deploy without the npm client** ([R-NPM-036](../spec/formats/npm.md#r-npm-036--deploy-a-tarball-without-the-npm-client)):
  `PUT /files/…` with a `.tgz` and the deploy dialog; `/files/` answers 409 for npm today.
- **Paths for data that older releases stored** (in work): the background fill of `version_sort_key` and NuGet's `nuget-contents` job for
  versions stored before its reader. Pre-alpha keeps no data migration path (CLAUDE.md); remove each that is Go code, as
  package 3.2 of the kit move removed NuGet's reclassification of 0.9.0's rows. An applied SQL migration stays.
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
- **`make npm-reference-check` runs in no CI job** (in work): wire it into a workflow or drop the target.
- **A glossary check** (in work): a unit test that fails when one thing has two words in the translations (seven pairs seen on 2026-11-25;
  `web/scripts/i18n-check.mjs` checks long compounds only).
- **`/docs` errors** (in work): an error other than 401 still answers as a problem body, not a page.
- **The coverage line's reasons link nowhere**: a repository's own scanning switch and `matchPublicAdvisories` have no screen (API
  only), so the lines `off_repository`, `not_matched` and `unknown_upstream` of the report (Q-UI-1870) link once repository settings
  have that section.
- **Self-refreshing lists' sort keys** (in work): after the job list's double row, the other sixteen lists that page and refresh themselves
  were never checked for a stable keyset order.
- **Signature repairs' leftovers**: a refreshed public Sigstore root raises the anchor epoch but computes no `log_entry_invalid`
  verdict again; removing a block a check names fails on the foreign key and is retried; the lock order's freedom from deadlock is
  reasoned, not shown against PostgreSQL.
- **UI points builders reported and nobody reworked** (in work): a refused version's install box still offers its command beside the banner
  (malware or signature refusal); dashboard rows show the storage path under the name; a previous signing identity's expiry is grey
  where an expired anchor's date is amber; the System repositories' Format and Class columns sit about 120 px right of the list's;
  the project switcher lists Upstream under **Your projects**; the signing identity's dialogs and hint speak of "your company's CA" (in work)
  (`signing-dialogs.ts`, `signing-identity.html`), where Quader is for anyone and a CA may be anyone's (the owner, 2026-12-09);
  the claim tester's trace tables scroll sideways at 390 px (R-CI-024 P4's render walk, the first to evaluate claims).
  Check each on the current screens, rework what holds.

- **Delete a switched-off remote's cache** (R-UI-011, not built): asked on 2026-12-03 and decided by the development agent on
  2026-12-09 from his rules (simple by default, details on demand): the remote's detail view offers the action with a
  confirmation, the status sentence links to it; the cleanup rules on remotes stay the automatic path.
- **A pending link's sign-in, the rest** (P-PEND's builder, decided by the development agent on 2026-12-09; in work): a sign-in at a public
  issuer that may not claim a pending link answers `username_taken`, which misleads the real person; it gets a failure reason of its
  own (`pending_link_unverified`) with its sentence on the login page. And a user's PATCH takes a `subject` for a pending identity,
  so an administrator links an existing pending user without creating the user again.
- **A file link, the rest** (P-LNK's builder, 2026-12-09; in work): a test in the Bastion area whether a permission entry of the feed drops a
  kept link answer sooner, then H-2878's bound worded from it; `ResolveLink` marks a link used before its creator is checked, so a
  refused link still moves the mark: the mark moves after `decideLink`.
- **A remote's password hint while its address changes** (P-REM's builder, decided on 2026-12-09; in work): editing a remote with a stored
  password and a new URL still says "Leave the field empty to keep it", though the save then asks for the password again; the hint
  changes while the address differs from the stored one (i18n and renders).
- **A user marked external keeps what was issued before** (P-EXT's builder, 2026-12-09; in work;
  [H-2879](../security/visibility.md)): a technical token, a secret or a CI mapping an Owner issued before being marked external
  keeps reading as internal, and so does an account enabled again; revoke or mark them when the flag is set, as a package of its own.
- **An edit from the CI view drops a mapping's labels** (R-CI-024 P4's builder, 2026-12-09; in work): `mappingInputOf`
  (`web/src/app/features/ci/ci-view-model.ts`) builds the saved body without `labels`, the picker's display texts (R-CI-038), so
  enabling a mapping or narrowing its grants there sends none; whether the save then clears the stored ones is not checked.
- **npm signing work under a key npm cannot use** (P-SIG's builder, 2026-12-09; in work): while the signing identity holds a P-384 or RSA key,
  npm packages stay unsigned (Q-SIG-53), but a stored npm version still queues its signing work, which then does nothing; the work
  is not queued while the identity's key is not P-256.

## 3 · Findings of tests and CI

- **`TestValkeyClientFollowsASentinelFailover` flakes**: red twice (a landing gate; run 47547099617 on 2026-12-05), each time the
  old primary not back as a replica within 60 s; green alone and on the next run. Not chased.
- **Timing assertions that fail only under host load**: `mirror-status.spec.ts` ("expected 2 to be greater than 2"),
  `search-field.spec.ts` (3993 ms against ≥ 3995), `bastions.spec.ts` (R-BAS-075). Make them wait for the state they stand for.
  If R-BAS-140's test fails again with "not within 10s", the 10 s guard of `eventually` in `internal/bastion/downloads` ran out
  under load: raise it to 30 s.
- **R-STOR-049's test helpers** (`create`, `member`, `fold`, `logical`, `overviewArtifacts`) fail through the parent `t` when a
  subtest calls them.
- **The render `audit-search`, state `month`**: the light picture is taken at the window's first height (a tooltip overlay
  probably stops it growing); every screen pays at least five settles per state.
- **Measurements to repeat on a quiet host**: `TestMeasureUsedBy` (measured at load 43 to 45); `TestHeldDownloadCost` measured
  707 KiB against 704 once.
- **Seen once, watched for a recurrence** (report again with the name and the output): F-95, one Angular unit test of 1,080
  failed, its name not recorded; `npm ci` "Cannot find native binding" in the image job (not in 31 runs since); `e2e (bastion)`
  could not fetch `haproxy-ingress-0.16.3.tgz` from github.com (a second time makes the chart archives a cache entry);
  `TestR_NPM_050` in shard a of 48244136331 (`test/integration/npm/remote_describe_test.go:129`), probably the read mark racing
  the dependency rows; in shard c of 48266648520 `TestIdempotentCreate` (R-API-014: a connection waited 1601 ms on a lock, bound
  1.5 s); in `e2e (push)` of 48277011919 every test passed and `make dev-down` failed: the runner pod's Docker could not kill three
  kind node containers ("did not receive an exit event"; the pod is the job's alone, so nothing leaked); in layout part 2 of
  48280380299 the render `cli-login` as plain at 1024 px (`/ui/cli-login/expired-or-never-started`): the click on **Approve** timed out,
  the button "not stable" and then "detached from the DOM", so the form was drawn again under the click; `nuget vectors` of
  48295575506: the pull of the .NET SDK image from `mcr.microsoft.com` was reset by the peer ("connection reset by peer", a gating
  job; a second time makes the image a cache entry of the runners).
- **Tests the kit move found** (2026-12-09, in work with the two findings below): `AlwaysVerify` of a virtual's remote members (`formathost/virtual_remotes.go:110`)
  fails no test when turned off: one formathost unit case. `TestR_NPM_030_APublishToTheTarget…` is a measurement (100 runs of two
  publishes, 18.8 s in CI): the store's `rev_seq` freshness becomes a SQL store test, a small virtual case stays on a push, the 100
  runs go to the nightly behind `QUADER_PERF_GATE` as `TestR_DEB_026` did.
- **The runners' image lacks the browser libraries** of Firefox and WebKit, so the layout job falls back to apt (F-150, F-154) and
  an apt outage turns it red (again in 48324172976: `libcups2t64` answered 404 from security.ubuntu.com, green on a rerun). The fix
  is in the owner's runner image (`container-images`, his word per commit).
- **A replica's grant index waits past its bound under overload** (F-LOAD's runs, 2026-12-09, load 78 to 135; in work): "grant index at
  epoch 2 did not happen within 10s" and "building the grant index: timeout" in the CI area's setup. Not measured whether the index
  build or the change poll stalls; that measurement comes first.
- **The mirror's tests starve at a load of about 100** (3.11's run, 2026-12-09; in work, with package 3.13's mirror part): `TestR_CUR_017_AMirrorStores…` and
  `TestR_REPO_051_NpmAHeldPackage…` found a `mirror-dispatch` job still queued after 90 s and the area ran into its 30 min; alone it
  passed in 427 s. The `maintenance` queue has one worker (`internal/config/jobs.go`) and an `orphan-sweep` ran in both failures;
  that the sweep held the slot is not checked. If it does, `mirror-dispatch` leaves that queue or the sweep leaves the mirror's
  test environment.
- **What a bound CI token costs a listing** (R-CI-024 P3's builder, 2026-12-09): a token whose mapping names a triggering user
  decides every row of a listing for that user too; the answers are remembered per token, but nothing measured a pipeline that lists
  a large repository. Measure it once with a bound mapping before the beta.

## 4 · Waiting for the owner

Decisions to present, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)), after deciding by his rules
whatever they already answer (his answers of 2026-12-09: [decisions.md](decisions.md#2026-12-09--the-security-gaps-of-2026-12-01-are-to-be-closed-and-the-open-questions-of-his-installation)):

- **Where the Helm charts live** (presented on 2026-12-09, waiting for his answer; [plans/helm-chart-plan.md](plans/helm-chart-plan.md)):
  (a) OCI on Docker Hub with the charts renamed `quader-chart`, `quader-bastion-chart`, `quader-docs-chart` (recommended: one host
  for image and chart, nothing on GitHub; a chart named `quader` would overwrite the image's tags, since Docker Hub has no nested
  paths), (b) stay on GitHub Pages, (c) a static chart repository in an image of its own. His installation moves inside
  `apps/quader` with `chartNameChangeStrategy: InPlaceUpdate`; `apps/quader-docs` needs his word.
- **Next, after the Helm answer: H-1052 (a)**, whether a public CI's job token stops reading `internal`
  ([plans/security-gaps-plan.md](plans/security-gaps-plan.md#4--what-goes-to-the-owner)).
- **A CI job for Windows clients** (the stack under the Windows subsystem for Linux, half a day to a day and a half, hosted
  runners) is not built without his word.

Acts only he can do:

- **A person on Windows** for the NuGet rows nobody ran: nuget.exe and the .NET SDK on Windows, the Visual Studio 2022 checklist
  ([R-NUGET-027](../spec/formats/nuget.md#r-nuget-027--acceptance-test-suite)), Visual Studio and WinDbg against the symbol server
  ([H-2855](../spec/formats/nuget.md#h-2855--visual-studio-and-windbg-were-not-run-against-the-symbol-server)).
- **A Red Hat offline token** with Automation Hub access, entered as a remote's credential on his installation
  ([H-842](../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service),
  [H-850](../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself)).
- **His cluster**: a second store connection and a measurement against his provider's bucket come later ("Machen wir ggf.
  später.", 2026-11-22: one run of `quader admin storage check`).
- **Later, by his word**: the upload limit figures
  ([Q-LIM-27](../spec/usage-and-limits.md#q-lim-27--uploads-stay-under-package_write-in-enforce-until-the-upload-figures-exist));
  the logo requests to npm, Inc. and Red Hat ([decisions.md](decisions.md#2026-11-20--format-logos)); vulnerability checks for
  Ansible collections, which he reopens himself ([decisions.md](decisions.md#2026-11-25--ansible-collections-stay-not-checked-for-vulnerabilities));
  Microsoft updates, W-42 ([decisions.md](decisions.md#2026-12-02--microsoft-updates-for-isolated-windows-servers-w-42-parked));
  Entra ("Entra kann ich im Moment nicht bieten", 2026-12-05: no real Entra issuer for the CI provider connections).
- **Runner evidence** from his runners' cluster: the last readings of a runner evicted for its storage limit, and the listener that
  loses its job assignment (P-13). Only its logs and pod events show them, so no job-side disk watcher is built.
- **The size of his runner pool**: one push fills the 24 self-hosted pods in 5 of 8 green runs, two pushes queue 47 min
  ([the format readiness plan's table](plans/format-readiness-plan.md#why-what-one-more-format-costs-today)); its size is his runners'
  configuration, named to him, not built here.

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
