package audit

import (
	"fmt"
	"regexp"
	"sort"
	"sync"
)

// Category groups event types (R-OPS-014).
type Category string

// The categories of R-OPS-014.
const (
	CategoryAuth       Category = "auth"
	CategoryToken      Category = "token"
	CategoryIdentity   Category = "identity"
	CategoryAuthz      Category = "authz"
	CategoryRepository Category = "repository"
	CategoryContent    Category = "content"
	CategorySystem     Category = "system"
	CategoryConfig     Category = "config"
	CategoryWebhook    Category = "webhook"
)

// Categories lists the categories of R-OPS-014, for the filter of the query API.
func Categories() []Category {
	return []Category{
		CategoryAuth, CategoryToken, CategoryIdentity, CategoryAuthz, CategoryRepository,
		CategoryContent, CategorySystem, CategoryConfig, CategoryWebhook,
	}
}

// Mode is how an event is written (R-OPS-015).
type Mode string

// The audit modes.
const (
	// Transactional events record state changes and are inserted in the
	// transaction of the change.
	Transactional Mode = "transactional"
	// Async events record access and go through the bounded buffer.
	Async Mode = "async"
	// None events are not stored as audit rows.
	None Mode = "none"
)

// Journal is the journal flag of an event type (R-OPS-014).
type Journal string

// The journal values.
const (
	// NoJournal is the absent flag.
	NoJournal Journal = ""
	// JournalRevocation marks an event the revocation journal copies. Only a
	// Transactional type may carry it.
	JournalRevocation Journal = "revocation"
)

// EntryRule says whether a producer must pass a journal entry with an event of
// a flagged type (R-OPS-014 "Required or optional entry").
type EntryRule string

// The entry rules.
const (
	// EntryRequired is the default for a flagged type: an event written without
	// an entry fails its transaction.
	EntryRequired EntryRule = "required"
	// EntryOptional is for types that several producers share.
	EntryOptional EntryRule = "optional"
)

// EventType is one entry of the event registry.
type EventType struct {
	// Name is "<domain>.<event>" or "<domain>.<object>.<event>", lower snake case
	// per segment, the last in past tense (R-OPS-014). Names are a public
	// contract and are never reused.
	Name     string
	Category Category
	Mode     Mode
	// Webhook says whether subscriptions may select the event (R-OPS-037).
	Webhook bool
	// Journal is the revocation flag. It means "journaled when the producer
	// supplies an entry".
	Journal Journal
	// Entry is the entry rule of a flagged type; empty means EntryRequired.
	Entry EntryRule
	// Schema is the JSON Schema of the event data (R-OPS-014); every array in it
	// declares maxItems of at most 1000.
	Schema string
}

