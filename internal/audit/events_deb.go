package audit

// The events of the Debian (APT) format (R-DEB-033). Three of them are journaled (R-HA-054, R-DEB-032, Q-DEB-22, Q-DEB-34): the
// deletion of a package file and the removal of a file's coordinates, whose replay after a restore only restricts (it withholds a restored
// package and removes restored coordinates, and never deletes content), and a package file's restore from the trash can, which lifts the
// mark its deletion's replay wrote, for the same digest only (storage.md Q-STOR-777). The producers record each event in the transaction
// of the change. The removal of fingerprints from deb.upstreamKeys is a part of repository.narrowed (R-REPO-061, Q-REPO-274); the events
// of the signing keys are the platform's repository.signing_key.* (events_signing_keys.go, R-REPO-080).
//
// deb.upstream_signature_invalid is a security event about a request that stored nothing, so it goes through the asynchronous buffer
// like the other events of the remote engine, at most once per repository, directory and hour (R-DEB-033).

// Names of the Debian events, for the producers.
const (
	EventDebPackageDeleted         = "deb.package.deleted"
	EventDebPackageRestored        = "deb.package.restored"
	EventDebCoordinatesChanged     = "deb.coordinates.changed"
	EventDebCoordinatesRemoved     = "deb.coordinates.removed"
	EventDebReinstate              = "deb.reinstate"
	EventDebUpstreamSignatureError = "deb.upstream_signature_invalid"
)

const (
	debSHA256   = `"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"}`
	debPath     = `"path":{"type":"string","maxLength":4096}`
	debCoordSet = `{"type":"array","maxItems":1000,"items":{"type":"object","properties":{` +
		`"distribution":{"type":"string","maxLength":64},"component":{"type":"string","maxLength":64}},` +
		`"required":["distribution","component"],"additionalProperties":false}}`
)

func init() {
	// A package file of a local repository was removed: by a DELETE of its pool path, a raw delete or a removal without a request.
	Register(EventType{
		Name: EventDebPackageDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + debPath + `,"package":{"type":"string","maxLength":128},` +
			`"version":{"type":"string","maxLength":128},"architecture":{"type":"string","maxLength":32},` + debSHA256 +
			`,"unit":{"type":"string","maxLength":512},"job":{"type":"string","maxLength":64}},` +
			`"required":["path","package","version","architecture","sha256"],"additionalProperties":false}`,
	})
	// A package file came back from the trash can (storage.md R-STOR-023, Q-STOR-777): the trash journaled its deletion, so the restore
	// journals the reversal, and a replay after a backup restore lifts the mark the deletion's entry wrote, for the same digest only.
	Register(EventType{
		Name: EventDebPackageRestored, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + debPath + `,"package":{"type":"string","maxLength":128},` +
			`"version":{"type":"string","maxLength":128},"architecture":{"type":"string","maxLength":32},` + debSHA256 +
			`,"unit":{"type":"string","maxLength":512}},` +
			`"required":["path","package","version","architecture","sha256"],"additionalProperties":false}`,
	})
	// The coordinates of a file were replaced (R-DEB-009); the removal of any is also recorded as deb.coordinates.removed.
	Register(EventType{
		Name: EventDebCoordinatesChanged, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` + debPath + `,"added":` + debCoordSet + `,"removed":` + debCoordSet + `},` +
			`"required":["path","added","removed"],"additionalProperties":false}`,
	})
	// Coordinates were removed from a file: pulling a package out of a suite narrows what clients get, so a restore removes them again.
	Register(EventType{
		Name: EventDebCoordinatesRemoved, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + debPath + `,` + debSHA256 + `,"removed":` + debCoordSet + `},` +
			`"required":["path","sha256","removed"],"additionalProperties":false}`,
	})
	// `quader admin deb reinstate`: a package file the replay withheld is served again. Not journaled: it restores access.
	Register(EventType{
		Name: EventDebReinstate, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{` + debPath + `,` + debSHA256 + `},` +
			`"required":["path","sha256"],"additionalProperties":false}`,
	})
	// A remote's release document failed the verification against deb.upstreamKeys (R-DEB-020).
	Register(EventType{
		Name: EventDebUpstreamSignatureError, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{"dir":{"type":"string","maxLength":512},"reason":{"type":"string","maxLength":128}},` +
			`"required":["dir","reason"],"additionalProperties":false}`,
	})
}
