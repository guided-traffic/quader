# Security fixes · Low findings · group `sweeps-gates`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-SEARCH-1 | SRL-SEARCHGUARD-1 |
| SRL-POLICIES-1 | SRL-OWNERORACLE-1 |
| SRL-LISTQUERY-1 | SRL-LISTTEXT-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-207 | A Conan recipe search of a remote addressed directly is passed to the upstream without the search guard | holds as reported | fix | SRL-SEARCHGUARD-1 |
| SR-208 | A VS Code extension search of a remote addressed directly is passed to the upstream without the search guard | holds as reported | fix | SRL-SEARCHGUARD-1 |
| SR-209 | A Go remote addressed directly asks its upstream for a branch's .info and a checksum lookup before its rules | holds as reported | fix | SRL-SEARCHGUARD-1 |
| SR-210 | The malware finds list names a file a request's examination stored to a reader who does not decide | holds as reported | fix | SRL-FINDS-1 |
| SR-214 | The policy list of a project never sets the Owner's hiding, so its principal filter is an oracle | holds as reported | fix | SRL-OWNERORACLE-1 |
| SR-215 | Routes that pass the coarse check for an anonymous caller tell which keys name a repository | holds as reported | fix | SRL-ROUTES-1 |
| SR-222 | Ten more list endpoints and the VS Code REST search pass a text of any length into textfold.Pattern | holds differently | fix | SRL-LISTTEXT-1 |
| SR-249 | A SCIM list narrows startIndex to 32 bits without an upper bound | holds as reported | fix | SRL-LISTTEXT-1 |
| SR-258 | A mounted secret (`secretRef`) is bound to its domain, not to https or a port | holds as reported | fix | SRL-SECRETREF-1 |

## Packages

### SRL-FINDS-1: The malware finds, the signature findings and the refused downloads no longer show a reader what an open request's examination stored before someone decided.

- **Findings:** SR-210
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  - The rule: what a request's examination withholds (Q-CUR-283) is shown by no view of `malwareScope` to a caller who does not decide the repository's requests.
  1. The API server gets the existing reader (`rc.WithheldReader`, wired with `examinedReader()`).
  2. `malwareScopeOf` reads the withheld set once per request, for the repositories of its scope the caller does not decide (`downloadManager`). A system subject is exempt, as in the files view.
  3. `visible` drops an item whose package and version the set names (`Withheld.Version`). Where the row carries none, they come from the path's classification (`sc.files`), folded as `internal/files/examined.go` folds them.
  4. Nothing else changes: the finds list, one blob (404 when nothing of it is seen), the signature findings, the refused downloads and a signature object's holders all pass `visible`. As built, the gate's preview and its releases ask the same (Q-MAL-178), and two queries of the signatures also return an attachment's location and its subject's name, since a signature can be held without a path.
  - Decision: built now and not after SRF-FILES-1. The reader and the question "who decides" exist and already serve the vulnerability API and the package view.
- **Where:** `internal/api/v1/malware_api.go` (`malwareScope`, `malwareScopeOf`, `visible`), the server's options in `internal/api/v1`, the wiring in `internal/app`.
- **Tests:** Unit in `internal/api/v1` with the scope's fakes, bytes, milliseconds: a remote with one withheld version; `visible` drops its item for a reader and keeps it for a decider, with the row's package and with a path alone; a repository that is not withheld is untouched. No integration case (as built, one in `signatures`, since its queries changed).
- **Gate:** Integration `malware`, `signatures`, `api`, `conventions`.
- **Docs:** Spec: `remote-curation.md` Q-CUR-283 (the list of surfaces and code), `malware-scanning.md` R-MAL-022, the signature findings' requirement in `signatures.md`. Security: `docs/security/remote-curation.md` (H-3701's sentence about the findings lists is now true for these), `malware-scanning.md`. Manual: `docs/manual/security/malware-scanning.md` if it says who sees a find.
- **Depends on / collides with, by its decider:** SRL-LISTQUERY-1 removes a check in `malware_api.go` and `signatures_findings.go` (other functions): not side by side, either order. SRF-FILES-1 changes `internal/files/examined.go`; if it changes the reader's signature, the later landing rebases.
- **What a user or administrator notices:** A reader of a remote in mode `onlyAllowed` does not see a find, a signature finding or a refused download of an examined version until it is allowed. Maintainers and Owners see them as today.
- **Shares files with** (not built side by side): SRL-REPOFILTER-1, SRL-LISTTEXT-1, SRL-ACTORNAMES-1, SRL-CURSOR-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-210** (holds as reported): The malware finds list names a file a request's examination stored to a reader who does not decide

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: malwareScope drops what an examination withholds | `malwareScopeOf` reads the withheld set for the remotes the caller does not decide (`downloadManager`, as `vulnRequest` does). `visible` drops an item whose package and version it names, classified from the path where the row carries none (the signature holders). Built on the question SRF-FILES-1 leaves behind. | A reader no longer sees the find until the package is allowed; a decider sees it as today. A blob held only by such a file answers 404 to the reader. | One place closes the finds, the blob, the signature findings, the refused downloads and the signature object. Q-CUR-283 already decided it. | One more read per list, only for remotes with a pending examination. |
  | B: document it under H-3701 | A fourth channel in the table of H-3701. | None. | No work; the gain is one bit per audited guess. | H-3701 says the findings lists keep it back, and this list gives name, path and verdict, not one bit. |

  **Chosen:** SRL-FINDS-1. `malwareScopeOf` reads the withheld set once per request for the remotes of its scope that the caller
  does not decide (`downloadManager`; a system subject is exempt). `visible` drops an item whose package and version the set
  names; where the row carries none they come from the path's classification, folded as `internal/files/examined.go` folds them.

  **Why:** A decision already taken (Q-CUR-283) applied in the one helper five views share; the security page already claims it.
  One read per list request.

  **Checked in the code by the decider:** Read `internal/api/v1/malware_api.go`: `malwareScopeOf` narrows by the repositories
  read, `visible` by the paths read; neither reads the withheld set. `visible` is shared by the signature findings, the refused
  downloads and the holders of a signature object (`signatures_findings.go:125`, `signatures_gate_lists.go:126`,
  `signatures_views.go:898`). H-3701 states that the findings lists keep it back, and Q-CUR-283 chose (a). Pre-assessment wrong
  in one point: the fix does not wait for SRF-FILES-1. The reader exists (`rc.WithheldReader`, `examinedReader()` in
  `internal/app/wire_delivery_requests.go`) and already feeds the vulnerability API and the package view; `downloadManager` (who
  decides) is in `internal/api/v1`. SRF-FILES-1 changes `internal/files`, not these files.


