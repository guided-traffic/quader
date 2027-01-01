package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// Errors a producer can match with errors.Is. All of them are programming
// errors: a registered type is used in the mode it declares, with the entry its
// journal rule asks for.
var (
	// ErrUnknownType is an event whose type is not in the registry.
	ErrUnknownType = errors.New("audit: event type is not registered")
	// ErrWrongMode is RecordTx on an async type or Record on a transactional one.
	ErrWrongMode = errors.New("audit: event type is recorded in the other mode")
	// ErrJournalEntryRequired is an event of a flagged type with EntryRequired
	// and no journal entry: the transaction fails (R-OPS-014).
	ErrJournalEntryRequired = errors.New("audit: the event type requires a journal entry")
	// ErrJournalNotAllowed is a journal entry on an event of an unflagged type.
	ErrJournalNotAllowed = errors.New("audit: the event type carries no journal flag")
	// ErrInvalidEvent is an event the table cannot hold: a bad outcome, details or
	// journal entry that is not a JSON object, a missing actor kind.
	ErrInvalidEvent = errors.New("audit: invalid event")
)

// Size bounds of attacker-influenced columns, in bytes.
const (
	maxText    = 1024
	maxLongTxt = 4096
	// MaxDocument is the most bytes the details of an event hold, and the most its journal entry holds: a larger one is refused with its
	// transaction. The schema of the type bounds the lists ([MaxArrayItems]), not the length of what stands in them, so a producer whose
	// lists hold names of the caller's records a change that passes either bound as several events (R-OPS-014).
	MaxDocument = 1 << 20
)

