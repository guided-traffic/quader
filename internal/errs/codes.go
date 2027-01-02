package errs

import "github.com/guided-traffic/quader/internal/bastion/iface"

// Codes are stable snake_case identifiers and part of the API contract: a code
// is never reused or renamed within an API major version (R-ARCH-025). This file
// is the single registry; the problem catalog served under
// /api/v1/problems/<code> is generated from Codes().

// Generic codes, one per kind. A component that has no more specific code uses
// the one of its kind.
const (
	CodeInternal           = "internal"
	CodeInvalid            = "malformed_request"
	CodeValidation         = "validation_failed"
	CodeUnauthenticated    = "unauthenticated"
	CodeForbidden          = "forbidden"
	CodeNotFound           = "not_found"
	CodeMethodNotAllowed   = "method_not_allowed"
	CodeConflict           = "conflict"
	CodePreconditionFailed = "precondition_failed"
	CodeTooLarge           = "payload_too_large"
	CodeUnsupported        = "unsupported_media_type"
	CodeRateLimited        = "rate_limited"
	CodeQuotaExceeded      = "quota_exceeded"
	CodeUnavailable        = "unavailable"
	CodeUpstreamFailed     = "upstream_failed"
	CodeUpstreamTimeout    = "upstream_timeout"
)

// Specific codes named by the specification.
const (
	CodeRepositoryNotFound  = "repository_not_found"
	CodeDatabaseUnavailable = "database_unavailable"
	CodeEgressDenied        = "egress_denied"
	CodeKeyRingIncompatible = "key_ring_incompatible"
	CodeObjectStoreUnavail  = "object_store_unavailable"
	CodeShuttingDown        = "shutting_down"
	CodeServerBusy          = "server_busy"
	CodeDatabaseTimeout     = "database_timeout"
	// CodeHandlerTimeout: a synchronous handler of the management API did not answer within api.handler_timeout (R-API-017).
	CodeHandlerTimeout     = "handler_timeout"
	CodeMisdirectedRequest = "misdirected_request"
	// CodeNotImplemented answers a domain operation whose implementation is not written yet.
	CodeNotImplemented = "not_implemented"
	// CodeUploadStagingLimit refuses a start or a chunk of an upload session while the caller's open sessions stage
	// storage.uploads.max_staged_bytes across every repository and replica (storage.md R-STOR-011, H-590).
	CodeUploadStagingLimit = "upload_staging_limit"
	// The refusals of an upload session (storage.md R-STOR-011, R-STOR-117), answered by every format that takes sessions; each format
	// renders them in its protocol's shape (OCI's and Ollama's BLOB_UPLOAD_UNKNOWN, BLOB_UPLOAD_INVALID, DIGEST_INVALID, SIZE_INVALID).
	// CodeUploadUnknown: the session does not exist for the request.
	CodeUploadUnknown = "upload_unknown"
	// CodeUploadInvalid: a chunk not at the received count or of a session another request holds (416), or a chunk whose range the
	// format cannot read (400).
	CodeUploadInvalid = "upload_invalid"
	// CodeUploadDigestInvalid: the received bytes do not hash to the digest the closing request names; the session stays open.
	CodeUploadDigestInvalid = "upload_digest_invalid"
	// CodeUploadTooLarge: the session would receive more than its bound or than its start declared; the session is aborted.
	CodeUploadTooLarge = "upload_too_large"
	// The refusals of the usage limits (usage-and-limits.md R-LIM-020, R-LIM-025): a 429 with Retry-After and the members figure,
	// limit, windowSeconds, place and retryAfterSeconds; rate_limited is the request figures' (internal/limits).
	CodeDownloadLimitReached     = "download_limit_reached"
	CodeUpstreamLimitReached     = "upstream_limit_reached"
	CodeTooManyParallelTransfers = "too_many_parallel_transfers"
	CodeCallerBlocked            = "caller_blocked"
	// The refusals of the limits' rules, profiles and blocks (usage-and-limits.md R-LIM-016, R-LIM-025, R-LIM-031 to R-LIM-033).
	CodeLimitAboveMaximum = "limit_above_maximum"
	CodeInvalidFigure     = "invalid_figure"
	CodeInvalidWho        = "invalid_who"
	CodeAssignmentExists  = "assignment_exists"
	CodeAssignmentLimit   = "assignment_limit_reached"
	CodeAssignmentBuiltin = "assignment_builtin"
	CodeProfileInUse      = "profile_in_use"
	CodeProfileBuiltin    = "profile_builtin"
	CodeProfileImmutable  = "profile_immutable"
	CodeBlockEnded        = "block_ended"
	// CodePackageExists: a restore from the trash of a package whose name was created again since (huggingface.md Q-HF-80).
	CodePackageExists = "package_exists"
	// CodeHuggingFaceTooManyRefs: huggingface_too_many_refs (Unprocessable), a new branch or tag, or a restore from the trash, that would
	// bring a model or a dataset above 10,000 branches and tags (huggingface.md Q-HF-185).
	CodeHuggingFaceTooManyRefs = "huggingface_too_many_refs"
)

// Codes of the M1 areas. Each area adds its constants only inside its own
// markers and takes its range from docs/developer/m1-contracts.md; a code is
// never reused or renamed (R-ARCH-025). Write a `const (...)` block or single
// constants between the markers.

// >>> M1 audit

// CodeInvalidAuditRange is a query or export range the audit API refuses: a missing
// bound, an end before the start, or an export longer than 400 days (R-OPS-017).
const CodeInvalidAuditRange = "invalid_audit_range"

// <<< M1 audit
//
// >>> M1 api
const (
	CodeInvalidCursor        = "invalid_cursor"
	CodeInvalidHeader        = "invalid_header"
	CodeAlreadyExists        = "already_exists"
	CodeIdempotencyInFlight  = "idempotency_in_progress"
	CodeIdempotencyKeyReused = "idempotency_key_reused"
	CodePreconditionRequired = "precondition_required"
	CodeReservedName         = "reserved_name"
	CodeManagedByConfig      = "managed_by_config"
)

// <<< M1 api
//
// >>> M1 identity
const (
	CodeInvalidToken = "invalid_token"
	// CodeInvalidGrant: the download grant in a URL's query is malformed, altered, of an unknown key, expired, names a token that is
	// no longer valid, or stands on a route that declares none (endpoints.md R-EP-021).
	CodeInvalidGrant          = "invalid_grant"
	CodeCredentialsRequired   = "credentials_required"
	CodeInvalidCredentials    = "invalid_credentials" //nolint:gosec // G101: an error code, not a credential
	CodePrincipalDisabled     = "principal_disabled"
	CodeInvalidScope          = "invalid_scope"
	CodeInvalidTTL            = "invalid_ttl"
	CodeTTLExceedsMaximum     = "ttl_exceeds_maximum"
	CodeLoginRegistryNotFound = "login_registry_not_found"
	CodeDefaultAboveMaximum   = "default_above_maximum"
	CodeExceedsCeiling        = "exceeds_ceiling"
	CodeNonExpiringNotAllowed = "non_expiring_not_allowed"
	CodeNonExpiringRestricted = "non_expiring_restricted"
	CodePATNotAllowed         = "pat_not_allowed"
	CodeCITokenRestricted     = "ci_token_restricted" //nolint:gosec // G101: an error code, not a credential
	CodeTokenAlreadyIssued    = "token_already_issued"
	CodeTokenLimitReached     = "token_limit_reached" //nolint:gosec // G101: an error code, not a credential
	// CodeTechnicalTokenActive: a new secret for a technical token that has a live one (R-AUTH-045); rotation renews it.
	CodeTechnicalTokenActive = "technical_token_active" //nolint:gosec // G101: an error code, not a credential
	// CodeTechnicalTokenLimitReached: the account holds auth.tokens.max_technical_tokens_per_account technical tokens.
	CodeTechnicalTokenLimitReached = "technical_token_limit_reached" //nolint:gosec // G101: an error code, not a credential
	// CodeServiceAccountLimitReached: the project holds the most service accounts a project holds, its repositories' included.
	CodeServiceAccountLimitReached = "service_account_limit_reached"
	CodeDerivationExceedsParent    = "derivation_exceeds_parent"
	CodeDescriptionRequired        = "description_required"
	CodeNotAToken                  = "not_a_token"
	CodeManagedBySCIM              = "managed_by_scim"
	// CodePublicNotAllowed: a write sets a visibility level to public while the default endpoint admits no request without a
	// credential (409, R-AUTHZ-033 rule 5).
	CodePublicNotAllowed = "public_not_allowed"
	// CodeVisibilityLevelRestricted: a caller who is not an administrator chooses a level the installation restricts to
	// administrators for a project or a part of a repository (403, R-AUTHZ-037).
	CodeVisibilityLevelRestricted = "visibility_level_restricted"
	CodeAutoJoinAdminConflict     = "auto_join_admin_conflict"
	CodeAutoJoinMemberConflict    = "auto_join_member_conflict"
	CodeUsernameInvalid           = "username_invalid"
	// CodeSubjectOrEmailRequired: a pending identity link at a provider with a public issuer for a user without an e-mail address
	// and without a subject, which no first sign-in could claim (422, R-AUTH-016, Q-AUTH-667).
	CodeSubjectOrEmailRequired = "subject_or_email_required"
	// CodeIdentityAlreadyLinked: the subject of an identity link of a new user is linked to another user at the provider's issuer
	// (409, R-AUTH-016).
	CodeIdentityAlreadyLinked = "identity_already_linked"
)

// <<< M1 identity
//
// >>> M1 login

// Codes of the login, the UI session and the break-glass account (R-AUTH-002,
// R-AUTH-005, R-AUTH-006, R-AUTH-011, R-AUTH-012, R-AUTH-014, R-AUTH-038).
const (
	CodeSessionExpired           = "session_expired"
	CodeReauthenticationRequired = "reauthentication_required"
	CodeCSRFFailed               = "csrf_failed"
	CodeProviderUnavailable      = "provider_unavailable"
	CodeBreakGlassRestricted     = "break_glass_restricted"
	CodeBreakGlassImmutable      = "break_glass_immutable"
	CodeBreakGlassRotating       = "break_glass_rotating"
	CodeLocalLoginDisabled       = "local_login_disabled"
	CodeBreakGlassLocked         = "break_glass_locked"
	// CodeSecurityKeyRequired: a security key is declared for the local administrator and the sign-in carries no assertion
	// (R-AUTH-048, 401).
	CodeSecurityKeyRequired = "security_key_required"
	// CodeSecurityKeyNotDeclared: a challenge was asked for while no security key is declared (R-AUTH-048, 409).
	CodeSecurityKeyNotDeclared = "security_key_not_declared"
)

// Codes of connected accounts at CI providers (identity-and-authentication.md R-AUTH-047).
const (
	// CodeSessionRequired: an operation that only a person in a UI session takes, called with a token (403): a connected account's
	// access, sealed with the session cookie; the approval of a command-line login; a link to a stored file (storage.md Q-STOR-644).
	CodeSessionRequired = "session_required"
	// CodeCIHostUnknown: a CI snippet for which no host can be named that serves what the job needs and takes its token (409).
	CodeCIHostUnknown = "ci_host_unknown"
	// CodeCIProviderTokenOnly: a connect through an app at a connection without an app registration (409).
	CodeCIProviderTokenOnly = "ci_provider_token_only"
	// CodeCIProviderAppOnly: a pasted token at a connection with an app registration (409).
	CodeCIProviderAppOnly = "ci_provider_app_only"
	// CodeCIProviderTokenRejected: the provider refused the pasted token (422).
	CodeCIProviderTokenRejected = "ci_provider_token_rejected" //nolint:gosec // G101: a problem code, not a credential
	// CodeCIProviderUnavailable: the provider did not answer, or answered with an error (502).
	CodeCIProviderUnavailable = "ci_provider_unavailable"
	// CodeConnectRequired: a browse call while this sign-in holds no access to the account, or the provider no longer accepts
	// it; the problem names the connection and, for an app, the start URL of a connect (409, R-CI-038).
	CodeConnectRequired = "connect_required"
	// CodeCIProviderSSORequired: GitHub refuses an organization's data until the user authorizes the app for its SAML single
	// sign-on (403, R-CI-038).
	CodeCIProviderSSORequired = "ci_provider_sso_required"
	// CodeCIProviderRateLimited: the provider limits the account's requests; Retry-After and retryAt name its time (429).
	CodeCIProviderRateLimited = "ci_provider_rate_limited"
	// CodePickNotSupported: a pick names a role the issuer's CI system has no claim for (422, R-CI-038).
	CodePickNotSupported = "pick_not_supported"
)

// <<< M1 login
//
// >>> M1 authz

// Codes of authorization (R-AUTHZ-016, R-AUTHZ-021, R-AUTHZ-022, R-AUTHZ-030,
// R-AUTHZ-032). The 422 codes name a rule of a policy entry or a role binding.
const (
	CodeAuthzStale        = "authz_stale"
	CodeAuthzEpochUnknown = "authz_epoch_unknown"
	CodeRoleNotAllowed    = "role_not_allowed"
	CodeActionNotAllowed  = "action_not_allowed"
	CodeInvalidPattern    = "invalid_pattern"
)

// CodeRoleBindingManagedByConfiguration refuses to remove a role binding that
// authz.role_bindings declares (R-AUTHZ-010, Q-AUTHZ-170).
const CodeRoleBindingManagedByConfiguration = "role_binding_managed_by_configuration"

// CodeExternalCannotIssue: an external caller (R-AUTH-044), through its session or any of its tokens, issues no technical token
// and no new secret of one and writes no CI mapping (403, authorization.md Q-AUTHZ-428): what it issued could read every internal
// repository, which the caller itself does not read.
const CodeExternalCannotIssue = "external_cannot_issue"

// CodePolicyLimitReached: the write would take a project past the bound on its permission policies or on their patterns together
// (authz.maxProjectPolicies, maxProjectPatterns; authorization.md R-AUTHZ-021).
const CodePolicyLimitReached = "policy_limit_reached"

// CodeRepositoryLimitReached: a create or a move would take a project past the most repositories a project holds
// (repository.MaxProjectRepositories; repositories-and-proxy.md R-REPO-009, R-REPO-060).
const CodeRepositoryLimitReached = "repository_limit_reached"

// <<< M1 authz
//
// >>> M5a projects

// Codes of projects and delegated administration (R-AUTHZ-026, Q-AUTHZ-174 to
// Q-AUTHZ-185). The 422 codes also appear as errors[].code of validation_failed.
const (
	// CodeRepositoryOutsideProject: a project policy selector, an inline grant of a project's CI
	// mapping, a virtual member or the deployment target of a project's repository names a repository
	// that is not in the project. An unknown key answers the same, so the answer never
	// tells whether a repository outside the project exists.
	CodeRepositoryOutsideProject = "repository_outside_project"
	// CodeProjectAccountNotGroupable: a project service account as a group member.
	CodeProjectAccountNotGroupable = "project_account_not_groupable"
	// CodeProjectNotEmpty: a delete of a project that still has repositories (also
	// those being deleted), service accounts or CI mappings.
	CodeProjectNotEmpty = "project_not_empty"
	// CodeRepositoryInUse: a move of a repository that an object of its project still references (a virtual
	// repository's member list or pin rule, a project policy entry, a CI mapping grant, a deployment target).
	CodeRepositoryInUse = "repository_in_use"
	// CodeSecretValueRequired: a write keeps a stored credential while it changes
	// where that credential goes (Q-REPO-503, Q-REPO-740), or a project Owner's remote
	// section or unsaved upstream test names a secret reference other than the stored
	// one (Q-REPO-127).
	CodeSecretValueRequired = "secret_value_required"
	// CodeOutboundPathRestricted: a project Owner's remote section chooses
	// outboundProxy.mode direct, a sourceNetwork or privateAddresses true, or keeps the
	// stored ones while it changes the url or adds an extra host (Q-REPO-128, R-GENERIC-033).
	CodeOutboundPathRestricted = "outbound_path_restricted"
)

// <<< M5a projects
//
// >>> M4 ci

// Codes of the GitLab CI OIDC federation (R-CI-002, R-CI-010 to R-CI-014, R-CI-022). The 422 codes
// also appear as errors[].code of validation_failed with the pointer of the member. The reasons of
// the exchange itself (R-CI-008) are not codes of this registry: the exchange answers the OAuth error
// response, whose `reason` lives in internal/ci/reason.
const (
	// CodeCINotImplemented answers an operation of the CI federation whose work package is not built
	// yet; it leaves with the last stub.
	CodeCINotImplemented = "ci_not_implemented"
	// CodePinRequired: a mapping of a public issuer has no equals or in leaf on a pin claim.
	CodePinRequired = "pin_required"
	// CodePinClaimNotImmutable: pin_claims names a claim that is not an immutable ID.
	CodePinClaimNotImmutable = "pin_claim_not_immutable"
	// CodePublicIssuerRequired: public_issuer false on an issuer URL that is public by construction.
	CodePublicIssuerRequired = "public_issuer_required"
	// CodeBrowseProviderInvalid: an issuer's browse_provider names no declared connection, a connection of another CI system than
	// the issuer's, or the issuer's CI system has no picker (R-CI-038).
	CodeBrowseProviderInvalid = "browse_provider_invalid"
	// CodeIssuerManagedByConfiguration: a write of an issuer that ci.issuers declares.
	CodeIssuerManagedByConfiguration = "issuer_managed_by_configuration"
	// CodeDiscoveryUnreachable, CodeIssuerMismatch, CodeNoUsableKeys, CodeAlgorithmsNotOffered: the
	// validation of a created issuer (R-CI-002, R-CI-003).
	CodeDiscoveryUnreachable = "discovery_unreachable"
	CodeIssuerMismatch       = "issuer_mismatch"
	CodeNoUsableKeys         = "no_usable_keys"
	CodeAlgorithmsNotOffered = "algorithms_not_offered"
	// The save-time rules of a mapping (R-CI-010, R-CI-011, R-CI-013, R-CI-014).
	CodeConditionInvalid         = "condition_invalid"
	CodeCatchAllCondition        = "catch_all_condition"
	CodeUnprotectedWrite         = "unprotected_write"
	CodeUnpinnedWrite            = "unpinned_write"
	CodeEmptyGrant               = "empty_grant"
	CodeTemplateInvalid          = "template_invalid"
	CodeTemplateUnanchored       = "template_unanchored"
	CodeUnknownPolicy            = "unknown_policy"
	CodeUnknownGroup             = "unknown_group"
	CodeMappingLimitReached      = "mapping_limit_reached"
	CodePriorityTaken            = "priority_taken"
	CodeUnconfirmedWriteUnpinned = "unconfirmed_write_unpinned"
	// The save rules of an issuer's every-job mapping (R-CI-039): only on an issuer that is not public, read only, and the
	// node {"everyJob": true} as its whole condition and nowhere else.
	CodeEveryJobOnPublicIssuer = "every_job_on_public_issuer"
	CodeEveryJobReadOnly       = "every_job_read_only"
	CodeEveryJobTierOnly       = "every_job_tier_only"
	// CodeGroupsNotAllowedInProject: a project Owner's mapping lists groups, which are
	// global grants (Q-CI-26). CodePolicyOutsideProject: it names a policy that is not the project's.
	CodeGroupsNotAllowedInProject = "groups_not_allowed_in_project"
	CodePolicyOutsideProject      = "policy_outside_project"
	// CodeIssuerNotAvailable: a project-tier mapping is created or replaced on an issuer that no administrator made
	// available to projects (R-CI-035).
	CodeIssuerNotAvailable = "issuer_not_available"
	// CodeMappingsUnpinned: an issuer change (public_issuer switched on, a claim removed from pin_claims) would
	// leave mappings that the pin rules of a save refuse now (Q-CI-50); the problem lists them in `mappings`.
	CodeMappingsUnpinned = "mappings_unpinned"
	// CodeMappingsWidened: a policy write would give CI mappings that the policy or one of its groups lists writes that
	// their save rules refuse (R-CI-013); the problem names the mappings in `mappings` that the caller may read.
	CodeMappingsWidened = "mappings_widened"
	// CodeOutsideDelegation: a mapping of a delegation's tier pins no ID of the delegation, grants on a repository or an
	// action outside it, names a policy or a group, or exceeds its lifetime bound (R-CI-023); 403 with errors[].
	CodeOutsideDelegation = "outside_delegation"
	// CodeMappingsOutsideDelegation: a delegation change would leave mappings of its tier outside the new bounds
	// (R-CI-023, Q-CI-96); the problem lists them in `mappings`.
	CodeMappingsOutsideDelegation = "mappings_outside_delegation"
	// CodeOutsideOwnRights: a mapping of a project's tier that a Maintainer saves, replaces or deletes grants beyond what the
	// Maintainer holds itself (R-CI-019, Q-CI-98); 403 with errors[].
	CodeOutsideOwnRights = "outside_own_rights"
	// The save rules of the grant kinds derived from the job's subject (R-CI-024, Q-CI-99 to Q-CI-103).
	CodeDerivedGrantNotAllowedInTier = "derived_grant_not_allowed_in_tier"
	CodeUnknownServiceAccount        = "unknown_service_account"
	CodeUnknownLoginProvider         = "unknown_login_provider"
	CodeLoginProviderIssuerMismatch  = "login_provider_issuer_mismatch"
	CodeClaimGroupsOnPublicIssuer    = "claim_groups_on_public_issuer"
	CodeClaimGroupsAllowedUnanchored = "claim_groups_allowed_unanchored"
)

// <<< M4 ci
//
// >>> M4b vulnerabilities

// Codes of the vulnerability scanning (R-VULN-004, R-VULN-005, R-VULN-012, R-VULN-013, R-VULN-015 to R-VULN-017,
// R-VULN-020). The first six are answers of the download path and the API; the sync codes are the `code` of the problem
// object a failed run records in vuln_source_state.last_error (R-ARCH-023), never an answer to a request.
const (
	// CodeVulnerabilityBlocked: the download of a version is refused because a finding blocks it (403, R-VULN-015).
	CodeVulnerabilityBlocked = "vulnerability_blocked"
	// CodeVulnerabilityDataMissing: refused because the ecosystem's advisory data was never imported and the repository
	// sets onMissingData block (403, R-VULN-015).
	CodeVulnerabilityDataMissing = "vulnerability_data_missing"
	// CodeVulnerabilityDataUnavailable: the npm audit before the npm advisory data is complete (503, R-VULN-017).
	CodeVulnerabilityDataUnavailable = "vulnerability_data_unavailable"
	// CodeVulnerabilityWeakeningRefused: a project Owner's write of a repository would weaken the member
	// `vulnerabilities` and the caller holds neither repositories:write-config nor vulnerabilities:triage (403, R-VULN-002).
	CodeVulnerabilityWeakeningRefused = "vulnerability_weakening_refused"
	// CodeFindingNotConfirmed: blocked is set on a finding that is not confirmed (409, R-VULN-012).
	CodeFindingNotConfirmed = "finding_not_confirmed"
	// CodeFindingResolved: a status change of a resolved vulnerability finding (409, R-VULN-013), or the acknowledgement of a resolved
	// finding of a damaged copy (409, storage.md R-STOR-111).
	CodeFindingResolved = "finding_resolved"
	// CodeStatusNotSettable: a person sets resolved (422, R-VULN-012).
	CodeStatusNotSettable = "status_not_settable"
	// CodeExportTooLarge: an export that would exceed vulnerabilities.export.max_rows (422, R-VULN-020).
	CodeExportTooLarge = "export_too_large"

	// The error codes of a failed sync run (R-VULN-004, R-VULN-005).
	// CodeArchiveTooLarge: the archive is larger than max_archive_size.
	CodeArchiveTooLarge = "archive_too_large"
	// CodeArchiveDigestMismatch: the MD5 of the received bytes differs from x-goog-hash.
	CodeArchiveDigestMismatch = "archive_digest_mismatch"
	// CodeArchiveLimit: the archive crossed a limit of untrusted.NewZip (entries, record size, ratio, total, names).
	CodeArchiveLimit = "archive_limit"
	// CodeTooManyInvalidRecords: more than 1 % of a full sync's records were rejected.
	CodeTooManyInvalidRecords = "too_many_invalid_records"
	// CodeShrinkRefused: a full sync would delete more than max_shrink of the stored records.
	CodeShrinkRefused = "shrink_refused"
	// CodeMirrorRepositoryInvalid: mode repository names a repository that is not a generic local one.
	CodeMirrorRepositoryInvalid = "mirror_repository_invalid"
	// The codes of a run of vuln-sync-trivy-db that cannot use the database's repository (R-VULN-044, Q-VULN-174).
	// CodeDatabaseRepositoryInvalid: the repository does not exist, is not of the format oci, or is virtual.
	CodeDatabaseRepositoryInvalid = "database_repository_invalid"
	// CodeDatabaseRepositoryOff: the repository is disabled.
	CodeDatabaseRepositoryOff = "database_repository_off"
	// CodeDatabaseMissing: the repository does not hold the image at the tag, or its manifest has no layer of the database.
	CodeDatabaseMissing = "database_missing"
	// The codes of a run that ended before its sync did, other than by a drain (Q-VULN-80).
	// CodeSyncLeaseLost: the worker lost the lease of the run's job and stopped the run.
	CodeSyncLeaseLost = "sync_lease_lost"
	// CodeSyncPanicked: the run stopped on a panic of its handler.
	CodeSyncPanicked = "sync_panicked"
	// CodeSyncCancelled: an operator cancelled the run's job; the one code that does not count as a failure.
	CodeSyncCancelled = "sync_cancelled"
	// CodeSyncInterrupted: the run's context ended for another reason, such as the timeout of its job.
	CodeSyncInterrupted = "sync_interrupted"
	// CodeSyncWorkerLost: the worker of the run died, and the reaper ended the run's job (Q-VULN-16510).
	CodeSyncWorkerLost = "worker_lost"
)

// <<< M4b vulnerabilities
//
// >>> malware

// Codes of the malware scanning (malware-scanning.md R-MAL-016, R-MAL-020 to R-MAL-022). The first three are the gate's answers
// on every download route, rendered by each format in its client's shape; the others are answers of the management API.
const (
	// CodeMalwareFound: the blob of the download is infected and no release passes it (403, R-MAL-013).
	CodeMalwareFound = "malware_found"
	// CodeMalwareNotChecked: the gate is strict and the blob is unscannable or failed (403, R-MAL-013).
	CodeMalwareNotChecked = "malware_not_checked"
	// CodeMalwareCheckPending: the gate is strict and the verdict did not arrive within malware.download_wait (503, R-MAL-014).
	CodeMalwareCheckPending = "malware_check_pending"
	// CodeMalwareWeakeningRefused: a project Owner's write switches a repository's member malware off (403, R-MAL-020).
	CodeMalwareWeakeningRefused = "malware_weakening_refused"
	// CodeNothingToRelease: a release of a blob whose verdict is pending or clean (409, R-MAL-021).
	CodeNothingToRelease = "nothing_to_release"
	// CodeAlreadyReleased: a release of a blob a release already passes (409, R-MAL-021).
	CodeAlreadyReleased = "already_released"
	// CodeMalwareNotEnabled: an operation that needs the scanning while malware.enabled is false (409, Q-MAL-47).
	CodeMalwareNotEnabled = "malware_not_enabled"
)

// <<< malware
//
// >>> download-links

// CodeConnectionUnavailable: a test link of a connection that is failing on the replica, its circuit open or its probe not written
// (409, storage.md R-STOR-074).
const CodeConnectionUnavailable = "connection_unavailable"

// <<< download-links
//
// >>> signatures

// Codes of signatures on artifacts (signatures.md R-SIG-016, R-SIG-019, R-SIG-020, R-SIG-034): answers of the management API. A refused
// anchor material is 422 validation_failed with errors[].code invalid_value or secret_material at the member (R-SIG-015).
const (
	// CodeAnchorManaged: a write of a shipped anchor's material or of an anchor of the Helm values (409, R-SIG-016).
	CodeAnchorManaged = "anchor_managed"
	// CodeAnchorExists: an anchor with the key exists in the scope (409, R-SIG-015).
	CodeAnchorExists = "anchor_exists"
	// CodeAnchorLimitReached: a project that holds the most trust anchors it takes (409, R-SIG-019).
	CodeAnchorLimitReached = "anchor_limit_reached"
	// CodeProjectAnchorsDisabled: a write of a project anchor while the switch is off (403, R-SIG-019).
	CodeProjectAnchorsDisabled = "project_anchors_disabled"
	// CodeBlockExists: a block of the same signer exists (409, R-SIG-020).
	CodeBlockExists = "block_exists"
	// CodeSignaturesNotEnabled: an operation that needs the signatures while signatures.enabled is false (409, R-SIG-040).
	CodeSignaturesNotEnabled = "signatures_not_enabled"
	// CodeSignatureNotVerified: a repository that serves only artifacts with a verified signature refuses the download; the member reason
	// says why (403, R-SIG-062, R-SIG-068).
	CodeSignatureNotVerified = "signature_not_verified"
	// CodeSignatureCheckPending: the signatures of the download were not judged within signatures.gate.download_wait (503, R-SIG-067).
	CodeSignatureCheckPending = "signature_check_pending"
	// CodeSignatureWeakeningRefused: a project Owner's write weakens a repository's gate of signatures (403, R-SIG-061).
	CodeSignatureWeakeningRefused = "signature_weakening_refused"
)