### SRL-ROUTES-1: Without signing in, nobody can find out which repository names exist by asking cargo's login page or Terraform's discovery document.

- **Findings:** SR-215
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  - The rule: a route that reaches its handler without a decision that allowed the caller answers the same for every repository name, or is reached only where the name cannot be guessed.
  1. **Terraform's discovery.** In `serveRoute`, `anonymousPasses` also requires a host bound to the repository (`m.boundRepo`). Below `/api/terraform/<project>/<key>/` an anonymous caller hears the 401 challenge before any lookup. `Register` refuses `AnswersAnonymous` on a route whose template is not one of the format's bound paths. Decision: the bound host only, because terraform and tofu read the document at the host root and nowhere else (R-TF-002).
  2. **cargo's `me`.** `ConstantAnswer` gains `Page`, a page of the web interface: the answer is 303 to that page on the endpoint's web origin (`httpserver.InfoFrom`, `qname.Page`), or the 404 problem where the endpoint names no pages, before the decision and the lookup. `checkConstant` accepts a page or a body, not both; the archtest holds `Page` to a constant expression. The route loses its handler and `AnswersAnonymous`. Decision: a constant and not a refusal, because the address `cargo login` prints is opened in a browser without a credential. As built (Q-ARCH-1602), a page is segments of a-z, 0-9 and - alone, and a Bastion answers it like the main installation since chain 87 (Q-BAS-151980).
  3. **The identity routes** (npm's four login routes, Conan's `v2/users/authenticate`) stayed as they were with this package, and H-2720 was widened to Conan's route and to a caller with a token. SRF-LOGINNAMES-1 replaced that on 2026-12-26 (chain 36, [Q-ARCH-14990](../../../spec/architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)) and closed H-2720. A login route decides the repository for the credential the login presents: without a credential every name gets one answer and no repository is looked up; a credential that may know the repository gets the login, also without a right on it; any other hears the `404` of a missing one. A mistyped address of npm's web login is told on the approval page, before a token is stored.
  4. The comment of `resolve` says which routes reach it without an allowing decision.
