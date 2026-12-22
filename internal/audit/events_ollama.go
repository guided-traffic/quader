package audit

// The event of a model that left its name (formats/ollama.md R-OLL-020). A deletion is journaled by the item store's artifact.deleted, whose
// entry names every file it took (storage.md Q-STOR-792, Q-OLL-77); this one is for the audit log, the webhooks and the Bastion.

// EventOllamaManifestDeleted names the event of a removed manifest of a model or a model list: by a removal of its last tag, of the
// manifest, of a list that was the only one to name it as a child, or by a removal without a request.
const EventOllamaManifestDeleted = "ollama.manifest.deleted"

func init() {
	// name is the model's name, digest the manifest's, deleted the number of items the cascade removed besides the manifest.
	Register(EventType{
		Name: EventOllamaManifestDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":161},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"deleted":{"type":"integer","minimum":0},"unit":{"type":"string","maxLength":512}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
}
