package audit

// The event of the trash can's settings (storage.md R-STOR-022, Q-STOR-749): storage.trash.changed, an administrator changed the
// trash can's switch or retention (PUT /api/v1/settings/storage), in the write's transaction, only when one of them changed; the data
// hold each before and after. The deletions themselves are artifact.deleted with trashed and the operation (events_files.go).
const EventStorageTrashChanged = "storage.trash.changed"

func init() {
	Register(EventType{
		Name: EventStorageTrashChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"enabled":{"type":"object","properties":{"from":{"type":"boolean"},"to":{"type":"boolean"}},"required":["from","to"]},` +
			`"retentionDays":{"type":"object","properties":{"from":{"type":"integer"},"to":{"type":"integer"}},"required":["from","to"]}},` +
			`"required":["enabled","retentionDays"]}`,
	})
}
