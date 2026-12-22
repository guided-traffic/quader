package audit

// The events of the OCI registry (R-OCI-018). A deletion is journaled by the item store's artifact.deleted, whose entry names every file it
// took (storage.md Q-STOR-792, formats/oci.md Q-OCI-358); oci.manifest.deleted records what left the image name, for the audit log, the
// webhooks and the Bastion. It is transactional: the producer records it in the transaction of the deletion.

// EventOCIManifestDeleted names the event, for the producers.
const EventOCIManifestDeleted = "oci.manifest.deleted"

// EventOCISettingsChanged names the event of a change of the installation's retention of untagged manifests (R-OCI-018), the
// administrator's setting. It widens or narrows what a later sweep removes and removes nothing itself, so it is not journaled.
const EventOCISettingsChanged = "oci.settings.changed"

func init() {
	// A manifest of an image name was deleted: by a DELETE of the manifest or of its last tag with the cascade of R-OCI-018, by a
	// raw delete, or by a removal without a request. name is the image name, digest the manifest's, deleted the number of items
	// the cascade removed.
	Register(EventType{
		Name: EventOCIManifestDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` +
			`"name":{"type":"string","maxLength":255},"digest":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},` +
			`"deleted":{"type":"integer","minimum":0},"unit":{"type":"string","maxLength":512},"job":{"type":"string","maxLength":64}},` +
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
}