// Codes of Quader's signing identity (signatures.md R-SIG-047, R-SIG-048, R-SIG-055, Q-SIG-146): answers of its management operations.
const (
	// CodeSigningIdentityManaged: the Helm values name the signing identity; uploads, key requests and removals are refused (409).
	CodeSigningIdentityManaged = "signing_identity_managed"
	// CodeSigningIdentityPending: a signing key is pending (409).
	CodeSigningIdentityPending = "signing_identity_pending"
	// CodeSigningKeyMismatch: the certificate is not for the pending key (422).
	CodeSigningKeyMismatch = "signing_key_mismatch"
	// CodeSigningNoPendingKey: a certificate was uploaded while no key is pending (409).
	CodeSigningNoPendingKey = "signing_no_pending_key"
	// CodeSigningIdentityAnnounced: another identity waits for its switch (409).
	CodeSigningIdentityAnnounced = "signing_identity_announced"
	// CodeSigningIdentityNotPrevious: only a previous identity can be retired (409).
	CodeSigningIdentityNotPrevious = "signing_identity_not_previous"
	// CodeSigningKeyInUse: the current or the announced identity has the same key (409).
	CodeSigningKeyInUse = "signing_key_in_use"
	// CodeSigningIdentityExists: the certificate is a stored identity's (409).
	CodeSigningIdentityExists = "signing_identity_exists"
)

// <<< signatures
//
// >>> remote curation

// Codes of the curation of a remote repository (remote-curation.md R-CUR-004 to R-CUR-016). not_allowed_in_repository is the answer of
// a delivery rule on every download route, rendered by each format in its client's shape (R-CUR-004); the others are answers of the
// management API.
const (
	// CodeNotAllowedInRepository: the repository's delivery rules do not deliver the package or version (403, R-CUR-004).
	CodeNotAllowedInRepository = "not_allowed_in_repository"
	// CodeTooManyRules: a rule beyond proxy.delivery.max_rules, or a 101st section rule, of a repository (422, R-CUR-006).
	CodeTooManyRules = "too_many_rules"
	// CodeInvalidVersion: a version the repository's format cannot read (422, R-CUR-006).
	CodeInvalidVersion = "invalid_version"
	// CodeInvalidName: a package name the repository's format refuses, in a delivery rule (422, R-CUR-006).
	CodeInvalidName = "invalid_name"
	// CodeCatalogueNotOffered: a catalogue call the upstream of the repository does not answer, such as a search where it has none
	// (400, R-CUR-009).
	CodeCatalogueNotOffered = "catalogue_not_offered"
	// CodeCatalogueNotFound: the upstream does not have the package looked up (404, R-CUR-009).
	CodeCatalogueNotFound = "catalogue_not_found"
	// CodeCatalogueNotIndexed: the package looked up is in none of the indexes Quader has read of an upstream that looks no name up
	// (Debian, RPM, apk); the extension indexes counts them (404, R-CUR-029, Q-CUR-287).
	CodeCatalogueNotIndexed = "catalogue_not_indexed"
	// CodeCatalogueBudgetExhausted: the catalogue's budget of the repository or of the person is used up, or the upstream rate limits
	// Quader (429, R-CUR-008).
	CodeCatalogueBudgetExhausted = "catalogue_budget_exhausted"
	// CodeCatalogueAnswerTooLarge: an upstream answer exceeds a bound of the catalogue; the detail names the bound (502, R-CUR-008).
	CodeCatalogueAnswerTooLarge = "catalogue_answer_too_large"
	// CodeOffline: the remote repository is offline, so the upstream catalogue sends no request (409, R-CUR-008).
	CodeOffline = "offline"
	// CodeDownloadQueueFull: the repository's queue holds proxy.downloads.max_waiting_per_repository waiting rows (429, R-CUR-011).
	CodeDownloadQueueFull = "download_queue_full"
	// CodeAlreadyQueued: a download of the version is waiting or running; the answer names its row (409, R-CUR-010).
	CodeAlreadyQueued = "already_queued"
	// CodeIndexReadFailed: a read of the level's index failed within the hour, so a start of that level answers the failed row instead of a
	// new one, until the hour ends or the person tries again explicitly (409, remote-curation.md Q-CUR-301).
	CodeIndexReadFailed = "index_read_failed"
	// CodeNotRetryable: a retry of a row that is neither failed nor cancelled (409, R-CUR-012).
	CodeNotRetryable = "not_retryable"
	// CodeAlreadySynced: the repository keeps the subject in sync already; the answer names the sync (409, R-CUR-027).
	CodeAlreadySynced = "already_synced"
	// CodeTooManySyncs: the repository has proxy.downloads.max_syncs_per_repository syncs (422, R-CUR-027).
	CodeTooManySyncs = "too_many_syncs"
	// CodeSyncRunning: a run of a sync while its previous run's rows wait or run; the answer names that run (409, R-CUR-027).
	CodeSyncRunning = "sync_running"
	// CodeAlreadyDelivered: a request for a subject the rules deliver (409, R-CUR-015).
	CodeAlreadyDelivered = "already_delivered"
	// CodeTooManyRequests: a person holds proxy.delivery.open_requests_per_person open requests in the repository (429, R-CUR-015).
	CodeTooManyRequests = "too_many_requests"
	// CodeDelivered: a discard of a version the rules deliver (409, R-CUR-016).
	CodeDelivered = "delivered"

	// The cleanup rules (storage.md R-STOR-037 to R-STOR-042).
	//
	// CodeCleanupRunActive: a run of the rule is queued or running; the answer names it (409, R-STOR-040).
	CodeCleanupRunActive = "cleanup_run_active"
	// CodeCleanupQueueFull: cleanup.queue_size runs of the project, or of the instance-wide rules, wait already (429, R-STOR-040).
	CodeCleanupQueueFull = "cleanup_queue_full"
	// CodeRuleDisabled: a run that changes content of a disabled cleanup rule (409, R-STOR-041).
	CodeRuleDisabled = "rule_disabled"
)

// <<< remote curation
//
// >>> M6b mirror

// Codes of the mirror mode of remote repositories (repositories-and-proxy.md R-REPO-050 to R-REPO-052): the validation of
// the configuration members and the stubs of the contract wave. The 422 codes appear as errors[].code of validation_failed
// with the pointer of the member. The codes of the status and run operations (R-REPO-056) come with their work package.
const (
	// CodeMirrorUnbounded: a mirror of the format's well-known upstream without a bounding scope (remote.mirror.include) and without
	// remote.mirror.maxBytes (R-REPO-052, Q-REPO-132); elsewhere the same code is a warning. The run operation answers it for a stored
	// mirror that lacks the bound (Q-CUR-43).
	CodeMirrorUnbounded = "mirror_unbounded"
)

// Codes of the deletion of a disabled remote repository's cache (R-REPO-045, Q-REPO-505); each answers 409.
const (
	// CodeCacheDeleteRunning: a deletion of the repository's cache is queued or running; the problem names its job in the extension job.
	CodeCacheDeleteRunning = "cache_delete_running"
	// CodeRepositoryEnabled: the remote repository serves, so its cache is not deleted: a client would fetch the files again.
	CodeRepositoryEnabled = "repository_enabled"
)

// CodePredecessorRunning refuses a resume of deletions while an installation a restore replaced still runs on the object store
// (backup-and-restore.md Q-BAK-135); it answers 409.
const CodePredecessorRunning = "predecessor_running"

// Codes of the run operation of the mirror (R-REPO-056); each answers 409.
const (
	// CodeMirrorPassRunning: a pass of the repository is queued or running; the problem names its job in the extension job.
	CodeMirrorPassRunning = "mirror_pass_running"
	// CodeMirrorOff: the remote runs in mode pullThrough, so no pass can be requested.
	CodeMirrorOff = "mirror_off"
	// CodeMirrorPaused: the mirror is paused (remote.mirror.paused), so no pass can be requested.
	CodeMirrorPaused = "mirror_paused"
	// CodeMirrorRateLimited: the upstream asked the mirror to wait and the wait lies ahead (R-REPO-054); the extension until
	// names its end. A pass requested now would only be skipped until then.
	CodeMirrorRateLimited = "mirror_rate_limited"
	// CodeMirrorPassTooSoon: the last pass of the mirror ended less than the minimum interval ago and the caller holds no
	// repositories:write-config (R-REPO-056, Q-REPO-492); the extension until names when a pass may be requested again.
	CodeMirrorPassTooSoon = "mirror_pass_too_soon"
)

// <<< M6b mirror
//
// >>> M13 bastion

// Codes of the quader Bastion (R-BAS-004, R-BAS-008, R-BAS-009, R-BAS-014, R-BAS-029). The ones the two sides
// exchange are defined once in internal/bastion/iface, which both import; the rest are the main installation's.
const (
	// CodeBastionTokenInvalid: the Bastion token of a request is invalid (401).
	CodeBastionTokenInvalid = iface.CodeTokenInvalid
	// CodeBastionInterfaceMismatch: the interface version of the request differs (400); the problem carries
	// interfaceVersion.
	CodeBastionInterfaceMismatch = iface.CodeInterfaceMismatch
	// CodeReadOnly: a write through a Bastion (403), refused by the Bastion or by the main installation's backstop.
	CodeReadOnly = iface.CodeReadOnly
	// ReadOnlyDetail is the detail of every refusal of a write through a Bastion, the Bastion's own and the main installation's
	// backstop's (bastion.md R-BAS-095, R-BAS-099 row 1, Q-BAS-321): it names no address.
	ReadOnlyDetail = "This address is read-only: it serves downloads and accepts no uploads."
	// CodeBastionBaseURLUnknown: client-setup for a Bastion whose reported base URL is not an additional base
	// URL of the installation (409).
	CodeBastionBaseURLUnknown = iface.CodeBaseURLUnknown
	// CodeSignReopened: the acknowledgement of a sign on a Bastion that was closed and opened again since it was read (409, R-BAS-9350).
	CodeSignReopened = "sign_reopened"
	// CodeBastionNotImplemented answers an operation of the Bastion work that is not built yet; it leaves with
	// the last stub.
	CodeBastionNotImplemented = iface.CodeNotImplemented
	// CodeBastionDisabled: a forward, a check or a catalogue route of a Bastion whose registration is disabled (503, R-BAS-133).
	CodeBastionDisabled = iface.CodeDisabled
	// CodePrincipalNotAllowed: a policy entry, a role binding, an owner record or a membership names a Bastion
	// registration (422, R-BAS-004), or anonymous or authenticated (422, Q-AUTHZ-279).
	CodePrincipalNotAllowed = "principal_not_allowed"
	// The Bastion's own refusals (R-BAS-029, Q-BAS-321): the Bastion produces them, the registry documents them. Its
	// not_found and unavailable are the core's CodeNotFound and CodeUnavailable.
	CodeBadGateway     = iface.CodeBadGateway
	CodeBusy           = iface.CodeBusy
	CodeGatewayTimeout = iface.CodeGatewayTimeout
	CodeAuthTimeout    = iface.CodeAuthTimeout
	CodeAddressBlocked = iface.CodeAddressBlocked
	// CodeNotReady: an address of a Bastion's web interface while the replica holds no state of the public catalogue to show
	// (503 with Retry-After 30, bastion.md R-BAS-117); never answered while the web interface is off, which is not_found.
	CodeNotReady = "not_ready"
)

// CodeRepositoryNotDistributed answers client-setup with bastion=<name> for a repository the Bastion does not distribute (409,
// bastion.md R-BAS-007, authorization.md R-AUTHZ-043): through it every read of the repository would be refused.
const CodeRepositoryNotDistributed = "repository_not_distributed"

// <<< M13 bastion
//
// Delegated policy management (R-AUTHZ-025): the refusals of a manager of a project's policy.
const (
	// CodeDelegatePolicyFixed: a delegated manager's write of a project policy changes more than its entries (403).
	CodeDelegatePolicyFixed = "delegate_policy_fixed"
	// CodeDelegateOwnEntry: a delegated manager's write adds, changes or removes the entry of a principal of its own principal
	// set, its user or one of its groups (403).
	CodeDelegateOwnEntry = "delegate_own_entry"
	// CodeDelegateActionNotHeld: a delegated manager's write grants or takes away an action it does not hold in the policy, or
	// manage (403).
	CodeDelegateActionNotHeld = "delegate_action_not_held"
)

// >>> M1 repository
// Repository model (R-REPO-001 to R-REPO-013, R-ARCH-005). invalid_pattern,
// reserved_name and out_of_range are registered by the authz and api areas; the
// repository package names them as strings.
const (
	CodeRepositoryDisabled   = "repository_disabled"
	CodeRepositoryReferenced = "repository_referenced"
	CodeNotApplicable        = "not_applicable"
	CodeUnsupportedClass     = "unsupported_class"
	CodeBatchTooLarge        = "batch_too_large"
	CodeNotAPackage          = "not_a_package"
	CodeNoDeployTarget       = "no_deploy_target"
	CodeInvalidPath          = "invalid_path"
	CodeNotAdmitted          = "not_admitted"
	// CodeVirtualCycle and CodeVirtualTooDeep refuse a member list of nested virtual repositories (R-REPO-018).
	CodeVirtualCycle   = "virtual_cycle"
	CodeVirtualTooDeep = "virtual_too_deep"
	// CodeRepositoryBusy: a change could not take the repository's row, or the locks of what is served together with it, in
	// time (Q-ARCH-41250, Q-ARCH-48850).
	CodeRepositoryBusy = "repository_busy"
	// CodeChangeInProgress: a change could not take any other lock of Quader's own order in time; the member
	// waitedFor names it (Q-ARCH-48850).
	CodeChangeInProgress = "change_in_progress"
	// The signing keys of a repository whose format signs its index (R-REPO-080, R-API-089).
	CodeSigningKeyUnsupported = "signing_key_unsupported"
	CodeSigningKeyState       = "signing_key_state"
	CodeSigningKeyKnown       = "signing_key_known"
)

// The copy and the move of items between repositories (storage.md R-STOR-019, R-STOR-119, Q-STOR-741, Q-STOR-742).
const (
	// CodeCopyNotSupported: the target's format keeps rows of its own and has no copier (formats.Descriptor.NoCopy) (422).
	CodeCopyNotSupported = "copy_not_supported"
	// CodeTargetPathFixed: a copy into a repository of the source's format names another target path than the source's (422).
	CodeTargetPathFixed = "target_path_fixed"
	// CodeRenameNotSupported: a version's copy names another package or version where the format cannot rename (422).
	CodeRenameNotSupported = "rename_not_supported"
	// CodeNotDescribedYet: a version copied out of a remote whose description in the background has not written its row yet; the refusal
	// queues that description, so the same copy passes in a moment (409, formats/npm.md Q-NPM-132, Q-NPM-133).
	CodeNotDescribedYet = "not_described_yet"
	// CodeUploadWouldBeRefused: a version copied out of another repository holds a file an upload into the target would refuse, by what a
	// remote's own read of the file found or by a check of the copy; the detail names the file and the upload's reason (422).
	CodeUploadWouldBeRefused = "upload_would_be_refused"
)

// The checksum files of a stored file (storage.md R-STOR-010).
const (
	// CodeChecksumInvalid: the body of an uploaded checksum file is no digest of its algorithm in hex (400).
	CodeChecksumInvalid = "checksum_invalid"
	// CodeChecksumMismatch: a declared checksum differs from the digest of the file's content (409).
	CodeChecksumMismatch = "checksum_mismatch"
	// CodePendingChecksumsLimit: the caller holds sidecar.MaxPending checksum files uploaded before their files in the repository (429).
	CodePendingChecksumsLimit = "pending_checksums_limit"
)

// The deploy by checksum (storage.md R-STOR-008).
const (
	// CodeContentNotFound: no file the caller may read and download holds content of the announced SHA-256, or none is stored; the
	// client uploads the bytes (404).
	CodeContentNotFound = "content_not_found"
)

// <<< M1 repository
//
// >>> upstream

// Codes of the built-in project upstream (R-REPO-066 to R-REPO-073, R-AUTHZ-041, R-API-083).
const (
	// CodeManagedByProduct: the object is the product's (Q-REPO-386, Q-AUTHZ-300): 409 for an operation on the whole object (a
	// create, delete or move in the project upstream, a write of its members, policies, accounts or CI mappings). A member a merge
	// patch of a well-known repository may not change is refused with the reason managed (a 422 validation_failed).
	CodeManagedByProduct = "managed_by_product"
	// CodeUpstreamRetired: a well-known repository the product no longer offers is not switched on (R-REPO-068).
	CodeUpstreamRetired = "upstream_retired"
	// CodeUpstreamTermsRequired: a write that would let a remote use an upstream whose preset carries the provider's terms, without
	// termsAccepted naming their version (R-REPO-062, Q-REPO-652); the members terms and preset name what to confirm.
	CodeUpstreamTermsRequired = "upstream_terms_required"
)

// <<< upstream
//
// >>> M1 files
// Files transfer and items (R-STOR-007, R-STOR-012, R-GENERIC-002). invalid_path
// and not_admitted are registered with the repository codes above.
const (
	CodePathConflict        = "path_conflict"
	CodeContentUnavailable  = "content_unavailable"
	CodeRangeNotSatisfiable = "range_not_satisfiable"
	// CodeBlobUnreadable: every stored copy of the file's blob is damaged (storage.md R-STOR-055, Q-STOR-846).
	CodeBlobUnreadable = "blob_unreadable"
)

// <<< M1 files
//
// >>> M1 endpoints

// Codes of endpoints and exposure rules (R-EP-012 to R-EP-016). The authz package
// names them as strings (internal/authz/exposure_service.go, errors.go).
const (
	CodeEndpointReadOnly      = "endpoint_read_only"
	CodeEndpointNotConfigured = "endpoint_not_configured"
	CodeExposureRuleLimit     = "exposure_rule_limit_reached"
)

// <<< M1 endpoints
//
// >>> M2 upstream

// Codes of the upstream clients of remote repositories (R-REPO-024, R-REPO-033,
// R-REPO-043). The engine of the pull-through proxy adds its own beside them.
const (
	CodeUpstreamSecretUnavailable = "upstream_secret_unavailable" //nolint:gosec // G101: an error code, not a credential
	CodeSourceNetworkUnavailable  = "source_network_unavailable"
	CodeForeignHostDenied         = "foreign_host_denied"
)

// <<< M2 upstream
//
// >>> M2 proxy

// Codes of the remote engine (R-REPO-025 to R-REPO-042). The answers for an upstream
// that failed carry the specific code of the failure (R-REPO-029); the codes of the
// outbound client's refusals (tls_untrusted, too_many_redirects, insecure_redirect)
// are the ones the upstream test reports.
const (
	CodeNotCachedOffline       = "not_cached_offline"
	CodeUpstreamAssumedOffline = "upstream_assumed_offline"
	// CodeUpstreamPause: a 429 opened the circuit; until the upstream's Retry-After has passed nothing is sent (R-REPO-029, Q-REPO-219730).
	CodeUpstreamPause              = "upstream_pause"
	CodeUpstreamRateLimited        = "upstream_rate_limited"
	CodeUpstreamAuthFailed         = "upstream_auth_failed"
	CodeUpstreamError              = "upstream_error"
	CodeUpstreamUnreachable        = "upstream_unreachable"
	CodeUpstreamUnexpectedStatus   = "upstream_unexpected_status"
	CodeUpstreamItemTooLarge       = "upstream_item_too_large"
	CodeUpstreamIntegrityMismatch  = "upstream_integrity_mismatch"
	CodeUpstreamDigestMissing      = "upstream_digest_missing"
	CodeUpstreamContentTypeBlocked = "upstream_content_type_blocked"
	CodeTLSUntrusted               = "tls_untrusted"
	CodeTooManyRedirects           = "too_many_redirects"
	CodeInsecureRedirect           = "insecure_redirect"
	CodeFetchQueueTimeout          = "fetch_queue_timeout"
	// CodeUpstreamPaced: the remote's limits.maxUpstreamRequestsPerMinute has no turn for the request within the queue timeout (R-REPO-3270).
	CodeUpstreamPaced         = "upstream_paced"
	CodeNotCachedOnlyIfCached = "not_cached_only_if_cached"
	// CodeUpstreamLoop: a request that carries the installation's own loop mark would go upstream again (R-REPO-025): it left this
	// installation for a remote's upstream and came back to a remote; or it names more installations than hopmark.MaxHops.
	CodeUpstreamLoop = "upstream_loop"
	// CodeUpstreamBodyShort: the upstream's answer ended before the bytes its Content-Length announced (remote-curation.md R-CUR-034).
	CodeUpstreamBodyShort = "upstream_body_short"
)

// <<< M2 proxy

// >>> M2 untrusted

// Code of package content whose structure the bounded readers refuse: ambiguous
// or forbidden (R-ARCH-028). A crossed bound answers too_large instead.
const CodeContentRefused = "content_refused"

// CodeReadTimedOut marks a stored file a reader did not get through within its time (architecture.md R-ARCH-028, storage.md Q-STOR-2210):
// the mark of a remote repository's file and the reason a copy of it is refused, never an answer's own code.
const CodeReadTimedOut = "read_timed_out"

// <<< M2 untrusted

// >>> M2 ownership

// Codes of package ownership and of the populate check (R-AUTHZ-008,
// R-AUTHZ-016, R-AUTHZ-018, R-AUTHZ-019). ci_token_restricted (identity) and
// already_exists (api) are registered above; the ownership operations answer
// with them as well.
const (
	CodePackageOwnedByOtherOwner = "package_owned_by_other_owner"
	CodeNameReserved             = "name_reserved" // a first publish under a reservation (R-AUTHZ-018 rule 1)
	CodeLastOwner                = "last_owner"
	CodePopulateNotPermitted     = "populate_not_permitted"
)

// <<< M2 ownership
//
// >>> M2 virtual

// Codes of the shadowing check of a first publish (R-REPO-048).
const (
	CodeShadowsRemotePackage   = "shadows_remote_package"
	CodeShadowCheckUnavailable = "shadow_check_unavailable"
	// CodeShadowingUnconfirmed is the answer of a change of a configuration, of claims or of a well-known repository's switch or address, or of
	// the delete of a repository whose claims decided names, that would change which member serves names in a virtual repository,
	// sent without a confirmation that covers them (R-REPO-048, Q-REPO-502, Q-REPO-530, Q-REPO-53370).
	CodeShadowingUnconfirmed = "shadowing_unconfirmed"
	// CodeShadowingWithheld is the answer of such a change where a name among them is held by a local repository of which the caller neither
	// reads the package nor administers the repository: it is not named, and the change is not confirmed (R-REPO-048, Q-REPO-15350).
	CodeShadowingWithheld = "shadowing_withheld"
)

// <<< M2 virtual

// >>> M2 npm

// Codes of the npm protocol (R-NPM-005). The leaf libraries of internal/formats/npm
// declare the ones they raise as strings of their own (name, semver, manifest,
// tarball); the values are these. The native error body of the format carries them
// as "code".
const (
	CodeNPMInvalidName             = "npm_invalid_name"
	CodeNPMInvalidVersion          = "npm_invalid_version"
	CodeNPMInvalidRange            = "npm_invalid_range"
	CodeNPMInvalidTag              = "npm_invalid_tag"
	CodeNPMBadPublish              = "npm_bad_publish"
	CodeNPMManifestMismatch        = "npm_manifest_mismatch"
	CodeNPMTooLarge                = "npm_too_large"
	CodeNPMClassNotWritable        = "npm_class_not_writable"
	CodeNPMVersionExists           = "npm_version_exists"
	CodeNPMVersionUnpublished      = "npm_version_unpublished"
	CodeNPMStaleRev                = "npm_stale_rev"
	CodeNPMNotImplemented          = "npm_not_implemented"
	CodeNPMAuditUnavailable        = "npm_audit_unavailable"
	CodeNPMInvalidUpstreamDocument = "npm_invalid_upstream_document"
	CodeNPMDeployPath              = "npm_deploy_path"
	CodeNPMVirtualRev              = "npm_virtual_rev"
)

// <<< M2 npm

// >>> M3 nuget

// Codes of the NuGet format (R-NUGET-003, R-NUGET-005). The leaf libraries of
// internal/formats/nuget (id, version, nuspec) alias the ones they raise, so the
// value exists once.
const (
	CodeNuGetInvalidPackage      = "nuget_invalid_package"
	CodeNuGetInvalidVersion      = "nuget_invalid_version"
	CodeNuGetInvalidVersionRange = "nuget_invalid_version_range"
	CodeNuGetInvalidID           = "nuget_invalid_id"
)

// CodeNuGetV2QueryUnsupported is the 400 of a NuGet v2 (OData) query that holds a part the parser of the forms the clients send does
// not read, or crosses its bounds (R-NUGET-042, Q-NUGET-220). The leaf internal/formats/nuget/odata raises it.
const CodeNuGetV2QueryUnsupported = "nuget_v2_query_unsupported"

// Codes of the NuGet protocol surface (R-NUGET-001, R-NUGET-015): the 404 of a path
// that is no resource of the v3 or the v2 feed, the 501 of an operation that this build
// does not serve yet, and the 502 of a fetched package whose declared identity is not the
// one asked for.
const (
	CodeNuGetUnknownPath        = "nuget_unknown_path"
	CodeNuGetNotImplemented     = "nuget_not_implemented"
	CodeUpstreamPackageMismatch = "upstream_package_mismatch"
)

// CodeUpstreamMoved is the 502 of a path the upstream answers with a redirect to another of its paths, for a download that does not follow
// it (formats/generic.md R-GENERIC-021); its cause is [ErrUpstreamMoved].
const CodeUpstreamMoved = "upstream_moved"

// CodeUpstreamPackageRenamed is the 502 of a package the upstream has under another name now (formats/huggingface.md Q-HF-7510); its cause
// is [ErrUpstreamMoved] and its detail names the current name. The download queue ends the package's waiting rows at it
// (remote-curation.md R-CUR-011).
const CodeUpstreamPackageRenamed = "upstream_package_renamed"

// Codes of the OCI registry protocol (R-OCI-008): the format's WriteError renders each as the distribution specification's code
// next to it, so a handler names the outcome and the shape of the answer stays the format's.
const (
	// CodeOCINameInvalid: NAME_INVALID.
	CodeOCINameInvalid = "oci_name_invalid"
	// CodeOCITagInvalid: TAG_INVALID.
	CodeOCITagInvalid = "oci_tag_invalid"
	// CodeOCIDigestInvalid: DIGEST_INVALID.
	CodeOCIDigestInvalid = "oci_digest_invalid"
	// CodeOCINameUnknown: NAME_UNKNOWN.
	CodeOCINameUnknown = "oci_name_unknown"
	// CodeOCIManifestUnknown: MANIFEST_UNKNOWN.
	CodeOCIManifestUnknown = "oci_manifest_unknown"
	// CodeOCIBlobUnknown: BLOB_UNKNOWN.
	CodeOCIBlobUnknown = "oci_blob_unknown"
	// CodeSessionExhausted: an upload session on an encrypted connection would seal more segments under its data key than one key
	// may (storage.md R-STOR-081, Q-STOR-318); the session is aborted (409).
	CodeSessionExhausted = "session_exhausted"
	// CodeOCIManifestInvalid: MANIFEST_INVALID.
	CodeOCIManifestInvalid = "oci_manifest_invalid"
	// CodeOCIManifestBlobUnknown: MANIFEST_BLOB_UNKNOWN.
	CodeOCIManifestBlobUnknown = "oci_manifest_blob_unknown"
	// CodeOCISizeInvalid: SIZE_INVALID.
	CodeOCISizeInvalid = "oci_size_invalid"
	// CodeOCIReferenced: DENIED (409), a removal the storage hook of the format refuses because a manifest still names the item (R-OCI-018).
	CodeOCIReferenced = "oci_referenced"
	// CodeOCINotCached: a copy of an image from a remote repository whose cache does not hold an item the image needs (a platform's
	// manifest or a layer no client pulled), reported per item of the version (R-OCI-059).
	CodeOCINotCached = "oci_not_cached"
	// CodeOCIUnsupported: UNSUPPORTED.
	CodeOCIUnsupported = "oci_unsupported"
	// CodeOCIInsufficientScope: UNAUTHORIZED with error="insufficient_scope" in the challenge, the refusal of the enforcement
	// point of a registry token's grant (R-OCI-005, Q-OCI-56); a code of its own, so logs and metrics tell it from a rejected
	// credential.
	CodeOCIInsufficientScope = "oci_insufficient_scope"
)