- **Where:** `internal/api/dispatch/dispatcher.go` (`serveRoute`, `serveConstant`, `resolve`'s comment); `internal/formats/route.go`, `serve.go`, `formats.go` (`checkConstant`, the `AnswersAnonymous` check); `internal/archtest/constanswer.go`; `internal/formats/cargo/routes.go`, `owners.go`; the contract block in `docs/spec/architecture.md`, which `contract_spec_test.go` compares.
- **Tests:**
  - Unit, bytes, milliseconds:
  - `internal/api/dispatch` with the fake format (`anonymous_test.go`, `constant_test.go`): an anonymous request to the anonymous-answering route at the path for a missing key, a private repository, another format's and a disabled one gives one status and body; on a bound host the handler answers. A page constant gives the same 303 and `Location` for the four names, and 404 on an endpoint without pages.
  - `internal/formats`: `Register` refuses `AnswersAnonymous` off a bound path and a constant with a page and a body.
  - `internal/archtest`: a page that is no constant expression fails.
  - The existing cases of `cargolocal` (`me`) and `terraformlocal` (discovery) are adapted; no new integration case.
- **Gate:** Integration `cargolocal`, `cargoremote`, `cargovirtual`, `terraformlocal`, `terraformremote`, `terraformvirtual`, `hexlocal`, `endpoints`, `server`, `bastion`, `login`, `conventions`.
- **Docs:** Spec: `architecture.md` R-ARCH-008 (the contract block), Q-ARCH-1500 and ADR-907 (the page), ADR-550; `formats/terraform.md` R-TF-002, Q-TF-92; `formats/cargo.md` R-CARGO-014; `formats/conan.md` R-CONAN-008; `identity-and-authentication.md` H-2720 (widened). Security: `docs/security/terraform.md` (the sentence at line 237 becomes true and says where), `command-line-login.md`. Developer: `formats.md` (the route flags), `cargo.md`, `terraform.md`. `docs/decisions.md` for the amended ADRs.
- **Depends on / collides with, by its decider:** SRF-EDGE-1 changes `internal/api/dispatch/dispatcher.go` (its own check near `ServeHTTP`): not side by side.
- **What a user or administrator notices:** Without a credential, `/api/cargo/<project>/<key>/me` redirects to the token page for every name, also one that does not exist, and Terraform's discovery document below a repository's path answers the sign-in challenge for every name. `terraform login` and `cargo login` work as before.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-215** (holds as reported): Routes that pass the coarse check for an anonymous caller tell which keys name a repository

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a route without an allowing decision answers before the repository is looked up | One rule in the dispatcher, in three parts: 1. `AnswersAnonymous` lets an anonymous caller pass only on a host bound to the repository, the only place `terraform login` asks. 2. cargo's `me` becomes a constant answer: `ConstantAnswer` may name a page of the web interface to redirect to, which depends on the endpoint and not on the repository. 3. An `Identity` route gets the address and no repository record; its handler runs before `resolve`. The approval page and the scope "only this repository" of npm's web login must bear a name that does not exist. | Every guessed name answers alike. A person who mistypes the registry in `npm login` or `conan remote login` now signs in and hears of the mistake at the first install or download. | Follows Q-ARCH-1500 (a constant answer before the lookup). Closes H-2720 as well and makes the sentence in docs/security/terraform.md true. | The later message on a mistyped address. The npm approval needs a look (not read). |
  | B: only the two that need no lookup | Parts 1 and 2 of A. Conan joins npm under H-2720. | Cargo and Terraform names are closed; Conan and npm logins still tell them. | S, no change to a login; the 404 on a mistyped login address stays. | The names stay readable through npm and Conan, so an attacker loses only two of five doors. |
  | C: document all of it | Widen H-2720 to the three routes, correct terraform.md. | None. | No code. | The fix for cargo and Terraform is small and costs no user anything. |

  **Chosen:** SRL-ROUTES-1. - Terraform: an anonymous caller passes the coarse check of an `AnswersAnonymous` route only on a
  host bound to the repository. At the repository's path it hears the 401 challenge for every name. - cargo `me`: becomes a
  constant route that answers 303 to the token page for every name (`ConstantAnswer` gains a page of the web interface). - The
  identity routes stayed, and H-2720 was widened to Conan's `v2/users/authenticate` and to a caller with a token;
  SRF-LOGINNAMES-1 has replaced both (item 3 above).

  **Why:** The two routes that need no repository are closed at no cost to anyone: terraform and tofu read the discovery
  document at the host root only, and `me` never read the repository. A login is different: it needs the repository's name for
  the approval and the token's scope, and a login that succeeds at a missing repository tells a person of a mistyped address
  only at the first install. That gap was already written down for npm. Since 2026-12-26 the login's own credential decides, so
  the reason no longer holds.

  **Checked in the code by the decider:** Read `internal/api/dispatch/dispatcher.go` `serveRoute`: an `Identity` route skips the
  coarse check, `anonymousPasses` lets a `DenyUnauthenticated` through, and both reach `resolve`, which answers four different
  things. The flags in use: Terraform's discovery (`AnswersAnonymous`), cargo's `me` (`AnswersAnonymous`), Conan's
  `authenticate` and npm's four login routes (`Identity`). `handleMe` reads only the endpoint's page link, never the repository.
  The dispatcher knows a bound host (`routed.boundRepo`, `bound.go`). The spec's own requirement is titled "R-TF-002 · Service
  discovery on a bound host". Pre-assessment right on the trace. I take its option B, not the recommended A: the approval of
  npm's web login for a missing name was not read by it either, and A changes what a login tells a person.


### SRL-SEARCHGUARD-1: A remote repository no longer tells its upstream the name of a package its rules block or a claim protects when someone searches for it or asks for a branch of it, in Cargo, Conan, Go, VS Code and Ansible alike

- **Findings:** SR-110, SR-207, SR-208, SR-209
- **Size:** L (more than a day)
- **Wave:** 1
- **What is built (the part `sweeps-gates/SRL-SEARCH-1`):**
  - The rule: on a client's request no query to an upstream carries a package name the remote's rules do not deliver or a global claim covers, nor a search word the search guard withholds.
  1. **The guard in `remote.Query`** (`internal/formathost/query.go`), before the engine. For the query's package (`queryInfo`: the classification's, else `Query.Package`) it withholds when the repository's rules do not deliver the package (`formats.Delivery(rq).Package`), or, on a remote addressed directly (`rq.Addressed() == rq.Repo.Name`), when a global claim refuses it (`Refusal.RemoteRefused(ctx, *rq.Repo, name, nil)`). Background work and the catalogue flow are exempt, as in `remote.request`.
  -    - Decision: a withheld query answers `formats.ErrOffline`, not the 403. A search is answered from what the remote holds (R-CUR-003 point 1, R-CONAN-019, the kit's Listing), and every caller has that branch.
  -    - Decision: no claim question on a member's request. A pin rule of the virtual repository may send a claimed name to the member (R-REPO-023), and only the virtual road knows it.
  -    - Decision: no new member of the contract. `Query.Package` exists; its comment gains the second use.
  2. **Go.** `remoteQueryInfo` asks `formats.Undelivered(rq, module, "", KindDocument)` before the query and keeps the version check after it. `handleSumDB` asks `formats.Undelivered(rq, module, version, KindDocument)` after `Authorize` for a lookup. Both answer the 403 with the reason.
  3. **Conan.** A pattern that names no single recipe but has a literal start (`Names()`'s lower bound) asks `Resolver().KeepsAway` for that literal, in `handleSearch` (remote) and in `searchMember` (virtual). Kept away answers the held references, marked partial. An exact name is point 1's and is judged exactly.
  4. **VS Code.** `handleSearch` (`restsearch.go`) and `search` (`gallery.go`) ask `KeepsAway` for the text before `Query`; kept away answers the empty page.
  5. **The two other call sites of the same rule**, so that the kit can hold every format to it: Cargo's `remoteSearch` asks `KeepsAway` for `names.Canonical(q)`, and `virtualSearch` asks with the virtual request and the member before it asks the member; kept away, the rows answer. Ansible's `remoteRoleSearch` asks for the text and the author word; kept away, it answers an empty result, not the 503 of an upstream it may not ask.
  6. **Kit check 23.** `DeliveryFixture` gains `Queries` (request paths that send the package's exact name to the upstream in a query) and `NoQueries` (the reason there is none). `rulesRemote` gets a `Query` that applies point 1; the kit's resolver answers `KeepsAway` from the host's rules. Under the package block and under `onlyAllowed` without a rule each such request leaves `MemRemote.Asked` empty; without rules it asks. A remote format whose adapter builds queries and whose fixture names neither fails.
- **Where (the part `sweeps-gates/SRL-SEARCH-1`):** `internal/formathost/query.go`; `internal/formats/remote.go` (comment of `Query.Package`); `internal/formats/go/handlers_remote.go`, `relay.go`; `internal/formats/conan/search.go`, `virtual_read.go`; `internal/formats/vsx/restsearch.go`, `gallery.go`; `internal/formats/cargo/search.go`, `search_virtual.go`; `internal/formats/ansible/role_search.go`; `internal/formats/formattest/checks_delivery.go`, `host.go`; the conformance fixtures of go, conan, vsx, cargo, ansible, nuget, oci and deb.
- **Tests (the part `sweeps-gates/SRL-SEARCH-1`):**
  - All unit, bytes, milliseconds each; `make test` gains well under 0.2 s. No integration case, no client.
  - `internal/formathost`: `Query` with a blocked package, with no allow in mode `onlyAllowed`, with a global claim on a remote addressed directly (each `ErrOffline`, the engine not called); the same claim on a member's request, a background context and a delivered package (the engine called).
  - Kit check 23, one case per format that names `Queries` (go, conan, vsx, cargo, ansible, nuget; oci and deb name them or the reason): two to four requests each.
  - `internal/formats/go`: `@v/main.info` of a blocked module and a lookup of a refused version answer 403 unasked; a delivered lookup is relayed.
  - `internal/formats/conan`: `acme-*` and a plain `acme-secret` under a block of `acme-*`, on the remote and through a virtual repository, ask nothing; `boost/*` under a block of `boost-*` on the remote still asks.
  - `internal/formats/vsx`: the REST search and the gallery query for a blocked ID call no `Query`.
  - `internal/formats/cargo`, `ansible`: one case each.
- **Gate (the part `sweeps-gates/SRL-SEARCH-1`):** Integration `conanremote`, `conanvirtual`, `vsxremote`, `vsxvirtual`, `goremote`, `govirtual`, `cargoremote`, `cargovirtual`, `ansibleremote`, `nuget`, `ociremote`, `debremote`, `repository`, `conventions`.
- **Docs (the part `sweeps-gates/SRL-SEARCH-1`):** Spec: `remote-curation.md` R-CUR-002 (where the guard is enforced), R-CUR-003 (the kit clause with `Queries`); `architecture.md` R-ARCH-013 step 6 and the contract block's comment of `Query.Package`; `formats/conan.md` R-CONAN-019; `formats/vsx.md` R-VSX-010, R-VSX-012; `formats/go.md` R-GO-011, R-GO-014; `formats/cargo.md` R-CARGO-014 and H-4064; `formats/ansible.md` R-ANS-056. Security: `docs/security/remote-curation.md` (the search guard). Developer: `formats.md` (the `Delivery` fixture), `remote-curation.md`, `conan.md`, `vsx.md`, `go.md`, `cargo.md`. Manual: `docs/manual/security/remote-curation.md`, one sentence.
- **Depends on / collides with, by its decider (the part `sweeps-gates/SRL-SEARCH-1`):** SRF-LISTS-1 (`internal/formats/go/handlers_remote.go`, other functions): not side by side. Whatever package takes SR-110 (`internal/formats/cargo/search.go`, `search_virtual.go`): point 5 makes the two calls that finding asks for, so one of the two builds them. SR-131's package changes `internal/formathost/virtual_remotes.go`, another file.
- **What a user or administrator notices (the part `sweeps-gates/SRL-SEARCH-1`):** A search, a version range, a branch's `.info` or a checksum lookup for a blocked, not allowed or claimed name is answered from what the remote holds, or refused with the reason for Go; the name no longer leaves the installation. Every other search is unchanged.
- **What is built (the part `language/SRL-CARGO-1`):**
  1. Rule (R-CUR-002, the search guard): a word of a search that the configuration keeps away from a remote is not sent to its upstream. Enforced in Cargo before `remoteSearch` calls `Query`.
  2. The words of `q`: the runs of ASCII letters, digits, `-` and `_`, each also without `-` and `_` at its ends, without duplicates. A query of more than 16 words is not forwarded.
  3. A remote addressed directly asks `rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), word)`; `virtualSearch` asks with the virtual repository's request and the member for each remote member, as its result filter does, so the virtual repository's claims and pin rules count.
  4. A kept word sends nothing; the member's rows answer (`rowsSearch`), as for a remote that may not ask its upstream.
  5. Decision: the call stays in the format, as NuGet, npm and the VS Code virtual search have it. No setting like NuGet's `forwardSearch`.
- **Where (the part `language/SRL-CARGO-1`):** internal/formats/cargo/search.go (`search`, `remoteSearch`, the words), search_virtual.go (`virtualSearch`).
- **Tests (the part `language/SRL-CARGO-1`):** Unit, internal/formats/cargo, on the format's test host with a stub `Resolver` that keeps one name away and a counting `Remote`: a search for the kept name on a remote sends no query and answers the stored crates; a free word sends one; `acme_core http` and `acme_core+http` count as kept; a query of 17 words sends none. The virtual road the same way if the test host can plan members; otherwise one case in the integration area `cargovirtual` beside its search case (two crates of a few hundred bytes, about 1 s). Bytes, milliseconds.
- **Gate (the part `language/SRL-CARGO-1`):** cargoremote, cargovirtual, conventions
- **Docs (the part `language/SRL-CARGO-1`):** docs/spec/formats/cargo.md: R-CARGO-014 and H-4064 (what still reaches the upstream: a search no rule protects). docs/spec/remote-curation.md R-CUR-002 and docs/security/remote-curation.md: Cargo joins the formats whose forwarded search asks the guard. The manual's Cargo page where it describes the search of a remote.
- **Depends on / collides with, by its decider (the part `language/SRL-CARGO-1`):** None in the plan. If the package that takes SR-207 and SR-208 puts the guard into `Query` of internal/formathost/query.go, this package falls into it: Cargo's two calls become that package's field.
- **What a user or administrator notices (the part `language/SRL-CARGO-1`):** `cargo search acme_core` with a claim on `acme_*` (or an exclude pattern or a blocking rule) answers the crates Quader holds and asks crates.io nothing, on a remote and through a virtual repository.
- **Shares files with** (not built side by side): SRL-LISTTEXT-1
- **Settled across the groups (this holds where it differs from the points above):** sweeps-gates' package is the frame (the guard in remote.Query of internal/formathost/query.go, Go, Conan, VS Code, Ansible's role search, kit check 23). Cargo's two calls are built as language decided, not as point 5 of the frame: the guard is asked for each word of q (the runs of ASCII letters, digits, '-' and '_', each also without '-' and '_' at its ends, no duplicates; a query of more than 16 words is not forwarded), by remoteSearch on a remote addressed directly and by virtualSearch with the virtual repository's request and the member; a kept word sends nothing and the member's rows answer. Reason, checked: Routing.KeepsAway (internal/repository/withheld.go) takes a package name and says 'a term that is no name of the format keeps nothing away', so names.Canonical(q) of a query of two words would keep nothing away; NuGet's withheldNames already reads a phrase word by word. The same reading holds for the frame's two other free texts: VS Code's search text and Ansible's role search text and author word are asked word by word, each run of the characters a name of that format may hold. language's other decisions hold: the calls stay in the format, no setting like NuGet's forwardSearch. SRL-PUBLISHPROBE-1 stands beside this: a probe asks the exact delivery decision, never KeepsAway. This package is what gates-on-sibling-paths.md sketched as SRF-SEARCH-1. Gate: the frame's areas.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-110** (holds as reported): A Cargo search is passed to the upstream with the caller's words also when they name a claimed crate

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the guard moves into the one place every query passes | `formats.Query` gets the words the query would tell the upstream. `remote.Query` asks `KeepsAway` for each word, split as NuGet's `withheldNames` does (that function moves to shared code). If one is kept away it sends nothing and answers as for a remote that may not ask (`ErrOffline`, or an error that wraps it), so Cargo answers from its rows. The request of a virtual repository's member has to carry the virtual repository itself and not only its name, so that its claims and pins count. The kit checks that a guarded word causes no upstream request. | `cargo search acme_core` with a claim on `acme_*` answers what Quader holds and does not ask crates.io. Any other search is unchanged. | R-CUR-002 then holds for every format, including the next one. It closes SR-110, SR-207, SR-208 and the Ansible search with one rule, and a format can no longer forget it. | M instead of S: 15 callers of `Query` have to state their words or that they have none (OCI, Go and Debian ask by path). Ansible turns `ErrOffline` into a 503, so it needs an empty answer for this case. |
  | B: ask in Cargo only | `KeepsAway` before `remoteSearch`, on the remote and in `virtualSearch` for each remote member. | The same for Cargo. | Half a day, one package. | The fourth copy of the same check. Conan, VS Code extensions and Ansible stay open or get their own copies. |
  | C: a switch `forwardSearch` as NuGet has | A setting per remote that turns the forwarding off. | One more advanced setting; off means `cargo search` finds only what is stored. | An organisation that wants no search to leave can say so. | It does not close the finding by default and adds a setting nobody asked for. |

  **Chosen:** Package SRL-CARGO-1, option B. Before `remoteSearch` sends anything, Cargo asks `rq.Host.Resolver().KeepsAway` for
  each word of `q`: on a remote addressed directly with the request and its own repository, in `virtualSearch` with the virtual
  repository's request and the member, as the result filter there does. The words are the runs of letters, digits, `-` and `_`
  in `q`, each also without `-` and `_` at its ends, at most 16; a query with more words is not forwarded. A kept word sends
  nothing and the member's rows answer.

  **Why:** Asking `Resolver().KeepsAway` in the format is the contract as it stands (its comment says a format that forwards a
  free-text search must ask it), and three formats do. Moving the call into `Query` costs a contract change over 15 callers and
  a member request that carries its virtual repository, for the same effect on Cargo. If the reader of SR-207 and SR-208 does
  build the guard into `Query`, Cargo's two calls become that package's field and this package falls into it.

  **Checked in the code by the decider:** Read internal/formats/cargo/search.go:63-150 (`search` -> `remoteSearch` ->
  `Remote().Query` with `q` as typed; only `Endpoint.Rules` is checked before) and search_virtual.go:40-85 (each remote member
  is asked with `q`; `KeepsAway` is asked for the returned names only). internal/formathost/query.go `Query` decides the
  populate check only. The guard exists: `Routing.KeepsAway` (internal/repository/withheld.go:35, :113-145) and the
  format-facing `Resolver().KeepsAway` (internal/formathost/virtual.go:198), which NuGet (search_remote.go:137), npm
  (search.go:354, lookup.go:98) and the VS Code virtual search (virtualsearch.go:160) call before they send. The
  pre-assessment's facts are right, including that internal/formats/ansible/role_search.go:116 forwards a role search with no
  guard and no finding names it. Its recommendation I do not take: a member's request carries only the name of the virtual
  repository (`Request.via`, internal/formats/route.go:627-651), so a guard inside `Query` needs a change of the contract, and
  the words are format-shaped either way.

  **SR-207** (holds as reported): A Conan recipe search of a remote addressed directly is passed to the upstream without the search guard

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: guard in the one place every query passes | `formats.Query` gets a member for the search words the client typed, beside `Package` for a query about one exact name. `remote.Query` in internal/formathost asks before the engine: - an exact `Package`: the package's decision (as step 5a, `formats.Undelivered`) and the global claim (`RemoteRefused`); - search words: `KeepsAway`. Background work and the catalogue flow stay exempt, as in `remote.request`. A withheld search answers an error that wraps `ErrOffline`, so each format answers what it answers without its upstream. Conan passes the literal start of the pattern as its word and answers the references it holds. The virtual roads keep their own question, because only they know the virtual repository's claims and pins. | A search or range for a blocked, claimed or not allowed recipe answers what the remote already holds. Everything else is unchanged. | One rule for all formats. The kit can hold it with one constant case per format. An exact name is judged exactly, so a delivered recipe is not withheld by a neighbouring prefix block. | Touches the format contract and the eight formats that call `Query`. |
  | B: a KeepsAway call in handleSearch | Before `searchUpstream`, ask `KeepsAway(rq.RepoRef(), oneName(p))` and answer from `searchRows` when it is kept away. | The same for `<name>/*`; a prefix pattern still leaks. | A few lines, the same shape as the virtual sibling. | The next format can forget it again, which is how four findings arose. Copies the stem overreach to exact names. |
  | C: document it as a gap | An `H-` entry on docs/security/remote-curation.md, no code. | None. | No work. | R-CUR-002 already promises the search guard; the page would contradict the rule. |

  **Chosen:** SRL-SEARCH-1. `remote.Query` withholds a query whose package the remote's rules do not deliver or, on a remote
  addressed directly, a global claim covers, and answers `formats.ErrOffline`; Conan then answers the references it holds,
  marked partial. This closes the exact name and the version range. For a pattern that names no single recipe, `handleSearch`
  (remote) and `searchMember` (virtual) ask `Resolver().KeepsAway` for the literal start of the pattern before the upstream.

  **Why:** One guard where every query passes closes the exact-name case for every format that names its package, with no
  contract change. The exact name is judged exactly, so a block of `boost-*` does not withhold the range of a delivered `boost`
  on the direct road. Documenting it would contradict R-CUR-002, which promises the guard.

  **Checked in the code by the decider:** Read `internal/formats/conan/search.go` (`handleSearch`, case Remote: `readAccess`,
  then `searchUpstream`), `conan/query.go` (`askUpstream` copies `q` and passes `Package: oneName(p)`),
  `internal/formathost/query.go` (`Query`: only the populate check; no rules, no claim) and the guarded sibling `searchMember`
  in `conan/virtual_read.go`. Pre-assessment right: - the flaw and its common case (`q=<name>/*` of a version range); - a
  pattern without a single name (`acme-*`, and a plain `conan search acme-secret`, which has no slash) has no `oneName`
  (`refs/pattern.go` `Names`), so the virtual road sends it unguarded too; - `KeepsAway` withholds stems
  (`repository/withheld.go` `stemCandidates`). That is the designed rule of R-NUGET-016 for a typed prefix; that it
  over-withholds an exact name was read, not run. Pre-assessment wrong: - It recommends a new contract member for search words.
  `internal/formats/remote.go` is the frozen contract, and npm (`npm/lookup.go:98`, `search.go:354`) and NuGet
  (`nuget/search_remote.go:137`) already guard a directly addressed remote with the existing `Resolver().KeepsAway`. No contract
  change is needed. - It lets the central guard answer the 403 for a query's package. Conan's search is a Listing of kit check
  23 (200 without the package, `conan/remote_conformance_test.go`) and R-CONAN-019 says the search is filtered, so a withheld
  query must answer as one that may not ask the upstream.

  **SR-208** (holds as reported): A VS Code extension search of a remote addressed directly is passed to the upstream without the search guard

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: guard in remote.Query | As SR-207 option A. Both VS Code searches pass their text (and the tag that stands in for it) as the search word; a withheld search takes the existing `ErrOffline` branch. | A search for a protected ID finds nothing on the remote, as it already does through a virtual repository. Free text that is no extension ID is not affected, because `KeepsAway` ignores a term that is no name of the format. | No new branch in the format: both handlers already answer an empty page on `ErrOffline`. | Part of a wider package. |
  | B: two KeepsAway calls in the format | Ask before both `Query` calls. | The same. | XS. | Leaves the class open for the next format. |

  **Chosen:** SRL-SEARCH-1. Both direct searches ask `rq.Host.Resolver().KeepsAway(ctx, rq, rq.RepoRef(), text)` before `Query`,
  as `remoteHits` does, and answer the empty page when the text is kept away. Not the pre-assessment's new contract member: the
  existing call is the sibling's and NuGet's and npm's.

  **Why:** Two calls of an existing function, the same answer the handlers already give without their upstream. A text that is
  no extension ID is not affected (`keepsAway` ignores a term that is no name of the format).

  **Checked in the code by the decider:** Read `internal/formats/vsx/restsearch.go` (`handleSearch`) and `gallery.go`
  (`search`): both call `Remote().Query` with the caller's text and ask nothing first. The sibling `remoteHits` in
  `virtualsearch.go` asks `KeepsAway` for the text and for each returned ID. Both direct handlers already answer an empty page
  for `ErrOffline`. Pre-assessment right on all of it. Not checked by me: that the editor's lookup by exact ID takes `lookup`
  and not `search`.

  **SR-209** (holds as reported): A Go remote addressed directly asks its upstream for a branch's .info and a checksum lookup before its rules

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the package's decision in remote.Query, the version's in the lookup | The central rule of SR-207 option A refuses a query whose `Package` the rules do not deliver, before the upstream. Go already sets `Package` on all of these queries. `handleSumDB` also asks `formats.Undelivered(rq, module, version)`, since a query carries no version. The checks of the fill itself (`sumOps.ReadRemote`) concern a delivered package or run as background work, which is exempt. | `go get module@main` of a blocked module answers `403 not_allowed_in_repository` with the reason, as its canonical version does today. A lookup of a refused version answers the same. | The same refusal and text on every road of the module; exact, without the stem rule. | A module fetched past Quader (a second proxy in GOPROXY) can no longer be checked against the relay here, which is what the rule asks for. |
  | B: KeepsAway in handleSumDB, Undelivered first in remoteQueryInfo | The report's fix, in the format only. | The lookup answers the 404 of a private module. | A few lines. | `KeepsAway` withholds stems too, so a blocked `github.com/acme/x-*` would refuse the lookup of a delivered `github.com/acme/x`. The text "private to this repository, add it to GONOSUMDB" is wrong for a blocked module. |

  **Chosen:** SRL-SEARCH-1. The guard in `remote.Query` withholds both queries by their package. For the true answer Go asks
  first: `remoteQueryInfo` asks `formats.Undelivered(rq, module, "", KindDocument)` before the query and keeps the version check
  after it; `handleSumDB` asks `formats.Undelivered(rq, module, version, KindDocument)` after `Authorize` for a lookup. Both
  answer `403 not_allowed_in_repository` with the reason.

  **Why:** The client hears the same refusal and text on every road of the module. `KeepsAway` would answer the 404 of a private
  module with the hint to GONOSUMDB, which is wrong for a blocked one.

  **Checked in the code by the decider:** Read `internal/formats/go/handlers_remote.go` (`remoteQueryInfo`: `Query` first,
  `formats.Undelivered` only for the resolved version), `go/relay.go` (`handleSumDB`: `private`, `Authorize`, `Query`) and
  `formathost/host.go` (`Authorize`: decision, patterns, global claim; no delivery rules). All three Go queries already set
  `Query.Package` (`sumdb.go:102`, `relay.go:144`, `handlers_remote.go:120`). R-CUR-003's kit clause reads "no request the rules
  refuse asks the upstream anything (a document, a file, an exchange or a query)", which settles the report's doubt.
  Pre-assessment right. The fill's own lookup (`sumOps.ReadRemote`) concerns a delivered module or runs as background work,
  which `queryChecks` already treats apart.


### SRL-SECRETREF-1: A secret the operator mounted from a file is no longer sent in clear text: a remote that uses one must speak https.

- **Findings:** SR-258
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  - The rule: a mounted secret (`secretRef`) of a remote travels only over https, or over http to a loopback address.
  1. **At the save.** `remoteResolver.bound` refuses a reference when the upstream's URL is http and its host is not loopback: 422 at the field (the password's or the header's `secretRef`) with the reason `https` and a sentence that names the rule and the two ways out. The helper is the package's own `loopbackHost` (`validate_ansible.go`).
  2. **At the hop.** `credential.binding` refuses a hop that is neither https nor to a loopback address, beside the host check. This covers a redirect, an extra host and the unsaved connection test.
  3. **The port stays free**, written down as a gap of its own: a folder binds a host name, not a port.
  4. **The decision** is recorded as a block of its own (decided by the development agent; it follows Q-REPO-493's purpose and the rule of the Ansible token endpoint). Q-REPO-493 keeps its text and gets a pointer.
  - Not touched: a typed value over http (today's warning), a declared account of the project `upstream`, the outbound proxy's password (H-3534).
- **Where:** `internal/repository/validate_remote.go` (`bound`), `internal/proxy/upstream/secret.go` (`binding`).
- **Tests:**
  - Unit, bytes, milliseconds:
  - `internal/repository`: a reference on `http://` of its own domain is refused at the password and at a sensitive header; `http://127.0.0.1`, `http://localhost` and https pass.
  - `internal/proxy/upstream`: `binding` with an http origin outside loopback refuses, with a loopback origin and with https it passes.
  - No new integration case; the stubs that use a reference use the folders `localhost` and `127.0.0.1`.
- **Gate:** Integration `repository`, `proxy`, `upstream`, `projects`, `api`, `conventions`, and the areas whose stubs use a reference: `ociremote`, `composerremote`, `huggingfaceremote`, `ansibleremote`, `cargoremote`, `terraformremote`, `helmremote`, `pypiremote`, `npm`, `mirror`.
- **Docs:** Spec: `repositories-and-proxy.md` R-REPO-033, the new decision block, a pointer in Q-REPO-493; `docs/decisions.md`. Security: `docs/security/data-and-secret-flow.md` (the binding's paragraph, and under "What this does not cover" a new gap: a mounted secret is bound to its domain, not to a port; live wherever another service answers on another port of a host under the domain). Manual: `docs/manual/administer/remote-repositories.md`, `docs/manual/reference/error-codes.md` if the reason is listed there.
- **Depends on / collides with, by its decider:** SRF-KEEP-1 works in the same Go package in other files (`delegated.go`, `upstream_ops.go`): no shared file. The packages that take SR-126, SR-127 and SR-297 change the proxy's and the assistant's binding and `sendCredentials`, other files.
- **What a user or administrator notices:** A remote with a mounted secret and a plain-http upstream outside the machine is refused at the field with the rule; https, or typing the value, works.
- **Shares files with** (not built side by side): SRL-CREDHOST-1
- **Settled across the groups (this holds where it differs from the points above):** No merge with SRL-CREDHOST-1 (other functions of internal/repository/validate_remote.go, another rule). It adds a rule beside the owner's Q-REPO-493 (a mounted secret needs https or loopback); its decision block stands until he objects.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-258** (holds as reported): A mounted secret (`secretRef`) is bound to its domain, not to https or a port

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a mounted secret needs https, or http to a loopback address | `bound` refuses a reference (password, sensitive header) when the upstream's URL is http and its host is not loopback, with a message that names the rule. `credential.binding` refuses the same at the hop. The port stays free, and Q-REPO-493 says so. | An administrator who points a mounted secret at an internal plain-http upstream gets a 422 at the field. They use https, or type the value, which stays possible with today's warning. | The operator who mounted the file never agreed to clear text. The rule is the assistant's, so Quader has one. The loopback case keeps the integration stubs working. | An internal upstream without TLS can no longer use a mounted secret. |
  | B: A, and the folder may name a port | `<domain>:<port>/`; without one, the default port only. | Every upstream on another port needs a renamed folder. | Closes the port as well. | Real private registries run on 5000, 8081 or 8443; it breaks them for a risk that needs a hostile service on the same host. A colon is awkward in mount paths. |
  | C: document it | An `H-` entry beside H-3534. | None. | No work; the save already warns of http. | The person warned is the writer, not the operator whose secret it is. |

  **Chosen:** SRL-SECRETREF-1. A mounted secret (the password or a sensitive header of a remote) is refused where it would
  travel over plain http to a host that is not a loopback address: 422 at the field at the save, and the hop's refusal in
  `credential.binding`, which also covers the unsaved test. The port stays free and is written down as a gap. Q-REPO-493's text
  is not changed; a decision block of its own records the rule.

  **Why:** The operator who mounted the file never chose clear text, and the writer who names it cannot read it but can expose
  it. One condition in two helpers, the rule the package already applies to the Ansible refresh token. A port in the folder name
  would break real private registries on 5000 or 8443 for a risk that needs a hostile service on the same host.

  **Checked in the code by the decider:** `internal/repository/secret_ref.go` `BindsHost` compares host names only;
  `validate_remote.go` `bound` is the save's check and `url` accepts `http://` with the warning `plain_http_upstream`;
  `internal/proxy/upstream/secret.go` `binding` checks the host at the hop; `internal/outbound/hop.go` `hostAllowed` gives a
  credential to an http hop when the origin itself is http. Pre-assessment right. Added by me: the rule "https, or http to a
  loopback address" already stands in the same Go package for another secret (`validate_ansible.go:46`, with the helper
  `loopbackHost`). Without TLS the folder's binding names a host nobody verified, so the owner's Q-REPO-493 holds only over
  https. The integration stubs that use a reference use the folders `localhost` and `127.0.0.1`.


Parts of this group that are built in a package of another group's file:

- `sweeps-gates/SRL-POLICIES-1`: [SRL-OWNERORACLE-1](low-authz.md)
- `sweeps-gates/SRL-LISTQUERY-1`: [SRL-LISTTEXT-1](low-crypto-scanners.md)

## Notes

The decider: Everything was read in the checkout at `49a4e7d59a`; nothing was built, run or measured. All nine findings hold and
get a fix; no owner question. **Where I left the pre-assessment** - SR-207/208/209: no new contract member for search words. The
existing `Resolver().KeepsAway` is what npm and NuGet already use on a directly addressed remote. The central guard keys on the
query's package only and answers `ErrOffline`, since a 403 would break Conan's search (a Listing of kit check 23). - SR-210:
built now, not after SRF-FILES-1; the reader exists. - SR-215: option B, not A. The identity routes stay and H-2720 is widened.
- SR-222: plus a second line in `textfold.Pattern`, because cargo's protocol search reaches it unbounded. **For the
orchestrator** - SRL-SEARCH-1 makes the two calls SR-110 asks for in Cargo (direct and virtual) and guards the Ansible role
search, which no finding names. If SR-110's decider cut a package of its own, one of the two builds them. - SR-258 is the one
decision the owner may want to see. It adds a rule beside his Q-REPO-493 (a mounted secret needs https or loopback) and takes
away a mounted secret on an internal plain-http upstream. I decided it because the same rule already stands in the package for
the Ansible token and his binding names an unverified host without TLS. The alternative is a documented gap beside H-3534. -
SRL-FINDS-1 and SRL-LISTQUERY-1 both touch `internal/api/v1/malware_api.go`, in different functions. **Seen beside the findings,
not changed** - `KeepsAway` treats an exact name as a possible stem, so a block or claim of `x-*` withholds the search of a
delivered `x` on the virtual roads that use it (Conan's `searchMember`, Go's `virtualPrivate`). Read from `stemCandidates`, not
run. - `AsProjectOwner` has no caller either (SR-072), same file as SRL-POLICIES-1. - An http outbound proxy takes a mounted
password in clear (H-3534, documented); SRL-SECRETREF-1 leaves it. **Not verified** - PostgreSQL's cost of a very long pattern,
and which pattern it accepts as \"matches nothing\" (SRL-LISTQUERY-1's one integration request shows it). - How a Bastion marks
cargo's `me` once it is a constant route (the gate's `bastion` area). - That no caller of `textfold.Pattern` negates the
pattern. - Run times are estimates from the size of the cases.

The first reader: Everything was read in the checkout; nothing was built, run or measured. **Seen beside the findings** -
SR-083's oracle (422 "names no repository" for a missing name, an empty page for a hidden one) stands in three more lists:
signatures_findings.go, signatures_gate_lists.go and signatures_gate_releases.go of internal/api/v1. Whoever takes SR-083 should
take all four. - `KeepsAway` treats an exact name as a possible stem, so a block or claim of `x-*` withholds a delivered package
`x` on the virtual searches that already use it (Conan, Go's lookup). This was read from `stemCandidates` and `Set.Blocks`, not
tested. SRF-SEARCH-1 should add the test first. **Not verified** - How npm's web-login approval behaves for a repository name
that does not exist (SR-215, option A). - PostgreSQL's cost of a very long pattern (SR-222) and its refusal of a negative offset
(SR-249). - Under which settings an infected file of an examination stays stored (SR-210). - That every integration stub using a
mounted secret answers on a loopback address (SR-258). The folders seen are `localhost` and `127.0.0.1` in the areas read. **No
owner question.** The nearest is SR-258: it narrows his decision Q-REPO-493 by the scheme. A typed value over http stays
possible, and the assistant's endpoint has the same rule, so it reads as a technical tightening. The decision block should still
say it was amended.
