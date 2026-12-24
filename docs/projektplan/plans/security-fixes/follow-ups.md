# Security fixes · Follow-ups with a decision of their own

One part of [the plan of the security review's fixes](../security-fixes-plan.md#follow-ups-the-builders-reported): finds the
builders reported whose option is a decision about security. On 2026-12-24 one agent read and ran each find, a second checked
the facts again and decided. The order across the queue and what is in work stand in the plan; where this page and the plan
differ, the plan holds. A frame leaves this page when its package lands; what it decided stands then in the specification:
SRF-ANSBOUNDS-1 in Q-ANS-176 to Q-ANS-178 of [ansible.md](../../../spec/formats/ansible.md); SRF-TARLINK-1 in Q-ARCH-1597 of
[architecture.md](../../../spec/architecture.md) and Q-PUB-59 of [pub.md](../../../spec/formats/pub.md); SRF-CONDAZSTD-1 in
Q-ARCH-1598, and Q-CONDA-81 and Q-CONDA-82 of [conda.md](../../../spec/formats/conda.md); SRF-CONDARELATIONS-1 in Q-CONDA-83 and
Q-CONDA-84 there; SRF-PUBVERSION-1, whose frame never stood here, in Q-PUB-60 of [pub.md](../../../spec/formats/pub.md);
SRF-TARGLOBAL-1 in Q-ARCH-1599 of [architecture.md](../../../spec/architecture.md) and in Q-ANS-179 of
[ansible.md](../../../spec/formats/ansible.md); SRF-TARLOCAL-1, whose frame never stood here, in Q-ARCH-1600 and Q-GEMS-62.

The commits the frames name (`7db69e12ed` SRF-CONDA-2, `499da55675` SRF-RPMBASE-1, `2987f2888a` SRF-ARCHIVE-1, `69f422abb2`
SRF-ANSBOUNDS-1, `8b107a9332` SRF-TARLINK-1, `f84a9ca03b` SRF-RPMZCK-1, `bd9461e477` SRF-PUBVERSION-1, `5831852091`
SRF-TARGLOBAL-1, `f0f3462ce7` and `e45e147f60` SRF-TARLOCAL-1) are the builders' own; the nine packages landed the same day, as
did what the frames call the branch `landing-sr`, so "built, not on `main`" is out of date and every package below starts from
`main`. "The decider" is the agent that decided, "the pre-assessment" the one that read first.

### SRF-REFETCH-1: A remote no longer downloads a file from its upstream again at every request when Quader has just refused it

- **Findings:** none of the report; reported by the builder of SRF-TARLINK-1 (a pub client asks again several times after a
  `502`, and Quader fetched the archive from the upstream each time) and stated by the decider of SRF-PUBWALK-1. The find holds
  and is wider than reported: it repeats for every format, for an announced digest that does not match, for a body that crosses
  the size limit and for a metadata document the format refuses. A second find came with it: a client's fetch that the fill hook
  refuses writes no failed download, so the tab **Downloads** never shows it, which R-UI-299 requires and the frame of
  SRF-PUBWALK-1 relies on. The find overstates one thing: the repetition is bounded. Requests at the same time share one fetch,
  and the bytes of a refused fetch count against its caller's budget of uncached bytes (R-LIM-006).
- **Size:** S to M: about 120 lines in `internal/proxy` (a new file of about 90, about 30 in five files; the pre-assessment's
  prototype is 80 and 21), unit tests with bodies of 80 KiB, one case of an integration area extended, the pages. No migration,
  no setting, no stored format, no screen.
- **What is built:**
  1. **The rule.** A replica remembers for 5 minutes that it refused what an upstream sent for a path, and answers a client's
     next requests for that path with the same refusal without asking the upstream. What is stored is served first, as before:
     the memory stands only where a fetch would start.
  2. **Which refusals are remembered.**

     | Refusal | Remembered |
     |---|---|
     | Quader's own rule or bound on bytes it read: a `502` of class `content_refused` or `bound` raised after body bytes were read (the fill hook, a format's reader around the body, a document's `PrepareFill`, the size limit crossed while reading, a body the spool can never hold) | at the first refusal |
     | Any other `502` whose retry decision is `repeats` (R-CUR-034) and whose body Quader read whole: an announced digest that does not match, a format's own integrity or identity check, a document or a package the format calls invalid or not the one asked (classes `integrity`, `upstream_invalid`, `upstream_unexpected`) | when the same bytes (their SHA-256) are refused a second time while the note of the first still counts |
     | An answer that is no `502` (a `422` of a manifest's reader, `503`, `504`, `429`, a `401` or `403` the format read; a `404` or `410` is the negative cache's) | never |
     | A class whose retry decision is `may_pass`: the upstream's `5xx`, the connection, the storage, an error inside Quader; `server_busy`; the shutdown; a fetch the offline switch cut or a client pre-empted; a cancelled request | never |
     | Another class of Quader's side (`configuration`, `gate_refused`, `storage`): a secret that is back or a quota that was raised changes no settings version | never |
     | A refusal before a byte of the body was read: an announced length above the limit, `AcceptResponse`, an unexpected media type. It costs one request without a body | never; recorded as a failed download (point 6) |

  3. **What a note holds and while it counts.** The key is the repository's ID, the path and the variant. The note holds the
     answer (status, code, sentence, without its cause chain), when the request was sent, when the refusal was decided, the
     repository's `config_version`, the digests the request announced, and the SHA-256 of the refused bytes where the body was
     read whole. It counts while all of these hold:
     - less than 5 minutes have passed since the refusal was decided. Not since the request was sent: a transfer may take longer
       than the hold;
     - the repository's `config_version` is the one of the refusal, so a raised limit or any other change of the settings ends
       it at once (R-REPO-040's criterion stays);
     - the request announces the same digests, so a listing that names other bytes ends it at once;
     - no invalidation of scope `negative` or `all` that covers the path is later than the time the request was sent, by the
       rule of a negative entry (`NegativeValid`, R-REPO-028, R-REPO-045).

     It lives in the replica's memory, in a registered cache of 4,096 entries. It ends with the process, so a release that
     relaxes a rule starts without any; nothing of it is in Valkey or in the database.
  4. **Where it is asked.** For a client's request, after the stored copy, the gone mark, the delivery rules, the offline
     mode, the circuit, the negative entry, the populate check and the vulnerability gate, and before the package's document is
     read, before a `HEAD` goes upstream and before the fetch; and where a request that waited for a flight checks again
     (`recheck`). A background request (a person's download and **Retry**, a bulk, a download ahead, a mirror's pass) never
     reads it and always asks the upstream; what it is refused is noted like a client's.
  5. **The answer of a remembered refusal.** The same status, code and sentence, followed by one sentence that says it comes
     from an earlier fetch and when the upstream is asked again, in durations, not clock times: "This is the answer of a fetch
     40 s ago; Quader asks the upstream again in 4 min 20 s." No `Retry-After`: the refusal is one another attempt repeats, and
     the header would invite the attempt. `Cache-Status: quader; hit; detail=refused` in the log, and a lookup result of its own
     beside `negative_hit`. A document with a stored copy is answered as after a failed refresh today: the stored copy as
     stale within `cache.maxStaleSeconds`, else the `502`. An item whose stored copy is lost and whose refill was refused keeps
     its `503 content_unavailable`. A remembered answer writes no failed download and no security event, counts no integrity
     failure and takes nothing of the caller's budget: nothing was fetched.
  6. **A client's refused fetch is a failed download.** `fillRefused`, `bodyFailure` (the limit crossed, a body beyond the
     spool, a `502` of a format's reader) and `admitBody` (`AcceptResponse`, an announced length above the limit, a body the
     spool can never hold) record the failure through `clientFailure`, as the integrity check and a refused document do
     already. The row is one of origin `client`, with the class and side `Describe` gives (R-CUR-034) and the throttle of
     Q-CUR-19. This revises Q-CUR-84, which left a format's refusal out and said when it would be revisited.
  7. **What remains is said** in an H- gap of `docs/security/remote-repositories.md` (the list under Docs).
  8. **Not built here**, each a find of its own if it is seen to matter: asking again with the refused answer's entity tag
     (`If-None-Match`), so that a refused file is not transferred again after the hold; sharing the notes between replicas; the
     class of a reader's refusal in the fills of conda, Hex, NuGet, VSX and others, which SRF-PUBWALK-1 names (until then their
     refusals are the upstream's kind and cost two fetches instead of one); a manifest refused with `422`.
- **Decisions** (the development agent's: a Q- block on `repositories-and-proxy.md` that names Q-REPO-205 as its precedent,
  and a note at Q-CUR-84 of `remote-curation.md`):

  *Whether a refusal is remembered, and where*

  | Option | For | Against |
  |---|---|---|
  | (a) No memory: the gap is documented, and only the failed download is recorded | smallest change; nothing can be refused from memory | every attempt of a client is a whole transfer: the pub client makes at most 7 attempts after a `5xx` by its source (`retryForHttp`, as `formats/pub.md` records), each a whole transfer; one Standard caller can make Quader fetch a refused file of 100 MiB about 950 times an hour within its budget [derived]; the upstream's rate limit and the remote's account pay for a failure that is certain; R-UI-299's "a failure that every attempt must repeat is not retried" stays true for the queue alone; a streamed client only ever sees a cut connection |
  | (b) Each replica remembers a refusal in its memory for 5 minutes (**chosen**) | 7 requests cost 1 or 2 transfers instead of 7 [run]; the mechanism the engine has for a lost item that cannot be restored (Q-REPO-205: per replica, 5 minutes, "each fetch is a whole transfer"); a restart forgets, which is what a release that relaxes a rule needs; a changed setting, cleared misses and another announced digest end it at once [run]; from the second request a streamed client reads the `502` with its reason [run]; no migration, no setting, no stored format | each replica learns for itself: n replicas fetch n times a window; a file the upstream repaired is seen by a client's request up to 5 minutes later; after each window the file is fetched once more |
  | (c) Remember the refused answer's entity tag and ask with `If-None-Match` | tied to the bytes; never stale; nothing is transferred twice while the upstream keeps the file | every attempt still costs an upstream request, a slot and the caller's budget, which is what a rate-limited upstream counts; a new meaning of `304` for an artifact beside revalidation, redirects to a CDN and continued fills; it needs the memory of (b) anyway; no answer for an upstream without entity tags |
  | (d) Share the notes between the replicas in Valkey | one or two transfers per installation instead of per replica | Quader would answer a refusal it read from Valkey, where today an entry can only make it answer `404` (R-REPO-028 "Refusal only", H-49); the build's version would have to be part of the key or a relaxed rule stays refused, and replicas of two versions disagree during a rollout; a stored format with its decoder and tests, to save n-1 transfers per 5 minutes |

  *Which refusals are remembered*

  | Option | For | Against |
  |---|---|---|
  | (a) Quader's own rule or bound on bytes it read at the first refusal; every other refusal another attempt repeats once the same bytes were refused twice (**chosen**) | uses what the engine already says of a failure (class and retry decision, R-CUR-034); a transfer damaged once and a refusal that says "ask again" heal at the second request [run]; needs no list of formats | two fetches instead of one for the formats whose reader's refusal is still classed as the upstream's; relies on a format giving `content_refused` or `bound` only to what the bytes decide |
  | (b) Every refusal at the first | simplest | a transfer damaged once, a listing that was not at hand, a secret store that did not answer: a real, installable package refused from memory for 5 minutes |
  | (c) Every refusal of Quader's side at the first, as the pre-assessment's prototype | one test of the side | a fill hook's `upstream_secret_unavailable`, `upstream_loop` and `quota_exceeded` and an unexpected media type are held at the first refusal [run]; none of them is a statement about the bytes, and what ends them changes no settings version |
  | (d) Quader's own rule or bound only | no second-time rule | an announced digest that does not match, the case the security review described, keeps its 7 transfers |

  *How long, and counted from when*

  | Option | For | Against |
  |---|---|---|
  | (a) 5 minutes from the refusal (**chosen**) | Q-REPO-205's period and reason; short enough that a repaired upstream needs no act of anybody; the answer says when | after a window the file is fetched once more: at most 12 times an hour per file and replica while it is asked [derived] |
  | (b) 5 minutes from the time the request was sent, as the prototype | one time stamp | a refused transfer of more than 5 minutes is not held at all, and two refusals of the same bytes are never recognised when each transfer takes 3 minutes [run]: the files that cost most are the ones not held |
  | (c) The repository's `notFoundTtlSeconds`, up to 24 hours | one setting an administrator knows | a refusal is not "the upstream does not have it"; a repaired package refused from memory for a day; `0` would turn it off |
  | (d) Longer the longer the transfer took, or doubling with each refusal of the same bytes | fewer transfers of a large file | a second rule for a case the caller's budget of bytes already bounds; a repaired file is seen later the larger it is |

  **Chosen:** (b), (a) and (a).

  **Why:** the case that really happens is a client that asks again within seconds, and a `502` invites it: package clients
  retry a `5xx` several times. Each attempt is a whole transfer whose end is certain, paid by the upstream's rate limit and the
  remote's account, and R-UI-299's rule that such a failure is not retried holds for the queue only. A memory of 5 minutes in
  the replica turns the burst into one transfer, or two where the cause may be the upstream's passing error, with the mechanism
  Q-REPO-205 chose for the same question. Its weakness is its fit: a restart forgets, and SRF-ANSBOUNDS-1, SRF-REALPKG-1 and
  SRF-CONDAZSTD-1 each relaxed a rule in a release, after which no real package may stay refused from memory. For the same
  reason nothing goes to Valkey, where a note would need the build's version and would give a writer on Valkey the words of a
  refusal. No real, installable package is refused that was not refused before: a note is only written when Quader refused the
  bytes, the stored copy is served before the memory is asked, and what can end the cause (the settings, the listing's digests,
  an administrator's act, a release) ends the note at once; only an upstream that serves other bytes under the same listing is
  seen up to 5 minutes later, and a person's **Retry** sees it at once. The three changes to the pre-assessment's prototype
  come from runs: the hold counts from the refusal, the first-refusal rule is cut down to the two classes that speak about
  the bytes, and an entity tag is left for later because it spares the transfer but not the request. The owner's rule "A
  remote's restrictions end where the data is stored" is untouched: no answer of the upstream's access control is remembered,
  and a stored item never reaches the memory. It is the development agent's decision: it changes sentences of R-REPO-040 and
  R-REPO-041 ("nothing is negatively cached") and revises Q-CUR-84, both the agent's, and no decision of the owner.

  **Checked in the code by the decider** (`main` at `7eb5b8a543`, by reading and in a scratch copy of its tree; unit level, a
  loopback stub, the real engine and spool):
  - Read: `Engine.Artifact` (`internal/proxy/artifact.go`) goes from the stored item through the gone mark, the delivery
    rules, the offline mode, the circuit, the negative entry, the populate check and the vulnerability gate to
    `documentFirst`, `head` and `fetchArtifact`; no step knows an earlier refusal. `fillRefused`, `integrityMismatch`,
    `bodyFailure`, `admitBody` and the refusal branch of `fillDocument` return the error and note nothing. `clientFailure` has
    four callers: `integrityMismatch`, `failed`, `fillDocument` and `refused` (`classify.go`).
  - By run, `main` as it is, a body of 200 KiB, three requests one after another: three upstream GETs each for a hook that
    refuses (held and streamed), an announced SHA-256 that does not match, a body above `maxArtifactBytes` with and without an
    announced length, `AcceptResponse` and a document `PrepareFill` refuses. Failed downloads recorded: 0 for the hook, the
    limit and `AcceptResponse`; 3 for the mismatch and for the document.
  - By run, the pre-assessment's prototype: of 7 requests 1 GET for `content_refused`,
    `terraform_module_source_refused` and `upstream_item_too_large`; 2 for `upstream_package_mismatch`, `upstream_failed`,
    `upstream_error`, `upstream_integrity_mismatch`, `apk_identity_mismatch` and a plain error; 7 for a reader's `422`, an
    internal error and `server_busy`. Two engines: 14 requests, 2 GETs. A remote that passes through: 7 requests, 1 GET. A note
    ends with another `config_version`, after 5 minutes, after an invalidation and with another announced digest. A transfer
    damaged once and a refusal that says "ask again" are stored at the second request. A background fill asks the upstream. A
    `HEAD` is answered from the note. A streamed client's second request reads `502 content_refused`.
  - By run, three checks of my own on that prototype, which are the corrections above. (1) The clock moved between the send
    and the refusal as a long transfer moves it: after 1 s or 4 minutes the next request is held, after 6 or 23 minutes it
    fetches again. (2) A fill hook that answers `upstream_secret_unavailable`, `upstream_loop`, `quota_exceeded` or
    `upstream_content_type_blocked` is held at the first refusal (classes `configuration`, `storage`, `content_refused`, all
    side Quader). (3) `upstream_package_mismatch` with transfers of 1 s or 2 minutes: 5 requests, 2 GETs; with transfers of 3
    or 6 minutes: 5 GETs.
  - By run, the cost of one refused fill whose hook reads the spooled body once more (host load about 22): 58 ms for 10 MiB,
    1.0 s for 100 MiB, 6.5 s for 1 GiB, of which the second read is 2, 23 and 153 ms; the body lies in the spool for that time.
    The pre-assessment measured 41 ms, 0.9 s and 8.2 s. On a real link the transfer is the size divided by the bandwidth.
  - Read: `bodyReader` (`fetch.go`) counts the bytes read from the upstream as the leader's uncached bytes, and step 9a counts
    the request before it is sent, so a refused fetch is paid by its caller. The limits are enforced by default; the hourly
    figures of the profiles (20 GB and 3,000 requests for an anonymous address, 100 GB and 20,000 for Standard) are read in
    `usage-and-limits.md`, not run.
  - Read: `sendOnce` sets the fetch's send time at each request, and `noteUnrepaired` (`lost.go`) counts its 5 minutes from the
    note. A negative entry holds a status of 404 or 410 and the send time, and R-REPO-028 lets it answer `404` and nothing else.
  - Read: `metadataAnswer` (`metadata.go`) answers a flight's error with the stored copy as stale within
    `cache.maxStaleSeconds`, so a remembered refusal given back by `recheck` is answered the same way (derived, not run).
  - Read: the update of a repository raises `config_version` in the same statement (`queries/repository.sql`).
    `test/integration/proxy/limits_test.go` raises the limit on a remote built by hand without a new version and asks a path
    whose announced length was refused; that refusal is not remembered here, so the test stays as it is.
  - Read: Hugging Face's `InspectFill` answers `502 upstream_failed` "ask again" when the commit's listing left the replica's
    cache, and the next request reads the listing again; after a success it is classed `upstream_invalid`, so the second-time
    rule takes it.
  - Read: `test/integration/proxy/hook_test.go` refuses with a plain error and asserts 2 GETs after the second request; by the
    unit run of a plain error (2 GETs of 7) the assertion holds and a third request adds none.
  - Read in the diff of SRF-TARLINK-1 (`8b107a9332`): `Describe` gives an archive refused under `untrusted.ErrThroughLink` the
    class `content_refused` whatever code the format answered, so on that tree it is remembered at the first refusal (derived).
  - Where the pre-assessment was wrong or is changed: its hold counts from the send; its first-refusal rule takes every class
    of Quader's side; its sentence names clock times in UTC; its change of the label "Misses only" on the remote's cache dialog
    is dropped (the scopes stay as they read, the manual says what they also end). Confirmed of it by my own runs: the baseline,
    the table by code, what ends a note, the two engines, the missing failed download.
  - Not checked by the decider: any integration area; a waiter on another replica with Valkey; a real client; the tab
    **Downloads** itself with a client's refused fetch; a stored document served stale from a remembered refusal and the refill
    of a lost item (both derived from reading); the memory of a note; whether an instance setting that changes a bound at run
    time exists beside the repository's settings and the configuration file; the answers `304` of public registries (the
    pre-assessment's, for option (c)).
- **Where:**
  - New `internal/proxy/refused.go`: the cache, the note, "does it count", "note a refusal". `internal/proxy/engine.go`: the
    field and its registration.
  - `internal/proxy/artifact.go`: `Artifact` (the question before `documentFirst`), `fillRefused` and `integrityMismatch` (note
    and record). `internal/proxy/flight.go`: `recheck`.
  - `internal/proxy/metadata.go`: `fillDocument` (note), `bodyFailure` (note and record). `internal/proxy/fetch.go`:
    `admitBody` (record only).
  - `internal/proxy/cachestatus.go` (the detail `refused`), `internal/proxy/metrics.go` (the lookup result).
  - `internal/errs/codes.go`: the catalogue text of `upstream_item_too_large`, which says that nothing is negatively cached
    [read]. `api/openapi.yaml`: the scopes `negative` and `all` of a cache invalidation also end what a
    replica remembers of a refusal.
  - Nothing under `web/`.
- **Tests:** unit, in `internal/proxy` on the world of `largefiles_test.go`, bodies of 80 KiB, each table under 0.1 s [run:
  0.04 to 0.07 s]; no CI leg gains a second, and a format added later adds nothing.
  - One table by refusal: the GETs of 7 requests (1, 2 or 7) for each row of point 2, a hook's `upstream_secret_unavailable`
    and a refusal before the body among them.
  - One table of what ends a note: 5 minutes from the refusal, `config_version`, an invalidation, another announced digest.
    A refusal decided 6 minutes after its request was sent is held.
  - A transfer damaged once and a refusal that says "ask again" are stored at the second request. Two refusals of the same
    bytes whose transfers take 2 minutes each are held at the third request.
  - A background fill asks the upstream and its refusal is noted for a client. A `HEAD` is answered from the note.
  - A document with a stored copy: the copy as stale, no GET. A lost item whose refill was refused: `503`, no GET.
  - The answer: the status, the code, the first sentence unchanged, the second sentence with both durations, no `Retry-After`,
    `detail=refused`.
  - The recording: one failed download of origin `client` for a hook's refusal (class `content_refused`, side Quader), for the
    limit crossed and for `AcceptResponse`; none for a remembered answer.
  - Integration `proxy` (`hook_test.go`): the comment "no negative entry" changes and the case asks a third time, still 2
    GETs; milliseconds, no new data.
- **What the builder proves with the real tool:** the pub client through a pub remote of a local stub that counts its
  requests, on a tree that holds SRF-TARLINK-1: for an archive Quader refuses as `content_refused` the stub sees one GET of the
  archive however often the client asks again, the client ends with the `502`, and the tab **Downloads** shows one failed
  download of a client that names Quader and the rule. The builder opens the tab once and reports the row's sentences. Then,
  with an archive whose bytes do not match the listing's SHA-256: two GETs. Not a test; the numbers go into the decision block.
- **Gate:** `proxy`, `pubremote`, `virtual`, `conventions`, and one run of every remote area whose tests refuse an upstream's
  file and ask for the same path again. Candidates by the pre-assessment's grep for `502`: goremote, hexremote, apkremote,
  condaremote, conanremote, debremote, terraformremote, vsxremote, huggingfaceremote, ollamaremote, ociremote, npm, nuget,
  rpmremote, cranremote; the builder narrows the list by reading and names what it ran. A test that expects a repaired
  upstream to be read by the next request without a new `config_version`, another announced digest or an invalidation states a
  behaviour this package changes: it is reported with its name and changed with the spec's sentence, not bent.
- **Docs:**
  - Spec `repositories-and-proxy.md`: R-REPO-025 (the step between 9 and 9a, and `HEAD`), R-REPO-026 (what a request that
    waited checks again), R-REPO-028 (a pointer: the refusals are not negative entries), R-REPO-040 and R-REPO-041 ("nothing is
    negatively cached" becomes what is remembered and what ends it; the criterion of the raised limit stays), R-REPO-045 (the
    two scopes also end a remembered refusal), R-REPO-047 (the detail and the lookup result), a Q- block with the tables and
    the runs. `remote-curation.md`: R-CUR-011 ("A client's failed fetch": which refusals), a note at Q-CUR-84. `api-and-ui.md`
    R-UI-299: one sentence that a client's request is not fetched again either. `architecture.md`: the list of registered
    caches where it stands.
  - Security: `docs/security/remote-repositories.md`: the rows of the size limit and of the announced digests, and **an H-
    gap** in its last section: each replica learns for itself; after 5 minutes the file is fetched once more; a refusal of the
    upstream's kind whose transfer takes longer than the hold is fetched at every request as before, within the caller's
    budget; a manifest refused with `422` and a refusal before the body cost a request each time; a format that judges a file
    by a listing beside it sees a renewed listing up to 5 minutes late after two refusals of the same bytes; a repaired
    upstream is seen by a client up to 5 minutes late.
  - Developer: `docs/developer/proxy.md` (the request path, the table "State per replica", the fill's refusals),
    `test-cost.md` (the rows of the new tests).
  - Manual: `administer/remote-repositories.md` and `administer/remote-downloads.md` (a refused file is not fetched again for
    5 minutes; **Retry** asks at once; clearing the misses or changing the settings ends it; a client's refused fetch is
    listed),
    `reference/error-codes.md` through the catalogue.
  - Plan: the package's rows; the sentence of SRF-PUBWALK-1's frame "a refused fill that is fetched again at every request"
    under "Not built here" goes with the landing.
- **Depends on / collides with:** after SRF-TARLINK-1 (`8b107a9332`, landed): no shared hunk, but its class for an archive
  written through a link is what makes pub's refusal one of the first kind. Before SRF-PUBWALK-1 or together with it: point (1)
  of its proof with the real tool needs the failed download this package records; both change the catalogue text of
  `upstream_item_too_large` in `internal/errs/codes.go`. SRF-FILLCHARGE-1 changes `fillDocument` of `internal/proxy/metadata.go`
  around `PrepareFill`: the same function, not built side by side. SRF-BOUNDKEYS-1 gives more refusals the class `bound`, which
  are then remembered at the first refusal; no shared file. SRF-CONDAZSTD-1 and SRF-REALPKG-1: no shared file but
  `docs/developer/test-cost.md`.
- **What a user or administrator notices:** a client that asks again for a file Quader has just refused gets the same `502`
  at once, with one more sentence that says the answer is of an earlier fetch and when Quader asks the upstream again; the
  upstream sees one transfer, or two, instead of one per attempt. A client whose download was cut at the first attempt reads
  the reason at the second. The tab **Downloads** lists a client's fetch that Quader refused, with whose refusal it was; until
  now it listed none. A file the upstream repaired is fetched by a client's request up to 5 minutes later; **Retry** on the
  tab, a changed setting and clearing the remote's misses ask at once. Nothing to set.
- **For the owner:** none to decide. One line for the release notes: a file Quader refuses is no longer downloaded from the
  upstream again at every attempt of a client, and the failed download is listed.

### SRF-GEMPLATFORM-1: Gems named by their content address or under an old platform spelling can be fetched through a remote

- **Findings:** none of the report; the gap H-4974 of `formats/rubygems.md`, seen by run by the decider of SRF-PUBVERSION-1
  (`hpricot-0.6-mswin32`, `hpricot-0.8.3-i386-mswin32`). The find holds and is wider than its name. Of the 1,956 files of the
  public registry a remote has no path for, 489 are no old spellings: they are files the registry names by their content address
  (`prometheus-client-mmap-1.9.0-a6fa4896.gem`), a naming its Compact Index API guide describes and that gems published since
  2026-08 use. By the gem client's public source, a client that knows content addresses prefers such a file when it matches
  the running Ruby and has no second name to ask for; a Quader remote answers `404` for it. The other 1,467 are what the gap
  describes: a platform as the gem itself spelled it (`mswin32`, `i386-mingw32`, `jruby`, `i686-linux`, `x86_64-netbsd`).
- **Size:** M: about 70 lines in the reader and the fill (the decider's prototype of `names/names.go` and `hooks_remote.go`:
  64 in, 8 out), about as much again for the index line's field, the catalogue, the mirror plan, the built specs files and the
  view, two lines outside the format, unit tests with gems of about 4 KB, two integration cases extended, the pages. No
  migration, no setting, no new error code, no new screen element or sentence.
- **What is built:**
  1. **The rule: what the last part of a file name may be.** A gem's file is `<name>-<version>.gem` or
     `<name>-<version>-<last part>.gem`. `names.ParseFull` keeps its one reading (the shortest name whose rest is a version and
     a last part it accepts, Q-GEMS-60) and accepts as the last part:
     - a platform as RubyGems writes it today (unchanged, `gemver.ParsePlatform`);
     - a content address: 8 to 64 lower-case hexadecimal digits;
     - a platform in a spelling of its own: at most 64 characters of letters, digits, `.`, `_` and `-`, in which every part
       between hyphens begins with a letter (`mswin32`, `i386-mingw32`, `jruby`, `x86_64-darwin10.7.0`, `x86_64-netbsd`,
       `universal-hpux`);
     - one closed family with a number part: `x86-mingw32`, `x86-mswin32`, `x64-mingw32` or `x64-mingw-ucrt`, followed by one
       or two Ruby versions of dotted numbers (`x86-mingw32-1.9.1`, `x64-mingw-ucrt-3.2-3.2.2`).

     `gemver.ParsePlatform` stays as strict as it is for a specification, a dependency and a push. The same reading serves the
     `.gem`, its `quick/Marshal.4.8/….gemspec.rz`, `Classify` (package and version of a path for access, delivery rules and
     exposure), `UpstreamRequest`, `BeforeArtifact` and `ReadsBack`, in every class.
  2. **What the fill holds a fetched file to** (`InspectFill`). Name and version of the specification are the path's, as
     today. The last part of the path is one of:
     - the specification's platform (today's check);
     - the platform as the specification itself wrote it (`gemfile.Spec.OriginalPlatform`), character for character;
     - a content address that is the beginning of the SHA-256 of the file's own bytes, on a gem that is not a pure gem.

     Everything else stays `502 upstream_package_mismatch` with today's sentence and nothing stored: another gem, another
     version, another platform, another spelling of the same platform than the gem's own (`i386-mswin32` for a gem that wrote
     `mswin32`), an address of other bytes, of another gem's or another version's file, an address on a pure gem. A file
     Quader does not read (Q-GEMS-42) is still stored as it came, but one at an address path is held to the address first: its
     SHA-256 begins with it, or it is `502`.
  3. **A name the upstream does not list stays `404` at the gate**, without a fetch: `acme-1.0-x86-mswin32.gem` where the
     upstream lists `1.0-mswin32`. A client that asks today's spelling first and the gem's own name after the failure depends
     on that `404`; it holds today and must keep holding.
  4. **What is recorded.** The file's row keeps the last part of the path in `platform`, which is how the upstream's `info`
     file lists the file (`mswin32`, `6a6bdd36`), and the line keeps the upstream's bytes, `platform:` included. Every join of
     the remote is by that text: the held lines of the served `info`, the gate's line of `BeforeArtifact`, delete, restore and
     copy. The line Quader writes itself when the stored `info` does not list the file (`index.FromSpec`) names the path's last
     part and, for an address, the key `platform:` with the specification's platform. No migration: the column takes 1 to 64
     characters and is defined as the platform the file is served at.
  5. **The index line knows `platform:`.** `index.InfoLine` reads the key and writes it back as it stood, before
     `created_at`, so a line that Quader renders again (a version copied into a local, a virtual's `info`, a remote with rules)
     keeps it. Without the key a client no longer recognises the row as a content-addressed file.
  6. **An address is never shown as a platform** (R-UI-283). The version's view (`platforms`, a dependency's platforms),
     `include=platforms` and the remote's catalogue name a file at an address by its real platform: the specification's for a
     stored file, the line's `platform:` value for the catalogue. A file under a spelling of its own is named as the upstream
     lists it. Each name stands once in the two lines that join them (the gem page's platforms of a version, the version
     page's fact **Platforms**). The version's lead file, whose summary, license, yank state and required Ruby stand for the
     version, is the pure gem, else the first file that is not at an address, else the first.
  7. **Specs files Quader builds or renders leave files at an address out**, as the public registry's do (`listedOfServed`,
     `specs.go`). `versions` and `info` keep them: that is where a client finds them.
  8. **The mirror plan and the version probe leave out a line whose file name does not read as that gem's file.** On main
     `MirrorPlan` builds a path of every `info` line unchecked; after this package that concerns the few lines of point 9.
  9. **What stays refused**, written as the H- gap that replaces H-4974: 64 of the 1,893,317 files the public registry listed on
     2026-12-24, in ten gems. Their last part holds a part that begins with a digit and is no platform of today
     (`universal-rubinius-1.2`, `universal-ruby-1.8.7`, `java-17`, `1.1.1`, `universal-.net-2.0`), so the name reads as another
     gem's (62) or not at all (2, `universal-.net`). Two more read and are refused by the fill: `asciidoctor-reducer`
     `1.0.0-beta.1` and `1.0.0-rc.1`, versions the registry lists with a hyphen; that is a find of its own (SRF-GEMHYPHEN-1).
  10. **Not built here**, each a row of the plan (SRF-GEMLOCAL-1, SRF-GEMLABEL-1): a local repository takes one file per
      platform and version, so several builds of one platform, one per Ruby, cannot be pushed to it; a local stores platforms
      the gem library reads as unknown under one name (`x86_64-windows` and `x86_64-netbsd` both as `x86_64-unknown`); a label
      "platform, Ruby" per file in the version's list of files; an e2e case, which waits for a client image whose RubyGems knows
      content addresses.
- **Decisions** (the development agent's: Q- blocks on `formats/rubygems.md`, applied in R-GEMS-002 to R-GEMS-006, R-GEMS-015
  and R-GEMS-024):

  *How a remote comes to serve a file whose name does not end in a platform of today*

  | Option | For | Against |
  |---|---|---|
  | (a) Read the last part from the path by a rule, and hold the fetched file to what its name says (**chosen**) | one reader and one check for every class and every place that reads a path; the core keeps deciding package and version from the path alone; no lookup, no contract change, no migration; prototype of 64 lines run over 125 real files and every listed file name [run] | the key column `platform` holds an address or an old spelling for such a file, so every place that shows a platform must be looked at (points 6 and 7) |
  | (b) Content addresses only; old spellings stay a gap | the half that fails for a current client and grows | leaves 1,403 real files refused that the same function reads for a few lines more; the gap needs its text, its test and a second visit |
  | (c) Take the split of a file name from the upstream's `info` file instead of the path | the registry's own answer; could serve all 1,956 | `Classify` and the route's package decide access, delivery rules and exposure from the path before any document is read; it needs a contract change and a lookup per candidate name, which Q-GEMS-60 weighed and left; gains 64 files over (a) |
  | (d) Keep the gap and correct its text | nothing to build | a version with address files cannot be installed through a remote on a matching Ruby, and their number grows; hiding the lines would change the upstream's `info` and still break a lock file that names an address |

  *Which last parts the reader accepts* (every file name of the registry's `versions` read back, 1,893,317 files)

  | Option | Right | Reads as another gem | No reading | Read rightly on main, now wrong | Against |
  |---|---|---|---|---|---|
  | main: a platform of today | 1,891,338 | 91 | 1,865 | – | the gap |
  | (a) plus address and a closed pattern of old spellings (the pre-assessment's) | 1,893,178 | 62 | 54 | 0 | a list to maintain that knows only the public registry's history; refuses `x86_64-netbsd`, `x86_64-windows`, `universal-hpux` and the Windows files with a Ruby version, 52 files |
  | (b) plus address and any spelling whose OS the gem library knows | 1,893,181 | 63 | 50 | 2 | breaks a gem that works today (`shopify-proxy-2-jit`) |
  | (c) plus address, every spelling whose parts begin with a letter, and the Windows platforms with a Ruby version (**chosen**) | 1,893,230 | 62 | 2 | 0 | a gem named `foo-1.0` in a version of eight or more digits reads as `foo` 1.0 at an address (the address's cost, the same in (a)); none is listed |
  | (d) plus anything that begins with a letter | 1,892,987 | 307 | 0 | 302 | breaks 302 files that work today |

  *What the fill holds the last part to*

  | Option | For | Against |
  |---|---|---|
  | (a) The specification's platform, the specification's own spelling of it exactly, or an address that begins the file's SHA-256 on a platform gem (**chosen**) | what the registry does: it names the file by the specification's original platform; holds for 113 of 113 real platform gems read [run]; one file has one name, so no second path can store the same file under another row | none seen |
  | (b) Any spelling RubyGems maps to the specification's platform (the pre-assessment's) | no reliance on the registry's naming | accepts `i386-mswin32` for a gem that wrote `mswin32`, a file the upstream does not have under that name; cannot tell `x86_64-netbsd` from `x86_64-windows`, which both map to `x86_64-unknown` [run] |
  | (c) Name and version only; the line's checksum binds the rest | least code | the checksum is the same upstream's word, and a file without a line has none; the check exists so that an upstream cannot serve another platform's file under a path |

  *What is recorded and shown for such a file*

  | Option | For | Against |
  |---|---|---|
  | (a) The row keeps the path's last part; a label is that part, and for an address the real platform (**chosen**) | the row's key is the upstream's line and the served path, so held lines, delete, restore and copy join without a mapping [read, run]; several address files of one platform are several rows; no migration | each place that shows a platform is checked once (points 6 and 7) |
  | (b) The row keeps the specification's platform | the column always reads as a platform | 24 address files of one version on six platforms would be six rows; the served path and the upstream's line no longer name the row [read] |
  | (c) A second column for the last part | both texts side by side | a migration and a wider key for what the specification the row keeps already says; the migration that dropped `original_platform` defined `platform` as the one the file is served at |

  *Whether a local repository takes such files by a push in this package*

  | Option | For | Against |
  |---|---|---|
  | (a) No: finds of their own (**chosen**) | a push stores a gem under today's spelling, and line, path and file agree [run]; publishing by content address is a feature with choices of its own (the key of a row, the `409` of a second file, what `gem push` answers), which the public registry itself keeps behind a switch per account | a local still answers `409` to a second build of one platform for another Ruby |
  | (b) Content-addressed publishing to a local, here | one behaviour in every class | size L; holds up the remote's fix for a case nobody reported |

  **Chosen:** (a), (c), (a), (a) and (a).

  **Why:** Features come first (rules.md, hard rule 10), and these are real files the public registry serves and a client
  installs; refusing them protects nothing, because the path names them and the fill still binds the file to its name. The
  content addresses are the urgent half: they are current, they grow, and a client has no fallback for them. The old spellings
  come with the same two functions. The reading is the place to be careful, because package and version of a path decide
  access and delivery rules, and Q-GEMS-60 holds that a path has one reading. The chosen rule is not a list of what the public
  registry happened to collect but a property that can be proven: a true file name is name, version and last part, a version
  holds no hyphen and begins with a digit, so a shorter name can only be read when the last part swallows the true version; a
  last part none of whose parts begins with a digit therefore never gives a name a second reading. That is why it reads more
  real files than the closed list and breaks none, also for another gem server's spellings. Only the address and the closed
  Windows family can coincide with a version, and both are bounded: the address by its form, the family by four platforms. The
  fill is exact where the pre-assessment mapped: the registry names a file by the gem's own spelling, all 113 real platform
  gems agree, and an exact check leaves one path per file. The row keeps the path's part because everything a remote joins is
  the upstream's text. It is the development agent's decision: it refines the agent's own Q-GEMS-60 and R-GEMS-003, follows
  the owner's rule that a hash is a detail, and changes no decision of the owner.

  **Checked in the code by the decider** (main `d37cd97c9f`, by reading and in a scratch copy of its tree;
  `internal/formats/rubygems` and `formats/rubygems.md` are the same in the landing tip `6cb0470b66` and in `f84a9ca03b`):
  - Read, why the path is refused. `names.ParseFull` is the one reader of a file name; the last part must pass
    `gemver.ParsePlatform`, which wants a letter first and `NewPlatform(s).String() == s`. `matchFull` (`routes.go`) then has
    no route, and `Classify`, `classifyRemote`, `UpstreamRequest`, `BeforeArtifact` and `ReadsBack` share the reader.
    `InspectFill` compares `names.GemPath(spec.Full())` with the path, and the specification's platform is already mapped
    (`mappedPlatform`, `gemfile/yaml.go`), so a file at an old spelling or an address would be `502` even with a route.
    `gemfile.Spec.OriginalPlatform` keeps the gem's own spelling.
  - Read, what joins by the row's platform: `commitFill` and `upstreamLine` (`hooks_remote.go`), the held lines (`held.go`),
    `copy.go` (the target path is parsed and compared with `r.Platform`), `delete.go` (`gemPathOf(r)`), `push.go`
    (`fileKey.platform`). `rubygems_files.platform` is `text` of 1 to 64 characters in the key. `index.ParseInfoLine` skips
    unknown keys and `RenderInfo` writes only the known ones. `MirrorPlan` makes `names.GemPath` of every line.
    `describe` (`view.go`) takes the pure gem as lead, else the first row by platform text, which for a version with address
    files is an address file and its pinned Ruby; `platformsOf` and `dependenciesOf` name `f.Platform`. `Package`
    (`catalogue.go`) lists each line's suffix as a platform. `listedOfServed` (`build.go`) puts every entry's suffix into the
    specs files. `Runtimes` (`internal/formatdata/rubygems/facts.go`) is a union over the files and a version is graded on
    "cannot run on any supported release" (R-VULN-038), so an address file's pinned Ruby can only add a need, never narrow
    the version: no change there.
  - By run, the registry's `versions` on 2026-12-24 (25,434,631 bytes, 1,893,317 live files of 200,515 gems, 23 with a name
    R-GEMS-003 refuses) through main's reader and through nine variants of the rule: the table above. Refused on main: 1,956
    in 68 spellings: 489 content addresses (15 gems: `pico_phone` 160, `re2` 90, `rubydex` 60, `lobzique` 52,
    `gitlab-glfm-markdown` 30, `prometheus-client-mmap` 24, `kobako` 21), 1,356 old spellings whose OS the gem library knows
    (188 gems), 106 whose OS it reads as unknown (22 gems), 5 with a digit first. By spelling: `mswin32` 380, `i386-mingw32`
    305, `i386-mswin32` 288, `jruby` 218, `i686-linux` 49, `universal-rubinius-1.2` 38, `i586-linux` 25,
    `x86_64-darwin10.7.0` 15, `x86_64-windows` 12, `i486-linux` 11, `x86_64-netbsd` 9. The chosen rule reads 1,892 of the
    1,956; the 64 left are `libnotify` 19, `rbx-require-relative` 11, `rbx-trepanning` 11, `rbx-linecache` 7, `version_test`
    4, `rbx-tracer` 3, `test1234567890` 3, `rb8-trepanning` 2, `iron-term-ansicolor` 3, `ji2p` 1. The Windows family is 14
    files (`iseq` 12, `wxruby3` 2). The pre-assessment's counts reproduce.
  - By run, real files of the public registry, fetched once and deleted: 125 in two samples (25 picked, 7 address files among
    them; 100 at random among the refused, at most 200 KB each, over more than 60 spellings). Main stores none as a gem: 94
    have no route, 30 are `502` at the fill, 1 reads as another gem and is stored unread. For every platform gem Quader reads,
    113 files, the path's last part is `OriginalPlatform` exactly. With the prototype 103 are stored, each held to its line's
    checksum where a line exists; 4 of them unread by Q-GEMS-42 (a YAML tag, an invalid dependency name twice, `1-2-3-4`);
    refused are the files of point 9.
  - By run, the prototype (64 lines in, 8 out, in the reader and the fill): every unit test of
    `./internal/formats/rubygems/...` passes except one assertion that must change (`names_test.go:57` lists
    `gems/rack-1.0-i686-linux.gem` as no path), and one test call takes the new argument (`remote_bound_test.go`). Crafted
    gems of 4 KB. Stored: an address of 8, 12 and 64 digits, a platform of today, the gem's
    own `mswin32`, `i686-linux` and `x86_64-netbsd`, and `x86-mswin32` for a gem that wrote `mswin32`. No route: an address of
    7 digits that begins with a digit. `502`: an address in upper case, of other bytes, of another gem, of another version, on
    a pure gem; `i386-mswin32` for a gem that wrote `mswin32`; `i586-linux` for an `i686-linux` gem; an old spelling on a pure
    gem, on another platform's file, another gem's, another version's; `x86_64-netbsd` for an `x86_64-windows` gem. Readings
    kept: `jruby-jars-9.4.0`, `mswin32-tools-1.0`, `shopify-proxy-2-jit-3.6.5-aarch64-linux-musl`,
    `sorbet-static-0.5.1-universal-darwin-20`, `foo-2-deadbeef-1.0`. Changed, as the tables say: `foo-1.0-20261224` reads as
    `foo` 1.0 at an address.
  - By run, over the in-memory host: a remote whose upstream lists a pure gem, a platform gem, an address file and a `mswin32`
    file stores and serves the four, each held to its line; the rows keep `ruby`, `arm64-darwin`, `6a6bdd36` and `mswin32` and
    the upstream's line; `info` is the upstream's bytes; after the upstream drops three lines the held lines are served with
    `platform:`; `gems/acme-1.0-x86-mswin32.gem` is `404` at the gate; both `.rz` paths route; `Classify` names package `acme`
    and version `1.0` for the address path. A local on the same code (its push is not touched): `mswin32` is stored as
    `1.0-x86-mswin32`, `jruby` as `1.0-java`, `x86_64-windows` as `1.0-x86_64-unknown`, then `x86_64-netbsd` is `409`, and a
    second `arm64-darwin` build for another Ruby is `409`.
  - Read in public sources and by one request each on 2026-12-24. The Compact Index API guide
    (guides.rubygems.org/rubygems-org-compact-index-api): the part after the version is a suffix, "for a content-addressable
    gem it is the content address", and "the platform key is present only for content-addressable gems"; such rows pin one
    Ruby with `ruby:~> X.Y.0` and require `rubygems:>= 4.1.0.a`. The registry's public source (`app/models/version.rb`,
    `pusher.rb`): the address is `[0-9a-f]{8,64}`, the first eight hexadecimal digits of the SHA-256, longer until unique; a
    file is named by the specification's original platform; pushes by content address stand behind a switch per account. The
    live `info/prometheus-client-mmap`: version 1.9.0 has 24 address lines beside six platform lines and the pure gem, each
    address the beginning of its line's checksum. In 8 `info` files with such lines, 210 `platform:` values, all plain. The
    live `latest_specs.4.8.gz` (203,453 entries) and `prerelease_specs.4.8.gz` (96,456): no address, and old spellings as the
    gem wrote them (`mswin32` 85, `i386-mswin32` 35, `i386-mingw32` 24). The gem client's public source
    (`content_address.rb`, `resolver/api_specification.rb`, `remote_fetcher.rb`): a row is content-addressed when its suffix
    has the address's form, `platform:` is present and one Ruby is pinned; such a file built for the running Ruby ranks first;
    a download asks `gems/<full name>.gem`, and after a failure the original name, where the platform was written otherwise,
    and nothing where the file is content-addressed. Bundler's public source: a lock file lists the addresses.
  - Read, the gem library's platform rules (`Gem::Platform`, its public source) against the 68 refused spellings: Quader's
    `NewPlatform` and `mappedPlatform` give the library's reading for every one. By those rules an `x86_64-netbsd` gem and a
    NetBSD machine both read as `x86_64-unknown` and match, so "nobody can install it by platform" does not hold for these
    files.
  - Where the pre-assessment was wrong or is changed. Its trace, its counts and its prototype's behaviour hold wherever I
    checked them. Changed: (1) the closed pattern of old spellings becomes the rule of parts that begin with a letter, plus the
    Windows family: 52 more real files, no reading broken, and no list of one registry's history. (2) The fill's `Maps` (any
    spelling RubyGems maps to the platform) becomes the gem's own spelling exactly. (3) "The files with an unknown OS match no
    platform properly" is wrong for `x86_64-netbsd` and its like. (4) It names the display of platforms but missed the
    version's lead file, and it proposed only a test for the mirror plan, which needs the filter of point 8. (5) Its "three
    lines write `platform:= arm64-darwin`" I did not see in 210 values; the field is kept as written, so both pass. (6) "By
    its source the registry leaves address files out of its specs files" now holds by the two live files. (7) Size M, not S
    to M.
  - Not checked by the decider: a gem client or Bundler through Quader, which is the builder's proof below; the integration
    areas and PostgreSQL; the mirror engine (that a planned path without a route fails its gem's pass is read in
    `internal/mirror/fill.go` by the pre-assessment); a virtual and a remote with rules by run; delete, restore and copy of
    such rows by run; the registry's download counts and publish dates (the pre-assessment: 526 of the 1,956 files are of the
    last five years, 489 of them addresses; downloads of the old files are all-time sums that say nothing of today); the
    registry's `specs.4.8.gz`; upstreams other than the public registry; the parts of the package the prototype does not hold
    (points 4's own line, 5 to 8, and the address check of an unread file), which are derived from the reading above.
- **Where:**
  - `internal/formats/rubygems/names/names.go`: `ParseFull`, a new exported `Address`, the two rules; the comments of
    `ReadsBack` and `ParseGemPath`.
  - `internal/formats/rubygems/hooks_remote.go`: `InspectFill` (the check, also for an unread file at an address),
    `filledGem`, `commitFill`, `upstreamLine`, the line of `index.FromSpec`.
  - `internal/formats/rubygems/index/index.go`: `InfoLine` (the key `platform:`), `ParseInfoLine`, the writer, `FromSpec`.
  - `internal/formats/rubygems/catalogue.go` (`catalogueLine`, `Package`, `VersionProbe`), `mirror.go` (`MirrorPlan`),
    `build.go` (`listedOfServed`), `specs.go`, `view.go` (`describe`, `platformsOf`, `dependenciesOf`).
  - `internal/packages/view/service.go` (`platformsOf`: each name once) and
    `web/src/app/views/packages/rubygems-facts.ts` (`rubygemsPlatforms`: each name once).
  - No change in `gemver/platform.go`, `gemfile`, `push.go`, `internal/formatdata/rubygems/facts.go`, the queries, the
    migrations, `internal/proxy`, `internal/errs`, or `web/src/app/api/rubygems-api.ts` (the upload dialog's reading of a
    file name is SRF-GEMPATHUI-1's).
- **Tests:** at the cheapest tier; gems of `gemtest`, about 4 KB each, milliseconds per case. The builder measures and writes
  each into `test-cost.md`; estimated: the unit packages gain well under a second, each integration area a second or two, no
  e2e leg anything, and a format added later adds nothing.
  - Unit, `names`: one table. Read: addresses of 8, 12 and 64 digits, one of digits only; spellings of their own (`mswin32`,
    `i386-mingw32`, `jruby`, `x86_64-darwin10.7.0`, `x86_64-netbsd`, `Ruby`); the Windows family with one and two Ruby
    versions; `rack-1.0-i686-linux` moves from "no path" to "read". No path or another reading, as stated: 7 digits, upper
    case with a digit first, 65 digits, `universal-rubinius-1.2`, `java-17`, `universal-.net`. Readings kept: the five names
    of the run above. The existing fuzz of the round trip covers the new parts.
  - Unit, the remote (`remote_test.go`): the crafted cases of the run above as one table, stored against `502`; the rows and
    lines keep the path's part; the held line keeps `platform:` after the upstream dropped it; today's spelling of a file the
    upstream lists under the gem's own is `404` without a fetch; an unread file at an address of other bytes is `502`; the
    line Quader writes itself names the path's part and `platform:`.
  - Unit, `index`: a line with `platform:` reads and writes back byte for byte, also `platform:= x`.
  - Unit, copy, virtual and reading (`copy_test.go`, `virtual_test.go`, `reading_test.go`): a version copied into a local
    keeps its address file's name and `platform:`; a virtual's `info` keeps the key; a delivery rule on a gem holds for its
    file at an address of digits only.
  - Unit, mirror and catalogue: every planned path reads as the planned gem's file, and a line of point 9 is left out; the
    catalogue names each platform once and no address.
  - Unit, view and built specs: lead file, platforms and dependency platforms of a version with a pure gem, two platform
    files and three address files; the built specs files hold no address and keep `mswin32`.
  - Unit, web: `rubygemsPlatforms` names a platform once.
  - Integration: `rubygemsremote`, one address file and one file under its own spelling at the stub, in the existing case of
    a fetched gem (rows, served `info`, the two `404` and `502` that need the real statements); `rubygemsvirtual`, the address
    file through the virtual in an existing case. No new area, no new e2e case.
- **What the builder proves with the real tool:** with a gem client and a Bundler that know content addresses, through a
  remote of the public registry on a build of main with the package: the install of one version that has address files on a
  matching Ruby (`content_addressable_test` has files of 4 KB; else `prometheus-client-mmap` 1.9.0), a Bundler install that
  writes a lock file with the addresses, and the locked install from an empty cache; a fetch by platform for one file
  under its own spelling (`camcapture` is 6 KB; the first name `404`, the gem's own `200`); the same install through a virtual
  over the remote; a mirror pass of one tiny gem with address files, complete without a failed item. Pictures of the gem's
  page, the version's page and the remote's catalogue for that gem from that run, both schemes, wide and narrow, with the
  render check `hash-primary` clean. And once, not a test: the reader over the registry's `versions`, with the numbers of the
  table into the Q- block.
- **Gate:** `rubygemsremote`, `rubygemsvirtual`, `rubygemslocal`, `mirror`, `conventions`; the web's unit tests and the render
  checks for the one function.
- **Docs:**
  - Spec: `formats/rubygems.md` R-GEMS-002 (the layout: the last part of a file name), R-GEMS-003 (what the last part may
    be; a specification's platform stays strict), R-GEMS-004 (what the fill holds a file to), R-GEMS-005 and R-GEMS-006 (the
    key `platform:` of an `info` line; specs files without address files), R-GEMS-015 (the remote), R-GEMS-024 (the view: the
    lead file, an address is no platform), the remote's mirror and catalogue requirements where they say which files are
    planned and listed; Q-GEMS-60's sentence of the measurement; a note at Q-GEMS-61 (in a remote the platform a file is
    served at is the upstream's spelling, and a file at an address stands in no specs file); Q- blocks with the five tables
    and the numbers; H-4974 rewritten to the 64 files and the two hyphen versions; H-4973 widened by its two new cases (a gem
    named `foo-1.0` in a version of eight or more digits; a gem whose name ends in a version and a Windows platform); an H-
    gap for the local (several builds of one platform). The row in `docs/decisions.md`.
  - Developer: `docs/developer/rubygems.md` (the rows of `names`, `hooks_remote.go`, `index`, `view.go`, the table's column),
    `test-cost.md`.
  - Manual: `docs/manual/formats/rubygems.md` and the guide pages `what-remote.md`, `troubleshooting.md` and `lockfiles.md`
    of `internal/formats/rubygems/guide`: a remote serves files named by content address and by a gem's own platform
    spelling; what the `404` of today's spelling means; which files stay refused.
  - Security: `docs/security/remote-repositories.md`, the two rows "a `.gem`: its specification against its path" say what
    the path's last part is held to.
  - Plan: the package's rows; `security-fixes-plan.md` and `security-review/module-18-formats-added-later.md` where they cite
    H-4974; the finds of point 10 as lines of `open.md`.
- **Depends on / collides with:** nothing it must wait for; it starts from main. No file is shared with the landing chain,
  SRF-RPMZCK-1, the tar reader's packages, SRF-PUBVERSION-1, SRF-PUBWALK-1 or SRF-REFETCH-1. SRF-GEMSMEM-1 (queued) changes
  how `build.go` holds the lists of the specs files; whichever lands second carries the one filter over. SRF-GEMPATHUI-1
  changes the upload dialog's reading of a file name in the web and should take this package's rule for the last part.
  SRF-RATIO-1 and SRF-LONGTEXT-1 touch the gem's reader and the properties, not these lines. All of them share the page
  `formats/rubygems.md`.
- **What a user or administrator notices:** a version that the public registry offers with files named by content address
  (`prometheus-client-mmap` 1.9.0, `gitlab-glfm-markdown` 0.1.9, `opendal` 0.2.0, `rubydex`, `kobako`, `pico_phone`) installs
  through a RubyGems remote and through a virtual over it with a client that picks such a file; until now that install ended in
  `404`. A lock file that names content addresses installs. Old platform files such as `hpricot-0.6-mswin32.gem` or
  `pry-0.10.1-i386-mingw32.gem` are fetched; until now a client got `404`. A mirror pass of such a gem no longer fails on these
  files. A gem's and a version's page name each platform once and never a content address; the address stands in the file's
  name. Nothing to set.
- **For the owner:** none. One line for the release notes: gems named by their content address, and gems under an old platform
  spelling, can be fetched through a remote.

### SRF-PUBLOCALVERSION-1: A Dart package published with a version such as 2026.01.05 is listed as 2026.1.5, as pub.dev lists it, and gets its advisories

- **Findings:** none of the report; two finds of the decider of SRF-PUBVERSION-1, by run on main ("a pubspec of `0.0.01`
  published to a local repository is stored and listed as written at `…/0.0.01.tar.gz`; an advisory that lists `0.0.1` does not
  match it, and the advisories' answer names `0.0.01` where a client compares the canonical form"; "`pubver` reads `0x10` and
  `-1` in a pre-release or build part as numbers, after pub_semver 2.2.0, where the release the pinned SDK uses reads only
  digits as a number"). The first is wider than its name: the client reports no advisory at all for such a version, whether the
  record holds a list or a range, and once SRF-PUBVERSION-1 has landed the same archive is refused with `409` against its own
  copy from a remote.
- **Size:** S: 31 lines in and 31 out in five files of `internal/formats/pub` (the decider's prototype), one constant in
  `internal/vuln/match`, three unit tests that state the old rule and three small tables that are new, the pages. No migration,
  no setting, no screen, no change under `web/`, no new error code.
- **What is built:**
  1. **The rule.** A local pub repository records a published version in pub's canonical form: the three numbers and every
     numeric identifier of the pre-release and of the build metadata without leading zeros, everything else as written
     (`pubver.Version.Canonical`, which is pub_semver's `canonicalizedVersion`).

     | The pubspec writes | The repository records |
     |---|---|
     | `0.0.01`, `2026.01.05` | `0.0.1`, `2026.1.5` |
     | `1.0.0-beta.01`, `1.0.0+01` | `1.0.0-beta.1`, `1.0.0+1` |
     | `1.2.3`, `1.0.0-0x10`, `1.0.0--01` | the same text |

     The recorded form is the version wherever Quader names it: the archive's path
     `packages/<name>/versions/<version>.tar.gz`, the upload's `Location` and the finalize's address and sentence, the listing's
     `version` and `archive_url`, the version's document, the property `pub.version`, the platform's version and display
     version, the row's version and sort key, the target of the permission check, `package.published` and the audit event. It
     holds for every way into a local, because each passes `read` of `publish.go`: the upload of `dart pub publish`, the deploy
     by path, the screen's upload and a publish through a virtual's deploy target.
  2. **What stays as published.** The archive, byte for byte, with its SHA-256 and size, and so the `pubspec.yaml` in it; the
     pubspec the row keeps and the listing carries (`"pubspec": {"version": "0.0.01"}` under `"version": "0.0.1"`), which is
     what the public registry's listing holds for the versions it took in this spelling. The client takes each version from
     the listing's pubspec, so it goes on showing and locking the publisher's spelling.
  3. **A request by the written spelling.** A deploy by path at `…/versions/2026.01.05.tar.gz` answers `422 content_refused`
     with the canonical path in the detail and in `canonicalPath`, by the rule that exists (R-PUB-011, Q-PUB-15); the screen's
     upload follows it once, as it does for an archive the browser could not read. The archive, the version's document and
     the finalize asked by the written spelling are `404`, as any version the listing does not name and as in a remote.
  4. **The `409` keeps its two sentences.** `incoming` carries the pubspec's spelling beside the recorded one, for the
     sentence alone. Other bytes whose pubspec spells an equal version otherwise than the repository holds it: "`<name> 0.0.01`
     equals the version `0.0.1` published in `<p>/<r>` in pub's order; publish a new version." Other bytes in the held
     spelling: "… is already published … with other content …". The same bytes again are a repeat (`204`, the same
     `Location`), also over a row that a copy from a remote left in the canonical spelling.
  5. **`Format.Inspect` follows the publish.** One helper gives `read` and `Inspect` the checked identity and the recorded
     form, so the two cannot differ: `Inspect` takes an archive at the path of its canonical version and names that version in
     the inspection. No route reaches it; the kit and the fuzz target do.
  6. **Numbers as pub_semver 2.2.1 reads them.** An identifier of a pre-release or of the build metadata is a number only when
     it is decimal digits alone, within 63 bits; `0x10`, `0X1F`, `-1`, `-01` and a run of digits beyond 63 bits are texts.
     `dartInt` and `hexDigits` of `pubver` go. Leading zeros of digits (`01`, `0.0.01`) are read as before.

     | | pub_semver 2.2.0 (main) | pub_semver 2.2.1 (built) |
     |---|---|---|
     | `1.0.0-0x10` and `1.0.0-16` | one version | two; `0x10`, a text, sorts above every number |
     | `3.0.0--1` against `3.0.0-0` | below | above |
     | canonical form of `1.0.0-0x10`, `1.0.0--01` | `1.0.0-16`, `1.0.0--1` | the same text |
     | `^1.2.3` allows `2.0.0--1` | yes | no |
     | the primary of `1.0.0-17` and `1.0.0-0x10` | `1.0.0-17` | `1.0.0-0x10` |

  7. **Advisories in the canonical form.** `AdvisoryVersion` returns the canonical form, the form a local's stored version
     now has, which the adapter's contract asks for ("as package_versions.version is normalized"); `Pub` gets an adapter
     version constant one above the default (R-VULN-004's rule: the next run imports the ecosystem's records again, 14 today).
     `affectedOf` of `advisories.go` matches and names every served version in its canonical form, because the client
     compares an advisory's versions with the canonical form of the version it resolved; this holds for every class, also for
     a remote whose upstream lists a version as its pubspec writes it.
  8. **Not built here.** A remote keeps recording the version as its listing spells it (the Q- block of SRF-PUBVERSION-1), and a
     copy carries the source's text; what follows for an upstream that lists a version in another form than the canonical one is
     written down as an H- gap (Docs). No lookup by another spelling, no change of the delivery rules' version canon (a find of
     its own, SRF-PUBCANON-1), no change under `web/`, no migration of rows written before (pre-alpha).
- **Decisions** (the development agent's: a Q- block on `formats/pub.md`, applied in R-PUB-003, R-PUB-007 to R-PUB-011,
  R-PUB-020 and R-PUB-021; Q-PUB-6 is corrected, not decided again):

  *Which spelling a local repository records at a publish*

  | Option | For | Against |
  |---|---|---|
  | (a) The canonical form, wherever the version is named; the archive and its pubspec stay as published (**chosen**) | one spelling in a local, in a remote of the public registry and in a virtual over both, so every join by text holds without a change of shared code: the scanning's list match, the repeat after a copy, exposure globs, the search by a version, a virtual's address [read]; the advisories' answer holds the form the client compares with [read in its public source]; refuses nothing: the canonical form of each of the 36 known real versions is the text the public registry lists [run], so each publishes at that address; it is the public registry's own model for the versions it took before February 2023 [read]; one assignment at the place every local write passes | the publisher wrote `2026.01.05`, and Quader's pages, addresses and messages say `2026.1.5` while the client keeps showing `2026.01.05`; a deploy by the written spelling is corrected and a link by it is `404` |
  | (b) The canonical form as key and address, the pubspec's spelling as the platform's display version | the publisher's text on some pages; the mechanism exists (PyPI, NuGet and Helm use it) | the display version is read by the cleanup's preview, the file search and the signature verdicts, not by the version list or an address [read], so one version would carry two names on Quader's own pages; a remote shows the listing's text for the same archive |
  | (c) As written, and every join compares by pub's equality | the publisher's text everywhere; nothing is refused | four places to change and every later join one more: the shared matcher's comparison of a record's list (every format, the matcher's version raised), `admissible`, the advisories' answer, the read routes and a virtual's walk; in a virtual over a local and a remote the version keeps two addresses; the listing differs from the public registry's for the same archive |
  | (d) Refused at a publish with `400` that names the canonical form, as the public registry does since February 2023 | the registry's rule of today; the author corrects the pubspec, so there is one text everywhere | refuses versions that pub reads and installs and that the client's public source holds no check against [read]: a calendar version with a zero-padded month, and each of the 36 known real versions when an old public archive is published into a local, whose bytes cannot change without another SHA-256; a copy from a remote would still bring in what a publish refuses |
  | (e) Left as it is; the gap stays written down | nothing to build | the client stays silent about every advisory of such a version [read in the client's public source]; after SRF-PUBVERSION-1 the same archive is `409` against its own copy [read] |

  *What a request by the written spelling gets*

  | Option | For | Against |
  |---|---|---|
  | (a) A deploy by path is `422 content_refused` with `canonicalPath`; the archive, the version's document and the finalize are `404` (**chosen**) | the rules that exist: one path per archive (Q-PUB-15), which the screen's upload follows once [read: `pub-api.ts`], and a remote's "a version the listing does not name is `404`"; a `PUT` and a `GET` of one address agree; the client builds none of these addresses, it follows `archive_url` and the upload's `Location` [read] | a script that deploys to the path it made of the pubspec is told the right path instead of being served; the browser sends such an archive twice |
  | (b) The read routes canonicalize the version asked, as the public registry's lookup does | a hand-made link by the pubspec's text works | two addresses per version in a local and one in a remote and a virtual; nothing a client asks needs it |
  | (c) A deploy at the path of any equal spelling is taken and stored at the canonical path | one request for a script | a `PUT` that succeeds at an address whose `GET` is `404`; a second rule beside `canonicalPath` |

  *Which identifiers of a pre-release or of the build metadata are numbers*

  | Option | For | Against |
  |---|---|---|
  | (a) Decimal digits alone, as pub_semver 2.2.1 (**chosen**) | the release the SDK this page pins builds with, the newest release, and the one the public registry locks [read]; it orders `1.0.0-0x10` above `1.0.0-17` [read: its source and its tests]; the form a publish records is then the one the client computes | order, key and canonical form change for an identifier that is signed or hexadecimal; none of 64,715 listed versions holds one [run] |
  | (b) Dart's `int.tryParse`, as pub_semver 2.2.0 (today) | nothing to change | a misreading of the pin: 2.2.0 stands in the lock file of pub's own repository, which the SDK does not build with [read]; a local would list a pubspec of `1.0.0-0x10` as `1.0.0-16`, and `latest` and `^1.2.3` would differ from the client's |
  | (c) Semantic Versioning 2.0 to the letter: a numeric identifier with a leading zero is no version | the grammar the change log of 2.2.1 names | pub_semver reads `0.0.1-beta.01` [read], and real versions are written so (5 of the 10 that differ in the sample) |

  *One package or two*

  | Option | For | Against |
  |---|---|---|
  | (a) One, the numbers first (**chosen**) | the canonical form is made by the number rule: the spelling alone would record `1.0.0-16` for a pubspec of `1.0.0-0x10` [the pre-assessment's run]; both change R-PUB-003, Q-PUB-6 and one test file | none |
  | (b) The numbers as a package of their own, then the spelling | each half is smaller | two landings of one requirement and its tests for 30 lines; the second half cannot land first |

  **Chosen:** (a) in each.

  **Why:** Quader already holds that two texts equal under pub's equality are one version (R-PUB-003): the row's key, the
  once-rule and a virtual's merge go by it, and SRF-PUBVERSION-1 records a remote's version as the listing spells it, which
  for the public registry is the canonical form. The local was the one place left with a second spelling, and each fault found
  is that second spelling meeting a comparison of texts: the scanning's list match, the advisories' answer, the repeat of an
  archive copied from a remote. Removing the second spelling costs one assignment where every local write passes; teaching
  each comparison pub's equality costs a change per comparison, one of them in code every format shares. Nothing is refused,
  which decides against the registry's own rule of today: the pub client holds no check of a version's spelling, pub
  installs such a version, and a team with a calendar version (as `countly_flutter` wrote `22.09.0` until the registry's
  check came) would be locked out; features come first (rules.md, hard rule 10). The client does not notice the listing's
  text, because it reads the version from the listing's pubspec; what it does compare as text is an advisory's versions,
  with the canonical form, and that is what the answer now holds. The numbers follow pub_semver 2.2.1 because the page's own
  rule is "the release the pinned SDK uses", and 2.2.0 was read from the wrong file; it is a correction of Q-PUB-6, not a new
  choice. It is the development agent's decision: it refines the agent's own R-PUB-003, Q-PUB-6 and Q-PUB-15 and changes no
  decision of the owner.

  **Checked in the code by the decider** (main `d37cd97c9f` by reading; runs in a scratch copy of the tree of
  SRF-PUBVERSION-1 as built, since deleted):
  - Read: `read` (`internal/formats/pub/publish.go:179`) is the one place a local write passes: `handleUpload`, `RawDeploy`
    (`deploy.go`), and through `writeTarget` a virtual's deploy target. The pubspec's version as text goes from there into
    `archivePath`, the `Location`, the `Target`, the `Inspection`, `properties` (`pub.version`), `InsertVersion` (version and
    display version), the row and `pubver.Key`, `RecordPublished` (`hooks.go`). The pubspec's JSON travels apart
    (`a.Pubspec.JSON`), so setting the version leaves the listing's pubspec as published.
  - Read: `Format.Inspect` (`format.go:119`) uses the same reader and `identity` and compares `archivePath` of the pubspec's
    text with the path. Its only callers are the kit (`formattest/checks.go:707`) and the fuzz target (`fuzz.go:112`); no
    product code calls a format's `Inspect` for pub (Ansible's publish calls its own).
  - Read, every join by the version's text:

    | Join | For a version stored as written |
    |---|---|
    | the scanning, a record's list (`match.Entry.Affects`: `slices.Contains`) | misses `0.0.1` for a stored `0.0.01` |
    | the scanning, a record's range (`CompareVersions`) | holds |
    | the advisories' answer (`affectedOf` appends the served text) | names `0.0.01`; the client compares `0.0.1` |
    | a publish over a copy from a remote (`admissible`: `r.Version == in.version()`) | `409` "equals the version" for the same bytes |
    | exposure globs of a listing (`readable`: `view.Version` on the text), a search by a version | a rule or a search for `0.0.1` does not meet `0.0.01` |
    | the archive, the version's document, the finalize (the stored path, `versionEntry` by text) | the other spelling is `404` |
    | a virtual's merge (`firstPerVersion`, by canonical form) | one version, at the local's address in its spelling |
    | retraction (`retractable`), delete and restore (`archivesOf`), copy and move (`copiedRow`) | hold: canonical form, then the row's text |
    | cleanup lines, dependency ranges, exposure ranges (`VersionLine`, `RangeHolds`, `InRange`) | hold: by value |

  - Read in public sources on 2026-12-24. The `DEPS` of the SDK release this page pins: `pub_rev` `eca8f8ad…` and `tools_rev`
    `d87eaf79…`; at that tools revision `pkgs/pub_semver/pubspec.yaml` says 2.2.1, whose change log reads "only treat pure-digit
    base-10 identifiers as integers, treating hexadecimal and signed identifiers as alphanumeric strings", and whose
    `version.dart` differs from the tag of 2.2.0 by that one test of digits. pub's own `pubspec.lock` at `pub_rev` names 2.2.0,
    the file the page took its number from. 2.2.1 (published 2026-08-28) is the newest release; the tools repository's main is
    `2.2.2-wip` with two fixes of constraints and the same `version.dart`. The public registry (`backend.dart`): an upload whose
    pubspec's version is not its canonical form is refused ("Version is not in canonical form: …, use … instead."), added by a
    commit of 2023-02-09; a lookup canonicalizes the version asked; its lock file names pub_semver 2.2.1. The client at
    `pub_rev`: `hosted.dart` builds each version from the listing's `pubspec`, never reads the member `version`, requires
    `archive_url`, finds a version by equality and filters advisories by `id.version.canonicalizedVersion`; in all of `lib/src`
    that is the only use of a version's canonical form, so no validator of a publish asks for it.
  - By run, the prototype over the in-memory host: pubspecs of `0.0.01`, `0.0.010`, `2026.01.05`, `1.0.0+01` and
    `1.0.0-beta.01` answer `204` with the `Location` of `0.0.1`, `0.0.10`, `2026.1.5`, `1.0.0+1` and `1.0.0-beta.1`, are
    listed so with `archive_url` at that path and the pubspec as written; `1.0.0-0x10`, `1.0.0-16`, `1.0.0--01` and `1.0.0--1`
    are four versions under their own texts, `0x10` the highest pre-release. The same bytes again are `204`; other bytes are
    `409` with "0.0.1 is already published … with other content" for a pubspec of `0.0.1` and "0.0.01 equals the version
    0.0.1 …" for `0.0.01` and for `0.00.1`. A record with a list and one with a range both match, and the answer names `0.0.1`
    for both; over a listing that names `0.0.01` the answer names `0.0.1` too. A deploy at `…/2026.01.05.tar.gz` is `422` with
    `canonicalPath` `…/2026.1.5.tar.gz`, at that path it is stored, again it is no change. `Inspect` agrees with the deploy.
    The same archive over a row copied as `0.0.1` is a repeat. In a virtual the local's `0.0.1` and a remote's are one address.
  - By run, the unit tests of `internal/formats/pub/...` and `internal/vuln/...` with the prototype: three fail, each because
    it states the old rule (`TestR_PUB_021_ARecordsRangeMeetsVersionsInPubsOrder`: `1.0.0-01` kept as written;
    `TestR_PUB_003_VersionsAreReadAsPubSemverReadsThem` and `TestR_PUB_003_VersionsAreInPubsOrder`: the `0x10` and `-1`
    cases). `TestR_PUB_010_AVersionIsPublishedOnce` passes, because the sentence keeps the pubspec's spelling.
  - By run, the pub client against the prototype served over HTTP, in general words: a publish of a package whose pubspec
    says `2026.01.05`, the same publish again, an install and an install from the lock file with an empty cache succeed; the
    client shows and locks the pubspec's spelling and fetches the archive at the canonical address. The builder's proof below
    states it against the built code.
  - By run over the listings kept by the earlier decision (no new request), with a script of the decider that shares no code
    with Quader: of 64,715 versions of 7,263 names, no listed text and no pubspec's version holds an identifier the two number
    rules read differently, every listed text is canonical, 10 pubspecs spell the version otherwise, and the canonical form
    of every one is the listed text. The ten packages known to be affected: 36 of 351 versions, published 2014-10-08 to
    2023-02-10; `countly_flutter` wrote `22.09.0` on 2023-01-12 and `23.2.0` on 2023-02-24.
  - Where the pre-assessment was wrong or is changed. Its trace holds wherever it was checked. Changed: (1) its newest
    affected version is of 2023-02-07; `sweph` 2.10.3+10 is of 2023-02-10, a day after the registry's commit, so the check
    went live later than the commit's date. (2) It counts four tests that fail; with the pubspec's spelling kept for the
    sentence, which it left to the builder, three do. (3) Its option changes the advisories' answer only through the stored
    spelling; a remote whose upstream lists a version as written would still be answered with that text, so `affectedOf`
    names the canonical form itself. (4) It names that a copy from such a remote keeps the text and not what follows: the same
    archive published there is `409`; it is in the H- gap. (5) It did not weigh the platform's display version (option b). (6)
    Its run of the canonical form was made without the number rule (the archive at `…/1.0.0-16.tar.gz`), as it says; the
    decider's run has both.
  - Not checked by the decider: the integration areas and the real database (the statements were read, the in-memory twin
    run); the screen's upload with such an archive (read: `pub-api.ts` follows `canonicalPath` once, "a version written
    another way" in its own comment, and shows the version the server stored; it is not part of the builder's proof);
    options (b) to (e) of the first table as prototypes; the pre-assessment's 11,325 comparisons against the real library
    (its output of Quader's code and its output of the library are equal line for line, as it says; Dart was not run on them
    again); OSV's file of the ecosystem `Pub` (the pre-assessment: 14 records, 770 version texts, none with a leading zero,
    every entry with a list and a range); which SDK releases before the pinned one still read `0x10` as a number; CRAN,
    Composer and RubyGems, which keep a version as written.
- **Where:**
  - `internal/formats/pub/publish.go`: `incoming` (the pubspec's spelling, its comment), `read` (the recorded form),
    `admissible` (the sentence's choice, its comment); a small helper beside `identity` (`routes.go`) that `read` and
    `Inspect` share. `errors.go`: the comment of `versionEqual`.
  - `internal/formats/pub/format.go`: `Inspect` and its comment.
  - `internal/formats/pub/pubver/version.go`: `splitParts`, `dartInt` and `hexDigits` replaced by the digits rule; the package
    comment, `Part`, `Parse`, `Canonical`, `Key`.
  - `internal/formats/pub/vulnerability.go`: `AdvisoryVersion` and its comment; `advisories.go`: `affectedOf`;
    `internal/vuln/match/adapter_version.go`: a constant for `Pub`.
  - Comments that say "as the pubspec writes it" of a local's version: `rows/rows.go`, `listing.go` (`Entry.Version`),
    `view.go`, `archive_route.go`, `internal/archtest/layers.go:325` (the release's number).
  - No change in `fill.go`, `copy.go` (its `incoming` holds the source row's text as both spellings), `delete.go`, `yank.go`,
    `virtual.go`, `remote.go`, `internal/vuln/match/affects.go`, the SQL or `web/`.
- **Tests:** unit only, milliseconds, about fifteen archives of 400 bytes; no CI leg gains a second, and a format added later
  adds nothing.
  - `publish_test.go`, one table over the test host: pubspecs of `0.0.01`, `2026.01.05`, `1.0.0-beta.01` and `1.0.0+01`: the
    `Location`, the listing's `version`, `archive_url` and pubspec, the row, `pub.version`; the same bytes again a repeat, also
    over a row held as `0.0.1` from a copy; other bytes `409` with each of the two sentences; the written spelling's archive,
    document and finalize `404`.
  - `deploy_test.go`: the written spelling's path is `422` with the canonical `canonicalPath`; the canonical path is stored.
  - One `Inspect` case beside it: the canonical path passes, the written one is `422`.
  - `advisories_test.go` and `vulnerability_test.go`: a record with a list and one with a range match and name `0.0.1` for a
    pubspec of `0.0.01`; a served `0.0.01` is answered as `0.0.1`; `AdvisoryVersion("1.0.0-01")` is `1.0.0-1`.
  - `pubver_test.go`: the tables of pub_semver 2.2.1's own tests (`1.0.0-0xA` is not `1.0.0-10` and sorts above it,
    `2.0.0-0` below `2.0.0--1`, the parts of `1.0.0-alpha.1.0xA.-1`), Quader's `0x10` and `-1` cases turned round, `^1.2.3`
    against `2.0.0--1`, a run of digits beyond 63 bits as a text; the head comment's tag.
  - No new integration case and no table: `publocal` publishes through every changed path with canonical versions.
- **What the builder proves with the real tool:** once, not a test: the pub client publishes a package whose pubspec says
  `2026.01.05` into a local with `matchPublicAdvisories: always` and a seeded record of the ecosystem `Pub` with a range
  alone; the same publish again; an install from a second project, and again from the lock file with an empty cache. The
  server's message and the version's page name `2026.1.5`, the lock file `2026.01.05`, and both installs report the advisory.
  The same publish through a virtual whose deploy target is that local. And one deploy by path of the same archive with
  `curl`: `422` with `canonicalPath` at the written spelling's path, stored at the canonical one.
- **Gate:** `publocal`, `pubvirtual`, `vulnsync`, `conventions`.
- **Docs:**
  - Spec `formats/pub.md`: the sources line, the tags line and the client table's row of pub_semver (2.2.1, read at the tools
    revision the SDK's `DEPS` pins, not in pub's lock file); the placeholder `<version>`; R-PUB-003 (digits alone are a number;
    a version is identified by its text, which in a local is the canonical form of its pubspec's and in a remote its
    listing's); R-PUB-007 (`version` beside the pubspec as published; the storage path), R-PUB-008 (another spelling is
    `404`), R-PUB-009 (the `Location` and the finalize's sentence), R-PUB-010 (the two sentences), R-PUB-011 (the path of the
    canonical form), R-PUB-013 (a copy carries the source's text), R-PUB-020 (the answer's versions are canonical), R-PUB-021
    (the adapter); Q-PUB-6 (2.2.1 and why; its heading's anchor changes, so its links and the row of `docs/decisions.md`
    follow); a Q- block with the four tables above and the numbers; a word at the third table of the Q- block of
    SRF-PUBVERSION-1. The H- gap that package wrote for a local goes, with every link to it. A new H- gap: a remote records a
    version as its upstream lists it, so for an upstream that lists another form than the canonical one (none of 64,715 listed
    versions of the public registry) an advisory that names the version in a list alone is not matched by the scanning, and a
    copy into a local keeps that text, where a publish of the same archive is `409`.
  - Spec `vulnerability-scanning.md`: the line of pub's adapter (the canonical form) and, where the page lists them, the
    adapter version of `Pub`. `architecture.md:491` and `docs/projektplan/plans/pub-plan.md:15` name 2.2.0.
  - Developer: `docs/developer/pub.md` (the rows of `publish.go`, `deploy.go` and `vulnerability.go`, the column `version`
    of `pub_versions`), `test-cost.md`.
  - Manual: `docs/manual/formats/pub.md`, at "Publish a version": a version written with a leading zero, such as
    `2026.01.05`, is listed in pub's normal form `2026.1.5`, as pub.dev lists it; the client keeps showing what the pubspec
    says.
  - Plan: the package's rows; the finds beside it are rows of the plan (SRF-PUBYAML-1, SRF-PUBCANON-1, SRF-MATCHCANON-1).
- **Depends on / collides with:** after SRF-PUBVERSION-1 (`bd9461e477`, landed): it wrote the sentence of R-PUB-003, its Q-
  block and the H- gap this package changes or removes, so this one starts from a base that holds it. No line of code is shared:
  that package changes `fill.go`, this one does not. The same pages (`formats/pub.md`, `docs/developer/pub.md`,
  `docs/manual/formats/pub.md`, `test-cost.md`, `docs/decisions.md`) are also changed by SRF-TARLINK-1 (in the landing chain)
  and SRF-PUBWALK-1 (decided), in other sections (R-PUB-004, R-PUB-016). SRF-REALPKG-1, SRF-TARGLOBAL-1 and SRF-TARLOCAL-1
  change the shared tar reader and nothing here. Nothing waits for this package.
- **What a user or administrator notices:** a package published with a version such as `2026.01.05` or `0.0.01` appears in
  the listing, on its page, in its address and in the server's message as `2026.1.5` or `0.0.1`, as pub.dev lists such
  versions; `dart pub` keeps showing and locking the version as the pubspec writes it, installs it as before, and now reports
  an advisory that affects it. Quader's own scanning finds it by a record's list as well as by a range. A deploy by path under
  the written spelling is answered with the right path. A pre-release such as `1.0.0-0x10` is ordered as the client orders
  it. Nothing to set.
- **For the owner:** none. One line for the release notes: a Dart package whose pubspec writes its version with a leading
  zero is listed in its normal form, as pub.dev lists it, and gets its advisories.

### SRF-NPMDOT-1: Real npm packages that Quader's reader refused, the current `@rollup` plugins, `busboy` and `ssh2` among them, can be published and promoted and show their README

- **Findings:** none of the report; reported by the decision of SRF-TARLOCAL-1 as two finds ("Real npm packages are refused for
  a `./` inside a file's name" and "an npm remote runs no archive rules at its fill"). The first holds and is wider than
  reported: admitting `./` alone reads 1 of the 30 real tarballs, because 29 hold the same file a second time under the clean
  spelling, and 7 more, each a current latest version, are refused for the header `git archive` writes first. The second is
  true and is a recorded choice (Q-NPM-91), not an oversight; it stays.
- **Size:** S to M: about 70 lines in npm's own reader and three in the guard of `untrusted` (the decider's prototype on
  `e45e147f60`: 66 lines in, 13 out), unit tests with archives below 2 KiB, the pages. No migration, no setting, no screen. One
  commit.
- **What is built:**
  1. **A `./` inside a name is no folder of its own.** `splitName` takes the first component as written; `.` there stays
     refused. After it a `.` component is dropped, for a folder also as the last one. For a file `.` as the last component
     stays refused, and so do `..` and an empty component everywhere. The target of a hard link is cleaned the same way.
  2. **Every later rule works on the cleaned install path:** the one first component, the letter case of `package.json`,
     `package.json` as a regular file, a second entry of a path, an entry below a file or a link, the targets of links, the
     README, the shrinkwrap, `binding.gyp` and `directories.bin` (`Facts.Files` holds cleaned paths).
  3. **A file the archive holds twice with the same content counts once.** A second regular file at an install path where a
     regular file was seen passes when its size and its SHA-256 equal the first's, whatever the two spellings and whatever
     stands between them. Otherwise `400 npm_bad_publish` with a sentence that names the path and says the copies differ (`the
     tarball holds the file "dist/index.js" twice, and the two copies differ`). A second link, a second folder, a file where a
     folder or a link is, and a link or folder where a file is stay refused as today.
  4. **What a twin counts.** It counts against the entries, the declared bytes and the ratio of the archive. `FileCount` and
     `UnpackedSize` (the `dist.fileCount` and `dist.unpackedSize` Quader sets and a remote's row holds) count every regular
     file entry, so they equal what the public registry announces for the same tarball [run, five versions]. It stands once in
     `Facts.Files`. The size and the sum kept per regular file count against `MaxPathBytes`.
  5. **The pass hashes every regular file** as it reads it: `package.json` and the README are read through the hash, the rest
     of an entry is drained through it. No bound changes; the ratio check of `package.json` stays on the compressed bytes.
  6. **The header `git archive` writes first is passed over.** npm's walker asks the guard (`untrusted.GuardedTar`, built by
     SRF-TARLOCAL-1) for the one PAX global header the shared rule admits (Q-ARCH-1599: the archive's first header, the one
     record `comment`, at most one block), passes it over and counts it against `MaxEntries`. Every other global header keeps
     the guard's refusal with its sentence, as `400 npm_bad_publish`. The guard holds the rule behind its field `globals`,
     which only `TarReader` sets today; the builder adds the exported way for a reader of its own (its shape is the
     builder's). The Debian and the Alpine reader keep refusing every global header.
  7. **What follows without code.** `npm publish`, `PUT /files/` and the screen's upload take these tarballs. The job
     `npm-remote-describe` reads them, so a version a remote caches gets its README and the tarball's facts. The reindex reads
     them. A copy into a local repository carries the README. No change in `describe.go`, `reindex.go`, `copy.go` or `web/`.
  8. **Every rule of `Validate` that refuses a real tarball, with its count in the pre-assessment's 12,790, and what
     becomes of it:**

     | Rule of `Validate` | Refused | Examples | After this package |
     |---|---|---|---|
     | `./` inside a name | 30 (29 with the equal twin) | `@rollup/pluginutils` 5.6.1, `typechain` 8.3.2, `https-proxy-agent` 6.1.0 | read |
     | the same path twice, spelled alike, equal bytes | 1 | `data-uri-to-buffer` 5.0.0 | read |
     | a PAX global header | 7 | `busboy` 1.6.0, `ssh2` 2.0.0, `streamsearch` 1.1.0 | read |
     | zeros after the gzip stream | 22 | `underscore` 1.2.2, `moment` 1.1.0 | read by SRF-REALPKG-1 (decided) |
     | `package.json` is no JSON (a trailing comma) | 3 | `sinon` 0.6.2, `uglify-js` 0.0.1, `optimist` 0.0.1 (2010, 2011) | kept: there is no manifest to read |
     | more than 100:1 | 2 | `mongodb` 0.9.4, `jsdom` 0.0.1 | kept (Q-NPM-54): two versions of 2011 with data packed by accident |
     | a first component `.` beside `package/` | 1 | `log4js` 0.2.3 (2011) | kept: the clients disagree on it |
     | a plain tar, no gzip | 1 | `@types/node-fetch` 0.0.1 | kept: one version of 2016 |
     | no package folder | 1 | a publish test without content | kept |

     With SRF-REALPKG-1, 8 of 12,790 stay refused, none a current version of a package in use. A remote keeps serving them.
  9. **The fill of an npm remote is not changed** (the fourth decision below). One gap is recorded as an H- gap under "What
     this does not cover" of `docs/spec/formats/npm.md`: a remote's version whose tarball the reader refuses is served and
     described from its entry, without a README, and nothing on its page says why.
  10. **Not built here.** No `502` at the fill. No second read of a version a remote described before this change: its row
      exists and is never read again (R-NPM-050), and nothing is added for older data before the first stable release. No mark
      on the version's page: the mark of a tarball the reader refuses is SRL-COPYMARK-1's.
- **Decisions** (the development agent's: one Q- block on `formats/npm.md` with the four tables, which narrows Q-NPM-18 and
  confirms Q-NPM-91, with a note at Q-NPM-18 and at the blocks of SRF-TARGLOBAL-1 and SRF-TARLOCAL-1 on `architecture.md`):

  *A `./` inside an entry's name*

  | Option | For | Against |
  |---|---|---|
  | (a) A `.` component after the first is dropped, for a folder also at the end; the first component stays literal; `..`, an empty component and `.` at a file's end stay refused; every later rule works on the cleaned path (**chosen**) | the npm, pnpm and Yarn clients install the cleaned path [run]; the shared reader of the other formats keys an entry the same way (`path.Clean`); 44 real tarballs of three samples hold the form, none holds a form that stays refused | alone it reads 1 of the 30: the twin rule is needed with it |
  | (b) Clean in full as the unpacker does: also an empty component and `.` at a file's end | "as the client" in one sentence | the clients disagree on `a.js/.` [pre-assessment's run]; no real tarball holds either form (0 of 14,265) |
  | (c) Also a first component `.` (`./package/…`) | the widest | the clients disagree on where such a package lands [run]; this is the case R-NPM-007 gives its reason for |
  | (d) Keep the refusal | no reader changes | refuses the current latest of 19 `@rollup` plugins, of `typechain`, `@typechain/hardhat` and others for a name every client reads one way |

  *A second entry of one install path*

  | Option | For | Against |
  |---|---|---|
  | (a) A second regular file passes when size and SHA-256 equal the first's, whatever the spelling and the place; a differing one, a link and a folder stay refused (**chosen**) | whichever copy an unpacker keeps, it is the file Quader read, so Q-NPM-18's aim holds without trusting any unpacker's order; all 44 real twins are byte-equal [run]; the rule SRF-REALPKG-1 decided for charts; the pass costs about a tenth more [run] | hashes every regular file; 40 bytes more per file |
  | (b) The last copy counts | no hashing; also reads a differing twin | rests on the order of each client, which nothing holds; no real package has a differing twin |
  | (c) Only the pair as packers write it: adjacent, one copy spelled with `./` | the narrowest | refuses `data-uri-to-buffer` 5.0.0 (spelled alike) and `typechain` 8.3.2 (an entry between the two); equal bytes need no such fence |
  | (d) Keep the refusal | no hashing | 43 of the 44 stay refused with another sentence: the find is not fixed |

  *The header `git archive` writes first*

  | Option | For | Against |
  |---|---|---|
  | (a) npm's reader passes over the one global header the shared rule admits, through the guard that holds the rule (**chosen**) | 8 real tarballs, each the current latest of its package, have exactly that form: index 0, the one record `comment` with a commit [run through the guard]; a comment changes nothing an unpacker extracts; one rule in one place, decided and built for roles, PyPI and Terraform; every other form stays refused [run] | narrows for npm what SRF-TARLOCAL-1 decided hours earlier |
  | (b) Keep refusing every global header in npm, as SRF-TARLOCAL-1 built it | nothing to build | `busboy` 1.6.0, `ssh2` 2.0.0, `streamsearch` 1.1.0 and `dicer` 0.3.1 cannot be published or promoted and lose their README at a remote; Q-NPM-18's reason (records that change later entries) does not reach a lone `comment` |
  | (c) Pass over any global header | the least code | two readers of a header with other records may differ on the entries after it: the disagreement Q-NPM-18 names |

  *Archive rules at an npm remote's fill*

  | Option | For | Against |
  |---|---|---|
  | (a) The fill stays as it is: streamed, held to the upstream's integrity, described by the job afterwards; a tarball the reader refuses is served and keeps its entry's facts (**chosen**) | no real package is lost; the client gets the bytes the upstream announces; nothing Quader decides rests on a remote tarball's content before a copy, and the copy is SRL-COPYMARK-1's (decided: the describe job marks such a tarball, the copy is refused) | such a version has no README and nothing says why (the gap of point 9); the rule other formats' remotes have for an entry written through a link is not applied to npm |
  | (b) A streamed `InspectFill` with the publish's reader, `502` for every refusal | one rule for publish and fill, as conda and Hex have | today 68 of 12,790 real tarballs could not be installed through Quader, after this package and SRF-REALPKG-1 still 8, most of which the npm client installs [run]; a real, installable package that Quader refuses is a defect |
  | (c) As pub after SRF-PUBWALK-1: `502` for a rule or a bound, stored and marked when the manifest alone is unread | a middle that exists | of the 8 only three are the manifest's; a plain tar, a ratio and a first component `.` would fail the install |
  | (d) `502` only for an entry a client would write through a link of the archive | SRF-TARLINK-1's promise for npm too | needs a hook on every tarball's fetch; no real tarball holds an entry below a link (0 of 14,265); a find of its own (SRF-NPMFILL-1) |

  **Chosen:** (a), (a), (a) and (a).

  **Why:** Q-NPM-18 names the aim, "the validator must read what the installer installs", and says when it is revisited: when a
  client publishes an archive it refuses. That has happened: 38 of 12,790 real tarballs, 53 of 14,265 with the decider's own
  sample, are refused for three forms that have exactly one reading. R-NPM-007 refuses unclean names because the unpacker
  removes the first component literally; that reason covers `./package/…` and nothing after the first component, where the
  unpacker resolves `./` away. It refuses duplicates because two readers may keep another copy; with equal bytes there is no
  other copy. Q-NPM-18 refuses a global header because its records change later entries; the one record `comment` changes none,
  and the shared rule already says so. What has two readings stays refused: a first component `.`, `..`, a differing twin, a
  global header with any other record or at any other place. Features come first (rules.md, hard rule 10): the refusals hit the
  current latest of packages in wide use and protect nothing in them. At the fill Q-NPM-91 stands: its technical reason is
  weaker since a fill hook can stream, but a `502` there would refuse real packages that clients install and would guard no
  decision of Quader's, and the one place where a remote's tarball becomes a local version is closed by SRL-COPYMARK-1. All four
  are the development agent's own decisions (Q-NPM-18, Q-NPM-91, SRF-TARLOCAL-1); no decision of the owner is changed.

  **Checked in the code by the decider** (main `d37cd97c9f` and the built chain's tip `e45e147f60`; runs on 2026-12-24 in a
  scratch copy of both, nothing written to the checkout):
  - Read, main: `splitName` (`internal/formats/npm/tarball/tarball.go:482`) refuses every empty, `.` and `..` component;
    `place` (`:580`) refuses a second entry of a path whatever it holds; `entry` (`:411`) refuses type `g`. `Validate` is
    called by the publish, the deploy and the upload (`publish.go:272` `validateTarball`, `deploy.go:96`), by the reindex
    (`reindex.go:19`) and by the describe job (`formatdata/npm/describe.go:442` `scan`), and by no fill: npm has no
    `InspectFill` (`docs/security/remote-repositories.md:222`, "no hook; the digest alone"). A refusal in `scan` is permanent
    (`:210`), `describedRow` (`:218`) then writes the row from the document's entry with no README, and `scanned` is a
    parameter of the statement, not a column: nothing records the refusal. No gate reads `hasInstallScript` (only the
    document, the rows and the version view do).
  - Read, `e45e147f60`: the walker reads through `untrusted.NewGuardedTar`; `GuardedTar.global` (`tar_headers.go`) holds the
    rule of Q-ARCH-1599 behind the unexported field `globals`, checks the place by its own count of header blocks, and hands
    an admitted header out; `classify` turns the guard's refusal into `npm_bad_publish`. The shared `TarReader` keys an entry
    by `path.Clean` of its name (`tar.go:299`).
  - Read, what the decisions said: R-NPM-007 step 3 and Q-NPM-18 (quoted under "Why"); Q-NPM-91 (the job, not a hook; "revisit
    if the fill gains a hook outside the transaction that does not hold the stream", which `StreamsFill` of
    `internal/formats/remote.go` now is for six formats); SRL-COPYMARK-1 (`plans/security-fixes/low-language.md`: "npm's
    describe job sets it on the tarball's item when the publish reader refused the tarball").
  - Read, the public source of the npm client's unpacker, fetched once and deleted: the path is split at `/`, its first element
    is removed, a path with `..` is refused, the rest is resolved against the target folder.
  - By run, the pre-assessment's trace: its result files hold 12,790 distinct tarballs, 68 refused, by rule as in the table of
    point 8. All 68 fetched again: `Validate` of main refuses 68, for the same rules. A lenient walk of them: each of the 30
    holds exactly one entry with `./`; 29 hold its equal twin under the clean spelling, `eslint-config-prettier` 7.2.0 none;
    `data-uri-to-buffer` 5.0.0 the twin spelled alike; two twins are not adjacent (`typechain` 8.3.2,
    `@typechain/ethers-v5` 11.1.2); no twin of `package.json`, no differing twin; each of the 7 global headers is the first
    header with the one record `comment`.
  - By run, a sample of the decider's own: the latest version of 1,472 packages outside the pre-assessment's sample (names
    from the public registry's search for 12 keywords, at most 1.5 MB, 83,131 entries). `Validate` of main refuses 12: 11 for
    `./` with an equal twin (six more `@rollup` plugins, `vite-plugin-full-reload` 1.2.0, `turboversion` 3.1.9 and three
    others) and `dicer` 0.3.1 for the global header. No other rule refuses one; none holds a link, `..`, an empty component
    or a differing twin. The three other versions SRF-TARLOCAL-1's pre-assessment had listed (`@clack/prompts` 0.8.1,
    `@lingui/babel-plugin-lingui-macro` 5.0.0-next.0, `openapi-typescript` 6.3.4) hold the equal twin too.
  - By run, a prototype of the six points on `e45e147f60`, with the guard's own rule for the header: it reads 38 of the 68,
    12 of the 12 and the three; 30 stay refused, as point 8 says. 2,160 tarballs main reads (700 of the pre-assessment's,
    1,460 of mine) keep every fact: file count, unpacked size, files, README, name and version. All 53 newly read pass
    `publish.FromTarball`. `FileCount` and `UnpackedSize` equal the public registry's `dist` for five of them
    (`@rollup/pluginutils` 5.6.1: 8 and 75,072; 7 distinct files).
  - By run, the pre-assessment's 22 crafted archives through main, `e45e147f60` and the prototype: main and `e45e147f60`
    refuse all 22. The prototype reads `./` in the middle and deep, `package/./` as a folder, `package/./package.json` alone,
    `package/./binding.gyp`, the equal twin (3 entries, 2 files) and the `comment` header first; it refuses a differing twin
    in both orders, a second `package.json` with other content in both orders, `Package.json` through `./`, an entry below a
    link through `./`, `./package/…`, `..`, an empty component, `.` at a file's end, a global header with `path`, a second
    one and one after an entry.
  - By run, the unit tests of `npm/tarball` with the prototype: three fail, each as expected (the row of `splitName`, the row
    "package.json at ./ in the middle", the fuzz invariant on an equal twin of `package.json`); those of `untrusted` pass.
  - By run, the cost: one tarball of 1,001 files, 108 MB unpacked and 50 MB as sent, takes 0.70 to 0.71 s on `e45e147f60` and
    0.76 to 0.78 s with the prototype, three runs each on a busy host.
  - By run, the npm client from local files, install scripts off: `busboy` 1.6.0, `streamsearch` 1.1.0, `@rollup/pluginutils`
    5.6.1, `data-uri-to-buffer` 5.0.0 and `typechain` 8.3.2 install, and the first and third load; `pluginutils` has 7 files on
    disk for its 8 entries; `./` in the middle is installed at the cleaned path.
  - By request to the public registry: 23 of the versions named here were asked for their package's `latest`; 20 are it,
    all eight with the global header and every `@rollup` one among them (not `data-uri-to-buffer` 5.0.0, `https-proxy-agent`
    6.1.0 and `eslint-config-prettier` 7.2.0).
  - What happens today, per place (read): a publish, a deploy and the upload answer `400 npm_bad_publish` and store nothing;
    a remote streams, verifies and serves the tarball, and its version is described from the entry without README; a copy of
    that version into a local repository works and carries no README; the reindex of a local repository counts such a version
    as `refused` and leaves it as stored; a virtual reads as the member that serves, and a publish through it is refused at
    its target.
  - Where the pre-assessment was wrong or is changed: (1) It proposes an H- gap for the promotion of a refused tarball and
    adding npm to SRL-COPYREAD-1. SRL-COPYMARK-1 already names npm for exactly that, so no gap is written; instead this package
    has to land before SRL-COPYMARK-1, which would otherwise refuse the promotion of every package named here. (2) Its prototype
    stands on main and checks the header's place by a count of inflated bytes; the build stands on `e45e147f60` and uses the
    guard's rule, prototyped so by the decider. (3) No row in `formatdata/npm`'s tests: the job calls `Validate`, and the
    behaviour is tested once in the reader's package. (4) Its "urgent" point is narrower than said: of the 1,279 npm tarballs
    read for SRF-TARLOCAL-1 one holds a global header, `streamsearch` 1.1.0. The built commit refuses nothing main does not
    refuse; this package's pages say so. (5) A fourth option table is added for the fill, with the link case as a find of its
    own. Confirmed by the decider's own runs: its counts, that every real twin is equal, what each step of its prototype reads,
    what npm installs.
  - Not checked by the decider: anything through a running Quader (publish, fill, describe job, reindex, virtual; read in the
    code); the other clients (the pre-assessment's outputs for pnpm and Yarn were read and agree with its table); which packer
    wrote the pairs (the pre-assessment found one that writes them when `main` begins with `./` and `files` names its folder);
    tarballs above 3 MB (the pre-assessment's cap) or 1.5 MB (mine); the public registry's count on more than five versions.
- **Where:**
  - `internal/formats/npm/tarball/tarball.go`: `splitName`, `walker.walk` (the global header), `walker.entry` (the twin before
    `place`, the hash around the reads), a twin check, `place` (the bookkeeping of a file's sum), `readManifest` and
    `readReadme` (read through the hash), the comments of `Result.FileCount` and of the package.
  - `internal/formats/untrusted/tar_headers.go`: the exported way for a caller of `NewGuardedTar` to admit the header; the
    comment of `GuardedTar`.
  - No change in `internal/formatdata/npm`, `internal/formats/npm/copy.go`, the Debian and the Alpine reader, `web/`
    (`web/src/app/api/tar-gz.ts` skips a header without `/` in its name and reads `<first>/package.json`).
- **Tests:** unit only, archives below 2 KiB built in the test, milliseconds each, under 0.1 s for all; they run in `make
  test` and add nothing to an integration or client leg. Another format adds nothing: the rule is npm's own reader's.
  - `splitname_test.go`: `package/./a` and `package/a/./b` give the cleaned path; `package/./` as a folder is the package
    folder; `package/d/.` as a folder is `d`; refused: `package/a/.` as a file, `./package/a`, `package/./../a`,
    `package/.//a`.
  - `tarball_test.go`, read: `./` in the middle (today's row "package.json at ./ in the middle" moves here under its right
    name) and deep; `package/./package.json` alone is the manifest; `package/./binding.gyp` is found as an install script; an
    equal twin adjacent, with an entry between, spelled alike, of `package.json` and of the README (`FileCount`,
    `UnpackedSize` and `Facts.Files` checked); a hard link whose target is spelled with `./`; the `comment` header first, which
    counts as an entry.
  - `tarball_test.go`, refused, each with its sentence: a differing twin through `./` in both orders and one of another size;
    `package/./package.json` with other content in both orders; `Package.json` through `./`; an entry below a link through
    `./`; a link where a file is; a folder twice and the package folder twice through `./`; a global header with `path`, with
    `comment` and `path`, without a record, a second one, one after an entry (today's row "a global PAX header" stays: it
    stands after `package.json`). Two copies that together pass `MaxUnpackedBytes` are `413`.
  - `FuzzTarball`: the invariant `len(Facts.Files) == FileCount` becomes `<=`; seeds for the twin and for `./`.
  - Two fixtures the real tools made, below 1 KiB each: an archive `git archive --prefix=package/` wrote, and a tarball a
    packer wrote with the pair (see the next point); both are read.
  - No new integration case: `TestR_NPM_007_ArchiveRules` holds none of the changed forms and keeps every answer [read].
- **What the builder proves with the real tool:** on a development instance. (1) `npm publish <file>` of the public tarballs
  of `@rollup/pluginutils` 5.6.1 and `busboy` 1.6.0 into a local repository: `201`; `npm install` of both from it; the
  version's page shows the README, and `npm view` shows `dist.fileCount` 8 for `pluginutils`. (2) `npm install
  @rollup/pluginutils@5.6.1 busboy@1.6.0` through a remote of the public registry: the versions' pages show the README (today
  they show none); then both promoted into a local repository and installed from it. (3) A package packed and published
  with a packer that writes the pair (`main` is `./dist/index.js`, `files` holds `dist`): `201`; its tarball, cut down, is
  the second fixture. (4) A tarball with a differing twin through `npm publish`: `400`, the sentence in npm's own output.
  (5) Once, not a test: the new reader over 1,000 or more real tarballs with the large ones the samples left out (above
  3 MB) among them; expected is none refused for a name, a twin or a global header.
  The counts go into the decision block; a real tarball with a differing twin or with a global header of another form is
  reported before the landing, not landed.
- **Gate:** `npm`, `conventions`
- **Docs:**
  - Spec: `formats/npm.md` R-NPM-007 step 3 (the bullet on the install path: what is cleaned and why the first component is
    not; duplicates: an equal file counts once; the bullet of further rules: the one global header; `dist.fileCount`) and its
    two acceptance criteria that name `./package/…` and "a PAX global header"; a Q- block with the four tables and the
    measured numbers, a note at Q-NPM-18 and at Q-NPM-91; the H- gap of point 9. `architecture.md`: the tables "for which
    formats" of Q-ARCH-1599 and "which readers" of Q-ARCH-1600 (npm's reader admits the one header; the Debian and the Alpine
    reader none). The rows in `decisions.md`.
  - Security: `docs/security/npm.md` row 6 (clean names after the first component, no differing duplicate, the one header).
  - Developer: `docs/developer/npm.md` (the row of `tarball.go`, the reader stack with the hash, "Security notes": which
    duplicates and which global header), `formats.md` (the guard's exported way), `test-cost.md` (the new rows and the
    measured cost of the hash).
  - Manual: nothing lists these refusals; `reference/error-codes.md` keeps the text of `npm_bad_publish`.
  - The pages state Quader's rule and what real packages hold. They name no client's or packer's version with a result.
- **Depends on / collides with:** `main` is `d37cd97c9f`. Built on `e45e147f60` (SRF-TARLOCAL-1's second commit, above
  `5831852091` of SRF-TARGLOBAL-1 and `f0f3462ce7`): it needs `GuardedTar` and changes the same `Validate`, `walker` and
  `tar_headers.go`, the same bullets of R-NPM-007 and the same two blocks of `architecture.md`. It lands after that chain or as
  its next commit, never beside it. SRF-REALPKG-1 (decided, not built) changes `Validate` after `drainZeros`, another hunk, and
  puts its twin rule into the shared `TarReader`, not into npm's walker: either order, the second resolves R-NPM-007's bullet.
  Before SRL-COPYMARK-1, which marks a tarball the reader refuses and refuses its promotion: landed first, it would refuse the
  promotion of every package named here. No file shared with the chain of `landing-sr`, SRF-RPMZCK-1, SRF-PUBVERSION-1,
  SRF-PUBWALK-1 or SRF-REFETCH-1. One find is left for a reading of its own, SRF-NPMFILL-1: whether an npm remote holds an
  upstream's tarball to the rule on an archive's own links (Q-ARCH-1597). No real tarball of 14,265 breaks it.
- **What a user or administrator notices:** `npm publish`, the upload and the promotion of a package whose archive names a
  file with `./` inside, holds the same file twice with the same content, or starts with the header of `git archive` work;
  today they answer `400 npm_bad_publish`. That is the current latest of 19 `@rollup` plugins, of `busboy`, `ssh2`,
  `streamsearch`, `dicer`, `typechain` and others. Through a remote these versions were installable before; from now on a
  newly cached one shows its README. A tarball that holds one file twice with different content is refused with a sentence
  that names the file. Nothing to set.
- **For the owner:** none to decide. One line for the release notes: npm packages that pack a file under two spellings of
  its name, or that were published from a `git archive`, can be published and promoted and show their README. Two things to
  know: a version a remote cached and described before this release keeps its page without README until its tarball is
  stored anew (nothing is migrated before the first stable release); and an npm remote still serves a tarball its reader
  refuses, 8 of 12,790 in the sample, all old versions, as decided in Q-NPM-91.

### SRF-REALPKG-1: Old pub and npm packages that end in zero padding, and charts with the same file packed twice, are read

- **Findings:** none of the report; reported by the builder of SRF-ARCHIVE-1 ("pub: html_unescape 2.0.0 and english_words 4.0.0
  carry data after the gzip stream. Helm: elastic-agent 9.6.0 holds one file name twice, so its upload is refused.").
- **Size:** M: two rules of the shared tar reader, the same first rule in npm's own reader, one option set in the chart reader,
  the sentences of two refusals, the pages that state the old rules. Built as two commits, the padding first.
- **What is built:**
  1. **Zero padding after the gzip stream is read as padding.** `finish` of the shared tar reader reads what follows the gzip
     stream to the end of the file and refuses the first byte that is not zero; zeros alone pass. Everything else stays refused:
     any other byte, a second gzip member (also an empty one), zeros followed by a member. The rule holds for a gzip-compressed
     tar only; a plain tar and one compressed with Zstandard, bzip2 or xz keep "nothing after the stream". The zeros are stored
     bytes, not inflated ones: they count against the size bound of the upload or the fill and against nothing else, and there
     is no bound of their own. The loop reads below the counting reader, so it checks the context itself. A digest or a size a
     format takes of the archive still covers the whole file (pub's SHA-256 and size, npm's SHA-1 and SHA-512).
  2. **The same rule in npm's own reader** (`Validate`, after `drainZeros`): one rule for every gzip-compressed tar Quader
     reads.
  3. **A file a chart archive holds twice with the same content counts once.** A new option of the tar reader, set by the chart
     reader on both of its walks: a second entry whose cleaned name was seen before is admitted when both entries are regular
     files, spell the name alike, and have the same size and the same SHA-256. It is consumed inside `Next` and never handed
     out. Refused as before: a second entry with other content, with another spelling of the name, or one that is a link or a
     directory; every other rule of the reader holds for the twin as for any entry, and it counts against the entries and the
     declared bytes. Without the option nothing changes: pub, and every other format, keeps refusing a name used twice.
  4. **What the hashing may not change.** The reader hashes what `Read`, `ReadEntry` and `Stream` hand out and drains the rest
     of an entry at the next `Next`. The drained bytes are held to the inflated cap alone, as skipped content is today: not to
     the ratio of an entry, and not to the bytes read into memory. A chart that reads today reads afterwards.
  5. **The two sentences.** The refusal of bytes after the stream says that only zero padding may follow it. The refusal of a
     differing twin names the file and says that its two copies differ; for a file below `charts/` the Helm upload adds what
     helps: a dependency lies in `charts/` both unpacked and as an archive, remove one and run `helm package` again.
  6. **Every caller is read once.** The builder reads each caller of `untrusted.NewTarGz` (21 files on `main`, the ClamAV
     database and the Ansible signature among them) and writes into the decision block, one sentence each, why zeros after the
     stream change nothing of what that caller's client reads.
- **Decisions** (the development agent's: a Q- block on `architecture.md` for the padding, which narrows Q-NPM-18's "no trailing
  bytes", and a Q- block on `formats/helm.md` for the twin):

  *What follows the gzip stream*

  | Option | For | Against |
  |---|---|---|
  | (a) Zeros to the end of the file pass, in every gzip-compressed tar; anything else is refused (**chosen**) | reads the 24 % of the sampled versions of pub's 300 most used packages that carry it [pre-assessment; a spot check of 18 archives agrees]; one reading: `dart pub get`, npm, bsdtar, Python and Go's gzip all yield the same files [run]; no amplification, the size bound holds them | a reader that reads the gzip stream to its very end may stop with an error (Go's gzip with several members, `gzip -t` exits 2): it fails, it does not read other files |
  | (b) Also an empty second gzip member | tolerant of one more writer | none found in 450 whole archives; a member is what `tar -i` and readers of several members go on to read |
  | (c) Ignore everything after the first stream, as the clients do | nothing a client installs is refused | a second member's files are seen by one reader and not by another, which is what R-ARCH-028 refuses |
  | (d) Keep the refusal and say it better | no reader changes | refuses widely used versions (`provider` 4.3.3, `path` 1.6.4, `dio` 3.0.10, `bloc` 6.1.0) for bytes no reader reads as anything; a published version cannot be repacked |
  | (e) A fixed bound on the padding (one record, 10 KiB) | a number to state | a number of its own, which Q-ARCH-1395 declined for the zeros inside the stream; a writer with a larger record is refused though the bytes cost nothing |

  *A name used twice in a chart archive*

  | Option | For | Against |
  |---|---|---|
  | (a) A regular file repeated with the same spelling and the same bytes counts once, on both walks of the chart reader; pub and the others keep the refusal (**chosen**) | whichever copy a reader takes, it reads the same bytes, so R-ARCH-028's reason holds; `helm package` writes such archives and Helm installs them [run]; all real twins seen were equal | the walk hashes every file it passes, about 1.5 ms a chart [pre-assessment's measurement]; 32 bytes kept per file, at most 10,000 |
  | (b) The same, on the strict walk only | the page's walk unchanged | two rules for one archive type; the rule of point 4 is needed for the strict walk anyway, and with it nothing separates the walks |
  | (c) Let twins pass below `charts/` whatever their bytes | also admits what `helm package` writes from an old unpacked dependency beside a new archive | Helm itself has no single winner there: it renders the last copy and prints the first README [run]; a scanner and the install may see different files |
  | (d) The last of two names wins, as tar | little code | same as (c), for the chart's own `Chart.yaml` too |
  | (e) Keep the refusal | no reader changes | `rook-ceph`, `openebs` and `elastic-agent` cannot be uploaded, and once the remote's fill uses the upload's reader not promoted either, although Helm reads them one way |

  **Chosen:** (a) and (a).

  **Why:** both rules exist so that Quader and a client read one archive (R-ARCH-028; Q-NPM-18 for npm). Zeros after the stream
  and a byte-equal twin have exactly one reading; what has two (other bytes, a second member, a twin with other content) stays
  refused, so the bound still protects what it protected. The refusals hit real, widely used packages and protect against
  nothing in them. Q-PUB-41 already holds that a version the upstream serves and every client installs is usable through Quader;
  Q-NPM-18 says it is revisited when a client's archive is refused. pub keeps its refusal of a name twice because `dart pub`
  refuses it too (R-PUB-004). The padding rule goes to every gzip-compressed tar, since a decision at one format holds for every
  format (the owner, 2026-11-19); it does not go to the other compressions, for which no real package was found.

  **Checked in the code by the decider** (main 798e441779, and a scratch copy of 2987f2888a):
  - `finish` (`internal/formats/untrusted/tar.go:438`) takes zeros inside the stream (Q-ARCH-1395) and then refuses any byte
    after it (`:456`); `admit` (`:285`) refuses a second entry of a cleaned name whatever its content. npm's reader has its own
    copy (`internal/formats/npm/tarball/tarball.go:309`). No decision block speaks of zeros after the stream: R-ARCH-028 and
    Q-ARCH-1395 are about the zeros after the tar's end, Q-NPM-18 about "a second gzip member or trailing bytes".
  - pub: an upload answers `422 pub_invalid_archive` (`archive.go` `refusal`); a remote stores the archive with its listing's
    row and `pub.unread` (`fill.go:86`, Q-PUB-44). Helm: `readChart` (`upload.go:254`) answers `invalid_chart` naming the entry;
    the walk without `Chart.yaml` stops at README and values, so the pages of these charts read today.
  - By run, the real packages: `html_unescape` 2.0.0 (30,720 bytes, 7,445 zeros after the stream) and `english_words` 4.0.0
    (2,365,440 bytes, 85 zeros) are refused by Quader's reader and installed by `dart pub get` of Dart 3.14.4 from pub.dev.
    `underscore` 1.2.2 (8,355 zeros) is refused by npm's reader and installed by npm 11.21.3. `elastic-agent` 9.6.0 holds 24
    names twice and `rook-ceph` 1.21.5 nine, every pair byte-equal and spelled alike, all below `charts/<dependency>/`; both are
    refused by the strict walk, and Helm 4.3.3 shows, lints and renders `elastic-agent`.
  - By run, crafted: Dart refuses a path twice with equal bytes ("Tar file contained duplicate path"). Helm with differing twins
    takes the last for `show chart` and for rendering, the first for `show readme`, and prints both for `show values`. With the
    padding rule in the scratch copy both pub packages read, and other bytes, an empty member, a second member and zeros
    followed by a member are refused.
  - Where the pre-assessment was wrong or is changed: `helm show values` prints both copies, not the first; SRF-CONANLINK-1 is
    on `main` already (d20107b6bc) and is no collision; the option is set on both walks, not the strict one alone; the twin must
    be spelled as the first, since it never reaches the chart reader's own check of names; H-4327 needs no change.
  - Not checked by the decider: the counts of the samples (1,000 and 300 pub names, 291 charts, the other registries); GNU tar;
    `openebs`; that `helm package` writes differing twins; the prototype of the twin rule and its cost.
- **Where:** `internal/formats/untrusted/tar.go` (`finish`; a new `TarOption`, `Next`, `admit`, `Read`, `Stream`, the comment of
  `TarReader`); `internal/formats/npm/tarball/tarball.go` (`Validate`); `internal/formats/chartarchive/chartarchive.go` (`Read`:
  the option on both walks; the sentence of a differing twin); `internal/formats/helm/upload.go` (`readChart`, the hint) and the
  catalogue text of `invalid_chart`. No change in `internal/formats/pub`. RubyGems' `gunzip` of a gem's members has a rule of
  its own and is left alone: no real gem was measured.
- **Tests:** unit only, archives of a few hundred bytes, milliseconds each; about a second for all packages together.
  - `untrusted`: zeros after the stream are read; another byte, an empty member, a second member and zeros followed by a member
    are refused; a plain tar and a Zstandard one with a byte after the stream stay refused. With the option an equal twin is
    handed out once and counted twice; a differing twin, one of another size, one spelled otherwise, a link twin and a directory
    twin are refused; without the option an equal twin is refused; a file passed over that compresses past the ratio still
    passes.
  - `pub/archive`: one row, a padded archive is read and its SHA-256 and size are those of the whole file. The rows "data after
    the archive" and "a path twice" stay.
  - `npm/tarball`: one row beside "bytes after the gzip stream are refused".
  - `chartarchive`: an equal twin is read on both walks; a differing twin is refused with the file's name; the case "a README
    after a large file" of `TestR_OCI_042_TheStoredDocumentSaysWhatTheArchiveDecided` stays as it is.
  - `helm`: one row, the upload's sentence for a differing twin below `charts/` carries the hint.
  - No new integration case and no client leg. A format added later adds nothing: the padding rule is the shared reader's, and a
    format sets the twin option only if its own client reads such an archive.
- **What the builder proves with the real tool:** (1) `dart pub get` from a local Quader repository for an uploaded padded
  archive and through a pub remote for `html_unescape` 2.0.0: installed, the version's page shows README, CHANGELOG and license,
  no `pub.unread`. (2) `helm push` or the upload of `elastic-agent` 9.6.0 and `rook-ceph` 1.21.5, then `helm pull` and `helm
  template` from Quader. (3) `helm package` of a chart with a dependency both unpacked and packed in `charts/`, two versions:
  the upload is refused with the sentence, and the sentence is true of that archive. (4) Once, not a test: the new readers over
  a few hundred archives of pub's most used names and the 300 most starred charts, expected none refused for these two reasons;
  the numbers go into the decision blocks.
- **Gate:** `publocal`, `pubremote`, `helmlocal`, `helmremote`, `ocilocal`, `npm`, `conventions`. The other formats that read
  through the shared reader are covered by their unit tests in `make test`; their behaviour changes only for an archive that
  ends in zeros.
- **Docs:**
  - Spec: `architecture.md` R-ARCH-028 (the sentence on `NewTarGz`: zeros after the gzip stream; the sentence on duplicate
    names: the chart archive's rule is its format page's) and a Q- block; `formats/npm.md` R-NPM-007 ("one gzip member, with no
    byte after it") and a note at Q-NPM-18; `formats/pub.md` R-PUB-004 (padding is read; a path twice stays refused, as the
    client); `formats/helm.md` R-HELM-005 and a Q- block; `formats/oci.md` R-OCI-042 (the same reader). No new H- gap; H-4327
    stays as it is.
  - Security: `docs/security/npm.md` row 6.
  - Developer: `formats.md` (the rows "Names" and "After the archive" of the readers' table), `npm.md` (the reader stack), the
    Helm page's reader section, `test-cost.md` (the new rows).
  - Manual: `formats/helm-charts.md` (one sentence: a chart with a dependency packed twice is stored when the copies are equal,
    and what to do when they differ); `reference/error-codes.md` through the catalogue (`invalid_chart`, `npm_bad_publish`,
    `pub_invalid_archive`: only zero padding after the archive).
- **Depends on / collides with:** after 2987f2888a (SRF-ARCHIVE-1, built, not on `main`), which changes `admit` and
  `chartarchive.go`: this package is built on top of it. No hunk shared with 7db69e12ed (SRF-CONDA-2), 499da55675
  (SRF-RPMBASE-1) or the branch `landing-sr`, which do not touch the tar reader. Before SRL-HELMFILL-1 (the upload's reader on
  every remote fill) and SRL-COPYREAD-1 (no promotion of a `pub.unread` archive): those two would turn today's missing README on
  a remote into a refused promotion of these packages.
- **What a user or administrator notices:** older versions of pub packages from a remote show their README, changelog, license
  and SDK and can be uploaded; `rook-ceph`, `openebs`, `elastic-agent` and charts packed like them can be uploaded to a Helm
  repository. A chart whose two copies of a file differ is refused with the file's name and what to do. Old npm tarballs that
  end in zeros are read. Nothing to set.
- **For the owner:** none. One line for the release notes: packages that were refused for padding or for a file packed twice are
  now stored.

### SRF-RPMZCKSAME-1: An RPM remote refuses a package list whose zchunk form is not the list Quader reads

- **Findings:** none of the report; reported by the builder of SRF-RPMZCK-1 (`f84a9ca03b`) as the gap H-5002 of
  `docs/spec/formats/rpm.md`: the parse reads `primary`, newer clients of the format read the zchunk form, and nothing compares
  the two; a package the second alone names is stored without a digest to hold it to and is missing from the remote's lists and
  the shadowing check. The find holds, and it is milder than it reads: such a package still passes the delivery rules and the
  vulnerability gate, which go by the package and version of its path [the pre-assessment's reading; the decider read
  `Classify`]; what is lost is its row (the list before it is cached, the digest of its fill, the answer of the shadowing
  check). Clients of a virtual repository are not affected.
- **Size:** S: about 90 lines in four files of `internal/formats/rpm` (the decider's prototype: 94 in, 11 out), unit tests over
  the committed fixtures of 1 to 2 KB, the pages. No migration, no setting, no screen, no new error code; nothing in
  `internal/formatdata/rpm`, in the parse job or in the engine.
- **What is built:**
  1. **The rule.** Where a root's `repomd.xml` names `primary` and `primary_zck`, the two are one list. The decompressed text of
     each is held to one checksum that `repomd.xml` states for the list's text: the `open-checksum` of `primary`, or that of
     `primary_zck` where `primary` states none of SHA-1 or SHA-2 in hex. What the entry of `primary_zck` states beside a usable
     one of `primary` is not looked at: both texts are hashed against the same value, so they are the same text.
  2. **Where.** At the fill of each form, in the pass the scan for addresses already makes over the decompressed stream
     (`CheckAddresses`): one hash beside the scan, no second read. A file whose name carries its digest (`InspectFill`) and one
     whose name does not (`PrepareFill`). So it holds for a client's request, the parse's read, a virtual repository's merge, a
     mirror pass and a remote that passes through.
  3. **The answer.** A form whose text is another one is `502 upstream_error`, is not stored, and its sentence says why: "The
     upstream's `<file>` is not one Quader reads: its text is not the list its repomd.xml names; the two forms of primary have
     to be one text. It is not stored." The first client of a file whose name carries its digest receives it cut, every later
     request the `502`, as for the other refusals of the scan (Q-RPM-213). The other form, `repomd.xml` and the root's snapshot
     stay served. Nothing is refused when the snapshot is taken, and the connection test is unchanged.
  4. **No checksum to hold them to.** Where `repomd.xml` names both forms and states no usable `open-checksum` for either,
     `primary_zck` is `502` with a sentence of its own ("its repomd.xml names primary beside it and no open-checksum for either,
     so nothing says that the two are one list") and `primary` passes as today. No real root is like that.
  5. **What is not held.** A root that names one form of `primary`, whatever its `open-checksum` says; `filelists`, `other` and
     their zchunk forms; `group`, `updateinfo`, `modules` and their forms; `primary_db`.
  6. **The parse stays as it is.** `readPrimary` keeps its order (the plain form, the zchunk form only where the upstream does
     not have the plain one) and the test case "the other one refused". It reads through the remote, so a form it fetches is
     held by this rule.
  7. **The gap is rewritten.** H-5002 is cut down to what remains (see the third decision and Docs).
  8. **What it costs.** One hash over the text of each form of `primary` of a root with two forms, once per fill: 0.08 to 0.09
     s of one core for Fedora 43's 191 MB with SHA-256, 0.14 to 0.15 s with SHA-512 [run]. No download, no memory beyond the
     hash's state.
- **Decisions** (the development agent's: a Q- block on `formats/rpm.md`, applied in R-RPM-016 and noted at Q-RPM-214):

  *What makes the two forms one list, and what a root that breaks it is answered*

  | Option | For | Against |
  |---|---|---|
  | (a) Each form's text is held at its fill to one checksum `repomd.xml` states for the list; the file that is another text is `502`; nothing is refused at the snapshot (**chosen**) | two texts that hash to one value are one text, whatever else the upstream writes; one answer for every way to break it, at the file that is wrong; the other form, the rows and the clients of the plain form keep working; refuses none of the 185 real files the pre-assessment read nor of the 10 the decider read [run]; no rule in `ReadRepoMD`, which also reads a local's and a virtual member's `repomd.xml` | a root that contradicts itself is seen only when a client asks for the form; the connection test does not show it |
  | (b) The pre-assessment's: `repomd.xml` is refused unless both forms state an `open-checksum` of one type and value, and each form is held to its own | the contradiction is known before a file is fetched; the connection test shows it | equality of two numbers the upstream writes adds nothing once both texts are held to one of them; it refuses the whole root, for every client and with `502` where none is stored, for a root that says the same text in two types or leaves the value out for the zchunk form; a rule of a remote in `ReadRepoMD`, which three other readers share |
  | (c) The two `open-checksum` fields are compared, the texts are not | no hash | the upstream writes both fields; it stops only an upstream that says of itself that its forms differ |
  | (d) The rows are the union of both forms | nothing is refused | the parse downloads the zchunk form at every change, 8 to 36 MB for Fedora's trees; two checksums for one path; it acts after the client; a root that says two things is served as sound |
  | (e) The remote serves a `repomd.xml` without the zchunk entries | one form, nothing to compare | a remote passes `repomd.xml` byte for byte and signs nothing (R-RPM-015, Q-RPM-18), so a signed root cannot be rewritten; Fedora's clients lose the partial download, the reason Q-RPM-214 gave against a `404` for these files |
  | (f) Quader hashes both texts itself and compares them | needs no word of the upstream | needs both forms fetched, or a stored hash per file and with it a migration |
  | (g) Keep the gap | nothing to build | Quader lists and vouches for another list than a client reads, and nothing says so |

  *Which lists*

  | Option | For | Against |
  |---|---|---|
  | (a) `primary` alone, and only where a root names both forms (**chosen**) | a remote takes its rows, its digests and its answers from `primary` alone; with one form, Quader and the client read the same file already | `filelists` and `other` may differ between their forms; nothing Quader decides rests on them |
  | (b) `filelists` and `other` too | one sentence without an exception | protects nothing Quader decides: a remote reads neither; 0.46 s more of one core per `filelists` of Fedora [pre-assessment]; one more way to refuse a repository that works |
  | (c) Every file whose entry states an `open-checksum` | the most general rule | refuses a file of Fedora, a preset: the `open-checksum` of its `group_zck` is the checksum of the compressed `group` file, not of a text [run, 9 of 9 roots] |

  *A form the remote stored while no snapshot held it*

  | Option | For | Against |
  |---|---|---|
  | (a) Not held; H-5002 is rewritten to exactly that (**chosen**) | the rule holds for every root in its normal course and costs four files of one package; what is left needs an upstream that means harm and either a reader of the remote who asks for a file before a `repomd.xml` names it, or a download it delays past a change of the snapshot; what such an upstream gains is a package outside the lists, which it could have listed, and which passes the delivery rules and the vulnerability gate by its path all the same | the rule can be got round by who sets out to; said in the gap, with how |
  | (b) The parse also reads every stored form of a changed snapshot, hashes it and removes one that differs; it hashes the form it parses and goes on to the other form after any error (the pre-assessment's option B and the parts 3 and 4 of its option A) | as a package's digest is held: at the fill, and again by the parse (H-4120) | about 60 lines more in the job, a read of up to 36 MB from the object store per change, an integration case and a stub that serves a zchunk form; the first client after each change is still served the stored form, and the delayed download is not touched at all [derived]; the three parts are worth something only together: with the parse's hash alone, the other form is the one that is stored beforehand |
  | (c) The check is bound to the snapshot as it was when the request began, as the announced digests are | closes the delayed download | a change of the contract between the engine and every format (what `BeforeArtifact` announces, what `InspectFill` is handed) for a check whose loss is a row, not a gate |

  **Chosen:** (a), (a) and (a).

  **Why:** the rows of a remote say "this is the list a client of this root reads", and Quader answers from them: the list of
  packages, the digest of a fill, "parsed, not there" to the shadowing check. With two forms that statement rested on nothing.
  Holding both texts to one stated checksum makes it true where the forms are fetched, for the price of one hash in a pass that
  runs anyway, and it refuses no real repository: every pair found is one text, and createrepo_c computes each form's
  `open-checksum` from that form's own content [read], so an honest root cannot fail it. The pre-assessment's rule at the
  snapshot is left out because it adds refusals and no protection: who writes both fields writes them equal, and the only roots
  it would stop that (a) does not are roots whose two forms are the same text. Features come first (rules.md, hard rule 10): a
  root is not taken away from every client for a field no client needs; Quader's own `repomd.xml` has no `open-checksum` at all
  and every client installs from it (Q-RPM-6). The parse is left alone for the same reason the stored forms are: a hash in the
  parse closes the plain form's half of "stored while not held" and leaves the zchunk form's half, so it is worth its lines only
  with the whole of option (b), and option (b) is not proportionate to what is lost. No installation is in use and no gap
  counts as live (the owner, 2026-11-12); the gap is stated with how it is reached and what would end it. It is the development
  agent's decision: it applies Q-RPM-212's reasoning (what a client reads is what Quader examined) inside R-RPM-016 and changes
  no decision of the owner.

  **Checked in the code by the decider** (the worktree of `f84a9ca03b` by reading; a copy of its tree in the decider's scratch
  folder for the runs; main is `d37cd97c9f`, which has no zchunk reader yet):
  - Read, the snapshot: `takeSnapshot` -> `checkPair` -> `readRepoMD` (`internal/formats/rpm/remote_snapshot.go`, `remote.go`)
    -> `repodata.ReadRepoMD` (`repodata/upstream.go`). `checksum` is validated (`validChecksum`: SHA-1 or SHA-2 in hex);
    `open-checksum` is copied, lower-cased and trimmed, and nothing in the tree reads it afterwards. `ReadRepoMD` has four
    callers: the remote, the parse, a virtual repository's members (`virtual_build.go:307`) and a local's exposed metadata
    (`exposed.go:306`).
  - Read, the fill: a name with its digest goes `InspectFill` -> `checkAddresses` -> `repodata.CheckAddresses`
    (`remote_addresses.go`, `repodata/addresses.go`); a name without goes `PrepareFill`, which first holds the compressed bytes
    to `entries[0]` and then runs the same scan. `snapshotEntries` loads the root's stored snapshot when the hook runs. For an
    XML file the scan returns nil only at the end of the stream (`run`), so a `TeeReader` below it sees every decompressed byte;
    a list `repomd.xml` names must be XML (`listed`), so a form of `primary` is always read to its end.
  - Read, the engine: `Engine.Artifact` (`internal/proxy/artifact.go`) serves a stored item without the hook; on a miss the hook
    runs after the body was read and the announced digests were verified (`artifact.go:515`). So the snapshot the hook reads is
    the one stored when the download has ended, and a file that snapshot does not name passes with the scan for addresses alone.
  - Read, the parse and the rows: `readPrimary` (`internal/formatdata/rpm/remote_parse.go`) walks `md.Lists(Primary)`, the plain
    form first, and goes on only where the upstream does not have it. It reads through the remote (`ReadRootFile`), so through
    the same hook. A root whose rows are not of its snapshot is "not parsed" for the shadowing check (`RpmRemoteRootsParsed`
    compares `parsed_sha256` with `repomd_sha256`), so a parse that fails leaves an answer of "not known", not a false one.
    `BeforeArtifact` takes a package's digest from the rows by its path; the package and version of a request come from
    `Classify` of its path (that the delivery rules and the vulnerability gate go by them is the pre-assessment's reading), and
    `fillIdentity` takes the row's version where a row names the path.
  - By run, the prototype (`OneText` beside `Lists`, the hash in `CheckAddresses`, the snapshot's word handed on by
    `snapshotEntries`): every unit test of `internal/formats/rpm/...` and `internal/formatdata/rpm` passes unchanged, "the other
    one refused" among them. Twelve cases over the adapter and the in-memory twin, each under a name with its digest and
    without:

    | Root | `primary` | `primary_zck` |
    |---|---|---|
    | same text, true checksums | passes | passes |
    | other text, each form states its own | passes | `502` |
    | other text, both state the plain form's | passes | `502` |
    | other text, both state the zchunk form's | `502` | passes |
    | same text, no `open-checksum` at `primary_zck` | passes | passes |
    | same text, SHA-256 at one and SHA-512 at the other, either way | passes | passes |
    | same text, `primary_zck` states a wrong one | passes | passes |
    | same text, none at `primary`, or MD5 at both | passes | `502`, the second sentence (the frame holds the first of the two to `primary_zck`'s instead) |
    | one form alone, a wrong `open-checksum` | passes | passes |
    | a zchunk file the snapshot does not name; then a `repomd.xml` that names it for another text | | passes; the `repomd.xml` is taken; a fill under it would be `502`, a stored copy has none |

    `repomd.xml` is `200` in every case.
  - By run, the pre-assessment's 75 `repomd.xml` files through a script of my own: 75 roots, 11 with zchunk forms (all
    Fedora's), 33 pairs of a list and its zchunk form, all 33 with the same `open-checksum` type, value and `open-size`; no list
    and no zchunk form of one without an `open-checksum`; the lists' checksums are SHA-256 in 69 roots and SHA-512 in 6; 47
    roots name `primary_db`; no root names a second compressed form of `primary` (`.xz` or `.zst` beside `.gz`). Its numbers
    hold.
  - By run, fetched once on 2026-12-24 and deleted: `repomd.xml` of six of Fedora's roots (43 release, 43 updates for x86_64
    and aarch64, Rawhide debug, 44 updates source, ELN BaseOS). Five name both forms, 15 pairs, all equal; ELN names `primary`
    alone. Both forms of `primary` of the five, ten files of 1.8 to 36 MB and 15.8 to 191 MB of text: each passes the
    prototype's check, and a SHA-256 of the test's own over each form's text is the `open-checksum` of `primary`. For two of
    them `zstd -dc | shasum -a 256` gives the same value. Three of the five the pre-assessment had not read in the zchunk form.
    Four of the ten files are not among the pre-assessment's 185.
  - By run, `group_zck`: in each of the 9 roots of the 75 that have one, its `open-checksum` is the `checksum` of `group`, the
    compressed file, and its `open-size` that file's size.
  - By run, the cost, Fedora 43 `Everything`, CPU seconds of the process, best of 5, an Apple M1 Ultra under a load average of
    13 to 40: `primary` as `.zst` 0.50 s for the scan alone, 0.58 s with SHA-256, 0.65 s with SHA-512; `primary_zck` 0.63 s,
    0.72 s, 0.77 s. The pre-assessment measured 0.60 to 0.69 and 0.77 to 0.86 under a higher load.
  - Read in public sources on 2026-12-24. createrepo_c (`src/repomd.c`, `cr_repomd_record_fill`): for a file in a compression it
    knows it decompresses the file and writes the `open-checksum` in the run's checksum type; for an uncompressed file it writes
    none. The clients that read the zchunk form are Q-RPM-214's.
  - Where the pre-assessment was wrong or is changed. Its trace holds wherever I checked it. Changed: (1) no rule at the
    snapshot (its part 1): see the first table. (2) Its parts 3 and 4 and its option B are one thing, not three, and are not
    built: see the third table. (3) "A root with no new rows while clients of the zchunk form are served" is the state of every
    root whose parse fails (H-4014 states a way to it with one form [read]), and the shadowing check answers "not known" for it;
    it is not this find. (4) Its two remaining cases are not narrow for who means harm: anyone who may read the remote can ask
    for a file under `repodata/` by its name while no snapshot names it, and it is stored unheld. The gap says so. (5) It names
    `primary_db` as the one further form of the list and not how common it is: 47 of 75 roots. Quader serves no client older
    than RHEL 8 (Q-RPM-5); that the clients it serves read the XML lists and not the SQLite form is from memory, not checked
    (SRF-RPMSQLITE-1).
  - Not checked by the decider: any client (that newer clients read the zchunk form is Q-RPM-214's statement; what a client
    does after a `502` for `primary_zck` is not known, Q-RPM-214 says so too); the integration areas and the real
    database (the adapter and the in-memory twin were run); the delayed download and the file asked for before it is named
    (both derived from the code, not run); `filelists` and `other` against their `open-checksum` (the pre-assessment read some);
    roots of other architectures than x86_64 and aarch64; a mirror in the middle of a sync; amd64 (the cost is arm64's).
- **Where:**
  - `internal/formats/rpm/repodata/upstream.go`: beside `Lists`, what the text of a file is held to (the prototype's
    `OneText(location)`: the checksum, not held, or the refusal of point 4).
  - `internal/formats/rpm/repodata/addresses.go`: `CheckAddresses` takes that checksum beside `listed` (a small struct reads
    better than two more arguments) and hashes the decompressed stream below the scan; the refusal's rule text.
  - `internal/formats/rpm/remote.go`: `snapshotEntries` hands the snapshot's word on with the entries; `entriesOf` stays for
    `BeforeArtifact`; `PrepareFill` keeps its check of the compressed bytes first. `checksum.hash()` already maps a type to
    its hash.
  - `internal/formats/rpm/remote_addresses.go`: `InspectFill`, `checkAddresses`, and the head comment's diagram.
  - No change in `internal/formatdata/rpm`, `internal/proxy`, `internal/errs`, the database or `web/`.
  - The decider's prototype refuses `primary_zck` where `primary` states no `open-checksum`; point 1 holds both to
    `primary_zck`'s there, three lines more.
- **Tests:** unit only, the committed fixtures of 1 to 2 KB (`primary.xml`, `primary.xml.zck`, `primary-dict.xml.zck`),
  milliseconds; no CI leg gains a second, and a format added later adds nothing.
  - `rpm/repodata` (`TestR_RPM_016_*`), one table for what a file is held to: both forms named, the value of `primary` for
    either location; `primary_zck` stating another value or another type changes nothing; none at `primary`, the value of
    `primary_zck`; none at either, or MD5, `primary` not held and `primary_zck` refused; one form alone, `filelists` with its
    zchunk form, `group_zck`, a location that is no form: not held.
  - `rpm/repodata`, the scan with a checksum: the plain fixture as `.gz`, `.zst` and as it is, and both zchunk fixtures (with
    and without a dictionary) pass against the SHA-256 of `primary.xml` and against its SHA-512; the same text with one byte
    changed is refused with the rule's sentence; `primary-baseurl.xml` is refused for its address, not for its text. The fuzz
    test of `CheckAddresses` follows the signature.
  - `formats/rpm`, beside `TestR_RPM_016_AMetadataFileThatSendsItsClientsElsewhereIsNotStored`: a root of two forms over the
    in-memory twin, under a name with its digest and without. The rows of the table above: one text passes both; another text
    in the plain form with either statement refuses the form that is not the stated text and passes the other; no usable
    `open-checksum` at either refuses `primary_zck` alone; one form alone with a wrong `open-checksum` passes; `repomd.xml`
    answers `200` throughout.
  - No new integration case: the stub writes no zchunk form, and the hook's place in a fill is what `rpmremote` already holds
    for the scan. No e2e.
- **What the builder proves with the real tool:** (1) a client that reads the zchunk form, through an RPM remote of Fedora's
  tree (the `fedora` preset, one release root and its updates): reading the metadata and the install of one small package work,
  and both forms of `primary` end up stored, the plain one by the parse. (2) The same client against a remote of a local root
  whose `primary_zck` is the fixture and whose `primary` is another text: the request for `primary_zck` is `502` with the
  sentence, nothing is stored for it, and what the client does then (takes `primary`, or fails) is written into the Q- block
  and into Q-RPM-214, which left it open. (3) Once, not a test: the check over both forms of `primary` of every root of
  Fedora's the preset's setup names (release, updates, Rawhide; two architectures), expected none refused; the numbers go into
  the Q- block.
- **Gate:** `rpmremote`, `rpmvirtual`, `conventions`; the unit packages `internal/formats/rpm/...` and
  `internal/formatdata/rpm`.
- **Docs:**
  - Spec, `formats/rpm.md`: R-RPM-016 (a bullet "One list in both forms" after "No other server", its line in the status
    paragraph, one acceptance criterion); R-RPM-015 ("What it cannot pass on it refuses" names the second kind); a Q- block
    with the three tables, the twelve cases and the numbers; a sentence at Q-RPM-214's bullet "A list in the zchunk form alone
    is read"; the security note "A remote sends its clients nowhere else" (line 1480 of the worktree), which names H-5002.
    H-5002 rewritten under a new heading, with every link to its old anchor: a form of `primary` the remote stored while no
    snapshot held it is served as stored. It says how that comes about (a file asked for by its name before a `repomd.xml`
    names it, a download that ends after the snapshot changed, a later `repomd.xml` that names a stored file with another
    checksum), that the rows are then another list than that form, what makes it real (an upstream that means harm, or forged
    metadata where only TLS protects them, H-4001, together with a reader of the remote or a delayed download), and what would
    end it (the parse reading the stored forms of a changed snapshot, and the check bound to the snapshot of the request's
    start). The row in `docs/decisions.md`.
  - Security: `docs/security/remote-repositories.md`, the `rpm` row of what a fill inspects (both columns gain "a form of
    `primary` beside the other: the same text") and its link to the gap; `docs/security/repository-model.md` only if a
    sentence of it names H-5002's old heading.
  - Developer: `docs/developer/rpm.md` (the rows of `remote_addresses.go` and `repodata/addresses.go`, of
    `repodata/upstream.go`, the test table); `test-cost.md` (the new tests: tier, time, data).
  - Manual: `docs/manual/formats/rpm.md`, one sentence after "A remote answers `502` for metadata that send dnf to another
    server": it also does for a package list whose zchunk form is another list than the plain one.
  - Plan: the package's rows; H-5002's lines.
- **Depends on / collides with:** after SRF-RPMZCK-1 (`f84a9ca03b`, landed): it brought `Lists`, the zchunk reader and the gap,
  and changed the same functions (`CheckAddresses`, `checkAddresses`). No hunk shared with the landing chain (`6cb0470b66`: it
  touches no file of `internal/formats/rpm` or `internal/formatdata/rpm`; of the pages named here `docs/decisions.md`,
  `test-cost.md` and `docs/security/remote-repositories.md`, each in other rows), nor with SRF-TARGLOBAL-1, SRF-TARLOCAL-1,
  SRF-PUBVERSION-1, SRF-PUBWALK-1 and SRF-REALPKG-1 (the tar reader, pub). SRF-RPMSTAGE-1 (queued) calls `CheckAddresses` from
  the connection test: whoever lands second follows the signature. SRF-REFUSEDDOC-1 (queued) gives the scan's refusals one class
  on the tab **Downloads**; this refusal has their code and joins them. SRF-REFETCH-1 (decided) keeps a refused file from being
  fetched again at every request, this one included.
- **What a user or administrator notices:** nothing with a real repository: Fedora's, the only roots found that have a
  zchunk form, pass unchanged, and a fill of their `primary` takes a tenth of a second longer. A root whose two forms of the
  package list differ answers `502` for the form that is not the list its `repomd.xml` states, with a sentence that says so;
  the other form, the root's list in Quader and the packages keep working. Nothing to set.
- **For the owner:** none.

### SRF-PUBWALK-1: A pub remote stores an upstream's archive only when Quader read it to its end

- **Findings:** none of the report; reported by the builder of SRF-TARLINK-1 as the gap H-4998 of `docs/spec/formats/pub.md`
  ("Quader stops at the first [rule] and stores the archive as it came with `pub.unread`, so the entry after it is not seen").
  The find is wider than reported: not only a harmless rule ends the read before such an entry. Every rule and every bound of
  the reader does, the link rules themselves included, and so will every rule the shared reader gets later.
- **Size:** S: about 55 lines in two files (the decider's prototype: 55 in, 21 out), unit tests with archives of at most 13 KB,
  one changed fixture of an integration area, the pages. No migration, no setting, no screen.
- **What is built:**
  1. **The rule.** A pub remote stores an upstream's archive only when Quader walked it to its end and every entry is within
     the rules and bounds of R-PUB-004. One kind of archive is stored although Quader does not read it: an archive that was
     walked so and whose `pubspec.yaml` alone Quader does not take, because it is past 256 KiB, because the YAML reader refuses
     it, or because it names a package or a version pub's grammar refuses. It keeps the row of its listing and `pub.unread`
     (Q-PUB-44). Every other archive the reader refuses is `502` and is not stored.
  2. **A pubspec past its bound ends no walk.** `walk` of `pub/archive` passes over a `pubspec.yaml` larger than 256 KiB
     (streamed and discarded, within the stream's own bounds) and reads on to the archive's end; `Read` refuses the archive
     after the walk, with today's sentence. That refusal and the refusal of `pubspec.Parse` carry a cause the fill asks for
     (`ErrPubspec`, beside `ErrTooLarge`). A rule broken later in the archive wins: the refusal is then that rule's and carries
     no such cause. A publish answers `422 pub_invalid_archive` as before; only the order of two refusals in one archive
     changes.
  3. **The fill's answers.**

     | What Quader finds in an upstream's archive | As built by SRF-TARLINK-1 | After this package |
     |---|---|---|
     | It reads, and its pubspec names the path | stored with its facts | the same |
     | It reads, and its pubspec names another package or version | `502 upstream_package_mismatch` | the same |
     | Walked to its end, every entry within the rules; the pubspec is past 256 KiB, is YAML the reader refuses, or names what pub's grammar refuses | stored, `pub.unread` | the same |
     | An entry a client would write through a link of the archive | `502 upstream_package_mismatch` | `502 content_refused` |
     | Any other rule of R-PUB-004 or of the shared reader: a name used twice, a hard link, a link out of the package or at its own folder, a name with `\` or `:`, a name outside the package, another entry type, a second spelling of `pubspec.yaml`, `pubspec.yaml` as a link, no `pubspec.yaml`, bytes after the archive's end or after its gzip stream, an archive that is cut off | stored, `pub.unread` | `502 content_refused` |
     | A bound: 100 MiB as sent, 256 MiB unpacked, 10,000 entries, 100:1, the bytes of the names and of the link targets | stored, `pub.unread` | `502 upstream_item_too_large` |
     | The reader's deadline, the memory guard, a failure of the spool | the fetch fails, nothing stored | the same |

  4. **The two refusals say whose they are.** Both sentences begin with Quader's refusal, name the path and carry the reader's
     detail (`Quader refused the upstream's archive at packages/demo/versions/1.0.0.tar.gz; it is not stored. The archive is
     not one Quader reads: entry "h" is a hard link.`). The reader's error stays the cause, so `untrusted.ErrThroughLink` is
     still found under it. The fill tells a bound from a rule by the cause chain (an error of the kind TooLarge below the
     refusal), because `refusal` of `archive.go` folds both into `422 pub_invalid_archive`. The branch for `ErrThroughLink` in
     pub's fill goes away; the one in `internal/proxy/failure.go` stays for conda, Hex, Ansible and Conan.
  5. **The gap is closed, and what remains is said.** H-4998 is removed. H-4327 is cut down to the pubspec. An H- gap says
     what a remote no longer serves: a real archive past a bound or a rule of Quader's, with the one case that is near (the
     public registry admits 65,536 files in an archive, Quader 10,000; the largest real archive seen holds 6,828).
  6. **Not built here**, each a row of the plan: pub's bound of entries against the public registry's (SRF-PUBENTRIES-1); the
     `502` of a real archive whose pubspec spells its version otherwise than the listing (SRF-PUBVERSION-1, landed since); a
     refused fill that is fetched again at every request (SRF-REFETCH-1); the class of a reader's refusal in the fills of the
     other formats (SRF-REFUSEDDOC-1).
- **Decisions** (the development agent's: a Q- block on `formats/pub.md` that narrows Q-PUB-41 and Q-PUB-44 and takes Q-PUB-59
  in as one of its cases, and the row of the remote in Q-ARCH-1597's table):

  *What a pub remote does with an archive its reader refuses*

  | Option | For | Against |
  |---|---|---|
  | (a) Only the pubspec may be unread: the walk goes to the archive's end, a refusal of the pubspec's content alone is stored with `pub.unread`, every other refusal is `502` (**chosen**) | what is stored was read to its end, so nothing hides behind the first broken rule, whichever rule it is, also one the shared reader gets later (SRF-TARLOCAL-1 adds one); one pass, no second reader, nothing asked of a reader after it refused; refuses none of 1,783 real archives once the padding of SRF-REALPKG-1 is read [run: 578 the decider's, 1,205 the pre-assessment's]; keeps Q-PUB-41 for the case it names first, a pubspec past a bound; conda, Hex, Ansible, CRAN, apk, Go, Terraform and VSX answer `502` for what their reader refuses [read: Hex by the decider, the others by the pre-assessment] | narrows Q-PUB-41 and Q-PUB-44: a real archive past a bound or a rule other than the pubspec's fails through Quader instead of losing its README; without SRF-REALPKG-1 that is one archive in nine [run]; the nearest bound is the 10,000 entries (6,828 seen) |
  | (b) A second, tolerant pass over a refused archive that looks at names, types and links alone; `502` only for an entry through a link | Q-PUB-41 stands for every other refusal; no real archive lost | a second reader of the same archive that must take the widest reading wherever two readers of an archive may differ and must follow the first reader for good; the pre-assessment's prototype of it misses one of the decider's archives [run]; it needs bounds of its own and a `502` for what it cannot finish, so the exception is not even whole; a refused archive is inflated twice; the next rule whose point is the unpacker is open again |
  | (c) `502` for every archive the reader refuses | the least code: `pub.unread`, its row and the branch of `commitFill` go | a version whose pubspec alone Quader does not take is lost although every entry was read: the case Q-PUB-41 was decided for; no protection beyond (a) |
  | (d) The shared reader goes on after a refusal and collects what it refused | one pass, Q-PUB-41 in full | the reader's state after a refusal is not defined; going on past a bound is what the bound forbids; it changes the reader of every format for one fill |
  | (e) Keep the gap documented, with the wider wording | nothing to build, no version lost | one entry in front defeats Q-PUB-59: 19 of 25 crafted archives of at most 55 KB are stored and served [run]; the rule then keeps out only an archive nobody tried to hide |

  *How the refusals are named*

  | Option | For | Against |
  |---|---|---|
  | (a) `502 content_refused` for a rule and `502 upstream_item_too_large` for a bound, the sentence beginning with Quader's refusal (**chosen**) | both codes have their class already: `content_refused` and `bound`, side Quader, another attempt "repeats" [run through `Describe`]; no change in `internal/proxy`; Hex names a bound so (`unreadTarball`), and SRF-ANSBOUNDS-1 decided the same for Ansible | `content_refused` is `422` at an upload and `502` here, which the catalogue's text has to say; the code Q-PUB-59 gave the link changes a day after it was built |
  | (b) `502 upstream_package_mismatch` for all, as built for the link and as conda and Hex answer | the link's answer stays | every rule but the link's is classed `upstream_unexpected`, side upstream [run]: the Downloads tab calls a refusal of Quader's the upstream's, which R-UI-299 forbids |
  | (c) `upstream_package_mismatch`, and the engine classes every reader's refusal as Quader's | also right for conda, Hex, NuGet and VSX | changes the failure class of every format's fill: a find of its own, not this package |

  **Chosen:** (a) and (a).

  **Why:** Q-PUB-59 says that a pub remote hands out no archive it knows to hold an entry written through a link. It can only
  know that of an archive it read to the end, and the reader stops at the first rule an archive breaks, so the promise holds
  only if "stored without being read" is kept for archives whose walk ended well. Option (a) states exactly that and needs no
  list of the ways to stop a reader early, which is why it also holds for the rules the shared reader gets after this one. The
  price is the safety net of Q-PUB-41: a rule of Quader's that turns out too strict for real archives no longer costs a README,
  it costs the download. The measurement says what that is today: none of 1,783 real archives of the public registry once the
  zero padding is read, no link, no hard link, no name used twice and no name outside the package in any of them, and the public
  registry's own check of a new package refuses those too. Where a real archive is refused after all, the answer is the one this
  queue gave twice already (SRF-ANSBOUNDS-1, SRF-REALPKG-1): the rule that refuses it is revisited, and the refusal is loud,
  with the entry and the rule in the failed download, instead of a silent missing README, which is how the padded archives, one
  in six of a sample, stayed unread until a builder looked. A second reader, option (b), pays with a permanent twin of code
  that guards the unpacker, for an exception no real archive of the sample needs. Option (c) gives up a harmless version for
  nothing. The codes follow R-UI-299: the refusal is Quader's and is called so. It is the development agent's decision: it
  narrows the agent's own Q-PUB-41, Q-PUB-44 and Q-PUB-59, and no decision of the owner.

  **Checked in the code by the decider** (the worktree's commit `8b107a9332` on `7eb5b8a543`, by reading and in a scratch copy
  of its tree):
  - Read: `TarReader.Next` returns the first refusal of `admit` and pub's `walk` returns at once. `admit` has counted the entry
    and may have kept its name when it refuses, and nothing says that `Next` may be called again; after a stream error, the
    inflated cap or the deadline the reader's state is sticky. `pubspec.Parse` and "no pubspec" are judged after the walk,
    "bytes after the end" in `finish`. `InspectFill` answers `502` under `untrusted.ErrThroughLink` and stores every other
    Unprocessable, Invalid or TooLarge error with `pub.unread`. The reader's deadline passes through `refusal` as the context's
    error, so the fill fails and nothing is stored (read, not run).
  - By run, crafted archives (the pre-assessment's 20 with an entry below a link and five of mine, each with another rule or
    bound of R-PUB-004 broken before that entry, or none): as built 19 of the 25 are stored with `pub.unread` and six are `502`;
    the 19 are at most 55 KB. With the prototype all 25 are `502` and none is stored. Of 14 archives that break one rule and
    hold no such entry, the prototype stores three (a pubspec past its bound, one the YAML reader refuses, one whose name pub
    refuses) and answers `502` for the rest, among them zeros after the gzip stream, no pubspec and a cut archive.
  - By run, real archives of the public registry, fetched once and deleted: 550 of 318 packages, published 2013-02-19 to
    2026-12-24. 449 are the latest and the first version of 244 names outside the pre-assessment's sample, each at most
    1.2 MB; 101 are versions of 1.2 to 15 MB that the pre-assessment skipped. The reader as it stands refuses 60 (10.9 %), all
    for zeros after the gzip stream; with those zeros cut off it refuses none. None holds a symbolic link, a hard link,
    another entry type, a name twice, `\` or `:` in a name, a name outside the package, or two names that differ in letter
    case only. Most entries 2,726, most declared bytes 58.7 MB. With the ratio lowered to 50:1 none is refused, at 25:1 seven
    are (a Lottie file, a `NOTICES` file, generated Dart), so the 100:1 has a margin of two in this sample.
  - By run, the whole fill inspection over the 550 (zeros cut off), as built and with the prototype alike: 547 read, three are
    `502 upstream_package_mismatch` because the pubspec spells the version with a leading zero (`20.04.0`, `0.0.01`,
    `2.10.02+1`) where the listing names `20.4.0`, `0.0.1`, `2.10.2+1`. SRF-PUBVERSION-1, landed since, reads these three.
  - By run, 28 packages picked for many files (icons, emoji, flags, generated clients; latest version, at most 15 MB): all
    read; most entries 6,828 (`twemoji` 0.4.3), most declared bytes 138 MB.
  - Read in the public registry's public source on 2026-12-24: its check of a new package refuses a link of either kind, a name
    used twice, an absolute name, a name through `..`, a name that is not normalized and data after the archive, and bounds it
    at 100 MiB as sent, 256 MiB unpacked and 65,536 files. Quader's bound of entries is 10,000. A prototype with the registry's
    number through `PassBounds` reads all 578 archives, and breaks the unit test that the caller's limits apply, so it is more
    than one line.
  - By run, `Describe` of `internal/proxy`: `upstream_package_mismatch` over a plain refusal gives class
    `upstream_unexpected`, side upstream; `content_refused` gives `content_refused`, side Quader; `upstream_item_too_large`
    gives `bound`, side Quader; each with the recourse "repeats". `TestR_CUR_034_EveryUpstreamCodeHasItsClass` passes with the
    prototype.
  - By run, the unit tests of `internal/formats/pub/...` with the prototype: three fail, each as expected.
    `TestR_PUB_016_AnArchiveWrittenThroughItsOwnLinkIsNotStored` on the code, the test of the row of an archive Quader does
    not read on its fixture (a name with `:`), `TestR_PUB_004_ThePubspecIsBounded` on my sentence only.
  - By run, the cost: the fill inspection of the 550 archives (620 MB) takes 15 s on one core of a busy host, 26 ms an
    archive. The rule adds no pass. An archive with a pubspec past its bound is now walked to its end, within the bounds that
    hold every walk.
  - Read, the other formats' fills. By the decider: Hex answers `502` (`unreadTarball`); Conan too, but an archive past a
    bound of its check is stored with `conan.unchecked` (`pastBounds`, Q-CONAN-49, H-4391); PyPI (`return nil, nil`) and
    RubyGems (`gem.unread`) store what their reader refuses; the Helm remote has no `InspectFill`. By the pre-assessment, not
    read again: conda, Ansible, CRAN, apk, Go, Terraform and VSX answer `502`; Debian and Maven store; npm, Cargo and Composer
    have no fill inspection. pub is the only fill that holds a refusal that is never stored beside a branch that stores what
    the reader refuses.
  - Read, the engine: `fillRefused` (`internal/proxy/artifact.go`) stores nothing, writes no negative entry and does not
    count toward the circuit; `test/integration/proxy/hook_test.go` asserts the second upstream request ("no negative
    entry"). The negative cache holds an upstream's `404` and `410` only.
  - Where the pre-assessment was wrong or is changed: its numbers are of `archive.Read` alone, the whole fill answers `502`
    for three real archives; its prototype gives every refusal `upstream_package_mismatch` and cannot tell a bound from a
    rule by the error's kind; it turns a pubspec whose name pub refuses into `502`, which stays stored here (the walk ended
    well, and the identity check is the other find's); its second pass (option b) also misses one of my
    archives; it read no archive over 1.2 MB and not the registry's bounds. Confirmed of it by my own runs: its 20 crafted
    archives give the same answers, the share of padded archives is of the same order (10.9 % against 17.6 %), no real
    archive holds a link.
  - Not checked by the decider: real archives over 16 MB (17 of the 252 large versions were over it, 134 were not asked);
    upstreams other than the public registry; the real code of SRF-REALPKG-1 (I cut the zeros off instead); the integration
    areas; any client against these archives; the failure on the Downloads tab; whether a check of the catalogue or of the
    reference pages wants a code raised with one kind only.
- **Where:**
  - `internal/formats/pub/archive/archive.go`: `Read`, `walk` (pass over a pubspec past its bound), the cause `ErrPubspec`, the
    package comment.
  - `internal/formats/pub/fill.go`: `InspectFill`, the head comment with its diagram. `commitFill` stays.
  - `internal/errs/codes.go`: the catalogue texts of `upstream_package_mismatch` (loses its pub sentence), `content_refused`
    (a pub remote answers it with `502` for an upstream's archive) and `upstream_item_too_large` (a bound of a format's
    reader).
  - No change in `internal/formats/untrusted` and none in `internal/proxy`. If a check refuses `content_refused` with an
    upstream kind, the builder reports it and does not bend the check; the fallback is the branch of `failure.go` widened to
    pub's refusal.
- **Tests:** unit, archives of at most 13 KB, milliseconds; no CI leg gains a second, and a format added later adds nothing.
  - `pub` (`remote_test.go`), one table in place of the two tests of today. Stored with `pub.unread`: a pubspec past its bound,
    a pubspec the YAML reader refuses, a pubspec whose name pub refuses. `502 content_refused`, nothing stored: an entry below a
    link (with `ErrThroughLink` under it); a pubspec past its bound before an entry below a link; another rule of R-PUB-004
    broken before an entry below a link; a hard link; a name used twice; no pubspec; bytes after the archive's end. `502
    upstream_item_too_large`: an entry past the ratio (an archive of 4 KB). Every `502` begins with Quader's refusal and names
    the path.
  - `pub/archive` (`archive_test.go`): the refusals of the pubspec's content carry `ErrPubspec` and keep their sentences; a
    pubspec past its bound followed by a broken rule is refused for that rule, without the cause; no row of the refusal table
    carries it (one assertion in its loop).
  - `proxy`: two rows where `Describe` is tested, pub's two errors give `content_refused` and `bound`, side Quader, "repeats".
  - Integration `pubremote` (`catalogue_test.go`): the fixture `acme_odd` changes from a name with `:` to a pubspec the
    reader refuses; no new case, no new data. The builder greps `test/integration` and `web/e2e` for `pub.unread`,
    `upstream_package_mismatch` and `acme_odd`.
- **What the builder proves with the real tool:** (1) through a pub remote of a local stub: an archive whose pubspec is past 256
  KiB is served, is stored and carries `pub.unread`; an archive that breaks another rule before an entry below a link answers
  `502`, nothing is stored, and the failed download names Quader, the rule and "not retried" (R-UI-299). (2) Once, not a test,
  on a tree that holds SRF-REALPKG-1: the fill inspection over a few hundred real archives of the public registry, archives over
  16 MB among them; expected none refused by the reader. The numbers go into the decision block; a real archive that is refused
  is reported before the landing, not landed.
- **Gate:** `pubremote`, `publocal`, `conventions`.
- **Docs:**
  - Spec: `formats/pub.md` R-PUB-016 (the table of point 3 in place of the sentence; the test names of its status line),
    R-PUB-004 (a pubspec past its bound ends no walk), a Q- block with the tables and the runs, notes at Q-PUB-41, Q-PUB-44
    and Q-PUB-59 (narrowed by it; the link's code), the security notes "An archive extracts safely" and "What a remote stores
    is what its listing names", H-4327 cut down to the pubspec, H-4998 removed with every link to it, an H- gap for what a
    remote no longer serves. `architecture.md` Q-ARCH-1597: the row of the remote for pub. `remote-curation.md` R-CUR-034 where
    it names pub's code.
  - Security: `docs/security/remote-repositories.md` (the row of what a fill refuses and the row of `pub`).
  - Developer: `docs/developer/pub.md` (the row of `fill.go` and the paragraph below it), `test-cost.md` (the rows of the new
    tests; the sentence of SRF-TARLINK-1's section that names Q-PUB-59).
  - Manual: `docs/manual/formats/pub.md` (what a remote refuses and with which code; what the mark of an unread archive
    means), `reference/error-codes.md` through the catalogue.
  - Plan: the package's rows.
- **Depends on / collides with:** after SRF-TARLINK-1 (`8b107a9332`, built, not on `main`): the same branch of `InspectFill`,
  its test and Q-PUB-59. After SRF-REALPKG-1, as a hard condition: without its padding rule this package answers `502` for about
  one real archive in nine (60 of 550; 212 of 1,205 in the pre-assessment's sample). No hunk shared with SRF-TARGLOBAL-1 and
  SRF-TARLOCAL-1, which change the shared reader and not `pub/archive` or `pub/fill.go`; their new refusals are `502` at a pub
  remote through this rule, and none of 420 real pub archives holds what SRF-TARLOCAL-1 refuses (its decider's run). After
  SRF-REFETCH-1, whose failed download of a client it shows. SRF-PUBVERSION-1, landed since, changed the comparison of the path
  in `InspectFill`. SRL-COPYREAD-1 reads `pub.unread` at a copy and stays true. SRL-HELMFILL-1 gives the Helm fill a reader and
  stores what it refuses: what a chart gets that the link rule refuses is to be stated there.
- **What a user or administrator notices:** a pub remote answers `502` for an upstream's archive that breaks a rule or a bound
  of Quader's, with a sentence that says Quader refused it and which entry and rule; the Downloads tab shows the refusal as
  Quader's, not retried. Until now such an archive was stored and marked, without README, changelog and license. An archive
  whose `pubspec.yaml` alone Quader does not read is stored and marked as before. No real archive of 1,783 is refused. Nothing
  to set.
- **For the owner:** none. One line for the release notes: a pub remote no longer stores an archive it could not read to its
  end.
