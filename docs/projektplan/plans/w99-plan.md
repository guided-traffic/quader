# #99 (H-473) · A Bastion binary without the main installation's code: build plan

> **State (2026-12-08):** W99-A (the binary `quader-bastion` and its guards) and W99-B (the image `guidedtraffic/quader-bastion`)
> are built and on `main`; **W99-S (the package split, section 2.3) is open**, and with it H-473's rest and H-2585 on
> [bastion.md](../../spec/bastion.md). The rewrite tool S names, `hack/w99-movedecl`, is **not written yet** (no copy of it exists on the
> development machine either): S's builder writes it there, on the repository's `go.mod` (`golang.org/x/tools` is a requirement
> already), held by `make lint` like the other programs under `hack/`. Links to files W99-B deleted are kept as plain paths. Moved here from the
> development machine's untracked `.dev/`.

Planner's work of 2026-12-06 against `main` at `4f27f6072`. Scope: the owner's answer of 2026-12-06 to the eight global features
("Ja bitte plane jetzt die umsetzung der 8 Punkte", [decisions.md](../decisions.md)), whose line for this one reads
"#99 a Bastion binary without the main installation's code"; row 99 of [decisions-54-plus.md](decisions-54-plus.md) (lines 80 and 131).
Held against: the Bastion principles of 2026-11-26 ("Je kleiner der Footprint, desto besser!", read-only by construction, token/PAT/
certificate only), "Tests stay runnable" (2026-11-20), "Dev aids stay out of the product" (2026-11-25), pre-alpha no compatibility
(2026-11-06), the naming rule (2026-11-21), at most four builders.

All measurements below: this checkout, Go 1.27.4, `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 -trimpath -ldflags '-s -w'`, the UI bundles the
checkout holds (`internal/webui/dist` 11 MB, `internal/bastion/gui/dist` 3.7 MB, `internal/manual/dist` 0.45 MB). The Bastion's own binary
was prototyped with `go build -overlay` (a 40-line `cmd/quader-bastion/main.go` in the scratchpad; nothing in the checkout changed).

---

## 1 · Facts

### 1.1 How the Bastion is built and run today: the whole product binary

- There is no Bastion binary. `cmd/quader` is the one product command; `quader serve --role bastion` branches at
  [cmd/quader/serve.go:50-52](../../../cmd/quader/serve.go) into `serveBastion` ([serve.go:15-39](../../../cmd/quader/serve.go)), which loads
  `config.LoadBastion` and calls `app.RunBastion` (`internal/app/bastion.go:25-27` (deleted since)), a one-line hop to
  `server.Run` of [internal/bastion/server](../../../internal/bastion/server/server.go). The composition root is already separate; only the
  `main` package is shared.
- The image is the one product image: [Containerfile:53-65](../../../Containerfile) builds `./cmd/quader` only; the final stage
  ([Containerfile:87-91](../../../Containerfile)) ships it. The chart `quader-bastion` runs it:
  [values.yaml:13](../../../deploy/helm/quader-bastion/values.yaml) `repository: guidedtraffic/quader # the one quader image`,
  [workload.yaml:83-86](../../../deploy/helm/quader-bastion/templates/workload.yaml) `args: [serve, --role, bastion]`.
  Release: [build.yml:362-391](../../../.github/workflows/build.yml) writes the product image's digest into both `quader` and `quader-bastion`.
- No build tag separates anything (`GO_TAGS` is only `e2etestkeys`, [Containerfile:20-21](../../../Containerfile)).
- Precedent for a binary and image of its own: the public documentation site, `cmd/quader-docs`, the Containerfile's target `docs`
  ([Containerfile:67-85](../../../Containerfile)), `make image-docs` ([Makefile:254-264](../../../Makefile)), its own build/attest/SBOM/Scout steps
  in [build.yml:172-268, 325-333](../../../.github/workflows/build.yml), its digest into its chart ([build.yml:391](../../../.github/workflows/build.yml)),
  and a closure guard [internal/archtest/docsite.go](../../../internal/archtest/docsite.go) (R-ARCH-039). Everything #99 needs exists once already.
- Other places that run the Bastion from `cmd/quader`: [deploy/ui-dev/bastion.sh:44-50, 147](../../../deploy/ui-dev/bastion.sh) (builds
  `./cmd/quader` into a file named `quader-bastion`, runs `serve --role bastion`), [hack/bastion-measure/run.sh:102](../../../hack/bastion-measure/run.sh),
  [deploy/dev/bastion.sh:24-33, 118-128](../../../deploy/dev/bastion.sh) (`QUADER_IMAGE` for both installations), the interface-mismatch e2e
  [test/e2e/bastion_upgrade_test.go:4-9, 24-27](../../../test/e2e/bastion_upgrade_test.go) (an overlay image `guidedtraffic/quader:iface` for both
  sides), `cmd/quader/bastion_test.go` (deleted since) (5 subtests through `run`). The in-process tests
  ([internal/bastion/roletest/roletest.go:199](../../../internal/bastion/roletest/roletest.go), `test/integration/bastion*`) call `server.New`
  and are unaffected.
