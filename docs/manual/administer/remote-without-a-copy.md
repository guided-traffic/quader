# Remote repositories without a copy

Let a remote repository stream every download from its upstream and keep nothing, when another cache already keeps the artifacts.

```mermaid
flowchart LR
  accTitle: A download through a remote that keeps no copy
  accDescr: A client asks for an artifact. One stored before the box was cleared is served from the store; any other is fetched from the upstream, verified while it streams, and passed to the client without being stored.
  C["A client asks for an artifact"] --> S{"Stored before?"}
  S -->|"yes"| R["Served from the store"]
  S -->|"no"| U["Fetched from the upstream"]
  U --> V["Verified while it streams"]
  V --> P["Passed to the client,<br/>nothing stored"]
```

**Who:** the project's Owner, and holders of `repositories:write-config`
**Where:** the remote's settings, section **Cache**, **Keep a copy of every downloaded artifact**, checked by default

Clear the box when another cache already keeps the upstream's artifacts, such as another Quader installation in front of the same
upstream. Each download is then fetched from the upstream again; metadata such as package lists and a tag's manifest is still kept for
its period. The formats that can do this are marked **Without a copy** in [What works with which format](../reference/formats.md#remote-repositories).

## What changes

| | Kept (default) | Not kept |
|---|---|---|
| Upstream requests | One per artifact, then the stored copy | One per download |
| Malware scan, signature check, download counts, browsing | Yes | No: nothing is stored |
| A download in the audit log | Yes | Yes |
| While the upstream is down | The stored copy is served | Only what was stored before the box was cleared |
| A range request | The part asked for | The whole body, `200` |
| Downloads ahead, examination, syncs | Run | Download nothing; their settings stay and act again once the box is checked |

## What holds the box

The box stays checked, with the reason as its tooltip, while one of these needs the stored copy:

| Setting | Section |
|---|---|
| The mode **Mirror** | **Mirror** |
| **Only checked artifacts can be downloaded from this repository**, or the installation's switch of it | **Malware scan** |
| **Only artifacts with a verified signature can be downloaded from this repository** | **Signatures** |
| **Block versions that cannot be checked yet**, on a remote of container images | **Vulnerability scanning** |

While the box is cleared, these settings stand read-only with the same reason the other way round.

## What each format's clients meet

The box's help names it:

| Format | Without a copy |
|---|---|
| Container images | Images are not scanned for vulnerabilities either, and their signatures are not fetched from the upstream |
| Hugging Face | Files are served over HTTP, not through Xet; `huggingface_hub` cannot download a file above 50 GB that way |
| NuGet | A package's embedded icon, license and README answer `404` |
| Generic | A `<file>.sha256` the server lacks answers `404` ([Files](../formats/files-remote-and-virtual.md#without-a-copy)) |
| Every other format | Nothing beyond the table above |
