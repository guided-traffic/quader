package archtest

// Why a statement that only locks rows runs without the words of a wait. A wait of an account's row or of a content row that runs out on a
// request answers database_timeout, whose sentence names both causes.
const (
	waitNoRequest = "no request waits for it"
	waitAccount   = "a row of one account's sign-in, sessions or tokens"
	waitOrdered   = "a lock before it orders the two"
	waitContent   = "a write of one package or file, whose other statements wait at the same rows"
	waitExchange  = "the token exchange, whose answers have reasons of their own"
	waitUnsaid    = "its caller answers with the error before it, never with this one"
)

// unwordedWaits is every use of a statement that only locks rows outside LockWait.Take and postgres.TakeRows: the statement, the reason and
// the functions. A lock that a request can wait for while somebody else's change runs gets its words instead (docs/developer/database.md,
// "The rule for every lock of an order").
func unwordedWaits() map[string][]unwordedWait {
	return map[string][]unwordedWait{
		// No request waits: a job, a task, a start, a command of the operator, a declared document or a replay.
		"AgentSettingsSealed":              {{waitNoRequest, "agent.Reseal"}},
		"AwaitJobEnqueuers":                {{waitNoRequest, "jobs.Worker.awaitEnqueuers"}},
		"BastionBoundHostsLock":            {{waitNoRequest, "bastionmain.RecordBoundHosts"}},
		"BastionEndpointAccessLock":        {{waitNoRequest, "bastionmain.EndpointAccessRecord.Start, bastionmain.EndpointAccessRecord.Stop"}},
		"BastionLock":                      {{waitNoRequest, "bastionmain.Registrations.applyOne"}},
		"BastionSignLock":                  {{waitNoRequest, "bastionmain.Signs.Raise"}},
		"CiIssuerLock":                     {{waitNoRequest, "ci.Service.applyOne, ci.Service.removeOne"}},
		"CleanupGateLock":                  {{waitNoRequest, "cleanup.Service.finish, cleanup.Service.lost, cleanup.Service.startQueued"}},
		"CleanupPackageLock":               {{waitNoRequest, "cleanup.executor.removeIn"}},
		"ClientCertificateSealedAfter":     {{waitNoRequest, "clientcerts.Reseal"}},
		"ConanSweepLockFiles":              {{waitNoRequest, "conan.unfinishedLocked"}},
		"ConanSweepLockRevision":           {{waitNoRequest, "conan.unfinishedLocked"}},
		"DeliveryRuleBySubject":            {{waitNoRequest, "repository.replayer.deliveryRules, repository.replayer.narrowRange, repository.replayer.removeAllow"}},
		"EndpointsLockRule":                {{waitNoRequest, "authz.exposureReplay.apply"}},
		"FileLinksSealedAfter":             {{waitNoRequest, "filelinks.Reseal"}},
		"HoldRetiredUpstreamRepository":    {{waitNoRequest, "repository.Service.whileRetired"}},
		"IdentityLockGroup":                {{waitNoRequest, "authz.resolveOne, principal.replayGroupSwitch, principal.replayGroupUpdated"}},
		"ItemScriptsHold":                  {{waitNoRequest, "scripts.Beside"}},
		"JournalOwnership":                 {{waitNoRequest, "authz.replayOwnerRemoved"}},
		"JournalPolicyByID":                {{waitNoRequest, "authz.replayPolicyDeleted, authz.replayPolicyUpdated"}},
		"JournalProjectLevelLock":          {{waitNoRequest, "authz.replayProjectVisibility"}},
		"JournalProjectLock":               {{waitNoRequest, "project.replayMemberChanged, project.replayMemberRemoved, project.replayProjectDeleted"}},
		"JournalRepositoryLock":            {{waitNoRequest, "authz.replaySettings, project.replayMoved, project.replayRepositoryDisabled, repository.replayer.open"}},
		"JournalRepositoryLockForClaims":   {{waitNoRequest, "repository.replayer.openForClaims"}},
		"JournalVulnFindingLock":           {{waitNoRequest, "triage.lockTarget"}},
		"JournalVulnFindingLockByIdentity": {{waitNoRequest, "triage.lockTarget"}},
		"ListSealedRepositorySecretsAfter": {{waitNoRequest, "repository.ResealSecrets"}},
		"ListSealedTerraformKeysAfter":     {{waitNoRequest, "terraform.ResealSigningKeys"}},
		"LockBlobUpdate":                   {{waitNoRequest, "blob.run.claim"}},
		"LockStorageConnection":            {{waitNoRequest, "blob.ForgetConnection, blob.Store.recordConnection"}},
		"LockStorageConnectionForDestroy":  {{waitNoRequest, "keys.PG.Holders"}},
		"LockStorageKeysOfConnection":      {{waitNoRequest, "keys.PG.LockConnection"}},
		"LockStorageKeysOfKind":            {{waitNoRequest, "keys.PG.LockKind"}},
		"MalwareDatabaseLock":              {{waitNoRequest, "database.PGRow.Record"}},
		"MalwareLockScan":                  {{waitNoRequest, "store.Store.Record, store.Store.Release"}},
		"MirrorFailureLock":                {{waitNoRequest, "mirror.PGStore.RecordFailure"}},
		"NPMReindexLockPackage":            {{waitNoRequest, "npm.Store.writePackages"}},
		"OCIUntaggedInstallation":          {{waitNoRequest, "oci.untaggedRepo.unchanged"}},
		"OllamaListSealedRemoteKeysAfter":  {{waitNoRequest, "ollama.ResealRemoteKeys"}},
		"OutboundProxySealedAfter":         {{waitNoRequest, "outboundproxies.Reseal"}},
		"RemoteCacheDeletable":             {{waitNoRequest, "remotecache.Deleter.Delete"}},
		"RemoteDownloadLockRepository":     {{waitNoRequest, "queue.pgTx.LockRepository"}},
		"RemoteExaminationHold":            {{waitNoRequest, "retention.Service.stillDue"}},
		"RepoKeysSealedAfter":              {{waitNoRequest, "repokeys.Reseal"}},
		"SessionDataKeysSealedAfter":       {{waitNoRequest, "keys.PG.SessionKeysAfter"}},
		"SignatureAnchorLockShipped":       {{waitNoRequest, "store.replayShippedSwitch"}},
		"SignatureAnchorLock":              {{waitNoRequest, "store.replayAnchorUpdated"}},
		"SignatureAnchorsOfScope":          {{waitNoRequest, "store.declaredRows"}},
		"SignatureAwaitChecks":             {{waitNoRequest, "store.Store.AwaitChecks"}},
		"SignatureBlocksHold":              {{waitNoRequest, "store.Store.HoldTrustMaterial"}},
		"SignatureHoldEpoch":               {{waitNoRequest, "store.Store.HoldEpoch, store.Store.HoldTrustMaterial"}},
		"SignatureHoldParts":               {{waitNoRequest, "store.Store.AddParts"}},
		"SignatureHoldProjectAnchors":      {{waitNoRequest, "store.Store.RecheckReached"}},
		"SignatureLockState":               {{waitNoRequest, "store.Store.KeysInForce, store.Store.WriteCheck"}},
		"SignatureRootsHeldLock":           {{waitNoRequest, "store.lockHold"}},
		"SignatureTrustHold":               {{waitNoRequest, "store.Store.HoldTrust"}},
		"SigningLockIdentities":            {{waitNoRequest, "store.replayWithdrawal"}},
		"SigningNPMLockPackage":            {{waitNoRequest, "npmsign.Signer.Sign"}},
		"SigningNPMProvenancePackages":     {{waitNoRequest, "npmsign.Provenance.Follow"}},
		"SigningSealedKeysAfter":           {{waitNoRequest, "key.Reseal"}},
		"StorageKeysSealedAfter":           {{waitNoRequest, "keys.PG.SealedAfter"}},
		"VisibilityDefaultLock":            {{waitNoRequest, "visibility.replaySettings"}},
		"VulnStateLock":                    {{waitNoRequest, "store.Sync.Lock"}},

		// The rows of one account's sign-in, sessions and tokens. The answer does not tell a locked account from another one.
		"CiIssuanceTokensOfIssuer":   {{waitAccount, "ci.TokenRevoker.RevokeIssuerTx"}},
		"CiIssuanceTokensOfMapping":  {{waitAccount, "ci.TokenRevoker.RevokeMappingTx"}},
		"CiIssuanceTokensToRevoke":   {{waitAccount, "ci.TokenRevoker.RevokeMatching"}},
		"CiTokenOwner":               {{waitAccount, "token.Service.IssueCITx"}},
		"CLILoginLockByCode":         {{waitAccount, "clilogin.Service.ExchangeCode"}},
		"CLILoginLockByPollSecret":   {{waitAccount, "clilogin.Service.PollNpm"}},
		"IdentityKeyHolder":          {{waitAccount, "token.releaseKey"}},
		"IdentityLockGroupClaim":     {{waitAccount, "principal.PGProvisioner.recordClaimState"}},
		"IdentityLockPrincipal":      {{waitNoRequest, "principal.replayAccountActions"}, {waitAccount, "token.lockOwner, token.Service.IssueTechnical, token.Service.RevokeAll"}},
		"IdentityLockTechnicalToken": {{waitAccount, "token.lockedTechnical, token.Service.DeleteTechnical, token.Service.NewSecretTx, token.Service.UpdateTechnical"}},
		"IdentityLockTokenLineage":   {{waitAccount, "token.insertSpec.lineageCheck"}},
		"IdentityLockTokenTree":      {{waitAccount, "token.revokeTokenTree, token.Service.revokeTree"}},
		"IdentityTokenHeld":          {{waitAccount, "token.Held"}},
		"LockBreakGlassPrincipal":    {{waitNoRequest, "session.Store.EndBreakGlassOfUndeclaredKeys"}, {waitAccount, "oidc.pgLedger.record, session.Store.EndBreakGlassTx"}},
		"LockPrincipal":              {{waitAccount, "session.Store.Create, session.Store.EndExcept, session.Store.EndForPrincipal, session.Store.EndOne"}},
		"SessionHoldRows":            {{waitAccount, "session.Held"}},

		// A lock the transaction took before this one words the wait, or lets nobody through whom this one would meet.
		"HoldExposureRowsForPublish": {{waitOrdered, "repository.committedExposure.readRemotes"}},
		"HoldRepositoryForPublish":   {{waitOrdered, "repository.holdSettings"}},
		"UploadLockAddressed":        {{waitOrdered, "uploads.pgRows.insert"}},

		// One package, file or document in a write of its own: the statements after it that also write wait at the same rows.
		"AnsibleLockVersion":                {{waitContent, "ansible.lockForSignature"}},
		"AnsibleRemoteStoredDocuments":      {{waitContent, "ansible.remoteStore.StoredDocuments"}},
		"CargoHoldRemoteIndex":              {{waitContent, "cargo.Store.IndexDigest"}},
		"ComposerHoldRemoteDocument":        {{waitContent, "composer.Store.HoldDocumentDigest"}},
		"ConanHoldRemoteDocument":           {{waitContent, "conan.Store.HoldDocumentDigest"}},
		"ConanLockRevisions":                {{waitContent, "conan.Store.DropEmptied"}},
		"DebHoldCachedFile":                 {{waitNoRequest, "deb.Store.putCached"}},
		"DebLockBinary":                     {{waitContent, "deb.localStore.leaveRow"}},
		"HexHeldReplaced":                   {{waitContent, "hex.Store.HeldReplaced"}},
		"LockBlobForMark":                   {{waitNoRequest, "reconcile.run.claim, reconcile.run.record, scrub.PGLedger.Whole"}, {waitContent, "blob.pgRows.LockForMark"}},
		"LockBlobShare":                     {{waitContent, "blob.pgRows.LockShare"}},
		"LockFolderExclusive":               {{waitContent, "items.removeFolderIfEmpty"}},
		"LockFoldersShared":                 {{waitContent, "items.lockAncestors"}},
		"LockLiveItem":                      {{waitNoRequest, "items.linkGenerated"}, {waitContent, "items.Store.clearPath, items.Store.CreateFolder, items.Store.linkFile, items.Store.linkTaken, items.Store.propertyRows"}},
		"LockLivePaths":                     {{waitContent, "items.heldPaths, items.Store.lockPurged"}},
		"LockMoveSources":                   {{waitContent, "items.lockSources"}},
		"LockPackage":                       {{waitNoRequest, "conan.unfinishedLocked, layersweep.Sweep.remove, marks.replay, maven.Sweeper.sweepBuilds, npm.replaying.read, oci.Sweeper.untaggedName"}, {waitContent, "ansible.lockForSignature, ansible.writeArchive, ansible.writeVersionDocs, packages.Describe, packages.Writer.EnsureLocked, packages.Writer.Held"}},
		"LockPackageOfVersion":              {{waitContent, "packages.Writer.LockPackageOf"}},
		"LockPackagesOfNames":               {{waitNoRequest, "store.Eval.LockPackages"}, {waitContent, "nuget.Store.writeRewrites, terraform.lockPackages"}},
		"LockPackagesOfVersions":            {{waitContent, "items.lockDeleted, items.Store.untrashVersions"}},
		"LockRemovedItems":                  {{waitContent, "items.lockDeleted"}},
		"LockSidecarFile":                   {{waitContent, "items.Store.DeclareSidecar"}},
		"NPMReadTags":                       {{waitNoRequest, "npm.repairTags, npm.replaying.tags"}, {waitContent, "npm.Store.Publish, npm.Store.Tags"}},
		"NPMRemoteLockPackage":              {{waitContent, "npm.Store.ApplyFill"}},
		"OCILockExistingItems":              {{waitContent, "oci.Store.ExistingItems"}},
		"OllamaLockExistingItems":           {{waitContent, "ollama.Store.ExistingItems"}},
		"OwnershipLockState":                {{waitContent, "authz.readOwnership"}},
		"ProxyEntryLock":                    {{waitContent, "proxy.fetcher.enterAliases, proxy.fetcher.entryWriter, proxy.fetcher.fillLink, proxy.fetcher.versionsDeleted"}},
		"PubHoldRemoteListing":              {{waitContent, "pub.Store.ListingDigest"}},
		"PubLockPackage":                    {{waitContent, "pub.Store.LockPackage"}},
		"PyPIHoldRemotePage":                {{waitContent, "pypi.Store.HoldPageDigest"}},
		"RemoteDownloadClientFailureLatest": {{waitContent, "queue.PGStore.ClientFailure"}},
		"RereadLockItem":                    {{waitContent, "reread.Files.Lock"}},
		"RubyGemsHoldRemoteDocument":        {{waitContent, "rubygems.Store.HoldDocumentDigest"}},
		"RubyGemsLockGem":                   {{waitContent, "rubygems.Store.LockGem"}},
		"ShareCopyDocuments":                {{waitContent, "items.lockSources"}},
		"ShareCopySources":                  {{waitContent, "items.lockSources"}},
		"SigningLockCurrentShared":          {{waitContent, "store.HoldCurrent"}},
		"TerraformShareSigners":             {{waitNoRequest, "terraform.Store.reindexKeys, terraform.Store.ResignStep"}, {waitContent, "terraform.Store.PutSignatures"}},

		// The token exchange answers with the reasons of R-CI-008: a wait for a row that runs out is its database_unavailable, for a job that
		// repeats the request, and its caller is not told that an issuer is being changed.
		"CiIssuerByIDShare":         {{waitExchange, "ci.Service.LockShareTx"}},
		"CiMappingsOfIssuerIDShare": {{waitExchange, "ci.MappingService.SetTx"}},

		// Whether a delivery whose commit had no answer stored its batch: a wait that runs out leaves the commit's error as the answer.
		"BastionUsageReportStored": {{waitUnsaid, "bastionmain.Intake.storedBatch"}},
	}
}
