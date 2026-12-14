package audit

// The event of the installation-wide cache flush (operations-and-observability.md R-OPS-047), written as the acting instance
// administrator in the transaction that writes the flush entry and the negative invalidations, not a webhook hook:
//
//   - system.caches_flushed: inProcess, whether every replica's in-process caches were flushed; negativeRepositories, the number of
//     remote repositories whose cached misses now count as expired (0 when the call left them alone).

// EventCachesFlushed is the name of the flush's event, for the producer.
const EventCachesFlushed = "system.caches_flushed"

func init() {
	Register(EventType{
		Name: EventCachesFlushed, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{"inProcess":{"type":"boolean"},"negativeRepositories":{"type":"integer","minimum":0}},` +
			`"required":["inProcess","negativeRepositories"],"additionalProperties":false}`,
	})
}
