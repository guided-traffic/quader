# Security review · module 14: Scanners, external processes, the format host

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time. The module reached the bound of four rounds while its last reviewer still named unread parts: they stand
under [Not reviewed](#not-reviewed).

## Scope

Scope: `internal/vuln` and `internal/malware` with every subpackage, `internal/{formathost,sidecar,scanreport}`,
`internal/api/scanlisten`, `internal/app/wire_scanner.go`, `cmd/quader-grype`;
`docs/security/{image-scanning,vulnerability-scanning,malware-scanning,clamav-definitions,scanner-replicas}.md`.
Focus: every `exec.Command` (`internal/vuln/imagescan/{analyser,grype}.go`): arguments, environment, directory and paths from
untrusted input, values starting with `-`, the inherited environment, temp directories, limits, the child's output parsed as
untrusted; the scanner links' mutual TLS (exact names, an empty expected name); scan tokens enforced on the scan listener;
scanner answers treated as untrusted (marking an image clean, findings for another image, markup or `javascript:` links reaching
the UI); the clamd client, the unpacker (traversal, links, bombs, depth), the model check (pickle opcodes, robustness, does it
ever load a model); the gate (fail-open when the scanner is down or the file too large, download before the verdict, bypass
through a virtual repository, a blob mount, a download link or the bastion); signature database updates (verification,
downgrade); advisory sync (sources, TLS, archives, markup); what the project's "plugin system" really is (`hashicorp/go-plugin`
is in `go.mod`: where is it used) and what a format implementation can do to the host.

## Findings