// row is one audit_event row as the insert statement takes it: text only, the
// empty string standing for NULL, and the time as RFC 3339 text (empty means
// the database's clock at the insert). The JSON names are the keys the statement reads.
type row struct {
	ID           string          `json:"id"`
	At           string          `json:"at"`
	Action       string          `json:"action"`
	Category     string          `json:"category"`
	Outcome      string          `json:"outcome"`
	ActorType    string          `json:"actor_type"`
	ActorID      string          `json:"actor_id"`
	ActorName    string          `json:"actor_name"`
	TokenID      string          `json:"token_id"`
	AuthMethod   string          `json:"auth_method"`
	SourceIP     string          `json:"source_ip"`
	UserAgent    string          `json:"user_agent"`
	TraceID      string          `json:"trace_id"`
	Replica      string          `json:"replica"`
	Endpoint     string          `json:"endpoint"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	ResourceName string          `json:"resource_name"`
	Repository   string          `json:"repository"`
	Project      string          `json:"project"`
	Path         string          `json:"path"`
	Reason       string          `json:"reason"`
	Details      json.RawMessage `json:"details"`
	// ActorCI is the job of a CI token's event (Q-AUTHZ-447), omitted for every other actor (the column stays NULL).
	ActorCI *CIJob `json:"actor_ci,omitempty"`
}

// toRow validates ev against its type and converts it. at is the event's time;
// the zero time leaves it to the database (its clock at the insert). A transactional
// event gets its id when it is written, not here.
func toRow(t EventType, ev Event, id string, at time.Time, replica string) (row, error) {
	r := row{
		ID: id, Action: t.Name, Category: string(t.Category), Replica: clip(replica, maxText),
		ActorType: actorType(ev.Actor.Kind),
		ActorName: clipName(ev.Actor.Name, maxText), AuthMethod: clip(ev.Actor.AuthMethod, maxText),
		ActorID: uuidOrEmpty(ev.Actor.ID), TokenID: uuidOrEmpty(ev.Actor.TokenID), ActorCI: clipJob(ev.Actor.CI),
		SourceIP: addrOrEmpty(ev.Source.ClientAddr), UserAgent: clipText(ev.Source.UserAgent, maxLongTxt),
		TraceID: clip(ev.Source.TraceID, maxText), Endpoint: clipText(ev.Endpoint, maxText),
		ResourceType: clip(ev.Subject.Kind, maxText), ResourceID: clipName(firstNonEmpty(ev.Subject.ID, ev.Subject.Name), maxText),
		ResourceName: clipName(ev.Subject.Name, maxText),
		Repository:   repositoryName(ev.Repository), Project: projectKey(ev.Project), Path: clipText(ev.Path, maxLongTxt),
		Reason: clipText(ev.Reason, maxText),
	}
	if !at.IsZero() {
		r.At = at.UTC().Format(time.RFC3339Nano)
	}
	if r.Repository == "" && ev.Subject.Kind == "repository" {
		r.Repository = repositoryName(firstNonEmpty(ev.Subject.Name, ev.Subject.ID))
	}
	if r.Project == "" {
		// A repository is recorded by its qualified name <project>/<key>: the project column follows it
		// (Q-AUTHZ-209).
		if project, _, ok := strings.Cut(r.Repository, "/"); ok {
			r.Project = project
		}
	}
	if r.ActorType == "" {
		return r, fmt.Errorf("%w: %s has no actor kind", ErrInvalidEvent, t.Name)
	}
	switch o := ev.Outcome; o {
	case Success, Failure, Denied, Warning:
		r.Outcome = string(o)
	case "":
		r.Outcome = string(Success)
	default:
		return r, fmt.Errorf("%w: %s has outcome %q", ErrInvalidEvent, t.Name, o)
	}
	d, err := scrubbed(ev.Details)
	if err != nil {
		return r, fmt.Errorf("%w: %s details: %w", ErrInvalidEvent, t.Name, err)
	}
	// Details are read by people: what jsonb refuses in them becomes U+FFFD, and the event is recorded (Q-ARCH-1596).
	if r.Details = storedtext.JSON(d); len(r.Details) > MaxDocument {
		return r, fmt.Errorf("%w: %s details: %d bytes exceed the limit of %d once cleaned", ErrInvalidEvent, t.Name, len(r.Details), MaxDocument)
	}
	if err := checkDetails(t, r.Details); err != nil {
		return r, fmt.Errorf("%w: %s details: %w", ErrInvalidEvent, t.Name, err)
	}
	return r, nil
}

// object returns raw as a JSON object, {} for none, and reports anything else: the check the details of an event and its journal entry
// share. It changes no string.
func object(raw json.RawMessage) (json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return json.RawMessage("{}"), nil
	}
	if len(raw) > MaxDocument {
		return nil, fmt.Errorf("%d bytes exceed the limit of %d", len(raw), MaxDocument)
	}
	if raw[0] != '{' || !json.Valid(raw) {
		return nil, errors.New("not a JSON object")
	}
	return raw, nil
}

// scrubbed is object for the details of an event, which people and other systems read: a secret a producer put into them never reaches
// audit_event, its log copy or an export (R-OPS-013 rule 8). A journal entry is not scrubbed ([Event].Journal).
func scrubbed(raw json.RawMessage) (json.RawMessage, error) {
	raw, err := object(raw)
	if err != nil {
		return nil, err
	}
	out, err := observability.ScrubJSON(raw)
	if err != nil {
		return nil, err
	}
	if len(out) > MaxDocument {
		return nil, fmt.Errorf("%d bytes exceed the limit of %d once scrubbed", len(out), MaxDocument)
	}
	return out, nil
}

// actorType is the actor_type column: the contract's kind, with the break-glass
// spelling of the table.
func actorType(kind string) string {
	if kind == "break_glass" {
		return "breakglass"
	}
	return clip(kind, maxText)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// uuidOrEmpty keeps a canonical UUID and drops anything else: the column is a
// uuid, and an actor that has no UUID (a system actor) is named in actor_name.
func uuidOrEmpty(s string) string {
	if _, ok := parseUUID(strings.ToLower(s)); ok {
		return strings.ToLower(s)
	}
	return ""
}

// addrOrEmpty returns the IP of a client address, with or without a port, and
// the empty string for anything else.
func addrOrEmpty(s string) string {
	if s == "" {
		return ""
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().String()
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap().String()
	}
	return ""
}

// clipText is clip for a free text of the event: it passes every rule of the scrubber first (R-OPS-013 rule 8). NUL goes before, as a
// secret with one inside would be whole again in the column, and the cut comes last, as it could leave the start of a secret.
func clipText(s string, n int) string { return clip(observability.Scrub(withoutNUL(s)), n) }

// clipName is clipText for a name: it passes the rules that know a token by its own form alone, so that a group called "Basic
// Developers" keeps its name.
func clipName(s string, n int) string { return clip(observability.ScrubTokens(withoutNUL(s)), n) }

// repositoryName is the text of the repository column. A qualified name is stored as it is, as an ID is: the Bastion's feed, the formats
// and the filters of the trail find the events of a repository by it, and two names the token rules hide alike would be one. Any other
// text of a producer is a name as every other.
func repositoryName(s string) string {
	if _, err := qname.ParseRepo(s); err == nil {
		return s
	}
	return clipName(s, maxText)
}

// projectKey is repositoryName for the project column.
func projectKey(s string) string {
	if qname.ValidProjectKey(s) {
		return s
	}
	return clipName(s, maxText)
}

// withoutNUL removes NUL, which PostgreSQL text cannot hold.
func withoutNUL(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// clip cuts s to at most n bytes on a rune boundary and removes NUL.
func clip(s string, n int) string {
	s = withoutNUL(s)
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}
