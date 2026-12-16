package audit

// EventAgentSettingsChanged names the event of a change of the assistant's model endpoint (agent.md R-AGENT-001), the instance
// administrator's setting: the data name the members the change wrote (endpointUrl, model, apiKey, docsSearchUrl, limits), never a value
// of the key. A turn of the assistant writes no event (R-AGENT-007). Not journaled: the setting grants no access.
const EventAgentSettingsChanged = "settings.agent.changed"

func init() {
	Register(EventType{
		Name: EventAgentSettingsChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"changes":{"type":"array","minItems":1,"maxItems":5,"items":{"type":"string",` +
			`"enum":["endpointUrl","model","apiKey","docsSearchUrl","limits"]}}},"required":["changes"],"additionalProperties":false}`,
	})
}
