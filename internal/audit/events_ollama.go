package audit

// The events of the Ollama format's deletion and restore (formats/ollama.md R-OLL-020, R-OCI-033 with the format's names). A manifest
// that is deleted may have been malicious, and a restore returns the repository to its snapshot, so the deletion is journaled with an
// entry that names the repository, the model's name and the digest. The replay WITHHOLDS a restored manifest the journal says was
// deleted after the snapshot (it writes the mark in ollama_tombstones and deletes nothing, R-HA-054), and an administrator reinstates it.

// EventOllamaManifestDeleted names the event of a removed manifest of a model or a model list: by a removal of its last tag, of the
// manifest, of a list that was the only one to name it as a child, or by a removal without a request.
const EventOllamaManifestDeleted = "ollama.manifest.deleted"

// EventOllamaManifestRestored names the event of a manifest a person brought back from the trash can (storage.md R-STOR-023,
// R-OLL-020): the trash journaled its deletion, so the restore journals the reversal, and a replay after a backup restore lifts the mark
// the deletion's entry wrote for the same manifest.
const EventOllamaManifestRestored = "ollama.manifest.restored"

// EventOllamaReinstate names the event of `quader admin ollama reinstate`, which puts back a manifest the replay withheld. It is not
// journaled: it restores access rather than removing it.
const EventOllamaReinstate = "ollama.reinstate"

func init() {
	// name is the model's name, digest the manifest's, deleted the number of items the cascade removed besides the manifest.
	Register(EventType{
		Name: EventOllamaManifestDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":161},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"deleted":{"type":"integer","minimum":0},"unit":{"type":"string","maxLength":512}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
	// A manifest of a model came back from the trash can: name is the model's name, digest the manifest's.
	Register(EventType{
		Name: EventOllamaManifestRestored, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":161},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"unit":{"type":"string","maxLength":512}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
	// The administrator put a withheld manifest back: the mark is gone and the model is served again.
	Register(EventType{
		Name: EventOllamaReinstate, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":161},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
}
