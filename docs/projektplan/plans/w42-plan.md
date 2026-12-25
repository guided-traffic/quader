# Plan W-42: Microsoft updates for isolated Windows Servers, through Quader

> **State (2026-12-25):** open, and postponed without a date. The owner decided on 2026-12-24: "Ergebnis in den Plan, W-42
> bleibt geparkt, danach setzen wir es um." On 2026-12-25 he answered the three questions of section J and first wanted to begin
> on the next evening, then decided: "B, wir machen erstmal die anderen Restliste fertig. Dann verschieben wir den Start von W42
> auf unbestimmt." So the rows of [security-fixes-plan.md](security-fixes-plan.md#the-order-of-the-follow-ups) come first, and
> W-42 starts when he says so. It is then built by this plan. Design 2 is chosen: Quader alone serves the isolated servers, no
> WSUS. The proof P0 ran in the night of 2026-12-23 to 2026-12-24: a Windows Server 2019 and a Windows Server 2025 without
> internet scanned, downloaded and installed their cumulative updates from a sample server, and took the update files over
> HTTPS. It set four conditions, designed in section D. The full record is [w42-p0-results.md](w42-p0-results.md). Nothing is
> built, nothing is in `docs/spec`. Nineteen packages, 57.5 builder-days (section F; the cleanup he added is not in the sum). A
> package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-24 against `main` at `6cb0470b6`, and revised the same day after three second readings. Marks: **[code]**
read in this repository on that day, with file and line; **[spec]** read in this repository's specification; **[V]** verified in a Microsoft source or
by a request to Microsoft's service, on 2026-12-02 or, where it says so, again on 2026-12-24; **[P0]** measured by the proof, one run a case unless it
says otherwise, or counted in what it recorded; **[3P]** a third party's source only; **[I]** inference. Every effort, second and size of something
not built is [I].

Sizes: GB is 10^9 bytes, as Microsoft and the proof count. Quader's screens show GiB (2^30 bytes); a sentence quoted from a screen does too.

## The design in one flow

```mermaid
flowchart TB
  subgraph net["Network with internet"]
    MS["Microsoft's sync service<br/>sws.update.microsoft.com, TLS, pinned root"]
    MC["Microsoft's download hosts<br/>plain HTTP, held to SHA-256"]
    subgraph Q["Quader: one repository of the format Microsoft Update"]
      S["Sync task: metadata of the chosen products (MU-3, MU-4)"]
      A["Approval: by hand (MU-6a) or by a rule after n days (MU-6b)"]
      D["Download ahead: every file of an approved update (MU-5a)"]
      M["Malware gate, with Microsoft's checksum (MU-12)"]
      O["Offer: only when every file is stored and servable (MU-6a)"]
      P["The client's protocol and the files (MU-7a, MU-7b, MU-5a)"]
    end
  end
  subgraph iso["Isolated network"]
    W["Windows Server 2016 to 2025<br/>group policy names Quader's address"]
  end
  MS --> S --> A --> D --> M --> O --> P
  MC --> D
  W -- "which updates do I need?" --> P
  P -- "metadata, then file ranges" --> W
```

## 0. The owner's words

- 2026-12-02: "Plane bitte die Unterstützung von Microsoft-Updates als Pull-Through Cache"
- On the first draft (a Delivery Optimization cache host): "Windows Update Server passt nicht. Die Windows Rechner sind Air Gaped und können keine
  Verbindung ins Netz aufbauen. Das geht nicht?" and "Quader hat Internet nur die Windows Server sind abgeschottet". That draft is withdrawn: with a
  cache host the client still asks Microsoft which updates it needs.
- On the choice of a design: "Wenn dann Weg 2, Quader ist allein, WSUS wird nicht beigestellt."
- Then: "Soll aber nur auf explizite Freigabe oder Wunsch von mir gebaut werden. Alles andere hat erstmal Vorrang."
- 2026-12-23: he released the proof P0 for that night, on his own hardware.
- 2026-12-24, after its result: "Ergebnis in den Plan, W-42 bleibt geparkt, danach setzen wir es um." and "Bitte alle Testergebnisse sauber
  dokumentieren", and ordered this plan. "danach" is after the fixes of the security review.

## A. Facts

### A.1 Isolated Windows Servers

- Microsoft supports clients with no internet against an internal server: "Your client computers don't need internet access. They only need network
  access to a WSUS server." [V, again 2026-12-24] (learn.microsoft.com, *Configure WSUS*)
- **Settings of a server:** `WUServer` and `WUStatusServer`, `UseWUServer=1`; the policy *Do not connect to any Windows Update Internet locations*;
  Delivery Optimization mode 99 (Simple, no cloud); the root of the update server's certificate in the machine's Trusted Root [V]. P0 set these
  policies by registry, the root for the run over HTTPS, and neither server asked for a name of the update service outside [P0].
- **Certificate trust lists** (`RootDirURL`): unset in the proof, and nothing failed for it [P0]. The old inference, that a failed fetch of them does
  not block updating, holds for the updates tested.
- **Transport:** Microsoft recommends TLS for the protocol's services and leaves the content on HTTP, since its hashes travel over the protected
  connection [V, 2026-12-24]. P0 showed the content over HTTPS as well; it did not try the services over HTTPS.
- **When a server asks:** by itself about every 22 hours at most, 5 hours after a failed metadata sync [V, 2026-12-24, MS-WUSP]. P0 started every
  scan, download and installation by a script and named the managed server in it: that a server scans, downloads and installs by its policies alone is
  not shown.
- **What a server installs** is signed by Microsoft; the update agent accepts no other install file [V, 2026-12-24].
- Defender definitions come through the same channel (product "Microsoft Defender Antivirus", classification "Definition Updates") [V]. Hotpatch on
  Server 2025 needs Azure Arc, so there is none in isolation [V].
- WSUS is removed in the preview of Windows Server 2028 and supported on 2025 and earlier; Microsoft names no successor for isolated networks [V]
  (*Removed and deprecated features*, 2026-11-16).
- **Measured are Server 2019 and Server 2025, x64, English** [P0]. Server 2016, 2022, 23H2, arm64 and other languages are not.

### A.2 Protocols

**Client to server: MS-WUSP**, revision 38.0 of 2026-02-09 [V].

- Four services below the server's address: `ClientWebService`, `SimpleAuthWebService`, `ReportingWebService` and `/Content`; the services SHOULD
  support HTTPS [V, 2026-12-24]. The document writes `/ClientWebService/Client.asmx`; all 120 calls of both clients went to
  `/ClientWebService/client.asmx` [P0]. The server names every file's address itself, in `GetExtendedUpdateInfo`, so `/Content` need not be on the
  same host or on HTTP [P0].
- Both clients called `GetConfig`, `GetConfig2`, `GetCookie`, `SyncUpdates` and `GetExtendedUpdateInfo`, and nothing else in 76 and 48 minutes [P0].
  The sample told them that no registration is needed, and to hold their reports back for nine hours (539 to 540 minutes).
- **`SyncUpdates`** is the hard part. The client sends the integer IDs of the detection rules it satisfies and of the updates it has cached; the
  server answers with what the client may evaluate next: detection rules with the action *Evaluate*, the parts of approved updates with *Bundle*,
  approved updates with *Install*. A first scan took 10 rounds on both; the largest answer, in a later scan
  of 2019, had 21.7 MB [P0].
- **An answer says whether to ask again.** `Truncated` true: ask again. False: the client asks again only if the answer held an update that is no
  leaf, and a leaf is an update no other one names as its prerequisite [V, 2026-12-24]. The sample sent one stage an answer, the rules first, the
  parts before the updates, with `Truncated` until the last one, 50 updates at most [P0]. WSUS cuts at 200 [V, 2026-12-24].
- **A part without its update is worth nothing.** In one scan the 2019 server was sent a part of 21.1 MB and then an empty answer, since the sample
  held the update itself back: it found 0 updates [P0].