// sharedTypes are the event types that several producers share and that may
// therefore declare an optional journal entry (R-OPS-014): npm journals neither
// package.published nor package.deleted, NuGet journals both for its local
// repositories, and package.metadata_changed as well. The two finding
// events of the vulnerability scanning journal the changes that set a download
// block and no others (Q-VULN-48), and the switch of the malware scanning is
// journaled when it is turned on and not when it is turned off (Q-MAL-35).
var sharedTypes = map[string]bool{
	"package.published": true, "package.deleted": true, "package.metadata_changed": true,
	// A dist-tag a person set is journaled; the latest a restore from the trash can gives a package is not (formats/npm.md R-NPM-047).
	"npm.dist_tag.set":                     true,
	"vulnerability.finding.status_changed": true, "vulnerability.finding.reopened": true,
	"malware.settings.changed": true,
	// Of signatures on artifacts, a change of an anchor is journaled unless it only adds (Q-SIG-8420) and the switch for project
	// Owners when it is turned off (Q-SIG-42).
	"signature.anchor.updated": true, "signature.settings.changed": true,
	// The removal of an anchor is journaled, save for a shipped anchor a release dropped: the release is applied after every restore
	// (Q-SIG-109500).
	"signature.anchor.removed": true,
	// A refresh of the public trust roots and an upgrade are journaled when they take something away or let a kept version go (Q-SIG-8430).
	"signature.trust_root.updated": true,
	// The switch of the signed links of the object store is journaled when it is switched off and not when it is switched on
	// (storage.md R-STOR-014).
	"storage.download_links.changed": true,
	// The global offline switch of remote repositories is journaled when it is switched on and not when it is switched off
	// (repositories-and-proxy.md Q-REPO-578).
	"proxy.global_offline_changed": true,
	// The visibility settings are journaled when the default level is lowered or a level is restricted, and not when they widen
	// (authorization.md Q-AUTHZ-9160).
	EventSettingsVisibilityChanged: true,
	// A Bastion registration's change is journaled when it removed networks its Bastion connects from, and no other (R-BAS-017).
	"bastion.updated": true,
	// A removed file and a file restored from the trash are journaled by the item store for a person's removal, or a person's rule's,
	// in a local repository, and by no other producer (storage.md Q-STOR-792).
	"artifact.deleted": true, "artifact.restored": true,
	// A person's overwrite is journaled on its own event, with the content it replaced, by the item store under the same rule, and every
	// other write of a file carries no entry (storage.md Q-STOR-800), save the stored files of a format that asks for it (architecture.md
	// Q-ARCH-1523); a move's removal of its source rides on its artifact.moved (Q-STOR-801).
	"artifact.deployed": true, "artifact.copied": true, "artifact.moved": true,
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){1,2}$`)

var reg = struct {
	mu     sync.RWMutex
	by     map[string]EventType
	frozen bool
}{by: map[string]EventType{}}

// Register adds an event type. It is meant for the package initialisation of
// the events_<area>.go files and panics on a programming error: an invalid
// name, an unknown category or mode, a duplicate, a journal flag on a type that
// is not transactional, an empty schema, or a registration after [Freeze].
func Register(t EventType) {
	if !namePattern.MatchString(t.Name) {
		panic(fmt.Sprintf("audit: invalid event name %q", t.Name))
	}
	switch t.Category {
	case CategoryAuth, CategoryToken, CategoryIdentity, CategoryAuthz, CategoryRepository,
		CategoryContent, CategorySystem, CategoryConfig, CategoryWebhook:
	default:
		panic(fmt.Sprintf("audit: event %q has category %q", t.Name, t.Category))
	}
	switch t.Mode {
	case Transactional, Async, None:
	default:
		panic(fmt.Sprintf("audit: event %q has mode %q", t.Name, t.Mode))
	}
	switch t.Journal {
	case NoJournal:
	case JournalRevocation:
		if t.Mode != Transactional {
			panic(fmt.Sprintf("audit: event %q carries a journal flag but is not transactional", t.Name))
		}
	default:
		panic(fmt.Sprintf("audit: event %q has journal %q", t.Name, t.Journal))
	}
	switch t.Entry {
	case "", EntryRequired, EntryOptional:
	default:
		panic(fmt.Sprintf("audit: event %q has journal entry rule %q", t.Name, t.Entry))
	}
	if t.Entry != "" && t.Journal != JournalRevocation {
		panic(fmt.Sprintf("audit: event %q declares a journal entry rule without the journal flag", t.Name))
	}
	if t.Entry == EntryOptional && !sharedTypes[t.Name] {
		panic(fmt.Sprintf("audit: event %q is not a shared type and cannot declare an optional journal entry", t.Name))
	}
	if t.Journal == JournalRevocation && t.Entry == "" {
		t.Entry = EntryRequired
	}
	if t.Schema == "" {
		panic(fmt.Sprintf("audit: event %q has no data schema", t.Name))
	}
	if err := checkSchema(t.Schema); err != nil {
		panic(fmt.Sprintf("audit: event %q has a bad data schema: %v", t.Name, err))
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.frozen {
		panic(fmt.Sprintf("audit: event %q registered after Freeze", t.Name))
	}
	if _, dup := reg.by[t.Name]; dup {
		panic(fmt.Sprintf("audit: event %q is registered twice", t.Name))
	}
	reg.by[t.Name] = t
}

// Freeze closes the registry before the replica serves.
func Freeze() {
	reg.mu.Lock()
	reg.frozen = true
	reg.mu.Unlock()
}

// Lookup returns a registered event type.
func Lookup(name string) (EventType, bool) {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	t, ok := reg.by[name]
	return t, ok
}

// Types lists the registered event types, sorted by name.
func Types() []EventType {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	out := make([]EventType, 0, len(reg.by))
	for _, t := range reg.by {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
