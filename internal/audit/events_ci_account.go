package audit

// The event types of connected accounts at CI providers (identity-and-authentication.md R-AUTH-047). Category identity, like the
// account links of a user; none carries the journal flag (an account grants nothing in Quader, and its access ends with the
// session). No schema has a field for a token, a code or a pasted value.
const (
	EventCIAccountConnected          = "ci_account.connected"
	EventCIAccountDisconnected       = "ci_account.disconnected"
	EventCIAccountUsed               = "ci_account.used"
	EventCIAccountProviderRevocation = "ci_account.provider_revocation"
)

func init() {
	// connected: how is app (an authorized app) or token (a pasted token). disconnected: by is user, admin or configuration (the
	// connection was removed from the values). used: the call made with the access (R-CI-038), its object and how many it listed.
	// provider_revocation: the end of an access at the provider, at logout or a disconnect, with its outcome.
	schema := `{"type":"object","properties":{"provider":{"type":"string"},"accountId":{"type":"string"},` +
		`"providerAccountId":{"type":"string"},"login":{"type":"string"},"how":{"enum":["app","token"]},` +
		`"by":{"enum":["user","admin","configuration"]},"call":{"type":"string"},"object":{"type":"string"},"count":{"type":"integer"},` +
		`"trigger":{"enum":["logout","disconnect"]},"outcome":{"enum":["revoked","failed","unsupported"]},"status":{"type":"integer"}},` +
		`"additionalProperties":false}`
	Register(EventType{Name: EventCIAccountConnected, Category: CategoryIdentity, Mode: Transactional, Schema: schema})
	Register(EventType{Name: EventCIAccountDisconnected, Category: CategoryIdentity, Mode: Transactional, Schema: schema})
	Register(EventType{Name: EventCIAccountUsed, Category: CategoryIdentity, Mode: Async, Schema: schema})
	Register(EventType{Name: EventCIAccountProviderRevocation, Category: CategoryIdentity, Mode: Async, Schema: schema})
}
