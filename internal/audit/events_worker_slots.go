package audit

// The event of the slots of the workers' long queues (architecture.md R-ARCH-016, Q-HA-583), written as the acting instance
// administrator in the transaction that stores the choice, not a webhook hook:
//
//   - system.worker_slots_changed: the number of jobs a worker runs at once was chosen for some of the queues downloads, mirror, index
//     and contents. from and to are the choices before and after; a queue neither names runs its configured maximum.

// EventWorkerSlotsChanged is the name of the event, for the producer.
const EventWorkerSlotsChanged = "system.worker_slots_changed"

func init() {
	Register(EventType{
		Name: EventWorkerSlotsChanged, Category: CategorySystem, Mode: Transactional,
		Schema: `{"type":"object","properties":{` +
			`"from":{"type":"object","maxProperties":16,"additionalProperties":{"type":"integer","minimum":1}},` +
			`"to":{"type":"object","maxProperties":16,"additionalProperties":{"type":"integer","minimum":1}}},` +
			`"required":["from","to"],"additionalProperties":false}`,
	})
}
