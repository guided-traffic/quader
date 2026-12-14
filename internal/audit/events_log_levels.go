package audit

// The event of the temporary log-level override (R-OPS-012), written as the acting instance administrator in the transaction that
// stores or removes the override, not a webhook hook:
//
//   - system.log_levels_changed: an override was set (levels, the level of each named component; expires_at, when every replica
//     reverts it) or cleared (levels empty, expires_at null). Clearing an override that is not in force writes none.

// EventLogLevelsChanged is the name of the override's event, for the producer.
const EventLogLevelsChanged = "system.log_levels_changed"

func init() {
	Register(EventType{
		Name: EventLogLevelsChanged, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"levels":{"type":"object","maxProperties":128,"additionalProperties":{"enum":["debug","info","warn","error"]}},` +
			`"expires_at":{"type":["string","null"],"format":"date-time"}},` +
			`"required":["levels","expires_at"],"additionalProperties":false}`,
	})
}
