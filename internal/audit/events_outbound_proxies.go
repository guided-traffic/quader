package audit

// The event types of the named outbound proxies (repositories-and-proxy.md R-REPO-037, R-OPS-016):
//
//   - outbound_proxy.created, outbound_proxy.deleted: an administrator created or deleted a proxy; the data name it.
//   - outbound_proxy.updated: an administrator changed a proxy; the data name it and the members the change wrote (proxyUrl,
//     username, password, bypassHosts, defaultScopes), never a value of the password.
//
// None carries a journal entry: a proxy grants no access.
const (
	EventOutboundProxyCreated = "outbound_proxy.created"
	EventOutboundProxyUpdated = "outbound_proxy.updated"
	EventOutboundProxyDeleted = "outbound_proxy.deleted"
	outboundProxySchema       = `{"type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`
)

func init() {
	Register(EventType{Name: EventOutboundProxyCreated, Category: CategoryConfig, Mode: Transactional, Schema: outboundProxySchema})
	Register(EventType{
		Name: EventOutboundProxyUpdated, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"name":{"type":"string"},"changes":{"type":"array","maxItems":5,"items":{"type":"string",` +
			`"enum":["proxyUrl","username","password","bypassHosts","defaultScopes"]}}},"required":["name","changes"],"additionalProperties":false}`,
	})
	Register(EventType{Name: EventOutboundProxyDeleted, Category: CategoryConfig, Mode: Transactional, Schema: outboundProxySchema})
}
