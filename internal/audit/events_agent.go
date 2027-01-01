package audit

// EventAgentSettingsChanged names the event of a change of the assistant's model endpoint (agent.md R-AGENT-001), the instance
// administrator's setting: the data name the members the change wrote (endpointUrl, model, apiKey, docsSearchUrl, limits, and access.* for who
// may use the assistant), never a value of the key. A turn of the assistant writes no event (R-AGENT-007). Not journaled: the setting grants no access.
const EventAgentSettingsChanged = "settings.agent.changed"

func init() {
	Register(EventType{
		Name: EventAgentSettingsChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"changes":{"type":"array","minItems":1,"maxItems":9,"items":{"type":"string",` +
			`"enum":["endpointUrl","model","apiKey","docsSearchUrl","limits",` +
			`"access.signedIn","access.anonymous","access.allow","access.deny"]}}},"required":["changes"],"additionalProperties":false}`,
	})
}
