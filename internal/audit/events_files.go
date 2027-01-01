package audit

// The artifact events of the files transfer (R-OPS-016, R-STOR-005, R-STOR-018, R-STOR-022, R-STOR-023).
// artifact.deployed and artifact.deleted are transactional: the producer records
// them in the transaction of the change, one per file. artifact.deleted and
// artifact.restored carry the revocation flag with an optional entry
// (storage.md Q-STOR-792): the item store journals a person's removal, or a
// person's rule's, of a local repository's files and their restore from the
// trash, the files of a batch riding as the entry of its last event, so a
// backup's replay withholds what was removed after its snapshot and lifts that
// again for what was restored; every other producer writes them without one.
// artifact.deployed carries the flag the same way for a person's overwrite, its
// entry naming the content the overwrite replaced (Q-STOR-800), and for each
// stored file of a format that asks for it (architecture.md Q-ARCH-1523).
// artifact.downloaded is asynchronous and exists only with
// audit.record_downloads (R-OPS-015); the request log holds every download
// regardless.
//
// The repository the event concerns is Event.Repository and its path is
// Event.Path (the columns of the same names); the data below repeats the path,
// because a webhook delivery carries the data and not the columns.

// Names of the artifact events, for the producers. artifact.delete_stopped is asynchronous: the delete job records it when its guard
// stopped it (a refused item, a withdrawn principal or credential), with the subject that asked as the actor (R-STOR-018, Q-STOR-193).
const (
	EventArtifactDeployed      = "artifact.deployed"
	EventArtifactDeleted       = "artifact.deleted"
	EventArtifactDownloaded    = "artifact.downloaded"
	EventArtifactDeleteStopped = "artifact.delete_stopped"
	// EventArtifactRestored is a file a person brought back from the trash can, EventArtifactPurged one a person removed from it for
	// good (storage.md R-STOR-023, Q-STOR-748): one per file, in the transaction of the change, with the deletion it belonged to.
	EventArtifactRestored = "artifact.restored"
	EventArtifactPurged   = "artifact.purged"
)

// longUnit is the schema of a unit that is a folder (items.FolderUnit) or a package of any format with its version: as long as a path,
// repository.MaxPathBytes, which this package cannot import.
const longUnit = `{"type":"string","maxLength":2048}`

func init() {
	Register(EventType{
		Name: EventArtifactDeployed, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"size":{"type":"integer","minimum":0},"overwritten":{"type":"boolean"},` +
			`"package":{"type":"string"},"version":{"type":"string"},"unit":` + longUnit + `,` +
			// The properties the deploy carried (storage.md R-STOR-009), each key with its values; absent for a deploy without any.
			`"properties":{"type":"object","additionalProperties":{"type":"array","maxItems":1000,"items":{"type":"string"}}},` +
			`"propertiesTruncated":{"type":"boolean"}},` +
			`"required":["path","sha256","size","overwritten"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventArtifactDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"size":{"type":"integer","minimum":0},` +
			`"package":{"type":"string"},"version":{"type":"string"},"unit":` + longUnit + `,"job":{"type":"string","maxLength":64},` +
			// trashed and operation are set for a file that went to the trash can (storage.md R-STOR-022, Q-STOR-748): the id of
			// the deletion it went in, which restores and removes it; a permanent removal has neither.
			`"trashed":{"type":"boolean"},"operation":{"type":"string","maxLength":64},` +
			// reason is set for a removal nobody asked for (Q-ARCH-1545): unreferenced is a file no manifest of its name names any more.
			`"reason":{"type":"string","enum":["unreferenced"]}},` +
			`"required":["path","sha256","size"],"additionalProperties":false}`,
	})
	for _, name := range []string{EventArtifactRestored, EventArtifactPurged} {
		t := EventType{
			Name: name, Category: CategoryContent, Mode: Transactional, Webhook: true,
			Schema: `{"type":"object","properties":{` +
				`"path":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
				`"size":{"type":"integer","minimum":0},` +
				`"package":{"type":"string"},"version":{"type":"string"},"unit":` + longUnit + `,"job":{"type":"string","maxLength":64},` +
				`"operation":{"type":"string","maxLength":64}},` +
				`"required":["path","sha256","size","operation"],"additionalProperties":false}`,
		}
		if name == EventArtifactRestored {
			t.Journal, t.Entry = JournalRevocation, EntryOptional
		}
		Register(t)
	}
	Register(EventType{
		Name: EventArtifactDeleteStopped, Category: CategoryContent, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"reason":{"type":"string"},"job":{"type":"string"},"removed":{"type":"integer","minimum":0}},` +
			`"required":["path","reason","job","removed"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventArtifactDownloaded, Category: CategoryContent, Mode: Async,
		// origin, bastion and replica are set for a download a Bastion served from its cache and reported
		// through the interface (R-BAS-016); a download the main installation served has none of them. delivery and linkExpiresAt
		// are set for a download handed to a signed link of the object store (storage.md R-STOR-073, Q-STOR-292); a download handed
		// over to a Bastion has delivery handover, bastion (the registration's name), connection and encrypted besides
		// (storage.md R-STOR-095), and no origin; a blob a mount linked into another repository has delivery mount and no time
		// (formats/oci.md R-OCI-012). size, package, version and unit are written from 2026-11-26 on
		// (operations-and-observability.md R-OPS-054): the item's size, the package and the version the format classifies it in (or
		// the tag its manifest was fetched by), and the unit whose events the audit log shows as one row (R-OPS-055); an item of no
		// package names none of the three, and a format whose unit is a file names no unit.
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"size":{"type":"integer","minimum":0},"package":{"type":"string"},"version":{"type":"string"},"unit":{"type":"string"},` +
			`"origin":{"type":"string","enum":["bastion"]},"bastion":{"type":"string"},"replica":{"type":"string"},` +
			`"delivery":{"type":"string","enum":["link","handover","mount"]},"linkExpiresAt":{"type":"string"},` +
			`"connection":{"type":"string"},"encrypted":{"type":"boolean"}},` +
			`"required":["path","sha256"],"additionalProperties":false}`,
	})
}
