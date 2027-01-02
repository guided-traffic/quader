# Curating a remote repository

Status: specified on 2026-11-23; its contracts (the tables, the types, the codes, the events, the keys) are built, the delivery rules (R-CUR-001
to R-CUR-006, R-CUR-017, package R2) are built in the places [Q-CUR-42](#q-cur-42--the-places-the-rules-decide-as-built-kit-check-23-oci-and-debian-in-the-kit)
names, the downloads ahead with their queue (R-CUR-010 to R-CUR-013, package R4), the examination, the requests and the retention
(R-CUR-014 to R-CUR-016, package R2b, with what [Q-CUR-140](#q-cur-140--an-examination-row-names-the-files-its-runs-stored-a-discard-removes-what-belongs-to-the-version-alone)
to [Q-CUR-148](#q-cur-148--every-persons-ask-is-recorded-the-last-asker-who-withdraws-ends-an-entry-no-client-was-refused) decide), the upstream catalogue
(R-CUR-007 to R-CUR-009, package R3, with Debian's search of [Q-CUR-62](#q-cur-62--debian-searches-the-name-provides-and-the-short-description-the-long-descriptions-and-read-the-index-wait)),
and the screens (R-CUR-018): the tab strip and the tab **Downloads** (package R5a), the tab **Upstream** and the
settings' section **Delivery** (package R5b, [Q-CUR-150](#q-cur-150--the-strip-holds-the-content-upstream-and-downloads-for-every-signed-in-reader-the-strip-counts-the-open-requests-itself) to
[Q-CUR-155](#q-cur-155--the-catalogues-own-states-are-sentences-of-the-screen-the-upstreams-own-sentences-stand-as-the-upstream-wrote-them)),
and the end-to-end case of each format, the journey of the tab Upstream and the manual's page (package R6,
[Q-CUR-160](#q-cur-160--an-oci-referrers-tag-is-no-version-it-follows-its-subject) to
[Q-CUR-163](#q-cur-163--the-background-engine-of-the-role-api-shares-the-caches-of-its-read-only-view));
since 2026-12-10 also Debian's long descriptions in the search, **Read the index** and the gauge `quader_remote_delivery_requests_open`
([Q-CUR-269](#q-cur-269--debians-long-descriptions-come-from-translation-en-and-from-a-packages-records-own-lines-under-apts-description-md5)
to [Q-CUR-271](#q-cur-271--the-gauge-of-open-requests-is-set-by-the-dispatch-task-with-the-queues-gauges)). The owner asked for it on 2026-11-23 (task T-24),
at 12:38:

> In Repositories, die Remote sind, fehlt mir dafür ein Reiter um das Remote zu durchsuchen. Manche Varianten von
> remote-Repositories lassen sich ggf. nicht duchsuchen, dass musst du dann vom Repository-Kind abhängig machen. Hier will ich also
> einen Reiter. Es soll damit möglich sein, das remote zu durchsuchen und Downloads in den Pull-Trough direkt über den Browser zu
> triggern. Gerne auch Bulk, in verschiedenen Stufen. Eine ganze Sub-Sektion, alle Versionen eines Artefakts oder nur eine Version
> eines Artefakts, das muss alles wenn technisch möglich über das GUI abrufbar und bedienbar sein.
>
> In manchen Firmen will man bei einem Pull Through auch gezielt nur Teile des Remotes intern Freigeben. Wir brauchen in bei
> Remote-Repos als ein Whitelisting und Blacklisting Konzept. Default ist Blacklisting, alles kann gepullt werden, außer Artefakte
> die gezielt disabled wurden. Es gibt aber auch ein Whitelisting Konzept, bei dem zum Beispiel in einem Unternehmen nur bestimmte
> python-libaries und auch nur in bestimmten version an die mitarbeiter ausgeliefert werden. Ein Admin, Owner oder Maintainer eines
> sollchen Repos kann dafür in den Remote-Strukturen stöbern, alle Versionen (+ Zukünftige) einer Libary freigeben, oder nur
> bestimmte Versionen. Außerdem kann der Download von bestimmten Artefakten oder ganze Bereiche eines Remotes getriggert werden,
> damit direkt mit dem aufbau des Caches begonnen wird bevor der erste Client dies angefragt hat.
>
> Remote-Repos benötigen auch einen Reiter mit dem der User sich die aktuelle Download-Queue des Remote-repos anschauen kann um
> während des Aufbaus eines Caches begleiten zu können. Hier müssen auch Fehler beim Download technisch präzise beschrieben sein und
> ein Re-Trigger muss möglich sein.
>
> Suchfunktion, ganz klar, ich will im Remote Repo suchen können wenn technisch möglich. Also wenn ich mit apt search suchen kann,
> können wir das bitte auch im Frontend. ich will im PIP remote nach python-gitlab suchen können, das Paket finden und auch die
> Versionen angezeigt bekommen.

At 12:57:

> Sollte ein Repo auf Whitelistig gestellt sein, also Libaries müssen "freigegeben" werden damit der Cache diese anbietet, kann ein
> Nutzer der selber nicht whitelisten kann, eine lib oder lib+version "beantragen", berechtigen Usern wie Administratoren oder
> Maintainern wird diese dann in diesem Repo angezeigt/hervorgehoben, nach der Freigabe durch eine berechtigte Person startet quader
> den download direkt.

At 13:01:

> oder wird der Download ggf. direkt gestartet um die lib durch quader untersuchen zu können? Klingt auch gut. Es muss auch möglich
> sein, für ein Maintainer, eine Version und alle Versionen einer Lib herunterladen zu können, ob diese auf vulns und malware
> untersuchen zu können, ohne direkt den Download dieser lib zu ermöglichen. Eine Art pre-cache für untersuchungen.

His word of 08:09 the same day stands: no new format is built. PyPI, his example, is not specified here; this page shows that its
design carries PyPI and three other formats by one table (R-CUR-023), and the five formats with a remote class today (npm, NuGet, OCI,
Debian, Ansible Galaxy) are specified in full, each on its own page.

This page specifies, for every remote repository of every format:

- **the delivery rules**: a remote delivers everything except what is blocked (the default) or only what is allowed; a rule allows
  or blocks a sub-section of the upstream, a package with every version (future ones included) or one version; the narrowest rule
  decides. The include and exclude patterns of a remote become rules (R-CUR-001 to R-CUR-006);
- **the refusal** that a rule gives a client, in each format's shape, its place before a fill, at the serve point and in documents,
  through a virtual repository and a Bastion (R-CUR-003, R-CUR-004);
- **the upstream catalogue**: a port of the format contract with declared capabilities (search by the upstream, search by Quader over
  an index it holds, levels, lookup by exact name, versions with what the upstream tells of each), its budget, its cache and its bounds
  (R-CUR-007 to R-CUR-009);
- **downloads ahead of a client** at three levels (a version, every version of a package, a sub-section), and the repository's
  **download queue** with its states, its failures in the failure's own words and its restart (R-CUR-010 to R-CUR-013);
- **fetching for examination**: content stored and scanned while the rules do not deliver it, with each scan's verdict beside the
  decision, and how long it lives (R-CUR-014, R-CUR-016);
- **requests**: a user who may not allow asks for a package or a version; those who may allow see the requests, with what clients
  asked for and the rules refused, and an allow starts the download (R-CUR-015);
- **future versions** and the mirror (R-CUR-017), the screens (R-CUR-018), audit events and metrics (R-CUR-019), configuration
  (R-CUR-020), replicas and backups (R-CUR-021), the tests and what they cost (R-CUR-022).

| Topic | Owner |
|---|---|
| The mirror mode, the remote request path, virtual resolution, the probe's background download, the journal of narrowings | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019, R-REPO-024, R-REPO-025, R-REPO-050 to R-REPO-061, R-REPO-065 |
| Who may populate a cache; the repository actions | [authorization.md](authorization.md) R-AUTHZ-006, R-AUTHZ-008 |
| The combined serve decision of the malware gate, the vulnerability block and the signature gate | [signatures.md](signatures.md) R-SIG-069 |
| The vulnerability miss gate | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015 |
| The download limits and the charge of a background download | [usage-and-limits.md](usage-and-limits.md) R-LIM-037, Q-LIM-19 |
| The repository page and its tabs; the listing of a remote | [api-and-ui.md](api-and-ui.md) R-UI-052, R-API-081 |
| What each format's catalogue reads and how it filters its documents | [formats/npm.md](formats/npm.md) R-NPM-049, [formats/nuget.md](formats/nuget.md) R-NUGET-035, [formats/oci.md](formats/oci.md) R-OCI-038, [formats/debian.md](formats/debian.md) R-DEB-036, [formats/ansible.md](formats/ansible.md) R-ANS-047 |
| The revocation feed of a Bastion | [bastion.md](bastion.md) R-BAS-015 |
| The security view of this page | [../security/remote-curation.md](../security/remote-curation.md) |
| The work packages, their files and their tests | [../developer/remote-curation.md](../developer/remote-curation.md) |

## Terms

| Term | Meaning |
|---|---|
| Upstream catalogue | What a person sees of a remote's upstream through Quader's management API: a search, the levels above a package, a lookup by exact name, the versions of a package with what the upstream tells of each. It is never a package protocol route and never stores into the cache (R-CUR-008). |
| Delivery mode | `allExceptBlocked` (the default: every package and version is delivered unless a rule blocks it) or `onlyAllowed` (nothing is delivered unless a rule allows it). A member of the repository's configuration (R-CUR-001). |
| Delivery rule | A subject (a sub-section, a package, or a version of a package) and an effect (`allow` or `block`), a row of the repository (R-CUR-001, R-CUR-006). |
| Sub-section | A name pattern of R-AUTHZ-005 in the format's name rule: an npm scope (`@acme/*`), a NuGet ID prefix (`Contoso.*`), an image namespace (`library/*`), a Galaxy namespace (`community.*`), a Debian name prefix (`lib*`). As a rule's subject it always matches names; as the level of a download it is a level the catalogue lists (R-CUR-010). |
| Delivered | The rules let a version reach clients in this repository. A gate (the malware gate, the vulnerability block, the signature gate) may still refuse a delivered version; those are separate checks with separate deciders (R-CUR-014). |
| Download ahead | A download into the cache that no client's request caused: started by a person through the management API, by an allow, by a request, by a bulk, or by a probe (R-REPO-065). It does not depend on the rules: what it stores and the rules do not deliver is stored for examination (R-CUR-014). |
| Queue row | One version of one package that a download ahead fetches, a row of `remote_download` (R-CUR-011). A bulk is expanded into queue rows. |
| Request | A person's ask that a package or a version be allowed; one entry per subject, with everyone who asked and what clients asked for and the rules refused (R-CUR-015). |

## Requirements

### R-CUR-001 · The delivery mode and the delivery rules of a remote repository
Priority: **P1** · Covers: SEC-007

- **The mode** is the member `remote.delivery.mode` of a remote repository's document (R-REPO-024): `allExceptBlocked` (default) or
  `onlyAllowed`. The owner's two concepts, "Blacklisting" and "Whitelisting"; the words of the API and the screens are those of
  Q-CUR-2.
- **A rule** has a subject and an effect:

  | Subject (`kind`) | Holds | Matches a package name and version when |
  |---|---|---|
  | `section` | `pattern`: a name pattern of R-AUTHZ-005, folded by the format's name rule ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-005), matched by the one matcher of Q-STOR-9 | the pattern matches the name |
  | `package` | `name`: one normalized package name; on an `allow`, an optional range of versions (R-CUR-026) | the name equals it; every version, future ones included, or with a range the versions inside it |
  | `version` | `name` and `version`: the version in the format's canonical form (R-CUR-006) | both equal |

  The effect is `allow` or `block`. A rule has an optional note (at most 1,000 characters) that only those who may read the rules
  see (R-CUR-005).
- **The decision** for a package name `n` and a version `v`, the same everywhere it is asked (R-CUR-003):
  1. the rules of the narrowest kind that matches decide: a `version` rule of `n@v`, else a `package` rule of `n`, else the `section`
     rules whose pattern matches `n`;
  2. among the rules of that kind that match, `block` wins (two sections can match one name);
  3. no rule matches: the mode decides; `allExceptBlocked` delivers, `onlyAllowed` does not.
- **The package's decision** (for a request that names a package and no version: a package document, a version list, a tag list) is
  "delivers some version": the package is delivered when step 1 to 3 at the package level (a `package` rule of `n`, else the sections,
  else the mode) give `allow`, or when a `version` rule of `n` allows. A package that is not delivered is refused whole; a package that
  is delivered has its documents filtered to the delivered versions (R-CUR-003).
- **Examples** (*example*), mode `onlyAllowed`:

  | Rules | `lodash@4.17.21` | `lodash@4.17.20` | `@acme/ui@2.0.0` | `left-pad@1.3.0` |
  |---|---|---|---|---|
  | `package lodash allow` | delivered | delivered | refused | refused |
  | `version lodash@4.17.21 allow` | delivered | refused | refused | refused |
  | `package lodash allow`, `version lodash@4.17.20 block` | delivered | refused | refused | refused |
  | `section @acme/* allow`, `section @acme/ui* block` | refused | refused | refused (the block wins at equal width) | refused |
  | `section @acme/* block`, `package @acme/ui allow` (mode `allExceptBlocked`) | delivered | delivered | delivered (the package is narrower) | delivered |
  | `package lodash allow` from `4.17.21` (R-CUR-026) | delivered | refused (`outsideRange`) | refused | refused |

- A `version` rule names one version; a range is part of a package's allow (R-CUR-026, Q-CUR-3 as revisited by
  [Q-CUR-220](#q-cur-220--a-range-is-one-optional-pair-of-bounds-of-a-packages-allow)). To allow a subset of a blocked section, allow its packages.
- The mode and the rules bind **every caller**, administrators included, on the package protocols and on `/files/`, as the patterns
  did (R-REPO-005): they say what the repository delivers, not who may read it.
- **A format without package names** (`PatternSubject: path`, the generic format): the subject of every decision is the file's canonical
  path. Its rules are `section` rules whose pattern is a path pattern of R-AUTHZ-005, matched on the path, and the mode; a `package` or
  `version` rule, a range, a request, an examination, a bulk and a sync answer `422 not_applicable`, since each names a package
  ([repositories-and-proxy.md](repositories-and-proxy.md#q-repo-545--a-remote-of-a-format-without-package-names-delivers-by-path-sections-and-has-no-catalogue)
  Q-REPO-545). Built: `Canon.Paths` and `Set.Path` of [rules.go](../../internal/remotecuration/rules/rules.go), the path compiler
  `CompileSection` of [delivery.go](../../internal/repository/delivery.go), the `422` of the store (`NamesNoPackage` of
  [store.go](../../internal/remotecuration/rules/store/store.go)) and of the API (`namesNoPackage` of
  [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go)), the decision in `UndeliveredFile` of
  [delivery.go](../../internal/formats/delivery.go), the `422` of `delivery.examineOnRequest`,
  `delivery.examinedRetentionDays` and `mirror.include` other than their defaults ([validate_mirror.go](../../internal/repository/validate_mirror.go));
  integration `TestR_GENERIC_024_ASectionRuleDecidesAPathOfAGenericRemote` and
  `TestR_CUR_001_WhatNamesAPackageIsNotApplicableOnAGenericRemote` (area `genericremote`). The check of `delivery-rules/check` takes the
  path as `name` and no `version`.

  ```mermaid
  flowchart LR
    G["GET /files/it/files/nightly/tool.tar.gz"] --> D{"rules.Set.ByPath()"}
    D -- "no: a package format" --> P["Decide(name, version)"]
    D -- "yes" --> S["Path: the section rules on the path, else the mode"]
    S -- refused --> R["403 not_allowed_in_repository, no upstream request"]
    S -- delivered --> U["R-REPO-025's fetch"]
  ```

Acceptance criteria:

- Unit (`internal/remotecuration/rules`, milliseconds, a table of about 40 cases): the table above, a section and a package of the same
  name, two sections with different effects, a version rule beside a package rule of the other effect, an empty rule set in both
  modes, the package's decision with only a version rule, a name the format's rule folds (NuGet `Newtonsoft.Json` and
  `newtonsoft.json`), and a version given in a non-canonical form (NuGet `1.0` against a rule on `1.0.0`).
- Integration (`genericremote`, files of 64 bytes): on a generic remote a `section` rule serves one path and refuses another without an
  upstream request (formats/generic.md R-GENERIC-024); a `package` rule, a request for an allow and a download ahead answer
  `422 not_applicable`.

### R-CUR-002 · The include and exclude patterns of a remote repository are rules
Priority: **P1** · Covers: quader-only

- A remote repository has **no** `includePatterns` and `excludePatterns` (R-REPO-005): a write that sets either on a remote answers
  422 with the reason `not_for_kind` at its pointer, and a remote's document reads back without them. What they said is said by rules: an exclude
  pattern is a `section` rule with `block`; an include list is the mode `onlyAllowed` with a `section` rule with `allow` per pattern.
  The two lists are no second mechanism beside the rules (Q-CUR-4). Local and virtual repositories keep their patterns as R-REPO-005
  says.
- **No migration** carries a stored remote's patterns into rules (the stage's rule, [CLAUDE.md](../../CLAUDE.md)): a remote that held
  patterns before this change delivers everything until its rules are set. Its stored lists are read by nothing: neither the snapshot
  nor its document holds them, so an update of it is not refused for them and the next write stores the section without them
  ([Q-CUR-45](#q-cur-45--a-remotes-stored-patterns-are-not-read-into-its-document-either), `TestR_CUR_002_AStoredRemotesPatternsAreNotRead`).
  A mirror whose bound were those patterns does not run until it has a bound of its own
  ([Q-CUR-43](#q-cur-43--a-mirror-without-its-bound-does-not-run-and-says-so)).
- **What a blocked name loses:** a pattern hid a package from every view, its findings included, because it was not served
  (`internal/packages/view/service.go:194`, `internal/vuln/report/report.go:220`). A rule does not hide: what a remote stores and its
  rules do not deliver stays visible, with its verdicts, to whoever may read the repository's content in the screens and the management
  API, marked as not delivered with the reason (R-CUR-014, R-API-081); only the data path refuses it, and its documents leave it out
  (R-CUR-003). Nothing of a remote has to stay hidden from every view: what it stores came from its upstream and was fetched by a
  decision of this installation (Q-CUR-4).
- **What stays a routing rule:** a remote never asks its upstream for a name that its rules do not deliver, on a client's request
  (R-CUR-003), as it never asked for a name outside its patterns. Only a download ahead asks for it (R-CUR-010, R-CUR-014), never a
  client. The refusal of a name that a global claim covers stays as R-REPO-023 has it, a missing resource, before the rules.
- **The search guard** (`KeepsAway`, R-REPO-023, R-NUGET-016) withholds a forwarded search term that a `section` or `package` rule
  with `block` matches, as it withheld one an exclude pattern matched, and, in mode `onlyAllowed`, every term that no `allow` rule's
  pattern or name covers. The catalogue asks only the first half (`Protects`, R-CUR-008), and with it a namespace a block covers whole
  ([Q-CUR-278](#q-cur-278--a-namespace-a-block-covers-whole-is-kept-from-the-upstream-in-search-and-listing)): it is where a person finds
  what no rule allows yet (R-CUR-009). Its lookup by exact name is guarded the same way and, for a reader in mode `onlyAllowed`, hides what
  the search hides ([Q-CUR-280](#q-cur-280--a-lookup-is-guarded-and-hides-from-a-reader-what-the-search-hides)). An exclude pattern of the
  addressed virtual repository keeps its name and its stem from every member's upstream, as one of a nested repository does. An include list
  keeps no word: it says what is delivered.
- **The search guard holds for every query of a client** ([Q-CUR-1350](#q-cur-1350--a-query-names-no-package-the-remote-keeps-from-its-upstream-and-a-search-text-is-read-word-by-word)): a query about one
  package (a version range, a branch, a page of tags) is not sent where the rules do not deliver the package or, on a remote addressed
  directly, a global claim covers it; a free text is read word by word, and one word kept away keeps the whole text here. Both are
  answered from what the remote holds; Go refuses with the reason. A stored document whose upstream request names a package in its query,
  Ansible's role lookup, is held to the same guard (Q-ANS-1360, Q-ANS-30180). Background work and the catalogue ask for themselves.
- **One exact name is judged for itself** ([Q-CUR-2660](#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)):
  a package a request names, a hit of a search and a name of a merged index are kept from a member only where a rule, a claim, a pin rule
  or a pattern keeps that very name from it. The stem of a protected prefix (`acme` of `acme-*`) protects a typed word alone. Through a
  virtual repository its own include and exclude patterns, and those of every virtual repository on the member's chain, decide such a name
  as well, in the member's names (R-REPO-005): a list names nothing the same repository refuses
  ([Q-CUR-18710](#q-cur-18710--a-virtual-repositorys-own-patterns-decide-its-lists-and-its-search-words)).
- **The mirror's scope** is `remote.mirror.include` (R-CUR-017), no longer the include patterns.

Acceptance criteria:

- Integration (area `repository`, about 1 s): a `PATCH` of `{"excludePatterns": ["@acme/*"]}` on a remote answers 422 with
  the reason `not_for_kind` at `/excludePatterns`; on a local repository it is stored.
- Integration (area `npm`, inside the case of R-CUR-003): a remote with `section @acme/* block` refuses `npm view @acme/util` with the
  refusal of R-CUR-004 and the counting stub records no request; after an examination download of `@acme/util@1.0.0`
  (R-CUR-014) `GET /api/v1/packages?repository=…` lists it with `available: false` and the reason `blocked`.
- Unit (`internal/formathost`, milliseconds): a client's query about a package that is blocked, not allowed or claimed is not sent; a
  member's query about a claimed name, a background one and one about a delivered package are.

### R-CUR-003 · Where the rules decide: before a fill, at the serve point, in documents
Priority: **P1** · Covers: SEC-007

The rule's refusal is a **delivery gate**, in the shape of the signature gate's (R-SIG-061 to R-SIG-074): the item stays stored and
scanned and visible, the data path refuses it with a reason, and a named person changes the answer with a recorded act (Q-CUR-6). It is
asked at three places, always with the decision of R-CUR-001 on the repository's rules as the replica's snapshot holds them:

1. **Before a fill (the miss).** On a client's request for a path that is not stored, the remote request path
   ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025) asks the rules after the cache lookup and before the offline,
   circuit, negative-cache and populate steps (step 5a): a package document, a version list or tag list of a package that is not
   delivered, and an artifact of a version that is not delivered, answer the refusal of R-CUR-004 without any upstream request,
   whatever the upstream's state. A pass-through query (a search) is not refused; its results are filtered (point 3).
2. **At the serve point.** A stored item is decided in the one decision of the serve points (R-SIG-069) as its fourth check, from the
   name and version the item lookup brings (the item's version row; a file of no version as its format's page says, an OCI blob by R-OCI-038), in this order:
   `malware_found`, `vulnerability_blocked`, **`not_allowed_in_repository`**, `signature_not_verified`, `malware_not_checked`,
   `vulnerability_data_missing` (Q-CUR-7). The refusal never waits: a pending scan of a version the rules do not deliver is not waited
   for. `/files/`, the cache view, a remote's refill of a lost item and every tier of a virtual repository pass this point. An answer made
   of a stored file's digest, its checksum file, asks the rules for the file as well ([Q-CUR-440](#q-cur-440--the-digest-of-a-stored-file-is-told-only-where-the-rules-deliver-the-file)).
3. **In documents.** A document that lists versions lists only the delivered ones, after the format's rewrite of a remote document and
   the merge of a virtual one, with the endpoint's exposure view (R-EP-018; no grant hides a version, [authorization.md](authorization.md) Q-AUTHZ-255): npm's package
   and single-version documents and dist-tags (with `latest` moved as R-NPM-048 moves it), NuGet's version list, registrations and search,
   an OCI tags list and the catalog's names, Ansible Galaxy's collection document, version list and search; each format's page says how
   (R-NPM-049, R-NUGET-035, R-OCI-038, R-ANS-047). A Debian and an RPM remote pass their upstream's metadata through unchanged and refuse the
   files; the filtered view of either is a virtual repository over it, whose merge drops the rows its member's rules refuse, and a change of
   the rules starts that merge ([formats/debian.md](formats/debian.md) R-DEB-036, Q-CUR-9; [formats/rpm.md](formats/rpm.md) R-RPM-019, R-RPM-021).
   A merge that fails leaves the last list in place until one succeeds; the files are refused all the same (point 2).

- A remote whose mode is `allExceptBlocked` and that has no rule pays nothing: the snapshot holds no rule set, and no document is
  filtered or keyed differently (R-ARCH-027).
- A filtered document is a rendition of its own: its key and validator carry the revision of the repository's rule set
  (`repositories.delivery_rules_revision`, R-CUR-006), so a change of the rules is never answered with a document rendered under the old ones.
- The kit of the format contract holds every format with a remote class to it (check 23, R-CUR-022): with a rule that refuses one version
  of a fixture package, no document of the format lists that version, the version's file answers the refusal with `Cache-Control:
  no-store`, and a package whose every version is refused answers the refusal at its document and its file; in mode `onlyAllowed` with
  one version allowed the documents list that version alone and its file is served, while the other version's file and every document of
  a package without a rule answer the refusal; and no request the rules refuse asks the upstream anything (a document, a file, an
  exchange or a query). A request that carries the package's name in a query (the fixture's `Queries`; `Named` lists the stored documents asked for so) sends none where the rules
  deliver nothing of the package, whatever it answers; a format that builds queries names those requests or the reason there are none.

Acceptance criteria:

- Unit (kit check 23, `internal/formats/formattest`, milliseconds per format): the statements above for every format with the class
  remote, against a host whose rule set refuses `2.0.0` of the fixture's package, refuses the package whole, allows `1.0.0` alone in mode
  `onlyAllowed`, or names no rule in that mode; the in-memory upstream records every request it answers, and a refused request finds it
  empty.
- Integration, step 5a of a running installation (area `npm`, `TestR_CUR_003_…`, about 1 s, the counting stub upstream and its corpus):
  mode `onlyAllowed` with one version allowed; the package document lists that version only; the allowed version's file is fetched and
  served; the other version's file answers `403 not_allowed_in_repository` and the stub records no request for it; a package without a
  rule answers the refusal at its document and the stub records no request. What another format adds is held by kit check 23 and the
  format's own unit tests; the Debian remote under its virtual repository keeps its case (area `debvirtual`): the remote's `InRelease`
  is the stub's byte for byte, the refused `.deb` answers 403, and the virtual repository's `Packages` lacks its row.
- Unit (`internal/signatures/gate`, milliseconds, fakes of the four checks): an infected item that the rules refuse answers
  `malware_found`; an item that the rules refuse with a pending malware scan answers `not_allowed_in_repository` at once.

### R-CUR-004 · The refusal a client gets
Priority: **P1** · Covers: SEC-007, SEC-032

- **Its kind.** An error of the kind `Forbidden` with the code `not_allowed_in_repository` (registered in `internal/errs/codes.go`), and
  `Cache-Control: no-store`. Each format's `WriteError` renders it in its client's shape, as it renders the malware gate's codes
  ([malware-scanning.md](malware-scanning.md) R-MAL-016):

  | Format | Answer | What the client shows |
  |---|---|---|
  | npm | `403`, `{"error": <text>, "message": <text>, "code": "not_allowed_in_repository"}` | `npm error 403 … - <text>` |
  | NuGet | `403`, one line `not_allowed_in_repository: <text>`, the text in `X-NuGet-Warning` | `dotnet restore` prints the warning and fails the package |
  | OCI | `403`, `{"errors": [{"code": "DENIED", "message": <text>, "detail": null}]}` | Docker 29: `Error response from daemon: error from registry: <text>` (the message, not the code; [Q-CUR-161](#q-cur-161--each-formats-end-to-end-case-is-the-remotes-own-refusal-an-allow-and-a-download-ahead-what-the-clients-print-is-measured)) |
  | Debian | `403` problem | apt prints the status line only: the protocol carries no reason (Q-CUR-9) |
  | Ansible Galaxy | `403`, `{"errors": [{"status": "403", "code": "not_allowed_in_repository", "title": …, "detail": <text>}]}` | `ansible-galaxy` prints the detail |
  | `/files/` | `403` problem with `code` | — |

- **The text** names the package, the version (or "any version"), the repository, the reason and where to ask: "`<name>` `<version>`
  is not allowed in `<project>/<repo>`: blocked by a rule of the repository.", "… this repository delivers only what is allowed." or,
  for a version outside the range of its package's allow, "… outside the versions a rule of the repository allows." (R-CUR-026),
  followed by "Ask for it at `<web interface>/ui/projects/<project>/repositories/<repo>/upstream?name=<name>`.", the page on the
  web interface's origin, `server.base_url` on a further endpoint
  ([Q-CUR-285](#q-cur-285--the-refusal-names-the-page-to-ask-on-at-the-web-interfaces-origin)). It names no rule's note and
  no other repository. For a format without package names (R-CUR-001) the text names the path in place of the name and version and has
  no "Ask for it" sentence, since no request can be made: "`nightly/tool.tar.gz` is not allowed in `it/files`: this repository delivers
  only what is allowed." (`Text` of [refusal.go](../../internal/remotecuration/rules/refusal.go)).
- **Existence.** The refusal is asked after the decision point (R-AUTHZ-015) and before any upstream request, so a caller who may not
  read the repository keeps its `404` or `401`, and a reader learns only what the rules say, never whether the upstream has the name. A
  hidden existence (`hideExistence`, R-AUTHZ-017) does not change it: the reader may read the repository.
- **A virtual repository** treats the refusal as "not found" of that member: [repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-019 step 7 lists `403 not_allowed_in_repository` beside `404`, `403 forbidden` and `403 populate_not_permitted`, and the walk goes
  on to the next member. The member's rules answer before its cache is read, so the refusal does not tell whether the file is stored, and
  the resolution explanation says `not-allowed` ([Q-REPO-2271](repositories-and-proxy.md#q-repo-2271--a-remote-members-delivery-rules-answer-before-its-cache-is-read)). When nothing serves the request, the answer is the first transient failure as before, else the first member's
  rule refusal (its text names that member), else `404`: "not found" would hide the act that changes the answer (Q-CUR-8). A rule of the
  virtual repository's own does not exist; its patterns stay R-REPO-005's.
- **A Bastion** forwards a miss to the main installation's route (R-BAS-013), which decides as above; what a Bastion holds of a version
  that a narrowing of the rules refuses is dropped by the `content` entry of `repository.narrowed` (R-CUR-021, R-BAS-015). It relays the
  refusal unchanged and keeps no copy of it, because the refusal says `Cache-Control: no-store` (R-BAS-020,
  [Q-CUR-44](#q-cur-44--a-bastion-keeps-no-refusal-of-the-rules-an-allow-reaches-its-clients-at-once)): an allow reaches a Bastion's
  clients at once.
- **Audit:** `remote.delivery.refused` (R-CUR-019), asynchronous, at most once a minute per repository, package, version and client
  address on each replica, as `vulnerability.download_blocked` is throttled; details: the path, the package, the version, the reason
  (`blocked`, `not_allowed` or `outside_range`), the kind (`document` or `artifact`); `package` and `version` are `null` for a format
  without package names.
- **Metric:** `quader_remote_delivery_refusals_total{repo,reason,kind}`.
- **Record:** every refusal on a client's request also counts in the request list's entry of its subject (R-CUR-015): one row per
  repository, package and version, with the first and last time and the count, summed on each replica and written at most every 5 s per
  subject ([Q-CUR-40](#q-cur-40--a-refusals-count-is-summed-on-the-replica-and-written-every-five-seconds)), so the list reads no audit log;
  beyond `proxy.delivery.max_client_entries` entries without an asker the oldest last refusal goes. A refusal of a path (a format without
  package names) counts in no entry: the list holds packages ([record.go](../../internal/remotecuration/rules/store/record.go)).
- A download ahead is never refused by the rules (R-CUR-014); a pass of the mirror fetches only what the rules deliver (R-CUR-017).

Acceptance criteria:

- Unit (kit check 23): every format renders `403` with `Cache-Control: no-store` for the code, and the body's code in its shape.
- Integration (area `npm`, `TestR_CUR_004_…`, about 2 s): a virtual repository over a remote that refuses `left-pad` and a second remote
  that delivers it serves the second's tarball; with only the first, the answer is the first's `403` and its text names the first;
  `npm install` through it prints the text (unit of the npm error writer).
- Integration (same case): two refusals within a minute write one `remote.delivery.refused` and count 2 in the request list's entry.

### R-CUR-005 · Who may do what
Priority: **P1** · Covers: SEC-035

| Act | Least | On a repository of the project `upstream` |
|---|---|---|
| Read the catalogue (search, levels, a package and its versions) | a signed-in caller with `read` on the repository, of the names they may read ([Q-CUR-343](#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)); in mode `onlyAllowed` a reader without `manage` sees what is delivered, and a lookup of what is not names it without its versions (R-CUR-009) | a signed-in caller who may read it |
| Read the rules with their notes | `manage` on the repository, `repositories:read-config`, or the system role `admin` | `repositories:read-config` |
| Ask which rule decides a name and version (`delivery-rules/check`) | `read` | `read` |
| Add, change or remove a rule | `manage` on the repository (the roles Maintainer and Owner, R-AUTHZ-026), or the system role `admin`; the first section rules of a new remote come with its create, for which the right to create it is enough (`remote.delivery.allowSections`, R-REPO-062) | `admin` only: such a repository has no members (R-REPO-066) |
| Set the mode and the repository's switches of R-CUR-020 (`remote.delivery`, `remote.syncs`) | configuration: `repositories:write-config` or the project's Owner (R-AUTHZ-006) | `repositories:write-config` |
| Download one version the rules deliver | the person's populate right: `read` plus the action of `cacheFillAction` (R-AUTHZ-008), asked without the session-cookie refusal (R-CUR-010) | the same |
| Download one version the rules do not deliver (examination), every version of a package, a sub-section | `manage`, or `admin` | `admin` |
| Set up, edit, pause, resume, run or remove a sync (R-CUR-027) | `manage`, or `admin` | `admin` |
| See the queue and the syncs | `read`, of the names they may read (below) | the same |
| Retry a row | `manage`, or `admin`; the person who started it, or for a row a probe or a client caused anyone, while they may download that version (a delivered one, with the populate right): the right a start of the row asks, decided at the retry | the same |
| Cancel a row | the person who started it, `manage`, or `admin`; a row a probe or a client caused: who may download that version | the same |
| Ask for an allow (a request) | a signed-in caller with `read` of the artifact asked for who may not set rules ([Q-CUR-36950](#q-cur-36950--an-ask-needs-read-of-the-artifact-it-asks-for)) | the same |
| See the requests | `manage` or `admin` see all; a person sees the entries they asked in | the same |
| Allow or decline a request; discard what was examined | as adding a rule | `admin` |

- Every operation that the table gives to "`manage`, or `admin`" is declared `authenticated: true` in the API document and decided in the
  handler, as the mirror's run is (`internal/api/v1/mirror_api.go`, Q-API-199): a declaration of one form cannot say "an action or a role".
- **Which rows, bulks and syncs a caller is shown** ([Q-CUR-343](#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)):
  what is not shown is answered as what does not exist, in a list, its counts, by its ID and by every act on it.

  | Entry | Shown to |
  |---|---|
  | a row of a package or a file, a bulk or a sync of a package | who may read its name, whoever started it and whoever manages the repository |
  | a read of the index (R-DEB-036), which names a level | every reader of the queue |
  | a bulk or a sync of a sub-section | who reads the whole repository, who holds `manage`, who started it |
  | any of them, of a request's examination | the deciders alone (Q-CUR-283), then as above |

  An unlisted generic remote answers its queue's and its catalogue's lists `404` to who reads it only by its level
  ([formats/generic.md](formats/generic.md) R-GENERIC-018). The repository's page shows that reader neither tab.
- **Rules that cannot be read decide nothing.** While the replica cannot read the repository's rules, the operations of the queue, the
  catalogue and the requests answer `503 unavailable`, and a sync's step waits for the next one
  ([Q-CUR-110](#q-cur-110--the-ports-of-the-domain-package-speak-in-a-repositorys-id-and-the-decider-reads-no-database)).
- **Allowing is not releasing.** A gate's release (the malware gate's, R-MAL-021; the signature gate's, R-SIG-070) and a triage block
  (R-VULN-013) stay the acts of the holders of `vulnerabilities:triage`, which no project role grants. A Maintainer allows a package;
  whether a gate still refuses it is not the Maintainer's to lift, and the screens say which of the two holds a version back (R-CUR-014,
  Q-CUR-11).

Acceptance criteria:

- Integration (area `repository`, `TestR_CUR_005_…`, about 2 s): every row of the table for the roles Reader, Developer, Maintainer and
  Owner of `web`, an administrator, a `repository-admin` (no rule write, mode write) and an anonymous caller (401 at every operation),
  on `web/npm-remote` and on `upstream/npmjs`.
- Integration (area `repository`, `TestR_CUR_005_APartialReadersQueueHoldsItsNamesAlone`, about 3 s, thirteen seeded rows, no upstream): of
  three queued names a token that reads one gets that one's rows over two pages with counts of its own, by ID and beside the catalogue; a
  retry of every failed row by a manager whose token reads one name leaves the others failed.
- Unit (`internal/api/v1`, milliseconds, the decision point over a queue in memory): `TestR_CUR_005_TheQueueShowsOnlyTheNamesTheCallerReads`
  (every operation of the queue and the syncs, per caller), `TestR_CUR_005_ADownloadIsNotStartedOnRulesNobodyRead` (`503`, no row),
  `TestR_CUR_005_AReadOfTheIndexShowsToEveryReader`, `TestR_CUR_005_AnAskNeedsReadOfTheArtifactAskedFor` (an auditor and a token of another
  name: `404`, no transaction).

### R-CUR-006 · The rules' storage, limits, propagation and API
Priority: **P1** · Covers: SEC-037

```sql
CREATE TABLE remote_delivery_rules (
  id          uuid        PRIMARY KEY,                                  -- UUIDv7
  repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  kind        text        NOT NULL CHECK (kind IN ('section', 'package', 'version')),
  pattern     text        NULL CHECK (char_length(pattern) BETWEEN 1 AND 1024),
  name        text        NULL CHECK (char_length(name) BETWEEN 1 AND 1024),
  version     text        NULL CHECK (char_length(version) BETWEEN 1 AND 256),
  effect      text        NOT NULL CHECK (effect IN ('allow', 'block')),
  note        text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 1000),
  request_id  uuid        NULL REFERENCES remote_delivery_requests (id) ON DELETE SET NULL,
  created_by  uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  -- The range of versions of a package's allow (R-CUR-026, migration 00131): NULL is no bound on that side, a bound in the format's
  -- canonical form; to_inclusive is true without an upper bound.
  from_version text       NULL CHECK (char_length(from_version) BETWEEN 1 AND 256),
  to_version   text       NULL CHECK (char_length(to_version) BETWEEN 1 AND 256),
  to_inclusive boolean    NOT NULL DEFAULT true,
  CHECK ((kind = 'section' AND pattern IS NOT NULL AND name IS NULL AND version IS NULL)
      OR (kind = 'package' AND pattern IS NULL AND name IS NOT NULL AND version IS NULL)
      OR (kind = 'version' AND pattern IS NULL AND name IS NOT NULL AND version IS NOT NULL)),
  CHECK (((from_version IS NULL AND to_version IS NULL) OR (kind = 'package' AND effect = 'allow')) AND (to_version IS NOT NULL OR to_inclusive))
);
CREATE UNIQUE INDEX remote_delivery_rules_subject
  ON remote_delivery_rules (repo_id, kind, coalesce(pattern, ''), coalesce(name, ''), coalesce(version, ''));
CREATE INDEX remote_delivery_rules_name ON remote_delivery_rules (repo_id, name) WHERE name IS NOT NULL;
-- The revision of a repository's rule set: raised by every write in the writing transaction, and by a restore (a client-held
-- revision, R-BAK-022, R-CUR-021).
ALTER TABLE repositories ADD COLUMN delivery_rules_revision bigint NOT NULL DEFAULT 0;
```

The migration of every table of this page is
[00114_remote_curation.sql](../../internal/meta/postgres/migrations/00114_remote_curation.sql) (built), with the columns
[00115_remote_examination_files.sql](../../internal/meta/postgres/migrations/00115_remote_examination_files.sql) adds (Q-CUR-140, Q-CUR-141,
R-CUR-015) and the range of
[00131_remote_delivery_rule_range.sql](../../internal/meta/postgres/migrations/00131_remote_delivery_rule_range.sql) (R-CUR-026); beside the statements of this page
it bounds every counter at zero from below and every bulk's bounds at one.

- **One rule per subject.** A write of a subject that has a rule replaces its effect and note; the subject is the identity.
- **A create's rules.** The sections a remote is created with (`remote.delivery.allowSections` or its preset's, R-REPO-062) are written in the
  create's transaction by the same store, each as a rule written alone: canonical form, limits, event. A refused one leaves no repository.
- **Canonical forms.** A name is stored by the format's name rule (`catalog.Names.Normalize`); a pattern folded by it; a version by the
  format's canonical form, which the format declares as `catalog.VersionCanon` (new, beside its `catalog.Names`; R-CUR-007): npm and
  Ansible Galaxy the SemVer text as given, NuGet the identity of its versions, the URL form of R-NUGET-003 (normalized, lowercased,
  without build metadata, so `1.0.0-Beta` and `1.0.0-beta` are one, Q-CUR-3), pub its canonical form, `0.0.1` for `0.0.01`
  ([formats/pub.md](formats/pub.md) Q-PUB-2380), Debian the version as the index row has it, OCI the tag as given. A
  name the rule refuses answers `422 invalid_name` (registered with the rules' package, `internal/errs/codes.go`), a version the format
  cannot read `422 invalid_version`, a pattern the matcher refuses `422 invalid_pattern`, a range as R-CUR-026 says; the decision folds what it is
  asked with the same functions, so `NuGet 1.0` and a rule on `1.0.0` meet. A name with two spellings in the repository (an official image
  of a Docker Hub remote, `busybox` and `library/busybox`) is stored and decided under its canonical one, and a section or the mirror's
  scope matches either ([formats/oci.md](formats/oci.md) Q-OCI-279).
- **Limits:** at most `proxy.delivery.max_rules` (50,000 by default,
  [Q-CUR-207](#q-cur-207--max_rules-50000-a-packages-version-rules-a-sorted-slice-the-store-compiles-only-what-can-decide-the-subject))
  rules per repository, of which at most 100 sections (the bound of a pattern list, R-REPO-005); beyond it `422 too_many_rules`.
- **Propagation.** Every write records a change of the area `repo_config` in its transaction (R-ARCH-018), as a write of a virtual
  repository's member rows does. Its payload names the configuration version, read under the row's lock, which a rule's write leaves:
  the remote's client, upstream tokens and search copies stay, and no download that is building a client is refused
  ([formats/nuget.md](formats/nuget.md) Q-NUGET-94). The snapshot is read again at each application, whatever the version says. Every
  replica's snapshot of the repository then holds its compiled rule set: a map of names to the
  package rule and the version rules (a sorted slice per package), and the section patterns compiled by the matcher. A replica decides
  on its snapshot until it is rebuilt (H-132, [../security/repository-model.md](../security/repository-model.md)). Memory, measured
  once on 2026-11-25 with names of 30 characters (not a test): about 130 bytes a package rule (99 of the set, 31 of the name) and
  185 a version rule of a package of its own (131 and 54), 50 a version rule of a package with a hundred; 6.5 MB per repository at the
  limit of package rules, at most 9.5 MB, twice that while a snapshot is rebuilt; compiled in 7 ms. A snapshot that starts reads every
  rule of every repository (`DeliveryRulesAll`).
- **Journal.** A write that narrows what the repository delivers (a `block` added, an `allow` removed or turned into a `block`, a range
  set on a package's allow, the mode set to `onlyAllowed`) records `repository.narrowed` beside its own event, with the part `rules`
  (`{"blocksAdded": [<subject>], "allowsRemoved": [<subject>], "rangesNarrowed": [{"name", "fromVersion", "toVersion", "toInclusive"}]}`)
  or `deliveryMode` (`"onlyAllowed"`), so a restore keeps it narrowed
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-061; replay: the blocks are added, the allows removed, the mode set, the
  narrower of two ranges kept ([Q-CUR-225](#q-cur-225--a-narrowed-range-is-journaled-and-the-replay-keeps-the-narrower)); a rule set that would exceed the limit disables the repository).
- **The API** (tag `remote-curation`, below `/api/v1/projects/{projectKey}/repositories/{repoKey}`; R-CUR-005 for who):

  | Method and path | What | Answers |
  |---|---|---|
  | `GET delivery-rules?kind=&effect=&q=&cursor=` | the rules, newest first, `q` a substring of the subject | `200`, cursor paging (R-API-010) |
  | `POST delivery-rules` | `{"kind", "pattern" \| "name" [, "version"], "effect", "note"}`, a package's allow with `fromVersion`, `toVersion`, `toInclusive` (R-CUR-026); creates or replaces the subject's rule, its range with it | `201` (created), `200` (replaced) with the rule and `"revision"`; `422` as above; `422 not_applicable` for a local or virtual repository |
  | `DELETE delivery-rules/{ruleId}` | removes the rule | `204` |
  | `POST delivery-rules/check` | `{"name" [, "version"]}`: the decision of R-CUR-001 and the rule that made it (`"decidedBy": {"kind", "subject", "effect" [, "range"]} \| {"mode"}`) | `200` |
  | `POST delivery-rules/switch` | a package's or a version's switch: writes or removes the subject's rule by what it inherits (R-CUR-024) | `200` |
  | `GET delivery-rules/summary` | the counts of the rules and the stored packages the mode decides (R-CUR-025) | `200` |
  | `POST delivery-rules/allow-stored` | one allowing package rule for each of those packages (R-CUR-025) | `200` |

  The rule's representation: `{"id", "kind", "subject", "pattern"?, "name"?, "version"?, "effect", "range"?: {"fromVersion", "toVersion",
  "toInclusive"}, "note", "requestId", "createdBy": {"id", "name"}, "createdAt"}`. Writes take `Idempotency-Key` (R-API-014).

Acceptance criteria:

- Integration (area `repository`, `TestR_CUR_006_…`, about 2 s): create, replace and remove a rule; `422` for a name npm refuses, a range,
  a 101st section; the rule takes effect on a second replica of the test stack within the snapshot's bound; a write that adds a block
  records `repository.narrowed` with the part `rules`; a restore's replay of that entry (the replay unit of R-REPO-061) adds the block to a
  rule set restored without it. The change that a write, a removal, a switch and "allow what is stored" announce names the
  configuration version, which none of them moves.

### R-CUR-007 · The upstream catalogue: a port of the format contract
Priority: **P1** · Covers: ART-044

- **The declaration.** Every format with the class remote declares its catalogue in its descriptor, as it declares its probes
  (R-REPO-065): `formats.Descriptor.Catalogue`, the calls its remote adapter answers and, for each it does not, one sentence why
  (`NoSearch`, `NoLevels`). `formats.Register` refuses a format with the class remote that does not declare the lookup by exact name (the
  floor), that declares a call and a reason for it or neither, or that has no version canon; and, from the catalogue's package on, one
  whose remote adapter does not implement `formats.Catalogue` (Q-CUR-109). The contract version rises to 11 and every format moves in the
  same change (R-ARCH-010, Q-CUR-12).
- **A format without package names** (`PackageNames` false, the generic format) declares no catalogue and no version canon, and
  `Register` refuses one that declares either or whose remote adapter implements `formats.Catalogue`: a lookup by exact name has nothing
  to look up. Its remote's tab **Upstream** holds the delivery mode and the path rules
  alone. Contract version 23 (ADR-410, Q-REPO-545); built in `checkCatalogue` of [catalogue.go](../../internal/formats/catalogue.go)
  (`TestR_CUR_007_ARemoteFormatWithoutPackageNamesDeclaresNoCatalogue`), and kit check 22 may be skipped for such a format.
- **The capabilities** (`discover.CatalogueCaps`, read per repository because one format's upstreams differ: npm's public registry has a
  replication host, NuGet a search resource or none, OCI a registry with or without its operator's API):

  | Capability | Meaning |
  |---|---|
  | `search: upstream` | the upstream answers a text query (npm `-/v1/search`, NuGet's search resource or a v2 feed's `Search()`, the Galaxy's keyword search, a preset's registry API); `searchWindow` is the deepest hit it reaches, which the tab says of a list it cut, with the total or, where the upstream counts none, alone ([Q-UI-2429](api-and-ui.md#q-ui-2429--a-search-cut-by-an-upstream-that-counts-no-hits-says-how-far-it-reaches)), `searchHint` the code of what a person can type and find |
  | `search: index` | Quader answers a text query over an index it holds of the upstream (Debian's `Packages` and `Translation-en` of the suites read) |
  | `search: none` | no text search; `searchHint` the code of why and of what to enter instead |
  | `levels: [<kind>…]` | the levels above a package, outermost first (`scope`; `namespace`; `suite`, `component`, `architecture`), each listable; empty with `levelsReason` |
  | `lookup` | a package by its exact name; every format has it (the floor) |
  | `versions` | the versions of a package with what the upstream tells of each without a download: `published`, `size` (`sizes: known \| perVersion \| unknown`), flags (`deprecated`, `yanked`, `unlisted`, `prerelease`), platforms, a digest |
  | `guide` | the code of the guide "How to find a package's name": where the provider's site shows a name and the shapes the lookup takes (R-CUR-029) |
  | `sites` | the searches of the provider's own site, only with `search: none` and only for a well-known upstream (R-CUR-029) |

- **The order of a package's versions** is the format's, newest first, for every upstream of the format, whatever order the upstream's
  API answers in ([Q-CUR-180](#q-cur-180--docker-hubs-and-quays-tags-are-listed-in-the-tag-order)): an image's tags by the tag order, the
  tags that are no version below them, newest first by the upstream's time where it tells one; Docker Hub's and Quay's APIs are read whole
  up to five pages of 100 tags to sort them, and an image with more is listed from the distribution tags list. A bulk takes the versions
  in this order, so the newest run first. An OCI attachment tag is no version and is offered by no upstream
  ([signatures.md](signatures.md) R-SIG-024).

- **A pre-release** carries the flag `prerelease` by the format's one rule, the rule the mirror reads too
  ([Q-ARCH-1508](architecture.md#q-arch-1508--both-engines-and-a-passs-bounds-read-one-rule-of-a-pre-release)): the engine adds it to
  every version its view adapter's `Prerelease` calls one
  ([Q-API-433](api-and-ui.md#q-api-433--a-format-says-which-of-its-versions-is-a-pre-release-where-it-says-its-order),
  [Q-ARCH-1426](architecture.md#q-arch-1426--the-catalogues-engine-flags-a-pre-release-by-the-formats-view-adapter)), whichever
  catalogue answered, and keeps a catalogue's own flag only for a format that declares `catalog.Facts.PrereleaseFlag` (Open VSX's
  `preRelease`, [Q-ARCH-1507](architecture.md#q-arch-1507--a-format-declares-a-pre-release-of-its-data-once-and-every-place-reads-the-stored-flag));
  it drops any other. The badge **Pre-release** of the tab Upstream, a download's `includePrereleases` (R-CUR-010), an exposure rule
  and a mirror say the same of one version; a format without pre-releases shows none.

- **The interface** (`formats.Catalogue` in `internal/formats/catalogue.go`; the remote adapter implements it, `formats.CapabilitiesOf`
  finds it as `RemoteCaps.Catalogue`). Its browsing calls and every type below are the leaf's, `internal/mirror/discover`
  ([catalogue.go](../../internal/mirror/discover/catalogue.go)), which the mirror's lister speaks, for the reason the lister is there
  (ADR-152, Q-CUR-109): the catalogue's engine and a bulk's expansion are domain packages and call a format's catalogue without importing
  the contract. A request of the catalogue goes through the same lent `discover.Upstream` with the egress rules, the credential policy and
  the bounded reader:

  ```go
  // package discover. Catalogue is the part of a format's upstream catalogue that browses (R-CUR-007). Every call reads through u,
  // which stores nothing in the repository's cache (R-CUR-008); a call may use a stored document of the repository that u hands it.
  type Catalogue interface {
      CatalogueCaps(ctx context.Context, u Upstream) (CatalogueCaps, error)
      // Search answers one page of a text query; a repository whose caps say search: none answers ErrNotOffered.
      Search(ctx context.Context, u Upstream, q SearchQuery) (SearchPage, error)
      // Children lists one page of a level: the levels below it and the packages directly in it.
      Children(ctx context.Context, u Upstream, rq LevelRequest) (LevelPage, error)
      // Package looks a package up by its exact name and answers one page of its versions, newest first by the format's order.
      Package(ctx context.Context, u Upstream, name string, rq VersionsRequest) (PackageInfo, error)
  }

  // package formats. The contract adds the call that names a format's probe, a type of the contract.
  type Catalogue interface {
      discover.Catalogue
      // VersionProbe names what a download of one version starts from: the probe the queue's run hands to ProbeContent (R-CUR-011).
      // It may read and store the version's documents through u, which in a run is the worker's (R-CUR-011), never the catalogue's.
      VersionProbe(ctx context.Context, u discover.Upstream, name, version string) (Probe, bool, error)
  }

  // package formats. What a format with the class remote declares (Descriptor.Catalogue): the lookup is the floor; search and levels
  // each the call or a one-sentence reason, never both.
  type CatalogueDeclaration struct {
      Lookup   bool
      Search   bool
      NoSearch string
      Levels   []string // the kinds of the levels above a package, outermost first
      NoLevels string
  }

  // package discover, the types the calls speak.
  type SearchKind string // SearchUpstream "upstream", SearchIndex "index", SearchNone "none"
  var ErrNotOffered error // a call the repository's upstream does not answer; the API answers 400 catalogue_not_offered; a format without a catalogue 422 not_applicable (Q-ARCH-1530)

  type CatalogueCaps struct {
      Search       SearchKind // "upstream", "index", "none"
      SearchWindow int        // deepest hit the upstream's search reaches; 0 when it says nothing
      SearchHint   SearchHint // the code of the sentence under the search field (Q-CUR-166); the screen writes it
      Levels       []string   // outermost first
      LevelsReason string
      Sizes        string     // "known", "perVersion", "unknown"
      Hosts        []string   // the hosts besides the upstream's that the calls reach, from the preset (R-CUR-008)
      Guide        NameGuide  // the code of the guide under the lookup (R-CUR-029); the screen writes it
      Sites        []SiteSearch // the site's searches where the protocol offers none (R-CUR-029)
  }
  type SiteSearch struct {
      Kind  SiteKind // "packages", "providers", "modules"
      URL   string   // https, without a user or a fragment
      Query string   // the parameter that carries the field's text; "" for none
  }

  type SearchQuery struct {
      Text      string     // 1 to 128 characters after trimming
      NamesOnly bool       // Debian: apt-cache --names-only
      Level     LevelRef   // restrict to a level where the upstream can
      Cursor    Cursor
      Limit     int        // at most 50
  }
  type Hit struct {
      Name, Description, Latest string
      Updated                   time.Time
      Flags                     []string // deprecated, unlisted, official, verified, unsigned-index (Debian)
  }
  type SearchPage struct {
      Hits      []Hit
      Total     int  // -1 when the upstream does not say
      Cursor    Cursor
      Done      bool
      Truncated bool   // the upstream's window ends before its total
      Note      string // why, one sentence
  }
  type LevelRef struct{ Path []string } // e.g. ["trixie", "main", "amd64"]; empty: the root
  type LevelRequest struct {
      Level  LevelRef
      Cursor Cursor
      Limit  int // at most 200
  }
  type LevelPage struct {
      Levels   []string // names of the levels below
      Packages []Hit
      Total    int
      Cursor   Cursor
      Done     bool
      Unknown  *UnknownLevel // the upstream does not have the level (Q-CUR-165); nil where it lists something or cannot tell
  }
  type UnknownLevel struct {
      Rule       NameRule // the naming rule the name breaks ("lowercaseDigits", "lowercaseDigitsUnderscore"); "" when it keeps it
      Forbidden  string   // the name's characters the rule does not allow
      Suggestion string   // the name made to keep the rule, asked once and found; "" for none
  }
  type VersionsRequest struct {
      Cursor Cursor
      Limit  int    // at most 100
      Filter string // a substring of the version, applied by Quader; npm also finds a version by a tag's name (Q-CUR-182)
  }
  type VersionFacts struct {
      Version   string // canonical (R-CUR-006)
      Published time.Time
      Size      int64 // 0 unknown
      Flags     []string // deprecated, yanked, unlisted, prerelease, vulnerable, cloud (an Ollama cloud model, formats/ollama.md Q-OLL-66)
      Platforms []string
      Digest    string
      // Of an Ollama model (formats/ollama.md Q-OLL-72, Q-OLL-73): a rounded size apart from Size, the builds the version holds, whose
      // sizes Size sums, a model's facts as the upstream's page says them, and why Quader takes no such version.
      SizeApprox    int64
      Builds        []Build // Format, Size
      ContextWindow string
      Inputs        []string
      Refused       string
  }
  type PackageInfo struct {
      Found                   bool
      Name, Description       string
      Tags                    map[string]string // npm dist-tags, OCI none
      Versions                []VersionFacts
      Total                   int
      Cursor                  Cursor
      Done                    bool
      About                   About   // the newest version's facts the answers hold (R-CUR-028)
      Readme                  *Readme // a README the lookup read anyway (npm), handed to the README call
      Indexed                 bool    // answered from the indexes Quader read, as the upstream looks no name up (Q-CUR-287)
      IndexesRead             bool    // with Indexed: Quader holds an index of the upstream at all
      UnreadIndexes           [][]string // with Indexed and not Found: the levels the remote names whose index is not read, in its order (Q-CUR-301, Q-CUR-9860)
  }
  var ErrDocumentRefused error // a document the upstream refused with 401 or 403 (a gated model's refs, Q-CUR-294)

  // The reading of a lookup's text, which a format's catalogue implements (Q-CUR-286): called by the engine before the search guard
  // and before any request; a text of no shape is the format's shape error.
  type LookupReader interface {
      ReadLookup(base *url.URL, text string) (Typed, error)
  }
  type Typed struct{ Name, Version string } // the name the repository stores; the version the text names, "" for none
  type Copied struct {                      // the part every format shares: commands and site pages (typed.go)
      Commands []Command                    // Words, Valued flags, VersionFlag, Last
      Pages    []SitePage                   // Pattern over "<host><path>", Join of the named groups
  }
  ```

- **A first lookup finds what the upstream offers** (the owner, 2026-12-18, after "The upstream has no package named glm-5.4." on an
  Ollama remote: "Jedes mal wenn ich auf irgendeinen remote gehe und ihn das erste mal ausprobieren möchte, sagt er mir, er kann nicht
  finden wonach ich suche. Wieso bekommst du eine solche Suche nicht so umgesetzt, dass sie einfach funktioniert."). For every format:
  what a person types or pastes into the lookup on a remote no client has used yet finds the package wherever its upstream offers it,
  and where the protocol cannot answer, the answer says what Quader read and what can be done, never "no package named". A measurement
  of 156 lookups over 32 presets of 15 formats on that day found every failure in one of the six kinds below:

  ```mermaid
  flowchart LR
    T["text typed or pasted"] --> R["the format reads it<br/>(LookupReader, Q-CUR-286)"]
    R -- "no shape" --> V["validation_failed on /name<br/>the shapes it takes"]
    R -- "name, version" --> G{"search guard"}
    G --> P["format's Package<br/>(case, module, namespace, role)"]
    P -- found --> K["the package; the version<br/>asked filters (Q-CUR-288)"]
    P -- "not found" --> N["404 catalogue_not_found"]
    P -- "not in the indexes read" --> I["404 catalogue_not_indexed<br/>(Q-CUR-287)"]
    I -- "index names the next unread level,<br/>failedIndexes those passed over" --> F["the person's lookup reads that index,<br/>one from an address offers it:<br/>a queue row (Q-CUR-297, Q-CUR-301)"]
    F -- done --> P
    F -- "failed: the level is passed over<br/>and named beside the answer (Q-CUR-9860)" --> P
  ```

  | What failed | The rule | Decision |
  |---|---|---|
  | A copied install command, a provider page's address, a build file's line, `name@version` | the format reads the name it holds, and the version it names, before the guard and before any request | [Q-CUR-286](#q-cur-286--a-lookup-reads-what-a-person-copies-as-the-name-it-holds) |
  | The version in the text was dropped | the first page shows the versions it matches, as a filter typed in the field | [Q-CUR-288](#q-cur-288--the-version-a-lookups-text-names-filters-its-first-page) |
  | A name in another case (`React`, `Prometheus`, `qwen/qwen2.5-0.5b-instruct`) | the package of the case the ecosystem gives names in, and the upstream's own spelling | [Q-CUR-295](#q-cur-295--a-name-typed-in-another-case-finds-the-package-of-the-case-the-ecosystem-uses) |
  | Debian, RPM and apk said "no package named" for every package before a client read an index | `404 catalogue_not_indexed`, which says whether an index was read and names the next level the remote names whose index is not read; a lookup the person asks with the tab's field reads it at once for whoever may fill the repository, one opened from an address offers it as a button, and the screen asks the lookup again, level after level, until one lists the name; a level whose read failed within the hour is passed over and named with its failure | [Q-CUR-287](#q-cur-287--where-the-upstream-looks-no-name-up-a-miss-says-what-quader-read), [Q-CUR-297](#q-cur-297--a-first-lookup-on-a-remote-whose-indexes-quader-reads-reads-the-index-it-needs), [Q-CUR-298](#q-cur-298--a-first-read-takes-the-level-the-remote-names-first), [Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name), [Q-CUR-9860](#q-cur-9860--a-lookup-passes-over-a-level-whose-read-failed-lately-and-names-it) |
  | A format read only what a client had stored (Helm), a reader refused a valid answer (the Gradle Plugin Portal), a gated model's refs answered `401` (Hugging Face) | the format reads the upstream's answer itself | [Q-CUR-289](#q-cur-289--helm-reads-a-charts-part-of-an-index-no-client-has-read) and [Q-CUR-296](#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed), [Q-CUR-290](#q-cur-290--an-xml-document-declared-us-ascii-is-read-when-its-bytes-are-ascii), [Q-CUR-294](#q-cur-294--a-gated-model-is-shown-by-its-head-where-its-refs-are-refused) |
  | A name the ecosystem completes (a Go package's path, a provider type without a namespace, a Galaxy role) | the format completes it as its client does | [Q-CUR-291](#q-cur-291--a-go-packages-path-finds-its-module), [Q-CUR-292](#q-cur-292--a-terraform-provider-type-alone-is-hashicorps), [Q-CUR-293](#q-cur-293--a-galaxy-role-is-found-by-its-name) |

  A format added later implements `discover.LookupReader` with its own clients' commands and its sites' pages; kit check 22 reads a
  case's name and its malformed name through it.
- **One notion of discovery.** The mirror's `discover.Lister` stays what discovers every name for a pass; the catalogue lists a level,
  answers a query and reads one package. A format implements both in the same remote adapter and reuses its calls: npm's scope listing
  reads the key range its feed reads on the replication host it declares in `MirrorHosts`; NuGet's search reads the search resource its
  listing reads; OCI's root level is the `_catalog` its listing reads; Debian's levels and search read the indexes its listing parses;
  Ansible Galaxy's namespace level is the collection index its listing reads with a `namespace` filter. `Package` reads what `MirrorPlan`
  reads for the package, without storing it. A bulk download (R-CUR-010) expands through `Package` and `Children`, never through a second
  lister.
- **A level the upstream does not have** ([Q-CUR-165](#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it))
  is told from one that lists nothing where the upstream tells them apart, at a constant cost: a first page that lists nothing asks at
  most two accounts of the name (`discover.Exists`, a `HEAD`) and sets `Unknown`. Docker Hub (`/v2/users/{name}`), Quay (its organization
  and its user), npm's public registry (`/-/org/{scope}/package`), the Galaxy (`v3/namespaces/{name}/`), GitLab (the message
  `404 Project Not Found`) and Debian (the suite's `InRelease` or `Release`, its `Components` and `Architectures`) do; NuGet has no levels
  and a registry without a preset lists only its root. A name that breaks the part of the format's naming rule that is certain is not
  asked for (a Docker Hub namespace's characters outside `[a-z0-9_]`, a Galaxy namespace's outside `[a-z0-9_]`): the page names the rule
  and the forbidden characters, and the one name the rule makes of it when the upstream has it (one request).
- **The version canon** (`catalog.VersionCanon`, `Canonical(version string) (string, bool)`) is declared beside the catalogue by every
  format with the class remote (R-CUR-006); `Register` refuses a remote format without it.
- **Formats that come later** declare their catalogue in the same change that brings their remote class; R-CUR-023 shows what four of
  them would declare.

Acceptance criteria:

- Unit (`internal/formats`, milliseconds): `Register` refuses a remote format without the declaration and one whose declared call its
  adapter does not answer; every registered format's declaration is pinned by `TestR_CUR_007_EveryRemoteFormatDeclaresItsCatalogue`
  (`internal/formats/all`).
- Unit (kit check 22, `internal/formats/formattest`, milliseconds per format, a fake upstream in process answering canned documents of a
  few kilobytes from the format's fixture): each declared call answers a page whose names the format's rule accepts, a cursor that
  continues, `Done` at the end, and `ErrNotOffered` for an undeclared call; an answer above the bound of R-CUR-008 fails with
  `catalogue_answer_too_large`; no call reaches a host outside the upstream, its `extraHosts` and the declared `Hosts`; a level the
  case names as unknown (`UnknownLevel`, recorded answers of the real upstream) answers `Unknown` and nothing listed within three reads
  of the upstream, with the expected suggestion (Q-CUR-165).
- Unit (each format with levels, milliseconds, the recorded answers): an unknown level, a level that is there and lists nothing, a name
  that breaks the rule with and without a suggestion (`TestR_CUR_007_ALevelTheRegistryDoesNotHaveIsUnknown` in `internal/formats/oci`,
  `TestR_CUR_007_AGalaxyNamespaceItDoesNotHaveIsUnknown`, `TestR_CUR_007_ADebianLevelTheUpstreamDoesNotHaveIsUnknown`); the engine keeps
  such a page and drops `Unknown` from a page that lists something (`TestR_CUR_007_AnUnknownLevelIsKeptAndAPageWithEntriesIsKnown`).
- Unit (a first lookup, milliseconds, documents of bytes to a few kilobytes, the npm and Gradle documents captured from the real
  upstreams on 2026-12-18): a name no index lists answers `catalogue_not_indexed` with `indexesRead`
  (`TestR_CUR_007_ANameNoIndexListsIsNotCalledAbsentFromTheUpstream` in `internal/remotecuration/catalogue`, which also holds the
  answer's `index` before any read and after one, and that no such miss is kept, so the lookup after a read finds the package; per format, with
  indexes `TestR_CUR_007_ADebianLookupOfANameNoIndexListsSaysItAnswersFromTheIndexes`, without and with the level a first read takes
  `TestR_CUR_007_ADebianLookupBeforeAnyIndexIsReadNamesTheSuiteAFirstReadTakes`,
  `TestR_CUR_007_AnRPMLookupBeforeAnyIndexIsReadSaysSo`, `TestR_CUR_007_AnApkLookupBeforeAnyIndexIsReadSaysSo`; the levels an RPM and
  an apk read of the index takes, `TestR_CUR_007_AReadOfAnRPMIndexNamesOneRoot`, `TestR_CUR_007_AReadOfAnApkIndexNamesOneDirectory`;
  the next level a miss names after a read, and the levels the tab lists with which are read,
  `TestR_CUR_007_AnRPMMissNamesTheNextRootNotRead`, `TestR_CUR_007_AnRPMRemoteListsItsRootsAndWhichAreRead`,
  `TestR_CUR_007_AnApkMissNamesTheNextDirectoryNotRead`; kit check 22 holds `Indexed` and `IndexesRead` together once the case's package
  was found, and each of `UnreadIndexes` to a level the format's `IndexReader` takes under the name the lookup gives it); a level whose
  read failed is passed over and named, the answer names no next level once every other is read, and without a failure nothing is named
  (`TestR_CUR_007_ALookupPassesOverALevelWhoseReadFailedLately`; with the failure in the caller's words
  `TestR_CUR_007_AMissNamesTheLevelsItPassedOver` in `internal/api/v1`); npm's case
  (`TestR_CUR_007_AnNpmLookupOfANameInUpperCaseFindsTheLowerCasePackage`); Helm's chart on a fresh remote
  (`TestR_CUR_007_AFirstLookupOfAHelmRemoteReadsTheChartFromTheUpstreamsIndex`, `TestR_CUR_008_AHelmRemoteThatStoresNoIndexKeepsTheUpstreamsIndex`); the
  Gradle Plugin Portal's document (`TestR_CUR_007_AGradlePluginsDocumentDeclaredUSASCIIIsRead`); Go's package path
  (`TestR_CUR_007_AGoLookupOfAPackagesPathFindsItsModule`); a Galaxy role (`TestR_CUR_007_ALookupOfARolesNameFindsTheRole`); a gated
  model (`TestR_CUR_007_AGatedModelIsLookedUpWithItsHeadCommit`).
- Unit (microseconds, version strings only): the engine flags what the format's rule calls a pre-release, once, and adds nothing
  without the rule (`TestR_CUR_007_TheEngineFlagsAPreReleaseByTheFormatsRule` in `internal/remotecuration/catalogue`); the rule it is
  wired with is the registered view adapter's for Maven, PyPI, Cargo, Composer, Helm, Go and Terraform as their upstreams spell versions
  (`TestR_CUR_007_APreReleaseIsFlaggedByTheFormatsOwnRule` in `internal/app`). Web unit (`upstream-prerelease.spec.ts`, about 0.1 s): a
  version flagged so carries the badge **Pre-release**.
- Web unit (`remote-upstream.spec.ts`, eight cases, about 5 s): the sentence of a name no index lists, for Debian with Read the index and
  for RPM; a first lookup asked with the field that names a level starts its read once, shows what loads and finds the package when the
  row is done; one opened from an address starts nothing and offers the read, a read of that level already queued is followed without a
  toast, a failed one says why beside the lookup and is offered again as **Try again**, and a reader is offered none; a lookup reads the
  next level its miss names until the package is found and says which it read; a read that fails on the way does not end the lookup, and
  the level stands with its failure and **Try again**, which sends `again`, beside the package found and beside a miss (Q-CUR-9860); an
  RPM remote lists its roots with which are read (Q-CUR-301, Q-UI-2394), and reads one it does not list, entered by its path, whose
  refusal stands at the field (Q-UI-20610).
- Integration (`test/integration/debremote`, `rpmremote`, `apkremote`, each against its counting stub in process, about 1 s past the
  stack, indexes of under 2 KB): the lookup before a read asks the upstream nothing and names the level, the read of that level fetches
  its index once and the lookup then finds the package without a request
  (`TestR_DEB_036_R_CUR_007_ReadTheIndexMakesTheLongDescriptionsSearchableAndALookupFindsThePackage`, the subtests R-CUR-007 of
  `TestR_RPM_015_R_RPM_016_R_RPM_017_R_RPM_018_ARemotePassesWhatItsKeysAndRowsVouchFor` and
  `TestR_APK_015_R_APK_016_ARemoteStoresWhatItsKeysAndIndexesVouchFor`); an RPM read of a level that holds no `repomd.xml` fails, a start
  of it within the hour answers `409 index_read_failed` with that row and asks the upstream nothing, the lookup passes the level over and
  names it with that row (Q-CUR-9860), `again` starts a row of its own (Q-CUR-301; the queries `RemoteDownloadLastFailed` and
  `RemoteDownloadFailedIndexes` against PostgreSQL), and a second read parses nothing anew.

### R-CUR-008 · The catalogue's calls: no cache fill, a budget of their own, short caching, bounds
Priority: **P1** · Covers: ART-044

- **Nothing is stored.** A catalogue call never writes the repository's cache, its format rows or a negative entry: the `discover.Upstream`
  the catalogue lends a format answers `Document` from the stored copy when the repository holds one (fresh or stale, with its age),
  else fetches it without storing, and refuses `Artifact`. A Conda or an Alpine remote refused a whole folder asks once whether the
  upstream still serves a stale copy of another, which stores nothing either
  ([Q-CONDA-69390](formats/conda.md#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof)). Browsing therefore never populates, and the session cookie's rule of R-AUTHZ-008
  needs no exception for it (Q-CUR-13). The replica remembers in its memory which folders the upstream refuses or does not have, for the
  remote's `notFoundTtlSeconds` ([Q-CUR-18550](#q-cur-18550--the-catalogue-remembers-a-folder-the-upstream-refuses-or-does-not-have)). A lookup on a remote whose indexes Quader reads names the next level to read and reads nothing
  itself; the read is the screen's `POST …/downloads` of the level `index`, a row of the download queue charged to the person
  ([Q-CUR-297](#q-cur-297--a-first-lookup-on-a-remote-whose-indexes-quader-reads-reads-the-index-it-needs)).
- **The upstream engine.** Every request goes through the repository's upstream client: its credentials, TLS, the egress address policy
  ([../security/egress.md](../security/egress.md)), the redirect rules, the circuit (read, never moved, as a background request reads it,
  R-REPO-054) and a background fetch slot that yields to clients (R-REPO-055). An open circuit or offline mode answers
  `503 upstream_assumed_offline` (`503 upstream_pause` after a `429`, R-REPO-029) or `409 offline` to the catalogue call.
- **Second hosts.** A registry whose search or listing lives on another host than its protocol endpoint (Docker Hub's `hub.docker.com`,
  GitLab's `gitlab.com` API) is declared by the format's preset as `catalogueHosts` (`catalog.UpstreamPreset`, new), each with whether it
  receives the repository's credential; a person never types such a host. A remote whose URL is no preset's has no second host. Every
  declared host passes the egress address policy at connect time like the upstream's. The expansion of a bulk (R-CUR-010) reads the
  same catalogue and reaches the same hosts, also without the credential; the fetch of a row's files does not
  ([Q-CUR-167](#q-cur-167--a-bulks-expansion-reaches-the-hosts-the-catalogue-reaches-a-rows-fetch-reaches-no-more)).
- **An undocumented endpoint** is used only where its operator's documented interface has no equal (Docker Hub's repository search,
  `GET /v2/search/repositories/`, [formats/oci.md](formats/oci.md) R-OCI-038). The call keeps working without it: an answer that is not a
  page of the expected shape (any status but `200`, a body that does not parse) turns the capability to `search: none` with the sentence
  "Docker Hub's search did not answer as expected; look an image up by its name or list a namespace." for the cache period, and counts
  `quader_remote_catalogue_requests_total{outcome="shape"}`.
- **A budget of its own** per repository and per person, so that browsing cannot starve clients and one person cannot spend another's:
  `proxy.catalogue.requests_per_minute` (120 by default) upstream requests per repository across replicas, and
  `proxy.catalogue.requests_per_minute_per_person` (30) per person across repositories, both on the cluster limiter (R-ARCH-030; without
  Valkey per replica at the value divided by the live replicas of the role). A call over either answers `429 catalogue_budget_exhausted`
  with `Retry-After`; a call answered from the catalogue's cache costs nothing. The upstream's own rate-limit answer turns into the same
  `429` with its `Retry-After` and is not retried within the call. A list read page by page that the budget, the upstream's limit or the
  call's time stops after its first page answers the part it read, marked `partial`, not `429`: what a person did is one request, and
  the next call reads on ("Gathered lists" below, [Q-CUR-299](#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped)).
  Beside the two stands the remote's own pace, where it has one ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-3270): a
  call that finds no turn to spare answers the same `429` with the time to wait; what the two budgets were charged stays charged.
- **Short caching.** Answers are kept per replica in an in-process cache of `proxy.catalogue.cache_bytes` (32 MiB) for
  `proxy.catalogue.cache_ttl` (300 s; npm's search answers `max-age=300`), keyed by repository, upstream URL, call and arguments. What
  is kept is the parsed page (names, facts), never a document's bytes; a README of R-CUR-028 is kept as its text, at most 1 MiB.
  Quader's own state of a row (R-CUR-009) is added at answer time and never cached. A page that found nothing (a package not found, a
  search without a hit, a level without an entry) is kept only when a request of the call reached the upstream: a format that answers
  from what Quader holds of the upstream (Debian's parsed indexes, R-DEB-036) finds a package as soon as its index is parsed, and asking
  its rows again costs no upstream request (Q-CUR-164).
- **Kept documents.** A whole document a format reads for every call and the repository does not store (a Helm remote's `index.yaml`)
  is kept per replica in the form the format parsed it into, within another `cache_bytes`, a form above a quarter of it not kept; after
  `cache_ttl` it is read again with its `ETag` and `Last-Modified`, and a `304` keeps it for another period. The lookup and the search
  share it; a call the guard withholds is lent none
  ([Q-CUR-296](#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed)). A discovery document
  (Composer's `packages.json`, NuGet's service index) that the remote does not store is kept as it came: the read of any other document
  resolves it from there. One the format cannot read is not kept:

  ```mermaid
  flowchart LR
    call[lookup, search] --> s{remote stores the document?}
    s -- yes --> rows[its rows]
    s -- no --> k{kept, checked within cache_ttl?}
    k -- yes --> form[the kept form]
    k -- no --> c["GET with If-None-Match / If-Modified-Since"]
    c -- 304 --> form
    c -- 200 --> parse[parse, keep] --> form
  ```
- **Gathered lists.** A list a format reads in many pages and needs whole to order (an image's tags, [formats/oci.md](formats/oci.md)
  Q-OCI-355) is kept the same way, within the same bytes, through `discover.Gather`: within `cache_ttl` its kept form answers every page;
  a read that stops keeps its part, and the next call reads on from where it stopped; after `cache_ttl` it is read again from its first
  page, and while that read is stopped the last whole form is answered. A part is answered marked `partial` and never cached as a page;
  a call that needs the list whole (a bulk's count, the check of an allow) answers `429 catalogue_budget_exhausted` instead of a part
  ([Q-CUR-299](#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped)).
- **Bounds on untrusted answers.** A document the catalogue reads is at most `proxy.catalogue.max_document_bytes` (64 MiB). It is
  read whole, once for the call. A document is counted by the bytes cache where the cache keeps it, at most an eighth of
  `proxy.metadata_cache_bytes`, and charged to the call where it does not; one the cache drops while a call still reads it is counted by
  neither (Q-CUR-64). A call takes at most `proxy.catalogue.timeout` (20 s); a page holds at most 50 hits, 200 entries of a level or
  100 versions; a text from the upstream (a description) is cut at 1,000 characters and shown as text, never as markup. Of a search
  answer with more hits than were asked for, those are taken and the others passed
  ([Q-NUGET-66300](formats/nuget.md#q-nuget-66300--a-mirror-reads-a-catalog-within-200000-pages-and-5000-items-a-page-entry-by-entry)). Above a bound the
  call answers `502 catalogue_answer_too_large`; the detail names the bound that was crossed, and `proxy.catalogue.max_document_bytes` only
  where it was that one ([Q-CUR-27540](#q-cur-27540--a-call-of-the-catalogue-names-the-bound-that-was-crossed)), and the screen says it (R-CUR-018).
- **What a search tells the upstream:** the query, from Quader's address, with the repository's credential where the upstream receives
  it ([../security/remote-curation.md](../security/remote-curation.md)). The search guard of R-CUR-002 withholds a term a block, an
  exclude pattern, their stems or a global claim protects, and a namespace one of them covers whole (`acme` of `acme/*`, `@acme` and
  `acme` of `@acme/*`, Q-CUR-278), not one only the allow list of mode `onlyAllowed` leaves out (`Routing.Protects`). The engine asks it
  before anything leaves:

  | Call | Terms asked | Withheld answer |
  |---|---|---|
  | Search of an upstream that answers searches | the query, each word, the level searched in and each level above it | an empty page with `note: guarded` |
  | Listing of a level | the level and each level above it (`acme`, `acme/team`) | what the repository holds of it (a stored document, Debian's parsed rows), never `unknown`, with `note: guarded` |
  | Lookup by exact name, its versions and a version's README | the name and each level above it (`@acme`, `@acme/secret`) | what the repository holds of it, with `note: guarded`: the stored versions, else the name with no version and no `404` (the page never says the upstream lacks it); `note: guardedPart` where it holds a part of the version list only ([Q-NUGET-42900](formats/nuget.md#q-nuget-42900--a-guarded-lookup-of-a-v2-id-held-in-part-answers-the-held-pages-and-says-that-they-are-a-part)); a README the repository does not hold is `none` ([Q-CUR-280](#q-cur-280--a-lookup-is-guarded-and-hides-from-a-reader-what-the-search-hides)) |
  | A reader's ask (R-CUR-015) | the name and each level above it | not checked at the upstream and not examined ([Q-CUR-282](#q-cur-282--a-readers-ask-asks-the-upstream-nothing-the-deciders-allow-checks-the-name)) |
  | A download ahead's preview of a section (R-CUR-010), the check of an allow (R-CUR-015) | none: a decider's explicit act asks for what the rules keep away (R-CUR-014, [Q-CUR-281](#q-cur-281--the-explicit-act-passes-the-guard-and-the-notes-are-codes)) | — |

  Each withheld call counts the outcome `withheld`. A search over an index Quader holds (Debian's) leaves nothing for the upstream.

  ```mermaid
  flowchart LR
    call[search, level, lookup, README, ask] --> g{a term protected?}
    g -- no --> up[upstream]
    g -- yes --> st[what the repository holds] --> note["note: guarded"]
    act[preview, allow's check] --> up
  ```

Acceptance criteria:

- Unit (`internal/remotecuration/catalogue`, milliseconds, a fake format and a fake upstream): a call stores nothing (the fake engine's
  store records no write); a second identical call within the period sends nothing; the 121st upstream request of a repository within a
  minute answers `429`; a 65 MiB document answers `502 catalogue_answer_too_large`; a host the preset does not declare is refused
  `foreign_host_denied`; a shape failure of the declared undocumented search turns the capability off for the period; a not-found the
  upstream answered is kept for the period, while a format that answers from its own rows finds within the period what its index's
  parse added (lookup, search and level), and its pages that found something are kept.
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_008_AKeptDocumentIsReadOnceAndRevalidated` and
  `TestR_CUR_008_ACallTheGuardWithholdsIsLentNoKeptDocument`, milliseconds, a fake read; `internal/proxy`,
  `TestR_CUR_008_ADiscoveryRequestCarriesTheValidatorsOfAKeptDocument`, a loopback listener): a kept document is read once, sent with its
  validators after the period, kept on `304`, replaced on `200`, forgotten on `404`, not kept above a quarter of the bytes; calls wait for
  a running read; a withheld call is lent no keeper; the discovery request carries `If-None-Match` and `If-Modified-Since`.
- Unit (`internal/formathost`, `TestR_CUR_008_ACatalogueReadResolvesTheDiscoveryDocumentFromTheKeeper`; `internal/formats/composer`,
  `TestR_COMPOSER_018_TheCatalogueReadsPackagesJSONOnce`; milliseconds, a fake engine and a fake upstream): a discovery document is asked
  for once by the reads of other documents and by the format, revalidated after the period, read from the stored copy where there is one.
- Unit (`internal/repository`, `TestR_CUR_008_TheCatalogueSearchIsGuardedByWhatProtectsANameNotByTheAllowList`, microseconds): in mode
  `onlyAllowed` a term no allow covers is kept from a forwarded search, not from the catalogue's; a blocked term, its stem and a
  globally claimed name are kept from both.
- Unit (`internal/repository`, `TestR_CUR_008_TheCatalogueGuardProtectsANamespaceABlockCoversWhole`, microseconds): `corp` of `corp/**`,
  `@acme` and `acme` of `@acme/*` in any case and with a trailing `/`, and a globally claimed scope under the remote refusal are withheld;
  `tools` of `@tools/lib-*` is not, and a package named `acme` is still served.
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_008_ALevelTheGuardWithholdsIsListedFromWhatTheRepositoryHolds`, milliseconds,
  a fake format and a fake upstream): a withheld level and a search inside it send no request, the level answers an empty page or an
  index's stored row with the note and never `unknown`; a download ahead's preview and a level the guard passes reach the upstream.
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_008_ALookupOfANameTheGuardWithholdsIsAnsweredFromWhatTheRepositoryHolds`,
  milliseconds, a fake format, an upstream fake that fails the test when asked): a lookup of a blocked name, of a name in a blocked scope
  and of a name the repository holds answers what is stored with the note and sends nothing; a name the guard passes and an explicit act's
  versions reach the upstream; the versions of a withheld name nothing holds answer `404 catalogue_not_found`, its README `none`.
- Integration (area `npm`, `TestR_CUR_008_…`, about 2 s, the counting npm stub with a search route added): a search through the API
  reaches the stub once for two identical calls; the packument of a package no client fetched is read and not stored
  (`remote_cache_entries` unchanged).
- Integration (area `helmremote`, the subtest "R-CUR-008 the lookups and the search …" of `TestR_HELM_013_ARemoteServesAnUpstreamIndex`,
  about 2.2 s, two charts of about 300 bytes): two lookups and a search of a remote that stores no index read it once and store nothing;
  a lookup after the period of 2 s is answered `304`.
- Unit (`internal/formathost`, `folder_notes_test.go`, 2 s, indexes of under 200 bytes, a Conda and an Alpine remote): a second search or
  lookup asks for no folder the first found refused or missing; calls a budget ends go on where the one before stopped; what ends a note;
  a directory Quader itself did not ask for is not noted; a withheld call, a download's plan, a mirror pass and the shadowing check read
  none.

### R-CUR-009 · The catalogue's API and what a row carries
Priority: **P1** · Covers: ART-044

Below `/api/v1/projects/{projectKey}/repositories/{repoKey}` (tag `remote-curation`), every operation `GET`, a signed-in caller with
`read` (R-CUR-005); a local or virtual repository answers `422 not_applicable`:

| Path | Answer |
|---|---|
| `upstream` | the capabilities (R-CUR-007, with `guide` and `sites` of R-CUR-029) for this repository, the mode, the counts of rules, open requests (for those who may see them) and of the queue by state, and `"hosts"`; a remote of a format without package names answers `search: none` and no levels without asking its upstream ([api-and-ui.md](api-and-ui.md) Q-UI-2014) |
| `upstream/search?q=&namesOnly=&level=&cursor=&limit=` | a page of hits; `400 catalogue_not_offered` where the capability is `none` |
| `upstream/levels?level=&cursor=&limit=` | a page of a level (`level` is the path joined by `/`, each part URL-encoded); `unknown` when the upstream does not have it: `upstream` (the preset's display name; else the URL's host to who manages the repository or reads its configuration, `null` to any other reader, [Q-CUR-332](#q-cur-332--the-tab-upstream-names-an-upstream-that-is-no-preset-as-a-failure-does)), `rule`, `forbidden`, `suggestion` (Q-CUR-165); `note: guarded` where the guard withheld the level (R-CUR-008) |
| `upstream/package?name=&cursor=&limit=&filter=` | the package and a page of its versions; `name` is the name the rules, the requests and the downloads use, `displayName` the name a person knows where it differs, else `null` (a Galaxy role's `<owner>.<name>` beside `role/<id>`, [Q-ANS-169](formats/ansible.md#q-ans-169--the-tab-upstream-names-a-role-by-its-owner-and-name-and-the-rules-keep-its-id)); `filter` keeps the versions whose text or whose tag's name holds it, over the whole list ([Q-CUR-182](#q-cur-182--the-version-filter-of-the-catalogue-finds-a-version-by-the-name-of-its-tag)); `note`: `guarded` (R-CUR-008), `notAllowed` (a reader's lookup of a package mode `onlyAllowed` does not deliver: its name and state, no version, nothing asked of the upstream), else `null`; `404 catalogue_not_found` when the upstream does not have it; `404 catalogue_not_indexed` with `indexesRead` when no index Quader read of an upstream that looks no name up lists it ([Q-CUR-287](#q-cur-287--where-the-upstream-looks-no-name-up-a-miss-says-what-quader-read)), `index`, the next level whose index is not read ([Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)), and `failedIndexes`, the levels passed over because their read failed within the hour, each with `level`, `retryAt`, the row's `id`, `at` and `failure` ([Q-CUR-9860](#q-cur-9860--a-lookup-passes-over-a-level-whose-read-failed-lately-and-names-it)); `422 validation_failed` on `/name` for a name of no shape the format reads ([R-CUR-029](#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)); `name` may be a copied command or a page's address, read as the package it names, and `askedVersion` is the version it named, which filters a first page asked without `filter` or `cursor` ([Q-CUR-288](#q-cur-288--the-version-a-lookups-text-names-filters-its-first-page)) |
| `upstream/readme?name=&version=` | the README of a version of the package, read through and not stored, rendered and sanitized, or why there is none (`none`, `unreachable` with the host, `limited` with `until`); asked after the wiki check, `404` for a reader who may not read the wiki; `422 not_applicable` for a format whose packages carry none ([R-CUR-028](#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)) |
| `upstream/vulnerabilities` (`POST`, `{"name", "versions": [≤ 50]}`) | the vulnerability verdict of each version that is not stored, computed as the miss gate computes it (`Evaluator.EvaluateMiss`, nothing written, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015); a format the vulnerability scanning does not cover answers `"notCovered": true` (R-CUR-014) |

- **Quader's state on every row.** A hit, a package and a version carry, beside the upstream's facts, what this repository makes of them:
  `delivery` (`delivered`, `blocked`, `notAllowed`, with `decidedBy` as in `delivery-rules/check`), `stored` (`none`, `partial`, `whole`;
  for OCI the platforms held), `examination` (a version stored that the rules do not deliver, R-CUR-014), the stored version's gate verdicts
  (`malware`, `vulnerabilities`, `signatures`, each as the version views of the package API carry them, R-VULN-020, R-MAL-022, R-SIG-034),
  `queued` (the queue row of a waiting or running download, R-CUR-011), `failed` (the newest download of a version not stored that failed
  within a day, [Q-CUR-306](#q-cur-306--a-failed-download-shows-in-its-versions-row-for-a-day): its row's ID, its time and its failure in
  the list's form of R-CUR-036, [Q-CUR-331](#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)) and `request` (the open request entry of its subject, R-CUR-015).
  As built, `stored` is `none` or `partial` for a hit and a package and `none` or `whole` for a version, and a stored version's gate
  verdicts are read from the package API's version view, not repeated in the row; `examination` waits for R2b
  ([Q-CUR-61](#q-cur-61--a-rows-stored-state-is-what-the-repository-holds-the-stored-versions-verdicts-stay-the-version-views)).
  The versions a repository holds are the ones its package screens list: its version rows, and for an OCI remote the tags it lists,
  which are cache entries and no version rows (R-OCI-036,
  [Q-CUR-156](#q-cur-156--an-oci-remotes-stored-tags-are-the-tags-its-package-screens-list)). A version counts as stored in whatever
  spelling the repository holds it, in the rows, the verdicts, a download's preview and the queue's malware state
  ([Q-CUR-92810](#q-cur-92810--a-version-counts-as-stored-in-whatever-spelling-the-repository-holds-it)).
- **Only names the caller may read** ([Q-CUR-343](#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)),
  a manager included. A hit of a name the caller may not read is left out and not counted in `withheld`, so a page may hold fewer hits than
  its `limit`; `total` is `null` to who does not read the whole repository. A lookup and the verdicts of such a name answer
  `404 catalogue_not_found`, the sentence of a name the upstream does not have, before anything is asked; its README answers the `404` of a
  package without one. The levels are listed whole: they are the upstream's. The verdicts of a package a reader's lookup hides
  (`notAllowed`) answer `404 catalogue_not_found` too.
- **What a reader sees in mode `onlyAllowed`.** A caller who may not set rules sees in search and level answers only the hits whose
  package is delivered, with `"withheld": <count>`; the screen writes the sentence "N hits are not allowed in this repository; look a
  package up by its exact name to ask for it." A lookup by exact name hides what the search hides: a package that is not delivered
  answers its name, its state and an open request with `note: notAllowed`, no version, no description and no README, and asks nothing of
  the upstream, so the person can still ask for it (R-CUR-015); its README answers `404`
  ([Q-CUR-280](#q-cur-280--a-lookup-is-guarded-and-hides-from-a-reader-what-the-search-hides)). A Galaxy role whose allow names
  `role/<id>`, the only name the rules know it by, therefore answers `notAllowed` when typed as `owner.name` and is found as `role/<id>`.
  Those who may set rules see every hit and every package's versions. In mode `allExceptBlocked` every reader sees every hit, a blocked one
  marked (Q-CUR-14).
- **Whether the caller may download the package.** A lookup's answer carries `mayDownload`: whether the caller has `read` of the package's
  artifact, which an ask is decided on (R-CUR-005). The tab offers a reader **Request**, **Request every version** and **Download into the
  cache** only with it, and shows nothing in their place
  ([Q-CUR-46530](#q-cur-46530--a-lookup-says-whether-the-caller-may-download-the-package)).
- **A page's `note` is a code** (`guarded`, `guardedPart` of a lookup, `notAllowed`, `null`); the screen writes its sentence in the reader's language (R-CUR-018,
  [Q-CUR-281](#q-cur-281--the-explicit-act-passes-the-guard-and-the-notes-are-codes)).
- A name in the answers is the format's normalized name; a version the canonical one (R-CUR-006); every text from the upstream is plain
  text.
- **A version's platforms** are the images' platforms or a package's architectures as the upstream names them, without the platform
  `unknown/unknown` an OCI index gives its attestation manifests (a provenance, an SBOM), which Docker Hub's tag list names among the
  images: the catalogue's engine leaves it out for every format's catalogue that names platforms (`platformsOf` of the catalogue engine).
- **What a switch shows and asks** (R-CUR-024), only to whoever may set rules: a hit and a package carry `level` (the package level's
  decision: its package rule, else the sections, else the mode), `inherited` (the level without the package's own rule) and
  `versionRules` (`{"allow", "block"}`: its version rules by effect); a version carries `inherited` (the decision without its own rule).

Acceptance criteria:

- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_009_AnAttestationIsNoPlatformOfAVersion`, milliseconds): an image whose tag list
  names `unknown/unknown` twice among its platforms is answered with its two real platforms.
- Integration (area `repository` with the npm stub, `TestR_CUR_009_…`, about 3 s): a search answers the stub's hits with their states (one
  stored, one blocked, one with an open request); in mode `onlyAllowed` the Reader of `web` sees one hit and `withheld: 2`, the Maintainer
  three; a lookup of a not-allowed package answers the Reader its name with `note: notAllowed`, no version and no upstream request, the
  Maintainer its versions; `upstream/vulnerabilities` answers the verdict of a test `MAL-` record for an unstored version and writes no
  row.
- Unit (`internal/api/v1`, `TestR_CUR_009_ALookupHidesFromAReaderWhatTheSearchHides`, milliseconds, a counting fake upstream): a
  reader's lookup of a package no rule allows answers the hidden page and lends nothing; an allowed package and a decider's lookup answer
  the versions.
- Unit (`internal/api/v1`, `TestR_CUR_009_TheCatalogueTellsOnlyTheNamesTheCallerReads`, milliseconds, the same fake): the search, a level,
  the lookup, the README and the verdicts to who reads one of the hits' names, and to a manager who does.
- Unit (`internal/api/v1`, `TestR_CUR_009_ThePackageSaysWhetherItsFilesMayBeDownloaded`, milliseconds, the same fake): `mayDownload` is false
  for who reads the metadata alone, true for a reader, true for the names alone that a policy opens, and writes no audit event.

### R-CUR-010 · Downloads ahead of a client: levels, preview, bounds, who and whose budget
Priority: **P1** · Covers: RMT-027

- **Three levels** (the owner's): one version of a package; every version of a package; a sub-section (a level of the catalogue, or, where
  the format has no listable level, nothing: the screen says so). Below `/api/v1/projects/{projectKey}/repositories/{repoKey}`:

  | Method and path | Body | Answer |
  |---|---|---|
  | `POST downloads/preview` | `{"level": "version" \| "package" \| "section", "name"?, "version"?, "section"?, "maxVersions"?, "maxBytes"?, "includePrereleases"?, "fromVersion"?, "toVersion"?, "toInclusive"?}` | `200` `{"versions": <n> \| null, "packages": <n> \| null, "bytes": <n> \| null, "sizeUnknown": <n>, "stored": <n>, "notDelivered": <n>, "notVersions": <n>, "prereleases": <n>, "bounds": {…}, "note"}`; for a section whose size the upstream does not tell, `versions` and `bytes` are `null` and `note` says that the bound cuts while it runs (D10); `bytes` sums the exact sizes alone, `bytesApprox`, present where an upstream's page tells only rounded ones, the others, and the screen says "about" the two ([formats/ollama.md](formats/ollama.md) Q-OLL-73); `notVersions` counts the strings a range left out because the format does not rank them (Q-CUR-192), `prereleases` the pre-releases left out (Q-CUR-304) |
  | `POST downloads` | the same | `202` with the queue row of a version, or the bulk `{"id", "state": "expanding", …}` and `Location` of `download-bulks/{id}`; `409 already_queued` names the row of a version that is waiting or running; `409 index_read_failed` the row of a read of the index whose level failed within the hour, with `retryAt` (Q-CUR-301) |

  The preview of a version or a package is one catalogue call (`Package`); of a section the level's count where the upstream tells it
  (Debian's index rows, a Galaxy namespace's count, a Docker Hub namespace's count), else `null`; a section of an upstream that lists no
  levels answers `400 catalogue_not_offered`. Where the format's catalogue searches the indexes its remote read (Debian, RPM, apk),
  `POST downloads` also takes `{"level": "index", "section": <level>}`, **Read the index** of the level: one row whose name is the level
  and whose version is empty, which reads the level's indexes and parses them, charged to the caller; preview answers `422` for it
  ([Q-CUR-270](#q-cur-270--read-the-index-is-a-row-of-the-download-queue-charged-to-who-starts-it-parsed-in-its-run)). Debian's level is
  a suite, its component or an architecture of it; RPM's a repository's root (`.` the top of the tree); apk's a directory of an
  architecture ([Q-CUR-298](#q-cur-298--a-first-read-takes-the-level-the-remote-names-first)). A lookup the person asks that no read
  index answers starts the read of the next level the remote names at once on the screen; one opened from an address offers it
  ([Q-CUR-297](#q-cur-297--a-first-lookup-on-a-remote-whose-indexes-quader-reads-reads-the-index-it-needs), [Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name)). A level whose
  read failed holds no later one: the lookup passes it over and names it ([Q-CUR-9860](#q-cur-9860--a-lookup-passes-over-a-level-whose-read-failed-lately-and-names-it)). A read of a
  level that failed within the hour answers `409 index_read_failed` with that row and `retryAt`, unless the body says `"again": true`. A package's bulk is expanded through the catalogue's `Package`, a section's through its
  `Children` and `Package`, on the hosts the tab Upstream's catalogue reaches (a preset's catalogue hosts among them,
  [Q-CUR-167](#q-cur-167--a-bulks-expansion-reaches-the-hosts-the-catalogue-reaches-a-rows-fetch-reaches-no-more)), with the bulk's bounds ([Q-CUR-65](#q-cur-65--a-bulk-and-a-preview-read-the-catalogue-a-preview-is-one-page-of-the-bulks-bound),
  which replaces the mirror plan's expansion of [Q-CUR-80](#q-cur-80--a-download-of-one-version-runs-before-the-catalogue-the-call-that-names-its-files-is-a-contract-interface-of-its-own)).
- **Bounds of a bulk**, each a value in the form that the person may lower: `maxVersions` (`proxy.downloads.max_versions_per_bulk`,
  10,000 by default; a package's bulk takes the newest so many), `maxBytes` (`proxy.downloads.max_bytes_per_bulk`, 100 GiB),
  `includePrereleases` (false, [Q-CUR-304](#q-cur-304--a-new-download-leaves-pre-releases-out-unless-the-person-takes-them-in)): what
  counts as a pre-release is the format's own rule, its view adapter's `Prerelease` (Q-API-433), so a string that is no version (an OCI tag
  such as `latest`) and a version of a format without pre-releases (Debian, RPM, apk, conda, Hugging Face, Ollama) are never left out as one;
  a version the upstream's data flags (Open VSX's `preRelease`, the catalogue's flag `prerelease`) is left out as one as well, for a
  format that declares such a flag
  ([Q-ARCH-1507](architecture.md#q-arch-1507--a-format-declares-a-pre-release-of-its-data-once-and-every-place-reads-the-stored-flag),
  [Q-ARCH-1508](architecture.md#q-arch-1508--both-engines-and-a-passs-bounds-read-one-rule-of-a-pre-release));
  the preview's `prereleases` counts what is left out. A size the upstream does not announce counts when the file is stored: the bulk stops adding rows when the
  stored bytes of its rows reach `maxBytes`, and ends `bounded`. Every step of the expansion also stops at the storage bounds of
  [storage.md](storage.md) R-STOR-029: the repository's project at its storage quota (code `bulk_quota`) or the installation at its
  capacity guard's warning level (code `bulk_capacity`); the versions queued before still download
  ([storage.md](storage.md) Q-STOR-603).
- **A range of a package's versions** (the owner, 2026-11-25: "nicht nur einfach alle Versionen herunterzuladen, sondern alle Versionen ab
  einer bestimmten Version", "ggf. AB einer bestimmten Version, oder bis zu einer bestimmten Version";
  [Q-CUR-190](#q-cur-190--a-packages-bulk-takes-a-range-of-versions-by-two-bounds-in-the-formats-own-order) to
  [Q-CUR-194](#q-cur-194--the-preview-offers-the-opened-packages-versions-for-the-two-bounds-and-takes-any-version-typed)), in the preview
  and in the bulk of the level `package`:

  | Member | Means | Absent |
  |---|---|---|
  | `fromVersion` | the lowest version taken, always included | no lower bound: from the oldest |
  | `toVersion` | the highest version taken | no upper bound: up to the newest |
  | `toInclusive` | `true`: `toVersion` is taken; `false`: the versions below it | `true` |

  - **The order is the format's own**, the one every list of the format is sorted by: `formats.ViewAdapter.Compare` and its sort key
    (`internal/formats/versionkey`), the order the catalogue lists a package's versions in. One mechanism serves npm, NuGet, OCI, Debian
    and Ansible Galaxy: no range syntax, no range code per format (`queue.Order`, `queue.Range`; the edge builds the order from the registered format: `rangeOrder` of the format host, `versionOrder` of the API).
  - **A bound need not be a version the upstream has**; it must be one the format ranks: a version by the format's canon (R-CUR-006, so
    that NuGet's `1.0` and `1.0.0` meet) whose sort key has the class `Version`. A bound the format does not rank answers
    `422 invalid_version` at `/fromVersion` or `/toVersion`; a range that holds no version (`fromVersion` above `toVersion`, or equal to
    it while `toInclusive` is false) answers `422 validation_failed` at `/toVersion` with the field code `out_of_range` and a sentence; a
    bound of a `version` or a `section` answers `422 validation_failed` at its pointer. The bounds are kept in their canonical form.
  - **A string that is no version of the format** (an OCI tag such as `latest` or `main`, the class `NotVersion` of the sort key) lies
    outside every range: with a bound set it is not part of the bulk, and the preview's `notVersions` says how many it left out. Without
    a bound nothing changes for them.
  - **Composition:** the range first, then `includePrereleases`, then the newest `maxVersions`, then `maxBytes` (`queue.Picker` in the
    worker's planner and in the preview,
    [Q-CUR-191](#q-cur-191--the-range-is-applied-first-then-the-pre-releases-then-the-newest-maxversions-then-maxbytes)). A preview with a
    range, or one that leaves pre-releases out, reads on past the first page, at least 1,000 versions a page and at most ten pages, since the range's versions may lie past the
    newest `maxVersions`, and the newest may be pre-releases alone.
  - **The bulk keeps its range** (`remote_download_bulks.from_version`, `to_version`, `to_inclusive`, migration 00129), which every step
    of its expansion reads; the bulk's `bounds` carry it, the event `remote.download.started` names it, and the tab Downloads says what
    the bulk was asked for ("From 5.0.0 up to 5.4.7",
    [Q-CUR-193](#q-cur-193--the-bulk-keeps-its-range-and-the-tab-downloads-says-it-in-the-bulks-line)).
- **Who** (R-CUR-005): one version the rules deliver, whoever may populate the repository with a client; one version the rules do not
  deliver, every version and a section, the holders of `manage` and `admin`.
- **What a start may name.** Before the right to start or the queue is asked, a preview, a start and a sync refuse a `name` over 1,024 bytes, with a
  control character, or that the format's name rule refuses (there also one of `*?[]{}`) with `422 invalid_name` at `/name`; a `version` over
  256 bytes or with a control character with `422 invalid_version` at `/version`; such a `section`, over 1,024 bytes, with `422` at `/section`.
- **The session.** A download ahead is an explicit act of the management API (a `POST` that needs the CSRF token of the session, R-API-006,
  or a token), run by a worker, never a read of the data path: the session cookie's refusal of R-AUTHZ-008, which guards against a
  link or an image that makes a browser fill a cache, does not apply to it, and the person's own actions and the endpoint's
  `cache_fill` setting (R-EP-019) are asked as the populate check asks them ([authorization.md](authorization.md) R-AUTHZ-008, new
  bullet; Q-CUR-27).
- **Whose budget** ([usage-and-limits.md](usage-and-limits.md) R-LIM-037, Q-LIM-19):
  - one version started by a person, and the examination a request starts (R-CUR-015), are charged to that person (a probe's background download
    is the system's since 2026-12-04, counted in the remote's ceiling of its caller's class): step 9a decides at the `POST` for the person's budget key and the remote's ceiling of the person's class, and the charge
    travels to the worker as a `limits.Ticket`; a refusal by 9a answers `429` with the limits' problem and queues nothing;
  - every version of a package, a section, and the version an allow starts are system work in the sense of Q-LIM-19: recorded under the
    subject `system` with the person named in the row and the usage store's `startedBy`, charged to no ceiling, and bounded by the
    preview, the bounds above, the waiting rows of R-CUR-011, the repository's share of background slots (R-REPO-055) and the upstream's
    own throttling (R-REPO-054). The usage store has no `startedBy`: the person is the row's, the bulk's and the event's
    ([Q-CUR-85](#q-cur-85--the-usage-store-records-a-bulk-under-system-the-person-is-the-rows-and-the-events)). A mirror (Q-REPO-142) keeps a scope current without end and stays an installation's decision; a bulk is
    one act, previewed and bounded, and so a project's (Q-CUR-17).
- **Not a download.** A download ahead writes no download statistics (R-STOR-015) and no **Last download**, and is not a download of the
  limits' figures (R-LIM-007): it counts in `background_fetches` of the person charged, or of `system`.
- **Audit:** `remote.download.started` per `POST` (details: the level, the subject, the bounds, the bulk's ID, the count queued), with
  the person as actor; each stored file records the populate event of a fill with the actor `system:background-download` and the reason
  `download-ahead` (R-AUTHZ-029, as R-REPO-065's fills record theirs).

Acceptance criteria:

- Integration (area `npm`, `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage`, about 3 s, the stub's corpus): a reader who may
  populate downloads one version, which ends `done` and is charged to the reader (usage row `background_fetches` 1); the reader's `POST`
  of a package answers `403`; the Maintainer's preview of the package answers; the Maintainer's bulk with `maxVersions: 2` queues two
  rows that end `done`, the newest version among them. The preview's counts of a package (3 versions, size `null`, `sizeUnknown: 3`) wait
  for the catalogue (R3, Q-CUR-80).
- Unit (`internal/limits`, `TestR_CUR_010_APersonsDownloadOfOneVersionIsChargedToThePerson`, milliseconds): one background download and
  one upstream request of the person's budget key, no request.
- Unit (`internal/api/v1`, `TestR_CUR_010_AStartChecksWhatItNames`, milliseconds): each refused name, version and section at the preview,
  the start and the sync, with the queue unasked.
- Unit (`internal/remotecuration/queue`, `TestR_CUR_010_ABulkIsExpandedWithinItsBounds`, milliseconds): `maxVersions`, `maxBytes` of
  the announced sizes, the pause at the bound of waiting rows, a section's packages, a failure without a planner.
- Unit (`internal/remotecuration/queue`, `TestR_CUR_010_ABulkTakesARangeOfVersionsInTheFormatsOrder`, milliseconds, seven version
  strings): both bounds, each alone, a bound included and below, bounds the upstream does not list, two spellings of one version that
  meet by the canon, strings that are no version (outside a set range, counted; taken without one), the range before the pre-releases,
  the newest `maxVersions` and `maxBytes`, the range the bulk keeps, an empty range.
- Integration (area `npm`, inside `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage`, about 0.1 s, two tarballs): the preview refuses
  `fromVersion: "latest"` (`422 invalid_version` at `/fromVersion`), a range that holds no version (`out_of_range` at `/toVersion`) and a
  bound of a version's download; it counts a range from one version below another (two versions, the bounds kept) and up to a version the
  upstream does not list; the bulk of that range queues exactly the two versions and answers its bounds.
- Unit (`internal/api/v1`, `TestR_CUR_010_WhatCountsAsAPreReleaseIsTheFormatsOwnRule`, microseconds, version strings of twelve formats):
  each format's pre-releases are left out, `latest`, a variant and a Debian `~rc1` are not.
- Integration (area `npm`, inside `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage`, about 0.1 s, three versions, none fetched): the
  preview without the member takes the release behind two newer pre-releases with `maxVersions: 1` and counts the two, takes all three
  when asked, and answers a range of pre-releases alone with 0 versions and 2 left out; the bulk's bounds hold `false`.
- Integration (area `npm`, the sub-section of `TestR_CUR_010_ADownloadAheadOfOneVersionAndOfAPackage`, three packages of one version the
  stub publishes): a scope of a remote of the public registry (`npm-public`, whose names the replica connects to the stub) is previewed
  without a count (`packages` and `versions` `null`, note `section_uncounted`) and its bulk with `maxVersions: 2` is expanded through the
  catalogue's level and lookup into two rows that end `done`; a registry that lists no levels refuses the scope (`400
  catalogue_not_offered` with its reason). Unit (`internal/api/v1`, `TestR_CUR_010_TheSectionPreviewCountsWhatTheUpstreamTells`,
  microseconds): the preview of a sub-section names the level's count where the upstream tells one, `null` where it does not, and never
  versions or bytes.
- Unit, per format (kit check 28 of [architecture.md](architecture.md) R-ARCH-010, milliseconds, the Delivery fixture's two versions):
  the download ahead of one version plans the files of that version only and stores them through the format's fill path, so that a later
  download of it asks the upstream for no file (for OCI the manifest, its config and its layer); `TestR_CUR_011_KitCheck28` holds the check
  to its defects. The platforms of `oci.platforms` are `ProbeContent`'s ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-065).
- Integration (area `debremote`, `TestR_CUR_010_ADownloadAheadOfAVersionStoresTheFilesTheParsedIndexesList`, about 1.3 s, the stub's
  stable suite): the file a parsed index lists, read from the remote's index rows whatever the mirror scope (`AnyIndex`), is stored and
  verified against its digest.
- Integration (area `ociremote`, `TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem`, about 2 s, a stub of
  Docker Hub's API on `hub.docker.com` with five tags in an order of pushes): a Docker Hub remote's bulk of an image with `maxVersions: 2`
  reads the tags on the catalogue host, which is no `extraHosts` entry, and queues the two newest by the tag order (`2.0` and `1.2`,
  [Q-CUR-180](#q-cur-180--docker-hubs-and-quays-tags-are-listed-in-the-tag-order)), in that order of their ids, so they run highest
  first, and the tab Downloads lists them in that order once both ended ([Q-CUR-181](#q-cur-181--a-bulks-rows-are-listed-in-the-order-they-run));
  `GET download-bulks` lists it as the person's (Q-CUR-167, Q-CUR-168).

### R-CUR-011 · The download queue of a remote repository
Priority: **P1** · Covers: RMT-027

- **A table of its own, executed by jobs** (Q-CUR-18). The job system cannot list by repository, has no retry operation and keeps a
  failure as 2,000 bytes of text (`internal/jobs/worker.go`); the queue is rows of `remote_download`, and a row's run is one attempt of a
  job.

  ```sql
  CREATE TABLE remote_download_bulks (
    id                  uuid        PRIMARY KEY,                      -- UUIDv7
    repo_id             bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    level               text        NOT NULL CHECK (level IN ('package', 'section')),
    subject             text        NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 1024), -- the name or the level's path
    max_versions        integer     NOT NULL,
    max_bytes           bigint      NOT NULL,
    include_prereleases boolean     NOT NULL,
    state               text        NOT NULL CHECK (state IN ('expanding', 'queued', 'done', 'bounded', 'cancelled', 'failed')),
    versions_found      integer     NOT NULL DEFAULT 0,
    versions_queued     integer     NOT NULL DEFAULT 0,
    cursor              jsonb       NULL,                             -- the expansion's position, at most 4 KiB
    failure             jsonb       NULL,                             -- as a row's failure, below
    started_by          uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    finished_at         timestamptz NULL,
    -- a bulk a request or an allow starts for the newest versions of a package (Q-CUR-141): its rows' origin, request and charge
    origin              text        NOT NULL DEFAULT 'bulk' CHECK (origin IN ('bulk', 'request', 'allow', 'sync')),
    request_id          uuid        NULL REFERENCES remote_delivery_requests (id) ON DELETE SET NULL,
    ticket              jsonb       NULL,
    -- a package's range of versions in the format's canonical form (R-CUR-010, Q-CUR-193, migration 00129): NULL is no bound
    from_version        text        NULL CHECK (char_length(from_version) BETWEEN 1 AND 256),
    to_version          text        NULL CHECK (char_length(to_version) BETWEEN 1 AND 256),
    to_inclusive        boolean     NOT NULL DEFAULT true,
    -- a sync's run (R-CUR-027, migration 00130): its sync, NULL once removed, and the versions it left out as not delivered
    sync_id             uuid        NULL REFERENCES remote_download_syncs (id) ON DELETE SET NULL,
    versions_refused    integer     NOT NULL DEFAULT 0
  );
  CREATE INDEX remote_download_bulks_repo ON remote_download_bulks (repo_id, created_at DESC, id);

  CREATE TABLE remote_download (
    id              uuid        PRIMARY KEY,                          -- UUIDv7
    repo_id         bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 1024),
    version         text        NOT NULL CHECK (char_length(version) <= 256), -- '' for a file of no version (an OCI blob)
    probe           jsonb       NULL,      -- {files[], document, digest}: what the run starts from, when a probe or a plan named it;
                                           -- a list of rows comes without the files, which may be 10,000
    origin          text        NOT NULL CHECK (origin IN ('person', 'request', 'allow', 'bulk', 'sync', 'probe', 'client')),
    bulk_id         uuid        NULL REFERENCES remote_download_bulks (id) ON DELETE CASCADE,
    request_id      uuid        NULL REFERENCES remote_delivery_requests (id) ON DELETE SET NULL,
    started_by      uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    ticket          jsonb       NULL,      -- the limits.Ticket of a charged download (R-CUR-010)
    state           text        NOT NULL CHECK (state IN ('waiting', 'running', 'done', 'failed', 'cancelled')),
    attempts        integer     NOT NULL DEFAULT 0,
    max_attempts    integer     NOT NULL,
    not_before      timestamptz NULL,      -- the next attempt
    job_id          uuid        NULL,      -- the running attempt's job
    occurrences     integer     NOT NULL DEFAULT 1, -- a client's failures of the same file, aggregated
    files           integer     NOT NULL DEFAULT 0,
    stored          integer     NOT NULL DEFAULT 0,
    present         integer     NOT NULL DEFAULT 0,
    refused         integer     NOT NULL DEFAULT 0,
    bytes           bigint      NOT NULL DEFAULT 0,
    outcome         text        NULL CHECK (outcome IN ('completed', 'bounded', 'refused', 'skipped')),
    failure         jsonb       NULL,      -- R-CUR-011 "The failure"
    created_at      timestamptz NOT NULL DEFAULT now(),
    started_at      timestamptz NULL,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    finished_at     timestamptz NULL
  );
  CREATE INDEX remote_download_list ON remote_download (repo_id, state, created_at DESC, id);
  CREATE INDEX remote_download_due ON remote_download (not_before, id) WHERE state = 'waiting';
  CREATE UNIQUE INDEX remote_download_one_active ON remote_download (repo_id, name, version) WHERE state IN ('waiting', 'running');
  CREATE INDEX remote_download_bulk ON remote_download (bulk_id) WHERE bulk_id IS NOT NULL;
  CREATE INDEX remote_download_finished ON remote_download (finished_at) WHERE finished_at IS NOT NULL;
  ```

  Export class `data` (R-BAK-004), so a backup holds the queue; a restore marks every `running` row `waiting` (R-CUR-021).
- **States:** `waiting` (with `not_before` when an attempt failed and a next one comes), `running`, `done` (with `outcome`: `completed`,
  `bounded` at the bounds of R-REPO-065, `refused` when every file was refused by a gate before the fill, `skipped` when the repository
  is gone, no longer remote, disabled or offline, or the package has another name at the upstream), `failed` (attempts spent, or a failure that no attempt can overcome), `cancelled`.
- **Where the upstream has a package under another name, one row says so and the package's other rows are not tried**
  ([Q-CUR-66930](#q-cur-66930--a-renamed-package-is-said-once-and-its-waiting-rows-are-not-tried)). A row that ends with
  `upstream_package_renamed` ends the package's waiting rows of the repository with it, in the same transaction:

  | Row or bulk | Ends as | Says |
  |---|---|---|
  | the row that was told | `failed`, not retried | the sentence of the code; its technical details name the current name |
  | the package's `waiting` rows | `done`, outcome `skipped`, the same failure without an attempt | "Not tried: the upstream has the package under another name now." |
  | the package's rows that run already | by themselves, at most `proxy.downloads.per_repository` | as the row that was told |
  | an open bulk of the package | `done` when its rows have ended | the sentence once |
  | rows of other packages | go on | |
- **Execution.** At most `proxy.downloads.per_repository` (4) rows of a repository are `running` at once, and never more than the
  repository's background share B (R-REPO-055): a row above it would hold a worker's slot only to wait for the upstream
  ([Q-HA-586](ha-and-helm.md#q-ha-586--no-more-rows-of-a-repository-run-than-its-upstream-may-be-asked-at-once)); the rest wait, in the order of
  their creation, rows of a person and of a request before rows of a bulk, of a sync and of a probe (Q-CUR-247). A row becomes `running` when its repository has a
  free place: at its insert, at the end of another row's run (in that run's settling transaction), and by the task `remote-downloads-dispatch`
  (every minute, on the queue `dispatch` as the mirror's dispatch, [architecture.md](architecture.md) Q-ARCH-1106, R-OPS-019) for rows whose `not_before` came. Each run is one job `remote-download` on the queue `downloads`
  (`jobs.workers.downloads`, at most 4 per replica by default, of which an administrator chooses how many run, [architecture.md](architecture.md) R-ARCH-016), `MaxAttempts 1`, exclusive per row, 30 minutes (R-REPO-065's bounds of one
  download: at most 1,000 files, at most the repository's `limits.maxArtifactBytes`). Every start takes the repository's row with
  `FOR NO KEY UPDATE` first, so the bound holds across replicas ([Q-CUR-82](#q-cur-82--the-bound-of-running-rows-holds-across-replicas-by-the-repositorys-row-lock)). The job of R-REPO-065,
  `remote-background-download`, is this job: a probe inserts a row (R-CUR-013).
- **The run** (in `internal/formathost/background_download.go`, R-REPO-065's run, which this generalizes): the probe of the row, else the
  format's `Catalogue.VersionProbe` (its documents read and stored through the worker's upstream; the step `plan`); then
  `RemoteAdapter.ProbeContent` and each file through the format's gate, the vulnerability miss gate (R-CUR-014), the integrity checks and
  the store, as a background request (a slot of the background share, the circuit read and never moved, R-REPO-054, R-REPO-055). A rate
  limit whose time the upstream names as at most 10 s is waited out inside the run; a longer one, or one without a time, ends the attempt and
  holds the repository's queue (below). The rules
  are not asked (R-CUR-014), except for a row of a sync's run, whose fills store only what they deliver (R-CUR-027, Q-CUR-243). A file
  another fetch stored meanwhile costs nothing.
- **An upstream's rate limit holds the queue** (the owner's report of 2026-11-25: Docker Hub answered every manifest request `429` after
  105 of 315 versions, and four rows read "Running" for half an hour each, asking again every minute or so, while the top bar said
  nothing ran; [Q-CUR-170](#q-cur-170--a-rate-limited-attempt-hands-its-row-back-and-the-upstreams-limit-holds-the-repositorys-queue)
  to [Q-CUR-173](#q-cur-173--the-limit-is-a-row-per-repository-of-a-table-of-its-own-transient-and-apart-from-the-mirrors)). A rate-limit
  answer is R-REPO-054's (`429`; `503` with `Retry-After` or S3's `SlowDown`; `403`, `429` or `503` with a remaining quota of 0) and the
  same for every format: the queue's run is the shared engine's, so npmjs, nuget.org, a Debian mirror, Galaxy, a generic host and an OCI
  registry are treated alike.
  - A run waits out a limit the upstream names as at most 10 s inside itself, as R-REPO-054's window does; a longer one, or one without
    a time, ends the attempt at once after one request ([Q-CUR-171](#q-cur-171--a-run-waits-out-a-limit-of-at-most-10-s-a-longer-one-ends-its-attempt)). Its row waits again with the
    failure of the answer (class and code `upstream_rate_limited`, the status, the address, the excerpt and the headers of the limit),
    and the attempt is not counted: a limit is no failure of the artifact, and `max_attempts` counts only those.
  - The repository's limit (one row of `remote_download_limits`) says since when the upstream limits, until when no row of the repository
    starts, and the upstream's last answer. Its time is the upstream's own (its `Retry-After` or the reset of its quota, at most 6 h)
    where it names one; otherwise the queue's back-off over the waits in a row, `min(30 s × 2^(k−1), 1 h)` ±20 %
    ([Q-CUR-172](#q-cur-172--the-limits-time-is-the-upstreams-else-the-queues-back-off-then-one-row-asks-first)). An answer of a row
    that was running when the limit began keeps the count and the later time.
  - While the limit holds, no row of the repository starts (at an insert, at another row's end, by the dispatch) and a bulk's expansion
    asks the upstream nothing; the rows that run end at their own next answer. After its time one row runs, the first in the queue's
    order; the first attempt begun after the limit's last answer that the upstream answers without a limit (done, or failed with another
    answer of the upstream) removes the limit, and the places it frees fill at once. A limit that ended in a repository whose queue is
    empty is removed by the dispatch.
  - A mirror pass of the repository shares the limit: each wait of the pass (R-REPO-054) writes its end into the repository's limit
    (a limit in force keeps its start, its count and the later end), and no pass starts while the limit holds (`MirrorShareRateLimit`
    and `MirrorDue` in [mirror.sql](../../internal/meta/postgres/queries/mirror.sql)). A pass or a run in flight meets a limit the other
    learned once, at its next answer.
  - A client's fetch is not held by the queue's limit: it keeps R-REPO-029's classification and the circuit.

  ```sql
  CREATE TABLE remote_download_limits (     -- migration 00120, export class transient
    repo_id    bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    since      timestamptz NOT NULL,        -- the answer that began the first of the waits in a row
    until      timestamptz NOT NULL,        -- no row of the repository starts before
    waits      integer     NOT NULL CHECK (waits >= 1),
    hinted     boolean     NOT NULL,        -- the upstream named until
    failure    jsonb       NOT NULL,        -- the last rate-limit answer, in a row's failure form
    updated_at timestamptz NOT NULL DEFAULT now()
  );
  ```
- **Waiting rows are bounded:** at most `proxy.downloads.max_waiting_per_repository` (10,000) rows of a repository are `waiting`; a
  person's `POST` beyond it answers `429 download_queue_full` with the count; a bulk's expansion pauses until rows drain, and a probe that
  finds the queue full starts nothing (the outcome `queue_full` of R-REPO-065 stays only for this bound). Rows are never refused because
  others run: they wait.
- **Retries.** R-CUR-034 adds the classes `upstream_invalid` and `configuration`, the step `parse`, the members `side`, `retry` and
  `bound`, and decides the retries by class, code and progress ([Q-CUR-312](#q-cur-312--an-attempt-is-retried-only-where-another-can-end-otherwise)).
  A failed attempt that another can end otherwise (`upstream_error`, `network`,
  `circuit_open`, `storage` but `quota_exceeded`, `internal`, and `download_timeout` after an attempt that stored or staged something) waits
  `min(30 s × 2^(attempt−1), 1 h)`, ±20 %, up to `proxy.downloads.max_attempts` (5); any other failure ends the row `failed` at once. An upstream's rate limit is no failed
  attempt: it holds the queue (above). Neither is a run that ends while it waits for its turn, because none is free under the remote's own
  pace ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-3270) or because a client's fetch went first: its row waits for that
  turn, or 30 s ±20 %, and holds no other row
  ([Q-CUR-94110](#q-cur-94110--a-run-that-waited-for-its-turn-is-no-attempt-and-a-running-one-says-until-when-it-waits)).
  A run that the job's time ends while it waits for its turn is no attempt where it stored or staged something. One that stored nothing is
  an attempt: the row waits with the queue's back-off and ends `failed` with `attempts_spent` and the wait's sentence.
- **The failure** (`failure`, Q-CUR-20), written by the run for the attempt that failed, every member a script can filter on. What the
  upstream wrote (`target`, `excerpt`, `headers`) is answered only to the readers R-CUR-012 names
  ([Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)):

  | Member | Holds |
  |---|---|
  | `class` | closed list: `upstream_not_found`, `upstream_auth`, `upstream_rate_limited`, `upstream_error`, `upstream_unexpected`, `network`, `tls`, `egress_denied`, `integrity`, `content_refused`, `gate_refused`, `circuit_open`, `bound`, `storage`, `internal` |
  | `step` | closed list: `plan` (reading the documents that name the files), `resolve` (the host's name), `connect`, `tls` (the handshake or the certificate's verification), `request`, `status` (an answer whose status is no success), `body` (reading the body), `verify` (digest, size, media type), `gate` (the vulnerability miss gate), `store` (the object store or the database) |
  | `code` | the error code of the engine (`upstream_unreachable`, `tls_untrusted`, `upstream_integrity_mismatch`, `vulnerability_blocked`, `upstream_paced`, `upstream_pause`, …; `internal/errs/codes.go`), or one of the queue's own: `download_timeout`, `circuit_open`, `spool_busy`, `preempted`, and a bulk's `catalogue_not_offered`, `catalogue_unavailable`, `bulk_max_versions`, `bulk_max_bytes`, `bulk_stored_bytes`, `bulk_quota`, `bulk_capacity`, `bulk_tags_unlisted` ([Q-CUR-169](#q-cur-169--a-download-failure-is-said-in-the-screens-language-from-its-code-the-servers-english-sentence-folds-under-it)) |
  | `file` | the repository path of the file that failed |
  | `address` | the address asked: scheme, host, port and path; the query is dropped (a signed address of a CDN carries a credential in it) and the sentence says so |
  | `target` | the address the upstream named and Quader refused to ask, without its query: the host of `foreign_host_denied` (neither the upstream nor one of `extraHosts`) or the cleartext address of `insecure_redirect` (Q-CUR-169) |
  | `status` | the upstream's status, when an answer came |
  | `excerpt` | the first 512 bytes of a non-success answer's body as text, characters outside printable ASCII and line ends replaced by `?`; none for a body the upstream declared as binary |
  | `retryAfter` | the upstream's `Retry-After` in seconds, when it named one |
  | `headers` | the headers of a rate-limit answer that say the limit, by name: `Retry-After`, `RateLimit`, `RateLimit-Policy`, `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset` and the `X-RateLimit-` three, each at most 200 bytes; no other header is kept, since a registry's own one can name the address the limit counts ([Q-CUR-174](#q-cur-174--a-limits-failure-keeps-the-upstreams-answer-and-the-headers-of-the-limit-and-no-other)) |
  | `detail` | Quader's English sentence for a script and an administrator: what failed, where, and what helps ("The TLS certificate of `registry.example.com:443` is not trusted by this installation; add its CA to `outbound.tls.ca_file`."), never the refused address of `target`. A screen does not show it as the failure's words: it writes its own sentence from `code` and the members above, in its language, and folds `detail` under it (Q-CUR-169) |
  | `attempt`, `at` | the attempt's number and time |

  The engine tells the steps apart from what Go's transport reports: a `*net.DNSError` is `resolve`, a dial error `connect`, a TLS record
  or verification error `tls`, a timeout while the body is read `body` (`internal/proxy/classify.go` gains the step beside the code). A
  failed exchange names its own step wherever the run was; `plan`, `verify`, `gate` and `store` name failures that are no exchange's
  ([Q-CUR-81](#q-cur-81--the-step-of-a-failure-is-the-exchanges-where-an-exchange-failed)). A run that reaches the job's 30 minutes ends
  its attempt `bound`, step `body`, code `download_timeout`, and with the wait (`upstream_paced`, `preempted`) where it waits for its turn
  at that moment ([Q-CUR-83](#q-cur-83--a-probe-without-a-version-is-a-row-named-by-its-file-a-run-that-reaches-its-timeout-is-a-bound)).
- **A client's failed fetch** is recorded in the same table (Q-CUR-19), so the tab answers "why did my pull fail": a fetch of a client
  that ends with a failure of the classes above writes, at most once per repository and download per replica and minute and at most 60
  times per repository, replica and minute whatever the number of downloads that fail, one row of
  origin `client` and state `failed` per repository and download, whose `occurrences` and failure (with the file that failed last) the
  next failure updates. A download is what a person asked for ([operations-and-observability.md](operations-and-observability.md)
  R-OPS-049): the file's name and version as the format classified it, so the layers of one image that fail are one row of the image
  (its version empty, as a blob names no tag), the files of one version one row, and a file of no package a row of its own; at most
  `proxy.downloads.client_failures_per_repository` (1,000) such rows per repository, the oldest removed. A `404` of the upstream is not
  recorded (the negative cache holds it, R-REPO-028). The leader of a client's flight records it where the engine classifies the failure
  ([Q-CUR-84](#q-cur-84--a-clients-failed-fetch-is-recorded-on-the-fetchs-own-failure-once-per-flight)) and where Quader refuses what the
  upstream sent: a digest that does not match, a size limit, the format's check of the head, the body, the document or the file
  ([Q-REPO-745](repositories-and-proxy.md#q-repo-745--a-clients-fetch-that-quader-refuses-is-a-failed-download)). A request answered from
  a refusal the replica remembers (R-REPO-040) fetched nothing and records nothing.
- **Retention:** rows `done` and `cancelled` are removed `proxy.downloads.done_retention` (168 h) after they finished, rows `failed` after
  `proxy.downloads.failed_retention` (720 h), a bulk with its rows when its last row is removed; the task `remote-downloads-dispatch`
  removes them in batches of 1,000.
- A row is a download ahead of its repository: a virtual repository has no queue; a download through a virtual repository's address is
  started at the member that serves it (Q-REPO-367).

Acceptance criteria:

- Unit (`internal/proxy`, `TestR_CUR_011_TheFailureOfAnExchangeInPreciseWords`, milliseconds, about 30 transport and answer failures
  produced by `httptest`, a closed port, a resolver that answers no name, an untrusted certificate and a deadline): each maps to its
  class, step and code; the query is dropped from the address; the excerpt is cut and cleaned.
- Unit (`internal/remotecuration/queue`, milliseconds, a store in memory and a fixed clock): the order of the waiting rows, the
  per-repository bound of running rows, the backoff and `Retry-After`, the end at `max_attempts`, the bound of waiting rows, the throttle
  of a client's failures.
- Unit (`internal/remotecuration/queue`, `internal/api/v1`, milliseconds, the queue's memory store, Q-CUR-301): a start of a read whose level failed
  within the hour answers `IndexFailedError` and with `again` starts a row; the API answers it `409 index_read_failed` with the row and
  `retryAt` (`TestR_CUR_011_AReadOfTheIndexThatFailedAnswersTheNextStartForAnHour`,
  `TestR_CUR_011_AReadOfTheIndexThatFailedLatelyAnswers409WithItsRow`).
- Integration (area `npm`, `TestR_CUR_011_AFailureInItsOwnWordsAndTheRetries`, about 4 s; the test makes the waiting row due and runs the
  task through the system tasks' API instead of waiting for the backoff): the stub answers `503` twice and then `200`: the row shows `upstream_error`,
  step `status`, the stub's address without its query, status 503 and the excerpt, then `done` after the third attempt; a stub that
  answers `401` ends the row `failed` at once with `upstream_auth`.
- An upstream's rate limit. Unit (`internal/mirror`, `TestR_CUR_011_ARunOfTheQueueWaitsOutOnlyAShortRateLimit`, a fake clock): a hint of
  7 s is slept, one of 30 s ends the run with its time, five answers without a hint end it. Unit (`internal/remotecuration/queue`,
  `TestR_CUR_011_AnUpstreamsRateLimitHoldsTheQueueWithoutCountingTheAttempt`, `…ARowThatRanBeforeTheLimitDoesNotEndIt`,
  `…TheLimitsTime`, milliseconds): the attempt is not counted, nothing starts while it holds, one row asks after it, an answer in
  flight is no second wait, a pre-emption is no limit, the times. Unit (`internal/proxy/upstream`,
  `TestR_CUR_011_ARateLimitKeepsOnlyTheHeadersOfTheLimit`; `internal/proxy`, `TestR_CUR_011_TheFailureOfAnExchangeInPreciseWords`): the
  headers kept and dropped, the excerpt and address of a 429. Integration (area `npm`, `TestR_CUR_011_AnUpstreamsRateLimitHoldsTheQueue`,
  about 2 s, two tarballs of a few hundred bytes): the stub answers `429` with `Retry-After: 30`: the row waits with attempt 0 and the
  answer's words, the list answers the limit to a reader, a second row and the dispatch start nothing and ask the stub nothing; once the
  test moves the limit's time, one row completes, the limit goes, and the second runs in the place it frees.

### R-CUR-012 · The queue's API
Priority: **P1** · Covers: RMT-027

Below `/api/v1/projects/{projectKey}/repositories/{repoKey}` (tag `remote-curation`; R-CUR-005 for who):

| Method and path | What | Answers |
|---|---|---|
| `GET downloads?state=&class=&origin=&bulk=&name=&cursor=&limit=` | the rows, newest first within `waiting` and `running` first, and rows queued together (a bulk's) in the order they run ([Q-CUR-181](#q-cur-181--a-bulks-rows-are-listed-in-the-order-they-run)); `class` filters failures | `200`, cursor paging; `"counts": {"waiting", "running", "failed", "done"}`; `"limit"`: the upstream's rate limit of the queue or `null` (below) |
| `GET downloads/{id}` | one row with its failure | `200` |
| `POST downloads/{id}/retry` | a `failed` or `cancelled` row waits again with its attempts reset; a row of origin `client` becomes a download ahead of that file's version by the caller (R-CUR-010) | `200` with the row; `409 not_retryable` for another state |
| `POST downloads/retry` | `{"class"?, "bulk"?}`: every failed row of the repository that matches, at most 10,000 | `200` `{"retried": <n>}` |
| `POST downloads/{id}/cancel` | a waiting row is `cancelled`; a running row stops after its current file | `200` |
| `GET download-bulks?cursor=&limit=` | the repository's bulks, newest first, each as `GET download-bulks/{id}` answers it ([Q-CUR-168](#q-cur-168--the-tab-downloads-lists-the-repositorys-bulks-over-its-rows-a-failed-one-says-what-failed-and-starts-again)) | `200`, cursor paging |
| `GET download-bulks/{id}` | the bulk with its counters and the counts of its rows by state | `200` |
| `POST download-bulks/{id}/cancel` | stops the expansion and cancels its waiting rows | `200` |

- R-CUR-036 adds the attempt's details of R-CUR-035 to a row's failure (its exchanges, earlier attempts and stages to `GET downloads/{id}`
  alone).
- A row's representation: `{"id", "name", "version", "origin", "state", "outcome", "attempts", "maxAttempts", "nextAttemptAt",
  "startedBy": {"id", "name"} | null, "bulk", "request", "files", "stored", "present", "refused", "bytes", "failure", "createdAt",
  "startedAt", "finishedAt", "delivery", "progress", "mayAct", "refs"?, "committedAt"?}` (`delivery` as in R-CUR-009, so an examined row says it is not delivered).
  `mayAct` says whether the caller may do the act the row's state has, a cancel while it waits or runs, a retry once it failed or was
  cancelled, as R-CUR-005 decides that act; false for a done row
  ([Q-CUR-79730](#q-cur-79730--a-row-says-whether-the-caller-may-act-on-it)).
  `refs` (at most three, the kind `former` included) and `committedAt` name a version that is a commit, as the version list names it
  ([api-and-ui.md](api-and-ui.md) R-API-029, [Q-UI-128010](api-and-ui.md#q-ui-128010--a-downloads-row-names-a-models-commit-by-the-refs-and-the-date-the-api-answers-with-it));
  absent for every other format and for a commit nothing names. The row an act answers (a start, a retry, a cancel) carries
  neither. `startedBy` names a
  person to those who may set rules and to that person; to other readers it reads `{"id": null, "name": null}` with `origin`.
  `progress` is a running row's run as it goes, `{"bytes", "resumedBytes", "restarted", "waitsForTurnUntil", "total", "bytesPerSecond", "elapsedSeconds"}`
  (`total` and `bytesPerSecond` `null` while unknown; `resumedBytes`, the part of `bytes` a cut run had staged before; `restarted`, why
  such a file starts again instead, else `null`: [storage.md](storage.md) R-STOR-118). A running download that waits for its turn under the
  remote's pace says until when (`waitsForTurnUntil`, else `null`; R-REPO-3270). It is read from the running downloads' overview (R-OPS-049); `null` for any other row and for a running row whose run
  has not published its first figures ([Q-CUR-337](#q-cur-337--a-running-rows-progress-is-read-from-its-run)). The counters `files`,
  `stored` and `bytes` settle at an attempt's end. A waiting or running row keeps the failure of its last attempt: a running row's is an
  earlier attempt's ([Q-CUR-339](#q-cur-339--a-running-rows-kept-failure-is-an-earlier-attempts)).
- What the upstream wrote into a failure draws the same line
  ([Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)):

  | Failure of | `excerpt`, `headers`, `target` answered to | Every reader gets |
  |---|---|---|
  | a row, a bulk | a holder of `manage` (or the system role `admin`) and the person who started it | `class`, `step`, `code`, `file`, `status`, `retryAfter`, `detail`, `attempt`, `at` |
  | the list's `limit` (no starter) | a holder of `manage` | the same, and the limit's times |

  To another reader the three are `null` and `upstreamWithheld` is `true` where one of them was kept. `address` follows the
  configuration's consumer view: it goes to those readers and to who reads the repository's configuration (R-CUR-036, [Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)).
- A bulk's representation: `{"id", "level", "subject", "origin", "sync", "state", "bounds", "versionsFound", "versionsQueued",
  "versionsRefused", "failure", "startedBy", "createdAt", "finishedAt", "rows"}`; `bounds` is `{"maxVersions", "maxBytes", "includePrereleases", "fromVersion",
  "toVersion", "toInclusive"}`, the range's versions `null` for no bound and `toInclusive` true without an upper one (R-CUR-010,
  Q-CUR-193); `origin` is `person`, `request` (a request's examination), `allow` (Q-CUR-141) or `sync` (a run of the sync `sync`,
  R-CUR-027, whose `versionsRefused` counts the versions it left out as not delivered);
  `failure` is the expansion's, in a row's form, or the note of the bound that stopped it (class `bound`, codes `bulk_max_versions`,
  `bulk_max_bytes`, `bulk_stored_bytes`, `bulk_quota`, `bulk_capacity`, and `bulk_tags_unlisted` for an Ollama model nobody looked up,
  [formats/ollama.md](formats/ollama.md) Q-OLL-75); `rows` counts its rows by state.
- A failure's `code` and its members are what a client says the failure from; `detail` is an English sentence for a script and an
  administrator, and `target` names the address Quader refused to ask (R-CUR-011, Q-CUR-169).
- The list's `limit` ([Q-CUR-175](#q-cur-175--the-list-answers-the-limit-beside-its-counts-for-every-reader)): `{"since", "until",
  "holds", "hinted", "waits", "upstream", "failure", "accountRaisesLimit"}`, the repository's limit while it has one (R-CUR-011): `holds`
  while `until` lies ahead, `hinted` where the upstream named it, `upstream` the name of the format's preset whose address the remote has
  ("Docker Hub"), else the host of its address (to a reader the address is withheld from, the preset's name or `null`, [Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)), `failure` the last answer in a failure's form, and `accountRaisesLimit` true while that
  preset says its vendor allows a caller with an account more (today Docker Hub and Hugging Face) and the remote sends no credential,
  neither a stored one nor one the configuration of the answering replica declares ([api-and-ui.md](api-and-ui.md)
  [Q-UI-1160](api-and-ui.md#q-ui-1160--a-limit-an-account-would-lift-offers-one-to-each-reader-where-that-reader-adds-it)). Every reader of
  the queue gets it; its failure's upstream members only a holder of `manage` (above).
- The rows and bulks of a request's examination (origin `request`) are the deciders' (R-CUR-015, [Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has)): to
  another reader the list and its `counts` leave them out, and reading, retrying or cancelling one answers `404`.
- Every operation shows and acts on the entries R-CUR-005 shows the caller, and `counts` counts them; `POST downloads/retry` retries only
  those. A `409 already_queued` names the row and its state, and a `409 already_synced` the sync, only where the caller is shown it. A list
  carries `"incomplete": true` where the queue names more than 100,000 packages and the caller does not read the whole repository
  ([Q-CUR-343](#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)).
- Retry and cancel write `remote.download.retried` and `remote.download.cancelled` (R-CUR-019).

Acceptance criteria:

- Integration (area `npm`, inside `TestR_CUR_011_…`): the list filters by `class=upstream_auth`; a retry of the failed row runs again and
  writes its event; a cancel of a waiting row leaves the stub untouched; the Reader of `web` sees the rows without the starter's name.
- Unit (`internal/api/v1`, `TestR_CUR_012_WhatTheUpstreamWroteGoesToWhoManagesOrStartedIt`, microseconds, a failure of a few hundred
  bytes): a row's, a bulk's and the limit's failure for a reader, the starter and a holder of `manage`; `upstreamWithheld` false where
  nothing was kept.
- Unit (`internal/api/v1`, milliseconds): `TestR_CUR_012_A409NamesNoRowTheCallerIsNotShown`,
  `TestR_CUR_012_PastItsBoundAPartialReadersListSaysSo`, `TestR_CUR_012_ARowSaysWhetherTheCallerMayActOnIt` (`mayAct` and the answer of the
  act agree for a reader of the metadata alone, a reader of one name, a reader and a manager; no audit event).

### R-CUR-013 · A probe's background download is a row of the queue
Priority: **P1** · Covers: quader-only

The owner's decisions of 2026-11-19 (W-25) about the trigger, the platforms, the bound and every format stand
([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-065). What changes:

- The decision's step 5 inserts a row of origin `probe` (with the probe's files, document and digest, and the caller's ticket) instead of
  a job; a probe without a version (an OCI blob) is a row named by its file (Q-CUR-83); a version that has a waiting or running row starts
  nothing (`active`); "fewer than `limits.maxConcurrentFetches`" becomes the
  bound of waiting rows of R-CUR-011, and the outcome `queue_full` is counted only there.
- The run is R-CUR-011's: the switch `downloadOnProbe` still decides at the probe; a row that waits while it is turned off is `skipped`.
- **What a user sees** is the row on the tab **Downloads** (R-CUR-018), with its counters and its failure, instead of a job on the jobs
  page that only `settings:read` holders saw.
- The metric `quader_remote_background_downloads_total{format,outcome}` gives way to `quader_remote_downloads_total{repo,origin,outcome}`
  (R-CUR-019): the queue is a repository's, and the label `repo` is capped by R-OPS-007.

Acceptance criteria:

- The integration cases of R-REPO-065 (`TestR_REPO_065_*`) run unchanged against the row and its run; one more
  assertion reads the row of origin `probe` with its counters.

### R-CUR-014 · Fetched for examination, not delivered
Priority: **P1** · Covers: SEC-007

The owner's words of 13:01: a Maintainer fetches one version or every version of a library so that Quader examines it, without making
it deliverable.

- **A download ahead does not depend on the rules.** It stores a version whatever the rules say; the scans run on what it stores as on any
  stored item, because every scan starts at the item store's commit, whatever stored the item (`internal/app/wire_formats.go`, the
  malware hook, the vulnerability hooks, the image scan's wake-up and the signature recording); the content is not served until a rule
  delivers it (R-CUR-003). "Stored, examined, not delivered" is the state of such a version.
- **What each gate does to an examination fetch** (Q-CUR-21):
  - **The vulnerability miss gate** (R-VULN-015 "Remote miss", `internal/proxy/fill.go`) keeps refusing a fill of a version it knows as
    malicious, blocked in triage, or in scope with incomplete data under `onMissingData: block`: the verdict is the examination's answer,
    and known-malicious content is not brought in to look at. The row ends `done` with `outcome: refused` when every file was refused, or
    the file counts in `refused`, and the failure names the step `gate`, the code `vulnerability_blocked` and the gate's own text.
  - **A fill without a client is no download.** The miss gate's refusal of such a fill (a mirror's pass, a download ahead) is not counted
    in `quader_vuln_downloads_blocked_total` and writes no `vulnerability.download_blocked`: today both are written for it
    (`internal/vuln/enforce/enforce.go`, `Refuse`, called from `Fill`), which counts system work as refused downloads. The refusal is the
    fill's outcome, in the queue row or the mirror's pass counters ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015, a
    sentence added; Q-CUR-22).
  - **The malware gate and the signature gate** never refuse a fill and judge downloads only (R-MAL-013, R-SIG-077): unchanged. A
    background fill has no client, so nothing is held (R-MAL-015). A blob stored for examination is scanned at the priority `new`.
- **What a verdict says, per format** (Q-CUR-21):

  | Format | Before any fetch | After the fetch | Never |
  |---|---|---|---|
  | npm, NuGet | the vulnerability verdict by name and version, through `upstream/vulnerabilities` (R-CUR-009), while the remote's upstream is in scope (R-VULN-010) | malware; signatures (npm's registry signature and attestations, NuGet's embedded signature) | — |
  | OCI | — | the image's vulnerabilities once the platforms of `oci.platforms` are stored (R-VULN-042); malware per blob; signatures (fetched by `signature-fetch`, R-SIG-026) | the platforms outside the list |
  | Debian | — | malware | vulnerabilities (no analysis, `not_covered`, R-VULN-001); signatures (only the release is signed, R-SIG-061) |
  | Ansible Galaxy | — | malware; the signatures in the version document | vulnerabilities (`not_covered`) |

  The screens show a verdict that cannot exist as that sentence ("Debian packages are not analysed for vulnerabilities"), never as an
  empty cell.
- **What a malware find does to such an item.** It is kept, as every infected item is ("Nothing is deleted", R-MAL-002), with its verdict
  visible to whoever reads the repository; the repository's retention of what is not delivered removes it (R-CUR-016). An allow does not
  make it downloadable: the malware gate refuses it until an instance auditor releases it (R-MAL-021).
- **Two acts, shown apart** (Q-CUR-11). For a version, the screens say which holds it back: "Not allowed in this repository" (the
  rules; the action **Allow** for those who may set rules) and, separately, each gate that refuses it ("Malware found", "Blocked:
  vulnerability", "Signature not verified"; lifted only by a release or a triage of the holders of `vulnerabilities:triage`, who are
  named). An allowed version a gate refuses reads "Allowed; refused by the malware gate", so it does not look like a defect of the rules.
- **Who sees the findings:** whoever reads the repository sees a stored version's findings, malware verdict and signatures
  (R-VULN-019, R-MAL-022, R-SIG-034); a Maintainer who holds no triage capability sees everything needed to decide and may rescan
  (`manage`, R-VULN-011); the security dashboard stays the auditors'.
- **The listing.** A version a remote stores and its rules do not deliver is listed by R-API-081 like every stored version, with
  `available: false` and `unavailableReason` (`blocked`, `notAllowed`) in its repository entry (`PackageVersionRepository`,
  [api-and-ui.md](api-and-ui.md) R-API-081, the member that a disabled repository already sets); no install command and no **Download**
  are offered through that repository (Q-CUR-26). What a request's examination stored is the exception: a reader who does not decide
  does not see it before a decision (R-CUR-015, [Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has)).
- **Not a download:** a fetch for examination writes no download statistics and no usage download; whoever downloads the stored file
  through a gate that lets it through counts one, as always.

Acceptance criteria:

- Integration (area `npm`, `TestR_CUR_014_…`, about 3 s, the stub's corpus and the test `MAL-` record): in mode `onlyAllowed` the
  Maintainer downloads `@acme/a@1.0.0` ahead: it is stored, its malware row exists at priority `new`, the package API lists it with
  `available: false` and `notAllowed`, a client's request answers `403 not_allowed_in_repository`; an allow serves it without an upstream
  request; a download ahead of `quader-test-mal@1.0.0` ends `refused` with step `gate`, nothing is stored, and
  `quader_vuln_downloads_blocked_total` is unchanged.

### R-CUR-015 · Requests for an allow
Priority: **P1** · Covers: SEC-029

The owner's words of 12:57: in a repository that delivers only what is allowed, a user who may not allow asks for a package or a package
and version; those who may allow see the requests in that repository, set apart; an allow by one of them starts the download.

```sql
CREATE TABLE remote_delivery_requests (
  id              uuid        PRIMARY KEY,                          -- UUIDv7
  repo_id         bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 1024),
  version         text        NULL CHECK (char_length(version) BETWEEN 1 AND 256), -- NULL: the package, future versions included
  state           text        NOT NULL CHECK (state IN ('open', 'allowed', 'declined', 'withdrawn')),
  askers          integer     NOT NULL DEFAULT 0,                   -- people who asked and did not withdraw
  refusals        bigint      NOT NULL DEFAULT 0,                   -- refusals of clients counted in it (R-CUR-004)
  first_at        timestamptz NOT NULL DEFAULT now(),
  last_at         timestamptz NOT NULL DEFAULT now(),
  decided_by      uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
  decided_at      timestamptz NULL,
  decline_reason  text        NULL CHECK (char_length(decline_reason) BETWEEN 1 AND 1000),
  examination_refused text    NULL CHECK (examination_refused IN ('guarded', 'budget', 'upstreamLimit', 'blocked', 'queueFull'))
                                                                    -- why the examination did not start, a code (Q-CUR-284)
);
CREATE UNIQUE INDEX remote_delivery_requests_open
  ON remote_delivery_requests (repo_id, name, coalesce(version, '')) WHERE state = 'open';
CREATE INDEX remote_delivery_requests_list ON remote_delivery_requests (repo_id, state, last_at DESC, id);

CREATE TABLE remote_delivery_request_askers (
  request_id  uuid        NOT NULL REFERENCES remote_delivery_requests (id) ON DELETE CASCADE,
  principal   uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
  note        text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
  asked_at    timestamptz NOT NULL DEFAULT now(),
  withdrawn   boolean     NOT NULL DEFAULT false,
  PRIMARY KEY (request_id, principal)
);
-- A person's own entries (mine=true) and the bound of open entries per person: the key leads with the request.
CREATE INDEX remote_delivery_request_askers_principal ON remote_delivery_request_askers (principal, request_id);
```

- **One entry per subject.** The same package (or package and version) asked by several people is one open entry with every asker
  and its count; what clients asked for and the rules refused counts in the entry of the same subject (`refusals`, R-CUR-004), so a
  subject that only clients asked for is an entry with no asker. The list tells them apart: "asked by 3 people", "refused to clients 214
  times", or both (the owner's addition of the development agent, T-24 item 5).
- **Asking** (`POST delivery-requests`, `{"name", "version"?, "note"?}`): the caller may not set rules and may read the artifact of
  the name and version asked for, decided before the rules, the guard and the upstream are asked: a name he may not read answers `404` like
  a missing one, and `content:metadata-read` alone asks for nothing
  ([Q-CUR-36950](#q-cur-36950--an-ask-needs-read-of-the-artifact-it-asks-for)). A subject the rules deliver answers
  `409 already_delivered`. An ask tells the asker no more of the upstream than the asker's own lookup
  (R-CUR-009, [Q-CUR-282](#q-cur-282--a-readers-ask-asks-the-upstream-nothing-the-deciders-allow-checks-the-name)):

  | Mode, name | The upstream is asked | Answer for a name the upstream lacks |
  |---|---|---|
  | `onlyAllowed`, any name | nothing | `201`, as for any well-formed name |
  | any mode, a name the search guard withholds (R-CUR-008) | nothing, and no examination | `201` |
  | `allExceptBlocked`, any other subject (a blocked version) | the catalogue's lookup, as the reader's own | `404 catalogue_not_found` |

  At most `proxy.delivery.open_requests_per_person` (20) open entries per person and repository (`429 too_many_requests`); asks and
  withdrawals are writes of the API's class `write` (R-API-016). In mode `allExceptBlocked` the same act asks for a blocked package or
  version: one mechanism.
- **Examination at once** (Q-CUR-23): with the repository's `remote.delivery.examineOnRequest` on (the default), a new entry starts a
  download ahead of origin `request` (R-CUR-010): the version asked for, or of a package the newest version that is no prerelease
  (`proxy.delivery.examine_versions_per_request`, 1), charged to the asker. A refusal starts nothing and the entry says why by a code
  (`examinationRefused`, [Q-CUR-284](#q-cur-284--a-refused-examination-is-stored-as-a-code)): `budget` (a download limit of the asker),
  `upstreamLimit` (the remote's upstream limit), `blocked` (the asker is refused for a while after too many refusals), `queueFull` (the
  repository's download queue), and `guarded` for a name the search guard withholds, which a reader's ask does not send to the upstream.
  The tab says each in the reader's language ([api-and-ui.md](api-and-ui.md) Q-UI-2154). A second asker starts nothing more. The newest versions of a package are named by the worker that expands a bulk of them (Q-CUR-141), whose
  rows carry the origin `request`, the entry and the asker's charge. What the examination finds tells what the upstream has, so it is
  the deciders' alone ([Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has), below).
- **Who sees them:** those who may set rules see every entry of the repository; the tab **Upstream** shows the count of open entries in
  its label and lists them first, set apart (R-CUR-018); an asker sees the entries they asked in, with the state and the reason of a
  decline.
- **The examination is the deciders'** ([Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has)). Those who decide (`manage` on the repository or the system role `admin`,
  R-CUR-005) see an entry's examination, what it stored and its verdicts. Anyone else, the asker included, learns nothing of it before a
  decision:

  | Where | What a reader who does not decide gets |
  |---|---|
  | an entry (the ask's answer, the list) | `examination` null, `examined` `[]`, `examinationRefused` null in every state; the tab reads "Waiting for a decision" |
  | the queue (R-CUR-012) | rows and bulks of origin `request` neither listed nor counted; one of them read, retried or cancelled answers `404` |
  | the tab **Upstream** (R-CUR-009) | the stored versions and verdicts of a hit and of a lookup leave out what the examination stored; its rows are not `queued` |
  | the packages API and the package page (R-API-081) | an examined version not listed; a package with no delivered version not found: its page, its versions in every order and behind any cursor, and its images answer the `404` of a name that is not stored ([Q-CUR-123680](#q-cur-123680--a-package-withheld-whole-is-answered-like-a-missing-one)) |
  | the suggestions of the search field (R-API-061) | a package with no delivered version not suggested; another marked by its delivered versions |
  | the files view, its search, a download through the API (R-API-025, R-UI-010) | the examined files, and of an image or a model what no delivered tag holds, not listed and answered `404`; a folder that holds nothing else not listed |
  | the findings lists, their counts, badges and export, a search hit's grade ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-019) | a finding of a withheld version (of an image, of the manifests no delivered tag holds) neither listed nor counted; read alone it answers `404` |
  | the malware finds and a blob's status ([malware-scanning.md](malware-scanning.md) R-MAL-022), the signature findings, the refused downloads, the gate's preview and releases, a signature's original ([signatures.md](signatures.md) R-SIG-034, R-SIG-038, R-SIG-072, R-SIG-073) | the file of a withheld version, and of an image or a model what no delivered tag holds, neither listed nor counted; content held only by such files answers `404` |
  | the last failure on the image scanning's page ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-053) | of an image that waits the code, the attempts and the time alone |

  What is withheld is what an open entry with an asker, or a request's examination row, names and the rules do not deliver: of its name
  every stored version that is not delivered (also one its examination is still writing), and the package itself while none of its
  versions is delivered. An allow delivers it and it shows; a decline discards it. A download ahead by a person (origin `person`,
  R-CUR-014) stays visible as before. Of an image and a model, whose manifests and blobs name no tag, what no delivered tag holds is
  withheld too ([Q-CUR-108150](#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)).
- **Allow** (`POST delivery-requests/{id}/allow`, `{"as": "asked" | "package", "downloadEveryVersion": false, "note"?}`): writes the rule of
  the subject (`allow`, `request_id` set; `as: package` widens a version's entry to its package), sets the entry `allowed`, and starts the
  download at once: nothing more where the examination stored the version (it is delivered from that moment), else a row of origin `allow`
  of the version asked for (of a package, a bulk of its newest version that is no prerelease, Q-CUR-141), and with `downloadEveryVersion` a
  bulk of the package (R-CUR-010). A row of the examination that failed or was cancelled is started again; one that waits runs as it is.
  "An allow starts the download" holds in every case. An entry that is not open answers `409 conflict`. Where the examination stored no
  version, the allow first looks the subject up at the upstream (the package for `as: package`), as the decider's explicit act; a subject
  the upstream lacks answers `404 catalogue_not_found` ("… Nothing was allowed.") and writes nothing (Q-CUR-282).
- **Decline** (`POST delivery-requests/{id}/decline`, `{"reason", "discard": true}`): a reason of 1 to 1,000 characters; the entry is
  `declined`; its examination's waiting rows and expanding bulk are cancelled; with `discard` (the default) what was stored for its
  examination is discarded (R-CUR-016, Q-CUR-143). Later refusals of clients count in the declined entry; a person's new ask opens a new
  entry.
- **Withdraw** (`POST delivery-requests/{id}/withdraw`): an asker leaves the entry; an entry with no asker and no refusal in
  `proxy.delivery.request_retention` (720 h) is removed by the task of R-CUR-016. At most `proxy.delivery.max_client_entries` (10,000)
  entries without an asker per repository: a client that is refused many names in mode `onlyAllowed` cannot grow the list without end;
  the entry with the oldest last refusal goes first.
- **The list** (`GET delivery-requests?state=&origin=person|client&mine=&cursor=`): `{"id", "name", "version", "state", "askers": [{"id",
  "name", "note", "askedAt"}] (names only for those who may set rules and for the asker themselves), "askerCount", "refusals", "firstAt",
  "lastAt", "examination": <queue row>, "examined": [{"version", "fetchedAt", "files"}], "examinationRefused", "decidedBy", "decidedAt",
  "declineReason"}`. A caller without `manage` sees only the entries it asks in, without their examination (above). The verdicts of an examined version are the stored
  version's, read where every stored version's are (R-API-081; Q-CUR-146).
- **Audit:** `remote.request.created`, `remote.request.allowed`, `remote.request.declined`, `remote.request.withdrawn`, transactional and
  webhook events (R-OPS-037), so an installation can tell people outside the page; Quader sends no mail of its own.

Acceptance criteria:

- Integration (area `npm`, `TestR_CUR_015_…`, about 4 s): the Developer of `web` asks for `@acme/b`; its newest version is downloaded for
  examination, charged to the Developer; the Maintainer's list shows the entry with one asker and, after a client's refused `npm view`,
  `refusals: 1`; the Maintainer allows it: the rule exists, the entry is `allowed`, a client fetches the tarball without an upstream
  request; a second entry is declined with a reason and its examined tarball is gone; the Developer reads both states. The Developer's
  asks for a blocked name and for one the stub lacks answer `201`, the blocked one not examined and never asked of the stub; the
  Maintainer's allow of the missing one answers `404 catalogue_not_found` and leaves the entry open without a rule. While the first entry
  waits, the Developer's entry has no examination and the Developer's package lookup of `@acme/b` answers `404`.
- Unit (`internal/remotecuration/requests`, `TestR_CUR_015_AnAskNeedsReadOfWhatItAsksFor`, microseconds, a stub catalogue): a refused read is
  the answer for a blocked version, a delivered name and a guarded one alike, and the upstream is not asked.
- Unit (`internal/remotecuration/requests`, `TestR_CUR_015_AnAskTellsTheAskerNoMoreOfTheUpstreamThanALookup`,
  `TestR_CUR_015_AnAllowOfASubjectTheUpstreamLacksAllowsNothing`, microseconds, a stub catalogue that fails the test when asked for a
  reader's ask): each row of the table above; an allow looks up only an open entry its examination stored nothing of. Unit
  (`internal/remotecuration/catalogue`, `TestR_CUR_015_AnAskIsGuardedAsALookup`): the guard of an ask asks the name's levels.
- Unit, microseconds each, of what each kind of caller sees: `TestR_CUR_015_WhatARequestsExaminationWithholds`
  (`internal/remotecuration`: the versions, the package and the folders withheld), `TestR_CUR_015_TheExaminationIsTheDecidersAlone`
  (`internal/api/v1`: an entry's examination for the decider, the asker and another reader in each state, the queue's rows and bulks,
  the tab's stored versions), `TestR_CUR_015_ThePackageViewWithholdsWhatAnExaminationStored` (`internal/packages/view`) and
  `TestR_CUR_015_TheFilesViewWithholdsWhatAnExaminationStored` (`internal/files`), `TestR_VULN_019_TheFindingsOfAnExaminationAreTheDecidersAlone`
  (`internal/vuln/report`: the scope's withheld rows and packages per kind of caller); integration (area `vulnapi`, the same name, about
  4 s, three findings of three versions): a reader's list, detail, summary, export and package views leave out the findings of a
  request's examination, a decider and an administrator see them.
- Unit (`internal/remotecuration/requests`, `TestR_CUR_015_ARefusedExaminationIsStoredAsACode`, microseconds): each refusal's code;
  `TestR_UI_214_EveryCodeASentenceStandsForIsInTheAPIsEnum` (`internal/api/v1`): each is a value of the API's enum. The integration test
  of area `npm` reads `guarded` on the guarded ask's entry; its stack's OSV source is off, so it holds no finding to assert on.

### R-CUR-016 · What was fetched for examination is not kept for ever
Priority: **P1** · Covers: quader-only

A remote keeps an unused cached item unless its `remote.cache.unusedRetentionHours` is above 0 (R-STOR-045, 0 by default, D11), so
content fetched for examination would stay for ever. Content that was delivered
when it was stored and that a rule refuses later is not examination: it stays stored and is not served, as a cached item a rule refuses
always did (R-CUR-003); a discard or R-STOR-045 removes it.

```sql
CREATE TABLE remote_examinations (
  repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name        text        NOT NULL,
  version     text        NOT NULL,
  fetched_at  timestamptz NOT NULL DEFAULT now(),
  request_id  uuid        NULL REFERENCES remote_delivery_requests (id) ON DELETE SET NULL,
  files       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(files) <= 20000), -- the paths its runs stored or found (Q-CUR-140)
  PRIMARY KEY (repo_id, name, version)
);
CREATE INDEX remote_examinations_age ON remote_examinations (fetched_at);
```

- **What is examination.** A run of the queue that stores a file of a package's version that the rules do not deliver at that moment
  writes the version's row (once; a later run keeps `fetched_at` and adds the files it found) with the paths of the files the run stored or
  found (Q-CUR-140); a document it stores (a Debian index that **Read the index** reads, R-DEB-036) is none. The row goes when the rules
  come to deliver the version (the write of an allowing rule, or the removal of a block, deletes the rows of its subject that the rules
  then deliver; a widening the write does not see, such as the mode, is caught by the task below, Q-CUR-142), at a discard and at the
  removal below.
- **Discard** (`POST examinations/discard`, `{"name", "version"?}`, those who may set rules): removes the stored files of the versions
  of the subject that the rules do not deliver, as an eviction (R-AUTHZ-006 `delete` on a remote), with their rows, and writes
  `remote.examination.discarded`, flagged `journal: revocation`, so a restore removes them again (replay: evict what is stored of the
  subject and still not delivered; nothing else; the replay makes the subject's rows due and queues a run of the task below, Q-CUR-144).
  A delivered version is never discarded (`409 delivered`). The files of a version are those its examination row names and the items
  the package rows link to it, each kept when the format classifies it as a file of that package and version. A file its examination
  recorded that belongs to the package and to no version (an image's manifest and layers, named by digest) goes with it when the format
  says only the examination fetched it: for OCI, a manifest no remaining tag entry of the name reaches and no manifest that stays lists,
  a layer only such manifests reference, neither downloaded by a client (H-1842 closed on 2026-12-05, the data port's
  `ExaminationLeftovers`). The answer is `{"versions", "files"}`.
- **Removal after a time without a decision:** the task `remote-examination-cleanup` (daily, `0 4 * * *`, R-OPS-019) removes the stored
  files of every version whose examination row is older than the repository's `remote.delivery.examinedRetentionDays` (30 by default, 1
  to 365) and that the rules still do not deliver. It writes the same event with the actor `system:examination-cleanup`, in batches of
  1,000, each version in a transaction of its own so that a run that stops keeps what it did. The removing transaction shares the lock of
  the repository's settings and holds the examination row, so a longer time, a changed mode or an allow that was saved before it holds for
  it; a version whose repository's rules changed since the run read them is left to the next run
  ([Q-ARCH-114060](architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)). It also drops the rows of versions the rules
  deliver now without removing anything (Q-CUR-142), and removes the request entries without an asker after
  `proxy.delivery.request_retention` (R-CUR-015). It removes content, so it is mutating: it does not run in read-only maintenance mode
  (R-OPS-024). While deletions are paused ([ha-and-helm.md](ha-and-helm.md) R-HA-025) the run removes nothing and ends with `paused`; the
  discards a restore replayed wait for the end of the pause.
- **With R-STOR-045 (built on 2026-12-05):** its task leaves a file an examination row names to this rule, and counts the last use of a
  file from the latest of its last download, its storing and the creation of the repository's newest allowing rule, so an allow is a use
  and an examined file that waited for its decision is not removed just after it. The newest allow of the repository stands for the rule
  that delivers the file: coarser, it removes less.
- What removal does to the scans' state follows their own rules: findings resolve `version_removed`, the malware row goes with the next
  orphan sweep (R-VULN-011, R-MAL-004).

Acceptance criteria:

- Integration (area `npm`, `TestR_CUR_016_…`, about 2 s, a test clock): an examined version older than the days is removed by the task and
  its event recorded; a delivered one stays; a discard records the journal entry, and its replay unit evicts a restored copy.
- Integration (area `cleanup`, `TestR_CUR_016_TheRemovalGoesByWhatIsStored`): the run keeps a version whose stored days, mode or examination
  row say so when it removes.

### R-CUR-017 · Future versions, and the mirror
Priority: **P1** · Covers: quader-only

- **Allowing future versions** is a `package` rule (or a `section` rule): a version the upstream publishes later is delivered when a
  client asks, without anybody's act.
- **Keeping them fetched** is what the mirror mode does ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-050 to
  R-REPO-058): its passes discover new versions and store them before a client asks. There is no second mechanism: no per-package
  "keep fetched" flag (Q-CUR-25).
- **The mirror's scope** is `remote.mirror.include`, a list of name patterns of R-AUTHZ-005 (at most 100), a member of `remote.mirror`,
  which only `repositories:write-config` sets and which a project's Owner keeps as stored (Q-REPO-142); empty means "everything the rules
  deliver". A pass stores what both admit: a name the scope covers and the rules deliver, a version the rules deliver. The `names` method
  takes the scope's patterns without a wildcard as exact names (as it took the include patterns), and in mode `onlyAllowed` also the
  names of the `package` rules with `allow` and of the `version` rules, so an allow-list is mirrored by naming it. A change of the rules
  that widens what is delivered makes the next pass full (the state's fingerprint covers the scope and the rules' revision).
- **The bound of a well-known upstream** (R-REPO-052) is met by a scope of `remote.mirror.include` that passes today's bound rule
  (`discover.LiteralPrefix`) or by `remote.mirror.maxBytes`; the rules alone are no bound, because a Maintainer can allow `**`. The
  bound is checked when a pass starts as well as when the mirror is saved: a stored mirror without it does not run and its status reads
  `unbounded` (Q-CUR-43).
- Q-REPO-193 freezes for an Owner the scope, the URL and the extra hosts of a mirror; the include and exclude patterns leave that rule with
  the patterns of a remote. A Maintainer's rules widen a mirror only within the scope an administrator set.

Acceptance criteria:

- Integration (area `mirror`, the npm stub, `TestR_CUR_017_…`, about 3 s): a mirror with `remote.mirror.include: ["@acme/*"]` and mode
  `onlyAllowed` with `package @acme/a allow` stores `@acme/a` only; adding `package @acme/b allow` makes the next pass full and stores
  `@acme/b`; a version the stub publishes after a complete pass is stored by the next incremental pass.

### R-CUR-018 · The screens
Priority: **P1** · Covers: ART-044, SEC-037

The owner's word of 12:38: "Hier will ich also einen Reiter", and a second one for the queue (Q-CUR-1). The style is R-UI-067's and the
style guide's; every screen is rendered in both schemes, wide and narrow, with realistic data before it lands (rule 11).

- **Tabs on a remote repository's page** (R-UI-052 changed, Q-CUR-1): under the header a tab strip (`tab-nav`, links with
  `aria-current="page"`, as the page **System status** has, R-UI-164) with **Packages** (**Images** for OCI; the content as today), **Upstream**
  and **Downloads**, each with its address: `…/repositories/{key}`, `…/repositories/{key}/upstream`, `…/repositories/{key}/downloads`;
  the document title and the breadcrumb end with the tab. **Details** follows them, the last tab of every repository's page that has
  details ([Q-UI-1067](api-and-ui.md#q-ui-1067--details-is-the-last-tab-of-a-repositorys-page-not-a-section-under-its-list)). A local or
  virtual repository has no **Upstream** and no **Downloads**, and the address of its tab Downloads (and of its tab Upstream) leads to its
  content. A remote of a format without package names has both, its tab Downloads with the queue alone
  ([Q-UI-2021](api-and-ui.md#q-ui-2021--the-tab-downloads-of-a-remote-without-package-names-holds-the-queue-alone)). A tab's filters stay in
  its address. A visitor without a session, whom
  the catalogue and the queue do not answer, sees neither **Upstream** nor **Downloads**, and no strip where **Details** is not there
  either, because one tab is no strip
  ([Q-CUR-150](#q-cur-150--the-strip-holds-the-content-upstream-and-downloads-for-every-signed-in-reader-the-strip-counts-the-open-requests-itself), which replaces
  Q-CUR-130). The label **Upstream** carries the count of open requests for those who may set rules (`Upstream 3`); **Downloads** the count
  of failed rows when there are any (`Downloads · 2 failed`).
- **The tab Upstream** (`…/upstream`):
  - At the top, one line about the mode: "Delivers everything except what is blocked." or "Delivers only what is allowed.", with
    **Change** to the setting for those who may set the configuration, and for those who may set rules **Rules (n)**, which opens the
    rule list.
  - For those who may set rules and while open entries exist, the section **Requests** first, set apart (a bordered panel with its count):
    each entry's subject, who asked or how often clients were refused, the examination's state and verdicts or "Not examined:" with
    the sentence of its refusal's code (Q-CUR-284, [api-and-ui.md](api-and-ui.md) Q-UI-2154), and **Allow** and **Decline**; an asker sees **Your requests** in the same place, an open one as "Waiting for a decision" and nothing of its
    examination (R-CUR-015, [api-and-ui.md](api-and-ui.md) Q-UI-2152).
  - The search: a field as wide as a name, the toggle **Names only** where the format has it (Debian), and under it one sentence in the
    screen's language of what a person can type and find, by the code `searchHint` ("Search for an image name, for example nginx;
    official images are under library/<name>."); where the capability is `none`, the field becomes **Look up by name** and the sentence
    says why and what to enter instead ("ghcr.io offers no search; enter an image's full name, for example stefanprodan/podinfo.").
    The sentences per code are [Q-CUR-166](#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)'s.
    Where the capability is `none`, the sentence is followed by the links to the provider's own search, and under the field the
    disclosure **How to find a package's name** is closed by default (R-CUR-029).
  - Where the format has levels, a level bar beside the results (the breadcrumb of the level, its children as a list); for Debian the
    suites the remote knows, the components and architectures the release names, each one whose index is not read yet marked "not read
    yet" with its own **Read the index** (a download ahead of the index documents, R-DEB-036, Q-CUR-272).
  - The results: one row per package: name (wrapping inside itself), the upstream's description (two lines at most, the rest under **Show more**, [R-UI-275](api-and-ui.md#r-ui-275--a-lists-description-is-bounded-and-opens-downward-and-the-name-takes-only-the-room-the-other-columns-leave)), the latest version, the
    state as a badge (**Allowed**, **Blocked**, **Not allowed**, **Requested**), **Stored** with the count of stored versions.
  - A package opened (in place, as the content list's rows open, `collapse-region`): its versions, newest first, paged by 100 with
    **Load more** and a filter field for the version; per version its published time, size (or "size not told by the upstream"), flags,
    the delivery state, stored or not, the verdicts (with the sentence of a verdict that cannot exist), a queued download's state; the
    actions per version and per package: **Download** (into the cache; for an examination **Download for examination**), the
    switch between allowed and blocked (R-CUR-024), **Request** (for a reader), and on the package **Download every version…** (opens the preview) and
    the package's switch (future versions included).
  - States: no result ("No package of the upstream matches “…”."), the upstream down ("The upstream is assumed offline until 10:42; Quader
    retries then." with the circuit's time), the budget used up ("The upstream catalogue's budget of this repository is used up; try again
    in 40 s."), a document too large ("This package's document is larger than 64 MiB; Quader does not read it for browsing."), a format
    without search, a long name, a package with thousands of versions (the filter and the paging; "Showing 100 of 3,893"), a reader in mode
    `onlyAllowed` ("14 hits are not allowed in this repository; look a package up by its exact name to ask for it."), and per `note` code
    one sentence in the reader's language: a search the guard kept ("The search was not sent to the upstream: a word of it names what
    this repository keeps away from its upstream.", with "Nothing was searched."), a level ("This level was not asked of the upstream: …
    The list shows what the repository holds of it."), a package ("This name was not looked up at the upstream, because this repository
    keeps it away from its upstream. The versions are those the repository holds.") and a package a reader may not see ("This package is
    not allowed in this repository. Its versions at the upstream are shown to those who decide what it delivers; you can request it.",
    with **Request** and no version table)
    ([Q-CUR-281](#q-cur-281--the-explicit-act-passes-the-guard-and-the-notes-are-codes), [api-and-ui.md](api-and-ui.md) Q-UI-2142).
  - **As built (R5b).** The line about the mode with **Change** (to `…/settings#delivery`, which opens the section **Delivery**) for
    those who may set the configuration, and **Rules** with the count as a badge for those who may read the rules. The requests panel
    under it ([Q-CUR-153](#q-cur-153--the-requests-panel-answers-by-a-rows-menu-and-dialogs-the-rule-list-is-a-dialog-that-adds-sub-sections)).
    One field for the search and the lookup: **Search** and **Look up by exact name** where the upstream answers a search (by itself or
    over Quader's index, with **Names only** for Debian), **Look up** alone where it does not, with the upstream's sentence under the field;
    the address carries `q`, `name`, `level` and `namesOnly`, so the refusal's link of R-CUR-004 (`?name=`) opens the package
    ([Q-CUR-151](#q-cur-151--one-field-searches-and-looks-up-the-address-holds-the-query-the-levels-are-a-breadcrumb-and-links)). The
    levels: a breadcrumb under **Upstream** and the children as links; a root that lists nothing (an npm scope, a Docker Hub namespace,
    Q-CUR-63) offers a field named by the level's kind to enter one by its name; a level the upstream does not have says so by its kind
    ("Docker Hub has no namespace “guided-traffic”."), with the rule its name breaks ("Docker Hub allows only lowercase letters and
    digits in this name, no “-”.") and **Did you mean “guidedtraffic”?** as a link where the upstream has the name the rule makes
    ([Q-CUR-165](#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it));
    **Download this sub-section…** at a level that lists
    packages, for those who decide. The results: **Package** (name, the description cut at two lines with **Show more** under it, R-UI-275),
    **Latest** (what the upstream's search names: an npm registry's search can lag its documents, so for a while it differs from the
    badge `latest` of the opened package, which is the document's; a level's rows of an npm scope have none), **State** (**Allowed**,
    **Delivered**, **Blocked**, **Not allowed**, **Requested**), **Cache** (**Stored** where the repository holds a version: the API answers
    no count, Q-CUR-61). A package opens in place: its head says only what no row above it shows
    ([Q-UI-1192](api-and-ui.md#q-ui-1192--an-opened-upstream-package-says-its-state-once-the-row-shows-the-badge-the-head-the-rule)): opened
    in a row, the rule that decided where one did ("Rule: @gitlab/*"), the row's **State** being the badge; looked up by name, its
    description and its state with the rule. Then **Download every version…** at the left and the package's switch at the right (R-CUR-024)
    for those who decide, **Request every version** for a reader; **Filter versions** (**Filter commits** for a model, **Filter versions
    and npm tags** for a package with tags: the filter also finds a version by the name of a tag that points at it, on any page,
    [Q-CUR-182](#q-cur-182--the-version-filter-of-the-catalogue-finds-a-version-by-the-name-of-its-tag)) and "Showing 100 of 3,893" with
    **Load more**; per version **Version** (with its flags and the npm tags that name it as badges, `latest` first, at most three and "+N
    more", each saying what it is in its tooltip,
    [Q-UI-1190](api-and-ui.md#q-ui-1190--an-npm-tag-is-a-badge-on-the-row-of-the-version-it-names-with-a-tooltip-that-says-what-it-is),
    [Q-UI-1191](api-and-ui.md#q-ui-1191--a-version-shows-three-tags-and-n-more-whose-tooltip-names-the-others); a model's formats, **GGUF**
    and **MLX**, as badges; the published time and an image's platforms under it), **Size** (exact, "about" where the upstream rounded it,
    "unpacked" under npm's; a dash whose tooltip says that the upstream does not tell it), **Delivery** (the switch for those who decide,
    the badge, the rule that decided under it; a reader's **Request**), **Cache** (**Stored**, **Stored for examination** with **Discard**,
    **Waiting**, **Running**, **Failed** with its cause, **Not stored**, and the verdicts under it), and at the row's end the button of the
    download into the cache, a table from 1,024 px on
    ([Q-CUR-157](#q-cur-157--a-packages-versions-are-three-columns-the-facts-under-the-version-the-rule-under-the-delivery-the-verdicts-under-the-cache)
    as revised by [Q-CUR-201](#q-cur-201--a-versions-acts-stand-where-their-state-stands) and
    [Q-CUR-305](#q-cur-305--a-versions-size-is-a-column-and-its-download-a-button-at-the-rows-end)). In a row of the results the column
    **State** holds the package's switch beside its badge for those who decide. The catalogue's states are sentences in a warning line
    ([Q-CUR-155](#q-cur-155--the-catalogues-own-states-are-sentences-of-the-screen-the-upstreams-own-sentences-stand-as-the-upstream-wrote-them)).
- **The preview of a bulk** (a dialog): **Once** or **Keep in sync** first (R-CUR-027; with a sync chosen the sentence of the
  repository's interval and that a sync stores only what the rules deliver, the **First run**'s count, and instead of a set-up the
  sentence that the package is not delivered or kept in sync already; the start button reads **Keep in sync**); what will be fetched
  (versions, packages, bytes, "size of 12 versions not told by the upstream;
  the bound of 100 GiB stops the download when it is reached"), what is stored already, how much is not delivered (fetched for
  examination), how many tags a range left out because they name no version, the bounds as fields with their values, **Start
  download**. A package's preview has **From version** and **Up to version** with **included** or **below it** above the other bounds
  (R-CUR-010, [Q-CUR-194](#q-cur-194--the-preview-offers-the-opened-packages-versions-for-the-two-bounds-and-takes-any-version-typed)):
  an empty field is no bound and says which end it leaves open ("The oldest", "The newest"); the fields offer the versions the opened
  package lists and take any version typed; a changed bound is previewed again, its load in the place of the counts (R-UI-217), and
  nothing starts or is saved before it answered; a bound the server refuses is said under its field and the whole answer stands in the
  error notice (R-UI-216). A bulk's line on the tab Downloads says its range ("From 5.0.0 up to 5.4.7",
  "Below 3.0.0", Q-CUR-193), and **Start again** asks for the same range.
- **The rule list** (a dialog or a page section): kind, subject, effect, note, who and when, **Remove**; a field to add a section rule
  (pattern) with its effect; the sentence "The narrowest rule decides; at equal width a block wins.".
- **The tab Downloads** (`…/downloads`): the counts by state as filters (**Waiting 12**, **Running 4**, **Failed 2**, **Done**), the filter
  **Failure** by class, and a table: subject (name and version), origin (**You**, a person's name for those who may see it, **Request**,
  **Allow**, **Bulk** with a link to its bulk, **Sync**, **Probe**, **Client**), status (the state and what it means now: "Download in
  progress…", the failure in one line for a failed row, "TLS · `registry.example.com:443` · certificate not trusted"; the attempt,
  "Attempt 2 of 5, next at 10:41"), progress (a running row's bar with its bytes, speed and time; else files stored of files, bytes);
  the row opens to the whole failure: step, code, address (with "query removed"), status, the excerpt in a code block, the detail, and
  **Retry**; **Retry all failed** (with the class filter) and **Cancel** for those who may. A bulk's line shows its counters and
  **Cancel bulk**. The tab refreshes every 5 s while something waits or runs and the window is seen, at once when it is seen again
  ([api-and-ui.md](api-and-ui.md) R-UI-213), with **Pause automatic refresh** as the page System status has it; every 30 s otherwise
  ([Q-UI-1102](api-and-ui.md#q-ui-1102--the-tab-downloads-is-live-by-the-shared-poll-5-s-while-something-moves-30-s-otherwise)).
  A row names its version as the panel **Downloads** does (R-UI-211): a hash stands behind the checksums button. So do the tab
  **Upstream** and its requests.
  - **A remote that passes artifacts through** ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-044) queues nothing: a
    download ahead, a bulk and a sync answer `422 not_applicable`, a probe and a request start no row, and a row that waited when the
    setting changed ends skipped ([Q-REPO-596](repositories-and-proxy.md#q-repo-596--a-remote-that-passes-through-downloads-nothing-ahead)).
  - **As built (R5a).** One muted sentence says what the tab lists. The head: **All** and the four states as pressed buttons with their
    counts, **Failure** as a select of the fifteen classes, and at the row's end **Retry all failed** and **Pause automatic refresh**;
    the address carries `state`, `failure` (the class) and `bulk`
    ([Q-CUR-131](#q-cur-131--the-tabs-filters-are-the-states-as-pressed-buttons-with-their-counts-and-failure-as-a-select-in-the-address)),
    and `name`, the rows of one package, which the link **Show in queue** of the top bar's downloads panel opens
    ([api-and-ui.md](api-and-ui.md) R-UI-211): a line "Only the downloads of <name>." with **Show every download** stands above the
    rows until it is cleared.
    The table: **Package** (name and version, a row that fetches what the rules do not deliver marked "Not delivered here: stored for
    examination"), **Origin**, **Status** (the badge and under it one sentence of the row's present
    ([Q-UI-2521](api-and-ui.md#q-ui-2521--one-column-status-says-a-rows-present-and-a-running-row-never-its-earlier-failure), the
    owner's report of 2026-12-21): running "Download in progress…", with "Attempt 2 of 5" on a retry; waiting its turn "Waits for its
    turn.", or the limit that holds it; waiting for a retry the last failure's sentence and "Attempt 2 of 5 · next in 4 minutes"; failed
    the failure's sentence, R-UI-299, "registry.npmjs.org answered 503 Service Unavailable, an error of its own. A later attempt may
    succeed.", and "Not retried: every attempt would end the same" where it is not; done the outcome. A running row never shows an
    earlier attempt's failure as its present ([Q-CUR-339](#q-cur-339--a-running-rows-kept-failure-is-an-earlier-attempts)): that failure
    stays in its details. **Progress**: a running row's bar of its bytes against its total with its bytes, speed, time and time left
    beside it, each with a tooltip of what it is (`progress`, [Q-CUR-337](#q-cur-337--a-running-rows-progress-is-read-from-its-run);
    [api-and-ui.md](api-and-ui.md) R-UI-300); without a total the bar moves without a share and the bytes so far stand beside it; any
    other row "2 of 3 files · 46.0 MiB", the files a gate refused. A row opens in place to its
    whole failure, read with `GET downloads/{id}` (R-CUR-036, [Q-UI-2461](api-and-ui.md#q-ui-2461--the-failures-cell-is-one-sentence-and-the-opened-row-shows-the-stages-the-attempts-and-the-trace)):
    its stages (R-CUR-035), the failed one with the server's English `detail` under **Technical details** and its exchange
    ([Q-CUR-169](#q-cur-169--a-download-failure-is-said-in-the-screens-language-from-its-code-the-servers-english-sentence-folds-under-it)); its attempts and what follows; the class and the step
    each in words with its value in a muted line of code below
    ([Q-CUR-134](#q-cur-134--a-failures-class-and-step-stand-in-words-with-their-value-in-a-muted-line-of-code-below)), the code, whose failure it is, the file, the address "shown without its query, which can carry a credential", the
    upstream's status, Retry-After, the job and the trace ID; **Copy report**) and to its facts (who started it, where the API
    names a person; queued, started, finished; the files named, stored, already stored and refused; the bytes). A row's one action is
    **Retry** or **Cancel** by its state, in its action cell, where its `mayAct` is true
    ([Q-CUR-132](#q-cur-132--a-row-offers-retry-or-cancel-by-its-state-to-whom-the-api-lets-change-it-and-a-bulks-line-stands-over-its-rows)).
    The origin **Bulk** links to `?bulk=<id>`, which shows the bulk's line over its rows: what it downloads, its state, "38 of 38
    versions found are queued" ("Versions found –" while nothing is found, as the list's dash), its rows by state, its bounds, who
    started it, **Cancel bulk** and **Show every download**.
    Over the bulks, once the repository has a sync, a table **Kept in sync** (R-CUR-027, Q-CUR-250) with the sentence of the
    repository's interval, each sync's subject, range, newest so many and who set it up, its last run and its next run or **Paused**,
    and the menu **Run now**, **Edit…**, **Pause** or **Resume**, **Remove…** for those who may; a run of a sync in the table of bulks says "A run
    of a sync".
    Over the head, once the repository has a bulk, a table **Bulk downloads**, newest first, five and **Load more**: what it downloads
    (a link to `?bulk=<id>`, who started it and when under it); **Status**, the state's badge and one sentence: what happens now ("Quader
    reads the upstream's list.", "Its downloads wait for their turn.", the limit that holds them, "Every download has ended.") or, where
    its expansion failed or a bound stopped it, the cause in words ("Docker Hub's version list could not be read", the upstream's preset
    name where the reader has the remote's address, else "The upstream's …") and the screen's sentence of the failure's code (Q-CUR-169,
    [Q-UI-2553](api-and-ui.md#q-ui-2553--a-bulks-state-and-its-failure-are-one-column-status-as-a-rows)); then "2 of 100 queued" with
    its rows by state. Its one action is **Cancel** while it expands or its rows wait, and **Start
    again** for a person's failed bulk to who may start one; the bulk of the address shows the same failure and action, with
    **Technical details** (the server's sentence and the code) folded under it. The table **Downloads** of the rows stands under it, and the notice of
    a start says that the bulk reads the versions first and leads to the bulk
    ([Q-CUR-168](#q-cur-168--the-tab-downloads-lists-the-repositorys-bulks-over-its-rows-a-failed-one-says-what-failed-and-starts-again)). The
    refresh reads as many rows and bulks as are shown, and runs while a bulk shown expands or waits, so **Load more** and the opened rows stay
    ([Q-CUR-133](#q-cur-133--the-tab-reads-the-queue-again-while-the-repository-has-a-row-that-waits-or-runs-keeping-what-is-shown)).
    It is the shared poll of R-UI-213: every 5 s while a row waits or runs or a bulk shown expands or waits, every 30 s while nothing does
    or while an upstream's limit holds the queue and nothing runs, at once when the window is seen again or the refresh resumed, never in a
    hidden window; a read that fails keeps the rows and waits longer
    ([Q-UI-1102](api-and-ui.md#q-ui-1102--the-tab-downloads-is-live-by-the-shared-poll-5-s-while-something-moves-30-s-otherwise)). The
    strip's label "Downloads · 2 failed" follows the queue on every tab: the tab Downloads passes its counts after each read, every other
    tab's strip reads them every 30 s
    ([Q-UI-1103](api-and-ui.md#q-ui-1103--the-strips-label-reads-the-queues-counts-itself-on-every-other-tab-every-30-s)).
    **An upstream's rate limit** (R-CUR-011, [Q-UI-1100](api-and-ui.md#q-ui-1100--a-limit-is-one-sentence-above-the-list-a-line-on-its-waiting-rows-and-on-a-bulk-its-answer-folded)):
    while the list's `limit` holds, one warning line above the bulks says it in the screen's language, "Docker Hub limits how often Quader
    may ask it, since 06:30, and does not say until when. Quader asks again at 06:47; the downloads that wait start once Docker Hub allows
    it." (where the upstream named its time: "… since 06:30. The downloads that wait start at 08:12, the time Docker Hub named."), with
    **Technical details** folded under it: the last answer ("HTTP 429 at 06:41"), the waits in a row, until when and whose time that is,
    the address without its query, the headers of the limit and the start of the upstream's answer, and the server's English sentence.
    Where `accountRaisesLimit` holds, a sentence after the limit's says that the upstream allows more requests with an account and where
    this reader adds one: an administrator of a well-known registry on its page or in the Helm values, with the link **Add an account**;
    the writer of a project's remote in its settings; every other reader whom to ask ([Q-UI-1160](api-and-ui.md#q-ui-1160--a-limit-an-account-would-lift-offers-one-to-each-reader-where-that-reader-adds-it)).
    For any other upstream, and an address that is no preset's, it says why the queue stands and names no account, also where one would
    lift the limit. A waiting row reads "Rate limit until 06:47" in its column Status, and a bulk whose rows wait reads "Waits for Docker
    Hub's rate limit until 06:47" under its versions, in the list of bulks and on its own line. A row that met the limit shows its failure,
    the headers of the limit among its facts. The screen shows what the API answers: where the API withholds the upstream's answer from the
    reader (`upstreamWithheld`, R-CUR-012), an opened row and the limit's details show in its place one muted line, "The upstream's answer
    is shown to the repository's Maintainers and Owners."; where nothing was withheld, no line
    ([Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)). Where the
    API withholds the address (`addressWithheld`), the sentence names the preset ("Docker Hub answered 503 Service Unavailable, …") or "The
    upstream", the address's fact says who reads it, and a request is shown without it
    ([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)).
- **The settings page** (R-UI-087): a closed section **Delivery** (details on demand, R-UI-067) with the mode as two radio choices and
  their sentences, **Fetch for examination when someone asks** (on), **Remove what was examined and not allowed after [30] days**; for a
  mirror, `remote.mirror.include` joins the section Mirror as **Mirror only these packages**. As built (R5b): the section stands after **Mirror** on
  every remote but a system repository, saves `remote.delivery` alone with the page's `ETag`, and links the tab **Upstream** for the
  rules ([Q-CUR-154](#q-cur-154--the-section-delivery-saves-remotedelivery-alone-and-leads-to-the-rules-on-the-tab-upstream)).
- **German texts** follow the glossary (`web/src/locale/GLOSSARY.md`), without "du": `freigeben` renders exposure and, since
  2026-12-05, a gate's release, and `zulassen` admit, so allow is **erlauben** (Erlaubt), block **sperren** (Gesperrt, named with "durch eine Regel" where a
  vulnerability block could be meant), request **beantragen** (Antrag, the owner's word), decline **ablehnen**, discard **verwerfen**,
  download ahead **In den Cache laden**, the modes **Alles außer Gesperrtem** and **Nur Erlaubtes**; the glossary gains these rows.

**Layouts** (*example*). Wide, a reader with `manage`, mode `onlyAllowed`, npm:

```text
┌─────────────────────────────────────────────────────────────────────────────────────────────────────────┐
│ npm-remote                                                              [Set up client] [Settings] [⋮]  │
│ Proxy of registry.npmjs.org                                     npm  remote                             │
│ ───────────────────────────────────────────────────────────────────────────────────────────────────────  │
│  Packages    Upstream 3    Downloads · 2 failed                                                         │
│ ═══════════════════════════════════════════════════════════════════════════════════════════════════════ │
│ Delivers only what is allowed.  Change · Rules (42)                                                     │
│ ┌ Requests (3) ─────────────────────────────────────────────────────────────────────────────────────┐   │
│ │ @gitbeaker/rest       every version   asked by 2 people · refused to clients 14×                  │   │
│ │   examined 39.2.0: malware none found · vulnerabilities none · signature verified  [Allow][Decline]│   │
│ │ axios 0.21.1          one version     refused to clients 3×   not examined          [Allow][Decline]│   │
│ └───────────────────────────────────────────────────────────────────────────────────────────────────┘   │
│ Search the upstream [ gitlab                      ] (names, descriptions and keywords, ranked by npm)   │
│ 11,235 hits; npm shows at most the first 5,250                                                          │
│ ▸ @gitlab/ui            GitLab UI components                      124.0.3  [●] Allowed    Stored 6     │
│ ▾ gitlab-ai-provider    An AI SDK provider for GitLab              1.4.0    [○] Not allowed Stored 1     │
│     [Download every version…]                                                        [○] Not allowed    │
│     Filter versions [      ]                                                                            │
│     Version              Size       Delivery           Cache                                            │
│     1.4.0                178.6 KiB  [●] Allowed        Stored for examination [Discard]                 │
│       2 Nov 2026         unpacked   Rule: this version Open the version                                 │
│     1.3.9                –          [○] Not allowed    Not stored                                  [⭳] │
│       20 Oct 2026                                      No known vulnerability                           │
│     … Showing 100 of 212   [Load more]                                                                  │
└─────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

Narrow (375 px), the same, a Reader without `manage`:

```text
┌───────────────────────────────────┐
│ npm-remote                    [⋮] │
│ Proxy of registry.npmjs.org       │
│ npm  remote                       │
│ [Set up client]                   │
│ Packages  Upstream  Downloads     │
│ ═════════════════════════════════ │
│ Delivers only what is allowed.    │
│ Your requests                     │
│  axios 0.21.1                     │
│  Waiting for a decision           │
│ Search [ gitlab        ]          │
│ 2 hits. 14 hits are not allowed   │
│ in this repository; look a        │
│ package up by its exact name to   │
│ ask for it.                       │
│ ▸ @gitlab/ui                      │
│   124.0.3 · Allowed · Stored 6    │
└───────────────────────────────────┘
```

A format without search (OCI on ghcr.io), the upstream down:

```text
│ Look up an image [ fluxcd/flux-cli          ]                                                         │
│ ghcr.io offers no search; enter an image's full name, for example stefanprodan/podinfo.               │
│ ⚠ The upstream is assumed offline until 10:42 (3 failures: upstream_unreachable); Quader retries then. │
```

Debian, a suite read and one not read:

```text
│ Suites: trixie ▸ main ▸ amd64        trixie-security (index not read) [Read the index]               │
│ Search the index [ libssl           ] [x] Names only                                                 │
│ Search for words of a package's name or short description, for example nginx; Quader                 │
│ searches only the suites whose index it has read.                                                    │
│ ▾ libssl3t64   Secure Sockets Layer toolkit - shared libraries                                         │
│     3.5.1-1+deb13u1  amd64  2,412,448 bytes  Delivered  Not stored  [Download]                        │
```

The tab Downloads, wide:

```text
│  Packages    Upstream    Downloads · 2 failed                                                                 │
│ Waiting 12   Running 4   Failed 2   Done 230        Failure [ any class ▾ ]       [Retry all failed] [⏸]      │
│ ┌────────────────────────┬─────────┬─────────┬───────────────────────┬──────────────────────────────────────┐ │
│ │ @acme/a 1.2.0          │ Bulk    │ Running │ 1 of 1 files · 2.1 MB │                                      │ │
│ │ lodash 4.17.21         │ Request │ Waiting │                       │ examination for a request            │ │
│ │ left-pad 1.3.0         │ Client  │ Failed  │                       │ registry.npmjs.org answered 503 …    │ │
│ │   Failure of attempt 1 · 4 minutes ago                                                      [Retry]    │ │
│ │   ⊘ Name and manifest  ✓ Admission  ✕ Transfer ▸ Technical details  ○ Verification  ○ Storing      │ │
│ │   Attempts · Code upstream_error · Whose failure Upstream · Trace ID 4bf9…  [⧉]   [Copy report]      │ │
│ └────────────────────────┴─────────┴─────────┴───────────────────────┴──────────────────────────────────────┘ │
```

Acceptance criteria:

- Web unit (Vitest, milliseconds per component, `web/src/app/features/repositories/upstream/`, `…/downloads/`): the tab strip appears for
  a remote only; each state's sentence; the actions by permission; the German texts of the glossary rows. Built for the strip and the tab
  Downloads in [remote-downloads.spec.ts](../../web/src/app/features/repositories/downloads/remote-downloads.spec.ts) (31 cases, the line in
  place of a withheld answer among them, about 1.7 s, rows of a few hundred bytes each); the renders gain two screens, about 45 s. Built for the tab Upstream and the section Delivery in
  [remote-upstream.spec.ts](../../web/src/app/features/repositories/upstream/remote-upstream.spec.ts) (eighteen cases with those of R-CUR-024, about 1.4 s) and
  [repository-delivery.spec.ts](../../web/src/app/features/repositories/repository-delivery.spec.ts) (seven cases with those of R-CUR-025, about 0.4 s), answers of
  a few kilobytes in memory; the renders gain six screens (about 4 minutes on the development machine, most of it the npm walk's
  eleven states as three users).
- UI layout checks (`web/e2e`, the existing walk, about 20 more screens at three widths as the three users): the two tabs in both
  schemes with the states listed above.
- Browser journey (`web/e2e/tests/24-upstream.spec.ts`, the set `access-long`, the npm test upstream, one package of a few hundred bytes):
  a Reader looks a package up by its exact name, is shown it without its versions and asks for the package, a Maintainer allows it from
  the requests, its version is then delivered by the package protocol and stored, the Reader reads the request as allowed, and **Documentation** on the tab names the
  manual's page of curating a remote.

### R-CUR-019 · Audit events, metrics, webhooks
Priority: **P1** · Covers: SEC-032

| Event | Mode | Journal | Webhook | Details |
|---|---|---|---|---|
| `remote.rule.created`, `remote.rule.updated`, `remote.rule.deleted` | transactional | — (a narrowing writes `repository.narrowed`, R-CUR-006) | yes | `ruleId`, `kind`, `subject`, `effect`, `previousEffect`, `note`, `requestId` |
| `remote.delivery.refused` | async, throttled (R-CUR-004) | — | no | `path`, `package`, `version`, `reason`, `kind` |
| `remote.request.created`, `.allowed`, `.declined`, `.withdrawn` | transactional | — | yes | `requestId`, `name`, `version`, `reason` (declined) |
| `remote.download.started`, `.retried`, `.cancelled` | transactional | — | no | the level, the subject, the bulk, the sync, the count, the row |
| `remote.sync.created`, `.paused`, `.resumed`, `.deleted` | transactional | — | no | `sync`, `level`, `subject`, `bounds` (R-CUR-027) |
| `remote.sync.updated` | transactional | — | no | `sync`, `level`, `subject`, `before`, `after`: the bounds before and after the edit (R-CUR-027) |
| `remote.examination.discarded` | transactional | `revocation` | no | `name`, `version`, `files`, `cause` (`person`, `retention`, `declined`) |

- Every event names the repository by its ID and qualified name; the actor is the person, or a system subject for the task
  (`system:download-sync` for a run of a sync the dispatch starts, R-CUR-027).
- The Bastion's feed classifies every new journaled event (R-BAS-015): `remote.examination.discarded` yields none (what it removes was
  never delivered, so a Bastion holds none of it); the new parts of `repository.narrowed` are `content` as every part is.

| Metric | Labels | Meaning |
|---|---|---|
| `quader_remote_delivery_refusals_total` | `repo`, `reason`, `kind` | refusals of clients by the rules |
| `quader_remote_downloads_total` | `repo`, `origin`, `outcome` | ends of queue runs (`completed`, `bounded`, `refused`, `skipped`, `failed`, `cancelled`) and the decisions on probes (`off`, `stored`, `active`, `queue_full`, `limited`, `busy`, `not_admitted`) |
| `quader_remote_downloads` | `repo`, `state` | rows by state (gauge, read by the dispatch task every minute) |
| `quader_remote_download_failures_total` | `repo`, `class` | failed attempts |
| `quader_remote_download_sync_runs_total` | `repo`, `outcome` | looks at due syncs and **Run now** (`started`, `overlapped`, `limited`, `bounded`, `disabled`, `paused`; R-CUR-027) |
| `quader_remote_download_syncs` | `repo`, `state` | syncs by state, `active` or `paused` (gauge, read by the dispatch task every minute) |
| `quader_remote_catalogue_requests_total` | `repo`, `call`, `outcome` | catalogue calls (`caps`, `search`, `levels`, `package`, `readme` of R-CUR-028) by outcome (`ok`, `cached`, `budget`, `upstream_error`, `not_offered`, `too_large`, `shape`, `withheld`) |
| `quader_remote_catalogue_seconds` | `call` | duration of a catalogue call (histogram) |
| `quader_remote_delivery_requests_open` | `repo` | open request entries (gauge, read by the dispatch task every minute; Q-CUR-271) |

The label `repo` is capped as R-OPS-007 caps it.

Acceptance criteria:

- Unit (`internal/audit`, milliseconds): the events are registered with their schemas, modes and journal flags; the Bastion's
  `TestR_BAS_015_EveryJournaledEventIsClassified` passes with the new event.

### R-CUR-020 · Configuration
Priority: **P1** · Covers: quader-only

The repository's members (R-REPO-024), configuration of R-AUTHZ-006:

```yaml
remote:
  delivery:
    mode: allExceptBlocked          # default (proposed); onlyAllowed
    examineOnRequest: true          # default (proposed)
    examinedRetentionDays: 30       # default (proposed); 1 to 365
  mirror:
    include: ["@acme/*"]            # example; default (proposed) []: everything the rules deliver
  syncs:                            # R-CUR-027
    intervalSeconds: 3600           # default; 300 to 2592000, the time from one run of a sync to its next
    paused: false                   # default; true: no sync of the repository starts a run
    maxBytes: null                  # default; at least 1048576: the folded bytes at which its syncs start no run
```

The installation's keys ([remote_curation.go](../../internal/config/remote_curation.go), [jobs.go](../../internal/config/jobs.go),
[maintenance.go](../../internal/config/maintenance.go), `docs/developer/configuration.md`; `proxy.downloads.*`, `jobs.workers.downloads` and the schedule of `remote-downloads-dispatch` are read since R4, the rest by their packages). A duration is a
duration and not an integer with a unit in its name ([../developer/configuration.md](../developer/configuration.md#adding-a-key)), so the
catalogue's cache period and call time are `cache_ttl` and `timeout`:

```yaml
proxy:
  delivery:
    max_rules: 50000                          # default; 100 to 1000000, rules per repository
    open_requests_per_person: 20              # default; 1 to 1000, per repository
    examine_versions_per_request: 1           # default; 1 to 100
    request_retention: 720h                   # default; at least 1h
    max_client_entries: 10000                 # default; 1 to 1000000, entries without an asker per repository
  catalogue:
    requests_per_minute: 120                  # default; 1 to 100000, per repository, across replicas
    requests_per_minute_per_person: 30        # default; 1 to 100000
    cache_bytes: 32MiB                        # default; per replica, 0 turns the cache off
    cache_ttl: 300s                           # default; 0s to 1h, 0s keeps nothing
    max_document_bytes: 64MiB                 # default; at least 1KiB
    timeout: 20s                              # default; 1s to 5m
  downloads:
    per_repository: 4                         # default; 1 to 64, running rows per repository
    max_waiting_per_repository: 10000         # default; 1 to 1000000
    max_versions_per_bulk: 10000              # default; 1 to 1000000
    max_bytes_per_bulk: 100GiB                # default; at least 1MiB
    max_attempts: 5                           # default; 1 to 20
    done_retention: 168h                      # default; at least 1h
    failed_retention: 720h                    # default; at least 1h
    client_failures_per_repository: 1000      # default; 1 to 100000
    max_syncs_per_repository: 100             # default; 1 to 10000, downloads kept in sync per repository (R-CUR-027)
jobs:
  workers:
    downloads: 4                              # default; the queue downloads
maintenance:
  tasks:
    remote-downloads-dispatch: {enabled: true, schedule: "* * * * *"}        # default
    remote-examination-cleanup: {enabled: true, schedule: "0 4 * * *"}       # default
```

- What the defaults cost: the catalogue's cache 32 MiB per `api` replica; the rule sets, measured, about 130 bytes a package rule and 185 a
  version rule per replica, 6.5 to 9.5 MB per repository at 50,000 rules (R-CUR-006); four
  running downloads per repository take at most four of the repository's background slots (R-REPO-055); the dispatch task reads the
  due index once a minute.

### R-CUR-021 · Replicas, Valkey, drains, backups and restores
Priority: **P1** · Covers: quader-only

- **Replicas.** The rules are in PostgreSQL and in each replica's snapshot (R-CUR-006); the catalogue's cache is per replica and holds
  nothing a client is served (INV-3); the budgets use the cluster limiter and fall back to a share per replica without Valkey; the queue
  is rows, its runs jobs, so any `worker` replica runs a row and a drained worker releases its job, whose row the dispatch task finds
  `running` with a job that ended and sets `waiting` without counting the attempt (as the job framework does not count a release).
- **Backups and restores.** The rules, requests, askers, the queue and its bulks, and the syncs (R-CUR-027) are export class `data`. A restore to a point *t*
  replays the journal's narrowings after *t* (R-CUR-006, R-REPO-061) and the discards (R-CUR-016); it sets every `running` row `waiting`.
  `repositories.delivery_rules_revision` is a client-held revision and is raised as R-BAK-022 raises every one, so no filtered document
  rendered under rules after *t* is answered `304` under the restored ones. A Debian remote's `deb_remote_descriptions` are its cache rows,
  purged with its parsed indexes (R-BAK-008).
- **A Bastion** holds no rule; it learns of a narrowing by the `content` entry of `repository.narrowed` (R-BAS-015).
- **A repository that goes away.** A deleted repository takes every row of this page with it (each table's key to the repository
  cascades). A retired well-known repository keeps its row as a tombstone and its content is purged (R-REPO-067 step 5,
  [Q-REPO-376](repositories-and-proxy.md#q-repo-376--a-preset-the-product-no-longer-offers-leaves-a-tombstone-without-content)): the purge
  removes its queue rows, its bulks and its examination rows, which are derived work, and the Debian descriptions with their index; it
  keeps its rules and its requests with their askers, which are people's decisions, as it keeps the repository's configuration
  ([Q-CUR-111](#q-cur-111--the-purge-of-a-retired-repository-removes-its-queue-and-examinations-and-keeps-its-rules-and-requests)), and
  its syncs, which then look `disabled` and run no more
  ([Q-CUR-249](#q-cur-249--syncs-are-data-a-retired-repository-keeps-them-and-they-do-not-run)).

### R-CUR-022 · Tests and what they cost
Priority: **P1** · Covers: quader-only

By the owner's rule of 2026-11-20 (tests stay runnable): each behaviour once, at the cheapest tier that shows it; a format adds a small,
constant amount; payloads of kilobytes.

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | the rule decision (R-CUR-001), the failure classification (R-CUR-011), the queue's order and retries, the catalogue engine's budget, cache and bounds, the combined serve decision with the fourth check | about 2 s in all | none |
| Unit, the format contract's kit | check 22 (the catalogue against a fake upstream in process), check 23 (documents and refusals) and check 28 (a version's plan stored as the engine stores it, a later download without the upstream's files, the probe hand-off), per format | milliseconds per format, about 0.5 s for five | the fixture's canned documents, a few KB each |
| Integration, per format | one case: a rule refuses a document and an artifact (R-CUR-003); a download ahead (R-CUR-010) only where its plan reads rows of the format's own store (Debian's parsed indexes) | about 4 s per format, 20 s for five, spread over the shards | the stubs' existing corpora |
| Integration, once (npm) | the virtual walk (R-CUR-004), the queue's failure and retry (R-CUR-011), a sub-section's preview and bulk (R-CUR-010), the examination (R-CUR-014), the requests (R-CUR-015), the retention (R-CUR-016), the catalogue's API (R-CUR-008, R-CUR-009), the permissions (R-CUR-005), the mirror (R-CUR-017) | about 20 s | the npm stub with a search route of 50 lines added |
| End-to-end, per format, in the format's own leg (Q-CUR-161) | what only the client shows: what it prints at the refusal of a remote in mode `onlyAllowed` (npm's `E403` with the text, `dotnet restore`'s warning with the text and `NU1301`, Docker's `error from registry:` with the text, APT's bare `403` from the remote's unchanged index, H-1726, `ansible-galaxy`'s message with the text); after an allow of one version npm (`^1.0.0`), NuGet (`2.*`) and `ansible-galaxy` take the allowed version, not the newer one, and `docker pull` and `apt-get install` succeed; a version downloaded ahead through the queue and then allowed is fetched by the client from the cache (the stub's count) | 2.7 to 11.4 s per leg (measured 2026-11-24, [e2e.md](../developer/e2e.md#what-a-new-format-adds-to-the-tests)) | one or two packages of the leg's test upstream, bytes to kilobytes |
| Web unit and layout checks | R-CUR-018 | seconds; about 20 screens more in the layout walk | the dev profile's seed |

- What a leg gains: the unit job about 3 s; the integration shards about 40 s together; each format's e2e leg about 10 s; the UI layout
  checks about 60 s. With 25 formats the per-format part is about 4 s of integration and 10 s of its own leg each, and nothing in another
  format's leg.
- No case loads every format's client, and no case's cost grows with the number of formats beyond its own.

### R-CUR-023 · Formats that come later
Priority: **P1** · Covers: quader-only

A format that brings a remote class declares its catalogue (R-CUR-007) and its version canon (R-CUR-006) in the same change; nothing else
of this page changes for it. The protocol research of 2026-11-23 forecast four formats; each is built, and its row is what its
`CatalogueCaps` declares (`catalogue.go` of [pypi](../../internal/formats/pypi/catalogue.go), [maven](../../internal/formats/maven/catalogue.go),
[helm](../../internal/formats/helm/catalogue.go) and [rubygems](../../internal/formats/rubygems/catalogue.go)); VS Code extensions' row is
[vsx](../../internal/formats/vsx/catalogue.go)'s:

| Format | Search | Levels | Lookup and versions | Sizes | What a person sees |
|---|---|---|---|---|---|
| PyPI | `none`: pypi.org offers no search API, its XML-RPC search is disabled ([Q-PYPI-16](formats/pypi.md#q-pypi-16--the-catalogue-looks-up-a-project-there-is-no-search-and-no-levels)) | none: a project name has no levels | `simple/<project>/`: the versions of the files it lists | `perVersion`: the files' summed size | a project found by its exact name, with its versions and their sizes |
| Maven | `none`: the Maven 2 layout offers no search | none: the layout lists no folders | `<group>/<artifact>/maven-metadata.xml`, newest first | `unknown` | an artifact found by its `groupId:artifactId`, with its versions |
| Helm (classic) | `index`: the names, descriptions and keywords of the remote's stored index, or of the upstream's index kept parsed ([Q-CUR-296](#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed)) | none | the index's entries | `unknown` | search over chart names, descriptions and keywords |
| RubyGems | `upstream`: `api/v1/search.json`, its first page of 30 hits, a gem the text names exactly first ([Q-GEMS-50](formats/rubygems.md#q-gems-50--the-search-is-the-sources-search-api-a-gems-name-first)) | none: a gem's name has no levels | `info/<gem>`, newest first, each version with its platforms | `unknown` | search within the first 30 hits; a gem's versions and platforms |
| VS Code extensions | `upstream`: `api/-/search`, its first page of 50 hits, an extension the text names exactly first ([formats/vsx.md](formats/vsx.md) R-VSX-018) | none: an extension ID has no levels | `api/<ns>/<ext>` and its pages of versions, newest first by SemVer's precedence | `perVersion`: the sum of the platforms' `downloadSizes` | an extension found by a word of its ID, name or description, with its versions |
| Hex | `index`: the names of the upstream's signed `names`, verified and kept for the cache period, the exact name first ([formats/hex.md](formats/hex.md) R-HEX-018); off for an upstream without `names` | none: a name has no levels | `packages/<name>`, verified, newest first by Elixir's order | `unknown` | a package found by a part of its name, with its releases |

### R-CUR-024 · A package's and a version's switch
Priority: **P1** · Covers: SEC-007

The owner's working paper W-28 (2026-11-25): a switch between allow and block instead of three buttons, at the right and apart from
the download; a switch on every version; the row's menu dissolved.

- **What a switch shows.** A version's switch is on when the rules deliver the version (R-CUR-001), off when they do not. A package's
  switch is on when the package level delivers it: its `package` rule, else the sections, else the mode; a version's own rule does
  not move it. The state's badge stands beside the switch and the rule that decided under it.
- **What a switch writes** ([Q-CUR-200](#q-cur-200--a-switch-shows-the-decision-and-writes-a-rule-only-where-it-departs-from-what-is-inherited)):
  the rules stay the exceptions of the mode. A switch turned to the state its subject inherits (a version: its package's rule, else the
  sections, else the mode; a package: the sections, else the mode) removes the subject's own rule; turned to the other state it writes
  the subject's rule with that effect, `allow` for on and `block` for off, replacing one of the other effect. The server decides against
  the rules and the mode as stored in the write's transaction, under the revision's row lock, never against the screen's copy
  (`POST delivery-rules/switch`, [Q-CUR-202](#q-cur-202--the-switch-is-one-operation-of-the-server)). A switch turned to the state its
  subject has already, without a rule to remove, writes and records nothing.
- **The versions' own rules.** A package whose versions have rules of their own asks, when its switch is turned, whether they are kept
  or reset: a confirmation ("Allow every version of lodash?") counts them by effect and offers the check box **Reset them: every
  version follows the package**, not ticked, so their settings are kept unless the decider ticks it; ticked, the switch removes every
  `version` rule of the package in the same transaction. Without version rules nothing is asked ([Q-CUR-203](#q-cur-203--the-packages-switch-asks-keep-or-reset-when-its-versions-have-rules)).
- **Where they stand** ([Q-CUR-201](#q-cur-201--a-versions-acts-stand-where-their-state-stands)): in an opened package's head the
  package's switch at the right, apart from **Download every version…** at the left; in a closed package row of the results the
  package's switch in the column **State**; in a version row the version's switch in the column **Delivery**. A version row has no
  menu, and the head has no **Allow every version**, **Block every version**, **Remove the allow** or **Remove the
  block**. The line under the package's switch carries the range of versions of the package's allow with **Limit versions…** (R-CUR-026).
- **A version has at most one act of the cache**, by the state it changes
  ([Q-CUR-305](#q-cur-305--a-versions-size-is-a-column-and-its-download-a-button-at-the-rows-end)):

  | State | Who | Act | Where |
  |---|---|---|---|
  | not stored or failed, delivered | `manage`, or a reader who may fill the repository | **Download into the cache** | icon button at the row's end, the words its tooltip and its name |
  | not stored or failed, not delivered | `manage` | **Download for examination** | the same button |
  | stored for examination | `manage` | **Discard** | the word beside the state, in the column **Cache** |
  | waiting, running, stored, refused by the reader, `cloud` | | none | |

  A waiting or running download shows its state and no act; **Open the version** stays the link
  under a stored version's state. A version the catalogue flags `cloud` (an Ollama model that runs at its provider,
  [formats/ollama.md](formats/ollama.md) Q-OLL-66) has nothing to download and offers neither download: its cache says **Not stored**
  alone ([Q-OLL-68](formats/ollama.md#q-oll-68--a-pull-of-a-cloud-model-through-a-remote-passes-as-any-models)).
- **A reader without `manage`** sees no switch: the badge, and **Request** in the delivery's cell where the version is not delivered,
  no block holds it and no request of it is open; **Request every version** in the head.
- **After a switch** the row shows the server's answer at once, without a reload (R-UI-213); a refused write puts the switch back and
  says every fact the answer carried (R-UI-216). The catalogue reads the replica's snapshot, which takes the write within R-CUR-006's
  bound: the row keeps the answer until a read agrees with it, at most 30 s, and the views read fast meanwhile. A replica that lags longer
  shows the earlier state again until it is rebuilt; the rule is written either way.
- **The API** (R-CUR-005: as a rule's write):

  | Method and path | Body | Answer |
  |---|---|---|
  | `POST delivery-rules/switch` | `{"name", "version"?, "delivered": bool, "resetVersions"?: bool (a package only), "note"?}` | `200` `{"decision", "rule": <the subject's rule after the write> \| null, "removed": [<rule>], "revision"}`; `422` as a rule's write, and `422 validation_failed` for `resetVersions` with a version; `409 managed_by_product`; `422 not_applicable` |

  `decision` is a version's decision, or a package's package level. Writes take `Idempotency-Key` (R-API-014). The catalogue's answers
  (R-CUR-009) carry, to whoever may set rules, for a version `inherited` (the decision without the version's own rule), for a package
  and a hit `level` (the package level's decision), `inherited` (the level without the package's own rule) and `versionRules`
  (`{"allow", "block"}`: its version rules).
- Every rule the switch writes or removes records its event (R-CUR-019), in batches (`audit.RecordAllTx`); the blocks added and the
  allows removed record one `repository.narrowed` with the part `rules` (R-CUR-006); a block removed or an allow written removes the
  examination rows of the package's versions it comes to deliver (R-CUR-016). The write compiles only the package's rules and the
  sections ([Q-CUR-207](#q-cur-207--max_rules-50000-a-packages-version-rules-a-sorted-slice-the-store-compiles-only-what-can-decide-the-subject)).

Acceptance criteria:

- Unit (`internal/remotecuration/rules`, milliseconds, `TestR_CUR_024_WhatASubjectInherits`, ten cases in both modes): `Inherited`,
  `Level`, `LevelInherited`, `ModeDecides` and `VersionRuleCounts`, a version rule beside a package rule, a section beside a package, the
  set's `Counts` and the binary search over the sorted version rules.
- Integration (area `repository`, `TestR_CUR_024_ASwitchWritesOnlyWhatDepartsFromWhatIsInherited`, about 2 s, no upstream): in mode
  `allExceptBlocked` a version switched off writes `version … block` and `repository.narrowed`; switched on again removes it, and once
  more writes nothing; with `package … block` a version switched on writes `version … allow`; the package switched on with
  `resetVersions` removes the package rule and every version rule in one revision and journals the removed allow; a Reader answers
  `403`; `upstream/scanner-trivy` `409`. Area `backup`: `TestR_CUR_006_TheRulesAndTheModeNarrowedAfterARestorePointAreReplayed` replays a
  reset's removed allow.
- Web unit (`remote-upstream.spec.ts`, about 0.5 s): the switch and its badge per state; the cache's act per state; no menu, the
  download a button of the last column, named and with its tooltip; the size in its column; why a download failed; a reader's **Request** in the delivery's cell; the package's switch asks only where `versionRules` counts some; a refused
  switch stays as it was.

### R-CUR-025 · A change of the delivery mode says what follows, and keeps what is delivered on request
Priority: **P1** · Covers: SEC-007

- **To `onlyAllowed`.** Before the mode is saved, a dialog names the packages the repository stores whose package level the mode
  decides today (no `package` rule, no section that matches; R-CUR-001), the first 6 by name in a sentence and their count, and offers, checked,
  **Allow these N packages with every version, so that they stay delivered**: one `package` rule with `allow` each, written before the
  mode, so no client is refused between the two writes ([Q-CUR-204](#q-cur-204--a-change-to-onlyallowed-offers-the-stored-packages-the-mode-decides-the-server-writes-them-before-the-mode)).
  Where the count exceeds the rules the repository may still hold, the offer is not made and the dialog says so. A caller who may set
  the configuration and not the rules (`repository-admin`) reads the list without the offer ([Q-CUR-206](#q-cur-206--a-writer-of-the-configuration-who-may-not-write-rules-changes-the-mode-without-the-offer)).
  Where the repository stores no package the mode decides, the dialog says that nothing stored changes.
- **To `allExceptBlocked`.** A confirmation says what follows: every package and version no rule blocks is delivered; the allow rules
  stay and decide again when the mode returns ([Q-CUR-209](#q-cur-209--a-change-to-allexceptblocked-is-a-confirmation-with-the-counts-of-the-rules)).
- **The API** (below `/api/v1/projects/{projectKey}/repositories/{repoKey}`, tag `remote-curation`):

  | Method and path | Who | Answer |
  |---|---|---|
  | `GET delivery-rules/summary` | as reading the rules, and the writers of the configuration | `200` `{"mode", "rules": {"allow", "block", "sections"}, "maxRules", "unruled": {"count", "names": [≤ 100], "counted": bool}}` |
  | `POST delivery-rules/allow-stored` | as a rule's write | `200` `{"created", "revision"}`; `409 conflict` in mode `onlyAllowed`; `422 too_many_rules` when the rules would exceed `proxy.delivery.max_rules` (nothing written) |

  `unruled` is read from the repository's `packages` rows in name order against the replica's rule set; `counted` is false when the
  read stopped at `maxRules + 1` names. The dialog's count is this one, so with another decider at work `allow-stored` may write a few
  rules more or fewer than it named; the status after the save says how many. `allow-stored` decides in its own transaction, under the
  revision's row lock, against the mode and the rules as stored: one statement per 10,000 rules inserts them, one event per rule
  ([Q-CUR-208](#q-cur-208--every-rule-of-a-bulk-write-records-its-own-event)), one raise of the revision, one change of the area
  `repo_config`. No examination row changes: the mode delivers these packages already, and a version's block stays narrower than the
  package's allow. Measured on the development machine against the integration stack (2026-11-25): the summary of 50,000 stored packages in
  0.25 s, `allow-stored` of 50,000 names with 50,000 events in 4.8 s, the replica's snapshot holding them 0.2 s later.

Acceptance criteria:

- Integration (area `repository`, `TestR_CUR_025_AChangeToOnlyAllowedKeepsTheStoredPackagesOnRequest`, about 1 s, five package rows
  seeded, one with a package rule and one under a section allow): the summary counts three and names them, to a `repository-admin` too,
  and refuses a Reader; a `repository-admin`'s `allow-stored` is refused; with `proxy.delivery.max_rules` of 100 and 97 more rules the
  offer answers `422 too_many_rules` and writes nothing; `allow-stored` creates three rules in one revision and records three
  `remote.rule.created`; the mode `onlyAllowed` then refuses none of the four without a block; a second `allow-stored` answers `409`.
- Web unit (`repository-delivery.spec.ts`, seven cases, about 0.4 s): the dialog with the offer checked; the offer unticked and a
  cancel; without the offer for a caller without `manage`; the offer refused when the count exceeds the room; the confirmation towards
  `allExceptBlocked`; the order of the calls on the settings page (`allow-stored`, then `PATCH`).
- UI states (`repositories.states.spec.ts`, `make ui-states`): the package switch's confirmation, and the mode's dialog with the offer,
  without the right, beyond the room, with nothing to offer, towards `allExceptBlocked`, and with its summary failed.

### R-CUR-026 · A range of versions in a package's allow
Priority: **P1** · Covers: SEC-007

The owner's task (W-28, 2026-11-25): "Es muss möglich sein, nur einfach alle versionen herunterzuladen, sondern alle Versionen ab einer
bestimmten Version […] Oder blockieren aller Versionen unterhalb einer bestimten Version ODER oberhalb einer bestimmten Version."

- **The range** ([Q-CUR-220](#q-cur-220--a-range-is-one-optional-pair-of-bounds-of-a-packages-allow)) is an optional part of a `package` rule with the effect `allow`: a lower bound `fromVersion`
  (included) and an upper bound `toVersion` with `toInclusive` (true: "up to", false: "below"), either or both. A version inside the range
  is delivered by the rule, a version outside it is not, in either mode. A `version` rule stays the exception above it: a version outside
  the range is switched on by its own allow, and one inside it switched off by its own block. The decision of R-CUR-001 becomes: a
  `version` rule of `n@v`, else the `package` rule of `n` with its range, else the sections, else the mode. A `block`, a `section` and a
  `version` rule have no range.
- **The bounds** are versions of the format in its canonical form (R-CUR-006), compared in the format's own order, the view adapter's
  `Compare` and sort key (R-API-029) that every list of the format and the range of a bulk (R-CUR-010) read, never a range syntax
  ([Q-CUR-221](#q-cur-221--the-bounds-are-compared-in-the-formats-order-the-catalog-hands-it-to-the-rules)). The refusals are the bulk's ([Q-CUR-229](#q-cur-229--a-bound-is-the-canonical-text-and-the-refusals-are-the-bulks)): a bound the format does not rank (an OCI tag `latest`)
  answers `422 invalid_version` at its pointer; a range that holds no version (`fromVersion` above `toVersion`, or equal with
  `toInclusive` false) `422 validation_failed` at `toVersion` with `invalid_value`, reason `no_version_in_range`; a range on another rule, and on a
  format without an order of versions, `422 validation_failed` with `invalid_value`, reason `not_for_kind`. A version that differs from a bound
  by build metadata only lies after it.
- **A string that is no version** of the format (an OCI tag `latest`, a branch name `main`) lies outside every range: it is not
  delivered, and is switched on alone by a `version` rule of its own ([Q-CUR-223](#q-cur-223--a-string-that-is-no-version-is-outside-every-range), the owner's d5 = a). An image's `docker
  pull` without a tag asks for `latest` and is refused under a range until `latest` is switched on; the screen says so where the range of
  an image is set.
- **Outside the range** is the reason `outsideRange` ([Q-CUR-222](#q-cur-222--outside-the-range-is-a-reason-of-its-own)): the client's refusal reads "… is not allowed in
  `<project>/<repo>`: outside the versions a rule of the repository allows." (R-CUR-004); the catalogue's badge **Outside the range**, the
  version's rule line "Rule: the package's range" (the range itself stands under the package's switch), the listing's `unavailableReason` (R-API-081), a
  download row's `delivery`, the event `remote.delivery.refused` (`outside_range`) and the metric's label `reason` say it.
- **The package's decision** of a ranged allow is delivered: no place that decides a package asks the upstream for its versions. The
  documents list the versions inside the range; a document none of whose versions is inside answers the refusal with `outsideRange`
  ([Q-CUR-224](#q-cur-224--the-packages-decision-of-a-ranged-allow-is-delivered)).
- **OCI** ([formats/oci.md](formats/oci.md) R-OCI-038): an image with a range is decided as an image with version rules: a manifest by
  digest is delivered only where a delivered tag's stored document names it, with the reason `outsideRange` otherwise; a blob stays
  reachable by its digest (H-1724, [Q-CUR-230](#q-cur-230--an-image-with-a-range-routes-a-manifest-by-digest-through-its-delivered-tags)).
- **The mirror and the syncs** (R-CUR-017, R-CUR-027, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-051): the mirror keeps
  its newest `maxVersionsPerPackage` among the versions the rules deliver, so a version outside the range takes no place of the newest,
  and an OCI or Ansible Galaxy plan reads nothing of it ([Q-CUR-226](#q-cur-226--the-mirror-keeps-its-newest-versions-among-what-the-rules-deliver)); a sync stores only what the rules deliver (Q-CUR-243)
  and so nothing outside the range. A download ahead (R-CUR-010) is not decided by the rules: it stores for examination what lies
  outside.
- **Debian** ([formats/debian.md](formats/debian.md) R-DEB-036, Q-CUR-9): a remote addressed directly lists every version; APT takes the
  highest and is refused when it lies outside the range. The guide of a Debian remote names the virtual repository over it as the one to
  use whenever its rules can refuse a version ([Q-CUR-227](#q-cur-227--debian-the-remotes-guide-names-the-virtual-repository-whenever-rules-can-refuse-a-version)).
- **The journal**: a write that sets a range on a package's allow records `repository.narrowed` with `rules.rangesNarrowed`; the replay
  keeps the narrower of the restored and the journaled range, blocks the package where they share no version, and gives a package without
  a rule of its own whose package level delivers the journaled range. A removed allow with a range is replayed only where the package
  level without it does not deliver ([Q-CUR-225](#q-cur-225--a-narrowed-range-is-journaled-and-the-replay-keeps-the-narrower)).
- **The screens** ([Q-CUR-228](#q-cur-228--the-range-is-set-in-a-dialog-under-the-packages-switch-with-the-download-dialogs-fields)): under the package's switch, for those who decide, the line **All versions** or **Versions from
  2.0.0 below 3.0.0** with **Limit versions…**: a dialog with the download dialog's fields **From version** (included) and **Up to
  version** with **included** or **below it**, each offered the versions the opened package lists and open to any version typed, both
  empty for every version; an image says that `latest` lies outside. **Save** turns the package's switch on with the range; the head and
  the rows show the server's answer without a reload (R-UI-213), and a refused save keeps the values and says the refusal at its field
  with every fact of the answer (R-UI-216). A reader sees the range under the package's state; the rule list names a package's range.
- **The API**: `DeliveryRuleInput` gains `fromVersion`, `toVersion`, `toInclusive`; `DeliveryRule` gains `range` (`{"fromVersion",
  "toVersion", "toInclusive"}`, a bound `null` for none); `DeliveryDecision.decidedBy` gains `range` and `reason` gains `outsideRange`;
  `POST delivery-rules/switch` gains `range` for a package turned on: written whatever the package inherits, `{}` every version (the range
  removed), absent the range the allow has kept; on a version or a package turned off `422 validation_failed` at `/range`.

Acceptance criteria:

- Unit (`internal/remotecuration/rules`, milliseconds, `TestR_CUR_026_TheRangeDecides`, about 25 cases): inside, below and above, at each
  bound included and excluded, an open lower and upper bound, a version rule above the range in both directions, `latest` and `main`
  outside, a section block under the package's ranged allow, the package's decision and level delivered with the range, `Inherited`, the
  reason of an emptied document; `TestR_CUR_026_ARangeTheStoreCannotWriteDisablesTheRepository`,
  `TestR_CUR_026_TheRefusalSaysOutsideTheRange`; `internal/remotecuration` `TestR_CUR_026_TheNarrowerOfTwoRanges`.
- Unit (`internal/remotecuration/rules/store`, milliseconds): `TestR_CUR_026_TheStoreChecksARangeAndWritesItCanonical`,
  `TestR_CUR_026_ASwitchKeepsOrWritesTheRange`.
- Unit (kit check 23, per format, milliseconds): with `package <fixture> allow` whose range holds `Kept` and not `Refused`, no document
  lists `Refused`, a passthrough document stays the upstream's, and the file of `Refused` answers `403` with the text of `outsideRange`.
- Unit (`internal/mirror`, `TestR_CUR_026_TheMirrorCountsDeliveredVersions`; `internal/formats/oci`,
  `TestR_CUR_026_ATagThatIsNoVersionIsOutside`).
- Integration (area `repository`, `TestR_CUR_026_ARangeIsWrittenThroughTheSwitchAndThePut`, about 2 s, no upstream); area `backup`,
  `TestR_CUR_026_TheReplayKeepsTheNarrowerRange` (about 0.5 s).
- Web unit (`remote-upstream.spec.ts`, two cases, about 0.3 s): the range's line, a version outside with its badge and rule, the
  dialog with a refused bound kept at its field, the head after the save; a reader's line; an image's word on `latest`.

### R-CUR-027 · Downloads kept in sync
Priority: **P1** · Covers: RMT-027

The owner's task of 2026-11-25 (working paper W-28): "Wir brauchen einen Weg um einen Regelmäßigen sync einzurichten und dass auch mit
bestimmten Versionen." and "es muss auch möglich sein, einen sync einzuschalten bei dem wir regelmäßig und automatisch erneut
syncronisieren aber auch hier wieder.. ggf. AB einer bestimmten Version, oder bis zu einer bestimmten Version."

- **A sync** ([Q-CUR-240](#q-cur-240--a-sync-is-a-stored-bulk-the-dispatch-starts-again)) is the stored definition of a bulk of R-CUR-010
  (the level `package` or `section`, the subject, `fromVersion`, `toVersion`, `toInclusive`, `maxVersions` as "the newest so many",
  `maxBytes`, `includePrereleases`, false unless the person takes them in, Q-CUR-304) that the task `remote-downloads-dispatch` starts again as a bulk of the origin `sync` every
  `remote.syncs.intervalSeconds` of its repository (one interval per repository, 3,600 s by default,
  [Q-CUR-242](#q-cur-242--one-interval-per-repository-a-run-starts-at-its-time-or-once-its-previous-run-ended)). There is no second engine
  beside the bulk's: a run is a bulk, expanded and run as every bulk is, and the mirror stays as it is (R-CUR-017).
- **When a run starts.** The dispatch looks at each sync whose `next_run_at` came, at most 100 per run, each in a transaction of its own
  that holds its repository's lock (Q-CUR-82), and starts its run unless, in this order: the repository is gone (nothing is written);
  it is disabled, offline or no longer remote (`disabled`); `remote.syncs.paused` holds (`paused`); the rows of the sync's previous run
  have not all ended (`overlapped`: it looks again at the next dispatch, so a run starts at its time or once its previous run ended,
  whichever is later); the upstream's limit holds the queue (R-CUR-011, `limited`: it looks again at the limit's time); the repository's
  folded bytes reach `remote.syncs.maxBytes` (`bounded`, [Q-CUR-246](#q-cur-246--a-repositorys-syncs-stop-at-a-byte-bound-of-their-own)),
  or a storage bound of [storage.md](storage.md) R-STOR-029 holds: the project at its storage quota or the installation at its capacity
  guard's warning level (`bounded` as well, the bound in the look's log line, [storage.md](storage.md) Q-STOR-603).
  Every other outcome, `started` among them, looks again an interval later. The sync keeps `last_run_at`, `next_run_at` and the outcome
  of the last look. A raised interval applies from the next look on; a lowered one moves, in the transaction of the settings write, every
  sync's next run to at most the new interval after its last run (now for one that never ran), so it applies at once.
- **What a run stores** ([Q-CUR-243](#q-cur-243--a-sync-stores-only-what-the-rules-deliver)): only what the rules deliver. Its expansion
  leaves out the versions they refuse (counted as the run's `versionsRefused`), and its rows' fills ask them, so a rule changed between
  the two holds; a one-time download keeps storing for examination (R-CUR-014). A run leaves out the versions the repository stores as
  version rows (`package_versions`, compared in the format's canonical form), whose content does not change; an OCI tag, which is a cache
  entry and no version row, is queued again: its row revalidates the tag (a `HEAD` the registry does not count as a pull), and a tag that
  moved is fetched with its new image, the earlier one staying
  ([Q-CUR-244](#q-cur-244--a-syncs-run-leaves-out-what-is-stored-as-a-version-row-an-oci-tag-is-queued-again),
  [Q-CUR-245](#q-cur-245--a-moved-tag-is-fetched-again-the-earlier-image-stays)). A sync removes nothing.
  A tag that moves at every interval therefore adds an image at every interval, and each stays while the remote's
  `remote.cache.unusedRetentionHours` is 0, the default (D11); above 0 the images no client used for that period go (R-STOR-045).
- **What a run without news costs the upstream** (measured by the counting stubs, below): one read of the package's versions per sync and
  run (npm: one request of the package document, conditional where the stored one has a validator), and for OCI one `HEAD` of the
  manifest of every tag the run takes, beside the read of the tags; nothing is fetched.
- **What a run of an Ollama model lists** ([formats/ollama.md](formats/ollama.md)
  [Q-OLL-75](formats/ollama.md#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else)): no read of ollama.com's
  tags page. The run takes the tags the model's last lookup or preview listed (kept per model,
  [Q-OLL-76](formats/ollama.md#q-oll-76--a-lookups-tags-are-kept-per-model-in-a-table-of-the-formats-own)), the tags the repository holds
  and `latest`, and asks the registry for each one's manifest; a tag the upstream added is found after the next lookup. A model
  nobody looked up gets the held tags and `latest`, and its bulk ends as stopped at a bound with the code `bulk_tags_unlisted`, never
  as done.
- **Who** ([Q-CUR-241](#q-cur-241--the-holders-of-manage-set-up-syncs-at-most-100-per-repository)): the holders of `manage` and the system
  role `admin` set up, edit, pause, resume, run and remove a sync, at most `proxy.downloads.max_syncs_per_repository` (100) per
  repository; one sync per subject ([Q-CUR-248](#q-cur-248--one-sync-per-subject)). The interval, the pause of every sync and the byte
  bound are configuration (R-CUR-005). A run is system work (Q-CUR-17), charged to no one; a person's **Run now** names the person
  as its starter and the event's actor.
- **The API** (below `/api/v1/projects/{projectKey}/repositories/{repoKey}`, tag `remote-curation`):

  | Method and path | What | Answers |
  |---|---|---|
  | `GET download-syncs?cursor=&limit=` | the syncs the caller is shown (R-CUR-005), newest first; `read` | `200`, cursor paging: `{"items", "nextCursor", "intervalSeconds", "paused", "maxSyncs", "limits": {"maxVersions", "maxBytes"}}`; each item `{"id", "revision", "level", "subject", "bounds", "state": "active" \| "paused", "nextRunAt" (null while paused), "lastRunAt", "lastOutcome", "lastBulk": <bulk> \| null, "createdBy", "createdAt"}` |
  | `POST download-syncs` | the body of `POST downloads` with the level `package` or `section`; the first run starts at once | `201` `{"sync", "bulk"}`; `409 already_synced` naming the sync of the same subject (`sync`); `422 too_many_syncs`; `422 validation_failed` at `/level` for the level `version`; the range's refusals of R-CUR-010; `400 catalogue_not_offered` |
  | `POST download-syncs/{syncId}/run` | a run now (**Run now**) | `202` `{"sync", "bulk"}`; `409 sync_running` naming the previous run (`bulk`) while its rows wait or run |
  | `POST download-syncs/{syncId}/pause`, `…/resume` | | `200` with the sync |
  | `PUT download-syncs/{syncId}` | `{"maxVersions", "maxBytes", "includePrereleases"}`, for a package `"fromVersion"`, `"toVersion"`, `"toInclusive"`: replaces the sync's bounds (**Edit…**); `If-Match` with the sync's `revision` required (R-API-012) | `200` `{"sync", "bulk"}`, `bulk` null where no run starts; the refusals of the bounds as at the set-up; `404` for a removed sync; `412`, `428` |
  | `DELETE download-syncs/{syncId}` | removes the sync; a run in progress goes on as a bulk; honours `If-Match` | `204` |

  The preview (`POST downloads/preview`) answers `sync`, what keeping the package or the sub-section in sync would do: `versions` (what
  the first run would queue: the counted versions the rules deliver that are not stored as version rows; `null` where nothing is
  counted), `delivered` (the rules deliver the package or a version of it; false means a sync would store nothing), the repository's
  `intervalSeconds` and `paused`, `existing`, the sync the subject has already, and `listedAtLookup`, true for a package whose upstream
  lists its versions only at a person's lookup (an Ollama model of ollama.com's library, Q-OLL-75). The preview of an edit
  names the sync in the request's member `sync` and is not told of that one; a sync removed meanwhile answers `404`.
- **An edit** ([Q-CUR-303](#q-cur-303--a-sync-is-edited-in-the-dialog-that-set-it-up)) changes the range, the newest so many, the
  pre-releases and the byte bound; the package or the sub-section, the runs, the pause, who set it up and when stay. Nothing stored is
  removed. What follows it:

  | The sync | What an edit starts |
  |---|---|
  | Active, no run in progress | A run with the new bounds at once, the person's as at the set-up, also while the repository's syncs are paused or an upstream's limit holds |
  | A run in progress | Nothing yet: that run ends with the bounds it started with, the next dispatch after its end starts one with the new bounds |
  | Paused | Nothing; resumed, it runs at the next dispatch |
  | Bounds equal to the sync's own | Nothing: no run, no event, the same `revision` |
- **The screens** ([Q-CUR-250](#q-cur-250--the-tab-downloads-lists-the-syncs-over-the-bulks-the-bulk-dialog-offers-once-and-keep-in-sync)):
  the preview of a bulk offers **Once** and **Keep in sync**; with a sync chosen it says under the choice "Quader downloads what is new
  every 6 hours, the interval of this repository. A sync stores only what the rules deliver and removes nothing." (the interval in the
  words a person reads: "every hour", "every 6 hours", "every day"), where `listedAtLookup` holds "New tags are found when someone looks
  the model up." after it ([api-and-ui.md](api-and-ui.md) Q-UI-2428), counts the **First run**, and says instead of setting one up that the
  repository does not deliver the package or that it is kept in sync already; the start button reads **Keep in sync**. The tab
  **Downloads** shows **Kept in sync** above **Bulk downloads** once the repository has a sync: what it keeps (the package or the
  sub-section, the range, the newest so many, who set it up), its last run (its word, "Downloading 2 new", "Nothing new", or **Waits** and
  **Not run** with why under it: "Its previous run has not ended yet.", "Docker Hub limits how often Quader may ask it."; its time,
  what it left out and **Show the run**), its next run or
  **Paused**, and the row's menu **Run now**, **Edit…**, **Pause** or **Resume**, **Remove…** for those who may (R-UI-163). **Edit…**
  opens the preview as "Edit the sync of react" with the sync's bounds in its fields and without **Once** and **Keep in sync**; it saves
  with **Save and run**, or **Save changes** where no run starts at once, and says which of the two holds. The section reads itself
  again while it is seen (R-UI-213): every 5 s while a run of a sync is in progress, every 30 s otherwise. The settings' closed section
  **Kept in sync** (`#syncs`) holds the interval in minutes, **Pause every sync of this repository** and **Stop at this many GiB stored**.
- **Audit and metrics** (R-CUR-019): `remote.sync.created`, `.updated`, `.paused`, `.resumed`, `.deleted` (transactional, no webhook, no journal); every
  run's `remote.download.started` with the member `sync`, the actor `system:download-sync` for a run the dispatch starts and the person for
  a set-up's first run and **Run now**; `quader_remote_download_sync_runs_total{repo,outcome}` (`started`, `overlapped`, `limited`,
  `bounded`, `disabled`, `paused`), `quader_remote_download_syncs{repo,state}` (`active`, `paused`); the rows count under `origin="sync"`
  in `quader_remote_downloads_total`.
- **Storage** (migration 00130; `revision` with 00324): `remote_download_syncs` (export class `data`, kept by the purge of a retired repository with its row,
  [Q-CUR-249](#q-cur-249--syncs-are-data-a-retired-repository-keeps-them-and-they-do-not-run)), `remote_download_bulks.sync_id` (null for
  another bulk and once its sync is removed) and `versions_refused`, and the origin `sync` in the checks of the bulks, the rows and the
  top bar's finished downloads.

  ```sql
  CREATE TABLE remote_download_syncs (
    id                  uuid        PRIMARY KEY,                      -- UUIDv7
    repo_id             bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    level               text        NOT NULL CHECK (level IN ('package', 'section')),
    subject             text        NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 1024),
    max_versions        integer     NOT NULL CHECK (max_versions >= 1),
    max_bytes           bigint      NOT NULL CHECK (max_bytes >= 1),
    include_prereleases boolean     NOT NULL,
    from_version        text        NULL,                             -- the range of 00129, canonical; NULL is no bound
    to_version          text        NULL,
    to_inclusive        boolean     NOT NULL DEFAULT true,
    paused              boolean     NOT NULL DEFAULT false,
    next_run_at         timestamptz NOT NULL,
    last_run_at         timestamptz NULL,
    last_outcome        text        NULL CHECK (last_outcome IN ('started', 'overlapped', 'limited', 'bounded', 'disabled', 'paused')),
    created_by          uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    revision            bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1)  -- grows with an edit, a pause and a resume; not with a run
  );
  CREATE UNIQUE INDEX remote_download_syncs_subject ON remote_download_syncs (repo_id, level, subject);
  CREATE INDEX remote_download_syncs_due ON remote_download_syncs (next_run_at) WHERE NOT paused;
  ```

Acceptance criteria:

- Unit (`internal/remotecuration/queue`, milliseconds, the store in memory and a fixed clock):
  `TestR_CUR_027_ADueSyncStartsABulkOnceAtATime` (the first run at once, the next an interval later, overlapped, disabled, paused by the
  repository, limited, bounded, a paused sync, Run now while the previous run runs, one sync per subject, `MaxSyncs`, the removal),
  `TestR_CUR_027_ASyncsExpansionLeavesOutWhatIsStoredAndWhatIsNotDelivered` (and a person's bulk of the same leaves out nothing),
  `TestR_CUR_027_ASyncsBoundsAreReplacedAndARunFollows` (an edit's run; equal bounds; a paused sync; a run in progress; a stale
  revision and a removed sync).
- Integration (area `npm`, `TestR_CUR_027_ASyncRunsAgainAndStoresWhatIsNewAndDelivered`, about 4 s, three tarballs and one the stub
  publishes; the test makes the sync due and runs the task through the system tasks' API): the first run stores the newest two; the
  stub publishes two versions and a rule blocks one; the next run, started by the system, queues only the other and counts the blocked
  one as refused, and the event names the actor `system:download-sync`; a run without news reads the package's document once and
  fetches no tarball (measured 2026-11-25: one document request, nothing else); a Reader `403`, the same subject `409 already_synced`, one
  version `422`, the third of `max_syncs_per_repository: 2` `422 too_many_syncs`, a pause, an edit (its refusals, its preview, its event and the run it starts), a removal whose runs stay as bulks; a next run a
  day ahead moves to ten minutes after the last run when the interval is lowered to 600 s, and stays when it is raised again. The
  permissions live in this case rather than in the area `repository`, since the case's stack is up already.
- Integration (area `ociremote`, `TestR_CUR_027_ASyncFetchesATagThatMovedAgain`, about 4 s, manifests of a few hundred bytes): a sync of
  the range `1.0` to `1.0`; a run of an unchanged tag costs one `HEAD` of its manifest and no `GET` or blob (measured: two requests in
  all, the tags list and the `HEAD`); the stub moves `1.0` to a new manifest; the next run stores it with its layers, the tag's entry names
  it, and the first manifest stays.
- Web unit (`remote-downloads.spec.ts`, `remote-upstream.spec.ts`, `download-words.spec.ts`, about 1 s): **Once** and **Keep in sync**,
  the first run, the interval's words, a package not delivered and one kept in sync already; the section's states, its menu, its live
  reads and a failed read; the edit: the sync's bounds in the fields, what is sent, a paused sync and one that runs, a bound refused at
  its field, a sync changed or removed meanwhile.

### R-CUR-028 · An opened package of the tab Upstream shows its documentation and the facts of its newest version, read through and not stored
Priority: **P1** · Covers: quader-only

The owner's rule of 2026-11-25 (working paper W-30, G2): "wenn die dafür notwendigen Metainformationen vorhanden sind, soll sie von uns
verwendet und dargestellt werden. Das gilt immer: Doku die mit zum Format gehört und regelmäßig vorhanden ist, soll auch bei uns umgesetzt
werden." A person who decides on the tab **Upstream** whether to allow, block or download a package reads its documentation first.

- **The facts of the newest version** (`discover.About` on `PackageInfo`, the package answer's `about`): the version they are of, the
  licence, the links (homepage, source repository, issue tracker, documentation, a licence's address, never NuGet's deprecation notice:
  [Q-NUGET-197](formats/nuget.md#q-nuget-197--the-tab-upstream-links-a-packages-licence-by-the-version-pages-rule)), the dependencies with their ranges
  and groups, and the deprecation with its message, reasons and the package to use instead. They are what the answers the lookup reads
  anyway hold, so no format sends a request for them
  ([Q-CUR-260](#q-cur-260--the-readme-is-a-call-of-its-own-the-facts-ride-on-the-lookup)); the keywords ride on the package's
  `keywords` of R-ANS-047. They are no wiki content (R-AUTHZ-034): every reader of the tab sees them. Every text is bounded plain text
  (`discover.CutAbout`); an address is kept only as an absolute http or https address without a credential (npm's git forms read as the
  https address of the same host and path, `discover.WebAddress`), at most 2,048 bytes, at most 200 dependencies.
- **The README**, read through and not stored (R-CUR-008): `GET …/upstream/readme?name=&version=` (`discover.Documented.Readme`, an optional
  call of a format's catalogue that the engine finds by assertion, ADR-291), for the version the facts name:

  | Format | What is shown | From which answer | Requests and bytes | Not possible, and why |
  |---|---|---|---|---|
  | npm | the README (Markdown); the facts of the version `latest` names; the keywords | the full package document the lookup reads; its top-level `readme` is the latest version's | none beyond the lookup: the lookup hands the README to the catalogue's cache ([Q-CUR-264](#q-cur-264--npms-readme-is-handed-over-by-the-lookup)); the document is bounded by `proxy.catalogue.max_document_bytes` | the README of an older version (the registry keeps the latest's only) |
  | NuGet | the README (Markdown); the newest registration leaf's licence, project address, tags, dependencies per target framework and deprecation | the registration the lookup reads; the README at the address `ReadmeUriTemplate/6.13.0` of the service index names | one request for the README, at most 1 MiB (`discover.MaxReadmeBytes`); the service index is read from the store where the remote holds it | a feed that announces no template has no README to show; a README on a host the repository does not reach is not asked |
  | Ansible Galaxy | a collection's README (the HTML the Galaxy rendered, sanitized as R-ANS-039); the highest version's licence, links and dependencies; the collection's deprecation | the highest version's document the lookup reads for its tags (R-ANS-047); its `docs-blob/` | one request for the docs-blob, at most its 16 MiB bound, read whole for its `collection_readme` (H-2203); a role: one request of its content document | the documentation tree of a version not stored (its plugins' pages come with the stored version, R-ANS-035) |
  | Debian | the short description of the newest version's rows | the parsed indexes (no request) | none | the long description, the homepage and the relations: the parse of the indexes does not keep them ([Q-CUR-262](#q-cur-262--debian-shows-the-short-description-the-parse-keeps-and-no-more), H-2200) |
  | Hugging Face | the model's or the dataset's card (Markdown, its front matter stripped) of the commit the lookup named | the info the lookup read, which names the commit; the card `{org}/{name}/resolve/{commit}/README.md`, a dataset's `datasets/{org}/{name}/resolve/…` | one request for the card, at most 1 MiB (`discover.MaxReadmeBytes`), through the remote's account ([formats/huggingface.md](formats/huggingface.md) R-HF-018) | the facts of R-HF-019 before the remote holds the commit: the lookup reads no card |
  | OCI | nothing beyond today's | — | none | an image carries no README; the catalogue reads no manifest of an image it lists, so the annotations are not read; a chart's README lives in its layer and is not fetched ([Q-CUR-263](#q-cur-263--an-image-shows-no-readme-and-nothing-is-fetched-for-one)) |

- **Rules of the read-through.**
  - *Security.* Everything is an upstream's content: Markdown goes through the README renderer and its sanitizer (R-UI-008), an
    upstream's HTML through the sanitizer as it is (R-ANS-039); an external image is a link ("N external images are shown as links"),
    except the operator's `ui.readme.external_image_origins`, as for a stored README; a link is a link only for http and https and leaves
    Quader with `rel="nofollow noopener noreferrer"`. No request leaves the reader's browser for the upstream: the server reads it.
  - *Hosts.* The README is asked through the catalogue's lent upstream like every request of the catalogue: only on the upstream's host, an
    `extraHosts` entry or a declared catalogue host, never from https to cleartext, within the egress rules. An address an upstream names
    (NuGet's template) that the repository does not reach is not asked: the answer is `state: unreachable` with the host, and the screen
    says that the upstream keeps the README on a host the repository does not reach
    ([Q-CUR-265](#q-cur-265--a-readme-on-a-host-the-repository-does-not-reach-is-an-answer-not-a-failure)). The Galaxy's docs-blob and a
    role's content are read at the address the remote derives for the document as a fill does (R-ANS-035, R-ANS-056).
  - *Bounds.* At most 1 MiB of a README is read (`discover.MaxReadmeBytes`), one of nothing but white space is none
    ([Q-UI-2156](api-and-ui.md#q-ui-2156--the-readme-the-server-answers-decides-the-readme-tab-for-every-format-by-one-rule)), and the
    renderer cuts at `ui.readme.max_source_bytes`; a call takes at most `proxy.catalogue.timeout`. A failure answers every fact its answer carried (R-UI-216) and never fails the package's view:
    the package and its versions are another call and show.
  - *Nothing is stored.* No cache entry, no item, no row, no audit event of a fetch; the README is kept in the catalogue's per-replica cache
    for `proxy.catalogue.cache_ttl` like a page (R-CUR-008), within `proxy.catalogue.cache_bytes`.
  - *The wiki.* The README is wiki content (R-AUTHZ-034): the handler asks the wiki of the repository for the package (the question form,
    nothing audited) before anything is sent, and the package answer's `readme` says whether to ask. A reader who may not read the wiki
    gets `readme: false`, the README call's `404`, and the sentence a stored version without a README shows
    ([Q-CUR-266](#q-cur-266--the-wiki-check-of-the-readme-is-the-handlers)).
  - *Rate limits.* The README spends the catalogue's budget (R-CUR-008) and an upstream's rate-limit answer is the call's `429` with its
    `Retry-After`; while the upstream's limit holds the repository's queue (R-CUR-011), the README is not asked and answers `state: limited`
    with `until`. The screen says either and asks again at the time; the versions show.
  - *The log.* A failure's address goes through the scrubber of logged addresses (R-OPS-013 rule 7); no credential reaches an answer.
  - *Which process asks.* The replica that answers the management call: in the chart the role `api`, in one process the role `web` or
    `all`. The README rides the catalogue's engine and its lent upstream there, as the lookup and the search do: on the role `api` the
    upstream is the background engine that role builds at its first catalogue call
    ([Q-CUR-163](#q-cur-163--the-background-engine-of-the-role-api-shares-the-caches-of-its-read-only-view)), with the repository's
    upstream client, the egress address policy and the redirect rules of that process, and the budget of the cluster limiter that every
    replica shares (R-CUR-008). No format host is needed, and the role `packages` sends nothing for it.
- **Delivery rules decide what is delivered, not what is read about**
  ([Q-CUR-267](#q-cur-267--a-package-the-rules-block-still-shows-its-documentation)): a package the rules block or do not allow shows its
  facts and its README to whoever may open the tab and read the wiki, since they decide on it.
- **Where it stands** ([Q-UI-1340](api-and-ui.md#q-ui-1340--an-upstream-packages-readme-shows-its-first-24-rem-and-the-versions-follow)):
  on the opened package, after its head (the description, the switch and the range line), the deprecation, one line of facts, the README
  under its heading with the version it is of, its first 24 rem shown and **Show the whole README** (the frame clips and never scrolls,
  R-UI-215), the dependencies folded, then the versions. Opened in a row of the search results, the README is folded too. OCI and Debian
  say in one line what is shown once a version is stored.

Acceptance criteria:

- Unit (kit check 22, `internal/formats/formattest`, milliseconds per format, canned answers of bytes to kilobytes): a format whose
  catalogue implements `discover.Documented` answers the README of the version the lookup's facts name within two reads of the upstream,
  and the facts name the case's licence; npm (the document with and without `readme`), NuGet (nuget.org with the template, a feed without
  it), Ansible Galaxy (the docs-blob of osism.sonic 2.0.1, no collection document).
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_028_TheReadmeCall`, milliseconds): a README the lookup handed over costs no
  request and is not on the package; an asked one is read once within the period and cut at the bound; an unreachable host, a failure
  (not kept) and a format without READMEs; the budget.
- Unit (`internal/formats/nuget`, `TestR_CUR_028_TheReadmeOfANuGetPackageIsAskedWhereTheTemplateNamesIt` and
  `TestR_CUR_028_TheTabUpstreamLinksANuGetLicenceByTheVersionPagesRule`; `internal/formats/ansible`,
  `TestR_CUR_028_AGalaxysFactsAndReadmes`; `internal/mirror/discover`, `TestR_CUR_028_AnAddressIsALinkOnlyForHTTPAndHTTPS`;
  `internal/api/v1`, `TestR_CUR_028_TheFactsOfAnUpstreamPackageAreTheSchemas`; microseconds): the template's address, a 404, a host the
  repository does not reach (nothing asked), a template that is no web address; a NuGet licence's link (Q-NUGET-197); a Galaxy's facts
  and a role's README; the links' rule.
- Integration (area `nuget`, `TestR_CUR_028_ANuGetPackagesReadmeIsReadThroughOnTheRolesAPIAndWeb`, about 3 s, the stub's corpus, whose
  service index names `ReadmeUriTemplate/6.13.0`): the README read once and sanitized, a template on a host the remote does not reach
  (`unreachable`), a README that fails (`502 upstream_error`), a holding limit (`limited`). Each integration case of this requirement
  runs on a replica of the role `api` and on one of the role `web` or `all`.
- Integration (area `npm`, `TestR_CUR_028_AnUpstreamPackageShowsItsReadmeReadThroughAndNotStored`, about 3 s, the stub's corpus): the
  lookup answers the facts and `readme: true`; the README answers at no further request of the stub and stores nothing; a reader of the
  artifacts without the wiki gets the facts, `readme: false` and `404`, and the stub is not asked for it.
- Unit (`internal/api/v1`, `TestR_CUR_028_AnUpstreamsReadmeIsSanitizedAsTheMarkupItIs`, microseconds): the HTML an upstream rendered
  (a Galaxy collection's docs-blob) is sanitized as HTML and answered `text/html` without its script, handler and `javascript:` link;
  Markdown is rendered and sanitized; a README the upstream cut stays `truncated`. The Galaxy's docs-blob at the address the remote
  derives is kit check 22's Ansible case, the README read once for two calls `TestR_CUR_028_TheReadmeCall`, and nothing stored and the
  role `api` the npm and NuGet integration cases.
- Web unit (`upstream-docs.spec.ts`, about 1 s): the facts line, a link only for http and https, the README read once per package and
  version, folded in a row, a reader without the wiki, an unreachable host, a rate limit, a failure, the budget, OCI and Debian.
- Renders (`repository-npm-upstream-readme`, `repository-nuget-upstream-readme`, `repository-ansible-upstream-readme`, in German too).

### R-CUR-029 · Where the upstream answers no search, the tab Upstream links the provider's own search and says how to enter a name
Priority: **P1** · Covers: quader-only

The owner's complaint of 2026-12-13: on a Terraform remote, `gitlabhq/gitlab` answered `404 catalogue_not_found`, although it is the
name the registry's page shows. His words: "Wenn der Terraform Upstream "gitlabhq/gitlab" nicht findet, was soll dann eingegeben werden?
Gerade bei den Remotes die keine Suche unterstützen, braucht es einen Link zur Suche beim Anbieter und eine Aufklappbare Anleitung wie das
entsprechende Remote gefunden werden und eingesetzt werden kann." A person on a remote whose upstream answers no search (R-CUR-007, `search: none`) needs to know where
to find a name and in which form to enter it.

```mermaid
flowchart LR
  P[Person] -- opens --> S["Search on the provider's site<br/>(new tab, the field's text as query)"]
  S -- "copies the name, the install<br/>command or the page's address" --> F[Look up field]
  F -- text --> L{"format reads<br/>the shape?<br/>(Q-CUR-286)"}
  L -- no --> V["422 validation_failed on /name<br/>screen lists the shapes"]
  L -- "name, version" --> U{upstream has it?}
  U -- no --> N["404 catalogue_not_found<br/>screen offers the site again"]
  U -- "not in the indexes read" --> X["404 catalogue_not_indexed<br/>screen says how an index is read"]
  U -- yes --> K["the package; the address<br/>names the stored name;<br/>the version stands in the filter"]
```

- **The site's search** ([Q-CUR-273](#q-cur-273--the-format-names-the-search-of-a-well-known-upstreams-site-only-where-the-protocol-offers-none)):
  `discover.CatalogueCaps.Sites`, a list of `discover.SiteSearch` (`kind` `packages`, `providers` or `modules`, an https `url`, the
  `query` parameter that carries the field's text or none), named by the format for a well-known upstream only. The engine keeps a site
  only where the capability is `search: none` and drops one that is not https, carries a user or a fragment, or whose parameter is not
  letters alone (`discover.ValidSiteSearch`). An upstream without a known site (a registry without a preset, a private index) names
  none. Where the configuration can protect a term from the upstream (a blocking rule, an exclude pattern, a global claim under the
  remote refusal), the engine drops the parameter, so the link opens the site's search without the field's text
  ([Q-CUR-279](#q-cur-279--a-sites-search-carries-the-typed-text-only-where-nothing-can-be-protected)). The sites, each answered `200`
  without a session on 2026-12-13:

  | Format | Upstream | Site's search |
  |---|---|---|
  | Terraform | registry.terraform.io | providers `https://registry.terraform.io/search/providers?q=`, modules `…/search/modules?q=` |
  | Terraform | registry.opentofu.org | providers `https://search.opentofu.org/providers`, modules `…/modules` (the site searches in the page, no query) |
  | Go | proxy.golang.org | `https://pkg.go.dev/search?q=` |
  | Maven | Maven Central | `https://central.sonatype.com/search?q=` |
  | Maven | Google's Maven repository | `https://maven.google.com/web/index.html` (no query) |
  | Maven | the Gradle Plugin Portal | `https://plugins.gradle.org/search?term=` |
  | PyPI | pypi.org | `https://pypi.org/search/?q=` |
  | Ollama | registry.ollama.ai | `https://ollama.com/search?q=` |
  | Ollama | Hugging Face's Ollama view | `https://huggingface.co/models?library=gguf&search=` |
  | OCI | ghcr.io | `https://github.com/search?type=registrypackages&q=` |
  | OCI | GitLab | `https://gitlab.com/explore/projects?name=` |

- **The guide** ([Q-CUR-274](#q-cur-274--the-guide-is-a-code-the-screen-writes-in-its-language)): `discover.CatalogueCaps.Guide`, a code
  of `discover.NameGuides()` (`terraform`, `goModule`, `maven`, `gradlePlugin`, `pypi`, `ollama`, `dockerHub`, `ghcr`, `gitlab`,
  `ociImage`, `npm`, `nuget`, `galaxy`, `cargo`, `composer`, `pub`, `conan`, `vsx`, `hex`), named per upstream by every format with package names; the screen writes the steps (where the
  site shows the name) and the shapes the lookup takes, each with an example, in its own language, as for `searchHint` (Q-CUR-166). The
  engine clears a code it does not know.
- **The names the lookup takes** ([Q-CUR-275](#q-cur-275--terraform-takes-the-names-its-registrys-pages-show-a-module-included),
  [Q-CUR-277](#q-cur-277--the-other-formats-take-what-their-sites-show-and-refuse-what-they-cannot-read)) are the forms the provider's
  page shows. The answer names the package by its stored name, and the screen puts that name into the address (`?name=`), so a refusal's
  link (R-CUR-004) and the address of a looked-up package agree:

  | Format | Takes | Refused as of no shape |
  |---|---|---|
  | Terraform | a provider `gitlabhq/gitlab`; its origin address `registry.terraform.io/gitlabhq/gitlab`, the host in any case; a module `terraform-aws-modules/vpc/aws`, with or without the host, its system in any case | one or four parts without the host; the address of another registry (the detail names both hosts) |
  | Go | a module path `github.com/spf13/cobra` | a path `modpath.Check` refuses (`cobra`) |
  | Maven | `groupId:artifactId`; `groupId:artifactId:version` (the version is dropped); on the Gradle Plugin Portal a plugin ID `com.gradleup.shadow`, looked up as its marker `com.gradleup.shadow:com.gradleup.shadow.gradle.plugin` | a name without a colon outside the portal; a part Maven's layout refuses |
  | PyPI | a project `requests`; a requirement `requests==2.32.3` (the version is dropped) | a name PEP 508 refuses (`six/1.17.0`) |
  | Ollama | `llama3.2` (the library's), `jmorgan/llama3.2`, either with `:<tag>`; with `ollama.com/`, `registry.ollama.ai/`, `hf.co/` or `huggingface.co/` before it | a name of no model (`library/smol lm`) |
  | OCI | an image `bitnami/redis`; a pull reference with the registry's host before it and a `:tag` or `@digest` after it | a name the distribution rules refuse (`Gitlab Runner`) |
  | npm, NuGet, Ansible Galaxy | the name as before | — (their upstreams answer a search; the guide is shown where a feed answers none) |
  | Cargo | a crate's name `serde` in any case, also with every `-` written `_` or every `_` written `-`, as Cargo tries it ([formats/cargo.md](formats/cargo.md) Q-CARGO-48) | a name the crate grammar refuses (`kit core`) |
  | Composer | a package's name `monolog/monolog` in any case, looked up in lower case, the only spelling Composer asks; `name:constraint` ([formats/composer.md](formats/composer.md) R-COMPOSER-003, R-COMPOSER-018, Q-COMPOSER-38) | a name the package grammar refuses (`monolog`, `kit core`, `ext-json`) |
  | pub | a package's name `http` as written, the spelling the upstream's listing is asked by ([formats/pub.md](formats/pub.md) R-PUB-003, Q-PUB-42) | a name the name rule refuses (`kit core`, `9lives`, `class`) |
  | Conan | a recipe's name `zlib` in any case, looked up in lower case; a reference `zlib/1.3.1` ([formats/conan.md](formats/conan.md) R-CONAN-003, R-CONAN-020, Q-CONAN-60) | a name R-CONAN-003 refuses (`Kit Core`, `z`) |
  | VS Code extensions | an extension's ID `redhat.vscode-yaml` in any case, looked up folded ([formats/vsx.md](formats/vsx.md) R-VSX-003, [Q-ARCH-1443](architecture.md#q-arch-1443--the-contract-gains-the-guide-vsx)) | an ID R-VSX-003 refuses (`redhat`, `kit core`) |
  | Hex | a package's name `phoenix_html`, looked up as written ([formats/hex.md](formats/hex.md) R-HEX-003, [Q-ARCH-1488](architecture.md#q-arch-1488--the-contract-gains-the-guide-hex)) | a name R-HEX-003 refuses (`phoenix-html`, `phoenix 1.8`) |

- **What a person copies** ([Q-CUR-286](#q-cur-286--a-lookup-reads-what-a-person-copies-as-the-name-it-holds)) is read as the name
  it holds, by the format's `discover.LookupReader` before the guard and before any request: an install command of the format's
  clients (a leading `sudo`, a shell prompt, a notebook's `!` and the flags between and after its words passed over; the first of
  commands joined by `&&`, `;` or `|`), the address of a page of a provider's site that shows one package, and the lines a build file
  declares a dependency with. A version the text names is answered as `askedVersion` and filters the first page
  ([Q-CUR-288](#q-cur-288--the-version-a-lookups-text-names-filters-its-first-page)); the address names the stored name alone. Each
  format's unit test reads its own commands and pages:

  | Format | Commands | Pages and lines |
  |---|---|---|
  | OCI | `docker`, `podman`, `nerdctl` `pull`, `image pull`, `run`, `container run` | `hub.docker.com/_/nginx`, `…/r/bitnami/redis`, `…/layers/<ns>/<name>/<tag>`; `quay.io/repository/<ns>/<name>`; GitHub's `…/pkgs/container/<name>` and `…/packages/container/<name>`; GitLab's `…/container_registry` |
  | npm | `npm install`, `npm i`, `npm add`, `npm view`, `npx`, `yarn add`, `pnpm add`, `bun add` and their kin | `npmjs.com/package/<name>[/v/<version>]`; `name@version` |
  | PyPI | `pip install`, `python -m pip install`, `uv add`, `uv pip install`, `poetry add`, `pipx install`, `pdm add` and their kin | `pypi.org/project/<name>[/<version>]`; a PEP 508 requirement with extras and markers |
  | Maven | — | `central.sonatype.com/artifact/…`, `mvnrepository.com/artifact/…`, `search.maven.org/artifact/…`, `plugins.gradle.org/plugin/<id>`; a POM's `<dependency>`, a Gradle `implementation("g:a:v")`, a plugin's `id("…") version "…"`, sbt's `"g" % "a" % "v"`, a Maven-2 layout address |
  | Go | `go get`, `go install`, `go run`, `go mod download`, `go doc` | `pkg.go.dev/<path>[@<version>]`, `github.com/<owner>/<repo>` |
  | Cargo | `cargo add`, `cargo install`, `cargo binstall`, `cargo info` | `crates.io/crates/<name>`, `docs.rs/…`, `lib.rs/crates/<name>`; a `Cargo.toml` line |
  | Terraform | `terraform init`, `tofu init` (no name) | `registry.terraform.io/providers/…` and `…/modules/…`, `search.opentofu.org/provider/…` and `…/module/…`; a `source = "…"` with `version = "…"`; a provider type alone ([Q-CUR-292](#q-cur-292--a-terraform-provider-type-alone-is-hashicorps)) |
  | Ansible | `ansible-galaxy collection install`, `ansible-galaxy role install`, `ansible-galaxy install`, `… info` | Galaxy's `ui/repo/published/<ns>/<name>` and `ui/standalone/roles/<owner>/<name>`; `ns.name:version` |
  | Hugging Face | `huggingface-cli download`, `hf download` (`--revision` the version, `--repo-type dataset` a dataset), `git clone` | `huggingface.co/[datasets/]<owner>/<name>[/tree/<rev>]`, `hf.co/…`; `from_pretrained("…")`, `model="…"`, `repo_id="…"` (with `repo_type="dataset"` a dataset), `load_dataset("…")`; `hf://[datasets/]<owner>/<name>[@<rev>]`; `datasets/<owner>/<name>` ([formats/huggingface.md](formats/huggingface.md) R-HF-048) |
  | Helm | `helm install`, `upgrade`, `template` (the last argument), `pull`, `fetch`, `show`, `inspect` (`--version` the version) | `artifacthub.io/packages/helm/<repo>/<chart>[/<version>]`; a `repo/chart` reference |
  | Debian | `apt install`, `apt-get install`, `aptitude install`, `apt show`, `apt-cache show`, `policy`, `madison`, `apt download` | `packages.debian.org/…/<name>`, `packages.ubuntu.com/…/<name>`; `name=version`, `name/suite`, `name:arch` |
  | RPM | `dnf install`, `dnf in`, `dnf info`, `dnf download`, `yum install`, `yum info`, `microdnf install`, `zypper install`, `zypper in` | `packages.fedoraproject.org/pkgs/<src>/<name>` |
  | apk | `apk add`, `apk info`, `apk fetch`, `apk search` | `pkgs.alpinelinux.org/package/<branch>/<repo>/<arch>/<name>`; `name=version` |
  | Conda | `conda`, `mamba`, `micromamba` `install` and `create`, `conda search`, `pixi add`, `pixi global install` | `anaconda.org/<channel>/<name>`, `prefix.dev/channels/<channel>/packages/<name>`; a match spec `channel::name=version` |
  | Composer | `composer` (or `php composer.phar`) `require`, `r`, `req`, `global require`, `create-project`, `show`, `info`, `update` | `packagist.org/packages/<vendor>/<name>[#<version>]`; Drupal.org's `drupal.org/project/<project>[/releases/<release>]` as `drupal/<project>` (core's as `drupal/core`); `name:constraint`, a constraint naming a version only where it is one exactly ([formats/composer.md](formats/composer.md) Q-COMPOSER-38) |
  | Dart and Flutter (pub) | `dart pub` and `flutter pub` `add`, `global activate`, `unpack`, `cache add` (`--version` the version) | `pub.dev/packages/<name>[/versions/<version>]`, `pub.dev/documentation/<name>[/<version>]`; a descriptor `<name>:<version>` or `<name>:{hosted: …, version: …}`, with `dev:` or `override:` before it; a line of a `pubspec.yaml` |
  | Conan | `conan install` and `conan graph info` with `--requires` or `--tool-requires`; `conan download`, `list`, `search`, `inspect` with a reference | `conan.io/center/recipes/<name>[?version=<version>]`, `conan.io/center/<name>`; a reference `name/version[@user/channel]`, its `#revision` and `:package_id` passed over, a range naming no version ([formats/conan.md](formats/conan.md) Q-CONAN-60) |
  | NuGet | `dotnet add package`, `dotnet package add`, `paket add`, `nuget install`, `[NuGet\]Install-Package`; PowerShell's `Install-Module`, `Install-PSResource`, `Save-Module` and their kin; `choco install`, `upgrade`, `info`, `download` | `nuget.org/packages/<id>[/<version>]`, `powershellgallery.com/packages/…`, `community.chocolatey.org/packages/…`, each gallery's `api/v2/package/…`; a `PackageReference`, `PackageVersion` or `packages.config` line, `#r "nuget: …"`, `#:package <id>@<version>`, Cake's `#addin`/`#tool nuget:?package=…` |

- **Not found and no shape** ([Q-CUR-276](#q-cur-276--a-name-of-no-shape-is-refused-on-name-before-any-request)): a name of
  no shape the format reads answers `422 validation_failed` with the field error `/name`, whose detail names the shapes with an example
  (`formats.NameShapeError`), before a request reaches the upstream and without a count of the catalogue's metric. A well-formed name
  the upstream does not have stays `404 catalogue_not_found`; a name a format answers from the indexes it read (Debian, RPM, apk) and
  none lists answers `404 catalogue_not_indexed` with `indexesRead`
  ([Q-CUR-287](#q-cur-287--where-the-upstream-looks-no-name-up-a-miss-says-what-quader-read)). The screen says the first as "The lookup
  does not read this name. It takes:" with the guide's shapes, the second as "The upstream has no package named …" with the site's
  links, the third as what Quader read and how an index is read ([api-and-ui.md](api-and-ui.md) Q-UI-2389). A request's check of its
  subject (R-CUR-015) and a bulk's expansion (R-CUR-010) take the package's name, not a copied text, and pass a `422` on.
- **The screen** (R-CUR-018): where the capability is `none`, the sentence under the field is followed by one link per site ("Search
  providers on registry.terraform.io"), opened in a new tab (`rel="nofollow noopener noreferrer"`) with the field's text in the site's parameter;
  below the field the disclosure **How to find a package's name**, closed by default, holds the guide's steps and shapes.

Acceptance criteria:

- Unit (kit check 22, `internal/formats/formattest`, milliseconds per format, no data beyond the case's name): the caps name a guide of
  the list wherever the search is `none`, no site beside a search and only sites `discover.ValidSiteSearch` accepts; a case's
  `Malformed` name answers `422 validation_failed` on `/name` without a read of the upstream (Terraform, Go, Maven, PyPI, Ollama, OCI's GitLab
  case).
- Unit (one per format, microseconds to milliseconds, canned documents of bytes): Terraform's name forms, a module's versions and the
  probe of a module by the archive its source is stored as, each registry's sites
  (`TestR_CUR_029_ATerraformLookupTakesTheNamesTheRegistryShows`, `TestR_CUR_029_AModuleVersionIsDownloadedByItsStoredArchive`,
  `TestR_CUR_029_EachRegistryNamesTheSearchOfItsSite`); Maven's coordinates and the plugin ID
  (`TestR_CUR_029_AMavenLookupTakesTheCoordinatesTheSitesShow`); Ollama's names
  (`TestR_CUR_029_AnOllamaLookupTakesTheNamesTheSitesShow`); OCI's pull references
  (`TestR_CUR_029_AnImageLookupTakesTheReferenceAPullCommandNames`); PyPI's requirement
  (`TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows`); Go's site (`TestR_CUR_029_TheGoModuleMirrorNamesPkgGoDev`).
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_029_TheEngineOffersASiteOnlyWhereThereIsNoSearchAndPassesAShapeError`,
  milliseconds): a site beside a search, an unsafe site and an unknown guide are dropped; a shape error passes as `422 validation_failed` and
  counts no outcome.
- Unit (`internal/remotecuration/catalogue`, `TestR_CUR_029_ASiteSearchCarriesNoTextWhereTheGuardCanProtectATerm`, microseconds): a site
  keeps its parameter where nothing can be protected and loses it where something can or the guard cannot be read.
- Unit (`internal/api/v1`, `TestR_CUR_029_TheGuidesAndSiteKindsOfTheAPIAreTheCatalogues`, microseconds): the API's enums of `guide` and
  of a site's `kind` are the catalogue's lists.
- Unit (the reading of copied text, microseconds, strings alone): the shared part
  (`TestR_CUR_029_ALookupReadsACopiedCommandOrPageAsTheNameItHolds` in `internal/mirror/discover`, a made-up tool), the engine's order
  of reading, guard and request and the asked version (`TestR_CUR_029_ALookupIsReadBeforeTheGuardAndShowsTheVersionItNames`), and one
  test per format of its commands and pages (`TestR_CUR_029_AnImageLookupReadsAPullCommandAndTheImagesPage`,
  `TestR_CUR_029_AnNpmLookupReadsNameAtVersionAnInstallCommandAndThePackagesPage`,
  `TestR_CUR_029_APyPILookupTakesTheNameAndTheRequirementPypiOrgShows`,
  `TestR_CUR_029_AMavenLookupReadsABuildFilesDependencyAndTheArtifactsPage`, `TestR_CUR_029_AGoLookupReadsGoGetAndThePageOfPkgGoDev`,
  `TestR_CUR_029_ACargoLookupReadsCargoAddCargoTomlAndTheCratesPage`,
  `TestR_CUR_029_ATerraformLookupReadsTheRegistrysPageAndAConfigurationsSource`,
  `TestR_CUR_029_AnAnsibleLookupReadsAnsibleGalaxyAndGalaxysPage`,
  `TestR_CUR_029_AHuggingFaceLookupReadsTheModelsPageAndItsDownloadCommand`, `TestR_CUR_029_AHelmLookupReadsHelmInstallAndTheChartsPage`,
  `TestR_CUR_029_ADebianLookupReadsAptAndThePackagesPage`, `TestR_CUR_029_AnRPMLookupReadsDnfYumAndZypper`,
  `TestR_CUR_029_AnApkLookupReadsApkAddAndThePackagesPage`,
  `TestR_CUR_029_ACondaLookupReadsAMatchSpecTheInstallCommandAndThePackagesPage`); kit check 22 reads the case's name through the
  reader as itself and its malformed name as the shape error.
- Web unit (`remote-upstream.spec.ts`, three cases, about 1 s): the site links with the field's text, the disclosure closed and opened, the
  not-found sentence with the links, the stored name in the address; a name of no shape lists the shapes; a copied command looked up as
  the package it names, the stored name in the address and the version in the filter.
- Renders: a Terraform remote's tab with the disclosure open and the not-found answer, a Go and a Maven remote, both schemes, 390, 1024
  and 1440 px, English and German; the manual's shot `remote-upstream-name-guide`.

### R-CUR-034 · A failure says whose it is and whether another attempt can change it
Priority: **P1** · Covers: quader-only

Decided by the owner on 2026-12-20, after a model's download failed on Quader's own layer bound and the tab Downloads called it
"Fehler des Upstreams · `upstream_failed`", attempt 4 of 5: "Es muss möglich sein, am Fehler zu erkennen, was das Problem war."
(the whole order in [api-and-ui.md](api-and-ui.md) R-UI-299). What the failure's members must be, so that a screen and a script can say it:

- **Whose failure** (`side`, from the class): `upstream` (the upstream answered, and its answer is the cause: not found, the account
  refused, a limit, its own failure, an answer the protocol does not allow, bytes that do not match), `connection` (no answer came: the
  name, the connection, TLS, a body cut short), `quader` (Quader decided: a bound, a policy, a gate, the remote's configuration, the
  storage, the circuit, an error of its own). A refusal by Quader is never `upstream`: `upstream_digest_missing` is `gate_refused` at the
  step `gate`, because the remote's checksum policy decides before the file is asked for (R-REPO-041).
- **Two classes more** in R-CUR-011's closed list ([Q-CUR-311](#q-cur-311--an-unspecific-code-is-classified-by-the-exchange-the-attempt-saw-and-a-bound-by-a-mark-it-carries)):
  `upstream_invalid`, side `upstream`, at the new step `parse` after `body`: the upstream answered with a success, and what it sent is not
  what the protocol says (a manifest that does not parse, an HTML page where JSON belongs, a document the format refuses); and
  `configuration`, side `quader`: the remote's own configuration stops the request (`upstream_secret_unavailable`, `upstream_loop`,
  `certificate_host_refused`).
- **A bound is Quader's.** A bound Quader sets (the layers of a model, a document's or a file's size, the entries of a page, a download's
  time) carries `bound` `{"key", "limit", "value"}` from where it is decided, through every wrapper of a format: class `bound`, side
  `quader`. `key` is one of a closed list, one key per distinct bound (`errs.BoundKey`, the OpenAPI enum `RemoteDownloadBoundKey`), which
  the screen words in its language ([Q-CUR-330](#q-cur-330--a-bound-is-named-by-a-key-of-a-closed-list-and-worded-by-the-screen)). The bound also says who raises it,
  `raisedBy` (`nobody`, `operator` or `repository`), and the setting that does, `setting`. The last word of a key is its unit: a size reads as a
  size, never as a count of bytes ([Q-CUR-56420](#q-cur-56420--a-reader-names-the-bound-it-means-and-the-last-word-of-a-key-is-its-unit)). A remedy is named
  only where the bound says so ([Q-CUR-27530](#q-cur-27530--a-failed-download-names-a-remedy-only-where-its-bound-says-who-raises-it)). What a client of the format reads is unchanged (an Ollama client still reads `MANIFEST_INVALID` where the protocol says so).
  A document above its size limit names whose limit it was, and a head above 256 KiB is a bound at the step `request`
  ([Q-REPO-742](repositories-and-proxy.md#q-repo-742--the-smallest-document-limit-applies-and-an-artifacts-stays-the-repositorys),
  [Q-ARCH-1594](architecture.md#q-arch-1594--the-head-of-an-answer-is-read-up-to-256-kib)).
- **An unspecific code is classified by what the attempt saw.** The engine records each exchange of an attempt with the upstream (R-CUR-035).
  A format's error with an unspecific code (`upstream_error`, `upstream_failed`, or no error of Quader's shape) takes its class from the
  attempt's last exchange: a success read whole is `upstream_invalid` at `parse`, with that exchange's address, status and bytes; an answer
  whose status is no success takes the class of its status (R-REPO-029's `classifyStatus`); no answer leaves the class to the transport's
  error, as today, and without one to the code's own (`upstream_error`, retried). Every fetch of a format is such an exchange, a Terraform
  module's over SSH included. The circuit keeps counting a success the format refused as an answer: the upstream is reachable.
- **What a reader of Quader's refuses is Quader's refusal** ([Q-CUR-46470](#q-cur-46470--what-a-reader-of-quaders-refuses-is-quaders-refusal-whatever-its-wrapper-says)):
  an archive or a document a reader of Quader's refuses, and one a rule of the format refuses, is `content_refused` at `parse`, not
  retried, whatever code the format's answer carries, and the detail says the reader's own reason. A code with a class of its own keeps
  it: a digest, a signature, a gate, a format's code for an invalid document. The client reads the format's answer unchanged.
- **A moved path** a background download does not follow is `upstream_moved`, class `upstream_unexpected`; a package the upstream has under
  another name is `upstream_package_renamed`, the same class, step `status`, not retried (Q-CUR-66930).
- **A failed integrity check** and a package that is another one say the address and the status of the answer that carried them.
- **An error of Quader's database or of the replica's disk** while a file is checked or stored is `internal`, never the upstream's, and is
  retried.
- **A body cut short** is `network` at `body`, code `upstream_body_short`, with `received` and `expected`, also where a format reads or
  rewrites the body while it arrives: the failure of a transfer is no reader's refusal and is never remembered as one.
- **Every code has its row.** Each code the engine or a format raises with an upstream kind has its own row in the classification
  (`classOf` of [failure.go](../../internal/proxy/failure.go)); a code without one fails a test. The rows that change:

  | Code or case | Today | Becomes |
  |---|---|---|
  | a format's reader refuses a success it read (`ollama_manifest_invalid`, `malformed_request` of a reader) | `internal`, step `plan`, retried | `upstream_invalid`, `parse`, not retried |
  | a format's bound raised under an unspecific code (Ollama's layer bound and about a dozen more) | `upstream_error`, retried | `bound`, not retried |
  | `upstream_tls_failed`, `upstream_ssh_host_key_refused` | `upstream_error`, retried | `tls`, not retried |
  | `upstream_loop`, `upstream_secret_unavailable`, `certificate_host_refused` | `upstream_error`, `network`, `internal`; retried | `configuration`, not retried |
  | `catalogue_answer_too_large` | `upstream_error`, retried | `bound`, not retried |
  | `deb_release_invalid` | `upstream_error`, retried | `upstream_invalid` (`bound` where it names one), not retried |
  | `deb_index_mismatch`, `terraform_upstream_unverified` | `upstream_error`, retried | `integrity`, not retried |
  | `terraform_module_source_refused` | `upstream_error`, retried | `content_refused`, not retried |
  | `content_refused` | step `verify` | step `parse` |
  | `preempted` | `upstream_rate_limited`, side `upstream` | `internal`, side `quader` |
  | a reader's refusal under `upstream_package_mismatch` or an unspecific code | the wrapper's class | `content_refused`, `parse`, not retried |
  | `quota_exceeded` | `storage`, retried | `storage`, not retried |
  | `download_timeout` | `bound`, never retried | `bound`, retried while each attempt stores something |

- **The retry decision** (`retry`, [Q-CUR-312](#q-cur-312--an-attempt-is-retried-only-where-another-can-end-otherwise)):
  `{"decision", "reason", "at"}`. `retry` with reason `may_pass` (`upstream_error`, `network`, `circuit_open`, `storage` but
  `quota_exceeded`, `internal`, and of `bound` the key `read_seconds`, a file not read in time) or `progress` (`download_timeout` after an attempt that stored a file or staged bytes of one) and `at` the next attempt's
  time; `none` with `repeats` (every other class: the same request meets the same answer, decision or bound) or `attempts_spent`; `held`
  with `limit_holds` (the upstream's rate limit, which holds the queue) or `turn_waits` (no turn free under the remote's own pace, or a
  client's fetch went first; not for a run that only waited through the job's time, R-CUR-011): the attempt is not counted. R-CUR-011's
  retries follow it. A person's
  **Retry** starts the row again whatever the decision.
- **Quader's sentence says the side.** `detail` names who decided: "Quader does not take this model: its manifest names 12,000 layers,
  more than the 10,000 it reads. Another attempt ends the same." It never says "the upstream answered with an error" of a refusal of
  Quader's.

Status: built in part by DL-WHY-1 on 2026-12-21: the classes `upstream_invalid` and `configuration`, the step `parse`, the members `side`, `retry`, `bound`, `received` and `expected`, the engine's record of each answer of an attempt ([attemptlog.go](../../internal/proxy/attemptlog.go)), `errs.WithBound` found through the cause chain, `upstream_body_short`, every row of the table but the formats' bounds, the census of the codes (36 on 2026-12-21), the retry decision of a run and of a bulk's expansion, Quader's sentence by side. An answer a format refused while it was read (no success read whole) takes the class of its status; a client's pre-emption is Quader's own ([Q-CUR-94100](#q-cur-94100--a-download-quader-held-back-itself-says-so)) and no attempt ([Q-CUR-94110](#q-cur-94110--a-run-that-waited-for-its-turn-is-no-attempt-and-a-running-one-says-until-when-it-waits)). The formats' bounds and wrappers built by DL-WHY-4 on 2026-12-21: Ollama (a model's layers, a list's children, a manifest's bytes, the cause kept through `manifestRefused`), OCI (a manifest's descriptors and bytes, a document's bytes, a tags list's entries, a token's bytes, an index a mirror takes), Debian (a release document's bytes), Go (a `go.mod`'s and a module zip's bytes, the cause kept in `refusal`), PyPI (a provenance's bytes), generic (a name's bytes and redirects), Ansible (a role document held for the rewrite), Terraform (the lines of a SHA256SUMS, its signature's bytes, the cause kept in `archiveError` and `docsError`) Helm (an `index.yaml`'s bytes and versions), VS Code extensions (a JSON document's, a `.sha256`'s and a key's bytes, a `.vsix`'s two members, a `.sigzip`'s members, an extension's pages past 5,000 versions and platforms, the cause kept through `upstreamMismatch` and `signatureInvalid`) and, at its landing, CRAN (an index's bytes, entries, field names and cells, a document's bytes, an `archive.rds`'s bytes, items and depth, the cause kept through `archiveRefused`) and the Hex package tarball's reader (the tarball's bytes, its members' declared and own bytes, a term's levels in `metadata.config`, the bytes, entries, entry names and ratio of `contents.tar.gz`); each value is the count where it is known, else where the reader stopped ([Q-CUR-317](#q-cur-317--a-bounds-value-is-the-count-where-it-is-known-and-where-the-reader-stopped-where-it-is-not)). Kit check 28 holds that other bytes of a fetched file are refused as `integrity` ([Q-ARCH-1450](architecture.md#q-arch-1450--kit-check-28-holds-a-refusal-of-other-bytes-to-the-class-integrity)). Not marked, by reason: conda's merge bounds, which no download reads (an index build and a virtual listing); a bound of a client's upload (Hex's and VS Code extensions' publishes mark theirs, with keys of the same list); and a code that is already class `bound` (`item_too_large`, `catalogue_answer_too_large`). Every bound of the shared readers of `internal/formats/untrusted` carries its key since SRF-BOUNDKEYS-1 (2026-12-31, [Q-CUR-56420](#q-cur-56420--a-reader-names-the-bound-it-means-and-the-last-word-of-a-key-is-its-unit)); their counts of a document's lines, of a JSON document's values and of a list's entries carry `upstream_document_lines`, `upstream_document_values` and `upstream_list_entries` since 2026-12-23, and so do Conan's manifest and CRAN's checksum lists, a PyPI page's files, a Terraform version list's versions and the values of an Ansible role document; the size of a PyPI page and of a Terraform document carries `upstream_document_bytes`. Since DL-WHY-9 (2026-12-21) a bound carries a key of [bounds.go](../../internal/errs/bounds.go) in place of its English words (42 keys; [Q-CUR-330](#q-cur-330--a-bound-is-named-by-a-key-of-a-closed-list-and-worded-by-the-screen)). Since SRF-BOUNDSENTENCE-1 (2026-12-30) every bound of an archive's reader, the limits on a file's size and every raise of `upstream_item_too_large` carry one, and a key says who raises it ([Q-CUR-27530](#q-cur-27530--a-failed-download-names-a-remedy-only-where-its-bound-says-who-raises-it)).

Acceptance criteria:

- Unit (`internal/proxy`, `TestR_CUR_034_AFailureSaysWhoseItIs`, milliseconds, `httptest` answers of a few hundred bytes): every row of the
  table; a `200` whose document the adapter refuses is `upstream_invalid` at `parse` with the address, the status and the bytes; a `503` a
  format reports under its own code is `upstream_error` at `status`; a body cut at 100 of 300 bytes is `upstream_body_short` with both
  counts; a bound wrapped twice is `bound` with its key, limit and value.
- Unit (`internal/proxy`, `TestR_CUR_034_EveryUpstreamCodeHasItsClass`, about 1 s, the syntax trees of `internal/formats`, `internal/proxy`,
  `internal/formathost`, `internal/hopmark` and `internal/outbound`): every code raised there with the kind `UpstreamFailed` or
  `UpstreamTimeout` has a row of `classOf` (35 codes on 2026-12-20).
- Unit (`internal/remotecuration/queue`, `TestR_CUR_034_TheRetryDecision`, milliseconds, the memory store and a fixed clock): each class's
  decision and reason; `download_timeout` with and without progress; the end at `max_attempts` says `attempts_spent`.
  `TestR_CUR_011_ARunThatWaitedForItsTurnIsNoAttempt`: six runs that end in such a wait count none of the row's attempts and hold no other
  row, five failures of the upstream end it. `TestR_CUR_011_ARunThatOnlyWaitedThroughTheJobsTimeIsAnAttempt`: one that the job's time ended
  with nothing stored counts, with a growing back-off, and the last ends the row; one among them that stored or staged something does not.
- Unit (`internal/formathost`, `TestR_CUR_011_ARunSaysThatItWaitsForItsTurn`, milliseconds, a clock of its own): a run waits for its turn
  and goes on, its download shows the wait of the pace for as long as it lasts, and a run that is stopped meanwhile says what it waited for.
  `TestR_CUR_011_ARunAwaitsATurnOnlyWhileOneOfItsWaitsIsOpen`: a wait that ended with its request is none, and of two the open one stays.
- Integration (area `postgres`, `TestR_CUR_011_TheRowCountsOnlyItsAttempts`, milliseconds, four rows): a rate limit, a turn of the pace and
  a client's fetch leave `attempts` as it was, a failure of the upstream raises it, and only the rate limit writes `remote_download_limits`.
- Unit (`internal/formats/ollama`, `TestR_CUR_034_AModelAboveTheLayerBoundIsQuadersBound`, milliseconds, a manifest of one more
  descriptor than the bound built in memory): `bound` with the bound's key, limit and count, not retried.
- Unit (`internal/errs`, `TestR_CUR_034_EveryBoundNamesAKeyOfTheList`, about 0.2 s, the syntax trees of `internal` and `cmd`): the keys
  are distinct; every `errs.WithBound` names a declared key, never a literal; no key is made outside the list.
- Unit (`internal/api/v1`, `TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes`, milliseconds): the OpenAPI enum is the code's list, in its
  order. `internal/remotecuration`, `TestR_CUR_034_QuadersSentenceNamesTheBoundByItsKey`: Quader's sentence words a key, and says an
  unknown key without a name.
- Vitest (`download-words.spec.ts`, milliseconds): every key has words of its own in English and in German; an unknown key reads "Quader
  refused what the upstream sent: 12, more than Quader's limit of 10." without a name.
- Kit (check 28's tampered file, every remote format, microseconds; the failure "R-CUR-034 a tampered file is integrity"): the class is
  `integrity`; `TestR_CUR_034_TheKitsIntegrityCodesAreTheQueues` (`internal/formats/formattest`, milliseconds) holds the kit's list of
  integrity codes to the queue's rows.

### R-CUR-035 · An attempt keeps what it saw, and the row its attempts
Priority: **P1** · Covers: quader-only

What R-UI-299 shows and R-CUR-036 answers is kept with the row
([Q-CUR-313](#q-cur-313--what-an-attempt-saw-is-kept-in-the-rows-failure-bounded-and-goes-with-the-row)):

- **The attempt's members**, added to R-CUR-011's `failure`: `side`, `retry` and `bound` (R-CUR-034); `received` and `expected`, the bytes
  of the failing body and those its `Content-Length` or the plan named; `continuedFrom`, the byte the failing file went on from, and
  `restarted`, why a cut file started again ([storage.md](storage.md) R-STOR-118); `exchanges`, at most two (the plan's last document and the failing
  file's request), each `{"role": "plan" | "file", "method", "address", "status", "contentType", "received", "expected", "ms",
  "answeredHost"}`, the address without its query, the content type at most 100 bytes, `answeredHost` the host a redirect ended at,
  without path and query; `trace`, the trace ID of the run (a job's run continues the trace of its enqueue in a span of its own,
  [Q-OPS-500](operations-and-observability.md#q-ops-500--a-jobs-run-is-a-span-of-its-own-and-every-log-line-of-it-carries-its-trace-id);
  a client's failed fetch carries its request's); `job`, the ID of the run's job; `earlier`, the attempts before, newest first, at most 10,
  each `{"attempt", "at", "class", "step", "code", "status", "side", "continuedFrom", "restarted"}`, carried from failure to failure and kept across a person's **Retry**;
  an attempt the upstream's limit held is none ([Q-CUR-319](#q-cur-319--the-earlier-attempts-are-the-counted-ones-and-a-clients-row-carries-its-own)).
- **Nothing more of the exchange**: no request header, no cookie, no request body, no answer header beyond the limit's (Q-CUR-174), no
  query (R-CUR-011). The excerpt (512 bytes, as R-CUR-011) is also kept for a success the format refused; the query of every URL in it is
  cut to `?…` before the scrub, so a signed address inside a document is cut as the address member is.
- **Bounded**: the document is at most 8 KiB as JSON; beyond it the excerpt goes first, then `earlier`'s oldest entries, then every free
  text is cut to 512 bytes ([Q-CUR-320](#q-cur-320--a-failure-still-above-its-bound-has-its-free-texts-cut)).
- **Where**: in the row's `failure` (jsonb, Q-CUR-20); no table and no migration. A client's failed fetch (origin `client`) and a bulk's
  expansion have the same form. It goes with its row: R-CUR-011's retention (`done` and `cancelled` after 168 h, `failed` after 720 h, at
  most 1,000 rows of failed client fetches per repository); a row that ends `done` keeps no failure, as today.
- **The stages** are composed by the API from the row's step and counters, never stored
  ([Q-CUR-316](#q-cur-316--a-downloads-stages-are-the-runs-five-steps-composed-from-what-the-row-keeps)): `plan` (name and manifest:
  the documents read and the files they name), `gate` (admission: the format's gate, the vulnerability scanning's rule for a miss, the
  populate record), `transfer` (each file's request and answer), `verify` (digest, size, media type, signature), `store`. Each
  `{"stage", "state": "passed" | "failed" | "skipped" | "not_reached", "reason", "facts"}`: the stages before the failed one passed with
  what they learned (files named; files admitted and refused; files stored and already stored, bytes), the failed one with the failure's
  code as its reason and its exchange, the rest not reached; where every file was already stored, `transfer`, `verify` and `store` are
  `skipped`.

Status: built by DL-WHY-2 and DL-WHY-3 on 2026-12-21: `exchanges` from the attempt's record (the plan's last answer and the failing
file's; a client's fetch has its file's), `trace` and `job`, `earlier` carried by the settle and by a client failure's write, the 8 KiB
bound ([Failure.Fit](../../internal/remotecuration/contracts.go)), the excerpt of a success the format refused, every URL's query in an
excerpt cut. A client's fetch whose document the format refuses is recorded as its failure. The stages are composed by
[downloadstages.go](../../internal/api/v1/downloadstages.go) ([Q-CUR-324](#q-cur-324--a-failure-breaks-the-stage-of-its-step-and-a-failure-of-no-file-is-the-plans));
a run cancelled while it runs keeps the row's failure ([Q-CUR-323](#q-cur-323--a-cancel-keeps-the-rows-failure-and-its-earlier-attempts)).

Acceptance criteria:

- Unit (`internal/proxy`, `TestR_CUR_035_AnAttemptRecordsItsExchanges`, milliseconds, `httptest`): a redirect to a signed address keeps the
  address without its query and the answered host; a refused document's excerpt with `X-Amz-Signature=…` in a URL keeps `?…`; no header but
  the limit's is kept; the document stays within 8 KiB with an excerpt and ten earlier attempts.
- Unit (`internal/remotecuration/queue`, `TestR_CUR_035_TheEarlierAttemptsAreKeptAndBounded`, milliseconds, the memory store): twelve
  failures keep ten, newest first; a person's **Retry** keeps them; `done` drops the failure.
- Unit (`internal/api/v1`, `TestR_CUR_035_TheStagesOfAFailedDownload`, microseconds): each step gives its stages; every file already stored
  skips three.
- Unit (`internal/app`, `TestR_OPS_018_AJobsRunContinuesTheTraceOfItsEnqueue`, milliseconds, a job with a `traceparent` and one without):
  the run's log lines carry one `trace_id`, the enqueue's trace where it was stored, a new one otherwise.
- Integration (area `npm`, the step "R-CUR-035 the attempt's details" of `TestR_CUR_011_AFailureInItsOwnWordsAndTheRetries`, about 0.3 s
  more, no new stub): the `503` row keeps the exchange, a trace ID of 32 hex digits (the first attempt's the `X-Request-Id` of the request
  that started it) and `earlier` after the second attempt; a client's document the format refuses is its row's `upstream_invalid` with
  the exchange and the request's trace. The step reads them from the row's `GET` (DL-WHY-3): the stub answers the package's document
  `503`, so the `plan` failed with the plan's exchange; the client's row skips the `plan` and its `verify` failed.

### R-CUR-036 · The details through the API, and who reads which
Priority: **P1** · Covers: quader-only

- `GET downloads/{id}` answers the row's failure whole: R-CUR-011's members, R-CUR-035's and `stages`. `GET downloads` answers each row's
  failure without `exchanges`, `earlier` and `stages`, so a page of 50 rows stays small. A bulk's failure (`GET download-bulks/{id}`) and the
  list's `limit` carry the attempt's members in the same form, without stages.
- **Who reads which** ([Q-CUR-314](#q-cur-314--what-quader-knows-of-an-attempt-goes-to-every-reader-what-the-upstream-wrote-to-who-acts-on-it)):
  the line Q-CUR-268 draws stands and covers the new members.

  | Member | A holder of `manage`, the system role `admin`, the row's starter | A reader of the configuration | Every other reader of the queue |
  |---|---|---|---|
  | `class`, `side`, `step`, `code`, `file`, `status`, `retryAfter`, `retry`, `bound`, `received`, `expected`, `trace`, `job`, `earlier`, `stages`, `attempt`, `at`; of each exchange its role, method, status, content type, bytes and time | yes | yes | yes |
  | `address`, an exchange's `address` | yes | yes | `null`, `addressWithheld`, and the preset's name as `upstreamName` |
  | `detail` | as kept | as kept | as kept where it names no host of those addresses, else composed again with the preset's name or "the upstream" |
  | `excerpt`, `headers`, `target`; an exchange's `answeredHost` | yes | `null`, and `upstreamWithheld` | `null`, and `upstreamWithheld` |

  A reader of the configuration holds `repositories:read-config` or is an Owner of the repository's project: the reader of the full
  document (R-REPO-010). The addresses follow that view, so the settings, a bulk's line and a failure name an internal host to the same
  readers ([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)). The limit's `upstream` follows them alike.
- **The previews** of a download and of a sync (R-CUR-010, R-CUR-027): a refusal because the upstream's versions could not be read answers
  its problem with the extension `failure` in this form, without stages and earlier attempts, drawn by the same line.
- **The top bar's downloads and a version's row** (R-UI-210, Q-CUR-306): a finished download's `failure` and a version's `failed.failure`
  are the failure in the list's form, drawn by the same line for the caller
  ([Q-CUR-331](#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)), so each place says the sentence the
  tab **Downloads** says of it. The panel's starter is who started the queue row the download ran for; a waiting queue's `upstream` is
  the preset's name, else the host to who reads the addresses, else `null`.
- **The tab Upstream** names the upstream of a level it does not have by the same rule (R-CUR-009 `unknown.upstream`,
  [Q-CUR-332](#q-cur-332--the-tab-upstream-names-an-upstream-that-is-no-preset-as-a-failure-does)).
- **The Terraform provider** reads no part of the queue: its client has no operation of it
  ([client.gen.go](../../internal/tfprovider/gen/client.gen.go)), and a row is the state of a run, not a resource to declare. Nothing is
  added to it.
- `api/openapi.yaml`: `RemoteDownloadFailure` gains the members, the enums gain `upstream_invalid`, `configuration` and `parse`; the
  schemas `RemoteDownloadStage`, `RemoteDownloadExchange`, `RemoteDownloadAttempt`, `RemoteDownloadRetry` and `RemoteDownloadBound`.

Status: built by DL-WHY-3 on 2026-12-21: `failureView` of [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go)
answers every failure, `downloadDetail` the row's whole with its stages, `previewFailure` a preview's
([Q-CUR-321](#q-cur-321--a-clients-earlier-attempts-are-answered-as-kept-with-their-times),
[Q-CUR-322](#q-cur-322--a-previews-failure-draws-the-limits-line)). The preview's refusal is `502` (`504` for a timeout) with the
extension `failure`; the document declares both since DL-WHY-9
([Q-CUR-334](#q-cur-334--the-previews-timeout-is-a-504-the-document-declares)). Since DL-WHY-8 (2026-12-21) the addresses follow the configuration's consumer view: `failureReader` of the same file
decides them per caller, `withheldDetail` composes the sentence again where it named a withheld host
([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)). Since DL-WHY-9 (2026-12-21) the
version row (`versionFailed` of [upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go)) and the top bar's list
(`finishedFailure` and `panelReaders` of [upstream_downloads_api.go](../../internal/api/v1/upstream_downloads_api.go)) answer the
failure through `failureView`; the overview keeps a unit's failure as `upstream_download.failure` (`jsonb`, migration 00331), the
queue's `Failure.Brief`; `catalogueUpstream` names a level's upstream
([Q-CUR-331](#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does),
[Q-CUR-332](#q-cur-332--the-tab-upstream-names-an-upstream-that-is-no-preset-as-a-failure-does)).

Acceptance criteria:

- Unit (`internal/api/v1`, `TestR_CUR_036_TheDetailsGoToTheirReaders`, microseconds, a failure of about 3 KiB): the row's view and the
  list's for a reader, a reader of the configuration, the starter and a holder of `manage`; `upstreamWithheld` only where something was
  kept; a reader without the configuration's view of a remote whose upstream is no preset gets no address and no host in the sentence,
  of a preset's remote its name.
- Unit (`internal/api/v1`, `TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy`, microseconds): the problem's `failure` for a reader
  and a holder of `manage`; a timeout is a `504` the document declares.
- Unit (`internal/api/v1`, `TestR_CUR_036_TheDetailsGoToTheirReaders`, the same): a version row's `failed.failure` has the facts of the
  list's, for each of the four readers. `TestR_OPS_052…` (`upstream_downloads_api_test.go`, microseconds): the panel answers a failure
  with its address to an auditor and without it, its host left out of `detail`, to a reader of `content:metadata-read` alone.
- Unit (`internal/api/v1`, `TestR_CUR_009_AnUnknownLevelNamesTheUpstream`, microseconds): a preset's name to every reader, an internal
  host to a holder of `manage` and to a reader of the configuration, `null` to any other reader.

## Changes to other pages

Made in the same change as this page, each named in a decision block below or on its page:

- [README.md](README.md): the page table; INV-11 (a remote fetches ahead also what a person starts through the management API and what
  a request starts for examination).
- [repositories-and-proxy.md](repositories-and-proxy.md): R-REPO-005 (a remote has no patterns), R-REPO-019 step 7 and the
  explanation's reasons (`not-allowed`), R-REPO-024 (`remote.delivery`, "nothing else is fetched ahead"), R-REPO-025 (step 5a), R-REPO-050
  and R-REPO-051 (`remote.mirror.include`), R-REPO-052 (the bound), R-REPO-061 (the parts `rules` and `deliveryMode`), R-REPO-065 (the
  row and the tab; `queue_full`; the metric), R-REPO-069 and R-REPO-070 (a well-known repository's rules are the administrator's; the
  system repository `scanner-trivy` is declared with a product rule instead of an include pattern), and notes in Q-REPO-193, Q-REPO-361,
  Q-REPO-363 and Q-REPO-365.
- [architecture.md](architecture.md): R-ARCH-010 (the contract version 11, the refusal of a remote format without a catalogue, kit checks
  21 and 22).
- [authorization.md](authorization.md): R-AUTHZ-006 (`manage` on a remote also sets delivery rules, decides requests and starts
  downloads ahead), R-AUTHZ-008 (a download ahead is an explicit act and populates as the system for the person).
- [api-and-ui.md](api-and-ui.md): R-UI-052 (tabs on a remote), R-API-081 (a stored version the rules do not deliver is listed and
  marked), R-API-015 (a download ahead is a queue row, not a job of its starter).
- [operations-and-observability.md](operations-and-observability.md): R-OPS-019 (the two tasks).
- [usage-and-limits.md](usage-and-limits.md): R-LIM-037 (a person's download ahead and a request's examination), Q-LIM-19 (a bulk is
  system work).
- [vulnerability-scanning.md](vulnerability-scanning.md): R-VULN-015 (a fill without a client is no refused download), Q-VULN-22 (its
  revisit).
- [signatures.md](signatures.md): R-SIG-069 (the fourth check and its place).
- [bastion.md](bastion.md): R-BAS-015 (the new journaled event).
- [operations-and-observability.md](operations-and-observability.md) R-OPS-049 (2026-11-24, T-26): a row's run hands its id, origin,
  version and starter to the engine, so that the overview of downloads from upstreams names the row and its starter.
- R-CUR-028 (2026-11-26, W-30 G2): the catalogue tables of R-NPM-049, R-NUGET-035, R-ANS-047 and R-DEB-036 gain the row
  Documentation and R-OCI-038 a paragraph; [api-and-ui.md](api-and-ui.md) records Q-UI-1340; ADR-291 in
  [decisions.md](../decisions.md); [architecture.md](architecture.md) R-ARCH-008 names `discover.Documented` and `formats.UnreachedHost`.
- R-CUR-029 (2026-12-13): R-CUR-007 (`guide`, `sites`), R-CUR-009 (the answer `422 validation_failed`), R-CUR-018 (the links and the
  disclosure); ADR-475 in [decisions.md](../decisions.md); [architecture.md](architecture.md) R-ARCH-008 names `formats.NameShapeError`;
  [terraform.md](formats/terraform.md) R-TF-016, [maven.md](formats/maven.md) R-MVN-015, [pypi.md](formats/pypi.md),
  [ollama.md](formats/ollama.md), [oci.md](formats/oci.md) R-OCI-038 and [go.md](formats/go.md) R-GO-013 name the forms their lookup takes;
  [../security/remote-curation.md](../security/remote-curation.md) H-3484.
- Q-CUR-278 and Q-CUR-279 (2026-12-14): R-CUR-002, R-CUR-008, R-CUR-009 (`note` of a level), R-CUR-029.
- Q-CUR-280 and Q-CUR-281 (2026-12-15): R-CUR-002, R-CUR-005, R-CUR-008 (the lookup's row), R-CUR-009 (the codes of `note`, a reader's
  lookup), R-CUR-018 (the sentences); [api-and-ui.md](api-and-ui.md) Q-UI-2142; [../security/remote-curation.md](../security/remote-curation.md)
  closes H-1721 and H-3669 and records H-3688.
- Q-CUR-282 (2026-12-15): R-CUR-008 (the ask's row), R-CUR-015 (asking, the examination, the allow's check);
  [../security/remote-curation.md](../security/remote-curation.md) closes H-3688 and records H-3700.
- Q-CUR-283 (2026-12-15): R-CUR-012 (the rows of a request's examination), R-CUR-014 (the listing), R-CUR-015 (the examination is the
  deciders'); [api-and-ui.md](api-and-ui.md) R-API-081 and Q-UI-2152; [../security/remote-curation.md](../security/remote-curation.md)
  closes H-3700 and records H-3701.
- Q-CUR-284 (2026-12-15): R-CUR-015 (the codes of `examinationRefused`, the findings lists' row), R-CUR-018 (the sentence);
  [api-and-ui.md](api-and-ui.md) R-UI-214 and Q-UI-2154; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-019 and
  Q-VULN-374; [../security/remote-curation.md](../security/remote-curation.md) narrows H-3701.
- [Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)
  (2026-12-24): R-CUR-015 (the row of the malware finds and the signatures' lists).
- R-CUR-034 to R-CUR-036 (2026-12-20, plan DL-WHY): R-CUR-011 (the classes, the step `parse`, the retries), R-CUR-012 (the row's
  failure), R-CUR-018 (the failure's cell and the opened row); [api-and-ui.md](api-and-ui.md) R-UI-299, Q-UI-2460 and Q-UI-2461;
  [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-086 and Q-REPO-696; [operations-and-observability.md](operations-and-observability.md)
  R-OPS-018 and Q-OPS-500; ADR-845 in [decisions.md](../decisions.md); [../security/remote-curation.md](../security/remote-curation.md)
  records H-4480 to H-4482, [../security/mirror.md](../security/mirror.md) and [../security/data-and-secret-flow.md](../security/data-and-secret-flow.md)
  the failure of a mirror's package.
- Q-CUR-325 (2026-12-21, DL-WHY-8): R-CUR-012, R-CUR-018 and R-CUR-036 (the addresses follow the consumer view);
  [../security/remote-curation.md](../security/remote-curation.md) closes H-4480 and records H-4583.
- Q-CUR-330 to Q-CUR-332 and Q-CUR-334 (2026-12-21, DL-WHY-9): R-CUR-009 (`failed`, `unknown.upstream`), R-CUR-034 (the bound's key),
  R-CUR-036; [api-and-ui.md](api-and-ui.md) R-UI-299 and Q-UI-2505; [operations-and-observability.md](operations-and-observability.md)
  R-OPS-051 and R-OPS-052 (the unit's failure); [../security/remote-curation.md](../security/remote-curation.md) closes H-4583.
- Q-CUR-46470 (2026-12-30): R-CUR-034 (a reader's refusal, a moved path, an integrity check's answer) and the words of `content_refused` and
  `upstream_moved`; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040.
- Q-CUR-108150 (2027-01-01): R-CUR-015 (the rows of the files view, the findings and the malware finds); [formats/oci.md](formats/oci.md)
  R-OCI-038, [formats/ollama.md](formats/ollama.md) R-OLL-016.
- [Q-VULN-79610](vulnerability-scanning.md#q-vuln-79610--the-last-failure-of-the-image-scans-names-no-image-its-repository-keeps-from-the-caller)
  (2027-01-01): R-CUR-015 (the row of the image scanning's page).
- The format pages: R-NPM-037, R-NPM-049, R-NUGET-016, R-NUGET-035, R-OCI-017, R-OCI-038, R-DEB-036, R-ANS-017, R-ANS-047, and the
  sections "Mirror discovery" and the mirror settings (R-OCI-026, R-DEB-024, R-ANS-021), whose include patterns become
  `remote.mirror.include`.
- The security pages: [remote-curation.md](../security/remote-curation.md) (new), and sections of
  [remote-repositories.md](../security/remote-repositories.md), [egress.md](../security/egress.md),
  [repository-model.md](../security/repository-model.md), [delegated-administration.md](../security/delegated-administration.md),
  [data-and-secret-flow.md](../security/data-and-secret-flow.md) and [usage-and-limits.md](../security/usage-and-limits.md).

## Deferred

- Conditions of a curation policy (a minimum age of a release, a licence, a severity), the rest of SEC-007 to SEC-011: a rule is a
  subject and an effect. The parked "minimum release age" idea of [FULL.md](../projektplan/FULL.md) stays parked.
- Pre-warming from a lock file or an SBOM (parked in FULL.md): a bulk names a package or a level, not a file.
- Rules on a virtual repository of its own.

## Security notes

The security view is [../security/remote-curation.md](../security/remote-curation.md): what a search tells the upstream's operator,
what the catalogue shows with an upstream credential, the second hosts of a preset, the bounds on untrusted answers, who can cause
volume, what a rule refuses and what it does not. Its gaps are recorded there.

## Decisions

Each question below was decided by the development agent from the listed options, except where the status line names the owner; the
owner reviews the development agent's choices at the walkthrough.

### Q-CUR-1 · A remote repository's page has tabs: its content, Upstream and Downloads

Status: **Decided by the owner on 2026-11-23** — his words: "In Repositories, die Remote sind, fehlt mir dafür ein Reiter um das Remote
zu durchsuchen … Hier will ich also einen Reiter." and "Remote-Repos benötigen auch einen Reiter mit dem der User sich die aktuelle
Download-Queue des Remote-repos anschauen kann". The details below are the development agent's.

Context: R-UI-052 says "No tabs", from Q-UI-321 (the development agent's, fix wave 2), which removed a second way to the client setup; the
settings page's tabs became sections by Q-UI-351 and the mirror's tab a section by Q-UI-344 (both the development agent's). The owner's
own Q-UI-650 made the views of one thing tabs with their own addresses.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tab strip on a remote's page only: the content, **Upstream**, **Downloads**, each with its address (chosen) | R-UI-164's form | His word; views of one repository are tabs (Q-UI-650); a link opens a tab; local and virtual repositories keep their page | Two kinds of repository page |
| (b) The same strip on every repository, with one tab for local and virtual | Uniform | Same page shape | A tab bar of one tab |
| (c) Sections on the content page | No tabs | Smallest change | Not his word; the queue's refresh and the upstream's search under a long list |

**Choice:** (a). The content tab keeps its caption (Packages, Images); Set up client stays the header's (Q-UI-321 stands for that).

**Rationale:** the owner asked for tabs, and Q-UI-321's reason (one way to one job) is kept: every job of the new tabs has one way. The
development agent would revisit (b) if local repositories gain a second view.

**Applied in the spec:** R-CUR-018; [api-and-ui.md](api-and-ui.md) R-UI-052 (the sentence "No tabs" holds for local and virtual
repositories); Q-UI-321 (a note); ADR-277.

### Q-CUR-2 · The words: allow and block, two modes a plain user reads, no "release"

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: "release" is a gate's exception that only triage holders grant (R-SIG-070, R-MAL-021); the glossary renders exposure as
`freigeben` and a gate's release as `zulassen`; the owner wrote "Whitelisting", "Blacklisting", "freigeben" and "disabled".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `allow` and `block`; modes `allExceptBlocked` and `onlyAllowed` ("Delivers everything except what is blocked", "Delivers only what is allowed"); German erlauben and sperren (chosen) | Plain verbs | A plain user reads the mode's sentence and knows; no word of another mechanism | "block" also names the vulnerability block, so the screens say whose block |
| (b) "Allow list" and "block list" | The industry's words | Familiar to administrators | Lists suggest one list each, while one rule set decides; less plain |
| (c) `release` and `disable` | His words translated | Literal | "Release" is taken; "disable" is a whole repository's switch (R-REPO-004) |

**Choice:** (a). The owner's "disabled" for the default mode's exceptions is `block`: one notion. A repository's `disabled` stays the
switch of a whole repository and is never used for a package.

**Rationale:** each word names one act. The development agent would revisit the German "sperren" if users confuse a rule's block with a
vulnerability block in practice.

**Applied in the spec:** R-CUR-001, R-CUR-018; the glossary rows (`web/src/locale/GLOSSARY.md`) with the screens' package.

### Q-CUR-3 · One rule model: the narrowest decides, a block wins at equal width, exact versions only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Three kinds (section, package, version), the narrowest kind decides, block wins at equal width, exact versions (chosen) | R-CUR-001 | Every decision is explained by one rule; an exception to a blocked scope is a package's allow; NuGet's and Debian's version canons apply | A subset of a blocked section needs its packages named |
| (b) The most specific pattern decides among sections | Pattern ranking as claims rank | Finer sections | Two patterns' specificity is hard to read; claims rank by a rule nobody reads in a list |
| (c) Version ranges in each format's syntax | `>=4 <5` | Fewer rules | Three of five formats have no range evaluator (OCI tags, Debian, Ansible Galaxy have none in the contract; only npm's and NuGet's exposure adapters parse ranges); a range in a document and at an artifact must agree and a client's range resolution differs from Quader's |
| (d) The exposure rules' shape (R-EP-012): rules of several dimensions (package and version globs, a range, prereleases, tags), deny by default, adding up like grants | One matcher for both | Exists for npm and NuGet | A rule is a bundle a plain user cannot read; "exclude wins inside a rule and nowhere else", so "allow the package, block one version" needs both in one rule; no block across rules; no adapter for OCI, Debian and Ansible Galaxy |

**Choice:** (a). The section's pattern is matched by the one matcher of names that the exposure rules' package dimension, the grants and
the patterns use (Q-STOR-9); what is not taken from the exposure rules is their bundle of dimensions and their version globs and range.
**Rationale:** the owner asked for "all versions (and future ones)" or "certain versions": both are exact. The
development agent would offer ranges for npm and NuGet if allow lists grow to hundreds of versions per package in practice.

**Applied in the spec:** R-CUR-001, R-CUR-006.

**Revisited by [Q-CUR-220](#q-cur-220--a-range-is-one-optional-pair-of-bounds-of-a-packages-allow) (2026-11-25):** the owner asked for "all versions from a certain version" and for blocking "every
version below or above a certain version" (W-28). A range of two bounds in the format's own order, never a range syntax, is part of a
package's allow (R-CUR-026); a `version` rule still names one version.

**Corrected with the contracts package (2026-11-23).** R-CUR-006 named NuGet's canon "its normalized version". R-NUGET-003's normalized
form keeps the pre-release label's case, while two NuGet versions are one when their URL forms are equal (`1.0.0-Beta` and `1.0.0-beta`);
a rule compared on the normalized form would miss a request in the other case. The canon is the URL form, the identity of a NuGet version
([formats/nuget.md](formats/nuget.md) R-NUGET-035 changed with it).

### Q-CUR-4 · A remote's patterns become rules, and lose their hiding

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a remote's include and exclude patterns answer the question of the rules (what does the repository deliver), name-level only;
they hide a package from every view (`internal/packages/view/service.go`, `internal/vuln/report/report.go`) because it is not served.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A remote has no patterns; an exclude is a section block, an include list the mode `onlyAllowed` with section allows; what is stored and not delivered is shown as such (chosen) | One model on a remote | One answer to one question; a Maintainer can curate (the owner's deciders); examination needs visibility (D17) | Local and virtual repositories keep patterns, so the product has two notions, one per class |
| (b) Rules on every class | One model everywhere | One notion | Not asked; local patterns refuse deploys, a different question |
| (c) Patterns beside rules on a remote | No change | — | Two mechanisms for one question |

**Choice:** (a). Nothing of a remote must stay hidden from every view: what it stores came from its upstream by a decision of this
installation, and a reader of the repository may know what it holds and why it is refused.

**Rationale:** the development agent would revisit it if virtual repositories need curation of their own.

**Applied in the spec:** R-CUR-002; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-005 (a sentence for remotes).

### Q-CUR-5 · The mirror's scope is its own member, and the rules filter it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the include patterns were a mirror's scope and its bound (R-REPO-051, R-REPO-052), frozen for an Owner (Q-REPO-193); with the
patterns gone on a remote, the scope needs a home that a Maintainer's rules cannot widen without an administrator.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote.mirror.include`, a member of `remote.mirror` (write-config only); a pass stores what the scope and the rules admit (chosen) | R-CUR-017 | The mirror stays an installation's decision (Q-REPO-142); the rules stay a project's | One more list |
| (b) The rules are the scope; under a mirror only write-config changes rules | Q-REPO-193 extended to rules | No new member | A Maintainer of a mirrored remote cannot allow a package, which is the owner's case |
| (c) The rules are the scope without a freeze | Simplest | — | A Maintainer's `**` allow makes a mirror of a public registry unbounded |

**Choice:** (a). **Rationale:** what a mirror fetches and what a repository delivers are two decisions with two deciders. The development
agent would revisit (c) with Q-REPO-142's condition, per-project allowances.

**Applied in the spec:** R-CUR-017; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-050, R-REPO-051, R-REPO-052, Q-REPO-193 (a
note).

### Q-CUR-6 · The rule's refusal is a delivery gate: before the fill, at the serve point, in documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The shape is the
coordinator's D17 of 2026-11-23, from the research on examination.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A gate in the signature gate's shape: asked before a fill (no upstream request), as the fourth check of the one serve decision, and as a filter of documents (chosen) | R-CUR-003 | What is stored stays scanned and visible; the refusal has a reason; examination fits; one serve decision for every refusal of content | Three places to keep in step, held by kit check 23 |
| (b) In `Host.Authorize`, as the patterns are | Before the cache | One place | Hides from views; cannot tell "examined" from "missing"; a cached item's malware find is never said |
| (c) A per-version list joined into the item lookup, as the vulnerability block | One query | Cheap at the serve point | Covers stored versions only, and npm and NuGet only (the lookup's join is version-based) |

**Choice:** (a). **Rationale:** the only existing state "stored, scanned, visible, refused with a reason, lifted by a named person" is the
signature gate's. The development agent would revisit (c) if the fourth check costs a statement at the serve point (it reads the
snapshot only).

**Applied in the spec:** R-CUR-003; [signatures.md](signatures.md) R-SIG-069; [repositories-and-proxy.md](repositories-and-proxy.md)
R-REPO-025.

### Q-CUR-7 · The rule's place in the serve decision: after what was found in the content, before what is missing

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `malware_found`, `vulnerability_blocked`, `not_allowed_in_repository`, then the unverified and missing (chosen) | R-CUR-003 | A finding in the content holds whatever the rules say, so the client hears it first and nobody asks for malware; the rule comes before every pending check, so no client waits for a version it would not get | A not-allowed malicious version tells a client that it is malicious |
| (b) The rule first | The repository's choice above all | One reason for everything not allowed | A request for a version with malware found would be asked and declined |
| (c) The rule last | After the gates | — | A client waits for a scan of a version it would never get |

**Choice:** (a). **Rationale:** R-SIG-069's principle, what was found before what is missing, with the rule as the first thing that is
neither. The development agent would revisit it if the malware text for a not-allowed version is judged to tell too much.

**Applied in the spec:** R-CUR-003; [signatures.md](signatures.md) R-SIG-069.

### Q-CUR-8 · `403 not_allowed_in_repository`, a miss of a virtual member, and the answer when nothing serves

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `403` with its own code and a text with where to ask; a member's refusal continues the walk; when nothing serves, the rule refusal is the answer before `404` (chosen) | R-CUR-004 | A client sees why and where to ask; another member may deliver it under its own rules | The answer of a virtual repository names a member |
| (b) `404` as patterns answer | Indistinguishable | No new code | The person never learns that a request would help |
| (c) `403` that ends the walk, as the gates' refusals do | One rule for refusals | Simpler | A rule is no statement about the content; another member's delivery is legitimate |

**Choice:** (a). The member it names is one the caller may read, as `Quader-Resolved-From` names one (R-REPO-019).

**Rationale:** the development agent would revisit the end answer if a virtual repository's members should stay unnamed on an endpoint
with exposure rules (there the text names the virtual repository only, R-EP-018).

**Applied in the spec:** R-CUR-004; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019.

### Q-CUR-9 · Debian: the upstream's signed indexes pass unchanged; the filtered view is a virtual repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a Debian remote passes the upstream's `InRelease` byte for byte and never signs (Q-DEB-13); the hashes of the indexes are in the
signed release, so a filtered `Packages` would fail every client's check. A virtual Debian repository merges its members' rows and signs
with its own key (R-DEB-025).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Addressed directly, the remote serves the upstream's indexes and refuses the files the rules refuse; through a virtual repository, its merge drops the rows the member's rules refuse (chosen) | R-DEB-036 | No new key; the curated view exists with the existing signer; apt's clients trust it as they trust any virtual repository | `apt install` of a refused package directly through the remote fails at the download with a status line, after the index listed it |
| (b) The remote builds and signs filtered indexes with a key of its own | A remote signs | Direct use is curated | A remote gains a signing key, its rotation and its setup: a second virtual repository |
| (c) Refuse mode `onlyAllowed` on a Debian remote | Not offered | Honest | The owner's concept missing for one format |

**Choice:** (a). The client setup of a Debian remote in mode `onlyAllowed` says that the curated view is the virtual repository over it.

**Rationale:** the development agent would revisit (b) if installations use Debian remotes directly in mode `onlyAllowed`.

**Applied in the spec:** R-CUR-003; [formats/debian.md](formats/debian.md) R-DEB-036.

### Q-CUR-10 · OCI: a tag is the version; content by digest follows the image and the stored tags

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A rule's version is a tag; a manifest by digest is delivered when the image is delivered without version rules, or a delivered tag's stored document names it directly or through a stored index; a blob by digest is delivered when some version of the image is (chosen) | R-OCI-038 | A pull by tag and by the digests a delivered tag names work; no new bookkeeping beyond `oci_references` | A blob of a refused tag that a delivered tag of the same image does not share can be fetched by its digest (H-1724) |
| (b) Rules name digests | Exact content | Precise | Nobody knows a digest when allowing; tags move |
| (c) Tags only, every digest refused under version rules | Strict | Closes the blob case | `docker pull` by tag reads manifests and blobs by digest: nothing would pull |

**Choice:** (a). A tag moves upstream; a rule on a tag delivers what the tag names when it is read.

**Rationale:** the development agent would revisit it if the gap of H-1724 matters; the signature gate made the same cut (H-1196).

**Applied in the spec:** [formats/oci.md](formats/oci.md) R-OCI-038.

### Q-CUR-11 · Who: the holders of `manage` and the administrator allow; the mode is configuration; triage stays separate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The set of
deciders is the owner's words ("Ein Admin, Owner oder Maintainer").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Rules and requests: `manage` or `admin`; the mode: configuration (write-config, Owner); gates' releases stay triage (chosen) | R-CUR-005 | His three deciders exactly; the mode, which changes everything at once, is the repository's configuration; a security exception stays a security role's | A Maintainer cannot switch the mode |
| (b) Everything configuration | Like the patterns | One right | Excludes Maintainers, against his words |
| (c) A Maintainer also releases gates for the repository | One act | Simple for a team | A gate's exception weakens a security check, which no project role may (R-MAL-021) |

**Choice:** (a). On a well-known repository of `upstream`, which has no members, the administrator. `repository-admin` holds no content
right (R-AUTHZ-012) and sets no rule.

**Rationale:** the development agent would revisit the mode's right if teams ask to switch their remotes themselves.

**Applied in the spec:** R-CUR-005; [authorization.md](authorization.md) R-AUTHZ-006.

### Q-CUR-12 · The catalogue is a declared part of the format contract; the contract version rises to 11

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every remote format declares its catalogue or a reason per call, as it declares its probes; version 11 (chosen) | R-CUR-007 | A future format cannot land without saying what its upstream can be browsed by; the screens read the declaration | Every format moves in one change |
| (b) An optional interface found by type assertion | No version | Smaller | A format without it shows nothing and says nothing (Q-ARCH-254's reason to make adapters' methods contract methods) |

**Choice:** (a). **Rationale:** the floor, a lookup by exact name, exists for every format, so the declaration is never empty. The
development agent would revisit it never before a format without names arrives.

**Applied in the spec:** R-CUR-007; [architecture.md](architecture.md) R-ARCH-010 (the contract version).

**Corrected with the contracts package (2026-11-23).** The version named here was 8, which the signatures took (ADR-228); the contract
stood at 10 (the receipt attestations) when the catalogue's declaration was built, so the catalogue's version is 11. Where the interface
lives and when `Register` checks the adapter is [Q-CUR-109](#q-cur-109--the-catalogues-browsing-calls-live-in-the-leaf-discover-and-registers-adapter-check-lands-with-the-adapters).

### Q-CUR-13 · The catalogue stores nothing in the cache

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The catalogue reads stored documents and fetches the rest without storing; its own short cache keeps parsed pages (chosen) | R-CUR-008 | A browser session never fills a cache by reading (R-AUTHZ-008 unchanged); the listing of R-API-081 stays "what was fetched" | A package document read twice within ten minutes by two replicas costs two requests |
| (b) Fill the remote's metadata as a client's request does | Reuse | Warm cache | A `GET` through the session cookie would populate, the case R-AUTHZ-008 forbids |

**Choice:** (a). **Rationale:** the development agent would revisit it if the catalogue's upstream requests cost an upstream's limits in
practice.

**Applied in the spec:** R-CUR-008.

### Q-CUR-14 · Who browses what: signed-in readers; in mode `onlyAllowed` a reader sees what is delivered and looks up by name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Signed-in readers; in `onlyAllowed` search and levels show readers the delivered hits with the count of the others, a lookup by exact name shows a reader what the search shows and names the rest, Q-CUR-280 (chosen) | R-CUR-009 | A reader finds what is allowed and can ask for anything named; with a credential on a private upstream, casual browsing of it stays with the deciders | — |
| (b) Every reader sees the whole upstream in both modes | Simple | — | Against the coordinator's D6; a private upstream's whole catalogue for every reader |
| (c) Anonymous callers too | Public remotes | Complete | An internet caller drives upstream searches through Quader |

**Choice:** (a). **Rationale:** the development agent would revisit (c) if public installations want a public catalogue.

**Applied in the spec:** R-CUR-005, R-CUR-009.

### Q-CUR-15 · Second hosts come from the preset, and Docker Hub's undocumented search is used with a fallback

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `catalogueHosts` of a preset; an undocumented endpoint only where no documented one answers the need, and its failure turns the capability off for the period (chosen) | R-CUR-008 | No user-typed host (no forgery of a second host); Docker Hub, the most used registry, is searchable today | An endpoint that disappears silently becomes "no search" |
| (b) Documented endpoints only | Docker Hub: namespace listing and lookup | Stable | No search on Docker Hub, the owner's most likely search |
| (c) A host typed per repository | Flexible | Any registry | A person names a host that receives requests and possibly a credential |

**Choice:** (a). **Rationale:** the development agent would revisit it when Docker Hub documents or removes its search.

**Applied in the spec:** R-CUR-008; [formats/oci.md](formats/oci.md) R-OCI-038.

### Q-CUR-16 · Debian: Quader searches the indexes it read, by words, as `apt search` does

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Words AND-ed, each a case-insensitive substring of the name, `Provides`, the short description and the long description of `Translation-en` where read; `Names only` (chosen) | R-DEB-036 | What `apt search` finds for words; no regular expression of a user runs on the server | `apt search`'s POSIX regular expressions are not offered |
| (b) POSIX regular expressions | Exactly apt | Complete | A user's regular expression in PostgreSQL over 60,000 rows per suite |
| (c) Names only | Cheap | — | Not what `apt search` does |

**Choice:** (a). **Rationale:** the development agent would revisit (b) with a bounded regular-expression engine if users ask for it.

**Applied in the spec:** [formats/debian.md](formats/debian.md) R-DEB-036.

**Corrected with the contracts package (2026-11-23).** R-DEB-036 named the table `deb_remote_descriptions (repo_id, dir, md5, text)` and
the columns `provides` and `description` of `deb_remote_entries`, which could not find a row's long description: a `Packages` record names
it by its `Description-md5`, and the rows "going with their index" need the index they came from. The entries keep `description_md5`, and
a description row names its `index_path`, whose foreign key to `deb_remote_indexes` removes it with its index; the search joins on
`(repo_id, dir, md5)`, which an index of its own serves.

### Q-CUR-17 · One version is charged to the person; a bulk is bounded system work by a project's decider

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-LIM-037 charges a probe's download to its caller; Q-LIM-19 records system work and limits nothing; Q-REPO-142 kept the mirror,
which decides on everything, an installation's decision.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One version and a request's examination charged to the person (R-LIM-037's shape); a bulk and an allow's download system work, previewed and bounded, by `manage` (chosen) | R-CUR-010 | What a person's client could cause costs the person; a bulk is one deliberate act with a preview and bounds, unlike a mirror's standing scope | A Maintainer can fetch up to 100 GiB per bulk without a ceiling |
| (b) Every download ahead charged to the person | One rule | Bounded by the person's limits | A Maintainer's cache-building would stop at a developer's hourly limits |
| (c) Bulks only by write-config | Q-REPO-142's reason | Volume stays an installation's | Not the owner's deciders |

**Choice:** (a). **Rationale:** the development agent would revisit it if bulks exhaust an upstream's quota, with a per-project allowance.

**Applied in the spec:** R-CUR-010; [usage-and-limits.md](usage-and-limits.md) R-LIM-037, Q-LIM-19.

### Q-CUR-18 · The queue is a table whose rows run as one-attempt jobs, and nothing is refused because others run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote_download` rows own their state and retries; each attempt is a job `remote-download` with one attempt; a bounded number runs per repository, the rest waits (chosen) | R-CUR-011 | Listed per repository with an index; a failure in a script's words; a retry is a row update; `queue_full` only at the bound of waiting rows | A second table beside the jobs |
| (b) Jobs with a repository index and a structured error | The job table extended | One table | Every job kind pays for the members of one; the job API's visibility rules do not fit a repository's readers |
| (c) The mirror's `mirror_pending` | Exists | Has attempts | Transient by design, deleted when a pass ends |

**Choice:** (a). The metric of the background downloads gains the repository (`quader_remote_downloads_total{repo,origin,outcome}`,
R-CUR-013): Q-REPO-366 counted them without one because they had no list of their own; the queue is a repository's.

**Rationale:** the development agent would revisit (b) if a second kind of per-repository work needs a list.

**Applied in the spec:** R-CUR-011, R-CUR-013; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-065, Q-REPO-361 and
Q-REPO-363 (notes).

### Q-CUR-19 · A client's failed fetch is a row of the queue, aggregated and bounded

Status: **Decided by the development agent; revised on 2026-11-26 by the owner's rule of that day (W31)** — selected from the options below;
it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row of origin `client` per repository and download (the file's name and version), updated at most once a minute per replica, 1,000 per repository (chosen) | R-CUR-011 | "Why did my pull fail" is answered on the same tab, once per image or version, and its retry is a download ahead | A write on failures; an image's row has no version |
| (a′) As (a), a row per file (the choice until 2026-11-26) | A row per layer | The file is the row's key | One failing pull of an image wrote a row per layer, and "Downloads · 7 failed" counted layers |
| (b) Not recorded | The circuit's last failure and the log | No write | The tab shows what persons started only |

**Choice:** (a), revised on 2026-11-26 from a row per file by the owner's rule of that day: "Alle Downloads sind überall in Quader zu
logischen Einheiten zusammen zu fassen. Bei OCI-images ist es das Image selbst mit allem was dazu gehört." The failure keeps the file
it names. **Rationale:** the tab and its label count what a person asked for. The development agent would revisit the throttle if a
failing upstream's writes show in the database's load.

**Applied in the spec:** R-CUR-011.

### Q-CUR-20 · A failure is a class, a step, a code, the address without its query, the status and an excerpt

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The members of R-CUR-011, closed lists for `class` and `step`, the step from Go's transport errors (chosen) | Precise words | The owner's "technisch präzise"; a script filters by class | The engine's classification grows a step |
| (b) The job's text | As today | Nothing new | No address, no status, no filter |

**Choice:** (a). The query of an address is dropped because a CDN's signed address carries a credential (the mirror's rule, H-529).

**Rationale:** the development agent would revisit the excerpt's length if 512 bytes do not show a registry's error.

**Applied in the spec:** R-CUR-011.

### Q-CUR-21 · An examination stores whatever the rules say; the vulnerability miss gate still refuses what it knows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner's words
of 13:01; the coordinator's D16, D18 and D19.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A download ahead ignores the rules; the miss gate refuses known-malicious and triage-blocked versions as for any fill; npm and NuGet show the vulnerability verdict before a fetch (chosen) | R-CUR-014 | The verdict of the miss gate is the examination's answer; known-malicious bytes do not enter the cache to be looked at | The malware scan and the signature check of such bytes are not made |
| (b) Exempt examination fills from the miss gate | Store everything | Every scan runs | A known-malicious artifact in the cache, one serve-time decision from delivery |

**Choice:** (a). **Rationale:** the development agent would revisit it if a decider needs a malware verdict of a version the advisories
already name malicious.

**Applied in the spec:** R-CUR-014.

### Q-CUR-22 · A fill without a client refused by the miss gate is no refused download

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: today `Fill` calls `GateMiss`, whose `Refuse` counts `quader_vuln_downloads_blocked_total` and writes
`vulnerability.download_blocked` for a mirror's or a background download's fill, with the system as actor (`internal/proxy/fill.go`,
`internal/vuln/enforce/enforce.go`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Neither the count nor the event for a fill without a client; the fill's own record holds the refusal (chosen) | R-CUR-014 | "Downloads blocked" counts downloads | A mirror's refused fills leave the dashboard's count |
| (b) Keep both | As built | No change | A bulk of 1,000 known-malicious versions would read as 1,000 refused downloads |

**Choice:** (a). **Rationale:** the development agent would revisit it if the security dashboard needs the system's refused fills as a
figure of its own.

**Applied in the spec:** R-CUR-014; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015.

### Q-CUR-23 · A request is one entry per subject, starts the examination at once, and an allow downloads what was asked

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner's
words of 12:57 and 13:01 ("klingt auch gut").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One entry per subject with askers and client refusals; examination of the version asked (of a package, its newest) charged to the asker, a switch per repository; an allow writes the rule and starts the download of what was asked, every version on a choice (chosen) | R-CUR-015 | The decider sees the verdicts beside the request; a request costs the asker, bounded per person | A package's request examines one version, not all |
| (b) No examination before an allow | His first words | No upstream work before a decision | The decider decides without verdicts |
| (c) Examine every version of a requested package | Complete | All verdicts | A request of a package with 3,893 versions |

**Choice:** (a). **Rationale:** the development agent would revisit the one version if deciders ask for more before deciding.

**Applied in the spec:** R-CUR-015.

### Q-CUR-24 · What was fetched for examination is discarded on a decision or after 30 days

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Discard** beside **Allow**, a decline discards, and a daily task removes what a download ahead stored without delivery once its examination row is older than `examinedRetentionDays` (30); journaled (chosen) | R-CUR-016 | Bounded storage; a restore does not bring back what was discarded; content a rule refuses after it was delivered stays, as the rules' refusal promised (R-CUR-003) | A row of its own per examined version |
| (b) Wait for R-STOR-045 | No new rule | — | Examined content stays for ever until then, and after it is removed by age, possibly before a decision |
| (c) Remove everything the rules do not deliver after the days | No bookkeeping | One rule | A block set for a while removes a cache that clients filled, against "what the cache holds and a rule now refuses stays stored" |

**Choice:** (a). **Rationale:** the development agent would revisit the default of 30 days with measured storage of examinations.

**Applied in the spec:** R-CUR-016; [storage.md](storage.md) R-STOR-045 (a sentence when it is built).

### Q-CUR-25 · Future versions: a rule allows them, the mirror keeps them fetched

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A package rule allows future versions; storing them ahead is the mirror's job, within its scope (chosen) | R-CUR-017 | One mirror | A team that wants one package kept fetched asks an administrator for a mirror scope |
| (b) A per-package "keep fetched" flag | A small mirror | Self-service | A second mirror with its own bounds, passes and failures |

**Choice:** (a). **Rationale:** the development agent would revisit (b) if per-project allowances arrive (Q-REPO-142's condition).

**Applied in the spec:** R-CUR-017.

### Q-CUR-26 · A stored version the rules do not deliver is listed, marked, with no install command

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-API-081 is the
owner's decision of 2026-11-19 (W-24, "Option A": what was fetched is listed, every cell true); it stands.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Listed with `available: false` and the reason, no install command (chosen) | R-CUR-014 | Every cell is true: it was fetched, it is not delivered; the examination is visible | A reader sees what is being examined |
| (b) Hidden from readers | As patterns did | Quieter | Against D17; a reader cannot tell why a client is refused |

**Choice:** (a). **Rationale:** the development agent would revisit it if examinations must stay confidential to deciders.

**Applied in the spec:** R-CUR-014; [api-and-ui.md](api-and-ui.md) R-API-081.

### Q-CUR-27 · A download ahead is an explicit act of the management API, outside the session cookie's refusal

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-AUTHZ-008 refuses the populate check to the session cookie, because the cookie accompanies a link's navigation and an image's
load, which could make an administrator's browser bring a package into a frozen mirror; R-REPO-024 said "nothing else is fetched ahead"
beside a probe's download, and INV-11 named the probe and the mirror as the only reasons to fetch ahead. Both are the development
agent's sentences; the owner's words of 2026-11-23 ask for downloads started from the browser.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A `POST` of the management API, which needs the session's CSRF token or a token, run by a worker as the system for the person, who is asked for their own actions; the data path keeps the cookie's refusal (chosen) | R-CUR-010 | A navigation or an image cannot send it; the person's rights decide; the reason of the cookie rule stays whole | One more road into a cache |
| (b) Lift the cookie's refusal for the browser's data path | The UI fetches like a client | No new operation | Every link and image could fill a cache, the case the rule exists for |
| (c) Downloads only with a token | The UI asks for a token | The rule unchanged | The owner's "über den Browser" needs a token in the browser |

**Choice:** (a). INV-11 and R-REPO-024 name the new reasons to fetch ahead: a person's download through the management API and a
request's examination, each a row of the queue.

**Rationale:** the rule guards against acts a person did not mean; a `POST` with the CSRF token is an act a person meant. The
development agent would revisit it if a cross-site way to send the CSRF token were found.

**Applied in the spec:** R-CUR-010; [authorization.md](authorization.md) R-AUTHZ-008 (a bullet);
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-024; INV-11 in [README.md](README.md).

### Q-CUR-28 · The upstream is another surface: the protocol routes keep what they serve

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-037 (a remote's search never sends the query upstream), R-OCI-017 (the catalog lists cached names), R-ANS-017 (no browsing of
uncached content; "the mirror is the only thing that reads the index"), R-NUGET-016 (the forwarded search) and R-API-081 (the owner's: a
remote lists what was fetched) describe what a package client and the package list see.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The catalogue is a management API surface for a person; every protocol route and the package list keep their answers, filtered by the rules (chosen) | R-CUR-007, R-CUR-009 | A client's resolution never depends on an upstream's search; the owner's W-24 stands; the sentences change by one clause each | Two places show packages of a remote, the cached and the upstream's |
| (b) The protocol routes also answer from the upstream (npm's search forwarded, the catalog of the upstream) | One surface | A client could search | Docker Hub cannot list a namespace by the protocol (Q-API-343's reason); a client's search would spend the catalogue's budget |

**Choice:** (a). R-NPM-037, R-OCI-017 and R-ANS-017 gain the clause that the upstream is the catalogue's; R-NUGET-016 filters by the rules
as it filtered by the patterns; R-API-081 lists a stored version the rules refuse as not delivered.

**Rationale:** the development agent would revisit (b) for npm's search if clients ask for upstream hits through a remote.

**Applied in the spec:** [formats/npm.md](formats/npm.md) R-NPM-037, [formats/oci.md](formats/oci.md) R-OCI-017,
[formats/ansible.md](formats/ansible.md) R-ANS-017, [formats/nuget.md](formats/nuget.md) R-NUGET-016, [api-and-ui.md](api-and-ui.md) R-API-081.

### Q-CUR-109 · The catalogue's browsing calls live in the leaf discover, and Register's adapter check lands with the adapters

Status: **Decided by the development agent** — selected from the options below while building the contracts package; it stands until the
owner objects.

Context: R-CUR-007 put the interface `Catalogue` and its types in `internal/formats/catalogue.go`. The catalogue's engine
(`internal/remotecuration/catalogue`) and the expansion of a bulk (`internal/remotecuration/queue`) call it, and both are domain packages,
which may not import the format contract, an edge package (R-ARCH-002). The mirror met the same wall and solved it with the leaf
`internal/mirror/discover` (ADR-152). Second, `Register` was to refuse a format whose adapter does not answer a declared call, while every
format declares the lookup and the five formats' catalogues are the catalogue's package (R3), not the contracts package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The browsing calls (`CatalogueCaps`, `Search`, `Children`, `Package`) and their types in `discover`; `formats.Catalogue` embeds them and adds `VersionProbe`, whose `Probe` is a type of the contract; `Register` refuses a missing adapter from the change that brings the five catalogues (chosen) | ADR-152's shape | The domain packages call the catalogue as the mirror engine calls the lister; `VersionProbe` is called only by the queue's run in `internal/formathost`, an edge package; no format claims a call it does not answer | Two packages to read for one interface; the contracts package leaves one check of R-ARCH-010 to the catalogue's package |
| (b) Everything in `formats`, the engine in `internal/formathost` | No leaf | One place | The engine and the expansion leave the domain package the work packages give them, and the queue's expansion moves with them |
| (c) A port per call in the domain package, bound by the composition root | No leaf | Narrow ports | Every type twice, one copy per side (Q-ARCH-284's reason against it) |
| (d) Stubs of the five catalogues in the contracts package that answer `ErrNotOffered`, so the check holds at once | Full check now | R-ARCH-010 whole from the start | Five adapters that say they answer the lookup and answer nothing: the declaration would lie until R3 |

**Choice:** (a). **Rationale:** the leaf is the project's answer to a contract that a domain package calls; `VersionProbe` stays in the
contract because its result is the contract's `Probe`, and its only caller is an edge package. The development agent would revisit the
split if a domain package needs `VersionProbe`.

**Applied in the spec:** R-CUR-007 (the interface block); [architecture.md](architecture.md) R-ARCH-008 (the contract block) and R-ARCH-010
(the check of the adapter from the catalogue's package on); [../developer/remote-curation.md](../developer/remote-curation.md) (the files of
C and R3).

### Q-CUR-110 · The ports of the domain package speak in a repository's ID, and the decider reads no database

Status: **Decided by the development agent** — selected from the options below while building the contracts package; it stands until the
owner objects.

Context: the developer page named the ports `rules.Decider` (`Decide(repo, name, version)`, `Package(repo, name)`), `queue.Lookup` and
`requests.Lookup` without saying what `repo` is. The repository model will hold the compiled rule set in its snapshot (R-CUR-006) and so
imports the domain package; a port that took the repository's type would make that import a cycle.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ports at the root of `internal/remotecuration` in plain values: `Decider.Rules(ctx, repoID) (Rules, error)`, whose `Rules` answer `Decide(name, version)` and `Package(name)`; `Queue.Active` and `Requests.Open` by repository ID, package and versions; stubs `DeliverAll`, `NoQueue`, `NoRequests` (chosen) | The rule of `internal/vuln` | No cycle whatever the repository model imports; the lookup reads the replica's snapshot without a statement (R-ARCH-027); a consumer cannot leave its error unhandled | One lookup of the rule set by ID per request or step where the caller holds the loaded repository |
| (b) Ports that take `*repository.Repository` | The snapshot in hand | No second lookup | The repository model cannot import the package that holds the compiled rule set |
| (c) Ports in the sub-packages (`rules.Decider`) | As the page named them | Each next to its builder | A consumer that needs the three imports three packages; the stubs need a home before their packages exist |

**Choice:** (a). **Rationale:** the domain package is the vocabulary every package of the topic shares (modes, kinds, effects, reasons,
the queue's states, origins, outcomes, failure classes and steps, the job, queue and task names), so its ports belong with it.

**Amended (2026-12-25): the lookup answers an error, once per request or step.** The port had answered `Decide` and `Package` by
repository ID and no error, so rules that could not be read counted as rules that deliver everything: in that moment a person with only
the populate right could have started the download of a version the rules block. Now the port hands out the repository's rules or an
error, and a consumer decides everything of one request or step on what it got.

| The lookup | Answer |
|---|---|
| The snapshot cannot be read, or cannot confirm the repository in time | the error: `503 unavailable` to a request; a sync's step queues nothing and is repeated |
| The repository is gone, is no remote, or has no rules | everything is delivered: nothing of the first is fetched or served, and the others have no rules to refuse with |

The serve point and the documents do not use the port: they decide on the rules of the repository the request loaded (R-CUR-003). Two
other answers were not taken. "Not delivered" on a failure would end a sync's run as if it had succeeded and show a rule that does not
exist. A documented gap would leave open a check that need not open.

**Applied in the spec:** R-CUR-005 (rules that cannot be read); [../developer/remote-curation.md](../developer/remote-curation.md) (the
contracts the packages build on).

### Q-CUR-111 · The purge of a retired repository removes its queue and examinations and keeps its rules and requests

Status: **Decided by the development agent** — selected from the options below while building the contracts package; it stands until the
owner objects.

Context: a well-known repository the product no longer declares is retired: disabled, its row kept as a tombstone, its content purged by
`upstream_repository_purge`, which content goes and which configuration stays decided per table and held to the schema's cascading keys by
`TestR_REPO_067_ThePurgeOfARetiredRepository` (R-REPO-067, Q-REPO-376, Q-REPO-391). This page's tables with such a key are
`remote_delivery_rules`, `remote_delivery_requests`, `remote_download`, `remote_download_bulks` and `remote_examinations`;
`remote_delivery_request_askers` reaches a repository through a request, `deb_remote_descriptions` through an index.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The queue, its bulks and the examination rows are purged; the rules and the requests (with their askers) are kept (chosen) | Derived work goes with the content, people's decisions stay with the row | The purge's rule as it stands (content goes, configuration stays); a waiting row of a repository that serves nothing would only end `skipped`; an examination row names content the purge removes; a rule or a request is an act of a named person, kept as the claims and the exposure rules are | Kept rules and requests of a repository nobody can use |
| (b) Everything of this page is purged | Nothing remains | No rows of a dead repository | A person's decisions vanish without an event of their own; a repository declared again (R-REPO-067) would start without its curation |
| (c) Everything is kept | Nothing changes in the purge | Smallest change | Queue rows that point at removed content, examination rows of versions no longer stored |

**Choice:** (a). The Debian descriptions go with their index, which the purge removes, through their foreign key; the askers stay with their
request.

**Rationale:** the purge removes what the content implies and keeps what a person decided, the line R-REPO-067 already draws. The
development agent would revisit the requests if a retired repository's open requests are shown anywhere as waiting for a decision.

**Applied in the spec:** R-CUR-021 ("A repository that goes away"); [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-067
step 5 (a sentence); the function in [00114_remote_curation.sql](../../internal/meta/postgres/migrations/00114_remote_curation.sql).

### Q-CUR-40 · A refusal's count is summed on the replica and written every five seconds

Status: **Decided by the development agent** — selected from the options below while building the delivery rules (package R2); it
stands until the owner objects.

Context: R-CUR-004 said the count of a client's refusals in the request list is "written with the event's throttle", once a minute per
repository, package, version and client address. Its acceptance criterion counts two refusals within a minute as 2, which a write once a
minute shows only after that minute.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The event once a minute as specified; the counts summed per subject in the replica's memory and written by one statement per subject every 5 s (chosen) | `internal/remotecuration/rules/store/record.go` | A refused client in a loop costs one write per subject per period, not per request; the list is at most 5 s behind; a test waits seconds, not a minute | A crash loses up to 5 s of counts ([H-1800](../security/remote-curation.md#h-1800--a-replica-loses-up-to-five-seconds-of-refusal-counts-at-a-crash)) |
| (b) A write per refusal | Exact | Simple | A refused CI loop writes per request |
| (c) The count written with the event, once a minute | As written | Fewest writes | The count lags a minute; the test waits a minute |

**Choice:** (a). **Rationale:** the count is a figure for a decider, not a record that must survive a crash; the bound of writes is the
point of the throttle. The development agent would revisit the period if the request list's writes show in the database's load.

**Applied in the spec:** R-CUR-004 ("Record").

### Q-CUR-41 · The vocabulary and the compiled rules are leaves; the contract hands a format the rules; the Host records a refusal

Status: **Decided by the development agent** — selected from the options below while building the delivery rules (package R2); it
stands until the owner objects. It changes the layering the contracts package chose (R-ARCH-002, Q-CUR-110).

Context: a format filters its documents by the rules of the request's repository (R-CUR-003 point 3) and refuses a package whole at its
document, and a format may import only leaves besides the contract (R-ARCH-008). The contracts package registered `internal/remotecuration`
whole as a domain package; its root imports nothing of the module.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The root (`Mode`, `Decision`, the ports) and `internal/remotecuration/rules` (the compiled `Set`, the decision, the `Refusal`, the journal's `Narrowing`) are leaves; the store and the record of a refusal are `rules/store`, domain; the contract adds `Delivery`, `Undelivered`, `RefusalOf`, `DeliveryView`, `DocumentView`, `JoinViews`, `DocumentFingerprint`, `SystemRead`, `MemberDelivery`, `MemberRules`, `ModeReason` and the Host's service `RecordRefusal` (chosen) | A format reads `rq.Repo.Delivery()` through the contract | One decision for the core and the formats; a refusal is recorded once, in `ServeRoute`, wherever it was decided; additions keep contract version 11 (R-ARCH-025) | The layer table names five sub-packages of the topic one by one |
| (b) A port of the Host that answers per package and version | No new leaf | The formats call the Host | A document of thousands of versions calls the Host per version; the virtual merge needs a member's rules, which the Host does not name |
| (c) An optional interface of the Host found by a type assertion | No contract method | Small | R-ARCH-008 forbids a type assertion to an interface of the contract outside `CapabilitiesOf` |

**Choice:** (a). Also registered with it: the code `invalid_name` (422), which R-CUR-006 named and the contracts package had not
registered. **Rationale:** what every format needs to decide a document is a pure value; the machinery that writes stays domain. The
development agent would revisit (b) if a format needed rules that the snapshot cannot hold.

**Applied in the spec:** [architecture.md](architecture.md) R-ARCH-008 (the Host block, `MemberRules`, the paragraph of supporting
names); `internal/archtest/layers.go`, `internal/archtest/imports.go`.

### Q-CUR-42 · The places the rules decide, as built; kit check 23; OCI and Debian in the kit

Status: **Decided by the development agent** — selected from the options below while building the delivery rules (package R2); it
stands until the owner objects.

Context: R-CUR-003 names three places; building them showed four details the page left open: where step 5a stands for a document, how a
system read and the documents an artifact's gate reads are treated, how OCI's tags list is filtered, and what kit check 22 (now 23) holds
for a Debian remote whose documents pass unchanged.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A document of a package (or a version) the rules do not deliver is refused before the cache lookup, stored or not; an artifact at step 5a for a miss and at the serve point when stored; the documents a format's gate reads for an artifact are not refused (the artifact decides); a system read is not refused at a document or the serve point, while a mirror's pass and the image database's fill admit only what the rules deliver; OCI filters its tags list itself on the cached name, `Host.PathsAllowed` joins no rule; the kit takes a Debian remote's `InRelease` as a `Passthrough` document (chosen) | `internal/formathost/remote.go`, `signature_gate.go`, `mirror_host.go`, `internal/formats/oci/delivery.go`, `internal/formats/formattest/checks_delivery.go` | One answer for a refused document, a stored infected file of a refused version still answers `malware_found` (Q-CUR-7), scanner-trivy still delivers only its database to the scanning's fill, a Docker Hub name's second spelling is not refused by a rule that names the first | A document refused while stored is never served stale |
| (b) Every refusal at step 5a after the cache lookup | As R-REPO-025 orders it | Literal | A stored document of a refused package would be served, and each format would refuse it again |
| (c) The rules joined into `Host.PathsAllowed` | One filter for every listing | Generic | OCI asks it for both spellings of a name: `library/nginx` allowed refuses `nginx`, so the pull answers 404 |

**Choice:** (a). The check of the delivery rules is kit check 23: 21 was taken by the package shapes (R-BAS-086) and 22 is the
catalogue's (R-ARCH-010).

**Built and held** (package R2, 2026-11-23):
- R-CUR-001: the decision (`internal/remotecuration/rules`, `TestR_CUR_001_TheDecisionTable`, `TestR_CUR_001_ThePackagesDecision`).
- R-CUR-002: no patterns on a remote (`TestR_CUR_002_ARemoteHasNoIncludeOrExcludePatterns`), a blocked package listed and marked
  (`TestR_CUR_002_ABlockedPackageStaysListedAndIsMarkedNotDelivered`), the search guard (`TestR_CUR_002_TheSearchGuard`, NuGet's forwarded
  search), both spellings of a Docker Hub name (`TestR_OCI_038_ARuleOfEitherSpellingDecidesAnOfficialImage`).
- R-CUR-003: before a fill, at the serve point and in the documents of the five formats (kit check 23, in both modes and with no upstream
  request for a refused one; `TestR_CUR_003_…` in `npm` and `debvirtual` (the Debian remote and its virtual repository), OCI's manifest by
  digest in `ociremote` (`TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject`)).
- R-CUR-004: the refusal's shapes (kit check 23), the virtual walk and the record (`TestR_CUR_004_AVirtualRepositoryWalksPastARefusingMember`,
  `TestR_CUR_004_TheRefusalsText`).
- R-CUR-005: the rules' operations (`TestR_CUR_005_WhoReadsWritesAndChecksTheRules`).
- R-CUR-006: the store, the limits, the revision, the propagation to a second replica, the journal's part `rules`
  (`TestR_CUR_006_TheRulesAreWrittenCheckedAndPropagated`), the part `deliveryMode` (`repository/journal_narrowed_test.go`).
- R-CUR-017: the mirror's scope and the rules (`TestR_CUR_017_TheMirrorAdmitsWhatItsScopeAndTheRulesAdmit`,
  `TestR_CUR_017_AMirrorStoresWhatItsScopeAndTheRulesBothAdmit`).

**Built with the landing** (the three items the first report left open):
- R-CUR-005: the rows of the project `upstream` on `upstream/npmjs` and the `409 managed_by_product` of a rule's write and removal on
  `upstream/scanner-trivy` (`TestR_CUR_005_TheRowsOfTheProjectUpstream`, area `repository`, on the replicas of the testenv harness, which
  wire the rules' API).
- R-CUR-006: the replay of the parts `rules` and `deliveryMode` after a restore, and the fail-closed disable of a rule set at its bound
  (`TestR_CUR_006_TheRulesAndTheModeNarrowedAfterARestorePointAreReplayed`, area `backup`).
- R-CUR-004: the refusal through a Bastion (`TestR_CUR_004_ARuleRefusalReachesTheClientThroughABastionAndIsNotKept`, unit,
  `internal/bastion/engine`); it found that a Bastion kept the refusal for its answer period, which Q-CUR-44 ends.

**Built since** by R5a, R5b and R6: the screens of the rules (R-CUR-018, "As built") and the manual's sentences about them
([remote-repositories.md](../manual/administer/remote-repositories.md)). The forms of a remote offer no include and exclude patterns, and the
mirror's form has **Mirror only these packages**.

**Rationale:** each detail keeps one answer per question. The development agent would revisit the treatment of a stored document of a
refused package if serving it stale were wanted.

**Applied in the spec:** R-CUR-003 (this block), [architecture.md](architecture.md) R-ARCH-010 (checks 21 to 23),
[formats/oci.md](formats/oci.md) R-OCI-038 (the tags list).

### Q-CUR-43 · A mirror without its bound does not run, and says so

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: with R-CUR-017 a mirror's scope moved from the repository's `includePatterns` to `remote.mirror.include`, and a remote's stored
patterns are no longer read (no migration, by the stage's rule). The bound of R-REPO-052 was checked only when a mirror was saved, and a
pass took `remote.mirror.include` with "empty means everything". A mirror of a public registry stored with patterns as its only bound would
therefore have stored everything the upstream offers at its next pass.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dispatch and the pass apply the save's predicate (`repository.UnboundedMirror`): such a mirror is not dispatched, a pass of it ends `skipped: unbounded`, its status reads `unbounded`, its run answers 422 `mirror_unbounded` (chosen) | `internal/repository/validate_mirror.go`, `internal/mirror/engine.go`, `internal/mirror/pass.go`, `internal/api/v1/mirror_api.go` | One predicate for the save and the run, so what a save refuses never runs, whatever stored it; the owner sees why it stands and what fixes it; nothing is lost (a pass in progress keeps its pending names) | A stored mirror stops until an administrator gives it a scope or `maxBytes` |
| (b) A pass of an unbounded mirror stores nothing beyond a default byte bound | A hidden `maxBytes` | It keeps running | A bound nobody chose; the mirror fills up to it with what nobody asked for |
| (c) Copy the stored include patterns into `remote.mirror.include` on read | A migration path | Nothing stops | The stage forbids migration paths (pre-alpha, no installations to carry) |

**Choice:** (a). The state `unbounded` stands after `paused` and before `failing`: a paused mirror does not run either, and the pause is
the choice someone made. The alert `QuaderMirrorStale` fires for it after an hour, as for any mirror whose next pass is overdue; its text
names the cause. **Rationale:** the guard costs one lookup in the snapshot per dispatch and pass, and it is the only thing that protects
a stored mirror whose owner never reads the change. The development agent would revisit (b) if a mirror that stops were worse for an
installation than one that fills.

**Applied in the spec:** [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-052, R-REPO-056; R-CUR-017.

### Q-CUR-44 · A Bastion keeps no refusal of the rules: an allow reaches its clients at once

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a Bastion keeps the main installation's `403` as the caller's URL answer for the answer period (`bastion.answers.period`, 5 min by
default, R-BAS-020), and a feed entry ends it early: a token, principal or grants entry, or the `content` entry of a narrowing. The refusal
of the rules (`403 not_allowed_in_repository`, R-CUR-004) is lifted by an allow, which is a widening and journals nothing, so the test of a
refusal through a Bastion showed the kept refusal replayed after the allow for the rest of the period. The refusal already says
`Cache-Control: no-store`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A Bastion keeps no `403` that says `Cache-Control: no-store`; it relays it unchanged (chosen) | `internal/bastion/engine/forward.go` (`onPass`, `noStore`) | An allow reaches a Bastion's clients as it reaches the main installation's; the Bastion honours the directive the refusal carries; no new feed kind | A client that retries a refused version in a loop through a Bastion costs the main installation one request each time, bounded by the Bastion's guard and budget; the main installation decides it from its snapshot before any fill |
| (b) Keep it, as a refusal of a right is kept (the owner's rule that a widening of a right may take the period) | As before | Fewest requests | A person whose package a Maintainer just allowed is refused for up to 5 min (an hour at the most) behind a Bastion, and nowhere else |
| (c) Journal an allow as a feed entry that ends the URL answers of the repository | A widening in the revocation feed | Keeps the refusals | The feed carries revocations; a widening in it changes R-BAS-015's classification for every Bastion |

**Choice:** (a). **Rationale:** the owner's rule about a right's widening is about who may read; the rules decide what a repository
delivers to everyone who may, and the refusal marks itself as not to be stored. The development agent would revisit (b) if refused loops
through Bastions showed in the main installation's load.

**Applied in the spec:** R-CUR-004 ("A Bastion"); [bastion.md](bastion.md) R-BAS-020, R-BAS-022 (the check of a cached artifact).

### Q-CUR-45 · A remote's stored patterns are not read into its document either

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a remote stored with include or exclude patterns (every remote saved before the rules, and `upstream/scanner-trivy`, whose
product pattern was `aquasec/trivy-db`) kept them in its document while the snapshot ignored them. An update starts from the stored
document, so every update of such a remote answered 422 `not_applicable` at `/includePatterns`, the screens offer no field to clear
them, and the reconcile of `quader migrate` that writes scanner-trivy's product rule failed with it: a replica of the profile of the
renders did not start (found while rendering this change).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The document of a remote is read without patterns, as the snapshot reads it (chosen) | `toDocument` in `internal/repository/store.go` | One reading of a remote everywhere; the next write stores the section without them; nothing is migrated | A stored list stays in the row until that write (it is read by nothing) |
| (b) The reconcile clears the patterns of a system repository | `setFixed` | Smallest | Every other stored remote still cannot be updated, through the API or the screens |
| (c) The validation lets unchanged stored patterns pass | A compare in the update | Keeps the stored lists visible | The document shows a member that does nothing and that no screen offers |

**Choice:** (a). **Rationale:** R-CUR-002 says a remote has no patterns; the document is where a reader and a writer meet that rule.
The development agent would revisit it if a remote's old lists were wanted as a record (the audit log has them).

**Applied in the spec:** R-CUR-002 (the paragraph on stored sections).

### Q-CUR-130 · Until the catalogue's screens land, the strip holds the content and Downloads, and a visitor sees none

Status: **Superseded by [Q-CUR-150](#q-cur-150--the-strip-holds-the-content-upstream-and-downloads-for-every-signed-in-reader-the-strip-counts-the-open-requests-itself)** with the tab Upstream (R5b); it was
decided by the development agent while building the tab strip and the tab Downloads (R5a).

Context: R-CUR-018 gives a remote's page three tabs, and the tab **Upstream** (search, levels, rules, requests) is R5b's, which needs the
catalogue (R3) and the rules' screens. The specification says how **Upstream** looks once built, not before. The queue's API answers a
signed-in reader only (`authenticated: true`, R-CUR-005); a public remote is read by visitors without a session.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The strip holds the content and **Downloads** until R5b adds **Upstream**; a visitor without a session sees no strip (chosen) | Two tabs now, three later | Every tab leads to a screen that does its job; no label promises what is not there; one tab is no strip, as on the page System status (Q-UI-652) | The strip changes when R5b lands |
| (b) **Upstream** as a tab now, with a sentence that the upstream's search comes later | Three tabs now | The final shape at once | A tab that does nothing: a label that promises more than the thing does (the style guide's rule of text) |
| (c) The strip for a visitor too, with **Downloads** answering 401 | One shape for everyone | Uniform | A tab that leads a visitor to a refusal |

**Choice:** (a). **Rationale:** the specification has no placeholder state, and a screen that only says "later" is the kind of element
that takes room without being the screen's job. The development agent would revisit (c) if the queue becomes readable without a session.

**Applied in the spec:** R-CUR-018 (the tab strip's paragraph).

### Q-CUR-131 · The tab's filters are the states as pressed buttons with their counts, and Failure as a select, in the address

Status: **Decided by the development agent** — selected from the options below while building the tab Downloads (R5a); it stands until the
owner objects.

Context: R-CUR-018 asks for "the counts by state as filters" and "the filter **Failure** by class". The head of other lists is
`<quader-list-head>` with a drawer of filters and chips (R-UI-100); the usage screens choose their period with pressed buttons in the
selection's fill (R-UI-183). The API's filter of a class is the query parameter `class`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **All**, **Waiting**, **Running**, **Failed**, **Done** as pressed buttons with their counts as badges; **Failure** a select beside them; the address `state`, `failure`, `bulk` (chosen) | The specification's drawing | The counts are what a person following a cache's build looks at, and each is one click; the control is one the app has (the period of the usage screens); a link opens the same view | A head that differs from the lists with a drawer |
| (b) The list head with a drawer holding the state and the class, the counts in a line above | The head of every list | One head for every list | The counts and the filter apart; a filter of five values behind a drawer |
| (c) The states as a second `tab-nav` under the repository's strip | The reference's state tabs of an issue list | Familiar from the reference | Two tab strips one over the other read as one navigation of two levels |

**Choice:** (a). Cancelled rows, which the counts do not hold, are under **All**. The address names the filter by its label, `failure`,
and the screen sends it as the API's `class`. **Rationale:** the development agent would revisit (b) if the tab gains more filters
(origin, a package's name) than one row holds.

**Applied in the spec:** R-CUR-018 (the tab Downloads, "As built").

### Q-CUR-132 · A row offers Retry or Cancel by its state to whom the API lets change it, and a bulk's line stands over its rows

Status: **Decided by the development agent** — selected from the options below while building the tab Downloads (R5a); it stands until the
owner objects.

Context: R-CUR-005 lets the person who started a row, the holders of `manage` and the administrator retry or cancel it, and a row a probe
or a client caused whoever may fill that version; the server decides each call. R-UI-163 gives a row with one action its word, a row with
several a menu.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One word per row by its state (**Retry** for failed and cancelled, **Cancel** for waiting and running), offered where the API says that the caller may act on the row ([Q-CUR-79730](#q-cur-79730--a-row-says-whether-the-caller-may-act-on-it)); the opened row shows the failure without a second **Retry**; a bulk's line only where the address names the bulk (chosen) | The row's one action | One way to each job (the action cell); no action shown that the server refuses; a bulk is reached from its rows | A bulk that has no row is reached from nowhere |
| (b) **Retry** and **Cancel** to every reader, the server's refusal in a notice | Simple | No check | An action offered that the server refuses for most readers |
| (c) A list of the repository's bulks above the rows | Every bulk at a glance | A bulk without its rows | An API of its own (a list of bulks) that R-CUR-012 does not have |

**Choice:** (a). **Rationale:** R-CUR-018's "and **Retry**" in the opened row and the action cell are one job; the action cell keeps it
where every other list has it. **Revisited for (c)** on 2026-11-24 by
[Q-CUR-168](#q-cur-168--the-tab-downloads-lists-the-repositorys-bulks-over-its-rows-a-failed-one-says-what-failed-and-starts-again):
a bulk that failed before its first row was reached from nowhere.

**Applied in the spec:** R-CUR-018 (the tab Downloads, "As built").

### Q-CUR-133 · The tab reads the queue again while the repository has a row that waits or runs, keeping what is shown

Status: **Decided by the development agent** — selected from the options below while building the tab Downloads (R5a); it stands until the
owner objects.

Context: R-CUR-018 refreshes the tab every 5 s "while something waits or runs", with **Pause automatic refresh**. The jobs list starts its
list again at every refresh (`PagedResource.start`), which drops what **Load more** added and closes nothing because it opens nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The timer runs while the answer's counts hold a waiting or running row of the repository, or the bulk shown expands or waits; a refresh reads the first page again with as many rows as are shown (at least 50, at most 500) and replaces them; a filter starts over (chosen) | The repository's state decides | A filter of done rows still follows a build that goes on; the rows opened and loaded stay; no list empties between two reads | A page of 500 rows every 5 s for whoever loaded that many |
| (b) The timer runs while a row shown waits or runs | The rows shown decide | Quiet under a filter of finished rows | The counts go stale while the cache is built |
| (c) Restart the list at each refresh, as the jobs list | The existing pattern | One pattern | The opened failure closes under the reader every 5 s |

**Choice:** (a). The pause is the tab's own, a pressed button at the head's end; it lasts while the tab is open. **Rationale:** the
development agent would revisit the cap if a refresh of 500 rows shows in the API's figures.

**Applied in the spec:** R-CUR-018 (the tab Downloads, "As built").

### Q-CUR-134 · A failure's class and step stand in words, with their value in a muted line of code below

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

Context: the opened row of the tab Downloads showed the class and the step of a failure each in words with its value beside them,
"Step  The answer's status `status`" and "Class  Upstream error `upstream_error`": where the words and the value share a word, the line
reads as one phrase said twice. The value stays, since it is what a script filters on (Q-CUR-20) and what the filter **Failure** puts
into the address.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The words, and below them the value as code in the muted second line the shared table gives a technical name (`.secondary`), for every failure (chosen) | One place for the value in every row | No stutter: the eye reads the words and finds the value under them; the value is where it was in every failure; no new style | One line more per fact |
| (b) The value only where it differs from the words | A judgement per value | Shorter where they agree | "Differs" has no rule a reader can see (`upstream_error` against "Upstream error", `status` against "The answer's status"); the value a script needs is missing in some rows and present in others, and German words always differ |
| (c) The value alone | The code | Shortest | A reader who does not script reads `upstream_rate_limited` instead of a sentence |

**Choice:** (a). The step and the class keep their words first; the code (`Code`) and the file, the address and the status keep their
own rows. **Rationale:** the two readers of the details, a person and a script's author, each find their part at one place; the
development agent would revisit it if a reader asks for the values to be hidden behind a toggle.

**Applied in the spec:** R-CUR-018 (the tab Downloads, "As built"). Code: [remote-downloads.html](../../web/src/app/features/repositories/downloads/remote-downloads.html),
[remote-downloads.spec.ts](../../web/src/app/features/repositories/downloads/remote-downloads.spec.ts).

### Q-CUR-150 · The strip holds the content, Upstream and Downloads for every signed-in reader; the strip counts the open requests itself

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building the tab Upstream (R5b); it
stands until the owner objects. It replaces Q-CUR-130.

Context: R-CUR-018 gives the label **Upstream** the count of open requests for those who may set rules. The API counts them in the
capabilities (`GET …/upstream`, `openRequests`), which asks the format's catalogue and can reach the upstream (once per cache period) and
fails while the upstream is down. The list of requests (`GET …/delivery-requests?state=open`) reads Quader's own tables and answers no
total.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The tab Upstream passes the capabilities' count; on the other tabs the strip reads the open entries once (up to 100, "100+" beyond) for a holder of `manage` or the role `admin`, and nothing for anyone else (chosen) | Two readers of one count | The content's page asks no upstream; the count is right where it is shown first | A page of up to 100 entries for a count |
| (b) The strip reads the capabilities on every tab | One reader | One number | Every view of a remote's content asks its catalogue, and its label loses the count while the upstream is down |
| (c) A count of open requests in the repository's document | Exact and cheap | — | An API change for a label |

**Choice:** (a). A visitor without a session sees no strip, as before. **Rationale:** the development agent would revisit (c) if the
entries of a repository exceed a page often.

**Applied in the spec:** R-CUR-018 (the tab strip), [api-and-ui.md](api-and-ui.md) R-UI-052. Code:
[repository-tabs.ts](../../web/src/app/features/repositories/content/repository-tabs.ts) (named remote-tabs.ts until Q-UI-1067).

### Q-CUR-151 · One field searches and looks up; the address holds the query; the levels are a breadcrumb and links

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building the tab Upstream (R5b); it
stands until the owner objects.

Context: R-CUR-018 wants a search where the upstream answers one, the lookup by exact name where only that works (said plainly), and in
mode `onlyAllowed` the lookup for a reader whose search withholds hits. R-CUR-004's refusal links `…/upstream?name=<name>`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One field with **Search** and **Look up by exact name**; where the upstream has no search, **Look up** alone and the upstream's sentence under the field; `q`, `name`, `level` and `namesOnly` in the address; a package looked up stands above the list under its name with **Close** (chosen) | One place to type | The refusal's link and a shared link open the same view; the reader who is told to look a package up does it in the field they used | Two buttons beside a field |
| (b) A field per act | Separate | Each labelled for itself | Two fields for one name |
| (c) The lookup as a link under each empty search | Implicit | Fewer controls | A reader in `onlyAllowed` has to search first to find the lookup |

The levels: the breadcrumb of the level (from **Upstream**) and its children as links, so a suite of Debian and its components are
reached by following them; a root that lists nothing (an npm scope, a Docker Hub namespace, Q-CUR-63) offers a field named by the kind of
the level to enter one by its name, and then no empty list. A level that lists packages offers **Download this sub-section…** to those who
decide. A sub-section's rule is not offered at a level: a level's name is a name pattern in some formats only (a Debian suite is not), so
sub-section rules are written in the rule list (Q-CUR-153). Where the search reads the index Quader holds (Debian), **Read the index** stands
at a level and beside the field of a root that lists nothing (Q-CUR-270).

**Choice:** (a). **Rationale:** the development agent would revisit (b) if a format's lookup takes more than a name.

**Applied in the spec:** R-CUR-018 (the tab Upstream, "As built (R5b)"). Code:
[remote-upstream.ts](../../web/src/app/features/repositories/upstream/remote-upstream.ts).

### Q-CUR-152 · A version's acts are a word for a reader and a menu for those who decide; the rule is a column, the verdicts a word or a link

Status: **Superseded by [Q-CUR-201](#q-cur-201--a-versions-acts-stand-where-their-state-stands) (W-28, 2026-11-25).** Decided by the
development agent on 2026-11-24 — selected from the options below while building the tab Upstream (R5b); it
stands until the owner objects.

Context: R-CUR-018's drawing shows a version's acts as buttons side by side ([Allow][Discard]). R-UI-163 gives a row with one action its
word and a row with several a menu, and the layout checks refuse a table whose action cells are built two ways. Those who decide have
**Download** or **Download for examination**, **Allow**, **Block**, **Remove rule** and **Discard**; a reader **Download** (a version the
rules deliver, where they may fill the repository) or **Request**. The rule that decided and the verdicts are facts of the version; a
stored version's verdicts are its version page's (Q-CUR-61), an unstored one's vulnerability verdict is `upstream/vulnerabilities`'.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A reader's row has at most one act, its word; the row of those who decide is the menu **Actions for &lt;name&gt; &lt;version&gt;** with **Allow** and **Block** always (the effect the version's own rule has is **Remove rule** in its place), so every row has two acts or more; the rule that decided is a column **Rule**; an unstored version's verdict is a word (**None known**, **Known as malicious**, **Blocked in triage**), a stored one's the link **Open the version** to its page; a format without verdicts says so once at the package (chosen) | R-UI-163 in every row | One construction per table; an explicit allow of a delivered version is meaningful (it outlasts a narrower block and a change of the mode, R-CUR-001) | A menu where the drawing has buttons |
| (b) The drawing's buttons | R-CUR-018's drawing | Every act one click away | Two to four words per row, against R-UI-163 and the layout checks |
| (c) The rule under the state's badge | One column fewer | Narrower | The cell's first line is no longer the badge's (the layout check `row-offset`, R-UI-172) |

**Choice:** (a). The package's acts stand as buttons in the opened package's head, which is no row. **Rationale:** the development agent
would revisit the verdicts' link (Q-CUR-61 (b)) if a decider needs the badges in the list itself. **Revised on 2026-11-24**
([Q-CUR-157](#q-cur-157--a-packages-versions-are-three-columns-the-facts-under-the-version-the-rule-under-the-delivery-the-verdicts-under-the-cache)):
the rule that decided stands under the delivery's badge and the verdicts under the cache's state, not in columns of their own, so
that the list is a table at 1,024 px; the badge stays its cell's first line, which was (c)'s objection.

**Applied in the spec:** R-CUR-018 (the tab Upstream, "As built (R5b)"). Code:
[upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts).

### Q-CUR-153 · The requests panel answers by a row's menu and dialogs; the rule list is a dialog that adds sub-sections

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building the tab Upstream (R5b); it
stands until the owner objects.

Context: R-CUR-018 sets the requests apart with **Allow** and **Decline**; R-CUR-015's allow takes `as` and `downloadEveryVersion`, a decline
a reason and `discard`. The rule list is "a dialog or a page section". The examined versions' verdicts are read where every stored
version's are (Q-CUR-146).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A bordered panel **Requests** with the count; each entry its subject, who asked (with the askers' notes) or how often clients were refused, the time, the examination (its row's state, **Examined 39.2.0** with **Verdicts** to the version page, or why it did not start); **Allow…** and **Decline…** in the entry's menu, each a dialog with its choices; a reader's **Your requests** with the state, a decline's reason and **Withdraw**; **Rules** opens the rule list as a dialog that adds a sub-section's rule (pattern and effect) and removes any, read only for `repositories:read-config` (chosen) | The acts with their choices | The allow's two choices and the decline's reason are asked where they are made; the list's package and version rules are set where the package is shown, with its versions in view | Two clicks to an allow |
| (b) **Allow** and **Decline** as words on the entry, the choices in a later edit | Faster | One click | Two words in a list item (R-UI-163); a decline without its reason |
| (c) The rule list as a section of the settings page | With the mode | One place for the configuration | A Maintainer sets rules and does not read the settings page (R-CUR-005) |

**Choice:** (a). **Rationale:** the development agent would revisit (b) for the allow if deciders answer many entries in a row.

**Applied in the spec:** R-CUR-018 (the requests, the rule list). Code:
[delivery-requests-panel.ts](../../web/src/app/features/repositories/upstream/delivery-requests-panel.ts),
[request-dialogs.ts](../../web/src/app/features/repositories/upstream/request-dialogs.ts),
[delivery-rules-dialog.ts](../../web/src/app/features/repositories/upstream/delivery-rules-dialog.ts).

### Q-CUR-154 · The section Delivery saves `remote.delivery` alone and leads to the rules on the tab Upstream

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building the settings' section (R5b);
it stands until the owner objects.

Context: R-CUR-018 puts the mode, **Fetch for examination when someone asks** and the days of the retention into a closed section
**Delivery** of the settings page; the mode is configuration (`repositories:write-config` or the project's Owner, R-CUR-005), the rules
are `manage`'s. The page's other sections save through the form's model (`settings-sections.ts`), which other builders change.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A component of its own that patches `remote.delivery` with the page's `ETag`, after **Mirror** on every remote but a system repository, opened by the address's `#delivery` (the tab's **Change**), with a link to the tab Upstream for the rules (chosen) | As **Download links** | The section's save touches one member; a remote's other sections are unchanged | A second save path beside the form's sections |
| (b) A section of the form's model | As **Mirror** | One model | A change of shared files for three values |

**Choice:** (a). **Rationale:** the development agent would revisit (b) when the form's model moves every section to one pattern.

**Applied in the spec:** R-CUR-018 (the settings page). Code:
[repository-delivery.ts](../../web/src/app/features/repositories/repository-delivery.ts).

### Q-CUR-155 · The catalogue's own states are sentences of the screen; the upstream's own sentences stand as the upstream wrote them

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building the tab Upstream (R5b); it
stands until the owner objects.

Context: R-CUR-018 names the sentences of the upstream down ("until 10:42"), the budget used up ("try again in 40 s"), a document too
large and a format without search. The API answers `503 upstream_assumed_offline`, `503 upstream_pause`, `429 catalogue_budget_exhausted` and
`502 catalogue_answer_too_large` with `Retry-After`; `searchNote`, `searchReason`, `levelsReason` and a page's `note` are English
sentences the server writes per upstream.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The three refusals, the offline mode and a call not offered as the screen's own translated sentences in a warning line, the time computed from `Retry-After`; the server's sentences shown as written; the catalogue's reads never repeated by the client (chosen) | The screen speaks | A state reads as a state, not as an error with **Retry**; a budget is not spent by an automatic retry | The upstream's sentences stay English in German |
| (b) Every failure in the shared error notice | One pattern | Nothing new | "upstream_assumed_offline" with **Retry** says less than the specification's sentence |

**Choice:** (a). The sentence of the budget says "the upstream catalogue's budget": the API's refusal does not say whether the
repository's or the person's ran out. **Rationale:** the development agent would revisit the server's sentences if the API answers them
as codes. Revisited for the sentence under the search field by [Q-CUR-166](#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language): `searchNote` and `searchReason` became the code
`searchHint`, which the screen says in its language.

**Applied in the spec:** R-CUR-018 (the states). Code:
[upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts).

### Q-CUR-156 · An OCI remote's stored tags are the tags its package screens list

Status: **Decided by the development agent on 2026-11-24** — selected from the options below when R5b's renders showed the tags an OCI
remote had pulled as not stored; it stands until the owner objects.

Context: `stored` (R-CUR-009, Q-CUR-61) was read from the live rows of `package_versions`. An OCI remote writes none: a tag it holds is
its cache entry `<name>/_tags/<tag>` (R-OCI-036, Q-OCI-121), listed by the view `oci_remote_tags` when a client fetched it, a download
ahead stored its image or a mirror holds the repository. So every tag of an OCI remote answered `none`, the image `none`, and the preview
of a download ahead counted no tag as stored. npm, NuGet, Debian and Ansible Galaxy remotes write version rows at a fill and were not
affected.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The statement adds an OCI remote's tag entries, each kept by the view's rules written as checks per entry from the page's packages, as the version list's `PackageViewTagPageDesc` does (chosen) | One statement, two branches | The catalogue's `stored` is what the package screens list and open; measured 1.4 ms for three names among 400,000 tag entries, 28 ms for 200 names of 40 tags each | The view's rules stand in a third place |
| (b) The statement reads `package_version_listing` | The view as it is | The rules in one place | The planner reads every tag entry of every OCI remote before it joins the names: 1.1 s for three names, measured the same day |
| (c) An OCI remote writes version rows for its tags | As the other formats | One branch | A tag moves and expires as a cache entry; a second record of it to keep in step, against Q-OCI-121 |

**Choice:** (a). **Rationale:** the screen opens a stored version's page (Q-CUR-61), so what the catalogue calls stored must be what the
version list holds. The development agent would revisit (b) if the view can be read from a package's side without reading every tag
entry.

**Applied in the spec:** R-CUR-009 (as built). Code:
[upstream_catalogue.sql](../../internal/meta/postgres/queries/upstream_catalogue.sql) `CatalogueStoredVersions`. Test:
`TestR_CUR_009_TheCatalogueSaysStoredOfATagARemotePulledThrough` (area `ociremote`).

### Q-CUR-157 · A package's versions are three columns: the facts under the version, the rule under the delivery, the verdicts under the cache

Status: **Decided by the development agent on 2026-11-24** — selected from the options below when R5b's renders showed a package's
versions as blocks at 1,024 px; it stands until the owner objects.

Context: the list of a package's versions on the tab Upstream had seven columns and the acts (**Version**, **Published**, **Size**,
**Delivery**, **Rule**, **Cache**, **Verdicts**, Q-CUR-152). Their least widths with a cell's padding of 16 px on each side need more
than the list has at 1,024 px beside the side bar (about 690 px, measured in the renders), so the shared table stacked its rows
(R-UI-174): five lines a version, 24 versions over several screens, on the list a person scrolls most on the tab. Four columns and the
acts (the verdicts still a column) were measured the same day: they still stacked for a reader, whose act is the word **Request** or
**Download** and not a menu, and they wrapped **Open the version** beside a column with room to spare (`cramped`). At 390 px a list
may stack.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Version** (the version, its flags, under it the published time and the size, "Size not told" where the upstream does not tell it, and an image's platforms), **Delivery** (the badge, under it the rule that decided: "Rule: this version", "Rule: the package", "Rule:" and a sub-section's pattern), **Cache** (the state, under it **Open the version** for a stored version or the vulnerability verdict of one that is not stored, "No known vulnerability" where none is known) and the acts (chosen) | Three columns | The list is a table from 1,024 px on for every kind of user; a row's first line is the version, its state and its cache; nothing moves into a menu | Published, size and verdict have no column of their own to scan down |
| (b) The verdicts and the rule behind the row's menu | Three columns | As narrow | A reader has no menu (Q-CUR-152), and a verdict is a fact, not an act |
| (c) Published and size hidden below 64 rem of the list's width (`narrow` columns) | Seven columns at 1,440 px | Nothing changes where there is room | Published and size are gone at 1,024 px, and the rule and the verdict still need their room |

**Choice:** (a). The verdict "None known" became "No known vulnerability": under the cache's state it no longer has a column's name that
says what is known. The layout check `row-offset` measured a cell whose badge has a line of text under it on that text, 16 px under the
row's line; a control on a line of its own above the cell's text is now the cell's first line (the fixture in
[layout-checks.spec.ts](../../web/e2e/renders/layout-checks.spec.ts)), which was Q-CUR-152 (c)'s objection. **Rationale:** the facts a
person reads per version stay in the row, and the render run holds the form at 1,024 px with the screens' `tables` (`stacked` finding).
The development agent would revisit (c) if a person asks to sort or scan by the published time. **Revised by
[Q-CUR-201](#q-cur-201--a-versions-acts-stand-where-their-state-stands) (W-28, 2026-11-25):** no action column; the switch stands under
**Delivery** beside the badge, the cache's one act under **Cache** on its state's line, a reader's **Request** under **Delivery**.
**Revised by [Q-CUR-305](#q-cur-305--a-versions-size-is-a-column-and-its-download-a-button-at-the-rows-end) (the owner, 2026-12-20):** the
size is a column of its own, no longer a line under the version.

**Applied in the spec:** R-CUR-018 (the tab Upstream, "As built (R5b)"); Q-CUR-152 (the rule's and the verdicts' columns). Code:
[upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts),
[upstream-package.html](../../web/src/app/features/repositories/upstream/upstream-package.html),
[upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts) `verdictText`; the check in
[layout.ts](../../web/e2e/renders/layout.ts) (`row-offset`); the screens' [upstream.ts](../../web/e2e/renders/upstream.ts)
`upstreamVersions`.

### Q-CUR-160 · An OCI referrers tag is no version: it follows its subject

Status: **Decided by the development agent on 2026-11-24** — selected from the options below when the end-to-end case of the leg `oci`
(R6) found it; it stands until the owner objects.

Context: with the tag `3` of an image allowed in mode `onlyAllowed`, `docker pull` (Docker 29 with the containerd image store) fetched the
index, the platform manifest and its layers, then asked the referrers API for the platform manifest's digest; the upstream answered 404,
Docker fell back to the referrers tag schema of the OCI distribution specification (`GET …/manifests/sha256-<hex of the subject>`), the
rules refused that tag as a version nobody had allowed, and Docker failed the pull with the rules' text. Every OCI remote with version
rules whose upstream answers the referrers API with 404 (the test upstream does; which public registries do was not read) could not
pull an allowed tag with Docker. The same case found a second defect on the way: the decision of a manifest by digest
read the stored tags with no transaction and answered 500 (`TagTargets`, now read in a short transaction of its own).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A referrers tag is no version (`Classify` gives none, as for a manifest by digest); the tag's handler decides it by its subject's digest with the rule of R-OCI-038 (chosen) | The attachments' index follows the manifest it describes | Docker pulls an allowed tag; the referrers of a refused manifest answer the refusal, as R-OCI-038 says of the referrers API | A version pattern of an endpoint's exposure or a permission now decides such a tag by its image, as it decides a manifest by digest |
| (b) Answer every referrers tag of a remote with rules 404 | Docker goes on without attachments | Simple | Hides the attachments of an allowed image (its signatures, which the signature gate reads) |
| (c) Leave it a version; the operator allows `sha256-*` | No code | Nothing changes | A rule that names no image's version; every operator meets the failed pull first |

**Choice:** (a). **Rationale:** a referrers tag names a digest, not a release; the rules' unit is the tag a person allows. The
development agent would revisit it if a registry's clients ask for the tags of cosign's older layout (`sha256-<hex>.sig`, `.att`) under
rules: those stay versions here, since no client of the legs asks for them on a pull.

**Applied in the spec:** [formats/oci.md](formats/oci.md) R-OCI-038. Code: `Classify` in
[paths.go](../../internal/formats/oci/paths.go), `remoteManifestGet` in
[remote_handlers.go](../../internal/formats/oci/remote_handlers.go), `TagTargets` in
[store_signatures.go](../../internal/formatdata/oci/store_signatures.go); held by the area `ociremote`
(`TestR_OCI_038_AnAllowedTagsManifestIsServedByItsDigestAndAReferrersTagFollowsItsSubject`) and the leg `oci` (`TestOCICuration_R_CUR_004_…`).

### Q-CUR-161 · Each format's end-to-end case is the remote's own refusal, an allow and a download ahead; what the clients print is measured

Status: **Decided by the development agent on 2026-11-24** — selected from the options below while building R6; it stands until the
owner objects.

Context: R-CUR-022 named what each format's leg shows: a range resolved from a filtered document (npm, NuGet), `denied:` of `docker
pull`, apt through the virtual repository, the newest allowed version of `ansible-galaxy`. The virtual repository's filtered Debian index
is held already by the area `debvirtual` (R-CUR-003), the virtual walk by the area `npm`, and what a client prints at a refusal was not
known for four of the five clients.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One case per format in its own set, on a remote of its counting test upstream in mode `onlyAllowed`: the client refused (what it prints, a row of the manual's table), an allow of one version through the API (where the client resolves a range or "the newest", it takes the allowed one), a version downloaded ahead through the queue and allowed that the client takes from the cache (the stub's count) (chosen) | The three acts every remote's user meets, through the client | Each behaviour once: the virtual index and walk stay the integration's; the clients' messages become a measured table | Debian's case shows the remote's bare 403 (H-1726), not the virtual repository's index |
| (b) The table of R-CUR-022 as written | — | As specified | The virtual Debian index twice, and the queue's effect on a client never shown |

**Choice:** (a). NuGet resolves the floating version `2.*` (a plain minimum takes the lowest version, not the newest); Docker 29 prints
the registry's message after `error from registry:`, not `denied:` (R-CUR-004's table now says so). **Rationale:** a client shows what a
remote's user meets; what a format shares is tested once below the client. The development agent would revisit it if a client's
behaviour through a virtual repository differs from its behaviour through the remote.

**Applied in the spec:** R-CUR-004 (the OCI row), R-CUR-022 (the end-to-end row). Tests: `Test<Format>Curation_R_CUR_004_…` in
`test/e2e/<format>_curation_test.go`, helpers in [curation_clients_env_test.go](../../test/e2e/curation_clients_env_test.go).

### Q-CUR-162 · A Debian index APT fetched by its hash is parsed

Status: **Decided by the development agent on 2026-11-24** — selected from the options below when the end-to-end case of the leg `deb`
(R6) found it; it stands until the owner objects.

Context: R-DEB-023 says every `Packages` index a remote stores is parsed. The parse was enqueued only by the fill of an index at its plain
path; APT 3.0 fetches every index by its hash when the release says `Acquire-By-Hash: yes` (the test upstream's, Debian's and Ubuntu's
archives do), here by its SHA-512, and a by-hash file is content that no fill hook of an index saw. A Debian remote that only APT read had
no parsed rows: the tab Upstream found none of its packages, a download ahead of a version had no file to name, and the pool files were
stored without the digest check of R-DEB-022. The integration area `debremote` fetched the plain `Packages.gz` and never met it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit of a by-hash file below a `binary-<arch>` directory enqueues the parse of that directory's `Packages`; the job reads the index the current release names for it by its SHA-256 (chosen) | The rows follow what APT reads | One coalesced job per index and release, a no-op when parsed already; no new column | The job may fetch the index a second time from the upstream (by its SHA-256 where APT took the SHA-512), once per release |
| (b) Match the by-hash file to its index by its digest | Exact | The stored file is the one parsed | The SHA-512 of an index is not stored: a column and a migration for a match the release already implies |
| (c) Parse every index a release lists when it is stored | Rows before any client | The catalogue is full at once | Every component and architecture of a large archive on every release, what **Read the index** (Q-CUR-62) leaves to a person |

**Choice:** (a). **Rationale:** a remote parses what its clients read, as R-DEB-023 intended. The development agent would revisit it if a
large archive's second fetch per release shows in the upstream's quota.

**Applied in the spec:** [formats/debian.md](formats/debian.md) R-DEB-023. Code: `byHashFilled` in
[hooks.go](../../internal/formats/deb/hooks.go); held by `TestR_DEB_023_AnIndexFetchedByItsHashIsParsed` (area `debremote`) and the leg
`deb` (`TestDebCuration_R_CUR_004_…`).

### Q-CUR-163 · The background engine of the role api shares the caches of its read-only view

Status: **Decided by the development agent on 2026-11-24** — selected from the options below when the journey of the tab Upstream
(R6) found it on the kind cluster; it stands until the owner objects.

Context: Q-CUR-60 lets the role `api` build a background engine at the first catalogue call. That role has built, at its start, the
read-only view of the remote members for the explanation of a resolution (Q-ARCH-294), on the same engine code, which registers the
per-repository state and the negative L1 in the process's cache registry; the second engine registered both again, the registry refused
it with a panic, and every catalogue call of the role `api` answered 500. The integration tests ran the catalogue on the role `all`,
which has no view; the renders answered the catalogue in the browser. On an installation that separates `api` from `packages`, as the
chart does by default (its Deployments `api` and `packages`), the tab **Upstream** answered no search, no lookup and no package.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The engine takes the view (`proxy.Options.View`) and reads the state and the negative L1 through the view's two caches (chosen) | One registration per process | The same rows by the same readers; the change area still invalidates the shared entry | The view's engine reloads only the repositories it knows at once; the background engine loads its others at its next read |
| (b) The background engine registers its caches under other names | Two copies | Simple | Two caches of the same rows, both flushed, twice the memory |
| (c) The background engine on a cache registry of its own | Isolated | No coupling | That registry hears no change area: a circuit opened elsewhere stays unseen up to the safety period |

**Choice:** (a). **Rationale:** the view and the engine read one state; one cache of it is the registry's rule (R-ARCH-032). The
development agent would revisit it if the role `api` gets the remote engine of the client path, which would make the view unnecessary.

**Applied in the spec:** none (the wiring of Q-CUR-60). Code: `Options.View` in [engine.go](../../internal/proxy/engine.go),
`virtualEngineArea.view` in [wire_virtual_engine.go](../../internal/app/wire_virtual_engine.go), `buildEngine` in
[wire_mirror_host.go](../../internal/app/wire_mirror_host.go); held by `TestR_CUR_009_TheCatalogueAnswersOnAReplicaOfTheRoleAPI` (area
`npm`) and the journey `24-upstream.spec.ts`.

### Q-CUR-164 · The catalogue keeps a page that found nothing only when it asked the upstream

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after R6's builder recorded that a Debian
lookup made before the remote's index was parsed stayed empty for up to five minutes; it stands until the owner objects.

Context: the catalogue kept every page for `proxy.catalogue.cache_ttl` (300 s) per replica (R-CUR-008), a not-found as well. The period
protects the upstream's budget: a second identical call sends no request. A Debian remote's catalogue sends none at all; it answers from
the indexes the remote parsed (R-DEB-036), which a client's `apt update` or a download ahead fills at any moment. A lookup or a search made
before the parse kept "nothing" on that replica for the period, though the rows held the package seconds later; the end-to-end case of
the leg `deb` and the integration case of the area `debremote` had to read the rows in the database instead of the catalogue for it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A page that found nothing is kept only when a request of the call reached the network; the engine sees it in the budget's `Spend`, which the lent upstream calls before every request (chosen) | No format flag: whatever answers from Quader's own rows or stored copies and found nothing is asked again | Every format that searches its own rows is covered without declaring it; an upstream's not-found keeps its period and its budget; no contract change | A query that finds nothing is run again at every call, a statement on Quader's own rows; a page that found something stays up to the period old after a parse |
| (b) The epoch of the repository's last parse in the cache's key, read per call through a new optional call of the format | Every page of a parsed index is dropped at the next parse | A version the parse added shows at once on a page that found something, too | A database read at every call, also one the cache answers, which halves what the cache saves for Debian; a call of the format contract and of Debian's data port, in the kit's lists |
| (c) No page of a format whose search is `index` is kept | Debian's catalogue reads its rows every time | Simple | Keyed on the search's kind, though the lookup and the levels are what goes stale; every page read again, also those that found something |

**Choice:** (a). **Rationale:** the period exists to spare the upstream's budget (R-CUR-008), and a call that sent no request spent none,
so keeping its "nothing" only hides what the next parse adds. A page that found something is as old as any upstream's page may be. The
development agent would revisit (b) if a person misses a version the parse added on a package page within the period, or if the queries
that find nothing show in the database's load.

**Applied in the spec:** R-CUR-008 ("Short caching" and the unit criterion). Code: `call` and `foundNothing` in
[catalogue.go](../../internal/remotecuration/catalogue/catalogue.go); held by `TestR_CUR_008_TheCatalogueEngine` (unit), by
`TestR_DEB_036_TheCatalogueSearchesTheIndexesTheRemoteParsed` (area `debremote`, which now looks the package up before the parse and waits
on the catalogue) and by the leg `deb` (`TestDebCuration_R_CUR_004_…`, which waits on the catalogue instead of the database rows).

### Q-CUR-165 · A level the upstream does not have says so, with the format's naming rule and one suggestion built from it

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after the owner's report of 08:05 ("Die
Suche nach meinem namespace scheitert."); it stands until the owner objects.

Context: on the owner's installation the tab **Upstream** of the Docker Hub remote, at the namespace entered by name `guided-traffic`,
said "This level lists no package." Docker Hub's namespace is `guidedtraffic`: its namespaces hold no hyphen, and its listing
(`/v2/namespaces/{namespace}/repositories`) answers a namespace it does not have with `200` and an empty page, not a `404`. Measured on
2026-11-24 with public requests (the formats' `testdata/catalogue/README.md`): the same holds for Quay's listing, npm's key range of a
scope on the replication host and the Galaxy's collection index; each operator has an account of the name that answers `404` for one it
does not have: Docker Hub `/v2/users/{name}` (`200` a user, `308` to `/v2/orgs/{name}` an organization; `/v2/namespaces/{name}` answers
`405`), Quay `/api/v1/organization/{name}` and `/api/v1/users/{name}` (an organization answers only the first, a user only the second),
npm `/-/org/{scope}/package` (`200` for an organization's and a user's scope, `404 Scope not found`), the Galaxy `v3/namespaces/{name}/`.
GitLab's project API answers `404` with the message `404 Project Not Found`; a Debian archive has a suite when it has its `InRelease` or
`Release`, whose `Components` and `Architectures` name the rest.

Decision 1, where the difference lives:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `discover.LevelPage.Unknown` (`*UnknownLevel`: the rule the name breaks, its forbidden characters, a suggestion), set by the format; the API's `unknown` with the upstream's display name; the screen's sentence by the level's kind (chosen) | A field of the contract's page | One screen branch for every format; the engine keeps such a page like any page an asked upstream answered; a format that cannot tell sets nothing and the screen says what it said | A field every format may set, held by kit check 22 where its fixture names an unknown level |
| (b) `404 catalogue_not_found` for an unknown level | An error | No new field | An error is not kept by the cache, so every look at the same wrong name spends the budget again; the screen shows the shared error notice with **Retry**, which a wrong name does not need; a suggestion has no place |
| (c) A sentence of the format in English | Free text | No closed set | Not translated; the German screen would carry English |

Decision 2, what it costs: a level that lists nothing on its first page asks at most two accounts of its name besides the listing, by
`HEAD` (`discover.Exists`; Quay's two, Debian's `InRelease` and `Release`, which the stored copy answers without a request), and only
then; a level that lists something costs nothing more. Kit check 22 holds the bound: at most three reads of the upstream.

Decision 3, the naming rule before any request:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only what is certain is refused unasked: a Docker Hub namespace's characters outside `[a-z0-9_]` (its rule is lowercase letters and digits; the underscore of its oldest namespaces and their lengths are not certain, so a name with one is asked for), a Galaxy namespace's outside `[a-z0-9_]`; npm's scope keeps the name parser's refusal (`400`) (chosen) | The rule's certain part | No request for a name no namespace can have, the owner's case among them | A Docker Hub name of three characters is asked for |
| (b) Docker Hub's whole rule, 4 to 30 lowercase letters and digits | Stricter | One request fewer for a short name | A namespace of the registry's first years that breaks today's rule could not be browsed |

Decision 4, how far the suggestion goes:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One candidate made by the format's rule from the name, asked once and named only when the upstream has it: Docker Hub drops the forbidden characters (`guided-traffic` → `guidedtraffic`), the Galaxy turns a hyphen into an underscore and drops the rest (`netbox-community` → `netbox_community`, the namespace of that GitHub organisation); none for a name that keeps the rule (chosen) | One request, only after a rule break | A suggestion that is never wrong (the upstream has it); constant cost | No help for a typo that keeps the rule |
| (b) The upstream's search for the name | Fuzzy | Finds typos | Docker Hub's search for `guided-traffic` answered `apache/traffic_*` and none of the owner's; a page of guesses for one request more |
| (c) No suggestion | Nothing | No request | The owner's case needs the one word the rule implies |

**Choice:** 1 (a), 2 as stated, 3 (a), 4 (a). **Rationale:** the person entered a name and needs to know whether it is wrong or the
level empty, in the words of the level's kind and, where the format has a rule, the rule; the screen stays one branch and the cost one
constant per format. The development agent would revisit 3 (b) if Docker Hub documents that no namespace breaks its rule, and 4 (b) if
a person reports a typo the rule does not catch.

**Applied in the spec:** R-CUR-007 (the page and its acceptance), R-CUR-009 (`unknown`), R-CUR-018 (the screen); ADR-277 (the contract's addition);
[formats/oci.md](formats/oci.md) R-OCI-038, [formats/npm.md](formats/npm.md) R-NPM-049, [formats/ansible.md](formats/ansible.md)
R-ANS-047, [formats/debian.md](formats/debian.md) R-DEB-036; [architecture.md](architecture.md) check 22. Code: `UnknownLevel`,
`Forbidden`, `Exists` and `EmptyOrUnknown` in [discover/catalogue.go](../../internal/mirror/discover/catalogue.go); each format's
`catalogue.go`; `unknownLevel` and `catalogueUpstream` in [upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go); `unknownLevelText`,
`nameRuleText` and `suggestionText` in [upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts).

### Q-CUR-166 · The hint under the upstream search is a code the screen says in its language

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after its own look at the renders of the
unknown level (09:10); it stands until the owner objects.

Context: under "Upstream durchsuchen" the German screen of a Docker Hub remote read "Docker Hub's repository search, which its operator
does not document; an official image is library/<name>." The capabilities carried `searchNote` and `searchReason`, English sentences
each format wrote per upstream, and the screen showed them as written (Q-CUR-155). They spoke to an operator (how the upstream's
interface is documented, how it ranks) rather than to a person who wants a package, and none was translated. The texts as they stood:
npm "The registry ranks names, descriptions, keywords and maintainers; a query takes 2 to 64 characters." (and "This npm registry does
not answer searches." while off); NuGet "The upstream searches listed packages only; id:, packageid:, owner: and tags: narrow a query." and
"This NuGet upstream has no search resource; look a package up by its exact ID."; OCI on Docker Hub the sentence above (and "Docker Hub's
search did not answer as expected; look an image up by its name or list a namespace." while off), on Quay "Quay's search of public
repositories by name and description.", on ghcr.io "ghcr.io offers no search and no listing of images; look an image up by its full
name.", on GitLab "GitLab's registry offers no search; look an image up by its full name or list a project's images.", on a registry
without a preset "This registry offers no search; look an image up by its full name."; Ansible Galaxy "The Galaxy ranks the namespace,
the name, the tags and the description of the highest version." (and "This Galaxy does not answer the keyword search; list a namespace or
look a collection up by its exact name." while off); Debian "Quader searches the indexes the remote has read, as apt search does: every
word in the name, its Provides or its short description; a suite whose indexes are not read is not searched."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A code: `discover.CatalogueCaps.SearchHint` from a closed list in the leaf (`discover.SearchHints`), one per upstream whose hint differs; `UnavailableError.Hint` for a search the engine turns off; the API's `searchHint` enum replaces `searchNote` and `searchReason`; the screen writes the sentence per code with `$localize` (chosen) | The screen speaks, as for the unknown level (Q-CUR-165) | Every sentence is in the screen's language and written for a person: what to type, an example, and where there is no search what to enter instead; a format adds its codes and the screen a sentence each, a constant per format | A new upstream's hint needs a code in the leaf, the API's enum and the screen; a Go test holds the enum to the leaf, kit check 22 a format's caps to the list |
| (b) The server writes the sentence in the language of `Accept-Language` | Server-side translation | One field, no enum | A second catalogue of German texts in Go beside the screen's, which nothing else in the API has; the glossary and the formal-German check would not reach it |
| (c) Code and parameters (an example name from the format) | Code plus values | The example comes from the format | The example is the screen's wording, not a fact of the upstream; one field more for no gain |
| (d) No hint | Nothing under the field | Nothing to translate | Docker Hub's `library/<name>`, npm's 2 to 64 characters, NuGet's `id:` and why there is no search are lost |

**Choice:** (a). The codes and their sentences:

| Code | Upstream | English | German |
|---|---|---|---|
| `dockerHub` | OCI, Docker Hub | Search for an image name, for example nginx; official images are under library/<name>. | Suchen Sie nach einem Image-Namen, z. B. nginx; offizielle Images liegen unter library/<Name>. |
| `dockerHubUnavailable` | OCI, Docker Hub's search off for the cache period (R-CUR-008) | Docker Hub's search is not available at the moment; enter an image's full name, for example library/nginx, or open a namespace. | Die Suche von Docker Hub ist zurzeit nicht verfügbar; geben Sie den vollständigen Namen eines Images ein, z. B. library/nginx, oder öffnen Sie einen Namespace. |
| `quay` | OCI, Quay | Search for an image name or a word of the description, for example prometheus. | Suchen Sie nach einem Image-Namen oder einem Wort aus der Beschreibung, z. B. prometheus. |
| `ghcr` | OCI, ghcr.io | ghcr.io offers no search; enter an image's full name, for example stefanprodan/podinfo. | ghcr.io bietet keine Suche; geben Sie den vollständigen Namen eines Images ein, z. B. stefanprodan/podinfo. |
| `gitlab` | OCI, GitLab | GitLab's registry offers no search; open a project to see its images, or enter an image's full name. | Die Registry von GitLab bietet keine Suche; öffnen Sie ein Projekt, um seine Images zu sehen, oder geben Sie den vollständigen Namen eines Images ein. |
| `ociRegistry` | OCI, a registry without a preset | This registry offers no search; enter an image's full name. | Diese Registry bietet keine Suche; geben Sie den vollständigen Namen eines Images ein. |
| `npmRegistry` | npm | Search for a package name, a keyword or a maintainer, for example express; a search takes 2 to 64 characters. | Suchen Sie nach einem Paketnamen, einem Schlüsselwort oder einem Maintainer, z. B. express; eine Suche umfasst 2 bis 64 Zeichen. |
| `npmNoSearch` | npm, a registry without the search route | This registry offers no search; enter a package's exact name, for example express. | Diese Registry bietet keine Suche; geben Sie den genauen Namen eines Pakets ein, z. B. express. |
| `nugetSearch` | NuGet | Search for a package ID or a word of the description, for example Serilog; id:, owner: and tags: narrow the search. | Suchen Sie nach einer Paket-ID oder einem Wort aus der Beschreibung, z. B. Serilog; id:, owner: und tags: grenzen die Suche ein. |
| `nugetNoSearch` | NuGet, a service index without a search resource | This NuGet upstream offers no search; enter a package's exact ID, for example Serilog. | Dieser NuGet-Upstream bietet keine Suche; geben Sie die genaue ID eines Pakets ein, z. B. Serilog. |
| `nugetV2Search` | NuGet, a v2 feed's `Search()` ([formats/nuget.md](formats/nuget.md) Q-NUGET-253) | Search for a package ID or a word of the description, for example git. | Suchen Sie nach einer Paket-ID oder einem Wort aus der Beschreibung, z. B. git. |
| `galaxy` | Ansible Galaxy | Search for a namespace, a collection name, a tag or a word of the description, for example docker. | Suchen Sie nach einem Namespace, einem Collection-Namen, einem Tag oder einem Wort aus der Beschreibung, z. B. docker. |
| `galaxyNoSearch` | Ansible Galaxy without the keyword search | This Galaxy offers no search; open a namespace or enter a collection's exact name, for example community.general. | Diese Galaxy bietet keine Suche; öffnen Sie einen Namespace oder geben Sie den genauen Namen einer Collection ein, z. B. community.general. |
| `aptIndex` | Debian | Search for words of a package's name or short description, for example nginx; Quader searches only the suites whose index it has read. | Suchen Sie nach Wörtern aus dem Namen oder der Kurzbeschreibung eines Pakets, z. B. nginx; Quader durchsucht nur die Suites, deren Index es gelesen hat. |
| `helmIndex` | Helm (ADR-453) | Search for words of a chart's name, description or keywords, for example prometheus; Quader searches the index it has read. | Suchen Sie nach Wörtern aus dem Namen, der Beschreibung oder den Schlüsselwörtern eines Charts, z. B. prometheus; Quader durchsucht den Index, den es gelesen hat. |
| `condaIndex` | Conda (ADR-694) | Search for a word of a package's name, for example numpy; Quader searches the indexes it has read. | Suchen Sie nach einem Wort aus dem Namen eines Pakets, z. B. numpy; Quader durchsucht die Indizes, die es gelesen hat. |
| `cargoSearch` | Cargo, an upstream whose `config.json` names an `api` (ADR-701) | Search for a crate's name or a word of its description, for example serde. | Suchen Sie nach dem Namen eines Crates oder einem Wort aus seiner Beschreibung, z. B. serde. |
| `composerSearch` | Composer, an upstream whose `packages.json` names a `search` ([formats/composer.md](formats/composer.md) Q-COMPOSER-40, ADR-761) | Search for a package's name or a word of its description, for example monolog; a package's full name, such as drupal/token, is found first. | Suchen Sie nach dem Namen eines Pakets oder einem Wort aus seiner Beschreibung, z. B. monolog; der vollständige Name eines Pakets, etwa drupal/token, wird zuerst gefunden. |
| `rubygemsSearch` | RubyGems, a source's search API ([formats/rubygems.md](formats/rubygems.md) Q-GEMS-50) | Search for a gem's name or a word of its summary, for example nokogiri; a gem's exact name is found first. | Suchen Sie nach dem Namen eines Gems oder einem Wort aus seiner Zusammenfassung, z. B. nokogiri; der genaue Name eines Gems wird zuerst gefunden. |
| `rpmIndex` | RPM ([Q-RPM-60](formats/rpm.md#q-rpm-60--the-catalogue-is-the-parsed-rows-its-search-hint-is-rpms-own)) | Search for a word of a package's name, for example httpd; Quader searches the folders whose index it has read. | Suchen Sie nach einem Wort aus dem Namen eines Pakets, z. B. httpd; Quader durchsucht die Ordner, deren Index es gelesen hat. |
| `pubSearch` | pub, an upstream's `api/search` ([formats/pub.md](formats/pub.md) Q-PUB-23, [Q-ARCH-1384](architecture.md#q-arch-1384--the-contract-gains-the-repositorys-host-rule-in-a-probes-answer-and-the-search-hint-pubsearch-as-additions)) | Search for a package's name or a word of its description, for example http; a package's exact name is found first. | Suchen Sie nach dem Namen eines Pakets oder einem Wort aus seiner Beschreibung, z. B. http; der genaue Name eines Pakets wird zuerst gefunden. |
| `conanSearch` | Conan, a remote's recipe search ([formats/conan.md](formats/conan.md) Q-CONAN-59, [Q-ARCH-1406](architecture.md#q-arch-1406--the-contract-gains-the-header-of-a-probes-answer-and-the-search-hint-conansearch-as-additions)) | Search for a part of a package's name, for example zlib; a package's exact name is found first. | Suchen Sie nach einem Teil des Namens eines Pakets, z. B. zlib; der genaue Name eines Pakets wird zuerst gefunden. |
| `cranIndex` | CRAN, a remote's source index ([formats/cran.md](formats/cran.md) Q-CRAN-67, [Q-ARCH-1458](architecture.md#q-arch-1458--a-remotes-file-is-held-to-an-announced-md5-and-the-search-hint-cranindex-is-added)) | Search for a part of a package's name, for example ggplot; a package's exact name is found first. | Suchen Sie nach einem Teil des Namens eines Pakets, z. B. ggplot; der genaue Name eines Pakets wird zuerst gefunden. |
| `vsxSearch` | VS Code extensions, an Open VSX registry's `api/-/search` ([formats/vsx.md](formats/vsx.md) R-VSX-018, [Q-ARCH-1465](architecture.md#q-arch-1465--the-contract-gains-the-search-hint-vsxsearch)) | Search for a word of an extension's ID, name or description, for example yaml; an extension's exact ID, such as redhat.vscode-yaml, is found first. | Suchen Sie nach einem Wort aus der ID, dem Namen oder der Beschreibung einer Erweiterung, z. B. yaml; die genaue ID einer Erweiterung, etwa redhat.vscode-yaml, wird zuerst gefunden. |
| `hexNames` | Hex, the upstream's signed list of its packages ([formats/hex.md](formats/hex.md) Q-HEX-91, [Q-ARCH-1492](architecture.md#q-arch-1492--a-formats-own-stage-of-the-upstream-test-is-handed-the-settings-and-the-search-hint-hexnames-is-added)) | Search for a part of a package's name, for example phoenix; a package's exact name is found first. | Suchen Sie nach einem Teil des Namens eines Pakets, z. B. phoenix; der genaue Name eines Pakets wird zuerst gefunden. |
| `noSearch` | an upstream without a search and without a hint of its own (the engine's fallback for a search turned off without one) | This upstream offers no search; enter a package's exact name, or paste its install command or the address of its page. | Dieser Upstream bietet keine Suche; geben Sie den genauen Namen eines Pakets ein oder fügen Sie seinen Installationsbefehl oder die Adresse seiner Seite ein. |

The upstream's own name (Docker Hub, ghcr.io, GitLab) is not translated. `searchHint` is null where a format names none or one the API
does not know; the screen then shows no sentence. `levelsReason` and the detail of `400 catalogue_not_offered` stay English sentences
of the API: the screen shows neither (a page's `note` became a code the screen writes,
[Q-CUR-281](#q-cur-281--the-explicit-act-passes-the-guard-and-the-notes-are-codes)) (the refusal has its own sentence, Q-CUR-155). The contract's version stays
11: two fields of `discover.CatalogueCaps` became one and `discover.UnavailableError` gained one, no method changed its meaning or left,
and every format moved in the same change (ADR-277). **Rationale:** a hint a person reads is in the screen's language and says what to
type, as the unknown level's sentence does; the development agent would revisit (b) if the API ever answers more than a handful of
server-written sentences a screen shows.

**Applied in the spec:** R-CUR-007 (the capabilities and their Go block), R-CUR-018 (the search and the sketches); Q-CUR-155 (the note
that it was revisited); [formats/oci.md](formats/oci.md) R-OCI-038, [formats/npm.md](formats/npm.md) R-NPM-049,
[formats/nuget.md](formats/nuget.md) R-NUGET-035, [formats/ansible.md](formats/ansible.md) R-ANS-047, [formats/debian.md](formats/debian.md)
R-DEB-036; the API's `UpstreamCatalogue.searchHint`. Code: `SearchHint` in
[discover/catalogue.go](../../internal/mirror/discover/catalogue.go); each format's `catalogue.go`; the engine's `turnOff` in
[catalogue.go](../../internal/remotecuration/catalogue/catalogue.go); kit check 22 in
[checks_catalogue.go](../../internal/formats/formattest/checks_catalogue.go); `searchHintText` in
[upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts).

### Q-CUR-167 · A bulk's expansion reaches the hosts the catalogue reaches; a row's fetch reaches no more

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after the owner's report of 11:05 on the
UI development profile; it stands until the owner objects.

Context: the owner started "Download every version…" of `guidedtraffic/valkey-operator` on `upstream/docker-hub`. The preview listed 100
versions; the bulk failed within seconds with `foreign_host_denied` at the step `status`: "The upstream document points to the host
hub.docker.com, which is neither the upstream of the repository upstream/docker-hub nor one of its extraHosts." No row was queued. The
tab's catalogue (`formathost.CatalogueUpstream`) reaches the upstream, its `extraHosts`, the mirror's hosts of the format and the
preset's `catalogueHosts`; the expansion's planner (`MirrorHost.planner` over `downloadUpstream`) built its upstream with the mirror's
hosts only, so a read on a catalogue host was refused before it was sent. Which formats it hit: only OCI's Docker Hub preset, whose
tags list is on `hub.docker.com`. OCI's GitLab preset reads `gitlab.com`, an `extraHosts` entry of that preset with `sendCredentials`, so
its expansion passed and sent the repository's credential to the project API, where the tab's catalogue sends none. Quay's and
ghcr.io's lists, npm's registry and replication host (a mirror host), NuGet's search and registrations (`*.nuget.org`, the preset's
`extraHosts`), the Galaxy's API and Debian's indexes are on hosts both paths reach.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The expansion's upstream reaches the hosts of `catalogueHosts` (the mirror's hosts and the preset's catalogue hosts), as hosts without a credential; a row's run keeps the mirror's hosts (chosen) | One list of hosts for the catalogue, whoever reads it | The bulk reads what the preview read; a catalogue host never receives the credential, also on GitLab; a fetch of an artifact reaches no new host | The expansion still spends no unit of the catalogue's budget (R-CUR-008), as before |
| (b) The expansion calls the catalogue's engine (`catalogue.Engine`) with its lender, cache and budget | The tab's path itself | The budget and the cache are shared | A section's bulk of thousands of packages would be throttled by the per-repository budget of browsing (120 a minute) and fail as `bound`; R-CUR-010 names the worker's upstream |
| (c) The presets add their catalogue hosts to `extraHosts` | Data, no code | Nothing to build | A catalogue host would then be reachable by every fetch and receive the credential where `sendCredentials` is set: the widening the rule forbids |

**Choice:** (a). `downloadUpstream` takes `catalogueHosts` when it builds the upstream of an expansion (no row), and the format's mirror
hosts for a row's run. **Rationale:** a catalogue host is declared for listings, and both readers of the listings must reach it the same
way; the development agent would revisit (b) if bulks are found to load an upstream's API beyond what its operator tolerates.

**Applied in the spec:** R-CUR-008 (second hosts), R-CUR-010 (the expansion and its acceptance). Code: `downloadUpstream` in
[background_download.go](../../internal/formathost/background_download.go); the test
`TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem` in
[remote_downloads_test.go](../../test/integration/ociremote/remote_downloads_test.go) with the stub of
[hub_api_test.go](../../test/integration/ociremote/hub_api_test.go).

### Q-CUR-168 · The tab Downloads lists the repository's bulks over its rows; a failed one says what failed and starts again

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after the owner's report of 11:05; it
revisits (c) of [Q-CUR-132](#q-cur-132--a-row-offers-retry-or-cancel-by-its-state-to-whom-the-api-lets-change-it-and-a-bulks-line-stands-over-its-rows).
It stands until the owner objects.

Context: the owner's bulk failed before it queued a row. The tab showed "There is no download yet.", the top bar's panel "Running (0)",
and the notice of the start had promised "its rows wait in the tab Downloads". A bulk was reachable only from a row's origin **Bulk**,
and the API listed no bulks.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET download-bulks` lists a repository's bulks newest first; the tab shows them in a table over its rows (five and **Load more**), with the state, the counters, the failure in words and one action; the notice of a start says that the bulk reads the versions first and leads to the bulk (chosen) | Every bulk at a glance | A bulk that failed before its first row is seen with its cause; a running one shows "Finding versions" before its rows exist | One more list on the tab; an API of its own |
| (b) A failed bulk becomes a row of the queue | No new list | The rows table shows it | A row is one version of one package (R-CUR-011); a bulk is not, and its counters would not fit the columns |
| (c) Only the notice leads to the bulk (`?bulk=<id>`) | No list | Small | Whoever comes later, or misses the notice, sees nothing again |

**Choice:** (a). The failure in words is what failed of the expansion: the list of a package's versions or of a sub-section's packages,
of the upstream by its preset's name where the reader has the remote's address ("Docker Hub's version list could not be read"), else
"The upstream's …", then the class in words and the engine's sentence. **Start again** is offered for a person's failed bulk (not a
request's or an allow's, which their own flow starts) to who may start a bulk, unless the upstream lists no such level
(`catalogue_not_offered`); it starts a new bulk with the failed one's level, subject and bounds through `POST downloads`, the act and the
audit event of a start, rather than a retry that would reset a bulk's state. The list is read on the tab's own refresh and keeps the
tab refreshing while a bulk shown expands or waits. The top bar's panel lists downloads from upstreams: a bulk's expansion fetches no
file, so the panel shows the bulk's rows once they run, and the failure stays the tab's. **Rationale:** a person who started something
must find it whatever happened to it; the development agent would revisit (b) if bulks grow into the hundreds per repository.

**Applied in the spec:** R-CUR-012 (the list and the bulk's representation with `origin`), R-CUR-018 (the tab, as built). Code:
`ListRemoteDownloadBulks` in [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `PGStore.ListBulks` in
[store_pg.go](../../internal/remotecuration/queue/store_pg.go), the tab in
[remote-downloads.ts](../../web/src/app/features/repositories/downloads/remote-downloads.ts), the notice in
[upstream-actions.ts](../../web/src/app/features/repositories/upstream/upstream-actions.ts).

### Q-CUR-169 · A download failure is said in the screen's language from its code; the server's English sentence folds under it

Status: **Decided by the development agent on 2026-11-24** — selected from the options below after its own look at the renders of
Q-CUR-168 (12:10); it stands until the owner objects.

Context: the German tab Downloads read, under "Die Versionsliste von npm public registry konnte nicht gelesen werden", "Unerwartete
Antwort des Upstreams: The download failed at the step status. The upstream document points to the host
replicate.registry.example.com, which is neither the upstream of the repository web/npmjs nor one of its extraHosts." The failure's
`detail` is an English sentence the engine writes (`proxy.Describe`, the queue's own notes), and every opened row and every bulk showed it
as the failure's words. The bulk's opened view also read "0 von 0 gefundenen Versionen sind eingereiht" where its line in the list of
bulks shows a dash. The host of `foreign_host_denied` stood only in that English sentence: the failure had no member for an address
Quader refused to ask, and the three bounds of a bulk shared the code `bulk_bound` while their sentences differed, as did the two
causes of `catalogue_not_offered`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The screen writes the sentence from `code` and the members with `$localize`; a code it does not know reads as its class's sentence; the failure gains `target` (the address the upstream named and Quader refused, without its query); a bulk's bounds get a code each and a bulk without a planner `catalogue_unavailable`; `detail` stays the API's English sentence and folds under **Technical details** (chosen) | The screen speaks, as for the search hint (Q-CUR-166) | Every sentence is in the screen's language and says what the reader can do; a script and an administrator keep the engine's sentence and the code; a new code reads as its class until the screen has a sentence for it | About fifty sentences and their German texts; a code the engine adds needs a sentence here to be more precise than its class |
| (b) The server writes `detail` in the language of `Accept-Language` | Server-side translation | One field | A failure is written once, when it happens, not when it is read: the stored row has one language for every later reader; a second catalogue of German texts in Go |
| (c) The class's sentence only, `detail` folded | Fifteen sentences | Small | "Unexpected answer" says nothing a person can act on: the foreign host and what to add are lost |
| (d) `detail` as it is, marked as English | Nothing to build | — | The screen stays half English, which the owner's German build is meant not to be |

**Choice:** (a). `failureSentence` in [download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts) asks the
families in turn (answers of the upstream, the way to it, what came, the limits, Quader's own state, a bulk's ends) and else the class.
The host of a sentence is `target`'s, else `address`'s; a sentence that names one has a variant without it. The opened row shows the
sentence, then **Technical details** folded (the server's sentence, `lang="en"`; the code and the address stand in the facts below), and
an opened bulk the same with the code; the list of bulks shows the class and the sentence. Nothing found yet reads "Versions found –" in
an opened bulk, as the list's dash. The codes and their sentences:

| Code | English | German |
|---|---|---|
| `foreign_host_denied` (with a target / without) | The upstream points to {host}, which is neither the upstream nor one of the repository's further hosts, so Quader sent no request there. If you trust this host, add it to the repository's further hosts. | Der Upstream verweist auf {host}, der weder der Upstream noch einer der weiteren Hosts des Repositorys ist; Quader hat dorthin keine Anfrage gesendet. Wenn Sie diesem Host vertrauen, tragen Sie ihn bei den weiteren Hosts des Repositorys ein. |
|  | The upstream points to a host that is neither the upstream nor one of the repository's further hosts, so Quader sent no request there. If you trust this host, add it to the repository's further hosts. | Der Upstream verweist auf einen Host, der weder der Upstream noch einer der weiteren Hosts des Repositorys ist; Quader hat dorthin keine Anfrage gesendet. Wenn Sie diesem Host vertrauen, tragen Sie ihn bei den weiteren Hosts des Repositorys ein. |
| `insecure_redirect` (with a target / without) | The upstream sent the request from https to plain http on {host}, and Quader never leaves https. Ask the upstream's operator for an https address. | Der Upstream hat die Anfrage von https auf unverschlüsseltes http auf {host} umgeleitet, und Quader verlässt https nie. Fragen Sie den Betreiber des Upstreams nach einer https-Adresse. |
|  | The upstream sent the request from https to plain http, and Quader never leaves https. Ask the upstream's operator for an https address. | Der Upstream hat die Anfrage von https auf unverschlüsseltes http umgeleitet, und Quader verlässt https nie. Fragen Sie den Betreiber des Upstreams nach einer https-Adresse. |
| `upstream_unexpected_status` | The upstream answered with a status Quader does not expect here. Check the upstream's address in the repository's settings; the start of its answer may say more. | Der Upstream hat mit einem Status geantwortet, den Quader hier nicht erwartet. Prüfen Sie die Adresse des Upstreams in den Einstellungen des Repositorys; der Anfang seiner Antwort kann mehr verraten. |
| `too_many_redirects` | The upstream redirected the request more often than this installation allows. Check the upstream's address in the repository's settings. | Der Upstream hat die Anfrage öfter weitergeleitet, als diese Installation erlaubt. Prüfen Sie die Adresse des Upstreams in den Einstellungen des Repositorys. |
| `upstream_package_mismatch` | The upstream answered with another package than the one asked for; nothing was stored. | Der Upstream hat mit einem anderen Paket als dem angefragten geantwortet; es wurde nichts gespeichert. |
| `upstream_package_renamed` | The upstream has this package under another name now, so nothing was stored. The technical details name it; start the download by that name. | Der Upstream hat dieses Paket jetzt unter einem anderen Namen; es wurde nichts gespeichert. Die technischen Details nennen ihn; starten Sie den Download mit diesem Namen. |
| `upstream_moved` | The upstream answers this path with a redirect to another of its paths. A download in the background does not follow it; the file is stored under the other path when someone asks for it. | Der Upstream antwortet für diesen Pfad mit einer Weiterleitung auf einen anderen seiner Pfade. Ein Download im Hintergrund folgt ihr nicht; die Datei wird unter dem anderen Pfad gespeichert, sobald jemand sie abruft. |
| `npm_invalid_upstream_document`, `nuget_invalid_upstream_document` | The upstream's document of the package is not valid; nothing was stored. A later attempt succeeds once the upstream corrects it. | Das Dokument des Upstreams zu diesem Paket ist ungültig; es wurde nichts gespeichert. Ein späterer Versuch gelingt, sobald der Upstream es korrigiert. |
| `upstream_timeout` | The upstream did not answer in time. A later attempt may succeed. | Der Upstream hat nicht rechtzeitig geantwortet. Ein späterer Versuch kann gelingen. |
| `source_network_unavailable` | This replica has no address in the network the repository sends its requests from; another replica may have one. An administrator checks the repository's source network. | Dieses Replikat hat keine Adresse in dem Netz, aus dem das Repository seine Anfragen sendet; ein anderes Replikat hat vielleicht eine. Ein Administrator prüft das Quellnetz des Repositorys. |
| `upstream_secret_unavailable` | The repository's credential for the upstream cannot be read on this replica. A Maintainer or Owner enters it again in the repository's settings. | Die Zugangsdaten des Repositorys für den Upstream können auf diesem Replikat nicht gelesen werden. Ein Maintainer oder Eigentümer gibt sie in den Einstellungen des Repositorys erneut ein. |
| `upstream_integrity_mismatch` | The file does not match the digest the upstream announced, so it was not stored. | Die Datei passt nicht zu dem Digest, den der Upstream angekündigt hat; sie wurde nicht gespeichert. |
| `upstream_digest_missing` | The upstream announces no digest for the file and the repository requires one, so it was not stored. | Der Upstream kündigt für die Datei keinen Digest an, das Repository verlangt aber einen; sie wurde nicht gespeichert. |
| `oci_digest_invalid` | The content does not match its digest, so it was not stored. | Der Inhalt passt nicht zu seinem Digest; er wurde nicht gespeichert. |
| `oci_size_invalid` | The image exceeds a size limit of this installation, so it was not stored. | Das Image überschreitet eine Größengrenze dieser Installation; es wurde nicht gespeichert. |
| `upstream_content_type_blocked` | The upstream answered with a page in place of the file, usually an error page or the sign-in page of a network, so nothing was stored. | Der Upstream hat statt der Datei mit einer Seite geantwortet, meist einer Fehlerseite oder der Anmeldeseite eines Netzes; es wurde nichts gespeichert. |
| `upstream_item_too_large`, `payload_too_large`, `npm_too_large`, without a bound (with one: [Q-CUR-27530](#q-cur-27530--a-failed-download-names-a-remedy-only-where-its-bound-says-who-raises-it)) | A limit of Quader's own refused what the upstream sent, so it was not stored. The technical details name the limit. | Eine eigene Grenze von Quader hat abgelehnt, was der Upstream gesendet hat; es wurde nicht gespeichert. Die technischen Details nennen die Grenze. |
| `download_timeout` | The download took longer than its time limit. What it stored stays, and the next attempt goes on from there. | Der Download hat länger gedauert, als seine Zeitgrenze erlaubt. Was er gespeichert hat, bleibt, und der nächste Versuch macht dort weiter. |
| `vulnerability_blocked` | A vulnerability finding blocks this version in this repository, so it was not fetched. | Ein Schwachstellenbefund sperrt diese Version in diesem Repository; sie wurde nicht geladen. |
| `vulnerability_data_missing` | The vulnerability data of this ecosystem is not complete and the repository blocks what it cannot check, so the version was not fetched. | Die Schwachstellendaten dieses Ökosystems sind nicht vollständig, und das Repository sperrt, was es nicht prüfen kann; die Version wurde nicht geladen. |
| `populate_not_permitted` | Whoever started the download may read the repository but not bring new content into its cache. | Wer den Download gestartet hat, darf das Repository lesen, aber keine neuen Inhalte in seinen Cache laden. |
| `not_cached_offline` | The repository is offline and the file is not in its cache, so Quader sent no request. | Das Repository ist offline und die Datei liegt nicht in seinem Cache; Quader hat keine Anfrage gesendet. |
| `upstream_pause` | The upstream asked Quader to wait before it asks again, so nothing was sent; the next attempt waits that long. | Der Upstream hat Quader gebeten, mit der nächsten Anfrage zu warten; es wurde nichts gesendet. Der nächste Versuch wartet so lange. |
| `server_busy` | This server had no memory free to read the file, so nothing was stored. Nothing is wrong with the upstream; the next attempt waits for room. | Dieser Server hatte keinen Speicher frei, um die Datei zu lesen; es wurde nichts gespeichert. Am Upstream liegt es nicht; der nächste Versuch wartet, bis Platz ist. |
| `spool_busy` | The space for downloads in progress is full; the next attempt waits for room. | Der Platz für laufende Downloads ist voll; der nächste Versuch wartet, bis wieder Platz frei ist. |
| `upstream_paced` | The repository's settings limit how many requests a minute it sends its upstream, and none was free; the next attempt waits for its turn. | Die Einstellungen des Repositorys begrenzen, wie viele Anfragen pro Minute es seinem Upstream schickt, und keine war frei; der nächste Versuch wartet, bis er an der Reihe ist. |
| `preempted` | A client's fetch took the repository's place for downloads ahead; the download goes on with its next attempt. | Der Abruf eines Clients hat den Platz des Repositorys für Downloads im Voraus übernommen; der Download geht mit seinem nächsten Versuch weiter. |
| `database_timeout` | The database answered too slowly. A later attempt may succeed. | Die Datenbank hat zu langsam geantwortet. Ein späterer Versuch kann gelingen. |
| `catalogue_not_offered` (a bulk) | The upstream of this repository lists no sub-sections, so a sub-section cannot be downloaded. Download its packages one by one. | Der Upstream dieses Repositorys listet keine Unterbereiche, daher kann kein Unterbereich heruntergeladen werden. Laden Sie seine Pakete einzeln herunter. |
| `catalogue_unavailable` (a bulk) | This server cannot read the upstream's lists for a bulk download. Start it again; if it fails again, an administrator finds the cause in the server's log. | Dieser Server kann die Listen des Upstreams für einen Sammeldownload nicht lesen. Starten Sie ihn erneut; scheitert er wieder, findet ein Administrator die Ursache im Protokoll des Servers. |
| `bulk_max_versions` | The bulk download queued as many versions as its limit allows and adds no more. | Der Sammeldownload hat so viele Versionen eingereiht, wie seine Grenze erlaubt, und reiht keine weiteren ein. |
| `bulk_max_bytes` | The announced sizes of the queued versions reach the bulk download's size limit; it adds no more. | Die angekündigten Größen der eingereihten Versionen erreichen die Größengrenze des Sammeldownloads; er reiht keine weiteren ein. |
| `bulk_stored_bytes` | The versions of the bulk download stored as much as its size limit allows; it adds no more. | Die Versionen des Sammeldownloads haben so viel gespeichert, wie seine Größengrenze erlaubt; er reiht keine weiteren ein. |
| `bulk_quota` | The project holds its storage quota; the bulk download adds no more. | Das Projekt hat seine Speicher-Quota erreicht; der Sammeldownload reiht keine weiteren ein. |
| `bulk_capacity` | The installation's storage reached its warning level; the bulk download adds no more. | Der Speicher der Installation hat seine Warnstufe erreicht; der Sammeldownload reiht keine weiteren ein. |
| `bulk_tags_unlisted` | Nobody has looked this model up yet, so the bulk download took only the tags the repository holds and latest. Look the model up to list its other tags. | Dieses Modell hat noch niemand nachgeschlagen, daher hat der Sammeldownload nur die Tags eingereiht, die das Repository hält, und latest. Schlagen Sie das Modell nach, um seine anderen Tags aufzulisten. |
| class `upstream_not_found` (`not_found`) | The upstream does not have this file. Check the package's name and version. | Der Upstream hat diese Datei nicht. Prüfen Sie Namen und Version des Pakets. |
| class `upstream_auth` (`upstream_auth_failed`) | The upstream refused the repository's credentials. A Maintainer or Owner checks them in the repository's settings. | Der Upstream hat die Zugangsdaten des Repositorys abgelehnt. Ein Maintainer oder Eigentümer prüft sie in den Einstellungen des Repositorys. |
| class `upstream_rate_limited` (`upstream_rate_limited`; with a Retry-After / without) | The upstream limits how often Quader may ask it and asked to wait {seconds} s; the next attempt waits that long. | Der Upstream begrenzt, wie oft Quader ihn fragen darf, und bat, {seconds} s zu warten; der nächste Versuch wartet so lange. |
|  | The upstream limits how often Quader may ask it; the next attempt waits. | Der Upstream begrenzt, wie oft Quader ihn fragen darf; der nächste Versuch wartet. |
| class `upstream_error` (`upstream_error`) | The upstream answered with an error of its own. A later attempt may succeed. | Der Upstream hat mit einem eigenen Fehler geantwortet. Ein späterer Versuch kann gelingen. |
| class `upstream_unexpected` | The upstream answered in a way Quader does not expect here, so nothing was stored. | Der Upstream hat anders geantwortet, als Quader es hier erwartet; es wurde nichts gespeichert. |
| class `network` (`upstream_unreachable`) | Quader could not reach the upstream. Check the upstream's address in the repository's settings; an administrator checks the network and the proxy. | Quader konnte den Upstream nicht erreichen. Prüfen Sie die Adresse des Upstreams in den Einstellungen des Repositorys; ein Administrator prüft das Netz und den Proxy. |
| `outbound_proxy_tls_failed` | The outbound proxy ended the secure connection, or its certificate is not trusted. An administrator checks the outbound proxy's settings. | Der ausgehende Proxy hat die sichere Verbindung beendet, oder seinem Zertifikat wird nicht vertraut. Ein Administrator prüft die Einstellungen des ausgehenden Proxys. |
| class `tls` (`tls_untrusted`; with the host / without) | This installation does not trust the certificate of {host}. An administrator adds the certificate authority that signed it. | Diese Installation vertraut dem Zertifikat von {host} nicht. Ein Administrator fügt die Zertifizierungsstelle hinzu, die es signiert hat. |
|  | This installation does not trust the upstream's certificate. An administrator adds the certificate authority that signed it. | Diese Installation vertraut dem Zertifikat des Upstreams nicht. Ein Administrator fügt die Zertifizierungsstelle hinzu, die es signiert hat. |
| class `egress_denied` (`egress_denied`; with the host / without) | This installation does not allow requests to {host}. An administrator decides which addresses Quader may reach. | Diese Installation erlaubt keine Anfragen an {host}. Ein Administrator legt fest, welche Adressen Quader erreichen darf. |
|  | This installation does not allow requests to the upstream's address. An administrator decides which addresses Quader may reach. | Diese Installation erlaubt keine Anfragen an die Adresse des Upstreams. Ein Administrator legt fest, welche Adressen Quader erreichen darf. |
| class `integrity` | The file failed its integrity check, so it was not stored. | Die Datei hat ihre Integritätsprüfung nicht bestanden; sie wurde nicht gespeichert. |
| class `content_refused` (`content_refused`) | Quader does not accept what the upstream sent for this file, so nothing was stored. Asking again changes nothing until the upstream publishes it differently; the technical details say what Quader refused. | Quader nimmt nicht an, was der Upstream für diese Datei gesendet hat; es wurde nichts gespeichert. Ein weiterer Versuch ändert nichts, solange der Upstream sie nicht anders veröffentlicht; die technischen Details sagen, was Quader abgelehnt hat. |
| class `gate_refused` | A check of this repository refused the file before it was fetched. | Eine Prüfung dieses Repositorys hat die Datei abgelehnt, bevor sie geladen wurde. |
| class `circuit_open` (`circuit_open`, `upstream_assumed_offline`) | The upstream failed several times in a row and counts as unavailable for a while; the next attempt waits for it. | Der Upstream ist mehrmals hintereinander gescheitert und gilt eine Weile als nicht verfügbar; der nächste Versuch wartet darauf. |
| bound `repository_document_bytes` | Quader refused a document of the upstream: its size in bytes is {value}, more than the {limit} the repository allows. A Maintainer or Owner can raise it through the API, as limits.maxMetadataBytes of the repository. | Quader hat ein Dokument des Upstreams abgelehnt: seine Größe in Bytes ist {value}, mehr als die {limit}, die das Repository erlaubt. Ein Maintainer oder Eigentümer kann die Grenze über die API anheben, als limits.maxMetadataBytes des Repositorys. |
| bound `installation_document_bytes` | Quader refused a document of the upstream: its size in bytes is {value}, more than the {limit} this installation allows. An operator can raise it as proxy.max_metadata_bytes; the repository's own limit cannot go above it. | Quader hat ein Dokument des Upstreams abgelehnt: seine Größe in Bytes ist {value}, mehr als die {limit}, die diese Installation erlaubt. Ein Betreiber kann die Grenze als proxy.max_metadata_bytes anheben; die eigene Grenze des Repositorys reicht nicht darüber hinaus. |
| class `bound` | The download reached a limit. What it stored stays. | Der Download hat eine Grenze erreicht. Was er gespeichert hat, bleibt. |
| class `storage` (`object_store_unavailable`) | The file could not be stored. A later attempt may succeed. | Die Datei konnte nicht gespeichert werden. Ein späterer Versuch kann gelingen. |
| class `internal` (`internal`) | The download failed inside Quader. A later attempt may succeed; if not, an administrator finds the cause in the server's log. | Der Download ist innerhalb von Quader gescheitert. Ein späterer Versuch kann gelingen; wenn nicht, findet ein Administrator die Ursache im Protokoll des Servers. |

A code of the engine that has no row here (`upstream_unreachable`, `tls_untrusted`, `egress_denied`, `not_found`, …) is said by its
class's row, which is precise enough for it. The step, the address, the status and the excerpt stay facts beside the sentence, in words
with their values. **Rationale:** a failure a person reads is in the screen's language and says what helps; the development agent would
revisit (b) if failures were ever read outside a screen that has the codes, such as a mail.

**Applied in the spec:** R-CUR-011 (the failure's `code`, `target` and `detail`), R-CUR-012 (the bulk's bound and a client's words),
R-CUR-018 (the opened row and bulk, the dash); the API's `RemoteDownloadFailure.target`. Code: `RefusedTarget` in
[client.go](../../internal/proxy/upstream/client.go), `Describe` in [failure.go](../../internal/proxy/failure.go), the bulk's codes in
[bulk.go](../../internal/remotecuration/queue/bulk.go), `failureSentence` in
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts), the tab in
[remote-downloads.html](../../web/src/app/features/repositories/downloads/remote-downloads.html).

### Q-CUR-170 · A rate-limited attempt hands its row back, and the upstream's limit holds the repository's queue

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner's report of 2026-11-25 (06:31, the bulk "Every version of guidedtraffic/s3-encryption-proxy", 315 versions, on a remote
of Docker Hub without a credential): "Ich glaube der Download ist fertig aber das UI für Downloads spiegelt das nicht." The tab was not
stale. From 05:30:51 Docker Hub answered every manifest request `429` without a `Retry-After`; R-REPO-054's window of each of the four
running rows waited 1, 2, 4 … up to 300 s and asked again, never longer than `mirror.LongWait` (300 s), so no run ended: each row read
"Running" for the job's 30 minutes and would then have ended `failed` with `download_timeout`, and the next four would have started into
the same limit. A limit the upstream named longer than 300 s ended the attempt, counted it, set the row's own `not_before`, and the same
settle started the next waiting row at once, which met the limit too: one refused request per waiting row in a burst, and a row that met
it five times ended `failed`. The limit is the address's, not the repository's: the same morning a CI job behind the same site address
was refused `429` by Docker Hub because the profile's queue had used the hour's pulls, so a queue that keeps asking into a limit takes it
from every neighbour of its address.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As built: the run waits inside itself | A row holds its job and a worker's place while the limit lasts | Nothing new | Four places held for hours; requests every few minutes per row; the rows end `download_timeout`; "Running" for what waits |
| (b) The row waits again with its own `not_before` and the attempt counted | R-CUR-011's retry, the upstream's time per row | Small | Every waiting row asks once into the limit when its turn comes; five limits end a row `failed`; the queue has no "since" or "until" to say |
| (c) The row waits again, the attempt not counted, and the repository's queue is held: no row starts until the limit's time, then one asks first, and the first answer without a limit ends it (chosen) | A limit is the upstream's state, not the artifact's | The places are free and the counts true; one request per probe instead of one per row; the screens can say since when and until when | A table more; the hold of the queue and a mirror pass's of the same upstream are two (H-1880) |

**Choice:** (c), in the shared engine (`internal/remotecuration/queue`), for every format: npmjs, nuget.org, a Debian mirror, Galaxy,
a generic host and an OCI registry answer R-REPO-054's rate limits alike, and the queue's run is the same for each, so no format has a
case of its own. A bulk's expansion asks nothing while the limit holds and holds it when it meets one. **Rationale:** the limit is shared by
everything behind the installation's address (the CI job of 2026-11-25), a refused request can count against it at some registries, and a
limit says nothing about the version, so neither the neighbours, the places nor the attempts should pay for it. Since 2026-11-28 a mirror
pass shares the hold (Q-CUR-173, revisited).

**Applied in the spec:** R-CUR-011 ("An upstream's rate limit", "Retries"), R-CUR-012 (`limit`), R-CUR-018. Code:
[limit.go](../../internal/remotecuration/queue/limit.go), `Finish`, `fill` and `limitAfter` in
[service.go](../../internal/remotecuration/queue/service.go), [dispatch.go](../../internal/remotecuration/queue/dispatch.go),
`bulkFailure` in [bulk.go](../../internal/remotecuration/queue/bulk.go).

### Q-CUR-171 · A run waits out a limit of at most 10 s; a longer one ends its attempt

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) R-REPO-054's 300 s, as a pass | The window's long wait | One bound | A wait without the upstream's time never passes 300 s (the back-off is capped there): the run never ends, as on 2026-11-25 |
| (b) None: every limit ends the attempt | The queue alone waits | Simplest | A burst limit of a second (a registry's per-second quota) costs a whole dispatch minute |
| (c) 10 s (`queue.RunLimitWait`, `mirror.Window.EndAfter`) (chosen) | Short waits inside the run, a longer one to the queue | A second's burst the upstream names is waited out | A limit without a time costs a dispatch minute |

**Choice:** (c), and a limit whose time the upstream does not name ends the run at its first answer (refined on 2026-11-28, H-1881): the
window's in-run back-off of 1, 2, 4 and 8 s sent five requests per probe, about sixty in the first six hours of a limit, from the
address every neighbour shares; the queue's back-off of Q-CUR-172 times the next probe instead, so a probe is one request.
**Rationale:** a run should hold a worker's place only for a wait shorter than the queue's own minute, and a guess at an unnamed limit
belongs to the queue, which spaces it out.

**Applied in the spec:** R-CUR-011. Code: `EndAfter` in [window.go](../../internal/mirror/window.go), `downloadUpstream` in
[background_download.go](../../internal/formathost/background_download.go).

### Q-CUR-172 · The limit's time is the upstream's, else the queue's back-off; then one row asks first

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Docker Hub counts the pulls of a caller without an account per address over a rolling window; on 2026-11-25 it reported the
development machine's address at 0 of 100 pulls per hour (`ratelimit-limit: 100;w=3600`), and its `429` named no time that Quader reads
(the waits in the log doubled from one second, R-REPO-054's back-off without a hint). A registry behind a CDN and S3 name one with
`Retry-After` or a reset header.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The upstream's time where it names one (at most 6 h, R-REPO-054's cap); else `min(30 s × 2^(k−1), 1 h)` ±20 % over the waits in a row, the queue's back-off of R-CUR-011; after it, one row runs until an answer without a limit (chosen) | The queue's own words for a wait | The upstream's time is kept; without one the requests thin out to one probe an hour, the length of Docker Hub's window; the slow start of R-REPO-054 at the queue's level | A probe may start up to an hour after the window freed |
| (b) The window's back-off, capped at 300 s | R-REPO-054 | One rule | About 72 probes in six hours |
| (c) The window's length for a quota header without a reset (the `w` of `RateLimit-Limit`, an hour on 2026-11-25) | The window's length | One probe per window | The window rolls: the first pulls are free long before; a guess from a parameter no standard fixes |

**Choice:** (a). An answer that comes while the limit holds (a row that was running when it began) keeps the count and the later time,
as R-REPO-054 counts only the answer that begins a wait (Q-REPO-160). The limit ends at the first attempt begun after its last answer that
the upstream answers without a limit. **Rationale:** the upstream's time is the only one that is known; the development agent would
revisit the cap of an hour if the owner wants the queue to resume sooner after a limit without a time.

**Applied in the spec:** R-CUR-011. Code: `nextLimit`, `endsLimit` and `limitPlaces` in [limit.go](../../internal/remotecuration/queue/limit.go).

### Q-CUR-173 · The limit is a row per repository of a table of its own, transient, and apart from the mirror's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote_download_limits`, one row per repository, transient (chosen) | The queue's state of an upstream | A primary-key read under the repository's lock; the drawer reads a handful of rows | A table more; the purge of a retired repository names it (migration 00120 replaces the function) |
| (b) The waiting rows' `not_before` | No table | Nothing new | No "since" or answer to say; an update of up to 10,000 rows per limit; a new row would start at once |
| (c) The mirror's `rate_limited_until` of `mirror_state` | One hold per upstream | The pass and the queue would share it | A repository without a mirror has no state row; the pass's state carries its counters and events; two writers of one row |

**Choice:** (a). Transient: a limit is a live state of an upstream, and the first row that meets it after a restore writes it anew.
**Rationale:** the smallest store that holds what the screens say; the development agent would revisit (c) with H-1880.

**Revisited 2026-11-28** (H-1880 closed): the table stays the one store, and the mirror shares it instead of (c): each wait of a pass
upserts the repository's row (`MirrorShareRateLimit`, a limit in force keeps its start, its count and the later end), and `MirrorDue`
starts no pass while the row's `until` lies ahead. A repository without a mirror is unchanged, and the pass's own counters stay in
`mirror_state`.

**Applied in the spec:** R-CUR-011; [database.md](../developer/database.md). Code: [00120_remote_download_limits.sql](../../internal/meta/postgres/migrations/00120_remote_download_limits.sql),
[tables_remote_curation.go](../../internal/meta/postgres/tables_remote_curation.go).

### Q-CUR-174 · A limit's failure keeps the upstream's answer and the headers of the limit, and no other

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the failure of a rate limit carried its class, its code and a `Retry-After` only; the address, the status, the body and the
headers of the answer were dropped, so the screen could not show the upstream's own words. Docker Hub documents `RateLimit-Limit`,
`RateLimit-Remaining` and `Docker-RateLimit-Source` on its answers, the last one the address the limit counts, which is the
installation's own address on the internet.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The address, status and excerpt as every failure's, and a member `headers` with a fixed list: `Retry-After`, `RateLimit`, `RateLimit-Policy`, `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset`, `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`, each at most 200 bytes (chosen) | The standard headers of a limit | The person sees what the upstream said; nothing that names an address | A registry's own header of its limit is not shown |
| (b) Every header whose name holds `ratelimit` | Wider | A registry's own header shows | Docker Hub's names the installation's address to every reader of the repository |
| (c) No headers | As before | Nothing new | The upstream's own figures (`0;w=3600`) are not seen |

**Choice:** (a). **Rationale:** the excerpt was then shown to every reader (since Q-CUR-268 only to `manage` and the starter); a fixed
list keeps an address out. The development
agent would add a header to the list when a registry's own header of its limit is shown to carry no address.

**Applied in the spec:** R-CUR-011 (the failure's `headers`); the API's `RemoteDownloadFailure.headers`. Code: `LimitHeaders` in
[ratelimit.go](../../internal/proxy/upstream/ratelimit.go), `limitAnswer` in [failure.go](../../internal/proxy/failure.go).

### Q-CUR-175 · The list answers the limit beside its counts, for every reader

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET downloads` answers `limit` beside `counts` (chosen) | One read for the tab | The tab reads one answer per refresh; the strip and a script see it too | A primary-key read more per list |
| (b) An operation `GET download-limit` of its own | Separate | Clean | A second request every 5 s per open tab |
| (c) Each waiting row names the limit | Per row | A row alone says it | 206 copies of one fact; a row that never ran has no answer to name |

**Choice:** (a), to every reader of the queue, as the rows' failures: the upstream's name, the times and its answer, no credential.
**Rationale:** the tab reads the list anyway; the development agent would revisit (b) if another view needs the limit without the rows.

**Applied in the spec:** R-CUR-012; the API's `RemoteDownloadPage.limit`, `RemoteDownloadLimit`. Code: `limitView` in
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go).

### Q-CUR-176 · The top bar's panel lists the queues a limit holds, from the limits' rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the panel of T-26 lists the downloads whose bodies are in flight (R-OPS-049); a queue a limit holds has none, so it said "No
download from an upstream is running" while 206 rows waited, which read as "done".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The list answers `waiting`: the repositories whose limit holds, with their waiting rows, the upstream's name, since and until (chosen) | A statement over `remote_download_limits` (a handful of rows) and an index count of each one's waiting rows | Cheap at every administrator's poll; says why | The waiting rows of a queue without a limit are not listed (they wait for a place, which Running shows) |
| (b) Every repository's waiting rows | All that waits | Complete | A count over the whole queue table at every poll of every administrator |
| (c) Nothing on the panel; the tab says it | As built | Nothing new | The owner's reading stands |

**Choice:** (a), at most 100 queues, the longest held first. **Rationale:** what the panel lacked is the reason nothing runs; the
development agent would revisit (b) if a queue that waits for a place is ever mistaken for one that is stuck.

**Applied in the spec:** [operations-and-observability.md](operations-and-observability.md) R-OPS-052 (`waiting`),
[api-and-ui.md](api-and-ui.md) R-UI-211. Code: `UpstreamDownloadLimited` in
[upstream_downloads.sql](../../internal/meta/postgres/queries/upstream_downloads.sql), [store_pg.go](../../internal/fills/store_pg.go),
[upstream_downloads_api.go](../../internal/api/v1/upstream_downloads_api.go).

### Q-CUR-180 · Docker Hub's and Quay's tags are listed in the tag order

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It answers the
owner's word of 2026-11-25 ("ich wünsche, dass unsere Software automatisch erkennt, dass 4.16.6 höher ist als 4.2.8, die Darstellung von
Versionen ist default von der neusten zur ältesten") for the tab Upstream and a bulk, and revises the catalogue's "Docker Hub and Quay as the
API answers them" of R-OCI-038.

Context: the catalogue of an OCI remote sorted the distribution tags list by the tag order, but Docker Hub's and Quay's APIs, which tell a
tag's time, size and digest, were passed in their own order, newest push first. A bulk takes the versions in the catalogue's order, so on the
owner's image `guidedtraffic/s3-encryption-proxy` the queue ran the 315 tags in push order, each version beside the commit tag pushed with
it, and the opened image, sorted by fetch time, showed the oldest versions first with commit tags between them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read Docker Hub's and Quay's tags whole up to five pages of 100 and sort them: versions by the tag order, the other tags newest first by the upstream's time; an image with more tags is listed from the distribution tags list in the tag order, without the API's facts (chosen) | `hubTags`, `quayTags` return what they read; `Package` sorts every source the same way | One order on every upstream, the one the package screens use; a bulk runs the newest first | Up to five requests per page of the tab instead of one, within the catalogue's per-replica cache and budget; above 500 tags the tab shows no size or time |
| (b) Keep the API's order on the tab, sort only a bulk's expansion | The tab as the operator answers | No extra requests for the tab | Two orders of one list; the owner asked for newest first by version everywhere |
| (c) Always the distribution tags list | One source | Simple | The sizes, times and digests the tab shows today are gone for every image |

**Choice:** (a). **Rationale:** the order is the format's, and five pages cover nearly every image (the owner's has 315 tags); the
development agent would revisit the bound if an image above it is common, where a page of the tags list costs one request per thousand
tags but tells nothing else. **Revisited** on 2026-12-19 ([formats/oci.md](formats/oci.md) Q-OCI-354, Q-OCI-355): Bitnami's and
Chainguard's images have more; Docker Hub's five pages now keep their facts beside the tags list's rest, Quay's API is read whole, and
what is read is kept, so a page of the tab costs no request. **Applied in the spec:** R-CUR-007, R-CUR-010, [formats/oci.md](formats/oci.md) R-OCI-038. Code: `Package`,
`newestTagFirst`, `hubTags`, `quayTags` in [catalogue.go](../../internal/formats/oci/catalogue.go). Tests:
`TestR_CUR_007_DockerHubsAndQuaysTagsComeInTheTagOrder` (unit, the canned answers), `TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem`
(area `ociremote`).

### Q-CUR-181 · A bulk's rows are listed in the order they run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the tab Downloads lists the rows newest first, by their creation time and then by their id descending. A bulk's rows share one
creation time (in the owner's installation all 315 rows of the bulk had one), so they were listed by id descending: the reverse of the order
the queue runs them (`RemoteDownloadDue`: origin, creation, id).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Newest first by creation, then by id ascending: rows queued together in the order they run (chosen) | `RemoteDownloadList`'s tie and keyset condition | The first rows of a bulk are the ones that run first; the ids are UUIDv7, written in the catalogue's order | Two bulks of one time interleave by id, as before |
| (b) By the bulk, then by id | A grouping | Bulks never interleave | The list's index order changes for one rare case |

**Choice:** (a). **Rationale:** the tie decides only rows written together, and those are a bulk's. **Applied in the spec:** R-CUR-012.
Code: `RemoteDownloadList` in [remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql). Test:
`TestR_CUR_010_ABulkOfADockerHubRemoteReadsTheTagsWhereTheCatalogueReadsThem` (area `ociremote`).

### Q-CUR-182 · The version filter of the catalogue finds a version by the name of its tag

Status: **Decided by the development agent** (2026-11-25), on the owner's finding at the tab Upstream; it stands until the
owner objects.

Context: the owner opened `@firebase/ai` on the tab Upstream of `upstream/npmjs` and found a run of muted names and versions above its
versions (`caching-fdc 2.3.0-caching-fdc.9f17eac6e · canary 2.10.0-canary.bfb9accdc · … · latest 3.1.0 · next 3.1.0-2026…`): "Was soll
das denn sein? Das ist ja überladen, außerdem habe ich keine Ahnung was das bedeutet und was ich damit anfangen soll." They are the
package's npm dist-tags. They now stand on the rows of the versions they name
([Q-UI-1190](api-and-ui.md#q-ui-1190--an-npm-tag-is-a-badge-on-the-row-of-the-version-it-names-with-a-tooltip-that-says-what-it-is)),
and a tag that names a version past the first 100 rows stands on no row a person sees until **Load more** reaches it. The filter was a
substring of the version alone, applied by Quader to the whole list (`PageVersions`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The server's filter matches the version or the name of a tag that points at it: npm pages its versions with `discover.PageTaggedVersions`, which takes the package's tags beside the versions; every other format keeps `PageVersions` (chosen) | A helper of the discovery package; the frozen contract (R-ARCH-025) keeps its types | Typing `next` finds the version `next` names on any page, as the package's page finds it (R-UI-110); no ADR, since no type of the contract changes | A second paging function beside the first |
| (b) The browser turns a typed tag's name into its version and filters by that | No server change | — | A part of a name (`lts`) finds nothing; two rules for one field |
| (c) Keep the tags in a list of their own above the versions, each a link that filters | A list per package | Every tag in view | The run the owner refused, larger |
| (d) The same as (a) with the tags as a field of `VersionFacts` | `VersionFacts.Tags` | Every format could set it | A field of the frozen contract's types, a change that needs an ADR of its own (`TestR_ARCH_025_…` refused it) for what only npm has |

**Choice:** (a). The field is named **Filter versions and npm tags** where the package has tags. **Applied in the spec:** R-CUR-007 (the
contract's `VersionsRequest`), R-CUR-009, R-CUR-018; [api/openapi.yaml](../../api/openapi.yaml) (`filter` of
`getUpstreamPackage`). Code: `PageTaggedVersions` of
[page.go](../../internal/mirror/discover/page.go), `Package` of [npm/catalogue.go](../../internal/formats/npm/catalogue.go). Tests:
`TestR_CUR_009_TheVersionFilterFindsAVersionByTheNameOfItsTag` (`internal/mirror/discover`), `R-CUR-018 R-CUR-009 an npm tag stands as a
badge on the row of the version it names…` ([remote-upstream.spec.ts](../../web/src/app/features/repositories/upstream/remote-upstream.spec.ts)).

### Q-CUR-190 · A package's bulk takes a range of versions by two bounds in the format's own order

Status: **Decided by the development agent** (2026-11-25, working paper W-28, package 3) — selected from the options below; it stands until the
owner objects. It answers the owner's words "Es muss möglich sein, nur einfach alle versionen herunterzuladen, sondern alle
Versionen ab einer bestimmten Version" and "ggf. AB einer bestimmten Version, oder bis zu einer bestimmten Version".

Context: a bulk of a package took the newest `maxVersions`, without and with pre-releases; nothing bounded it by version. Every format
already orders its versions by its view adapter (`Compare`, the sort key of `internal/formats/versionkey`), and the catalogue lists a
package's versions in that order, newest first (Q-CUR-180 for OCI).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `fromVersion` (always included), `toVersion` with `toInclusive` (default true), each optional, compared by the format's view adapter through `queue.Order`; only for the level `package` (chosen) | Two strings and a flag; one comparison for every format | The owner's two words ("ab", "bis"); no syntax to learn; npm, NuGet, OCI, Debian and Ansible Galaxy alike, and every later format with a view adapter | No union of ranges, no "every 5.x" in one word |
| (b) The format's own range syntax (`^5.0.0`, `[5.0,6.0)`) through the exposure adapter's `ValidateRange` and `InRange` | A text field per format | An npm user knows `^` | Five syntaxes, Debian and OCI have none, a person must learn the format's; the owner asked for "from" and "up to" |
| (c) A range for a section's bulk too | Every package of a level bounded alike | One more use | A version means another thing in every package of a level; the preview of a section counts no versions to show what it takes |

**Choice:** (a). A bound of a `version` or `section` download answers `422 validation_failed` at its pointer. **Rationale:** the order every
list of the format shows is the order the person reads the versions in, so "from 5.0.0" means what the list shows above 5.0.0. The
development agent would revisit (c) if a level of many packages that share their versions (a Debian suite's source package) asks for it.
**Applied in the spec:** R-CUR-010 (the members, the order), R-CUR-012 (the bulk's bounds), [api/openapi.yaml](../../api/openapi.yaml)
(`RemoteDownloadRequest`, `RemoteDownloadBounds`). Code: [range.go](../../internal/remotecuration/queue/range.go) (`Range`, `Order`;
the domain compares only, since it imports no format), `rangeOrder` in
[background_download.go](../../internal/formathost/background_download.go) and `versionOrder`, `downloadRange` and `rangeSyntax` in
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go) (the registered format's view adapter and canon, read by the
edge; no function of the frozen format contract is added).

### Q-CUR-191 · The range is applied first, then the pre-releases, then the newest maxVersions, then maxBytes

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: the planner of a worker applied the pre-releases and `maxVersions` while it paged the catalogue, the expansion `maxBytes`; the
preview counted one page of `maxVersions`. The range's versions may lie past the newest `maxVersions` (the oldest of a long list). R-CUR-010
named a bound `newest (all)` that the API never had as a member: it is `maxVersions` of a package, the newest so many.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `queue.Picker` takes the versions in the catalogue's order: outside the range, out; a pre-release without `includePrereleases`, out; at `maxVersions`, full; the planner and the preview use it alike; a preview that leaves versions out reads on, at least 1,000 versions a page and at most ten pages (chosen) | `Planner.Versions` takes a `Selection`; the preview pages | "The newest 3 from 5.0.0" is what it says; the preview counts what the bulk takes | A preview of a range in an old part of a long list costs more catalogue calls (cached per replica, charged to the person's catalogue budget) |
| (b) `maxVersions` first, then the range | No change of the paging | Cheap | "From 1.0.0, at most 10" takes nothing when the newest ten are above 1.0.0's range end, which surprises |
| (c) The queue filters the planner's whole list | The planner lists everything | One place | A package of thousands of versions is read whole at every step of the expansion |

**Choice:** (a). **Rationale:** the bounds narrow in the order a person reads them; a page reads a document the catalogue holds whole
(Q-CUR-64). The development agent would revisit the ten pages if a package past 10,000 versions shows a range's count as "more versions".
**Applied in the spec:** R-CUR-010 (the composition, the bound `newest` folded into `maxVersions`). Code: `Selection` and `Picker` in
[range.go](../../internal/remotecuration/queue/range.go), `MirrorHost.Versions` in
[background_download.go](../../internal/formathost/background_download.go), `previewPackage` in
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go). Test: `TestR_CUR_010_ABulkTakesARangeOfVersionsInTheFormatsOrder`.

### Q-CUR-192 · A bound is a version the format ranks; a string that is no version lies outside every range

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: a bound need not be listed by the upstream (a person types "from 5.0" before 5.0.0 exists, or below a major that is not out),
but it must have a place in the order. OCI's canon (R-CUR-006) accepts every tag, `latest` and `main` among them, which the tag order
does not rank (the sort key's class `NotVersion`, Q-OCI-269); NuGet's canon folds `1.0` into `1.0.0`, which its `Compare` alone keeps
apart.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A bound is canonical by the format's canon and ranked by its sort key's class; otherwise `422 invalid_version` at its pointer; an empty range `422 validation_failed` at `/toVersion` (field code `out_of_range`); a string the format does not rank is outside every range that bounds something, and the preview's `notVersions` counts what it left out (chosen) | `Order.Rank`, `Range.Contains`, `Range.Empty` | NuGet's `1.0` and `1.0.0` meet; a tag is never "above 5.0.0" by chance of its bytes; the person learns why `latest` is missing | `latest` cannot be part of a ranged bulk (it is part of every bulk without a range) |
| (b) Order a tag by its bytes beside the versions | `Compare` as it is | Nothing refused | `main` would lie above `5.0.0` by its letters |
| (c) A bound must be a version the upstream lists | A lookup per bound | No surprise on a typo | "From 5.0" before 5.0.0 exists is refused; one catalogue call more per preview |

**Choice:** (a). The empty range answers `validation_failed` rather than `invalid_version`, so the error notice's headline says that an
entry is invalid, not that a valid version is no version. **Rationale:** the sort key's class is the one place a format says what it
ranks (R-API-029). **Applied in the spec:** R-CUR-010; [api/openapi.yaml](../../api/openapi.yaml) (`notVersions`). Code: `Rank`,
`Contains`, `Empty` and `Picker.NotVersions` in [range.go](../../internal/remotecuration/queue/range.go), `downloadRange`.

### Q-CUR-193 · The bulk keeps its range, and the tab Downloads says it in the bulk's line

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: a bulk is expanded step by step by the dispatch (R-CUR-010), so the range must outlive the `POST`; the tab Downloads lists a
person's bulks and starts a failed one again (Q-CUR-168).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Three columns of `remote_download_bulks` (`from_version`, `to_version` NULL for no bound, `to_inclusive` true by default), migration 00129; the bulk's `bounds` answer them; the bulk's line in the list and its own line say "From 5.0.0 up to 5.4.7", "From 5.0.0, below 6.0.0", "Up to 5.4.7", "Below 6.0.0" or "From 5.0.0"; **Start again** sends the range again (chosen) | A migration, a member of the bounds | The person sees what a bulk was asked for; a script reads it; a failed bulk starts with the same versions | Three columns most bulks leave empty |
| (b) The range inside the bulk's cursor | No migration | — | The cursor is the expansion's position and is cleared at its end; the tab could not say it |

**Choice:** (a). **Rationale:** what a bulk was asked for is a fact of the bulk, as its other bounds are. **Applied in the spec:**
R-CUR-010, R-CUR-011 (the table), R-CUR-012 (`bounds`), R-CUR-018; [database.md](../developer/database.md). Code:
[00129_remote_download_bulk_range.sql](../../internal/meta/postgres/migrations/00129_remote_download_bulk_range.sql), `Bulk.Range` in
[queue.go](../../internal/remotecuration/queue/queue.go), `versionRangeText` in
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts), `bulkRequest` in
[remote-downloads.ts](../../web/src/app/features/repositories/downloads/remote-downloads.ts).

### Q-CUR-194 · The preview offers the opened package's versions for the two bounds and takes any version typed

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: the dialog **Download every version…** is opened from the head of an opened package (`upstream-package.ts`), which lists the
newest 100 versions; another package of work rebuilds that head, so the dialog is opened as before, with the package's name alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The dialog reads the first page of the package's versions itself (`GET …/upstream/package`, the call and the page the opened package made, answered from the catalogue's cache) and offers them in a `datalist` under both fields; any version may be typed; **Up to version** has a select **included** / **below it**, as wide as its words; both fields as wide as a version (`field-w-bytes`, 13 rem); empty with the hint "The oldest" / "The newest", since an empty field has no value; a field change asks the preview again, as a lowered bound does (chosen) | No change of the package's head | The suggestions are the versions the person just saw; a typed version needs no list | One catalogue call more when the cache has expired |
| (b) The head passes its loaded versions to the dialog | No call | Exactly what is on the screen, with **Load more**'s pages | A change of the head, which another package rebuilds |
| (c) A select of the listed versions | A choice only | No typo | A version past the first page or not yet published cannot be named; the owner's "ab einer bestimmten Version" is any version |

**Choice:** (a). The select stands beside the field and moves under it where the line is too narrow; it is no form select of a column and
keeps the width of its two words instead of `field-w-name`. **Rationale:** the dialog stands on its own and the call it makes is the
one the opened package made. The development agent would revisit (b) once the head's rebuild has landed. **Applied in the spec:**
R-CUR-018 (the preview). Code: `DownloadPreviewDialog` and `rangeErrorText` in
[download-preview-dialog.ts](../../web/src/app/features/repositories/upstream/download-preview-dialog.ts). Tests: `R-CUR-010 the preview
takes a range of versions…` ([remote-upstream.spec.ts](../../web/src/app/features/repositories/upstream/remote-upstream.spec.ts)), the
state `download-preview-range-refused` ([repositories.states.spec.ts](../../web/src/app/features/repositories/repositories.states.spec.ts)).

### Q-CUR-240 · A sync is a stored bulk the dispatch starts again

Status: **Decided by the owner on 2026-11-25** (working paper W-28, d3 = a).

Context: the owner asked for a regular, automatic sync of a package, from a version or up to one. The download queue already expands a
bulk with a range (R-CUR-010, Q-CUR-190) and runs its rows; the mirror (R-CUR-017) keeps a whole scope current with a pass engine of its
own, in the mode `mirror` only, configured by `repositories:write-config`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A sync is the stored definition of a bulk, which the task `remote-downloads-dispatch` starts again as a bulk of the origin `sync` (chosen) | A table of syncs and a step of the dispatch | One engine: the bulk's range, bounds, rate limit, retries and tab; works for a pull-through remote | A run re-reads the package's versions every interval |
| (b) The mirror engine with entries per package | Bounds per `remote.mirror.include` entry | The mirror's discovery | Needs the mode `mirror`, `repositories:write-config`, and the tab Downloads shows nothing of it |
| (c) The mirror as it is | Nothing built | — | No sync of one package with a range |

**Choice:** (a), the owner's. **Applied in the spec:** R-CUR-027, R-CUR-011 (`origin`, `sync_id`), R-CUR-012, R-CUR-018. Code:
[sync.go](../../internal/remotecuration/queue/sync.go) (`CreateSync`, `RunSync`, `startSyncs`), [dispatch.go](../../internal/remotecuration/queue/dispatch.go),
[00130_remote_download_syncs.sql](../../internal/meta/postgres/migrations/00130_remote_download_syncs.sql).

### Q-CUR-241 · The holders of manage set up syncs, at most 100 per repository

Status: **Decided by the owner on 2026-11-25** (working paper W-28, d4 = a).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The holders of `manage` and `admin`, as they start a bulk, bounded by `proxy.downloads.max_syncs_per_repository` (100) and the repository's interval (chosen) | `mayKeepInSync`; the bound in the set-up's transaction | A Maintainer who downloads a package once can keep it current | 100 syncs of a repository each read their package every interval |
| (b) Only `repositories:write-config` | Configuration | The installation decides what repeats | A Maintainer asks an administrator for every package |

**Choice:** (a), the owner's. **Applied in the spec:** R-CUR-005, R-CUR-020, R-CUR-027. Code: `mayKeepInSync` in
[download_syncs_api.go](../../internal/api/v1/download_syncs_api.go), `CreateSync` (`TooManySyncsError`).

### Q-CUR-242 · One interval per repository; a run starts at its time or once its previous run ended

Status: **Decided by the development agent** in working paper W-28; the owner did not object to it on 2026-11-25 (one interval per
repository). The default of an hour and what an overlap does are the development agent's (2026-11-25).

Context: a run of a large section can outlast the interval; a slow upstream or its limit holds rows for hours. The mirror's interval
defaults to an hour, and the paper's sketch shown to the owner said "every hour".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote.syncs.intervalSeconds` of the repository, 3,600 by default, 300 to 2,592,000; a look that finds the previous run's rows active looks again at the next dispatch, so the run starts at its time or once the previous ended, whichever is later (chosen) | One field per repository | Two runs of a sync never overlap; a slow upstream loses no run, it starts late | A sync cannot have an interval of its own |
| (b) Skip the run while the previous one runs | — | Simple | A slow upstream skips runs and falls behind for a whole interval |
| (c) An interval per sync | A member of the sync | Flexible | A field the plain path does not need (R-UI-067); 100 schedules per repository |

**Choice:** (a). **Rationale:** an hour is what the owner was shown and what the mirror does; an overlap waits one dispatch at a time.
A changed interval applies from the next look, which keeps the stored `next_run_at` honest. The development agent would revisit (c) if
one repository needs a package hourly and another daily. **Applied in the spec:** R-CUR-020, R-CUR-027, R-REPO-024. Code:
`SyncSettings` in [remote.go](../../internal/repository/remote.go), `syncCheck` and `overlapAgain` in
[sync.go](../../internal/remotecuration/queue/sync.go).

### Q-CUR-243 · A sync stores only what the rules deliver

Status: **Decided by the development agent** in working paper W-28; the owner did not object to it on 2026-11-25. It revises Q-CUR-147 for
the origin `sync`.

Context: a row of the queue stores whatever the rules say, for examination (R-CUR-014, Q-CUR-147). A sync repeats without a person
looking at it; storing what is not delivered every interval would fill the cache with examination nobody asked for.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The expansion leaves out the versions the rules refuse and counts them; the row's fill asks the rules for the origin `sync` (chosen) | `Options.Decider` in the queue; `fillPath` asks the rules for a sync's row | A rule changed between the expansion and the fill holds; nothing is stored for examination unasked | Two decisions per version |
| (b) Only the expansion filters | — | One decision | A block written after the expansion is fetched anyway |

**Choice:** (a). The preview's `sync.delivered` says when the package is not delivered at all, and the dialog says so instead of setting
up a sync that stores nothing. **Applied in the spec:** R-CUR-014 stays; R-CUR-027. Code: `filterOf` in
[sync.go](../../internal/remotecuration/queue/sync.go), `expand` in [bulk.go](../../internal/remotecuration/queue/bulk.go), `fillPath` and
`admitted` in [mirror_host.go](../../internal/formathost/mirror_host.go).

### Q-CUR-244 · A sync's run leaves out what is stored as a version row; an OCI tag is queued again

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: a repeated bulk re-plans every version: each row's run reads the package document again (one conditional request per version
and run for npm, NuGet, Ansible Galaxy). A version row's content does not change once stored; an OCI tag is a cache entry that can move.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository's live `package_versions` of the package mark what is fixed; the run leaves those out, compared in the format's canonical form, and queues the rest (chosen) | One statement per package and step (`RemoteDownloadFixedVersions`) and the composition root's canon | No contract change; OCI's tags are no version rows, so they are queued and revalidated; a run without news costs one document read | A version stored and then trashed is fetched again |
| (b) A catalog fact `MovableVersions` per format | A format declares which versions move | Explicit | A contract change for one bit the data already says |
| (c) Queue everything | — | Simple | One conditional request per version and run |

**Choice:** (a). **Rationale:** the stored rows already say what is fixed. Measured by the counting stubs (2026-11-25): an npm run
without news asks one package document, an OCI run of an unchanged tag the tags list and one `HEAD`. **Applied in the spec:** R-CUR-027.
Code: `SyncRepositories.Fixed` (`syncRepositories` in [wire_remote_downloads.go](../../internal/app/wire_remote_downloads.go)),
`RemoteDownloadFixedVersions` in [remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql).

### Q-CUR-245 · A moved tag is fetched again; the earlier image stays

Status: **Decided by the development agent** in working paper W-28; the owner did not object to "a sync removes nothing" on 2026-11-25.

Context: a tag's row revalidates the tag with a `HEAD` and compares its digest (`oci/remote_revalidate.go`); a moved tag names a manifest
the cache does not hold.

**Choice:** the row's run fetches the new image and its layers, and the tag's entry names it; the earlier manifest and its layers stay,
since a sync removes nothing. The space they take is the retention's (R-STOR-045). **Applied in the spec:** R-CUR-027.
Test: `TestR_CUR_027_ASyncFetchesATagThatMovedAgain`.

### Q-CUR-246 · A repository's syncs stop at a byte bound of their own

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

Context: no repository-wide byte bound applied to queue work when this was decided (the quotas of R-STOR-029 came with #68: since then a
sync also stops at its project's quota and at the capacity guard's warning level, [storage.md](storage.md) Q-STOR-603);
`remote.mirror.maxBytes` is the mirror's, frozen for an Owner (Q-REPO-142).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote.syncs.maxBytes`, none by default, against the repository's folded counter (R-STOR-003) at each look (chosen) | One member and one read | A repository that keeps many packages current can be bounded | The counter lags a fold; a run started under the bound may cross it by its own `maxBytes` |
| (b) None until the quotas | — | Nothing new | Nothing bounds a hundred syncs |
| (c) Reuse `remote.mirror.maxBytes` | — | One field | The mirror's field, in effect in the mode `mirror` only |

**Choice:** (a). **Applied in the spec:** R-CUR-020, R-CUR-027. Code: `syncCheck` (`StoredBytes`) in
[sync.go](../../internal/remotecuration/queue/sync.go), `RemoteDownloadSyncUsage`.

### Q-CUR-247 · A sync's bulks and rows carry the origin sync, ranked with a bulk's

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The origin `sync` for the bulk and its rows, run after a person's and a request's rows as a bulk's are (chosen) | CHECKs of 00130, `originRank` | The fill tells a sync's row from a person's bulk (Q-CUR-243); the tab and the top bar say **Sync** | One more origin in every list of origins |
| (b) Keep `bulk` | — | No new origin | The fill cannot tell that it must ask the rules |

**Choice:** (a). **Applied in the spec:** R-CUR-011, R-CUR-012, R-CUR-018, R-OPS-049, R-UI-211. Code: `OriginSync` in
[contracts.go](../../internal/remotecuration/contracts.go), `originRank` and `RowOrigin` in [queue.go](../../internal/remotecuration/queue/queue.go).

### Q-CUR-248 · One sync per subject

Status: **Decided by the development agent** (2026-11-25) — it stands until the owner objects. Its first half, that a sync is not edited,
was replaced by the owner on 2026-12-20 ([Q-CUR-303](#q-cur-303--a-sync-is-edited-in-the-dialog-that-set-it-up)).

**Choice:** one sync per level and subject (`remote_download_syncs_subject`); a second answers `409 already_synced` with the first, and
the preview says so before.

### Q-CUR-249 · Syncs are data; a retired repository keeps them and they do not run

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Export class `data`; the purge of a retired well-known repository keeps them with its row, as it keeps the rules (Q-CUR-111); a retired repository's sync looks `disabled` (chosen) | `tables.Data`; the conventions' list of kept tables | A person's decision survives a restore and a retirement | A retired repository's syncs stay listed |
| (b) Purge them | — | Nothing stays | A decision is lost with the content |

**Choice:** (a). A restore keeps the syncs of the restore point; the next dispatch starts the ones whose time came. **Applied in the
spec:** R-CUR-021. Code: [tables_remote_curation.go](../../internal/meta/postgres/tables_remote_curation.go).

### Q-CUR-250 · The tab Downloads lists the syncs over the bulks; the bulk dialog offers Once and Keep in sync

Status: **Decided by the development agent** (2026-11-25) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The preview of a bulk offers **Once** and **Keep in sync**; the tab Downloads shows **Kept in sync** above **Bulk downloads** once the repository has a sync, with a row menu; the interval, the pause and the bound are a closed section of the settings (chosen) | One dialog, one section, one settings section | The person decides after seeing what it would fetch; the plain path is unchanged (R-UI-067) | A sync is set up only from a package's or a section's preview |
| (b) A page of its own for syncs | — | Room | A second place for the same act |

**Choice:** (a). The sentence of the interval is a unit per unit of time ("every hour", "every 6 hours", "every day", in days or
minutes), so no word is put into another language's sentence (Q-UI-1219). The section is a component of its own
(`DownloadSyncs`) with its own live read, which the tab's **Pause automatic refresh** pauses as well. **Applied in the spec:** R-CUR-018,
R-CUR-027. Code: [download-preview-dialog.ts](../../web/src/app/features/repositories/upstream/download-preview-dialog.ts),
[download-syncs.ts](../../web/src/app/features/repositories/downloads/download-syncs.ts),
[repository-syncs.ts](../../web/src/app/features/repositories/repository-syncs.ts), `syncIntervalSentence` in
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts).

### Q-CUR-260 · The README is a call of its own; the facts ride on the lookup

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The facts of the newest version on the lookup's answer, the README a call of its own after the wiki check (chosen) | `PackageInfo.About`; `GET …/upstream/readme` | The facts are every reader's and cost no request; the README is the wiki's, may cost one, and its failure, its limit or a host the repository does not reach is said apart from the versions | Two calls for an opened package |
| (b) The README on the lookup's answer | one call | One call | Every page of versions and every keystroke of the version filter would read the README again (the lookup is cached per page and filter); its failure would fail the versions; the wiki check would decide a member of an artifacts answer |
| (c) Both in a call of their own | — | — | The facts, which cost nothing, would wait for the README |

**Choice:** (a). The plan put both on `PackageInfo` (`Readme`, `ReadmeFormat`); the code showed that the lookup is cached per page and
filter, which would repeat the README's request, so it is a call of its own. **Applied in the spec:** R-CUR-028. Code:
[about.go](../../internal/mirror/discover/about.go), `Engine.Readme` in
[catalogue.go](../../internal/remotecuration/catalogue/catalogue.go),
[upstream_readme_api.go](../../internal/api/v1/upstream_readme_api.go).

### Q-CUR-261 · The README is of the version the facts name

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The screen asks the README of `about.version`: npm's `latest`, NuGet's newest registration leaf, the Galaxy's highest version (chosen) | the version is a parameter | One request: NuGet's and the Galaxy's addresses need the version, which the lookup knows; the README and the facts are of one version | A README of an older version is not offered on the tab |
| (b) The format finds the newest itself | — | No parameter | A second request (the Galaxy's collection document, NuGet's index) |

**Choice:** (a); without a version the format finds its newest (one more request). **Applied in the spec:** R-CUR-028.

**Revisited 2026-11-28:** NuGet's and the Galaxy's tab switches back through the READMEs of the versions its list shows: the README's
heading names its version on a button whose menu lists them, the newest marked **Latest**, as a stored version's switch (R-UI-218); a
pick asks that version's README (one catalogue request, charged to the budget). npm has no switch: its registry keeps the latest's only.

### Q-CUR-262 · Debian shows the short description the parse keeps, and no more

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The short description of the newest version's rows, which `deb_remote_entries.description` holds; the tab says that the long description, the homepage and the relations come with a stored version (chosen) | one column more in the catalogue's query | No request, no migration, nothing stored | The plan's "long description of the index paragraph" is not shown |
| (b) Keep the long description, `Homepage` and the relations at the parse (inline ones of `Packages`, and `Translation-en` into `deb_remote_descriptions`) | a migration and the parse of `Translation-en` (Q-CUR-62) | Shown before a version is stored | A change of what a remote stores, larger than the README: the Debian package's (G8) or the parse's own work |
| (c) Read the index file again for the paragraph | — | — | Megabytes per opened package, or a request where the remote stored the index by its hash |

**Choice:** (a). The plan said "no request: the index is read"; the code reads the index and keeps of each paragraph only the name,
version, architecture, path, digest, size, `Provides`, the short description and `Description-md5`; `deb_remote_descriptions` exists and
is not written (Q-CUR-62). **Applied in the spec:** R-CUR-028, R-DEB-036. Gap: H-2200.

### Q-CUR-263 · An image shows no README, and nothing is fetched for one

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing beyond today's; one line says that an image carries no README and that its description, licence and links come with a stored version (chosen) | — | The catalogue reads tag lists and the operators' APIs, no manifest | — |
| (b) Read a tag's manifest for its annotations | a request per opened image | The description and the links before a version is stored | A pull the registry counts (Docker Hub's limit) for every opened image, and an index's annotations are not its images' |

**Choice:** (a), as the task says: nothing fetched for it beyond what the catalogue reads, and it reads no manifest. A Helm chart's
README lives in its layer and is not fetched. **Applied in the spec:** R-CUR-028, R-OCI-038.

### Q-CUR-264 · npm's README is handed over by the lookup

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The lookup, which reads the full package document, sets `PackageInfo.Readme`; the engine keeps it in its cache under the README call's key and drops it from the package (chosen) | — | No second read of a document of up to megabytes | The README of a lookup served from the cache after the README's entry was evicted costs one read |
| (b) The README call reads the document again | — | Simple | A second request for every opened npm package |

**Choice:** (a). **Applied in the spec:** R-CUR-028, R-CUR-008.

### Q-CUR-265 · A README on a host the repository does not reach is an answer, not a failure

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The lent upstream refuses the address before anything is sent (`foreign_host_denied`, `insecure_redirect`, `egress_denied`); the format answers `Unreachable` with the host (`formats.UnreachedHost`), and the screen says where the README is (chosen) | — | The reader learns why there is none and what an administrator would add (an `extraHosts` entry) | — |
| (b) The refusal as an error | — | — | A notice that reads as a fault for an upstream that is configured as intended |

**Choice:** (a). The check is the one of every catalogue request and of a fill's redirects and `remote_url_map`: the upstream's host, an
`extraHosts` entry, a declared catalogue host, never from https to cleartext, the egress rules at connect time. A refused address costs
one unit of the catalogue's budget, as every refused catalogue request does (H-2202). **Applied in the spec:** R-CUR-028.

### Q-CUR-266 · The wiki check of the README is the handler's

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The handler asks the wiki for the package in the question form before the engine sends anything; refused: `404`, and the package answer's `readme: false` (chosen) | — | No upstream request for a reader who may not read it; no audit event of a refused question | The operation carries no `x-quader-part`, which marks the public GETs (Q-API-260) |
| (b) `x-quader-part: wiki` | — | Declarative | The extension is refused on an operation that is not public, and the catalogue's operations are for signed-in readers (Q-CUR-14) |

**Choice:** (a). **Applied in the spec:** R-CUR-028.

### Q-CUR-267 · A package the rules block still shows its documentation

Status: **Decided by the development agent** (2026-11-26, W-30 G2) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The facts and the README of a package show whatever its delivery (chosen) | — | The person who allows or blocks it reads what it is first; a request for it is asked with knowledge | — |
| (b) Hide the README of a blocked package | — | — | The decider loses what the decision needs; the README is no artifact a client gets |

**Choice:** (a): delivery rules decide what is delivered, not what is read about. The wiki check still holds. **Applied in the spec:**
R-CUR-028.

### Q-CUR-268 · What an upstream wrote into a failure is shown to who manages the repository or started the row

Status: **Decided by the owner on 2026-12-02** (D8), his answer "b", the development agent's favourite.

Context: a failure keeps the first 512 bytes of the upstream's error answer, the headers of a limit and an address the upstream named
(R-CUR-011), and the tab **Downloads** showed them to every reader of the repository. A private registry's error page can name internal
hosts, accounts or tokens. Known secret shapes are scrubbed before the excerpt is kept (`observability.Scrub` in `cleanExcerpt`); an
internal host name or an account is no pattern.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every reader sees what the upstream wrote | As before | A reader who reports a failure can quote it | Live for every remote whose upstream's error pages carry internal details |
| (b) The excerpt, the limit's headers and the target only for a holder of `manage` and the row's starter; every reader keeps what Quader knows (chosen) | The line `startedBy` already draws (R-CUR-012) | Who retries and fixes sees everything; a reader sees why | A reader has less to quote; the code, the status and the time remain |
| (c) Keep no excerpt at all | Drop the member | Nothing to leak | Who fixes the remote loses the upstream's own words |

**Choice:** (b), the owner's. The API sets the excerpt, the headers and the target to `null` for another reader and says
`upstreamWithheld`; a limit has no starter, so only `manage` reads its answer; Quader's sentence (`detail`) does not repeat a refused
address. **Applied in the spec:** R-CUR-011, R-CUR-012, R-CUR-018. Code: `failureView` and `upstreamReader` in
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `refusedSentence` in
[failure.go](../../internal/proxy/failure.go).

**Revisited by the owner on 2026-12-21** ([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)):
the line of the upstream's words stands; the address Quader asked, which this choice left with every reader, follows the configuration's
consumer view.

### Q-CUR-269 · Debian's long descriptions come from Translation-en and from a Packages record's own lines, under apt's Description-md5

Status: **Decided by the development agent** while building the rest of T-24; it stands until the owner objects.

Context: R-DEB-036 searched the long descriptions of `i18n/Translation-en`; the task of T-24 named the continuation lines of a `Packages`
record's `Description`. Both places exist: Debian's and Ubuntu's archives write the short description and a `Description-md5` into
`Packages` and the long description into `Translation-en` only (trixie's `main/binary-amd64/Packages`: 68,829 records, none with an
inline long description); most third-party archives (download.docker.com, the stub of the tests) write it inline and have no translation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both, in one table: `Translation-en` is parsed as an index of its own into `deb_remote_descriptions`; a `Packages` record's inline long description is kept there too, under the `Description-md5` apt computes over the field as written; the search joins by `(repo_id, dir, md5)` (chosen) | One join whichever place the archive uses | Every archive's long descriptions are found; no migration (the table is 00114's) | Two writers of one table |
| (b) `Translation-en` only | As R-DEB-036 was written | One writer | A third-party archive's long descriptions are never found |
| (c) Inline lines only | As the task was written | No new index | Debian's and Ubuntu's are never found |

**Choice:** (a). apt's md5 (the field's value with `\n ` before each continuation line and a final newline) was checked against
2,000 paragraphs of trixie's `Translation-en`: all equal. A record that names a `Description-md5` keeps it.

**Bounds.** One description is cut at 8 KiB (the column's check; trixie has 15 of 69,287 above, the longest 94 KB); one index keeps at
most 64 MiB of them: beyond, the rest is not kept, the parse logs a warning, and the rows of the index are parsed as before. Repeated
descriptions (one per binary of a source) are kept once. Only the English translation is read.

**When a translation is read.** Where a client fetched it (its plain path, or a by-hash file of `<component>/i18n/`, as `Packages` is),
where the scope of a name question enqueues the parse of its components, at a release that changes it, and by **Read the index**
(Q-CUR-270). A release that names another hash for a parsed translation parses it again, as it does a `Packages` index (Q-DEB-36).

**Measured** on 2026-12-10 (a temporary integration test against the local stack, PostgreSQL in Docker on a laptop; not committed):
trixie's `main` for `amd64` and `all` with its `Translation-en`, 20.7 MB compressed (9.68 + 4.53 + 6.49 MB), read by **Read the index**
in 17.1 s.

| | Rows | Text | On disk with indexes |
|---|---|---|---|
| `deb_remote_entries` | 102,524 | | 83 MB |
| `deb_remote_descriptions` | 65,912 (of 69,287 paragraphs) | 23.5 MB | 45 MB (+54 % of the entries) |

| Search through the API (best of three) | With the long descriptions | Without |
|---|---|---|
| A word no package has (every row read) | 0.55 s | 0.37 s |
| Words with hits (`library`, `python3`, `fortran`, `web server nginx`) | 0.17 to 0.70 s | 0.05 to 0.70 s |

The bound of a catalogue call, `proxy.catalogue.timeout` (20 s), holds with a margin of more than thirty times.

**Applied in the spec:** R-DEB-036, R-CUR-007 (Q-CUR-62's status). Code: `longDescription`, `translationEntry` in
[remote_descriptions.go](../../internal/formatdata/deb/remote_descriptions.go), `fillGeneration` in
[remote_parse_generation.go](../../internal/formatdata/deb/remote_parse_generation.go), `CatalogueDebSearch` in
[upstream_catalogue.sql](../../internal/meta/postgres/queries/upstream_catalogue.sql).

### Q-CUR-270 · Read the index is a row of the download queue, charged to who starts it, parsed in its run

Status: **Decided by the development agent** while building the rest of T-24; it stands until the owner objects.

Context: Debian's catalogue searches only what the remote parsed (Q-CUR-16), so a suite no client fetched finds nothing. R-DEB-036
names **Read the index**, "a download ahead of the index documents" whose row names the release directory with an empty version.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row of the queue (origin `person`, its probe `{"index": true}`, its name the level as the levels API spells it, its version empty); its run reads the release and the level's indexes through the row's upstream and parses them in the run (chosen) | `POST downloads` with `{"level": "index", "section": "<suite>[/<component>[/<architecture>]]"}` | Charged as a client's `apt update` would be (R-LIM-037), retried as every row, visible in the tab Downloads and the top bar; the search finds the level's packages when the row ends `done` | A row that names no package |
| (b) Enqueue the remote's parse jobs | No new run | Small | Not charged to the person; nothing to follow; a release no client fetched is never fetched |
| (c) Read it in the request | Simple | The answer is the end | trixie's `main` takes 17 s (Q-CUR-269); no retry |

**Choice:** (a). Who may populate the repository (read and `cacheFillAction`, without the session cookie's refusal, as a download of one
version asks it) or manage it may start it; the start is always charged. A suite reads the components and architectures of
`deb.mirror` (by default `main` and `amd64`), with the architecture `all` and each component's `Translation-en`; a component the mirror's
architectures; an architecture itself. The row's name is the level's path, each part URL-escaped, not the release directory as R-DEB-036
had it: the screen and the levels API name the level, and the format maps it to its directory. Its counts: `files` the level's index
files, `stored` those parsed anew, `present` those parsed at that hash already, `bytes` the compressed bytes parsed; `delivery` is
`delivered`, as no rule decides an index (R-CUR-003). A level of more than three parts, or one whose parts break the archive's naming,
answers `422` at `/section`; a format whose catalogue asks its upstream itself `422 not_applicable`; preview answers `422`. The
format contract gains the optional `formats.IndexReader` (`RemoteCaps.Index`): an addition, so its version stays (R-ARCH-008).

The tab Upstream offers **Read the index** at a suite, a component and an architecture, and beside **Open** where the root lists no suite
yet (which opens the suite as it starts); the row is followed in place every 3 s until it ends (R-UI-213), then the list and the counts
are read again; a failure says there the sentence of its code that the tab Downloads says (a release no upstream key verifies, `deb_upstream_signature_invalid`, has its own, class `integrity`), with the server's text under **Technical details** (R-UI-214). The tab Downloads names such a row "The upstream's index of this level, read for the
search".

**Applied in the spec:** R-DEB-036, R-CUR-010, R-CUR-018, the API (`RemoteDownloadRequest`, `RemoteDownload.index`). Code:
[read_index.go](../../internal/formats/deb/read_index.go), [remote_read_index.go](../../internal/formatdata/deb/remote_read_index.go),
`readIndex` in [background_download.go](../../internal/formathost/background_download.go), `indexSubject` in
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `readIndex` in
[remote-upstream.ts](../../web/src/app/features/repositories/upstream/remote-upstream.ts).

### Q-CUR-272 · Debian's levels list what the release names and mark what Quader has not read

Status: **Decided by the development agent on 2026-12-10** — selected from the options below; it stands until the owner objects.
R-CUR-007, R-CUR-018, R-DEB-036; it closes what Q-CUR-270 left: a suite listed only the components Quader had parsed an index of, so
`contrib` of a suite whose `main` a client had read was nowhere to be seen, and **Read the index** at the suite reads the mirror's
components only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A suite lists its release's `Components`, a component the release's `Architectures`, beside the parsed ones; a level not parsed is in the page's `unread`, and the screen marks it "not read yet" with its own **Read the index** (chosen) | The release the levels already read to tell an unknown level from an empty one (Q-CUR-165) | Every level the upstream has is one click from being read, where it is listed; no index is read without the person's act; at most the release's two requests a listing, none while its stored copy is fresh | The suite's listing reads the release every time, from storage while fresh |
| (b) Only the levels a person typed | No release read | Nothing new | A plain user has to know the archive's component names |
| (c) Read every index the release names when a suite is opened | The whole suite searchable at once | Nothing to click | Megabytes per component and architecture fetched and charged for a look; the person did not ask |

**Choice:** (a). A page that names an unread level is not kept by the catalogue's cache (`readsSoon`): it changes as soon as a read ends.
A release that does not read when the remote holds parsed levels leaves those listed; with none, its error is the page's. The root lists
the suites of `deb.mirror` not parsed yet as unread too, at no request. The format contract gains the field `discover.LevelPage.Unread`:
an addition, so its version stays (R-ARCH-008). **Rationale:** the release is the upstream's own list of its
levels, and the place a person looks for `contrib` is the suite's list. **Applied in the spec:** R-DEB-036, R-CUR-018, the API
(`UpstreamLevelPage.unread`). Code: `Children`, `parsedLevels` and `namedLevels` of [catalogue.go](../../internal/formats/deb/catalogue.go),
`discover.LevelPage.Unread`, `readsSoon` of [the engine](../../internal/remotecuration/catalogue/catalogue.go), the level list of
[remote-upstream.html](../../web/src/app/features/repositories/upstream/remote-upstream.html). Tests:
`TestR_CUR_007_ADebianLevelListsWhatItsReleaseNamesAndMarksTheUnread` (unit, milliseconds, the recorded InRelease of 32 KB),
`TestR_CUR_007_APageWithAnUnreadLevelIsNotKept` (unit, milliseconds), kit check 22 (an unread level is one of the page's),
`TestR_DEB_036_ReadTheIndexMakesTheLongDescriptionsSearchable` (area `debremote`, three level reads more, milliseconds), and the case "a
component the release names and Quader has not read" of `remote-upstream.spec.ts`.

### Q-CUR-271 · The gauge of open requests is set by the dispatch task with the queue's gauges

Status: **Decided by the development agent** while building the rest of T-24; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `quader_remote_delivery_requests_open{repo}` in the queue's metrics, set by `remote-downloads-dispatch` every minute from `DeliveryRequestsOpenCounts`, as `quader_remote_downloads` is (chosen) | One read more per minute | One place sets the queue's gauges; the leader's dispatch sets it once for the installation | Up to a minute late |
| (b) A database gauge of the metrics registry's own evaluation | Another source | Read at every scrape | A second mechanism for one family of the queue |
| (c) Count at each ask and answer in the process | No read | Immediate | Wrong across replicas and after a restart |

**Choice:** (a). A repository without open entries has no series; a repository that leaves the snapshot loses its series (R-OPS-007).

**Applied in the spec:** R-CUR-019 (the metrics), [operations-and-observability.md](operations-and-observability.md) (the metrics and the
task). Code: `requestsOpen` in [metrics.go](../../internal/remotecuration/queue/metrics.go), `OpenRequests` in
[sync_pg.go](../../internal/remotecuration/queue/sync_pg.go).

### Q-CUR-273 · The format names the search of a well-known upstream's site, only where the protocol offers none

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects.
R-CUR-029; the owner asked for "a link to the provider's own search" after `gitlabhq/gitlab` answered `404` on a Terraform remote.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's caps name the site's searches per well-known upstream (`CatalogueCaps.Sites`), matched by the preset's URL; the engine keeps them only where the search is `none` and only safe https addresses (chosen) | One field of the caps, read per repository as the rest | The format knows its upstreams and their sites; a remote on a private index names none; no setting | A site that moves its search needs a release |
| (b) A field of the preset in the catalog (`catalog.UpstreamPreset.SiteSearch`) | Data beside the preset's URL | Next to the preset | The catalogue reads no preset today; Terraform's two searches and Ollama's Hugging Face view need a kind each anyway |
| (c) A setting of the remote, typed by its administrator | Free | Any site | A plain user's path needs the administrator first; an address typed into a link is a phishing place |
| (d) A web search of the name | No list | Every upstream | Leads to whatever ranks, not to the provider |

**Choice:** (a). The site opens in a new tab with the field's text in the site's parameter where it takes one; Google's Maven repository
and OpenTofu's search take none and open at their search page. Each address answered `200` to a request without a session on 2026-12-13
(`curl -sI`); registry.terraform.io and search.opentofu.org are single-page applications that answer `200` for any path, so their routes
were read from the page's bundle. **Rationale:** the format already decides which upstream is which (presets, `catalogueHosts`); the
site belongs to that knowledge. **Applied in the spec:** R-CUR-007 (`Sites`), R-CUR-009, R-CUR-018, R-CUR-029. Code: `SiteSearch`,
`ValidSiteSearch` of [catalogue.go](../../internal/mirror/discover/catalogue.go), `Caps` of
[the engine](../../internal/remotecuration/catalogue/catalogue.go), each format's `CatalogueCaps`.

### Q-CUR-274 · The guide is a code the screen writes in its language

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects.
R-CUR-029.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `CatalogueCaps.Guide`, a code of a closed list per kind of upstream; the screen writes steps and shapes with examples (chosen) | As `searchHint` (Q-CUR-166) | Translated; the API's enum is the list; one place for the text | A new upstream with its own forms needs a code and a text |
| (b) The format sends the guide's sentences | Text from the server | No list | English only; the server writes screen text, which Q-CUR-166 ended |
| (c) One guide for every format | Generic text | Nothing per format | It cannot name the forms, which is the point |

**Choice:** (a). The disclosure is shown where the search is `none`, closed by default (the plain path stays the field, R-UI-067); its
heading is **How to find a package's name**. **Applied in the spec:** R-CUR-007 (`Guide`), R-CUR-009, R-CUR-029. Code: `NameGuide` of
[catalogue.go](../../internal/mirror/discover/catalogue.go), [name-guide.ts](../../web/src/app/features/repositories/upstream/name-guide.ts).

### Q-CUR-275 · Terraform takes the names its registry's pages show, a module included

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects.
R-CUR-029, R-TF-016, R-TF-017. The lookup took only a provider's origin address `registry.terraform.io/gitlabhq/gitlab`, as the remote
stores it, and no module; the registry's page of a provider shows `gitlabhq/gitlab` (the `source` of `required_providers`), a module's
`terraform-aws-modules/vpc/aws`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The lookup reads `<ns>/<type>` (completed with the upstream's host), the origin address with the host in any case, and a module's `<ns>/<name>/<system>` with or without the host; the answer names the stored name (chosen) | One reader of the forms in the format | What the page shows works; the address and a refusal's link agree on the stored name | Two- and three-part names decide provider or module by their count, as the clients do |
| (b) Keep the origin address alone and say so in the guide | No code | Nothing | The owner's case stays a `404` |
| (c) A selector provider or module beside the field | Explicit | No guessing | A control a plain user does not need; the count of parts already says it |

**Choice:** (a). An address of another registry's host is refused with both hosts named rather than looked up at this one. A module's
versions are its `versions` document, and a download of one version is the probe of its archive where its location is a GitHub source
(R-TF-017); for any other location there is no probe and the version is not offered for a download. **Applied in the spec:** R-CUR-029,
[terraform.md](formats/terraform.md) R-TF-016. Code: `readLookup`, `moduleProbe` of
[catalogue.go](../../internal/formats/terraform/catalogue.go).

### Q-CUR-276 · A name of no shape is refused on /name before any request

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects.
R-CUR-029, R-CUR-009. Recorded for the contract as
[ADR-475](../decisions.md#adr-475--a-lookup-refuses-a-name-of-no-shape-and-the-catalogue-names-a-guide-and-the-sites-search).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's `Package` answers `formats.NameShapeError`: `422 validation_failed` with the field error `/name` and the shapes in the detail; the engine passes it on without a metric's outcome (chosen) | The shared validation answer | The screen tells a wrong form from a missing package; no request is spent on a name the upstream cannot have | One more answer of the lookup |
| (b) `404 catalogue_not_found` for both | As before | Nothing new | The owner's complaint: the person cannot tell whether the form or the package is wrong |
| (c) A code of its own (`catalogue_name_shape`) | A new code | Precise | `validation` with a field pointer is what every other wrong field answers (R-API-009) |

**Choice:** (a). `catalogue_not_found` stays for a well-formed name the upstream does not have, and its sentence on the screen offers the
site's links. **Applied in the spec:** R-CUR-009, R-CUR-029, [architecture.md](architecture.md) R-ARCH-008. Code: `NameShapeError` of
[catalogue.go](../../internal/formats/catalogue.go), `fail` of [the engine](../../internal/remotecuration/catalogue/catalogue.go).

### Q-CUR-277 · The other formats take what their sites show and refuse what they cannot read

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects.
R-CUR-029. The brief: the other formats without a search checked as Terraform was.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each lookup reads the form its site's copy line shows: Maven `g:a:v` and a Gradle plugin ID, PyPI `name==version`, Ollama a bare name, a tag and a site's host, OCI a pull reference; each refuses a name of no shape (chosen) | A reader per format | Pasting from the site works everywhere | The forms are each format's own |
| (b) The guide alone, the lookup unchanged | Text only | No code | A pasted `docker pull` reference or `requests==2.32.3` stays a `404` |

**Choice:** (a). Go already took what pkg.go.dev shows and refuses only a path `modpath.Check` refuses. npm, NuGet and Ansible Galaxy
answer a search and got a guide only. **Applied in the spec:** R-CUR-029, [maven.md](formats/maven.md) R-MVN-015,
[pypi.md](formats/pypi.md), [ollama.md](formats/ollama.md), [oci.md](formats/oci.md) R-OCI-038, [go.md](formats/go.md) R-GO-013. Code:
`lookupArtifact` (Maven), `lookupProject` (PyPI), `lookupModel` (Ollama), `lookupImage` (OCI), `Package` (Go).

### Q-CUR-278 · A namespace a block covers whole is kept from the upstream in search and listing

Status: **Decided by the development agent on 2026-12-14** — selected from the options below; it stands until the owner objects.
R-CUR-002, R-CUR-008. A block of `acme/*` or `@acme/*` kept a package's name from the upstream's search, but a search for `acme`, the
listing of the level `acme` or `@acme` and a search inside it sent the namespace to the upstream's operator.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The catalogue's guard also withholds a namespace whose every name a block, an exclude pattern or a global claim covers (the pattern matches the namespace and `/` alone), for npm the scope with and without `@`; the engine asks it of a level and every level above it, and answers a withheld level from what the repository holds (chosen) | One rule beside the stem of R-NUGET-016 | `acme/*` protects `acme` wherever the catalogue would send it; `acme/internal-*` leaves the public namespace browsable; a term need not be a name of the format | A search for a common word that is also a blocked scope is withheld |
| (b) Withhold every level a blocked pattern starts with (`acme` of `acme/team/*`) | Wider | Also hides the parent | Hides a public namespace whose one project is internal; the parent's name is not what the block protects |
| (c) Extend `KeepsAway`, which also decides what a remote serves and a forwarded search sends | One guard for all | Uniform | A package named `acme` would no longer be served through a remote that blocks `@acme/*` |
| (d) Refuse a withheld level with an error | Simple | Clear | The tab shows a failure for a level the repository may hold rows of (Debian) |

**Choice:** (a). The listing's upstream refuses every request to the network, so a format answers from a stored document or its own rows,
and an answer it could not give is an empty page; the note says why, and the page never says the upstream lacks the level. A download
ahead's preview is not held back, as the download asks for what the rules keep away (R-CUR-014). **Applied in the spec:** R-CUR-002,
R-CUR-008, R-CUR-009. Code: `Protects` and `namespaceKept` of [withheld.go](../../internal/repository/withheld.go), `Children`,
`storedLevel` and `levelTerms` of [the engine](../../internal/remotecuration/catalogue/catalogue.go).

### Q-CUR-279 · A site's search carries the typed text only where nothing can be protected

Status: **Decided by the development agent on 2026-12-14; kept by the owner on 2026-12-15** ("(a) So lassen") — selected from the
options below.
R-CUR-029. The link to a provider's site put the field's text into the site's address from the person's browser, which the search guard
never sees, so a name a block protects reached the site's operator on a click.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Where the configuration can protect any term from the upstream (a package's or a section's block, an exclude pattern, a global claim under the remote refusal), the engine drops the site's parameter (chosen) | One read of the snapshot per capabilities answer | No protected name leaves through a link; no new operation, the screen unchanged | On such a remote the person types the name again on the site |
| (b) The screen asks the guard about the field's text before it builds the link | A call per pause in typing | Precise per term | A new operation and a request per keystroke pause for a convenience link |
| (c) The screen checks the text against the rules itself | A second matcher in the browser | No request | The rules' matcher twice; global claims are not the reader's to see |

**Choice:** (a). A remote without a block keeps the text in its links. **Applied in the spec:** R-CUR-029. Code: `ProtectsSome` of
[withheld.go](../../internal/repository/withheld.go), `HasBlock` of [rules.go](../../internal/remotecuration/rules/rules.go),
`siteText` of [the engine](../../internal/remotecuration/catalogue/catalogue.go).

### Q-CUR-280 · A lookup is guarded, and hides from a reader what the search hides

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner objects.
R-CUR-008, R-CUR-009. The lookup by exact name was the one call of the catalogue the guard did not ask: a person who typed a blocked name
sent it to the upstream's operator (H-3669), and in mode `onlyAllowed` a reader saw by name every package the search withheld (H-1721).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The engine asks the guard of the name and each level above it, as of a level, and answers a withheld lookup, its versions and its README from what the repository holds; the API answers a reader's lookup of a package that is not delivered in `onlyAllowed` with its name and state, `note: notAllowed`, and asks the engine nothing (chosen) | The search's two rules applied to the lookup | No call of the catalogue sends a protected name; a reader sees no more by name than by search; a deciders' view is unchanged | A reader cannot judge an unallowed package's versions before asking |
| (b) Keep the lookup open and count it against a smaller budget | A rate | The reader sees versions | Names still leave and still list one by one |
| (c) Refuse a reader's lookup with `403` | Simple | Clear | The request link of R-CUR-004 ends in a failure, and the person cannot ask from the page |

**Choice:** (a). The reader keeps the way to ask (R-CUR-015): the page names the package and its open request and offers **Request**. The
guard's answer never says the upstream lacks a name: a lookup nothing holds is the name with no version, its versions call
`404 catalogue_not_found` with a detail that says it was not looked up. **Applied in the spec:** R-CUR-002, R-CUR-005, R-CUR-008,
R-CUR-009. Code: `pkg`, `stored` and `Readme` of [the engine](../../internal/remotecuration/catalogue/catalogue.go), `hidden` and
`hiddenPackage` of [upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go).

**Amended on 2026-12-19** (package LOOKUP-POLISH): a lookup the format answers under another name than the one typed (a Galaxy role
typed as `geerlingguy.docker`, stored as `role/10923`, Q-CUR-293) is checked again under the name the answer stores, so a reader in
`onlyAllowed` sees no version of a package the rules do not deliver by that name
(`TestR_CUR_009_ALookupHidesWhatTheRulesDoNotDeliverUnderTheNameTheAnswerStores`, unit, milliseconds). The check before the lookup
still sees only the name typed: to ask the upstream first would send it a name the rules do not deliver.

### Q-CUR-281 · The explicit act passes the guard, and the notes are codes

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner objects.
R-CUR-008, R-CUR-009, R-CUR-015, R-CUR-018. With the lookup guarded, the check of an ask (`POST delivery-requests` asks the catalogue
whether the upstream has the name) would answer `404` for every blocked name; and the guard's notes were English sentences of the API,
`withheldNote` one more, which a German screen showed in English.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Target.Explicit` (was `DownloadAhead`) marks a person's explicit act, a preview or an ask's check, which the guard passes; a page's `note` is a code (`guarded`, `notAllowed`) and `withheldNote` goes, the screen writes each sentence (chosen) | One flag for both acts, codes as R-UI-214 has them | An ask for a blocked name is still possible, as its examination's download asks the upstream anyway (R-CUR-014); a sentence in the reader's language | The ask's check still tells an asker whether the upstream has a name (H-3688) |
| (b) Guard the ask's check too | Strict | No name leaves on an ask | An ask for a blocked name could never be made |
| (c) Keep the English sentences beside codes | Both | — | Two sources for one sentence (no backward compatibility before the first stable release) |

**Choice:** (a). The format contract drops `discover.SearchPage.Note` ([decisions.md](../decisions.md) ADR-585). **Applied in the spec:** R-CUR-008, R-CUR-009, R-CUR-018; [api-and-ui.md](api-and-ui.md) Q-UI-2142. Code: `Explicit` of
[the engine](../../internal/remotecuration/catalogue/catalogue.go), `catalogueLookup.Exists` of
[wire_upstream_catalogue.go](../../internal/app/wire_upstream_catalogue.go), `guardNote` of
[upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go), `guardText` and `upstreamPackageNoteText` of the tab
([remote-upstream.ts](../../web/src/app/features/repositories/upstream/remote-upstream.ts),
[upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts)).

**Revisited by [Q-CUR-282](#q-cur-282--a-readers-ask-asks-the-upstream-nothing-the-deciders-allow-checks-the-name) (2026-12-15):** a reader's
ask no longer checks the upstream past the guard; the explicit act's check is the allow's.

### Q-CUR-282 · A reader's ask asks the upstream nothing; the decider's allow checks the name

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner objects.
R-CUR-008, R-CUR-015. The check of an ask (Q-CUR-281) answered a reader `404` or `201` by whether the upstream has the name, past the
search guard: in mode `onlyAllowed`, where a reader's lookup of a name not delivered asks the upstream nothing (Q-CUR-280), a reader who
guessed names learned which a private upstream holds, and an ask for a blocked name sent it to the upstream's operator, with its
examination's download after it (H-3688). One rule for one question, as for the lookup: an ask shows no more than the reader's lookup.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The ask checks the upstream only where the reader's lookup would (mode `allExceptBlocked`, a name the guard passes); a name the guard withholds is not examined either; the allow looks the subject up as the decider's act where no examination stored it (chosen) | The ask's answer is the same for any name; the check moves to the decider | No name a block protects leaves on a reader's act; an allow of a typo writes no rule that a later upstream package of that name would meet | A typo becomes an entry: the decider learns at the examination or at the allow; with `examineOnRequest` on, the examination told the asker what the check told (H-3700, closed by Q-CUR-283) |
| (b) As (a), and no examination of a reader's ask in mode `onlyAllowed` before a decider acts | Nothing reaches the upstream on a reader's act | Closes H-3700 too | The decider decides without verdicts, which Q-CUR-23 chose against; the switch `examineOnRequest` does this already where an upstream's names are confidential |
| (c) Keep the check and answer `201` either way | One call | A typo is still found | The upstream is still asked on a reader's act; a blocked name still leaves |

**Choice:** (a). Asks cost the upstream nothing more than their examination; the bounds that stay are 20 open entries per person and
repository and the API's class `write` (R-API-016); the catalogue's budget per person no longer applies, since an ask spends no catalogue
request. **Applied in the spec:** R-CUR-008, R-CUR-015. Code: `Check`, `CheckAllow` and `AskTx` of
[requests.go](../../internal/remotecuration/requests/requests.go), `Withholds` of [the engine](../../internal/remotecuration/catalogue/catalogue.go),
`catalogueLookup` of [wire_upstream_catalogue.go](../../internal/app/wire_upstream_catalogue.go).

### Q-CUR-283 · A request's examination tells only the deciders what the upstream has

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner objects.
R-CUR-012, R-CUR-014, R-CUR-015; revisits Q-CUR-282 and, for what a request's examination stored, Q-CUR-26. With the ask answering the
same for any name (Q-CUR-282), the examination it starts still told the asker whether the upstream has the name: its row in the queue
failed `upstream_not_found` or stored a version, the entry named it, and the stored version was listed with its verdicts (H-3700). A
reader who guessed names learned what a private upstream holds, one ask at a time.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The examination stays and is the deciders' alone: an entry, the queue, the tab, the packages API and the files view show a reader who does not decide nothing of it before a decision (chosen) | One line between deciders and the rest | The decider keeps the verdicts at the decision (Q-CUR-23); a reader learns of the upstream only what search and lookup tell (R-CUR-009) | Five surfaces filter what one examination stored; side channels remain (H-3701) |
| (b) No examination of a reader's ask in mode `onlyAllowed` before a decider acts (Q-CUR-282's option b) | Nothing reaches the upstream on a reader's act | Nothing to hide | The decider decides without verdicts, which Q-CUR-23 chose against |
| (c) The entry hides its examination, the stored version stays listed (Q-CUR-26) | Smaller | One surface | The packages API and the files view still answer whether the upstream had the name |

**Choice:** (a). The flow:

```mermaid
flowchart LR
  ask[reader asks] --> entry[open entry] --> exam[examination stores a version]
  exam --> decider[decider: entry, row, version, verdicts]
  exam -. withheld .-> reader[reader: Waiting for a decision]
  decider -->|allow| shown[delivered: every reader sees it]
  decider -->|decline| gone[discarded]
```

What is withheld is read per request: the names of open entries with an asker and of a request's examination rows, their stored
versions the rules do not deliver, and the files the examinations recorded; a download ahead by a person is not withheld (H-1729). **Applied in the spec:** R-CUR-012, R-CUR-014,
R-CUR-015; [api-and-ui.md](api-and-ui.md) R-API-081, Q-UI-2152. Code: `Withheld` of
[withheld.go](../../internal/remotecuration/withheld.go), `Withheld` of [list.go](../../internal/remotecuration/requests/list.go),
`requestView` of [delivery_requests_api.go](../../internal/api/v1/delivery_requests_api.go), `hiddenOrigin` of
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `storedOf` of
[upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go), `withhold` of
[service.go](../../internal/packages/view/service.go), `keptFrom` of [kept.go](../../internal/files/kept.go). The findings lists followed on
2026-12-15 ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-019, Q-VULN-374): `withhold` of
[report.go](../../internal/vuln/report/report.go); the search field's suggestions on 2026-12-24
([Q-API-632](api-and-ui.md#q-api-632--the-suggestions-leave-out-by-id-what-a-requests-examination-withholds));
the malware finds and the lists of the signatures on 2026-12-24
([Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)):
`withholds` of [malware_scope_kept.go](../../internal/api/v1/malware_scope_kept.go). What names no version is withheld where no delivered
version holds it ([Q-CUR-108150](#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)).

### Q-CUR-284 · A refused examination is stored as a code

Status: **Decided by the development agent on 2026-12-15** — selected from the options below; it stands until the owner objects.
R-CUR-015. An entry's `examinationRefused` held the English sentence the server wrote ("npm-remote keeps axios away from its upstream, so
the request did not send it there.", or the detail of a limit's error), and the tab showed it as it came, also on a
German page (R-UI-214).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A code of five (`guarded`, `budget`, `upstreamLimit`, `blocked`, `queueFull`), stored, answered as an enum and said by the screen (chosen) | The refusal's cause, not its text | The decider reads it in their language; a CHECK keeps the column to the five | A new cause needs a code, a sentence and a migration of the CHECK |
| (b) The problem's code of the refusal (`download_limit_reached`, `upstream_limit_reached`, …) | The limits' own codes | No vocabulary of its own | The guard and a full queue are no problems; the field would follow a catalogue that grows for other reasons |
| (c) The English sentence as before | Nothing to change | — | Breaks R-UI-214 |

**Choice:** (a). The column's CHECK names the five codes; the migration clears the sentences stored before (pre-alpha, no data migration).
**Applied in the spec:** R-CUR-015, R-CUR-018; [api-and-ui.md](api-and-ui.md) R-UI-214, Q-UI-2154. Code: `ExaminationRefusal` and
`refusalOf` of [requests.go](../../internal/remotecuration/requests/requests.go).

### Q-CUR-285 · The refusal names the page to ask on at the web interface's origin

Status: **Decided by the development agent on 2026-12-15** (package LO-140) — it stands until the owner objects.

Context: the text's "Ask for it at" link was built on the response base URL, which on a further endpoint (a format's protocol or
`/files/`) names a host that serves no web interface ([endpoints.md](endpoints.md) Q-EP-13).

| Option | For | Against |
|---|---|---|
| (a) The page through the request's page builder (`rules.Page`: `LinkBuilder.Page` in a format, `RequestInfo.Page` for `/files/` and a virtual repository's remote member), on the origin of [endpoints.md](endpoints.md) Q-EP-111 (chosen) | The link opens wherever the refusal is answered | A client on a further endpoint's network may not reach `server.base_url`: the endpoint's `ui_base_url` names another address, or none, and the sentence then stays without "Ask for it at" ([endpoints.md](endpoints.md) Q-EP-112, Q-EP-113) |
| (b) No link on a further endpoint | Names nothing out of reach | A reader there learns no place to ask |

**Choice:** (a). A Bastion's caller still reads no link (`ForwardText`, Q-BAS-387). **Applied in the spec:** R-CUR-004. Code: `Text` of
[refusal.go](../../internal/remotecuration/rules/refusal.go); unit `TestR_CUR_004_TheRefusalsText`, integration `npm`
(`TestR_CUR_002_ABlockedPackageStaysListedAndIsMarkedNotDelivered` opens the page, two requests).

### Q-CUR-286 · A lookup reads what a person copies as the name it holds

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`LookupReader`, `Typed`, `Copied` of [typed.go](../../internal/mirror/discover/typed.go), `Read` and `Package` of the engine
([catalogue.go](../../internal/remotecuration/catalogue/catalogue.go)), `catalogue_read.go` of every format with package names but
Ollama, kit check 22 ([checks_catalogue.go](../../internal/formats/formattest/checks_catalogue.go)).

Context: the measurement of 2026-12-18 (R-CUR-007) typed what each provider's page offers to copy. Of 156 lookups, every install
command (`docker pull nginx`, `npm install @angular/core`, `pip install requests`, `cargo add serde`, `dnf install htop`), every page's
address and every build-file line answered `422 validation_failed` or `404 "no package named"`, though the upstream had the package. A person who copies
from the provider's page copies one of those more often than the bare name.

```mermaid
flowchart LR
  T["text"] --> C["Copied.Read (shared)<br/>quotes, prompt, sudo, flags,<br/>&& ; |, a site's page"]
  C --> F["the format's name rule<br/>(version after it, default namespace,<br/>case, a build file's line)"]
  F --> Y["Typed{Name, Version}"]
  Y --> G["search guard"] --> U["upstream"]
```

| Option | For | Against |
|---|---|---|
| (a) The format reads the text before the guard and before any request: a shared part for commands and pages, the name's own forms per format (chosen) | The guard is asked about the name the upstream is asked for; a text of no shape reaches no upstream; a format adds only its tables | Each format keeps a table of its clients' commands and its sites' pages |
| (b) The screen strips commands and addresses before it asks | No server code | Every client of the API would repeat it; the screen would have to know every format's commands |
| (c) Search the upstream with the whole text | No reading | Half the formats' upstreams answer no search (R-CUR-029); the text of a command is no query |

**Choice:** (a). A command is matched on its words as a shell splits them, with flags between and after them skipped (a flag the
format names as taking a value takes the next word); the first of commands joined by `&&`, `;` or `|` that is one of the format's is
read. A page's address is matched on its host in lower case and its path. A command without an argument reads as the empty name and is
the shape error. The text stays bounded at 512 bytes. A request's check (R-CUR-015) and a bulk's preview and expansion (R-CUR-010) take
the package's name and read no copied text, so that what is previewed is what a download of the same name fetches. **Applied in the
spec:** R-CUR-007, R-CUR-029; [api-and-ui.md](api-and-ui.md) Q-UI-2390. ADR-751.

### Q-CUR-287 · Where the upstream looks no name up, a miss says what Quader read

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`PackageInfo.Indexed`, `IndexesRead` ([catalogue.go](../../internal/mirror/discover/catalogue.go)), `notIndexed` of the engine,
`CodeCatalogueNotIndexed` ([codes.go](../../internal/errs/codes.go)), `Package` of Debian, RPM and apk.

Context: a Debian archive, an RPM repository and an Alpine repository answer no lookup by name; Quader answers from the indexes a
client read through the remote (Debian's suites, RPM's primaries, apk's `APKINDEX`). On a remote no client had used, every lookup of
every package (`curl`, `bash`, `htop`) answered "The upstream has no package named …" in the measurement, which is false.

| Option | For | Against |
|---|---|---|
| (a) `404 catalogue_not_indexed` with `indexesRead`, a sentence that says whether an index was read and how one is read (chosen) | True in both cases; asks no upstream; the screen can name Read the index where the format has it (R-DEB-036) | A code more |
| (b) Fetch the indexes on the first lookup | Finds the package | A Debian or RPM index is megabytes to tens of megabytes per suite and architecture, against the catalogue's bound and the person's budget (R-CUR-008); which suites and architectures is a choice the person has not made |
| (c) Keep `catalogue_not_found` with another sentence | No code | A client of the API cannot tell a package absent from the upstream from one no index read lists |

**Choice:** (a). **Applied in the spec:** R-CUR-007, R-CUR-009, R-CUR-029; [api-and-ui.md](api-and-ui.md) Q-UI-2389. Option (b) is
taken in part by [Q-CUR-297](#q-cur-297--a-first-lookup-on-a-remote-whose-indexes-quader-reads-reads-the-index-it-needs) (the owner's
"… dass sie einfach funktioniert", 2026-12-18): not by the lookup, but by a row of the download queue the screen starts, charged to the
person, of the next level the remote names (Q-CUR-301). A root or directory of an RPM or apk remote that the remote does not name is read
from the tab, by its path (Q-UI-20610).

### Q-CUR-288 · The version a lookup's text names filters its first page

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`PackagePage.Asked` and `Package` of the engine, `askedVersion` of `GET …/upstream/package`
([upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go)).

Context: `nginx:1.27`, `requests==2.32.3`, `helm install … --version 1.2` and a page's address `…/v/4.17.21` name a version. Before,
the lookup dropped it and showed the newest 50 of up to 1,465 tags.

| Option | For | Against |
|---|---|---|
| (a) The version filters the first page as a filter typed in the field, and the answer says it as `askedVersion` (chosen) | The person sees the version they copied, and can clear the filter; one request | A substring filter shows `1.27.1` beside `1.27` |
| (b) Open the version's own view | One version | A version not listed yet would be an empty view; the package's other versions are one more click away |
| (c) Drop the version | Nothing to build | The person searches again for what they had typed |

**Choice:** (a). A page asked with a filter or a cursor of its own keeps it. **Applied in the spec:** R-CUR-009, R-CUR-029;
[api-and-ui.md](api-and-ui.md) Q-UI-2390.

### Q-CUR-289 · Helm reads a chart's part of an index no client has read

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT); **replaced on 2026-12-19** by
[Q-CUR-296](#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed), which keeps the whole
index parsed for the lookup and the search alike; the text cut (`ReadChart`) is gone.

Context: Helm's catalogue answered from the rows a client's fill writes of `index.yaml`. On a fresh remote of prometheus-community, every
chart answered `404` though the catalogue had read the index (7,001,678 bytes, 47 charts, 4,594 entries). A full parse of that index
took 268 ms and allocated 124 MB, measured on 2026-12-18.

| Option | For | Against |
|---|---|---|
| (a) Where no fill wrote rows, the chart's part of the index the catalogue read is cut out as text and parsed alone (chosen) | Each chart's entries equal the full parse's for all 47 charts; the worst chart took 118 ms | A text cut of YAML: an index whose `entries` is not a block mapping of charts falls back to the full parse |
| (b) Parse the whole index on each lookup | Simple | 124 MB per lookup |
| (c) Store the rows from the catalogue's read | Fast afterwards | The catalogue stores nothing (R-CUR-008, Q-CUR-13) |

**Choice:** (a). The search over a fresh remote still found nothing until a client read the index (H-4259, closed by Q-CUR-296).
**Applied in the spec:** R-CUR-007; [formats/helm.md](formats/helm.md) R-HELM-014.

### Q-CUR-290 · An XML document declared US-ASCII is read when its bytes are ASCII

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`newXMLDecoder` of [xml.go](../../internal/formats/untrusted/xml.go).

Context: the Gradle Plugin Portal serves `maven-metadata.xml` with `<?xml version="1.0" encoding="US-ASCII"?>`; the hardened XML reader
refused every encoding but UTF-8, so `com.gradleup.shadow` and every other plugin answered `404`.

| Option | For | Against |
|---|---|---|
| (a) A document declared US-ASCII whose bytes are all ASCII is read as UTF-8, of which it is a subset; one with a byte above 127 stays refused (chosen) | Reads the portal; no decoder of another charset | — |
| (b) Accept every declared encoding through a charset library | Reads more | A dependency and a larger surface for an untrusted reader |

**Choice:** (a). **Applied in the spec:** R-CUR-007; [architecture.md](architecture.md) R-ARCH-028. ADR-752.

### Q-CUR-291 · A Go package's path finds its module

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`Package` and `maxEnclosing` of [catalogue.go](../../internal/formats/go/catalogue.go).

Context: `go get github.com/spf13/cobra/doc` and pkg.go.dev's page of a package name a package's import path; the module proxy knows
only the module `github.com/spf13/cobra`.

| Option | For | Against |
|---|---|---|
| (a) A path the proxy does not know is asked again as up to three enclosing paths, as `go get` does, and the module found is answered (chosen) | The path a person copies finds the module; the answer names the module, so the address does | Up to three requests more of the person's budget for a path no module holds |
| (b) Refuse a package's path | No requests | The page's own path fails |

**Choice:** (a). **Applied in the spec:** R-CUR-007, R-CUR-029.

### Q-CUR-292 · A Terraform provider type alone is HashiCorp's

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`impliedNamespace` of [catalogue_read.go](../../internal/formats/terraform/catalogue_read.go).

Context: a configuration that names a provider without a `source` (`aws`) is read by Terraform and OpenTofu as `hashicorp/aws`.

| Option | For | Against |
|---|---|---|
| (a) A provider type alone is `hashicorp/<type>`, as both clients read it (chosen) | The name a configuration shows finds the provider | — |
| (b) Refuse it as of no shape | — | The clients' own default is refused |

**Choice:** (a). **Applied in the spec:** R-CUR-029; [formats/terraform.md](formats/terraform.md) (its remote's declarations).

### Q-CUR-293 · A Galaxy role is found by its name

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`roleByName` of [catalogue_roles.go](../../internal/formats/ansible/catalogue_roles.go), `Package` of
[catalogue.go](../../internal/formats/ansible/catalogue.go).

Context: `geerlingguy.docker` answered a package with no versions: the lookup asked for a collection of that name, and the name is a
role's.

| Option | For | Against |
|---|---|---|
| (a) A name no collection holds is asked of the role API by owner and name, and the role is answered with its versions under the name a remote stores a role by, `role/<id>`, its description naming `owner.name` (chosen) | The role's page and `ansible-galaxy role install` find it | Two requests more for a name that is neither |
| (b) Leave roles to the role path `role/<id>` | — | Nobody knows a role's ID |

**Choice:** (a). **Applied in the spec:** R-CUR-007; [formats/ansible.md](formats/ansible.md) R-ANS-047. Since
[Q-ANS-169](formats/ansible.md#q-ans-169--the-tab-upstream-names-a-role-by-its-owner-and-name-and-the-rules-keep-its-id)
the answer carries `owner.name` as its display name and the Galaxy's description as it is.

### Q-CUR-294 · A gated model is shown by its head where its refs are refused

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built:
`ErrDocumentRefused` ([catalogue.go](../../internal/mirror/discover/catalogue.go)), wrapped by
[catalogue_upstream.go](../../internal/formathost/catalogue_upstream.go); `Package` of
[catalogue.go](../../internal/formats/huggingface/catalogue.go).

Context: `meta-llama/Llama-3.2-1B` answered `502`: the model's info answers without an account, its refs answer `401` to an account
that has not accepted its terms.

| Option | For | Against |
|---|---|---|
| (a) The model is answered with the head commit its info names, as its one version, where the refs are refused (chosen) | The person sees the model and its newest state; a download still needs the account the gate asks for ([Q-HF-15](formats/huggingface.md#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account)) | Branches and tags are not listed until the account accepts |
| (b) `502` as before | — | The model looks broken |

**Choice:** (a). **Applied in the spec:** R-CUR-007; [formats/huggingface.md](formats/huggingface.md).

### Q-CUR-295 · A name typed in another case finds the package of the case the ecosystem uses

Status: **Decided by the development agent on 2026-12-18** (package LOOKUP-AUDIT) — it stands until the owner objects. Built: `Package` of
npm ([catalogue.go](../../internal/formats/npm/catalogue.go)), `catalogueRows` of Helm, `Package` of Hugging Face.

Context: `React` and `Prometheus` answered `404`; `qwen/qwen2.5-0.5b-instruct` was found and named in the case typed.

| Option | For | Against |
|---|---|---|
| (a) A name not found is asked once more in lower case where the ecosystem names packages so (npm since 2017, Helm's charts); the Hub's answer names the model in its own case (chosen) | A name as a site's heading shows it finds the package; an old npm name of capitals (`JSONStream`) is still found as typed | One request more for a name in capitals that is nowhere |
| (b) Lower every name first | One request | Misses npm's old names in capitals |

**Choice:** (a). PyPI, Cargo, OCI, Terraform and the Galaxy fold case as before. **Applied in the spec:** R-CUR-007.

### Q-CUR-296 · A Helm remote that stores no index reads the upstream's index once and keeps it parsed

Status: **Decided by the development agent on 2026-12-19** (package HELM-INDEX) — it stands until the owner objects. Built: the keeper of
[kept.go](../../internal/remotecuration/catalogue/kept.go), `Kept` of [catalogue_upstream.go](../../internal/formathost/catalogue_upstream.go)
with the validators of `proxy.Get`, `discover.Keeping` of [kept.go](../../internal/mirror/discover/kept.go), Helm's `source` and
`keptIndex` of [catalogue_index.go](../../internal/formats/helm/catalogue_index.go).

Context: on a Helm remote no client had read through, each lookup of another chart, or of the same one after the period, fetched the
whole index ([H-4261](../security/remote-curation.md#h-4261--a-helm-index-the-catalogue-cannot-keep-is-read-whole-at-each-call)), and
the search found nothing (H-4259): the owner's first try of a remote found nothing he searched for (2026-12-18). prometheus-community's
index was 7,004,706 bytes on 2026-12-19; its parse took 273 ms and allocated 137 MB, its kept form counts 2,979,520 bytes, a search over
that form takes 0.6 ms, and the upstream answers `ETag` and `Last-Modified` and a conditional request `304` (measured on 2026-12-19).

| Option | For | Against |
|---|---|---|
| (a) The lookup and the search fill the remote's index as a client's `helm repo update` does, and read its rows | One path, the fill's revalidation; the index is what every client reads | A `GET` through the session cookie would populate, which R-AUTHZ-008 refuses ([Q-CUR-13](#q-cur-13--the-catalogue-stores-nothing-in-the-cache)); a reader without the populate check would renew the index every client is served, and a screen's read never fills what the remote does not store (Q-REPO-626) |
| (b) The catalogue keeps an upstream's document parsed per replica, revalidated with its `ETag` and `Last-Modified` after the period, shared by the lookup and the search, storing nothing (chosen) | Closes both gaps without a populate; an unchanged index costs one request and no body; the keeper is the engine's, so another format whose catalogue reads a whole document can use it | A replica keeps up to `cache_bytes` more; each replica reads the index once |
| (c) A **Read the index** act, as Debian's ([Q-CUR-270](#q-cur-270--read-the-index-is-a-row-of-the-download-queue-charged-to-who-starts-it-parsed-in-its-run)) | An explicit `POST` may populate | One step more before a first try finds anything |

**Choice:** (b). R-CUR-008's reason holds for the index: the catalogue is a `GET` a link can make a browser send, and a refreshed index
advertises versions, which counts as populating (R-AUTHZ-008). A remote that stores its index is read from its rows as before, so what
the catalogue shows equals what clients get. A call the search guard withholds is lent no keeper: it answers from what the repository
holds, never from a form of the upstream's answer. Closes H-4259; H-4261 narrowed to what cannot be kept or revalidated. **Applied in the
spec:** R-CUR-007, R-CUR-008; [formats/helm.md](formats/helm.md) R-HELM-014.

### Q-CUR-297 · A first lookup on a remote whose indexes Quader reads reads the index it needs

Status: **Decided by the development agent on 2026-12-19** (package INDEX-ON-DEMAND) — it stands until the owner objects. Built:
`PackageInfo.UnreadIndexes` ([catalogue.go](../../internal/mirror/discover/catalogue.go); one level until Q-CUR-9860), the extension `index` of `notIndexed` and the
miss that is never kept (`readsSoon`) in the engine ([catalogue.go](../../internal/remotecuration/catalogue/catalogue.go)),
`formats.IndexReader` of RPM ([read_index.go](../../internal/formats/rpm/read_index.go), `ReadRemoteRoot` of
[remote_parse.go](../../internal/formatdata/rpm/remote_parse.go)) and apk ([read_index.go](../../internal/formats/apk/read_index.go)),
`readFirstIndex` and the view's first read ([upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts)).

Context: the owner, 2026-12-18: "Jedes mal wenn ich auf irgendeinen remote gehe und ihn das erste mal ausprobieren möchte, sagt er mir,
er kann nicht finden wonach ich suche. Wieso bekommst du eine solche Suche nicht so umgesetzt, dass sie einfach funktioniert." After
[Q-CUR-287](#q-cur-287--where-the-upstream-looks-no-name-up-a-miss-says-what-quader-read) a fresh Debian, RPM or apk remote answered
every lookup `404 catalogue_not_indexed` with `indexesRead` false: true, but nothing found. The lookup and the search are `GET`s that a
browser sends with the session cookie, and the session cookie never makes a remote fill ([authorization.md](authorization.md)
R-AUTHZ-008), so that a page of another site cannot make a browser fill what the remote does not store
([repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-626); an index read counts as a fill. Measured on 2026-12-19 through
a local instance, a first read of the preset's default level: Debian's `stable` (`main`, `amd64`, `all`, `Translation-en`) 3 files,
20,699,584 bytes, 13.3 s; Rocky's `10/BaseOS/x86_64/os` 1 root, 10,330,259 bytes, 3.1 s; Alpine's `latest-stable/main/x86_64` 1 index,
538,976 bytes, 0.4 s.

| Option | For | Against |
|---|---|---|
| (a) The lookup's `GET` starts the read itself | One request; an API client finds the package too | A `GET` with the session cookie would fill, which R-AUTHZ-008 refuses: a link, a prefetch or an image of another site would make a browser start a read of up to 20 MB |
| (b) The lookup reads the upstream's index itself and stores nothing: a scan for the one name per lookup, or a parsed form kept per replica in the catalogue's cache and revalidated after its period, as Helm's index is ([Q-CUR-296](#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed)) | No queue and no charge; an API client finds the package too | Still a `GET` that makes the upstream send megabytes, at each replica. A level's index is several documents verified against the remote's keys (a suite's release and a `Packages` per component and architecture, a root's `repomd.xml` and primary), which the stored index Debian's search and a client's install read already (R-DEB-036); a kept form would be a second copy of up to 20 MB per remote and replica in a cache of `proxy.catalogue.cache_bytes` (32 MiB) |
| (c) The lookup names the level (`index`). A lookup the person asks with the tab's field starts **Read the index** of that level at once; one opened from an address offers it as a button; the screen follows the row in place and asks the lookup again when it is done (chosen) | The read stays the explicit `POST` with its CSRF token, its right and its charge (Q-CUR-270), the act R-AUTHZ-008 lets populate; no page of another site can submit the field, and an address opened from a link starts nothing, so Q-REPO-626 holds; the server adds only the level's name; an API client reads the same `index` and starts the same row | Two requests; a lookup opened from a link takes a click; a reader without the right still waits for a client |
| (d) Keep the sentence; the person clicks Read the index at a level | Nothing to build | RPM and apk have no levels to click on; the owner's "einfach funktioniert" is not met |

**Choice:** (c). **Rationale:** R-AUTHZ-008 decides it: a `GET` with the session cookie never fills, which rules out (a) and (b), and
a `POST` with the CSRF token, started by the person, may; Q-REPO-626 decides where the screen stops, as an address opened from a link is
a read a page of another site can cause, so it is offered, not started. The engine's answer carries `index` only while no index of the
upstream is read and the format names a level ([Q-CUR-298](#q-cur-298--a-first-read-takes-the-level-the-remote-names-first)); a miss of
a format that answers from its indexes is never kept in the catalogue's cache, so the lookup after the read finds the package. The view
starts the read once per name and level: a `409 already_queued` (another person's or another tab's read of the same level) is followed
as its own row, a refusal stands as the failure's notice with **Try again**, a row that fails says the sentence of its code beside the
lookup's and offers the read again as the button, without starting it by itself. RPM and apk gain the `formats.IndexReader` Debian has:
RPM's level is a root, its run takes the root's snapshot (`repomd.xml` and its signature, verified against `rpm.upstreamKeys`) and parses
the primary in the run, a parse that removes stored mismatches handed to the job `rpm-remote-parse`; apk's level is a directory, its run
reads the directory's index as `apk update` does, and the fill verifies it and writes its rows. A second read revalidates the index
document, as `apt update`, `dnf makecache` and `apk update` do, and parses nothing anew while it did not change. The bound of what a
lookup now makes Quader fetch is on the security page
([../security/remote-curation.md](../security/remote-curation.md#who-can-make-quader-download-how-much)).

**Applied in the spec:** R-CUR-007, R-CUR-008, R-CUR-009, R-CUR-010; [formats/debian.md](formats/debian.md) R-DEB-036,
[formats/rpm.md](formats/rpm.md) R-RPM-016, [formats/alpine.md](formats/alpine.md) R-APK-017; [api-and-ui.md](api-and-ui.md) Q-UI-2391;
[decisions.md](../decisions.md) ADR-755 (the contract's new field). **Revised by** [Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name): the miss names the next unread level
also once an index is read, and a failed read answers `409` within the hour.

### Q-CUR-298 · A first read takes the level the remote names first

Status: **Decided by the development agent on 2026-12-19** (package INDEX-ON-DEMAND) — it stands until the owner objects. Built:
`firstIndex` of Debian ([read_index.go](../../internal/formats/deb/read_index.go)), RPM
([read_index.go](../../internal/formats/rpm/read_index.go)) and apk ([read_index.go](../../internal/formats/apk/read_index.go)).

Context: an archive has many suites, components and architectures, an RPM tree many roots (Rocky's 10 has BaseOS, AppStream, CRB and
more, each per architecture), an Alpine tree a directory per branch, repository and architecture. Reading all of them for one lookup
would fetch an index per level, each up to megabytes; the person has not said which.

| Option | For | Against |
|---|---|---|
| (a) One level: the one the remote's settings name first, else the one its preset's connection test probes, else the format's default; others on demand (chosen) | One index per remote, the one a client of the preset's default reads first; the person's own choice (`deb.mirror.suites`, `apk.directories`) wins | A package of another level is not found by the first read |
| (b) Every level the upstream lists | Finds every package | An index per level for one lookup; an RPM or apk tree lists no levels |
| (c) Ask the person which | Exact | A question in the plain path (CLAUDE.md "simple by default") |

**Choice:** (a), per format:

| Format | The first level | Others |
|---|---|---|
| Debian | the first of `deb.mirror.suites`; else Debian's `stable`, its security archive's `stable-security`, Ubuntu's LTS release (`noble`, `noble-security`, the ports `noble`); an archive of no preset without mirror suites names none, as its suites are not listed. The suite's read takes `deb.mirror`'s components and architectures (by default `main`, `amd64`, with `all` and `Translation-en`) | **Read the index** of the tab at any suite, component or architecture (Q-CUR-270), a client's `apt update` |
| RPM | the root of the preset's probe (Rocky and Alma `10/BaseOS/x86_64/os`, CentOS Stream `10-stream/BaseOS/x86_64/os`, Fedora `development/rawhide/Everything/x86_64/os`, EPEL `10/Everything/x86_64`, openSUSE `tumbleweed/repo/oss`); a URL of no preset is a root itself, the level `.` ([Q-CUR-302](#q-cur-302--a-url-of-no-preset-names-its-top-as-a-root)) | the preset's other roots, one after the other ([Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name), [formats/rpm.md](formats/rpm.md) Q-RPM-101); **Read the index** beside a root of the tab, or of any other root by its path (Q-UI-20610); a client's `dnf makecache` |
| apk | the first of `apk.directories`; else the directory of the preset's probe (OpenWrt `releases/25.12.6/packages/x86_64/base`), else Alpine's `latest-stable/main/x86_64` | the other directories so named, one after the other (Q-CUR-301, [formats/alpine.md](formats/alpine.md) Q-APK-77); **Read the index** beside a directory of the tab, or of any other directory by its path (Q-UI-20610); a client's `apk update` |

A lookup after a read that did not list the name says which index was read for it and that another level may list it
(Q-UI-2391). **Applied in the spec:** R-CUR-007, R-CUR-010; the format pages of Q-CUR-297. The levels after the first: [Q-CUR-301](#q-cur-301--a-lookup-reads-the-remotes-levels-one-after-the-other-until-one-lists-the-name);
a level the remote does not name: Q-UI-20610 of [api-and-ui.md](api-and-ui.md).

### Q-CUR-301 · A lookup reads the remote's levels one after the other until one lists the name

Status: **Decided by the development agent on 2026-12-19** (package LOOKUP-ROOTS) — it stands until the owner objects. Built:
`PackageInfo.UnreadIndexes` ([catalogue.go](../../internal/mirror/discover/catalogue.go)); `unreadIndexes`, `indexRoots` and `presetIndexRoots` of
RPM ([read_index.go](../../internal/formats/rpm/read_index.go)), `unreadIndexes` and `indexDirs` of apk
([read_index.go](../../internal/formats/apk/read_index.go)); `IndexFailureHold` and `IndexFailedError` of the queue
([queue.go](../../internal/remotecuration/queue/queue.go), `add` of [service.go](../../internal/remotecuration/queue/service.go)); the
body's `again` ([remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go)). Tests:
`TestR_CUR_007_AnRPMMissNamesTheNextRootNotRead`, `TestR_CUR_007_AnApkMissNamesTheNextDirectoryNotRead`,
`TestR_CUR_011_AReadOfTheIndexThatFailedAnswersTheNextStartForAnHour`, `TestR_CUR_011_AReadOfTheIndexThatFailedLatelyAnswers409WithItsRow`.

Context: [Q-CUR-298](#q-cur-298--a-first-read-takes-the-level-the-remote-names-first) reads one level. A package of another one stayed
unfound: on Rocky 10, `git`, `nginx` and `vim-enhanced` are AppStream's, not BaseOS's; on Alpine, `neovim` and `ripgrep` are `community`'s
(one fetch of each index, 2026-12-19). The roots' primaries, compressed, measured that day from each `repomd.xml`:

| Preset | Levels in order | Bytes of each (compressed) | Together |
|---|---|---|---|
| Rocky 10 | BaseOS, AppStream, CRB, extras | 10,330,259 · 1,800,207 · 438,831 · 6,362 | 12,575,659 |
| Alma 10 | BaseOS, AppStream, CRB, extras | 16,623,936 · 1,846,092 · 422,949 · 9,037 | 18,902,014 |
| CentOS Stream 10 | BaseOS, AppStream, CRB | 3,073,991 · 2,478,825 · 614,463 | 6,167,279 |
| openSUSE Tumbleweed | oss, non-oss, update | 17,504,293 · 19,638 · 90,611 | 17,614,542 |
| Alpine (latest-stable, x86_64) | main, community | 538,976 · 2,513,464 | 3,052,440 |
| OpenWrt 25.12.6 (x86_64) | base, luci, packages, routing, telephony, video, the target's packages | 110,934 · 382,752 · 747,815 · 11,811 · 112,592 · 11,698 · 14,982 | 1,392,584 |

Fedora rawhide (16,301,442) and EPEL 10 (4,608,607) are one root each.

| Option | For | Against |
|---|---|---|
| (a) A miss names the next level the remote names whose index is not read; the view reads it and asks again, until a level lists the name or every one is read (chosen) | A package of the first level costs what it cost; each read stays one act, one row, one charge; the view says which level it reads | A package of the fourth root waits for four reads in a row |
| (b) A miss names every unread level; the view starts them all | Faster for a package of a later level | Every first lookup reads every level: Alma's 18.9 MB for a package of BaseOS |
| (c) One row reads every named level | One row | One charge hides which level was read; one failed level fails the rest |

**Choice:** (a). The order is the remote's: `apk.directories`, else the preset's ([formats/rpm.md](formats/rpm.md) Q-RPM-101,
[formats/alpine.md](formats/alpine.md) Q-APK-77), else the format's default. A level counts as read once its index is parsed or held
(RPM: a root the upstream does not serve counts as read until its recheck, Q-RPM-70), so a later miss names the next one and a miss
after the last names none: the sentences of Q-CUR-287 follow. A lookup asked again later reads no level twice.

**A read that failed** holds its level for `IndexFailureHold`, one hour from the failure: another start of the same level answers
`409 index_read_failed` with the failed row (`download`), its `retryAt` and `Retry-After`, as `409 already_queued` answers a waiting
one, so neither a lookup nor a reload fetches it again. `"again": true` in the body starts it at once: the screen's **Try again**, the
person's own act, allowed to whoever may start the read and charged as a start; a lookup never sends it. One hour is the period after
which an upstream that answered `404` or a key that did not verify is worth asking again without anyone's act; a shorter one brings back
H-4265's repeated fetches, a longer one leaves an upstream fixed meanwhile unread for longer than a person waits for a lookup. The
levels after it are not held: a lookup passes the failed one over and names it ([Q-CUR-9860](#q-cur-9860--a-lookup-passes-over-a-level-whose-read-failed-lately-and-names-it)).

```mermaid
sequenceDiagram
  participant V as View (may populate)
  participant A as API
  V->>A: GET …/upstream/package?name=nginx
  A-->>V: 404 catalogue_not_indexed, index 10/BaseOS/x86_64/os
  V->>A: POST …/downloads {level: index, section: 10/BaseOS/x86_64/os}
  Note over V: the row is done
  V->>A: GET …/upstream/package?name=nginx
  A-->>V: 404 catalogue_not_indexed, indexesRead, index 10/AppStream/x86_64/os
  V->>A: POST …/downloads {level: index, section: 10/AppStream/x86_64/os}
  Note over V: the row is done
  V->>A: GET …/upstream/package?name=nginx
  A-->>V: 200 nginx
```

**Applied in the spec:** R-CUR-007, R-CUR-010; [formats/rpm.md](formats/rpm.md) R-RPM-016, [formats/alpine.md](formats/alpine.md)
R-APK-017; [api-and-ui.md](api-and-ui.md) Q-UI-2394; [decisions.md](../decisions.md) ADR-760. Narrows
[H-4265](../security/remote-curation.md#h-4265--a-failed-read-of-the-index-is-fetched-again-by-try-again-or-by-a-lookup-after-an-hour).

### Q-CUR-302 · A URL of no preset names its top as a root

Status: **Decided by the development agent on 2026-12-19** (package LOOKUP-ROOTS) — it stands until the owner objects. Built: `namedRoots`
of [read_index.go](../../internal/formats/rpm/read_index.go), `namedDirs` of [read_index.go](../../internal/formats/apk/read_index.go).

Context: an RPM remote's URL is a root or the top of a tree above its roots (`…/pub/rocky/` above `10/BaseOS/x86_64/os`); the
connection test takes both. An RPM or apk tree lists no roots or directories Quader can read: its pages are a server's HTML listing.

| Option | For | Against |
|---|---|---|
| (a) RPM: the URL's top, `.`, is the one level named; its read fails with the upstream's `404` where the top holds no `repodata/`, and says so; a root a client reads through the remote is listed then. apk: Alpine's directories (chosen) | Right for a URL that is a root, the common case of a URL of no preset (a vendor's repository); nothing guessed | A tree's top above its roots finds nothing until a client read a root |
| (b) Read the server's HTML listing for folders that hold `repodata/` | Finds the roots | A listing has no standard form; a walk of a tree's folders is many requests per lookup |
| (c) The connection test refuses a URL that is no root | One meaning | A remote over a whole tree, which a client's several `baseurl`s read, could not be created |

**Choice:** (a). An apk URL of no preset names Alpine's `latest-stable/main/x86_64` and `latest-stable/community/x86_64`, the paths an
Alpine mirror has; `apk.directories` names others.

### Q-CUR-303 · A sync is edited in the dialog that set it up

Status: **Decided by the owner on 2026-12-20.** Their question: "Warum kann ich bei einer aktuell gehaltenen Version die Regel im
Nachhinein nicht noch einmal anpassen (edit) ? Es löschen und neu angelegen zu müssen finde ich nicht gut." Their answer to the three
options: "Ja, bitte den Bearbeiten-Dialog mit Vorschau so bauen". The details under the table are the development agent's and stand until
the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The dialog that sets a sync up, filled with its values, with its preview (chosen) | One dialog to know; the person sees what the new bounds would fetch before they save | The dialog has two modes |
| (b) A small form in the sync's row, without a preview | Quick | The bounds are changed without seeing what they fetch |
| (c) The dialog over a removal and a new sync | No new operation | The sync loses its runs, its pause, who set it up and when |

**Choice:** (a).

- **A `PUT` with `If-Match`.** The sync has a `revision` (migration 00324), so nobody writes over what somebody else changed meanwhile;
  a pause and a resume raise it, a run does not. Told of a newer one, the dialog says so in a sentence and saves nothing.
- **Bounds equal to the stored ones change nothing:** no event, no run. The dialog's button stays disabled until a bound differs.
- **The run that follows is a person's**, as the set-up's first run: the table of R-CUR-027.
- **The installation's limits are the ceiling, not the stored value:** the list of the syncs answers them (`limits`), since the preview
  refuses a bound above a limit lowered after the sync was set up. That bound is refused at its field.
- **The event names the bounds before and after,** `remote.sync.updated` with `before` and `after`, as the catalogue's other changes.

**Applied in the spec:** R-CUR-018, R-CUR-019, R-CUR-027, Q-CUR-248. Code: `EditSync` in
[sync.go](../../internal/remotecuration/queue/sync.go), `UpdateRemoteDownloadSync` in
[download_syncs_api.go](../../internal/api/v1/download_syncs_api.go), `SyncEdit` in
[download-preview-dialog.ts](../../web/src/app/features/repositories/upstream/download-preview-dialog.ts), `change` in
[download-syncs.ts](../../web/src/app/features/repositories/downloads/download-syncs.ts).

### Q-CUR-304 · A new download leaves pre-releases out unless the person takes them in

Status: **Decided by the owner on 2026-12-20**, with a picture of the ticked box **Include pre-releases** of the preview: "Soll default aus
sein".

Context: a bulk download and a sync took pre-releases by default (R-CUR-010). What counted as one was the flag of the upstream
catalogue's versions, which npm, NuGet, OCI, Ansible Galaxy, RubyGems and Dart set; a Maven, PyPI, Cargo, Composer, Helm, Go or Terraform
remote's pre-releases were downloaded whatever the box said.

| Option | For | Against |
|---|---|---|
| (a) `includePrereleases` is `false` for a request without it, made by the server for the dialog, the API and every other caller alike; the format's view adapter says what a pre-release is; the preview counts what is left out (chosen) | One default, one rule per format, the one its lists and exposure rules follow; a zero explains itself | A package that has published only pre-releases downloads nothing until the box is ticked |
| (b) The dialog alone sends `false` | No change of the API | Two defaults that differ |

**Choice:** (a). The screen says under the box how many it leaves out ("Leaves out 12 pre-releases."), and under a count of 0 that only
pre-releases lie within the bounds. It is the default of a new download alone: a stored sync keeps its value, and **Start again** its
bulk's. Two neighbours stay as they are: the mirror's **Include prerelease versions** (`remote.mirror.includePrereleases`, true), a
setting of its own the owner did not name, and an allow with **Download every version into the cache now**, whose words name every
version and which offers no box. **Applied in the spec:** R-CUR-010, R-CUR-027. Code: `parseDownloadRequest`, `versionOrder` and
`previewPackage` in [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `Picker` in
[range.go](../../internal/remotecuration/queue/range.go), `rangeOrder` in
[background_download.go](../../internal/formathost/background_download.go).

### Q-CUR-305 · A version's size is a column, and its download a button at the row's end

Status: **Decided by the owner on 2026-12-20** (package OLL-FACTS), his words about the tags of `library/muse-glimmer-1.5`: "'In den Cache
laden' ist für mich nicht klar genug als Button erkennbar. Außerdem hätte ich es lieber als kleinen Download Button ganz rechts mit dem
tooltip 'In den Cache laden'." and "Mir fehlt eine Spalte für den ungefähren Speicherplatz der Artefakte. Obwohl, das hast du ja unter den
Artefaktnamen geschrieben, ich glaube das ist nicht der richtige Ort dafür." Revises
[Q-CUR-157](#q-cur-157--a-packages-versions-are-three-columns-the-facts-under-the-version-the-rule-under-the-delivery-the-verdicts-under-the-cache)
and [Q-CUR-201](#q-cur-201--a-versions-acts-stand-where-their-state-stands), for every format. The details below are the development
agent's.

| What the row knows | The column **Size** |
|---|---|
| The exact size | "17.1 GiB" |
| A size the upstream rounded ([Q-OLL-73](formats/ollama.md#q-oll-73--a-lookup-says-each-tags-size-and-formats-from-the-most-exact-place-it-read)) | "about 18 GiB" |
| A model tag with a build per format | what one client pulls, "17.1 – 18.2 GiB"; under it what Quader's own download stores, "together 35.3 GiB"; each build in the tooltip |
| npm's unpacked size | the size, "unpacked" under it |
| Nothing | a dash; "The upstream does not tell the size." as its tooltip and for a screen reader |
| A cloud model, a manifest the reader refuses | a dash; the row's sentence stands under the version |

| Where the download stands | For | Against |
|---|---|---|
| **(a) An icon button with a frame in a last column without a heading; Discard stays a word beside "Stored for examination" (chosen)** | Seen as a button without hovering, in one place in every row, as the owner asked; a word that removes something is not hidden behind an icon | The two acts of the cache stand in two places |
| (b) Discard an icon button in the last column too | One place for both | A button that stores and one that removes at the same spot of neighbouring rows |

**Choice:** (a). The column exists for whoever decides, and for a reader who may fill the repository where a version listed is delivered; a row without a
download leaves it empty. The list stays a table at 1,024 px
in a row of the results: its cells keep 6 px each side instead of 16, none before the size and the button (measured 2026-12-20, German,
npm, 673 px of room: 773 needed with 16 px, a reader's list with a range 689 with 8 px; now 648 and 665). Below 1,024 px the rows are cards, the button at the card's end. **Applied in the spec:** R-CUR-018, R-CUR-024;
[api-and-ui.md](api-and-ui.md) R-UI-163, Q-UI-2426, Q-UI-2427. Code:
[version-facts.ts](../../web/src/app/features/repositories/upstream/version-facts.ts) (`sizeCell`),
[upstream-package.html](../../web/src/app/features/repositories/upstream/upstream-package.html), `downloadAct` of
[upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts). Tested by `remote-upstream.spec.ts`.

### Q-CUR-306 · A failed download shows in its version's row for a day

Status: **Decided by the development agent on 2026-12-20** (package OLL-FACTS) — selected from the options below; it stands until the owner
objects. **Built:** `RemoteDownloadFailed` of
[remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql), `Service.Failed` of
[service.go](../../internal/remotecuration/queue/service.go), `failed` of `UpstreamVersion` in [openapi.yaml](../../api/openapi.yaml).

Context: after a download failed, its row said **Not stored**, as if nobody had tried; why stood on the tab **Downloads** alone.

| Option | For | Against |
|---|---|---|
| **(a) The newest failed download of the last 24 hours, where the version is not stored and nothing waits or runs (chosen)** | Whoever started it sees it where they started it | A failure older than a day is found on **Downloads** alone |
| (b) Every failed download the queue keeps | Nothing is missed | A version stored and evicted since reads as failed for as long as its row is kept |
| (c) **Not stored** as before | Nothing to build | The row hides what the person needs |

**Choice:** (a). The column **Cache** says **Failed** and why in the sentence the tab **Downloads** says of the row (since DL-WHY-9 from
the same facts, [Q-CUR-331](#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)), a link to the
package's rows on **Downloads**, which hold the whole cause; the download button stays and tries again. A reader sees no failure of a download a request started, as on
**Downloads**. **Applied in the spec:** R-CUR-009, R-CUR-018. Tested by `TestR_CUR_024_AFailedDownloadIsToldForADay` (unit, microseconds),
a subtest of `TestR_CUR_011_AFailure…` (integration, area `npm`) and `remote-upstream.spec.ts`.

### Q-CUR-299 · A list the budget stops is answered in part and read on where it stopped

Status: **Decided by the development agent on 2026-12-19** (package OCI-PAGES) — selected from the options below; it stands until the
owner objects. **Built:** `Gathered`, `GatherStep`, `Gathering` and `Keeper.Gather` of [kept.go](../../internal/mirror/discover/kept.go),
`Gather` of the keeper ([kept.go](../../internal/remotecuration/catalogue/kept.go)), `Gathered` of
[catalogue_upstream.go](../../internal/formathost/catalogue_upstream.go), `PackageInfo.Partial` and its page never cached (`readsSoon`),
`Versions`' `429` for a part ([catalogue.go](../../internal/remotecuration/catalogue/catalogue.go)), `partial` of `UpstreamPackage` in
[openapi.yaml](../../api/openapi.yaml), the view's line (Q-UI-2392 of [api-and-ui.md](api-and-ui.md)).

Context: a lookup of an image with thousands of tags answered `429 catalogue_budget_exhausted` at every try (ghcr.io's
`sigstore/cosign/cosign`, 2026-12-19): the tags list took more requests than the person's budget of 30 a minute, each try started at the
first page again, and the person had typed one name. The owner, 2026-12-18: a first lookup must just work.

```mermaid
flowchart LR
  L[lookup] --> K{kept whole,<br/>within cache_ttl?}
  K -- yes --> W[the whole list]
  K -- no --> S["read on from the kept part<br/>(none: the first page)"]
  S -- whole --> W
  S -- "budget, rate limit, time" --> P["the part, partial: true<br/>kept; the view asks again"]
  P --> L
```

| Option | For | Against |
|---|---|---|
| (a) Answer `429` until a call reads the whole list | Simple | Never answers where the list needs more than a minute's budget; each retry reads the same first pages |
| (b) Count a lookup's pages as one unit of the budget | One act, one unit | The budget bounds what reaches the upstream: a lookup of a list of 100 pages would send 100 requests on one unit, per person and replica |
| **(c) Keep the part a stopped read gathered, answer it marked `partial`, and read on from it at the next call (chosen)** | Each call adds what the budget allows and no page is read twice; the person sees what is read at once and the view completes it by itself; the budget keeps its meaning | A part in the order of what was read: ghcr.io lists in no order, so its newest versions may come last; a call that needs the whole list must refuse a part |

**Choice:** (c). A read that stops before its first page still answers the `429`: nothing was read. A part is never a page of the cache,
and `Versions` (a bulk's count, the check of an allow) answers `429` with a `Retry-After` of 10 s for it, so no decision is taken on a
part. The kept part counts against `cache_bytes` as a kept document does, the same bound and order. **Applied in the spec:** R-CUR-008,
[formats/oci.md](formats/oci.md) R-OCI-038. Tested by `TestR_CUR_008_AGatheredListIsKeptAndReadOnWhereItStopped`,
`TestR_CUR_008_APartOfAListIsNeverCachedAndStandsForNoWholeList` (unit, `internal/remotecuration/catalogue`, microseconds, no data) and
`TestR_CUR_008_AReadTheBudgetStopsAnswersWhatItReadAndReadsOn` (unit, `internal/formats/oci`, milliseconds, 1 KB). A list whose part
outgrows a quarter of `cache_bytes`: [H-4272](../security/remote-curation.md#h-4272--a-list-above-a-quarter-of-the-catalogues-bytes-is-read-from-its-first-page-at-each-call).

### Q-CUR-200 · A switch shows the decision and writes a rule only where it departs from what is inherited

Status: **Decided by the owner on 2026-11-25 (working paper W-28, d1 = b)**, the development agent's favourite of three.

Context: the owner wants to switch a package and a version between allowed and blocked, and asked what happens when the delivery mode
is changed later (W-28). A switch can store the state it shows, or only the exceptions of the mode; the mode then decides everything no
rule names, and a change of the mode changes what such a package delivers.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The rules stay the exceptions of the mode; the mode's change says nothing | A switch writes where it departs, removes where it equals | Few rules; one decision table | A change to `onlyAllowed` refuses every stored package no rule allows, unannounced |
| (b) As (a), and a change to `onlyAllowed` offers, checked, to allow the stored packages the mode decides before it is saved (chosen) | `delivery-rules/summary`, `delivery-rules/allow-stored`, a dialog | What is delivered stays delivered on request; the rules stay exceptions | Up to `max_rules` rules written at once (R-CUR-025) |
| (c) A stored state per package at its first fetch; the mode only for packages not seen | A rule written in the fill's transaction | A switch always means the stored state | Every first fetch writes a rule and rebuilds every replica's snapshot; R-CUR-003's "a remote without rules pays nothing" ends; the snapshot grows with the cache |

**Choice:** (b), the owner's. **Applied in the spec:** R-CUR-024, R-CUR-025. Code:
[switch.go](../../internal/remotecuration/rules/store/switch.go), [rules.go](../../internal/remotecuration/rules/rules.go)
(`Inherited`, `Level`, `LevelInherited`, `ModeDecides`).

### Q-CUR-201 · A version's acts stand where their state stands

Status: **Decided by the owner on 2026-11-25** (working paper W-28), his words about the three buttons at an opened package: "einfach
hingeknallt, sieht scheiße aus"; "diese Toggel gehört separiert vom Download-Button. Lass uns mal versuchen diesen Toggel auf die Rechte
Seite zu bringen und einzelne Versionen brauchen dann natürlich auch den Toggel […] Das drei-punkt-menü bei einzelnen Versionen lösen wir
dazu auf."

**Choice:** the package's switch at the right of the opened package's head, **Download every version…** at the left; a version's switch
in the column **Delivery** beside its badge; the cache's one act (**Download**, **Download for examination**, **Discard**) in the column
**Cache** on its state's line; a reader's **Request** under **Delivery**. No action column, no row menu, and the head's **Allow every
version**, **Block every version**, **Remove the allow** and **Remove the block** go. A closed package row of the results holds the
package's switch in its column **State**. **Revised by
[Q-CUR-305](#q-cur-305--a-versions-size-is-a-column-and-its-download-a-button-at-the-rows-end) (the owner, 2026-12-20):** the two downloads
are an icon button in a last column; **Discard** stays beside its state. Supersedes
[Q-CUR-152](#q-cur-152--a-versions-acts-are-a-word-for-a-reader-and-a-menu-for-those-who-decide-the-rule-is-a-column-the-verdicts-a-word-or-a-link),
revises [Q-CUR-157](#q-cur-157--a-packages-versions-are-three-columns-the-facts-under-the-version-the-rule-under-the-delivery-the-verdicts-under-the-cache).
**Applied in the spec:** R-CUR-018, R-CUR-024; [api-and-ui.md](api-and-ui.md) R-UI-163. Code:
[upstream-package.html](../../web/src/app/features/repositories/upstream/upstream-package.html),
[remote-upstream.html](../../web/src/app/features/repositories/upstream/remote-upstream.html).

### Q-CUR-202 · The switch is one operation of the server

Status: **Decided by the development agent on 2026-11-25** — selected from the options below while building W-28's switches; it stands until the
owner objects.

Context: what a subject inherits is known only against the rules as stored; the screen's copy can lag the snapshot, and a second person
can decide meanwhile.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `POST delivery-rules/switch` decides against the stored rules and the stored mode in its transaction, under the revision's row lock (chosen) | One operation | One write, one revision; two deciders are ordered by the lock; the mode a replica has not read yet does not decide | A fourth write operation beside put, delete and check |
| (b) The screen computes the inherited state and calls put or delete | No new operation | — | Two writes; a stale snapshot; a race with a second decider |
| (c) Put only | No new operation | — | Rules pile up, against Q-CUR-200 |

**Choice:** (a). The lock is `DeliveryRulesRaiseRevisionMode`, which reads `remote.delivery.mode` from the document under the row lock
that every rule write takes. A switch to the state its subject has already, with no rule to remove, records nothing and tells no replica.
**Rationale:** the development agent would revisit it if a client of the API needs the switch's decision without writing (it reads
`check`). **Applied in the spec:** R-CUR-024; [api/openapi.yaml](../../api/openapi.yaml) `switchDeliveryRule`.

### Q-CUR-203 · The package's switch asks Keep or Reset when its versions have rules

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ask: their settings are kept unless the check box **Reset them: every version follows the package** is ticked, which removes the version rules in the same transaction (chosen) | The confirmation's shape "choice" (`Confirm` with `choice`, not ticked) | Nothing a decider set is lost unasked; one click resets | A dialog on a package with version rules |
| (b) Always reset | — | One click | A blocked version comes back delivered unasked |
| (c) Always keep | — | One click | A package's switch that does not change what its versions show |

**Choice:** (a); without version rules nothing is asked (`versionRules` of the catalogue counts them). The planned two words **Keep their
settings** and **Reset them** became one check box of the shared confirmation, whose one action and **Cancel** every confirmation has; a
dialog of two equal answers would be a shape of its own. **Rationale:** the development agent would revisit it if a decider resets in
most cases. **Applied in the spec:** R-CUR-024.

### Q-CUR-204 · A change to onlyAllowed offers the stored packages the mode decides; the server writes them before the mode

Status: **Decided by the development agent on 2026-11-25** — selected from the options below, under the owner's d1 = b; it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `allow-stored` first, then the mode's `PATCH` (chosen) | Two calls of the screen | No client is refused between them (the allows are redundant under `allExceptBlocked`); the server reads the names in its transaction | A failed `PATCH` leaves redundant allows, which change nothing |
| (b) The screen posts the names in pages | Up to 50 calls | — | A stale list; many calls |
| (c) The mode and the rules in one transaction | The rules' store inside `repository.Service.Patch` | One write | Two deciders in one call; the configuration's writer may not write rules (Q-CUR-206) |

**Choice:** (a). The stored packages are the repository's `packages` rows (in mode `allExceptBlocked` it delivers the whole upstream,
and only what it stores is a finite list), folded by the format's name rule. **Rationale:** the development agent would revisit (c) if
a failed `PATCH` after `allow-stored` is seen. **Applied in the spec:** R-CUR-025.

### Q-CUR-205 · The offer names the first six and allows all or none

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first six names in a sentence of the dialog (20 of names of 60 characters made it a wall of text at 1,440 px, seen in the states' pictures) and the count ("express, left-pad, lodash and 3,409 more"); one check box for all (chosen) | The API answers the first 100 | The dialog stays short and never scrolls (R-UI-215) | A package is not left out from the dialog; it is blocked after |
| (b) The first 100 as a list | — | More names in view | A list that makes the dialog scroll at 390 px, against R-UI-215 |
| (c) A check box per package | — | Each chosen | A list of thousands in a dialog, against R-UI-215 |

**Choice:** (a). **Rationale:** the development agent would revisit (b) if a decider needs the names to decide. **Applied in the spec:**
R-CUR-025. Code: [delivery-mode-dialog.ts](../../web/src/app/features/repositories/delivery-mode-dialog.ts) `SHOWN_NAMES`.

### Q-CUR-206 · A writer of the configuration who may not write rules changes the mode without the offer

Status: **Decided by the development agent on 2026-11-25**; it stands until the owner objects.

The mode is configuration (`repositories:write-config`, the project's Owner) and the rules are `manage`'s (R-CUR-005); a
`repository-admin` sets the mode and no rule. Such a caller reads the summary (`GET delivery-rules/summary` admits the writers of the
configuration) and gets the dialog with the list and without the offer, saying who may allow the packages. **Applied in the spec:**
R-CUR-005, R-CUR-025.

### Q-CUR-207 · max_rules 50,000; a package's version rules a sorted slice; the store compiles only what can decide the subject

Status: **Decided by the development agent on 2026-11-25** — selected from the options below and held by a measurement; it stands until the
owner objects.

Context: `allow-stored` writes a rule per stored package, so `max_rules` bounds how large a cache can change to `onlyAllowed` with its
packages kept. Every rule write compiled the repository's whole rule set inside its transaction, and the first version rule of a package
allocated a map.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 50,000; the version rules a sorted slice; a package's or a version's write compiles the package's rules and the sections (chosen) | `rules.go`, `store.go` | Measured: about 130 bytes a package rule, 185 a version rule of a package of its own; 6.5 to 9.5 MB per repository at the limit; a write's cost does not grow with the other rules | A snapshot that starts reads every rule of every repository |
| (b) 50,000 with maps | — | — | About 20 MB per repository per replica in the worst case (estimated) |
| (c) Keep 10,000 | — | Less memory | A cache of more packages cannot keep them delivered on a change of the mode |

**Choice:** (a). The measurement (2026-11-25, once, not a test): the set of 50,000 package rules 4.97 MB plus the names, compiled in 7
ms; of 50,000 version rules on as many packages 6.56 MB plus the names; `allow-stored` of 50,000 names 4.8 s; a version's switch beside
50,000 rules 24 ms. **Rationale:** the development agent would revisit the limit if a replica's memory per repository is seen above 20 MB.
**Applied in the spec:** R-CUR-006, R-CUR-020; [remote_curation.go](../../internal/config/remote_curation.go) `max_rules`.

### Q-CUR-208 · Every rule of a bulk write records its own event

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `remote.rule.created` per rule, in batches (`audit.RecordAllTx`, 500 a statement) (chosen) | — | The audit's search by subject finds every rule | 50,000 events for a large cache |
| (b) One summary event with the first 1,000 subjects | — | One row | The search by subject misses the rest |

**Choice:** (a); a switch's events go the same way. **Rationale:** the development agent would revisit it if the webhooks' deliveries
of a large `allow-stored` are seen to lag. **Applied in the spec:** R-CUR-019, R-CUR-025.

### Q-CUR-209 · A change to allExceptBlocked is a confirmation with the counts of the rules

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A confirmation: every package and version no rule blocks is delivered; the allow rules stay and decide again when the mode returns (chosen) | — | A widening of every package is said before it is saved | One click more |
| (b) No dialog | — | — | A widening without a word |

**Choice:** (a). **Applied in the spec:** R-CUR-025.

### Q-CUR-220 · A range is one optional pair of bounds of a package's allow

Status: **Decided by the owner on 2026-11-25 (working paper W-28, d2 = a)**, the development agent's favourite of three.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One range per package, at its allow: from a version included, up to a version included or below it (chosen) | `fromVersion`, `toVersion`, `toInclusive` on the package's allow | One line per package a plain user reads; "every version from 2.0", "below 3.0" and "2.x" are one shape; a version rule stays the exception | Two disjoint ranges of one package need version rules |
| (b) Free range rules, several per package, allow or block, a block winning | A rule kind `range` | Any set of ranges | A list of ranges per package to read and to reconcile; a fourth kind beside the three of Q-CUR-3 |
| (c) No ranges | — | Nothing to build | The owner's task stays open |

**Choice:** (a), the owner's. A block has no range: "block everything below 2.0" is an allow from 2.0, in either mode. **Applied in the
spec:** R-CUR-001, R-CUR-026. Code: [rules.go](../../internal/remotecuration/rules/rules.go),
[range.go](../../internal/remotecuration/rules/range.go), [00131](../../internal/meta/postgres/migrations/00131_remote_delivery_rule_range.sql).

### Q-CUR-221 · The bounds are compared in the format's order; the catalog hands it to the rules

Status: **Decided by the development agent on 2026-11-25** — selected from the options below while building W-28's range; it stands until the
owner objects.

Context: the rules' store, the replica's rule set and the replay of a restore must compare versions without importing the format
registry; P3's range of a bulk compares with the view adapter's `Compare` through `queue.Order`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The catalog's entry carries the view adapter's order (`catalog.Entry.VersionOrder`); the range type and its comparison move from the queue to `internal/remotecuration` and serve the bulk, the sync and the allow (chosen) | One `Range.Contains` | One comparison for every range of the product; the snapshot resolves the entry once per compile | A contract change (ADR-283) |
| (b) A function injected by the composition root into the store, the model, the replay and the kit | — | No contract change | Four wirings of one fact |
| (c) Byte keys of `SortKey` compiled into the rule set | Two `bytes.Compare` per decision | A little faster | A second comparison beside the bulk's |

**Choice:** (a). The class of the asked version's sort key is read before any comparison: a key of the class `NotVersion` would sort below
every version and lie inside a range without a lower bound. **Rationale:** the owner's brief asks for the comparison the downloads read,
not a second one; the development agent would revisit it if a decision under a range measured above a microsecond. **Applied in the
spec:** R-CUR-026; [decisions.md](../decisions.md) ADR-283. Code: [version_range.go](../../internal/remotecuration/version_range.go),
[catalog.go](../../internal/formats/catalog/catalog.go) `VersionOrder`.

### Q-CUR-222 · Outside the range is a reason of its own

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `outsideRange`, with its own sentence, badge, event value and metric label (chosen) | A third reason | Says why in both modes; a reader sees which rule to ask about | One more word everywhere a decision is said |
| (b) `notAllowed` | — | No new word | Wrong in mode `allExceptBlocked`: the repository does deliver what is not allowed |
| (c) `blocked` | — | No new word | No rule blocks it; a person looks for a block that is not there |

**Choice:** (a). **Applied in the spec:** R-CUR-004, R-CUR-026; [api-and-ui.md](api-and-ui.md) R-API-081. Code:
[refusal.go](../../internal/remotecuration/rules/refusal.go), [upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts).

### Q-CUR-223 · A string that is no version is outside every range

Status: **Decided by the owner on 2026-11-25 (working paper W-28, d5 = a)**, the development agent's favourite of three.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Outside; it is switched on alone by its own version rule (chosen) | `latest`, `main` not delivered under a range | A range says exactly which versions; nothing delivers an image outside it through another name | `docker pull` without a tag is refused until `latest` is switched on |
| (b) It follows the package | Delivered whatever the range | `docker pull` keeps working | `latest` can deliver an image outside the range |
| (c) It follows the digest it names (OCI) | Decided by the version tags that name the same manifest | Precise | An upstream request before a decision, against R-CUR-003; a database read per tags list |

**Choice:** (a), the owner's. The screen of an image says it where the range is set and under the package's switch. **Applied in the
spec:** R-CUR-026. Code: [version_range.go](../../internal/remotecuration/version_range.go) `Rank`.

### Q-CUR-224 · The package's decision of a ranged allow is delivered

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Delivered; the documents decide per version, and a document none of whose versions is inside answers the refusal with `outsideRange` (chosen) | As a version allow makes the package delivered | No upstream request before a decision (R-CUR-003); every place that decides a package stays as built | A package of which no version lies in the range is refused at its document, after the upstream's document was read |
| (b) Ask the upstream for the versions at the package's decision | — | The refusal before the document | An upstream request before a refusal, at a dozen places |

**Choice:** (a). `rules.Set.EmptyReason` replaces the formats' `ModeReason` (contract version 14, ADR-283). **Applied in the spec:**
R-CUR-026. Code: [range.go](../../internal/remotecuration/rules/range.go) `EmptyReason`.

### Q-CUR-225 · A narrowed range is journaled, and the replay keeps the narrower

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `rules.rangesNarrowed` per range written; the replay intersects it with the restored range, blocks where they share nothing, adds the allow where the package had no rule and its level delivers; a removed allow with a range is not removed where its level delivers (chosen) | A replay that never widens | A restore keeps every narrowing; journaling a widening too is harmless, since an intersection never widens | Three cases in the replay |
| (b) Journal the whole rule and replay it as written | — | Simple | A restore could widen: a range written wider after t would replace a narrower one at t |

**Choice:** (a). **Applied in the spec:** R-CUR-006, R-CUR-026; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-061. Code:
[journal_replay_delivery.go](../../internal/repository/journal_replay_delivery.go) `narrowRange`, `removeAllow`.

### Q-CUR-226 · The mirror keeps its newest versions among what the rules deliver

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `SelectItems` counts only delivered versions; a plan that reads per version (OCI, Ansible Galaxy) asks `discover.Delivering` before it counts (chosen) | The newest N inside the range | A range keeps N versions, not fewer; nothing outside is read | An optional interface (ADR-283) |
| (b) The engine filters, the plans still read the N newest | — | No interface | Fewer than N stored; manifest requests for tags the admission refuses |
| (c) As built | — | — | Wrong already for a version block |

**Choice:** (a); a pass's upstream delivers by the rules, a download ahead's every version. **Applied in the spec:** R-CUR-026;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-051. Code: [policy.go](../../internal/mirror/policy.go) `SelectItems`,
[discover.go](../../internal/mirror/discover/discover.go) `Delivering`.

### Q-CUR-227 · Debian: the remote's guide names the virtual repository whenever rules can refuse a version

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

Context: R-DEB-036 said the client setup of a Debian remote in mode `onlyAllowed` names the virtual repository; no setup or guide said
it. A range refuses versions in mode `allExceptBlocked` too.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The remote's guide always says that a remote with delivery rules is used through a virtual repository over it, and why (chosen) | A section of the guide's "What a remote repository is" | True for every rule that refuses a version (the mode, a block, a range); the guide reads no rules | Said also to a remote without rules |
| (b) Only where the mode is `onlyAllowed` | A condition in the guide | — | A range or a block in the other mode is not covered; the guide's template has no rules to read |

**Choice:** (a). **Applied in the spec:** R-CUR-026; [formats/debian.md](formats/debian.md) R-DEB-036. Code:
[what-remote.md](../../internal/formats/deb/guide/what-remote.md).

### Q-CUR-228 · The range is set in a dialog under the package's switch, with the download dialog's fields

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Limit versions…** on the line under the switch opens a dialog of the download dialog's two fields, offered the loaded versions; no preview count (chosen) | One pattern for the range of a download and of a rule | The reader meets one shape twice; the list after the save shows the result | No count before the save |
| (b) A preview call per keystroke | — | A count | A call per key for a decision the list shows anyway |

**Choice:** (a). Where the package is not delivered the line holds the act alone, and saving allows the package with the range.
**Applied in the spec:** R-CUR-024, R-CUR-026. Code:
[version-range-dialog.ts](../../web/src/app/features/repositories/upstream/version-range-dialog.ts),
[upstream-package.html](../../web/src/app/features/repositories/upstream/upstream-package.html).

### Q-CUR-229 · A bound is the canonical text, and the refusals are the bulk's

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The store keeps the canonical form (NuGet `1.0` is `1.0.0`); a range of none is `validation_failed` with `out_of_range` at `toVersion`, as a bulk's (chosen) | P3's codes | One sentence per refusal for both dialogs | No code of its own for a range of none |
| (b) A new code `invalid_range` | — | A code of its own | Two codes for one refusal of two ranges |

**Choice:** (a). Build metadata ranks after its release, as `Compare` orders it: an inclusive `2.0.0` leaves `2.0.0+build.1` out (npm,
Ansible Galaxy); NuGet's canon has none. **Applied in the spec:** R-CUR-026. Code:
[store/range.go](../../internal/remotecuration/rules/store/range.go).

### Q-CUR-230 · An image with a range routes a manifest by digest through its delivered tags

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As an image with version rules (R-OCI-038): a manifest by digest is delivered where a delivered tag's stored document names it; a blob stays reachable by digest (chosen) | `rules.Set.NarrowsVersions` | A range cannot be passed by pulling the digest of a tag outside it | Each such GET reads the stored tags list, `TagTargets` and `ReferencedBy` |
| (b) The image's decision decides a digest | — | Cheap | Any image outside the range by its digest |

**Choice:** (a); the cost of that path is accepted. A blob of a tag outside the range stays reachable by its digest, as H-1724 says of
version rules. **Applied in the spec:** R-CUR-026; [formats/oci.md](formats/oci.md) R-OCI-038. Code:
[delivery.go](../../internal/formats/oci/delivery.go).

### Q-CUR-80 · A download of one version runs before the catalogue: the call that names its files is a contract interface of its own

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: R-CUR-011's run starts from the row's probe, else from the format's `Catalogue.VersionProbe` (Q-CUR-109), and a bulk is
expanded through the catalogue's interface. The catalogue's package (R3) is not built: no format's adapter implements `formats.Catalogue`,
so a person's download of one version, the acceptance of R-CUR-010 and R-CUR-011, and every bulk would have nothing to start from.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `VersionProbe` is the interface `formats.VersionProber`, which `formats.Catalogue` embeds and `CapabilitiesOf` finds as `RemoteCaps.VersionProbe`; the five formats implement it now in `version_probe.go`; a package bulk is expanded through the format's mirror lister (`MirrorPlan`) with the bulk's bounds until the catalogue answers it; a sub-section answers `400 catalogue_not_offered` until the catalogue lists levels (chosen) | One method of the contract ahead of the rest | A version and a package can be downloaded ahead now in every format, with their integration cases; the declaration never claims a browsing call the adapter does not answer (Q-CUR-109's reason against stubs); R3 adds the browsing calls beside it | The contract surface grows by one interface; the preview of a package counts nothing until the catalogue does (`versions` and `bytes` are `null` with a note) |
| (b) The queue waits for R3 | Nothing new | One package fewer touches the contract | No download ahead runs, and R4's acceptance waits for another package |
| (c) Every format answers `VersionProbe` through its mirror plan in the format host | No contract change | One generic path | OCI reads every tag's manifest of an image and filters by the mirror's tag patterns; Ansible Galaxy reads every version document; a Debian remote without mirror suites finds nothing |

**Choice:** (a). npm, NuGet and Debian name a version's files from their mirror plan's rows (`formats.ProbeFromPlan`); OCI reads the tag's
document and names the manifest by its digest, as a client's GET of the tag does; Ansible Galaxy reads the version document. Debian looks in
every suite whose release a key verifies and every binary index parsed below it, whatever its mirror scope (`rows.MirrorScope.AnyIndex`):
a remote with no mirror suites can download ahead what its clients have read the indexes of.

**Rationale:** the call is the queue's, not the screens'; the development agent would revisit it if the catalogue's `Package` answers a
version's files more cheaply than the plan.

**Applied in the spec:** R-CUR-010 (the preview without the catalogue), R-CUR-011 (the run's plan); [architecture.md](architecture.md)
R-ARCH-008 (the contract block); [../developer/remote-curation.md](../developer/remote-curation.md) (R4).

### Q-CUR-81 · The step of a failure is the exchange's where an exchange failed

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: R-CUR-011 lists `plan` (reading the documents that name the files) beside the steps of one exchange (`resolve`, `connect`,
`tls`, `request`, `status`, `body`) and its acceptance wants a 503 of the stub shown as step `status`. The first attempt of a version reads
its document in the step `plan`, so the two descriptions meet.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A failed exchange names its own step wherever the run was; `plan`, `verify`, `gate` and `store` name failures that are no exchange's (a version the document does not list, a digest that differs, a gate's refusal, the object store) (chosen) | The step says what failed | A script that filters `step=tls` finds every TLS failure; the address and the status say which document | Whether a document or a file failed is read from the address, not the step |
| (b) The phase wins: a failure while the plan is read is `plan` | The phase | Two steps for one fact | `plan` would hide the transport's step that R-CUR-011 asks for |

**Choice:** (a). The engine attaches what the exchange told to its error (`proxy.Exchange`: the step, the address without its query, the
status, the excerpt, the Retry-After) and `proxy.Describe` maps any error of a fill to the class, the step and the code.

**Rationale:** the development agent would revisit it if the screens need the phase as well; it would be a member of its own.

**Applied in the spec:** R-CUR-011 ("The failure").

### Q-CUR-82 · The bound of running rows holds across replicas by the repository's row lock

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: R-CUR-011 starts rows at an insert, at the end of another row's run and in the dispatch task, on any replica, at most
`proxy.downloads.per_repository` at once. Transactions run in READ COMMITTED: two starts that count the running rows at once would both
start one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every start takes the repository's row with `SELECT … FOR NO KEY UPDATE` first, then counts and starts (chosen) | A row lock | No lock category to register; it does not conflict with the key-share lock a row's foreign key takes, so an insert is never held | A start waits for a configuration write of the same repository, which is short |
| (b) A transaction-scoped advisory lock of a new category | `pg_advisory_xact_lock(<category>, repo)` | Touches no table | A category to register in `internal/cluster/locks.go` and R-ARCH's table for one bound |
| (c) No lock | Count and start | Simplest | The bound is exceeded by concurrent starts |

**Choice:** (a). **Rationale:** the development agent would revisit it if a configuration write of a remote shows waits behind its starts.

**Applied in the spec:** R-CUR-011 ("Execution").

### Q-CUR-83 · A probe without a version is a row named by its file; a run that reaches its timeout is a bound

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: `remote_download_one_active` keeps one waiting or running row per repository, name and version, and an OCI blob's HEAD names a
file of no version (`version` ''). Two blobs of one image would be one row. Separately, a run is a job of 30 minutes (R-REPO-065's bound),
and R-CUR-011 does not say what its end is.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A probe without a version is a row whose name is the probed file; a run that reaches 30 minutes ends its attempt `bound`, step `body`, code `download_timeout`, not retried (chosen) | Each blob its row; a timeout is a bound | Two blobs of one image are fetched both; what a timed-out attempt stored stays, and a retry by a person goes on from it | The tab shows a blob's path as its name |
| (b) Name the row by the image and refuse the second blob as active | One row per image | Fewer rows | The second probe is lost |
| (c) A timeout is `internal` and retried | Retried | Goes on by itself | A download that cannot finish in 30 minutes retries five times for 2.5 hours |

**Choice:** (a). **Rationale:** the development agent would revisit the timeout if large images on slow links need more than one attempt
by default.

**Applied in the spec:** R-CUR-011, R-CUR-013.

### Q-CUR-84 · A client's failed fetch is recorded on the fetch's own failure, once per flight

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: Q-CUR-19 records a client's failed fetch as a row of origin `client`, at most once per repository and download per replica and
minute.
Where a client's failure is known: the engine's classification of an answer or a transport error, the integrity check, and every
collapsed waiter that receives the leader's result.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The leader of a client's flight records it where the engine classifies the failure and where the integrity check refuses, through `proxy.ClientFailures`; a 404 and a shutdown are not recorded; waiters record nothing (chosen) | One write per failed flight, then the throttle | The flight is the upstream exchange; the failure has its words there | A failure the format's handler makes of a good answer (a document it cannot read) is not recorded |
| (b) Record in the format host for every client error | Every error | Covers the format's own refusals | Many errors are no upstream failure (403 of a rule, 404 of a package); the words are not known there |

**Choice:** (a). **Rationale:** the development agent would revisit it if the tab must show a format's refusal of an upstream document.

**Revised on 2026-12-24** by [Q-REPO-745](repositories-and-proxy.md#q-repo-745--a-clients-fetch-that-quader-refuses-is-a-failed-download):
the tab must (R-UI-299), and every refusal of what the upstream sent is recorded where the fetch refuses it. One write per flight stays.

**Applied in the spec:** R-CUR-011 ("A client's failed fetch").

### Q-CUR-85 · The usage store records a bulk under `system`; the person is the row's and the event's

Status: **Decided by the development agent** — selected from the options below while building the download queue (R4); it stands until the
owner objects.

Context: R-CUR-010 records a bulk "under the subject `system` with the person named in the row and the usage store's `startedBy`". The
usage store (`usage_bucket`) has no such column; a background request without a charge is recorded under `system` already (Q-LIM-19).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A bulk's fetches are recorded under `system` as every uncharged background request; the person is the row's `started_by`, the bulk's and the event `remote.download.started` (chosen) | No usage column | No change of the usage store, its rollups and its API | The usage overview does not say who started system work; the rows go after their retention, the event stays |
| (b) A column `started_by` in the usage buckets | A key of the usage rows | The overview could name the person | Every bucket's key grows for one origin of work |

**Choice:** (a). A person's download of one version is charged to the person (R-LIM-037's shape, `limits.Engine.StartDownload`): the POST of
the management API counts no request, only the background download and its upstream exchanges. **Rationale:** the development agent would
revisit it if an administrator needs the usage overview to name who caused system work ([H-1841](../security/remote-curation.md#h-1841--the-usage-overview-does-not-name-who-started-a-bulk)).

**Applied in the spec:** R-CUR-010 ("Whose budget").

### Q-CUR-140 · An examination row names the files its runs stored; a discard removes what belongs to the version alone

Status: **Decided by the development agent** — selected from the options below while building the requests and the examination (R2b);
it stands until the owner objects.

Context: a discard and the retention task remove "the stored files of a version" (R-CUR-016) for every format with a remote class. The
generic package rows link a version to its items for npm, NuGet, Debian and Ansible Galaxy; an OCI remote writes no version rows (a tag is
a cached document), and its manifests and layers are named by digest and shared by tags. The run of a queue row knows every file it stored.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The examination row records the paths a run stored or found (`files`, at most 2,000); a removal takes those and the items the package rows link to the version, each kept when the format's `Classify` names that package and version (chosen) | A column, no new method of the format contract | Constant cost per format: nothing per format; no upstream call at a discard; a file shared by digest (an image's manifest, its layers) classifies to no version and is never taken from a sibling | An image's manifests and layers fetched for examination stay after the discard (H-1842, closed by the revision below) |
| (b) A method of the format contract that names a stored version's files | Each format answers | Exact per format | Five implementations, a contract version, the kit's check; OCI cannot tell a layer of one tag from a shared one without reading every manifest |
| (c) Plan the version again at the discard (`VersionProbe`, `ProbeContent`) | The run's own plan | No column | An upstream call at every discard and every retention run; a discard fails while the upstream is down |

**Choice:** (a). **Rationale:** the development agent would revisit it when R-STOR-045 removes unused files, which takes the shared layers
no tag needs any more.

**Revised on 2026-12-20** (OLL-FACTS): at most 20,000 paths, two whole downloads of the bound of
[Q-REPO-363](repositories-and-proxy.md#q-repo-363--what-bounds-one-background-download) (migration 00326).

**Revisited on 2026-12-05 (W-82, H-1842):** what was fetched for an examination and never delivered was never cache a process consumed, so
D11 does not keep it, and R-STOR-045 leaves a remote without a period alone. (a) stays for the files of a version; beside it the retention
collects the recorded files that belong to the package and to no version and asks the format which of them only the examination fetched,
through an optional method of the data port (`ExaminationLeftovers` of the OCI port, wired in `internal/app/wire_delivery_requests.go`;
only OCI has such files, so the cost per format stays a constant of zero). OCI answers from the tag entries of the name other than the
discarded tags, the manifest graph and the download statistics; the files go in the discard's transaction through the item store.
Test: `TestH_1842_ADiscardTakesWhatOnlyTheExaminationFetched` (`test/integration/ocilocal`, about 4 s, bytes).

**Applied in the spec:** R-CUR-016 (the table, "What is examination", "Discard"); the migration
[00115_remote_examination_files.sql](../../internal/meta/postgres/migrations/00115_remote_examination_files.sql).

### Q-CUR-141 · The newest versions of a package are named by a bulk of the request or of the allow

Status: **Decided by the development agent** — selected from the options below while building the requests (R2b); it stands until the
owner objects.

Context: a request for a package examines its newest versions that are no prereleases, and an allow of a package without
`downloadEveryVersion` downloads its newest version (R-CUR-015). The catalogue (R3) is not built, and only a worker holds the upstream
client that can name a package's versions (the format's mirror plan, the planner of a bulk, Q-CUR-80); the ask and the allow are answered
by an `api` replica.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A bulk of the package with `maxVersions` the examination's count (`examine_versions_per_request`) or 1, no prereleases, whose rows take the origin `request` (with the asker's charge) or `allow`, the entry's ID and the person; the bulk table gains `origin`, `request_id` and `ticket` (chosen) | The planner that expands every bulk names them on a worker | One way to name versions; the rows are the request's (order, the entry's examination, the decline's cancel); the asker is charged as R-CUR-010 says | Three columns of the bulk table; until the bulk is expanded the entry shows no row |
| (b) Name the version at the ask through the catalogue | Ask the upstream on the `api` replica | The row exists at once | Waits for R3; an upstream call inside the ask |
| (c) A row with an empty version that the run resolves | One row | No bulk | An empty version means a file of no version (an OCI blob, Q-CUR-83); the row's version changes while it runs |

**Choice:** (a). **Rationale:** the development agent would revisit it when the catalogue (R3) answers the newest versions on every
replica, which would make the ask's row exist at once.

**With the catalogue (R3, 2026-11-24).** The bulk is kept: its expansion now names the newest versions through the catalogue's `Package`
on the worker ([Q-CUR-65](#q-cur-65--a-bulk-and-a-preview-read-the-catalogue-a-preview-is-one-page-of-the-bulks-bound)), so the order is
the catalogue's; naming the version at the ask stays the revisit above.

**Applied in the spec:** R-CUR-011 (the bulk's columns), R-CUR-015 ("Examination at once", "Allow").

### Q-CUR-142 · A write that widens the rules removes the examination rows it comes to deliver; the task catches the rest

Status: **Decided by the development agent** — selected from the options below while building the examination (R2b); it stands until the
owner objects.

Context: an examination row goes "when the rules come to deliver the version" (R-CUR-016). A rule's subject can be narrower or wider than
the rows it touches: a package allow beside a version block keeps that version refused, and a section allow covers many names. The mode is
written by the repository service, which knows nothing of examinations.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The write of an allow, and the removal of a block, compile the repository's rules in their transaction with the caller's mode and remove the rows of the rule's subject that the rules then deliver (a section reads at most 100,000 rows); the task `remote-examination-cleanup` drops every row of a delivered version it reads (chosen) | Exact at the write; the task closes what the write cannot see | A row of a version a narrower block still refuses stays, so the retention still removes it; a mode change is caught within a day | A row of a delivered version may live until the next run of the task |
| (b) Remove every row the rule's subject covers | Literal | Simple | A row of a version still refused would leave the retention, and its content would stay for ever |
| (c) Only the task removes rows | One place | No work in the rule's write | The allow of an examined version leaves its row a day; the retention could not tell it from what still waits |

**Choice:** (a). **Rationale:** the development agent would revisit the bound of a section's scan with measured examination counts.

**Applied in the spec:** R-CUR-016 ("What is examination", "Removal after a time without a decision").

### Q-CUR-143 · A decline discards what its own examination stored and cancels what it still fetches

Status: **Decided by the development agent** — selected from the options below while building the requests (R2b); it stands until the
owner objects.

Context: a decline with `discard` discards "what was stored for its examination" (R-CUR-015). A package's entry is one subject among others:
a version of the same package may be examined for another entry, or have been fetched by a client before a rule refused it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The versions whose examination row names the entry, with their files (Q-CUR-140); the entry's waiting rows and expanding bulks are cancelled (chosen) | What this entry caused | Another entry's examination and a client's earlier fetch stay; nothing the decline dismissed is still fetched | A version examined before the entry existed is not discarded by it (a discard of the subject removes it) |
| (b) Every version of the subject that the rules do not deliver | The subject | One rule with the discard | Removes what another request is examining |

**Choice:** (a). **Rationale:** the development agent would revisit it if deciders expect a decline of a package to empty its cache.

**Applied in the spec:** R-CUR-015 ("Decline").

### Q-CUR-144 · The replay of a discard makes the rows due and queues the retention task; it removes nothing itself

Status: **Decided by the development agent** — selected from the options below while building the retention (R2b); it stands until the
owner objects.

Context: a restore replays `remote.examination.discarded` so that content discarded after the restore point does not come back
(R-CUR-016). A replay handler runs in a transaction of the restored database while no replica serves, holds no item store, no format hook and
no snapshot of the rules, and never deletes content (R-HA-054).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The handler makes the subject's examination rows due (fetched at the epoch; a stored version without a row gets one) and queues a run of `remote-examination-cleanup` in its transaction (`jobs.EnqueueTx`); the run evicts each due version the rules still do not deliver (chosen) | The retention's own removal, with the format's hooks and the rules as restored and replayed | No content deleted by the replay; one way to remove; a version a rule allowed in between stays; idempotent (a resumed replay finds the rows due: already in effect) | The content stays until a worker runs the task after the restore and after the end of a deletion pause; it is not served meanwhile, since the rules do not deliver it |
| (b) Delete the items in the handler | At once | No wait | Without the format's hooks its rows go stale; R-HA-054 forbids a replay to delete content |

**Choice:** (a). **Rationale:** the development agent would revisit it if a restore must leave no examined byte stored before it serves.
A restore onto existing blob stores and a post-restore leave deletions paused ([ha-and-helm.md](ha-and-helm.md) R-HA-025). The queued run
then ends with `paused` and the rows stay due: the first run after **Resume deletions**, the daily one or one started by hand, removes
what is still not delivered. The pause holds for this task as for every other that removes stored content, so a restore can be judged
before anything goes.

**Applied in the spec:** R-CUR-016 ("Discard", "Removal after a time without a decision"), R-HA-025; [ha-and-helm.md](ha-and-helm.md) the row of `remote.examination.discarded` in R-HA-054.

### Q-CUR-145 · Until the catalogue is wired, an ask is not checked against the upstream

Status: **Decided by the development agent** — selected from the options below while building the requests (R2b), before the catalogue
(R3) lands; it stands until the owner objects.

Context: the subject of an ask is checked by the catalogue's lookup, so a typo cannot become a request (`404 catalogue_not_found`,
R-CUR-015). The catalogue is built beside R2b.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The requests' service takes a lookup port; while none is wired an ask is checked by the format's name rule only, and the examination's download says whether the upstream has the subject (`upstream_not_found`) (chosen) | The check arrives with R3's wiring | Requests work before R3; the decider sees the failure in the entry's examination | A typo becomes an entry until then |
| (b) Refuse asks until the catalogue lands | Strict | No typo entries | No requests at all until R3 |

**Choice:** (a). **Rationale:** R3 wires its lookup into `requests.Options.Lookup`; nothing else changes.

**Wired with the catalogue (R3, 2026-11-24).** An ask is checked by the catalogue's lookup on the replica that answers it, spent from the
asker's budget: a package the upstream does not have, or a version it does not list, answers `404 catalogue_not_found`; an upstream that
cannot be asked answers the catalogue's error (`catalogueLookup` in [wire_upstream_catalogue.go](../../internal/app/wire_upstream_catalogue.go)).

**Applied in the spec:** R-CUR-015 ("Asking", through this block).

### Q-CUR-146 · The list names the versions an entry's examination stored; their verdicts are the stored versions'

Status: **Decided by the development agent** — selected from the options below while building the requests' list (R2b); it stands until the
owner objects.

Context: the list of R-CUR-015 carried a member `verdicts`. The verdicts of a stored version (vulnerability findings, the malware verdict,
the signatures) are answered by their own services for every stored version (R-API-081, R-VULN-019, R-MAL-022, R-SIG-034), each with its
visibility.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The member `examined` lists each version the examination stored with its time and its count of files; a screen reads its verdicts where every stored version's are read (chosen) | No second path to the verdicts | The verdicts' visibility stays the scanners'; the list reads only its own tables | A screen makes one more call per examined version |
| (b) Join the three scanners' verdicts into each entry | One answer | Fewer calls | Three domains joined into a list; their visibility rules repeated |

**Choice:** (a). **Rationale:** the development agent would revisit it if the tab **Upstream** (R5b) needs the verdicts in the list.

**Applied in the spec:** R-CUR-015 ("The list").

### Q-CUR-147 · The mirror's admission asks the rules for a pass, never for a row of the queue

Status: **Decided by the development agent** while building the examination (R2b): a defect of how R2 and R4 met; it stands until the
owner objects.

Context: the admission of a background fill (`MirrorHost.admitted`) asked the delivery rules for every fill, so a row of the download queue
of a version the rules do not deliver ended `refused` and stored nothing, against R-CUR-014 ("A download ahead does not depend on the
rules"). It was found by the examination's integration case.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The admission asks the rules for a pass of the mirror (R-CUR-017) and not for a row of the queue (a probe's, a person's, a request's, an allow's, a bulk's), which keeps the patterns (chosen) | The fill's own filler tells them apart | R-CUR-014 as specified; a mirror still keeps only what the rules deliver | — |

**Choice:** (a).

**Applied in the spec:** R-CUR-014 (as written); the code in [mirror_host.go](../../internal/formathost/mirror_host.go).

### Q-CUR-148 · Every person's ask is recorded; the last asker who withdraws ends an entry no client was refused

Status: **Decided by the development agent** — selected from the options below while building the requests (R2b); it stands until the
owner objects.

Context: R-CUR-019 names `remote.request.created` and `remote.request.withdrawn`; R-CUR-015 names the state `withdrawn` and says that an
entry with no asker and no refusal is removed after `request_retention`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `remote.request.created` for each person's ask (the first opens the entry, a later one joins it; a repeated ask of the same person is answered `200` and writes nothing); a withdrawal writes `remote.request.withdrawn`, and an open entry that keeps no asker and no refusal ends `withdrawn`; one that clients were refused stays open as theirs (chosen) | One event per act | A webhook tells about every ask; the list's states say what happened | An entry asked by many writes many events |
| (b) The event only when the entry opens | Fewer events | — | A second person's ask leaves no trace in the audit log |

**Choice:** (a).

**Applied in the spec:** R-CUR-015 ("Asking", "Withdraw"), R-CUR-019.

### Q-CUR-60 · The catalogue's upstream is lent by the mirror host, which the roles of the management API now build

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects.

Context: R-CUR-008 wants every catalogue request to go through the repository's upstream client with its egress rules, credential policy,
circuit and a background slot, and a document answered from the stored copy or read without storing. The developer page put the lent
upstream in `internal/proxy/catalogue_upstream.go`. The proxy does not know a format's handshake, exchange or URL map of a path, which the
format host holds; and the role `api`, which answers the management API, has no remote engine and no format host.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The proxy gains `Engine.Peruse` (a format's request built as a fetch builds it, sent as a discovery request, nothing written); the lent upstream is `formathost`'s `catalogueUpstream` over a pass's upstream, answering the stored copy by the cache view and the rest by `Peruse`; the area `mirror-engine` is built on `api` and `web` too, so `api` builds a background engine of its own at the first call (chosen) | One request path for passes, background runs and the catalogue | Egress, credentials, handshake, exchange, URL map, circuit and slots are the engine's, unchanged; nothing new decides a host | An `api` replica runs a background engine (small caches, Q-ARCH-317) once the catalogue is used |
| (b) A catalogue client of its own over `proxy/upstream.Clients` | No engine on `api` | Smaller footprint | A second request path that has to repeat the handshake, the exchange and the circuit, and reads no stored copy |
| (c) The catalogue only on roles with a remote engine (`web`, `all`) | No new area | Nothing to build | An installation that separates `api` and `packages` has no catalogue |

**Choice:** (a). A preset's `catalogueHosts` are handed to the request as the mirror's hosts are, so they never receive the repository's
credential; a preset that declared one with `sendCredentials` would still get none, and no preset does.

**Rationale:** the egress and credential rules are the remote engine's, and a second path would have to be held to them twice. The
development agent would revisit (b) if the background engine's memory shows on `api` replicas.

**Applied in the spec:** R-CUR-008; [architecture.md](architecture.md) R-ARCH-001 (the area table) and Q-ARCH-316; [../developer/remote-curation.md](../developer/remote-curation.md) (R3).

### Q-CUR-61 · A row's stored state is what the repository holds; the stored version's verdicts stay the version view's

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects.

Context: R-CUR-009 lists `stored` (`none`, `partial`, `whole`, for OCI the platforms held) and the stored version's gate verdicts (malware,
vulnerabilities, signatures) on every row. Whether a version is held whole needs the upstream's list of its files, and the three verdicts
are computed by the package API's version view over the scopes of the caller, three readers that each read their own rows.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `stored` from the live package versions of the repository: a package `none` or `partial` (some version held), a version `none` or `whole`; a stored version's verdicts are read from the package API's version view, which R5b's screen opens (chosen) | One statement per page | No second computation of three gates' badges that could disagree with the version view | A row says "stored" without its verdicts; OCI's platforms held are not shown |
| (b) Compute the three verdicts per row | As R-CUR-009 says | One answer | Three readers per page, and a second place that decides a badge |

**Choice:** (a). **Rationale:** the version view is the one place a badge is decided; the catalogue names the version so that the screen
can open it. The development agent would revisit (b) when R5b's screen needs the badges in the list itself.

**Applied in the spec:** R-CUR-009 (as built).

### Q-CUR-62 · Debian searches the name, Provides and the short description; the long descriptions and "Read the index" wait

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects. **Since built** (2026-12-10, the rest of T-24): the long descriptions are searched, from `Translation-en` and from a
`Packages` record's own lines ([Q-CUR-269](#q-cur-269--debians-long-descriptions-come-from-translation-en-and-from-a-packages-records-own-lines-under-apts-description-md5)),
and **Read the index** is a row of the queue ([Q-CUR-270](#q-cur-270--read-the-index-is-a-row-of-the-download-queue-charged-to-who-starts-it-parsed-in-its-run));
the choice below described the catalogue of R3 until then.

Context: R-DEB-036 searches the long descriptions of `i18n/Translation-en` too, parsed as an index of their own, and offers **Read the
index**, a queue row that downloads a suite's release and indexes. Both change what the remote's parse and its queue run walk: every place
that enqueues a parse reads the release's index list (the release's record, the scope's fetch, the housekeeping and the virtual
repository's merge), and the merge reads the same list for paragraphs.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The parse keeps `provides`, the short description and `description_md5`; the search matches the name, Provides and the short description; the long descriptions and **Read the index** are not built in R3 (chosen) | What `apt search` finds in a `Packages` file | No change of what the merge and the housekeeping walk | A word only a long description holds is not found; a suite no client read is not searchable |
| (b) Parse `Translation-en` and add **Read the index** now | All of R-DEB-036 | Complete | A change of four enqueue paths and the queue run in the same package as five catalogues |

**Choice:** (a). `deb_remote_entries.description_md5` is stored, so the long descriptions join by it when their parse lands.

**Rationale:** the catalogue answers for every format now; the two parts change the remote's parse and queue, which are tested by their
own areas. The development agent would revisit it with R5b, whose Debian screen offers **Read the index**.

**Applied in the spec:** [formats/debian.md](formats/debian.md) R-DEB-036 (as built); the status of this page.

### Q-CUR-63 · The levels a repository has: a registry's catalog is a root of packages; a namespace or a project is entered by name

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects.

Context: `CatalogueCaps.Levels` names the kinds of levels above a package. An OCI registry without a preset lists its images at its root
(`_catalog`), with no level above an image; Docker Hub's and Quay's namespaces, npm's scopes and GitLab's projects are not listable
themselves.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `levels` empty with no `levelsReason` means the root lists packages; a reason means no listing, and `Children` answers `catalogue_not_offered`; a level whose names are not listable answers an empty root and is entered by its name (chosen) | No new member | The engine and the screen read one rule | An empty root says nothing by itself; the capabilities' note says it |
| (b) A member `rootLists` | Explicit | Clear | A type change of the contract's leaf for one registry kind |

**Choice:** (a). OCI declares the level `namespace` for the format; a repository's capabilities say `project` for the GitLab preset.

**Rationale:** the declaration is the format's, the capabilities the repository's (R-CUR-007). The development agent would revisit (b)
if a second registry kind needs it.

**Applied in the spec:** R-CUR-007 (the capabilities), [formats/oci.md](formats/oci.md) R-OCI-038.

### Q-CUR-64 · A document is read whole up to the bound; a cursor travels base64url; the preview and the bulk read larger pages

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects.

Context: R-CUR-008 says a document is at most `proxy.catalogue.max_document_bytes` and parsed as a stream. The engine's request reads a
body into memory up to its bound, and the formats' parsers take bytes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A document is read whole up to the bound (64 MiB) and parsed; a call reads a document once and keeps it for the call; a cursor is the format's JSON, base64url-encoded in the API; the preview and a bulk's expansion read pages of the bulk's bound, the API at most 50, 200 and 100 (chosen) | The engine's discovery request | One read path; the largest document seen (npm's `typescript`, 2 MB) is far below the bound | A call may hold up to 64 MiB for a document, charged to the memory guard while it does ([Q-ARCH-192350](architecture.md#q-arch-192350--what-a-job-is-handed-is-charged-until-it-asks-for-the-next)) |
| (b) A streaming parser per format | As specified | Bounded memory | Five parsers of their own for the catalogue alone |

**Choice:** (a). **Rationale:** the memory guard counts what the calls hold, and a call it has no room for is answered `503 server_busy`; the
development agent would revisit (b) when such answers are frequent.

**Applied in the spec:** R-CUR-008 (as built).

### Q-CUR-65 · A bulk and a preview read the catalogue; a preview is one page of the bulk's bound

Status: **Decided by the development agent** — selected from the options below while building the catalogue (R3); it stands until the
owner objects.

Context: R4 expanded a package's bulk through the format's mirror plan (Q-CUR-80) and answered a section `400 catalogue_not_offered`;
R-CUR-007 says a bulk expands through `Package` and `Children`, never a second lister.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The planner of the worker calls the format's catalogue through the worker's upstream (which stores, since a bulk downloads); a section's packages are the level's; the preview counts the newest `maxVersions` of one `Package` page and a section's packages by the level's count (chosen) | R-CUR-007 | OCI's tags are listed without a manifest per tag; one notion of a package's versions | npm's `latest` is no longer pinned in a bulk: the bulk takes the newest versions |
| (b) Keep the mirror plan for a package | Q-CUR-80 | Unchanged | Two listers of a package's versions |

**Choice:** (a). A level that lists only levels below it (a Debian suite) queues nothing; the preview's count says so.

**Rationale:** one lister per question. The development agent would revisit it if a format's catalogue answers a package's versions
more expensively than its plan.

**Applied in the spec:** R-CUR-010 (the preview and the expansion).

### Q-CUR-311 · An unspecific code is classified by the exchange the attempt saw, and a bound by a mark it carries

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: the formats and the engine raise 115 errors with the code `upstream_error` and 66 with `upstream_failed` (`internal/formats`,
`internal/proxy`, `internal/formathost`, outside tests, on 2026-12-20) for two different things: an answer whose status is no success, and a success whose document the
format does not read. A format's bound is often one of them too (Ollama's layer bound, `manifestRefused` of
[remote.go](../../internal/formats/ollama/remote.go)). `classOf` makes every such error `upstream_error`, retried. A reader's own refusal
(`malformed_request`, `payload_too_large` of a reader) lands in `internal`, retried. The owner's model with more layers than the bound was
called the upstream's failure and fetched five times.

| Option | For | Against |
|---|---|---|
| **(a) The engine records the attempt's exchanges; an unspecific code takes its class from the last one (a success read whole is `upstream_invalid`, else the status's class); a bound carries a mark (`errs.WithBound`) found anywhere in the cause chain; a test over the syntax trees fails a code with an upstream kind that has no row (chosen)** | Right for every format at once, also the next 20, without touching 181 sites; the census keeps a new code from falling back silently | The formats that wrap a bound must keep the cause (about ten sites); the recorder is one more value in a request's context |
| (b) Give every site a precise code | Each failure names itself | 181 sites in 25 formats, and the next format writes `upstream_error` again |
| (c) Classify by the message's text | No change in the formats | Text is for people and changes; a bound reads like an upstream's answer |

**Choice:** (a). The census lists the 35 codes raised with an upstream kind on 2026-12-20. **Applied in the spec:** R-CUR-034, R-CUR-035,
R-CUR-011 (the class list).

### Q-CUR-312 · An attempt is retried only where another can end otherwise

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: the owner, 2026-12-20, at an attempt 4 of 5 that every attempt had to end the same: "Es muss möglich sein, am Fehler zu erkennen,
was das Problem war." Retries were decided by the class alone (`FailureClass.Retryable`): `storage` was retried also for `quota_exceeded`,
whose own text says that retrying does not help, and `download_timeout` never, though its sentence says a retry goes on from what was
stored.

| Option | For | Against |
|---|---|---|
| **(a) The failure carries the decision and its reason: retried where the upstream failed or no answer came (`may_pass`), or where a timed-out attempt stored something (`progress`); not retried where the same request meets the same answer (`repeats`) or the attempts are spent; held by a limit (chosen)** | The row can say why it waits or why not; nothing is fetched five times that ends the same; a long download goes on | The decision depends on class, code and progress, not on the class alone |
| (b) Keep the class's rule, move the misclassified codes | Smaller | `quota_exceeded` and `download_timeout` stay wrong; the row still cannot say why |
| (c) Retry everything up to `max_attempts` | One rule | The owner's case: five attempts of a certain failure, and an upstream asked for nothing |

**Choice:** (a). A person's **Retry** starts a row again whatever the decision: the cause may have been fixed (a CA added, an account
entered). Two bounds may pass, since they do not rest on the file: the remote's pace, and the time Quader reads a file in, which costs at
most the row's attempts times those seconds. **Applied in the spec:** R-CUR-034, R-CUR-011 (Retries).

### Q-CUR-313 · What an attempt saw is kept in the row's failure, bounded, and goes with the row

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: the details the browser shows must be kept somewhere a replica can answer them after the attempt. The row's `failure` is jsonb
(Q-CUR-20) and holds the last attempt.

| Option | For | Against |
|---|---|---|
| **(a) In the row's `failure`: the last attempt whole, the earlier ones as short entries, at most 8 KiB; gone with the row (chosen)** | No migration; one read answers a row; retention is the row's; a backup holds it as it holds the queue | One write per attempt carries the earlier entries along |
| (b) A table of attempts | Every attempt whole | A migration, a purge, a second read per row, and data the screen does not show |
| (c) The log alone, the row naming the trace | Nothing stored | The owner's point: the log is what a reader must not need |

**Choice:** (a). **Applied in the spec:** R-CUR-035.

### Q-CUR-314 · What Quader knows of an attempt goes to every reader, what the upstream wrote to who acts on it

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects. It applies the owner's line of [Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)
to the new members and does not change it.

Context: R-CUR-035 adds the bytes, the exchanges, the trace, the attempts and the stages. Each is either what Quader measured or decided,
or what the upstream wrote. The queue's readers are the readers of the repository (`downloadReader` of
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go): `read` on the repository's metadata).

| Option | For | Against |
|---|---|---|
| **(a) What Quader measured or decided to every reader; the host a redirect named goes with the upstream's words to a holder of `manage`, an administrator and the starter (chosen)** | The owner's line as he drew it: a reader sees why, who fixes it sees everything; the trace ID lets any reader hand the case to an administrator | A reader learns the upstream's status, bytes and timing |
| (b) Every new member only to `manage` and the starter | Least shown | A reader who started nothing sees no stages, the opposite of the order |
| (c) Everything to every reader | Simplest | Reverses the owner's choice of Q-CUR-268 |

**Choice:** (a). The address asked follows the configuration's consumer view since the owner's answer of 2026-12-21
([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)). **Applied in the spec:** R-CUR-036.

### Q-CUR-315 · A failed attempt writes no audit event and sends no notification

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: the brief of DL-WHY asked for every place a failed download is shown. The queue writes `remote.download.started`, `.retried` and
`.cancelled` (R-CUR-019), the metric `quader_remote_download_failures_total{repo,class}` counts failed attempts, and Quader has no
notifications of its own.

| Option | For | Against |
|---|---|---|
| **(a) None: the row holds the failure for 30 days, the metric counts it by class, an alert can be built on the metric (chosen)** | The audit log records acts of people and the system's decisions on them; a failure is a state, read where it is | An auditor does not find a failure in the audit log |
| (b) An event `remote.download.failed` per failed row | Searchable with the other events | Up to 60 client failures a minute per repository and replica would flood the log; the row says more |
| (c) A notification to the starter | Pushed to who cares | A notifications mechanism of its own, which no other part of Quader has |

**Choice:** (a). The metric's label `class` gains `upstream_invalid` and `configuration`. **Applied in the spec:** R-UI-299 (the places).

### Q-CUR-316 · A download's stages are the run's five steps, composed from what the row keeps

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: R-UI-299 shows a failed download in stages, as R-UI-288 shows a connection. A run plans (reads the documents that name the files),
admits each file through the gates, transfers it, verifies it and stores it ([background_download.go](../../internal/formathost/background_download.go),
`fillPath` of [mirror_host.go](../../internal/formathost/mirror_host.go)).

| Option | For | Against |
|---|---|---|
| **(a) Five stages, name and manifest, admission, transfer, verification, storing, composed by the API from the failure's step and the row's counters; a connection's failure is the reason of the stage it broke (chosen)** | Nothing stored twice; every row has them, old ones included; the reader sees how far it came | DNS, TCP and TLS are no stages of their own |
| (b) A stage per file | Every file's fate | Up to 1,000 rows in a row; against one scrollbar per page |
| (c) The connection test's stages (address, DNS, TCP, TLS, HTTP) for every request | The same view as R-UI-288 | A background request would measure DNS and TCP apart, on every request, for a view shown on failures |

**Choice:** (a). The connection's own stages stay the connection test's, which the failed stage's reason points to where the connection
broke ("Test connection" in the remote's settings). **Applied in the spec:** R-CUR-035, R-UI-299.

### Q-CUR-317 · A bound's value is the count where it is known, and where the reader stopped where it is not

Status: **Decided by the development agent on 2026-12-21** (building package DL-WHY-4) — selected from the options below; it stands
until the owner objects.

Context: R-CUR-034 says a bound carries `{"name", "limit", "value"}`, and Quader's sentence shows the value ("12,000 layers, more than
the 10,000 it reads"). Some bounds know the whole count (a parsed manifest's layers, a declared `Content-Length`, a spooled file's size);
others stop reading at the bound, so the true count is never seen (a body read through a limit, a capture of a role document).

| Option | For | Against |
|---|---|---|
| **(a) The exact count where it is known; else the count where the reader stopped, which is just over the limit (chosen)** | Every bound carries a value; the sentence stays true ("more than"); no extra read | A stopped reader's value is a lower bound, not the size |
| (b) Read on to the end to learn the count | The true size | Reads what the bound exists to refuse: the bound costs what it should save |
| (c) No value where the count is unknown | Never a partial number | The member and the sentence then have two shapes |

**Choice:** (a). **Applied in the spec:** R-CUR-034 (its status line).

### Q-CUR-319 · The earlier attempts are the counted ones, and a client's row carries its own

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-2) — selected from the options below; it stands until the
owner objects.

Context: R-CUR-035 carries the attempts before a failure in `earlier`. An attempt the upstream's rate limit ends is not counted
(Q-CUR-170), and a client's failed fetches of one download update one row (Q-CUR-19).

| Option | For | Against |
|---|---|---|
| **(a) Carry the counted attempts: a held one is not carried, a row that ends done carries none, a client's row carries its failures before, read under the row's lock (chosen)** | `earlier` matches the row's attempts; a long limit does not push the failures out of the ten | A hold before a failure is not listed; the row's failure says the hold while it holds |
| (b) Carry every end of an attempt, holds included | Every wait listed | A limit of hours writes a hold per look and fills the ten with them |
| (c) Carry nothing for a client's row | No read before its write | A client that fails over and over shows only its last failure |

**Choice:** (a). A client's entries all name attempt 1, as its row counts one attempt and its `occurrences`; their times tell them apart.
**Applied in the spec:** R-CUR-035.

### Q-CUR-320 · A failure still above its bound has its free texts cut

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-2) — selected from the options below; it stands until the
owner objects.

Context: R-CUR-035 bounds a failure at 8 KiB and drops the excerpt, then the earlier attempts. An address, a file and the exchanges'
addresses have no bound of their own: a path of kilobytes keeps a failure above 8 KiB without them.

| Option | For | Against |
|---|---|---|
| **(a) Then cut every free text (address, file, target, sentence, the exchanges' addresses, the limit's headers) to 512 bytes, ending it with "…" (chosen)** | The bound holds for every failure; the class, the code and the counts stay whole | The end of a path of kilobytes is not shown |
| (b) Keep the failure above the bound | Every byte | The bound is no bound; a row's write grows with an upstream's path |
| (c) Keep only the class and the code | Small | Loses why, for a path that is merely long |

**Choice:** (a). **Applied in the spec:** R-CUR-035.

### Q-CUR-321 · A client's earlier attempts are answered as kept, with their times

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-3) — selected from the options below; it stands until the
owner objects.

Context: a client's row counts one attempt and its `occurrences` (Q-CUR-19), so every entry of its `earlier` names attempt 1
(Q-CUR-319). The API could number them anew.

| Option | For | Against |
|---|---|---|
| **(a) Answer them as kept: attempt 1 each, told apart by `at` (chosen)** | The API says what the row holds; a script reads the same number the row's `attempts` says; nothing to keep in step | Ten entries with the same number |
| (b) Number them by their place, newest highest | Reads like a run's attempts | A number no row holds; the throttle (one write a minute) makes it no count of the client's failures |

**Choice:** (a). The screen names a client's entries by their time. **Applied in the spec:** R-CUR-036, `RemoteDownloadFailure.earlier`
of `api/openapi.yaml`.

### Q-CUR-322 · A preview's failure draws the limit's line

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-3) — selected from the options below; it stands until the
owner objects.

Context: R-CUR-036 gives a preview's refusal the extension `failure`, drawn by Q-CUR-268's line, which names a row's starter. A preview
starts nothing, so it has no starter.

| Option | For | Against |
|---|---|---|
| **(a) No starter, as the queue's limit: what the upstream wrote goes to a holder of `manage` or the system role `admin` (chosen)** | The line as it stands for the one other failure without a starter; a reader with the populate right learns no internal upstream's words by previewing | A previewer who then starts the download reads them on the row |
| (b) The previewer as a starter | The words one start away anyway | Opens H-4481's gap without a start: a preview fetches nothing to retry |

**Choice:** (a). Only an error of the upstream's kinds (`502`, `504`) carries `failure`; a `404` of the catalogue, its budget and a
refusal of the request keep their problem. **Applied in the spec:** R-CUR-036.

### Q-CUR-323 · A cancel keeps the row's failure and its earlier attempts

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-3) — selected from the options below; it stands until the
owner objects.

Context: a run cancelled while it ran wrote the row's failure `NULL` and lost its earlier attempts (R-CUR-035), while a waiting row's
cancel kept its failure. A cancel is a person's act, recorded as `remote.download.cancelled` (R-CUR-019); it has no class.

| Option | For | Against |
|---|---|---|
| **(a) The row keeps the failure it held, with its earlier attempts; the cancelled attempt itself is no entry (chosen)** | Both cancels alike; a **Retry** after it carries the attempts on; no class invented | The cancelled attempt is counted in `attempts` and listed nowhere |
| (b) A failure of its own for the cancel, a class `cancelled` | Every attempt listed | A class that is no failure, filtered and counted with them |
| (c) Keep `NULL` | Nothing to build | The attempts before are lost at a cancel |

**Choice:** (a). A run that failed a file before the cancel carries that failure, with the row's before it. **Applied in the spec:**
R-CUR-035.

### Q-CUR-324 · A failure breaks the stage of its step, and a failure of no file is the plan's

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-3) — selected from the options below; it stands until the
owner objects.

Context: Q-CUR-316 composes the stages from the step and the counters. A step of an exchange (`resolve` to `body`, `parse`) names no
stage: the plan's documents and the files are fetched alike.

| Option | For | Against |
|---|---|---|
| **(a) A failure without a file is the plan's (a run's timeout with files begun the transfer's); a file's failure is the stage of its step: `gate`, `verify` (also `parse`, a success whose content the format refused), `store`, every other step the transfer's (chosen)** | The run sets the file only from the first file on, so the rule is exact for every row, old ones included | A failure of the run's setup (the repository's read) shows as the plan's |
| (b) A stage named in the failure when it is written | Exact also for the setup | A member more, and no stages for a row written before |

**Choice:** (a). A done row that keeps a refusal says its counters: the gate failed only where it refused every file. **Applied in the
spec:** R-CUR-035.

### Q-CUR-325 · The address a failure names follows the configuration's consumer view

Status: **Decided by the owner on 2026-12-21**, his answer to the question of the plan DL-WHY: "Option A", the development agent's
favourite.

Context: by [Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)
every reader of the queue saw the address Quader asked (scheme, host, port, path), while the repository's consumer view leaves
`remote.url` out for a reader who may not read the configuration (R-REPO-010) and a bulk's line names the upstream to such a reader by
its preset or "the upstream" (R-CUR-018). A remote of an internal upstream (`artifacts.corp.example:8443`) showed its host to every
signed-in reader of an internal repository.

| Option | For | Against |
|---|---|---|
| **(a) Withhold the addresses from a reader who neither manages the repository, started the row, nor reads the configuration; the preset's name or "the upstream" in their place (chosen)** | One rule for the upstream's address: the settings, the bulk's line and the failure agree; an internal host stays with who configures or fixes it; the reader still sees the sentence, the status, the stage, the bytes and the trace ID | A reader who reports a failure cannot quote the host |
| (b) Every reader sees the address | Nothing to build | The settings hide what the failure shows |

**Choice:** (a), the owner's. To such a reader the API answers `address` and each exchange's `address` `null` with `addressWithheld`,
the preset's name as `upstreamName`, the limit's `upstream` as the preset's name or `null`, and `detail` composed again without the
engine's words where it named one of those hosts; what says why stays. The screen names the preset or "the upstream" in the
sentence, the line and a bulk's line (Q-CUR-168, whose name came only from the full document). A mirror's failures go only to readers of the configuration or of
`manage` (R-REPO-086), so they withhold no address. **Applied in the spec:** R-CUR-012, R-CUR-018, R-CUR-036. Code: `failureReader`,
`failureView` and `withheldDetail` of [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go),
`Failure.Sentence` of [sentence.go](../../internal/remotecuration/sentence.go), `failureSentence` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts). The address at a stored file, at its signatures
and in its receipt follows the same rule by [Q-CUR-344](#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view).


### Q-CUR-330 · A bound is named by a key of a closed list, and worded by the screen

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-9) — selected from the options below; it stands until the
owner objects.

Context: a bound carried its English words (`"name": "layers of a model's manifest"`), which the German sentence showed as they were, and
nothing held the words of the 50-odd places that mark a bound to a list.

| Option | For | Against |
|---|---|---|
| **(a) A key of a closed list: an opaque `errs.BoundKey` that only `errs` declares, one per distinct bound; the OpenAPI enum lists the keys; the screen has words per key and language, and says an unknown key without a name (chosen)** | The compiler refuses a bound without a key; a census test refuses a key made elsewhere; every language words every bound; the limit and the value stay numbers | A new bound adds a key in three places (the list, the enum, the words) |
| (b) Keep the English words, translate them on the screen by matching the text | Nothing changes on the server | A changed word breaks the translation without a failing build |
| (c) A key as a free string | Simple | A typo is a key the screen does not know, found by nobody |

**Choice:** (a). The keys are [bounds.go](../../internal/errs/bounds.go)'s; Quader's sentence (`detail`) takes each key's English words
from there; the screen's words are `boundWords` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts), a record over the enum, so a key without words
fails the web build. Every key says who raises its limit, and its unit ([Q-CUR-56420](#q-cur-56420--a-reader-names-the-bound-it-means-and-the-last-word-of-a-key-is-its-unit)). A key the screen does not know (a newer server) reads "Quader refused what the upstream sent: 12,000, more than
Quader's limit of 10,000." **Applied in the spec:** R-CUR-034, R-CUR-036. Tested by `TestR_CUR_034_EveryBoundNamesAKeyOfTheList` and
`TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes` (unit, under a second) and `download-words.spec.ts`.

### Q-CUR-331 · The version row and the top bar answer a failure as the queue's list does

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-9) — selected from the options below; it stands until the
owner objects.

Context: the tab **Upstream**'s version row and the top bar's downloads panel answered a failure's class and code alone (the panel also
its path), so they said a coarser sentence than the tab **Downloads** of the same failure: no host, no status, no bound.

| Option | For | Against |
|---|---|---|
| **(a) Both answer the failure in the list's form, drawn by the queue's reader line; the overview keeps a unit's failure as the queue keeps it, without the upstream's excerpt, headers and earlier attempts (chosen)** | One source: each place says the tab's sentence; one rule withholds the host (Q-CUR-325) | The overview's row grows by a bounded document (at most 16 KiB, a check of the column) |
| (b) Add the status, the host and the bound as members of their own | Small | A second form of the same facts, and a second place for Q-CUR-325's rule |
| (c) Keep class and code | Nothing to build | Three sentences for one failure |

**Choice:** (a). `Failure.Brief` of [contracts.go](../../internal/remotecuration/contracts.go) drops what the list does not answer; the
queue's `Failed` and the overview's unit (`upstream_download.failure`, migration 00331, which empties the table: pre-alpha) keep it. The
panel's reader is per repository: who manages it reads what the queue answers a manager, who reads its configuration the addresses, and
who started the queue row the download ran for what its starter reads. **Applied in the spec:** R-CUR-009, R-CUR-036;
[operations-and-observability.md](operations-and-observability.md) R-OPS-051, R-OPS-052; [api-and-ui.md](api-and-ui.md) R-UI-299.

### Q-CUR-332 · The tab Upstream names an upstream that is no preset as a failure does

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-9) — selected from the options below; it stands until the
owner objects.

Context: the page of a level the upstream does not have named the upstream by its host to every reader of the catalogue (H-4583), while
a failure withholds that host from the same reader (Q-CUR-325).

| Option | For | Against |
|---|---|---|
| **(a) The preset's name to every reader; the host to who manages the repository or reads its configuration; `null` to any other reader, and the screen says "The upstream" (chosen)** | Q-CUR-325's rule, one more place | The sentence of such a reader is less specific |
| (b) Never the host | Simpler | The administrator who fixes it loses the host |

**Choice:** (a). `catalogueUpstream` of [upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go);
`upstreamSubject` of [upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts). Closes H-4583 of
[../security/remote-curation.md](../security/remote-curation.md). **Applied in the spec:** R-CUR-009, R-CUR-036.

### Q-CUR-334 · The preview's timeout is a 504 the document declares

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-9) — selected from the options below; it stands until the
owner objects.

Context: the preview of a download answers `504` with the extension `failure` where the upstream's versions timed out (DL-WHY-3), and
`api/openapi.yaml` declared `502` alone.

| Option | For | Against |
|---|---|---|
| **(a) Declare `504` with the same problem as `502` (chosen)** | The generated clients and the screen know the answer | None |
| (b) Answer `502` for a timeout too | One status | A timeout is a gateway timeout; a script loses the difference |

**Choice:** (a). **Applied in the spec:** R-CUR-036. Tested by `TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy`.

### Q-CUR-337 · A running row's progress is read from its run

Status: **Decided by the development agent on 2026-12-21** (package DL-PROGRESS) — selected from the options below; it stands until the
owner objects.

Context: the owner saw a model download on the installation only in the top bar's panel; the tab **Downloads** showed its row without any
progress (2026-12-21: "Der Download hier läuft gerade auf der Installation. Das kann man aber nur im Download Menü erkennen. Fortschritt
sollte hier einen Fortschrittsbalken zeigen."). A row's counters settle at an attempt's end; the bytes as they go live in the running
downloads' overview (R-OPS-049), which the panel reads.

| Option | For | Against |
|---|---|---|
| **(a) The list and `GET downloads/{id}` answer `progress` of a running row, joined from the overview's live rows by `queueRow` (chosen)** | One source for both places; no write per chunk to the queue's table; one read per list that holds a running row | The figures are as fresh as the overview's publication (every two seconds by default, `proxy.upstream_downloads.publish_interval`) |
| (b) The run writes its bytes into the queue's row as it goes | The row alone answers | A write per interval on the queue's table, a second copy of the overview's numbers |
| (c) The screen reads the panel's list and joins it | No API change | The tab reads every running download of the instance; a reader of one repository is not a reader of the overview |

**Choice:** (a). `ReadRunningDownloads` of [store_pg.go](../../internal/fills/store_pg.go) reads the live rows alone; `runningProgress` of
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go) merges them (`fills.Merge`) and keeps a row's newest run. A list
without a running row reads nothing. **Applied in the spec:** R-CUR-012, R-CUR-018; [api-and-ui.md](api-and-ui.md) R-UI-299. Tested by
`TestR_CUR_012_ARunningRowCarriesItsRunsProgress`.

### Q-CUR-338 · A probe's content names every file's size

Status: **Decided by the development agent on 2026-12-21** (package DL-PROGRESS) — selected from the options below; it stands until the
owner objects.

Context: a queue run's total is the sum of the sizes its content named (R-OPS-049); while one named file has no size and has not begun,
the total is unknown. An Ollama model's content named no size at all, and an OCI tag's lost the sizes of a file it met twice, so the
panel drew no bar for the owner's model.

| Option | For | Against |
|---|---|---|
| **(a) The probe names each file's size where the manifest gives it: a manifest by the bytes read, a layer by its descriptor; a size learned later fills a 0 (chosen)** | The total is known from the run's start; the queue's byte bound refuses before a file is fetched, as R-REPO-065 says ("what goes beyond is not fetched") | A model above the remote's `maxArtifactBytes` (Ollama's default 150 GiB) is refused before its first byte, not during it |
| (b) The total grows as files begin | No probe change | The bar jumps back with every file; no time left |

**Choice:** (a). `probeBuilder.add` of [ollama/probe.go](../../internal/formats/ollama/probe.go) and `itemBuilder.add` of
[oci/mirror_plan.go](../../internal/formats/oci/mirror_plan.go). **Applied in the spec:** R-CUR-018; [api-and-ui.md](api-and-ui.md)
R-UI-211. Tested by `TestR_REPO_065_WhatAProbeOfOllamaIs` and `TestR_REPO_065_TheContentOfAProbedTagNamesItsSizes`.

### Q-CUR-339 · A running row's kept failure is an earlier attempt's

Status: **Decided by the development agent on 2026-12-21** (package DL-PROGRESS) — selected from the options below; it stands until the
owner objects.

Context: the owner's running model read "attempt 1 of 5" with a failure's sentence. A row keeps its last failure when it starts again and
when a person retries it (`RemoteDownloadStart`, `RemoteDownloadRetry`; a retry also sets the attempts back to 0), and the list showed
`failure` in its own column whatever the state.

| Option | For | Against |
|---|---|---|
| **(a) Keep the failure; the screen says a running row's present and leaves the earlier failure to its details (chosen)** | The details keep why the last attempt failed; the API stays one row's history | Each reader of the API reads the state before the failure |
| (b) Clear the failure when an attempt starts | The row holds only the present | The reason of the attempt before is gone while the next one runs, which is when it is asked for |

**Choice:** (a). `rowStatus` and `rowAttemptText` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts); the document's `failure` says it. **Applied in
the spec:** R-CUR-012, R-CUR-018; [api-and-ui.md](api-and-ui.md) R-UI-299. Tested by `download-words.spec.ts` ("A row's status") and
`remote-downloads.spec.ts`.

### Q-CUR-343 · A reader of some names sees the queue and the catalogue of those names

Status: **Decided by the development agent on 2026-12-23** (package SRF-QUEUE-1) — selected from the options below; it stands until the
owner objects.

Context: every list of packages is decided name by name (R-AUTHZ-034), but the queue, its bulks and syncs and the upstream catalogue asked
only for `read` on the repository. A token narrowed to some packages, or a level's reader of an unlisted generic remote, so read which other
packages the repository fetches, holds and refuses.

| Option | For | Against |
|---|---|---|
| **(a) Read the queue's distinct names, decide them as a listing does, and hand the readable ones to the statements of the list, the counts and the retry (chosen)** | Pages, cursors and counts are exact; one decision, the one every listing takes; a reader of everything pays nothing | One statement more for a partial reader, and up to 100,000 names decided in memory |
| (b) Decide a page after it is read | No new statement | Short pages, and counts that tell what is hidden |
| (c) The queue only for who reads the whole repository | Smallest change | A person with a narrowed token does not see their own download |

**Choice:** (a), with three cases:

1. **A named entry** (a row, a bulk or a sync of a package) is decided by its name alone, for its starter and a manager too: a narrowed
   token's holder is often both, and the narrowing is what they asked for.
2. **A read of the index** is shown to every reader of the queue: its `name` is a level of the upstream, which decides nothing about a
   package, and `409 index_read_failed` must say to anyone when to try again.
3. **A bulk or a sync of a sub-section** is shown to who reads the whole repository, who holds `manage` and who started it: its subject and
   its counters tell of names nobody can decide one by one.

The request rule of Q-CUR-283 comes first. Past 100,000 distinct names a partial reader's list says `incomplete`. Whether a caller reads
everything is answered carefully (`authz.ReadScope.Shape`): a token with a scope of its own, or an endpoint with exposure rules, is decided
name by name although it may read them all; the answer is the same, only slower. What the catalogue answers for a hidden name is what it
answers for a missing one, never `notAllowed` or `catalogue_not_indexed`.

`queue_names.go` of [internal/api/v1](../../internal/api/v1/queue_names.go), `RemoteDownloadNames` of
[remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql). **Applied in the spec:** R-CUR-005, R-CUR-009, R-CUR-010,
R-CUR-012, R-CUR-027; [formats/generic.md](formats/generic.md) R-GENERIC-018. What still shows is
[H-4859](../security/remote-curation.md#h-4859--a-reader-of-some-names-learns-that-others-exist). Tested by the cases R-CUR-005, R-CUR-009 and
R-CUR-012 name.

### Q-CUR-344 · The address a file was fetched from follows the configuration's consumer view

Status: **Decided by the development agent on 2026-12-24** (package SRL-UPSTREAMADDR-1) — selected from the options below; it stands until
the owner objects.

Context: a remote's settings and a failed download name an internal upstream only to who manages the repository or reads its
configuration ([Q-CUR-325](#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view)). Three places left out named
the full address to every reader of a stored file: the file's description (`upstreamUrl`, R-STOR-016), the origin of its signatures
(R-SIG-035) and its receipt attestation (R-SIG-051).

| Option | For | Against |
|---|---|---|
| **(a) The address goes to who manages the remote that holds the file or reads its configuration; every other reader is told it only where the remote's upstream was a preset of its format when the file was fetched and the remote asked without a credential of its own (chosen)** | One rule for the upstream's address everywhere; a public registry's address stays, also at a Bastion (R-BAS-106); no new member, no change of a screen | A reader who reports a problem with a file cannot quote the address. A remote that asks a public registry with an account names the address to its managers alone |
| (a1) As (a), also where the remote asked with its credential | A Docker Hub or Hub remote with an account for its limit keeps its addresses for every reader | The path of a private organization or bucket shows at a copy under another path, in its receipt and at a Bastion |
| (b) As (a), but the host of the address decides | Nothing to store | ghcr.io, registry.gitlab.com and github.com are hosts of presets, so the private path of an organization there would show |
| (c) Withhold it from every other reader and name the preset in a new member | The strictest | A new member and its words; the Bastion's pages lose the public addresses |
| (d) No code, a documented gap | Nothing to build | The settings hide what the file shows |

**Choice:** (a).

```mermaid
flowchart LR
  F["a file with an address"] --> P{"fetched from a preset,<br/>asked without a credential?"}
  P -- yes --> S["the address"]
  P -- no --> R{"does the file lie<br/>in a remote?"}
  R -- no --> N["none: null, or the member left out"]
  R -- yes --> M{"the caller manages the remote<br/>or reads its configuration?"}
  M -- yes --> S
  M -- no --> N
```

- **Public or not** is decided once, at the fetch, and stored with the file
  ([Q-CUR-93310](#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file)).
- **A fetch with the remote's credential is never public.** Docker Hub, ghcr.io, registry.gitlab.com, the Hub and github.com are
  presets and the root of a host that also holds private content, and no answer of theirs says whether the account was needed. What
  a remote asked with an account, a custom header, a client certificate or a key of `remote.sources` is told as any other upstream's
  address is: to who manages the remote or reads its configuration. In the remote the file's path names it anyway. At a copy under
  another path, in its receipt and at a Bastion it would name a private path to every reader, which is option (b)'s fault by another
  road. The price: a remote with an account only for the registry's limit names its addresses to its managers alone.
- **The repository** is the one the file lies in: the member behind a virtual one. A copy in a local repository keeps its address
  (R-STOR-019), and tells it only where it is public: who manages that repository reads no remote's configuration there.
- **What stays for everyone:** the file, that it was fetched, and when. Only a detail of the configuration is withheld; who reads the file
  is decided by the repository alone.
- **The receipt** is one signed document for every reader, so it names the address only where every reader is told it. A receipt
  issued before the rule is not signed again.
- **A lookup that fails** withholds the address. A file without one asks nothing.
- **An address withheld is no refusal.** Whether the caller manages the repository is asked as a question, which leaves no `authz.denied`
  in the audit log and counts no decision ([authorization.md](authorization.md) R-AUTHZ-029).

**Applied in the spec:** [storage.md](storage.md) R-STOR-016; [signatures.md](signatures.md) R-SIG-010, R-SIG-035, R-SIG-051;
[bastion.md](bastion.md) R-BAS-106. Code: `tellsUpstreamAddress` of [upstream_address.go](../../internal/api/v1/upstream_address.go),
`originOf` of [attest.go](../../internal/signing/attest/attest.go).
What still shows is
[H-5042](../security/remote-curation.md#h-5042--a-receipt-issued-before-the-rule-keeps-the-address-it-names).
Tested by `TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView`, `TestR_AUTHZ_029_WithholdingTheUpstreamsAddressRefusesNothing`
and `TestR_SIG_051_AnUploadNamesItsPrincipalAndAFillItsUpstream` (unit) and by the receipts of `TestR_SIG_053_AFilesAttestationWaitsForItsVerdictAndFollowsTheMalwareState` (integration area `signing`).

### Q-CUR-440 · The digest of a stored file is told only where the rules deliver the file

Status: **Decided by the development agent on 2026-12-24** (package SRI-CHECKSUM-1) — selected from the options below; it stands until
the owner objects.

Context: a remote can store a version its rules do not deliver (R-CUR-014). The file is refused, but its checksum file was answered from
the stored digest in three places: a generic remote, a Maven remote, and a virtual repository of either format over any remote. The answer
told that Quader has the file, and its digest.

| Option | For | Against |
|---|---|---|
| **(a) The format asks the rules of the repository that stores the file before it answers with the digest (chosen)** | One helper, no statement: the rules are in the replica's memory; stored and not stored become one answer | Every place that answers with a digest has to ask |
| (b) The engine's `Cached` reports an undelivered file as not stored | One place | More than forty callers ask it whether a file is stored, some to decide a fill or a revalidation |
| (c) A documented gap | Nothing to build | Nothing speaks for telling it |

**Choice:** (a).

- **On the remote** the answer is the one for a file that is not stored: a Maven remote answers the rules' `403`, a generic remote the
  upstream's `404`. A checksum file the upstream has is a file of its own on a generic remote and is decided by its own path.
- **Through a virtual repository** a member whose rules refuse the file is passed over, and the next member that serves it answers.
- **Under `/files/`** a Maven remote answers `404`, as for a file it does not store (`sidecarRead` of
  [sidecars.go](../../internal/files/sidecars.go), added on 2026-12-25 with SRI-RESOLUTION-1).
- **`UndeliveredFile`** of [delivery.go](../../internal/formats/delivery.go) is the one decision of a file: before a fill, at the serve
  point and here. It is an addition to the format contract, whose version stays 35.

**Applied in the spec:** R-CUR-003; [storage.md](storage.md) R-STOR-010; [formats/generic.md](formats/generic.md) R-GENERIC-025,
R-GENERIC-030; [formats/maven.md](formats/maven.md) R-MVN-012, R-MVN-014, R-MVN-016; [architecture.md](architecture.md) R-ARCH-008. Unit tests:
`TestR_GENERIC_025_NoDigestOfAFileTheRulesRefuse`, `TestR_GENERIC_030_AMemberWhoseRulesRefuseTheFileIsPassedOver`,
`TestR_MVN_012_NoDigestOfAFileTheRulesRefuse`, `TestR_MVN_016_AMemberWhoseRulesRefuseTheFileIsPassedOver`,
`TestR_STOR_010_ChecksumFiles`.

### Q-CUR-1350 · A query names no package the remote keeps from its upstream, and a search text is read word by word

Status: **Decided by the development agent on 2026-12-25** (package SRL-SEARCHGUARD-1) — selected from the options below; it stands until
the owner objects.

Context: R-CUR-002 promised the search guard for every forwarded search, and each format had to ask it. Conan, Go, VS Code, Cargo and
Ansible Galaxy did not, or only through a virtual repository: a search, a version range or a branch's `.info` told the upstream a name
that a block or a claim protects.

| Option | For | Against |
|---|---|---|
| **(a) The one place every query passes withholds a query about a package; a format whose search is a free text asks the guard for each word of it (chosen)** | No member added to the format contract; an exact name is judged exactly, so a block of `boost-*` keeps no version range of `boost` here; the kit holds every format to it | A format with a free text still has to ask; the kit's `Queries` finds the one that forgets |
| (b) One call in each format that lacks it | A few lines | The next format forgets it again; an exact name is judged with the stems of a typed prefix |
| (c) A documented gap | Nothing to build | R-CUR-002 already promises the guard |

**Choice:** (a), the host withholds a query about a package and the format asks for each word of a text.

```mermaid
flowchart LR
  Q["a client's query"] --> K{"about one package?"}
  K -- "yes: a range, a branch, a tag page" --> P{"the rules deliver it, and<br/>no global claim covers it?"}
  K -- "no: a typed text" --> W{"each word: kept away<br/>from the member?"}
  P -- yes --> U["upstream"]
  P -- no --> H["what the remote holds;<br/>Go: 403 with the reason"]
  W -- none --> U
  W -- one --> H
```

- **A query about a package** answers `formats.ErrOffline` in `remote.Query`, as for a remote that may not ask, so every format answers
  as it does without its upstream. A member's request asks no claim there: a pin rule may send a claimed name to the member (R-REPO-023),
  and only the virtual repository's resolution knows it.
- **A text's words** are the runs of characters a name of the format may hold, each as typed and without the punctuation at its ends. A
  word that is no name of the format keeps nothing away. In mode `onlyAllowed` a word no `allow` covers keeps the search here.
- **Conan's pattern** of one name is a query about a package ([Q-CONAN-1190](formats/conan.md#q-conan-1190--a-search-for-one-name-is-withheld-for-that-name-alone)). Any other
  gives every run of name characters it spells before the first `/`, not only its start: `*acme-secret*` names the
  recipe as `acme-secret*` does.
- **Ansible's role search** gives the words of all four parameters. A search kept here finds no role: a remote keeps no role search.

**Applied in the spec:** R-CUR-002, R-CUR-003; [architecture.md](architecture.md) R-ARCH-013;
[formats/conan.md](formats/conan.md) R-CONAN-019; [formats/ansible.md](formats/ansible.md) R-ANS-056;
[formats/cargo.md](formats/cargo.md) Q-CARGO-1650; [formats/vsx.md](formats/vsx.md) Q-VSX-1690; [formats/go.md](formats/go.md) Q-GO-1770.
Code: `withheld` of [query.go](../../internal/formathost/query.go), [searchguard.go](../../internal/formats/searchguard/searchguard.go),
`NameWords` of [pattern.go](../../internal/formats/conan/refs/pattern.go), `roleSearchKept` of
[role_search.go](../../internal/formats/ansible/role_search.go). Tested by
`TestR_CUR_002_AQueryNamesNoPackageTheRemoteKeepsFromItsUpstream`, `TestR_CUR_002_ASearchTextIsReadWordByWord`,
`TestR_CONAN_019_APatternOfAProtectedNameStaysHere`, `TestR_ANS_056_ASearchForAProtectedNameStaysHere` and kit check 23 (unit).

### Q-CUR-2660 · An exact name is kept from a member only where it is protected itself

Status: **Decided by the development agent on 2026-12-25** (package SRF-STEMNAMES-1) — selected from the options below; it stands until
the owner objects. Amended by [Q-CUR-18710](#q-cur-18710--a-virtual-repositorys-own-patterns-decide-its-lists-and-its-search-words): the patterns are
asked before `KeepsAway`'s shortcut.

Context: `Resolver.KeepsAway` answers for a typed word, so it also keeps the stem of a protected prefix: with a claim of `acme-*` the word
`acme` stays here, since a person may type it on the way to `acme-core`. The formats asked the same question about exact names, the hits of
a search and the names of a merged index among them. The public package `acme`, which its own request serves, was then missing from the
lists, and a package a rule allows inside a blocked section was too. Conan's search was the first to be corrected
([Q-CONAN-1190](formats/conan.md#q-conan-1190--a-search-for-one-name-is-withheld-for-that-name-alone)).

| Option | For | Against |
|---|---|---|
| **(a) One question for an exact name beside the one for a word: kept where `KeepsAway` holds the name and the member's rules do not deliver it or its own resolution leaves the member out (chosen)** | No member added to the format contract; a list names what the package's own request serves; nothing `KeepsAway` lets pass is asked again | A kept name costs a resolution in memory |
| (b) `KeepsAway` without the stems | One question | A typed `acme` goes to the upstream, which R-NUGET-016 rules out |
| (c) The name's resolution alone | Shorter | The resolution knows no delivery rules: a blocked name would be listed, or sent |

**Choice:** (a). `searchguard.KeepsPackage` is the question of a request, `Routing.KeepsPackage` the same one of an index built without a request (Conda, RubyGems).

```mermaid
flowchart LR
  T["a typed word, a pattern"] --> A{"KeepsAway:<br/>the name or a stem"}
  A -- yes --> H["stays here"]
  N["one exact name"] --> B{"KeepsAway"}
  B -- no --> S["asked for, listed"]
  B -- yes --> D{"the member's rules deliver it, and<br/>its resolution keeps the member?"}
  D -- yes --> S
  D -- no --> H
```

| Format | Judged as an exact name | Read as a word, stems included |
|---|---|---|
| npm | the hits of a search, the build tool's lookup | nothing: its search asks no upstream |
| NuGet | the hits of the v3 and v2 search and of autocomplete; a `packageid:` term and autocomplete's `id` that are one whole ID | every other term, `id:` and phrases included; the v2 query's texts |
| Cargo, VS Code | the hits of a search | the text of a search |
| Go | the module a checksum lookup through a virtual repository names | nothing |
| PyPI, Hex | the names of the project list, of `names` and of `versions` | nothing |
| Alpine, Conda, CRAN, Helm, RubyGems | the names of a merged index | nothing |

- A Go lookup is private where any member that relays the database keeps the module; a member the caller may not read at all counts as one
  that keeps it, once `KeepsAway` holds the name.
- A kept merge holds the answers for its names and is served while each is still the same, as before.
- Who may read the member is no part of the answer for a caller who reads anything in it; the format decides that per name.
- A name `KeepsAway` lets pass is not asked again, beyond the match of the patterns, so mode `onlyAllowed` costs no resolution for the
  names no rule allows.

**Applied in the spec:** R-CUR-002; [formats/nuget.md](formats/nuget.md) R-NUGET-016, R-NUGET-018; [formats/npm.md](formats/npm.md)
R-NPM-037; [formats/cargo.md](formats/cargo.md) R-CARGO-014; [formats/vsx.md](formats/vsx.md) R-VSX-031;
[formats/go.md](formats/go.md) R-GO-014; [formats/pypi.md](formats/pypi.md) R-PYPI-017; [formats/hex.md](formats/hex.md) R-HEX-019;
[formats/alpine.md](formats/alpine.md) R-APK-018; [formats/conda.md](formats/conda.md) R-CONDA-017; [formats/cran.md](formats/cran.md)
R-CRAN-020; [formats/helm.md](formats/helm.md) R-HELM-017; [formats/rubygems.md](formats/rubygems.md) R-GEMS-019.
Code: `KeepsPackage` of [searchguard.go](../../internal/formats/searchguard/searchguard.go), `keepsQuery` of
[search_remote.go](../../internal/formats/nuget/search_remote.go), `KeepsPackage` of
[withheld.go](../../internal/repository/withheld.go). Tested by
`TestR_CUR_002_AnExactNameIsKeptOnlyWhereItIsProtectedItself`, `TestR_CUR_002_AMergeKeepsAnExactNameOnlyWhereItIsProtectedItself` and, in both directions for each format,
`TestR_NPM_037_APackageBesideAProtectedPrefixIsListedAndLookedUp`, `TestR_NUGET_016_APackageBesideAProtectedPrefixIsAskedForAndListed`,
`TestR_NUGET_018_APackageBesideAProtectedPrefixIsListed`, `TestR_CARGO_014_ACrateBesideAProtectedPrefixIsListed`,
`TestR_VSX_031_AnExtensionBesideAProtectedPrefixIsListed`, `TestR_GO_014_AModuleBesideAProtectedPrefixIsLookedUp`,
`TestR_PYPI_017_AProjectBesideAProtectedPrefixIsListed`, `TestR_HEX_019_APackageBesideAProtectedPrefixIsListed`,
`TestR_APK_018_APackageBesideAProtectedPrefixIsServed`, `TestR_CONDA_017_APackageBesideAProtectedPrefixIsServed`,
`TestR_CRAN_020_APackageBesideAProtectedPrefixIsListed` and `TestR_HELM_017_AChartBesideAProtectedPrefixIsListed` (unit); the builds of
Conda and RubyGems by the areas `condavirtual` and `rubygemsvirtual` (integration), where the local member claims a prefix beside a name
the remote serves.

### Q-CUR-9860 · A lookup passes over a level whose read failed lately and names it

Status: **Decided by the development agent on 2026-12-27** (package GAP-44) — selected from the options below; it stands until the owner
objects.

Context: a miss named the first level whose index is not read (Q-CUR-301). While that level's read had failed within the hour, every
lookup named it again, so a package of a later level was not found: where an upstream serves `CRB` with an error, `extras` was not read. Which
level failed is known to the queue alone, the format knows what is read.

| Option | For | Against |
|---|---|---|
| **(a) The format names every unread level in the remote's order; the engine leaves out those whose read failed within the hour, answers the next one as `index` and the ones left out as `failedIndexes` (chosen)** | One rule for every format; an API client gets the same answer as the screen; one query per miss, none for a package found | The contract's field changes its form |
| (b) The view goes on by itself to the level after the failed one | No change of the server | The view does not know the later levels; each client would need the rule |
| (c) A failed level counts as read for the hour | Small | The answer would say that no index lists the name, and not that one is missing |

**Choice:** (a).

```mermaid
flowchart LR
  F["the format: unread levels<br/>in the remote's order"] --> E{"the engine: did its read<br/>fail within the hour?"}
  Q["the queue: the newest failed row<br/>of each level"] --> E
  E -- no --> I["index: the first of these"]
  E -- yes --> X["failedIndexes: level, retryAt,<br/>the row and its failure"]
```

- A level with a row that waits or runs is not passed over: `index` names it, and the start answers `409 already_queued` with the row.
- The hour is `IndexFailureHold`, the same as a start's `409 index_read_failed`; after it the level is `index` again.
- The failure is drawn by the caller's rights as in the queue: who may not read an address or the upstream's words does not get them here.
- A package found carries no `failedIndexes`: the answer does not say what other levels hold. The view that ran the reads keeps the levels
  its lookup left out and names them beside the package ([api-and-ui.md](api-and-ui.md) Q-UI-20610).
- Debian names one suite (Q-CUR-298): when its read failed, the answer names it in `failedIndexes` and no next level.

**Applied in the spec:** R-CUR-007, R-CUR-009, R-CUR-010; [decisions.md](../decisions.md) ADR-931.
Code: `passOver` of [catalogue.go](../../internal/remotecuration/catalogue/catalogue.go), `FailedIndexes` of
[service.go](../../internal/remotecuration/queue/service.go), `withFailedIndexes` of
[upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go). Tests:
`TestR_CUR_007_ALookupPassesOverALevelWhoseReadFailedLately`, `TestR_CUR_007_AMissNamesTheLevelsItPassedOver`,
`TestR_CUR_011_AReadOfTheIndexThatFailedAnswersTheNextStartForAnHour` (unit), the subtest R-CUR-007 of the area `rpmremote` (integration).

### Q-CUR-18550 · The catalogue remembers a folder the upstream refuses or does not have

Status: **Decided by the development agent** on 2026-12-30 (package SRF-REFUSEDFOLDERNOTE-1), selected from the options below; it stands
until the owner objects.

Context: a search or a lookup of a Conda or an Alpine remote reads an index of each of its folders (a channel's subdirs, the directories the
remote names). Which folders there are is known from the upstream's answers alone, one for each form of the index.

| Option | For | Against |
|---|---|---|
| (a) The catalogue notes a folder once it is settled as refused or missing in every form, for `notFoundTtlSeconds` (chosen) | One note with one period; the upstream is asked less; a refusal stays the upstream's refusal; what a stopped call learned is kept; no order of folders is assumed | What the upstream mends or adds shows after the note's end |
| (b) Beside it a note of the whole remote for a minute, and rules by which the two remove each other | Mended access shows within a minute | Two notes to explain; a reading over several calls loses what it learned |
| (c) End the reading early once `noarch` and one more subdir are refused | No memory | A guess about which subdirs a channel has; nothing for the channel that reads well |
| (d) Nothing | No work | The budget is spent on folders that are not there |

**Choice:** (a). A folder of a Conda or an Alpine remote whose every index the upstream answered `404` or `410`, or refused
([Q-CONDA-69390](formats/conda.md#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof),
[Q-APK-61900](formats/alpine.md#q-apk-61900--a-refused-index-of-a-directory-is-passed-over-and-is-missing-only-with-a-proof)), is noted as
soon as that is known, for the remote's `notFoundTtlSeconds`. A folder with a refused form and no form found counts as refused.

```mermaid
flowchart LR
  D["a document of a folder"] --> S{stored?}
  S -- yes --> C["the copy"]
  S -- no --> N{noted?}
  N -- missing --> M["not there"]
  N -- refused --> R["the refusal, which needs<br/>the proof of this reading"]
  N -- no --> U["the upstream, paid"] --> E{"every form answered,<br/>none found?"}
  E -- yes --> W["note the folder"]
```

- A noted refusal needs the proof of every reading as a fresh one does, and an answer out of a note renews none. A call that ends early
  keeps what it noted, so the next one asks for the rest.
- The note is the replica's own observation (`catalogue_folder_notes`, 4,096 entries), keyed by the remote, its `config_version` and the
  folder. `notFoundTtlSeconds: 0` keeps none, and a call the search guard withholds neither reads nor writes one. The shadowing check does
  not read it (R-REPO-048), nor does a mirror pass or a download's run.
- A platform or a directory the upstream adds, or gives access to, is seen after the note's end; a saved change of the remote's settings and
  a flush of the caches end the notes at once, a cache invalidation (R-REPO-045) does not.

**Applied in the spec:** R-CUR-008, R-CONDA-016, R-APK-017; [decisions.md](../decisions.md) ADR-951. Code:
[folder_notes.go](../../internal/formathost/folder_notes.go), `Folders.Done` of
[folders.go](../../internal/mirror/discover/folders.go).

### Q-CUR-18710 · A virtual repository's own patterns decide its lists and its search words

Status: **Decided by the development agent on 2026-12-30** (package SRF-VIRTEXCLUDETERM-1) — selected from the options below; it stands
until the owner objects. Amends [Q-CUR-2660](#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself).

Context: the search guard read the exclude patterns of a nested virtual repository and not those of the addressed one, so a word the
addressed repository excludes went to a member's upstream. A list asked for the name's resolution, which knows the patterns, only where a
claim, a pin rule or a delivery rule already kept the name: it could name a package the same repository answers with `404`.

| Option | For | Against |
|---|---|---|
| (a) As it is | No work | A client picks a listed version and gets `404` |
| (b) Resolve every name of a merged list | No rule of its own | A resolution for each of a list's names |
| **(c) Both halves in the core: a list's name is matched against the patterns, and an exclude pattern keeps its word here (chosen)** | One place; a further format gets it without a line | A match per name, only where a repository has patterns |

**Choice:** (c).

| Pattern of the addressed repository, of a nested one on the member's chain, or of the member | A list's name | A word or a name a search sends to an upstream |
|---|---|---|
| exclude `corp-*` | `corp-x` is not listed | `corp-x` and the word `corp` stay here |
| include `react*` | only its names are listed | nothing stays here: the list says what is delivered, not what is secret |

- A pattern is read in the member's names, as for a request: for a member that is a remote of Docker Hub in both names of an official image
  ([Q-OCI-29060](formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides)).
- A format whose patterns match paths has no name to match: nothing changes there.
- `KeepsQuery` is the question for an exact name that is sent (NuGet's one whole ID, the module of a Go checksum lookup). It asks no include
  list: a NuGet query names several IDs, and a `404` would call a public Go module private. `KeepsName` asks none either: a role's name is
  not the package an include list names.
- A kept merge is keyed by the repository's version and asks its name decisions again when it is read, so none outlives a changed
  pattern, a nested repository's included. A stored build (Conda, RubyGems) is of the serving versions of the repository, of the nested
  ones and of the members, so the change of any of them asks for the next build.

**Applied in the spec:** R-CUR-002; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-005, Q-REPO-588;
[formats/go.md](formats/go.md) R-GO-014.
Code: `AdmitsThrough` of [virtual.go](../../internal/repository/virtual.go), `keepsPackage` and `keptFromMember` of
[withheld.go](../../internal/repository/withheld.go), `KeepsPackage` and `KeepsQuery` of
[searchguard.go](../../internal/formats/searchguard/searchguard.go), `virtualSearch` of
[virtual_read.go](../../internal/formats/conan/virtual_read.go), `rolesKept` of
[virtual_roles.go](../../internal/formats/ansible/virtual_roles.go). Tests:
`TestR_CUR_002_AVirtualRepositorysPatternsDecideItsListsAndItsSearchWords`,
`TestR_CUR_002_ThePatternsOfAVirtualRepositoryDecideAListedName`, a `TestR_REPO_005_…OfAVirtualRepositoryFollow…` in each format with a
merged list or a search of its own and `TestR_REPO_005_ARoleTheVirtualRepositorysPatternsRefuseIsNeitherListedNorServed` (unit), the last
subtest of the area `cranvirtual` (integration).

### Q-CUR-27530 · A failed download names a remedy only where its bound says who raises it

Status: **Decided by the development agent** on 2026-12-30 (package SRF-BOUNDSENTENCE-1), selected from the options below; it stands until
the owner objects.

Context: every refusal with the code `upstream_item_too_large` read "A Maintainer or Owner can raise the limit in the repository's
settings". That holds for the repository's limit on a file alone. The bounds of an archive's reader carried no mark, so a screen could not
name them, and a format whose answer has another code reads as the upstream's failure.

*How the screen learns that a reader's bound was crossed*

| Option | For | Against |
|---|---|---|
| **(a) The bound's mark, set once in the shared readers and found through every wrapper (chosen)** | R-CUR-034's own rule; a format that uses the shared readers is right without doing anything; no code a client reads changes | A key in four places each |
| (b) A code of its own for a reader's bound | One code, one sentence | A second mechanism for the same; every format with another code has to change it; no numbers |
| (c) A second sentence, picked from the words of `detail` | The web app alone | Breaks without a failing build (Q-CUR-330); class, side and step stay wrong |

*When a remedy is named*

| Option | For | Against |
|---|---|---|
| **(a) Only where the bound says who raises it (chosen)** | A place nobody marked says too little, never something false | The limit on a file needs keys of its own |
| (b) The code's sentence stays the file limit's, and a census keeps every other raise marked | Q-REPO-742 stays as it was | A wrapper passes on whatever bound its reader met, which no census sees |
| (c) No remedy at all | Never false | R-UI-299 asks for what helps |

*What the sentence says where nobody raises the limit*

| Option | For | Against |
|---|---|---|
| **(a) "No setting raises this limit." (chosen)** | True, and ends the search through the settings | Names nobody to turn to |
| (b) Beside it, whom to report the package to | A next step | The owner has set no support channel for an installation's users |
| (c) Nothing | Shortest | The reader looks for a setting that does not exist |

*How who raises a bound reaches the screen*

| Option | For | Against |
|---|---|---|
| **(a) Two members of `bound`, from the key's entry or the mark (chosen)** | One place for the server's sentence, a script and the screen; a mark can differ from its key | Two members more |
| (b) A table in the screen | No change of the API | The same said twice; a key cannot differ by format |

**Choice:** (a) in each. `errs.BoundKey` holds who raises the bound and the setting; a format whose archive limit is a setting says so at its
mark (NuGet; its ratio and its `.nuspec` only where the operator lowered them, since their defaults are their maximum). The shared readers,
NuGet's and Alpine's mark every bound; the ratio's value is where the reader stopped, so a sentence says "more than". The entry a reader stood at
is the upstream's word: it stands in `detail` alone, and a reader without the upstream's words gets the sentence without it
([Q-CUR-268](#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)). A reader's refusal is at the step `parse`, also
one that the replica remembers; the size of a file is refused at `body`. A bound or an unreadable document after a 2xx ends an upstream's
rate limit, as [Q-CUR-172](#q-cur-172--the-limits-time-is-the-upstreams-else-the-queues-back-off-then-one-row-asks-first) words it, and Quader's refusal is remembered at once (R-REPO-040). **Applied in the spec:** R-CUR-034;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040, Q-REPO-742; [api-and-ui.md](api-and-ui.md) R-UI-299. Tested by
`TestR_CUR_034_AnArchivePastTheRatioIsQuadersRefusalInEveryFormat`, `TestR_CUR_034_ALimitOnTheSizeOfAFileSaysWhoRaisesIt`,
`TestR_CUR_034_EveryBoundOfAnArchiveIsMarked`, `TestR_CUR_034_EveryBoundNamesAKeyOfTheList` (unit) and `download-words.spec.ts`.

### Q-CUR-27540 · A call of the catalogue names the bound that was crossed

Status: **Decided by the development agent** on 2026-12-30 (package SRF-CATWORDING-1), selected from the options below; it stands until
the owner objects.

Context: the engine answered every answer past a bound with the name of `proxy.catalogue.max_document_bytes`. A format reads some answers
under a smaller bound of its own, and a repository can have one: whoever then raised the setting named changed nothing.

| Option | For | Against |
|---|---|---|
| **(a) Whoever applies a bound words it, and the engine passes the words on with their mark (chosen)** | True in every case; a new bound of a format needs nothing in the catalogue | The detail of a format's bound is the remote engine's sentence |
| (b) One sentence without a name | Never false | Nobody learns which bound it was, or that a setting raises it |
| (c) The engine compares the mark's limit with its setting | One place | It does not know which bound was in force where two are equal; an unmarked refusal stays wrong |

**Choice:** (a). The lent upstream names the setting where the catalogue's own bound was in force, and marks it as an operator's. An error with
a bound, whatever its code, or with the code `upstream_item_too_large` becomes `catalogue_answer_too_large` with its own detail and itself
as the cause, and is counted `too_large`. Composer's document past a bound is `upstream_item_too_large` (502 as before); only one Composer could
not read either is `upstream_error`. **Applied in the spec:** R-CUR-008. Tested by `TestR_CUR_008_TheCatalogueEngine`,
`TestR_CUR_008_ACallNamesTheBoundThatWasCrossed`, `TestR_CUR_008_ADocumentThatIsNoneIsTheUpstreams` (unit).

### Q-CUR-36950 · An ask needs read of the artifact it asks for

Status: **Decided by the development agent** on 2026-12-30 (package SRF-REQUESTFETCH-1), selected from the options below; it stands until
the owner objects.

Context: an ask writes an entry and starts the examination, a fetch from the upstream (R-CUR-015). The read of the repository, which every
operation of the requests starts with, is a read of metadata: `content:metadata-read` passes it, and so does a read of some names.

| Option | For | Against |
|---|---|---|
| **(a) `read` of the artifact of the name and version asked for (chosen)** | One rule: who could not download it once allowed does not ask for it | An auditor files no request, whose result he could not use |
| (b) An ask without that read writes the entry and starts no examination | An auditor may ask | It still writes; one more reason of `examinationRefused`; a name outside the asker's still answers what the rules and the upstream say of it |

**Choice:** (a). It is decided on the canonical name and version, before the rules, the guard and the upstream are asked, so its
refusal says nothing of the subject. The populate right is not asked: who may not fill the cache is whom a request serves. The read
is decided on the package, without a path, as a download ahead decides it: a reader whose grant or token narrows paths asks for
nothing, and a pattern of names decides as it does for a download. The lists, an entry's view and the withdrawal keep the read of
the repository. **Applied in the spec:** R-CUR-005, R-CUR-015. Tested by `TestR_CUR_015_AnAskNeedsReadOfWhatItAsksFor` and
`TestR_CUR_005_AnAskNeedsReadOfTheArtifactAskedFor` (unit).

### Q-CUR-46530 · A lookup says whether the caller may download the package

Status: **Decided by the development agent on 2026-12-31** (package SRF-REQUESTBUTTON-1) — selected from the options below; it stands
until the owner objects.

Context: an ask and a download into the cache need `read` of the artifact (R-CUR-005), and the read of the repository, which opens the tab,
is a read of metadata. The screen offers an act only to who has it.

| Option | For | Against |
|---|---|---|
| **(a) One member of the package's answer, `mayDownload`, decided on the package's name as an ask for it is (chosen)** | The screen and the ask are decided on the same read, per caller and per name; one member | One question more to the decision point per lookup, in process |
| (b) The button stands disabled, with the reason | The act is known to exist | A control nobody there can use, and it says who may what |
| (c) A member of the capabilities (`GET …/upstream`) | One place for the caller's rights | Wrong for a grant or a token narrowed to some names |

**Choice:** (a). The answer's facts of the upstream are cached for all callers, its decisions never: they are made for each answer. It is a
question, which writes no audit event; the act asks the server again and is audited there. A caller who holds `manage` acts by that right,
as before.

**Applied in the spec:** R-CUR-009. Code: `mayDownload` of
[upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go), `MayRead` of [access.go](../../internal/api/edge/access.go),
`mayTake` of [upstream-package.ts](../../web/src/app/features/repositories/upstream/upstream-package.ts). Tests:
`TestR_CUR_009_ThePackageSaysWhetherItsFilesMayBeDownloaded`, and "who may not download the package is offered no Request" of
[remote-upstream.spec.ts](../../web/src/app/features/repositories/upstream/remote-upstream.spec.ts).

### Q-CUR-46470 · What a reader of Quader's refuses is Quader's refusal, whatever its wrapper says

Status: **Decided by the development agent on 2026-12-30** — it stands until the owner objects. Built: `errs.RefusalOf` and
`errs.WithOwnRule` ([errs.go](../../internal/errs/errs.go)), `describe` ([failure.go](../../internal/proxy/failure.go)), `accept` and
`admitBody` ([refused.go](../../internal/proxy/refused.go), [fetch.go](../../internal/proxy/fetch.go)), `failed`
([tx.go](../../internal/meta/postgres/tx.go)). Test: `TestR_CUR_034_AFailureSaysWhoseItIs` and
`TestR_REPO_040_AFileQuaderRefusedIsNotFetchedAtEveryRequest` (unit), one assertion at each format's test of a refused file,
`TestR_REPO_040_ATransferThatBrokeOffIsNotRemembered` and `TestR_CUR_034_ATransferThatBreaksOffIsNoRefusalOfTheArchive` (unit),
`TestFillHook` (integration, `proxy`), `TestR_OLL_012_*` (`ollamaremote`), `TestRead` (`postgres`).

Context: a format answers its client in its own words and code when a reader refuses a file. The failed download took its class from that
code, so a refusal of Quader's could read as the upstream's, against R-UI-299.

| Option | For | Against |
|---|---|---|
| (a) The verdict is read once, where a failure is described, through the cause chain, with one mark for a rule that has no reader's error as its cause (chosen) | One place; a new format is covered without a line of its own; no client's answer changes | A file that is damaged at the upstream reads "Quader does not accept" too; the details say what was refused |
| (b) Each adapter marks its own refusals | Each format says exactly what it means | About 250 places; one forgotten calls Quader's rule the upstream's, and nothing shows it |
| (c) Each place tells a rule of Quader's from a broken file | The sentence would be exact | A reader cannot tell a damaged archive from one its client still reads |
| (d) A code per format | A search finds the format | Many codes for one sentence |

**Choice:** (a). It goes before the classification by the last answer of
[Q-CUR-311](#q-cur-311--an-unspecific-code-is-classified-by-the-exchange-the-attempt-saw-and-a-bound-by-a-mark-it-carries), as a bound's mark
does; a parser's error without a type stays what Q-CUR-311 makes of it. A bound stays a bound.

- **One neutral sentence.** The class says whose refusal it is, that asking again changes nothing, and where the reason stands. The reason
  is the reader's own sentence, in the details.
- **It is remembered at the first refusal**, five minutes on the replica
  ([Q-REPO-744](repositories-and-proxy.md#q-repo-744--a-replica-remembers-for-five-minutes-that-it-refused-a-file)), also where the format
  read the body while it checked the answer's head. A corrected file under the same address waits that long at most; a person's **Retry**
  asks at once.
- **A transfer that breaks off is the connection's failure.** A format that reads the body while it arrives hands the body's own error on
  without a type; the engine keeps the first failure of a body that the check of the head reads. What a reader had said of the half file is
  not believed.
- **Quader's own database** is typed where a transaction and a read end, with its cause kept: `internal`, `500`, not remembered. A marker
  read by the engine alone would have been a second vocabulary beside `errs`; making every untyped error of a hook Quader's would have
  retried what a parser refuses.

**Applied in the spec:** R-CUR-034; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040 and Q-REPO-744;
[architecture.md](architecture.md) R-ARCH-019.

### Q-CUR-56420 · A reader names the bound it means, and the last word of a key is its unit

Status: **Decided by the development agent on 2026-12-31** (package SRF-BOUNDKEYS-1) — selected from the options below; it stands until the
owner objects.

Context: every bound of a shared reader carries a key. A format that words a refusal itself ("the document has more than 100,000 lines")
finds the mark in the cause of its error, and a document crosses one of several bounds. The numbers of a bound are bytes, times or things.

*How a reader finds its bound*

| Option | For | Against |
|---|---|---|
| **(a) `errs.BoundIs(err, keys…)`: the mark, if it is one of these (chosen)** | Every other bound passes on with its own name; a new mark changes no reader | The reader names its keys |
| (b) `errs.BoundOf` alone, the key compared by each reader | No new function | A reader that forgets the comparison says something untrue of the next bound |

*How the unit reaches the sentence*

| Option | For | Against |
|---|---|---|
| **(a) The last word of the key: `_bytes`, `_ratio`, else a count (chosen)** | A script, the server and the screen read the same rule; a key cannot disagree with itself | A key's name is held to the rule |
| (b) A member `unit` of `bound` | Explicit | One more member that can contradict the key |

**Choice:** (a) in each. A size is said as a size ("a model's manifest is 6.0 MiB, more than Quader's limit of 4.0 MiB"); one that reads as
the limit is said without its value ("is larger than"). `decoder_window_bytes` has a sentence of its own. `BoundOf` stays for what is true
of any bound (the engine's class, a wrapper that passes the reader's words on); a census lists these places.
**Applied in the spec:** R-CUR-034, Q-CUR-330; [architecture.md](architecture.md) Q-ARCH-1587, Q-ARCH-1598; [formats/composer.md](formats/composer.md). Tested by
`TestR_CUR_034_EveryLimitOfADocumentReaderNamesItself`, `TestR_CUR_034_ABoundReadsAsASizeOrACount`,
`TestR_CUR_034_EveryBoundNamesAKeyOfTheList` (unit) and `download-words.spec.ts`.

### Q-CUR-66930 · A renamed package is said once, and its waiting rows are not tried

Status: **Decided by the development agent on 2026-12-31** (package SRF-HFMOVEDSHOWN-1) — selected from the options below; it stands until
the owner objects. Code: `skipRenamed` of [service.go](../../internal/remotecuration/queue/service.go), `RemoteDownloadSkipWaiting` and
`RemoteDownloadBulkNote` of [remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql). Tests:
`TestR_CUR_011_OneRowSaysThatThePackageHasAnotherName`, web units `download-words.spec.ts` and `remote-downloads.spec.ts`.

Context: a bulk makes one row a version. The upstream's answer that a package has another name holds for all of them.

| Option | For | Against |
|---|---|---|
| (a) The first row that is told ends the package's waiting rows as `skipped`; the bulk keeps the sentence (chosen) | One request and one sentence; the count of the rows stays whole | A code of its own for a renamed package |
| (b) The rows go on under the current name | The files arrive | The current name is another package with rules, claims and an examination of its own, which nobody chose |
| (c) The bulk is cancelled | No new rule | A person's cancellation and the upstream's answer read the same, and a row beside the bulk goes on |

**Choice:** (a). `upstream_package_mismatch` stays for a file that names another package than the one asked for. A row that runs already ends
by itself. **Applied in the spec:** R-CUR-011, R-CUR-034; [formats/huggingface.md](formats/huggingface.md) R-HF-002.

### Q-CUR-79730 · A row says whether the caller may act on it

Status: **Decided by the development agent on 2026-12-31** (package SRF-RETRYBUTTON-1) — selected from the options below; it stands until
the owner objects.

Context: a retry or a cancel of a row a probe or a client caused needs the right to download that row's version (R-CUR-005), and the list
shows a row to who reads its name in the metadata. The screen offers an act only to who has it.

| Option | For | Against |
|---|---|---|
| **(a) One member of the row, `mayAct`, for the act its state has, answered by the function that decides the act (chosen)** | The button and its answer cannot differ, per caller, name and version | One question more to the decision point for each row, in process |
| (b) The screen asks `POST /authz/check` for every row | No new member | The check knows neither the delivery rules nor `cacheFillAction`; at most 100 rows a call |
| (c) Two members, `mayRetry` and `mayCancel` | Each act apart | A row's state has one act; the second member says nothing the screen can use |

**Choice:** (a). It is a question: a page of rows writes no audit event and runs no statement for it. The act asks the server again and is
audited there. **Applied in the spec:** R-CUR-012, R-CUR-018. Code: `offersAct` and `mayActOnRow` of
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), `action` of
[remote-downloads.ts](../../web/src/app/features/repositories/downloads/remote-downloads.ts). Tests:
`TestR_CUR_012_ARowSaysWhetherTheCallerMayActOnIt`, and "a row offers Retry or Cancel only where the server says the caller may act on it"
of [remote-downloads.spec.ts](../../web/src/app/features/repositories/downloads/remote-downloads.spec.ts).

### Q-CUR-92810 · A version counts as stored in whatever spelling the repository holds it

Status: **Decided by the development agent on 2026-12-31** (package SRF-CATALOGUECANON-1) — selected from the options below; it stands until
the owner objects.

Context: the catalogue names a version by the format's canonical form (R-CUR-006), while a remote of some formats stores the text its
upstream writes: Composer's `v1.2.0` for `1.2.0`, Cargo's `1.0.0+b1` for `1.0.0`, Pub's `0.0.01` for `0.0.1`.

| Option | For | Against |
|---|---|---|
| **(a) One lookup for every answer: the stored texts and their canonical forms (chosen)** | The rows, the verdicts, the preview and the queue say the same of a version; nothing is stored anew | The canon runs over the stored versions of the names asked |
| (b) Each remote stores the canonical form | One text everywhere | The clients of those formats read the upstream's text back from Quader |
| (c) A second column with the canonical form | The database compares | A migration and one more value to keep for an answer that folds a page of names |

**Choice:** (a). A stored text stands for itself. Where several stored texts fold to one form and none of them is written in that
form, the first in byte order has it. A text that is no version of the format is found by that text alone. A row of the queue is
looked up by its text, then by its canonical form, since a request may be typed in another spelling. **Applied in the spec:**
R-CUR-009,
[H-5018](formats/pub.md#h-5018--a-remote-whose-upstream-lists-another-spelling-than-the-canonical-one-keeps-that-spelling). Code:
`heldVersions` of [upstream_catalogue_api.go](../../internal/api/v1/upstream_catalogue_api.go), `previewCounts` and `queuedUnits` of
[remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go). Tests:
`TestR_CUR_009_AVersionHeldUnderAnotherSpellingCountsAsStored`, `TestR_MAL_039_AQueuesRowFindsItsStoredVersionAsTyped`.

### Q-CUR-93310 · Whether every reader may be told a file's address is decided at the fetch and stored with the file

Status: **Decided by the development agent on 2027-01-01** (package SRF-ADDRSTORED-1) — selected from the options below; it stands until
the owner objects.

Context: every reader is told the address of a file a remote fetched from a preset of its format without a credential of its own
([Q-CUR-344](#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view)). The address stored is the last one
after redirects, so its host does not say whether the remote was one: a public registry's download ends at a host of its own. The fetch is
the one moment that knows, and the file's row is the one thing that travels with the file.

| Option | For | Against |
|---|---|---|
| **(a) The answer is stored with the file at its fetch, and a manager or a reader of the configuration is told any other address only in the remote (chosen)** | The file keeps its answer through a copy, a move, a restore and a change of the upstream; no lookup for a public address | A migration, and a column in every statement that carries the address |
| (a2) The remote's id is stored, and that remote is asked at each read | The remote's managers are told the address at a copy too | Asks the configuration of now; a deleted remote answers nothing; a join for every description |
| (b) The repository the file lies in is asked at each read | No column | Neither the repository nor its configuration of now is what the file was fetched with |
| (c) A copy drops the address | No column | Loses the provenance a copy carries (R-STOR-019), and says nothing of a changed upstream |

**Choice:** (a).

```mermaid
flowchart LR
  A["a remote fetches a file"] --> B{"its upstream is a preset and<br/>it sends no credential<br/>at this moment?"}
  B -- yes --> T["address, public"]
  B -- no --> O["address, not public"]
  T --> K["copy, move, trash, restore,<br/>a change of the upstream:<br/>the answer stays"]
  O --> K
```

- **The settings the request was sent with decide**, not those of a change that came while it ran: the upstream, and whether a
  credential went with them. An account the configuration declares counts as the settings' own (R-REPO-077).
- **An address a document named** is public only on the upstream's own host or on a host the preset names; a redirect's end is free.
- **The address and its answer are one value** in the commit of a file (`items.UpstreamAddress`), so no writer sets one without the other.
- **A document of a remote** (an index, a README) is no file of it, but a copy makes one of it. Its cache entry therefore keeps the answer
  beside the address, and the copy takes both.
- **A local repository has no configuration reader for it.** The upstream is a setting of the remote, so the privileged path ends there. The
  remote's own managers see the address at the file in the remote.
- **No row is filled by the migration.** The presets are data of the program and not of the database, and a guess from the host would be
  option (b) of Q-CUR-344. A file stored before is told to who manages the remote or reads its configuration until it is fetched anew.
- **Content fetched again unchanged** changes no row, so its answer is the one of the fetch that stored it.
- **A later account changes no row.** A file fetched without one keeps its public address. One fetched with one stays withheld after
  the account is removed, until its content is fetched anew.
- **A linked file** (content the remote holds under another path) was not asked. Its answer is the one a fetch would get now.

**Applied in the spec:** Q-CUR-344; [storage.md](storage.md) R-STOR-016, R-STOR-019; [signatures.md](signatures.md) R-SIG-010, R-SIG-051;
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025. Code: `fetchedFrom` and `openAddress` of
[metadata.go](../../internal/proxy/metadata.go), `SendsCredential` of [client.go](../../internal/proxy/upstream/client.go), `UpstreamAddress` of [commit.go](../../internal/items/commit.go), `tellsUpstreamAddress` of
[upstream_address.go](../../internal/api/v1/upstream_address.go), `originOf` of [attest.go](../../internal/signing/attest/attest.go),
migration [00427](../../internal/meta/postgres/migrations/00427_upstream_public.sql). Tests: unit
`TestR_STOR_016_AFetchedAddressIsPublicWhereTheUpstreamWasAPreset`,
`TestR_STOR_016_AClientSaysWhetherItAsksWithTheRepositorysCredential` and `TestR_STOR_016_TheUpstreamsAddressFollowsTheConfigurationsView`;
integration `TestR_STOR_016_WhoIsToldAnAddressIsDecidedAtTheFetchAndKeptWithTheFile` (area `genericremote`), and a copied document in the copy's
case of the area `conanremote`.

### Q-CUR-94100 · A download Quader held back itself says so

Status: **Decided by the development agent on 2027-01-01** (package SRF-BUSYTEXT-1) — selected from the options below; it stands until the
owner objects. Code: `describeWait` of [failure.go](../../internal/proxy/failure.go), `serviceSentence` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts). Tests:
`TestR_CUR_034_APreemptionIsQuadersAndNamesNoUpstream`, web unit `download-words.spec.ts`.

Context: an attempt can end because Quader held it back: the replica had no memory free to read the file (`server_busy`), a client's fetch
took the repository's background slot (`preempted`), or the circuit waits for a pause the upstream asked for (`upstream_pause`,
[Q-REPO-219730](repositories-and-proxy.md#q-repo-219730--a-circuit-a-429-opened-says-that-the-upstream-asked-for-a-pause)). The row names a class, a side and a
sentence.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `preempted` and `server_busy` are `internal`, `upstream_pause` is `circuit_open`, each with a sentence of its own (chosen) | Label, side and sentence say the same | Nobody looks for a fault at the upstream or in the server's log | `internal` holds waits beside faults |
| (b) A class `waiting` of its own | One more value of the closed list | The label says it alone | Every reader of the list learns a class whose side is that of `internal` |
| (c) Another sentence under the same class | The label still names the upstream | The smallest change | Label and sentence contradict each other |

Choice: (a). Rationale: the code carries the difference, the class the side. The queue's limit reads the code
`upstream_rate_limited` alone, so none of the three holds the repository's other rows.

The class beside a row's failure is worded by its code (`failureLabel`): "Pause the upstream asked for" ("Vom Upstream erbetene Pause") and
"Held back by Quader" ("Von Quader zurückgehalten"); the filter **Failure** keeps the class's own words.

### Q-CUR-94110 · A run that waited for its turn is no attempt, and a running one says until when it waits

Status: **Decided by the development agent on 2027-01-01** (package SRF-PACEWAITSHOWN-1) — selected from the options below; it stands until the
owner objects. Code: `Failure.AwaitsTurn` of [contracts.go](../../internal/remotecuration/contracts.go), `settle` of
[decide.go](../../internal/remotecuration/queue/decide.go), `turnWaits` of
[background_download.go](../../internal/formathost/background_download.go), `Tracker.Waits` of
[tracker.go](../../internal/fills/tracker.go). Tests: `TestR_CUR_011_ARunThatWaitedForItsTurnIsNoAttempt`,
`TestR_CUR_011_ARunThatOnlyWaitedThroughTheJobsTimeIsAnAttempt`, `TestR_CUR_011_ARunSaysThatItWaitsForItsTurn`,
`TestR_CUR_011_ARunAwaitsATurnOnlyWhileOneOfItsWaitsIsOpen`, `TestR_OPS_049_AUnitSaysUntilWhenItWaitsForItsTurn`,
`TestR_REPO_3270_TheDownloadOfAWaitingRequestSaysUntilWhen`, `TestR_CUR_011_TheRowCountsOnlyItsAttempts`, web unit `download-words.spec.ts`.

Context: a run of the queue takes a turn of the remote's pace only where a client's would still be free
([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-3270), and gives its background slot to a client that needs it (R-REPO-055).
It then waits inside itself and asks again, and it ends when the job's 30 minutes are over. The upstream refused nothing and was not asked.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The run waits and its download says until when; a run that ends in such a wait leaves the row waiting, its attempt not counted (chosen) | `held` with `turn_waits`; the top bar and the tab say that it waits | The attempts count what failed; a reader sees why nothing moves | A run holds its place and a worker while it waits; one that stored nothing in the job's time counts as an attempt, so the row ends after `proxy.downloads.max_attempts` of them |
| (b) The run ends at each wait for a turn, and the row waits | The worker's place is free meanwhile | Nothing sleeps in a worker | Each run reads the documents that name its files again, so that a slow pace's turns go to them |
| (c) The wait is a failed attempt | One rule for every end of a run | Nothing to explain | A busy repository's downloads end `failed` although no upstream refused them |

Choice: (a). Rationale: an open circuit, a full spool and a full memory stay counted: the first is the upstream's failure, the others are
states an administrator must see. The repository's limit is not written, since the turns are the host's and the next row may have one.

The sentence of a wait that was the row's last attempt leaves out what the next attempt does (`lastWaitSentence` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts)): "The repository's settings limit how many requests
a minute it sends its upstream, and none was free."

### Q-CUR-108150 · Of an image with a request, what no delivered tag holds is withheld

Status: **Decided by the development agent on 2027-01-01** (package SRF-IMAGEWITHHELD-1) — selected from the options below; it stands until the
owner objects. Code: `SetContent`, `Content` and `ContentOf` of [withheld.go](../../internal/remotecuration/withheld.go), `withContent` of
[list.go](../../internal/remotecuration/requests/list.go), `WithheldContent` of [oci](../../internal/formatdata/oci/withheld.go) and
[ollama](../../internal/formatdata/ollama/withheld.go). Tests: `TestR_CUR_015_WhatNamesNoVersionIsWithheldUnlessADeliveredVersionHoldsIt`,
`TestR_CUR_015_ContentIsReadAtTheFirstQuestion`, `TestR_CUR_015_ContentNobodyCanReadIsAnError`, `TestR_CUR_015_WhatNoDeliveredTagHolds`,
`TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone`.

Context: a version that waits for a decision is the deciders' alone
([Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has)). An image and a model store their
manifests and blobs under a digest: the path names the package and no tag.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Show what a delivered tag holds and withhold the rest, read from the reference tables (chosen) | Q-CUR-283 for files without a version, one set for every view, and the registry's rule for a manifest by its digest (R-OCI-038) | A view names nothing a pull would not get, whichever way content lost its tag | A statement per format, read by the views that show files; an untagged manifest is withheld while the request stands |
| (b) Decide such a file by its package: withheld while no tag of it is delivered | No read | Nothing to build | One delivered tag shows what the waiting one holds |
| (c) Withhold what the examination recorded as its files | No statement per format | One source for every format | The record names layers another tag shares, is bounded, and is missing for a tag stored before the request |
| (d) Refuse a blob by its digest unless a delivered tag holds it | Decides the protocol too ([H-1724](../security/remote-curation.md#h-1724--a-blob-of-a-refused-tag-can-be-fetched-by-its-digest-when-the-image-is-partly-allowed)) | One rule for views and pulls | A walk of the references at every blob a client pulls |
| (e) Withhold what withheld tags hold and no other tag does | A request changes nothing else | Nothing a reader listed before goes | What no tag holds is shown: the image a waiting tag named before its stored document was renewed |

Choice: (a). Rationale: the references say which tag holds which content, so what a delivered tag holds stays shown. What no
delivered tag holds is what the registry refuses by its digest, so a view shows no more than a pull gets.

| Held by | A reader who does not decide |
|---|---|
| a delivered tag of the name, whatever else holds it: the tag's manifest, those of its platforms, their configs and layers, what is attached to them | is shown it |
| withheld tags alone | gets `404`, and no row or count |
| no tag: what a tag named before it moved, a manifest fetched by its digest alone | gets `404`, and no row or count, as the registry refuses that manifest by its digest |

This holds for a name with a request whose tags the rules decide one by one: a rule for a tag, or a range of the image's allow. Where
the rules deliver every tag of the name nothing is withheld by content, and a name withheld whole is withheld by its name. A tag the
upstream no longer offers still holds what it held. The set is read at the first question about such a file, by the files view, the
malware finds, the signatures' lists and the findings lists, and never for a caller who decides. Every other format's files name
their version. The repository's used bytes count what waits, for every reader:
[H-3701](../security/remote-curation.md#h-3701--an-asker-learns-of-its-examination-through-what-the-examination-is-not).
**Applied in the spec:** R-CUR-015; [formats/oci.md](formats/oci.md) R-OCI-038, [formats/ollama.md](formats/ollama.md) R-OLL-016,
[malware-scanning.md](malware-scanning.md) Q-MAL-178, [vulnerability-scanning.md](vulnerability-scanning.md) Q-VULN-374.

### Q-CUR-123680 · A package withheld whole is answered like a missing one

Status: **Decided by the development agent** on 2027-01-02 (package SRF-WITHHELDNAME-1) — selected from the options below; it stands
until the owner objects.

Context: a package none of whose stored versions is delivered is the deciders' alone while its request waits
([Q-CUR-283](#q-cur-283--a-requests-examination-tells-only-the-deciders-what-the-upstream-has)). Its page, its versions and its images
are separate reads, and the last two take a cursor.

| Option | For | Against |
|---|---|---|
| **(a) Every read of the package answers `404 package_not_found`, whatever its order, filter or cursor (chosen)** | One answer for a name that is withheld and a name that is not stored | An empty page behind a cursor asks once more whether the package has a version the caller sees |
| (b) An empty list with `200` | No further question | The list of a name that is not stored is a `404`, so the two differ |

**Choice:** (a). `Scope.packageRead` asks the examination of the scope, so one place decides the name for every page of its versions;
`foundBehind` gives a page behind a cursor the answer of the first page. Who decides the remote sees the package with its versions,
marked not delivered. **Applied in the spec:** R-CUR-015. Code: [service.go](../../internal/packages/view/service.go),
[images.go](../../internal/packages/view/images.go). Tests: `TestR_CUR_015_ThePagesOfAPackageWithheldWholeHoldNoVersion`,
`TestR_CUR_015_ARequestIsExaminedAllowedOrDeclined`, `TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone`.

## What this does not cover

- [H-1720](../security/remote-curation.md#h-1720--a-search-tells-the-upstreams-operator-what-people-look-for) to
  [H-1729](../security/remote-curation.md#h-1729--a-reader-learns-what-is-being-examined),
  [H-1841](../security/remote-curation.md#h-1841--the-usage-overview-does-not-name-who-started-a-bulk),
  [H-1881](../security/remote-curation.md#h-1881--a-limit-without-a-time-is-probed-about-twelve-times-in-six-hours) to
  [H-1883](../security/remote-curation.md#h-1883--a-reader-of-the-queue-sees-that-the-upstreams-quota-is-used-up-and-when-it-returns),
  [H-2020](../security/remote-curation.md#h-2020--a-restore-to-a-point-before-allow-stored-refuses-the-packages-it-allowed) and
  [H-2021](../security/remote-curation.md#h-2021--a-large-allow-stored-writes-as-many-audit-events-and-webhook-deliveries): the gaps of
  this page's mechanisms, on its security page.
- [H-2030](#h-2030--a-syncs-reads-of-the-upstream-have-no-budget-over-time),
  [H-2033](#h-2033--the-byte-bound-of-the-syncs-is-read-at-a-look) and
  [H-2034](#h-2034--a-dispatch-without-the-remote-engine-does-not-see-that-a-repository-is-offline): the gaps of the downloads kept in sync
  (R-CUR-027).
- [H-4481](../security/remote-curation.md#h-4481--the-starter-of-a-row-reads-an-internal-upstreams-words-without-reading-the-configuration) and
  [H-4482](../security/remote-curation.md#h-4482--a-secret-the-scrub-does-not-know-reaches-who-reads-the-upstreams-words): the gaps of a
  failure's details (R-CUR-035, R-CUR-036), on the security page.

- [H-2200](#h-2200--a-debian-package-of-the-upstream-shows-no-long-description-homepage-or-relations) to
  [H-2203](#h-2203--a-collections-readme-reads-its-whole-docs-blob): what the tab Upstream shows of a package not stored (R-CUR-028).
- [H-4859](../security/remote-curation.md#h-4859--a-reader-of-some-names-learns-that-others-exist): what a reader of some names still learns
  of the others (Q-CUR-343).
- [H-5042](../security/remote-curation.md#h-5042--a-receipt-issued-before-the-rule-keeps-the-address-it-names):
  what a receipt issued before the rule says of the address its file was fetched from (Q-CUR-344).
- The conditions of a curation policy and their wizard (SEC-009 to SEC-011), curation across sites (SEC-040, REPL-061).
- Rules of a local or a virtual repository.
- PyPI and every other format that does not exist (R-CUR-023).
- [H-4261](../security/remote-curation.md#h-4261--a-helm-index-the-catalogue-cannot-keep-is-read-whole-at-each-call) and
  [H-4265](../security/remote-curation.md#h-4265--a-failed-read-of-the-index-is-fetched-again-by-try-again-or-by-a-lookup-after-an-hour) on the
  security page.

### H-2030 · A sync's reads of the upstream have no budget over time

Component: the expansion of a sync's run (R-CUR-027), which reads through the worker's upstream as every bulk's does
(`downloadUpstream` with no row), not through the catalogue engine. Subject: an upstream that a repository with many syncs asks. Live,
bounded. What bounds it: the interval of the repository (at least five minutes), `proxy.downloads.max_syncs_per_repository` (100), one run
of a sync at a time, the queue's running rows (`per_repository`) and the upstream's own limit, which holds the queue (R-CUR-011); a run
without news costs one read of the package's versions (and for OCI a `HEAD` per tag it takes). It does not spend
`proxy.catalogue.requests_per_minute`, so 100 syncs of a section at the shortest interval are about 100 reads of the upstream every five
minutes plus what a section's levels page. What makes it real: an upstream whose anonymous budget is smaller than that.

### H-2033 · The byte bound of the syncs is read at a look

Component: `remote.syncs.maxBytes` (Q-CUR-246). Subject: the storage of a repository with a bound. Live. The bound is compared with the
folded counter (R-STOR-003) when a run would start, not while it runs: a run started below it stores up to its own `maxBytes`, and the
counter lags its fold. What makes it real: a bound close to the repository's size and runs of large versions.

### H-2034 · A dispatch without the remote engine does not see that a repository is offline

Component: the look of the dispatch at a due sync (R-CUR-027). Subject: an offline remote (R-REPO-030). Dormant: the task runs on the
queue `dispatch` (Q-ARCH-1106), which a `worker` claims, and a worker builds the remote engine. A process that runs the task without it
(a role that claims the queue `dispatch` and builds no engine) treats the repository as online: the run starts, its expansion fails or
its rows end `skipped`, and the sync's last outcome reads `started`. What makes it real: such a role running the queue `dispatch`.

### H-2200 · A Debian package of the upstream shows no long description, homepage or relations

Component: the catalogue of a Debian remote (R-CUR-028, Q-CUR-262). Subject: a reader of the tab Upstream. Live. The parse of the indexes
keeps the short description and not the long one, the `Homepage` or the relations; `deb_remote_descriptions` is not written (Q-CUR-62).
The tab says that they are shown once a version is stored. What closes it: the parse keeps them (a migration, and the parse of
`Translation-en`).

### H-2202 · A README address the repository does not reach costs a unit of the budget

Component: the catalogue's lent upstream (R-CUR-008, Q-CUR-265). Subject: the repository's and the person's catalogue budget. Live. The
lent upstream spends the unit before the client refuses the host, as for every catalogue request; nothing is sent. What makes it real: a
NuGet feed whose template names another host, opened many times within the cache period (the answer is cached for its period).

### H-2203 · A collection's README reads its whole docs-blob

Component: the Ansible Galaxy catalogue (R-CUR-028). Subject: the catalogue's budget of bytes and the replica's memory. Live. The Galaxy
serves the README of a version only inside its `docs-blob/`, which carries the documentation of every plugin (210 KiB for osism.sonic
2.0.1, several MiB for the largest collections); it is read whole up to its 16 MiB bound, and only the README is kept.