- **What a client has cached can change.** The answer names such updates in `ChangedUpdates` (another action, deployment or leaf status since the
  cookie's time) and those it no longer needs as out of scope [V, 2026-12-24]. The sample sent neither, ever [P0].
- **The client decides, not the server.** Whether an update is needed is the client's evaluation of the rules in the metadata. An approval of an
  update no server needs costs nothing on the servers.
- **Faults** steer the client: `InvalidCookie`, `ConfigChanged`, `ServerChanged` (ask everything again), `CookieExpired`, `ServerBusy`,
  `FileLocationChanged` (ask for the files' addresses again) [V, 2026-12-24].
- **Files:** Delivery Optimization fetched every file, by `GET` with one range each; no client sent a `HEAD`. A file fetched whole came in ranges of 1
  MiB in mixed order, the 2019 `.psf` in ranges of 1 MiB in ascending order. Only the 2025 `.msu` came in small ones: 2,687, half of them below 71 KB,
  the smallest 108 bytes, mostly ascending. The 2019 server opens each file with a range of two bytes [P0]. **In bursts:** the 2025 server sent up to
  668 requests in one second over HTTP and 353 over HTTPS, the 2019 server up to 67 and 54 [P0].

**Quader to Microsoft: MS-WSUSSS** (probe of 2026-12-02, repeated and extended on 2026-12-24).

- `https://sws.update.microsoft.com/ServerSyncWebService/ServerSyncWebService.asmx` and `…/DssAuthWebService/DssAuthWebService.asmx`, in the order
  `GetAuthConfig`, `GetAuthorizationCookie` (a random name, an all-zero ID), `GetCookie`, `GetConfigData`, `GetRevisionIdList`, `GetUpdateData`. No
  account, no registration; the cookie lives about an hour; at most 100 documents a request [V].
- The certificate chain ends in *Microsoft Root Certificate Authority 2011* (valid until 2036-03-22), which common CA bundles lack: a client with the
  system's roots fails, one with that root pinned works [V].
- **The list is cheap:** the identities of the 351 revisions of two server products are 45 KB in under a second. Since 1 December 17 of them changed,
  since 24 September 36 [V, 2026-12-24].
- **A large document comes as a cabinet compressed with LZX**, window 2^21: the 2019 cumulative update's is 1.8 MB, 41 MB as UTF-16 [V, 2026-12-24].
  No Go library reads it: go-winio's LZX has a window of 32 KB, go-cabfile reads MSZIP only [V, 2026-12-24]. Microsoft's
  [sample](w42-p0-results.md#the-sample-server) starts an external program for it.
- **Content addresses are plain HTTP, on two hosts**, not one as this plan said before: `http://download.windowsupdate.com` and
  `http://dl.delivery.mp.microsoft.com`; the file name carries the SHA-1. Neither answers HTTPS with a certificate for its name [V, 2026-12-24]. Every
  file named SHA-1 and SHA-256 in its document (24 of 24 seen) [P0]; whether older documents do was not counted. Whether an address stops working
  after a time is not known.
- Terms for a third party's sync: none found; Microsoft's own sample under the MIT license does it [I].

**Volume.** An update's file list repeats files that other updates list too, so "as listed" counts them each time.

| What | Measured |
|---|---|
| Categories and detection rules | about 4,270 documents, 13 MB on the wire [V] |
| Server 2019 and 24H2 (2025) × Security, Critical, Update Rollups | 351 revisions, 159 updates, 11 of them not superseded; 1:45 min, 89 MB on disk, compressed. 693 files and 375 GB as listed; by name and size 459 different files, 107 GB [P0] |
| Server 2016 to 2025 × those and Updates | 1,191 revisions, 188 MB on the wire, 1,479 files and 759 GB as listed [V, 2026-12-02]; without repeats not counted |
| One cumulative update (2026-12) | 2025: 16 files, 12.4 GB, of which the server fetched 1.30 GB out of four files; 2019: one file, 893 MB, fetched whole [P0] |
| Four Windows images (`.wim`) in it | 9.0 GB, the same files in all 29 cumulative updates of 2025 (x64) since 2024-11 [P0] |
| New bytes of one cumulative update in 2026 | 2025: 1.7 to 2.9 GB; 2019: 0.7 to 0.9 GB; .NET 0.1 GB for 2025 and 0.2 GB for 2019 [P0]. About 4 GB a month for both, after about 12 GB once for 2025. December had a second one after two days: 2.1 GB more in 3 files for 2025, 0.9 GB for 2019 |
| Defender definitions | 24,311 revisions listed; 6,850 of them changed since 17 December, 1,966 since 23 December. A release names 124 to 130 parts, most of them deltas between two versions; 102 of one release's parts were read: 63 MB together, the largest 2.9 MB [V, 2026-12-24] |

No Go implementation of either side was found [V].

### A.3 Quader today

What the format finds built, and what stands in its way. The old list (no remote class of Generic, no cache cleanup, no quotas) is out of date: all
three are built.

| Topic | Today | What it means here |
|---|---|---|
| **Cleartext content** | `Client.Allowed` refuses an `http` address that a document of an `https` upstream names, `502 insecure_redirect` ([client.go:105](../../../internal/proxy/upstream/client.go)) [code], a MUST of R-REPO-039 [spec]. One exception is built: a source an upstream's document names (`AllowedSource`, [source.go:144](../../../internal/proxy/upstream/source.go)) [code] | **Blocks every file.** A second narrow check beside it, MU-1 |
| **Pinned root** | Remote clients trust the system's roots and `proxy.outbound.tls.ca_files`; `TrustStore` takes files only ([trust.go:37](../../../internal/outbound/trust.go)); one set of roots serves the upstream and an HTTPS proxy ([factory.go:467](../../../internal/outbound/factory.go)) [code]. No switch per repository (R-REPO-035), trust reloads without a restart (INV-20) [spec] | The sync cannot connect. MU-1 |
| **Presets** | Every preset of every format becomes a switched-off repository of the built-in project `upstream`, whose settings nobody can change (R-REPO-066, R-REPO-069) [spec]; [wellknown.go:202](../../../internal/wellknown/wellknown.go) knows no exception [code] | A repository without products, for good. This preset makes none. MU-1 |
| **Fixed members** | No fact lets a format fix a remote's address, its delivery mode or its cache period [code] | One fact for the three. MU-1 |
| Range on a miss | Waits for the whole file: only a request without `Range` is streamed ([artifact.go:153](../../../internal/proxy/artifact.go)) [code] | Would be the late first byte of P0. Avoided by D.5, not changed |
| Stored-only serve | `RemoteFetcher.Cached` never asks the upstream, and answers a lost object with `503 content_unavailable` ([remote.go:778](../../../internal/formats/remote.go)); it does not ask the delivery rules ([artifact.go:330](../../../internal/proxy/artifact.go)); `Serve` answers `GET`, `HEAD` and ranges ([host.go:364](../../../internal/formats/host.go)) [code] | The content route asks the rules first; no engine change |
| Download ahead | A queue row per version, run by `RunDownload` ([background_download.go:52](../../../internal/formathost/background_download.go)): four rows of a repository at once, 30 min an attempt ([wire_remote_downloads.go:36](../../../internal/app/wire_remote_downloads.go)), five attempts, then `failed` ([decide.go:79](../../../internal/remotecuration/queue/decide.go)); a finished file stays, a cut one continues within 20 hours of its first byte; at most 10,000 files a version ([remote.go:170](../../../internal/formats/remote.go)) [code] | 12.4 GB in five attempts need 1.4 MB/s, 11 Mbit/s. D.5 says what happens below |
| Bound of one download | All files of a version together within `maxArtifactBytes` ([background_download.go:114](../../../internal/formathost/background_download.go)), default 10 GiB ([outbound.go:27](../../../internal/config/outbound.go)) [code] | 12.4 GB would stop. The format sets its own default ([catalog.go:155](../../../internal/formats/catalog/catalog.go)): 50 GiB |
| One content, several paths | `SharedContent` links a stored file of the same repository instead of fetching it ([shared.go:23](../../../internal/proxy/shared.go)) [code] | The 9.5 GB that every 2025 cumulative update repeats (four images, the checkpoint of 534 MB) are fetched once |
| Approval | Delivery mode `onlyAllowed` ([contracts.go:20](../../../internal/remotecuration/contracts.go)); rules per package and version, up to 50,000 ([narrowing.go:79](../../../internal/remotecuration/rules/narrowing.go)); the store takes a system actor ([store.go:89](../../../internal/remotecuration/rules/store/store.go)) [code] | An approval is an allowing rule, a decline a blocking one |
| Allow and download | A rule alone starts no download; an allowed *request* queues one in the same transaction ([requests.go:672](../../../internal/remotecuration/requests/requests.go)), and a full queue is passed over in silence ([requests.go:674](../../../internal/remotecuration/requests/requests.go)) [code] | MU-6a queues for an approval and never takes the queue's word for the state |
| Quota | A quota never refuses a client's fill ([fill.go:19](../../../internal/quota/fill.go)); what the background adds by itself stops at the project's quota and at the capacity warning (R-STOR-029, `Bounds` of [service.go:45](../../../internal/remotecuration/queue/service.go)), which a single row does not ask; at the refusal level every fill gets `507` [code] | The rule's approvals ask `Bounds` themselves |
| Malware gate | Above `malware.max_size` (4 GiB) no scan at all; ClamAV reads a file up to `malware.scanner.max_file_size` (1 GiB, at most 2 GiB) and 2 GiB unpacked ([malware.go:49](../../../internal/config/malware.go)); `MaxFiles` is not set, so ClamAV's 10,000 holds; 5 min a scan, 10 min a read, five attempts, then `failed`. What it cannot finish (`unscannable`, `failed`) is served by default and refused where the repository's switch "Only checked artifacts can be downloaded" is on ([malware.go:641](../../../internal/malware/malware.go)). The model check stands in for a bound of size only ([malware.go:288](../../../internal/malware/malware.go)) [code] | D.8 |
| Signatures | `digitorus/pkcs7` is a dependency, allowed to `internal/signatures` and `internal/signing` by an architecture test ([signatures.go:8](../../../internal/archtest/signatures.go)) [code] | Microsoft's signature on a cabinet can be read there. MU-15 |
| Cleanup | `remote-cache-cleanup` removes what no client used for a repository's period, off by default ([cleanup.go:28](../../../internal/remotecache/cleanup.go)); a discard removes a version's files at once, and refuses one that the rules still deliver ([retention.go:137](../../../internal/remotecuration/retention/retention.go)) [code] | D.9 |
| Backup | `backup.exclude.remote_caches` (off) leaves remote files out; a restore then empties the caches by a purger every remote format registers (R-BAK-008) [spec] | MU-5a registers one |
| Connection test | Address, DNS, TCP, TLS, HTTP, credential, format, then a format's own stages ([probe.go:233](../../../internal/proxy/upstream/probe.go), [remote.go:681](../../../internal/formats/remote.go)); such a stage can only send a `GET` below the upstream's address ([catalog.go:646](../../../internal/formats/catalog/catalog.go)) [code] | The sync speaks `POST`, the files lie on other hosts. MU-1 widens the request, MU-8 adds four stages |
| A host's root | `BoundPaths` allows literal paths below `/.well-known/`, and `/v2/` for the format that declares it ([bound.go:52](../../../internal/formats/catalog/bound.go)) [code] | The client's address must carry a path (D.7), else the contract grows |
| Anonymous reads | `public` needs `auth.anonymous` on the default endpoint, a public project and an installation that lets the level be chosen (Q-AUTH-232); a further endpoint refuses anonymous requests and exposes nothing until told ([endpoints.go:91](../../../internal/config/endpoints.go)) [code] | Five switches, D.7 |
| Limits | An anonymous address has the profile "Anonymous": 50 requests a second, 1,000 at once, 64 transfers at a time, 30 GB an hour, 200 GB a day; the 65th transfer waits up to 10 s, then `429` ([model.go:182](../../../internal/limits/model.go), R-LIM-024). A further endpoint's own class is `external`, 50 a second and 300 at once (R-EP-015) [code] | One 2025 server alone is above the class; several behind one address are above the profile. D.7 |
| Rows and documents | Side tables per format, XML bounds ([xml.go:23](../../../internal/formats/untrusted/xml.go)) for a whole UTF-8 document in memory, at most 64 MiB; a memory meter ([workmem.go:47](../../../internal/workmem/workmem.go)), scheduled tasks ([wire_formats.go:300](../../../internal/app/wire_formats.go)) [code] | Small documents use the bounds as they are; the large ones need a streaming reader. MU-3 |

## B. The designs, and why 2

The record of what was weighed. The owner chose 2 on 2026-12-02; P0 found nothing against it.

| | Design | Effort then [I] | Isolated zone runs | Why not |
|---|---|---|---|---|
| 1 | WSUS stays, Quader is its upstream | 9–11 person-weeks | a WSUS, approvals there | The owner: no WSUS beside Quader. It ends with Server 2025 |
| **2** | **Quader is the update server** | 16–20 | nothing | — |
| 3 | `wsusscn2.cab` and `.msu` files by script | 2–4 | a script on every server | Security updates only, no Defender, 690 MB a scan and server |

Also rejected: a forward proxy to Microsoft (a tunnel out of the zone, nothing stored, nothing scanned). The old recommendation, 1 first and 2 later,
rested on half the effort and on a TLS exception for `/Content`. The exception fell with P0, and the core parts that made 2 expensive (cleanup,
quotas, download queue, approvals) have been built since for every format.

<a id="p0-the-result-2026-12-24"></a>

## C. The proof's result in short

The measurements, how they were taken and the second reader's corrections are in [w42-p0-results.md](w42-p0-results.md).

| Question | Answer | Record |
|---|---|---|
| Scan, download, install | **Yes on both.** 2019: 17763.3650 → 17763.9625 in three steps. 2025: 26100.32230 → 26100.34034 | [D.1](w42-p0-results.md#d1-scan-download-install) |
| Files over HTTPS | **Yes on both**, TLS 1.2, a private CA in the machine's store; 2019 installed from it, 2025 only downloaded. No exception for `/Content` is needed | [D.2](w42-p0-results.md#d2-content-over-https) |
| Drivers | Not tested: a virtual machine has no device for it | [D.3](w42-p0-results.md#d3-drivers) |
| ClamAV on update files | Minutes per file, and it proves little | [D.4](w42-p0-results.md#d4-the-malware-scan-of-update-files) |

The four conditions, each with its design:

1. **Steps.** The newest 2019 cumulative update needs build 17763.7558 or later. Approving only the newest leaves an older server without any. → D.4
2. **An approval wins over supersedence.** The step arrived only once the sample offered an approved update that a newer one supersedes. → D.4
3. **[No late first byte.](w42-p0-results.md#a-late-first-byte)** With first bytes 20 s late the 2025 client held itself to about 34 KB/s
   for six and a half minutes, and it cut a silent request after 8 to 10 s. After a refused TLS start it went on at 30 and 22 KB/s (two runs, not
   watched to the end). The pauses its log announced were 5 to 7.7 minutes. → D.5
4. **The malware gate needs a rule for update files.** With Quader's limits of today, given to `clamscan`, both cumulative updates ended at a
   limit; in Quader that is "could not be checked" (`unscannable`, `limits_exceeded`). → D.8

What was not tested is in [the record](w42-p0-results.md#not-tested) and, tied to the package that needs it, in section E.

## D. The design

### D.1 The shape: a remote repository like every other

One new format: id `msupdate`, shown as **Microsoft Update**, class `remote` only. No local class (nobody uploads a Windows update) and no virtual
class (a client has one update server).

| Quader's word | Here | Example |
|---|---|---|
| Repository | One set of products and one set of approvals, for one group of servers | `acme/windows` |
| Package | The Knowledge Base article | `KB5143582` |
| Version | One update of that article, shown by its product and architecture; the stored version string is Microsoft's update ID and revision, which no screen shows as a name (R-UI-283) | "Windows Server 2019, x64" |
| File | One file of the update, at `<KB>/<update ID>/<revision>/<file name>` | `…/windows10.0-kb5143582-x64_….cab` |

- **Why a package and a version:** delivery rules, requests, the tabs Upstream and Downloads, the search, the malware verdicts, the audit trail and
  the cleanup all work on them [code]. A model of its own would build each of these again.
- **The shown version is a field of its own.** A stored version has a display version beside its string
  ([hooks.go:275](../../../internal/formats/hooks.go)) [code]. Every shared screen that names a version (Upstream, Downloads, the package view, the
  search, the delivery rules) has to show it and to keep the ID in the details with its copy action. Which of them do was not checked; MU-5b brings
  the rest there, held by the render check `hash-primary`.
- **Why the update in the path:** the delivery gate decides from the path alone, so a path must belong to one version. Files that several updates
  share are linked, not fetched twice (A.3).
- An update without an article number (none among those P0 approved; the rest was not counted) is a package named by its title.
- Categories, detection rules and a bundle's parts are rows of the format, never packages.
- **What the format fixes:** the address of the upstream, the delivery mode `onlyAllowed` and the period of the cache cleanup (0, D.9). Another value
  is refused with `422`, and no form shows the fields.
- **No repository in the project `upstream`.** The preset "Microsoft Update" is offered in the creation form only. A repository made by the product
  has fixed settings (R-REPO-069), so its products could never be chosen. Weighed: letting an administrator change that one member there. It would
  open the rule for one format, and `internal` is a level no server can read.

### D.2 The sync from Microsoft

- **A task per repository, every four hours**, and a button "Synchronise now". It reads the list of identities whole (45 KB for two products),
  compares it with the rows and fetches the documents that are new, 100 at a time. No anchor is needed for server products; a list read whole also
  shows what Microsoft withdrew.
- **Configuration first** (13 MB, once; then its changes): the tree of products and classifications, and the detection rules every update names.
- **Trust:** exactly *Microsoft Root Certificate Authority 2011*, embedded with its SHA-256 fingerprint
  `847DF6A78497943F27FC72EB93F9A637320A02B561D0A91B09E87A7807ED7C61`, for the format's upstream alone. Weighed: the root beside the system's roots
  (survives a move to another CA, but any public CA could then vouch for the source of every checksum). Pinned alone is chosen, because D.8 rests on
  it. The cost: if Microsoft moves the service to another root, the sync stops with a sentence that says so and a release brings the new one. That is
  an exception to INV-20's "reloaded without a restart", named there.
- **Through an outbound proxy** the pin holds for the connection to Microsoft inside the tunnel; the TLS connection to an HTTPS proxy itself keeps the
  installation's roots. A proxy that breaks TLS open ends the sync, and the connection test says that this is why.
- **The address is fixed** to the preset. Another WSUS as the upstream is out of scope.
- **Decompression:** a bounded cabinet and LZX reader in Go, in the format's own package. Weighed: starting `cabextract` (a program in the image that
  parses untrusted input outside Go's memory safety) and extending a library (none has the window).
- **Bounds:** 8 MiB a compressed document, 256 MiB unpacked, read as a stream; the largest seen is 72 M characters, a 2016 cumulative update's [V]. A
  document past a bound is skipped and named, the sync goes on.
- **When it fails** the last state stays served. The repository says since when nothing new came, and why.

### D.3 Where the metadata lives

Rows of the format in PostgreSQL, per repository:

| Rows | Hold |
|---|---|
| Revisions | update ID, revision, a server-assigned integer ID (the client's currency), kind, article, title, release date, classification, products, architecture, the build it needs and the build it gives, whether a licence must be accepted |
| Relations | prerequisites (an AND of ORs), parts of a bundle, what it supersedes; from them whether an update is a leaf |
| Files | name, size, SHA-1, SHA-256, address, the kind Microsoft gives it (`PatchingType`: express or not) |
| Fragments | the three pieces of a document the protocol serves (core, extended, localized in every language of the document), compressed, cut into pieces of at most 1 MiB unpacked |
| Offers | per approved update: its state, the reason, when it changed (D.4, D.5) |
| Selection and sync | products, classifications, the last run's result |

- **Every fragment is in its table, the large ones in pieces.** The largest answer of P0, 21.7 MB, is 1.6 MB compressed with zstd [P0, computed
  2026-12-24], so a server's first scan reads about 2 MB from the database [I]. Weighed: large fragments as stored files of the repository. A file
  would count in the quota, show in the tree, wait for a malware scan, be decided by the delivery rules and be removed by the cleanup, and each of
  these would need an exception; and a sync would no longer be one transaction. The documents of two products and the categories have 487 million
  characters unpacked; the sample keeps them in 89 MB, compressed [P0]. The fragments need no more than that [I].
- **Answers are streamed** from the pieces, never built in memory; the replica's memory meter counts what is unpacked.
- **A backup** holds the rows always, and the files unless remote caches are excluded. After a restore without them the format's purger sets every
  offer back to "Downloading", and the next run fetches the files again.
- **A restore** can hand an integer ID out twice. The cookie therefore carries the repository's epoch, which a restore changes (`RestoredAt`,
  [host.go:88](../../../internal/formats/host.go) [code]); an old cookie is answered `ServerChanged` and the client asks everything again.

### D.4 Approvals and steps

**An approval is an allowing delivery rule**, a decline a blocking one. The mode is `onlyAllowed` and the format accepts no other: with "everything
except what is blocked" each synced update would be an approval, 107 GB for two products.

**Who approves** (question 2 of section J, answered on 2026-12-25: both):

- **The repository's rule:** products × classifications × "days after the release". The days are a setting with 3 in the field, and the wait has a
  switch of its own: off, the rule approves an update as soon as it is synced. After each run a task writes the allowing rules, with a system actor and
  the note "by the rule".
- **A person**, on the approvals screen or by the API. A person's decision always wins over the rule, in both directions.

**What the rule approves:** an update that is old enough and that no other update supersedes which is itself old enough. The second half matters.
Cumulative updates came every four or five weeks in 2026, seven of the last ten times after exactly 28 days [P0, from the release dates], and once two
days apart. "Nothing newer supersedes it" with a wait of 28 days or more would approve hardly anything, for good.

**What it never approves:** an update whose licence must be accepted. It waits for a person, and the screen says why.

**Who may do what**, by the rights R-CUR-005 already has [spec]:

| Act | Right |
|---|---|
| See what is offered | whoever may read the repository |
| See what waits, what was declined, what failed and why; approve, decline, "Synchronise now", "Try again" | `manage` on the repository (Maintainer, Owner) or an administrator |
| Choose products, classifications and the days | the right to configure the repository (`repositories:write-config`) or the project's Owner |

**Groups of servers are repositories.** A test ring and a production ring are two repositories with 0 and 7 days. Each has its own members, address
and approvals, and the bytes are stored once (the blob store holds a content once). The second costs one more sync and one more download from
Microsoft. Weighed: target groups inside one repository. The client names its group in the policy *Enable client-side targeting*, but that is a claim
nobody checks, P0 did not test it, and it needs a second level of approvals on every screen (about 4 to 5 builder-days more). It can be added later
without changing this.

**Steps.** What an update needs is in its metadata, in two forms [P0]:

| | The build it needs | The build it gives |
|---|---|---|
| Server 2019 | a detection rule that compares the registry value `UBR` with a number (`≥ 7558`), named as a prerequisite | `Package_for_RollupFix` with version `17763.9625.1.1` in the installation data |
| Server 2025 | `OSVersion ≥ 10.0.26100.4349` in the update's own condition | `ProductReleaseInstalled … 10.0.26100.34034` in the update's own condition |

- For every approved update with a needed build Quader looks among the updates it supersedes for the newest that gives at least that build and needs
  less itself, and repeats this for the one it found until nothing is needed. The updates found are **steps**: approved with it, and named so ("Step
  for KB5143582").
- For KB5143582 the step P0 took by hand, KB5120238, meets the rule: superseded, no needed build of its own [P0]. Whether a newer one does too was not
  looked at; the task takes the newest that does. For Server 2025 the step is probably KB5060842 of June 2025 [I]; no server of P0 needed one.
- **The forms of 2016, 2022 and 23H2 were not read.** MU-3 measures them against Microsoft's service before MU-6b is written. A form Quader does not
  know is said on the update, never guessed.
- **The client keeps the order.** It sees KB5143582 only once its prerequisite is satisfied. Nothing needs to be timed.
- A needed detection rule of another kind ("RS5 SSU version ≥ 2021.7C", satisfied by the servicing stack update KB5005112) is not a build. Quader
  names it on the update by Microsoft's own title. The rule approves KB5005112 by itself, since nothing supersedes it; for a person's single approval
  the screen offers the product's servicing stack updates beside it.
- A person who declined a step sees at the update: "Servers older than build 17763.7558 do not get this update: KB5120238 is declined."

**An approval wins over supersedence.** Quader offers what is approved, superseded or not. Reason: the steps need it, the client picks the newest
applicable one itself, and Microsoft advises against assuming that a superseded update can be declined, since the newer one may apply to fewer servers
[V, 2026-12-24].

**Taking an approval back** (a decline, or the task of D.9) is one transaction: the rule changes first, then the version's files are discarded against
the rules as they then are. The order matters: a discard refuses a version that the rules still deliver (`409 delivered`,
[retention.go:137](../../../internal/remotecuration/retention/retention.go)) [code]. If another rule still allows the version, it stays offered and
the screen says by which.

**Withdrawn by Microsoft** (no longer in the list, or expired): the offer ends for every server, also where a person approved it. The approval stays,
the files stay (a download that runs may end), and the screen says "Microsoft withdrew this update on 18 December." with the act "Offer it anyway".

### D.5 No late first byte

A file must start to flow at once, for thousands of small ranges: the 2025 client went into its limited phase 6 to 11 s after the start, and cut a
silent request after 8 to 10 s [P0].

| Option | What it takes | Verdict |
|---|---|---|
| **A · Offer an update only when all its files are stored and servable** | An approval queues the download; an offer's state follows the files; the content route serves stored files only and answers anything else at once | **Recommended.** Nothing in `internal/proxy` changes for it, the first byte comes from Quader's own store, and digest, scan and gate are done before any byte leaves |
| B · Pass a range through on a miss | A second path in `fetchArtifact` ([artifact.go:140](../../../internal/proxy/artifact.go)): ask the upstream for the range and relay it while the whole file is fetched beside it | No. A range from the middle leaves before the file's digest is known, the withheld tail ([integrity.go:20](../../../internal/proxy/integrity.go)) protects nothing there, and a strict malware gate cannot hold it: what was sent is sent. 2,687 ranges of one file would be 2,687 upstream requests |
| C · Both | B as the exception to A | No. B's costs for a case A removes |
| D · Set the client's download policy so that a pause does not throttle | A policy on every server | No. Not tried in P0, and it does not help against the cut after 8 to 10 s |

So an approval does four things: it writes the rule, queues the download in the same transaction, waits for the malware verdict where the repository
is strict, and only then turns into an offer.

| State of an approved update | Shown as |
|---|---|
| not queued: the queue is full, or the project's quota or the storage's warning level is reached | "Waiting for a place", with the reason |
| files queued or running | "Downloading, 7.6 of 11.6 GiB" |
| stored, verdict missing and the switch on | "Waiting for the malware check" |
| every file stored and servable | "Offered since …" |
| a download failed, a file refused, a step declined, a licence to accept | "Not offered:" and the reason, with its details |
| withdrawn by Microsoft | "Microsoft withdrew this update on …" |

- **The state is computed from the stored files**, the verdicts and the rules, never from the queue's row: a row can end with a file refused, be
  passed over by a full queue, or be `failed` while the file is there. It is computed after a sync, a rule's change, a stored or removed file and a
  changed verdict.
- **The correction** runs with the task, every four hours: every approved update with a missing file and no waiting or running row is queued again,
  whatever became of the last row; "Try again" does it at once. A failure that repeats (a wrong digest, a file Microsoft no longer has) is tried once
  a day. The rule's approvals ask the background's storage bounds first; a person's approval does not, and stops at the refusal level with `507` like
  every download.
- **On a slow line** this is what finishes the work. Five attempts of 30 minutes carry 12.4 GB at 11 Mbit/s or more. Below, the row fails, finished
  files stay, and the next run four hours later continues the cut file, which waits 20 hours from its first byte. The largest file seen (5.07 GB) so
  needs about 1 Mbit/s [I]. The screen shows "Downloading, 5.1 of 11.6 GiB. The next attempt starts at 14:00." Weighed: not counting an attempt that
  made progress. It would change every format's queue for this one, against Q-CUR-312 of 2026-12-20.
- **What it costs in storage:** the whole update, though a server takes a part: 12.4 GB for 2025's cumulative update of December, of which the test
  server fetched from four files of 2.3 GB; 0.9 GB for 2019's [P0]. Microsoft names about 10 GB per version and architecture [V, 2026-12-24].
- **Open saving:** the one 2025 server, already at 26100.32230, asked for 4 of the 16 files. Not asked for: the four Windows images (9.0 GB), the
  checkpoint update (534 MB), the files named *baseless* and those of the servicing stack (0.56 GB), and three small cabinets [P0]. A server at an
  older build may ask for more. If a client survives an immediate "not here yet" (section E, T4), these can be fetched at the first request. Not in
  the first version.
- **Express files** are those Microsoft marks `PatchingType="Express"`: 23 `.psf` and 23 `.cab`, all in older updates of 2019. The ending does not
  tell: the 54 different `.psf` of 2025 are marked self-contained [P0]. 2019 took 57 MB of one instead of a 14 MB cabinet [P0]. WSUS leaves them out
  by default [V, 2026-12-24]. Quader leaves them out where the update also names a self-contained file, if T5 shows that the clients accept it; until
  then they are stored.
- **A file without a SHA-256** is not fetched, and its update is not offered: "Microsoft names no SHA-256 for this file, so Quader does not fetch it."
  MU-3 counts how many there are.

**What the content route answers**, in this order, never waiting for anything:

| Case | Answer |
|---|---|
| The delivery rules do not deliver the update (never approved, declined, retired) | `403 not_allowed_in_repository`, `Cache-Control: no-store` (R-CUR-004) |
| The malware gate holds the file | the gate's own `403` |
| Stored | the file, `200` or `206` |
| Known, its object lost | `503 content_unavailable`; the correction queues the file again |
| Unknown path, or known and not stored | `404` |

### D.6 The protocol server

| Operation | What Quader does |
|---|---|
| `GetConfig`, `GetConfig2` | The proof's configuration, below |
| `GetCookie`, `GetAuthorizationCookie` | A cookie that names the repository's epoch, the configuration's version, the last change the client knows and an expiry of 5 days, as in the proof. An `oldCookie` without data (both clients sent one) is accepted. It grants nothing, so it is plain and every field is checked; a bad one is `InvalidCookie` |
| `RegisterComputer` | Accepted; nothing is stored |
| `SyncUpdates` | One stage an answer, below; an answer ends at 200 updates or 4 MB, never below one update |
| the same for drivers | An empty answer |
| `GetExtendedUpdateInfo`, `…2` | Extended and localized fragments of at most 50 updates, and the file addresses on Quader; English where the language asked for is missing |
| `GetFileLocations` | The addresses again, by digest, and a new cookie; a digest that no offered update has is left out |
| `RefreshCache` | The new integer IDs for the client's updates after `ServerChanged` |
| `ReportEventBatch` | Accepted and discarded |
| Every other operation, `/selfupdate` | A fault of the protocol, `404` |
| Content: `GET`, `HEAD`, one range | D.5 |

**`SyncUpdates`, a stage an answer.** The first stage that has something new for this client is the answer:

| Stage | Holds | Action | Leaf | `Truncated` |
|---|---|---|---|---|
| 1 | detection rules without a prerequisite | *Evaluate* | no | yes |
| 2 | rules whose prerequisites the client satisfies, again until none is new | *Evaluate* | no | yes |
| 3 | parts of the offered updates that stage 4 will hold | *Bundle* | as computed, mostly yes | yes |
| 4 | offered updates whose prerequisites are satisfied | *Install* | as computed, mostly yes | only while more of stage 4 follows |

- A part is sent only with an update that follows it. Nothing left: an empty answer, `Truncated` false.
- **Leaf** is computed over the whole store: false for everything another revision names as a prerequisite, whatever its kind.
- **`ChangedUpdates`** names what the client has cached and whose action, deployment or leaf status changed since the cookie's time (an update it knew
  as a prerequisite and that is approved now); **out of scope** names what it has cached and is no longer offered or needed. The cookie carries the
  time of the last change.
- **An offer's deployment:** `IsAssigned` true, so that a server set to install by itself does; `AutoSelect`, `AutoDownload` and
  `SupersedenceBehavior` 0; no deadline; `LastChangeTime` the time the offer began.
- **Addresses:** a file's address lies below an update offered now. `GetExtendedUpdateInfo` takes the offered bundle that contains the part,
  `GetFileLocations` the newest offered update with the digest.
- **An update taken back** between scan and download: its files answer `403` at once, `GetExtendedUpdateInfo` names it as out of scope, and so does
  the next scan. Where another offered update has one of its files, the next call with an older cookie is answered `FileLocationChanged`, after which
  the client asks `GetFileLocations` and finds the new address [V for the protocol; no server of P0 saw it]. The fault's name is the one of MS-WUSP's
  table of faults; its page on `GetFileLocations` writes `FileLocationsChanged`.

**The configuration**, property by property as the proof answered it, since both clients accepted exactly that [P0]:

| Property | Value |
|---|---|
| `IsRegistrationRequired` | false |
| `AuthInfo` | the plug-ins `PidValidator` and `Anonymous`, both without a service address. MS-WUSP asks for `SimpleTargeting` with one [V]; that form is the fallback if a client refuses ours |
| `MaxExtendedUpdatesPerRequest` | 50 |
| `ProtocolVersion`, `AutoAcceptEula` | 4.2, 0 |
| `EventBatchFlushAgeMin`, `…Max` | 539, 540 minutes |
| `PerformDriverSync` | 1 in the proof; 0 if T10 shows that the clients accept it |
| `ODFFileURL` | left out (T10): the proof named an address of Microsoft's, which no isolated server can reach |

- **State:** all of it in the database, the cookie included in the request, so any replica answers any request. During a rolling upgrade a draining
  replica's cut request is repeated at another one; while a migration runs the answer is `ServerBusy`.
- **Paths:** the services' paths are matched without regard to case. Each operation is a `POST` that only reads, and is declared so: an endpoint with
  exposure rules refuses every write.
- **Input is untrusted:** 1 MiB a request, the XML bounds of [xml.go](../../../internal/formats/untrusted/xml.go), lists of at most 800 satisfied
  rules and 44,000 cached updates, the limits Microsoft advises to raise its own server to when scans fail for them (KB4096317) [V, 2026-12-24]. Above
  them the answer is `InvalidParameters`.
- **Compression:** the protocol allows an own one (`xpress`); Quader does not offer it. Whether a client accepts HTTP's own was not looked at.
- **Load:** a first scan was 2.1 MB of answers for the 2025 server and 2.6 MB for the 2019 one [P0]. Each cumulative update of 2019 adds 21 to 22 MB,
  so a first scan that offers one is about 24 MB [I for the sum]. Later scans carry changes only. The offers and their rules are one
  small graph per repository, kept per replica under a revision number.
- **Errors** of the core (rate limit, not found, maintenance) are written in the protocol's fault shape; a full replica answers `ServerBusy`.

### D.7 Address, access, limits and TLS

**Address.** The servers' policy names `https://<host>/api/msupdate/<project>/<repository>`.

| Option | Needs | Verdict |
|---|---|---|
| **A path in the address** | Nothing in the core. A public project for old Windows versions sets such an address ([3P]: Legacy Update, `…/v6`); on 2019 and 2025 it is not shown | **Baseline**, shown by T1 before MU-7a |
| A host of its own, bound to the repository | `host_roots` exists; the contract must allow the protocol's four paths at a host's root beside `/.well-known/`; a DNS name and a certificate per repository | Fallback if T1 fails; about 2 builder-days more |

**Access.** The update agent sends no credential Quader could check [P0: none was sent], and Quader puts no credential into an address. So the
repository is **public**. That takes five things today [code]:

| | What | Who | Without it |
|---|---|---|---|
| 1 | The default endpoint admits anonymous requests (`auth.anonymous`) | operator | `409 public_not_allowed` |
| 2 | The installation lets the level `public` be chosen, or an administrator chooses it | administrator | `403 visibility_level_restricted` |
| 3 | The project is public | project's Owner | `422 above_project` |
| 4 | An endpoint that only the servers' network reaches, with `auth.anonymous: true` | operator | `401` for every server |
| 5 | An exposure rule there for this repository, whole | administrator | `404` for every server |

- The creation form checks 1 to 3 before saving and says which is missing and who can change it (MU-9). The setup page names 4 and 5 (MU-11).
- **The consequence:** the repository can be read without signing in on every endpoint that admits anonymous requests, the default one included. In it
  are Microsoft's public files, and the list of what is approved. It is a gap of the security page.
- **Weighed: a repository opened to anonymous requests on one endpoint only.** It would keep 1 to 3 out of the way and close the gap, and other
  formats could use it. It changes the core's decision point, 4 to 5 builder-days [I]. Not in this plan; additive.
- **Exposure:** the format is exposed whole or not at all. A document cut per endpoint would lack a prerequisite, and the server would be offered
  nothing.

**Limits.** Two sets count here, and both are too small as they stand (A.3). One 2025 server sent 668 requests in a second [P0], against a burst of
300 of the endpoint's class. Several servers behind one address count as one caller: 23 of them fetching one cumulative update (1.3 GB each) use up
the profile's 30 GB an hour. And a range that waits 10 s for a place is exactly the late first byte of D.5.

| Limit | For the servers' network |
|---|---|
| The endpoint's rate class | a class of its own: at least 1,000 requests a second and a burst of 3,000 per address; or none, since the endpoint's `max_in_flight` (1,024) bounds the replica |
| The download limits | a rule for the servers' address range (`address`, R-LIM-011) with a profile of its own: the same rate, no hourly and daily figures, no limit of parallel transfers |

MU-11 ships both as an example, MU-7b shows that the 65th parallel range is answered at once under them, P0b-2 measures them. What a client does after
a `429` was not seen (T9).

**TLS.** Everything over HTTPS, Microsoft's own recommendation for the services. P0 showed it for the content only; in the proof the services ran over
plain HTTP, so whoever sat between would have seen and could have changed which updates are offered. Quader therefore documents HTTPS as the only way,
and T2 shows it before MU-7a. **If T2 fails** there is no switch to fall back to: an endpoint speaks plain HTTP only where the installation has no
certificate at all (R-EP-004) [spec]. A plaintext endpoint beside TLS ones would be a new setting, an exception to INV-20 and a package of about 2
builder-days, with its risk on the security page. That would come back to the owner as a question of its own.

### D.8 The malware gate

**What the general rule says today:** a file ClamAV's limits end on is `unscannable` (`limits_exceeded`, R-MAL-008) or, after five attempts that ran
out of time, `failed`. Both are served by default and refused with `malware_not_checked` where the repository allows checked artifacts only. Both
cumulative updates of P0 end there: 2019's at ClamAV's 10,000 files after 2:50 min, 2025's by its size. A file above 4 GiB (`malware.max_size`), like
the largest image of 2025, is not even sent to ClamAV.

| Option | Effect | Verdict |
|---|---|---|
| Leave it | Works by default. In a strict repository no cumulative update is ever offered unless an auditor releases every file | Good enough to start, not to stay |
| Raise ClamAV's limits | 4:41 to 14:30 min a file, nothing for files of 2 GiB and more, and mostly deltas are read, so an OK says little [P0] | No |
| Exempt the format | Nothing is checked, and it looks as if it were | No |
| **The publisher check** | A check of Quader's own, after the pattern of the model check: the file's SHA-256 is the one Microsoft's sync service named over the pinned connection | **Recommended** (question 3, since it widens what "checked" means) |

How the publisher check works:

- ClamAV still runs wherever its limits allow, and **an infected verdict always wins**.
- Where ClamAV gives no verdict, the verdict is `clean` with the unit "publisher check", if the digest was held at the fill against a document read
  over the pinned connection. The model check's rule covers bounds of size only, so this is a rule of its own, and it is asked at every road that ends
  without a verdict:

| Road ([job.go](../../../internal/malware/job/job.go), [malware.go](../../../internal/malware/malware.go)) | Today | With the check |
|---|---|---|
| Above `malware.max_size`, never sent (`tooLarge`) | `unscannable` | publisher check |
| Above ClamAV's size, unpacked size or 10,000 files (`Combine`) | `unscannable` | publisher check |
| Five attempts out of time, `scan_timeout` or `read_timeout` (`retry`) | `failed` | publisher check |
| Failed for another reason (a crash, a lost object) | `failed` | stays `failed` |

- **What a person sees:** "Checked by Microsoft's checksum. ClamAV did not read it: it is larger than 1 GiB." The figure is the limit the verdict
  carries, never a constant of the screen. Never just "checked".
- **What it says and what not:** the bytes are the ones Microsoft published. It does not say that Microsoft published nothing harmful. The server
  checks Microsoft's signature again before it installs [V].

**Microsoft's signature as a second witness** can be read in Go for one container: `internal/signatures` already parses it for NuGet with its chain
and timestamp ([cms.go:203](../../../internal/signatures/scheme/nugetcms/cms.go) [code]).

| File | Signature |
|---|---|
| `.cab` | Microsoft's, in the container this reader knows [I] (MU-15) |
| `.wim`, `.psf`, the `.msu` of 2025 (a Windows image, not a cabinet) | none of that kind [I] |
| `.exe` (the malicious software removal tool) | another container, not read by it |

P0 checked no signature. So it is a fact shown on the file (MU-15, last and optional), not part of the gate.

### D.9 Storage and cleanup

- **A repository's own bound:** 50 GiB for one update; Quader's capacity guard refuses new downloads at its level, as everywhere. A project's quota
  counts the files. It never refuses them to a person's approval, and stops the rule's until there is room, the owner's earlier decision for remotes
  and their background work (R-STOR-029).
- **What an approval costs is shown before it is given:** "KB5143580, 11.6 GiB, 1.9 GiB of it still to download."
- **Superseded:** 30 days after a newer approved update is offered, an update that the *rule* approved and that is no step of an approved one is
  withdrawn, and its files are removed. The 30 days are a setting (0 keeps everything). A person's approval is never withdrawn by a task.
- **Cleanup on demand** (the owner, 2026-12-25: "Und wir brauchen einen Weg alte Updates die niemand mehr braucht auch wieder zu löschen."): a list of
  the superseded updates that are still offered or stored, those a person approved included, with their size, and a preview of what goes and what it
  frees. A person starts it. Not in the estimate of MU-13 yet.
- **Declined:** the offer ends at once, the files go as with every discarded version (D.4).
- **Withdrawn by Microsoft:** D.4. The files stay until a person declines the update.
- **The general cleanup of unused cache files** does not fit: an offered update that no server has fetched yet is unused and wanted. The format fixes
  its period to 0, and the rules above take its place.
- **Metadata** stays for the selected products; deselecting a product removes its rows.
- **Expected size [I]:** with the rule on for 2019 and 2025, two months of cumulative updates and the steps, about 21 GB: 18.0 GB for 2025 (its step,
  November's and December's update, which share 9.5 GB) and about 3.3 GB for 2019 and .NET. A month with a second update, as December was, adds about
  3 GB. The other server versions were not measured.

### D.10 Decided here, with the reason

| Choice | Reason | To change it later |
|---|---|---|
| A format of the platform, class `remote` | D.1 | expensive |
| Package = article, version = update | D.1 | expensive |
| A ring is a repository | D.4 | additive |
| Steps are found and approved by Quader | Condition 1 would otherwise be every administrator's homework | cheap |
| The rule looks past newer updates that are not old enough | D.4: else a long wait approves nothing | cheap |
| Offer only what is stored; the state follows the files | D.5 | cheap (T4) |
| No engine change for ranges on a miss, none in the queue | D.5 | — |
| Root pinned alone; address, mode and cache period fixed | D.1, D.2 | cheap |
| The preset makes no repository in the project `upstream` | D.1 | cheap |
| All metadata in the format's tables, large fragments in pieces | D.3 | a migration |
| No registration of computers, reports discarded | Quader then holds no list of servers and their patch level; WSUS's reports are not asked for | additive |
| Public repository, a closed endpoint for the servers | D.7: the client offers nothing better | additive |
| No e2e leg | No Windows runs in CI (section I) | — |
| Quader's own drawn icon with the format's name in its tooltip | Microsoft's logo only after its terms are read and recorded (Q-UI-225) | cheap |

**Decided by the development agent, and told to the owner** (both were questions of the first draft; his objection changes them):

- **Which products the form offers:** Windows Server 2016 to 2025 as one click each, none preset, the rest behind "More products" in the settings; the
  classifications Security, Critical and Update Rollups preset, which is what P0 ran. A click costs about 1 to 3 GB a month, for 2025 about 12 GB
  once, so it should be a click. Not chosen: 2022 and 2025 preset (downloads many GB for a version nobody has), and Microsoft's whole tree at once
  (hundreds of entries, "24H2" instead of 2025).
- **Defender definitions come right after the first version** (MU-14). Isolated servers need them most often, several times a day, but they are not
  proven, mean about 1,000 documents a day to sync, and would delay everything after them. T7 shows by then what a client fetches. Not chosen: with
  MU-6a, and not at all.
- **An installation that uses this format has a public repository** (D.7), and the operator's settings must allow it.
- **A superseded update that the rule approved leaves after 30 days** (D.9); what Microsoft withdraws is no longer offered, also where a person
  approved it (D.4).

## E. What still has to be proven (P0b)

On the owner's own hardware, only on his word (question 1). It needs what P0 needed ([setup](w42-p0-results.md#setup)): one Windows Server 2019 and
one 2025 without internet, a second of one kind, and one machine beside them; about 150 GB of disk. A 2016 and a 2022 are wanted for the second stage.
Two stages, each one night and about a day of preparation and writing down; for T3 the servers stand alone for a day more [I].

**P0b-1, against the sample server, before MU-7a:**

| | To show | Needed by | If it fails |
|---|---|---|---|
| T1 | `WUServer` with a path, both versions | MU-7a, MU-11 | A bound host (D.7) |
| T2 | The services over HTTPS, a private CA, TLS 1.2 and 1.3; a certificate whose revocation list cannot be reached | MU-7a, MU-11 | A plaintext endpoint as a setting of its own (D.7), back to the owner |
| T3 | Windows alone: only the policies, *Configure Automatic Updates* on 4, no script, one day. Does it scan, download and install? Does it register or report, and how large is the first `ReportEventBatch`? | MU-11 (what the setup page promises), MU-7a (the bound of 1 MiB) | The setup page adds the task or policy that starts it |
| T4 | A file that is not there: `403`, `404` and `503` at once. Does the client come back at the next scan? | MU-5a (which answer), the open saving of D.5 | Nothing: A of D.5 avoids it |
| T5 | KB5005112 without its two Express files | MU-6a (storage) | They are stored too |
| T6 | Two clients made from one image | MU-7a (what identifies a client) | — |
| T7 | Defender definitions: offered, fetched, installed; which of a release's parts are fetched | MU-14 | MU-14 falls or is cut anew |
| T8 | What the client sends for its target group | only if question 2 is answered with groups | — |
| T9 | `429` with `Retry-After` in the middle of a download, both versions | MU-7b, MU-11 (the limits) | The setup page takes the limits off for the servers' network |
| T10 | `PerformDriverSync` 0 and no `ODFFileURL` | MU-7a (the configuration) | The proof's values stay |

Beside them it makes test cabinets with `makecab` from a text of our own, one per LZX window from 2^15 to 2^20, for MU-2.

**P0b-2, against Quader itself, after MU-6b, MU-7b, MU-9 and MU-11:** scan, download and install by the setup page alone.

- **Start images below the steps:** a 2019 below 17763.7558 and a 2025 below 26100.4349 (the first release, 26100.1742). Only so is the step of 2025
  seen, which P0 never needed.
- The steps found by Quader; an update cached with *Evaluate* and approved between two scans; a decline between scan and download; `ServerChanged`; a
  cut answer.
- The cumulative update of 2025 **installed** from HTTPS: P0 downloaded it over HTTPS, and installed it from HTTP.
- The time to the first byte, on a replica that has not served the file; a `503` in the middle of a file.
- Two servers behind one address, at the same time, under the limits of MU-11.
- Quader's own scanner on both cumulative updates (P0 used ClamAV by hand).
- One 2016 and one 2022, if he gives them. Without, the form says "not tried with a real server yet" beside them.

**The manual** calls the format "not proven with a real server yet" from its first page on. P0b-2 ends with its own small commit that takes the
sentence out for the versions that passed. What it finds is work nobody has planned: about 2 builder-days are held for it [I], outside the sum of
section F.

Drivers, members of a domain and BITS stay untested (section L).

## F. The packages

Nineteen packages. Each lands green alone and leaves the product working. Identifiers are taken by each package when it writes its section; migrations
get their number at landing. Paths of new files are proposals.

| | Content | Depends on | Days [I] | Screen |
|---|---|---|---:|---|
| **MU-0** | The spec page and the documentation's frame | — | 2 | — |
| **MU-1** | Core: a pinned root, digest-bound cleartext content, fixed members, a preset without a repository, the probe's request | — | 4 | — |
| **MU-2** | The cabinet and LZX reader | — | 2.5 | — |
| **MU-3** | The sync client and the reader of update documents | MU-0, MU-2 | 5 | — |
| **MU-4** | The metadata store and the sync task | MU-1, MU-3 | 3.5 | — |
| **MU-5a** | The format: remote class, catalogue, settings, download ahead, content route | MU-4 | 5 | — |
| **MU-5b** | The format's place: the sync's API, icon, full manual page, format lists | MU-5a | 2 | yes, small |
| **MU-6a** | Approve and decline by hand, offers and their states | MU-5a | 3 | — |
| **MU-6b** | The repository's rule, the steps | MU-6a; question 2 | 2.5 | — |
| **MU-7a** | The protocol server: operations, stages, faults, and a Go client of it | MU-5a; T1, T2 | 4 | — |
| **MU-7b** | What changes between two scans, and the load | MU-6a, MU-7a | 2.5 | — |
| **MU-8** | The connection test's stages, the words of a failure | MU-1, MU-5a | 2 | yes |
| **MU-9** | Creation form and settings | MU-6b | 3 | yes |
| **MU-10** | The approvals screen | MU-6a | 3.5 | yes |
| **MU-11** | Setup page, guide, manual, the operator's part | MU-7a; T3 | 2.5 | yes |
| **MU-12** | The publisher check | MU-6a; question 3 | 3 | yes, small |
| **MU-13** | Withdrawal and cleanup, the one on demand of D.9 included | MU-6b | 2.5 | yes, small |
| **MU-14** | Defender definitions | MU-7b, MU-9, MU-13; T7 | 2.5 | yes, small |
| **MU-15** | Microsoft's signature shown on a cabinet (optional) | MU-5a | 2.5 | yes, small |

**Sum: 57.5 builder-days**, plus 2 to 3 days for P0b and the 2 held for what it finds. **A first usable version** is everything but MU-12, MU-14 and
MU-15: 49.5 days. The estimate of 2026-12-02 was 16 to 20 person-weeks (80 to 100 days); the cleanup, the queue, the approvals and the connection test
it counted have been built since.

**Order**, at most four builders. The figures are working days from the start, the end of each package in brackets:

| | In this order |
|---|---|
| Builder 1 | MU-2 (2.5) → MU-3 (7.5) → MU-4 (11) → MU-5a (16) → MU-6a (19) → MU-6b (21.5) → MU-9 (24.5) |
| Builder 2 | MU-0 (2); from 16: MU-5b (18) → MU-8 (20) → MU-12 (23) → MU-13 (25.5) → MU-14 (28) |
| Builder 3 | MU-1 (4); from 16: MU-7a (20) → MU-7b (22.5) → MU-11 (25) |
| Builder 4 | from 19: MU-10 (22.5) → MU-15 (25) |
| Test role | P0b-1 on any night before day 16; P0b-2 from day 25.5 |

- **The longest chain** is MU-2, 3, 4, 5a, 6a, 6b, 9, 14: 27 days; the order above needs 28. The first usable version stands on day 25.5, before
  P0b-2.
- Until day 16 there is work for one builder, beside MU-0 and MU-1, which fit into any gap before. The other places are free for other work.
- The owner's answers are needed: question 1 before day 16, question 2 before day 19, question 3 before day 20. His look at a screen is not counted in
  the days.

**Shared files.** Two kinds, so that the table above holds:

| Files | Rule |
|---|---|
| `internal/formats/testdata/contract.txt` and the contract's types (MU-1; MU-7a only if T1 fails), `internal/malware` (MU-12), the creation form (MU-9), the format's settings schema (MU-5a, then 6b, 13, 14 in this order) | One package at a time |
| `api/openapi.yaml` (MU-1, 5a, 5b, 6a, 6b, 8, 12, 13, 14) with `schema.d.ts` and the Terraform provider's client made from it; the messages in `web/src/locale/` | Shared with every format in work. Each package adds its own members; the lander merges and makes the generated files again |
| The spec page, `docs/developer/msupdate.md`, `docs/security/microsoft-update.md`, the manual's page | A section per package. MU-0 makes the first and the third with all headings, MU-3 the second, MU-5a the fourth |
| `internal/formatdata/msupdate/` (MU-4, 5a, 6a, 6b, 7b, 12, 13, 14) | A file per topic, never one file of queries for all |

### What each package contains

<details>
<summary><b>MU-0 · The spec page</b> (2 days)</summary>

- **Content:** section D as requirements. The page fixes the names, the path grammar, the rows, the operations with their answers, the offer's states,
  the rule and the steps, the rights, the bounds and the error shape. Questions 2 and 3 stand with the recommended answer and are changed with the
  owner's.
- **Files:** `docs/spec/formats/microsoft-update.md` (new), its row in [spec/README.md](../../spec/README.md); `docs/security/microsoft-update.md`
  (new, the trust chain and what it does not cover); this plan.
- **Spec areas it announces elsewhere**, written by the package named: R-ARCH-008, R-REPO-035, R-REPO-039, R-REPO-043, R-REPO-066 and INV-20 (MU-1),
  R-REPO-062 and the signature tables R-SIG-002 and R-SIG-063 (MU-5a), remote curation (MU-6b), malware scanning beside R-MAL-044 (MU-12), storage
  beside R-STOR-045 (MU-13), the connection test R-UI-288 (MU-8).
- **Tests:** `coverage -links` and `-check`. **CI:** 0 s.

</details>

<details>
<summary><b>MU-1 · Core: what a format may declare of its upstream</b> (4 days)</summary>

- **Content:** five additions to the contract, in one change. They only add, so the contract's version stays 35
  ([formats.md](../../developer/formats.md#how-to-add-a-format), "Changing the contract"); what goes with them: R-ARCH-008's block, a check in the kit
  with its broken test format, an ADR, `contract.txt` made again.

| Addition | What it does |
|---|---|
| Pinned roots | The preset's host is verified against the roots the format embeds, instead of the system's. The TLS connection to an HTTPS proxy keeps the installation's |
| Cleartext content hosts | Below |
| Fixed members | Members of the repository document the format sets to one value: here `remote.url`, `remote.delivery.mode`, `remote.cache.unusedRetentionHours`. Another value at a create or an update is `422` with `fixed_value`; `GET /api/v1/formats` lists them, and the forms leave the fields out |
| A preset for the form only | `wellknown.Declared` makes no repository of the project `upstream` from it |
| The probe's request | A format's own stage may send `POST` with a body, or a `GET` with a range to one of the preset's extra hosts, held to `MayReach`. Today it is a `GET` below the upstream's address only |

- **The cleartext rule:** a check of its own beside `AllowedSource`, asked for an artifact's fetch only. It admits an `http` address of an `https`
  upstream if the format names that host as a content host, the host is among the repository's allowed ones (the preset's `extraHosts`), the file's
  SHA-256 is known from a document read over TLS and binds whatever the checksum policy says, and the request carries no credential and no custom
  header. `Client.Allowed` itself stays as it is, so everything else is `502 insecure_redirect` as today. Redirects from `https` to `http` stay
  refused.
- **Code:** [source.go](../../../internal/proxy/upstream/source.go) and `internal/proxy/fetch.go`; the client's options in
  [clients.go](../../../internal/proxy/upstream/clients.go); roots from memory in [trust.go](../../../internal/outbound/trust.go), kept apart from the
  proxy's in [factory.go](../../../internal/outbound/factory.go); `Facts`, `UpstreamPreset` and `ProbeRun` in
  [catalog.go](../../../internal/formats/catalog/catalog.go) with their checks at `Register`;
  [wellknown.go](../../../internal/wellknown/wellknown.go); the validation in `internal/repository`; the test's `MayReach` in
  [probe.go](../../../internal/proxy/upstream/probe.go), which asks the cleartext rule for the second case, a host that is only probed.
- **Serves other formats:** pinned roots, fixed members and the probe's request are general; no other format needs them today. The cleartext rule is
  for upstreams that publish strong digests over TLS and files over HTTP; no other preset does.
- **Spec:** R-ARCH-008; R-REPO-035 (a format's pinned roots); R-REPO-039 and R-REPO-043 (the exception and its conditions); R-REPO-066 (a preset
  without a repository); INV-20 with its two named exceptions (content held to a SHA-256 from a document read over TLS; an embedded root that only a
  release renews) as a change of ADR-127.
- **Tests:** unit, in process, two small TLS servers with generated roots, one of them behind an HTTPS proxy with another CA: about 0.7 s, bytes.
  Every condition of the cleartext rule has a case in which it alone is missing. Integration: one case in an existing remote area, about 1 s.
- **Docs:** `docs/developer/formats.md`, `proxy.md`, `tls.md`, `wellknown.md`; `docs/security/egress.md`, `remote-repositories.md`,
  `transport-encryption.md`.

</details>

<details>
<summary><b>MU-2 · The cabinet and LZX reader</b> (2.5 days)</summary>

- **Content:** a reader for a cabinet of one folder and one file, stored or LZX, as a stream with a bound on the output; every length checked before
  it is used; memory is the window and one block. Multi-part cabinets, other compressions and other shapes are refused by name. The sync service uses
  window 2^21; the windows from 2^15 to 2^20 are refused by name until P0b-1's cabinets show that they are read right.
- **Files:** `internal/formats/msupdate/cab/` (new). No new dependency.
- **Tests:** unit: two small documents the sync service answers (kilobytes, their origin in a file beside them), later the cabinets of our own text
  from P0b-1, their content held to its SHA-256; tables of damaged headers; a fuzz target. About 1.5 s, under 100 KB of data. The 41 MB document is
  unpacked once by hand and its time written down.
- **Before its fixtures land:** what Microsoft's terms say about metadata in a public repository is read and written beside them. If they do not allow
  it, the fixtures are documents of our own, packed with `makecab`.
- **Docs:** a paragraph in the format's developer page (MU-3 begins it).
- **Beware:** the translation of `E8` calls in LZX is part of the format; the metadata does not use it as far as seen [I]. Implement it or refuse it
  by name.

</details>

<details>
<summary><b>MU-3 · The sync client and the reader of update documents</b> (5 days)</summary>

- **Content:** the six operations of A.2 over a given HTTP client, with the cookie's renewal, the batches and the retry of a busy service; the reader
  that turns a document into the rows of D.3 and the three client fragments; the forms of a needed and a given build; the licence flag; an update's
  files with their digests and `PatchingType`.
- **Files:** `internal/formats/msupdate/dss/` and `internal/formats/msupdate/update/` (new); in `internal/formats/untrusted` a streaming walk over XML
  with UTF-16 to UTF-8 on the way. It holds the rules of [xml.go](../../../internal/formats/untrusted/xml.go) (no document type, depth, names, counts)
  with bounds of its own: `CheckXML` takes a whole UTF-8 document in memory, and its limits can only be lowered.
- **Known traps of the sync [V, 2026-12-24]:** an empty `oldCookie` element is refused, leave it out; protocol version `1.7` in `GetCookie`; documents
  come plain or compressed in one answer; the content is UTF-16 inside the cabinet.
- **Known traps of the fragments** (read in Microsoft's sample, MIT, 2026-12-24; both clients accepted its result [P0]). The sample holds a whole
  document in memory, this reader may not:

| Fragment | Made of | Rules |
|---|---|---|
| Core | `UpdateIdentity`, `Properties` cut to `UpdateType`, `ExplicitlyDeployable`, `AutoSelectOnWebSites`, `EulaID` and `OSUpgrade`, `Relationships`, `ApplicabilityRules` | The driver metadata inside the rules is emptied |
| Extended | `Properties` without the twelve attributes that are of the server or of the core, renamed `ExtendedProperties`; `Files`; `HandlerSpecificData` | |
| Localized | the `LocalizedProperties` of one language | |
| All | | Elements and attributes lose their namespaces; the elements of the rules keep a literal prefix: `b.` for the base rules, `m.` for MSI, `d.` for drivers |

- **Tests:** unit against a stub in process: recorded answers of 1 to 40 KB, cut down for the large ones; the fragments against those P0 recorded for
  the same updates; one document of 2 MB is made at test time to hold the streaming; a fuzz target for the walk. The step forms by the updates of P0.
  About 4 s, under 300 KB in `testdata`. The terms of MU-2's fixtures hold here too.
- **A measurement, not a test**, against Microsoft, its numbers in the developer page: one whole sync of two products (time, memory, bytes); for 2016,
  2019, 2022, 23H2 and 2025 the forms of a needed and a given build in every cumulative update, whose list MU-6b starts from; how many files name no
  SHA-256.
- **Docs:** `docs/developer/msupdate.md` (new). **Spec:** the page's sections on sync and documents.

</details>

<details>
<summary><b>MU-4 · The metadata store and the sync task</b> (3.5 days)</summary>

- **Content:** the tables of D.3, the port, the task per repository with its schedule, the change of the selection, the fragments in pieces, the
  offers table (empty until MU-6a), the graph per repository in memory with every revision's leaf status, dropped rows of a deleted repository and of
  a deselected product.
- **Files:** a migration in `internal/meta/postgres/migrations/`, `internal/formatdata/msupdate/` (new), `internal/app/wire_msupdate.go` (new) after
  the pattern of [wire_formats.go:300](../../../internal/app/wire_formats.go), with the upstream's client from
  [clients.go:176](../../../internal/proxy/upstream/clients.go) so that egress rules, outbound proxies and the offline state hold.
- **Not registered as a format yet:** the task runs in tests only. Its line in the manual's tasks, its schedule's key and its metrics come with MU-5a.
- **Tests:** unit for the graph: about 1 s. Integration, area `msupdateremote` (new, the name the shard plan asks for): two syncs from the stub, a
  changed selection, a cut run that continues, two replicas and one run: about 4 s, 60 KB.
- **Docs:** `docs/developer/database.md`, `docs/developer/msupdate.md`.
- **Backup:** each table's class in the registry of tables; what a restore resets is said in `docs/developer/backup.md`.

</details>

<details>
<summary><b>MU-5a · The format: remote class, catalogue, downloads, content</b> (5 days)</summary>

- **Content:** the format registered with the class `remote`, by the checklist of [formats.md](../../developer/formats.md#how-to-add-a-format), with
  everything a gate asks of a registered format:
  - facts (the preset with both content hosts, bound 50 GiB, the fixed members, no Bastion, exposed whole), descriptor (probes, download unit, bounds
    of documents, canonical version), view, catalogue and `VersionProbe` over the stored metadata
    ([catalogue.go:19](../../../internal/formats/catalogue.go)) with recorded answers for its kit check;
  - `ProbeContent` with an update's files; `UpstreamRequest` with the file's absolute address from the rows, by the format's data port (neither a map
    of addresses nor documents that name artifacts); `BeforeArtifact` with SHA-1 and SHA-256; `SharedSource`;
  - the settings member: products and classifications in `SettingsSchema`, `repository.Settings`, the API document and both languages' words. The five
    Windows Server versions are constants of the format with Microsoft's category IDs (MU-3 reads them), so a new repository can name them; any other
    product is held against the synced tree. A repository without a product says so and syncs the tree only;
  - the content route with the five answers of D.5. It does not declare that its client checks a digest, so no download is ever handed to a signed
    link of the object store, which an isolated server could not reach;
  - the backup's purger `internal/backup/fixup/msupdate.go`; "no signature of its own" with the reason; "no version line" for the cleanup rules.
- **Kit:** its checks 23, 24 and 28 want a refused version's file, a list and a file with other bytes. The format's fixture is seeded with an approved
  and a declined update; where a check needs a list the protocol does not have, the fixture says so with its reason.
- **After it** an administrator can create the repository by the API or the general form, choose products by their name, browse updates in the tab
  Upstream, allow one and see it downloaded. No server can use it yet, and the manual's page says so: a short page lands with this package, since a
  format a user can create has one from its first package.
- **Files:** `internal/formats/msupdate/` (new), [all.go](../../../internal/formats/all/all.go), `api/openapi.yaml`, the first setup template with its
  guide and clients, the per-format tables in `web/src`; the metrics and the schedule of MU-4's task with their lines in the manual.
- **No e2e leg:** the format's line in the exemption list of [e2elegs_test.go:955](../../../internal/tools/ciworkflows/e2elegs_test.go) with the
  reason; its files in `screen_format_paths` and `SCREEN_FORMATS` of `.github/scripts/e2e-legs.sh`; `FORMATS` and `BUDGET` of
  [selection.ts](../../../web/e2e/renders/selection.ts).
- **Tests:** the contract's kit: 0.3 s. Unit: 2 s. Integration in the area `msupdateremote`: allow, download from a stub with files of 4 KB, a wrong
  digest, a linked file, ranges and `HEAD`, each answer of the content route at once: about 4 s; in the backup's area a restore without remote caches:
  about 1 s.
- **Spec:** the rows of R-REPO-062, R-SIG-002 and R-SIG-063. **Docs:** `docs/manual/formats/microsoft-update.md` (new, short) with its line in
  `nav.yaml`, `docs/developer/msupdate.md`.

</details>

<details>
<summary><b>MU-5b · The format's place in the product</b> (2 days)</summary>

- **Content:** the API of the sync that MU-9's screens read: the tree of products, the last runs with what failed, "Synchronise now", with the rights
  of D.4; Quader's own icon with its tooltip; the display version in the shared screens that do not show it yet (D.1); the manual's page in full, as
  far as the format is built; every page that lists formats by mechanism (manual, `docs/developer/`, `docs/security/`), `format-capabilities.md` made
  again; the row in [FULL.md](../FULL.md); the format's column in
  [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) with measured seconds.
- **Spec:** the format page's section on the API.
- **Tests:** component tests under 0.5 s; the API's cases stand in MU-5a's integration test, under 0.5 s more. Renders: the format's cards in existing
  screens, no new pair. **Screen:** shown before it lands.

</details>

<details>
<summary><b>MU-6a · Approve and decline by hand, offers</b> (3 days)</summary>

- **Content:** the approval as one act: rule and queue row in one transaction; a full queue or a storage bound becomes the state "Waiting for a
  place", not silence; the offer's state of D.5, computed from the stored files, with its events and the four-hourly correction; taking an approval
  back (D.4); a file whose host answers `403`, `404` or `410`: its update's document is read again before the next attempt, in case the address is a
  new one. The API: list with states, approve, decline, "Try again", "what would this cost", with the rights of D.4.
- **Code:** `PutTx` and `DeleteTx` of the [rule store](../../../internal/remotecuration/rules/store/store.go), `DiscardTx` of the
  [retention](../../../internal/remotecuration/retention/retention.go) with the repository's rules as they are after the change, `Service.Add` of the
  [queue](../../../internal/remotecuration/queue/service.go); `internal/formatdata/msupdate/`, `api/openapi.yaml`.
- **Tests:** unit: the states as a table, a full queue, spent attempts, a lost file, a bound: 0.7 s. Integration: approve, download, offer; a decline
  takes it back; a second rule that still allows it; a strict repository waits; a plain reader is refused each act: 2.5 s, kilobytes.
- **Audit:** an event for an approval taken back; each rule names the person. **Metrics:** a gauge of approved updates by state (the state is the
  label, never an update).
- **Docs:** manual page, developer page, `docs/security/permissions.md`, `docs/developer/observability.md`.

</details>

<details>
<summary><b>MU-6b · The repository's rule and the steps</b> (2.5 days)</summary>

- **Content:** the rule (a switch and the days, in the format's settings) and its part of the task, which writes and withdraws allowing rules with a
  system actor and asks the storage bounds first; the steps of D.4; what the rule never approves (a licence to accept).
- **Starts from** MU-3's list of the builds each cumulative update needs and gives. A form of 2016, 2022 or 23H2 that is not among the two known ones
  is added here, or named on the update.
- **Beware:** a subject has one rule, and `Put` replaces it. The task never writes over a rule a person wrote, nor removes one.
- **Tests:** unit: the steps over the updates of P0 and over made chains (two steps, a declined step, an unknown form, a cycle); the rule's days with
  a clock: monthly updates with a wait of 30 days, two releases two days apart with a wait of 3; a licence: 1 s. Integration: sync, rule, step,
  download, offer: 1.5 s, kilobytes.
- **Spec:** the format page; in `remote-curation.md` that a rule can come from a format's task and what a person's rule does to it.
- **Audit:** every rule says "by the rule", a change of the rule or the selection is an event of its own. **Docs:** manual page, developer page,
  `docs/security/remote-curation.md`.

</details>

<details>
<summary><b>MU-7a · The protocol server and a Go client of it</b> (4 days)</summary>

- **Content:** the operations of D.6 as routes of the format, the configuration, the cookie, the stages of `SyncUpdates`, the addresses of the files,
  the streamed answers, the faults, the bounds; a small Go client in the test tree that scans as P0's logs show it.
- **Files:** `internal/formats/msupdate/wusp/` (new), the format's routes and `WriteError`; the client in `test/integration/msupdateremote/`.
- **Beware:** each operation is a `POST` that reads: declare it so, or an endpoint with exposure rules answers `403 endpoint_read_only`. The
  protocol's paths name no package: declare them the repository's own, or such an endpoint hides them
  ([exposure.go:21](../../../internal/formats/exposure.go)).
- **Until MU-6a has landed** the offers are empty: a server that asks is offered nothing. The two can be built side by side.
- **If T1 fails:** `BoundPaths` in [bound.go](../../../internal/formats/catalog/bound.go) admits the protocol's paths at a bound host's root: a
  contract change, 2 days more.
- **Tests:** unit: a case per stage against the recorded requests of both clients, shortened to their IDs; a part whose update is held back is not
  sent; `Truncated` and the leaf flag in each; every fault; the services' paths in another case; an answer of 2 MB made at test time under a fixed
  bound of memory; a fuzz target for the request's reader: 2.5 s. Integration: the Go client's first scan and a download by ranges, the first of two
  bytes as 2019 asks it, on an endpoint with an exposure rule: 3.5 s, kilobytes.
- **Metrics:** a counter by operation and fault, a histogram of the duration and the bytes of `SyncUpdates`, one of the time to a file's first byte. A
  client's ID is neither a label nor in a log.
- **Docs:** `docs/developer/msupdate.md` with the protocol's tables, `docs/developer/observability.md`, `docs/security/microsoft-update.md`,
  `docs/security/endpoints-and-exposure.md`.

</details>

<details>
<summary><b>MU-7b · What changes between two scans, and the load</b> (2.5 days)</summary>

- **Content:** `ChangedUpdates` and out of scope, the cookie's time of the last change, `ServerChanged` with `RefreshCache`, `ConfigChanged`,
  `FileLocationChanged` with `GetFileLocations`; the graph per replica under its revision number.
- **Tests:** unit: the difference of two states as a table: 1 s. Integration with the Go client, 3 s, kilobytes: a second scan without news; an update
  cached as a rule's prerequisite and approved since; an update that stopped being a leaf; a decline between scan and download; a new epoch; under
  D.7's limits the 65th parallel range is answered at once.
- **A measurement, not a test:** ten and a hundred of the Go client scanning at once against one replica: the time, the memory, the database's share,
  in the developer page.
- **Docs:** `docs/developer/msupdate.md`.

</details>

<details>
<summary><b>MU-8 · The connection test's stages, the words of a failure</b> (2 days)</summary>

- **Content:** after the stages every remote has (address, DNS, TCP or the proxy, TLS with the certificate and the pinned root, HTTP) four of its own:
  **Sign-in** (the three cookie calls), **Configuration** (products read), **Updates** (the list of one product, with its number), **Download hosts**
  (one byte of a known file from each host). A failed stage shows its request and answer, those after it are marked as not reached (R-UI-288).
- **A failed sync and a failed download** say in a sentence what went wrong, whose it was and what helps, with the details one click away (R-UI-299).
- **Code:** `formats.ProbeStager` ([remote.go:681](../../../internal/formats/remote.go)) with MU-1's request; the stages, facts and reasons in
  [connection-test-words.ts](../../../web/src/app/shared/ui/connection-test-words.ts) and the reasons in `api/openapi.yaml`; the classes of the sync's
  failures; the words in both languages.
- **Tests:** unit: each stage failing once, a TLS connection broken open by a proxy: 1 s. Renders: the existing screen with this format's stages, 6
  (one pair). **Screen:** shown before it lands.

</details>

<details>
<summary><b>MU-9 · Creation form and settings</b> (3 days)</summary>

- **Content:** "New Microsoft Update repository" as in section G; the check of the three switches a public repository needs (D.7), before saving, each
  with who can change it; the settings page with the same fields; there, once the first sync has read it, the product tree with a search behind "More
  products"; behind the advanced settings the classifications and the last runs of the sync with what failed; "Synchronise now" and the state of the
  last sync, which renews itself.
- **Beware:** a format's settings stand behind "Advanced settings" today. Its first two fields belong into the main form. The component that draws a
  format's settings can already draw named ones only (`only` and `omit` in
  [format-settings.ts:319](../../../web/src/app/features/repositories/format-settings.ts)); a second place for it in the form and a mark in the schema
  that a member is a main one are new.
- **Files:** `web/src/app/features/repositories/repository-create.ts` with its template, a component of the format beside it.
- **Tests:** component tests: 2 s. Renders: creation, settings, sync state: 18 (three pairs), 3 runner minutes. **Screen:** shown before it lands.

</details>

<details>
<summary><b>MU-10 · The approvals screen</b> (3.5 days)</summary>

- **Content:** the tab **Updates** of the repository: what waits for a decision, what is offered, what was declined; per update its article with
  product and architecture, title, release date, classification, size, state and, where there is one, "Step for …"; approve and decline for one and
  for several; before an approval its cost; "Try again"; the state "Microsoft withdrew this update"; superseded updates folded away with a switch. A
  plain reader sees what is offered and no act (D.4). The numbers of a running download are the shared `<quader-transfer-figures>`, the lists page,
  one scrollbar.
- **Files:** `web/src/app/features/repositories/msupdate/` (new), the repository's tabs.
- **"Step for …"** shows what MU-6b stores; until then no update has one.
- **Tests:** component tests: 2 s. Renders: list, details, bulk with its cost, empty and error, the list as a plain reader: 30 (five pairs), 5 runner
  minutes. **Screen:** shown before it lands.

</details>

<details>
<summary><b>MU-11 · Setup page, guide, manual, the operator's part</b> (2.5 days)</summary>

- **Content for the servers:** the setup page of section G with the group policy's values and the same as a PowerShell script; how to import the CA;
  how to see that it works; the first steps for an administrator; what a server must reach (Quader's address and nothing else).
- **Content for the operator:** an example of the servers' endpoint for Helm and Compose (its address, `auth.anonymous`, the exposure rule, the rate
  class), the profile and the rule of the download limits (D.7), DNS and certificate, the three outbound addresses, how much storage to plan.
- **Files:** `internal/formats/msupdate/setup.go` and `guide/`, `web/src/app/features/setup/clients.ts`, `docs/manual/formats/microsoft-update.md`,
  `docs/manual/operate/endpoints.md`.
- **Tests:** the setup's snippets as unit cases, the example's values through the chart's lint; renders: 6 (one pair); one pair of screenshots for the
  manual, about 110 KB. **Screen:** shown before it lands.
- Its sentences about what a server does by itself wait for T3.

</details>

<details>
<summary><b>MU-12 · The publisher check</b> (3 days)</summary>

- **Content:** D.8. A port beside `Models` in [job.go:81](../../../internal/malware/job/job.go), answered by the format's rows: is there a live file
  with this digest whose document named it and was read over the pinned connection? Asked on the three roads of D.8's table: `Combine`
  ([malware.go:275](../../../internal/malware/malware.go)), `tooLarge` and the last attempt of `retry`. The verdict's unit and the limit it carries;
  rows waiting as `unscannable` or `failed` for time are asked again once.
- **Spec:** `malware-scanning.md`, beside R-MAL-044, and an ADR. **Docs:** `docs/security/malware-scanning.md`,
  `docs/manual/security/malware-scanning.md`.
- **Tests:** unit: the table of ClamAV's outcomes × the check, infected first, a failure of another kind stays: 0.5 s. Integration: a file past a
  lowered limit in a strict repository is offered, one without the check is not: 2 s. **Screen:** the verdict's line in the existing screens, shown
  before it lands.

</details>

<details>
<summary><b>MU-13 · Withdrawal and cleanup</b> (2.5 days)</summary>

- **Content:** D.9: the 30 days as a setting, never a step and never a person's approval, by the transaction of MU-6a; Microsoft's withdrawals with
  "Offer it anyway"; the rows no update needs any more.
- **Tests:** unit with a clock: a retired update, a step, a person's approval, an approved update Microsoft withdrew: 0.5 s. Integration: one update
  retired, its shared file kept, an address handed out before is refused, and `FileLocationChanged` leads to the shared file's new one: 1.5 s.
  **Screen:** the setting, the state, shown before it lands. **Docs:** manual, `docs/developer/cleanup.md`.

</details>

<details>
<summary><b>MU-14 · Defender definitions</b> (2.5 days)</summary>

- **Content:** a switch "Microsoft Defender definitions". One package (KB2267602) whose newest three releases are kept, offered and replaced: one
  allowing rule for the package instead of one per release. The sync asks for changes since the last run (Microsoft's list takes an anchor in time [V,
  2026-12-24]), since the whole list is 24,311 identities, 3 MB. Fetched are the newest three releases with their parts, and every earlier row leaves.
- **Volume [I]:** 1,000 to 1,500 documents a day, about 9 KB each: 9 to 13 MB of metadata a day. Three releases are 200 to 300 MB, if the parts not
  read are like the others (A.2).
- **Tests:** unit 0.5 s and one integration case with three made releases: 1 s. **Screen:** the switch and one card, shown before it lands.
- Rests on T7. Until it lands the manual names Microsoft's offline installer of the definitions, kept in a Files repository, as the way (not tried).

</details>

<details>
<summary><b>MU-15 · Microsoft's signature shown on a cabinet</b> (2.5 days, optional)</summary>

- **Content:** a scheme beside [nugetcms](../../../internal/signatures/scheme/nugetcms/cms.go) that reads the signature of a signed `.cab`, its chain
  to Microsoft's roots and its timestamp, and shows it on the file. It decides nothing. The other kinds of file have none it could read (D.8).
- **Tests:** unit with one small signed cabinet of Microsoft's (if the terms of MU-2 allow it), and damaged ones: 0.5 s. **Spec:** `signatures.md`.
- Worth it only if someone asks for a second witness. It can be dropped without a gap in the design.

</details>

### What each package must not assume

- That a server asks in the order P0 saw, or only the five operations it saw. Two servers for one hour is not every server.
- That what held for 2019 and 2025 holds for 2016, 2022 and 23H2.
- That an article is one update, that an update has one file, that a file has one update.
- That a queue row's end says what is stored.
- That Microsoft's service answers the same from request to request: the list's time stamps of four calls within a minute differed by more than eight
  hours [V, 2026-12-24].
- That a title or a file's ending has a meaning. Builds, products, steps and express files come from the rules, the categories and the attributes.
- That P0's sample is the reference: it lacked operations, dropped superseded updates, never named a changed update and stored text in the wrong
  encoding on Linux [P0].

## G. The plain path

**Create** (an administrator of the project), "New Microsoft Update repository", three fields:

1. **Name.**
2. **Windows Server versions**, one click each: 2016, 2019, 2022, 23H2, 2025. Microsoft's catalogue calls 2022 "21H2" and 2025 "24H2"; the screen says
   the names people use. A version no real server has tried yet says so (section E). Everything else (SQL Server, .NET on its own, Exchange) is behind
   "More products" on the settings page, once the first sync has read Microsoft's list; the form says that.
3. **Approve automatically:** "Security updates, critical updates and update rollups, **3** days after their release", on, the number editable.

Below them one sentence, no field: "Windows servers send no credentials, so this repository is public: whoever reaches Quader without signing in can
read it." If the project or the installation does not allow that, the form says before saving what is missing and who can change it. A repository that
is set to another level later says on its page: "Servers cannot read this repository: it is internal."

Beside it the connection test, before saving. After saving, the sync runs and the page shows it.

**Set up the servers**, the setup page, three steps: import the CA's certificate (or "your servers trust it already"); set the group policy, with the
values ready to copy, or run the script; check on one server. The policies: *Specify intranet Microsoft update service location* (both boxes), *Do not
connect to any Windows Update Internet locations*, Delivery Optimization's download mode 99, *Configure Automatic Updates* as the administrator wants.
The CA comes first: without it a server gets no byte. The 2025 server of P0 tried ten times in about a minute (the first eight 3 to 6 s apart), and
once the CA was there it went on at 22 to 30 KB/s only [P0].

**Once per installation**, the operator: an endpoint that the servers reach, its limits, its certificate (D.7; the example is MU-11's).

**From then on** nothing. New updates appear, are fetched and offered. Who wants to decide opens the tab **Updates**.

**Details on demand:** more products, the classifications, the days a superseded update is kept (from MU-13), the last runs of the sync with what
failed, the exact metadata IDs of an update with a copy action.

**Two rings:** create the repository twice, "windows-test" with 0 and "windows" with 7 days; the manual shows it.

**When something fails**, on the repository's page, in a sentence each, with the stages behind it:

| Case | The sentence |
|---|---|
| The sync cannot connect | "No new updates since 21 December: Microsoft's update service could not be reached. Updates already offered stay available." |
| The certificate is another | "Quader did not accept the certificate of Microsoft's update service: it does not lead to the root Quader knows. A proxy that opens encrypted connections has the same effect." |
| A download failed | "KB5143580 is not offered yet: the download of one of 16 files broke off at 1.9 of 4.7 GiB. The next attempt continues there." |
| Every attempt is spent | "KB5143580 is not offered yet: five attempts did not finish it. Quader tries again at 14:00." with "Try again" |
| No space | "KB5143580 is not offered: Quader's storage is almost full, so nothing new is downloaded." |

## H. Security

**The chain of trust:**

| From → to | What protects it | What Quader checks |
|---|---|---|
| Microsoft's sync service → Quader | TLS to one pinned root | The chain; bounds and form of every document |
| Microsoft's download hosts → Quader | Nothing on the way (plain HTTP). Who listens sees which updates Quader fetches | SHA-256 and SHA-1 from the document above, before a file counts as stored |
| Quader's store → Quader | As for every format | Scrub, digests |
| Quader → server | TLS with a certificate the server trusts | Which repository, what is approved, the malware gate |
| In the server | Microsoft's signature on the installed file [V] | — |

- **What the servers must trust:** the CA of Quader's certificate. Whoever controls Quader or that CA can withhold updates or offer older ones; a
  program Microsoft did not sign is refused by the server [V]. That limit is Microsoft's, not Quader's.
- **Privileges:** none new. No account at Microsoft, no secret, no pod, no port of its own.
- **Network out:** `sws.update.microsoft.com:443`, `download.windowsupdate.com:80`, `dl.delivery.mp.microsoft.com:80`, or the outbound proxy. Two of
  them are cleartext; an installation that forbids port 80 cannot use the format, and the connection test says so.
- **Network in:** the servers need Quader's address on 443 and nothing else. The endpoint should be reachable from their network only.
- **Untrusted input:** Microsoft's cabinets and XML (large), the clients' SOAP (anonymous). Both readers are bounded, streamed and fuzzed (MU-2, MU-3,
  MU-7a).
- **Nothing about the servers is stored by the format:** the requests carry a client ID; it is not kept, not logged and no label. The access log has a
  request's address, as for every request.

**Pages:** a new `docs/security/microsoft-update.md` with the chain above; sections in [egress.md](../../security/egress.md) (cleartext, pinned root),
[remote-repositories.md](../../security/remote-repositories.md), [transport-encryption.md](../../security/transport-encryption.md) (the two exceptions
to INV-20), [permissions.md](../../security/permissions.md) (who approves), [remote-curation.md](../../security/remote-curation.md) (rules a task
writes), [malware-scanning.md](../../security/malware-scanning.md) (publisher check) and
[endpoints-and-exposure.md](../../security/endpoints-and-exposure.md) (anonymous endpoint, its limits).

**Gaps that stay**, each written on its page with an identifier by the package named:

- The repository is public, so it can be read on every endpoint that admits anonymous requests, not on the servers' alone (MU-7a). Closing it is the
  core package of D.7.
- Whoever reaches it reads which updates are approved, and so which holes the servers may still have (MU-7a).
- A server's identity is not checked; two rings are kept apart by the network and the address, not by a credential (MU-7a).
- The servers' network has no download limits but its rate and the replica's own bound (MU-11).
- The publisher check trusts Microsoft's service and its root. A wrong file that Microsoft publishes passes (MU-12).
- What is inside a compressed Windows image or a binary patch is read by nobody but the server (MU-12).
- Quader cannot say whether a server installed what it was offered (MU-7a, reports discarded).

## I. Tests

**No Windows in CI.** The kind cluster cannot run it, and a Windows runner would cost a leg of its own. What only Windows shows is a measurement on
the owner's own hardware, written down (P0, P0b), repeated only when the protocol server changes in kind or a new Windows Server appears.

| Behaviour | Tier | Against |
|---|---|---|
| Cabinet, documents, steps, the rule's days, the stages and changes of `SyncUpdates`, faults, offer states, verdict table | unit | recorded and made pieces of kilobytes |
| What every format promises | the contract's kit | its own fixture |
| Sync to offer to download; two replicas; rights; strict gate; a second scan; retire | integration, one area `msupdateremote` | a stub of Microsoft's two services and one content host in process; a Go client of the protocol |
| The screens | component tests and renders | stories with realistic data |
| A real server | measurement, by hand | P0b |

| Tier | All packages [I] | Mean of a format ([test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)) | What a push gains |
|---|---:|---:|---|
| Unit, package seconds | about 17 | 88 | about 4 s of the unit job's wall time |
| Kit | 0.3 | 0.5 | under 1 s |
| Component tests of the web, seconds | about 5 | not counted there | about 5 s of one job |
| Integration, package seconds | about 24 in one area, 2 in existing ones | 200 | about 26 s over two shards |
| e2e leg | none | 18 min | 0 |
| Nightly set | none | 18 min | 0 |
| Renders | 60 in ten pairs of screen and kind of user, 10 runner minutes | 76, 13 | 0 where the screens did not change; the format's budget on every push is its ten pairs, of 12 allowed |
| Data in `testdata` | under 1 MB | — | — |

- **No size is moved.** Files are 4 KB; the 12 GB, the 4 GiB bound and the 10,000 files are declared numbers in unit cases, or a lowered limit.
- **With 25 formats:** the same constants, nothing in another format's leg, no leg of its own. The price is the honest gap above: a Windows update
  that breaks the protocol is found by a user or by the next measurement, not by CI.

## J. Decisions for the owner

In the order they block a package. **All three were answered on 2026-12-25;** the options stay as they were put to him. What was decided without him,
and is told to him, is at the end of D.10.

**1 · Whether and when the second proof P0b runs on his hardware** (blocks MU-7a, MU-11 and MU-14; what it needs is in section E)

| Option | For | Against |
|---|---|---|
| **a) Two nights: before MU-7a and after the first usable version** | The address form and HTTPS decide code; they are known before it is written. The second shows Quader itself | Two sessions on his hardware |
| b) One night, after the first usable version | One session | If a path in the address fails, about 2 days of MU-7a are done again; if HTTPS fails, the design of D.7 is |
| c) None | Nothing to provide | The first real server is a user's, and the manual keeps the sentence that says so |

**Recommended: a)**, because T1 and T2 cost an evening and settle the two assumptions the client's address rests on.

**His answer: a).** "Option A, du kannst während der Entwicklung jederzeit mit Windows VMs arbeiten. Ich denke das ist für die Entwicklung wichtig". The
word for test machines holds while W-42 is built, not before.

**2 · How updates are approved** (blocks MU-6b)

| Option | For | Against |
|---|---|---|
| a) By hand only | Nothing reaches a server unseen; storage only for what was chosen | Someone must look every month, or the servers stay unpatched. That is the usual failure |
| **b) A rule per repository, on, with 3 days; by hand at any time; a ring is a repository** | Works after the setup without anyone. The days let a bad update surface before it arrives. Rings need no new idea | Unasked, about 12 GB once for 2025, then about 4 GB a month for 2019 and 2025 with .NET, about 3 GB more in a month with a second update [P0, counted for 2026]; a second ring is downloaded once more |
| c) A rule per group of servers inside one repository | One address for all servers | A second level on every screen, 4 to 5 days more, rests on a group name the server claims itself, not tested |

**Recommended: b).** It is the simple path of his product rule; a) is one click away in the same form, and c) can follow. With a) MU-6b still builds
the steps, about 1 day less.

