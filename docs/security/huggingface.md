# Hugging Face: uploads into local and virtual repositories, the Xet token and the upload grants

Status: specified, built in part: [R-HF-020 to R-HF-039](../spec/formats/huggingface.md#r-hf-020--the-class-local-models-commits-branches-and-tags)
(packages FC-11 to FC-20 of the formats completion plan). Built: the codecs of Xet's objects
([R-HF-032](../spec/formats/huggingface.md#r-hf-032--the-codecs-of-xets-objects)), the class local's read path (FC-11), its upload API
(FC-12): `create_repo`, `delete_repo`, preupload, the commit with its regular files and with LFS files the model stores, branches and tags;
the LFS batch, its transfers into upload sessions under the upload grant and the commit of an uploaded LFS file (FC-13); and the Xet
downloads of both classes ([R-HF-034](../spec/formats/huggingface.md#r-hf-034--a-stored-files-reconstruction), FC-16 and FC-17); the class
virtual with its writes on the deployment target and the shadowing check of the first create
([R-HF-035](../spec/formats/huggingface.md#r-hf-035--the-class-virtual), FC-18). The Xet
writes answer `501` to a caller who holds their action, `403` or `404` to one who does not, until FC-15. The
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

- A model the caller may not read answers 404 `RepoNotFound`, as a model that does not exist (R-AUTHZ-016). A remote answers 405 to every
  write.
- Through a virtual repository a write runs on its deployment target and is decided there, as if addressed there (R-REPO-021); without
  a target it answers 405 `no_deploy_target`. The virtual stays the addressed repository
  ([Q-HF-112](../spec/formats/huggingface.md#q-hf-112--a-write-through-a-virtual-runs-on-the-target-and-keeps-the-virtual-as-the-addressed-repository)):
  the LFS URLs, their upload grants and the Xet token's `casUrl` name the virtual, a token scope must name the target for the write (the
  lift of Q-AUTHZ-163 is a read's alone), and a Xet write session belongs to the target.
- The first create of a model ID that a remote member of a virtual repository serves needs `manage`: the shadowing check of R-REPO-048
  refuses a `deploy` holder with 403 `shadows_remote_package`, an undetermined check with 503 `shadow_check_unavailable`, and a `manage`
  holder's create writes the security event `repository.remote_package_shadowed` in the commit's transaction (R-HF-022). H-3617 closed on
  2026-12-14 with this check.

```mermaid
flowchart LR
  D[deploy holder] -->|create a model a remote member serves| S{shadowing check}
  M[manage holder] -->|the same create| S
  S -->|deploy alone| X[403 shadows_remote_package, nothing stored]
  S -->|manage| OK[first commit + repository.remote_package_shadowed, one transaction]
  S -->|undetermined, deploy alone| U[503 Retry-After]
```

- Through a virtual a read resolves a model to one member (R-HF-035); the Xet read token and its links read that member's file, so a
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
  client. Below `/v2/` it is refused, and an OCI registry token is refused on a CAS route.
- A write session's `casUrl` holds a random session ID, which grants nothing: the session is bound to the principal and the model of its
  first request, and another principal's request into it answers 404, as an unknown session.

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
- **Xet:** the shard's files are reassembled from the session's own xorbs alone, and each file's SHA-256 is compared with the shard's
  metadata extension and then with the commit's `oid`. The hashes a client names for xorbs and chunks are not checked; a wrong one spoils
  only the caller's own file, which its SHA-256 refuses (Q-HF-66).
- **The commit** takes an LFS file only from the caller's own assembled upload for that model or from a file a live commit of the model
  stores and the caller may read (Q-HF-75, Q-HF-65; built by FC-12 and FC-13): to anyone else the hash answers as unknown, so knowing a hash yields
  nothing and a commit is no test of what the model holds.
- **Untrusted input** is bounded before it is read: R-HF-038's table; a chunk's declared lengths before it is decompressed, its LZ4
  frame stopped at the first byte past them, a shard's counts never trusted beyond its bytes ([xet](../../internal/formats/huggingface/xet),
  R-HF-032); the staged bytes and open sessions per principal (R-STOR-117); fuzz targets over the NDJSON, xorb and shard readers
  (R-ARCH-028).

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

## What this does not cover

- [H-3516](../spec/formats/huggingface.md#h-3516--a-xet-upload-leaves-a-cache-directory-per-upload-in-the-client-and-an-interrupted-one-starts-again): a Xet upload leaves a cache directory per upload in the client.
- [H-3517](../spec/formats/huggingface.md#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs): a hf_xet that checks hashes would refuse the synthesized xorbs.
- [H-3521](../spec/formats/huggingface.md#h-3521--a-xet-upload-stages-a-file-twice): a Xet upload counts up to twice its size toward the staged bytes.
- [H-3522](../spec/formats/huggingface.md#h-3522--a-xet-download-of-a-remotes-file-that-is-not-stored-fails-while-the-fetch-outlasts-the-clients-retries): a Xet download of a remote's file not yet stored can fail.
- [H-3625](../spec/formats/huggingface.md#h-3625--a-xet-download-of-a-remotes-file-not-stored-fails-where-downloadonprobe-is-off): a Xet download of a remote's file not stored fails where `downloadOnProbe` is off.
- [H-3626](../spec/formats/huggingface.md#h-3626--a-file-above-the-xet-threshold-cannot-be-read-through-a-bastion): a file above the Xet threshold cannot be read through a Bastion.
- [H-3523](../spec/formats/huggingface.md#h-3523--a-local-models-gross-size-counts-an-unchanged-file-once-per-commit): the gross size counts an unchanged file once per commit.
- [H-3524](../spec/formats/huggingface.md#h-3524--parallel-lfs-parts-are-taken-one-at-a-time): parallel LFS parts are taken one at a time.
- [H-3618](../spec/formats/huggingface.md#h-3618--a-models-commits-that-hold-no-file-do-not-come-back-from-the-trash): a model's empty commits do not come back from the trash.
- [H-3619](../spec/formats/huggingface.md#h-3619--a-commit-stages-its-regular-files-twice): a commit stages its regular files twice.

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

### H-3520 · A model ID's first segment names no owner

Component: the names of a local repository's models (R-HF-020, R-HF-022). Subject: a reader who trusts a model by its organisation's
name. Live since FC-12 built `create_repo`. In Quader the first segment of `{org}/{name}` is a name, not an account: whoever holds
`deploy` on the repository can create `google/{name}`, and the model's page shows the name as created. Only the repository's members
decide who writes; no rule ties a first segment to a principal. What makes it real: a repository with many writers whose readers choose
a model by its organisation's name.

### H-3641 · A create on an undetermined shadowing check is not recorded

Component: `create_repo` (R-HF-022), the outcome table of R-REPO-048. Subject: a `manage` holder who creates a model while a remote member
of a virtual repository cannot be asked whether it serves the ID (its circuit open, a timeout, a 401 or 5xx of its upstream). R-REPO-048
asks the publish's audit event to record `shadowCheck: undetermined`; a create writes no `package.published` (its first commit holds no
file, R-HF-022), so the create proceeds and nothing says the check was not decided. Live since FC-18. The create itself is audited by its
write decision and its claim; what is missing is only the mark that the remote was not asked. What makes it real: an auditor who looks
for creates that may shadow a remote's model and trusts the absence of `repository.remote_package_shadowed`.
