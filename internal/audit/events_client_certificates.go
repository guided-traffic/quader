package audit

// The event types of the named client certificates (repositories-and-proxy.md R-REPO-034, R-OPS-016):
//
//   - client_certificate.created: an administrator stored a certificate; the data name it and the SHA-256 fingerprint of its leaf.
//   - client_certificate.deleted: an administrator deleted a certificate; the data name it.
//
// None carries a journal entry: a certificate grants no access to Quader.
const (
	EventClientCertificateCreated = "client_certificate.created"
	EventClientCertificateDeleted = "client_certificate.deleted"
)

func init() {
	Register(EventType{
		Name: EventClientCertificateCreated, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"name":{"type":"string"},"fingerprint":{"type":"string","pattern":"^[0-9a-f]{64}$"}},` +
			`"required":["name","fingerprint"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventClientCertificateDeleted, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`,
	})
}
