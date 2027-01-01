package audit

// The event types of signatures on artifacts (signatures.md R-SIG-039; the journal flags are Q-SIG-42's). What narrows trust after a
// restore point is journaled, so that a restore re-applies it (R-SIG-041): an anchor removed, a change of an anchor that does more than
// add, a block, the switch for project Owners turned off, and a refresh or an upgrade that took something from the public trust roots. An
// anchor added after the restore point is lost, which narrows, save for a timestamping authority: signers are then judged at the time of
// receipt again until it is added again. What an upgrade does to a shipped anchor is not journaled: the release is applied after every
// restore (Q-SIG-109500).
//
// The actor of the job's, the task's and the upgrade's events is system:signatures; of the anchors of the Helm values system:configuration.
const (
	// EventSignatureInvalid: a check made a signature invalid (R-SIG-006), once per signature.
	EventSignatureInvalid = "signature.invalid"
	// EventSignatureAnchorCreated: an anchor of any scope was created (R-SIG-015, R-SIG-018). narrows is true for a timestamping authority
	// that is on: the Bastion's feed reads it.
	EventSignatureAnchorCreated = "signature.anchor.created"
	// EventSignatureAnchorUpdated: an anchor changed. Journaled unless the change only adds (switched on, material added, a restriction
	// loosened, a title or a note): the replay cuts the anchor to what it and the state after the change both hold. narrows is true when the
	// anchor was on and the change did not only add, or brought a timestamping authority into force: the Bastion's feed reads it.
	EventSignatureAnchorUpdated = "signature.anchor.updated"
	// EventSignatureAnchorRemoved: an anchor was removed. Journaled, save for a shipped anchor a release dropped: the replay removes it
	// again.
	EventSignatureAnchorRemoved = "signature.anchor.removed"
	// EventSignatureSettingsChanged: the switch for project Owners changed (R-SIG-019). Journaled when it was switched off: the replay
	// switches it off again; switching it on widens.
	EventSignatureSettingsChanged = "signature.settings.changed"
	// EventSignatureSignerBlocked: a block was added (R-SIG-020). Journaled: the replay blocks the signer again.
	EventSignatureSignerBlocked = "signature.signer.blocked"
	// EventSignatureSignerUnblocked: a block was lifted; it widens and is not journaled.
	EventSignatureSignerUnblocked = "signature.signer.unblocked"
	// EventSignatureTrustRootUpdated: the task signature-trust-root or an upgrade stored a newer public Sigstore root (R-SIG-017); source
	// says which. letGo names the versions that no longer held it back.
	EventSignatureTrustRootUpdated = "signature.trust_root.updated"
	// EventSignatureTrustRootFailed: a run of the task failed, at most once a day.
	EventSignatureTrustRootFailed = "signature.trust_root.failed"
	// EventSignatureDownloadRefused: a repository's gate refused a download (stage 3, R-SIG-075), or answered it pending after the wait,
	// at most once a minute per repository, path and client address on each replica.
	EventSignatureDownloadRefused = "signature.download_refused"
	// EventSignatureDownloadByWriter: a repository's gate served a download without an accepted signature only because the caller may
	// write to the repository and reads to sign (Q-SIG-211, Q-SIG-240), at most once a minute per repository, path, caller and client
	// address on each replica; outcome warning, with the reason a reader would have been refused for.
	EventSignatureDownloadByWriter = "signature.download_by_writer"
	// EventSignatureReleaseGranted: a holder of the triage right released an artifact for one repository's gate (stage 3, R-SIG-070). It
	// widens and is not journaled: a release granted after a restore point is lost.
	EventSignatureReleaseGranted = "signature.release.granted"
	// EventSignatureReleaseWithdrawn: a release was withdrawn. Journaled: the replay withdraws it again, and the Bastions drop the
	// repository's answers (R-SIG-075).
	EventSignatureReleaseWithdrawn = "signature.release.withdrawn"
	// EventSignatureAttestationRefused: an upload was refused for a publisher's attestation that failed its check while the upload
	// waited (R-SIG-081, R-SIG-083), once per refused upload, naming the first attestation that failed.
	EventSignatureAttestationRefused = "signature.attestation_refused"
)

