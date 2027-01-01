package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/meta"
)

// The record of a change of claims (R-REPO-023, R-REPO-061, R-OPS-014, Q-REPO-5220): the audit event repository.claims_changed with its
// journal entry, and the change notification. The record follows the change and never bounds it: a change that one event would not hold is
// cut into several, each within the bounds of an event and each with a complete entry of its own. A cut falls between two claims, never
// inside one, so a reservation stands in the entry that adds its claim and the replay applies every entry alone, in any order.

// claimChange is one entry of the added list of the event.
type claimChange struct {
	Pattern string `json:"pattern"`
	Scope   string `json:"scope"`
}

// claimsEventDetails is the data of repository.claims_changed.
type claimsEventDetails struct {
	Source        string        `json:"source"`
	Added         []claimChange `json:"added"`
	Removed       []string      `json:"removed"`
	ClaimsVersion int64         `json:"claimsVersion"`
	// Part and Parts are the event's place, from 1, among the events of one change and their number; absent for a change of one event.
	Part  int `json:"part,omitempty"`
	Parts int `json:"parts,omitempty"`
	// Reservations is what the write changed of the reservations (R-AUTHZ-018 rule 1); absent when it changed none.
	Reservations *reservationEvent `json:"reservations,omitempty"`
}

// reservationEvent is the reservations' part of the event: the claims that became reservations and stopped being one, and the owners
// added and removed, as references.
type reservationEvent struct {
	Reserved      []string      `json:"reserved"`
	Unreserved    []string      `json:"unreserved"`
	OwnersAdded   []eventOwners `json:"ownersAdded"`
	OwnersRemoved []eventOwners `json:"ownersRemoved"`
}

// eventOwners is the owners of one pattern in the event, as references.
type eventOwners struct {
	Pattern string   `json:"pattern"`
	Owners  []string `json:"owners"`
}

// claimsEntry is the journal entry of repository.claims_changed (R-REPO-061, Q-REPO-250): the repository, who changed its
// claims, and the claims a restore must bring back. Added is empty for a change that only removed claims or narrowed them;
// the entry is written all the same, because a flagged event cannot be recorded without one. Reserved are the reservations the
// change created, with their owners, and OwnersRemoved the owners it took from reservations that stayed (R-AUTHZ-031): what takes the
// right to start a name away. An owner added and a reservation removed widen, and a replay never undoes them.
type claimsEntry struct {
	RepositoryID  string          `json:"repositoryId"`
	Key           string          `json:"key"`
	Source        string          `json:"source"`
	Added         []claimChange   `json:"added"`
	Reserved      []journalOwners `json:"reserved,omitempty"`
	OwnersRemoved []journalOwners `json:"ownersRemoved,omitempty"`
}

// journalOwners is the owners of one pattern in the journal entry.
type journalOwners struct {
	Pattern string         `json:"pattern"`
	Owners  []journalOwner `json:"owners"`
}

// journalOwner is an owner in the journal entry, by the identity the store keys it with (R-REPO-061): a restore applies it to
// whatever principal or CI issuer the restored database holds under that identity.
type journalOwner struct {
	PrincipalID    string `json:"principalId,omitempty"`
	CIIssuerID     string `json:"ciIssuerId,omitempty"`
	CIRepositoryID string `json:"ciRepositoryId,omitempty"`
	Display        string `json:"display,omitempty"`
}

// claimsRecord is a change of claims as recordClaims writes it: added is every claim that is new or has another scope (the
// details), journaled the created and widened ones (the entry), and the reservations' difference.
type claimsRecord struct {
	source           string
	added, journaled []claimChange
	removed          []string
	version          int64
	reservations     reservationDiff
}

