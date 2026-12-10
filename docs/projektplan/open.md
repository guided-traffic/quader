# Quader · What is open

Only what is open, as of 2026-12-10. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

In work since 2026-12-10, from `4c8c1271d` (two planners, 13:05): the spec pages and phase plans of block T, Quader's Terraform
provider and module, and the Terraform registry format. Since 12:25, from `4bfc49464` (one planner): L1's spec page and phase plan
(Hugging Face remote, the read path without Xet), kept for after block T.

1. **Block T, Terraform for provisioning Quader** (the owner, 2026-12-10, [decisions.md](decisions.md#2026-12-10--terraform-before-the-llm-registries-planned-only-in-this-session)):
   Quader's Terraform provider and module, and the Terraform/OpenTofu registry they are installed from, before every other new
   format. In the session of 2026-12-10 analysed and planned only, not built. The provider is where the global feature
   "configuration as code" (below) is weighed.
2. **Then new formats in [FULL.md](FULL.md)'s order**: the format readiness plan's gate held on 2026-12-10, every line checked
   (G1: 48500383586, 48514465934, 48528177480; the plan's text is in git history, [rules.md](rules.md#7--pace-nights-and-plan-upkeep)).
   Block L (local LLM models: Hugging Face first, research in [llm-models.md](llm-models.md)), then block B's order (generic remote
   and virtual, PyPI, Helm, OCI/Docker, Go, Maven). Each format is a phase: its spec page from its catalog page, FULL.md 🟡 then 🟢,
   one row in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`. Hugging Face needs platform work its own phase plans
   first ([llm-models.md](llm-models.md) section 6.6, against the spec of 2026-11-27, not re-checked): model files of tens of GB
   against `storage.upload.max_size` (10 GiB) and the spool (50 GiB per replica); weights above 1 GiB that the malware scan cannot
   split (`unscannable`), where the meaningful check is a scan of pickle imports; signed links that expire during a long download;
   range and resume for every client.

## 2 · Open work

None outside section 1.

## 3 · Findings of tests and CI

In work since 2026-12-10 12:55, from `4c8c1271d` (one builder): a first publish's package against a membership change that commits
meanwhile, which may let the package shadow a remote member's without the check of R-REPO-048 (read from the code by the builder of
the auto claim's windows, not measured).

- **Every render pays at least five settles per state**: cutting one needs a full render pass first, compared with the dark picture
  taken at the light picture's height (the test builder, 2026-12-10).
- **A Debian publish's commit step runs one at a time per repository** (Q-ARCH-1118): 10 to 15 ms at normal load, 200 to 300 ms on a
  starved host; at host load 38 to 52, 5 or 6 of 50 parallel uploads still met the 5 s timeouts (measured by the builder,
  2026-12-10; `TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas` runs with the session's timeouts since). Shorter needs shared
  locks for the queue's coalesced jobs or an insert-only change table for suites; left until a run at R-DEB-010's reference load
  shows a need (the reference environment, #101, is parked).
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
  job; a second time makes the image a cache entry of the runners); in shard c of 48514465934 the build of the OCI conformance
  suite could not verify `github.com/onsi/ginkgo/v2` at sum.golang.org ("stream error … INTERNAL_ERROR"; green on a rerun, a second
  time makes the conformance build a cache entry).
- **The runners' image lacks the browser libraries** of Firefox and WebKit, so the layout job falls back to apt (F-150, F-154) and
  an apt outage turns it red (again in 48324172976: `libcups2t64` answered 404 from security.ubuntu.com, green on a rerun). The fix
  is in the owner's runner image (`container-images`, his word per commit).

## 4 · Waiting for the owner

Decisions to present, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)), after deciding by his rules
whatever they already answer (his answers of 2026-12-09: [decisions.md](decisions.md#2026-12-09--the-security-gaps-of-2026-12-01-are-to-be-closed-and-the-open-questions-of-his-installation)):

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
- **The size of his runner pool**: one push fills the 24 self-hosted pods in 5 of 8 green runs, two pushes queue 47 min (measured
  2026-12-09 for the format readiness plan); its size is his runners' configuration, named to him, not built here.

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
