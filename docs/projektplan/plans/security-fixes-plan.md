# The fixes of the security review's findings

**State (2026-12-29):** the review's list is through: every finding that gets a fix is fixed, 319 of the 329. What is left are
the follow-ups the builders reported and what is found on the way ([the queue](#the-queue)), all to be built by the owner's word
of 2026-12-25 ([their order](#the-order-of-the-follow-ups)). It runs since the owner's word of 2026-12-23 ("Option A"):
[in work](#in-work). Landed: the four High (SR-001 to SR-004), the packages SRF-BASTION-1, SRF-SCOPE-1, SRF-DECODE-1,
SRF-STREAM-1, SRF-RPMHDR-1, SRF-NUM-1, SRF-TEXT-1, SRF-OWN-1, SRF-MEM-1, SRF-EDGE-1, SRF-OCI-1, SRF-IMG-1, SRF-ANSDOC-1,
SRF-GEMSIDX-1, SRF-ZIP-1, SRF-EROFS-1, SRF-FILES-1, SRF-QUEUE-1, SRF-AUTH-1, SRF-SCAN-1, SRF-CI-1, SRF-MALWARE-1, SRF-BASTION-2,
SRF-BASTION-3, SRF-OLLAMA-1, SRF-HOST-1, SRF-NPM-1, SRF-LISTS-1, SRF-VSX-1, SRF-DECODE-2, SRF-NUGET-1, SRF-COMPOSER-1,
SRF-APKIDX-1, SRF-COPY-1, SRF-HF-1, SRF-CONANLINK-1, SRF-RPMMETA-1, SRF-CRAN-1, SRF-CONDA-1, SRF-LFS-1, SRF-PROXY-1,
SRF-CLAIM-1, SRF-APKSPEC-1, SRF-HFDOC-1, SRF-CONDA-2, SRF-RPMBASE-1, SRF-ARCHIVE-1, SRF-TEXT-2, SRF-ANSBOUNDS-1, SRF-TARLINK-1,
SRF-CONDAZSTD-1, SRF-CONDARELATIONS-1, SRF-RPMZCK-1, SRF-PUBVERSION-1, SRF-TARGLOBAL-1, SRF-TARLOCAL-1, SRF-EROFS-2, SRF-KEEP-1,
SRF-REFETCH-1, SRF-NPMDOT-1, SRF-REALPKG-1, SRF-NPMREMOTELINK-1, SRF-PUBLOCALVERSION-1, SRF-RPMZCKSAME-1, SRF-CONDAINFO-1,
SRF-CONDADETECT-1, SRF-TFSYMLINK-1, SRF-RPMPRIMARYDB-1, SRF-GEMPLATFORM-1, SRF-GEMREFUSED-1, SRF-BASTIONCORE-1, SRF-BADGEPATH-1,
SRF-BASTIONCOUNT-1, SRF-LONGPATH-2, SRF-CLAIMLEN-1, SRF-BASTIONREPEAT-1, SRF-PUBWALK-1, SRF-PUBRATIO-1, SRF-AGENTEVENT-1,
SRF-GEMSHA1-1, SRF-ADDRAUDIT-1, SRF-DEVICEID-1, SRF-PYSDISTDUP-1, SRF-PYENTRIES-1, SRF-ENTRIES-2, SRF-ENTRIES-3,
SRF-SIGNINOPEN-1, SRF-RPMREPO-1, SRF-BAK-2, SRF-WEAKKEYTEXT-1, SRF-ANSROLELOOKUP-1, SRF-CONANVIRTSTEM-1, SRF-CARGOTOTAL-1,
SRF-RPMSELFREAD-1, SRF-STREAMCUT-1, SRF-MALJOBRACE-1, SRF-MALJOBDB-1, SRF-STEMNAMES-1, SRF-RPMROOTSUM-1, SRF-RPMDEPTHMEM-1,
SRF-RPMKEYSAVE-1, SRF-WEAKKEYKINDS-1, SRF-PROBEWAIT-1, SRF-COLLAPSETIME-1, SRF-COMPOSERTIME-1, SRF-RANGETEST-1, SRF-RPMFIFTY-1,
SRF-SNIPPETSPINNER-1, SRF-HOSTROWTWICE-1, SRF-ANCHORHELP-1, SRF-FOLDCOUNT-1, SRF-DEBROOTSUM-1, SRF-APKROOTSUM-1,
SRF-RPMKEYFILE-1, SRF-EXPSUBKEY-1, SRF-TESTEXPIRED-1, SRF-RATIO-2, SRF-TFPROVIDERZIP-1, SRF-VSXMEMBER-1, SRF-CONDARENDER-1,
SRF-LONGPATH-1, SRF-COPYPATH-1, SRF-NPMPATHTEXT-1, SRF-CHARTJOBPOST-1, SRF-SCOUTRETRY-1, SRF-NIGHTRECOUNT-1, SRF-NIGHTEDGE-1,
SRF-NIGHTNET-1, SRF-NIGHTP99-1, SRF-NIGHTTOKEN-1, SRF-ROOTTUF-1, SRF-VIRTDELETE-1, SRF-TOKENCASE-1, SRF-TOKENTYPES-1,
SRF-OLDKEY-1, SRF-MODEL-2, SRF-SCANLOST-1, SRF-OCIKIND-1, SRF-MALMEM-1, SRF-READYTHRESHOLD-1, SRF-NGBUILDSEGV-1,
SRF-CLAIMAUDIT-1, SRF-CONDAWINDOW-1, SRF-CONDAPLACE-1, SRF-CONDASIZE-1, SRF-APKLINE-1, SRF-APKV3MERGE-1, SRF-APKTAR-1,
SRF-APKDIGEST-1, SRF-HFLISTING-1, SRF-HFTREE-1, SRF-HFBIDI-1, SRF-TRASHTEXT-1, SRF-TOOLCHAINLOCAL-1, SRF-COPYCLAIM-1,
SRF-COPYFIRSTPUBLISH-1, SRF-EXEMPTCONFIG-1, SRF-JOURNALSCRUBNAME-1, SRF-MODELHEAVYCOUNT-1, SRF-UPSTREAMPACE-1,
SRF-MISSINGDATAPROBE-1, SRF-RPMREPODATA-1, SRF-GEMUNREAD-1, SRF-MATCHCANON-1, SRF-PUBCANON-1, SRF-PUBYAML-1,
SRF-TFLOGINCLOSED-1, SRF-NPMSTART-1, SRF-CONANLOGIN-1, SRF-SCANZIPUNREAD-1, SRF-GEMLOCAL-1, SRF-RENDERSNPMCI-1,
SRF-COMMITTAGORDER-1, SRF-NPMOLD-1, SRF-LOGUPSTREAM-1, SRF-NUGETCOUNT-1, SRF-TF19ROW-1, SRF-RENOVATEPAIRS-1, SRF-LOGINNAMES-1,
SRF-BASTIONLOGIN-1, SRF-SHATAGS-1, SRF-SCANZIPLOCAL-1, SRF-WHOAMISHARED-1, SRF-VALKEYBOUND-2, SRF-SCANZIPNESTED-1,
SRF-SIGSTOREP384-1, SRF-CURVEWEAK-1, SRF-APKREMOTERATIO-1, SRF-APKFILLINFO-1, SRF-EXPIREDARCHIVE-1, SRF-RANGEWAIT-1,
SRF-ANSIBLELEFTOVER-1, SRF-REREAD-1, SRF-TAKEOVERTEST-1, SRF-DEBNAMEFORM-1, SRF-CLAIMVIEW-1, SRF-FINDPLACE-1, SRF-FINDCLAIM-1,
SRF-MALWAREVIEWS-1, SRF-SYMBOLVIRT-1, SRF-TRASHDEPLOY-1, SRF-GOFILESGATE-1, SRF-SCANBROKENINNER-1, SRF-RPMEPOCHCACHED-1,
SRF-RSASIZES-1, SRF-ED25519LATER-1, SRF-SIGSTORESTDERR-1, SRF-REKORV2CURVE-1, SRF-FAILEDOVERINFECTED-1, SRF-TFLOGINSTALE-1,
SRF-COPYFINDINGS-1, SRF-ZIPDESCRIPTOR-1, SRF-VIRTUALCACHE502-1, SRF-BLOCKDELAY-1, SRF-BLOCKMARKERLOST-1, SRF-DEBVALIDUNTIL-1,
SRF-WORKERCOPYHOST-1, SRF-GOCOPYLOOKUP-1, SRF-TARFIRSTHEADER-1, SRF-ARRIVINGHOLD-1, SRF-FILESWALKON-1, SRF-GATECLASSIFYAPI-1,
SRF-GOCOPYRECORD-1, SRF-APICOPYUPSTREAM-1, SRF-SCANMEMPEAK-1, SRF-MALSLOTSMEM-1, SRF-COPYFETCHSIDE-1, SRF-UPGRADERELEASETEST-1,
SRF-FIRSTCLIENTPACE-1, SRF-PYPICOPYSIDE-1, SRF-FETCHSLOTSHARE-1, SRF-SLOWCLIENTCLOCK-1, SRF-SLOTSCOMMIT503-1, SRF-CUTREJOIN-1,
SRF-NPMHARESETORDER-1, SRF-STAGEDNOLENGTH-1, SRF-RENDERSEEDEGRESS-1, SRF-BASFLAKE-1, SRF-GRACEINVALID-1, SRF-BASKIT-1,
SRF-CATSLOW-1, SRF-TESTWAITS-1, SRF-READERDEADLINE-1, SRF-MEMBERPROBEWAIT-1, SRF-GEMSBUILDTRIGGER-1, SRF-ANCHOREXPIRY-1,
SRF-GEMSINDEXWAIT-1, SRF-FLUSHORDER-1, SRF-REPOSAVELOCK-1, SRF-IDEMPOTENTLOCKWAIT-1, SRF-CANCELCAUSECIRCUIT-1,
SRF-SHADOWTOKENRETRY-1, SRF-FLUSHORDER-2, SRF-DEBFLOORURL-1, SRF-LOCKWAITWORDS-1, SRF-TIMEOUTSENTENCES-1, SRF-FEEDLOOKBACK-1,
SRF-KEYGENLOCK-1, SRF-READBOUNDCLOCK-1, SRF-SETUPCONFLICTCODE-1, SRF-LINTBOUND-1, SRF-GATETERRAFORM-1, SRF-CLAIMSCAN-1,
SRF-CLAIMREPLAY-1, SRF-CLAIMESCAPE-1, SRF-CLAIMREMOVE-1, SRF-REPLAY-1, SRF-DEBSCRIPTSPRESS-1, SRF-NODESETUPHANG-1,
SRF-CONDACOUNT-1, SRF-CONDASHARDCHARGE-1, SRF-SHARDHOST-1, SRF-CONDAFLAKE-1, SRF-FORMATCACHE-1, SRF-CONDACHOICE-1,
SRF-DEBTESTSETTLE-1, SRF-GCSETTLEDRAIN-1, SRF-RANGESTAGED-1, SRF-WINDOWSHARE-1, SRF-READSETVALIDATOR-1, SRF-DEBPARSEASK-1,
SRF-SPELLEDMEMBER-1, SRF-SPELLEDGUARD-1, SRF-ROWSNESTEDGATE-1, SRF-BASTIONKEPTFOR-1, SRF-BASTIONPASSFLIGHT-1,
SRF-BASTIONLABEL-1, SRF-READINGWAITER-1, SRF-RANGEOTHERREPLICA-1, SRF-HOLDERPACE-1, SRF-COVERFLAKE-1, SRF-SHADOWSUBDIR-1,
SRF-SHADOWDOUBT-1, SRF-APKSHADOWDIR-1, SRF-SHADOWRESTORE-1, SRF-APKSHADOWDIR-2, SRF-SHADOWHELDMEMBER-1, SRF-CONDABUILTCHOICE-1,
SRF-BADGEEXPIRED-1, SRF-RELOADSETTLE-1, SRF-SHADOWCONFIGSETS-1, SRF-SHADOWVIRTUALENABLE-1, SRF-TYPEAHEADPROMPT-1,
SRF-INSTALLSCRIPTS-1, SRF-INSTALLSCRIPTS-6, SRF-INSTALLSCRIPTS-2, SRF-ANCHORJOURNAL-1, SRF-REPOSAVEGATE-1,
SRF-SETTINGSREADERS-1, SRF-RECONCILEPLANLOCK-1, SRF-SWEEPRETENTIONREAD-1, SRF-SHADOWCONFIGSTORED-1, SRF-CLIENTCREDVERSION-1 and
SRF-SHADOWADDRESSCHANGE-1, and of the Low findings' packages SRL-AVATAR-1, SRL-PROJECTREAD-1, SRL-RENOVATE-1, SRL-GEMNAMES-1,
SRL-CLILOGIN-1, SRL-CONNECT-1, SRL-OIDCEMAIL-1, SRL-THROTTLE-1, SRL-EXPLAINHIDDEN-1, SRL-WIKIGATE-1, SRL-SLOWREADS-1,
SRL-CONDACACHE-1, SRL-CLAIMOWNERS-1, SRL-REPOFILTER-1, SRL-BASTIONBODY-1, SRL-GLOB-1, SRL-CONANPARSE-1, SRL-ANALYSIS-1,
SRL-SUGGEST-1, SRL-STATUSBADGE-1, SRL-FINDS-1, SRL-NUGETSYM-1, SRL-ROUTES-1, SRL-FILEJOBS-1, SRL-SNIPPET-1, SRL-AGENT-1,
SRL-CLEANQUEUE-1, SRL-LISTTEXT-1, SRL-UPSTREAMADDR-1, SRL-ACTORNAMES-1, SRL-FILEDETAIL-1, SRL-AUTOCLAIM-1, SRL-PGP-1,
SRL-SIGSTORE-1, SRL-CHARTKEYS-1, SRL-PINS-1, SRL-RELEASEJOBS-1, SRL-IDLINK-1, SRL-BAKTABLE-1, SRL-BAKENC-1, SRL-IMPORT-1,
SRL-LOG-1, SRL-CITEMPLATE-1, SRL-CRYPTODOC-1, SRL-ROWTEXT-1, SRL-TFUPLOAD-1, SRL-PYPIFORM-1, SRL-NPMVER-1, SRL-HEXMEM-1,
SRL-PATTERNFOLD-1, SRL-VISDEFAULT-1, SRL-ANSSIG-1, SRL-SECRETREF-1, SRL-FORMS-1, SRL-LIMITRULES-1, SRL-LIMITVIEW-1,
SRL-CLEANVIEW-1, SRL-HFBOUNDS-1, SRL-MOUNT-1, SRL-QUAYCURSOR-1, SRL-UPLOADSESS-1, SRL-STORE-1, SRL-RPMFILES-1, SRL-SCIM-1,
SRL-TFKEY-1, SRL-CONNTEST-1, SRL-PUBLISHPROBE-1, SRL-BASTIONREG-1, SRL-SSH-1, SRL-GROUPGUARD-1, SRL-OWNERORACLE-1,
SRL-CREDHOST-1, SRL-NUGETDEPS-1, SRL-POLICYCOUNT-1, SRL-VSXPAGE-1, SRL-JSONMEMBERS-1, SRL-READMEBIDI-1, SRL-CSP-1,
SRL-TERMINAL-1, SRL-RECENTTRUST-1, SRL-RECENTREPO-1, SRL-RECENTSET-1, SRL-MAVENPOLICY-1, SRL-COPYMARK-1, SRL-COPYREAD-1,
SRL-HELMFILL-1, SRL-CURSOR-1, SRL-SEARCHGUARD-1, SRL-TUF-1, SRL-SIGNKEY-1, SRL-ORIGIN-1 and SRL-ORIGIN-2, and of the Info
findings' packages SRI-AUTH-1, SRI-AUTH-2, SRI-SCRUBJSON-1, SRI-RAWDEPLOY-1, SRI-CIREPLAY-1, SRI-OSVLIMIT-1, SRI-AGENTTOOLS-1,
SRI-SHELLTEXT-1, SRI-PENDINGLINK-1, SRI-CHECKSUM-1, SRI-AUTHZ-1, SRI-BASTIONINTAKE-1, SRI-BODYTEXT-1, SRI-PUBLISTING-1,
SRI-CURATION-1, SRI-ITEMPATH-1, SRI-HFCOMMIT-1, SRI-GOSUMDB-1, SRI-JWK-1, SRI-BLOBWRITE-1, SRI-SQLTEXT-1, SRI-HASHKEY-1,
SRI-COMPRESS-1, SRI-SIGREAD-1, SRI-OWNERS-1, SRI-IDEMPOTENCY-1, SRI-CIPIN-1, SRI-ACCOUNTS-1, SRI-OUTBOUND-1, SRI-RESOLUTION-1,
SRI-SIGVIEW-1 and SRI-DOCUMENT-1. This plan cuts the 58 Medium findings of [SECURITY_REPORT.md](../SECURITY_REPORT.md) into 49
packages (10 S, 31 M, 8 L, about 52 builder-days) that also close 39 Low and 11 Info findings lying in the same code; the
builders' reports added the follow-ups at the end of [the queue](#the-queue). The options of every package still in the queue
are [decided](#the-decisions); none of them waits for an answer of the owner ([below](#for-the-owner)). The 154 Low findings no
package took were assessed and decided on 2026-12-23; their 92 packages have landed ([below](#the-low-findings)), and the three
questions that reading left for the owner are answered. The 59 Info findings that were still open were decided on 2026-12-24: 45
get a fix in 31 packages, 11 ride with a package of the plan and 3 are closed by documentation ([below](#the-info-findings)). A
UI change of a package of this plan is rendered and looked at by the development agent and lands without waiting for the owner's
look, by his word of 2026-12-24 ("Alles freigegeben, jetzt und in Zukunft für das Security Audit. Bitte alle was du unterwegs
findest bearbeiten aber auch präsentieren."): what is found on the way is worked on, and he is shown it.

By the owner's word of 2026-12-23 ("Lass uns gleich die nächsten Finding-fixes planen") ten planners read the findings in ten
groups at `089f8c4ae3`, traced each in the code and cut the packages; no code was changed, built or run. A package's frame, its
decisions with their options, its tests with tier, data and run time, its gate and its documentation stand in its group's file.

## In work

A free slot takes the next package of [the queue](#the-queue); its builder runs at effort high on the model the owner named. A
package's row leaves this table and the queue at its landing. The gap identifiers used so far end at `H-5221`, `H-5180`,
`H-5198`, `H-5203`, `H-5204`, `H-5207`, `H-5208`, `H-5210`, `H-5213`, `H-5214`, `H-5217` and `H-5218` among them; `H-5130` to
`H-5139`, `H-5141`, `H-5143`, `H-5144`, `H-5146` to `H-5149`, `H-5151` to `H-5155`, `H-5157` to `H-5165`, `H-5167` to `H-5169`,
`H-5171` to `H-5173`, `H-5178`, `H-5181`, `H-5184`, `H-5189`, `H-5191`, `H-5192`, `H-5193`, `H-5194`, `H-5195`, `H-5196`,
`H-5197`, `H-5199`, `H-5200`, `H-5201`, `H-5202`, `H-5205`, `H-5206`, `H-5209`, `H-5211`, `H-5212`, `H-5215`, `H-5216` and
`H-5222` are free, `H-5219` is reserved for SRF-TRUSTROOTRESTORE-1, `H-5220` for SRF-INSTALLSCRIPTS-3, `H-5223` for
SRF-SHADOWOLDEVIDENCE-1 and `H-5224` for SRF-BATCHLOCKORDER-1, and the next one is `H-5225`; a number handed out is checked
against the built commits that have not landed as well as against `main`.

| Package | Started | Identifiers |
|---|---|---|
| SRF-DELETELATEOWNER-1 | 2026-12-29 | built, waiting; on SRF-REPOSAVEGATE-1 |
| SRF-TRUSTROOTRESTORE-1 | 2026-12-29 | built, waiting; on SRF-ANCHORJOURNAL-1; `H-5219`, a migration |
| SRF-INSTALLSCRIPTS-3 | 2026-12-29 | built, and being completed; on SRF-INSTALLSCRIPTS-2; `H-5220` |
| SRF-SHADOWOLDEVIDENCE-1 | 2026-12-29 | in work, on SRF-SHADOWADDRESSCHANGE-1; `H-5223` |

Every package that closes a finding of the report has landed. What the gates and runs showed stands in
[section 3](../open.md#3--findings-of-tests-and-ci). Chain 50 landed on 2026-12-28, with seventeen commits, released as
v0.414.0. It holds SRF-READERDEADLINE-1, SRF-MEMBERPROBEWAIT-1, SRF-GEMSBUILDTRIGGER-1, SRF-ANCHOREXPIRY-1, SRF-GEMSINDEXWAIT-1
and SRF-FLUSHORDER-1, and GAP-42, GAP-75, GAP-2, the second part of GAP-46, with which the row SRF-CEILINGETAG-1 is built, and
GAP-100 of [gaps-plan.md](gaps-plan.md). Chain 51 landed the same day, with nine commits, released as v0.415.0. It holds
SRF-REPOSAVELOCK-1 and SRF-IDEMPOTENTLOCKWAIT-1, and GAP-8, GAP-28, GAP-31, GAP-40, GAP-78 and GAP-57 of that plan. Chain 52
landed the same day, with eleven commits, released as v0.415.1. It holds SRF-CANCELCAUSECIRCUIT-1, SRF-SHADOWTOKENRETRY-1,
SRF-FLUSHORDER-2, SRF-DEBFLOORURL-1, SRF-LOCKWAITWORDS-1 with SRF-TIMEOUTSENTENCES-1 and SRF-FEEDLOOKBACK-1, and GAP-81, GAP-82,
GAP-83 and GAP-94 of that plan. Chain 53 landed the same day, with eight commits, released as v0.415.2. It holds GAP-84, GAP-85,
GAP-86, GAP-92, GAP-93 and GAP-97, all of that plan. Chain 54 landed the same day, with seven commits, released as v0.415.3. It
holds SRF-KEYGENLOCK-1, and GAP-32, GAP-56, GAP-87, GAP-88 and GAP-89 of that plan. Chain 55 landed the same day, with nine
commits, released as v0.416.0. It holds SRF-READBOUNDCLOCK-1, SRF-SETUPCONFLICTCODE-1, SRF-LINTBOUND-1 and SRF-GATETERRAFORM-1,
and GAP-69, GAP-76 and the part GAP-1a of that plan. Chain 56 landed the same day, with nine commits, released as v0.417.0. It
holds GAP-11 in its two parts, the part GAP-1b, with which GAP-1 is whole, the part GAP-72b, and GAP-70, all of that plan. Chain
57 landed the same day, with nine commits, released as v0.418.0. It holds five rows of the bundle CLAIMS (SRF-CLAIMSCAN-1,
SRF-CLAIMREPLAY-1, SRF-CLAIMESCAPE-1, SRF-CLAIMREMOVE-1 and SRF-REPLAY-1), SRF-DEBSCRIPTSPRESS-1, and GAP-55, GAP-66 and GAP-91
of that plan. Chain 58 landed the same day, with five commits, released as v0.419.0. It holds SRF-NODESETUPHANG-1, and GAP-52
and the parts GAP-72a and GAP-73b of that plan, with which GAP-72 and GAP-73 are whole. Chain 59 landed the same day, with nine
commits, released as v0.420.0. It holds the bundle CONDA (SRF-CONDACOUNT-1, SRF-CONDASHARDCHARGE-1, SRF-SHARDHOST-1 and
SRF-CONDAFLAKE-1), and GAP-71 in its two parts and the part GAP-20a of that plan. Chain 60 landed on 2026-12-29, with six
commits, released as v0.421.0. It holds SRF-FORMATCACHE-1 with SRF-CONDACHOICE-1 and SRF-DEBTESTSETTLE-1, and of that plan
GAP-96, the part GAP-4b, with which GAP-4 is whole, the part GAP-79a and the first of GAP-43a's two changes. Chain 61 landed the
same day, with eight commits, released as v0.422.0. It holds SRF-GCSETTLEDRAIN-1, SRF-RANGESTAGED-1 with SRF-WINDOWSHARE-1 and
SRF-READSETVALIDATOR-1, and of that plan the part GAP-53a and the part GAP-51b, with which GAP-51 is whole. Chain 62 landed the
same day, with sixteen commits, released as v0.423.0. It holds SRF-DEBPARSEASK-1, SRF-SPELLEDMEMBER-1 with SRF-SPELLEDGUARD-1
and SRF-ROWSNESTEDGATE-1, SRF-BASTIONKEPTFOR-1 with SRF-BASTIONPASSFLIGHT-1 and SRF-BASTIONLABEL-1, SRF-READINGWAITER-1, and
SRF-RANGEOTHERREPLICA-1 with SRF-HOLDERPACE-1, with which GAP-47 of that plan is whole, and of that plan the second of GAP-43a's
two changes and the part GAP-60b. Chain 63 landed the same day, with nineteen commits, released as v0.423.1. It holds
SRF-COVERFLAKE-1, and of that plan GAP-80 and the part GAP-20b with SRF-SHADOWSUBDIR-1, SRF-SHADOWDOUBT-1, SRF-APKSHADOWDIR-1,
SRF-SHADOWRESTORE-1, SRF-APKSHADOWDIR-2 and SRF-SHADOWHELDMEMBER-1, with which GAP-20 is whole; with GAP-20b the row
SRF-CONDANAMESOWN-1 is built. Chain 64 landed the same day, with ten commits, released as v0.424.0. It holds of that plan
GAP-54, GAP-95 and the parts GAP-53b, with SRF-CONDABUILTCHOICE-1, GAP-60a and GAP-79b, with which GAP-53, GAP-60 and GAP-79 are
whole. Chain 65 landed the same day, with six commits, released as v0.424.1. It holds SRF-BADGEEXPIRED-1, SRF-RELOADSETTLE-1 and
SRF-SHADOWCONFIGSETS-1 with SRF-SHADOWVIRTUALENABLE-1. Chain 66 landed the same day, with seven commits, released as v0.425.0,
and the owner's installation ran it when this was written. It holds SRF-TYPEAHEADPROMPT-1, SRF-INSTALLSCRIPTS-1 with
SRF-INSTALLSCRIPTS-6 and SRF-INSTALLSCRIPTS-2, SRF-ANCHORJOURNAL-1, and SRF-REPOSAVEGATE-1, the last row of those decided on
2026-12-28. Chain 67 stands on chain 66, with seven commits, and lands SRF-SETTINGSREADERS-1, SRF-RECONCILEPLANLOCK-1,
SRF-SWEEPRETENTIONREAD-1, and SRF-SHADOWCONFIGSTORED-1 with SRF-CLIENTCREDVERSION-1 and SRF-SHADOWADDRESSCHANGE-1. Then come
what the table calls built and in work, the rows decided on 2026-12-29 behind them, and SRF-INSTALLSCRIPTS-4 and
SRF-INSTALLSCRIPTS-5 behind SRF-INSTALLSCRIPTS-3; then the next bundle of that order and the lanes of
[gaps-plan.md](gaps-plan.md). SRF-ENTRIESMEASURE-1, a measurement, waits for
[an act of the owner](../open.md#4--waiting-for-the-owner).

Free again, unused by the builders: `R-AUTHZ-047`, `R-AUTH-051`, `Q-AUTHZ-471`, `H-4760` to `H-4764` (SR-001, SRF-SCOPE-1);
`R-MAL-048`, `Q-MAL-171`, `H-4777` to `H-4779` (SR-003-004); `Q-BAK-149` to `154`, `H-4767` to `H-4774` (SR-002); `R-BAS-142`,
`R-BAS-143`, `Q-BAS-594`, `H-4780` to `H-4784` (SRF-BASTION-1); `Q-ARCH-1557` to `1559`, `Q-CUR-340` to `342`, `H-4785` to
`H-4789` (SRF-DECODE-1); `Q-ARCH-1562`, `Q-DEB-305` to `307`, `H-4790` to `H-4794` (SRF-STREAM-1); `H-4796` to `H-4799`
(SRF-RPMHDR-1); `Q-REPO-736`, `Q-REPO-737`, `H-4800` to `H-4804` (SRF-NUM-1); `H-4806` to `H-4809` (SRF-TEXT-1); `Q-STOR-863`,
`Q-STOR-864`, `H-4811` to `H-4814` (SRF-OWN-1); `Q-ARCH-1567`, `Q-ARCH-1568`, `H-4816` to `H-4819` (SRF-MEM-1); `Q-ARCH-1569`,
`H-4820` (the test fix of the kit's check 36); `Q-ARCH-1571`, `Q-ARCH-1572`, `H-4821` to `H-4825` (SRF-EDGE-1); `Q-OCI-365`,
`Q-VULN-397`, `Q-VULN-398`, `H-4826` to `H-4830` (SRF-OCI-1); `H-4831` to `H-4835` (SRF-IMG-1); `H-4837` to `H-4840`
(SRF-ANSDOC-1); `H-4842` to `H-4845` (SRF-GEMSIDX-1); `Q-ARCH-1575`, `Q-ARCH-1576`, `H-4846` to `H-4850` (SRF-ZIP-1);
`Q-EP-120`, `Q-EP-121`, `Q-OCI-369`, `Q-OCI-370`, `Q-ARCH-1578`, `H-4854` to `H-4858` (SRF-FILES-1); `Q-CUR-345`, `Q-CUR-346`,
`Q-API-613`, `Q-ARCH-1579`, `H-4860` to `H-4863` (SRF-QUEUE-1); `H-4864` to `H-4866` (SRF-AUTH-1); `H-4867` to `H-4870`
(SRF-SCAN-1); `H-4874` to `H-4876` (SRF-CI-1); `H-4872`, `H-4873` (SRF-MALWARE-1); `H-4877` to `H-4880` (SRF-BASTION-2);
`H-4887` to `H-4889` (SRF-BASTION-3); `H-4884`, `H-4885` (SRF-OLLAMA-1); `H-4890` to `H-4893` (SRF-HOST-1); `H-4896`, `H-4897`
(SRL-PROJECTREAD-1); `H-4909` to `H-4912` (SRF-NPM-1); `H-4913` to `H-4916` (SRF-LISTS-1); `H-4918` to `H-4920` (SRF-VSX-1);
`Q-ARCH-1591`, `H-4921` to `H-4924` (SRF-DECODE-2); `H-4926` to `H-4928` (SRF-NUGET-1); `Q-COMPOSER-58`, `H-4931`, `H-4932`
(SRF-COMPOSER-1); `Q-OCI-368`, `H-4894` (SRF-EROFS-2); `H-4938` to `H-4940` (SRF-APKIDX-1); `H-4933` to `H-4936` (SRF-COPY-1);
`H-4941` to `H-4944` (SRF-HF-1); `Q-CONAN-81`, `Q-ARCH-1592`, `H-4949`, `H-4950` (SRF-CONANLINK-1); `Q-RPM-211`, `H-4945` to
`H-4948` (SRF-RPMMETA-1); `H-4951` to `H-4954` (SRF-CRAN-1); `Q-CONDA-78`, `H-4956` to `H-4958` (SRF-CONDA-1); `H-4967`,
`H-4968` (SRF-LFS-1); `Q-UI-2616` to `Q-UI-2619`, `Q-UI-2621` to `Q-UI-2623`, `H-4899` to `H-4903`, `H-4905` to `H-4908` (the
pictures of projects and repositories, whose plan is finished); `H-4959` to `H-4962` (SRF-KEEP-1); `H-4963` to `H-4966`
(SRF-PROXY-1); `H-4970` to `H-4972` (SRF-CLAIM-1); `H-4975`, `H-4976` (SRL-GEMNAMES-1); `H-4977`, `H-4978` (SRF-APKSPEC-1);
`H-4979`, `H-4980` (SRF-HFDOC-1); `H-4982` (SRL-CLILOGIN-1); `H-4984`, `H-4985` (SRF-CONDA-2); `H-4990` (SRL-OIDCEMAIL-1);
`H-4991` (SRL-THROTTLE-1); `Q-ARCH-1595`, `H-4989` (SRF-ARCHIVE-1); `H-4993` (SRL-WIKIGATE-1); `H-4994`, `H-4995` (SRF-TEXT-2);
`H-4997` (SRF-ANSBOUNDS-1); `H-4999` (SRF-TARLINK-1); `H-5004` (SRF-CONDARELATIONS-1); `H-5011` (SRL-SLOWREADS-1); `Q-ANS-180`,
`H-5006` (SRF-TARGLOBAL-1); `Q-NPM-140`, `Q-DEB-304`, `Q-APK-85`, `H-5008`, `H-5009` (SRF-TARLOCAL-1); `H-5014` (SRF-REFETCH-1,
SRL-CLAIMOWNERS-1); `Q-HELM-47` (SRF-REALPKG-1); `H-5003` (SRF-RPMZCKSAME-1); `Q-NUGET-268` (SRL-NUGETSYM-1); `Q-STOR-871`
(SRF-LONGPATH-1); `Q-SIG-543` (SRL-UPSTREAMADDR-1); `H-5043`, `Q-SIG-546` (SRL-ACTORNAMES-1); `H-5040` (SRI-AUTH-1, SRI-AUTH-2);
`H-5028` (SRL-ROWTEXT-1, SRL-TFUPLOAD-1, SRL-PYPIFORM-1, SRL-NPMVER-1, SRL-HEXMEM-1, SRI-RAWDEPLOY-1); `H-5051`
(SRL-LIMITRULES-1, SRL-LIMITVIEW-1, SRL-CLEANVIEW-1); `H-5036` (SRI-GOSUMDB-1, SRI-JWK-1, SRI-BLOBWRITE-1, SRI-SQLTEXT-1,
SRI-HASHKEY-1, SRI-COMPRESS-1); `H-5053` (SRL-READMEBIDI-1, SRL-CSP-1, SRL-TERMINAL-1); `H-5056`, `H-5057` (SRL-CURSOR-1,
SRL-SEARCHGUARD-1); `H-5069` (SRF-RPMREPO-1, SRF-BAK-2); `H-5071` (SRF-ANSROLELOOKUP-1, SRF-CONANVIRTSTEM-1, SRF-CARGOTOTAL-1);
`H-5074` (SRF-STREAMCUT-1); `H-5075` (SRF-MALJOBDB-1); `H-5076`, `H-5077` (SRF-STEMNAMES-1); `H-5078` (SRF-RPMROOTSUM-1);
`H-5079` (SRF-PROBEWAIT-1, SRF-COLLAPSETIME-1, SRF-COMPOSERTIME-1, SRF-RANGETEST-1, SRF-RPMFIFTY-1); `H-5080`
(SRF-SNIPPETSPINNER-1, SRF-HOSTROWTWICE-1, SRF-ANCHORHELP-1, SRF-FOLDCOUNT-1); `H-5072`, `H-5073` (SRF-RPMKEYFILE-1,
SRF-EXPSUBKEY-1, SRF-TESTEXPIRED-1); `H-5084` (SRF-LONGPATH-1, SRF-COPYPATH-1, SRF-NPMPATHTEXT-1); `H-5088` (SRF-VIRTDELETE-1,
SRF-TOKENCASE-1, SRF-TOKENTYPES-1, SRF-OLDKEY-1); `H-5087` (SRF-HFLISTING-1, SRF-HFTREE-1, SRF-HFBIDI-1, SRF-TRASHTEXT-1);
`H-5090` (SRF-CONDAWINDOW-1, SRF-CONDAPLACE-1, SRF-CONDASIZE-1); `H-5092` (SRF-COPYCLAIM-1); `H-5093` (SRF-EXEMPTCONFIG-1);
`H-5095` (SRF-COPYFIRSTPUBLISH-1); `H-5097` (SRF-MODELHEAVYCOUNT-1); `H-5106` (SRF-WHOAMISHARED-1, SRF-SCANZIPNESTED-1);
`H-5108` (GAP-4a); `H-5113` (SRF-REREAD-1); `H-5115` (SRF-DEBNAMEFORM-1); `H-5116` (the bundle SIGHT); `H-5119`
(SRF-FAILEDOVERINFECTED-1); `H-5122` (SRF-TFLOGINSTALE-1); `H-5123` (SRF-COPYFINDINGS-1); `H-5125` (SRF-VIRTUALCACHE502-1);
`H-5127` (SRF-BLOCKDELAY-1); `H-5130` (GAP-24); `H-5131` (GAP-15); `H-5132` (GAP-25); `H-5133` (SRF-ARRIVINGHOLD-1); `H-5134`
(GAP-33); `H-5135` (GAP-9); `H-5136` (SRF-FILESWALKON-1); `H-5137` (SRF-APICOPYUPSTREAM-1); `H-5138` (SRF-GOCOPYRECORD-1);
`H-5139` (SRF-SCANMEMPEAK-1); `H-5141` (GAP-38); `H-5143` (GAP-65); `H-5144` (SRF-COPYFETCHSIDE-1); `H-5146` (GAP-17a); `H-5147`
(SRF-PYPICOPYSIDE-1); `H-5148` (GAP-27); `H-5149` (GAP-17b); `H-5151` (GAP-29); `H-5152` (GAP-61); `H-5153` (GAP-30); `H-5154`
(GAP-19); `H-5155` (GAP-16); `H-5157` (GAP-44); `H-5158` (GAP-46); `H-5159` (SRF-STAGEDNOLENGTH-1); `H-5160` (GAP-45); `H-5161`
(GAP-62); `H-5162` (GAP-77); `H-5163` (GAP-63); `H-5164` (GAP-34); `H-5165` (GAP-58); `H-5167` (GAP-5); `H-5168` (GAP-75);
`H-5169` (GAP-42); `H-5171` (SRF-MEMBERPROBEWAIT-1); `H-5172` (SRF-READERDEADLINE-1); `H-5173` (SRF-REPOSAVELOCK-1); `H-5178`
(GAP-40); `H-5066` (reserved for FEAT-VERSION-1, a feature the owner asked for, which needs none).

## The second reading

Every Medium finding was traced again by its planner: 51 hold as reported, 7 hold differently, none falls. Two Low findings a
planner looked at as riders do not hold. The report keeps each finding as its reviewer wrote it and names these readings.

| Finding | Reading | What differs |
|---|---|---|
| SR-058 | holds differently | Worse for a .vsix: by VS Code's source three of four other spellings of extension/package.json (a missing slash, a backslash, an Info-ZIP Unicode Path field) reach the same file on every operating system, not only on a disk that ignores case (read, not run). For the other formats the report's fix, folding every name, would refuse real archives; only the members a format reads by name need the rule. ([two-readers-disagree](security-fixes/two-readers-disagree.md)) |
| SR-054 | holds differently | apkindex.go:181: the text is at most 64 MiB, so the split takes about 770 MiB, not 3 GiB. The same factor stands in entry (:199) and deps (:269). The signature can be verified before the parse. ([memory-os-formats](security-fixes/memory-os-formats.md)) |
| SR-041 | holds differently | The under-charge, the uncharged catalogue and the parallel parses hold. But a charge in PrepareFill would count nothing today: a client's fill runs in a flight without the request's ticket (wire_proxy_engine.go:61, flight.go:353, memory.go:395). The charges eight other formats make there are dead for the same reason. ([memory-os-formats](security-fixes/memory-os-formats.md)) |
| SR-040 | holds differently | Wider than reported. internal/formats/untrusted/zip.go:132-146, :410-496, and also NuGet's own reader (internal/formats/nuget/nupkg/scan.go, nupkg.go:91-111), which the report calls the correct sibling: it does not check that the directory ends where the end record begins and compares after every header was parsed. ([memory-language-and-registry-formats](security-fixes/memory-language-and-registry-formats.md)) |
| SR-044 | holds differently | It breaks earlier than reported: from 1 MiB of one field parseEntries silently returns nothing, so a gem reads back without versions; from 2 MiB of the state line every run fails as reported, and only a reindex gets past the read. ([superlinear-work](security-fixes/superlinear-work.md)) |
| SR-028 | holds differently | internal/proxy/fetch.go:811-829. 22 of 24 formats bound every document themselves (at most 256 MiB); only Terraform and generic do not, and they refuse in PrepareFill, so a high value there reaches the spool, not memory. What holds: an operator's lowered proxy.max_metadata_bytes is overruled by an Owner, and a fill reads a document whole for a cache that discards it. maxArtifactBytes above the system value is decided product behaviour (OCI, Hugging Face, Ollama store 150 GiB); the report's cap for artifacts would break those formats. ([bounds-and-validation](security-fixes/bounds-and-validation.md)) |
| SR-035 | holds differently | The arithmetic at internal/vuln/imagescan/layout.go:196-206 is as described. The status should be Confirmed, not Suspicion: a remote's fill compares no sizes, and a local push reaches it too, because References() (internal/formats/oci/manifest/manifest.go:204-235) keeps only the first size of a digest. The report's 'a local push cannot store one' is wrong. A negative config size passes as well. ([scanners](security-fixes/scanners.md)) |
| SR-099 | does not hold | Looked at, no package. An endpoint with exposure rules is read-only (internal/authz/exposure.go:475-483), so the mount is refused at its own deploy decision. The report should say it is not reachable. ([gates-on-sibling-paths](security-fixes/gates-on-sibling-paths.md)) |
| SR-241 | does not hold | Looked at, not taken. Composer applies transport-options only when its loader is built with loadOptions, and a repository builds it without (source read, not run). The report's other two keys, installation-source and default-branch, were not followed. ([two-readers-disagree](security-fixes/two-readers-disagree.md)) |

## The groups

| Group | Medium findings | Packages | File |
|---|---|---|---|
| Authentication, authorization and the HTTP edge | SR-005, SR-006, SR-007, SR-008, SR-039 | SRF-SCOPE-1, SRF-EDGE-1, SRF-CI-1, SRF-AUTH-1 | [auth-and-edge.md](security-fixes/auth-and-edge.md) |
| A read or download gate missing on a second road to the same content | SR-009, SR-013, SR-030, SR-036, SR-037, SR-038 | SRF-FILES-1, SRF-COPY-1, SRF-QUEUE-1, SRF-MALWARE-1, SRF-OCI-1, SRF-CLAIM-1 | [gates-on-sibling-paths.md](security-fixes/gates-on-sibling-paths.md) |
| The ownership or fine-grained decision missing on a second write path, and unchecked names on a write | SR-019, SR-046, SR-056, SR-047 | SRF-OWN-1, SRF-HOST-1, SRF-HF-1 | [ownership-on-second-write-paths.md](security-fixes/ownership-on-second-write-paths.md) |
| Quader and a client read the same document differently | SR-022, SR-023, SR-057, SR-058, SR-059, SR-060 | SRF-VSX-1, SRF-APKSPEC-1, SRF-CONDA-1, SRF-CONDA-2, SRF-RPMBASE-1, SRF-ARCHIVE-1, SRF-RPMZCK-1 | [two-readers-disagree.md](security-fixes/two-readers-disagree.md) |
| Decoded size and memory of foreign documents: RPM, Debian, apk, CRAN and the shared decompressors | SR-015, SR-016, SR-017, SR-018, SR-020, SR-021, SR-054, SR-041 | SRF-STREAM-1, SRF-RPMHDR-1, SRF-RPMMETA-1, SRF-MEM-1, SRF-APKIDX-1, SRF-CRAN-1 | [memory-os-formats.md](security-fixes/memory-os-formats.md) |
| Decoded size and memory of foreign documents: npm, NuGet, RubyGems, pub, Cargo, Terraform, Composer, Ollama, Hugging Face and the shared zip reader | SR-011, SR-012, SR-014, SR-040, SR-043, SR-049, SR-050, SR-051, SR-052, SR-053 | SRF-DECODE-1, SRF-DECODE-2, SRF-NUGET-1, SRF-NPM-1, SRF-HFDOC-1, SRF-OLLAMA-1, SRF-COMPOSER-1, SRF-ZIP-1 | [memory-language-and-registry-formats.md](security-fixes/memory-language-and-registry-formats.md) |
| Work that grows faster than its input, and a RubyGems index build that stops itself | SR-024, SR-025, SR-026, SR-042, SR-045, SR-055, SR-044 | SRF-ANSDOC-1, SRF-GEMSIDX-1, SRF-CONANLINK-1, SRF-LISTS-1 | [superlinear-work.md](security-fixes/superlinear-work.md) |
| Remote settings, kept credentials, stored upstream headers, and values the database refuses | SR-027, SR-028, SR-029, SR-010, SR-048, SR-061 | SRF-KEEP-1, SRF-PROXY-1, SRF-LFS-1, SRF-NUM-1, SRF-TEXT-1, SRF-TEXT-2 | [bounds-and-validation.md](security-fixes/bounds-and-validation.md) |
| The Bastion: unbounded keys, a pinned stale document, the catalogue batch read | SR-031, SR-032, SR-033 | SRF-BASTION-1, SRF-BASTION-2, SRF-BASTION-3 | [bastion.md](security-fixes/bastion.md) |
| The malware and image scanners: the zip walk and the image layout | SR-034, SR-035, SR-062 | SRF-SCAN-1, SRF-IMG-1 | [scanners.md](security-fixes/scanners.md) |

## The queue

All 49 packages of the Medium findings have landed since 2026-12-24; what the table holds are the follow-ups. Within it a free
slot takes the first package of this order whose column "After" is met (four builders at most, rules.md rule 10). The order puts
first what an anonymous or any signed-in caller reaches, what takes down a replica or stops a job of the whole installation, and
what other packages build on; inside that it follows the planners' orders. On 2026-12-24 the owner released every preview that
waited ("Alles freigegeben") and asked for the findings to be solved faster. Since 2026-12-25 no package that closes a finding
is left, and a free slot takes a follow-up of this table, one that mends a defect people meet today first. Small packages of one
kind go to one builder as a [bundle](#in-work), a commit for each and one gate for all. [In work](#in-work) stands what is built
and waits for its chain, and what is not finished. By the owner's word of 2026-12-25 every row is built, what was found on the
way included, before anything else starts; the bundles, the decided packages and their order stand [below the
table](#the-order-of-the-follow-ups).

| # | Package | What is fixed | Findings | Riders | Size | After |
|---|---|---|---|---|---|---|
| 49k | [SRF-BOUNDSENTENCE-1](security-fixes/follow-ups.md) | A download refused at a limit of Quader's own names the limit and says who can raise it, if anyone | reported by SRF-PUBWALK-1's builder, by a run; decided on 2026-12-24 | | M |  |
| 50 | SRF-PANIC-1 | A defect in one item's work ends that item only, in every job of the worker | reported by SR-003-004's builder | | M |  |
| 53 | SRF-GROUPUI-1 | The member picker of a group does not offer the local administrator, and a leftover membership of it can be removed | reported by SR-001's builder | | S |  |
| 56 | SRF-BAKUI-1 | The list of stored backups shows which are signed and which are refused | reported by SR-002's builder | | S |  |
| 58 | SRF-CIGRANT-1 | The inline grants of a CI mapping are validated before their path patterns are judged | reported by SRF-SCOPE-1's builder | | S |  |
| 59 | SRF-EXPLAIN-1 | The explanation of a project's CI mapping reads its inline grants with their project | reported by SRF-SCOPE-1's builder, from reading only | | S |  |
| 60 | SRF-COMPANION-1 | A copy that adds only a provenance or metadata file to a PyPI file or a gem the target holds records it with that file | H-4810, reported by SRF-OWN-1's builder, from reading only | | S |  |
| 61 | SRF-MEM-2 | What a mirror or a discovery reads counts against the replica's memory, and a Helm index is charged what its read takes | H-4815 (what SR-041's fix leaves), reported by SRF-MEM-1's and SRF-CRAN-1's builders | | M |  |
| 62 | SRF-BUSYTEXT-1 | The download queue says in a sentence of its own that a download waited for memory | reported by SRF-MEM-1's builder | | S |  |
| 64 | SRF-GEMSMEM-1 | Building the index of a RubyGems repository with millions of versions stays within the worker's memory | H-4841, reported by SRF-GEMSIDX-1's builder | | M |  |
| 65 | SRF-ANSMEM-1 | What the documentation of an Ansible collection takes in memory counts against the replica's memory | H-4836, reported by SRF-ANSDOC-1's builder | | S |  |
| 68 | SRF-FILEWHY-1 | The file browser tells a repository's manager why a listed file is not served | reported by SRF-FILES-1's builder | | S |  |
| 69 | SRF-FILESDOCS-1 | The stored upstream documents of every format follow an endpoint's exposure rules under the raw files view | reported by SRF-FILES-1's builder, not examined | | M |  |
| 70 | SRF-QUEUETABS-1 | A reader of an unlisted remote by its level no longer sees the tabs Upstream and Downloads | reported by SRF-QUEUE-1's builder | | S |  |
| 71 | SRF-REQNAME-1 | Asking for a blocked version no longer asks the upstream about a package you may not read | H-4859, reported by SRF-QUEUE-1's builder | | S |  |
| 75 | SRF-PARSECHARGE-1 | A manifest or model list of very many small values counts against the memory with what it takes | H-4883, reported by SRF-OLLAMA-1's builder, measured | | S |  |
| 76 | SRF-OLLREFS-1 | One pushed model list can no longer write hundreds of thousands of rows in one transaction | H-4882, reported by SRF-OLLAMA-1's builder | | S |  |
| 77 | SRF-OLLKEY-1 | A model a remote refuses for the size of a small file names the setting that bounds it | reported by SRF-OLLAMA-1's builder | | S |  |
| 78 | SRF-AUDITCOUNT-1 | The other tests that count all audit events no longer fail when a refusal is written late | reported by the builder who mended the test of a new repository's defaults on 2026-12-24, from reading only | | S |  |
| 79 | SRF-OWNERHINT-1 | The project settings no longer announce the Owners to a reader who is not shown them | reported by SRL-PROJECTREAD-1's builder | | S |  |
| 80 | SRF-ACTIONPIN-1 | The pin of the GitHub Action `aquasecurity/trivy-action` gets updates again | reported by SRL-RENOVATE-1's builder, by a run | | S |  |
| 81 | SRF-NUGETMIRROR-1 | A mirror of a NuGet feed reads the feed's catalog and search answers entry by entry within a bound | H-4925, reported by SRF-NUGET-1's builder | | S |  |
| 82 | SRF-COMPOSERLOCAL-1 | A local Composer repository's part of a virtual repository's document has a bound of its own | H-4930, reported by SRF-COMPOSER-1's builder | | S |  |
| 83 | SRF-FILLCHARGE-1 | What a remote's fetch hands on after it read a document, and the document itself, count against the memory | H-1730 (a part), reported by SRF-DECODE-2's, SRF-CRAN-1's and SRF-HFDOC-1's builders | | M |  |
| 84 | SRF-ANSROLES-1 | Every reader of an Ansible role document counts what it reads, and a refusal names Quader's bound | SR-218 (the rest), reported by SRF-LISTS-1's builder | | S |  |
| 85 | SRF-PYPIURLMAP-1 | One PyPI page can no longer write hundreds of thousands of rows, one statement each | SR-109 (the rest), reported by SRF-LISTS-1's builder, derived | | S |  |
| 87 | SRF-BOUNDKEYS-1 | A download refused for the size of one entry or the depth of a document says that it was Quader's bound | H-4538 (a part), reported by SRF-COMPOSER-1's, SRF-DECODE-2's and SRF-APKIDX-1's builders | | S | SRF-BOUNDSENTENCE-1 |
| 88 | SRF-CATWORDING-1 | The upstream catalogue names the bound that was passed, not always the size of a document | reported by SRF-COMPOSER-1's builder | | S |  |
| 90 | SRF-COPYSCAN-1 | A copy straight after an upload asks for the malware scan it waits for | reported by SRF-COPY-1's builder | | S |  |
| 91 | SRF-COPYBATCH-1 | A copy of thousands of files takes a fraction of the time | reported by SRF-COPY-1's builder, measured | | M |  |
| 92 | SRF-COPYBLOB-1 | A copy no longer takes a file whose stored bytes a download would refuse as unusable | reported by SRF-COPY-1's builder | | S |  |
| 93 | SRF-COPYNAME-1 | A copy's message never names a path that the source keeps from the caller | reported by SRF-COPY-1's builder, from reading only | | S |  |
| 97 | SRF-APKLEDGER-1 | The Alpine tests record memory charges with the shared ledger | seen at the landing of SRF-APKIDX-1 | | S |  |
| 99 | SRF-CRANMANUAL-1 | The manual says why a virtual CRAN repository can answer `PACKAGES.rds` with a 502 | reported by SRF-CRAN-1's builder | | S |  |
| 100 | SRF-HEADSTAGE-1 | The connection test says that an upstream's answer had a head above Quader's bound | reported by SRF-PROXY-1's builder, from reading only | | S |  |
| 102 | SRF-APKSTAGE-1 | The connection test of an apk remote says why Quader refuses an index that apk could read | reported by SRF-APKSPEC-1's builder | | S |  |
| 103 | SRF-REFUSEDDOC-1 | The tab Downloads tells a document or an archive Quader refuses by its own rule from one that is broken | reported by SRF-APKSPEC-1's, SRF-RPMBASE-1's and SRF-TARLINK-1's builders; decided on 2026-12-25 | | S | SRF-BOUNDSENTENCE-1 |
| 104 | SRF-GEMPATHUI-1 | The upload dialog reads a gem's file name by the server's rule | reported by SRL-GEMNAMES-1's builder | | S |  |
| 109 | SRF-READMEAUTH-1 | A link in a README can no longer start the connect of an account or a new sign-in on Quader itself | H-4983, reported by SRL-CONNECT-1's builder, by a run | | S |  |
| 111 | SRF-RPMSTAGE-1 | The connection test of an RPM remote no longer passes where the package list sends dnf to another server | H-4986 (a part), reported by SRF-RPMBASE-1's builder | | S |  |
| 112 | SRF-TWINNAMES-1 | The signature check of an Ansible collection reads its two documents by their exact names, and npm refuses a second `package.json.` with a trailing dot | reported by SRF-ARCHIVE-1's builder | | S |  |
| 113 | SRF-IPV6FOLD-1 | A client that changes its address inside one IPv6 network can no longer fill the audit trail with refused CI exchanges | reported by SRL-THROTTLE-1's builder, from reading only | | S |  |
| 115 | SRF-EXPLAINEP-1 | Explain access tells no more about an exposed repository than the endpoint it is asked on shows | H-4992, reported by SRL-EXPLAINHIDDEN-1's builder | | S |  |
| 117 | SRF-LONGTEXT-1 | A PyPI or RubyGems package with a very long summary, licence list or Requires-Python can be stored | reported by SRF-TEXT-2's builder, from reading only | | S |  |
| 118 | SRF-TEXT-3 | The writers SRF-TEXT-2 did not reach no longer fail on a text or a number the database refuses | H-4805 (a part), reported by SRF-TEXT-2's builder, from reading only | | S |  |
| 121 | SRF-DECODERCHARGE-1 | What the decoder of a CRAN or Conan archive, a `.deb` member or a compressed index takes counts against the replica's memory | reported by SRF-CONDAZSTD-1's builder, from reading only; decided on 2026-12-25 | | M | SRF-READCHARGE-1, SRF-RATIOSLACK-1 |
| 128 | SRF-PUBENTRIES-1 | A pub package with more than 10,000 files can be published and cached | found while SRF-PUBWALK-1 was decided; no real archive is hit | | S |  |
| 136 | SRF-GEMHYPHEN-1 | A gem version that the registry lists with a hyphen can be fetched through a remote | found while SRF-GEMPLATFORM-1 was decided, by a run; decided on 2026-12-25 | | S |  |
| 140 | SRF-SCANSEED-1 | The render seeds' images name their layers, so the scan reads them | reported by SRF-EROFS-2's builder | | S |  |
| 141 | SRF-SCANREASON-1 | A failed vulnerability scan says its reason on the image's page, and one past its last attempt no longer says that it is tried again | reported by SRF-EROFS-2's builder | | S |  |
| 143 | SRF-GONELOG-1 | A request whose client has left is no longer logged as an internal error | reported by SRF-RPMZCKSAME-1's builder, seen in a run | | S |  |
| 144 | SRF-REFUSALKIND-1 | A file that Quader's own reader refused is remembered and named as Quader's refusal in every format | reported by SRF-REFETCH-1's builder, from reading only; decided on 2026-12-25 | | M | SRF-BOUNDSENTENCE-1 |
| 149 | SRF-UNREADPAGE-1 | A version's page says that Quader could not read the file a remote stored | found while SRF-NPMREMOTELINK-1 was decided | | S |  |
| 150 | SRF-MANAGEASK-1 | Reading a page, a list or a search no longer writes a refused right to manage into the audit log | reported by SRL-CLAIMOWNERS-1's and SRF-ADDRAUDIT-1's builders, one read measured, the others read | | M |  |
| 151 | SRF-NAMESWHY-1 | The section Names says why it is read-only when a manager's rights could not be read | reported by SRL-CLAIMOWNERS-1's builder | | S |  |
| 152 | SRF-RPMNOLIST-1 | A virtual RPM repository says so when a member's root names no package list Quader reads | found while SRF-RPMPRIMARYDB-1 was decided, by a run | | S |  |
| 154 | SRF-LAYERWORDS-1 | Three older passages state tools' behaviour per layer shape and are reworded as Quader's own rule | found at the landing of SRF-EROFS-2 | | S |  |
| 155 | SRF-TESTCOST-1 | Every section of the page on what tests cost has a number of its own | reported by SRF-NPMDOT-1's builder | | S |  |
| 156 | SRF-TESTCLOCK-1 | No test turns red because of the day it runs on | found on 2026-12-24, when a test of conda did | | S |  |
| 158 | SRF-LIMITPLACE-1 | The limits' operations tell a hidden repository from a missing one to nobody who may not know it | reported by SRL-REPOFILTER-1's builder, from reading only | | S |  |
| 160 | SRF-FIRSTREFUSAL-1 | The first download of a file Quader refuses tells its reason too, instead of breaking off | reported by SRF-CONDAINFO-1's builder, by a run; decided on 2026-12-25 | | M |  |
| 162 | SRF-NPMVIRTUAL-1 | An install of the npm packages SRF-NPMDOT-1 reads through a virtual repository is shown by a test | found at the landing of SRF-NPMDOT-1 | | S |  |
| 164 | SRF-AUDITTRIGGER-1 | The test helper that makes the audit trail refuse an event lifts its trigger without a deadlock | seen in the gate of chain 14, once | | S |  |
| 165 | SRF-SUGGESTTEXT-1 | The API's description of the search suggestions says what a request costs | reported by SRL-SUGGEST-1's builder | | S |  |
| 167 | SRF-SCHEMEWORDS-1 | A signature past a limit or of an unknown version no longer reads "Scheme not supported" | found while SRF-GEMSHA1-1 was decided, from reading | | S |  |
| 168 | SRF-BOUNDWHO-1 | Every limit of Quader's a failed download names says who can raise it, and a size reads as a size | found while SRF-BOUNDSENTENCE-1 was decided, from reading | | S | SRF-BOUNDSENTENCE-1 |
| 171 | SRF-RATIOSLACK-1 | The allowance beside the ratio of a whole archive is measured for archives and not for one entry | found while SRF-RATIO-1 was decided, by a run; decided on 2026-12-25 | | M | SRF-READCHARGE-1 |
| 172 | SRF-RATIOPASSED-1 | What a reader passes over in an archive is held to the ratio too | found while SRF-RATIO-1 was decided, by a run and from reading; decided on 2026-12-25 | | M | SRF-READCHARGE-1 |
| 174 | SRF-IMAGEWITHHELD-1 | A layer of an image's tag that waits for a decision is not shown by its digest while another tag is delivered | H-5032, reported by SRL-FINDS-1's builder; decided on 2026-12-25 | | M |  |
| 180 | SRF-MOVETEXT-1 | The API's description of a move says what holds since the trash can exists | reported by SRL-FILEJOBS-1's builder | | S |  |
| 182 | SRF-AGENTHEAD-1 | The assistant's error says in its headline that the model endpoint failed | reported by SRL-AGENT-1's builder | | S |  |
| 183 | SRF-AGENTPANEL-1 | An error in the assistant's panel stays inside its card, and the panel has no scrollbar across | reported by SRL-AGENT-1's builder | | S |  |
| 184 | SRF-AGENTTEST-1 | The connection test of the model endpoint says why a request failed | reported by SRL-AGENT-1's builder | | S |  |
| 185 | SRF-AGENTTOKENS-1 | What a question to the assistant used is counted also when the browser leaves in the middle of the answer | reported by SRL-AGENT-1's builder, from reading only | | S |  |
| 187 | SRF-CLEANFULL-1 | A cleanup that is refused because its queue is full says so in the headline | reported by SRL-CLEANQUEUE-1's builder | | S |  |
| 188 | SRF-CLEANLOCK-1 | The end of a cleanup run and a new run of the same rule take their locks in one order | reported by SRL-CLEANQUEUE-1's builder, from reading only | | S |  |
| 189 | SRF-CLEANHEAD-1 | On a narrow screen the page of a cleanup rule and a repository's list of rules show each column heading beside what it belongs to | reported by SRL-CLEANQUEUE-1's builder, seen in the renders; the list in those of SRL-CLEANVIEW-1 | | S |  |
| 190 | SRF-STUBRACE-1 | The test of a tar above the scanner's file limit reads its stub's record under the stub's lock | reported by SRL-SNIPPET-1's builder, by a run | | S |  |
| 191 | SRF-CONTRACTRULE-1 | The written rule on a change of the format contract says what is done | reported by SRL-SNIPPET-1's builder | | S |  |
| 193 | SRF-BASCHECKFORM-1 | A Bastion refuses passwords within a minute after they are switched off at the main installation | found while SRF-BASTIONCOUNT-1 was decided, and reported by its builder, from reading only; decided on 2026-12-25 | | S |  |
| 194 | SRF-AGENTHELD-1 | What Quader's own tools and the documentation search put into one turn of the assistant is bounded for the turn | found while SRF-AGENTEVENT-1 was decided, by runs; decided on 2026-12-25 | | S |  |
| 195 | SRF-AGENTHISTORY-1 | A conversation with the assistant goes on after an answer that asked for more than 32 tools at once | found while SRF-AGENTEVENT-1 was decided, from reading only; decided on 2026-12-25 | | S |  |
| 196 | SRF-AGENTNULL-1 | An answer of a model endpoint that carries an empty error member does not end the turn | reported by SRF-AGENTEVENT-1's builder, from reading only | | S |  |
| 198 | SRF-LONGNAME-1 | The pages and the dependents of a package reach names above 256 characters | found while SRF-CLAIMLEN-1 was decided, from reading only | | S |  |
| 199 | SRF-MAVENPREFIX-1 | A refusal of the Maven layout says once that the path is outside the layout | found while SRF-CLAIMLEN-1 was decided, by a run | | S |  |
| 201 | SRF-THROTTLEREPEAT-1 | The main installation's throttle of failed credentials counts what is a try, as a Bastion's does | found while SRF-BASTIONREPEAT-1 was decided, from reading only; decided on 2026-12-25 | | S–M |  |
| 202 | SRF-KEYTEXT-1 | No text a client chooses ends in an internal error because an index of the database does not take it | found while SRF-LONGPATH-1 was decided, not traced | | M |  |
| 203 | SRF-FIELDBOUND-1 | The last two search fields hold a text at the server's bound, and a refused search text is said in the reader's language | reported by SRL-LISTTEXT-1's builder | | S |  |
| 204 | SRF-SIGNERNAME-1 | The name of a gem's signer shows its domain in words | seen in the renders of SRF-GEMSHA1-1 | | S |  |
| 205 | SRF-STOREGRACE-1 | The integration tests' stack stops its object store without waiting for a kill | reported by the builder of the teardown's fix, seen in runs | | S |  |
| 206 | SRF-LONGTITLE-1 | The page of a package with a very long name shows its breadcrumb and its title in a bounded space | reported by SRF-CLAIMLEN-1's builder, seen in a render | | S |  |
| 207 | SRF-CHECKSUMNAME-1 | A file whose name has the full 255 bytes gets its checksum file too | reported by SRF-CLAIMLEN-1's builder | | S |  |
| 208 | SRF-CONANWAIT-1 | A Conan client that a Bastion's timeout refuses at its login says so soon instead of waiting without a word | reported by SRF-BASTIONREPEAT-1's builder, seen in a run; decided on 2026-12-25 | | S |  |
| 209 | SRF-ADDRSTORED-1 | A file keeps with it whether the address it was fetched from was public then, so a copy or a changed upstream tells nobody more | H-5042, reported by SRL-UPSTREAMADDR-1's builder; decided on 2026-12-25 | | M |  |
| 210 | SRF-ADDRSHARED-1 | Who is told a remote's upstream is asked in one function everywhere | reported by SRL-UPSTREAMADDR-1's builder | | S |  |
| 211 | SRF-ORIGINLINE-1 | The line that says where a file came from breaks before its separator on a narrow screen | seen in the renders of SRL-UPSTREAMADDR-1 | | S |  |
| 212 | SRF-JOURNALBYTES-1 | The removal of a very large version is written to the journal whatever characters its file names hold | reported by SRF-LONGPATH-1's builder, from reading only | | S |  |
| 213 | SRF-LISTEDPATH-1 | A Debian or RPM remote bounds a listed file's directory and name together | reported by SRF-LONGPATH-1's builder, from reading only | | S |  |
| 214 | SRF-ANSNAMELEN-1 | Looking up an Ansible role or collection by a very long owner or name answers not found | reported by SRF-LONGPATH-1's builder, from reading only | | S |  |
| 216 | SRF-KEYBLANK-1 | A property key holds no character that a font draws as nothing | H-5044 (a part), reported by SRL-FILEDETAIL-1's builder; decided on 2026-12-25 | | M |  |
| 217 | SRF-SETSTEXT-1 | The API's description of a repository's property sets says what a virtual repository answers | reported by SRL-FILEDETAIL-1's builder | | S |  |
| 218 | SRF-VALUEBIDI-1 | A property's value is shown in the order of its characters | reported by SRL-FILEDETAIL-1's builder; decided on 2026-12-25 | | S |  |
| 219 | SRF-KEYLENGTH-1 | The property editor counts a key's length as the server does | reported by SRL-FILEDETAIL-1's builder | | S |  |
| 220 | SRF-NAMESPACELIST-1 | The page of a namespace shows how many names first publishes claimed under it, instead of listing each | reported by SRL-AUTOCLAIM-1's builder | | S |  |
| 225 | SRF-APPLIESCUT-1 | The field "Applies" of a name claim shows its whole text on a narrow screen | seen in the renders of SRL-AUTOCLAIM-1 | | S |  |
| 226 | SRF-BLOCKREASON-1 | The written reason of a signer's block is told to people of the company only | reported by SRL-ACTORNAMES-1's builder; decided on 2026-12-25 | | S | SRF-ADDRSTORED-1 |
| 229 | SRF-ANCHORTEXT-1 | The refusal of a repositories template says that the fixed text must stand in the same part as the claim | reported by SRL-CITEMPLATE-1's builder | | S |  |
| 231 | SRF-GITLABIF-1 | A pinned branch with a double quote in its name gives a GitLab snippet that GitLab reads as meant | believed by SRL-CITEMPLATE-1's builder, not tested | | S |  |
| 232 | SRF-CODECOMMENT-1 | A comment after a quoted value in a snippet has the colour of a comment | seen in the renders of SRL-CITEMPLATE-1 | | S |  |
| 233 | SRF-RSAKEYGAP-1 | The security pages list the RSA security key of the local administrator as a gap with a number of its own | reported by SRL-CRYPTODOC-1's builder | | S |  |
| 234 | SRF-ATTESTTEXT-1 | The npm specification says what the served address of a version's attestations is | reported by SRL-NPMVER-1's builder, from reading only | | S |  |
| 235 | SRF-FILESTEXT-1 | The security page on file transfer says which formats take a deploy through `/files/` | reported by SRI-RAWDEPLOY-1's builder, from reading only | | S |  |
| 237 | SRF-FORMBOUND-1 | A pub or a RubyGems upload past its bound is answered `413` wherever in the form the bound falls | reported by SRL-FORMS-1's builder, from reading only | | S |  |
| 239 | SRF-READCHARGE-1 | What a format keeps in memory while it reads an archive counts against the replica's memory | reported by SRF-PYENTRIES-1's builder | | S–M |  |
| 240 | SRF-NOFACTS-1 | The page of a version Quader could not read says so | reported by SRF-PYENTRIES-1's builder | | S |  |
| 250 | SRF-RULEDESC-1 | The field for the description of an instance-wide cleanup rule says who reads it | reported by SRL-CLEANVIEW-1's builder | | S |  |
| 252 | SRF-MAVENENTRIES-1 | The version page of a very large JAR shows its Java version, and R-MVN-010 says that a remote is affected too | found by SRF-ENTRIES-3's builder, by a count of files the build host holds | | S | SRF-ENTRIESMEASURE-1 |
| 253 | SRF-RSAMAX-1 | Every RSA key an administrator enters has an upper bound of 8,192 bits | found by SRI-JWK-1's builder, from reading only | | S |  |
| 255 | SRF-HEXDOCS-1 | Four places say what Quader does with a file it refuses to read, in Quader's own terms: three on a key written twice in a Hex package's metadata, one in the plan | found by the lander of chain 23, by a search | | S |  |
| 258 | SRF-MANUALSPLIT-1 | The manual's pages on permissions and on sign-in can take another sentence | reported by SRL-GROUPGUARD-1's builder | | S |  |
| 260 | SRF-REPOCOUNT-1 | A project holds a bounded number of repositories | reported by SRI-ACCOUNTS-1's builder; [permissions.md](../../security/permissions.md) says that they are not counted; decided on 2026-12-25 | | S |  |
| 261 | SRF-NUGETCOPYCHECK-1 | A NuGet package copied out of a remote is held to every rule of a push | reported by SRL-NUGETDEPS-1's builder, from reading only | | S |  |
| 262 | SRF-NPMREPOURL-1 | npm reads the address of a package's repository by its member's exact name | reported by SRL-JSONMEMBERS-1's builder, from reading only | | S |  |
| 263 | SRF-SHOTKEYAGE-1 | A docs shot does not depend on when the render instance created a key | the gate of chain 24, on 2026-12-25 | | S |  |
| 265 | SRF-WEBKITSTYLE-1 | Safari loses no style of the interface to the page's policy | reported by SRL-CSP-1's builder; older than that package | | S |  |
| 267 | SRF-DRAFTMARKED-1 | The forms that already asked for a recent sign-in keep their entries across it too | reported by SRL-RECENTSET-1's builder | | S |  |
| 268 | SRF-HELMINDEXDROP-1 | An index no statement uses any more is dropped | reported by SRL-HELMFILL-1's builder | | S |  |
| 269 | SRF-TLSALERT-1 | A certificate the other side refuses is named as the cause where Quader tests or reports a connection | reported by SRI-OUTBOUND-1's builder, from reading only | | S |  |
| 270 | SRF-PROXYALERT-1 | A failed download says that the outbound proxy ended the TLS connection, not the upstream | reported by SRI-OUTBOUND-1's builder | | S |  |
| 278 | SRF-RPMDESCRIBE-1 | The page of an RPM version reads of a package's entry only what it shows | found while SRF-RPMSELFREAD-1 was decided, from reading only; decided on 2026-12-25 | | S |  |
| 286 | SRF-VERDICTKEEP-1 | The pages say that the verdict on a file lasts as long as Quader holds the file | reported by SRF-STREAMCUT-1's builder; decided on 2026-12-25 | | S |  |
| 291 | SRF-INDEXSUM-TRACE-1 | Whether the index of a local repository of any other format can pass the bounds of Quader's own readers | found while SRF-RPMROOTSUM-1 was decided, from reading only | | S |  |
| 292 | SRF-DEBBUILDMEM-1 | Building an index of a large local Debian repository stays within the worker's memory | found while SRF-DEBROOTSUM-1 was decided, from reading only; decided on 2026-12-25 | | M |  |
| 293 | SRF-VIRTSHARED-1 | The members of a virtual RPM repository's folder, taken together, are held to the bounds of its merge | the gap H-5068, which SRF-RPMROOTSUM-1 left; decided on 2026-12-25 | | M | SRF-RPMBUILDSTREAM-1 |
| 294 | SRF-RPMPRECOMMIT-1 | First uploads into one local RPM repository no longer wait for each other's whole transactions | read by the development agent after SRF-RPMFIFTY-1's report | | M |  |
| 299 | SRF-KEYFIELDMONO-1 | The field for a remote's upstream keys shows the lines of a key as they are | seen in the renders of SRF-RPMKEYSAVE-1 | | S |  |
| 300 | SRF-ROWERRORSTAYS-1 | The refusal of a further host or a custom header goes when its row is removed | reported by SRF-HOSTROWTWICE-1's builder, from reading only | | S |  |
| 301 | SRF-HEADERNAMETEXT-1 | The refusal of a custom header's name says what a header name may hold | reported by SRF-HOSTROWTWICE-1's builder | | S |  |
| 302 | SRF-RPMBUILDSTREAM-1 | Building the lists of a large local RPM folder stays within the worker's memory | the gap H-4017 | | M | SRF-DEBBUILDMEM-1 |
| 308 | SRF-ROLERULES-1 | An Ansible remote that allows some roles only asks its upstream for no other | the gap H-5070 | | M |  |
| 318 | SRF-APKDIRCOUNT-1 | The state of an Alpine directory takes its number of packages from its row | found while SRF-APKROOTSUM-1 was decided, and by its builder | | S |  |
| 319 | SRF-APKSTOREDOF-1 | A virtual Alpine repository reads of a remote's stored files only what it needs | reported by SRF-APKROOTSUM-1's builder, from reading only | | S |  |
| 321 | SRF-APKRESTORERACE-1 | A restore into an Alpine directory that another write fills in the same moment says which files it left out | reported by SRF-APKROOTSUM-1's builder, from reading only | | S |  |
| 323 | SRF-CONDANAMESBOUND-1 | The names of a Conda subdirectory that a caller's filter holds are bounded | reported by SRF-CONDARENDER-1's builder, from reading only | | S |  |
| 324 | SRF-CONDADEPTH-1 | A Conda package whose index document is nested too deeply is refused at the upload | reported by SRF-CONDARENDER-1's builder, from reading only | | S |  |
| 326 | SRF-ROWSINTX-1 | No format answers a client while it holds a database connection for the rows | reported by SRF-CONDARENDER-1's builder, not traced | | S |  |
| 327 | SRF-FULLWORDS-1 | The upload and copy dialogs say in the reader's language that an Alpine directory or a Conda package's list is full | reported by SRF-CONDARENDER-1's builder, from reading only | | S |  |
| 328 | SRF-PATHWORDS-1 | The refusal of a path says which rule the path breaks | reported by the builder of SRF-LONGPATH-1's last step | | S |  |
| 329 | SRF-COPYREFUSALWORDS-1 | A copy's refusal says which rule refused the file, and where | found while the unread files were decided, and by SRF-DEBROOTSUM-1's builder | | S |  |
| 330 | SRF-CUTREPEAT-1 | The lists an endpoint with rules cuts from an RPM folder are not built again at every request after a failure | found while SRF-RPMROOTSUM-1 was decided, not traced | | S |  |
| 331 | SRF-RPMVIRTREMOTE-1 | A remote takes the lists of another installation's virtual RPM repository as that one writes them | found while SRF-RPMROOTSUM-1 was decided, from reading only | | S |  |
| 333 | SRF-DEBFAILNAME-1 | A member that a virtual Debian repository cannot read is named in the suite's state | found while SRF-DEBROOTSUM-1 was decided, and by its builder | | S |  |
| 334 | SRF-DEBFINDCONTROL-1 | A search in Debian repositories does not read every file's whole control text | found while SRF-DEBROOTSUM-1 was decided, and by its builder | | S |  |
| 335 | SRF-DEBTRASHCOORD-1 | A Debian file restored from the trash can after a reindex is listed again where it stood | reported by SRF-DEBROOTSUM-1's builder, from reading only | | S |  |
| 336 | SRF-DEBREMOVELOCK-1 | The removal of Debian files reads their places under the lock it writes them with | reported by SRF-DEBROOTSUM-1's builder, from reading only | | S |  |
| 337 | SRF-DEBREMOTEFIELDS-1 | A copy out of a Debian remote says that a package's control data has more fields than a local repository takes | reported by SRF-DEBROOTSUM-1's builder, from reading only | | S |  |
| 338 | SRF-DEBTESTWRONGKEY-1 | The connection test of a Debian remote finds a valid key that is not the upstream's | reported by SRF-TESTEXPIRED-1's builder | | S |  |
| 340 | SRF-DEBUNREADVER-1 | A Debian file that a remote stored unread and unlisted has a version | found while SRF-GEMUNREAD-1 was decided, from reading only | | S |  |
| 341 | SRF-PUBUNREAD-1 | A pub archive that a remote stored unread and unlisted has a version and the mark of an unread file | found while SRF-GEMUNREAD-1 was decided, from reading only | | S |  |
| 342 | SRF-PYPIDEADLINE-1 | A Python file whose read ran out of time is read again, not marked as unreadable | found while SRF-REREAD-1 was decided, from reading only | | S |  |
| 343 | SRF-GENERIC502ROW-1 | The tab Downloads lists a failure that a generic remote answers itself | found while SRF-REFUSALKIND-1 was decided, from reading only | | S | SRF-REFUSALKIND-1 |
| 344 | SRF-CATALOGUECANON-1 | The upstream catalogue finds a stored version, and the verdict on it, whatever its spelling | found while SRF-MATCHCANON-1 was decided, and reported by SRF-PUBCANON-1's builder, from reading only | | S |  |
| 345 | SRF-TESTOFFERKEY-1 | The connection test offers the current key Quader ships when the form's key has expired | reported by SRF-TESTEXPIRED-1's builder | | S |  |
| 346 | SRF-CONNTESTTEXT-1 | The API's text on the connection test names every format's reasons at the stage Signature | reported by the builder of SRF-RPMKEYSAVE-1 | | S |  |
| 347 | SRF-CONANRATIOWORDS-1 | The text of `conan_invalid_archive` names the archive's ratio, not one member's | reported by SRF-RATIO-2's builder | | S |  |
| 348 | SRF-TFDOCSFILL-1 | What the first download of a Terraform provider through a remote fetches beside it is meant and bounded | seen in a run of SRF-TFPROVIDERZIP-1's builder | | S |  |
| 349 | SRF-CACHEBUDGETS-1 | Every cache that the memory guard counts stands in the caches' budgets and in the chart's check | found while SRF-FORMATCACHE-1 was decided, from reading only | | S |  |
| 350 | SRF-AGENTREPLYSIZE-1 | A long answer of the assistant can always be sent back with the next question | found while SRF-AGENTHELD-1 was decided, not traced | | S | SRF-AGENTHELD-1 |
| 351 | SRF-COUNTTARGZ-1 | `untrusted.CountTarGz`, which only tests call, is gone | found while SRF-RATIOSLACK-1 was decided | | S |  |
| 352 | SRF-GOSUMPROOFS-1 | A Go remote keeps the public checksum database's proofs, so a site without internet gets the toolchain | found while SRF-TOOLCHAINLOCAL-1 was decided | | L | its decision |
| 353 | SRF-HEXSENTENCE-1 | A refused Hex package's reason is written as two sentences | a remark of a builder | | S |  |
| 354 | SRF-ROLEDASH-1 | An Ansible role whose name starts with a dash stands quoted in its install command | reported by SRL-SNIPPET-1's builder | | S |  |
| 355 | SRF-LOGINSTAMP-1 | The three statements of a command-line login take one clock | reported by SRL-CLILOGIN-1's builder | | S |  |
| 356 | SRF-TFRELEASECHECK-1 | The Terraform provider sets whether Quader looks for a newer release | reported by FEAT-VERSION-1's builder | | S |  |
| 357 | SRF-FILLCHECKLIST-1 | The checklist for a new format says what a remote checks in a document it passes on | reported by SRF-CONDA-2's builder | | S |  |
| 358 | SRF-HFMANUAL-1 | The manual's Hugging Face page holds three statements again that its word limit cost it | a remark of a lander | | S |  |
| 359 | SRF-WIKICOMMENT-1 | A test's comment states the rule that holds | a remark of a builder | | S |  |
| 360 | SRF-OCISLEEPS-1 | The tests of the OCI remotes wait for a state, not for a time | reported by SRF-RANGETEST-1's builder | | S |  |
| 361 | SRF-PLANWIDER-1 | Every caller of the virtual repositories' plan means the remote it is asked about | a remark of a review | | S |  |
| 362 | SRF-RENOVATEPRS-1 | The dependency pull requests #69, #72 and #73 are landed or closed | open since before 2026-12-25 | | S |  |
| 363 | SRF-BUILDKITPIN-1 | The release builds with a pinned BuildKit | found while SRF-NGBUILDSEGV-1 was decided | | S |  |
| 364 | SRF-IMAGEGOPROCS-1 | The image build's Go stages take a bounded number of workers | found while SRF-NGBUILDSEGV-1 was decided | | S |  |
| 365 | SRF-WEBAUDIT-1 | What the install of the web workspace reports of its packages is read | found while SRF-NGBUILDSEGV-1 was decided | | S |  |
| 366 | SRF-NPMALLOWSCRIPTS-1 | Every install script of the web workspace's packages is allowed by name or does not run | found while SRF-NGBUILDSEGV-1 was decided | | S |  |
| 367 | SRF-DOCSIMAGESCAN-1 | The scan that holds a release back covers the three images of the documentation too | reported by SRF-SCOUTRETRY-1's builder | | S |  |
| 368 | SRF-CHARTFETCHDEPTH-1 | The job that publishes the charts fetches no more of the history than it needs | reported by SRF-SCOUTRETRY-1's builder | | S |  |
| 369 | SRF-SCOUTTOKEN-1 | The job of the image report signs in with a token that only reads | reported by SRF-SCOUTRETRY-1's builder | | S |  |
| 370 | SRF-BUILDRERUNTAGS-1 | Running the image build of a release again does not move its tags to other images | reported by SRF-SCOUTRETRY-1's builder | | S |  |
| 371 | SRF-HELMSETUPTIMEOUT-1 | The step that installs Helm in the chart's job ends after a bounded time | reported by SRF-SCOUTRETRY-1's builder | | S |  |
| 372 | SRF-NIGHTTRACE-1 | The browser trace a failed journey uploads does not record the sign-in | reported by SRF-NIGHTTOKEN-1's builder, and seen in a trace on 2026-12-26 | | S |  |
| 373 | SRF-ARTIFACTFILES-1 | Two more files the end-to-end jobs upload are left out or shown to be harmless | reported by SRF-NIGHTTOKEN-1's builder | | S |  |
| 376 | SRF-GOPUBLISHLINE-1 | The answer to a Go publish counts the folders it left out and names the first of them | reported by SRF-TOOLCHAINLOCAL-1's builder | | S |  |
| 378 | SRF-COPYSHADOWSAY-1 | The copy dialog and the upload dialogs say when a package stands in front of a remote's of the same name | found while SRF-COPYCLAIM-1 and SRF-COPYFIRSTPUBLISH-1 were decided, from reading only | | S |  |
| 379 | SRF-RESTORECLAIM-1 | Whether a version restored from the trash can claims its name is settled and tested | found while SRF-COPYCLAIM-1 and SRF-COPYFIRSTPUBLISH-1 were decided, from reading only | | S |  |
| 381 | SRF-VIRTDELETEWORDS-1 | The dialog that deletes a virtual repository speaks of its members' claims, not of its own | reported by SRF-VIRTDELETE-1's builder | | S |  |
| 382 | SRF-TOKENTYPESEMPTY-1 | The chart refuses an empty list of token types, as the server does | reported by SRF-TOKENTYPES-1's builder | | S |  |
| 383 | SRF-CLAIMWRITETIME-1 | A large save of name claims ends within its time | reported by BUNDLE-REPO-1's and SRF-CLAIMAUDIT-1's builders | | M |  |
| 384 | SRF-CLAIMREPLAYKIND-1 | After a restore a claim made by hand that replaced an automatic one is a manual claim again, with its owners | reported by SRF-CLAIMAUDIT-1's builder, from reading only | | S |  |
| 386 | SRF-LOGEVENTLINE-1 | The copy of an audit event in the log has a bounded length | found while SRF-CLAIMAUDIT-1 was decided, from reading only | | S |  |
| 388 | SRF-QUERYBODYCHARGE-1 | What a remote reads of an upstream's answer to a query counts against the replica's memory | reported by GAP-49's builder, from reading only | | S |  |
| 391 | SRF-JOBLIBFOREST-1 | A large scikit-learn forest saved with joblib is read by the model check | reported by SRF-MODEL-2's builder | | M |  |
| 392 | SRF-NODEPINONE-1 | The image of Node.js has one pin | reported by SRF-NGBUILDSEGV-1's builder | | S |  |
| 393 | SRF-COPYDEPLOY-1 | A copy of a fetched version out of the remote that stands beside the target needs no right to manage | found while SRF-COPYFIRSTPUBLISH-1 was decided, from reading only | | S |  |
| 395 | SRF-COPYCONFIRM-1 | A change of a repository's configuration does not ask to confirm every public name the repository holds only as copies | found while SRF-COPYFIRSTPUBLISH-1 was decided, from reading only | | S |  |
| 398 | SRF-NUPKGSIZE-1 | A NuGet package whose headers disagree about a file is refused at the upload | reported by SRF-CONDASIZE-1's builder, from reading only | | S |  |
| 399 | SRF-HFREFBIDI-1 | The branches and tags of a Hugging Face remote are shown in the order of their characters | reported by SRF-HFBIDI-1's builder | | S |  |
| 400 | SRF-HFPATHSINFO-1 | A question for the facts of many paths of a Hugging Face commit reads the commit's listing once | reported by SRF-HFTREE-1's builder, from reading only | | S |  |
| 401 | SRF-TRASHFILESLINE-1 | The trash can shows the files of a refused item on a line of their own | seen on the renders of SRF-TRASHTEXT-1 | | S |  |
| 402 | SRF-APKDRAIN-1 | The reader of an Alpine package holds the end of its signature and control parts to the rule of the index | reported by SRF-APKTAR-1's builder | | S |  |
| 403 | SRF-APKMERGETOLD-1 | The publisher whose package fills a virtual Alpine repository's `Packages.adb` is told | the rest of H-5081, left by SRF-APKV3MERGE-1 | | S |  |
| 404 | SRF-OLDARTIFACTCONFIG-1 | An OCI artifact of the older layout is not scanned as an image | found while SRF-EXEMPTCONFIG-1 was decided, and reported by its builder, not run | | S |  |
| 405 | SRF-COMPOSEMEM-1 | The memory limit of the Compose setup holds what its one process may use at once | found while SRF-MODELHEAVYCOUNT-1 was decided, from reading only | | S |  |
| 406 | SRF-ROLLOUTSCANNER-1 | The chart's memory check counts the scanner that runs beside the others during a rollout | found while SRF-MODELHEAVYCOUNT-1 was decided, from reading only | | S |  |
| 407 | SRF-CIRCUITREASON-1 | A remote that waits after its upstream's rate limit says so | found while SRF-UPSTREAMPACE-1 was decided, and reported by its builder | | S |  |
| 408 | SRF-V2FEEDPAGES-1 | A NuGet v2 remote reads no more pages of a package's feed than its question needs | found while SRF-UPSTREAMPACE-1 was decided, from reading only | | S |  |
| 409 | SRF-AUDITCOLUMNS-1 | The text columns of an audit row pass the scrubber as its details do | found while SRF-JOURNALSCRUBNAME-1 was decided, from reading only | | S |  |
| 410 | SRF-SCRUBTOKEN-1 | The scrubber's rule for a token matches the form of a token | found while SRF-JOURNALSCRUBNAME-1 was decided, from reading only | | S |  |
| 411 | SRF-JOURNALREADERS-1 | A security page says who can read a journal entry | found while SRF-JOURNALSCRUBNAME-1 was decided | | S |  |
| 412 | SRF-FEEDSCRUB-1 | What a Bastion reads of the installation's events is not changed by the scrubber | found while SRF-JOURNALSCRUBNAME-1 was decided, not read whole | | S |  |
| 416 | SRF-ISSUERUSERINFO-1 | The address of a CI issuer is refused when it carries user information | reported by SRF-JOURNALSCRUBNAME-1's builder, from reading only | | S |  |
| 417 | SRF-SCRUBMEMBERNAMES-1 | The scrubber of the audit log covers the names of a document's members as it covers their values | reported by SRF-JOURNALSCRUBNAME-1's builder, from reading only | | S |  |
| 418 | SRF-PACEWAITSHOWN-1 | The tab Downloads says that a queued download waits for its turn at the upstream | reported by SRF-UPSTREAMPACE-1's builder | | S |  |
| 419 | SRF-SHADOWEDWORDS-1 | Every upload dialog says in the reader's language why a name that a remote serves is refused | seen on the renders of SRF-COPYFIRSTPUBLISH-1 | | S |  |
| 420 | SRF-VIRTUALDIGESTHELD-1 | A read by digest through a virtual repository is answered by the member that has the image | found while SRF-MISSINGDATAPROBE-1 was decided; confirmed by its builder's run | | S |  |
| 421 | SRF-SIGFETCHLONGPATH-1 | The signature files of a file with a long path are fetched like any other's, and what the fetch queue leaves out is said | found while GAP-14 was decided, and reported again by its builder, from reading only | | S |  |
| 422 | SRF-RPMDISTRONAME-1 | An RPM repository can name its distribution, so that a mirror on another host and a local repository are compared with its advisories | found while GAP-21 was decided, from reading only | | M |  |
| 423 | SRF-PATCHNULLLIMIT-1 | A remote's largest file size that is taken away stays away | reported by SRF-UPSTREAMPACE-1's builder, from reading only | | S |  |
| 424 | SRF-TFNOPACE-1 | The Terraform provider can say that a remote has no pace | reported by SRF-UPSTREAMPACE-1's builder | | S |  |
| 425 | SRF-WRITEWATCHRACE-1 | A test of the image scan no longer races with its own watcher | reported by SRF-MISSINGDATAPROBE-1's builder, seen once with the race detector | | S |  |
| 426 | SRF-COLLAPSETIMEOUT-1 | `TestCollapse` does not depend on how fast Valkey answers on a loaded host | reported by SRF-MISSINGDATAPROBE-1's builder, seen once under load | | S |  |
| 427 | SRF-SCANSPENTWORDS-1 | A refusal says that a scan is tried again only where it is | reported by SRF-MISSINGDATAPROBE-1's builder | | S |  |
| 428 | SRF-SCANMISSINGCALL-1 | An image scan does not call its scanner for an image whose layers it has just counted as missing | found while SRF-MISSINGDATAPROBE-1 was decided, and reported by its builder | | S |  |
| 429 | SRF-OLLAMAPATHWRITE-1 | The upload steps of a blob on Ollama's own address count as they do on the registry's | reported by GAP-50's builder | | S |  |
| 430 | SRF-WRITECLASSFORMATS-1 | An upload of many files to a Hugging Face or a Maven repository does not end at the limit of publishes | reported by GAP-50's builder, not measured | | S |  |
| 431 | SRF-FOLDSTRIP-1 | A section that opens shows no empty strip while it unfolds | seen by the builder of the journeys' fix | | S |  |
| 432 | SRF-BASTIONCERTLOG-1 | A Bastion logs a refused client certificate where an operator sees it | reported by GAP-39's builder | | S |  |
| 433 | SRF-APKSKIPPEDSHOWN-1 | The connection test of an Alpine remote says how many entries of the index it left out | reported by GAP-51a's builder | | S |  |
| 434 | SRF-APKLINEWORDS-1 | The pages and messages on a long line of an Alpine index name Quader's own bound | reported by GAP-51a's builder | | S |  |
| 437 | SRF-MIRRORSTOREDGATE-1 | A mirror pass checks a stored file by the policy that is set now, or the pages say why it does not | found by GAP-18b's builder | | S |  |
| 438 | SRF-RPMROOTTEXT-1 | Every reader of an RPM document refuses text outside its root element | reported by SRF-RPMREPODATA-1's builder | | S |  |
| 439 | SRF-SCANTIMEVALUE-1 | A malware verdict that ended at the scan's time says which value it met, and is scanned again when that value changes | found while the package of H-4871 was decided | | S |  |
| 440 | SRF-GEMUNREADSPELLING-1 | A gem Quader could not read does not decide how a remote spells the gem's name | reported by SRF-GEMUNREAD-1's builder | | S |  |
| 441 | SRF-NUGETVULNPREPARE-1 | A NuGet registration document prepares the advisories of a package together | reported by SRF-MATCHCANON-1's builder | | S |  |
| 443 | SRF-SCANSECONDREADAFTERLIMIT-1 | The second read of an archive does not run once the scanner has answered with a limit | reported by GAP-90's builder | | S |  |
| 444 | SRF-MALWARELIMITTEXT-1 | The API's description of a malware limit names the bound that holds | reported by GAP-90's builder | | S |  |
| 445 | SRF-RPMSHA224ROW-1 | A remote's RPM package with a SHA-224 or SHA-384 checksum is listed, or the log says that it is left out | reported by GAP-51c's builder, read and not run | | S |  |
| 446 | SRF-RPMSHADOWLEFTOUT-1 | The shadowing check of an RPM repository knows the name of a package the remote left out | reported by GAP-51c's builder, read and not run | | S |  |
| 447 | SRF-EXPOSUREPATTERNCODE-1 | The pages and the API name one code for a version an exposure rule cannot take | reported by SRF-PUBCANON-1's builder | | S |  |
| 448 | SRF-TFLOGINFOLD-1 | The setup page of a Terraform repository shows "With terraform login" only where the endpoint offers that login | reported by SRF-TFLOGINCLOSED-1's builder | | S |  |
| 449 | SRF-ENDPOINTPAGEADDR-1 | An operator is warned when an endpoint's login names a page that nothing serves | reported by SRF-TFLOGINCLOSED-1's builder, from reading only | | S |  |
| 450 | SRF-PUBYAMLFLOW-1 | A pubspec is read as the Dart SDK's reader reads it in the one form that is left | reported by SRF-PUBYAML-1's builder | | S |  |
| 451 | SRF-PUBPINREMIND-1 | Whoever moves the pin of the Dart image is told to repeat the comparison of the pubspec readers | reported by SRF-PUBYAML-1's builder | | S |  |
| 455 | SRF-SPLITATTEMPT-1 | A scan whose ranges of a split archive were cut spends an attempt | reported by SRF-SCANZIPUNREAD-1's builder, from reading only | | S |  |
| 457 | SRF-LOADERBACKFAIL-1 | The malware scanner knows which database it holds after a way back that failed | reported by GAP-90's builder, from reading only | | S |  |
| 458 | SRF-MALMETRICNAMES-1 | The page of naming conventions lists the metrics of the malware check | reported by GAP-90's builder | | S |  |
| 459 | SRF-GEMREMOTESPELLING-1 | A RubyGems remote serves a gem under the spelling its client asks for | reported by SRF-GEMLOCAL-1's builder, derived and not run | | S |  |
| 460 | SRF-GEMCOPYBUILDS-1 | A copy into a local RubyGems repository keeps to one build for a platform and a Ruby | reported by SRF-GEMLOCAL-1's builder | | S |  |
| 461 | SRF-GENERICHEADREDIRECT-1 | A generic remote sends one request for one question where the upstream redirects and refuses `HEAD` | found while GAP-14 was decided, read again by its builder | | S |  |
| 462 | SRF-FETCHOFFWARN-1 | The signature settings of a generic remote warn too that the fetch of signatures is off | reported by GAP-14's builder | | S |  |
| 463 | SRF-LINKREPLACEDTEXT-1 | The manual says that a share link ends once the upstream has replaced its file | reported by GAP-14's builder | | S |  |
| 464 | SRF-HFMOVEDREFS-1 | The branches and tags of a gated model asked for by its former name are answered with the redirect | reported by GAP-18a's builder | | S |  |
| 465 | SRF-HFMOVEDSHOWN-1 | The screens say that a model or dataset has another name now | reported by GAP-18a's builder | | S |  |
| 466b | SRF-INSTALLSCRIPTS-3 | The page of an RPM package shows its scriptlets and triggers | cut from SRF-INSTALLSCRIPTS-1 | | M |  |
| 466c | SRF-INSTALLSCRIPTS-4 | The page of an Alpine package shows its install scripts and its trigger | cut from SRF-INSTALLSCRIPTS-1 | | M | SRF-INSTALLSCRIPTS-3 |
| 466d | SRF-INSTALLSCRIPTS-5 | The page of a conda package shows its link scripts | cut from SRF-INSTALLSCRIPTS-1 | | M | SRF-INSTALLSCRIPTS-4 |
| 467 | SRF-DEBTEXTCONTROLS-1 | The changelog and the copyright text of a Debian package are shown in the order of their characters | found while GAP-98 was decided, from reading only | | S |  |
| 468 | SRF-DEBDESCRIBEBOUND-1 | The description of a remote's Debian file is read with the format's own bound of entries | found while GAP-98 was decided, from reading only | | S |  |
| 469 | SRF-DEBCONTENTSPAGE-1 | The texts of a Debian file are sent once and not with every page of its list of files | found while GAP-98 was decided, from reading only | | S |  |
| 470 | SRF-SCRIPTRULE-1 | A rule can hold a package back because of its install scripts | found while GAP-98 was decided | | M | its decision |
| 471 | SRF-ENTRIESMEASURE-1 | How many files the largest real packages of Cargo, Composer and Maven hold is measured | the owner's answer of 2026-12-26 | | S |  |
| 475 | SRF-CONANPINCHECK-1 | The pin check of the Conan client's image no longer accepts the flag in a comment | reported by GAP-13's builder | | S |  |
| 479 | SRF-MANUALLIMITS-1 | The manual's pages on Debian, npm and packages have room for a fact again | reported by the builders of GAP-98 and SRF-COMMITTAGORDER-1, and by SRF-LOGINNAMES-1's landing | | S |  |
| 480 | SRF-REPOIMAGEORDER-1 | The list of images in an opened repository, and a Bastion's, puts the images a tag names first too | reported by SRF-COMMITTAGORDER-1's builder | | S |  |
| 481 | SRF-NPMPLAINTARUI-1 | The upload dialog and the importer take an npm package that is a plain tar | reported by SRF-NPMOLD-1's builder | | S |  |
| 482 | SRF-CONFIGKEYREADER-1 | A test finds a key of the configuration that no code reads | reported by SRF-LOGUPSTREAM-1's builder | | S |  |
| 484 | SRF-SIGSTOREANCHORNAME-1 | A project's list of trust anchors names the public Sigstore anchor as the administrator's list does | reported by SRF-ANCHOREXPIRY-1's builder | | S |  |
| 486 | SRF-COMMITWORD-1 | The cleanup lists and the screens of an image use one word for a commit tag | reported by SRF-SHATAGS-1's builder | | S |  |
| 488 | SRF-RENDERSELECT-1 | A landing's render pass shows the screens whose template or style the chain changed | chain 36's gate, which was green while a German page was wrong | | M |  |
| 493 | SRF-VERIFIERNOTEDE-1 | The verifier's note at a signature stands in the reader's language | seen in the renders of SRF-SIGSTOREP384-1 | | S |  |
| 494 | SRF-APKV3CHARGE-1 | The name of the key that signed an apk v3 package has a bound | reported by SRF-APKFILLINFO-1's builder, read and not run | | S |  |
| 495 | SRF-APKVERSIONTEXT-1 | The list of an Alpine package's versions carries a short description, not the whole text | reported by SRF-APKFILLINFO-1's builder, read and not run | | S |  |
| 496 | SRF-KEYEXPIRYSOON-1 | An administrator hears of it before the keys of a remote's upstream expire | reported by SRF-EXPIREDARCHIVE-1's builder | | M |  |
| 497 | SRF-TESTSUMMARYWRAP-1 | A long e-mail address in the summary of a failed connection test stays inside its box | seen in the renders of SRF-EXPIREDARCHIVE-1 | | S |  |
| 498 | SRF-SPECTYPES-1 | The type check of the web interface's tests ends without an error | reported by the builders of SRF-UPSTREAMPACE-1 and SRF-EXPIREDARCHIVE-1 | | S |  |
| 502 | SRF-RANGEBACKGROUND-1 | A file that a background fetch brings is read as it arrives, too | reported by SRF-RANGEWAIT-1's builder | | M | SRF-FIRSTREFUSAL-1 |
| 503 | SRF-BASTIONNOTES-1 | The install notes of the Bastion's chart name no setting that has moved | reported by GAP-4a's builder | | S |  |
| 504 | SRF-SPECVALUESDRIFT-1 | A test finds a default of a chart that the specification states otherwise | reported by GAP-4a's builder | | S |  |
| 505 | SRF-REMOTELEFTOVERKIT-1 | One check of the format contract's kit shows for every format that a remote lists no version without a file | reported by SRF-ANSIBLELEFTOVER-1's builder, read and not verified | | M |  |
| 506 | SRF-ANSIBLEROLENAME-1 | A role of an Ansible remote is listed by its name | seen in the renders of SRF-ANSIBLELEFTOVER-1 | | S |  |
| 507 | SRF-EXPIREDWALKS-1 | Two states of a Debian remote's settings have a screen of their own in the renders | seen while chain 37 was assembled | | S |  |
| 508 | SRF-COLLECTIONROLEDOC-1 | The entry points of a role inside a collection are shown when the collection is read through a remote | reported by GAP-100's builder | | M |  |
| 509 | SRF-BASTIONCONTACTROWS-1 | What the main installation remembers of a Bastion comes only from the networks its registration lists | reported by GAP-7's builder | | S |  |
| 510 | SRF-COLLAPSEDSTATUS-1 | An answer served from the store says so in its `Cache-Status` | seen while the red unit test of chain 38's push was traced | | S |  |
| 513 | SRF-TOKENHASHDUP-1 | The stored hash of a token is carried in one way | reported by the builder of GAP-10 | | S |  |
| 514 | SRF-BASTIONSIMILAR-1 | A Bastion's searches find a misspelled name too | reported by GAP-67a's builder | | M |  |
| 516 | SRF-SPARSECHECK-1 | What becomes of published tarballs and images whose sparse entries pass a bound of the malware check is decided | found by the deciding round of 2026-12-26, from reading only | | S | its decision |
| 517 | SRF-AUTOCLAIMEVAL-1 | An automatic claim has the findings of its name evaluated again | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 518 | SRF-CLEANFAILED-1 | What a download answers under the strict switch when the last check of a file that was clean has failed | found by the deciding round of 2026-12-26, from reading only | | S | its decision |
| 519 | SRF-AUDITCOPIED-1 | Whether a client's audit names the advisories of versions that were copied from an upstream | found by the deciding round of 2026-12-26, from reading only | | S | its decision |
| 520 | SRF-DEBARCHIVECHOICE-1 | An archive of a Debian distribution is a one-click choice of a new remote | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 521 | SRF-MAVENPROCESSORS-1 | The page of a Maven version says that its JAR holds an annotation processor | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 522 | SRF-TFPROVISIONERS-1 | The page of a Terraform module says that it has provisioners | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 523 | SRF-PUBHOOKS-1 | The page of a pub package says that it has a build hook | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 524 | SRF-VULNCLAIM-1 | The vulnerability screens leave out a remote's files whose name a local repository claims | reported by the builder of the bundle SIGHT, from reading only | | S |  |
| 525 | SRF-PINREADERS-1 | Of the virtual repositories that hold a remote, only the one that pins a name shows the remote's package of that name | reported by the builder of the bundle SIGHT, from reading only | | S |  |
| 526 | SRF-ZIPREADONCE-1 | Every zip that is uploaded has its members read to their end once | found by the deciding round of 2026-12-26, from reading only | | S |  |
| 527 | SRF-SERVEREADS-1 | The checks of npm and Go before a stored file is served read a repository's settings from one cached read | reported by SRF-GOFILESGATE-1's builder, from reading only | | S |  |
| 528 | SRF-FINDBEFOREBOUND-1 | A find of the malware check counts also when the check then ends at a bound | reported by SRF-SCANBROKENINNER-1's builder | | S |  |
| 529 | SRF-SCANNERLINE-1 | An unexplained line in the malware scanner's own log is traced | seen in SRF-SCANBROKENINNER-1's measurement | | S |  |
| 530 | SRF-LEADREMOVED-1 | A version of an RPM or a Debian package stays while a file of another architecture is stored | reported by SRF-RPMEPOCHCACHED-1's builder, older than that package | | S |  |
| 531 | SRF-EPOCHMEASURE-1 | How the distributions' advisories state the epoch of a package is measured | named by the frame of SRF-RPMEPOCHCACHED-1 | | S |  |
| 532 | SRF-RPMUNLISTEDRULE-1 | A delivery rule decides a package no metadata of an RPM remote list by the version of the stored file | reported by SRF-RPMEPOCHCACHED-1's builder, from reading only | | S |  |
| 533 | SRF-HEADHELD-1 | A `HEAD` on a package that waits for its stored file answers as its `GET` does | reported by SRF-RPMEPOCHCACHED-1's builder, from reading only | | S |  |
| 534 | SRF-SIGHINTSAME-1 | The check of a signature and the trust step agree about Ed25519 over SHA-256 and about a hint that names another key | reported by SRF-RSASIZES-1's builder | | S |  |
| 535 | SRF-RSAANCHORMAX-1 | An RSA key above 8,192 bits is refused when it is saved as a trust anchor | reported by SRF-RSASIZES-1's builder | | S |  |
| 536 | SRF-SIGRECHECK-1 | A signature is judged again when a release changed how it is judged | reported by SRF-RSASIZES-1's builder | | S |  |
| 537 | SRF-KEPTFINDLIMITS-1 | A change of the scan limits checks a kept find again too | reported by SRF-FAILEDOVERINFECTED-1's builder | | S |  |
| 538 | SRF-DIGESTTOLD-1 | Whoever runs the storage hears of a stored file whose bytes no longer have their checksum | reported by SRF-FAILEDOVERINFECTED-1's builder | | S |  |
| 539 | SRF-MARKENDEVAL-1 | A version that becomes the repository's own has its findings evaluated at once | reported by SRF-COPYFINDINGS-1's builder | | S |  |
| 541 | SRF-DEBEXPIREDOFF-1 | Switching off `deb.acceptExpiredReleases` withdraws what was stored under it | reported by SRF-DEBVALIDUNTIL-1's builder | | S |  |
| 542 | SRF-DEBKEYCHECK-1 | The check of a Debian remote after a change of its keys says why it refuses a release, and asks for the right suite | reported by SRF-DEBVALIDUNTIL-1's builder, the second point from reading only | | S |  |
| 543 | SRF-DEBMIRRORNOTE-1 | The web interface shows that a mirror left out a suite because its release has expired | reported by SRF-DEBVALIDUNTIL-1's builder | | S |  |
| 545 | SRF-CHARGEADMIN-1 | The API of a remote's downloads judges an administrator as the download limits do | reported by GAP-6's builder, from reading only | | S |  |
| 548 | SRF-ATTESTHOST-1 | The signing asks the worker's one format host | reported by SRF-WORKERCOPYHOST-1's builder, from reading only | | S |  |
| 550 | SRF-APKMISMATCHWORDS-1 | The page of the downloads says why an Alpine package was refused as another than it says it is | reported by GAP-15's builder | | S |  |
| 551 | SRF-APKSTALEROWS-1 | After a change of its keys an Alpine remote vouches for a package only by an index the new keys verify | reported by GAP-15's builder, from reading only | | S–M |  |
| 553 | SRF-SIMILARTABS-1 | The results page marks a name that only resembles the text on every tab | reported by GAP-67b's builder | | S |  |
| 554 | SRF-ZIPMEMBERKINDS-1 | The malware check opens every kind of archive inside a zip | the rest of GAP-25, H-2540 | | M | SRF-SPARSECHECK-1 |
| 556 | SRF-GOSUMPAGE-1 | The version page of a Go module names the checksum database that verified it | found while SRF-GOCOPYRECORD-1 was decided | | S |  |
| 557 | SRF-GOTOOLCHAINRECORD-1 | The copy of a Go toolchain asks which checksum database its record is of | found while SRF-GOCOPYRECORD-1 was decided, from reading only | | S |  |
| 558 | SRF-GOSUMLONGKEY-1 | A checksum database with a long key can be set | found while SRF-GOCOPYRECORD-1 was decided, from reading only | | S |  |
| 559 | SRF-GOCOPYOWNERNOTE-1 | The copy dialog says in a sentence of its own that the owner of a Go module can bring its verification | reported by SRF-GOCOPYRECORD-1's builder | | S |  |
| 560 | SRF-GOSUMSAMENAME-1 | Two Go remotes whose databases share a name and not the key are told apart behind one virtual repository | reported by SRF-GOCOPYRECORD-1's builder, from reading only | | S |  |
| 562 | SRF-REFILLLIMIT-1 | The refill of a lost file passes a download limit's refusal on as `429` | reported by SRF-ARRIVINGHOLD-1's builder, from reading only | | S |  |
| 564 | SRF-SPOOLWHO-1 | The warning and the metric of a full spool say what holds it | reported by SRF-ARRIVINGHOLD-1's builder | | S |  |
| 565 | SRF-FILESRULENAME-1 | A delivery rule's refusal at the files address of a virtual repository names no member on an endpoint with exposure rules | reported by SRF-FILESWALKON-1's builder, from reading only | | S |  |
| 566 | SRF-AUDITSCHEMATEST-1 | One unit test holds the fields every audit event writes to the event's schema | found by GAP-9's builder | | S |  |
| 567 | SRF-COPYAUDITTWICE-1 | A copy that becomes a job records a refused right once | reported by SRF-APICOPYUPSTREAM-1's builder | | S |  |
| 568 | SRF-SHADOWCOUNT-1 | The metric of the shadowing check counts a name once when a copy becomes a job | reported by SRF-APICOPYUPSTREAM-1's builder | | S |  |
| 569 | SRF-COPYFETCHDETAILS-1 | The stages of a failed fetch are one click away from a copy's failure | found while SRF-COPYFETCHSIDE-1 was decided | | M |  |
| 571 | SRF-HELMPROVREQUIRE-1 | A Helm remote that requires a checksum can fetch a chart's provenance file | found while SRF-COPYFETCHSIDE-1 was decided, from reading only | | S |  |
| 573 | SRF-STAGEDPACE-1 | A large file staged in the object store is fetched at its own pace too | found while SRF-FIRSTCLIENTPACE-1 was decided | | L |  |
| 575 | SRF-NIGHTLYIMAGES-1 | The nightly builds only the images a selected leg needs | seen at the branch dispatches for GAP-38, GAP-65 and SRF-NPMHARESETORDER-1 | | S |  |
| 576 | SRF-FUZZREST-1 | The fuzz targets outside the formats' readers join the nightly rotation | reported by GAP-65's builder | | S |  |
| 577 | SRF-FUZZSHRINK-1 | The fuzz job of the stored format spends less of its time on shrinking | reported by GAP-65's builder | | S |  |
| 578 | SRF-FUZZCORPUS-1 | What one night's fuzzing found is carried into the next | reported by GAP-65's builder | | S |  |
| 579 | SRF-CLAMDMEMSLOTS-1 | The memory limit of `clamd`'s container is held to the scanner's slots | reported by SRF-SCANMEMPEAK-1's builder | | S |  |
| 580 | SRF-ENTRYBOUNDNAME-1 | A verdict at a bound of the walk names the bound that was met | reported by SRF-SCANMEMPEAK-1's builder | | S |  |
| 581 | SRF-MODELMEASURE-1 | The model check is held against a few public chat templates and Keras files | named by GAP-26's builder | | S |  |
| 582 | SRF-MARKSJOURNAL-1 | After a restore the yanks and deprecations of eight more formats are as they were last set | reported by GAP-3's builder | | M |  |
| 583 | SRF-BACKUPQUERYNOTE-1 | A comment in `backup_formats.sql` names no command that is gone | reported by GAP-3's builder | | S |  |
| 584 | SRF-BACKUPREADERNOTE-1 | The chart and the specification name the same rights for the reader of a backup's source | reported by GAP-38's builder | | S |  |
| 585 | SRF-COPYFETCHORDER-1 | A copy fetches nothing for a version it refuses anyway | reported by SRF-COPYFETCHSIDE-1's builder | | S |  |
| 586 | SRF-SHADOWCHECKWORDS-1 | The refusal of a shadowing check that could not be made says whether trying again helps | reported by SRF-COPYFETCHSIDE-1's builder | | S |  |
| 587 | SRF-TFSTOREDGRANT-1 | A Terraform remote stores no download grant of another Quader with a module's location | reported by GAP-17a's builder | | S |  |
| 588 | SRF-TFBACKGROUNDREASK-1 | A background download of a Terraform remote asks for a new location too when the one it has is refused | reported by GAP-17a's builder | | S |  |
| 589 | SRF-HFGITHASH-1 | The Hugging Face format hashes Git blob ids with a SHA-1 that detects a collision | reported by GAP-17a's builder | | S |  |
| 590 | SRF-YAMLDIRECT-1 | `go.mod` names `gopkg.in/yaml.v3` as a direct requirement | reported by GAP-17a's builder | | S |  |
| 591 | SRF-RENDERKEYS-1 | The render check has a key for the states it does not show | seen at the landings of chains 45, 47 and 49, and by GAP-16's builder | | S |  |
| 592 | SRF-FETCHQUEUEALERT-1 | An alert says that a remote's fetch queue is at its bounds | found while SRF-FETCHSLOTSHARE-1 was decided | | S |  |
| 593 | SRF-PARALLELMEASURE-1 | The parallel downloads of the clients of the formats built since 2026-11-26 are measured | found while SRF-FETCHSLOTSHARE-1 was decided | | S |  |
| 594 | SRF-CALLERSHAREKEY-1 | The three shares of one caller count the same caller | found while SRF-FETCHSLOTSHARE-1 was decided, from reading only | | S |  |
| 595 | SRF-ARCHIVEBOUNDSAID-1 | A verdict says that a bound ended the model check's reading of an archive | reported by GAP-27's builder | | S |  |
| 596 | SRF-OLDJOBLIB-1 | An old joblib file that lies open is judged as the same file in an archive is | reported by GAP-27's builder | | S |  |
| 597 | SRF-ZSTDPICKLE-1 | A single pickle compressed with zstd is read by the model check | reported by GAP-27's builder | | S |  |
| 598 | SRF-PREEMPTEDWORDS-1 | A request Quader itself held back is not described as the upstream's rate limit | reported by SRF-PYPICOPYSIDE-1's builder | | S |  |
| 600 | SRF-GEMUNYANKONE-1 | One platform of a gem's version is listed again alone | reported by GAP-61's builder | | S |  |
| 601 | SRF-GEMYANKEDFILE-1 | The Files tab marks the file of a yanked platform | reported by GAP-61's builder | | S |  |
| 602 | SRF-VIRTUALQUEUE-1 | What each format's virtual repository answers when a member's fetch gets no slot | reported by SRF-FETCHSLOTSHARE-1's builder | | S |  |
| 603 | SRF-REJECTEDHELP-1 | The help of the column **Rejected** names the records applied without some of their versions | reported by GAP-29's builder | | S |  |
| 604 | SRF-SYNCRUNTWICE-1 | A sync's run is counted once when its worker was only cut off and comes back | reported by GAP-29's builder | | S |  |
| 605 | SRF-PUBNAMEGONE-1 | The time of a pub package's advisories moves when a record stops naming the package | reported by GAP-19's builder | | S |  |
| 606 | SRF-NUGETREGID-1 | The registration index of a NuGet package writes the ID as the search does | reported by GAP-19's builder, from reading only | | S |  |
| 608 | SRF-IMAGENPMRETRY-1 | The image build goes on after a reset connection to the npm registry | the push run of chain 46 | | S |  |
| 609 | SRF-STUBLENGTH-1 | The npm tests also fetch tarballs whose upstream announces a length | found while SRF-STAGEDNOLENGTH-1 was decided | | S |  |
| 610 | SRF-STAGEDREFUSAL-1 | A staged fill refused at its start stands among the failed downloads | found while SRF-STAGEDNOLENGTH-1 was decided, from reading only | | S |  |
| 611 | SRF-STAGEDPARTS-1 | The parts a caller's staged fills hold in the spool count against that caller's share of it | found while SRF-STAGEDNOLENGTH-1 was decided, from reading only | | S |  |
| 612 | SRF-ANALYSERREVISION-1 | The recorded version of an image's analysis covers every setting and library that reads the image | reported by GAP-30's builder | | S |  |
| 613 | SRF-GEMEMPTYINFO-1 | What a RubyGems repository answers to `info` for a gem whose last version is gone | reported by GAP-59's builder | | S |  |
| 614 | SRF-GEMBUILDBURST-1 | The index of a RubyGems virtual is not built back to back under many pushes | reported by GAP-59's builder | | S |  |
| 615 | SRF-SLOTQUEUEORDER-1 | Requests that wait for a fetch slot are served in the order they came | found by SRF-SLOTSCOMMIT503-1's builder, from reading only | | S |  |
| 617 | SRF-STAGEDENCODED-1 | What the staged fill stores of an answer the upstream sends compressed | found while SRF-STAGEDNOLENGTH-1 was decided, from reading only | | S |  |
| 618 | SRF-NESTEDSHARE-1 | The refusal of a request a format makes for a fetch says whose share was short | reported by SRF-STAGEDNOLENGTH-1's builder, from reading only | | S |  |
| 619 | SRF-BLOBWINDOW-1 | The object store's multipart test does not depend on how fast the host is | seen by SRF-STAGEDNOLENGTH-1's builder on a loaded host | | S |  |
| 621 | SRF-BASTIONMEMLIMIT-1 | The Bastion sets the Go memory limit its chart passes | found beside GAP-45 | | S |  |
| 623 | SRF-RUSTSECLICENSE-1 | Which licences RustSec's records state in their own field | left open by GAP-77's builder | | S |  |
| 624 | SRF-MOUNTAUDIT-1 | What a mount of an OCI layer from another repository records on its source | found by GAP-34's builder, from reading only | | S | its decision |
| 625 | SRF-CHECKSUMREADAUDIT-1 | A deploy by checksum records the read of its source where every read is recorded | found by GAP-34's builder, from reading only | | S |  |
| 626 | SRF-BASEVENTID-1 | A download event a Bastion sends again after a lost answer is recorded once | found by GAP-5's builder, from reading only | | S |  |
| 627 | SRF-CATSINGLEREAD-1 | The catalogue's read of a single package has a caller, or it goes | found while SRF-CATSLOW-1 was decided, from reading only | | S |  |
| 628 | SRF-CATREVOKEOPEN-1 | What a catalogue answer that is being written does when its Bastion is disabled or its token revoked | found while SRF-CATSLOW-1 was decided, from reading only | | S |  |
| 629 | SRF-ROTATEHINT-1 | A late refusal of a Bastion's old token is logged with that token's hint | found while SRF-BASFLAKE-1 was decided, from reading only | | S |  |
| 630 | SRF-VSXVERSIONSSHAPE-1 | The list of an extension's versions has the shape the public marketplace gives it | left open by GAP-62's builder | | S |  |
| 631 | SRF-CONANRULEFORM-1 | The cleanup rule's form shows which conditions a rule over recipe revisions cannot have | left open by GAP-58's builder | | S |  |
| 632 | SRF-CONANREVBADGE-1 | The tab **Revisions** of a Conan version shows that a revision is scheduled for deletion | left open by GAP-58's builder | | S |  |
| 633 | SRF-APKMEMBERFAIL-1 | A virtual Alpine repository says that a member failed when no other member lists the package | found by GAP-63's builder | | S |  |
| 634 | SRF-KITFORMS-1 | The kit's other checks run on every form of a document | found by the builder of the bundle BASTION | | S |  |
| 635 | SRF-RELOADLOGORDER-1 | A Bastion logs the refusal of a token file before it counts it | found by the builder of the bundle BASTION | | S |  |
| 638 | SRF-TESTWAITS-2 | The tests of the other areas wait for a state, not for a guessed time | found by SRF-TESTWAITS-1's builder | | S |  |
| 640 | SRF-DEADLINEANSWER-1 | Every format gives the same answer when its reading of a package ran out of time | found while SRF-READERDEADLINE-1 was decided, from reading only | | S |  |
| 641 | SRF-STREAMDEADLINE-1 | Whether the formats' own stream readers end at their request's deadline | found while SRF-READERDEADLINE-1 was decided | | S |  |
| 643 | SRF-ZIPOPENDEADLINE-1 | The shared zip reader gives its own answer when the time ends while it opens an archive | found by SRF-READERDEADLINE-1's builder, from reading only | | S |  |
| 646 | SRF-TFSHADOWLATE-1 | The Terraform provider says that names were not checked in time | found by SRF-MEMBERPROBEWAIT-1's builder | | S |  |
| 648 | SRF-SERVINGDEFAULTS-1 | A repository stored without a setting that has a default builds no index for a changed description | found by SRF-GEMSBUILDTRIGGER-1's builder | | S |  |
| 649 | SRF-RENDITIONKEY-1 | A changed description renders no index again in the formats that render at the request | found by SRF-GEMSBUILDTRIGGER-1's builder, from reading only | | S |  |
| 650 | SRF-GEMSFETCHMISSING-1 | The build of a RubyGems virtual does not ask again for a member that has stored nothing | found by SRF-GEMSBUILDTRIGGER-1's builder, from reading only | | S |  |
| 651 | SRF-GEMSREADWHOLE-1 | The build of a RubyGems virtual reads only what a changed setting touches | found by SRF-GEMSBUILDTRIGGER-1's builder, from reading only | | S |  |
| 652 | SRF-DETACHHOOKS-1 | A deleted member starts the build of the virtual repositories it stood in | found by SRF-GEMSBUILDTRIGGER-1's builder, from reading only | | S |  |
| 659 | SRF-RPMVIRTNEGATIVE-1 | A test of a virtual RPM repository waits for a state | found while SRF-GEMSINDEXWAIT-1 was decided, from reading only | | S |  |
| 660 | SRF-MANUALROOM-1 | The manual's pages for operators have room for a sentence again | found by SRF-FLUSHORDER-1's builder | | S |  |
| 661 | SRF-IDEMPOTENTEXPIRED-1 | A request with a key whose stored answer has just expired runs instead of hearing that the first is still running | found by SRF-IDEMPOTENTLOCKWAIT-1's builder | | S |  |
| 662 | SRF-IDEMPOTENTCLEANUP-1 | `idempotency_in_progress` is not answered for a row that the cleanup of old keys holds | found by SRF-IDEMPOTENTLOCKWAIT-1's builder, from reading only | | S |  |
| 663 | SRF-BUSYCAUSE-1 | `repository_busy` keeps the database's error as its cause | found by SRF-IDEMPOTENTLOCKWAIT-1's builder | | S |  |
| 664 | SRF-RPMREVISIONBACK-1 | An RPM remote says when its upstream's metadata goes back to an older revision | found by GAP-31's builder | | S | its decision |
| 665 | SRF-REFUSEDBADGE-1 | The German mark of a refused update keeps to its column on a narrow screen | seen on GAP-31's renders | | S |  |
| 666 | SRF-RENEWWORDS-1 | The renewal of a stored copy says that its own wait ended, not that the upstream was too slow | found by SRF-CANCELCAUSECIRCUIT-1's builder | | S |  |
| 667 | SRF-ENDEDFLIGHT-1 | A client that joins a background fetch as its pass ends does not get that fetch's "request ended" | found by SRF-CANCELCAUSECIRCUIT-1's builder, from reading only | | S |  |
| 668 | SRF-SCANNERSTOP-1 | Whether a loop of the link to the scanners ends with the start-up's context | found by SRF-FLUSHORDER-2's builder | | S |  |
| 669 | SRF-DEBVIRTFLOOR-1 | A virtual Debian repository records the address a member's stored release was fetched from | found by SRF-DEBFLOORURL-1's builder | | S |  |
| 670 | SRF-ADDRESSVALIDATORS-1 | After a change of a remote's address the first request for a document sends no validators of the old copy | found by SRF-DEBFLOORURL-1's builder | | S |  |
| 671 | SRF-ADDRESSLATEFILL-1 | A document that was still being fetched from a remote's old address is not stored under the new one | found by SRF-DEBFLOORURL-1's builder | | M |  |
| 672 | SRF-ADDRESSAUDIT-1 | The audit names the old and the new address of a remote whose address changed | found by SRF-DEBFLOORURL-1's builder | | S |  |
| 673 | SRF-VIRTUALNAMES-1 | Whether the lists of names a virtual Composer or VS Code repository answers follow the caller's read permission on each member | found by GAP-81's builder, from reading only | | S | its decision |
| 674 | SRF-CLOSEDWORDS-1 | Two gap headings say "closed" while something of them is left | found by GAP-81's builder | | S |  |
| 675 | SRF-CONDAFROZENGAP-1 | The Conda gap of a frozen remote joins the one that names the same for the other formats | found by GAP-82's builder | | S |  |
| 676 | SRF-BUSYSENTENCES-1 | Four more answers with status 503 have a sentence of their own in the web | found by SRF-LOCKWAITWORDS-1's builder | | S |  |
| 677 | SRF-DEBKEYSORDER-1 | Whether a save of a Debian repository takes its locks in the order of a virtual repository's save | found while SRF-LOCKWAITWORDS-1 was decided, from reading only | | S |  |
| 678 | SRF-MEMBERSNOTICE-1 | The error notice in a virtual repository's section **Members** keeps its distance | seen on SRF-LOCKWAITWORDS-1's renders | | S |  |
| 679 | SRF-EVALTIMEOUT-1 | The job that evaluates the advisories has a time limit | found by SRF-FEEDLOOKBACK-1's builder | | S |  |
| 680 | SRF-EVENTTIMETEXT-1 | The settings and the API description say what moment the time of an audit event is | found by SRF-FEEDLOOKBACK-1's builder | | S |  |
| 681 | SRF-APKADBPAIR-1 | Whether an OpenWrt index and its signature are a pair a Bastion keeps together | found by GAP-57's builder, from reading only | | S |  |
| 682 | SRF-LOCKWAITREST-1 | The waits for another change that still answer `database_timeout` say what is busy | found by SRF-LOCKWAITWORDS-1's builder | | S |  |
| 683 | SRF-RPMBUILDRETRY-1 | Whether a failed RPM build keeps its retries while a retirement waits under the same key | found by GAP-94's builder, from reading only | | S |  |
| 684 | SRF-TOKENREPLICA-1 | After a Bastion's token is replaced, the screen shows which replica still uses the old one | found by GAP-83's builder | | S | its decision |
| 685 | SRF-DEBEOLHEADER-1 | The list of a Debian remote's suites stands as a table in German at 1024 px too | seen on a render of chain 51; older than that chain | | S |  |
| 686 | SRF-RENDERSELECTDE-1 | The checks of a landing show a screen in German whose shared component changed | found with SRF-DEBEOLHEADER-1 | | S |  |
| 687 | SRF-ADDRESSREADRETRY-1 | Two forms read the server's address again after a failed read | found by GAP-85's builder, from reading only | | S |  |
| 688 | SRF-NUGETSYMBOLWHY-1 | Who pushes a NuGet symbol package learns that it is not served, and why | found by GAP-93's builder | | S |  |
| 689 | SRF-NUGETSYMBOLTWICE-1 | A second symbol file under a key that already answers is told | found by GAP-93's builder | | S |  |
| 690 | SRF-NUGETOPENLIMITS-1 | A stored NuGet package is opened within the configured limits everywhere | found by GAP-93's builder, from reading only | | S |  |
| 691 | SRF-NUGETSTALELINES-1 | Two texts on NuGet's symbol packages say what the product does today | found by GAP-93's builder | | S |  |
| 692 | SRF-SIGNOFFKEYS-1 | Whether switching signing off withdraws the keys an npm repository serves | found by GAP-84's builder | | S | its decision |
| 693 | SRF-FAKESCOMMENT-1 | A comment in the web's test data names every preset whose limit an account lifts | found by GAP-84's builder | | S |  |
| 694 | SRF-APKTYPEBYTE-1 | Alpine's index reader refuses an entry of the old type, as the package reader does | found by GAP-92b's builder | | S |  |
| 695 | SRF-CRANLONGPATH-1 | An R package with a path that fits no plain tar header is taken | found by GAP-92b's builder | | S |  |
| 696 | SRF-NPMUNPACKEDNOTE-1 | The text of `npm.publish.max_unpacked_size` names the size of a file that no setting admits | found by GAP-92b's builder | | S |  |
| 697 | SRF-HELMPROVRETRY-1 | The upload dialog of a Helm chart offers the way on after a refused provenance file | found by GAP-86's builder, from reading only | | S |  |
| 698 | SRF-NETRCMANUAL-1 | The manual's page on Ansible says that a netrc line for the host wins over the token | found by GAP-86's builder | | S |  |
| 700 | SRF-LINKEXAMPLEWORDS-1 | Three older texts on links in an archive are worded like the shared reader's rule | found by GAP-92a's builder | | S |  |
| 701 | SRF-LINKTARGETFORM-1 | The shared tar reader's test for a relative target is read again | found by GAP-92a's builder, from reading only | | S |  |
| 702 | SRF-LASTWEEKTWICE-1 | The dialog of a file's links says a time of last week in one plain phrase | found by GAP-97's builder | | S |  |
| 703 | SRF-LINKSOFREPO-1 | A screen lists every link of a repository | found by GAP-97's builder | | S |  |
| 704 | SRF-LINKDELETEDORDER-1 | A link whose file is gone stands behind the working ones | found by GAP-97's builder | | S |  |
| 705 | SRF-RETRYSPENT-1 | A write whose repeats against a removal are used up is answered as one to send again | found by GAP-87's builder | | S |  |
| 707 | SRF-CONDAMERGECOUNT-1 | The merge of a Conda index at a request says how many records it left out | found by GAP-88's builder | | S |  |
| 708 | SRF-EXTRACTORTABLE-1 | R-API-086 lists every format whose dependencies are read | found by GAP-88's builder | | S |  |
| 709 | SRF-TXEOFRETRY-1 | A damaged stored entry read inside a transaction is not taken for a lost connection | found by GAP-56's builder | | S |  |
| 710 | SRF-RPMMOVEMEASURE-1 | What a change of an RPM repository's folder depth costs in a large repository is measured | left by GAP-56 | | S |  |
| 711 | SRF-REINDEXSTATUSWORDS-1 | The pages of CRAN and Hex name the status a reindex of them answers | found by GAP-89's builder | | S |  |
| 712 | SRF-CRANMANUALTABLE-1 | The manual's page on CRAN lists an R 4.6 binary in `.tar.gz` too | found by GAP-89's builder | | S |  |
| 713 | SRF-CRANSTATUSLINE-1 | The status of R-CRAN-025 says what is built | found by GAP-89's builder, not checked | | S |  |
| 715 | SRF-KEYGENBOUND-1 | Whether the number of signing keys made at the same time has a bound | found with SRF-KEYGENLOCK-1 | | S | its decision |
| 716 | SRF-MAPPINGPOLICYPLAN-1 | A CI mapping and the policy it names stand side by side in the code without a change in every plan | found by GAP-32's builder | | S |  |
| 717 | SRF-FIRSTKEYTX-1 | The first signing key of a repository is made before the transaction that creates the repository | left by SRF-KEYGENLOCK-1 | | S |  |
| 719 | SRF-HANDLERCUTLOG-1 | A request that its time bound ended is one problem in the log | found by SRF-KEYGENLOCK-1's builder | | S |  |
| 720 | SRF-AUDITPARTSROOM-1 | The audit event of a narrowed repository has room for its next part | found by GAP-1a's builder | | S |  |
| 721 | SRF-PRESETKEYHOOK-1 | A Debian key the shipped catalogue drops takes its "verified by" mark with it | found by GAP-1a's builder | | S |  |
| 722 | SRF-SAMECREDENTIAL-1 | Whether a credential that is saved again with the same value counts as replaced | left by GAP-1a | | S | its decision |
| 723 | SRF-REPLAYAGAIN-1 | Which repositories a second replay closes again | left by GAP-1a | | S | its decision |
| 724 | SRF-PERSONFIELDROOM-1 | The person field leaves the same room below it in a drawer as the other fields | found by GAP-69's builder | | S |  |
| 725 | SRF-DEBDESCRIBELOST-1 | The job that describes a remote's Debian file ends when the stored object is gone | found by GAP-76's builder | | S |  |
| 726 | SRF-JOBBOUNDS-2 | The other jobs that gate a release have bounds that cover their steps | left by SRF-LINTBOUND-1 | | S |  |
| 727 | SRF-BACKUPCHECKTEXT-1 | The alert of a failed platform check names every check | found by GAP-11's and GAP-11b's builders | | S |  |
| 728 | SRF-CONFIGBACKUPLINE-1 | The page of the configuration says that the two platform keys of `backup` exist | found by GAP-11b's builder | | S |  |
| 729 | SRF-CHARTDURATIONKEY-1 | The chart names the key whose duration it refuses | found by GAP-11b's builder | | S |  |
| 730 | SRF-RECOVERABLEPOINT-1 | Whether an alert tells that the oldest point PostgreSQL can be restored to is younger than the declared window | left by GAP-11b | | S | its decision |
| 731 | SRF-LATEACCOUNT-1 | What a restore does with an account that was created after the backup | left by GAP-1b | | S | its decision |
| 732 | SRF-FILTEREDTAGS-1 | A filtered image names the tags that match and folds the others | found by GAP-70's builder | | S |  |
| 733 | SRF-READBOUNDSETUP-1 | The test of a read held past the bound also holds when its set-up is slow | left by SRF-READBOUNDCLOCK-1 | | S |  |
| 734 | SRF-AUTOCLAIMCOUNT-1 | A first publish asks for the number of the repository's automatic claims without counting them | left by SRF-CLAIMSCAN-1 | | S |  |
| 735 | SRF-CLAIMLISTINDEX-1 | The reads of a repository's claims use the index of the claims made by hand | left by SRF-CLAIMREPLAY-1 | | S |  |
| 736 | SRF-REPLAYOVERLAP-1 | A claim that the replay widens is checked for overlaps, as a save checks it | found by SRF-CLAIMREPLAY-1's builder | | S |  |
| 737 | SRF-REPLAYNOTIFY-1 | A second replay writes and tells nothing about a service account that is suspended already | left by SRF-REPLAY-1 | | S |  |
| 738 | SRF-REPLAYWORDS-1 | The kinds of object say the same of an update whose object was disabled since | left by SRF-REPLAY-1 | | S |  |
| 740 | SRF-HEXPROBETWICE-1 | The connection test of a Hex remote counts its document once against the memory | found by GAP-55's builder | | S |  |
| 741 | SRF-CIOWNERVERDICT-1 | What the effective rights and the explanation of a decision say of a CI mapping agrees with the publish itself | found by GAP-66's builder | | S |  |
| 742 | SRF-HELDFOLDS-1 | A pass on demand of the layout check holds the folds while it presses | left by SRF-DEBSCRIPTSPRESS-1 | | S |  |
| 743 | SRF-DISCLOSUREPRESS-1 | The disclosures inside a page keep their toggle in place, on every screen | left by SRF-DEBSCRIPTSPRESS-1 | | S |  |
| 744 | SRF-STARCLAIMCOST-1 | The change of a claim that covers every name has a bound of its own | found by GAP-91's builder | | S |  |
| 745 | SRF-ANCHORFEED-1 | The Bastion's feed and the audit event tell a change of a trust anchor's restriction | found with SRF-ANCHORJOURNAL-1's decision | | S |  |
| 746 | SRF-ANCHORDUE-1 | The replay asks for a new check of the signatures that were invalid under the anchor it changed | found with SRF-ANCHORJOURNAL-1's decision | | S |  |
| 747 | SRF-ANCHORMARK-1 | The screen of the trust anchors marks one that a restore suspended | found with SRF-ANCHORJOURNAL-1's decision | | S |  |
| 748 | SRF-ANCHORLINE-1 | The report of a replay names a suspended trust anchor in one short line | found with SRF-ANCHORJOURNAL-1's decision | | S |  |
| 749 | SRF-ANCHORSHIPPED-1 | The update of the shipped trust anchors is journaled, where it takes something away | found with SRF-ANCHORJOURNAL-1's decision | | S |  |
| 750 | SRF-GENERICGUIDEKEEP-1 | The guide of a generic remote says that a stored file follows its upstream | found by GAP-73b's builder | | S |  |
| 751 | SRF-FLUTTERLINE-1 | The line for the Flutter SDK stands in the setup of every repository that serves its downloads | left by GAP-73b | | S |  |
| 752 | SRF-FLUTTERRULES-1 | The choice Flutter SDK allows only the folders the SDK reads | left by GAP-73b | | S | its decision |
| 753 | SRF-ONEFILELAYER-1 | A layer that packs one file offers no list of that one file | found by GAP-72a's builder | | S |  |
| 754 | SRF-TERMSEVENTKEEP-1 | The record of who confirmed an upstream's terms outlives the audit log's retention | found while GAP-79 was decided, from reading only | | S | its decision |
| 755 | SRF-CIREADSET-1 | What a CI identity may read is stated as rows, so its filtered index can be kept too | found while GAP-53 was decided, from reading only | | S |  |
| 756 | SRF-SETUPHOST-1 | The setup of a client and Cargo's publish line name a host that serves the packages | left by GAP-71b | | S |  |
| 757 | SRF-UPLOADBRIEFLY-1 | The upload button waits for the list of formats | left by GAP-71b | | S |  |
| 758 | SRF-SHADOWFORBIDDEN-1 | A first upload beside an upstream that answers `403` for a missing file | found by GAP-20a's builder | | S |  |
| 759 | SRF-SHADOWFILLSHARE-1 | The index fetch of the shadowing check and the bound per caller | left by GAP-20a | | S | its decision |
| 760 | SRF-CONDAREADCHARGE-1 | What a remote's reads and the whole compressions of a Conda index take counts against the replica's memory | left by SRF-CONDASHARDCHARGE-1 and SRF-SHARDHOST-1 | | S |  |
| 761 | SRF-STAGEBINARY-1 | The technical details of a failed stage say that an answer is binary | found by SRF-SHARDHOST-1's builder | | S |  |
| 763 | SRF-NONEWORD-1 | The German word for "None" fits the fact it stands beside in a connection test | found by SRF-SHARDHOST-1's builder | | S |  |
| 764 | SRF-COMPOSESECRET-1 | The Compose stack starts with every secret its set-up makes | found by SRF-FORMATCACHE-1's builder | | S |  |
| 765 | SRF-FORMATSCPU-1 | The tests of `internal/formats` run with several values of `-cpu` | found by SRF-FORMATCACHE-1's builder | | S |  |
| 766 | SRF-BASTIONREFETCH-1 | A kept file that turns out missing or refused is fetched once for all who wait for it | found by GAP-4b's builder | | S |  |
| 767 | SRF-RATELIMITCLASSES-1 | The RateLimit fields of an upload and of an endpoint's class keep the format's longest wait | left by GAP-43a's first change (H-2275) | | S |  |
| 768 | SRF-RATELIMITHOST-1 | The RateLimit field on a host bound to one repository keeps the format's longest wait | found beside GAP-43a, from reading only | | S |  |
| 769 | SRF-RATELIMIT503-1 | A limit's refusal that a format answers with `503` carries the RateLimit field | found by GAP-43a's builder, from reading only | | S |  |
| 774 | SRF-STAGEDDEADLINE-1 | The deadline for writing to the client that starts a fetch does not run while there is nothing to write | found by SRF-RANGESTAGED-1's builder, from reading only | | S |  |
| 776 | SRF-MEMBERADDEDFEED-1 | A Bastion learns that a virtual repository has a new member | found beside GAP-43a, from reading only | | S | its decision |
| 777 | SRF-RENDITIONWEIGHT-1 | The cache of rendered documents weighs an index by the memory it takes | found by GAP-53a's builder | | S | its decision |
| 778 | SRF-RENDITIONMIDDLE-1 | A filtered index is kept with a small cache of rendered documents too | found by GAP-53a's builder | | S | its decision |
| 779 | SRF-GCOWNCLAIMS-1 | A pass of the garbage collector is not filled by claims the run holds itself | found by SRF-GCSETTLEDRAIN-1's builder, from reading only | | S |  |
| 784 | SRF-READSETKEY-1 | The key of a read set's fingerprint is held in a type that never prints itself | found beside SRF-READSETVALIDATOR-1, from reading only | | S |  |
| 785 | SRF-CONDASTREAMSTATUS-1 | A Conda index that is filtered while it is sent opens its source before it sends the status | found by SRF-READSETVALIDATOR-1's builder | | S |  |
| 786 | SRF-CONDASKIPPEDSHOWN-1 | A screen says how many records of a Conda channel's index were left out | left by GAP-51b | | S |  |
| 787 | SRF-SPOOLSHAREFIRST-1 | The spool asks for the caller's share before it asks for its own room | found beside SRF-WINDOWSHARE-1, from reading only | | S |  |
| 788 | SRF-RELOADIDLE-1 | The walks of the render check reload a page without waiting for an idle network | found while SRF-RELOADSETTLE-1 was decided, from reading only | | S | its decision |
| 789 | SRF-ICONFONTSHIFT-1 | The icon font moves nothing on the page of a first visit | found while SRF-RELOADSETTLE-1 was decided, from reading only | | S | its decision |
| 790 | SRF-HOSTSLABELSPAN-1 | A card of the endpoints under **Hosts** names each value after its own column | found by GAP-80's builder | | S |  |
| 791 | SRF-RPMKEPTCUT-1 | A kept, cut list of an RPM repository is served after the same checks as one that is cut anew | found beside SRF-READINGWAITER-1, from reading only | | S | its decision |
| 793 | SRF-REACHKEYSETTINGS-1 | What a Bastion's endpoint keeps of an image's digests follows a change of the member's settings | found beside GAP-43a, from reading only | | S |  |
| 794 | SRF-SPELLEDCLAIM-1 | A pin rule and a claim are read, for a Docker Hub member, in that member's own names | left by SRF-SPELLEDGUARD-1 | | M | its decision |
| 795 | SRF-VIRTEXCLUDETERM-1 | The guard of a search reads the exclude patterns of the addressed virtual repository too | found beside SRF-SPELLEDGUARD-1, from reading only | | S | its decision |
| 796 | SRF-SPELLEDTESTS-1 | Five cases of the names of an official image have a test | left by SRF-SPELLEDGUARD-1 | | S |  |
| 797 | SRF-DEBOFFLINEPARSE-1 | A Debian remote that is offline queues no reading of its package lists | found by SRF-DEBPARSEASK-1's builder, from reading only | | XS |  |
| 798 | SRF-NESTEDKEYCHAIN-1 | The key of a nested virtual repository has a chain of its own | found by SRF-ROWSNESTEDGATE-1's builder, from reading only | | S |  |
| 799 | SRF-FIXEDSHAPESYSTEM-1 | The fixed read shape of a caller names the system beside a link and a certificate | found by SRF-ROWSNESTEDGATE-1's builder, from reading only | | XS |  |
| 800 | SRF-SEARCHKINDSHAPE-1 | The decision on a search and the rows that state it agree for a virtual repository that is nested and not listed | found by SRF-ROWSNESTEDGATE-1's builder, from reading only | | S |  |
| 805 | SRF-SHADOWLOSTINDEX-1 | The shadowing check fetches a stored index again whose content is lost | found beside SRF-SHADOWSUBDIR-1, from reading only | | S |  |
| 806 | SRF-SHADOWSTALEINDEX-1 | The shadowing check renews a stored index that is due | found beside SRF-SHADOWSUBDIR-1, from reading only | | S |  |
| 807 | SRF-CONDASUBDIRS-1 | The list of Conda's platforms follows the public channels | found beside SRF-SHADOWSUBDIR-1 | | S |  |
| 808 | SRF-CONDACHECKCLASSIC-1 | The shadowing check reads the names of a classic Conda index from the reading that is kept | found beside SRF-SHADOWSUBDIR-1 | | S |  |
| 809 | SRF-SHADOWLATEINDEX-1 | Names that a remote's first stored index and a local repository both hold are reported | found beside SRF-APKSHADOWDIR-1, from reading only | | M | its decision |
| 810 | SRF-APKNAMEDDIRS-1 | The check of an Alpine upload reads the folders of other architectures too | found beside SRF-APKSHADOWDIR-1 | | S |  |
| 811 | SRF-APKDIRSETTING-1 | The folders the shadowing check asks for are a setting of the remote and not of its mirror | found beside SRF-APKSHADOWDIR-1, from reading only | | S |  |
| 812 | SRF-CRANSHADOWBIN-1 | The shadowing check of CRAN reads the folders of built packages | found beside SRF-APKSHADOWDIR-1, from reading only | | S |  |
| 813 | SRF-RENEWEDCOUNT-1 | A `304` that renews a Bastion's entry for another repository keeps its count | found beside SRF-BASTIONLABEL-1, from reading only | | S |  |
| 814 | SRF-SPOOLRESERVE-1 | A download whose room on a Bastion's disk runs out | found beside SRF-BASTIONPASSFLIGHT-1 | | M | its decision |
| 815 | SRF-BOUNDVALIDATOR-1 | On a host bound to a repository a document's validator names that repository | found beside SRF-BASTIONLABEL-1, from reading only | | S |  |
| 816 | SRF-BASTIONEXTERNALHIT-1 | A Bastion answers npm's `-/external/` addresses from what it keeps | found beside SRF-BASTIONLABEL-1, from reading only | | S |  |
| 817 | SRF-BASTIONLABELTESTS-1 | Four cases of the repository a Bastion keeps an answer for have a test | left by SRF-BASTIONLABEL-1 | | S |  |
| 818 | SRF-CONDALOSTREAD-1 | A Conda read that loses the storage half-way answers "try again" | found by SRF-READINGWAITER-1's builder, from reading only | | S |  |
| 819 | SRF-CLIENTBUILDPANIC-1 | A failure in Quader's own code while a remote's upstream client is built leaves its key free | found beside SRF-READINGWAITER-1, from reading only | | XS |  |
| 820 | SRF-SHAREDREFERENCE-1 | An error that several requests share names no reference of one of them | found beside SRF-READINGWAITER-1, from reading only | | S |  |
| 821 | SRF-READINGTESTS-1 | The tests of a shared reading show that the second request was waiting | left by SRF-READINGWAITER-1 | | S |  |
| 823 | SRF-PARTFOLLOWS-1 | A request for a part follows the fetch of another replica instead of a transfer of its own | left by SRF-HOLDERPACE-1; the rest of H-2928 | | M | its decision |
| 824 | SRF-STAGEDSETTLE-1 | A replica knows how long storing a large staged file takes before it says that its fetch takes long | left by SRF-HOLDERPACE-1, from reading only | | S |  |
| 825 | SRF-WAITONTESTS-1 | The wait for another replica's background fetch has the tests it lacks | left by SRF-HOLDERPACE-1 | | M |  |
| 826 | SRF-BESIDEWHOLESTAGE-1 | A whole download beside a replica that already holds every byte | found by SRF-HOLDERPACE-1's builder, from reading only | | S | its decision |
| 827 | SRF-BOUNDENDPOLL-1 | A fetch that waits for the writer of a stage holds no fetch slot | found beside SRF-HOLDERPACE-1, from reading only | | S |  |
| 828 | SRF-FLIGHTREADS-1 | What a replica reads of another one's lock is read once | found beside SRF-HOLDERPACE-1, from reading only | | S |  |
| 829 | SRF-TROUBLESHOOTSPLIT-1 | The manual's page on troubleshooting is split | left by SRF-HOLDERPACE-1 | | S |  |
| 833 | SRF-CONDANAMEDSUBDIRS-1 | A Conda remote names the folders of its channel | left by SRF-SHADOWDOUBT-1 | | S | its decision |
| 834 | SRF-APKUNKNOWNTREE-1 | A new Alpine remote of another tree gets the tree's folders where the upstream is entered | left by SRF-APKSHADOWDIR-2 | | M | its decision |
| 835 | SRF-SHADOWABSENTSETTLE-1 | A first upload settles also beside a slowed remote that names many folders its upstream lacks | left by SRF-APKSHADOWDIR-2, from reading only | | S | its decision |
| 836 | SRF-SHADOWSETSVERSION-1 | The two readings of the stored lists are compared by more than which lists are stored | left by SRF-SHADOWDOUBT-1, from reading only | | S | its decision |
| 837 | SRF-PUBLISHPATHDOC-1 | The comment of `Caller.Publish` says which indexes a format asks for | found beside SRF-SHADOWSUBDIR-1 | | XS |  |
| 839 | SRF-ITSHARDSHARE-1 | Two runs of one shard of the integration tests in one checkout keep apart | left by SRF-COVERFLAKE-1 | | S |  |
| 840 | SRF-RENDERTABNAME-1 | Two tabs of the renders have a picture name each | found by GAP-80's builder | | XS |  |
| 841 | SRF-SETCREATEERROR-1 | The error state of the form for a new repository set is rendered | found by GAP-80's builder | | XS |  |
| 842 | SRF-COPYSHADOWPATH-1 | A copy and a restore without a file to name are undetermined for the shadowing check | left by SRF-SHADOWHELDMEMBER-1 | | S |  |
| 843 | SRF-REPLAYSETTINGLAST-1 | A second replay compares a setting with the last value set since the backup | found beside SRF-SHADOWHELDMEMBER-1, from reading only | | S | its decision |
| 844 | SRF-MIRRORNOLIST-1 | A mirror restored without a list of folders keeps packages only from the folders set since | found beside SRF-SHADOWHELDMEMBER-1, from reading only | | S | its decision |
| 845 | SRF-RESTOREJOBTESTS-1 | The tests hold a restore job's further ways and a slow runner | left by SRF-SHADOWHELDMEMBER-1 | | XS |  |
| 846 | SRF-CONDADEPENDSCHECK-1 | A Conda upload's `depends` is checked by its content too | left by GAP-95 | | S |  |
| 847 | SRF-RENDITIONSHARE-1 | Whether the cache of rendered documents has a share for each repository | found beside GAP-53b, from reading only | | S | its decision |
| 848 | SRF-CONDAFILTERREV-1 | A Conda index filtered for a caller lists the names and the rows of one revision | found beside GAP-53b, from reading only | | S | its decision |
| 849 | SRF-CONDAREQUESTETAG-1 | The `ETag` of a Conda index made for one request is the hash of its bytes alone | found beside GAP-53b, from reading only | | XS |  |
| 850 | SRF-CONDASUBDIR404-1 | Whether the `404` of a platform's folder of a virtual Conda repository goes by the names the caller is shown | found beside GAP-53b, from reading only | | S | its decision |
| 851 | SRF-CONDAMERGEPACE-1 | A merge of a virtual Conda index at a request has an interval of its own and is charged to who asks | found beside GAP-53b, from reading only | | S | its decision |
| 852 | SRF-CONDAMERGETESTS-1 | The tests hold a failing merge of a virtual Conda index beside a stored build | left by GAP-53b | | XS |  |
| 853 | SRF-CONDACOPYMARK-1 | The mark **Not checked** of a copied Conda file says what it means in a local repository | left by GAP-60a | | S |  |
| 854 | SRF-CONDACOPYSHARDS-1 | A copy of many versions of one Conda package writes the package's list once | left by GAP-60a | | M | its decision |
| 855 | SRF-CONDACOPYREADS-1 | A copy into a Conda repository reads the copied records with one statement | left by GAP-60a | | S |  |
| 856 | SRF-CONDACOPYORDER-1 | A copy into a Conda repository takes its package rows before the revision row | left by GAP-60a | | S | its decision |
| 857 | SRF-CHARGENOWSHED-1 | A request that `ChargeNow` refuses for want of memory counts as turned away | found beside GAP-60a | | XS |  |
| 858 | SRF-COPYALLHELD-1 | The copy dialog says that every target holds the version already | found beside GAP-60a | | S |  |
| 859 | SRF-COPIERLIST-1 | The page on storage names the formats that take a copy in one place | found beside GAP-60a | | XS |  |
| 860 | SRF-VALIDATORRULE-1 | One rule for all formats on whether a filtered list's `ETag` moves with a package the caller is not shown | found by GAP-54's builder | | M | its decision |
| 861 | SRF-CRANWAITERBUSY-1 | A CRAN request that waits for another one's rendering is not answered with that one's want of memory | found beside GAP-54, from reading only | | S |  |
| 862 | SRF-GEMREMOTEFILTER-1 | A branch of the filter of a RubyGems remote is reached or goes | found by GAP-54's builder | | XS |  |
| 863 | SRF-GEMMEMBERTESTS-1 | The tests and the page hold what a changed member list does to a RubyGems virtual repository's build | left by GAP-54 | | S |  |
| 864 | SRF-SHADOWCONFIGBATCH-1 | A configuration change asks a format for many held names with one question | left by SRF-SHADOWCONFIGSETS-1 | | M | its decision |
| 866 | SRF-SHADOWCHECKAUDIT-1 | The audit names the change for which package lists were fetched | found beside SRF-SHADOWCONFIGSETS-1, from reading only | | S |  |
| 867 | SRF-SHADOWOLDEVIDENCE-1 | After a new upstream address the check does not go by what the old upstream sent | found while SRF-SHADOWADDRESSCHANGE-1 was decided, from reading only | | M |  |
| 868 | SRF-SHADOWADDRESSUPSTREAM-1 | The address operations of the well-known registries ask for the names held beside them | found while SRF-SHADOWADDRESSCHANGE-1 was decided, from reading only | | S |  |
| 869 | SRF-SHADOWBATCHROUNDS-1 | Every entry of a batch that needs a confirmation gets its question | found while SRF-SHADOWVIRTUALENABLE-1 was decided, from reading only | | S |  |
| 870 | SRF-SHADOWDECIDED-1 | A record of the names a person has confirmed | found while SRF-SHADOWVIRTUALENABLE-1 was decided | | M |  |
| 871 | SRF-LIMITNOTESLANG-1 | The notes of the built-in download limits are read in the reader's language | seen in a render of chain 63 | | S |  |
| 872 | SRF-RENDERPASSSIGNIN-1 | A whole render pass does not outlast its sign-in | found by SRF-RELOADSETTLE-1's builder | | S |  |
| 873 | SRF-SHADOWBATCHFIRSTPASS-1 | A batch that will be refused asks no upstream | left by SRF-SHADOWCONFIGSETS-1 | | S |  |
| 874 | SRF-BLOCKEDUNKNOWNKEY-1 | A blocked signature whose key is not known does not say that it matches the content | found beside SRF-BADGEEXPIRED-1 | | S |  |
| 875 | SRF-BADGEENDDATE-1 | A status badge and a Bastion say that a signature has expired as soon as it has | left by SRF-BADGEEXPIRED-1 | | S | its decision |
| 876 | SRF-SHADOWSERVEDNOBODY-1 | The answer and the dialog of the shadowing check have words for a virtual repository that was switched off | left by SRF-SHADOWVIRTUALENABLE-1 | | S |  |
| 878 | SRF-SHADOWFILLDISABLED-1 | Enabling a disabled Helm, CRAN, Debian or RPM remote reads its index before the confirmation | cut from SRF-SHADOWOLDEVIDENCE-1 | | M | SRF-SHADOWOLDEVIDENCE-1 |
| 880 | SRF-DELETELATEOWNER-1 | A removed repository leaves no ownership row behind | found while SRF-REPOSAVEGATE-1 was built | | S | SRF-REPOSAVEGATE-1 |
| 881 | SRF-OWNERADDLATE-1 | An owner is not added to a repository that has gone | found by SRF-DELETELATEOWNER-1's builder | | S | SRF-DELETELATEOWNER-1 |
| 882 | SRF-BATCHLOCKORDER-1 | A batch of updates or deletes takes the locks of all its entries before the first, in the order of every other writer | found while SRF-REPOSAVEGATE-1 was built | | M |  |
| 883 | SRF-TRUSTROOTRESTORE-1 | A restore does not use older public trust roots than the ones before it | found beside SRF-ANCHORJOURNAL-1, from reading only | | M | SRF-ANCHORJOURNAL-1 |
| 884 | SRF-TRUSTFLOORRESTORE-1 | A restore does not lower the version a refresh of the trust roots may not go back behind | found while SRF-TRUSTROOTRESTORE-1 was decided, from reading only | | M | SRF-TRUSTROOTRESTORE-1 |
| 885 | SRF-TRUSTREFRESHRETRY-1 | A refresh of the trust roots that fails is tried again before the next day's run | found while SRF-TRUSTROOTRESTORE-1 was decided, from reading only | | S to M | its decision |
| 886 | SRF-ANCHORDECLAREDTEST-1 | A test holds what is journaled of a trust anchor that the configuration declares | left by SRF-ANCHORJOURNAL-1 | | S |  |
| 887 | SRF-ANCHORREPLAYSCOPE-1 | A line of the replay names the project of its trust anchor | left by SRF-ANCHORJOURNAL-1 | | S |  |
| 888 | SRF-ANCHORSIZEFORM-1 | The size of a trust anchor is checked in one form | left by SRF-ANCHORJOURNAL-1 | | S |  |
| 889 | SRF-SHADOWCREATEDREMOTE-1 | A batch that creates a remote and a virtual repository listing it runs once, and says that the names were not checked | found while SRF-SHADOWCONFIGSTORED-1 was built | | S |  |
| 890 | SRF-SHADOWTWOCHANGES-1 | Two changes of two members of one virtual repository that are stored at the same moment are checked with each other | found while SRF-SHADOWADDRESSCHANGE-1 was decided, from reading only | | M | its decision |
| 891 | SRF-SHADOWCONFIRMCHANGE-1 | A confirmation says which change it was given for | found while SRF-SHADOWADDRESSCHANGE-1 was built | | S | its decision |
| 892 | SRF-ADDRREVALIDATE-1 | A stored document is not asked for with the validators of the upstream before | found while SRF-SHADOWOLDEVIDENCE-1 was decided, from reading only | | S | its decision |
| 893 | SRF-SHADOWCREDEVIDENCE-1 | The check does not go by an index that was read with other credentials | found while SRF-SHADOWOLDEVIDENCE-1 was decided, from reading only | | S | its decision |
| 894 | SRF-SHADOWINDEXAGE-1 | The check does not go by an index of any age | found while SRF-SHADOWOLDEVIDENCE-1 was decided, from reading only | | S | its decision |
| 895 | SRF-SHADOWFILLOUTCOME-1 | The confirmation dialog says why an index could not be read | found while SRF-SHADOWFILLDISABLED-1 was decided | | S | its decision |
| 896 | SRF-PASSROWHELD-1 | A mirror pass does not carry the place it had reached at the former address | found while SRF-CLIENTCREDVERSION-1 was decided, from reading only | | S | its decision |
| 897 | SRF-SEALDESTINATION-1 | A stored upstream credential is bound to the host it was entered for | found while SRF-CLIENTCREDVERSION-1 was decided, from reading only | | M | its decision |
| 898 | SRF-FLIGHTFOLLOWERBUSY-1 | A download that joined another one does not end with the other's answer when the settings were saved meanwhile | left by SRF-CLIENTCREDVERSION-1 | | S |  |
| 899 | SRF-CREDTIMESREAD-1 | A change that is refused does the same work whatever its credential | found beside SRF-SHADOWCONFIGSTORED-1, from reading only | | S |  |
| 900 | SRF-ADDRESSFORMKEPT-1 | The settings form keeps a typed address after **Cancel** and after **Disable** | not checked by SRF-SHADOWADDRESSCHANGE-1's builder | | S |  |
| 901 | SRF-FILLUPSTREAMMOVED-1 | A download stores nothing once the upstream it asked is no longer the repository's | found while SRF-REPOSAVEGATE-1 was built | | S | SRF-RETIRELATEFILL-1 |
| 902 | SRF-RETIRELATEFILL-1 | What a late download stores into a well-known repository that is being retired, or whose cache was switched off, is read | found while SRF-REPOSAVEGATE-1 was built, from reading only | | S |  |
| 903 | SRF-QUEUEBUSYWORDS-1 | A download the queue runs says that the repository was busy, as a request's download does | found while SRF-REPOSAVEGATE-1 was built | | S | SRF-FILLUPSTREAMMOVED-1 |
| 904 | SRF-DEBSTEPSETTINGS-1 | A save of a local Debian repository no longer waits for every open upload | found while SRF-REPOSAVEGATE-1 was built | | M | SRF-BATCHLOCKORDER-1 |
| 905 | SRF-DEBSUITECOUNT-1 | Two uploads that each add a suite keep the bound of the suites together | found while SRF-REPOSAVEGATE-1 was built | | S |  |
| 906 | SRF-SAVEGATETESTS-1 | The changes of several well-known repositories, and the deletion of a virtual one, are tested beside an open write | found while SRF-REPOSAVEGATE-1 was built | | S |  |
| 907 | SRF-SHAREHOLDERS-1 | A save of a repository's settings does not wait for a grant or for the clean-up of a remote's cache | found while SRF-REPOSAVEGATE-1 was built | | S | its decision |
| 908 | SRF-IMAGESCOPEREAD-1 | The detection of an image reads its scope again when it applies a scan | found while SRF-REPOSAVEGATE-1 was built, from reading only | | S |  |
| 909 | SRF-EXPOSURELATERULE-1 | An exposure rule is not created for a repository that is being removed | found by SRF-DELETELATEOWNER-1's builder, from reading only | | S |  |
| 912 | SRF-UPSTREAMKEYSRECHECK-1 | A change of a remote's signing keys asks for a new check of what was checked with the old ones | found by SRF-SETTINGSREADERS-1's builder, from reading only | | M | SRF-TRUSTROOTRESTORE-1 |
| 913 | SRF-EXAMINEDRETENTIONREAD-1 | The clean-up of examined versions reads the retention and the delivery rules again before it removes | found while SRF-SWEEPRETENTIONREAD-1 was decided, from reading only | | S |  |
| 914 | SRF-OCIRETENTIONFIRSTSET-1 | The first change of the installation-wide retention of untagged images is ordered with a running clean-up | found while SRF-SWEEPRETENTIONREAD-1 was decided, from reading only | | S |  |
| 915 | SRF-PURGEUNRETIRE-1 | What the removal of a retired well-known repository does beside an update that brings it back is read | found while SRF-RECONCILEPLANLOCK-1 was decided, from reading only | | S |  |
| 916 | SRF-SWITCHONRETIRED-1 | Switching on a well-known repository reads under its lock whether it is retired | found while SRF-RECONCILEPLANLOCK-1 was decided, from reading only | | S |  |
| 917 | SRF-ADDRESSDECLAREDACCOUNT-1 | A new address of a well-known repository reads the declared account under its lock | found while SRF-RECONCILEPLANLOCK-1 was decided, from reading only | | S |  |
| 918 | SRF-ATTACHKEYSRECHECK-1 | A signature that found no key is checked again when a remote that holds the key stores the same file | found while SRF-UPSTREAMKEYSRECHECK-1 was decided, from reading only | | S | its decision |
| 919 | SRF-STOREDKEYSRECHECK-1 | Whether a refreshed document of keys makes the signatures it could decide due is read | found while SRF-UPSTREAMKEYSRECHECK-1 was decided, from reading only | | S | SRF-UPSTREAMKEYSRECHECK-1 |
| 920 | SRF-BASTIONSCRIPTLABEL-1 | A Bastion's page says which architecture's file its scripts are of | left by SRF-INSTALLSCRIPTS-2 | | S |  |
| 921 | SRF-BASTIONSCRIPTTEXT-1 | A Bastion shows a script as the package carries it | left by SRF-INSTALLSCRIPTS-2 | | S | its decision |
| 922 | SRF-SCRIPTSREADTESTS-1 | The operation that reads a version's scripts is tested for a caller without access | left by SRF-INSTALLSCRIPTS-2 | | S |  |
| 923 | SRF-CIRUNNUMBERS-1 | No comment and no page of the end-to-end tests cites the number of a CI run | found by SRF-TYPEAHEADPROMPT-1's builder | | S |  |
| 924 | SRF-RPMHEADERREAL-1 | An RPM package whose header repeats an entry unchanged, or carries a long script, is read | found while SRF-INSTALLSCRIPTS-3 was built | | S | SRF-INSTALLSCRIPTS-3 |
| 925 | SRF-RPMSCRIPTFLAGS-1 | The page of an RPM package says where a script's text is expanded before it runs | found while SRF-INSTALLSCRIPTS-3 was built | | S | SRF-RPMHEADERREAL-1 |
| 926 | SRF-RPMVERSIONFILES-1 | What the details of an RPM version read has a bound over its files | found while SRF-INSTALLSCRIPTS-3 was built, from reading only | | S |  |
| 927 | SRF-DEBFORGETORDER-1 | The clean-up of a Debian remote's rows takes its locks in the order of every other writer | found while SRF-INSTALLSCRIPTS-3 was built, from reading only | | S | SRF-INSTALLSCRIPTS-3 |
| 928 | SRF-WRITEHOLDSREPO-1 | A format's write holds the repository's row from its start | found while SRF-DELETELATEOWNER-1 was decided, from reading only | | M | SRF-OWNERADDLATE-1 |
| 929 | SRF-RULESCHANGEVERSION-1 | A change of a remote's delivery rules does not refuse a client of the stored version | found while SRF-CLIENTCREDVERSION-1 was built, from reading only | | S | its decision |
| 930 | SRF-TRUSTRELEASEEVENT-1 | A release that takes something from the public trust roots is recorded as a refresh that does so is | left by SRF-TRUSTROOTRESTORE-1 | | S | SRF-TRUSTROOTRESTORE-1 |
| 931 | SRF-REPLAYEVENTTABLE-1 | The table of R-HA-054 names every event of signatures the replay reads | left by SRF-TRUSTROOTRESTORE-1 | | S |  |
| 932 | SRF-SCANNERFIXEDSTORED-1 | An update leaves a well-known scanner repository alone where nothing about it changed | found while SRF-RECONCILEPLANLOCK-1 was built | | S |  |
| 933 | SRF-SINGLEPATHREADLOCK-1 | A change of one well-known repository decides by what it reads under its lock | found beside SRF-RECONCILEPLANLOCK-1, from reading only | | S | its decision |
| 934 | SRF-OCISETTINGWAITWORDS-1 | A save of the installation's retention of untagged images says that it waited for a removal | left by SRF-SWEEPRETENTIONREAD-1 | | S |  |

### The order of the follow-ups

The owner on 2026-12-25: "Ich will das du alles fertig baust, auch was du jetzt unterwegs noch gefunden hast." and "Okay, dann
bitte alles was du unterwegs gefunden hast einplanen und umsetzen." ([decisions.md](../decisions.md)). So a planner read every
open row on that day: 240 of them, 180 to build in 44 bundles, 51 to decide first in eleven groups, 1 that needs his answer and
8 that need no work. The six rows of the nightly run became a bundle of their own, and two rows about the charts' readiness and
the image build a twelfth group. All twelve groups are decided since the same day, and nothing in them waits for him; what he is
told of each stands in its frame. On the same day he released all of it until W-42 starts: "Alles bis W42 freigegeben"
([decisions.md](../decisions.md#2026-12-25--everything-until-the-start-of-w-42-is-released)). Ten of the bundles have landed
since, the last of them CONDA with chain 59. The queue holds 654 rows now: 136 in the 34 bundles below, 33 that were decided,
and 485 found since or beside them. What becomes a row from 2026-12-29 on stands in
[rules.md](../rules.md#7--pace-nights-and-plan-upkeep).

A bundle goes to one builder, with a commit for each row and one gate for all. A row that needs another first says so in the
queue's column "After"; the column here says the same of whole bundles. Bundles that change the same files do not run side by
side. One lane is serial, the shared readers of archives (`internal/formats/untrusted`): FAILWORDS, REALFILES, CHARGE-3, then
SRF-RATIOSLACK-1 with SRF-RATIOPASSED-1, then SRF-DECODERCHARGE-1. At most one bundle with a migration goes into one landing
where it can be helped.

| Bundle | Rows | Order |
|---|---|---|
| REALFILES | SRF-PUBENTRIES-1, SRF-LONGTEXT-1, SRF-CHECKSUMNAME-1, SRF-MAVENPREFIX-1, SRF-LONGNAME-1 | after FAILWORDS |
| FAILWORDS | SRF-BOUNDSENTENCE-1, SRF-CATWORDING-1, SRF-OLLKEY-1 |  |
| BOUNDWORDS | SRF-BOUNDKEYS-1, SRF-BOUNDWHO-1, SRF-BUSYTEXT-1, SRF-ANSROLES-1 | after FAILWORDS |
| RPMLOCK | SRF-RPMPRECOMMIT-1 |  |
| RPMDEB | SRF-RPMVIRTREMOTE-1, SRF-RPMNOLIST-1, SRF-RPMSTAGE-1, SRF-CUTREPEAT-1, SRF-DEBFAILNAME-1, SRF-DEBFINDCONTROL-1 |  |
| EXPLAIN | SRF-EXPLAIN-1, SRF-EXPLAINEP-1, SRF-REQNAME-1, SRF-CIGRANT-1, SRF-IPV6FOLD-1 |  |
| ASKS | SRF-MANAGEASK-1, SRF-ADDRSHARED-1, SRF-LIMITPLACE-1 |  |
| READERS | SRF-TWINNAMES-1, SRF-NPMREPOURL-1, SRF-FORMBOUND-1, SRF-RSAMAX-1, SRF-READMEAUTH-1 |  |
| COPY | SRF-COPYSCAN-1, SRF-COPYBLOB-1, SRF-COPYNAME-1, SRF-COMPANION-1, SRF-NUGETCOPYCHECK-1 |  |
| FILESDOCS | SRF-FILESDOCS-1 |  |
| PANIC | SRF-PANIC-1, SRF-CLEANLOCK-1 |  |
| AGENT | SRF-AGENTTOKENS-1, SRF-AGENTNULL-1, SRF-AGENTHEAD-1, SRF-AGENTPANEL-1, SRF-AGENTTEST-1 |  |
| CLAIMS | SRF-CLAIMWRITETIME-1, SRF-CLAIMREPLAYKIND-1 | the rest of the bundle landed with chain 57 |
| ROWTEXT | SRF-TEXT-3, SRF-JOURNALBYTES-1, SRF-ANSNAMELEN-1, SRF-LISTEDPATH-1 |  |
| KEYTEXT | SRF-KEYTEXT-1 |  |
| CHARGE-1 | SRF-FILLCHARGE-1, SRF-COMPOSERLOCAL-1 |  |
| CHARGE-2 | SRF-MEM-2, SRF-NUGETMIRROR-1, SRF-QUERYBODYCHARGE-1 |  |
| CHARGE-3 | SRF-READCHARGE-1, SRF-PARSECHARGE-1, SRF-OLLREFS-1, SRF-ANSMEM-1 | after REALFILES |
| CHARGE-4 | SRF-GEMSMEM-1, SRF-PYPIURLMAP-1 |  |
| COPYBATCH | SRF-COPYBATCH-1 | after COPY |
| ALERTS | SRF-TLSALERT-1, SRF-PROXYALERT-1, SRF-HEADSTAGE-1, SRF-GONELOG-1 |  |
| APKB | SRF-APKSTAGE-1, SRF-APKSTOREDOF-1, SRF-APKDIRCOUNT-1, SRF-APKLEDGER-1 |  |
| VERSIONPAGE | SRF-NOFACTS-1, SRF-UNREADPAGE-1, SRF-SCANREASON-1, SRF-SCHEMEWORDS-1, SRF-SIGNERNAME-1, SRF-LONGTITLE-1, SRF-ORIGINLINE-1 |  |
| REPOFORM | SRF-KEYFIELDMONO-1, SRF-ROWERRORSTAYS-1, SRF-HEADERNAMETEXT-1, SRF-GEMPATHUI-1, SRF-QUEUETABS-1, SRF-FILEWHY-1 |  |
| NAMESUI | SRF-NAMESWHY-1, SRF-APPLIESCUT-1, SRF-NAMESPACELIST-1, SRF-KEYLENGTH-1, SRF-FIELDBOUND-1 |  |
| ADMINUI | SRF-GROUPUI-1, SRF-BAKUI-1, SRF-OWNERHINT-1, SRF-DRAFTMARKED-1, SRF-WEBKITSTYLE-1 |  |
| CLEANCI | SRF-CLEANFULL-1, SRF-CLEANHEAD-1, SRF-RULEDESC-1, SRF-ANCHORTEXT-1, SRF-CODECOMMENT-1, SRF-GITLABIF-1 |  |
| TESTS-1 | SRF-AUDITCOUNT-1, SRF-AUDITTRIGGER-1, SRF-STUBRACE-1, SRF-STOREGRACE-1, SRF-OCISLEEPS-1 |  |
| TESTS-2 | SRF-TESTCLOCK-1, SRF-NPMVIRTUAL-1, SRF-SHOTKEYAGE-1, SRF-SCANSEED-1 |  |
| CI | SRF-ACTIONPIN-1, SRF-RENOVATEPRS-1, SRF-HELMINDEXDROP-1, SRF-TFRELEASECHECK-1, SRF-LOGINSTAMP-1, SRF-NODEPINONE-1 |  |
| APITEXT | SRF-SUGGESTTEXT-1, SRF-MOVETEXT-1, SRF-SETSTEXT-1, SRF-CONNTESTTEXT-1, SRF-HEXSENTENCE-1, SRF-ROLEDASH-1 |  |
| DOCS | SRF-ATTESTTEXT-1, SRF-FILESTEXT-1, SRF-RSAKEYGAP-1, SRF-LAYERWORDS-1, SRF-HEXDOCS-1, SRF-CONTRACTRULE-1, SRF-TESTCOST-1, SRF-FILLCHECKLIST-1, SRF-WIKICOMMENT-1 |  |
| MANUAL | SRF-CRANMANUAL-1, SRF-MANUALSPLIT-1, SRF-HFMANUAL-1 |  |
| READING | SRF-INDEXSUM-TRACE-1, SRF-PLANWIDER-1 |  |

**The decided packages** need no bundle: each is one builder's, two rows in one package where the frame says so.
SRF-FETCHSLOTSHARE-1 landed with chain 47, SRF-STAGEDNOLENGTH-1 with chain 48 and SRF-ANCHOREXPIRY-1, SRF-READERDEADLINE-1,
SRF-MEMBERPROBEWAIT-1, SRF-GEMSBUILDTRIGGER-1, SRF-GEMSINDEXWAIT-1 and SRF-FLUSHORDER-1 with chain 50, SRF-REPOSAVELOCK-1 and
SRF-IDEMPOTENTLOCKWAIT-1 with chain 51, SRF-CANCELCAUSECIRCUIT-1, SRF-SHADOWTOKENRETRY-1, SRF-FLUSHORDER-2, SRF-DEBFLOORURL-1,
SRF-LOCKWAITWORDS-1, SRF-TIMEOUTSENTENCES-1 and SRF-FEEDLOOKBACK-1 with chain 52, and the others of the deciding round follow in
the order below. SRF-ENTRIESMEASURE-1 waits for the owner's contact. SRF-CONANWAIT-1, SRF-GEMHYPHEN-1, SRF-THROTTLEREPEAT-1 and,
since SRF-RANGEWAIT-1 has landed, SRF-FIRSTREFUSAL-1 are free to start too; SRF-DEBBUILDMEM-1, SRF-RPMBUILDSTREAM-1 and
SRF-VIRTSHARED-1 follow one another.

**Found since, in no bundle yet** (473): SRF-ADDRESSAUDIT-1, SRF-ADDRESSDECLAREDACCOUNT-1, SRF-ADDRESSFORMKEPT-1,
SRF-ADDRESSLATEFILL-1, SRF-ADDRESSREADRETRY-1, SRF-ADDRESSVALIDATORS-1, SRF-ADDRREVALIDATE-1, SRF-AGENTREPLYSIZE-1,
SRF-ANALYSERREVISION-1, SRF-ANCHORDECLAREDTEST-1, SRF-ANCHORDUE-1, SRF-ANCHORFEED-1, SRF-ANCHORLINE-1, SRF-ANCHORMARK-1,
SRF-ANCHORREPLAYSCOPE-1, SRF-ANCHORSHIPPED-1, SRF-ANCHORSIZEFORM-1, SRF-ANSIBLEROLENAME-1, SRF-APKADBPAIR-1,
SRF-APKDIRSETTING-1, SRF-APKDRAIN-1, SRF-APKLINEWORDS-1, SRF-APKMEMBERFAIL-1, SRF-APKMERGETOLD-1, SRF-APKMISMATCHWORDS-1,
SRF-APKNAMEDDIRS-1, SRF-APKSKIPPEDSHOWN-1, SRF-APKSTALEROWS-1, SRF-APKTYPEBYTE-1, SRF-APKUNKNOWNTREE-1, SRF-APKV3CHARGE-1,
SRF-APKVERSIONTEXT-1, SRF-ARCHIVEBOUNDSAID-1, SRF-ARTIFACTFILES-1, SRF-ATTACHKEYSRECHECK-1, SRF-ATTESTHOST-1,
SRF-AUDITCOLUMNS-1, SRF-AUDITPARTSROOM-1, SRF-AUDITSCHEMATEST-1, SRF-AUTOCLAIMCOUNT-1, SRF-AUTOCLAIMEVAL-1,
SRF-BACKUPCHECKTEXT-1, SRF-BACKUPQUERYNOTE-1, SRF-BACKUPREADERNOTE-1, SRF-BADGEENDDATE-1, SRF-BASEVENTID-1,
SRF-BASTIONCERTLOG-1, SRF-BASTIONCONTACTROWS-1, SRF-BASTIONEXTERNALHIT-1, SRF-BASTIONLABELTESTS-1, SRF-BASTIONMEMLIMIT-1,
SRF-BASTIONNOTES-1, SRF-BASTIONREFETCH-1, SRF-BASTIONSCRIPTLABEL-1, SRF-BASTIONSCRIPTTEXT-1, SRF-BASTIONSIMILAR-1,
SRF-BATCHLOCKORDER-1, SRF-BESIDEWHOLESTAGE-1, SRF-BLOBWINDOW-1, SRF-BLOCKEDUNKNOWNKEY-1, SRF-BOUNDENDPOLL-1,
SRF-BOUNDVALIDATOR-1, SRF-BUILDKITPIN-1, SRF-BUILDRERUNTAGS-1, SRF-BUSYCAUSE-1, SRF-BUSYSENTENCES-1, SRF-CACHEBUDGETS-1,
SRF-CALLERSHAREKEY-1, SRF-CATALOGUECANON-1, SRF-CATREVOKEOPEN-1, SRF-CATSINGLEREAD-1, SRF-CHARGEADMIN-1, SRF-CHARGENOWSHED-1,
SRF-CHARTDURATIONKEY-1, SRF-CHARTFETCHDEPTH-1, SRF-CHECKSUMREADAUDIT-1, SRF-CIOWNERVERDICT-1, SRF-CIRCUITREASON-1,
SRF-CIREADSET-1, SRF-CIRUNNUMBERS-1, SRF-CLAIMLISTINDEX-1, SRF-CLAMDMEMSLOTS-1, SRF-CLIENTBUILDPANIC-1, SRF-CLOSEDWORDS-1,
SRF-COLLAPSEDSTATUS-1, SRF-COLLAPSETIMEOUT-1, SRF-COLLECTIONROLEDOC-1, SRF-COMMITWORD-1, SRF-COMPOSEMEM-1, SRF-COMPOSESECRET-1,
SRF-CONANPINCHECK-1, SRF-CONANRATIOWORDS-1, SRF-CONANREVBADGE-1, SRF-CONANRULEFORM-1, SRF-CONDACHECKCLASSIC-1,
SRF-CONDACOPYMARK-1, SRF-CONDACOPYORDER-1, SRF-CONDACOPYREADS-1, SRF-CONDACOPYSHARDS-1, SRF-CONDADEPENDSCHECK-1,
SRF-CONDADEPTH-1, SRF-CONDAFILTERREV-1, SRF-CONDAFROZENGAP-1, SRF-CONDALOSTREAD-1, SRF-CONDAMERGECOUNT-1, SRF-CONDAMERGEPACE-1,
SRF-CONDAMERGETESTS-1, SRF-CONDANAMEDSUBDIRS-1, SRF-CONDANAMESBOUND-1, SRF-CONDAREADCHARGE-1, SRF-CONDAREQUESTETAG-1,
SRF-CONDASKIPPEDSHOWN-1, SRF-CONDASTREAMSTATUS-1, SRF-CONDASUBDIR404-1, SRF-CONDASUBDIRS-1, SRF-CONFIGBACKUPLINE-1,
SRF-CONFIGKEYREADER-1, SRF-COPIERLIST-1, SRF-COPYALLHELD-1, SRF-COPYAUDITTWICE-1, SRF-COPYFETCHDETAILS-1, SRF-COPYFETCHORDER-1,
SRF-COPYREFUSALWORDS-1, SRF-COPYSHADOWPATH-1, SRF-COPYSHADOWSAY-1, SRF-COUNTTARGZ-1, SRF-CRANLONGPATH-1, SRF-CRANMANUALTABLE-1,
SRF-CRANSHADOWBIN-1, SRF-CRANSTATUSLINE-1, SRF-CRANWAITERBUSY-1, SRF-CREDTIMESREAD-1, SRF-DEADLINEANSWER-1,
SRF-DEBARCHIVECHOICE-1, SRF-DEBCONTENTSPAGE-1, SRF-DEBDESCRIBEBOUND-1, SRF-DEBDESCRIBELOST-1, SRF-DEBEOLHEADER-1,
SRF-DEBEXPIREDOFF-1, SRF-DEBFORGETORDER-1, SRF-DEBKEYCHECK-1, SRF-DEBKEYSORDER-1, SRF-DEBMIRRORNOTE-1, SRF-DEBOFFLINEPARSE-1,
SRF-DEBREMOTEFIELDS-1, SRF-DEBREMOVELOCK-1, SRF-DEBSTEPSETTINGS-1, SRF-DEBSUITECOUNT-1, SRF-DEBTESTWRONGKEY-1,
SRF-DEBTEXTCONTROLS-1, SRF-DEBTRASHCOORD-1, SRF-DEBUNREADVER-1, SRF-DEBVIRTFLOOR-1, SRF-DELETELATEOWNER-1, SRF-DETACHHOOKS-1,
SRF-DIGESTTOLD-1, SRF-DISCLOSUREPRESS-1, SRF-DOCSIMAGESCAN-1, SRF-ENDEDFLIGHT-1, SRF-ENDPOINTPAGEADDR-1, SRF-ENTRYBOUNDNAME-1,
SRF-EPOCHMEASURE-1, SRF-EVALTIMEOUT-1, SRF-EVENTTIMETEXT-1, SRF-EXAMINEDRETENTIONREAD-1, SRF-EXPIREDWALKS-1,
SRF-EXPOSURELATERULE-1, SRF-EXPOSUREPATTERNCODE-1, SRF-EXTRACTORTABLE-1, SRF-FAKESCOMMENT-1, SRF-FEEDSCRUB-1,
SRF-FETCHOFFWARN-1, SRF-FETCHQUEUEALERT-1, SRF-FILESRULENAME-1, SRF-FILLUPSTREAMMOVED-1, SRF-FILTEREDTAGS-1,
SRF-FINDBEFOREBOUND-1, SRF-FIRSTKEYTX-1, SRF-FIXEDSHAPESYSTEM-1, SRF-FLIGHTFOLLOWERBUSY-1, SRF-FLIGHTREADS-1, SRF-FLUTTERLINE-1,
SRF-FLUTTERRULES-1, SRF-FOLDSTRIP-1, SRF-FORMATSCPU-1, SRF-FULLWORDS-1, SRF-FUZZCORPUS-1, SRF-FUZZREST-1, SRF-FUZZSHRINK-1,
SRF-GCOWNCLAIMS-1, SRF-GEMBUILDBURST-1, SRF-GEMCOPYBUILDS-1, SRF-GEMMEMBERTESTS-1, SRF-GEMREMOTEFILTER-1,
SRF-GEMREMOTESPELLING-1, SRF-GEMSFETCHMISSING-1, SRF-GEMSREADWHOLE-1, SRF-GEMUNREADSPELLING-1, SRF-GEMYANKEDFILE-1,
SRF-GENERIC502ROW-1, SRF-GENERICGUIDEKEEP-1, SRF-GENERICHEADREDIRECT-1, SRF-GOCOPYOWNERNOTE-1, SRF-GOPUBLISHLINE-1,
SRF-GOSUMLONGKEY-1, SRF-GOSUMPAGE-1, SRF-GOSUMSAMENAME-1, SRF-GOTOOLCHAINRECORD-1, SRF-HANDLERCUTLOG-1, SRF-HEADHELD-1,
SRF-HELDFOLDS-1, SRF-HELMPROVREQUIRE-1, SRF-HELMPROVRETRY-1, SRF-HELMSETUPTIMEOUT-1, SRF-HEXPROBETWICE-1, SRF-HFGITHASH-1,
SRF-HFMOVEDREFS-1, SRF-HFMOVEDSHOWN-1, SRF-HFPATHSINFO-1, SRF-HFREFBIDI-1, SRF-HOSTSLABELSPAN-1, SRF-ICONFONTSHIFT-1,
SRF-IDEMPOTENTCLEANUP-1, SRF-IDEMPOTENTEXPIRED-1, SRF-IMAGEGOPROCS-1, SRF-IMAGENPMRETRY-1, SRF-IMAGESCOPEREAD-1,
SRF-ISSUERUSERINFO-1, SRF-ITSHARDSHARE-1, SRF-JOBBOUNDS-2, SRF-JOBLIBFOREST-1, SRF-JOURNALREADERS-1, SRF-KEPTFINDLIMITS-1,
SRF-KEYEXPIRYSOON-1, SRF-KEYGENBOUND-1, SRF-KITFORMS-1, SRF-LASTWEEKTWICE-1, SRF-LATEACCOUNT-1, SRF-LEADREMOVED-1,
SRF-LIMITNOTESLANG-1, SRF-LINKDELETEDORDER-1, SRF-LINKEXAMPLEWORDS-1, SRF-LINKREPLACEDTEXT-1, SRF-LINKSOFREPO-1,
SRF-LINKTARGETFORM-1, SRF-LOADERBACKFAIL-1, SRF-LOCKWAITREST-1, SRF-LOGEVENTLINE-1, SRF-MALMETRICNAMES-1,
SRF-MALWARELIMITTEXT-1, SRF-MANUALLIMITS-1, SRF-MANUALROOM-1, SRF-MAPPINGPOLICYPLAN-1, SRF-MARKENDEVAL-1, SRF-MARKSJOURNAL-1,
SRF-MAVENPROCESSORS-1, SRF-MEMBERADDEDFEED-1, SRF-MEMBERSNOTICE-1, SRF-MIRRORNOLIST-1, SRF-MIRRORSTOREDGATE-1,
SRF-MODELMEASURE-1, SRF-NESTEDKEYCHAIN-1, SRF-NESTEDSHARE-1, SRF-NETRCMANUAL-1, SRF-NIGHTLYIMAGES-1, SRF-NIGHTTRACE-1,
SRF-NONEWORD-1, SRF-NPMALLOWSCRIPTS-1, SRF-NPMPLAINTARUI-1, SRF-NPMUNPACKEDNOTE-1, SRF-NUGETOPENLIMITS-1, SRF-NUGETREGID-1,
SRF-NUGETSTALELINES-1, SRF-NUGETSYMBOLTWICE-1, SRF-NUGETSYMBOLWHY-1, SRF-NUGETVULNPREPARE-1, SRF-NUPKGSIZE-1,
SRF-OCIRETENTIONFIRSTSET-1, SRF-OCISETTINGWAITWORDS-1, SRF-OLDARTIFACTCONFIG-1, SRF-OLDJOBLIB-1, SRF-OLLAMAPATHWRITE-1,
SRF-ONEFILELAYER-1, SRF-OWNERADDLATE-1, SRF-PACEWAITSHOWN-1, SRF-PARALLELMEASURE-1, SRF-PARTFOLLOWS-1, SRF-PASSROWHELD-1,
SRF-PATCHNULLLIMIT-1, SRF-PATHWORDS-1, SRF-PERSONFIELDROOM-1, SRF-PINREADERS-1, SRF-PREEMPTEDWORDS-1, SRF-PRESETKEYHOOK-1,
SRF-PUBHOOKS-1, SRF-PUBLISHPATHDOC-1, SRF-PUBNAMEGONE-1, SRF-PUBPINREMIND-1, SRF-PUBUNREAD-1, SRF-PUBYAMLFLOW-1,
SRF-PURGEUNRETIRE-1, SRF-PYPIDEADLINE-1, SRF-QUEUEBUSYWORDS-1, SRF-RANGEBACKGROUND-1, SRF-RATELIMIT503-1,
SRF-RATELIMITCLASSES-1, SRF-RATELIMITHOST-1, SRF-REACHKEYSETTINGS-1, SRF-READBOUNDSETUP-1, SRF-READINGTESTS-1, SRF-READSETKEY-1,
SRF-RECOVERABLEPOINT-1, SRF-REFILLLIMIT-1, SRF-REFUSEDBADGE-1, SRF-REINDEXSTATUSWORDS-1, SRF-REJECTEDHELP-1, SRF-RELOADIDLE-1,
SRF-RELOADLOGORDER-1, SRF-REMOTELEFTOVERKIT-1, SRF-RENDERKEYS-1, SRF-RENDERPASSSIGNIN-1, SRF-RENDERSELECT-1,
SRF-RENDERSELECTDE-1, SRF-RENDERTABNAME-1, SRF-RENDITIONKEY-1, SRF-RENDITIONMIDDLE-1, SRF-RENDITIONSHARE-1,
SRF-RENDITIONWEIGHT-1, SRF-RENEWEDCOUNT-1, SRF-RENEWWORDS-1, SRF-REPLAYAGAIN-1, SRF-REPLAYEVENTTABLE-1, SRF-REPLAYNOTIFY-1,
SRF-REPLAYOVERLAP-1, SRF-REPLAYSETTINGLAST-1, SRF-REPLAYWORDS-1, SRF-REPOIMAGEORDER-1, SRF-RESTOREJOBTESTS-1,
SRF-RETIRELATEFILL-1, SRF-RETRYSPENT-1, SRF-ROLLOUTSCANNER-1, SRF-ROTATEHINT-1, SRF-ROWSINTX-1, SRF-RPMBUILDRETRY-1,
SRF-RPMDISTRONAME-1, SRF-RPMHEADERREAL-1, SRF-RPMKEPTCUT-1, SRF-RPMMOVEMEASURE-1, SRF-RPMREVISIONBACK-1, SRF-RPMROOTTEXT-1,
SRF-RPMSCRIPTFLAGS-1, SRF-RPMSHA224ROW-1, SRF-RPMSHADOWLEFTOUT-1, SRF-RPMUNLISTEDRULE-1, SRF-RPMVERSIONFILES-1,
SRF-RPMVIRTNEGATIVE-1, SRF-RSAANCHORMAX-1, SRF-RULESCHANGEVERSION-1, SRF-RUSTSECLICENSE-1, SRF-SAMECREDENTIAL-1,
SRF-SAVEGATETESTS-1, SRF-SCANMISSINGCALL-1, SRF-SCANNERFIXEDSTORED-1, SRF-SCANNERLINE-1, SRF-SCANNERSTOP-1,
SRF-SCANSECONDREADAFTERLIMIT-1, SRF-SCANSPENTWORDS-1, SRF-SCANTIMEVALUE-1, SRF-SCOUTTOKEN-1, SRF-SCRIPTSREADTESTS-1,
SRF-SCRUBMEMBERNAMES-1, SRF-SCRUBTOKEN-1, SRF-SEALDESTINATION-1, SRF-SEARCHKINDSHAPE-1, SRF-SERVEREADS-1, SRF-SERVINGDEFAULTS-1,
SRF-SETCREATEERROR-1, SRF-SETUPHOST-1, SRF-SHADOWABSENTSETTLE-1, SRF-SHADOWADDRESSUPSTREAM-1, SRF-SHADOWBATCHFIRSTPASS-1,
SRF-SHADOWBATCHROUNDS-1, SRF-SHADOWCHECKAUDIT-1, SRF-SHADOWCHECKWORDS-1, SRF-SHADOWCONFIGBATCH-1, SRF-SHADOWCONFIRMCHANGE-1,
SRF-SHADOWCOUNT-1, SRF-SHADOWCREATEDREMOTE-1, SRF-SHADOWCREDEVIDENCE-1, SRF-SHADOWDECIDED-1, SRF-SHADOWEDWORDS-1,
SRF-SHADOWFILLDISABLED-1, SRF-SHADOWFILLOUTCOME-1, SRF-SHADOWFILLSHARE-1, SRF-SHADOWFORBIDDEN-1, SRF-SHADOWINDEXAGE-1,
SRF-SHADOWLATEINDEX-1, SRF-SHADOWLOSTINDEX-1, SRF-SHADOWOLDEVIDENCE-1, SRF-SHADOWSERVEDNOBODY-1, SRF-SHADOWSETSVERSION-1,
SRF-SHADOWSTALEINDEX-1, SRF-SHADOWTWOCHANGES-1, SRF-SHAREDREFERENCE-1, SRF-SHAREHOLDERS-1, SRF-SIGFETCHLONGPATH-1,
SRF-SIGHINTSAME-1, SRF-SIGNOFFKEYS-1, SRF-SIGRECHECK-1, SRF-SIGSTOREANCHORNAME-1, SRF-SIMILARTABS-1, SRF-SINGLEPATHREADLOCK-1,
SRF-SPECTYPES-1, SRF-SPECVALUESDRIFT-1, SRF-SPELLEDCLAIM-1, SRF-SPELLEDTESTS-1, SRF-SPLITATTEMPT-1, SRF-SPOOLRESERVE-1,
SRF-SPOOLSHAREFIRST-1, SRF-SPOOLWHO-1, SRF-STAGEBINARY-1, SRF-STAGEDDEADLINE-1, SRF-STAGEDENCODED-1, SRF-STAGEDPACE-1,
SRF-STAGEDPARTS-1, SRF-STAGEDREFUSAL-1, SRF-STAGEDSETTLE-1, SRF-STARCLAIMCOST-1, SRF-STOREDKEYSRECHECK-1, SRF-STREAMDEADLINE-1,
SRF-STUBLENGTH-1, SRF-SWITCHONRETIRED-1, SRF-TERMSEVENTKEEP-1, SRF-TESTOFFERKEY-1, SRF-TESTSUMMARYWRAP-1, SRF-TESTWAITS-2,
SRF-TFBACKGROUNDREASK-1, SRF-TFDOCSFILL-1, SRF-TFLOGINFOLD-1, SRF-TFNOPACE-1, SRF-TFPROVISIONERS-1, SRF-TFSHADOWLATE-1,
SRF-TFSTOREDGRANT-1, SRF-TOKENHASHDUP-1, SRF-TOKENREPLICA-1, SRF-TOKENTYPESEMPTY-1, SRF-TRASHFILESLINE-1,
SRF-TROUBLESHOOTSPLIT-1, SRF-TRUSTFLOORRESTORE-1, SRF-TRUSTREFRESHRETRY-1, SRF-TRUSTRELEASEEVENT-1, SRF-TRUSTROOTRESTORE-1,
SRF-TXEOFRETRY-1, SRF-UPLOADBRIEFLY-1, SRF-UPSTREAMKEYSRECHECK-1, SRF-V2FEEDPAGES-1, SRF-VALIDATORRULE-1, SRF-VERIFIERNOTEDE-1,
SRF-VIRTDELETEWORDS-1, SRF-VIRTEXCLUDETERM-1, SRF-VIRTUALDIGESTHELD-1, SRF-VIRTUALNAMES-1, SRF-VIRTUALQUEUE-1,
SRF-VSXVERSIONSSHAPE-1, SRF-VULNCLAIM-1, SRF-WAITONTESTS-1, SRF-WEBAUDIT-1, SRF-WRITECLASSFORMATS-1, SRF-WRITEHOLDSREPO-1,
SRF-WRITEWATCHRACE-1, SRF-YAMLDIRECT-1, SRF-ZIPOPENDEADLINE-1 and SRF-ZIPREADONCE-1. Each joins the bundle or the package whose
files it changes. SRF-APKRESTORERACE-1 is read again before anything is built; SRF-GOSUMPROOFS-1, SRF-SCRIPTRULE-1,
SRF-LINKSOFREPO-1 and SRF-SHADOWDECIDED-1 are features; whether each is built is decided by the
[decision pipeline](../decision-pipeline.md). SRF-COPYDEPLOY-1, SRF-COPYCONFIRM-1 and SRF-RESTORECLAIM-1 are free to start,
since SRF-COPYFIRSTPUBLISH-1 has landed; SRF-MAVENENTRIES-1 follows SRF-ENTRIESMEASURE-1; SRF-SPARSECHECK-1, SRF-GEMEMPTYINFO-1,
SRF-SLOTQUEUEORDER-1, SRF-MOUNTAUDIT-1, SRF-RPMREVISIONBACK-1, SRF-VIRTUALNAMES-1, SRF-TOKENREPLICA-1, SRF-SIGNOFFKEYS-1,
SRF-KEYGENBOUND-1, SRF-SAMECREDENTIAL-1, SRF-REPLAYAGAIN-1, SRF-RECOVERABLEPOINT-1, SRF-LATEACCOUNT-1, SRF-FLUTTERRULES-1,
SRF-TERMSEVENTKEEP-1, SRF-SHADOWFILLSHARE-1, SRF-MEMBERADDEDFEED-1, SRF-RENDITIONWEIGHT-1, SRF-RENDITIONMIDDLE-1,
SRF-RELOADIDLE-1, SRF-ICONFONTSHIFT-1, SRF-RPMKEPTCUT-1, SRF-SPELLEDCLAIM-1, SRF-VIRTEXCLUDETERM-1, SRF-SHADOWLATEINDEX-1,
SRF-SPOOLRESERVE-1, SRF-PARTFOLLOWS-1, SRF-BESIDEWHOLESTAGE-1, SRF-CONDANAMEDSUBDIRS-1, SRF-APKUNKNOWNTREE-1,
SRF-SHADOWABSENTSETTLE-1, SRF-SHADOWSETSVERSION-1, SRF-REPLAYSETTINGLAST-1, SRF-MIRRORNOLIST-1, SRF-RENDITIONSHARE-1,
SRF-CONDAFILTERREV-1, SRF-CONDASUBDIR404-1, SRF-CONDAMERGEPACE-1, SRF-CONDACOPYSHARDS-1, SRF-CONDACOPYORDER-1,
SRF-VALIDATORRULE-1, SRF-SHADOWCONFIGBATCH-1, SRF-BADGEENDDATE-1, SRF-TRUSTREFRESHRETRY-1, SRF-SHADOWTWOCHANGES-1,
SRF-SHADOWCONFIRMCHANGE-1, SRF-ADDRREVALIDATE-1, SRF-SHADOWCREDEVIDENCE-1, SRF-SHADOWINDEXAGE-1, SRF-SHADOWFILLOUTCOME-1,
SRF-PASSROWHELD-1, SRF-SEALDESTINATION-1, SRF-SHAREHOLDERS-1, SRF-ATTACHKEYSRECHECK-1, SRF-BASTIONSCRIPTTEXT-1,
SRF-RULESCHANGEVERSION-1 and SRF-SINGLEPATHREADLOCK-1 are decided first, and SRF-ZIPMEMBERKINDS-1 follows the first of them;
SRF-ZSTDPICKLE-1 is left until a real tool writes such a file, SRF-CRANLONGPATH-1 until a real package has such a path,
SRF-GEMUNYANKONE-1 until somebody needs it, and SRF-SYNCRUNTWICE-1, SRF-HEXPROBETWICE-1, SRF-STARCLAIMCOST-1 and
SRF-CONDAMERGECOUNT-1 are left; and SRF-CLEANFAILED-1 and SRF-AUDITCOPIED-1 are decided by the
[decision pipeline](../decision-pipeline.md). The sizes of the rows 499 to 934 are estimates of the development agent.

**The deciding round of 2026-12-26 is through.** Its 17 rows became packages with a frame, some of them one package together,
and one test from a sample that was found; no question of it holds a package back. Ten of them landed with chain 41, five with
chain 42, SRF-GOCOPYLOOKUP-1 with chain 43 and SRF-ARRIVINGHOLD-1 with chain 44. SRF-INSTALLSCRIPTS-1, SRF-INSTALLSCRIPTS-6 and
SRF-INSTALLSCRIPTS-2 landed with chain 66, SRF-INSTALLSCRIPTS-3 is built and being completed, then come SRF-INSTALLSCRIPTS-4 and
SRF-INSTALLSCRIPTS-5. The migration of a package gets its number at its landing. The 30 headings of open gaps that nobody had
triaged [were read on 2026-12-26](gaps-plan.md#the-30-headings-triaged-on-2026-12-26); no question for the owner came of them.
GAP-53 was decided on 2026-12-28, in two parts; the first landed with chain 61 and the second with chain 64.

**Decided on 2026-12-28.** Nine more rows have a frame, and no question of them waits for the owner. SRF-IDEMPOTENTLOCKWAIT-1
landed with chain 51. SRF-DEBFLOORURL-1, SRF-CANCELCAUSECIRCUIT-1, SRF-SHADOWTOKENRETRY-1, SRF-FLUSHORDER-2, SRF-LOCKWAITWORDS-1
with SRF-TIMEOUTSENTENCES-1, and SRF-FEEDLOOKBACK-1 landed with chain 52. SRF-BADGEEXPIRED-1 landed with chain 65, and
SRF-REPOSAVEGATE-1, the last of them, landed with chain 66. Five rows of the bundle CLAIMS got theirs the same day and landed
with chain 57: SRF-CLAIMSCAN-1, SRF-CLAIMREPLAY-1, in which SRF-CLAIMESCAPE-1 is built, SRF-CLAIMREMOVE-1 and SRF-REPLAY-1.
SRF-REPLAY-1 is wider than it was reported, since the first replay too can switch an object off that was narrowed twice shortly
before the restore point. The update rule of the journal has a new outcome for it: an object that already holds nothing beyond
the recorded state is `already in effect`, and a trust anchor counts by the material it stores (R-HA-054, R-SIG-041).
SRF-ANCHORJOURNAL-1 got its frame that day too and landed with chain 66. SRF-NODESETUPHANG-1, found in chain 56's push run, was
decided the same day as a package of its own before SRF-JOBBOUNDS-2, and landed with chain 58: the npm cache is restored in a
step of its own, which has a bound and cannot end the job (Q-ARCH-72460). SRF-RANGESTAGED-1 and SRF-RANGEOTHERREPLICA-1, the
rest of GAP-47, got theirs that day as well; the first landed with chain 61, together with SRF-WINDOWSHARE-1, which ends the
read window of a large file when the file is stored (Q-REPO-77150), and the second with chain 62, together with SRF-HOLDERPACE-1
(Q-REPO-85320). SRF-READSETVALIDATOR-1, SRF-SPELLEDMEMBER-1 and SRF-ROWSNESTEDGATE-1 were found and decided beside GAP-53a and
GAP-43a: the first landed together with GAP-53a, with chain 61, and the other two together with GAP-43a's second change, with
chain 62. Six packages of the gaps plan got their frame that day too
([the result](gaps-plan.md#read-against-main-on-2026-12-25)). On 2026-12-29 SRF-READINGWAITER-1 and SRF-DEBPARSEASK-1 were
decided, which landed with chain 62; SRF-COVERFLAKE-1 and, on GAP-20b and one after the other, SRF-SHADOWSUBDIR-1,
SRF-SHADOWDOUBT-1, SRF-APKSHADOWDIR-1, SRF-SHADOWRESTORE-1, SRF-APKSHADOWDIR-2 and SRF-SHADOWHELDMEMBER-1, which landed with
chain 63; SRF-CONDABUILTCHOICE-1, which landed with GAP-53b, with chain 64; SRF-RELOADSETTLE-1, SRF-SHADOWCONFIGSETS-1 and, on
the latter, SRF-SHADOWVIRTUALENABLE-1, which landed with chain 65; and, on these, SRF-SHADOWCONFIGSTORED-1,
SRF-CLIENTCREDVERSION-1 and SRF-SHADOWADDRESSCHANGE-1, which land with chain 67, then SRF-SHADOWOLDEVIDENCE-1, which is in work,
and SRF-SHADOWFILLDISABLED-1 behind it. The same day SRF-SETTINGSREADERS-1, SRF-DELETELATEOWNER-1 with SRF-OWNERADDLATE-1 behind
it, SRF-BATCHLOCKORDER-1, SRF-RECONCILEPLANLOCK-1, SRF-SWEEPRETENTIONREAD-1 and SRF-UPSTREAMKEYSRECHECK-1 were decided beside
SRF-REPOSAVEGATE-1, and SRF-TRUSTROOTRESTORE-1 with SRF-TRUSTFLOORRESTORE-1 beside SRF-ANCHORJOURNAL-1. Of these
SRF-SETTINGSREADERS-1, SRF-RECONCILEPLANLOCK-1 and SRF-SWEEPRETENTIONREAD-1 land with chain 67. SRF-RPMHEADERREAL-1 was decided
that day too, behind SRF-INSTALLSCRIPTS-3.

**Eight remarks need no work.** The replaced list of a Conda package stays stored for seven days, which the channel protocol
asks for (Q-CONDA-36). A failed build of a virtual Conda index is run again, which is the job's retry. Old release dates in the
chart repository's index stay wrong, since only the newest is shown. The Compose file's default image tag moves with Renovate's
pull request. Four are watched: the bound of a text in an RPM header, the bound the release check reads the chart index to, the
bound of a very large Python project page, and the time limits of the integration tests' own clients.

**The packages of [gaps-plan.md](gaps-plan.md) belong to this run** since the owner's word of 2026-12-25: "Ist hiermit teil der
aktuellen Session. Plan das also in den aktuellen fix lauf mit ein."
([decisions.md](../decisions.md#2026-12-25--the-88-packages-of-the-gaps-plan-belong-to-the-current-fix-run)). A planner read
them against `main` and against the files of every bundle and package here on the same day:
[what is left of them, their lanes and what can start](gaps-plan.md#read-against-main-on-2026-12-25). Of the 88 there, 87 are to
build, as 99 builds beside the list above. Where two packages change the same files, the second starts when the first stands in
an assembled chain. A package that lets a client or a real package through that Quader refuses today comes first; then the first
place of this order, and after it the tiers of that plan. GAP-49 has landed, its part on H-4199 apart, which SRF-UPSTREAMPACE-1
took, and so has GAP-23. GAP-50, GAP-39, GAP-22a, GAP-51a and GAP-18b landed with chain 33. GAP-51c, GAP-21a and GAP-21c landed
with chain 34. GAP-90, GAP-14, GAP-18a and GAP-13 landed with chain 35, GAP-21b and GAP-98 with chain 36, GAP-99 with chain 37,
the parts GAP-4a and GAP-73a with chain 38, GAP-37, GAP-7, GAP-10, GAP-36 and GAP-41 with chain 39, GAP-35, GAP-74, GAP-12 and
the part GAP-67a with chain 40, GAP-6 with chain 42, GAP-24, GAP-25, GAP-15 and the part GAP-67b with chain 43, GAP-33 and GAP-9
with chain 44, GAP-38, GAP-65, GAP-26 and GAP-3 with chain 45, GAP-17 and GAP-27 with chain 46, GAP-61, GAP-29 and GAP-19 with
chain 47, GAP-16, GAP-59, GAP-30, GAP-44 and the first part of GAP-46 with chain 48, GAP-45, GAP-62, GAP-77, GAP-34, GAP-5,
GAP-68, GAP-58 and GAP-63 with chain 49, GAP-42, GAP-75, GAP-2, the rest of GAP-46 and GAP-100 with chain 50, GAP-8, GAP-28,
GAP-31, GAP-40, GAP-78 and GAP-57 with chain 51, GAP-81, GAP-82, GAP-83 and GAP-94 with chain 52, GAP-84, GAP-85, GAP-86,
GAP-92, GAP-93 and GAP-97 with chain 53, GAP-32, GAP-56, GAP-87, GAP-88 and GAP-89 with chain 54, GAP-69, GAP-76 and the part
GAP-1a with chain 55, GAP-11 (its parts GAP-11 and GAP-11b), GAP-70 and the parts GAP-1b and GAP-72b with chain 56, GAP-55,
GAP-66 and GAP-91 with chain 57, GAP-52 and the parts GAP-72a and GAP-73b with chain 58, GAP-71 (its parts GAP-71a and GAP-71b)
and the part GAP-20a with chain 59, GAP-96, the part GAP-4b, the part GAP-79a and the first change of GAP-43a with chain 60, the
parts GAP-51b and GAP-53a with chain 61, and the last part of GAP-47, the second change of GAP-43a and the part GAP-60b with
chain 62, GAP-80 and the part GAP-20b with chain 63, and GAP-54, GAP-95 and the parts GAP-53b, GAP-60a and GAP-79b with chain
64. GAP-22b is not built, by decision. The triage of 2026-12-26 added GAP-90 to GAP-97, and the owner's answers of that day
GAP-98 to GAP-100.

## The Low findings

By the owner's word of 2026-12-23 the Low findings are assessed by one agent, decided by a second and built by a third, each on
the model he named for it. The 154 Low findings no package above took were read in 18 groups at main `49a4e7d59a`: the first
agent traced each finding and wrote its options, the second checked the facts again and decided. A third reading settled names,
merges, order and collisions across the groups, and a fourth checked that result; its eight corrections are applied. Nothing was
built or run. 120 findings hold as reported, 32 hold differently and 2 do not hold (SR-099, SR-241); each group's file names the
reading.

| Verdict | Findings | What happens |
|---|---|---|
| fix | 137 | 92 packages (58 S, 31 M, 2 L, and SRL-ORIGIN-2, which was never sized), all landed |
| document | 11 | No code: the page and the gap each one gets stand in its group's file. All are written: SR-064 (H-5029), SR-069 (Q-AUTH-750), SR-075 (H-394), SR-082 (H-5060), SR-097 (H-5017), SR-099 ([oci-uploads.md](../../security/oci-uploads.md)), SR-178 (H-5035), SR-256 (H-18), and by SRI-DOCUMENT-1 SR-121 (H-5062, H-5063), SR-134 (H-552) and SR-140 (H-5064) |
| ride | 5 | With a package of the queue above, all landed: SR-096, SR-111, SR-158, SR-188 and SR-199 |
| drop | 1 | SR-241 |

Three of the findings fixed were questions for the owner, and he answered all three on 2026-12-23: SR-226 "Option b" (only the
people of the company see who uploaded a file: SRL-ORIGIN-1 and SRL-ORIGIN-2), SR-145 "Option A passt für mich" (Quader's own
signing identity is ECDSA only: SRL-SIGNKEY-1), SR-186 "SR-186: 7 Tage für Go-Module und GitHub Actions", then "Ja, 7 Tage auch
für Go-Version und versions.env Pins" and "Option A" for the pins without a release date (SRL-RENOVATE-1). No question of the
Low findings is open. Landed: SRL-AVATAR-1 (SR-063), SRL-PROJECTREAD-1 (SR-071, SR-079), SRL-RENOVATE-1 (SR-186), SRL-GEMNAMES-1
(SR-198, SR-201, SR-202), SRL-CLILOGIN-1 (SR-068), SRL-CONNECT-1 (SR-065), SRL-OIDCEMAIL-1 (SR-067), SRL-THROTTLE-1 (SR-066),
SRL-EXPLAINHIDDEN-1 (SR-073), SRL-WIKIGATE-1 (SR-074), SRL-SLOWREADS-1 (SR-084, SR-089), SRL-CONDACACHE-1 (SR-123),
SRL-CLAIMOWNERS-1 (SR-086), SRL-REPOFILTER-1 (SR-083, SR-091), SRL-BASTIONBODY-1 (SR-155), SRL-GLOB-1 (SR-181), SRL-CONANPARSE-1
(SR-196, SR-197), SRL-ANALYSIS-1 (SR-169), SRL-SUGGEST-1 (SR-139), SRL-STATUSBADGE-1 (SR-231), SRL-FINDS-1 (SR-210),
SRL-NUGETSYM-1 (SR-106, SR-113), SRL-ROUTES-1 (SR-215), SRL-FILEJOBS-1 (SR-177, SR-185), SRL-SNIPPET-1 (SR-090, SR-189, SR-190,
SR-191, SR-242, the request half of SR-195, and SR-269 of the Info findings), SRL-AGENT-1 (SR-174, and SR-176 with
SRF-AGENTEVENT-1), SRL-CLEANQUEUE-1 (SR-234), SRL-LISTTEXT-1 (SR-205, SR-222, SR-249, and SR-308 of the Info findings),
SRL-UPSTREAMADDR-1 (SR-223), SRL-ACTORNAMES-1 (SR-224, SR-225), SRL-FILEDETAIL-1 (SR-132, SR-135, SR-141), SRL-AUTOCLAIM-1
(SR-130), SRL-PGP-1 (SR-147), SRL-SIGSTORE-1 (SR-144), SRL-CHARTKEYS-1 (the TLS half of SR-146), SRL-PINS-1 (SR-179, SR-180, and
SR-178 documented), SRL-RELEASEJOBS-1 (SR-183, SR-187, and SR-302 of the Info findings), SRL-IDLINK-1 (SR-254, and SR-256
documented), SRL-BAKTABLE-1 (SR-159, SR-165), SRL-BAKENC-1 (SR-161), SRL-IMPORT-1 (SR-163, and SR-291 of the Info findings),
SRL-LOG-1 (SR-157), SRL-CITEMPLATE-1 (SR-173, SR-175), SRL-CRYPTODOC-1 (SR-064, SR-069), SRL-ROWTEXT-1 (SR-124, SR-125),
SRL-TFUPLOAD-1 (SR-117; SR-116 had been closed by SRF-TFSYMLINK-1), SRL-PYPIFORM-1 (SR-107, and SR-273 of the Info findings),
SRL-NPMVER-1 (SR-108), SRL-HEXMEM-1 (SR-200), SRL-PATTERNFOLD-1 (SR-078), SRL-VISDEFAULT-1 (SR-076), SRL-ANSSIG-1 (SR-081, and
SR-082 documented), SRL-SECRETREF-1 (SR-258), SRL-FORMS-1 (SR-137), SRL-LIMITRULES-1 (SR-085, SR-087), SRL-LIMITVIEW-1 (SR-092,
SR-093, SR-227, SR-228, and SR-270 of the Info findings), SRL-CLEANVIEW-1 (SR-080, SR-088), SRL-HFBOUNDS-1 (SR-101, SR-104, and
SR-097 documented), SRL-MOUNT-1 (SR-100, and SR-099 documented), SRL-QUAYCURSOR-1 (SR-105), SRL-UPLOADSESS-1 (SR-103),
SRL-STORE-1 (SR-133, SR-138, SR-142, SR-143, and SR-278 of the Info findings), SRL-RPMFILES-1 (SR-172), SRL-SCIM-1 (SR-184),
SRL-TFKEY-1 (SR-118), SRL-CONNTEST-1 (SR-129), SRL-PUBLISHPROBE-1 (SR-131), SRL-BASTIONREG-1 (SR-149), SRL-SSH-1 (SR-128),
SRL-GROUPGUARD-1 (SR-070, and the `roles:write` half of SR-253), SRL-OWNERORACLE-1 (SR-072, SR-077, SR-214, and SR-075
documented), SRL-CREDHOST-1 (SR-126, SR-127, and SR-297 of the Info findings), SRL-NUGETDEPS-1 (SR-243), SRL-POLICYCOUNT-1
(SR-233), SRL-VSXPAGE-1 (SR-232), SRL-JSONMEMBERS-1 (SR-239, SR-240), SRL-READMEBIDI-1 (the other half of SR-195, and SR-303 of
the Info findings), SRL-CSP-1 (SR-192, SR-193), SRL-TERMINAL-1 (SR-160, SR-244), SRL-RECENTTRUST-1 (SR-094), SRL-RECENTREPO-1
(SR-251), SRL-RECENTSET-1 (SR-252, SR-255, the other half of SR-253, and SR-327 of the Info findings), SRL-MAVENPOLICY-1
(SR-112), SRL-COPYMARK-1 (SR-114, and pub's part of SR-236), SRL-COPYREAD-1 (SR-235, SR-236), SRL-HELMFILL-1 (SR-102),
SRL-CURSOR-1 (SR-095, SR-229, SR-230, and SR-280 and SR-322 of the Info findings), SRL-SEARCHGUARD-1 (SR-110, SR-207, SR-208,
SR-209), SRL-TUF-1 (SR-148), SRL-SIGNKEY-1 (SR-145, and the signing half of SR-146), and SRL-ORIGIN-1 and SRL-ORIGIN-2 (SR-226).
No package of the Low findings is left.

### The groups of the Low findings

| Group | Findings | fix / document / ride / ask / drop | Packages | File |
|---|---|---|---|---|
| edge-auth | 8 | 6 / 2 / 0 / 0 / 0 | SRL-AVATAR-1, SRL-CLILOGIN-1, SRL-CONNECT-1, SRL-OIDCEMAIL-1, SRL-THROTTLE-1, SRL-GROUPGUARD-1, SRL-CRYPTODOC-1 | [low-edge-auth.md](security-fixes/low-edge-auth.md) |
| authz | 9 | 8 / 1 / 0 / 0 / 0 | SRL-EXPLAINHIDDEN-1, SRL-PROJECTREAD-1, SRL-WIKIGATE-1, SRL-OWNERORACLE-1, SRL-PATTERNFOLD-1, SRL-VISDEFAULT-1 | [low-authz.md](security-fixes/low-authz.md) |
| api-a-m | 10 | 9 / 1 / 0 / 0 / 0 | SRL-CLAIMOWNERS-1, SRL-REPOFILTER-1, SRL-SLOWREADS-1, SRL-ANSSIG-1, SRL-CLEANVIEW-1, SRL-LIMITRULES-1 | [low-api-a-m.md](security-fixes/low-api-a-m.md) |
| api-n-z | 7 | 6 / 0 / 1 / 0 / 0 | SRL-CURSOR-1, SRL-LIMITVIEW-1, SRL-RECENTTRUST-1 | [low-api-n-z.md](security-fixes/low-api-n-z.md) |
| registry | 8 | 6 / 2 / 0 / 0 / 0 | SRL-HFBOUNDS-1, SRL-MOUNT-1, SRL-QUAYCURSOR-1, SRL-UPLOADSESS-1, SRL-HELMFILL-1 | [low-registry.md](security-fixes/low-registry.md) |
| language | 8 | 7 / 0 / 1 / 0 / 0 | SRL-NUGETSYM-1, SRL-MAVENPOLICY-1, SRL-PYPIFORM-1, SRL-COPYMARK-1, SRL-NPMVER-1 | [low-language.md](security-fixes/low-language.md) |
| os-infra | 7 | 6 / 1 / 0 / 0 / 0 | SRL-CONDACACHE-1, SRL-ROWTEXT-1, SRL-TFUPLOAD-1, SRL-TFKEY-1 | [low-os-infra.md](security-fixes/low-os-infra.md) |
| proxy-bastion | 8 | 8 / 0 / 0 / 0 / 0 | SRL-BASTIONBODY-1, SRL-AUTOCLAIM-1, SRL-CONNTEST-1, SRL-CREDHOST-1, SRL-PUBLISHPROBE-1, SRL-BASTIONREG-1, SRL-SSH-1 | [low-proxy-bastion.md](security-fixes/low-proxy-bastion.md) |
| content | 11 | 9 / 2 / 0 / 0 / 0 | SRL-FILEDETAIL-1, SRL-SUGGEST-1, SRL-FORMS-1, SRL-STORE-1 | [low-content.md](security-fixes/low-content.md) |
| crypto-scanners | 8 | 8 / 0 / 0 / 0 / 0 | SRL-ANALYSIS-1, SRL-LISTTEXT-1, SRL-CHARTKEYS-1, SRL-PGP-1, SRL-RPMFILES-1, SRL-SIGNKEY-1, SRL-SIGSTORE-1, SRL-TUF-1 | [low-crypto-scanners.md](security-fixes/low-crypto-scanners.md) |
| backup-ci | 11 | 10 / 0 / 1 / 0 / 0 | SRL-AGENT-1, SRL-CITEMPLATE-1, SRL-BAKENC-1, SRL-BAKTABLE-1, SRL-IMPORT-1, SRL-LOG-1, SRL-TERMINAL-1 | [low-backup-ci.md](security-fixes/low-backup-ci.md) |
| sql-deploy | 11 | 9 / 1 / 1 / 0 / 0 | SRL-FILEJOBS-1, SRL-GLOB-1, SRL-SCIM-1, SRL-PINS-1, SRL-RELEASEJOBS-1, SRL-RENOVATE-1 | [low-sql-deploy.md](security-fixes/low-sql-deploy.md) |
| web | 6 | 6 / 0 / 0 / 0 / 0 | SRL-SNIPPET-1, SRL-CSP-1, SRL-READMEBIDI-1 | [low-web.md](security-fixes/low-web.md) |
| later-formats | 7 | 6 / 0 / 1 / 0 / 0 | SRL-CONANPARSE-1, SRL-GEMNAMES-1, SRL-HEXMEM-1 | [low-later-formats.md](security-fixes/low-later-formats.md) |
| sweeps-gates | 9 | 9 / 0 / 0 / 0 / 0 | SRL-FINDS-1, SRL-ROUTES-1, SRL-SEARCHGUARD-1, SRL-SECRETREF-1 | [low-sweeps-gates.md](security-fixes/low-sweeps-gates.md) |
| sweeps-scope | 10 | 10 / 0 / 0 / 0 / 0 | SRL-ACTORNAMES-1, SRL-UPSTREAMADDR-1, SRL-ORIGIN-1, SRL-ORIGIN-2, SRL-COPYREAD-1 | [low-sweeps-scope.md](security-fixes/low-sweeps-scope.md) |
| sweeps-bounds | 10 | 9 / 0 / 0 / 0 / 1 | SRL-CLEANQUEUE-1, SRL-STATUSBADGE-1, SRL-NUGETDEPS-1, SRL-POLICYCOUNT-1, SRL-VSXPAGE-1, SRL-JSONMEMBERS-1 | [low-sweeps-bounds.md](security-fixes/low-sweeps-bounds.md) |
| sweeps-recent-auth | 6 | 5 / 1 / 0 / 0 / 0 | SRL-RECENTREPO-1, SRL-IDLINK-1, SRL-RECENTSET-1 | [low-sweeps-recent-auth.md](security-fixes/low-sweeps-recent-auth.md) |

### What the reading across the groups settled

Where two groups decided the same thing differently, one rule holds; it also stands in each package's "Settled across the
groups".

1. Cursor seal (SRL-CURSOR-1): AES-256-GCM with a nonce derived from the body, not XChaCha20-Poly1305. Every other seal in the
   tree is AES-256-GCM and nothing imports chacha20poly1305. The filter fingerprint stays inside the sealed body: as bound data
   beside a nonce derived from the body alone, one position under two filters would reuse a nonce with different bound data.
2. Command-line output (SRL-TERMINAL-1): both layers are built. The boundary writer in run() stops control characters
   everywhere; internal/termtext quotes foreign names at the print sites, because the writer must let a line feed pass.
3. A copy out of a remote that an upload would refuse (SRL-COPYMARK-1, SRL-HELMFILL-1, SRL-COPYREAD-1, SRL-MAVENPOLICY-1,
   SRL-GEMNAMES-1): one mark `<prefix>unread` holding the reader's code (as pub.unread today), one refusal in the host's copy
   hook with one new 422 copy code and the sentence "An upload of <file> would be refused: <reason>". Not copy_not_supported,
   whose dialog sentence says something else; Conan's existing use of it for this case moves to the new code. Where the target's
   own setting refuses (Maven's version policy) the upload's own code is kept. As cut, SRL-HELMFILL-1 would have failed the test
   that holds the closed CopyCode list: invalid_chart is not in it.
4. Who is shown a person's name (SRL-PROJECTREAD-1, SRL-ACTORNAMES-1, SRL-CLAIMOWNERS-1, SRL-LIMITVIEW-1, SRL-FILEDETAIL-1,
   SRL-CLEANVIEW-1): one rule per kind of data. (a) Who created, rotated or released something every reader sees, and a
   project's Owners: an internal caller at the main installation's own door (the existing internalCaller), for a project also
   its members. This narrows SRL-PROJECTREAD-1 from "any signed-in caller". (b) Configuration a plain reader is not shown
   (reservation owners, limit profile users, an instance-wide cleanup rule): who reads that configuration. (c) Who downloaded:
   manage on the file or identities:read. A withheld member is null and stays required, as everywhere in the API; two groups had
   chosen "absent".
5. Scope of a client setup (SRL-SNIPPET-1): the pattern with '+' holds. Debian's templates use the scope as the suite, and
   Quader's own suite grammar admits '+'.
6. Search guard (SRL-SEARCHGUARD-1): Cargo's query is asked word by word, and so are VS Code's and Ansible's free search texts.
   KeepsAway takes a package name and keeps nothing away for a phrase, so asking it for the whole query would have protected
   nothing.
7. Recent sign-in for key acts (SRL-RECENTTRUST-1, SRL-RECENTSET-1): the two groups each made their choice depend on the other.
   Settled: creating or importing a key and reinstating a withheld key ask; promoting, retiring and re-signing do not, because a
   next key already signs or is served from its create on (read in the Terraform rotation code). SRL-RECENTSET-1's title
   follows: it no longer names promoting.
8. Owner's view of limits (SRL-LIMITRULES-1 before SRL-LIMITVIEW-1): the explanation keeps its 24 hours and now also covers CI
   projects; the subject detail and naming a subject in a rule use 30 days, with one helper built by SRL-LIMITRULES-1.
9. List search text (SRL-LISTTEXT-1): 256 characters in ParseList for every list; a text pattern above 1024 code points matches
   nothing; a filter value that is not valid UTF-8 or holds NUL is 400. Left as the groups decided, though they differ, because
   the cases differ: a Quay catalogue cursor that cannot be read starts at the first page (it is the upstream's position, not
   one of Quader's sealed cursors); PyPI bounds everything around the file at 16 MiB while Helm and Ansible bound the whole
   body; the connect start is guarded while the re-authentication start (SR-256) is only documented.

Corrections of deciders' claims: SRL-CREDHOST-1 expected SRL-SECRETREF-1 to change checkPassword: it does not (it changes
`bound` and `binding`); the two only share validate_remote.go in other functions. invalid_chart and version_policy are not copy
codes today. The 30-day read SRL-LIMITRULES-1 builds is not the 24-hour test of ownerSeesSubject.

What the queue's table cannot carry:

- Order wishes toward SRF packages, which this result cannot give an `after`: SRL-GEMNAMES-1 landed before SRF-TEXT-2, as its
  decider wished; SRF-GROUPUI-1's picker should show the 403 that SRL-GROUPGUARD-1 (landed, Q-AUTHZ-1180) added.
- SRL-SEARCHGUARD-1 is what the plan's gates-on-sibling-paths.md sketched as SRF-SEARCH-1: do not plan that one a second time.
- Files nearly every package touches are not listed per package, so `shares_files_with` does not show them: api/openapi.yaml
  with its generated copies, internal/errs/codes.go, the two locale files, the generated configuration reference, the
  documentation pages and the reserved identifiers. One package added a database migration: SRL-TUF-1.

Decisions of the Low packages the owner may want to see; none blocks a package, and each stands until he objects:

- The rule for who is shown a person's name (point 4) was settled here across six packages; it stands until he objects.
- SRL-SECRETREF-1 (landed) adds a rule beside his own decision Q-REPO-493 (a mounted secret needs https or loopback). Besides it
  only SRL-ORIGIN-1 (landed) touches blocks he decided himself (Q-SIG-11 and Q-SIG-12), by his own answer of 2026-12-23; every
  other amended decision block was an agent's.
- SRL-BAKENC-1 (landed) refuses classical age keys: an encrypted backup needs post-quantum age keys (age 1.3 or later).
- SRL-RPMFILES-1 (landed, Q-RPM-680) replaces the agent's choice Q-RPM-34: an RPM remote no longer serves other files of the
  upstream tree, such as boot images. A generic remote of the same tree does.
- SRL-SCIM-1 (landed, Q-AUTH-1360): its decider asked for a second look at SR-184's severity, because the connector's token read
  every repository of the level internal. A token issued since reads none; one issued before keeps its reach until it is issued
  again.
- SRL-TFKEY-1 (landed, Q-TF-9) started with a proof that Terraform and OpenTofu accept the ECDSA key. It passed with Terraform
  1.5.7, the newest Terraform and OpenTofu.
- SRL-CONNECT-1 and SRL-IDLINK-1 (both landed): whether the re-authentication start should be guarded like the connect start. It
  is not, and H-18 says why.
- The three questions the groups raised outside these packages are answered (2026-12-23), and their packages have landed:
  SRL-ORIGIN-1 with SRL-ORIGIN-2 (SR-226), SRL-SIGNKEY-1 (SR-145), SRL-RENOVATE-1 (SR-186).

Verified and not: Verified by reading the code in the checkout: every function, file and line the merge notes name, the closed
CopyCode list and its test, the ciphers in use, KeepsAway's contract, the Debian suite grammar, the Terraform rotation, the
claims and limits handlers. Nothing was built, run or changed. Not verified: the file lists of the SRF packages are taken by
path match from the plan's group files, so a collision with an SRF package whose plan names no file can be missing; sizes are
the deciders' estimates, re-read only for the merges (each merge is judged at about a day; SRL-CURSOR-1 with 67 call sites and
SRL-LISTTEXT-1 are the tightest). Waves follow the first readers' "who and impact": a plain reader or an anonymous caller is
wave 1, a write role in a project wave 2, an administrator, operator or compromised upstream wave 3. SRL-VSXPAGE-1 and
SRL-HEXMEM-1 are wave 2 because a project Owner can point a remote at a server of their own; SRL-ANALYSIS-1 and SRL-CLEANQUEUE-1
are wave 1 because they stop a job of the whole installation.

## The Info findings

The review left 71 Info findings. 12 were fixed when the other 59 were read, on 2026-12-24 at main `7ea550aa7d`, in eleven
groups: a first reader assessed each and wrote its options, and the development agent's deciding agent checked the facts again
and decided. Nothing of Quader was built or run. Each decision stands until the owner objects; no question of the Info findings
waits for him. The verdict of every finding, the frame of every package, the riders and the notes stand in
[info.md](security-fixes/info.md).

| Verdict | Findings | What happens |
|---|---|---|
| fix | 45 | 31 packages (27 S, 4 M), all landed |
| ride | 11 | With a package of the Low findings, all landed; what each added stands in [info.md](security-fixes/info.md#riders) |
| document | 3 | No code, all written: SR-292 (R-MAL-033), SR-299 ([web-ui.md](../../developer/web-ui.md)) and SR-306 (H-133). The sentences stand in [info.md](security-fixes/info.md#closed-by-documentation) |

Landed: SRI-AUTH-1 (SR-261, SR-262, SR-263, SR-264), SRI-AUTH-2 (SR-324, SR-325), SRI-SCRUBJSON-1 (SR-290), SRI-RAWDEPLOY-1
(SR-310), SRI-CIREPLAY-1 (SR-296), SRI-OSVLIMIT-1 (SR-293), SRI-AGENTTOOLS-1 (SR-294), SRI-SHELLTEXT-1 (SR-318, SR-319),
SRI-PENDINGLINK-1 (SR-307), SRI-CHECKSUM-1 (the checksum half of SR-309), SRI-AUTHZ-1 (SR-266, SR-267), SRI-BASTIONINTAKE-1
(SR-287, SR-288, SR-289), SRI-BODYTEXT-1 (SR-320, SR-323), SRI-PUBLISTING-1 (SR-317), SRI-CURATION-1 (SR-268), SRI-ITEMPATH-1
(SR-305), SRI-HFCOMMIT-1 (SR-272), SRI-GOSUMDB-1 (SR-282), SRI-JWK-1 (SR-286), SRI-BLOBWRITE-1 (SR-279), SRI-SQLTEXT-1 (SR-298,
SR-300), SRI-HASHKEY-1 (SR-301), SRI-COMPRESS-1 (SR-260), SRI-SIGREAD-1 (SR-283, SR-284, SR-285), SRI-OWNERS-1 (SR-313),
SRI-IDEMPOTENCY-1 (SR-259), SRI-CIPIN-1 (SR-295), SRI-ACCOUNTS-1 (SR-316), SRI-OUTBOUND-1 (SR-274, SR-275, SR-276),
SRI-RESOLUTION-1 (the other half of SR-309), SRI-SIGVIEW-1 (SR-314, SR-315), and the riders SR-308 with SRL-LISTTEXT-1, SR-291
with SRL-IMPORT-1, SR-302 with SRL-RELEASEJOBS-1, SR-273 with SRL-PYPIFORM-1, SR-270 with SRL-LIMITVIEW-1, SR-278 with
SRL-STORE-1, SR-297 with SRL-CREDHOST-1, SR-303 with SRL-READMEBIDI-1, SR-327 with SRL-RECENTSET-1, and SR-280 and SR-322 with
SRL-CURSOR-1. SRI-DOCUMENT-1, added on 2026-12-25 for three Low findings, has landed too, so no package of the Info findings is
left.

## Follow-ups the builders reported

What a builder reports as seen and not changed is reworked (rules.md rule 10); these stand at the end of the queue. Their sizes
are estimates. A find whose option is a decision about security is read by one agent and decided by a second before it is built;
the first of the table is such a find, decided on 2026-12-24; its frame stands in [follow-ups.md](security-fixes/follow-ups.md).
What the frame below calls "He is told" is said to the owner with the chain that brings it. One hundred and ninety-five more
have landed: SRF-ANSBOUNDS-1, SRF-TARLINK-1, SRF-CONDAZSTD-1 and SRF-CONDARELATIONS-1; SRF-PUBVERSION-1, which lets a pub remote
take an old package whose pubspec writes its version with a leading zero (Q-PUB-60 of [pub.md](../../spec/formats/pub.md));
SRF-TARGLOBAL-1, with which roles of Ansible Galaxy can be installed through a remote (Q-ARCH-1599, Q-ANS-179; 98 of 98 real
role archives are accepted); SRF-TARLOCAL-1 (Q-ARCH-1600, Q-GEMS-62): before one entry of a tar archive stands at most one PAX
header, or the GNU long headers, the older Solaris header type is refused too, and a gem's outer tar holds no extension header.
Its builder read 7,101 real packages with 1,715,304 entries, and none is refused. The others: SRF-REFETCH-1 (Q-REPO-744,
Q-REPO-745, H-5013): a replica remembers for five minutes what it refused, and a client's refused fetch stands on the tab
Downloads; with a real pub client two runs of seven attempts cost one transfer. SRF-NPMDOT-1 (Q-NPM-141, H-5019): a publish
takes a `./` inside a name, an equal second copy of a file and the header `git archive` writes; of 1,323 further real tarballs
none is refused. SRF-REALPKG-1 (Q-ARCH-1601, Q-HELM-46): zeros after a pub or npm package's gzip stream and a chart's file
packed twice alike are read; 123 of 437 pub archives and 3 of 216 charts were refused before, none is now. SRF-PUBLOCALVERSION-1
(Q-PUB-61, H-5018): a local pub repository lists 2026.01.05 as 2026.1.5, as the public registry does, and its advisories meet
it, which closes H-5012. SRF-RPMZCKSAME-1 (Q-RPM-216, H-5002 rewritten): both forms of an RPM package list are held to one
checksum of their text. SRF-NPMREMOTELINK-1 (Q-NPM-142, H-5019 rewritten): the pages say that an npm remote stores a tarball as
it came, and a unit test holds it; 84 of 26,197 real tarballs would be lost to a check at the fill. SRF-CONDAINFO-1
(Q-CONDA-86): `info/` of a conda package is read up to 2 GiB, 30 s and 50,000 entries; of 99 real files its builder read 92, 57
of them refused before, and the other 7 needed the larger window that SRF-CONDAWINDOW-1 brought. SRF-CONDADETECT-1 (Q-CONDA-87,
H-5021): the pages say that a remote passes on what a channel registers as detectors and that an index Quader writes holds none.
SRF-TFSYMLINK-1 (Q-TF-121, Q-TF-122, H-5023): in an archive Quader writes itself a symbolic link of a Terraform module becomes a
copy of what it names; of 599 of the most downloaded modules 34 were refused before, none is now. SRF-RPMPRIMARYDB-1 (Q-RPM-217,
H-5022): the pages say that an RPM remote passes the SQLite form of the package lists on unread, and a unit test holds it.
SRF-GEMPLATFORM-1 (Q-GEMS-63, Q-GEMS-64, Q-UI-2625, H-5016): a RubyGems remote serves the files the public registry names by a
content address or by an old platform spelling; of its 1,893,353 file names 64 still do not read as their gem. The pages name a
file at a content address by its platform and Ruby version, and its real name stands in the details; the owner released the
preview on 2026-12-24 ("Vorschau GEMPLATFORM-1 freigeben"), and SRF-GEMLABEL-1 is closed with it. SRF-GEMREFUSED-1 (Q-GEMS-65 to
Q-GEMS-67, H-5024): four forms of real gems are read; its builder read 877 real gems, none is refused, where 9 of the latest
releases of 636 much used names were before. SRF-BASTIONCORE-1 (Q-BAS-599): a Bastion refuses a token it knows as rejected at
the registry's sign-in too; by its builder's run with real clients the repeats of such a sign-in are no longer forwarded, and a
colleague's valid token behind the same address works where it was refused. SRF-BADGEPATH-1 (Q-API-650, Q-API-651): a public
file with a very long path has its status badge, which closes H-5031; by its builder's run the badge of a file with a path of
4,096 bytes answered `500` before. SRF-BASTIONCOUNT-1 (Q-BAS-600, Q-BAS-601, H-5046): one rejected token is one failed sign-in
per answer period at a Bastion, however many requests carry it at once, which closes H-5039, and a token refused as a password
still works as Bearer; by its builder's run with real clients 25 documents asked for at once with a revoked token no longer
start the timeout. SRF-LONGPATH-2 (Q-BAS-602, H-5048): one file with a very long path no longer stops a Bastion's pages of its
whole repository. Its frame called that a defect of tomorrow, to land before SRF-LONGPATH-1; its builder showed by a run on the
unchanged code that it was live: a file whose description's path fits in 4,096 bytes and whose set-up's path is a few bytes
longer failed its repository's update at every run. SRF-CLAIMLEN-1 (Q-REPO-746, Q-MVN-64): the first publish of a name above 256
characters answered `500` where the automatic claim is on, the default; a claim and a pin rule take up to 1,024 bytes now, a
longer Maven name is refused with a sentence, and a replica's index holds a claim once. By its builder's runs with real clients
the marker of a Gradle plugin with a name of 275 bytes, a Maven deploy of 300 bytes and a Go module of 300 bytes are stored and
fetched, where each was `500` before; no real client was run for VS Code extensions. SRF-BASTIONREPEAT-1 (Q-BAS-603 to
Q-BAS-605, H-442 reworded): a credential a Bastion refuses by its form is no failed sign-in, a `401` of a login route to a valid
token no longer counts as that token's rejection, and a rejection is kept at once after a restore. By its builder's runs with
real clients a build with an unset token and 25 requests with a placeholder no longer start the timeout, and a colleague's login
and install work where they were refused; the case after a restore has unit tests only. SRF-PUBWALK-1 (Q-PUB-62, Q-PUB-63,
H-5026) and SRF-PUBRATIO-1 (Q-PUB-64), the first part of SRF-RATIO-1: a pub remote stores an archive only when Quader read it to
its end, which closes H-4998, and the ratio of 100:1 holds for the archive as a whole; 80 of 1,397 real archives were refused
before, `flutter_pdfview` up to 2.0.0-beta.5 among them, none is now, and with the real client `flutter_pdfview` 1.3.2 and
`flutter_soloud` 1.0.0 install through a remote. SRF-AGENTEVENT-1 (Q-AGENT-75 to Q-AGENT-77, H-5047): one event of the
assistant's model endpoint, what a turn keeps and an error's body are bounded, which closes H-5038, and the connection test
finds a model beyond the first 1,000; no real model server was run. SRF-GEMSHA1-1 (Q-GEMS-68, Q-SIG-542, H-5041): a gem signed
over SHA-1 reads a weak algorithm and no longer an invalid signature; of 16 real gems its builder read last, 14 are weak, 1 is
valid and 1 invalid. SRF-ADDRAUDIT-1, a defect of SRL-UPSTREAMADDR-1 found while that landed: a plain reader who opened the
description or the signatures of a file a remote had fetched left a refused `manage` in the audit log, though nothing had been
refused; the question is asked now without a record (R-AUTHZ-029), and who is told the address is unchanged. The other reads
that ask that way are SRF-MANAGEASK-1. SRF-DEVICEID-1 (R-AUTH-036): the device login refuses a tool's name that is no UTF-8 with
`invalid_request`, where the database had failed the request. SRF-PYSDISTDUP-1 (Q-HELM-46, R-PYPI-005): a file a `.tar.gz`
source distribution holds twice alike, with the same bytes and the same executable bits, counts once; a copy that differs still
refuses the file, and a zip or a wheel no name twice. Its builder read the real `pyarrow` 27.0.0, which was refused before; an
install of it from Quader with a real client was not run. SRF-PYENTRIES-1 (Q-PYPI-380): a wheel or a source distribution holds
up to 150,000 entries, where the shared default of 10,000 had held. Of 59 real files of 32 projects its builder read from the
public index 19 were refused before and are stored with their facts now; the largest holds 62,448 entries. With it the extra
fields and comments of a zip are held to 16 MiB together in every format; no real client was run. SRF-ENTRIES-2 (Q-GO-350): a Go
module's zip holds up to 200,000 entries, for a publish, for a remote and through `/files/`; before, a remote's download of a
larger one broke off and nothing was stored. Of 31 real module zips its builder read, 18 hold more than 10,000 entries, and 13
of those were read with it; the other five are read since SRF-ENTRIES-3. The real packages of Hex (9,072 entries at most), VS
Code extensions (5,425), Ansible (4,414), Terraform modules (3,903) and Helm (823) stay below the default. Cargo, Composer and
Maven were not measured: their public registries ask automated clients for a contact address, which the owner allowed on
2026-12-26 (SRF-ENTRIESMEASURE-1). A zip put to a wrong path through `/files/` is answered with the path where it belongs, also
for a module path with a slash. SRF-ENTRIES-3 (Q-GO-780, Q-GO-781, Q-HEX-600): a Go remote checks a zip by the rules the go
command checks a download with, not by those of a publish, so the Go toolchain, forks and renamed modules can be fetched; the
names of a Go module's files may take 32 MiB; the `metadata.config` of a Hex package may take 1 MiB, of it 128 KiB beside its
list of files. By its builder's run a real go command fetched a toolchain through Quader and built with it, where both that and
a fork behind a `replace` line ended in `502` before; all 3,896 zips of a module cache are read under the hash the go command
had recorded, 27 of them refused before; 66 real Hex packages are read. No Hex client was run. SRF-SIGNINOPEN-1 (Q-AUTH-1290):
with `endpoints.default.auth.anonymous: false` the web interface's page and the sign-in answer again without a credential, on
the endpoint that carries the web interface, and nothing else does, a project left public included; the switch closes content,
not the sign-in. By its builder's run on a real stack all of them answered `401` before, for a person with a live session too,
and the local administrator's and a provider's sign-in work now. SRF-RPMREPO-1 (Q-RPM-1750, H-5068): the metadata of an uploaded
RPM package is written straight into its compressed form, which closes H-4795 and the rest of SR-015. By its builder's runs four
versions of the two RPM package managers read a repository with a package of 20,000 files written so. SRF-BAK-2 (Q-BAK-1970,
Q-BAK-1971), the rest of SR-166 with SR-158: `restore --json` prints one JSON document and nothing else on standard output, the
target's marker is read up to 64 KiB, and a restore of an unsigned backup names the stores of the revocation journal before it
asks them. SRF-WEAKKEYTEXT-1 (Q-DEB-1320): a key too weak to trust is called weak where it is refused, also one saved earlier.
SRF-ANSROLELOOKUP-1 (Q-ANS-1360, H-5070): the lookup of a protected Ansible role finds none and asks nobody. SRF-CONANVIRTSTEM-1
(Q-CONAN-1190): a Conan search for one name is kept here only for a name that is protected itself. SRF-CARGOTOTAL-1
(Q-CARGO-2760, Q-VSX-2800): the count of a Cargo search, and of a VS Code search on its last page, holds no hit that is left
out. SRF-RPMSELFREAD-1 (Q-RPM-2900, H-5068 narrowed): an RPM package with an entry larger than Quader's own readers take is
refused at its upload, and the answer names the part; a change of the folder depth streams each entry. By the deciding agent's
count over the 77,664 packages of one distribution the largest real entry lies 4.4 times below its bound and the largest text 6
times. SRF-STREAMCUT-1: the test of a download that is cut failed because a job ran beside it, and the cut works; on the same
trace a verdict that the hourly cleanup could remove while the same bytes were stored again is kept now. SRF-MALJOBRACE-1: two
tests of the malware job, which had failed in chain 26's gate, wait for the model check that a row the scanner called infected
does not wait for (R-MAL-044); no row was recorded as clean before its model check had ended. SRF-MALJOBDB-1 (R-MAL-005,
R-MAL-010, R-MAL-047): a scanner's refusal of a signature database counts for the version its call named, so a newer one that
came into use meanwhile is no longer withdrawn, and a row whose model check panicked is failed at once when the scanner gave no
verdict either. SRF-STEMNAMES-1 (Q-CUR-2660): in twelve formats a public package whose name is only the start of a protected
prefix is listed, found and looked up again; each exact name is judged for itself, typed words and patterns as before. By its
builder's tests the defect held in all twelve. SRF-RPMROOTSUM-1 (Q-RPM-4250, H-5068 narrowed): a folder of a local RPM
repository lists no more than Quader's own readers take of one, and an upload past that answers `409 rpm_root_full`. Measured
with the product's code, the 77,664 packages of one distribution's largest folder stand at 41 % of the nearest bound.
SRF-RPMDEPTHMEM-1 (H-4012 corrected), in the same package's second commit: a change of the folder depth holds the metadata of
500 packages at a time. SRF-RPMKEYSAVE-1 (Q-RPM-1870): the upstream keys of an RPM remote are checked at the save as an APT
remote's are, and both take the key file as it is published; one valid key is enough. Of 20 published key files its builder
read, 17 are taken, and three hold one expired key each and are refused as expired. SRF-WEAKKEYKINDS-1 (Q-SIG-3440): a weak RSA
key is called weak in every place that takes a key or a certificate. Of five tests that failed on a busy host four were at
fault, SRF-PROBEWAIT-1, SRF-COLLAPSETIME-1, SRF-COMPOSERTIME-1 and SRF-RPMFIFTY-1. The fifth, SRF-RANGETEST-1 (R-REPO-026),
showed a defect of the product: a request whose wait for another replica's download ended as that replica stored the file
downloaded it a second time; it looks in the store once more now. That this is what failed in CI is not proven.
SRF-SNIPPETSPINNER-1: the CI snippet of a mapping shows the spinner while another package client's text loads.
SRF-HOSTROWTWICE-1: a refused further host or custom header says its error once, at its row. SRF-ANCHORHELP-1: the help of a
project's trust anchors, and the API's description, say that the signatures are counted in the project. SRF-FOLDCOUNT-1: the
fold of a long text in the format settings says the number of lines the text has now. SRF-DEBROOTSUM-1 (Q-DEB-2720, H-5083): an
index of a local Debian repository lists at most 500,000 packages and 1 GiB, what Quader's own readers take; an upload past that
answers `409 deb_index_full`, and the dialogs say it in the reader's language. A package whose control data the index could not
list, or whose architecture its suite has no room for, is refused at the upload. SRF-APKROOTSUM-1 (Q-APK-1590 to Q-APK-1593,
H-5081): the same for a directory of a local Alpine repository, `409 apk_directory_full`; a rebuild holds one directory at a
time. SRF-CONDARENDER-1 (Q-CONDA-1590, Q-CONDA-1591, H-5082): the classic index of a local Conda channel is sent as it is
written, a virtual repository merges a local member from its rows, and the builds of one package in a subdirectory are held to
what a Quader remote reads, `409 conda_name_full`. SRF-RPMKEYFILE-1 (Q-RPM-1871): an RPM remote passes on the armored blocks of
a key file that has text before the key. SRF-EXPSUBKEY-1 (Q-RPM-1872): a key whose signing subkeys have all expired is refused
as expired. SRF-TESTEXPIRED-1 (Q-RPM-1873, Q-DEB-1321): the connection test of a remote whose key has expired runs and names the
key, and a Debian remote's test has the stage Signature. SRF-RATIO-2 (Q-ARCH-4300, Q-NPM-3460, H-5085): what a reader of tar
archives streams and does not keep is held to the archive's ratio in every format, and 24 of 28 refused old npm versions can be
published. SRF-TFPROVIDERZIP-1 (Q-TF-2420): a Terraform provider's zip may hold 10,000 files. SRF-VSXMEMBER-1 (Q-VSX-4430,
H-4917 closed): the `package.json` of a VS Code extension may have 4 MiB. SRF-LONGPATH-1 (Q-GENERIC-53, Q-STOR-870): a path has
at most 2,048 bytes in every format, every such path can be stored, and a longer one is refused with its length. SRF-COPYPATH-1
(Q-STOR-3800, H-5059 closed): a copy or a move with a target path that is too long is refused whole, before anything is written.
SRF-NPMPATHTEXT-1: npm's publish says that the name and the version are too long together. SRF-CHARTJOBPOST-1: the job that
publishes the charts checks the pages branch out into a folder of its own, so it no longer ends red after everything is out.
SRF-SCOUTRETRY-1 (Q-HA-4320): the report on a release's images is a job of its own that nothing waits for. The release of
v0.401.2 passed with both. Five changes of tests mend the nightly run: SRF-NIGHTRECOUNT-1 (R-STOR-047), SRF-NIGHTEDGE-1,
SRF-NIGHTNET-1, SRF-NIGHTP99-1 (Q-VULN-284) and SRF-NIGHTTOKEN-1; no bound changed, and SRF-NIGHTCACHE-1 left the queue, since a
leg builds what the cache has lost since 2026-12-22. SRF-ROOTTUF-1 (Q-SIG-4040, H-5055 closed, H-5089): the refresh of the
public Sigstore root goes on by itself after the project replaced a signing key; a version kept from before holds it back only
while its document verifies, and the audit event names what is let go. SRF-VIRTDELETE-1 (Q-REPO-530): the delete of a virtual
repository that another one lists names that one, or takes the repository out of it. SRF-TOKENCASE-1 (R-LIM-011): a limit rule
finds its technical token in any letter case. SRF-TOKENTYPES-1 (R-EP-010): the chart takes every kind of token an endpoint
accepts, and a test compares the two lists. SRF-OLDKEY-1 (Q-STOR-872): a property whose key could not be written today can be
removed. SRF-MODEL-2 (Q-MAL-1840): a harmless model file with a large vocabulary is clean, and a read of the storage that fails
while a model is checked is tried again. SRF-SCANLOST-1 (R-VULN-041): an image scan whose connection breaks in the middle of the
answer says that the scanner was lost. SRF-OCIKIND-1 (Q-OCI-2590): what is scanned as an image reads as an image on every
screen. SRF-MALMEM-1 (Q-HA-3800, H-4775 closed): the chart's memory check counts the model checks of all malware scanners.
SRF-READYTHRESHOLD-1 (Q-HA-4960): a replica leaves its Service after two failed readiness probes in a row. SRF-NGBUILDSEGV-1
(Q-ARCH-5540): the image's web stage builds as the job that checks the bundle does, and a crash says what it ran on.
SRF-CLAIMAUDIT-1 (Q-REPO-5220): a large save of claims is recorded in as many audit events as it needs, each marked as a part.
SRF-CONDAWINDOW-1 (Q-ARCH-7330, H-5020 closed): Conda packages whose `info/` repeats content from far back, conda 4.12.0 and
pytorch-tests among them, are read with a window of up to 128 MiB, by the upload, a remote and the malware scanner, whose own
container gets 1Gi by default. conda 4.12.0 itself was not run; that the window holds it follows from sizes written down before.
SRF-CONDAPLACE-1 (Q-CONDA-4620, H-4103 narrowed): a member of an uploaded package that names a place for its file stays out of
the channel's indexes, at any depth. SRF-CONDASIZE-1 (Q-ARCH-7331, H-4057 amended): a zip whose headers state two sizes for one
file is refused in every format that uses the shared reader. SRF-APKLINE-1 (Q-APK-4660, H-4937 closed): a long list of an Alpine
package stands on several lines of the index, and a single field too long for a line is refused at the upload. SRF-APKV3MERGE-1
(Q-APK-4661, H-5081): a virtual Alpine repository whose members list too much for one `Packages.adb` answers `409
apk_directory_full` for that file and serves the rest. SRF-APKTAR-1 (Q-APK-4662): the reader of an Alpine index holds the rules
of the shared tar reader. SRF-APKDIGEST-1 (Q-APK-4663, H-5091): the pages say that the names in the data part of an Alpine
package are not checked, and a test holds that no fact comes from there. SRF-HFLISTING-1 (Q-HF-2440): a long download from
Hugging Face reads its commit's list of files again from the store when the replica no longer holds it. SRF-HFTREE-1 (Q-HF-189):
the answer that lists a commit's files counts against the replica's memory. SRF-HFBIDI-1 (Q-HF-184): the Files tab shows a name
in the order of its characters. SRF-TRASHTEXT-1 (R-HF-036): the trash can says why a Hugging Face model cannot be restored, and
what to delete first. SRF-TOOLCHAINLOCAL-1 (Q-GO-3600): a publish of a Go toolchain into a local repository is refused with the
ways that work. SRF-COPYCLAIM-1 (Q-REPO-5380) and SRF-COPYFIRSTPUBLISH-1 (Q-REPO-8610, ADR-918), the two halves of the owner's
choice: a version that a remote fetched and that is copied under its own name claims no name, and the first own version under
such a name is checked and claims it, in every format that takes copies. H-3048 says since then that such names are no exception
at the default. SRF-EXEMPTCONFIG-1 (Q-OCI-5740, H-5086 closed): the bytes of a configuration, and not its type, take a manifest
out of the image scan. SRF-JOURNALSCRUBNAME-1 (Q-OPS-5530, H-5096): a journal entry is stored as it was written, or its change
is refused; the lines and the report of a replay pass the scrubber. SRF-MODELHEAVYCOUNT-1 (Q-MAL-5150, Q-HA-8270): no check of a
model file opens a large dictionary before it has its place, and the chart counts the two largest checks at their bounds, so the
worker's limit is 1536Mi by default. SRF-UPSTREAMPACE-1 (R-REPO-3270, Q-REPO-8410 to Q-REPO-8413, H-4199 narrowed, H-5094): a
remote can be given the most requests a minute it sends its upstream; the paced remotes of one upstream host share the number
across the replicas, what is stored is served at once, and what cannot wait answers `503 upstream_paced`. It is empty by
default, and the choice of the Chocolatey community feed carries 15. SRF-MISSINGDATAPROBE-1 (Q-REPO-8570, Q-VULN-3850, ADR-919):
a read of a remote's image that is refused because its scan data are missing starts the image's download, by tag, by digest and
through a virtual repository, and a scan that failed for a missing layer is due again once the layers are stored; H-814 says
what is left. SRF-RPMREPODATA-1 (Q-RPM-6120, H-5054 closed): below `repodata/` an RPM remote serves only what the stored
`repomd.xml` names, the key only as a key file, and each attached document only as what it is; an upload of two of these kinds
is held to its kind as strictly. SRF-GEMUNREAD-1 (Q-GEMS-2010, H-5024 rewritten): a gem a remote stored without reading it is
the version its path names, so a block, a finding and the cleanup by version reach it. SRF-MATCHCANON-1 (R-VULN-009,
Q-VULN-2530): a version an advisory lists is compared in the order of its format, as a range is, and the next sync evaluates
every ecosystem once more. SRF-PUBCANON-1 (Q-PUB-2380, H-5018 rewritten): a delivery rule, a download request or a question
about a pub version typed with a leading zero is folded to the version as the registry lists it; an exposure rule with a single
version in another spelling is refused with the right one named. SRF-PUBYAML-1 (Q-PUB-2420, Q-PUB-2421): the pubspec is read as
the YAML reader of the pinned Dart SDK reads it, and rare forms are read as written or refused with their line; 437 real
pubspecs read as before. SRF-TFLOGINCLOSED-1 with SRF-NPMSTART-1 (Q-AUTH-3980): one rule says which endpoint offers a browser
login, for Terraform, npm and the device login; `terraform login` and `tofu login` work on an installation without anonymous
access, and no login starts where its token would be refused. SRF-CONANLOGIN-1 (Q-CONAN-3180): Conan's login takes every token
the endpoint takes, a CI identity's included, and npm's setting governs npm alone. SRF-SCANZIPUNREAD-1 (Q-MAL-12610,
Q-MAL-12620, H-4057 amended): a zip that uses zip64, has bytes before it or states another count than its directory holds is
handed to the scanner whole and then member by member, read by Quader itself; a member that cannot be read makes the zip not
checkable, never clean. SRF-GEMLOCAL-1 (Q-GEMS-5800, H-5016 narrowed): a local RubyGems repository takes a build for each Ruby
of a gem built with `gem build --content-addressable`, each at its content address; any other gem keeps the name of its
platform. SRF-RENDERSNPMCI-1: the scripts of the web interface never install through a link, a git worktree clones the main
checkout's packages, and `UI_NO_INSTALL=1` forbids an install ([why](../open.md#3--findings-of-tests-and-ci)).
SRF-COMMITTAGORDER-1 (Q-UI-2395): an image's page lists the images a tag names first and those only a commit tag names below
them, behind "Commit tags", in the same section as the tab Upstream. SRF-NPMOLD-1 (Q-NPM-7690, H-5019 changed): a publish takes
a tarball that names a folder twice and one that is a plain tar; of 26,197 real tarballs 56 stay refused, where 60 were.
SRF-LOGUPSTREAM-1 (Q-OPS-9800): the key `log.upstream.enabled`, which nothing read, is gone, and the level of a component
governs its upstream log. SRF-NUGETCOUNT-1 (Q-NUGET-8150, H-5105): the pages say that the count of a search through a virtual
NuGet repository is an estimate. SRF-TF19ROW-1: the option of a state backend in Quader is gone from Q-TF-19's table.
SRF-RENOVATEPAIRS-1 (ADR-130, Q-ARCH-1680): a new Go, cert-manager or HAProxy Ingress version opens its pull request only with
every pin that belongs to it, and a new Syft on the day of its release. SRF-LOGINNAMES-1 (Q-AUTH-8170, Q-AUTH-8180,
Q-ARCH-14990, H-2720 closed): `npm login` replaces a token that has run out and `npm logout` removes its line, a login says of a
repository only what its token may see, and a mistyped address is told on the approval page before a token is stored. It
reverses the row of the logins in Q-ARCH-1602. SRF-BASTIONLOGIN-1 (Q-BAS-5950, Q-BAS-5951): the manual lists which logins of a
client work at a Bastion and what to do where one does not; nothing in how a Bastion answers changes. SRF-SHATAGS-1 (Q-OCI-356,
Q-UI-2395, Q-UI-1958, Q-UI-1150): a tag of `sha-` and 7 to 64 hex digits is a commit tag, the cleanup lists name a commit tag
without its hash, and a leading tag of more than 24 characters wraps in its cell. SRF-SCANZIPLOCAL-1 (Q-MAL-16770, Q-MAL-16780):
every member of an artifact that is a zip is read by Quader's own reader and handed to ClamAV as a file of its own, whatever the
artifact begins with; a member that cannot be read makes it not checkable, never clean. A PyTorch archive above the scanner's
bound on one file stays the model check's alone. SRF-WHOAMISHARED-1 (Q-BAS-10460): two answers that depend on who asks, Hugging
Face's `whoami-v2` and the version document of Terraform's provider mirror, are kept by a Bastion for nobody else, and check 38
of the kit asks every format for it. SRF-VALKEYBOUND-2 (Q-HA-12860): the integration test of a slow Valkey holds a command to
the same bound, counted over the time its process ran. SRF-SCANZIPNESTED-1 (Q-MAL-21410, Q-MAL-21420, H-2541 extended): every
file of a zip inside an image's layer, an archive or another zip is checked on its own, down to the second level.
SRF-SIGSTOREP384-1 with SRF-CURVEWEAK-1 (Q-SIG-8750, Q-SIG-8751): a genuine Sigstore signature by a P-384 or P-521 key verifies,
and a key Quader does not read is called not supported and named, no longer weak. SRF-APKREMOTERATIO-1 (Q-APK-16630, amends
Q-APK-1592): a remote reads the index of an Alpine repository by its sizes alone. SRF-APKFILLINFO-1 (Q-APK-16631, narrows
Q-APK-36): a fetched package whose entry an upload would refuse is stored, served and marked, and its row keeps only what names
the file and a valid origin. SRF-EXPIREDARCHIVE-1 (Q-RPM-14500 to Q-RPM-14502, Q-DEB-7390, H-5110): a remote RPM or Debian
repository of an archive can accept signatures of keys that have expired since, by an advanced setting that is off by default.
SRF-RANGEWAIT-1 (Q-REPO-13400, Q-REPO-13410, Q-REPO-13420, H-2927 and H-2928 narrowed, H-5111): on the replica that fetches a
file, a request for a part of it and every further client read it as it arrives, and its last 64 KiB leave only once it is
checked and stored. SRF-ANSIBLELEFTOVER-1 (Q-ANS-14850, H-5112): a version of a remote Ansible repository goes with its archive,
what was read from it goes with the last of the archive and its document, and all of it comes back when the archive is fetched
again. SRF-REREAD-1 (R-STOR-019, R-OPS-019, Q-STOR-8750): a file a remote stored but could not read is read once more from the
store after an upgrade, and after a change of the reader's limits, for the seven formats that mark such files; check 39 of the
kit compares the second read with a first fetch. SRF-TAKEOVERTEST-1, test only: a test of the background fetches failed once
beside other work, because its store never finds an entry, so a client that looks late starts a third fetch; the store of the
test now commits once both clients share one fetch. In the product a fetch stores its entry before it ends (read).
SRF-DEBNAMEFORM-1 (Q-DEB-17210, Q-DEB-17220, Q-DEB-17230, ADR-923, H-2468 closed, H-5065 extended): a Debian remote's rules
decide a package file by the package its index or its control data names, an archive that keeps its package files below `dists/`
can be used through a remote, and a version leaves the list with its cached file whatever the file is called. The bundle SIGHT,
six rows, server answers only. SRF-CLAIMVIEW-1 (Q-REPO-18850): the package list, a package's pages and the suggestions leave out
a remote's package whose name a local repository claims for the whole format; who manages the remote still sees it, and so does
a reader of a virtual repository whose pin rule serves it from there. SRF-FINDCLAIM-1 (Q-MAL-26850): the malware finds, a blob's
status, the signature findings, the refused downloads and the gate's preview ask the files view's one rule about such a name.
SRF-FINDPLACE-1 (Q-MAL-26860), wider than its row: a filter of the malware finds or of the signature findings, by a repository
or by a text, is met only by a file the caller sees. SRF-MALWAREVIEWS-1 (Q-MAL-26870): the scan controller's queue and the
oldest checks name the first of a blob's first 20 files that the reader sees, and none where all are kept. SRF-SYMBOLVIRT-1
(Q-NUGET-13580): the files view and the item API of a virtual repository route a file of no package by its routing name, so
claims, pin rules and a member's patterns decide a symbol file there too. SRF-TRASHDEPLOY-1 (Q-STOR-9230) held in part: by the
repository's name alone the list answered already, and the `404` came only with a path; the request now asks for the repository
as a whole, and each entry is decided on its own. SRF-GOFILESGATE-1 (Q-GO-10790 to Q-GO-10792, H-5098 closed, H-5117): under
`require` a Go remote serves a stored `.zip` or `.mod` on any road only with the verified record of its checksum database, else
`403 go_not_verified`; a lookup compares every stored file of the version before it records it as verified.
SRF-SCANBROKENINNER-1 (Q-MAL-26930, H-5118): a file inside an artifact whose content breaks is handed to the scanner as it lies
there and the check goes on, a find before the break counts, and the artifact's own archive and every bound answer as before.
SRF-RPMEPOCHCACHED-1 (Q-RPM-20090, Q-RPM-20100, Q-RPM-20110, ADR-924, Q-RPM-59 and Q-RPM-9830 amended, H-5120): a package an RPM
remote fetches before its folder's metadata are read is named by its own header, with its epoch, and a block that rests on the
file name's version alone waits for the stored file. SRF-RSASIZES-1 with SRF-ED25519LATER-1 (Q-SIG-14380, Q-SIG-8750 and
Q-SIG-8751 amended, H-5121): in the Sigstore family an RSA key of 2,048 to 8,192 bits verifies, by key and by certificate, and
an Ed25519 key that is added later verifies what it signed; only a named key that refutes makes a signature `invalid`.
SRF-SIGSTORESTDERR-1, documented and not removed: the manual's page on limitations and R-OPS-009 say that the verification
library writes a line of its own to standard error. SRF-REKORV2CURVE-1, test only: three genuine bundles by a P-384 key with an
entry of the newer transparency log are `valid`, and no change of the product was needed. SRF-FAILEDOVERINFECTED-1
(Q-MAL-26970): a malware find is lifted only by a check that read the file and found nothing, or by a release; a later check
that failed stands beside it, with its date and its reason on the file's page, in the mark's details and in the opened find.
SRF-TFLOGINSTALE-1 (Q-AUTH-13850, Q-AUTH-3980 amended): `terraform login` and `tofu login` work with a stored token that has run
out and with an ended session of the browser. SRF-COPYFINDINGS-1 (Q-VULN-9560, Q-VULN-402 refined): a version that a copy
brought out of a remote keeps its public findings, its blocks and its place in the grade when its name is claimed; a claim makes
internal only the repository's own versions. SRF-ZIPDESCRIPTOR-1 with the find SRF-ZIPHEADERPAIR-1 (Q-ARCH-20740, H-5124): the
shared zip reader refuses a member whose headers disagree about the compression method, that either header marks as encrypted,
or whose data descriptor does not follow the data with the directory's checksum and sizes. SRF-VIRTUALCACHE502-1 (Q-REPO-24640):
a virtual repository goes on to its next member when one fails to check a file it holds; the first failure is the answer when no
member serves the file. SRF-BLOCKDELAY-1 with SRF-BLOCKMARKERLOST-1 (Q-LIM-10040): R-LIM-025 names the second flush after the
refusal as the time a block begins, and a block whose marker did not reach Valkey is sent again with every flush until Valkey
holds it. SRF-DEBVALIDUNTIL-1 (Q-DEB-23060 to Q-DEB-23062, H-5126): `deb.acceptExpiredReleases` lets a Debian remote with keys
take releases past their `Valid-Until`, the signature still checked; the connection test states the date, and a mirror notes a
suite whose release has expired and goes on with the others. SRF-WORKERCOPYHOST-1 (Q-ARCH-26810, H-5129 closed): a copy, a move
and a restore that run as jobs decide on a worker of its own what the request would, with the worker's one format host, and a
job's fetch names who asked for it in the list of the downloads from upstreams. SRF-GOCOPYLOOKUP-1 (Q-GO-16940, Q-GO-16941,
ADR-926): a copied Go version that no checksum database verified carries a note in the preview and in the report, and the same
copy again brings the record the source has gained. SRF-TARFIRSTHEADER-1, with GAP-24 (Q-MAL-32970): the malware check takes a
file for a tar archive only when the checksum of its first header is right too. SRF-ARRIVINGHOLD-1 (Q-STOR-21380, H-14
rewritten): one counter for each caller and replica holds a caller's uploads, the files it fetches through remotes and the
arriving files it reads to its share of the spool; a fetch beyond it is answered `503` with `Retry-After`, a reader beyond it
waits for the stored file. SRF-FILESWALKON-1 (Q-STOR-21500, Q-STOR-21501, Q-GO-17100): the files address of a virtual repository
goes on past a member by the rule of the format's address. SRF-GATECLASSIFYAPI-1 (Q-SIG-20770): on the role `api` too the
signature gate tells an artifact from the files that go with it. SRF-GOCOPYRECORD-1 (Q-GO-23370 to Q-GO-23373): a Go version's
verification record carries the identity of its checksum database, and a virtual repository counts only a record of the database
it relays. SRF-APICOPYUPSTREAM-1 (Q-ARCH-33160): on the role `api` a copy, a move or a restore that has to ask an upstream
becomes its job, and the trash can says what a restore left behind. SRF-SCANMEMPEAK-1 with SRF-MALSLOTSMEM-1 (Q-HA-19320,
Q-MAL-45550): one figure says what a slot of the malware scanner may hold, the default limit of its container is 1536Mi, and the
chart refuses a limit its slots do not fit. SRF-COPYFETCHSIDE-1 (Q-STOR-21860, Q-STOR-21870, Q-STOR-21880, ADR-927): a copy that
could not fetch a file from its source remote says why, whose failure it was and whether copying again can help.
SRF-UPGRADERELEASETEST-1, a test: the upgrade from the published release asks for exactly the background migrations the new
version declares. SRF-FIRSTCLIENTPACE-1 (Q-REPO-31350 to Q-REPO-31380): a file a remote keeps in the replica's spool is fetched
at the upstream's pace, and its first client reads the arriving file as every other does; a file staged in the object store
still goes at its first client's pace (H-5145). SRF-PYPICOPYSIDE-1 (Q-PYPI-7170): a PyPI release that is not copied for a stale
project page says why, whose failure it was and whether copying again can help, and the refusal is a conflict.
SRF-FETCHSLOTSHARE-1 (Q-REPO-38290 to Q-REPO-38330, H-5150): the requests of one caller hold at most a part of what a remote
fetches at a time on a replica, and of the replica's slots, three quarters by default (`proxy.max_caller_fetch_percent`); a
further request waits and then reads a `503` that names its own part; and a file that lies whole on the replica is written to
its client without a slot. SRF-CUTREJOIN-1 (Q-REPO-31350): a client whose answer is cut because Quader refused the file gets the
cut when that fetch has ended, so its next request asks the upstream anew. SRF-SLOWCLIENTCLOCK-1, a test: the test of a transfer
its own client slowed no longer depends on the order of its goroutines. SRF-SLOTSCOMMIT503-1, a test: the test of the fetch
limits while every commit is held no longer depends on the machine's speed. SRF-NPMHARESETORDER-1, tests alone: every end-to-end
test that counts what a mirror's upstream served sets the counters back before the remote exists, and a failure names the
missing files; what its run on its branch shows and does not show stands in [section 3](../open.md#3--findings-of-tests-and-ci).
SRF-STAGEDNOLENGTH-1 (Q-STOR-28720 to Q-STOR-28760), decided and built on one day: a file whose length the upstream does not
announce reserves what has arrived of it and one part ahead, and nothing while it fits in one part; before, it reserved the
largest size the remote takes. A caller refused for its own share no longer has that refusal answer another caller who waits for
the same file. SRF-RENDERSEEDEGRESS-1, the seed of the render check alone: the remote of rubygems.org stores the versions of the
installation's own local repository before the seed puts it online, so that the index of the virtual repository above it is
built without asking the public registry ([section 3](../open.md#3--findings-of-tests-and-ci)). The bundle BASTION:
SRF-CATSLOW-1 (Q-BAS-37540, H-4886 narrowed and renamed): the reads of the catalogue with one Bastion's token hold at most a
quarter of a replica's work memory together, and one beyond it waits shortly and reads `503 server_busy`; SRF-GRACEINVALID-1, a
test and a decision (Q-BAS-37520): a credential that was rejected before an outage keeps its `401` through the grace period, and
one the Bastion has not seen gets `503`; SRF-BASKIT-1 (Q-BAS-37530): check 12 of the format kit asks for a document's other
forms and holds the format to naming the header that chooses them, and every format passed unchanged; and SRF-BASFLAKE-1, tests
alone: the tests of a rotated token and of a malformed token file wait for the report and for the log's lines. SRF-TESTWAITS-1,
tests alone, with the row SRF-PROXYTESTCLOCKS-1: the integration areas `proxy` and `debvirtual` wait for the state they assert
and not for a guessed time. SRF-READERDEADLINE-1 (Q-ARCH-41240, Q-CONDA-12060): the shared tar reader looks at the end of its
time before every read of decompressed bytes, and a conda package that is not read in time is refused with a sentence that says
so, where it answered a server error; it also wrote on conda's page that the content beside `info/` stays unread (H-4051
renamed, H-4050 written again). SRF-MEMBERPROBEWAIT-1 (Q-REPO-45760): the asking of a settings change ends after 10 s, or half
of what the request has left, and the names without an answer stand in the confirmation as not checked. SRF-GEMSBUILDTRIGGER-1
(Q-REPO-45790, one migration): a changed description or administrator's note starts no index build in RubyGems, Debian, RPM and
conda. SRF-ANCHOREXPIRY-1 (Q-UI-1876): the list of trust anchors warns only once every key or certificate of an anchor has
expired. Six rows left the queue without a package. SRF-STAGEDSHARE-1 was closed by SRF-STAGEDNOLENGTH-1 (Q-STOR-28760).
SRF-CEILINGETAG-1 was built with GAP-46's second part, landed with chain 50. SRF-RPMGAPTEXT-1 fell with H-4014, whose text it
was to complete and which GAP-51c closed. SRF-PYPIENTRIES-1 was closed by SRF-PYENTRIES-1. SRF-GOVIRTCLAIM-1 was closed by
SRF-COPYCLAIM-1, with whose case the tests of Go's virtual repositories run at the default of the automatic claims.
SRF-NUGETVULN-1 was decided already: whoever reads a NuGet repository reads its vulnerability page (R-VULN-018, Q-VULN-301), and
H-486 says what that tells. A row whose column "After" says "its decision" waits for one.

| Package | What its builder gets as the frame |
|---|---|
| SRF-BOUNDSENTENCE-1 | Decided on 2026-12-24: its frame, with the decisions and their options, stands in [follow-ups.md](security-fixes/follow-ups.md). As reported: for a file refused at a bound of a format's reader the tab Downloads says that a Maintainer or Owner can raise the repository's limit, which does not help. As decided: a failed download names a remedy only where its bound says who can raise it (nobody, an operator with the setting's name, or the repository's settings); the archive readers mark their bounds, so seven more formats no longer call Quader's refusal the upstream's; a reader's refusal stands at "Reading what the upstream sent". It refuses no package more or less. It is built on SRF-PUBWALK-1, landed, and lands before SRF-BOUNDKEYS-1; not beside SRF-REFUSEDDOC-1, SRF-REFUSALKIND-1, SRF-RATIO-2 or SRF-PUBENTRIES-1 where they touch the same files. A UI change: the owner sees the preview with the sentences in both languages before it lands. |
| SRF-PANIC-1 | The job runner recovers only a handler's own goroutine. The goroutines these jobs start go through `internal/panics`, as `internal/malware/job` does since SR-004's fix, and their trees join the architecture test: `internal/vuln/imagescan/service.go:360`, `grype.go:260`; `internal/vuln/sync/records.go:162`, `:175`, `:185`, `states.go:135`; `internal/signatures/job/job.go:408`; `internal/signing/job/job.go:346`; `internal/backup/verify/verify.go:559`, `internal/backup/restore/blobs.go:68`; `internal/blob/verify/verify.go:336`, `internal/blob/scrub/scrub.go:134`, `recheck.go:38`. Each row or item ends with a state of its own that is not retried for ever. |
| SRF-GROUPUI-1 | The group member picker still offers the local administrator (the pick answers `409 break_glass_immutable`), and a leftover manual membership still shows **Remove**, which the API now refuses: the picker leaves it out, and a leftover membership has a way out. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-BAKUI-1 | The management API carries `signatureKeyId` and `refused` for a stored backup; the screen Stored backups shows neither. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-CIGRANT-1 | The path patterns of a CI mapping's inline grants are judged before the CI service validates the grants, so only the request body bounds their number (nothing is cached, and the saver's right is checked first): validate first. |
| SRF-EXPLAIN-1 | `internal/authz/explain_service.go` (around line 311) copies a project mapping's stored inline grants with bare keys into a context that expects `project/key`. Read only, not shown: a test of a project mapping's explanation first, the fix if it fails. SRL-EXPLAINHIDDEN-1, landed since, changed `Ownership.Explain` in the same file and added `Engine.explains`; `mappingOf` is untouched. SRF-EXPLAINEP-1 may ride with it. |
| SRF-COMPANION-1 | H-4810, read and not run: when a copy adds only a companion (PyPI's core metadata or provenance, a gem's attestations) to a file the target already holds, the companion is stored and the held file's row does not name it. PyPI's page does not announce it, and a later copy or removal of the gem leaves the attestations behind. A test shows the state first; then the two copiers write the companion into that row. |
| SRF-MEM-2 | (1) H-4815: a process without client endpoints has no memory guard, so the charges of mirror and discovery code (for example `internal/formats/hex/mirror.go`, `cran/mirror.go`) count nothing. (2) Helm's `PrepareFill` charges 20 times the index's size. Measured by SRF-MEM-1's builder on `PrepareFill` alone, with a real index of 27.7 MB: at a container limit of 1 to 1.25 GiB the replica refuses new requests for 1.5 to 3 s when the index is read again, 0.6 to 0.9 s of it added by SRF-MEM-1; the meter (`workmem.NewMeter`) charges what the read takes. Since GAP-49 an index is read chart by chart and charged 4 times its size and 20 times what is parsed at once (Q-HELM-3810), so this point is measured again first. Left by GAP-49's builder: the factor for a very dense YAML, and the catalogue's read of a Helm index, which is not charged. (3) A refused flight is logged and not counted in `quader_http_requests_shed_total`, which counts requests: left unless an operator misses it. (4) Once a worker has a memory guard, a heavy place of the model checks is a charge to it (found while SRF-MODELHEAVYCOUNT-1 was decided). |
| SRF-BUSYTEXT-1 | A download that found no room in the replica's memory ends `server_busy`, and the download queue shows the generic sentence of a failure inside Quader: one sentence of its own in `web/src/app/features/repositories/downloads/download-words.ts` that says whose it was and that it is tried again (R-UI-299). A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-GEMSMEM-1 | H-4841, measured by SRF-GEMSIDX-1's builder: the index job holds about 0.9 GiB of heap for 1.8 million versions and 2.1 to 2.5 GiB for 4.9 million versions of one gem, the bound; the chart's default worker has 1 GiB. The specs files are written gem by gem, and the job charges what it holds through the meter (`workmem.NewMeter`). Left unless it is seen: a lost or corrupt state object in the store fails every run until a reindex. |
| SRF-ANSMEM-1 | H-4836, measured by SRF-ANSDOC-1's builder: fragments with thousands of empty options held 417 MiB from 15 MB of source, within the 16 MiB bound of the JSON. The generator's trees and the fragments it keeps are charged to `workmem`, as RubyGems charges; the charge needs a context, which reopens Q-ANS-175. |
| SRF-FILEWHY-1 | A manager of a remote sees in the file browser a file that answers 404 when it is asked for (a name a global claim covers, a version an endpoint's rules hide) and is not told why: one field of the file's row and one sentence in the file view. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-FILESDOCS-1 | SRF-FILES-1 examined OCI under `/files/` on an endpoint with exposure rules (`edge.ExposureOf`, the optional contract interface `PathExposer`). The stored upstream documents of the other formats under `/files/` were not examined: one check per format that stores such documents, and `PathExposer` where a path names a hidden version. |
| SRF-QUEUETABS-1 | Since SRF-QUEUE-1 the lists of the queue, bulks, syncs, search and levels answer 404 to a reader of an unlisted generic remote who reads it only by its level. The repository page still shows that reader the tabs Upstream and Downloads. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-REQNAME-1 | H-4859: in the mode `allExceptBlocked`, asking for an allow of a version a rule blocks still asks the upstream about a name the caller may not read (`requests.Check`). The name's read is decided first, as the catalogue does since SRF-QUEUE-1. Left as decided: a manager with a narrowed token can start or preview a name that token does not read. |
| SRF-PARSECHARGE-1 | H-4883, measured by SRF-OLLAMA-1's builder: the parse of a manifest is charged by its bytes, and dense JSON (very many small values) takes more. OCI's parse has the same charge. A remote charges the parse of a manifest in neither format. The charge follows the number of values, which the bounded readers already count. |
| SRF-OLLREFS-1 | H-4882: within its bounds one pushed list links about 600,000 pairs of model and layer, each a row of one transaction (derived, not run). A bound on the pairs, or the rows written in parts; the builder measures the transaction first. |
| SRF-OLLKEY-1 | A remote refuses a model whose config, template or another small file is above 4 MiB, and the refusal names no setting (`AcceptResponse` and `InspectFill` of `internal/formats/ollama/remote.go`): the bound's key goes into the error, as R-UI-299 asks. |
| SRF-AUDITCOUNT-1 | `authz.denied` is written beside the request, up to a second later, so a test that counts all audit events can count a refusal of its own. The test of a new repository's defaults, which failed so in CI, counts since 2026-12-24 every event but those. The tests of the areas `identity`, `authz`, `upstream` and `bastionreg` that count all events were only skimmed: each waits for the event or leaves its own refusals out. |
| SRF-OWNERHINT-1 | The hint at **Details** of a project's settings says that the section shows who owns the project; since SRL-PROJECTREAD-1 a caller who is not shown the Owners has no such line. The change that gave projects icons of their own touched that screen and did not take it; it landed on 2026-12-24, so this is free to start. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-ACTIONPIN-1 | Renovate's run of 2026-12-23 could not look up `aquasecurity/trivy-action` ("no-result"), so its pin gets no updates (H-4881). The builder finds out why (a tag scheme, a moved repository, the token) and mends the rule or the pin. |
| SRF-NUGETMIRROR-1 | H-4925: a mirror that takes its names from the catalog or the search decodes the catalog index, a catalog page and a search answer whole, each within 32 MiB, neither counted nor charged. It is live only where an administrator set up such a mirror. `mirror_feed.go` and `mirror_listing.go` of `internal/formats/nuget` take the readers of SRF-NUGET-1 (`remote/reader.go`); the catalog gets a bound of its own, because nuget.org's index lists tens of thousands of pages. |
| SRF-COMPOSERLOCAL-1 | H-4930: `LocalDocument` writes the entry of every version a local member holds, up to 20,000 versions of at most 1 MiB each; the merge charges the part once it is written, and nothing bounds it. It gets a bound of 64 MiB, a rendered document's. With it: the output buffer of `renderRemote`, and the stored document's own bytes in the readers other than `PrepareFill`, unless SRF-FILLCHARGE-1 charges those in the engine first. |
| SRF-FILLCHARGE-1 | Read by SRF-DECODE-2's builder: a format's charge ends with `PrepareFill`, but what it hands to `OnFill` is held until the fill is committed (Cargo: up to 64 MiB). `formats.Prepared` gets a release hook, so the charge lasts as long as what it stands for. The second part: the bytes of a stored document are charged by nobody when a page or the catalogue reads it (H-1730), nor when a mirror does; for CRAN's lists that is up to 64 MiB a document (SRF-CRAN-1's builder). The engine charges them once, for every format, and no format by itself (SRF-HFDOC-1's builder). |
| SRF-ANSROLES-1 | SRF-LISTS-1 bounded a role lookup, a role's version list and a collection document (Q-ARCH-1583). Four more readers of role documents decode without a count: `renderRoleSearch`, `parseRoleFacts`, `parseRoleContent` and those of `catalogue_roles.go`; they take the same limits. With it, two refusals get their bound's key, as R-UI-299 asks: Ansible's `MaxDocumentBytes` and the number of results of a Conan search. |
| SRF-PYPIURLMAP-1 | Within the bound of 100,000 files a PyPI page can map up to three addresses a file, about 300,000 statements in the transaction of one fill (derived, not run). The builder measures it first; then the rows are written in one statement a batch (`recordMappings` of `internal/proxy/metadata.go`), which every format gains by. |
| SRF-BOUNDKEYS-1 | The bound of 1 MiB for one entry of a Composer document and the depth of a JSON document (64 levels) carry no bound key, so a failed download reads as the upstream's fault. They get one each, set in `internal/formats/untrusted` where the shared reader refuses, with the sentence of R-UI-299 (H-4538). The bounds of an Alpine index before its decode, 64 MiB and 100:1, carry no key either (SRF-APKIDX-1's builder). With them the keys for the window and the dictionary of the shared Zstandard readers, which SRF-CONDAZSTD-1 left to this package: a remote's fill refused for the window still reads as the upstream's failure (Q-ARCH-1598). |
| SRF-CATWORDING-1 | The catalogue's engine words every `upstream_item_too_large` as the limit `proxy.catalogue.max_document_bytes`, for every format, also where a format's own bound refused the document. SRF-COMPOSER-1 kept `upstream_error` for its refusals for that reason. The engine takes the bound from the error (`errs.BoundOf`) and names the setting only for its own. |
| SRF-COPYSCAN-1 | A copy asks the gates without a wait. Right after an upload into a repository that serves only checked artifacts it answers `malware_check_pending`, and it does not ask for the priority scan a download asks for. Left unless users run into it. |
| SRF-COPYBATCH-1 | A copy takes 8 ms or more a file (2,001 files in 16 to 18 s, measured): a savepoint and several statements for each unit, and one read of an item for each file. The reads and the statements go in batches; the gates themselves take 2.1 to 3.0 ms a file. |
| SRF-COPYBLOB-1 | A download asks whether the stored blob is usable, a copy does not ask it of the source. The question joins `sourceGates` (`internal/files/copy_source.go`). |
| SRF-COPYNAME-1 | Read, not tested: when an examination keeps a version in part, the refusal `source_gone` can name a kept path to a caller with `read`. A test shows the state first; then the message passes the filter of the others (`planSight`, Q-STOR-866). |
| SRF-APKLEDGER-1 | `charges` of `internal/formats/apk/charge_test.go` is a second stand-in beside `formattest.WorkLedger`. It is no plain switch: one test asserts that the guard's own error comes back unchanged, and the ledger makes a new error for each refusal. The ledger takes the error it answers with, then the stand-in goes. Four tests of GAP-55 use the stand-in too. |
| SRF-CRANMANUAL-1 | Members that together have more than 256 field names or 8,000,000 cells answer `PACKAGES.rds` with 502 `upstream_item_too_large`, and R goes on with `PACKAGES.gz` (Q-CRAN-123). `docs/manual/formats/cran.md` does not say so: a paragraph passed the page's limit of 1,500 words and was taken out again. One row of the page's table of errors, and one cut elsewhere on the page; it goes with the next pass over the manual. |
| SRF-HEADSTAGE-1 | Read, not run: an answer whose head is above 256 KiB (Q-ARCH-1594) shows in a remote's connection test only as "The request failed." The HTTP stage names the bound and says that it is Quader's own (R-UI-288). A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-APKSTAGE-1 | An index refused for its `pkgname-spec` (Q-APK-84) keeps the reason code `apk_index_unreadable` in the connection test, so the fixed sentence "not with an index apk reads" stands above the message that is right. It gets a reason code of its own, with its words in both languages. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-REFUSEDDOC-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-REFUSALKIND-1: one shared code and class for a document or an archive that Quader refuses by a rule of its own. |
| SRF-GEMPATHUI-1 | `gemOf` (`web/src/app/api/rubygems-api.ts`) reads a path by a rule of its own, which differs from the server's one reading (Q-GEMS-60) only for names such as `http-2-next-1.0.3`. It takes the server's rule, with the next change of the upload dialog, and SRF-GEMPLATFORM-1's rule for the last part of a file name (Q-GEMS-63). |
| SRF-READMEAUTH-1 | H-4983: the README renderer keeps an absolute link to Quader's own origin, and the browser marks the click `same-origin`, so such a link to the connect start still connects the reader's own account (run by the builder). `anchor` of `internal/packages/readme/render.go` drops links to Quader's own `/auth/`; `OwnOrigins` is already an option there. That covers a README's link to the start of a new sign-in as well (SR-256). |
| SRF-RPMSTAGE-1 | The connection test reads `repomd.xml` alone, so it passes where only `primary` names another server, and the first fetch is then a 502 (H-4986). Either a stage reads `primary` through the scan of SRF-RPMBASE-1 (Fedora's took 1.2 s; since SRF-RPMZCKSAME-1 its signature is `CheckAddresses(r, location, Named, max)`), or the stage says that it read `repomd.xml` only (R-UI-288). A UI change: rendered, looked at, and shown to the owner before it lands. The refusal of such a repository answers `502 upstream_error`, and it is Quader's own: it is checked against R-UI-299 here (found by the triage of 2026-12-26, not traced). The rest of H-4986 is an accepted limit. |
| SRF-TWINNAMES-1 | (1) `internal/signatures/scheme/openpgp/ansible.go` still reads `MANIFEST.json` and `FILES.json` without regard to the letter case of their members; the effect is a needless `digest_mismatch`. It takes the reader SRF-ARCHIVE-1 built. (2) npm's own check of a second `package.json` does not catch a trailing dot (`package.json.`). |
| SRF-IPV6FOLD-1 | Read, not run: (1) the audit events of refused CI exchanges are summed by the full address (`internal/ci/exchange_denials.go`), so an IPv6 client that changes its address can cause up to 10,000 events a minute and replica, also for requests refused with 429. The key becomes the `/64`; the event keeps the full address. (2) The fold to the `/64` exists in several copies, all correct (`admitStart` of `internal/auth/clilogin/service.go`, `limits.AddressPrefix`, `AddressKey` of the Bastion's guard, the documentation search): one helper. |
| SRF-EXPLAINEP-1 | H-4992: on an endpoint with exposure rules, the explanation of a repository the endpoint exposes still names, for a package no rule exposes, the caller's grants on it, and for `deploy` also its owners, its reservation and whether versions exist; `deploy` on an exposed virtual repository names a deployment target the endpoint hides. Metadata the caller may read elsewhere, never content. The same file as SRF-EXPLAIN-1 (`internal/authz/explain_service.go`): the two may be built as one. |
| SRF-LONGTEXT-1 | Read, not run: a property's value holds 2,400 characters (`item_properties.value`), and neither PyPI's `pypi.summary` nor RubyGems' `gem.licenses` is cut to it; `pypi_files.requires_python` holds 4,096. A longer text fails the upload or the fill with a database error. A shown text is cut (`storedtext.Cut`); a Requires-Python is not, since a cut one is another condition: the builder decides between a refusal that names the field and a wider column. |
| SRF-TEXT-3 | Read, not run: (1) the line of a remote gem's index (`info_line`) with U+0000 in a field Quader does not know still fails that gem's fill; (2) a number outside what `numeric` holds, in a version's attributes, an audit event's details, or an Ansible collection's `collection_info` or `doc_strings` (SRL-ROWTEXT-1's builder), is still refused by `jsonb`; (3) a job's arguments are not cleaned when it is queued (`internal/jobs/queue.go`); (4) Go's column of facts has no owner; (5) this plan gave SRF-TEXT-2 the writers that record a signature in a commit hook or a fill, and its report names none: they are looked at here. All by the rule of Q-ARCH-1596, with `internal/storedtext`. |
| SRF-DECODERCHARGE-1 | Decided by the deciding agent on 2026-12-25. The shared decoders charge the replica's memory guard by themselves, from the stream's own header and before they allocate; the wait for room ends with the request, as `503 server_busy`. He is told: under overload an answer is `503` and "try again". |
| SRF-PUBENTRIES-1 | Quader refuses a pub archive of more than 10,000 entries; the public registry admits 65,536 files. The largest real archive read holds 6,828, so nothing is lost today. A prototype with the registry's number reads all 578 archives of the sample and breaks the unit test that the caller's limits apply. |
| SRF-GEMHYPHEN-1 | Decided by the deciding agent on 2026-12-25. The fill of a remote takes the two files of the public registry whose version is listed with a hyphen, and records them as their path reads. SRF-GEMUNREAD-1 and SRF-GEMLOCAL-1, which change the same files, have landed. |
| SRF-SCANSEED-1 | Nine places under `web/e2e/renders` seed images with `diff_ids: []`, which the scan holds as unreadable since SRF-EROFS-2. They name the digest of each layer, as `dockerLayers` of `seed.ts` does. The renders of the screens that show a scan are looked at. |
| SRF-SCANREASON-1 | As reported, not examined: the sentence of a failed scan reaches the administrator's view only, not the image's page; a scan past its last attempt still says that it is tried again. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-GONELOG-1 | The requests dnf5 gave up on (SRF-RANGEWAIT-1) stand in the request log as `500`, although nothing in Quader failed and nobody read the answer. The builder looks which status and level a request gets whose client has left, for every route, and what the metrics count. Since SRF-RANGEWAIT-1 (landed with chain 38) such requests are rarer; how they are logged is unchanged. |
| SRF-REFUSALKIND-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-REFUSEDDOC-1. A refusal by one of Quader's own readers is remembered at once and reads as Quader's in every format, on the tab Downloads and in the answer (R-UI-299). A screen. |
| SRF-UNREADPAGE-1 | The mark `<prefix>unread` stands among a file's properties only, for every format that sets it. The version's page says in one sentence that Quader could not read the file and what is therefore missing. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-MANAGEASK-1 | Many reads under `internal/api/v1` ask for `manage` through `Decide`, which records a refusal, only to choose what they show. Measured by SRF-ADDRAUDIT-1's builder: a plain reader who opens a file of an OCI remote leaves one `authz.denied`. The audit log merges repeats within its window, the counter of refused decisions counts each. First `kept.manages` (`internal/files/kept.go`) and the package and version pages (`packages_api.go`), then the search suggestions, the vulnerability reads, the malware and signature lists, the download queue's lists and rows, the upstream tab, the mirror's failures and the delivery requests; `mayValidate` too (read only). Each takes the question that records nothing, `manages` of `internal/api/v1/upstream_address.go` (R-AUTHZ-029). A row that an operation shares needs the question for what is shown and the decision for the act. |
| SRF-NAMESWHY-1 | Since SRL-CLAIMOWNERS-1 a manager whose rights cannot be read at that moment is answered like any reader, and the section **Names** is read-only without a word. It says that the owners are not shown and offers to load again. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-RPMNOLIST-1 | A remote member whose `repomd.xml` names no XML `primary` adds nothing to a virtual repository and raises no error (`merge` and `follow` of `internal/formatdata/rpm/virtual_build.go`); the remote's own parse refuses such a root. It becomes `member_invalid`. None of 75 real roots is like that. One `Q-RPM`. |
| SRF-LAYERWORDS-1 | The places: `docs/projektplan/security-review/module-14-scanners-processes-format-host.md` and `docs/spec/formats/oci.md`. What Quader does and what it holds back stay on the pages. |
| SRF-TESTCOST-1 | Three sections of [test-cost.md](../../developer/test-cost.md) are numbered 159. Other pages link sections by number, so the links are followed when the numbers change. Documentation only. |
| SRF-TESTCLOCK-1 | `TestR_CONDA_009_R_CONDA_010_AFileOnceAndTheOldShards` set the clock of its rows to a fixed day while the handler read the real one, and failed once the seven days between them had passed; it is mended since 2026-12-24. Its builder ran the unit tests of `./internal/...` and `./cmd/...` with the clock 30 and 400 days ahead. One other test will fail by the calendar: `internal/formats/rpm/keys/keys_test.go`, on purpose and from about 2027-02-08, 90 days before a distribution's signing key among the fixtures expires; it needs the newer key, not a clock. Left for this package: the integration tests, the end-to-end tests and `./test/...`. **Rule for such a run:** it uses a private `GOCACHE` and keeps the shifted clock out of child processes; a `go` started under a clock days ahead deletes the whole shared build cache as unused. |
| SRF-LIMITPLACE-1 | Read, not run: `limitPlace` (`internal/api/v1/limits_api.go`) passes "not found" on for a repository's name. The review read the limits' operations and reported nothing there, so the builder first checks which caller reaches the lookup before the decision; the row falls if none does. The same in `placeParam` of the usage page was SR-092, which SRL-LIMITVIEW-1 closed (Q-LIM-664). |
| SRF-FIRSTREFUSAL-1 | Decided by the deciding agent on 2026-12-25. A first download waits up to one second before its first byte, so a refusal within it is a clean `502` with its reason. By the files measured, 87 to 97 % of them then answer so, 52 % do today. A large file refused at its end is still cut. He is told: a large first download starts up to one second later. Since SRF-RANGEWAIT-1 (landed with chain 38) a request for a part and a further client read the file as it arrives too: a refusal cuts every answer that has begun and gives the others its reason (R-REPO-026). The builder starts from that. |
| SRF-NPMVIRTUAL-1 | The builder's own run got a `404` through a virtual repository because its account read none of the members, which is the rule (R-AUTHZ-009). With an account that reads them the install was not run. One small case of the integration area `npm`. |
| SRF-AUDITTRIGGER-1 | `failAudit` of `test/integration/repository/stackenv_test.go` drops its trigger while a replica still writes an audit event; the database ended one of the two as a deadlock (40P01), and `TestR_EP_020_DeletingARepositoryRecordsItsExposureRules` failed. The area run again alone was green. Read as a race of the fixture under load. The helper tries again on 40P01, or takes its lock in one order. |
| SRF-SUGGESTTEXT-1 | `api/openapi.yaml` says of `getSearchSuggestions` that the entries come in a fixed number of statements. Since SRL-SUGGEST-1 a caller who reads a remote without deciding its requests costs two more, and one for each such remote with a pending name (Q-API-632). It is reworded with the next change of that block. |
| SRF-SCHEMEWORDS-1 | Every `unsupported` signature of the reasons `limits_exceeded` and `version_unsupported` reads "Scheme not supported.", and a receipt says so whatever the reason; the words of `signatureReason` for them exist and are shown nowhere. SRF-GEMSHA1-1 gives `weak_algorithm` its words; this row does the same for the others. A UI change: rendered and looked at before it lands. |
| SRF-BOUNDWHO-1 | About sixty keys of a bound do not say who raises them; for each the place its limit comes from is looked up. The generic sentence writes a size as a count of bytes ("16,777,216"), where the screens write sizes elsewhere. Words only; a UI change: rendered and looked at before it lands. |
| SRF-RATIOSLACK-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-RATIOPASSED-1. One rule for everything a tar reader inflates, whether it reads, streams or passes over it: at most 100 times what it consumed, and 64 MiB. He is told: one sentence for every format; the real packages known past it are npm's four (H-5085). Its frame is read again on the landed SRF-RATIO-2. |
| SRF-RATIOPASSED-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-RATIOSLACK-1. |
| SRF-IMAGEWITHHELD-1 | Decided by the deciding agent on 2026-12-25. What only withheld tags of an image reach is withheld too, in the one reader that the files, the malware finds, the packages and the vulnerability report share (Q-CUR-283, Q-VULN-374). H-1724 stays for a digest known from elsewhere. He is told: the layers of a waiting tag are hidden as the tag is. |
| SRF-MOVETEXT-1 | `api/openapi.yaml` still says of `moveContent` "Until the trash can exists the sources are …". It is reworded with the next change of that block. |
| SRF-AGENTHEAD-1 | The card of the code `agent_model_failed` has the headline of a gateway that did not answer; the code gets a headline of its own. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-AGENTPANEL-1 | In the panel the time runs out of the error's card, and a horizontal scrollbar appears. Older than SRL-AGENT-1. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-AGENTTEST-1 | The reason the test shows is "The request failed." alone, where R-UI-288 asks for what the stage learned. With it, one form for a count: SRF-AGENTEVENT-1 writes "1584" and "at least 3,950". A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-AGENTTOKENS-1 | Read, not run: when the write to the browser fails in the middle of the stream, the tokens of that call are not charged. Its builder shows it by a test first. |
| SRF-CLEANFULL-1 | The notice of the code `cleanup_queue_full` reads "Too many requests. Try again in 60 seconds."; the code gets a headline of its own. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-CLEANLOCK-1 | Read, not run: `finish` locks the run's row before the gate, and a trigger of the same rule takes the two the other way round, so the database could end one of them as a deadlock. Older than SRL-CLEANQUEUE-1. `finish` takes the gate first, as `lost` does since that package. |
| SRF-CLEANHEAD-1 | In the narrow view (390) one heading stands alone above the cards: "Deletion on" on a rule's page, "Scheduled" with its info mark in the list of a repository's tab **Cleanup**. Both are older than the packages whose renders show them. A UI change: rendered and looked at before it lands. |
| SRF-STUBRACE-1 | `TestR_MAL_046_ATarAboveMaxFileSizeIsCalledWithItsRanges` reads a field of the stub without its lock: a data race of the test, seen once in 30 runs with the race detector. The same line is on `main`; nothing in the product is wrong. |
| SRF-CONTRACTRULE-1 | `docs/developer/formats.md` and R-ARCH-025 ask for an ADR for every change of the contract's surface, an addition included. The last additions were written as a decision block of the specification; the rule's wording follows, or the additions get their ADR. |
| SRF-BASCHECKFORM-1 | Decided by the deciding agent on 2026-12-25. H-5046 closes. The configuration tells the Bastion that passwords are refused; the version of the interface between the two goes up by one. One after another with SRF-BLOCKREASON-1. |
| SRF-AGENTHELD-1 | Decided by the deciding agent on 2026-12-25. A turn of the assistant keeps at most 1 MiB of tool results, and an answer that is decoded whole is held to a number of values. H-5047 stays as it is. |
| SRF-AGENTHISTORY-1 | Decided by the deciding agent on 2026-12-25. The answer handed to the browser holds only the tool calls that ran, by the constant the history is checked with. |
| SRF-AGENTNULL-1 | Read, not run: a part of the stream with `"error": null` is taken for an error, and the turn fails. Its builder shows it by a test first. |
| SRF-LONGNAME-1 | Read, not run. (1) The list of a package's dependents leaves out a dependency whose name is above 256. (2) The parameter `namespace` of two routes is bound at 256 and `name` of the upstream package route at 512, so the page of a longer Maven name is out of reach. Since SRF-CLAIMLEN-1 such names are stored. (3) Not checked by its builder: the search, the finds and the usage with a long name. |
| SRF-MAVENPREFIX-1 | The sentence reads "The path is outside the Maven 2 layout: outside the Maven 2 layout: …". SRF-CLAIMLEN-1 gives the bound of a name a sentence of its own and leaves the others. |
| SRF-THROTTLEREPEAT-1 | Decided by the deciding agent on 2026-12-25. The rule a Bastion has holds at the main installation too: a credential refused by its form counts nothing, and a rejected token is remembered by the replica for one window. A sentence of Q-AUTH-20 is revised. |
| SRF-KEYTEXT-1 | About 90 tables have a text column in a key without a check of its length, and several checks count characters where an index counts bytes. SRF-LONGPATH-1 holds the columns with a path by a guard; the other texts are read format by format, each against the rule of its name. |
| SRF-FIELDBOUND-1 | (1) The pick lists of CI (the server's bound is 100) and the search in a version's documentation (512) have no bound in the field. (2) An address made by hand with a text above the bound shows the server's English sentence in the German UI. A UI change: rendered and looked at before it lands. |
| SRF-SIGNERNAME-1 | A domain component of the certificate's name stands as its number sequence. Older than SRF-GEMSHA1-1. A UI change: rendered and looked at before it lands. |
| SRF-STOREGRACE-1 | The object store's container never ends within Docker's 10 s and is killed at every stop. A shorter `stop_grace_period` would save about 10 s a job; the test that rotates the S3 certificate is checked first. |
| SRF-LONGTITLE-1 | On a package's and a version's page the breadcrumb cuts a very long name at the right edge without an ellipsis (`web/src/app/app.html`), and the title of a name of 1,024 bytes is 600 to 675 px high at a width of 1,440 and 1,230 px at 390. The whole name stays readable and can be copied. A UI change: rendered and looked at before it lands. |
| SRF-CHECKSUMNAME-1 | A Maven file name of 255 bytes is stored, and its `.sha1` or `.md5` is refused with `400`, because the ending is counted into the 255 bytes. The bound is measured without the checksum's ending. |
| SRF-CONANWAIT-1 | Decided by the deciding agent on 2026-12-25. Conan declares the cap of 30 seconds on a told wait that NuGet and Ansible have. |
| SRF-ADDRSTORED-1 | Decided by the deciding agent on 2026-12-25. H-5042. Whether the upstream was a preset is stored with the item at the fetch; any other address is told only to who manages the remote or reads its configuration. A migration, nothing is filled in afterwards. He is told: files stored before show a public upstream's address to plain readers only after a new fetch. |
| SRF-ADDRSHARED-1 | `panelReaders` and `catalogueUpstream` hold a copy of the rule each. They call the function a file's description and the failed downloads share since SRL-UPSTREAMADDR-1 (`internal/api/v1/upstream_address.go`). No answer changes. |
| SRF-ORIGINLINE-1 | At a width of 390 px the separator before the time hangs at the end of the line. Older than SRL-UPSTREAMADDR-1. A UI change: rendered and looked at before it lands. |
| SRF-JOURNALBYTES-1 | Read, not run: an entry of the removal journal is bounded by raw bytes, while JSON writes `&`, `<` and `>` as six bytes each. A very large version with many of them could pass the 1 MiB of an audit row. Its builder shows it by a test first. |
| SRF-LISTEDPATH-1 | Read, not run: where the rows of an upstream's file list are written, the directory and the name have a bound each and none together, so the two can make a path above the bound of a path. Its builder shows it by a test first. |
| SRF-ANSNAMELEN-1 | Read, not run: the lookup by owner and name does not check the length. Its builder shows by a test first what a request with a very long one answers. |
| SRF-KEYBLANK-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-VALUEBIDI-1. A property's key refuses the characters that are drawn as nothing (H-5044, a part). A screen. |
| SRF-SETSTEXT-1 | The description of `setRepositoryPropertySets` names `405` for a virtual repository; the code answers `422 not_applicable`, as R-STOR-021 says. The text follows the code. |
| SRF-VALUEBIDI-1 | Decided by the deciding agent on 2026-12-25. One package with SRF-KEYBLANK-1. A value refuses nothing, because dates and negative numbers of right-to-left languages hold such controls; the screens draw the twelve of them as named marks. |
| SRF-KEYLENGTH-1 | The web counts UTF-16 units, the server characters, so a key of characters outside the first Unicode plane is refused in the editor before the server's bound of 255. |
| SRF-NAMESPACELIST-1 | The page lists every automatic claim under its prefix and reads them again every minute; since SRL-AUTOCLAIM-1 that can be 10,000 to a repository. It asks for the number first, as the section Names does. A UI change: rendered and looked at before it lands. |
| SRF-APPLIESCUT-1 | At a width of 390 px the select cuts its text. Older than SRL-AUTOCLAIM-1. A UI change: rendered and looked at before it lands. |
| SRF-BLOCKREASON-1 | Decided by the deciding agent on 2026-12-25. Who blocked a signer and the written reason are told as a release's reason is (Q-MAL-179); everybody else reads that the signer is blocked and since when. A screen. |
| SRF-ANCHORTEXT-1 | The web's sentence for `template_unanchored` (`web/src/app/core/http/problem-messages-ci.ts`, both languages) lacks "within the same part of project/key", the rule the save holds since SRL-CITEMPLATE-1 (Q-CI-200). A UI change: rendered and looked at before it lands. |
| SRF-GITLABIF-1 | The YAML around the `if` expression is quoted since SRL-CITEMPLATE-1 (Q-CI-201). Inside it the branch is written with a backslash before the quote (`internal/ci/mappings_snippet.go`), and whether GitLab's expression language reads that was not tried. Its builder looks that up or tries it first; if GitLab reads no such text, the snippet uses the other form its rules have, or says that the branch cannot be written. |
| SRF-CODECOMMENT-1 | The code window colours a comment that follows a quoted value as a part of the value. Older than SRL-CITEMPLATE-1, which put quotes around more values. A UI change: rendered and looked at before it lands. |
| SRF-RSAKEYGAP-1 | Documentation. The exception stands in Q-AUTH-750 and in a sentence of `docs/security/login-and-sessions.md`, so the index of the gaps does not show it, as it shows H-5029 for the listeners. |
| SRF-ATTESTTEXT-1 | Documentation. R-NPM-025 of `docs/spec/formats/npm.md` says that `dist.attestations.url` passes through unchanged; since the signatures' work it is written onto the serving repository (R-SIG-028). |
| SRF-FILESTEXT-1 | Documentation. `docs/security/file-transfer.md` says that every format but generic refuses a deploy through `/files/`. A format that implements `RawDeploy` takes one at the path its own publish would store the file at, PyPI, Helm, RubyGems and pub among them. The page names which do and what they check. |
| SRF-FORMBOUND-1 | Read, not run: where the bound falls inside the header of a part, the form loop of pub and of RubyGems probably answers `400` for a form that cannot be read, and not `413` for one that is too long. Its builder shows it by a test first. Helm's and Ansible's loops (`readError`, `readPublish`) are the pattern. |
| SRF-READCHARGE-1 | The names, extra fields and comments of a zip and the names of a tar are bounded each (16 MiB), and no memory guard is charged for them, in the shared readers and so in every format, as Q-CONDA-86 notes for conda. By its reporter's measurement one read at PyPI's bound holds 48 MiB for a tar and 131 MiB for a zip whose comments fill their bound; at Go's bound up to 148 MiB (Q-GO-350). Its builder charges the meter of `internal/workmem` where the readers keep something. |
| SRF-NOFACTS-1 | A version a remote fetched and could not read shows no summary, no required Python version and no README, and nothing says that the facts are missing or why. One line on the version's page says both. For a chart of a Helm remote the API has the reason since SRL-HELMFILL-1 (`chartFiles.unreadable`), and for a file of another remote its mark `<prefix>unread` holds it (Q-STOR-2210), an npm tarball's included; the page reads neither (found again by SRL-HELMFILL-1's builder). SRF-UNREADPAGE-1 asks for the same line, so the two are built as one package. A UI change: rendered and looked at before it lands. |
| SRF-RULEDESC-1 | Since SRL-CLEANVIEW-1 (Q-STOR-1221) a repository's list still shows the description of an instance-wide rule to everyone who manages the repository. A help text at the field says so to the administrator who writes it. A UI change: rendered and looked at before it lands. |
| SRF-MAVENENTRIES-1 | One of 1,342 real JARs holds 10,605 entries. The JAR's reader stops at 10,000: the file is stored and served, without its Java version and without its plugin prefix. R-MVN-010 of [maven.md](../../spec/formats/maven.md) holds this limit since GAP-86 (it was H-3427) and does not say it of a remote; that is added. Maven gets a bound of its own from a measurement, as Python (Q-PYPI-380) and Go (Q-GO-350) have; SRF-ENTRIESMEASURE-1 measures it, since the owner allowed it on 2026-12-26. |
| SRF-RSAMAX-1 | Two readers of a key have a minimum and no maximum: the public key of a Hex remote's upstream (`hexMinRSABits` in `internal/repository/validate_hex.go`) and the security key of the local administrator (`minSecurityKeyRSABits` in `internal/config/login.go`). Only an administrator enters either, so a mistake costs CPU and an outsider reaches neither. The same 8,192 bits as Q-CI-770; a unit test for each. A third reader stops at 16,384 bits: the public key of an Alpine remote's upstream (`maxRSABits` in `internal/formats/apk/adb/keys.go`). Q-CI-770 says the readers of apk indexes stop at 8,192, so the same change brings that key to 8,192 too, or names it as the exception. |
| SRF-HEXDOCS-1 | Text only: Q-HEX-41 of [hex.md](../../spec/formats/hex.md), the comments in `internal/formats/hex/erlterm` (`erlterm.go` and `parse.go`) and one of `erlterm_test.go`. They explain the refusal by how other software reads such a file. They say what Quader does instead: a file with a key written twice is refused. The fourth is the section of SRL-HELMFILL-1 in [low-registry.md](security-fixes/low-registry.md): it takes the ground Q-HELM-901 gives. No code changes. |
| SRF-MANUALSPLIT-1 | Docs only. `docs/manual/administer/permissions.md` and `docs/manual/administer/sign-in-and-identity.md` both stand at the 1,200 words a task page may hold (`internal/manual/rules.go`), so every package that adds a sentence cuts another one. One of the two, or both, is split by what a reader comes for, with the links to its headings followed. No rule is loosened. |
| SRF-REPOCOUNT-1 | Decided by the deciding agent on 2026-12-25. A project holds at most 1,000 active repositories. One more, or a move into a full project, answers `409 repository_limit_reached`. Two integration cases. He was told the number and released it on 2026-12-25. |
| SRF-NUGETCOPYCHECK-1 | A copy into a local repository checks the package's own ID and the frameworks of its dependency groups (`OnItemsCopied` of `internal/formats/nuget/copy.go`). The IDs and the version ranges of its dependencies, which `readLocal` checks at a push, are taken as the remote stored them. The copier asks the same functions. A unit case beside the one for the framework. SRL-COPYMARK-1, which changed the copy hook of the format host, has landed. |
| SRF-NPMREPOURL-1 | `RepositoryURL` of `internal/formats/npm/manifest/repository.go` decodes the member `repository` with Go's reader, which takes `url` in any letter case and the last of two. A version's provenance is held to that address. The object is read with `untrusted.JSONObject`, by exact names and each once, as Q-NPM-850 reads the rest of the document. Rows in the function's own table. |
| SRF-SHOTKEYAGE-1 | Test only. The gate renders on the landing worktree's instance as it stands ([hack/lander/gate.sh](../../../hack/lander/gate.sh)). That instance held a Terraform repository of an earlier pass with the RSA key it got then, which SRL-TFKEY-1 keeps by design, so the shot `terraform-key-rotation` was called stale; on an instance made anew it matched. Either the render seed gives the repository a fresh key before the shot, or the gate purges the instance when a pick changes what a seed creates. The builder decides which, by what each costs a gate. Chain 32's gate met the same a second time (reported as SRF-GATESEEDSTALE-1): the instance held a crate an older seed had published, whose bytes chain 31 had changed, so the seed's publish was refused, rightly, and both render passes ended before their first render. The instance was purged and the passes ran green. So the purge covers every file of the seed that changed since the instance was seeded, or the seed's refusal says that the instance is to be purged. |
| SRF-WEBKITSTYLE-1 | UI. WebKit reports inline style attributes of the interface as refused, on the pages of the users, the security and the usage among others, as often with the policy before SRL-CSP-1. The builder looks whether a style is missing on the screen there and moves these styles into classes. The policy is not loosened. The screens are rendered in WebKit before and after. |
| SRF-DRAFTMARKED-1 | UI. Saving the switch of the signatures, the visibility of the installation or the mode of the download limits asks for a recent sign-in since before SRL-RECENTTRUST-1, and their forms come back empty of what was typed. They keep a draft with `sectionDraft` (`web/src/app/shared/section-draft.ts`), as the forms of that chain do, never a secret (R-UI-042, R-UI-043). A case in each form's spec; the forms rendered as they come back. |
| SRF-HELMINDEXDROP-1 | The index `helm_versions_files_unread` (migration 00286) served the job `helm-describe`, which is gone since SRL-HELMFILL-1 (Q-HELM-901). It is dropped by the next migration that lands, or by one of its own, with the sentence of `docs/developer/database.md`. The builder searches the statements first. |
| SRF-TLSALERT-1 | Three places ask an error for `tls.AlertError`: the connection test (`internal/outbound/conntest.go`), the step of a failed download (`internal/proxy/failure.go`) and the errors of Valkey (`internal/cluster/kv/valkey_errors.go`). By the source of Go's TLS library, read and not tried, only its QUIC connections return that type, so over TCP the reason "certificate" never appears. First a unit test with a listener that refuses the certificate shows it for each place; then one function reads the alert of a TCP connection, as `proxyConn` of `internal/outbound/route.go` does, and the three places use it. |
| SRF-PROXYALERT-1 | R-UI-299 asks whose a failure was. `internal/proxy/classify.go` calls a TLS alert of an https outbound proxy the upstream's. Since Q-REPO-2270 the error names the proxy it came from, so the classification can ask for it. A row in the function's own table, with a proxy that insists on a client certificate. It shares the reading of an alert with SRF-TLSALERT-1, so the two go to one builder. |
| SRF-RPMDESCRIBE-1 | Decided by the deciding agent on 2026-12-25. The version page reads the entry as a stream. A list of more than 200 entries shows the package's own names first, then ten of each kind with their counts. A screen; he is told how long lists are shown. |
| SRF-VERDICTKEEP-1 | Decided by the deciding agent on 2026-12-25. The pages only. SRF-NUGETCOUNT-1, which was to go with it, has landed. |
| SRF-INDEXSUM-TRACE-1 | A reading, no code. Helm was read and needs nothing for its virtual repositories; Debian, Alpine and Conda have packages of their own. CRAN, RubyGems, Hex and the formats with a document for each package are not traced. |
| SRF-DEBBUILDMEM-1 | Decided by the deciding agent on 2026-12-25. H-5083. The build reads one suite's keys, writes one index at a time as a stream, fetches the packages' texts in batches and keeps the compressed files in the spool; the virtual repository's build moves with it. He is told: the replica that builds needs spool space for one suite's compressed indexes. |
| SRF-VIRTSHARED-1 | Decided by the deciding agent on 2026-12-25. H-5068. A folder of a virtual RPM repository gets a size, as every folder has one: a package two members hold counts once, a reason of its own names the bound and the members, and a refused folder is merged again only when a member changes. A migration and one text on a screen. He is told: such a folder holds about 640,000 packages. |
| SRF-RPMPRECOMMIT-1 | A trigger takes the row of the package's folder in the body of an upload's transaction, so uploads that run side by side wait until the ones before have ended. Q-ARCH-1118 moved Debian's row to the pre-commit step, and RPM's was left. The same step is applied to it; the sums of Q-RPM-4250 are kept with that row and stay exact. The test of fifty uploads at once in `rpmlocal` is measured before and after. |
| SRF-KEYFIELDMONO-1 | UI. The field wraps the lines of 64 characters of an armored key, so a pasted key is hard to compare. The field gets a font and a width with which a line stands on one line where the screen has room. Rendered and looked at, wide and narrow, before it lands. |
| SRF-ROWERRORSTAYS-1 | UI. The server's refusal is kept under the row's place in the list. **Remove** (`removeHost` and `removeHeader` of `web/src/app/features/repositories/upstream-settings.ts`) does not clear it, so it can stand at the row that moves up. Removing a row removes its refusal, and those of later rows move with them. A case in `upstream-settings.spec.ts`; rendered and looked at before it lands. |
| SRF-HEADERNAMETEXT-1 | UI, one text. A refused name of a custom header reads "Check how this value is written.", the general sentence of the reason `syntax`. It says what the name may hold. Rendered and looked at in both languages before it lands. |
| SRF-RPMBUILDSTREAM-1 | Decided by the deciding agent on 2026-12-25. The packages of a folder are read in pages within one snapshot and written as a stream into the spool; a second commit does the same for the merged lists of a virtual repository (a half of H-4137). He is told: the replica that builds needs spool space for one folder's lists. |
| SRF-ROLERULES-1 | Decided by the deciding agent on 2026-12-25. Where every rule names a role exactly, a lookup is sent only for the name of an allowed role. He is told: rules by owner and name (H-856) stay open and are his to ask for. |
| SRF-APKDIRCOUNT-1 | `ApkDirStates` (`apk_index.sql`) counts by a subquery what the row holds since SRF-APKROOTSUM-1. |
| SRF-APKSTOREDOF-1 | `storedOf` (`internal/formats/apk/virtual.go`) reads every column for three values. |
| SRF-APKRESTORERACE-1 | Such a restore ends whole with the `409` and can be repeated. Its builder recommends leaving it; it is read again before anything is built. |
| SRF-CONDANAMESBOUND-1 | The filter of a caller who may read some packages only holds every name of a subdirectory. SRF-CONDACHOICE-1, landed with chain 60, bounds the virtual repository's half (Q-CONDA-28090); the same bound is asked here. |
| SRF-CONDADEPTH-1 | Found again by the builder of SRF-CONDAPLACE-1: the upload takes such a document, and the shard of the package's name can then not be read. The upload's bound of depth becomes that of the document the package goes into. |
| SRF-ROWSINTX-1 | Helm, CRAN, Composer and NuGet read their rows in one transaction. Read first whether they write to the client meanwhile, and mend the one that does. |
| SRF-FULLWORDS-1 | UI. For `apk_directory_full` and `conda_name_full` the dialogs show the server's English sentence or the general one. They get sentences of their own, as `deb_index_full` has since SRF-DEBROOTSUM-1. Rendered and looked at in both languages. |
| SRF-PATHWORDS-1 | UI and API. The sentence for `invalid_path` lists every rule, and which one it was stands only in the server's sentence under the details. The problem document gets a field for the rule. |
| SRF-COPYREFUSALWORDS-1 | API and UI. The result of a copy carries a code and a text only, so its dialog can name neither the rule of a reader nor the suite, component and architecture that are full. The result gets the fields. With it: a copy that refuses an npm version its remote stored without reading it gives the general sentence only (found by SRF-NPMOLD-1's builder). And the sentence of `go_not_verified` follows its cause: it says to download the version through the remote first, which does not help where the remote has no checksum database; only the server's text in the details names that setting (found by SRF-GOFILESGATE-1's builder). |
| SRF-CUTREPEAT-1 | `internal/formats/rpm/exposed.go`. Traced first: whether a failure is kept. |
| SRF-RPMVIRTREMOTE-1 | `expose.go` allows a longer location than `repodata.MaxLocationBytes`, which a remote reads with. A test first. |
| SRF-DEBFAILNAME-1 | `internal/formatdata/deb/virtual_build.go`: a failing local member is tried again as a failed build and never named. |
| SRF-DEBFINDCONTROL-1 | `DebFindVersions` (`deb_local.sql`) matches an expression over the control text. Measured first. |
| SRF-DEBTRASHCOORD-1 | A reindex that drops an empty suite also drops the places of a file in the trash can. |
| SRF-DEBREMOVELOCK-1 | `OnItemsRemoved` reads the rows before it takes the lock. |
| SRF-DEBREMOTEFIELDS-1 | Such a file is stored and served by the remote, and cannot be copied since the upload's bound. |
| SRF-DEBTESTWRONGKEY-1 | Such a key shows only at the first fetch today. |
| SRF-DEBUNREADVER-1 | The rule of SRF-GEMUNREAD-1 (Q-GEMS-2010), for a `.deb`: the version its path names. Reported again by that package's builder; today Q-DEB-149 leaves such a file without a version. |
| SRF-PUBUNREAD-1 | The rule of SRF-GEMUNREAD-1 (Q-GEMS-2010), for a pub archive. Reported again by that package's builder. |
| SRF-PYPIDEADLINE-1 | A read that ends at its deadline is marked as if the reader had refused the file. Reported again by SRF-GEMUNREAD-1's builder. |
| SRF-GENERIC502ROW-1 | The `502` its handler writes itself leaves no row there (R-UI-299). |
| SRF-CATALOGUECANON-1 | In three places a version in the format's one form is looked up among texts stored as written. The places: the verdicts (`internal/api/v1/upstream_catalogue_api.go`), the count of stored versions in the preview of a download and the malware state in the queue (`remote_downloads_api.go`). Since SRF-PUBCANON-1 it also holds for a pub upstream that lists a version in another form than the canonical one (H-5018); pub.dev lists none. The fold is made for every format, as `versionRows` does it (reported as SRF-STOREDVERSIONFOLD-1). |
| SRF-TESTOFFERKEY-1 | UI. The stage Signature names the expired key and leads to the field; where Quader ships a current key for that upstream, one click takes it. Rendered and looked at. |
| SRF-CONNTESTTEXT-1 | `api/openapi.yaml`. Since SRF-TESTEXPIRED-1 a Debian remote has that stage; read first what is still missing. |
| SRF-CONANRATIOWORDS-1 | One text. The ratio is the whole archive's since SRF-RATIO-2. |
| SRF-TFDOCSFILL-1 | The fill also fetches the provider's documentation pages, 337 requests until its builder stopped it. Read first whether that is meant and what bounds it. |
| SRF-CACHEBUDGETS-1 | Three registered caches of 32 MiB are in the guard's count and in neither of the two (Q-HA-508). SRF-FORMATCACHE-1 added its own budget to both and left these three. |
| SRF-AGENTREPLYSIZE-1 | An answer with many tool results and an action of the interface may pass what the browser may send back. Traced first. |
| SRF-COUNTTARGZ-1 | Code without a caller. |
| SRF-GOSUMPROOFS-1 | A feature, not a defect: whether it is built is decided by the [decision pipeline](../decision-pipeline.md). |
| SRF-HEXSENTENCE-1 | `internal/formats/hex/fill.go` joins the bound's sentence and the next one, and a full stop can be missing between them. |
| SRF-ROLEDASH-1 | The role's display name, `internal/formats/ansible`. |
| SRF-LOGINSTAMP-1 | `CLILoginEnd` of `login.sql` sets `now()` and takes `created_at` as the two beside it do (Q-AUTH-701; no effect on security was seen). |
| SRF-TFRELEASECHECK-1 | `release_check` of the system settings is not in the provider. |
| SRF-FILLCHECKLIST-1 | Docs, `docs/developer/formats.md`: at its fill, every member that can name another host. |
| SRF-HFMANUAL-1 | Docs, `docs/manual/formats/hugging-face.md`. The page stands at its word limit; GAP-18a's clause on a renamed model took the last words. |
| SRF-WIKICOMMENT-1 | `test/integration/ansiblevirtual/wiki_test.go`. |
| SRF-OCISLEEPS-1 | Test, `test/integration/ociremote`: the fixed sleeps that are left. |
| SRF-PLANWIDER-1 | Reading only: `Resolver.Plan` (`internal/virtual/engine.go`) also answers for a remote that is addressed directly. |
| SRF-RENOVATEPRS-1 | CI. Each is looked at and tested first. |
| SRF-BUILDKITPIN-1 | CI. The job pulls BuildKit by a tag that moves; only Buildx is pinned. |
| SRF-IMAGEGOPROCS-1 | CI. They take one for each core of the machine they run on. |
| SRF-WEBAUDIT-1 | CI. Which of them reach the shipped application, and which only build it; what is stale is updated. |
| SRF-NPMALLOWSCRIPTS-1 | CI. Four packages with an install script are not named in `allowScripts`. |
| SRF-DOCSIMAGESCAN-1 | CI. The gate's scan reads the product's and the Bastion's image. The three others have only the report, which has no verdict. |
| SRF-CHARTFETCHDEPTH-1 | CI. Its first checkout fetches the whole history, and no step reads it. |
| SRF-SCOUTTOKEN-1 | CI. It holds the token that can push, as every job of that workflow does. A read-only token exists. Since chain 33 the job signs in to the registry before the scans. One release run was green with it (v0.403.0), so this row is free to start. |
| SRF-BUILDRERUNTAGS-1 | CI. A second run of the whole build pushes again under the same tags, with another digest. Read first what the charts already published name. |
| SRF-HELMSETUPTIMEOUT-1 | CI. The step has no timeout. |
| SRF-NIGHTTRACE-1 | CI. The sign-in is one to the run's own throwaway cluster. It is kept out of the trace. Seen again in the trace of chain 33's red journey (reported as SRF-TRACETOKEN-1): the kept trace also holds the token of that cluster's administrator. The cluster ends with its job. [e2e.md](../../developer/e2e.md) keeps tokens out of the artifacts on purpose, so the trace is brought under the same rule. |
| SRF-ARTIFACTFILES-1 | CI. By their names, a rendered pooler configuration and a dry run's file may hold secrets of the throwaway cluster. They were not opened; the names decide. |
| SRF-GOPUBLISHLINE-1 | The answer names every folder of the zip that is no part of the module, several kilobytes for a real one. A count and the first names say the same. |
| SRF-COPYSHADOWSAY-1 | The event `repository.remote_package_shadowed` is written, and the person who copies is told nothing; nor is somebody with the right to manage whose upload makes the name the repository's own. One change for the copy dialog and the upload dialogs. A UI change: rendered and looked at. |
| SRF-RESTORECLAIM-1 | Read while SRF-COPYFIRSTPUBLISH-1 was decided: a restore never asks for the automatic claim. Whether it should is a question to R-STOR-023; the builder answers it there, with a test. |
| SRF-VIRTDELETEWORDS-1 | The confirmation says "this repository's claims"; a virtual repository has none, the claims are its members'. A UI change: rendered and looked at. |
| SRF-TOKENTYPESEMPTY-1 | `auth.tokenTypes` of an endpoint: the chart's schema accepts `[]`, with which Quader refuses to start. `minItems: 1` in `values.schema.json`. |
| SRF-CLAIMWRITETIME-1 | SRF-CLAIMAUDIT-1 left the time of such a save open. It is measured on a quiet host first; then its rows are written with one statement for each kind, as the automatic claims are removed since chain 57 (R-REPO-023). Its builder gets the deciding agent's notes on it with the brief. |
| SRF-CLAIMREPLAYKIND-1 | The replay finds the automatic claim of the same name in place and leaves it, so the claim stays automatic and its reservation is not applied again. A test shows the state first. It is another defect than the replay's time, which SRF-CLAIMREPLAY-1 changed with chain 57. |
| SRF-LOGEVENTLINE-1 | `internal/audit/logcopy.go` writes the whole details of an event into one line of the log. |
| SRF-QUERYBODYCHARGE-1 | `queryBody` of `internal/proxy/query.go` reads the answer without a charge to the memory guard. |
| SRF-JOBLIBFOREST-1 | Such a harmless file still ends as unreadable. A real file that Quader does not take, so it goes before the rows about words and tests. |
| SRF-NODEPINONE-1 | CI. `NODE_BUILD_IMAGE` and `E2E_CLIENTS_NODE_IMAGE` of `versions.env` name one image under two pins. |
| SRF-COPYDEPLOY-1 | Such a copy still asks for the right to manage the repository. The reason for it ended with SRF-COPYFIRSTPUBLISH-1. A copy out of another remote than the one beside the target stays checked. |
| SRF-COPYCONFIRM-1 | The check of such a change (`internal/repository/shadowing.go`) takes the names a local member holds. Its queries were not read: the builder reads them and shows the state by a test first. |
| SRF-NUPKGSIZE-1 | NuGet has a zip reader of its own (`internal/formats/nuget/nupkg`), with its own check of the local header. It gets the rule of Q-ARCH-7331 and, since SRF-ZIPDESCRIPTOR-1, the three of [Q-ARCH-20740](../../spec/architecture.md#q-arch-20740--the-shared-zip-reader-refuses-a-member-whose-headers-or-data-descriptor-disagree) too, not only the sizes. |
| SRF-HFREFBIDI-1 | UI. An upstream's branch and tag names stand as the names of a commit. The rule of the Files tab moves to a shared place and is used there too. Rendered and looked at. |
| SRF-HFPATHSINFO-1 | The route `paths-info`. The folders of the listing are collected once for each request and charged to the replica's memory. |
| SRF-TRASHFILESLINE-1 | UI. On a wide screen the file names follow the refusal's sentence on the same line; the narrow layout has it right. Rendered and looked at. |
| SRF-APKDRAIN-1 | Since SRF-APKTAR-1 only zeros may follow the end of an index's archive (Q-APK-4662). A reading of real packages comes first: a stricter rule must refuse none. |
| SRF-APKMERGETOLD-1 | Read, not run. That the merge charges what it writes landed with GAP-55 (chain 57). Whether the upload asks for the sum over the members, which would end the gap, is settled first. |
| SRF-OLDARTIFACTCONFIG-1 | Such an artifact has an empty configuration under a type Quader does not know. It is treated as an image, and its scan ends as failed. By reading only; a run with a real one comes first. SRF-EXEMPTCONFIG-1's builder reported the same as SRF-UNKNOWNEMPTYCONFIG-1. |
| SRF-COMPOSEMEM-1 | `deploy/compose` sets a limit, and nothing checks it as the chart's check does for a worker. The limit is counted anew with the figures of SRF-MODELHEAVYCOUNT-1, and the page says what it holds. |
| SRF-ROLLOUTSCANNER-1 | While a malware scanner is replaced, one more of them can hand work to a worker. It is counted, or the page says why it is not. SRF-MODELHEAVYCOUNT-1's builder left it as it was. |
| SRF-CIRCUITREASON-1 | The answer says that the upstream is assumed to be offline after repeated failures. R-UI-299 asks whose failure it was and which. The builder reported the same as SRF-RATELIMITEDWORDS-1: it is so after a single refusal for the rate, while the circuit is open. |
| SRF-V2FEEDPAGES-1 | A question about one version reads every page of the feed of the whole ID, as SRF-UPSTREAMPACE-1's builder reported again. It makes a first install slower than the protocol asks for. |
| SRF-AUDITCOLUMNS-1 | They are cut to their length today. A test shows the state first. |
| SRF-SCRUBTOKEN-1 | The rule is wider than the form Quader's tokens have, so other text can be hidden in a log. |
| SRF-JOURNALREADERS-1 | Docs. The entries in the bucket are signed and not encrypted (Q-HA-588). |
| SRF-FEEDSCRUB-1 | The Bastion's feed is made from details that passed the scrubber. Every mapper is read first. |
| SRF-ISSUERUSERINFO-1 | What stands before the host of such an address is stored in its table, and the journal holds it as it was typed (H-5096). The address needs none, so the field refuses it and says why. |
| SRF-SCRUBMEMBERNAMES-1 | The walk over a JSON document hands on the names of its members as they are, and the event of a suspended CI mapping holds label names that are free text. A test shows it first. |
| SRF-PACEWAITSHOWN-1 | A download of the queue that waits for the pace of its remote shows as any other that runs. A UI change: rendered and looked at. |
| SRF-SHADOWEDWORDS-1 | Only the dialog of Ansible has a sentence of its own for this refusal; the others show the server's. First a render of each format's dialog, then the shared sentence where one is missing. A UI change. |
| SRF-VIRTUALDIGESTHELD-1 | The read ends at the first remote member that holds back what it does not have, though a later member has the image and may serve it. SRF-MISSINGDATAPROBE-1's builder saw it in a run. |
| SRF-SIGFETCHLONGPATH-1 | The queue that fetches signatures takes shorter names than a generic repository takes paths, and leaves a longer one out without a message. GAP-14, which queues more of these names, has landed: under a gate such a file is refused until a client fetched its signature (H-3233). The queue leaves out every target above 1,024 bytes, for every format and without a word (reported by GAP-14's builder as SRF-FETCHQUEUEDROP-1); what it leaves out is at least logged or counted. |
| SRF-RPMDISTRONAME-1 | The distribution is read from the address of a well-known upstream alone. A detail setting names it; everything else stays not checked, as today. GAP-21b, which it waited for, has landed. The deciding agent calls it the most useful next step for the advisories of RPM. A UI change: rendered and looked at. Reported again by GAP-21b's builder (as SRF-RPMDISTRIBUTION-1). |
| SRF-PATCHNULLLIMIT-1 | `limits.maxArtifactBytes` set to `null` by a patch brings the format's default back (OCI, Hugging Face, Ollama), against R-REPO-040 and Q-HF-11. SRF-UPSTREAMPACE-1 mended the same for the pace (`keepNoPace` of `internal/repository/service.go`). A test shows it first. |
| SRF-TFNOPACE-1 | An attribute that is not set means the value of the preset, so "no limit" cannot be written for a remote on the host of a preset with a pace. |
| SRF-WRITEWATCHRACE-1 | Test only. `TestR_VULN_036_TheAnalysersWritesAreHeldToTheMargin` of `internal/vuln/imagescan` resets a value that the goroutine it started may still read. |
| SRF-COLLAPSETIMEOUT-1 | Test only, the area `proxy`. A replica that drains counted its bypass under another reason. The likely cause is the test's own command timeout; no line of the log shows it. That is settled first. |
| SRF-SCANSPENTWORDS-1 | A scan that spent its attempts on another passing reason than a missing layer is never due again by itself, yet the refusal says that it is tried again. Either it becomes due again, or the text says what helps. |
| SRF-SCANMISSINGCALL-1 | The call ends as failed for the same reason. The scan ends before it, with the reason it already knows. |
| SRF-OLLAMAPATHWRITE-1 | Below `/api/ollama/<project>/<key>/v2/` they still count as publishes; below `/v2/` they do not since GAP-50 (Q-LIM-4170). |
| SRF-WRITECLASSFORMATS-1 | Measured first with small files. Read with it: whether the profile Anonymous fits a model of many tensors, and that the class of a further endpoint still counts the request that is answered with the challenge. |
| SRF-FOLDSTRIP-1 | UI, cosmetic: the box grows faster than its content is revealed. Rendered and looked at. |
| SRF-BASTIONCERTLOG-1 | It writes the line at `DEBUG` only, the main installation at `WARN`. |
| SRF-APKSKIPPEDSHOWN-1 | Since GAP-51a an entry that does not read costs only itself (Q-APK-8170). The count and the first reason stand in the log alone. |
| SRF-APKLINEWORDS-1 | Text only: `merge.go`, `dirindex/bounds.go` with the message of its `413`, the manual's sentence on it, and Q-APK-4660. |
| SRF-MIRRORSTOREDGATE-1 | A pass runs no format's gate for a file that is stored already. The specification's sentence is corrected; the behaviour is unchanged. |
| SRF-RPMROOTTEXT-1 | The check of an upload refuses it since Q-RPM-6120; the readers of the merge and `ReadPrimary` take it. Real documents are read first: a rule that refuses one of them is not taken. |
| SRF-SCANTIMEVALUE-1 | `scan_timeout` is not a part of the limits' fingerprint, and the reason shows no value. GAP-90, which changed the same fingerprint, has landed. |
| SRF-GEMUNREADSPELLING-1 | The first file of a name sets its spelling, an unread one too; a gem that is read later and spells it otherwise then gets no version. The spelling of a read gem goes first (Q-GEMS-2010). |
| SRF-NUGETVULNPREPARE-1 | The registration documents still prepare the advisory entries of a package one by one (`internal/formats/nuget/vuln.go`). `match.PrepareAll` prepares them together, so that the versions they list are sorted once (Q-VULN-2530). |
| SRF-SCANSECONDREADAFTERLIMIT-1 | The verdict stands by then, and the read costs time for nothing. |
| SRF-MALWARELIMITTEXT-1 | Text only: `MalwareLimit` of the OpenAPI file says 64 MiB, the bound is 128 MiB. With it: the web interface's sentence for `unreadable_content`, which since SRF-SCANBROKENINNER-1 is slightly loose; the state means the artifact's own archive, a valid stream Quader's decoder does not read, or a break where the scanner gave no answer for what came before it. |
| SRF-RPMSHA224ROW-1 | The reader of the upstream's metadata takes such a package, and it gets no row without a word (`remoteRow` of `internal/formatdata/rpm/remote_parse.go`). |
| SRF-RPMSHADOWLEFTOUT-1 | Since GAP-51c an entry that does not read costs only itself (Q-RPM-9710). Its name is then unknown to the check, which the page says. |
| SRF-EXPOSUREPATTERNCODE-1 | R-EP-012 and Q-EP-69 say `422 invalid_pattern`; the API answers `validation_failed` with the reason `pattern`, for every format. |
| SRF-TFLOGINFOLD-1 | UI: the section stands for every bound host that needs a credential. It reads `OffersCodeLogin`. Rendered and looked at. With it: the row "Failed to retrieve available versions with 401" of the guide's troubleshooting is worded anew, since SRF-TFLOGINSTALE-1 it mostly describes a public repository that is read with a bad token. |
| SRF-ENDPOINTPAGEADDR-1 | A further endpoint of an installation whose default endpoint has no `ui` still names `server.base_url` as its page, so its login links lead nowhere. A warning about the configuration at the start. |
| SRF-PUBYAMLFLOW-1 | One constructed form of a pubspec is still read otherwise than the SDK's reader reads it; no sampled pubspec has it. |
| SRF-PUBPINREMIND-1 | Renovate moves `E2E_PUBCLIENTS_IMAGE` of `tools/versions.env`, and nothing names the comparison that [pub.md](../../developer/pub.md#the-pubspecs-reader) asks for. A comment beside the pin, or a check. |
| SRF-SPLITATTEMPT-1 | Ranges of a split archive cut by the listener end without spending an attempt. |
| SRF-LOADERBACKFAIL-1 | Where the way back after a refused database fails, the loader still names the version before, and scans answer `scan_failed` until a restart. |
| SRF-MALMETRICNAMES-1 | Docs only. [naming-conventions.md](../../developer/naming-conventions.md) lists none of `quader_malware_*`. |
| SRF-GEMREMOTESPELLING-1 | A remote names a file as its upstream does, and the client may ask for another spelling of the platform. A run with the real client comes first. |
| SRF-GEMCOPYBUILDS-1 | Two cases: a copied file under its own spelling stands beside a push of the same platform, and a copied version with two builds for one platform and Ruby is not refused. A push holds both rules (Q-GEMS-5800). |
| SRF-GENERICHEADREDIRECT-1 | Where the upstream redirects within its own origin and refuses `HEAD`, every question costs a `GET` and a `HEAD`. Read, not run. |
| SRF-FETCHOFFWARN-1 | UI: under a gate the warning shows for OCI alone, and since GAP-14 the switch matters for a generic remote as well. Rendered and looked at. |
| SRF-LINKREPLACEDTEXT-1 | Docs only. The stored file goes, and a link to it with it. That is accepted; the page names it. |
| SRF-HFMOVEDREFS-1 | The answer may show the upstream's refusal instead (Q-HF-7510). |
| SRF-HFMOVEDSHOWN-1 | UI. The page of a package stored before its rename does not say that it moved, and a bulk download started by a former name ends each row with the sentence on the move. Rendered and looked at. |
| SRF-INSTALLSCRIPTS-3 | Decided by the deciding agent on 2026-12-26. The third of the six. Its builder reads the numbers of the tags in the format's own documentation or in a real header. The third, the fourth and the fifth land one after another. A UI change. It also completes the shared part that SRF-INSTALLSCRIPTS-2 built, before a format hands it names of the package's own: a script's name and interpreter follow the rule of its text for bidirectional and control characters, the scripts of one file have a bound together, with the count of what was left out, a copy sets the rows when it is stored, and a version says that it runs code only once each of its files was read. Built, and being completed. |
| SRF-INSTALLSCRIPTS-4 | Decided by the deciding agent on 2026-12-26. The fourth of the six, size S to M. They are read when a file comes in, and not kept. A UI change. |
| SRF-INSTALLSCRIPTS-5 | Decided by the deciding agent on 2026-12-26. The fifth of the six, size M to L. How many real packages have them was not measured. A UI change. |
| SRF-DEBTEXTCONTROLS-1 | Both keep the controls that GAP-98 leaves out of a script's text. The same rule is used for them. |
| SRF-DEBDESCRIBEBOUND-1 | The task `deb-remote-describe` reads with the shared default of 10,000 entries, not with the format's 1,000. |
| SRF-DEBCONTENTSPAGE-1 | The answer on a file's contents carries them with each page. |
| SRF-SCRIPTRULE-1 | A feature, not a defect: whether it is built is decided by the [decision pipeline](../decision-pipeline.md). |
| SRF-ENTRIESMEASURE-1 | Decided by the owner on 2026-12-26 ([decisions.md](../decisions.md#2026-12-26--a-contact-address-may-go-with-every-measurement-at-a-public-registry)): a measurement at a public registry may send a contact address. A few read requests that the brief names, never an install. It is run once and its numbers are written down; they set the bounds of the three formats, and SRF-MAVENENTRIES-1 follows it. It waits until the owner has set the contact in the environment variable `QUADER_MEASURE_CONTACT`. |
| SRF-CONANPINCHECK-1 | Tiny. `test/e2e/conanclients/check-pins.mjs` looks for `--require-hashes` anywhere in the Dockerfile, so a comment that names it is enough; the check of the Ansible images looks at the `pip install` line. |
| SRF-MANUALLIMITS-1 | Docs only, with the bundle MANUAL. `docs/manual/formats/apt-packages.md` and `docs/manual/formats/npm.md` stand at their 1,500 words and `docs/manual/use/packages.md` at its limit. Each is shortened or split, and no rule is loosened. Two facts go back: what the result of a Debian upload shows, and what the page of an image does with an image of commit tags alone. It holds what was reported as SRF-APTMANUAL-1. The page on malware scanning is at its bound too, so SRF-SCANZIPLOCAL-1 added no sentence to it. With chain 37 the pages `docs/manual/formats/rpm.md` and `docs/manual/security/signatures.md` stand at their bounds as well, and with chain 41 `docs/manual/operate/troubleshooting.md` and `docs/manual/administer/repositories.md`: the first is split before another package adds a row to it. |
| SRF-REPOIMAGEORDER-1 | Both lists keep the server's order, so a newer build that only a commit tag names stands above an older one with a name. The order goes into the server's query. SRF-SHATAGS-1, which changed what a commit tag is, has landed. Rendered and looked at. |
| SRF-NPMPLAINTARUI-1 | Both read a gzip only, while `npm publish` takes such a file since Q-NPM-7690. |
| SRF-CONFIGKEYREADER-1 | An architecture test, since `log.upstream.enabled` stood in the reference without a reader (Q-OPS-9800). It also covers a Bastion's schema, which carries keys the Bastion never uses. |
| SRF-SIGSTOREANCHORNAME-1 | The project's list writes "any issuer .*" where the administrator's writes "Any identity of any issuer". Probably the project's API leaves out a part of the anchor (not verified). Rendered and looked at. |
| SRF-COMMITWORD-1 | One word: the cleanup lists say "Commit", the screens of an image "Commit tag". Both languages; rendered and looked at. |
| SRF-RENDERSELECT-1 | The selection reached the screen and cut it for time: the whole reach was about 299 minutes against a budget of 20. Screens whose own entry changed go first, and the rest of the budget is spread by the screens' IDs, so a changed shared template or style, which reaches hundreds of screens, is seen by chance ([section 3](../open.md#3--findings-of-tests-and-ci)). A rule that prefers the screens which show the changed class does not exist; a budget of 120 minutes would have picked it too. Both languages. Until it is built the development agent renders such screens by hand. |
| SRF-VERIFIERNOTEDE-1 | UI. The note is the server's text and stands in English in the German interface, as before that package. First it is read what the specification says of texts of the server; if it covers this one, nothing is built. Rendered and looked at. |
| SRF-APKV3CHARGE-1 | That the package's metadata counts against the memory landed with GAP-55 (chain 57). Left: the name of a signature's key goes into the package's row, and no bound on its length was traced. |
| SRF-APKVERSIONTEXT-1 | `Describe` of `internal/formats/apk/view.go` hands on the description of each version as it is stored. What the list shows of it is read first. |
| SRF-KEYEXPIRYSOON-1 | Nothing warns early today, for the keys Quader ships neither. An expired key is noticed when the reads fail. A UI change: rendered and looked at. |
| SRF-TESTSUMMARYWRAP-1 | UI, at a width of 390 px, where it touches the edge of the box. Older than that package. Rendered and looked at. |
| SRF-SPECTYPES-1 | Test only: two type errors of `picture-dialog.states.spec.ts` under `tsconfig.spec.json`. Whether a check of the gate then runs it is settled with it. |
| SRF-RANGEBACKGROUND-1 | A client whose request meets a fetch in the background waits for the stored file (rule 1 of R-REPO-078, H-2927). It follows SRF-FIRSTREFUSAL-1, which changes when a first answer begins. `clientOf` of `internal/proxy/takeover.go` goes with it: it takes for granted that a request for a part gets no byte before the file is stored, which ended with SRF-RANGESTAGED-1 (chain 61). |
| SRF-BASTIONNOTES-1 | Tiny. The notes still name `config.bastion.limits` and `config.bastion.blocking`, which moved into the registration at the main installation. |
| SRF-SPECVALUESDRIFT-1 | The specification's block of the Bastion's values says `edgeLimit.requestsPerSecond` 1000 and `connections` 256, the chart 2500 and 1024. The test compares the names of the keys only; it compares the values too, for both charts, and the block is corrected. |
| SRF-REMOTELEFTOVERKIT-1 | The hooks of Hugging Face, Terraform and Ollama that run when a file is removed return early for a remote, so a version may stay listed after its file has left the cache, as it did for Ansible. The check comes first and says which formats need a fix; the rule is Q-ANS-14850's. |
| SRF-ANSIBLEROLENAME-1 | A role of the render seed is listed as "role/18", without a description. First it is read whether that is a shortcut of the seed or what a person sees; if it is the seed, only the seed is changed. A UI change is rendered and looked at. |
| SRF-EXPIREDWALKS-1 | Test only, tiny: the settings with expired keys accepted, and with a key file that is refused. SRF-EXPIREDARCHIVE-1's pictures of them came from a seed changed for the run. |
| SRF-COLLECTIONROLEDOC-1 | The documentation of a remote's collection is the upstream's, which holds no entry points for a role, although the cached archive holds the argument specs ([H-5177](../../spec/formats/ansible.md#h-5177--a-role-inside-a-collection-read-through-a-remote-shows-no-entry-points)). GAP-100, landed with chain 50, reads them for a role of its own only; this row builds the rest. A UI change: rendered, looked at, and shown to the owner before it lands. |
| SRF-BASTIONCONTACTROWS-1 | Since GAP-7 only contacts from the listed networks count as deployments. Every contact is still stored, so whoever holds the token can write over the contact of a replica by its name, and move the base URL that is remembered for 24 hours. The same rule is applied there (Q-BAS-15531). |
| SRF-COLLAPSEDSTATUS-1 | Read, not run; older than chain 38. A request that finds the file stored when it looks a second time is served from the store and charged as such, and its header says `uri-miss`, although nothing was forwarded. |
| SRF-TOKENHASHDUP-1 | `auth.PresentedTokenSHA256` and `internal/app/wire_xet.go` do again what `caller.TokenHash` does since GAP-10. The comment of `internal/bastion/iface/downloadgrant.go` that calls the signature of a download grant one HMAC is corrected with it: it is two since Q-EP-11780. |
| SRF-BASTIONSIMILAR-1 | GAP-67a gave every search of the main installation the similar names; the searches a Bastion answers by itself were left as they are. It takes the rule as GAP-67b left it: a word one edit away, or with two letters swapped, is similar too ([Q-API-13410](../../spec/api-and-ui.md#q-api-13410--a-word-one-edit-away-is-found-by-an-edit-distance-beside-the-trigrams)). |
| SRF-SPARSECHECK-1 | To be decided first. Some are not checkable today, also where what passes the bound is harmless test data (seen again in SRF-SCANBROKENINNER-1's measurement). It is a bound (R-MAL-008), and the limits are the owner's (Q-MAL-10): what can be done within them is read first, and a wider one is his to choose. SRF-ZIPMEMBERKINDS-1 waits for the answer. |
| SRF-AUTOCLAIMEVAL-1 | A claim somebody sets queues the evaluation, one that a first publish sets does not. A test shows the state first. Not beside SRF-MARKENDEVAL-1, which queues the same evaluation. GAP-91 landed without it (chain 57), and its statements are the ones to use. With it: `docs/security/vulnerability-scanning.md` says of every claim that is added what holds only for one somebody sets. |
| SRF-CLEANFAILED-1 | An open question (Q-MAL-15, [open.md](../open.md#4--waiting-for-the-owner)), decided by the [decision pipeline](../decision-pipeline.md); nothing is built before the verdict. It is another case than SRF-FAILEDOVERINFECTED-1's. |
| SRF-AUDITCOPIED-1 | An open question beside the rule of the audits the owner decided (Q-VULN-301, [open.md](../open.md#4--waiting-for-the-owner)), decided by the [decision pipeline](../decision-pipeline.md). SRF-COPYFINDINGS-1, landed with chain 41, changed the findings and left the audits as they are. |
| SRF-DEBARCHIVECHOICE-1 | It sets what such a remote needs: the address, the keys and the two settings for expired keys and expired releases, which both exist since SRF-DEBVALIDUNTIL-1. With it: the connection test asks for a suite's release also at an archive's own address, for example the first of `deb.mirror.suites`; today it does so only with the presets that name a suite, so for an archive the administrator learns of the setting from the first refused fetch (found by SRF-DEBVALIDUNTIL-1's builder). A UI change. |
| SRF-MAVENPROCESSORS-1 | Such a processor runs while a project that depends on it is built. Not traced; the form is that of SRF-INSTALLSCRIPTS-1. A UI change. |
| SRF-TFPROVISIONERS-1 | They run commands when the module is applied. Not traced; the form is that of SRF-INSTALLSCRIPTS-1. A UI change. |
| SRF-PUBHOOKS-1 | It runs while a project that depends on it is built. Not traced; the form is that of SRF-INSTALLSCRIPTS-1. A UI change. |
| SRF-VULNCLAIM-1 | Read, not run: the vulnerability views do not ask about a global claim, so findings of a remote's claimed names are probably still listed to its readers, although the files, the packages and the malware finds of such a name are not. They ask the files view's one rule (`ClaimKeeps`, `internal/files/kept.go`), as Q-MAL-26850 has it. A test that fails comes first, and the status badges are checked in the same row. |
| SRF-PINREADERS-1 | Low. Which repositories hold a pinned package is told by every readable virtual repository that contains the remote, not only by the one whose pin rule names it. An imprecision of what is shown: what is served is decided apart from it. |
| SRF-ZIPREADONCE-1 | First it is read format by format whether that holds today. Where it does not, a member that cannot be read is noticed only by whoever fetches the file. |
| SRF-SERVEREADS-1 | Each of the two reads the settings on its own, so a stored file of a remote costs one statement more than it must. The table of [Q-GO-10790](../../spec/formats/go.md#q-go-10790--the-formats-serve-check-holds-every-route-to-require) says what each address costs now. |
| SRF-FINDBEFOREBOUND-1 | What was found before a break counts since that package; what was found before a bound does not, and the artifact reads "Not checkable". A test that fails comes first. |
| SRF-SCANNERLINE-1 | A measurement, not a change: at one artifact the scanner wrote an error of its own to its log and went on. The cause is not known. The file is found first; what follows is decided then. |
| SRF-LEADREMOVED-1 | In a remote's cache the removal of the version's first file takes the version out, although a file of another architecture is still there. Both formats, one rule: the version goes with its last file, as in a local repository. |
| SRF-EPOCHMEASURE-1 | A measurement, run once, its numbers written down. It decides whether a finding can be missed for a package with an epoch; if so, a row follows. |
| SRF-RPMUNLISTEDRULE-1 | Before the fetch such a request still carries the version of the file's name, so a rule may decide on a version the package does not have. The advisories wait for the stored file already (Q-RPM-20100); the rules get the same. |
| SRF-HEADHELD-1 | It answers with the upstream's headers today. A test shows the state first. |
| SRF-SIGHINTSAME-1 | To be decided by its builder, two cases in one rule. A message signature over SHA-256 or SHA-384 by an Ed25519 key reads `invalid` where the check knows the key and `no_key` in the trust step. Where a signature's hint names another key than the one that signed, the check stops at the named key, and another anchor can still make it `valid` in the trust step. |
| SRF-RSAANCHORMAX-1 | It is accepted today and then verifies nothing. The bound is that of R-SIG-013; the refusal names it. It goes with SRF-RSAMAX-1 of the bundle READERS. |
| SRF-SIGRECHECK-1 | What was written before SRF-RSASIZES-1 stays until its version is checked again. First it is read whether the task of Q-STOR-8750 or the anchors' epoch can do it; if neither fits, nothing is built before the first stable release. |
| SRF-KEPTFINDLIMITS-1 | Only files that are "Not checkable" are queued again. A find whose later check met a limit waits for its cycle or for "Scan everything again". It needs the limits' fingerprint beside the later check, so a migration. Not beside SRF-SCANTIMEVALUE-1, which changes that fingerprint. |
| SRF-DIGESTTOLD-1 | The malware check notices it (`digest_mismatch`) and says so at the file alone. It is read first whether the storage's own check tells it already. |
| SRF-MARKENDEVAL-1 | Where the mark of an upstream's version ends, nothing queues the evaluation: under a claim its findings resolve only at the next change of an advisory or at a rescan. The name is queued where the mark ends. With it: `evaluate.Service.InScope`, which only tests call, is removed or gets its caller; and the settings' sentence "Checked unless a name claim marks the package as internal", slightly too broad since that package, is worded anew. |
| SRF-DEBEXPIREDOFF-1 | Today a stored release past its date stays served by the remote itself after the setting is switched off; a mirror and a virtual repository read the date at each use and stop at once. It changes a sentence of [Q-DEB-23060](../../spec/formats/debian.md#q-deb-23060--a-remote-of-an-archive-takes-releases-past-their-valid-until-by-a-setting-of-its-own), so it is read first whether a stored release whose date passes while it is stored is treated the same way. |
| SRF-DEBKEYCHECK-1 | (1) A refusal that is not about the signature gives an empty reason, and only a log line at the level Info names it. (2) The check passes the directory's name as the suite, so for a repository without suites the name is compared with the wrong thing. A test shows each first. With it: `docs/security/deb-virtual.md` still says that `member_expired` is not verified end to end; the sentence is read against the test of the area `debvirtual`. |
| SRF-DEBMIRRORNOTE-1 | The mirror notes `release_expired` and goes on with its other suites; no page shows the note. The other notes of a mirror's pass are read with it. A UI change, rendered and looked at. |
| SRF-CHARGEADMIN-1 | `downloadCharge` still judges by the token's scope, against Q-LIM-18: an administrator is one at the instance whatever a token carries. It takes the answer the copy's charge takes since GAP-6. |
| SRF-ATTESTHOST-1 | Where signing runs it builds a host of its own, before the worker's exists. Since SRF-WORKERCOPYHOST-1 every other job of a worker asks the one host the worker has ([Q-ARCH-26810](../../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)); the signing could ask the same seam. |
| SRF-APKMISMATCHWORDS-1 | The sentence for `apk_identity_mismatch` speaks of the index's checksum, also where the package's files differ from the package's own list or the list cannot be read. The server's answer names the reason already. A UI change, rendered and looked at. |
| SRF-APKSTALEROWS-1 | Until a stored index is read again after the change, its rows still vouch for a package that is asked for first. A test shows it first; the package writes the gap's heading or closes it. The index itself is fetched again at its next request since GAP-15 ([Q-APK-22661](../../spec/formats/alpine.md#q-apk-22661--a-stored-index-the-new-keys-do-not-verify-is-fetched-again-before-the-answer)). |
| SRF-SIMILARTABS-1 | The tabs Repositories, Packages, Projects and Documentation carry no mark "Similar name"; the tab Files and every suggestion do ([Q-UI-13410](../../spec/api-and-ui.md#q-ui-13410--every-suggestion-that-only-resembles-the-text-says-similar-name)). A UI change, rendered and looked at. |
| SRF-ZIPMEMBERKINDS-1 | GAP-25 opens of a zip's members those the scanner's engine cannot read; the others go to it as they are, and what lies under a compressed file or an archive among them can stay unread ([H-2540](../../security/malware-scanning.md#h-2540--a-zstd-stream-or-an-ar-archive-in-an-archive-clamav-opens-inside-a-zip-or-in-a-7z-is-read-by-nothing)). Opening every kind today would refuse real packages for their test data, which passes a bound of the walk. Once SRF-SPARSECHECK-1 has decided how the holes of a sparse file count, the survey of real archives is run again and decides. 7z and brotli stay in the gap: both need a module Quader does not have. |
| SRF-GOSUMPAGE-1 | The page says "the checksum database" and names none. The record carries the database's identity since SRF-GOCOPYRECORD-1. A UI change, rendered and looked at. |
| SRF-GOTOOLCHAINRECORD-1 | The copy of a toolchain asks for a verified record and takes one of any database. Decided together with SRF-GOSUMPAGE-1. |
| SRF-GOSUMLONGKEY-1 | A Go remote's setting names a database that Quader does not know by its whole key. The field has a bound, and a longer key is refused. |
| SRF-GOCOPYOWNERNOTE-1 | The note under the version has one code for everybody. A second code tells a caller who does not own the module what helps. A UI change, rendered and looked at. |
| SRF-GOSUMSAMENAME-1 | Both answer at one address of the virtual repository, which goes by the name. It can wait: no such pair is known. |
| SRF-REFILLLIMIT-1 | Where a remote's stored file is lost and is fetched again, a refusal by the caller's download limit is answered with `503`. A test shows it first. |
| SRF-SPOOLWHO-1 | Both name the total and the bound. Whether uploads or fetched files hold it, and whether one caller does, an operator cannot see. The metric keeps its few labels; a name belongs into the log. |
| SRF-FILESRULENAME-1 | Such an endpoint names no repository it does not expose (R-EP-018). The refusal's text names the member. A test shows it first. |
| SRF-AUDITSCHEMATEST-1 | One event's schema lacked three fields it writes, and GAP-9 mended it. No test compares the others. |
| SRF-COPYAUDITTWICE-1 | Where the general right to deploy is refused and a right on a path allows a part, the request and its job each record the refusal, as jobs above the size bound do already. To be weighed first: two records may be right. |
| SRF-SHADOWCOUNT-1 | The names the request had checked before it became a job are checked and counted again by the job. To be weighed first. |
| SRF-COPYFETCHDETAILS-1 | A failed download shows its stages, its request and its answer (R-UI-299); a copy's refused version says the reason, what helps and a few details since SRF-COPYFETCHSIDE-1, and not the stages. A UI change, rendered and looked at. |
| SRF-HELMPROVREQUIRE-1 | With the checksum policy `require` the remote refuses every fetch of a provenance file. To be weighed first. |
| SRF-STAGEDPACE-1 | The second part of SRF-FIRSTCLIENTPACE-1: every client, the first one too, reads such a file from what is staged ([H-5145](../../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-paces-it)). SRF-FETCHSLOTSHARE-1, which changed the same file, landed with chain 47, and SRF-STAGEDNOLENGTH-1, which changed it too, with chain 48, so it is free to start. With it: the tail of a file that is withheld until its check has passed is still written to the client with the replica's slot held. |
| SRF-NIGHTLYIMAGES-1 | A dispatch that names one set builds the Quader image and every client image all the same. The workflow alone changes. |
| SRF-FUZZREST-1 | The nightly takes the targets of the formats, the OpenPGP and the signature readers ([Q-ARCH-33440](../../spec/architecture.md#q-arch-33440--the-formats-fuzz-targets-run-every-night-in-one-job-of-a-fixed-budget-a-share-of-them-a-night)). Those of `auth/jws`, `ci`, `malware/modelcheck`, `qname`, `properties`, `avatar` and `repository` run in no nightly. The night's budget stays, the round gets longer. |
| SRF-FUZZSHRINK-1 | The formats' job shrinks a new input for a much shorter time than the stored format's job does. A measurement, run once, says what the shorter time brings there; the setting follows it. |
| SRF-FUZZCORPUS-1 | No corpus is kept between nights. To be decided after a few rounds of the job: a kept corpus reaches deeper and is a state that can be lost. |
| SRF-CLAMDMEMSLOTS-1 | The chart holds the limit of the container that reads the archives to its slots since SRF-SCANMEMPEAK-1, and not the one of `clamd` beside it ([H-5100](../../security/malware-scanning.md#h-5100--an-archive-can-need-more-memory-than-clamd-has)). To be weighed first: what `clamd` needs is decided by the archive. |
| SRF-ENTRYBOUNDNAME-1 | The verdict names the configured bound on the number of entries, also where a smaller bound of Quader's own was the one that was met. |
| SRF-MODELMEASURE-1 | A measurement, run once: no real chat template that uses tools and no real Keras file was on the development machine. It shows whether an honest file is called malicious; read requests only. |
| SRF-MARKSJOURNAL-1 | npm and NuGet have a journal entry for these acts since GAP-3. Cargo, PyPI, RubyGems, Hex, pub, Ansible, Composer and Helm get one of their own ([H-5142](../../security/backup-and-restore.md#h-5142--a-restore-forgets-the-yanks-and-deprecations-of-eight-formats-made-after-the-backup)). Until then an operator repeats the acts after a restore, as the manual says. |
| SRF-BACKUPQUERYNOTE-1 | With the next change of that file; a comment alone. |
| SRF-BACKUPREADERNOTE-1 | R-BAK-015 names reading the objects; the comment in the chart's values also asks for listing them. The one that is right is written in both. |
| SRF-COPYFETCHORDER-1 | The fetches of a copy out of a remote run before its decisions, so a file can be fetched for a version that is then refused for another reason. To be weighed first: some decisions need the file. |
| SRF-SHADOWCHECKWORDS-1 | The text of `shadow_check_unavailable` says that the check could not be made, and not whether trying again helps. The pages of Conda and Alpine say it (`H-5208`, `H-5210`): where an upstream keeps answering with a refusal, one who may manage the repository uploads the name or claims it. The row of the error catalogue and `error-codes.md` are left. |
| SRF-TFSTOREDGRANT-1 | The parameter that carries such a grant is not in the list of the secret ones, so the stored location keeps it. |
| SRF-TFBACKGROUNDREASK-1 | Only a client's request asks the upstream once more ([Q-TF-15410](../../spec/formats/terraform.md#q-tf-15410--a-location-that-refuses-the-fetch-is-asked-for-once-more)); a download without one waits for the next client. |
| SRF-HFGITHASH-1 | It uses Go's plain SHA-1. The module that detects a collision attack is in the binary since GAP-17 ([Q-TF-15400](../../spec/formats/terraform.md#q-tf-15400--an-object-made-for-a-sha-1-collision-refuses-the-commit)). |
| SRF-YAMLDIRECT-1 | It is marked indirect, and tests import it. With the next `go mod tidy`. |
| SRF-RENDERKEYS-1 | No key shows a restore job's result in a row of the trash can, a refused chart or Conan revision in the copy dialog with its details (`make ui-states` shows one), the malware marks of the new kinds of model files, a repository's security page, **Undo yank** in the menu of a version with a yanked platform, since GAP-16 the two new reasons why a malware scanner rests (a full disk, signatures it refused) and the card of a scanner whose disk is full or failing, since GAP-5 a cleanup run that skipped a repository because a Bastion lost its count of downloads, since GAP-77 the licence line of a RustSec advisory, or, since GAP-58, the cause **Unfinished upload, removed automatically** in the trash can and the note of a copy whose `metadata/` files could not all be had. Since chain 50 also the page of a crate a Cargo remote fetched, which the seed does not hold, and the limit a Docker Hub remote without an account starts with, since the seed sets that remote's ceilings itself. |
| SRF-FETCHQUEUEALERT-1 | The refusals of the queue are counted since SRF-FETCHSLOTSHARE-1, by what was short (`quader_remote_fetch_slot_refusals_total`), and no alert reads them. |
| SRF-PARALLELMEASURE-1 | A measurement, run once. The table of R-LIM-041 rests on the measurement of that day, which knows the formats there were. |
| SRF-CALLERSHAREKEY-1 | The staged fills, the spool and the fetch slots each decide for themselves who one caller is. One function decides it for all three. |
| SRF-ARCHIVEBOUNDSAID-1 | ClamAV's verdict stands then ([Q-MAL-52450](../../spec/malware-scanning.md#q-mal-52450--a-file-in-an-archive-is-checked-as-one-that-lies-open-and-counts-only-where-it-is-malicious)), and its detail does not say that a part of the archive was not read by the model check. |
| SRF-OLDJOBLIB-1 | To be decided first. Such a file is called malicious where it lies open; in an archive it is no find since GAP-27. |
| SRF-ZSTDPICKLE-1 | Left until a real tool writes such a file; it stands in the list of [H-3062](../../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone). |
| SRF-PREEMPTEDWORDS-1 | The remote engine's description of a failure names the upstream there. The copy of a PyPI release says `server_busy` since SRF-PYPICOPYSIDE-1; the other places that use the description still name the upstream. |
| SRF-GEMUNYANKONE-1 | Left until somebody needs it: **Undo yank** lists every platform of the version again ([Q-GEMS-12791](../../spec/formats/rubygems.md#q-gems-12791--gem-yank---platform-yanks-that-platforms-file-alone)). |
| SRF-GEMYANKEDFILE-1 | The version's details name the yanked platforms; the list of its files does not. A UI change, rendered and looked at. |
| SRF-VIRTUALQUEUE-1 | A reading first: whether the walk goes on to the next member after the member's `503 fetch_queue_timeout` was not read for every format. |
| SRF-REJECTEDHELP-1 | Since GAP-29 such a record counts there ([Q-VULN-16500](../../spec/vulnerability-scanning.md#q-vuln-16500--a-record-above-max_record_size-is-read-as-a-stream-and-applied-with-its-names-and-ranges)). One text on the advisory sources page, in both languages, rendered and looked at. |
| SRF-SYNCRUNTWICE-1 | Left: the counter of the runs can count such a run twice as failed; the source's own count of failures is right. |
| SRF-PUBNAMEGONE-1 | It moves when a record is withdrawn ([Q-PUB-9490](../../spec/formats/pub.md#q-pub-9490--a-withdrawal-moves-the-time-of-the-advisories-that-are-left)). A record that stays and names the package no longer does not move it. |
| SRF-NUGETREGID-1 | To be read first, and triaged as a gap if it holds: the index takes the package's display name, which is the casing of the first version ever stored; the search takes the latest version the caller may read ([Q-NUGET-27250](../../spec/formats/nuget.md#q-nuget-27250--a-search-shows-the-id-as-the-latest-version-the-caller-may-read-declares-it)). |
| SRF-IMAGENPMRETRY-1 | The build's `npm ci` has no other retry than npm's own, and one reset connection ended a job the release waits for. |
| SRF-STUBLENGTH-1 | A test alone. The test upstream of the npm areas and of npm's end-to-end set sends its tarballs without a length, so these tests run only that path. |
| SRF-STAGEDREFUSAL-1 | Half of it came with SRF-STAGEDNOLENGTH-1: a file whose announced length passes one caller's share records a failed download. What is left: that refusal is not remembered, so the next request asks the upstream again; and a fill refused because its caller's or the replica's room is taken records none. |
| SRF-STAGEDPARTS-1 | With a part size raised above its default they can pass the share. Since SRF-STAGEDNOLENGTH-1 the first part of a file of unknown length counts on it; the parts after it do not (R-STOR-118). |
| SRF-ANALYSERREVISION-1 | Trivy's recorded version does not cover Quader's own settings for it, as Grype's does; and Grype's further libraries are covered by a revision that is raised by hand. |
| SRF-GEMEMPTYINFO-1 | To be decided first, with the open point GEMS-11 of [open.md](../open.md). |
| SRF-GEMBUILDBURST-1 | Since GAP-59 every change of a member asks for a build. What a build costs stands in [H-4841](../../spec/formats/rubygems.md#h-4841--a-build-over-a-very-large-upstream-takes-more-memory-than-a-default-worker-has). |
| SRF-SLOTQUEUEORDER-1 | To be decided first. A freed slot wakes every request that waits, and the queue keeps no order, so under steady load a request could reach the queue's timeout while later ones are served. |
| SRF-STAGEDENCODED-1 | A reading first: the path was not read to its end. |
| SRF-NESTEDSHARE-1 | A reading first: of the shares a nested request can meet, only that of the spool is treated as the leader's own; the fetch slots' part and the share of the staged fills are not. |
| SRF-BLOBWINDOW-1 | A test alone, `TestMultipartOnTheStore` of the area `blob`. By reading: a commit slower than the test's short window uploads its parts again, and the test counts them. |
| SRF-BASTIONMEMLIMIT-1 | Its chart passes `QUADER_RUNTIME_MEMORY_LIMIT_BYTES` and a ratio, and the reference describes both; no code of the Bastion sets the limit. It is applied at the start, as Quader does. |
| SRF-RUSTSECLICENSE-1 | A measurement: one read of RustSec's public archive. GAP-77 names the licence a record states ([Q-CARGO-13021](../../spec/formats/cargo.md#q-cargo-13021--a-rustsec--record-names-the-licence-it-states)); the spec's own reading had seen `CC0-1.0` alone in that field. |
| SRF-MOUNTAUDIT-1 | To be decided first. Such a mount records nothing on its source today. Since GAP-34 a deploy by checksum counts as a download of its source ([Q-STOR-36060](../../spec/storage.md#q-stor-36060--a-deploy-by-checksum-is-a-download-of-its-source)); clients mount layers as a matter of routine, so a count for each mount would change the statistics. Either it is recorded without a count, or a gap says it is not. |
| SRF-CHECKSUMREADAUDIT-1 | It writes no `authz.read.allowed` for the source, also where the installation records every allowed read. The download itself is recorded since GAP-34. |
| SRF-BASEVENTID-1 | The events a Bastion sends from its buffer carry no number, so the audit trail can hold one twice. GAP-5 numbered the usage reports ([Q-BAS-30161](../../spec/bastion.md#q-bas-30161--a-usage-report-is-numbered-and-the-main-installation-takes-each-number-once)), and the same way may serve here. |
| SRF-CATSINGLEREAD-1 | The main installation serves it, and nothing in the Bastion asks for it. |
| SRF-CATREVOKEOPEN-1 | The change holds from the next request on. Whether an open answer ends with it is to be read first. |
| SRF-ROTATEHINT-1 | After a rotation a `401` that answers a request sent with the old token is logged with the new token's hint. |
| SRF-VSXVERSIONSSHAPE-1 | A measurement: one read of Open VSX's own route. GAP-62 built the answer from what is known of it ([Q-VSX-16930](../../spec/formats/vsx.md#q-vsx-16930--the-list-of-an-extensions-versions-is-a-page-of-the-kept-versions-without-aliases)); a difference is mended with it. |
| SRF-CONANRULEFORM-1 | With the condition on revisions ticked, the three conditions that compare versions are unticked ([Q-CONAN-10510](../../spec/formats/conan.md#q-conan-10510--a-rule-that-keeps-the-newest-revisions-has-the-recipe-revision-as-its-unit)). Whether they are shown as not available too is looked at with the next pass over that form. |
| SRF-CONANREVBADGE-1 | A cleanup rule can schedule a single recipe revision since GAP-58. The rule's page lists it with **Keep**; the version's own tab says nothing of it. |
| SRF-APKMEMBERFAIL-1 | Where some but not all members fail and no other lists the package, the answer is that it does not exist, instead of the member's failure. It was so before GAP-63 too. Looked at with it: where every member of the first merge fails, that answer comes before the second merge is tried. |
| SRF-KITFORMS-1 | Since SRF-BASKIT-1 check 12 asks for a document's other forms ([Q-BAS-37530](../../spec/bastion.md#q-bas-37530--check-12-asks-for-a-document-again-with-other-values-of-the-forwarded-headers)); the other checks read its default form alone. With it: the index of raw files chooses its form by `Accept`, outside the kit. |
| SRF-RELOADLOGORDER-1 | The reload counts first, so a test that waits for the counter can miss the line. |
| SRF-TESTWAITS-2 | Tests alone: the areas `vulnfindings`, `ociremote`, `coordination` and `rpmvirtual`, and the first restore scenario of the area `backup`. Some of them pass without testing anything when the machine is late. With it: whether the test upstream of `debremote` builds the same large index for every test. |
| SRF-DEADLINEANSWER-1 | The formats answer it in different ways today. Conda's answer stands since SRF-READERDEADLINE-1 ([Q-ARCH-41240](../../spec/architecture.md#q-arch-41240--the-shared-tar-reader-asks-its-context-before-every-read-of-decompressed-bytes)). CRAN takes the end of its own time for the end of the request, and the `502` of a remote names the upstream for a bound of Quader's own ([R-UI-299](../../spec/api-and-ui.md#r-ui-299--a-failed-download-from-a-remote-says-why-with-its-technical-details-on-demand)). |
| SRF-STREAMDEADLINE-1 | A survey first; what it finds becomes a package. |
| SRF-ZIPOPENDEADLINE-1 | It answers the context's error there, and its own refusal everywhere else. |
| SRF-TFSHADOWLATE-1 | The refusal carries `uncheckedLate`, and with SRF-SHADOWADDRESSCHANGE-1 `uncheckedUnsaved`; the provider's message names neither, and it does not print the refusal's `detail`. |
| SRF-SERVINGDEFAULTS-1 | The next save adds the default to the stored document, which raises the second counter once ([Q-REPO-45790](../../spec/repositories-and-proxy.md#q-repo-45790--a-second-counter-says-which-changes-of-a-repository-a-built-index-must-follow)). One build too many, and never a stale index. |
| SRF-RENDITIONKEY-1 | Alpine, Composer, CRAN, Helm, NuGet and conda key what they rendered by the configuration version. The second counter would serve there too. |
| SRF-GEMSFETCHMISSING-1 | Each build tries such a remote again, one that is offline too. |
| SRF-GEMSREADWHOLE-1 | A change that counts makes the build read every remote member whole. |
| SRF-DETACHHOOKS-1 | The deletion raises the virtual repository's counters and calls no hook; the next read or refresh finds the change by the fingerprint. |
| SRF-RPMVIRTNEGATIVE-1 | Tests alone: one case of `test/integration/rpmvirtual` leans on what a remote remembers as missing. SRF-TESTWAITS-2 touches the same area. |
| SRF-MANUALROOM-1 | Docs only, with SRF-MANUALLIMITS-1 and the bundle MANUAL. `troubleshooting`, `runbook`, `installation`, `monitor` and `backup-and-restore` stand at their limit or a few words below it, and `operate/maintenance` at its 1,200 words. So do `use/packages`, `administer/remote-repositories`, `administer/remote-downloads` and `formats/container-images` (GAP-71a's and GAP-72a's builders), and `formats/apk-packages` (GAP-20a's); GAP-71a's builder proposes a page of its own for a mirror. Each is split or shortened, and no rule is loosened. `formats/rpm` gave up some details for the text of GAP-31 and gets them back. |
| SRF-IDEMPOTENTEXPIRED-1 | The row can expire between the claim of the key and the read of the stored answer ([Q-API-20960](../../spec/api-and-ui.md#q-api-20960--only-the-wait-for-the-keys-row-answers-that-the-first-request-is-still-running)). |
| SRF-IDEMPOTENTCLEANUP-1 | The claim waits for whoever holds the key's row, and that is not always a first request. One package with SRF-IDEMPOTENTEXPIRED-1. |
| SRF-BUSYCAUSE-1 | `repositoryBusy` of `internal/repository/busy.go` leaves the error out, since a lock's timeout in the chain read as a running first request. It no longer does, so the code and its comment can be simpler. |
| SRF-RPMREVISIONBACK-1 | To be decided first. [H-5179](../../spec/formats/rpm.md#h-5179--a-remote-takes-an-older-signed-repomdxml-again). The builder recommends a warning in **Indexes** and no refusal, since an upstream may take a faulty release back. |
| SRF-REFUSEDBADGE-1 | "Aktualisierung abgewiesen" reaches into the padding of its card in **Indexes** of an RPM remote's settings. Rendered and looked at; it goes with the next change of that table. |
| SRF-RENEWWORDS-1 | The bound is Quader's own, and `unanswered()` of `internal/formathost/copy_renew.go` answers `upstream_timeout` for it. No circuit counts it. |
| SRF-ENDEDFLIGHT-1 | A test shows first whether it happens. |
| SRF-SCANNERSTOP-1 | `internal/app/wire_scanner.go` alone was not traced; the other components read fine. Reading first, a fix only if the reading finds one. |
| SRF-DEBVIRTFLOOR-1 | `admitRelease` records the member's current address, also for a copy stored from the address before. The column `upstream` of the stored release, which SRF-DEBFLOORURL-1 added with chain 52, holds the right one. |
| SRF-ADDRESSVALIDATORS-1 | A `304` of the new address renews the old document, and the check of a fill does not see it. |
| SRF-ADDRESSLATEFILL-1 | SRF-DEBFLOORURL-1 did it for the release of a Debian remote, with the address a fill names (`FillEvent.Upstream`). This is the engine's part, for every document of every format. |
| SRF-ADDRESSAUDIT-1 | `repository.updated` names the changed member `remote` alone. An address goes into the event without a credential it may carry. |
| SRF-VIRTUALNAMES-1 | To be decided first: an accepted limit with its reason, or a change. No answer names a member. |
| SRF-CLOSEDWORDS-1 | Docs only. H-4660 of the CRAN page keeps a case at a Bastion, and what H-1223 of the page on signatures keeps is a choice already made. It joins the bundle DOCS, with SRF-CONDAFROZENGAP-1. |
| SRF-CONDAFROZENGAP-1 | Docs only. H-4166 of the Conda page describes the mechanism of H-4183 of the Ansible page, which took the Helm page's heading with GAP-82. It joins the bundle DOCS, with SRF-CLOSEDWORDS-1. |
| SRF-BUSYSENTENCES-1 | `shadow_check_unavailable`, `fetch_queue_timeout`, `upstream_rate_limited` and `not_ready` still read "The server is not ready to answer". Rendered and looked at. |
| SRF-DEBKEYSORDER-1 | `checkDebKeysKept` of `internal/repository/validate_deb.go` was not traced. Reading first, a fix only if the reading finds one. |
| SRF-MEMBERSNOTICE-1 | It touches the text above it and the lists below, and did so before. Rendered and looked at; it goes with the next change of that section. |
| SRF-EVALTIMEOUT-1 | `vuln-evaluate` is registered without a `Timeout` (`internal/app/wire_vuln_eval.go`). The limit is held against the largest evaluation first. |
| SRF-EVENTTIMETEXT-1 | Docs only. The text of `backup.revocation_journal.replay_margin` still speaks of the length of a transaction, and `occurredAt` has no description in the OpenAPI document. |
| SRF-APKADBPAIR-1 | OpenWrt has a detached `packages.adb.asc` beside `packages.adb`. If the two are replaced together, the format apk names them in `PairedDocuments`, as RPM and Debian do. It goes with the next change of that format. |
| SRF-LOCKWAITREST-1 | Left are the members' share in the save of a virtual repository, the repository's row in an upload and in a remote's download, a project's or an account's own row, an endpoint's rules when a repository is deleted, and the share of a Bastion's distribution. Which of them a wait still reaches since SRF-REPOSAVEGATE-1 is read first. |
| SRF-RPMBUILDRETRY-1 | Reading first, then a case that shows it; a fix only if the case fails. The build and the retirement of a repository's index share one key of the job queue. |
| SRF-TOKENREPLICA-1 | No screen and no answer of the API shows it today; the replica's metric and its log line do (R-BAS-006). The contact a replica leaves records the token's ID. The manual's page on running a Bastion points at **Last used** and **Last contact** and changes with it. Rendered and looked at. |
| SRF-DEBEOLHEADER-1 | The word "Support-Ende" in its header does not wrap, so the list stands as cards at that width. The word gets its joint, or the column wraps. Rendered and looked at. |
| SRF-RENDERSELECTDE-1 | Neither the landing's render pass nor the layout legs of the push showed that screen in German, though the component of its section had changed. Why is read first; it goes with SRF-RENDERSELECT-1. |
| SRF-ADDRESSREADRETRY-1 | The form of a CI issuer (`web/src/app/features/ci/issuer-form.ts`) and the signing keys of a repository (`repository-signing-keys.ts`) read it once. R-UI-216 says so until this is built. |
| SRF-NUGETSYMBOLWHY-1 | The reason stands in the log and in the metric of failed indexings alone. The manual's page on NuGet says the causes too; it stands at its word limit (SRF-MANUALLIMITS-1). Rendered and looked at if a screen shows it. |
| SRF-NUGETSYMBOLTWICE-1 | It is linked to its package and never served, and nothing says so. It goes with SRF-NUGETSYMBOLWHY-1. |
| SRF-NUGETOPENLIMITS-1 | `internal/formatdata/nuget/embedded.go` opens it with the reader's default limits, in two places. |
| SRF-NUGETSTALELINES-1 | Docs only: the entry of the symbol packages in `docs/developer/built-features.md` and the row `nuget-symbol-index` of `docs/spec/architecture.md`. It joins the bundle DOCS. |
| SRF-SIGNOFFKEYS-1 | While signing is off and a P-256 identity is current, the keys stay served, so npm's audit of signatures fails for a version published meanwhile. The rule says so since GAP-84. |
| SRF-FAKESCOMMENT-1 | `web/src/app/api/testing/fakes-upstream.ts`. A comment only; it goes with the next change of that file. |
| SRF-APKTYPEBYTE-1 | Tiny: `apkindex.go` of the format apk, the rule of Q-ARCH-48930. |
| SRF-CRANLONGPATH-1 | CRAN admits no extension header (Q-ARCH-48930), so such a package is refused. None was seen; it is left until a real one is met. |
| SRF-NPMUNPACKEDNOTE-1 | Docs only: a file of 8 GiB or more is refused also where an installation raises the setting that far (Q-ARCH-48930). |
| SRF-HELMPROVRETRY-1 | The chart is published, the dialog says that the upload was refused, and **Upload** again ends in `409 helm_version_exists`. The dialog names the published chart and takes the right `.prov`. Rendered and looked at. |
| SRF-NETRCMANUAL-1 | Docs only: R-ANS-015 says it. It joins the bundle MANUAL. |
| SRF-LINKEXAMPLEWORDS-1 | Texts and a test row only: Q-NPM-55, a comment in `internal/formats/ansible/collection/archive.go` and a row of `module_links_test.go`. Whether they change is settled first. |
| SRF-LINKTARGETFORM-1 | Reading first: which spellings of a target count as absolute (Q-ARCH-56650). No package of the census holds one. |
| SRF-LASTWEEKTWICE-1 | In English the label and the relative time together read "last last week". Both languages are read, rendered and looked at. |
| SRF-LINKSOFREPO-1 | The API lists them; no screen does. A feature: whether it is built is decided by the [decision pipeline](../decision-pipeline.md). |
| SRF-LINKDELETEDORDER-1 | A link whose file went without the hooks of a deletion shows "File deleted" and is sorted with the links nobody revoked. |
| SRF-RETRYSPENT-1 | An OCI push answers `500` there, where a `503` a client repeats fits. Read in the code, not run. The other writes through the same helper are read with it. |
| SRF-CONDAMERGECOUNT-1 | The job that builds an index logs them since the bundle CONDA (chain 59, R-CONDA-018). A merge at a request logs nothing, by choice: every such request would write the line. Left unless a metric is wanted. |
| SRF-EXTRACTORTABLE-1 | Docs only: the table says "none yet" of Conan and has no row for Cargo, Composer and Conda, though each has its extractor. It joins the bundle DOCS. |
| SRF-TXEOFRETRY-1 | It is repeated until the repeats end and then answered as a database that cannot be reached. Mended for the move of RPM's folders with GAP-56; the other formats that unpack inside a transaction are read first. |
| SRF-RPMMOVEMEASURE-1 | A measurement, run once: the check at the save, which still reads a line per package under the lock of the repository's row, the move of its packages afterwards, and three real cuts at once. |
| SRF-REINDEXSTATUSWORDS-1 | Docs only: both pages, and the comment at the head of the area `hexlocal`'s test, say `405`; R-REPO-016 and the test say `422 not_applicable`. The text follows the code. It joins the bundle DOCS, with SRF-SETSTEXT-1. |
| SRF-CRANMANUALTABLE-1 | Docs only: its table of uploads leaves the form out. It joins the bundle MANUAL. |
| SRF-CRANSTATUSLINE-1 | Docs only: it calls the facts of a remote's version that is not stored yet "Not built". Read against the code first. |
| SRF-KEYGENBOUND-1 | Nothing bounds it today. A bound per replica, or none with its reason. |
| SRF-MAPPINGPOLICYPLAN-1 | A mapping whose grants name a policy writes an entry into that policy. A configuration that declares both without the entry shows a change in every plan; it did before GAP-32, and the specification does not say so. Which side yields is read first. |
| SRF-FIRSTKEYTX-1 | `Custody.OnCreated` of `internal/repokeys` runs inside the transaction of the creation, which it cannot leave, and a batch makes one key for each of its repositories there. The package is one of `internal/repository`, which makes the keys before it starts that transaction. |
| SRF-HANDLERCUTLOG-1 | The handler goes on to an error of its own once it is cut and logs it as a second line. Which of the two stays is read first. |
| SRF-AUDITPARTSROOM-1 | Its list of parts may hold 16 entries and 15 exist. One further kind of narrowing fits. |
| SRF-PRESETKEYHOOK-1 | `quader migrate` writes the changed keys of a preset without the step that an administrator's save runs for a removed key, so the mark of a stored release may outlive the key. |
| SRF-SAMECREDENTIAL-1 | It does not today (Q-REPO-61150): the save writes no entry in the journal, so a client that repeats its whole configuration writes none. |
| SRF-REPLAYAGAIN-1 | Today those whose restored setting is still the looser one (Q-REPO-61150). An administrator may have opened one of them after the first replay. |
| SRF-PERSONFIELDROOM-1 | It leaves about 12 px more. A matter of the style alone, rendered and looked at. |
| SRF-DEBDESCRIBELOST-1 | Its comment says that such a file is not tried again; the error of the store is another one than the comment names, so the job is repeated. Read in the code, not run. |
| SRF-JOBBOUNDS-2 | Twelve jobs keep a limit of their own (`ownLimit` in `internal/tools/ciworkflows/workflows_test.go`, Q-ARCH-64480): a step of theirs has no bound, or the job's does not cover the sum. Each is sized from the times of its steps, `unit` first. A step's own bound can end a job in the same way: the one that sets up Node.js did in the web job of a pull request and in a job of the UI's layout checks of chain 56's push run, where the restore of the npm cache had stood still and the step went on to its bound. SRF-NODESETUPHANG-1 ended that for the npm cache with chain 58 (Q-ARCH-72460): what a job can do without must not end it. Left here: the restores of the lint's own cache and of the malware scanner's database can still end their jobs, which `restoreCanEndItsJob` of the workflows' tests lists, and so can the two steps that save those caches; the one of the scanner's database has no bound either. |
| SRF-BACKUPCHECKTEXT-1 | The text of `QuaderBackupCheckFailed` lists the values of the label `check` and leaves out `archive_outcome`. |
| SRF-CONFIGBACKUPLINE-1 | `docs/developer/configuration.md` says that `recovery_window` and `object_versioning` are not in the section yet. They are, and the same page says so further down. |
| SRF-CHARTDURATIONKEY-1 | `quader.seconds` names only the value, for `expected_interval`, `verify_expected_interval` and `stale_after`; `quader.durationMs` beside it names the key. |
| SRF-RECOVERABLEPOINT-1 | The two alerts of GAP-11b read the newest base backup alone (Q-HA-35010). The oldest recoverable point is another figure of the backup tool. |
| SRF-LATEACCOUNT-1 | The replay does not know such an account, also one that was disabled or deleted since. Read in the code, not run. It is one package with H-5180, which is about the same accounts. |
| SRF-FILTEREDTAGS-1 | With a text in **Filter tags** the matching tags stand first in the image's row, and its other tags, up to a hundred, still stand after them. |
| SRF-READBOUNDSETUP-1 | With a set-up longer than two bounds the statement might reach the test's stand-in only once. Derived from the code, not seen. |
| SRF-AUTOCLAIMCOUNT-1 | Each first publish counts them again, for the warning about a repository with many. Read, not measured. |
| SRF-CLAIMLISTINDEX-1 | `ListRepositoryClaims` cannot use it, and `confirmChecks` lists all claims when a basis no longer holds. |
| SRF-REPLAYOVERLAP-1 | Read in the code, not run. It is one package with SRF-CLAIMREPLAYKIND-1. |
| SRF-REPLAYNOTIFY-1 | An account suspended for a cause is written and notified again. |
| SRF-REPLAYWORDS-1 | A second pass prints `already in effect` for one kind and `suspended` for another; R-HA-054 lists which. |
| SRF-HEXPROBETWICE-1 | Left: the document is counted twice while the test runs, which is on the safe side. |
| SRF-CIOWNERVERDICT-1 | Two cases: package ownership is off, where the read answers `free` and a grant that binds the CI project is still checked; and the explanation without a job's token, which may say `not-owner` for a name a CI project owns. Read, not run; a test shows each state first. |
| SRF-HELDFOLDS-1 | On a machine with nothing else to do, `press-moved` cannot name a press into a fold that still moves. The pass is asked for like `UI_RENDERS_PRESS_CALLS`; one run over every screen comes first. |
| SRF-DISCLOSUREPRESS-1 | Only the page of a Debian version was looked at, and it does. It goes with SRF-HELDFOLDS-1. |
| SRF-STARCLAIMCOST-1 | Left: its cost follows the stored versions of Debian and Alpine packages it covers. |
| SRF-ANCHORFEED-1 | Both judge a change by the fingerprints alone. Read, not run. |
| SRF-ANCHORDUE-1 | Until their next check they stay invalid, which is on the safe side. |
| SRF-ANCHORMARK-1 | It is shown like one that is switched off. |
| SRF-ANCHORLINE-1 | Its detail is the whole recorded state today. |
| SRF-ANCHORSHIPPED-1 | It writes no entry today. Whether it has to is settled first. |
| SRF-GENERICGUIDEKEEP-1 | `what-remote.md` still says that a stored file never changes, which is so only with `generic.followChanges` off (Q-GENERIC-3800). `TestR_GENERIC_031_TheGuidePerClass` holds the old sentence and changes with it. |
| SRF-FLUTTERLINE-1 | It shows for a remote of the preset's address alone (Q-GENERIC-11750), not for one of another mirror of that storage and not for a virtual repository with such a member. |
| SRF-FLUTTERRULES-1 | The delivery mode **Only what is allowed** with a rule for each folder closes H-5186 for a remote; the preset sets no rule today. Whether it brings them is decided first. |
| SRF-ONEFILELAYER-1 | The tab **Files** offers **Show files** for every uncompressed tar layer, also where the list holds the one file the row names already. A UI change: rendered and looked at. |
| SRF-TERMSEVENTKEEP-1 | The only record of such a confirmation is an audit event. Whether it is kept past the default retention is read first; if it is not, how it is kept is decided. |
| SRF-CIREADSET-1 | GAP-53a keeps a filtered index for each read set the row compiler states. For a CI identity it states none, so its index is still filtered for each request (the rest of H-4113). |
| SRF-SETUPHOST-1 | Both show the address of the page's own host, also where that endpoint serves no packages. GAP-71b gave the upload its sentence (Q-EP-25990); its list of the hosts that take a publish is the one to use. A UI change: rendered and looked at. |
| SRF-UPLOADBRIEFLY-1 | On a host that takes no publish the button may show for a moment, until the page has read the list. A UI change: rendered and looked at. |
| SRF-SHADOWFORBIDDEN-1 | The check of an Alpine directory stays open there, so an upload without `manage` ends with `503` until the name is claimed or a manager uploads it (Q-APK-53340). To be weighed first: such an answer does not say that the file is missing. With the folders a remote names it is every first upload beside such a remote, not only one into that folder (`H-5210`), and Conda has the same (`H-5208`, Q-CONDA-8240). |
| SRF-SHADOWFILLSHARE-1 | The fetch is the system's fill and counts for no caller (Q-APK-53340, as for the other formats' index fills). Whether it counts for the publisher is decided with the bound per caller. The indexes a Conda upload has fetched and the folders of an Alpine upload count the same way. So does the upload's own folder: each one asked for takes an entry of the replica's note (Q-REPO-8170). |
| SRF-CONDAREADCHARGE-1 | Read, not run. The connection test charges the shard index it reads; a remote's ordinary read of one does not, nor does a compression of a whole index outside an answer that is sent while it is written. |
| SRF-STAGEBINARY-1 | A compressed answer stands there as unreadable characters, for every format whose stage reads a compressed file. A UI change: rendered and looked at. |
| SRF-NONEWORD-1 | It is always "Keiner", also beside "Adressrichtlinie" and "Gesendete Zugangsdaten". Texts only. |
| SRF-COMPOSESECRET-1 | The stack's first start can fail at a generated secret that begins with a dash. A small change of the set-up script. |
| SRF-FORMATSCPU-1 | One test registers a format in the process a second time, so such a run fails. A test only. |
| SRF-BASTIONREFETCH-1 | At a Bastion each request that waits then fetches the file on its own. It goes through the shared fetch in place of that. |
| SRF-RATELIMITCLASSES-1 | `Retry-After` keeps it on these paths already. The two places that write the fields cap `t` as the download limits do. |
| SRF-RATELIMITHOST-1 | Dormant: the cap finds the format in the path `/api/<format>/`, which such a host's own paths lack, and no format with a longest wait has a path of that kind today. |
| SRF-RATELIMIT503-1 | The field of a refusal is added at the status `429` alone. |
| SRF-STAGEDDEADLINE-1 | `stream` of `internal/proxy/integrity.go` sets it at each write, so it runs on while the upstream sends nothing. A test over a real HTTP/2 connection that fails today comes first. |
| SRF-MEMBERADDEDFEED-1 | Such a change writes no entry of the feed, so a full answer a Bastion keeps can stand for the period of its answers. Whether distributing the member writes one was not read. |
| SRF-RENDITIONWEIGHT-1 | It weighs the length of the index; the memory that holds it can be larger. |
| SRF-RENDITIONMIDDLE-1 | With a small `cache.rendition_bytes` an index above an eighth of that budget, and still below the bound of an index that is held whole, is rendered at every download. |
| SRF-GCOWNCLAIMS-1 | `EligibleBlobs` applies its limit before the run skips its own unfinished claims, so a pass can find nothing new to do. The query leaves them out. |
| SRF-READSETKEY-1 | It is a plain slice of bytes in the value a format gets. |
| SRF-CONDASTREAMSTATUS-1 | A stored copy that cannot be read then ends in an answer with its reason and not in a download that breaks off. |
| SRF-CONDASKIPPEDSHOWN-1 | Since GAP-51b a record that does not read costs only itself (Q-CONDA-36220). The count and the first reason stand in the log alone. The counterpart of SRF-APKSKIPPEDSHOWN-1. |
| SRF-SPOOLSHAREFIRST-1 | A body that its caller's share then refuses, one short of both for example, has already made read windows give way. The share is asked first. |
| SRF-RELOADIDLE-1 | The page's own count of its calls says sooner when it is done. A measurement comes first: what each render pass would save. Tests only. |
| SRF-ICONFONTSHIFT-1 | Not seen: until the font is there, a sign's name may take another width than the sign. It is looked at on a render first. |
| SRF-HOSTSLABELSPAN-1 | `data-table.ts` counts cells and not columns, so in the narrow form a cell behind one that spans columns gets the name of another column. Rendered and looked at. |
| SRF-RPMKEPTCUT-1 | A file taken from the cache does not go through the hold on indexes again, and a file of an earlier state is answered only by the replica that still keeps it (Q-RPM-99). Since SRF-READINGWAITER-1 the cache knows a file by its name and by the remote members its caller may not fill. It is read again, with the other keys of that format, before anything is built. |
| SRF-REACHKEYSETTINGS-1 | On an endpoint with rules the kept set of digests an image reaches is keyed without the version of the member's settings, so it can outlive a change of a remote's address. It is read again before anything is built. |
| SRF-SPELLEDCLAIM-1 | Today each names an image as it is typed (`H-5203`), so whoever means an official image writes both names. The decision closes `H-5203` or confirms it. |
| SRF-VIRTEXCLUDETERM-1 | What a search may ask of a member's upstream follows the claims, the pin rules and the member's own patterns. A unit test states today's behaviour and turns if the decision goes the other way. |
| SRF-SPELLEDTESTS-1 | A nested repository's pin beside patterns, a prefix pin beside patterns, a local member's own include list beside a claim, a name that cannot be folded, and `Request.Member` for a member that is not known. Unit tests only. |
| SRF-DEBOFFLINEPARSE-1 | A file no list names still queues the job there and waits for it, though the remote then asks nobody. The check of SRF-DEBPARSEASK-1 asks for the remote's availability too. |
| SRF-NESTEDKEYCHAIN-1 | It is read first which kept answer the chain would change. |
| SRF-FIXEDSHAPESYSTEM-1 | `fixedShape` handles the two and not the third. It is read first whether a request of the system reaches it. |
| SRF-SEARCHKINDSHAPE-1 | The decision can be stricter than the rows for a reader by the visibility level. No listing was found that depends on it. |
| SRF-SHADOWLOSTINDEX-1 | Its row stands and its object does not; a download fetches such a document again, the check does not. |
| SRF-SHADOWSTALEINDEX-1 | It reads the copy as it is stored, however old. What it costs an upload to renew it first is weighed before it is built. |
| SRF-CONDASUBDIRS-1 | A measurement comes first: which folders the public channels hold today. A remote that names its channel's folders is SRF-CONDANAMEDSUBDIRS-1. |
| SRF-CONDACHECKCLASSIC-1 | A measurement comes first: what the reading costs an upload today. The check's ten seconds begin before it reads the stored lists, so the reading takes from the time in which it can ask. |
| SRF-SHADOWLATEINDEX-1 | A package that was published before the remote had stored an index, and whose name nobody confirmed, is then shown to who manages the repository. |
| SRF-APKNAMEDDIRS-1 | A measurement comes first: whether a public repository names a package in one architecture's folder alone. |
| SRF-APKDIRSETTING-1 | The field stands in the mirror's settings only, so a remote without a mirror names them through the API alone. Rendered and looked at. Decided with it: who sets the list, which is a holder of `repositories:write-config` in either mode today; and the rule of a restore (`tightened.go`), which follows the setting. |
| SRF-CRANSHADOWBIN-1 | It reads the source packages alone. It is looked at first whether a name can stand in the built packages only. |
| SRF-RENEWEDCOUNT-1 | The entry's count is dropped then. It is read again before anything is built. |
| SRF-SPOOLRESERVE-1 | A fill that cannot be started is passed through, and one that runs out of room on the way is cut. The decision says which of the two each case gets. The help text of the metric for fills without room and a comment of `cache/room.go` say "passed through" for both and are mended with it. |
| SRF-BOUNDVALIDATOR-1 | It is read first whether two repositories can give one validator to two documents of one path. |
| SRF-BASTIONEXTERNALHIT-1 | What is kept there belongs to the remote and the request names the virtual repository (Q-BAS-580), so each read costs a request to the main installation, a kept refusal's too. |
| SRF-BASTIONLABELTESTS-1 | The answer with an address that is handed over, an anonymous `304` on a shared entry, a marking that names a third repository, and a binding that appears or goes. Unit tests only. |
| SRF-CONDALOSTREAD-1 | For the classic index and for the names of a document it answers `upstream_error` without `Retry-After`, though the upstream did nothing wrong. |
| SRF-CLIENTBUILDPANIC-1 | SRF-READINGWAITER-1 did so for the searches and the catalogue's documents. |
| SRF-SHAREDREFERENCE-1 | Its sentence carries the reference of the request that led. The same holds where a format shares the sentence that a local object is missing. |
| SRF-READINGTESTS-1 | The catalogue's test does not show it, and the formats' kit and the host differ on a leading request whose client has gone. Tests only. |
| SRF-PARTFOLLOWS-1 | It waits for SRF-STAGEDPACE-1: only then a client's fetch goes on at a pace no client sets. Until then a part waits at most `proxy.fetch_wait_timeout_seconds` and is then fetched by its own replica. |
| SRF-STAGEDSETTLE-1 | Until it has measured one it assumes a pace, by which a large staged file can be marked at the first look. It is read again before anything is built. |
| SRF-WAITONTESTS-1 | Among them the two counts of the integration case, which are asserted only where the second replica took no lock. |
| SRF-BESIDEWHOLESTAGE-1 | It transfers the file once more. Waiting instead would leave the client without a byte until the file is stored. |
| SRF-BOUNDENDPOLL-1 | A part's own fetch at the end of the wait takes its slot first and then waits for the writer (R-STOR-118). |
| SRF-FLIGHTREADS-1 | The marks of the lock are read with two reads. With it, looked at: a request can wait through several fetches whose first requests are each refused for themselves. |
| SRF-TROUBLESHOOTSPLIT-1 | It stands at its word bound. The sentence that an answer Quader repeats says how long that lasts gave way and comes back with it. |
| SRF-CONDANAMEDSUBDIRS-1 | A first upload is then compared with those. It would end `H-5208`, and it narrows `H-4110`. |
| SRF-APKUNKNOWNTREE-1 | The connection test says that neither default folder exists there, takes the tree's folders and reads the first of them (`H-4036`). |
| SRF-SHADOWABSENTSETTLE-1 | A unit test on the host's fake clock comes first; it shows what the notes of Q-REPO-8170 and Q-REPO-8240 leave to do. |
| SRF-SHADOWSETSVERSION-1 | The check looks once more which lists the remote stores after it has read the names in them (R-REPO-048). It is weighed first whether a list's own version belongs into that comparison. |
| SRF-PUBLISHPATHDOC-1 | `internal/virtual/types.go` says that they are asked for by the path's folder. A format names the sets, and Conda's stand in other folders too (ADR-945). |
| SRF-ITSHARDSHARE-1 | They share a folder, a log and a coverage profile. Tests only. |
| SRF-RENDERTABNAME-1 | Both write `package-version-nuget-details`, so one picture replaces the other. Tests only. |
| SRF-SETCREATEERROR-1 | GAP-80 gave the form more room (`repository-set-create.scss`), and no picture shows its error state. Rendered and looked at. |
| SRF-COPYSHADOWPATH-1 | Conda is the first format that takes a copy and keeps its indexes beside its packages (GAP-60a, with chain 64), and a copy hands the check the first path it writes. What is left: the check is handed the first file the target's format reads as a package's, and a copy's job keeps a refused name refused for its attempt, as a restore's does (Q-STOR-8300). |
| SRF-REPLAYSETTINGLAST-1 | Today it compares with each of them (Q-REPO-61150), so a repository an administrator has set right can be closed again. |
| SRF-MIRRORNOLIST-1 | Where the first list was set after the backup, the restored Alpine mirror keeps its exactly named packages from every stored list until the folders are set again. The replay reports the list and leaves the remote open (Q-REPO-8300). |
| SRF-RESTOREJOBTESTS-1 | Not held by a test: the units a job restores one by one after a batch failed, and a kept answer that was undetermined. The subtest of a refused platform of Conda decides by the clock whether the runner was stalled. Tests only. |
| SRF-CONDADEPENDSCHECK-1 | GAP-95 checks what four members of a record hold (Q-CONDA-60790), and `depends` is not among them. The same check refuses none of the records that page names. A copy asks the same check (Q-CONDA-60770). |
| SRF-RENDITIONSHARE-1 | Ten formats keep documents in one cache, within `cache.rendition_bytes`, and what is kept for a caller's read set lies there too. A matter of cost alone. With SRF-RENDITIONWEIGHT-1 and SRF-RENDITIONMIDDLE-1. |
| SRF-CONDAFILTERREV-1 | The filter of a local repository, and of a virtual's local member, is listed before the rows it filters and at no stated revision. When a commit comes in between, the index is sent with the filter listed before. It is weighed whether both are held to one revision. |
| SRF-CONDAREQUESTETAG-1 | On a local repository and a remote it also holds the repository's revision or the digest of the stored index, so it moves where the bytes do not. A virtual repository's shard index has the plain hash (Q-CONDA-60750). |
| SRF-CONDASUBDIR404-1 | Today it is decided on every name the members list for that folder. |
| SRF-CONDAMERGEPACE-1 | The build has `conda.virtual_index_interval`. A merge at a request is made after each change of a member, once for each read set and replica, and the memory it holds is charged to no holder, so the share of one holder does not bound it. |
| SRF-CONDAMERGETESTS-1 | Not held by a test: a request's merge that fails while an older build is stored, and a member of which the caller reads nothing. Tests only. |
| SRF-CONDACOPYMARK-1 | A copy out of a remote keeps the mark (Q-CONDA-41). Its tooltip speaks of the upstream's index, and the copy dialog says nothing of it. Texts of the UI, rendered and looked at. |
| SRF-CONDACOPYSHARDS-1 | It writes the list of the name in each folder once for each version, and holds the target's revision row meanwhile (H-4100). A list that was replaced within the copy stays stored for seven days, as every replaced one does (Q-CONDA-36). |
| SRF-CONDACOPYREADS-1 | The check of an upload reads each copied record with a statement of its own. Beside SRF-COPYBATCH-1, which has the same for the platform's part. |
| SRF-CONDACOPYORDER-1 | It takes the package rows of its later names after the revision row, as H-4100 says; the database can then end the copy or an upload beside it, and Quader runs the ended one again. Taken first, and in one order, neither is ended. |
| SRF-CHARGENOWSHED-1 | The refusal is `503 server_busy` like the others, and the metric of the requests turned away does not count it. |
| SRF-COPYALLHELD-1 | It has no sentence of its own for that case. Rendered and looked at. |
| SRF-COPIERLIST-1 | The line "Built" of Q-STOR-741 names the first of them alone; the generated list of `docs/developer/format-capabilities.md` has them all. |
| SRF-VALIDATORRULE-1 | NuGet's does not (Q-NUGET-87). Conda's, CRAN's and RubyGems' do, which costs such a caller one download more. |
| SRF-CRANWAITERBUSY-1 | When the memory guard refuses the request that renders a list, those that wait for it get the same refusal. SRF-READINGWAITER-1 has mended it for the refusals that are meant for one caller. |
| SRF-GEMREMOTEFILTER-1 | Only the format contract's kit reaches it (`remoteFilter` in `internal/formats/rubygems/handlers_remote.go`). |
| SRF-GEMMEMBERTESTS-1 | Not held by a test: a member whose lifecycle is not active, a member that joins and is appended, and a build that fails after a member left. No page says that every caller stays filtered, and the files of the full index stay `404`, for as long as that build fails. |
| SRF-SHADOWCONFIGBATCH-1 | Today the format is asked name by name, within the time the change has. One question for many names changes the format contract. |
| SRF-SHADOWCHECKAUDIT-1 | A fetch that the check of a configuration change asks for is recorded as the mirror's own, and nothing in the record names the change. |
| SRF-SHADOWOLDEVIDENCE-1 | Decided on 2026-12-29. After such a change the check first reads what was stored from the upstream before. Another upstream address drops the stored indexes of the six formats that read an upstream's names from an index, and a fetch that was sent to the address before stores nothing. No migration, no screen. In work. |
| SRF-SHADOWADDRESSUPSTREAM-1 | Today they ask nothing. Their confirmation holds for the address it was given for, as that of SRF-SHADOWADDRESSCHANGE-1 does. |
| SRF-SHADOWBATCHROUNDS-1 | When three entries of one batch need a confirmation, the third is never asked about. |
| SRF-SHADOWDECIDED-1 | A name confirmed once would not be asked about again. A feature: whether it is built is decided by the [decision pipeline](../decision-pipeline.md). |
| SRF-LIMITNOTESLANG-1 | The migrations store them in English, so they read English in the German UI. |
| SRF-RENDERPASSSIGNIN-1 | A pass over every screen runs on one sign-in. A screen that asks for a fresh one is answered `401` when it comes late in the pass, and renders when it is taken alone. Test tooling alone. |
| SRF-SHADOWBATCHFIRSTPASS-1 | A batch that a later entry refuses has asked for the entry before it by then, and stored the lists it found. A first pass over the refusals that need no question would come before the asking, and no confirmation would be asked for in front of a refused entry. |
| SRF-BLOCKEDUNKNOWNKEY-1 | Its details say so, though no key has checked it. A text of the UI, rendered and looked at. |
| SRF-BADGEENDDATE-1 | A kept status badge and a Bastion's catalogue say it from their next hourly run (Q-SIG-8370), and the manual says so of the badge. It is weighed first whether it has to be sooner. |
| SRF-SHADOWSERVEDNOBODY-1 | They speak of names other members answer for than today, which fits neither a virtual repository that was switched off, which answered nobody, nor a new upstream address, for which the dialog's title, its first sentence and its button have no words of their own. Texts of the error catalogue and of the UI, rendered and looked at. Not beside SRF-SHADOWCHECKWORDS-1, which changes another text of the same check. |
| SRF-SHADOWFILLDISABLED-1 | Decided on 2026-12-29. The index is read by a job, and a job may not fetch for a disabled remote, so each try says that the names were not checked in time. The change that enables the remote lets the job run for the stored configuration, for a bounded time. One table that no backup holds. |
| SRF-DELETELATEOWNER-1 | Decided on 2026-12-29. The rows are inert. They are cleared after the repository's row is gone, when every write into the repository has ended. Built, waiting. |
| SRF-OWNERADDLATE-1 | Decided on 2026-12-29. Adding an owner and removing one hold the repository's row first, by the hold a write takes, and answer as where there is no ownership when the row is gone. A comment that names the former lock goes with it. |
| SRF-BATCHLOCKORDER-1 | Decided on 2026-12-29. One pass over the entries takes the locks in id order. An update of a local RPM or Debian repository stays outside it and takes its row in its turn. An entry takes no lock the pass did not take; where a change beside it moved what it needs, the batch is run again, three times at most, and then answers 503 with nothing stored. |
| SRF-TRUSTROOTRESTORE-1 | Decided on 2026-12-29. A refresh that takes something away is journaled, and the replay holds the restored root out of use until a refresh has succeeded or a release ships that state. A migration of two columns and one line on a page of the admin area. Built, waiting. |
| SRF-TRUSTFLOORRESTORE-1 | Decided on 2026-12-29. The backup's version numbers come back with it. After a restore a refresh ends the hold only where what it leaves in use has reached the held state, and an entry of the journal that is older than the last successful refresh is already in effect. Not beside SRF-TRUSTRELEASEEVENT-1 or SRF-TRUSTREFRESHRETRY-1. |
| SRF-TRUSTREFRESHRETRY-1 | It waits for its next slot today. Whether a root that is held out of use is refreshed on the job's own backoff is settled first, also where the backup itself held it so. With it: the page says that the refresh is switched off. |
| SRF-ANCHORDECLAREDTEST-1 | The road from the Helm values to the store has no test of its own. |
| SRF-ANCHORREPLAYSCOPE-1 | It names the anchor by its key alone, and two projects can use one key. Beside SRF-ANCHORLINE-1, which shortens the same line. |
| SRF-ANCHORSIZEFORM-1 | The check at the save and the database's own may measure two forms of the same material. To read first. |
| SRF-SHADOWCREATEDREMOTE-1 | It runs three times today, asks the other remote members twice, and lists the new remote's names without the sentence that says what to do. The create marks the remote, and the check does not look for its answers. |
| SRF-SHADOWTWOCHANGES-1 | Each is checked without the other today, as the change of a member takes its own row alone. Read again first; the order of the locks decides. |
| SRF-SHADOWCONFIRMCHANGE-1 | With that package a confirmation of a new address holds for the repository's name and this address, also for a repository created later under the same two. One that was given for another kind of change covers the names, whichever change lists them. Whether it has to be narrower is settled first. |
| SRF-ADDRREVALIDATE-1 | After another upstream address, a format that has no index of its names revalidates its stored documents, and a fetch that outlasts the change counts as current. Older. |
| SRF-SHADOWCREDEVIDENCE-1 | It needs a way to tell a credential that changed from one that was written again. |
| SRF-SHADOWINDEXAGE-1 | A stored index answers however old it is. Whether a change of the configuration renews an expired one within the check's time is settled first. |
| SRF-SHADOWFILLOUTCOME-1 | It says that the names were not checked in time, also where the upstream refused or the index could not be read. A UI change. |
| SRF-PASSROWHELD-1 | A run keeps the patterns and limits it started with, and a pass keeps its cursor and the names it had read. Whether a changed address ends a pass at every step, and what it has to clear, is settled first. With no pass in progress, the next incremental pass begins at the place the last one had reached at the former address. Ends H-5217. |
| SRF-SEALDESTINATION-1 | Its encryption would carry the host, so that it opens for no other. To weigh; not urgent since SRF-CLIENTCREDVERSION-1. |
| SRF-FLIGHTFOLLOWERBUSY-1 | It answers 503 once, though it holds the stored version itself. |
| SRF-CREDTIMESREAD-1 | Older. To read first. |
| SRF-ADDRESSFORMKEPT-1 | Looked at first, since the dialog of that package tells the administrator to do these steps one after the other. |
| SRF-FILLUPSTREAMMOVED-1 | Ends H-5218. |
| SRF-RETIRELATEFILL-1 | Read, not confirmed. SRF-FILLUPSTREAMMOVED-1 may carry what comes of it. |
| SRF-QUEUEBUSYWORDS-1 | It records `database_timeout` for the same wait, and the sentence for a writer says that the change could not be made. |
| SRF-DEBSTEPSETTINGS-1 | The upload shares the lock of the settings in its pre-commit step before it adds a suite. Whether RPM's folder depth can follow is read in the same row. |
| SRF-DEBSUITECOUNT-1 | Older. With SRF-DEBSTEPSETTINGS-1, which changes the same functions. |
| SRF-SAVEGATETESTS-1 | Three cases of the area `repository`, under two seconds together. |
| SRF-SHAREHOLDERS-1 | Five transactions still hold the repository's row in a mode a save waits for. Whether each needs it is settled first. Beside SRF-LOCKWAITREST-1, which words such waits. |
| SRF-IMAGESCOPEREAD-1 | Or H-5213 says that it does not. Older. |
| SRF-EXPOSURELATERULE-1 | The rule goes with the repository, and the audit log misses the event of its deletion, with its entry of the journal. Older. |
| SRF-UPSTREAMKEYSRECHECK-1 | Decided on 2026-12-29. The signatures of that remote that found no key or did not match are due again, and the write of a verdict shares the lock of the settings. It replaces a sentence of Q-SIG-515 and narrows H-4580. No migration, no screen. Not beside SRF-SHADOWOLDEVIDENCE-1. |
| SRF-EXAMINEDRETENTIONREAD-1 | It decides by what the run read at its start. |
| SRF-OCIRETENTIONFIRSTSET-1 | The setting has no row until it is set for the first time, so there is nothing to lock. Ends H-5221. |
| SRF-PURGEUNRETIRE-1 | To read first. |
| SRF-SWITCHONRETIRED-1 | It reads it before the lock today. |
| SRF-ADDRESSDECLAREDACCOUNT-1 | It reads it before the lock today. |
| SRF-ATTACHKEYSRECHECK-1 | It keeps the verdict of the first remote today. |
| SRF-STOREDKEYSRECHECK-1 | To read first. |
| SRF-BASTIONSCRIPTLABEL-1 | It shows those of the one package file it holds, and does not name it where the version has several. A UI change. |
| SRF-BASTIONSCRIPTTEXT-1 | The catalogue rewrites addresses to its own, in the text of a script too. Whether the text is left out of that is settled first. |
| SRF-SCRIPTSREADTESTS-1 | It decides as the read of the version does. With it: the bound of `file` in the API description is applied by the handler too, and scripts that did not fit a Bastion's document are named as such in its state. |
| SRF-CIRUNNUMBERS-1 | Two files of `test/e2e/typeahead` and a passage of `docs/developer/e2e.md`. Older. |
| SRF-RPMHEADERREAL-1 | Decided on 2026-12-29. An entry that repeats another of the same type, count and data is read once; one that differs stays refused. A script's text has the bound of the header and none of its own, and a page names one that is too long to be shown. Today an upload of such a package is refused as `rpm_malformed`. Not beside SRF-RPMSCRIPTFLAGS-1. |
| SRF-RPMSCRIPTFLAGS-1 | The header marks such a script, and the reader does not read the mark. |
| SRF-RPMVERSIONFILES-1 | It grows with the number of the version's files. To read first. |
| SRF-DEBFORGETORDER-1 | To read first. |
| SRF-WRITEHOLDSREPO-1 | Today the upload of a Debian file and the removal of its repository take two rows in opposite orders; PostgreSQL ends such a cycle, and the write is run again. With it: the repository a write holds and the one its ownership names are read from two sources and not compared, which is read first. Older. |
| SRF-RULESCHANGEVERSION-1 | Such a change names no version of the configuration, so a build of the stored version is refused too: a download can answer 503 once, and a run reads again. The event could carry the version. |
| SRF-TRUSTRELEASEEVENT-1 | The event is written with its entry of the journal, and a Bastion's feed carries it. Not beside SRF-TRUSTFLOORRESTORE-1 or SRF-TRUSTREFRESHRETRY-1. |
| SRF-REPLAYEVENTTABLE-1 | It has no rows for the events beside those of the trust anchors and the public roots. Documentation. |
| SRF-SCANNERFIXEDSTORED-1 | Every update plans a write for it that changes nothing, takes its row and logs its key as written. |
| SRF-SINGLEPATHREADLOCK-1 | Beyond SRF-SWITCHONRETIRED-1 and SRF-ADDRESSDECLAREDACCOUNT-1: the level, the clients, the account, and the address of a key the configuration does not declare. |
| SRF-OCISETTINGWAITWORDS-1 | It can wait for one removal, and where the wait runs out it answers as a slow database does, not with the words of a change in progress. |

Left as they are: the avatar removal without the role-holder guard (cosmetic, SR-001's builder); the links and memberships of
the local administrator from before the fix, which have no effect any more; the NuGet symbol packages indexed before GAP-93,
which a reindex does not hold against the new rule; what H-3060 keeps (SRF-MALWARE-1); a decision on one version of a package
that the format host takes for its other versions (Q-ARCH-1580, SRF-HOST-1); the outgoing text that a forwarded npm audit holds
beside the body (H-301, SRF-NPM-1); the commit of a remote's Composer archive, which reads its document uncharged (H-4929,
SRF-COMPOSER-1); the event `signature.download_by_writer`, which a copy by the writer's pass does not write, since
`artifact.copied` is its trace (Q-STOR-865, SRF-COPY-1); a virtual RPM repository that lists a member's path above 1,024 bytes,
which no request can fetch (older than SRF-RPMMETA-1); the up to 12 MiB that one object's upload addresses take while they are
written (SRF-LFS-1); `limits.maxMetadataBytes` without a field in the UI, an expert's setting that the refusal's sentence sends
to the API (SRF-PROXY-1); the length bound of an apk index's `pkgname-spec`, 1,024 bytes, without a bound key (SRF-APKSPEC-1); a
changed host key of an SSH host that is already pinned, which does not ask for the SSH key again: whoever uses it gets
signatures, not the key (read, not tested; `newKnownHost` of `internal/repository/delegated.go`; SRF-KEEP-1); the new tab that
⌘-click opens on Connect, which ends at "connect failed" in WebKit, because the browser sends no origin mark there (Q-AUTH-702,
SRL-CONNECT-1; a button instead of the link would change it); three points of SRL-CLILOGIN-1: a removed identity provider ends
its sessions and leaves approved logins, as it leaves the user's tokens, a SCIM call that renames and deactivates at once could
meet a poll in a deadlock, which the database layer retries, and ending a session by an unknown id answers 404 and still ends
the caller's own approved logins; New user at a public issuer with a mapped e-mail claim, which accepts an address without a
subject although only the subject can link that account, so the person gets `pending_link_unverified` (SRL-OIDCEMAIL-1; if
wanted, `422 subject_or_email_required` at the create); a small Ansible collection that is mostly one large file of zeros, which
stays refused (H-851, SRF-ANSBOUNDS-1); a Zstandard stream whose content reaches back more than 128 MiB, which the malware
scanner does not read (H-5000, SRF-CONDAWINDOW-1); a channel's word on the channels it builds on, which no client gets from
Quader (H-5001, SRF-CONDARELATIONS-1); RPM metadata compressed as `.lzma`, which a remote refuses (Q-RPM-215, SRF-RPMZCK-1); a
listing, bounded in rows only at 100,000 (`scanLimit` of `internal/items/children.go`), so that a latest-version lookup reads at
worst a hundred times that (derived, not run; SRL-SLOWREADS-1); an artifact pushed under an image's configuration type with a
configuration that names no layers, which is held as unreadable (Q-OCI-367 is the place to change that, SRF-EROFS-2); a refused
file that each replica fetches again after five minutes (H-5013, SRF-REFETCH-1); a padded archive that Quader takes and Hex's
own client does not, which its publish tool never writes (Q-ARCH-1601, SRF-REALPKG-1); a channel's detectors, which an index
Quader writes does not hold (H-5021, SRF-CONDADETECT-1); a path glob within the bound that can still reach the statement timeout
(H-5027, SRL-GLOB-1; if it matters, a shorter byte limit is measured first); the links left out of a Terraform module's archive,
which stand in the log and not on the version's page (H-5023, SRF-TFSYMLINK-1); entries of the trash can that a waiting restore
leaves out without a message, when its caller has lost sight of their repository meanwhile (Q-STOR-868, SRL-FILEJOBS-1); more
than 100 projects with full cleanup queues, which can fill the places of a dispatch until their runs drain (SRL-CLEANQUEUE-1);
an Open VSX extension whose ID holds a `$`, which gets `422` for the snippets of three clients until a real ID needs it (none
listed has one, Q-API-634, SRL-SNIPPET-1); a file really named with the token's placeholder, which still reaches a generic
snippet through `path` (SRL-SNIPPET-1); a valid token presented as a password where passwords are switched off, which counts one
failed sign-in per token and period at a Bastion (H-5046, SRF-BASTIONCOUNT-1); a public file whose escaped path is above 4 KiB,
which has no page on a Bastion and is downloaded through it (H-5048, SRF-LONGPATH-2); requests with one rejected token that are
under way at a Bastion while its feed is reset, each of which still counts (Q-BAS-605, SRF-BASTIONREPEAT-1); what a turn of the
assistant holds in memory, which is bounded and not charged to the replica's memory guard (H-5047, SRF-AGENTEVENT-1); a gate
that serves verified artifacts only, which refuses every gem signed over SHA-1, some without a newer release (H-5041,
SRF-GEMSHA1-1); a gem's kept verdict, which changes only when its signature is checked again (SRF-GEMSHA1-1); a small Dart
package with a large file of zeros among its first files, which stays refused (H-5026; SRF-RATIOSLACK-1 measures it); a name
first published into a repository that already holds 10,000 automatic claims, which is not claimed (H-5045, SRL-AUTOCLAIM-1); a
property key in letters of another script that look like one of Quader's (H-5044, SRL-FILEDETAIL-1); the first login of a user
who never signed in, which stays with whoever may manage identities (H-2881, SRL-IDLINK-1); a blob already on a backup's target
whose store reports no checksum, which is taken by its size (H-558, SRL-BAKTABLE-1); the Helm push plugin and four charts of the
dev profile without a digest of the repository's own (H-5035, SRL-PINS-1); a CI mapping saved with a template that is refused
now, which is not converted (Q-CI-200, SRL-CITEMPLATE-1); a CI issuer deleted and created again, which has forgotten the ID
tokens it exchanged (H-5037, SRI-CIREPLAY-1); a verified address whose international domain is written in another letter case or
in its `xn--` form, which does not claim the account that waits for it (Q-AUTH-900, SRI-PENDINGLINK-1); a base URL that ends in
a bare `#`, which the start takes and which is harmless as read (`checkOrigin` of `internal/config/server.go`, SRI-SHELLTEXT-1);
a mounted secret, which is bound to its domain and not to a port (H-5034, SRL-SECRETREF-1); an import task read through a
virtual repository by who knows its random id (H-5060, SRL-ANSSIG-1); rules of the download limits created at the same moment,
which can pass a project's bound of 1,000 by a few (Q-LIM-661, SRL-LIMITRULES-1); the bounds of a Go remote's fetch beside those
of the zip, 30 seconds for the read and about five minutes in which a refused fetch is remembered (SRF-ENTRIES-3); a small shard
that makes a replica write a file of the largest size, by a holder of `deploy` (H-5017, SRL-HFBOUNDS-1); upload sessions started
at the same moment, which can pass a caller's bound by a few (Q-STOR-1420, SRL-UPLOADSESS-1); a commit's listing of a Hugging
Face model, which names a file the reader's grant excludes (H-5061, SRI-HFCOMMIT-1); the usage buffer, which can hold up to
twice its bound while a flush runs (Q-LIM-780, SRL-STORE-1); a token of the SCIM connector issued before SRL-SCIM-1, which keeps
its reach until it is issued again (Q-AUTH-1360); a group the identity provider fills, which marks a role holder external and
asks nobody (H-5030, SRL-GROUPGUARD-1); a stored answer a narrower token of the same person can read under a known key (H-5052,
SRI-IDEMPOTENCY-1); a credential's pattern below a public suffix of two labels, which passes as below one domain (Q-REPO-1401,
SRL-CREDHOST-1); a timestamp of a NuGet signature without the content-type attribute, which stays accepted (Q-SIG-1252,
SRI-SIGREAD-1); the lists inside one entry of a VS Code extension's page, which are not counted (Q-VSX-780, SRL-VSXPAGE-1);
service accounts created at the same moment, or brought along by a repository that moves, which can pass a project's bound
(Q-AUTH-2030), and the links of a repository, which have none (SRI-ACCOUNTS-1); a version copied out of an npm, Cargo or
Composer remote, which keeps the facts its upstream stated (H-5049, SRL-COPYMARK-1, SRL-COPYREAD-1); a release past a gate and a
finding's triage, which ask for no recent sign-in (H-5050, SRL-RECENTSET-1); a changed row of the shared asset store, which can
reach a page of the other release during a rolling upgrade (H-543, SRL-CSP-1); a private key pasted into another field without
its first and last line, which the draft store does not recognise (SRL-RECENTTRUST-1); the RSA key that signs an Alpine
repository's v3 index, and a file whose upstream names only a SHA-1 (H-5062, H-5063, SRI-DOCUMENT-1); a download that leaves out
the first byte or is cut, which writes no download event (H-5064, SRI-DOCUMENT-1); a Debian file with a rule on versions, whose
name does not carry its version and which still tells whether it is stored (H-5065, SRI-RESOLUTION-1); the cursors of the usage
lists and of the upstream catalogue, which are not sealed and name nothing hidden (Q-API-2110, SRL-CURSOR-1); a traversal of a
list that is under way when an encryption key is removed, which starts again (Q-API-2110); a version of the public Sigstore
root's metadata after some of a role's keys were replaced, which the snapshot's signature alone holds until the next refresh
(H-5089, SRF-ROOTTUF-1); the value of an old property whose key could not be written today, which can be removed and not changed
or searched for (Q-STOR-872, SRF-OLDKEY-1); a stored signing identity with an RSA key, which stays listed and signs nothing
until it is replaced (Q-SIG-2201, SRL-SIGNKEY-1); a receipt signed before SRL-ORIGIN-1, which names the uploader until it is
made again (Q-SIG-2248); a version copied out of an npm remote, whose upstream's publisher an outside caller is not told
(Q-NPM-1831, SRL-ORIGIN-2); the request of an accepted unsigned restore to the stores its backup names, which is named and still
sent (Q-BAK-1971, SRF-BAK-2); a download from Hugging Face that is refused, and can be asked for again, because the cleanup of
unused documents removed its commit's list of files while it ran (Q-HF-2440, SRF-HFLISTING-1); the names in the data part of an
Alpine package, which is held to its signed checksum and whose names nothing reads (H-5091, SRF-APKDIGEST-1); a credential that
somebody types into a name, a path or an address, which stands in the journal as in the database until it is revoked (H-5096,
SRF-JOURNALSCRUBNAME-1); a remote without a pace, which takes no part in the turns of its upstream's host (H-5094,
SRF-UPSTREAMPACE-1); the uploads of a registry's blobs, which no figure of their own counts (H-5099, GAP-50); the index of an
Alpine upstream, which a remote passes on as it is signed, so it can name a package that answers `404` (Q-APK-8170, GAP-51a);
the signing keys of the formats Terraform and Ollama, which their stores make inside a transaction, since such a key is cheap to
make (read, SRF-KEYGENLOCK-1).

Seven gaps stood in this paragraph until the triage of 2026-12-26 gave each [a
package](gaps-plan.md#the-30-headings-triaged-on-2026-12-26): H-4871, H-4969, H-5033, H-5010, H-4955, H-5015 and the list of
H-5025.

Seen with chains 32 to 50 and with the decisions of those days, not checked further and in no row yet:

- a handler's error that ends a replay, which does not pass the scrubbed output (not traced; SRF-JOURNALSCRUBNAME-1);
- `IsAttachment`, which never looks at the bytes of a configuration; the types of its layers bound it (read;
  SRF-EXEMPTCONFIG-1);
- the model check reads a joblib file twice and opens its dictionary each time, one after the other, and the chart counts what
  is live at once (SRF-MODELHEAVYCOUNT-1);
- the chart does not count the memory of the image scanning in a worker, which the manual says (SRF-MODELHEAVYCOUNT-1);
- `proxy.catalogue.requests_per_minute`, which still counts with the older estimate of a window (SRF-UPSTREAMPACE-1);
- the pace of a preset, which reaches the remotes of its own format alone, while a preset's terms bind every format on that
  host; the generated table of presets in `format-capabilities.md`, which shows no pace; and a page of a NuGet v2 search, which
  may ask the upstream up to eight times (SRF-UPSTREAMPACE-1);
- an image above the scan's size bound, which is downloaded once before any scanner judges it (H-814), and the store of the
  counted requests, which can stay one request high after a charge is given back (SRF-MISSINGDATAPROBE-1);
- the endpoint API and the admin page, which leave out `auth.client_certificates` and the client CA; no alert reads
  `quader_tls_reload_errors_total`; that is another alert than SRF-TLSALERT-1's; `tlsfiles` reads certificate pairs and CA
  bundles without a bound (read; GAP-39's decision and its builder);
- a Maven remote's group document, whose plugin prefixes are not held to the claims; a mirror pass, which does not fetch the
  archetype catalogue; `package_versions`, which has no index for a question over the attributes of a whole repository (read;
  GAP-73a's decision);
- the burst of the class of publishes, which was argued from the pushes of a registry that no longer count in it (GAP-50);
- under `verify-if-available`, a stored Go module that is served when the log of the checksum database does not verify, by the
  rule that stands (GAP-18b);
- after a cleanup of the cache removed a folder's `repomd.xml`, a client that kept its own copy gets a `404` for a file without
  a digest in its name until it asks for `repomd.xml` again; what an RPM remote stored below `repodata/` before 2026-12-26 is
  served until its period ends (SRF-RPMREPODATA-1);
- a version with a read and an unread gem file, which takes its Ruby from the read one; a line of an upstream's `info` that the
  database refuses, which still fails the commit of a read gem and goes to the bundle ROWTEXT (SRF-GEMUNREAD-1);
- the time between the check of an RPM and its commit, in which a finished parse can store another version than the one
  compared, an accepted limit of Q-RPM-9830; and `HEAD` on an Alpine package whose origin is not known yet, accepted too
  (GAP-21c);
- a download that is queued ahead, which keeps the version as it was typed, so two spellings can open two rows (not tested;
  SRF-PUBCANON-1);
- how pub.dev's own reader reads a pubspec, which was not compared (SRF-PUBYAML-1);
- a `HEAD` of a stored path that has become a name at the upstream, which may start a background download that ends as moved
  (read; GAP-14);
- a program of the web packages that is missing: `npx --no` still sends the registry one request for its metadata before it
  fails (SRF-RENDERSNPMCI-1);
- `TestSignals` of `internal/cluster`, a test of times (R-ARCH-018), which failed once in a whole run of GAP-98's builder beside
  other work and was green in five repeats; the load of the host is the likely cause, not diagnosed;
- the row "Commit tags" under a table that still shows "Load more", which only a unit test covers (SRF-COMMITTAGORDER-1);
- whether `oras login`, `kit login` and `modctl login` work at a Bastion, which was not traced; the manual's table leaves them
  out (SRF-BASTIONLOGIN-1);
- the main installation's own caches for the two answers SRF-WHOAMISHARED-1 changed, which were read and not tested;
- an identity as a trust anchor, which knows fewer pairs of a key and a hash than the check of the signature, as the
  specification says (SRF-SIGSTOREP384-1);
- the origins of OpenWrt's packages, which are paths, so a marked package of OpenWrt has none; no advisory source reads them
  today (SRF-APKFILLINFO-1);
- the time the lookup of a collection's holders takes in the database of a large installation (not measured; GAP-99);
- the order in which a client asks for the parts of a file, which was read and not run with one (SRF-RANGEWAIT-1);
- the column of the archetypes, whose way through a backup and a restore has no assertion of its own (GAP-73a);
- the order of the locks when a removal meets a cleanup of the cache, which was read and not run (SRF-ANSIBLELEFTOVER-1);
- the second read of the marked files on a running installation, which no run has shown; from the task to the filled version it
  was run for npm only, for the other six formats check 39 compares the hooks (SRF-REREAD-1);
- an interrupted run of the task `describe`, which goes on from its checkpoint, so that entries before it wait for the next
  daily run; it was so before (SRF-REREAD-1);
- a deployment of a Bastion in a network its registration does not list: it is not counted and takes the full figures beside the
  others; the card warns and the manual says to list every network (GAP-7);
- the first read of the feed after a Bastion's start, which still names a time by the Bastion's own clock (GAP-7);
- a signature of a CRAN package that was stored as verified before GAP-36: it is not checked again for files it leaves out;
- a real R client against what GAP-36 changed, which was not run;
- a real editor and the end-to-end set `vsx` against what GAP-35 changed, which were not run; whether the public registry of VS
  Code extensions will change its key, which nobody can read from a sample;
- a real apt client against the files GAP-74 keeps and against what SRF-DEBNAMEFORM-1 changed, which was not run; that every
  public archive measured on 2026-12-24 keeps working is derived and not run;
- a version that a Debian remote listed without its file before SRF-DEBNAMEFORM-1, which stays listed on a running installation;
- the route for a remote's package files below `dists/`, which is not declared as one whose client checks the digest
  (R-STOR-071), until the case with a real apt that the page names exists (SRF-DEBNAMEFORM-1);
- a Bastion's handover of a download after a failover, which asks Quader when the store does not have the file (read; GAP-12);
- the signed link, the download link, the hold and a deploy by checksum, which go through the same check as Go's files address
  (read; SRF-GOFILESGATE-1);
- a real image with a toolchain inside, which was not run through the malware check, and the two files added to the end-to-end
  set `vuln`, whose fixtures ran against the scanner in a container (SRF-SCANBROKENINNER-1);
- the count in report mode after the stored file is known, and the retry after a deadlock, which were read only
  (SRF-RPMEPOCHCACHED-1);
- a real `terraform` or `tofu`, which ran for no login; what `init` prints when only the login is offered; and whether a browser
  sends an ended session's cookie in every case (SRF-TFLOGINSTALE-1);
- the matching of Debian, Alpine and RPM by keys for a copied version, which uses the same scope (read), and a cached mark,
  which can be a minute old after it ends (SRF-COPYFINDINGS-1);
- an R package for Windows and a Composer archive as a code host serves it, which were not run through the zip reader's new
  rules (SRF-ZIPDESCRIPTOR-1);
- npm and Ansible Galaxy behind a virtual repository whose member fails to check a stored file, which were read only
  (SRF-VIRTUALCACHE502-1);
- a real Valkey that fails at exactly the flush that sets a block, which a unit test's store stood for (SRF-BLOCKMARKERLOST-1);
- a real Debian archive and a real apt client, which ran for no expired release (SRF-DEBVALIDUNTIL-1);
- the charge of the archives Conan fetches on the way of a large copy (read; GAP-6);
- a large copy on a worker of its own out of a source with a signature gate, and what Conan fetches there, which were read only
  (SRF-WORKERCOPYHOST-1);
- a real Alpine client, and the ten seconds after a change of an Alpine remote's keys with two replicas, which are derived
  (GAP-15);
- the note of a copied Go version in an installation that uses two checksum databases (read; SRF-GOCOPYLOOKUP-1);
- what real clients do at a `503` with `Retry-After`, a large copy that runs as a job, and the Bastion's own spool
  (SRF-ARRIVINGHOLD-1);
- a real identity provider at an endpoint that serves the user sync alone (GAP-33);
- a real rollout that removes a login provider, and a hardware key whose counter does not grow (GAP-9);
- whether the replicas' login may delete a version of an object, which the development stack's object store cannot tell apart
  (GAP-38, Q-BAK-8520);
- a fuzz run in which only some of the workers stand still, which the nightly job does not see (GAP-65);
- a restore of a NuGet version that was unlisted after the backup, seen with the new code and not failing with the old (GAP-3);
- each format's own client at the first answer of a spooled file, which now has the headers of an arriving file's answer
  (SRF-FIRSTCLIENTPACE-1);
- a real S3, Google or Git host with a source key and its list, for which local stand-ins stood (GAP-17);
- a real DDUF file, and a zip split between the model check and ClamAV through the whole stack, whose parts were tested apart
  (GAP-27);
- a copy of a PyPI release past an open circuit or an upstream's server error through the whole path, and on a replica of the
  role `api` alone; and that a refused copy writes no `artifact.copied`, which was read only (SRF-PYPICOPYSIDE-1);
- a real `gem` client against the yank of one platform, the public index host itself, and the documentation's screenshots
  (GAP-61);
- how the clients of the formats answer the refusal of a caller's part, and many image pulls of one anonymous address at once
  (SRF-FETCHSLOTSHARE-1);
- a sync whose worker is really killed, for which the test writes the dead worker's job into the database, and the live advisory
  feed (GAP-29);
- `dotnet` and `dart` against the changed answers (GAP-19);
- the wait of a cut answer for the end of its fetch beside a slow coordination store or database, which was read only
  (SRF-CUTREJOIN-1);
- whether loading a signature set needs the scanner's temporary volume, and a full disk of a scanner on a cluster (GAP-16);
- a real `gem` or Bundler against the index that is built at once: the end-to-end set changed in its comments alone (GAP-59);
- the end-to-end case of the image scanner with the longer version of the analyser, which was compiled and not run (GAP-30);
- an endpoint whose slots one caller's transfers fill, on a cluster with more than one replica (GAP-46);
- a mirror pass that the minute's dispatch starts before the test asks for it: no pass of the branch run was one
  (SRF-NPMHARESETORDER-1);
- real RPM, Alpine and Debian upstreams with a level that fails (GAP-44);
- a cluster that restarts a replica which has run out of memory room, and the connections of the load runs under the smaller
  cap, which the nightly shows (GAP-45);
- the time a Bastion takes to drop a link whose creator lost access, which follows from the interval of the feed and was not
  measured (GAP-34);
- a Bastion process that is really killed: the test moves the clock and leaves the marker behind by itself (GAP-5);
- the task `describe` for the charts of an OCI repository after a restore, and the order of the locks between a push and the job
  `oci-describe`, which were read only (GAP-68);
- a real Conan client against the sweep of unfinished uploads, the copy with `metadata/` files and the rule over recipe
  revisions (GAP-58);
- slow readers of the catalogue on a real cluster under load (SRF-CATSLOW-1);
- the changed waits of the areas `proxy` and `debvirtual` on the runners of CI, which the push run shows (SRF-TESTWAITS-1);
- a real Bastion with large documentation. Accepted with the package: the old index stays in memory while the new one is built,
  and the times of the signature checks and of the documentation's build still follow the package's last render; no page of a
  Bastion shows either (GAP-42);
- the public registries of Cargo and Composer against the facts read at the fill (GAP-75);
- a real APT client, and a whole backup and restore with the floor (GAP-2);
- the answers of a conda read that ran out of time over HTTP, which were shown at the level of the functions
  (SRF-READERDEADLINE-1);
- a real client, and a real archive of a role of its own that names its entry points: the test's archive is made (GAP-100).

What the landed builders leave to packages still in the queue; each goes into that package's brief:

- **A package that prints in a backup command:** what a person reads goes through `backupEnv.plain`, which is standard error
  with `--json` (Q-BAK-1970). A name that comes from a target or a manifest is printed with `termtext.Quote`, in plain output
  only (Q-BAK-900), through the writer of `cmd/quader/safewriter.go` (Q-ARCH-2670).
- **A package that gives a remote a reader of a stored file, or changes one:** a file whose upload would be refused is marked
  with `<prefix>unread` and the refusal's code (`formats.PropertyUnread`, `untrusted.UnreadCode`), and the platform refuses its
  copy once for every format (Q-STOR-2210). Files cached before 2026-12-25 carry no mark until they are fetched again. Since
  SRF-REREAD-1 a marked file is read again from the store by the task `describe`, once for each release and after a change of
  the limits (R-STOR-019). A format that marks declares `Descriptor.MarksUnread`, its hook takes a second read
  (`CommitEvent.Reread`), and its fixture for the kit fills `Fixture.Reread` (check 39).
- **GAP-22 of [gaps-plan.md](gaps-plan.md):** GAP-22b was not built (2026-12-27, Q-CONDA-12060): H-4051 stays as an accepted
  limit and covers the pkg member of a `.conda`, which Quader never opens (SRF-TARLINK-1). Since GAP-22a (Q-ARCH-10800) a hard
  link to an earlier file reads as that file in Conan and conda packages; Conan's `libpq` stays refused for an absolute link
  (H-4354). GAP-22a wrote `condapkg/package.go` anew: `readInfo` walks the tar, and where a `.tar.bz2` stops being read stands
  in `readTarBz2`. Q-CONDA-26, which stops it after `info/`, stands.
- **A package that makes a value of a chart required:** it looks for every render and every install of that chart in `test/`,
  `hack/`, `deploy/` and the workflows, also where it cannot run them. GAP-4a missed the check of the end-to-end set `bastion`,
  which was red on chain 38's push.
- **Every package that changes the interface of a Bastion:** its version is 37 since GAP-57. An empty read of the feed answers
  with the main installation's time, and the Bastion takes every cursor as it comes (Q-BAS-15532).
- **A package that checks a download grant or passes the hash of a token on:** a grant carries two MACs since GAP-10, the second
  over the stored hash of its token (Q-EP-11780); the hash travels as `caller.TokenHash`, which renders nothing.
- **A package that shows a stored file, or lists packages, by a road of its own:** a name of a remote that a global claim covers
  is asked by the files view's rule, `ClaimKeeps` of `internal/files/kept.go` (Q-MAL-26850), and in a statement over package
  rows by `RefusedNames` of `internal/repository/refused_names.go` (Q-REPO-18850).
- **A package that adds a remote format whose upstream redirects:** the fact `RedirectsHeldToHosts` of the format's contract
  holds a remote's redirects to the upstream's host and its further hosts, before the foreign host is asked (Q-VSX-9661). It is
  declared where a format's upstream allows it.
- **Every package that adds a search:** the kinds that are read row by row compare the text with each name by
  `internal/textfold` (Q-API-7500), whose `Near` holds the words one edit away since GAP-67b (Q-API-13410); a search that cannot
  read every row looks through the vocabulary `search_words` (Q-API-500, Q-ANS-20240). A name that is only similar is never
  taken by Enter alone.
- **A package that changes `quader admin post-restore` or the switch of the download links:** the command switches the links off
  unless it found every copy (Q-STOR-9110).
- **Every package that changes the walk of the malware check:** a new member is walked as a file; a decoder's error counts as
  broken content, and a memory bound and a valid form that is not read have marks of their own (Q-MAL-26930). A new decoder
  counts the memory it may hold among the streams open inside one another (Q-MAL-32960).
- **A package that writes a malware verdict:** the store alone decides whether a find stays (`malware.State.KeepsFind`,
  Q-MAL-26970); a job only hands over what its check answered.
- **A package that asks whether a version is matched against public advisories:** `ClaimRule.Claim` of
  `internal/vuln/evaluate/scope.go` takes the version's upstream mark (Q-VULN-9560).
- **A package that reads a remote's file while it is fetched:** a hook that is needed only for a file the metadata do not list
  is an `UnlistedFillInspector` (ADR-924), and a removed file finds its package by its version (`LockPackageOf`).
- **A package that adds a step of a login:** an operation that never uses the caller declares `x-quader-credentials: ignored`,
  so a session or a token that has ended does not stop it (Q-AUTH-13850).
- **A package that adds or changes a format's check of a stored file:** in a virtual repository a check that fails for the
  upstream's sake passes the file on to the next member, and a refusal does not (Q-REPO-24640), unless its error says with
  `errs.WithHeldBack` that the version is held back until it was checked (Q-GO-17100). Both addresses of a virtual repository
  read the one rule, `internal/errs/member.go` (Q-STOR-21500).
- **A package that refuses a Debian release:** `CheckValidUntil` of `internal/formats/deb/release` is the one function that
  judges the date, and `release.Expired` tells that refusal from the others; nobody compares its words (Q-DEB-23060).
- **A package that reads a blob without checking its bytes:** the verified copies come first (`readOrder` of `internal/blob`,
  Q-STOR-15180).
- **A package whose job asks an upstream for somebody:** `httplimit.CallerOfJob` and `BeginRead` charge the subject the job
  carries (Q-STOR-15190); a worker's jobs ask the one format host the worker has, which is built at the first question
  (Q-ARCH-26810).
- **A package that needs a remote's document as it was after a given time:** `RemoteFetcher.MetadataSince` asks the upstream
  again only where the stored one is older (ADR-925).
- **A package that has something to say of a copied version without refusing it:** the format's copier says a note by
  `CopyEvent.Say`, with a code of the API's closed list (ADR-926).
- **A package that spools what it fetches for a caller:** it counts under the key of the caller's uploads (Q-STOR-21380); a
  mirror, a download in the background and what Quader writes itself count on nobody.
- **A package that adds a view which reads again by itself:** the interceptor marks the reads of a tab nobody uses, so the view
  sets nothing (Q-AUTH-20121). A read that is a person's act needs a click, a key, a scroll or a touch.
- **A package that builds the signature gate on a role:** it binds the classification to the format host of that role; a unit
  test over the roles holds it (Q-SIG-20770).
- **A package that adds a route to an endpoint's surface:** the user sync is a family of its own, `scim`, and `api` does not
  bring it (Q-EP-18010).
- **A package that changes the development profile or a workflow:** no image is pulled on the development machine, so it is
  proven before it lands by a dispatch of the nightly workflow on its own branch ([Dispatching a
  branch](../../developer/releasing.md#dispatching-a-branch)), as GAP-38 and GAP-65 were. A branch on origin is deleted on the
  owner's word.
- **A package whose operation on the management API may need an upstream:** the seam of a host without a remote engine answers
  `errs.ErrUpstreamElsewhere`, and the files layer hands the operation to its job (Q-ARCH-33160).
- **A package that changes a bound of the malware walk:** `unpack.MaxMemory` stands beside the bounds; a test holds it to them
  and to the chart's template (Q-HA-19320).
- **A package that adds a reader of model files:** it runs in the worker's model check, below what the chart counts for a check
  (R-MAL-044), and not in the scanner's pod.
- **A package that adds a fuzz target to a format:** the nightly finds it in the source, and it needs no entry (Q-ARCH-33440).
- **A package that adds an act on a stored version which a restore should repeat:** it writes a journal entry with the version's
  digest, and the replay takes the acts in time order (Q-NPM-14280, Q-NUGET-20170).
- **A package that lets a format fetch a file for a copy:** `CopyFetchFailed` says only what the copy lacks; the host adds why,
  from the remote engine's own description, and an error the seam of a new operation returns is the operation's unless it is
  that refusal (Q-STOR-21860).
- **A package that changes a remote's fetch:** a fetch through the spool writes to no client; every one, the first too, reads
  the arriving file (Q-REPO-31350). An answer that ends in the middle takes the reason from the fetch it read from, and a copy's
  words rest on it (Q-STOR-21860).
- **A package that needs an upstream's document renewed for a copy:** it asks `Renew` of the background upstream, which says why
  the stored one was answered, and puts the error under its refusal as the cause (Q-PYPI-7170).
- **A package that adds a form of a model file:** it names the form in `recognised` too, else no file of that form is read in an
  archive (Q-MAL-52450).
- **A package that adds a source key to a remote:** the key gets an allow-list, checked where the key is added to a request, and
  a wider list asks for the key again (Q-TF-22290, Q-TF-22300).
- **A package that takes a fetch slot for a request:** it names whose request it is (`slotAsk` of
  `internal/proxy/caller_slots.go`); work nobody asked for counts on nobody. A refusal for the caller's own part is no answer
  for anybody else who waits for the file (Q-REPO-38310, Q-REPO-38330).
- **A test that has a client pre-empt a mirror pass at a small budget:** it needs two callers, since one that waits for its own
  part pre-empts nothing (Q-REPO-38290).
- **A package that adds a stage of a format's own to the connection test:** `ProbeRun.Ask` sends a request to a host beside the
  upstream's and holds that host to the repository's rule first (ADR-928).
- **A package that adds a kind of job that records its own failures:** `KindSpec.Reaped` is called by the replica that ended the
  job of a lost worker (Q-VULN-16510).
- **A package that reads an advisory record:** a member it needs joins the reduced record of the stream reader too
  (`internal/vuln/osv/stream.go`), else a long record lacks it (Q-VULN-16500).
- **A package that serves an upstream's advisories through a virtual repository:** `VulnerabilityData.InternalNames` answers
  with the scanning on or off (ADR-929).
- **A format whose images are scanned:** it answers `ImageManifest` of `formats.ImageScanned`, which says of a stored path
  whether it holds an image's manifest, so that a blocked image is refused on every way that hands it out (ADR-930).
- **A format whose lookup answers from indexes it read:** a miss names every level that is not read, in the remote's order, in
  `UnreadIndexes`; the engine passes over one whose read failed within the hour (ADR-931).
- **A package that changes how Quader has an image analysed** (`cmd/quader-grype/analyse.go`): it raises `analysisRevision`; a
  test holds the file to its fingerprint and asks for it (Q-VULN-16600).
- **A package that changes the staged fill:** a body of unknown length asks for its room before each part (`FillOptions.Room`,
  Q-STOR-28720), and the refusal for a caller's share answers that caller alone (Q-STOR-28760).
- **A test that counts what a mirror's upstream served:** it sets the counters and the delays before it creates the remote,
  since a new remote's mirror is due at once.
- **A format whose canonical version leaves something out that a rule may name:** `VersionCanon` of `ExposureDimensions` says in
  which form its exposure rules name a version (ADR-932).
- **A package that lets a format copy out of a remote:** since version 39 of the format contract a copier may ask the upstream
  which files a version has (`CopyFetch.Listing`), and a file may be `Optional`, whose failure is a note and not the end of the
  copy (ADR-933).
- **A format whose virtual read plans its members:** check 21 of the kit serves each content case through a virtual repository
  too and fails for a planned route no read serves; `Fixture.Planned` adds the read a fixture lacks (Q-BAS-22810).
- **A package that reads single files out of a stored zip:** `ZipDirectory` of `internal/formats/untrusted/zipkept.go` keeps the
  checked directory on the replica by the zip's checksum (Q-VSX-16920).
- **A test of a mirror pass against a stub that names a rate limit:** the pass pauses once a tenth of the limit is left
  (Q-REPO-38640), so the stub's numbers decide when it goes on.
- **A package that gives a deploy the bytes of another stored file:** it records a download of that file, as a deploy by
  checksum does since GAP-34 (Q-STOR-36060).
- **A package that reads an archive in a request:** the shared tar reader asks its context before every read of decompressed
  bytes, whatever the compression (Q-ARCH-41240); the format tells its own time from the request's end.
- **A package that adds a setting to a repository:** a changed setting counts for the second counter, `serving_version`, until
  somebody shows that no built index depends on it (Q-REPO-45790).
- **A package that asks an upstream while a settings change waits:** the whole asking has one bound, and what is late is
  confirmed as not checked (Q-REPO-45760).
- **A package that lets the catalogue of a Bastion read a version's findings:** its reads are marked `caller.WithKeptAnswer`, so
  that no answer kept for visitors is built into the catalogue (Q-BAS-44950).
- **A package that adds a preset of an upstream:** the preset may carry the ceiling a remote without an account starts with
  (ADR-934).
- **A package that words a wait for a lock:** two bounds end such a wait, the session's lock timeout and the statement's bound,
  and both are mapped where the lock is taken, by `LockWait` of `internal/meta/postgres/lockwait.go`: `repository_busy` for a
  repository, `change_in_progress` with `waitedFor` for any other change (Q-ARCH-48850). An advisory lock of
  `internal/cluster/locks.go` words its own. The reason stands in
  ([Q-ARCH-41250](../../spec/architecture.md#q-arch-41250--a-save-or-a-delete-keeps-waiting-for-the-writes-open-in-its-repository-and-says-so-when-the-wait-runs-out)).
  With an `Idempotency-Key` the operation's own wait answers as it does without one
  ([Q-API-20960](../../spec/api-and-ui.md#q-api-20960--only-the-wait-for-the-keys-row-answers-that-the-first-request-is-still-running)).
- **A package that reads what the trust anchors say of a signature:** its statement asks the SQL function `signature_expired`,
  which holds the end date a signer signed; no row says `expired`
  ([Q-SIG-28240](../../spec/signatures.md#q-sig-28240--a-signature-past-the-end-date-its-signer-set-is-judged-when-it-is-read)).
- **A package that adds a remote whose format has an index of its own:** what the remote holds of its upstream goes into
  `upstream` of the index state, and the section **Indexes** shows it
  ([Q-RPM-27610](../../spec/formats/rpm.md#q-rpm-27610--a-remote-names-the-folders-it-holds-with-their-revision-and-a-refusal)).
- **A package whose format publishes a document with a detached signature:** it declares the two in `PairedDocuments`, so that a
  Bastion keeps them as one pair, and it replaces both in one step, since the proof relies on that
  ([Q-BAS-45060](../../spec/bastion.md#q-bas-45060--a-bastion-keeps-a-document-and-its-signature-as-one-pair)).
- **A package that adds a buffer with a flush loop:** one flush writes at a time, and another waits for its batch as long as its
  caller's context lives (Q-STOR-43600): it holds the shared `flushslot.Slot` from before it takes the batch until the batch is
  written (Q-ARCH-48830). A test that reads what was flushed needs no wait of its own then.
- **A package that records an audit event in a transaction:** `RecordTx` checks the event at once and writes its row in the last
  stage before the commit, `meta.StageAudit`, with the time of that stage. Nothing in the transaction can read its own events,
  and no hook runs after that stage (Q-BAS-52670).
- **A package that reads a failure of the proxy engine:** whether the request ended on Quader's side is asked of the context the
  engine was called with, by `ownEnd` of `internal/proxy/classify.go`, before the error is read. Such an end is no failure of
  the upstream (Q-REPO-53350, Q-REPO-53360).
- **A format that records facts of its remote's upstream:** it compares `FillEvent.Upstream` with the repository's address in
  the fill's transaction, and refuses the fill where they differ (ADR-937).
- **A test that counts requests to a RubyGems index host:** it waits first until no index build is queued or running, since a push
  queues one at once.
- **A package that touches `test/integration/composerlocal`:** the comment at `view_test.go:19` still says that the README comes
  out of the stored archive; since GAP-75 it is kept with the version (Q-COMPOSER-7450).
- **A package that decides a Debian file by its name:** `fileForm` and `isBinaryPackage` of `internal/formats/deb/paths.go` read
  the architecture and the extension whatever their case since GAP-41 (Q-DEB-11860). Since SRF-DEBNAMEFORM-1 the name does not
  decide alone: `FileSubject` of `internal/servefacts` carries the package the index or the stored file names, and
  `Set.DecideFile` asks the rules (Q-DEB-17210). Whoever writes the function `live_item` anew starts from migration 00374.
- **A package that keeps something parsed in a format:** since SRF-FORMATCACHE-1 it goes through `Host.Readings()`, keyed by the
  stored document's digest and weighed in bytes (Q-ARCH-72510, ADR-942). A field of the format's own is a cache no budget
  counts, and no check finds it.
- **Every package that builds a Bastion's cache or role in a test:** since GAP-4a every cache is opened with a
  signer (Q-BAS-98), and a configuration or a chart's values without the signing key are refused.
- **A package that shows what was read from a remote's archive or document:** each row goes with the last source it was read
  from, in the transaction that removes it, and comes back with the archive (Q-ANS-14850).
- **A package that shows an account of the installation beside an artifact:** `edge.InternalCaller` is the one test of who is
  told (Q-SIG-2243). `edge.DescribeItem` takes an `ItemAudience` with the decisions on the upstream's address and on the names;
  a format gives a member that names who uploaded a second time without the name (`OutsideMetadata`, Q-SIG-2251), and one that
  writes it into a client's document asks `Request.Uploaders` (Q-NPM-1830).
- **Whatever next changes the header reader of an RPM package (`internal/formats/rpm/rpmfile`):** a text of the header may have
  64 KiB (R-RPM-003), and the largest description of the distribution measured has 42.7 KiB and grows with its releases. To
  watch; nothing is refused today (found while SRF-RPMSELFREAD-1 was decided).
- **A package that changes the shared tar reader:** since SRF-TARLOCAL-1 every `Next` of the tar library goes through the one
  method of `GuardedTar` (`internal/formats/untrusted/tar_headers.go`). The guard's error stays once it is given, and it comes
  before `StopBefore` and `admit`.
- **Whatever moves the RubyGems client of the end-to-end tests:** its RubyGems does not know content addresses yet; once it
  does, one case joins the format's own set (SRF-GEMPLATFORM-1's decision).
- **A package that adds a remote format or a query to an upstream:** `remote.Query` withholds a query about a package the rules
  do not deliver or a claim protects; a format whose search is a free text asks `searchguard.KeepsAway` for its words. Its
  fixture names the `Queries`, or in `NoQueries` why there are none (check 23, Q-CUR-1350).
- **A package that answers something of a stored file of a remote member:** the member's rules are asked before its cache is
  read (Q-REPO-2271); `UndeliveredFile` of `internal/formats/delivery.go` is the one decision whether a remote's rules deliver a
  file (Q-CUR-440).
- **A package that shows a part of a repository's configuration beside an artifact:** `readsRepositoryConfiguration` of
  `internal/api/v1/claims_api.go` decides who is told it; everybody else gets `null` (Q-API-629, Q-SIG-2080).
- **A package that adds a write that widens rights, trust or a route:** it asks for a recent sign-in and joins the table of
  R-API-007 and the classification test (Q-API-1400, Q-API-1401); a member of a repository's document that widens gets its line
  in `widens` of `internal/repository/widening.go` (Q-AUTHZ-1300).
- **A package that adds a form with a draft:** the draft store empties every text that holds the first or last line of a private
  key, `addressText` drops a user and a password from an address, and `<quader-not-kept>` says under the empty field why
  (R-UI-043).
- **SRF-CIGRANT-1:** SRI-CIPIN-1 landed before it, against the order its row gave, and changed `internal/ci/claims/check.go`: a
  condition that ignores case counts as no pin (`Node.exact`, Q-CI-850).
- **A package that adds a remote format or changes the bound of its documents:** since SRF-PROXY-1 a remote format that declares
  no `MaxDocumentBytes` does not register, and the smallest of three limits holds (Q-REPO-742).
- **A test that counts what a format charges** uses `formattest.WorkLedger` (`internal/formats/formattest/work.go`), which
  SRF-DECODE-2 built.
- **A test that bounds bytes or time** is run once as `make test` runs it, with the race detector and coverage: a bound
  SRF-NUGET-1's builder had measured without the race detector failed the lander's gate.
- **A package that adds a section to `docs/developer/test-cost.md`:** the last one is section 505 (SRF-SHADOWADDRESSCHANGE-1).
- **Every package that reads an upstream's document in `PrepareFill`:** it charges through the meter (`workmem.NewMeter`, `Add`,
  `Release`); since SRF-MEM-1 a fill's flight holds a ticket (`MemoryGuard.Flight`), so the charge counts. `rpmfile.Read`
  already uses the meter.
- **Every later npm package:** the order of versions stands in `internal/formats/npm/semver` since SRF-NPM-1 (`OrderTexts`), and
  since SRL-NPMVER-1 `ParseCanonical` there is the one rule for a version Quader stores, lists and serves (Q-NPM-180). An
  upstream's document is read by its members' exact names with `readMembers` (Q-NPM-850).
- **Every package that changes a format's upload:** since SRF-HOST-1 the format host and the kit refuse a commit whose package
  or path no allowed decision covers; a test's fixture decides before it commits.
- **A package that changes the conformance kit's crafted archives, the shared zip reader, PyPI's reader or Go's:** the kit's
  archives of 100,000 entries lie below PyPI's bound since SRF-PYENTRIES-1 and below Go's since SRF-ENTRIES-2, and are refused
  there for what they lack, not for their count; `TestR_PYPI_005_ADistributionOfManyFilesIsRead` and
  `TestR_GO_005_AModuleOfManyFilesIsRead` hold the count. The names of a zip's entries have a bound of their own since
  SRF-ENTRIES-3 (`Limits.NameBytes`: 16 MiB, for Go 32 MiB), and the reader keeps no comment and no extra field once the zip is
  open.
- **A format that builds a file's path from a body:** it asks `formats.CheckPath` first and refuses the path in its own words;
  the item store refuses it otherwise with `400 invalid_path` (Q-ARCH-1960, SRI-ITEMPATH-1).
- **A package that adds a list to the API:** its handler takes `Services.Paging`, and `EncodeCursor` seals the last row read
  (Q-API-2110); a list without the cursor keys answers `503`. A test takes `edgetest.Paging`.
- **A package that decides on a remote's versions:** the port is `Rules(ctx, repoID) (Rules, error)`, asked once per request or
  step, and its error is passed on, never answered with "delivered" (Q-CUR-110).
- **Whatever next changes `internal/formats/hex/fill.go`:** the refusal of a tarball past a bound joins the bound's sentence and
  "It was not stored." without a full stop between them (SRF-ANSBOUNDS-1's builder, read only).
- **Whatever next changes `test/integration/ansiblevirtual`:** the comment of the test in `wiki_test.go` still says that the
  wiki check applies to the virtual repository as well; the test itself is right (SRL-WIKIGATE-1's builder, Q-AUTHZ-473).
- **A test, a seed or a render that publishes a crate:** since GAP-23 it writes the same dependencies and features into the
  crate's `Cargo.toml` as into the publish (`cargotest`, `web/e2e/renders/cargo.ts`); a difference is `400
  cargo_manifest_mismatch`.
- **A builder that renders or runs the web interface's checks:** its worktree gets a clone of the main checkout's web packages
  from `deploy/ui-dev/web-packages.sh`, never a link; it sets `UI_NO_INSTALL=1`, and a script that stops because of it is
  reported (SRF-RENDERSNPMCI-1).
- **A package that adds a login or another identity route to a format:** the route decides the repository for the credential the
  login presents and says nothing of a name to anybody else (Q-ARCH-14990); check 37 of the kit holds it. A route whose answer
  depends on who asks is `Volatile`; check 38 holds that (Q-BAS-10460).
- **A package that changes a format's guide:** the render of a guide shows its sections closed, so the changed one is opened for
  the look (GAP-23's builder).
- **A test that a piece of work grows in proportion to its input** uses `cputime.Linear` (`test/cputime/growth.go`, moved there
  by SRF-GEMSIDX-1); `internal/formats/ansible/docgen/growth_test.go` calls it.
- **The final signatures of the shared readers** (SRF-DECODE-1): `WalkText(doc, sep, max, fn, opts...)`, `PieceBytes(max)`,
  `WalkArray(dec, max, fn)`, `WalkObject(dec, max, fn)`, `SkipValue(dec)`; a refused count carries its own key, `null` is
  refused and not read as an empty list.

## What the orchestrator settled between the groups

- **Six names.** Two groups named a package `SRF-RPM-1`, `SRF-RPM-2` and `SRF-APK-1`. The memory group's are `SRF-RPMHDR-1`,
  `SRF-RPMMETA-1` and `SRF-APKIDX-1`; the two-readers group's are `SRF-RPMBASE-1`, `SRF-RPMZCK-1` and `SRF-APKSPEC-1`.
- **The shared readers and the meter.** `SRF-DECODE-1` builds the walks over foreign text and JSON with a bound on the count, the
  bound keys and the check that keeps a whole-document split out; `SRF-MEM-1` builds the meter that charges while a reader builds
  and the ticket of a fill's flight, and does not build the text walk its plan also lists. Every later package of the two memory
  groups and `SRF-LISTS-1` build on them.
- **SR-119** (a package of an RPM primary names each element once) is closed by `SRF-RPMMETA-1`, landed on 2026-12-24;
  `SRF-RPMBASE-1`, landed the same day, builds on it.
- **SR-246** (a yank reason of a PyPI page) is closed by `SRF-LISTS-1`, where the page is parsed; `SRF-TEXT-2` does not take it.
- **SR-058** has two packages by its planner's cut: `SRF-VSX-1` (the spellings of a `.vsix`'s `package.json`) and
  `SRF-ARCHIVE-1` (a twin that differs in letter case, every format); both landed. **SR-059** has `SRF-RPMBASE-1`,
  `SRF-RPMZCK-1`, which that package's run with the real clients asked for, and `SRF-RPMZCKSAME-1`; all three landed. **SR-041**
  has `SRF-MEM-1` (the fill's charge) and `SRF-CRAN-1` (the reader). **SR-109** is closed in halves by `SRF-NPM-1` and
  `SRF-LISTS-1`.
- **Files two packages change**, so they do not run side by side: `internal/formats/untrusted/zip.go` (`SRF-ZIP-1` before
  `SRF-VSX-1`), `untrusted/tar.go` (`SRF-CONANLINK-1` before `SRF-ARCHIVE-1`), `internal/bastion/engine/answerstore.go`
  (`SRF-BASTION-1` before `SRF-BASTION-2`), `internal/files/deploy_checksum.go` (`SRF-FILES-1` before `SRF-COPY-1`),
  `internal/formats/huggingface/repos.go` (`SRF-OWN-1` before `SRF-HF-1`), `internal/formats/apk/merge.go` (`SRF-APKIDX-1` before
  `SRF-APKSPEC-1`), `internal/formats/cran/mirror.go` and `terraform/mirror_docs.go` (`SRF-DECODE-1` and `SRF-LISTS-1` before
  `SRF-CRAN-1`), `internal/formats/pypi/index/parse.go` (`SRF-LISTS-1` before `SRF-TEXT-2`), the conda index (`SRF-CONDA-1` before
  `SRF-CONDA-2` and `SRF-ARCHIVE-1`). `api/openapi.yaml`, `internal/errs/bounds.go` and the download words of the UI are touched by
  several packages in separate places: the later landing rebases.
- **The builders at work.** `SRF-AUTH-1` (SR-006) builds on SR-001's fix of `internal/auth/session/store.go`, and
  `SRF-SCAN-1` and `SRF-MALWARE-1` on SR-003-004's (all three landed on 2026-12-23); `SRF-CI-1` lands after SR-002, with which it shares the integration area
  `backup` and a security page. No package touches the manifest's `secrets.keyIds` (KEY-LIST).
- **Statements about clients are read, not run.** The two-readers group read the clients' sources (apk-tools, libsolv, dnf5,
  librepo, conda, VS Code, Composer); each of its packages names the run with the real tool its builder makes first and the fixture
  it keeps.

## The decisions

By the owner's word of 2026-12-23 ("Versuche die richtige Option für unsere Software selbstständig zu finden, wenn es nicht
offensichtlich ist, komm mit den Fragen auf mich zu") the options of the 44 packages then in the queue were decided before their
builders start, and by his word of the same day the decision is made by an agent on the model he named for deciding and built by
one on the model he named for building. 79 decisions: 75 as their planner recommended, 4 as a variant, none left for him. A
second reading by another agent raised points on seven packages, each decided the same way (SRF-FILES-1, SRF-QUEUE-1,
SRF-ARCHIVE-1, SRF-RPMMETA-1, SRF-LISTS-1, SRF-PROXY-1, SRF-TEXT-2). A package's builder gets its decisions with its brief and
writes each as a decision block of the specification, with its options, where the owner reads and can reverse it.

The four variants:

- **SRF-MALWARE-1 (landed):** whether a model file is whole is read from the zip's central directory alone.
- **SRF-OCI-1 (landed):** a model's config exempts a manifest from the image scan only while no layer has an image layer's type.
- **SRF-OLLAMA-1 (landed):** a model list names at most 4,095 children; one past it is refused with 400 `MANIFEST_INVALID`.
- **SRF-IMG-1 (landed):** a zstd layer decodes with the shared window of 64 MiB.

## For the owner

No question holds a package of this plan back. What comes up on the way is decided by the
[decision pipeline](../decision-pipeline.md) since 2026-12-29 and reported to him; what only he can do or reverse stands in
[open.md](../open.md#4--waiting-for-the-owner). No preview waits for him: on 2026-12-27 he released every view until 2027-01-04
([decisions.md](../decisions.md#2026-12-27--every-view-is-released-until-2027-01-04)). He answered the question on the contact
address on 2026-12-26
([decisions.md](../decisions.md#2026-12-26--a-contact-address-may-go-with-every-measurement-at-a-public-registry)). What was
decided without him in the nights of 2026-12-25 and 2026-12-26 and since, and what he can reverse, stands in
[open.md](../open.md#4--waiting-for-the-owner). By his word of 2026-12-24 ("Alles freigegeben, jetzt und in Zukunft für das
Security Audit. Bitte alle was du unterwegs findest bearbeiten aber auch präsentieren.") a UI change of a package of this plan
lands after the development agent has rendered it and looked at it (hard rule 11 of [rules.md](../rules.md#2--hard-rules)); what
a builder or a landing finds on the way is worked on without asking and shown to him. The word covers the security fixes, not
other UI work. The one question its Medium findings held, of `SRF-CLAIM-1` (SR-038: how far a name claim reaches for stored
packages), is decided under his word above: **(a)**, a claim hides a name only where it is in effect (the repository itself, one
that shares a virtual repository with it, or a global claim), which is the rule his choice of 2026-12-02 set for client audits
(Q-VULN-301). One team's claim no longer switches off another's findings; an unclaimed internal name in an unrelated repository
may show findings again, and a global claim restores today's effect. He was told on 2026-12-23, and it landed on 2026-12-24;
(b), every claim of the same project counts, and (c), keep it and document it under H-313, stay written in
[gates-on-sibling-paths.md](security-fixes/gates-on-sibling-paths.md).

Confirmed by him on 2026-12-23 ("Fix so lassen"): a path pattern that is wrong only for a repository its writer may not read is
stored and not refused
([Q-AUTHZ-466](../../spec/authorization.md#q-authz-466--a-path-pattern-that-is-wrong-only-for-a-hidden-repository-is-taken-and-names-nothing),
SRF-SCOPE-1).

## Not planned

What the planners looked at and left, with their reasons, stands under "Not planned" of each group's file: mostly Low and Info
findings of the same class in other files, each named with the package after which it becomes small. The Low findings among them
are planned [above](#the-low-findings), the Info findings [too](#the-info-findings).