// recordClaims writes the audit events of a change of claims, each with its journal entry, and its one change-log row, in the
// transaction that made it. The events go in one at a time: each may hold half of audit.MaxDocument twice.
func recordClaims(ctx context.Context, tx meta.Tx, rec audit.Recorder, notif Notifier, c Caller, r Repository, ch claimsRecord) error {
	parts, err := cutClaims(eventBounds, r, ch)
	if err != nil {
		return err
	}
	for _, p := range parts {
		details, err := claimsJSON(p.details)
		if err != nil {
			return err
		}
		entry, err := claimsJSON(p.entry)
		if err != nil {
			return err
		}
		if err := rec.RecordTx(ctx, tx, audit.Event{
			Type: EventClaimsChanged, Actor: c.Actor, Outcome: audit.Success, Source: c.Source,
			Subject: audit.Subject{Kind: "repository", ID: r.ID, Name: r.Name.String()}, Repository: r.Name.String(),
			Project: r.Name.Project, Details: details, Journal: entry,
		}); err != nil {
			return err
		}
	}
	return notif.Notify(tx, cluster.AreaClaims, 1, claimsPayload{ID: r.ID, Key: r.Name.String(), Op: ch.source})
}

// claimsJSON is a document of the event as it is stored: `<`, `>` and `&` stay one byte, so that one claim with its owners fits an event
// whatever their identities hold.
func claimsJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), err
}

// recordBounds bound one event of a change of claims: the items of each list, and the bytes of each of its two documents as they are
// marshalled.
type recordBounds struct{ items, bytes int }

// eventBounds are half of what the audit writer takes: the rest is room for what it does to a document it was handed (secrets redacted,
// text cleaned).
var eventBounds = recordBounds{items: audit.MaxArrayItems, bytes: audit.MaxDocument / 2}

// claimsPart is one event of a change of claims.
type claimsPart struct {
	details claimsEventDetails
	entry   claimsEntry
}

// newClaimsPart is an event of the change that names no claim yet.
func newClaimsPart(r Repository, ch claimsRecord) claimsPart {
	return claimsPart{
		details: claimsEventDetails{
			Source: ch.source, Added: []claimChange{}, Removed: []string{}, ClaimsVersion: ch.version,
			Reservations: &reservationEvent{Reserved: []string{}, Unreserved: []string{}, OwnersAdded: []eventOwners{}, OwnersRemoved: []eventOwners{}},
		},
		entry: claimsEntry{RepositoryID: r.ID, Key: r.Name.String(), Source: ch.source, Added: []claimChange{}},
	}
}

// size is the bytes of the two documents.
func (p claimsPart) size() (details, entry int, err error) {
	d, err := claimsJSON(p.details)
	if err != nil {
		return 0, 0, err
	}
	e, err := claimsJSON(p.entry)
	return len(d), len(e), err
}

// lists are the lengths of the lists of the two documents.
func (p claimsPart) lists() [9]int {
	v := p.details.Reservations
	return [...]int{
		len(p.details.Added), len(p.details.Removed), len(v.Reserved), len(v.Unreserved), len(v.OwnersAdded), len(v.OwnersRemoved),
		len(p.entry.Added), len(p.entry.Reserved), len(p.entry.OwnersRemoved),
	}
}

// claimUnit is everything a change says of one claim. It adds at most one item to each list, so its owners never part from it.
type claimUnit struct {
	pattern, scope                                  string
	added, journaled, removed, reserved, unreserved bool
	ownersAdded, ownersRemoved                      []ClaimOwner
}

// addTo writes the unit into both documents of p.
func (u claimUnit) addTo(p *claimsPart) {
	d, v, e := &p.details, p.details.Reservations, &p.entry
	if u.added {
		d.Added = append(d.Added, claimChange{Pattern: u.pattern, Scope: u.scope})
	}
	if u.journaled {
		e.Added = append(e.Added, claimChange{Pattern: u.pattern, Scope: u.scope})
	}
	if u.removed {
		d.Removed = append(d.Removed, u.pattern)
	}
	if u.reserved {
		v.Reserved = append(v.Reserved, u.pattern)
		e.Reserved = append(e.Reserved, journalOwnersOf(u.pattern, u.ownersAdded))
	}
	if u.unreserved {
		v.Unreserved = append(v.Unreserved, u.pattern)
	}
	if len(u.ownersAdded) > 0 {
		v.OwnersAdded = append(v.OwnersAdded, referencesOf(u.pattern, u.ownersAdded))
	}
	if len(u.ownersRemoved) > 0 {
		v.OwnersRemoved = append(v.OwnersRemoved, referencesOf(u.pattern, u.ownersRemoved))
		e.OwnersRemoved = append(e.OwnersRemoved, journalOwnersOf(u.pattern, u.ownersRemoved))
	}
}

