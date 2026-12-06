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
// The capacity guard's (R-STOR-029, internal/quota/capacity.go):
//
//   - storage.capacity.changed: an administrator changed the guard's levels (PUT /api/v1/settings/storage); the data hold each level
//     before and after in percent.
//   - storage.capacity.warning: the task quota-watch found the stored bytes at or above the warning level, coming from below it or from
//     the refusal level, once per transition (actor system:worker, outcome warning).
//   - storage.capacity.limit_reached: the task found them at or above the refusal level, once per transition (outcome warning).
//   - storage.capacity.cleared: the task found them below the warning level again, or no capacity stated any more.
//
// None carries a journal entry: a quota never grants.
const (
	EventStorageQuotaChanged = "storage.quota.changed"
	EventStorageQuotaReached = "storage.quota.reached"
	EventStorageQuotaCleared = "storage.quota.cleared"

	EventStorageCapacityChanged      = "storage.capacity.changed"
	EventStorageCapacityWarning      = "storage.capacity.warning"
	EventStorageCapacityLimitReached = "storage.capacity.limit_reached"
	EventStorageCapacityCleared      = "storage.capacity.cleared"
)

func init() {
	changed := `{"type":"object","properties":{"project":{"type":"string"},` +
		`"before":{"type":["integer","null"]},"after":{"type":["integer","null"]}},"required":["project"]}`
	Register(EventType{Name: EventStorageQuotaChanged, Category: CategoryConfig, Mode: Transactional, Schema: changed})
	state := `{"type":"object","properties":{"scope":{"type":"string","enum":["repository","project"]},"quota":{"type":"string"},` +
		`"limitBytes":{"type":["integer","null"]},"usedBytes":{"type":"integer"}},"required":["scope","quota","usedBytes"]}`
	Register(EventType{Name: EventStorageQuotaReached, Category: CategorySystem, Mode: Transactional, Schema: state})
	Register(EventType{Name: EventStorageQuotaCleared, Category: CategorySystem, Mode: Transactional, Schema: state})
	level := `{"type":"object","properties":{"from":{"type":"integer"},"to":{"type":"integer"}},"required":["from","to"]}`
	Register(EventType{
		Name: EventStorageCapacityChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"warnPercent":` + level + `,"limitPercent":` + level + `},"required":["warnPercent","limitPercent"]}`,
	})
	capacity := `{"type":"object","properties":{"capacityBytes":{"type":"integer"},"usedBytes":{"type":"integer"},` +
		`"levelBytes":{"type":"integer"},"warnPercent":{"type":"integer"},"limitPercent":{"type":"integer"}},"required":["usedBytes"]}`
	for _, name := range []string{EventStorageCapacityWarning, EventStorageCapacityLimitReached, EventStorageCapacityCleared} {
		Register(EventType{Name: name, Category: CategorySystem, Mode: Transactional, Schema: capacity})
	}
}
