# Quader · What is open

Only what is open, as of 2027-01-02. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). What the product does not do or does not protect stands on its own
page: the gaps (`H-…`) of the [spec](../spec/README.md), and for security the [security pages](../security/README.md), which say
what is open. An item here names a gap only where the plan tracks it as work. The plans that are not built are in
[plans/](plans/README.md).

## 1 · Next, in this order

**No package of the run that closed the gaps is waiting to be built.** The last of it came with v0.443.0 and v0.443.1.
What is left are measurements and one run of the nightly workflow.

1. **The nightly workflow runs once in full.** "HA and Performance (nightly)" (`performance.yml`) is switched off since 2026-12-31
   ([decisions.md](decisions.md#2026-12-31--no-performance-tests-until-the-fixes-of-the-run-have-landed)). It is switched on
   again and runs every leg: the long high-availability sets, the upgrade, the Kubernetes versions, the set `alerts`, every
   format's client and the nightly fuzzing. The issues #65 to #68, #70, #71, #74 to #77 and #82 are read against that run. Each is
   closed with its link or gets a cause; a red leg is worked on as any red CI is. The issue of the vulnerability performance job
   closes after a run that holds V-4 by its median and V-5a
   ([Q-VULN-41210](../spec/vulnerability-scanning.md#q-vuln-41210--v-4-is-asserted-as-a-round-trip-and-a-median-and-its-p99-is-recorded)).
   The run also says whether the fuzz job of the stored format gains from a shorter time for shrinking an input
   (SRF-FUZZSHRINK-1).
2. **The measurements.** Each runs once and its numbers are written down; those that need a quiet host run beside no gate and no
   builder.

   | Measurement | The question |
   |---|---|
   | SRF-VULNTAILSHIFT-1 | The slowest publishes with the vulnerability check took about 2.6 ms until 2026-12-08 and 4.3 ms from 2026-12-17 (the p99 of quiet nights, which is recorded and gates nothing). Both ends are measured on one quiet host |
   | SRF-CLAMDMEMSLOTS-1 | How much memory `clamd` needs for each scan that runs at the same time, so that its container's limit can follow the setting ([H-5100](../security/malware-scanning.md#h-5100--an-archive-can-need-more-memory-than-clamd-has)) |
   | SRF-SCANNERLINE-1 | At one file the malware scanner wrote an error of its own to its log and went on. The file is found first, then the cause |
   | The index of the findings' search | What it costs for each finding written (55 to 95 µs so far), and what a very common search text costs ([H-4379](../security/vulnerability-scanning.md#h-4379--a-search-text-whose-trigrams-every-record-holds-reads-every-such-record)); `fastupdate` is the change to try |
   | An endpoint's cut of an RPM index | What its two statements cost where a remote holds very many packages |
   | SRF-RPMMOVEMEASURE-1 | What a change of an RPM repository's folder depth costs in a large repository: the check at the save, the move of the packages, and three cuts at once |

3. **Five small finds.** None of them is begun.
   - SRF-UISTATESCACHE-1: `make ui-states` fails now and then with a syntax error while it imports `web/init-compiler.js`, where
     the dependency cache is cold. The cause is to be found first.
   - SRF-DEADLOCKCOUNT-1: the test `TestR_SIG_012_TheWritersOfTheEpochAndTheJobsDoNotDeadlock` counts a deadlock that the
     transaction's own repetition resolves. Test code alone.
   - SRF-REFUSALAUDIT-2: the audit log.
   - SRF-SIGKEYSPERIOD-1: npm's signing keys and the collection document of Galaxy are revalidated at each job, though the page
     promises one fetch for each metadata period. They are to be asked for again only after the period, or where a stored
     signature names a key id that is not known.
   - The downloads screen says of a gated model that the upstream refused the repository's credentials, and names the missing
     acceptance of its conditions only in the details
     ([R-UI-299](../spec/api-and-ui.md#r-ui-299--a-failed-download-from-a-remote-says-why-with-its-technical-details-on-demand)).
4. **The list of keys in a backup.** The list, and the restore's check of it, still name retired keys under which nothing is
   sealed any more; only the keys a restore needs are to be asked for ("KEY-LIST soll in der nächsten Session umgesetzt werden",
   2026-12-23; [R-BAK-003](../spec/backup-and-restore.md#r-bak-003--manifest),
   [R-BAK-020](../spec/backup-and-restore.md#r-bak-020--restore-preconditions)). One question is open: whether the list names
   the active key while nothing is sealed under it.
5. **Development packages with a published advisory.** `ws`, `js-yaml` and `minimatch` in `web/`, and `cross-spawn` in the lock
   file at the root, which holds the release tools, are lifted. None of them is in code the product runs. To be decided with it:
   whether `test/e2e/clients`, which holds old reference clients on purpose, counts for the alerts.
6. **W-42, Microsoft updates for isolated Windows Servers** ([w42-plan.md](plans/w42-plan.md)). It starts on the owner's word
   alone. The models from Civitai ([civitai-plan.md](plans/civitai-plan.md)) are planned too and not begun.
7. **Clean-up:** old worktrees and local branches whose work is on `main` are removed.

## 2 · Open work

Small and known. None of it blocks a release; each is taken up when its file is next worked on, or when a client is seen that
needs it.

**Formats**

- PyPI: the page of `ddtrace` on pypi.org, the largest measured one, is at 47 % of both bounds of a PyPI page and grows with
  every release; beyond them it is refused
  ([Q-ARCH-1583](../spec/architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)).
- NuGet: a virtual repository with a member of protocol version 2 answers `404` for a `.nuspec` that it would have to read from
  that member. No client was seen asking for it.
- OCI: an image with more than 500 tags on Docker Hub shows no marks for signatures, attestations and SBOMs on the tab Upstream,
  because the list of tags it is read from names no digests.
- Debian: the commit step of a publish runs one at a time for each repository
  ([Q-ARCH-1118](../spec/architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)).
  On a starved host a few of 50 uploads at once met the limit of 5 seconds. It waits for a run at the reference load.
- Hex: a pipeline cannot publish with its workload identity
  ([H-4459](../spec/formats/hex.md#h-4459--publishing-with-a-workload-identity-is-not-served)).
- Cargo: a leading `sparse+` of an upstream's URL is refused instead of removed
  ([R-CARGO-015](../spec/formats/cargo.md#r-cargo-015--a-remote-reads-a-sparse-index-and-its-configjson)).
- npm: whether Yarn 4 takes a tarball URL that the external dependency rewrite changed waits for a release of Yarn
  ([R-NPM-034](../spec/formats/npm.md#r-npm-034--external-dependency-rewrite)).
- Every format that keeps the numbers of deleted versions keeps them for good. The question opens again with a package that has
  tens of thousands of them.

**Web interface and manual**

- Screens without a render of their own: the copy dialog of Conda and its refusals, a version of a remote RPM repository, an
  Ansible role, a Cargo and a Composer version, the settings of an OCI remote, three reasons of a cleanup run, and Conan's notes
  on trash and copy.
- A load that moves a walk's target is judged only where the pass asks for it
  ([H-4701](../spec/api-and-ui.md#h-4701--a-load-that-moves-a-walks-target-without-an-animation-is-judged-only-when-the-pass-asks-for-it)).
- The manual's Terraform page is close to its limit of 1,500 words: the next addition has to cut first.

**Pipeline, tests and pins**

- Renovate's pull requests for the charts of CloudNativePG, HAProxy Ingress and Envoy Gateway need the chart's SHA-256 set by hand.
- `kube-prometheus-stack` of the local profile stays on chart 92 until its operator is published for arm64 again (the reason
  stands at its rule in [renovate.json](../../renovate.json)).
- The `godebug` line of `go.mod` by which macOS keeps the platform's trust store goes away with Go 1.31; then it is decided anew
  ([Q-REPO-680](../spec/repositories-and-proxy.md#q-repo-680--the-system-roots-are-the-platforms-own-trust-store)).
- The chart's Gateway, its Service values and its extension points are held by rendered templates alone
  ([Q-HA-558](../spec/ha-and-helm.md#q-ha-558--the-charts-edge-and-extension-values-are-accepted-at-the-render-and-schema-tier)).
- The drain under load ([R-HA-059](../spec/ha-and-helm.md#r-ha-059--node-drain-without-outage)): the floor of 100 `npm ci` runs is
  tight on a starved night (a pause of 26 seconds in place of 32 is the proposed change), and its rule does not cover a neighbour
  on the runner that peaks inside the drain's window.
- A development machine that holds browsers of two Playwright versions can lose the older ones when the newer are installed: the
  newer version goes in place everywhere.

## 3 · Findings of tests and CI

Nothing is open but what the nightly's issues name (section 1). A failure that was seen once and has no cause stands in
[build-and-test.md](../developer/build-and-test.md#failures-seen-once); the second time it is a finding and gets a line here,
with its set, run, window and readings.

## 4 · Waiting for the owner

**An act of his**

- Ten further old branches on GitHub: their deletion is asked.
- A person on Windows for what nobody ran: nuget.exe and the .NET SDK on Windows, the checklist for Visual Studio 2022
  ([R-NUGET-027](../spec/formats/nuget.md#r-nuget-027--acceptance-test-suite)), and Visual Studio and WinDbg against the symbol
  server ([H-2855](../spec/formats/nuget.md#h-2855--visual-studio-and-windbg-were-not-run-against-the-symbol-server)).
- A Red Hat offline token with access to Automation Hub, for one run of the token exchange
  ([H-842](../spec/formats/ansible.md#h-842--the-hub-token-exchange-is-specified-from-documentation-and-never-run-against-the-service),
  [H-850](../spec/formats/ansible.md#h-850--each-replica-exchanges-the-refresh-token-for-itself)).
- The settings with which a release publishes Quader's Terraform provider: the variables `QUADER_URL` and
  `QUADER_TERRAFORM_REPOSITORY`, and a CI mapping ([releasing.md](../developer/releasing.md#secrets-and-settings)). Until then the
  release skips that step with a notice.
- An account with which VS Code itself can be run once against Quader; until then it is not offered
  ([R-VSX-005](../spec/formats/vsx.md#r-vsx-005--vs-code-itself-is-not-served)).
- A ruleset on `main` that requires the check `Test and Release`, with the administrators and the automation App on its bypass
  list. GitHub then merges Renovate's pull requests as soon as they are green; without it Renovate merges them itself, on Mondays
  alone ([releasing.md](../developer/releasing.md#renovate)).
- His word for a report to the Go project: the compiler of Go 1.27.5 crashed while the Conda format was built.
- The last readings of a CI runner that was evicted for its storage limit, and the log of the listener that lost its job: only the
  runners' cluster shows them.

**Questions to put to him, one at a time**

- The page "Anmeldung fehlgeschlagen" has no style: does it get the look of the other pages?
- Does the connection test of an identity provider show its stages, as the other tests do
  ([R-UI-288](../spec/api-and-ui.md#r-ui-288--a-connection-test-shows-its-stages))?
- Is `deploy/compose` attached to each release, with that release's tag and digest as its default?
- Does a status badge count a finding once, in place of once for each platform of an image?
- Does the light strip behind the badges' preview stay in the dark scheme, now that the badges have another look? He sees renders.
- Is **Scan everything again** pressed once, so that verdicts of an older model check are corrected at once and not at each
  file's next scan?
- Does he accept Anaconda's terms for one run of Anaconda's own build of conda 4.12.0?

**Later, by his word**

- The figures of the upload limits
  ([Q-LIM-27](../spec/usage-and-limits.md#q-lim-27--uploads-stay-under-package_write-in-enforce-until-the-upload-figures-exist)).
- The requests to npm, Inc. and Red Hat for their logos ([decisions.md](decisions.md#2026-11-20--format-logos)); the Helm logo
  rests on the Linux Foundation's terms alone
  ([H-3336](../spec/api-and-ui.md#h-3336--the-helm-logo-rests-on-the-linux-foundations-terms-alone)).
- Vulnerability checks for Ansible collections, which he reopens himself
  ([decisions.md](decisions.md#2026-11-25--ansible-collections-stay-not-checked-for-vulnerabilities)).
- A measurement against a second object store ("Machen wir ggf. später.", 2026-11-22: one run of `quader admin storage check`).
- A real Entra issuer for the CI provider connections ("Entra kann ich im Moment nicht bieten", 2026-12-05).
- The organization repositories of hex.pm ([Q-HEX-27](../spec/formats/hex.md#q-hex-27--organization-repositories-of-hexpm-deferred)),
  and a registry signature of Quader's own that `ovsx verify` checks
  ([R-SIG-044](../spec/signatures.md#r-sig-044--what-stage-2-signs-per-format)).

## Global features kept for later

By his word of 2026-12-06 ([decisions.md](decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first)): "Wir
dürfen sie nicht vergessen und kommen darauf zurück." None of them is begun; each is checked against `main` before it is planned.

- Webhooks with signed payloads, retries and a delivery log
  ([R-OPS-035](../spec/operations-and-observability.md#r-ops-035--event-outbox-and-dispatch) and the requirements after it).
- Configuration as code: repositories, policies and CI mappings in a declared document
  ([R-OPS-029](../spec/operations-and-observability.md#r-ops-029--configuration-as-code-document)). The Terraform provider covers a
  part of the need.
- Build metadata ([R-API-042](../spec/api-and-ui.md#r-api-042--build-information),
  [R-STOR-043](../spec/storage.md#r-stor-043--build-cleanup-policy-and-per-build-retention),
  [R-AUTHZ-027](../spec/authorization.md#r-authz-027--build-resources); the spec page `builds.md` is to be written).
- Notifications by mail ([R-OPS-033](../spec/operations-and-observability.md#r-ops-033--outgoing-mail)), with the invitation of a
  person who has never signed in ("Option c, aber erst später",
  [Q-UI-585](../spec/api-and-ui.md#q-ui-585--a-person-who-has-never-signed-in-is-not-found-and-the-field-says-so)).
- Curation policies at the remote's boundary, with a dry run and waivers (the spec page is to be written): a severity threshold
  ([Q-VULN-20](../spec/vulnerability-scanning.md#q-vuln-20--which-findings-block-a-download-and-who-sets-and-lifts-a-block)), a
  package's age, its install scripts, its licence and its project's health as conditions.
- A separate origin for package content in the browser
  ([R-ARCH-029](../spec/architecture.md#r-arch-029--optional-separate-content-origin),
  [R-HA-055](../spec/ha-and-helm.md#r-ha-055--optional-content-host-at-the-edge)).
- Caps of a repository beside the cleanup rules ("vielleicht sprechen wir ein andermal nochmal darüber",
  [Q-STOR-643](../spec/storage.md#q-stor-643--no-repository-caps-a-cleanup-rules-keepnewest-is-the-one-way-to-bound-versions)).
- The IDs of a GitLab group's subgroups, his "to be discussed"
  ([H-27](../spec/ci-federation.md#h-27--group-hierarchies-cannot-be-pinned-by-immutable-id), [FULL.md](FULL.md), M10).

## Comes back with the first stable release

- A gating job installs the chart into a fresh cluster with every scanner and the Bastion and waits for every pod to get ready
  (the owner, 2027-01-01: not now, since few checks before a release are wanted until version 1).

## Parked, pulled only when he names one

| # | What | Where |
|---|---|---|
| 31 | A second person for a change of permissions | [H-22](../spec/authorization.md#h-22--no-two-person-rule-for-permission-changes) |
| 33 | Encryption of the upload spool | [H-2](../spec/architecture.md#h-2--the-upload-spool-is-not-encrypted-by-quader) |
| 34 | A sandbox for the code that reads packages | [H-1](../spec/architecture.md#h-1--format-code-runs-in-process-without-isolation) |
| 37 | A cached NuGet package against the digest in its upstream's catalogue | [H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest) |
| 41 | Java archives in the image scan | [H-810](../security/image-scanning.md#h-810--java-archives-are-not-analysed) |
| 47 | An uploaded signing identity that only the worker can open | [H-1188](../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database) |
| 48 | Quader's attestation beside a remote's and a virtual repository's images | [H-1215](../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api) |
| 49 | An outside witness for the time of an attestation | [H-1189](../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim) |
| 50 | Signing keys in hardware | [H-1192](../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware) |
| 101 | The reference environment for the performance targets and the sizing profiles | [H-821](../spec/architecture.md#h-821--most-targets-of-r-arch-027-are-not-measured-because-the-reference-environment-does-not-exist), [H-803](../spec/ha-and-helm.md#h-803--the-sizing-profiles-are-not-measured) |
| 110 | The documentation that OCI, Debian and generic files carry, shown as documentation | [H-2081](../spec/api-and-ui.md#h-2081--documentation-that-belongs-to-oci-debian-and-generic-files-is-not-shown-as-documentation) |
| 118 | The further checks of Galaxy's own import | [H-2183](../spec/formats/ansible.md#h-2183--the-import-does-not-check-a-licence-against-spdx-the-sanity-ignore-files-or-the-execution-environments-files) |
| 127 | Description, homepage and relations of an upstream's Debian package | [H-2200](../spec/remote-curation.md#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations) |

His choices are of 2026-12-06 and, for 31, 37 and 118, of 2026-12-26
([decisions.md](decisions.md#2026-12-26--four-of-the-parked-gaps-are-built-three-stay-parked)). Everything of [FULL.md](FULL.md)
that is not built is parked too: parked is not decided ([rules.md](rules.md#5--decisions-and-the-owners-answers)).

## Not verified

What no test shows. Each needs a person, a real system, a public service or a decision to build a leg. Written down so that nobody
assumes it.

**Real systems and services**

- Windows clients and Visual Studio 2022 (section 4).
- CI federation in the tests against a real GitLab: they run against a double that was recorded from one
  ([Q-CI-25](../spec/ci-federation.md#q-ci-25--gitlabs-behaviour-is-validated-against-a-real-instance-the-tests-run-against-the-double)).
  The CI snippets of a Terraform repository in a real job of GitLab, GitHub or Bitbucket, and whether Bitbucket honours the
  entrypoint of the `hashicorp/terraform` image.
- SCIM against a live Entra ID or Okta, an endpoint that serves `scim` alone against either, and whether Entra's agent reaches an
  internal address.
- A managed Valkey ([H-2641](../spec/ha-and-helm.md#h-2641--no-test-runs-against-a-managed-valkey)).
- Ceph's answers when it is full; the capacity guard was shown against a MinIO-compatible store
  ([H-2422](../security/object-store-connections.md#h-2422--a-connections-capacity-is-the-operators-statement)).
- The real advisory feed: the tests use a double.
- A hardware key, a company's revocation list, newer cosign releases and hosted key services, and module sources on S3, Google
  Cloud Storage and Git hosts with a list of allowed addresses.
- What public services do under load or in rare cases: the limits of Docker Hub and of Chocolatey's feed, what Hugging Face
  answers for a deleted name, what Packagist does with a contact address, whether api.opentofu.org slows a single client down, and
  download.opensuse.org as an upstream.

**Clusters and replicas**

- A cluster of several real nodes; the tests run on kind.
- The backup's CronJob on its own schedule; a restore across releases and across major versions of PostgreSQL
  ([H-568](../spec/backup-and-restore.md#h-568--the-restore-across-releases-and-across-postgresql-major-versions-is-not-run-by-the-drill)).
- The negative sample of the drain rule (R-HA-059, rule 4).
- A restart by the liveness check, a scanner whose disk is full, new Alpine keys on two replicas, a replica of the role `api` at
  its memory limit, a file of several gigabytes read from the window, two replicas that fetch one file, a Bastion whose host
  moves, and first uploads beside a public channel, each on a cluster.
- The Docker Compose setup on amd64, and whether the local profile comes up within 15 minutes on a clean checkout.

**Clients**

- Real logins of `terraform`, `tofu` and `hf` through a Bastion, the logins of Yarn, and the Flutter SDK with a token.
- A zypper or dnf client that takes the key a remote offers.
- Anaconda's own build of conda 4.12.0; conda-forge's build ran.
- How many downloads at once Ollama, Mix, Gleam, llama.cpp, renv, pak and a Kubernetes node start
  ([R-LIM-041](../spec/usage-and-limits.md#r-lim-041--what-one-act-of-a-client-costs-in-transfers-and-how-a-person-reads-the-figure)).
- A policy bundle pushed with ORAS.

**Real files and sizes**

- The malware and the model check on a real PyTorch file of 1 GiB or more, a real DDUF file, an image with nested zips, a CRAN
  package for Windows and a Composer archive of a code host.
- Merged Conda indexes of the size of conda-forge, a Debian index that keeps every version, Alpine directories after years, and
  RPM's update and debug trees; names that differ in case alone, at a large scale.
- How many of AlmaLinux 8's packages are signed with a key that no shipped key verifies
  ([H-4173](../security/artifact-signatures.md#h-4173--almalinux-8s-packages-built-before-2024-carry-a-signature-no-shipped-key-verifies)).
- What only the code says and no run shows: the second read of an RPM index, and the lookup of a role whose files are fetched while
  it is removed.

**Screens**

- Most journeys are checked in the light scheme only. The theme Cold, and project icons, in Firefox and WebKit.