**His answer: b), with two additions.** "Option B, aber mit einstellbarem Zeitfenster. Ich finde es aber wichtig, dass ich das Zeitfenster ausschalten
kann. Und wir brauchen einen Weg alte Updates die niemand mehr braucht auch wieder zu löschen. Also ein Clean-Up". So the wait gets a switch (D.4) and
superseded updates a cleanup with a preview and their size (D.9); no task withdraws a person's approval by itself.

**3 · Whether Microsoft's checksum counts as "checked"** where ClamAV cannot read a file (blocks MU-12)

| Option | For | Against |
|---|---|---|
| a) No: such files stay "could not be checked" | The word keeps its meaning: a scanner read it | Repositories that allow checked artifacts only never offer a cumulative update, unless an auditor releases every file |
| **b) Yes, named as such** | Strict repositories work. The checksum says the file is Microsoft's, which for deltas and images says more than a scan | "Checked" then has a third meaning beside ClamAV and the model check |
| c) Raise ClamAV's limits for everybody | No new idea | Up to 14:30 minutes a file, still nothing from 2 GiB on |

**Recommended: b)**, with the sentence of D.8 on every such file.

**His answer: "B".** Microsoft's checksum counts as "checked", named as such, with that sentence.

The screens of MU-5b and MU-8 to MU-15 go to him as renders before they land, as every screen does.

