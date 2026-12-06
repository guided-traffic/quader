package audit

// The event types of item properties and property sets (storage.md R-STOR-020, R-STOR-021, R-STOR-009):
//
//   - artifact.properties_changed: one write of properties, in its transaction, one event per request whatever the number of items it
//     changed (a recursive change of 100,000 items writes one row, Q-STOR-623). The data name the path the request named, whether it
//     went down the subtree, how many items it changed, the keys it set with their values and the keys it removed. A deploy that
//     carries properties to a file whose content did not change writes this event (with deploy true); one that stores the file names
//     its properties in artifact.deployed instead. The data hold at most 1,000 keys with at most 1,000 values each, and each key
//     its first ten values once they pass 256 KiB; truncated says that the event shows less than the change wrote.
//   - property_set.created, property_set.updated, property_set.deleted: an administrator's change of a set; the data name the set.
//   - property_set.repositories_changed: the repositories a set is assigned to changed, through the set or through a repository; the
//     data name the set, the repositories added and removed.
//
// None carries a journal entry: a property grants nothing.
const (
	EventArtifactPropertiesChanged       = "artifact.properties_changed"
	EventPropertySetCreated              = "property_set.created"
	EventPropertySetUpdated              = "property_set.updated"
	EventPropertySetDeleted              = "property_set.deleted"
	EventPropertySetRepositoriesChanged  = "property_set.repositories_changed"
	propertyValuesSchema                 = `{"type":"object","additionalProperties":{"type":"array","maxItems":1000,"items":{"type":"string"}}}`
	propertySetSchema                    = `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`
	propertySetRepositoriesChangedSchema = `{"type":"object","properties":{"name":{"type":"string"},` +
		`"added":{"type":"array","maxItems":1000,"items":{"type":"string"}},"removed":{"type":"array","maxItems":1000,"items":{"type":"string"}}},` +
		`"required":["name","added","removed"]}`
)

func init() {
	Register(EventType{
		Name: EventArtifactPropertiesChanged, Category: CategoryContent, Mode: Transactional, Webhook: true,
		Schema: `{"type":"object","properties":{` +
			`"path":{"type":"string"},"recursive":{"type":"boolean"},"items":{"type":"integer","minimum":0},` +
			`"set":` + propertyValuesSchema + `,"removed":{"type":"array","maxItems":1000,"items":{"type":"string"}},` +
			`"deploy":{"type":"boolean"},"truncated":{"type":"boolean"}},` +
			`"required":["path","recursive","items","set","removed"],"additionalProperties":false}`,
	})
	Register(EventType{Name: EventPropertySetCreated, Category: CategoryConfig, Mode: Transactional, Schema: propertySetSchema})
	Register(EventType{Name: EventPropertySetUpdated, Category: CategoryConfig, Mode: Transactional, Schema: propertySetSchema})
	Register(EventType{Name: EventPropertySetDeleted, Category: CategoryConfig, Mode: Transactional, Schema: propertySetSchema})
	Register(EventType{
		Name: EventPropertySetRepositoriesChanged, Category: CategoryConfig, Mode: Transactional, Schema: propertySetRepositoriesChangedSchema,
	})
}
