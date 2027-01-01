package audit

import "fmt"

// The repository events (R-OPS-016, R-REPO-009 to R-REPO-013). They are
// transactional: the producer records them in the transaction of the change. An
// authorization setting that narrows access is journaled by the authorization
// area's own authz.settings.changed event in the same transaction (R-AUTHZ-031).
// Two repository events end all access to a repository and carry the revocation
// flag themselves (Q-AUTHZ-238, Q-AUTHZ-239): repository.disabled, which an
// update records next to repository.updated when it sets disabled, and
// repository.deleted. Their entry is the repository's ID and qualified name; the
// replay disables the repository.

// repositoryEventSchema is the data of the three types. changes lists the
// top-level members of the document that the write changed (key, class and format
// on a create); phase tells the two events of a deletion apart; project is the key of
// the repository's project, absent for a repository of none (R-AUTHZ-026). block and
// weakened mark a write that may lift download blocks (Q-VULN-69). reason, bulkId and
// accountRemoved are those of a write of the product in the project upstream
// (R-REPO-067, R-REPO-068, Q-API-361); account is where the account of a well-known
// repository comes from after quader migrate applied repositories.upstream_accounts
// (R-REPO-077), never a value. membersAdded are the qualified names of the repositories
// an update added to a virtual repository, and anotherAddress is true when an update gave a
// remote another upstream address (bastion.md R-BAS-015). upstream is the server of that change, from and to, and the
// server of a created remote, to alone: the scheme, the host and the port. An address's path may hold a secret, so the
// event does not hold it; pathChanged is true where the path alone differs.
const repositoryEventSchema = `{
  "type": "object",
  "properties": {
    "class": {"type": "string", "enum": ["local", "remote", "virtual"]},
    "format": {"type": "string"},
    "changes": {"type": "array", "maxItems": 1000, "items": {"type": "string"}},
    "phase": {"type": "string", "enum": ["started", "completed"]},
    "project": {"type": "string"},
    "block": {"type": "string", "enum": ["lifted"]},
    "weakened": {"type": "array", "maxItems": 16, "items": {"type": "string"}},
    "reason": {"type": "string"},
    "bulkId": {"type": "string"},
    "accountRemoved": {"type": "boolean"},
    "membersAdded": {"type": "array", "maxItems": 1000, "items": {"type": "string"}},
    "anotherAddress": {"type": "boolean"},
    "upstream": {
      "type": "object",
      "properties": {
        "from": {"type": "string"},
        "to": {"type": "string"},
        "pathChanged": {"type": "boolean"}
      },
      "required": ["to"],
      "additionalProperties": false
    },
    "account": {
      "type": "object",
      "properties": {
        "source": {"type": "string", "enum": ["configuration"]},
        "authMode": {"type": "string", "enum": ["none", "basic", "bearer"]}
      },
      "required": ["source", "authMode"],
      "additionalProperties": false
    }
  },
  "required": ["class", "format", "changes"],
  "additionalProperties": false
}`

// >>> M2 virtual

// claimsEventSchema is the data of repository.claims_changed (R-REPO-023): who
// changed the claims of a repository and how. source is "manual" for a claims
// write of the API and "auto" for the claim a first publish created. added lists
// the claims that were created or whose scope changed, removed the patterns that
// went; claimsVersion is the revision the change produced; reservations, present
// when the write changed one (R-AUTHZ-018 rule 1), the claims that became and
// stopped being reservations and the owners added and removed, by pattern. A
// change that one event would not hold is recorded as several of one
// claimsVersion, each with its place in part and their number in parts
// (Q-REPO-5220). The event is journaled (R-REPO-061, Q-REPO-250): its entry
// carries the created and widened claims, the created reservations and the owners
// removed from reservations.
const claimsEventSchema = `{
  "type": "object",
  "properties": {
    "source": {"type": "string", "enum": ["manual", "auto"]},
    "added": {
      "type": "array", "maxItems": 1000,
      "items": {
        "type": "object",
        "properties": {
          "pattern": {"type": "string"},
          "scope": {"type": "string", "enum": ["members", "global"]}
        },
        "required": ["pattern", "scope"],
        "additionalProperties": false
      }
    },
    "removed": {"type": "array", "maxItems": 1000, "items": {"type": "string"}},
    "claimsVersion": {"type": "integer"},
    "part": {"type": "integer"},
    "parts": {"type": "integer"},
    "reservations": {
      "type": "object",
      "properties": {
        "reserved": {"type": "array", "maxItems": 1000, "items": {"type": "string"}},
        "unreserved": {"type": "array", "maxItems": 1000, "items": {"type": "string"}},
        "ownersAdded": {"type": "array", "maxItems": 1000, "items": {"$ref": "#/$defs/owners"}},
        "ownersRemoved": {"type": "array", "maxItems": 1000, "items": {"$ref": "#/$defs/owners"}}
      },
      "required": ["reserved", "unreserved", "ownersAdded", "ownersRemoved"],
      "additionalProperties": false
    }
  },
  "$defs": {
    "owners": {
      "type": "object",
      "properties": {
        "pattern": {"type": "string"},
        "owners": {"type": "array", "maxItems": 100, "items": {"type": "string"}}
      },
      "required": ["pattern", "owners"],
      "additionalProperties": false
    }
  },
  "required": ["source", "added", "removed", "claimsVersion"],
  "additionalProperties": false
}`

