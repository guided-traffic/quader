package audit

// The events of the signing keys of a repository whose format signs its index (repositories-and-proxy.md R-REPO-080): one set for every
// format that declares keys, each with the format, the kind and the fingerprint. The promotion and the retirement are journaled
// (R-HA-054): a restore returns the repository's keys to the snapshot, and the replay of these entries only restricts, it withholds a
// restored key and never erases a private key (Q-DEB-22, Q-DEB-31). The custody (internal/repokeys) records each event in the
// transaction of the change. A key the replay withholds writes no event: the replay's output names it (Q-REPO-642).

// Names of the signing-key events, for the custody.
const (
	EventRepoSigningKeyCreated    = "repository.signing_key.created"
	EventRepoSigningKeyPromoted   = "repository.signing_key.promoted"
	EventRepoSigningKeyRetired    = "repository.signing_key.retired"
	EventRepoSigningKeyReinstated = "repository.signing_key.reinstated"
)

const (
	// The fingerprint in the form of its kind: 40 upper-case hexadecimal digits for openpgp; a kind added later names its own form
	// within these bounds.
	keyFpr    = `{"type":"string","pattern":"^[0-9A-Fa-f]{16,128}$"}`
	keyFormat = `"format":{"type":"string","maxLength":32},"kind":{"type":"string","maxLength":32}`
)

func init() {
	// A key was generated or imported: the first key of a new repository (primary) or the next key of a rotation.
	Register(EventType{
		Name: EventRepoSigningKeyCreated, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` + keyFormat + `,"fingerprint":` + keyFpr + `,` +
			`"state":{"type":"string","enum":["primary","next"]},"origin":{"type":"string","enum":["generated","imported"]}},` +
			`"required":["format","kind","fingerprint","state","origin"],"additionalProperties":false}`,
	})
	// The next key became primary and the old primary was retired. A repository that had no primary key (after a restore's replay
	// withheld it) names no old fingerprint.
	Register(EventType{
		Name: EventRepoSigningKeyPromoted, Category: CategoryRepository, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + keyFormat + `,"oldFingerprint":` + keyFpr + `,"newFingerprint":` + keyFpr + `},` +
			`"required":["format","kind","newFingerprint"],"additionalProperties":false}`,
	})
	// A next key was removed, or the retirement of a withheld key was confirmed: its private key is erased.
	Register(EventType{
		Name: EventRepoSigningKeyRetired, Category: CategoryRepository, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + keyFormat + `,"fingerprint":` + keyFpr + `},` +
			`"required":["format","kind","fingerprint"],"additionalProperties":false}`,
	})
	// A withheld key was returned to the repository as primary or next.
	Register(EventType{
		Name: EventRepoSigningKeyReinstated, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` + keyFormat + `,"fingerprint":` + keyFpr + `,` +
			`"state":{"type":"string","enum":["primary","next"]}},` +
			`"required":["format","kind","fingerprint","state"],"additionalProperties":false}`,
	})
}
