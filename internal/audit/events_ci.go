package audit

// The event types of the GitLab CI OIDC federation (R-CI-020, R-CI-015, R-CI-003, R-CI-018). The
// categories follow the object: the exchange and the signing keys are `auth`, the revocation of a CI
// token is `token`, issuers and mappings are `identity`, and the ownership events are `authz` like
// the other ownership events (Q-CI-21).
//
// Written in the transaction of the change (Transactional): the issuer and mapping events, the
// revocation, the exchange's success and the key fetch result. Written through the buffer (Async):
// every denial, the replay events (their transaction is rolled back, so the event cannot ride in
// it) and the package-ownership conflict, which is a refusal.
//
// Flagged `journal: revocation` with a required entry (R-CI-020, R-OPS-014): ci.token.revoked,
// ci.issuer.disabled, ci.issuer.deleted, ci.mapping.disabled, ci.mapping.deleted, ci.issuer.updated
// and ci.mapping.updated. Their producers (W1, W3, W5) must supply the entry; internal/ci/journal_replay.go
// replays the issuer and mapping events, internal/auth/token ci.token.revoked. Not journaled: .created and
// .enabled (they grant or only record, and replay never grants), ci.exchange.*, ci.keys.*,
// and ci.package_ownership.*.
const (
	EventCIExchangeSucceeded = "ci.exchange.succeeded"
	EventCIExchangeDenied    = "ci.exchange.denied"
	EventCIExchangeReplayed  = "ci.exchange.replayed"
	EventCIExchangeRepeated  = "ci.exchange.repeated"
	EventCITokenRevoked      = "ci.token.revoked"
	EventCIIssuerCreated     = "ci.issuer.created"
	EventCIIssuerUpdated     = "ci.issuer.updated"
	EventCIIssuerDisabled    = "ci.issuer.disabled"
	EventCIIssuerEnabled     = "ci.issuer.enabled"
	EventCIIssuerDeleted     = "ci.issuer.deleted"
	EventCIMappingCreated    = "ci.mapping.created"
	EventCIMappingUpdated    = "ci.mapping.updated"
	EventCIMappingDisabled   = "ci.mapping.disabled"
	EventCIMappingEnabled    = "ci.mapping.enabled"
	EventCIMappingDeleted    = "ci.mapping.deleted"
	EventCIKeysRefreshed     = "ci.keys.refreshed"
	EventCIKeysRefreshFailed = "ci.keys.refresh_failed"
	EventCIOwnershipClaimed  = "ci.package_ownership.claimed"
	EventCIOwnershipConflict = "ci.package_ownership.conflict"
	// The delegations of an issuer's mappings (R-CI-023): identity, written in the transaction of the change. Not
	// journaled: a delegation grants nothing itself; the deletion of its mappings writes their ci.mapping.deleted with
	// the journal entry of each.
	EventCIDelegationCreated = "ci.delegation.created"
	EventCIDelegationUpdated = "ci.delegation.updated"
	EventCIDelegationDeleted = "ci.delegation.deleted"
)

