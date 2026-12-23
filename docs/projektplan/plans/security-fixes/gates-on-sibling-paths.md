# Security fixes · A read or download gate missing on a second road to the same content

One group of [the plan of the security review's fixes](../security-fixes-plan.md): its planner's reading of each finding in the
code and its packages. The order across groups, what two groups share and what the orchestrator settled stand in the plan;
where this page and the plan differ, the plan holds.


Read at main `089f8c4ae3`. Read only: nothing was built, run, measured or changed. Every line below was read; what was not is said under Notes.

## Verdicts

| Finding | Verdict | Read at | Note |
|---|---|---|---|
| SR-009 | holds | `internal/api/v1/remote_downloads_api.go:94` (`downloadReader`: the coordinate names the repository and no package), `:1025`, `:1141`, `:1342`, `:1363`, `:1403` (`rowHidden`); `download_syncs_api.go:88`; `upstream_catalogue_api.go:81-115`, `:324` (`hidden`), `:462`, `:529`; `upstream_readme_api.go:37` | The door is asked once for the repository, with neither `Listing` nor a name. So a caller who reads some names only sees every row, bulk, sync, catalogue hit, version list and verdict, and a caller who reads an `unlisted` generic remote only by its level gets the list R-GENERIC-018 refuses it. The delivery requests' list is not affected: it shows a reader only their own entries. |
| SR-013 | holds | `internal/files/download.go:49-151` (`Stat`); `internal/formats/oci/servecheck.go:17`; `internal/formats/oci/paths.go:66`; `internal/formats/oci/exposure.go:263`, `:300`, `:360` | The exposure of a digest is decided by reach, in the OCI handlers only. `/files/` and the items operations of the management API use one service that never asks it. Live only on a further endpoint with exposure rules on which an administrator switched `files` or `api` on. |
| SR-030 | holds | `internal/files/copy.go:515-567` (`decideUnits`), `:579-625` (`refuseUnit`); `internal/items/copy.go:252-317` (planning) | Only the action on the source is asked: neither the patterns, the examination's withheld files, the format's serve check, the delivery rules, the malware and vulnerability gates nor the signature gate. The two sibling roads that link existing content both ask them (`servable`, `linkable`). A move asks `delete` and never `read` per item, although no action implies another (R-AUTHZ-001). |
| SR-036 | holds | `internal/malware/malware.go:256-275` (`Combine`); `internal/malware/job/job.go:720-752` (`verdict`), `:493`, `:536`; `internal/malware/modelcheck/zip.go:124-161` | `Combine` turns every `limits_exceeded` clean, whatever `Limit` says. The worker already keeps the limit, so what the fix needs is there. A zip whose `data.pkl` is harmless is called clean although no member beside it was looked at. |
| SR-037 | holds | `internal/formats/oci/signatures_gate.go:133-150` (`IsImage`); `internal/formats/oci/manifest/model.go:63-90`; `internal/meta/postgres/queries/vuln_image.sql:7-24` | Only the `artifactType` half of the model exemption is a bypass. The exemptions for attachments (every layer must be an attachment's), for build caches (by config type) and for the empty config are not. |
| SR-038 | holds | `internal/vuln/evaluate/scope.go:95-134` (`Claim`), `:271`; `internal/app/wire_vuln.go:164-167`; `internal/vuln/enforce/enforce.go:153-168` | Reaches a local repository with `matchPublicAdvisories: auto` (the default) that does not claim the name itself: `local.autoClaim: false`, an automatic claim skipped or at the limit, or a claim removed. It hides the public finding there, a known-malicious entry included, and lifts the missing-data block. |
| SR-206 (rider, Low) | holds | `internal/virtual/engine.go:165`; `internal/repository/routing.go:328` (`routeAnyFormat`), `:402` (`RemoteRefused`) | The comment says a member's global claims "hold at the member itself"; nothing on the files road of a virtual files repository asks them. |
| SR-281 (rider, Info) | holds | `internal/files/examined.go:67` | A probe that did not end answers "not hidden" even when all 200 files it read are withheld. |
| SR-136 (rider, Low) | holds | `internal/files/copy.go:579-600` | The messages carry `f.Source` of files the caller may not read. |
| SR-211, SR-212 (riders, Low) | hold | `internal/files/copy.go:159-217` (`prepareCopy`); `internal/files/trash.go:61-73` (`TrashRepo`) | A refused action is answered before anyone asks whether the caller may know the repository. |
| SR-237 (rider, Low) | holds | `internal/files/copy.go:579-625`; the siblings `internal/files/deploy.go:189`, `deploy_checksum.go:94` | A copy never asks `maxUpload(target)`. |
| SR-271 (rider, Info) | holds | `internal/api/v1/remote_downloads_api.go`, `downloadError` | The 409 `already_queued` carries the row whatever `rowHidden` says of it. |
| SR-099 (looked at, Low) | does not hold as reachable | `internal/authz/exposure.go:475-483` | The code reads as reported, but an endpoint with exposure rules admits no write at all (`CeilingReadOnly`): the mount is refused at its own `deploy` before the link is considered. The report should say "not reachable, kept safe by the read-only ceiling". |

## Packages

The question of the task was whether one place can ask the gates for every road. Two places can, and the packages follow them:

- **`internal/files`** (SRF-FILES-1, then SRF-COPY-1): every road by path reads its item through `s.items.Live` or a listing. One question asked there covers `/files/`, the items operations, search, sidecars, deploy by checksum and copy.
- **the queue's and catalogue's setup in `internal/api/v1`** (SRF-QUEUE-1): every handler goes through `downloadReader` or `catalogueSetup`, and every row through `rowHidden` or `hidden`.

The other three are not the same mechanism (a verdict, a kind, a scope). Each has its one place already and is wrong inside it.

### SRF-FILES-1: The raw files view and the items operations hide what an endpoint's rules, a request's examination and a global name claim hide everywhere else

- **Findings:** SR-013 (riders: SR-206, SR-281)
- **Size:** L (up to two days): one new question in `internal/files` with about ten callers, a refactoring of the OCI reach so it no longer needs a protocol request, and one rule in the routing.
- **What is built:** The rule afterwards: beside the decision on the path, `internal/files` asks one question of every stored item and folder it shows, serves, links or counts: "does this repository keep it from this caller". What is kept is answered as a path that holds nothing.
  1. **One question instead of `withheldIn`, `hides` and `hidesFor`.** A small value, read once per request and repository (`s.keptFrom(ctx, c, repo, via)`), with one method for a path or a page of rows. It holds three things:
     - what an examination withholds, as today (`examined.go`);
     - a remote whose name a global claim covers (`Routing.RemoteRefused`), for a remote read by its files road;
     - what the endpoint does not expose of content named by a digest (point 2).
     A system subject and a holder of `manage` keep today's exemption for the examination only. The endpoint's rules bind them as they do in the protocol.
  2. **The format answers for its digests.** An optional capability of the format contract, reached through `FilesSeam` as `ServeCheck` is: given the repository, the paths, the endpoint's exposure view with its fingerprint and name, and the repository addressed, it says which paths are not exposed. OCI is the one format that decides exposure by reach, so it alone implements it. `reachIn`, `hiddenDigest` and `hiddenReference` take these values instead of a `*formats.Request`; the protocol's callers build them from the request. The rendition key stays the same, so both roads share one cached set. No view (no endpoint, mode `all`, the built-in scan endpoint) costs nothing. Rules without a view stay closed, as `endpointFacts` hands them over.
  3. **Every caller asks it.** Those that ask today (`Children`, `visibleRows`, `resolveItem`, `servingMember`, search, `Stat`, `Folder`, sidecars) and those that do not: `servable` (deploy by checksum), `Hold`, `listedMembers`. For a virtual repository the member's own answer counts, with the virtual repository as `via`.
  4. **A refused remote member is dropped in the routing** (SR-206): `routeAnyFormat` drops a remote member whose own classified name (`req.Members`) a global claim covers, with a reason of its own. The plan, the cache tier and the explanation then agree, as `routeOf` already does for the other formats.
  5. **The folder probe** (SR-281): a probe that did not end is hidden when every row it read is withheld. It is shown only when a shown row was seen.
  6. **Held in place by a test**: the package may call `s.items.Live` only in the helper that asks the question and in the listed write paths (`deploy.go`, `delete.go`, `links.go`). A new read road that forgets it fails there.
- **Decisions** (the development agent's; recorded as decision blocks):

  Where the exposure of a digest is asked for the files road:

  | Option | For | Against |
  |---|---|---|
  | (a) A capability of the format that `internal/files` asks with the endpoint's view **(recommended)** | One rule and one cached set for both roads; a later format with content by digest gets it by implementing it; holds for the items operations too | `reachIn` loses its request parameter, so the OCI handlers change mechanically |
  | (b) Refuse `_manifests/` and `_blobs/` of an OCI repository on every endpoint with rules | A few lines | Also hides what the rules expose; the endpoint's listing would differ from the protocol for no reason a user could see |
  | (c) `ServeCheck` gets the endpoint | Reuses a hook | `ServeCheck` runs on the caches' and scanners' roads, which have no endpoint, and it is asked after a listing has already named the entry |

  Where a global claim's refusal is asked for a virtual files repository: in the routing **(recommended)**, since plan, cache tier and explanation read it from there; asking in the engine alone would leave the explanation saying "served".
- **Where:** `internal/files/examined.go` (becomes the one question), `download.go` (`Stat`, `Folder`, `Hold`), `children.go`, `children_merged.go` (`listedMembers`), `properties.go`, `search.go`, `sidecars.go`, `deploy_checksum.go` (`servable`), `formats.go` (the seam); `internal/formathost/hooks.go`; the contract package `internal/formats` (the optional capability); `internal/formats/oci/exposure.go` and its callers, `servecheck.go`; `internal/repository/routing.go` (`routeAnyFormat`, a drop reason) and `explain.go`.
- **Tests:**
  - Unit in `internal/files` with the fakes that exist: a table over the roads (stat, download, listing, search, sidecar, checksum deploy, hold) times the three things that keep; bytes; milliseconds.
  - Unit in `internal/formats/oci`: the existing fixture graph asked through the capability gives the answers of the protocol's question; bytes; milliseconds.
  - Unit in `internal/repository`: `routeAnyFormat` drops the refused remote and keeps the local one; milliseconds.
  - Unit: a probe of more than 200 withheld rows is hidden, with one shown row it is shown; milliseconds.
  - Integration in `endpoints`, one case: an OCI repository with two tags of one-byte layers, one exposed. The hidden tag's manifest and layer answer 404 by `/files/` and by the items operation, the exposed ones 200, on an endpoint with both surfaces on. A few hundred bytes, about one second on a stack that already runs.
  - No client, no e2e leg. The cost is the same with 25 formats.
- **Gate:** `files`, `endpoints`, `oci`, `ocilocal`, `ociremote`, `ocivirtual`, `genericremote`, `genericvirtual`, `virtual`, `repository`, `api`, `conventions`. No migration, no chart, web or image gate.
- **Docs:** `docs/spec/endpoints.md` R-EP-014 (it already promises that the items operations decide the same way; now they do); `docs/spec/formats/oci.md` R-OCI-057 (the files road and its code); `docs/spec/repositories-and-proxy.md` R-REPO-023 "Remote refusal" (a virtual files repository). `docs/security/endpoints-and-exposure.md`, `oci-registry.md`, `remote-curation.md` (the examination). `docs/developer/files.md`, `endpoints.md`, `format-capabilities.md`. H-3341 (`docs/spec/formats/oci.md`) and H-1724 (`docs/security/remote-curation.md`) are **left**: the bound of 100,000 rows now also bounds this road.
- **Depends on / collides with:** nothing blocks it. SRF-COPY-1 changes the same package and comes after it. It shares no file with SR-001, SR-002, SR-003-004 or KEY-LIST. SRF-OCI-1 and the scanners group's SRF-IMG-1 change other files of `internal/formats/oci` and run the same areas.
- **For the owner:** none

### SRF-COPY-1: A copy or move carries a file into another repository only when you could download it from where it lies

- **Findings:** SR-030 (riders: SR-136, SR-211, SR-212, SR-237)
- **Size:** L (up to two days): the change of code is moderate, but it reaches every format's copy, the job, the messages and the manual.
- **What is built:** The rule afterwards: content enters another repository by reference only when the caller could download it from the source at that moment. It is what a deploy by checksum and an OCI blob mount already ask.
  1. **The source's gates in `decideUnits`**, per source file, in this order: what the repository keeps from the caller (the question of SRF-FILES-1), the include and exclude patterns, the format's serve check, then the gates with `Hold`. `servable` in `deploy_checksum.go` is the correct sibling; its body becomes the shared helper and answers with the refusal's code instead of a yes or no.
  2. **What is withheld is absent**: it is dropped at planning, so a version that is withheld whole answers 404 as a path that holds nothing. Everything else refuses its unit with the code the download would answer, as `Hold` returns it (`malware_found`, `malware_check_pending`, `vulnerability_blocked`, `signature_not_verified`).
  3. **A move also asks `read`** on each source path beside `delete`: it hands the content to the target's readers.
  4. **Asked again per batch of a job**, since each batch runs `decideUnits`; a verdict that arrives in between stops the next batch. The transaction compares the blob digest it locks with the planned one (`lockSources`): content replaced after the check is `source_gone`, not carried over unchecked.
  5. **Messages name only what the caller may read** (SR-136): a file refused for want of `read` is counted, not named.
  6. **A repository the caller may not know is a 404** (SR-211, SR-212): the rule of `hiddenOr` (`internal/api/v1/mirror_api.go:315`) as one helper in `internal/files`, used by `prepareCopy` for the target and by `TrashRepo`, before class, format or existence is told.
  7. **The target's `storage.maxUploadSize`** is asked per file in `refuseUnit` through `maxUpload(op.target)` (SR-237), with the code a deploy answers.
- **Decisions** (the development agent's; recorded as decision blocks):

  Which of the source's gates a copy asks:

  | Option | For | Against |
  |---|---|---|
  | (a) All that a download asks, for copy and move **(recommended)** | One rule that is easy to say and already holds for the two sibling roads; the spec says of a remote's copy that "held content is not copied past its gate" (Q-STOR-783) | Held content is released first, then moved. That is one more act for whoever clears a quarantine |
  | (b) Only what the target cannot judge itself (patterns, examination, serve check, delivery rules); malware, vulnerabilities and signatures are the target's (Q-STOR-765) | Fewer refusals | The target may have no such gate, or a weaker one: exactly the finding |
  | (c) As (a), but a move by a holder of `delete` skips malware, vulnerability and signature gates | A manager can move quarantined content aside | A move is then the way around the gate again, for everyone with `delete` |

  Q-STOR-765 stays true and is sharpened: the target judges what it receives **as well**.
- **Where:** `internal/files/copy.go` (`prepareCopy`, `decideUnits`, `refuseUnit`, the job), `deploy_checksum.go` (the shared helper), `trash.go` (`TrashRepo`); `internal/items/copy.go` (planning's filter, `lockSources`). The formats' copiers do not change.
- **Tests:**
  - Unit in `internal/files` with fakes: a table over the gates, for copy and move, each refusal with its code; the withheld version answers 404; no message names an unreadable path; a hidden target and a hidden repository of the trash list answer 404; a file above the target's limit is refused. Bytes, milliseconds.
  - Integration in `files`, two cases: a file whose verdict is infected is neither copied nor moved, and a file replaced between plan and transaction is `source_gone`. Bytes, about one second each.
  - Integration in `npm`, one case: a version the source's delivery rules hold back is not copied out of the remote; the existing fixture package, a few hundred bytes, about one second.
  - No client, no e2e leg: the road is the same for every format.
- **Gate:** `files`, `transfer`, `npm`, `pypilocal`, `pypiremote`, `helmremote`, `conanremote`, `ocilocal`, `ociremote`, `signing`, `signatures`, `malware`, `vulnblock`, `conventions`. No migration, no chart or image gate. The dialog of the web UI shows the codes it gets; the builder checks that each has its text in both languages (web gate only if one is missing).
- **Docs:** `docs/spec/storage.md` R-STOR-019 (the source's checks, the codes, `read` for a move), Q-STOR-765 amended, one new Q-STOR for the table above. `docs/security/file-transfer.md`: the paragraph of the per-item checks, "The target judges what it receives" and the diagram's box "per item". `docs/developer/files.md`. The manual: `use/packages.md` and `formats/files.md` where they describe copy and move, `reference/error-codes.md`. No `H-` is closed; H-659 is left.
- **Depends on / collides with:** after **SRF-FILES-1** (same package, and it uses its question). The packages for the formats' copiers of other groups (SR-046, SR-056 and the Lows SR-102, SR-114, SR-235, SR-236) change `internal/formats/*`, not these files. No builder at work and not KEY-LIST.
- **For the owner:** none. He will notice one thing: held content has to be released before it can be moved. The report should say so in one line.

### SRF-QUEUE-1: The download queue and the upstream catalogue of a remote show you only the packages you may read

- **Findings:** SR-009 (rider: SR-271)
- **Size:** L (up to two days): one rule, but in about a dozen handlers, three list statements with their counts, and paging that has to stay right.
- **What is built:** The rule afterwards: whoever reads only some names of a remote sees the queue, the bulks, the syncs and the catalogue of those names only; a name they may not read is answered like one that does not exist.
  1. **The door.** Every list asks `downloadReader` with `Listing: true`. A level that lists nothing (`unlistedReads`, `internal/authz/decide.go:451`) then gets the 404 of R-GENERIC-018 for the lists as well. A holder of a grant or role sees no difference.
  2. **One question per name**, beside `hiddenOrigin`: may the caller read this package (for a format without package names: this path). Built once per request from what exists (`ReadScopeOn` and its `Shape`): a caller who reads all of the repository gets today's statements unchanged and pays nothing; a caller who reads nothing by name gets an empty list; one who reads some names is filtered.
  3. **Rows.** `rowHidden` and `bulkHidden` ask it, so the single reads and the acts on a row (retry, cancel) answer the 404 they already have. A row without a name of its own (an index, a section, a sync or a bulk of the whole repository) is shown only to a caller who reads all of the repository.
  4. **The catalogue.** `hidden(c, name)` is already the one rule of what the catalogue does not show; the read of the name joins it. Search hits and levels then count such a name in `withheld`, a lookup answers 404 instead of `hiddenPackage` (which tells the stored state), and README, versions and vulnerability verdicts follow. `EvaluateUpstreamVulnerabilities` asks neither rule today and gets both.
  5. **Counts** (the numbers by state on the queue and on the catalogue's page) are taken after the same filter.
  6. **The 409** `already_queued` shows the row only when `rowHidden` does not hide it (SR-271); otherwise the plain code.
- **Decisions** (the development agent's; recorded as decision blocks):

  How a list is filtered for a caller who reads some names:

  | Option | For | Against |
  |---|---|---|
  | (a) The repository's distinct queued names are read, decided in Go, and the readable ones handed to the list, its counts and its cursor **(recommended)** | Right for every kind of caller (sessions, tokens, CI) and for paths; counts and pages come from one filter; no migration | One statement more for such callers; its number of names needs a bound, past which the list says it is not complete |
  | (b) The compiled row filter in SQL (`CompileRows`), as the package list has it | One statement | Does not exist for CI, link and certificate subjects, nor for paths, so (a) is needed beside it |
  | (c) Filter each page in Go in bounded rounds, as `TrashOperations` does | No new statement | Pages of uneven length, and no right counts |

  A narrower alternative, "show the queue and the catalogue only to whoever reads the whole repository", was weighed and left: a team that reads `@team/*` of a remote uses exactly these screens for its own packages (R-CUR-005 gives them to `read`).
- **Where:** `internal/api/v1/remote_downloads_api.go`, `download_syncs_api.go`, `upstream_catalogue_api.go`, `upstream_readme_api.go`; `internal/remotecuration/queue/store_pg.go` and `sync_pg.go` with `internal/meta/postgres/queries/remote_download*.sql` (`RemoteDownloadList`, `RemoteDownloadStateCounts`, `RemoteDownloadBulkList`, `RemoteDownloadSyncList`, one statement for the distinct names). No schema change expected.
- **Tests:**
  - Unit in `internal/api/v1`, beside `remote_downloads_row_rights_test.go`: a table over the handlers with a caller who reads one of two names, one who reads all, and one who reads an unlisted repository by its level. Bytes, milliseconds.
  - Unit: the 409 without the hidden row.
  - Integration in `repository`, one case with three queued names of which the caller reads one: list, counts, second page, single read and catalogue lookup. Rows only, no package is downloaded; about one second.
  - No client, no e2e leg.
- **Gate:** `repository`, `api`, `npm`, `ociremote`, `hexremote`, `genericremote`, `endpoints`, `querybudget`, `conventions`; `postgres` and `upstream` only if the builder finds an index is needed after all. No chart or image gate; no web change expected (the screens already show `withheld`).
- **Docs:** `docs/spec/remote-curation.md` R-CUR-005 (the rows "See the queue and the syncs" and "Read the catalogue" get "of the names they may read"), R-CUR-009, R-CUR-012, one new Q-CUR for the table above; `docs/spec/formats/generic.md` R-GENERIC-018 (the queue joins the table of what a level does not read). `docs/security/remote-curation.md`: **H-1722 is narrowed**, and its sentence "a reader could already fetch every one of those packages" is corrected, since it was not true of a reader of some names. `docs/security/visibility.md`: the table of the unlisted repository; H-2483 is left. `docs/developer/remote-curation.md`. The manual's `administer/remote-downloads.md`.
- **Depends on / collides with:** no package of this group. No builder at work and not KEY-LIST. A package of another group that edits `remote_downloads_api.go` (the Low SR-096) should come after it.
- **For the owner:** none

### SRF-MALWARE-1: A model file passes without the antivirus engine only when size alone kept the engine from reading it

- **Findings:** SR-036 (riders: none)
- **Size:** M (up to a day): one condition in `Combine`, one new fact the model check states, and the table of a requirement.
- **What is built:** The rule afterwards: the model check stands in for ClamAV only where ClamAV stopped at a size, and only for a file of which the model check has accounted for every part.
  1. **Only bounds of size.** `Combine` promotes `too_large` and, of `limits_exceeded`, only `max_file_size`, `max_scan_size` and `max_stream_length`. Recursion, number of files, scan time, mail structure, uncompressed size, entries, unpack depth, unreadable content, an unknown limit and a missing one stay ClamAV's outcome. The list names what is allowed, so a limit added later is not promoted by itself.
  2. **Whole.** `ModelCheck` states whether it accounted for every byte: true for a bare pickle, GGUF, safetensors and a compressed joblib read to the end, and for a tar whose every entry is one (`TarCheck.All` already works that way). For a PyTorch zip it is true only when the archive's directory names nothing but what `torch.save` writes: the one `data.pkl`, the tensor records below `data/`, and its few fixed marker records. Any other member, or bytes between the members the directory does not explain, leaves the file "not whole", and ClamAV's outcome stands.
  3. `CombineTar` needs no change; its size case is already named by its limit.
  4. **Verdicts already stored** are corrected by the next scan (the rescan of the database's cycle, or "scan everything again"); no data is migrated.
- **Decisions** (the development agent's; recorded as decision blocks):

  | Option | For | Against |
  |---|---|---|
  | (a) A size limit **and** whole **(recommended)** | Closes both halves: the bound that is no size, and the zip with a stranger in it | A large checkpoint some tool added a file to becomes "could not be checked" and needs an allow |
  | (b) Only the size limits | Two lines | A large zip with a harmless `data.pkl` beside anything else is still clean |
  | (c) No promotion at all | Simplest | Every model above ClamAV's sizes is held: the case the check was built for (R-MAL-044) |
- **Where:** `internal/malware/malware.go` (`Combine`, `ModelCheck`), `internal/malware/modelcheck/zip.go` (`checkZip`, `pytorchArchive`) and the places of the other formats that set the verdict; `internal/malware/job/job.go` only if the limit is lost on one of its ways (read: it is not).
- **Tests:** all unit. A table of `Combine` over every limit, which replaces the case "clean over limits_exceeded" without a limit in `malware_test.go`; a new limit that is not in the table fails the test. A PyTorch zip as written, one with a foreign member, one with a hidden member, in `modelcheck`. Under 1 KiB each, milliseconds. The existing integration case of a large model in `malware` runs unchanged.
- **Gate:** `malware`, `huggingfacelocal`, `huggingfaceremote`, `conventions`. No migration, no chart or image gate.
- **Docs:** `docs/spec/malware-scanning.md`: the outcome table of R-MAL-044 and Q-MAL-143. `docs/security/malware-scanning.md`: the row of the combined verdict. **H-3060 is narrowed**: its size case stays, other bounds no longer belong to it. `docs/developer/malware.md`: the section on the model check. The manual's `security/malware-scanning.md` (line 7, "a model file above ClamAV's limits that it read whole counts as checked": only for its size).
- **Depends on / collides with:** starts **after SR-003-004 has landed**: that builder has `modelcheck/*.go` open and writes to the same pages. SRF-SCAN-1 of the scanners group shares the spec and security page, no code file. The two run the same integration area, so one lands after the other.
- **For the owner:** none

### SRF-OCI-1: An image is scanned for vulnerabilities also when its manifest calls itself a model

- **Findings:** SR-037 (riders: none)
- **Size:** S (up to half a day): one condition, its table test and three pages.
- **What is built:** The rule afterwards: what a runtime would run is an image, whatever the manifest says about itself. Only a model's **config** exempts a manifest, since the config is what a runtime reads.
  1. `IsImage` asks `ModelConfigPackaging` of the config's media type, not `ModelPackaging` of the whole manifest. A manifest with a model's `artifactType` and a runtime's config or runtime layers is an image: it is scanned, and the pull gate asks for its verdict.
  2. The kind shown follows: `PackagingOf` uses the `artifactType` only when the config is not a runtime's. Otherwise the screens would call "Model" what the scanner treats as an image.
  3. A manifest with the empty config stays no image, and KitOps' index stays a model.
  4. The comment of `VulnImageDiscover` ("left out by what they hold, never by a subject or an artifact type a runnable image could carry as well") becomes true again.
- **Decisions** (the development agent's; recorded as decision blocks):

  | Option | For | Against |
  |---|---|---|
  | (a) The config alone exempts **(recommended)** | It is what the runtime reads; all five real model packagings in the fixtures have a model config, so none changes | A future packaging that has only an `artifactType` is scanned until its config is listed. That is the safe side |
  | (b) Also ask that no layer is a runtime's | Closes a model config over image layers too | Docker's own model layers begin like a runtime's (`application/vnd.docker.ai.*`), the reason the exemption exists (Q-VULN-366) |

  The remaining case, a model config over ordinary image layers, is one the builder checks in containerd's source: if it unpacks such a manifest, the exemption also needs "no layer of `application/vnd.oci.image.layer.*` or Docker's rootfs types", which leaves Docker's model layers alone.
- **Where:** `internal/formats/oci/signatures_gate.go` (`IsImage`), `internal/formats/oci/manifest/model.go` (`PackagingOf`).
- **Tests:** unit, in the table of `TestR_OCI_047_R_VULN_059_AModelIsNoImage`: each model `artifactType` with a runtime config is an image; each real packaging stays a model. In the area `oci`, one more row in `TestR_OCI_047_AModelIsStoredAndNotScannedAsAnImage`: such a push is queued for the scan. A few hundred bytes, well under a second.
- **Gate:** `oci`, `ocilocal`, `ociremote`, `vulnimage`, `conventions`. No migration, no chart or image gate.
- **Docs:** `docs/spec/formats/oci.md` R-OCI-047 and Q-OCI-300, `docs/spec/vulnerability-scanning.md` R-VULN-059 and Q-VULN-366. `docs/security/image-scanning.md`, `docs/developer/oci.md`. R-OCI-047 already says that a stored row keeps the kind it was given; before the first stable release no stored row is recomputed, and the page says so.
- **Depends on / collides with:** none. The scanners group's SRF-IMG-1 changes `manifest/manifest.go` beside it and runs the same areas; no shared file.
- **For the owner:** none

### SRF-CLAIM-1: A team's name claim no longer hides public security findings in repositories it has nothing to do with

- **Findings:** SR-038 (riders: none)
- **Size:** L (up to two days): one rule with four callers in two shapes (snapshot and transaction), and the re-evaluation when a claim's reach changes.
- **What is built:** The rule afterwards: a claim makes a name internal for a version stored in a local repository only when it is in effect there. That is: a claim of the repository itself, a claim of a local repository that shares a virtual repository of the format with it, or a `global` claim.
  1. **It cannot be reached from outside the project.** A virtual repository lists members of its own project only (the guard AI006, `docs/security/repository-model.md:217`), and a `global` claim needs `repositories:write-config`. So no team can hide a finding of another project.
  2. **`ClaimRule.Claim` takes the repository evaluated.** On the snapshot, the repositories that share a virtual one come from `containing` and `Members()`. In the commit's transaction, `VulnClaimHolders` and `VulnClaimHoldersForItem` return the claim's scope and `shares_virtual`, as `ListOtherClaims` already does (`queries/claims.sql:33`), nested virtual repositories included.
  3. **All callers pass it**: the evaluation, `ScopeOf` of the report, and the enforcer's `Internal`, which lifts the missing-data block.
  4. **An unknown holder** (created on another replica a moment ago) counts only when the claim is `global`. Today it always withholds, which hides a finding on a guess.
  5. **Claimed-name matches stay installation-wide**: "a public package of a name one of our teams claims is malicious" is a warning, and nothing is hidden by it.
  6. **Evaluated again when the reach changes**: a claim's scope change queues its names in `reevaluateClaimed` (its comment "a scope change alone changes no name's scope" stops being true), and `writeVirtual` queues the claimed names of the members that joined or left.
- **Decisions** (the development agent's, except the one below for the owner): the scope read in the transaction and not from the snapshot, for the reason `txclaims.go` gives; a change of a virtual repository's members queues names, not repositories, so its cost is bounded by the claims.
- **Where:** `internal/vuln/evaluate/scope.go`, `engine.go`, `txclaims.go`, `evaluator.go`; `internal/vuln/enforce/enforce.go`, `internal/app/wire_vuln.go`; `internal/vuln/report/sources.go`, `check.go`; `internal/meta/postgres/queries/vuln_evaluate.sql`; `internal/repository/claims.go` (`reevaluateClaimed`), `members.go` (`writeVirtual`).
- **Tests:**
  - Unit in `internal/vuln/evaluate`: a table over own claim, shared virtual repository, nested one, another project's claim, `global`, an unknown holder and `always`. Milliseconds.
  - Integration in `vulnfindings`, two cases in `rules_test.go`: a claim elsewhere leaves the finding, a claim in a shared virtual repository hides it, and leaving that virtual repository brings it back. The fixture advisories that exist, rows only, about one second each.
  - Integration in `vulnblock`, one case: the missing-data block is not lifted by a claim elsewhere. About one second.
- **Gate:** `vulnfindings`, `vulnapi`, `vulnblock`, `vulnaudit`, `repository`, `virtual`, `querybudget`, `conventions`. No migration, no chart, web or image gate.
- **Docs:** `docs/spec/vulnerability-scanning.md`: R-VULN-010 (the table and the definition of "internal name"), the last paragraph of Q-VULN-301, one new Q-VULN; `docs/spec/repositories-and-proxy.md` R-REPO-023 (what else a claim does). `docs/security/vulnerability-scanning.md`: the table of scopes. **H-313** (heading in `docs/spec/vulnerability-scanning.md`) is **narrowed**: its first half now holds only for a claim in effect in that repository. **H-481** is left. `docs/developer/vulnerabilities.md`. The manual: `administer/repositories.md` (name claims) and `security/vulnerabilities.md`.
- **Depends on / collides with:** no package of this group, no builder at work, not KEY-LIST. The scanners group's packages write to the same spec page, not to the same code.
- **For the owner:** one decision. On 2026-12-02 (Q-VULN-301, D10) you chose that a claim hides a name only from the audits that reach the claiming repository. You were asked about client audits; the block then adds that the evaluation of stored packages keeps the installation-wide rule.

  | Option | What a user sees | For | Against |
  |---|---|---|---|
  | (a) The same rule for stored packages: a claim counts only where it is in effect **(recommended)** | A repository that shares nothing with the claiming one shows its public findings again, and blocks on them if its policy says so | The rule you chose for audits, now everywhere; one team can no longer switch off another's findings | An internal package kept in several unrelated repositories without a claim of its own may show a finding of a public package with the same name. A `global` claim restores today's effect |
  | (b) Every claim of the same project counts | Fewer new findings | Simple to explain | Two unrelated repositories of one project still hide each other's findings |
  | (c) Keep it and name it under H-313 | Nothing changes | No work | The finding stays: whoever may publish a name first in any repository hides a malicious package of that name everywhere |

  Automatic claims are on by default, so most repositories claim their own names and see no difference with (a).

## Order

1. **SRF-OCI-1** at once: the smallest change, touches nobody's files, and closes a bypass any publisher can use.
2. **SRF-FILES-1** and **SRF-QUEUE-1** side by side: no shared file. **SRF-COPY-1** after SRF-FILES-1, on top of it.
3. **SRF-MALWARE-1** as soon as SR-003-004 has landed, before or after the scanners group's SRF-SCAN-1.
4. **SRF-CLAIM-1** when the owner has answered; it blocks nothing.

If only one more is built after the first, SRF-COPY-1's effect is the greatest (today a copy leads around a repository's gates for everyone who may read there and publish into another one whose gates are weaker or off), but it needs SRF-FILES-1's question. If that has to wait, SRF-COPY-1 can land first with today's `servable` as its helper, and SRF-FILES-1 then changes the helper.

## Not planned

Every finding of the group has a package. Low and Info findings of the class that were looked at and left:

- **SR-110, SR-207, SR-208, SR-209** (a remote addressed directly passes the caller's words to its upstream without the search guard): the same class with one place of its own, `Query` and `Exchange` in `internal/formathost/query.go`. They apply no guard by design, so each format has to remember it; a guard keyed by the term there (`KeepsAway`, `internal/repository/withheld.go:35`) would hold for all. 15 callers of `Query` in eight formats, two of `Exchange`. Worth one Low package of its own (suggested `SRF-SEARCH-1`, M); not a rider of any package here. SR-131 (the shadowing check probes for a name the rules block, `internal/formathost/virtual_remotes.go:243`) asks the same `KeepsAway` and could join it.
- **SR-106** (NuGet symbol files of a remote are served without the decision point): one handler of one format that leaves out `Host.Authorize`; a Low of the NuGet group.
- **SR-139, SR-210, SR-309** (what an examination withholds is named by the suggestions, a malware view and the virtual explanation): other packages of code. Once SRF-FILES-1 has the one question, the same set can be handed to them in a small follow-up.
- **SR-177** (the dedup key of a queued copy, move or restore): it spans `copy.go`, `trash.go` and the delete job; a small Low after SRF-COPY-1.
- **SR-096** (no check of a queued name's length and characters): input validation in the same file as SRF-QUEUE-1, another cause; after it.
- **SR-102, SR-114, SR-235, SR-236** (what a format's copier does not check of content out of a remote): the formats' copiers, not the gate.
- **SR-073, SR-074, SR-172, SR-304**: other mechanisms.
- **SR-099**: not reachable, see the verdicts.

## Notes

- **Corrections for the report.** SR-099: not reachable, an endpoint with rules is read-only. SR-013: name the items operations of the management API beside `/files/`. SR-030: a move never asks `read` per item. SR-038: say which repositories it reaches (`auto`, without a claim of their own).
- **SR-013 and the defaults.** `files` is off on a further endpoint unless switched on (R-EP-005), and the server warns about `api` there. That limits who is exposed, not the correctness of the finding.
- **For the builder of SRF-FILES-1.** Unlike the protocol, `/files/` lists. The reach is computed per image name, so a page that mixes many names must ask once per name and not once per row; the rendition cache makes the second page cheap. `querybudget` shows it if it does not.
- **For the builder of SRF-COPY-1.** `Hold` reads each file's verdicts by itself. A copy of thousands of files should read them per unit where a batch read exists; the job's batches bound the transaction, not the reads before it.
- **For the builder of SRF-QUEUE-1.** The syncs' store has a list of its own (`sync_pg.go`), and the numbers on the catalogue's page come from `StateCounts` in a second place (`GetUpstreamCatalogue`).
- **Not verified:** that containerd refuses to unpack a model config over image layers (SRF-OCI-1 says what follows from it); the exact list of records `torch.save` writes in its current versions (SRF-MALWARE-1; to be read in its source, not from memory); how many distinct names a large queue holds (SRF-QUEUE-1's bound). No run time above was measured; they are estimates from the size of the cases that exist.
- **Identifiers** free when read (`docs/projektplan/open.md`): Q-STOR from 861, Q-OCI from 364, Q-REPO from 735. The scanners group's plan names Q-VULN from 397 and Q-MAL from 172 and uses some of both, so the orchestrator hands these out. No new `H-` and no migration is needed.
