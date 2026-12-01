package audit

// The events of the links to one stored file (storage.md R-STOR-112). Both are transactional: the producer records them in the
// transaction that writes the link's row. file.link.revoked carries the journal flag with a required entry, so that a restore revokes
// again what was revoked after its point in time (R-HA-054) and a Bastion's feed drops the links at once (bastion.md R-BAS-015: a token
// entry per link). It is written by a publisher's revoke (reason revoked) and by the delete of the file (reason file_deleted, written in
// the removing transaction once for the links of the removed files). The resource is the link by its ID; no event names the secret.
const (
	EventFileLinkCreated = "file.link.created"
	EventFileLinkRevoked = "file.link.revoked"
)

func init() {
	Register(EventType{
		Name: EventFileLinkCreated, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"linkId":{"type":"string"},"hint":{"type":"string","pattern":"^qdr_lnk_[0-9A-Za-z]{4}$"},"path":{"type":"string"}},` +
			`"required":["linkId","hint","path"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventFileLinkRevoked, Category: CategoryContent, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"linkIds":{"type":"array","minItems":1,"maxItems":1000,"items":{"type":"string"}},` +
			`"reason":{"type":"string","enum":["revoked","file_deleted"]},"path":{"type":"string"}},` +
			`"required":["linkIds","reason"],"additionalProperties":false}`,
	})
}
