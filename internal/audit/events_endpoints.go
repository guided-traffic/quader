package audit

// The endpoint events (R-EP-016, R-EP-020, R-OPS-016): the changes of exposure
// rules. They are transactional: the producer (internal/authz, ExposureService)
// records them in the transaction of the change, after the change log raised the
// epoch, so details.epoch is the epoch of the write. An update and a deletion can
// narrow what an endpoint exposes, so both carry the revocation-journal flag from
// their registration on: a restore re-applies them (R-HA-054) through the handler of
// internal/authz/journal_replay_exposure.go.
//
// endpoint.host_roots.changed (R-EP-006, R-BAS-057, Q-BAS-579): the host_roots of the default endpoint, which bind a host to a
// repository, are configuration. A replica that starts with host_roots other than the ones the database last recorded records the
// new ones and this event in one transaction, with the actor system:configuration and the bindings before and after; the feed maps
// it to a settings entry, so every Bastion asks for the handshake, which names the binding of its host, within one poll. It is not
// journaled: a restore brings back no binding, the configuration holds it.
//
// endpoint.access.changed (R-BAS-012, R-BAS-015): what the configuration says about whom the default endpoint answers. A replica that
// starts with other values than the database last recorded records them (phase start), and one that stops with wider values than the
// recorded ones says so again (phase stop), because the answers it gave until then outlast the first event. The feed maps a narrowing to
// a grants or a settings entry. Its details name token types and the opaque ID of each key of the ring, as the registry tokens it signs
// show it, never a token or a key. Not journaled, for the same reason.

// EventEndpointHostRootsChanged is the name of the change of the default endpoint's host_roots, for the producer.
const EventEndpointHostRootsChanged = "endpoint.host_roots.changed"

// EventEndpointAccessChanged is the name of the change of whom the default endpoint answers, for the producer.
const EventEndpointAccessChanged = "endpoint.access.changed"

// endpointAccessSchema is what decides whom the default endpoint answers (bastionmain.EndpointAccess).
const endpointAccessSchema = `{
  "type": "object",
  "properties": {
    "exposure": {"type": "string", "enum": ["all", "rules"]},
    "cacheFill": {"type": "boolean"},
    "surface": {"type": "array", "maxItems": 2, "items": {"type": "string", "enum": ["files", "packages"]}},
    "tokenTypes": {"type": "array", "maxItems": 16, "items": {"type": "string"}},
    "boundTokensOnly": {"type": "boolean"},
    "anonymous": {"type": "boolean"},
    "basic": {"type": "boolean"},
    "registryTokenSeconds": {"type": "integer"},
    "registryKeys": {"type": "array", "maxItems": 1000, "items": {"type": "string"}}
  },
  "required": ["exposure", "cacheFill", "surface", "tokenTypes", "boundTokensOnly", "anonymous", "basic", "registryTokenSeconds", "registryKeys"],
  "additionalProperties": false
}`

// hostRootsSchema is a set of bindings, host to qualified repository name.
const hostRootsSchema = `{"type":"object","maxProperties":1024,"additionalProperties":{"type":"string"}}`

// exposureStateSchema is the access-bearing state of a rule (R-EP-020).
const exposureStateSchema = `{
  "type": "object",
  "properties": {
    "enabled": {"type": "boolean"},
    "packages": {"$ref": "#/$defs/lists"},
    "paths": {"$ref": "#/$defs/lists"},
    "versions": {
      "type": "object",
      "properties": {
        "include": {"type": "array", "maxItems": 256, "items": {"type": "string"}},
        "exclude": {"type": "array", "maxItems": 256, "items": {"type": "string"}},
        "range": {"type": ["string", "null"]}
      }
    },
    "prereleases": {"type": "boolean"},
    "distTags": {"$ref": "#/$defs/lists"}
  }
}`

// exposureEventSchema is the data of the three types: the rule's endpoint, name
// and repository key, the epoch and revision of the write, the states before and
// after, the members a replacement changed, and the cause of a deletion (api, or
// repository_deleted when the repository's deletion removed the rule).
const exposureEventSchema = `{
  "type": "object",
  "$defs": {
    "lists": {
      "type": "object",
      "properties": {
        "include": {"type": "array", "maxItems": 256, "items": {"type": "string"}},
        "exclude": {"type": "array", "maxItems": 256, "items": {"type": "string"}}
      }
    },
    "state": ` + exposureStateSchema + `
  },
  "properties": {
    "endpoint": {"type": "string"},
    "name": {"type": "string"},
    "repository": {"type": "string"},
    "epoch": {"type": "integer"},
    "revision": {"type": "integer"},
    "before": {"$ref": "#/$defs/state"},
    "after": {"$ref": "#/$defs/state"},
    "changes": {"type": "array", "maxItems": 16, "items": {"type": "string"}},
    "cause": {"type": "string", "enum": ["api", "repository_deleted"]}
  },
  "required": ["endpoint", "name", "repository", "epoch"]
}`

func init() {
	Register(EventType{Name: "endpoint.exposure.created", Category: CategoryAuthz, Mode: Transactional, Schema: exposureEventSchema})
	for _, name := range []string{"endpoint.exposure.updated", "endpoint.exposure.deleted"} {
		Register(EventType{
			Name: name, Category: CategoryAuthz, Mode: Transactional,
			Journal: JournalRevocation, Schema: exposureEventSchema,
		})
	}
	Register(EventType{
		Name: EventEndpointHostRootsChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"endpoint":{"type":"string"},"before":` + hostRootsSchema + `,"after":` + hostRootsSchema +
			`},"required":["endpoint","before","after"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventEndpointAccessChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"endpoint":{"type":"string"},"phase":{"type":"string","enum":["start","stop"]},"before":` +
			endpointAccessSchema + `,"after":` + endpointAccessSchema + `},"required":["endpoint","phase","before","after"],"additionalProperties":false}`,
	})
}
