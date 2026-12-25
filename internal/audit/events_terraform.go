package audit

// The events of the Terraform format (formats/terraform.md R-TF-008, R-TF-021): the creation of a local repository's signing key, recorded
// in the transaction that creates the repository or the next key, and the rotation's promotion and retirement, recorded in the
// transaction of the change. A publish records package.published (events_nuget.go). None is journaled: a restore brings the keys back as
// the backup holds them, and the restore runbook says to repeat a rotation (security/terraform.md, "The signing key").

// Names of the Terraform events, for the producers.
const (
	EventTerraformSigningKeyCreated  = "terraform.signing_key.created"
	EventTerraformSigningKeyPromoted = "terraform.signing_key.promoted"
	EventTerraformSigningKeyRetired  = "terraform.signing_key.retired"
)

const tfFpr = `{"type":"string","pattern":"^[0-9A-F]{40}$"}`

func init() {
	// A local repository got a signing key (R-TF-008, R-TF-021): the primary key generated with the repository, or a next key an
	// administrator generated or imported. The private key is never part of an event.
	Register(EventType{
		Name: EventTerraformSigningKeyCreated, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"fingerprint":` + tfFpr + `,` +
			`"state":{"type":"string","enum":["primary","next"]},"algorithm":{"type":"string","pattern":"^(ecdsa-p(256|384|521)|rsa[0-9]{4,5})$"},` +
			`"origin":{"type":"string","enum":["generated","imported"]}},` +
			`"required":["fingerprint","state","algorithm","origin"],"additionalProperties":false}`,
	})
	// The next key became the primary one; the old primary key, named when there was one, was retired and its private key erased.
	Register(EventType{
		Name: EventTerraformSigningKeyPromoted, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"newFingerprint":` + tfFpr + `,"oldFingerprint":` + tfFpr + `},` +
			`"required":["newFingerprint"],"additionalProperties":false}`,
	})
	// The next key was retired before a promotion: its private key was erased and its signatures deleted.
	Register(EventType{
		Name: EventTerraformSigningKeyRetired, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"fingerprint":` + tfFpr + `},"required":["fingerprint"],"additionalProperties":false}`,
	})
}
