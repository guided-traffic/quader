# Quader · What is open

Only what is open, as of 2026-12-13. An item that is done is deleted in the commit that closes it, never moved to a "closed"
list ([rules.md](rules.md#7--pace-nights-and-plan-upkeep)). Gaps (`H-…`) live on their spec and security pages; an item here
names one only when the plan tracks it as work. The open plans are in [plans/](plans/README.md).

## 1 · Next, in this order

1. **Block L**, built since 2026-12-11 ([decisions.md](decisions.md#2026-12-11--block-l-starts-now)): Hugging Face L1 landed in full on
   2026-12-11 (FULL.md L1 🟢), the OCI model artifacts L4 and Ollama L2 on 2026-12-12 (FULL.md L4 🟢, L2 🟢; L2 and L4 were this
   session's scope, [decisions.md](decisions.md#2026-12-11--ollama-and-oci-model-artifacts-in-this-session)). L3, Hugging Face's local and
   virtual classes, is the rest of a begun format and is planned in item 5 ([decisions.md](decisions.md#2026-12-13--this-session-completes-what-is-begun-no-new-registry)).
   - MAL-MC2 landed on 2026-12-11: only what is malicious is `infected` (the model check's rule, the owner's answer of 2026-12-11).
   - **A hash is a detail** ([decisions.md](decisions.md#2026-12-11--a-hash-is-a-detail)): UI-HASH landed on 2026-12-11
     ([R-UI-283](../spec/api-and-ui.md#r-ui-283--a-hash-is-a-detail), the render check `hash-primary`, a Hugging Face commit named
     by its branches and tags); UI-HASH2 (keys, stored blobs, builds and audit entries named in a person's words, H-3074 closed, the
     render check without exemptions) and HF-LATEST (a model's Latest is the commit its default branch names, H-3073 closed) landed
     on 2026-12-11.
   - **Documentation of the formats** ([decisions.md](decisions.md#2026-12-11--a-models-card-a-modules-readme-and-a-providers-documentation)):
     TF-DOC (a module's README), HF-7 (a model's card) and TF-PDOC (a provider's documentation published with it) landed on
     2026-12-11; the remote's fetch of a provider's documentation (R-TF-024) is specified and not built.
   - The follow-ups of L2 and L4 landed on 2026-12-12 ([decisions.md](decisions.md#2026-12-12--the-follow-ups-of-l2-and-l4-first-then-block-b)):
     LF-1 (an upload session reads a declared length at its start), LF-2 (a replica bounds the fills it stages, `proxy.staged_fills.*`),
     LF-3 (the shadowing check probes the tag a push names; a remote's Ollama tags on the package screens) and LF-4 (the optional
     interfaces in two tables a test holds to the code; Helm's own sections of the image guide).
   - HF-TOK landed on 2026-12-11: llama.cpp reads a private repository with a Quader token in the Hub's spelling (H-3068 closed).
2. **Block B**, built on 2026-12-13 but for F4's promotion, which waits for M8 (item 4), in its order: F1 generic remote and virtual, then F2 PyPI (then Helm, OCI/Docker, Go, Maven). Each format was a phase:
   its spec page from its catalog page, a plan, FULL.md 🟡 then 🟢, one row in
   `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`.
   - **F1 · Generic remote and virtual:** specified on 2026-12-12 ([generic-plan.md](plans/generic-plan.md), nine packages,
     GN-P7 and GN-P4b). Landed on 2026-12-12: GN-P2 (a virtual repository of the files protocol takes members of every format, each decided by
     its own), GN-P1 (the hand-over of a `/files/` format's remote and virtual reads, contract 23), GN-P5 (a virtual's folder lists
     its members' folders merged), GN-P3 (a write through a virtual's `/files/` address is its deploy target's write), GN-1 (the
     remote class, the preset `github`, a name that moves), GN-P6 (private addresses only with an administrator's flag) and GN-P7
     (every format answers `405 no_deploy_target` for a virtual without a target), GN-P4 (a remote without package names is
     narrowed by path sections, the upstream test tries one file), GN-2 (the virtual class over members of every format) and GN-P4b
     (a remote without package names refuses an examination's settings and a mirror's scope) and GN-3 (the screens, the setup and
     the guide per class, the manual): F1 is built whole. GN-4 (what GN-3's report left: the member picker grows the page,
     `packageNames` in the API, a path remote's Downloads tab, and an npm version's install commands that offered a generic
     virtual over its repository) landed on 2026-12-12. The owner chose on 2026-12-12 that a generic remote
     reaches private addresses only with an administrator's flag (Q-GENERIC-40), and that GitHub's release downloads are the
     format's preset `github` whose `latest` path follows the newest release (Q-GENERIC-41, Q-GENERIC-42).
   - **F2 · PyPI:** specified on 2026-12-12 ([pypi-plan.md](plans/pypi-plan.md), twelve packages, 18.5 builder-days); PY-1 (PEP 440
     and PEP 503, the leaves), PY-P1 (a file named by its package's document is fetched after that document), PY-2 (a local
     repository takes uploads from Twine and through `/files/`), PY-P2 (a version is yanked with a reason through the API),
     PY-P3 (the yank's mark, banner, dialog and act on the version's page), PY-3 (a local repository's index pages in HTML and
     JSON, the reads and PyPI's yank), PY-6 (a version described from its core metadata, matched against advisories and its
     Python's end of life; the default sync of osv.dev now also fetches `PyPI/all.zip`, 38.7 MB on 2026-12-12 against npm's 224 MB),
     PY-4 (the remote of pypi.org: both page forms, the files on their other host, the facts of a fetched version, the purger)
     PY-8 (a remote as a mirror of the projects its scope names or the upstream's list admits) and PY-5 (a virtual repository merges
     its members' pages by file name and takes uploads into its deploy target), PY-14 (a mirror and a download ahead store a wheel's
     announced core metadata, so an installer finds it offline) and PY-7 (the setup and guide of pip, uv and Poetry, a version's
     files, the upload on the screen, the creation flows) and PY-9 (the e2e set: pip, uv, Poetry and Twine on the kind cluster, the leg `e2e (pypi)` and the nightly's
     `format-pypi`) landed on 2026-12-12; PY-16 (the setup's uv and Twine snippets as the clients behave, the spec's client facts as
     the pinned clients sent them) and PY-15 (a remote version's README block only where a stored file holds it) landed on 2026-12-12. The owner chose on 2026-12-12 that PEP 740 attestations are kept, verified against the publisher's identity and served
     ([Q-PYPI-38](../spec/formats/pypi.md#q-pypi-38--pep-740-attestations-are-kept-verified-against-the-publishers-identity-and-served)):
     specified on 2026-12-12 ([R-PYPI-026](../spec/formats/pypi.md) to R-PYPI-030, R-SIG-080 to R-SIG-084 of
     [signatures.md](../spec/signatures.md)) and planned as eight packages in [pypi-plan.md](plans/pypi-plan.md) (PY-P4 to PY-P7,
     PY-10 to PY-13, about 10.5 builder-days against the 4 named when the owner chose; the offline check of an upload, the remote, the
     virtual, the screens and npm's provenance held to its `repository` were not counted then); PY-P4 (the scheme `pep740`, a
     signature held to the publisher its statement names) landed on 2026-12-12; PY-P5 (an upload's attestations checked offline against the roots of
     its repository's scope, the statement written from the CI job's token) landed on 2026-12-12; PY-P7 (npm's provenance held to its
     `repository`, for a local repository; a remote's is PY-17) landed on 2026-12-12; PY-10 (PyPI's local class takes and checks
     attestations, kept as the file's provenance) landed on 2026-12-12; PY-11 (the pages name the provenance, `api-version` 1.3)
     landed on 2026-12-12; PY-17 (a remote's npm provenance held to its `repository`, H-3318 closed) landed on 2026-12-12; PY-12 (a
     remote's provenance; a provenance under the signature gate is served once verified) landed on 2026-12-12; PY-13 (a virtual's
     provenance) landed on 2026-12-12; PY-18 (a stored signature document detected again once its file arrives, npm's attestations
     document with it) landed on 2026-12-12; PY-P6 (**Published from** in every format's signature details, a PyPI file's
     attestation badge, the guide) landed on 2026-12-12: F2 is built whole. PY-19 (npm's guide on what it serves of attestations, the
     signature kinds' German words) landed on 2026-12-12. PY-20 landed on 2026-12-12: a local npm document names `dist.attestations`
     for every version whose provenance the endpoint serves, and a verdict raises the package's revision in its transaction, so
     `npm audit signatures` checks a local package's provenance (Q-SIG-103 revisited); one term "publish attestation" for PyPI's kind.
     PY-21 landed on 2026-12-13: the trust step follows the held provenances once per anchor epoch (`signature_settings.held_epoch`), so
     a block or unblock of their signer moves the document too (H-3345 closed); `npm audit signatures` verifies a local package's
     provenance in npm's e2e set (a real package, abbrev@3.0.1, since npm checks only against the public Sigstore root). Left, written
     in R-SIG-028: the seconds between a block and the trust step's run, in which the document still names what the endpoint refuses.
   - **F3 · Helm charts (index-based repositories):** specified on 2026-12-12 ([helm-plan.md](plans/helm-plan.md), eleven
     packages, 19.5 builder-days, no question for the owner; a format of its own `helm` beside the OCI flavor, uploads through
     ChartMuseum's `api/charts` that `helm cm-push` uses, an index computed from the stored charts). Its builders take the slots
     F2 frees, HELM-P2 and HELM-1 first (they depend on nothing); HELM-1 (chart names, Helm's versions and constraints, `Chart.yaml`
     read as Helm reads it, the index's streaming writer) and HELM-P2 (the chart archive's reader shared with OCI, `Chart.yaml` and
     `requirements.yaml` read) landed on 2026-12-12; HELM-2 (the format with the class local, ChartMuseum's upload API, an archive
     served) landed on 2026-12-12; HELM-P1 (the proxy reads the document that names an artifact's address, which HELM-4's remote needs; the format contract at
     version 24) landed on 2026-12-12; HELM-3 (the local index, `.prov`, the delete and its cascade) landed on 2026-12-12; HELM-7 (a chart's
     view, its runtimes and dependencies) landed on 2026-12-12; HELM-4 (the remote) landed on 2026-12-12; HELM-5 (the presets, the shadowing check, the mirror; the hint and the search
     built, switched on with HELM-8's sentences) landed on 2026-12-12; HELM-6 (the virtual) landed on 2026-12-12; HELM-9 (the e2e set
     `helm`: `helm`, the push plugin and `helm template` against the three classes, the leg `e2e (helm)`, the nightly's `format-helm`)
     landed on 2026-12-12; HELM-8 (the screens, the setup, the guide, the screen's upload, the remote's hint and search) landed on
     2026-12-12. HELM-10 landed on 2026-12-12: a first push through a virtual over a remote whose index was never read waits for
     the fill (the platform's NameServer bridge, for Debian too: Q-REPO-270 revised), `internal/openpgp` is shared code in the legs,
     Helm shows its own logo (the Linux Foundation's terms, H-3336), a signed version's block says "Archive size": F3 is built whole.
   - **F4 · OCI and Docker, with F5 (Helm charts as OCI artifacts):** the format `oci` is built (FULL.md F4 🟢); what FULL.md leaves
     open (the clients BuildKit caches, ORAS and Cosign beyond referrers; WebAssembly modules; tag caps and kept tag revisions,
     promotion, foreign layers, tag resolution by push time, labels and layer history; F5's chart artifact type and `helm push`/`helm
     install oci://` through a virtual) is specified and planned since 2026-12-12 ([oci-plan.md](plans/oci-plan.md), eleven packages,
     14.5 builder-days without promotion): ORAS, labels and layer history, Cosign beyond referrers are built, tag caps settled by
     Q-STOR-643. Found live: BuildKit's default cache is scanned as an image (its findings can block a `--cache-from` pull), its
     older form answered `400 MANIFEST_BLOB_UNKNOWN`, a second Cosign signature by the tag scheme needs `overwrite`. OC-1 landed on
     2026-12-12: an index entry is what its media type says (BuildKit's older cache form is stored, its size is its entries'), a layer is
     foreign by its media type only and its `urls` are never fetched (H-672 closed). OC-2 landed on 2026-12-12: an attachment tag whose
     new manifest keeps the old one's layers moves with `deploy` (a second `cosign sign`), and its commit replaces only the content it
     was decided for (ADR-455). OC-3 landed on 2026-12-12: a build cache of either form is kind `build-cache`, no image, never scanned
     and never its package's latest, with Buildx's two commands; a WebAssembly artifact is kind `wasm` with its config's facts and
     `wkg`'s snippets (Q-OCI-326, Q-OCI-327); the guide names how a client promotes an image. OC-P1 and OC-5 landed on 2026-12-13: Helm's
     image list and provenance readers are the shared leaf `chartarchive`'s (Q-ARCH-1210), and helm signs in, pushes a signed chart and
     installs the newest version with `--verify` through a virtual OCI repository (about 2 s of `e2e (oci)`, no change to Quader).
     OC-6 landed on 2026-12-13: an endpoint with exposure rules serves OCI by tag globs and ranges, and a digest only when an exposed
     tag reaches it (the reach kept per name, revision and fingerprint, each read bounded at 100,000 rows: measured, about 9,000 images
     of two platforms with a referrer, 0.2 s and under 40 MB for the first request); the catalog lists the names a rule admits
     (Q-OCI-332), `latest` passes as a version that is no pre-release (Q-OCI-331). OC-7 landed on 2026-12-13: a tag's version page lists
     the images the tag named before (the item store hands its hooks the content a commit replaced, ADR-456; table `oci_tag_history`,
     migration 00254), each pullable by its digest while the retention keeps it; the guide's part "Set a tag back". OC-4 landed on 2026-12-13: an OCI
     chart's version page shows its **Images** and **Provenance**; the provenance layer is the publisher's OpenPGP signature of the
     manifest, held to the chart layer's SHA-256 (Q-SIG-473) and judged by the signature gate. OC-9 landed the same day: a remote fetches a
     chart's provenance layer with its signatures, and a layer not stored yet is a check that could not run, taken up again (Q-OCI-335;
     H-3374 closed). OC-10 landed the same day: the race was real (a remote stores a cosign or Notation signature manifest before its
     layer); a missing layer is a check that could not run, and the layer's commit makes it due through the manifests that name it
     (`formats.SignatureCarriers`, ADR-461, Q-SIG-474). OC-12 landed the same day: a check in
     flight no longer writes its back-off over the arrival of its layer or image (both races proven by a failing store test first; a row
     stuck as `subject_missing` had been taken up only by another commit of the same blob); the row counts its arrivals and a deferral
     writes only if none came since its read (Q-SIG-494, migration 00257). OC-11 landed the same day: an object recorded
     before it is stored is a check that could not run for every scheme, made due by its commit (Q-SIG-496, H-3393 closed), and a
     Notation referrer of a referrers tag is checked, no longer recorded as `unknown`. OC-13 landed the same day: a scheme only becomes
     more exact (a known one over `unknown`, `notation-cose` over `notation-jws`), and an object renamed so is checked anew at once, a check
     in flight of the old scheme writing nothing (Q-SIG-497, H-3444 closed). OC-P2 and OC-8 (promotion) are built with M8's copy and move, by the owner's answer of 2026-12-12.
   - **F6 · Go modules:** specified on 2026-12-13 ([go-plan.md](plans/go-plan.md), ten packages GO-1 to GO-10, 20 builder-days, no
     platform package; a format of its own at `/api/go/`, its Go package `gomod`; a version published by `PUT` of its zip and published
     once; a remote speaks the module proxy protocol only, checks `.zip` and `.mod` against sum.golang.org and relays the checksum
     database; the e2e set `go` runs the runner's own `go`, no client image). Modules that live only in GitLab reach Quader by a
     publish from their pipeline, the owner's answer of 2026-12-13 ("(a) CI publiziert", Q-GO-9). GO-1 landed on 2026-12-13: the leaves
     `modpath`, `version`, `modzip` and `gomodfile` under `internal/formats/go/`, checked against x/mod's own zip, hash and order in
     every test; x/mod direct at v0.43.0 in both modules. GO-2 landed on 2026-12-13: a local Go repository takes a module zip by `PUT` or
     `/files/` and serves the go command's list, `@latest`, `.info`, `.mod` and `.zip` (table `gomod_versions`, migration 00255); a
     version is published once, by the `h1:` hashes of its zip and `go.mod`. GO-3 landed on 2026-12-13: a version or a whole module is deleted
     with its cascade, a deleted version comes back only with its own files (the tombstone, H-3390 closed, Q-GO-25, H-3391), and every
     module zip gets Quader's receipt attestation. GO-7 landed on 2026-12-13: a module's retractions show as yanked
     versions and its deprecation as the module's (Q-GO-29), a version names the modules it requires, Go modules are matched against
     OSV's Go advisories and proxy.golang.org counts as a public upstream, and an endpoint's rules admit Go versions by range. GO-4 landed on 2026-12-13: a
     remote speaks the module proxy protocol to its upstream (lists, `@latest` and `.info` fresh 600 s, `.mod` and `.zip` once, a fill
     stored as sent or not at all; Q-GO-27, Q-GO-28), with a counting stub `test/gostub`; its measurement of 39 popular module zips found
     one refused by the reader's ratio bound (klauspost/compress, a test file at 121.9:1), so Q-GO-24 is revised to option (b): the
     `h1:` pass is R-ARCH-028's streaming pass with the format's own declared bounds. GO-5 landed on 2026-12-13: a remote checks every
     module version against the checksum database through x/mod's client before storing it (`go.checksumDatabase` and `go.privatePaths`
     read as `GOSUMDB` and `GONOSUMDB`, a record per version, migration 00258) and relays the database to clients; `require` is the
     format's own (ADR-471, Q-GO-32). GO-6 landed the same day: the preset `golang`
     (proxy.golang.org, `sum.golang.org` its second host and checksum database) with its repository in the project `upstream`, a
     connection test that tells a web site from a module proxy, and a mirror pass of the modules its include names. GO-8 landed the same
     day: the virtual merges its members' lists after claims, takes a version from the first member that has it, takes publishes for
     its deploy target and relays the checksum database through its first remote member, refusing a module a member keeps private
     (Q-GO-35, Q-GO-36). GO-10 landed the same day: the e2e set `go` runs the real go command (no client image) against a virtual
     on the kind cluster, fetching a published and a remote module and checking them through the virtual's relay of the stub's
     checksum database, and a fetch without credentials fails with Quader's one-line answer; a change of Go's own files (the word
     `gomod` for shared files) starts the leg, the nightly runs `format-go` in its third lane (about 9 runner-minutes, derived).
     GO-9 landed the same day: the setup page's `go` snippets for the three classes (`.netrc` keyed by host and port, `GOPROXY`,
     `GONOSUMDB` with the prefixes of the modules the local members hold, the publish by `git archive` and `curl`, Q-GO-37), the guide,
     the creation flow with the module mirror's preset and its settings as values in their fields (every format's preset settings, so
     Debian's form now prefills its keys), the version page's module, requirements, retraction, deprecation and checksum blocks, the
     upload on the screen that reads module and version from the zip (Q-GO-38), the manual's page and the renders (ADR-473). GO-11
     landed the same day: a Go virtual is created on the screen with the platform's generic flow, and its setup page and guide are
     rendered (`new-go-virtual`, `setup-go-virtual`). F6 is built; what is left is in [go-plan.md](plans/go-plan.md)'s "What … left".
   - **F7 · Maven (with Gradle basics):** specified on 2026-12-13 ([maven-plan.md](plans/maven-plan.md), twelve packages MVN-P1 and
     MVN-1 to MVN-11, 21 builder-days; a format of its own at `/api/maven/`, Maven 2 layout only; a release file never changes,
     snapshots are timestamped builds; `maven-metadata.xml` computed from rows on every read; Maven Central, Google and the Gradle plugin
     portal as presets; one client image for Maven and Gradle). A sweep of a snapshot's superseded builds exists and is off by default, the
     owner's answer of 2026-12-13 (Q-MVN-27, after "(b) 7 Tage" and the case of a build a `pom.xml` pins by its stamp); turned on, its
     window holds 7 days after the last read. MVN-1 landed on 2026-12-13: the leaves `layout`, `version`, `pom`, `metadata` and `jar`
     under `internal/formats/maven/`; the version order is a port of Maven Resolver 2.0.27, 0 differences in 205,984 comparisons against
     the resolver itself, the golden documents read and written back byte-identical by Maven 3.10.3. MVN-2 landed on 2026-12-13: a local Maven
     repository takes one `PUT` per file as Maven and Gradle deploy, keeps a release file once, checks a POM against its path and serves
     each file with its checksum files; a checksum file on the format's route is taken by the format host (ADR-470, Q-MVN-29; tables
     `maven_files` and `maven_builds`, migration 00256). MVN-3 landed on 2026-12-13: the three metadata
     documents are computed at each read from the files the caller may read (strong `ETag`, `304`, their checksum files, byte for byte
     MVN-1's golden files), a base-version name reads the newest build, a removed file keeps its tombstone and comes back by restore, and
     `.asc` is a publisher's OpenPGP signature (Q-MVN-30, H-3443). MVN-4 landed the same day: a remote fetches a file once and keeps
     it, revalidates documents and checksum files after 600 s, remembers an upstream's `404` for 300 s, checks every fetched file
     against the upstream's `.sha1` before storing (`502 upstream_integrity_mismatch`), renders an artifact's document from the
     upstream's versions and the ones it holds, and records what it fetches as a deploy does (Q-MVN-31, Q-MVN-32, H-3454, H-3455).
     MVN-5 landed the same day: the presets `maven-central` (the default), `google` and `gradle-plugins`, each with the hosts it
     redirects to, a preset that names the file its connection test asks for (Google's, ADR-472, Q-MVN-33), a connection test that tells
     a web site from a Maven repository, and a version's download of its POM, its packaging's main file and Gradle's module, which a
     mirror pass stores for the literal `groupId:artifactId` its include names (Q-MVN-34). MVN-7 landed the same day: a version's POM facts, files and
     dependencies by scope for the version page, the Java line a main JAR's class files need (a local's deploy and a remote's fetch)
     judged against Java's end of life, Maven's ranges and version lines, and the advisories of OSV's ecosystem `Maven` (Q-MVN-35).
     MVN-6 landed the same day: a virtual merges its members' artifact documents (per version the first member that has it, a remote
     member skipped by its `versionPolicy`, a caller who may not fill a remote sees what it stored), assembles a group's document from
     its members at each read (Q-MVN-37, H-3464), takes a snapshot version's document whole from the first member that has it and sends
     a deploy to its target. MVN-8 landed the same day: an endpoint's exposure rules narrow a Maven
     repository's packages, paths, versions (Maven's ranges, Q-MVN-41) and pre-releases, a group's document is decided as its folder's
     artifact (Q-MVN-42, H-3470), and a hidden file answers as a missing one; on a remote of every format a hidden file and one missing
     upstream still answer different `404` texts (the shared remote engine's, a small platform package). MVN-9 landed the same day: the task
     `maven-sweep` removes, hourly and only where a local turns `maven.snapshotBuildSweep` on (off by default, the window's field holding
     7 days, the owner's Q-MVN-27), a snapshot build superseded and unread for the window, never the newest or a release, holds while a
     Bastion's download reports are behind, offers a dry run and lists a version's earlier builds (Q-MVN-39, Q-MVN-40). MVN-11 landed
     the same day: the e2e set `maven` (Maven and Gradle deploy to and resolve from a virtual, a snapshot's two builds, a release's
     second deploy refused, Gradle's `1.+`; about 9 runner minutes, only on a change of Maven's own files, and in the nightly), the
     dev edge's certificate for a handshake without SNI (Q-MVN-43). FU-1 landed the
     same day: a Maven group's document costs two statements whatever the group's size (`GroupPluginFacts`, H-3442 closed), a remote's
     file missing upstream answers the not-found of a hidden one, the engine's other `404` texts too (`errs.UpstreamMissing`, the
     cause in the log), and a guide table's error code stays one word (R-UI-125). MVN-10 landed the same
     day: the setup of Maven (`settings.xml` with one credential `quader`, a mirror for a remote and a virtual, a profile with snapshots on)
     and Gradle (Groovy, the token in `gradle.properties`), the guide, the creation flow with the presets and the advanced settings, the
     version page with the POM's facts, files by their coordinates, dependencies by scope and **Earlier builds** (Q-MVN-45, Q-MVN-46).
     F7 is built; what is left is in [maven-plan.md](plans/maven-plan.md)'s "What … left".
     `mavenvirtual` was red once MVN-7's fill hook read the main JAR: a version counted as stored by any hooked file; now a format
     names its lead files (`LeadFillInspector`, ADR-474, Q-MVN-38). MVN-P1 landed on 2026-12-13: Java (`eclipse-temurin`) is a
     product of the end-of-life data, a line judged as a .NET target is. OC-10 landed on 2026-12-13 (in F4's bullet).
3. **Faster tests and releases** (the owner, 2026-12-12: "Bitte kümmere dich weiter um die Beschleunigung der Tests"), without
   lowering what a test asserts ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time)): a new worktree's lint
   starts from the main checkout's cache and goimports runs as its own command (both landed on 2026-12-12); the unit job is bound
   by its runner's CPUs, so the order of its packages changed nothing and only less work shortens it. UT-1 landed on 2026-12-12: nine of the heaviest unit tests and packages cost about 1,067 → 274 CPU-s on the development
   machine in the job's mode, no assertion weakened, each change held by a mutation that still fails ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time));
   what the unit job gains in CI is derived (at most about 100 s of its window) until the next push's job measures it. UT-2 landed on 2026-12-12: a test binary writes the
   coverage blocks of the packages it links, not all 213,420 of the module (`test/coverage/exec.sh`), the generator's tests read the
   documents once, the source scans filter before their expressions; `make test` about 2,400 → 1,200 CPU-s with the same blocks, and
   the two slow render screens 105 → 35 s and 85 → 60 s ([build-and-test.md](../developer/build-and-test.md#the-unit-runs-time),
   test-cost.md §3.5e). UT-3 landed on 2026-12-12: the integration tier writes its coverage in Go's binary form and merges it once
   (shard c's 16 binaries 44–59 → 27–30 s), the held switch of `admin-upstream-busy` is a held load `settle` knows (94 → 6 s), api/v1,
   testformat and archtest parse and generate their shared inputs once (106 → 74, 80 → 56, 110 → 100 CPU-s), `backup` seeds 60,000
   audit rows instead of 250,000 and uploads its seed eight at a time (about 31 s of shard c), and the walk of
   `admin-upstream-registry-cache` keeps its polled job routed; measured on the development machine, CI's gains derived
   ([test-cost.md](../developer/test-cost.md) §39). UT-4 landed on 2026-12-13: the layout checks' fixtures share one page per worker (`make ui-layout-test` about 54 → 26 s; the
   three engines' checks 15/39/35 → 10/8/7 s), a render's resize that begins no call waits for three quiet frames, not for 400 ms of
   quiet (the slow screens 80 → 54 s, 66 → 40 s, 57 → 38 s, every recorded field identical), the CI scripts' tests write their git
   history in one `git fast-import` (97 → 74 CPU-s) and `registrytoken/blob` is the vuln leg's; measured on the development machine,
   CI's gains derived. UT-5 landed on 2026-12-13: the integration shards are cut by
   the seconds their areas took (`test/integration/weights.txt`, heaviest first into the lightest shard; a new area weighs the median),
   the run reuses the binaries its build linked and the areas share one quader binary (pauses between packages 37 → 0.3 s, shard d's
   packages 2,109 → about 1,683 s, derived), a shard stopped by its limit names the package it was in, and a render of hand-chosen
   screens compares every docs shot the change reaches; the two stale shots are regenerated. Next from its report: refresh the weights
   after the first green run, the slowest areas (`valkey` `TestFailover` 77 s, `proxy` `TestCollapse` 56 s, `vulnapi`'s scale tests),
   and `upstream-registries`' docs shot, stale on a fresh local instance and green in CI (cause not found). UT-6 landed on 2026-12-13: a walk's act waits
   for the screen's frames where no call can begin any more (the act waits of seven screens 8–20 s → 2–10 s, every recorded field of 456
   pictures identical), a call carries the document that began it (Firefox's flake of `requests.spec.ts`, about 1 in 300, gone in 600
   runs), the two `ciworkflows` tests 6–9 → 2.8 and 2.1 → 0.6 CPU-s; `namespace-oci-deep`'s red was the product's: a list measured its
   columns before a late icon font, now measured again on every font load (`data-table.ts`, `tab-strip.ts`). UT-7 landed on
   2026-12-13: a screen's load waits for the screen's frames once its calls have answered, not for 400 ms of quiet (a load's wait 632 →
   356 ms median over 81 loads, every recorded field of 582 pictures identical), `loadWorkflows` parses once per test binary (31 callers
   12 → 2.4 CPU-s), `valkey`'s clients watch the same two failovers (`TestFailover` 68 → 24 s), `proxy`'s environments clone the
   migrated template (the area 484–614 → 176–201 s) and `vulnapi`'s scale seed writes only what it asserts (the area 93–102 → 77–90 s);
   measured on the development machine, CI's gains derived (shard a about 230 s, c 45 s, d 15 s until the weights are refreshed). The
   weights were refreshed from Test and Release 49102030418 (the shards' packages 1,450 to 1,593 s there, planned now 1,546 to 1,550 s;
   UT-7's gains show after the next refresh). UT-8
   landed on 2026-12-13: the areas `authz`, `audit`, `bastioniface`, `bastionreg`, `login`, `virtual` and the stack clone the migrated
   template (the areas 106–263 → 26–85 s locally; CI's shards a about 135 s, b 145, c 155, d 25 less, derived), two slow tests wait only
   for what they assert, the Bastion leg runs its two sites side by side, builds the mismatch's images during the grace period and keeps
   its cluster (about 6.5 of 33 min, derived, not yet run on kind), and `settle` counts a call answered between two looks (2,667 pictures
   compared). UT-9 landed the same day: the Bastion's test world claims jobs every 200 ms (`TestR_BAS_104` 24–57 → 20–24 s, `109` 25–40 → 21–25 s
   locally; the catalogue's 5 s debounce kept, a product setting only tests would use is no option), `backup`'s nine resumption points
   restore side by side, four at a time, each into an empty database of its own (`testenv.StackOptions.Empty`; 46–69 → 18–24 s; the
   lock table bounds the four), the check that a load gives up after five rounds loads a chain of twenty calls (201 runs under load, no
   'frames'), and `e2e (access-long)` starts in the scatter profile and builds its suite while the cluster comes up (about 3.3 min
   less, `e2e (push)` about 2.8, derived, not yet run on a runner). UT-10 landed the same day: `TestR_BAK_021_KillNine`'s three kills restore side by side under one cap of four (`restoreSlot`; 48–108 → 28–54 s locally), access-long raises `starts_per_address` to 120 through the leg's `make dev-up` and paces its logins from the release's ConfigMap (about 165 s, derived), E1.13's uploads and first download share one rollout (about 60 s, derived), and the layout legs start the dev server beside the backend builds and seed their files and image layers eight at a time (`seedContent` 96–100 → 43–50 s locally, about 50 s each of the six legs, derived; no leg run on a runner yet). Left from its report: `backup`'s source installs migrate from scratch (about 30 uses, 20–45 s of shard a, derived) and could clone the template if the template rule's `backup` exception is narrowed to the restore destinations; the seed's link-count wait (19–27 s, the product's 30 s flush) could start early and be collected at the end (about 20 s a leg, touches `file-links.ts`); the slowest walk `repository-npm-remote-upstream` (84–150 s) is worth a look now that CUR-HELP changed that screen. Not taken: a retry option only for tests in `TestR_BAK_026_TargetSSE` (23 s), which would test another client. Not taken: `GORACE=atexit_sleep_ms=0`, which would save
   the one second every test binary built with coverage sleeps at its exit (about 47 s of the job), because it lowers what the race
   detector reports of goroutines still running at exit, and the owner asked for speed without lowering what a test asserts.
   The integration shard of the stores (c) ran 34 to 42 minutes green and was stopped by its limit twice on 2026-12-12 under four
   runs at once: the Bastion's areas moved to shard d on 2026-12-12 (Q-ARCH-1198,
   [test-cost.md](../developer/test-cost.md#37-the-integration-shards-on-2026-12-12-run-48988237580) section 37); `backup` is
   10.5 minutes of c, most of it the product's own restores and clock waits (`Resumption` 80 s, `RestoreOntoAnExistingBlobStore` 40 s).
   UT-11 landed on 2026-12-13: `backup`'s installations and journal twins clone the migrated template (the area 360–370 → 256–283 s
   locally; shard a about 135 s less, derived), the render seed collects a link's downloads at its end (the link phase 10–24 → 0.3 s;
   about 15 s a layout leg, derived), three states of the npm remote's walk change their query in place (5–9 → 0.4–0.6 s each), and
   WebKit's flake of `requests.spec.ts` was the test's: under load the act's 200 ms call had been answered before the first look, so
   five cases hold their call 2.5 s (at background priority 12 and 16 of 32 runs failed before, 0 of 32 after; the fixtures job about
   17 s longer). The weights wait for a green run that carries UT-9 to UT-11; the layout seed caused none of run 49151232121's reds (§3).
   UT-12 landed on 2026-12-13: `Stack.WaitJob` follows a job while it moves and fails at once with its state; `TestR_VULN_034` (the
   end-of-life sync had held the vuln queue's slot 4.2 s in CI), `TestR_OCI_040_AConfigurationLeftUnread…`, the Bastion's feed reset
   and restore and `TestMemoryAdmission` (the pool's wait past the harness's 3 s retry bound, reproduced) wait for what they assert,
   and the backup target's SSE refusal is a unit test without five retries (shard a about 15–20 s less, derived). UT-13 landed on 2026-12-14:
   an image whose scan delay ends while a scan run reads the schedule is scanned at once, not at the next schedule
   (`VulnImageNextNew` skipped the row), and the integration stacks refuse the advisory sources at once instead of waiting for a name
   lookup of their `.invalid` hosts, which held the vuln queue. What it left: the egress-denied WARN lines those refusals log, and the
   per-area task lists that still switch off what the stack now refuses, for the next package that touches them. UT-14 landed on
   2026-12-14: Semantic Release waits for 18 jobs side by side on the small pool, and of its 1,842–1,935 s from push to release
   992–1,151 s were waits for a runner (runs 49366659482, 49375386632; test-cost.md §48); the shards are cut by run 49375386632's
   seconds (planned 1,557 → 1,387 s, the slowest about 60 s sooner, derived), an integration stack schedules no advisory sync (a new
   worker's first 6 s: 29 → 8 WARN or ERROR lines; Q-ARCH-1277), and the kit's time bounds run in `build-no-node` behind its build
   (the unit job 47–60 s shorter, derived; Q-ARCH-1278). Next: whether `OSV_MODE=off`, still set by 50 areas, also stops the
   advisory lookup at a store; if not, it goes from the lists, if so, its reason stands at Q-ARCH-1277. The release job stays
   self-hosted (the owner, 2026-12-14: "A").
4. **M8 · copy, move, the trash can and promotion** (the owner's choice of 2026-12-12, [decisions.md](decisions.md#2026-12-12--promotion-is-built-with-m8s-copy-and-move)):
   planned on 2026-12-13 ([m8-plan.md](plans/m8-plan.md): eighteen packages, 39 builder-days, no question for the owner; Q-STOR-741 to
   Q-STOR-750, Q-UI-2076, Q-UI-2077, ADR-480, ADR-481). Two lanes: A M8-1 (the formats cascade on every reason, before the trash), M8-P1
   (the trash engine), M8-P2 (restore), M8-P5 (the screens); B M8-P3 (the copy and move engine), M8-2 (npm), M8-4 (OCI's promotion, OC-8),
   M8-P4 (the dialog); then the copiers of the other formats and M8-P6. M8-1 landed on 2026-12-13: Helm, Go, PyPI, Maven, OCI and Ollama
   take their companions, tags and referrers along on every reason (`delete`, `trash`, `move`, `purge`), OCI's untagged sweep counts
   what the trash holds as live, a purge leaves a path stored again alone (Q-STOR-757), Ansible's `OnItemsRestored` drops a restored
   archive's tombstone (Q-STOR-756), kit check 9 replays every removal per reason (H-3320, H-3391, H-3324, H-852 closed; H-3505 new,
   FU-8's). What it left is M8-P1's (handed to its builder): `Cascade` still removes for good, so nothing may send `trash` before
   M8-P1; a purge runs per operation and never touches a live path; whether the trash itself is journaled; a trashed tag still writes
   OCI's tag history. M8-P3 landed on 2026-12-13: `POST /api/v1/content/copy` and `/move` and a version's `…/copy`, each unit in a
   savepoint of one transaction, `dryRun`, the jobs `items-copy` and `items-move` above the synchronous bound, a move removing with reason
   `move` after the source format's removal check, the contract's `ItemsCopier`, `VersionCopier` and `NoCopy`, kit check 31
   (Q-STOR-751 to Q-STOR-755, H-3500). M8-2 landed on 2026-12-14: npm's copier and
   promotion; a copy's shadowing check is the publish's, once per name before the transaction (Q-STOR-761), the target's writer decides
   claims and ownership for the copy's caller (Q-STOR-762), a refused unit discards what its hooks registered (Q-STOR-763); H-3500
   closed. M8-P1 landed on 2026-12-14: a person's delete, a protocol delete and a cleanup rule's removal in a local repository move the
   files to the repository's trash can, one `trash_operations` row per deletion; an overwrite keeps the replaced content there
   (Q-STOR-746); the collection run purges expired entries by whole operation (Q-STOR-757); the trash is the deletion, so OCI and
   Ollama journal at the trash (Q-STOR-760); `trash {enabled, retentionDays}` in the storage settings (on, 14 days; Q-STOR-749,
   Q-API-531); trashed bytes count in the usage; every query over `items` names `trashed_at` (Q-STOR-750, archtest); a version's folder
   takes its generated items along (H-3513 closed, ADR-484). It fixed M8-P3's `ReplaceWithCopy`, which still set a dropped column: every
   overwrite by a copy had answered `500` since M8-P3, and no test had overwritten by a copy. What it left, M8-P2's: a restore journals
   for OCI and Ollama, or a replay withholds the restored image; a signature attachment of a trashed carrier stays listed until the purge
   (H-3509). `Companion.Generated` stays: Terraform's `SHA256SUMS` and its signature still set it (M8-11 decides). M8-4 landed on 2026-12-14: a
   container image's tag or digest is copied and promoted with its closure (index children, blobs, referrers, attachment tags; at most
   4096 manifests; Q-OCI-336 to Q-OCI-338), a remote copies only what it cached (`oci_not_cached`, Q-STOR-764), a copied signature
   becomes an attachment of the target's carrier without the installation's trust (Q-STOR-765), every copy is judged by the target's
   vulnerability policy, malware scan, image scan and grades as a publish there (Q-VULN-369, Q-MAL-158, ADR-489), and npm's copy moves
   `latest` by the target's guard (Q-NPM-101). What it left: a copy from a remote source is tested at the unit tier only, the grade's
   poke not at all. M8-P2 landed on 2026-12-14: the trash can lists, restores and
   removes for good (`/api/v1/trash-can/operations`, `/items`, `/restorations`, `DELETE /items`, `/purge` as the job `trash-purge`);
   a restore takes whole units, by package within a deletion, each in a savepoint and admitted by the patterns, the quota and the
   shadowing check; a version published again stays in the trash; `artifact.restored`, `artifact.purged` (Q-STOR-747, Q-STOR-767 to
   Q-STOR-769; H-3260 closed); OCI and Ollama journal what a restore brings back (Q-OCI-339, Q-OLL-60); a restore brings a signature
   attachment back (Q-SIG-498). What it left: npm's and Debian's restores are not journaled and NuGet's replay brings a revived version
   back (H-3538, the next M8 package after the copiers); an attachment of a trashed carrier stays listed (H-3509); the Ansible reindex
   after a restore stays whole (H-3505, Q-ANS-155). M8-3 landed on 2026-12-14: a NuGet version is copied and moved as a push into the
   target decides (`nuget_version_exists`, `nuget_symbol_package_exists`, `nuget_version_deleted`, the ID's owner, a move's tombstone),
   its symbols served by key in the target (Q-NUGET-187 to Q-NUGET-189); a copied generated item stays generated (Q-STOR-770). What it
   left: a version copied from a remote has no `.nuspec` in the target (H-3541). M8-P4 landed on 2026-12-14: **Copy to…** and
   **Move to…** in a file's and a folder's menu and **Copy to…** in a version's, one dialog with the target (the first local one by
   default), a folder browse, a dry run reported by version and refusals in the reader's language, **Advanced** for a format that renames
   (Q-UI-2082 to Q-UI-2084, Q-STOR-766). What it left: a virtual target whose deployment target is the source is refused only by the dry
   run (H-3536); a grant that covers another folder of a generic target hides that target (H-3537); the browse reads one page of 1000
   entries for want of a folders-only filter. The copiers of the other formats landed on 2026-12-14: Maven every snapshot build included
   (M8-5), PyPI with its companions (M8-6, ADR-494, and `Descriptor.CopyRenames`: only a format that states it renames, OCI and Ollama),
   Helm with its `.prov` (M8-7), Go keeping its checksums (M8-8), Debian into the target's distributions (M8-9, Q-DEB-158, Q-DEB-159),
   Ansible with its documentation (M8-10, Q-ANS-156, Q-ANS-157), Terraform signed with the target's keys (M8-11, Q-TF-84, Q-TF-85) and
   Ollama under another name or tag (M8-12, Q-OLL-61, Q-OLL-62, `ollama_not_cached`). What they left: a move of an Ollama tag whose
   closure another kept tag shares answers `409 ollama_referenced` for the whole request, a status `content/move` does not list (OCI very
   likely the same; to make a source's refusal a unit's refusal, or let the format's cascade take what nothing else names); the copy
   dialog maps `ollama_not_cached` and Terraform's refusals to "The target refused it."; a public Go module copied into a virtual's member
   counts as private to the checksum relay (H-3545); a Helm chart copied from a remote without its `.prov` arrives unsigned (H-3546); an
   Ansible version copied from a remote takes no upstream signature along (H-3548) and shows its documentation after the target's reindex
   (H-3547); a refused Debian unit can leave a spurious index build (`pendingRaises` survives the savepoint); a copied Terraform version
   whose row is lost cannot be reindexed (H-3549); `package.published` details are not held to the event's schema. M8-P5 landed on
   2026-12-14: the repository's **Trash can** page (More actions), the administrators' `/admin/trash` with **Empty trash can**, and
   Settings › Storage › Trash; one row per deletion named by what was deleted (an image by its tag, Q-API-540), its files with their
   checksums in the details, a restore's reason and **Restore and replace** in the row, a restore job's progress live; the delete dialog
   says how long a deletion is kept; `GET /api/v1/trash-can/settings` for every signed-in caller (Q-API-539, Q-UI-2085, Q-UI-2086). What
   it left: a user whose `deploy` covers one folder gets no menu item and no **Restore** though the server allows it (H-3551, with H-3537:
   a permission check "anywhere in this repository"); files after the eighth of a deletion are only counted (H-3552); the storage page's
   capacity section resets unsaved edits on every live refresh (older than M8-P5). M8-P6 landed on 2026-12-14: `Register` refuses a
   format with package names and the class local that has neither a copier nor `NoCopy` (ADR-480 built, R-STOR-019 and R-STOR-119
   built); a savepoint rewinds every transaction value a kept hook holds (`meta.Rewindable`, Q-STOR-776), which fixed Debian's spurious
   index build and a skipped revision raise of the package writer after a refused unit; npm's and Debian's restores are journaled
   (`npm.version.restored`, `deb.package.restored`, Q-STOR-777; H-3538 closed). What it left: kit check 31's branch for a format without
   copier or reason is unreachable. The leftovers went to two packages beside each other, M8-L1 (the server's) and M8-L2 (the screens').
   M8-L1 landed on 2026-12-14: a move leaves in the source what another kept tag still names and reports it per unit (`kept_in_source`,
   `MoveKeeper`, Q-STOR-778, ADR-506), a public Go module copied into a local repository stays checked through a virtual's relay (Q-GO-42,
   H-3545 closed), a signature file in the trash no longer counts as attached (Q-STOR-779, H-3509 closed), an Ansible restore or copy
   reindexes only the archives without rows (Q-ANS-159, H-3505 narrowed), every format writes `package.published` in its one documented
   shape, kit check 31's dead branch is gone. Open with their reason: H-3546 (Helm: the copy reads no byte to ask for a `.prov`) and H-3549
   (Terraform: a backup repairs what a lost row needs); M8-L3 landed the same day: an Ansible version copied from a remote keeps the
   signatures its upstream published as the target's own rows (Q-ANS-160, H-3548 closed), a NuGet version copied from a remote gets its
   `.nuspec` by the job `nuget-nuspec-extract` (Q-NUGET-193, H-3541 closed), and a move whose source removal still conflicts refuses only
   that unit (tested). M8 is built whole; what stays open of it is H-3546 and H-3549 with their reasons. M8-L2 landed the same day: the copy dialog says why each item was refused, one sentence per code of a closed list `CopyCode` that a
   test holds to every copier's refusals (Q-UI-2090); targets of files are asked for `deploy` without a path, which the permission check
   already answers as "anywhere in this repository" (Q-API-549, H-3537 closed; H-3551 was no gap, Q-UI-2085 corrected); a virtual target
   that writes into the source is left out before the dry run (`deployTarget`, Q-API-550, H-3536 closed); a deletion's files have a page
   of their own (Q-UI-2091, H-3552 closed); the browse asks `files=false` (Q-STOR-780, migration 00264); the capacity section keeps what
   is typed; the property sets' trail shows the list; secrets.md counts 11 sealed columns. `ListChildFoldersDirect` reads its
   partial index alone (RS-38, measured on 4,500 files in 320 folders).
5. **What is begun, built whole; what is left, worked off** (the owner, 2026-12-13, [decisions.md](decisions.md#2026-12-13--this-session-completes-what-is-begun-no-new-registry)): no format of block D is
   begun. Planned on 2026-12-13 in two plans: [formats-completion-plan.md](plans/formats-completion-plan.md) (every begun format
   whole, Hugging Face's L3 included: 40 packages FC-1 to FC-42, 76 builder-days, FC-6 only on the owner's answer to Q-NPM-68, §4) and
   [rest-plan.md](plans/rest-plan.md) (the platform's, the operations' and the test machinery's open rest: 25 packages RS-1 to RS-25,
   50 builder-days, no question). **How a slot is filled:** an M8 package whose dependency has landed first; otherwise, in turn, the
   next package of the formats plan and of the rest plan, each in its plan's lane order. FC-23 and RS-21/RS-22 never run at once (both
   in `internal/bastion`). FU-8 landed on 2026-12-13: a NuGet version's folder is deleted in one request (its `.nuspec` an
   ordinary item, Q-NUGET-185), a model card the upstream fails to serve fails no download (Q-HF-60), a suggestion is marked deprecated
   by its format's named latest; npm's download buttons do not wrap in German (390 px breaks the file page's row the same in English).
   What it left: H-3513 (a version with indexed symbols still answers `409`) and the unused `Companion.Generated`, both handed to
   M8-P1; H-3505 (the Ansible reindex after a restore reads every archive) waits for the next small package, since M8-1 was not on
   FU-8's base. FC-10 landed on 2026-12-13: Hugging Face's local and virtual classes are specified
   (R-HF-020 to R-HF-039, Q-HF-62 to Q-HF-81, ADR-486, [security/huggingface.md](../security/huggingface.md)); read in the clients'
   sources: `hf_xet` checks no hash on a download, so xorbs are synthesized from the stored file and FC-16's chunk index and BLAKE3
   fall away; a repository holds 150 GiB a file, the most an upload session takes. FC-11 to FC-20 change as its report says (FC-12
   and FC-13 grow, FC-14 and FC-16 shrink); FC-11 waits for the owner's Q-HF-78 (§4). FC-1 landed on 2026-12-14: `npm search`
   and `pnpm search` find a repository's packages (`-/v1/search` with `scope:`, `keywords:` and prefixes, a virtual searching its
   members in order, a remote only what it stores, each name through the caller's read and the resolver's claims; Q-NPM-99, Q-NPM-100,
   ADR-488); a package whose `latest` a view hides is not listed (H-3530), a search deciding names one by one reads at most 50,000
   matches (H-3531); its kind scenario runs first in the npm leg. RS-1 landed on
   2026-12-14: named outbound proxies under Settings › Outbound proxies and `/api/v1/system/outbound-proxies` (`409 proxy_in_use`,
   `proxy_default_taken`, a sealed password, bypass hosts, one default per scope `repositories` and `system`), chosen per request by a
   remote's mode or the purpose's default, else the environment; `Proxy-Authorization` goes to the proxy only; a replica that cannot read
   the table does not start (Q-REPO-571 to Q-REPO-573, Q-API-536 to Q-API-538, Q-UI-2080, Q-UI-2081, ADR-490, H-3534, H-3535). What it
   left, for the next small package: the property sets' breadcrumb lacks its list step as the proxies' did, and
   [secrets.md](../developer/secrets.md) counts the sealed columns wrong. FC-21 landed on 2026-12-14: a cleanup rule never removes the
   commit a branch, a tag or a named revision of a Hugging Face remote's stored documents names, `main` included, read as the model's page
   reads them (`formats.ProtectedRef`, R-HF-004, Q-HF-82, Q-HF-83, ADR-499); a deleted tag a client resolved keeps its last commit (H-3554).
   What it left: the class local protects nothing until FC-11 stores refs; no run report says why a version was kept, for any format. FC-26
   landed on 2026-12-14: a Terraform provider's zip is a route of its own that declares its clients' digest check, so with signed links
   switched on the zip may go by a link of the object store while `SHA256SUMS` and its signatures always stream through Quader's check
   (R-STOR-071, Q-TF-86); the terraform set gains Q-TF-38's case of an overwritten object, which each of the three clients must refuse.
   That case first ran in CI with this landing. RS-7 landed on 2026-12-14: `batch-create`, `batch-update`, `batch-get` and `batch-delete`
   under a project's repositories, each entry a savepoint of one transaction, a write batch all or nothing with every refused entry
   pointed at, `repositories.batch_limit` bounding the count (R-REPO-014, R-API-023, Q-REPO-574 to Q-REPO-576, Q-API-542, Q-API-543,
   H-3555, H-3556, ADR-500). FC-3 landed on 2026-12-14: `GET …/npm/packages/{packageName}/versions/{version}` answers a version's
   checksums, size and publisher from what the repository stores, a virtual from the member the tarball would come from (R-NPM-039,
   Q-NPM-104). FC-33 landed the same day: an Ansible collection's `highest_version` is its highest release, a pre-release only without one
   (Q-ANS-158, H-1970 closed). RS-13 landed the same day: `GET /api/v1/system/locks` names each coordination lock's replica and class,
   and `…/system/log-levels/override` raises log levels on every replica for a while, reverted by each replica's own timer (R-OPS-012,
   R-OPS-026, R-API-045, Q-OPS-481, Q-OPS-482, Q-API-544, ADR-502); no screen, the spec names only operations. RS-19 landed on 2026-12-14:
   a project's Owner chooses a pipeline that administers the project (`/api/v1/projects/{key}/ci/provisioning`, a section of the
   project's CI page), with the Owner's role on the operations that declare a project role and only while its writer is still Owner,
   checked on every request (R-CI-041, Q-CI-141 to Q-CI-143, Q-UI-2088, Q-UI-2089, H-3565, H-3566, migration 00263); a delegate gets the
   snippet of a delegated mapping (R-CI-027). FC-2 landed the same day: npm's reindex (`npm-reindex`, a checkpoint per batch, the section
   **Package metadata** of a local repository; R-NPM-035, Q-NPM-106, Q-NPM-107, H-3571). What it left: R-REPO-016's first criterion (a
   reindex brings back deleted rows) holds for no format, npm's and NuGet's included; to be narrowed by a decision rather than rows rebuilt
   from blobs; `npm-reindex.ts` copies `nuget-reindex.ts` (one shared panel before a third format needs one). FC-7 and FC-8 landed on
   2026-12-14: a NuGet remote or virtual repository passes on its upstream's vulnerability information (`nuget.vulnerabilityInfo:
   upstream`, the default on remote and virtual repositories while scanning is off; a virtual renames its members' pages and takes at
   most 16; R-NUGET-023, Q-NUGET-190, Q-NUGET-191, H-3575), and where the mode is `local` every registration entry lists the advisories of
   its version from Quader's data, replacing an upstream's list (R-VULN-032, Q-VULN-370). What they left: a name the repository claims is
   internal and lists no advisory, so a plain local repository's own pushed packages list none (R-VULN-010's rule, held by the test);
   no test shows Quader's list replacing an upstream's on a remote. RS-2 landed the same day: the runtime offline switch
   (`/api/v1/system/proxy-offline` with `If-Match`, `409 offline_by_configuration`, the section **Offline** of Settings › Storage, every
   replica within the poll through `upstream_state`; switching on is journaled for a restore; R-REPO-031, R-UI-034, Q-REPO-577, Q-REPO-578,
   Q-API-551, Q-UI-2094, ADR-509, migration 00265). It stops remote repositories, mirrors and the upstream test, not the installation's
   other outbound clients (H-3574: the advisory sync, CI's and OIDC's keys, the signature trust roots); a fetch already sent completes
   (H-3573). RS-8 landed the same day: a new repository starts as a **repository set**, a local, a remote of a well-known upstream and a
   virtual over both in one transaction (`POST …/repositories/quick-setup`, each part a savepoint of RS-7's batch, a refused part named
   by its pointer and rolling back all three; the chooser offers the set first, the keys under **Advanced settings**, the title "New npm
   repository set"; R-REPO-015, R-API-023, R-UI-023, Q-REPO-579 (a remote is created, superseding Q-REPO-385), Q-REPO-580, Q-API-552,
   Q-UI-2095, Q-UI-2096, ADR-512). What it left: the e2e specs 02 and 22 click **One repository** first and run on the kind cluster only.
   FC-37, FC-38, FC-39 and FC-35 landed the same day: Maven's setup writes `${env.QUADER_TOKEN}`, the form Maven 4 expands (read in its
   source; Q-MVN-49, H-3474 closed); a Debian remote's settings remove its upstream keys after a confirmation (R-DEB-020, Q-UI-2097); an
   OCI virtual behind an endpoint with a tag range is run through in the `oci` area (R-OCI-057); PyPI's removals take no removal locker,
   since its fill and copy lock an item row before the package row (Q-PYPI-60; Q-HELM-29's reasoning corrected). What they left: no
   integration step for the Debian removal (a PATCH of `null`, a mirror's `422`), for the next package in that area. FC-14 landed the same
   day: the leaf `internal/formats/huggingface/xet/` reads Xet's chunks (schemes 0 to 2, LZ4 by `github.com/pierrec/lz4/v4`, BSD), xorbs
   and shards within their bounds and writes scheme-0 chunks, with fixtures recorded once with hf_xet 1.8.2 against a local stub
   (`hack/xet-fixtures/`; R-HF-032, Q-HF-84); hf_xet uploads xorbs and shards without their footers. Left for FC-15: a shard's length
   charged to the request's work memory. FC-24 and FC-25 landed the same day: a Terraform virtual serves a module archive from the member
   whose download answer named it (`?qdr_member=`, Q-TF-87, H-3049 closed); a remote's upstream signature of `SHA256SUMS` is a
   signature of the role `registry`, checked with the keys of the stored download answer, listed in the panel and judged by the gate, so a
   remote with `onlyVerified` serves a provider only once it is released (R-TF-016, Q-SIG-499, H-3041 closed, H-3583); the restore runbook
   says to repeat every key promotion made after the backup (H-3044 closed). What they left: whether OpenTofu and Terraform keep the
   archive's query (the `terraform` e2e set shows it); a remote's provider zip gets no receipt attestation (R-SIG-044 names every zip).
   RS-14 landed the same day: `POST /api/v1/system/caches/flush` empties every in-process cache on every replica through the area `cache`
   and invalidates every remote's misses, no Valkey key (R-OPS-047, Q-OPS-483, Q-OPS-484, Q-API-553); a remote's or virtual's settings
   carry **Cache** with **Invalidate cache**, everything by default, prefix and scope under **Advanced** (R-UI-011, Q-UI-2098, Q-UI-2099:
   no button for the installation-wide flush). What it left: the manual's repository pages stand at their word limit. RS-9 and RS-10
   landed the same day: the spec's status lines say what is built (R-API-048, R-UI-028, R-SIG-028, Q-CUR-22, the command-line logins;
   R-STOR-008 and R-HA-013/022 excepted), the import has no end-to-end test by the owner's rule of 2026-11-20; a virtual repository lists
   another virtual of its format, `effectiveMembers` expands depth first with each entry's chain, `virtual_cycle` and `virtual_too_deep`
   (`repositories.max_virtual_depth`, default 5), two saves cannot close a cycle (`pg_advisory_xact_lock(4, 1)`), the picker offers
   virtual candidates and shows the order through them (R-REPO-018's model, R-UI-022, Q-REPO-581 to Q-REPO-583, Q-API-554, Q-UI-2101).
   Requests do not pass a nested virtual until RS-11: routing leaves a virtual member out, and the readers R-REPO-018 names read the flat
   list. What it left: a deploy target must still be a direct local member (RS-11's); the repositories manual page is at its word limit.
   FC-36, FC-34 and FC-40 landed the same day: a local Maven repository's page uploads a POM and its files, each `PUT` at its path through
   `/files/`, the coordinates read from the POM and its parent, a snapshot refused (R-MVN-006, Q-MVN-50); Galaxy's `PATCH` of a
   collection's `deprecated` goes through R-API-085's operation and answers at once, where galaxy_ng answers a task (R-ANS-060, Q-ANS-161,
   H-2163 closed, H-3596); the format pages' status lines say what is built, and the upstream registries page lists every format's
   (FC-40). What they left: R-OPS-049's Terraform row names a mirror unit no Terraform code lists; the manual's picture of the upstream
   registries may show fewer than its table. FC-5 landed the same day: npm trusted publishing, the exchange at the host root (npm 11) and
   below every npm registry URL (pnpm 11, Yarn 4) into the generic CI exchange, a token bound to the one package for read and deploy,
   `403 scope_not_granted` without deploy of it, `npm.trusted_publishing` (`enabled`, `token_ttl` 15m), the chart's edge rule for the
   registry-relative route on HAProxy and the Gateway API (R-NPM-022, Q-NPM-108, Q-NPM-109, Q-CI-144, Q-HA-553, H-31 live, H-3591); what
   each client sends is read in its source. Its e2e case (`TestNPMTrustedPublishing`) first runs in CI with this push. What it left: an
   ingress-nginx or Traefik edge sends the registry route to `packages` (H-3591); the owner's HAProxy needs `path-type-order` (§4).
   RS-20 landed the same day: whoami gives a session's end, a non-modal dialog five minutes before it offers **Sign in again**
   (WCAG 2.2.1), and `/admin/settings/auth` shows the lockout rule with **Unlock** beside the lock and says that multi-factor
   authentication and password rules belong to the identity provider; `/admin/settings/sign-in` is gone, one page holds sign-in
   (R-AUTH-028, R-UI-002, R-UI-032, R-AUTH-040, Q-AUTH-686, Q-AUTH-687, Q-UI-2104, Q-UI-2105, H-3593). A version cell's verified badge says
   **Verified** alone, its visibility on the line below, so a German PyPI table fits at 1,024 px (Q-UI-2106; §3's finding closed). What it
   left: that table has 1.7 px to spare, a wider version cell stacks it again; a sortable header's arrow going under its last word would
   free more but reverses Q-UI-1666 for every list.
   RS-3 landed the same day: client certificates under Settings (`/api/v1/system/client-certificates`, a sealed key, the chain bounded at
   64 KiB, stored and deleted, never changed), a remote names one and presents it, `quader_client_certificate_expiry_timestamp_seconds`
   with the 14-day warning, a TLS alert from the upstream is `502 upstream_tls_failed` outside the circuit; `remote.headers` with the
   names the spec refuses, a sensitive value kept under the header's name; the object store's `proxy_credentials_file` sent through the
   outbound layer, the chart mounting it from a Secret; migration 00266 (R-REPO-034, R-REPO-036, R-STOR-034, Q-REPO-584 to Q-REPO-586,
   Q-API-556, Q-STOR-782, Q-UI-2102, Q-UI-2103, H-3589, H-3590). What it left: H-3589 and H-3590 (§2, §4); the storage page has no link to
   **Client certificates** (R-UI-034); no alert rule ships for the expiry gauge, the manual gives the PromQL; the Terraform provider has no
   `headers` (no write-only argument inside a list of objects).
   **The owner answered the open questions on 2026-12-14** (asked one at a time): Q-HF-78 (a), every file of a commit is an item of
   its version, gross counted per commit (FC-11 starts); Q-NPM-68 stays (a), "Wie heute ist denke ich erstmal okay.", and asked again
   the same day (d), "Sofort klare Ablehnung" (FC-6); H-3590 (a), a client certificate stores the hosts it may be presented to (RS-26, with RS-3's rest); Q-HA-72 (b), `packages`
   serves npm's exchange below a registry URL on every edge, the regular-expression rule goes (FC-43); the small runner class runs its
   Docker containers in the pod's budget with two CPUs requested (flux-runner 88a6df1, [decisions.md](decisions.md#2026-12-14--the-small-runners-docker-containers-in-the-pods-budget)).
   FC-4, RS-11, FC-41, FC-42, RS-21 and RS-22 landed the same day. FC-4: a virtual npm repository rewrites tarball-URL dependencies to
   `-/external/<remote>/…` for the generic remotes of its project it names (`externalDependencies`, a detail setting), served by that
   remote for the caller through the host's hand-over to a files serving (R-NPM-034, Q-NPM-111 to Q-NPM-113, ADR-525). RS-11: a request
   resolves through a nested virtual repository, each virtual on the chain admitting it by its patterns, pins and gate; every reader of
   the member list reads the effective list (R-REPO-018, Q-REPO-587 to Q-REPO-590, Q-VULN-371; H-351 and H-327 closed). FC-41: a generic
   repository in the Maven 2 layout (`generic.moduleLayout`) keeps the newest versions of each module by a cleanup rule and answers a
   module's latest version (R-GENERIC-012, Q-GENERIC-48, Q-GENERIC-49, ADR-523, Maven's layout and version leaves shared as
   `internal/formats/maven2`); FC-42: a generic remote answers the SHA-256 its upstream states for a file it has not stored
   (R-GENERIC-013, Q-GENERIC-50). RS-21: Terraform's discovery and an Ollama pull work through a Bastion on a bound host (R-BAS-057,
   R-AUTH-050, interface version 26; H-3000 and H-3118 closed); RS-22: an anonymous `/v2/_catalog` at a Bastion is answered from the
   public catalogue, never forwarded (R-BAS-099, Q-BAS-563 to Q-BAS-565, ADR-524). What they left: Yarn 4 sends no credentials for a
   tarball URL, so a private generic remote fails with Yarn (H-3603); a mistyped key of `externalDependencies` is skipped silently
   (Q-NPM-112); the effective member list still lists what lies below a disabled nested virtual, which the resolution skips (Q-REPO-588);
   the anonymous catalog is empty while the web interface is off (Q-BAS-565); H-3600 (a redirected file has no digest until stored);
   §2's two items of FC-41.
   FC-23, RS-26, FC-11 and RS-4 landed the same day. FC-23: a Bastion's list of a Hugging Face model's commits names each by its
   branches and tags, dates it and opens on the newest, the catalogue builder reading every list with `include=refs` and
   `include=declaredSize`, and a ref that moves to a stored commit renders the model again (R-BAS-104, R-BAS-105, Q-HF-91, Q-BAS-566;
   interface version stays 26). RS-26: a client certificate stores the hosts it may be presented to, 1 to 20 patterns fixed at
   creation, a remote whose upstream host matches none refused with `422 certificate_host_refused`; a client with a certificate has
   two transports, one that never presents it (H-3589 and H-3590 closed); the storage page links **Client certificates**;
   `QuaderClientCertificateExpiring` warns from 14 days before the end (R-REPO-034, R-UI-034, Q-REPO-593 by the owner's (a),
   Q-REPO-594, Q-API-558, Q-UI-2112, Q-UI-2113, Q-OPS-485, ADR-526, migration 00267). FC-11: Hugging Face's class local stores each
   commit with its files, branches and tags and answers model info, tree, paths-info, refs, the revisions and `resolve` from them; all
   21 routes of L3 are declared, a write not yet built answers 501, a Xet read or a page 404; a commit's files are removed together
   (R-HF-001, R-HF-020, R-HF-021, R-HF-036 in part, Q-HF-78 by the owner's (a), Q-HF-86 to Q-HF-88, migration 00268). RS-4: a generic
   remote with `cache.storeArtifacts: false` streams each file to its client, hashed on the way and the last part held back until the
   digest matches, and stores nothing; a format opts in by its descriptor's `PassThrough` and kit check 32, a repository whose malware
   or signature gate needs a stored copy refuses it at save (R-REPO-044, Q-REPO-595 to Q-REPO-597, Q-UI-2114, ADR-528, H-3610,
   H-3611). What they left is in §2.
   RS-12, FC-6, FC-43 and FC-12 landed the same day. RS-12: a file is deployed from content Quader stores without its bytes
   (`Quader-Deploy-By-Checksum: ?1` with a SHA-256 `Repr-Digest` and an empty body, or transparently on `Expect: 100-continue`;
   `404 content_not_found` alike for content unknown and unreadable), and the file search takes `property=key=value`, at most ten
   pairs, with a **Property** field in the Files search (R-STOR-008, R-API-026, R-API-028, R-UI-015, Q-STOR-783 to Q-STOR-785,
   Q-API-559, Q-UI-2116, H-3613, H-3614). FC-6: pnpm's unpublish or deprecation through a virtual repository is refused at once with
   `400 npm_virtual_rev` naming the deployment target, the merge's `_rev` recognised by its form `0-<hex>` (R-NPM-009, Q-NPM-68 (d));
   FC-43: `packages` serves npm's exchange below a registry URL on every edge, the regular-expression edge rule is gone, every path
   `Prefix` again (R-HA-037, R-NPM-022, Q-HA-72 (b), ADR-155 amended, Q-HA-553 superseded, H-3591 closed). FC-12: Hugging Face's
   local class takes `create_repo`, `delete_repo`, preupload, the NDJSON commit with `parentCommit` (`412` when stale), branches and
   tags from its clients, kept and LFS files linked by digest through the new `Ingestor.Stored` (R-HF-021 to R-HF-026, R-HF-036,
   Q-HF-92 to Q-HF-95, H-3617 to H-3619, ADR-532; contract version stays 24). The collapse test of the `e2e (npm)` set counts only a
   lock the flight adds (§3). What they left is in §2.
   RS-15, RS-5, RS-23, FC-16 and FC-17 landed the same day. RS-15: `/api/v1/` compresses JSON answers of 1 KiB and more with gzip when
   the client accepts it, never an answer that can carry a secret: the property that carries one is marked `x-quader-secret` in the API
   document and every operation reaching it is found (19 today), with a check of the bytes for a Quader token behind it; a synchronous
   handler that has not answered within `api.handler_timeout` (30 s) gets `503 handler_timeout`, an operation marked
   `x-quader-duration` excepted; a raw download names its content type from Quader's own table of file names, no longer from Go's
   `mime` package (R-API-017, R-OPS-034, Q-API-560 to Q-API-562, Q-OPS-486, Q-OPS-487, H-3623, H-3624, ADR-534). RS-5: a remote's
   metadata document a client uses is noted per replica and written once a minute; `remote-cache-cleanup` removes the documents unused
   past the period with the rules that keep files (R-REPO-046, R-STOR-045, Q-REPO-600, Q-REPO-601; H-2583 closed, H-3627). RS-23: the
   model check reads joblib's seven compressed containers; kit check 33 holds a format's file properties to its namespace; a Bastion
   shows a model card's images and names a model's commits in its crawler text; the client-certificate field offers only certificates
   for the upstream's host, one host-pattern rule (`internal/hostpattern`) serving every check; turning pass-through on is refused at
   save under the installation's malware switch (Q-REPO-598, revising Q-REPO-595); the cleanup editor offers release lines for Maven,
   Helm, PyPI and Go as the server accepts them; a format setting's choice is as wide as its longest value (R-MAL-044, R-STOR-020,
   R-BAS-107, R-BAS-121, R-REPO-034, R-REPO-044, R-STOR-038, Q-MAL-159, Q-BAS-568, Q-BAS-569, Q-UI-2117, Q-UI-2118). FC-16 and FC-17:
   `huggingface_hub` reads a file above `huggingface.xet_read_threshold` by Xet from both classes, its read token a registry token of
   its own kind, its xorbs synthesized from the stored file under the download limits (R-HF-029, R-HF-033, R-HF-034, Q-HF-68,
   Q-HF-97 to Q-HF-101, ADR-535; H-2921 closed, H-3625, H-3626). What they left is in §2. FC-13, FC-27, RS-17 and RS-16 landed
   the same day. FC-13: a local Hugging Face repository takes LFS uploads: the batch answers each object (no action for one stored or
   already uploaded, one URL with `verify` up to a part, numbered parts and a completion above), the transfers write into an upload
   session found by the object's SHA-256 under an upload grant of the request's token, and a commit's `lfsFile` line takes the caller's
   assembled upload and ends its session in the same transaction (R-HF-021, R-HF-025, R-HF-027, R-HF-028, R-HF-038, Q-HF-102, Q-HF-103,
   ADR-537; ADR-486's upload grant built, H-3518 live). FC-27: a remote serves a Terraform module of a GitHub repository's subdirectory
   itself, the archive stored whole and answered as `archive.tar.gz//<dir>`, through a virtual too (R-TF-017, R-TF-020, Q-TF-60 revised
   to (b), ADR-539; H-2963 narrowed, H-3632). RS-17: the chart creates its Gateway, sets the Services' traffic policy, source ranges and
   IP families, and gives every Deployment of the roles init containers, sidecars and a lifecycle; the rendered objects are validated
   against strict schemas; the migration refuses a backup role without its grants (R-HA-014, R-HA-028, R-HA-038, R-HA-044, R-HA-046,
   R-HA-053, R-BAK-015, Q-HA-556 to Q-HA-558, Q-BAK-132, H-3633, H-3634). RS-16: an administrator collects a support bundle of every
   replica's diagnostics, redacted by what a value is, and downloads it as one tar; a bundle expires after seven days (R-OPS-019,
   R-OPS-027, R-API-045, Q-OPS-489 to Q-OPS-491, Q-API-563, Q-API-564, migration 00269, H-3630, H-3631). What they left is in §2.
   FC-18, RS-6 and FC-15 landed the same day. FC-18: a Hugging Face virtual repository resolves each model to one member (claims and
   pins, then a local member, a remote whose cache holds it, the remotes' upstreams) and runs every write on its deployment target, its
   answers naming the virtual; the first create of a model a remote member serves needs `manage` and is audited (R-HF-021, R-HF-022,
   R-HF-035, R-REPO-048, R-REPO-065, Q-HF-112; H-3617 closed, H-3641). RS-6: an endpoint that does not restrict serves one rendition of
   a filtered document; a file's page shows the type its download is served with; a management API timeout that the shutdown cannot
   wait out stops the start; a size's default reads in its largest exact unit; a remote's cleanup says cached content; the manual shows
   npm trusted publishing from a GitLab job (R-EP-018, R-OPS-034, R-API-017, R-OPS-028, R-STOR-045, R-NPM-022, Q-API-565). FC-15:
   `hf_xet` uploads into a local repository: the Xet token gains its write half, the CAS routes hold an upload's xorbs as upload
   sessions of one group, and a shard's files are reassembled into sessions the commit takes (R-HF-029 to R-HF-031, R-STOR-011,
   R-STOR-117, Q-HF-107 to Q-HF-109, ADR-541; H-3635 to H-3637, H-3646). What they left is in §2.
   RS-18 and FC-20 landed the same day. RS-18: a database ahead of its bucket answers `503`, never `404`, for a local download (the
   lag window's integration case in `files`); the cross-site failover measured once with two kind clusters: RTO 30 to 34 s, the
   database's RPO 0 (R-HA-026, Q-HA-559 to Q-HA-561, H-3644). FC-20: the set `huggingface` gains one case of five steps with `hf`:
   an upload by the LFS batch and one by Xet, a branch and a tag, a 2 MiB read by Xet and a read through a virtual repository; every
   step passed against the server as it stood (R-HF-039, R-HF-026, R-HF-028, R-HF-030, R-HF-034, R-HF-035; about 11 s locally).
   RS-24 landed the same day: the shot `upstream-registries` had never been compared by any render (its screen's walk never took
   the state the shot names), so a render now fails for a docs shot of its screen whose state it never compares; the cleanup seed
   repairs a rule a reused instance's schedule ran; the members screen's renders open the remove dialog; a byte count is no longer
   masked as a digest (R-UI-276, Q-UI-2128, Q-UI-2129). The gate's purge before every render run can go now (§3).
   RS-27 landed the same day: the chart's own Gateway carries Quader on its HTTPS listeners alone (`sectionName`; an HTTP listener
   only with `gateway.create.routeHTTPListeners`, for TLS ended in front of it; Q-HA-562, H-3634 closed); the chart refuses an API
   role's handler timeout that the pod would refuse at start (R-API-017); an archtest rule refuses pprof labels in Quader's code
   (R-OPS-027, H-3631 kept dormant); `quader admin storage verify` ends a connection after three copies in a row found its store
   unreachable, reports the copies not checked and goes on with the others (R-STOR-058, Q-STOR-786; Q-HA-561 notes it and keeps (a));
   an LFS batch measured once: two or three statements an object (R-HF-027). FC-19 landed the same day: a local or virtual Hugging
   Face repository's toolbar has **Upload files** (one commit of chosen files or a folder, sent through the format's own write routes
   with the caller's upload token, a file above 1 GB left to `hf upload`); a local commit is named by its branches and tags, else by
   its summary and date, its hash in Details; the setup and guide show `hf upload` and both ways a file travels; the model's and the
   commit's URL redirect to their pages; a stored file's download URL, and so a Bastion's, is its `resolve` URL (`DownloadPather`);
   the first create of a model writes `package.published` (R-HF-021, R-HF-022, R-HF-037, R-API-029, R-ARCH-008, Q-HF-113 to
   Q-HF-116, Q-UI-2124, ADR-543; H-3641 closed, H-3626 narrowed to the Bastion's Xet).
   RS-28, FC-30, FC-28 and FC-29 landed the same day. RS-28: the remote cache cleanup drops the rows a removed metadata document
   produced, in the transaction that removes the entry (`formats.DocumentRowsDropper`, kit check 34; npm keeps a cached tarball's
   version facts, Helm's index takes its entries, Debian's rows go with an index's last stored copy; R-STOR-045, Q-STOR-787,
   Q-STOR-788, ADR-551; H-3627 closed, H-3650, H-3651). FC-30: `terraform login` and `tofu login` sign in through the approval page,
   the authorization code grant with PKCE and a loopback redirect, `login.v1` in the discovery document; the login issues a personal
   access token that reads every Terraform repository (R-AUTH-036, R-TF-002, Q-TF-91 to Q-TF-93, Q-AUTH-688 to Q-AUTH-690,
   Q-API-566, Q-API-567, Q-UI-2132, Q-UI-2133, ADR-550, H-3654, H-3655, migration 00270). FC-28: a module version shows the READMEs
   of its submodules and examples, each a view addressed by `//modules/<name>` (migration 00271; H-3632 closed). FC-29: its inputs and
   outputs from the `.tf` files, read with `hashicorp/hcl/v2` bounded and without evaluation, and `required_version` declared as the
   runtimes `terraform` and `opentofu` (R-TF-022, Q-TF-16 revised, Q-TF-88 to Q-TF-90, R-VULN-038, ADR-548).
   FC-44, FC-46 and RS-29 landed the same day. FC-44: an LFS batch looks up its objects in one statement of each kind, 3 or 4
   statements a batch (measured for 1,000 objects: 2,002 to 3,004 statements and 12 to 22 s before, 0.17 to 0.69 s after; R-HF-027,
   ADR-546). FC-46: every commit to a local model writes `package.published`; the view passes each version's repository and class,
   so a local model's page names the commit `main` points at; a commit no ref names shows its summary; the render seed holds a local
   model of three commits and a virtual, and the docs shots' mask takes `kB` (R-HF-014, R-HF-022, R-HF-026, R-HF-037, R-HF-039,
   Q-HF-117). RS-29: a format declares each probe as one file or its version, and the kit holds each to what it downloads (R-REPO-065,
   ADR-552); a file search by a property reads the files that carry the pairs first (a value no file carries: 22 ms to 0.1 ms at
   100,000 files; one every file carries: 62 to 100 ms; the plan measured beside R-API-028, Q-API-559); the empty answer of such a
   search is rendered; deploy by checksum's cases run on the property cases' stack (0.9 s alone, 0.3 s there). RS-25: a render state
   no longer waits after the window shrinks back (5,029 waits of 246.6 s became bare resizes of 11 s in a full pass; derived 12 to 14 s
   a CI render leg); every recorded field but sizes and per-run URLs was identical across two full passes on fresh instances.
   RS-30, FC-31 and FC-45 landed the same day. RS-30 (with FC-32): the package search and its suggestions find a version by its wiki
   text only for a caller who may read that wiki (`formats.ViewWikiFinder`, kit check 15's wiki part, a wiki-only match ranked below
   every other); Terraform finds a provider by a resource's name, `aws_s3_bucket` finds `hashicorp/aws` (R-API-029, Q-API-568,
   Q-API-569, Q-TF-82 revised, H-3656, ADR-555, migration 00272). FC-31: a remote of the OpenTofu Registry fetches its providers'
   documentation in the job `terraform-provider-docs` after the first zip, only under an OSI-approved licence, at most 5,000 pages;
   a remote of registry.terraform.io fetches none, since its terms forbid scraping and storing a significant portion of its content
   (R-TF-024, Q-TF-94 to Q-TF-98, H-3652, H-3653, migration 00273). FC-45: a Bastion serves a Hugging Face file read by Xet: it
   forwards the token and the reconstruction, keeps the file once and synthesizes its xorbs, and refuses a Xet upload at its first
   request; the main installation refuses a forwarded read of a writing route (`403 read_only`; R-HF-034, R-BAS-019, R-BAS-021,
   R-BAS-095, Q-BAS-570 to Q-BAS-572, Q-HF-118, H-3626 closed, H-3648, H-3649, ADR-554, interface version 27).
   FC-47, FC-48, RS-31, FC-49 and RS-32 landed the same day. FC-47: Ansible declares the rows its fill writes from documents and
   drops them with the removed document, a held collection's or role's rows kept (Q-ANS-162, H-3650 closed, kit check 34 runs for
   Ansible). FC-48: a Debian package whose index rows went queues the parse of the indexes that could list it and waits at most
   10 s before its digest is checked (Q-DEB-160, Q-DEB-161, H-3651 closed). FC-49: a flat Debian remote's indexes were never parsed,
   since the parse read them by hash at a path with a `.` segment that the client path rules refuse; a flat directory's index is
   now read at its plain path, so its package files are verified; a scope's parse runs again only after the not-found period
   (R-DEB-021, R-DEB-023, Q-DEB-162, Q-DEB-163, H-3659). RS-31: a local or virtual Hugging Face setup names a model of the
   repository (Q-HF-121); a suggestion asks about the latest version with its repository and class; a list's chip row keeps its
   first chip before "+N more" (Q-UI-2134); the Hugging Face kit fixture plans four files; kit check 15 fails a description
   search that finds wiki text; the UI development profile gives the anonymous class the read budget, so a render pass meets no
   `429` (Q-UI-686); the German npm file page is a render state. RS-32: the description search's SQL of npm, NuGet and Ansible is
   held to finding no version by its wiki text, and Ansible's in-memory port searches as its SQL does (Q-API-570, H-3656 closed).
   FC-50, RS-33, RS-35, FC-51, RS-34, RS-37 and FC-52 landed the same day. FC-50: APT 3.0.4, 2.8.4 and 2.6.2 ask a flat directory
   for its index by hash (measured against the stub), so a flat directory's by-hash path is a by-hash file of the remote; a path
   the client path rules refuse is refused as `invalid_path` (Q-DEB-162 revised, Q-REPO-602, H-3659 closed). RS-33: no leak, the
   gates already treated a model card as wiki content; Hugging Face's catalogue fact `Wiki` is set, kit check 15 runs for it and
   for NuGet for real (Q-HF-122). RS-35: a Bastion's catalogue asks for a version's documentation tree only where the version
   announces it (Q-BAS-574). FC-51: the housekeeping removes the SHA-512 by-hash copies APT fetches, matched by the stored file's
   SHA-256 (Q-DEB-164). RS-34: the Bastion engine's tests wait for the work their requests left running. RS-37: a Bastion's fill
   owns its request from the main installation's answer on, so a client that leaves then no longer costs the fill (Q-BAS-573).
   FC-52: the Debian gate's memory of parses is the replica's, not the process's, and a stored SHA-512 copy keeps its index's rows
   (Q-DEB-165).
   RS-36 and FC-53 landed the same day, with a fix of the render check `clipped`. RS-36: a render walk's act notes at each of its
   still frames whether a finite animation runs and looks once more after one ran, so what an animation's end begins is waited for
   also when the animation ended during the watch. FC-53: the Debian gate tells a parse that failed and waits for its retry from one
   that ended; it neither waits for nor remembers the former, so the next fill moves the retry to now (Q-DEB-163). The check
   `clipped` counts the gap of the row a cut text shares with the next control as spacing, not as room (R-UI-173).
   RS-38 landed the same day without a change of the product: Hugging Face journals neither a removal nor a restore, so a replay
   withholds nothing a restore brought back (held by `TestR_HF_025_…`); its lookup by SHA-256 and `ListChildFoldersDirect` read
   indexes (plans beside the statements). It found H-3665: seven formats journal no removal, so a backup older than a removal
   serves the removed artifact again (SW-3). FC-54, RS-41, RS-40 and RS-39 landed the same day. FC-54: the handler bound starts before
   a Debian index state's wait, and both were 30 s, so a wait that ran to its maximum was always cut off with `503 handler_timeout`
   (chain 19's red `e2e (deb)`); `Bound` hands its cut to the handler as a context value and the wait ends before it with the state
   it reached (Q-DEB-167, R-DEB-014, R-API-017). RS-41: a remote's block keeps a namespace it covers whole from the upstream in
   search, level listings (answered from what is stored) and site links (H-2470, H-2469, H-3485 closed; Q-CUR-278, Q-CUR-279); the
   explanation of an external-marking group answers for an external member (H-2740 closed, Q-AUTHZ-451); H-3669 new: a lookup by
   exact name still sends a blocked name. RS-40: a cleanup run's preview and report name every version its rule matched but kept,
   with the reason and its detail (latest, exception, withheld, a dist-tag, a suite's newest, a ref), counted in `kept` (migration
   00274; Q-STOR-790, Q-STOR-791, Q-API-571, Q-UI-2136). RS-39: a crafted pickle held a scan slot 20 to 38 minutes, past the call's
   16-minute deadline, while the next upload waited; the walk now reads at most 2^27 opcodes of a blob and ends `past_bound`, the
   worst case measured 30 s, a weights pickle about 10 GB/s as before (Q-MAL-160, Q-MAL-161, ADR-563; H-3666 stays: a row keeps its
   slot until its walk ends). SW-2: a `/files/` read of a package-format virtual repository serves the file its members store, each
   member decided as a read through the virtual repository, a remote member from what it stores only (H-3234 closed, Q-STOR-795).
6. **The agent harness, from the next session on** (the owner, 2026-12-14: "Es soll also ausgearbeitet aber nicht bearbeitet
   werden"): planned in [agent-plan.md](plans/agent-plan.md) with his thirteen decisions: a chat in Quader's UI on the model endpoint
   the instance administrator enters, which reads, navigates and fills every view and form while the user's click saves; the manual's
   hybrid search in a docs-search pod of its own (PostgreSQL with pgvector and Quader's own `docs-search` binary on hugot), started on
   request, and centrally at `quader-docs.guided-traffic.com/mcp` for every agent, rate-limited. Nine packages AG-1 to AG-9, about
   21 builder-days. **How a slot is filled:** AG-1 (the measurement) and AG-2 (the spec) first, then each package once the packages
   its row names have landed. Built after the formats and rest plans' packages that still run.
7. **The sweep of 2026-12-14** (the owner: "Bitte starte nochmal einen Suchlauf nach offenen Features und Bugs der bestehenden
   Komponenten"): four read-only searchers read the spec's promises, the platform's and the formats' open gaps, CI, the issues and the
   owner's installation; 65 findings became [sweep-plan.md](plans/sweep-plan.md): 21 packages SW-1 to SW-21, about 37 builder-days,
   eight questions decided by the development agent, one for the owner (H-2883, §4). RS-38 to RS-41 and UT-14 run beside it (RS-41
   is the sweep's first: a namespace block that still told the upstream the namespace, and the effective read's explanation of an
   external-marking group). **How a slot is filled:** the sweep's packages in its table's order, each once the package its row names
   has landed; two packages that own the same files never at once. SW-1, SW-2, SW-3, SW-12, SW-14, SW-22 and SW-23 landed on
   2026-12-14, SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 on 2026-12-15, then SW-7, SW-17, SW-18, SW-20,
   SW-21 and SW-25, then SW-19, SW-24, SW-26, SW-27, SW-28, SW-30, SW-32, SW-33 and SW-34, then SW-31, SW-35 to SW-39 and
   SW-41, then SW-15, SW-16, SW-29 and SW-42 to SW-46, then SW-40 and SW-47, then SW-48 and SW-49, then SW-50 and SW-51, then SW-52: the sweep and its follow-ups are done. SW-52: npm's and NuGet's search and a
   Bastion's documentation search find a word PostgreSQL's parser splits (`00e3f8`: `00e3` and `f8`), by itself and by its start,
   because the question goes through the parser the vector went through; the architecture test refuses a cast to `tsquery`
   (Q-NPM-115, Q-NUGET-198, ADR-619). SW-51: a client's take-over of a background download
   opens no yield window, on another replica through the signal `flight_takeover` that names the one download, so a first pull no
   longer holds the remote's background work back for 30 s; a client that waits for a slot still does (Q-REPO-604). SW-50: a remote's signature fetch
   starts right after a pull, because a client's download no longer holds it back for half a minute (Q-SIG-501). SW-48: a Helm
   or Go remote's cached version lists who depends on it as soon as it is stored, and Go, Helm, PyPI and OCI repositories offer
   their wiki level, which decides who reads a version's README (R-API-086, R-AUTHZ-034). SW-49: a virtual repository's version
   page and its signature gate read the attachments in every member the caller reads the version through, as a pull does, so a
   signature its local member holds for an image another member serves counts (Q-SIG-500). SW-40: sizes and counts
   stand at the end of their column in every table, held by the render check `column-side`; a column holds its declared least width
   only up to its widest value, so the upstreams' list no longer wraps; the cleanup's words follow its unit, tags or files
   (Q-STOR-804, Q-UI-2155; H-2173 deleted). SW-47: the item lookup of a download runs only the parts its request asks for, each
   on a plan its connection keeps, and costs the database about half the statement time (migration 00282; Q-ARCH-1297).
   The builders that were in work ran to their end; from here one builder at a time (the owner, 2026-12-15:
   "Vorhandenes laufen lassen dann erstmal auf 1 Builder reduzieren.").
   SW-29 and SW-44: a download asks the database once, outside a transaction and bounded by its context's deadline, for a lookup
   planned once per connection (the PL/pgSQL function `live_item`, migration 00280; Q-HA-565, Q-ARCH-1292), and the scan pressure
   read after every flush of the download statistics no longer compiles with JIT (migration 00281; Q-HA-566). SW-42: the tab
   Upstream follows SW-38's licence rule for a NuGet upstream, and a version whose README is missing or empty opens on its first tab
   with content (Q-NUGET-197, Q-UI-2156). SW-43: a render pass's sheet and report count only what the pass rendered (Q-UI-2157).
   SW-45: a docs shot's snapshot no longer changes with the hour it is taken at, and a Hugging Face model without a card says so in
   the card's words (Q-HF-125). SW-16: the coverage check refuses a test that holds a built requirement as not built, and 31
   built requirements are named by the tests that hold them (Q-ARCH-1293). SW-15: the specification and the security pages say
   what the code does today (nine closed gaps deleted; the Bastion's, Helm's and Maven's gaps the code made live marked so;
   R-AUTHZ-034's wiki table names every format; the requirements nothing builds yet say so), and Go's module lists and OCI's tags
   lists of every class are tested for naming only what an endpoint exposes (R-GO-021, R-OCI-057; H-295 dormant). SW-46: the
   built requirements SW-16 found without a test have one (R-HF-015, R-SIG-027), and the coverage record reads the built web
   interface's tests and each leg of the nightly platform matrix (R-BAS-116, R-UI-001, R-HA-049). SW-41: the vulnerability findings lists leave out what a request's examination found for a reader who may not
   decide, and a refused examination is stored as a code the deciders' tab says in their language (migration 00279; Q-VULN-374,
   Q-CUR-284, Q-UI-2154; H-3701 narrowed). SW-35: a cleanup rule on a remote Ollama repository removes cached model tags as one on OCI does (Q-OLL-64), the
   scheduled-deletion figure counts a marked cached tag's manifest (Q-STOR-802, H-3691 closed), and a cleanup table's sizes and
   counts stand at the end of their column. SW-36: `make versions-check` refuses a dev-profile chart whose images are another
   release (cert-manager, internal-secrets-operator, HAProxy Ingress, Envoy Gateway), each in one Renovate group, and an amd64-only
   operator image keeps its amd64 manifest's digest (Q-ARCH-1291, H-3703). SW-37: no render asks a public registry, and a pass whose
   server did fails (`web/scripts/render-egress.mjs`, Q-UI-2149). SW-38: a NuGet version's licence never links NuGet's deprecation
   notice, which had hidden the link to its licence file (Q-NUGET-196, H-3704). SW-39: what a request's examination found is shown
   to the deciders alone; the asker reads **Waiting for a decision** (Q-CUR-283, H-3700 closed, H-3701). SW-31: a package's file
   shows its version's scheduled deletion, and **Keep** and the rule's link are offered where the mark deletes (Q-STOR-803,
   Q-UI-2153, H-3689 closed). SW-19: a cleanup rule on a remote OCI repository removes cached tags by its selectors as the cache's own eviction does
   (migration 00278; Q-OCI-342, Q-OCI-343), and a cached tag shows its manifest's properties (H-2577, H-2811 closed). SW-24: a
   replica a restore displaced writes nothing to the object stores (Q-BAK-137, H-3671 closed); an overwrite is journaled with what it
   replaced, and a removal's journal keeps each version whole (Q-STOR-800; H-3672 narrowed). SW-34: a move journals its source's
   removal, so a restore does not serve a moved file at its old place (Q-STOR-801, H-3692 closed). SW-26: the dev profile runs the
   Valkey operator 1.15.13, the version of the owner's cluster, every tier reads one SeaweedFS pin, and `make versions-check`
   refuses a second (`tools/check-server-pins.sh`, Q-ARCH-1290). SW-27: a NuGet version's page offers an icon or licence file only
   within its limits (Q-NUGET-195). SW-28: the icons of the user and group chips and the muted badges read in the dark scheme
   (1.37:1 before), and every render picture is checked for the contrast of its text and icons (Q-UI-2147). SW-30: a PyPI remote's
   version screens mark a release its upstream yanked, **Yanked upstream.** on its page (Q-PYPI-63). SW-32: in `onlyAllowed` a
   reader's ask answers `201` for any name and asks the upstream nothing; the decider's allow checks the name (Q-CUR-282, H-3688
   closed). SW-33: a column of times holds the widest time of the reader's form, so the cleanup tab's runs keep their form at
   midnight (Q-UI-2145). SW-7: a file whose version a cleanup rule marks shows **Deletion scheduled** (R-UI-282), and a
   version held in several repositories shows each repository's mark (H-2584, H-2580 closed). SW-17: a finding carries its CVE's
   EPSS score and percentile, synced by the task `vuln-sync-epss` (migration 00277), with the filter `epssFrom`, the sort `-epss`
   and FIRST's attribution; off by default, the operator turns it on (the owner's Q-VULN-21 (a), ADR-583). SW-18: R-OPS-022 is merged
   into R-REPO-016; a reindex of a remote repository, or of a virtual repository whose format builds no index of its own, answers
   `400`, and a Debian virtual repository keeps its `202` (ADR-584). SW-20: an `onlyAllowed` remote's exact-name lookup answers a
   reader as search does and a decider everything, a name a block covers is answered from what is stored, and `npm search` names
   the newest version the caller may see (H-1721, H-3669, H-3530 closed; ADR-585). SW-21: a generic remote's `HEAD` follows a
   redirect to another host as the `GET` does, without the remote's credential (H-3600 closed). SW-25: a Bastion keeps the counted
   mark of an answer whose commit failed until it checks the artifact again, at most `artifact_revalidate_after` (10 min by
   default): the cost is audit events of deliveries that happened, and every other way was dearer (Q-BAS-578; H-1290 narrowed). SW-4: a chart's README and values are read once per
   archive digest for OCI and Helm (a shared cache of 1,024 entries and 16 MiB; H-2462 closed), and an Ansible remote's
   `docs-blob/` answers a revalidation from the stored document's digest. SW-5: a Bastion carries its release's format table, so a
   fresh replica answers each format in its own way before its first handshake (H-2359 closed); an answer the main installation did
   not store is not marked counted; a broken TLS handshake logs at `DEBUG` without the address. SW-6a: a Bastion token's lifetime
   and a new CI issuer's audiences start with their defaults; a Maintainer is offered **Reserved for** only where package ownership
   is on (H-2660 closed). SW-6b: a file search hit of a disabled repository offers no address or command (H-2690 closed);
   `GET …/items` names a file's package and the file page links its version (H-2611 closed); the login approval compares the
   networks npm's poll is bound to (H-2760 narrowed); an image's rows read Pushed, Copied or Fetched (H-2172 closed). SW-8: a Hugging Face ID takes 96 characters a segment as huggingface_hub 2.7.0 does (migration 00276), and
   a file above the Xet threshold downloads with `downloadOnProbe` off (H-3625 closed). SW-9: a copy out of a PyPI remote keeps the
   upstream's yank and brings its wheels' core metadata (H-3543, H-3544 closed). SW-10: a tag an Ollama remote stores keeps a
   writer's first push of the name out of a virtual repository (H-3226 closed); an Ansible remote's address check is the fetch's
   rule (H-2471 closed). SW-11: a NuGet icon or licence outside its limits is not linked (H-1681 closed). SW-13: the HA legs'
   warm-ups failed on the shared host's CPU, not on the product: the npm load is paced and k6's tarballs are small (Q-HA-563), and
   PgBouncer's `bouncer config error` at connect is retried (Q-HA-564). SW-1: a restore onto existing object stores writes a new
   incarnation into each connection marker; the installation it replaced stops deleting, its next start is refused, and **Resume
   deletions** waits while its sign of life is fresh (Q-BAK-133 to Q-BAK-135; H-2750, H-2800 closed). SW-3: every format's removal
   and restore from the trash is journaled, the six with a journal of their own keep it (`Descriptor.RemovalJournal`), and a
   backup's replay withholds and lifts through the trash can (migration 00275; Q-STOR-792, ADR-569; H-3665 closed). SW-12: the
   nightly vulnerability measurement seeds its versions as the product stores them and files its regression issue through the REST
   API; an npm login of the e2e tests ends with its client or its time limit; the object store's readiness probe logs its own
   requests at `DEBUG` (Q-OPS-492). SW-14: one pin each for Valkey (9.2.2) and PostgreSQL (18.7) in every test tier, and `make
   versions-check` refuses a second (Q-ARCH-1280). SW-22: the owner's answers on a restored copy's tokens and a Bastion's sizing for
   Hugging Face stand in the spec, the manual and the Bastion chart's values. SW-23 (new, from the nightly): R-BAK-029's scenario 9
   reads each backup's numbers from its run record instead of a finished Job's log, and requires every blob in a fresh target.
8. **The leftover sweep of 2026-12-15** (the owner: "Was ist mit den bewusst offen gelassenen Punkten? Wir sollten diese angehen und
   abschließen."; [decisions.md](decisions.md#2026-12-15--the-leftover-sweep-and-its-answers)): three read-only planners checked every
   point this plan recorded as left, accepted or not run against the code, a fourth searched every format for an answer that sends a
   client outside Quader (the owner's rule of the same day); 289 points, 136 already closed, about 70 packages LO-1 to LO-125 in
   [leftover-plan.md](plans/leftover-plan.md), and 22 answers of the owner. **How a slot is filled:** two builders; the plan's order,
   data and security first; never two that own the same files. Landed: LO-1 (a support bundle's profiles and goroutine dumps carry no
   profiling label, Q-OPS-494, H-3631 closed, H-3730), LO-2 (a Terraform remote serves a held module version after the upstream removed
   it, Q-TF-99), LO-40 with LO-80 (a restore keeps a version cut into several journal entries removed, and reports a move it finds done
   as done, Q-STOR-805 to Q-STOR-807, Q-BAK-138, H-3672 closed), LO-42 (a download a remote serves without storing it is audited,
   Q-REPO-605, H-1290 narrowed), LO-83 (a crafted pickle stops with its check and no longer holds the replica's slot after ClamAV
   answered, Q-MAL-162, Q-MAL-163, ADR-622, H-3666 narrowed to H-3733), then LO-84 (a Bastion follows a bound host moved to another
   repository at the main installation's next start, and serves nothing it kept for the old repository to a read of the new one, which
   until then it did for up to ten minutes; Q-BAS-579, Q-BAS-580, H-1248 closed, H-3735 the rolling update's minute) and LO-110 (a
   Terraform remote serves every module version from its own store and never sends a client elsewhere: a GitHub location, an HTTPS
   archive and Git over HTTPS at a ref are fetched and stored, Git by a client of Quader's own, measured against github.com, gitlab.com
   and bitbucket.org; Q-TF-100 to Q-TF-103, ADR-623, H-2963 closed, H-3734), LO-121 (an Ansible role answer a remote serves names no GitHub
   repository and no version `source`, so ansible-galaxy has no address of its own to fetch a version Quader does not list; Q-ANS-165),
   LO-122 (the go command checks modules against the checksum database only through Quader: the setup names the database with the
   repository's address, and a `supported` question a repository cannot relay answers `403 go_sumdb_not_relayed` instead of the 404 on
   which the go command went to sum.golang.org itself; Q-GO-43, Q-GO-44), LO-120 (an OCI image with a layer of a foreign media type
   is refused where its manifest enters, at a push, a remote's fill and a mirror's plan, and is no longer served, copied or restored
   when it was stored before; an index serves its other platforms; every layer with `urls` must be uploaded; Q-OCI-344 to Q-OCI-347,
   H-600 and H-3340 closed, H-3740 what the serve-side check cannot see) and LO-111 (a chart copied or promoted out of a Helm
   remote fetches its missing `.prov` through the remote as the caller's read before the copy's transaction, by the owner's answer; an
   upstream `404` copies the chart unsigned, any other failure refuses the version with `helm_provenance_unavailable`, so an unsigned
   chart of an offline remote is not copied until the upstream answers; Q-HELM-41, Q-STOR-808, ADR-628, H-3546 closed, H-3742 a copy
   job's fetch charged to nobody), LO-3 (a Hugging Face model restored from the trash keeps the branches and tags that named an empty
   commit: `delete_repo` trashes the commits that hold no file with the files of their history, Q-HF-126; a commit's body is read as it
   arrives and each file spooled once, 200 one-byte files stage 200 bytes instead of 17,263, Q-HF-127, ADR-629; H-3618 and H-3619
   closed, H-3744 and H-3745 found), LO-112 (a Terraform remote fetches and stores the module sources LO-110 still refused, by the
   owner's answers: SSH with a key and pinned host keys per remote, the forges' SSH addresses over HTTPS, `s3::` signed in house,
   `gcs::` with a service account's token minted in house, `hg::` through hgweb's archive endpoint, plain `http://` marked on the
   version, a credential in the address used for that fetch alone, `.tar.xz` and `.tar.bz2` stored as tar.gz; R-TF-017, Q-TF-104 to
   Q-TF-110, ADR-626, H-3738 a source key reads whatever the upstream names on its hosts, H-3739 an http source without `checksum=`),
   LO-6 (the file links' list and details are sent compressed: they answer a `FileLink` without `url` and `address`, create and reveal a
   `RevealedFileLink`; the reveal of an ended link answers 404; Q-API-576, Q-API-577) and LO-126 (a model removed on the screen goes to
   the trash can whole: the removal that takes a model's last file trashes its commits that hold no file, as `delete_repo` does; the
   same hook closes a backup's replay of the deletion; Q-HF-128, H-3744 and H-3745 closed), LO-47 (a version copied, promoted or moved
   between two local repositories reads as copied: the arrival is stored on the version row, `package_versions.arrived_by`, migration
   00283, filled as the derived read named it; Q-STOR-797 moved to its option (b), Q-STOR-810 the arrival per writer, H-3680 closed),
   LO-5 (a virtual repository's signature gate preview and release decide per path as the caller's pull does: the preview had named,
   counted and judged files outside a path-pattern grant, a release through a virtual repository answered 404 to everyone; Q-SIG-502,
   Q-SIG-503, the consequence on the security page), LO-8 (a batch of cluster signals too large for one message is sent as several
   instead of one coarse message: a burst of more than 14 takeovers had stopped every background download of the receiving process,
   and `mirror_yield`, `metadata_changed` and the verdict areas lost their payloads the same way; Q-ARCH-1299) and LO-129 (a local or
   remote repository's gate preview counts and names only what the caller may read, as LO-5 made the virtual one: a caller with
   `repositories:read-config` and no read had seen every item; Q-SIG-504, H-3748 the release lists found).
   **In work since the evening of 2026-12-15** (the owner: "Bitte setze zunächst die noch offenen Builder um und beginne danach mit
   der nightly Aufgabe", [decisions.md](decisions.md#2026-12-15-evening--the-open-builders-then-the-nightly-the-agent-harness-from-0300)):
   LO-130 with LO-131 and LO-81 with LO-41, two builders. Planned from
   the builders' reports, decided by the development agent on 2026-12-15: LO-127 (the well-known hosts of module sources offered as
   one-click further hosts) and LO-128 (a version fetched over plain `http://` carries a visible mark in its details, not only the
   reserved property), both from LO-112's report; LO-130 (the release lists name only releases the caller may read, H-3748) and LO-131
   (an empty gate preview says it counts only what the caller may read), both from LO-129's report.
9. **A version the upstream deleted carries a pill, from what Quader learns anyway** (the owner, 2026-12-15: "Eine für Quader bekannte
   Version die im Remote gelöscht wurde, soll eine Pille bekommen die zeigt, dass die Version remote nicht mehr verfügbar ist. Die Info
   soll durch Quader aber nicht aktiv beschafft werden. Vielmehr soll Quader diese Info dann bereitstellen, wenn er doch einen anderen
   Trigger zufällig an diese Information gelangt."). A version a remote holds shows a pill that the upstream no longer offers it, on
   the version's row and page, once Quader learned it from a request it made for another reason: the revalidation of a version list or
   document after its TTL, an upstream's `404` or `410` to a client's read, a mirror pass, a background download, a fetch of
   signatures. Quader never asks the upstream for this fact: no check, no job, no request of its own. What exists (read in the code on
   2026-12-15): the proxy store records `GoneAt` when the upstream answers `404` or `410` for a stored document
   (`internal/proxy/store.go`, `upstreamGoneAt` of a remote's cache entries, R-REPO-032), and a remote's version lists keep a held
   version that a revalidated upstream document no longer names (Q-REPO-494). What does not exist: a fact per version that the
   upstream dropped it, and any mark of it in the API or the UI. To settle in the build: where the fact is kept per version (from a
   document's `GoneAt` and from a revalidated list that lacks a held version), that it clears when the upstream lists the version
   again, and the pill's words. Not started.

## 2 · Open work

- **What FC-23, RS-26, FC-11 and RS-4 left** (their builders, 2026-12-14; RS-23 built the rest):
  - A certificate stored before 00267 has no hosts, is presented to no host and fails its remote's next save; accepted at pre-alpha.
    Other formats opt in to pass-through only after a review of their routes, one kit run each.
  - The creation form preselects Local for Hugging Face as for every format with a local class; the chooser offers the repository
    set first.
- **What RS-15, RS-5, RS-23, FC-16 and FC-17 left** (their builders, 2026-12-14):
  - The file links' list and get stay uncompressed (they share the schema that carries the secret); accepted. Not run: a real gzip
    client.
- **What FC-18, RS-6 and FC-15 left** (their builders, 2026-12-14):
  - The Bastion lists the readable claims of a registry token without the Xet kind's `x` (Q-BAS-339): H-3626 and H-3635 (Xet
    through a Bastion) are FC-45's.
  - The integration harness runs with `api.handler_timeout` at 5 s since RS-6: a slow management handler on a loaded runner answers
    `503`; to be watched in the nightly shards. A chart value whose grace period the API role would refuse fails `helm template`
    since RS-27. A start whose grace period is unknown is not checked (accepted: the 25 s default would refuse the defaults).
- **What RS-28, FC-30, FC-28 and FC-29 left** (their builders, 2026-12-14):
  - A kept npm record still counts as proxied when the audit decides what to forward; accepted (Q-STOR-788).
  - H-3654 (another user of the machine can listen on the loopback port) and H-3655 (the login's token is not bound to the host and
    the client stores it in plain text) follow from what the clients do; accepted. Terraform does not create `~/.terraform.d` and then
    fails to save the token: the manual and the e2e script run `mkdir -p` first. Approve answers 200 with the redirect for every kind
    of command-line login.
  - A version constraint only Terraform's release lines meet (`~> 1.5.0`) leaves OpenTofu unknown, so no end of life is shown
    (Q-VULN-304); accepted. Not run: the live end-of-life sync of the products `terraform` and `opentofu`; whether a Bastion's
    catalogue carries `metadata.moduleDocs`; the German renders of the Inputs tab. The Terraform manual page stands at about 1,497
    of its 1,500 words.
- **What FC-19, FC-44, FC-46 and RS-29 left** (their builders, 2026-12-14):
  - The screen's upload hashes a file whole in memory, so it refuses a file above 1 GB; accepted (`hf upload` takes any size), a
    streaming hash only if large uploads from the screen are asked for.
- **What FC-13, FC-27, RS-17 and RS-16 left** (their builders, 2026-12-14):
  - `hf` ran against the routes (FC-20); huggingface.js's five parts at once did not.
  - A held Terraform version whose stored download answer is gone asks the upstream rather than show the root README; accepted.
  - The chart's Gateway, the Service values and the extension points are held at the render and schema tier (Q-HA-558); a nightly
    case with a Gateway controller only if the nightly can pay for it.
  - H-3631 stays open and dormant: RS-27's archtest rule refuses pprof labels in Quader's code, not in a dependency. H-3630 (a
    credential of an unknown shape in free text) is accepted: shapes are added as they turn up. Not run: three web and two worker
    replicas, a bundle without Valkey.
- **What RS-12, FC-6, FC-43 and FC-12 left** (their builders, 2026-12-14):
  - FC-18 adds the shadow check of R-REPO-048 to `create_repo` with its audit event (H-3617, dormant until the class virtual); FC-13
    Closed by LO-3 (2026-12-15): a model
    whose `main` named an empty commit came back from the trash without `main` (H-3618, Q-HF-126); a commit's regular files counted about
    2.3 times toward staged bytes while it ran (H-3619, Q-HF-127). The lookup by SHA-256 scans no table and stays without an index (an index made one plan a merge
    join of 7 million rows); Hugging Face journals neither a removal nor a restore, so a replay withholds nothing (RS-38).
  - pnpm printing the `400` body of FC-6 is
    read in its source, not run.
- **FU-6 landed on 2026-12-13** (a Debian remote's and an upstream registry's keys listed by user ID and date, `archive-keys.ts`;
  the render check `tall-page`; the confirmation before access is taken away names the pipeline; a format's `FileProperties`, so a
  provider version shows kind, namespace and type and each zip its platform and `h1:`, ADR-477). **What it left:** removing every
  upstream key of a Debian remote is a step of the API only (`deb.upstreamKeys: null`), no longer of the screen; H-3488 (the fixture of `tall-page` fails only with the clip removed too, the effect of `contain: paint` alone was not
  reproduced outside the page) (the builder of FU-6, 2026-12-13).
- **FU-7 landed on 2026-12-13** (a Go virtual's GONOSUMDB hint reaches only a caller who may read the module; the audit log names an
  Ollama key by its description and a revoked token as a created one, the fingerprint a detail; a model card on the Upstream tab keeps
  its images' text; a malware find's file name from `fileWords`; the Downloads tab's failure filter as wide as its longest class; an
  earlier image's details button beside its row's text; Q-GO-39, Q-UI-2066, Q-UI-2067, ADR-478). **What it left:** the 126 regions
  that scroll sideways were not reproduced: at 1,024 px and wider they are the designed tables of the reference
  (`docs-reference div.table-wrap`), the rest are tables and tab strips at 390 px (the builder of FU-7, 2026-12-13).

- **A file that starts like a pickle is walked as one** (`0x80` and a protocol 0 to 5): no model file and clean for ClamAV, it ends
  `unscannable` `model_unreadable` and is refused under the switch; how often that happens is to be measured on a real artifact corpus
  before the recognition is tightened (the builder of HF-6, 2026-12-11).
- **What SW-52 left** (its builder, 2026-12-15): the question marks every part of a split word as a prefix, so `f8` alone finds
  `00e3f8` and `1e5x` finds the text `1e55 xylophone` (measured); kept, as it needs that rare shape of word and a fitting neighbour.
  Whether the parser cuts a run of letters and digits in another way than a number in scientific notation was not searched for;
  the fix does not depend on it.
- **What SW-50 and SW-51 left** (their builders, 2026-12-15):
  - Under a real shortage of slots every background fetch but the signature fetch still yields, as R-REPO-055 means it to. SW-49's
    `ocivirtual` case opens no window any more, so only the unit tests of `internal/formathost` and `internal/proxy` hold the
    signature fetch's exemption (Q-SIG-501).
  - That `flight_takeover` turns coarse past about 14 keys in one 50 ms batch is derived from the coalescer's 1 KiB bound, not
    measured; a coarse batch pre-empts every background download of the process in its exchange.
- **What SW-48 and SW-49 left** (their builders, 2026-12-15):
  - A remote member's signature fetch stayed queued in SW-49's case: a client's download held it back (fixed by SW-50).
  - The version page counts a member only where the caller reads every path of the version through it, a download decides per
    file: with a path-pattern grant on a virtual repository's member the page can be stricter than a pull, never looser. The gate's
    preview and the release check read members by the repository's readability, not per path (read in the code, not measured).
  - Versions a Helm or Go remote stored before SW-48 get their dependency rows when a worker next starts the describe task.
- **What SW-15, SW-16, SW-29 and SW-42 to SW-46 left** (their builders, 2026-12-15); the follow-ups are SW-47 to SW-49 of
  [sweep-plan.md](plans/sweep-plan.md):
  - A download's database time after SW-29 and SW-44 (PostgreSQL CPU 0.64 to 0.76 ms direct, 0.84 to 1.13 ms through PgBouncer, a
    request each, Q-ARCH-1292): most of it is the call of `live_item`, 0.42 to 0.55 ms against 0.11 to 0.16 ms for the query
    inside it, cause not verified (SW-47).
  - The old view `malware_rank_terms` crossed PostgreSQL's JIT threshold only while its two one-row tables were never analysed;
    the new one reads `LIMIT 1` of each and does not depend on statistics (recorded, no work).
  - A signature a local member of a virtual OCI repository stores for an image only a remote member serves reaches the referrers'
    union, but not the virtual repository's version page nor its signature gate, which read only the members that hold the version
    (`versionSignatureReport` and `entryGate` of `internal/api/v1/signatures_views.go`): the usual `cosign sign` through a virtual
    repository with a local deploy target. The gate is the stricter for it, not bypassed (derived by SW-46, not measured) (SW-49).
  - The nightly platform matrix's report step and its artifact have not run in CI yet; the first nightly after this chain shows
    whether a failed or timed-out leg still writes its report (SW-46).
  - R-API-086's table says a PyPI remote's dependencies are not built, while its fill writes them
    (`internal/formats/pypi/hooks_remote.go`); the format kit's check 15 skips Go, Helm and PyPI as having "no wiki content",
    while R-AUTHZ-034 counts their README as wiki content (SW-48).
  - A Hugging Face upstream's tab never shows a commit as its version: its catalogue sets no facts of a version, and the card is
    asked for by the name it is shown under (`internal/formats/huggingface/catalogue_card.go`, read by the lander).
- **What SW-31, SW-35 to SW-39 and SW-41 left** (their builders, 2026-12-15); the follow-ups are SW-40, SW-42 and SW-43 of
  [sweep-plan.md](plans/sweep-plan.md):
  - For the owner to know: H-3704, a NuGet client reading the registration or the search of a version whose licence file is outside
    its limits, or not yet checked, gets the deprecation notice as `licenseUrl`, as the package was packed; the protocol asks nothing
    of the value and leaving it out would change what clients read, so it stays until he says otherwise. H-3701: the asker's own
    usage and a client's `malware_found` still answer one guess per request about its examination (recorded, accepted).
  - H-3701 gained a row SW-41 read in the code and did not test: the packages list sorted by grade uses a grade stored for the
    newest version, an examined one included, so a package whose stored grade names a withheld version sorts as ungraded; closing
    it would grade per caller at every read, so it stays recorded. A pattern grant's reader of a remote pays one more transaction a
    page (`TestR_VULN_028`, 228 ms median, not measured before).
  - A render pass's sheet counts the failures of earlier passes in its folder, and the Bastion handover's docs shot failed once in
    a full English pass (SW-43).
  - The tab Upstream links a NuGet upstream's `licenseUrl` without SW-38's check, and a package page offers a README tab for a
    package without one (SW-42).
  - Three more tables may not end-align their numbers with their header, the cleanup's **Delete scheduled versions now** says
    versions where the unit is a tag or a file, and `all-repositories-upstream` is cramped for an administrator (SW-40).
  - Upstream releases wait for their Renovate groups (the secret generator 1.6.21, HAProxy Ingress 0.16.4, Envoy Gateway v1.10.1);
    their chart's SHA-256 pin needs a hand edit in those pull requests. An OCI item with a version id shows its version's mark,
    which assumes it goes with the version (SW-31, not checked against the execution).

- **What SW-19, SW-24, SW-26, SW-27, SW-28, SW-30, SW-32, SW-33 and SW-34 left** (their builders, 2026-12-15); the follow-ups are
  SW-35 to SW-39 of [sweep-plan.md](plans/sweep-plan.md):
  - For the owner to know, decided by the development agent: with `examineOnRequest` on (the default) a reader's ask still
    downloads the name for its examination, and the asker saw it stored or failed `upstream_not_found` seconds later (H-3700): the
    examination stays, and what it finds is shown to the deciders only (SW-39, H-1721's rule). SW-28's contrast check runs on all
    749 screens and was measured on 373: the next layout run shows the rest, and a finding is fixed at its cause.
  - H-3691: a cleanup rule on a remote Ollama repository selects nothing, and the scheduled-deletion figure leaves out marked
    cached tags (SW-35).
  - cert-manager, internal-secrets-operator, HAProxy Ingress and Envoy Gateway pin a chart and an image of equal versions that no
    check holds, and a Renovate digest bump of the operator's amd64-only image would write the index digest (SW-36).
  - A NuGet package with a licence file still links the `licenseUrl` its pack writes, a deprecation notice (SW-38).
  - Accepted: a displaced replica's shipper fails its job every 5 s until the replica is stopped; a version of more than 10,000 files
    or 960 KiB of paths is still cut across entries (H-3672's rest); a backup taken after a move replays it as `subject unknown`; a
    PyPI remote shows an upstream's yank as of its page's last fill (H-3698); a mirror-mode remote fetches a removed tag again on
    its next pass. npm, NuGet and Ansible journal a move's removal through their own hooks (read by the lander, not run).
  - SW-33: a model's commit name in a version list starts with text and gets no reserve for its time (not measured); the cleanup
    rules' **When** moves 20 px at midnight with 78 px to spare.

- **What SW-7, SW-17, SW-18, SW-20, SW-21 and SW-25 left** (their builders, 2026-12-15); the follow-ups are SW-31 and SW-32 of
  [sweep-plan.md](plans/sweep-plan.md):
  - For the owner to know: GitHub's release redirect states no SHA-256, and its asset host answers a `HEAD` with an MD5 only
    (measured 2026-12-15, one `HEAD` each), so a generic remote of GitHub releases still learns a file's digest by fetching it
    (H-3690 open). FIRST publishes EPSS as "All Rights Reserved" and asks for attribution: the score stays off until the operator
    turns it on, as his Q-VULN-21 (a) decided.
  - H-3689: a package's file in **Files** shows no mark of its version, and the version page's **Keep** is offered to anyone who
    may delete in any repository of the package (SW-31).
  - H-3688: in `onlyAllowed` a reader's ask tells by its answer (`404` or `201`) whether the upstream has the name; the ask is to be
    created without asking the upstream, and the decider's allow checks it (SW-32, decided by the development agent: one rule for
    one question, as H-1721).
  - H-3686: a finding without a CVE has no EPSS score. A body sent to `POST …/reindex` is read and ignored, so `{"dryRun": true}`
    reindexes (not destructive). A local package is found by `npm search` only by its stored `latest`'s text, and a remote's hit of a
    moved package shows only its version and time. All accepted.
  - `docs/security/authorization.md` still says an npm virtual repository's reindex is not built and answers `405` (SW-15).
  - The first delivery of a miss streamed before its commit failed is in no audit trail, nor is any download of a remote that
    stores nothing (Q-REPO-331's "Against"); no H entry names it yet (SW-15, on `docs/security/remote-repositories.md`).

- **What SW-4, SW-5, SW-6a, SW-6b, SW-8, SW-9, SW-10, SW-11 and SW-13 left** (their builders, 2026-12-15); the follow-ups are SW-24 to
  SW-30 of [sweep-plan.md](plans/sweep-plan.md):
  - For the owner to know, decided by the development agent: SW-13 lowered R-HA-059's load (8 `npm ci` loops at most every 32 s,
    tarballs of 128 to 640 KiB instead of 1 to 5 MB) under his rule "Tests stay runnable"; the next nightly shows whether the legs
    fit the 10 cores a runner guarantees. SW-9's copy out of a PyPI remote may ask the upstream for up to 30 s inside the API call,
    a dry run included (ADR-580).
  - H-3677: more charts than the cache holds, viewed in turn, cost one inflation a view; concurrent first views each inflate
    (no single-flight). Accepted.
  - H-1290's rest: a miss streamed before its commit failed has sent the counted mark already; SW-25 kept it, bounded by the
    revalidation (Q-BAS-578).
    H-3678: a fresh replica before a main installation of another release knows its own release's formats until the handshake.
  - H-3226's rest: a model without `latest` the remote never fetched is seen by the pushed tag only (no upstream lists tags,
    H-3114). H-3683: a copy while the PyPI upstream does not answer in 30 s takes the last stored page's yank. Both accepted.
  - H-3680: a copy between two local repositories still reads Pushed (the arrival stored on the version row the next time a
    migration touches it, Q-STOR-797's option (b)). H-2760's rest: an egress pool wider than the prefix and not configured as an
    equivalent range is warned about its own login; an IPv4 start approved over IPv6 from another machine is not.
  - A NuGet version stored before SW-11 links neither file until a reindex; a remote's cached versions only after a new fetch
    (H-2891).
  - SW-13: PostgreSQL spends 8 to 13 ms of CPU a tarball request (SW-29); the runner pod of `npm-ha` reached its 28 GiB in the
    Valkey outage of 12-14 (k6's virtual users suspected; the next nightly's `pod-memory.csv` shows it).

- **What SW-1, SW-3, SW-12, SW-14 and SW-22 left** (their builders, 2026-12-14):
  - H-3671: a fenced replica still uploads and ships journal entries below `_journal/`. The uploads become orphans the sweep removes
    after the resume; the journal entries stay, and a later restore replays them (removals only). Fencing the journal writes is the
    next step. A marker written before SW-1 carries no incarnation and refuses nothing.
  - H-3672: an overwrite is not journaled, so a restore serves the replaced content again; a Hugging Face commit split across
    removal-job batches is refused at replay and stays served. Both small follow-ups. The six formats with a journal of their own keep
    it: NuGet's reserved versions and npm's tombstones add to what the trash holds.
  - What a replay withholds expires with the trash can's retention, as the person's removal would have (decided by the development
    agent: the same object-store credential that could forge an entry can delete the blobs directly, H-11).
  - SW-12: the measurement's V-5b failed once locally (a repository snapshot refilled on a download path, 5 statements); the first
    nightly shows whether it holds. Issues #58 and #59 are closed with the first green `vuln-perf` run's link. The seed's package rows
    lack the fold columns (the measurement reads none).
  - SW-14: the owner's installation pulled moving tags and runs Valkey 9.2.0 and an older build of PostgreSQL 18.7; its manifests
    under `apps/quader` of his Flux repository are pinned to the same digests once `k8s-main-delta` is back (its Valkey, Sentinel
    and PostgreSQL pods hang there terminating, and a rolling update could wait on them; NotReady since 2026-12-12). The Valkey operator and the SeaweedFS
    pin are one version each since SW-26. Not run by the builder: the dev profile and the kind legs on the minimal PostgreSQL image and
    Valkey 9.2 (the push's e2e legs show it).

- **What FC-54, RS-41, RS-40 and RS-39 left** (their builders, 2026-12-14):
  - `deb.index_wait_max` stays 30 s, so with the default handler bound a wait ends at about 27 s; accepted, the doc tag states it.
  - A site link loses its search text on every remote that can protect a term (Q-CUR-279); accepted until someone asks for a
    per-term check. The screen shows neither the search's nor the level's withheld note: SW-20.
  - A cleanup run now asks the format's protector for every package whose versions the rule matches, not only those it selects
    (derived, not measured): to be measured on a large npm or Debian repository before the first stable release. Kept rows are not
    capped by `cleanup.max_versions_per_run`; the renders never open the kept fold (the state `cleanup-run-kept` does).
  - The opcode bound refuses (`model_unreadable`) a legitimate data pickle of more than about 134 million objects while the switch
    "Only checked artifacts can be downloaded" is on; whether such pickles occur is to be seen on real artifacts.
  - SW-2 left untested, read in the code: a `/files/` read of a virtual through a Bastion, the signature gate's member list, the
    malware switch of the virtual and a remote member's delivery rules through it. A package-format virtual's folder listing still
    shows its own items only (Q-STOR-719 kept: a merged listing would hide a Debian virtual's generated index; SW-15 adds why).

- **Owner's decision: a publish into an earlier member of a virtual repository under a version a later member already serves**
  ([H-3048](../security/terraform.md#h-3048--without-a-claim-a-later-publish-into-an-earlier-member-changes-a-module-versions-bytes-through-a-virtual-repository)):
  without a claim it changes the module's bytes behind that version number, and a module has no lock-file entry that would catch it;
  auto claim stays on by default (the builder of TF-8, 2026-12-11).

- **What RS-30, FC-31 and FC-45 left** (their builders, 2026-12-14):
  - The suggestions' wiki step names at most 200 versions a format, so a wiki text more versions share may leave newer ones
    unsuggested; the list answers `tooBroad` instead. `TerraformDocFind`'s use of its partial index is derived, not measured.
  - A provider's documentation set left partial after its five attempts resumes only with another zip of that version (a nightly
    re-enqueue of partial sets if it matters); its `listed` count can stand too high while a rerun runs (cosmetic). Not run: a live
    fetch from api.opentofu.org through Quader; whether it throttles one client beyond its CDN.
  - Not run: a real `hf download` through a Bastion (the integration case replays the client's requests); the refusal of the LFS
    upload's POST through a Bastion is derived from the method rule, not tested. A HEAD a Bastion answers from a file it kept
    through a plain GET carries no Xet signal (recorded under H-3649).
- **What FC-47, FC-48, RS-31, FC-49 and RS-32 left** (their builders, 2026-12-14):
  - Each replica remembers its own parses (Q-DEB-163), so N replicas parse a scope up to N times a period (derived).
  - The suggestions' fix of RS-31 shows no effect today (Hugging Face's details do not read by class, Terraform selects by version
    id; derived from the code).
- **What FC-50, RS-33, RS-35, FC-51, RS-34, RS-37 and FC-52 left** (their builders, 2026-12-14):
  - Not run: APT through Quader itself (the stub was measured).
    An upstream release that names other bytes for a path in `SHA256` and in `SHA512` loses its SHA-512 copy at the housekeeping
    (Q-DEB-164); accepted, an upstream fault.
  - The next migration is `00274`: the migration steps test refuses a gap, and `00274` to `00277` were reserved but not used.
  - A Bastion's catalogue builds no Terraform documentation (announced by other members); left until a package asks for it. An
    Ansible role's unused documentation tree is no longer in the catalogue. A client that leaves in the instant the transport hands
    back the answer still ends the fill (Q-BAS-573's option (c) would cost a slot per departed client); an abandoned handover
    records no outcome. All accepted.
- **What RS-36 and FC-53 left** (their builders, 2026-12-14):
  - `settle()` and `resizeAndSettle` of `web/e2e/renders/settle.ts` still ask for running animations only after their quiet
    watch; no walk meets an animation there today (dormant).
  - While an upstream keeps failing, every fill of a package file of the scope moves the parse's retry to now, so it costs one
    parse job a fill until the job's five attempts are spent (Q-DEB-163); accepted.
- **A Rekor v2 log entry carries an inclusion proof and no promise, and the upload's check refuses it as `log_entry_invalid`**
  (PY-P5, 2026-12-12: an inclusion proof signs no time, so the check takes the time from the promise): once publishers' attestations
  carry such entries, a signed timestamp (RFC 3161) is the time source to accept beside the promise (the builder of PY-P5's
  recommendation; not yet seen in a PyPI provenance).

## 3 · Findings of tests and CI

- **Not run at the session's close (2026-12-15):** the nightly after the last release. The next nightly shows the fixes of
  `e2e (backup)` (the point-in-time drill empties the trash can, 95fd69969) and of the drain sets' R-STOR-046 (the drain's collection
  run, 6f27fced4), and whether the quota notice of `UI layout checks (every screen, part 6 of 6)` fails again.
- **Chain 38's run (7e0125b1f, 2026-12-15):** Semantic Release published v0.310.0, which the owner's installation runs (both releases
  Ready, every deployment updated, the migration job complete). `integration (shard d)` failed `TestRemoteSettings` (area
  `repository`): the remote of R-REPO-024 created with only a URL reads back every member with its default, and LO-112 added
  `remote.sources` (default `null`) without the test's expected document; neither LO-112's builder nor the lander's gate ran that area.
  The expected document now names it (chain 39). `UI layout checks (screens, part 1 of 6)` failed `admin-ci-mapping-terraform` at
  1024 px: the snippet still showed the npm text 15 s after the walk chose Terraform (`ciSnippetTerraform`,
  `web/e2e/renders/terraform.ts`); chain 38 changed nothing of the CI screens, the render timed out once before under load (2026-12-11,
  below), and one local pass of the screen was green. To watch: a third time is a finding of the walk or of the snippet's format select.
- **Chain 37's run (5e07f3581, 2026-12-15):** every job passed; Semantic Release published v0.309.0, which the owner's installation
  runs (both releases Ready, every deployment updated, the migration job complete).
- **HA and Performance 49520075384, the drain sets:** `e2e (nuget-ha)` (drain variant A) failed the same way as `drain-load-pooler`
  below: its first round's `gc-full` run had already ended on the worker the drain evicts, and the run the drain met ended with it.
- **HA and Performance 49520075384, the drain sets:** `e2e (drain-load-pooler)` failed R-STOR-046: the `gc-full` run the drain is to meet
  in flight found no candidate (`candidates:0`) and ended in the second of the first eviction, so it finished on the evicted worker
  ("want a worker other than the evicted quader-worker-674c6c9f84-zvmw7"). The test makes its garbage by deleting files through
  `/files/`, and since the trash can (746f5c57e, 2026-12-13) a deleted file's row holds its blob for 14 days, as in the backup drill's
  failure: a run with no candidate skips its 30 s `delete_settle` wait. Every drain variant shares the code (A in `nuget-ha`, B, C, D,
  E). The test now empties the trash can of the files it deletes (`garbageBlobs`, `test/e2e/drain_storage_test.go`); not run before
  the next nightly.
- **Chain 36's run (95fd69969, 2026-12-15):** every job passed; Semantic Release published v0.308.0, which the owner's installation
  runs. The lander gate of chain 37 failed once in the setup of the English renders: the seed of the Ollama cleanup screens
  (`seedOllamaCacheTags`, `web/e2e/renders/ollama-cleanup.ts`) waited 30 s for a blob of the second model tag through the remote
  `ollama-docs-cache` (`pullOllamaModel`, `web/e2e/renders/ollama.ts:167`). The German pass of the same gate served every blob of
  both tags in about 5 ms from the stored object, and a second English pass was green; the backend log of the failed pass was
  overwritten, so whether the client's read waited on the background download its manifest read started (R-REPO-065) is not shown.
  To watch: a second hang of that read is a finding of the remote's blob path, not of the renders.

- **Chain 35's run (47a1ec4d3, 2026-12-15):** Semantic Release published v0.307.4, which the owner's installation runs. `integration
  (shard c)` failed on `TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked` ("the check without its layer spends an
  attempt did not happen within 15s", the signature valid with no attempt spent). Its remote `oci-nofetch` had the fetch of signatures
  off but `remote.downloadOnProbe` on, so the background download of R-REPO-065 stored the version's layers, the signature manifest's
  layer among them, within a second of the client's manifest read: the check spent its attempt and was valid again about 100 ms
  later, before the test's poll saw it pending (9 of 40 local runs under load). The remote now downloads nothing ahead, as the test
  says; 75 of 75 runs of it and `TestR_SIG_026` passed under the same load.
- **HA and Performance 49520075384 (728bbc5ff, the nightly of 2026-12-15):** `e2e (backup)` failed in the point-in-time restore drill,
  as in the cancelled run of 2026-12-14: the collector never deleted the object of the file the drill deletes after t ("timed out
  after 3m0s"). Since the trash can (746f5c57e, 2026-12-13) a delete through `/files/` keeps the file as a trashed row that holds its
  blob for 14 days; the drill now empties the trash can of that file as the backup drill's load does (the trash can has no API yet,
  R-STOR-022 is P1). Not run before the next nightly.
  `UI layout checks (every screen, part 6 of 6)` failed one render of 202: `repository-quota-notice` as admin at 1024 px timed out
  waiting for the storage-quota answer after the walk's second reload (`answerWith`, `web/e2e/renders/screens.ts`), and the page
  showed the unchanged answer; the same walk passed at 1440 px and the first two states at 1024 px, and four local passes of the screen
  were green. Cause not found; to watch in the next nightly.

- **Chain 34's run (728bbc5ff, 2026-12-15):** Semantic Release published v0.307.3, which the owner's installation runs. `integration
  (shard c)` failed on `TestJobPickup` without Valkey: `n=40 p50=507ms p99=2.065s` against `jobs.poll_interval` + 1 s, the first failure
  of the test in 40 push runs, one sample that waited out a stall of the runner (two of its three nodes that day). Per change the test
  now asks whether the poll carried the work (at most one sample in ten above the bound; a poll at a third of its rate fails it with
  14 of 40), and the p99 bound is enforced in the nightly run, as with Valkey (Q-ARCH-1298); `TestChangePropagation` without Valkey
  the same.
- **Chain 33's run (2cf97d136, 2026-12-15):** `unit tests` failed on `TestR_BAS_039_ABatchGoesAtBatchSizeAndAPartialOneAtTheFlushInterval`
  ("a partial batch was sent before the flush interval: 13"): a flush that a full batch starts sends the whole buffer, as R-BAS-039
  says, and the test added three events right after it saw the full batch, while that flush could still run. The test now holds
  the partial batch before any batch is full (30 runs with `-race` green; it fails when every event starts a flush). The
  container scan passed in chains 32 and 33; Semantic Release skipped in both (32: main was ahead; 33: the failed job).
- **Chain 29's run (f31677300, 2026-12-15):** `e2e (npm) / leg` failed: every client's search listed nothing for its row's
  packages, through `npm-all` and in the replicas' scenarios, while every other scenario passed. The run's random tag was
  `00e3f8`: PostgreSQL's parser builds the vector of `00e3f8` as `00e3` (a number in scientific notation) and `f8`, and npm's and
  NuGet's search cast their question with `::tsquery`, which keeps `00e3f8` whole, so nothing matched. Not a change of chain 29 (its
  one server change, migration 00282, reads no search row); a package whose name holds such a word was never found. Fixed by
  SW-52. Release v0.307.2 is out and the owner's installation runs it.
- **Chain 30's run (d70fd816c, 2026-12-15):** `Container Scan (Trivy, built image)` failed in the image's web stage: `npm run
  build:embed` ended with exit 1 and no message after its second "Building...", beside the image's Grype build. The same
  Containerfile built in the same run's `image (host architecture, no push)` on another small runner, and `build:embed` passes
  on the commit locally; Semantic Release was skipped. Chain 31's run (5ee8d47ab) failed the same way after 52 s of the web
  build, beside the Grype build again, and skipped its release too; the job had passed in the 16 runs since 2026-12-14. The
  script ran the Angular CLI through npx, which turns a build ended by a signal into exit 1 without a word; it now runs `ng`
  directly and names the signal (measured with a `kill -9`: "ended with the signal SIGKILL"). Not verified: that the kernel's
  OOM killer ended it. Since 2026-12-14 a small runner's Docker runs inside the pod's memory limit of 10 GiB, and the image's Go,
  Grype and Angular builds run side by side there; the next red run names the signal.
- **SW-40's full English render pass (2026-12-15):** two Hugging Face screens failed once and passed when rerun alone: one on a
  server `503`, one on a `hash-primary` finding at 390 px; the builder found no cause. Watched in the next full passes.
- **Chain 27's run (f256ca921, 2026-12-15):** two jobs failed on tests the gate's areas and renders did not hold. `UI layout
  checks (screens, part 6 of 6)`: the docs shot `security-dashboard` stale, its row 211 without the "EPSS n%" the committed shot
  had there; findings of one severity stand in the order their scans wrote them, another on each machine, and only the renders'
  advisories with a CVE have a probability, so a shot with masked numbers now compares without it. `e2e (access-long)`: the tab
  Upstream's journey expected the asker's request as "Open", which SW-39 made "Waiting for a decision". Both fixed by the
  lander in chain 28; the journey runs in CI. Release v0.307.0 is out and the owner's installation runs it.
- **Chain 26's gate (988e032a8, 2026-12-15):** one English render, `admin-audit-event`, saw every call answer `503` while the
  lander ran two integration areas beside the renders; alone it passed. The German pass's index counted three failures of chain
  24's pass, screens this pass did not render: a pass's report keeps the entries of earlier passes in its folder.
- **Chain 25's run (209f206f8, 2026-12-15):** three jobs failed on tests the gate's areas did not hold: `integration (shard a)`,
  the restore test's lists without SW-17's EPSS tables and source; `integration (shard c)`, `debkeys` expecting `405` where SW-18
  answers `400` for a remote; `e2e (access-long)`, the tab Upstream's journey asking for a version a reader no longer sees
  (SW-20). The lander's commit c7579edff fixed all three; `vulnrestore` and `debkeys` passed locally, the journey runs in CI.
  Release v0.305.0's image build failed when proxy.golang.org closed a connection during `go mod download`; its rerun passed
  and the owner's installation runs 0.305.0. The image build now tries the download three times (988e032a8).
- **Chain 25's gate (209f206f8, 2026-12-15):** only `internal/manual`: the npm page reached 1,502 words of its 1,500, from two
  packages' sentences; one was shortened before the push.
- **Chain 24's run (f9bc63e76, 2026-12-15):** only part 2 of 6 of the screens failed: `repository-ansible-upstream-readme` as power
  user got `504` from `upstream/levels`. Its walk answers the catalogue in the browser but not the levels, and the seed puts the
  public registries' remotes online at its end, so the server asked galaxy.ansible.com and waited on it; chain 20's gate saw the
  same and took it for the load. SW-37 makes every render independent of the internet. Every e2e leg passed; release v0.304.0
  runs on the owner's installation. Chain 24's gate rendered three German screens red because the lander picked chain 25 into
  its worktree while it still rendered (the dev server showed the half-picked tree's compile errors); CI rendered them green.
- **Chain 24's gate (f9bc63e76, 2026-12-15):** integration failed in three packages no commit of the chain touches, each on a
  timeout or a bound while the host's load stood at 73 on 20 cores (four builders' suites beside it): `TestR_OCI_025` (`503
  database_unavailable` after the context's deadline), `TestR_SIG_026` (the signatures not stored within 15 s), `TestR_ANS_056`
  (the test's own SQL connection `unexpected EOF`) and `TestR_CI_035` (2.018 s against a bound of 2 s). The three packages passed again at a load of about 30 (`ociremote`
  244 s, `ansibleremote` 66 s, `ci` 328 s), so the chain was pushed; the bounds hold on an idle host and are no product finding.
- **Chain 23's run (37634526b, 2026-12-15):** only part 4 of 6 of the screens failed: the docs shot `cleanup-tab` for
  `cleanup-tab-npm` as power user read its runs table stacked, while the committed shot and chain 22's run read it in rows. The
  table stands at the edge of fitting 1,024 px since RS-40 lengthened its Outcome, and the Started column's text may depend on the
  clock (the job began at 00:00 UTC; a hypothesis, not verified): SW-33. Every e2e leg passed; release v0.303.0 runs on the owner's
  installation.
- **Chain 22's run (3c360e081, 2026-12-14):** every job passed, `e2e (deb)` included (FC-54's fix holds). Release v0.302.0.
- **Chain 17's run (31aebeaab, 2026-12-14):** the fixtures job failed in WebKit: "a dialog that loads once its animation has
  ended is waited for" got `frames`: `standing()` of `web/e2e/renders/settle.ts` counts the running animations after its quiet
  watch, and on a loaded WebKit the dialog's 300 ms had ended by then while its end's fetch began later: RS-36. In part 3 of 6
  the screens `admin-user-configured` and `admin-usage-caller` stopped at 15 s waits on one runner at 18:51; green in chain 16's
  run and in both local gates, so taken for the runner's load until a second run shows them. Chain 18's run passed part 3.
- **Chain 18's run (3f201d5e8, 2026-12-14):** parts 4, 5 and 6 of the screens failed on `repositories` as plain user, power user
  and administrator at 390 px, light, state `chips`: "Format: npm" in a squeezed filter chip (RS-31) was cut by 4 px with 4 px
  "free" beside it. The 4 px were the chip's gap before its remove button, which the check `clipped` counted as room; the
  product was right. Chain 20 fixes the check, with a fixture case that fails without the fix in all three browsers. Every other
  job of that run passed, its e2e legs included.
- **The nightly of 2026-12-14 (49350391071, at 35fe235df):** `e2e (backup)` failed for the first time: R-BAK-029's scenario 9
  read `0 blobs, 0 bytes` for the stream-mode backup. A test bug: the result was cut from `kubectl logs` of a finished Job, whose
  last lines can be missing, and a missing result read as zeros; the same leg copied 684 to 695 blobs in stream mode on 12-11 to
  12-13, and stream mode copied every blob on the integration stack. SW-23 reads the run record (chain 23); the 12-15 nightly
  shows the real numbers. `drain-roles`, `npm-ha`, `drain-load-pooler` and `ha-pooler` failed on the shared host's CPU (SW-13).
- **Chain 21's run (021283cb9, 2026-12-14):** every job passed.
- **Chain 20's run (e7aac56d2, 2026-12-14):** only `e2e (deb)` failed, the same `TestDebRotation` `503 handler_timeout` as chain
  19's (FC-54 fixed it in chain 22). Parts 4 to 6 of the screens and the fixtures passed, so the chip check's fix and RS-36 hold on
  CI. Release v0.301.2, running on the owner's installation the same evening.
- **Chain 20's gate (2026-12-14):** one render of 150 failed, `repository-ansible-upstream-readme` as power user: its
  `upstream/levels` answered `504` while four builders and three searchers loaded the machine (the English renders took 803 s, 182 s
  in chain 19's gate); alone it passed with every state of its screen (83 of 83). Taken for the load.
- **Chain 19's run (b74e1a28a, 2026-12-14):** `e2e (deb)` failed in `TestDebRotation`, Debian 13 with an imported next key whose
  only self-signature is fresh: the test's read of the index state (`GET …/deb/index`) answered `503 handler_timeout` after 30 s.
  The handler bound cut a wait that ran to its maximum (the product's; FC-54 fixed it in chain 22). Parts 4 to 6 of the screens
  failed on the squeezed chip that chain 20's check fix answers.
- **`TestDrainResumesFromCursor` (`coordination`) failed once at a machine load of about 45** (UT-14's run, 2026-12-14): after
  `stop()` the job was still `running`; alone 3 of 3 green. Watched; an entry of its own if CI shows it.
- **Chain 18 was pushed with `TestR_DEB_022_APackageFileFetchedAfterItsIndexRowsWentIsVerified` failing** (FC-48's case, 2 of
  3 runs alone): the gate's memory of parses was keyed by repository id on the format, which a process holds once, and the
  integration stacks clone one template, so a run found an earlier stack's mark; and the test removed the rows while a second
  parse of its setup still ran. No installation met it (one replica a process, one database). FC-52 fixed both in chain 19.

- **Chain 15's push (2026-12-14):** the lander's tab fix moved lines of the version page and was pushed without `make web-i18n`, so
  the translation files' location notes were stale and the run of `ccf0561ec` would have failed its generate check; `072cc4265`
  regenerated them and that run was cancelled. A fix the lander writes runs `make generate-check` before its push, as a builder's
  does.

- **Chain 15's gate (2026-12-14):** one unit test red, `TestR_VULN_056_TheEndOfLifeDataReadsAsTheSourcesDocument` in
  `test/osvstub`: FC-29 added the runtimes `terraform` and `opentofu` to the products the end-of-life sync keeps, and the stub's data,
  which the sync's reader refuses without every kept product, did not have them. A builder's gates run `./internal/...` and
  `./cmd/...`, not the stubs under `test/`; the briefs now name a stub's tests when a list the stub mirrors changes. Fixed with both
  products in the stub's data and the vulnsync area's count of lines. The German renders found FC-28's and FC-29's module version with
  eight tabs 21 px too wide at 1,024 px and the module's own descriptions taken for English sentences: the submodules' and examples'
  tabs lost their counts and the descriptions are marked `translate="no"` (`ccf0561ec`, pushed with the chain).

- **Chain 13 (`425003445`, run 49296055988, 2026-12-14):** green, every e2e leg included; v0.297.0 runs on the owner's installation
  with RS-6's start check. **Chain 14's gate:** the renders' seed answered `503 database_timeout` twice at a machine load of 48 to 50
  (four builders, one of them running full render passes); the reruns passed. One real finding: the docs shots' number mask took
  K, M, G and T before B but not the SI kilobyte `kB`, so the shot `usage-page` read stale whenever the instance's cache usage per
  hour fell in kilobytes; fixed with a case of the mask's spec (`e8f2de602`).

- **Chain 12 (`e6032ba64`, run 49287101728, 2026-12-14):** Semantic Release released v0.296.0 (FC-13, FC-27, RS-17, RS-16 and the
  lint's heap limit); Code Linting's pod peaked at 7,618 MiB and passed. **Chain 13's gate:** `chart-test` failed in
  `TestShutdownBudgetDerivation` once RS-6's handler timeout check met it: the test validated the packages pod's configuration
  without the pod's role, so the check of the roles that serve `/api/v1/` held `api.handler_timeout` (30 s) to the 10 s the
  packages grace period leaves. The replica itself never makes that check (`serve --role packages`); the test now validates as the
  pod's role.
- **The gate's purge before the renders** (`hack/lander/gate.sh`, about 2 min a gate) was there for `cleanup-tab`'s drift on a
  reused instance; RS-24's seed repairs that drift, so the purge is to be dropped once a gate on a reused instance passes without it.

- **Test and Release 49267125431** (7586f53b6, 2026-12-14) passed every job and released v0.295.0, which the owner's installation runs
  (its node `k8s-main-delta` NotReady, its pods there held in Terminating, their replicas up on the other nodes). Its `Code Linting`
  peaked at 10,220 MiB of its small runner pod's 10,240 MiB.
- **Test and Release 49277950023** (f41676b18, 2026-12-14) released nothing: `Code Linting` sat at its pod's limit from its twelfth
  minute (9,811 MiB resident in the runner container, the kubelet's figure) and was cancelled at its 25 minutes. Chain 11 had passed
  `GOMAXPROCS` (8) to golangci-lint as `--concurrency`, which did not help: the cause of the lost and timed-out lint runs is golangci-lint's
  heap, whose live part stays near 4 GB but which grows to twice that at Go's default `GOGC`, 10.5 GB resident on the development
  machine. Since chain 12 `make lint` runs it with `GOMEMLIMIT=7GiB`: 7.5 GB resident on the same cache misses, 49 s against 38 s
  ([build-and-test.md](../developer/build-and-test.md#the-lints-memory)).
- **Test and Release 49258955412** (12ebb0d64, 2026-12-14) released nothing; three jobs failed. `Code Linting` lost its small runner
  again after 22 minutes, the second time since flux-runner 88a6df1: reproducible, so every release waits for it; the runner pod was
  deleted about twelve minutes into the job, its cause not yet seen (the next lint pod's memory and exit reason are being recorded).
  `integration (shard a)`: `limits` (`TestR_LIM_006`) and `ollamavirtual` (`TestR_OLL_015`) seed remote sections without
  `cache.storeArtifacts`, which RS-4's stored settings read as `false`: such a remote passed every file through. Every remote stored
  before RS-4 would have done the same after an upgrade; a stored section without the member now keeps its copies (chain 10, with a
  unit test that fails without it; the five areas that seed remotes so passed). `e2e (push)`: kind's node never logged its start on
  the large runner, before any test. Chain 10's gate: `ci`'s `TestR_CI_017` without Valkey saw a revocation reach every replica after
  2.99 s against its 2 s under the machine's full load; three runs alone passed in 7 s.
- **Test and Release 49248946080** (30a13b3da, 2026-12-14) released nothing: `Code Linting`, which gates, ended after 22 minutes with
  "The self-hosted runner lost communication with the server" on a small runner, the first lint after flux-runner 88a6df1 (its
  `make lint` took 11 to 17 minutes on the three runs before); the pod's events had expired when looked at, so the cause is not
  verified; an out-of-memory kill under the pod's 10 GiB limit is the suspicion to check if it recurs. `integration (shard b)`:
  `transfer`'s validation case sent `"generic":{}`, refused no more since FC-41 gave generic settings; FC-11's 994dafea8 sends a
  settings that is no object (chain 9). `e2e (npm)`: trusted publishing passed with chain 8's fixture; `TestNPMCollapse` E2.9 saw
  the advisory locks fall from 1 to 0 while the flight ran, a lease given up, which the check took for a finding by comparing for
  equality; it flags only a transaction held across the wait or a lock the flight adds (chain 10). Chain 9's gate saw `proxy`
  `TestCollapse` count 2 upstream GETs once under the machine's full load (four builders, renders, integration); three runs alone
  passed; not reproduced, watched in CI.
- **Test and Release 49239408281** (e14629171, 2026-12-14) released nothing: `unit tests` failed, so Semantic Release skipped; three
  causes, none a flake. `unit tests`: `TestR_ARCH_024_AStepThatDoesNotReturnSaysWhichAreaItIsIn` saw a third warning after the step had
  returned, a tick of `watchStep`'s watcher that raced the close; the stop now waits for the watcher (4d0c8fb1f, reproduced with
  `-race -count=300 -cpu 1,2` and green with the fix). `integration (shard c)`: the identity tests `TestAPIOperations` and
  `TestR_AUTH_039_SCIMProvisioning` got `/status/breakGlass/lockout/threshold: number must be at least 1` because the harness's
  break-glass settings had no lockout, which RS-20 made part of the status; the harness carries the lockout a replica starts with
  (0d5b2fc0f). `e2e (npm)`: `TestNPMTrustedPublishing` got 403 for all three clients on a publish through `e2e/npm-all`, a fixture
  whose mapping granted only `npm-local` while a write through a virtual needs read on the virtual (R-AUTHZ-009 rule 5); the mapping
  grants both, the token was not widened, and an integration case of area `ci` holds the gate (f69c6bcb9).
- **Test and Release 49224396540** (e8ac1280b, 2026-12-14) released v0.293.0; two jobs that do not gate failed. `integration (shard c)`:
  the `package_owned_by_other_owner` copy code of 49216818622, fixed in chain 6 (49a88d1b9). `UI layout checks (screens, part 4 of 6)`:
  `new-go-remote as power` did not see `upstream-test-hint` within 15 s after the route answered the upstream test; rendered again on
  chain 7, 81 screens of the pattern, green, so not reproduced and counted as a flake until it recurs. Chain 6's gate found
  `repository-settings-deb-virtual` failing in both languages: the effective order is read from `effectiveMembers` since RS-10 and the
  walk changed only `members`; the walk answers both (19af6726c).
- **Test and Release 49216818622** (1047cc853, 2026-12-14) released v0.292.0; two jobs that do not gate failed, no flake.
  `integration (shard a)`: the `debkeys` reindex case of 49208844260, fixed in chain 5. `integration (shard c)`:
  `TestR_STOR_119_ANpmVersionIsCopiedDecidedAsAPublish` got `package_owned_by_other_owner`, a code of the ownership check (internal/authz)
  that the closed `CopyCode` list lacked, as it lacked `name_reserved`; both listed and said in the dialog, the copiers' code check names
  them (chain 6). Chain 4's gate had found the same for Terraform's `terraform_version_*`; the check reads one package, so a refusal of
  another package is listed by hand.
- **Test and Release 49208844260** (2b8e1341b, 2026-12-14) released v0.291.0; one job that does not gate failed, no flake:
  `integration (shard a)`, `TestR_REPO_016_ReindexWithoutAJobBuiltIndexAnswers405` of `debkeys` took an npm repository as one without a
  reindex, which FC-2 gave npm; the test takes a generic repository now (chain 5). FC-2's gate ran npm's areas, not `debkeys`.
- **Test and Release 49203235686** (474b04bd0, 2026-12-14) released; every job passed, the layout legs and e2e included, for the
  first time this day.

- **Test and Release 49196023122** (4882e01f6, 2026-12-14) released; jobs that do not gate failed, none a flake. `e2e (access-long)`
  and the yank screen of `UI layout checks` part 1: as in 49189960961, fixed with the next push. Part 4: the shot `cleanup-tab` read
  "0 versions scheduled" where the manual's picture reads 2: the leg ran across 02:30 UTC, the hour the seed's rule `stale-versions` was
  scheduled at, and the scheduler's run came after the seed's own. The seed's rules now run twelve hours from the seed.

- **Test and Release 49189960961** (3e842fcc4, 2026-12-14) released v0.288.0; four jobs that do not gate failed, none a flake.
  `integration (shard c)`: OCI conformance's blob deletion after a trashed manifest, as in 49182205359; its fix (Q-OCI-340) was not yet
  in the push. `UI layout checks` part 3: the yank screen's walk clicked the version menu's first item after a divider, which since
  **Copy to…** (M8-P4) opens the deprecation's dialog with its button disabled; it opens **Change reason** by a test id now. `e2e
  (access-long)`: the access journey expected no folder menu for a reader, who is offered **Copy to…** since Q-UI-2082; it expects that
  item alone now. Part 6: the manual's shot `cleanup-tab` was stale against CI. Cause: the render seed starts the cleanup runs once per
  instance, so on an instance seeded the day before the runs' times show as dates, the time column is wider and the runs table stacks at
  1,024 px; CI seeds fresh every job and shows "Today …" unstacked. The shot of 3e842fcc4 was taken on such an instance; it is taken
  again on a freshly seeded one, and the lander's gate removes its instance's data before it renders, as CI seeds (about two minutes).

- **Test and Release 49182205359** (7b4d045ce, 2026-12-14) released v0.287.0; jobs that do not gate failed. `integration (shard c)`:
  `TestOCIConformance/local` failed ten specifications: since the trash can, a client's manifest `DELETE` keeps the manifest's rows in the
  trash, and the blob `DELETE` that follows answered `409 DENIED` (R-OCI-018 read every row). Fixed with the next landing: a manifest in
  the trash holds nothing against a deletion, its restore waits for what it names (Q-OCI-340); the suite runs only under its own build
  tag, so the local gates had not run it. `e2e (vuln)`: the second `up.sh` timed out because the new api revision never passed its
  `startup` check (every other check passed, no further log line; the scanners waited on it); passed on its rerun. Cause not found: a
  start-up step logs nothing while it runs. Since the next landing a step past 30 s logs its area every 30 s (R-ARCH-024), so a recurrence
  names the step.

- **Test and Release 49170736868** (78ef0677e, 2026-12-13) released nothing: `Code Linting`, which gates, ran past its 25 minutes
  ("The job has exceeded the maximum execution time of 25m0s"); golangci-lint lints cold in every job (its cache under `.out/`), and
  the lint step had grown from 13 to 24 minutes over the day's runs on the small runners, which request no CPU (§4). Fixed with the
  next landing: the lint job keeps golangci-lint's cache in the Actions cache (Q-ARCH-1271); the first run after it is still cold.
- **Test and Release 49161822172** (843053646, 2026-12-13) released v0.286.1; `integration (shard a)` failed on
  `TestR_VULN_020_TheFirstPageAtScale`: the first page under a pattern grant sorted by `-package` took a median of 1.04 s against its
  bound of 1 s, the grant's other sorts 613 to 891 ms (460 to 533 ms in run 49151232121). The push changed no listing code; passed on
  its rerun. The bound sits within a factor of two of a loaded runner's pace under a pattern grant: if it recurs, the grant's first
  page is measured on a quiet host and made faster, or the bound becomes a measurement (CLAUDE.md).
- **Test and Release 49151232121** (5dafd90a1, 2026-12-13) released v0.286.0; jobs that do not gate failed: `integration (shard a)` on
  `ociremote`'s `TestR_OCI_040_ARemotesConfigurationIsReadOnceItIsStored` (its blob reads timed out in the node's stall), `(shard b)` on `TestR_VULN_034_…` (`vulnimage/flow_test.go:526`, a 4 s clock wait for the push's scan job), the
  layout checks' parts 2 to 6 on render and readiness timeouts. Cause, from the runner cluster's scheduling events (the builder of
  UT-11): five of the six layout legs and shard a ran on one node, `k8s-runner-lambda`, which stalled from 19:26 to 19:31; the small
  class requests no CPU, so the scheduler stacked them there (shard a at 4.5 times its baseline, shards b to d elsewhere at their pace).
  The tests' waits are UT-12's, the placement waits for the owner (§4). The failed jobs passed on their rerun. The release's pages deployment timed out at
  GitHub (`Timeout reached`), so the chart index lacked 0.286.0 until its rerun.
- **Test and Release 49145918810** (7a59704cb, 2026-12-13) released nothing and was cancelled for the next push: `unit tests` failed on
  `TestR_STOR_003_FoldLoopWaitsTheIntervalAfterAPartialBatchAndAfterAFailure` ("iteration 4 began -499218h after the one before": the
  test waited for the call counter, which rises before the fourth start is stamped; it now waits for the stamp), `Code Linting`'s
  self-hosted runner lost its connection after 21 minutes, and `UI layout checks (fixtures and dialog states)` failed once in WebKit on
  `requests.spec.ts:308` ("an act whose call is still open waits for its answer" settled on `frames`, not `calls`): watched in the next
  runs; a second failure is looked into. The nightly `HA and Performance (all legs)` 49132243707 lost `drain-roles` and `npm-ha` in the
  runners' name-resolution outage of 16:48 to about 17:20 (a `kubectl exec` stream closed 1006, 503s in the warm-up, artifact uploads
  refused).
  Test and Release 49148441397 (156cd1cb2) held its release the same way: `unit tests` failed on `TestServeProcess` (its drain fixture,
  built since 2026-12-12 with the unit run's race detector and coverage of every package, was not ready within the test's 15 s on a
  runner carrying two runs; on the failure path the test read the process's output while it was written, a data race of the test).
  The wait is 60 s now, a bound on a start that never ends, the time to ready is logged (1.9 to 5.2 s locally at load 100), and the
  output buffer is locked. Its WebKit fixtures failed on `requests.spec.ts:323` with the same `frames` for `calls`: a second failure,
  so UT-11 takes it.
- **Test and Release 49134807085** (3a2363b30, 2026-12-13) released nothing: the runners lost their name resolution from about 16:48
  (`EAI_AGAIN` for the artifact and results hosts, `go install` against `GOPROXY` stopped after 300 s in `Code Linting`, `chart`'s tests
  waited 5 minutes on IO), so the unit tests passed and their uploads failed, and Semantic Release did not run. Its commits (UT-9, FU-3)
  go out with the release of the next push.
- **Test and Release 49130110255** (c8595d4de, 2026-12-13) released v0.285.0; `integration (shard a)` and `(shard d)` were stopped
  by their 45-minute limit. Every test of both shards turned 10 to 30 times slower from 16:26 on, on two runners at once (`tfprovider`
  61 s of weight, 18.6 min and not ended; `registry` 18 → 427 s; `vulnaudit` 20 → 308 s; read from the shards' `test-integration-*.json`),
  while the kind legs' Quader image built and three layout parts rendered on the small runners beside them, with the runner capacity at
  two thirds until about 2026-12-19. No test hangs: `TestR_TFP_007` passes in 8 s and `TestR_ANS_041` in 2.4 s on the same commit
  locally. The integration log's lines come through `TESTLOG`'s buffered `sed`, so their times are late by minutes; the JSON's times
  are the ones to read. In the same window `e2e (access-long)` timed out 14 of its 33 journeys waiting for the user menu after the
  identity provider's sign-in, `e2e (npm)` took 11.6 s for `npm11 org ls` against an 8 s bound, and four layout parts were stopped by
  their limit; both legs were green on the two runs before. To watch whether UT-10's parallel seed of the layout legs (eight uploads
  at once) adds to the neighbours' load.
- **`TestThePodsOfTheIntegrationTierHoldTheBlocksOfItsTextProfiles` of `internal/tools/covermerge` failed once under load** (the
  builder of FU-1, 2026-12-13, beside renders and integration runs; it passed alone): to watch in CI's unit job.
- **Test and Release 49092609248** (5e2302d92, 2026-12-13) released v0.279.0 and failed two jobs, both races of a test, fixed the same
  day: shard c's `TestR_BAS_070_…/a read cut after its first segment …` read a front record's bytes before the proxy had returned (the
  record's `Bytes` are set after `ServeHTTP`, while the Bastion answers its caller from the last byte; now `front.Finished` waits for
  the record), and `e2e (npm)`'s login during valkey's FLUSHALL lost its output because `execPTY` closed stdin on a timer while npm's
  request was still out (now open until the client ends; the next npm leg shows it). Test and Release 49097373643 (7d106849d, v0.280.0)
  failed the same two ways before the fixes reached `main`: shard d's `TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked`
  ("fetched pending::1", the race OC-12 fixed) and the npm leg's login during a Sentinel failover. A docs shot that counts a cleanup run
  (`cleanup-tab`) is stale on a reused local instance ("Completed 2" against "0") and green on a fresh one, as `upstream-registries`'. Test and Release 49102030418 (61f7ffc05) held no release: every
  job green but `web (Angular)`, whose `earlier-images.spec.ts` (R-OCI-058) dated its rows on 2026-12-12 and read "Replaced yesterday"
  a day later; the rows are now dated from the clock. The npm leg passed with stdin open until the client ends.
- **The nightly's `format-helm` and `format-pypi` minutes are derived** (9 each in `nightlyMinutes`): the push legs are measured on
  `main` since 2026-12-12 (`e2e (helm)` 6.4 and 8.5 min, `e2e (pypi)` 7.2 min, test-cost.md §36 and §38, both green on the landed
  trees); the first nightly replaces the two in `nightlyMinutes` and §17. `helmvirtual`'s "about 4 s" of the spec still wants a quiet
  measurement (4.4 s in a landing gate at load 30, 2026-12-13).
- **A folder delete of a NuGet package may answer `409 generated_item`**, because its `.nuspec` is a generated item
  (`internal/formats/nuget/handlers_publish.go`) and R-STOR-018 refuses a subtree that holds one; PyPI's `.metadata` met the same and
  became an ordinary item guarded by the format's removal hook (Q-PYPI-27). Derived from the code by the builder of PY-3, 2026-12-12, not
  measured: one integration case measures it, then the same fix or the platform's folder delete taking a generated item with its source.
- **The integration stack's database answered 503 "the database is not available: context deadline exceeded" three times on
  2026-12-12, each at a machine load of about 40** and each passing alone on the same tree: `TestProtocol` of `oci` (the builder of
  OM-5), `TestR_DEB_027_…` of `debvirtual` in the gate of HELM-10 (the replica's readiness checks of the database, the schema and the
  object store timed out together; the area took 575 s against 127 s; alone 34 s) and `TestR_ARCH_024_…` of `files` in the gate of OC-2
  (its setup's policy; alone 28 s), and once a statement timeout of `OCIBuildCacheLatest` (EXPLAIN about 1 ms) in a render run of
  the builder of OC-3 at load 87: load, not code; watched in CI, where the runners carry no such load.
- **An endpoint's exposure fingerprint is the ceiling's also where its listener does not restrict** (seen by VF-1, 2026-12-13): a
  configured endpoint in mode `all` gets `fingerprint("all")` and `scan` the fingerprint of an empty rule set, where the doc comment of
  `EndpointFacts` promises `""`; only cache keys and ETag text, no reader sees more or less. Taking it from the ceiling only where the
  listener restricts changes the ETag of every document on the default endpoint; to be decided with the next change of exposure.
- **Step 4 of `backup`'s KillNine has about 0.4 s instead of 1.9 s to catch the restore's load** since UT-3 seeds 60,000 audit rows
  (the builder estimates a flake under 1 % a run, not seen in CI): watched in CI; if it fails on the restore phase, the seed rises to
  120,000 rows (about 4 s a run).
- **OCI behind an endpoint with exposure rules is tested for a local repository only** (the builder of OC-6, 2026-12-13): a remote's and
  a virtual's paths and the package screens are wired the same way (read, not run); a remote's referrer is exposed once stored
  (H-3371). One integration step for a virtual behind a range would show it in about a second.
- **Code Linting passed its 25-minute limit under the same load** (run 49022972770, 2026-12-12: golangci-lint ran 17.5 minutes,
  `go vet` was cut at its end; the green runs of that evening took 14 to 20 minutes, test-cost.md's basis is 235 to 251 s): the release
  of that push was skipped; the next push releases both. Overload, not code; the job's limit stays, since raising it would only hide
  the load.
- **Four runs of `main` at once overran the runners on the evening of 2026-12-12** (the runs of four landings started between 17:01 and 18:51 and
  the nightly set, on two thirds of the runner capacity while delta is lost): in run 49012529735 the integration shards b and c and two
  screen parts were stopped by their 45-minute limit, two parts failed (an npm publish of the seed, `web/e2e/renders/used-by.ts:62`,
  passed its 30 s; a click and a screenshot passed their 15 s), Quader took 3 minutes to start and the database answered with i/o
  timeouts; run 49010042355 lost shard c and four screen parts the same way; run 49027831456 lost shard d to its limit at 45 minutes,
  every package it had reported green (`ci` 265 s, `vulnsync` 185 s, `vulnfindings` 139 s). Nothing points at the code: a run of `main` runs to its end
  by decision, so the lander pushes landings together while the capacity is short. Once in one log PostgreSQL wrote "SSL error:
  decryption failed or bad record mac" and "unexpected EOF on client connection with an open transaction": not seen before; if it
  recurs outside such a load, it is looked into.
- **The Ollama nightly set's minutes are derived** (9, from `e2e (huggingface)`'s 7.2 to 8.6 min on main; the set measured 5 s, the
  whole step 34 to 38 s on kind): the first nightly replaces them in `nightlyMinutes` and test-cost.md §17 (the builder of OL-6, 2026-12-12).
- **The Hugging Face nightly set's minutes are derived** (about 9 from Terraform's leg of the same shape; the push leg measured 7 min 47 s
  in CI on 2026-12-11, its client images 1 min 52 s): the first nightly replaces them in `nightlyMinutes` and test-cost.md §17.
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

No question waits: the owner answered the three of 2026-12-14 the same evening (H-2883 "Option b", the release job "A", H-3649
"Option a"; [decisions.md](decisions.md)). He is back for questions on 2026-12-15; a question found before then is written here.

Decisions to present, one at a time ([rules.md](rules.md#5--decisions-and-the-owners-answers)), after deciding by his rules
whatever they already answer (his answers of 2026-12-09: [decisions.md](decisions.md#2026-12-09--the-security-gaps-of-2026-12-01-are-to-be-closed-and-the-open-questions-of-his-installation)): none open since his answers
of 2026-12-12 (the German versions tables stay blocks; promotion is built with M8).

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
- **His installation trusts the whole pod network as proxies** (the sweep, 2026-12-14): `server.trusted_proxies` is
  `10.252.0.0/16`, so any pod of the cluster sets the client address Quader records and rate-limits by
  ([H-2349](../security/bastion.md#h-2349--a-bastions-network-that-servertrusted_proxies-covers-is-trusted-for-every-request-and-only-logged)); a narrower range needs fixed addresses of the ingress controller. For his information.
- **A Hugging Face account for one live probe, from 2026-12-21** (the owner, 2026-12-14: "Account bekommst du erst ab 21.12. … Das
  besorge ich dir dann"). Until then nothing asks for it. On that day, one probe of the answers the spec marks [NV]
  ([formats/huggingface.md](../spec/formats/huggingface.md), the list under its research table), each written back as `[V-live <date>]`
  and the test upstream corrected where the Hub differs:
  - a gated model the account has not accepted: 401 or 403; a private model asked anonymously: 401 `RepoNotFound` or another answer;
    a gated model the account accepted, read through a remote with that account and then by a Quader member without one (Q-HF-15);
  - the Hub's page size of a tree; whether a model's default branch can be other than `main`;
  - a one-segment legacy name (`gpt2`) and a case variant of a name: a redirect is expected (R-REPO-039);
  - `resolve/<name>/…` where a branch and a tag share the name: which one the Hub answers;
  - whether the Hub's first commit of a new model holds `.gitattributes`;
  - `huggingface_hub`'s read timeouts and the statuses its download retries, against the live Hub (PKG-HF-008).
  The account's token goes into a remote's credential on his installation or a local file the probe reads; it is never written into
  the repository, a log or a report (the builder of HF-3, 2026-12-11; the list completed by the lander, 2026-12-14).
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
