package audit

// The events of the Bastion interface that the main installation writes itself (R-BAS-010, R-BAS-016, R-BAS-138): the
// change of what a Bastion replica reports about itself, the count of download events a Bastion lost, a deployment
// that joined a registration, and the signs of a registration (R-BAS-9350). The first two are asynchronous: they record access to the interface and never gate a change.
// The join is transactional, written with the contact that caused it, since the feed maps it to a settings entry that makes
// every Bastion handshake again for the new count. The events of the registration lifecycle (bastion.created and the like)
// belong to the registration service (R-BAS-004). The actor is the Bastion registration (kind bastion) with the Bastion token
// that authenticated the call.

// Names of the interface events, for the producers.
const (
	EventBastionContact            = "bastion.contact"
	EventBastionDownloadsDropped   = "bastion.downloads.dropped"
	EventBastionDeploymentsChanged = "bastion.deployments.changed"
	EventBastionSignOpened         = "bastion.sign.opened"
	EventBastionSignContinued      = "bastion.sign.continued"
	EventBastionSignClosed         = "bastion.sign.closed"
)

func init() {
	// A replica reported for the first time, or one of its reported values changed: the release from its
	// User-Agent, the interface version, the base URL the main installation derived for it and the client
	// address it came from (the source of the event holds the same address). edgeLimit is the
	// limit per address of the ingress in front of it and catalogueKept whether it keeps the catalogue, when the
	// replica reported them. No value is a secret.
	Register(EventType{
		Name: EventBastionContact, Category: CategorySystem, Mode: Async,
		Schema: `{"type":"object","properties":{"replica":{"type":"string"},"release":{"type":"string"},` +
			`"interfaceVersion":{"type":"integer"},"responseBaseUrl":{"type":"string"},"clientAddress":{"type":"string"},` +
			`"edgeLimit":{"type":"string"},"catalogueKept":{"type":"boolean"}}}`,
	})
	// A batch of download events told the main installation that events were lost: count in all, of which
	// reported by the Bastion since since (a full buffer, a crash, an ephemeral spool), expired (older than
	// bastions.downloads.max_age on arrival) and invalid (breaking the contract of the event) dropped by the
	// intake. The loss is in the audit trail itself (R-BAS-016).
	Register(EventType{
		Name: EventBastionDownloadsDropped, Category: CategorySystem, Mode: Async,
		Schema: `{"type":"object","properties":{"count":{"type":"integer","minimum":1},"reported":{"type":"integer"},` +
			`"expired":{"type":"integer"},"invalid":{"type":"integer"},"since":{"type":"string"},"replica":{"type":"string"}},"required":["count"]}`,
	})
	// A replica's contact raised its registration's live deployments (R-BAS-138, Q-BAS-540): before and after are the counts,
	// responseBaseUrl the deployment that joined, replica the replica that made the contact. It narrows nothing a Bastion keeps
	// and carries no journal entry.
	Register(EventType{
		Name: EventBastionDeploymentsChanged, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","required":["before","after"],"properties":{"before":{"type":"integer","minimum":0},` +
			`"after":{"type":"integer","minimum":1},"responseBaseUrl":{"type":"string"},"replica":{"type":"string"}}}`,
	})
	// The signs of a registration (R-BAS-9350), each written with the row it is about: what no healthy Bastion does, once
	// when the sign opens, once an hour while it goes on, and once when an administrator acknowledges it or it was quiet for a day.
	// seen and expected hold no path, no package and no credential. No feed entry: a Bastion learns nothing of its signs.
	Register(EventType{
		Name: EventBastionSignOpened, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","required":["rule","kind","seen","expected","replica","address","firstAt"],"properties":{` +
			`"rule":{"type":"string"},"kind":{"enum":["certain","likely","through"]},"seen":{"type":"object"},"expected":{"type":"object"},` +
			`"replica":{"type":"string"},"address":{"type":"string"},"firstAt":{"type":"string"}}}`,
	})
	Register(EventType{
		Name: EventBastionSignContinued, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","required":["rule","count","lastAt"],"properties":{"rule":{"type":"string"},` +
			`"count":{"type":"integer","minimum":1},"lastAt":{"type":"string"}}}`,
	})
	Register(EventType{
		Name: EventBastionSignClosed, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","required":["rule","firstAt","count","reason"],"properties":{"rule":{"type":"string"},"firstAt":{"type":"string"},` +
			`"count":{"type":"integer","minimum":1},"reason":{"enum":["acknowledged","quiet"]}}}`,
	})
}
