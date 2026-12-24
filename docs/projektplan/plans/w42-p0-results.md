# W-42 P0: the record of the proof

> **State (2026-12-24):** the record of the proof P0 of [w42-plan.md](w42-plan.md): Microsoft updates for isolated Windows Servers, tried
> with real servers in the night of 2026-12-23 to 2026-12-24 on the owner's own hardware. The owner decided on 2026-12-24: "Ergebnis in den
> Plan, W-42 bleibt geparkt, danach setzen wir es um." W-42 stays parked until the fixes of the security review are through
> ([security-fixes-plan.md](security-fixes-plan.md)), and is then built by the plan.

Nothing of Quader took part: the server was Microsoft's own sample, patched for the test. Everything here was measured in that night
unless it carries a mark: **[I]** is an inference, **[code]** and **[spec]** were read in this repository. One run per case, unless the
text names more. Times are Central European Time. MB and GB are decimal, MiB and GiB binary.

[Design 2 of the plan](w42-plan.md#b-the-designs-and-why-2): Quader itself is the update server of the isolated machines, without WSUS, Microsoft's own update server for a
company's network. The clients ask such a server over SOAP (XML over HTTP) which updates there are, and fetch the files from its address
`/Content`.

D.1 to D.4 on this page are the four points of the proof, as the plan numbered them before the proof ran. Today's plan sums up their answers in
[its section C](w42-plan.md#c-the-proofs-result-in-short) and uses D.1 to D.10 for the parts of its design.

## Result

| Point of the proof | Server 2019 | Server 2025 |
|---|---|---|
| D.1 · Scan, download, install from an internal server, without internet | **Yes**: build 17763.3650 to 17763.9625 in three steps | **Yes**: build 26100.32230 to 26100.34034 |
| D.2 · Update files over HTTPS | **Yes**, with the test's private certificate authority (CA) in the machine's trust store; the update was installed | **Yes**, with the CA in the machine's trust store; downloaded, not installed |
| D.3 · Drivers | Not tested | Not tested |
| D.4 · ClamAV on update files | A cumulative update takes minutes, and an "OK" says little; with the limits of Quader's `clamd.conf` the scan ends at a limit (in Quader `unscannable`, `limits_exceeded`); run with `clamscan`, not `clamd` | the same |

On this evidence design 2 needs no exception from TLS for `/Content` [I]. The protocol's SOAP services were asked over plain HTTP only.

What weighs on the design (the plan's [four conditions](w42-plan.md#c-the-proofs-result-in-short)):

- **An update can need a step before it.** The 2019 update of December asks for build 17763.7558 or later. A server that approves only
  the newest update leaves an older machine without any ([the steps](#steps-and-superseded-updates)).
- **An approval has to win over supersedence.** Microsoft's sample drops every superseded update, an approved one too, so the step did
  not reach the client until the sample was changed ([the same section](#steps-and-superseded-updates)).
- **A late first byte costs minutes.** When the first seconds of a download bring no byte, Server 2025 limits itself to 22 to 34 KB/s for the
  next minutes, and it gives up a silent request after 8 to 10 s ([A late first byte](#a-late-first-byte)). A cache that lets a range wait for the
  whole file would cause both [I].
- **The malware scan does not fit these files.** ClamAV reads no file of 2 GiB or more and most of an update is deltas
  ([D.4](#d4-the-malware-scan-of-update-files)).

## Setup

Three throwaway virtual machines and one network of their own:

```mermaid
flowchart LR
  ms["Microsoft's update service"] -- "metadata and files" --> srv
  subgraph iso["Isolated network, no route out"]
    srv["Server VM<br>DNS, DHCP, update server, TLS front"]
    c19["2019 client"] -- "SOAP and files" --> srv
    c25["2025 client"] -- "SOAP and files" --> srv
  end
```

| Machine | System | Notes |
|---|---|---|
| Server VM | Ubuntu 24.04, 4 cores, 6 GB | .NET SDK 8.0.134, nginx 1.24.0, ClamAV 1.5.5 (all of Ubuntu), dnsmasq 2.91; a second network card to the internet |
| 2019 client | Windows Server 2019 Standard Evaluation with desktop, image `17763.3650.221105-1748`, 4 cores, 6 GB | |
| 2025 client | Windows Server 2025 Standard Evaluation with desktop, image `26100.32230.260111-0550`, 4 cores, 6 GB | |

- **The work was split.** The server role built and ran the server VM, the test role ran the two clients, and a second reader checked the
  results afterwards.
- **The images** are the English evaluation images of Microsoft's Evaluation Center, used under Microsoft's evaluation terms, which the
  owner accepted on 2026-12-23. No product key was used and nothing was activated.
- **No way out.** The clients' only network was the isolated one. The server VM did not forward: what a client sent to any other address was
  counted, logged and dropped.
- **DNS.** The server VM answered `updates.w42.test`, later also `content.w42.test`; every other name was NXDOMAIN and on record. For eleven
  minutes (01:20:46 to 01:31:49) every outside name got a dummy address instead, to see which ports the clients would use.
- **A clean start.** Both clients had a snapshot from before the first policy. The 2025 client was set back to it four times, the 2019 client never.

## D.1 Scan, download, install

### What was set

The policies of [section A.1 of the plan](w42-plan.md#a1-isolated-windows-servers), by registry ([client-policy.ps1](w42-p0/client-policy.ps1)):

| Policy | Value |
|---|---|
| `WUServer`, `WUStatusServer` | `http://updates.w42.test:8530` |
| `UseWUServer` | 1 |
| `DoNotConnectToWindowsUpdateInternetLocations` | 1 |
| `DODownloadMode` (Delivery Optimization) | 99 |
| `AUOptions` | 3, already there after the installation |
| `RootDirURL` (certificate trust lists) | not set |

**A script started every scan, download and installation** through the Windows Update Agent's API
([client-update.ps1](w42-p0/client-update.ps1)), and it named the managed server itself (`ServerSelection` 1). So the logs do not show
that the policies alone send a client to this server, nor what Windows' own schedule does.

### What was installed

| | Server 2019 | Server 2025 |
|---|---|---|
| Build before | 17763.3650 | 26100.32230 |
| First scan | 2 updates offered after 3.4 s | 2 updates offered after 3.5 s |
| Step 1 | KB5005112 (servicing stack, 2021-08) and KB5012170 (2022-08): download 16 s, installation 3 s, no restart | KB5137282 (.NET, 2026-12): download 26 s, installation 122 s, restart |
| Step 2 | KB5120238 (cumulative, 2026-08): download 28 s, installation 709 s, restart | **KB5143580** (cumulative, 2026-12): download 374 s, installation 1,014 s, restart |
| Build after step 2 | 17763.9121 | **26100.34034** |
| Step 3 | **KB5143582** (cumulative, 2026-12), downloaded [over HTTPS](#d2-content-over-https): installation 834 s, restart | |
| Build after step 3 | **17763.9625** | |
| Last scan | 0 updates | 0 updates |

- "0 updates" means that none of the approved updates was left, not that the server was fully patched.
- The times are the script's own. Of the 374 s of KB5143580, requests for files ran from 00:21:05 to 00:25:24.
- The restarts were made by the test, after the Windows Update Agent had asked for one.

### The operations the clients called

The same on both clients, all over plain HTTP; the whole list is [soap-operations.txt](w42-p0/soap-operations.txt).

| When | Operations, in order |
|---|---|
| First scan | `GetConfig`, `GetConfig2`, `GetCookie`, 10 × `SyncUpdates`, 2 × `GetExtendedUpdateInfo` |
| Every later scan | 2 or 3 × `SyncUpdates`; `GetExtendedUpdateInfo` only for an update new to the client |
| Never | `GetAuthorizationCookie`, `RegisterComputer`, `RefreshCache`, `GetFileLocations`, `ReportEventBatch`; no other address of the server either |

- The server's configuration says that no registration is needed (`IsRegistrationRequired` false).
- The 2019 client was watched for 76 minutes, the 2025 client for 48 at most between two resets. A later report is not ruled out.
- The last `SyncUpdates` of a scan is the driver question: it skips software and lists the machine's devices (58 on 2019, 62 on 2025).
- The clients name themselves `Client-Protocol/2.0` (2019) and `Client-Protocol/2.90` (2025).
- **The largest answers** of `SyncUpdates` had 21.1 and 21.7 MB, each because of one update with about 20 million characters. The 2019 client
  took both; the two scans took 5.3 s and 12.8 s.
- **Signatures of the metadata.** Both clients logged "0 bad out of 0 metadata signatures checked". With the services on plain HTTP nothing
  protected the metadata on its way, so Quader has to serve these services over TLS as well, and whether the clients accept that
  [was not tested](#not-tested) [I].

### How the files were fetched

Delivery Optimization, the newer of Windows' two download services, fetched every file; BITS (Background Intelligent Transfer Service), the
older one, fetched none. Every request was a `GET` with exactly one range; neither client sent a `HEAD`.

Kinds of files: a `.cab` is a cabinet, Microsoft's archive. A `.msu` is the package of one update and holds cabinets or a WIM, a Windows image
archive. A `.psf` holds the pieces of an update, of which a client fetches only those it needs; Microsoft calls that express. A checkpoint is an older
cumulative update that a newer one builds on. A bundle is an update that only groups others.

| Client | File | Size in bytes | Fetched, in bytes | Requests | Order of the ranges |
|---|---|---|---|---|---|
| 2019 | KB5005112, express `.psf` | 123,503,231 | 56,623,104 | 55 | ascending |
| 2019 | KB5005112, express `.cab` | 263,901 | whole | 2 | |
| 2019 | KB5012170 `.cab` | 78,165 | whole | 2 | |
| 2019 | KB5120238 `.cab` | 885,089,021 | whole | 846 | mixed |
| 2019 | KB5143582 `.cab` (HTTPS) | 893,277,079 | whole | 853 | mixed |
| 2025 | KB5137282 `.cab` | 96,987,551 | whole | 93 | mixed |
| 2025 | KB5143580 `.msu` | 2,079,552,296 | 1,053,353,965 | 2,687 | mostly ascending |
| 2025 | KB5134644 `.cab`, part of KB5143580 | 235,026,063 | whole | 225 | mixed |

- **A file fetched whole** comes in ranges of 1 MiB in mixed order: about half of the steps go forward, half back.
- **The `.msu` of 2025, fetched in part,** comes in small ranges. Of its 2,687 ranges only 783 had 1 MiB, half had less than 71 KB, the smallest
  108 bytes; 2,446 of the 2,686 steps went forward. A second run, over HTTPS, fetched the same number of ranges and bytes.
- **The `.psf` of 2019, also fetched in part,** came in 54 ranges of 1 MiB, all in ascending order.
- **2019 opens each file with a range of two bytes** (`bytes=0-1`) and asks for the rest afterwards. 2025 does not.
- A server has to take thousands of small ranges for one file, in any order.

### How much of what is referenced was fetched

- **2025:** 1.30 GB of the 12.40 GB that KB5143580 references: half of the `.msu`, the `.cab` of 235 MB, and two small files whole. The other 12 of its
  16 files were never asked for, the two above 2 GiB among them.
- **2019:** its cumulative updates whole, one `.cab` each. For KB5005112 it took 57 MB of the express `.psf` instead of the `.cab` of 14 MB.

### Steps and superseded updates

1. **Steps.** KB5143582 was not offered to the 2019 image, although it was approved. The metadata has a prerequisite `RS5_2025-07B+`, which asks for
   a build revision of 7558 or later; the image has 3650. KB5120238 had to go first.
2. **Superseded updates.** KB5120238 is superseded, and the sample offers no superseded update, not even an approved one: the scan at 00:21 found
   nothing. After [a small change](w42-p0/sample-superseded.patch) the same scan at 00:28 found it.

**What follows [I]:** an approval has to win over supersedence, and Quader has to notice when an approved update needs a step that is not approved.

### What the clients asked for outside

Names asked with the policies set and answered NXDOMAIN, 00:15:00 to 01:20:46. The purpose is read from the name [I]. The numbers
are DNS queries, in the order of the names; an empty cell means none.

| Name | Purpose [I] | 2019, queries | 2025, queries |
|---|---|---|---|
| `ctldl.windowsupdate.com` | certificate trust lists | 15 | 27 |
| `www.msftconnecttest.com` | is there internet | 2 | 45 |
| `dns.msftncsi.com` | is there internet | 2 | 36 |
| `www.msftncsi.com` | is there internet | | 43 |
| `ipv6.msftconnecttest.com`, `ipv6.msftncsi.com` | is there internet, by IPv6 | | 9, 2 |
| `v10.`, `v20.`, `mobile.`, `watson.events.data.microsoft.com` | telemetry | `v10.` 13 | `v20.` 3, `mobile.` 20, `watson.` 4 |
| `settings-win.data.microsoft.com` | telemetry's settings | 4 | 10 |
| `activation-v2.sls.microsoft.com` | activation | 1 | 9 |
| `time.windows.com` | time | 4 | 6 |
| `wdcp.microsoft.com`, `wdcpalt.microsoft.com` | Defender's cloud | | 8, 8 |
| `msedge.api.cdp.microsoft.com`, `config.edge.skype.com`, `ecs.office.com` | Edge | | 8, 8, 8 |
| `wpad`, in the test's own domain | search for a proxy | 12 | 54 |
| `_ldap._tcp.dc._msdcs`, in the test's own domain | search for a domain controller | | 21 |
| random names, in the test's own domain | does DNS answer everything | 2 | 5 |

- **No name of the update service was asked for** once the policies were set. Before, the 2019 client had asked for `sls.update.microsoft.com` four times.
  With the policies both clients' logs show that lookup refused by the client itself (`8024500C`).
- **The updates needed none of these names.** Nothing outside ever answered. Every scan, download and installation of the table ran with NXDOMAIN,
  except the restart that finished KB5143582 and the last scan of 2019, which fell into the minutes with the dummy address.
- **The ports** tried in those minutes: TCP 80 (87 packets), TCP 443 (62) and UDP 123 (17), all dropped. In the other phases nothing was
  dropped, because a client without an address sends nothing.

### Not tested there

Windows' own schedule, a client that is a member of a domain, target groups, more than one client of a kind, Defender's definitions, BITS.

## D.2 Content over HTTPS

**What was done.** nginx on the server VM served `https://content.w42.test` in front of the same files, with TLS 1.2 and 1.3 allowed and a
certificate of a private CA made for the test. The certificate named no revocation list. The server names the addresses of the files, so one setting of
the patched sample (`W42_CONTENT_ROOT`) moved them to HTTPS. The SOAP services stayed on HTTP. Each client was first tried without the CA.

| | Server 2019 | Server 2025 |
|---|---|---|
| Without the CA | no byte; error `80072f8f`, "SSL error flags = 8" | no byte; the same error |
| What it did then | 13 connections in 18 s, then none for over two minutes | 10 tries in about a minute: the first eight 3 to 6 s apart, the last two after 13 to 27 s each (two runs) |
| CA added while it waited | went on by itself: KB5143582, 893 MB in 17 s | went on by itself, but [slowly](#a-late-first-byte) (two runs) |
| CA there before the first download | not tried | KB5137282 in 37 s; KB5143580 (1.30 GB) in 457 s |
| Protocol | TLS 1.2, `ECDHE-RSA-AES256-GCM-SHA384` | the same |
| Installed from HTTPS | yes, KB5143582, without fetching it again | no; the client reported both downloads as successful |

- Both used TLS 1.2 although the server offered 1.3. The ranges were like those over HTTP.
- The transfer itself was fast: the 97 MB of KB5137282 came in under 2 s of the 37 s.

**What follows [I]:** plain HTTP for `/Content` is a habit of WSUS, not a need of these two clients. The CA has to be on the client before its first
download.

**Not tested there:** the SOAP services over HTTPS, a certificate whose revocation list cannot be reached, a server that offers TLS 1.3 alone,
BITS, and an installation on 2025 of what came over HTTPS.

## A late first byte

Measured on the 2025 client, each time from the clean snapshot, with KB5137282: a small file of 10,900 bytes, then one of 96,987,551 bytes.

| Start of the download | Rate afterwards | Whole update |
|---|---|---|
| Bytes at once (one run over HTTP, one over HTTPS) | 97 MB in under 2 s | 26 s and 37 s, most of it not transfer |
| TLS refused at first, then the CA trusted (two runs): last refusal 66 s and 53 s after the start, first bytes after 97 s and 108 s | 64 KiB about every 2 s and every 3 s (30 and 22 KB/s) | not waited for: watched for about three minutes and one minute |
| HTTP, the first bytes of each file 20 s late, then full speed (one run) | 64 KiB about every 2 s for six and a half minutes: 13.4 MB, about 34 KB/s; then the other 84 MB in 3 s | **466 s** |

**What the client's log says**

- Delivery Optimization starts "Unlimited". After 6 to 11 s it notes "Unlimited to Limited, next unlimited phase in 447930 ms". In the three slow
  runs the announced pause was 301, 448 and 459 s. In the one that was watched to its end the client kept to it.
- **A silent request is cut off.** In the run with 20 s, three requests without an answer ended after 8 to 10 s with `80072ee2`, a timeout. The client asked again
  3 s later each time.
- **The switch alone does no harm.** The fast run of KB5143580 over HTTPS also went to "Limited", after it had measured 61 MB/s, and was not slowed down.
- In the second TLS run the Delivery Optimization service was restarted a minute after the large file had begun. The download did not go on by itself. When the script asked again
  four and a half minutes later, the 97 MB came at full speed.

**What is inference [I]**

- In the limited phase the client seems to hold itself to the highest rate it has measured, which is next to nothing when nothing had come. That fits both the slow runs
  and the fast one; the log does not say it.
- Quader answers a range on a miss after the whole file is stored ([internal/proxy/artifact.go](../../../internal/proxy/artifact.go) [code]). The first
  2025 server that asks for a file nobody has fetched would fall into this state, and its waiting requests would be cut off and repeated. So either the
  content is there before the update is offered, or a range on a miss is passed through at once. This is condition 3 of
  [the plan](w42-plan.md#c-the-proofs-result-in-short), which takes the first way ([its section D.5](w42-plan.md#d5-no-late-first-byte)).
- A limit set by policy for Delivery Optimization might avoid the state. Not tried.

**What it does not show**

- The slow server was a stand-in, a small Python file server ([slow-first-byte.py](w42-p0/slow-first-byte.py)), not Quader.
- The 2019 client was not tried with a late first byte. After its refused TLS phase it was not slowed down (one run).
- Whether a download fails in the end when the first byte is minutes late.

## D.3 Drivers

Not tested. A virtual machine has no device Microsoft Update offers a driver for. Both clients asked the driver question in every scan (above); the server had no drivers
to offer.

## D.4 The malware scan of update files

**What was done.** `clamscan` of ClamAV 1.5.5 on the server VM, one thread, one file per run ([clamav-scan.sh](w42-p0/clamav-scan.sh)). It loaded 3,628,217 signatures; the
server role noted database 28220 of 2026-12-23. Every run loads them first, which takes about 10 s and 1.0 GB of memory. **`clamd`, which
Quader uses, was not run.**

By the logged times two scans ran side by side from 23:52:00 to 23:54:10: the end of the 14:30 minutes of KB5143582 beside the short runs of its `.cab` and of KB5043080, and beside
the first 88 s of the 2:44 minutes of KB5043080. Those two long times may be somewhat too high [I]. The logs show no second scan beside any other run of the tables.

### With ClamAV's default limits and with the highest

| File | Size | Default limits | Highest limits | Peak memory, highest |
|---|---|---|---|---|
| KB5143582 `.msu`, 2019 cumulative | 911 MB | "OK" after 12 s, **0 bytes scanned** | OK, 14:30 min, 4.80 GiB scanned | 1.24 GB |
| KB5143580 `.msu`, 2025 cumulative | 2,080 MB | "OK" after 10 s, 0 bytes scanned | OK, 4:41 min, 4.24 GiB scanned | 1.47 GB |
| KB5043080 `.msu`, 2025 checkpoint | 534 MB | "OK" after 11 s, 0 bytes scanned | OK, 2:44 min, 1.22 GiB scanned | 1.22 GB |
| KB5134644 `.psf`, 2025 | 521 MB | "OK" after 10 s, 0 bytes scanned | OK, 1:17 min, 1.48 GiB scanned | 1.16 GB |
| KB5005112 `.psf`, 2019 | 124 MB | "OK" after 11 s, 0 bytes scanned | OK, 25 s, 251 MiB scanned | 1.08 GB |
| KB5005112 `.msu`, 2019 | 14 MB | OK, 57 s, 65 MiB scanned | OK, 53 s, 65 MiB scanned | 1.07 GB |
| `Edition_Common.wim`, part of KB5143580 | 2,462 MB | "OK" after 10 s, 0 bytes scanned | **not scanned**: `Limits.Exceeded.MaxFileSize` after 9 s | 1.05 GB |

"Highest" is 4,000 MiB a file and a scan, a million files, no time limit, and `--alert-exceeds-max`.

### With Quader's own limits

[deploy/compose/clamd.conf](../../../deploy/compose/clamd.conf) sets 1 GiB a file (`MaxFileSize`), 2 GiB a scan (`MaxScanSize`), 5 minutes (`MaxScanTime`) and
`AlertExceedsMax`; it does not set `MaxFiles`. The same values were given to `clamscan`:

| File | Verdict |
|---|---|
| KB5143582 `.cab`, 893 MB, what a 2019 server downloads | **limit exceeded** after 2:50 min: `Heuristics.Limits.Exceeded.MaxFiles`; ClamAV's default of 10,000 files holds |
| KB5143580 `.msu`, 2,080 MB | **limit exceeded** after 10 s: `Heuristics.Limits.Exceeded.MaxFileSize` |
| KB5043080 `.msu`, 534 MB | OK, 2:38 min |

Quader records such a verdict as `unscannable` ([R-MAL-008](../../spec/malware-scanning.md#r-mal-008--limits)): the file is served where the gate lets unchecked content pass, and
refused with `malware_not_checked` where only checked content may be read [spec].

### What was found

1. **"OK" under the default limits means nothing here.** A file above 100 MB is not read and still called OK. A cabinet of 120 MB with the EICAR test file (a harmless
   file every malware scanner is meant to report) in it passed that way and was found with the highest limits. With `--alert-exceeds-max` the files above 100 MB in the table that were tried with it answer
   `Heuristics.Limits.Exceeded.MaxFileSize` instead.
2. **ClamAV scans no file of 2 GiB or more**, whatever is configured. It says so itself: "scanning files greater than 2147483647 bytes (2 GiB - 1) is not supported".
   KB5143580 has two such files, 2.46 GB and 5.07 GB; the 2025 client asked for neither. Its `.msu` is 68 MB below the line.
3. **What it reads inside**, tried with a marker of our own and a private signature ([clamav-containers.sh](w42-p0/clamav-containers.sh)):

   | Container | Marker found |
   |---|---|
   | Cabinet, and a cabinet in a cabinet (the `.msu` of 2019) | yes |
   | Uncompressed WIM, also with a cabinet in it (the outer shell of the 2025 `.msu`) | yes |
   | WIM compressed with XPRESS, LZX or LZMS | **no** |
   | Plain text in a file made like a `.psf` | yes |
   | Compressed text in a file made like a `.psf` | **no** |

   The 2025 `.msu` holds a WIM compressed with LZMS (277,116 files) and a `.psf` of 1.85 GB.
4. **Most of a cumulative update is deltas.** The largest of the three innermost cabinets of KB5143582 (576 MB) lists 34,245 entries. By the names of
   their directories 16,659 files are forward deltas, 16,635 are reverse deltas and 759 are new files; 191 of the 34,244 files counted are in none of the three groups. The notes of the night name this
   cabinet as the one counted, but the one of 261 MB lists 34,244 entries, so the logs kept do not settle which it was. All eight that were looked at carry the mark `PA30`. ClamAV has no support for that format as far as
   is known, so an "OK" speaks for the raw bytes, not for the programs that result [I].

<details>
<summary>Every other scan of the night</summary>

| File | Default limits | Highest limits |
|---|---|---|
| KB5143582 `.cab`, 893 MB | "OK" after 11 s, 0 bytes scanned | not run: it is a member of the `.msu` |
| `SSU-26100.34029-x64.psf`, 25 MB | OK, 14 s, 50 MiB scanned | OK, 14 s, 50 MiB scanned |
| EICAR in a cabinet | found | found |
| EICAR in a cabinet in a cabinet | found | found |
| EICAR behind 120 MB of noise in a cabinet | **"OK", 0 bytes scanned** | found, 29 s |
| EICAR in a cabinet in a WIM made with LZX | found | found |
| EICAR in an uncompressed WIM | "OK" | "OK" |
| EICAR appended to 120 MB of noise | "OK", 0 bytes scanned | "OK" |

The last two say nothing about the container: ClamAV's signature of the EICAR file did not match behind other bytes, which is why the marker above was used [I].
The cabinet in the LZX WIM was tiny; it was found probably because a member that does not get smaller is stored as it is [I].

</details>

### What follows [I]

- A malware scan of a cumulative update costs minutes and proves little. The hashes in Microsoft's metadata and Microsoft's signature on the cabinet say
  more about the file.
- Raising `MaxFiles` alone would probably not be enough for the 2019 update: the `.msu` around this cabinet took 14:30 minutes and 4.80 GiB, above Quader's 5 minutes and 2 GiB.
- For files of 2 GiB and more Quader needs another rule, because `clamd` cannot read them.

**Not tested there:** `clamd` and Quader's own scanner, a real infected update, the check of Microsoft's signature, and three large `.cab` files the clients did fetch: KB5120238
(885 MB), KB5134644 (235 MB) and KB5137282 (97 MB). The scanned `.psf` of KB5134644 is another file, which no client fetched.

## The sample server

Microsoft publishes a sample of the update protocols, [microsoft/update-server-server-sync](https://github.com/microsoft/update-server-server-sync) (MIT licence). The test used its
last commit, `e63f20d` of 2023-06-12.

### What works unmodified

- It builds on Ubuntu 24.04 with the .NET SDK 8.0.134, with warnings only.
- It syncs from Microsoft without an account or a registration: 4,276 documents of categories. Only Microsoft's root certificate of 2011 had to be trusted on the machine.

| Sync of Server 2019 and "Microsoft Server Operating System-24H2" (the catalogue's name for Server 2025); security updates, critical updates, update rollups | |
|---|---|
| Software revisions | 351, of them 159 bundles; 11 bundles are not superseded |
| Time and memory | 1:45 min, 380 MB at the peak |
| XML with the categories | 4,627 documents, 487 million characters; the largest has 20.6 million |
| Files named by the revisions | 693 names, 375 GB; the same file is named by several revisions, so by name and size they are **459 files, 107 GB** |

### What it lacked as a server

| What | How it was found |
|---|---|
| `HEAD` on a file answers 405: the route reaches only the `GET` action | own request to the patched build before this change was in it; the lines concerned are the sample's |
| Seven client operations are "not implemented": `RegisterComputer`, `RefreshCache`, `GetFileLocations`, `GetExtendedUpdateInfo2`, `GetTimestamps`, `StartCategoryScan`, `SyncPrinterCatalog` | read in the source |
| Reporting is not implemented and has no address | read in the source |
| A driver scan without a computer specification ends in a fault | the same way |
| On Linux 16 of the 4,276 category documents, those that arrive compressed, are stored as UTF-8, while its own server reads all as UTF-16. The open [pull request 20](https://github.com/microsoft/update-server-server-sync/pull/20) fixes the storing | the encodings counted in the store; the reading seen in the source, not run |
| A superseded update is never offered, not even an approved one | a client's scan (above) |

The Windows clients ran into the last one only. They called none of the missing operations and sent no `HEAD`; whether they would accept the unpatched sample was not tested.

### What the patched build changes

[sample-client-server.patch](w42-p0/sample-client-server.patch), then [sample-superseded.patch](w42-p0/sample-superseded.patch):

| Change | Why |
|---|---|
| `net6.0` to `net8.0` in the project files | .NET 6 is out of support |
| Compressed documents are kept as they arrive (UTF-16); three minutes of timeout for the first call to Microsoft | the two fixes of pull request 20 |
| `RegisterComputer`, `RefreshCache` and `GetFileLocations` answer; reports are accepted and thrown away, and the reporting service gets an address | to not fail where a client needs them; no client called them |
| `GetFileLocations` is answered beside the SOAP library | the library, SoapCore 1.1.0.31, cannot read the operation's list of digests |
| A driver scan without a computer specification or without devices answers | the fault above |
| The read lock around `SyncUpdates` and `GetExtendedUpdateInfo` is gone | a fault left it held |
| `HEAD` and `GET` on a file go to one action | the 405 above |
| The approvals apply before an answer is cut to 50 updates, not after | so that an answer is not filled with updates nobody approved [I] |
| Settings: a file of approved updates, the address in front of the files, a log of every request with the SOAP bodies, a switch back to the sample's own behaviour | for the test |
| The tool takes the path of its configuration file and can skip its question before a download | to run without a person |
| Second patch: an update named in the approval file, or bundled in one, stays offered although a newer one supersedes it | the step of 2019 |

A stand-in client, a script of the server role, walked the patched server before Windows did: 15 calls of `SyncUpdates`, 499 updates that others depend on, and 10 offered (5
updates and what they bundle).

### The two updates of the test

| | KB5143582 for Server 2019 | KB5143580 for Server 2025 |
|---|---|---|
| Released | 2026-12-10 | 2026-12-10 |
| Handler in the metadata | `cbs:Cbs` | `OSInstallerMetadata` |
| Files | 1 `.cab`, 893,277,079 bytes | 16 files, 12,404,520,981 bytes |

<details>
<summary>The 16 files of KB5143580, and what the 2025 client fetched</summary>

| File (without the hash in front) | Bytes | Fetched |
|---|---|---|
| `FoD_Common.wim` | 5,071,315,940 | |
| `Edition_Common.wim` | 2,461,590,545 | |
| `Windows11.0-KB5143580-x64.msu` | 2,079,552,296 | 1,053,353,965 bytes |
| `LP_Server.wim` | 1,453,214,929 | |
| `Windows11.0-KB5043080-x64.msu` (checkpoint) | 533,761,740 | |
| `Windows11.0-KB5134644-x64-baseless.psf` | 521,375,339 | |
| `Windows11.0-KB5134644-x64.cab` | 235,026,063 | whole |
| `SSU-26100.34029-x64.psf` | 24,852,625 | |
| `Windows11.0-KB5134644-x64-baseless.cab` | 12,142,627 | |
| `DesktopDeployment.cab` | 7,891,678 | whole |
| `Wsus.AggregatedMetadata.cab` | 1,886,875 | whole |
| `FoD_Server.wim` | 652,004 | |
| `FoDMetadata_Client.cab` | 510,772 | |
| `Microsoft-Windows-FodMetadataServicing-Server-Metadata-Package.cab` | 460,849 | |
| `Microsoft-Windows-FodMetadataServicing-Server-CompDB-Package.cab` | 171,839 | |
| `SSU-26100.34029-x64-express.cab` | 114,860 | |

</details>

## Not tested

**First** marks the questions the build needs answered first [I]. What a second proof is to show stands in
[section E of the plan](w42-plan.md#e-what-still-has-to-be-proven-p0b).

**The clients' own behaviour**

- **First:** Windows' own schedule, with the policies alone and no script that names the server. The test role ran `UsoClient StartScan` as SYSTEM on both clients and saw no request in 4 to 5
  minutes, but no output of it was kept.
- What a client reports, and whether it registers, after more than 76 minutes.
- Defender's definitions, target groups, members of a domain.

**The protocol over TLS**

- **First:** the SOAP services over HTTPS.
- A certificate whose revocation list cannot be reached.
- A server that offers TLS 1.3 alone.

**The content path**

- **First:** a real pull-through that passes a range on at once, and one that waits; the slow server was a stand-in.
- Whether a download fails in the end when the first byte is minutes late.
- A late first byte on Server 2019.
- A policy limit for Delivery Optimization against the slow phase.
- BITS in place of Delivery Optimization.
- The installation on 2025 of an update that came over HTTPS.

**The scan**

- **First:** the check of Microsoft's hashes and signature on a cabinet, which would stand in for the scan.
- `clamd` and Quader's own scanner on these files.
- The `.cab` files of KB5120238 (885 MB), KB5134644 (235 MB) and KB5137282 (97 MB), which the clients did fetch.
- A real infected update, and what ClamAV makes of the delta format.

**Scale and the rest**

- More than one client of a kind, and many at once.
- Drivers (D.3).
- Microsoft's sample without the patches as the clients' server.
- Other versions than Server 2019 and Server 2025, and other languages than English.

## How it was checked

A second reader, who had not run the test, went through the report written in the night (not published; this page replaces it) statement by statement and looked for the log line, the
capture or the count behind each. Where the machines still ran, the reader read policies, logs and counters again, and repeated no download and no installation. The reader's corrections
are part of this page. For this page the numbers were read once more in
the logs. That added facts the night's report did not have, among them that the 693 file names are 459 different
files, and that the logs kept do show the walk of the stand-in client and the fault of the driver scan.

**What the check could not show**

- That and when `UsoClient StartScan` ran.
- How long the sync of the categories took; the server role noted about a minute.
- The version of ClamAV's signatures; the logs kept have only their number.
- When the CA was added on the 2025 client. The logs show the last refusal and the first bytes.
- Which cabinet of KB5143582 the count of the deltas belongs to ([What was found](#what-was-found), 4).
- That ClamAV cannot read `PA30`. This stays an inference.

The clock of the clients' Delivery Optimization log (2019) and `WindowsUpdate.log` (2025) runs one minute ahead of the server's. The times here are the server's or the script's.

## Teardown

The three machines, their disks and snapshots, the images and the isolated network were removed on 2026-12-24 at 02:02. The state of the host was read with the same commands before
and after and compared: its configuration and its other machines were unchanged and had run on. What stayed are the host's own log entries and three small files of usage statistics of the
removed machines, named to the owner. Microsoft's update files were not kept.

## Evidence

Published with this page, in [w42-p0/](w42-p0/):

| File | What it is |
|---|---|
| [client-policy.ps1](w42-p0/client-policy.ps1) | Sets the client policies |
| [client-update.ps1](w42-p0/client-update.ps1) | Scans, downloads and installs through the Windows Update Agent, with times |
| [soap-operations.txt](w42-p0/soap-operations.txt) | Every operation both clients called, in order; the clients' addresses are replaced by 2019 and 2025 |
| [slow-first-byte.py](w42-p0/slow-first-byte.py) | The stand-in for a server whose first bytes come late; its address is replaced by one of 192.0.2.0/24, and its two paths, fixed in the run, are arguments now. In this form it only served a small file to a local request |
| [clamav-scan.sh](w42-p0/clamav-scan.sh) | The scans of D.4. Cut to the measurement and tidied for this repository's shell check; the options of `clamscan` are those of the night, the script in this form was not run |
| [clamav-containers.sh](w42-p0/clamav-containers.sh) | The marker in each container, tidied in the same way and not run in this form |
| [sample-client-server.patch](w42-p0/sample-client-server.patch) | The changes to Microsoft's sample at `e63f20d` |
| [sample-superseded.patch](w42-p0/sample-superseded.patch) | On top of it: an approved update stays offered although it is superseded |

The two patches carry lines of Microsoft's sample, which is under the MIT licence (Copyright (c) Microsoft Corporation). They are written without carriage returns, which many files of
the sample have, so take those out of its checkout first; GNU patch refuses the files otherwise:

```sh
git ls-files -z src | xargs -0 perl -pi -e 's/\r$//'
patch -p1 -l < sample-client-server.patch
patch -p1 -l < sample-superseded.patch
```

Tried on a fresh checkout of `e63f20d` with GNU patch 2.8 and with the patch of macOS. The result is the source of the build that ran, compared line by line without line endings, trailing
blanks and the byte order mark at the start of a file.

The raw logs are kept on the development machine, outside the repository, and are not published because they carry addresses of the test network.
