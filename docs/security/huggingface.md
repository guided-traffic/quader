# Hugging Face: uploads into local and virtual repositories, the Xet token and the upload grants

Status: built, [R-HF-020 to R-HF-039](../spec/formats/huggingface.md#r-hf-020--the-class-local-models-commits-branches-and-tags)
(packages FC-11 to FC-20 of the formats completion plan): the codecs of Xet's objects
([R-HF-032](../spec/formats/huggingface.md#r-hf-032--the-codecs-of-xets-objects)), the class local's read path (FC-11), its upload API
(FC-12): `create_repo`, `delete_repo`, preupload, the commit with its regular files and with LFS files the model stores, branches and tags;
the LFS batch, its transfers into upload sessions under the upload grant and the commit of an uploaded LFS file (FC-13); the Xet
downloads of both classes ([R-HF-034](../spec/formats/huggingface.md#r-hf-034--a-stored-files-reconstruction), FC-16 and FC-17); the class
virtual with its writes on the deployment target and the shadowing check of the first create
([R-HF-035](../spec/formats/huggingface.md#r-hf-035--the-class-virtual), FC-18); and the Xet write token and the CAS write routes, a
shard's files reassembled into held sessions (FC-15). A local dataset is written by the same routes since package HFDS-3
([R-HF-045](../spec/formats/huggingface.md#r-hf-045--a-local-dataset-is-created-committed-and-removed-as-a-model)): what this page says
of a model holds for a dataset, bound by its own package name (below); the screens' **Upload files** writes one by the same routes, with
the same token of five minutes, since package HFDS-6 ([R-HF-049](../spec/formats/huggingface.md#r-hf-049--screens-of-a-dataset)). The
remote class's read path is built; its notes are the spec page's [Security notes](../spec/formats/huggingface.md#security-notes).

Perspective: who may write a model into a local or virtual Hugging Face repository, which credential each request of an upload carries
when the client sends its own to only some of them, what binds an upload to its principal and its model, what a caller never learns of
content outside its own model, what stands between uploaded bytes and a stored file, and what the URLs of a Xet download give whoever
holds them.

## The boundary

```
 uploader (person, CI job): a Quader token as HF_TOKEN, also in the Hub's spelling (Q-HF-49)
   │ create, preupload, commit, branch, tag, LFS batch and verify, xet-write-token      ── the token ──▶ deploy on the model's path
   │
   ├─ LFS:  PUT, POST …/info/lfs/objects/{oid}/{size}[/{n}]  ── no credential; an upload grant in the URL ──▶ the token's request again
   │
   └─ Xet:  …/api/xet/write/{org}/{name}/{session}/…          ── a Xet token: push, one model, 900 s ──▶ the session's principal and model
                │
                ▼
        upload session (R-STOR-011): bytes in order, SHA-256 as they arrive, bounded per principal (R-STOR-117)
                │ a commit by the same principal names the SHA-256; one transaction
                ▼
        the file at its content address, the commit's row, the branch moved; scanned as every upload (R-MAL-001)

 reader: xet-read-token ── a Xet token: pull ──▶ reconstruction ──▶ xorb links with a download grant of 3,600 s
```

## Who may write

| Act | Needs, on the model's path |
|---|---|
| create a model; preupload, commit, LFS batch and transfers, verify, the Xet write token and CAS writes; create a branch or a tag | `deploy` |
| delete a model, a branch, a tag or a commit | `delete` |
| read, the Xet read token, a reconstruction | read; anonymous on a public repository |

- A commit needs `deploy` on every file it adds, replaces or deletes as well, and a preupload on every path it names: a grant that excludes
  `**/*.pkl` refuses such a file with 403, the preupload before it is sent. A file the commit leaves alone is not asked
  ([Q-HF-732](../spec/formats/huggingface.md#q-hf-732--a-commit-is-decided-on-every-file-it-changes-and-its-listing-is-not-filtered)).
- A model the caller may not read answers 404 `RepoNotFound`, as a model that does not exist (R-AUTHZ-016). A remote answers 405 to every
  write.
- Through a virtual repository a write runs on its deployment target and is decided there, as if addressed there (R-REPO-021); without
  a target it answers 405 `no_deploy_target`. The virtual stays the addressed repository
  ([Q-HF-112](../spec/formats/huggingface.md#q-hf-112--a-write-through-a-virtual-runs-on-the-target-and-keeps-the-virtual-as-the-addressed-repository)):
  the LFS URLs, their upload grants and the Xet token's `casUrl` name the virtual, a token scope must name the target for the write (the
  lift of Q-AUTHZ-163 is a read's alone), and a Xet write session belongs to the target.
- The first create of a model ID that a remote member of a virtual repository serves needs `manage`: the shadowing check of R-REPO-048
  refuses a `deploy` holder with 403 `shadows_remote_package`, an undetermined check with 503 `shadow_check_unavailable`, and a `manage`
  holder's create writes the security event `repository.remote_package_shadowed` in the commit's transaction (R-HF-022). A dataset is
  checked by its package name against the remote's datasets (`api/datasets/{id}`), never against the model of its ID (R-HF-046).
- Every commit writes `package.published` with its files in the commit's transaction
  ([Q-HF-117](../spec/formats/huggingface.md#q-hf-117--every-commit-is-recorded-as-the-publish-of-a-version)); the first create of a model
  ID adds its claim and, where a `manage` holder created it on a check no remote could answer, `shadowCheck: undetermined`
  (R-REPO-048's outcome table, R-HF-022).

```mermaid
flowchart LR
  D[deploy holder] -->|create a model a remote member serves| S{shadowing check}
  M[manage holder] -->|the same create| S
  S -->|deploy alone| X[403 shadows_remote_package, nothing stored]
  S -->|manage| OK[first commit + repository.remote_package_shadowed, one transaction]
  S -->|undetermined, deploy alone| U[503 Retry-After]
```

- Through a virtual a read resolves a model or a dataset to one member by its package name (R-HF-035, R-HF-046); the Xet read token and its links read that member's file, so a
  read through the virtual never reaches further than the member's own read would.

## The three credentials of an upload

| Credential | Carried by | Bound to | Life | Accepted on |
|---|---|---|---|---|
| The client's Quader token | every Hub API request, `verify`, the token routes | its principal, scope and endpoint (R-AUTH-024, R-EP-010) | its own | every route of the format |
| Upload grant (ADR-486) | the LFS object and part URLs the batch answers | the token that asked the batch, the URL's path and host | the rest of `storage.uploads.session_max_age`, at most 24 h, never past the token | `PUT` and `POST` of a route that declares `Route.UploadGrant` |
| Xet token (ADR-486) | hf_xet's CAS requests, as `Authorization: Bearer` | the token it narrows, one grant entry (repository, model, `pull` or `push`), the endpoint | 900 s, never past the token | routes that declare `Route.XetToken`, and no other registry token there |

- The client sends no credential to the LFS URLs [V-code], so each carries a grant; a request with it is decided as the token's own
  request, the token's state and its `deploy` on the model checked again each time, so a revocation ends every grant of the token within
  the token cache's bound.
- A Xet token is a registry token of R-OCI-005's form and keys: nothing stored, signed per incarnation, its sealed part unreadable to the
  client. Below `/v2/` it is refused, and an OCI registry token is refused on a CAS route. It is issued only for a PAT, SAT or CI token
  the token route's request presents, bound to that token's SHA-256, so the stage checks that token's state at every CAS request; a
  session, a registry token or a grant gets none (403), an anonymous caller a reader's token alone (an upload's: 401). A CAS write route
  takes the Xet token alone: the dispatcher answers 404 to any other credential there, and holds the token to its one entry, `push` on
  the model. A CAS request still needs `deploy` on the model, decided at each request.
- A write session's `casUrl` holds a random nonce and a tag of the caller and the model, which grants nothing: another principal's
  request into it, or one for another model, answers 404 as an unknown session before a byte is read
  ([Q-HF-109](../spec/formats/huggingface.md#q-hf-109--the-xet-tokens-binding-and-the-casurls-session-id)). The xorbs are upload sessions
  of the caller's scope: a shard finds only its own caller's.

## A model and a dataset of one ID

A dataset is the package `datasets/{org}/{name}`, a model of the same ID the package `{org}/{name}`
([Q-HF-139](../spec/formats/huggingface.md#q-hf-139--a-datasets-package-name-is-datasetsorgname)). Every binding of an upload names the
package, never the bare ID, so nothing granted for the one opens the other:

| What | Bound to | A model's, used on its dataset of the same ID |
|---|---|---|
| An LFS object's session (Q-HF-102) | the caller, the package, the SHA-256 | `verify` 404; a commit names it as an unknown object, 400 |
| A file the package stores (Q-HF-75) | the package's live commits | a commit names it as an unknown object, 400 |
| A Xet token (ADR-486) | one grant entry whose name is the package | 404 on every CAS route of the dataset, read and write (`xetCeiling` of [dispatcher.go](../../internal/api/dispatch/dispatcher.go)) |
| A Xet write session (Q-HF-109) | a tag of the caller, the package and a nonce | 404 as an unknown session |
| The rows of commits and refs (migration 00318) | the column `package` | none: each package has its own rows |

A name the upstream moved is no package of a remote ([R-HF-002](../spec/formats/huggingface.md#r-hf-002--names-revisions-and-canonical-paths)). The remote keeps the former name alone and answers it with a
redirect to its own address of the current one, so a delivery rule, a claim and a grant decide each request on the name it carries, and
nothing is delivered under a former name. A request a rule refuses is not told the current name. The redirect never leaves the repository
the client asked, and through a virtual repository it names the virtual one.

Permissions read the path, so a pattern names either kind: `datasets/**` the datasets, as an include or an exclude (R-HF-040).

## No answer about what is stored elsewhere

[Q-HF-65](../spec/formats/huggingface.md#q-hf-65--no-route-tells-a-caller-what-is-stored-outside-its-own-model-and-upload): the Xet chunk
lookup and the xorb grant answer 404 always; a xorb new to the session answers `was_inserted: true`; "already stored" (a batch entry
without `actions`, `verify` 200, preupload's `oid`) is said only of the model's own files to a caller who may read them and of the
caller's own uploads. A caller with `deploy` in one place cannot test by hash whether any other model, repository or tenant holds a file.

## What stands between the bytes and a stored file

- **LFS:** the session declares the object's `oid` and `size` at its first byte and takes no byte beyond the size; it computes the SHA-256
  as the bytes arrive, and the request that completes the object (the basic `PUT` or the completion) compares it with the `oid` and ends
  the session on a mismatch, as a body of another length than its part does
  ([Q-HF-102](../spec/formats/huggingface.md#q-hf-102--an-lfs-objects-session-is-found-by-the-caller-the-model-and-the-sha-256)).
- **The LFS batch** signs one address per part: at most 100,000 for one request, whatever sizes it declares, written object by object
  under a charge of the replica's work memory
  ([Q-HF-187](../spec/formats/huggingface.md#q-hf-187--a-batch-gets-the-addresses-of-100000-parts-and-is-written-object-by-object)).
- **Xet:** each xorb is read by the xorb reader before it is kept; the shard's files are reassembled from the session's own xorbs alone,
  and each file's SHA-256 is compared with the shard's metadata extension, which a file must carry (Q-HF-107), and then with the commit's
  `oid`. A shard reads its xorbs from their sessions at most twice each and eight more (H-3637). What its files decode to is bounded per
  file by the session's size, and by the staged bytes when a file starts, not by the bytes uploaded
  ([H-5017](../spec/formats/huggingface.md#h-5017--a-small-shard-can-make-a-replica-write-a-file-of-the-largest-size)). The hashes a
  client names for xorbs and chunks are not checked; a wrong one spoils only the caller's own file, which its SHA-256 refuses (Q-HF-66).
- **The commit** takes an LFS file only from the caller's own assembled upload for that model or from a file a live commit of the model
  stores and the caller may read (Q-HF-75, Q-HF-65; built by FC-12 and FC-13): to anyone else the hash answers as unknown, so knowing a hash yields
  nothing and a commit is no test of what the model holds.
- **Names from a body**, a new tag's and a commit's file paths, keep the rules of a request's path
  ([repository-model.md](repository-model.md#canonical-paths), Q-HF-184), and a commit's texts and a tag's message hold no control character
  but tab and line breaks (Q-HF-186).
- **Branches and tags** are counted under the package row's lock: a name past 10,000 and a restore past it are refused, so one writer
  cannot stop the refs of a model or the cleanup run of a repository (Q-HF-185).
- **Untrusted input** is bounded before it is read: R-HF-038's table; a commit's body counted against the upload limit as it arrives,
  each regular file staged once ([Q-HF-127](../spec/formats/huggingface.md#q-hf-127--a-commits-body-is-read-as-it-arrives-and-each-regular-file-is-spooled-once)); a chunk's declared lengths before it is decompressed, its LZ4
  frame stopped at the first byte past them, a shard's counts never trusted beyond its bytes ([xet](../../internal/formats/huggingface/xet),
  R-HF-032); the files a commit's folder deletions walk
  ([Q-HF-731](../spec/formats/huggingface.md#q-hf-731--the-folder-deletions-of-a-commit-walk-at-most-100000000-files)); the xorbs one
  reconstruction names, whatever size an upstream's listing declares
  ([Q-HF-730](../spec/formats/huggingface.md#q-hf-730--a-reconstruction-names-at-most-16384-xorbs)); the staged bytes and open sessions
  per principal (R-STOR-117); fuzz targets over the NDJSON, xorb and shard readers
  (R-ARCH-028).
- **An upstream's document** (an info, the refs, a page of a listing, a search answer) is counted before it is decoded, at the fill and at
  every read of the stored copy, and what a reader keeps counts against the replica's memory: a small document cannot cost a replica many
  times its size (R-HF-016, [Q-HF-189](../spec/formats/huggingface.md#q-hf-189--an-upstreams-document-is-counted-before-it-is-decoded-an-info-up-to-1000000-values)).

## Xet downloads

```mermaid
sequenceDiagram
  participant C as huggingface_hub / hf_xet
  participant Q as Quader
  C->>Q: GET xet-read-token/{commit}, HF_TOKEN
  Q-->>C: Xet token (pull, one model, 900 s, never past HF_TOKEN), casUrl …/api/xet/read/{id}/{commit}
  C->>Q: GET {casUrl}/v1/reconstructions/{sha256}, the Xet token
  Q-->>C: terms; each xorb link with a grant of HF_TOKEN, 3,600 s
  C->>Q: GET {casUrl}/xorbs/{sha256}/{n}?grant, no credential
  Q-->>C: the xorb's range, read from the stored file after the download's checks
```

The read token is issued for the Quader token that authenticated the request (a PAT, a SAT or a CI token) or for the anonymous caller;
a session, a client certificate, a grant or a registry token gets 403, so no credential is stretched into one of longer reach. The Xet
token reads only below `api/xet/read/`, holds one grant entry the dispatcher checks against the addressed repository and model, and is
refused below `/v2/`; an OCI registry token is refused on the Xet routes. A reconstruction answers only for the SHA-256 of a file of the
commit the caller may read, after the commit's delivery rules. Its links read ranges of the stored file (xorbs synthesized from it,
Q-HF-67) without a credential: each carries a download grant (R-EP-021) naming the Quader token the read token narrows, alive 3,600 s,
never past that token. A xorb is served after the item's download checks (the malware gate, the vulnerability block, the signature gate,
`Items.Check`) and as a transfer of the download limits, so a file above the threshold meets the byte budgets as it would by
`resolve`. An expired grant answers 403 and counts no failed credential, since a long download meets one expired link per xorb; hf_xet
then asks for the reconstruction again with its Xet token. Every Xet read is `Volatile`: no Bastion or cache keeps a token or a link for
another caller (Q-HF-100).

Through a Bastion ([bastion.md](../spec/bastion.md#q-bas-570--a-bastion-serves-a-xet-read-the-main-installation-answers-the-token-and-the-reconstruction-the-bastion-synthesizes-the-xorbs-from-the-file-it-keeps)
Q-BAS-570) the main installation still issues the Xet token, answers every reconstruction and signs every grant; the Bastion reads the
Xet token on the Xet read paths alone, keeps none of its answers, and mints nothing. A xorb's request asks for the source: after the same
download checks, the main installation answers the stored file, which the Bastion keeps by its SHA-256 and synthesizes the xorbs from,
each after a conditional request that verifies that xorb's grant (Q-HF-118). A `GET` of the write token through a Bastion is refused
`403 read_only`, so no push token leaves through a read-only address (Q-BAS-571).

## What this does not cover

- [H-3516](../spec/formats/huggingface.md#h-3516--a-xet-upload-leaves-a-cache-directory-per-upload-in-the-client-and-an-interrupted-one-starts-again): a Xet upload leaves a cache directory per upload in the client.
- [H-3517](../spec/formats/huggingface.md#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs): a hf_xet that checks hashes would refuse the synthesized xorbs.
- [H-3521](../spec/formats/huggingface.md#h-3521--a-xet-upload-stages-a-file-twice): a Xet upload counts up to twice its size toward the staged bytes.
- [H-3522](../spec/formats/huggingface.md#h-3522--a-xet-download-of-a-remotes-file-that-is-not-stored-fails-while-the-fetch-outlasts-the-clients-retries): a Xet download of a remote's file not yet stored can fail.
- [H-3648](bastion.md#h-3648--a-xorb-served-during-its-files-fill-leaves-before-the-file-is-verified): a xorb a Bastion serves during its file's fill leaves before the file is verified.
- [H-3649](bastion.md#h-3649--a-xet-read-file-above-the-bastions-largest-object-is-read-from-the-main-installation-for-every-xorb): a Xet-read file above a Bastion's largest object is read from the main installation for every xorb.
- [H-3523](../spec/formats/huggingface.md#h-3523--a-local-models-gross-size-counts-an-unchanged-file-once-per-commit): the gross size counts an unchanged file once per commit.
- [H-3524](../spec/formats/huggingface.md#h-3524--parallel-lfs-parts-are-taken-one-at-a-time): parallel LFS parts are taken one at a time.
- [H-3636](../spec/formats/huggingface.md#h-3636--a-later-shard-of-a-xet-upload-cannot-read-a-xorb-an-earlier-shard-read): a later shard cannot read a xorb an earlier one read.
- [H-3637](../spec/formats/huggingface.md#h-3637--a-shard-whose-files-return-to-many-xorbs-in-turn-is-refused): a shard whose files return to many xorbs in turn is refused.
- [H-5017](../spec/formats/huggingface.md#h-5017--a-small-shard-can-make-a-replica-write-a-file-of-the-largest-size): a small shard can make a replica write a file of the largest size.
- [H-5061](#h-5061--a-models-listing-names-a-file-the-readers-grant-excludes): a model's listing names a file the reader's grant excludes.
- [H-3646](#h-3646--a-xet-upload-token-works-for-whoever-holds-it-until-it-expires): a Xet upload's token works for whoever holds it for up to 900 s.
- [H-4300](../spec/formats/huggingface.md#h-4300--load_dataset-sends-the-readers-token-to-datasets-server-and-quaders-host): the setup's
  `HF_TOKEN` reaches `datasets-server.` and Quader's host when `load_dataset` reads `main`; the guide's troubleshooting says so.
- [H-4301](../spec/formats/huggingface.md#h-4301--hf-datasets-parquet-sends-the-readers-quader-token-to-the-hubs-viewer): the setup's
  `HF_TOKEN` reaches the Hub's viewer when `hf datasets parquet` runs; the guide's troubleshooting says so.

### H-3518 · An upload URL works for whoever holds it until its session ends

Component: the upload grant of R-HF-028 (ADR-486). Subject: an uploader whose batch answer or URLs another sees, in a proxy's access log or a
log that keeps the batch's answer. Live since FC-13. A holder of an object's URL can send bytes into that object's session: bytes that
are not the object end in the SHA-256 check of the request that completes it, and a body of another length than its part at once; either
ends the session and fails the uploader's upload; a part already received is answered with its ETag and changes nothing. The holder cannot make other bytes stand under the `oid`, write another object,
read anything or commit. Bounded by the session's end (`session_max_age`, 20 h by default) and by the token: its revocation ends the grant.
What makes it real: logs that keep the batch's answer of a pipeline that others can read.

### H-3519 · A xorb link reads its range of a file for whoever holds it until it expires

Component: the download grant of a Xet download's links (R-HF-034). Subject: a reader whose links are seen by another. Live since FC-17. A link reads up to 65,544,000 bytes of the stored file for 3,600 s, without a credential; the grant names the token, so
its revocation ends the link at once, and the link reads only what that token may read. The same holds for every download grant
(H-2961 for Terraform). What makes it real: hf_xet's logs at a debug level that print the URLs [NV], kept where others read them.

### H-3646 · A Xet upload token works for whoever holds it until it expires

Component: the write token of R-HF-029 and the CAS write routes of R-HF-030. Subject: an uploader whose Xet token and `casUrl` another
sees: the token route's answer carries both in its body and its headers. Live since FC-15. For up to 900 s a holder acts as the uploader
on that one model: the session tag is the uploader's, so the holder's xorbs land in the uploader's session group and count toward the
uploader's `max_staged_bytes`, and a shard of the holder's reassembles files from the uploader's staged xorbs into the uploader's held
sessions. The holder cannot commit (the commit takes the Quader token, not the Xet token), read a stored byte back (the CAS write routes answer
none), reach another model or another upload's session, or make other bytes stand under a SHA-256: each file is checked against it
before it is held and again by the commit's `oid`. At worst the holder fills the uploader's staged bytes or makes the uploader's shard
fail. Bounded by the 900 s and by the Quader token: its revocation ends the Xet token within the token cache's bound. What makes it real:
a proxy that logs the token route's answer headers, or hf_xet's logs at a debug level that print the token [NV], kept where others
read them.

### H-3520 · A model ID's first segment names no owner

Component: the names of a local repository's models (R-HF-020, R-HF-022). Subject: a reader who trusts a model by its organisation's
name. Live since FC-12 built `create_repo`. In Quader the first segment of `{org}/{name}` is a name, not an account: whoever holds
`deploy` on the repository can create `google/{name}`, and the model's page shows the name as created. Only the repository's members
decide who writes; no rule ties a first segment to a principal. A model created without an organization is named `<account>/{name}`, so its name
tells the creator's account to every reader ([Q-SIG-2253](../spec/signatures.md#q-sig-2253--what-a-publisher-signed-what-an-upstream-states-and-a-packages-own-name-stay-for-every-reader)). What makes it real: a repository with many writers whose readers choose
a model by its organisation's name.

### H-4372 · A remote's commit hash is the upstream's word

Component: the content key of a version page (api-and-ui.md [Q-UI-2411](../spec/api-and-ui.md#q-ui-2411--a-version-page-reads-the-readme-from-another-copy-of-the-same-content),
ADR-803). Subject: a reader of a model or dataset that a remote and another repository hold under one commit hash. Live since CARD-COPY. A
remote stores a commit under the hash its upstream names and cannot check it against the files, so an upstream that names another
repository's commit makes the page of its copy, the oldest and without a stored card, show that repository's card, licence and task. The
card comes only from a repository whose wiki the reader may read, so nothing is shown the reader could not read; what is wrong is which
files the card describes. Cargo, npm and Ollama name content by a digest Quader computes or checks (Q-UI-2413). What makes it real: an
upstream other than the Hub that a person configured, which answers a commit hash it does not hold.

### H-5061 · A model's listing names a file the reader's grant excludes

Component: the listing of a commit, `paths-info` and the model info (R-HF-005). Subject: a reader whose grant holds a path pattern that
excludes files of a model, such as `**/*.pkl`. The pattern refuses the file's download and upload; the three answers still name the file,
the listing with its size and hash, to who may read the model. By the owner's rule a document lists all of a package to who may read it
([Q-HF-732](../spec/formats/huggingface.md#q-hf-732--a-commit-is-decided-on-every-file-it-changes-and-its-listing-is-not-filtered),
Q-AUTHZ-255). Live where a grant holds such a pattern. What makes it real: a file whose name or hash alone tells something.
