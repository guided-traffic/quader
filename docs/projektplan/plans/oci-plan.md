# OCI F4's rest and F5 · build caches, WebAssembly, exposure, a tag's earlier images, promotion, Helm charts as OCI artifacts

> **State (2026-12-12):** specified; OC-1 and OC-2 landed on 2026-12-12; OC-3, OC-5, OC-P1 and OC-6 in work since 2026-12-12; the owner's question answered on 2026-12-12: promotion is built with M8's copy and move (OC-P2 and OC-8 wait for it). Specified in this
> change: [formats/oci.md](../../spec/formats/oci.md) (R-OCI-053 to R-OCI-060, Q-OCI-310 to Q-OCI-323, H-3340 to H-3342, and the notes on
> R-OCI-013, R-OCI-023, R-OCI-027, Q-OCI-10, Q-OCI-23, H-600, H-642, H-672, the Deferred table and the catalog coverage) and the platform work
> on the owning pages: R-STOR-119 and Q-STOR-740 ([storage.md](../../spec/storage.md)); Q-ARCH-1210 ([architecture.md](../../spec/architecture.md));
> R-SIG-002's OCI row and Q-SIG-470 ([signatures.md](../../spec/signatures.md)); R-EP-018's sentence ([endpoints.md](../../spec/endpoints.md));
> R-API-036's reserved route ([api-and-ui.md](../../spec/api-and-ui.md)). Eleven packages. A package that lands is deleted here in the same
> commit.