1 High · 5 Medium · 6 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-003](#sr-003) | High | Confirmed | The pickle walk does not count MARK opcodes against its value bound, so a small blob exhausts the worker's memory |
| [SR-034](#sr-034) | Medium | Confirmed | The zip walk of the malware scanner keeps a name of up to 64 KiB for each of 65,536 noted local headers |
| [SR-035](#sr-035) | Medium | Suspicion | The image layout sums layer sizes without an overflow check, so max_image_size and the spool hold can be passed |
| [SR-036](#sr-036) | Medium | Confirmed | A blob that passes any bound of ClamAV or of the unpacking is recorded clean when the model check reads it clean |
| [SR-037](#sr-037) | Medium | Confirmed | An image manifest with a model's artifactType is never scanned and passes the pull gate |
| [SR-038](#sr-038) | Medium | Confirmed | A namespace claim of any local repository makes a name internal in every other local repository |
| [SR-167](#sr-167) | Low | Confirmed | A tar inside a tar is split by the malware scanner without a depth bound |
| [SR-168](#sr-168) | Low | Confirmed | The image layer check does not count the holes of sparse tar entries |
| [SR-169](#sr-169) | Low | Suspicion | The worker holds a scanner's whole analysis in memory, 256 MiB per run and two runs at a time |
| [SR-170](#sr-170) | Low | Confirmed | The split of a large tar computes an entry's end without an overflow check and plans ranges outside the blob |
| [SR-171](#sr-171) | Low | Confirmed | Properties sent with a format upload that reads its body first are admitted by a repository-level annotate decision |
| [SR-172](#sr-172) | Low | Confirmed | A remote RPM repository passes any other upstream file through a Metadata route, past the malware gate |
| [SR-292](#sr-292) | Info | Confirmed | The check of the definition index's signature accepts non-zero padding before the separator |
| [SR-293](#sr-293) | Info | Suspicion | A range with several limit events is evaluated as below every limit, where the OSV schema asks for below any |

<a id="sr-003"></a>

### SR-003: The pickle walk does not count MARK opcodes against its value bound, so a small blob exhausts the worker's memory

- **Severity / CWE:** High / CWE-770
- **Status:** Confirmed (the walk, the bound, the wiring and the call from the worker's scan job were read; the
  memory figure is arithmetic, not measured; what the jobs framework does with the row after the worker
  was killed was not traced)
- **Fixed:** 2026-12-23, by the change "a crafted model file no longer ends the worker that checks it for malware" (R-MAL-044,
  R-MAL-047, Q-MAL-167 to Q-MAL-170). The builder traced the finding first: it held, and more than the marks was uncounted (the
  stack capacity a mark kept, the texts, the dict, tuple and dtype objects). Everything the walk keeps counts in bytes against one
  bound, a walk holds at most 96 MiB, and checks that need much memory take turns.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/modelcheck/pickle.go:303-311` (`walker.stackOp`, `case opMARK`),
  `pickle.go:26-35` (`maxValues`, `defaultMaxOpcodes`), `pickle.go:1006-1036` (`push`, `pop`, `popMark`);
  reached from `internal/malware/modelcheck/compressed.go:115-141` (`checkCompressed`) and from
  `internal/malware/job/job.go:576` (`work.model`), wired in `internal/app/wire_malware_job.go:74`
- **Description:** The model check walks a pickle's opcodes on a simulated stack. `push` counts every value
  in `w.st.count` and stops at `maxValues` (2^20). The MARK opcode reads that counter but never raises it:
  it appends the current stack (a 24-byte slice header) to `w.st.marks` and starts an empty stack. A stream
  of MARK opcodes alone therefore never reaches the value bound; the only bound left is the opcode budget,
  2^27 by default (the field is unexported, so production always runs the default). 2^27 slice headers are
  about 3.2 GiB, before the copies that `append` makes while it grows. The spec says of the same walk that
  "the stack and the marks hold 2^20 values" and that memory is bounded whatever the file's size
  (`docs/spec/malware-scanning.md`, R-MAL-044 text near line 1004); the code does not hold that.
- **Trigger condition:** A malware scanner is configured, so the worker runs the model check on every blob
  it scans. Whoever can store a blob in any repository (a member with write, or the content a remote
  repository caches from its upstream) stores a blob that the check recognises as a pickle: a plain stream
  that starts with the protocol opcode, a `data.pkl` of a PyTorch zip, a tar entry, or a compressed
  container whose decoded bytes start as a pickle (`checkCompressed` needs no file name). One opcode is one
  byte and compresses to almost nothing, so the stored blob is tens of kilobytes.
- **Impact:** The worker process passes the chart's memory limit (`deploy/helm/quader/values.yaml:180`,
  1Gi) and is killed; every background job of that replica stops with it (scans, mirror passes, cleanup).
  A killed process records no attempt for the row, so the blob is probably picked again after the restart
  (not traced). With `strict` malware settings, downloads of new content wait or are refused meanwhile.
- **Fix recommendation:** Count a mark as a value, and give the count back when the mark is popped:
  ```go
  case opMARK:
      if w.st.count+len(w.st.marks) >= maxValues {
          return true, pastBound("more values on the stack than the check keeps")
      }
  ```
  Use the same sum in `push`. Lower the default opcode budget only if a measurement asks for it.
- **Regression test:** `internal/malware/modelcheck`: a stream of the protocol opcode and `maxValues+1`
  MARK bytes (about 1 MiB, or a lowered bound for a test of bytes) must end `past_bound`; assert with
  `testing.AllocsPerRun` or `runtime.ReadMemStats` that the walk allocates less than a few MiB.
- **Dependencies:** R-MAL-044; H-3733 (a pickle burst holds a lane) is a different, documented effect

<a id="sr-034"></a>

### SR-034: The zip walk of the malware scanner keeps a name of up to 64 KiB for each of 65,536 noted local headers

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (the walk, its bound and the call from the scanner were read; the byte figures are
  arithmetic, not measured)
- **Fixed:** 2026-12-23, by the change "a crafted zip can no longer end the malware scanner, be scanned again for ever or hide a
  package from it" (package SRF-SCAN-1; R-MAL-007, Q-MAL-166, Q-MAL-172). The noted headers of a zip keep numbers only: the
  name's sum is a seeded hash and a name is read again from the blob when it is needed; 65,536 noted headers take about 7 MiB
  (measured). `scanZip` no longer keeps every opened range's body until the call ends.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/unpack/zip.go:390-421` (`zipStream.headers`, line 414 keeps the name),
  `zip.go:40-41` (`zipSeen`), reached from `internal/malware/unpack/unpack.go:178` and
  `internal/malware/scanner/service.go:432`
- **Description:** While the scanner streams a blob that starts with the zip magic, it notes every local
  file header it sees, at every byte offset, up to `zipSeen` (65,536) of them. For a member whose data
  starts as zstd it keeps the member's name as a string, and the name's length is the header's 16-bit
  field, so up to 65,535 bytes. Headers may overlap: a header needs 30 bytes of its own, and its name may
  be the bytes of the headers that follow. A blob of about 2 MB can therefore make the walk retain about
  65,536 names of 64 KiB each, 4.3 GiB, for the length of the call. The design note Q-MAL-166 estimates
  "some 6 MiB" for the noted headers; the name length was not part of that estimate.
- **Trigger condition:** A malware scanner is configured. Whoever can store a blob in any repository of any
  format (or the upstream of a remote repository) stores one that starts with the zip magic and holds
  overlapping local headers with long name lengths. No credential beyond write to one repository.
- **Impact:** The scanner's container passes its memory limit (512Mi in the chart) after some 8,000 noted
  headers and is killed. The call ends as a lost scanner and spends an attempt; the other call in flight
  in that pod is lost too. Repeated uploads keep the malware scanning down: with a strict gate new content
  is not served, with the default gate it is served unscanned (H-1110, H-1112).
- **Fix recommendation:** Do not keep the name bytes per header. Keep the offset and length and read the
  name again from the central directory, or cap the kept name at `MaxPartName` and count kept bytes against
  a budget that ends the walk with `LimitError{LimitMaxEntries}`.
- **Regression test:** `internal/malware/unpack`: a few hundred overlapping headers with a lowered
  `zipSeen`; assert that the bytes retained in `Zip.seen` stay below a fixed bound (kilobytes).
- **Dependencies:** Q-MAL-166; H-1110, H-1112

<a id="sr-035"></a>

### SR-035: The image layout sums layer sizes without an overflow check, so max_image_size and the spool hold can be passed

- **Severity / CWE:** Medium / CWE-190
- **Status:** Suspicion (the arithmetic and the admission are confirmed in the code; that a manifest with
  such sizes can be stored was verified as impossible for a local push and not verified for a remote
  repository, a mirror or an import, where the layers are not present when the manifest is stored)
- **Fixed:** 2026-12-23, by the change "a crafted image can no longer fill the image scanner's disk or keep it busy for minutes"
  (package SRF-IMG-1; R-VULN-036, R-OCI-013, R-ARCH-028, Q-VULN-399, Q-OCI-366). The builder showed the suspicion: for the
  test's manifests the old code asked for room for 5 bytes and for a negative number of bytes. `checkManifest`
  (`internal/vuln/imagescan/layout.go`) no longer wraps: a sum too large ends `image_too_large` and a negative config size
  `manifest_invalid`, before room is held or a blob is pulled. `manifest.Parse` refuses one digest named with two sizes (400
  `MANIFEST_INVALID` on a push; a remote does not store one).
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/vuln/imagescan/layout.go:189-210` (`checkManifest`, `total += l.Size`),
  `layout.go:135-139` (the admission of `total`), `internal/vuln/scanner/scanner.go:324-342`
- **Description:** `checkManifest` checks each layer's size for `>= 0` only and adds the sizes into an
  `int64`. Sizes that wrap to a small non-negative total pass `total > lim.MaxImageBytes`, and the spool
  admission holds only that small total plus 64 MiB. The config descriptor's size is not checked for a
  negative value either. The copy of each layer is bounded by its own claimed size, so real layers of any
  size are then written to the scanner's spool until the uncompressed budget (32 GiB by default) ends the
  check. The OCI parser's `ContentSize` saturates for exactly this reason ("the sizes are the pusher's
  claims"); the image scanning adds on its own and does not.
- **Trigger condition:** A manifest whose declared layer sizes do not match the stored blobs reaches the
  image scanning. A local push cannot store one (`checkReferences` in
  `internal/formats/oci/handlers_manifest.go:511-547` compares declared and stored sizes). Believed
  possible for an image a remote repository caches from an upstream that the attacker controls.
- **Impact:** The scanner writes far more than `max_image_size` (3 GiB) into a spool whose budget was not
  charged: other analyses end `scanner_disk_failed`, or the pod is evicted for its ephemeral storage.
  A layer that is not cached ends the attempt as a non-terminal `layer_missing`, which is tried again.
- **Fix recommendation:** Refuse before adding:
  ```go
  if l.Size < 0 || l.Size > lim.MaxImageBytes-total { return 0, tooLarge() }
  ```
  and refuse a negative config size in the same function.
- **Regression test:** `internal/vuln/imagescan`: a manifest of three layers whose sizes wrap to a few
  bytes must end `image_too_large`; a manifest with a negative config size must be refused. Bytes only.
- **Dependencies:** none

<a id="sr-036"></a>

### SR-036: A blob that passes any bound of ClamAV or of the unpacking is recorded clean when the model check reads it clean

- **Severity / CWE:** Medium / CWE-693
- **Status:** Confirmed for the scanner's own bound `unpack_depth` (every step is Quader's code and was read:
  the unpacking, the answer, the worker's mapping, the model check of a zip, the combination, the gate).
  Suspicion for clamd's own bounds (`MaxFiles`, `MaxRecursion`): the mapping of its heuristics was read,
  clamd was not run
- **Fixed:** 2026-12-23, by the change "a model file the malware scanner could not read counts as checked only when its size was
  the only reason" (package SRF-MALWARE-1; R-MAL-008, R-MAL-044, R-MAL-046, Q-MAL-176, Q-MAL-177). The model check stands in for
  ClamAV only when the engine stopped at a bound of size (`too_large`, or `limits_exceeded` at `max_file_size`, `max_scan_size`
  or `max_stream_length`) and only for a file that is a model from its first byte to its last (`Limit.ofSize`,
  `ModelCheck.Whole`, `torchRecord`); every other bound keeps the file `unscannable`. The builder read the source of 27 PyTorch
  releases, 1.4.1 to 2.16.0, and ran real files of 2.10 and 2.15. A large entry of a split tar is judged the same way. H-4776 is
  narrowed: `infected` is recorded at once, `clean` and `unscannable` still wait for the model check. What stays: H-4871 (a
  large checkpoint that a tool zipped again, one of more than 10,000 storages below 1 GiB, and a record a future PyTorch adds
  are held until a release) and H-3060 (68 crafted bytes reach `max_scan_size`, and such a file is judged by its structure
  alone).
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/malware.go:269-270` (`Combine`), `internal/malware/job/job.go:737-741`
  (`work.verdict`: every reason but `encrypted` becomes `limits_exceeded`), `job.go:684-692` (`one`),
  `internal/malware/modelcheck/zip.go:52-87` and `124-161` (`checkZip`, `pytorchArchive`: only the members
  `<folder>/data.pkl` are read), `internal/malware/unpack/unpack.go:224-227` (`decompress`, `unpack_depth`),
  `internal/malware/unpack/zip.go:117-141` (`zipMember` walks a zstd member at level 1),
  `internal/malware/scanner/service.go:636-646` and `727-737` (`failure`, `outcome.answer`)
- **Description:** `Combine` turns ClamAV's `unscannable` into `clean` whenever the reason is `too_large` or
  `limits_exceeded` and the model check says `clean`. The decision behind it (Q-MAL-143) speaks of a model
  file "ClamAV could not open for its size". The code does not look at which bound was passed: the worker
  maps every unscannable reason except `encrypted` to `limits_exceeded`, so `max_recursion`, `max_files`,
  `max_scan_time`, `mail_structure`, `max_entries`, `unpack_depth`, `unreadable_content` and `other` are
  promoted too. Nor does it ask whether the model check read the bytes ClamAV could not: a zip counts as a
  PyTorch archive as soon as its first member lies in a folder and a member `<folder>/data.pkl` exists, and
  the check then walks that one pickle and no other member. `CombineTar` in the same file refuses exactly
  this ("the model check did not read what ClamAV could not"); `Combine` does not. H-3060 documents the
  size case for files above 1 GiB or 4 GiB; this path needs a file of a few kilobytes.
- **Trigger condition:** A malware scanner is configured. Whoever can store a blob in any repository (a
  member with write, or the upstream of a remote) stores a zip with a small harmless `<folder>/data.pkl`
  and one stored member that is a zstd stream of three nested zstd levels around a payload. clamd reads no
  zstd and finds nothing; the scanner's second read ends with `unpack_depth`; the model check answers
  `clean`. With clamd's own bounds the payload can be a plain member behind more files than `MaxFiles`.
- **Impact:** The verdict is `clean` with the scanner `malware-model-check`. Where the gate is strict
  (the installation's switch or a repository's setting) the blob is served although nothing checked the
  payload; without this row it would be refused as `malware_not_checked` until an auditor releases it.
  With the default gate the file's status reads clean instead of not checkable.
- **Fix recommendation:** Promote only where size was the bound and the model check covered the file:
  ```go
  case o.State == StateUnscannable && m.Verdict == ModelClean && m.Whole &&
      (o.Reason == ReasonTooLarge || o.Limit == LimitMaxScanSize || o.Limit == LimitMaxFileSize):
  ```
  Set `Whole` in the model check only where the form accounts for every byte ClamAV missed: a pickle, a
  GGUF or safetensors file, a tar whose every entry is one, and a PyTorch zip only when its directory
  names nothing but the records torch writes (`data.pkl`, `data/<n>`, `version`, `byteorder`, ...).
- **Regression test:** `internal/malware`: a table over every `Limit` with `ModelClean`; only the size
  bounds may give `StateClean`. `internal/malware/modelcheck`: a zip of `a/data.pkl` and `a/other.bin`
  must not be `Whole`. Bytes, microseconds; no new e2e case.
- **Dependencies:** H-3060 (the documented size case), Q-MAL-143, R-MAL-044, H-1110 and H-1112 (the default
  gate); shares the reasoning of `CombineTar`

<a id="sr-037"></a>

### SR-037: An image manifest with a model's artifactType is never scanned and passes the pull gate

- **Severity / CWE:** Medium / CWE-693
- **Status:** Confirmed for the classification, the discovery and the gate (code and SQL read). Suspicion
  for the runtimes: that containerd and Docker Engine ignore `artifactType` on an image manifest with a
  normal image config is known behaviour, not run here
- **Fixed:** 2026-12-23, by the change "an image is scanned for vulnerabilities also when its manifest calls itself a model"
  (package SRF-OCI-1; R-OCI-047, R-VULN-059, Q-OCI-364). It held as reported: every disguised shape was no image on the old
  code. An `artifactType` never exempts a manifest from the scan, and a model's config exempts only while no layer has an image
  layer's type (`IsImage`, `internal/formats/oci/signatures_gate.go`); the kind shown follows the recorded column. A manifest
  stored before the fix keeps its flag until it is deleted and stored again. Found beside it and not this finding's: a manifest
  whose layers are `application/vnd.erofs.layer.*`, which containerd 2.4 unpacks (read in its source, not run), is no image to
  the rule whatever its config says; the package SRF-EROFS-1 landed on 2026-12-23 ("an image whose layers are EROFS file systems
  enters the vulnerability scan like every other image"; Q-OCI-367): such a manifest is an image and is held until its scan. Its
  builder found by a run that the scan itself does not hold: an EROFS layer begins with 1,024 zero bytes, a tar's end mark, so
  the walk reads an empty archive, and Trivy then answers an analysis with no package (H-4851); the plan's package SRF-EROFS-2
  closed that on 2026-12-24: the scan reads six tar layer types only and holds each layer to the image's configuration
  (Q-VULN-400); what stays is H-4852 and H-4853.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/formats/oci/signatures_gate.go:133-136` (`IsImage`),
  `internal/formats/oci/manifest/model.go:63-71` (`PackagingOf`: the artifactType alone names a model),
  `model.go:75-90` (`ModelPackaging`), `internal/formats/oci/hooks.go:296` (`Image: IsImage(m)`),
  `internal/meta/postgres/queries/vuln_image.sql:16` (`VulnImageDiscover ... AND m.image`), `:305`
  (`VulnImageVerdict`), `internal/vuln/enforce/enforce.go:393` (`Complete: v.Detected || !v.Image || ...`)
- **Description:** `IsImage` answers false first of all for a manifest `ModelPackaging` names a model, and
  `PackagingOf` names one by the manifest's `artifactType` alone (the ModelPack and KitOps manifest types,
  or a model config type written as artifactType), whatever the config and the layers are. A manifest
  with such an artifactType, the config type `application/vnd.oci.image.config.v1+json` and ordinary image
  layers is therefore recorded with `image = false`. The discovery selects by that column alone, so the
  image gets no scan row; the gate of a pull treats what is no image as complete data, so `onMissingData:
  block` does not hold it, and no finding can ever block it. A runtime reads the config and the layers
  and runs the image. The discovery's own comment states the rule that is broken: what is left out is
  left out "by what it holds, never by a subject or an artifact type a runnable image could carry as
  well". The push path does not refuse the combination (no caller of `ModelPackaging` validates it).
- **Trigger condition:** Whoever may push to an OCI repository, or the upstream of a remote OCI
  repository, adds one field to the manifest of a runnable image. No further right is needed.
- **Impact:** The image is pulled without a vulnerability scan in a repository that refuses unscanned
  images, shows as "Not an image" instead of a scan state, and carries no findings, grades or blocks.
- **Fix recommendation:** Let the config decide, as the comment of `PackagingOf` says a runtime does:
  ```go
  model := m.Config != nil && manifest.ModelConfigPackaging(m.Config.MediaType) != ""
  if !model && manifest.ModelPackaging(m) != "" && m.Config != nil && runtimeConfigType(m.Config.MediaType) {
      // a model's artifactType on an image's config: still an image
  }
  ```
  that is, exempt a model only when its config is a model's; an artifactType never exempts a manifest
  whose config a runtime reads. Recompute `oci_manifests.image` for stored rows.
- **Regression test:** `internal/formats/oci`: `IsImage` of a manifest with a ModelPack artifactType, an
  OCI image config and one `tar+gzip` layer must be true; the same with a model config stays false.
  Bytes; no scan, no cluster.
- **Dependencies:** Q-VULN-366, R-VULN-059, R-OCI-047, Q-VULN-271; none of the other findings

<a id="sr-038"></a>

### SR-038: A namespace claim of any local repository makes a name internal in every other local repository

- **Severity / CWE:** Medium / CWE-863 (incorrect authorization)
- **Status:** Confirmed for the code path (claim lookup, scope, resolution of findings, the SQL read of a
  commit). Not verified: that every format with package names has `local.autoClaim` on by default (the comment
  at `internal/repository/store.go:145` says so, the catalogue was not read), and who may write a manual claim.
- **Fixed:** 2026-12-24, by the change "a team's name claim no longer hides public security findings in repositories it has
  nothing to do with" (package SRF-CLAIM-1; R-VULN-010, R-VULN-011, R-VULN-015, R-REPO-018, R-REPO-023, Q-VULN-401, Q-VULN-402).
  A claim makes a name internal in the repository that holds it and in the local repositories that share a virtual repository of
  the format with it, nested ones included; a `global` claim counts everywhere. The evaluation, the report and the download gate
  ask this one rule. The names are evaluated again in the transaction of whatever puts a claim in effect or takes it out. The
  matches of claimed names stay installation-wide: they warn and hide nothing. Measured by the builder: the query that queues
  the claimed names took 25 s with 1,000 prefixes against 250,000 affected names, now 0.03 to 0.15 s; what the claims cost a
  commit on a large installation is planned, not measured. What stays is H-4969: a Debian or Alpine name follows at the next
  change of its advisory, a new version or the rescan. H-313 is narrowed.
- **Module:** Scanners, external processes, the format host
- **Location:** 
  - `internal/vuln/evaluate/scope.go:70-71` (`ClaimHolder.counts`: class local, same format, not `always`)
  - `internal/vuln/evaluate/scope.go:104-141` (`ClaimRule.Claim`: the first holder that counts decides)
  - `internal/vuln/evaluate/scope.go:271-283` (`scopeOf`), `:332-339` (local with `auto` is undecided)
  - `internal/repository/routing.go:497-516` (`ClaimsFor`), `internal/repository/claims.go:240-258`
    (`claimIndex.lookup`: every claim of the format, no filter by project, scope or reach)
  - `internal/meta/postgres/queries/vuln_evaluate.sql:476-490` (`VulnClaimHolders`: format and class only)
  - `internal/vuln/evaluate/engine.go:341-359` (`found` stays nil unless the scope is matched)
  - `internal/vuln/evaluate/engine.go:463-482` (`apply` resolves every live finding that is not in `found`)
  - `internal/vuln/evaluate/inscope.go:17-31` (`InScope`: the missing-data check skips an internal name)
  - `internal/repository/routing.go:845-869` (`AutoClaim`: a first publish claims the name)
- **Description:** For a local repository with `matchPublicAdvisories: auto` the evaluation asks
  `ClaimRule.Claim` whether the name is internal. The rule takes every namespace claim of the format in the
  whole installation and returns true when one holder is a local repository of the format that does not set
  `always`. It does not ask whether that holder has anything to do with the repository under evaluation: no
  shared project, no shared virtual repository, no claim scope. The client audits were narrowed to the
  holders a request reaches (`Reach`, Q-VULN-301); the evaluation of stored versions, the download gate's
  missing-data check and the report kept the installation-wide rule. With an internal scope `found` stays
  nil, and `apply` resolves every live finding of the version with `no_longer_affected`, a blocked finding
  and a malicious-package finding included. A first publish with auto claim writes the claim that does this,
  and `AutoClaim` refuses only when a claim that is in effect in a shared virtual repository covers the name.
  So a principal who may deploy into one local repository decides what the scanner reports for the same name
  in every other project's local repositories.
- **Trigger condition:** Repository B (project P2, local, `auto`) holds a version of a public package under
  its public name with an open or blocked finding, for example a vendored copy. No claim covers the name. A
  principal with `deploy` on any local repository A of the same format in another project publishes any
  package of that name for the first time; the auto claim is written. At the next evaluation of the name
  (an advisory change, a rescan, a commit of the name) B's scope reads `internal`.
- **Impact:** B's findings for the name resolve, a triager's block and a malicious-package block lift, and
  `onMissingData: block` no longer holds the name in B. The download gate of B then serves a version that an
  advisory marks as vulnerable or malicious. The only trace is the event `vulnerability.claimed_name_match`
  and the state `internal` in B's report; nobody of project P2 acted. H-313 names the effect for a team's own
  claim ("vendoring under claims"), not that a deployer of an unrelated project can cause it.
- **Fix recommendation:** Let a claim decide for a stored version only when its holder reaches the evaluated
  repository: the repository itself, a local repository that shares a virtual repository with it (the set
  `Reach` already computes for the audits), or a claim an instance administrator made installation-wide.
  A members-scope auto claim of an unrelated repository must not change another repository's scope. Until
  then, name the cross-project case in `docs/security/vulnerability-scanning.md` under H-313.
- **Regression test:** `internal/vuln/evaluate`, in process: two local repositories of one format in two
  projects without a shared virtual repository, a claim of the name in A, a stored version of the name in B
  and a matching advisory. Assert that B's scope is `ScopeMatched` and that the finding stays open after an
  evaluation. A second case with a shared virtual repository keeps today's behaviour. Bytes of data, seconds.
- **Dependencies:** R-VULN-010, Q-VULN-301, R-REPO-023, H-313, H-481 (claim index lag, a different effect).

<a id="sr-167"></a>

### SR-167: A tar inside a tar is split by the malware scanner without a depth bound

- **Severity / CWE:** Low / CWE-674
- **Status:** Confirmed for the missing bound (code read); Suspicion for the cost figures (not measured)
- **Fixed:** 2026-12-23, with SR-034, by the change "a crafted zip can no longer end the malware scanner, be scanned again for
  ever or hide a package from it" (package SRF-SCAN-1; R-MAL-008, Q-MAL-173): a ninth tar inside eight others ends
  `unpack_depth`.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/unpack/unpack.go:383-427` (`walker.tar`, `walker.tarEntries`, line 423
  calls `w.walk` with the same `depth`), `unpack.go:49-50` (`MaxDepth`)
- **Description:** `MaxDepth` (3) counts decompression and `ar` levels. Splitting a tar costs no level:
  `tarEntries` walks each entry at the depth it was given, and an entry that is a tar is split again. The
  nesting is bounded only by `max_entries` (5,000,000) and by the bytes, 512 per level, which compress very
  well inside the one zstd or gzip level. Every block of level k is read through k stacked readers, so the
  read cost grows with the square of the nesting, and each level holds a reader and a stack frame.
- **Trigger condition:** A malware scanner is configured; whoever can store a blob (or a remote's upstream)
  stores a compressed tar of deeply nested tars, a few megabytes on the wire.
- **Impact:** One scan slot (two per pod by default) works at full CPU until `read_timeout` plus
  `scan_timeout` (15 minutes) on every attempt, with several hundred MiB of memory against a 512Mi limit;
  in principle Go's stack limit ends the process, which no `recover` catches.
- **Fix recommendation:** Count the nesting of tars with a bound of its own (8 is ample) and end the walk
  with `LimitError{LimitUnpackDepth}`, as the `ar` branch does.
- **Regression test:** `internal/malware/unpack`: 20 tars nested in one another (10 KiB) must end
  `unpack_depth`.
- **Dependencies:** H-2540, H-2541 (other documented limits of the unpacking)

<a id="sr-168"></a>

### SR-168: The image layer check does not count the holes of sparse tar entries

- **Severity / CWE:** Low / CWE-409
- **Status:** Confirmed for the check (code read); what Trivy and Syft do with such an entry afterwards was
  not verified
- **Fixed:** 2026-12-23, with SR-035, by the change "a crafted image can no longer fill the image scanner's disk or keep it busy
  for minutes" (package SRF-IMG-1). Shown on the old code: a layer with one sparse entry of 1 PiB ran until the test's deadline.
  An entry costs the larger of its logical size and its bytes in the stream, and one that is too large is refused by its header.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/vuln/imagescan/layout.go:274-321` (`checkLayer`: the `countingReader` of line
  286 sits below `tar.NewReader`, line 311 discards the entry through the tar reader)
- **Description:** The budget of uncompressed bytes is counted on the decompressed stream. A GNU or PAX
  sparse entry has a logical size far above its bytes in the stream; `archive/tar` hands out the holes as
  zeros that the counter never sees. The check then discards up to the entry's logical size, exabytes in
  the header's terms, and only the pull's timeout ends it. The malware unpacker handles the same case
  (`entryReader.sparse`); the image check does not. `Contents.Uncompressed`, the room held for the
  analyser, does not include the holes either.
- **Trigger condition:** Whoever may push an image to a repository whose images are scanned (or the
  upstream of a remote OCI repository) stores a layer of a few hundred bytes with one sparse entry.
- **Impact:** A scanner slot (one per pod by default) is busy for the whole `pull_timeout` (10 minutes);
  the result `timeout` is not terminal, so every attempt repeats it. Image scanning is delayed for all.
- **Fix recommendation:** Wrap the tar reader's entry in a reader that charges the same budget, or refuse
  an entry whose `h.Size` exceeds what the budget has left before discarding it.
- **Regression test:** `internal/vuln/imagescan`: a layer with one sparse entry of a logical 1 TiB and a
  budget of 1 MiB must end `decompressed_size` within milliseconds.
- **Dependencies:** H-1044 (an image can end an analysis on every attempt)

<a id="sr-169"></a>

### SR-169: The worker holds a scanner's whole analysis in memory, 256 MiB per run and two runs at a time

- **Severity / CWE:** Low / CWE-770
- **Status:** Suspicion (the reads and the bounds are in the code; the peak was not measured, and how large
  an analysis a crafted image yields from Trivy or Syft was not tried)
- **Fixed:** 2026-12-24, by the change "an image with an enormous package list can no longer exhaust the memory of the worker
  that receives its analysis" (package SRL-ANALYSIS-1; R-VULN-041, R-VULN-043, Q-VULN-403, Q-VULN-404). The worker keeps the
  scanner's gzip as it arrives, at most 64 MiB, and checks the document as a stream; one token may have at most 4 MiB. The
  builder measured the heap of one answer, one run each: 900,000 packages of 215 MiB decoded took 788 MiB before and 59 MiB now,
  still accepted; one string of 200 MiB 793 and 13 MiB, refused. The analyses of two real large images stay far below every
  bound. Against the plan: the bound of a token covers white space and the member names on the path to a value too, and a call
  holds up to three times 64 MiB for a moment, not twice, since the database driver copies the gzip at the write (read, not
  measured). Not verified: the memory of a whole worker pod, and how large an analysis an image can be made to yield.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/vuln/imagescan/client.go:258-290` (`readAnalysis`, `io.ReadAll` of up to 256 MiB),
  `internal/vuln/imagescan/service.go:500-600` (`analyse`: `CheckAnalysis`, `gzipBytes`),
  `internal/vuln/imagescan/analysis.go:34-70`
- **Description:** The worker reads the analysis with `io.ReadAll`, whose growing buffer holds the old and
  the new copy for a moment, then walks it and compresses it into a second buffer. The size of the document
  follows the image: an image whose package databases list very many packages yields a large CycloneDX
  document, and the scanner passes on up to 256 MiB. The job's default concurrency is 2, the worker's
  memory limit in the chart is 1Gi, and the chart's comment counts only the detection's analyser.
- **Trigger condition:** Whoever may push images to a scanned repository pushes two images whose package
  lists are very large; or a scanner unit that was taken over answers with documents of the full size.
- **Impact:** The worker may pass its memory limit and be killed, with every background job of the
  replica; the runs are taken again after the restart.
- **Fix recommendation:** Stream the answer into a spool file with the bound, walk and compress it from
  there; or lower the bound to what the store accepts (the stored analysis is at most 64 MiB compressed)
  and count the worker's share in the chart's limit.
- **Regression test:** `internal/vuln/imagescan`: `checkAnalysis` and the read with a lowered bound
  (kilobytes) on a reader, asserting no buffer above the bound; the chart's limit is a measurement.
- **Dependencies:** H-1181, H-1035 (a taken-over scanner), H-1044

<a id="sr-170"></a>

### SR-170: The split of a large tar computes an entry's end without an overflow check and plans ranges outside the blob

- **Severity / CWE:** Low / CWE-190
- **Status:** Confirmed for the arithmetic and the path to the scanner's refusal (Go's `archive/tar` accepts
  a size up to 2^63-1 in base-256 or in a pax record; that source was recalled, not opened)
- **Fixed:** 2026-12-23, by the change that fixed SR-003 and SR-004 (`walkTar`, `Tar.Split`): the builder of SRF-SCAN-1 read the
  code after that landing and found the overflow closed; `TestR_MAL_047_ATarsSizeIsNoOffsetPastTheBlob` covers it.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/modelcheck/tar.go:164` (`walkTar`: `roundBlock(data + h.Size)`),
  `tar.go:215` (`roundBlock`), `tar.go:221-242` (`Tar.Split`: `from = min(e.End, t.Size)`, the sum, no look
  at `Complete`), `internal/malware/job/job.go:512-523` (`work.plan`),
  `internal/malware/scanner/service.go:340-355` (`checkRanges`)
- **Description:** For an entry whose declared size is near 2^63 the sum `data + h.Size` wraps, so `End` is
  a large negative number. The walk ends at the next header (not complete), but `Split` does not ask for a
  complete walk: it takes `from` as the negative end and adds a last range with a negative offset and a
  size that wraps too; the sum of the ranges is then negative and passes the `maxBytes` check. The worker
  sends these ranges, the scanner refuses the call as `malformed_request`, which is terminal.
- **Trigger condition:** A malware scanner is configured. Whoever can store a blob above
  `malware.scanner.max_file_size` (1 GiB by default) stores a tar whose first large entry declares such a
  size.
- **Impact:** The blob ends `failed` with the code `malformed_request` on the first attempt, a code that
  names a defect of the worker, where a truncated tar should end `unscannable`. No bypass: a strict gate
  refuses a failed blob as it refuses an unscannable one.
- **Fix recommendation:** In `walkTar` treat `h.Size > math.MaxInt64-tarBlock-data` as the end of the walk
  (not complete), and let `Split` return false for ranges with `Offset < 0`, `Size <= 0` or past `t.Size`.
- **Regression test:** `internal/malware/modelcheck`: a tar of two header blocks, the second with a
  base-256 size of 2^63-1, read through a `Source` that claims a large size; `Split` must give no range
  with a negative offset. Bytes.
- **Dependencies:** H-3180, H-3181 (the documented limits of the split); R-MAL-046

<a id="sr-171"></a>

### SR-171: Properties sent with a format upload that reads its body first are admitted by a repository-level annotate decision

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed for NuGet push, NuGet symbols push, the Debian upload and the Terraform module upload (the
  order spool -> authorize read in each handler, the host's decision and the engine's match traced). Not traced: the
  other formats whose first `Spool` stands before their first `Authorize` by a line comparison only
  (`pypi/upload.go`, `go/upload.go`, `composer/upload.go`, `rubygems/push.go`, `conan/upload.go`,
  `huggingface/commit.go`, `npm/deploy.go`, `helm/upload.go`, `helm/upload_prov.go`).
- **Fixed:** 2026-12-23, with SR-019, by the changes "a package is stored only after the permission on its own name was decided"
  and "an RPM package whose architecture would hide its name from the permission check is refused" (package SRF-HOST-1):
  properties sent with an upload are decided on the package and path that are stored, before anything is written.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/formathost/properties.go:36-70` (`readProperties`, the fallback at line 60-62);
  `internal/formathost/ingest.go:85-90` (`ingestor.Spool` decides the properties before the body);
  `internal/formathost/ingest.go:426-434` (`ingestor.commit` takes the cached answer);
  `internal/authz/decide.go:389` (`repoLevel`), `internal/authz/pattern.go:218-222` (`resourceSet.matchesIn`);
  `internal/formats/nuget/handlers_publish.go:40` before `:54`, `internal/formats/nuget/handlers_symbols.go:82`
  before `:91`, `internal/formats/deb/handlers_upload.go:123` before `:136`,
  `internal/formats/terraform/upload.go:55` before `:69`
- **Description:** A deploy's properties (`Quader-Properties`, matrix parameters) need `annotate` besides `deploy`.
  The host decides it once per request, at the first `Spool`, on the coordinates the format has authorized so far.
  A format whose package and path stand in the body (a `.nupkg`, a `.deb`, a module archive) must spool first, so
  at that moment the request has no recorded deploy decision and `readProperties` falls back to the coordinate
  of the repository (no package, no path). The engine treats that coordinate as repository level: every grant and
  every token scope of the repository matches it, whatever package or path patterns they carry. The answer is
  cached in the request (`st.props.done`) and `commit` only reads it; `annotate` is never decided on the package
  and path the file is then committed at. `recheck` decides the recorded coordinates again, the repository-level
  one included, so it does not close the gap either. The spec (storage.md R-STOR-009) and
  `docs/security/item-properties.md:15` say that a format's upload decides `annotate` on every coordinate the
  format authorized the write on; the code comment alone names the fallback. No `H-` gap covers it.
- **Trigger condition:** An authenticated subject that holds `deploy` on the package it pushes and `annotate` in the
  same repository only through a grant or a token scope narrowed to other packages or paths. It pushes through one
  of the routes above and sends properties with the request. No special configuration.
- **Impact:** Properties are written to the lead file of an item the caller may not annotate, in a repository where
  the administrator narrowed `annotate` by pattern. The audit event of the decision names the repository, not the
  item. Properties do not change what a client resolves, and the reserved namespaces stay closed, so the effect is
  forged descriptive metadata (labels a pipeline or a person may trust), not content.
- **Fix recommendation:** Decide `annotate` where the coordinate is known. In `ingestor.commit` (and `Link`), when
  the request carries properties, decide `annotate` on the committed path's coordinate before the transaction, as
  `recheck` does for the write:

  ```go
  if len(props) > 0 {
      c := coordinate(rq, formats.Target{Package: pkg, Version: ver, Path: c.Path,
          Actions: []formats.Action{formats.ActionAnnotate}})
      if d := i.h.o.Decider.DecideOn(ctx, rq.Index, rq.Subject, c); !d.Allowed() {
          return formats.Committed{}, d.Err()
      }
  }
  ```

  The early repository-level decision may stay as the cheap refusal before the body is read; it must not be the
  only one. Take package and version from the recorded deploy decision that covers `c.Path`.
- **Regression test:** `internal/formathost` (or the format kit with the test format in a spool-first variant): a
  subject with `deploy` on all and `annotate` on pattern `a/*`; a request with the properties header spools, then
  authorizes and commits `b/x`. Expect `403` and no property row. A few bytes, in process, milliseconds.
- **Dependencies:** [SR-019](module-08-os-and-infrastructure-formats.md#sr-019) (the
  same place gets the check); storage.md R-STOR-009; `docs/security/item-properties.md`

<a id="sr-172"></a>

### SR-172: A remote RPM repository passes any other upstream file through a Metadata route, past the malware gate

- **Severity / CWE:** Low / CWE-693 (protection mechanism failure)
- **Status:** Confirmed for the route kind, the handler, the storage path and the gate's condition. Not
  verified: the pass-through routes of the other formats (only Debian's `dists/` was compared, whose index
  files are bound to the digests of the stored release; `internal/formats/deb/handlers_remote.go` was not
  read), and the engine's own bounds on such a document beyond the format's 16 MiB.
- **Fixed:** 2026-12-25, by the change "a remote RPM repository passes on only packages, metadata, key files, .treeinfo and
  .discinfo, and answers 404 for every other file of the tree" (package SRL-RPMFILES-1; R-RPM-014 to R-RPM-016, Q-RPM-680). A
  key file is known by its content, the two text files by their name; the `404` names the generic remote, which serves any file
  of the tree, scanned. Unit tests and cases of the integration areas `rpmremote` and `rpmvirtual` hold it. Of 28 published key
  files the builder read, the 27 armored ones pass. The few documents below `repodata/` that this change still passed on unread
  are read since SRF-RPMREPODATA-1 (Q-RPM-6120 of [rpm.md](../../spec/formats/rpm.md)).
- **Module:** Scanners, external processes, the format host
- **Location:** 
  - `internal/formats/rpm/routes.go:124-128` (`routeFileGet`, template `/{path...}`, `Kind: formats.Metadata`)
  - `internal/formats/rpm/handlers.go:173-183` (`handleFile`: remote and virtual)
  - `internal/formats/rpm/remote_handlers.go:27-46` (`serveRemote`), `:86-103` (`serveRemoteDocument`)
  - `internal/formats/rpm/paths.go:81-124` (`parsePath`: `kindOther` is every valid path that is nothing else)
  - `internal/formats/rpm/handlers_virtual.go:255-275` (`serveVirtualFile`)
  - `internal/formathost/malware.go:21-24` (`gatesDownload`: only a route of kind `Download` is asked)
  - `internal/proxy/metadata.go:621` (a document is committed as a blob, not as an item)
  - `internal/malware/job/hooks.go` (`OnCommit`: a scan row exists only for an item)
- **Description:** The catch-all route of the RPM format answers every path that is no package, no repodata
  file and no member path. On a remote it fetches the upstream's file as a metadata document and writes its
  bytes to the client with the upstream's media type or `application/octet-stream`. A document is stored as a
  blob without an item, so the malware job never gets a scan row for it, and the route's kind is `Metadata`,
  so the gate is not asked either. The spec means key files, `.treeinfo` and installer images
  (`docs/spec/formats/rpm.md:621`), but the handler holds the path to no list: any file of the upstream's
  tree up to `MaxDocumentBytes` (16 MiB, `internal/formats/rpm/format.go:40`) is served. Q-MAL-51 says a
  format that serves a download through a route of another kind escapes the gate and that the kit's check 7
  refuses this for a stored item; this file is not a stored item, so the check does not see it. Round 1
  listed the gate as sound with the note that the routes' kinds per format were not checked; this is the
  counter-example.
- **Trigger condition:** A remote RPM repository whose upstream (or anyone who can place a file in the
  upstream's tree) serves an executable or an archive of up to 16 MiB at a path outside `Packages/` and
  `repodata/`. A reader of the remote, or of a virtual repository without endpoint rules that contains it,
  requests that path. The strict gate (`malware.gate`, R-MAL-013) is on.
- **Impact:** Content of an upstream reaches clients under the installation's name without a verdict and
  without a scan, where the operator configured that only checked content is served. No access check is
  passed: the reader needs `read`. Installer images above 16 MiB are refused by the size bound.
- **Fix recommendation:** Hold `kindOther` on a remote to the names the spec lists (key files at a tree's
  top, `.treeinfo`, `.discinfo`, `media.1/*`, `comps` files) and answer the rest with 404, or store such a
  file as an item and serve it through `Items().Serve` on a route of kind `Download` so that scan and gate
  apply. Then ask the same question for every format's catch-all or pass-through route.
- **Regression test:** `internal/formats/rpm`, a table test over `Routes()` and `parsePath`: a path of
  `kindOther` that is not on the list answers 404 on a remote. In the format contract's kit, one check for
  every format: a route that passes upstream bytes through without the digest of a stored index is of kind
  `Download`. Unit tier, no data, milliseconds; nothing is added to a client leg.
- **Dependencies:** Q-MAL-51, R-MAL-013, R-RPM-014, Q-RPM-34, H-3610; [SR-037](#sr-037) is the same class of escape for OCI.

<a id="sr-292"></a>

### SR-292: The check of the definition index's signature accepts non-zero padding before the separator

- **Severity / CWE:** Info / CWE-347
- **Status:** Confirmed in the code; not compared with libclamav, whose behaviour the comment follows
- **Fixed:** 2026-12-25, closed by documentation, by the change "the check of a ClamAV index signature says which octets it does
  not hold to a value, and why" (R-MAL-033). The final hash binds the index and its salt, and a stricter check could refuse a
  genuine set of definitions. Nothing in the product changed.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/malware/database/verify.go:163-166` (`bytes.IndexByte(data, 0x01)`)
- **Description:** The EMSA-PSS check of the `.cld` index looks for the first 0x01 octet of the unmasked
  block and checks the salt's length behind it. RFC 8017 section 9.1.2 step 10 requires every octet before
  the separator to be zero. The hash comparison still binds the message, so no forgery follows.
- **Trigger condition:** none known; a hardening note.
- **Impact:** None today. The check is looser than the standard's, which matters only together with
  another flaw.
- **Fix recommendation:** Refuse when any octet of `data[:one]` is not zero.
- **Regression test:** `internal/malware/database`: a block with one non-zero padding octet is refused.
- **Dependencies:** H-1163

<a id="sr-293"></a>

### SR-293: A range with several limit events is evaluated as below every limit, where the OSV schema asks for below any

- **Severity / CWE:** Info / CWE-697
- **Status:** Suspicion. Verified: the code path. Not verified: the OSV schema's evaluation text was recalled, not
  opened (its `BeforeLimits` returns true when the version is below any `limit` of the range), and no record of a
  real source with several `limit` events in a `SEMVER` or `ECOSYSTEM` range is known to me (`GIT` ranges, where
  several limits are common, are ignored by the matcher).
- **Fixed:** 2026-12-25, by the change "an advisory that names several upper limits, or "*" as a limit, now matches every
  version it covers" (package SRI-OSVLIMIT-1; R-VULN-006, R-VULN-009, Q-VULN-500). Where a record is read, the highest of
  several limits stays and `*` drops them all, so the matcher and the audits of npm, Composer and NuGet agree without a change
  of their own. Every ecosystem's advisories are imported again in full once. A unit test holds it.
- **Module:** Scanners, external processes, the format host
- **Location:** `internal/vuln/match/affects.go:123-135` (`evalSorted`, case `advisory.EventLimit`)
- **Description:** `evalSorted` walks the sorted events and returns "not affected" at the first `limit` whose
  version is at or below the version asked. With two limits, a version between them is therefore outside the range.
  The schema's rule, as recalled, keeps it inside: it is below one of the limits. For one limit both readings agree.
- **Trigger condition:** An advisory record whose `SEMVER` or `ECOSYSTEM` range carries more than one `limit` event,
  from an advisory source or the mirror repository; a package version between the lowest and the highest limit.
- **Impact:** A missed match: the version gets no finding and no block from that record. No way to add a match.
- **Fix recommendation:** Evaluate the limits first, as the schema does: with at least one `limit` event, the
  version is outside the range only if it is at or above every limit (`*` counts as above everything); then run
  the interval walk without the early return.
- **Regression test:** `internal/vuln/match`: a table case with events `introduced 0`, `limit 1.0.0`,
  `limit 2.0.0` and version `1.5.0`; expect affected. Bytes, microseconds.
- **Dependencies:** H-478 (`docs/security/vulnerability-scanning.md`); none among the findings

Reported here as well and kept with another module's finding of the same flaw: "The model check reads a zip member's local
header at an offset it has not checked against the blob's size" in [SR-004](sweep-12-caller-number-unchecked.md#sr-004); "The
format host commits a format's write when the request recorded no write decision" in
[SR-019](module-08-os-and-infrastructure-formats.md#sr-019).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-1110, H-1112 | With the default (not strict) gate a pending, unscannable or failed blob is served | Low | `internal/malware/malware.go` (`Decide`), `docs/security/malware-scanning.md` |
| H-1101, H-3610 | A body passed through unstored is served without a scan | Low | `internal/formathost/malware.go` (`bodyGate`), `docs/security/malware-scanning.md` |
| H-3060 | A model file above the engine's limits counts as clean by its structure alone | Low | `internal/malware/malware.go` (`Combine`) |
| H-1105, H-2404, H-2474 | A taken-over clamd or scanner states the verdict; the engine's name is its own statement | Low | `internal/malware/scanner/client.go` |
| H-1163 | The `.cvd` archive is checked with the legacy MD5 and RSA-1024 signature; the detached one is not | Low | `internal/malware/database/verify.go:36-105` |
| H-1108, H-1043 | With `tls` disabled the scanner links have no authentication | Low | `internal/httpserver/link_tls.go` |
| H-1035, H-1181, H-2406 | A taken-over analyser or scanner unit decides what it answers for the image it was given | Low | `docs/security/image-scanning.md` |
| H-1037 | The slots of a scanner pod share one user | Info | `internal/vuln/imagescan/analyser.go` |
| H-1044 | An image can end its analysis on every attempt | Low | `docs/security/image-scanning.md` |
| H-2540, H-2541, H-4057 | Limits of the unpacking (formats not unpacked, parts skipped) | Low | `internal/malware/unpack` |
| H-3733 | A burst of pickles holds a lane of the scan job | Low | `internal/malware/job/job.go` |
| H-1130 | A worker without a scanner address scans nothing | Info | `internal/app/wire_malware_job.go` |
| H-1161 | A scanner replica reports itself; a replica of the same kind can write another's row | Low | `internal/api/scanlisten/replicas.go` |
| H-490 | An advisory's reference is an address of the source's choice | Info | `internal/vuln/osv/record.go` |
| H-1003, H-1109 | The analyser's and clamd's builds come from their upstream | Info | `docs/security/image-scanning.md`, `malware-scanning.md` |
| H-814, H-3843, H-1039 | A remote image is served before or without its scan | Low | `docs/security/image-scanning.md` |
| H-813, H-3098 | The image database's integrity is that of its repository and publisher | Low | `internal/vuln/dbloader/loader.go`, `internal/vuln/imagescan/database_grype.go` |
| H-3060 (`docs/security/malware-scanning.md`) | A model file above `max_file_size` or `max_size` is clean by its structure; the first finding is the part the page does not hold (any bound, any small file, any zip member) | Low | `internal/malware/malware.go:269` |
| H-3180, H-3181 (`malware-scanning.md`) | The ranges of a split tar are scanned without the blob's digest check; another tar reader may see a file inside a large entry | Low | `internal/malware/scanner/service.go:494-540`, `internal/malware/modelcheck/tar.go` |
| H-3086 (`malware-scanning.md`) | The model check finds imports by a list of what is malicious; an import the list does not name passes | Low | `internal/malware/modelcheck/dangerous.go` |
| H-1041 (`docs/security/oci-registry.md`) | A scan token is a bearer credential: below `/v2/` the scan listener asks no certificate of the image scanner's kind beside it, while the blob route asks the malware scanner's | Low | `internal/auth/scan.go:89-103` against `:112` |
| H-1108, H-1043 | A request without TLS passes the certificate checks of the scan listener's routes (`r.TLS == nil` answers true) | Low | `internal/app/wire_malware_scanlisten.go:26-29`, `wire_vuln_scanlisten.go:27-30` |
| H-813, H-3098 | The image scanner's database is whatever the tag or the listing names: no signature, no refusal of an older build time | Low | `internal/vuln/sync/trivydb.go:163-200`, `grypedb.go:181-199` |
| H-1120, H-1121 | A reader fills its share of a replica's waits and moves what it asks for to the front of the scans | Low | `internal/malware/gate/gate.go:310-339` |
| H-1104 (`docs/security/malware-scanning.md`) | a release of a verdict is recorded per digest and holds in every repository that holds the bytes | Low | `internal/malware/store/store.go:385-472` |
| H-2403 (`docs/security/malware-scanning.md`) | the scan controller sizes its lanes by what the cluster's DNS lists as scanner replicas | Low | `internal/malware/job/replicas.go` |
| H-1108 (`docs/security/malware-scanning.md`), H-1043 (`docs/security/image-scanning.md`) | with `tls.enabled: false` the scanner links are plain HTTP without authentication of either side | Medium | `internal/httpserver/link_tls.go`, `internal/app/wire_scanner.go`, `internal/app/wire_malware_scanner.go` |
| H-1181 (`docs/security/image-scanning.md`) | a taken-over scanner pod answers every detection it serves; the worker checks only that the answer's headers fit the call | Medium | `internal/vuln/imagescan/detect.go` |
| H-309 (`docs/spec/vulnerability-scanning.md`), H-478 (`docs/security/vulnerability-scanning.md`), section "Who decides the data in mode `repository`" | advisory, KEV, EPSS and end-of-life data are not signed; in mirror mode whoever may deploy into the configured generic repository decides the data; the guards bound a damaged source only | Medium | `internal/vuln/sync/mirror.go:105-141`, `internal/vuln/sync/records.go`, `internal/vuln/sync/kev.go`, `internal/vuln/sync/epss.go`, `internal/vuln/sync/eol.go` |
| H-490 (`docs/security/vulnerability-scanning.md`) | a reference of an advisory leads to an address its author chose (scheme and host are checked, nothing more) | Low | `internal/vuln/osv/record.go` |
| H-816 (`docs/security/image-scanning.md`) | a read grant narrowed by pattern does not narrow an image's findings | Low | `internal/vuln/report/report.go` |
| H-488 (`docs/security/vulnerability-scanning.md`) | a caller with package-pattern grants costs a scan of the repositories' findings per request | Low | `internal/vuln/report/report.go` |
| H-1039 (`docs/security/image-scanning.md`) | a remote image whose layers no client brought is not scanned (`layer_missing`, not terminal) | Low | `internal/vuln/imagescan/layout.go:120-275` |
| H-313 (`docs/spec/vulnerability-scanning.md:10419`) | A public package vendored under a claimed name is not matched unless the repository sets `always`; the team's own claim, see finding 1 for the cross-project case | Low | `internal/vuln/evaluate/scope.go:104-141` |
| H-481 (`docs/security/vulnerability-scanning.md`) | A replica's claim index lags the change log, so a scope is decided on an older claim set for a moment | Low | `internal/repository/claims.go` |
| H-3086 (`docs/security/malware-scanning.md`) | The model check's list of dangerous globals is a deny list; a callable not on it reads as suspicious at most | Medium | `internal/malware/modelcheck/dangerous.go` |
| `docs/security/settings.md:15-17`, `docs/security/malware-scanning.md:109` (no H-id) | An empty `malware.scan_listener.client_name` or `vulnerabilities.images.registry.client_name` admits every client the listener admits | Low | `internal/app/wire_malware_scanlisten.go:21-58`, `internal/app/wire_vuln_scanlisten.go:21-33` |
| H-1108, H-1043 | A scan route's peer check passes a request without TLS state; the listener's own TLS setting is the defence | Low | `internal/app/wire_malware_scanlisten.go`, `internal/app/wire_vuln_scanlisten.go` |
| Q-MAL-51 (`docs/spec/malware-scanning.md:3485-3494`, a decision, no H-id) | The gate asks only routes of kind `Download`; a route of another kind is not gated | Low | `internal/formathost/malware.go:21-24` |
| H-1113 (`docs/security/malware-scanning.md`) | The definition updater trusts its network position for the listing; the index signature is the check of content | Low | `internal/malware/updater/updater.go` |

## Checked and found sound

| Defence | Where |
|---|---|
| One place starts a process (`runTool`); argv is fixed flags plus paths of `MkdirTemp` and validated digests, no value of the image or the call | `internal/vuln/imagescan/analyser.go:188`, `grype.go:232`, `database_grype.go:146`, `internal/archtest/processes.go` |
| The child gets an empty environment (`HOME`, `TMPDIR`, empty `PATH`, `GOMEMLIMIT`), its own directory, its own process group that is killed whole, `RLIMIT_FSIZE`, a watch of what it writes, bounded stderr | `internal/vuln/imagescan/analyser.go` (`runTool`, `limitFileSize`, `watchWrites`) |
| The detector's answers are bounded lines (64 KiB) and the distro hint is matched against a pattern before use | `internal/vuln/imagescan/grype.go` |
| `quader-grype` takes only known `--name value` pairs, none twice; `import` runs with no update address | `cmd/quader-grype/main.go`, `detect.go:259-284` |
| A scanner call is decoded strictly (16 KiB, no unknown fields, name pattern, digest, token form); the registry address comes from configuration, path segments are escaped, no redirect is followed, the manifest's digest is verified | `internal/vuln/scanner/scanner.go`, `pull.go`, `detect.go` |
| Layer names and hard-link targets that leave the layer are refused; entry counts and decompressed bytes are bounded (except the holes, see findings) | `internal/vuln/imagescan/layout.go` (`traverses`, `checkLayer`) |
| Link mTLS checks exact DNS names on both sides; the configuration requires `client_name` for a scanner and an updater under TLS; an empty expected name exists only in role `all`, which builds no scanner | `internal/httpserver/link_tls.go`, `internal/config/vulnerabilities_scanner.go:113-118`, `internal/config/malware.go:149-157`, `internal/app/wire_scanner.go` |
| A scan token reads only the manifest of its pinned digest and blobs under the same name, on the scan listener only, and gets no download grant | `internal/api/registry/scan_pin.go` (`decidePinned`), `internal/authz/system.go`, `internal/formathost/grants.go` |
| The scan listener's blob route checks the principal's kind again, the token's digest against the path, that the token's repository holds the blob, and parses one strict range; database routes need the certificate's kind | `internal/api/scanlisten/scanlisten.go` |
| A replica report is 1 body of bounded size, no unknown fields, patterns for every string, the kind from the certificate and never from the body | `internal/api/scanlisten/replicas.go`, `internal/scanreport/report.go` |
| The malware scanner hashes the whole blob and compares digest and size before it states a verdict; clamd replies are bounded (4 KiB) and bound to the session ID | `internal/malware/scanner/service.go`, `internal/malware/clamd/clamd.go` |
| The worker treats scanner answers as untrusted: enumerated verdicts, cut strings, advisory IDs by pattern, bounded counts, references only with an http or https prefix | `internal/malware/scanner/client.go`, `internal/vuln/imagescan/report.go`, `report_grype.go` |
| The model check never loads or unpickles: it walks opcodes and names; stack values, memo, judged names and kept text are bounded (the marks are not, see findings); GGUF and safetensors lengths are checked before use | `internal/malware/modelcheck/pickle.go`, `gguf.go`, `safetensors.go` |
| The gate sits at the one serve point: every stored file of a Download route, remote hit, cache view and each tier of a virtual repository pass `serveChecks`; a signed link or a Bastion handover is issued only when every gate passed on a decided state; the scanners' own reads are told by the principal's kind, not by a header | `internal/formathost/ingest.go:578-625`, `signature_gate.go:109-170`, `download_links.go:32-107`, `system_read.go` |
| A strict gate holds a remote fill so that no byte leaves before the verdict; an unstored body is decided on its digest | `internal/formathost/malware.go` (`holdFill`, `bodyGate`) |
| Formats that write a stored item's bytes themselves ask `Items().Check` first (spot check of two) | `internal/formats/huggingface/xet_read.go:443-474`, `internal/formats/vsx/assets.go:229-276` |
| Definition files: `os.Root`, names classified by a fixed table, size and SHA-256 compared, regular files only, no version lower than the held one; `.cvd` and `.cld` signatures verified; the release build trusts ClamAV's keys only (test keys behind the build tag `e2etestkeys`) | `internal/malware/database/verify.go`, `set.go`, `loader.go`, `keys_release.go`, `internal/malware/updater` |
| The image scanner's database: digest validated before any path is built, the Trivy archive yields two fixed names of regular files, the bytes are hashed against the digest, room is held first | `internal/vuln/dbloader/loader.go:198-302`, `internal/vuln/imagescan/database.go:70-217` |
| The advisory sync reads archives through bounded readers (1,000,000 entries, 4 GiB, ratio 2048), admits spool room, and keeps references only after `url.Parse`, a host, http or https and no control character | `internal/vuln/sync/fetch.go`, `archive.go`, `internal/vuln/osv/record.go:258-280` |
| The tar walk of the model check keeps only entries above the bound (at most 4096), reads one header at a time, refuses a seek before the start, reads a small entry into at most 1 MiB and a large one by ranges cut at the blob's end | `internal/malware/modelcheck/tar.go` |
| A joblib array's size is a checked product (`bits.Mul64`, bound 2^63-1), the dtype is taken only in the forms numpy writes, the alignment padding is one byte, an object array is walked as a pickle of its own | `internal/malware/modelcheck/joblib.go` |
| GGUF: every length is compared with what is left of the file before it is skipped or read, array nesting ends at 4, a kept key is at most 64 KiB, the alignment is a power of two | `internal/malware/modelcheck/gguf.go` |
| safetensors: the header is at most 16 MiB and inside the file, offsets must tile the data exactly, nothing may follow the object | `internal/malware/modelcheck/safetensors.go`, `modelcheck.go:71-74` |
| Compressed joblib containers decode through bounded readers (output bound, 64 MiB window for lzma and xz), trailing bytes are refused, a source error is told from a decoder's | `internal/malware/modelcheck/compressed.go` |
| The PyTorch zip is read as torch reads it (last end record, zip64, the folder of the first member, names without case); counts are bounded by the directory's length; at most 16 `data.pkl` | `internal/malware/modelcheck/zip.go` |
| The gate's table: infected is refused always, unscannable, failed and pending only where strict; waits are bounded per replica and per caller; the audit dedup map is bounded and cleared; refusal texts are cut to one line | `internal/malware/gate/gate.go`, `internal/malware/malware.go:622-641` |
| The malware scanner decodes a call strictly (16 KiB, no unknown member, digest, repository, token form) and accepts ranges only in order, apart, positive and inside the blob; a range's answer must carry exactly its `Content-Range` and its bytes | `internal/malware/scanner/service.go:302-355`, `544-569`, `597-632` |
| The worker accepts only the three results from a scanner, refuses `infected` without a signature, cuts every string and maps unknown codes to a spent attempt | `internal/malware/scanner/client.go:140-163`, `call.go:132-146` |
| The scan listener's stage: one credential per kind of route, a path whose escaped and unescaped readings differ is no route, a blob token must name the path's digest, database and replica routes take a certificate of the right kind and refuse any token | `internal/auth/scan.go` |
| The image database routes answer only the system subject with the certificate as credential, validate the digest and abort the response when the stored bytes are not the digest | `internal/api/scanlisten/trivydb.go` |
| A scanner's report client reads at most 4 KiB of an answer and builds its path from its own UID | `internal/scanreport/reporter.go` |
| A checksum sidecar is at most 4 KiB, its first word must be hex of the algorithm's length; a caller holds at most 10,000 pending ones | `internal/sidecar/sidecar.go` |
| The vulnerability enforcer refuses after the format's own check, keeps refusal texts to one line, reads the data state only where it decides, and a nil enforcer refuses nothing by design | `internal/vuln/enforce/enforce.go` |
| The image block is asked at each of the three points that serve a manifest (local, remote, virtual member); the scanners' own pull is told by the principal's kind | `internal/formats/oci/handlers_manifest.go:179-183`, `remote_handlers.go:169,213`, `virtual_read.go:327`, `internal/formathost/vulnerability.go:102-107` |
| The database manifests and listings of Trivy and Grype are bounded (4 MiB, 64 KiB), a digest must be `sha256:<64 hex>`, Grype's archive name is one path segment by pattern, the archive is stored only under the listing's SHA-256 | `internal/vuln/sync/trivydb.go:275-295`, `grypedb.go:46,62-82,217-263` |
| Every read of a foreign document in the scope is bounded (`io.LimitReader` or a size check) | grep over `internal/vuln`, `internal/malware`, `internal/formathost`, `internal/scanreport`, `internal/api/scanlisten` |
| `quader-grype`: the analysis reads only the layout on disk (`oci-dir`), the detector opens the database with no update address, outputs are created with `O_EXCL` and mode 0600, a request line is at most 64 KiB | `cmd/quader-grype/analyse.go`, `detect.go:83-141` |
| A link of content from another repository decides the read on the source as a read does (decision, patterns, claims, each spelling, the members of a virtual source) and asks every serve check with nothing waited for; all refusals answer not found | `internal/formathost/ingest.go:163-404` |
| Upload sessions are scoped to the addressed repository, the binding and the principal; `deploy` is decided again on every call and on the path of the commit; a foreign session answers as one that does not exist | `internal/formathost/uploads.go` |
| `Authorize` and `PathsAllowed` apply the decision, the repository's patterns and the claim refusal of a remote in one place; a write is decided again before its transaction | `internal/formathost/host.go:336-448`, `512-535` |
| The remote path asks the format's gate before a cached or a fetched artifact, holds a fill where the malware gate is strict and gates an unstored body; the miss gate of the scanning is called at the engine's four fill points | `internal/formathost/remote.go:85-166`, `internal/proxy/{artifact,fill,lost,shared}.go` |
| The 18 other callers of `Items().Open` read index and metadata documents (APKINDEX, repodata, shards, manifests, attestations), not artifact bytes for a client | `internal/formats/{apk,conda,rpm,npm,oci,ollama,conan,go}` (call sites only) |
| The only companions a format marks as generated are checksum files Quader computed itself | `internal/formats/terraform/provider_upload.go:362-392` |
| The signature database task verifies every fetched container before the commit, refuses unsigned ones and a set lower than the one in use; the `clamav` format has GET routes only and no copy | `internal/malware/database/task.go:250-295`, `513-585`, `internal/formats/clamav/format.go` |
| A virtual repository's read goes through the member's `ServeCheck` and through `Items().Serve` or `Check`, so every serve gate of the member holds; `KeepsAway` refuses a repository that is no member | `internal/formathost/virtual.go` |
| A virtual read fills a remote member only through `MayFill`; the delivery rules are applied per member; the read-only view refuses `Metadata` and `Probe` | `internal/formathost/virtual_remotes.go` |
| A package writer is bound to the request's repository (`owns`); `Claim` and `AutoClaim` fail closed without a request or the ownership wiring | `internal/formathost/writer.go` |
| `itemStore.Serve`, `Check`, `Open` and `OpenRange` pass `serveChecks` (malware gate, vulnerability block, signature gate, delivery rules); only a system read skips them | `internal/formathost/ingest.go:480-700`, `internal/formathost/signature_gate.go:95-200` |
| The malware gate is asked on routes of kind `Download`; the strict switch is the installation's, read for the addressed or the holding repository; a fill is held while the gate needs a verdict | `internal/formathost/malware.go` |
| A copy between repositories fetches as the copy's caller through the format route's own handler and claims in the caller's name | `internal/formathost/copy.go` |
| Delivery rules (`undelivered`, `fileUndelivered`) are applied before a remote's answer is served; dropped files are removed as the system proxy only | `internal/formathost/remote.go:390-700` |
| The probe decision is bounded (16 at once, 10 s) and runs the prechecks | `internal/formathost/probe.go:1-200` |
| Bridges without a decision of their own: view, links, sidecars, markup, quota, image database, enforcement, system read, vulnerability check | `internal/formathost/view.go`, `links.go`, `sidecars.go`, `markup.go`, `quota.go`, `image_database.go`, `enforce.go`, `system_read.go`, `vulnerability.go` |
| Role `all` builds no scanner process; the listeners carry only the scan routes; listener TLS asks for a client certificate of the internal CA with the exact configured name; the link checks the exact server name | `internal/app/wire_scanner.go`, `internal/app/wire_malware_scanner.go`, `internal/httpserver/link_tls.go` |
| EPSS is read under 32 MiB compressed, 128 MiB uncompressed, 2,000,000 rows and 4096 bytes a line; KEV under 16 MiB and 100,000 entries; end-of-life data under 64 MiB, 2000 products and 1000 releases | `internal/vuln/sync/epss.go`, `kev.go`, `eol.go`, `internal/vuln/osv/epss.go`, `kev.go`, `internal/vuln/runtimeeol/decode.go` |
| An OSV record is read under JSON limits, with ID patterns, at most 256 aliases, 20,000 affected entries, 8192 upstream entries, http or https references with a host and no control characters, CVSS vectors of at most 512 bytes; text is cleaned of control and invisible characters | `internal/vuln/osv/record.go`, `severity.go`, `internal/vuln/advisory/advisory.go` |
| Mirror mode reads only an enabled generic local repository and compares the item's SHA-256 with the state; a rejected entry is logged quoted | `internal/vuln/sync/mirror.go`, `records.go`, `reject.go` |
| The reaper acts only as PID 1 and spares the detector's children | `internal/vuln/scanner/reaper.go` |
| The definition updater serves files through `Open(dir, name)`, writes a seed through `os.Root` with at most 1 GiB a file and the listing's SHA-256; names are classified by the container and signature checks | `internal/malware/updater/service.go` |
| A verdict is recorded under the row's lock, never for a pending or invalid state; a release exists only for infected, unscannable or failed and writes an audit event | `internal/malware/store/store.go:241-306`, `:385-472` |
| A blob token of the scan listener opens a blob only while an active local or remote repository that is not disabled and no system repository holds a non-generated file over it | `internal/malware/scanread/scanread.go`, `internal/meta/postgres/queries/malware_scan.sql:9-26` |
| The commit hook queues a scan row for every stored file except generated items and system repositories; a copy queues rows for its target | `internal/malware/job/hooks.go`, `job.go:1-480`, `:540-700` |
| `Decide` serves without a verdict only with the gate off or for a system repository | `internal/malware/gate/gate.go:140-260` |
| Nobody but the system writes `upstream/clamav`: the format is `SystemOnly` (no upload route), `/files/` refuses a raw deploy into a non-generic format, a closed system repository answers 404, the format declares no copy (answers round 2's open question; imports not checked) | `internal/malware/database/loader.go:415-528`, `task.go:425-512`, `internal/files/files.go:337`, `internal/formats` (`checkSystemOnly`) |
| A detection answer is taken only when tool, media type, database and analyser version fit the call; the report is parsed under 256 MiB, a problem body under 64 KiB | `internal/vuln/imagescan/detect.go`, `judged.go` |
| The findings report builds its scope per request from the read shapes, decides candidates one by one, refuses a scope above 200,000 rows, shows an anonymous caller open findings only and expands a virtual repository only when it is readable | `internal/vuln/report/report.go` |
| Triage validates status, comment (4000) and dismissal (365 days), locks only findings inside the caller's scope and writes audit and journal | `internal/vuln/triage/triage.go` |
| The OCI parser refuses a negative descriptor size; a pushed manifest's references are checked against the stored blobs (`checkReferences`); the image scan's blob copy ends `digest_mismatch` at the first layer whose bytes differ from the size claimed | `internal/formats/oci/manifest/manifest.go`, `internal/formats/oci/hooks.go:228`, `internal/vuln/imagescan/layout.go` |
| A background fill holds an upstream-named path to `repository.CheckPath`, the repository's patterns, the delivery rules and the format's gate; the background marker is an unexported context key; the fill records the system subject | `internal/formathost/mirror_host.go` (`fillPath`, `mirrorPopulate`, `withBackground`) |
| `Artifact` of the mirror host reads at most the bound plus one byte; the host check and the credential rule are the engine's | `internal/formathost/mirror_host.go`, `internal/proxy` (`Engine.Get`) |
| A background download bounds its files (`formats.MaxProbeFiles`) and its bytes and fills each file through `fillPath` | `internal/formathost/background_download.go` |
| The catalogue upstream spends its request budget before each request, bounds each answer, refuses artifacts and hands a catalogue host no credential | `internal/formathost/catalogue_upstream.go`, `background_upstream.go` |
| Stored content for discovery is read with bounded reads | `internal/formathost/discover.go` |
| Hook writers are bound to the event's repository; `CheckRemoval` fails closed without the ownership wiring; a raw deploy into a format other than generic is refused | `internal/formathost/hooks.go` |
| Signature candidates are resolved in the event's repository only, publisher JSON is bounded, a detector's error never fails a commit | `internal/formathost/signatures.go`, `attestations.go` |
| The probe decides at most 16 files at once within 10 s, applies patterns and claims per file and bounds its queue | `internal/formathost/probe.go` |
| The remote adapter asks the caller's populate permission before a fill; a quiet populate is used for discovery only | `internal/formathost/remote.go:690-1006`, `query.go` |
| Renditions join one flight per key and recover a panic; a view refresh runs for an enabled remote only, 32 at once, 60 s each, once per 30 s and page | `internal/formathost/renditions.go`, `view_refresh.go` |
| Small glue without a decision of its own | `internal/formathost/{bind,convert,delivery_file,download_unit,name_servers,shadow_probe,stubs,upstream_versions}.go` |
| Every list and count of the report goes through the caller's scope; an anonymous answer goes through `publicVersion` and `forCaller` | `internal/vuln/report/findings.go`, `versions.go:200-475` |
| The verdict table and the public states of a missing version | `internal/vuln/{policy,missing,miss_verdicts,block_entry,check}.go` |
| The scope table itself, the image scope, the commit-time claim read on the transaction's connection, the block set | `internal/vuln/evaluate/{scope,inscope,blocks,image,txclaims,hooks}.go`, `evaluator.go:150-447` |
| Advisory keys for Debian, RPM and Alpine are derived from stored columns through the formats' key packages; no SQL is built from a name | `internal/vuln/evaluate/keys.go`, `keys_apk.go`, `internal/vuln/match/{match,adapter_version}.go` |
| No dynamic SQL in the two stores (grep for string-built statements found only an error text) | `internal/vuln/store`, `internal/malware/store` |
| A replayed block entry is validated (numeric repository id, kind, severity, UUID, plain text with length bounds, the format's name rule) and can only set a block, never lift one | `internal/vuln/triage/journal_replay.go` |
| A replayed malware entry only narrows; digests and texts are validated | `internal/malware/store/journal_replay.go` |
| Runtime end-of-life ranges are read with RE2 expressions and bounded slices | `internal/vuln/runtimeeol/runtimeeol.go:186-330` |
| Advisory sync bounds: batch of 1000 or 32 MiB, three redirects, change file of 64 MiB, https only | `internal/vuln/sync/service.go:1-120` |
| The pickle walk tracks the protocol per pickle and at each PROTO opcode, judges compat names below protocol 3 under both names, reads a dotted name with a non-class part, a dunder and an extension opcode as malicious, bounds memo and model | `internal/malware/modelcheck/{value,compat,dangerous,allowed}.go`, `pickle.go:120-200`, `:276-300`, `:560-580`, `:625-790` |
| The definition updater bounds the listing to 64 KiB, writes through `os.Root`, takes regular files with fixed names only, bounds a sign file, reads the tool's version by a character set | `internal/malware/updater/client.go`, `updater.go` |
| A scan row is inserted for every item commit and copy that is not generated, in a scannable repository | `internal/malware/job/hooks.go` |
| The malware store reads through generated queries; finds and items take a repository scope | `internal/malware/store/store.go:1-240`, `:700-790` |
| The scan listeners' route names are validated as exact names; the peer function compares the verified certificate's name | `internal/config/malware.go:120-175`, `internal/config/vulnerabilities_scanner.go:95-160`, `internal/app/wire_malware_scanlisten.go`, `wire_vuln_scanlisten.go` |
| Debian's `dists/` files are of kind `Metadata` and are served only while their SHA-256 is the one the stored release lists | `internal/formats/deb/routes.go:200`, `internal/formats/deb/remote.go:40-110` |
| No row of rounds 1 to 3 was found wrong, with one exception: round 1's row on the gate carried the note that the routes' kinds were not checked per format; finding 2 is the counter-example for RPM | `internal/formathost/malware.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| The kind of every other format's pass-through or catch-all route (`internal/formats/deb/handlers_remote.go`, terraform's `Volatile` download routes, conan's `/files`, maven's documents, the rest) | Only RPM and Debian's `dists/` were traced; the question decides the malware gate per format |
| `internal/vuln/evaluate/engine.go:1-300` and `:540-1017`, `jobs.go`, `lifecycle.go` | Time; they decide when findings are written, resolved and when blocks hold |
| `internal/vuln/store/*` beyond the function list of `api.go` | Time; the SQL behind the report's scope and the gate's reads |
| `internal/vuln/report/{check,grade,summary,sources,stored,release,image_scans,runtimes,epss}.go`, `versions.go` outside 200-475 | Only the function inventory was read; they answer callers with scoped data |
| Which formats spool an upload before they authorize (the nine candidates of round 3) | Not traced per format |
| A format reaching `Commit` without `Authorize` (the RPM lead of SEC-037) | Not traced beyond round 3's finding |
| The default of `local.autoClaim` per format and who may write a manual claim (finding 1's precondition) | The catalogue and the claim API belong to other modules |
| `internal/vuln/sync/{group,finish,states,run,failure}.go`, `service.go` after line 120 | Time; they parse the advisory feed |
| `internal/vuln/advisory/{source,state}.go`, `internal/vuln/runtimeeol/runtimeeol.go` outside 186-330 | Time |
| `internal/vuln/triage/expiry.go` | Time |
| `internal/vuln/{jobs,ports,settings,status,coordination}.go`, `internal/vuln/metrics` | Time; wiring and metrics |
| `internal/malware/store/store.go:240-700` and `:790-845` | Time |
| `internal/malware/job/{controller,snapshot}.go` and its metrics files, `internal/malware/database/pg.go` | Time |
| `internal/app/wire_vuln_*.go` except `wire_vuln_scanlisten.go`; `internal/app/wire_malware*.go` except `wire_malware_scanlisten.go` and `wire_malware_scanner.go` | Time; wiring |
| The UI's rendering of advisory references and component names (`web/src`) | The link rendering was not located; H-490 says only http and https are linked |
| The import into `upstream/clamav`, and the behaviour of containerd, clamd at `MaxFiles`, Grype and Syft | Third-party code, not read |
| The OSV schema's text on `limit` events | External document, not read |
| The five security pages of the scope in full | Read by section for the gaps cited, not line by line |

## Notes

**Round 1.**

- There is no plugin system in the product. `github.com/hashicorp/go-plugin` is in `go.mod` only because
  `test/integration/tfprovider` needs it (`go mod why -m`); no package of `internal` or `cmd` imports it. A
  format is a package compiled into the binary behind `formats.Host` (`internal/formathost`). It runs with
  the host's rights: it can open a stored item's bytes with `Items().Open` without any gate, so the gates
  hold for a format only as far as it serves through `Items().Serve` or asks `Items().Check` first.
- The malware gate asks only about routes of the kind `Download`. A route a format declares as another
  kind is served without the gate by design (an OCI manifest by tag); whether every format's artifact
  routes carry the kind was not checked here.
- The three resource findings of the malware scanning share one cause: a bound that exists for one resource
  (values, entries, levels) but not for the neighbour that the same input grows (marks, name bytes, tar
  nesting). The spec's sentences about bounded memory (R-MAL-044, Q-MAL-166) should be checked against the
  code again after the fixes, with a measurement.
- The link TLS was read for its name checks only. With `server.tls` disabled every scanner route is open
  to whoever reaches the port (H-1108, H-1043); the chart's network policies were not read in this module.
- Image-scan references are kept when they start with `http://` or `https://`, without the `url.Parse`
  and control-character check the OSV path applies, and component names are cut but not cleaned of
  bidirectional controls. Both are below a finding as long as the UI renders them as text and as links
  with a checked scheme; the UI side was not read in this module.
- Nothing in the repository was changed. No build, test or server was run.

**Round 2.**

- Round 2 read what round 1 left: the rest of the model check (tar, joblib, GGUF, safetensors, compressed,
  zip), the gate and the combination, the scan listener's stage and database routes, the sidecar and
  report packages, the enforcer, the database syncs of Trivy and Grype, `cmd/quader-grype`, and of
  `internal/formathost` the ingest, link, upload, authorize and remote artifact paths.
- The first two findings have one shape: a rule that exempts by form ("a model file", "a model
  manifest") is decided on a field the author of the content chooses, while the bytes a consumer uses are
  elsewhere. Both were added on 2026-12-11 with the model support; the older rules beside them
  (`CombineTar`, the discovery's comment) state the stricter principle.
- `checkObject` tries the zip form first and ends there: a blob that begins with the zip magic and is no
  PyTorch archive gets no model verdict, also when a path names it `.pkl`. The byte `P` is a pickle's
  PERSID opcode, so such a file can be a protocol 0 pickle; Python's plain unpickler stops at that opcode
  with an error and torch treats the magic as a zip, so no loader is known that runs it. Not a finding.
- The scan listener admits every name of `server.scan_clients` at the handshake; the routes then ask for
  the kind, except below `/v2/`, where the scan token alone decides (H-1041).
- Grype's database has no signature to check and the task refuses no listing older than the one in use;
  a publisher or an operator with write to `upstream/scanner-grype` decides what every image is matched
  against (H-813, H-3098).
- Nothing in the repository was changed. No build, test or server was run.

**Round 3.**

- Round 1 left open what happens to the scan row when the worker dies in the model check, for its finding
[SR-003](#sr-003).
  Read now: `work.one` starts the model check beside the scanner call, and an attempt is written only by
  `Store.Record` after both return (`internal/malware/job/job.go`). A worker killed in the model check records
  nothing, the row stays due in its lane and is taken again. The finding's effect is therefore a repeating kill of
  the worker for as long as the blob is stored, not one lost scan.
- For round 1's Suspicion
[SR-035](#sr-035):
  a remote's fill parses the manifest with `manifest.Parse` only
  (`internal/formats/oci/remote.go:533-545`); `checkReferences` runs on the push and commit paths alone. So a
  manifest from an upstream can claim any non-negative size per layer. Negative sizes are refused by the parser.
  `copyBlob` ends with terminal `digest_mismatch` at the first layer whose bytes differ from the claimed size, so
  what is written without the hold is bounded by the layers with truthful sizes that stand before the first false
  one. The whole path to a full spool was still not traced.
- `internal/vuln/runtimeeol/decode.go` keeps `latest.name` and `codename` after a length (64) and UTF-8 check;
  invisible and bidirectional characters are not removed, unlike `osv.cleanText`. Below a finding while the UI
  renders these as text; the source is under H-478.
- `internal/vuln/osv/record.go` `affectedOf` uses `slices.Contains` over a record's versions while it builds
  them, quadratic in the list's length. The JSON limits bound the record, so the cost is bounded but large for a
  hostile record; the source is under H-478.
- `serveOf` (`internal/formathost/signature_gate.go`) reads `System` from the request's repository, not from the
  repository that holds the file, while `internal/files/download.go:215` uses the holder. Sound today because a
  system repository is never a member of a virtual repository; it would open the gate if that changed.
- Route kinds decide whether the malware gate is asked. Spot check: blob, tarball, file and manifest-by-digest
  routes of oci, npm, pypi, huggingface, ollama and generic are `Download`; a manifest by tag is `Metadata` in OCI
  and Ollama by design; the xet routes are `Volatile` and call `Items().Check` (round 1).
- Nothing in the repository was changed; no build, test or server was run.

**Round 4.**

- Nothing in the repository was changed; no build, test or server was run.
- `docs/projektplan/SECURITY_REPORT.md` holds no question for module 14 beyond the note on
  `formathost.recheck` (SEC-037), which round 3 answered.
- The probe's `decide` asks the populate permission for the first admitted file only and queues the other
  files of the same probe without a decision of their own (`internal/formathost/probe.go`). The files of one
  probe belong to one version, so this stays below a finding.
- `VulnClaimHolders` has no lifecycle filter: a claim of a repository that is being deleted still counts in
  the commit-time read. The claim index filters such holders with `gone`.
- `storedContent.ReadAt` refuses an offset at or beyond the size, not a negative one
  (`internal/formathost/discover.go`); its callers are the formats' detectors with their own offsets.
- `MirrorHost.Versions` loops over a format's pages without a cap of its own; the formats page a gathered,
  bounded list (checked for OCI, `internal/formats/oci/catalogue.go:581-617`).
- Another round is useful: the route kinds of the other formats decide the gate, and
  `internal/vuln/evaluate/engine.go`, `jobs.go`, `internal/vuln/store` and the rest of
  `internal/vuln/report` decide findings, blocks and what a caller is shown.