- The owner's installation: the Bastion's HelmRelease in his Flux repository
  sets no `image`, `repository`, `digest` or `imagePullSecrets` (grep, checkout at `3d4a90d`): a new chart default reaches it with the next
  release without a values change, and the image has to be pullable without a credential.

### 1.2 Attack surface, counted (before / after)

| | Today: the Bastion runs `quader` | (A) the Bastion's own binary, no split | (A) + the package split |
|---|---|---|---|
| binary, linux/amd64 | **117.1 MB** | **44.1 MB** | ~43.3 MB (estimate: 43.5 MB measured with the `cluster` half of the split alone) |
| packages in the build graph (`go list -deps`) | 1,179 (263 of this module, 679 third-party, 237 std) | 687 (56 / 409 / 222) | ~643 (687 minus the 44 reachable only through the 12 main-only packages, computed on the graph) |
| modules in the binary's build info (what Trivy and Scout read) | 124 | 65 | 57 (pgx, puddle, pgpassfile, pgservicefile, age, hpke, klauspost/compress, jsonschema leave; measured for jsonschema, computed for the rest) |
| commands in the pod | `serve` (7 roles), `migrate`, `backup` (6), `admin` (bootstrap, recovery, secrets, storage keys destroy, import …), `version` ([main.go:30-42](../../../cmd/quader/main.go)) | the Bastion only | same |
| embedded bundles | the main UI, the manual, the Bastion's GUI | the Bastion's GUI | same |
| main-installation code linked | all of it (management API, OIDC and password sign-in, sessions, PostgreSQL and migrations, every format's write handlers, jobs, backup/restore) | init-time registries and type descriptors only: `audit` 51 KB (event registry `init`s), `santhosh-tekuri/jsonschema` 154 KB (through `formats/catalog`), `ci/claims` 11 KB, `meta/postgres` 8 KB, `pgtype.init` 5 KB, `auth/scope` 5 KB (symbol sizes from `go tool nm -size`); **no** `s3.(*Target)`, `BlobSink`, query or store function | none (but see D1: `internal/config`'s main sections) |
| routes reachable from the internet | the Bastion's route table (the role builds no other) | same | same |

The reverse direction, measured: the product binary carries the Bastion. `cmd/quader` imports `internal/bastion/server` through
`internal/app` (`app/bastion.go:7` (deleted since)); without it the product binary goes 117.1 → **113.0 MB** and 263 → 244
module packages, and of the Bastion's tree only the wire contract `internal/bastion/iface` and `internal/bastion/cataloguebounds` stay
(both leaves, [layers.go:197-201](../../../internal/archtest/layers.go)).

**What this says:** the binary of its own is almost all of the gain (−73 MB, −492 packages, −59 modules, every write path, login and
admin command gone from the pod). Go's linker already drops nearly all of the main-only packages from a Bastion-only binary. The package
split takes the rest: the 8 modules out of the image's SBOM and CVE reports, ~0.8 MB, the init-time registries, and it makes the guard
an exact allowlist without an exceptions list.

### 1.3 The import edges that bring the main installation into the Bastion's closure

Closure of `./internal/bastion/server` (the composition root): 55 packages of this module, of which 13 are the main installation's.
Each with the edge that causes it (from `go list -deps -f '{{.ImportPath}} {{.Imports}}'`):