## K. Risks

| Risk | Package | What makes it real | Known |
|---|---|---|---|
| The client refuses an address with a path | MU-7a | The policy takes it, the agent cuts it | Not shown. A third party uses one on old versions [3P]. T1 |
| The services over HTTPS fail | MU-7a | A private CA the service does not consult, or TLS 1.3 | Microsoft documents it; content worked [P0]. T2 |
| Windows does not scan, download or install by itself | MU-11 | P0's script did all three | Not shown. T3 |
| 2016, 2022, 23H2 or another language behaves differently | MU-3, MU-6b, MU-7a | A third form of "needs build", larger documents, another client | Not tried. MU-3 reads their metadata, P0b-2 a real 2016 and 2022 if there are any; until then the form says so |
| Microsoft closes or changes the sync service, also as WSUS ends | MU-3 | WSUS leaves Windows Server 2028 | Runs today [V, 2026-12-24]. Supported WSUS versions need it for years [I]. No agreement covers Quader |
| Microsoft changes the root | MU-1 | A new chain | The root runs to 2036; the sync then stops, what is stored stays offered |
| A new form of "needs build" | MU-6b | A new Windows Server | Two forms are known. The third is shown as unknown, and a server may miss a step until it is read |
| A server is offered an answer it does not take | MU-7a | Cuts at 4 MB; P0 sent up to 21.7 MB uncut | The protocol allows the cut [V]. P0b-2 |
| Many servers ask at once | MU-7b, MU-11 | A restart window: 100 servers of 2025 | Per server about 2 MB of answers, 1.3 GB and 3,000 requests [P0], so 200 MB, 130 GB and 300,000 for a hundred. A 2019 server takes about 24 MB of answers and 0.9 GB. MU-7b measures the scan, nobody has measured the downloads |
| A limit slows or refuses a server's ranges | MU-11 | The operator leaves the default limits | Certain with the default class of an endpoint (A.3). The example sets another; the client's answer to `429` is T9 |
| Storage grows past the plan | MU-6b, MU-13 | Several versions, two rings, steps | 12.4 GB for one update, 9.5 GB of it shared with the next [P0]; the cost is shown, the capacity guard refuses |
| LZX is harder than 2.5 days | MU-2 | Rare block types, no reference in Go | Microsoft documents LZX (MS-PATCH); 1,260 blocks of one real file as the test |
| The transform into client fragments has a detail the sample hides | MU-3, MU-7a | A server evaluates a rule wrongly and is offered nothing | The sample's rules worked on both versions [P0]; they are in MU-3 and held against P0's fragments |
| A download address changes or ages | MU-6a | A file fetched weeks after its document | Not known. The document is read again when a host refuses |
| Microsoft's terms do not allow its metadata as test data | MU-2, MU-3 | A public repository | Not read. Made documents take its place |
| Anonymous requests flood the endpoint | MU-7a | It is reachable from more than the servers' network | Bounds and the rate class; the setup says it |

