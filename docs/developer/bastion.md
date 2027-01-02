# The Bastion: contracts

Status: the contracts of phase 5b are laid (the shared types, interfaces, schema, routes, configuration and the skeleton of the
role) and the role is built: package 1 (registrations and the `bst` token), package 2 ([the main installation's
interface](#package-2-the-main-installations-interface)), package 3 ([marking, the write probe and the read
shape](#marking-the-write-probe-and-the-read-shape-package-3)), package 4 ([the link to the main installation](#the-link-to-the-main-installation-package-4a),
[the engine](#the-engine-package-4b) and [how the role is wired](#how-the-role-is-wired-package-4c)), package 5 ([the cache backends](#the-cache-backends-package-5)),
package 6 ([shared state and guard](#shared-state-and-the-guard)), package 7 (the alert rules' metric inputs,
[_rules.tpl](../../deploy/helm/quader-bastion/templates/_rules.tpl)) and package 8 (the screen, client setup and the manual); the end-to-end suite of R-BAS-049 on kind
is described in [e2e.md](e2e.md#the-bastion-tests), the client case of R-BAS-060 in [the set oci](e2e.md#the-bastion-case-of-the-set-oci). The specification is
[spec/bastion.md](../spec/bastion.md) (R-BAS-001 to R-BAS-049, decisions Q-BAS-1 onward), its security perspective [security/bastion.md](../security/bastion.md), the plan
[the roadmap](../coverage/roadmap.md#after-the-beta-p1).

The Bastion is a binary of its own, `quader-bastion` ([cmd/quader-bastion](../../cmd/quader-bastion/main.go): `--config`, `--log-level`,
`--version`, no subcommand), with a configuration tree of its own, no PostgreSQL, no sign-in and a client listener that mirrors the main installation's package URL space, beside which it serves, when its registration's switch
`gui` is on, a read-only web interface of its own for anonymous visitors ([W-35](#w-35-the-web-interface-its-packages-and-where-each-part-lives)). This page is for the eight developers who build it in
parallel: it says which package owns which file, which seams join them, how a request travels, and how to run the role.

## What to have in your head first

- **Two sides, one wire.** The Bastion's code is [internal/bastion/](../../internal/bastion); the main installation's side is
  [internal/bastionmain](../../internal/bastionmain) (seams), [internal/api/v1](../../internal/api/v1) (the operations) and the chain stage.
  The wire contract both import is [internal/bastion/iface](../../internal/bastion/iface); it changes only with `InterfaceVersion`
  ([the guard](#the-interface-guard)).
- **The Bastion's binary links no subsystem of the main installation.** An allow-list rule of the archtest
  ([bastion.go](../../internal/archtest/bastion.go), R-BAS-001, `CheckBastionBinary`) holds `cmd/quader-bastion` and `internal/bastion/**` to
  the platform packages of `bastionAllowed()`; `internal/cluster/kv` (the Valkey client) is allowed for `shared` only, `internal/blob/s3`
  for `cache` only, and `internal/formats/huggingface/xet` (the Xet synthesis, a leaf of the standard library and lz4) for `engine` only
  (`bastionScoped()`, Q-BAS-570). The rule is transitive, rooted at the binary and has no exception
  ([Q-BAS-129](../spec/bastion.md#q-bas-129--the-import-rule-follows-the-dependency-closure-of-the-bastions-binary-and-lists-what-it-cannot-narrow)):
  what an allowed package imports must be allowed too, and anything else fails the rule with the chain from the binary. That holds
  because the platform packages are split ([below](#the-split-of-the-platform-packages-measured-2026-12-10)): the Bastion links
  `cluster/kv` and not the change log of `internal/cluster`, the core of `internal/httpserver` and not the caller of
  `httpserver/caller`, the S3 client of `blob/s3` with the port `blob/object` and not the backup half `blob/s3/s3target`. A change that
  makes a shared package import a subsystem fails here; split the package rather than allow the subsystem.
  `internal/config` is shared whole
  ([H-2585](../spec/bastion.md#h-2585--the-bastions-binary-carries-the-main-installations-configuration-types-and-their-validation)), and
  `TestR_BAS_001_TheRoleOpensNoConnectionToPostgreSQL` ([server](../../internal/bastion/server/nopostgres_test.go)) starts the role with a
  trap where PostgreSQL would be. Two more rules hold the binary: `CheckBastionModules` follows its closure into third-party code and
  refuses the libraries of `bastionModuleBans()` (PostgreSQL's driver, `filippo.io/age`, the signing libraries, the management API's,
  `bbolt`), naming the chain, with none held; `CheckProductHoldsNoBastion` keeps every package of `internal/bastion/**` but `iface` and
  `cataloguebounds` out of `cmd/quader`, with no exception: the Bastion runs only from its own image, `guidedtraffic/quader-bastion`, and
  `quader serve` has no role `bastion` (W99-B).
  A main-side decision that reads the wire contract lives under `internal/bastionmain` (`servedknown` moved there for this rule).
- **The role builds real components only.** There is no placeholder client, cache, download buffer, guard or engine, and `engine.Deps` has no
  `Stubbed`: `server.New` fails when a component cannot be built, and `engine.New` refuses a missing dependency except `Deps.Shared`: a nil one is replaced by the local form (`shared.NewLocal`, one replica's worth), which is what the engine tests rely on; `server.New` always passes the real one. The operations of the
  management API are built; no `501 bastion_not_implemented` stub is left.
- **Every file has one owner.** The tables below name it. Shared files carry `>>> package n` markers
  ([wire_bastion.go](../../internal/app/wire_bastion.go)); edit your block only.
- **Tests carry the requirement ID** in their name (`TestR_BAS_0nn_<What>`), or in a comment for a contract or refusal test.

## Work packages and what they own

| # | Package | Owns (new files unless said) | Fills the seams |
|---|---|---|---|
| 1 | Registrations and the `bst` token type (R-BAS-004, R-BAS-005) — **built** | [bastion_registrations_api.go](../../internal/api/v1/bastion_registrations_api.go), [registrations.go](../../internal/bastionmain/registrations.go), [admin_bastion.go](../../cmd/quader/admin_bastion.go), [bastion.go](../../internal/auth/token/bastion.go) (issuance, revocation and validation of the type `bst`), [events_bastion.go](../../internal/audit/events_bastion.go); see [identity.md](identity.md#bastion-registrations-and-tokens-r-bas-004-r-bas-005) | `bastionmain.TokenAuthenticator` ([authenticator.go](../../internal/bastionmain/authenticator.go), built by `bastionAuthenticator` in the `package 1` block of `wire_bastion.go`) |
| 2 | Interface handlers, recognition (R-BAS-008 to R-BAS-012, R-BAS-015 to R-BAS-017) | [bastion_handshake_api.go](../../internal/api/v1/bastion_handshake_api.go), [bastion_check_api.go](../../internal/api/v1/bastion_check_api.go), [bastion_feed_api.go](../../internal/api/v1/bastion_feed_api.go), [bastion_downloads_api.go](../../internal/api/v1/bastion_downloads_api.go), the Recognize stage, the feed mapping over [bastion_feed.sql](../../internal/meta/postgres/queries/bastion_feed.sql), the contact upsert | `Stages.Recognize`; uses `ShapeResolver` |
| 3 | Marking and the write probe (R-BAS-013, R-BAS-014; the probe went with E15, the backstop stays, R-BAS-095) | **built**: [internal/api/bastionmark](../../internal/api/bastionmark) (the Mark stage and the `RouteObserver`), `authz.Engine.ReachOn` and `bastionmain.NewShapeResolver` (R-BAS-012), the notes of the lookups (`bastionmain.NoteMissing`), the calls in `internal/api/rawfiles`, kit check 12 | `Stages.Mark`, `RouteObserver`, `ShapeResolver` |
| 4a | The link to the main installation, its lifecycle and the download buffer (R-BAS-006, R-BAS-010, R-BAS-025 to R-BAS-028, R-BAS-039, R-BAS-042 to R-BAS-044) — **built** | [mainclient](../../internal/bastion/mainclient) (client, budget, token reload), [link](../../internal/bastion/link), [downloads](../../internal/bastion/downloads), [server](../../internal/bastion/server), [maintest](../../internal/bastion/maintest) | `mainclient.Client`, `mainclient.Budget`, `downloads.Buffer`, `Deps.Link` |
| 4b | The engine (R-BAS-018 to R-BAS-024, R-BAS-029) — **built** | [internal/bastion/engine](../../internal/bastion/engine) | `engine.Engine` |
| 4c | The integration of 4a, 4b, 5 and 6 into one role, and the end-to-end suite (R-BAS-043, R-BAS-048) — **built** | [server](../../internal/bastion/server) (the wiring), [roletest](../../internal/bastion/roletest), the engine's use of the cache, the guard and the link | none |
| 5 | Cache backends, eviction, integrity (R-BAS-030 to R-BAS-032) — **built** | the two backends, `Cache`, `Fill`, the sweep in `internal/bastion/cache/…` | `cache.Backend`, `cache.Cache` |
| 6 | Valkey, rate limits, failed-auth timeout, blocking (R-BAS-034 to R-BAS-037) — **built** | the Valkey implementation of `shared.*` in `internal/bastion/shared/…`, `guard.New` and its `Instance`, the Valkey mechanism in `internal/cluster/kv/valkey_bastion.go` | `shared.State`, `guard.Guard` |
| 7 | Metrics' consumers (R-BAS-040) | the PrometheusRule's metric inputs (the names are defined); the download buffer went to 4a | none |
| 8 | UI, client setup, manual (R-BAS-007) | the Bastions screen ([web-ui.md](web-ui.md#the-bastions-screen)), the `bastion=` parameter of `getClientSetup` ([packages_api.go](../../internal/api/v1/packages_api.go), [packages.md](packages.md#client-setup)), the **Install from** select of the setup page and **From** of every command panel (W-41's D2), [docs/manual/bastion/](../manual/bastion/what-a-bastion-is.md) (built) | none; reads `BastionGet` and `BastionLastBaseURL` through `PackageServices.Bastions` |

The contract work (this page's author) owns [internal/bastion/iface](../../internal/bastion/iface), the schema, the OpenAPI document,
the configuration trees and the skeleton. A change to one of those in a work package is a contract change: say so in the review.

**Every format (packages A to D built).** The owner decided on 2026-11-22 that a Bastion serves every format as the main
installation does; the specification is [Every format](../spec/bastion.md#every-format) (R-BAS-050 to R-BAS-060). Its four work packages,
with the directories each owns and what each needs verified with a real client before it lands:

| # | Package | Owns | Depends on | Verified before landing |
|---|---|---|---|---|
| A | The two contracts and kit check 19 (R-BAS-057's wire, R-BAS-058) — **built** | `internal/formats` (`catalog.Facts.Bastion`, `contract.txt`, ADR-238), `internal/formats/formattest` (check 19, four `testformat` defects), the facts of `internal/formats/oci` and `internal/formats/clamav`, every format's fixture where check 19 needs a case; `internal/bastion/iface` (version 4: the handshake's `formats` and `boundRepository`, `Quader-Bastion-Counted`, the registry token's syntax and the unverified reading of its principal kind, `interface.txt`); [formats.md](formats.md) | none | the kit over every format (`go test ./internal/formats/...`), the interface guard |
| B | The main installation's side (R-BAS-051's main side, R-BAS-052's shape cap and check, R-BAS-055's feed, R-BAS-057's handshake, R-BAS-059's marking) — **built** ([below](#what-package-b-left-for-c)) | `internal/bastionmain` (the backstop admits `/v2/`, the feed mappings), `internal/api/bastionmark` (the shape cap, `insufficient_scope`, the counted marking, the write refusal's image prefix), `internal/api/v1` (`bastion_check_api.go` below `/v2/`, the handshake's table), `internal/api/registry` (the token service and the catalog tell the marking their kind), `internal/formathost` (the counted note), the `package 2` and `package 3` blocks of `wire_bastion.go`; the main side's sections of this page | A | the unit tests of its packages; no client reaches the main side through a Bastion before C |
| C | The Bastion's side (R-BAS-050 to R-BAS-054, R-BAS-056, R-BAS-059's reporting) — **built** ([The engine's side of every format](#the-engines-side-of-every-format)) | `internal/bastion/engine`, `internal/bastion/link` (the table), `internal/bastion/maintest`, `internal/bastion/roletest`, the `bastion` section of `internal/config` (`fill_wait_max`), `deploy/helm/quader-bastion` (the value and its schema), `test/integration/bastion`; the engine's sections of this page | A; its integration tests also B | `docker login`, `docker pull` cold and warm, `podman pull`, `crictl pull` through a Bastion run locally against the local stack; `apt-get update` and `apt-get install` in Debian 13 and Ubuntu 24.04; `ansible-galaxy collection install`; `freshclam` 1.5.5 once; the numbers written on this page |
| D | The client case on kind, the manual (R-BAS-060) — **built** ([The Bastion case of the set oci](e2e.md#the-bastion-case-of-the-set-oci)) | `test/e2e` (`TestOCI_R_BAS_051_ThroughABastion` in the set `oci`), `deploy/dev` (a Bastion release for the leg, the main installation's values for its host), [e2e.md](e2e.md), the manual pages that say a Bastion serves no Debian or images: [What a Bastion is](../manual/bastion/what-a-bastion-is.md) (what a Bastion is), [manual/formats/apt-packages.md](../manual/formats/apt-packages.md) (endpoints and the Bastion), [manual/formats/client-setup.md](../manual/formats/client-setup.md) (install through a Bastion) | B, C | the e2e case green on the kind cluster |

B and C run in parallel after A, in disjoint directories; C's integration tests in `test/integration/bastion` need B on the same
commit, so C lands after B. The manual is changed by D and not before, because it describes what a running installation does.

**The handover per blob (the wire and the main installation's side for plain copies built, the Bastion's side not).** The owner's decision
12 (b) of 2026-11-22, a link and the data key per released blob, so that a Bastion reads large files from the main installation's object
store itself ([The handover per blob](../spec/bastion.md#the-handover-per-blob), R-BAS-070 to R-BAS-079). Its five packages, what each owns
and after which package of the signed links, several connections and the encryption each starts, are on
[bastion-handover.md](bastion-handover.md); it raised the interface to version 6. On the main installation, the registration's member
`handover` ([registrations.go](../../internal/bastionmain/registrations.go)) and the replica's snapshot of it
([handover.go](../../internal/bastionmain/handover.go)) decide with the recognition's offer (`Recognition.Offer`, read and taken out of the
request by the Recognize stage) whether the serve point may hand a forward over; the decision is
[downloadlinks/handover.go](../../internal/downloadlinks/handover.go)'s, the value reaches the marking through `bastionmain.NoteHandover`,
and the marking stage writes the class `handover` and `Quader-Bastion-Handover` ([mark.go](../../internal/api/bastionmark/mark.go)).

**Read shapes per package (built).** The development agent's decision of 2026-11-22 on Q-BAS-167, option (b): a registry token
and every reader narrowed by package can be `full` on one package, so a warm image pull costs the main installation its token request and one
check instead of a request per manifest and blob ([Read shapes per package](../spec/bastion.md#read-shapes-per-package), R-BAS-080 to
R-BAS-088). Its four packages, what each owns and their order are on [bastion-package-shapes.md](bastion-package-shapes.md); it raises the
interface to version 5, before the handover.

What package A left for B and C (the interface is at version 4; B fills the handshake's table and the counted marking, C reads them; a
main installation that sends `"formats": []` gives the Bastion an empty table, which serves nothing below `/v2/` and gives every format the
defaults):

| Piece | Where | Who uses it |
|---|---|---|
| `iface.Handshake.Formats` (`iface.HandshakeFormats`, entries `iface.HandshakeFormat{ID, RegistryRoot, ReplayHeaders, RateLimitedStatus, RetryAfterMaxSeconds, BoundPrefixes}`, `HandshakeFormat.CapRetryAfter`) and `Handshake.BoundRepository` (omitted when empty); `HandshakeFormats.Lookup` (the defaults for a format the table does not name: no replay headers, 429, the true wait), `RegistryRoot`, `Validate` | [iface/wire.go](../../internal/bastion/iface/wire.go) | B fills one entry per format of `formats.List()` with routes from `catalog.Facts`: `Bastion.ReplayHeaders`, `Bastion.RateLimited()`, `Bastion.RetryAfterMax` in seconds (interface version 7, R-BAS-091), `RegistryRoot`, `BoundPrefixes()`, empty slices rather than nil; C keeps the table on the link (`link.State.Formats`, `BoundRepository`) and validates it (built) |
| `Marking.Counted`, written as `Quader-Bastion-Counted: download` by `Marking.Set` and read by `ParseMarking` | [iface/marking.go](../../internal/bastion/iface/marking.go) | B sets it from the item store's download note; C records it on the entry (`cache.Entry.Counted`, built) |
| *Since version 40 (Q-BAS-106140):* `Marking.Transfer`, written as `Quader-Bastion-Transfer: true`: a stored file that a document's route answers | [iface/marking.go](../../internal/bastion/iface/marking.go) | `marking` of [mark.go](../../internal/api/bastionmark/mark.go) sets it from `Absence.Downloads`; the engine keeps it as `cache.Entry.Transfer`, `privDoc.Transfer` and `fillRun.transfer`, and `serveEntry`, `servePrivate`, `serveFill`, `serveBuffered`, `passThrough` and the `304` of `onShared` for a caller's copy admit by it. A new place that writes a body asks the mark beside the class |
| *Since version 41 (Q-BAS-115890):* `Configuration.TokenAsPassword`, whether the main installation accepts a token as a password | [iface/configuration.go](../../internal/bastion/iface/configuration.go) | `bastionConfiguration` of [wire_bastion.go](../../internal/app/wire_bastion.go) sets it from `auth.clients.basic.enabled`; `refusePassword` of [engine/credential.go](../../internal/bastion/engine/credential.go) reads it wherever a request's credential is read (`readPath`, `readTokenForm`) |
| *Since version 42 (Q-BAS-30161):* `DownloadsRequest.Stream` and `Sequence`, the number of a batch that counts something: an event without an `id`, a `dropped` count or usage | [iface/wire.go](../../internal/bastion/iface/wire.go) (`ValidateNumber`) | `number` of [downloads/reporter.go](../../internal/bastion/downloads/reporter.go) gives it, `takeBatch` of [bastionmain/downloads.go](../../internal/bastionmain/downloads.go) takes it once |
| *Since version 42 (Q-BAS-151980):* `HandshakeFormat.ConstantRoutes`, the paths of a format with one answer for every caller | [iface/wire.go](../../internal/bastion/iface/wire.go) (`ConstantRoute`) | `constantRoutes` of [bastion_handshake_api.go](../../internal/api/v1/bastion_handshake_api.go) fills it from `formats.Route.Constant`, `handshakeFormats` of [wire_bastion.go](../../internal/app/wire_bastion.go) empties it for a closed default endpoint; `answerConstant` of [engine/constant.go](../../internal/bastion/engine/constant.go) answers, with the main installation's function `content.Constant` |
| *Since version 43 (Q-BAS-182335):* the document `packages/<id>/state` of the public catalogue (`CataloguePackageStateDocument`: `unread`, `withheld`), and `unread` in a version's state | [iface/catalogue.go](../../internal/bastion/iface/catalogue.go) (`CataloguePackageState`) | `packageState` of [catalogue/failure.go](../../internal/bastionmain/catalogue/failure.go) writes it; [package-state.ts](../../web/src/bastion/data/package-state.ts) reads it after a `404`, [gui/seo.go](../../internal/bastion/gui/seo.go) for a search engine |
| `RegistryTokenPrefix`, `MaxRegistryTokenBytes`, `RegistryTokenWellFormed`, `RegistryTokenAnonymous` | [iface/regtoken.go](../../internal/bastion/iface/regtoken.go) | C's credential step below `/v2/` (Q-BAS-185; built, `parseCredential`) |
| *Since version 26 (RS-21, Q-BAS-563):* `Handshake.BoundFormat` and `Handshake.ValidateBinding`; `SignedTokenRequestWellFormed`; `DownloadGrantPresent`, `DownloadGrantExpiry` | [iface/wire.go](../../internal/bastion/iface/wire.go), [iface/signedrequest.go](../../internal/bastion/iface/signedrequest.go), [iface/downloadgrant.go](../../internal/bastion/iface/downloadgrant.go) | the link's handshake check, the engine's `classify`, `signedRequest` and `grantCredential`; `TestR_BAS_019_ABastionReadsTheFormOfEveryGrantTheMainInstallationMints` holds the grant's form equal to `downloadgrant`'s |
| *Since version 27 (FC-45, Q-BAS-570):* `HeaderSource`, `SourceAsk` with `String` and `Set`, `SourceAskFrom`; `RegistryTokenXet` | [iface/source.go](../../internal/bastion/iface/source.go), [iface/regtoken.go](../../internal/bastion/iface/regtoken.go) | the engine's `sourceAsk` and `xetToken` ([engine/xet.go](../../internal/bastion/engine/xet.go)), `mainclient.Forward.Source`; the main installation's `recognize` and `bastionmain.SourceMaxBytes`; `TestR_BAS_021_TheAskForASourceHasOneSpelling`, `TestR_BAS_052_AXetTokenIsReadAsTheTokenServiceWritesIt` |
| *Since version 28 (LO-90, Q-MVN-51):* `HandshakeFormat.MatrixParameters` | [iface/wire.go](../../internal/bastion/iface/wire.go) | the handshake's `BastionFormatTable` sets it from `catalog.Facts.MatrixParameters`; the engine's `cutMatrix` ([request.go](../../internal/bastion/engine/request.go)) reads an address of such a format without its matrix parameters before `classify` (`TestR_BAS_018_AnAddressWithMatrixParametersIsReadAsTheAddressWithoutThem`) |
| `catalog.RepresentationHeaders()` (what a cached answer replays besides the format's declared headers) and `catalog.PerRequestHeaders()` | [catalog/bastion.go](../../internal/formats/catalog/bastion.go) | C's `keepHeader`, `representationHeaders`, `perRequestHeaders` and `neverReplayed` follow them, held by `TestR_BAS_053_TheEnginesHeaderListsAreTheCatalogs`; a hit carries the three content headers of R-ARCH-007 (Q-BAS-181, built by C) |
| The OpenAPI schema `BastionHandshake` with `formats` (required) and `boundRepository`, `BastionHandshakeFormat`, `x-quader-bastion-interface: 4` | [api/openapi.yaml](../../api/openapi.yaml) | B's handshake answers it |

### What package B left for C

What the Bastion meets on the wire from a main installation of this release; no interface member changed (version 4).

| Behaviour | Where | What C does with it |
|---|---|---|
| A forward of `/v2` and `/v2/…` (the repository routes, `_token`, `_catalog`) is admitted like `/api/<format>/…` and `/files/…`; any other family still answers `404 not_found` as problem details | `forwardable.Path`, asked by `Recognize` in [recognize.go](../../internal/bastionmain/recognize.go) | forwards the registry root to `bastion.main.packages_url` |
| Since interface version 8 the format table names `POST /v2/_token` a read route with a body and the Bastion forwards it at once with its form, which is served. A forward of a method the token service or the catalog does not answer (`PUT /v2/_token`, `POST /v2/_catalog`) answers that route's `405`, its body unread (Q-BAS-189) | `tellRoute` in [registry/bastion.go](../../internal/api/registry/bastion.go) | a write below `/v2/` never leaves the Bastion (R-BAS-095) |
| A token answer (`GET` or `POST /v2/_token`) is `pass` and its `Quader-Bastion-Subject` names the Quader token the token service accepted (`token=<id>; principal=<id>; expires=<s>`), `invalid` on its `401`, `anonymous` for an anonymous token request and before its verdict, on its `429`, `503` and `405` (the chain's caller; a route the chain's stage authenticates states `invalid` there, and only a `401` is a rejection, Q-BAS-599); the catalog is `pass` with the chain's caller (Q-BAS-187) | `bastionmark.NoteCaller` in [mark.go](../../internal/api/bastionmark/mark.go) | keeps nothing of the answer (R-BAS-051); the subject is a true statement about the credential of the request |
| A forward of a write below `/v2/` that reaches the main installation anyway (the backstop) answers `403` `DENIED` in the distribution's shape: `This address is read-only: it serves downloads and accepts no uploads.` (`errs.ReadOnlyDetail`, every format alike since E16, R-BAS-099 row 1) | `readOnly` in [mark.go](../../internal/api/bastionmark/mark.go) | refuses the write itself in the same shape and text, and sends none (R-BAS-095) |
| A registry token's `Quader-Bastion-Read` is never `full` (an anonymous registry token's neither), and its subject is the token it was issued for with the registry token's expiry; the check answers the same (`partial` at most, `expiresAt` the registry token's) | `bastionmain.CapRegistryShape`, [bastion_check_api.go](../../internal/api/v1/bastion_check_api.go) | serves a registry token per URL after a conditional request (R-BAS-022) |
| The check of a credential with the prefix `qdr_rgt_` is answered as the stage verifies a registry token below `/v2/`; a wrongly signed or expired one is `invalid` | `bastionRegistryCheckPath`, `bastionCheckStage` in [wire_bastion.go](../../internal/app/wire_bastion.go) | sends registry tokens to the check like every credential |
| A handler's `401` to an accepted token carries that token, not `invalid` (Q-BAS-604); a `401` whose `WWW-Authenticate` says `error="insufficient_scope"` also the anonymous subject of an anonymous registry token | `state.marking`, `insufficientScope` in [mark.go](../../internal/api/bastionmark/mark.go) | counts no failed authentication and keeps no `invalid` answer for it |
| `Quader-Bastion-Counted: download` on a `200` whose serve counts a download: every item-store serve (every format's artifacts and documents; local, remote hit and virtual), the remote engine's artifact answer (a remote's first fill), `/files/`, and `ItemStore.RecordDownload` (a remote OCI tag's manifest, recorded before its status line); never on `304`, `HEAD` or `206`. Every call of `items.Store.Served` for a stored item, the one place the main installation counts, is preceded by the note; the record of a body the remote engine did not store is not (Q-REPO-605). Also on a miss streamed before its commit failed, which is not counted, until the Bastion revalidates the entry (Q-BAS-578); not on a pass-through or a held fill the object store refused (Q-BAS-576) | `bastionmain.CountingWriter`, `NoteCounted` in [ingest.go](../../internal/formathost/ingest.go) (`Serve`, `RecordDownload`), [remote.go](../../internal/formathost/remote.go), [rawfiles/handler.go](../../internal/api/rawfiles/handler.go), `recordTagFetch` in [remote_handlers.go](../../internal/formats/oci/remote_handlers.go) | records it on the entry and reports every serve of it (R-BAS-059) |
| The handshake's `formats`: one entry per format with routes (every format but generic, which is served at `/files/`), the lists `[]` and never `null`; OCI's four headers and `["/v2/"]`, the `503` of ClamAV and Ansible Galaxy; `"formats": []` on a replica without the table. `boundRepository` only for a binding the match of `/v2/` honours (an existing repository of the registry root's format, Q-BAS-188), left out otherwise | `BastionFormatTable`, [bastion_handshake_api.go](../../internal/api/v1/bastion_handshake_api.go) | keeps the table on the link, validates it, classifies bound paths |
| The feed carries `content` entries for `oci.manifest.deleted`, `deb.package.deleted`, a `deb.coordinates.changed` that takes a file out of a suite (`mapCoordinates`), the signing keys' `.promoted` and `.retired` and `ansible.version.deleted`, with the repository and its virtual repositories; `ansible.tombstone.cleared` yields none | `mappers` in [feed.go](../../internal/bastionmain/feed.go) | drops the URL answers of those repositories, as for `package.deleted` |
| *Found by C's integration test and fixed with C:* the re-derivation of a recognized Bastion request (then the egress in `bastions.trusted_proxies`, since E13 the registration's `egress`) sets the binding of the host of the response base URL it resolved to, the Bastion's, on the default endpoint without a host set, where the resolver binds by the request's own host, the main installation's. Without it neither a forward below `/v2/` nor the handshake saw a binding of the Bastion's host | `bastionForwarded` in [wire_bastion.go](../../internal/app/wire_bastion.go) | classifies bound paths by `boundRepository` (`TestR_BAS_057_ABoundHostThroughABastion`) |

## Package 2: the main installation's interface

Requests of a Bastion meet these pieces in this order: the Recognize stage in the chain of the default endpoint
([recognize.go](../../internal/bastionmain/recognize.go): forward or interface call, token with the throttle, version, the route-family
backstop, the re-derivation of the forwarded headers, `Recognition`), the authentication function (`v1.BastionRouteAuth` admits an
interface call as the registration, every other request is the stage's; until E15 it admitted a write probe for routing), the
shared authorization step (`{bastion: true}`), then the handler. The four handlers are thin over the services of `v1.BastionServices`.

What the Recognize stage decides, in order (Q-BAS-115, Q-BAS-116):

1. **Forward or interface call.** `Quader-Bastion-Authorization` present: a forward, on every path, with the token of that header. Absent:
   an interface call when `routingSegments(r.URL.EscapedPath())` - the path split and decoded segment by segment, as `net/http.ServeMux`
   matches - starts with `api`, `v1`, `bastion`; the token is then the one of `Authorization`. Any other credential: an ordinary request.
2. **Token.** `TokenAuthenticator.Authenticate(ctx, raw, AuthRequest)` with the throttle of the sending address and its source
   (`RecognizeOptions.Throttle`, `.Source`, both from stage 5's resolution with `server.trusted_proxies`). The token service asks the
   throttle only after a cache miss; `ErrThrottled` is `429`, `ErrTokenInvalid` `401` and a count against the address.
3. **Version**: another one is `400 bastion_interface_mismatch`.
4. **Re-derivation** (R-BAS-017, Q-BAS-430, package E13): the stage sets `Recognition.FromEgress` when stage 5's client address lies in
   the networks of the token's registration (`RecognizeOptions.Egress`, the replica's `RegistrationSnapshot`); then
   `RecognizeOptions.Forwarded` (the composition root's `bastionForwarded`) resolves the request again with those networks trusted
   (`Resolver.AlsoTrusting`) and replaces the request information (`httpserver.WithResolved`) and the request log's address. Otherwise
   nothing is re-derived, the request line gets `bastion_egress` `unlisted`, or `none` where the registration lists no network (`Recognition.Egress`), and the check (`BastionCheck`) takes the address the request
   came from instead of its `clientAddress` (Q-BAS-432).
5. **Refusal** (R-BAS-014, Q-BAS-87320), over the request as resolved: a forward is judged by `forwardable.Path` and `forwardable.Refused`
   with the handshake's format table (`RecognizeOptions.Formats`) and the binding of its host (`.Binding`), so it answers `404`, `403
   read_only` or `400 malformed_request`; an interface call by `iface.Routes`, so another spelling is `404` and another method `405`; then a
   disabled registration's `503`.

| File | Responsibility |
|---|---|
| [bastionmain/recognize.go](../../internal/bastionmain/recognize.go) | `Recognize`, `RecognizeOptions`, `Throttle`, the interface metrics, the removal of the Bastion token from the request behind it; the refusal of what no Bastion sends (`forwardRefusal`, `routeRefusal`); a disabled registration's forward, check and catalogue read refused with `503 bastion_disabled` and its forwards tracked in `InFlight` (R-BAS-133); the offer of a handover per blob read into `Recognition.Offer` and `Quader-Bastion-Handover` taken out of every request (R-BAS-073) |
| [bastionmain/feed.go](../../internal/bastionmain/feed.go) | `Feed` (`Read`, `Position`; a cursor older than `system_state` `restored_at` answers reset, because the replay of a restore writes no audit event, `mustReset`, and the position of a handshake or a reset is the database clock then, `Feed.now`), `mapEvent`: the table of R-BAS-015 (`mappers`, one function per action) (`repository.narrowed` yields `content` for its repository and the virtual ones above it; `repository.updated` goes by the members it added and by another upstream address of a remote, Q-BAS-69350; `repository.claims_changed` goes through `claimsEntries`: a `global` claim among the added ones yields `grants`, claims of scope `members` yield `content`, a change that only removed or narrowed claims none, Q-BAS-146), `noFeedEntry`: the journaled events without an entry and why, the cursor (`feedCursor` refuses what the feed cannot have written, Q-BAS-850), the resets |
| [bastionmain/contact.go](../../internal/bastionmain/contact.go) | `Contacts.Record`: the contact upsert, the memory gate, the cap of 256 rows, the prune after 7 days (Q-BAS-69), a contact from outside the listed networks held back from the row of a replica heard from inside them, with its log line (`logOutside`, Q-BAS-15531), `bastion.contact`, the signal `bastion_base_url` of a new base URL (Q-BAS-499), `bastion.deployments.changed` in the upsert's transaction when the row raises the live deployments above one, counted from the registration's networks once it lists any (R-BAS-138, Q-BAS-15531); `Contacts.Deployments`: the handshake's `deployments`; `Release` |
| [bastionmain/sign.go](../../internal/bastionmain/sign.go), [bastion_sign.sql](../../internal/meta/postgres/queries/bastion_sign.sql) | the signs of a registration (R-BAS-9350): the rules and their kinds, `Case`, and `Signs`, the one writer of `bastion_sign`: `Raise` (opens, adds, opens again; one event an hour), `Acknowledge` (the opening its `firstAt` names), `CloseQuiet`; [sign_gauge.go](../../internal/bastionmain/sign_gauge.go) is its gauge `quader_bastion_sign_open`; `Registrations` reads the open ones into `Registration.Signs`, [bastion_signs_api.go](../../internal/api/v1/bastion_signs_api.go) shows and acknowledges them |
| [bastionmain/watch.go](../../internal/bastionmain/watch.go) | `Watch`, a component of every replica with a client listener (`bastionWatch` of [wire_bastion.go](../../internal/app/wire_bastion.go)): `Note` counts a case in memory, the writer hands the first case of a rule to `Signs.Raise` at once and further ones once a minute, `Flush` writes the rest at the stop; `CloseQuiet` once an hour |
| [bastionmain/watch_rules.go](../../internal/bastionmain/watch_rules.go) | the rules of a call (R-BAS-9350): `refusedCall` and `CheckCredential` (`forbidden_call`; a path, a `POST` or a check's value waits in `hold` for `OneReleaseFor`), `TokenElsewhere` and `lookUp` in a goroutine of its own, `Handshake`, `Called` and `SwitchedOff`, which `judgeCallers` decides at each flush by `BastionContactKnown` and `OffSince` of the snapshot |
| [bastionmain/tally.go](../../internal/bastionmain/tally.go) | what is counted of each registration in windows of time (R-BAS-9350): `measureTable` is the one list and names the rule each measure raises. A request adds to memory and nothing else: `Forwarded` and `AnonymousCheck` (a request without a credential by what it carries, `withoutCredential`), `BytesOf` (the body bytes the marking stage writes), `sampleFlights` (the forwards of `InFlight`, once a second), `connected` (listed or unlisted address), `Checked` (all, and those of a credential the installation does not know: `EndpointRules.Unknown` of the authentication stage, handed on as `ErrCredentialUnknown` by `bastionCheckStage`), and from the marking stage's `watch` `NotDistributed` (a `nameSet` of hashes) and `CredentialRefused`. `flushTaken` moves what is new into the windows every 10 s, the shared ones in one round trip of [valkey_bastion_watch.go](../../internal/cluster/kv/valkey_bastion_watch.go); the value of a window is the larger of the shared sum and the replica's own. `judgeTaken` compares a running window with the measure's `bound` under the registration's limits (`RegistrationSnapshot.Limits`) or with its `most`; `judgeEnded` judges `checks_refused` and `address` once, `judgeAfter` a window's end, on the counters read back; `address` needs no limits, only when the registration changed (`RegistrationSnapshot.Changed`) |
| [bastionmain/downloads.go](../../internal/bastionmain/downloads.go) | `Intake.Accept`: the budget of the registration (`EventBudget`; the composition root charges units of 100 events, a report of served downloads with rows one unit), `artifact.downloaded` per event, `bastion.downloads.dropped`; a batch's number taken once (`takeBatch`, `bastion_usage_report`, Q-BAS-30161) |
| [bastionmain/served.go](../../internal/bastionmain/served.go) | `acceptServed`: a report of the downloads a Bastion served from its cache (R-BAS-140), in one transaction its ID once in `bastion_spooled_event`, `BastionServedStamp` (the items that hold the content in the repositories the registration distributes, through a virtual repository its distributed members), `BastionServedNote` (`bastion_served`); `placeBack` turns the replica's times into distances from the receipt |
| [bastionmain/binding.go](../../internal/bastionmain/binding.go) | `RecordBoundHosts`: a replica's start compares the default endpoint's `host_roots` with `system_state` `bound_hosts` under its lock and records a change with `endpoint.host_roots.changed`, which the feed maps to `settings` (R-BAS-057, Q-BAS-579); called by `recordBoundHosts` of [wire_bastion.go](../../internal/app/wire_bastion.go) before the client listener opens |
| [bastionmain/access.go](../../internal/bastionmain/access.go) | `EndpointAccess`: the part of the configuration that decides whom the default endpoint answers, the opaque IDs of the key ring's keys among it, with the list of the keys that are not in it and why; `EndpointAccessRecord.Start` and `.Stop` compare a replica's values with `system_state` `default_endpoint_access` and record `endpoint.access.changed`; `narrowedAccess`, shared with the feed (R-BAS-012, Q-BAS-69360). `endpointAccessComponent` of [wire_bastion.go](../../internal/app/wire_bastion.go) calls them before the client listener opens and in the shutdown's flush. A new key of an endpoint fails `TestR_BAS_012_EveryKeyOfAnEndpointIsClassified` until it is in the list |
| [bastionmain/spooled.go](../../internal/bastionmain/spooled.go) | `SpooledLedger`: the IDs of spooled events in `bastion_spooled_event`, so the intake records a spool line delivered twice once (Q-BAS-546) |
| [bastionmain/snapshot.go](../../internal/bastionmain/snapshot.go) | `RegistrationSnapshot`: the replica's snapshot of the registrations, each one's switch of the handover per blob (R-BAS-071), the networks its Bastion connects from (R-BAS-017) and its disable (R-BAS-133, `Disabled`, `OnHardDisabled`), read by one statement (`BastionSnapshot`) at the start, on a change of the areas `bastion_handover` and `bastion_egress` and once a minute; the link checks asked again when a handover turns on; a network that overlaps `server.trusted_proxies` logged (Q-BAS-433) |
| [bastionmain/egress.go](../../internal/bastionmain/egress.go) | `ParseEgress`: the rules of a registration's networks (Q-BAS-431); `InEgress`, `EgressText` |
| [bastionmain/distribution.go](../../internal/bastionmain/distribution.go) | What a Bastion may distribute, the administrator's half (R-BAS-134): `AllowProject`, `RemoveProject` (its choices go by the trigger of 00159), `Projects` (a page with the totals), `Offered` (the Bastions a project's Owner chooses among); the events and the change area `bastion_distribution`. The Owner's half is the member `bastions` of [repository/bastions.go](../../internal/repository/bastions.go); the replays of the two removals are [distribution_replay.go](../../internal/bastionmain/distribution_replay.go) |
| [bastionmain/handover.go](../../internal/bastionmain/handover.go) | the replay of `bastion.handover.disabled` (R-BAS-071) |
| [bastionmain/egress_journal.go](../../internal/bastionmain/egress_journal.go) | the journal entry of networks removed from a registration and its replay (R-BAS-017) |
| [bastionmain/state.go](../../internal/bastionmain/state.go) | the disable of a registration (R-BAS-133): `setDisable` (the member, the area `bastion_configuration`, `bastion.disabled` or `bastion.enabled`), `StateOf` (the six states and the running requests, for the API and the command line), `replayDisable` (the journal's `bastion.disabled` and `bastion.deleted`) |
| [bastionmain/inflight.go](../../internal/bastionmain/inflight.go) | `InFlight`: the forwards each Bastion has in flight on this replica, which a hard disable cancels (`OnHardDisabled` of the snapshot) |
| [api/v1/bastion_services.go](../../internal/api/v1/bastion_services.go) | `BastionServices` (with `Formats`, `BoundRepository`, `Handover` (the snapshot the handshake reads) and the feed as `BastionFeedSource`, which `*bastionmain.Feed` implements), `writeInterface`, `BastionPrincipal`, `BastionRouteAuth` |
| [api/v1/bastion_handshake_api.go](../../internal/api/v1/bastion_handshake_api.go), [bastion_check_api.go](../../internal/api/v1/bastion_check_api.go), [bastion_feed_api.go](../../internal/api/v1/bastion_feed_api.go), [bastion_downloads_api.go](../../internal/api/v1/bastion_downloads_api.go) | the four operations; `BastionFormatTable` builds the handshake's format table (R-BAS-057); the check presents a registry token on `/v2/bastion-check` and caps its shapes (R-BAS-052), and answers its pairs per package in request order (`checkPackages`, R-BAS-083) |
| [app/wire_bastion.go](../../internal/app/wire_bastion.go) (the `package 2` block) | the Recognize stage, `bastionForwarded` (the re-derivation over the networks of the request's own registration, `bastionSnapshot`), `bastionEventBudget` (the limiter `bastion.download_events`), `bastionServices` (the table of `formats.List()`, `bastionBoundRepository`: the dispatcher's `RegistryBinding`, then `BoundRepository` for the format of each declared path, with the format's ID, Q-BAS-563), `bastionFormats` and `bastionBinding` (the format table and the binding of the request's host that the Recognize stage judges a forward with, Q-BAS-87320), `bastionCheckStage` (the default endpoint's stage with every family served, Q-BAS-190), the metrics, the throttle; `bastionTokens` and `bastionShapes` are the two accessors packages 1 and 3 fill |
| [audit/events_bastion_iface.go](../../internal/audit/events_bastion_iface.go) | `bastion.contact`, `bastion.downloads.dropped` (asynchronous), `bastion.deployments.changed` and `bastion.sign.opened`, `.continued`, `.closed` (transactional) |
| [meta/postgres/queries/bastion_contact_cap.sql](../../internal/meta/postgres/queries/bastion_contact_cap.sql) | the statement package 2 added to the contract's files |

Things other code now relies on: `caller.Credential.ExpiresAt` (the marking's `expires=` and the check's `expiresAt`), `caller.KindBastion`,
`httpserver.WithClient` (the check runs a credential for the caller's address), `httpserver.WithResolved` (the re-derivation),
`audit.Event.At`, `auth.NewAddressThrottle`, `postgres.IsNoRows`, `kv.Limiter.TakeNAt` (a request charged n units, n `INCR` in one transaction, at most `MaxTakeUnits`), and
`App.credentialStage`, which records nothing in the request log: `App.authenticate` does, so the check leaves the line of the registration
alone (Q-BAS-119). The kind `bastion` has an empty principal set in the decision point (`authz.kindBastion`). Recognition is also where the main installation's own hot path can be slowed by a Bastion: it adds a header lookup to every
request of the default endpoint and a store lookup only for a value that starts with `qdr_bst_`.

To replace a seam: `App.bastionTokens` returns package 1's `TokenAuthenticator` (without one, every Bastion token is invalid), `App.bastionShapes`
returns package 3's `ShapeResolver` (without one, the check answers `503`).

## Package tree

```text
internal/bastion/
├── iface/            the wire contract of both sides; stdlib only; guarded by testdata/interface.txt
├── forwardable/      what a Bastion forwards: path, method, credentials; both sides refuse with it; a leaf
├── cataloguebounds/  the figures of the public catalogue's transfer (page, batch, largest document) and the quoted places of its documents, outside the interface's shape; a leaf
├── answers/          the validity rules of R-BAS-020 and the feed log; a leaf
├── metrics/          every metric of R-BAS-040, defined once; a leaf
├── mainclient/       the client of the main installation: HTTPClient, SlotBudget, Reloader, TokenSource, errors; token file and holder
├── link/             the replica's standing connection: handshake, feed poll, reachable or not, mismatch, token lifetime; Guard wraps the client
├── settings/         the configuration the replica applies (R-BAS-093): Applied, Holder (Apply, LoadStored, For), Builtin, With/From
├── throughput/       the cap on the bytes the replica reads (R-BAS-097): Pacer (Admit, Running, Reader, CatalogueReader), the paced reader
├── handover/         the link client of a handover per blob and the readers of a plain and an encrypted copy (R-BAS-074); imports blobcrypt
├── cache/            Backend, Entry, the HMAC Signer; the volume and bucket backends, Cache, Fill, the sweep, Fault (a test's switch)
├── shared/           the shared state (limiters, block list, timeouts, flight lock, sweep and catalogue leases, answer records): the local form and the Valkey form
├── catalogue/        the public catalogue of the web interface (W-35's P7): the sync, the store in the cache backend, the age, the feed's hooks, the Reader
├── guard/            Guard (R-BAS-035 to R-BAS-037): Instance, the verdicts, the address key (an IPv6 address counts as its /64); Ceiling (R-BAS-094)
├── downloads/        Buffer of download events and its Reporter (R-BAS-039)
├── engine/           Deps, Engine: the request flow of R-BAS-018 to R-BAS-029
├── server/           the process of the role: telemetry, token, TLS, listeners, health, the wiring of every component, drain
├── maintest/         an in-process main installation (httptest TLS), an object store for the handover, doubles for the tests of the Bastion; a test helper
└── roletest/         the end-to-end scenario of the whole role in one process (R-BAS-048); a test helper
internal/bastionmain/ the main installation's seams (a domain package)
```

<details>
<summary>File → responsibility</summary>

| File | Responsibility |
|---|---|
| [iface/version.go](../../internal/bastion/iface/version.go) | `InterfaceVersion` |
| [iface/routes.go](../../internal/bastion/iface/routes.go) | the route paths (the four of the interface and the three of the catalogue), the query parameters, the operation names, the mirrored path families |
| [iface/headers.go](../../internal/bastion/iface/headers.go) | every header name of R-BAS-008, R-BAS-013, R-BAS-014, R-BAS-017, R-BAS-059 (`Quader-Bastion-Counted`), R-BAS-096 (`Quader-Bastion-Transfer`), R-BAS-082 (`Quader-Bastion-Package`, `Quader-Bastion-Package-Read`) and R-BAS-073 (`Quader-Bastion-Handover`), R-BAS-096 (`Quader-Bastion-Limits`) and the contact's `Quader-Bastion-Edge-Limit` and `Quader-Bastion-Catalogue-Kept` (R-BAS-010), the counted value, the token prefix |
| [iface/marking.go](../../internal/bastion/iface/marking.go) | `Class`, `Read`, `Marking` (Set, Parse, Strip; `Counted`; `Package` and `PackageRead` with the five refusals of R-BAS-082 in `parsePackage`), `SubjectKind`, `Subject` and its header form |
| [iface/package.go](../../internal/bastion/iface/package.go) | the package names of the interface: `ValidPackage`, `MaxPackageBytes` (512) and the strict percent-encoding of `Quader-Bastion-Package` (R-BAS-082) |
| [iface/cursor.go](../../internal/bastion/iface/cursor.go) | `Cursor` and the synthetic `t:<RFC 3339>` form |
| [iface/wire.go](../../internal/bastion/iface/wire.go) | the bodies of the handshake (with the format table `HandshakeFormats` and `BoundRepository`, R-BAS-057), check (one credential, one repository, one shape, R-BAS-011), feed and downloads, `FeedKind`, `DecodeStrict`, `Marshal` |
| [iface/regtoken.go](../../internal/bastion/iface/regtoken.go) | the registry token's form below `/v2/` and the unverified reading of its claims of payload version 3 alone (Q-BAS-339, Q-OCI-283): the anonymous claim (R-BAS-052, Q-BAS-185), the grant (`RegistryTokenGrant`, `RegistryGrant.Pulls`, Q-BAS-246) and the expiry (`RegistryTokenExpiry`, Q-BAS-252) |
| [iface/configuration.go](../../internal/bastion/iface/configuration.go) | the handshake's `Configuration` (switches, limits, the place's table, flood, slots, throughput, ceiling) and its `Validate` (R-BAS-093) |
| [iface/usage.go](../../internal/bastion/iface/usage.go) | the reporting batch's `UsageReport` and `ReplicaStatus` with their bounds and the report's `Stream` and `Sequence` (R-LIM-045), a block's reason among them (`blockReasons`, Q-BAS-851: a new reason of the guard is added there too); the status's `SharedState` and the words of `Sharing`, which `shared.Sharing` and `quader_bastion_shared_state` reuse (R-BAS-137) |
| [iface/contact.go](../../internal/bastion/iface/contact.go) | the contact's headers: `EdgeLimit`, `ParseEdgeLimit`, `ParseCatalogueKept` (R-BAS-010) |
| [iface/catalogue.go](../../internal/bastion/iface/catalogue.go) | the public catalogue (R-BAS-101 to R-BAS-103): `CatalogueChanges`, `CataloguePublic`, `CatalogueBatch`, the frames (`WriteCatalogueFrame`, `ReadCatalogueFrame`) and the path grammar (`CataloguePath`, `ParseCataloguePath`) |
| [forwardable/forwardable.go](../../internal/bastion/forwardable/forwardable.go) | what a Bastion forwards: `Path` classifies a path (the families, the core routes of `/v2/`, the bound host), `Refused` judges the method and the credentials. A leaf that imports `iface` and `qname`; `testdata/refused.txt` holds its verdicts to the interface version, rewritten with `go test ./internal/bastion/forwardable -update-forwardable` after the version is raised |
| [cataloguebounds/bounds.go](../../internal/bastion/cataloguebounds/bounds.go) | the page of the change list, the batch and the largest document (Q-BAS-345) |
| [cataloguebounds/quotes.go](../../internal/bastion/cataloguebounds/quotes.go) | `QuotedText`: the places of a document that quote a package's own file, by JSON pointer (R-BAS-107); a format whose page shows a new one adds its pointer here |
| [iface/handover.go](../../internal/bastion/iface/handover.go) | the handover per blob (R-BAS-072, R-BAS-073): the offer `HandoverOffer`, the value `Handover` with `EncodeHandover`, `DecodeHandover` and `Check`, the data key `HandoverKey` that renders `[REDACTED]`, `ETagContentAddress`, and the copies of `S` and of the connection pattern ([Q-BAS-280](../spec/bastion.md#q-bas-280--the-wire-checks-storedsize-against-ssize-itself)) |
| [iface/problems.go](../../internal/bastion/iface/problems.go) | the problem codes of R-BAS-008, R-BAS-009, R-BAS-014 and R-BAS-029 |
| [iface/surface_test.go](../../internal/bastion/iface/surface_test.go) | the generator of the surface and the guard of R-BAS-009 |
| [answers/answers.go](../../internal/bastion/answers/answers.go) | `Answer`, `State.Check` (the four rules), `FeedLog` (Record, Prune, Reset) |
| [metrics/metrics.go](../../internal/bastion/metrics/metrics.go) | names, label values, `Metrics`, `New`, `Names` |
| [mainclient/mainclient.go](../../internal/bastion/mainclient/mainclient.go) | `Client`, `Forward`, `Response`, `Budget`, `Token`, `TokenSource`, `Options`, the errors |
| [mainclient/client.go](../../internal/bastion/mainclient/client.go), [mainclient/budget.go](../../internal/bastion/mainclient/budget.go), [mainclient/reload.go](../../internal/bastion/mainclient/reload.go) | `HTTPClient` (the four operations and the forward, TLS only, the slot held until the body ends), `SlotBudget`, `Reloader` |
| [link/link.go](../../internal/bastion/link/link.go), [link/guard.go](../../internal/bastion/link/guard.go) | `Link` (handshake, feed poll, `State`, `AnswerState`, `Watch`, `SetSink`, `Configuration`; the handshake hands its member `configuration` to `settings.Holder.Apply`), `Guard` (a refused token or a mismatch in any answer makes the replica unreachable) |
| [settings/settings.go](../../internal/bastion/settings/settings.go), [settings/holder.go](../../internal/bastion/settings/holder.go), [settings/builtin.go](../../internal/bastion/settings/builtin.go) | the configuration a replica applies (R-BAS-093): `Applied` (the wire's member and its flood figures, and the deployment's share of the slots, ceiling and throughput, as the replica decides with them; `Share`), `Holder` (`Apply` whole and atomically, `LoadStored`, `Current`, `For`, `Watch`), `With`/`From` (the configuration a request read at its start), `Builtin` (Q-BAS-327) and the defaults of Q-BAS-448 |
| [mainclient/token.go](../../internal/bastion/mainclient/token.go) | `ParseToken` (prefix, length, base62, CRC), `ReadTokenFile`, `Holder` |
| [cache/cache.go](../../internal/bastion/cache/cache.go) | the layout, `Backend`, `Entry`, `Usage` |
| [cache/fault.go](../../internal/bastion/cache/fault.go) | `Fault`: the switch with which a test makes the storage fail (`Options.Fault`); nil in production |
| [cache/sign.go](../../internal/bastion/cache/sign.go) | `Signer` (Sign, Verify, SignEntry, VerifyEntry), `KeyHash`, the signature domains (`configuration` for the stored configuration) |
| [cache/layout.go](../../internal/bastion/cache/layout.go) | `layout`: `plainLayout` (R-BAS-030's names) and `sealedLayout` (R-BAS-061's keyed names below the key's tree), `WithArea`, validation of every name that becomes a path or a key |
| [cache/core.go](../../internal/bastion/cache/core.go) | `backend`, the one implementation of `Backend` over a `store` and a `layout`: probe, spool, eviction sweep, audit spool, error counting; with a key it hands the writes and reads to sealed.go |
| [cache/crypt.go](../../internal/bastion/cache/crypt.go) | the cache key (R-BAS-061): `openSealer` reads the file by R-ARCH-021's rules, `sealer` (storage key, identifier, name key, keyed names, the key lookup), the record's frame in front of a body (Q-BAS-212), the binding of a plaintext to its name (Q-BAS-213), what counts as a refusal |
| [cache/sealed.go](../../internal/bastion/cache/sealed.go) | the sealed objects: writes through `blobcrypt.NewSection` and `Wrap`, reads through `Open`, `NewReader` and `NewRangeReader`, the plaintext size of a head |
| [cache/foreign.go](../../internal/bastion/cache/foreign.go) | the sweep of other layouts: the plain layout and other keys' trees, in a replica's first hour and while found (Q-BAS-215) |
| [cache/volume.go](../../internal/bastion/cache/volume.go), [cache/bucket.go](../../internal/bastion/cache/bucket.go) | the two stores: a directory, and S3 through `internal/blob/s3` |
| [cache/verify.go](../../internal/bastion/cache/verify.go), [cache/fill.go](../../internal/bastion/cache/fill.go) | the verifying reader with its hold-back, the `Fill` spool |
| [cache/store.go](../../internal/bastion/cache/store.go), [cache/sweep.go](../../internal/bastion/cache/sweep.go) | `Cache` (what the engine uses; `StoreConfiguration` and `LoadConfiguration`, the object `configuration/current.json` of Q-BAS-327), `New`, `NewVolume`, `NewBucket`, `Options`; `SweepOnce`, `RunSweeper` |
| [shared/shared.go](../../internal/bastion/shared/shared.go) | `Limiter`, `BlockList`, `FlightLock`, `SweepLease`, `AnswerStore`, `State` (with the catalogue's lease `Catalogue`), `NewLocal` |
| [catalogue/](../../internal/bastion/catalogue) | the public catalogue of the web interface (W-35's P7): see [its section](#the-public-catalogue-at-the-bastion-package-p7) |
| [gui/](../../internal/bastion/gui) | the read-only web interface (W-35's P9): see [its section](#the-web-interface-package-p9) |
| [shared/local.go](../../internal/bastion/shared/local.go) | the local forms: token buckets, sliding-window counters, block list, flights, answers in memory, all bounded |
| [shared/counts.go](../../internal/bastion/shared/counts.go) | `Counts` (`State.Counts`, nil without Valkey): the blocked addresses and the refused callers of the whole deployment, read every 5 s; a block whose entry failed is owed and entered before the next count, and a count that is not known is `nil` (R-BAS-037, Q-BAS-78250) |
| [throughput/throughput.go](../../internal/bastion/throughput/throughput.go) | the throughput of R-BAS-097: `Pacer` over `shared.Bytes` and the applied configuration; the buckets (total, anonymous share, the catalogue's half), the reservation per slice of 100 ms, `Admit` (a miss's first bytes within its queue time, else `mainclient.ThroughputError`), `Running` and `Reader` (paced, never refused), the class's hourly volume, `Export` (the limit's gauge) |
| [shared/bytes.go](../../internal/bastion/shared/bytes.go) | `Bytes`: the counters per name and window of the throughput (`State.Bytes`) and of the budgets (`State.Budget`, the key family `budget`), the replica's share in memory without Valkey with the expiry it was made with, `kv.BastionStore`'s `Claim`, `ClaimWithPrevious` (a claim that counts the previous window's counter too, the budgets' leases, Q-BAS-550), `Release` and `Add` with it |
| [budget/budget.go](../../internal/bastion/budget/budget.go), [budget/pace.go](../../internal/bastion/budget/pace.go) | the budgets of the Bastion's place (R-BAS-096): `SubjectOf` (the subject and rule of a request, Q-BAS-470), `Budgets` (`Charge`, `Limited`, `Blocks`), `Charge` (`Request`, `Count`, `Upstream`, `Bytes`, `Transfer` with the lease, `Pace`, `Served` and `Flush`, `Refused` and its block, `End`), Audit in `decide`, the codes of R-LIM-020 |
| [usage/usage.go](../../internal/bastion/usage/usage.go) | the replica's usage buffer (R-LIM-045, Q-LIM-308): rows per subject, credential, repository and rule in buckets of five minutes, the overflow rows, `Drain` |
| [server/status.go](../../internal/bastion/server/status.go) | `reporting`: what every flush of the download reporter carries, the usage and the replica's state (the cache's gauges and counters, `throughput.Pacer.Status`, the budgets' limited subjects, the blocks of the guard and the budgets), Q-BAS-474; `cache.shared` from the backend (`reporting.sharedCache`, the bucket's, Q-BAS-480); `sharedState` from `State.Sharing`, `State.Counts`, `bastion.replicas` and `bastion.min_replicas`, the revision in force and the replica's share of the throughput (R-BAS-137) |
| [shared/valkey.go](../../internal/bastion/shared/valkey.go) | `Open`, `New`, `Options`: the Valkey forms over `kv.BastionStore`, the limiters of R-ARCH-034 and the FlightLock, with the local forms as the fallback; the signing of answer records |
| [guard/guard.go](../../internal/bastion/guard/guard.go) | `Guard`, `Verdict`, `AddressKey` |
| [guard/instance.go](../../internal/bastion/guard/instance.go) | `New`, `Options` (`Figures`, the configuration of the decision), `Instance`: the limits of the classes anonymous, authenticated and `gui` (`Page`), the miss limits, the timeout, the blocking, `Blocks` (the blocks and timeouts the replica set, for its status) |
| [guard/ceiling.go](../../internal/bastion/guard/ceiling.go) | `Ceiling`, `NewCeiling`: the anonymous ceiling of R-BAS-094 over the shared state, which the slot budget takes (`mainclient.Ceiling`) |
| [server/shared.go](../../internal/bastion/server/shared.go) | `openShared`: builds the state and the guard (with the configuration holder's `For`) and closes them |
| [downloads/downloads.go](../../internal/bastion/downloads/downloads.go), [downloads/reporter.go](../../internal/bastion/downloads/reporter.go) | `Buffer`; `Reporter` (the bounded buffer, numbered batches sent in order and the one without an answer again as it was (`next`, `taken`, `rejected`, Q-BAS-30161), the usage in parts of at most `iface.MaxUsageRows` rows (`cutUsage`), the spool to the cache backend with that batch first and an ID per other event, the adoption of spool files) |
| [downloads/served.go](../../internal/bastion/downloads/served.go) | The count of the downloads served from the cache per repository and content (R-BAS-140): `countLocked` from `Add` whatever `recordDownloads` says, the cut every `iface.ServedEvery` into reports with an ID (`cutLocked`, `servedParts`), the reports that wait until taken, the loss, `LastServedReport` for the reported check `servedDownloads` (`addServedCheck` in [server.go](../../internal/bastion/server/server.go)) |
| [downloads/runs.go](../../internal/bastion/downloads/runs.go) | The marker of a running replica in the cache backend (Q-BAS-30160): `look` every minute (renew the own, list the others', note a loss for one that ended), `closeRun` from the drain. `servedParts` sends nothing before the first look. A test calls `look` with a moved clock |
| [engine/engine.go](../../internal/bastion/engine/engine.go) | `Deps`, `Engine`, `New` (hands the link its `AnswerSink`), `Start` and `Drain` (the janitor and the background tasks), `Ready` (the cache's first check) |
| [engine/request.go](../../internal/bastion/engine/request.go) | `ServeHTTP`, the request record `rq`, the steps of R-BAS-018 (host, block list, path, limits, credentials), the guard's verdict as a response |
| [engine/credential.go](../../internal/bastion/engine/credential.go) | `Authorization` (Bearer, Basic, `Token`, a bare token), the token syntax, the credential key (the SHA-256 of the token as Bearer; of `Basic <token>` for a password, by `parsePassword` for the header and the token form; of `Token <token>` and `Bare <token>`), the challenge |
| [engine/respond.go](../../internal/bastion/engine/respond.go) | the Bastion's own problem details, the mapping of the client's errors, the header filters |
| [engine/answerstore.go](../../internal/bastion/engine/answerstore.go) | answers in memory and in the shared store (a copy in memory that fails a rule is dropped and the shared record is read, Q-BAS-153), `putInvalid` (a rejection, and whether it is the period's first), negative entries, private copies, the `AnswerSink` the link calls |
| [engine/readflow.go](../../internal/bastion/engine/readflow.go) | the decision between hit, conditional request and miss, the first read of a caller without a shape answer (`firstRead`), the replay of a negative entry to a full reader, the collapsing of misses, the fetch of kept bytes that could not be opened (`refetch`) |
| [engine/linkflow.go](../../internal/bastion/engine/linkflow.go) | the link route `/files/-/<link>/<name>` (R-BAS-139): the link as the credential, the cache key with its SHA-256, the read flow without a check, `recordLink` (the link and its creator, whom a `principal` entry names), the one refusal and the route's headers |
| [engine/forward.go](../../internal/bastion/engine/forward.go) | the forwarded request, the handling of a marked response by its class, documents and refusals |
| [engine/fill.go](../../internal/bastion/engine/fill.go) | `fillRun`, the artifact fill that reads its source (the main installation's body, or a handover's direct read) into `cache.Fill` without the client, `newFillRun` and `runFill`, which both sources share, and `serveFill` with `streamFill`, which serve a client from the spool with the withheld tail, and `followFill` for a second caller |
| [engine/handover.go](../../internal/bastion/engine/handover.go) | the handover per blob at the Bastion: `offerFor`, `onHandover`, `checkHandover`, `fallback`, the continuation (`continuation`, `continues`, `turnToMain`), `directFill` and its one outcome, the mark and the cooldown |
| [handover/client.go](../../internal/bastion/handover/client.go), [handover/read.go](../../internal/bastion/handover/read.go) | the link client of R-BAS-074 (`Client`, `Open`, `Error` with its `Cause`, `ErrDigest`) and the readers of a plain and of an encrypted body (`Read`) |
| [engine/serve.go](../../internal/bastion/engine/serve.go) | serving a representation with RFC 9110 semantics, the stream with the withheld tail, the download event |
| [engine/budget.go](../../internal/bastion/engine/budget.go) | the budgets in the flow (R-BAS-096): `stepBudget` after the credential, `learnSubject` (Q-BAS-471), `chargeUpstream`, `admitRead` before a download is read for the cache, `admitTransfer` before one is written (`isTransfer`: an artifact, a file below `/files/`, a document marked a transfer), `payRead`, `endCharge` (a refused request, the lease), `refuseBudget` (R-LIM-020's codes in the format's shape), `statusWriter` |
| [engine/entries.go](../../internal/bastion/engine/entries.go) | the cache key and Vary, the entry through `cache.Cache`, freshness |
| [engine/write.go](../../internal/bastion/engine/write.go) | the refusal of a write (R-BAS-095) and the forward of a read route that takes a body |
| [engine/shape.go](../../internal/bastion/engine/shape.go) | `writeShaped`, the one renderer of the engine's own answers in the seven error shapes (R-BAS-095, Q-BAS-450); `pub` sets its challenge on a `401` and a `403` (`errs.PubChallenge`, R-PUB-023), `erlang-term` is `errs.ErlangTerm` below `<repository>/api/` and the text line elsewhere (Q-HEX-8120) |
| [engine/pair.go](../../internal/bastion/engine/pair.go) | a document and its detached signature as one pair (R-BAS-023, Q-BAS-45060): `paired` decides whether a half is served without a request, `pairUp` completes the pair after an answer of the main installation, `fetchHalf` asks for one half as the `GET` of a `HEAD` |
| [engine/family.go](../../internal/bastion/engine/family.go) | `classify`, which reads the link's state and calls `forwardable.Path`; the registry's challenge and the distribution's error shape of the Bastion's own answers below `/v2/` |
| [engine/registry.go](../../internal/bastion/engine/registry.go) | the core routes' flow (`versionChallenge`, `answerAnonymousToken`, `answerAnonymousCatalog`, `passCore`), the token service's form, the registry token's expiry, the shape cap, `insufficient_scope` |
| [engine/background.go](../../internal/bastion/engine/background.go) | the background refresh of a shape answer, and the check that learns the shape after an answer that taught none (`learnShape`) |
| [engine/quiet.go](../../internal/bastion/engine/quiet.go) | `WithQuietSlot`, `Quiet`: how a quiet verdict reaches the server's request log |
| [engine/lru.go](../../internal/bastion/engine/lru.go), [engine/flight.go](../../internal/bastion/engine/flight.go) | the bounded LRU, the single-flight and the `handle` of a flight that a fill takes over |
| [server/server.go](../../internal/bastion/server/server.go) | `Run`, `New`, `Start`, `Shutdown`; `buildDeps` and `wireLink` build and connect the components (the configuration holder over the cache, the slot budget with the ceiling, resized by the holder's watcher, the edge figure for the handshake), `Start` applies the stored configuration before the client listener binds, `runLink` runs the loops |
| [legal/legal.go](../../internal/bastion/legal/legal.go) | `New`: the Bastion's imprint and privacy notice of its own `ui.legal`, rendered in `server.New` with the README renderer (no image origins, its `server.base_url` as its own origin) and held for its web interface; `Pages(locale)`, `ETag`; served by the web interface at `/ui/data/v1/legal` (R-BAS-100, R-BAS-118) |
| [maintest/maintest.go](../../internal/bastion/maintest/maintest.go), [maintest/store.go](../../internal/bastion/maintest/store.go) | `Main`, the in-process main installation; `Faulty`, `MemSpool`; `Store`, the TLS object store of the handover's tests |
| [roletest/roletest.go](../../internal/bastion/roletest/roletest.go) | `Run`: the scenario of the whole role for one cache backend |
| [bastionmain/recognition.go](../../internal/bastionmain/recognition.go) | `Recognition`, `WithRecognition`, `RecognitionFrom` |
| [bastionmain/auth.go](../../internal/bastionmain/auth.go) | `TokenAuthenticator`, `BastionToken`, `ErrTokenInvalid` |
| [bastionmain/shape.go](../../internal/bastionmain/shape.go) | `ShapeResolver`, `Shape`, `CapRegistryShape` (a registry token is `partial` at most, R-BAS-052) |
| [bastionmain/shape_resolver.go](../../internal/bastionmain/shape_resolver.go) | `NewShapeResolver`: the resolver over `authz.Reacher`, the status of a `none` |
| [bastionmain/absence.go](../../internal/bastionmain/absence.go) | `Absence`, `WithAbsence`, `NoteMissing`, `NoteUnknown`, `NoteCounted`, `CountingWriter`: the per-request record of what the lookups and the counting serves found; `NoteHandover` and `MarksHandover`, the value of a handover per blob for the marking (R-BAS-073) |
| [api/bastionmark/mark.go](../../internal/api/bastionmark/mark.go) | `New`, `Marker.Stage`: the Mark stage, its observer, the marking at the status line, the backstop's write refusal, the strip; `NoteCaller` (the token service's caller); `watch`, which tells `bastionmain.Watch` a name that is not distributed and a refused credential, with `NoteRepositories` for what the registry root asks about without a route (a token request's scopes, a request its registry token's grant refuses) |
| [api/registry/bastion.go](../../internal/api/registry/bastion.go) | `tellRoute`: the token service and the catalog tell the marking their kind (R-BAS-051) |
| [bastionmain/route.go](../../internal/bastionmain/route.go) | `RouteObserver`, `RouteMatch`, `RouteDecision`, `WithObserver`, `ObserverFrom`, the kind names |
| [bastionmain/stages.go](../../internal/bastionmain/stages.go) | `Stages` (Recognize, Mark, Chain), `Stub`, `ErrNotImplemented` |
| [bastionmain/metrics.go](../../internal/bastionmain/metrics.go) | `quader_bastion_interface_requests_total`, `quader_bastion_forwarded_requests_total`, `quader_bastion_forwarded_bytes_total` (R-BAS-090: `markWriter.Write` in [bastionmark](../../internal/api/bastionmark/mark.go) adds every body byte of a recognized forward under the caller's class; `fillRun.class` gives the Bastion's `quader_bastion_fill_bytes_total` the class of the request that started the fill), `quader_bastion_refused_requests_total` with `RefusalReason` (`Metrics.CountRefusal`, called by the recognition and, for `switched_off`, through `BastionServices.SwitchedOff`) |

</details>

## Seams

| Seam | Declared in | Implemented by | Used by |
|---|---|---|---|
| Recognition result in the request context | [bastionmain/recognition.go](../../internal/bastionmain/recognition.go) | package 2 (the Recognize stage) | package 3, the shared authorization step ([authorize.go](../../internal/api/v1/authorize.go), built), the interface handlers (package 2) |
| `TokenAuthenticator` (raw token → enabled registration, token ID, expiry) | [bastionmain/auth.go](../../internal/bastionmain/auth.go) | package 1 (query `BastionTokenBySecret`, the token cache and revocation bound of R-AUTH-023) | package 2 |
| `ShapeResolver` (subject × repositories → full, partial, none, status) | [bastionmain/shape.go](../../internal/bastionmain/shape.go) | **package 3** (Q-BAS-51): `NewShapeResolver(engine)`, wired by `App.bastionShapes` | package 3 (marking), package 2 (check) |
| Route kind and coarse action to a middleware | `RouteObserver` in [bastionmain/route.go](../../internal/bastionmain/route.go); called by [dispatcher.go](../../internal/api/dispatch/dispatcher.go) after the match and after the decision and by [rawfiles/handler.go](../../internal/api/rawfiles/handler.go) (`routeOf`, `decided`) | package 3 ([bastionmark](../../internal/api/bastionmark/mark.go)) | package 3 |
| The chain stage | `Chain.Bastion` in [chain.go](../../internal/httpserver/chain.go) (built); `Stages` | package 2 (Recognize), package 3 (Mark), composed in [wire_bastion.go](../../internal/app/wire_bastion.go) | the default endpoint's chain only |
| The permission form `{bastion: true}` | [authorize.go](../../internal/api/v1/authorize.go) (built) | contract work | the four interface operations |
| `bst` is unknown to every other route | [token.Service.Check](../../internal/auth/token/validate.go) (built) | contract work | all |
| The token API does not see a `bst` token | `IdentityListTokens` and `IdentityTokenRow` in [identity.sql](../../internal/meta/postgres/queries/identity.sql) (built) | contract work | package 1 manages the tokens through `/bastions/{name}/tokens` and `bastion_registration.sql` |
| Last contact of a replica | [bastion_contact.sql](../../internal/meta/postgres/queries/bastion_contact.sql) | package 2 writes (`BastionContactUpsert`, `BastionContactPrune`) | package 1 reads (the token of each contact is `tokenId`, from which `tokenReplicas` of [bastion-state.ts](../../web/src/app/features/bastions/bastion-state.ts) says which replicas use which token, Q-BAS-115910; `BastionContactList`, `BastionContactListAll`, `BastionContactKnown` for the signs; `Presences` of [state.go](../../internal/bastionmain/state.go) says which replica runs, is silent or is an earlier one, once for the API, the page and `StateOf`, Q-BAS-78240), package 8 and the builder of the public catalogue (`BastionRecentBaseURLs`, R-BAS-135) |
| Feed inputs | [bastion_feed.sql](../../internal/meta/postgres/queries/bastion_feed.sql) | contract work | package 2 |
| `mainclient.Client`, `Budget`, `TokenSource` | [mainclient.go](../../internal/bastion/mainclient/mainclient.go) | package 4a (`HTTPClient`, `SlotBudget`, `Reloader`) | the link, the buffer, the engine |
| `engine.Deps.Link` and `link.AnswerSink` | [link.go](../../internal/bastion/link/link.go) | 4a (the link); the engine implements `AnswerSink` and calls `Link.SetSink` in `engine.New` | the engine |
| `cache.Backend`, `cache.Cache` | [cache.go](../../internal/bastion/cache/cache.go), [store.go](../../internal/bastion/cache/store.go) | package 5 | the engine (`Cache`), the download buffer (`Backend()` for the spool), the server (`RunSweeper`) |
| `shared.State`, `guard.Guard` | [shared.go](../../internal/bastion/shared/shared.go), [guard.go](../../internal/bastion/guard/guard.go) | package 6 (built: [Shared state and the guard](#shared-state-and-the-guard)) | the engine, the cache sweeper (`shared.State` is its `LeaseSource`), the download buffer (the claim of a spool file) |
| `downloads.Buffer` | [downloads.go](../../internal/bastion/downloads/downloads.go) | package 4a (`Reporter`) | the engine (`Add`), the server (`Run`, `Drain`, `SetEnabled`) |
| Metrics | [metrics.go](../../internal/bastion/metrics/metrics.go) | contract work | everyone; add no metric elsewhere |
| Problem codes | [iface/problems.go](../../internal/bastion/iface/problems.go), [errs/codes.go](../../internal/errs/codes.go) | contract work | everyone |

### The interface guard

[surface_test.go](../../internal/bastion/iface/surface_test.go) lists every exported declaration of `iface` (constants with values, types
with fields and JSON tags, functions) into [testdata/interface.txt](../../internal/bastion/iface/testdata/interface.txt), the version on the
first line. `TestR_BAS_009_TheInterfaceChangesOnlyWithItsVersion` fails when the code and the file differ. To change the interface:
raise `InterfaceVersion`, then `go test ./internal/bastion/iface -run TestR_BAS_009 -update-interface`; the regeneration refuses to write
a changed surface under an unchanged version. The OpenAPI document must name the new version in `x-quader-bastion-interface`
(`LoadDocument` checks it), and the release notes announce it. The interface is at version 6 since the wire of the handover per blob
([bastion-handover.md](bastion-handover.md), package 1): `Quader-Bastion-Handover` as the offer on a forward and as the value on an answer,
the class `handover`, the handshake's `handover`, and the types `HandoverOffer`, `Handover` and `HandoverKey` with every check of R-BAS-073
in [handover.go](../../internal/bastion/iface/handover.go). Version 5 was the read shapes per package
([bastion-package-shapes.md](bastion-package-shapes.md), P1). The interface is a leaf that imports nothing of the module: where a check needs a
rule of another package (the stored format's `S`, the connection pattern), the rule is written in `iface` and an internal test holds it to its
owner ([Q-BAS-280](../spec/bastion.md#q-bas-280--the-wire-checks-storedsize-against-ssize-itself)).

## Shared state and the guard

Package 6 built both. The server makes them in [server/shared.go](../../internal/bastion/server/shared.go) and hands `engine.Deps.Shared`
and `engine.Deps.Guard` over; it closes them (the Valkey client, the guard's gauge loop) at the end of the drain. Since W34-E9a the guard's
figures are no keys of the configuration file but the configuration the main installation sends (R-BAS-093): the guard reads them through
`Options.Figures`, the configuration the request read at its start ([The configuration a replica applies](#the-configuration-a-replica-applies)).

**What changed in the committed interfaces (a contract change, said here on purpose).** Package 4 reads this before it calls the guard.

| Where | Change | Why |
|---|---|---|
| `guard.Stub`, `guard.IsStub` | removed (and with them every other stub of the role, [below](#how-the-role-is-wired-package-4c)) | the stub is replaced (Q-BAS-94) |
| `guard.Verdict` | new field `Quiet`: the request is not to be logged one by one | a blocked address answers many requests, the guard logs one line per block (R-BAS-037); the server keeps such a request out of the request log ([how](#how-the-role-is-wired-package-4c)) |
| `shared.State` | new field `Timeouts` (a `BlockList` for the failed-authentication timeouts) | R-BAS-036 needs a timeout that outlives the counting window |
| `shared.Limiter` | `Add` and `Count` return the count **in the units of the configured value**: a local form multiplies its count by `bastion.replicas`; `Replicas()` stays but a caller need not use it | one comparison for every form (Q-BAS-92) |
| `shared.Limiter` | new `AddIfWithin(name, key, window, limit)`: counts the event only if the count with it stays within `limit` | a refused miss consumes nothing (Q-BAS-127); the miss limits use it, the failure and refusal counters keep `Add` |
| `kv.Limiter` | new `TakeUncharged` and `EstimateWithin` ([limiter_uncharged.go](../../internal/cluster/kv/limiter_uncharged.go)) | the Valkey forms of the same: a refusal counts itself in a counter of refusals (`<limiter>-refused`) that the estimate subtracts; no `DECR`, the Bastion's ACL has none |
| `shared.AnswerStore` | new `Swap`: a `Put` that returns the verified record it replaced | the replicas count one rejected credential once (Q-BAS-600); a replaced record that fails its signature is none |
| `shared.FlightLock` | on an error `held` is **true**: the replica fetches itself | the lock is an optimization (R-BAS-034) |
| `shared.SweepLease` | with Valkey unavailable the lease is held and `err` is nil | a sweep only deletes (R-BAS-031) |
| `shared.AnswerStore` | the Valkey form signs on `Put` and verifies on `Get`; the engine hands over the record and **does not sign** | Q-BAS-93; a record above 1 KiB (signature included) is refused with an error and kept in memory by the engine only |
| `kv.WithoutKeyspace`, `kv.BastionStore`, `kv.FlightKeyFromHash`, `kv.Limiter.Estimate` | new in `internal/cluster/kv` | the typed mechanisms behind the Valkey form ([valkey.md](valkey.md#the-bastions-keys)) |

**Where the engine calls the guard** (R-BAS-018). Every method takes the address as `guard.AddressKey` returns it.

| Step | Call | A refusal |
|---|---|---|
| 2, block list | `Blocked(addr)` | `429 address_blocked`, `Quiet`, `Retry-After` |
| 4, limits | `Challenge(addr)` for a request the engine answers with its own challenge (`challenged`, Q-BAS-167140), `Request(addr, credentialed)` for every other one past step 2, whatever its path (Q-BAS-525); `internal/bastion/gui` asks after `Blocked` `Page(addr)` for a `GET` or `HEAD` of its application and `Request(addr, false)` for `robots.txt`, the sitemap and any other method (`pageRequest`, R-BAS-117) | `429 rate_limited` |
| before a check or a forward for a credential with no usable answer | `AuthTimeout(addr)` | `429 auth_timeout`; nothing is sent to the main installation |
| before every request to the main installation (forward, check, conditional) | `Miss(addr, credentialed)` | `429 rate_limited` while hits keep being served |
| the main installation called the credential invalid | `FailedAuth(addr)` | none |

The guard decides and returns a `Verdict` (`Status`, `Code`, `RetryAfter`, `Reason`, `Quiet`); the engine renders the problem details of R-BAS-029,
sets `Retry-After` and the `RateLimit` fields, and counts `quader_bastion_refused_total{reason=Verdict.Reason}`. The guard counts the blocks it sets
(`quader_bastion_blocks_total`, `quader_bastion_blocked_addresses`) and logs `bastion address blocked` once per block. An error of the shared state
admits the request (Q-BAS-94). The exempt networks are the configuration's canonical prefixes, checked by the wire's `Validate`.

**The rules in one place.**

- **A limit admits up to its rate; a refusal consumes nothing** ([Q-BAS-127](../spec/bastion.md#q-bas-127--a-refused-request-or-miss-does-not-consume-the-limit-it-was-refused-by)).
  A client at 110 % of its limit is admitted at the limit, collects refusals at a tenth of its requests, and is far below the block threshold;
  a flood of several times the limit still reaches it. This is the other reading of R-ARCH-034's window: its `Take` charges refused requests
  (right for the main installation's logins), the Bastion's `TakeUncharged` does not.
- Request limits: a token bucket without Valkey, the sliding window of the admitted requests with it (limiters `bastion.requests_authenticated`,
  `bastion.requests_anonymous`, `bastion.requests_challenge`, `bastion.requests_gui`); the local rate and burst are divided by `bastion.replicas`. A figure that changes
  while the replica runs replaces the Valkey limiter under its name (`kv.LimiterSet.SetLimiter`, Q-BAS-449).
- Miss limits: the count of the admitted misses of the sliding minute (limiters `bastion.misses_authenticated`, `bastion.misses_anonymous`);
  the retry delay is 15 s. The sliding estimate can admit more than the limit around a window boundary
  ([H-474](../spec/bastion.md#h-474--the-sliding-estimate-of-a-limit-admits-more-than-the-limit-in-a-minute-that-spans-a-boundary)).
- Failed authentication (`limits.flood.failedAuth`, limiter `bastion.failed_auth`): the failure that brings the count of the window to `maxFailures`
  puts the address into the timeout (`Timeouts`, `timeoutSeconds`); the next credential without a usable answer is refused. A failure is a
  credential the main installation rejected; `stepCredentials` calls no `FailedAuth` for one it refuses by its form (Q-BAS-603). Anonymous requests and credentials with a usable answer
  are not the guard's to refuse.
- Blocking (`bastion.refusals`): every refusal of a request limit, a miss limit or the timeout counts; more than `threshold` within `window` blocks the
  address for `duration`, doubled for each earlier block within 24 h, up to `max_duration`. The decision is serialized in the process **per address**
  ([keyedlock.go](../../internal/bastion/guard/keyedlock.go): a lock that exists only while somebody holds or waits for it, so the Valkey round
  trips of one address's decision hold no other address back, Q-BAS-128); across replicas two blocks can race, and the later one raises the level.
- The built-in figures hold one normal command of every client on a cold Bastion (R-BAS-092 has each figure with its measurement) and are held by
  `TestR_BAS_092_TheDefaultsHoldOneNormalCommandOfEveryClient` ([defaults_test.go](../../internal/bastion/guard/defaults_test.go)), which
  reads them from the built-in configuration (`settings.Builtin`) and plays each measured command against a cold Bastion; the other tests of
  the guard count against small figures of their own (`figures` in [guard_test.go](../../internal/bastion/guard/guard_test.go)) so that they
  run in milliseconds. A change of a default changes [builtin.go](../../internal/bastion/settings/builtin.go), the main installation's
  presets (E8), the spec's R-BAS-035 to R-BAS-037, R-BAS-092, R-BAS-093 and R-BAS-096, and the manual's table under "Limits and blocking".
- A window is 1 s to 12 h, the range of the limiters (`shared.MaxWindow`); the wire refuses no longer one, the Bastion counts it as 12 h, and
  the main installation's API (E8) is where a longer one is to be refused.
- IPv6 counts as its /64, an IPv4-mapped address as the IPv4 address (`AddressKey`).

**The local forms** ([local.go](../../internal/bastion/shared/local.go), [lru.go](../../internal/bastion/shared/lru.go)) are what runs without
Valkey (the default) and the fallback with it. Every map is a `shardMap`: 64 shards, each with its own mutex and a list in order of use. A key that
arrives at a full shard evicts the least recently used entry of that shard in constant time, so no request scans a map and no lock is shared by all
requests (an IPv6 /47 supplies enough /64 keys to have kept every request on a 100,000-key scan under one mutex before, Q-BAS-128). The bound is 100,000
entries per map; an entry evicted while it still counts starts again, which admits at most one extra budget of its address. `memBlocks.Size` (the gauge)
visits the blocks shard by shard.

**Valkey and its absence.** `shared.Open(ctx, shared.Options{...})` returns the local state for `valkey.mode: none` and the Valkey state otherwise,
with a closer. The Valkey form runs on `kv.NewValkey(..., kv.WithoutKeyspace(), kv.WithMarkRefusal())` and keeps a memory next to every mechanism: the block list
writes to both, reads memory first (a blocked address costs no round trip) and then Valkey; the limiters are the cluster limiters whose fallback is
the replica's share; the answers are Valkey only (the engine has its own memory). A Valkey that is down, refuses the credential or is slow makes
the state run from memory and never the replica unready; `quader_valkey_available` and `quader_ratelimit_fallback{limiter}` show it. Losing Valkey
costs the sharing, not correctness. A Valkey that carries the main installation's mark is refused for the life of the process (R-BAS-136,
[valkey.md](valkey.md#the-installation-mark)); found at start, `Open` returns the local state. `State.Sharing()` is the word of
`quader_bastion_shared_state` and of the status's `sharedState`, which the card shows (R-BAS-137): `shared`, `per_replica`, `unavailable` or `refused`. The keys are in [valkey.md](valkey.md#the-bastions-keys).

**What a status says of the deployment**, and what the main installation makes of it (R-BAS-133, R-BAS-137):

| The replica reports | The main installation computes ([state.go](../../internal/bastionmain/state.go)) |
|---|---|
| the address of its contact, as the main installation saw it | `unlisted` outside the networks the registration lists: no replica in any row below (`factsOf`, [Q-BAS-152060](../spec/bastion.md#q-bas-152060--a-contact-from-outside-the-listed-networks-is-shown-as-unlisted-and-counts-as-no-replica)) |
| `leaving` with the last flush of `Reporter.Drain` | `left_at` of its contact: an earlier replica at once (`Presences`) |
| `operation.disabled` | `disable_confirmed_at`, kept by `BastionStatusUpsert` with the status |
| `configuration.revision` | `Behind`: lower than the registration's, 180 s after it was raised |
| `sharedState.minReplicas` | `BelowMinimum`: too few replicas, 10 minutes after the last arrival or goodbye |
| `sharedState.state`, `sharedState.replicas` | `OverNumber`: replicas that count alone and are more than the number they divide by, 10 minutes after the last arrival |
| `sharedState.blocked`, `sharedState.limited` | nothing: stored and shown as they came |

**The anonymous ceiling** ([ceiling.go](../../internal/bastion/guard/ceiling.go), R-BAS-094, Q-BAS-445). One key, `anonymous`, for all
anonymous callers of the Bastion, in two limiters: `bastion.ceiling_requests` (the second's bucket) and `bastion.ceiling_hour` (a count of the
hour). The slot budget (`mainclient.SlotBudget.Acquire`) asks it for every request of the anonymous class once the request has its slot, so a
forward, a conditional request, a check, a probe and the background refresh of an anonymous answer all count, and a request the slots refuse
takes nothing. `Take` reads the hour's count, then takes from the bucket, then counts the hour: a refusal takes nothing from either, and
requests decided at the same instant may pass the hour by their number (H-2356). A refusal is `mainclient.CeilingError` (it `Is` `ErrBusy`):
the slot goes back at once, the engine answers `503 busy` with the ceiling's wait and counts `reason="anonymous_ceiling"`.

**The throughput** ([throughput.go](../../internal/bastion/throughput/throughput.go), R-BAS-097, Q-BAS-455 to Q-BAS-459). One
`throughput.Pacer` per replica, built by the server over `State.Bytes` and `Holder.Current`, given to the client of the main installation
(`mainclient.Options.Throughput`) and to the engine (`Deps.Throughput`, for a handover's direct read). A bucket (`total`, `anonymous`) counts
in slices of 100 ms, each a tenth of its second's figure; a read reserves its next chunk (a quarter of the total's slice, 4 KiB to 1 MiB) in
the first slice with room in each of its buckets, sleeps until the slice begins and reads at most what it reserved; the rest goes back at its
end. `HTTPClient.Do` admits a forward after its slot (`Admit`: the first 64 KiB in a slice that begins within the queue time since the slot
was asked for, else `ThroughputError`, which `Is` `ErrBusy`; with the class's hour used up a `ThroughputError` with `Hour`), wraps the
answer's body in the paced reader inside the slot's body and sets `Response.Pacing`; a continuation (`RangeFrom > 0`) is `Running`, paced
and never refused. The engine answers the refusals (`refuseThroughput`: `503 busy`, or `429 upstream_limit_reached` in the format's status),
paces a handover's direct read (`Pacer.Reader`), keeps a fill's stall bound from firing while its source waits for the cap
(`fillRun.pacing`) and takes the cap's wait out of a pass-through's floor (`tooSlow`). With Valkey the slices are the keys
`throughput:v1:<bucket>:<slice>` of [valkey.md](valkey.md#the-bastions-keys); without, each replica claims its share in memory. The
built-in configuration and, since E8, a new registration hold the default of Q-BAS-455, 200 MB/s with a quarter for anonymous callers.

**Add a limit.** A new limiter is a name `bastion.<name>` in [guard/instance.go](../../internal/bastion/guard/instance.go), a call to
`State.Limiter.Allow` (bucket) or `Add` (count), and a row in R-BAS-035 to R-BAS-037; the name is a metric label, so it carries no address. Its
figures are a member of `iface.Configuration` (a wire change, E7's kind of work) read through `settings.Applied`.

## The configuration a replica applies

Built by W34-E9a (R-BAS-093, [Q-BAS-446](../spec/bastion.md#q-bas-446--a-configuration-is-applied-when-it-differs-and-a-request-reads-it-once)).
The flood figures, the exempt networks, the slots and the anonymous ceiling are no keys of the configuration file: they are the member
`configuration` of every handshake, which [settings.Holder](../../internal/bastion/settings/holder.go) applies whole.

- **One value, swapped atomically.** `Holder.Apply` validates the member (`iface.Configuration.Validate`; a refusal fails the handshake and
  changes nothing), builds an immutable `settings.Applied` (durations, parsed exempt networks, the ceiling with its burst) and stores it with
  one `atomic.Pointer` store. A member equal to the applied one changes nothing; any other is applied, also at the same revision.
- **The deployment's share** (R-BAS-138). `FromConfiguration` divides the slots, the anonymous ceiling and the throughput by the member
  `deployments` (`settings.Share`: rounded down, at least 1, unlimited stays); `Applied.Configuration` keeps the registration's figures.
  The ceiling, the slot budget and the pacer read only `Applied`, so the division is made in this one place; a new consumer of these
  figures reads them from `Applied`, never from `Applied.Configuration.Limits`.
- **A request reads it once.** `engine.newRq` puts `Holder.Current()` on the request's context (`settings.With`); the guard
  (`Options.Figures`), the ceiling and the engine's `RateLimit-Policy` read `Holder.For(ctx)`, so a request never decides with figures of two
  configurations. The background refresh, which outlives its request, reads the one applied when it starts.
- **Watchers.** `Holder.Watch` calls a function after every swap under the holder's lock; the server resizes the slot budget in it
  (`SlotBudget.Resize`: new slots go to the waiters at once, fewer take nothing from a request in flight).
- **Stored for a restart** (Q-BAS-327). After every swap, and after a handshake whose format table changed, the holder writes the member
  and the handshake's format table as one record `{"configuration": …, "formats": […]}` to the cache backend: `configuration/current.json`
  (with a cache key the sealed object `bc-<id>/c/current`, bound to its name), signed in the domain `configuration` where entries are signed.
  `Server.Start` calls `Holder.LoadStored` before the client listener binds: a replica that starts while the main installation is unreachable
  applies the configuration (source `stored`) and hands the format table to the link (`Link.UseStartFormats`), so that its own answers
  take each format's error shape and a declared read route with a body is a read (R-BAS-095); with none, a forged one or one whose
  configuration or format table `Validate` refuses it keeps `settings.Builtin` (source `builtin`), the Internet preset in Enforce with every
  switch off, and hands the link `settings.BuiltinFormats`, the handshake's table of its own release (Q-BAS-577). The first handshake replaces
  either.
- **The built-in format table** is `internal/bastion/settings/builtin_formats.json`, embedded: the Bastion imports no format, so
  `internal/tools/bastionformats` writes it from `v1.BastionFormatTable(formats.List())`. After a change of a format's routes or
  `catalog.BastionFacts`, run `go generate ./internal/bastion/settings`; `make generate-check` and
  `TestR_BAS_095_TheBuiltInFormatTableIsTheHandshakesOfThisRelease` fail until it is written.
- **Metrics.** `quader_bastion_configuration_revision`, `quader_bastion_configuration_source{source}` and `quader_bastion_deployments`.
- **The edge figure** is a chart-managed section of the file, `bastion.edge_limit` (`enabled`, `requests_per_second`, `connections`), which
  `mainclient.Options.EdgeLimit` sends with every handshake in `Quader-Bastion-Edge-Limit` (Q-BAS-447).
- **Since E8** the main installation sends each registration's configuration, a new one with the defaults of Q-BAS-448 (the Internet preset,
  the ceiling, a wait of 5 s), which an administrator changes with `PATCH /api/v1/bastions/{name}`; a change reaches a Bastion through the
  feed's `settings` entry, at the latest with its next regular handshake. `maintest.Configuration` sends the same (a copy of
  `settings.Builtin`, held to it by a test). The integration suite gives a Bastion other figures on the Bastion's side of the wire
  (`bastionOptions.Configure` in [replica_test.go](../../test/integration/bastion/replica_test.go)). A new
shared mechanism is a typed method in `internal/cluster/kv/valkey_bastion.go` first, then the interface in `shared.go`, its local form in `local.go` and its
Valkey form in `valkey.go`.

## Request flows

**Hit** (R-BAS-022): the engine classifies the request (host, block list, path, limits, credential), finds the cache entry for the
cache key, finds a usable `full` read-shape answer for the caller (or a usable URL answer) and the entry fresh, and serves the bytes
from the cache through its verifying reader. It adds a `DownloadEvent` to `downloads.Buffer`. No request to the main
installation.

**Check** (R-BAS-011, R-BAS-022): the entry exists and the caller has no usable answer. The engine takes a budget slot and sends one
`Check` for the credential and the repository (collapsed per credential and repository); on `full` it serves as a hit. For a `partial`
caller it sends a conditional `Do` with the caller's credential and `If-None-Match: "<sha256>"` through the real route: `304` serves the
cached bytes. The main installation's `check` handler validates the credential (throttle, `token.rejected`) and asks the
`ShapeResolver`.

**Miss** (R-BAS-021): the engine takes a budget slot, forwards the request with the caller's `Authorization`, the Bastion token in
`Quader-Bastion-Authorization` and the forwarded-for and host headers. On the main installation: the Recognize stage validates the token
and stores a `Recognition`; the Mark stage installs the observer; authentication and the dispatcher decide as for the caller's own
request; the marking wrapper adds `Quader-Bastion-Class`, `-Repository`, `-Read`, `-Subject` and `-Interface` at the status line. The
engine keeps what the class allows, streams the rest.

**Writes** (R-BAS-095, Q-BAS-450 to Q-BAS-452): a method other than `GET`, `HEAD` and `OPTIONS` whose path matches no read route with a
body of the format table (`HandshakeFormat.ReadsWithBody`) is refused by `write` in [write.go](../../internal/bastion/engine/write.go),
`403 read_only` with `errs.ReadOnlyDetail`, after the request limit and before the credential or a byte of the body is read; nothing
goes to the main installation. A request that matches `readWithBody` takes the credential and budget steps of a `GET` and is forwarded
with its body and the caller's credential (`forwardWithBody`); `recordSubject` in [forward.go](../../internal/bastion/engine/forward.go)
reads what the answer says of the credential, for both flows (Q-BAS-598). The anonymous `POST /v2/_token` is answered before (`answerAnonymousToken`). Every answer of the engine's own is
rendered by `writeShaped` in [shape.go](../../internal/bastion/engine/shape.go) in the request's format's `errorShape` (`problem`, `npm`,
`text`, `distribution`, `galaxy`, `pub`, `erlang-term`; `distribution` below `/v2/` whatever the table says; `problem` on `/files/` and before the first
handshake). `errs.ReadShape` ([shape.go](../../internal/errs/shape.go)) is what a client of each shape reads; the engine's tests and kit
check 19 read through it. On the main installation the backstop stays: `RouteObserver.Matched` returns the `read_only` error for a
forward of an `Upload`, `Delete` or `Admin` route or a coarse action other than `read`, which the format renders in its declared shape.

**One cache, several replicas.** An entry kept under a key that carries the values of the request headers named by `Vary` is also written
under the key without them ([entries.go](../../internal/bastion/engine/entries.go) `saveEntry`), and a replica that has not learned the
target's `Vary` reads the names from that entry (`learnVaryFromCache`). The names are learned per replica, so without the second entry a
replica of the bucket backend would not find a document its peer kept and would ask the main installation again. The plain-key entry is a
pointer to the names, never served for a request of a target with names. `saveEntry` is given both keys: a target may hold a mark of its own
after a NUL (`grantMark`, `xetSourceMark`), so the plain key is never cut out of the full one. A partial reader's `304` to the validator of the shared entry is
not its answer (`onPrivate`): the request is repeated without a validator.


## The link to the main installation (package 4a)

The Bastion reaches the main installation through one client, one standing link per replica and one download buffer. The server builds and runs
all three; the engine reads them.

### What the server runs

| Loop | Package | Started by | Stopped |
|---|---|---|---|
| The link: handshake, feed poll, state | [link](../../internal/bastion/link) `Link.Run` | `server.runLink` after the listeners are bound | after the buffer was drained |
| The token reloader | [mainclient](../../internal/bastion/mainclient) `Reloader.Run` | `server.runLink` | with the link |
| The buffer's flush and spool adoption | [downloads](../../internal/bastion/downloads) `Reporter.Run` | `server.runLink` | before the drain, so that `Drain` sends what is left |
| The cache sweeper | [cache](../../internal/bastion/cache) `Cache.RunSweeper` with `shared.State` as its `LeaseSource` | `server.runLink` | before the drain |

`Engine.Start` starts none of them (it runs the janitor, [below](#the-engine-package-4b)). Readiness is the start-up check, the TLS material and the cache
backend's first `Check`; it never depends on the main installation (Q-BAS-44).

### What the engine gets in `engine.Deps`

| Field | What it is | What the engine does with it |
|---|---|---|
| `Main` | the `mainclient.Client`, wrapped by `Link.Guard` | `Handshake` and `Feed` are the link's; the engine calls `Check`, `Do` and nothing else. Every call but those two takes a budget slot inside the client |
| `Link` | the `*link.Link` | reads the state (below), `Feed()` for the log, sets the sink once |
| `Downloads` | the `downloads.Buffer` | `Add` for every artifact served from the cache (a hit, or a check answered `304`); `SetEnabled` is the server's |
| `Handover` | the `*handover.Client`, the link client of the handover per blob, built by the server with `bastion.main.ca_file`, the two timeouts and the hosts it refuses | `Open` for an answer of the class `handover` ([below](#the-handover-per-blob-at-the-bastion)); nil offers no handover |

**The client's contract.**

- `Do(ctx, Forward)` sends the caller's request (method, path and query as received; the caller's `Authorization` and end-to-end
  headers), removes `Cookie`, `Forwarded`, `X-Forwarded-*`, `Quader-*`, `Range`, `If-*`, trace headers and the hop-by-hop headers,
  and adds the interface headers, the Bastion token in `Quader-Bastion-Authorization` and exactly one client address from
  `Forward.ClientAddress` in both families. `IfNoneMatch` is the Bastion's own condition. A redirect is returned, not followed. `Offer` is the engine's offer to take a handover
  (R-BAS-072) and `RangeFrom` with `IfRange` its continuation of a fill (R-BAS-075), all three set after the copy of the caller's headers.
- An answer of the class `handover` is taken only from a forward that offered: `Response.Handover` holds its value (read before the strip),
  or `Response.HandoverErr` says why it holds none the engine may use; to a forward that did not offer, or as a value on another class, it is
  `ErrBadAnswer` (`takeHandover`, R-BAS-073).
- The `Response` has its `Quader-Bastion-*` headers removed and parsed into `Marking` (`Marked` false for an unmarked answer). (`Response.Route` and the header it read, Q-BAS-108, went with interface version 8.) The
  slot of the budget is held until the body ends or `Close` is called, so **the engine closes every body on every path**
  (`TestR_BAS_025_EveryPathClosesTheResponseBodyAndSoReleasesItsSlot` serves every kind of answer over a budget of one slot and counts the slots after each).
- `Forward.Class` is `Anonymous` for a request without a credential: those requests share the anonymous slots.
- Errors, mapped to the answers of R-BAS-029: `ErrBusy` (`503 busy`); `ErrUnreachable` (`*UnreachableError`;
  `Timeout` true means `504 gateway_timeout`, otherwise `502 bad_gateway`); `ErrBadAnswer` (`502 bad_gateway`); `ErrTokenRefused` (only in
  the answer to a call of the interface's own: a `401 bastion_token_invalid` to a forward is an `*AnswerError`, `502 bad_gateway`, and moves nothing, Q-BAS-121) and
  `ErrInterfaceMismatch` concern the Bastion, are never passed on, and have already made the link unreachable by `Link.Guard` (`503
  unavailable` for the caller). Any other error of a forward does not make the link unreachable (R-BAS-027, Q-BAS-44). A context error of the
  caller's own context is returned as it is, also when a call of the interface's own fails to decode an answer after the caller was
  cancelled: closing the connection can draw an answer that raced the close, such as an empty `200`.

**The link's contract.**

- `Link.State()` returns a snapshot: `Reachable`, `UnreachableSince` (zero while reachable), `Handshaken`, `AnonymousAccess`,
  `RecordDownloads`, `HistoryStart`, the registration, token ID and expiry, the main installation's base URL and release, the
  two mismatch flags and `Handover`, the handshake's member (R-BAS-071; the link also sets `quader_bastion_handover_enabled`).
  `Link.Reachable()` is the shortcut.
- `Link.AnswerState(now)` returns the `answers.State` of R-BAS-020: period, grace period, `Unreachable`, `HistoryStart`, the log.
  The engine judges every answer with it and decides nothing about validity itself.
- `Link.Watch(f)` calls `f` after each change of the state, on the link's goroutine; it must not block. The server uses it to follow `recordDownloads`.
- `Link.SetSink(s)` takes a `link.AnswerSink`: `Drop(entries)` deletes the answers the entries of one page match, in one pass, from memory and, best effort, from the
  shared answer store (the page is recorded in the feed log first); `DropAll()` on a reset. The engine implements it (`answerStore.Drop`, `DropAll`) and calls `SetSink` in `engine.New`.
- Before the first successful feed read `HistoryStart` is zero and `answers.State` refuses every answer, so a replica that started
  during an outage serves nothing from Valkey and nothing from memory until the main installation answers once.

### The state machine

```mermaid
stateDiagram-v2
    [*] --> Unreachable: start (since = start)
    Unreachable --> Reachable: a handshake and a feed poll succeed after the state began
    Reachable --> Unreachable: a handshake is refused (401, 400 mismatch, the base URL differs, an answer the replica cannot use)
    Reachable --> Unreachable: no handshake answered (connect, TLS, timeout, 5xx) for unreachable_after
    Reachable --> Unreachable: no feed poll succeeded for unreachable_after
    Reachable --> Unreachable: 401 bastion_token_invalid to a call of the interface's own, or a version mismatch in any answer
```

Handshake: at start, every `handshake_interval`, on `RequestHandshake` (a settings entry, a reloaded token) and at every tick
while one is owed (the last got no answer, or the replica is unreachable), and on the first successful poll after a failed one. The time
without an answer counts from the sending of the first unanswered handshake and is judged where a handshake ends (`fail`) and at the end of
the tick (`evaluate`), by one helper ([Q-BAS-96630](../spec/bastion.md#q-bas-96630--a-handshake-without-an-answer-counts-like-a-missed-feed-poll)). Feed poll: every
`feed.poll_interval`, paged while `more`. While unreachable a tick is a handshake and a feed probe and nothing else. Entries are
applied by ID with the receipt time; `reset` empties the log and starts the history at the reset. The decisions are
[Q-BAS-75 to Q-BAS-79](../spec/bastion.md#q-bas-75--the-anonymous-cap-of-the-budget-is-the-share-rounded-down-at-least-one-slot).

### `maintest`: the fake main installation

`maintest.New(t)` starts an httptest TLS server that speaks the four operations with the `iface` types and answers forwards with a
marking. A test points a client at `main.URL()` with `main.CAFile(dir)` as `bastion.main.ca_file` (the real TLS path), issues
tokens (`NewToken`, `NewTokenExpiring`, `Revoke`), adds feed entries (`AddEntry`, `Reset`), and switches the main installation
(`SetVersion`, `SetBaseURLHonoured`, `SetDown`, `SetDelay`, `Force`, `SetForward`, `SetCheck`, `SetClock`). It records what arrived (`Forwards`,
`Checks`, `Downloads`, `FeedReads`, `Headers`, `Calls`, `MaxInFlight`). A forward handler marks a response's package with
`Mark(w, iface.Marking{…, Package, PackageRead})`. `Faulty` wraps the client's transport through
`mainclient.Options.WrapTransport` to cut the link without the fake. `MemSpool` is the audit spool of a test; `Value(metric)` reads a
counter or gauge. [roletest](../../internal/bastion/roletest/roletest.go) builds the whole-role scenario on it. `SetHandover` is the
registration's switch of the handover, `HandOver(w, r, marking, handover)` answers a forward that offered with a handover, and `Store`
([store.go](../../internal/bastion/maintest/store.go)) is the TLS object store the links of a test point at: `Put`, `Link`, `CAFile` and
`PEM`, the knobs `SetStatus`, `SetLength`, `Redirect`, `CutAfter`, `HoldAfter`, and `Requests`. It knows no stored format: a test seals an
encrypted object with `blobcrypt.NewSection` and puts its bytes, because `maintest` is a package of the Bastion's tree and may not import the
stored format.

## The engine (package 4b)

[engine.go](../../internal/bastion/engine/engine.go) `New` requires every dependency of `Deps` (a missing one is an error) and returns the flow. The
flow is `engine.ServeHTTP` ([request.go](../../internal/bastion/engine/request.go)):

| Step (R-BAS-018) | Where | Answer |
|---|---|---|
| 1 host | `stepHost`: the request's host, or the forwarded host of a trusted proxy (Q-BAS-83) | `421 misdirected_request` |
| 2 block list | `stepBlocked` → `guard.Blocked` | `429 address_blocked` |
| 3 path | `readPath` → `cutMatrix` (an address of a format whose table entry says `matrixParameters` loses the matrix parameters after its key, `qname.CutAddressMatrix`, Q-MVN-51) → `classify` ([family.go](../../internal/bastion/engine/family.go)) → `forwardable.Path`: `/api/<format>/<projectKey>/<repoKey>/…` and `/files/<projectKey>/<repoKey>/…` read by `qname.ParseAddress` (the key rules of INV-5 live there; the repository is the qualified name `<projectKey>/<repoKey>` in every answer key, check, cache entry and marking); one segment after the format, a `~cache` key, a percent-encoded family, format, project or key segment and a dot segment are refused, because the main installation's router decodes (Q-BAS-121), but for one `./` directly after the key below `/api/<format>/`. The registry root `/v2/…` by `qname.ParseRegistryAddress` and its core routes, on a bound host every path below `/v2/` as the bound repository (R-BAS-051, R-BAS-057, Q-BAS-195). The credential is read here, once the family is known, for a path that is not served too (its form chooses the class, Q-BAS-529). Nothing is answered here: a refusal waits in `q.refusal` for the limit (Q-BAS-525) | — |
| 3a token form | `readTokenForm`: the form of `POST /v2/_token`, at most 16 KiB, read before the limit; its password is the credential and chooses the class. A form too large waits in `q.refusal` | — |
| 4a request limit | `stepLimits` → `guard.Request` with `limitClass` (authenticated only for a credential of a form the Bastion reads, `q.hasAuth && q.credOK`; a malformed one counts as anonymous, Q-BAS-529), for every request past step 2, a path that is not served included (Q-BAS-525) | `429 rate_limited` |
| 3 refused | `stepRefusal`: what `readPath` or `readTokenForm` refused | `404 not_found` (below `/v2/` `NAME_UNKNOWN`), `413`, no request |
| 3b disabled | `stepDisabled` ([disable.go](../../internal/bastion/engine/disable.go)): the configuration the request read at its start says the registration is disabled (R-BAS-133); every request past it counts as running (`Operation`, which the status reports) and is bound to the context a hard disable cancels, as is the request a fill takes over (`newHold`) | `503 unavailable`, `Retry-After: 300` capped by the format, no request |
| 4b credentials | for `GET`, `HEAD`, a declared read route with a body and an anonymous `POST /v2/_token` `stepCredentials`: syntax and checksum before any request, `bst` and unknown prefixes refused, anonymous only while the handshake said `anonymousReads` (before the first handshake: `503`, Q-BAS-99), the failed-authentication timeout for a credential without a usable answer | `401 invalid_token`, `401 credentials_required`, `429 auth_timeout` |
| 4c budgets | for the same requests `stepBudget` ([budget.go](../../internal/bastion/engine/budget.go)): the request is charged to its subject (R-BAS-096) | `429 rate_limited`, `429 caller_blocked`, or the format's own status |
| 4d kept `invalid` | for `GET`, `HEAD` and a declared read route with a body `stepKeptInvalid`: a credential the main installation rejected within the answer period (and the grace period while it is unreachable, Q-BAS-37520), before the branch to `core` or `read` (Q-BAS-598, Q-BAS-599) | `401 invalid_token`, no request, no failed authentication |
| 5 method | `OPTIONS` → `405`; the anonymous `POST /v2/_token` → `answerAnonymousToken`; other methods → `write` in [write.go](../../internal/bastion/engine/write.go): a declared read route with a body takes steps 4b to 4d and `forwardWithBody` (the miss limit, `chargeUpstream`, the body, then `recordSubject` on a marked answer, Q-BAS-598), every other request is refused `403 read_only` (R-BAS-095, Q-BAS-452) | |
| 6 read flow | [readflow.go](../../internal/bastion/engine/readflow.go) `read` | below |
| 6 link route | [linkflow.go](../../internal/bastion/engine/linkflow.go) `serveLink`: a method other than `GET`/`HEAD` `405`; the link's form, a kept `invalid`, then the entry and the link's URL answer or a forward; never the check | the route's `404` |

**Read flow** (`attempt`, up to three rounds: a request waits once for another request's conditional request, `rq.asked`, and once for a
collapsed fetch, `rq.collapsed`; before each further round, `rejectedMeanwhile` reads the credential's answer again and a rejected one is refused as in step 4d, in the link route too, Q-BAS-600): shape answer `none` → the
stored status; kept URL refusal → replayed; cache entry → `fromEntry`; negative entry → `fromNegative`; the anonymous caller's copy, while
`freshFor` holds it as it holds a cache entry → served (`fromAnonymousCopy`, R-BAS-094, also from `fromEntry` for a caller the entry does not
allow); the caller's private copy → conditional request; else `miss`. `fromEntry` (steps 2 to 6 of R-BAS-085) serves without a request when the entry was kept for the request's repository (`keptFor`: on a bound
host the key is the path, so after the binding moved it can hold the old repository's entry, Q-BAS-580; a kept refusal, a caller's copy and a
running fill are asked the same, the fill by the entry it writes: `followFill` shares `allowed`; what an answer leaves is labelled by
`decidedFor`, the repository its marking names) and the caller is allowed (shape `full`, a
package answer `full` on the entry's package, or a URL answer `allowed` for the same repository) and the entry is fresh
(`fresh`: the period of the kind and the feed log, no `content` or `grants` entry that names the repository after `validatedAt − 15 s`) or the main installation is
unreachable, and in both cases only if no `content` entry for the repository was received after `validatedAt − 15 s` (`withdrawn`, Q-BAS-122); and
otherwise sends the conditional request: for a caller without a shape answer through `firstRead`, collapsed per credential and cache key, the waiters
deciding again once the leader's marking is recorded (step 4, Q-BAS-544), and also for a caller whose shape is known and `partial` and who holds no
answer on the entry's package (step 5). Neither asks the check, so a cached and an uncached path cost one round trip each. After a forward or a
conditional request whose answer taught no shape (a refusal of the coarse check carries none), accepted the credential and is no `429` or `5xx`,
`learnShape` asks the check in the background, collapsed with the refresh per credential and repository. No request waits for a check:
`fromNegative` replays a negative entry only to a caller whose `full` shape is known, and a caller without one is forwarded as for an unknown path
([Q-BAS-545](../spec/bastion.md#q-bas-545--a-negative-entry-costs-a-caller-without-a-shape-answer-the-forward-and-the-check-asks-no-package)).
`packageAnswer` ([packages.go](../../internal/bastion/engine/packages.go)) asks a package answer only for an entry of the request's repository with a
package, and only while the shape is not `full`. Every request to the main
installation first asks `guard.Miss`, and `mainclient` takes the budget slot. [forward.go](../../internal/bastion/engine/forward.go) `process`
records the credential, shape and package answers of a marked response (`recordAnswers`; a package answer only from a marking of the request's
repository while the capped shape is `partial`, through `putPackage` and `capPackage`) and then acts by its class: `artifact` and `shared` 200 are kept, with
the marking's package as the entry's `Package` (`entryPackage`, replaced at every renewal and cleared by a marking without one) (artifact: the fill of
[fill.go](../../internal/bastion/engine/fill.go), a document: held whole and written through a `cache.Fill` with its entry), a `304` closes its body, serves
and renews the entry as the marking's repository (`renewed`), `private` is kept in memory as the caller's copy, `absent` fills the negative cache, everything else is passed through (a `403` is also kept as the caller's URL answer; a `404` that is not `absent` never is, Q-BAS-124). An unmarked `5xx`, a connect error and a timeout answer `502 bad_gateway` or
`504 gateway_timeout`.

**The cache** ([Q-BAS-98](../spec/bastion.md#q-bas-98--every-cache-is-opened-with-a-signer-and-the-signing-key-is-required-for-every-backend)): `cache.New` refuses a missing signer (`ErrNoSigner`), so no entry, stored configuration or state record is written or accepted unsigned (the audit spool carries no signature). The engine holds a `*cache.Cache` and nothing of the raw `cache.Backend`. An entry is found by `LookupEntry` (the signature, the
bytes' existence and size are checked there, a stale entry is deleted there and counted), written by `StoreEntry` (signed there),
the bytes are read by `Open` (verified while served, the last 64 KiB held back, a mismatch deletes the object and the entry and fails the read with
`cache.ErrCorrupt`) and `Touch` writes the throttled access marker. The engine counts none of this.

**Fill** (R-BAS-021, [Q-BAS-123](../spec/bastion.md#q-bas-123--the-fill-reads-the-main-installation-at-its-own-speed-and-no-client-holds-a-slot-or-a-waiter)): `cache.NewFill`
spools the body below the volume or the pod's temporary directory. `fillSpool` takes over three things from the request and hands them to `fillRun.run`, a goroutine of the
engine (`background`; in the request while the engine drains): the body of the response (the slot of the budget is freed when it ends), the context of the request to the
main installation (`mainHold`, below) and the end of the flight of the collapsed
fetch (`handle`: the waiters wake at the commit and not when the leader's client is done). `run` reads at the main installation's speed, with a 60 s stall bound, writes the spool,
checks the length and `Fill.Commit` checks the SHA-256 against the content address of the `ETag`, writes the entry, and then `fillOK`; a mismatch, a wrong length or a storage that
refuses a write is `fillFailed` and keeps nothing. A fill that cannot be started (`NewFill` fails) is passed through and marks its key (Q-BAS-86); for
want of room (`ErrSpoolFull`) it sets a second mark (`markNoRoom`), under which the key's callers are passed through without `NewFill`, offer no
handover and ask for a xorb alone (Q-BAS-69370). The client of the request
is served by `serveFill` from the spool at its own pace (`streamFill`): its conditionals and its `Range` are answered at once from the answer's validator, date and length
(Q-BAS-172), then everything of its range but the last 64 KiB while the fill runs, the rest at `fillOK`, a cut connection (`http.ErrAbortHandler`) at `fillFailed`. `Fill.Keep`
leaves the spool readable after the commit, so a backend that refuses the commit does not fail the request (R-BAS-030). The spool file is removed when the goroutine and every
caller served from it have let go (a reference count). A fill goes on when its client has left (H-472). The withheld tail towards the client is the engine's; the verification,
the commit and the entry are the cache's.

**Who pays a fill** (R-BAS-096, [Q-BAS-182330](../spec/bastion.md#q-bas-182330--the-caller-that-leads-a-fill-pays-every-byte-it-reads-and-none-starts-for-a-caller-whose-byte-figure-is-used-up)):

| Step | Where | What it does |
|---|---|---|
| before the read | `admitRead` in `fillSpool`, `onHandover`, `onShared`, `onPrivate` ([budget.go](../../internal/bastion/engine/budget.go)) | asks a download's byte figures on a `GET` (`Charge.Bytes`, once for a request); a refusal closes the body, marks the flight (`call.refused`) and ends it: in `miss` its waiters join one more flight, which one of them leads |
| while it reads | `fillRun.pay` with the leader's `Charge` (`fillRun.payer`) | each chunk is the leader's uncached bytes; `fillRun.settle` flushes them at the flight's end, also after the leader's request ended |
| a body read into memory | `readBounded`, then `rq.payRead` | the same for a document and a refusal, for a `GET` and the `GET` of a `HEAD` |
| what the leader receives | `countingWriter.paid` | the bytes paid as they were read are written without a second charge, and still paced |

`mainHold` ([forward.go](../../internal/bastion/engine/forward.go), [Q-BAS-573](../spec/bastion.md#q-bas-573--the-request-to-the-main-installation-is-the-fills-from-the-moment-its-answer-is-in))
decides who ends the request to the main installation; a hard disable ends it in every state (R-BAS-133):

| State | Entered by | Ended by |
|---|---|---|
| awaiting the answer | `ask` (`newHold`) | the client's going away, `release` |
| kept | `keep` in `ask`, for an answer `rq.fillable` names (a handover, a `200` to a `GET` of an artifact or shared document) | `release` at the request's end |
| bound again | `follow` in `passThrough`: a kept answer no fill took | the client's going away, `release` |
| taken | `take` in `fillSpool` and `onHandover`; `ok == false` (ended already) starts no fill (`abandonFill`) | the fill's `end` |

The body of a **pass-through** (`passThrough`) cannot be spooled and holds its slot at the client's pace: each chunk has a write deadline of 10 s
and after 30 s the average must reach 64 KiB per second (`paceFloor`, which `passXorb` sets as well), or the transfer is cut (H-471). It holds no other caller: `passThrough`
ends the flight and the fetch lock first (`handle.done`), so what an answer leaves for others is written before the call; `serveSource` does
the same for a document served from memory. With the shared stores the end of the fetch lock is two Valkey commands before the leader's status
line, each bounded by the Valkey client's command timeout. The bounds are fields of `engine` set from the constants in
[engine.go](../../internal/bastion/engine/engine.go) (`collapseWait`, `fillStall`, `paceGrace`, `paceMinRate`, `paceChunk`), so a test shortens them.

**Serving from the cache** ([serve.go](../../internal/bastion/engine/serve.go)): `serveSource` answers `If-None-Match`, `Range` with `If-Range`, `HEAD`
and `416`; `streamVerified` copies the cache's verifying reader and withholds the last 64 KiB of the output until the whole object was read, so a
range is verified by reading the object to its end; a failed read cuts the transfer. A served artifact adds a `DownloadEvent` (a `GET` whose
body was delivered from the cache, `200` or `206`; a `HEAD` and a `304` are no download). A `HEAD` of a document without an entry or copy
is filled by a `GET` and answered from it ([headfill.go](../../internal/bastion/engine/headfill.go),
[below](#a-head-of-a-document-answered-from-the-cache)).

**Answers** ([answerstore.go](../../internal/bastion/engine/answerstore.go)): an LRU in memory (`answers.max_entries`, and `keptBytes` of it in bytes) and, when `Shared.Shared()` is
true, records in `shared.AnswerStore`, which signs and verifies them itself (Q-BAS-93): the engine hands over plain JSON. `answerStore.get` judges every
answer with `answers.State.Check` (the four rules, through `Link.AnswerState`) at every use, counts `quader_bastion_answers_total`, and drops what fails.
Rule 4 gives a rejection (`Answer.Invalid`, set by `answerBase`) no margin after the start of the feed history, so it is kept at once after a
reset (Q-BAS-605); memory, the shared records and `putInvalid` judge by the same function.
A rejection goes through `putInvalid` (from `keepInvalid` and `recordCheck`), which writes the answer and says in one step whether a usable
`invalid` one was kept; only the first counts a failed authentication. Memory decides among the replica's own requests (`lruCache.swap`), the
shared record it replaced (`Swap`) among the replicas. A repeat known from memory writes no shared record, because the first one's write may
still be on its way and would find the repeat's (Q-BAS-600).
Four kinds share the LRU: credential, shape, URL and package (R-BAS-084; `answerStore.pkg`, key `packageKey`). A package answer's record carries its
times, identity, repository and read; the package is only in its hashed key. Private copies are never written anywhere but memory. `lruCache` ([lru.go](../../internal/bastion/engine/lru.go)) hashes every key it is
given (`lruKey`, SHA-256) and hands its callbacks the hash, so no store holds a caller's string as its key (Q-BAS-595); a store whose values
a caller can make larger is given a bound in bytes and the cost of each value ([memory.go](../../internal/bastion/engine/memory.go),
Q-BAS-596). The entries of a feed page reach the store through `Drop` (the link's `AnswerSink`, R-BAS-026): an `entryMatcher` built
from the page's tokens, principals and repositories selects the answers in one pass (a `grants` entry every shape, package and URL answer; a `content`
entry the URL answers of its repositories, not their package answers), and they are deleted from memory and, in the background and best effort, from the shared store.

**Collapsing**: `group` is a single-flight per replica (a first read per credential and cache key and a miss per cache key, whose waiters decide again once the leader ended; a background check per credential and repository, which nobody waits for); with the
bucket backend and Valkey `shared.FlightLock` makes the other replicas wait (`waitRemote`, at most 30 s); a lock that cannot be asked
returns `held` with an error and the replica fetches itself. A waiter of the replica's own flight waits at most `collapseWait` (30 s) and then answers `503 busy` (`waitLeader`). A miss decides on what it read from the cache before it joins, so `miss` closes two windows: a request whose cache key already carries the Vary waits for a flight still led under the plain key (a fetch that began before the replica knew the names and has not stored its entry yet), and a request that becomes the leader of a flight finds the entry the just-ended flight left (`leftEntry`) and decides again instead of fetching a second time (R-BAS-018, R-BAS-025).
A request whose kept bytes cannot be opened after a `304` goes through `refetch`: the same `miss`, once per request (`rq.refetched`), and the `304` of its own request
stands beside its kept answers in `allowed` for the rest of the request (`rq.confirmed`, judged by the rules of a URL answer and, for a download grant, by the grant's expiry, Q-BAS-136530). A test takes the bytes away between the look-up and the open with `cache.Fault.SetOnRead`.
A key whose last fetch left nothing shareable is marked for a minute and not collapsed (Q-BAS-86): a mark that depends on the caller's rights (a refusal, a private document) is the caller's own
(`markVolatileFor`, keyed by credential and cache key, for an anonymous caller by its client address), a mark that does not (a search, a document or an artifact that cannot be kept) is the key's (`markVolatile`, Q-BAS-125).

**Background**: `Start` runs the janitor (every minute: answers past period and grace, the feed entries no answer can depend on, the negative entries past their period, the registries' expired
items); a shape answer used in the last fifth of its period is refreshed, and one an answer did not teach is learned (`learnShape`), by one check
collapsed per credential and repository, and per client address for an anonymous caller whose repository has no shared answer, in a task
`Drain` waits for (`checkInBackground`). No check asks a package: package answers come with the
markings and renew by use, through the conditional request (Q-BAS-544). A request reads its answers before it reaches a collapse, so a check that
ended in between has already stored its result: `checkInBackground` reads the answer again before it sends a check (`shapeDue`), and a late
caller costs no second one. Nothing else
runs in the engine: the link, the token reload, the download buffer and the cache sweep are the server's.

**Logs and trace** (R-BAS-042): `rq.end` sets the fields of the request log (`bastion_class`, `bastion_result`, `token_hint`, `main_request_id`, the
repository, the token ID, the refusal reason, the limiter) and the attributes `quader.bastion.class`, `quader.bastion.result` and
`quader.bastion.refusal` on the span the server's chain started; the forwarded request carries the request's context, which `mainclient` propagates. A
refusal whose `guard.Verdict` is `Quiet` marks the request through `engine.WithQuietSlot` (below). net/http's own lines about a connection
of the client listener go through `connLines` ([connlog.go](../../internal/bastion/server/connlog.go), `httpserver.ServerConfig.ErrorLog`):
a broken TLS handshake at `DEBUG`, a client certificate that was presented and refused at `WARN`, every line without the peer's address (Q-OPS-493); the ops listener keeps `WARN`.

## The handover per blob at the Bastion

Package 3 of [the handover's build plan](bastion-handover.md) (R-BAS-072 to R-BAS-077, built on 2026-11-23). The main installation may answer a
forward with a link of its object store instead of the bytes; the Bastion then reads the blob from the store itself. Everything after the
source of the bytes is the fill of [fill.go](../../internal/bastion/engine/fill.go): the spool, the withheld tail, the followers, the commit's
SHA-256, the entry with the marking's package and counting.

| Step | Where | What it does |
|---|---|---|
| Offer | `offerFor`, called by `send` in [forward.go](../../internal/bastion/engine/forward.go) | `Quader-Bastion-Handover: accept; max-size=<n>` on a `GET` forwarded on a miss or as the Bastion's own conditional request, while `link.State().Handover`, not cooling down, the key marked neither by `markNoOffer` nor by `markNoRoom`, and the caller's uncached hour and day with room (`Charge.HasRoom`, asked last, as it reads the windows the replicas share; true in Audit); `n = min(max_object_bytes, Cache.SpoolRoom())`. Never on a `HEAD`, a probe, a core route of `/v2/`, a follower's conditional request (`bl.run`), a continuation, or the forward that replaces a failed handover (`rq.noOffer`) |
| Answer | `process` → `onHandover` | the class `handover` is never passed on: its empty body is closed at once (the budget slot is free), the value checked (`checkHandover`: `iface.Handover.Check` with the engine's clock, the offer, the `ETag`, `refusedHosts`, and a `Vary` the Bastion can key on), and the fill started, which takes the room |
| Direct read | `handover.Client.Open` with the hold's detached context, then `runFill` | the link client's one `GET`, checked up to the first 64 KiB of verified plaintext (Q-BAS-291); the fill reads the rest at the store's speed, `quader_bastion_fill_bytes_total{source="store"}` |
| Before the first byte | `fallback` | the forward without the offer through `send` (no second miss of the guard, Q-BAS-292); the cooldown (`handoverCooldown`, 60 s) for a failure of the network or the store (`handover.Error.Cooldown`) and for a value the Bastion refuses (`checkHandover`'s `refused`, Q-BAS-293), not for a cache or spool of its own that cannot take the fill |
| After the first byte | `fillRun.run` → `turnToMain` | a digest that differs (`handover.ErrDigest`) fails the fill and marks the key (`markNoOffer`, for `artifact_revalidate_after`); any other break closes the read and continues the spool with `mainclient.Forward{RangeFrom, IfRange}`; `continues` accepts only the `206` of the rest with the fill's `ETag`. The stall bound ends the direct read first (`fillRun.stall`), the request to the main installation after the turn |
| Outcome | `directFill.finish`, `fillRun.committed`, `onHandover` | one count of `quader_bastion_handovers_total` per handover by the path it took, and the request log's `bastion_handover` (`read`, `fallback`, `continued`, `refused`, `abandoned` for a request that ended, or whose caller's byte figures ran out after the offer, before the read started, or `reading` for a caller that left while the read ran), Q-BAS-290, Q-BAS-583 |

**The data key.** `Open` destroys the handed `HandoverKey` before it returns and holds the format's key in the read; `Read.Close`, which the
fill calls at every end of the read, destroys it. `onHandover` destroys the handed key on every path that does not reach `Open`. A caller who
leaves does not end the read: the fill outlives its caller, and its key lives until the fill ends. No log record, error text, metric or cache
entry holds the key or the link: the errors of `iface` and `handover` name neither, the link client has no upstream log and no tracer, and the
cache keeps the plaintext (sealed under its own key where it has one).

**Tests.** `internal/bastion/handover` against `maintest.Store` (the link client's headers and refusals, the two readers, the trust re-read, the
key at every end); `internal/bastion/engine` `handover_test.go` over the site double, whose main installation hands over the paths a test names
(`hoRig`); the mainclient's `TestR_BAS_073_TheClientTakesAHandoverOnlyWhenTheForwardOffered`; the promtool cases of
`QuaderBastionHandoverFailing`; the integration case that joins the main installation and a Bastion,
`TestR_BAS_070_ALargeFileIsReadFromTheObjectStore` in [handover_test.go](../../test/integration/bastion/handover_test.go), over a relay that
stands for the store's public address (`storeRelay`: it counts the bytes the store sends and can refuse an object or cut its body).

## The engine's side of every format

Package C of [Every format](../spec/bastion.md#every-format). The engine still knows families and no format: what is particular to a format
is the handshake's table (`link.State().Formats`, kept until the next handshake) and the marking.

| Piece | Where | What it does |
|---|---|---|
| Families | `forwardable.Path` in [forwardable.go](../../internal/bastion/forwardable/forwardable.go) | `FamilyAPI`, `FamilyFiles`, `FamilyLink`, `FamilyRegistry` (the registry root: `/v2`, `/v2/`, `/v2/_token`, `/v2/_catalog` and `/v2/<projectKey>/<repoKey>/…`; on a bound host every other path below `/v2/`), `FamilyBound` (a bound-host prefix outside `/v2/`, which no format declares today). The format of `/v2/` is the table's `RegistryRoot()` entry; a table that names none serves nothing below `/v2/`, and before the first handshake a path is classified by its form. `rq.facts` is the format's entry, `Lookup`'s defaults for `/files/` and a format the table does not name |
| Core routes | `versionChallenge`, `answerAnonymousToken`, `passCore`, `onPassOnly` in [registry.go](../../internal/bastion/engine/registry.go), `core` in `request.go` | the version check without a credential is the Bastion's own `401` with `registryChallenge` (realm and service of `server.base_url`, the scope of the path's name by `registryScope`, none on a core route, Q-BAS-564); an anonymous `GET` or `POST /v2/_token` is answered by the Bastion with a token of its own (payload `1:bastion:{"a":true,"exp":…}`, a random MAC, R-BAS-094, Q-BAS-435, Q-BAS-436) and an anonymous `HEAD` with `405`; the anonymous catalog is answered by `answerAnonymousCatalog` from `Deps.Catalogue` (`RegistryNames` of the public catalogue, paged as R-OCI-017 pages it, the bound prefix cut on a bound host; an empty list while the web interface is off, `503 not_ready` while no state is served, Q-BAS-565) and costs no request; with a credential, `GET /v2/_token` and the catalog are forwarded with `q.passOnly`: whatever the marking, the answer is passed on, nothing is kept, collapsed or put into an answer but the caller's credential answer. `POST /v2/_token` goes through the write probe (`204 read-with-body`) and the real request carries the form read by `stepTokenForm` |
| The scheme Token | `authorization`, `parseCredential` in [credential.go](../../internal/bastion/engine/credential.go) | `Authorization: Token <Quader token>` of the Galaxy clients is read on `/api/<format>/…` only, checked like any token, forwarded unchanged; its answers are keyed by the SHA-256 of `Token <token>`, apart from the same token's under Bearer or Basic (Q-BAS-203) |
| Registry tokens | `parseCredential` in [credential.go](../../internal/bastion/engine/credential.go), `capRead`, `capPackage`, `insufficientScope`, `registryTokenExpired` in [registry.go](../../internal/bastion/engine/registry.go) | a Bearer `qdr_rgt_` below `/v2/` only: `iface.RegistryTokenWellFormed` or `401`; `iface.RegistryTokenAnonymous` makes it the anonymous caller (`credential.dropped`: the forward has no `Authorization`, the anonymous limits and slots); its shape is recorded at most `partial` and a `401 insufficient_scope` keeps no `invalid` answer (Q-BAS-198); a package answer `full` only where `iface.RegistryTokenGrant` pulls the pair (Q-BAS-246); a token past the `exp` of its claims (`iface.RegistryTokenExpiry`) is refused without a request or a count on every replica (Q-BAS-252) |
| Bound hosts | `forwardable.Bind` and `Path` in [forwardable.go](../../internal/bastion/forwardable/forwardable.go), `Handshake.ValidateBinding` | with `BoundRepository` and `BoundFormat` of the link's state, a declared path of the bound format on an exact match is `FamilyBound`, and for a format with `/v2/` every path below it but the core routes is the bound repository with that format's facts (Q-BAS-563) |
| Signed token request, download grant | `signedRequest`, `grantCredential`, `grantTarget`, `credential.keeps` in [credential.go](../../internal/bastion/engine/credential.go), `passCore`, `errInvalidGrant` | an `Authorization` value without a scheme of `iface.SignedTokenRequestWellFormed`'s form on `GET /v2/_token` is the credential `signed`; a query with a grant's parameter on a request without `Authorization` is the credential `grant` (form and expiry by `iface.DownloadGrantExpiry`, `401 invalid_grant` otherwise), read through the read flow under `grantTarget`; neither keeps a credential, shape, URL or package answer, nor starts a background check (Q-BAS-563) |
| Shapes of the Bastion's own answers | `engine.problem`, `writeRegistryError` in [family.go](../../internal/bastion/engine/family.go) | below `/v2/` the distribution's body with the code of R-OCI-008 and the Quader code in `detail`, `Docker-Distribution-Api-Version`; everywhere else the problem details of R-BAS-029. `refuseVerdict` gives the guard's refusals the format's `RateLimitedStatus` (503 for the ClamAV definitions; `factsOf` classifies the path for the block list's refusal, which comes before step 3), rounds the wait once (`oneWait`) and names it in the detail (`refusalDetail`), and tells it in `Retry-After` and the RateLimit field's `t` capped by the format's `CapRetryAfter`; `problem` caps every other `Retry-After` of the Bastion's own the same way (R-BAS-091, Q-BAS-311) |
| Replay | `keepHeader` in [respond.go](../../internal/bastion/engine/respond.go) | `representationHeaders` (the catalog's thirteen, the content headers of R-ARCH-007 among them) and `rq.facts.ReplayHeaders`; never a per-request header, a cookie, a hop-by-hop or a `Quader-` header, whatever the table says |
| Passed on | `replayHeader`, `passedHeaders`, `locationError` in [respond.go](../../internal/bastion/engine/respond.go) | an answer of the main installation passed on, kept as a refusal or held as a private document carries an allowlist (R-BAS-099 row 5, Q-BAS-425): `representationHeaders`, `rq.facts.ReplayHeaders` (npm's `Npm-Notice`) and `passedHeaders` (the framing, `Retry-After`, `WWW-Authenticate`, `Allow`, `Link`, `Docker-Distribution-Api-Version`, `Location`); `Quader-Resolved-From`, every other `Quader-` header and the main installation's `RateLimit` fields stay. A `Location` that is neither relative nor on the scheme, host and port of `server.base_url` makes `process` and `forwardWithBody` answer `502` through `mainError` (`errForeignLocation`, `quader_bastion_refused_total{reason="foreign_location"}`, row 6) |
| What a caller reads of the Bastion | `newRq` in [request.go](../../internal/bastion/engine/request.go), `clientHandler` in [server.go](../../internal/bastion/server/server.go) | both mark the request's context `errs.WithBastionAnswer`, so every problem of the client listener has the type `about:blank` and the status phrase as its title; the texts of the Bastion's own answers are Q-BAS-321's, and the RateLimit policy names `requests`, `misses`, `failed-auth`, `blocking` (R-BAS-099 rows 2 to 4) |
| Content address | `contentAddress` in [forward.go](../../internal/bastion/engine/forward.go) | `"<hex>"` and `"sha256:<hex>"`; the conditional request sends the entry's `ETag` as stored |
| Conditionals | `planFor`, `notModifiedSince` in [serve.go](../../internal/bastion/engine/serve.go) | `If-None-Match`, or without it `If-Modified-Since` against the entry's `Last-Modified`, before `Range` with `If-Range`, for an entry, a document held in memory and a running fill alike |
| Fills | `fillSpool`, `serveFill`, `streamFill`, `followFill` in [fill.go](../../internal/bastion/engine/fill.go) | one spool for an artifact and for a shared document above `docMemory` (64 MiB; a test lowers it) with a content-address `ETag` within `max_object_bytes` and `documents_max_bytes` (`spoolable`). Every caller is answered from the answer's validator, date and length at once (304, 416, 200 or 206) and served `[start, end]` from the spool as it grows, the last 64 KiB of its range held back until the commit (Q-BAS-197). The leader hands the fill to its flight (`call.startFill`); a waiter of the same cache key follows it after its own permission (`followFill`: a fill kept for the request's repository (`allowed`) and a usable `full` answer, a package answer `full` on the package of the entry the fill writes (`fillRun.ent`, R-BAS-085) or a URL answer, or for an artifact a conditional request with the fill's `ETag`, answered `304` and served through `baseline.run`; a document only on `full` or a `full` package answer, Q-BAS-200). A follower holds a reference of the spool (`fillRun.acquire`) |
| Across replicas | `waitRemote` in [readflow.go](../../internal/bastion/engine/readflow.go) | waits while another replica holds the fetch lock (the cluster's hold extends it while the fill runs) up to `engine.fillWaitMax`, `bastion.cache.fill_wait_max`, then decides again: a hit once the other fill committed, or its own fetch |
| Downloads | `serveEntry`, `copySource` in [readflow.go](../../internal/bastion/engine/readflow.go), `serveFill` | an entry the main installation's marking counted (`cache.Entry.Counted`, renewed by a `304`) is reported at every serve from the cache, a document included, and so is a caller's own copy of a counted answer (`privDoc.Download`); an uncounted artifact is not; a follower of a counted fill is reported, the leader's serve is the main installation's |

`maintest` sends `maintest.Formats()` (the table of today's formats) by default; `SetFormats` and `SetBoundRepository` change it. The link
refuses a table that fails `HandshakeFormats.Validate`: the handshake fails and the replica is unreachable (Q-BAS-199).

### The real clients through a Bastion

A measurement before landing, once (R-BAS-060), not a test. Measured on 2026-11-22 on an arm64 workstation (Docker Desktop, 20 CPUs)
against a stack of its own: PostgreSQL 18.6, Valkey 9.1.3 and SeaweedFS 4.51 of `tools/versions.env` in a compose project, the main
installation (`quader serve --role all`, `server.base_url` `https://quader.bas-c.test:38443`, the Bastion's base URL in
`server.additional_base_urls`, the Bastion's address in `bastions.trusted_proxies`, `audit.record_downloads`) and one Bastion replica
(`quader serve --role bastion`, the volume backend, `server.base_url` `https://packages.bas-c.test:38444`, the limits raised) on the
host, TLS everywhere with a CA of the measurement. Every client ran in a container of the repository's pinned image with the CA mounted
and the Bastion's host mapped to the host gateway; nothing was changed on the host. The credential was an administrator's service
account token (a `full` reader); a registry token, which every image client takes, is a `partial` reader (Q-BAS-167). "Main" counts
what the main installation was asked (the Bastion's `quader_bastion_main_requests_total`, feed and handshake left out).

| Client (version) | Command | Seen |
|---|---|---|
| Docker Engine 29.9.3 (`docker:dind` of `E2E_OCICLIENTS_DOCKER_IMAGE`) | `docker login packages.bas-c.test:38444 -u ops --password-stdin` | the version check without a credential is the Bastion's own `401`; `GET /v2/_token` with Basic and the version check with the token: 2 forwards |
| the same, a fresh engine | `docker pull packages.bas-c.test:38444/web/docker-local/app:1` (an index of a manifest, its provenance, a config and two layers of 3 and 5 KB, built `FROM scratch`), cold | 0.21 s; `POST /v2/_token` (probe and request), the tag's document, 6 artifacts filled, 1 already cached answered `304`: 9 forwards, 1 conditional, 1 probe |
| the same, another fresh engine | the same pull, warm | 0.21 s; 12,278 bytes from the cache, 1,002 from the main installation (the token and the tag's document, `private` for a registry token); 7 conditional requests, all `304`, 3 forwards, 1 probe (H-1242) |
| Podman 5.8.9 (`E2E_OCICLIENTS_PODMAN_IMAGE`) | `podman login …`, `podman pull packages.bas-c.test:38444/web/docker-local/app:1`, warm | 0.28 s; `GET /v2/_token` with Basic, the tag's document, 4 artifacts after a `304` each; 9,607 bytes from the cache |
| crictl 1.36.0 with containerd 2.3.4 (the kind node of `DEV_KIND_NODE_IMAGE`, run as a plain container, `hosts.toml` with the CA) | `crictl pull --creds ops:<token> packages.bas-c.test:38444/web/docker-local/app:1`, warm | 0.19 s; 5 artifacts after a `304` each, 3 forwards, 2 probes; 10,462 bytes from the cache |
| curl 8 of the host, Podman 5.8.9 and a fresh Docker Engine at once | the layer of 286 MiB of `web/docker-local/big:1`, cold: `curl -r 100000000- …/blobs/sha256:b81e…` with the token, then `podman pull` and `docker pull` of the image while it runs | the resumed download (`206`, 200,091,746 bytes) got its first byte after 1.85 s, when the fill reached byte 100,000,000, and ended after 5.2 s; podman's pull took 5.3 s and Docker's 2.1 s. The main installation sent the layer once (`200` in 5.2 s) and answered the two other callers' conditional requests `304` (one after 33 ms, while the fill ran): one transfer for three callers (R-BAS-054) |
| APT 3.0.4 in Debian 13 (`E2E_APTCLIENTS_DEBIAN13_IMAGE`) | `apt-get update` and `apt-get install bas-c-hello` (a package of 776 bytes in `web/apt`, the only source, `Signed-By` with the key read through the Bastion, the token in `auth.conf`), cold | update 0.17 s, install 0.58 s; the `InRelease` (a shared document), the by-hash `Packages` and the pool file (artifacts): 3 forwards; the signature verified |
| APT 2.8.3 in Ubuntu 24.04 (`E2E_APTCLIENTS_UBUNTU2404_IMAGE`) | the same, warm | update 0.26 s, install 0.31 s; 3 hits, nothing asked of the main installation |
| ansible-galaxy of ansible-core 2.17.14 (`E2E_ANSIBLECLIENTS_CORE217_IMAGE`) | `ansible-galaxy collection install bas_c.hello -p … --server https://packages.bas-c.test:38444/api/ansible/web/galaxy/ --token …`, cold, then warm in a fresh directory | cold 0.74 s: 4 shared documents and the collection's archive, 5 forwards; warm 0.39 s: 2 hits, nothing asked. The first attempt was refused `401` by the Bastion itself: ansible-galaxy sends `Authorization: Token`, which the Bastion did not read; fixed with [Q-BAS-203](../spec/bastion.md#q-bas-203--the-galaxy-clients-scheme-token-is-a-credential-of-the-protocol-family-keyed-apart). ansible-core 2.21.6 (Python 3.13) refused the measurement's CA, which carries no key usage, before any request; a property of the measurement's CA |
| freshclam 1.5.5 (`CLAMAV_IMAGE`) | `freshclam --stdout` with `PrivateMirror https://packages.bas-c.test:38444/api/clamav/upstream/clamav`, anonymous at `public`, into an empty directory, then again (freshclam's check) | first run 9.8 s (most of it freshclam's test of the databases): `main.cvd` (89,072,577 bytes), `daily.cvd` (23,446,618) and `bytecode.cvd` (281,702), 112.8 MB from the cache; the main installation sent `main.cvd` once (`200` in 1.4 s, spooled by its content address because it is above the memory bound, Q-BAS-173) and every `.cld` request `404` (3 per run, measured before the `.cld` route; since then once per negative period, [H-1296](../spec/bastion.md#h-1296--a-bastion-asks-the-main-installation-for-each-databases-cld-once-per-negative-period-and-replica)); the check run 0.39 s: the three headers from the cache, `206` |

The containers came from ClamAV's network once, by freshclam 1.5.5 itself, into a generic repository the main installation imported
from (`malware.database.source: repository`); `daily.cvd` was read once through the Bastion before the first run.

**Warm pulls of an image of ten layers, before and after the answers per package** (R-BAS-088, measured once on 2026-11-23, not a test).
On a kind cluster of its own (Docker Desktop on the same arm64 workstation), the dev profile `oci` with the main installation of the image of
the read shapes' package 4, and the set's Bastion `bastion-oci` (one replica, the volume backend, no Valkey, `answers.period` 30 s, both
revalidation periods 90 s): "after" ran the Bastion of the same image, "before" the Bastion of the commit before it (`713a4e846`: interface 5,
the main installation marks packages, the Bastion ignores them), switched with `kubectl set image`, its cache refilled by a cold pull. The
image `e2e/oci-e2e/e2e-baspkg4-ten:1` is one manifest, a config and ten layers of 1 to 2 KB (`FROM scratch`, ten `COPY`, built with
`--provenance=false`), private; the credential a service account's token that reads the repository, so every client takes a registry token
per pull. The clients: Docker Engine 29.9.3 and Podman 5.8.9 in the set's client pods with the client setup's snippets for the Bastion, and
crictl 1.36.0 with containerd 2.3.4 on the cluster's control-plane node (`crictl pull --creds`). Each pull ran after `system prune` or
`crictl rmi`, a second after the one before (a new registry token each), and the cache was filled by a cold Docker pull 20 s after the
set-up's last feed entry (a younger entry makes every cached entry stale, R-BAS-020). Counted: the Bastion's
`quader_bastion_main_requests_total` by `kind` before and after each pull, the feed, the handshake and the downloads left out.

| Client, warm pull | Before | After | What is left after |
|---|---|---|---|
| Docker Engine 29.9.3 | **16**: probe and `POST /v2/_token`, its first `HEAD` of the tag without a credential (`401`), the `HEAD` of the tag with the token, 12 conditional requests answered `304` (the manifest, the config, ten layers); the same again | **4**: the probe and the token, the anonymous `HEAD` (Q-BAS-560), the `HEAD` of the tag (Docker never `GET`s the tag, so it has no entry and is forwarded; its marking gives the package answer); the same again | no conditional request, no check |
| Podman 5.8.9 | **13**: the token, the tag (forwarded, it had no entry), 11 conditional requests; then **14**: the token, one check, 12 conditional requests | **2**: the token and the tag (forwarded, now kept `shared` with the image's package); then **2**: the token and one check | the token step and the first read of each new token |
| crictl 1.36.0, containerd 2.3.4 | **19**: two probes and two tokens (containerd takes one for the resolution and one for the fetch), two checks, 13 conditional requests (the tag's document, the manifest, the config, ten layers); then **18** (one check) | **6**: the two probes, the two tokens and their two checks; then **5** (one check) | the token step and one check per new token |
| Docker, cold (for reference) | 16: 15 forwards (the token, the two `HEAD`s, the manifest, the config, ten layers), one probe | 16, the same | — |

Since this measurement the probe is gone (interface version 8, R-BAS-095) and the anonymous `HEAD` is answered at the Bastion after one
check per repository, client address and answer period
([Q-BAS-560](../spec/bastion.md#q-bas-560--the-anonymous-callers-401-is-learned-by-one-check-and-the-bastion-answers-the-challenge-from-then-on)):
derived, a warm Docker pull costs 2 and a containerd pull 3 to 4. The Docker figure is held by the engine's unit test
`TestR_BAS_085_AWarmDockerPullCostsTheTokenAndTheFirstReadOfItsRegistryToken`; the clients were not measured again.

What the two questions of the plan came to: Docker 29.9.3 asks its token by `POST` with the probe on every pull, and the third forward of
the warm pull measured on 2026-11-22 was no version check sent with the token: it is Docker's `HEAD` of the tag without a credential,
which it sends first because it resolves through its containerd image store and which the Bastion forwards while the main installation
admits anonymous reads (Q-BAS-560). The planner's derivation (Docker 3, Podman 2, the kubelet 3 after) assumed the Bastion answered that
challenge itself and served the tag's `HEAD` from the cache; with the cluster's public repository and a client that only `HEAD`s the tag,
a Docker pull costs one forward of each more. The first run of the set's Bastion case with the tightened assertion also showed why the case
waits for the feed: the pushes and policies of the set-up are feed entries, and within the skew margin of one every entry is revalidated
(Q-BAS-271).

What the two questions the planner left open came to:

- **A challenge without a scope** (Q-BAS-196, superseded by Q-BAS-564 for Ollama, which takes the scope from the challenge alone): containerd 2.3.4 (crictl) sends its first `HEAD` of the tag without a credential, gets the
  Bastion's own `401` with `Bearer realm="https://packages.bas-c.test:38444/v2/_token",service="packages.bas-c.test:38444"`, asks the
  token service by `POST` for the scope of the reference it pulls and pulls; Docker 29.9.3 meets the same challenge at its version
  check and does the same, Podman 5.8.9 asks by `GET`. No client needed the scope in the challenge.
- **The largest ClamAV container**: `main.cvd` of version 63 is 89,072,577 bytes (84.9 MiB), above the memory bound of 64 MiB; the
  spool path of Q-BAS-173 serves it from the cache.

## What a client's command costs through a Bastion (measured 2026-11-26)

The measurement W34-E4 of [bastion-limits.md](bastion-limits.md#e4--the-measurement-run-once), run once; it is not a test. Its numbers set
the figures of the two Bastion profiles (package E8, [R-LIM-046](../spec/usage-and-limits.md#r-lim-046--the-bastions-profiles-and-presets)),
the anonymous ceiling's default (E9a, [R-BAS-094](../spec/bastion.md#r-bas-094--what-an-anonymous-request-may-cause-at-the-main-installation))
and the throughput cap's (E10, [R-BAS-097](../spec/bastion.md#r-bas-097--the-throughput-between-the-main-installation-and-a-bastion)). The
scripts that produced them, and how to run them again, are [hack/bastion-measure](../../hack/bastion-measure/README.md). *Measured* is a number
read on that day from a request record, a counter or a client's output; *derived* one that follows from a measured number and the sizes of
[R-LIM-042](../spec/usage-and-limits.md#r-lim-042--what-one-act-of-a-client-costs-in-the-byte-upstream-and-refused-figures) or the protocol.

**The set-up.** One arm64 workstation (Apple M1 Ultra, 20 cores, 128 GiB; Docker Desktop's VM with 20 CPUs and 16 GiB), shared with other
builders: the load average was 26 to 46 throughout, so every wall time below is an upper bound, never a target. The main installation was the
working tree's `quader serve --role all` (commit `352000203`) on the stores of the worktree's own instance of the UI development profile
(PostgreSQL 18.6, Valkey 9.1.3, SeaweedFS 4.51), with TLS. The Bastion was the same binary's `--role bastion`: one replica, the volume
backend, no Valkey, every figure at its default (`bastion.main.max_concurrent` 64, so 16 slots for anonymous callers;
`queue_timeout` 2 s; `limits.anonymous` 50/s, burst 1,000; `limits.authenticated` 200/s, burst 4,000), restarted with an empty cache
before each cold run, and the cold run started 20 s after it was ready (a younger feed entry makes every filled entry stale,
[Q-BAS-271](../spec/bastion.md#q-bas-271--the-end-to-end-warm-assertion-counts-what-a-warm-pull-asks-about-artifacts)). The warm run
followed a few seconds later through the same Bastion. The clients ran in the format journeys' images, in containers that reached the
Bastion through the host gateway, so the Bastion saw every one of them from one address. Counted: the request records (`log=request`) of
both processes whose start lies in the run's window, and the growth of the Bastion's counters; "to the main installation" leaves out the
feed and the handshake. The content was generated into local repositories of the main installation: an npm tarball is about 245 bytes, a
`.nupkg` with its version list about 475 bytes, so the bytes of npm, NuGet, APT and Galaxy below are the generated ones and the real ones are derived from
R-LIM-042; the images are real in size.

| Client | Version | Image |
|---|---|---|
| npm | 11.21.1 | `quader-e2e-clients` (`npm11`) |
| dotnet (NuGet) | .NET SDK 10.0.403 | `quader-e2e-nugetclients` |
| Docker Engine | 29.9.3 | `quader-e2e-ociclients-docker` |
| Podman | 5.8.9 | `quader-e2e-ociclients-podman` |
| APT | 3.0.4 (Debian 13) | `quader-e2e-aptclients-debian13` |
| ansible-galaxy | ansible-core 2.17.14 | `quader-e2e-ansibleclients-core217` |
| curl | 8.14.1 | `quader-e2e-aptclients-debian13` |

### One command through a cold and a warm Bastion

The commands: `curl` of a file of 1 MiB; `npm ci` of a lockfile of 475 packages; `dotnet restore` of a project of 200 packages from one
feed; `docker pull` and `podman pull` of an image of one layer of 4 KiB ("small"), of 40 layers of 1 to 2 KiB ("40 layers") and of eight
layers of 128 MiB of random bytes (1 GiB); `apt-get update` and `apt-get install` of five packages that share a sixth; `ansible-galaxy
collection install` of a collection with three dependencies. The image clients with a credential ran `docker login` or `podman login` in
the same container first, so their runs hold the login's token and version check. Each cell is measured.

**Anonymous** (the repositories readable by anyone):

| Command | Run | Requests at the Bastion | To the main installation, by kind | Bytes from the main installation | Bytes to the client | At once: Bastion / main | Misses, first minute | Wall s |
|---|---|---|---|---|---|---|---|---|
| curl | cold | 1 | 1 forward | 1,048,576 | 1,048,576 | 1 / 1 | 1 | 0.03 |
| curl | warm | 1 hit | 0 | 0 | 1,048,576 | 1 / 0 | 0 | 0.00 |
| npm ci | cold | 475 | 475 forwards | 116,241 | 116,241 | 15 / 15 | 475 | 7.6 |
| npm ci | warm | 475 hits | 0 | 0 | 116,241 | 13 / 0 | 0 | 1.0 |
| dotnet restore | cold | 441: 401 misses, 40 refused `503` busy | 401 forwards (the service index, 200 version lists, 200 packages) | 95,603 | 108,523 | 200 / 16 | 401 | 3.5 |
| dotnet restore | warm | 401 hits | 0 | 0 | 95,603 | 32 / 0 | 0 | 0.2 |
| docker, small | cold | 4 | 4 forwards (`HEAD` of the tag, manifest, config, layer) | 4,892 | 4,892 | 1 / 1 | 4 | 0.09 |
| docker, small | warm | 4: 3 hits, the tag's `HEAD` a miss | 1 forward (the `HEAD` of the tag) | 0 | 4,892 | 1 / 1 | 1 | 0.27 |
| docker, 40 layers | cold | 43 | 43 forwards | 77,415 | 77,415 | 3 / 3 | 43 | 2.6 |
| docker, 40 layers | warm | 43: 42 hits | 1 forward | 0 | 77,415 | 1 / 1 | 1 | 1.0 |
| docker, 1 GiB | cold | 11 | 11 forwards | 1,073,830,737 | 1,073,830,737 | 3 / 3 | 11 | 32.4 |
| docker, 1 GiB | warm | 11: 10 hits | 1 forward | 0 | 1,073,830,737 | 3 / 1 | 1 | 3.6 |
| podman, small | cold | 5: the challenge `401` the Bastion's own | 4: 1 token, 3 forwards | 5,378 | 5,535 | 1 / 1 | 4 | 0.10 |
| podman, small | warm | 5: 3 hits | 1 token | 486 | 5,535 | 1 / 1 | 1 | 0.03 |
| podman, 40 layers | cold | 44 | 43: 1 token, 42 forwards | 77,901 | 78,058 | 6 / 6 | 43 | 1.5 |
| podman, 40 layers | warm | 44: 42 hits | 1 token | 486 | 78,058 | 4 / 1 | 1 | 0.8 |
| podman, 1 GiB | cold | 12 | 11: 1 token, 10 forwards | 1,073,831,217 | 1,073,831,374 | 6 / 6 | 11 | 27.3 |
| podman, 1 GiB | warm | 12: 10 hits | 1 token | 480 | 1,073,831,374 | 6 / 1 | 1 | 2.7 |
| apt-get update, install | cold | 8 (`InRelease`, one by-hash `Packages`, six packages) | 8 forwards | 6,484 | 6,484 | 2 / 1 | 8 | 0.3 |
| apt-get update, install | warm | 8 hits | 0 | 0 | 6,484 | 4 / 0 | 0 | 0.1 |
| ansible-galaxy install | cold | 17 (13 documents, 4 archives) | 17 forwards | 10,684 | 10,684 | 1 / 1 | 17 | 0.4 |
| ansible-galaxy install | warm | 17 hits | 0 | 0 | 10,684 | 1 / 0 | 0 | 0.1 |

**With a credential** (the reader's technical token, which reads the project; the repositories private):

| Command | Run | Requests at the Bastion | To the main installation, by kind | Bytes from the main installation | At once: Bastion / main | Misses, first minute | Wall s |
|---|---|---|---|---|---|---|---|
| curl | cold / warm | 1 / 1 hit | 1 forward / 0 | 1,048,576 / 0 | 1 / 1 | 1 / 0 | 0.03 / 0.00 |
| npm ci | cold / warm | 475 / 475 hits | 475 forwards / 0 | 116,241 / 0 | 15 / 15 | 475 / 0 | 1.1 / 1.0 |
| dotnet restore | cold | 802: each request first without the credential, answered `401` by the Bastion itself, then again with it | 401 forwards | 95,603 | 200 / 65 | 401 | 4.3 |
| dotnet restore | warm | 802: 401 hits, 401 challenges | 0 | 0 | 34 / 0 | 0 | 1.0 |
| docker, small | cold | 9 | 8: 3 tokens, 5 forwards | 6,602 | 1 / 1 | 7 | 0.15 |
| docker, small | warm | 9: 3 hits | 5: the login's token and version check, the pull's probe and token, the tag's `HEAD` | 1,710 | 1 / 1 | 4 | 0.14 |
| docker, 40 layers | cold / warm | 48 / 48 | 47 (3 tokens, 44 forwards) / 5 | 79,125 / 1,710 | 3 / 3 | 46 / 4 | 1.7 / 0.3 |
| docker, 1 GiB | cold / warm | 16 / 16 | 15 / 5 | 1,073,832,441 / 1,704 | 3 / 3 | 14 / 4 | 26.7 / 5.2 |
| podman, small | cold / warm | 8 / 8 | 6 (2 tokens, 4 forwards) / 4 (2 tokens, the version check, 1 credential check) | 6,602 / 2,008 | 1 / 1 | 6 / 3 | 0.8 / 0.09 |
| podman, 40 layers | cold / warm | 47 / 47 | 45 / 4 | 79,125 / 2,008 | 6 / 6 | 45 / 3 | 0.6 / 0.5 |
| podman, 1 GiB | cold / warm | 15 / 15 | 13 / 4 | 1,073,832,441 / 2,000 | 6 / 6 | 13 / 3 | 46.8 / 8.5 |
| apt-get update, install | cold / warm | 8 / 8 hits | 8 forwards / 0 | 6,484 / 0 | 1 / 1 | 8 / 0 | 0.7 / 0.1 |
| ansible-galaxy install | cold / warm | 17 / 17 hits | 17 forwards / 0 | 10,684 / 0 | 1 / 1 | 17 / 0 | 2.7 / 0.9 |

What the two tables show, beside the counts:

- **No command needed a credential check of its own** on a cold Bastion: a forward carries the caller's credential and the marking answers
  its shape. The one check is podman's warm pull, whose registry token is new at every pull.
- **A credential that is configured is not always sent.** `dotnet` sends the feed's credential only after a `401`: against a public
  repository the restore with the reader's credential ran anonymous (432 requests at the Bastion, 31 of them `503` busy, the fills charged to
  the anonymous class), and against a private one every one of its 401 requests came twice. npm, ansible-galaxy and curl send theirs
  with every request; docker and podman take a registry token.
- **One anonymous `dotnet restore` of 200 packages meets the 16 anonymous slots of a Bastion of one replica**: 200 requests at once, 31 to 40
  of them answered `503` busy after the queue's 2 s. NuGet retried each and the restore succeeded (exit 0), 3.5 s cold.
- **A warm docker pull still sends the tag's `HEAD` to the main installation** (Q-BAS-271, Docker never `GET`s the tag, so it has no entry;
  answered from the cache since W34-E18, [below](#a-head-of-a-document-answered-from-the-cache)), and every warm pull with a credential costs its token requests; podman's anonymous token is forwarded too, which
  [Q-BAS-335](../spec/bastion.md#q-bas-335--the-bastion-answers-an-anonymous-token-request-itself) will answer at the Bastion.
- **The 1 GiB image** crossed from the main installation at 23 to 51 MB/s here (21 to 47 s cold), and from the Bastion's cache in 2.6 to
  8.5 s (126 to 400 MB/s), on loopback and under the load above.

**Derived for real content** (the counts above, the sizes of R-LIM-042): a cold anonymous `npm ci` of 475 packages through a Bastion
in front of a main installation that holds them costs 475 misses and 88 MB from the main installation (186 kB a tarball); a cold
`dotnet restore` of 200 packages 401 misses and 0.3 GB; `apt-get update` of a real suite about 12 requests (here 2: one component, one
architecture, a small suite) and an install of 106 packages 106 more, 105 MB; `ansible-galaxy` installs 4 requests per collection and one
for the server, 51 and 11 MB for R-LIM-042's twelve collections.

**`freshclam` was not measured** on this day: the measurement's main installation runs no `malware-updater-freshclam`, so its
`upstream/clamav` holds no container, and the containers are not fetched from ClamAV's network for a measurement. The run of 2026-11-22
above stands: a first run 112.8 MB from the cache, `main.cvd` from the main installation once, three `404` for `.cld` per run.

### The overflow attack, scaled down

A Bastion with `bastion.cache.max_bytes` 2 GiB and `documents_max_bytes` 256 MiB, `server.trusted_proxies` this machine; a caller without a
credential asked through 32 connections for the 768 distinct files of 4 MiB of a public generic repository (3 GiB, so each file was evicted
before it was asked for again), in order and from the start again, from 256 addresses (`X-Forwarded-For`) for 120 s and from one address for
90 s. A warm `npm ci` with the reader's credential ran before, in the attack's 60th second and after it. Measured, per second from the
Bastion's counters:

| | 256 addresses, 120 s | One address, 90 s |
|---|---|---|
| The attacker got | 1,022 files (4.27 GB), 309 `503` busy | 1,120 files (4.68 GB), 18 `503` busy |
| Requests from the Bastion to the main installation | 1,451 forwards, 12.2 a second on average, at most 95 in one second (the npm install's 475 among them) | 1,579 forwards, 17.7 a second, at most 136 |
| Bytes from the main installation to the Bastion | 4.09 GB, 34 MB/s on average, at most 67 MB/s | 4.62 GB, 52 MB/s, at most 80 MB/s |
| Requests in flight for anonymous callers | 16 of 16, every second | 16 of 16 |
| The cache | artifacts at most 1.80 GB of the 1.88 GB (1.75 GiB) left beside the documents; 2,367 entries evicted; 30 hits | 1.86 GB; 2,233 evicted; no hit |
| The warm `npm ci`, before / during / after | 475 hits, 0 to the main installation, 1.3 s / 475 misses, 475 forwards, 6.2 s / 475 misses, 1.5 s | the same: 447 of the tarballs during, 458 after were misses forwarded, within windows cut at whole seconds |

- **What it evicts: everything, the working set first.** Before R-BAS-098 a fill counted as an access and the sweep evicted by last access: the 475
  tarballs that had been served twice were gone within the first minute, and stayed gone after the attack.
- **What bounds the attack today is the 16 anonymous slots and the main installation's speed**, not a request figure: from 256 addresses or
  from one, no address met its rate or miss figure (1,000 misses a minute), and each slot held a fill of 4 MiB for 1.2 to 2.8 s. With
  artifacts of a few kilobytes the same slots carry hundreds of forwards a second: a cold anonymous `npm ci` alone made 475 in 1.1 s.
- **The signed-in install was not refused during the attack**: its fills take the other 48 slots. It became a cold install (6.2 s instead of
  1.3 s).
- **With the defaults a cache of 2 GiB keeps no artifact at all.** `documents_max_bytes` (2 GiB) is a share of `max_bytes`; at
  `max_bytes` 2 GiB the first run of the attack had every one of 1,531 fills refused "no room", and every request went to the main
  installation. The scaled-down runs above give documents 256 MiB. Neither configuration starts any more: the role and the chart refuse an
  artifacts' room below one `max_object_bytes` (R-BAS-031), and `hack/bastion-measure/attack.sh` now also lowers `max_object_bytes` to 1 GiB.

### A HEAD of a document answered from the cache

W34-E9b measured on 2026-11-26 that every warm `docker pull` still sent the tag's `HEAD` to the main installation (cold 4 requests, every
warm pull 1, from any address): a `HEAD` answer has no body, the read flow kept a document only from a `GET` answered `200`, and Docker and
containerd `HEAD` a tag and never `GET` it. W34-E18 built what that measurement proposed, for every format
([R-BAS-021](../spec/bastion.md#r-bas-021--fetching-on-a-miss-with-the-callers-credential),
[Q-BAS-475](../spec/bastion.md#q-bas-475--a-head-of-a-document-is-answered-from-what-the-bastion-keeps) to
[Q-BAS-478](../spec/bastion.md#q-bas-478--a-refused-get-of-a-head-passes-the-heads-answer-on)), in
[headfill.go](../../internal/bastion/engine/headfill.go):

| Case | What the read flow does | Where |
|---|---|---|
| `HEAD` of a fresh entry or copy | answered from it with the `GET`'s headers and no body, as before (`serveSource`, `serveFill` write no body for a `HEAD`) | `fromEntry`, `fromAnonymousCopy` |
| `HEAD` miss | forwarded as `HEAD`: the Bastion knows a route's kind only from the marking. A `200` marked `Quader-Bastion-Transfer` is passed on. Any other marked `shared` or `private` whose `Content-Length` is within the memory bound of its class (the smaller of 64 MiB and `documents_max_bytes`, or `private_documents_max_bytes`; a token caller's copy needs an `ETag`) and whose `Vary` is keyable: the HEAD's slot is freed, `admitFill` charges a miss of the address, checks the caller's uncached bytes of the hour (`Charge.Uncached`) and charges an upstream request, and `ask` sends the `GET` with `rq.asGet` set; `process` handles its answer as a `GET`'s (`sentMethod`) and serves the `HEAD` from what it kept; the bytes it read are the caller's uncached bytes ([Q-BAS-549](../spec/bastion.md#q-bas-549--the-get-of-a-head-is-paid-from-the-callers-uncached-bytes)) | `fillForHead` from `onShared`, `onPrivate` |
| the `GET` refused or failed | the `HEAD`'s answer is passed on, nothing kept, nothing written by the refusal | `admitFill`, `fillForHead` |
| conditional request of a `HEAD` | a conditional `GET` when the key holds a document entry within the memory bound or the caller's copy (a `304` renews, a `200` replaces, a `404` marked `absent` is kept, a `403` kept as the URL answer); a conditional `HEAD` for an artifact, and for a caller whose uncached bytes of the hour are spent (Q-BAS-549); the body a `GET` for a `HEAD` reads is charged to them as it is read (`payRead`) | `headAsGet` from `conditional` |
| `HEAD` of an artifact | never a `GET` (it would be a download at the main installation): from a kept artifact, else forwarded as `HEAD` | `onArtifactBody` (unchanged) |

What it costs, measured and derived:

- **Measured** (area `bastion`, 2026-11-26, the anonymous world of
  `TestR_BAS_021_R_BAS_094_AnAnonymousPullAndAnAnonymousDocumentSpareTheMainInstallation`, an image of two blobs of 1 KiB, Docker's
  sequence with a tag no client fetched by `GET`): the first pull from address A cost the main installation 2 requests, both for the tag
  (the `HEAD`, then the `GET`); the same pull from address B cost 0. The test keeps the second figure as its assertion, counted at the main
  installation's side. The audit log of the main installation then held `artifact.downloaded` for `app/_tags/head-only` from address A,
  origin the main installation: the `GET` of a `HEAD` was a download there
  (closed by W34-E19, below).
- **Measured** (`BenchmarkR_NPM_010_RenderThousandVersions`, Apple M1 Ultra, 2026-11-26): an npm package of 1,000 versions renders in
  about 19 ms to 2.7 MiB (full) or 2.3 MiB (abbreviated).
- **Derived:** a cold `HEAD` of such a document costs the main installation one rendering (the `HEAD` renders it, the `GET` is served from
  the rendition it kept) and 2.7 MiB of transfer, once per cache key and period, which a caller who sent the `GET` would cause as well.
  Above 64 MiB a `HEAD` stays one forward per request ([Q-BAS-477](../spec/bastion.md#q-bas-477--the-get-of-a-head-is-sent-only-for-a-document-the-bastion-keeps-in-memory)).

**No download at the main installation (W34-E19, [interface version 9](../spec/bastion.md#the-interface-version-9-a-head-is-no-download-and-a-replica-says-whose-cache-it-reports)).** Every `GET` the read flow sends for a
`HEAD` (`rq.asGet`: the fill and the conditional `GET`) goes out with `mainclient.Forward.ForHead`, which the client writes as
`Quader-Bastion-For-Head: true` after the caller's headers ([Q-BAS-479](../spec/bastion.md#q-bas-479--a-get-a-bastion-sends-for-a-head-says-so-in-a-header-of-the-request)). At the main installation:

| Step | Where | What it does |
|---|---|---|
| Recognition | [recognize.go](../../internal/bastionmain/recognize.go) | reads the header of a recognized forwarded `GET` into `Recognition.ForHead` and removes it, as it removes the handover's offer; an ordinary request loses it too (`withoutOffer`) |
| The route's kind | `setRoute` of [mark.go](../../internal/api/bastionmark/mark.go), `Absence.NoteRoute` | notes the kind of the matched route in the request's record |
| The statement | `ForHead`, `StatesForHead` of [recognition.go](../../internal/bastionmain/recognition.go) | `ForHead` holds on a metadata or computed route only (Q-BAS-482): an artifact's `GET` counts whatever a Bastion token says |
| A stored file | `NoteDownload` of [absence.go](../../internal/bastionmain/absence.go), called by the serve point and the remote's `Artifact` where `gatesDownload` holds | `ForHead` ends once a stored file is served as a download, on a route of any kind (Q-BAS-96610) |
| The download recording | `Served` of [stats.go](../../internal/items/stats.go), `items.Options.NoDownload` wired in [wire_files.go](../../internal/app/wire_files.go) | records nothing for it: no statistics, no activity, no `artifact.downloaded` |
| The limits | stage 7 of [ratelimit.go](../../internal/api/v1/ratelimit.go), `Charge.NoDownload` of [charge.go](../../internal/limits/charge.go) | asks `ForHead` where a download is counted (the route is unknown at stage 7): no cached bytes, no pacing, no admission, no parallel lease; request and upstream figures stay |

The marking is the `GET`'s, `Counted` included, so the Bastion records the entry as counted and reports a later `GET` it serves from it.
Measured (area `bastion`, 2026-11-26, `TestR_BAS_059_DockersHeadOfATagIsNoDownloadAtTheMainInstallation`, an image of two blobs of
1 KiB): Docker's sequence recorded three `artifact.downloaded` at the main installation (the manifest by digest and two blobs, one unit),
four with the item store's switch left out; the test took 3.5 s.
  A warm `docker pull` costs nothing within `metadata_revalidate_after` and one conditional `GET` of the tag after it, so the anonymous
  ceiling no longer bounds warm pulls of a public image ([R-BAS-094](../spec/bastion.md#r-bas-094--what-an-anonymous-request-may-cause-at-the-main-installation)'s table).

### The flood again, with the protection of what was served twice (measured 2026-11-26)

W34-E11 ran the attack above once more, before and after its change ([R-BAS-098](../spec/bastion.md#r-bas-098--the-cache-protects-what-was-served-twice)):
`hack/bastion-measure/attack.sh run e11-before 256 120` with the Bastion built from `56f565e9a`, then `attack.sh run e11-after 256 120`
with the change, each on a Bastion started with an empty cache of 2 GiB (`documents_max_bytes` 256 MiB, `max_object_bytes` 1 GiB), the same
main installation (the change's binary; E11 changes nothing on its side) on the worktree's own instance 6 of the UI development profile,
32 anonymous connections from 256 addresses for 120 s over the 768 files of 4 MiB, and the reader's `npm ci` of 475 packages before, in about
the flood's 50th second and after it. The npm install's working set was served twice before the flood: once by the filling `npm ci`, once by
the one before. Load average 16 to 19 on 20 cores during both runs. The scripts needed one repair first: the main installation's
`bastions.trusted_proxies` is gone (E13), so `run.sh main` now lists `127.0.0.1/32` as the registration's `egress`. Measured, from the request
records of the two processes (windows widened to the whole install) and the Bastion's counters:

| | Before (`56f565e9a`) | After (E11) |
|---|---|---|
| `npm ci` before the flood | 475 hits | 475 hits |
| `npm ci` during the flood | 475 misses, 475 forwards, 116,241 bytes from the main installation | 475 hits, 0 to the main installation |
| `npm ci` after the flood | 475 misses, 475 forwards, 1.0 s | 475 hits, 0 to the main installation, 0.7 s |
| The artifact area, at most | 1.86 GB of 1.88 GB | 1.84 GB |
| Size evictions during the flood | 3,516 | 1,255 |
| `quader_bastion_cache_protected_bytes{artifacts}` after it | — | 116,241: the 475 tarballs, nothing of the flood |
| The attacker got | 2,983 files (12.5 GB), no `503` | 1,726 files (7.2 GB), 221 `503` busy |

- **The warm install stays warm.** Before the change the flood evicted the 475 tarballs within its first 50 s and they stayed gone (as
  on the first run); after it every one of the 475 was a hit during and after the flood, and none of the flood's files was protected:
  each was asked for once in a cycle of 3 GiB through a cache of 1.75 GiB, so none was served from the cache.
- **The attacker's figures differ between the two runs, and that is not attributed to E11.** E11 changes no admission and no request path; the
  sweep lists the markers once more per area. The second run's fills of 4 MiB were slower (60 against 104 MB/s), which with 16 anonymous slots
  and a queue of 2 s gives `503` busy; the machine was shared with other builders throughout. Not repeated.
- What this does not show: an attacker who asks for each file twice (H-2290, the unit test
  `TestR_BAS_098_AnAttackerWhoReadsEveryObjectTwiceDoesNotProtectEverything`), the bucket backend and several replicas.

### The main installation's latency per check and per conditional request

Each series is 600 credential checks, sent one after the other straight to `POST /api/v1/bastion/check` with the Bastion's token and headers,
half with the reader's credential and half anonymous, and 600 reads of npm tarballs with the reader's credential through a second replica
whose `artifact_revalidate_after` was 1 s, each of which became a conditional request answered `304`. The times are the main
installation's own (`duration_ms` of its request records), measured, in milliseconds:

| Series | Load average | Check p50 / p95 / p99 (n) | Conditional request p50 / p95 / p99 (n) |
|---|---|---|---|
| Idle, first | 26 to 32 | 0.9 / 2.2 / 4.5 (600) | 6.0 / 43.1 / 101.5 (600) |
| Idle, again | 31 to 34 | 1.6 / 5.0 / 11.3 (600) | 7.4 / 54.3 / 96.8 (600) |
| During the attack, 256 addresses | 46 | 5.5 / 15.0 / 23.9 (600) | 33.0 / 77.2 / 115.6 (600) |
| During the attack, one address | 35 | 5.2 / 13.7 / 19.9 (600) | 14.8 / 28.8 / 42.4 (600) |

The machine was never quiet (load 26 to 46 on 20 cores), so the idle series was repeated once rather than at a quiet moment. Under the attack
a check's median rose from about 1 ms to about 5 ms and a conditional request's from about 7 ms to 15 to 33 ms; the tails moved less than
the machine's own noise. The attack's own forwards of 4 MiB took 1.2 to 2.8 s at the median.

### What each client prints for a refusal

Every client against `e4 stub`, which answers the four error shapes of
[Q-BAS-337](../spec/bastion.md#q-bas-337--a-bastions-own-refusals-take-one-of-five-error-shapes-a-format-declares) exactly as R-BAS-095
specifies them (**specified, not built**): the reads with `503 busy` and `Retry-After: 2`, and with `429 rate_limited` and `Retry-After: 2`;
the writes with `403 read_only`. The stub answers what a client needs before its first content request (the registry's `/v2/`, NuGet's service
index, Galaxy's API root) and refuses the rest. Measured: the output, the exit code, the requests the stub received.

| Client, shape | `503 busy`, `Retry-After: 2` | `429 rate_limited`, `Retry-After: 2` | `403 read_only` (a write) |
|---|---|---|---|
| npm, `npm` | `npm error 503 Service Unavailable - GET …/e4pkg-001 - Too many requests are waiting; try again in a moment.` exit 1; 3 requests, retried after 10 s and 60 s (its own back-off, not `Retry-After`) | the same with `E429` and the detail; 3 requests | `npm publish`: `npm error 403 403 Forbidden - PUT …/e4-shape - This address is read-only: …` and npm's own hint about security policies; exit 1 |
| dotnet, `text` | `Retrying 'FindPackagesByIdAsync' …` five times about 1 s apart, then `error NU1301: … 503 (Service Unavailable).` exit 1; 6 requests. The body is never printed | the same with `429 (Too Many Requests)`; 6 requests | `dotnet nuget push`: `error: Response status code does not indicate success: 403 (Forbidden).` exit 1; the body is not printed |
| docker, `distribution` | `failed to resolve reference …: unexpected status from HEAD request to …/manifests/1: 503 Service Unavailable` exit 1; 2 `HEAD`s, no retry. A `HEAD` has no body, so no shape reaches docker here | `… 429 Too Many Requests` exit 1; 5 `HEAD`s within 13 ms | `docker push`: `error from registry: This address is read-only: …` exit 1 |
| podman, `distribution` | `reading manifest 1 …: received unexpected HTTP status: 503 Service Unavailable` exit 125; 4 requests, 1 s apart | `… toomanyrequests: The limit of 50 requests a second is reached. …` exit 125; 20 requests over 36 s (it waits the 2 s) | `podman push`: `denied: This address is read-only: …` exit 125 |
| APT, `problem` | `Err:1 … InRelease  TooManyRequests 503  Service Unavailable` and `W: Failed to fetch …`; **exit 0**; 4 requests over 19 s | the same with `429  Too Many Requests`; exit 0; 4 requests | no write |
| ansible-galaxy, `problem` | `ERROR! … (HTTP Code: 503, Message: Service Unavailable Code: Unknown)` exit 1; 1 request | `… (HTTP Code: 429, Message: Too Many Requests Code: Unknown)` exit 1; 7 requests over 66 s | `collection publish`: `… (HTTP Code: 403, Message: Forbidden Code: Unknown)` exit 1 |
| curl, `problem` | the problem body (with `--fail-with-body`), `curl: (22) The requested URL returned error: 503`, exit 22; 1 request, no retry | the same with 429, exit 22; 1 request | `curl -T`: the body, exit 22 |

And against the Bastion as built today (measured), the reads anonymous through a Bastion with `limits.anonymous` 1 a second and a burst of 1,
the writes with the reader's credential:

| Client | A read over the limit | A write |
|---|---|---|
| npm | retried the `429` and installed (exit 0, 11 s) | `403 … This is a read-only Bastion of https://localhost:19280; publish to https://localhost:19280/api/npm/e4/npm-local/` exit 1 |
| dotnet | retried the `429`s and restored (exit 0) | `403 (Forbidden)` exit 1 |
| docker | `error from registry: Too many requests from this address. Try again in 1 second.` exit 1 | `error from registry: This is a read-only Bastion of https://localhost:19280; publish to localhost:19280/e4/docker-local` exit 1 |
| podman | `too many requests to registry` exit 125 | `denied: This is a read-only Bastion of …` exit 125 |
| APT | retried and updated (exit 0) | no write |
| ansible-galaxy | `ERROR! Unexpected Exception, this is probably a bug: 'results'` **exit 250**, after a `429` on the version list | `(HTTP Code: 403, Message: This is a read-only Bastion of …; publish to … Code: bastion_read_only)` exit 1 |
| curl | the one request passed | the problem body naming the main installation's URL, exit 22 |

What follows for the error shapes: npm, podman's `429` and `403`, docker's blob and upload refusals and curl print the specified detail;
**dotnet never prints a body** (the `text` shape changes nothing it shows), **APT prints the reason phrase only and its `apt-get update` exits
0**, a refusal of a `HEAD` reaches docker without a body, and **ansible-galaxy does not read problem details** ("Code: Unknown") but does read
the Galaxy error list the main installation's Ansible format answers with (`Message: <detail> Code: bastion_read_only`); today's Bastion
answer to a `429` on Galaxy's version list crashes ansible-galaxy 2.17.14 (exit 250). Today's write refusals name the main installation,
which R-BAS-099 removes (E16).

### The galaxy shape against ansible-galaxy 2.17 (measured 2026-11-26)

E15 renders every refusal of a Galaxy route in the `galaxy` shape ([R-BAS-095](../spec/bastion.md#r-bas-095--writes-are-refused-by-the-bastion-itself))
and ran ansible-galaxy 2.17.14 once against it, in the journeys' client image, with no network: the stub
[galaxy-stub.py](../../hack/bastion-measure/galaxy-stub.py) serves the API root and the collection document of `e4.app` and answers the
version list with the body `writeShaped` renders, `Retry-After` 30 (the format's cap) and `Cache-Control: no-store`:

```shell
docker run --rm --network none -v "$PWD/hack/bastion-measure:/s:ro" --entrypoint sh quader-e2e-ansibleclients-core217:dev -c \
  'python3 /s/galaxy-stub.py 429 rate_limited & sleep 1;
   ansible-galaxy collection install e4.app -p /tmp/c --server http://127.0.0.1:8080/api/ansible/e4/galaxy/; echo "exit $?"'
```

| Stub | Requests | What ansible-galaxy printed | Exit |
|---|---|---|---|
| `429 rate_limited` | `GET …/galaxy/`, `GET …/v3/collections/e4/app/`, `GET …/v3/collections/e4/app/versions/?limit=100` | `Got an unexpected error when getting available versions of collection e4.app: 'results'` and `ERROR! Unexpected Exception, this is probably a bug: 'results'` | 250, after 1 s |
| `503 rate_limited` | the same three | `ERROR! Error when getting available collection versions for e4.app from cmd_arg (http://127.0.0.1:8080/api/ansible/e4/galaxy/) (HTTP Code: 503, Message: Too many requests from this address. Try again in 14 minutes. Code: rate_limited)` | 1, after 1 s |
| `503 busy` | the same three | `… (HTTP Code: 503, Message: Too many requests are waiting; try again in a moment. Code: busy)` | 1, at once |
| `429 rate_limited` on the collection document as well (the stub before it served the document) | the root, then the collection document seven times over 53 s | `ERROR! Error when getting the collection info for e4.app from cmd_arg (…) (HTTP Code: 429, Message: Too many requests from this address. Try again in 14 minutes. Code: rate_limited)` | 1, after 53 s |

The shape is read in every row (the detail and the code). The `250` is not the body's: ansible-galaxy retries 429, 502 and 520
(`RETRY_HTTP_ERROR_CODES` of `ansible/galaxy/api.py`), and for a document it caches (`_call_galaxy(…, cache=True)`, of the two here
the version list) it writes an empty entry of its response cache before the request; the retry finds that entry, valid for a day, and
reads its `results`, which the failed attempt never wrote. The collection document is not cached, so its 429 in the last row was retried
six times and ended readably. Hence [Q-BAS-451](../spec/bastion.md#q-bas-451--ansible-galaxy-answers-a-rate-limit-503-because-ansible-galaxy-does-not-survive-the-retry-of-a-429):
Ansible Galaxy answers a rate limit 503, which the client does not retry. ansible-core 2.21.6 (`quader-e2e-ansibleclients-core221`) has
the same retry set and cache code (read, not run). A `502` meets the same cache,
run once more on 2026-11-26 with the same stub, command and image (`galaxy-stub.py 502 bad_gateway`, then `503 bad_gateway`), the body
the Bastion renders for a gateway failure in the `galaxy` shape (`TestR_BAS_095_TheGalaxyShapeAnswersAGatewayFailure503` holds the
`503`'s bytes) and no `Retry-After`:

| Stub | Requests | What ansible-galaxy printed | Exit |
|---|---|---|---|
| `502 bad_gateway` | the same three | `Got an unexpected error when getting available versions of collection e4.app: 'results'` and `ERROR! Unexpected Exception, this is probably a bug: 'results'` | 250, after about 1 s |
| `503 bad_gateway` | the same three | `ERROR! Error when getting available collection versions for e4.app from cmd_arg (http://127.0.0.1:8080/api/ansible/e4/galaxy/) (HTTP Code: 503, Message: This service could not answer; try again later. Code: bad_gateway)` | 1, at once |

Hence a Galaxy route answers a gateway failure `503`, at the Bastion (`galaxyStatus` of [shape.go](../../internal/bastion/engine/shape.go))
and at the main installation (Ansible's `WriteError`), a `504` as well although the client does not retry it (2.17.14's and 2.21.6's
`RETRY_HTTP_ERROR_CODES` are 429, 502 and 520, read in the images).

### The proposal for the figures (derived; not a change of code or specification)

The two profiles, in the form of R-LIM-042: each figure holds the uses named within an hour from one address (anonymous) or for one subject
(signed in), at the measured counts and R-LIM-042's sizes, with a third of room.

| Figure | Bastion: anonymous | Holds, with a third of room | Bastion: signed-in | Holds, with a third of room |
|---|---|---|---|---|
| Req/s, burst | 50, 1,250 | one cold `npm ci` of 475 and one anonymous `dotnet restore` of 200 at once (475 + 441 = 916) | 200, 5,400 | an install of 4,000 packages at once (4,000) |
| Req/h | 20,000 | thirty `npm ci` of 475 (14,250) | 100,000 | twenty installs of 3,000 packages (60,000), or fifty restores of 300 with their challenges (1,202 each, 60,100) |
| Upstream req/h (misses) | 5,200 | four cold `npm ci` (1,900), two cold restores of 200 (802), five first pulls of 1 GB (55), five `apt-get` of 106 packages (590), ten Galaxy installs of twelve collections (510): 3,857 | 12,000 | two cold installs of 4,000 (8,000), a cold restore of 300 (601), the first pulls of twelve 1 GB images (180): 8,781 |
| Uncached MB/s, GB/h | 50, 9 | the same uses: 5 GB of images, 0.35 GB of npm, 0.6 GB of NuGet, 0.53 GB of Debian, 0.11 GB of Galaxy (6.6 GB); a first pull of 1 GB in 20 s | 125, 20 | 1.5 GB of npm, 0.45 GB of NuGet, 12 GB of images (13.9 GB); a first pull of 1 GB in 8 s |
| Cached MB/s, GB/h | 100, 30 | twenty pulls of 1 GB from the Bastion's cache (20 GB); one in 10 s | 250, 160 | a compose file of twelve 1 GB images pulled ten times from the cache (120 GB); one in 4 s |
| Parallel transfers | 80 | four `npm ci` at once (60), or ten podman pulls (60) | 340 | a restore of 200, an `npm ci` (15), five podman pulls (30) and a docker pull (3) at once (248) |
| GB/day | 220 | twenty cached pulls of 1 GB an hour for eight hours (160) | 1,300 | the compose file's 120 GB an hour for eight hours (960) |
| Refused/h | 300 | fifteen `npm ci` on an expired token, at most 15 refusals each (225, R-LIM-042) | 1,000 | as the main installation's Standard |

- **The profiles' requests an hour and the anonymous burst** are not the table's: 180,000 and 720,000 an hour and a burst of 2,500
  ([Q-LIM-60490](../spec/usage-and-limits.md#q-lim-60490--the-hour-of-a-bastion-profile-is-what-its-rate-admits-in-an-hour-and-the-anonymous-burst-is-the-flood-protections)). The other figures of the profiles
  are in [R-LIM-046](../spec/usage-and-limits.md#r-lim-046--the-bastions-profiles-and-presets).
- **The anonymous ceiling per Bastion** (R-BAS-094): 100 requests a second to the main installation with a burst of 2,000, and 36,000 an
  hour, for all anonymous callers together. The burst holds three cold anonymous `npm ci` of 475 at once (1,425, with a third 1,900); the
  hour holds 75 such cold installs, about the anonymous traffic of a busy public mirror whose content changes; and a flood of distinct
  artifacts is held to 100 misses a second, about eight times what the attack above reached with files of 4 MiB.
- **The throughput cap** (R-BAS-097): 200 MB/s for the registration, its anonymous share at the default 25 %, 50 MB/s. The anonymous share
  equals the anonymous profile's uncached rate, so one anonymous first pull of 1 GB takes 20 s, no slower than measured here (21 to 47 s),
  while a flood of distinct artifacts from any number of addresses is held to 50 MB/s, about what the attack reached on this machine and
  180 GB an hour; the hourly volumes stay unlimited by default. *Taken by E10 (2026-11-26) as the default,
  [Q-BAS-455](../spec/bastion.md#q-bas-455--the-throughput-is-200-mbs-by-default-a-quarter-for-anonymous-callers).*
- **What "served twice" must protect** (R-BAS-098): the working set the attack evicted was 475 entries served twice before it; R-BAS-098's
  80 % for protected entries keeps such a set as long as it is below 1.4 GiB of a 1.75 GiB artifact area, and the churn then cycles
  through the remaining fifth.

Where the specification's derived numbers stand after this measurement:

- [R-BAS-092](../spec/bastion.md#r-bas-092--the-built-in-figures-hold-one-normal-command-of-every-client)'s table: `docker pull` of 40
  layers 48 requests, confirmed (48 with a credential and its login, 43 anonymous); `podman pull` of 40 layers 44, confirmed (44 anonymous,
  47 with a credential), and its "at once" `[not verified]` is 6, measured; `dotnet restore` "about F + N × (F + 1)", confirmed
  (401 for one feed and 200 packages) for an anonymous restore, **refuted for one with a credential**: the Bastion sees twice that, every
  request first without it; `ansible-galaxy` "about 4 C", confirmed (17 for four collections); `apt-get` "10 to 15, then N" not reproduced
  with a suite of one index (2, then 6).
- R-BAS-092's "the 17th waits 2 s and is answered `503 busy`": **confirmed, and met by one normal command**: a single anonymous
  restore of 200 packages got 31 to 40 such answers.
- [R-BAS-094](../spec/bastion.md#r-bas-094--what-an-anonymous-request-may-cause-at-the-main-installation)'s planner derivation (16 slots,
  about 1,600 requests a second at 10 ms an answer): plausible for answers of a few kilobytes (an anonymous `npm ci` made 475 forwards in
  1.1 s through 15 connections), **refuted as a bound for artifacts**: with files of 4 MiB the 16 slots carried 8.5 to 12.4 a second, and
  the bytes, 34 to 52 MB/s, are the bound.
- [R-LIM-041](../spec/usage-and-limits.md#r-lim-041--what-one-act-of-a-client-costs-in-transfers-and-how-a-person-reads-the-figure)'s
  transfers at once, through a Bastion: npm 15, docker 3, podman 6, a restore 200, confirmed.
- A churn of distinct artifacts evicts the working set and crosses the transfer network: confirmed; what is left of it is
  [H-2290](../security/bastion.md#h-2290--the-protected-markers-are-neither-signed-nor-hard-to-earn).

What was not measured: `freshclam` (above); a Bastion of two replicas or with Valkey; the bucket backend; the handover's direct read from the
object store (every fill here came from the main installation); a real suite of Debian and real npm, NuGet and Galaxy content in size (the
bytes of those are derived); clients behind distinct addresses (every container reached the Bastion from one); the kubelet and containerd
(`crictl`); pnpm and Yarn; latency at a quiet moment (the machine had none that afternoon).

## The busiest second and the requests in flight of one address (measured 2026-12-04)

Position #102, run once; it is not a test. It answers what [Q-BAS-315](../spec/bastion.md#q-bas-315--the-edge-defaults-hold-the-fastest-normal-command-1000-requests-a-second-and-256-in-flight)
set the edge's defaults without: the busiest second of an `npm ci` and the requests in flight of a large `dotnet restore`
([H-2276](../spec/bastion.md#h-2276--a-dotnet-restore-of-more-than-1000-packages-from-one-address-meets-the-edges-defaults)).

**The set-up** is the one above ([hack/bastion-measure](../../hack/bastion-measure/README.md)) on commit `d20f7872f`, the worktree's
instance 2 of the UI profile, the load average 10 to 23: one Bastion replica, the volume backend, no Valkey, restarted empty before each cold
run; npm 11.21.1 and the .NET SDK 10.0.403 in the journeys' images, every container from one address. The packages are bytes (a tarball of
245 bytes, a `.nupkg` of about 470), so the rates are the clients' upper bound; content of R-LIM-042's sizes is slower. `e4 seed -nuget N`
writes a project of N package references; `e4 tally` counts from the Bastion's request records the **busiest second** (the most requests
that started within any one second: what HAProxy Ingress's `limit-rps` counts, R-BAS-038) and **in flight** (the most in progress at
once: what `limit-connections` counts). "Lifted" runs had the registration's budgets and the main installation in audit, the anonymous
ceiling raised and `127.0.0.1/32` in `limits.flood.exemptNetworks`, so that only the client's behaviour shows; the other runs had the
preset Internet and the main installation's defaults. Each cell is measured.

| Command, anonymous unless named | Figures | Run | Requests at the Bastion | Busiest second | In flight | Wall s | Result |
|---|---|---|---|---|---|---|---|
| `npm ci`, 475 packages | defaults | cold / warm | 475 / 475 | 128 / 475 | 15 / 8 | 6.9 / 0.62 | passes |
| `npm ci`, 475, the reader's token | defaults | cold / warm | 475 / 475 | 475 / 475 | 15 / 7 | 0.97 / 0.63 | passes |
| two `npm ci` of 475 at once | defaults | warm | 950 | 950 | 10 | 0.86 | passes |
| `dotnet restore`, 200 packages | lifted | cold / warm | 401 / 401 | 401 / 401 | 200 / 81 | 0.8 / 0.2 | passes |
| `dotnet restore`, 500 packages | lifted | cold / warm | 1,001 / 1,001 | 1,001 / 1,001 | 500 / 175 | 1.7 / 0.9 | passes |
| `dotnet restore`, 1,000 packages | lifted | cold / warm | 2,207 (206 `503` busy, sent again) / 2,001 | 977 / 2,001 | 1,000 / 194 | 10.2 / 0.85 | passes |
| `dotnet restore`, 500 packages | defaults | cold | 2,301: 1,125 `429`, 155 `503` | 999 | 500 | 14.7 | **fails**: 565 refused by the rate, 560 by the misses a minute |
| `dotnet restore`, 1,000 packages | defaults | cold | 4,001 and more: 3,001 `429` | 1,856 | 806 | 3.8 | **fails**, and the address is blocked |

Against the defaults (`edgeLimit` 1,000 a second and 256 in flight; the preset Internet's anonymous 50 a second with a burst of 1,000 and
1,000 misses a minute):

- **`npm ci` holds.** 15 in flight of 256; its busiest second 475 of 1,000, about twice the room, and two at once 950, 5 % of room. Three
  at once would be about 1,425 (derived).
- **A `dotnet restore` does not hold above about 256 packages.** It asks for every package's version list at once, so on a cold Bastion
  its requests in flight are its package references: 200, 500 and 1,000 measured. From 257 packages one restore passes
  `edgeLimit.connections`; from about 500 a warm one passes `edgeLimit.requestsPerSecond` (2N + 1 requests within a second).
- **The flood figures meet it first for anonymous callers**: a restore of 500 is 1,001 requests and 1,001 misses, one above the burst
  and the minute's misses; NuGet sends each refused request again at once, so a few refusals become hundreds, and the restore fails. The
  restore of 200 of [the run above](#one-command-through-a-cold-and-a-warm-bastion) passes.

**Recommendation**, applied the same day by #102b (R-BAS-092): `edgeLimit.connections` 1,024, one replica's
`server.max_in_flight`, which holds a cold restore of 1,000 packages; `edgeLimit.requestsPerSecond` 2,500, a warm restore of 1,000 (2,001)
with a quarter of room and three `npm ci` at once; and the preset Internet's anonymous burst and misses a minute 2,500, a cold anonymous
restore of 1,000. With a credential the restore is twice as many requests, each first without it:
[measured on 2027-01-01](#a-signed-in-restore-of-1000-packages-measured-2027-01-01), and the edge's default follows it: 5,000.

Not measured: real content in size; a restore over several feeds; HAProxy itself (the edge's counts are read from the Bastion's records,
which count what R-BAS-038 says HAProxy counts); TCP connections (a sampler of `netstat` saw none of the forwarded container connections on
this machine, so in flight counts requests, which HAProxy counts too).

## A healthy Bastion at the main installation (measured 2027-01-01)

What the main installation sees of a Bastion that works as it should: through a cold cache, a rollout, a large CI run, clients with a
mistake in their configuration, and downloads that are broken off. It is a measurement, run once, and no test. Its last part is a table of
thresholds that stand at least twice above what was measured.

**The set-up** is [healthy.sh](../../hack/bastion-measure/README.md#a-healthy-bastion-at-the-main-installation) on commit `cb7e79876a`: a
kind cluster of its own on the workstation named [above](#what-a-clients-command-costs-through-a-bastion-measured-2026-11-26), Docker
with 15.8 GiB, Kubernetes 1.37.0. The main installation runs there with two Bastions of two replicas each: one on the volume backend
without a Valkey, one on the bucket backend with a Valkey. Both registrations carry the built-in figures (anonymous ceiling 100 requests
a second, burst 2,000, 36,000 an hour; 64 slots; 200 MB/s), and the Bastions the chart's default periods.

- The image was built from the commit on top of a released image: its web interface is a placeholder, and its scanner binary is the
  release's. No run uses either.
- The clients are npm 11.21.1 on Node 26.13.0, the .NET SDK 10.0.403 and Docker 29.9.3, each client in a pod with an address of its own.
- The content is generated: 475 npm packages of about 1 KiB, 1,000 NuGet packages of about 470 bytes, an image of 40 layers of 1 to 2 KiB,
  and one of eight layers of 128 MiB.
- A forward is counted from the main installation's request records, a check and the body bytes from its counters every ten seconds.

**The runs:**

| Run | Bastion | What | Recorded | Host load average, highest | Docker memory free, least |
|---|---|---|---|---|---|
| 1 | volume; bucket | ten `npm ci` at once on an empty cache, half of them signed in; then once more, warm | 10 min; 10 min | 13; 12 | 8.6; 7.1 GiB |
| 2 | volume; bucket | the same load without a pause; a restart of the Bastion, one of the main installation's `packages`, three replicas and back to two | 27 min; 27 min | 56; 23 | 6.6; 6.6 GiB |
| 3 | volume | twenty `npm ci` in a loop, half of them signed in, and one `docker pull` of the 40 layers in a loop | 67 min | 27 | 5.3 GiB |
| 4, configurations with a mistake | bucket | twenty `npm ci` with a repository name that does not exist, ten with a revoked token, five `dotnet restore` of 50 packages with a second source that is empty | 18 min | 123 | 3.7 GiB |
| 5 | volume, through the main installation's edge | 64 `curl` of the 128 MiB layers, each cut after 1 MiB; then the same to the end | 7 min; 7 min | 72; 86 | 7.2; 7.7 GiB |

Nothing else of the project ran on the machine during runs 1 to 3; it had light other use, and one foreign compilation fell into run 2
on the volume. During runs 4 and 5 others compiled on it, so their times mean nothing; their counts of requests and bytes do. Run 4 was
repeated, because the second source was not readable in the first try; where the first try's value is higher, it is named.

**What was measured**, the highest value of each run:

| # | Measure | 1 volume | 1 bucket | 2 volume | 2 bucket | 3 | 4 | 5 cut | 5 whole |
|---|---|---|---|---|---|---|---|---|---|
| 1 | anonymous forwards in 5 min | 156 | 168 | 1,053 | 1,144 | 648 | 1,062 | 1,398 | 1 |
|   | the same in an hour | 156 | 168 | 1,143 | 1,232 | 2,343 | 2,784 | 1,398 | 1 |
| 2 | checks in 5 min; in an hour | 0; 0 | 0; 0 | 6; 9 | 6; 20 | 10; 37 | 31; 55 | 0; 0 | 3; 3 |
|   | 1 and 2 together, of what the ceiling allows in 5 min; in an hour | 0.5 %; 0.4 % | 0.5 %; 0.5 % | 3.3 %; 3.2 % | 3.6 %; 3.5 % | 2.0 %; 6.6 % | 3.4 %; 7.9 % | 4.4 %; 3.9 % | 0 %; 0 % |
| 3 | body bytes in 10 min | 116 kB | 117 kB | 512 kB | 0 | 184 kB | 98 kB | 18.5 GB | 312 kB |
| 4 | requests in flight, mean over 5 min; highest second | 0.01; 12 | 0; 10 | 0.4; 30 | 0.2; 50 | 0; 17 | 0.1; 14 | 4.1; 31 | 0; 4 |
| 5 | checks answered "invalid" in 10 min | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| 6 | names not distributed in 10 min | 0 | 0 | 0 | 0 | 0 | 1 | 0 | 0 |
| 7 | forwards refused for their credential in 10 min | 0 | 0 | 0 | 0 | 0 | 187 (238 in the first try) | 0 | 0 |
| 8 | forwards from an address not listed | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| 9 | requests the main installation refused as a Bastion's, any reason | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| 10 | bytes sent that the Bastion did not read, for each broken-off download | | | | | | | at most 4.9 MB | |
| 11 | the Bastion's usage report against the main installation's count | 0 % | 0 % | 0 % | no bytes | −90 % | −16 % | −72 % | −100 % |

- **Measure 1 leaves out the forwards refused for their credential** (measure 7): the main installation's record calls their caller
  anonymous, though they carried one.
- **Measure 2 counts every check**, whoever it was for; no counter tells them apart.
- **Measure 5 is read from the length of the main installation's answer**, which for an invalid credential names nothing but that. The
  audit log cannot show it: `token.rejected` is written at most once for a token in an hour, and not at all for a deleted one.
  It did not occur: a dead token showed in the answers to forwards instead (measure 7).
- **Measure 7 comes in bursts.** A Bastion keeps the answer "invalid" for five minutes. When it ends, the client's requests in flight all
  go through until the first is answered, 7 to 13 for each token. So the value grows with the number of clients that hold a dead token:
  about 24 in 10 minutes for each (derived from ten).
- **Measure 10:** 2,700 broken-off downloads reached the main installation. It sent 18.5 GB, and the Bastion passed 5.2 GB on and read at
  most 6.6 GB. The rest lay in the buffers of the edge and of the connections. Another edge may buffer more.
- **The whole downloads of run 5 came from the Bastion's cache**, which the first half had filled; the 312 kB are answers of the token
  service.
- **Measure 11 is explained by what a report counts** ([R-BAS-096](../spec/bastion.md#r-bas-096--limits-at-a-bastion)). A report names
  the bytes the Bastion wrote to a caller, for a repository. It leaves out the answers of the token service (all of the difference in run
  3, 759 kB of 843 kB, and in the second half of run 5), the body of a `401` (all of it in run 4), and bytes the Bastion never read or
  that only its cache received (run 5). Where no such request occurs, the two counts are equal to the byte. Since
  [Q-BAS-182330](../spec/bastion.md#q-bas-182330--the-caller-that-leads-a-fill-pays-every-byte-it-reads-and-none-starts-for-a-caller-whose-byte-figure-is-used-up),
  decided after these runs, a report names the bytes a fill read, also those that only the cache received.
- **The figures for callers refused many of the clients' commands**, since a loop asks for more than one person does: in run 3 by the
  requests of an hour (below), in run 5 by the requests an hour to the main installation (24,041 of 50,081 cut downloads). The main
  installation therefore saw the most that these clients can cause within the built-in figures.

### A signed-in restore of 1,000 packages (measured 2027-01-01)

On the same stack, through the volume Bastion behind its edge, right after run 3 with the machine quiet. NuGet sends each request first
without its credential and once more with it after the `401`.

| `dotnet restore`, 1,000 packages, signed in | Requests at the Bastion | Busiest second | In flight | Wall s | Result |
|---|---|---|---|---|---|
| cold, two replicas of the edge | 4,002 | 3,048 | 846 | 4.2 | passes |
| warm, 60 s later | 4,002 | 3,282 | 273 | 3.0 | passes |
| cold, one replica of the edge, host load 20 | 4,021 | 2,009 | 317 | 15.1 | passes |
| warm, one replica of the edge, host load 18 | 4,002 | 1,677 | 676 | 7.1 | passes |
| warm, 14 s after a cold one ended, two replicas | 6,334: 3,002 `429` | 3,234 | 11 | 13.3 | **fails**, and the address is blocked for 15 minutes |

The half without the credential took the address's anonymous burst of 2,500 in these runs. It counts in the class `challenge` now, which
holds 4,000 and fills at 200 a second
([Q-BAS-167140](../spec/bastion.md#q-bas-167140--a-request-the-bastion-answers-with-its-own-challenge-counts-in-a-class-of-its-own-and-in-no-budget)); a run with that class is not measured.

The busiest second lies above 2,500 a second, the edge's default of that day. Two replicas of the edge share the requests and count them
apart, so it passed; a single replica counts all of them, and its two runs here had a loaded host. The default is 5,000 since
([Q-BAS-151200](../spec/bastion.md#q-bas-151200--the-edges-default-holds-a-signed-in-restore-of-1000-packages-5000-requests-a-second)):
the whole restore, 4,002, with a quarter of room. A single replica on a quiet machine was not measured, at either figure.

### A loop of builds at an hourly request figure (measured 2027-01-01)

Run 3 had the two profiles at 20,000 and 100,000 requests an hour. Such a figure lies below what the rate admits, and once it is used up
hardly a build passes ([R-BAS-096](../spec/bastion.md#r-bas-096--limits-at-a-bastion)):

- *One address, anonymous, 20,000 requests an hour:* each of five clients that had not run before passed 37 `npm ci` of 475 packages in
  its first 6 min. In the remaining 59 min it passed none of 49. One `npm ci` every 86 s would fit the hour (derived).
- *One service account, 100,000 requests an hour,* shared by ten `npm ci` loops and every second `docker pull`: 56 `npm ci` passed in the
  first 5 min and 28 in the following hour, 482 failed. The `docker pull` loop passed 416 times in 18 min and then never again.
- *What the client sees:* npm prints `E429` and `The request limit of 20000 requests per hour is used up. Try again in 1 second.` The
  second is right for one request. A command of 475 requests does not fit into what the sliding hour gives back: about 5.6 requests a
  second, and npm gives up after 71 s. What the failed command did get is counted, so the next one finds the hour just as full
  (derived).

The two profiles hold 180,000 and 720,000, what their rates of 50 and 200 a second admit in an hour, so the rate is the bound
([Q-LIM-60490](../spec/usage-and-limits.md#q-lim-60490--the-hour-of-a-bastion-profile-is-what-its-rate-admits-in-an-hour-and-the-anonymous-burst-is-the-flood-protections)).
An hourly figure an administrator lowers below that acts as measured here. A loop of builds at these figures is shown with the budget's
settable clock and the limiter in memory (`TestR_LIM_046_ALoopOfBuildsWithinTheRatePassesAtTheBuiltInFigures`), and for the window a Valkey
counts in by `TestR_ARCH_034_AWindowAdmitsALoopOfCommandsItsBurstLeavesRoomFor`; neither is measured with clients.

**What was not measured:** checks for each kind of caller; an edge that writes a whole answer to disk before it sends it; real content in
size; a Bastion of more than three replicas; a rollout of both installations at once; a run longer than 67 minutes; a broken-off download
straight from the object store.

### The thresholds

**P** is the highest value of the runs, *measured*. **D** is the design's figure, *derived* from a registration's figures. Where P is not
above D, the threshold is the larger of D and twice P, rounded up; no P lies above its D, so no measure is left out.

| Measure | P, measured | D, derived | Threshold |
|---|---|---|---|
| anonymous forwards and checks (1 and 2) in 5 min | 1,398 | twice (rate × 300 + burst), and 1,000: 65,000 | twice (rate × 300 + burst), and 1,000 |
| the same in an hour | 2,839 | twice the hour's figure, and 1,000: 73,000 | twice the hour's figure, and 1,000 |
| body bytes (3 and 10) in 10 min | 18.5 GB | twice the throughput × 600, and 1 GiB for each slot: 309 GB | twice the throughput × 600, and 1 GiB for each slot |
| requests in flight (4), mean over 5 min | 4.1 | twice the slots, and 32: 160 | twice the slots, and 32 |
| checks answered "invalid" (5) in 10 min | 0 | more than 60 about a credential the installation does not know, and more than half of all checks | the same |
| names not distributed (6) in 10 min | 1 | more than 300 | more than 300 |
| forwards refused for their credential (7) in 10 min | 238 | more than 300 | more than 500 |

The last threshold holds for the ten clients with a dead token that were measured. Each further one adds about 24 in 10 minutes, so about
twenty reach it (derived).

## The Bastion's binary (measured 2026-12-06)

[cmd/quader-bastion](../../cmd/quader-bastion/main.go) loads the Bastion's tree (`config.LoadBastion`) and runs `server.Run`; nothing
else. A measurement, taken once and not a test (linux/amd64, `CGO_ENABLED=0 -trimpath -ldflags '-s -w'`, Go 1.27.4,
`go list -deps` and `go version -m`):

| | `quader` (the product) | `quader-bastion` |
|---|---|---|
| binary, with a release's UI bundles (the plan's measurement at `4f27f6072`) | 117.1 MB | 44.1 MB |
| binary, without UI bundles (at `2f2bf9f7c` with W99-A) | 106.2 MB | 41.4 MB |
| packages (this module / third-party / standard library) | 1,181 (265 / 662 / 254) | 687 (56 / 392 / 239) |
| modules in the build information (what an image scanner reads) | 124 | 65 |
| commands | `serve` (every role), `migrate`, `backup`, `admin`, `version` | none: it serves |

## The Bastion's image (measured 2026-12-07)

The image `guidedtraffic/quader-bastion` is the [Containerfile](../../Containerfile)'s target `bastion`: the distroless base of
`RUNTIME_BASE_IMAGE` and `/usr/local/bin/quader-bastion`, `USER 65532:65532`, ports 8443 and 8081, the binary as the entrypoint with no
arguments. `make image-bastion` builds it locally, the job `image` of both workflows for the kind legs, `build.yml` for a release (pushed,
attested, tagged, SBOM'd and scanned as the product's image, its digest into the chart `quader-bastion`). With it W99-B deleted
`quader serve --role bastion`, `internal/app/bastion.go` and the reverse rule's held edge, so the product's binary no longer links the
Bastion's server or its web interface. A measurement, taken once and not a test:

| | before W99-B (`a34211bc9`) | after W99-B |
|---|---|---|
| image the Bastion runs, linux/arm64, `make image`/`make image-bastion` with the web build | `guidedtraffic/quader`, 111.8 MB | `guidedtraffic/quader-bastion`, 43.6 MB |
| the product's image, the same build | 111.8 MB | 107.9 MB |
| the product's binary in its image, linux/arm64 | 109.4 MB | 105.5 MB |
| the product's binary, linux/amd64, `-s -w`, no UI bundles | 107.1 MB, 1,189 packages (273 of this module) | 105.2 MB, 1,169 packages (254 of this module) |
| `quader-bastion`, linux/amd64, `-s -w`, no UI bundles | 41.5 MB, 65 modules | unchanged |

The product's modules stay 124: the Bastion's tree brings no third-party module the product lacks. The image was started once with a
configuration of the volume backend and an unreachable main installation: `--version` printed the version line, `/healthz` and `/readyz`
answered 200, the client listener answered, and `quader_bastion_main_reachable` was 0.

## The split of the platform packages (measured 2026-12-10)

W99-S split the four platform packages the Bastion shares, each in the direction with fewer callers, so that it links their narrow
halves only:

| From | Moved to | What moved | What the Bastion no longer links |
|---|---|---|---|
| `internal/cluster` | [internal/cluster/kv](../../internal/cluster/kv) | the Valkey client, `valkey*.go` and `limiter*.go`; the change log and the signals reach their channels through the typed methods of [valkey_bus.go](../../internal/cluster/kv/valkey_bus.go) | the change log, the leases, the replica registry, the PostgreSQL store (`internal/meta`, `meta/postgres`, `meta/postgres/q`, `backup/tables`), `formats/catalog` |
| `internal/httpserver` | [internal/httpserver/caller](../../internal/httpserver/caller) | `Principal` and its context (`PrincipalFrom`, `WithPrincipal`, `WithPrincipalNote`, `WithBastion`, `BastionFrom`), `SourceFrom`, `SessionAuthenticated`, `ContentWriterFor`; stage 6 is `caller.Stage(authenticate)`, which the chain runs as `Chain.Authenticate` and which answers through `httpserver.RefuseCredential` and `MarkAuthenticated` | `internal/audit`, `auth/scope`, `ci/claims`, `ci/reason` |
| `internal/blob` | [internal/blob/object](../../internal/blob/object) | the object-store port, `objects.go`, whose types `ObjectStore` and `ObjectInfo` are `object.Store` and `object.Info` there (its values and error kinds keep their names) | `internal/blob` (the blob store) |
| `internal/blob/s3` | [internal/blob/s3/s3target](../../internal/blob/s3/s3target) | the backup target and the restore's blob sink (`target*.go`, `blobsink*.go`), over exported fields and helpers of `s3.Client` | `backup/target`, `backup/format` with `filippo.io/age` |

The split is the output of a tool, [hack/w99-movedecl](../../hack/w99-movedecl/main.go) (`go/packages` and `astutil`, under the
repository's `go.mod`, checked by `make lint`, tested on fixtures in `testdata/`). It moves the files and declarations, qualifies every
use under every build configuration the repository uses (a moved name that would stutter in its new package takes a shorter one), fixes the imports, rewrites the mentions of moved names in comments, and
prints what it cannot rewrite as "needs a hand edit"; a second run changes nothing. `-paths` rewrites the Markdown pages' links to
the moved files and their mentions of moved names (not under `docs/projektplan`). On a branch that predates the split, run
`go run ./hack/w99-movedecl -all` after rebasing onto it: it qualifies the uses the branch added, gives the old names of those two types the new ones, and names what it cannot (an embedded field the branch added keeps the old name, which the compiler finds). What the tool
did not write are the hand edits it named: the stage-6 change, the exports of the backup half, the typed Pub/Sub of the change log
and the signals, the test helpers copied to both sides, and the archtest's lists.

A measurement, taken once and not a test, against `19120a9f4`, its parent (linux/amd64, `CGO_ENABLED=0 -trimpath -ldflags
'-s -w'`, no UI bundles, Go 1.27.4, `go list -deps` and `go version -m`):

| | before (`19120a9f4`) | after W99-S |
|---|---|---|
| `quader-bastion` | 41.5 MB (41,480,352 B) | 40.2 MB (40,226,976 B) |
| its packages (this module / third-party / standard library) | 687 (56 / 392 / 239) | 615 (45 / 333 / 237) |
| its modules in the build information | 65 | 55 |
| `quader` (the product) | 105.8 MB, 1,168 packages (253 of this module), 124 modules | 105.8 MB, 1,172 packages (257 of this module), 124 modules |

The modules the Bastion lost: `jackc/pgx/v5`, `jackc/puddle/v2`, `jackc/pgpassfile`, `jackc/pgservicefile` (PostgreSQL's driver),
`filippo.io/age` and `filippo.io/hpke` (the backups' encryption), `klauspost/compress`, `santhosh-tekuri/jsonschema/v6`,
`golang.org/x/crypto` and `golang.org/x/sync`. The plan's estimate with a release's UI bundles (about 43.3 MB, 57 modules) was not
measured again: the bundles add the same bytes before and after, and the module count is the one above.

## How the role is wired (package 4c)

[server.go](../../internal/bastion/server/server.go) builds every component from the role's configuration when `server.New` runs, so that a defect
stops startup before a port is bound, and runs their loops in `Start`:

| Component | Built from | Run by the server | Notes |
|---|---|---|---|
| shared state, guard | `valkey.*`, `bastion.replicas`, the limits ([shared.go](../../internal/bastion/server/shared.go)) | the guard's gauge loop; the Valkey client is closed at the end | local form for `valkey.mode: none` |
| cache | `bastion.cache.*`, the signing key | `RunSweeper` with the shared state as its lease source | the first `Check` gates readiness; `volume` or `bucket`; the key is required with both |
| client, budget | `bastion.main.*` | — | `mainclient.New` with a `SlotBudget`; TLS only, `ca_file` read again without a restart |
| link | the client, `bastion.feed.*`, `bastion.answers.*` | `Link.Run` | `Link.Guard(client)` is what the engine gets as `Main` |
| token reloader | `bastion.main.token_file` | `Reloader.Run` | tells the link to handshake again when the token changes |
| download buffer | `bastion.audit.*`, the client, the cache's backend as its spool, the fetch lock as its claim | `Reporter.Run` and `Drain` | follows `recordDownloads` through `Link.Watch` |
| engine | all of the above | `Engine.Start` (the janitor) and `Drain` | the handler of the client listener |

**Readiness** (R-BAS-043): the start-up check, the TLS material, and `cache` (the engine's `Ready`, which is `Cache.Ready`: the first check of the backend, then
always ready). The main installation gates nothing.

**Drain order** (R-ARCH-024, R-BAS-043): readiness off; the drain delay (the client listener still serves); the client listener shuts down by the
deadline; the sweeper and the buffer's flush loop stop; `Engine.Drain` (the janitor, the background refreshes); `Downloads.Drain` (sent with the goodbye, or spooled to the
cache backend); the link and the reloader stop; the ops listener closes last.

**The request log of a quiet refusal**: the client listener's chain puts a slot into the request context before the request log
([`requestLog`](../../internal/bastion/server/server.go)); the engine sets it when a verdict is `Quiet`; the logger the request log writes through skips the
record. The request is still counted in the metrics and in `quader_bastion_refused_total`; the guard logs one line per block (R-BAS-037).

**Seams that are gone.** Each was written twice, in the packages built in parallel, and one stayed:

| Was | Stayed | Gone |
|---|---|---|
| a link interface in the engine (`engine.Link`: `Run`, `Reachable`, `AnonymousAccess`, `HistoryStart`, `Failed`) | `link.Link`: `State()`, `AnswerState`, `Watch`, `SetSink` | `engine.Link`; `Failed(err)` is `Link.Guard`, which marks the link unreachable for a refused token or a mismatch only |
| the budget (`engine.NewBudget`, `BudgetSlots`) | `mainclient.SlotBudget` | the engine's budget |
| the cache sweep of the engine | `Cache.RunSweeper` (R-BAS-031) | `engine.sweepLoop`, `engine.sweep` |
| the fill, verification, entry signing and access marker of the engine over `cache.Backend` | `Cache.NewFill`, `Fill.Commit`, `StoreEntry`, `LookupEntry`, `Open`, `Touch` | the engine's own SHA-256 loop, signer calls and `touch` map |
| the signing of answer and negative records in the engine | the Valkey `AnswerStore` signs and verifies | `Deps.Signer` |
| loops started by the engine (the link, the download buffer, its adoption) | the server starts them | the engine's `goRun` of those |
| the stubs and the placeholder (`mainclient.Stub`, `downloads.Stub`, `cache.Stub`, the placeholder engine, `Deps.Stubbed`) | real components only | all of them |

`engine.Deps` is `Config`, `Log`, `Metrics`, `Replica`, `Release`, `Now`, `Main`, `Link`, `Cache`, `Shared`, `Guard` and `Downloads`. `server.Options.Deps` lets a
test replace one of them after the server built it (the tests of the server replace the cache with one whose storage a `cache.Fault` switches off).

**Doubles of the engine's tests.** [support_test.go](../../internal/bastion/engine/support_test.go) runs the engine over the real `link.Link` and a real
`cache.Cache` on a temporary volume, and a small double of `mainclient.Client` (`fakeMain`) that records every request and answers from a `site`; the
`site` is also an `http.Handler`, so the slot test runs it behind `maintest` and the real client. Where `maintest` cannot show a case (a response
whose body the test controls byte by byte, a request count per kind), `fakeMain` does.

## The cache backends (package 5)

Specification: R-BAS-030 to R-BAS-032 and R-BAS-089, decisions Q-BAS-87 to Q-BAS-90, Q-BAS-301 to Q-BAS-305 and Q-BAS-60700, gaps H-452, H-453,
H-2270, H-2271 and H-2290. The consumers (engine, download buffer) hold
a `*cache.Cache` from `cache.New(ctx, cfg.Cache, signer, cache.Options{…})`; the audit spool and the raw operations are on
`Cache.Backend()`.

**One implementation, two stores.** `backend` (core.go) implements `cache.Backend` over a `store` of seven primitives: put a file, put
bytes, get a range, stat, list, remove, touch. `volumeStore` keeps the layout in `bastion.cache.volume.dir` and spools to `<dir>/tmp`
on the same filesystem, so a fill is committed by a `rename`; stale spool files (older than an hour) are removed at start.
`bucketStore` keeps it below `bastion.cache.bucket.prefix` through `internal/blob/s3` (the cache's only import beyond the platform
list), spools to `<tmp>/quader-bastion-cache` in the pod, and uses nothing but PutObject, GetObject, HeadObject, ListObjectsV2 and
DeleteObject, with no versioning and no conditional write. The S3 client is the main installation's, reached through the plain-typed
methods of [plain.go](../../internal/blob/s3/plain.go) ([Q-BAS-89](../spec/bastion.md#q-bas-89--the-bucket-backend-reaches-s3-through-a-plain-adapter-and-fails-fast));
`config.BastionCacheBucket.StorageS3()` maps the Bastion's keys onto it: `https` only, the trust bundle `ca_file`, credentials
`static` (the files of `secrets.cacheBucket`, re-read when they change), `webIdentity` or `default`, three attempts and 2 s of backoff.
Only the `static` source is exercised by the tests; the other two are the client's own, covered by its tests.

**What was added to the contract.** `cache.Backend` has the committed methods and one convention: `cache.WithArea(ctx, cache.EntryDocument)`
selects the area of the bytes (`sha256/` for artifacts, `documents/` for shared documents) on `PutObject`, `GetObject`, `HeadObject`
and `DeleteObject`; the default is the artifact area, and the wrong area is a miss ([Q-BAS-87](../spec/bastion.md#q-bas-87--the-bytes-of-documents-have-a-tree-of-their-own)).
`ObjectInfo.LastAccess` is the object's own time (a head does not read the marker). New errors: `ErrMismatch`, `ErrCorrupt`,
`ErrTooLarge`, `ErrSpoolFull`, `ErrInvalid`, `ErrNoRoom`. Beyond the interface, `cache.Cache` ([Q-BAS-90](../spec/bastion.md#q-bas-90--the-cache-package-offers-a-fill-a-verified-read-and-the-first-readiness-gate-beyond-backend)):

| Call | What it does |
|---|---|
| `Ready(ctx)` | checks the backend (write, read, delete a probe) until one check succeeds, then answers nil without a request: the gate of the first readiness only |
| `NewFill(kind, size)` → `Fill` | spools a response while it is streamed (`Write`, running `SHA256`, `Size`); `size` is the announced length (`-1` for none), taken from the spool's room before the first byte: without room `NewFill` answers `ErrSpoolFull`, counted once, and the engine passes the answer through; one that would take the area over its high mark asks for a sweep at once; `Commit(ctx, sha)` verifies, admits the bytes against the area's room, commits under the address and removes the spool, `Abort()` discards; refuses a size or bytes past `max_object_bytes` (artifact) or `documents_max_bytes` (document) with `ErrTooLarge`, a write beyond the announced size without room with `ErrSpoolFull` (the fill gives its room back at once and cannot be committed), and a commit that would take its area past its limit with `ErrNoRoom` (R-BAS-089: counted, a sweep asked for; a kept fill still answers from its file, so the engine serves the caller and keeps nothing) |
| `StoreEntry(ctx, cacheKey, entry)` | signs (HMAC over every field and the cache key) and stores; write the entry after `Commit` |
| `LookupEntry(ctx, cacheKey)` | `ErrNotFound` is a miss: no entry, a failed signature (entry deleted, `evictions{stale}`), bytes gone (entry deleted, `evictions{missing}`), a size that differs from the entry's (counted corrupt, object deleted); any other error is the backend's: serve a miss |
| `Open(ctx, cacheKey, entry)` | full read through the verifying reader; the last 64 KiB are released only after the SHA-256 and size matched; a mismatch returns `ErrCorrupt` from `Read`, deletes the object and the entry of the key, counts `quader_bastion_cache_corrupt_total`; a body longer than the entry is refused at once |
| `OpenRange(ctx, cacheKey, entry, off, n)` | a verified range (the xorbs' read): no byte of a segment leaves before its SHA-256 matched, or with a cache key before the stored format authenticated it. A refusal is `ErrCorrupt`, from `OpenRange` for the first segment and from `Read` for a later one, and deletes the object and the entry |
| `Fill.ForRanges()` | before the first `Write` of a fill whose bytes will be read by ranges: takes the segments' digests beside the SHA-256. The engine calls it for a xorb's fill |
| `Touch(ctx, entry)` | the access marker, at most once per `access_resolution` per replica and content address; best effort. Called for a serve from the cache only, never by a fill: the marker is also the protection of R-BAS-098 (Q-BAS-460). A commit forgets the throttle of its address (`forgetTouch`, Q-BAS-464) |
| `SweepOnce(ctx, src)`, `RunSweeper(ctx, src)` | the sweep of R-BAS-031 and its loop: the loop lists at start, then sweeps on its timer and whenever a fill asks (`sweeps{trigger}`); a sweep sets the running estimate from its listings, publishes `cache_bytes`, counts `evictions{size}`; `src` is a `LeaseSource` (`shared.State` is one), which offers the sweep lease only while the replicas share state, so the cache does not import `shared` |

**The segments of a ranged read** ([segments.go](../../internal/bastion/cache/segments.go), R-BAS-032, [Q-BAS-60700](../spec/bastion.md#q-bas-60700--a-ranged-read-of-a-kept-object-is-checked-against-segment-digests-taken-from-one-verified-read)). `segmentStore` holds, per area
and content address, the SHA-256 of each 256 KiB of an object, at most 16 MiB of digests per replica. They describe the content address, so
a refill, an eviction or a replaced object changes nothing about them.

```mermaid
flowchart LR
  R[OpenRange] --> K{cache key?}
  K -->|yes| F[the stored format's segments]
  K -->|no| H{digests held?}
  H -->|yes| S[segmentReader: read, hash, release]
  H -->|no| W["one whole read through Open;<br/>concurrent callers wait"] --> S
  G[Fill.ForRanges] --> H
```

**The spool budget** ([spool.go](../../internal/bastion/cache/spool.go), [Q-BAS-131](../spec/bastion.md#q-bas-131--the-bytes-of-the-fills-in-progress-are-bounded-and-the-chart-sizes-the-volumes-from-the-bound)).
`bastion.cache.spool_max_bytes` (2 GiB, at least `max_object_bytes`) bounds the bytes that all fills in progress of a replica hold in temporary storage:
the bucket backend's `tmp` volume, or the `tmp` directory of the cache volume. A fill reserves its announced size in `NewFill`, bytes beyond it before
it writes them, and gives all of it back when its file is removed (`Commit`, `Abort`); a refusal counts in `quader_bastion_cache_errors_total{op="spool"}`. The chart sizes `tmp.sizeLimit` from it (spool plus 256 MiB with the bucket
backend) and refuses a volume that cannot hold it ([helm-chart.md](helm-chart.md#the-bastion-chart)); what is left open is
[H-450](../spec/bastion.md#h-450--a-large-file-for-which-the-temporary-storage-has-no-room-is-served-and-not-kept-and-a-volume-something-else-fills-is-not-watched).
A fill's file, the spool of a stored object and a sealed object are written through `internal/syncwrite`, flushed to the disk every 32 MiB, so
an object of 2 GiB never leaves its dirty pages in the pod's memory at once ([storage.md](../spec/storage.md) Q-STOR-486).

**The sweep.** The limits are `max_bytes − documents_max_bytes − gui.max_bytes` for artifacts (the public catalogue's share comes off
them, R-BAS-110; its tree is listed by no sweep of the areas) and `documents_max_bytes` for documents
([Q-BAS-88](../spec/bastion.md#q-bas-88--documents-have-a-reserved-share-and-entries-are-removed-when-read)); `quader_bastion_cache_capacity_bytes{area}`
exports them. A cycle measures both areas (one listing each); an area above 95 % of its limit is swept, and on the timer every area is
listed for its protected bytes: `backend.Sweep` lists its bytes and `access/` (two listings), takes the later of an object's marker and its
own time as its last access (a refill counts as an access), and `rankProtected` marks the objects with a marker, which were served twice,
newest first within 80 % of the limit (`sweepProtectPercent`, R-BAS-098, Q-BAS-461); it deletes the unprotected oldest first, then the
protected, until 85 % remain, taking the markers along, and reports the protected bytes for `quader_bastion_cache_protected_bytes{area}`
(Q-BAS-463). Since 80 % is below 85 %, a sweep never reaches a protected object. The sweep does not read entries (H-452). Who runs it: the volume, every replica its own; the
bucket with Valkey (`st.Shared()`), the replica that wins `shared.SweepLease` for `2 × sweep_interval`; the bucket without Valkey, every
replica at `sweep_interval ± 20 %`. The forms plug in through `shared.State` (the Valkey form of the server, `shared.NewLocal` in the tests).

**The room of an area** ([room.go](../../internal/bastion/cache/room.go), R-BAS-089, Q-BAS-301 to Q-BAS-305). `estimate` holds the stored
bytes of each area as the replica believes them: `rebase` sets it from a listing (`Cache.measure`, which every sweep calls before and after
it evicts) plus the commits since the listing began (a `mark` of the monotonic `added` taken before it), `add` raises it at every commit,
nothing lowers it between listings. `Cache.admit`, called by `Fill.Commit` after the digest matched, admits bytes that keep the area at or
below its limit, `max_bytes − documents_max_bytes − gui.max_bytes` or `documents_max_bytes`; otherwise one `HeadObject` asks whether the address is held
already (no room needed), and if not the commit gets `ErrNoRoom`, `no_room{area}` counts it and `wantSweep` asks for a sweep. The stored size
of a sealed object is `frameSize(id) + blobcrypt.StoredSize(plain)` (`backend.storedSize`), what `Usage` lists. `Cache.committed` adds the
bytes and asks for a sweep above 95 %; `NewFill` does the same for an announced length (`expect`). `wantSweep` is a non-blocking send on a
channel of one, which `RunSweeper` takes beside its timer, so a burst of requests is one sweep; `waitGap` holds a sweep of the size to a
second after the last one ended (`Cache.gap`, a test lowers it). `firstListing` makes the first commit of a replica wait for the listing of
`RunSweeper`'s start, or list itself, under `listMu`. With the bucket backend `Options.Replicas` (`bastion.replicas`, set by `buildDeps`)
is the weight of every commit in the estimate (Q-BAS-302), and a replica that does not get the sweep lease lists only when it committed since
its last listing (`relist`, `estimate.dirty`) and deletes nothing. A test that needs a cache above its limit writes through
`Backend().PutObject`, which the room does not guard: `putObject` in the cache's tests, `putPast` in `test/integration/bastioncache`.

**Errors.** Every backend error except a missing key, an invalid name, a cancelled context and an object the stored format refused is
counted in `quader_bastion_cache_errors_total{op}` (`get`, `put`, `delete`, `list`, `spool`) where it happens, so a caller only has to turn
an error into a miss. **Audit spool** (package 7): `SpoolWrite(ctx, replica, jsonl)` names the file `audit-spool/<replica>/<unix ms>.jsonl`
(raised by a millisecond on a clash in the process); `SpoolList` is oldest first; names that do not match the form are refused or
skipped, so no input becomes a path. **Markers of the running replicas** (R-BAS-140): `RunMark` writes or renews one, `RunList`, `RunUnmark`;
the eviction leaves them alone, and the sweep of other layouts takes those of another key.

**With a cache key** (R-BAS-061, package 5 of [stored-content-encryption.md](stored-content-encryption.md); decisions Q-BAS-212 to
Q-BAS-215). `cache.New` reads `bastion.cache.encryption_key_file` (the chart renders it from `secrets.cacheKey`), derives the storage key,
the identifier `bc-<16 hex>` and the name key, clears the file's bytes and the base key, and calls `backend.sealWith`: the backend then
names everything with `sealedLayout` and writes and reads through [sealed.go](../../internal/bastion/cache/sealed.go). Nothing above the
backend learns of it: `Cache`, the engine and the download buffer see plaintext, plaintext sizes and the same errors. Every sealed byte is
`internal/blob/blobcrypt`'s (the archtest's scoped allowance for the cache); the cache only frames, names and reads.

| Family | Without a key (R-BAS-030) | With a key, below `<prefix>/bc-<id>/` | Stored as |
|---|---|---|---|
| Artifact bytes | `sha256/<h0h1>/<h2h3>/<sha>` | `a/<m0m1>/<m2m3>/<m>`, `m` = HMAC(name key, FMT ‖ " name" ‖ `a` ‖ digest) | frame ‖ the format's body, a data key per object, the content address as the copy's digest |
| Document bytes | `documents/<h0h1>/<h2h3>/<sha>` | `d/<m0m1>/<m2m3>/<m>`, area `d` | as artifact bytes |
| Entries | `entries/<k0k1>/<key hash>.json`, signed JSON | `e/<m0m1>/<m>`, area `e` over the key hash | frame ‖ body of `<name>\n<signed entry>`: bound to its name |
| Access markers | `access/<sha>`, one per content address | `x/<m>`, the `m` of its object (so per area) | empty; the time is the last access |
| Markers of the running replicas | `running/<replica>/<UUID of the start>` | `r/<replica>/<UUID of the start>` | empty; the time is the last renewal |
| Audit spool | `audit-spool/<replica>/<unix ms>.jsonl` | `s/<replica>/<unix ms>` | frame ‖ body of `<name>\n<jsonl>` |
| Probe of the first check | `probe/<32 hex>`, plain | `p/<32 hex>` | sealed and bound like a spool file; deleted at once |
| Spool of fills in progress | `<volume>/tmp` (volume), `/tmp/quader-bastion-cache` (bucket) | `/tmp/quader-bastion-cache` for both (Q-BAS-214); the volume's `tmp/` holds only sealed copies about to be renamed | plaintext, as the main installation's spool |

The frame is `FMT ‖ u8(len(id)) ‖ id ‖ W ‖ C` (182 bytes): `readFrame` builds the record's metadata from it and `blobcrypt.Open` runs
steps 1 to 6. An artifact's or a document's read passes `Want{Known: true}` with the content address and the plaintext size of the stored
size, so the wrap must bind that digest before a byte leaves; `NewReader` runs without its own SHA-256 because the verifying reader of
`Cache.Open` hashes. A range reads up to 227 bytes for the frame, then the stored bytes of its window's segments (`PlanRange`). Entries,
spool files and the probe are read with `Want{Known: false}` and `NewReader(…, true)`, then `unbind` checks the name. Errors: a refusal of
the format, a frame that is none, and a plaintext bound to another name (`refused`) are evidence about the object: from `GetObject` and
`HeadObject` and from `Read` they are `ErrCorrupt` (the cache deletes the object and the entry), from `GetEntry` `ErrBadSignature` (dropped as
`stale`), from `SpoolRead` the file is deleted, counted corrupt and read as `ErrNotFound`. `Usage` counts stored bytes. The sweep of other
layouts ([foreign.go](../../internal/bastion/cache/foreign.go)) runs at the start of `SweepOnce`, under the sweep lease where there is one;
on the volume `list` takes a prefix that is no directory (`bc-`) by reading the parent directory.

The data key of each object is drawn for its write and destroyed after it, and after a reader derived its cipher on a read; the storage key
and the name key live for the replica's life (H-1327). What the key protects and what it does not is
[security/bastion.md](../security/bastion.md#integrity-of-what-it-serves).

**Run it.** `go test -race ./internal/bastion/cache`; the bucket tests need the stack (`make integration-up`) and run in
`make test-integration` or alone with `go test -tags integration ./test/integration/bastioncache` after sourcing
`.dev/integration/env`. They write below `it-bastioncache/<run>/` of the `quader-backups` bucket and remove it.
## Marking, the write probe and the read shape (package 3)

The Mark stage ([bastionmark](../../internal/api/bastionmark/mark.go)) wraps the response writer of every request that carries a
`Recognition` and strips every `Quader-Bastion-` header from every other response. The chain is `client address → Recognize → Mark →
authentication → rate limits → router`; the authentication stage reports the caller it accepted through `caller.WithPrincipalNote`,
so the subject is right for answers that never reach a route. What happens to one forwarded read:

1. The dispatcher (or `rawfiles`) matches the route and calls `Observer.Matched`. A forwarded write, which a Bastion never sends since E15,
   is refused here as the backstop of R-BAS-095 (`read_only`, rendered by the format's `WriteError` in its declared shape, which kit check
   19 holds). Nothing has been decided or read yet.
2. The decision point allows the request and the repository resolves; the dispatcher calls `Observer.Decided` with the subject and the
   index of the decision. The stage asks `ShapeResolver` for the caller's shape on the addressed repository, once, and keeps the request's
   context, the subject and the index for the package shape of step 4.
3. The handler runs. The core's lookups note into the request's `Absence`: `NoteMissing` for a package row or an item a local repository does not
   hold and for a remote answer marked `errs.WithAbsent` or a negative document; `NoteUnknown` for a refusal of `Host.Authorize`, a serve-time
   refusal and any other `NotFound` of the remote engine. Every rights decision of the host notes its package (`NotePackage`, below). A route
   needs to do nothing.
4. At the status line the stage sets the class from the route kind, the status and the shape (R-BAS-013's table; `absent` needs a `404`, a
   `full` shape, a missing lookup and no unknown one), the repository, the shape, the subject and the interface version, and, on a `200` or
   `304` of a content route whose decisions named one package, the two package headers.

**The package of a response (R-BAS-081, R-BAS-082).** `bastionmain.NotePackage(ctx, pkg)` folds one decision into the request's `Absence`;
`Absence.Package()` is P exactly when at least one decision named P, every one named P and none named no package. The production host notes
in four places, the decisions the kit's host records for check 21 (`formattest.Host.Decisions()`): `Host.Authorize` (allowed or refused) and
`Host.WikiReadable` with the target's package, each path of `Host.PathsAllowed` in the package the format's `Classify` gives it (none without a
format), and each `MayRead` row of the read scope `formathost/virtual.go` hands out; `notePaths` and the read scope ask
`bastionmain.NotesPackages` once, so an ordinary listing pays nothing per path or row ([host.go](../../internal/formathost/host.go), [virtual.go](../../internal/formathost/virtual.go)).
The serve-time signature gate's write question (`mayWrite`, a `PathsAllowed` of the served path) notes as well; a note the kit does not record
can only clear the package, never name another. At the status line `marking` reads the package and, when `iface.ValidPackage` accepts it,
`packageRead` computes the caller's shape on it: `full` for a `full` shape on the repository, `partial` for `none` or no shape, and for a
`partial` one `ShapeResolver.PackageShapes` (`authz.Engine.PackageReachOn`, in memory) on the index `Decided` kept; then
`bastionmain.CapRegistryPackage` with the grant (`caller.RegistryGrant.PullsImage`: pull on exactly that image, no manifest pin). A
document is `shared` when `Read` or `Package-Read` is `full` (`classOf`); `absent` still needs `Read: full`. `/files/` decides through
`files.Access` and never notes, so its responses carry no package. Adding a rights question to the host for a format: note its package as
the four do, or a response that draws on it could be marked with a package it was not decided for alone.

`/files/` tells the observer the decision through the caller's `files.Access` (`observedAccess` in [rawfiles/handler.go](../../internal/api/rawfiles/handler.go)):
the first allowed decision of the service calls `Decided`, so a refused read never gets a shape. A route mounted below `/api/<format>/` or
`/files/` must call `Observer.Matched` before it decides or reads a body, or the backstop would not stop a forwarded write before it; the
start-up rule `httpserver.CheckDoors` admits no route below them but the dispatcher's and the file handler's. Kit check 12 gives each caller its own request context and headers
(`callerHeaders`, except those the first answer names in `Vary`) and asks again with other values of the headers a form is chosen by
(`generalForms`, `Fixture.Forms`); a route that varies by a header it does not name in `Vary`, on every form, fails it.

**A route that reads a new request header.** A Bastion forwards the headers of `ForwardedHeaders` in
[mainclient/client.go](../../internal/bastion/mainclient/client.go) and no other, and keys its cache on the forwarded values
(`rq.sentHeader`). Add the header there and in `formattest.ForwardedHeaders`
(`TestR_BAS_021_TheKitKnowsTheHeadersABastionForwards` holds the two equal), and name it in `Vary` when it changes the answer. Kit
check 19 fails an answer that names an unlisted one, check 12 a document that differs by a listed one it does not name, for the values
the kit asks with: give the new header a value in `generalForms`, or a reason in `unaskedHeaders`
([checks_forms.go](../../internal/formats/formattest/checks_forms.go); a test of the kit asks for one), and name a value only the format's
own clients send in `Fixture.Forms`.

Adding a lookup that decides a `404` in the core (a new engine, a new host store): call `bastionmain.NoteMissing(ctx)` only when the result is
independent of the subject and of state that can change without the item changing; otherwise `NoteUnknown`. Both are no-ops outside a Bastion
request. Do not note a lookup whose empty result is not an answer (an optional row).

**Every format (package B).** What the stage does for the registry root and for the formats a Bastion serves since 2026-11-22:

- **Below `/v2/`.** The dispatcher's registry handler calls the observer for the repository routes as for `/api/<format>/`. The token service and
  the catalog call it themselves (`tellRoute` in [registry/bastion.go](../../internal/api/registry/bastion.go)) as `Volatile` reads, for the methods
  they answer only (Q-BAS-189); the version check answers `GET` and `HEAD` only and calls nothing. A write of the format that declares the registry
  root (`Options.RegistryRoot`, set from `formats.List()` by `bastionRegistryRoot` in the `package 3` block) is refused naming the image prefix
  `<host of server.base_url>/<projectKey>/<repoKey>`.
- **The caller of the token service.** The chain does not authenticate `/v2/_token`; the token service calls `bastionmark.NoteCaller` with the caller
  it accepted, so the subject is that token (Q-BAS-187).
- **A registry token.** `noteCaller` remembers a credential's grant (`Credential.Registry`), and `Decided` caps its shape with
  `bastionmain.CapRegistryShape`; the check applies the same function. `authz.Subject` has no member for the grant, so the resolver computes the
  shape of the token behind the registry token (`TestR_BAS_080_TheDecisionPointDoesNotSeeTheGrant`). Its shape on a package is limited to the
  grant by `bastionmain.CapRegistryPackage`, in the marking and in the check alike; the image the OCI handlers authorize is the enforcement
  point's `route.Target.Image` on an unbound host, a bound host and in the cache view
  (`TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage`, through `registry.Register` with tokens of a real signer).
- **A `401`.** At the status line `marking` states `invalid` on a `401` unless a token was accepted, which stands whatever the handler
  answers (Q-BAS-604). A new route with a `401` of its own needs nothing for it. It reads the response's `WWW-Authenticate` for the
  anonymous registry token: a `401` that says `error="insufficient_scope"` keeps `anonymous`.
- **Counted.** `Absence` also records `NoteCounted`; `marking` sets `Counted` on a `200` when it was noted. The note is made by
  `bastionmain.CountingWriter`, which a serve that counts wraps around its writer: it notes when the status line of a `GET` answered `200`, or `206`
  from byte 0, goes out, before the marking below reads it, and returns the writer unwrapped for every other request (Q-BAS-186). Adding a serve
  that counts a download (a call of `items.Store.Served`): answer it through `bastionmain.CountingWriter(r, w)`, on a route that can
  answer a document only where `Host.countsDownload` holds (Q-AUTHZ-42960). `ItemStore.RecordDownload`
  notes as well, so a format that writes an answer itself records the download before its status line (OCI's remote tag does), or the
  answer is not marked and a Bastion does not report its hits.

## Schema and queries

Migrations ([database.md](database.md#migrations-of-the-bastion-q-bas-48)): `00032_bastion` (expand: `bastion`, `bastion_contact`,
the name rule, the token guard), `00033_bastion_kinds` (contract, `requires-app >= 0.1.0`: the checks of `principal.kind` and
`api_token.type`), `00034_bastion_validate` (expand), and W-35's `00146_bastion_catalogue` (expand: the public catalogue's tables,
[database.md](database.md#the-bastions-public-catalogue-00146)), widened by `00155_bastion_catalogue_refused` (expand: the stop reason
`anonymous_requests_refused`) and keyed by the hash of a path since `00355_bastion_catalogue_key` (expand, Q-BAS-602). `00205_bastion_served` (expand) adds `bastion_served`, a registration's time of its last report of cache hits
and of its last lost one, and the run item status `skipped` of the cleanup rules (R-BAS-140). `00373_bastion_deleted_token` (expand) keeps what the rejection of a
deleted registration's token reads (Q-BAS-15533). `00148_bastion_declared` (expand) marks a registration the configuration declares and its declared token
(R-BAS-127, [database.md](database.md#migrations-of-the-bastion-q-bas-48)); the apply is
[declared.go](../../internal/bastionmain/declared.go), run by `quader migrate` through
[migrate_bastions.go](../../internal/app/migrate_bastions.go). `00406_bastion_sign` (expand) adds `bastion_sign`, the signs of R-BAS-9350. The query files are owned by the package that writes them and read by others
as the table in [Seams](#seams) says; nobody edits another package's file: add a file of your own.

## Configuration

The main installation's keys ([bastions.go](../../internal/config/bastions.go), `auth.tokens.bst.*`,
`auth.tokens.max_active_per_principal.bst`) are in [configuration.md](configuration.md#bastion-keys). The role's tree is
[bastion_role.go](../../internal/config/bastion_role.go) (`BastionConfig`, `LoadBastion`); its JSON Schema is the committed, generated
file [internal/config/bastion.schema.json](../../internal/config/bastion.schema.json), which the chart `quader-bastion` includes as the
schema of its `config` value. Keys the chart renders carry `x-quader-chart-managed: true`; the chart refuses a value for them.
`go generate ./internal/config` writes both schema files and the generated files of the chart (`values.schema.json` `config`
property, `chart-managed-keys.yaml`; [helm-chart.md](helm-chart.md#the-bastion-chart)). What an administrator of the main installation decides
(the flood protection, the slots, the anonymous ceiling, the switches) is no key of the role's tree but the handshake's configuration
([The configuration a replica applies](#the-configuration-a-replica-applies)); a file that sets one of the keys it replaced stops the start.

## Run the role locally

The role needs a main installation that knows its token: it handshakes at start and, until that works, answers a read that needs the main installation with
`503 unavailable`. Four ways, from the one that needs nothing to the real one.

**1. Without a main installation (verified).** The role starts, is ready, and answers with its own problems:

```shell
mkdir -p .out/bastion
go run ./internal/tools/bsttoken > .out/bastion/token
cat > .out/bastion/quader.yaml <<'EOF'
server:
  listen: 127.0.0.1:18443
  ops_listen: 127.0.0.1:18081
  base_url: https://packages.example.com      # example
bastion:
  cache:
    volume:
      dir: .out/bastion/cache                  # the default /var/cache/quader-bastion is not writable for you
  main:
    url: https://quader.example.com              # example; unreachable, which is the point of this variant
    token_file: .out/bastion/token
EOF
go run ./cmd/quader-bastion --config .out/bastion/quader.yaml
```

In a second shell: `curl -s 127.0.0.1:18081/readyz` (ready: the cache backend's first check passed), `curl -s 127.0.0.1:18081/metrics | grep quader_bastion_main_reachable`
(`0`), `curl -si -H 'Host: packages.example.com' 127.0.0.1:18443/ui/` (`404 not_found`; the engine answers only for the host of `server.base_url`, so send
the header), and a read with a well-formed token (`go run ./internal/tools/bsttoken` prints one; a Bastion token as a credential is refused, use a
`qdr_pat_` token) answers `503 unavailable` with `Retry-After: 30`. A key of another section stops the role: add `database: {host: x}` to the file and the
start names `database.host` and the role. No TLS is configured on the listeners here; with `server.tls.certificates` both serve it and reload it ([tls.md](tls.md)).

**2. Against the in-process main installation (verified).** The scenario of R-BAS-048 starts the role from a configuration file exactly as the command does and
walks a cold miss, a warm hit, a revocation and an outage against `maintest` over TLS:

```shell
go test -race -v -run TestR_BAS_048 ./internal/bastion/roletest                                  # the volume backend
set -a; . .dev/integration/env; set +a; go test -tags integration -v -run TestR_BAS_048 ./test/integration/bastion   # the bucket backend on the stack's SeaweedFS
```

To run the role by hand against a main installation you control, copy `Run` in [roletest.go](../../internal/bastion/roletest/roletest.go): it writes the
configuration file, the token file and the CA file of the double into a temporary directory.

**3. Against a main installation of the development stack.** Register a Bastion on the main installation, which issues a
`qdr_bst_` token (package 1: `quader admin bastion …` and the screen of the management UI), write it to the token file, set `bastion.main.url` to the main
installation's https URL (and `bastion.main.ca_file` when its certificate is not signed by a root the machine trusts), and set `server.base_url` to the address
clients will use for the Bastion: the handshake refuses a base URL the main installation does not honour (`quader_bastion_base_url_mismatch`). The main installation's side of the interface (the four operations, the Recognize and Mark stages) is built, so the handshake succeeds against a current release; against an
older one the handshake fails and the role stays unreachable.

**4. Beside the UI development profile (verified 2026-11-26).** `make ui-dev-bastion` does the third way for an instance of the profile:
it registers `ui-dev` through the management API, switches its web interface and documentation on, writes the token and the configuration
under `<state>/bastion/` and runs the replica on `https://localhost:19091` (instance 1; `+ (n - 1) * 100` in instance n), with the
Bastion's application built into the embed tree ([web-ui.md](web-ui.md#the-profiles-bastion)). `make ui-renders` starts it beside the
backend and renders its pages.

## W-35: the web interface, its packages and where each part lives

The owner's W-35 (2026-11-26): a Bastion shows anonymous visitors a read-only web interface, switched on per registration at the main
installation, its documentation switched separately, naming nothing of the main installation, with the smallest footprint. The plan's
packages, all built on 2026-11-26 and 2026-11-27, and where each part lives:

| Package | What it built | Where it lives | Requirements |
|---|---|---|---|
| P1 Measurement | the size of the catalogue and the builder's time ([below](#the-size-of-the-public-catalogue-measured-2026-11-26)); a measurement, no product code | [hack/bastion-catalogue-measure](../../hack/bastion-catalogue-measure/README.md) | — |
| P2 Views and acts | the package, version, list, documentation and vulnerability screens split into views a second application composes | `web/src/app/views/` ([web-ui.md](web-ui.md)) | R-UI-223 |
| P3 Anonymous vulnerabilities | the grades and the open findings of public repositories for a caller without a session, at the main installation | `internal/api/v1`, `internal/vuln/report` ([vulnerabilities.md](vulnerabilities.md)) | R-UI-224, R-VULN-019, R-VULN-020 |
| P4 Imprint and privacy notice | `config.ui.legal` in both charts, rendered at start; `GET /api/v1/legal` and the footer at the main installation | [internal/bastion/legal](../../internal/bastion/legal), `internal/legaltext` | R-BAS-100, R-UI-225, R-UI-226 |
| P5 The wire (with W-34's E7) | the catalogue's routes, the path grammar, the switches `gui` and `docs`, interface version 8 | [internal/bastion/iface](../../internal/bastion/iface), [cataloguebounds](../../internal/bastion/cataloguebounds) | R-BAS-101 to R-BAS-103 |
| P6 The builder | the documents per registration, the strip, the link rewrite, the job `bastion-catalogue` ([below](#the-public-catalogues-builder-package-p6)) | [internal/bastionmain/catalogue](../../internal/bastionmain/catalogue), [wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go) | R-BAS-104 to R-BAS-108 |
| P7 The catalogue at the Bastion | the sync, the store in the cache backend, the age, the feed's hooks, the reader ([below](#the-public-catalogue-at-the-bastion-package-p7)) | [internal/bastion/catalogue](../../internal/bastion/catalogue), [cache/catalogue.go](../../internal/bastion/cache/catalogue.go) | R-BAS-109 to R-BAS-113 |
| P8 (with W-34's E17) | the package API's answers and registry tokens name nothing of the main installation | `internal/bastion/engine`, `internal/api/bastionmark` | R-BAS-114, R-BAS-115 |
| P9 The web interface | serving below `/ui/`, the data below `/ui/data/v1/`, the class `gui`, the headers, the second application ([below](#the-web-interface-package-p9)) | [internal/bastion/gui](../../internal/bastion/gui), `web/src/bastion` | R-BAS-116 to R-BAS-120, R-UI-227 to R-UI-230 |
| P9b Rendered and looked at | a Bastion in the UI development profile, the render screens `bastion-*`, nine defects fixed | `deploy/ui-dev`, [bastion-gui.ts](../../web/e2e/renders/bastion-gui.ts) | — |
| P9d Generic files | a public generic repository's folders and files at the Bastion | `web/src/bastion/pages/files-page.ts`, `web/src/app/views/files/` | R-UI-229, R-BAS-118 |
| P9e What a visitor still missed | the grade per version, the projects' names, the installation's form of a time (interface version 10), the page Set up client | [setup-page.ts](../../web/src/bastion/pages/setup-page.ts), [data.go](../../internal/bastion/gui/data.go) | R-BAS-128, R-BAS-129 |
| P10 Search engines | a page's head and text, `robots.txt`, the sitemap, the refusal's page | [seo.go](../../internal/bastion/gui/seo.go), [crawl.go](../../internal/bastion/gui/crawl.go), [page/](../../internal/bastion/gui/page) | R-BAS-121 to R-BAS-123, R-UI-231 |
| P11 Documentation | the documentation by `docs` and the wiki, its search at the Bastion and in the browser ([below](#the-documentation-of-the-web-interface-package-p11)) | [docs.go](../../internal/bastion/catalogue/docs.go), [docs-model.ts](../../web/src/app/views/packages/docs-model.ts) | R-BAS-124 to R-BAS-126, R-UI-232 |
| P12 Manual and security | [The web interface for visitors](../manual/bastion/web-interface.md), [What visitors see](../manual/bastion/web-interface.md#what-visitors-see), [security/bastion.md](../security/bastion.md#the-web-interface) | — | — |

**P1's numbers in short** (measured on the UI development profile with a generated set of 543 public packages and 2,670 public
versions, under a load of 32 to 56 on 20 cores): 37,376 documents, 14 per public version on the mean; 159.2 MiB raw and 44.7 MiB with
each document gzip-compressed (42.3 MiB distinct); Ansible documentation entries 63 % of the compressed bytes. The mean per version in the
set's mix is 15.2 KiB compressed *(derived)*, so `bastion.gui.max_bytes`' default of 4 GiB holds about 290,000 public versions
*(derived)*. The builder's time: 36 to 45 ms per document through HTTPS for one worker; in process (P6) the render seed's 111 documents in
1.36 s, at most 12 ms a document, and a reconciliation that finds nothing 0.16 to 0.23 s. The details and what was not measured follow.

## The size of the public catalogue (measured 2026-11-26)

The Bastion's web interface (W-35) serves anonymous visitors from a **public catalogue**: documents the main installation builds per
registration and the Bastion mirrors whole, with a change list as the cursor ([the interface version 8](../spec/bastion.md#the-interface-version-8-the-shared-wire)).
This section (W-35's P1, before the catalogue was built) measures the documents it is made of, read from the reads the main installation
already had, so that the builder (P6), the wire (P5) and the store at the Bastion (P7) were sized from numbers; the builder's own time in
process follows in [The builder in process](#the-builder-in-process-measured-2026-11-26-p6). It was run once; it is a
measurement, not a test. The scripts and how to run them again are [hack/bastion-catalogue-measure](../../hack/bastion-catalogue-measure/README.md).

Every number is marked: **measured** is read from the running instance; **derived** is computed from measured numbers by the rule given
beside it.

### The data set

- **The instance.** One instance of the UI development profile (`make ui-dev-*`, role `all`, PostgreSQL, SeaweedFS and Valkey in
  containers, no scanner), with the render seed of `make ui-renders`, plus a generated set in the public project `catalogue-measure`
  ([what it holds](../../hack/bastion-catalogue-measure/README.md#what-the-generated-set-is)): npm with 20 packages of 50 versions and
  200 of 2, NuGet 150 × 3, Debian 100 × 2 with 10 to 640 files each, Ansible 8 collections of 50 versions (25 to 34 modules, 5 roles) and
  30 of 2, 300 generic files, 30 OCI images of 4 indexes with 2 platforms, a Sigstore bundle referrer each and 0 to 320 findings per
  platform manifest. The artifacts are bytes; the documents are realistic in shape and size.
- **What the anonymous caller reads (measured):** 543 public packages, 2,670 public versions (the seed's public content and the
  generated set), 300 generic files.
- **The documents read (measured):** the version page's reads per version (version, README HTML, vulnerabilities, signatures, Debian
  contents, the Ansible docs tree, every entry with documentation and every file of it, the set-up snippets of every client of the
  format for that version), per package (package, the whole versions list), per repository (the set-up snippets of every client), the
  generic files (each folder's listing and each file's description and snippets), the signature objects, and the index of public
  packages in pages of 100. The vulnerabilities document was read as the local administrator, since the anonymous caller gets `401` until
  P3; every generated finding is open, so its bytes are those P3 will answer the anonymous caller for the generated set.
- **The machine:** an Apple M1 Ultra with 20 cores shared with other builders: load average 32 to 56 during the passes (measured with
  `uptime`). The times below are slow by that load; their spread is given.

### Counts and bytes (measured)

| Format | Public packages | Public versions | Documents | Raw | gzip |
|---|---:|---:|---:|---:|---:|
| npm | 220 | 1,400 | 11,644 | 21.6 MiB | 7.0 MiB |
| NuGet | 150 | 450 | 3,228 | 6.1 MiB | 1.9 MiB |
| OCI | 31 | 154 | 992 | 20.6 MiB | 1.9 MiB |
| Debian | 100 | 200 | 1,201 | 4.0 MiB | 1.0 MiB |
| Ansible | 42 | 466 | 18,650 | 105.2 MiB | 32.1 MiB |
| generic | (300 files) | | 1,535 | 1.4 MiB | 0.7 MiB |
| index, signature objects | | | 126 | 0.3 MiB | 0.1 MiB |
| **all** | **543** | **2,670** | **37,376** | **159.2 MiB** | **44.7 MiB** |
| all, distinct contents | | | 36,043 | 149.9 MiB | 42.3 MiB |

14.0 documents per public version on the mean (derived: 37,376 / 2,670). gzip is each document compressed alone, at zlib's default level 6.

<details>
<summary>Bytes per document kind and format: median, p95, max (measured)</summary>

| Kind | Format | n | raw median | raw p95 | raw max | gzip median | gzip p95 | gzip max |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| version | npm | 1,400 | 1.6 KiB | 1.7 KiB | 1.8 KiB | 756 B | 783 B | 805 B |
| version | NuGet | 450 | 2.6 KiB | 2.6 KiB | 2.6 KiB | 949 B | 953 B | 957 B |
| version | OCI | 154 | 7.6 KiB | 7.7 KiB | 7.7 KiB | 1.8 KiB | 1.9 KiB | 1.9 KiB |
| version | Debian | 200 | 2.1 KiB | 2.1 KiB | 2.1 KiB | 1,021 B | 1.0 KiB | 1.0 KiB |
| version | Ansible | 466 | 1.6 KiB | 1.6 KiB | 1.9 KiB | 718 B | 724 B | 840 B |
| README HTML | npm | 1,400 | 9.8 KiB | 11.3 KiB | 11.9 KiB | 2.3 KiB | 2.5 KiB | 2.6 KiB |
| README HTML | NuGet | 225 | 9.6 KiB | 11.0 KiB | 11.6 KiB | 2.3 KiB | 2.5 KiB | 2.5 KiB |
| README HTML | Ansible | 460 | 9.6 KiB | 11.4 KiB | 11.9 KiB | 2.3 KiB | 2.5 KiB | 2.6 KiB |
| vulnerabilities | npm (0 to 6 findings) | 1,400 | 1.1 KiB | 2.2 KiB | 2.2 KiB | 566 B | 705 B | 721 B |
| vulnerabilities | OCI (0 to 640 findings) | 154 | 71.0 KiB | 467.0 KiB | 559.9 KiB | 5.6 KiB | 30.0 KiB | 36.4 KiB |
| vulnerabilities | NuGet, Debian, Ansible (no source) | 1,116 | 476 B | 503 B | 503 B | 278 B | 296 B | 297 B |
| signatures | OCI (one bundle) | 154 | 1.5 KiB | 1.5 KiB | 1.5 KiB | 696 B | 701 B | 704 B |
| signatures | the others (none) | 2,516 | 401 B | 424 B | 424 B | 276 B | 285 B | 286 B |
| signature object | OCI | 120 | 758 B | 758 B | 758 B | 396 B | 397 B | 399 B |
| contents | Debian (10 to 640 files) | 200 | 13.5 KiB | 22.1 KiB | 22.1 KiB | 2.6 KiB | 3.3 KiB | 3.3 KiB |
| docs tree | Ansible | 460 | 4.5 KiB | 5.1 KiB | 5.1 KiB | 1.2 KiB | 1.3 KiB | 1.3 KiB |
| docs entry | Ansible | 14,860 | 6.6 KiB | 9.2 KiB | 10.3 KiB | 2.0 KiB | 2.6 KiB | 2.9 KiB |
| docs file | Ansible | 920 | 2.2 KiB | 11.2 KiB | 11.9 KiB | 950 B | 2.5 KiB | 2.7 KiB |
| set-up snippets per version and client | npm (4 clients) | 5,600 | 633 B | 655 B | 655 B | 315 B | 329 B | 330 B |
| set-up snippets per version and client | NuGet (3) | 1,350 | 1.5 KiB | 2.2 KiB | 2.2 KiB | 559 B | 581 B | 582 B |
| set-up snippets per version and client | OCI (3) | 462 | 817 B | 877 B | 877 B | 359 B | 367 B | 368 B |
| set-up snippets per version and client | Debian (1) | 200 | 2.1 KiB | 2.1 KiB | 2.1 KiB | 687 B | 688 B | 688 B |
| set-up snippets per version and client | Ansible (1) | 466 | 2.0 KiB | 2.0 KiB | 2.0 KiB | 633 B | 634 B | 635 B |
| set-up snippets per file and client | generic (3) | 900 | 1,003 B | 1,018 B | 1,018 B | 482 B | 485 B | 486 B |
| set-up snippets per repository and client | all | 19 | 673 B to 2.6 KiB | | | 330 to 703 B | | |
| package | all | 543 | 383 to 614 B | | | 268 to 409 B | | |
| versions list (all pages) | npm, 50 versions | 20 | 12.6 KiB | | | 850 B | | |
| versions list (all pages) | Ansible, 50 versions | 8 | 13.1 KiB | | | 950 B | | |
| index page of 100 packages | | 6 | 45.2 KiB | 55.4 KiB | 55.4 KiB | 3.4 KiB | 9.5 KiB | 9.5 KiB |
| folder listing | generic | 332 | 250 B | 789 B | 2.3 KiB | 215 B | 217 B | 390 B |
| file description | generic | 300 | 1.5 KiB | 1.5 KiB | 1.5 KiB | 705 B | 708 B | 709 B |

`signing/trusted-root.json` and `signing/chain.pem` answer `404` in the profile, which has no signing identity: not measured.
</details>

**Per public version, all its documents (measured):**

| Format | Documents per version (median) | raw median | raw p95 | gzip median | gzip p95 | gzip mean |
|---|---:|---:|---:|---:|---:|---:|
| npm | 8 | 15.5 KiB | 17.3 KiB | 5.1 KiB | 5.3 KiB | 5.0 KiB |
| NuGet | 6 | 8.5 KiB | 19.4 KiB | 3.1 KiB | 5.5 KiB | 4.2 KiB |
| OCI | 6 | 82.5 KiB | 478.4 KiB | 9.1 KiB | 33.6 KiB | 12.2 KiB |
| Debian | 5 | 18.6 KiB | 27.2 KiB | 4.8 KiB | 5.5 KiB | 4.9 KiB |
| Ansible | 43 | 248.8 KiB | 295.5 KiB | 76.0 KiB | 88.7 KiB | 70.4 KiB |
| generic (per file) | 4 | 4.4 KiB | 4.4 KiB | 2.1 KiB | 2.1 KiB | 2.1 KiB |

**What dominates (measured, share of the gzip bytes):** Ansible documentation entries 63.1 %, README HTML 10.4 %, set-up snippets
7.6 %, vulnerabilities 5.2 %, version documents 4.9 %, Ansible docs files 3.3 %, everything else under 2 % each. An OCI version with
many findings is the largest single document (560 KiB raw for 640 findings, about 0.9 KiB per finding).

### The files of a Debian package (derived)

The measured documents above hold at most 200 files each. A version's document holds every file the main installation keeps of the list
(at most 10,000 files and 1 MiB of names, [Q-BAS-151330](../spec/bastion.md#q-bas-151330--a-bastion-holds-the-whole-list-of-a-debian-packages-files-and-the-browser-narrows-it)).
Calculated at about 147 bytes a file, raw, without the changelog and the copyright file:

| Files kept | One version | 100 versions |
|---:|---:|---:|
| 200 | 29 KiB | 2.9 MiB |
| 640 | 92 KiB | 9 MiB |
| 2,000 | 0.28 MiB | 28 MiB |
| 10,000 | 1.4 MiB | 140 MiB |

The builder reads 1,000 files at a time, so a version takes one read up to 1,000 files and ten at the bound. The catalogue has no bound
over all its documents. A name of characters JSON writes escaped takes more room. The bound of a document, 16 MiB, holds for every list: a
document above it is left out and named in the version's state.

### Dedupe across the versions of one package (measured)

| Kind | Packages of 40+ versions | Documents | Distinct as served | Ratio | Distinct without the time members | Ratio |
|---|---:|---:|---:|---:|---:|---:|
| Ansible documentation entries | 8 × 50 versions | 14,200 | 14,200 | 1.0 | 1,264 | 11.2 |
| README HTML, npm (changes with the minor) | 20 × 50 | 1,000 | 200 | 5.0 | | |
| Ansible docs files (README changes every release, guide never) | 8 × 50 | 800 | 408 | 2.0 | | |
| version, vulnerabilities, signatures, set-up snippets | 28 × 50 | | every one distinct | 1.0 | | |

- **Every Ansible entry is distinct as served, because it carries `builtAt`**, the time its version's documentation was built. Two
  versions of a module whose documentation did not change differ in that member alone (measured: `mod_30` of 5.8.0 and 5.9.0).
  Without `builtAt` (measured with [volatile.mjs](../../hack/bastion-catalogue-measure/volatile.mjs)) the 14,200 entries are 1,264 distinct
  documents, 158 per collection of 50 versions, and 87.6 MiB raw become about 8.4 MiB. 158 is exactly the generated set's own count of
  distinct module sources (it changes two modules per release and adds one every fifth): the documentation renderer adds nothing else
  that differs per version. The ratio is the publisher's; a collection that rewrites every module per release has none.
- **The README renderer adds nothing per version:** the npm READMEs of one minor are byte-equal (10 distinct of 50 per package, as
  generated). The ratio is the publisher's: a README that names the version is distinct per version, one that never changes is one per
  package.
- The documents that name the version (version, snippets, signatures, vulnerabilities) are distinct per version by nature.

### Documents that change by themselves (measured)

Between the two passes, 30 minutes apart, nothing was published. Of 37,376 documents **1,400 changed: every npm vulnerabilities
document**, because `syncedAt` and the grade's `checkedAt` take the time of the last advisory sync, which runs every 15 minutes by
default (`maintenance.tasks.vuln-sync-osv`). Read twice more an advisory sync apart and hashed without `builtAt`, `checkedAt`,
`syncedAt` and `scannedAt` ([volatile.mjs](../../hack/bastion-catalogue-measure/volatile.mjs)), **none of the 17,530 entries and
vulnerabilities documents changed, while the 1,400 npm vulnerabilities documents changed as served**: the time members are the whole
change. An OCI vulnerabilities document carries `scannedAt` per platform and the grade's `checkedAt` in the same way; the profile runs
no scanner, so its change at a rescan is not measured.

### The builder's time (measured)

Every document read through HTTPS on the loopback, one request at a time, as the anonymous caller (the vulnerabilities as the
local administrator). A builder in the process (P6) skips TLS, the edge chain, the limits and the request log, so these are upper
bounds for one worker.

| Pass | Documents | Sum of request times | Mean per document | Load average |
|---|---:|---:|---:|---:|
| 1 | 37,376 | 1,362 s | 36.4 ms | 32 to 42 |
| 2 | 37,376 | 1,695 s | 45.4 ms | 32 to 56 |

The spread between the passes is 24 % (1,362 s to 1,695 s); 50 and 71 waits on the profile's rate limit are left out of the sums.

<details>
<summary>Per document kind: mean time and statements (measured)</summary>

The statements per document are the request pool's acquisitions (`quader_db_pool_acquire_duration_seconds_count{db_pool="request"}`)
over 200 documents of the kind read in a row, less the background jobs' rate measured idle before (2.2 and 2.7 a second): a statement
outside a transaction and a transaction count one each, so it is a lower bound of the statements and includes the edge's own reads.

| Kind | Mean ms, pass 1 | Mean ms, pass 2 | Statements per document, pass 1 | pass 2 |
|---|---:|---:|---:|---:|
| version | 73.6 | 82.3 | 10.1 | 10.1 |
| signatures | 67.0 | 76.8 | 8.9 | 9.0 |
| index page of 100 | 208.0 | 76.7 | 8.8 | 8.8 |
| versions list | 43.6 | 69.4 | 8.0 | 8.0 |
| Ansible docs tree | 58.2 | 69.4 | 7.2 | 7.0 |
| Ansible docs entry | 44.1 | 62.3 | 7.0 | 7.0 |
| Ansible docs file | 43.8 | 58.5 | 7.0 | 7.0 |
| Debian contents | 35.5 | 36.2 | 7.0 | 7.2 |
| package | 26.6 | 40.4 | 5.2 | 4.1 |
| generic file description | 72.3 | 22.8 | 5.0 | 5.1 |
| README HTML | 33.4 | 42.8 | 4.0 | 4.0 |
| vulnerabilities | 20.1 | 20.8 | 4.1 | 4.0 |
| signature object | 245.0 | 17.1 | 3.9 | 4.0 |
| generic folder listing | 36.0 | 12.5 | 2.0 | 2.0 |
| set-up snippets | 3.5 | 3.7 | 0.0 | 0.0 |

The set-up snippets take no statement: the repository's settings are cached. The signature object and the index page fell from the first
pass to the second (the object store's and the page's caches warm).
</details>

**One changed version** (measured, pass 1: its documents' request times; derived: plus its package, its versions list and one index
page, the documents a publish touches besides its own):

| Format | ms median | ms p95 | ms max | gzip bytes median | gzip bytes p95 |
|---|---:|---:|---:|---:|---:|
| npm | 953 | 1,243 | 1,814 | 10.8 KiB | 11.1 KiB |
| NuGet | 884 | 1,177 | 3,877 | 8.4 KiB | 10.8 KiB |
| OCI | 1,482 | 2,968 | 4,852 | 14.3 KiB | 38.8 KiB |
| Debian | 938 | 1,075 | 1,203 | 10.0 KiB | 10.7 KiB |
| Ansible | 2,088 | 5,994 | 20,738 | 81.9 KiB | 94.6 KiB |
| generic (one file) | 790 | 1,095 | 1,307 | 6.8 KiB | 6.8 KiB |

### The sync (derived)

From the distinct documents of the set (36,043; measured bytes), bytes divided by the rate, no per-request cost:

| Transfer | Bytes | At 10 MB/s | At 100 MB/s |
|---|---:|---:|---:|
| raw | 149.9 MiB | 15.7 s | 1.6 s |
| each document gzip-compressed | 42.3 MiB | 4.4 s | 0.4 s |
| the change list of P5's shape (`path`, `sha256`, `size`, `deleted`, `seq`), raw / gzip | 7.7 MiB / 1.7 MiB | | |

The change list is 217 bytes per entry raw and 47 gzip (derived: the measured paths, 77 characters on the mean and 96 at most, in
P5's entry). The bytes are not what costs: 36,043 fetches at a round trip of 20 ms (an example of a DMZ link) take 12 minutes one at a
time and 45 seconds 16 at a time.

**A day's changes (derived).** A day is assumed to be: 1 % of the public versions published or changed, each with its own documents
plus its package, versions list and an index page (about 19 KiB gzip in the mix: 15.2 KiB of its own documents, measured, and the
three it touches), and every advisory sync and image rescan of the default schedule (OSV every 15 minutes, the image database every 6 hours).

| Public versions | New or changed versions | Their documents, gzip | Vulnerabilities documents rewritten by the syncs, gzip, as served today | the same without the time members |
|---:|---:|---:|---:|---:|
| 1,000 | 10 | 0.2 MiB | 24 MiB | those whose findings changed |
| 10,000 | 100 | 1.9 MiB | 237 MiB | those whose findings changed |
| 100,000 | 1,000 | 19 MiB | 2.3 GiB | those whose findings changed |

The fourth column: the npm share of the versions (47 %) times the measured mean npm vulnerabilities document (0.5 KiB gzip) times 96
syncs a day, which rewrite every one of them (measured for npm, above), plus the OCI share (5 %) times its mean (8.6 KiB) times 4
image database updates a day, assuming each rescan rewrites every image's document as `scannedAt` says it would. An installation that
syncs the NuGet advisories too adds the NuGet share in the same way.

### Scaled (derived)

The measured gzip bytes per version of each format (above), times the versions, in the mix of this set (npm 47 %, Ansible 16 %, NuGet
15 %, generic 10 %, Debian 7 %, OCI 5 %, a generic file counted as a version; a mean of 15.2 KiB gzip and 54.4 KiB raw per version);
"distinct" applies the measured share of distinct bytes (95 % gzip, 94 % raw). The second table content-addresses the Ansible entries
without `builtAt` (the set's distinct bytes, 17.4 MiB gzip and 69.4 MiB raw in 22,837 documents, divided by its 2,970 versions and files).

| Public versions | Documents | gzip, every document | gzip, distinct | raw, distinct |
|---:|---:|---:|---:|---:|
| 1,000 | 14,000 | 14.9 MiB | 14.1 MiB | 50.0 MiB |
| 10,000 | 140,000 | 148.8 MiB | 140.9 MiB | 500.4 MiB |
| 100,000 | 1,400,000 | 1.45 GiB | 1.38 GiB | 4.89 GiB |

| Public versions, entries deduplicated | gzip, distinct | raw, distinct |
|---:|---:|---:|
| 1,000 | 5.9 MiB | 23.4 MiB |
| 10,000 | 58.6 MiB | 233.5 MiB |
| 100,000 | 586.5 MiB | 2.28 GiB |

| One format alone | gzip per version (mean) | Versions to 1 GiB | Versions to 10 GiB |
|---|---:|---:|---:|
| Ansible, as served | 70.4 KiB | 14,900 | 149,000 |
| Ansible, entries deduplicated without `builtAt` | 14.9 KiB | 70,400 | 704,000 |
| OCI | 12.2 KiB | 85,600 | 856,000 |
| npm | 5.0 KiB | 208,000 | 2,080,000 |
| Debian | 4.9 KiB | 212,000 | 2,120,000 |
| NuGet | 4.2 KiB | 249,000 | 2,490,000 |
| generic (per file) | 2.1 KiB | 500,000 | 5,000,000 |

In the mix as served, the catalogue passes 1 GiB gzip at about 72,700 public versions and 10 GiB at about 727,000; raw it passes 1 GiB
at about 20,500 and 10 GiB at about 205,000. With the entries deduplicated it passes 1 GiB gzip at about 175,000 versions and 10 GiB
at about 1.75 million; raw 1 GiB at about 43,800. Ansible's documentation entries dominate: 63 % of the gzip bytes as served, 19 % once
they are deduplicated, when README HTML and the set-up snippets weigh as much. A full build of one registration is 14 documents per version: at 100,000 public versions 1.4 million
documents, which at the measured 36 to 45 ms per document is 14 to 17.5 hours for one worker through HTTP.

### The builder in process (measured 2026-11-26, P6)

The builder of P6, run once on the render seed of `make ui-renders` (this checkout's instance of the UI development profile) by
[hack/bastion-catalogue-build](../../hack/bastion-catalogue-build/main.go): a replica of the role worker with `gui` and `docs` on for
every registration, the profile's own quader stopped, the image and malware scanning off. The seed's registration `dmz-berlin` reports a
base URL the profile lists, so it is built. The machine was shared: load average 30 to 45 on 20 cores (an integration suite ran beside it).
A measurement, not a test.

| Run | Units rendered | Documents written | Time of the job (measured) |
|---|---:|---:|---:|
| The first build of `dmz-berlin`, with the renderer built at its start | 8 (7 packages, `upstream/clamav`'s files) | 111 | 1.36 s |
| A reconciliation with nothing changed | 0 | 0 | 0.16 to 0.23 s |
| One package's fingerprint changed (`config-merge`, npm; `acme.network`, Ansible), with the renderer built at the start of that process | 1 | 0 (no byte of a document changed) | 0.61 s and 0.72 s |

**What the seed's public content is (measured):** 7 public packages with 13 public versions (npm, an image, Ansible), the files of
`upstream/clamav`; 111 documents, 100 distinct contents, 86.7 KiB raw and 37.5 KiB gzip, the largest 4.6 KiB. No README and no Ansible
documentation: the seed's public repositories keep their wiki below `public`, so the anonymous caller reads none. Every document was scanned
for the profile's own base URL, the loopback and `/api/v1/`: none holds one.

**What follows (derived):** 1.36 s for 111 documents is at most 12 ms a document with the renderer's construction counted in, against
the 36 to 45 ms over HTTPS of P1 (above): the in-process path is at least three times faster, under a load of the same order. At that
rate one worker renders 100,000 versions' 1.4 million documents in under 4.7 hours and the four workers of a run in under 1.2 hours,
bounded below by the database the handlers read. A reconciliation that finds nothing costs the index, the fingerprints' statement and the
registration's own documents: 0.2 s here; it grows with the packages (the index pages and the fingerprints' rows), not with the documents.
The seed is small; the figures at scale stay derived until a large set is built this way.

### What was not measured

- **The builder's own path.** P6 renders through the management API's handlers in the process, not through HTTPS and the edge; its
  time per document lies below the measured one by an amount not measured here (P6 measured the render seed in process, above). The
  fingerprint pass of the reconciliation did not exist yet.
- **The strip of B.10 and the link rewrite.** The documents are measured as the main installation serves them; the strip removes a few
  members (`origin`, `releasedBy`, triage), so the bytes are slightly high.
- **An OCI rescan.** The profile runs no image scanner (its database is fetched from a public registry); the OCI findings were written by
  SQL as a scan leaves them, and their change at a rescan is derived, not measured. Their grade reads `N/A` (`no_database`).
- **Findings of NuGet**: the profile imports npm advisories only; a NuGet version with findings is as large as an npm one with as many
  (the shape is the format's alike).
- **Helm charts, ClamAV definitions and Ansible roles of a remote**: the seed's few public ones are in the counts; no large set of them
  was generated. A chart's README is a README; a role's argument specs are an entry.
- **`signing/trusted-root.json` and `signing/chain.pem`**: no signing identity in the profile.
- **The real transfer**: the sync times are bytes divided by a rate; no network was in between.

### Proposal for P5 to P7 (not a change of code or spec)

1. **Leave the time members out of the documents** (P6): `builtAt` of an Ansible entry and file, `syncedAt`, `checkedAt` and `scannedAt`
   of a vulnerabilities document belong in one small state document per version or per registration, not in each document. As served
   today every npm vulnerabilities document changes every 15 minutes (measured: 1,400 of 1,400 in 30 minutes) and no Ansible entry
   deduplicates (14,200 distinct of 14,200); without them the entries deduplicate 11 to 1 in this set and the set's catalogue falls from
   42.3 MiB to 17.4 MiB gzip (derived), and a vulnerabilities document changes only when its findings do (measured: 0 of
   1,400 between two syncs). This is the one change the numbers ask for before
   P5's wire is fixed.
2. **"Mirrored whole" holds.** At 100,000 public versions, more than a large company publishes publicly, the catalogue is 1.38 GiB gzip
   (derived), and the initial sync's bytes take 2.5 minutes at 10 MB/s. No document kind needs to be fetched on demand. The candidate,
   should one ever be needed, is the Ansible documentation entry (63 % of the bytes as served); deduplicated it is 19 %.
3. **Store and send each document gzip-compressed** (P5, P7): the documents compress 3.5 to 1 (measured: 149.9 MiB to 42.3 MiB
   distinct), and the GUI sends them to browsers compressed anyway. Kept raw, 100,000 versions are 4.89 GiB, a quarter of the default
   cache (`cache.max_bytes` 20 GiB).
4. **`config.bastion.gui.max_bytes`: 4 GiB of stored (compressed) bytes by default**, a share of `cache.max_bytes` like
   `documents_max_bytes`. It holds about 290,000 public versions of the measured mix as served (derived: 4 GiB / 1.38 GiB × 100,000), about
   700,000 with the entries deduplicated, or 282,000 Ansible versions deduplicated, and leaves 14 GiB of the default cache to artifacts. It is generous by a factor of three over
   100,000 versions even before the dedupe; a catalogue above it raises `QuaderBastionCatalogueOverBound` rather than evicting, as B.2b plans.
5. **The reconciliation compares fingerprints and re-renders only what differs; its interval is 1 hour by default.** A full re-render
   of 100,000 versions is 14 to 17.5 hours for one worker (derived above), so a periodic full render is out; the triggers carry every
   change within the debounce, and the reconciliation only repairs a missed trigger, so an hour bounds how long a missed change stays.
   P6 measures its fingerprint pass on this set (543 packages) and keeps it under a minute. A full build (a new registration, a `reset`)
   renders in parallel: at 8 workers 100,000 versions take about 2 hours by the measured rate.
6. **P5's wire.** The change list in pages of **5,000 entries by default and 10,000 at most** (about 1.0 MiB raw and 0.2 MiB gzip at the
   default page, derived; 280 pages for 100,000 versions); a **batch read of documents** (several paths in one request, up to 8 MiB of
   compressed bytes), because 1.4 million single fetches cost more in round trips than in bytes; and a **bound per document of 16 MiB
   raw**, which an OCI vulnerabilities document reaches at about 18,000 findings (derived: 0.9 KiB per finding, measured). A document
   above the bound is left out and named in the state document, so that the version's page says its findings are not available there.

## The public catalogue's builder (package P6)

W-35's P6, built on 2026-11-26: the main installation builds the public catalogue of every registration whose web interface is on
([spec](../spec/bastion.md#the-builder-of-the-public-catalogue), R-BAS-104 to R-BAS-108; the wire is R-BAS-101 to R-BAS-103). The
Bastion's side (P7) mirrors it through the routes of [bastion_catalogue_api.go](../../internal/api/v1/bastion_catalogue_api.go).

| File | Responsibility |
|---|---|
| [catalogue/builder.go](../../internal/bastionmain/catalogue/builder.go) | `Builder.Run`: per registration the public set, the index, the fingerprints, the units in parallel (four workers), a unit whose malware checks alone changed with what carries them (`renderLists`: its lists, its versions' states, the files whose row moved), one whose versions only have a newer check for vulnerabilities with their states (`renderStates`; `checked` is that part of the fingerprint, `checkStates` renders them after everything else and stops for a run that waits, Q-BAS-44950), the documents of the registration as a whole, `narrowed`, what the public set keeps of the stored one, stored before any render (Q-BAS-167280), then the deletion of what left it (`leftTheSet`) and of gone units; `indexPages` halves a page of an index above it; `tell` hands the losses to `Options.Losses`; drops the catalogue of a registration whose `gui` is off; the sweep; `debContents` joins the pages of a Debian package's files (Q-BAS-151330), `commandOf` the name and the kind a version's set-up is rendered for |
| [catalogue/failure.go](../../internal/bastionmain/catalogue/failure.go) | A unit whose render failed (Q-BAS-182335): `turn` decides whether a run renders it, tries it or lets it wait, `probe` begins an attempt with the read that failed last, `spent` and `leave` leave the attempts after three that ended alike to the next run, `fail` keeps the failure and sets how the unit stands (`Standing`), `withhold` deletes its documents, `lose` takes the failure of a part; `Failure.Next` is the next attempt, which the job asks for (`again` of [wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go)) |
| [catalogue/own.go](../../internal/bastionmain/catalogue/own.go) | The documents of the registration as a whole that could not be read (`part`, a `Subject` of the kind `SubjectPart`): `unread` lets the run go on without one, `ends` ends it at one of `firstParts`, `partFails` keeps the failure as the row `own/…` without a document, `ownStand` takes off those that were read |
| [catalogue/pieces.go](../../internal/bastionmain/catalogue/pieces.go) | `pieces`, the writer of one unit (Q-BAS-166520): `add` takes a document and writes a full piece with `Store.Put`, `hold` keeps a list or an index compressed until `finish`, which writes them with the deletions, the signature objects and the fingerprint in one transaction; a document of the kept bytes, or whose path the grammar does not admit, is not written; `drop` deletes paths ahead of the render. A render adds what a document names before the document. `last` is the highest number of the unit's rows this writer knows: where the store holds a higher one, another builder wrote the unit, and `finish` answers `errOvertaken` with the unit left without a fingerprint |
| [catalogue/render.go](../../internal/bastionmain/catalogue/render.go) | `Renderer` (the seam the composition root fills), the reads of the management API; `reader.list` hands a list on page by page, `listDoc` makes the document of its rows, holds none of them above the bound of a document and leaves the list out |
| [catalogue/hand.go](../../internal/bastionmain/catalogue/hand.go) | The units in hand, which the job's checkpoint names (Q-BAS-182340): `take` and `put` around each render, `rest` when the run's workers have returned, `apart` and `leftBehind` for what an attempt ended at |
| [catalogue/prepare.go](../../internal/bastionmain/catalogue/prepare.go) | `Prepare`: the strip of B.10, the times into the state, the link rewrite of B.13 (a model card's image to its file at the package route, `cardImages`, Q-BAS-568), the quoted places (`cataloguebounds.QuotedText`), whose only change is `mask` (Q-BAS-115920), the signature objects a document names; `PrepareList`: a list's rows keep their check's times, as a generic file's description does (`fileCheckRE` of builder.go) |
| [catalogue/store.go](../../internal/bastionmain/catalogue/store.go) | `Store` and `Reader` and their PostgreSQL implementation `DB`: `Put`, a piece of a unit, which takes the unit's fingerprint, and `Write`, its last one, which both answer the numbers they see (`BastionCatalogueUnitLast`); the numbering, the reset, the change list, the documents (`Documents` by path for the builder; `Batch` in the order of the paths, cut at a byte bound by the statement, Q-BAS-597; what a read holds is charged by its route, `chargeCatalogue` of [bastion_catalogue_api.go](../../internal/api/v1/bastion_catalogue_api.go), in the registration's name, Q-BAS-37540), the fingerprints' statements (`Facts`: the content, the malware checks and the image scans apart; `AdvisorySyncs`: the last sync per ecosystem) |
| [catalogue/cataloguetest](../../internal/bastionmain/catalogue/cataloguetest/memory.go) | the store in memory with the same rules, for the unit tests of the builder and of the routes |
| [wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go) | the area `bastion-catalogue` (worker, all): the job and its task, the trigger, the renderer (a router of the default endpoint's snapshot behind a chain that only resolves the base URL), the registrations with their switches and base URL, the ecosystems of each format (`advisoryEcosystems`) |
| [bastion_catalogue.sql](../../internal/meta/postgres/queries/bastion_catalogue.sql), [00146_bastion_catalogue.sql](../../internal/meta/postgres/migrations/00146_bastion_catalogue.sql) | the tables and their statements ([database.md](database.md#the-bastions-public-catalogue-00146)) |

**A run** (the job `bastion-catalogue`, one at a time in the installation): list the registrations; for one whose `gui` is on and whose
reported base URL `server.additional_base_urls` lists, read `GET /api/v1/formats`, the projects and their repositories (the public set,
without a repository of a path format whose root `children` the anonymous caller is refused: an unlisted one, `listed`, R-GENERIC-018),
`GET /api/v1/packages?include=vulnerabilities` in pages of 100 (the index), and the fingerprints (`BastionCataloguePackageFacts`,
`BastionCatalogueRepositoryFacts`); store what the public set lost, and delete what left it and the units no longer listed; render every package and generic repository whose fingerprint differs from the one it was rendered
at and write what changed, a piece at a time; render and write the registration's own documents; record the state. After
every registration, the versions' states that only take the time of a newer check for vulnerabilities. A
registration whose `gui` is off loses its catalogue; documents no row names go at the end. While the default endpoint's
`auth.anonymous` is `false` (`Options.AnonymousRefused`, read by `anonymousRefused` of the wiring) no registration is built: each one's
catalogue is dropped once and its state records `anonymous_requests_refused` (`stopReason`, `stop`; R-BAS-104, Q-BAS-495).

**The trigger** enqueues the job 5 s after a signal or a change area (R-BAS-105; `catalogueTriggerAreas`, among them
`bastion_configuration`, which a change of a registration's switches raises and which also drops the cached answer of `active`; and
`catalogueTriggerSignals`, among them `bastion_base_url`, which `Contacts.Record` raises after a contact whose statement answers
`base_url_moved`: the Bastion's first contact, or a base URL that changed, Q-BAS-499) while
some registration has a catalogue to build or to drop, and once when its replica starts if `Builder.Drift` finds that the stored states differ from what a run would leave: the
configuration a run reads changes only with a restart (Q-BAS-496). Its answers (`active`, `enqueue`, `drift`) are functions the wiring
fills, so [wire_bastion_catalogue_test.go](../../internal/app/wire_bastion_catalogue_test.go) drives it without a database or a queue.
They list the registrations over the database and the registration service the step was handed (`catalogueRegistrations`), never
over `a.parts`: the comparison runs on the trigger's goroutine while the wiring still writes the later steps' results.

**The catalogue's state** (`state`, `iface.CatalogueStateDocument`, interface version 11): `builtAt`, the time of the last run that
changed a document; `malware`, today's signatures as the anonymous caller reads `GET /api/v1/malware/signatures` without the engine,
the import and `stale` (W-36's P8, R-MAL-042, Q-BAS-490), null while the scanning is off; and `vulnerabilities`, today's database of the
image scanning as the anonymous caller reads `GET /api/v1/vulnerabilities/database` without `syncedAt` and `stale` (R-VULN-052), null
while the image scanning is off. A run that changed no document keeps `builtAt`, so the state is written only when a set, a database or
the bounds changed; the change areas `malware_database` and `malware_settings` start a run, a new vulnerability database waits for the
next run (Q-BAS-491). The Bastion answers the members at `/ui/data/v1/malware/signatures` and `/ui/data/v1/vulnerabilities/database`
(Q-BAS-492).

**The formats** (`formats`, `iface.CatalogueFormatsDocument`, interface version 30, Q-BAS-590): `FormatsDocument` of
[formats.go](../../internal/bastionmain/catalogue/formats.go) narrows the `GET /api/v1/formats` the run reads anyway to what a
visitor's page reads (key, name, classes, clients, pattern subject, package names, system only, namespaces, signature kinds, scanned,
wiki), in the answer's order; `wholeRegistration` writes it with the indexes. The Bastion's reader serves it always, and the application's
`BastionFormatCatalog` reads it once per page load: a new format or client reaches a Bastion's pages without a change of the Bastion.

**The renderer** runs every read through the management API's handlers as the anonymous caller of the default endpoint: an
`http.Request` from `127.0.0.1` with `X-Forwarded-Proto` and `X-Forwarded-Host` of the Bastion's base URL, which the renderer's own
resolver (trusting only the loopback) turns into the response base URL, so every link a handler renders is the Bastion's. It never
passes the edge chain of a listener: no rate limit, no request log, no usage record. Each read is marked with
`caller.WithKeptAnswer`, so a handler computes its answer now. On a worker the areas `packages-api` and `vuln-api`
are built for it; it is built at the first run.

The builder reads a registration's stored switches (since E8, `PATCH /api/v1/bastions/{name}` with `switches.gui` and `switches.docs`);
the tests and the measurement below may set them through `app.Options.BastionSwitches` instead.

**Tests** (tier, time, data):

| Test | Tier | Time | Data |
|---|---|---|---|
| `TestR_BAS_104_TheBuilderRendersEveryDocumentOnTheBastionsBase`, `TestR_BAS_104_TheBaseURLIsAnEntryOfTheAdditionalBaseURLs`, `TestR_BAS_106_NoDocumentNamesAnInternalIdentityOrTheMainInstallation`, `TestR_BAS_103_NoDocumentCarriesATimeOfItsCheck`, `TestR_BAS_105_TheReconciliationRendersOnlyWhatChanged`, `TestR_BAS_105_ANewerCheckForVulnerabilitiesMovesTheVersionsState`, `TestR_BAS_105_ARunThatWaitsEndsTheStatesOfNewerChecks`, `TestR_BAS_105_AUnitIsWrittenInPieces`, `TestR_BAS_105_AUnitWhoseWritesEndedIsRenderedAgain`, `TestR_BAS_105_AUnitAnotherBuilderWroteHasNoFingerprint`, `TestR_BAS_105_AnIndexPageIsWithinTheBoundOfADocument`, `TestR_BAS_105_LossesAreCounted`, `TestR_BAS_105_WhatIsGoneIsDeletedBeforeARender`, `TestR_BAS_105_ARepositoryNoLongerPublicLeavesTheCatalogueFirst`, `TestR_BAS_102_TheSwitchesDecideWhatIsBuilt`, `TestR_BAS_107_LinksAreTheBastionsAndItsDataPath`, `TestR_BAS_108_ACatalogueBuiltAgainAnswersReset`, `TestR_MAL_042_TheStateCarriesTodaysSignaturesAndNothingOfTheInstallation` ([internal/bastionmain/catalogue](../../internal/bastionmain/catalogue)) | unit, a fake management API and the store in memory | 1 s for the package | up to ten npm packages, one generic file, bytes |
| `TestR_BAS_101_TheCatalogueRoutesServeTheKeptDocuments`, `TestR_BAS_101_TheBatchStopsAtItsBound`, `TestR_BAS_101_TheBatchReadsNoMoreThanItAnswers`, `TestR_BAS_101_AReadOfDocumentsIsChargedBeforeItReads`, `TestR_BAS_102_TheCatalogueRoutesAnswerByTheSwitches` (`internal/api/v1`) | unit, the handlers in process | milliseconds each | up to four documents of bytes |
| `TestR_BAS_101_TheBatchReadCutsInTheDatabase` ([test/integration/bastion](../../test/integration/bastion/catalogue_test.go)) | integration, the store alone on PostgreSQL, no replica | 1.8 s, nearly all of it the test's database | five documents of 200 to 500 bytes |
| `TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch` ([test/integration/bastion](../../test/integration/bastion/catalogue_test.go)) | integration, the role all on the stack | about 20 s with the world's set-up (measured 2026-11-30) | two npm packages and a NuGet package of bytes |

The integration test adds about 20 s to the area `bastion`, a constant: it is no format's case, and a new format adds nothing to it.

### The catalogue of the project view

W-40's P1, built on 2026-11-27 ([spec](../spec/bastion.md#the-catalogue-of-the-project-view-the-interface-version-12), R-BAS-130,
R-BAS-131; interface version 12): what the Bastion's project view reads, all of it in [builder.go](../../internal/bastionmain/catalogue/builder.go).

| Document | Path | Read by the builder | Built |
|---|---|---|---|
| A repository's description | member `description` of `iface.CatalogueRepository` in the public set, links rewritten as text | `GET /api/v1/projects/<p>/repositories` (`publicSet`) | always |
| A project's index | `projects/<p>/index/<n>` (kind `projectIndex`) | `GET /api/v1/packages?include=vulnerabilities&project=<p>` | every project of the public set (`scopedIndexes`) |
| A repository's index | `repositories/<p>/<r>/index/<n>` (kind `repositoryIndex`) | `GET /api/v1/packages?include=vulnerabilities&repository=<p>/<r>` | every repository of the public set while `hideRepositories` is off |
| An image's list by content | `packages/<id>/images` (kind `packageImages`) | `GET /api/v1/packages/<id>/versions?group=content&include=kind` | every OCI package (`images`, `listsByContent`) |
| A package's set-up without a version | `setup/<p>/<r>/<client>/<id>` | the client set-up with `package` and no `version` | every OCI package, per public holder and client (`setups` with an empty version) |
| A version's set-up in every holder | `setup/<p>/<r>/<client>/<id>/<v>` | as before | every public repository the version's document names (`holders`, `setups`) |

The indexes are documents of the registration as a whole (unit `""`, rendered by `wholeRegistration` at every run and written only where
their bytes changed); the images list and the set-ups belong to the package's unit. An empty list is the page `{"items":[]}`. The switch
`hideRepositories` (`Registration.HideRepositories`, read by `catalogueRegistrations` of the wiring from the stored row or
`app.Options.BastionSwitches`) is part of the salt; while it is on, `scopedIndexes` builds no repository's index (the run deletes the ones
before) and `build` leaves `Rewrite.PublicRegistries` empty, so every `upstreamUrl` and `fetchedFrom` is `null`.

**Measured on 2026-11-27** on the UI profile's render seed (instance 6, `make ui-renders`, then the tables `bastion_catalogue` and
`bastion_catalogue_document` read by SQL; two registrations with `gui` on, figures per registration: 20 public packages, 34 versions, 8 public repositories in 2 projects, one
image of 3 tags on 2 manifests, no version in two public repositories):

| Kind | Documents | Compressed | Per document |
|---|---|---|---|
| `projectIndex` | 2 | 2,381 B | 2,344 B for the project of 20 packages, 37 B for the empty page of the project that holds only the ClamAV definitions |
| `repositoryIndex` | 8 | 4,028 B | 482 to 1,024 B for a repository with packages, 37 B for an empty page (a generic repository, ClamAV without definitions, a remote with nothing cached) |
| `packageImages` | 1 | 593 B | 593 B |
| `setup/<p>/<r>/<c>/<id>` (OCI, three clients) | 3 | 876 B | 292 B |
| The additions together | 14 | 7,878 B | 232 B per version of this seed |
| The whole catalogue | 371 | 162,722 B (158.9 KiB) | 4.7 KiB per version |

The additions are 4.8 % of this seed's catalogue: with 1.7 versions per package and 8 repositories for 20 packages, the indexes, a cost per
scope, weigh more than in a catalogue of many versions per package, for which W-40's section 2.2 derives about 1 % *(derived)*. A version in
a further public repository adds its clients' set-ups (447 B each measured here); the seed has none, so that share is derived only. The
reader's memory for the scoped indexes is [the project view at the Bastion](#the-project-view-at-the-bastion)'s, derived and not measured.

Tests (tier, time, data): `TestR_BAS_130_TheCatalogueHoldsAProjectsAndARepositorysIndex`, `TestR_BAS_130_EveryHolderHasItsSetUp` and
`TestR_BAS_131_HiddenRepositoriesBuildNoRepositoryIndexAndNameNoUpstream` ([project_view_test.go](../../internal/bastionmain/catalogue/project_view_test.go),
unit, a fake management API of one project, about 0.1 s together, bytes); the path forms in
`TestR_BAS_103_TheCataloguePathGrammarRoundTrips` and the switch in `TestR_BAS_093_TheConfigurationTravelsWholeAndItsRulesHold`
(`internal/bastion/iface`, milliseconds); `TestR_BAS_131_TheSwitchHideRepositoriesIsReadAndPatched` (`internal/api/v1`, microseconds);
the switch's store in `TestR_BAS_093_TheConfigurationLivesOnTheRegistration` (area `bastionreg`) and the indexes and the switch at the
builder in `TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch` (area `bastion`, two runs of the builder more).

### The project view at the Bastion

W-40's P2, built on 2026-11-27 (R-BAS-112, R-BAS-113, R-BAS-118, R-BAS-131's Bastion's part, R-BAS-132): what a replica does with P1's
documents. The application's pages are W-40's P5, below.

| Where | What |
|---|---|
| [catalogue/index.go](../../internal/bastion/catalogue/index.go) | `indexesOf`: the catalogue's own index and `scopedIndexes` (a project's by its key, a repository's by its qualified name), each from its pages through `indexOf`; a page document is read and parsed once whichever index names it, an index whose pages are unchanged is the served one's |
| [catalogue/reader.go](../../internal/bastion/catalogue/reader.go) | `searchIndex` (Q-BAS-507: one repository its own index, a project, or one repository while hidden, the project's filtered, otherwise the catalogue's own), `shown` (a scope's entry only while the catalogue's own index shows its package), `shows` for `projectIndex` and `repositoryIndex`, `State().HideRepositories`, the scopes' pages and the switch in `Packages()`'s revision |
| [catalogue/catalogue.go](../../internal/bastion/catalogue/catalogue.go), [state.go](../../internal/bastion/catalogue/state.go) | the switch in `switches` and `hidden()` (the configuration's once decided, else the stored state's), the snapshot's `hide` overlaid by `served()` at once, the record's `hideRepositories` |
| [gui/data.go](../../internal/bastion/gui/data.go) | `state.hideRepositories`; `repositories` with `description`, `404` while hidden; `repositories/<p>/<r>` (`repository`, `repositoryPath`), `{name, format}` alone while hidden |
| [gui/page/address.go](../../internal/bastion/gui/page/address.go) | the kinds `Project` (`projects/<p>`), `Repositories`, `Repository` (`…/repositories/<key>` and `…/files`); `Files` is a path below the root |
| [gui/seo.go](../../internal/bastion/gui/seo.go) | `repositoriesPage`, `repositoryPage` (the files' root where `Files()` holds it, else the index's packages, Q-BAS-509), `projectRoute`, `projectTrail`, `repositoryTrail` (W-40's D20, Q-BAS-510), the hidden mode through `hidden()` |
| [gui/crawl.go](../../internal/bastion/gui/crawl.go) | `repositoryPages` and the projects' repositories in the sitemap while shown, `lastmod` from a sorted search of one repository; the switch in the set's revision |

Memory *(derived, not measured)*: each scope's index keeps its parsed summaries (about 0.93 KiB raw each, W-40's section 2.2); a scope
whose page is the same bytes as another's (a project of one repository) shares its entries, since pages are parsed by their SHA-256.

Tests (tier, time, data): `TestR_BAS_130_TheSearchReadsTheNarrowestIndex` and `TestR_BAS_131_TheReaderHidesTheRepositoryIndexes`
([project_view_test.go](../../internal/bastion/catalogue/project_view_test.go), unit against `maintest`, 0.04 s and 0.03 s, three pages
of a few hundred bytes); `TestR_BAS_118_TheDataOfTheProjectView` ([gui_test.go](../../internal/bastion/gui/gui_test.go)) and
`TestR_BAS_132_ACrawlerReadsTheProjectView`, `TestR_BAS_132_HiddenRepositoriesHaveNoPage`
([project_view_test.go](../../internal/bastion/gui/project_view_test.go)), unit, microseconds to 0.01 s, the reader in memory; the
sitemap's new addresses in `TestR_BAS_122_RobotsAndTheSitemapAtTheHostsRoot`; three more reads in `walkWebInterface` (area `bastion`).

**The application's pages** (W-40's P5, built on 2026-11-27, [api-and-ui.md](../spec/api-and-ui.md) R-UI-273, R-UI-274) read these
answers in `web/src/bastion/`:

| Where | What |
|---|---|
| [app.routes.ts](../../web/src/bastion/app.routes.ts) | `projectDefault` (`/projects/<p>` to its repositories or, hidden, its packages), `repositoriesShown`, `repositoryShown` (hidden: only a generic repository's root); each waits for the state's first answer (`BastionStateStore.ready`) |
| [data/state.ts](../../web/src/bastion/data/state.ts), [app.config.ts](../../web/src/bastion/app.config.ts) | `repositoriesShown` from the state's `hideRepositories`, bound to the views' `REPOSITORIES_SHOWN` |
| [data/repositories.ts](../../web/src/bastion/data/repositories.ts) | `BastionRepositories`: the list (`repositories`) and one repository (`repositories/<p>/<r>`, 404 as null), each read shared for 5 s |
| [data/reads.ts](../../web/src/bastion/data/reads.ts) | `versions` with `group=content` from `packages/<id>/images` and a `repository` narrowed in the browser; `get` of a package without a version from `setup/<p>/<r>/<c>/<id>` (the pull by digest) |
| [data/trail.ts](../../web/src/bastion/data/trail.ts), [app.ts](../../web/src/bastion/app.ts) | `BastionTrail`: each page binds its steps (`projectTrail`, `repositoryTrail`, `packageTrail`), the shell draws them as the main installation's `nav.breadcrumbs`; a page's steps leave with it |
| [pages/](../../web/src/bastion/pages/) | `StartPage` (the table of projects), `BastionProjectHead` (head and tabs), `ProjectRepositoriesPage`, `RepositoryPage` (by format, composing `views/repositories/`), `BastionRepositoryHead` (also the files' head), `SetupPage` (the single repository, the tower in its picture) |

Tests: [project-view.spec.ts](../../web/src/bastion/project-view.spec.ts) (Vitest, the application's routes and providers against the
HTTP testing backend, about a second, answers of tens of bytes); two states in
[bastion.states.spec.ts](../../web/src/bastion/bastion.states.spec.ts); the renders `bastion-start-empty`, `bastion-project-repositories`,
`bastion-repository-*` and `bastion-hidden-*` of [bastion-gui.ts](../../web/e2e/renders/bastion-gui.ts).

## The public catalogue at the Bastion (package P7)

W-35's P7, built on 2026-11-26: a Bastion replica mirrors its registration's catalogue and serves the web interface's reads from it alone
([spec](../spec/bastion.md#the-public-catalogue-at-the-bastion), R-BAS-109 to R-BAS-113; the security perspective is
[security/bastion.md](../security/bastion.md#the-public-catalogue-at-the-bastion)). The pages are [P9's](#the-web-interface-package-p9); this package is what they read.

| File | Responsibility |
|---|---|
| [catalogue/catalogue.go](../../internal/bastion/catalogue/catalogue.go) | `Catalogue`, `Options`, the `Source`, `Store` and `Lease` interfaces; the loop (`Run`, `Tick`), the switches (`SetSwitches`, decided or the stored state's), the feed's hooks (`Feed`: a round at once and 8 s later) |
| [catalogue/sync.go](../../internal/bastion/catalogue/sync.go) | a round: the public set first (hides at once), the change list to its end (a `reset` into a state of its own), the batch reads of the documents the store does not hold, verified; the shards and the state record (`persist`); the start (`Load`), the follower's take, the deletion of the tree with `gui` off, the sweep of unnamed documents |
| [catalogue/state.go](../../internal/bastion/catalogue/state.go) | the snapshot (256 shards of path → document, copied on write per shard), the state record and the shard documents, the verification (`open`) |
| [catalogue/index.go](../../internal/bastion/catalogue/index.go) | the index from the pages `index/<n>` (parsed once per page document), what a package shows (`visible`, `wiki`), the match and the relevance of a search |
| [catalogue/reader.go](../../internal/bastion/catalogue/reader.go) | `Reader`: `State`, `ConfirmedAt`, `PublicSet`, `Search`, `Package`, `Lookup` (by name, then key; P9), `Versions`, `Document` (verified on every read, a failure fetched again) |
| [mainclient/catalogue.go](../../internal/bastion/mainclient/catalogue.go) | the client's three reads of the routes, every body through `CatalogueReader` of the throughput, no slot; `KindCatalogue` |
| [cache/catalogue.go](../../internal/bastion/cache/catalogue.go) | the catalogue's tree of the cache backend: documents by address, the signed state record, the sealed names with a cache key, the listing; the share comes off the artifacts' limit in `limits` |
| [maintest/catalogue.go](../../internal/bastion/maintest/catalogue.go) | the fake main installation's catalogue with the builder's rules (numbers from the clock, `reset` outside the range, deleted paths left out from 0, missing frames, the batch's bound) and a frame that does not verify |

**What runs.** The server builds the catalogue in `wireCatalogue` over the raw client (not the link's guard: the sync's failures decide no
reachability), the cache and, with the bucket backend, the shared state's lease; the holder's `Watch` hands it the switches, the link's
`OnFeed` the feed's entries. `Start` calls `Load` after the stored configuration and before the client listener binds; the loop runs beside
the cache's sweeper and stops with it, before the drain. Every handshake reports `Quader-Bastion-Catalogue-Kept` (the bucket backend or
`bastion.cache.volume.persistent`, which the chart renders from `cacheVolume.type`).

**Configuration** (`bastion.gui`): `poll_interval` 10 s, `max_bytes` 4 GiB (a share of `cache.max_bytes`, reserved: the artifacts get
`max_bytes − documents_max_bytes − gui.max_bytes`, which must hold one `max_object_bytes`), `docs_index_max_bytes` 128 MiB (the memory of
the documentation index, Q-BAS-44960), `stale_after` 1 h. The dev profile's Bastions
set `gui.max_bytes` to 128 MiB of their 1 GiB cache ([bastion-chart-common.yaml](../../deploy/dev/bastion-chart-common.yaml)), the
measurement's attack to 256 MiB of 2 GiB.

**Tests** (tier, time, data):

| Test | Tier | Time | Data |
|---|---|---|---|
| `TestR_BAS_109_ARoundMirrorsTheCatalogueAndReadsOnlyWhatChanged`, `…_AResetKeepsTheOldStateServedUntilTheNewOneIsComplete`, `…_AReplicaOfASharedStoreTakesTheStateAnotherWrote`, `TestR_BAS_111_AStoredStateIsServedAfterARestartWithItsAge`, `TestR_BAS_112_TheFeedHooksHideAndResyncWithoutWaitingForThePoll`, `TestR_BAS_112_DocsOffHidesTheDocumentationAtOnce`, `TestR_BAS_113_AnIntegrityFailureIsFetchedAgain` ([internal/bastion/catalogue](../../internal/bastion/catalogue/catalogue_test.go)) | unit, against `maintest`'s catalogue, the real client and a volume cache | 0.5 s for the package (1.8 s under `-race`) | two packages of three versions, documents of tens of bytes |
| `TestR_BAS_109_TheCatalogueReadsArePacedInTheirClassAndTakeNoSlot` (`internal/bastion/mainclient`) | unit | 0.02 s | two documents |
| `TestR_BAS_110_TheCatalogueTreeIsSignedSealedAndNeverSwept` (`internal/bastion/cache`) | unit, plain and sealed | 0.02 s | one document of 40 bytes, an artifact of 8 KiB |
| `TestR_BAS_031_ACacheWithoutRoomForOneLargestObjectIsRefused` (`internal/config`), `TestR_BAS_030_TheSpoolFitsTheTemporaryVolume` and `TestR_BAS_111_TheChartSaysWhetherTheCacheVolumeOutlivesItsPod` (`test/chart`) | unit and chart render | milliseconds; four renders | none |
| `QuaderBastionCatalogueStale`, `…Missing`, `…OverBound` in [rules_test.yaml](../../deploy/helm/quader-bastion/tests/rules_test.yaml) | promtool | under a second with the other rules | series |
| `TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut` ([test/integration/bastion](../../test/integration/bastion/catalogue_sync_test.go)) | integration, the role all with the builder, a Bastion on a bucket and one on a volume | 18 s with the world's set-up (measured 2026-11-26) | two npm packages of bytes |

The integration test adds about 18 s to the area `bastion`, a constant: it is no format's case. Its waits are the builder's (a publish
reached both Bastions after 2.1 s with a poll of 2 s; a project lowered to private was gone from both after 7 s, the follow-up round 8 s
after the feed's entry), and the cut of the link (one failed round per Bastion and 2.5 s more).

## The web interface (package P9)

W-35's P9, built on 2026-11-26: the Bastion serves a read-only web interface to anonymous visitors from the catalogue P7 mirrors
([spec](../spec/bastion.md#the-bastions-web-interface), R-BAS-116 to R-BAS-118; the security perspective is
[security/bastion.md](../security/bastion.md#the-web-interface)). The application itself is `web/src/bastion` ([web-ui.md](web-ui.md)).

| File | Responsibility |
|---|---|
| [gui/gui.go](../../internal/bastion/gui/gui.go) | `Handler`, `Options` (with the Bastion's `BaseURL`; `Theme`, the configuration's theme every page shows from its first paint through `webui.Options.Theme`, and `Locale`, its language for an address without one, R-BAS-117, R-BAS-128), `New`, `Owns` (`/`, `/ui`, `/ui/…`, `/robots.txt`, `/sitemap.xml`, `/sitemap/…`), `Bundle` (the embedded `dist/`); the order of a request: the headers, the guard (`Blocked`, then `Page` for a `GET` or `HEAD` of the application or `Request` for everything else, `pageRequest`, Q-BAS-525; a page's address refused is `refusal.go`'s page), the method (`405`), the disable (`503`), `robots.txt` (also while off), the state (off `404`, not ready `503` for the data and for a page through `webui.Options.Page`), the sitemap, the redirects, the data (with `X-Robots-Tag: noindex`), the bundle through `webui.Handler`; the problems of type `about:blank` |
| [gui/seo.go](../../internal/bastion/gui/seo.go) | `fill`, the bundle handler's `Page` hook (R-BAS-121): the address through `page.Parse`, the documents it reads (the summary from `Lookup`, the version, the README, the documentation tree, the first page of `Versions`; a generic repository's folder listing or file description for the kind `Files`, Q-BAS-483; `Files()` for the start's and a project list's links to the repositories with files, `fileRepositories`, Q-BAS-498; a project's repositories and a repository's page, R-BAS-132), decoded into the members every format has, a model's commit named by its row's refs and date (`versionName`, Q-BAS-569); the status (`404` for what the catalogue does not show), the canonical address and the alternates on `BaseURL`, JSON-LD |
| [gui/crawl.go](../../internal/bastion/gui/crawl.go) | `robots.txt` (on, off, undecided) and the sitemap (R-BAS-122): the set of addresses from `Reader.Packages()` and `Reader.Files()` (the roots of the repositories' files, Q-BAS-498), kept per revision of both with each file gzip-compressed once; [crawl_docs.go](../../internal/bastion/gui/crawl_docs.go) lists the documentation's pages from `Reader.DocEntries()` while `docs` is on (W-35's P11) |
| [gui/refusal.go](../../internal/bastion/gui/refusal.go) | `pageLocale` (whether a refused request asks for a page, and in which language: the address's, else by `webui.Choose` as the redirect) and `refusalPage`, the `429` page of R-BAS-123, in the installation's theme ([page/refusal.go](../../internal/bastion/gui/page/refusal.go) holds both palettes) |
| [gui/rebase.go](../../internal/bastion/gui/rebase.go) | `rebased`, the reader `New` wraps the catalogue in (R-BAS-135): where the catalogue was rendered on another base URL than `Options.BaseURL` (`Reader.RenderedOn`, the state document's `baseUrl`, which [catalogue/origin.go](../../internal/bastion/catalogue/origin.go) reads once per state document), every document, summary, version, description and documentation hit it hands out carries the replica's own (`replaceOrigin`, whole origins only) except in the texts quoted from a package's file (`rebaseDocument`, `cataloguebounds.QuotedText`; R-BAS-107), with the SHA-256 and gzip of the bytes served; the sitemap's lists pass as they are |
| [gui/page/](../../internal/bastion/gui/page) | pure: the address grammar of the application's routes (`Parse`, `Route`, `URL`), the texts in both languages (`TextsOf`, the application's words), the `Renderer` of the head, the text and the refusal's page (html/template, JSON-LD through an encoder that escapes `<`) |
| [gui/data.go](../../internal/bastion/gui/data.go) | the data below `/ui/data/v1/`: `state` (with the configuration's form of a time and theme, `Options.TimeFormat`, `Options.Theme`), `legal`, `projects` (`PublicSet` with the projects' names), `files`, `repositories` (the public set's repositories with format, class and description, R-BAS-129; `404` while hidden) and `repositories/<p>/<r>` (R-BAS-132), `packages` (the reader's `Search`), `packages/lookup` (`Lookup`), `packages/<id>/versions` (`Versions`; `404` for a list the catalogue left out, `ErrNotHeld`), every other document by its path in the grammar's one spelling (`canonical`); ETag, `304`, the stored gzip |
| [gui/badges.go](../../internal/bastion/gui/badges.go) | a status badge below the data root (api-and-ui.md R-API-087), dispatched before the state's `404`: the states from the repository's index entry (`Lookup`, then a `Search` of the one repository), a version's documents or a file's description, kept per address until the next round (`confirmedAt`; an address the catalogue cannot hold, `badgeAddr.holdable`, is "not found" and not kept), the pictures per state; off and not ready answer the "not found" picture; `badgeVouched` withholds green while stale |
| [gui/dist/](../../internal/bastion/gui/dist) | the committed placeholder `index.html` (with the two slots of R-BAS-121, so a binary without the web build still writes a page's head); `npm run build:embed` adds `en/` and `de/` of the project `bastion-gui` (git ignores them) |
| [server/server.go](../../internal/bastion/server/server.go) | `newGUI` over the catalogue, the legal pages, the guard, the configuration's flood figures (the class `gui` and the anonymous class, for the RateLimit fields) and its `display` (`timeFormat`, `theme`); `clientHandler`'s dispatcher in front of the engine |

**What runs.** Nothing of its own: every answer is computed in the request from `Server.Catalogue()` and `Server.Legal()`. The archtest rule
`CheckBastionGUIImports` keeps `mainclient`, `handover` and `engine` out of the package's closure; the engine's `MarkQuiet` reaches it as a
function of its options.

**Tests** (tier, time, data):

| Test | Tier | Time | Data |
|---|---|---|---|
| `TestR_BAS_116_EveryAddressReadsOnlyAndAnswersAnUnsafeMethod405`, `…_TheBundleIsTheBastionsOwnAndBuildsWithoutTheWebBuild`, `TestR_BAS_117_EveryAnswerCarriesTheHeadersAndNoCookie`, `…_TheStateDecidesOffNotReadyAndServing`, `…_EveryRequestCountsInTheClassGui`, `TestR_BAS_118_TheDataAreTheMainInstallationsShapesFromTheCatalogue` ([internal/bastion/gui](../../internal/bastion/gui/gui_test.go)) | unit, a reader in memory and a bundle of three files per locale | 0.3 s for the package | documents of tens of bytes |
| `TestR_BAS_116_TheWebInterfaceIsMountedBeforeTheEngineAndNeverReachesTheMainInstallation` ([internal/bastion/server](../../internal/bastion/server/gui_test.go)) | unit, the whole replica against `maintest` | 0.3 s | one npm package, four documents |
| `TestR_BAS_113_TheLookupFindsAPublicPackageByItsFormatAndName` (`internal/bastion/catalogue`) | unit | 0.05 s | two packages |
| `TestR_BAS_121_APagesHeadAndTextComeFromTheCatalogue`, `TestR_BAS_122_RobotsAndTheSitemapAtTheHostsRoot`, `TestR_BAS_123_APageOverTheLimitIsAPageInTheBastionsShape` ([seo_test.go](../../internal/bastion/gui/seo_test.go); W-35's P10) | unit, the reader in memory and a build whose `index.html` holds the slots | 0.01 s, 0.14 s (the split writes 50,002 addresses of 25,001 tiny entries), microseconds | documents of tens of bytes |
| `TestR_BAS_121_TheAddressGrammarIsTheApplicationsRoutes` ([page_test.go](../../internal/bastion/gui/page/page_test.go)) | unit, pure | microseconds | — |
| `TestR_BAS_123_TheRefusalPageDrawsTheBastionsMarkAsTheGeneratorWritesIt` ([refusal_test.go](../../internal/bastion/gui/page/refusal_test.go); Q-UI-1617) | unit: the refusal page's tower and colours against `web/src/bastion/public/favicon.svg`, which `web/scripts/brand-logo.mjs` writes | milliseconds | one SVG of under a kilobyte |
| `TestR_BAS_122_PackagesListsThePublicPackagesUnderARevision` (`internal/bastion/catalogue`) | unit | 0.04 s | two packages |
| `CheckBastionGUIImports` in `TestBastionImportAllowlist` and `TestRealTree` (`internal/archtest`) | architecture | milliseconds; the real tree with the others | — |
| `walkWebInterface` in `TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut` ([test/integration/bastion](../../test/integration/bastion/catalogue_sync_test.go)) | integration, eight addresses of the web interface through the client listener, scanned for the main installation, then the version page's download link (`downloadFromVersionPage`, R-BAS-107) without a credential | about 0.1 s inside the existing world (the case ran 20.6 s, measured 2026-11-26) | the case's npm package of bytes |
| `crawlWebInterface` in the same case (W-35's P10) | integration, `robots.txt`, the sitemap's index and file and the package's page as a crawler reads them, scanned for the main installation; the double in front of the main installation records nothing but the Bastion's interface operations meanwhile | about 0.1 s inside the existing world (the case ran 17.8 s, measured 2026-11-26) | the same package |
| `TestR_BAS_116_TheEmbeddedBundleCarriesItsNotices` (`internal/bastion/gui`) | unit on the embedded build; the web job of CI runs it with `make web-embed-test` (report in `test-web`), elsewhere skipped on the placeholder | 0.05 s | the bundle's scripts |
| [bastion.spec.ts](../../web/src/bastion/bastion.spec.ts) (`R-UI-227 …`, `R-UI-228 …`, `R-UI-229 …`) | Vitest, the application against the HTTP testing backend; the language's menu and the mode's toggle on a system the case changes | about a second | answers of tens of bytes |
| [search-engines.spec.ts](../../web/src/bastion/search-engines.spec.ts) (`R-UI-231 …`, `R-BAS-121 …`; W-35's P10) | Vitest: the routes' titles, the templates read as text, one download link rendered | milliseconds (three cases) | — |
| `R-UI-228 R-BAS-119 the Bastion bundle check …` ([lint-rules.test.mjs](../../web/scripts/lint-rules.test.mjs)) | node:test on a metafile of its own | milliseconds | — |

The application itself (`web/src/bastion`) is [web-ui.md](web-ui.md#the-bastions-application)'s. **What the web stage of CI gains:**
`make web-embed` builds the second application (measured 2026-11-26 on the development machine: 4.5 s for both locales of the
Bastion beside 10.8 s of the main installation's, the metafile check under a second), `make web-i18n-check` extracts it too (3.2 s),
and `make web-test` runs its cases (nine, and two of `refs.spec.ts`, about 1 s); `make ui-states` (the job ui-layout-fixtures) measures seven states of its pages at two widths in about 3.5 s (eight since P11: a collection with its documentation switched off, 5.4 s for the file, measured 2026-11-26).
**What the renders gain (W-35's P9b, measured 2026-11-26 on the development machine under a load of 30 to 45):** every part of the job ui-layout starts
the profile's Bastion (`bastion.sh`: the Bastion's application alone in 6.5 s, a second binary from the build cache, the registration, the
handshake), and the setup waits for one run of the builder after the seed and the Bastion's next round; the fourteen screens `bastion-*`
(234 pictures in each language) rendered in 1.3 to 1.5 min with three workers, spread over the five parts by their places. Not measured: the
same on the runner, and the seconds of the setup's wait alone.

## The documentation of the web interface (package P11)

W-35's P11, built on 2026-11-26 ([spec](../spec/bastion.md#the-documentation-of-the-bastions-web-interface), R-BAS-124 to R-BAS-126,
[api-and-ui.md](../spec/api-and-ui.md) R-UI-232; the security perspective is
[security/bastion.md](../security/bastion.md#the-web-interface)). The README, an Ansible collection's documentation and a Debian
package's changelog reach a Bastion's pages while its switch `docs` is on and the repository's wiki is public; since LO-51 also a
Terraform provider's index and pages and a module's submodules and examples (Q-BAS-584), each version's in a unit of its own that renders
only when its set changes (Q-BAS-586), and the package search finds a provider by a resource of its newest version's index (Q-BAS-585).

```mermaid
flowchart LR
  F["BastionCatalogueTerraformDocFacts<br/>per version: set head, views"] -->|fingerprint moved| U["unit tfdocs/&lt;package&gt;/&lt;version&gt;<br/>versionDocs, after the packages"]
  U --> V["version document<br/>metadata.providerDocs / moduleDocs"]
  V -->|announces| B["terraformDocs"]
  B --> I["…/provider-docs (index)"]
  B --> P["…/provider-docs/&lt;kind&gt;/&lt;slug&gt; per page"]
  B --> M["…/module-views/&lt;kind&gt;/&lt;name&gt; per view"]
  I -->|newest version| N["replica: names of resources and data sources"]
  N --> S["package search: whole name, ranked last"]
```

| File | Responsibility |
|---|---|
| [bastionmain/catalogue/builder.go](../../internal/bastionmain/catalogue/builder.go) | `publicWiki` (a holder of the public set with a public wiki), `announcesDocs` (the tree is asked for only where the version carries `metadata.docs`, Q-BAS-574), `versionDocs` (the unit `tfdocs/<package>/<version>` of a Terraform version's documentation, rendered by its own fingerprint after the packages by `runUnits`, Q-BAS-586) and `terraformDocs` (a provider's index, which keeps its `builtAt`, and its pages, a module's views, by `metadata.providerDocs` and `metadata.moduleDocs`, Q-BAS-584), `withoutWiki` (`hasReadme` false, no `metadata.docs`, `metadata.providerDocs` or `metadata.moduleDocs`), `searchWords` and `TreeWithSearchWords` (each entry's `searchWords`), `SearchWords` (lower case, sorted, without a word another begins); the salt with `Options.DocsPolicy`; revision `catalogue/16` |
| [bastionmain/catalogue/store.go](../../internal/bastionmain/catalogue/store.go) | `DocSearchWords`: the statement `BastionCatalogueDocSearchWords` (the vector's lexemes and the search text's words, one per version, Q-BAS-418); `TerraformDocFacts`: the statement `BastionCatalogueTerraformDocFacts` (per Terraform version its provider set's head and its views' paths and stored sizes, Q-BAS-586) |
| [app/wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go) | `docsPolicy`: `readme.Version` and `docgen.MarkupVersion` |
| [bastion/catalogue/docs.go](../../internal/bastion/catalogue/docs.go) | the index of the documentation (`docsOf`, built in `sync` and `take` from the trees of the index's `latestVersion`, a tree parsed once by its SHA-256; `admit` takes the smallest first up to `gui.docs_index_max_bytes` by the estimate `weigh`, Q-BAS-44960), `SearchDocs` (R-ANS-058's rule and order: the sorted word list's range of the rarest query word, `hitMatches` on its entries, the best
`limit+1` in a bounded heap), `DocEntries` (the sitemap's source for P10), `DocHit`; `parseProviderIndex` and `namedBy` (a provider's resources and data sources of its newest index, which `Search` of reader.go matches whole, Q-BAS-585) |
| [bastion/gui/crawl_docs.go](../../internal/bastion/gui/crawl_docs.go) | the sitemap's documentation entries: `docsByPackage` from `DocEntries`, `docRoutes` each entry's canonical address in the project its tree was read from |
| [bastion/gui/data.go](../../internal/bastion/gui/data.go) | `search/documentation`; a Debian package's contents without its changelog and copyright while `docs` is off (`withoutDocumentation`); `malware/signatures` and `vulnerabilities/database` from the catalogue's state (`iface.CatalogueStateDocument`, W-36's P8, R-MAL-042, R-VULN-052) |
| [web/src/app/views/packages/docs-model.ts](../../web/src/app/views/packages/docs-model.ts) | `narrowDocTree`, `docEntryMatches`, `docTerms`: the main installation's search of a version, in the browser |
| [web/src/app/shared/text-fold.ts](../../web/src/app/shared/text-fold.ts) | `textFold`: the server's case fold (`textfold.Fold`, Q-HA-511) in the browser, held to it by the cases of [fold.cases.json](../../internal/textfold/fold.cases.json) that the Go test and `text-fold.spec.ts` both read |
| [web/src/bastion/](../../web/src/bastion) | `docs` of `data/reads.ts` (narrows with `q`), `providerDocs`, `providerDocPage` and `moduleView` (the catalogue's documents as kept, without the version's state), `pages/documentation-hits.ts` (the section below a project's packages), the version page's `documentation` from the state |

**The fixture.** [docs-search-fixture.ts](../../web/src/app/api/testing/docs-search-fixture.ts) holds a collection's tree with its
search words and the main installation's answers to a list of texts; `TestR_BAS_124_TheBrowsersSearchOfAVersionIsTheMainInstallations`
(`test/integration/ansiblelocal`) writes it with `QUADER_IT_WRITE_DOCS_FIXTURE=1` and compares it otherwise, and `docs-model.spec.ts`
narrows the same tree in the browser. A change of the search's rule on either side fails one of the two.

**Tests** (tier, time, data):

| Test | Tier | Time | Data |
|---|---|---|---|
| `TestR_BAS_124_TheDocumentationTravelsOnlyWithDocsOnAndAPublicWiki`, `…_TheTreeCarriesTheSearchWordsOfTheMainInstallation`, `…_SearchWordsKeepTheWordsThatNoOtherBegins` ([docs_test.go](../../internal/bastionmain/catalogue/docs_test.go)) | unit, a fake management API of one collection | milliseconds | bytes |
| `TestR_BAS_124_OnlyAVersionThatAnnouncesItsDocumentationIsAskedForItsTree` ([docs_test.go](../../internal/bastionmain/catalogue/docs_test.go)) | unit, a fake management API of five versions (npm, NuGet, Hugging Face, an Ansible collection and role) | milliseconds | bytes |
| `TestR_BAS_124_ATerraformVersionsDocumentationTravelsAsAnAnsibleCollections` ([docs_test.go](../../internal/bastionmain/catalogue/docs_test.go)) | unit, a fake management API of a module and a provider | 0.3 s | bytes |
| `TestR_BAS_105_ATerraformVersionsDocumentationIsAUnitOfItsOwn` ([docs_test.go](../../internal/bastionmain/catalogue/docs_test.go)) | unit, the same fake API, four runs | milliseconds | bytes |
| `TestR_BAS_125_TheDocumentationIsSearchedAcrossThePackagesNewestVersions` ([docs_test.go](../../internal/bastion/catalogue/docs_test.go)) | unit against `maintest` | 0.1 s | two packages, three trees of a few entries |
| `TestR_BAS_125_TheIndexStaysBelowItsBound` ([docs_bound_test.go](../../internal/bastion/catalogue/docs_bound_test.go)) | unit against `maintest` | 0.2 s | four packages, 421 entries of a few words |
| `TestR_BAS_125_ThePackageSearchFindsAProviderByAResourceOfItsNewestVersion` ([docs_test.go](../../internal/bastion/catalogue/docs_test.go)) | unit against `maintest` | 0.03 s | three packages, two indexes of a few names |
| `R-BAS-125 a provider is found by a resource of its documentation` in `TestR_BAS_109_…` ([terraform_docs_test.go](../../test/integration/bastion/terraform_docs_test.go)) | integration, no world of its own | 7.9 s inside the case: the builder's debounce of 5 s, a run and a poll (measured 2026-12-15) | one provider: two fixture zips of a few hundred bytes, a documentation archive under 1 KB |
| `TestR_BAS_125_TheDocumentationIsSearchedInTheMainInstallationsShape`, `TestR_BAS_126_DocsOffTakesTheChangelogOutOfTheContentsAtOnce` ([gui_test.go](../../internal/bastion/gui/gui_test.go)) | unit, a reader in memory | microseconds | tens of bytes |
| `documentationFollowsTheWikiAndTheSwitch` in `TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch` ([catalogue_test.go](../../test/integration/bastion/catalogue_test.go)) | integration, no world of its own | 6.9 s inside the case: two runs of the builder (measured 2026-11-26) | the case's npm packages |
| `TestR_BAS_124_TheBrowsersSearchOfAVersionIsTheMainInstallations` ([catalogue_docs_test.go](../../test/integration/ansiblelocal/catalogue_docs_test.go)) | integration on PostgreSQL | about 2 s | one collection of five entries |
| `docs-model.spec.ts` (`R-BAS-124 …`), [bastion.docs.spec.ts](../../web/src/bastion/bastion.docs.spec.ts) (`R-UI-232 …`, `R-BAS-126 …`, `R-BAS-124 a Terraform version's …`) | Vitest | about a second | the fixture, answers of bytes |

## Tests

| Where | What |
|---|---|
| `go test -race ./internal/bastion/...` | the guard of the interface, the validity rules, the metrics table against the specification, the signer, the token syntax against `internal/auth/token`, the local shared state, the guard with an injected clock (limits, misses, timeout, blocking, exempt networks, IPv6); the client's headers and typed errors, the budget, the token reload, the link against `maintest` (reachability, grace period, mismatch, feed, the 5 s bound over 100 trials), the download buffer; the engine (`TestR_BAS_003` to `TestR_BAS_043` in `internal/bastion/engine`: over the real link and a real cache on a temporary volume, with a double of the client; the slot test over the real client); the server (listeners, readiness gated by the cache's first check, drain order, TLS reload, token and key refusals, the quiet request log, the sweeper) |
| `make test-integration` (`test/integration/bastion`) | the integration suite of R-BAS-048: the web role as the main installation and one or two real Bastion replicas, see [The integration suite](#the-integration-suite-r-bas-048) |
| `go test -race ./internal/bastion/roletest` and `make test-integration` (`test/integration/bastion`) | `TestR_BAS_048_TheWholeRoleServes…`: the role started from a configuration file against `maintest` over TLS, with the volume backend (no key) and with the bucket backend (the stack's SeaweedFS, a prefix of its own in `quader-backups`): a cold miss, a warm hit that costs the main installation nothing, a second reader that costs one conditional request answered `304` (Q-BAS-544), a revocation refused within 5 s, the main installation cut off (grace period, `503` for an unseen token, `503` after the period and the grace period); one clock for the replica and the double |
| `go test ./internal/config` | the role's defaults, the refusal of another section's keys, the ranges, the chart-managed marking, the committed schema |
| `go test ./internal/api/v1` | the document's interface operations, the `{bastion: true}` form, the stubs; the registration operations answer 503 without their service |
| `go test ./internal/bastionmain ./internal/auth ./internal/authz ./internal/project ./internal/auth/principal ./cmd/quader` | package 1: the authenticator, a Bastion token as no credential on any other route, the refusals of a Bastion as principal, the usage of `quader admin bastion` |
| `make test-integration` (`test/integration/bastionreg`) | package 1 against PostgreSQL: `TestR_BAS_004_*` and `TestR_BAS_005_*` (registrations, tokens, limits, capabilities, events and journal, the authenticator across replicas, the admin commands) |
| `go test ./internal/api/v1` | the document's interface operations, the `{bastion: true}` form, the stubs, the check against a fake stage and resolver, the intake's HTTP side, the read class of a Bastion |
| `go test ./internal/bastionmain ./internal/httpserver ./internal/observability` | the Recognize stage and its throttle, the feed's mapping table, the intake and the contact helpers; the forwarded headers of a Bastion (`bastion_forwarded_test.go`); the redaction of `Quader-Bastion-Authorization` and `Quader-Bastion-Handover` |
| `make test-integration` (`test/integration/bastioniface`) | the Recognize stage and the four operations behind the real chain, stage, token service, decision point and audit writer on PostgreSQL, with fakes for the two seams of packages 1 and 3 |
| `go test ./internal/archtest/...` | R-BAS-001's import rule (direct, and transitive over the dependency closure with the listed exceptions) and the layers of the Bastion's packages |
| `go test ./internal/authz -run R_BAS_012` | the shape against the decision point ([authorization.md](authorization.md#read-shapes)) |
| `go test ./internal/api/bastionmark ./internal/api/rawfiles ./internal/bastionmain ./internal/formathost` | the marking: class by kind, status and shape, the subject, the strip over the route table of npm and NuGet, the write probe in npm's and NuGet's shape, the notes of the lookups |
| `go test ./internal/formats/...` | kit check 12 on npm and NuGet, the defect `varies-by-caller` |
| `go test ./internal/formats/... ./internal/bastion/iface` (package A of Every format) | kit check 19 in every format's `…_Conformance` test (measured under `-race -covermode=atomic`: 0.01 s for NuGet, OCI and the ClamAV definitions, 0.03 s Ansible Galaxy, 0.04 s Debian, 0.10 s npm; generic skips it); `TestR_BAS_058_KitCheck19` (the four defects of `testformat` and the rules of `NoBastion`, 1.3 s, most of it building the fixture once); the catalog's rules of the Bastion facts and the core's header lists; the interface's version-4 pieces (`TestR_BAS_052_ARegistryTokenIsCheckedByItsFormOnly`, `TestR_BAS_052_AnAnonymousRegistryTokenReadsAsTheAnonymousCaller`, `TestR_BAS_057_TheHandshakeCarriesTheFormatTable`, `TestR_BAS_059_TheMarkingSaysWhenItCountedADownload`, together under 0.1 s, tokens issued with the real `registrytoken` signer) |
| `go test ./internal/bastionmain ./internal/api/bastionmark ./internal/api/registry ./internal/api/v1 ./internal/app ./internal/formats/oci` (package B of Every format) | the backstop of `/v2/` (`TestR_BAS_051_TheMainInstallationForwardsTheRegistryRoot`), the counted note at the status line (`TestR_BAS_059_ACountedDownloadIsNotedAtItsStatusLine` in `bastionmain`), a remote OCI tag counted before its status line (`TestR_BAS_059_ARemoteTagIsCountedBeforeItsStatusLine` in `oci`), the six withdrawals in the feed (`TestR_BAS_015_TheMappingTableOfTheFeed`, `_EveryJournaledEventIsClassified`, `_ContentEntriesCarryQualifiedNames`); the shape cap, the grant the decision point does not see, `insufficient_scope`, the counted marking and the write refusal below `/v2/` through the dispatcher's registry handler and OCI's error shape (`TestR_BAS_051_*`, `TestR_BAS_052_*`, `TestR_BAS_059_*`, `TestR_BAS_080_*` in `bastionmark`); the token service's and the catalog's probes, the token answer's subject and the service check of a recognized forward (`TestR_BAS_051_*` in `registry`, the real token service and signer); the handshake's table over `internal/formats/all`, validated against the document, and the check of a registry token through the real authentication stage (`TestR_BAS_057_TheHandshakeCarriesTheFormatTable`, `TestR_BAS_052_TheCheckPresentsARegistryTokenBelowTheRegistryRoot` in `v1`); the check's stage and the registry root's format in the composition root (`TestR_BAS_052_TheCheckDecidesItsPathsAsAReplicaThatServesThePackageFamilies`, `TestR_BAS_051_TheMarkingNamesTheFormatOfTheRegistryRoot` in `app`). Measured under `-race -covermode=atomic -coverpkg=./...`: every test 0.00 s to 0.01 s, no payload beyond a few hundred bytes, except in `v1`, where `TestR_BAS_057_TheHandshakeCarriesTheFormatTable` takes 0.17 s and `TestR_BAS_052_TheCheckPresentsARegistryTokenBelowTheRegistryRoot` 0.05 s in the package's run (the first alone takes 7.1 s: the one parse of the OpenAPI document per test binary, which the package's other tests share). The unit job gains about 0.3 s |
| `go test -race ./internal/bastion/engine ./internal/bastion/link` (package C of Every format) | measured under `-race -covermode=atomic -coverpkg=./...`, bytes unless named: `TestR_BAS_050_EveryFormatsReadRoutesReachTheReadFlow` (an example of every read route of every format of `internal/formats/all`, 0.14 s), `TestR_BAS_051_TheRegistryRootIsAPathFamilyOfTheBastion` (0.01 s), `TestR_BAS_052_RegistryTokensAtTheBastion` (tokens issued with the real `registrytoken` signer, 0.03 s), `TestR_BAS_053_ContainerImagesFollowTheRouteKinds` (0.02 s), `TestR_BAS_053_TheEnginesHeaderListsAreTheCatalogs` (under 0.01 s), `TestR_BAS_022_AHitCarriesTheContentHeadersOfRARCH007` (0.01 s), `TestR_BAS_056_TheFormatsRateLimitStatusAndIfModifiedSince` (2 KB, 0.01 s), `TestR_BAS_057_ABoundHostIsClassifiedAsItsRepository` (0.01 s), `TestR_BAS_059_ACountedEntryIsReportedOnEveryServe` (0.02 s), `TestR_BAS_054_LargeArtifacts` (one blob of 256 KiB in 16 KiB steps, twice, 0.08 s), `TestR_BAS_054_AReplicaWaitsForAnotherReplicasFill` (80 KiB, 0.64 s, most of it the wait of 300 ms and the bound of 200 ms), `TestR_BAS_021_AShareableDocumentAboveTheMemoryBoundIsSpooled` (100 KiB with the memory bound at 64 KiB, 0.02 s); `TestR_BAS_057_TheHandshakeCarriesTheFormatTable` in the link over `maintest` (0.05 s), `TestR_BAS_019_TheGalaxyTokenSchemeIsACredentialOfTheProtocolFamily` (0.01 s). Together about 1.0 s of the unit job; the engine's package takes 14.1 s in that mode |
| `make e2e SET=oci` (package D of Every format) | `TestOCI_R_BAS_051_ThroughABastion` ([oci_bastion_test.go](../../test/e2e/oci_bastion_test.go)): one Bastion release of the leg (one replica, the volume backend on an emptyDir) in front of the main installation of the profile `oci`; `docker login`, a cold and a warm `docker pull`, a `podman pull` and a pod's kubelet, with the snippets of the client setup for the Bastion, each warm pull without an artifact's bytes from the main installation. Measured on a local kind cluster: 16.7 s and 16.4 s, the release ready after about 5.5 s ([e2e.md](e2e.md#the-bastion-case-of-the-set-oci)) |
| `make test-integration` (`bastionshared`, `bastioniface`) | `TestR_BAS_037_TheReplicasCountTheBlocksAndTheLimitedTogether`: a block one replica set is counted by one that never met the address, two reasons count once; `TestR_BAS_133_AStatusKeepsTheGoodbyeAndTheConfirmationOfADisable` |
| `make chart-test` (`test/chart`) | `TestR_BAS_054_FillWaitMaxIsAValueOfTheChart`: the default and a set value of `config.bastion.cache.fill_wait_max` render, a value that is no duration is refused (three renders, 0.16 s) |
| `make test-integration` (`test/integration/proxy`) | `TestR_BAS_013_UpstreamNotFoundIsMarkedAbsent`: the remote engine marks an upstream 404 and its negative entry, not a cache view miss |
| `go test ./cmd/quader` | the role's start: another section's key, an http main URL, a missing token file |
| `go test -race ./internal/bastion/engine ./internal/bastion/link ./internal/bastion/mainclient ./internal/bastion/server` (the review of the engine, the client and the link, Q-BAS-121 to Q-BAS-126) | the path rule against `net/http.ServeMux` ([path_test.go](../../internal/bastion/engine/path_test.go)); a refused token on a forward ([forward_token_test.go](../../internal/bastion/mainclient/forward_token_test.go), `TestR_BAS_006_R_BAS_021_ARefusalOfTheTokenOnAForwardDoesNotMakeTheReplicaUnreachable`); a withdrawal while unreachable ([withdraw_test.go](../../internal/bastion/engine/withdraw_test.go)); the fill without the client, the waiter bound and the pass-through floor ([decouple_test.go](../../internal/bastion/engine/decouple_test.go), [pace_test.go](../../internal/bastion/engine/pace_test.go), and over real sockets with slow readers [slow_clients_test.go](../../internal/bastion/server/slow_clients_test.go)); the `404` oracle ([oracle_test.go](../../internal/bastion/engine/oracle_test.go)); the probe's slot class (gone with the probe, E15); the mirror of the `304` ([mirror_test.go](../../internal/bastion/engine/mirror_test.go)); the marks of collapsing ([volatile_test.go](../../internal/bastion/engine/volatile_test.go)); the start read, the black-holed call, the burst page and the retained IDs ([pages_test.go](../../internal/bastion/link/pages_test.go), [blackhole_test.go](../../internal/bastion/link/blackhole_test.go), [burst_test.go](../../internal/bastion/engine/burst_test.go), [seen_test.go](../../internal/bastion/answers/seen_test.go)) |
| `go test -race ./internal/bastion/cache` | the volume backend on a temporary directory, the fill, the sweep and its order, the room of an area and the sweeps it asks for (R-BAS-089, `max_bytes` 1 MiB and objects of 64 KiB, eight tests, 0.35 s), the audit spool, the verifying reader, the signed entries, the first-readiness gate and counted errors; with a cache key `TestR_BAS_061_*` in [sealed_test.go](../../internal/bastion/cache/sealed_test.go), below |
| `make test-integration` (`test/integration/bastioncache`) | the bucket backend on the stack's SeaweedFS (S3, TLS), under a prefix of its own in `quader-backups`: two replicas on one bucket, the five operations asserted through a counting transport, eviction of 300 MiB written past the room to a 100 MiB limit, two sweepers, two replicas of a release of two that keep the bucket below its area (R-BAS-089, objects of 4 KiB, 0.14 s), a replaced object, a rewritten entry; with a cache key `TestR_BAS_061_ACacheWithAKeyOnTheBucket` |
| `go test -race -covermode=atomic -coverpkg=./... ./internal/bastion/cache` (the encrypted cache, R-BAS-061) | measured on 2026-11-22 in the unit job's mode on the development machine, every test on a temporary volume: `TestR_BAS_061_WithAKeyNoObjectHoldsAPlainRunOrANameOfWhatTheCacheKeeps` (a tarball of 512 bytes, a document of 103, two entries, two markers, a spool file; 0.01 s), `…AChangedByteIsRefusedBeforeAByteIsServed` (six cases of 150 to 512 bytes, 0.03 s), `…AnObjectOfAnotherNameFamilyOrKeyIsRefusedAndDeleted` (512 bytes, 0.01 to 0.02 s), `…AHitAfterARestartWithTheSameKeyFileIsServed` (0.01 to 0.02 s), `…ABastionWithAnotherKeyStartsMissesSweepsTheOldTreeAndFillsAgain` (512 bytes, four caches, 0.02 s), `…TheKeyFileAndWhatDerivesFromIt` (the identifier and three keyed names against known answers computed with Python's `hmac` and `hashlib`, independent of the package; under 0.01 s), `…ARangeIsAuthenticatedPerSegmentAndDamageOutsideItsWindowIsNotSeen` (70 KiB, two segments; 0.01 s), `…TheSweepEvictsSealedObjectsByLastAccessWithTheirMarkers` (four of 100 bytes, 0.01 s), `…ConcurrentFillsReadsAndSweepsOfASealedCacheAreRaceFree` (32 of about 200 bytes, 0.07 to 0.08 s). Together 0.2 s of test time; the package's run in that mode grows from 2.2 s to 2.5 s (two runs each, with and without these tests). Every defence of the cache's own was taken out once and at least one of these tests failed: the name binding, the content address against the record, the deletion on a refused segment, `ErrCorrupt` of a refused segment, the own tree in the sweep, the tree rule of the sweep, its window, the key lookup of one identifier, the deletion of a refused spool file, the plaintext size of a head |
| `make test-integration` (`test/integration/bastioncache`, the encrypted cache) | `TestR_BAS_061_ACacheWithAKeyOnTheBucket`: two replicas with one key, a tarball of 70 KiB and a spool file, a range across the segment boundary, every object below one tree without a run of the plaintext, a changed byte refused, another key's miss, sweep and refill, the sweep of a cache without a key, the five operations; 0.18 s on the stack's SeaweedFS |
| `make chart-test` (`test/chart`, the cache key) | `TestR_BAS_061_TheCacheKeyIsMountedAndNamedOnlyWithItsSecret`: no mount and no key without `secrets.cacheKey`; with it the directory mount and `bastion.cache.encryption_key_file` with both backends; the volume backend's `tmp` of 2304Mi and its refusal of 1Gi; the managed key refused under `config` (eight renders) |
| `make chart-test` (`test/chart`, the signing key and the metrics token) | [bastion_signingkey_test.go](../../test/chart/bastion_signingkey_test.go): no backend renders without `secrets.signingKey`, and the error holds the command with the release's namespace; the notes say plain or encrypted; `config.metrics.auth: static` needs `secrets.metricsToken` and reaches the mount, the file and the ServiceMonitor; no template of either chart calls a function that differs between two renders, but the main chart's `lookup` of a live Deployment's replica count (R-HA-032) |
| `make test-integration` (`test/integration/postgres`) | `TestBastionMigration`: the three migrations, the constraints, the guards and every query of the Bastion files |
| `make test-integration` ([test/integration/bastionshared](../../test/integration/bastionshared)) | two replicas against the stack's Valkey of the Bastion's own (`bastion-valkey`, standalone, TLS), each test on a key prefix of its own and an injected clock: an answer stored by replica A is found by B and a forged or altered record is ignored (`TestR_BAS_034_…`); the anonymous limit in total over two replicas, 1,000 requests in 10 s admitted at most 140 times without Valkey, and with it at most the burst plus the rate at every moment, on a clock that never runs behind Valkey's, whose own clock ends the counters; 100 misses a minute at most 30 (`TestR_BAS_035_…`); 21 tokens (`TestR_BAS_036_…`); a flood blocked on both replicas for 15 and then 30 minutes (`TestR_BAS_037_…`); the fetch lock and the sweep lease. Valkey unavailable is an address nothing listens on: the tests never stop Valkey or trigger a failover |
| `go test ./internal/cluster/kv` | `valkey_bastion_test.go`: the Bastion's keys against the in-memory server, the address mapping, `Limiter.Estimate` |

## The integration suite (R-BAS-048)

[test/integration/bastion](../../test/integration/bastion) runs the real main installation and the real Bastion against each other. Per test (so that a test may
revoke, disable and unpublish) it starts:

| Piece | What it is |
|---|---|
| the main installation ([world_test.go](../../test/integration/bastion/world_test.go)) | `testenv.NewStack` with Valkey and `Stack.Start` (the `web` role) on the stack's PostgreSQL, Valkey with Sentinel and S3. Repositories `npm-local`, `npm-remote` (over the counting `npmstub`), `npm-all`, `nuget-local`, `nuget-remote` (over `nugetstub`), `nuget-all`; the service accounts `acme-full` (`$FULL`), `acme-part` (`$PART`: `read` on the virtual repositories, on the local ones only `@acme/*` and `Acme.*`) and `no-grant` (`$NONE`); a `publisher`; an administrator; the registration `partners` and its `qdr_bst_` token (issued through the management API); `server.trusted_proxies` with the front's address, `server.additional_base_urls` with the Bastion's base URL, `audit.record_downloads`. Everything a test changes at the main installation (revoke, disable, delete a policy, the anonymous switch, an exposure rule, an unpublish) goes through the management API, so the audit trail and the feed are the real ones. `restartMain` starts a second replica with `server.endpoints` of its own (the default endpoint with `exposure: rules` is read-only, so content is published first) |
| the front ([front_test.go](../../test/integration/bastion/front_test.go)) | A TLS listener (the Bastion talks to the main endpoint over TLS only) in front of the replica, with a certificate of a CA of the test. It records every request of the Bastion with its headers and the answer's status, size and headers (`Mark`, `Since`, `Forwards`, `Artifacts`, `Cost`: what a client request costs the main installation, without the Bastion's polling), and it can cut the link (`SetDown`), delay or hold requests and answers (`SetDelay`, `SetGate`, `SetHold`: a decision of the main installation that reaches the Bastion late), count the requests in flight (`Peak`), and rewrite the interface version of a request or an answer (`reqVersion`, `resVersion`, [Q-BAS-105](../spec/bastion.md#q-bas-105--the-integration-suites-main-installation-is-the-web-role-behind-a-tls-front-another-interface-version-is-simulated-on-the-wire)). It keeps the forwarded headers as the Bastion wrote them and sets the Host of the main endpoint |
| the Bastion ([replica_test.go](../../test/integration/bastion/replica_test.go)) | `newBastion` writes a configuration file and starts `server.New` and `Start` as the role does: the volume backend on a temporary directory or the bucket backend on the stack's S3 (below a prefix of its own in `quader-backups`, removed afterwards), with or without Valkey (the stack's `bastion-valkey` with the `bastion` ACL user and a key prefix of its own), one or two replicas that share the cache and the state, a signing key. The clock of the replicas is settable (`bastion.clk.Advance`); a test that needs both a revocation and an advanced clock revokes first, because the feed stamps an entry with the real time of its receipt. Every answer of `replica.do`, the one way the replays send a request, is scanned for the main installation (`nameOfMain`, R-BAS-099 row 10): its status line, headers and body must not contain `quader.test`, the front's or the main replica's address, or a path of the management API or of the web interface; a test that meets one fails with the string it found |
| the clients ([clients_test.go](../../test/integration/bastion/clients_test.go)) | `npmRun` (the package document and the tarball at the address the document names, which must be on the Bastion's host) and `nugetRun` (service index, flat container, `.nupkg`) |

The tests, by requirement (the file is the one to read; every name carries the IDs):

| Test | What it shows |
|---|---|
| `TestR_BAS_021_R_BAS_022_R_BAS_023_ColdAndWarmCache` | the roadmap criterion for npm and NuGet, on four configurations (volume; volume and Valkey; bucket and Valkey with two replicas; bucket): a cold run costs one transfer per artifact, a second run within `metadata_revalidate_after` sends nothing for a tarball, a package or a document, and after it only conditional requests, none transferring an artifact; after `artifact_revalidate_after` a client that asks for `gzip` pays one conditional request per tarball filled without it and is served its next read from the cache (R-BAS-018) |
| `TestR_BAS_021_R_BAS_023_R_BAS_024_EveryCallerIsAnsweredAsTheMainInstallationAnswers` | `$FULL`, `$PART`, `$NONE`, anonymous (on and off), cold and warm: the Bastion's status is the main installation's own answer to the caller's request, and a 200 is its bytes rendered for the Bastion's host. It found the `304` defect (Q-BAS-107) |
| `TestR_BAS_022_R_BAS_024_NegativeCacheOnlyForFullReaders` | absent is replayed to full readers from the first request on; a partial reader's `404` is never stored |
| `TestR_BAS_015_R_BAS_026_RevocationByEveryFeedKind` | token, principal, grants, settings, content: both replicas refuse within the 5 s bound with the answers and the bytes cached |
| `TestR_BAS_015_AVersionAnAdvisoryMarksMaliciousIsRefusedWithinTheFeedsBound` ([vuln_test.go](../../test/integration/bastion/vuln_test.go)) | the role `all` evaluates an advisory written as the sync writes it; both replicas refuse the version they had cached within the 5 s bound and serve the package's other version on (7.7 s) |
| `TestR_BAS_020_R_BAS_026_AnAnswerObtainedBeforeARevocationAndStoredAfterItIsNotUsed` | the front holds the main installation's decision while the token is revoked and the feed entry arrives; the stored answer is not used |
| `TestR_BAS_026_AReplicaStartedAfterARevocationDoesNotAcceptTheStoredAnswer`, `TestR_BAS_034_R_BAS_020_AForgedAnswerRecordIsNotTrusted` | the answers shared through Valkey: a replica that starts later, and a rewritten record |
| `TestR_BAS_015_R_BAS_026_AFeedResetDropsEveryAnswer` | the audit row the cursor names is deleted; the reset drops the answers, the history starts at the reset (the skew margin applies) |
| `TestR_BAS_027_TheMainInstallationUnreachable` | grace, 503 for an unseen token and a cold package, nothing after, no request reaches the main installation, recovery |
| `TestR_BAS_009_R_BAS_028_InterfaceMismatch`, `TestR_BAS_010_R_BAS_017_BaseURLMismatch`, `TestR_BAS_005_R_BAS_006_ARevokedBastionToken` | the three ways the main installation becomes unreachable for a reason of the link; the token file is read again |
| `TestR_BAS_095_WritesAreRefusedAtTheBastion` | `npm publish` and `nuget push` shapes with and without a credential, the body not waited for, no request at the main installation, no `package.published`, the read route with a body |
| `TestR_BAS_013_TheMarkingContractAtTheWire` | what the Bastion receives from the real main installation, for each kind of request and caller |
| `TestR_BAS_017_TheClientAddressAndTheBastionsHost` | the main installation's audit and request log show the caller's address; no body or header names the main installation's host |
| `TestR_BAS_016_R_BAS_039_DownloadsServedFromTheCacheAreAuditedAtTheMainInstallation` | the cold run recorded without `origin`, the warm run with `origin: bastion`, none twice |
| `TestR_BAS_025_TheBudgetAndCollapsedMisses` | `max_concurrent` bounds the requests in flight; one request per replica, one in total with Valkey |
| `TestR_BAS_035_PerAddressLimits`, `TestR_BAS_036_FailedAuthenticationTimeout`, `TestR_BAS_037_BlockingOfFloodingAddresses` | the guard with and without Valkey, two replicas |
| `TestR_BAS_032_CorruptCacheContentAndForgedEntries` | a damaged object is never delivered as complete, a forged entry is a miss; both backends |
| `TestR_BAS_022_R_BAS_023_R_BAS_026_AVersionHiddenByAnExposureRuleIsHiddenAtTheBastion` | a version hidden by an exposure rule after caching, and on a Bastion that never saw it |
| `TestR_BAS_048_TheWholeRoleServes…_Bucket` | the older scenario against `maintest` ([roletest](../../internal/bastion/roletest/roletest.go)) with the bucket backend |
| `TestR_BAS_051_R_BAS_053_ADockerAndAContainerdPullThroughABastion` ([images_test.go](../../test/integration/bastion/images_test.go)) | docker's and containerd's requests, cold and warm, through the real token service: a warm pull with a new registry token is one conditional request per artifact and no artifact bytes; a cached `HEAD` of a tag carries `Docker-Content-Digest`, a cached tags list its `Link`; a push is refused `DENIED` with the main installation's image prefix (4.4 s, an image of two blobs of 1 KiB) |
| `TestR_BAS_053_AWithdrawnImageIsRefusedWithinTheFeedsBound` | a manifest deleted at the main installation is `404` through the Bastion within 5 s (3.1 s) |
| `TestR_BAS_057_ABoundHostThroughABastion` | the default endpoint's `host_roots` binds the Bastion's host: `/v2/<name>/…` is the bound repository at both sides; the world lists the Bastion's address in the registration's `egress` (1.9 s) |
| `TestR_BAS_059_AHitIsReportedWhenTheMainInstallationCountedItsFill` | a warm read by tag reports the tag, two blobs and an npm tarball, nothing for a `HEAD` and no package document (5.6 s, 2 s of it waiting for nothing more to arrive) |
| `TestR_BAS_055_DebianThroughABastion` ([debian_test.go](../../test/integration/bastion/debian_test.go)) | the role `all` builds the index: `InRelease` verified with the key read through the Bastion, by-hash `Packages.gz` and the pool file cold and warm, the first generation's by-hash file after a second build, a deleted package file refused within 5 s (6.0 s, packages of 1 KiB) |
| `TestR_BAS_070_ALargeFileIsReadFromTheObjectStore` ([handover_test.go](../../test/integration/bastion/handover_test.go)) | the handover per blob with both sides joined: the switch through the API, the links' settings and a relay as the store's public address (`storeRelay`), the Bastion with the stack's CA in its bundle (`bastionOptions.CAFile`); a handed read, its hit, a tarball kept with its package, a continuation at the real serve point, a fallback counted again, the switch off (8.1 s, files of 64 KiB and one of 160 KiB) |
| `TestR_BAS_056_TheClamAVDefinitionsThroughABastion` ([clamav_test.go](../../test/integration/bastion/clamav_test.go)) | freshclam's requests through the Bastion with a container of a few hundred bytes (`206`, `200`, `304` without a request), the Bastion's own rate limit `503` on the ClamAV definitions and `429` on npm (4.7 s) |

**Run it.** `make integration-up`, then `make test-integration` or alone with the stack's environment sourced:
`go test -count=1 -tags integration ./test/integration/bastion` (148 s on 2026-11-22; the six cases of Every format add 25.7 s of it). A failing replica prints the tail of its log; the Bastion's and the main installation's logs are
`replica.logs` and `world.main.Logs`.

**Add a scenario.** Build the world (`newWorld`), publish with `w.content()` or `w.publishNPM`/`w.publishNuGet`, start a Bastion with `w.newBastion(t, bastionOptions{…}).wait()`, drive it with
`replica.do` and count what reached the main installation with `w.front.Mark()` and `Cost`/`Forwards`/`Artifacts`. Change the main installation only through `w.mustAPI`.

## Extension checklist

1. A new field in a body of the interface: edit `iface`, raise `InterfaceVersion`, regenerate the surface file, update the OpenAPI
   schema and its `x-quader-bastion-interface`, run `make generate` and `npm run generate:api` in `web/` (the UI types), and name the change in the release notes.
2. A new Bastion setting: add the key to `BastionConfig` with tags and a validation, run `go generate ./internal/config`, add it to
   R-BAS-046's block in the spec and to the chart's values; if the chart renders it, tag it `chart:"managed"`.
3. A new metric: a line in `internal/bastion/metrics` and a row in R-BAS-040; the test compares the two.
4. A new import in `internal/bastion/**`: it must be in `bastionAllowed()` with the requirement that justifies it, or the rule fails.
5. A new component of the role: build it in `server.buildDeps`, run its loop in `server.runLink` and stop it in `Shutdown` in the order of the drain, give the
   engine only what it uses through `engine.Deps`, and add it to the table of [how the role is wired](#how-the-role-is-wired-package-4c). The engine runs
   nothing that another package owns.
6. A new rule of the signs of a Bastion (R-BAS-9350): a constant and its kind in [sign.go](../../internal/bastionmain/sign.go), its judgement in
   [watch_rules.go](../../internal/bastionmain/watch_rules.go), its sentence in three places (the table of R-BAS-9350, [the manual](../manual/bastion/run-a-bastion.md#when-a-bastion-does-what-no-bastion-does),
   the enumeration of the API), its words on the card in [bastion-signs.ts](../../web/src/app/features/bastions/bastion-signs.ts) (`signSentence`,
   `signRemedy`, `seenText`, `expectedText`; one without them does not compile) with their German targets, and a unit test at its bound and below it. Go through what a healthy Bastion does during a rollout of either
   side, a restart, an outage of the database and with a wrong address: none of them may open a `certain` sign.
   **A rule with a window** counts over the replicas: a row of `measureTable` in [tally.go](../../internal/bastionmain/tally.go) with its name, its
   rule, its window and its bound, which follows from [the measurement](#the-thresholds), and the place that adds to it. Its cases carry `Case.Window`, so `Raise`
   counts a window once; a unit test holds the bound, one above it and the healthy shapes below it. An amount is judged while its window
   *runs* (`bound` or `most`). What needs the whole window, a share of all or whether something went on afterwards, is judged when it *ended*
   (`judgeEnded`) and is `timed`, so that a call counts in the window it came in.