// <<< M2 virtual

// EventRepositoryDisabled is an update that set disabled on a repository
// (R-REPO-004): the repository takes no part in resolution, download or deploy
// any more, so the event is journaled (R-AUTHZ-031, Q-AUTHZ-238). reason and bulkId say what switched it off where no person set the
// field; listedBy names the first virtual repositories that list a well-known one, listedByCount counts all (Q-REPO-383).
const EventRepositoryDisabled = "repository.disabled"

// EventRepositoryNarrowed is an update that narrowed what a repository serves (R-REPO-061, Q-REPO-245): fewer include
// patterns, more exclude patterns, a virtual member taken out, a pin rule, auto claim or stronger vulnerabilities member, an upstream key
// taken out, a setting of the upstream, of uploads or of the format tightened.
// An update records it next to repository.updated, in the same transaction, and only when it narrows. Its journal entry
// carries the parts that narrowed; the details name them in parts.
const EventRepositoryNarrowed = "repository.narrowed"

// EventRepositoryAvatarSet and EventRepositoryAvatarRemoved are a change of a repository's icon (R-API-055). It is no new configuration
// version and changes no access, so it is no repository.updated and is not journaled.
const (
	EventRepositoryAvatarSet     = "repository.avatar_set"
	EventRepositoryAvatarRemoved = "repository.avatar_removed"
)

func init() {
	icon := `{"type":"object","properties":{"project":{"type":"string"},"sha256":{"type":"string"},"size":{"type":"integer"}%s},` +
		`"required":["project","sha256","size"%s],"additionalProperties":false}`
	Register(EventType{Name: EventRepositoryAvatarSet, Category: CategoryRepository, Mode: Transactional, Schema: fmt.Sprintf(icon, ","+avatarChange, `,"change"`)})
	Register(EventType{Name: EventRepositoryAvatarRemoved, Category: CategoryRepository, Mode: Transactional, Schema: fmt.Sprintf(icon, "", "")})
	for name, journal := range map[string]Journal{
		"repository.created": NoJournal, "repository.updated": NoJournal, "repository.deleted": JournalRevocation,
	} {
		Register(EventType{
			Name:     name,
			Category: CategoryRepository,
			Mode:     Transactional,
			Journal:  journal,
			Schema:   repositoryEventSchema,
		})
	}
	Register(EventType{
		Name: EventRepositoryDisabled, Category: CategoryRepository, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{"class":{"type":"string","enum":["local","remote","virtual"]},` +
			`"format":{"type":"string"},"project":{"type":"string"},"reason":{"type":"string"},"bulkId":{"type":"string"},` +
			`"listedBy":{"type":"array","maxItems":100,"items":{"type":"string"}},"listedByCount":{"type":"integer"}},` +
			`"required":["class","format"],"additionalProperties":false}`,
	})
	Register(EventType{
		Name: EventRepositoryNarrowed, Category: CategoryRepository, Mode: Transactional, Journal: JournalRevocation,
		Schema: `{"type":"object","properties":{"class":{"type":"string","enum":["local","remote","virtual"]},` +
			`"format":{"type":"string"},"project":{"type":"string"},` +
			`"parts":{"type":"array","maxItems":32,"items":{"type":"string"}}},` +
			`"required":["class","format","parts"],"additionalProperties":false}`,
	})
	// >>> M2 virtual
	Register(EventType{
		Name:     "repository.claims_changed",
		Category: CategoryRepository,
		Mode:     Transactional,
		Journal:  JournalRevocation,
		Schema:   claimsEventSchema,
	})
	// <<< M2 virtual
}

// >>> M2 proxy

// EventRepositoryCacheInvalidated is the cache invalidation of a remote or virtual
// repository (R-OPS-021, R-REPO-045). path is the invalidated prefix, count the
// metadata entries it covered when the call was made.
const EventRepositoryCacheInvalidated = "repository.cache_invalidated"

func init() {
	Register(EventType{
		Name: EventRepositoryCacheInvalidated, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{"path":{"type":"string"},` +
			`"scope":{"type":"string","enum":["metadata","negative","all"]},` +
			`"count":{"type":"integer","minimum":0}},"required":["path","scope","count"],"additionalProperties":false}`,
	})
}

