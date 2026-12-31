package audit

// The package events of the NuGet format (R-NUGET-028, R-OPS-016). The three types are
// shared by the formats that publish packages: the registry names them by what happened to
// a package version, not by a format, and NuGet is the producer today (npm writes its own
// npm.* events).
//
// Every one is transactional: the producer records it in the transaction of the change
// (R-OPS-015). package.published and package.deleted carry the revocation journal flag with
// an optional entry (R-OPS-014, Q-NUGET-10): the NuGet producer supplies the entry of
// R-NUGET-033 for its local repositories, so a restore's replay can reserve the numbers of
// versions that were published after the snapshot and refuse those of versions deleted since;
// the files follow the platform's journal (Q-NUGET-259). An event written without an entry is
// not journaled and the transaction goes on. package.metadata_changed
// carries the flag the same way: NuGet's unlist, relist, deprecation and its clearing are
// repeated by the replay (R-NUGET-033), and the other formats write no entry.

// Names of the package events, for the producers.
const (
	EventPackagePublished       = "package.published"
	EventPackageDeleted         = "package.deleted"
	EventPackageMetadataChanged = "package.metadata_changed"
)

// The values of the change member of package.metadata_changed: NuGet's unlist and relist (R-NUGET-007), the deprecation of a
// version or a package that NuGet and Ansible Galaxy write (R-API-085, R-NUGET-036, R-ANS-060), and the yank of a version a format
// with a formats.Yanker writes (R-API-085).
const (
	ChangeUnlist      = "unlist"
	ChangeRelist      = "relist"
	ChangeDeprecate   = "deprecate"
	ChangeUndeprecate = "undeprecate"
	ChangeYank        = "yank"
	ChangeUnyank      = "unyank"
)

func init() {
	// A package version was accepted. files lists the stored files the publish wrote, each
	// with its SHA-256 and size; package and version name the version as the format stores
	// it (NuGet: the lower-cased ID and the URL form of the version, R-NUGET-003). copiedFrom
	// names the source repository of a version a copy gave the repository (formats/oci.md
	// R-OCI-059); zipHash, modHash and leftOut are a Go module version's (formats/go.md
	// R-GO-006). Every producer writes it as a Published (published.go).
	Register(EventType{
		Name: EventPackagePublished, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"package":{"type":"string"},"version":{"type":"string"},` +
			`"files":{"type":"array","maxItems":1000,"items":{"type":"object","properties":{` +
			`"path":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},"size":{"type":"integer","minimum":0}},` +
			`"required":["path","sha256","size"],"additionalProperties":false}},` +
			`"claim":{"type":"string"},"shadowCheck":{"type":"string","enum":["undetermined"]},` +
			`"format":{"type":"string","maxLength":32},"unit":{"type":"string","maxLength":512},"copiedFrom":{"type":"string","maxLength":512},` +
			`"zipHash":{"type":"string","pattern":"^h1:"},"modHash":{"type":"string","pattern":"^h1:"},` +
			`"leftOut":{"type":"array","maxItems":1000,"items":{"type":"string"}}},` +
			`"required":["package","version","files"],"additionalProperties":false}`,
	})
	// A package version was removed: a hard delete, a raw delete of its .nupkg or a move out
	// of the repository. The version number is tombstoned in the same transaction.
	Register(EventType{
		Name: EventPackageDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"package":{"type":"string"},"version":{"type":"string"},"unit":{"type":"string","maxLength":512},"job":{"type":"string","maxLength":64}},` +
			`"required":["package","version"],"additionalProperties":false}`,
	})
	// A version was unlisted or relisted (change "unlist" or "relist"), a version or a whole package (an Ansible collection, no
	// version) was deprecated or its deprecation cleared ("deprecate", "undeprecate"), or a version was yanked, its reason changed, or
	// unyanked ("yank", "unyank"): a deprecation carries what the format holds of it, NuGet's reasons and alternate package (by id),
	// pub's and Composer's by name, and the publisher's message, and a yank its reason and the platform a gem's was asked for, each bounded
	// as the operation bounds it (R-API-085). Every format's act carries the entry of internal/formatdata/marks.
	Register(EventType{
		Name: EventPackageMetadataChanged, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"package":{"type":"string"},"version":{"type":"string"},` +
			`"change":{"type":"string","enum":["unlist","relist","deprecate","undeprecate","yank","unyank"]},` +
			`"reasons":{"type":"array","maxItems":3,"items":{"type":"string","enum":["Legacy","CriticalBugs","Other"]}},` +
			`"message":{"type":"string","maxLength":1024},"reason":{"type":"string","maxLength":512},` +
			`"platform":{"type":"string","maxLength":4096},` +
			`"alternatePackage":{"type":"object","properties":{"id":{"type":"string","maxLength":100},"name":{"type":"string","maxLength":214},` +
			`"range":{"type":"string","maxLength":256}},"oneOf":[{"required":["id"]},{"required":["name"]}],"additionalProperties":false}},` +
			`"required":["package","change"],"additionalProperties":false}`,
	})
}
