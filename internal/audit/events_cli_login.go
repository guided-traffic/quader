package audit

// The events of the command-line login (identity-and-authentication.md R-AUTH-034, R-AUTH-036, R-AUTH-041): npm's web login and the
// device grant. Category auth, like the browser sign-in; none carries the journal flag: a login in progress is transient and a restore
// ends it, and the token it mints records token.created of its own. No schema has a field for a secret: neither the poll secret (the
// device code), nor the public ID of the approval page, nor a token value.
const (
	EventCLILoginApproved    = "cli_login.approved"
	EventCLILoginDenied      = "cli_login.denied"
	EventCLILoginPollRefused = "cli_login.poll_refused"
)

func init() {
	// approved and denied: what the approver saw and decided. kind is npm or device; client is the client_id a device named,
	// registry the repository npm's login started at; requestedAddress the address that started the login. The approval adds the
	// token's lifetime, whether it may rotate itself and its scope.
	decided := `{"type":"object","properties":{"kind":{"enum":["npm","device","terraform"]},"client":{"type":"string","maxLength":256},` +
		`"registry":{"type":"string"},"requestedAddress":{"type":"string"},"ttlSeconds":{"type":"integer"},` +
		`"selfRotatable":{"type":"boolean"},"scope":{"type":"object"}},"required":["kind"],"additionalProperties":false}`
	Register(EventType{Name: EventCLILoginApproved, Category: CategoryAuth, Mode: Transactional, Schema: decided})
	Register(EventType{Name: EventCLILoginDenied, Category: CategoryAuth, Mode: Transactional, Schema: decided})
	// poll_refused: a poll of npm's web login from outside the network that started the login, written under the row's lock once
	// per change of the refused address (reason address_binding, R-AUTH-034); and the exchange of a Terraform login's code with a
	// verifier or a redirect its authorization request did not name, which ends the login and so is written once (reason
	// code_verifier, R-AUTH-036, Q-AUTH-689).
	Register(EventType{
		Name: EventCLILoginPollRefused, Category: CategoryAuth, Mode: Transactional,
		Schema: `{"type":"object","properties":{"refusedAddress":{"type":"string"},"requestedAddress":{"type":"string"},` +
			`"refusedPolls":{"type":"integer"},"registry":{"type":"string"}},"required":["refusedAddress"],"additionalProperties":false}`,
	})
}
