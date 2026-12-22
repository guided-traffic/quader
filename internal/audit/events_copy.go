package audit

// The events of a copy and a move between repositories (storage.md R-STOR-019, operations-and-observability.md R-OPS-037): one per file,
// in the operation's transaction. The event's repository and path are the source's, the filter subject; the data names both ends,
// because a webhook delivery carries the data and not the columns. A move records artifact.moved and no artifact.deleted. Both carry the
// revocation flag with an optional entry: the item store journals the content a copy's overwrite replaced in the target on the file's
// event (storage.md Q-STOR-800), a move's removal of its source beside it on artifact.moved (Q-STOR-801), and the stored file for a format
// that asks for it (architecture.md Q-ARCH-1523).
const (
	EventArtifactCopied = "artifact.copied"
	EventArtifactMoved  = "artifact.moved"
)

// copySchema is the data of both events. shadowCheck is "undetermined" when the unit passed a shadowing check that could not ask a
// remote, on the strength of manage (R-REPO-048, Q-STOR-761).
const copySchema = `{"type":"object","properties":{` +
	`"source":{"type":"object","properties":{"repository":{"type":"string"},"path":{"type":"string"}},"required":["repository","path"],"additionalProperties":false},` +
	`"target":{"type":"object","properties":{"repository":{"type":"string"},"path":{"type":"string"}},"required":["repository","path"],"additionalProperties":false},` +
	`"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},"size":{"type":"integer","minimum":0},` +
	`"shadowCheck":{"type":"string","enum":["undetermined"]}},` +
	`"required":["source","target","sha256","size"],"additionalProperties":false}`

func init() {
	for _, name := range []string{EventArtifactCopied, EventArtifactMoved} {
		Register(EventType{
			Name: name, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation, Entry: EntryOptional,
			Schema: copySchema,
		})
	}
}
