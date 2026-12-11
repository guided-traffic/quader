# Quader · What is open

Only what is open, as of 2026-12-11. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

1. **Block L**, built since 2026-12-11 ([decisions.md](decisions.md#2026-12-11--block-l-starts-now)), Hugging Face first
   ([plan](plans/huggingface-plan.md), specified 2026-12-10, the owner's answers Q-HF-15 and Q-HF-16).
   - **In work:** HF-7 (the model card on the model's pages, the owner's wish of 2026-12-11). P-STOR, P-REPO, HF-6, HF-12 (the format
     and its remote, HF-1 and HF-2 as one package), HF-4 (the screens), HF-3 (the test upstream and the integration area) and HF-5 (the
     e2e leg with `hf` and llama.cpp, and the nightly set) landed on 2026-12-11; the owner's answers on what the model check counts as
     malware and on llama.cpp's token are in §4.
   - **In work beside it:** UI-HASH, a hash is a detail ([decisions.md](decisions.md#2026-12-11--a-hash-is-a-detail)): the rule in the
     spec, a render check that holds every screen to it, the screens that break it, a Hugging Face commit named by its branches and tags.
   - **Documentation of the formats** ([decisions.md](decisions.md#2026-12-11--a-models-card-a-modules-readme-and-a-providers-documentation)):
     TF-DOC (a module's README) in work; TF-PDOC (a provider's documentation published with it, the remote's fetch prepared) next, when a
     builder's slot is free.
   After Hugging Face, block B's order (generic remote and virtual, PyPI, Helm, OCI/Docker, Go, Maven). Each format is a phase: its spec page
   from its catalog page, FULL.md 🟡 then 🟢, one row in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.

## 2 · Open work

- **A two-platform provider version shows one platform's properties as the version's** (`terraform.os`, `arch` and `h1` of
  darwin/arm64 under "Set by Quader"): TF-4's `zipProperties` and the lead-file rule (Q-UI-1840) put them there; per-platform keys
  belong on the zip files only, so the version shows kind, namespace and type (the builder of TF-5, 2026-12-11).
- **The armored public key of the key panels scrolls sideways at 1440 px when opened** (16 px in English, 11 in German; Terraform's and
  Debian's panels have the same structure): one change for both, the armored key at full width below the table (the builder of TF-5,
  2026-12-11; measured with the disclosure closed, not rendered open).
- **A client case with an altered stored object** (Q-TF-38): built when the client-digest declaration of the zip route is built; until
  then an altered `SHA256SUMS.sig` is cut off by Quader's own download check before a client sees it.
- **A remote's provider version keeps its upstream's signature only as a fingerprint**
  ([H-3041](../security/terraform.md#h-3041--the-upstreams-signature-of-a-remotes-version-is-not-kept-as-a-signature-of-the-role-registry)):
  attaching it as a signature of the role `registry` (signatures.md R-SIG-002) would show it in the panel and let the signature gate
  judge it (the builder of TF-6, 2026-12-11).
- **A version restored from the trash after a key promotion is served under the retired key**
  ([H-3045](../security/terraform.md#h-3045--a-version-restored-from-the-trash-after-a-promotion-is-served-under-the-retired-key-until-a-reindex)):
  the restore should queue the version's reindex, which adds the primary key's signature (the builder of TF-9, 2026-12-11).
- **A restore of a backup older than a promotion brings the retired key back as primary**
  ([H-3044](../security/terraform.md#h-3044--a-restore-of-a-backup-older-than-a-promotion-brings-the-retired-key-back-as-primary)):
  the operator's restore runbook should say to repeat the rotation (the builder of TF-9, 2026-12-11).

- **A cleanup rule may remove the commit a stored branch or tag of a Hugging Face remote names**: the format has no
  `CleanupProtector`; one needs the stored refs through the data port and a new kind of protection, a contract change with its ADR. The
  remote fetches such a commit again (the builder of HF-12, 2026-12-11).
- **The format kit does not tell a probe of one file apart** from a probe of a whole version (the builder of HF-12, 2026-12-11).
- **Three text areas still scroll inside the page** (R-UI-215; seen in the renders of HF-4, 2026-12-11): "Mirror only these packages"
  (`mirror-settings.ts`, visibly on `repository-settings-deb-mirror`), the include and exclude patterns (`repository-fields.ts`, three
  rows fixed) and Debian's `upstreamKeys` (eight rows). One shared helper that sizes a text area to its content height, wrapped lines
  included, with `area-grow` so the render check `inner-scroll` reports them; the schema form's lists grow by line count since HF-4, and a
  long entry that wraps at 390 px would still scroll.
- **The creation form's API request (`pre.code-block`) scrolls sideways by 137 px at 1024 px**, for every format (seen in the renders of
  HF-4, 2026-12-11): the shared component wraps or contains it.
- **A file that starts like a pickle is walked as one** (`0x80` and a protocol 0 to 5): no model file and clean for ClamAV, it ends
  `unscannable` `model_unreadable` and is refused under the switch; how often that happens is to be measured on a real artifact corpus
  before the recognition is tightened (the builder of HF-6, 2026-12-11).
- **The model check holds a scanner slot on the call path until its walk ends**: a slow walk of a large pickle holds it; to be measured
  with one real file of several GB, as is the walk's throughput (the builder of HF-6, 2026-12-11).
- **A long file name breaks the file trail at 390 px** (the copy icon drops below its line; seen in the renders of HF-6, whose seed now
  uses a shorter name): a fix of the trail component.
- **`GET /api/v1/malware/blobs/{sha256}` carries neither `scanner` nor `modelCheck`**: the finds view names the model check's find only
  by its signature `Pickle.Import.…` (the builder of HF-6, 2026-12-11).

- **Owner's decision: a publish into an earlier member of a virtual repository under a version a later member already serves**
  ([H-3048](../security/terraform.md#h-3048--without-a-claim-a-later-publish-into-an-earlier-member-changes-a-module-versions-bytes-through-a-virtual-repository)):
  without a claim it changes the module's bytes behind that version number, and a module has no lock-file entry that would catch it;
  auto claim stays on by default (the builder of TF-8, 2026-12-11).
- **A virtual repository over two remote members may serve a module archive from the later member's cache**
  ([H-3049](../security/terraform.md#h-3049--over-two-remote-members-a-module-versions-archive-can-come-from-the-later-members-cache)):
  serve the archive from the member whose download answer named it, by the plan or by the member in the archive URL; a Q-TF decision
  (the builder of TF-8b, 2026-12-11).
- **A remote's module version list is filtered twice**: `remoteEntries` of `virtual.go` repeats the delivery rules of
  `remoteModuleVersions`; one shared function (the builder of TF-8b, 2026-12-11).
- **The helpers of the area `terraformvirtual` fail the parent test** (`mustPublish` calls the parent's `Fatalf` inside subtests): the
  helpers take the subtest's `t` (the builder of TF-8b, 2026-12-11).
- **A GitHub source with a subdirectory** (`git::https://github.com/<o>/<r>//<dir>?ref=…`) is passed through, not stored
  ([Q-TF-60](../spec/formats/terraform.md#q-tf-60--only-a-github-repository-at-one-ref-with-nothing-else-in-its-address-is-translated)):
  keeping the subdirectory in the stored archive's answer would cover the common layout of module monorepos (the builder of TF-7,
  2026-12-11). The translation was tested against the stub only; a real codeload.github.com archive was not fetched.

- **The marker's notice wraps the principal mid-word at 390 px** (`ci:gitlab-internal/provisioning:platform-infrastructure`): the
  notice should show the choice's name and keep the whole principal for the details (the builder of TFP-8, 2026-12-11).
- **An issuer named `new` or `provisioning` has no page of its own**: both addresses below the CI identity's pages are taken by a page
  (`new` already today); the server should refuse both names (the builder of TFP-2, 2026-12-11).

## 3 · Findings of tests and CI

- **The Hugging Face leg's minutes are derived** (about 9 from Terraform's leg of the same shape): the first CI leg and the first nightly
  replace them in `nightlyMinutes` and test-cost.md §17 (the builder of HF-5, 2026-12-11).
- **The UI layout checks are red since HF-4** (v0.253.0): the package list and the search show a Hugging Face model's latest version as
  its full commit hash, which does not wrap (`packages-other-project`, `packages-malware-mark`, `search-results-kind-package`); UI-HASH
  names a commit by its branches and tags and fixes them.
- **Every render pays at least five settles per state**: cutting one needs a full render pass first, compared with the dark picture
  taken at the light picture's height (the test builder, 2026-12-10).
- **A Debian publish's commit step runs one at a time per repository** (Q-ARCH-1118): 10 to 15 ms at normal load, 200 to 300 ms on a
  starved host; at host load 38 to 52, 5 or 6 of 50 parallel uploads still met the 5 s timeouts (measured by the builder,
  2026-12-10; `TestR_DEB_010_FiftyParallelUploadsThroughThreeReplicas` runs with the session's timeouts since). Shorter needs shared
  locks for the queue's coalesced jobs or an insert-only change table for suites; left until a run at R-DEB-010's reference load
  shows a need (the reference environment, #101, is parked).
- **The first publish's 503 `shadow_check_unavailable` and its clients** (the builder of Q-REPO-530, 2026-12-10): the Go e2e helpers
  and `ansible-galaxy` do not retry it (npm does); every e2e set waits until each replica reads a new repository, but not after a
  PATCH of an existing virtual repository's members (`vuln_env_test.go` `ensureRepo`). Nothing failed; if a leg fails with it, wait for
  the configuration version on every replica. The change log's epoch rows were not read against the step's locks (no deadlock seen).
- **The docs shot `cleanup-tab` fails on a UI instance older than a day**: the seed's cleanup rule ran once and scheduled two versions;
  on an instance that lives past its next daily run, a second run shows "Completed 0 versions scheduled" and the shot's fingerprint
  differs (seen twice on 2026-12-11, gone after `make ui-dev-down PURGE=1`; CI seeds each run fresh and is not touched). Its hour in the
  fingerprint read one `<time>` once where the committed shot reads two, cause not found. Fix: the render pins the rule's last run, or
  the lander purges an instance older than a day before the gate (the lander, 2026-12-11).
- **Measurements to repeat on a quiet host**: `TestMeasureUsedBy` (measured at load 43 to 45); `TestHeldDownloadCost` measured
  707 KiB against 704 once.
- **Seen once, watched for a recurrence** (report again with the name and the output): F-95, one Angular unit test of 1,080
  failed, its name not recorded; `npm ci` "Cannot find native binding" in the image job (not in 31 runs since); `e2e (bastion)`
  could not fetch `haproxy-ingress-0.16.3.tgz` from github.com (a second time makes the chart archives a cache entry);
  in shard c of 48266648520 `TestIdempotentCreate` (R-API-014: a connection waited 1601 ms on a lock, bound
  1.5 s); in `e2e (push)` of 48277011919 every test passed and `make dev-down` failed: the runner pod's Docker could not kill three
  kind node containers ("did not receive an exit event"; the pod is the job's alone, so nothing leaked); in layout part 2 of
  48280380299 the render `cli-login` as plain at 1024 px (`/ui/cli-login/expired-or-never-started`): the click on **Approve** timed out,
  the button "not stable" and then "detached from the DOM", so the form was drawn again under the click; `nuget vectors` of
  48295575506: the pull of the .NET SDK image from `mcr.microsoft.com` was reset by the peer ("connection reset by peer", a gating
  job; a second time makes the image a cache entry of the runners); in shard c of 48514465934 the build of the OCI conformance
  suite could not verify `github.com/onsi/ginkgo/v2` at sum.golang.org ("stream error … INTERNAL_ERROR"; green on a rerun, a second
  time makes the conformance build a cache entry); locally, `TestReplicas` of the area `server` under host load 23 to 47 (Postgres,
  Valkey and the store timed out together; green on the next run, the builder of TF-1, 2026-12-10); locally,
  `TestR_CI_003_AFetchHoldsNoTransactionOpen` of the area `ci` in an area run under load (green alone; if it recurs, its 15 s wait
  for the run's end is the place to look, the builder of TFP-7, 2026-12-11); locally, the render `admin-ci-mapping-terraform` timed
  out once in the gate under load (9.3 s alone, the lander, 2026-12-11).
- **The runners' image lacks the browser libraries** of Firefox and WebKit, so the layout job falls back to apt (F-150, F-154) and
  an apt outage turns it red (again in 48324172976: `libcups2t64` answered 404 from security.ubuntu.com, green on a rerun). The fix
  is in the owner's runner image (`container-images`, his word per commit).

## 4 · Waiting for the owner

Decisions to present, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)), after deciding by his rules
whatever they already answer (his answers of 2026-12-09: [decisions.md](decisions.md#2026-12-09--the-security-gaps-of-2026-12-01-are-to-be-closed-and-the-open-questions-of-his-installation)):

- **What the model check counts as malware** (asked 2026-12-11; [R-MAL-044](../spec/malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)):
  as built, every import outside the list makes a file `infected`, refused with or without the switch and alerted as malware, which
  will hit transformers' `training_args.bin`, Lightning checkpoints and scikit-learn joblib files. Recommended: (a) imports that run
  code (`os`, `posix`, `nt`, `subprocess`, `builtins.eval`/`exec`/`__import__`, `runpy`, `importlib`, `socket`, …) stay `infected`,
  any other unknown import is `unscannable` under the switch; (b) as built; (c) the list widened by known library classes.
- **llama.cpp and a repository that is not public** (asked 2026-12-11;
  [H-3068](../spec/formats/huggingface.md#h-3068--llamacpp-sends-no-quader-token-so-it-reads-only-a-public-repository)): llama.cpp sends
  `HF_TOKEN` only in the Hub's form (`hf_` and 37 to 256 letters and digits) and drops a Quader token, so `llama-cli -hf` reads only a
  public repository. Recommended: (b) Quader accepts its own token in a Hub spelling on the format's routes (`qdr_pat_<rest>` as
  `hf_qdrpat<rest>`, the same token and checksum, the setup's snippet prints it); (a) as built, the guide names `hf download` and
  `llama-cli -m`; (c) a pull request to llama.cpp that sends any token to a custom endpoint.
- **Who may tag a release that publishes the provider** ([H-3034](../spec/terraform-provider.md#h-3034--whoever-may-create-a-release-tag-in-the-github-repository-publishes-a-provider-into-the-installation)): once the release's mapping
  exists, whoever may push a `v*` tag and publish a release decides the binary the pipelines run with their provisioning token. The
  builder of TFP-6 recommends a tag ruleset on `v*` that only the release App may create, and the mapping's `ref_protected: true` in
  place of `allow_unprotected_refs` (a repository setting: his word).
- **A CI job for Windows clients** (the stack under the Windows subsystem for Linux, half a day to a day and a half, hosted
  runners) is not built without his word.

Acts only he can do:

- **The provider's publish to his installation** (TFP-6; until then the release job attaches the files to the GitHub release and
  skips the publish with a notice): the Actions variables `QUADER_URL` and `QUADER_TERRAFORM_REPOSITORY` (`<project>/<repository>`);
  in his installation a CI issuer of kind `github` (`https://token.actions.githubusercontent.com`), a local Terraform repository and a
  mapping that grants `deploy` on it to the release job of `build.yml` on a `v*` tag (the conditions are in
  [releasing.md](../developer/releasing.md#secrets-and-settings)). The issuer can come from his Helm values, which the lander prepares
  in his Flux checkout on his word.
- **A Hugging Face account for one live probe** of the answers the spec marks [NV] (formats/huggingface.md): whether a gated model the
  account has not accepted answers 401 or 403, and whether a private model answers 401 `RepoNotFound` anonymously. The test upstream
  answers by the spec's choice (the builder of HF-3, 2026-12-11).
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
- The CI snippets of a Terraform repository in a real GitLab, GitHub or Bitbucket job (the tests parse the YAML and prove the CI
  token's read through the grant in integration); whether Bitbucket honours the entrypoint of the `hashicorp/terraform` image, which
  GitLab's snippet clears.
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
