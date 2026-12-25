package audit

// The events of the Debian (APT) format (R-DEB-033). One of them is journaled (R-HA-054, R-DEB-032, Q-DEB-302): a change of a file's
// suites and components, which the platform's journal of files does not know; its replay after a restore sets the coordinates the file had
// after the change. The files themselves, deleted, restored or stored, are the item store's artifact.* events' (storage.md Q-STOR-792).
// The producers record each event in the transaction of the change. The removal of fingerprints from deb.upstreamKeys is a part of
// repository.narrowed (R-REPO-061, Q-REPO-274); the events of the signing keys are the platform's repository.signing_key.*
// (events_signing_keys.go, R-REPO-080).
//
// deb.upstream_signature_invalid is a security event about a request that stored nothing, so it goes through the asynchronous buffer
// like the other events of the remote engine, at most once per repository, directory and hour (R-DEB-033).

// Names of the Debian events, for the producers.
const (
	EventDebPackageDeleted         = "deb.package.deleted"
	EventDebCoordinatesChanged     = "deb.coordinates.changed"
	EventDebUpstreamSignatureError = "deb.upstream_signature_invalid"
)

const (
	debSHA256   = `"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"}`
	debPath     = `"path":{"type":"string","maxLength":2048}` // repository.MaxPathBytes, which this package cannot import
	debCoordSet = `{"type":"array","maxItems":1000,"items":{"type":"object","properties":{` +
		`"distribution":{"type":"string","maxLength":64},"component":{"type":"string","maxLength":64}},` +
		`"required":["distribution","component"],"additionalProperties":false}}`
)

func init() {
	// A package file of a local repository was removed: by a DELETE of its pool path, a raw delete, a move or a removal without a request.
	// Not journaled: the file's own artifact.deleted or artifact.moved carries the entry.
	Register(EventType{
		Name: EventDebPackageDeleted, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` + debPath + `,"package":{"type":"string","maxLength":128},` +
			`"version":{"type":"string","maxLength":128},"architecture":{"type":"string","maxLength":32},` + debSHA256 +
			`,"unit":{"type":"string","maxLength":512},"job":{"type":"string","maxLength":64}},` +
			`"required":["path","package","version","architecture","sha256"],"additionalProperties":false}`,
	})
	// The coordinates of a file changed (R-DEB-009): they were replaced, or an upload or a copy of the bytes stored already added some. The
	// entry names every coordinate the file has after the change.
	Register(EventType{
		Name: EventDebCoordinatesChanged, Category: CategoryContent, Mode: Transactional, Webhook: true, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{` + debPath + `,"added":` + debCoordSet + `,"removed":` + debCoordSet + `},` +
			`"required":["path","added","removed"],"additionalProperties":false}`,
	})
	// A remote's release document failed the verification against deb.upstreamKeys (R-DEB-020).
	Register(EventType{
		Name: EventDebUpstreamSignatureError, Category: CategoryRepository, Mode: Async,
		Schema: `{"type":"object","properties":{"dir":{"type":"string","maxLength":512},"reason":{"type":"string","maxLength":128}},` +
			`"required":["dir","reason"],"additionalProperties":false}`,
	})
}
