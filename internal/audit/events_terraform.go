package audit

// The events of the Terraform format (formats/terraform.md R-TF-008): the creation of a local repository's signing key, recorded in the
// transaction that creates the repository. A publish records package.published (events_nuget.go).

// Names of the Terraform events, for the producers.
const (
	EventTerraformSigningKeyCreated = "terraform.signing_key.created"
)

func init() {
	// A local repository got its signing key (R-TF-008): generated with the repository, RSA 3072 bits. The private key is never part
	// of an event.
	Register(EventType{
		Name: EventTerraformSigningKeyCreated, Category: CategoryRepository, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{"fingerprint":{"type":"string","pattern":"^[0-9A-F]{40}$"},` +
			`"state":{"type":"string","enum":["primary","next"]},"algorithm":{"type":"string","enum":["rsa3072"]}},` +
			`"required":["fingerprint","state","algorithm"],"additionalProperties":false}`,
	})
}