| Main-only package | Reached through | Edge (file) | What it carries |
|---|---|---|---|
| `internal/meta`, `meta/postgres`, `meta/postgres/q`, `backup/tables` | `internal/cluster` | `changelog*.go`, `locks.go`, `lease_*.go`, `replica_*.go`, `scanner_replicas.go`, `signal_coalescer.go` ([internal/cluster](../../../internal/cluster)) — **and also** `internal/audit` → `meta/postgres`, `internal/blob` → `meta/postgres` | PostgreSQL access (pgx pool, the change log's writes, advisory locks, the replica registry) |
| `github.com/jackc/pgx/v5` and its 11 packages | `internal/cluster` directly (`lease_held.go`, `lease_manager.go`, `replica_registry.go`) and `meta/postgres` | | the database driver |
| `internal/formats/catalog` (+ `santhosh-tekuri/jsonschema`) | `internal/cluster` | `areas.go` | the format registry and its compiled settings schema |
| `internal/audit` | `internal/httpserver` | [audit.go](../../../internal/httpserver/audit.go) `SourceFrom` | the audit trail's store (a write path to PostgreSQL) |
| `internal/auth/scope`, `internal/ci/claims`, `internal/ci/reason` | `internal/httpserver` | [principal.go](../../../internal/httpserver/principal.go) (`Principal`'s fields) | the scope and CI-claim types of the main installation's callers |
| `internal/blob` | `internal/blob/s3` | every client file (`client.go`, `copy.go`, `errors.go`, `idle.go`, `plain.go`, `journalstore.go`) uses the port types of [blob/objects.go](../../../internal/blob/objects.go) | the main installation's blob store (ref counts, GC, sweep, commit on PostgreSQL) |
| `internal/backup/target`, `internal/backup/format` (+ `filippo.io/age`, `klauspost/compress/zstd`) | `internal/blob/s3` | [target.go](../../../internal/blob/s3/target.go), [target_writer.go](../../../internal/blob/s3/target_writer.go), [target_copy.go](../../../internal/blob/s3/target_copy.go), [blobsink.go](../../../internal/blob/s3/blobsink.go) | the backup target (Put, Copy, Delete on the backup bucket) and the restore's blob sink |

None of them carries an OIDC or password sign-in (those are `internal/auth/oidc`, `internal/api/login`, `internal/auth/session`, only in the
product binary). The write paths in the closure are the change log, `audit`, `blob` and the backup target.

What the Bastion actually uses of the three platform packages (grep of `internal/bastion`, non-test):

- `internal/cluster`, from [bastion/shared/valkey.go](../../../internal/bastion/shared/valkey.go) and [bytes.go](../../../internal/bastion/shared/bytes.go)
  only: `NewValkey`, `Valkey`, `WithoutKeyspace`, `BastionStore`, `NewBastionStore`, the limiters, flight locks, marks, counters. All of it
  is in `valkey*.go` and `limiter*.go`; **those 33 files compile as a package alone** (overlay that deletes the other 14 files: `go build`
  of `internal/cluster` and `internal/bastion/...` clean).
- `internal/httpserver`, from 4 files (`server/server.go`, `gui/gui.go`, `engine/request.go`, `engine/shape.go`): `Server`, `NewServer`,
  `ServerConfig`, `ListenerTLS`, `NewListenerTLS`, `ConnectionCap`, `OpsOptions`, `OpsHandler`, `NewOpsRouter`, `ReplicaNever`, `Problem`,
  `InfoFrom`, `RequestInfo`, `NewResolver`, `ForwardedHeader`, `WithForwardedHeader`, `DefaultCommitGrace`, `Chain`. No `Principal`. Inside
  the package, `Principal` is referenced by the chain's stage 6 ([chain.go:111, 382-398](../../../internal/httpserver/chain.go)), by
  `PrincipalFrom`/`WithPrincipal`/`WithPrincipalNote` ([context.go:85-134](../../../internal/httpserver/context.go)) and by
  `SessionAuthenticated` ([content.go:46](../../../internal/httpserver/content.go)) (overlay that deletes `principal.go` and `audit.go`: exactly
  these 9 errors).
- `internal/blob/s3`, from [bastion/cache/bucket.go:23-48](../../../internal/bastion/cache/bucket.go) and
  [store.go:103](../../../internal/bastion/cache/store.go): `Client`, `NewFromFactory`, `IsNotFound`. The client files need only
  [blob/objects.go](../../../internal/blob/objects.go) (304 lines, standard library only); the four backup files use the client's unexported
  fields (`t.c.idle`, `t.c.cfg`, `t.c.bucket`, [target.go:92, 180-183](../../../internal/blob/s3/target.go)).

### 1.4 The existing guard

- [internal/archtest/bastion.go](../../../internal/archtest/bastion.go): `bastionAllowed` (46-60), `bastionScoped` (62-73),
  `CheckBastionGUIImports` (86-130), `bastionTransitive` (133-157, the 15 listed exceptions with importer and reason, "Narrowing them
  means splitting the importing platform package (H-473)"), `CheckBastionImports` (171-232). Root of the walk: every package under
  `internal/bastion`, **not the binary**: it never saw that the deployed binary is `cmd/quader`.
- Run by `TestRealTree` ([archtest_test.go:649-661](../../../internal/archtest/archtest_test.go)) on one `go list -deps -json ./...`
  ([archtest.go:74](../../../internal/archtest/archtest.go)); fixtures in [bastion_test.go](../../../internal/archtest/bastion_test.go). Measured:
  `go test ./internal/archtest -run 'TestRealTree/R-ARCH-002_the_layer|TestBastion' -count=1` 3.0 s wall.
- Neighbouring rules the split must keep true: pgx only in `internal/meta/postgres` and `internal/cluster`, valkey-go only in
  `internal/cluster`, the AWS SDK only in `internal/blob/s3` ([imports.go:19-36](../../../internal/archtest/imports.go), matched with `under`, so
  subpackages count); `internal/cluster` is `layerInfra`, `internal/blob` `layerInfra`, `internal/httpserver` `layerEdge`
  ([layers.go:207-209, 309](../../../internal/archtest/layers.go)); the change-log SQL rule names `internal/cluster`
  ([sqlrules.go:100, 219](../../../internal/archtest/sqlrules.go)); gates may not import `internal/httpserver`
  ([gates.go:14](../../../internal/archtest/gates.go)); only `internal/app` builds a chain ([endpoint.go](../../../internal/archtest/endpoint.go)).
  Formats import none of the three packages ([imports.go:206-222](../../../internal/archtest/imports.go), `formatAllowed`).

### 1.5 How a format reaches the Bastion today

A format adds no Bastion code of its own: the Bastion serves every format from the facts of the handshake's format table (R-BAS-057,
R-BAS-058, [formats.md:343-375](../../../docs/developer/formats.md), the owner's decision of 2026-11-22). Format-specific knowledge that does sit
in the Bastion's tree is data keyed by the wire contract: the error shapes ([engine/shape.go:20-71](../../../internal/bastion/engine/shape.go),
`iface.ErrorShape*`), credential headers ([engine/credential.go:50, 83](../../../internal/bastion/engine/credential.go)), forwarded headers
([engine/forward.go:143-155](../../../internal/bastion/engine/forward.go)), a Debian package's documentation members
([gui/data.go:590-620](../../../internal/bastion/gui/data.go)). No `internal/formats/**` package is in the Bastion's closure, and the
allowlist refuses one by default.

### 1.6 Stale entries

- [spec/bastion.md:175-191](../../../docs/spec/bastion.md) R-BAS-001 "a role of the Quader image … `quader serve --role bastion`", and its sentence
  that the main-only packages "are in the role's binary and never started" understates it: the role's binary is the whole product.
- [spec/bastion.md:9212-9233](../../../docs/spec/bastion.md) Q-BAS-22 (a), "the image carries code the role never enables"; its own revisit
  condition ("vulnerability reports of dependencies the role never runs") is met by the module count above.
- [spec/bastion.md:9766](../../../docs/spec/bastion.md) Q-BAS-50 "chosen by `--role` alone".
- [spec/bastion.md:11600-11616](../../../docs/spec/bastion.md) Q-BAS-129 and [18395-18400](../../../docs/spec/bastion.md) H-473: describe the closure of
  `internal/bastion/server`, not the deployed binary.
- [spec/README.md:97-99, 121-131](../../../docs/spec/README.md) INV-2 "One binary and one container image, `quader`" (already untrue since
  `quader-docs`), the role list with `bastion`; [spec/architecture.md:109, 125-126](../../../docs/spec/architecture.md) (the command table, the
  role table); [decisions.md:8924](../../../docs/decisions.md) ADR-142 "the role `bastion` of the Quader image"; ADR-153
  ([decisions.md:678](../../../docs/decisions.md)) "Quader stays one binary and one image".
- [developer/bastion.md:25-36](../../../docs/developer/bastion.md), [security/bastion.md:836](../../../docs/security/bastion.md),
  [developer/configuration.md:181](../../../docs/developer/configuration.md), [manual/bastion/what-a-bastion-is.md:17](../../../docs/manual/bastion/what-a-bastion-is.md),
  [manual/reference/helm-values.md:1062, 1071](../../../docs/manual/reference/helm-values.md) (generated from values.yaml),
  [spec/ha-and-helm.md:12163](../../../docs/spec/ha-and-helm.md) (`cluster.NewValkey`), [developer/naming-conventions.md:18, 547](../../../docs/developer/naming-conventions.md),
  [developer/helm-chart.md:810](../../../docs/developer/helm-chart.md), [releasing.md:6-7, 1092-1094, 1125](../../../docs/developer/releasing.md).
- Links into moved files: 119 to `internal/cluster/valkey*.go|limiter*.go`, 8 to `httpserver/principal.go|audit.go`, 11 to
  `blob/objects.go`, 20 to `blob/s3/target*.go|blobsink.go` (grep over `docs/` and `README.md`).

---

## 2 · Design

### 2.1 The shape

1. **`cmd/quader-bastion`**, a binary of its own: `config.LoadBastion` + `server.Run`, flags `--config`, `--log-level`, `--version`,
   no subcommand (it only serves; the `quader-docs` pattern). `quader serve --role bastion`, `serveBastion` and `internal/app/bastion.go`
   are deleted, no alias (pre-alpha rule). `config.BastionRole` stays: it is the role's name in logs, metrics (`role="bastion"`) and
   error texts.
2. **`guidedtraffic/quader-bastion`**, an image of its own: the Containerfile's target `bastion` (a `bastion-build` stage beside
   `docs-build`, the same distroless base, the binary alone, `ENTRYPOINT ["/usr/local/bin/quader-bastion"]`), `make image-bastion`,
   built, attested, tagged, SBOM'd and Scout-scanned in `build.yml` as the docs image is, its digest written into `quader-bastion`'s
   `values.yaml` and asserted by `chart-digests.sh`. The chart's default `image.repository` becomes `guidedtraffic/quader-bastion`, the
   workload's `args` go. Same version and release as the product.
3. **The split**, each in the direction with fewer callers (counted over `internal cmd test tools`, files that use an identifier of the
   moved half):

   | From | Moves to | Files rewritten | Why this direction |
   |---|---|---|---|
   | `internal/cluster`: `valkey*.go`, `limiter*.go` (33 files) | **`internal/cluster/kv`** | 76 (58 use only the moved half, 18 both) | moving the change log/lease/locks half would rewrite 163; `kv` and not `valkey` because the moved files import valkey-go as `valkey`, and the parent keeps every archtest rule that matches `under("internal/cluster")` |
   | `internal/httpserver`: `principal.go`, `audit.go`, `PrincipalFrom`, `WithPrincipal`, `WithPrincipalNote`, `SessionAuthenticated`, `ContentWriterFor`, `WithBastion`, `BastionFrom` | **`internal/httpserver/caller`** | ~160 (96 non-test, 64 test; 76 in `internal/api/v1`) | moving the listener half would rewrite ~276; `caller` because `internal/auth/principal` exists; under `httpserver` so the gate ban and the edge layer still match |
   | stage 6 of `httpserver.Chain` | `caller.Stage(authenticate, failed, replicaHeader)`, a `func(http.Handler) http.Handler` the chain runs where `Authenticate` ran | `internal/app` (3 builders of a chain: [wire_endpoints.go:170](../../../internal/app/wire_endpoints.go), [wire_bastion.go:306](../../../internal/app/wire_bastion.go), [wire_registry.go:64](../../../internal/app/wire_registry.go)) | the core chain then knows no `Principal` |
   | `internal/blob`: [objects.go](../../../internal/blob/objects.go) (the object-store port) | **`internal/blob/object`** | ~118 | moving the store half would rewrite ~226 |
   | `internal/blob/s3`: `target*.go`, `blobsink.go` | **`internal/blob/s3/s3target`** with small exported accessors on `s3.Client` | ~10 (`cmd/quader/backup_restore.go`, `backup_targetops.go`, `internal/backup/restore`, tests) | the client half has 38 wide-only callers; `s3target` because `internal/backup/target` is imported as `target` in the same files |

   Identifiers keep their names; only the qualifier changes. That makes the rewrite mechanical and re-runnable (2.4).
4. **What stays shared, listed with its reason in the guard**: `errs`, `config` (D1), `buildinfo`, `qname`, `observability`(+`health`),
   `tlsfiles`, `outbound`, `httpserver` (core) + `httpserver/content`, `cluster/kv`, `blob/object`, `blob/s3`, `blob/blobcrypt`,
   `syncwrite`, `textfold`, `panics`, `workmem`, `hopmark`, and the scoped `packages/readme`, `legaltext`, `webui`, `statusbadge`. Every one
   is standard library or a third-party library only, holds no state of the main installation and runs no subsystem; `hopmark` (2.9 KB
   linked) and `workmem` (0.1 KB) are leaves of the client factory and the listener chain the Bastion shares.

### 2.2 The guard (unit tier, holds for every future format)

Rewrite [internal/archtest/bastion.go](../../../internal/archtest/bastion.go) after the docsite pattern:

- **`CheckBastionBinary`**: the closure of `cmd/quader-bastion` within this module is `internal/bastion/**` plus the exact allowlist of
  2.1.4 (the scoped allowances stay: `cluster/kv` for `internal/bastion/shared`, `blob/s3` for `internal/bastion/cache`, …).
  `bastionTransitive` and `transitiveEntry` are deleted: no exceptions list, so "compiled in, never started" no longer exists as a
  category. A violation names the chain from `cmd/quader-bastion`. Because the match is exact, a package created later is refused until
  someone adds it with its reason, and a format package (`internal/formats/**`, `internal/formatdata/**`, `internal/formathost`,
  `internal/api/**`) can never enter: the guard holds for format 26 the same as for format 6 without knowing any format.
- **A third-party ban for the Bastion's closure**: the libraries of the subsystems a read-only, token-only Bastion must not have:
  `github.com/jackc/` (PostgreSQL), `filippo.io/age` (backup encryption), `github.com/ProtonMail/go-crypto`, `github.com/sigstore/`,
  `github.com/notaryproject/`, `github.com/theupdateframework/`, `github.com/veraison/go-cose`, `github.com/digitorus/` (signing and
  verification of the main installation), `github.com/getkin/kin-openapi`, `github.com/oapi-codegen/` (the management API),
  `go.etcd.io/bbolt`. Defence in depth for the day a shared package (say `config`) gains such an import; the module allowlist covers
  the rest. Not a positive module allowlist: that would turn every Renovate bump that adds an AWS SDK internal module into a red archtest.
- **`CheckProductHoldsNoBastion`**: the closure of `cmd/quader` holds of `internal/bastion/**` only `iface` and `cataloguebounds`, and
  nothing outside `cmd/quader-bastion` imports `internal/bastion/server`. The product binary then stops carrying the Bastion (−4.1 MB).
- `CheckBastionGUIImports` stays as it is.
- Fixture tests in `bastion_test.go` (a package outside the list, a chain through an allowed package, a banned module, the product
  importing the server). Cost: the checks walk the graph `TestRealTree` already loads; milliseconds, no new `go list`.
- `formats.md` "How to add a format" gets one step: the Bastion side of a format is facts in `catalog.Facts.Bastion` and, only for a
  client with an error shape of its own, a constant in `internal/bastion/iface` and its case in `engine/shape.go`; nothing in
  `internal/bastion/**` imports a format, and the archtest names the chain if anything does.
- The sizes and counts of 1.2 are a **measurement**, written once into `developer/bastion.md` with the date and commit, not a test (rule
  "a measurement is not a test").

### 2.3 Builder packages

One builder owns #99 end to end; three packages in order. A and B are small and collide with nothing; S is the mechanical split and lands
last.

**W99-A · The Bastion's binary and the guard** (S–M, lands Monday 2026-12-07)

Touches: new `cmd/quader-bastion/{main.go,main_test.go}` (the five subtests of `cmd/quader/bastion_test.go` move, through an in-process
`run` as `cmd/quader` has); `cmd/quader/serve.go`, `main.go` (usage), delete `cmd/quader/bastion_test.go` and `internal/app/bastion.go`;
`internal/archtest/bastion.go` + `_test.go` (`CheckBastionBinary` rooted at `cmd/quader-bastion`, still **with** `bastionTransitive` until S
lands; `CheckProductHoldsNoBastion`; the module ban); `internal/archtest/archtest_test.go:658-659`; `Makefile` `build` builds both binaries;
`deploy/ui-dev/bastion.sh:44-50, 147`; `hack/bastion-measure/run.sh` + README. Docs in the same change: R-BAS-001, Q-BAS-22 (revised:
the owner's choice of 2026-12-06), Q-BAS-50, INV-2, architecture.md's command and role tables, ADR-142/ADR-153 notes, command-line.md,
configuration.md, developer/bastion.md, manual `what-a-bastion-is.md`. Gates: unit tests of `cmd/...`, `internal/archtest`, `internal/app`;
lint; the white-label scan. The product binary drops 4.1 MB here already.

**W99-B · The Bastion's image** (M, lands Tuesday 2026-12-08)

Touches: `Containerfile` (`bastion-build`, target `bastion`); `Makefile` (`image-bastion`, `IMAGE_BASTION`; `image-e2e` unchanged);
`.github/workflows/build.yml` (build, attestations, tags, SBOM, Scout, `bastion_digest` output, the digest into `quader-bastion`);
`.github/scripts/chart-digests.sh` (a third digest); `deploy/helm/quader-bastion/values.yaml:13`, `templates/workload.yaml:83-86`,
`Chart.yaml` description; `test/chart/` (`bastion_test.go`, `image_test.go`, `release_workflow_test.go`); `.github/workflows/release.yml`
job `image` (also `make image-bastion IMAGE_BASTION=guidedtraffic/quader-bastion:dev`, both into the artifact `quader-image`), the
`e2e-bastion` and `e2e-oci` legs and `performance.yml`'s `bastion-long` (load both), `container-scan` (Trivy over the Bastion image too:
tests run before a release, Q-HA-281); `deploy/dev/bastion.sh` (`QUADER_BASTION_IMAGE`, default `guidedtraffic/quader-bastion:dev`);
`test/e2e/bastion_upgrade_test.go` (the overlay image built twice: `quader:iface` and `quader-bastion:iface`). Docs: releasing.md,
helm-chart.md, e2e.md, naming-conventions.md, README's naming table, the generated helm-values reference. Gates: chart-lint, chart-test,
`make generate-check`, one local `deploy/dev/e2e.sh bastion` run (it is the only test that shows the image works in a cluster; e2e no
longer gates the release, so it is run here, once).

**W99-S · The package split** (M–L, prepared from Tuesday, lands Wednesday 2026-12-09 as the last of the eight)

1. A rewrite tool, `hack/w99-movedecl` (a dev aid under `hack/`, never part of the product; not written yet): `go/packages` +
   `astutil`; input (from package, to package, declaration names or files); moves the files, qualifies every use in every package
   including the from-package itself and the moved files' uses of what stays, fixes imports, runs `gofmt`. Idempotent: run twice, no
   diff.
2. Apply: `cluster` → `cluster/kv`, `httpserver` → `httpserver/caller` (+ the stage-6 change by hand), `blob/objects.go` →
   `blob/object`, `blob/s3` backup half → `blob/s3/s3target` (exports by hand).
3. `internal/archtest/bastion.go`: delete `bastionTransitive`/`transitiveEntry`, `bastionAllowed` and `bastionScoped` name the new
   packages; `imports.go:22, 28` allowances stay valid (`under`), check `layers.go` gets `internal/httpserver/caller` (edge),
   `internal/cluster/kv`, `internal/blob/object` (infra) through the prefix match, add explicit lines only if the longest-prefix rule
   does not already give them.
4. Rewrite the 158 doc links (a `sed` over the moved file names) and the stale sentences of 1.6 that S settles: R-BAS-001's "enables"
   paragraph, Q-BAS-129, H-473 (the heading leaves the page; the closing is recorded where it is), security/bastion.md:836,
   developer/bastion.md, ha-and-helm.md:12163, coordination.md and valkey.md file tables.
5. Gates: `make test` once (race + coverpkg, the pre-push rule), `make lint`, `make cyclo`, `make generate-check`, the coverage check,
   `go vet -tags integration,e2e ./test/...` (compile of the suites), one integration run of the area `bastion` (the role still runs);
   white-label scan. The measurement of 1.2 is taken again on the result and written down.

### 2.4 Landing order against the other seven features

| Feature (planned in parallel) | Likely overlap with #99 (not verified: their plans are not written yet) | Consequence |
|---|---|---|
| #68 storage quotas | `internal/blob` (port and store), `internal/cluster` Valkey (a cross-replica bound per principal on uploads), `internal/api/v1`, `httpserver.Principal` | S after #68 |
| #79 scheduled `backup verify` | `cmd/quader/backup_*.go`, `internal/blob/s3/target*.go` | S after #79; A touches `serve.go` and `main.go` only |
| #32 reserved name prefix, #113 who may publish | `internal/api/v1`, `internal/authz`, `Principal` | S after them |
| #25 break-glass second factor | `internal/auth`, `internal/api/login`, `KindBreakGlass`, the auth stage | S after #25 (stage 6 is touched by both) |
| #43 runtime EOL, #111 Used-by ranges | `internal/vuln`, `internal/packages`, `web/` | little |

- **A Monday, B Tuesday**: neither touches a package another feature edits (cmd/quader's serve path, the Containerfile, the release
  workflows, the Bastion's chart, archtest/bastion.go).
- **S last**, applied by the tool on the `main` of that moment, so S never resolves a conflict by hand; a builder whose branch still
  predates S when S has landed runs `go run ./hack/w99-movedecl -all` on its rebased branch (one command, the
  same rewrite). If one of the seven slips past Wednesday evening, S still lands Wednesday and that builder runs the tool.
- The new formats start Thursday on the split tree. Formats import none of the three packages, so the formats' builders meet the split
  only in `internal/formathost` (9 files use `httpserver.Principal`).

### 2.5 Tests and CI cost

| Test | Tier | Run time | Data | CI seconds |
|---|---|---|---|---|
| `CheckBastionBinary`, `CheckProductHoldsNoBastion`, the module ban, on the real tree | unit (`TestRealTree`) | +milliseconds on the existing 3.0 s | the `go list` graph already loaded | ~0 |
| their fixtures in `bastion_test.go` | unit | milliseconds | in-memory packages | ~0 |
| `cmd/quader-bastion` main tests (moved, 5 subtests) | unit | < 1 s | tiny YAML files | ~0 (moved, not added) |
| chart and release-workflow assertions | chart job | unchanged | rendered YAML | ~0 |
| `make image-bastion` in the job `image` | build | measured: 88 CPU-s cold compile of the Bastion binary for one platform (the product's: 167 CPU-s); web and source stages shared through BuildKit | +~45 MB image in the artifact | +~1.5 CPU-min per push; the bastion legs load one more image (seconds) |
| Trivy over the Bastion image in `container-scan` | scan | ~0.5–1 min (estimate) | ~50 MB image | +~1–2 min in that job |
| build.yml at a release | release | 2 platforms × ~1.5 CPU-min compile, push, attestations, SBOM, Scout | | +~4–6 min per release (estimate) |

With 25 formats: constant. The Bastion image does not depend on the number of formats, and no leg per format gains anything.

---

## 3 · Owner decisions

### D1 · Does "without the main installation's code" include the shared configuration package?

**What it is.** The Bastion reads its configuration with `internal/config` ([bastion_role.go:509](../../../internal/config/bastion_role.go),
`config.LoadBastion`). That package is shared: 63 files, 8,341 lines, the Bastion's own tree (`BastionConfig`) **and** every section of
the main installation (database, storage, auth, OIDC providers, CI, backup, audit, endpoints). It imports only the standard library,
`yaml` and `qname`: no database, no I/O beyond reading the file at start. The linker keeps 137 KB of it in the Bastion's binary, of which
about 40 KB is main-only validation (`(*Server).validateEndpoints`, `validateEndpointPolicy`, `validateHostOverlap`, `validateLinks`: the
`server.endpoints` checks of the shared `Server` type, which the Bastion refuses as keys but whose code is reachable through
`Server.Validate`). Nothing of it is reachable from a request; it runs once, on the file the chart writes.

| Option | What it means | Cost | Consequence |
|---|---|---|---|
| **(a) `config` stays shared (recommended)** | the guard lists it with its reason; the remainder is written down as a gap in bastion.md's "What this does not cover" (the main installation's configuration types and their validation are compiled into the Bastion, ~137 KB, reached only at start from the chart's file) | none beyond W99-A/B/S | lands by Wednesday; the binary holds no main subsystem, no write path, no login, no database driver; the configuration's code is the one shared piece left |
| (b) split `config` now | the shared section types (`Server` core, TLS, Valkey, Log, Tracing, Runtime, StorageS3, the loader) into a package of their own, the main tree and the Bastion's tree beside it | L, 1.5–2 days more; `internal/config` has 585 importing files and 61 commits in the last 14 days; most of the other seven features add configuration keys | does not land by Wednesday evening; collides with every feature of the week and then with every new format's settings |
| (c) (a) now, (b) as an item of its own after the formats are under way | as (a), and the gap names the split as its fix | as (a) now | the decision on (b) comes back to you with its own cost then |

**Recommendation: (a).** The measured gain of (b) is at most 137 KB of 43 MB with no subsystem, no I/O and nothing an internet caller
reaches, while its cost is the largest collision surface of the week (every feature that adds a setting). Your footprint rule is served by
what A, B and S remove (73 MB, ~540 packages, 67 modules, every command but the Bastion); (b) would move the deadline for a remainder that
cannot be attacked from outside. (c) differs from (a) only in promising a later item; I would not promise it unless you want it.

---

## Decided by the planner (with the rule that decides it)

1. **A binary of its own, `cmd/quader-bastion`.** The owner's line of 2026-12-06: "a Bastion binary without the main installation's code".
   One binary with roles cannot be without it.
2. **An image of its own, `guidedtraffic/quader-bastion`, same version and release.** "Je kleiner der Footprint, desto besser!": a second
   binary inside the product image would leave 117 MB, every command and 124 modules in the Bastion's pod and in its CVE reports.
   Precedent of the owner's own choice for the docs site (R-ARCH-039, 2026-11-29). ADR-153's "one image" was the owner's answer to how
   the product scales; his later, specific Bastion principle governs the Bastion. Q-BAS-22 is revised by its own revisit condition.
3. **No subcommand, flags `--config`, `--log-level`, `--version`.** Smallest footprint; the `quader-docs` precedent. `serve --role
   bastion` is removed without an alias (pre-alpha rule).
4. **Split directions and package names** (`cluster/kv`, `httpserver/caller`, `blob/object`, `blob/s3/s3target`): the counted callers decide
   the direction (code); the names avoid the clashes found (`valkey`, `internal/auth/principal`, `internal/backup/target`) and keep the
   existing archtest rules matching by prefix. Not tools run in a pod, so the naming rule of 2026-11-21 does not apply.
5. **Identifiers keep their names, only the qualifier moves.** Makes the rewrite a tool that any builder can re-run; renames would be a
   second change in the same week of collisions.
6. **The rewrite tool stays in `.dev/` and is not committed.** "Dev aids stay out of the product"; it is of no use after the week.
7. **The shared leaves `hopmark`, `workmem`, `packages/readme`, `legaltext`, `statusbadge`, `webui`, `textfold`, `panics`, `syncwrite`,
   `blobcrypt` stay where they are,** listed with their reason: standard-library or renderer libraries only, no state or subsystem of the
   main installation (code; `go list -f '{{.Imports}}'`). Moving `packages/readme` to a neutral path would be cosmetic.
8. **The guard is an exact allowlist rooted at the binary, with a third-party ban, and the reverse rule; no positive module allowlist.**
   Rooting at the binary is what was missing; an exact list refuses every future package by default, so it holds for every format;
   a positive module list would break Renovate bumps.
9. **The product binary drops the Bastion's tree and GUI bundle** (−4.1 MB): falls out of 1, held by the reverse rule.
10. **The sizes are written down once, not tested** ("a measurement is not a test").
11. **Landing order A → B → S, S last** (2.4): A and B touch nothing the other features touch; S is mechanical and re-runnable.
12. **One builder, three packages** (rule 10: a builder owns a whole feature). If a slot is free, S's tool can start in parallel from
    Monday; it lands last either way.
13. **B is verified by one local `e2e.sh bastion` run** (the e2e legs no longer gate a release; the owner's rule of 2026-11-10 makes a red
    one mine to fix, so it is run before landing).

---

## 4 · Not verified, and the gaps

- **Docker Hub repository `guidedtraffic/quader-bastion`.** Not checked whether it exists, whether `DOCKERHUB_PAT` may create it on the
  first push, or whether a repository created by a push is public. The owner's cluster pulls without a credential (verified: no
  `imagePullSecrets` in his Bastion's values), so a private repository would stop his Bastion at the first release after B. **For the
  owner before that release:** create `guidedtraffic/quader-bastion` as a public repository on Docker Hub (a repository setting, outside
  the agent's mandate), or confirm that pushes create public repositories in that namespace.
- The other seven features' file sets: their plans were not written when this was planned; 2.4's overlap column is inferred from their
  one-line descriptions.
- The size after S (~43.3 MB) and the module count after S (57) are estimates: the cluster step was measured (43.5 MB, jsonschema gone),
  the rest computed on the import graph; the release image's size depends on the real UI bundles.
- CI minutes for B are estimates from one local cold compile (88 vs 167 CPU-s); the Trivy and Scout times were not measured.
- Whether the release workflow's new steps work can only be shown by a release (or `build.yml`'s dispatch, which runs the chart check only).
- Checked: nothing in the owner's Flux repository names `--role` (grep), so his Flux checkout needs no change for A or B.
