package audit

// The event of the OCI registry that the revocation journal copies (R-OCI-018, R-OCI-033, ADR-161). A manifest that is deleted may
// have been malicious, and a restore returns the repository to the snapshot, so the deletion is journaled with an entry that names the
// repository, the image name and the digest. The replay of the work package of the deletion WITHHOLDS a restored manifest the journal
// says was deleted after the snapshot (it writes the mark in oci_tombstones and deletes nothing, R-HA-054) and an administrator
// reinstates it (R-OCI-033, Q-OCI-33). The event is transactional: the producer records it in the transaction of the deletion; a live
// deletion writes no mark.

// EventOCIManifestDeleted names the event, for the producers.
const EventOCIManifestDeleted = "oci.manifest.deleted"

// EventOCIManifestRestored names the event of a manifest a person brought back from the trash can (storage.md R-STOR-023, R-OCI-033):
// the trash journaled its deletion, so the restore journals the reversal, and a replay after a backup restore lifts the mark the
// deletion's entry wrote for the same manifest. Its replay acts only on a manifest the repository stores with exactly the digest.
const EventOCIManifestRestored = "oci.manifest.restored"

// EventOCIReinstate names the event of `quader admin oci reinstate`, which puts back a manifest the replay withheld (R-OCI-033). It is
// not journaled, as npm.reinstate is not: it restores access rather than removing it.
const EventOCIReinstate = "oci.reinstate"

// EventOCISettingsChanged names the event of a change of the installation's retention of untagged manifests (R-OCI-018), the
// administrator's setting. It widens or narrows what a later sweep removes and removes nothing itself, so it is not journaled.
const EventOCISettingsChanged = "oci.settings.changed"

func init() {
	// A manifest of an image name was deleted: by a DELETE of the manifest or of its last tag with the cascade of R-OCI-018, by a
	// raw delete, or by a removal without a request. name is the image name, digest the manifest's, deleted the number of items
	// the cascade removed.
	Register(EventType{
		Name: EventOCIManifestDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":255},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"deleted":{"type":"integer","minimum":0},"unit":{"type":"string","maxLength":512},"job":{"type":"string","maxLength":64}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
	// A manifest of an image name came back from the trash can: name is the image name, digest the manifest's.
	Register(EventType{
		Name: EventOCIManifestRestored, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":255},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"unit":{"type":"string","maxLength":512}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
	// The administrator changed the installation's retention of untagged manifests: the days before and after.
	Register(EventType{
		Name: EventOCISettingsChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"untaggedManifestRetentionDays":{"type":"object","properties":{"from":{"type":"integer"},"to":{"type":"integer"}},` +
			`"required":["from","to"],"additionalProperties":false}},` +
			`"required":["untaggedManifestRetentionDays"],"additionalProperties":false}`,
	})
	// The administrator put a withheld manifest back: the mark is gone and the manifest is served again.
	Register(EventType{
		Name: EventOCIReinstate, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":255},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"}},` +
			`"required":["name","digest"],"additionalProperties":false}`,
	})
}