// Codes of the apk format (formats/alpine.md).
const (
	// CodeAPKPackageInvalid: apk_package_invalid (Unprocessable), a file that is no v2 or v3 apk package of R-APK-003 and R-APK-004.
	CodeAPKPackageInvalid = "apk_package_invalid"
	// CodeAPKNotFound: apk_not_found (NotFound), a path that is not one of the layout of R-APK-002.
	CodeAPKNotFound = "apk_not_found"
	// CodeAPKNoKeys: apk_no_keys (NotFound), the key list or a key file of a remote repository, which serves no keys: its clients trust
	// the upstream's (R-APK-011).
	CodeAPKNoKeys = "apk_no_keys"
	// CodeAPKNameMismatch: apk_name_mismatch (Unprocessable), an upload whose file name is not <name>-<version>.apk of the package
	// (R-APK-013).
	CodeAPKNameMismatch = "apk_name_mismatch"
	// CodeAPKArchMismatch: apk_arch_mismatch (Unprocessable), an upload whose package names another architecture than its directory and
	// not noarch (R-APK-013).
	CodeAPKArchMismatch = "apk_arch_mismatch"
	// CodeAPKPackageExists: apk_package_exists (Conflict), an upload of a name and version the directory holds with other bytes, or in
	// the trash (R-APK-013, Q-APK-10).
	CodeAPKPackageExists = "apk_package_exists"
	// CodeAPKDirectoryFull: apk_directory_full (Conflict), an upload or a restore of a package whose directory would list more than Quader's
	// own readers take of one directory (R-APK-009, R-APK-013, R-APK-014), and the Packages.adb of a virtual repository whose members together
	// list more than the file's format holds (R-APK-018).
	CodeAPKDirectoryFull = "apk_directory_full"
	// CodeAPKUpstreamSignatureInvalid: apk_upstream_signature_invalid (UpstreamFailed), an upstream's index that no key of
	// apk.upstreamKeys verifies (R-APK-015, R-APK-016); nothing is stored.
	CodeAPKUpstreamSignatureInvalid = "apk_upstream_signature_invalid"
	// CodeAPKIdentityMismatch: apk_identity_mismatch (UpstreamFailed), an upstream's package file whose identity is not the one the
	// verified index names for it (R-APK-015); nothing is stored.
	CodeAPKIdentityMismatch = "apk_identity_mismatch"
)

// Codes of the rpm format (formats/rpm.md).
const (
	// CodeRPMNotFound: rpm_not_found (NotFound), a path that is not one of the layout of R-RPM-002 and R-RPM-014, or a file of its upstream's
	// tree a remote does not serve (R-RPM-016).
	CodeRPMNotFound = "rpm_not_found"
	// CodeRPMMalformed: rpm_malformed (Unprocessable), a file that is no RPM package the reader of R-RPM-003 takes.
	CodeRPMMalformed = "rpm_malformed"
	// CodeRPMNameInvalid: rpm_name_invalid (Unprocessable), a package whose header names no valid package name (R-RPM-004).
	CodeRPMNameInvalid = "rpm_name_invalid"
	// CodeRPMFileName: rpm_file_name (Unprocessable), an upload whose file name is not <name>-<version>-<release>.<arch>.rpm of the
	// package (R-RPM-009).
	CodeRPMFileName = "rpm_file_name"
	// CodeRPMPathDepth: rpm_path_depth (Unprocessable), an upload above the folder depth of the repository (R-RPM-002).
	CodeRPMPathDepth = "rpm_path_depth"
	// CodeRPMPackageExists: rpm_package_exists (Conflict), an upload to a path that holds a package with other bytes, or has one in
	// the trash (R-RPM-010).
	CodeRPMPackageExists = "rpm_package_exists"
	// CodeRPMNEVRAExists: rpm_nevra_exists (Conflict), an upload or a restore of a package whose <NEVRA> another path of the same
	// root holds (R-RPM-010, R-RPM-013).
	CodeRPMNEVRAExists = "rpm_nevra_exists"
	// CodeRPMRootFull: rpm_root_full (Conflict), an upload or a restore of a package whose root would list more than Quader's own readers
	// take of one root (R-RPM-009, R-RPM-013).
	CodeRPMRootFull = "rpm_root_full"
	// CodeRPMDepthConflict: rpm_depth_conflict (Conflict), a change of a local repository's folder depth that its stored packages or
	// attached documents do not allow, or an upload that a change of the depth overtook (R-RPM-002).
	CodeRPMDepthConflict = "rpm_depth_conflict"
	// CodeRPMDocumentInvalid: rpm_document_invalid (Unprocessable), an attached document of a root that is not of its kind (R-RPM-011).
	CodeRPMDocumentInvalid = "rpm_document_invalid"
	// CodeRPMUpstreamSignatureInvalid: rpm_upstream_signature_invalid (UpstreamFailed), a root's repomd.xml that no key of
	// rpm.upstreamKeys verifies, with no verified pair stored before (R-RPM-017).
	CodeRPMUpstreamSignatureInvalid = "rpm_upstream_signature_invalid"
	// CodeRPMMembersUnreadable: rpm_members_unreadable (Forbidden), a read of a virtual repository's merged metadata by a caller who
	// lacks read without package restriction on one of its members (R-RPM-019, Q-RPM-67).
	CodeRPMMembersUnreadable = "rpm_members_unreadable"
)

// Codes of the Debian (APT) format (R-DEB-005) and of generated items and reindexing, which it is the first format to need
// (R-STOR-018, R-REPO-016).
const (
	// CodeDebDistributionRequired: deb_distribution_required (Invalid).
	CodeDebDistributionRequired = "deb_distribution_required"
	// CodeDebInvalidCoordinate: deb_invalid_coordinate (Invalid).
	CodeDebInvalidCoordinate = "deb_invalid_coordinate"
	// CodeDebInvalidFileName: deb_invalid_file_name (Invalid).
	CodeDebInvalidFileName = "deb_invalid_file_name"
	// CodeDebMembersUnreadable: deb_members_unreadable (Forbidden).
	CodeDebMembersUnreadable = "deb_members_unreadable"
	// CodeDebNotInRelease: deb_not_in_release (NotFound).
	CodeDebNotInRelease = "deb_not_in_release"
	// CodeDebNoUpstreamKeys: deb_no_upstream_keys (NotFound).
	CodeDebNoUpstreamKeys = "deb_no_upstream_keys"
	// CodeDebVersionExists: deb_version_exists (Conflict).
	CodeDebVersionExists = "deb_version_exists"
	// CodeDebFilenameConflict: deb_filename_conflict (Conflict).
	CodeDebFilenameConflict = "deb_filename_conflict"
	// CodeDebIndexFull: deb_index_full (Conflict), a write that would take an index of a local suite past what Quader's own readers take
	// of one index (R-DEB-009).
	CodeDebIndexFull = "deb_index_full"
	// CodeDebInvalidArchive: deb_invalid_archive (Unprocessable).
	CodeDebInvalidArchive = "deb_invalid_archive"
	// CodeDebInvalidControl: deb_invalid_control (Unprocessable).
	CodeDebInvalidControl = "deb_invalid_control"
	// CodeDebControlTooLarge: deb_control_too_large (TooLarge).
	CodeDebControlTooLarge = "deb_control_too_large"
	// CodeDebUnsupportedCompression: deb_unsupported_compression (Unprocessable).
	CodeDebUnsupportedCompression = "deb_unsupported_compression"
	// CodeDebUpstreamKeysRequired: deb_upstream_keys_required (Unprocessable).
	CodeDebUpstreamKeysRequired = "deb_upstream_keys_required"
	// CodeDebNotImplemented: deb_not_implemented (NotImplemented).
	CodeDebNotImplemented = "deb_not_implemented"
	// CodeDebUpstreamSignatureInvalid: deb_upstream_signature_invalid (UpstreamFailed).
	CodeDebUpstreamSignatureInvalid = "deb_upstream_signature_invalid"
	// CodeDebReleaseInvalid: deb_release_invalid (UpstreamFailed).
	CodeDebReleaseInvalid = "deb_release_invalid"
	// CodeDebIndexMismatch: deb_index_mismatch (UpstreamFailed).
	CodeDebIndexMismatch = "deb_index_mismatch"
	// CodeGeneratedItem: generated_item (Conflict).
	CodeGeneratedItem = "generated_item"
	// CodeReservedProperty: reserved_property (Unprocessable), a key below `quader.` or a format's namespace (storage.md R-STOR-020).
	CodeReservedProperty = "reserved_property"
	// CodePropertyValuesExceeded: property_values_exceeded (Unprocessable), an item that would hold more property values than
	// storage.properties.max_values_per_item (R-STOR-020).
	CodePropertyValuesExceeded = "property_values_exceeded"
	// CodePropertySubtreeTooLarge: property_subtree_too_large (Unprocessable), a recursive change of more items than
	// storage.properties.max_recursive_items (R-STOR-020).
	CodePropertySubtreeTooLarge = "property_subtree_too_large"
	// CodePropertySetInUse: property_set_in_use (Conflict), a property set still assigned to a repository (R-STOR-021).
	CodePropertySetInUse = "property_set_in_use"
	// CodeProxyInUse: proxy_in_use (Conflict), an outbound proxy that a remote repository names (repositories-and-proxy.md R-REPO-037).
	CodeProxyInUse = "proxy_in_use"
	// CodeProxyDefaultTaken: proxy_default_taken (Conflict), a scope another outbound proxy is the default for (R-REPO-037).
	CodeProxyDefaultTaken = "proxy_default_taken"
	// CodeCertificateInUse: certificate_in_use (Conflict), a client certificate that a remote repository names
	// (repositories-and-proxy.md R-REPO-034).
	CodeCertificateInUse = "certificate_in_use"
	// CodeEncryptedKeyUnsupported: encrypted_key_unsupported (Unprocessable), a client certificate whose private key is protected by a
	// password (R-REPO-034).
	CodeEncryptedKeyUnsupported = "encrypted_key_unsupported"
	// CodeKeyMismatch: key_mismatch (Unprocessable), a client certificate whose private key is not the key of its leaf certificate
	// (R-REPO-034).
	CodeKeyMismatch = "key_mismatch"
	// CodeCertificateHostRefused: certificate_host_refused (Invalid), a remote repository, or its unsaved upstream test, whose upstream
	// host is outside the hosts of the client certificate it names (repositories-and-proxy.md R-REPO-034, Q-REPO-593).
	CodeCertificateHostRefused = "certificate_host_refused"
	// CodeUpstreamTLSFailed: upstream_tls_failed (UpstreamFailed), an upstream that ended the TLS handshake with an alert, such as
	// one that requires a client certificate the repository does not present (R-REPO-034).
	CodeUpstreamTLSFailed = "upstream_tls_failed"
	// CodeOutboundProxyTLSFailed: outbound_proxy_tls_failed (UpstreamFailed), an outbound proxy that ended its own TLS connection with
	// an alert, or whose certificate Quader does not trust (R-REPO-029, R-REPO-037).
	CodeOutboundProxyTLSFailed = "outbound_proxy_tls_failed"
	// CodeUpstreamSSHHostKeyRefused: upstream_ssh_host_key_refused (UpstreamFailed), an SSH host whose key is none of the keys the
	// remote repository pins for it (formats/terraform.md Q-TF-105).
	CodeUpstreamSSHHostKeyRefused = "upstream_ssh_host_key_refused"
	// CodeOfflineByConfiguration: offline_by_configuration (Conflict), the runtime offline switch turned off while proxy.global_offline
	// is on in the configuration, which the API cannot lift (repositories-and-proxy.md R-REPO-031).
	CodeOfflineByConfiguration = "offline_by_configuration"
	// CodeSignatureInvalid: signature_invalid (Unprocessable), a posted signature that does not match what it signs (R-SIG-031).
	CodeSignatureInvalid = "signature_invalid"
	// CodeSignatureLimitReached: signature_limit_reached (Conflict), a version that holds the most signatures it takes (R-SIG-031).
	CodeSignatureLimitReached = "signature_limit_reached"
	// CodeReindexRunning: reindex_running (Conflict).
	CodeReindexRunning = "reindex_running"
	// CodeSupportBundleCollecting: support_bundle_collecting (Conflict), a download of a support bundle that still collects its parts
	// (operations-and-observability.md R-OPS-027).
	CodeSupportBundleCollecting = "support_bundle_collecting"
)

// Codes of the Ansible Galaxy format (R-ANS-007). The Galaxy error shape renders a code without its prefix (ansible_version_exists is
// version_exists), the form the specification and the clients' messages use.
const (
	// CodeAnsibleInvalidRequest: ansible_invalid_request (Invalid).
	CodeAnsibleInvalidRequest = "ansible_invalid_request"
	// CodeAnsibleSHA256Mismatch: ansible_sha256_mismatch (Invalid).
	CodeAnsibleSHA256Mismatch = "ansible_sha256_mismatch"
	// CodeAnsibleInvalidName: ansible_invalid_name (Unprocessable).
	CodeAnsibleInvalidName = "ansible_invalid_name"
	// CodeAnsibleInvalidVersion: ansible_invalid_version (Unprocessable).
	CodeAnsibleInvalidVersion = "ansible_invalid_version"
	// CodeAnsibleInvalidArchive: ansible_invalid_archive (Unprocessable).
	CodeAnsibleInvalidArchive = "ansible_invalid_archive"
	// CodeAnsiblePathMismatch: ansible_path_mismatch (Unprocessable).
	CodeAnsiblePathMismatch = "ansible_path_mismatch"
	// CodeAnsibleVersionExists: ansible_version_exists (Conflict).
	CodeAnsibleVersionExists = "ansible_version_exists"
	// CodeAnsibleVersionTombstoned: ansible_version_tombstoned (Conflict).
	CodeAnsibleVersionTombstoned = "ansible_version_tombstoned"
	// CodeAnsibleNotImplemented: ansible_not_implemented (NotImplemented).
	CodeAnsibleNotImplemented = "ansible_not_implemented"
	// CodeInvalidQuery: invalid_query (Unprocessable): the search text of the documentation operations is outside its bounds (R-ANS-036).
	CodeInvalidQuery = "invalid_query"
)

// CodeNuGetInvalidUpstreamDocument is the 502 of a document a NuGet upstream served that is not
// the document its path promises (R-NUGET-015): a version list, a registration index or a page
// that does not parse. The previous entry stays.
const CodeNuGetInvalidUpstreamDocument = "nuget_invalid_upstream_document"

// Codes of the immutability of a NuGet version number (R-NUGET-006): the version exists
// with other bytes, was removed and is never accepted again, or is reserved for the
// journaled bytes of a restore (Q-NUGET-10).
const (
	CodeNuGetVersionExists   = "nuget_version_exists"
	CodeNuGetVersionDeleted  = "nuget_version_deleted"
	CodeNuGetVersionReserved = "nuget_version_reserved"
)

// CodeNuGetSymbolsExist is the code of the immutability of a symbol package (R-NUGET-020): the
// version holds a symbol package with other bytes.
const CodeNuGetSymbolsExist = "nuget_symbol_package_exists"

// CodeNuGetPackageMissing is the code of a symbol package restored without its package (Q-NUGET-262).
const CodeNuGetPackageMissing = "nuget_package_missing"

// <<< M3 nuget

// Codes of the Terraform format (formats/terraform.md R-TF-003, R-TF-004, R-TF-010, R-TF-021).
const (
	// CodeTerraformInvalidName: terraform_invalid_name (Unprocessable).
	CodeTerraformInvalidName = "terraform_invalid_name"
	// CodeTerraformInvalidVersion: terraform_invalid_version (Unprocessable).
	CodeTerraformInvalidVersion = "terraform_invalid_version"
	// CodeTerraformInvalidArchive: terraform_invalid_archive (Unprocessable).
	CodeTerraformInvalidArchive = "terraform_invalid_archive"
	// CodeTerraformVersionExists: terraform_version_exists (Conflict).
	CodeTerraformVersionExists = "terraform_version_exists"
	// CodeTerraformVersionDeleted: terraform_version_deleted (Conflict).
	CodeTerraformVersionDeleted = "terraform_version_deleted"
	// CodeTerraformChecksumsMismatch: terraform_checksums_mismatch (Unprocessable).
	CodeTerraformChecksumsMismatch = "terraform_checksums_mismatch"
	// CodeTerraformInvalidDocs: terraform_invalid_docs (Unprocessable), R-TF-023.
	CodeTerraformInvalidDocs = "terraform_invalid_docs"
	// CodeTerraformKeyState: terraform_key_state (Conflict), R-TF-021.
	CodeTerraformKeyState = "terraform_key_state"
	// CodeTerraformNoNextKey: terraform_no_next_key (Conflict), R-TF-021.
	CodeTerraformNoNextKey = "terraform_no_next_key"
	// CodeTerraformResignIncomplete: terraform_resign_incomplete (Conflict), R-TF-021.
	CodeTerraformResignIncomplete = "terraform_resign_incomplete"
	// CodeTerraformKeyInUse: terraform_key_in_use (Conflict), R-TF-021.
	CodeTerraformKeyInUse = "terraform_key_in_use"
	// CodeTerraformKeyUnsupported: terraform_key_unsupported (Unprocessable), R-TF-021.
	CodeTerraformKeyUnsupported = "terraform_key_unsupported"
	// CodeTerraformUpstreamUnverified: terraform_upstream_unverified (UpstreamFailed).
	CodeTerraformUpstreamUnverified = "terraform_upstream_unverified"
	// CodeTerraformModuleSourceRefused: terraform_module_source_refused (UpstreamFailed), R-TF-017.
	CodeTerraformModuleSourceRefused = "terraform_module_source_refused"
)

// Codes of the Ollama format (formats/ollama.md R-OLL-002 to R-OLL-009). The registry's error shape names the codes of the
// distribution specification; these are Quader's own beside them, which the problem catalog lists.
const (
	// CodeOllamaNameUnknown: NAME_UNKNOWN (NotFound), a path or a name outside the grammar (R-OLL-002, R-OLL-003).
	CodeOllamaNameUnknown = "ollama_name_unknown"
	// CodeOllamaManifestUnknown: MANIFEST_UNKNOWN (NotFound).
	CodeOllamaManifestUnknown = "ollama_manifest_unknown"
	// CodeOllamaBlobUnknown: BLOB_UNKNOWN (NotFound).
	CodeOllamaBlobUnknown = "ollama_blob_unknown"
	// CodeOllamaDigestInvalid: DIGEST_INVALID (Invalid).
	CodeOllamaDigestInvalid = "ollama_digest_invalid"
	// CodeOllamaManifestInvalid: MANIFEST_INVALID (Invalid).
	CodeOllamaManifestInvalid = "ollama_manifest_invalid"
	// CodeOllamaManifestBlobUnknown: MANIFEST_BLOB_UNKNOWN (Invalid).
	CodeOllamaManifestBlobUnknown = "ollama_manifest_blob_unknown"
	// CodeOllamaSizeInvalid: SIZE_INVALID (TooLarge).
	CodeOllamaSizeInvalid = "ollama_size_invalid"
	// CodeOllamaReferenced: DENIED (Conflict), a removal of a blob or a model that a manifest of the name still names (R-OLL-005).
	CodeOllamaReferenced = "ollama_referenced"
	// CodeOllamaNotCached: a copy of a tag from a remote repository whose cache does not hold a manifest, a list's child or a blob the
	// tag needs (Conflict, formats/ollama.md Q-OLL-62). No registry route answers it.
	CodeOllamaNotCached = "ollama_not_cached"
)

// Codes of the PyPI format (formats/pypi.md R-PYPI-005, R-PYPI-009, R-PYPI-010, R-PYPI-026). The upload answers each as one line of text,
// "<code>: <detail>" (Q-PYPI-19), which Twine, uv and Poetry print.
const (
	// CodeInvalidFilename: invalid_filename (Invalid), a file name that is neither a wheel's nor a source distribution's, or that
	// disagrees with the form or the metadata (R-PYPI-005).
	CodeInvalidFilename = "invalid_filename"
	// CodeInvalidDistribution: invalid_distribution (Invalid), an archive the format's reader refuses (R-PYPI-005).
	CodeInvalidDistribution = "invalid_distribution"
	// CodeDigestMismatch: digest_mismatch (Invalid), an announced digest the bytes do not have (R-PYPI-009).
	CodeDigestMismatch = "digest_mismatch"
	// CodeDigestRequired: digest_required (Invalid), an upload that announces no digest Quader checks (R-PYPI-009).
	CodeDigestRequired = "digest_required"
	// CodePyPIFileExists: pypi_file_exists (Conflict), a file name stored, or deleted, with other bytes (R-PYPI-010).
	CodePyPIFileExists = "pypi_file_exists"
	// CodePyPIPageStale: pypi_page_stale (Conflict), a release copied out of a remote whose page of the project is past its period and
	// could not be renewed: the upstream's yank is not known (R-PYPI-012, Q-PYPI-64, Q-PYPI-7170).
	CodePyPIPageStale = "pypi_page_stale"
	// CodeAttestationInvalid: attestation_invalid (Invalid), an upload's PEP 740 attestation that is no attestation object or does not
	// verify against the uploaded file, the uploading CI job or the trust roots of the repository's scope (R-PYPI-026).
	CodeAttestationInvalid = "attestation_invalid"
	// CodeAttestationsTooLarge: attestations_too_large (TooLarge), an upload's field attestations longer than 256 KiB (R-PYPI-026).
	CodeAttestationsTooLarge = "attestations_too_large"
)

// Codes of the Helm format (formats/helm.md R-HELM-005, R-HELM-010, Q-HELM-3). The upload answers each as ChartMuseum's
// {"error": "<detail>"} (Q-HELM-22), which the push plugin prints.
const (
	// CodeInvalidChart: invalid_chart (Invalid), an archive the reader of chart archives refuses, a Chart.yaml Helm's validation refuses,
	// or a file name other than the archive name its Chart.yaml gives (R-HELM-005).
	CodeInvalidChart = "invalid_chart"
	// CodeHelmVersionExists: helm_version_exists (Conflict), a chart version published, in the trash, or deleted with other bytes
	// (R-HELM-010).
	CodeHelmVersionExists = "helm_version_exists"
	// CodeHelmNameConfused: helm_name_confused (Conflict), a chart name that differs from a held chart's only by case (Q-HELM-3).
	CodeHelmNameConfused = "helm_name_confused"
	// CodeInvalidProvenance: invalid_provenance (Invalid), a provenance file that is no cleartext-signed message, holds no chart name
	// and version or names another digest of the archive than the stored one (formats/helm.md R-HELM-023, Q-HELM-12).
	CodeInvalidProvenance = "invalid_provenance"
	// CodeHelmProvenanceExists: helm_provenance_exists (Conflict), a chart version that holds its provenance file already (R-HELM-010).
	CodeHelmProvenanceExists = "helm_provenance_exists"
	// CodeHelmProvenanceUnavailable: helm_provenance_unavailable (Conflict), a chart version copied out of a remote that holds no
	// provenance file of it and did not get it, for whatever reason but the upstream's 404 (R-HELM-012, Q-HELM-41). The reason is the
	// message's own (storage.md Q-STOR-21860).
	CodeHelmProvenanceUnavailable = "helm_provenance_unavailable"
)

// Codes of the Cargo format's rule libraries (formats/cargo.md R-CARGO-004, R-CARGO-005, R-CARGO-007, R-CARGO-010). The format renders
// each in Cargo's error list, whose detail Cargo prints (R-CARGO-008).
const (
	// CodeCargoInvalidName: cargo_invalid_name (Invalid), a crate name outside crates.io's rules (R-CARGO-004).
	CodeCargoInvalidName = "cargo_invalid_name"
	// CodeCargoInvalidVersion: cargo_invalid_version (Invalid), a version that is no Semantic Versioning 2.0 version (R-CARGO-005).
	CodeCargoInvalidVersion = "cargo_invalid_version"
	// CodeCargoInvalidRequirement: cargo_invalid_requirement (Invalid), a dependency's version requirement outside Cargo's grammar
	// (R-CARGO-005).
	CodeCargoInvalidRequirement = "cargo_invalid_requirement"
	// CodeCargoInvalidPublish: cargo_invalid_publish (Invalid), a publish body whose frame or JSON the publish does not read,
	// or whose index line would not read back (R-CARGO-010).
	CodeCargoInvalidPublish = "cargo_invalid_publish"
	// CodeCargoInvalidCrate: cargo_invalid_crate (Invalid), a .crate the reader refuses or that crosses a bound (R-CARGO-007).
	CodeCargoInvalidCrate = "cargo_invalid_crate"
	// CodeCargoManifestMismatch: cargo_manifest_mismatch (Invalid), a Cargo.toml whose name, version, links, rust-version, dependencies
	// or features differ from the publish's (R-CARGO-007, R-CARGO-010).
	CodeCargoManifestMismatch = "cargo_manifest_mismatch"
	// CodeCargoUnsupportedDependency: cargo_unsupported_dependency (Invalid), a dependency of Cargo's unstable artifact dependencies
	// (R-CARGO-010).
	CodeCargoUnsupportedDependency = "cargo_unsupported_dependency"
	// CodeCargoNameTaken: cargo_name_taken (Conflict), a publish whose name is a held crate's canonical name in another spelling
	// (R-CARGO-004).
	CodeCargoNameTaken = "cargo_name_taken"
	// CodeCargoVersionExists: cargo_version_exists (Conflict), a publish of a version the repository holds, has in the trash or
	// deleted with another .crate (R-CARGO-011).
	CodeCargoVersionExists = "cargo_version_exists"
)

// Codes of the Go format (formats/go.md R-GO-003 to R-GO-007, Q-GO-2). The publish answers each as one line of text,
// "<code>: <detail>" (Q-GO-8), which curl and the go command print.
const (
	// CodeInvalidModule: invalid_module (Invalid), a module path, a version, a module zip or a go.mod the go command's rules refuse
	// (R-GO-003 to R-GO-005), and a publish of golang.org/toolchain (R-GO-006).
	CodeInvalidModule = "invalid_module"
	// CodeGoVersionExists: go_version_exists (Conflict), a module version published, in the trash, or deleted with other files
	// (R-GO-007).
	CodeGoVersionExists = "go_version_exists"
	// CodeGoPathConfused: go_path_confused (Conflict), a module path that differs from a held module's only by case (Q-GO-2).
	CodeGoPathConfused = "go_path_confused"
	// CodeGoNotCached: go_not_cached (Conflict), a copy of a module version from a remote repository whose cache holds its .mod or its
	// .zip but not both (R-GO-009, Q-GO-40).
	CodeGoNotCached = "go_not_cached"
	// CodeGoNotVerified: go_not_verified (Forbidden), a stored .zip or .mod of a remote whose checksum policy is require, without a record
	// that the checksum database verified the version, on every route that serves a stored file (R-GO-012, Q-GO-10791).
	CodeGoNotVerified = "go_not_verified"
	// CodeGoSumDBNotRelayed: go_sumdb_not_relayed (Forbidden), the question `sumdb/<name>/supported` of a repository that does not relay
	// that checksum database to the caller: 404 would send the go command to the database itself, past Quader (R-GO-014, Q-GO-44).
	CodeGoSumDBNotRelayed = "go_sumdb_not_relayed"
)

// Codes of the Conda format (formats/conda.md R-CONDA-003 to R-CONDA-005).
const (
	// CodeCondaInvalidPackage: conda_invalid_package (Invalid), a file name, a .conda or a .tar.bz2, or its info/index.json, that
	// CEP-26, CEP-35 or Quader's bounds refuse (R-CONDA-003, R-CONDA-004).
	CodeCondaInvalidPackage = "conda_invalid_package"
	// CodeCondaFileExists: conda_file_exists (Conflict), a publish or a copy to a path the channel holds with other bytes or has in the trash
	// (R-CONDA-009, Q-CONDA-6).
	CodeCondaFileExists = "conda_file_exists"
	// CodeCondaNameFull: conda_name_full (Conflict), an upload, a copy or a restore of a file whose name's shard in the subdir would hold more
	// than Quader reads of one shard (R-CONDA-008, R-CONDA-011).
	CodeCondaNameFull = "conda_name_full"
)

// Codes of the Composer format's rule libraries (formats/composer.md R-COMPOSER-003, R-COMPOSER-004, R-COMPOSER-010). Each answers 422
// with Composer's JSON error body, whose first 200 bytes Composer prints (R-COMPOSER-008).
const (
	// CodeComposerInvalidName: composer_invalid_name (Unprocessable), a package name outside Composer's rule (R-COMPOSER-003).
	CodeComposerInvalidName = "composer_invalid_name"
	// CodeComposerInvalidVersion: composer_invalid_version (Unprocessable), a version Composer's VersionParser does not normalize, or
	// one longer than 256 bytes (R-COMPOSER-004).
	CodeComposerInvalidVersion = "composer_invalid_version"
	// CodeComposerInvalidConstraint: composer_invalid_constraint (Unprocessable), a version constraint Composer's VersionParser does
	// not read, or one beyond the bounds of 1,024 bytes and 64 alternatives (R-COMPOSER-004).
	CodeComposerInvalidConstraint = "composer_invalid_constraint"
	// CodeComposerInvalidArchive: composer_invalid_archive (Unprocessable), an archive whose composer.json Composer's rule does not
	// find, or a composer.json that is no JSON object within its bounds or whose member Composer's loader refuses (R-COMPOSER-010).
	CodeComposerInvalidArchive = "composer_invalid_archive"
	// CodeComposerArchiveMismatch: composer_archive_mismatch (Unprocessable), an upload whose composer.json names another package or
	// another normalized version than the path it is uploaded to (R-COMPOSER-009).
	CodeComposerArchiveMismatch = "composer_archive_mismatch"
	// CodeComposerVersionExists: composer_version_exists (Conflict), an upload of a normalized version the package holds with other
	// bytes (R-COMPOSER-011, Q-COMPOSER-14).
	CodeComposerVersionExists = "composer_version_exists"
	// CodeComposerTooManyVersions: composer_too_many_versions (Conflict), an upload of a new version to a package that holds 20,000,
	// the most one metadata document lists (R-COMPOSER-005).
	CodeComposerTooManyVersions = "composer_too_many_versions"
)

