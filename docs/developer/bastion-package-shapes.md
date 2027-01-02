# Read shapes per package at a Bastion

A Bastion keeps, beside the answer on a caller's shape per repository, an answer per package: a caller who may read all of one package is
served its cached files and documents without a request to the main installation. The requirements are R-BAS-080 to R-BAS-088 of
[bastion.md](../spec/bastion.md#read-shapes-per-package), the decision is
[ADR-254](../decisions.md#adr-254--read-shapes-per-package-at-a-bastion-a-registry-token-is-full-on-the-images-of-its-grant), the security
view [security/bastion.md](../security/bastion.md#read-shapes-per-package).

## What has to be in your head first

- **Two shapes per marked answer.** The marking computes the caller's shape on the addressed repository in `Decided`, before the handler
  runs, and caps a credential with a registry grant at `partial` (`CapRegistryShape`). The shape on the package is computed at the status
  line, once the handler has named its package ([mark.go](../../internal/api/bastionmark/mark.go),
  [shape.go](../../internal/bastionmain/shape.go)).
- **Two questions to the decision point.** `ReachOn` asks for the whole repository: `ReadAll`, the wiki, the populate right and an endpoint
  that exposes everything; a virtual repository asks its gate and every member. `PackageReachOn` asks the same five conditions for one package
  ([reach.go](../../internal/authz/reach.go), [reach_package.go](../../internal/authz/reach_package.go)).
- **The package is decided inside the handler.** Every format calls `Host.Authorize(ctx, rq, Target{Package…})`
  ([host.go](../../internal/formathost/host.go)); OCI authorizes the image name. Each such decision is noted into the request's `Absence`
  record by `NotePackage` ([absence.go](../../internal/bastionmain/absence.go)) and read at the status line, like `absent` and `counted`.
- **The grant is not in the subject.** `authz.Subject` has no field for a registry grant; the enforcement point in front of `/v2/` checks it
  per request ([enforce.go](../../internal/api/registry/enforce.go), [grant.go](../../internal/auth/registrytoken/grant.go)). So the package
  shape is limited to the grant by the marking (`CapRegistryPackage`), not by the decision point.
- **The Bastion holds four kinds of answers** under the credential key, in a memory LRU and signed in Valkey
  ([answers.go](../../internal/bastion/answers/answers.go), [answerstore.go](../../internal/bastion/engine/answerstore.go)). A package answer
  (`answers.Package`) is ended by the feed's `grants`, `token` and `principal` entries, not by `content` entries.
- **The read flow sends a stranger the conditional request at once** (`firstRead` in
  [readflow.go](../../internal/bastion/engine/readflow.go)), and does the same for a caller whose shape on the repository is known and
  `partial`, so no timing tells a cached path or package from an uncached one.
- **The Bastion caps a registry token itself** (`capRead` and `capPackage` in [registry.go](../../internal/bastion/engine/registry.go)). A
  package answer is `full` for a registry token only where the token's grant names the pair. The grant is read without verifying it from the
  claim `g`: entries `{r, n, a}`, pull is bit 1, payload version 1 (`iface.RegistryTokenGrant` in
  [regtoken.go](../../internal/bastion/iface/regtoken.go); the claim names in [token.go](../../internal/auth/registrytoken/token.go)).
- **Entries stay per cache key.** An entry is written only from a marked `200` or `304` for its own key and carries `Package`
  ([entries.go](../../internal/bastion/engine/entries.go), [cache.go](../../internal/bastion/cache/cache.go)). A blob is reachable only
  through a path that names an image (R-OCI-010), so a token granted one image never reads another's entry by digest.
- **Kit check 12 compares only callers who read everything** ([checks_shared.go](../../internal/formats/formattest/checks_shared.go)); kit
  check 21 compares a reader of the repository with a reader of only the response's package, with `Fixture.OtherPackage` seeded
  ([checks_package.go](../../internal/formats/formattest/checks_package.go)). The marking may say `full` per package only because check 21
  holds for every format.
- **No configuration value** belongs to it, on either side.

## Where each part lives

| Piece | Where | What it does |
|---|---|---|
| The two headers | `Marking.Package`, `Marking.PackageRead` in [iface/marking.go](../../internal/bastion/iface/marking.go), [iface/package.go](../../internal/bastion/iface/package.go) | `Marking.Set` writes both only for a name `iface.ValidPackage` accepts, `partial` unless `PackageRead` is `full`; `ParseMarking` has the five refusals of R-BAS-082 |
| The marking | `marking`, `packageRead`, `classOf` in [mark.go](../../internal/api/bastionmark/mark.go) | on every `200` or `304` of a `Download`, `Metadata` or `Computed` route whose decisions named one package; a document is `shared` also for a caller `partial` on the repository and `full` on the package |
| No package | [absence.go](../../internal/bastionmain/absence.go) | a response that drew on two packages or on a decision without one names none. An official image of Docker Hub is one package, `library/<n>`, whichever spelling is typed ([Q-OCI-279](../spec/formats/oci.md#q-oci-279--an-official-image-of-docker-hub-is-one-package-and-a-rule-of-either-spelling-applies-to-it)); through a virtual repository it is the name the client typed ([Q-OCI-29060](../spec/formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides)) |
| The feed | `FeedLog.matches` in [answers.go](../../internal/bastion/answers/answers.go), `entryMatcher` in [answerstore.go](../../internal/bastion/engine/answerstore.go) | which feed entries end a package answer |
| The store | `answerStore.pkg`, `packageKey`, `shared.AnswerPackage` | memory key `package\|<credential key>\|<repository>\|<package>`, Valkey `ans:v1:package:<sha256>`; the record carries the package only in its hashed key |
| Recording | `putPackage` in [packages.go](../../internal/bastion/engine/packages.go), called by `recordAnswers` ([forward.go](../../internal/bastion/engine/forward.go)) | only for a marking of the request's repository, only while the capped shape is `partial`; the expiry is the earlier of the reported one and the claims' `exp` |
| The entry's package | `entryPackage` in [forward.go](../../internal/bastion/engine/forward.go); `storeDocument`, `spoolEntry`, both `304` paths | set by the filling `200`, replaced by every `200` or `304`, cleared by a marking without one |
| The read flow | `fromEntry`, `firstRead` in [readflow.go](../../internal/bastion/engine/readflow.go), `learnShape` in [background.go](../../internal/bastion/engine/background.go) | steps 2 to 6 of R-BAS-085; step 4 is the conditional request, collapsed per credential and cache key; a refusal's shape is learned by a check in the background. The check names repositories only ([Q-BAS-545](../spec/bastion.md#q-bas-545--a-negative-entry-costs-a-caller-without-a-shape-answer-the-forward-and-the-check-asks-no-package)) |
| Followers | `followFill`, `fillRun.repo`, `fillRun.pkg` in [fill.go](../../internal/bastion/engine/fill.go) | a `full` package answer on the leader's package lets a caller follow the running fill |
| The expiry of a registry token | `registryTokenExpired` in [registry.go](../../internal/bastion/engine/registry.go) | `iface.RegistryTokenExpiry` of the token itself (Q-BAS-252) |
| The metric | `metrics.AnswerPackage` | the value `package` of `kind` of `quader_bastion_answers` and `quader_bastion_answers_total` |

A package answer ends together with the shape answer it was obtained with
([Q-BAS-270](../spec/bastion.md#q-bas-270--a-package-answer-that-ended-with-its-shape-answer-is-renewed-by-the-check)). The check consults the
block and the request figures
([Q-BAS-554](../spec/bastion.md#q-bas-554--the-check-renews-nothing-for-a-blocked-or-limited-subject)).

## Tests and what they cost

By the rule "Tests stay runnable" of the repository's working rules: every behaviour once, at the cheapest tier; bytes to kilobytes.

| Tier | What | Time | Data |
|---|---|---|---|
| Unit, `internal/bastion/iface`, `internal/bastion/mainclient`, `internal/api/v1` | markings and their refusals, the grant and expiry readers with the real encoder, the interface file; the client against `maintest` | measured: about 0.07 s (iface 0.01 s, mainclient 0.03 s, api/v1 0.01 s after the document the package loads anyway), race detector and atomic coverage | hundreds of bytes |
| Unit, `internal/authz` | `TestR_BAS_080_PackageShapeAgreesWithTheDecisionPoint` over the reach fixture (26 subjects, 3 endpoints, 16 keys, 4 packages), `TestR_BAS_080_PackageShapes`; `TestR_BAS_012_ShapeAgreesWithTheDecisionPoint` asks the wiki too, skips a partial reach, stops at the first refutation and asks a version and a path in pairs (`packageReads`) instead of their cross product | measured in the unit job's mode at a load of 22 to 35: 0.26 s and 0.01 s; the R-BAS-012 test 2.65 s | none; decisions in memory |
| Kit, every format | check 21; `TestR_BAS_086_KitCheck21` with the two defects and five fixture faults | measured in the unit job's mode (race detector, atomic coverage) on a host at a load of 45 to 52: npm 0.25 to 0.63 s, NuGet 0.02 s, OCI 0.01 to 0.05 s, Debian 0.13 to 0.16 s, Ansible Galaxy 0.07 to 0.23 s, the ClamAV definitions 0.01 to 0.03 s, testformat 0.05 s, generic skips; `TestR_BAS_086_KitCheck21` 0.66 s beside the fixture check 19's test builds | the fixture's content cases, each seeded once more with one second package |
| Unit, `internal/api/bastionmark`, `internal/bastionmain`, `internal/formathost`, `internal/api/v1` | the notes, the marking, the grant limit, the image equal to the enforcement point's | measured in the unit job's mode (race detector, atomic coverage) at a load of 6 to 14: `bastionmain` 0.00 s (three tests), `formathost` 0.00 s, `bastionmark` 0.35 s (the registry root through `registry.Register` with a real signer 0.34 s, the marking 0.01 s), `api/v1` 0.71 s for the first check test, which builds the package's OpenAPI document every test of the package builds anyway, and 0.02 s for the other two; about 0.4 s in all | hundreds of bytes; a blob body of 4 bytes |
| Integration, areas `bastion` and `bastioniface` | the package headers of the real main installation in `TestR_BAS_013_TheMarkingContractAtTheWire` (the real decision point: `$PART` is `full` on `@acme/sdk` through `npm-local`, `partial` through `npm-all`); a Bastion without answers per package serving `$FULL` the shared entry `$PART` filled (`TestR_BAS_022_R_BAS_024_NegativeCacheOnlyForFullReaders`); the `400` of a check that carries packages (`TestR_BAS_011_ACheckAnswersTheSubjectAndTheShapes`) | two to four requests more inside existing tests and worlds, milliseconds | existing |
| Unit, `internal/bastion/engine`, `internal/bastion/answers` | `TestR_BAS_084_PackageAnswers` (both packages), `TestR_BAS_084_TheEntryCarriesThePackageOfItsLastMarking`, `TestR_BAS_085_AnEntryIsServedOnAFullAnswerForItsPackageOnly`, `TestR_BAS_085_AWarmPullWithANewRegistryTokenCostsOneConditionalRequest`, `TestR_BAS_085_NoRoundTripTellsACachedPackageFromAnUncachedOne`, the `content` entry and the follower, over `fakeMain` (a registry double of one repository, `packages_test.go`); the case of `TestR_BAS_052_RegistryTokensAtTheBastion` for a replica that never saw the token | measured in the unit job's mode (race detector, atomic coverage): the eight engine tests 0.16 s together (the largest, the warm pull of a tag and 11 blobs, 0.03 s), the answers test 0.00 s, the case of R-BAS-052 0.02 s with the test around it | bytes: blobs of 32 to 64 bytes, one of 128 KiB for the follower |
| Integration, area `bastion` | the changed assertions of the OCI replay (`TestR_BAS_051_R_BAS_053_ADockerAndAContainerdPullThroughABastion`: one request on the second pull, the tag's conditional request, `besidesTheToken`) and of the npm replay (`TestR_BAS_022_R_BAS_024_NegativeCacheOnlyForFullReaders`: `$PART`'s second `npm ci` through `npm-local` sends nothing; through `npm-all` a tarball costs one conditional request answered `304`) | the area 159.9 s in all; the npm assertions are two `npm ci` replays of one package and two tarball reads, milliseconds | existing: two blobs of 1 KiB, the fixture's npm packages |
| End-to-end, set `oci` | `TestOCI_R_BAS_051_ThroughABastion`: a warm pull sends no request about an artifact (`noArtifactRequest`, Q-BAS-271; the anonymous challenge, the tag's `HEAD`, the referrers and the version check are not about one), on the warm Docker pull, the Podman pull and the kubelet's pull, the cold pull after `ociFeedQuiet` (16 s after the push or the replica's readiness, whichever is later) | the wait, 16 s | existing |

A format costs check 21 what it costs check 19 plus one seed of its second package per content case, 0.01 to 0.6 s; nothing else grows with the
number of formats.

## Requests of a warm pull

Measured once on 2026-11-23 on a kind cluster, an image of ten layers, counted with `quader_bastion_main_requests_total`, without and with the
package answers: Docker 29.9.3 16 and 4, Podman 5.8.9 13 and 2, crictl with containerd 2.3.4 19 and 6. Docker takes its token by `POST` with
the probe on every pull, and sends a `HEAD` of the tag without a credential. The anonymous challenge is answered by the Bastion itself
([Q-BAS-560](../spec/bastion.md#q-bas-560--the-anonymous-callers-401-is-learned-by-one-check-and-the-bastion-answers-the-challenge-from-then-on)).
The clients' runs are in [The real clients through a Bastion](bastion.md#the-real-clients-through-a-bastion).

## Not verified

- **The kubelet** was not measured apart from crictl on the same containerd.
- **A download's one statement with a package shape.** R-ARCH-027: computing the package shape adds no database statement. Shown by
  construction, not by a test: `PackageReachOn` runs on the request's in-memory index and takes no transaction runner; the area `querybudget`
  has no case through a recognized Bastion request, and none was added.
- **Decisions before the status line.** Kit check 21 shows it for every format's content cases on a local repository and through a virtual
  one, its `Remote` documents and its merges; what it does not run is in
  [H-1383](../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21).
- **OCI's package equals the image.** Run for the blob route (`TestR_BAS_081_TheImageTheHandlersAuthorizeIsTheEnforcementPointsImage`:
  an unbound host, a nested name, a bound host, the cache view of a remote repository, each through `registry.Register` with tokens of a real
  signer); the manifest, tags-list and referrers routes and the local, remote and virtual handlers other than the local and remote blob were
  not run. That the token service names the bound repository in grant entries is read in [token.go](../../internal/api/registry/token.go),
  not run; the test mints the grant with the bound repository itself.
- **Conditionals and `Authorize`.** That `Host.Authorize` runs on the `304` path of formats that render their own documents; read only for the
  item store ([ingest.go](../../internal/formathost/ingest.go)). For OCI's local repository it was seen on the wire on 2026-11-23
  (a forward made by hand as a Bastion's on the kind cluster): the `HEAD` and `GET` of a tag, the manifest by digest and a blob, `200` and
  `304` alike, carry `Quader-Bastion-Package` with the image and `Package-Read: full` for a registry token of the image.
- **Other formats' packages.** Whether Debian's pool files and the documents of Ansible Galaxy and the ClamAV definitions name a package in
  their targets.
- **Valkey with package answers.** The shared store's path of package answers is run with the local shared store
  (`TestR_BAS_084_PackageAnswers`, "replica A serves on B"); the Valkey form of `shared.AnswerPackage` (the key family `ans:v1:package:`) is
  the same code as the other kinds and was not run with a Valkey of its own.
- **Cost.** The cost of computing a package shape for each response marked to a `partial` caller (one `PackageReachOn` of one package at the
  status line; microseconds per call in the unit test).
- **The conservative rule.** Whether a path-pattern grant on a repository, which makes every package of it `partial`, takes the gain away from
  real installations.