// EventRepositoryCacheDeleted is a person's request to delete the cache of a disabled remote repository (R-REPO-045, Q-REPO-505):
// files is what the cache held when the job was queued, job the job that removes them. Each removal is recorded as artifact.deleted
// with the person as actor.
const EventRepositoryCacheDeleted = "repository.cache_deleted"

func init() {
	Register(EventType{
		Name: EventRepositoryCacheDeleted, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{"files":{"type":"integer","minimum":0},"bytes":{"type":"integer","minimum":0},` +
			`"job":{"type":"string"}},"required":["files","bytes","job"],"additionalProperties":false}`,
	})
}

// <<< M2 proxy

// >>> M2 npm

// EventRepositoryRemotePackageShadowed is the security event of a name that a local repository
// serves in front of, or beside, another member in a virtual repository (R-REPO-048): a first
// publish made on the strength of manage, or a change the caller confirmed (Q-REPO-502): of a
// configuration, the switch-on of a well-known repository, or a claim removed or narrowed. The
// local repository is the event's repository, package the name, exposure the pairs (virtual,
// remote) that serve it. A confirmed change adds change (the repository whose configuration or
// claims changed, or the well-known repository switched on),
// unchecked (the pairs whose remote member could not be asked) and claimedBy (the pairs (virtual,
// repository) whose claim the local repository's own claim outranks).
const EventRepositoryRemotePackageShadowed = "repository.remote_package_shadowed"

func init() {
	pairs := func(other string) string {
		return `{"type":"array","maxItems":1000,"items":{"type":"object","properties":{` +
			`"virtual":{"type":"string"},"` + other + `":{"type":"string"}},"required":["virtual","` + other + `"],"additionalProperties":false}}`
	}
	Register(EventType{
		Name: EventRepositoryRemotePackageShadowed, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{"package":{"type":"string"},"exposure":` + pairs("remote") +
			`,"change":{"type":"string"},"unchecked":` + pairs("remote") + `,"claimedBy":` + pairs("repository") + `},` +
			`"required":["package","exposure"],"additionalProperties":false}`,
	})
}

// <<< M2 npm

// EventRegistryPresetsChanged is a change of the installation's registry presets (R-REPO-076, R-API-084): the list before and after,
// each preset with its format, display name, URL and further hosts. A preset holds no credential, so nothing in it is secret. It
// decides only the buttons of the form of a new remote repository and no access, so it is not journaled.
const EventRegistryPresetsChanged = "settings.registry_presets.changed"

func init() {
	preset := `{"type":"object","properties":{"format":{"type":"string"},"displayName":{"type":"string"},"url":{"type":"string"},` +
		`"extraHosts":{"type":"array","maxItems":20,"items":{"type":"object","properties":{"pattern":{"type":"string"},` +
		`"sendCredentials":{"type":"boolean"}}}}}}`
	list := `{"type":"array","maxItems":1000,"items":` + preset + `}`
	Register(EventType{
		Name: EventRegistryPresetsChanged, Category: CategoryConfig, Mode: Transactional,
		Schema: `{"type":"object","properties":{"before":` + list + `,"after":` + list + `},"required":["before","after"],"additionalProperties":false}`,
	})
}

// EventRepositoryUpstreamTermsAccepted is a person's confirmation of the terms a provider attaches to an upstream, made by a write that
// lets a remote use it: a switch-on, a create, or a change of its URL onto the provider's host (repositories-and-proxy.md R-REPO-062,
// Q-REPO-652). preset is the preset the terms come from, version and url the terms', remote the server the repository
// uses: scheme, host and port, never the path. Not journaled: it changes no access.
const EventRepositoryUpstreamTermsAccepted = "repository.upstream_terms.accepted"

func init() {
	Register(EventType{
		Name: EventRepositoryUpstreamTermsAccepted, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{"preset":{"type":"string"},"version":{"type":"string"},"url":{"type":"string"},` +
			`"remote":{"type":"string"}},"required":["preset","version","url","remote"],"additionalProperties":false}`,
	})
}

// EventRepositoryUpstreamAccountCredentialChanged is the first read, by any replica, of a value of a declared account's file
// (repositories-and-proxy.md R-REPO-077, Q-REPO-495): written in the transaction that inserts the value's keyed fingerprint, so a rotation
// is one event however many replicas read it. file is username or password, secretName the Secret the chart mounts it from, replaced
// whether the file had a value before. Never the value or its fingerprint. Not journaled: it changes no access.
const EventRepositoryUpstreamAccountCredentialChanged = "repository.upstream_account.credential_changed"

func init() {
	Register(EventType{
		Name: EventRepositoryUpstreamAccountCredentialChanged, Category: CategoryRepository, Mode: Transactional,
		Schema: `{"type":"object","properties":{"file":{"type":"string","enum":["username","password"]},` +
			`"secretName":{"type":"string"},"replaced":{"type":"boolean"}},` +
			`"required":["file","replaced"],"additionalProperties":false}`,
	})
}