func referencesOf(pattern string, owners []ClaimOwner) eventOwners {
	out := eventOwners{Pattern: pattern, Owners: make([]string, len(owners))}
	for i, o := range owners {
		out.Owners[i] = o.Owner
	}
	return out
}

func journalOwnersOf(pattern string, owners []ClaimOwner) journalOwners {
	out := journalOwners{Pattern: pattern, Owners: make([]journalOwner, len(owners))}
	for i, o := range owners {
		out.Owners[i] = journalOwner{PrincipalID: o.PrincipalID, CIIssuerID: o.CIIssuerID, CIRepositoryID: o.CIRepositoryID, Display: o.Display}
	}
	return out
}

// units is the change claim by claim: the added ones in the order of the body, the kept ones whose reservation changed, and the removed
// ones, sorted.
func (ch claimsRecord) units() []claimUnit {
	var out []claimUnit
	index := map[string]int{}
	of := func(pattern string) *claimUnit {
		i, ok := index[pattern]
		if !ok {
			i = len(out)
			index[pattern] = i
			out = append(out, claimUnit{pattern: pattern})
		}
		return &out[i]
	}
	for _, a := range ch.added {
		u := of(a.Pattern)
		u.added, u.scope = true, a.Scope
	}
	for _, a := range ch.journaled {
		of(a.Pattern).journaled = true
	}
	d := ch.reservations
	for _, p := range d.reserved {
		of(p).reserved = true
	}
	for _, p := range d.unreserved {
		of(p).unreserved = true
	}
	for _, c := range d.ownersAdded {
		of(c.pattern).ownersAdded = c.owners
	}
	for _, c := range d.ownersRemoved {
		of(c.pattern).ownersRemoved = c.owners
	}
	for _, p := range ch.removed {
		of(p).removed = true
	}
	for _, p := range d.gone {
		of(p).unreserved = true
	}
	return out
}

// partFigures is a part and a number of parts no change reaches, for the measure of an event before its place is known.
const partFigures = 1 << 30

// unitCommas is the most commas a unit adds to one document beside its items: it adds to at most four lists.
const unitCommas = 4

// cutClaims is the change as the events that record it, in order: a claim goes into the next event when it would take a list of this one
// past b.items or a document past b.bytes, counted as marshalled. One claim alone never passes the bounds of an event (its pattern, its
// owners and their number are bounded, Q-REPO-5220). A change of one event carries no part.
func cutClaims(b recordBounds, r Repository, ch claimsRecord) ([]claimsPart, error) {
	empty := newClaimsPart(r, ch)
	empty.details.Part, empty.details.Parts = partFigures, partFigures
	baseDetails, baseEntry, err := empty.size()
	if err != nil {
		return nil, err
	}
	parts := []claimsPart{newClaimsPart(r, ch)}
	details, entry := baseDetails, baseEntry
	for i, u := range ch.units() {
		one := newClaimsPart(r, ch)
		one.details.Part, one.details.Parts = partFigures, partFigures
		u.addTo(&one)
		d, e, err := one.size()
		if err != nil {
			return nil, err
		}
		d, e = d-baseDetails+unitCommas, e-baseEntry+unitCommas
		cur := &parts[len(parts)-1]
		if i > 0 && (details+d > b.bytes || entry+e > b.bytes || !cur.takes(one, b.items)) {
			parts = append(parts, newClaimsPart(r, ch))
			cur, details, entry = &parts[len(parts)-1], baseDetails, baseEntry
		}
		u.addTo(cur)
		details, entry = details+d, entry+e
	}
	for i := range parts {
		parts[i].close(i+1, len(parts))
	}
	return parts, nil
}

// takes reports whether the lists of p have room for those of one more unit.
func (p claimsPart) takes(one claimsPart, items int) bool {
	more := one.lists()
	for i, n := range p.lists() {
		if n+more[i] > items {
			return false
		}
	}
	return true
}

// close completes the event: its place among n, and no reservations where it names none.
func (p *claimsPart) close(place, n int) {
	if n > 1 {
		p.details.Part, p.details.Parts = place, n
	}
	v := p.details.Reservations
	if len(v.Reserved)+len(v.Unreserved)+len(v.OwnersAdded)+len(v.OwnersRemoved) == 0 {
		p.details.Reservations = nil
		return
	}
	sort.Strings(v.Unreserved)
}