func init() {
	// The exchange. Before the signature is verified only the unverified iss and kid are recorded and
	// no other claim (R-CI-020); after it the allowlisted claim snapshot. count is the aggregated
	// number of a denial summary and network the IPv6 /64 it counts for (R-CI-021). detail names a refusal of R-CI-024 (triggering_user_unknown,
	// triggering_user_inactive, triggering_user_local_administrator, login_provider_gone); triggeringUserBound, serviceAccounts, claimGroups (IDs) and
	// claimGroupsIgnored (a count) are what the token's derived grants froze (Q-CI-106, Q-CI-107). package is the one a trusted publishing exchange
	// bound its token to (formats/npm.md R-NPM-022).
	exchange := `{"type":"object","properties":{"issuer":{"type":"string"},"reason":{"type":"string"},"detail":{"type":"string"},` +
		`"iss":{"type":"string"},"kid":{"type":"string"},"tokenId":{"type":"string"},"mappings":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
		`"claims":{"type":"object"},"requestedScope":{"type":"string"},"grantedScope":{"type":"string"},"ttlSeconds":{"type":"integer"},` +
		`"jti":{"type":"string"},"exchangeCount":{"type":"integer"},"count":{"type":"integer"},"network":{"type":"string"},"repeatOf":{"type":"string"},` +
		`"triggeringUserBound":{"type":"boolean"},"serviceAccounts":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
		`"claimGroups":{"type":"array","maxItems":64,"items":{"type":"string"}},"claimGroupsIgnored":{"type":"integer"},` +
		`"package":{"type":"object","properties":{"format":{"type":"string"},"name":{"type":"string"},"repository":{"type":"string"}}}}}`
	Register(EventType{Name: EventCIExchangeSucceeded, Category: CategoryAuth, Mode: Transactional, Schema: exchange})
	Register(EventType{Name: EventCIExchangeDenied, Category: CategoryAuth, Mode: Async, Schema: exchange})
	Register(EventType{Name: EventCIExchangeReplayed, Category: CategoryAuth, Mode: Async, Schema: exchange})
	Register(EventType{Name: EventCIExchangeRepeated, Category: CategoryAuth, Mode: Async, Schema: exchange})

	// The revocation of CI tokens: at most 1,000 token IDs per event (R-OPS-014); a larger revocation
	// writes several events. cause is mapping, issuer, bulk, single or self (R-CI-017).
	revoked := `{"type":"object","properties":{"issuer":{"type":"string"},"mapping":{"type":"string"},"cause":{"type":"string"},` +
		`"tokenIds":{"type":"array","maxItems":1000,"items":{"type":"string"}},"filter":{"type":"object"}}}`
	Register(EventType{Name: EventCITokenRevoked, Category: CategoryToken, Mode: Transactional, Journal: JournalRevocation, Schema: revoked})

	// Issuers and mappings: the full record before and after the change; no secret is in it
	// (ca_bundle_ref is a reference, R-CI-020). version is the record's version after the change; mappingsDeleted
	// counts the mappings the deletion of an issuer deleted.
	record := `{"type":"object","properties":{"name":{"type":"string"},"id":{"type":"string"},"issuer":{"type":"string"},"tier":{"type":"string"},` +
		`"priority":{"type":"integer"},"project":{"type":"string"},"delegation":{"type":"string"},"version":{"type":"integer"},"source":{"type":"string"},"cascade":{"type":"boolean"},` +
		`"mappingsDeleted":{"type":"integer"},"before":{"type":["object","null"]},"after":{"type":["object","null"]}}}`
	Register(EventType{Name: EventCIIssuerCreated, Category: CategoryIdentity, Mode: Transactional, Schema: record})
	Register(EventType{Name: EventCIIssuerEnabled, Category: CategoryIdentity, Mode: Transactional, Schema: record})
	for _, n := range []string{EventCIIssuerUpdated, EventCIIssuerDisabled, EventCIIssuerDeleted} {
		Register(EventType{Name: n, Category: CategoryIdentity, Mode: Transactional, Journal: JournalRevocation, Schema: record})
	}
	Register(EventType{Name: EventCIMappingCreated, Category: CategoryIdentity, Mode: Transactional, Schema: record})
	Register(EventType{Name: EventCIMappingEnabled, Category: CategoryIdentity, Mode: Transactional, Schema: record})
	for _, n := range []string{EventCIMappingUpdated, EventCIMappingDisabled, EventCIMappingDeleted} {
		Register(EventType{Name: n, Category: CategoryIdentity, Mode: Transactional, Journal: JournalRevocation, Schema: record})
	}
	// A delegation (R-CI-023): its record before and after; mappings is the number of mappings its deletion deleted.
	delegation := `{"type":"object","properties":{"id":{"type":"string"},"issuer":{"type":"string"},"delegate":{"type":"string"},` +
		`"version":{"type":"integer"},"mappings":{"type":"integer"},"before":{"type":["object","null"]},"after":{"type":["object","null"]}}}`
	for _, n := range []string{EventCIDelegationCreated, EventCIDelegationUpdated, EventCIDelegationDeleted} {
		Register(EventType{Name: n, Category: CategoryIdentity, Mode: Transactional, Schema: delegation})
	}

	// The key fetch: the key IDs on success, the failure class, the HTTP status and the host of the URL
	// on failure, never bytes of a response body (R-CI-003).
	keys := `{"type":"object","properties":{"issuer":{"type":"string"},"trigger":{"type":"string"},"kids":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
		`"changed":{"type":"boolean"},"errorClass":{"type":"string"},"httpStatus":{"type":"integer"},"host":{"type":"string"}}}`
	Register(EventType{Name: EventCIKeysRefreshed, Category: CategoryAuth, Mode: Transactional, Schema: keys})
	Register(EventType{Name: EventCIKeysRefreshFailed, Category: CategoryAuth, Mode: Transactional, Schema: keys})

	// Package ownership by CI repository (R-CI-015): the claim is written with the publish, the conflict through the buffer;
	// owner is the token's repository, owners the names' owners a conflict met.
	ownership := `{"type":"object","properties":{"repository":{"type":"string"},"package":{"type":"string"},"owner":{"type":"string"},` +
		`"owners":{"type":"array","maxItems":1000,"items":{"type":"string"}},"tokenId":{"type":"string"},"epoch":{"type":"integer"}}}`
	Register(EventType{Name: EventCIOwnershipClaimed, Category: CategoryAuthz, Mode: Transactional, Schema: ownership})
	Register(EventType{Name: EventCIOwnershipConflict, Category: CategoryAuthz, Mode: Async, Schema: ownership})
}
