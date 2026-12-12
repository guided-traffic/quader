# Quader · What is open

Only what is open, as of 2026-12-12. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

1. **Block L**, built since 2026-12-11 ([decisions.md](decisions.md#2026-12-11--block-l-starts-now)): Hugging Face L1 landed in full on
   2026-12-11 (FULL.md L1 🟢), the OCI model artifacts L4 on 2026-12-12 (FULL.md L4 🟢). L2 (Ollama) and L4 (OCI model artifacts) are in this session's scope
   ([decisions.md](decisions.md#2026-12-11--ollama-and-oci-model-artifacts-in-this-session)); L3 and block B wait for the owner's word.
   - **L2 · Ollama, planned on 2026-12-12** ([plans/ollama-plan.md](plans/ollama-plan.md), [formats/ollama.md](../spec/formats/ollama.md);
     no question for the owner): ten packages, 37 builder-days, aligned with L4 (one session bound of 150 GiB, R-STOR-117; a large fill
     staged in the object store, R-STOR-118; the facts block, R-UI-287, all built in L4). OL-1 (the format's frame, a local repository
     that takes Ollama's pushes), OL-P1 to OL-P3 (the bound `/v2/`, the Ollama key and its signed token request, the grants of
     registry tokens), OL-3 (the remote of registry.ollama.ai and Hugging Face's Ollama view), OL-2 (pushes and pulls through the
     bound host), OL-4 (the virtual class), OL-7 (deletion and restore) and OL-5 (the screens, setup, guide and the user's Ollama keys)
     landed on 2026-12-12. **In work:** OL-6 (the e2e set, the client image and the leg), the last package of L2.
   - MAL-MC2 landed on 2026-12-11: only what is malicious is `infected` (the model check's rule, the owner's answer of 2026-12-11).
   - **A hash is a detail** ([decisions.md](decisions.md#2026-12-11--a-hash-is-a-detail)): UI-HASH landed on 2026-12-11
     ([R-UI-283](../spec/api-and-ui.md#r-ui-283--a-hash-is-a-detail), the render check `hash-primary`, a Hugging Face commit named
     by its branches and tags); UI-HASH2 (keys, stored blobs, builds and audit entries named in a person's words, H-3074 closed, the
     render check without exemptions) and HF-LATEST (a model's Latest is the commit its default branch names, H-3073 closed) landed
     on 2026-12-11.
   - **Documentation of the formats** ([decisions.md](decisions.md#2026-12-11--a-models-card-a-modules-readme-and-a-providers-documentation)):
     TF-DOC (a module's README), HF-7 (a model's card) and TF-PDOC (a provider's documentation published with it) landed on
     2026-12-11; the remote's fetch of a provider's documentation (R-TF-024) is specified and not built.
   - HF-TOK landed on 2026-12-11: llama.cpp reads a private repository with a Quader token in the Hub's spelling (H-3068 closed).
   After Hugging Face, block B's order (generic remote and virtual, PyPI, Helm, OCI/Docker, Go, Maven). Each format is a phase: its spec page
   from its catalog page, FULL.md 🟡 then 🟢, one row in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.

## 2 · Open work

- **A replica's staged fills are bounded only by its fetch slots**
  ([H-3171](../security/upload-sessions.md#h-3171--the-staged-bytes-of-fills-are-bounded-by-the-fetch-slots-and-the-remotes-limits-not-per-caller)):
  since a fill above one part is staged in the object store (R-STOR-118), the spool no longer bounds it; 256 slots per replica times
  each remote's limit do. A cap on concurrent large fills, per replica or per caller (the builder of OM-P2, 2026-12-12).
- **The list of the format contract's optional interfaces in [architecture.md](../spec/architecture.md) is behind the code**: it says
  twenty-two and names 25, while `Capabilities` and `RemoteCaps` hold more (`ImageScanned`, the spellers, `Deprecations`, `Signatures`,
  `Catalogue`, `VersionProbe` among them). One recount against `formats.go` and `remote.go` (the builder of OM-P2, 2026-12-12).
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
- **A failing model card marks the whole background download failed**: a card's non-404 failure fails and retries the row after the
  client's files are stored; a per-file "optional" flag on `formats.Path` would count it as refused (an engine change; the builder of
  HF-7, 2026-12-11).
- **Relative images inside a model card are lost**: link such an image to the stored file of the same commit through the renderer's
  linked mode (the builder of HF-7, 2026-12-11).
- **A module's submodule and example READMEs are not shown**, the inputs and outputs table needs an HCL parser, and a README's code
  blocks scroll sideways at 390 px (the builder of TF-DOC, 2026-12-11).
- **The support bundle's grep pattern lacks a token in the Hub's spelling** (`hf_qdr…`, operations-and-observability.md): the log
  scrubber already covers it; add it with the next observability change (the builder of HF-TOK, 2026-12-11).
- **The pages of a provider's documentation count against no quota**
  ([H-3084](../security/terraform.md#h-3084--the-pages-of-a-providers-documentation-are-not-counted-against-the-repositorys-quota)):
  count `octet_length(body)` into the repository's usage before a remote writes sets (the builder of TF-PDOC, 2026-12-11).
- **A search by a provider's resource name** (Q-TF-82) needs the package search to check the wiki permission (R-AUTHZ-034), which
  Ansible's documentation search needs too (the builder of TF-PDOC, 2026-12-11).
- **A compressed joblib file is judged by ClamAV alone**: the model check reads no zlib, gzip or lzma joblib container (the builder of
  MAL-MC2, 2026-12-11).
- **A stacked audit item's fingerprint button drops to its own line at 390 px** under a wrapped name (`quader-parts-text` is
  inline-block): readable, for a style pass (the builder of UI-HASH2, 2026-12-11).
- **`findName` of `malware-find-words.ts` repeats the wording "Part of image"** that `fileWords` of `blob-name.ts` now holds: switch
  it to `fileWords` (the builder of UI-HASH2, 2026-12-11).
- **A model opened in a repository's list shows only its held size** ("19.3 KiB"), not "held of declared" as the model's page does:
  that list asks without `include=declaredSize` (the builder of HF-SORT, 2026-12-12).
- **The Bastion names and dates no commit of a Hugging Face model**: its version list carries no `committedAt` and no refs, so its
  list opens on Fetched; a package of its own (the builder of HF-SORT, 2026-12-12).
- **The image guide's sections for Helm read Podman's text** (the builder of OM-4, 2026-12-12; not checked here).
- **A tensor push's declared length is not read at its start**
  ([H-3206](../spec/formats/ollama.md#h-3206--a-tensor-pushs-declared-length-is-not-read-at-its-start)): an upload session takes no
  declared length when it starts, so the bound of R-STOR-117 refuses the first `PATCH` that crosses it and the parts below are sent and
  staged first. A declared length on `UploadSessions.Start`, a platform package (the builder of OL-2, 2026-12-12).
- **The 413 of a session's bound names the bound but not the configuration key that raises it**, which R-OLL-010 asks for: one line
  in the platform's message (the builder of OL-2, 2026-12-12).
- **The shadowing check of an Ollama remote asks for the tag `latest`**
  ([H-3214](../spec/formats/ollama.md#h-3214--the-shadowing-check-does-not-see-a-remotes-model-without-latest)): the upstreams
  list no tags, so a model without `latest` is not seen and a writer of the virtual repository's deploy target may shadow it. A probe
  of the tag the push names (the builder of OL-4, 2026-12-12).
- **An Ollama remote's tags are not listed on the package screens**
  ([H-3210](../spec/formats/ollama.md#h-3210--a-remotes-tags-are-not-listed-on-the-package-screens)): a remote's tag is no package
  version, so a model fetched through a remote has no page. A view of the remote's tags beside `oci_remote_tags`, a package of its own
  (the builder of OL-5, 2026-12-12).
- **The upload sessions' error codes are named for OCI** (`CodeOCI*` of `internal/errs/codes.go`) though every format that takes
  sessions answers them; Ollama maps them to its own. One rename to neutral `CodeUpload*` codes (the builder of OL-1, 2026-12-12).
- **The system repository `scanner-trivy` is described as "Image scanning database"**, `scanner-grype` as "Image scanning database
  (Grype)": the tool's name belongs in both (CLAUDE.md, a unit that runs a tool carries its name; seen in the render of the project
  upstream, 2026-12-12).
- **`digest_mismatch` of an image scan shows as its raw code** with no sentence on the vulnerability screens (so on `main` before
  VULN-GRYPE; the builder of VULN-GRYPE, 2026-12-12).
- **The "no database" banner says the task imports "every six hours"** also when the database comes from a local repository the
  operator fills (the builder of VULN-GRYPE, 2026-12-12).
- **`markDeprecated` of the package suggestions takes the order's latest version, not a format's named one** (HF-LATEST's hook):
  harmless while Hugging Face has no deprecations; route it through `namedLatest` when a format with the hook gains them (the builder of
  HF-LATEST, 2026-12-11).

## 3 · Findings of tests and CI

- **`TestProtocol` of the area `oci` answered 503 "the database is not available"** once under a machine load of about 40 (the builder of
  OM-5, 2026-12-12; it passed on the next run): watched in CI.
- **`TestR_OCI_040_AConfigurationLeftUnreadIsDescribedFromWhatTheRepositoryHolds` waits 60 s for the run of the task `describe`**, which
  did not end in time once in the landing gate of OM-4/OM-5 at a load of about 100 (the area `oci` took 537 s against 100 s; the test
  passed alone in 37 s on the same tree, 2026-12-12): watched in CI; if it recurs, the wait follows the job's own state, not a clock.
- **The Hugging Face nightly set's minutes are derived** (about 9 from Terraform's leg of the same shape; the push leg measured 7 min 47 s
  in CI on 2026-12-11, its client images 1 min 52 s): the first nightly replaces them in `nightlyMinutes` and test-cost.md §17.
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
  kind node containers ("did not receive an exit event"; the pod is the job's alone, so nothing leaked); `nuget vectors` of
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
whatever they already answer (his answers of 2026-12-09: [decisions.md](decisions.md#2026-12-09--the-security-gaps-of-2026-12-01-are-to-be-closed-and-the-open-questions-of-his-installation)): none open since his answers
of 2026-12-11.

Acts only he can do:

- **Once, if he wants it at once: "Scan everything again"** in the administration of his installation. A model file that the model
  check's earlier list marked `infected` is corrected by its next scan, at the latest after `rescan_cycle` (30 days); MAL-MC2 adds no
  migration of stored verdicts, by the pre-alpha rule.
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