func init() {
	fingerprints := `"fingerprints":{"type":"array","maxItems":64,"items":{"type":"object"}}`
	scope := `"scope":{"type":"string","enum":["shipped","configuration","installation","project"]}`
	anchorState := `{"type":"object","properties":{"title":{"type":"string"},"enabled":{"type":"boolean"},"note":{"type":"string"},` +
		fingerprints + `,"suspendedAt":{"type":"string"},` +
		`"use":{"type":"string","enum":["codeSigning","timestamping"]},` +
		`"subject":{"type":"object","maxProperties":4,"additionalProperties":{"type":"string","maxLength":256}},` +
		`"subjectAltNames":{"type":"array","maxItems":16,"items":{"type":"string","maxLength":512}},` +
		`"keyIds":{"type":"array","maxItems":256,"items":{"type":"string","maxLength":16}}},"required":["title","enabled"],"additionalProperties":false}`
	Register(EventType{
		Name: EventSignatureInvalid, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{"object":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"subject":{"type":"string","pattern":"^[0-9a-f]{64}$"},"subjectName":{"type":"string"},"scheme":{"type":"string"},` +
			`"role":{"type":"string"},"reason":{"type":"string"},"signer":{"type":"object"},` +
			`"repositories":{"type":"array","maxItems":100,"items":{"type":"string"}},"repositoryCount":{"type":"integer"}},` +
			`"required":["object","subject","scheme","role","reason","repositories","repositoryCount"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureAnchorCreated, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"id":{"type":"integer"},` + scope + `,"project":{"type":"string"},` +
			`"kind":{"type":"string","enum":["ca","openpgp","public-key","sigstore"]},"title":{"type":"string"},` + fingerprints + `,` +
			`"narrows":{"type":"boolean"}},"required":["id","scope","kind","title","fingerprints","narrows"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureAnchorUpdated, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{"id":{"type":"integer"},"before":` + anchorState + `,"after":` + anchorState + `,` +
			`"narrows":{"type":"boolean"}},"required":["id","before","after","narrows"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureAnchorRemoved, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{"id":{"type":"integer"},` + scope + `,"project":{"type":"string"},` + fingerprints + `},` +
			`"required":["id","scope","fingerprints"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureSettingsChanged, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{` +
			`"before":{"type":"object","properties":{"projectAnchors":{"type":"boolean"}},"required":["projectAnchors"],"additionalProperties":false},` +
			`"after":{"type":"object","properties":{"projectAnchors":{"type":"boolean"}},"required":["projectAnchors"],"additionalProperties":false}},` +
			`"required":["before","after"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureSignerBlocked, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{"id":{"type":"integer"},` +
			`"kind":{"type":"string","enum":["fingerprint","serial","keyid","identity"]},"value":{"type":"string"},` +
			`"issuer":{"type":"string"},"reason":{"type":"string"}},` +
			`"required":["id","kind","value","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureSignerUnblocked, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"id":{"type":"integer"},` +
			`"kind":{"type":"string","enum":["fingerprint","serial","keyid","identity"]},"value":{"type":"string"},"issuer":{"type":"string"}},` +
			`"required":["id","kind","value"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureTrustRootUpdated, Category: CategorySystem, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{"source":{"type":"string","enum":["refreshed","release"]},"tufVersion":{"type":"integer"},` +
			`"targets":{"type":"array","maxItems":8,"items":{"type":"string"}},` +
			`"letGo":{"type":"array","maxItems":6,"items":{"type":"object","properties":{"role":{"type":"string"},"version":{"type":"integer"}},` +
			`"required":["role","version"],"additionalProperties":false}},` +
			`"narrowed":{"type":"array","maxItems":2,"items":{"type":"string"}}},` +
			`"required":["source","tufVersion","targets"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureDownloadRefused, Category: CategoryContent, Mode: Async,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"path":{"type":"string"},` +
			`"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"reason":{"type":"string","enum":["missing","untrusted","not_chosen","invalid","blocked","not_checked","pending"]}},` +
			`"required":["repository","path","sha256","reason"],"additionalProperties":false}`,
	})
	gateReason := `{"type":"string","enum":["missing","untrusted","not_chosen","invalid","blocked","not_checked","pending"]}`
	Register(EventType{
		Name: EventSignatureDownloadByWriter, Category: CategoryContent, Mode: Async,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"path":{"type":"string"},"artifact":{"type":"string"},` +
			`"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},"reason":` + gateReason + `},` +
			`"required":["repository","path","artifact","sha256","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureReleaseGranted, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			`"refusedReason":` + gateReason + `,"reason":{"type":"string"}},` +
			`"required":["repository","sha256","refusedReason","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureReleaseWithdrawn, Category: CategoryContent, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"sha256":{"type":"string","pattern":"^[0-9a-f]{64}$"},` +
			// cause and block name the block of a signer that withdrew the release.
			`"reason":{"type":"string"},"cause":{"type":"string","enum":["signature.signer.blocked"]},"block":{"type":"string"}},` +
			`"required":["repository","sha256","reason"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureAttestationRefused, Category: CategoryContent, Mode: Async,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"path":{"type":"string"},` +
			`"attestation":{"type":"integer","minimum":1},"reason":{"type":"string"},"publisher":{"type":"object"},` +
			`"identity":{"type":"string"}},"required":["repository","path","attestation","reason","identity"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventSignatureTrustRootFailed, Category: CategorySystem, Mode: Async,
		Schema: `{"type":"object","properties":{"code":{"type":"string"},"detail":{"type":"string"}},` +
			`"required":["code","detail"],"additionalProperties":false}`,
	})
}
