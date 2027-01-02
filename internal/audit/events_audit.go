package audit

// The event types of the audit area (R-OPS-016). Names are listed in
// docs/developer/naming-conventions.md.

// AuditExported is the name of the event every export writes.
const AuditExported = "audit.exported"

// AuditRead is the name of the event a read of the trail writes, once per
// principal and query in [ReadWindow] (R-OPS-017, Q-OPS-474).
const AuditRead = "audit.read"

func init() {
	// An export changes no state, but reading the audit trail is itself audited
	// and must not run unrecorded: the handler records the event in a transaction
	// of its own before it sends the first batch (R-OPS-017).
	Register(EventType{
		Name: AuditExported, Category: CategorySystem, Mode: Transactional,
		Schema: `{
  "type": "object",
  "properties": {
    "from": {"type": "string", "format": "date-time"},
    "to": {"type": "string", "format": "date-time"},
    "filters": {"type": "object", "additionalProperties": {"type": "string"}},
    "format": {"type": "string", "enum": ["jsonl", "csv"]},
    "row": {"type": "string"}
  },
  "required": ["format"],
  "oneOf": [{"required": ["from", "to"]}, {"required": ["row"]}]
}`,
	})
	// A read of the list, the rows, one event, one row's events or the timeline, written in the
	// transaction that opens its window and before the answer is sent (reads.go).
	Register(EventType{
		Name: AuditRead, Category: CategorySystem, Mode: Transactional,
		Schema: `{
  "type": "object",
  "properties": {
    "read": {"type": "string", "enum": ["events", "rows", "event", "row", "timeline"]},
    "from": {"type": "string", "format": "date-time"},
    "to": {"type": "string", "format": "date-time"},
    "filters": {"type": "object", "additionalProperties": {"type": "string"}},
    "event": {"type": "string"},
    "row": {"type": "string"}
  },
  "required": ["read"]
}`,
	})
}