// Codes of the RubyGems format's rule libraries (formats/rubygems.md R-GEMS-003, R-GEMS-004). The format answers each as one line of
// text, which gem push prints (R-GEMS-007).
const (
	// CodeRubyGemsInvalidName: rubygems_invalid_name (Unprocessable), a gem name outside RubyGems' rules (R-GEMS-003).
	CodeRubyGemsInvalidName = "rubygems_invalid_name"
	// CodeRubyGemsInvalidVersion: rubygems_invalid_version (Unprocessable), a version outside Gem::Version's grammar (R-GEMS-003).
	CodeRubyGemsInvalidVersion = "rubygems_invalid_version"
	// CodeRubyGemsInvalidRequirement: rubygems_invalid_requirement (Unprocessable), a requirement outside Gem::Requirement's grammar
	// (R-GEMS-003).
	CodeRubyGemsInvalidRequirement = "rubygems_invalid_requirement"
	// CodeRubyGemsInvalidPlatform: rubygems_invalid_platform (Unprocessable), a platform that is not ruby or Gem::Platform's own
	// spelling of it (R-GEMS-003).
	CodeRubyGemsInvalidPlatform = "rubygems_invalid_platform"
	// CodeRubyGemsInvalidGem: rubygems_invalid_gem (Unprocessable), a .gem the reader refuses or that crosses a bound (R-GEMS-004).
	CodeRubyGemsInvalidGem = "rubygems_invalid_gem"
	// CodeRubyGemsNameTaken: rubygems_name_taken (Conflict), a push whose name differs from a held gem's only by case (R-GEMS-003).
	CodeRubyGemsNameTaken = "rubygems_name_taken"
	// CodeRubyGemsVersionExists: rubygems_version_exists (Conflict), a push of a file the repository holds with other bytes, has in the
	// trash or keeps as a tombstone of other bytes, or of a version equal in order to a held one (R-GEMS-010).
	CodeRubyGemsVersionExists = "rubygems_version_exists"
	// CodeRubyGemsInvalidPush: rubygems_invalid_push (Unprocessable), a push whose form or attestations Quader does not read (R-GEMS-009).
	CodeRubyGemsInvalidPush = "rubygems_invalid_push"
	// CodeRubyGemsDeployPath: rubygems_deploy_path (Unprocessable), a .gem deployed through /files/ to a path other than its own
	// (R-GEMS-011).
	CodeRubyGemsDeployPath = "rubygems_deploy_path"
)

// Codes of the pub format's rule libraries (formats/pub.md R-PUB-003, R-PUB-004). The format answers each in pub's own error shape,
// which the client prints (R-PUB-005).
const (
	// CodePubInvalidName: pub_invalid_name (Invalid), a package name outside the client's rule or Quader's bound (R-PUB-003).
	CodePubInvalidName = "pub_invalid_name"
	// CodePubInvalidVersion: pub_invalid_version (Invalid), a version pub_semver does not read or beyond Quader's bound (R-PUB-003).
	CodePubInvalidVersion = "pub_invalid_version"
	// CodePubInvalidConstraint: pub_invalid_constraint (Invalid), a version constraint pub_semver does not read or beyond Quader's
	// bound (R-PUB-003).
	CodePubInvalidConstraint = "pub_invalid_constraint"
	// CodePubInvalidArchive: pub_invalid_archive (Unprocessable), a package archive the reader refuses or whose pubspec.yaml crosses
	// a bound or holds what Dart's YAML reader refuses or JSON cannot hold (R-PUB-004).
	CodePubInvalidArchive = "pub_invalid_archive"
	// CodePubInvalidUpload: pub_invalid_upload (Invalid), an upload that is no multipart/form-data form with a part file (R-PUB-009).
	CodePubInvalidUpload = "pub_invalid_upload"
	// CodePubNameTaken: pub_name_taken (Conflict), a publish whose name differs from a held package's only by case (R-PUB-003).
	CodePubNameTaken = "pub_name_taken"
	// CodePubVersionExists: pub_version_exists (Conflict), a version published with other bytes, in the trash, deleted within 90 days
	// with other bytes, or equal to a published one in pub's order (R-PUB-010).
	CodePubVersionExists = "pub_version_exists"
)

// Codes of the Conan format (formats/conan.md R-CONAN-003, R-CONAN-004, R-CONAN-006, R-CONAN-011 to R-CONAN-013). The format answers each as one line
// "<code>: <sentence>", which the client prints (R-CONAN-010).
const (
	// CodeConanInvalidReference: conan_invalid_reference (Invalid), a reference outside Conan's rule (R-CONAN-003).
	CodeConanInvalidReference = "conan_invalid_reference"
	// CodeConanInvalidVersionRange: conan_invalid_version_range (Invalid), a version range Conan does not read (R-CONAN-004).
	CodeConanInvalidVersionRange = "conan_invalid_version_range"
	// CodeConanInvalidManifest: conan_invalid_manifest (Invalid), a conanmanifest.txt Conan does not write (R-CONAN-012).
	CodeConanInvalidManifest = "conan_invalid_manifest"
	// CodeConanInvalidConaninfo: conan_invalid_conaninfo (Invalid), a binary's conaninfo.txt Conan does not read (R-CONAN-012).
	CodeConanInvalidConaninfo = "conan_invalid_conaninfo"
	// CodeConanInvalidArchive: conan_invalid_archive (Invalid), an archive of a revision Quader does not read (R-CONAN-012).
	CodeConanInvalidArchive = "conan_invalid_archive"
	// CodeConanRevisionMismatch: conan_revision_mismatch (Invalid), a revision's files that are not what its identity says
	// (R-CONAN-012).
	CodeConanRevisionMismatch = "conan_revision_mismatch"
	// CodeConanInvalidUpload: conan_invalid_upload (Invalid), a file Conan does not upload to a revision, one that arrived with another
	// SHA-1 than the client sent, or a binary whose recipe revision the repository does not hold (R-CONAN-011).
	CodeConanInvalidUpload = "conan_invalid_upload"
	// CodeConanRevisionComplete: conan_revision_complete (Invalid), other bytes for a file of a complete revision (R-CONAN-013). It is a
	// 400 as every refusal of an upload's file, because the client shows no other status's body (Q-CONAN-7).
	CodeConanRevisionComplete = "conan_revision_complete"
	// CodeConanSearchTooLarge: conan_search_too_large (Invalid), a recipe search that matches more than 10,000 references, or a binary
	// search whose answer would be larger than 16 MiB (R-CONAN-006).
	CodeConanSearchTooLarge = "conan_search_too_large"
	// CodeConanRecipeMissing: conan_recipe_missing (Conflict), a binary restored or copied into a repository that does not hold its
	// recipe revision (R-CONAN-015).
	CodeConanRecipeMissing = "conan_recipe_missing"
	// CodeConanNotCached: conan_not_cached (Conflict), a copy of a revision from a remote repository that lacks a file the revision's
	// manifest names and could not fetch it, or whose upstream no longer has it (Q-CONAN-57). The reason of a failed fetch is the
	// message's own (storage.md Q-STOR-21860).
	CodeConanNotCached = "conan_not_cached"
)

// Codes of the CRAN format (formats/cran.md R-CRAN-003, R-CRAN-004, R-CRAN-010 to R-CRAN-012). The format answers each as one line
// "<code>: <sentence>" of text, which curl prints with --fail-with-body; R prints the status line alone (R-CRAN-007).
const (
	// CodeCranInvalidPackage: cran_invalid_package (Unprocessable), a package file R-CRAN-004's reader refuses (R-CRAN-010).
	CodeCranInvalidPackage = "cran_invalid_package"
	// CodeCranWrongPath: cran_wrong_path (Unprocessable), an upload to a path that is not its file's: another name or version, a
	// source package below bin/, a binary below src/contrib/, a binary whose Built names another R, OS type or platform than its
	// directory, or a subdirectory of src/contrib/ (R-CRAN-010, R-CRAN-011).
	CodeCranWrongPath = "cran_wrong_path"
	// CodeCranVersionExists: cran_version_exists (Conflict), an upload of a version its directory holds with other bytes, holds in the
	// trash, or holds as a version R holds equal (R-CRAN-012).
	CodeCranVersionExists = "cran_version_exists"
	// CodeCranNameTaken: cran_name_taken (Conflict), an upload whose name differs from a stored package's only by case (R-CRAN-003).
	CodeCranNameTaken = "cran_name_taken"
	// CodeHexInvalidPackage: hex_invalid_package (Unprocessable), a publish or a deploy of a tarball R-HEX-005's reader refuses or whose
	// name, version, apps or requirements R-HEX-003 refuses (R-HEX-010), or of a documentation that is no gzipped tar the client unpacks
	// (R-HEX-013).
	CodeHexInvalidPackage = "hex_invalid_package"
	// CodeHexVersionExists: hex_version_exists (Unprocessable), a publish of a version the repository holds with other bytes or in the
	// trash; a published version is never replaced (R-HEX-010, Q-HEX-12).
	CodeHexVersionExists = "hex_version_exists"
	// CodeHexWrongPath: hex_wrong_path (Unprocessable), a deploy to a path that is not a tarball's, or a publish whose path names
	// another package than its tarball (R-HEX-010, R-HEX-011).
	CodeHexWrongPath = "hex_wrong_path"
	// CodeHexUpstreamUnverified: hex_upstream_unverified (UpstreamFailed), a file of a remote's upstream that failed a check before it was
	// stored: its signature, a key list, the freshness, the package or the repository it names (R-HEX-016, Q-HEX-75).
	CodeHexUpstreamUnverified = "hex_upstream_unverified"
	// CodeHexUpstreamKeyRequired: hex_upstream_key_required (Invalid), the problem of a remote's field refused without a key of its
	// upstream (R-HEX-016, Q-HEX-72): the field's entry is invalid_value with the reason refused and this problem, so that the form says
	// it in the reader's language.
	CodeHexUpstreamKeyRequired = "hex_upstream_key_required"
)

// Codes of the VS Code extension format (formats/vsx.md R-VSX-003, R-VSX-007). The format answers each in Open VSX's shape
// {"error": <text>, "code": <code>} (R-VSX-011).
const (
	// CodeVSXInvalidName: vsx_invalid_name (Invalid), an extension ID, a namespace or a name outside Open VSX's rule (R-VSX-003).
	CodeVSXInvalidName = "vsx_invalid_name"
	// CodeVSXInvalidVersion: vsx_invalid_version (Invalid), a version that is no Semantic Versioning 2.0 version Open VSX holds
	// (R-VSX-003).
	CodeVSXInvalidVersion = "vsx_invalid_version"
	// CodeVSXInvalidPlatform: vsx_invalid_platform (Invalid), a target platform Open VSX does not know (R-VSX-003).
	CodeVSXInvalidPlatform = "vsx_invalid_platform"
	// CodeVSXInvalidQuery: vsx_invalid_query (Invalid), a gallery query that is no JSON of the gallery's shape (R-VSX-007).
	CodeVSXInvalidQuery = "vsx_invalid_query"
	// CodeVSXQueryTooLarge: vsx_query_too_large (TooLarge), a gallery query past one of its bounds (R-VSX-007, Q-VSX-9, Q-VSX-36).
	CodeVSXQueryTooLarge = "vsx_query_too_large"
	// CodeVSXUpstreamSignatureInvalid: vsx_upstream_signature_invalid (UpstreamFailed), a .vsix whose upstream lists a signature that
	// does not verify it, or a .sigzip that holds none (R-VSX-015, Q-VSX-40).
	CodeVSXUpstreamSignatureInvalid = "vsx_upstream_signature_invalid"
	// CodeVSXUpstreamKeyUntrusted: vsx_upstream_key_untrusted (UpstreamFailed), a .vsix no key of vsx.upstreamKeys signs (R-VSX-015,
	// Q-VSX-9660).
	CodeVSXUpstreamKeyUntrusted = "vsx_upstream_key_untrusted"
	// CodeVSXInvalidPackage: vsx_invalid_package (Invalid), a publish whose body is no .vsix Quader reads, or whose package.json and
	// manifest name another extension or version (R-VSX-028).
	CodeVSXInvalidPackage = "vsx_invalid_package"
	// CodeVSXVersionExists: vsx_version_exists (Conflict), a publish or a copy of a version and platform the repository holds with other
	// bytes or in the trash; a published .vsix is never replaced (R-VSX-028, Q-VSX-26).
	CodeVSXVersionExists = "vsx_version_exists"
)

// Codes of the Maven format (formats/maven.md R-MVN-005 to R-MVN-008, R-MVN-028). A deploy answers each as one line of text,
// "<code>: <detail>" (Q-MVN-22): Maven prints the status line, curl the text.
const (
	// CodeMavenFileExists: maven_file_exists (Conflict), a release file, or a snapshot build's, stored or removed with other bytes
	// (R-MVN-006, Q-MVN-6).
	CodeMavenFileExists = "maven_file_exists"
	// CodePOMCoordinates: pom_coordinates (Conflict), a POM whose coordinates, its parent's applied, are not its path's (R-MVN-007).
	CodePOMCoordinates = "pom_coordinates"
	// CodeInvalidPOM: invalid_pom (Invalid), a POM Quader cannot read: no XML of a project, an element of its identity given twice, a
	// coordinate missing or a `${…}` the POM alone does not resolve (R-MVN-007).
	CodeInvalidPOM = "invalid_pom"
	// CodeVersionPolicy: version_policy (Invalid), a release deployed to a repository that takes snapshots only, or the other way
	// round (R-MVN-005).
	CodeVersionPolicy = "version_policy"
	// CodeSnapshotChecksumWithoutFile: snapshot_checksum_without_file (Conflict), a checksum file of a snapshot's base-version name whose
	// file the uploader's newest stamped build does not hold (R-MVN-028, Q-MVN-56).
	CodeSnapshotChecksumWithoutFile = "snapshot_checksum_without_file"
)

// Codes of the assistant (agent.md R-AGENT-001 to R-AGENT-009).
const (
	// CodeAgentEndpointInsecure: agent_endpoint_insecure (Invalid, 400), a model endpoint or an address of the manual's search that is
	// plain http to a host that is not a loopback address (Q-AGENT-16).
	CodeAgentEndpointInsecure = "agent_endpoint_insecure"
	// CodeAgentOff: agent_off (Conflict), a turn while no model endpoint and model are set (R-AGENT-001).
	CodeAgentOff = "agent_off"
	// CodeAgentLimitReached: agent_limit_reached (RateLimited), a turn over the user's budget of turns or tokens of the UTC day
	// (R-AGENT-009); Retry-After names the next UTC midnight.
	CodeAgentLimitReached = "agent_limit_reached"
	// CodeAgentTurnRunning: agent_turn_running (Conflict), a turn while the same user's previous turn still runs on any replica; a
	// user's turns run one at a time (R-AGENT-009, Q-AGENT-33).
	CodeAgentTurnRunning = "agent_turn_running"
	// CodeAgentTurnBounded: agent_turn_bounded, the error event of a turn that reached its bound of model calls or time (R-AGENT-003).
	CodeAgentTurnBounded = "agent_turn_bounded"
	// CodeAgentModelFailed: agent_model_failed (UpstreamFailed), the model endpoint refused a call, failed, did not answer or sent more
	// than Quader reads in a turn or in one event (Q-AGENT-73, Q-AGENT-75); the error event of a turn. Of the endpoint's answer only its
	// status reaches the browser, and of an error it streams the type and the code (Q-AGENT-76).
	CodeAgentModelFailed = "agent_model_failed"
	// CodeAgentNotAllowed: agent_not_allowed (Forbidden), a turn of a caller the setting does not let use the assistant: a user the
	// switch and the lists keep out, or an anonymous caller while the anonymous switch is off (R-AGENT-001, R-AGENT-002).
	CodeAgentNotAllowed = "agent_not_allowed"
	// CodeAgentAnonymousUnavailable: agent_anonymous_unavailable (Conflict), the anonymous switch turned on while the default endpoint
	// admits no request without a credential (R-AGENT-002, Q-AGENT-55).
	CodeAgentAnonymousUnavailable = "agent_anonymous_unavailable"
)

// CodeInfo documents one code for the problem catalog.
type CodeInfo struct {
	Code   string
	Kind   Kind
	Title  string
	Detail string // what the code means and what a client may do about it
}

