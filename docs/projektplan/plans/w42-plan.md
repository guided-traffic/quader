# Plan W-42: Microsoft updates for isolated Windows Servers, through Quader

> **State (2026-12-24):** open, the build parked. Not specified in `docs/spec`, not in FULL.md, nothing built: the owner chose
> design 2 (Quader alone speaks MS-WUSP to the isolated servers, no WSUS) and parked the work until his explicit go. On
> 2026-12-23 he released its proof P0 (section D) for the night, on his own hardware; it ran that night, and [its
> result](#p0-the-result-2026-12-24) carries design 2 with four new conditions. Whether the work leaves parking is [his to
> say](../open.md#4--waiting-for-the-owner). Moved here on 2026-12-08 from the development machine's untracked `.dev/` so it
> travels with the repository. Paths under `.dev/` below name working files that are not in the repository.

As of 2026-12-02, about 15:45, on `main` at `31f3d4a09`. Marks: **[code]** read in the source; **[spec]** read in the specification;
**[V]** verified in a cited Microsoft source or by a probe on 2026-12-02; **[3P]** third-party source only; **[I]** inference.

Planning only. The owner's rule of 2026-11-23 (promt.md:209-227, "Noch keine neuen Formate einführen … erst Qualität zu ende")
stands: nothing here is specified in `docs/spec`, added to FULL.md or built until the owner says so.

---

## 0. The owner's words

- 2026-12-02: "Plane bitte die Unterstützung von Microsoft-Updates als Pull-Through Cache"
- On the first draft (a Delivery Optimization cache host): "Windows Update Server passt nicht. Die Windows Rechner sind Air Gaped und
  können keine Verbindung ins Netz aufbauen. Das geht nicht?"
- "Quader hat Internet nur die Windows Server sind abgeschottet"
- On decision 1: "Wenn dann Weg 2, Quader ist allein, WSUS wird nicht beigestellt." Design 2 is chosen; design 1's recommendation
  below stands only as the record of what was weighed. Still planning: "wenn dann" builds nothing.
- Then: "Soll aber nur auf explizite Freigabe oder Wunsch von mir gebaut werden. Alles andere hat erstmal Vorrang."
  **W-42 is parked.** Nothing of it is built, specified or asked (decisions 2–6 included) until the owner asks for it.

The first draft is withdrawn: with a DO cache host the client still asks Microsoft over pinned TLS which updates it needs.

## A. Facts

### A.1 Isolated Windows Servers

- Microsoft supports clients with no internet against an internal update server: "Your client computers don't need internet access.
  They only need network access to a WSUS server." [V] (learn.microsoft.com …/wsus/deploy/2-configure-wsus, 2026-07-28)
- Server settings: `WUServer`, `WUStatusServer`, `UseWUServer=1`; the server's TLS root in Trusted Root; policy *Do not connect to
  any Windows Update Internet locations*; Delivery Optimization mode 99 (Simple, no cloud) [V]; `RootDirURL` for the certificate
  trust lists (CTL), filled by `certutil -syncWithWU` [V]. Whether a failed CTL fetch blocks updating is not documented [I: it does not].
- Defender definitions come through the same channel (product "Microsoft Defender Antivirus", classification "Definition Updates") [V].
  Hotpatch on Server 2025 needs Azure Arc, so not in isolation [V].
- WSUS is removed in the Windows Server 2028 preview, supported on 2025 and earlier for their lifecycle; no successor for disconnected
  environments named [V] (removed-deprecated-features-windows-server, 2026-11-16).

### A.2 Protocols

- **MS-WUSP** (client to server), revision 38.0 of 2026-02-09 [V]. Minimal server: `GetConfig`, `GetAuthorizationCookie`,
  `GetCookie`, `SyncUpdates`, `GetExtendedUpdateInfo`, `/Content` (HEAD, GET, Range, **plain HTTP is a MUST**), in practice
  `RefreshCache` and `GetFileLocations`; `RegisterComputer` skippable, reporting accept-and-discard [V]. `SyncUpdates` carries the
  hard part: target groups, prerequisite and bundle graphs, supersedence, driver best-match [V].
- **MS-WSUSSS** (server to server). Microsoft's own sample upstream (`microsoft/update-server-server-sync`, MIT, last push 2023-08)
  implements six operations (`GetAuthConfig`, `GetCookie`, `GetConfigData`, `GetRevisionIdList`, `GetUpdateData`, DssAuth cookie)
  and is documented to act as an upstream for WSUS [V, not tested]. With `CatalogOnlySync=false` WSUS fetches content from the
  upstream's `/Content` and calls `DownloadFiles` on a 404: pull-through on demand [V, MS-WSUSSS §3.2.4.4].
- **Sync from Microsoft** (probe 2026-12-02): `https://sws.update.microsoft.com/ServerSyncWebService/ServerSyncWebService.asmx` and
  `…/DssAuthWebService/DssAuthWebService.asmx`; the DssTargeting cookie works with an all-zero account, no registration [V];
  the TLS chain ends in Microsoft Root Certificate Authority 2011, absent from common bundles, so the client pins it [V].
  Content URLs `http://download.windowsupdate.com/{c|d}/msdownload/update/software/…/<name>_<sha1hex>.{cab|msu|psf}` [V].
  Terms for third-party sync: none found; Microsoft's own MIT sample does it [I].
- **Volume** (probe, superseded revisions included): configuration 4,273 revisions, 13 MB on the wire; Server 2016–2025 ×
  Security, Critical, Updates, Update Rollups: 1,191 revisions, 188 MB on the wire, about 3.6 G characters uncompressed (one CBS
  blob 72 M characters); they reference 1,479 files, 759 GB, so content only on demand [V].
- **Offline scan file** `wsusscn2.cab`: still published (690 MB, 2026-11-10), security updates only [V].
- No Go implementation of either side found [V].

### A.3 Quader

- Generic has no remote class (generic.go:43 [code]; R-GENERIC-009 unbuilt [spec]).
- Remote cache cleanup is not registered as a task; quotas and retention unbuilt [code, spec].
- Range on a miss waits for the whole file (proxy/artifact.go:124-128 [code]). P0 showed what that does to a Server 2025:
  [condition 3 of the result](#p0-the-result-2026-12-24).
- Malware: `max_size` 4 GiB; ClamAV's reading of CAB, MSU, PSF is unknown.
- TLS everywhere: INV-20, ADR-127 [spec].
- No way into an installation without internet beyond publishes and mirrors; not needed, since Quader has internet.

## B. Designs

| | Design | Effort [I] | Isolated zone runs | Quader implements |
|---|---|---|---|---|
| 1 | WSUS stays, Quader is its upstream | 9–11 person-weeks | a WSUS (Server 2022/2025), approvals there | sync client against Microsoft; the six MS-WSUSSS server operations plus `DownloadFiles`; `/Content` pull-through with scan |
| 2 | Quader is the update server, no WSUS | 16–20, plus 2–3 for drivers | nothing | 1's sync client and content, plus the MS-WUSP server: metadata store with graphs and supersedence, SyncUpdates, cookies, approval rules per group, a screen for them |
| 3 | `wsusscn2.cab` plus `.msu` by script | 2–4, plus Generic remote | a script on every server | Generic remote pull-through of the cab and the `.msu` files |

- Design 2 reuses all of design 1's parts except the MS-WSUSSS server side (about 3–4 of its weeks) [I].
- Design 1 hands the WSUS's own content to it over Quader's TLS endpoint [I: WSUS fetches the upstream `/Content` from the
  configured https base]; the plain-HTTP `/Content` is then WSUS's, inside the zone, not Quader's. Design 2 makes Quader serve
  `/Content` over plain HTTP to the servers (a MUST of MS-WUSP): that needs the TLS exception for one host.
- Design 3 covers security updates only, no Defender, no drivers, no reporting; 690 MB per scan per server.
- Rejected: a forward proxy to Microsoft (a tunnel out of the zone, no artifact management, no scan).

**Recommendation:** design 1 now, built so that design 2 follows by adding the client protocol before WSUS ends with Server 2025's
lifecycle. Reasons: half the effort, no TLS exception, approvals stay in the tool the Windows admins know, Microsoft documents a
non-Microsoft upstream; the sync client, metadata store and content carry over to 2.

## C. Prerequisites in the core

1. Remote cache cleanup and quotas (759 GB referenced by one product selection).
2. Range on a miss, or WSUS's full-file fetch makes it moot for design 1 [I: WSUS fetches whole files; check in P0]. For design 2
   it is a condition since P0: [condition 3 of the result](#p0-the-result-2026-12-24).
3. Malware scan of CAB, MSU, PSF and files over 4 GiB: measure ClamAV on real files.
4. A metadata store for large XML blobs (one blob 72 M characters).

## D. Proof before building (P0), for design 2

1. Microsoft's sample client server (`ClientSyncWebService` of `microsoft/update-server-server-sync`, fed by its own sync) against
   a Windows Server 2019 and a 2025 client in a network without internet, with the policies of A.1: scan, download, install;
   which operations the clients call; what they still try to reach outside.
2. **Content over HTTPS:** the server, not the client, names the file URLs (`GetExtendedUpdateInfo`). Answer `https://` URLs on
   Quader's TLS host and see whether the clients download them (BITS and DO can fetch HTTPS). If they do, the plain-HTTP `/Content`
   of MS-WUSP is WSUS's habit, not a client need, and no TLS exception is asked [I until tested].
3. Drivers: one client with a driver Microsoft Update offers.
4. ClamAV on a cumulative update `.msu` and a `.psf`.

Cost: two to three days with two VMs [I].

## P0: the result (2026-12-24)

The proof ran in the night of 2026-12-23 on the owner's own hardware: three throwaway virtual machines, removed afterwards. A
Windows Server 2019 and a Windows Server 2025, without internet and with the policies of A.1, stood before Microsoft's sample
server, which was patched for the run. What follows was measured there, one run a case unless it says otherwise, and checked
against the logs by a second reader; [I] marks what was inferred.

| Point of D | Answer | What was measured |
|---|---|---|
| 1 · Scan, download, install | **Yes, on both** | 2019 went from build 17763.3650 to 17763.9625 in three steps, 2025 from 26100.32230 to 26100.34034 |
| 2 · Content over HTTPS | **Yes, on both** | Update files came from `https://` addresses over TLS 1.2, with the certificate of a private CA in the machine's trust store; without that CA no byte came (`80072f8f`) |
| 3 · Drivers | Not tested | A virtual machine has no device Microsoft Update offers a driver for |
| 4 · ClamAV on update files | It costs minutes and proves little | See [the malware scan](#the-malware-scan-of-update-files) |

On this evidence design 2 needs no TLS exception for `/Content`, so decision 6 of section F falls. The protocol's own services
were asked over HTTP; HTTPS was not tried for them.

### What the clients asked for

- **Operations:** `GetConfig`, `GetConfig2`, `GetCookie`, `SyncUpdates` and `GetExtendedUpdateInfo`, the same on both. Never
  called, in 76 minutes of 2019 and at most 48 of 2025: `GetAuthorizationCookie`, `RegisterComputer`, `RefreshCache`,
  `GetFileLocations` and `ReportEventBatch`. A later report is not ruled out.
- **Files:** Delivery Optimization fetched every file, by `GET` with ranges: thousands of them, many small (of the 2,687 ranges
  of one file half were below 71 KB), mostly in ascending order. No client sent a `HEAD`.
- **Volume:** 2025 fetched 1.30 GB of the 12.4 GB its cumulative update of December references, 2019 its whole file of 893 MB.
- **Outside:** with the policies set neither client asked for a name of the update service. Names for trust lists, telemetry,
  activation and time were asked for and not answered; the updates needed none of them.
- **The sample** (`microsoft/update-server-server-sync`, last commit 2023-06-12) builds unmodified on .NET 8 and syncs from
  Microsoft without an account: 351 software revisions for the two products in 1:45 minutes, which reference 693 files with 375
  GB. As a server it lacked `HEAD`, several client operations and all reporting.

### The malware scan of update files

- With ClamAV's default limits a file above 100 MB is called OK with 0 bytes scanned: a cabinet of 120 MB with the EICAR test
  file passed. A file of 2 GiB or more cannot be scanned at all, and the 2025 update has two.
- With the limits raised, a cumulative update takes 4:41 to 14:30 minutes. What is in a compressed WIM is not read, and most of
  the files inside are binary deltas, so an OK says little about the programs that result [I].
- With Quader's own limits of today both cumulative updates are refused: `MaxFiles` is not set, so ClamAV's 10,000 holds for the
  2019 file, and the 2025 `.msu` is above 1 GiB. This was run with `clamscan`, not `clamd`.

### Four new conditions for design 2

1. **Steps.** The newest cumulative update for 2019 asks for build 17763.7558 or later. Approving only the newest leaves an
   older server without any.
2. **An approval wins over supersedence.** The sample never offers an update that a newer one supersedes, not even an approved
   one; the step of condition 1 came only after a patch.
3. **No late first byte.** With no byte in the first seconds, Delivery Optimization on Server 2025 limits itself to about 32
   KB/s for the 5 to 7.5 minutes it announces (one such pause was watched whole: 97 MB took 466 s instead of 26), and it ends a
   request without an answer after 8 to 10 s. "Range on a miss waits for the whole file" (A.3, C.2) would cause exactly that
   [I]. Either the content is there before an update is offered, or a range on a miss is passed through at once: C.2 is a
   condition, not an improvement.
4. **The malware gate needs a rule of its own for update files.** The hashes of Microsoft's metadata and Microsoft's signature
   on the cabinet say more about such a file than a scan [I]; checking the signature was not tried.

### Not tested

Windows' own schedule (a script started every scan and named the managed server), the unpatched sample as the server, Defender
definitions, target groups, members of a domain, more than one client of a kind, BITS, TLS 1.3 alone, a certificate whose
revocation list cannot be reached, and a download from Quader itself. Whether a download fails in the end when the first byte is
minutes late is open too.

The build stays parked until the owner decides. Conditions 3 and 4 are design work before a build.

## E. Tests (CLAUDE.md "Tests stay runnable")

- The sync client against a recorded stub of Microsoft's two services (kilobytes of XML, one CAB blob).
- The MS-WSUSSS server side in process against a Go client of the same six operations; content with kilobyte files.
- No Windows in CI (kind cannot run it): the WSUS and Windows Server proof stays a manual or nightly measurement, written down.
- Added per push: one integration area, seconds [I].

## F. Decisions for the owner, one at a time

1. ~~Design 1, 2 or 3~~ **answered 2026-12-02: design 2** ("Wenn dann Weg 2, Quader ist allein, WSUS wird nicht beigestellt").
2. Who provides the two Windows Server VMs for P0 (2019 and 2025, a network without internet that reaches a test Quader).
3. Approvals: automatic by rule per group of servers (for example "security and critical after 3 days"), manual per update, or both.
4. Product selection for a first sync (Server 2016–2025, classifications, Defender definitions, drivers).
5. When: the quality rule holds; C.1 improves existing formats and may come first.
6. A TLS exception for `/Content`, only if P0.2 shows the clients refuse `https://` file URLs.

## G. Packages for design 2 (after the owner's go)

| Package | Content | Depends on |
|---|---|---|
| P0 | Proof (D) | decision 2 |
| P1 | Remote cache cleanup and quotas | — |
| P2 | Sync client against Microsoft, metadata store for large XML, product and classification selection | P0 |
| P3 | Content pull-through with SHA-1 and SHA-256 checks and the malware scan | P2 |
| P4 | MS-WUSP server: config, cookies, SyncUpdates with prerequisite and bundle graphs and supersedence, extended info, file locations, reporting accepted | P2, P3 |
| P5 | Approvals per server group (decision 3), the update source as a repository in the UI, setup page with the GPO settings of A.1 | P4 |
| P6 | Drivers (best match over hardware IDs) | P4 |
| P7 | Certificate trust lists for `RootDirURL` through Quader | P3 |

Effort about 16–20 person-weeks, drivers 2–3 more [I].
