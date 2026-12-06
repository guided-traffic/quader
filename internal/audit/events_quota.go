package audit

// The event types of the storage quotas (storage.md R-STOR-029, internal/quota):
//
//   - storage.quota.changed: an instance administrator set, changed or removed a project's quota, in the write's transaction; the
//     data name the project and the quota before and after in bytes (null for none). A repository's quota is a member of its
//     document and its change is the repository's own event (repository.updated).
//   - storage.quota.reached: the task quota-watch found a repository or a project at or above its quota, once per transition
//     (actor system:worker, outcome warning); the data name the scope, the quota and the bytes held.
//   - storage.quota.cleared: the task found it below its quota again, or the quota removed, once per transition.
//
// None carries a journal entry: a quota never grants.
const (
	EventStorageQuotaChanged = "storage.quota.changed"
	EventStorageQuotaReached = "storage.quota.reached"
	EventStorageQuotaCleared = "storage.quota.cleared"
)

func init() {
	changed := `{"type":"object","properties":{"project":{"type":"string"},` +
		`"before":{"type":["integer","null"]},"after":{"type":["integer","null"]}},"required":["project"]}`
	Register(EventType{Name: EventStorageQuotaChanged, Category: CategoryConfig, Mode: Transactional, Schema: changed})
	state := `{"type":"object","properties":{"scope":{"type":"string","enum":["repository","project"]},"quota":{"type":"string"},` +
		`"limitBytes":{"type":["integer","null"]},"usedBytes":{"type":"integer"}},"required":["scope","quota","usedBytes"]}`
	Register(EventType{Name: EventStorageQuotaReached, Category: CategorySystem, Mode: Transactional, Schema: state})
	Register(EventType{Name: EventStorageQuotaCleared, Category: CategorySystem, Mode: Transactional, Schema: state})
}
