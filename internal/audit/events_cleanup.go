package audit

// The event types of the cleanup rules (storage.md R-STOR-037 to R-STOR-042). A repository's rule names its repository; an
// instance-wide rule names no repository and has the subject kind cleanup-rule. The actor is the person, or system:cleanup for what the
// dispatch starts. Every version a run removes is recorded by the item store's and the format's own deletion events, with the actor
// system:cleanup; none of the events here is journaled, because those deletion events are where the format journals its removals.
const (
	// EventCleanupRuleCreated: a cleanup rule was created.
	EventCleanupRuleCreated = "cleanup.rule.created"
	// EventCleanupRuleChanged: a cleanup rule's configuration was replaced.
	EventCleanupRuleChanged = "cleanup.rule.changed"
	// EventCleanupRuleDeleted: a cleanup rule was deleted with its marks and exceptions; its runs stay.
	EventCleanupRuleDeleted = "cleanup.rule.deleted"
	// EventCleanupRulesDisabled: an administrator disabled every enabled rule and stopped every open run at once (R-STOR-041,
	// R-API-043); each stopped run has its own cleanup.run.stopped.
	EventCleanupRulesDisabled = "cleanup.rules.disabled"
	// EventCleanupRunStarted: a run was asked for, by a person or by the rule's schedule; it waits until a slot is free.
	EventCleanupRunStarted = "cleanup.run.started"
	// EventCleanupRunStopped: a person stopped a run, by its own stop or by disable-all.
	EventCleanupRunStopped = "cleanup.run.stopped"
	// EventCleanupRunFinished: a run ended, with its status and counts.
	EventCleanupRunFinished = "cleanup.run.finished"
	// EventCleanupVersionMarked: a run marked versions for a scheduled deletion; one event per run and batch, the versions are the
	// run's items.
	EventCleanupVersionMarked = "cleanup.version.marked"
	// EventCleanupVersionKept: a person kept a marked version: the mark went and the rule never marks it again.
	EventCleanupVersionKept = "cleanup.version.kept"
	// EventCleanupExceptionRemoved: a person removed a kept version's exception from a rule.
	EventCleanupExceptionRemoved = "cleanup.exception.removed"
	// EventCleanupMarksExecuted: a person's button or the time of the marks started the execution of a rule's marks.
	EventCleanupMarksExecuted = "cleanup.marks.executed"
)

func init() {
	key := `"key":{"type":"string","minLength":3,"maxLength":64}`
	scope := `"scope":{"type":"string","enum":["repository","instance"]}`
	rule := `{"type":"object","properties":{` + key + `,` + scope + `,"rule":{"type":"object"},"revision":{"type":"integer","minimum":1}},` +
		`"required":["key","scope"],"additionalProperties":false}`
	for _, n := range []string{EventCleanupRuleCreated, EventCleanupRuleChanged, EventCleanupRuleDeleted} {
		Register(EventType{Name: n, Category: CategoryConfig, Mode: Transactional, Schema: rule})
	}
	Register(EventType{
		Name: EventCleanupRulesDisabled, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"disabled":{"type":"integer","minimum":0},"stopped":{"type":"integer","minimum":0}},` +
			`"required":["disabled","stopped"],"additionalProperties":false}`,
	})
	count := `{"type":"integer","minimum":0}`
	run := `{"type":"object","properties":{` + key + `,` + scope + `,"run":{"type":"string"},` +
		`"kind":{"type":"string","enum":["preview","apply","execute"]},"status":{"type":"string"},"errorCode":{"type":["string","null"]},` +
		`"evaluated":` + count + `,"selected":` + count + `,"marked":` + count + `,"unmarked":` + count + `,"removed":` + count + `,` +
		`"unmatched":` + count + `,"failed":` + count + `,"kept":` + count + `,"bytes":` + count + `,"bytesFreed":` + count + `},` +
		`"required":["key","scope","run","kind"],"additionalProperties":false}`
	for _, n := range []string{EventCleanupRunStarted, EventCleanupRunStopped, EventCleanupRunFinished, EventCleanupMarksExecuted} {
		Register(EventType{Name: n, Category: CategoryContent, Mode: Transactional, Schema: run})
	}
	Register(EventType{
		Name: EventCleanupVersionMarked, Category: CategoryContent, Mode: Transactional,
		Schema: `{"type":"object","properties":{` + key + `,` + scope + `,"run":{"type":"string"},"count":` + count + `},` +
			`"required":["key","scope","run","count"],"additionalProperties":false}`,
	})
	unit := `{"type":"object","properties":{` + key + `,` + scope + `,"package":{"type":"string"},"version":{"type":"string"},` +
		`"path":{"type":"string"},"mark":{"type":"string"},"exception":{"type":"string"}},` +
		`"required":["key","scope"],"additionalProperties":false}`
	for _, n := range []string{EventCleanupVersionKept, EventCleanupExceptionRemoved} {
		Register(EventType{Name: n, Category: CategoryContent, Mode: Transactional, Schema: unit})
	}
}
