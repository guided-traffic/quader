package journal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Version is the format number of an entry, which its signature covers. A reader reads this version alone.
const Version = 2

// Dir is the key family of the journal below the blob prefix (R-STOR-001); the orphan sweep leaves it alone.
const Dir = "_journal/revocations"

// Object is one entry of the journal: what R-HA-054 records around the producer's entry, and what the signature of its stored form
// covers ([Authenticator]). ID is the audit event's ID (a UUIDv7, so ids sort by time), At the event's time (the last step of its
// transaction), Event the registry name. Entry is the producer's JSON object verbatim; for an update it carries the object's state
// before and after the change (the update rule), a trust anchor's the state after it alone (R-SIG-041), for a removal the IDs of the
// subject. V and Installation are set by [Authenticator.Sign].
type Object struct {
	V            int             `json:"v"`
	Installation string          `json:"installation"`
	ID           string          `json:"id"`
	At           time.Time       `json:"at"`
	Event        string          `json:"event"`
	Entry        json.RawMessage `json:"entry"`
	// KeyID is the key of the key ring that signed the object it was read from; set by [Authenticator.Open], never signed.
	KeyID string `json:"-"`
	// Warning is set by the reader, never stored: the entry exists in more than one signed copy that differ. Every copy is replayed
	// (the handlers fail closed) and the warning is printed (R-HA-054).
	Warning string `json:"-"`
	// Parts is set by the replayer, never stored, on the object it applies for an entry cut into parts ([Part]): every object of
	// the group, this one included, in the replay's order. The handler acts on the group as on one entry (backup-and-restore.md
	// Q-BAK-138).
	Parts []Object `json:"-"`
}

// Part names an object as one of several that one act was cut into because its entry would pass the audit writer's bound
// (backup-and-restore.md Q-BAK-138): Of is the key the parts share, which the handler's PartOf derives from the entry so that only a
// part it verified joins the group, I its place from 1 and N the number of parts.
type Part struct {
	Of   string
	I, N int
}

// Valid reports whether p names a place in a group of two parts or more.
func (p Part) Valid() bool { return p.Of != "" && p.N >= 2 && p.I >= 1 && p.I <= p.N }

// OutboxRow is a row of revocation_outbox.
type OutboxRow struct {
	ID    string
	At    time.Time
	Event string
	Entry json.RawMessage
	// Shipped are the connections that hold the row's object already (storage.md R-STOR-059).
	Shipped []string
}

// NewObject wraps an outbox row.
func NewObject(r OutboxRow) Object {
	return Object{V: Version, ID: r.ID, At: r.At.UTC(), Event: r.Event, Entry: r.Entry}
}

// Same reports whether two signed objects hold the same entry. A row that was shipped twice while the active key changed gives two
// objects of different bytes, each signed with its key, and the same entry (R-HA-054).
func (o Object) Same(p Object) bool {
	return o.ID == p.ID && o.At.Equal(p.At) && o.Event == p.Event && bytes.Equal(o.Entry, p.Entry)
}

// IsUUID reports whether s is a lowercase UUID, the form of every ID an entry names.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Validate checks the form of an entry: its ID, its time, its event and that its content is a JSON object.
func (o Object) Validate() error {
	var errs []error
	if !uuidPattern.MatchString(o.ID) {
		errs = append(errs, fmt.Errorf("id %q is not a lowercase UUID", o.ID))
	}
	if o.At.IsZero() || o.Event == "" {
		errs = append(errs, errors.New("at and event are required"))
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(o.Entry, &probe); err != nil {
		errs = append(errs, errors.New("entry must be a JSON object"))
	}
	return errors.Join(errs...)
}

// Less orders objects as the replay applies them: by at, then by id (R-HA-054).
func (o Object) Less(p Object) bool {
	if !o.At.Equal(p.At) {
		return o.At.Before(p.At)
	}
	return o.ID < p.ID
}

// ListPrefix is the key prefix of the whole journal below the prefix of a connection, with a trailing slash.
func ListPrefix(blobPrefix string) string {
	if blobPrefix == "" {
		return Dir + "/"
	}
	return blobPrefix + "/" + Dir + "/"
}

// Key is the object key: <prefix>/_journal/revocations/<yyyy>/<mm>/<dd>/<id>.json, the date being the UTC date of at.
func Key(blobPrefix string, o Object) string {
	return fmt.Sprintf("%s%s/%s.json", ListPrefix(blobPrefix), o.At.UTC().Format("2006/01/02"), o.ID)
}

// ParseKey returns the entry ID of a journal key, and false for a key that is not one.
func ParseKey(blobPrefix, key string) (id string, ok bool) {
	rest, found := strings.CutPrefix(key, ListPrefix(blobPrefix))
	if !found {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 4 || !strings.HasSuffix(parts[3], ".json") {
		return "", false
	}
	id = strings.TrimSuffix(parts[3], ".json")
	return id, uuidPattern.MatchString(id)
}

// DayPrefixes returns the key prefixes of the UTC days from through to inclusive, so a reader lists only the days it needs
// instead of the whole journal. The replay window starts at snapshotAt minus the margin.
func DayPrefixes(blobPrefix string, from, to time.Time) []string {
	var out []string
	for d := from.UTC().Truncate(24 * time.Hour); !d.After(to.UTC()); d = d.AddDate(0, 0, 1) {
		out = append(out, ListPrefix(blobPrefix)+d.Format("2006/01/02")+"/")
	}
	return out
}

// Into decodes the entry into dst and reports whether it could. The signature says who wrote the entry, not that the handler can read
// it: a handler treats a failure as a malformed entry and reports it [Skipped] (R-HA-054).
func (o Object) Into(dst any) bool { return json.Unmarshal(o.Entry, dst) == nil }

// Result builds the line of an outcome for this object.
func (o Object) Result(outcome Outcome, subject string) Result {
	return Result{ID: o.ID, Event: o.Event, Outcome: outcome, Subject: subject}
}

// Malformed is the result of an entry a handler cannot read or whose IDs are not IDs: it is skipped and the reason is the
// detail, so nothing it names is acted on.
func (o Object) Malformed(why string) Result {
	r := o.Result(Skipped, "")
	r.Detail, _ = json.Marshal(map[string]string{"malformed": why})
	return r
}