## L. Out of scope

| What | Why |
|---|---|
| Drivers | Not tested, and a server in a data centre gets them from its maker. Best match over hardware IDs alone was 2 to 3 weeks in the old estimate |
| Reports: which server has what | Accepted and discarded. A list of servers and their holes is sensitive and a product of its own; additive if asked for |
| Target groups inside a repository | A ring is a repository (D.4, question 2) |
| Deadlines, forced restarts, updates that need a licence accepted | The group policy covers the first two; the third is approved by hand only, and never by the rule |
| Certificate trust lists (`RootDirURL`) | The updates did not need them [P0]. Files repositories can hold them |
| Members of a domain | The group policy sets the same values there; not tested, and nothing in the design looks at it |
| Downloads by BITS instead of Delivery Optimization | Both clients used the latter [P0]. The content route answers any range request; not tested |
| Windows 10 and 11 clients, servers on arm64 | Nothing excludes them, "More products" lists them; not tested, so not promised |
| Windows Server 2012 R2 and older | They update their agent over a protocol of its own |
| Another WSUS as the upstream, or Quader as a WSUS's upstream | Design 1 |
| A repository opened to anonymous requests on one endpoint only | A change of the core's decision point, 4 to 5 days (D.7); additive |
| Bastions | The format declares itself not served there. A Bastion in the isolated network is a natural next step; its engine was not read for this plan |
| Windows Server 2028 | WSUS leaves it; whether its agent still speaks MS-WUSP is not known. Read again when it is released |
