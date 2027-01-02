package audit

// EventSettingsVisibilityChanged is a change of the installation's default visibility level or of its restricted levels (R-API-056).
const EventSettingsVisibilityChanged = "settings.visibility.changed"

// The event types of authorization (R-AUTHZ-029). Names follow the contract of
// docs/developer/m1-contracts.md; the journal flag marks the events that remove
// access or update an access-bearing object, so a restore cannot undo them
// (R-AUTHZ-031, R-OPS-014).
func init() {
	// A refused decision: read, write or management operation. Asynchronous and
	// deduplicated by the audit writer per replica, principal, required_action,
	// repository, path and subject (R-OPS-015, Q-AUTHZ-24): the producer sends every
	// refusal. Reads are written only with authz.audit.reads denied or all.
	Register(EventType{
		Name: "authz.denied", Category: CategoryAuthz, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"reason":{"type":"string"},"status":{"type":"integer"},` +
			`"actions":{"type":"array","maxItems":6,"items":{"type":"string"}},` +
			`"repository":{"type":"string"},"class":{"type":"string"},"format":{"type":"string"},` +
			`"package":{"type":"string"},"path":{"type":"string"},"permission":{"type":"string"},` +
			`"credential":{"type":"string"},"endpoint":{"type":"string"},"replica":{"type":"string"},` +
			`"epoch":{"type":"integer"},"required_action":{"type":"string"},"project":{"type":"string"},` +
			`"sources":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
			`"reservation":{"type":"string"},"spelling":{"type":"string"},"client_cert_serial":{"type":"string"},` +
			`"count":{"type":"integer"},"repeat_of":{"type":"string"}}}`,
	})
	// An allowed read, written only with authz.audit.reads all (Q-AUTHZ-5). It names its unit as an allowed write does, so that the
	// reads of one act are one row of the audit log (operations-and-observability.md R-OPS-056).
	Register(EventType{
		Name: "authz.read.allowed", Category: CategoryAuthz, Mode: Async,
		Schema: `{"type":"object","properties":{` +
			`"reason":{"type":"string"},"status":{"type":"integer"},"actions":{"type":"array","maxItems":6,"items":{"type":"string"}},` +
			`"required_action":{"type":"string"},"repository":{"type":"string"},"class":{"type":"string"},"format":{"type":"string"},` +
			`"package":{"type":"string"},"path":{"type":"string"},"client_cert_serial":{"type":"string"},` +
			`"sources":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
			`"credential":{"type":"string"},"endpoint":{"type":"string"},"replica":{"type":"string"},"epoch":{"type":"integer"},` +
			`"unit":` + longUnit + `}}`,
	})
	// An allowed write or populate, recorded by the writer in the transaction of
	// the change: if the audit row cannot be written the change fails. askedBy and askedById name, of a fill the system made for somebody's
	// act (reason shadow-check), the principal of that act.
	Register(EventType{
		Name: "authz.write.allowed", Category: CategoryAuthz, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"reason":{"type":"string"},"status":{"type":"integer"},"actions":{"type":"array","maxItems":6,"items":{"type":"string"}},` +
			`"required_action":{"type":"string"},"repository":{"type":"string"},"class":{"type":"string"},"format":{"type":"string"},` +
			`"package":{"type":"string"},"path":{"type":"string"},"client_cert_serial":{"type":"string"},` +
			`"sources":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
			`"credential":{"type":"string"},"endpoint":{"type":"string"},"replica":{"type":"string"},"epoch":{"type":"integer"},` +
			`"askedBy":{"type":"string"},"askedById":{"type":"string"},` +
			`"unit":` + longUnit + `}}`,
	})
	// version is the version of the policy the event leaves behind, project its project; as says that a delegated
	// manager changed it.
	policy := `{"type":"object","properties":{"epoch":{"type":"integer"},"version":{"type":"integer"},"project":{"type":"string"},` +
		`"as":{"type":"string","enum":["delegated-manager"]},` +
		`"before":{"type":["object","null"]},"after":{"type":["object","null"]}}}`
	Register(EventType{Name: "authz.policy.created", Category: CategoryAuthz, Mode: Transactional, Schema: policy})
	Register(EventType{Name: "authz.policy.updated", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation, Schema: policy})
	Register(EventType{Name: "authz.policy.deleted", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation, Schema: policy})
	// source and previousSource are set by quader migrate, which applies
	// authz.role_bindings with the actor system:configuration (R-AUTHZ-010,
	// Q-AUTHZ-170): source configuration, and previousSource api for a binding
	// the configuration took over from the API.
	binding := `{"type":"object","properties":{"role":{"type":"string"},"principal":{"type":"string"},"principalId":{"type":"string"},"epoch":{"type":"integer"},` +
		`"source":{"type":"string","enum":["api","configuration"]},"previousSource":{"type":"string","enum":["api","configuration"]}}}`
	Register(EventType{Name: "authz.role.bound", Category: CategoryAuthz, Mode: Transactional, Schema: binding})
	Register(EventType{Name: "authz.role.unbound", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation, Schema: binding})
	// The authorization settings of a repository (cacheFillAction, packageOwnership, hideExistence and the visibility levels
	// artifacts and wiki), written by the repository update next to the repository's own event (R-AUTHZ-031); cause says why:
	// the request itself, the cascade of a project's lowered level, or a move (R-AUTHZ-033, R-AUTHZ-036).
	Register(EventType{
		Name: "authz.settings.changed", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{"repository":{"type":"string"},"repositoryId":{"type":"string"},` +
			`"before":{"type":"object"},"after":{"type":"object"},"epoch":{"type":"integer"},` +
			`"cause":{"type":"string","enum":["request","project","move"]}}}`,
	})
	levels := `{"type":"object","properties":{"defaultLevel":{"type":"string"},"restrictedLevels":{"type":"array","maxItems":3,"items":{"type":"string"}}}}`
	// The installation's default visibility level and the levels restricted to administrators (R-API-056), before and after. A change
	// that lowers the default or restricts a level carries the journal entry, so a restore replays it (R-AUTHZ-036, Q-AUTHZ-9160).
	Register(EventType{
		Name: EventSettingsVisibilityChanged, Category: CategoryConfig, Mode: Transactional, Journal: JournalRevocation, Entry: EntryOptional,
		Schema: `{"type":"object","properties":{"before":` + levels + `,"after":` + levels + `}}`,
	})
	// >>> M2 ownership
	// Package ownership (R-AUTHZ-018, R-AUTHZ-019, R-AUTHZ-029), written in the
	// transaction of the change: the claim of a first publish, an owner added
	// through the API (a pre-assignment included), an owner removed and the
	// release of a name with its last owner. Removing and releasing take access
	// away, so they carry the journal entry of R-AUTHZ-031 (domain, format, name,
	// the owner by ID). claim is the ID stored in package_ownership.claim_event.
	ownership := `{"type":"object","properties":{` +
		`"repository":{"type":"string"},"domain":{"type":"string"},"format":{"type":"string"},` +
		`"package":{"type":"string"},"claim":{"type":"string"},"reason":{"type":"string"},` +
		`"owner":{"type":"string"},"ownerId":{"type":"string"},"reservation":{"type":"string"},"spelling":{"type":"string"},` +
		`"ciIssuerId":{"type":"string"},"ciRepositoryId":{"type":"string"},` +
		`"owners":{"type":"array","maxItems":1000,"items":{"type":"string"}}}}`
	Register(EventType{Name: "authz.ownership.claimed", Category: CategoryAuthz, Mode: Transactional, Schema: ownership})
	Register(EventType{Name: "authz.ownership.added", Category: CategoryAuthz, Mode: Transactional, Schema: ownership})
	Register(EventType{Name: "authz.ownership.removed", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation, Schema: ownership})
	Register(EventType{Name: "authz.ownership.released", Category: CategoryAuthz, Mode: Transactional, Journal: JournalRevocation, Schema: ownership})
	// <<< M2 ownership
}