Written by the development agent on 2026-12-12 against `main` at `21fb0c688`, rebased onto `b22981622` (HELM-8's screens landed). Marks: **[V]** read in this repository's code or tests;
**[V-live]** read on 2026-12-12 from the upstream named (BuildKit `master` README and `cache/remotecache`, distribution-spec v1.1.1 and
`main`, image-spec v1.1.1 `layer.md` and `descriptor.md`, Cosign's CHANGELOG, the CNCF TAG Runtime's Wasm layout, wasm-to-oci `main`, Helm
v4.3.3 `pkg/pusher` and `pkg/registry`), one request each, no loop; **[I]** inferred. Builder-days and the seconds of tests to come are
estimates [I].

## F4's rest and F5 in one flow

```mermaid
flowchart TB
  BX["docker buildx build --cache-to type=registry,ref=…/app:buildcache"] --> PUT["PUT manifest"]
  HP["helm push app-0.2.0+b.1.tgz oci://…/web/docker<br/>(chart layer + .prov layer, tag 0.2.0_b.1)"] --> VT["virtual → deploy target (built)"] --> PUT
  WK["wkg oci push …/hello:0.1.0 component.wasm"] --> PUT
  PUT --> REF{"References (OC-1)"}
  REF -- "index entry of no manifest type" --> BL["a required blob (R-OCI-053)"]
  REF -- "urls on a distributable layer" --> RQ["required (R-OCI-056)"]
  REF -- "foreign media type" --> NF["not stored, its URLs never fetched"]
  PUT --> TAG{"the tag moves?"}
  TAG -- "attachment tag that only grows" --> DEP["deploy (R-OCI-055, OC-2)"]
  TAG -- "any other tag" --> OVR["overwrite; the earlier image recorded (R-OCI-058, OC-7)"]
  PUT --> KIND["kind: Build cache · WebAssembly · Helm chart (OC-3, OC-4)"]
  KIND --> PAGE["version page: Images, Provenance, Earlier images of this tag"]
  PAGE --> COPY["Copy to… (R-STOR-119, OC-P2 and OC-8: waits for the owner)"]
  HI["helm install oci://…/web/docker/app (no --version)"] --> TL["tags list: the members' union; helm picks the highest (OC-5)"]
  EP["an endpoint with exposure rules"] --> EXP["tags by range, digests by what reaches them (R-OCI-057, OC-6)"]
```

## What FULL.md says, and what is true today

| FULL.md says | True today [V] | What is left |
|---|---|---|
| F4 🟡 Clients: BuildKit registry caches stay | BuildKit's default cache (an image manifest, config `application/vnd.buildkit.cacheconfig.v0` [V-live]) is stored but is kind "other" (`artifactKind` of [view_facts.go](../../../internal/formats/oci/view_facts.go)) and an image to `IsImage` of [signatures_gate.go](../../../internal/formats/oci/signatures_gate.go) (its layers are image layers), so it is scanned and its findings can block its pull; the older index form is refused, because `References` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go) makes every index entry a manifest | R-OCI-053 (OC-1, OC-3) |
| F4 🟡 ORAS stays | Built: a registered client (R-OCI-050, `clients` of [setup.go](../../../internal/formats/oci/setup.go)), proven by fixtures (Q-OCI-304); OCI 1.1 artifacts accepted (R-OCI-013) | nothing: FULL.md may mark ORAS 🟢 |
| F4 🟢 Cosign beyond referrers | Built: the tag scheme `.sig`, `.att`, `.sbom` and BuildKit's attestations read (signatures.md R-SIG-023 to R-SIG-027, `Declaration` of [signatures.go](../../../internal/formats/oci/signatures.go)); e2e `cosign sign` ([oci_gate_test.go](../../../test/e2e/oci_gate_test.go)) and `cosign verify-attestation` ([oci_attestation_test.go](../../../test/e2e/oci_attestation_test.go)) | none: a second signature by the tag scheme moves the `.sig` tag with `deploy` since OC-2 (R-OCI-055, `moveDecision` of [handlers_manifest.go](../../../internal/formats/oci/handlers_manifest.go)) |
| F4 ⚪ WebAssembly modules (`wasm-to-oci`) | Stored as any artifact, kind "other" | R-OCI-054 (OC-3), with `wkg` rather than the unmaintained `wasm-to-oci` (Q-OCI-312) |
| F4 ⚪ Tag caps (with the repository caps) | Decided by the owner on 2026-12-06: no caps, a cleanup rule's `keepNewest` ([storage.md](../../spec/storage.md) Q-STOR-643; `VersionLine` of [cleanup.go](../../../internal/formats/oci/cleanup.go)) | nothing: done by his decision |
| F4 ⚪ Kept tag revisions | An overwritten tag's manifest is kept for the untagged retention, 90 days by default (migration [00206](../../../internal/meta/postgres/migrations/00206_oci_untagged_manifests.sql), [sweep_untagged.go](../../../internal/formatdata/oci/sweep_untagged.go)), pullable by digest; no screen names it | R-OCI-058 (OC-7) |
| F4 ⚪ Promotion | R-STOR-019's copy is specified, not built; R-API-036 reserved an OCI route; a client copies through a mount (R-OCI-012) | R-STOR-119 and R-OCI-059 (OC-P2, OC-8); the owner's question |
| F4 ⚪ Foreign layers | Accepted, not stored, never fetched; but `urls` alone make any layer or index entry foreign (`Descriptor.Foreign` of [manifest.go](../../../internal/formats/oci/manifest/manifest.go); [mirror_plan.go](../../../internal/formats/oci/mirror_plan.go)) | R-OCI-056 (OC-1) |
| F4 ⚪ Tag resolution by push time | A virtual resolves by member order, locals first (Q-OCI-18) | not offered (Q-OCI-316) |
| F4 ⚪ Labels and layer history | Built: the version page shows the labels, the layers and the history per platform (R-OCI-040, [image-details.ts](../../../web/src/app/views/packages/image-details.ts)) | labels as searchable properties not offered (Q-OCI-317): FULL.md may mark it 🟢 |
| F4 ⚪ Exposure rules for the format | No adapter: `Exposure()` of `formats.Base` is nil ([serve.go](../../../internal/formats/serve.go)); the Bastion serves the format (bastion.md R-BAS-051 to R-BAS-054) | R-OCI-057 (OC-6) |
| F5 ⚪ Chart artifact type on top of F4 | Built: kind `helm-chart`, facts, README, values, Helm's commands (R-OCI-042, [chartarchive.go](../../../internal/formats/chartarchive/chartarchive.go)); the provenance layer listed, not read; no image list | R-OCI-060's images and provenance (OC-P1, OC-4) |
| F5 ⚪ Integration tests | [oci/chart_test.go](../../../test/integration/oci/chart_test.go), [ociremote/chart_runtime_test.go](../../../test/integration/ociremote/chart_runtime_test.go) | the provenance case (OC-4) |
| F5 ⚪ E2E: `helm push`, `helm install oci://…` through a virtual | none: no OCI e2e test runs helm against a repository | OC-5 |

## The platform, today and what F4/F5 need

| Topic | Today [V] | What F4/F5 need | The smallest change | Specified (package) |
|---|---|---|---|---|
| Copying a version | R-STOR-019 copies paths, not built; `Ingestor.Link` of [host.go](../../../internal/formats/host.go) links an item across repositories with the commit hook (the virtual's link step, [virtual_write.go](../../../internal/formats/oci/virtual_write.go)); `items.version_id` ([00002](../../../internal/meta/postgres/migrations/00002_storage_core.sql)) | a version copied whole, for every format (rules.md §5); an OCI tag's only item is its tag item | R-STOR-119 on R-STOR-019's engine; an optional `VersionCopier` | R-STOR-119, Q-STOR-740 (OC-P2) |
| Exposure | `ExposureAdapter` of [exposure.go](../../../internal/formats/exposure.go), npm and NuGet implement it; OCI's `Stored` and `Prerelease` exist ([view.go](../../../internal/formats/oci/view.go)) | OCI's adapter and its filters | none on the platform | R-OCI-057 (OC-6) |
| The latest a format names | `ViewLatestNamer` of [formats/view.go](../../../internal/formats/view.go), Hugging Face's | a build cache never the latest | none | R-OCI-053 (OC-3) |
| A chart's readers | `ImagesOf` of `internal/formats/helm/chart/images.go`, `Parse` of `internal/formats/helm/provenance`; a format imports no sibling ([imports.go](../../../internal/archtest/imports.go)); the leaf `chartarchive` (Q-ARCH-1195); `internal/openpgp` a leaf ([layers.go](../../../internal/archtest/layers.go)) | OCI reads both | both move into `chartarchive` | Q-ARCH-1210 (OC-P1) |
| Signatures | the OpenPGP verifier and cleartext locator; OCI declares Notation, Sigstore, Cosign's layout; R-SIG-002's table held to the roles by [signatures_test.go](../../../internal/formats/all/signatures_test.go) | a chart's `.prov` layer as a publisher's signature | one kind and its detector in OCI | Q-SIG-470 (OC-4) |
| The e2e legs | every leg installs the pinned helm v4.3.3 ([e2e-leg.yml](../../../.github/workflows/e2e-leg.yml), [versions.env](../../../tools/versions.env)); the leg `oci` runs on `^test/e2e/oci_` ([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh)); `signedChart` of [helm_test.go](../../../test/e2e/helm_test.go) signs a chart | Helm's OCI case | none | Q-OCI-322 (OC-5) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| OC-1 | An index entry is what its media type says; foreign by media type only; the mirror plan and the probe follow; Buildx's two cache forms recorded once as fixtures | R-OCI-053 (index form), R-OCI-056 | `internal/formats/oci/manifest/manifest.go`, `mirror_plan.go`, `probe.go`, fixtures under `internal/formats/oci/manifest/testdata/`, `test/integration/oci/buildcache_test.go`, `…/foreign_test.go` | unit, fixtures of a few hundred bytes, 0.2 s; integration `oci`, about 3 s | 2 | — |
| OC-2 | An attachment tag that only grows moves with `deploy` | R-OCI-055 | `internal/formats/oci/handlers_manifest.go` (`commitTag`), its test | unit with a fake host, 0.1 s | 1 | OC-1 (the same builder; `References`) |
| OC-3 | The kinds `build-cache` and `wasm`, no image, the cache never the latest, the v0 Wasm config's facts, `wkg` registered, the guide's parts "Build caches", "WebAssembly" and "Promote an image", the web's clients and commands, renders; one recording of `wkg` | R-OCI-053 (kind), R-OCI-054 | `internal/formats/oci/view_facts.go`, `signatures_gate.go`, `manifest/config.go`, new `manifest/wasm.go`, new `view_latest.go`, `setup.go`, `guide.go`, `guide/*.md`, `web/src/app/features/setup/clients.ts`, `web/src/app/views/packages/version-command.ts` | unit 0.3 s; web unit; renders about 4 tests; the recording once (a measurement) | 2.5 | — |
| OC-P1 | Helm's image list and provenance readers move into `internal/formats/chartarchive`; Helm's imports follow | Q-ARCH-1210 | `internal/formats/chartarchive/{images,provenance}.go` (moved), `internal/formats/helm/*.go` imports, `internal/formatdata/helm/facts_test.go` | the moved unit tests, unchanged | 0.5 | — (HELM-10, open, touches Helm's remote and virtual: a rebase at most) |
| OC-4 | An OCI chart's **Images** and **Provenance**: `metadata.images` in the shape HELM-8's block reads (`chartImages` of `image-facts.ts`), the OpenPGP kind and detector of the `.prov` layer, held to the chart layer's digest, the gate; the two computeds of the version view that read a Helm repository's chart only (`chartImages`, `provenance`) read an OCI chart too | R-OCI-060 (screens) | `internal/formats/oci/view_facts.go`, `signatures.go`, new `chart_provenance.go`, `test/integration/oci/chart_test.go`, `web/src/app/views/packages/package-version-view.ts` | unit 0.1 s (a 400-byte chart, a 600-byte `.prov`); integration `oci` about 1 s; renders about 2 tests | 2 | OC-P1, OC-3 (`view_facts.go`), HELM-8 (the blocks) |
| OC-5 | Helm's case in the set `oci`: login, push of two versions through `web/docker` with a `.prov`, install without `--version` with `--verify` | R-OCI-060 (e2e) | new `test/e2e/oci_helm_test.go` | e2e `oci`, a 400-byte chart and its `.prov`, about 10 s | 1 | — |
| OC-6 | OCI's exposure adapter: the range grammar, the reach of a digest cached per revision and fingerprint, the filters of tags, referrers, catalog, manifests and blobs; R-EP-018's sentence | R-OCI-057 | new `internal/formats/oci/exposure.go`, the read handlers (`handlers_manifest.go`'s `GET`, `handlers_blob.go`, the tags and referrers handlers), new `internal/formatdata/oci/exposed.go` beside `untagged.go`, `test/integration/oci/exposure_test.go` | unit 0.2 s; kit's exposure check; integration `oci` about 4 s | 3 | OC-2 (`handlers_manifest.go`) |
| OC-7 | A tag's earlier images: the table and its hook, the view data, the block, the guide's part "Set a tag back", renders | R-OCI-058 | new migration, new `internal/formatdata/oci/store_tag_history.go`, `internal/formats/oci/hooks.go`, `view.go`, a new web component and its line in the version view | unit 0.1 s; integration `oci` about 2 s (a fake clock); renders about 4 tests | 2.5 | OC-1 landed (rebase only) |
| OC-P2 | R-STOR-019's copy engine, R-STOR-119's route, `VersionCopier`, the kit's check, **Copy to…** | R-STOR-119 (and R-STOR-019) | `internal/items/`, `internal/api/`, `internal/formats/` (contract), `internal/formats/formattest/`, the web's dialog (R-UI-013) | integration (generic) about 1 s; kit milliseconds per format; renders | 5 | the owner's answer |
| OC-8 | OCI's `VersionCopier`: the closure | R-OCI-059 | new `internal/formats/oci/copy.go`, `test/integration/oci/copy_test.go` | integration `oci` about 2 s | 1.5 | OC-P2 |
| OC-P3 | The other formats' closures where a version's items are not all its own | — | per format | the kit's check | sized after the answer | OC-P2 |

Without promotion: 14.5 builder-days [I]; with OC-P2 and OC-8: 21, OC-P3 not counted. At most four builders, no two in one file at once:

| Builder | First | Then |
|---|---|---|
| 1 | OC-1 (days 0 to 2, landed on 2026-12-12) | OC-2 (2 to 3, in work since 2026-12-12), OC-6 (3 to 6) |
| 2 | OC-3 (0 to 2.5, in work since 2026-12-12) | OC-4 (2.5 to 4.5, after OC-P1) |
| 3 | OC-5 (0 to 1), OC-P1 (1 to 1.5) | OC-7 (2 to 4.5, after OC-1) |
| 4 | — | OC-P2 (5 days), OC-8 (1.5), on the owner's answer |

The longest chain is OC-1 → OC-2 → OC-6, about 6 days. OC-3 and OC-4 share `view_facts.go` and run in one builder; OC-6 and OC-7 touch
different handlers and stores; OC-4 adds no template, it fills the data of HELM-8's blocks (landed: [package-version-view.html](../../../web/src/app/views/packages/package-version-view.html) shows them for the format `helm` alone); OC-7's block is a component of its own with one
line in the version view. OC-5 needs no code: every step it takes is answered today [V: the password grant of `tokenRequest` in
[token.go](../../../internal/api/registry/token.go), the virtual's write, the union of tags].

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier. Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(OCI: unit 50 package seconds, integration 221, e2e leg 22 minutes, nightly 20 [V]) and
[§31](../../developer/test-cost.md#31-what-the-model-clients-add-to-the-oci-format-om-4-om-5-2026-12-12) (the area `oci` 100 s; the leg 801 and
961 s in CI [V]):

| Tier | F4's rest and F5 [I] | Every push gains [I] |
|---|---|---|
| Unit | about 1.5 package seconds: fixtures, the attachment rule, the range and the reach, the Wasm reader, the provenance | under 1 s of the unit job |
| Kit | OCI's exposure check; with OC-P2 the copy check, milliseconds per format | nothing measurable |
| Integration, area `oci` | about 12 s more (R-OCI-053 2, 056 1, 057 4, 058 2, 059 2, 060 1) on about 100 s | about 12 s in the shard that holds `oci` |
| e2e, set `oci` | Helm's case, about 10 s; no client image (helm is on every runner) | 0 to a push that does not change OCI's paths; about 10 s to one that does |
| Client images | none: `wkg` is recorded once, not run in CI (Q-OCI-313, H-3342) | 0 |
| Renders | about 10 tests, about 1.6 runner-minutes | only in the selection of a push that changes the screens |
| Nightly | the same 10 s in the set `oci` | nothing measurable |
| Measurements | `wkg`'s push and pull once, by hand, written into test-cost.md | 0 |

- **What the e2e case shows that no cheaper tier does**: Helm's own sign-in (the OAuth2 password grant before Basic), its `.prov` layer, its
  `_` for `+` in a tag, and its choice of the highest tag from a virtual's union, by the client's own code. Everything else (the cache's two
  forms, foreign layers, the attachment rule, the reach, the earlier images, the closure) is the server's and is shown in process.
- **No size.** Fixtures of a few hundred bytes; a chart of about 400 bytes and its `.prov` of about 600, as Helm's set uses.

**With 25 formats.** Everything here is OCI's own and runs only in OCI's unit package, area and leg: nothing grows with the number of
formats, no other format's client enters the leg, and helm is installed in every leg already. OC-P2's kit check adds milliseconds to each
format's kit run, a constant per format. A push of shared code runs npm's leg alone (the owner's rule of 2026-11-20), so F4's rest and F5
add 0 to it and about 10 s to a push of OCI's own paths.

## Screens

By "simple by default" (R-UI-067): a build cache's version page is titled by its tag with the kind "Build cache" and offers Buildx's
`--cache-from` and `--cache-to`, no `docker pull`; a WebAssembly artifact shows "WebAssembly component" or "module", its target world, its
exports and imports, and `wkg`'s and `oras`'s commands; an OCI chart shows HELM-8's blocks with **Images** and **Provenance**; a tag pushed
more than once shows **Earlier images of this tag**, rows named by date and pusher, ten before **Show all**, the digest and the pull by
digest in each row's details (R-UI-283). **Copy to…** comes with OC-P2. Rendered before landing in both schemes, wide and narrow, with a
cache of both forms, a component with a dozen exports, a chart with two images and a verified provenance, and a tag with 0, 3 and 150
earlier images (hard rule 11).

## Questions for the owner

**1. When is promotion built: as the copy of a version for every format, now in F4 or with M8's copy and move?** Answered on
2026-12-12: (b), with M8 ([decisions.md](../decisions.md#2026-12-12--promotion-is-built-with-m8s-copy-and-move)). The design is decided
([storage.md](../../spec/storage.md) Q-STOR-740: a version's page offers **Copy to…**, the format names what the version needs, nothing moves
but rows). What is open is the cost and the order, which are his.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Now, in F4 | OC-P2 (R-STOR-019's engine and R-STOR-119), OC-8 and OC-P3 before Go and Maven | Promotion with the format whose catalog asks for it first | About 6.5 builder-days plus OC-P3's formats before F6; M8's copy and move pulled forward |
| **(b) With M8's copy and move (recommended)** | OC-P2 and OC-8 land with R-STOR-019 in M8; F4 documents now how a client promotes (OC-3's guide part) | Block B's order stands; one engine built once for every format; CI, promotion's main user, copies today with `oras cp -r` or `docker buildx imagetools create` through a mount without moving bytes [I] | A plain user has no **Copy to…** until M8 |
| (c) OCI only now, on the reserved route | `images/promote` as R-API-036 reserved it | Smallest | Against rules.md §5: one format's act, the next format asks again |

Recommendation (b): R-STOR-119 is R-STOR-019's engine with a closure on top, so building it in F4 means building M8's copy early for one
format's page; the gap it closes for CI is already closed by the client-side copy that the guide names, and the plain user's dialog is the
same dialog M8 brings for every format (R-UI-013).
