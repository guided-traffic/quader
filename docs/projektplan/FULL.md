# Quader · Full product plan after the beta

**Status:** ⚪ not started · 🟡 in progress or partly done · 🟢 done
**Last updated:** 2026-12-13

Everything that goes beyond the beta release in [the roadmap](../coverage/roadmap.md): the beta phase, the remaining
registry types, and platform features. Releases after the beta are cut by Semantic Release from the
commits on `main`, as before it; no block or milestone has a version number expected beforehand, and
Quader stays on major version 0 until the owner decides otherwise
([ADR-124](../decisions.md#adr-124--releases-stay-on-major-version-0)). Order and scope follow the
[roadmap](../coverage/roadmap.md); per-feature detail is in the [feature catalog](../features/README.md)
and, once written, in the [spec](../spec/README.md).

Every registry needs **integration tests** (protocol over HTTP against PostgreSQL, Valkey with
Sentinel and S3 in containers, plus the format conformance kit) and **e2e tests** (its real clients
against Quader deployed by the Helm chart on several replicas, through local, remote and virtual
repositories) before it counts as done.

## Where we are

| Block | Content | Status |
|---|---|---|
| [A · Beta phase](#a--beta-phase) | Beta feedback, upgrade path, import tooling, user documentation | 🟡 |
| [T · Terraform for provisioning Quader](#t--terraform-for-provisioning-quader-before-block-l) | **Before block L** (owner, 2026-12-10): Quader's Terraform provider and module, and the Terraform/OpenTofu registry they are installed from |🟢 |
| [L · Local LLM models](#l--local-llm-models-first-after-the-beta-features) | **The first topic after the beta features** (owner, 2026-11-28): Hugging Face, Ollama, OCI model artifacts | 🟡 |
| [B · Registries after the beta](#b--registries-after-the-beta-p1) | Ansible Galaxy first, then, after block L, generic, PyPI, Helm, OCI/Docker, Go, Maven | 🟡 |
| [C · Platform features](#c--platform-features-p1) | npm/NuGet completion, retention, search, webhooks, identity breadth, HA breadth, curation | 🟡 |
| [D · Further registries](#d--further-registries-p2) | 37 more registry types | ⚪ |
| [E · Further platform work](#e--further-platform-work-p2) | Replication, query language, more storage back ends, … | ⚪ |
| [F · Later](#f--later) | Federation, distribution, license scanning and SBOMs | ⚪ |
| [G · Beyond the catalog](#g--beyond-the-catalog) | Signing and provenance, quotas, cache pre-warming, … | ⚪ |

---

## A · Beta phase

- ⚪ Beta feedback collected, triaged and worked off
- ⚪ Upgrade path from the beta to the next releases tested (rolling upgrade, data kept)
- 🟢 Import tooling: copy existing packages from the registries Quader replaces into Quader ([import.md](../spec/import.md), R-IMP-001 to R-IMP-009): `quader admin import` for npm, NuGet and Ansible Galaxy, with integration tests; the e2e rows are dropped (an imported version is a published version, RS-9 of [rest-plan.md](plans/rest-plan.md))
- 🟢 User documentation: getting started, client setup per registry, administration, backup and restore, operations runbook ([docs/manual](../manual/README.md))
- ⚪ The release that closes the beta phase (cut by Semantic Release)

## T · Terraform for provisioning Quader (before block L)

By the owner's decision of 2026-12-10 ([decisions.md](decisions.md#2026-12-10--block-t-is-built-now)):
a CI pipeline provisions a Quader installation's configuration with Terraform or OpenTofu, and gets the provider and the team's
modules from a Quader repository. Specified and planned on 2026-12-10 and built since that day.

- 🟢 **T1 · Quader's Terraform provider and module** ([terraform-provider.md](../spec/terraform-provider.md), built 2026-12-10 to
  2026-12-11): projects, members, repositories, policies and CI mappings with their data sources; signed in with a token or as the
  pipeline an administrator chooses in the admin area (R-CI-040); the module `quader-project` and the provisioning job per CI kind; the
  marker of what a pipeline writes; the release builds the provider with each Quader release and publishes it to the installation's own
  Terraform repository once its settings are in place; the Helm values lead and lock, Terraform covers more, marks what it writes and
  locks nothing. Evidence: the integration area `tfprovider` (Terraform, and OpenTofu nightly), `TestR_TFP_012_TheProvisioningSnippetOfEachKind`,
  `TestR_TFP_002_TheReleaseFilesAreWhatTheUploadAccepts`.
- 🟢 **T2 · The Terraform/OpenTofu registry format** ([formats/terraform.md](../spec/formats/terraform.md), built 2026-12-10 to
  2026-12-11): local modules and providers with discovery on a bound host, the repository's signing key and its rotation, the download
  grant; remotes of registry.terraform.io and registry.opentofu.org (providers through the network mirror, each version verified;
  modules, a GitHub source kept as a stored archive); virtual repositories over local and remote members. Evidence: the e2e set
  `terraform` (Terraform 1.5.7, the newest Terraform and the newest OpenTofu), the integration areas `terraformlocal`, `terraformremote`
  and `terraformvirtual`. The pipeline's state lives in an `s3` bucket beside Quader.

## L · Local LLM models (first after the beta features)

Block T comes before it (owner, 2026-12-10). By the owner's decision of 2026-11-28 the first topic after the beta features, before
every other block below: Quader keeps and
serves the models that local LLM tools load. The research behind each point (the clients read in their sources on 2026-11-27, live
reads of the public endpoints, what is verified and what is inferred): [llm-models.md](llm-models.md).

**What the tools load.** Two weight formats carry nearly all of it: **GGUF**, one self-contained file per model or quantisation
(Ollama, LM Studio, Jan, GPT4All, llama.cpp, LocalAI, llamafile, KoboldCpp), and **safetensors** with its side files
(`config.json`, the tokenizer, the chat template; transformers, vLLM, SGLang). Apple's MLX, GPTQ, AWQ, EXL2 and EXL3 are safetensors
with a quantisation block; PyTorch pickles, ONNX and OpenVINO are minor. For a repository they are large opaque files addressed by
SHA-256: what decides the work is the distribution protocol, not the file format. One GGUF reached through Hugging Face, Ollama and
OCI has the same SHA-256 and is stored once.

In the order of reach per unit of work:

- 🟢 **L1 · Hugging Face, remote, the read path without Xet** ([formats/huggingface.md](../spec/formats/huggingface.md), built
  2026-12-11): a remote of the Hub's read API (model info, tree, refs, `resolve` with the Hub's headers) for GGUF, safetensors, MLX and
  ONNX alike, every file up to 50 GB without Xet, verified against its commit's listing; one variable (`HF_ENDPOINT`) points `hf`,
  huggingface_hub, transformers, vLLM, llama.cpp and mlx_lm at Quader; a gated model is read with the remote's one account and, once
  stored, Quader's permissions alone decide (Q-HF-15); Quader's own model check beside ClamAV (R-MAL-044); the model's pages with its
  commits, files and model card. Evidence: the integration area `huggingfaceremote`, the e2e set `huggingface` (`hf` and llama.cpp),
  the renders of the format. Ollama's view of the Hub is an Ollama remote's preset (L2, Q-HF-59); local and virtual repositories
  and Xet are L3; datasets are the format's second repository type, planned in
  [huggingface-datasets-plan.md](plans/huggingface-datasets-plan.md) (Q-HF-137).
- 🟢 **L2 · Ollama, a format of its own on the platform's registry services** ([formats/ollama.md](../spec/formats/ollama.md),
  specified 2026-12-11, built 2026-12-12): local, remote and virtual repositories; the remote's presets
  `registry.ollama.ai` and Hugging Face's GGUF view (hf.co builds an Ollama `/v2/` from GGUF repositories on the fly, and Quader passes it
  through). It stands on the blob store, upload sessions, the remote engine, the token service and grants, which are the platform's; it
  reads its manifests itself, as a format imports no sibling's code (ADR-380). Not a mode of the OCI format, because five things differ,
  each read again in Ollama's code on 2026-12-11: names of exactly `host/namespace/model:tag` on a host root, compared without case; the
  token handshake signed with the Ollama server's ed25519 key (a user registers that key's public half); a blob `GET` whose `Location`
  must authorize the whole download (Ollama sends up to 16 ranges to one URL, without `Authorization`); Ollama's own list type, whose
  children carry no size, and layer media types (`application/vnd.ollama.image.model` and others); and an upstream without a tags list.
  Ollama has no mirror setting: a host bound to the repository is the only way in, and where that host resolves to an address that is
  not public the Ollama server needs `HTTPS_PROXY` (the setup screen says so). Models of 40 to 400 GB: a push is bounded by the session
  bound L4 builds (150 GiB, R-STOR-117); a remote's fill above one part is staged in the object store, as L4 builds it (R-STOR-118).
- 🟢 **L3 · Hugging Face, local and virtual** ([formats/huggingface.md](../spec/formats/huggingface.md) R-HF-020 to R-HF-039,
  specified 2026-12-13, built 2026-12-14 by FC-11 to FC-20 and FC-44 to FC-46 of [formats-completion-plan.md](plans/formats-completion-plan.md)),
  to keep own fine-tunes: the upload API (preupload, the NDJSON commit, the LFS batch), the Xet write path, branches and tags,
  removal; the Xet read path of both classes lifts the 50 GB limit. Evidence: the integration areas `huggingfacelocal` and
  `huggingfacevirtual`, the e2e case `TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual` (`hf upload` by
  LFS and by Xet, a branch, a tag, a Xet download, a virtual), the renders of R-HF-037. Datasets are planned apart
  ([huggingface-datasets-plan.md](plans/huggingface-datasets-plan.md)).
- 🟢 **L4 · OCI model artifacts in the existing OCI format, no new format** ([formats/oci.md, "Model
  artifacts"](../spec/formats/oci.md#model-artifacts), specified 2026-12-11, built 2026-12-12):
  Docker Model Runner's own packaging (`application/vnd.docker.ai.*`), CNCF ModelPack (`vnd.cncf.model.*`; `modctl`'s releases still
  write the first names `vnd.cnai.model.*`; Docker Hub's `ai/` namespace ships both packagings, GGUF included), KitOps ModelKit and ORAS
  artifacts; KServe modelcars and RamaLama's `car` and `raw` are images and stay images. The OCI format stored them already; L4 added:
  a model known as a model, never as an image (a Docker model and an ORAS file had been taken for images and their
  vulnerability scan failed); a session bound of its own, 150 GiB (the most 10,000 parts of 16 MiB hold, rounded down, so Ollama's
  `qwen3:235b` of 132 GiB passes too), and a fill above one part staged in the object store instead of the
  spool (`storage.upload.max_size` is 10 GiB, Docker Hub's `ai/gpt-oss:120b-f16` one layer of 65 GB); the model check through a tar
  layer, KitOps' default; a model's facts, files and clients on the screens; Model Runner (`dmr`) as the one model client of the e2e set,
  `kit`, `modctl` and `oras` by fixtures. Model Runner signs in to a Quader on a private network only from v1.2.11 (its realm guard).
- ⚪ **L5 · Plain files: the generic format as it is,** for llamafile, KoboldCpp, `llama.cpp -mu`, and the files sideloaded into
  LM Studio, Jan and GPT4All.
- ⚪ **L6 · ModelScope only on demand** (its own API, `MODELSCOPE_ENDPOINT`; it matters in China and as a source for vLLM and NIM).

**For every package:** model files are tens of gigabytes, so range requests and resume (every client uses them; Ollama 16 parallel
ranges of one URL, `huggingface_hub` and llama.cpp `bytes=n-` with a mandatory `206`), a spool per replica of at least the largest
file times the concurrent transfers, and the malware scan: a weight file above 1 GiB cannot be split and is `unscannable` today; the
meaningful check for model files is a scan of the imports of pickle files (`.bin`, `.pt`, `.pkl`), as the Hugging Face Hub does.
Tests as for every format (CLAUDE.md "Tests stay runnable"): model-sized payloads are no test data; size is tested once, where it is
the point.

**Not reachable, and not built:** LM Studio, Jan and GPT4All download from huggingface.co inside their own applications, ignore
`HF_ENDPOINT` and have no mirror or proxy setting; Quader reaches them only through files sideloaded by hand (`lms import`). No format
for Kaggle (it cannot be mirrored), the NGC command line (no override; NIM is reached through Hugging Face), PyTorch Hub, TF Hub,
MLflow and Triton.

## B · Registries after the beta (P1)

Each registry: spec page → implementation → integration tests → e2e tests → client setup in the UI.
Ansible Galaxy goes first because it replaces a system the owner runs today. Block L comes before the rest of
this block (owner, 2026-11-28). The other orders follow the
[roadmap's format order](../coverage/roadmap.md#p1-format-expansion-order).

### F0 · Ansible Galaxy (replaces the existing Galaxy)
- 🟢 Spec page [formats/ansible.md](../spec/formats/ansible.md) ([catalog](../features/formats/ansible.md))
- 🟢 Local: publish (multipart or raw body, import tasks) and install of collections, immutability and tombstones, reindex, the package screens; integration area `ansiblelocal`. Roles only through remote and virtual repositories (Q-ANS-6)
- 🟢 Remote: proxy of the public Galaxy: pull-through of collections (paged version lists, the announced digest verified, the identity inside the archive checked) and of roles by translation from allowed hosts, the mirror of the collections the patterns select (Q-ANS-52); integration areas `ansibleremote` and `mirror`. 🟡 The Automation Hub's token exchange (Q-ANS-51), also for the mirror's listing, is tested against the stub realm only (H-842)
- 🟢 Virtual: one endpoint for internal and public content: merged version lists, first match, publish through the deploy target, versions a path grant hides stay hidden through the virtual repository; integration area `ansiblevirtual`
- 🟢 Authentication with Quader tokens: `ansible.cfg` with the token variable, `--token` with `--server`, Basic, and netrc for roles (R-ANS-006, Q-ANS-54); e2e row `Auth` on both clients
- 🟢 Migration of the content of the existing Galaxy instance: `quader admin import ansible` for collections, integration-tested against the stub and run against the owner's galaxy_ng on 2026-11-11: the dry run, then the copy of its 3 collections and 7 versions into `test/galaxy` of the owner's installation (0 conflicts, 0 failures), and `ansible-galaxy` 2.21 installed two of them from there
- 🟢 Integration tests: `ansiblelocal`, `ansibleremote`, `ansiblevirtual`, the mirror rows of `mirror`, the importer, the conformance kit for all three classes, against the counting stub `test/ansiblestub`
- 🟢 E2E tests: the set `ansible` with ansible-core 2.17.14 and 2.21.6 (collection publish and install, `requirements.yml`, `role install`, digest refusal, pasted snippets, Valkey stopped, virtual and mirror rows) passed on kind on 2026-11-10, 67 tests and subtests, and the CI leg `e2e (ansible)` ran green on the push of 47f5df19 (Test and Release 42902356913). One name with versions in both a local and a remote member is not run with the real clients (H-868)
- 🟢 Client setup instructions in the UI: the setup page offers `ansible-galaxy` with eight snippets, the guide per class, the repository screens with import tasks and tombstones; journey `20-ansible`

### F1 · Generic files: remote and virtual
- 🟢 Spec page [formats/generic.md](../spec/formats/generic.md) extended (2026-12-12), the plan in [plans/generic-plan.md](plans/generic-plan.md)
- 🟢 Remote: proxy any HTTP file source; Virtual: one path over several repositories, members of every format (built on 2026-12-12)
- 🟢 Integration tests: the areas `genericremote` and `genericvirtual`, the platform's cases in `files`, `virtual` and `repository`
- 🟢 No e2e leg, decided on 2026-12-12 (Q-GENERIC-34): curl shows nothing on kind that the integration areas do not; a fill shared by many clients is the remote engine's, tested once for every format

### F2 · PyPI (Python)
- 🟢 Spec page [formats/pypi.md](../spec/formats/pypi.md) (2026-12-12), the plan in [plans/pypi-plan.md](plans/pypi-plan.md)
- 🟢 Local, remote (pypi.org), virtual; simple index (HTML and JSON); attestations kept and served as provenance (PEP 740), npm's
  provenance held to its repository (built 2026-12-12, with **Published from** in the signature details)
- 🟢 Clients: pip, Twine, Poetry, uv (`TestR_PYPI_019_FourClients`)
- 🟢 Integration tests (`pypilocal`, `pypiremote`, `pypivirtual`)
- 🟢 E2E tests: install and publish with pip, Twine, Poetry and uv through local, remote and virtual repositories (the set `pypi`)

### F3 · Helm charts (index-based repositories)
- 🟢 Spec page `formats/helm.md` (specified on 2026-12-12, [helm-plan.md](plans/helm-plan.md))
- 🟢 Local, remote, virtual; merged `index.yaml`; provenance files; the screens, the setup and the guide (built 2026-12-12; HELM-10
  open: a virtual's first push over an unread remote)
- 🟢 Integration tests (`helmlocal`, `helmremote`, `helmvirtual`)
- 🟢 E2E tests: `helm repo add`, `helm cm-push`, `helm pull --verify` and `helm template` through local, remote and virtual repositories
  (the set `helm`; `helm push` of Helm itself speaks only OCI, which is F5's, and the install is `helm template`, Q-HELM-37)

### F4 · OCI and Docker (container images)
- 🟢 Spec page `formats/oci.md` (one format `oci` for Docker and OCI content, Q-OCI-1 and Q-OCI-2), with the contracts, schema and format of WP0
- 🟢 Registry API under `/v2/` (all four categories of the distribution specification, conformance suite v1.1.1), token service, chunked uploads across replicas
- 🟢 Local, remote (Docker Hub and other registries; `pullThrough` and `mirror`), virtual; multi-architecture images; referrers; deletion and the sweep of unreferenced blobs; the Docker Engine mirror of a bound host
- 🟢 Clients: Docker CLI with Buildx multi-platform push, Podman and Kubernetes pulls; ORAS (R-OCI-050); Cosign beyond referrers
  (R-SIG-023 to R-SIG-027), a second signature by the tag scheme with `deploy` (R-OCI-055, OC-2); BuildKit registry caches of both
  forms, kind `build-cache`, never scanned (R-OCI-053, OC-1 and OC-3)
- 🟢 WebAssembly modules as OCI artifacts (the CNCF layout with `wkg`, wasm-to-oci's artifacts recognised: R-OCI-054, OC-3)
- 🟢 Image vulnerability scanning: operating-system and language packages inside images (Trivy in client mode in a worker job), with the findings, report and blocking of beta phase 6 ([vulnerability-scanning.md](../spec/vulnerability-scanning.md#images))
- 🟢 Integration tests (protocol over HTTP across three replicas, the counting stub registry, the conformance suite)
- 🟢 E2E tests: push and pull with Docker and Podman through local, remote (both modes) and virtual repositories on several replicas, an upload interrupted by a drain (nightly set `oci-long`), a mirror pass on n replicas, the closing set `oci-closing` (Valkey stopped, Docker Hub read-only)
- 🟢 Labels and layer history (R-OCI-040); tag caps settled by the owner's Q-STOR-643 (none; a cleanup rule's `keepNewest`)
- 🟢 The exposure adapter (R-OCI-057, OC-6: tags by globs and ranges, a digest by what reaches it; a Bastion serves the format since
  2026-11-22); foreign layers by media type only (Q-OCI-315, OC-1)
- 🟢 A tag's earlier images (R-OCI-058, OC-7: listed on the tag's version page, pullable by digest while kept)
- 🟢 Promotion as the platform's copy of a version (R-STOR-119, OC-P2, OC-8: with M8's
  copy and move, the owner's answer of 2026-12-12; built in M8-P3 and M8-4 of [m8-plan.md](plans/m8-plan.md)); not offered: tag resolution by push time (Q-OCI-316) and labels as properties (Q-OCI-317)

### F5 · Helm charts stored as OCI artifacts
- 🟢 Chart artifact type on top of F4: stored and shown read-only (R-OCI-042), its readers shared with Helm (OC-P1); its **Images** and
  **Provenance**, the provenance checked as the publisher's signature, also of a remote's chart (R-OCI-060, OC-4, OC-9)
- 🟢 Integration tests (the area `oci`)
- 🟢 E2E tests: `helm push` and `helm install oci://…` through a virtual repository (one case in the set `oci`, OC-5)

### F6 · Go modules
- 🟢 Spec page `formats/go.md` (specified on 2026-12-13, [go-plan.md](plans/go-plan.md))
- 🟢 Module proxy protocol (`@v/list`, `@latest`, `.info`, `.mod`, `.zip`); the local upload path (a module zip's `PUT`, `/files/`) and its
  delete; the remote of proxy.golang.org with the checksum database relayed (R-GO-014); the virtual; the screens and the setup (GO-1 to
  GO-11)
- 🟢 Integration tests (the areas `golocal`, `goremote`, `govirtual`)
- 🟢 E2E tests: the set `go`, the go command through a local, a remote of the Go module proxy test upstream and a virtual over both (GO-10)
- 🟢 An explicit path list for the leg in `.github/scripts/e2e-legs.sh` (GO-10)

### F7 · Maven (with Gradle basics)
- 🟢 Spec page `formats/maven.md` (specified on 2026-12-13, [maven-plan.md](plans/maven-plan.md))
- 🟢 Releases and timestamped snapshots, `maven-metadata.xml` computed from the stored versions, checksum files; the Maven 2 layout only;
  the remote with Maven Central's presets and a mirror, the virtual, the exposure, the sweep of superseded snapshot builds, the screens
  and the setup of Maven and Gradle (MVN-P1, MVN-1 to MVN-10); promotion and the copy built with M8 (R-MVN-025, R-MVN-011, M8-5 of [m8-plan.md](plans/m8-plan.md))
- 🟢 Integration tests (the areas `mavenlocal`, `mavenremote`, `mavenvirtual`)
- 🟢 E2E tests: the set `maven`, `mvn deploy` and resolution with Maven and Gradle through a local, a remote of the Maven repository test
  upstream and a virtual over both (MVN-11)

## C · Platform features (P1)

Milestones of the [roadmap](../coverage/roadmap.md#p1-platform-milestones); they can run in
parallel.

### M6 · npm and NuGet completion
- 🟢 `npm login` (web and legacy flows), `npm search`, deprecate, single-version documents
- 🟡 npm audit forwarding to the upstream as an opt-in (Quader answers audits from its own advisory data from beta phase 6), external dependency rewrite, metadata recalculation, upload without the npm client (built) — open: R-NPM-034, R-NPM-035, planned in [formats-completion-plan.md](plans/formats-completion-plan.md)
- 🟢 Further upstream registries with their own credentials
- 🟢 NuGet autocomplete, symbol server and symbol proxy
- 🟡 NuGet vulnerability information passed through from the upstream and in registrations (Quader's own `VulnerabilityInfo` ships in beta phase 6), embedded icon, license and README, metadata reindex — open: R-NUGET-023's `upstream` mode, R-VULN-032
- ⚪ Revisit pnpm 11 and 12 unpublishing through a virtual repository (Q-NPM-49 point 5): whether a write through a virtual repository may accept the merge's _rev for packages only the deployment target holds
- 🟡 Integration and e2e tests extended for every addition — for what is built

### M7 · Storage lifecycle and retention
- 🟢 Cleanup and retention policies with dry run
- 🟢 Storage accounting and quotas
- 🟡 Cleanup of unused cached remote content; trash can — open: the trash screens (M8-P5 of [m8-plan.md](plans/m8-plan.md)); the trash, its restore and its permanent removal are built (R-STOR-022, R-STOR-023)

### M8 · Content operations and search
- 🟡 Copy, move and properties on files and packages — open: `Register`'s requirement (M8-P6 of [m8-plan.md](plans/m8-plan.md)); every format's copier is built (M8-2 to M8-12); the API (R-STOR-019, R-API-027), the dialog (R-UI-013) and npm's, OCI's and NuGet's copiers are built
- 🟢 Checksum files, folder listings, chunked upload sessions
- 🟡 Search API and search in the UI (R-API-028, R-UI-015) — open: the `property` filter

### M9 · Automation and integration
- ⚪ Webhooks with signed payloads, retries and delivery log
- ⚪ Configuration as code (declarative repositories, policies, CI mappings)
- ⚪ Build metadata (spec page to write)
- ⚪ Notifications
- ⚪ Invitation by e-mail of a person who has never signed in, from the field that chooses a person (the owner's decision of
  2026-11-20 at W-12: "Option c, aber erst später"). It needs what Quader does not have: sending mail (SMTP). Until then the
  field says that a person can be found after their first sign-in
  ([Q-UI-585](../spec/api-and-ui.md#q-ui-585--a-person-who-has-never-signed-in-is-not-found-and-the-field-says-so))

### M10 · Identity, access and CI breadth
- 🟢 SCIM provisioning of users and groups; auto-join groups; deactivation of dormant users
- 🟢 Further administrator roles: security administrator, repository and webhook administrators (the auditor is in the beta, owner 2026-11-02)
- 🟢 Delegated administration: delegated policy and CI-mapping management (projects moved into the beta as [phase 5a](../coverage/roadmap.md#after-the-beta-p1), owner 2026-11-02)
- 🟢 Token rotation and last-used tracking; browser login handoff for other command-line tools
- 🟡 Further CI identity providers: GitHub Actions and generic OIDC issuers; CI setup snippets — open: a delegated mapping's snippet (R-CI-027)
- 🟡 npm trusted publishing and provenance from CI — open: the token exchange (R-NPM-022)
- ⚪ **To be discussed with the owner, not decided:** resolving a GitLab group's ID to the IDs of its subgroups, so a
  mapping can pin a whole group by immutable ID (GitLab's ID tokens carry only the direct namespace's ID, H-27, observed on
  GitLab 19.0.1). Parked by the owner on 2026-11-02, explicitly without confirming that it is built. His first thought:
  each Quader user would have to bring their own GitLab token for it, because a lookup with a credential of Quader's own
  could show a user groups and projects that the user cannot see in GitLab. Until then the beta pins groups by a list of
  `namespace_id`s or, on a self-managed instance, by a path glob ([ci-pipelines.md](../manual/use/ci-pipelines.md#give-a-group-read-access))

### M11 · HA and deployment breadth
- 🟢 Worker pools: further splits of the worker role by job queue
- 🟢 Valkey primary-endpoint mode (managed Valkey without Sentinel access)
- ⚪ Separate origin for package content in the browser
- 🟢 Restore that reuses an existing blob store
- 🟢 Container installation without Kubernetes (documented, not HA)

### M12 · Upstream curation
- ⚪ Curation policies at the remote-repository boundary: vulnerable and too-new versions, dry run, waivers, compliant-version fallback (spec page to write); blocking of malicious versions, blocks set in triage and the advisory data source ship in beta phase 6, and a policy-based severity threshold, which the beta does not have, may come here ([Q-VULN-20](../spec/vulnerability-scanning.md#q-vuln-20--which-findings-block-a-download-and-who-sets-and-lifts-a-block))
- 🟡 Further risk facts for curation (licenses, end of life, project health); curation audit — built: end of life in the grade (R-VULN-056), the curation audit; open: the facts as curation conditions

### M13 · Quader Bastion

Moved into the beta as [phase 5b](../coverage/roadmap.md#after-the-beta-p1) (owner, 2026-11-02).

## D · Further registries (P2)

Order within the families follows the [roadmap](../coverage/roadmap.md#p2-breadth). Every row needs
all four columns green.

| Registry | Spec page | Implementation | Integration tests | E2E tests |
|---|---|---|---|---|
| NuGet v2 (OData; also Chocolatey, PowerShell): a second protocol of the format `nuget` | 🟢 [formats/nuget.md](../spec/formats/nuget.md) R-NUGET-040 to R-NUGET-052, [nuget2-plan.md](plans/nuget2-plan.md) | 🟢 local, remote, virtual ([nuget.md](../developer/nuget.md)) | 🟢 `nuget` | 🟢 set `nuget` (PowerShell and Chocolatey), CI job `e2e-nuget` ([e2e.md](../developer/e2e.md#the-nuget-tests)) |
| sbt (the Maven layout; a client of the format `maven`) | 🟢 [formats/maven.md](../spec/formats/maven.md) R-MVN-027 to R-MVN-031, [sbt-plan.md](plans/sbt-plan.md) | 🟢 local, remote, virtual of the format `maven` ([maven.md](../developer/maven.md)) | 🟢 `mavenlocal`, `mavenremote` | 🟢 sbt's case in the set `maven`, CI job `e2e-maven` ([e2e.md](../developer/e2e.md#the-maven-tests)) |
| Gradle (rest), Ivy: later, by the owner's choice of 2026-12-18 | ⚪ | ⚪ | ⚪ | ⚪ |
| Eclipse P2 (remote) | ⚪ | ⚪ | ⚪ | ⚪ |
| Model-serving containers, NVIDIA NIM (remote) | ⚪ | ⚪ | ⚪ | ⚪ |
| Cargo (Rust) | 🟢 [formats/cargo.md](../spec/formats/cargo.md), [cargo-plan.md](plans/cargo-plan.md) | 🟢 local, remote, virtual ([cargo.md](../developer/cargo.md)); not built: R-CARGO-015's removal of a leading `sparse+` | 🟢 `cargolocal`, `cargoremote`, `cargovirtual` | 🟢 set `cargo`, CI job `e2e-cargo` ([e2e.md](../developer/e2e.md#the-cargo-tests)) |
| RubyGems | 🟢 [formats/rubygems.md](../spec/formats/rubygems.md), [rubygems-plan.md](plans/rubygems-plan.md) | 🟢 local, remote, virtual ([rubygems.md](../developer/rubygems.md)) | 🟢 `rubygemslocal`, `rubygemsremote`, `rubygemsvirtual` | 🟢 set `rubygems`, CI job `e2e-rubygems` ([e2e.md](../developer/e2e.md#the-rubygems-tests)) |
| Terraform / OpenTofu registry (modules, providers): moved to [block T](#t--terraform-for-provisioning-quader-before-block-l) | 🟡 | ⚪ | ⚪ | ⚪ |
| PHP Composer | 🟢 [formats/composer.md](../spec/formats/composer.md), [composer-plan.md](plans/composer-plan.md) | 🟢 local, remote, virtual ([composer.md](../developer/composer.md)) | 🟢 `composerlocal`, `composerremote`, `composervirtual` | 🟢 set `composer`, CI job `e2e-composer` ([e2e.md](../developer/e2e.md#the-composer-tests)) |
| Conan (C/C++) | 🟡 [formats/conan.md](../spec/formats/conan.md), [conan-plan.md](plans/conan-plan.md) | ⚪ | ⚪ | ⚪ |
| Conda | 🟢 [formats/conda.md](../spec/formats/conda.md), [conda-plan.md](plans/conda-plan.md) | 🟢 local, remote, virtual ([conda.md](../developer/conda.md)) | 🟢 `condalocal`, `condaremote`, `condavirtual` | 🟢 set `conda`, CI job `e2e-conda` ([e2e.md](../developer/e2e.md#the-conda-tests)) |
| Dart / Flutter pub | 🟢 [formats/pub.md](../spec/formats/pub.md), [pub-plan.md](plans/pub-plan.md) | 🟡 local, remote, virtual ([pub.md](../developer/pub.md)); open: PUB-10, PUB-11 | 🟢 `publocal`, `pubremote`, `pubvirtual` | ⚪ |
| Hex (Elixir) | 🟢 [formats/hex.md](../spec/formats/hex.md), [hex-plan.md](plans/hex-plan.md) | ⚪ | ⚪ | ⚪ |
| Swift: later, by the owner's choice of 2026-12-18 (no central public registry to proxy) | ⚪ | ⚪ | ⚪ | ⚪ |
| CRAN (R) | 🟢 [formats/cran.md](../spec/formats/cran.md), [cran-plan.md](plans/cran-plan.md) | ⚪ | ⚪ | ⚪ |
| LuaRocks | ⚪ | ⚪ | ⚪ | ⚪ |
| Puppet | ⚪ | ⚪ | ⚪ | ⚪ |
| Chef | ⚪ | ⚪ | ⚪ | ⚪ |
| CocoaPods | ⚪ | ⚪ | ⚪ | ⚪ |
| Bower | ⚪ | ⚪ | ⚪ | ⚪ |
| Debian / APT repositories (Debian and Ubuntu; apt, apt-get) | 🟢 [formats/debian.md](../spec/formats/debian.md) | 🟢 local, remote (`pullThrough`, `mirror`), virtual ([deb.md](../developer/deb.md)) | 🟢 `deblocal`, `debkeys`, `debremote`, `debvirtual`, the Debian files of `mirror`, `querybudget`, `postgres`, `itempublish`; the conformance kit with no skip | 🟢 set `deb`, CI job `e2e-deb` ([e2e.md](../developer/e2e.md#the-debian-tests)) |
| RPM | 🟢 [formats/rpm.md](../spec/formats/rpm.md), [rpm-plan.md](plans/rpm-plan.md) | 🟢 local, remote, virtual ([rpm.md](../developer/rpm.md)) | 🟢 `rpmlocal`, `rpmremote`, `rpmvirtual` | 🟢 set `rpm`, CI job `e2e-rpm` ([e2e.md](../developer/e2e.md#the-rpm-tests)) |
| Alpine Linux and OpenWrt (apk) | 🟢 [formats/alpine.md](../spec/formats/alpine.md), [apk-plan.md](plans/apk-plan.md) | 🟢 local, remote, virtual ([apk.md](../developer/apk.md)) | 🟢 `apklocal`, `apkremote`, `apkvirtual` | 🟢 set `apk`, CI job `e2e-apk` ([e2e.md](../developer/e2e.md#the-apk-tests)) |
| Opkg (Yocto's ipk feeds; OpenWrt moved to apk with 25.12, so the owner's list of 2026-12-17 took Cargo in its place) | ⚪ | ⚪ | ⚪ | ⚪ |
| Hugging Face datasets (the Hub API of [block L](#l--local-llm-models-first-after-the-beta-features), the format's second repository type) | 🟡 [formats/huggingface.md](../spec/formats/huggingface.md) R-HF-040 to R-HF-051, [huggingface-datasets-plan.md](plans/huggingface-datasets-plan.md) | ⚪ | ⚪ | ⚪ |
| VS Code compatible extension galleries (remote, local, virtual; VSCodium, code-server, Kiro, Devin Desktop, Theia; not VS Code itself, not Cursor) | 🟢 [formats/vsx.md](../spec/formats/vsx.md), [vsx-plan.md](plans/vsx-plan.md) | ⚪ | ⚪ | ⚪ |
| JetBrains IDE plugins (remote) | ⚪ | ⚪ | ⚪ | ⚪ |
| AI agent plugins (Claude Code, Cursor, Codex, VS Code) | ⚪ | ⚪ | ⚪ | ⚪ |
| AI agent packages (APM) | ⚪ | ⚪ | ⚪ | ⚪ |
| Agent skills | ⚪ | ⚪ | ⚪ | ⚪ |
| Vagrant | ⚪ | ⚪ | ⚪ | ⚪ |
| Nix: deduplicated at least as well as Attic, by the owner's word of 2026-12-20 ([decisions.md](decisions.md#2026-12-20--a-nix-registry-deduplicates-at-least-as-well-as-attic)) | ⚪ | ⚪ | ⚪ | ⚪ |
| Bazel modules | ⚪ | ⚪ | ⚪ | ⚪ |

- Debian / APT: built — local, remote (`pullThrough` and `mirror`) and virtual repositories; uploads with suites and components;
  indexes built by a job as signed snapshots served by hash; a signing key per repository with co-signing rotation, imported keys and a
  restore that withholds keys instead of reviving or erasing them; remotes that pass upstream releases through, verify them against
  `deb.upstreamKeys` and never store an older one; the mirror of named suites, components and architectures; virtual repositories that
  merge verified member releases and re-sign; vulnerability matching by the source package in the release of a suite's codename
  (Q-DEB-149); the screens with **Upload package**, the setup and the guides; clients Debian 13 and 12, Ubuntu 24.04 and 22.04.
  Evidence: [deb.md](../developer/deb.md#what-is-built-and-what-is-not). Stays: local source packages, snapshots, debug-symbol and
  installer packages, `dput`, translations and `Contents` for local and virtual repositories, mirrors of flat archives, `Valid-Until` on
  Quader's own releases, keys in a key service, copy and move, exposure rules and nested virtual
  repositories (debian.md, Deferred; a Bastion serves the format since 2026-11-22, by the owner's decision that a
  Bastion serves every format); the nightly set `deb-long`, the Debian pass beside clients and under a drain in the e2e sets, a build
  trigger on a change of claims (H-725) and the metric `quader_deb_remote_parse_total`.

## E · Further platform work (P2)

- ⚪ Push and pull replication between installations
- ⚪ Query language for files, packages and properties
- 🟢 Delivery of large downloads by signed links of the object store, a switch of the installation (the owner's decision of
  2026-11-22; [R-STOR-014](../spec/storage.md#r-stor-014--delivery-by-signed-links-of-the-object-store-the-installations-switch), `internal/downloadlinks`)
- 🟢 Several object store connections with a reconciliation between them and a scrub that repairs (the owner's decision of 2026-11-22;
  [storage.md](../spec/storage.md#several-object-store-connections) R-STOR-050 to R-STOR-063, `internal/blob/connections.go`)
- 🟢 Client-side encryption of the stored content in a format of Quader's own, per connection, with the key ring as the root, a
  storage key per connection and a data key per object (the owner's decisions of 2026-11-22, which replace the import decided on
  2026-11-06; specified on 2026-11-22: [storage.md](../spec/storage.md#encryption-of-stored-content) R-STOR-048, R-STOR-075 to
  R-STOR-091; `internal/blob/blobcrypt`)
- ⚪ Further storage back ends (Google Cloud Storage, Azure Blob Storage), sharding over several buckets
- ⚪ Email notice of expiring tokens
- ⚪ TLS from the edge proxy to the pods
- ⚪ Read-only queries on PostgreSQL standbys
- ⚪ Worker autoscaling on queue depth
- ⚪ Repository export and import
- ⚪ Build promotion
- ⚪ Further curation conditions (licenses, waiver workflow)
- ⚪ `CI_JOB_TOKEN` fallback for pipelines that cannot use ID tokens (only on demand)

## F · Later

- ⚪ Federation of repositories across sites, active-active across sites
- ⚪ Release sets, distribution to edge instances, lifecycle stages, evidence
- ⚪ License scanning and compliance, SBOM generation and export, content analyses (secrets, applicability), scan policies and scopes, on top of the advisory matching of beta phase 6
- ⚪ Machine-learning model repositories with a proprietary SDK client
- ⚪ OSTree hosting, TUF-signed metadata, checksum database for hosted Go modules

## G · Beyond the catalog

Selected from [beyond-baseline.md](../features/beyond-baseline.md):

- ⚪ Minimum release age for remote repositories, per format after npm (VS Code extensions: a setting of the remote, 7 days in the field, by the owner's choice of 2026-12-20, [formats/vsx.md](../spec/formats/vsx.md) R-VSX-022)
- ⚪ Referrers (signatures, SBOMs) through remote and virtual OCI repositories: what is left of it is part of the
  first stage of signatures on artifacts ([signatures.md](../spec/signatures.md))
- ⚪ Provider presets for more CI systems
- ⚪ Per-tenant quotas
- ⚪ Kubernetes service-account token trust
- ⚪ Cache pre-warming from lockfiles and SBOMs
- ⚪ SBOM attachment store
- 🟡 Signature and provenance gates (Sigstore, Notary Project, SLSA): a gate per repository on a verified signature is
  decided by the owner (2026-11-21) as the third stage of signatures on artifacts and specified since that day; its
  three packages (the gate at the download, its releases, previews and API, its screens) are built (2026-11-22)
  ([signatures.md](../spec/signatures.md)); provenance levels stay parked
- ⚪ JSR through its npm compatibility layer
