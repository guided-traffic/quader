package iface

// InterfaceVersion is the version of the Bastion interface (R-BAS-009,
// Q-BAS-20, Q-BAS-26): a positive integer that starts at 1 and is raised by every
// change of the interface, whatever its kind. Both sides carry it in
// [HeaderInterface]; main installation and Bastion talk only when the two values
// are equal.
//
// A change of this value belongs in the same change as the regenerated
// testdata/interface.txt (go test ./internal/bastion/iface -run TestR_BAS_009
// -update-interface), and the release notes announce it.
//
// Version 5 (R-BAS-087): the marking's package headers, the check's packages,
// and the unverified reading of a registry token's grant and expiry.
//
// Version 6 (R-BAS-073): the handover per blob. The header [HeaderHandover] with
// the offer [HandoverOffer] and the value [Handover], the class [ClassHandover],
// and the handshake's member handover.
//
// Version 7 (R-BAS-091): the format table's retryAfterMaxSeconds, the longest wait
// the Bastion's own refusals tell a client of the format ([HandshakeFormat]).
//
// Version 8 (R-BAS-093 to R-BAS-099, R-BAS-101 to R-BAS-103, Q-BAS-322): one raise for the limits at a Bastion and its
// web interface. The handshake's [Configuration] (the top-level handover moved into its switches); the subject's
// [SubjectLimits] in the check answer and [HeaderLimits] in the marking; the [UsageReport] and [ReplicaStatus] of the
// download batch; the format table's [ErrorShape] and readWithBody; the Bastion's own codes named by their status
// (Q-BAS-321); the probe's headers gone; the contact's [HeaderEdgeLimit] and [HeaderCatalogueKept]; the registry token's
// payload version 2 read; the public catalogue's routes, types, path grammar and the feed kind [FeedCatalogue].
//
// Version 9 (R-BAS-021, R-BAS-059, R-LIM-045, Q-BAS-479, Q-BAS-480): the request header [HeaderForHead] of a GET a Bastion
// sends to answer a HEAD, which the main installation answers as the GET it is and counts as no download, and the status's
// [CacheStatus.Shared], which says whether the cache's figures are the replica's own or the whole Bastion's.
//
// Version 10 (R-BAS-128): what a visitor of the web interface still missed. The catalogue's document of a package's open findings
// per version ([CataloguePackageVulnerabilities]), the public set's projects with their display names and descriptions
// ([CatalogueProject]), and the configuration's [Display] with the installation's default form of a time.
//
// Version 11 (malware-scanning.md R-MAL-042, Q-BAS-490): the catalogue's state document ([CatalogueStateDocument]) carries today's
// signatures of the malware scan with the bounds of a check's class ([CatalogueMalware]) and today's vulnerability database of the
// image scanning ([CatalogueVulnerabilityDatabase]), which the Bastion's pages read.
//
// Version 12 (R-BAS-130, R-BAS-131): the catalogue of the project view. A public repository's description
// ([CatalogueRepository]), the kinds of a project's and a repository's index ([CatalogueProjectIndex],
// [CatalogueRepositoryIndex]) and of an image's list by content ([CataloguePackageImages]), the set-up path of a package without a
// version, and the switch hideRepositories of the configuration ([Switches]).
//
// Version 13 (R-BAS-133): the disable of a Bastion, soft or hard, told over its connection: the configuration's member disabled
// ([DisableMode]), the status's [Operation] and the problem [CodeDisabled]. It was folded into 12 while 12 was unreleased; 12 was
// released (v0.166.0) before the disable landed, so the disable raises to 13. Before its release 13 also took a change of meaning
// without a change of form, what a Bastion may distribute (R-BAS-134, authorization.md R-AUTHZ-043): the check answers none, with
// the status of a missing repository, for a repository the registration does not distribute, and the handshake's anonymousReads is
// the registration's (Q-BAS-522); and the catalogue's state document's member baseUrl ([CatalogueStateDocument]), the base URL its
// documents were rendered on, which each deployment of a pair under one registration replaces with its own (R-BAS-135).
//
// Version 14 (R-BAS-137): the status's [SharedState], how a replica counts its limits and blocks (through the Bastion's Valkey,
// per replica, per replica while its Valkey is unavailable, or per replica because it refused the main installation's Valkey) and
// the Bastion's bastion.replicas.
//
// Version 15 (R-BAS-138): the configuration's member deployments ([Configuration.Deployments]), the registration's deployments the
// main installation heard within [DeploymentWindow], which divide its anonymous ceiling, slots and throughput. 14 went out with the
// landing of R-BAS-137 before this, so the member raises to 15.
//
// Version 16 (R-BAS-139, storage.md R-STOR-113): a link to one stored file through a Bastion. The path family /files/-/<link>/<name>
// ([LinkPrefix]), whose link is the request's credential; the subject kind [SubjectLink] of the marking ("link=<link ID>"), which a
// token entry of the feed names; and the download event's [DownloadEvent.LinkID].
//
// Version 17 (R-BAS-083, Q-BAS-545): the check's member packages, in the request and in the answer, is gone; no Bastion asked
// about a package since Q-BAS-544, whose conditional request's marking carries the package answer.
//
// Version 18 (R-BAS-016, R-BAS-039, Q-BAS-546): the download event's [DownloadEvent.ID], the ID a replica gives an event when it spools
// it, which the main installation records once.
//
// Version 19 (R-BAS-016, R-LIM-045, Q-BAS-552): a batch carries at most 10,000 usage rows ([MaxUsageRows], before 100,000); a
// replica sends the usage of a flush in as many batches as it needs.
//
// Version 20 (R-BAS-015, R-BAS-096, Q-BAS-553): the feed kind [FeedRule] with its list rules, which makes the answers that name a
// rule of a Bastion's place stale when the rule was deleted or a rule that ranks above it was created. Before its release 20 also took
// a change of meaning without a change of form (R-BAS-011, Q-BAS-554): the check answers [SubjectThrottled] for a token whose subject
// is blocked or at a request figure of the download limits, which the Bastion keeps nothing of, as before.
//
// Version 21 (R-BAS-096, Q-BAS-555): a caller's limits name the rules whose figures the main installation chose
// ([SubjectLimits.Rules], "rules=" in [HeaderLimits], at most [MaxSubjectRules]), whose most generous figures the Bastion charges
// ([MostGenerous]); a usage row names them too ([UsageRow.Rules]).
//
// Version 22 (R-BAS-075): the status's [HandoverState] per connection, the replica's last read from the object store and
// its last handover that did not end in one ([HandoverFailure]: the outcome, its time, the store's status and the reason), which the
// Bastions screen shows.
//
// Version 23 (R-BAS-103): the catalogue's kind [CatalogueFileSignatures], a signed generic file's report of its signatures
// (files/<project>/<repo>/signatures/<path...>), which a Bastion's file page shows.
//
// Version 24 (R-BAS-140, Q-BAS-561): the reporting batch's member served ([ServedReport]), the downloads a replica served from its cache
// counted per content, which move the download statistics of the main installation's items.
//
// Version 25 (formats/oci.md Q-OCI-282, Q-OCI-283): the readers of a registry token's claims read payload version 3 alone, the one the
// main installation issues, whose keys it derives with its incarnation; versions 1 and 2 read as outside the form, and the Bastion's own
// anonymous token takes the form of version 3.
//
// Version 26 (R-BAS-057, Q-BAS-563): the handshake's member boundFormat ([Handshake.BoundFormat]), the format of the bound repository,
// which the main installation now names for a repository of any format that declares a bound prefix, so a Bastion serves a declared
// bound path and a bound format's /v2/ as that repository; and the form of a signed token request
// ([SignedTokenRequestWellFormed]), which a Bastion passes to the main installation's token service; and the form and expiry of a
// download grant ([DownloadGrantPresent], [DownloadGrantExpiry]), the credential of a read without Authorization whose query carries
// one.
//
// Version 27 (R-BAS-019, R-BAS-021, R-BAS-052, Q-BAS-570): the request header [HeaderSource] with its value [SourceAsk], with which a
// Bastion asks for the stored file a Xet xorb is synthesized from and synthesizes the xorb itself; and the reading of a registry
// token's claim x ([RegistryTokenXet]), the mark of a Xet token, which a Bastion takes as the credential of a Xet read.
//
// Version 28 (R-BAS-018, R-BAS-057, formats/maven.md Q-MVN-51): the format table's member matrixParameters
// ([HandshakeFormat.MatrixParameters]), with which a Bastion reads an address with matrix parameters after the repository key of
// such a format as the address without them.
//
// Version 29 (R-BAS-103, R-BAS-124, Q-BAS-584): the catalogue's kinds [CatalogueProviderDocs], [CatalogueProviderDocPage] and
// [CatalogueModuleView], a Terraform version's provider index and pages and a module's views, documentation a Bastion serves while
// docs is on.
//
// Version 30 (R-BAS-103, R-BAS-129, Q-BAS-590): the catalogue's kind [CatalogueFormats], the main installation's formats with their
// clients as a [CatalogueFormatsDocument], which the Bastion's pages read in place of a table of their own.
//
// Version 31 (R-BAS-095, formats/pub.md R-PUB-023, Q-PUB-11): the format table's sixth error shape [ErrorShapePub], a pub repository's
// JSON error with the challenge Bearer realm="pub" that carries the detail on a 401 and a 403.
//
// Version 32 (R-BAS-128, api-and-ui.md R-UI-294): the configuration's [Display] carries the installation's theme, which the Bastion's
// pages show.
//
// Version 33 (R-BAS-128, api-and-ui.md R-UI-001): the configuration's [Display] carries the installation's language, which the Bastion's
// pages take for a visitor whose browser names no served one.
//
// Version 34 (R-BAS-015, R-BAS-026, Q-BAS-15532): a change of meaning without a change of form. A feed read from a time that finds no
// entry answers the main installation's time of the read as the cursor ([FeedAnswer.Cursor]), before the request's own; the Bastion
// takes it and sets no cursor by its own clock.
//
// Version 35 (R-BAS-013, R-BAS-139, Q-BAS-22830): the subject of a link names its creator ("link=<link ID>; principal=<principal ID>"),
// so that a principal entry of the feed drops what a Bastion keeps of the links that person made.
//
// Version 36 (R-LIM-045, Q-BAS-30161): a usage report with rows or an overflow carries [UsageReport.Stream] and [UsageReport.Sequence],
// which the main installation takes once, so a report whose answer was lost is counted once.
//
// Version 37 (R-BAS-023, R-BAS-095, Q-BAS-45060, formats/hex.md Q-HEX-8120): the format table's pairedDocuments, the documents a
// Bastion fills and revalidates together with their detached signature ([DocumentPair]), and the error shape erlang-term
// ([ErrorShapeErlangTerm]).
//
// Version 38 (R-LIM-045, R-BAS-010, R-BAS-037, R-BAS-137, Q-BAS-78250): the status says what the replicas that share their state hold
// together ([SharedState.Blocked], [SharedState.Limited]), the deployment's fewest replicas ([SharedState.MinReplicas]), the revision of
// the configuration in force ([ReplicaStatus.Configuration]), the share of the throughput the replica holds itself to
// ([ThroughputStatus.ShareBytesPerSecond]) and the replica's goodbye ([ReplicaStatus.Leaving]).
//
// Version 39 (R-BAS-003, R-BAS-008, R-BAS-011, R-BAS-014, R-BAS-101): the main installation refuses a forward by the function the Bastion classifies with
// (internal/bastion/forwardable), one leading "./" below /api/<format>/ is a forward's path, and an interface route is answered in its own
// spelling and method alone ([Routes]); the check names one repository, and the route of a single catalogue document is gone. A change of
// what that function refuses is a change of the interface.
//
// Version 40 (R-BAS-013, R-BAS-023, R-BAS-096, Q-BAS-106140): the marking's member [HeaderTransfer], a stored file that a document's route
// answers, which a Bastion keeps as a document and admits as a transfer; it sends no GET for a HEAD of one.
//
// Version 41 (R-BAS-019, R-BAS-093, Q-BAS-115890): the configuration's member tokenAsPassword ([Configuration.TokenAsPassword]), whether the
// main installation accepts a token as a password. Where it does not, the Bastion refuses every password by its form.
//
// Version 42 (R-BAS-016, Q-BAS-30161): the number of a report is the batch's and covers its events ([DownloadsRequest.Stream],
// [DownloadsRequest.Sequence]), its dropped count and its usage, so a batch whose answer was lost is counted once. And
// (R-BAS-019, Q-BAS-151980) the format table's constantRoutes, the paths of a format whose one answer a Bastion gives itself
// ([ConstantRoute]).
//
// Version 43 (R-BAS-103, R-BAS-105, Q-BAS-182335): the catalogue's document of a package's state ([CataloguePackageState]) and the member
// unread of a version's, which name what the catalogue could not read or withholds.
const InterfaceVersion = 43
