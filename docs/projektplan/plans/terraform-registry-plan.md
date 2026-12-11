# Terraform registry · phase plan · base `main` at `4c8c1271d`

> **State (2026-12-11):** phase A (TF-1 to TF-5: the bound-host paths, the download grant, the format with local modules, local providers with the repository's signing key, the client surface with the e2e set `terraform`) landed; TF-9 (key rotation) is built and lands next; TF-6 and TF-7 are building, TF-7 on TF-6's remote class; TF-8 follows them. Phase A (TF-1 to TF-5) is what the provisioning pipeline needs; phase B (TF-6 to
> TF-9) completes the format; both go before Hugging Face (the owner, 2026-12-10). The pipeline's state lives in an `s3` bucket beside
> Quader ([below](#8--the-owners-answers)). The specification is [formats/terraform.md](../../spec/formats/terraform.md); its platform parts are
> [endpoints.md](../../spec/endpoints.md) R-EP-021, Q-EP-100 and Q-EP-101.

For the orchestrator. The owner's decision of 2026-12-10: "Ich habe festgestellt, dass wir für unseren Quader noch ein Terraform
Module/Provider brauchen um damit die provisionierung über die Pipeline laufen kann. Dafür müssen wir neben dem Provider/Module an sich
aber auch die Registry dafür aufbauen. Das werden wir noch vor hugging face u.ä. einschieben." Quader's own provider and modules are
built beside this (`docs/spec/terraform-provider.md`, landed 2026-12-11); this plan is the
registry they are fetched from. Marks: [V] read or measured, [I] derived. Builder-days are [I] throughout.

## 1 · What the pipeline needs

A job of the provisioning pipeline runs `terraform init` (or `tofu init`) against a configuration that names
`quader.example.com/<ns>/quader` as a provider and `quader.example.com/<ns>/<module>/<system>` as modules. For that, Quader has to:

| Step of `init` | What Quader answers | Requirement | Package |
|---|---|---|---|
| Discovery on the host of the address | `/.well-known/terraform.json` of the repository the host is bound to | R-TF-002 | TF-1, TF-3 |
| Module versions, download, archive | the module protocol; the archive URL carries a grant | R-TF-005, R-EP-021 | TF-2, TF-3 |
| Provider versions, download answer, zip, `SHA256SUMS`, signature | the provider protocol; the repository's key signs | R-TF-007, R-TF-008 | TF-4 |
| The token | `TF_TOKEN_<host>` from the job's exchange; Bearer on the API, grants on the files | R-TF-009 | TF-2, TF-5 |

Publishing the provider and the modules is a `curl` of the release directory and of an archive (R-TF-004, R-TF-006), from the provider's
own release pipeline.

**How `init` gets the provider and the modules with the job's short-lived token** (the coordinator's question of 2026-12-10): the job
exchanges its OIDC ID token at its start (R-CI-007; the snippet of R-CI-027 sets `QUADER_TOKEN`) and then exports
`TF_TOKEN_<host>="$QUADER_TOKEN"`, the host with `.` written `_` and `-` written `__` [V: both clients' `collectCredentialsFromEnv`].
Terraform (1.2 and later) and OpenTofu read the variable in every process, so a token minted at the job's start works without a file
and without a credentials helper; a credentials helper is **not** needed. They send it as `Authorization: Bearer` to discovery, the
version lists and the download answers; the files those answers name are fetched without a credential [V: both clients' source], which
is why their URLs carry the download grant (R-EP-021), bound to the same token. A job longer than the token's life (15 minutes by
default, R-CI-016) exchanges again before its next client command; a GitLab job presents the same ID token, valid until the job
timeout. Only a host with a port other than 443 needs the `credentials "<host>:<port>"` block of a CLI configuration file instead,
because the variable's name cannot carry a port. The mapping that issues the token needs `read` on the bound repository; which pipeline
may provision, and its other rights, is the provider plan's design.

## 2 · Packages

| ID | Content | Requirements | Builder-days [I] | Depends on | Needed by the provider's first pipeline |
|---|---|---|---:|---|---|
| TF-6 | Remote providers: network mirror, fill and verification, presets, catalogue, probes, held versions, purger, `test/terraformstub` | R-TF-015, R-TF-016, R-TF-018, R-TF-019 (providers) | 5 | TF-4 | no |
| TF-7 | Remote modules: protocol through a remote, GitHub location to cached archive | R-TF-017, R-TF-019 (modules) | 3 | TF-6 (its stub and its remote class: a remote module needs the class's adapter, catalogue, canon and kit fixtures, the builder of TF-7, 2026-12-11) | no |
| TF-8 | Virtual repositories | R-TF-020 | 3 | TF-6, TF-7 | no |
| TF-9 | Key rotation and the re-sign job | R-TF-021 | 1 | TF-4 | no |

Phase A: TF-1 to TF-5, about 14 builder-days. Phase B: TF-6 to TF-9, about 12. If the provider is published only to the public
registries and Quader merely caches it, TF-6 replaces TF-4 among the "needed" packages; the provider plan decides where it publishes.

## 3 · Each package

### TF-6 to TF-9 · Phase B

- TF-6: the mirror routes, the fill with verification (Q-TF-14), stored upstream documents, held versions, `Descriptor.Probes`,
  `Catalogue`, `VersionCanon`, `DownloadUnit` (`DownloadUnitFile`), the purger in `internal/backup/fixup`, the presets, `test/terraformstub`
  on `test/stubkit` (discovery, both protocols, a release host, a codeload route, a counting mode); integration area `terraformremote`
  (shard c), about 40 to 60 s; the e2e set's mirror case.
- TF-7: the module protocol through a remote, the GitHub location translation (Q-TF-12); unit tables, one e2e case.
- TF-8: the virtual class, merge, the mirror's dispatch by host, uploads to the deploy target; integration area `terraformvirtual`
  (shard d), about 20 to 40 s.
- TF-9: the `next` key, the re-sign job, promotion; one integration test in `terraformlocal`, about 10 s. The provider reindex
  (R-TF-011, partly built: `terraform-reindex` reads module archives only) comes with it, because re-signing needs the rotation's key
  logic (the builder of TF-4, 2026-12-11).

## 4 · Order and parallelism (at most four builders)

| Days [I] | Builder 1 | Builder 2 | Builder 3 |
|---|---|---|---|
| 0 to 2 | TF-1 (landed) | TF-2 (landed) | TF-3 (landed) |
| 2 to 4 | TF-4 (landed) | TF-5 (client images, e2e set, snippets) | — |
| 4 to 8 | — | TF-5 (provider cases, TF-4 landed) | — |
| 8 to 13 | TF-6 | TF-9 | TF-7 (after TF-6's stub) |
| 13 to 16 | TF-8 | — | — |

Phase A ends after about 8 working days with three builders [I]; a fourth adds nothing there, because TF-3 and TF-4 are one chain on one
format package. Phase B takes about 8 more. The provider plan's packages can run beside phase A from its first day; its pipeline's first
green run needs TF-1 to TF-4 landed and is proved by TF-5's leg.

## 5 · Reused or new, along the checklist of [How to add a format](../../developer/formats.md#how-to-add-a-format)

| Step | Reused as it is [V] | New |
|---|---|---|
| 1 Spec page and README row | — | written with this plan |
| 2 Format package | `formats.Base`, `formats.MatchRoutes`, `Register`'s checks, `untrusted.NewZip` and `untrusted.NewTarGz`, multipart as NuGet's push | the format's routes and documents; the provider zip limits |
| 2 Bound host | the binding's configuration (`internal/config/endpoints.go`: `host_roots`, the main host accepted by `resolveEndpoint`), `httpserver.ReservedWellKnownPrefix` | `BoundPrefixes` declared, `BoundRepository` per format (TF-1) |
| 2 Signatures | `internal/openpgp`: `DetachSign`, `VerifyDetached`, `ParseSecret` (RSA ≥ 3072 already accepted) | an RSA generator (`Generate` makes EdDSALegacy only) |
| 2 Remote requirements (TF-6) | the remote engine, probes, catalogue, version canon, held versions, the purger registry | the format's adapters |
| 3 Side tables | the data port, `formatPorts`, the stored-secret key ring (`secrets.KeyRing.Seal`) | `tf_*` tables, `tf_signing_keys` |
| 4 to 5 Registration, OpenAPI | `all.go`, the `FormatName` enum | one entry each |
| 6 Kit, setup, guide, integration areas | `formattest.Run`, kit check 8, the shard rule of Q-ARCH-565 | templates, guide, areas `terraformlocal`, `terraformremote`, `terraformvirtual`; `SetupData` gains the bound host |
| 6 Authentication of the files | the CI exchange and its tokens, the download grant (R-EP-021, landed with TF-2) | — |
| 7 e2e leg | the leg template, `e2e.sh`, `client-images.sh`, `e2e-legs.sh` | the set, three client images, `test/terraformstub` (TF-6) |
| 8 Bastion | the generic error shape | facts only; the Bastion's handling of the discovery path is not checked here |
| 9 Screens | `per-format.ts` and its lists | the key panel, the provider's platforms table |
| 10 Coverage | `make coverage` | — |

## 6 · What it costs in CI

Against the per-tier budget of [test-cost.md](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) (means of
today's five formats [V]: unit 88 package seconds, integration 200 s, e2e leg 18 minutes, nightly set 18 minutes, 76 render tests or
about 13 runner minutes):

| Tier | Terraform [I] | Adds to a push that does not touch the format | Adds to a push that does |
|---|---|---|---|
| Unit | 60 to 90 package seconds (about 20 s of the job's wall time) | about 20 s | the same |
| Kit | under 1 s | — | — |
| Integration | 100 to 150 s over shards a, c and d | 100 to 150 s spread over three shards | the same |
| e2e leg | about 12 minutes: about 10 of a leg's infrastructure, 1 to 2 of clients | nothing (the leg starts only on the format's own files) | about 12 runner minutes |
| Nightly | about 12 minutes, in the lane that ends first | — | — |
| Renders | at most 12 pairs, about 30 to 40 render tests, about 5 to 6 runner minutes | only on a push that touches the screens | the same |

A constant per format, nothing added to another format's leg; payloads are bytes to kilobytes. The three client images are a Terraform
or OpenTofu release binary on a small base image each; their size is not measured.

## 7 · Not verified, and the gaps it leaves

- Terraform 1.5.7 reading a SHA-512 signature of an RSA key made by ProtonMail go-crypto: x/crypto's `openpgp` (v0.23.0, the library of
  Terraform up to 1.5) verified one once (the builder of TF-4, 2026-12-10); the binary itself only the e2e set can show.
- That `terraform init` never runs the provider's executable (the e2e set's tiny provider shows it).
- The current text of registry.terraform.io's terms (Q-TF-13 rests on quotes of 2023).
- Whether the owner's Ceph object gateway supports the conditional writes of the `s3` backend's `use_lockfile` (question 1).
- Gaps opened by the format, on its page: H-2961 (grant URLs), H-2962 (deploy permission runs code in pipelines), H-2963 (module
  locations outside GitHub), H-2964 (provider binaries unscanned), H-2965 (remote modules unverified).

## 8 · The owner's answers

Both of 2026-12-10:

1. The provisioning pipeline keeps its state in an `s3` bucket of the installation's object store with `use_lockfile = true`; the
   `kubernetes` backend if the Ceph object gateway refuses the conditional write
   ([Q-TF-19](../../spec/formats/terraform.md#q-tf-19--the-provisioning-pipeline-keeps-its-state-in-an-s3-bucket-beside-quader)).
2. "Phase A und B vor HF": phase B (TF-6 to TF-9) also goes before Hugging Face.