// registry is frozen at start-up: it is filled by this literal and never written.
var registry = []CodeInfo{
	{CodeInternal, Internal, "Internal error", "The server failed in a way the client cannot fix. Quote the request ID when reporting it."},
	{CodeInvalid, Invalid, "Malformed request", "The request cannot be read: unparsable JSON, a value of the wrong type, an unknown or duplicate field, or an unknown query parameter."},
	{CodeValidation, Unprocessable, "Validation failed", "The request was read and one or more of its values are refused: errors names each field, query parameter or header with the rule it breaks."},
	{CodeUnauthenticated, Unauthenticated, "Authentication required", "The request carries no valid credential."},
	{CodeNotImplemented, NotImplemented, "Not implemented", "The operation is defined but not implemented by this build of Quader yet."},
	{CodeForbidden, Forbidden, "Forbidden", "The credential is valid but the operation is not permitted."},
	{CodeNotFound, NotFound, "Not found", "The resource does not exist or is not visible to the caller."},
	{CodeMethodNotAllowed, MethodNotAllowed, "Method not allowed", "The resource does not support the method; see the Allow header."},
	{CodeConflict, Conflict, "Conflict", "The request conflicts with the current state of the resource."},
	{CodePreconditionFailed, PreconditionFailed, "Precondition failed", "A conditional request header did not match."},
	{CodeTooLarge, TooLarge, "Payload too large", "The request body exceeds the permitted size, or it is JSON with more values than the operation reads: 100,000 for most."},
	{CodeUnsupported, Unsupported, "Unsupported media type", "The request body has a content type the endpoint does not accept."},
	{CodeRateLimited, RateLimited, "Too many requests", "Retry after the period in the Retry-After header."},
	{CodeQuotaExceeded, InsufficientStorage, "Quota exceeded", "A storage limit prevents the write and nothing was stored: a quota, the installation's capacity limit, or an object store that is full. A download from a remote repository gets it too, when the document that would name the file could not be stored. The problem's members name the limit (scope; for a full store the connection and the store's code). Retrying does not help until an administrator frees space or raises the limit."},
	{CodeUnavailable, Unavailable, "Service unavailable", "A dependency is temporarily unavailable, other changes of the same data were being stored at the same time and this change was not stored, or a remote repository the request needs was changed or deleted while the request ran; retry after the Retry-After period. A Hex repository without a signing key in use answers this code too, until whoever manages it reinstates its key or adds and promotes a new one."},
	{CodeUpstreamFailed, UpstreamFailed, "Upstream failed", "The upstream registry answered with an error or could not be reached."},
	{CodeUpstreamTimeout, UpstreamTimeout, "Upstream timeout", "The upstream registry did not answer in time."},
	{CodeUpstreamBodyShort, UpstreamFailed, "Upstream answer cut short", "The connection ended before the upstream sent the whole body its Content-Length announced. Nothing was stored; a later attempt may succeed."},
	{CodeRepositoryNotFound, NotFound, "Repository not found", "No repository has the requested key."},
	{CodeDatabaseUnavailable, Unavailable, "Database unavailable", "PostgreSQL cannot be reached; retry after the Retry-After period."},
	{CodeEgressDenied, UpstreamFailed, "Egress denied", "The address policy of the outbound client refuses the upstream address."},
	{CodeKeyRingIncompatible, Conflict, "Key ring incompatible", "A live replica lacks a key that is active elsewhere or referenced by a sealed value."},
	{CodeObjectStoreUnavail, Unavailable, "Object store unavailable", "The S3-compatible object store cannot be reached. From a remote repository also: the document that names what was asked for could not be stored, so it is not known whether it exists."},
	{CodeUploadStagingLimit, RateLimited, "Upload staging limit", "The caller's open upload sessions stage the most bytes one caller may stage across every repository (storage.uploads.max_staged_bytes); finish or cancel an upload, or retry after the Retry-After period."},
	{CodeUploadUnknown, NotFound, "Upload unknown", "The upload session does not exist, has expired, is finished, or belongs to another principal, repository or name."},
	{CodeUploadInvalid, RangeNotSatisfiable, "Upload out of order", "The chunk does not start at the number of bytes the session has received, or another request holds the session; the Range header names the bytes received. A chunk whose range the format cannot read is refused with 400."},
	{CodeUploadDigestInvalid, Invalid, "Upload digest invalid", "The received bytes do not hash to the digest the closing request names. The session stays open."},
	{CodeUploadTooLarge, TooLarge, "Upload too large", "The upload session would receive more than its bound or than the length its start declared; the message names the bound and the setting that raises it. The session is aborted."},
	{CodeDownloadLimitReached, RateLimited, "Download limit reached", "A download limit of the caller (bytes an hour or a day) is used up; nothing was downloaded. The members figure, limit, windowSeconds and retryAfterSeconds name it; retry after the Retry-After period."},
	{CodeUpstreamLimitReached, RateLimited, "Upstream limit reached", "The caller's or the repository's budget of fetches from the upstream is used up; what is cached can still be downloaded. The members name the figure; retry after the Retry-After period."},
	{CodeTooManyParallelTransfers, RateLimited, "Too many parallel transfers", "The caller has as many transfers running as its limit allows; a pull or an install holds several. Retry after the Retry-After period."},
	{CodeCallerBlocked, RateLimited, "Caller blocked", "The caller was refused so often that it is blocked for a while; the Retry-After period is what remains of the block."},
	{CodeLimitAboveMaximum, Unprocessable, "Limit above maximum", "A figure of a project's or a repository's rule is above what the instance gives the caller and above the project's maximum; errors names each figure with its cap."},
	{CodeInvalidFigure, Unprocessable, "Invalid figure", "A figure of a rule or a profile is not a whole number of at least 1, or empty for unlimited; a burst needs its rate and is at least the rate."},
	{CodeInvalidWho, Unprocessable, "Invalid caller of a rule", "The rule names a caller that a rule of this place cannot name."},
	{CodeAssignmentExists, Conflict, "Rule exists", "This place has a rule for this caller already; change that rule instead."},
	{CodeAssignmentLimit, Conflict, "Rule limit reached", "The project and its repositories hold 1,000 rules of the download limits, the most they may hold together; delete a rule first."},
	{CodeAssignmentBuiltin, Conflict, "Built-in rule", "A built-in rule can be changed, not deleted."},
	{CodeProfileInUse, Conflict, "Profile in use", "A rule or a project's maximum names the profile; change them first."},
	{CodeProfileBuiltin, Conflict, "Built-in profile", "A built-in profile cannot be deleted."},
	{CodeProfileImmutable, Conflict, "Profile Unlimited", "The figures of the profile Unlimited stay empty."},
	{CodeBlockEnded, Conflict, "Block ended", "The block of the caller has ended already."},
	{CodePackageExists, Conflict, "Package exists", "A package of this name was created again since its versions went to the trash; delete it first to restore them."},
	{CodeHuggingFaceTooManyRefs, Unprocessable, "Too many branches and tags", "A Hugging Face model or dataset holds at most 10,000 branches and tags, and the new name or the restore from the trash would bring it above that. Delete branches or tags it no longer needs, then try again. Nothing was changed."},
	{CodeShuttingDown, Unavailable, "Shutting down", "The replica is draining; retry on another replica."},
	{CodeServerBusy, Unavailable, "Server busy", "The replica is at server.max_in_flight or another concurrency bound; retry after the Retry-After period, the request can succeed on another replica."},
	{CodeDatabaseTimeout, Unavailable, "Database timeout", "A statement exceeded its time limit (statement_timeout or lock_timeout); retry after the Retry-After period. A wait for another change that Quader can name answers repository_busy or change_in_progress instead."},
	{CodeHandlerTimeout, Unavailable, "Handler timeout", "The request did not finish within api.handler_timeout (25 seconds by default) and was cut off; what it had changed by then may have been kept or rolled back. Work that can take longer runs as a job (R-API-015)."},
	{CodeMisdirectedRequest, Misdirected, "Misdirected request", "The host of the request is not one this endpoint answers for. Send the request to the endpoint that serves the host, on a new connection."},

	// >>> M1 audit
	{CodeInvalidAuditRange, Invalid, "Invalid audit range", "The time range of the audit query or export is missing, ends before it starts, or exceeds the 400 days an export may cover. Send from and to as RFC 3339 times, with to after from."},
	// <<< M1 audit
	//
	// >>> M1 api
	{CodeInvalidCursor, Invalid, "Invalid cursor", "The cursor was not issued by this server, is of an unsupported version, or was issued for other filters or another sort order. Restart the traversal without a cursor."},
	{CodeInvalidHeader, Invalid, "Invalid header", "A Quader request header has an invalid value; the detail names the header."},
	{CodeAlreadyExists, Conflict, "Already exists", "A resource with this key or name exists already."},
	{CodeIdempotencyInFlight, Conflict, "Idempotent request in progress", "The first request with this Idempotency-Key has not finished. Retry after the Retry-After period; the retry replays its outcome."},
	{CodeIdempotencyKeyReused, Unprocessable, "Idempotency key reused", "The Idempotency-Key was used before with another method, route, query, precondition or body. Use a new key for a different request."},
	{CodePreconditionRequired, PreconditionRequired, "Precondition required", "The operation needs an If-Match header carrying the ETag the client loaded, or * to overwrite deliberately."},
	{CodeReservedName, Unprocessable, "Reserved name", "The name is reserved: a route of the collection uses it as a literal path segment, or the format's clients read a repository key of that name as a part of the protocol."},
	{CodeManagedByConfig, Conflict, "Managed by the Helm configuration", "The value is set in the Helm configuration and cannot be changed through the API; change it there."},
	// <<< M1 api
	//
	// >>> M1 identity
	{CodeInvalidToken, Unauthenticated, "Invalid token", "The token is malformed, unknown, expired or revoked. The response does not say which; request a new token."},
	{CodeInvalidGrant, Unauthenticated, "Invalid download grant", "The grant in the URL is malformed, altered, expired, names a token that is no longer valid, or stands on a route that takes none. Ask the registry's API for the URL again."},
	{CodeCredentialsRequired, Unauthenticated, "Credentials required", "The request carries no credential and anonymous access is off or does not cover it."},
	{CodeInvalidCredentials, Unauthenticated, "Invalid credentials", "The credentials were refused."},
	{CodePrincipalDisabled, Unauthenticated, "Principal disabled", "The credential is valid but its owner is disabled."},
	{CodeInvalidScope, Unprocessable, "Invalid scope", "The token scope has an unknown field or action, an unknown endpoint, or exceeds the size limits."},
	{CodeInvalidTTL, Unprocessable, "Invalid lifetime", "Give ttlSeconds (at least 60, or 0 for a non-expiring service-account token) or expiresAt, not both, and at least 60 seconds ahead."},
	{CodeTTLExceedsMaximum, Unprocessable, "Lifetime exceeds the maximum", "The requested lifetime is above the maximum for the token type; Quader does not clamp it."},
	{CodeLoginRegistryNotFound, Unprocessable, "Login registry not found", "npm's web login was started at an address that names no enabled npm repository the approver can see, so no token is made for it. Cancel the login, correct the registry address in the client's configuration and log in again."},
	{CodeDefaultAboveMaximum, Unprocessable, "Default above maximum", "A default lifetime must not exceed its maximum."},
	{CodeExceedsCeiling, Invalid, "Exceeds the configured ceiling", "A runtime value must not exceed the ceiling set in the Helm configuration."},
	{CodeNonExpiringNotAllowed, Invalid, "Non-expiring token not allowed", "Only a service-account token can be non-expiring, and only while the configuration allows it."},
	{CodeNonExpiringRestricted, Forbidden, "Non-expiring token restricted", "Only an administrator may create a non-expiring service-account token."},
	{CodePATNotAllowed, Forbidden, "Personal tokens not allowed", "Personal tokens are restricted to members of the configured groups."},
	{CodeCITokenRestricted, Forbidden, "CI token restricted", "A CI token cannot create or rotate tokens."},
	{CodeTokenAlreadyIssued, Conflict, "Token already issued", "The secret of this request was issued by an earlier identical request and is not shown again."},
	{CodeTokenLimitReached, Conflict, "Token limit reached", "The principal holds the maximum number of active tokens; revoke one first."},
	{CodeTechnicalTokenActive, Conflict, "Technical token active", "The technical token has a live secret; rotate it instead of issuing a new one."},
	{CodeTechnicalTokenLimitReached, Conflict, "Technical token limit reached", "The service account holds the maximum number of technical tokens, ended ones included; delete one first."},
	{CodeServiceAccountLimitReached, Conflict, "Service account limit reached", "The project holds 1,000 service accounts, those of its repositories included, the most a project holds; delete one first."},
	{CodeDerivationExceedsParent, Forbidden, "Derivation exceeds the presenting token", "A token created with a token must not outlive or outrank it."},
	{CodeDescriptionRequired, Invalid, "Description required", "A token needs a description of 1 to 1024 characters."},
	{CodeNotAToken, NotFound, "Not a token", "The request is not authenticated by a token."},
	{CodeManagedBySCIM, Conflict, "Managed by SCIM", "The object is owned by the identity provider and cannot be changed here."},
	{CodePublicNotAllowed, Conflict, "Public level not allowed", "The default endpoint admits no request without a credential (endpoints.default.auth.anonymous is false), so no visibility level can be set to public."},
	{CodeVisibilityLevelRestricted, Forbidden, "Visibility level restricted", "The installation restricts this visibility level to administrators (restrictedLevels of the visibility settings). A level an object already has may be kept and lowered; choosing it anew needs security-settings:write. The problem names the level at its member in errors."},
	{CodeAutoJoinAdminConflict, Conflict, "Auto-join conflicts with an administration role", "A group with an administration role binding cannot be an auto-join group."},
	{CodeAutoJoinMemberConflict, Conflict, "Auto-join conflicts with a project membership", "A group that is a member of a project cannot be an auto-join group."},
	{CodeUsernameInvalid, Invalid, "Invalid username", "The username does not match the name rule or is reserved."},
	{CodeSubjectOrEmailRequired, Unprocessable, "Address or subject required", "The provider has a public issuer, where anyone chooses a username: its first sign-in claims a pending link only by a verified address equal to the user's. Give the user's e-mail address, or the subject of the identity, which links it at once."},
	{CodeIdentityAlreadyLinked, Conflict, "Identity already linked", "The subject at the provider's issuer is linked to another user; an identity belongs to one user."},
	// <<< M1 identity
	//
	// >>> M1 login
	{CodeSessionExpired, Unauthenticated, "Session expired", "The session cookie names a session that has ended (logout, timeout, revocation). Sign in again."},
	{CodeReauthenticationRequired, Unauthenticated, "Re-authentication required", "The action mints a long-lived credential and needs a recent sign-in at the identity provider; start the re-authentication round trip and retry."},
	{CodeCSRFFailed, Forbidden, "CSRF check failed", "A cookie-authenticated request that changes state needs the X-CSRF-Token header of the session and a same-origin Origin or Sec-Fetch-Site."},
	{CodeProviderUnavailable, Unavailable, "Login provider unavailable", "The identity provider's discovery document could not be loaded yet; retry after the Retry-After period."},
	{CodeBreakGlassRestricted, Forbidden, "Not allowed for the local administrator", "The local administrator can neither own nor create tokens nor approve command-line logins."},
	{CodeBreakGlassImmutable, Conflict, "The local administrator is immutable", "The local administrator cannot be changed, disabled or deleted through the API, holds no login identity and joins no group; it is set in the Helm configuration."},
	{CodeBreakGlassRotating, Unavailable, "The local administrator's password is being rotated", "The local administrator's password was rotated and the server that answered does not hold the new one yet; local login resumes once it does, so retry after the Retry-After period."},
	{CodeLocalLoginDisabled, Forbidden, "Local login disabled", "The local administrator is disabled or has no password configured."},
	{CodeBreakGlassLocked, RateLimited, "Local administrator locked", "Too many failed local logins; the account is locked until the Retry-After period has passed or an administrator unlocks it."},
	{CodeSecurityKeyRequired, Unauthenticated, "Security key required", "A security key is declared for the local administrator: the sign-in needs the password and the assertion of a declared key, from POST /auth/local/challenge and the browser's security-key step."},
	{CodeSecurityKeyNotDeclared, Conflict, "No security key declared", "No security key is declared for the local administrator, so there is no challenge to answer; sign in with the password alone."},
	{CodeSessionRequired, Forbidden, "Session required", "The operation is taken only by a person signed in in the browser: a connected account's access, which is sealed with the session's cookie, the approval of a command-line login, making or showing again a link to a stored file, and a turn of the assistant. A personal access token, a service-account token or a CI token never reaches it."},
	{CodeCIHostUnknown, Conflict, "No host for the CI job", "The CI snippet names a host for the token exchange and one for each repository, each an endpoint that serves it and takes CI tokens (endpoints.<name>.auth.tokenTypes with cit, boundTokensOnly off); no such endpoint can be named to the caller."},
	{CodeCIProviderTokenOnly, Conflict, "Connect with a token", "The provider connection has no app registration: paste a token with read access instead."},
	{CodeCIProviderAppOnly, Conflict, "Connect through the app", "The provider connection has an app registration: connect through it instead of pasting a token."},
	{CodeCIProviderTokenRejected, Unprocessable, "Token rejected by the provider", "The provider did not accept the token: it is unknown, expired or lacks read access to the user's account."},
	{CodeCIProviderUnavailable, UpstreamFailed, "Provider unavailable", "The provider did not answer or answered with an error. Try again; the detail names the call and the status."},
	{CodeConnectRequired, Conflict, "Connect the account", "This sign-in holds no access to the account at the provider, or the provider no longer accepts it: connect the account again (startUrl), or paste a token where the connection has no app."},
	{CodeCIProviderSSORequired, Forbidden, "Single sign-on required", "GitHub shows the organization's data only after the app is authorized for its SAML single sign-on: authorize it at GitHub (authorizeUrl), then search again."},
	{CodeCIProviderRateLimited, RateLimited, "Provider rate limit", "The provider limits the requests of this account; try again after the time it names (retryAt, Retry-After)."},
	{CodePickNotSupported, Unprocessable, "Cannot be picked", "The tokens of the issuer's CI system carry no claim for what was picked, so it cannot become a pin."},
	// <<< M1 login
	//
	// >>> M1 authz
	{CodeAuthzStale, Unavailable, "Authorization state not confirmed", "The replica could not confirm that its grant index is current within the wait of R-AUTHZ-028; retry after the Retry-After period, the request can succeed on another replica."},
	{CodeAuthzEpochUnknown, PreconditionFailed, "Authorization epoch unknown", "Quader-Authz-Min-Epoch names an epoch the database has not reached. Stop sending that epoch and read the changed object again."},
	{CodeRoleNotAllowed, Unprocessable, "Role not allowed", "System roles are bound to users, groups and service accounts only; never to anonymous, authenticated or CI identity mappings."},
	{CodeActionNotAllowed, Invalid, "Action not allowed for this principal", "The principal kind cannot hold the action, for example manage for a CI identity mapping."},
	{CodeInvalidPattern, Unprocessable, "Invalid pattern or selector", "A package-name pattern, path pattern or repository selector has invalid syntax or exceeds the limits of R-AUTHZ-005."},
	{CodeRoleBindingManagedByConfiguration, Conflict, "Role binding managed by the Helm configuration", "The binding is declared in config.authz.role_bindings of the Helm configuration and is applied by quader migrate; remove it there."},
	{CodePolicyLimitReached, Conflict, "Policy limit reached", "A project holds at most 500 permission policies, with at most 5,000 package and path patterns in all of them together. Delete a policy, or merge patterns, first."},
	{CodeRepositoryLimitReached, Conflict, "Repository limit reached", "The project holds 1,000 repositories, the most a project holds; delete one first, or use another project."},
	{CodeExternalCannotIssue, Forbidden, "External users issue no credentials", "An external user issues no technical token, no new secret of one and no CI mapping: what it issued could read every internal repository, which the user does not read. An Owner or an administrator who is not external issues it."},
	// <<< M1 authz
	//
	// >>> M5a projects
	{CodeRepositoryOutsideProject, Invalid, "Repository outside the project", "A project policy, a CI mapping of a project or a virtual repository of a project names a repository that is not in the project; a key that does not exist answers the same."},
	{CodeProjectAccountNotGroupable, Unprocessable, "Project service account cannot join a group", "A service account of a project is no group member: a group's grants would reach the project's account."},
	{CodeProjectNotEmpty, Conflict, "Project not empty", "The project still has repositories (also ones being deleted), service accounts or CI mappings; unassign the repositories and delete the accounts and the CI mappings first."},
	{CodeRepositoryInUse, Conflict, "Repository in use", "An object of the project still references the repository: a virtual repository's members, pin rules or deployment target, a project policy, or a CI mapping. Remove the references, then move it."},
	{CodeSecretValueRequired, Invalid, "Secret value required", "A stored secret stays only while everything that decides where it goes stays: with another address, or a new host that receives it or that it can reach, give it again or remove it. A project Owner gives an upstream secret as a value: a secret reference is the installation's."},
	{CodeOutboundPathRestricted, Invalid, "Outbound path restricted", "A project Owner's remote repository takes the installation's outbound path: outboundProxy.mode direct, a sourceNetwork and privateAddresses true are an administrator's, and stay only while the url and the extra hosts do."},
	// <<< M5a projects
	//
	// >>> M4 ci
	{CodeCINotImplemented, NotImplemented, "CI operation not implemented", "The operation is part of the CI federation and is not built in this release yet."},
	{CodePinRequired, Invalid, "Pin required", "A mapping of a public CI issuer needs an equals or in leaf without ignoreCase on an immutable ID claim (project_id, namespace_id) at the top level of its all."},
	{CodePinClaimNotImmutable, Invalid, "Pin claim not immutable", "pin_claims may name only the immutable ID claims of the issuer kind; a path or name claim changes on rename and transfer."},
	{CodeBrowseProviderInvalid, Invalid, "Pipeline picker of another CI system", "browse_provider names a connection of ci.providers of the issuer's own CI system: a GitLab issuer a gitlab connection, a GitHub issuer a github one, a Bitbucket issuer a bitbucket one, a Forgejo recipe a forgejo one; a CI system without a picker names none."},
	{CodePublicIssuerRequired, Invalid, "Public issuer required", "An issuer whose URL is public by construction (gitlab.com) is a public issuer."},
	{CodeIssuerManagedByConfiguration, Conflict, "Issuer managed by the Helm configuration", "The issuer is declared in config.ci.issuers of the Helm configuration and applied by quader migrate; change or remove it there. Its mappings stay writable."},
	{CodeDiscoveryUnreachable, Invalid, "Discovery unreachable", "The discovery document or the key set of the issuer could not be fetched; the detail names the failure class, never a response body."},
	{CodeIssuerMismatch, Invalid, "Issuer mismatch", "The issuer value of the discovery document is not exactly the configured issuer, or the ci_issuer of an exchange names another issuer than the token's iss."},
	{CodeNoUsableKeys, Invalid, "No usable keys", "The key set of the issuer holds no key that meets the key rules (use, key_ops, key type, RSA of 2048 to 8192 bits)."},
	{CodeAlgorithmsNotOffered, Invalid, "Algorithms not offered", "The issuer's id_token_signing_alg_values_supported does not intersect allowed_algorithms."},
	{CodeConditionInvalid, Invalid, "Condition invalid", "The condition exceeds depth 4, 64 leaves, 256 values in an in list, 512 characters of a regular expression, 1,024 characters of a literal or a glob, 256 characters of a claim name or path member, 16 path members or 64 KiB in all, or a leaf has no or several operators, an invalid glob or a regular expression that does not compile."},
	{CodeCatchAllCondition, Invalid, "Catch-all condition", "A condition needs at least one leaf; a mapping that matches every token is refused."},
	{CodeUnprotectedWrite, Invalid, "Unprotected write", "A mapping that grants deploy, overwrite or delete needs the issuer's protection claim (ref_protected for GitLab and GitHub) equals true in its top-level all, or options.allowUnprotectedRefs."},
	{CodeUnpinnedWrite, Invalid, "Unpinned write", "A write granted through a policy or a group needs a pin on an immutable ID claim; an inline grant with ownership bind_project is the exception on a private issuer."},
	{CodeEmptyGrant, Invalid, "Empty grant", "A mapping needs at least one policy, group, inline grant, service account or claim group."},
	{CodeTemplateInvalid, Invalid, "Template invalid", "The template has a syntax error, an unknown filter or source, or a bad argument."},
	{CodeTemplateUnanchored, Invalid, "Template unanchored", "A template in repositories needs literal text next to every substitution, within the same part of project/key, so a claim value alone cannot select a project or a repository."},
	{CodeUnknownPolicy, Invalid, "Unknown policy", "A mapping names a permission policy that does not exist."},
	{CodeUnknownGroup, Invalid, "Unknown group", "A mapping names a group that does not exist."},
	{CodeMappingLimitReached, Invalid, "Mapping limit reached", "The issuer holds ci.mappings.max_per_issuer mappings, or the project's tier holds ci.mappings.max_per_project mappings of the issuer."},
	{CodePriorityTaken, Conflict, "Priority taken", "Another mapping of the same tier has this priority; priorities are unique per tier."},
	{CodeUnconfirmedWriteUnpinned, Invalid, "Unconfirmed write unpinned", "The CI system confirms no branch protection: a write mapping pins the repository and the exact branch (and the environment where the system has one), or, where the token names no repository or branch, its identity, each with equals (R-CI-032)."},
	{CodeEveryJobOnPublicIssuer, Invalid, "Every job on a public issuer", "On a public issuer \"every job\" would be every job of every account at the CI service: an every-job mapping exists only on an issuer with public_issuer false. On a public issuer the broadest mapping pins one group, organisation or workspace by its ID."},
	{CodeEveryJobReadOnly, Invalid, "Every job reads only", "An every-job mapping grants read and nothing else, inline, through its policies or through its groups."},
	{CodeEveryJobTierOnly, Invalid, "Every job only in its own mapping", "The condition {\"everyJob\": true} is the whole condition of an issuer's every-job mapping and stands nowhere else; that mapping has no other condition."},
	{CodeGroupsNotAllowedInProject, Invalid, "Groups not allowed in a project mapping", "A project Owner's mapping grants through the project's own policies and inline grants over its repositories; groups are global grants."},
	{CodePolicyOutsideProject, Invalid, "Policy outside the project", "A project Owner's mapping may name only policies of its own project."},
	{CodeIssuerNotAvailable, Invalid, "Issuer not available to projects", "A project's mapping can be created or changed only on a CI issuer that an administrator made available to projects."},
	{CodeMappingsUnpinned, Conflict, "Mappings unpinned", "The issuer change would leave mappings that pin none of the issuer's pin_claims where the pin rules require one (pin_required on a public issuer, unpinned_write on a private one), or would make public an issuer that has an every-job mapping; the problem lists them in mappings. Pin them, or delete them, first."},
	{CodeMappingsWidened, Conflict, "Mappings widened", "The policy change would give CI mappings that the policy or one of its groups lists deploy, overwrite or delete that their save rules refuse (pin_required, unprotected_write, unpinned_write), or an every-job mapping anything but read (every_job_read_only); the problem names those the caller may read in mappings. Change the mappings first, or leave the policy as it is."},
	{CodeOutsideDelegation, Forbidden, "Outside the delegation", "A mapping of a delegation's tier pins one of the delegation's repository or tenant IDs at the top level of its condition, grants inline only, on repositories the delegation's selectors cover and with its actions, and within its lifetime bound; errors[] names every member outside it."},
	{CodeMappingsOutsideDelegation, Conflict, "Mappings outside the delegation", "The change of a delegation would leave mappings of its tier outside its new bounds; the problem lists them in mappings. Change or delete them first."},
	{CodeOutsideOwnRights, Forbidden, "Outside your own rights", "A Maintainer of a project writes the project's CI mappings within its own rights: every inline grant on repositories and with actions it holds itself (a pattern, a class or a template only with actions it holds on every repository of the project), policies only where it holds what they give on every repository of the project. It replaces and deletes only a mapping that is within them; errors[] names every member outside."},
	{CodeDerivedGrantNotAllowedInTier, Invalid, "Not allowed in this tier", "Service accounts and groups from a claim belong to the system tier's mappings; the triggering user to every tier's but the every-job mapping's."},
	{CodeUnknownServiceAccount, Invalid, "Unknown service account", "A mapping names a service account that does not exist."},
	{CodeUnknownLoginProvider, Invalid, "Unknown login provider", "The triggering user of a mapping names a login provider that auth.oidc.providers does not configure."},
	{CodeLoginProviderIssuerMismatch, Invalid, "Login provider of another issuer", "The login provider of the triggering user has another issuer than the CI issuer: the user IDs of two instances are unrelated numbers and would bind the job to a stranger's account."},
	{CodeClaimGroupsOnPublicIssuer, Unprocessable, "Groups from a claim on a public issuer", "On a public CI issuer anyone can create a group under any free path and join it, so a claim proves no membership: groups from a claim need an issuer with public_issuer false, and an issuer whose mappings take groups from a claim does not become public; the problem lists them in mappings."},
	{CodeClaimGroupsAllowedUnanchored, Invalid, "Unanchored allowed pattern", "Every allowed pattern of groups from a claim has a literal character beside * and ?, so a claim value cannot name any group."},
	// <<< M4 ci
	//
	// >>> M4b vulnerabilities
	{CodeVulnerabilityBlocked, Forbidden, "Download blocked by a finding", "Quader refuses the version: a malicious-package finding is open, or a triager blocked a finding of it in this repository. The problem names the advisory and the finding; a dismissal lifts it. Through a Bastion it names the advisory alone and links no page (R-BAS-114). The response is never cached."},
	{CodeVulnerabilityDataMissing, Forbidden, "Advisory data missing", "The repository sets onMissingData block and the advisory data of the version's ecosystem was never imported completely, so the version cannot be evaluated. The response is never cached."},
	{CodeVulnerabilityWeakeningRefused, Forbidden, "Vulnerability settings cannot be weakened", "The write would switch the scanning of the repository off, stop it matching public advisories, stop blocking malicious versions or stop blocking on missing data. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it."},
	{CodeVulnerabilityDataUnavailable, Unavailable, "Advisory data not imported", "Quader's advisory data for the ecosystem is not imported yet, so the audit has nothing to answer from; retry after the Retry-After period."},
	{CodeFindingNotConfirmed, Conflict, "Finding not confirmed", "blocked is set on a confirmed finding only; confirm the finding first."},
	{CodeFindingResolved, Conflict, "Finding resolved", "The finding is resolved by Quader: no stored version is affected any longer, or the damaged copy was written again, found again or deleted. A person cannot change it; a vulnerability finding returns to its earlier status when the match returns."},
	{CodeStatusNotSettable, Unprocessable, "Status not settable", "The status resolved is set by Quader only."},
	{CodeExportTooLarge, Unprocessable, "Export too large", "The export would exceed vulnerabilities.export.max_rows; narrow the filter."},
	{CodeArchiveTooLarge, UpstreamFailed, "Advisory archive too large", "The advisory archive is larger than its source's max_archive_size (vulnerabilities.sources.osv, or vulnerabilities.images.database for the image scanning's database, whose layer's declared size is checked before it is fetched); the previous data stays in force."},
	{CodeArchiveDigestMismatch, UpstreamFailed, "Advisory archive digest mismatch", "The MD5 of the downloaded archive differs from the digest the source announced; the previous data stays in force."},
	{CodeArchiveLimit, UpstreamFailed, "Advisory archive refused", "The archive is not a valid zip archive, or it crossed a bound of the archive as a whole (entries, declared or inflated size, names); the previous data stays in force."},
	{CodeTooManyInvalidRecords, UpstreamFailed, "Too many invalid advisory records", "More than 1 % of the records of a full sync failed validation (R-VULN-006); records that a bound of their own rejects do not count. This indicates a truncated or tampered source; the previous data stays in force."},
	{CodeShrinkRefused, UpstreamFailed, "Advisory data would shrink too much", "A full sync would delete more than max_shrink of the stored records; the previous data stays in force. A manual run with acceptShrink overrides it once."},
	{CodeMirrorRepositoryInvalid, Conflict, "Mirror repository invalid", "mode repository names a repository that is not a generic local repository; every run fails until the configuration names one."},
	{CodeDatabaseRepositoryInvalid, Conflict, "Database repository invalid", "vulnerabilities.images.database.repository names a repository that does not exist, is not of the format oci, or is virtual; every run of vuln-sync-trivy-db fails until it names a local or remote OCI repository, and the database in use stays in force."},
	{CodeDatabaseRepositoryOff, Conflict, "Database repository switched off", "The repository the image scanning's database comes from is disabled; every run of vuln-sync-trivy-db fails until it is enabled, and the database in use stays in force."},
	{CodeDatabaseMissing, UpstreamFailed, "Database not in its repository", "The repository the image scanning's database comes from does not hold the image at the tag of this release: a local repository before the push, a remote whose upstream answers 404 or whose patterns refuse the name, or a manifest without a layer of the database's media type. The database in use stays in force."},
	{CodeSyncLeaseLost, Unavailable, "Sync lease lost", "The worker that ran the sync lost the lease of its job (it could not renew it in time, or the job was ended without it) and stopped the run. The records written before the stop stay; the next run of the ecosystem finishes their alias groups."},
	{CodeSyncPanicked, Internal, "Sync run panicked", "The sync run stopped on an internal fault of the worker; the log of the worker holds it. The records written before the stop stay; the next run of the ecosystem finishes their alias groups."},
	{CodeSyncCancelled, Conflict, "Sync run cancelled", "An operator cancelled the job of the sync run. It is not counted as a failure of the source; the records written before the cancel stay, and the next run of the ecosystem finishes their alias groups."},
	{CodeSyncInterrupted, Unavailable, "Sync run interrupted", "The sync run stopped before it ended, for a reason other than a drain, a cancel or a lost lease, such as the timeout of its job. The records written before the stop stay; the next run of the ecosystem finishes their alias groups."},
	{CodeSyncWorkerLost, Unavailable, "Sync worker lost", "The worker that ran the sync died during the run (killed for its memory, lost with its node), and its job was ended once its lease ran out. The records written before that stay; the next run of the ecosystem finishes their alias groups. Look at the restarts of the worker pods and at their memory."},
	// <<< M4b vulnerabilities
	//
	// >>> malware
	{CodeMalwareFound, Forbidden, "Malware found", "Quader's malware scan found a signature of ClamAV in the stored bytes, and no instance auditor released them. The problem names the signature and the date of the signature database; the response is never cached."},
	{CodeMalwareNotChecked, Forbidden, "Not checked for malware", "Only checked artifacts can be downloaded here, and the malware scan could not check these bytes (too large, past a limit, encrypted, or the scans failed). An instance auditor can release them on the page Malware under Security audit. The response is never cached."},
	{CodeMalwareCheckPending, Unavailable, "Malware check pending", "Only checked artifacts can be downloaded here, and the bytes are being scanned; retry after the Retry-After period. The response is never cached."},
	{CodeMalwareWeakeningRefused, Forbidden, "Malware setting cannot be weakened", "The write would switch the repository's setting malware.onlyChecked off. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it."},
	{CodeNothingToRelease, Conflict, "Nothing to release", "The blob's verdict is pending or clean: a release is for infected, unscannable and failed content only."},
	{CodeAlreadyReleased, Conflict, "Already released", "A release already passes the blob; withdraw it first to grant another."},
	{CodeMalwareNotEnabled, Conflict, "Malware scanning off", "config.malware.enabled is false in the Helm configuration: no verdict is made, so there is nothing to scan again."},
	// <<< malware
	//
	// >>> download-links
	{CodeConnectionUnavailable, Conflict, "Connection unavailable", "The connection to the object store is failing on the replica that answered (its circuit is open, or the probe could not be written), so no test link was made. Try again when the connection works; the System page shows its state."},
	// <<< download-links
	//
	// >>> signatures
	{CodeAnchorManaged, Conflict, "Trust anchor managed", "The anchor is shipped with Quader or declared in the Helm configuration: its material cannot be changed or removed through the API. A shipped anchor can only be switched off and on; an anchor of the Helm configuration changes there."},
	{CodeAnchorLimitReached, Conflict, "Trust anchor limit reached", "The project holds 32 trust anchors, the most a project holds; remove one first."},
	{CodeAnchorExists, Conflict, "Trust anchor exists", "An anchor with this key exists in the scope. Choose another key, or change the existing anchor."},
	{CodeProjectAnchorsDisabled, Forbidden, "Project trust anchors switched off", "An administrator has not allowed project owners to add trust anchors for their project (the switch of the admin page Signatures). Stored project anchors stay listed and do not apply."},
	{CodeBlockExists, Conflict, "Signer already blocked", "A block of this signer exists. Lift it first to block it with another reason."},
	{CodeSignaturesNotEnabled, Conflict, "Signatures off", "config.signatures.enabled is false in the Helm configuration: no signature is detected or checked."},
	{CodeSigningIdentityManaged, Conflict, "Signing identity managed by the Helm configuration", "The Helm configuration names Quader's signing identity (signing.identity.existingSecret or signing.identity.certManager): it changes there, and uploads, key requests and removals are refused while it names one."},
	{CodeSigningIdentityPending, Conflict, "Signing key pending", "A signing key is pending: upload the certificate the CA issued for its request, or discard it first."},
	{CodeSigningKeyMismatch, Unprocessable, "Certificate for another key", "The certificate's public key is not the key of the pending certificate request."},
	{CodeSigningNoPendingKey, Conflict, "No signing key pending", "No signing key is pending: create a signing key first, then upload the certificate the CA issued for its request."},
	{CodeSigningIdentityAnnounced, Conflict, "Signing identity announced", "Another signing identity is announced and becomes current within the announce period; upload or import the next one after the switch."},
	{CodeSigningIdentityNotPrevious, Conflict, "Signing identity not previous", "Only a previous signing identity can be retired."},
	{CodeSigningKeyInUse, Conflict, "Signing key in use", "The current or the announced signing identity has the same key: retiring this certificate would withdraw nothing. Replace the current identity with one of a new key first."},
	{CodeSigningIdentityExists, Conflict, "Signing identity exists", "The certificate is the certificate of a stored signing identity."},
	{CodeSignatureNotVerified, Forbidden, "Signature not verified", "The repository serves only artifacts with a verified signature, and no signature of the artifact's publisher or build that a trust anchor of the repository accepts covers it. The member reason says why: missing, untrusted, not_chosen, invalid, blocked or not_checked. The response is never cached."},
	{CodeSignatureCheckPending, Unavailable, "Signature check pending", "The repository serves only artifacts with a verified signature, and the artifact's signatures are being checked or fetched; retry after the Retry-After period. The response is never cached."},
	{CodeSignatureWeakeningRefused, Forbidden, "Signature setting cannot be weakened", "The write would switch the repository's setting signatures.onlyVerified off or accept more trust anchors. That needs the capability repositories:write-config or vulnerabilities:triage; a project Owner's manageRepositories does not carry it."},
	// <<< signatures
	//
	// >>> remote curation
	{CodeNotAllowedInRepository, Forbidden, "Not allowed in this repository", "The delivery rules of the remote repository do not deliver this package or version: a rule blocks it, or the repository delivers only what is allowed. The answer's text says where to ask for it, except through a Bastion, where it says only what was refused and why (R-BAS-114); a person who may set the repository's rules can allow it."},
	{CodeTooManyRules, Unprocessable, "Too many rules", "The repository holds the most delivery rules it may (proxy.delivery.max_rules), or 100 section rules. Remove rules, or allow a section instead of many packages."},
	{CodeInvalidVersion, Unprocessable, "Invalid version", "The version is not one the repository's format can read. Write it as the format's clients name it; a range is not a version."},
	{CodeInvalidName, Unprocessable, "Invalid name", "The name is not a package name of the repository's format. Write it as the format's clients name it; a pattern belongs in a section rule."},
	{CodeCatalogueNotOffered, Invalid, "Not offered by the upstream", "The upstream of this remote repository does not answer this call of the catalogue, for example a search where it has none. Look the package up by its exact name."},
	{CodeCatalogueNotFound, NotFound, "Not found upstream", "The upstream of this remote repository does not have a package of this name. Check the name's spelling as the format writes it."},
	{CodeCatalogueNotIndexed, NotFound, "Not in the indexes read", "None of the package indexes Quader has read of this upstream lists a package of this name; the upstream may list it in an index Quader has not read yet."},
	{CodeCatalogueBudgetExhausted, RateLimited, "Catalogue budget used up", "The upstream catalogue's requests of this repository or of this person within the last minute reached their bound, or the upstream rate limits Quader. Try again after the Retry-After period; an answer from the catalogue's cache costs nothing."},
	{CodeOffline, Conflict, "Repository offline", "The remote repository is offline (its own mode or the global switch): the upstream catalogue sends no request to its upstream. A document the repository has stored is still shown."},
	{CodeCatalogueAnswerTooLarge, UpstreamFailed, "Upstream answer too large", "An answer of the upstream exceeds a bound of the catalogue or a smaller one of its format (the document's size, the time of a call, the entries of a page); the detail names the bound. Quader does not read it for browsing."},
	{CodeDownloadQueueFull, RateLimited, "Download queue full", "The repository's download queue holds as many waiting downloads as it may (proxy.downloads.max_waiting_per_repository). Wait until rows finish, or cancel some."},
	{CodeAlreadyQueued, Conflict, "Already queued", "A download of this version is waiting or running in the repository's queue; the answer names its row."},
	{CodeIndexReadFailed, Conflict, "Index read failed", "A read of this level's index failed within the last hour; the answer names that row and why it failed. Fix the cause, or try again explicitly with again set; otherwise a read of the level starts again after retryAt."},
	{CodeNotRetryable, Conflict, "Not retryable", "Only a failed or cancelled row of the download queue can be retried; this row is waiting, running or done."},
	{CodeAlreadySynced, Conflict, "Already kept in sync", "The repository keeps this package or sub-section in sync already; the answer names the sync. Change its bounds instead."},
	{CodeTooManySyncs, Unprocessable, "Too many syncs", "The repository keeps as many downloads in sync as it may (proxy.downloads.max_syncs_per_repository). Remove a sync first, or keep a sub-section in sync instead of many packages."},
	{CodeSyncRunning, Conflict, "Sync running", "The sync's previous run still has downloads that wait or run; the answer names it. Run it again once that run has ended."},
	{CodeAlreadyDelivered, Conflict, "Already delivered", "The repository's delivery rules deliver this package or version; there is nothing to ask for."},
	{CodeTooManyRequests, RateLimited, "Too many open requests", "You hold the most open requests you may in this repository (proxy.delivery.open_requests_per_person). Withdraw one, or wait for a decision."},
	{CodeDelivered, Conflict, "Delivered", "The repository's delivery rules deliver the version, so it is not held for examination and is not discarded. Remove it as any cached item, or block it first."},
	{CodeCleanupRunActive, Conflict, "Cleanup run active", "A run of this cleanup rule is queued or running; the answer names it. Wait for it to end, or stop it."},
	{CodeCleanupQueueFull, RateLimited, "Cleanup queue full", "As many cleanup runs of the project, or of the instance-wide rules, wait as cleanup.queue_size allows. Try again once runs have ended."},
	{CodeRuleDisabled, Conflict, "Rule disabled", "The cleanup rule is disabled: it can be previewed, edited and deleted, but a run that changes content needs it enabled."},
	// <<< remote curation
	//
	// >>> M6b mirror
	{CodeMirrorUnbounded, Unprocessable, "Mirror unbounded", "A mirror of the format's well-known upstream needs a bound: a scope (remote.mirror.include) whose patterns each have a literal prefix, or remote.mirror.maxBytes. Until it has one it is neither saved nor run."},
	{CodePredecessorRunning, Conflict, "Replaced installation still runs", "An installation that a restore replaced still writes its sign of life on this installation's object store, and once deletions resume the orphan sweep would delete what it uploads. Stop it, then resume deletions once its last sign is 10 minutes old."},
	{CodeCacheDeleteRunning, Conflict, "Cache deletion running", "A deletion of the repository's cache is queued or running; the extension job names it. Wait for it to end, or read its job."},
	{CodeRepositoryEnabled, Conflict, "Repository enabled", "The cache of a remote repository is deleted only while the repository is disabled, a well-known registry while it is switched off: a repository that serves fetches what a client asks for again. Disable it first."},
	{CodeMirrorPassRunning, Conflict, "Mirror pass running", "A pass of the repository's mirror is queued or running; the extension job names it. Wait for it to end, or read its job."},
	{CodeMirrorOff, Conflict, "Mirror off", "The remote repository runs in mode pullThrough, so it has no mirror to run. Set remote.mode to mirror first."},
	{CodeMirrorPaused, Conflict, "Mirror paused", "The mirror is paused (remote.mirror.paused); resume it with a PATCH of the repository before requesting a pass."},
	{CodeMirrorRateLimited, Conflict, "Mirror rate limited", "The upstream asked the mirror to wait and the wait is not over; the extension until names its end. Request the pass again after it."},
	{CodeMirrorPassTooSoon, Conflict, "Mirror pass too soon", "The last pass of the mirror ended a short while ago; the extension until names when a pass may be requested again."},
	// <<< M6b mirror
	//
	// >>> M13 bastion
	{CodeBastionTokenInvalid, Unauthenticated, "Bastion token invalid", "The Bastion token of the request is invalid, revoked or expired. It concerns the Bastion, not the caller; a disabled registration's token stays valid (R-BAS-133)."},
	{CodeBastionInterfaceMismatch, Invalid, "Bastion interface mismatch", "The request names another version of the Bastion interface than this installation speaks, or none; the member interfaceVersion is this installation's. Upgrade the Bastion or the installation so that they speak the same version."},
	{CodeReadOnly, Forbidden, "Read-only", "The address serves downloads and accepts no uploads: a Bastion refuses every write, and the detail names no other address (R-BAS-095, R-BAS-099)."},
	{CodeBastionBaseURLUnknown, Conflict, "Bastion base URL unknown", "No base URL the Bastion's deployments reported within the last 24 hours is an entry of server.additional_base_urls, or the address asked for is not one of them (R-BAS-135); add the Bastion's base URL there, and the snippets are rendered on it."},
	{CodeSignReopened, Conflict, "Sign opened again", "The open sign on the Bastion has another opening than firstAt names: it was closed and opened again since it was read, or firstAt was not sent as it was read. Nothing was closed; read the registration again and send its firstAt unchanged."},
	{CodeBastionNotImplemented, NotImplemented, "Bastion operation not implemented", "The operation is part of the Bastion work and is not built in this release yet."},
	{CodeBastionDisabled, Unavailable, "Bastion disabled", "An administrator has disabled the Bastion's registration: the main installation answers none of its forwards, checks and catalogue reads until it is enabled again. It concerns the Bastion, not the caller, and the Bastion never passes it on (R-BAS-133)."},
	{CodePrincipalNotAllowed, Unprocessable, "Principal not allowed", "A Bastion registration holds no grant, role, ownership or group membership: it owns Bastion tokens only. Nor can anonymous or authenticated be named in a policy, a role binding, a membership or an owner record: a visibility level opens content to everyone or to every internal user."},
	{CodeBadGateway, UpstreamFailed, "Bad gateway", "A Bastion could not get an answer for the request (a connect or TLS error, or an unmarked 5xx of a proxy before the installation it serves); its answer names no party (R-BAS-029, Q-BAS-321)."},
	{CodeBusy, Unavailable, "Busy", "A Bastion's budget of concurrent requests behind it is used up; retry after the Retry-After (R-BAS-025)."},
	{CodeGatewayTimeout, UpstreamTimeout, "Gateway timeout", "A Bastion got no answer for the request within its time limit (R-BAS-029)."},
	{CodeAuthTimeout, RateLimited, "Authentication timeout", "Too many failed authentications came from this address; unverified credentials are refused until the Retry-After has passed."},
	{CodeAddressBlocked, RateLimited, "Address blocked", "The address was blocked for sending too many refused requests; retry after the Retry-After."},
	{CodeNotReady, Unavailable, "Not ready", "A Bastion's web interface has nothing to show yet: the replica started without a kept state and has not read one. Retry after the Retry-After (R-BAS-117)."},
	{CodeRepositoryNotDistributed, Conflict, "Repository not distributed", "The Bastion named for the client setup does not distribute the repository, so it would refuse every read of it; the project's Owner chooses the Bastion in the repository's settings first (R-BAS-007, R-BAS-134)."},
	// <<< M13 bastion
	//
	{CodeDelegatePolicyFixed, Forbidden, "Fixed for a manager", "A manager of a project's policy changes who is in it and nothing else: its name, description and repositories are changed by the project's Owners."},
	{CodeDelegateOwnEntry, Forbidden, "Own entry", "A manager of a project's policy does not add, change or remove the entry of itself or of a group it is a member of: a manager never changes its own rights."},
	{CodeDelegateActionNotHeld, Forbidden, "Action not held", "A manager of a project's policy grants and takes away only the actions it holds in that policy itself, never manage: only the project's Owners name managers."},
	//
	// >>> M1 repository
	{CodeRepositoryDisabled, NotFound, "Repository disabled", "The repository is disabled and takes no part in resolution, download or deploy; the management API still works."},
	{CodeRepositoryBusy, Unavailable, "Repository busy", "The request had to wait for the repository, or for one served together with it, and its time ran out: a change waited for writes that were just being stored in it, or a write or a change waited for another change of it. Nothing was stored and nothing is wrong with the request; send it again after the Retry-After period."},
	{CodeChangeInProgress, Unavailable, "Change in progress", "The request had to wait for another change that was still being saved, and its time ran out; the detail says which, and the member waitedFor names it: a project, an account or group, a Bastion, an endpoint's rules, the virtual repositories, the namespace claims, or the kind of a setting, a rule, a key or a registration. Nothing was stored and nothing is wrong with the request; send it again after the Retry-After period."},
	{CodeRepositoryReferenced, Conflict, "Repository referenced", "Virtual repositories list this repository as a member or deployment target; delete with detach=true or remove the references first."},
	{CodeVirtualCycle, Unprocessable, "Virtual repository cycle", "The virtual repository at the pointer contains, directly or through its own virtual members, the virtual repository being saved; a virtual repository never contains itself."},
	{CodeVirtualTooDeep, Unprocessable, "Virtual repositories nested too deep", "Through the virtual member at the pointer, more virtual repositories would stand inside each other than repositories.max_virtual_depth allows."},
	{CodeNotApplicable, Unprocessable, "Not applicable", "The operation does not apply to a repository of this class or format, or to what the request names in it; the message says which take it."},
	{CodeSigningKeyUnsupported, Unprocessable, "Unsupported signing key", "The key kind's import rules refuse the key: for an OpenPGP key, it is not an unprotected or passphrase-protected EdDSALegacy (Ed25519) or RSA key of at least 3072 bits that can sign, has no expiry, was not created in the future and has no signing subkeys."},
	{CodeSigningKeyState, Conflict, "Signing key state", "The operation does not apply to the repository's keys in their state: a next key exists already, there is no next key to promote, or the key is not next or withheld."},
	{CodeSigningKeyKnown, Conflict, "Signing key known", "The fingerprint is known to a repository in some state; a key is never imported twice."},
	{CodeUnsupportedClass, Invalid, "Unsupported class", "The class is unknown, or the format does not support it."},
	{CodeBatchTooLarge, Invalid, "Batch too large", "A batch operation names more repositories than repositories.batch_limit."},
	{CodeNotAPackage, Unprocessable, "Not a package", "The format refuses content that is not one of its packages: a deploy of another file than a package, or a copy from a repository of another format than the generic one or the target's own."},
	{CodeCopyNotSupported, Unprocessable, "Copy not supported", "The target repository's format keeps rows of its own beside its files and has no copier yet, so nothing is copied or moved into it; the detail says what the copy would have to write. Publish the package there with the format's client, or copy it into a generic repository."},
	{CodeTargetPathFixed, Unprocessable, "Target path fixed", "A copy into a repository of the source's own format takes each version at its own path, which the format's layout names; leave target.path out or name the source's path. A version is renamed only where its format can rename it."},
	{CodeRenameNotSupported, Unprocessable, "Rename not supported", "The format cannot copy a version under another name or version: its files name them. Leave package and version out to copy the version as it is."},
	{CodeNotDescribedYet, Conflict, "Not described yet", "The version is copied out of a remote repository that has not yet read from the cached file what a copy stores of it (an npm package's manifest and README, a Debian package's control data); it reads it in the background. The refusal asked for that read, so the same copy passes in a moment: copy the version again."},
	{CodeUploadWouldBeRefused, Unprocessable, "Upload would be refused", "A file of the version is one an upload into the target would refuse, so the copy refuses the version as well and stores nothing of it. The detail names the file and the reason the upload gives. A remote repository keeps serving the file as its upstream sent it."},
	{CodeNoDeployTarget, MethodNotAllowed, "No deployment target", "The virtual repository has no deployment target, so it takes no deploys."},
	{CodeInvalidPath, Invalid, "Invalid path", "The path has an empty, \".\" or \"..\" segment, a NUL, a backslash, a control character or a bidirectional control, is not valid UTF-8, or exceeds the length limits; the member rule names which. A format's own rule of paths has no such member: the message says it."},
	{CodeNotAdmitted, Forbidden, "Path not admitted", "The path does not match the repository's include patterns, or matches an exclude pattern."},
	{CodeContentNotFound, NotFound, "Content not found", "No content the caller may read has the SHA-256 a deploy by checksum named; the client uploads the file with its body."},
	{CodeChecksumInvalid, Invalid, "Checksum file invalid", "An uploaded checksum file (.sha256, .sha512, .sha1, .md5) must start with the file's digest of that algorithm in hexadecimal; the detail says what was found. Nothing was recorded."},
	{CodeChecksumMismatch, Conflict, "Checksum mismatch", "A checksum declared for a file differs from the digest Quader computed of its content; the members path, algorithm, declared and computed name the file and both digests. A checksum file uploaded after its file is not stored; one uploaded before its file refuses that file's upload, and nothing is stored. Correct the checksum or the file and upload again."},
	{CodePendingChecksumsLimit, RateLimited, "Too many pending checksum files", "The caller has uploaded 10,000 checksum files in this repository whose files have not arrived. Upload the files, or retry after the Retry-After period, when the oldest of them have expired."},
	// <<< M1 repository
	//
	// >>> upstream
	{CodeManagedByProduct, Conflict, "Managed by the product", "The object, or the member, belongs to the product: the project upstream and its repositories are maintained by Quader. Nothing is created, moved or deleted there, and the project holds no members, policies, service accounts or CI mappings. An administrator switches a well-known repository on and off, sets its level, its address and its account through the operations of /api/v1/upstream-repositories, and the settings that narrow what it serves through its document. In a 422 the code stands at each member the request may not change."},
	{CodeUpstreamRetired, Conflict, "Upstream retired", "Quader no longer offers this well-known repository, so it is not switched on. A virtual repository that lists it keeps it as a member that takes no part; remove it from the members."},
	{CodeUpstreamTermsRequired, Unprocessable, "Upstream terms not confirmed", "The upstream's provider attaches terms to its use, and the write would let the remote use it: a switch-on, a create, or a change of the URL onto the provider's host. The member terms names their url, note and version, preset the preset they come from. Nothing was stored. Read the terms, and send the same write again with termsAccepted set to their version to confirm them; the confirmation is audited."},
	// <<< upstream
	//
	// >>> M1 files
	{CodePathConflict, Conflict, "Path conflict", "A path names a file or a folder, never both: the deploy would put a file below an existing file, or a file or folder where the other kind exists."},
	{CodeContentUnavailable, Unavailable, "Content unavailable", "No stored copy of the file can be read now: it is missing (retry: it can come back through a restore or a repair), or a remote repository could not fetch its damaged or missing copy again from its upstream. A copy or a move of such a file is refused with the same code."},
	{CodeBlobUnreadable, Internal, "Stored copies damaged", "Every stored copy of the file is damaged in Quader's storage, through no fault of the client or of an upstream: an administrator restores it, or it is uploaded again. A remote repository fetches it again from its upstream instead. A copy or a move of such a file is refused with the same code."},
	{CodeRangeNotSatisfiable, RangeNotSatisfiable, "Range not satisfiable", "The Range header asks for bytes beyond the end of the file; Content-Range: bytes */<size> says how long it is."},
	// <<< M1 files
	//
	// >>> M1 endpoints
	{CodeEndpointReadOnly, Forbidden, "Endpoint is read-only", "This endpoint serves content under exposure rules and takes no writes; deploy through the default endpoint."},
	{CodeEndpointNotConfigured, Conflict, "Endpoint not configured", "The endpoint is not in endpoints of the Helm configuration; its exposure rules can be read and deleted, not created or replaced."},
	{CodeExposureRuleLimit, Conflict, "Exposure rule limit reached", "The endpoint holds 1,000 exposure rules, the most it may hold; delete a rule first."},
	// <<< M1 endpoints
	//
	// >>> M2 upstream
	{CodeUpstreamSecretUnavailable, UpstreamFailed, "Upstream secret unavailable", "A secret of the remote repository's upstream configuration cannot be unsealed or resolved on this replica, for example a reference to a file that is missing or a sealed value that was copied from another row. Other repositories are unaffected; the repository's administrator re-enters the secret or fixes the reference. A file that cannot be used is also found after start without a request: the repository's settings name the replica, and quader_remote_secret_unresolved{repo} is 1."},
	{CodeSourceNetworkUnavailable, UpstreamFailed, "Source network unavailable", "This replica has no interface address inside the remote repository's sourceNetwork, so it does not connect to the upstream. The failure does not count toward the circuit; another replica may have such an address."},
	{CodeForeignHostDenied, UpstreamFailed, "Foreign host denied", "The upstream document points, or the upstream redirects, to a host that is neither the upstream origin nor an entry of the remote repository's extraHosts; Quader did not send a request."},
	// <<< M2 upstream
	//
	// >>> M2 proxy
	{CodeNotCachedOffline, NotFound, "Not cached while offline", "The remote repository is offline (its own mode or the global switch) and the path is not in its cache; Quader sends no request. A 404, not a 5xx, because the operator decided the item is not available here."},
	{CodeUpstreamAssumedOffline, Unavailable, "Upstream assumed offline", "Failures of distinct paths in a row opened the circuit of the remote repository's upstream (for a search: the circuit of its searches), and the answer is not cached. A request that Quader itself ended is no such failure. Retry-After says when the next probe may close it."},
	{CodeUpstreamPause, Unavailable, "Upstream asked for a pause", "The upstream answered 429 before, so Quader sends it nothing until Retry-After has passed; a stored copy is still served."},
	{CodeUpstreamRateLimited, Unavailable, "Upstream rate limiting Quader", "The upstream answered 429. Retry-After says how long it asked Quader to wait; a stored copy, if any, is served instead of this error."},
	{CodeUpstreamAuthFailed, UpstreamFailed, "Upstream authentication failed", "The upstream answered 401 or 403 to the remote repository's credentials. The status is never forwarded; the repository's administrator checks the credential."},
	{CodeUpstreamError, UpstreamFailed, "Upstream error", "The upstream answered 500, 502, 503 or 504. A stored copy, if any, is served instead of this error."},
	{CodeUpstreamUnreachable, UpstreamFailed, "Upstream unreachable", "The connection to the upstream failed (connection, DNS or TLS handshake failure). A stored copy, if any, is served instead of this error."},
	{CodeUpstreamUnexpectedStatus, UpstreamFailed, "Unexpected upstream status", "The upstream answered with a status Quader does not act on (another 4xx, or a 3xx without a followable target). Nothing is cached and the circuit is not counted."},
	{CodeUpstreamItemTooLarge, UpstreamFailed, "Upstream item too large", "The upstream's file or document is larger than a limit; a download's failure names the limit and who raises it. Nothing is stored."},
	{CodeUpstreamIntegrityMismatch, UpstreamFailed, "Upstream integrity mismatch", "The fetched artifact does not match the digest the upstream announced. Nothing is stored; a security event is written."},
	{CodeUpstreamDigestMissing, UpstreamFailed, "Upstream digest missing", "The repository requires an announced SHA-256 or stronger digest (integrity.checksumPolicy: require) and the upstream's metadata announces none."},
	{CodeUpstreamContentTypeBlocked, UpstreamFailed, "Upstream content type blocked", "The upstream answered with a media type that integrity.blockUnexpectedContentTypes refuses, usually an HTML error page or a captive portal in place of a package."},
	{CodeTLSUntrusted, UpstreamFailed, "Upstream certificate not trusted", "The upstream's certificate is not signed by a CA in proxy.outbound.tls or does not match the host name. A security event is written; the circuit is not counted."},
	{CodeUpstreamLoop, UpstreamFailed, "Upstream loop", "The request came back to a remote repository of the installation that sent it: the url of a remote repository leads back to a remote of this installation, directly or through other installations, or the request passed more than 8 installations. Nothing is fetched; the repository's administrator corrects the url. A remote whose url is a local repository of the same installation is served."},
	{CodeTooManyRedirects, UpstreamFailed, "Too many redirects", "The upstream redirected more often than proxy.max_redirects allows."},
	{CodeInsecureRedirect, UpstreamFailed, "Insecure redirect", "The upstream sent a request from https to http, by a redirect or by a URL in its metadata, which Quader refuses."},
	{CodeFetchQueueTimeout, Unavailable, "Fetch queue timeout", "All upstream fetch slots (proxy.max_concurrent_fetches, limits.maxConcurrentFetches) stayed busy for proxy.queue_timeout_seconds; or the caller's own requests hold the part of them one caller may hold (proxy.max_caller_fetch_percent), which the message says: the caller retries when one of its downloads has ended, and an administrator can raise the setting. Retry-After is 5 s, or 1 s when another caller was waiting for the same file, which is then fetched for them."},
	{CodeUpstreamPaced, Unavailable, "Upstream pace", "The remote repository sends its upstream at most limits.maxUpstreamRequestsPerMinute requests a minute, together with the remotes of the same upstream host, and the request would have waited longer than proxy.queue_timeout_seconds for its turn. Nothing was fetched and the upstream was not asked; what is stored is served. Retry-After says when its turn comes. The repository's administrator sets the number."},
	{CodeNotCachedOnlyIfCached, UpstreamTimeout, "Not cached", "The request carried Cache-Control: only-if-cached and the path is not in the cache (RFC 9111 section 5.2.1.7)."},
	// <<< M2 proxy
	// >>> M2 untrusted
	{CodeContentRefused, Unprocessable, "Content refused", "The package content has a structure Quader does not read: duplicate names, link entries, a document type declaration, names two readers would resolve differently, an archive entry that is encrypted or that the archive describes in two ways, or a document that is not well-formed. A pub remote answers it with 502 for an upstream's archive Quader refuses by a rule: the detail names the entry and the rule, and nothing is stored. A failed download has this code whenever a reader or a rule of Quader's refuses what the upstream sent, also where the client was answered with a code of the format."},
	{CodeReadTimedOut, Unprocessable, "Not read in time", "Quader's reader did not get through the file within its time. A file a remote repository stores carries this code as its mark: it is served as the upstream sent it, its details are missing, and Quader reads it once more within a day and then with each release. A copy of its version into a local repository is refused with upload_would_be_refused. No answer has the code of its own: an upload that is not read in time is refused with the code of its format, and so is a remote's file that is not stored; another attempt reads it again."},
	// <<< M2 untrusted
	// >>> M2 ownership
	{CodePackageOwnedByOtherOwner, Forbidden, "Package owned by another owner", "The action is granted, but the package name, or another spelling the format takes for the same name, is owned and the caller is none of its owners and holds no manage on it; an owner or a holder of manage adds the caller as an owner."},
	{CodeNameReserved, Forbidden, "Name reserved", "The action is granted, but the name is new and lies under a reservation of the repository, and the caller is none of its owners and holds no manage on it; an owner of the reservation or a holder of manage publishes it, or adds the caller to the reservation."},
	{CodeLastOwner, Conflict, "Last owner", "Removing the only owner of a package would leave it without one; add the new owner first, or release the name with release=true (needs manage)."},
	{CodePopulateNotPermitted, Forbidden, "Populate not permitted", "The caller may read the remote repository but not bring new content into its cache: the repository's cacheFillAction is not granted, the request came with the session cookie, or the endpoint does not fill caches. What the cache holds is still served, but for a Go version that the policy require holds back until the checksum database has verified it: a request that may fill the cache has it checked."},
	// <<< M2 ownership
	// >>> M2 virtual
	{CodeShadowsRemotePackage, Forbidden, "Shadows a remote package", "The first publish or copy of this package name into a local repository would replace, for the clients of the virtual repositories that contain it, a package that a remote repository serves. A holder of manage on the package decides that; otherwise a holder of manage claims the name on the repository first (R-REPO-048). A name the repository holds only as copies of versions a remote repository fetched has no first publish yet. Nothing was stored."},
	{CodeShadowCheckUnavailable, Unavailable, "Shadowing check unavailable", "Whether a remote repository serves this package name could not be determined, for example because its upstream is unreachable or its circuit is open, and the caller does not hold manage. The detail says whether a remote repository was late, so that a retry after the Retry-After period may be answered, or refused the request or gave an answer that could not be used: then test the connection of the remote repositories first. Nothing was stored. Where the upstream keeps refusing the question, a holder of manage publishes the name first or claims it."},
	{CodeShadowingUnconfirmed, Conflict, "Shadowing not confirmed", "The change would let a virtual repository answer for names from other members than today: a configuration change lets local packages answer before what a remote member serves or another repository claims; switching on a registry lets it answer beside the local packages; removing or narrowing a claim, or deleting the repository that holds it, lets the other members answer for the names it kept. shadowed lists them and unchecked the names Quader could not check against the remote members; uncheckedLate counts those of them a remote member did not answer in time, which the same change sent again in a moment may check, uncheckedFailed those of a remote member that refused the request or whose answer could not be used, which stay unchecked until its connection is mended, and uncheckedUnsettled those of a remote member whose index was not read in time. A remote member that the same change creates, whose upstream settings it changes, or for which it writes a credential value, is not asked: store the settings first, a new remote repository by creating it alone, then send the rest of the change again without them. uncheckedUnsaved counts the unchecked names of such a member; another upstream address of a remote member that takes part asks this way for every name in front of it. Nothing was stored. Send the same change again with confirmShadowing set to the answer's confirmation to make it; it covers these names in front of the same members and those confirmed before, a name not listed before is asked for again, and each name is then audited."},
	{CodeShadowingWithheld, Forbidden, "Shadowing names withheld", "The change would let a virtual repository answer for names from other members than today, and a repository that you are not shown holds at least one of them. Quader names a package only to a caller who reads it in the repository that holds it or who administers that repository, and nobody confirms a name they were not shown, so confirmShadowing does not help. shadowed and unchecked list the names you are told, which may be none. Nothing was stored. An Owner of the project of those repositories or an administrator can make the change."},
	// <<< M2 virtual
	// >>> M2 npm
	{CodeNPMInvalidName, Invalid, "Invalid npm package name", "The package name breaks the rules of R-NPM-002: an empty, \".\" or \"..\" segment, a control character, a percent sign left after decoding, more than one \"/\", or, for a name being published, npm's rules for new names or a look-alike of an existing name."},
	{CodeNPMInvalidVersion, Invalid, "Invalid npm version", "The version is not a canonical SemVer 2.0.0 version without build metadata."},
	{CodeNPMInvalidRange, Invalid, "Invalid npm version range", "The version range is not accepted by node-semver."},
	{CodeNPMInvalidTag, Invalid, "Invalid npm dist-tag", "A dist-tag is 1 to 128 characters, starts with a letter or digit and is not a valid SemVer range; the version of a tag must be a live version."},
	{CodeNPMBadPublish, Invalid, "Malformed npm publish", "The publish request or its tarball is malformed or ambiguous: the envelope, the attachments, the archive rules of R-NPM-007, among them only zero padding after the archive."},
	{CodeNPMManifestMismatch, Invalid, "npm manifest mismatch", "The manifest of the request and the package.json in the tarball disagree on name, version or an install-relevant field."},
	{CodeNPMTooLarge, TooLarge, "npm request too large", "A limit of the publish is exceeded (the body, the tarball, the unpacked size, the entry count, the package.json, or 100 times the packed bytes and 64 MiB unpacked), one of an unpublish (the document, the number of its versions), or one of an audit body (npm.audit.maxBodySize as sent, ten times that decompressed, the number of names and versions)."},
	{CodeNPMClassNotWritable, MethodNotAllowed, "npm repository is not writable", "The repository class takes no writes; publish to a local repository or to the deployment target of a virtual repository."},
	{CodeNPMVersionExists, Conflict, "npm version exists", "The version was published before. A name and version are never accepted again with other bytes."},
	{CodeNPMVersionUnpublished, Conflict, "npm version unpublished", "The version was unpublished and is never accepted again; publish a new version."},
	{CodeNPMStaleRev, Conflict, "npm revision is stale", "Another write changed the package after the document was read; read it again with ?write=true."},
	{CodeNPMNotImplemented, NotImplemented, "npm operation not implemented", "The operation is part of the npm protocol and is not implemented by Quader."},
	{CodeNPMAuditUnavailable, NotImplemented, "npm audit not available", "The audit endpoint is not available for this repository: no remote of it forwards, it may not contact its upstream, or the endpoint does not allow it; npm 6's audit endpoints always answer it."},
	{CodeNPMInvalidUpstreamDocument, UpstreamFailed, "Invalid npm upstream document", "The upstream package document failed validation and was not stored."},
	{CodeNPMDeployPath, Invalid, "npm deploy at the wrong path", "A file deployed through /files/ into an npm repository is a package tarball at its canonical path, <name>/-/<basename>-<version>.tgz; the problem's canonicalPath names the path of the tarball that was sent, when it was read."},
	{CodeNPMVirtualRev, Invalid, "npm revision of a virtual repository", "The write sent back the revision of a virtual repository's merged document, which takes no write; the message names the deployment target to run the command against."},
	// <<< M2 npm
	{CodeOCINameInvalid, Invalid, "Invalid OCI image name", "The image name is not in the component grammar of the OCI distribution specification, or the whole name (project key, repository key and image name) is longer than 255 bytes. Upper-case letters are refused, never folded."},
	{CodeOCITagInvalid, Invalid, "Invalid OCI tag", "A tag matches [a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}."},
	{CodeOCIDigestInvalid, Invalid, "Invalid OCI digest", "A digest is sha256: followed by 64 lower-case hexadecimal digits; no other algorithm is accepted. The digest of the content does not equal the digest the request names."},
	{CodeOCINameUnknown, NotFound, "OCI repository or image name unknown", "The repository does not exist, is not an OCI repository, or the caller may not see it; the answer is the same for all three."},
	{CodeOCIManifestUnknown, NotFound, "OCI manifest unknown", "No manifest or tag of this name and reference is stored in the repository."},
	{CodeOCIBlobUnknown, NotFound, "OCI blob unknown", "No blob with this digest is stored under this image name of the repository."},
	{CodeOCINotCached, Conflict, "OCI image not cached", "The remote repository the image is copied from has not cached every item the image needs: a platform's manifest, a layer or a signature no client pulled through it. Pull the image through the remote first, or copy it from a repository that holds it whole."},
	{CodeOCIReferenced, Conflict, "OCI blob referenced", "A manifest that stays still names the blob or the manifest; delete the tag or the manifest that names it first."},
	{CodeSessionExhausted, Conflict, "Upload session exhausted", "The upload session sealed as many segments under its data key as one key may; it is aborted. Start the upload again."},
	{CodeOCIManifestInvalid, Invalid, "OCI manifest invalid", "The manifest is not one Quader accepts: it is not valid JSON of a supported media type, it is larger than 4 MiB, it uses a digest algorithm other than sha256, it names a foreign layer (one whose bytes are outside the registry, which a client would fetch from elsewhere), or its references break the rules of the repository."},
	{CodeOCIManifestBlobUnknown, Invalid, "OCI manifest references an unknown blob", "The manifest names a config, a layer or a manifest that the repository does not hold under this image name."},
	{CodeOCISizeInvalid, TooLarge, "OCI content too large", "The manifest exceeds a size limit of the registry."},
	{CodeOCIUnsupported, Invalid, "OCI operation not offered", "The repository does not offer the operation: a write to a remote repository or to a virtual repository without a deployment target, or a parameter Quader does not support."},
	{CodeOCIInsufficientScope, Unauthenticated, "OCI registry token lacks the scope", "The registry token does not grant what the request needs on this image name; the challenge names the scope to ask the token service for."},
	{CodeDebDistributionRequired, Invalid, "Debian distribution required", "An upload to a Debian repository names at least one distribution (suite) with the distribution parameter."},
	{CodeDebInvalidCoordinate, Invalid, "Invalid Debian coordinate", "A distribution or component is outside the grammar ^[a-z0-9][a-z0-9._+-]{0,63}$, or a request names more than 16 of them."},
	{CodeDebInvalidFileName, Invalid, "Invalid Debian file name", "The file name of an upload must end in .deb; Quader names the stored file itself."},
	{CodeDebMembersUnreadable, Forbidden, "Debian members unreadable", "The index of a virtual Debian repository is one for every caller, so reading it needs read without package restriction on every member."},
	{CodeDebNotInRelease, NotFound, "Not in the stored Release", "The path is not listed by the stored release document of the remote repository's suite."},
	{CodeDebNoUpstreamKeys, NotFound, "No upstream keys", "The remote Debian repository has no deb.upstreamKeys, so it has no public keys to serve."},
	{CodeDebVersionExists, Conflict, "Debian package version exists", "The package, version and architecture are stored with other bytes. A package file is immutable: delete the file first, or upload the changed package under a new version."},
	{CodeDebFilenameConflict, Conflict, "Debian file name conflict", "Another version of the package has the same file name (versions that differ only by their epoch)."},
	{CodeDebIndexFull, Conflict, "Debian index is full", "With this package an index of the suite would list more than Quader itself reads of one index: 500,000 packages or 1 GiB of control data, those of the architecture and of all together. The limit is Quader's own and no setting raises it. The detail names the suite, the component, the architecture and the limit: remove packages the suite no longer needs for good (a file in the trash still counts), or publish into another suite or component. Nothing was stored."},
	{CodeDebInvalidArchive, Unprocessable, "Invalid Debian package archive", "The upload is not an ar archive in the layout of deb(5), its control archive does not read, or a bound of the archive is crossed. The detail names what failed."},
	{CodeDebInvalidControl, Unprocessable, "Invalid Debian control file", "The control file breaks the strict syntax Quader copies into its indexes, or a required field is missing or outside its grammar. The detail names the field."},
	{CodeDebControlTooLarge, TooLarge, "Debian control data too large", "The package's control data has more fields, or is larger, than a repository's index can list. The detail names the bound."},
	{CodeDebUnsupportedCompression, Unprocessable, "Unsupported control archive compression", "The control archive is compressed with a method other than none, gzip, xz or zstd."},
	{CodeDebUpstreamKeysRequired, Unprocessable, "Upstream keys required", "A mirror needs deb.upstreamKeys to verify the releases it keeps."},
	{CodeDebNotImplemented, NotImplemented, "Debian operation not implemented", "The operation is part of the Debian repository protocol and is not served by this build of Quader yet."},
	{CodeAPKPackageInvalid, Unprocessable, "Invalid apk package", "The file is not an apk package Quader reads: a v2 package of gzip members (at most eight signatures, then the control part with a .PKGINFO naming pkgname, pkgver, arch and datahash, then the data part whose SHA-256 is datahash) or a v3 package (an ADB file of the schema pckg, whose data are the files it lists, each with the size and the hash the list names). The detail names what failed."},
	{CodeAPKNotFound, NotFound, "Not an apk path", "The path is not one of an apk repository: <path>/<arch>/<name>-<version>.apk with zero to six directories above the architecture directory, an index of an architecture directory (APKINDEX.tar.gz, Packages.adb), or -/keys/."},
	{CodeAPKNoKeys, NotFound, "No apk keys", "A remote apk repository serves no keys: its clients trust the upstream's keys, which Alpine's and OpenWrt's images already hold. The keys of a local or a virtual repository are below its own -/keys/."},
	{CodeAPKNameMismatch, Unprocessable, "apk file name mismatch", "An apk package is uploaded to <path>/<arch>/<name>-<version>.apk, its file name the name and version its .PKGINFO or package info names. Nothing was stored."},
	{CodeAPKArchMismatch, Unprocessable, "apk architecture mismatch", "An apk package goes into the architecture directory it names, or into any directory when it is noarch. Nothing was stored."},
	{CodeAPKPackageExists, Conflict, "apk package exists", "The directory holds this name and version with other bytes, or has it in the trash. A package's bytes never change, since a client's index names them: publish it under a new -r<n>, or delete or restore the stored one."},
	{CodeAPKDirectoryFull, Conflict, "apk directory is full", "With this package the indexes of its directory would hold more than Quader itself reads of one directory. The limit is Quader's own and no setting raises it. The detail names the directory, the index and the limit: delete packages the directory no longer needs, or publish into another directory. Nothing was changed. Of a virtual repository it is the answer for a Packages.adb that all its members together would make larger than that file's format holds; its packages stay served."},
	{CodeAPKUpstreamSignatureInvalid, UpstreamFailed, "Upstream index not signed", "The upstream's apk index is not signed by a key of apk.upstreamKeys of the remote repository. Nothing was stored; a copy stored before is served until it expires while the keys verify it. Add the upstream's key to apk.upstreamKeys if it changed its key: the next request then fetches the index again."},
	{CodeAPKIdentityMismatch, UpstreamFailed, "Upstream package mismatch", "The upstream answered a package file that is not the one its signed index names for that file name, or one that is no whole apk package: one Quader cannot read, or a v3 package whose files are not those its own list names. The detail says which. Nothing was stored."},
	{CodeRPMNotFound, NotFound, "Not an RPM path", "The path is not one of an RPM repository: a package <path>/<file>.rpm, a root's repodata/<file>, or signing-key.asc at the top. A directory or file name is 1 to 255 letters, digits and ._+~^- that start with a letter, a digit or _. A remote also answers it for a file of its upstream it does not serve: one below repodata/ that the folder's repomd.xml does not name, or one that is neither a key file nor .treeinfo or .discinfo."},
	{CodeRPMMalformed, Unprocessable, "Malformed RPM package", "The file is not an RPM package Quader reads: a lead with the magic of an RPM package, a signature header and a header within their bounds, as rpm writes them, and metadata entries of a size every reader of the repository takes. The detail names what failed. Nothing was stored."},
	{CodeRPMNameInvalid, Unprocessable, "Invalid RPM package name", "The package's header names no valid package name: letters, digits and ._+- that start with a letter or a digit, at most 255 bytes. Nothing was stored."},
	{CodeRPMFileName, Unprocessable, "RPM file name mismatch", "An RPM package is uploaded under the file name rpm gives it, <name>-<version>-<release>.<arch>.rpm of its header, so that the path names the package. The detail names the file name to use. Nothing was stored."},
	{CodeRPMPathDepth, Unprocessable, "Package above the folder depth", "The repository indexes a package in the root at its folder depth (rpm.depth): a package goes into a directory at that depth or below it. The detail names the depth. Nothing was stored."},
	{CodeRPMPackageExists, Conflict, "RPM package exists", "The path holds a package with other bytes, or has one in the trash. A package's bytes never change, since the metadata name its digest: publish it under a new release, or delete or restore the stored one."},
	{CodeRPMNEVRAExists, Conflict, "RPM package exists in the root", "Another path of the same metadata root holds a package of this name, epoch, version, release and architecture; one root lists each once. The detail names the path: delete that package, or publish a new release."},
	{CodeRPMRootFull, Conflict, "RPM folder is full", "With this package the metadata of its root would hold more than Quader itself reads of one root. The limit is Quader's own and no setting raises it. The detail names the folder, the list and the limit: delete packages the folder no longer needs, or publish into another folder. Nothing was stored."},
	{CodeRPMDepthConflict, Conflict, "Folder depth conflict", "The folder depth cannot change to this value: packages lie above it, two packages of one name, epoch, version, release and architecture would share a root, the folders joined to one root would list more than Quader reads of one root, or the roots hold attached documents (comps.xml, modules.yaml, updateinfo.xml), which belong to the roots of the depth they were uploaded at. The detail says which. An upload that a change of the depth overtook is refused too: upload it again."},
	{CodeRPMDocumentInvalid, Unprocessable, "Invalid attached document", "The file is not of the kind its name says: comps.xml is XML whose root element is comps, updateinfo.xml XML whose root element is updates, modules.yaml YAML documents of the kinds modulemd, modulemd-defaults, modulemd-obsoletes and modulemd-translations; each at most 16 MiB and placed directly in a root. The detail names what failed. Nothing was stored."},
	{CodeRPMUpstreamSignatureInvalid, UpstreamFailed, "Upstream metadata not signed", "No key of rpm.upstreamKeys of the remote repository verifies the root's repomd.xml with its repomd.xml.asc, and no pair a key verified is stored for the root. Nothing was stored. Add the upstream's key to rpm.upstreamKeys if it signs with a new one; the detail names the key its signature names."},
	{CodeRPMMembersUnreadable, Forbidden, "RPM members unreadable", "The metadata of a virtual RPM repository are one merge for every caller, so reading them needs read without package restriction on every member."},
	{CodeDebUpstreamSignatureInvalid, UpstreamFailed, "Upstream signature invalid", "The upstream's release document is not signed by a key of deb.upstreamKeys that was valid then and now. With deb.acceptExpiredKeys, for an archive that no longer changes, a key that has expired since counts for what it signed while it was valid. A stored release that no current key verifies, or that was past its Valid-Until when deb.acceptExpiredReleases was switched off, is not served either, nor is a file of its directory, until the upstream has one that verifies."},
	{CodeDebReleaseInvalid, UpstreamFailed, "Invalid upstream release", "The upstream's release document is malformed, too old, dated too far ahead or beyond a bound. One past its Valid-Until carries the reason valid_until_passed and the date in validUntil; if the upstream is an archive that no longer changes, deb.acceptExpiredReleases takes it, and its signature is still checked."},
	{CodeDebIndexMismatch, UpstreamFailed, "Index does not match the release", "The index file the upstream served does not have the hash and size the stored release names."},
	{CodeGeneratedItem, Conflict, "Generated item", "The item is generated by Quader from the repository's rows; it is never written, deleted, copied or moved by a client."},
	{CodeReservedProperty, Unprocessable, "Reserved property", "The key is below a namespace Quader or a format writes (quader., npm., and the like): such a property is shown and never written by a client. The members key and namespace name it; choose a key outside the reserved namespaces."},
	{CodePropertyValuesExceeded, Unprocessable, "Too many property values", "After the change an item would hold more property values than storage.properties.max_values_per_item allows; nothing changed. The members path and limit name the item and the bound."},
	{CodePropertySubtreeTooLarge, Unprocessable, "Too many items below the path", "A recursive change of properties covers more items than storage.properties.max_recursive_items allows; nothing changed. The members items and limit give the count and the bound: change a smaller folder, or ask the administrator to raise the bound."},
	{CodePropertySetInUse, Conflict, "Property set in use", "The property set is assigned to repositories; the member repositories names them. Remove it from them first."},
	{CodeProxyInUse, Conflict, "Outbound proxy in use", "Remote repositories name the outbound proxy; the member repositories names them. Choose another proxy in their settings first."},
	{CodeOfflineByConfiguration, Conflict, "Offline by the configuration", "proxy.global_offline is on in the configuration, so no remote repository contacts its upstream whatever the runtime switch says; the API cannot switch it off. Remove the key from the configuration first."},
	{CodeProxyDefaultTaken, Conflict, "Default already taken", "Another outbound proxy is the default for a scope the request names; the member defaults names it per scope. Take the default from it first."},
	{CodeCertificateInUse, Conflict, "Client certificate in use", "Remote repositories name the client certificate; the member repositories names them. Choose another certificate in their settings first."},
	{CodeEncryptedKeyUnsupported, Unprocessable, "Encrypted key not supported", "The private key of the client certificate is protected by a password; upload it unencrypted (PKCS #8, PKCS #1 or SEC 1). Quader seals it at once."},
	{CodeKeyMismatch, Unprocessable, "Key does not match", "The private key of the upload is not the key of its leaf certificate, the first certificate of the bundle."},
	{CodeCertificateHostRefused, Invalid, "Host outside the client certificate", "The upstream host of the remote repository is outside the hosts its client certificate may be presented to; the field error names them. Choose a certificate stored for the host, or store the certificate again with it."},
	{CodeUpstreamTLSFailed, UpstreamFailed, "Upstream TLS handshake failed", "The upstream ended the TLS handshake with an alert, for example because it requires a client certificate the repository does not present or does not accept the one it presents."},
	{CodeOutboundProxyTLSFailed, UpstreamFailed, "Outbound proxy TLS failed", "The outbound proxy the remote repository's connections take ended its own TLS connection with an alert, or its certificate is not trusted. The failure does not count toward the upstream's circuit. An administrator checks the outbound proxy's settings."},
	{CodeUpstreamSSHHostKeyRefused, UpstreamFailed, "SSH host key refused", "An SSH host the remote repository fetches from showed a host key that is none of the keys the repository pins for that host in its known hosts. Nothing was sent. The repository's administrator checks the host's key and pins the right one."},
	{CodeSignatureInvalid, Unprocessable, "Signature invalid", "The posted signature is no OpenPGP signature within the bounds, names no issuer fingerprint, or does not match the content it signs."},
	{CodeSignatureLimitReached, Conflict, "Signature limit reached", "The version holds 16 signatures, the most it takes; remove one first."},
	{CodeReindexRunning, Conflict, "Reindex running", "A rebuild of the repository's derived metadata is queued or running; the detail names the job."},
	{CodeSupportBundleCollecting, Conflict, "Support bundle still collecting", "The support bundle still waits for parts of its replicas; read it again and download it once its state is ready, partial or failed."},
	{CodeAnsibleInvalidRequest, Invalid, "Invalid Ansible Galaxy request", "The publish request is malformed: a part is missing or repeated, or the body is not multipart/form-data."},
	{CodeAnsibleSHA256Mismatch, Invalid, "Collection digest mismatch", "The sha256 part of the publish is not the SHA-256 of the archive that was sent. Nothing was stored."},
	{CodeAnsibleInvalidName, Unprocessable, "Invalid collection name", "A namespace or a collection name is 1 to 64 characters of a-z, 0-9 and _, does not start with _ and contains a letter. Upper case is refused, never folded."},
	{CodeAnsibleInvalidVersion, Unprocessable, "Invalid collection version", "A collection version is a semantic version 2.0.0 of at most 128 characters."},
	{CodeAnsibleInvalidArchive, Unprocessable, "Invalid collection archive", "The upload is not a collection archive Quader accepts: not a gzip-compressed tar archive, a link, a path that leaves the archive, a MANIFEST.json or FILES.json that is missing or inconsistent with the archive, or a bound crossed. The detail names the rule."},
	{CodeAnsiblePathMismatch, Unprocessable, "Path does not match the archive", "The file name of the upload names another collection or version than the archive's MANIFEST.json."},
	{CodeAnsibleVersionExists, Conflict, "Collection version exists", "The version is stored in the repository with other bytes. A version is immutable: publish the changed collection under a new version."},
	{CodeAnsibleVersionTombstoned, Conflict, "Collection version deleted", "The version was deleted and its number is not accepted again until an administrator clears its tombstone."},
	{CodeAnsibleNotImplemented, NotImplemented, "Ansible Galaxy operation not implemented", "The operation is part of the Galaxy API and is not served by this build of Quader yet."},
	{CodeInvalidQuery, Unprocessable, "Invalid search text", "The search text is shorter than two characters or longer than 512 characters."},
	// >>> M3 nuget
	{CodeNuGetInvalidPackage, Invalid, "Invalid NuGet package", "The .nupkg is not a package Quader accepts: not a ZIP archive, a name or entry the archive rules refuse, a missing or repeated .nuspec at the root, a limit of nuget.archive exceeded, or a .nuspec that is not well-formed or declares a DOCTYPE. The detail names the rule."},
	{CodeNuGetInvalidVersion, Invalid, "Invalid NuGet version", "The version is not a NuGet version Quader accepts: one to four numeric parts, an optional pre-release and build metadata, at most 255 bytes as given and normalized."},
	{CodeNuGetInvalidVersionRange, Invalid, "Invalid NuGet version range", "The version range is not accepted: interval or minimum-version notation of NuGet.Versioning, without a floating version."},
	{CodeNuGetInvalidID, Invalid, "Invalid NuGet package ID", "The package ID breaks the rules of R-NUGET-003: its length, its characters or its shape."},
	{CodeNuGetV2QueryUnsupported, Invalid, "NuGet v2 query not read", "The query of a NuGet v2 (OData) request holds a part Quader does not read: a function, property, operator, parameter or option no NuGet client sends, a $top above 6,000, or a $filter longer than 4 KiB or nested deeper than 32 parentheses. The message names the part."},
	{CodeNuGetUnknownPath, NotFound, "NuGet path not served", "The path is no resource of the repository's NuGet v3 feed or v2 feed. The message names the v3 service index and the v2 feed of the repository, one of which a client uses as its source URL."},
	{CodeNuGetVersionExists, Conflict, "NuGet version exists", "The version is stored in the repository with other bytes. A version is immutable: push the changed package under a new version."},
	{CodeNuGetVersionDeleted, Conflict, "NuGet version deleted", "The version was removed from the repository and its number is never accepted again, whatever the bytes. Push the package under a new version."},
	{CodeNuGetVersionReserved, Conflict, "NuGet version reserved", "A restore of a backup reserved the number of this version for the package that was published after the backup's snapshot. Only that package, byte for byte, is accepted; any other build needs a new version."},
	{CodeNuGetSymbolsExist, Conflict, "NuGet symbol package exists", "The version holds a symbol package with other bytes. Symbols must match the binaries of the immutable package, so a symbol package is never replaced: push the package and its symbols under a new version."},
	{CodeNuGetPackageMissing, Conflict, "NuGet package missing", "A symbol package is of use only with the package of its version, which the repository does not hold: restore the package from the trash can first. The symbol package stays where it was."},
	{CodeNuGetNotImplemented, NotImplemented, "NuGet operation not implemented", "The operation is part of the NuGet v3 protocol and is not served by this build of Quader yet."},
	{CodeNuGetInvalidUpstreamDocument, UpstreamFailed, "Invalid NuGet upstream document", "The upstream answered a NuGet metadata request (version list, registration index or page) with a document that is not what the request promises. The previous copy, if any, is kept and served."},
	{CodeUpstreamPackageMismatch, UpstreamFailed, "Upstream served another package", "The upstream answered a package request with a package file or a package's metadata that declares another package or version: a NuGet .nupkg whose ID or version is not the one asked for (or whose archive Quader's reader refuses, so that they cannot be checked), a Debian package file whose control data names another package or version than the signed index that lists it, a Conda shard that lists a record of another package than the name its shard index gives it, or a VS Code extension's .vsix whose package.json or extension.vsixmanifest names another extension, version or target platform (or that Quader's reader refuses). Nothing is stored."},
	{CodeUpstreamMoved, UpstreamFailed, "Upstream moved the path", "The upstream answers the path with a redirect to another of its own paths. A client's request follows it; a download in the background does not, so nothing is stored under this path. The file is stored under the other path when a client asks for it."},
	{CodeUpstreamPackageRenamed, UpstreamFailed, "Upstream renamed the package", "The upstream has the model or dataset under another name now, which the answer's detail names. A client's request by the former name is redirected to the current one; a download in the background is not continued under it, because the repository's rules decide on the name that is asked for. Ask for the package by its current name."},
	// <<< M3 nuget
	{CodeTerraformInvalidName, Unprocessable, "Invalid Terraform module address", "A module namespace or name is 1 to 64 ASCII letters, digits, - and _, starting and ending with a letter or a digit; a target system is 1 to 64 lower-case letters and digits."},
	{CodeTerraformInvalidVersion, Unprocessable, "Invalid Terraform version", "A version is a semantic version 2.0.0 of at most 128 characters without build metadata; a leading v of an upload is dropped."},
	{CodeTerraformInvalidArchive, Unprocessable, "Invalid Terraform archive", "The upload is not a module archive or a provider version Quader accepts: for a module neither a zip archive nor a gzip-compressed tar archive, a link (pack the files the links name: tar -h, zip without -y), a device, an absolute name or one that leaves the archive, or no *.tf, *.tf.json, *.tofu or *.tofu.json at the archive's root; for a provider a part that is no file of the version, a zip without the provider's executable at its root, or a manifest without protocol versions. The detail names the rule. Nothing was stored."},
	{CodeTerraformInvalidDocs, Unprocessable, "Invalid Terraform provider documentation", "The archive of a provider's documentation is not one Quader reads: not a gzip-compressed tar archive, an entry that is a link, a device, an absolute name or one that leaves the archive or is nested too deep, or no page of docs/ (or of the legacy website/docs/) in it. The detail names the rule. Nothing of the publish was stored."},
	{CodeTerraformChecksumsMismatch, Unprocessable, "SHA256SUMS does not match the upload", "The uploaded SHA256SUMS of a provider version names a file that was not uploaded, names one twice, gives a file another SHA-256 than its bytes have, or leaves out an uploaded zip. The detail names the line. Nothing was stored."},
	{CodeTerraformVersionExists, Conflict, "Terraform version exists", "The version is stored with other bytes. A version is immutable: publish the changed module under a new version."},
	{CodeTerraformVersionDeleted, Conflict, "Terraform version deleted", "The version was deleted and its number is never accepted again, whatever the bytes: lock files and pipelines may pin it. Publish under a new version."},
	{CodeTerraformKeyState, Conflict, "Terraform signing key state", "The operation does not apply to the repository's keys as they are: a next key exists already, or the key named is not the next key."},
	{CodeTerraformNoNextKey, Conflict, "No next Terraform signing key", "The repository has no next signing key to re-sign with or to promote."},
	{CodeTerraformResignIncomplete, Conflict, "Provider versions not re-signed", "Provider versions the repository serves have no signature by the next key yet, so promoting it would leave them without a signature by the primary key. Re-sign with the next key, wait for the job, and promote then. The detail names the number."},
	{CodeTerraformKeyInUse, Conflict, "Terraform signing key known", "The key is known to a Terraform repository in some state; a key is imported once, so a retired key never comes back."},
	{CodeTerraformKeyUnsupported, Unprocessable, "Unsupported Terraform signing key", "The key is not an unprotected or passphrase-protected RSA key of at least 3072 bits that can sign, has no expiry, was not created in the future and has no signing subkeys: the keys Terraform from 1.5 and OpenTofu verify."},
	{CodeTerraformModuleSourceRefused, UpstreamFailed, "Terraform module source not served", "A remote repository's upstream names a location for the module version that Quader does not fetch (a local path, a getter neither client has, an address that names no archive, a single compressed file, a credential over HTTP without TLS to another host than the remote's own upstream), or the source refused the fetch (a private repository or bucket the remote has no access to, a Mercurial server that offers no archive). Quader never hands a client a location outside it, so the version cannot be installed through Quader. The detail names the location's form and why. Give the remote access to the source in its advanced settings, publish the module into a local repository, or ask its author for an archive or a Git repository the remote can reach."},
	{CodeTerraformUpstreamUnverified, UpstreamFailed, "Terraform upstream release not verified", "A remote repository could not verify a provider version of its upstream: the signature over SHA256SUMS does not verify with the keys the upstream returned, SHA256SUMS does not name the zip with the SHA-256 the download answer gives, or the download answer names another file. The detail names the check. Nothing was stored."},
	{CodeOllamaNameUnknown, NotFound, "Ollama model unknown", "The path names no model of an Ollama repository: the name is outside Ollama's grammar (a namespace of letters, digits, _ and -, a model of those and ., each at most 80 characters), the path is none of the registry's routes, or the repository does not exist or is not visible to the caller."},
	{CodeOllamaManifestUnknown, NotFound, "Ollama manifest unknown", "No manifest of this model is stored under the tag or the digest, or the tag is outside Ollama's grammar."},
	{CodeOllamaBlobUnknown, NotFound, "Ollama blob unknown", "No blob with this digest is stored under this model, or the digest is not sha256: followed by 64 lower-case hexadecimal digits."},
	{CodeOllamaDigestInvalid, Invalid, "Ollama digest invalid", "The digest is not sha256: followed by 64 lower-case hexadecimal digits, or the received bytes do not hash to the digest the request names. Nothing was stored."},
	{CodeOllamaManifestInvalid, Invalid, "Ollama manifest invalid", "The manifest is not one Quader accepts: not strict JSON of a model or a model list, a type other than the two, a descriptor without a digest, a size or a media type, one digest with two sizes, more than 10,000 layers or children, a list of more than 4,095 different models or one whose models name more than 100,000 configs and layers together, a file several of them share counted for each (such a list is neither pushed nor copied), or a tag outside Ollama's grammar."},
	{CodeOllamaManifestBlobUnknown, Invalid, "Ollama manifest names an unknown blob", "The manifest names a config, a layer or a child that the repository does not hold under this model at the size the manifest declares, or a child that is no model whose blobs are stored. The detail names the first."},
	{CodeOllamaSizeInvalid, TooLarge, "Ollama content too large", "The manifest is larger than 4 MiB, the manifests of the models a list names are together larger than 64 MiB, or the blob or the repository's quota exceeds a size limit."},
	{CodeOllamaNotCached, Conflict, "Ollama model not cached", "The remote repository the tag is copied from has not cached every item the model needs: a list's child, a config or a layer no client pulled through it. Pull the tag through the remote first, or copy it from a repository that holds it whole."},
	{CodeOllamaReferenced, Conflict, "Ollama blob or model referenced", "The blob or the model is named by a manifest of the same model that stays; delete the tag or the list that names it first."},
	{CodeInvalidFilename, Invalid, "Invalid distribution file name", "The file name is not a wheel's ({name}-{version}(-{build})?-{python}-{abi}-{platform}.whl) nor a source distribution's ({name}-{version}.tar.gz or .zip), is longer than 255 bytes, or names another project or version than the upload's form or the file's own metadata. Nothing was stored."},
	{CodeInvalidDistribution, Invalid, "Invalid distribution", "The archive is not one Quader reads: not a valid zip or gzip-compressed tar, an entry beyond its bound or outside the archive, a file held twice (but for two equal copies in a .tar.gz), no metadata file or two at the top, or a metadata file without its Name, Version or Metadata-Version or with a Requires-Python longer than 4,096 characters. The detail names the first. Nothing was stored."},
	{CodeDigestMismatch, Invalid, "Digest mismatch", "A digest the upload announced (sha256_digest or md5_digest) is not the digest of the bytes received. Nothing was stored; upload the file again."},
	{CodeDigestRequired, Invalid, "Digest required", "The upload announces neither sha256_digest nor md5_digest, so the bytes cannot be checked against what the client built. Send sha256_digest, the hexadecimal SHA-256 of the file, with it."},
	{CodePyPIFileExists, Conflict, "PyPI file exists", "A file of this name is stored, or was stored and deleted, with other bytes. A file never changes: publish a new version, or a new build number of a wheel, to replace it."},
	{CodePyPIPageStale, Conflict, "PyPI project page stale", "The release is copied out of a remote repository whose stored page of the project is older than the remote's metadata period (cache.metadataTtlSeconds) and could not be renewed, so whether the upstream yanked the release since is not known, and it is not copied. The message says why the page was not renewed and whether copying again can help; its fetch says whose failure it was: the upstream's, the connection's or Quader's own, such as a remote that is offline."},
	{CodeAttestationInvalid, Invalid, "Attestation invalid", "An attestation of the upload is not a PEP 740 attestation object, names another file or digest, was not made by the CI job that uploads, or does not verify against the Sigstore trust roots of the repository's scope; attestations are taken only from the upload of a GitHub or GitLab CI job. The detail names the attestation and what failed; it says so when the public Sigstore root is out of use in the installation, which ends when Quader's next refresh of it succeeds. Nothing was stored."},
	{CodeAttestationsTooLarge, TooLarge, "Attestations too large", "The upload's field attestations is longer than 256 KiB. An upload carries at most 8 attestations of together 256 KiB. Nothing was stored."},
	{CodeInvalidChart, Invalid, "Invalid chart", "The archive is not a chart Quader stores: not a gzip-compressed tar with one top directory and only zero padding after it, no Chart.yaml at the chart's root, an entry beyond its bound or outside the archive, a file held twice with other content each time (a dependency that lies in charts/ both unpacked and as an archive), a Chart.yaml or requirements.yaml that Helm's validation refuses, or a file name other than <name>-<version>.tgz of its Chart.yaml. The detail names the file and the field. Nothing was stored."},
	{CodeHelmVersionExists, Conflict, "Helm chart version exists", "The chart version is published, is in the trash, or was published with other bytes and deleted. A published chart version is never replaced, since clients and Chart.lock files hold its digest: publish a new version."},
	{CodeHelmNameConfused, Conflict, "Chart name differs only by case", "The repository holds a chart whose name differs from the upload's only by case. A chart's name is its identity, case and all, and two names a person reads as one are refused: publish under the held chart's name."},
	{CodeInvalidProvenance, Invalid, "Invalid provenance file", "The provenance file is not one Helm verifies: not an OpenPGP cleartext-signed message within 64 KiB, no chart name and version in its signed text, or a files entry that does not name the stored archive's SHA-256. Nothing was stored."},
	{CodeHelmProvenanceExists, Conflict, "Helm provenance file exists", "The chart version holds its provenance file already. A provenance file is published once per version: publish a new version to sign it again."},
	{CodeHelmProvenanceUnavailable, Conflict, "Helm provenance file unavailable", "The chart version is copied out of a remote repository that holds no provenance file of it and did not get it, so whether the chart is signed is not known. A chart is not copied without the signature it may have. The message says why the fetch failed, whether it was the upstream, the connection or Quader itself, and whether copying it again can help."},
	{CodeCargoInvalidName, Invalid, "Invalid crate name", "A crate name has ASCII letters, digits, - and _ only, starts with a letter, has at most 64 characters and is no reserved name of Windows (con, prn, aux, nul, com1 to com9, lpt1 to lpt9). The detail names the rule. Nothing was stored."},
	{CodeCargoInvalidVersion, Invalid, "Invalid crate version", "A crate version is a Semantic Versioning 2.0 version of at most 128 bytes: MAJOR.MINOR.PATCH without a leading v or a leading zero, then an optional pre-release and build metadata. Nothing was stored."},
	{CodeCargoInvalidRequirement, Invalid, "Invalid version requirement", "A dependency's version requirement is not one Cargo reads: comparators joined by commas, each an operator (^, ~, =, >, >=, <, <=) or none before a partial version, or a wildcard (*, 1.*, 1.2.*). The detail names the dependency. Nothing was stored."},
	{CodeCargoInvalidPublish, Invalid, "Invalid crate publish", "The body of a publish is not one Quader reads: its two 32-bit little-endian lengths do not add up to the body, the JSON is larger than 2 MiB, the JSON is not Cargo's publish metadata, or the version's line in the index would be longer than 2 MiB. The detail names the first. Nothing was stored."},
	{CodeCargoInvalidCrate, Invalid, "Invalid .crate", "The .crate is not one Quader reads: not a gzip-compressed tar, an entry outside the folder <name>-<version>/, a link, more than 10,000 entries, an entry or the whole beyond its bound, or no Cargo.toml of at most 1 MiB that TOML reads and Cargo takes. The detail names the entry and the rule. Nothing was stored."},
	{CodeCargoManifestMismatch, Invalid, "Cargo.toml differs from the publish", "The Cargo.toml of the .crate names another package name or version than the publish, another links or rust-version where either is set, or other dependencies or features. The detail names the first difference. Publish the .crate that cargo package wrote for this version. Nothing was stored."},
	{CodeCargoUnsupportedDependency, Invalid, "Unsupported dependency", "A dependency of the publish or of its Cargo.toml is one of Cargo's unstable artifact dependencies (artifact, bindep_target or lib), which a registry's index cannot list. The detail names the dependency. Nothing was stored."},
	{CodeCargoNameTaken, Conflict, "Crate name taken", "The repository holds a crate whose name differs from the publish's only by case or by - and _: one crate per canonical name. Publish under the spelling the detail names. Nothing was stored."},
	{CodeCargoVersionExists, Conflict, "Crate version exists", "The crate version is published with another .crate, is in the trash, or was published with another .crate and deleted; build metadata is ignored. A published version is never replaced, since every Cargo.lock that uses it pins its checksum: publish a new version."},
	{CodeInvalidModule, Invalid, "Invalid module", "The module path, the version, the zip or its go.mod is not one the go command takes: a path or a version it refuses or that is not canonical, a file outside <module>@<version>/, two names equal under case folding, a link, a file beyond its bound, or a go.mod that does not name the module; or the module is golang.org/toolchain, which is not published: the go command takes a toolchain only as the checksum database lists it, so add a remote repository of the public proxy. The detail names the file and the rule. Nothing was stored."},
	{CodeGoVersionExists, Conflict, "Go module version exists", "The module version is published with other files, is in the trash, or was published with other files and deleted. A published version is never replaced, since every go.sum that uses it pins its h1: hashes: publish a new version."},
	{CodeGoPathConfused, Conflict, "Module path differs only by case", "The repository holds a module whose path differs from the publish's only by case. A module path is its identity, case and all, and two paths a person reads as one are refused: publish under the held module's path."},
	{CodeGoNotVerified, Forbidden, "Go module version not verified", "The remote repository's checksum policy is require, and its checksum database has not verified the stored version, so Quader hands out neither its .zip nor its .mod. Someone who may fill the repository's cache downloads the version once through the repository's Go address (go mod download <module>@<version>), which has it checked. Where the remote names no checksum database, set it first."},
	{CodeGoSumDBNotRelayed, Forbidden, "Checksum database not relayed", "This repository does not relay the checksum database the go command asked for, to this caller or at all. The go command would otherwise ask the database itself, past Quader: set GOSUMDB as the repository's client setup shows, and name your organization's module prefixes in GONOSUMDB."},
	{CodeGoNotCached, Conflict, "Go module version not cached", "The remote repository the module version is copied from has cached its .mod or its .zip, not both: the go command fetches a version's .mod alone to resolve the module graph. Download the version through the remote first (go mod download <module>@<version>), or copy it from a repository that holds it whole."},
	{CodeCondaInvalidPackage, Invalid, "Invalid conda package", "The file is not a conda package Quader reads: a file name that is not <name>-<version>-<build>.conda or .tar.bz2 by CEP-26, a zip or a tar it cannot read or that crosses a bound, one that Quader did not read within 30 s, no info/index.json or two, an index.json without its name, version, build, build_number or subdir, one that names another file or another subdir than the path, or one with a member clients read differently or cannot read. The detail names the first. The 30 s are a limit of Quader's own, which a busy server reaches sooner: the same file may pass later. Nothing was stored."},
	{CodeCondaFileExists, Conflict, "Conda file exists", "The channel holds this file with other bytes, or has it in the trash. A published file never changes, since a lock file pins its sha256: publish the change with a new build number, or delete or restore the stored file."},
	{CodeCondaNameFull, Conflict, "Conda package is full", "With this file the package's list in its subdir, its shard, would hold more than Quader itself reads of one shard: 64 MiB or 2,000,000 values. The limit is Quader's own and no setting raises it. The detail names the package, the subdir and the limit: delete builds that are no longer needed, for example by a cleanup rule. Nothing was stored."},
	{CodeComposerInvalidName, Unprocessable, "Invalid Composer package name", "A package name is <vendor>/<package> in lower case: letters, digits and the separators Composer allows (one of _ . - between words, -- too in the package part), at most 214 bytes, not ending in .json, and neither part a reserved device name (nul, con, prn, aux, com1 to com9, lpt1 to lpt9). A name with an upper-case letter is refused with the name Composer suggests. Nothing was stored."},
	{CodeComposerInvalidVersion, Unprocessable, "Invalid Composer version", "The version is not one Composer normalizes (1.2.0, v1.2, 1.0.0-beta.1, 1.2.3-p1, 2026.12.18, dev-main, 2.x-dev), or it or its normalized form is longer than 256 bytes. Nothing was stored."},
	{CodeComposerInvalidConstraint, Unprocessable, "Invalid Composer version constraint", "The version constraint is not one Composer reads (^1.2, ~1.2.0, >=1.0 <2.0, 1.0 - 2.0, 1.* || 2.*), or is longer than 1,024 bytes or has more than 64 alternatives. The detail names the part Composer does not read."},
	{CodeComposerInvalidArchive, Unprocessable, "Invalid Composer archive", "The archive is no zip Quader reads, holds no composer.json at its root or in its only top-level directory, or its composer.json is no JSON object of at most 1 MiB, has a member Composer refuses or would be too long as an entry of the package's document. The detail names the member and Composer's reason. Nothing was stored."},
	{CodeComposerArchiveMismatch, Unprocessable, "Composer archive does not match its path", "The composer.json of the archive names another package than the path it is uploaded to, or a version that does not normalize to the path's. The detail names both. Upload the archive at <name>/<version>.zip of its own package and version. Nothing was stored."},
	{CodeComposerVersionExists, Conflict, "Composer version exists", "The package holds this version with an archive of other bytes; 1.2.0 and v1.2.0 are one version. A stored version is never replaced, since every composer.lock that installs it pins its shasum: upload a new version."},
	{CodeComposerTooManyVersions, Conflict, "Too many Composer versions", "The package holds 20,000 versions, the most its metadata document lists. Delete versions it no longer needs, or upload under a new package name. Nothing was stored."},
	{CodeRubyGemsInvalidName, Unprocessable, "Invalid gem name", "A gem name has ASCII letters, digits, ., - and _ only, holds a letter, does not start with ., - or _, and has at most 128 characters. A gem's file name must also read as that gem: foo-1.0-universal-darwin in version 20 is refused, since foo-1.0-universal-darwin-20.gem reads as version 1.0 of foo. The detail names the rule. Nothing was stored."},
	{CodeRubyGemsInvalidVersion, Unprocessable, "Invalid gem version", "A gem version starts with a digit and has parts of ASCII letters and digits separated by dots, a - read as .pre., as Gem::Version reads it, and at most 128 characters, without blanks. Nothing was stored."},
	{CodeRubyGemsInvalidRequirement, Unprocessable, "Invalid gem requirement", "A requirement is one of =, !=, >, <, >=, <= or ~> (= when none is given) and a gem version. The detail names the dependency. Nothing was stored."},
	{CodeRubyGemsInvalidPlatform, Unprocessable, "Invalid gem platform", "A gem's platform is ruby, or a platform such as x86_64-linux or arm64-darwin that starts with a letter and is written as RubyGems writes it in a file name. Nothing was stored."},
	{CodeRubyGemsInvalidGem, Unprocessable, "Invalid .gem", "The .gem is not one Quader reads: not a tar of metadata.gz, data.tar.gz and an optional checksums.yaml.gz with their .sig files, a link, a directory, an extension header, a name used twice, more than 16 entries, a metadata.gz beyond 1 MiB or 4 MiB unpacked, YAML with a tag other than RubyGems' own classes, an alias, a nesting, a scalar or a node count beyond its bound, a merge key or a key given twice, a field of the wrong type, the platform current, a date before 1900, or a checksum in checksums.yaml.gz that differs from the entry. The detail names the entry and the rule. Nothing was stored."},
	{CodeRubyGemsNameTaken, Conflict, "Gem name taken", "The repository holds a gem whose name differs from the push's only by case: one spelling per name. Push under the spelling the detail names. Nothing was stored."},
	{CodeRubyGemsVersionExists, Conflict, "Gem version exists", "The file of this name, version and platform, or the build of this version for this platform and Ruby, is published with other bytes, is in the trash, or was deleted within 90 days with other bytes; or the version equals a published one in RubyGems' order (1.0 and 1.0.0). A published file never changes, since every Gemfile.lock that uses it holds its checksum: publish a new version."},
	{CodeRubyGemsInvalidPush, Unprocessable, "Invalid gem push", "The push is not one Quader reads: a multipart form without one part gem, or an attestations part that is not a JSON array of at most 16 Sigstore bundles of at most 64 KiB each. Nothing was stored."},
	{CodeRubyGemsDeployPath, Unprocessable, "Wrong path for the gem", "A .gem deployed through /files/ belongs at the path a push gives it: gems/<name>-<version>[-<platform>].gem, for a build for one Ruby with the beginning of its SHA-256 in place of the platform. The detail names the path. Nothing was stored."},
	{CodePubInvalidName, Invalid, "Invalid pub package name", "A package name has ASCII letters, digits and _ only, starts with a letter or _, is no reserved word of Dart in any case (async, base, dynamic, extension, factory, get, show, static, sync, typedef and when are allowed, as dart pub allows them) and has at most 64 characters. Nothing was stored."},
	{CodePubInvalidVersion, Invalid, "Invalid pub version", "A version is MAJOR.MINOR.PATCH, then an optional -pre-release and +build metadata of dot-separated parts of ASCII letters, digits and -, as pub reads it (1.2.3, 2.0.0-dev.3, 1.0.0+2), and at most 128 bytes. Nothing was stored."},
	{CodePubInvalidConstraint, Invalid, "Invalid pub version constraint", "The version constraint is not one pub reads (any, ^1.2.3, 1.2.3, >=1.0.0 <2.0.0), or is longer than 1,024 bytes. The detail names the part pub does not read."},
	{CodePubInvalidArchive, Unprocessable, "Invalid pub archive", "The package archive is not one Quader reads: not a gzip-compressed tar, anything but zero padding after it, a path used twice, outside the package or with \\ or :, a link that leaves the package, an entry below a link, a hard link, more than 10,000 entries, or no pubspec.yaml at its root of at most 256 KiB that Dart's YAML reader reads as one mapping with a name and a version as strings, within 100,000 nodes, a nesting of 32, an anchor used 64 times, scalars of 64 KiB and 1 MiB of JSON, without a key given twice or that is no string and without a number JSON cannot hold. The detail names the entry and the rule. Nothing was stored."},
	{CodePubInvalidUpload, Invalid, "Invalid pub upload", "The upload is not the multipart/form-data form dart pub publish sends: no boundary, a form that does not read, a part file given twice or none. Nothing was stored."},
	{CodePubNameTaken, Conflict, "Pub package name taken", "The repository holds a package whose name differs from the publish's only by case: one spelling per name. Publish under the spelling the detail names. Nothing was stored."},
	{CodePubVersionExists, Conflict, "Pub version exists", "This version of the package is published with other bytes, is in the trash, or was deleted within 90 days with other bytes; or it equals a published version in pub's order (1.0.0-01 and 1.0.0-1). A published version never changes, since every pubspec.lock that uses it holds its SHA-256: publish a new version."},
	{CodeConanInvalidReference, Invalid, "Invalid Conan reference", "A reference is name/version, with @user or @user/channel after it, each part of lower-case ASCII letters, digits, _, +, . and -, starting with a letter, a digit or _, 2 to 101 characters long, and the whole at most 200 characters; _ alone stands for no user or channel in a path and is no user or channel of its own. Nothing was stored."},
	{CodeConanInvalidVersionRange, Invalid, "Invalid Conan version range", "The version range is not one Conan reads (>=1.0 <2, ~1.2, ^1.2, 1.2.*, *, >=1.0 <2 || >=3, an option include_prerelease after a comma). The detail names the part Conan does not read."},
	{CodeConanInvalidManifest, Invalid, "Invalid Conan manifest", "conanmanifest.txt is the time in seconds on its first line, then one line <path>: <md5> per file of the revision with 32 lower-case hexadecimal digits, each path relative with / between segments, none empty, . or .., without \\, listed once; at most 100,000 lines and 16 MiB. The detail names the line. The revision stays unfinished."},
	{CodeConanInvalidConaninfo, Invalid, "Invalid Conan conaninfo.txt", "A binary's conaninfo.txt is sections [name] of lines, as Conan writes them, at most 1 MiB. The detail names the line Conan does not read. The revision stays unfinished."},
	{CodeConanInvalidArchive, Invalid, "Invalid Conan archive", "An archive of the revision (conan_export, conan_sources or conan_package, each .tgz, .txz or .tzst) is not one Quader reads: a damaged stream, a bound crossed (100,000 members, 2 GiB inflated, more than 100 times its packed bytes and 64 MiB unpacked, links that take too much work to resolve), a link out of the archive, a hard link to no earlier file of it, a path Conan does not write or a member beneath a link. The detail names the member. The revision stays unfinished."},
	{CodeConanRevisionMismatch, Invalid, "Conan revision mismatch", "The revision's files are not what its identity says: the revision is not the hash of its manifest, the package ID not the SHA-1 of conaninfo.txt, a file or a member of an archive not listed in the manifest with its MD5, a listed path no file holds, or two archives of one kind. The detail names the file. The revision stays unfinished; the client uploads it again from its cache."},
	{CodeConanInvalidUpload, Invalid, "Invalid Conan upload", "The file is none Conan uploads to a recipe revision (conanfile.py, conan_export, conan_sources, conanmanifest.txt, metadata/<path>) or to a package revision (conaninfo.txt, conan_package, conanmanifest.txt, metadata/<path>), its bytes are not those of the X-Checksum-Sha1 the client sent, or the recipe revision of the binary is not in the repository: upload the recipe first. Nothing was stored."},
	{CodeConanRevisionComplete, Invalid, "Conan revision complete", "The revision is complete, and its files never change: a lockfile that pins it names these bytes. New content of a recipe or a binary is a new revision, which conan makes itself. Only a file below metadata/ is replaced, with the permission overwrite. Nothing was stored."},
	{CodeConanSearchTooLarge, Invalid, "Conan search too large", "The pattern of conan search matches more than 10,000 references, or the answer about the binaries of a recipe revision would be larger than 16 MiB. Name more of the reference, or ask for one binary."},
	{CodeConanRecipeMissing, Conflict, "Conan recipe revision missing", "A binary is of use only with its recipe revision, which the repository does not hold: restore the recipe revision from the trash can first, or copy the folder of the recipe revision with its binaries. The binary stays where it was."},
	{CodeConanNotCached, Conflict, "Conan revision not cached", "The remote repository the revision is copied from lacks a file its manifest names, and could not fetch it, or the upstream no longer has it. The message names the file, and for a failed fetch why it failed, whether it was the upstream, the connection or Quader itself, and whether copying it again can help. Otherwise read it through the remote first (conan download <reference> -r <remote>), or copy the folder of another recipe revision alone."},
	{CodeCranInvalidPackage, Unprocessable, "Invalid R package", "The file is not an R package Quader reads: an archive that does not read, a tar with extension headers (pack the package with R's own tools and shorten its long paths), more than one top directory, no DESCRIPTION in it that R's rules read with a Package that is the top directory and a Version, an encoding other than UTF-8, latin1 and latin2, a binary without Built, or a member whose size or sum is not the one SHA256 or MD5 names. The detail names the member. Nothing was stored."},
	{CodeCranWrongPath, Unprocessable, "R package at the wrong path", "The path is not the file's: R reads a package at <dir>/<Package>_<Version> with the extension of its kind, a source package below src/contrib/ and a binary below the directory of the R version, OS type and platform its Built names. The detail names the path it belongs at. Nothing was stored."},
	{CodeCranVersionExists, Conflict, "R package version exists", "The directory holds this version with other bytes, in the trash, or as a version R holds equal (1.0-2 and 1.0.2). An uploaded file never changes: upload a new version."},
	{CodeCranNameTaken, Conflict, "R package name taken", "The repository holds a package whose name differs from the upload's only by case: one spelling per name, so that two packages never meet in one directory of a case-insensitive file system. Upload under the spelling the detail names. Nothing was stored."},
	{CodeHexInvalidPackage, Unprocessable, "Invalid Hex package", "The tarball is not a Hex package Quader reads: no tar of VERSION 3, CHECKSUM, metadata.config and contents.tar.gz, a CHECKSUM that is not the members' checksum, a metadata.config whose terms do not read, a contents.tar.gz the client would not unpack, a new name outside hex.pm's rule or reserved, a version with build metadata, an app that is no application's name, or a requirement Hex does not read; or a documentation that is no gzipped tar the client unpacks. The detail names what is wrong. Nothing was stored."},
	{CodeHexVersionExists, Unprocessable, "Hex version published", "The repository holds this version with other bytes, or holds it in the trash: a published version is never replaced, with replace=true too. Publish a new version, or restore the one in the trash."},
	{CodeHexWrongPath, Unprocessable, "Hex tarball at the wrong path", "A tarball is deployed at tarballs/<name>-<version>.tar of its own name and version, and published at api/packages/<name>/releases of its own name. The detail names the path it belongs at. Nothing was stored."},
	{CodeHexUpstreamUnverified, UpstreamFailed, "Hex upstream not verified", "A file of the upstream did not pass the check a Hex remote makes before it stores one: no key of hex.upstreamRootKeys or hex.upstreamPublicKey signed it, a key list is older than one read before or has expired, the answer carries no proof that it is current, or the file names another package or repository. The detail names the file and what is wrong. Nothing was stored; what the remote stored before is still served."},
	{CodeHexUpstreamKeyRequired, Invalid, "Hex upstream key required", "A Hex remote reads only what a key of its upstream signed. Set hex.upstreamPublicKey to the upstream's public key as PEM, the file it serves at public_key, or hex.upstreamRootKeys for an upstream that signs with key lists. A create from the preset's URL has hex.pm's root keys."},
	{CodeVSXInvalidName, Invalid, "Invalid extension ID", "An extension ID is <namespace>.<name>, each part 1 to 255 characters of ASCII letters, digits, _, -, +, $ and ~, the namespace not - alone, as Open VSX accepts them; case does not matter. Nothing was asked of the upstream."},
	{CodeVSXInvalidVersion, Invalid, "Invalid extension version", "An extension version is a Semantic Versioning 2.0 version of at most 128 bytes, MAJOR.MINOR.PATCH without a leading v or zero and each number at most 2147483647, then an optional pre-release and build metadata, as Open VSX accepts it."},
	{CodeVSXInvalidPlatform, Invalid, "Invalid target platform", "A target platform is one Open VSX knows: universal, web, win32-x64, win32-ia32, win32-arm64, linux-x64, linux-arm64, linux-armhf, alpine-x64, alpine-arm64, darwin-x64 or darwin-arm64."},
	{CodeVSXInvalidQuery, Invalid, "Invalid extension query", "The body of extensionquery is not the JSON an editor sends: an object with filters of criteria, each criterion a filterType number and a value string, a page number and size of zero or more, and flags. The detail names what is wrong."},
	{CodeVSXQueryTooLarge, TooLarge, "Extension query too large", "The body of extensionquery is past one of its bounds: 64 KiB, 10 filters, 1,024 criteria in a filter, a page size of 1,024, a value of 511 characters. The detail names the bound."},
	{CodeVSXUpstreamSignatureInvalid, UpstreamFailed, "Upstream signature invalid", "The upstream lists a signature of the extension's .vsix that does not verify it, or a .sigzip that holds no signature of 64 bytes. Nothing was stored; the version is not served until the upstream serves a .vsix its signature verifies."},
	{CodeVSXUpstreamKeyUntrusted, UpstreamFailed, "Upstream key not trusted", "The extension's .vsix is signed with a key that is not one of the remote's vsx.upstreamKeys. Nothing was stored. When the registry has a new key, add it to the repository's upstream keys after comparing it with the one the registry publishes."},
	{CodeVSXInvalidPackage, Invalid, "Invalid extension package", "The body is not a .vsix Quader reads: no zip with extension/package.json and extension.vsixmanifest, a member that does not read, a package.json and a manifest that name another publisher, name or version, or more dependencies than an extension may name. The detail names what is wrong. Nothing was stored."},
	{CodeVSXVersionExists, Conflict, "Extension version published", "The repository holds this version for this target platform with other bytes, or holds it in the trash: a published .vsix is never replaced. Publish a new version, or restore the one in the trash."},
	{CodeMavenFileExists, Conflict, "Maven file exists", "The file is stored with other bytes, or was stored with other bytes and removed. A release file never changes, since every client keeps it for good once it read it, and neither does a snapshot build's file: deploy a new version or a new build."},
	{CodePOMCoordinates, Conflict, "POM coordinates differ from the path", "The groupId, artifactId and version of the POM, its parent's applied, are not those of the path it is deployed to. The detail names both. Deploy the POM at its own coordinates."},
	{CodeInvalidPOM, Invalid, "Invalid POM", "The POM is not one Quader reads: not the XML of a project, an element of its coordinates or its parent given twice, a coordinate missing, or a property reference the POM alone does not resolve. Nothing was stored."},
	{CodeVersionPolicy, Invalid, "Version kind not taken", "The repository takes releases only or snapshots only, and the file is of the other kind. Deploy it to a repository that takes it."},
	{CodeSnapshotChecksumWithoutFile, Conflict, "Snapshot checksum without its file", "A checksum file was sent by a snapshot's -SNAPSHOT name, and the newest build your earlier files of that name opened holds no file it can belong to. Quader stamps a file sent by that name as a build's and checks its checksum files against it: send the file first, then its checksum files."},
	{CodeAgentEndpointInsecure, Invalid, "Model endpoint insecure", "The address is plain http to a host that is not a loopback address. What the assistant's tools return is the user's data and never crosses a network in plain text: use https, or http to a loopback address."},
	{CodeAgentOff, Conflict, "Assistant off", "No model endpoint and model are set, so the assistant is off. An instance administrator sets them under Settings, Assistant."},
	{CodeAgentLimitReached, RateLimited, "Assistant limit reached", "The user's turns or tokens of the UTC day are spent. The budget returns at the next UTC midnight, which Retry-After names; an instance administrator sets the budgets."},
	{CodeAgentTurnRunning, Conflict, "Assistant turn running", "The user's previous turn still runs, in this window or another; a user's turns run one at a time. Ask again once it has ended: a turn ends within 120 seconds."},
	{CodeAgentTurnBounded, Invalid, "Assistant turn bounded", "The turn reached its bound of 10 calls of the model or 120 seconds and was ended. Ask again, in smaller steps."},
	{CodeAgentNotAllowed, Forbidden, "Assistant not allowed", "The assistant's setting does not let this caller use it: a user the switch for every signed-in user and the lists of users and groups keep out, or a visitor who is not signed in while the assistant is closed to them. An instance administrator decides under Settings, Assistant."},
	{CodeAgentAnonymousUnavailable, Conflict, "Assistant for visitors unavailable", "Visitors who are not signed in can use the assistant only while the default endpoint admits requests without a credential (endpoints.default.auth.anonymous)."},
	{CodeAgentModelFailed, UpstreamFailed, "Model endpoint failed", "The model endpoint refused the call, failed, did not answer in time or sent more than Quader reads in one turn or in one event of it. The detail names its status or the cause; an instance administrator tests the endpoint under Settings, Assistant."},
}

// Codes returns a copy of the registry in declaration order.
func Codes() []CodeInfo {
	out := make([]CodeInfo, len(registry))
	copy(out, registry)
	return out
}

// Lookup returns the registry entry of a code.
func Lookup(code string) (CodeInfo, bool) {
	for _, c := range registry {
		if c.Code == code {
			return c, true
		}
	}
	return CodeInfo{}, false
}
