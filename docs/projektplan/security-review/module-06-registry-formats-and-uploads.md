# Security review · module 6: Registry formats and uploads

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time. The module reached the bound of four rounds while its last reviewer still named unread parts: they stand
under [Not reviewed](#not-reviewed).

## Scope

Scope: `internal/formats/{oci,ollama,huggingface,helm,chartarchive}`, `internal/formatdata/{oci,ollama}`,
`internal/api/registry`, `internal/uploads`, the top level of `internal/formats` and `internal/formathost` as these formats use
them; `docs/security/{oci-*,upload-sessions,huggingface,ollama-content}.md`.
Focus: authorization on every route, cross-repository blob mount and blob existence per repository, catalog and referrers;
upload sessions (id entropy, binding to principal and repository, offsets, size limits, digest verified against the bytes,
clean-up, quota); manifests (size, media type confusion, referenced blobs, tag rules, digest and name parsing reaching a storage
key); remote mode (trust in the upstream's `Www-Authenticate` realm, the client's `Authorization` forwarded upstream, redirects
with credentials, digest of pulled content, cache poisoning through a virtual repository); Hugging Face (gated models, LFS and
xet pointers, resolve URLs, paths inside a repository); Helm (archive parsing, index generation from chart metadata, YAML);
unbounded reads.

## Findings

4 Medium · 9 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-010](#sr-010) | Medium | Confirmed | LFS batch mints one signed URL per part with no bound on the parts of a whole batch |
| [SR-011](#sr-011) | Medium | Confirmed | An Ollama model list is read, parsed and kept once per child entry, with no bound on repeats or on the closure |
| [SR-012](#sr-012) | Medium | Confirmed | A Hub upstream's documents are bounded in bytes only and decoded whole, the model info again on every read |
| [SR-013](#sr-013) | Medium | Confirmed | The raw files view serves an OCI manifest or blob by digest that the endpoint's exposure rules hide |
| [SR-097](#sr-097) | Low | Confirmed | A Xet shard may name one small xorb without limit, so kilobytes make a replica decode gigabytes |
| [SR-098](#sr-098) | Low | Confirmed | Deleting a whole Hugging Face model through the Hub's delete route asks no package ownership |
| [SR-099](#sr-099) | Low | Suspicion | A blob mount and a virtual push's link never ask the endpoint's digest exposure of the source |
| [SR-100](#sr-100) | Low | Confirmed | Ollama's mount and its bodyless digest answer are not held to the registry token's grant |
| [SR-101](#sr-101) | Low | Confirmed | A Xet reconstruction builds a term and a signed link per xorb of the size an upstream's listing declares |
| [SR-102](#sr-102) | Low | Confirmed | A chart copied out of a remote is listed in a local repository with the upstream index's claims |
| [SR-103](#sr-103) | Low | Confirmed | The xorb sessions of one Xet upload pass the open-session cap unbounded and are counted under the repository lock |
| [SR-104](#sr-104) | Low | Confirmed | A Hub commit scans its whole listing for every deletedFolder line, up to billions of path comparisons per request |
| [SR-105](#sr-105) | Low | Confirmed | A Quay level cursor with a negative skip panics the catalogue handler |
| [SR-272](#sr-272) | Info | Suspicion | A Hugging Face commit and a commit's file listing are decided on the model's document path, not on each file's path |

<a id="sr-010"></a>

### SR-010: LFS batch mints one signed URL per part with no bound on the parts of a whole batch

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (the handler, the bounds of the body and of a session, and the loop were read; the
  memory a replica really reaches was not measured, no test was run)
- **Fixed:** 2026-12-24, by the change "asking where to upload a large model's files no longer takes a replica's memory"
  (package SRF-LFS-1; R-HF-027, R-HF-038, Q-HF-187). One batch gets the addresses of at most 100,000 parts, and an object past
  them its own 413; each object is signed and written in its turn, with the memory of the largest one charged first; an object
  named twice is offered once. The bound is not the 20,000 parts proposed below, because a real batch of 256 files of 5 GB needs
  about 76,500 upload addresses (the builder's count). Measured by the builder: 100 objects of 150 GiB took 2.7 s and 1,105 MiB
  of heap, now 0.38 s and 9 MiB, with 90 of them refused. The old worst case of 1,000 objects, about 27 s and 11 GiB, is
  derived. The clients were read, not run.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/lfs.go:154` (`lfsBatch`), `internal/formats/huggingface/lfs.go:272`
  (`batch.entry`), `internal/formats/huggingface/lfs.go:75` (`partCount`), `internal/formats/huggingface/lfs.go:29`
  (`maxBatchObjects`)
- **Description:** `POST <model>.git/info/lfs/objects/batch` takes up to 1,000 objects in at most 1 MiB of body.
  An object is an oid and a size; `objectSum` only asks for a size of zero or more, and a batch may name one
  oid many times. For every object above one part `batch.entry` asks `Uploads().PartSize` (which admits any
  declared size up to the session bound, `storage.uploads.max_size`, 150 GiB by default, and at most 10,000
  parts) and then loops over every part and calls `UploadGrants().URL` for it. Each call is one HMAC and one
  URL of roughly 250 to 350 bytes, kept in `upload.Header`. Nothing sums the parts of the batch: 1,000 objects
  of about 150 GiB each are about 9,600 parts each, so one request of about 100 KB makes about ten million
  signed URLs, several GiB in the answer's map, and `json.Marshal` then copies the whole answer once more. No
  work memory is charged (`workmem.Charge`) and the answer is not streamed. The table of bounds in the format's
  spec (R-HF-038) names "1,000 objects, 1 MiB of body" only.
- **Trigger condition:** any caller who holds `deploy` on one model or dataset of a local Hugging Face
  repository (or of a virtual one with a deploy target), with one request. It needs no upload of a byte. A
  repository upload limit (`storage.maxUploadSize`) below the default lowers the count per object; none is set
  by default (H-156).
- **Impact:** memory exhaustion of the replica that answers (several GiB per request, a few parallel requests
  end it with an out-of-memory kill), and CPU for millions of HMACs. Every repository on that replica is hit.
- **Fix recommendation:** bound the parts of one batch, and charge what is built. Sketch:
  ```go
  const maxBatchParts = 20_000 // two files at the 10,000 parts of one session
  ...
  if n := partCount(e.Size, chunk); e.Size > chunk {
      if b.parts += n; b.parts > maxBatchParts {
          return lfsEntry{OID: oid, Size: e.Size,
              Error: &lfsError{Code: 413, Message: "too many parts in one batch"}}, nil
      }
  ```
  Also refuse a second entry of the same oid in one batch, and charge the answer's size to `workmem` before the
  loop. A larger change with the same effect: sign one URL per object whose part number is a signed range, so
  that an object costs one HMAC whatever its size.
- **Regression test:** unit test in `internal/formats/huggingface`: a fake `Uploads()` whose `PartSize` answers a
  chunk of 1 byte, a batch of three objects of 10,000 bytes each; assert that the answer holds at most the cap
  of URLs, that the objects past it carry an error entry, and that a batch naming one oid twice answers the
  second as an error. Bytes of input, milliseconds.
- **Dependencies:** H-156 (no quota by default); R-HF-038

<a id="sr-011"></a>

### SR-011: An Ollama model list is read, parsed and kept once per child entry, with no bound on repeats or on the closure

- **Severity / CWE:** Medium / CWE-770 (CWE-400)
- **Status:** Confirmed (the route, the parser's bounds, the read of the children, the reference check before and
  inside the transaction, the rows written and the virtual push's link were read); the sizes are derived from the
  bounds, the memory a replica really reaches and the deadline that ends such a request were not measured
- **Fixed:** 2026-12-23, by the change "pushing a model list reads every model it names once, however often the list names it"
  (package SRF-OLLAMA-1; R-OLL-004, R-OLL-009, Q-OLL-82, Q-OLL-83, Q-OLL-84). A list names at most 4,095 different models, and
  its models at most 100,000 files (400 `MANIFEST_INVALID`) and 64 MiB of manifests (413); one digest with two sizes is refused
  with 400, and a replica without room answers 503 after 2 s. The tests run with lowered bounds; no Ollama client was run with a
  list that repeats a model. What stays, each a follow-up of the plan: H-4882, one push still writes about 600,000 rows in one
  transaction (derived; SRF-OLLREFS-1), and H-4883, a document of very many small values takes more memory than it is charged
  (SRF-PARSECHARGE-1).
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/ollama/handlers_manifest.go:389` (`readChildren`),
  `internal/formats/ollama/handlers_manifest.go:425` (`checkReferences`),
  `internal/formats/ollama/handlers_manifest.go:175` (`handleManifestPut`),
  `internal/formats/ollama/manifest.go:40` (`MaxDescriptors`), `internal/formats/ollama/manifest.go:208`
  (`readList`), `internal/formats/ollama/hooks.go:204` and `:209` (`putManifest`),
  `internal/formats/ollama/virtual.go:346` (`linkFromMembers`), `internal/formats/ollama/copy.go:25`
  (`maxClosureManifests`, the contrast)
- **Description:** a pushed model list may name up to `MaxDescriptors` children (10,000 today; 1,024 when the
  earlier report was written) in at most 4 MiB. `readList` appends every entry and does not refuse a digest it
  has already seen. `readChildren` then, for each entry, reads the child's blob from the store (stat, open, up
  to 4 MiB), parses it and appends the parsed manifest; a digest named n times is read and parsed n times, and
  every result stays in memory until the request ends. A child may itself name 10,000 layers; its layers need
  not exist for it to be read and parsed. Nothing bounds the closure (children times layers), and nothing is
  charged to work memory (no use of `workmem` in the package). After the read, `checkReferences` builds one
  wanted path per child entry plus one per blob of every child (deduplicated within one child only) and hands
  the whole array to `ExistingItems`; it runs once before the transaction and again inside it, where the rows
  stay locked. `putManifest` then calls `PutManifest` once per child entry under the package lock. On a virtual
  repository `linkFromMembers` runs `readChildren` a second time and collects every child's blobs into one
  slice. A copy of a tag is capped at 4,096 manifests (`maxClosureManifests`); a push is not.
  Derived cost of one request: a stored child of about 1.1 MiB that names 10,000 layers and a list of about
  1 MiB that names that child 10,000 times make 10,000 object reads (about 10 GiB of store I/O), 10,000 parses
  and 10,000 retained manifests of 10,000 descriptors each (on the order of 10 GB of heap); with distinct
  layers the wanted array reaches 10^8 paths before the query.
- **Trigger condition:** any caller who holds `deploy` on one model name of a local Ollama repository (or of a
  virtual one with a local deploy target): one blob upload of about 1 MiB, then one manifest PUT of about 1 MiB.
  Default configuration. The registry token's grant and the ownership of the name are asked before the body is
  read, so a caller without `deploy` on the name does not reach it.
- **Impact:** memory exhaustion of the replica that answers (out-of-memory kill, every repository on it is
  hit), store and database load, and a package lock held while 10,000 rows are written twice over.
- **Fix recommendation:** refuse a repeated child digest where the list is parsed, read each distinct child
  once, and bound the closure the way the copy does. Sketch:
  ```go
  // readList
  if _, dup := seen[d.Digest]; dup {
      return invalid("a model list names one child twice")
  }
  // readChildren
  if total += len(child.Blobs()); total > maxClosureBlobs { // order of maxClosureManifests
      return nil, tooLarge("a model list's children name too many blobs")
  }
  ```
  Charge the parsed children to `workmem`, deduplicate `wants` across children in `checkReferences`, and write
  one manifest row per distinct child in `putManifest`. Let `linkFromMembers` reuse the children already read.
- **Regression test:** unit test in `internal/formats/ollama`: a reader that counts its calls and answers one
  tiny child; a list that names the child's digest three times must be refused at `Parse`, and a list of three
  distinct children whose blob count passes a lowered cap must be refused before `checkReferences` runs.
  Bytes of input, milliseconds.
- **Dependencies:** same class and the same kind of fix as
  [SR-010](#sr-010); R-OLL-004, Q-OLL-71
  (they state the bound of one document only), Q-OLL-61 (the copy's cap). First reported as SEC-029.

<a id="sr-012"></a>

### SR-012: A Hub upstream's documents are bounded in bytes only and decoded whole, the model info again on every read

- **Severity / CWE:** Medium / CWE-770 (CWE-400)
- **Status:** Confirmed for the missing bound (every path below read from the fetch to the decode). Not verified:
  the heap one decode reaches (derived from Go's value sizes, not measured), and whether a memory limit of the
  process ends the request before the replica is killed.
- **Fixed:** 2026-12-24, by the change "reading a Hugging Face model's page no longer costs a remote many times the size of the
  upstream's answer" (package SRF-HFDOC-1; R-HF-004, R-HF-005, R-HF-008, R-HF-016, R-ARCH-005, R-ARCH-028, Q-HF-188, Q-HF-189).
  A model's info holds at most 1,000,000 values, at the fill and at every read; the refs and a page of a listing are read entry
  by entry, and the entry past the bound is refused before it is decoded. What a reader keeps is charged to the replica's
  memory. The Xet members leave an info in one copy of its text, so it keeps the upstream's order and its `ETag` changes once.
  Measured by the builder: an info of 1 MB of empty values allocated 55.7 MB and allocates 1.06 MB now, a page of empty objects
  of 1 MB 221 MB and 13 KB; a real info of 1.56 MB holds 57,022 values. That no client depends on the order was read, not run.
  SRF-HFTREE-1 charges the answer of the `tree` route and collects the refs in one pass. A stored document read
  outside a fill is charged too since SRF-FILLCHARGE-1 (Q-ARCH-192340, chain 84).
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/handlers.go:237` (`withoutXet`, called by `modelInfo` at `:178`),
  `internal/formats/huggingface/handlers.go:284` (the refs route, `parseRefs`),
  `internal/formats/huggingface/remote.go:108` (`PrepareFill`), `:241` (`infoCommit`), `:268` (`parseRefs`),
  `internal/formats/huggingface/listing.go:136` (`pageBody.Read`), `:157` (`convertPage`),
  `internal/formats/huggingface/catalogue.go:223`, `internal/formats/huggingface/format.go:89` (`MaxDocumentBytes`)
- **Description:** A document of a Hugging Face upstream (model info, refs, one page of a tree listing) has one
  bound: 16 MiB of bytes (`MaxDocumentBytes`, R-HF-016). Nothing bounds what the bytes decode to. No path of the
  package calls `untrusted.CheckJSON`, and none charges the work memory for a decode (`workmem.Charge` stands in
  `xet_write.go` only); the OCI manifest parser (`parseCharged`) and the Helm index reader
  (`index.ReadCost`) do both for the same kind of input.
  - `withoutXet` decodes the stored model info into `any` with `json.Decoder`, walks it and marshals it again. It
    runs on every `GET api/models/{id}` and `.../revision/{rev}` of a remote, from the stored document, with no
    contact to the upstream. A 16 MiB document of very small values (empty arrays or objects) decodes to several
    hundred MiB of heap: about 16 bytes of interface plus a 24 to 48 byte allocation per 3 bytes of input.
    The fill accepts such a document as long as it names a `sha` (`infoCommit`).
  - `convertPage` unmarshals a whole page into `[]upstreamEntry` before the first entry is checked; the bounds of
    the listing (100,000 entries, 64 MiB, 1,000 pages) count after the decode. A page that fails the entry check
    answers 502 and is not kept, so every request for it fetches and decodes it again.
  - `parseRefs` unmarshals the refs and compares the count with `maxRefs` (10,000) only afterwards; the refs route
    and the catalogue read call it per request.
- **Trigger condition:** An upstream that answers with such a document: a hostile or compromised Hub endpoint, or a
  remote repository whose configurer points it at a server of their own. After one fill, any principal who may read
  the model (anonymous for a public repository) repeats the decode with a plain metadata request; concurrent
  requests multiply it. Default configuration; no further setting is needed.
- **Impact:** Memory exhaustion of a replica (hundreds of MiB per request for a 16 MiB stored document, outside
  the work-memory accounting), repeatable by readers without the upstream's help once the model info is stored.
- **Fix recommendation:** Bound the document before it is decoded and do the stripping once:
  - call `untrusted.CheckJSON` (as `detectSignatures` of OCI does) in `PrepareFill` and in `pageBody.Read` before
    any `json.Unmarshal`, with a member budget well below the package default of 2,000,000 (`limits.go:63`);
  - strip `xetHash` at the fill and store the stripped document, or strip with a token stream
    (`json.Decoder.Token`) that copies through, so a read serves stored bytes;
  - decode a tree page entry by entry (`Decoder.More`), refusing at entry 100,001 before allocating the rest;
  - charge `workmem` for what remains, as `helm/remote.go:191` does.
  ```go
  if err := untrusted.CheckJSON(doc, untrusted.Limits{JSONMembers: maxInfoMembers, JSONDepth: 64}); err != nil {
      return upstreamBroken("a model info beyond the format's bounds")
  }
  ```
- **Regression test:** `internal/formats/huggingface`, unit: with the member bound lowered to 100, a model info of
  200 empty arrays is refused by `PrepareFill`, a refs document of 200 branches likewise, and `convertPage` of a
  page of 200 empty objects fails without allocating 200 entries (`testing.AllocsPerRun`). Bytes, milliseconds.
- **Dependencies:** same class and the same missing accounting as
  [SR-010](#sr-010) and
  [SR-101](#sr-101);
  R-HF-016, R-HF-008, R-HF-005; H-4372 (the upstream's word) covers the content, not the cost.

<a id="sr-013"></a>

### SR-013: The raw files view serves an OCI manifest or blob by digest that the endpoint's exposure rules hide

- **Severity / CWE:** Medium / CWE-863
- **Status:** Confirmed by reading the whole road of `/files/` (decision, item lookup, the format's serve-time
  check) against the registry routes. Not verified: a request was not run; the items operations of the management
  API, which R-EP-014 says decide "the same way", were not traced (another module's handlers).
- **Fixed:** 2026-12-23, by the change "the raw files and the file browser hide what an endpoint's rules or a global name claim
  hide from a package client" (package SRF-FILES-1; R-EP-014, R-OCI-057, R-REPO-023, R-REPO-005, R-CUR-015, Q-EP-119,
  Q-REPO-738, Q-REPO-739, Q-ARCH-1577). On an endpoint with exposure rules the manifests and layers of a hidden version answer
  404 under `/files/` and through the management API, as the registry does (`edge.ExposureOf`, the optional contract interface
  `PathExposer`, `keptFrom` of `internal/files/kept.go`). Not examined, and the plan's follow-up SRF-FILESDOCS-1: the stored
  upstream documents of the other formats under `/files/` on an endpoint with rules. A pinned remote's package page holds a
  file's content back, which fails closed and stays.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/oci/servecheck.go:17` (`ServeCheck`), `internal/formats/oci/paths.go:66`
  (`Classify`), `internal/files/download.go:49` (`Service.Stat`) and `:129`, `internal/files/files.go:288`
  (`coordinate`), `internal/files/children.go:161` (`allowedPaths`), `internal/authz/exposure.go:283`
  (`compiledRule.evaluate`); the question that is missing: `internal/formats/oci/exposure.go:300` (`hiddenDigest`)
- **Description:** R-OCI-057 exposes a digest (a manifest by digest, a blob, a referrer) on an endpoint with
  exposure rules only when an exposed tag reaches it; Q-OCI-319 chose this over "digests unchecked" because
  R-EP-018 requires that what a document does not list is not downloadable (H-642, closed by it). The registry
  routes ask it after the decision point: `hiddenDigest` / `hiddenReference` in `handlers_blob.go:38`,
  `handlers_manifest.go:169`, `handlers_referrers.go:91`, `remote_handlers.go:162`, `:330`, `:647` and
  `virtual_read.go:308`, `:583`. The raw view does not:
  - `Stat` decides `read` on the coordinate the format's `Classify` gives the path. For `<name>/_manifests/<d>`
    and `<name>/_blobs/<d>` that is the package alone, with no version (only `_tags/<tag>` carries one).
  - `evaluate` runs the version, range and pre-release stages only `if it.version != ""`. A path of an exposed
    name without a version therefore passes the ceiling, whichever tags the rule admits.
  - `ServeCheck` is the format's one say on this road. Its signature carries no request and no endpoint, its
    comment says "A blob needs no check", and for a manifest it asks only whether the manifest's row exists.
  - A folder listing decides each entry the same way (`allowedPaths` with the per-entry class), so
    `<name>/_manifests/` lists the digests of every manifest of the name, those of hidden tags included.
  The same holds for the weaker sibling `manifestUndelivered` (`internal/formats/oci/delivery.go:23`): delivery
  rules of a manifest by digest are asked on the registry routes only (for blobs this is documented, H-1724).
- **Trigger condition:** An endpoint with exposure rules that admit an image name of an OCI repository but narrow
  its tags (`versions`, `range` or `prereleases`), and with the family `files` switched on (off by default on a
  further endpoint, R-EP-005). A caller the endpoint admits who holds `read` on the name. No special request
  shape: a folder read below the name, then a read of a listed path.
- **Impact:** The caller lists the manifest digests of the tags the endpoint hides, reads those manifests and
  then their configs and layers by digest: the full content of the versions the endpoint was set up to withhold
  (for example unreleased or pre-release images on a partner endpoint). Tag names of hidden versions stay hidden.
- **Fix recommendation:** Let the format answer exposure on the raw road as well. Either pass the endpoint's
  exposure view to the serve-time check and to the listing filter, or refuse the layout's digest folders on an
  endpoint with rules:
  ```go
  // formats: a format whose digests are exposed by reach implements this; files.Service asks it in Stat
  // and per listed entry when the request's endpoint has rules.
  type RawExposure interface {
      RawHidden(ctx context.Context, h Host, repo RepoRef, ep Endpoint, path string) (bool, error)
  }
  // oci: _manifests/<d> and _blobs/<d> -> !reach(name).has(d); attachment tags as hiddenTag does.
  ```
  The items operations of the management API need the same question if they reach the same paths.
- **Regression test:** `test/integration/files` (or a unit test of `internal/files` with a fake exposure view and
  the OCI format): push `app:1.0` and `app:2.0` with distinct one-byte layers, a rule that admits `app` with the
  range `<2.0`; on that endpoint `Stat` of `app/_manifests/<digest of 2.0>` and of its layer must answer 404, and
  the listing of `app/_manifests/` must hold one entry. Bytes of data, milliseconds.
- **Dependencies:** [SR-099](#sr-099) (the same missing question on another road; one helper can serve both); R-OCI-057,
  Q-OCI-319,
  R-EP-014, R-EP-018, H-642, H-3341, H-1724

<a id="sr-097"></a>

### SR-097: A Xet shard may name one small xorb without limit, so kilobytes make a replica decode gigabytes

- **Severity / CWE:** Low / CWE-409
- **Status:** Confirmed for the missing bound (the shard reader, the segment check, the xorb cache and the reload
  budget were read); the cost per request was derived from the constants, not measured
- **Documented:** 2026-12-25, as the gap H-5017 of [huggingface.md](../../spec/formats/huggingface.md), with the change of
  SR-101 (package SRL-HFBOUNDS-1). No code was changed, so the finding is not counted as fixed. A real client sends a file of
  one repeated chunk in exactly this form, and Quader cannot tell it apart before it has hashed the file. The gap says who can
  do it, what it costs and what bounds it outside Quader; the security page's sentence is corrected.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/xet_write.go:192` (`xetUpload.shard`),
  `internal/formats/huggingface/xet_write.go:274` (`reassemble`), `internal/formats/huggingface/xet_write.go:372`
  (`xorbCache.writeFile`), `internal/formats/huggingface/xet_write.go:386` (`xorbCache.get`),
  `internal/formats/huggingface/xet_write.go:48` (`xorbReloads`), `internal/formats/huggingface/xet/shard.go:164`
  (`checkSegment`), `internal/formats/huggingface/xet/xorb.go:120` (`WriteSegment`)
- **Description:** a file of a shard is a list of segments of 48 bytes, each a xorb, a chunk range and the bytes
  the range decodes to. `checkSegment` bounds one segment (at most `MaxXorbBytes`, 64 MiB) and nothing bounds how
  often a file names the same xorb and range. The budget `xorbReloads` counts only a xorb that is read again
  from its session; a segment whose xorb is among the four spooled ones costs no reload (`xorbCache.get`), so
  H-3637's bound does not apply. A chunk of 128 KiB of one repeated byte is a few hundred bytes of LZ4, so a
  xorb of some hundred KB decodes to 64 MiB, and a shard of about 115 KB that names it 2,400 times describes a
  file of 150 GiB. `Hold` refuses the file only above `storage.uploads.max_size`. Every byte is decoded, hashed
  and written to the object store before the file's SHA-256 is compared, so the caller needs no file whose hash
  it knows: the request ends with 400 after the whole work. The staged-bytes bound (`admitStaged`) is asked when
  a session starts, not while it grows. `docs/security/huggingface.md` says that a few bytes of shard cannot
  make the reassembly read gigabytes; that holds for the reloads only.
- **Trigger condition:** a caller who holds `deploy` on one model of a local Hugging Face repository and so gets
  a Xet write token; one xorb upload of some hundred KB and one shard of about 100 KB. Repeatable, and several
  shards run side by side.
- **Impact:** an amplification of about 10^5 to 1 from request bytes to CPU, object-store writes and staged
  bytes on one replica, bounded per request by the session bound (150 GiB by default) and in time by the
  request's own deadline. No data is disclosed and nothing wrong is stored.
- **Fix recommendation:** bound what a file decodes to against what its xorbs hold: count for each file the
  decoded bytes of its distinct (xorb, range) pairs and refuse a shard whose file is larger than a small factor
  of that sum (hf_xet repeats content, but a real file does not repeat one xorb thousands of times), or give
  one shard a budget of decoded bytes per byte of xorb uploaded in the session. Ask `admitStaged` again as the
  held session grows.
- **Regression test:** unit test in `internal/formats/huggingface` with the bounds lowered: one xorb of two
  chunks, a shard whose file names it 1,000 times; assert 400 before the fake session received more than the
  factor times the xorb's decoded size. Kilobytes, milliseconds.
- **Dependencies:** [SR-010](#sr-010) (the
  same class: work that the count of entries does not bound); H-3637; H-590

<a id="sr-098"></a>

### SR-098: Deleting a whole Hugging Face model through the Hub's delete route asks no package ownership

- **Severity / CWE:** Low / CWE-862
- **Status:** Confirmed at the code (the route's handler, the writer's `DeleteItems`, `items.Store.RemoveIn` and
  the sibling handlers were read). Not verified: the answer of `Ownership.EnforceTx` for a delete in every
  setting; it is taken to refuse a non-owner as it does for the OCI and Helm deletes
- **Fixed:** 2026-12-23, with SR-046, by the change "copying or uploading a file into a package version that others own is
  refused, as publishing it is" (package SRF-OWN-1).
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/repos.go:161` (`repoDelete`); compare
  `internal/formats/huggingface/refs_write.go:94`, `internal/formats/helm/handlers_local.go:420`,
  `internal/formats/oci/handlers_delete.go` (`deleteItem`), `internal/formathost/hooks.go:480`
  (`FilesSeam.CheckRemoval`)
- **Description:** `DELETE api/repos/delete` decides `delete` on the model (`authorizeModel`), then opens a write
  with `EnsureLocked` and `DeleteItems` of the model's folder and removes its commits. It never calls
  `pw.Claim`. Every other removal of the scope asks the ownership of the package in the same transaction: the
  OCI delete, the Helm delete, the Hub format's own branch and tag delete, and the generic `/files/` delete
  through `CheckRemoval`. `RemoveIn`, which `DeleteItems` reaches, asks only the per-file `delete` decision.
- **Trigger condition:** a local Hugging Face repository whose package ownership is enforced
  (`packageOwnership: enforce`, not this format's default) or a CI grant with `ownership: bind_project`; a
  caller who holds `delete` there and does not own the model.
- **Impact:** a non-owner removes another owner's whole model (into the trash while the trash is on), where the
  same caller's delete of one tag of it, or of its files through `/files/`, is refused. Integrity and
  availability of one package; no disclosure.
- **Fix recommendation:** claim in the transaction, as the tag delete does:
  ```go
  if _, _, err := pw.EnsureLocked(ctx, repo, id, id); err != nil { return err }
  if err := pw.Claim(ctx, modelTarget(id, formats.ActionDelete), formats.OwnershipWrite{}); err != nil { return err }
  ```
- **Regression test:** unit test in `internal/formats/huggingface` with a fake `PackageWriter` whose `Claim`
  refuses: assert 403 and that `DeleteItems` was not called. No payload.
- **Dependencies:** R-AUTHZ-018; H-662 (the same rule's known gap on OCI uploads, a different path)

<a id="sr-099"></a>

### SR-099: A blob mount and a virtual push's link never ask the endpoint's digest exposure of the source

- **Severity / CWE:** Low / CWE-863
- **Status:** Suspicion. Verified: `linkSource` builds the source request with the endpoint's name and no
  exposure view, `ServeCheck` asks no exposure, and every direct read of a digest calls `hiddenDigest` after
  `Authorize`. Not verified: how the exposure ceiling of `internal/authz` decides a blob path without a version
  (if it already refuses every unexposed blob path, the mount is refused there and this is no flaw)
- **Documented:** 2026-12-25, in the table of [oci-uploads.md](../../security/oci-uploads.md), with the change of SR-100
  (package SRL-MOUNT-1). The finding does not hold: an endpoint with exposure rules refuses every write as read-only before the
  link is asked. The row says so, and that a change which lets such an endpoint take writes must ask the exposure of the source
  there. No code was changed, so the finding is not counted as fixed.
- **Module:** Registry formats and uploads
- **Location:** `internal/formathost/ingest.go:233` (`linkSource`), `internal/formathost/ingest.go:325`
  (`linkable`), `internal/formats/oci/handlers_mount.go:46` (`handleMount`),
  `internal/formats/oci/virtual_write.go:189` (`linkItem`); the check the readers run:
  `internal/formats/oci/exposure.go:300` (`hiddenDigest`), `internal/formats/oci/handlers_blob.go:38`
- **Description:** an endpoint may expose only some tags of an image (R-OCI-057). The decision point decides
  names and tags; a digest is decided by the format, which serves a blob or a manifest by digest only when an
  exposed tag reaches it (`hiddenDigest`). The mount's source read runs through the host: it decides `read` on
  the source path as the caller and asks the format's `ServeCheck`, but the request it builds for the source
  carries `EndpointFacts{Name: ...}` alone, and no step asks whether the digest is exposed on this endpoint.
- **Trigger condition:** an endpoint with exposure rules that expose a part of an image's tags; a caller with
  `read` on that repository through the endpoint and `deploy` on some name the same endpoint exposes for
  writing; the caller knows the digest of a layer or a config that no exposed tag reaches. The caller then
  mounts it under its own name and pulls it there.
- **Impact:** content the endpoint was set up not to serve is read through it. It needs the digest (not
  guessable, but digests travel in build logs and SBOMs) and a writable name on the same endpoint, so the reach
  is narrow.
- **Fix recommendation:** let the format answer for the source as it does for a read: a hook of the link (for
  example `SourceExposed(ctx, srq, path) (bool, error)`) that the host calls with the endpoint's exposure view
  of the source repository, and a refusal as a source that is not there (the mount's 202).
- **Regression test:** unit test in `internal/formats/oci` with a fake host whose exposure view hides the digest:
  the mount answers 202 with a session and links nothing; with the digest exposed it answers 201.
- **Dependencies:** R-OCI-057; H-661

<a id="sr-100"></a>

### SR-100: Ollama's mount and its bodyless digest answer are not held to the registry token's grant

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed (the wiring of the enforcer, both mount functions of the enforcer, the route table of the
  Ollama format and both handlers were read); no request was run
- **Fixed:** 2026-12-25, by the change "a registry token for one Ollama model can no longer take over a layer of another model
  it does not cover" (package SRL-MOUNT-1; R-OLL-008, R-OCI-012, Q-OCI-920). The registry root holds one reader of `from` for
  each route that takes a mount and drops `mount` and `from` of a request whose token may not pull the source; the client gets
  an ordinary upload. Unit tests and the mount cases of the integration area `ollamalocal` hold it. A real client pushed a
  derived model in the builder's run, and the mount of its base's layer answered `201`.
- **Module:** Registry formats and uploads
- **Location:** `internal/api/registry/enforce.go:365` (`withoutUnreadableMount`),
  `internal/api/registry/enforce.go:323` (`mountScope`), `internal/api/registry/enforce.go:552`
  (`BoundRegistryRoutes`), `internal/app/wire_registry.go:65` (`MountRoute`, `MountSource`),
  `internal/formats/ollama/push.go:248` (`handleMount`), `internal/formats/ollama/push.go:172` (`handleHeld`),
  `internal/formats/ollama/push.go:202` (`linkBlob`)
- **Description:** a registry token is a ceiling: a request under `/v2/` may do what its grant names and no more
  (Q-OCI-102). For a mount the enforcer therefore asks `pull` on the source name and drops the mount when the
  grant lacks it. That check is single-valued: `MountRoute` is `oci.upload.start` and `MountSource` is the OCI
  format's, and both `mountScope` and `withoutUnreadableMount` return at once for any other route. Ollama's
  routes are put behind the same enforcer by `BoundRegistryRoutes`, and its upload start
  (`POST /v2/<namespace>/<model>/blobs/uploads/`) takes `mount` and `from` as well, so `decide` asks only
  `push` on the target name. `handleMount` then links the blob of the other name of the same repository, and
  `handleHeld` answers 201 for a digest when the name holds it and 202 otherwise; both are decided on the
  principal's permissions through the format host, never on the token's grant. A token narrowed to
  `repository:<a>:push` thus copies a blob out of `<b>` (which its grant does not name) into `<a>`, and a
  push-only token learns whether its own name holds a digest. The principal behind the token may read both, so
  nothing leaves the principal's reach; what is lost is the narrowing of the token.
- **Trigger condition:** a holder of a registry token for an Ollama repository whose grant is narrower than the
  principal's permissions (push on one name, or push without pull), with one upload start that names a source,
  or one bodyless upload of a digest.
- **Impact:** a leaked or delegated narrow token reaches content its grant excludes: after the mount it can
  read the blob under the name it may push to if it also holds pull there, and the 201 or 202 answers a
  question a push-only grant should not get. Bounded by the principal's own read permission.
- **Fix recommendation:** make the mount source a property of the route, not of the enforcer. Sketch:
  ```go
  type Options struct {
      MountSources map[string]MountSourceFunc // route name to source resolver
  }
  ```
  with an Ollama resolver that folds `from` to the model name of the bound repository; and in `handleHeld` ask
  `Enforcer.Also(r, target, Pull)` (or carry the grant's pull in the request) before a 201 is given.
- **Regression test:** `internal/api/registry`, in the walk that tests the OCI mount: a token whose grant is
  `push` on one Ollama name and nothing on a second; an upload start with `mount` and `from` of the second name
  must answer 202 with a new session, not 201. A second case: a push-only token and a bodyless digest of a blob
  the name holds must answer 202. Bytes, milliseconds.
- **Dependencies:** Q-OCI-102, R-OCI-006; H-661 (the timing of a mount's answers, OCI only). Shares the place of
  the fix with [SR-099](#sr-099).
  First reported as SEC-030.

<a id="sr-101"></a>

### SR-101: A Xet reconstruction builds a term and a signed link per xorb of the size an upstream's listing declares

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound (the handler, `reconstruct`, the listing's size reader, the limit
  check and the validation of the limit were read). Not verified: which role may set a remote's limit to null,
  and the memory a replica reaches; no test was run
- **Fixed:** 2026-12-25, by the change "a download or a commit on a Hugging Face repository can no longer exhaust a replica's
  memory or processor" (package SRL-HFBOUNDS-1; R-HF-034, Q-HF-730). An answer names at most 16,384 xorbs, about 1 TB of a file;
  a wider request is `413`, decided before the first term is built, and 2 KiB for each xorb are charged to the replica's memory
  guard. A range within the bound is served for a file of any size. A unit test holds it.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/xet_read.go:262` (`xetReconstruction`),
  `internal/formats/huggingface/xet_read.go:317` (`reconstruct`), `internal/formats/huggingface/xet_read.go:211`
  (`xetFileOf`), `internal/formats/huggingface/remote.go:183` (`withinLimit`),
  `internal/formats/huggingface/listing.go:28` (`MaxSize`), `internal/repository/validate_remote.go:544`
  (the limit: null keeps no value, any value of 1 or more passes)
- **Description:** `GET <casUrl>/v1/reconstructions/<sha256>` answers with one term and one fetch entry per
  synthesized xorb of the file (1,000 chunks of 65,536 bytes, about 65.5 MB each), and signs one download link
  per entry, all in memory, before it asks whether the file is stored. For a remote repository the size is the
  one the upstream's listing declares, and a listing may declare up to 2^53 - 1 bytes. The only bound between
  that number and the loop is `withinLimit`, the remote's artifact limit. Its default for this format is
  150 GiB (about 2,460 xorbs, harmless), but an explicit `null` in the remote's settings stores no limit and
  `withinLimit` then checks nothing, and validation accepts any value of 1 or more. Without a `Range` header
  the whole file is answered: at the largest size that is about 1.4 x 10^8 terms, as many SHA-256 and HMAC
  computations, and an answer of tens of GiB built in memory and copied once more by `json.Marshal`. Nothing
  is charged to work memory and the answer is not paged.
- **Trigger condition:** a remote Hugging Face repository whose `remote.limits.maxArtifactBytes` is null or was
  raised far above the default, an upstream whose listing declares a very large LFS file (a hostile or
  compromised upstream, or a server the person who configured the remote controls), and one request of a
  caller who may read the model. Not reachable with the default limit.
- **Impact:** memory and CPU exhaustion of the replica that answers; every repository on it is hit.
- **Fix recommendation:** bound the answer by itself, not by a setting that may be absent. Sketch:
  ```go
  const maxReconstructionXorbs = 4096 // about 268 GiB of file per answer
  if xet.SynthXorbCount(last-first+1) > maxReconstructionXorbs {
      return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "...")
  }
  ```
  Apply the system's own upload bound when the remote's limit is nil, and sign the links only after
  `storedXetItem` and the pass-through check have decided that the answer is sent.
- **Regression test:** unit test in `internal/formats/huggingface`: a listing entry of 2^53 - 1 bytes on a
  remote whose limit is nil; the handler must refuse before `reconstruct` allocates (assert the refusal's code
  and that the grant minter of the fake host was never called). Bytes, milliseconds.
- **Dependencies:** same class as
  [SR-010](#sr-010); R-HF-034, R-HF-011,
  R-REPO-040, Q-HF-11; H-4372 (what a remote's listing says is the upstream's word)

<a id="sr-102"></a>

### SR-102: A chart copied out of a remote is listed in a local repository with the upstream index's claims

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed for the code path: the fill takes the facts from the upstream's index entry and never
  opens the archive; the copy carries the row; the local index renders the row; `helm-describe` writes README
  and values only. Not verified: what a Helm client does when an archive's `Chart.yaml` differs from its index
  entry, and who may copy out of a remote in a default role model.
- **Fixed:** 2026-12-25, by the change "a chart copied out of a Helm remote is listed with what its own Chart.yaml says, and a
  file that is no readable chart is no longer copied" (package SRL-HELMFILL-1; R-HELM-012, R-HELM-013, R-HELM-021, Q-HELM-901).
  The remote reads each chart as it stores it. Unit tests hold it.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/helm/remote_fill.go:22` (`commitFill`), `:95` (`fillFacts`),
  `internal/formats/helm/copy.go:62` (`OnItemsCopied`), `:108` (`storeCopied`),
  `internal/meta/postgres/queries/helm.sql:35` (`HelmCopyVersion`),
  `internal/formats/helm/handlers_local.go:219` (`entryOf`), `internal/formatdata/helm/describe.go:85` (`Describe`)
- **Description:** A local Helm repository's index states what each archive's `Chart.yaml` says: an upload reads
  the archive within the format's bounds and refuses one whose name or version differ (R-HELM-005). A remote's
  fill does not read the archive. `fillFacts` stores the chart fields of the upstream's index entry (description,
  `appVersion`, dependencies, annotations, `deprecated`, `type`) whenever the entry's name and version match the
  file name. `storeCopied` then writes a copied version with `e.SourceVersion.Attributes` and `HelmCopyVersion`
  copies the source row's `chart` column into the target. Q-HELM-38 chose the row copy on the ground that the
  facts were "read from `Chart.yaml`"; for a source that is a remote they are the upstream's claims, and the
  archive may be no chart at all. The later `helm-describe` job reads README and values and records a refused
  structure, but leaves the version listed and its facts as they are.
- **Trigger condition:** An upstream whose index entry and archive disagree (hostile, compromised, or hand-made),
  and a principal who copies or promotes that version from the remote into a local repository (R-HELM-012,
  Q-HELM-41). No setting beyond a Helm remote and a local target.
- **Impact:** A local repository, which readers take as holding checked uploads, lists a version whose index entry
  (dependencies, annotations such as the image list, deprecation, description) is not what its archive holds, or
  whose archive is not a chart the upload would accept. Integrity of metadata only: the digest in the index is the
  stored archive's, so no byte is swapped.
- **Fix recommendation:** Make the facts the archive's before a local repository lists them. Either read
  `Chart.yaml` at the fill (the archive is spooled then; `chartarchive` reads it within the format's bounds) and
  store those facts for the remote too, or have the copy out of a remote refuse a version whose row is not marked
  as read from its archive and let `helm-describe` write the facts with the README. A flag on the row
  (`facts_from_archive`) lets `storeCopied` decide without reading a byte, which R-STOR-019 asks for.
- **Regression test:** `internal/formats/helm`, the in-memory copy test (`copy_test.go`): a remote fill whose index
  entry names a description and a dependency the archive's `Chart.yaml` lacks, then a copy into a local
  repository; the local index entry must state the archive's facts, or the copy must be refused. A chart of a
  few hundred bytes.
- **Dependencies:** Q-HELM-38, Q-HELM-41, R-HELM-005, R-HELM-012, R-HELM-013; H-3300 (an entry without a digest)
  and H-3301 (images from the annotation) meet the same row.

<a id="sr-103"></a>

### SR-103: The xorb sessions of one Xet upload pass the open-session cap unbounded and are counted under the repository lock

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound (the insert statement, the service's start and the Xet write path
  read in full). Not verified: the plan and the time PostgreSQL gives the count with many rows (not measured),
  and which rate limit of the installation slows the starts.
- **Fixed:** 2026-12-25, by the change "one caller can no longer open upload sessions without end, or slow down everyone else's
  uploads to a repository by doing so" (package SRL-UPLOADSESS-1; R-STOR-011, Q-STOR-1420). A caller has at most one live
  session for each 16 MiB of `storage.uploads.max_staged_bytes` across every repository, 16,384 at least; a start above it is
  `429` with `Retry-After`. A further session of a group no longer counts the others: at 4,000 live sessions its insert took
  about 1 ms where it had taken 7.6 ms, at 16,384 about 3 ms and before 27 ms. The first session of a new group asks both
  questions, 11.5 ms where it had taken 7.7 ms. Unit tests and cases of the integration area `uploads` hold it. Starts in flight
  can pass the bound by a few.
- **Module:** Registry formats and uploads
- **Location:** `internal/meta/postgres/queries/uploads.sql:6` (`UploadInsertSession`, the `OR` branch of its
  `WHERE`), `:88` (`UploadLockRepository`), `internal/uploads/rows.go:209` (`pgRows.insert`),
  `internal/uploads/service.go:301` (`Service.start`), `internal/uploads/held.go:101` (`Unit`, `GroupOf`),
  `internal/formathost/uploads.go:368` (`Hold`), `internal/formats/huggingface/xet_write.go:104` (`binding`),
  `:109` (`xorb`), `:140` (`hold`), `:250` (`shardXorbs`), `internal/formats/huggingface/xet/xorb.go:35`
  (`ReadXorb`)
- **Description:** ADR-541 lets the sessions of one group count as one toward `storage.uploads.max_open_sessions`:
  a binding with a unit separator "starts whatever the count" while a live session of the same group and
  principal exists. Nothing else bounds the members of a group: `start` checks the binding's length, the declared
  size and the staged bytes, and the Xet write path holds one session per distinct xorb hash of the upload
  (`GroupedBinding(id, session, hash)`). A xorb is valid with one chunk of a few bytes, so the byte bound
  (`storage.uploads.max_staged_bytes`, 256 GiB by default) does not bound the count. Each such session is a row
  and a staged object for `session_ttl` (4 h). Every further start of that principal on the repository runs
  `count(DISTINCT ... regexp_replace(binding ...))` over all its live rows, while the transaction holds the
  repository's row lock that serializes every principal's starts on it; a shard then costs one lookup per xorb it
  names (`shardXorbs`). H-590 states that the number of sessions is bounded per principal and repository and that
  a start costs nothing in the bucket; neither holds for a group.
- **Trigger condition:** A principal with `deploy` on a model of a local Hugging Face repository and a Xet write
  token, sending many small xorbs with distinct names in one upload session. No further configuration.
- **Impact:** Unbounded rows in `upload_sessions` and objects in the staging area for one principal (the
  collection run removes 200 expired rows at a time); each start of that principal costs a scan and a regular
  expression per row under the repository lock, so the uploads of other principals to the repository wait.
- **Fix recommendation:** Bound the members of a group and make the count cheap:
  ```sql
  -- in UploadInsertSession, beside the EXISTS of the group:
  AND (SELECT count(*) FROM upload_sessions m WHERE m.repo_id = $repo AND m.principal ... AND m.grp = $grp
         AND m.state IN ('open','completing','assembled')) < sqlc.arg(max_group)::bigint
  ```
  with the group kept in a column of its own (written by `GroupOf` at the insert, indexed) instead of a regular
  expression per row, and `max_group` derived from the largest upload (`max_size` / the smallest useful xorb).
  Correct H-590's sentence in the same change.
- **Regression test:** `internal/uploads`, the state-machine test against the fake rows and the SQL test of the
  statement: with the group cap lowered to 3, the fourth start of a group answers the cap's refusal while a
  session of another group still starts. Rows of a few bytes, milliseconds.
- **Dependencies:** H-590, H-3636, H-3637, Q-HF-108, ADR-541, Q-STOR-176; [SR-097](#sr-097) (the same upload path)

<a id="sr-104"></a>

### SR-104: A Hub commit scans its whole listing for every deletedFolder line, up to billions of path comparisons per request

- **Severity / CWE:** Low / CWE-407
- **Status:** Confirmed for the loop and its two bounds (read from the body's reader to `applyOps`). Not verified:
  the CPU time (derived from the counts, not measured) and which deadline ends such a request.
- **Fixed:** 2026-12-25, by the same change as SR-101 (package SRL-HFBOUNDS-1; R-HF-025, Q-HF-731). The folder deletions of a
  commit walk at most 100,000,000 files, and the commit is refused with `400` beyond; the walk ends with the request. A unit
  test holds it.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/commit.go:498` (`applyOps`), `:531` (`deletePrefix`), `:35`
  (`maxCommitOperations`), `:358` (`readPendingCommit`), `:319` (`commit`),
  `internal/formats/huggingface/listing.go:24` (`MaxListingEntries`)
- **Description:** `applyOps` applies a commit's operations to the head's listing, a map of up to 100,000 paths.
  A `deletedFolder` operation calls `deletePrefix`, which walks the whole map and compares every path with the
  prefix. A commit may hold 100,000 operations. Each `deletedFolder` must remove at least one path, which a model
  with one file per folder satisfies, as do lines that add a file and delete its folder in turn. The product is
  up to about 5 x 10^9 map steps with a string comparison each, in one request of a few MiB. The loop checks no
  context, and an operation that fails at the end (a `deletedFile` of a path the listing lacks) ends the request
  with 404 after the work, with nothing stored and nothing to clean up.
- **Trigger condition:** A principal with `deploy` on a model of a local Hugging Face repository whose head lists
  on the order of 100,000 files (one earlier commit of small files makes it), sending one commit with many
  `deletedFolder` lines. Repeatable, and in parallel.
- **Impact:** About a core-minute of CPU per request on the replica that serves it, for kilobytes to megabytes of
  input; several at once take the replica's cores from other requests.
- **Fix recommendation:** Delete a folder without a walk of the listing: keep the paths sorted beside the map and
  cut the range of the prefix by binary search, or keep a folder index.
  ```go
  i := sort.SearchStrings(paths, prefix)
  j := i
  for j < len(paths) && strings.HasPrefix(paths[j], prefix) { delete(listing, paths[j]); j++ }
  paths = slices.Delete(paths, i, j)
  ```
  Alternatively charge every entry scanned to a budget of the commit and check the context in the loop.
- **Regression test:** `internal/formats/huggingface`, a unit test of `applyOps` with a counting listing (or a
  benchmark-free bound check): 1,000 folders of one file and 1,000 `deletedFolder` lines must touch on the order
  of the lines, not of lines times files. Paths only, milliseconds.
- **Dependencies:** R-HF-025, R-HF-016; the same class as [SR-010](#sr-010)

<a id="sr-105"></a>

### SR-105: A Quay level cursor with a negative skip panics the catalogue handler

- **Severity / CWE:** Low / CWE-129
- **Status:** Confirmed by reading the path from the API's cursor parameter to the slice expression. Not verified:
  no request was run; the panic is recovered by the chain's recover stage, as read in
  `internal/httpserver/chain.go:225`.
- **Fixed:** 2026-12-25, by the change "an invalid page position in the list of a Quay organization's images shows the first
  page instead of a server error" (package SRL-QUAYCURSOR-1; Q-OCI-921). A position Quader did not write, a negative one
  included, is the first page. A unit test holds it.
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/oci/catalogue.go:469` (`quayNamespace`, the cursor at `:472`, the slice at
  `:497`), `internal/api/v1/upstream_catalogue_api.go:231` (`ListUpstreamLevel`), `:776` (`parseCatalogueCursor`)
- **Description:** The `cursor` of `GET .../upstream/levels` is the format's own JSON, base64url-encoded, and is
  handed to the format as the client sent it (bounded to 4,096 bytes only). `quayNamespace` unmarshals it into
  `quayCursor{Token, Skip}` and computes `skip := min(cur.Skip, len(rows))`, then `rows[skip:]`. A negative
  `skip` passes `min` unchanged and the slice expression panics. The other cursors of the package are guarded
  (`discover.Offset` refuses a negative offset, `pageOf` takes at least 1). The cursor's `token` goes to the
  upstream as a query value of a URL on the upstream's own origin, which is harmless.
- **Trigger condition:** A caller who may read the upstream catalogue of a remote OCI repository whose upstream
  is Quay (the right `downloadReader` checks), sending a cursor with a negative `skip`. The upstream is asked
  once before the panic, so each request also spends one request of the catalogue's budget.
- **Impact:** A handler panic per request: the answer is 500, and the log gains an error entry with a full stack
  each time ("panic in handler"), at the will of a reader. No crash of the process, no data.
- **Fix recommendation:** `skip := min(max(cur.Skip, 0), len(rows))`, or refuse a cursor that does not read back
  as one the format wrote (400 with the field `cursor`).
- **Regression test:** `internal/formats/oci`, the catalogue test with the fake upstream: `Children` of a Quay
  namespace with the cursor `skip` below zero answers the first page (or the refusal), no panic. Bytes,
  milliseconds. The format kit's catalogue check could send every format a cursor of negative numbers once.
- **Dependencies:** R-CUR-007, R-CUR-009; none among the findings

<a id="sr-272"></a>

### SR-272: A Hugging Face commit and a commit's file listing are decided on the model's document path, not on each file's path

- **Severity / CWE:** Info / CWE-863
- **Status:** Suspicion. Verified: `commit` decides `deploy` once on `InfoPath(id)` and commits every file item
  and companion with no decision of its path; `tree` and `paths-info` decide `read` once and list every entry,
  while `file` decides the stored path of the one file. Not verified: whether a permission's path pattern is
  meant to reach below a model at all (the pattern subject of the format is the name, so the repository's
  include and exclude patterns are not affected)
- **Fixed:** 2026-12-25, by the change "an upload to a Hugging Face model is refused for files at paths the caller's permission
  excludes" (package SRI-HFCOMMIT-1; R-HF-024, R-HF-025, Q-HF-732). A commit needs `deploy` on every file it adds, replaces or
  deletes, and the preupload asks the same before a file is sent. A unit test holds it. The listing stays whole: by the owner's
  rule (Q-AUTHZ-255) a document lists all of a package to who may read it, so that half was no flaw; what a reader still learns
  is the gap H-5061 of [huggingface.md](../../security/huggingface.md).
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/commit.go:324` (`commit`), `internal/formats/huggingface/commit.go:615`
  (`modelTarget`), `internal/formats/huggingface/handlers.go:344` (`tree`),
  `internal/formats/huggingface/handlers.go:374` (`pathsInfo`); compare `internal/formats/oci/handlers_manifest.go`
  (each committed path decided) and `internal/formathost/ingest.go` (`ingestor.commit` decides none itself)
- **Description:** the format host's commit leaves the decision of the committed paths to the format. OCI,
  Helm and Ollama decide each path they commit. The Hub format decides the model and then writes
  `models/<id>/<commit>/<path>` for every file of the commit. A grant or a refusal that names a path below the
  model is so asked for a download and not for a write, and the listing names a file (path, size, SHA-256) that
  the same caller's download would be refused.
- **Trigger condition:** a permission whose path pattern covers a part of a model's files; a caller with `deploy`
  or `read` on the model by another grant.
- **Impact:** defence in depth: a path-scoped rule below a model does not hold for commits and listings.
- **Fix recommendation:** decide the paths of a commit in one `PathsAllowed(deploy, paths)` call before the
  commit, and filter `tree` and `paths-info` with `PathsAllowed(read, paths)` in batches, as `lfs.go:358` does
  for its own lookups; or state in the format's security page that a model is decided as a whole.
- **Regression test:** unit test in `internal/formats/huggingface` with a fake host that refuses one file's
  path: the commit answers 403 and stores nothing, the tree leaves the entry out.
- **Dependencies:** none

Reported here as well and kept with another module's finding of the same flaw: "A Helm upload form has no bound on its parts:
empty and header-only parts are read without end" in [SR-137](module-10-stored-content-and-file-serving.md#sr-137).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-590 (`docs/security/upload-sessions.md`) | open sessions capped per principal and repository, staged bytes per key | Low | `internal/formathost/uploads.go` (`Start`), `internal/uploads/held.go` (`Admit`) |
| H-592 (`docs/security/upload-sessions.md`; closed by GAP-37 on 2026-12-26) | anonymous callers are one principal for sessions and their cap | Low | `internal/uploads/service.go` (`Scope`, `lookup`) |
| H-662 (`docs/security/oci-uploads.md`) | ownership of a name asked at start and finish of an upload, not in the commit | Low | `internal/formats/oci/handlers_upload.go`, `internal/formats/ollama/push.go:91` |
| H-661 (`docs/security/oci-uploads.md`) | a mount's answer differs in time by the kind of source | Info | `internal/formathost/ingest.go:233` |
| H-156 (`docs/security/file-transfer.md`) | no storage quota by default, a holder of deploy is bounded by size limits only | Low | `internal/formathost/ingest.go:80` (`Spool`, `admitQuota`) |
| H-14 (`docs/spec/storage.md`) | one principal holds its share of every replica's spool | Low | `internal/formathost/ingest.go:103` |
| H-3518 (`docs/security/huggingface.md`) | an LFS upload URL works for whoever holds it until its session ends | Low | `internal/formats/huggingface/lfs.go:272` |
| H-3520 (`docs/security/huggingface.md`) | the first segment of a model ID names no owner | Info | `internal/formats/huggingface/names.go` |
| H-4372 (`docs/security/huggingface.md`) | a remote's commit hash is the upstream's word | Low | `internal/formats/huggingface/remote.go` (`BeforeArtifact`) |
| H-3637 (`docs/spec/formats/huggingface.md`) | a shard that returns to many xorbs in turn is refused (the reload budget) | Info | `internal/formats/huggingface/xet_write.go:48` |
| H-667 (`docs/security/oci-remote.md`) | a remote's tag is checked only against the digest the same upstream announces | Low | `internal/formats/oci/remote.go` (`BeforeArtifact`, `digestBody`) |
| H-668 (`docs/security/oci-remote.md`) | descriptors of a referrers answer of a remote are the upstream's claims | Low | `internal/formats/oci/remote_handlers.go` |
| H-3300 (`docs/spec/formats/helm.md`) | a remote's chart archive whose index entry has no digest is stored unverified | Medium | `internal/formats/helm/remote.go:394` (`BeforeArtifact`), `internal/formats/helm/index/read.go:187` |
| H-3304 (`docs/spec/formats/helm.md`) | an upstream index above 32 MiB is refused whole | Info | `internal/formats/helm/remote.go:124` |
| H-701 (`docs/security/oci-virtual.md`) | a cut tags list of an upstream is not continued for a member of a virtual repository | Info | `internal/formats/oci/virtual_read.go:391` (`remoteMemberTags`) |
| H-3341 (`docs/spec/formats/oci.md`) | the digest exposure of an endpoint is computed over at most 100,000 rows | Low | `internal/formats/oci/exposure.go:155` |
| H-4397 (`docs/security/repository-model.md`) | the shadow probe of an Ollama remote sees only the named tag and `latest` | Low | `internal/formats/ollama/remote.go:132` (`documentTarget`) |
| H-3170 (`docs/spec/storage.md`) | a git file of a Hub repository above one part is refused once the part size is lowered | Info | `internal/formats/huggingface/inspect.go:34` |
| H-3321 (`docs/spec/formats/helm.md`) | a narrow reader makes the whole virtual or remote index render on every request | Low | `internal/formats/helm/handlers_virtual.go:178` |
| H-3300 (`docs/spec/formats/helm.md`) | a remote's chart archive whose index entry names no digest is stored unverified (met again on the read path) | Medium | `internal/formats/helm/handlers_remote.go` (`handleRemoteFile`), `internal/formats/helm/virtual.go` (`digestHex`) |
| H-668 (`docs/security/oci-remote.md`) | the descriptors of a remote's referrers answer are the upstream's claims | Low | `internal/formats/oci/remote_handlers.go:682` |
| H-3520 (`docs/security/huggingface.md`) | the organization of a new model comes from the request's body and names no owner | Info | `internal/formats/huggingface/repos.go:55` (`repoID`) |
| H-322 (`docs/spec/architecture.md`, `docs/security/api-edge.md`) | slow requests of one client hold the memory slots of every client; the endless Helm form of the second finding holds one | Low | `internal/formats/helm/upload.go:155` |
| H-3300 (`docs/spec/formats/helm.md`) | a remote's archive whose index entry names no digest is stored unverified; met again at the fill and at the copy | Medium | `internal/formats/helm/remote_fill.go:22`, `internal/formats/helm/copy.go:108` |
| H-3301 (`docs/spec/formats/helm.md`) | a chart's images are read from its annotation only and linked to no finding | Info | `internal/formats/helm/hooks.go` |
| H-662 (`docs/security/oci-uploads.md`) | the ownership of an image name is asked at the start and the end of an upload, not in the blob's commit | Low | `internal/formats/oci/hooks.go` (`OnCommit`, the blob door) |
| H-3518 (`docs/security/huggingface.md`) | an upload URL works for whoever holds it until its session ends | Low | `internal/formats/huggingface/routes_l3.go:145` (`UploadGrant` routes) |
| H-4372 (`docs/security/huggingface.md`) | a remote's commit hash is the upstream's word | Low | `internal/formats/huggingface/remote.go:241` (`infoCommit`) |
| H-590 (`docs/security/upload-sessions.md`) | The open-session cap is per principal and repository; met again at the statement that decides it. Its sentences "bounded per principal and repository" and "a start costs nothing in the bucket" do not hold for grouped sessions (second finding) | Low | `internal/meta/postgres/queries/uploads.sql:6` |
| H-1724 (`docs/security/remote-curation.md`) | A blob by digest is decided by the image's decision, not by a version's delivery rules; the raw view decides a manifest by digest the same way | Low | `internal/formats/oci/delivery.go:23` |
| H-3523 (`docs/spec/formats/huggingface.md`) | A local model's gross size counts an unchanged file once per commit: every commit writes an item per file of its listing | Info | `internal/formats/huggingface/commit.go:448` |
| H-3636 (`docs/spec/formats/huggingface.md`) | A later shard cannot read a xorb an earlier shard of the upload already read | Info | `internal/formats/huggingface/xet_write.go:209` |
| H-643, H-4735 (`docs/security/oci-content.md`) | The sweep's race and a manifest item without its row; the serve-time check fails closed for it | Info | `internal/formats/oci/servecheck.go:17` |
| H-713 (`docs/security/oci-remote.md`) | A tag a mirror plan skips | Info | `internal/formats/oci/mirror_plan.go:69` |
| H-3341 (`docs/spec/formats/oci.md`) | The exposure graph is read up to 100,000 rows per read; a cut graph exposes less | Info | `internal/formatdata/oci/exposed.go:14` |

## Checked and found sound

| Defence | Where |
|---|---|
| The registry's enforcement point fails closed on an unknown route and hands the handler the match it checked | `internal/api/registry/enforce.go`, `internal/api/registry/route/route.go` |
| Token service: one credential per request, form bound 16 KiB, at most 16 scopes, a grant per name decided on its document path, a hidden repository grants nothing | `internal/api/registry/token.go`, `internal/api/registry/grantor.go` |
| Catalog decides each name for the caller and bounds its scan | `internal/api/registry/catalog.go` |
| A mount's source is read as the caller on a fresh index; every failure is the same 202 | `internal/formathost/ingest.go:233`, `internal/formats/oci/handlers_mount.go:46`, `internal/formats/ollama/push.go:209` |
| `mount` and `from` are dropped when the registry token has no pull on the source | `internal/api/registry/enforce.go` (`withoutUnreadableMount`) |
| A blob is readable only through an item of the name asked, never across names or repositories | `internal/formats/oci/handlers_blob.go`, `internal/formats/ollama/handlers_blob.go` |
| Session ids are UUID v4; a session matches principal, addressed repository and binding on every call; every mismatch is 404; `deploy` is decided again on each call; the finalize path must classify to the session's package | `internal/formathost/uploads.go`, `internal/uploads/service.go` |
| Size bounds: min of the system bound, the repository limit, 10,000 parts and the declared length; a declared length above it is refused before the body | `internal/uploads/bound.go`, `internal/uploads/append.go` |
| Offsets are decided under the claim; tail segments are checked by size and SHA-256; the finalize compares the computed SHA-256 with the named one and the hash state with the record | `internal/uploads/append.go`, `internal/uploads/finalize.go:52` |
| OCI name, tag and digest grammar; layout directories start with `_`, which no name component may | `internal/formats/oci/names.go`, `internal/formats/oci/paths.go`, `internal/formats/oci/routes.go` |
| Manifest push: 4 MiB bound, parse charged to work memory, 10,000 descriptors, digest compared with the bytes, references must be stored under the name at the declared size, every committed path decided | `internal/formats/oci/handlers_manifest.go`, `internal/formats/oci/manifest/manifest.go` |
| OCI delete locks the package row and claims ownership in the transaction | `internal/formats/oci/handlers_delete.go` |
| Referrers: the subject's path gates, each referrer is decided by its own path, a hidden subject has none, pages bounded by count, bytes and a scan budget, the cursor never names an unreadable row | `internal/formats/oci/handlers_referrers.go:55` |
| Remote token realm: host rule before any byte, no userinfo, the cache key holds the credential's fingerprint, the scope comes from the request and never from the challenge, token 16 KiB, challenge 8 KiB | `internal/proxy/authenticator.go`, `internal/formats/oci/remote_auth.go` |
| Remote OCI content: documents bounded, digest and type checked, schema 1 refused, upstream tags and referrers filtered per caller | `internal/formats/oci/remote.go`, `internal/formats/oci/remote_handlers.go` |
| Upstream URLs are joined segment by segment with escaping; `.`, `..`, NUL and backslash are refused | `internal/upstreamurl` (`Join`) |
| Hub ids, revisions and file paths have one reading; stored paths parse unambiguously | `internal/formats/huggingface/names.go`, `internal/formats/huggingface/format.go` |
| Xet token: 128-bit nonce, tag bound to caller and model, constant-time compare | `internal/formats/huggingface/xet_token.go` |
| Xorb, chunk and shard readers bound every declared length before they decode; LZ4 stops at the declared length | `internal/formats/huggingface/xet/xorb.go`, `chunk.go`, `shard.go` |
| LFS object: SHA-256 and exact length enforced; "already stored" only for the model's readable files or the caller's own sessions | `internal/formats/huggingface/lfs.go` |
| Commit NDJSON: 16 MiB a line, 100,000 operations, 10 MB a regular file, the upload limit; an LFS file only from the caller's upload or the model's readable files | `internal/formats/huggingface/commit.go`, `internal/formats/huggingface/preupload.go` |
| Branch and tag writes claim ownership | `internal/formats/huggingface/refs_write.go:94` |
| A remote's Hub file is held to the digest of the commit's listing | `internal/formats/huggingface/remote.go` |
| Model card front matter: 64 KiB, 10,000 nodes, node tree only, anchors, aliases, tags and merge keys refused, values short printable text | `internal/formats/huggingface/card.go:128` |
| Chart archive: read through the untrusted tar reader, nothing unpacked, links never followed, 10,000 entries, 256 MiB declared, bounded reads, names Helm would read differently refused | `internal/formats/chartarchive/chartarchive.go:79` |
| Chart.yaml: 128 KiB, node budget 100,000 with aliases followed (alias bomb), name grammar `[a-zA-Z0-9._-]` without `.` and `..`, SemVer version, counts of lists bounded | `internal/formats/helm/chart/decode.go`, `chart.go`, `internal/formats/helm/names/names.go` |
| Helm upload: route-level `deploy`, preamble 64 KiB, other parts 1 MiB, `deploy` on the archive's and the provenance file's path, ownership, a published version never replaced, case confusion refused, RawDeploy path must be the canonical one | `internal/formats/helm/upload.go:83` |
| Helm delete authorizes both paths, locks and claims in the transaction; a virtual repository takes none | `internal/formats/helm/handlers_local.go:378` |
| Helm index is written with every text as a quoted JSON string (no YAML injection from chart metadata), URLs relative | `internal/formats/helm/index/write.go:224` |
| Upstream Helm index: 32 MiB, work memory charged, node budget, 100,000 versions, only http and https archive URLs; a recorded URL on a foreign host is refused by the engine unless listed | `internal/formats/helm/index/read.go:86`, `internal/formats/helm/remote.go:171`, `docs/spec/formats/helm.md` (R-REPO-043) |
| Ollama names, tags and digests: one grammar, folded to lower case, layout segment is never a name's | `internal/formats/ollama/names.go`, `internal/formats/ollama/paths.go` |
| Ollama push: `deploy` and ownership before a body is read, manifest bound, digest of the body compared, children and blobs must be stored under the name at the declared size, moving a tag needs `overwrite` | `internal/formats/ollama/handlers_manifest.go:173`, `internal/formats/ollama/push.go` |
| Ollama remote key: signs only for a realm on the upstream's own host and port, no userinfo, the private key stays in the data port, token 16 KiB and header-safe | `internal/formats/ollama/remotekey.go:176` |
| An Ollama remote builds the upstream URL from the repository's URL and a name, tag and digest that passed the grammar; a manifest is at most 4 MiB and parsed strictly; `Content-Type` and the document's media type must agree | `internal/formats/ollama/remote.go` |
| An Ollama remote's blob and by-digest manifest are compared with the digest in their path before they are stored (`BeforeArtifact`); `remoteCommit` compares the stored SHA-256 with the parsed manifest | `internal/formats/ollama/remote.go` |
| An Ollama remote read is authorized, then held to the delivery rules; held tags are bounded (`maxHeld = 1000`) | `internal/formats/ollama/remote_handlers.go` |
| A read through a virtual Ollama repository is decided on the virtual repository and again per member (`PathsAllowed`, delivery rules) before a cached answer is served; a write needs a local deploy target | `internal/formats/ollama/virtual.go` |
| The Ollama manifest reader bounds the document (4 MiB, 100,000 JSON values, depth 32, 10,000 descriptors) and refuses unknown shapes; only the repeat of a child and the closure are unbounded (see the first finding) | `internal/formats/ollama/manifest.go` |
| Ollama's token realm must be the upstream's host, carries no userinfo, and its answer is bounded (64 KiB JSON, token of at most 16 KiB of header-safe characters) | `internal/formats/ollama/remotekey.go:100` |
| The signed token request of an Ollama remote never leaves in clear text: the hop policy gives no credential to a non-https hop of an https origin and compares scheme, host and port | `internal/outbound/hop.go:102`, `:131`, `:141`; `internal/proxy/authenticator.go:503` |
| Ollama's library lookups go to one fixed host, bounded (2 MiB, a cap on listed tags) | `internal/formats/ollama/library.go:1` |
| The registry root: version check, one handler below `/v2/`, the challenge names the realm of the instance, a scan token is pinned to GET and HEAD of one digest or a blob of the entry's name on a plain repository | `internal/api/registry/ping.go`, `challenge.go`, `challenge_writer.go`, `scan_pin.go`, `documents.go`, `bastion.go`, `register.go` |
| The enforcer treats a registry token's grant as a ceiling on every OCI route, drops an OCI mount whose source the grant may not pull, and decides the route's action on the target name | `internal/api/registry/enforce.go:180` |
| An OCI read through a virtual repository is decided on the virtual repository and per member at every tier (`readable`, `hiddenDigest`, `manifestUndelivered`, `refuseForeignImage`, `refuseBlockedImage`); the union of tags is filtered per member and again on the virtual repository; referrers are paged by count and bytes and decided one by one | `internal/formats/oci/virtual_read.go` |
| An OCI remote's tags list is bounded (4 MiB, 100,000 entries, invalid tags dropped, scan budget 10,000, at most 8 pages per pass); referrers descriptors pass the digest grammar and a read decision each | `internal/formats/oci/remote_handlers.go:340` |
| The digest exposure: the range parser is bounded (256 bytes, 4,096 ranges), a bad digest is hidden (fails closed), the key of a cached rendition holds endpoint, exposure fingerprint and the addressed repository | `internal/formats/oci/exposure.go` |
| The tags list of a local OCI repository: page size at most 1,000, a scan budget, a cursor that is never a hidden tag | `internal/formats/oci/handlers_tags.go` |
| `OnCommit` of the OCI format: a blob's content must equal the digest in its name; manifests and tags arrive only through the protocol's routes | `internal/formats/oci/hooks.go:1` |
| An OCI copy validates names, caps the closure at 4,096 manifests, and each source path is decided as a read in the copy engine | `internal/formats/oci/copy.go`, `internal/files/copy.go:441`, `:528` |
| The fetch of signatures from an upstream is bounded in count and size; digests pass `parseTarget` or the chart provenance reader before a URL is built | `internal/formats/oci/signatures_fetch.go`, `internal/formats/oci/remote.go:74` |
| The signature gate knows an attachment by its content (Q-SIG-82); a manifest it does not recognise is an artifact the gate judges (fails closed) | `internal/formats/oci/signatures_gate.go` |
| A mount's source is read as the caller on a fresh index; a grant is minted only for the request's own path (or a Xet link below the addressed repository), a registry token's grant only on routes that declare it, and a request authenticated by a grant gets no new grant | `internal/formathost/ingest.go:225`, `internal/formathost/grants.go` |
| `Authorize` and `PathsAllowed` of the format host combine the decision point, the repository's patterns and a remote's claims; the coordinate comes from the format, not from the request | `internal/formathost/host.go:300` |
| Helm's virtual index: the plan's members are decided one by one, the cached rendition is keyed with the exposure fingerprint; the remote index and fill are bounded | `internal/formats/helm/handlers_virtual.go`, `handlers_remote.go`, `remote_fill.go`, `virtual.go:1` |
| A chart's provenance upload: 64 KiB spool, 1 MiB form, the route's deploy then `Authorize` on the path the signed text names, ownership, the version must be live with the same archive digest, create-only | `internal/formats/helm/upload_prov.go` |
| The provenance reader, the image list and the chart documents are bounded; YAML is read into typed structs or a node tree without following aliases; at most 64 images of 512 bytes each | `internal/formats/chartarchive/provenance.go`, `images.go`, `docs.go` |
| A Hub listing is read bounded, sizes above 2^53 - 1 and negative sizes are refused, paths pass the path grammar | `internal/formats/huggingface/listing.go` |
| A Xet file is authorized on the model's document and on the file's own path before a reconstruction or a xorb is answered; a miss answers like an unknown file | `internal/formats/huggingface/xet_read.go:183` |
| A virtual Hub repository resolves a model per member with the member's own decision; a create takes its name through the name grammar | `internal/formats/huggingface/virtual.go`, `repos.go`, `preupload.go:60` |
| A non-LFS file of a Hub remote is compared with the git blob id of the upstream's listing before it is stored | `internal/formats/huggingface/inspect.go:80` |
| Every entry of a held upload goes through `lookup` with the caller's scope; the digest and the hash state are compared before a held blob is handed out | `internal/uploads/held.go` |
| No SQL is built from strings in the data ports of OCI and Ollama or in the upload rows (generated queries; no pattern match fed by a caller) | `internal/formatdata/oci`, `internal/formatdata/ollama`, `internal/uploads/rows.go` |
| No unbounded `io.ReadAll` or JSON decoder over a body in the module (each use sits behind a size check or over bounded memory) | `internal/formats/oci/remote.go:551`, `internal/formats/ollama/remote.go:352` |
| The manifest parser reads strictly: UTF-8 and surrogates checked, duplicate and look-alike keys refused, at most 10,000 descriptors, digest and media type grammar, an embedded `data` field verified against its digest, sizes summed with saturation | `internal/formats/oci/manifest/manifest.go`, `tree.go` |
| The config, model and wasm readers hold string, list and total budgets and cut text safely (`clipTo`) | `internal/formats/oci/manifest/config.go`, `model.go`, `wasm.go`, `stored.go` |
| A manifest push is authorized before its body is read, spooled to 4 MiB, parsed under a work-memory charge, and its references are checked before and inside the transaction | `internal/formats/oci/handlers_manifest.go:150-597` (`parseCharged`, `checkReferences`) |
| An attachment tag moves without `overwrite` only when the new manifest extends the old one; every other move asks `MayReplace` | `internal/formats/oci/manifest/extends.go`, `handlers_manifest.go` (`moveDecision`) |
| `OnCommit` admits payload types only, a blob only under its own digest as name, and a seeded commit only under the `integration` build tag; claims run under the package lock | `internal/formats/oci/hooks.go:20-346` |
| Image, model and chart facts read a config of at most 1 MiB; signature detection decodes through `untrusted.UnmarshalJSON` (100,000 members) and looks at no more than 32 candidates | `internal/formats/oci/image_facts.go`, `model_facts.go`, `chart_provenance.go`, `inspect.go`, `foreign.go`, `signatures.go`, `signatures_attest.go`, `signatures_referrer.go` |
| The catalogue's upstream answers are read through `getJSON` with the untrusted limits; a tags list is bounded | `internal/formats/oci/catalogue.go:100-170`, `catalogue_tags.go:150-307`, `view.go:60-333` |
| The Hub's local read routes authorize per file path before a byte; a commit's form paths are capped (1 MiB, 1,000 paths); the page redirect leads to the instance's own UI origin only | `internal/formats/huggingface/handlers.go`, `local.go`, `routes_l3.go` (`page`) |
| The local commit hook and the clean-up admit what the commit route wrote; the seeded door exists only under the `integration` build tag | `internal/formats/huggingface/hooks.go`, `cleanup.go`, `seed_default.go`, `seed_integration.go` |
| `make([]byte, size)` for an upstream document runs behind the byte bound (16 MiB for the Hub, 32 MiB for a Helm index); recursion over a decoded info is bounded by the decoder's depth limit | `internal/formats/huggingface/remote.go:114`, `internal/formats/helm/remote.go:240`, `internal/formats/huggingface/handlers.go:251` |
| The local Helm index is rendered per batch with `PathsAllowed`, and its rendition key carries endpoint, exposure, settings and revision, so no reader gets another reader's index | `internal/formats/helm/handlers_local.go:1-380` |
| A deprecation asks `deploy` and claims the package in its transaction; a copy claims the target, refuses a version held or tombstoned, and auto-claims a first version | `internal/formats/helm/deprecation.go`, `copy.go` |
| An upstream index is read under a work-memory charge with entry, version and URL bounds; an entry's name and version must match the archive's file name before its facts are taken | `internal/formats/helm/index/read.go:125-203`, `remote_fill.go:95` |
| A chart archive is read through `untrusted.NewTarGz`: one gzip stream, ratio 100:1, stream and uncompressed byte caps, a 30 s deadline; only named entries are read, none is written to a path | `internal/formats/chartarchive/chartarchive.go:60-160`, `internal/formats/untrusted/tar_codec.go` |
| The Ollama remote key is generated with `crypto/rand`, its seed sealed by the stored-secret key ring bound to row and column, opened for one signature and never returned | `internal/formatdata/ollama/remote.go` |
| Ollama's facts and inspection read with a budget (`maxReads=4`, bounded text), the copy closure is capped at 4,096, and the blob's `Location` echoes the request's own query only | `internal/formats/ollama/facts.go`, `inspect.go`, `copy.go:1-130`, `handlers_blob.go`, `view_model.go:225-337` |
| `recheck` returns without a decision only when no decision was recorded; none of the four formats commits a client's write without a recorded `Authorize` (the lead of SEC-037 for this module) | `internal/formathost/state.go:188`, the commit paths of the four formats |
| `CheckRemoval` and the bridged hooks hand a format only its own repository's items; the probe decision asks the populate permission, the queue bound and the limits before a download ahead | `internal/formathost/hooks.go`, `probe.go:20-200`, `:325-455` |
| An upstream document is refused above the descriptor's `MaxDocumentBytes`; no header of the client is forwarded upstream and none of the four formats uses `Exchange` | `internal/formathost/remote.go:100-360`, `:459-493` |
| Download links and grants are minted for a path the caller was authorized for, bound to it | `internal/formathost/download_links.go`, `links.go` |
| A finalize continues only a session it claims; a staged fill confirms the staged size and renews its claim in one goroutine that ends with the fill; sealed sessions take their keys from the key ring | `internal/uploads/finalize.go:320-617`, `stage.go`, `sealed.go:1-120` |
| Route templates decode a segment only after `repository.CleanPath` has run on the whole path | `internal/formats/route.go:262-361` |
| No regular expression is compiled from input, no file path is built from input, no process is started in the module's code; `registrytest` is imported by tests alone | grep over the scope's non-test files |
| Every write of a session row is conditional on the writer token; one writer claims; lease and age are judged on the database clock; `markDone` runs in the commit transaction; all statements are parameterized, ids cast to uuid | `internal/uploads/rows.go`, `internal/meta/postgres/queries/uploads.sql` |
| A remote's staged fill (origin `fill`, no principal) matches no request scope (`row.matches` refuses a fill), so an anonymous caller cannot find or continue it; the cap count, `UploadFindDeclared*` and the staged-bytes sum filter `origin = 'request'`; a fill's length is held to the declared length | `internal/uploads/fill.go`, `internal/uploads/service.go:283` |
| A restored hash state is length-checked, has no trailing bytes and is compared with the recorded digest and size before a held blob is handed out | `internal/uploads/hashstate.go`, `internal/uploads/held.go:216`, `:304` |
| Sealed tails are authenticated per segment, size and SHA-256 are compared, the data key is destroyed on close | `internal/uploads/sealed.go:110-260` |
| The host's upload port: scope is the addressed repository, the binding and the subject's uploader key; `deploy` is decided again on every call; every mismatch is 404; a finalize path must classify to the session's package and is authorized on the blob path (re-read in full; round 1's verdict stands) | `internal/formathost/uploads.go` |
| OCI chunked upload: `Content-Range` canonical and equal to the length, digest grammar, `deploy` and ownership before a body is read, a refusal on finalize answers 404 (re-read in full; round 1's verdict stands) | `internal/formats/oci/handlers_upload.go` |
| A delete's cascade (tags, referrers, children, attachment tags) is decided for the caller per cascaded path by the host's guard; a blob or manifest still referenced is refused; `LockRemoval` orders the locks; the writer refuses another repository; `Claim` fails closed without a request or a binding | `internal/formats/oci/hooks_remove.go`, `handlers_delete.go`, `internal/formathost/writer.go`, `internal/formathost/hooks.go:215` |
| Ollama's removal, restore, move and replay hooks work on the event's repository id and name only and cascade through the same guarded `ItemsEvent.Cascade`; a restore that would serve a model without a file it names is refused | `internal/formats/ollama/hooks_remove.go:1-330`, `hooks_replay.go`, `restore.go`, `move.go` |
| A restored OCI manifest or tag is refused while something it names is not live; a foreign layer is refused on restore | `internal/formats/oci/restore.go` |
| A virtual push reads a member's manifest as the caller without an upstream request, bounded to `MaxManifestBytes`, parsed under a memory charge and compared with its digest before it is linked; `linkItem` authorizes `deploy` on the target path; the depth is bounded | `internal/formats/oci/virtual_write.go` |
| A manifest or tag item without its manifest row answers 404 on every road (fails closed); exposure is the first finding's subject | `internal/formats/oci/servecheck.go` |
| Delivery by digest only through a delivered tag's stored document; a HEAD revalidation compares the announced digest and media type | `internal/formats/oci/delivery.go`, `remote_revalidate.go`, `linker.go`, `commit_tag.go` |
| The Helm chart config and model config readers: strict reader, a cap per list (64/32/64/128/128; 16 items, 256-byte strings), a `take` budget, digests through `ValidDigest` | `internal/formats/oci/manifest/chart.go`, `manifest/model_config.go` |
| Mirror runs: catalog and attestation reads through `untrusted.UnmarshalJSON` with `MaxDocumentBytes`; names through `ValidName` and the scope's `Admits`; the next request is always built on the upstream's origin (a `Link` header is read for `last` only); at most 1,000 index children, depth 2; `matchTag` is linear | `internal/formats/oci/mirror.go`, `mirror_listing.go`, `mirror_tags.go`, `mirror_plan.go` |
| Probes: at most `ProbeFilesListed` items, each manifest read within `MaxDocumentBytes` / `MaxManifestBytes` and parsed by the bounded fetch reader; the version probe hashes what it read | `internal/formats/oci/probe.go`, `version_probe.go`, `internal/formats/ollama/probe.go` |
| The OCI catalogue's operator APIs: every request URL is built on the upstream's origin or the fixed Hub API host, names are escaped or held to a character set, answers are read through the bounded `getJSON`, names through `ValidName`; the offset cursors refuse negatives (the Quay cursor is the fourth finding) | `internal/formats/oci/catalogue.go:99-648` |
| The lookup reader of a pasted reference or page address uses fixed RE2 expressions and ends in `lookupReference`, which holds the name to `ValidName` and the tag to `ValidTag`; attachment tags are recognised by a fixed 64-hex shape | `internal/formats/oci/catalogue_read.go`, `catalogue_attachments.go` |
| Hub repository create, delete and restore: `deploy` decided, the shadow check, claim and auto-claim in the transaction, ids through `ValidID`, no `.git` name, a restore refuses mixing two histories | `internal/formats/huggingface/repos.go`, `commit.go:557`, `local.go:193` |
| A commit's body is bounded by the ingest bound; an LFS file comes only from the caller's assembled upload or the model's own stored file; a commit is create-only | `internal/formats/huggingface/commit.go:300-490` |
| Xet write: the session tag is bound to caller and model, `deploy` on every call, xorb and shard bodies bounded (65 MiB / 128 MiB, the shard's work memory charged), xorbs looked up inside the upload only | `internal/formats/huggingface/xet_write.go` |
| Xet read: the model document and the file's own path are authorized, ranges through `xet.OneRange`, the chunk number bounded by `SynthXorbCount`, the download checks run before bytes | `internal/formats/huggingface/xet_read.go:150-517` |
| Hub tree, paths-info and file routes: the model document and each file's stored path are authorized; paths-info takes at most 1,000 paths of a 1 MiB form and looks each up by map | `internal/formats/huggingface/handlers.go:325-504`, `listing.go:384-447` |
| The upstream card is fetched through the upstream with `discover.MaxReadmeBytes`, its URL joined from a validated name and commit; fixed RE2 expressions; the `downloadFiles` glob of a repository setting is compiled with every literal quoted; no upstream text reaches a client from a refusal; the listing cache is weighed by bytes | `internal/formats/huggingface/catalogue_card.go`, `catalogue_read.go`, `refusal.go`, `stored.go`, `upstream_versions.go`, `settings.go:59`, `port.go:100-136` |
| Helm: the archive name must be `<name>-<SemVer>.tgz` without a slash after unescaping; read decided on package, version and path; a delete authorizes both paths, locks and claims; mirror names through `names.Check` and `Admits`; provenance detection bounded; the kept index parsed by `index.Read` and weighed | `internal/formats/helm/routes.go`, `handlers_local.go:380-445`, `mirror.go`, `signatures.go`, `names_server.go`, `dependencies.go`, `bastion.go`, `catalogue_index.go` |
| Ollama's library page is read with fixed expressions, a row cut at 8 KiB, at most `maxListedTags`; a cloud config is read within `maxConfigBytes` and compared with its digest | `internal/formats/ollama/library.go:140-257`, `cloud.go` |
| Token grants only for PAT, SAT and CI tokens; `RepositoryAllowed` refuses a repository outside the request's and its members | `internal/formats/xet.go`, `grants.go`, `scope.go`, `exposure.go` |
| Every statement of the four formats names `repo_id`, except sweeps over all repositories and statements keyed by an internal version id that a scoped statement returned | `internal/meta/postgres/queries/oci*.sql`, `ollama*.sql`, `huggingface*.sql`, `helm*.sql` |
| The exposure graph is read per repository id and name with a row bound, and a cut graph exposes less, never more | `internal/formatdata/oci/exposed.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| Whether the items operations of the management API (`api` family) serve the unexposed OCI digests of the first finding as `/files/` does | other module; it decides the reach of that finding |
| `internal/formats/ollama/hooks_remove.go` after line 330, `linker.go`, `catalogue.go`, `view.go`, `view_model.go` outside 225-337, `copy.go` after line 130, `setup.go`, `port*.go` | time; storage hook of the pattern read above, and readers for the UI |
| `internal/formats/oci/view_facts.go`, `view_latest.go`, `view.go` outside 60-333; `gatherTags` of `internal/formats/oci/catalogue.go` (the tag gathering behind `Package`) | time; they read stored manifests and an upstream's tags for the UI |
| `internal/formats/oci/move.go` beyond `KeptByMove`, `tagorder/`, `rows/`, `settings.go`, `setup.go`, `store.go`, `cleanup.go`, `guide.go` | time; no request input beyond what the read handlers pass |
| `internal/formatdata/oci` bodies other than `exposed.go` (`sweep.go`, `sweep_untagged.go`, `store_*.go`, `describe.go`), `internal/formatdata/ollama/store.go`, `sweep.go`, `copy.go`, `deleted.go` | time; data ports and background sweeps, checked for the scoping of their SQL only |
| `internal/formats/huggingface/screens.go` (bodies), `view.go`, `xet/hash.go`, `xet/synth.go`, `rows/`, `setup.go`, `catalogue.go` outside 80-230, `cleanup.go` | time; UI readers of stored documents and pure functions |
| `internal/formats/helm/catalogue.go`, `catalogue_read.go`, `view.go`, `view_refresh.go`, `version/version.go`, `store.go`, `remote_store.go`, `setup.go`, `presets.go`, `probe_hint.go` | time; readers of the stored index for the UI |
| `internal/formathost` files these formats use that no round of this module read in full: `virtual.go`, `signature_gate.go`, `background_download.go`, `background_upstream.go`, `mirror_host.go`, `probe.go:200-325`, `remote.go:360-459` and after `:495`, `copy.go`, `renditions.go`, `view*.go`, `catalogue_upstream.go`, `bind.go`, `enforce.go`, `discover.go`, `quota.go`, `name_servers.go`, `shadow_probe.go` | other module (the format host is module 14's, whose rounds cite most of them) |
| Top level of `internal/formats`: `formats.go`, `remote.go`, `virtual.go`, `host.go`, `hooks.go`, `route.go` outside 262-361, `serve.go`, `delivery.go`, `signatures.go`, `view.go` | contract definitions; read only where a handler led there |
| The PostgreSQL plan and time of the group count (second finding), the CPU time of the third finding, the deadline that ends such requests | not verifiable statically |
| `Ownership.EnforceTx` for a delete coordinate; who may set `remote.limits.maxArtifactBytes` to null; the credential hop policy on every remote client; whether the catalogue's lender holds the fixed Hub API host to the egress policy | other modules |

## Notes

**Round 1.**

- Round 1 read the entry points and the access decisions first: the registry root, the OCI handlers, the upload
  sessions, the format host's link and commit, then the Hub format, Helm's upload path and Ollama's push path.
  About half of the module's lines are unread (see "Not covered"); what is unread parses foreign data and
  decides access for virtual repositories, so a second round is useful.
- The two resource findings share one cause: a bound on the entries of a request (1,000 objects, 48-byte
  segments) where the work grows with a number each entry declares. A search for the same shape in the unread
  parsers (OCI image facts, Ollama manifests, the virtual merges) is worth a pass.
- No builds, tests or requests were run; every statement rests on reading the code at commit `304ce25f3f`.

**Round 2.**

- Round 2 read the tree at commit `304ce25f3f`. No build, no test and no request was run; every statement rests
  on reading.
- The open premise of round 1's suspicion
  [SR-099](#sr-099) is settled
  in the code: `internal/authz/exposure.go:301` (`evaluate`) compares versions only when the item carries one,
  so the ceiling admits a blob path of an exposed name, and an unexposed digest is hidden by the OCI format's
  `hiddenDigest` alone (`internal/formats/oci/exposure.go:300`), which `linkSource`
  (`internal/formathost/ingest.go:225`) never asks. The finding stays round 1's; what is still not shown is a
  run of it.
- SEC-029's bound grew since the earlier report: `MaxDescriptors` was 1,024 and is 10,000, so the derived cost
  is about a hundred times the earlier one.
- No flaw was found in code round 1 listed as sound.
- The third finding is not reachable with the format's default limit; it is reported because the limit is a
  setting that may be absent, and the answer has no bound of its own.

**Round 3.**

- Reviewed: the tree at commit `304ce25f3f` (code of `4cbed434e1`). Static reading only; no build, no test, no
  request was run. Nothing in the repository was changed.
- Round 1's row "Helm upload: preamble 64 KiB, other parts 1 MiB" under its sound table is corrected by the second
  finding: the bound holds for part bodies, not for the number of parts or their headers.
- Leads of `docs/projektplan/SECURITY_REPORT.md` followed for this module: SEC-055 (holds for Helm, second finding)
  and the `recheck` guard of SEC-037 (present at `internal/formathost/state.go:188`; no commit of the four formats
  was found without a recorded decision, so nothing is added here; the guard itself belongs to the format host's
  module).
- Observation, not a finding: `runsRemotely` (`internal/formats/ollama/cloud.go:60`) marks a model as a cloud
  model only when its manifest has no layer, while the page's member reads `cloudOf` of the config. A pushed model
  with layers and a `remote_host` in its config would not carry the mark on a list. Q-OLL-66 and Q-OLL-68 decide
  that a cloud model passes as any model; whether the client follows `remote_host` for a model with layers decides
  whether this matters, and is listed under `## Not covered`.
- Observation, not a finding: `KeptByMove` (`internal/formats/oci/move.go`) runs a fixed-point loop with queries per
  item and per pass; the copy closure cap bounds it and its caller pays for it.
- Observation, not a finding: the provenance URL of a Helm remote is the upstream's archive URL with `.prov`
  appended as text (`internal/formats/helm/remote.go`); an archive URL with a query string yields a wrong address,
  a functional matter, the egress policy still decides the fetch.

**Round 4.**

- Round 4 was a coverage round (task B). No flaw was found in code an earlier round called sound, with one
  correction: round 1 and round 2 tabled the OCI exposure of digests as held on the registry routes and found it
  missing on the mount; the first finding shows it is also missing on the raw view, whose serve-time check an
  earlier round listed as sound for what it does check (the manifest's row).
- Round 3 noted that no regular expression is compiled from input. One is, safely: the `downloadFiles` glob of a
  repository setting (`internal/formats/huggingface/settings.go:59`), with every literal quoted and RE2 matching.
- More places of [SR-012](#sr-012): `internal/formats/huggingface/screens.go:308` (`origin`) and `catalogue.go:223` unmarshal
  the
  stored model info again.
- `internal/formats/huggingface/upstream_versions.go:39` uses `slices.Contains` over an upstream's refs; it is
  quadratic but bounded by `maxRefs` (10,000), so it stays small.
- The xorb's name hash in the upload path is not compared with the xorb's content; this is harmless because the
  reassembled file is verified against its SHA-256 (documented in `docs/security/huggingface.md`).
- `docs/projektplan/SECURITY_REPORT.md` holds no question another module left for this one; only the earlier
  run's own not-read rows for the registry formats.
- No build, test or request was run; every statement rests on reading the tree of commit `304ce25f3f`.
