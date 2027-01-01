# Debian package contents: the reading of a package file

Status: built (W-30, package G8; requirement [R-DEB-039](../spec/formats/debian.md#r-deb-039--a-package-files-changelog-copyright-and-file-list-are-read-from-its-data-archive-under-bounds),
decisions [Q-DEB-140](../spec/formats/debian.md#q-deb-140--the-data-archive-is-read-after-the-file-is-stored-by-a-job-under-bounds-of-its-own)
to Q-DEB-145; the maintainer scripts by [R-DEB-3980](../spec/formats/debian.md#r-deb-3980--the-scripts-a-package-runs-as-root-are-named-on-its-versions-page-and-shown-as-text), Q-DEB-6670 to Q-DEB-6677).

This page describes what the two archives of a Debian package file (`data.tar.*` and `control.tar.*` inside the `.deb`) can make Quader do
and show after the file is stored. Quader reads both once per stored file: the data archive for the changelog, the copyright file and the
list of files a package installs, the control archive for the scripts the package runs as root. Two parties write the archives and neither
is trusted: an **uploader** who holds `deploy` on a local repository, and the **upstream** of a remote repository (its package files are checked against the digest of a parsed index
before they are stored, R-DEB-022, which proves where they came from, not what is inside). The reader of the result is any caller who
may read the package, and for the changelog and the copyright any caller who may also read the repository's wiki. The control
archive's bounds, which the upload and this reader apply, are on [deb-index.md](deb-index.md) and in R-DEB-034. The code is
[debfile/contents.go](../../internal/formats/deb/debfile/contents.go) and
[scripts.go](../../internal/formats/deb/debfile/scripts.go) (the reader),
[xzblocks.go](../../internal/formats/untrusted/xzblocks.go) and `NewZstdReaderWindow` in
[zstd.go](../../internal/formats/untrusted/zstd.go) (the bounded decompressors), [contents.go](../../internal/formatdata/deb/contents.go)
(the job, the rows, the task's port) and [deb_contents.go](../../internal/api/v1/deb_contents.go) (the operation).

## Where it runs

| Step | What is decided | Where | Result |
|---|---|---|---|
| 1 | Nothing of the data archive is read in an upload's request or in a remote's fill. The upload's transaction queues the job `deb-contents`; a cached file's job is queued by `deb-remote-describe` after it wrote the file's row | `RecordUpload`, `DescribeCached` | An archive the reader refuses never fails an upload or a fill; the file is stored, indexed and served |
| 2 | The job runs in the queue `contents`, which holds only the reads of a stored package's contents (`jobs.workers.contents` slots, 4 by default; [Q-ARCH-1079](../spec/architecture.md#q-arch-1079--the-reads-of-a-stored-packages-contents-have-a-queue-of-their-own)), one package of one repository at a time, coalesced, with no transaction open while it reads | `ReadContents` | A read costs a slot of that queue, not a database connection; many large uploads delay only other contents reads, never an index build or the default queue's catalogue and badges |
| 3 | The stored file is read with ranged reads of 4 MiB from the blob store; the bytes are not checked against the file's digest (ranged reads cannot be, R-STOR-013) | `debBlobs` | See H-2136 |
| 4 | An error of the blob store is tried again (5 attempts); only the archive's own faults and a stored object that is lost (`no_content`) become a refusal ([Q-DEB-73930](../spec/formats/debian.md#q-deb-73930--a-cached-file-is-described-under-the-uploads-bounds-and-once-where-its-stored-object-is-lost)) | `debfile.ReadContents` (`source`), `readFile` | A store that fails for a minute does not turn a package's contents into a permanent refusal |

## What the reader does with the archive

| Step | What is decided | Bound | On crossing it |
|---|---|---|---|
| 1 | The compression: gzip, xz, Zstandard or none; bzip2 and lzma are not read | — | refused, `unsupported_compression` |
| 2 | xz is parsed by Quader block by block: a block header's LZMA2 dictionary is read before the decoder is made, and only a lone LZMA2 filter is accepted. The xz module would otherwise allocate the dictionary a header declares, up to 4 GiB, before decoding a byte | 64 MiB per block, and all blocks together within 64 MiB and 64 times the bytes decoded ([Q-ARCH-1561](../spec/architecture.md#q-arch-1561--the-dictionaries-of-an-xz-streams-blocks-are-bounded-together)) | refused, `too_large` |
| 3 | Zstandard's window | 64 MiB per frame | refused, `too_large` |
| 4 | Every byte the decompressor hands out counts, the content of skipped entries included | 2 GiB | refused, `too_large` |
| 5 | Every tar header counts | 200,000 entries | refused, `too_many_entries` |
| 6 | The whole read of one file | 2 minutes | refused, `timeout` |
| 7 | No entry is written anywhere and no name builds a path: a name is a label. A symbolic link, a hard link, a device and a pipe are names in the list; a link's target is kept as text and never resolved, opened or followed | — | — |
| 8 | Only two entries' content is read: `usr/share/doc/<package>/changelog.Debian.gz` (or `changelog.gz`), inflated as gzip only until 64 KiB of it are kept, and `usr/share/doc/<package>/copyright`, its first 64 KiB. A gzip bomb as the changelog costs the 64 KiB it keeps | 64 KiB each | the text is cut and marked |
| 9 | The file list keeps path, size, kind and a link's target | 10,000 entries, 1 MiB of names and link targets together | the list is cut and its count kept |
| 10 | What is kept is made valid UTF-8 without control characters other than tab and line feed (PostgreSQL's text holds no NUL; a screen shows no escape sequence); a line that is not UTF-8 is read as ISO-8859-1 | — | another legacy encoding shows wrong letters |
| 11 | A crossed bound refuses the whole archive: nothing of what was read before is kept, so a bomb's first entries never look like a package's list | — | the row says why |

## What the reader keeps of the scripts

A package runs up to five members of its control archive as root where it is installed: `config`, `preinst`, `postinst`, `prerm` and
`postrm`. Quader never runs one; it names them and keeps their text. Steps 2 to 4 are one function for the scripts of every format,
[scripttext](../../internal/formats/scripttext/scripttext.go); a format that reads scripts hands it the bytes and shows no text of its own. The other formats' scripts come from:

| Format | Where the scripts stand | Bounds of the reader |
|---|---|---|
| RPM ([R-RPM-8530](../spec/formats/rpm.md#r-rpm-8530--the-scripts-a-package-runs-as-root-are-named-on-its-versions-page-and-shown-as-text)) | the package's header | [R-RPM-003](../spec/formats/rpm.md#r-rpm-003--an-rpm-file-and-what-quader-reads-of-it) |
| Alpine, OpenWrt ([R-APK-11560](../spec/formats/alpine.md#r-apk-11560--the-scripts-a-package-runs-as-root-are-named-on-its-versions-page-and-shown-as-text)) | the control member of a v2 package, the ADB block of a v3 package | [R-APK-003](../spec/formats/alpine.md#r-apk-003--what-is-read-of-a-v2-package), [R-APK-004](../spec/formats/alpine.md#r-apk-004--what-is-read-of-a-v3-package) |
| Conda ([R-CONDA-11570](../spec/formats/conda.md#r-conda-11570--the-link-scripts-a-package-runs-are-named-on-its-versions-page-and-shown-as-text)) | their names in the package's list of files, read when it is stored; their texts in its payload, read by the job `conda-link-scripts` | the list 24 MiB; the payload 2 GiB, 200,000 entries and 2 minutes, read as a stream to its end and never extracted; one that ends no other way, or holds a script or the list a second time, leaves every script `unread` |

| Step | What is decided | Bound | On crossing it |
|---|---|---|---|
| 1 | The control archive is inflated and walked as a stream, nothing is written | R-DEB-034: 64 MiB, 1,000 entries, a ratio of 100:1 | the scripts are `unread`; the page says so and never "none" |
| 2 | A script is kept whole or named with its size | 128 KiB each | `too_large`, no text |
| 3 | A file with a NUL byte and an entry that is no regular file are named, without text | — | `binary`, `not_file` |
| 4 | The text keeps the order of its bytes: the characters that change the reading direction and the other control characters but the tab and the line feed are left out and counted; a script's name and the program that runs it follow the same rule | — | the opened row says how many |
| 5 | The scripts of one file are kept whole or not at all ([Q-UI-76560](../spec/api-and-ui.md#q-ui-76560--a-scripts-name-and-program-follow-the-rule-of-its-text-and-the-texts-of-a-file-have-one-bound)) | 64 scripts, 512 KiB of kept text together | `unread` |

A refused data archive does not hide the scripts, and unread scripts do not hide the rest.

Memory: what is kept (at most 64 KiB, 64 KiB and about 1.5 MiB of list), the decoder's dictionary or window (64 MiB), and the 4 MiB
read buffer, per running job. The bombs of the unit tests are files of kilobytes that inflate past a lowered cap.

## What reaches a browser

| Text | Path | Control |
|---|---|---|
| The changelog, the copyright | the operation `GET …/versions/{version}/contents`, members `changelog` and `copyright` | Plain text in JSON. The screen binds it as text in a `<pre>`: no Markdown, no HTML, no address made a link. The answer leaves out the characters that change the reading direction, and the page says how many (`bidi`) |
| A maintainer script, as any format's script | the operation `GET …/versions/{version}/scripts` ([api-and-ui.md](../spec/api-and-ui.md) R-API-029) | Plain text in JSON, bound as text in a `<pre dir="ltr">`: no markup, no link. Its copy action copies the kept text, without the characters left out |
| A file's path, a link's target | the operation `…/contents`, `files.items` | Text without the characters that change the reading direction; an entry that had one is marked (`altered`), and the filter compares what the page shows |
| The licences | the copyright's `License` lines, also the version's `licenses` | Text without the characters that change the reading direction, at most 32 of at most 200 bytes |
| The reason of a refusal | `reason`, `detail` | Only for a caller who reads the repository's configuration (`repositories:read-config`, or an Owner of the project); the sentence is Quader's, with numbers and the compression's name, never the archive's text |

## Who may read it

- The operation answers a version only to a caller who may read it (the package view's scope, R-API-029), and a version of another format
  or one that is hidden is `404`.
- The changelog and the copyright are wiki content (R-AUTHZ-034, Q-DEB-143): a caller who may read the artifacts and not the wiki of the
  repository gets the state, the licences and the file list without them. The wiki of the repository the contents are read from decides.
- The file list, the licences and the maintainer scripts are facts of the artifact, like its size and its control fields: who may read the
  version reads them (Q-DEB-6673).
- A version stays on its page while its download is refused (a vulnerability block, the malware gate, the signature gate), and so do its
  list and its texts, for the same readers; a Bastion's catalogue holds them as it holds the version. Of the package's content they carry
  the maintainer scripts and, where the wiki is read, the changelog and the copyright file, each cut at its bound, and no other file's
  bytes.

## What this does not cover

- **What a script does.** The page shows the text and judges nothing (Q-DEB-6675). Characters without width and letters that look like others
  stand as the package has them (Q-DEB-6676).

### H-2136 · What the screens show of a package is read from the stored bytes without a digest check

The reader takes the stored file with ranged reads, which are not verified against the file's SHA-256 (R-STOR-013). A party that can write
the object store can change what the screens show of a package's changelog, copyright, files and maintainer scripts, as it can change the
package itself;
clients still verify the package against the signed index and refuse it. Live for every repository; real for a holder of the runtime
object-store credential.
