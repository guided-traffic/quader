package pub

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The advisories of a package (R-PUB-020, Q-PUB-26, Q-PUB-27). dart pub asks a package's advisories only when its listing names
// advisoriesUpdated, reports them in get, upgrade and outdated, and blocks nothing [V-doc]. Every class answers from Quader's own advisory
// data of the ecosystem Pub and sends nothing out; a remote never forwards its upstream's advisories (rewriteListing drops them).
//
//	GET api/packages/<name>                 ─▶ the listing the caller reads ─▶ advisoriesOf ─▶ advisoriesUpdated, or none
//	GET api/packages/<name>/advisories      ─▶ the same listing ─▶ advisoriesOf ─▶ {"advisories": [...], "advisoriesUpdated": …}, else 404
//
// advisoriesOf answers nothing while the installation does not answer from its own data (LocalByDefault: vulnerabilities.enabled and the
// OSV source not off) or the ecosystem's data is not complete. The advisories are the name's records that are not withdrawn, one per
// canonical identifier; of a name internal for the repository (R-VULN-010: a claim of a local the repository reaches) those alone that
// affect a version copied from an upstream, each naming these versions only (ofCopies). advisoriesUpdated is the newest modified of them
// or, when it is later, the time a record of the name was withdrawn or stopped naming it last, or Quader read the data anew (Q-PUB-9490,
// Q-PUB-29520), the same in the listing and in the answer, so that an answer a client keeps by its time follows that too.

// The modes and outcomes of quader_vuln_audit_requests_total (R-VULN-024) for an answer of the route.
const (
	auditLocal    = "local"
	auditDisabled = "disabled"
)

// renderServed renders a listing the caller reads with the time of the advisories of its name (R-PUB-007, R-PUB-020).
func renderServed(ctx context.Context, rq *formats.Request, l Listing) ([]byte, error) {
	_, updated, err := advisoriesOf(ctx, rq, l.Name)
	if err != nil {
		return nil, err
	}
	l.AdvisoriesUpdated = updated
	return renderListing(l)
}

// advisoriesOf reads the advisories of a name the repository answers (the comment at the top of this file) and the newest time any of
// them was modified, or another record of the name was withdrawn or stopped naming it; nil and nil for none.
func advisoriesOf(ctx context.Context, rq *formats.Request, name string) ([]advisory.Advisory, *time.Time, error) {
	d := rq.Host.Vulnerabilities()
	if !d.LocalByDefault() || !d.State(advisoryEcosystem).Complete {
		return nil, nil, nil
	}
	internal, err := d.InternalNames(ctx, ID, rq.Repo.Name, []string{name})
	if err != nil {
		return nil, nil, err
	}
	var copies []string
	if internal[name] {
		marked, err := d.UpstreamVersions(ctx, rq, ID, []string{name})
		if err != nil || len(marked[name]) == 0 {
			return nil, nil, err
		}
		copies = marked[name]
	}
	found, err := d.ForNames(ctx, advisoryEcosystem, []string{name})
	if err != nil {
		return nil, nil, err
	}
	list := found[name]
	if internal[name] {
		list = ofCopies(name, list, copies)
	}
	if len(list) == 0 {
		return nil, nil, nil
	}
	gone, err := d.LastWithdrawn(ctx, advisoryEcosystem, []string{name})
	if err != nil {
		return nil, nil, err
	}
	updated := gone[name]
	for _, a := range list {
		if a.Modified.After(updated) {
			updated = a.Modified
		}
	}
	return list, &updated, nil
}

// ofCopies returns the advisories of an internal name that affect one of its versions copied from an upstream, each with these versions
// alone and no range: a range would reach the repository's own versions, whose advisories are withheld (R-VULN-010).
func ofCopies(name string, list []advisory.Advisory, copies []string) []advisory.Advisory {
	var out []advisory.Advisory
	for _, a := range list {
		var hit []string
		for _, e := range a.Affected {
			if e.Name != name {
				continue
			}
			m := match.Prepare((*Format)(nil), e)
			for _, v := range copies {
				if !slices.Contains(hit, v) && m.Affects(v).Affected {
					hit = append(hit, v)
				}
			}
		}
		if len(hit) > 0 {
			a.Affected = []advisory.Affected{{Name: name, Versions: hit}}
			out = append(out, a)
		}
	}
	return out
}

// handleAdvisories is GET and HEAD of api/packages/<name>/advisories on every class (R-PUB-020): the advisories of the listing the caller
// reads, each affected entry's versions joined with the served versions its ranges affect (Q-PUB-27), each in its canonical form, which is
// what the client compares (Q-PUB-61); 404 with the JSON body where the listing names no advisoriesUpdated. Every answer is counted in quader_vuln_audit_requests_total (R-VULN-024).
func (f *Format) handleAdvisories(ctx context.Context, rq *formats.Request, w http.ResponseWriter) (err error) {
	if negotiated(w, rq) {
		return nil
	}
	d := rq.Host.Vulnerabilities()
	mode := auditDisabled
	if d.LocalByDefault() {
		mode = auditLocal
	}
	defer func() { d.CountAudit(ID, mode, advisoriesOutcome(err)) }()
	name := rq.Params.Get(paramName)
	m := readMeter(ctx)
	defer m.Release()
	l, err := f.servedListing(ctx, m, rq, w, name)
	if err != nil {
		return err
	}
	list, updated, err := advisoriesOf(ctx, rq, name)
	if err != nil {
		return err
	}
	if updated == nil {
		return errs.NotFoundBecause("Quader holds no advisories of " + name + " for this repository")
	}
	served := make([]string, len(l.Versions))
	for i, e := range l.Versions {
		served[i] = e.Version
		// A remote's listing may write a version otherwise.
		if v, err := pubver.Parse(e.Version); err == nil {
			served[i] = v.Canonical()
		}
	}
	body, err := renderAdvisories(f, name, list, *updated, served)
	if err != nil {
		return err
	}
	return writeDoc(w, rq, body, keptPublic(ctx, rq, l))
}

// advisoriesOutcome is the outcome label of an answer: ok, refused (no advisories for the caller) or error.
func advisoriesOutcome(err error) string {
	if err == nil {
		return "ok"
	}
	if e, ok := errs.As(err); ok && e.Kind == errs.NotFound {
		return "refused"
	}
	return "error"
}

// osvAdvisory is one advisory of the answer: the OSV record as Quader stores it, in the members dart pub reads (id, summary, aliases,
// affected[].package and affected[].versions, database_specific.pub_display_url) and the record's others.
type osvAdvisory struct {
	ID               string           `json:"id"`
	Summary          string           `json:"summary"`
	Details          string           `json:"details"`
	Aliases          []string         `json:"aliases"`
	Modified         string           `json:"modified"`
	Published        string           `json:"published,omitempty"`
	Affected         []osvAffected    `json:"affected"`
	DatabaseSpecific databaseSpecific `json:"database_specific"`
}

type osvAffected struct {
	Package  osvPackage       `json:"package"`
	Ranges   []advisory.Range `json:"ranges"`
	Versions []string         `json:"versions"`
}

type osvPackage struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
}

// databaseSpecific holds the page the client prints for an advisory.
type databaseSpecific struct {
	PubDisplayURL string `json:"pub_display_url"`
}

// renderAdvisories is the answer {"advisories": [...], "advisoriesUpdated": "<time>"} (R-PUB-020): the records of the name grouped by
// canonical identifier, the newest modified first; served are the versions of the listing the caller reads, in their
// canonical form.
func renderAdvisories(a match.Adapter, name string, list []advisory.Advisory, updated time.Time, served []string) ([]byte, error) {
	groups := groupAdvisories(list)
	out := make([]osvAdvisory, 0, len(groups))
	for _, g := range groups {
		out = append(out, renderAdvisory(a, name, g, served))
	}
	slices.SortStableFunc(out, func(x, y osvAdvisory) int {
		if c := strings.Compare(y.Modified, x.Modified); c != 0 {
			return c
		}
		return strings.Compare(x.ID, y.ID)
	})
	b, err := json.Marshal(struct {
		Advisories        []osvAdvisory `json:"advisories"`
		AdvisoriesUpdated string        `json:"advisoriesUpdated"`
	}{out, timeText(updated)})
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "pub: the advisories of "+name+" do not render", errs.WithCause(err))
	}
	return b, nil
}

// advisoryGroup is the records of a name that share a canonical identifier: one advisory of the answer.
type advisoryGroup struct {
	// head is the record whose fields the answer shows: the one published under the canonical identifier, else the first.
	head    advisory.Advisory
	records []advisory.Advisory
}

// groupAdvisories groups records by canonical identifier, in the order they arrive.
func groupAdvisories(list []advisory.Advisory) []advisoryGroup {
	var out []advisoryGroup
	at := map[string]int{}
	for _, a := range list {
		i, ok := at[a.CanonicalID]
		if !ok {
			at[a.CanonicalID] = len(out)
			out = append(out, advisoryGroup{head: a, records: []advisory.Advisory{a}})
			continue
		}
		g := &out[i]
		if a.ID == a.CanonicalID && g.head.ID != g.head.CanonicalID {
			g.head = a
		}
		g.records = append(g.records, a)
	}
	return out
}

// renderAdvisory is one advisory of the answer: the head's texts under the canonical identifier, the other identifiers of the group as
// aliases, the newest modified of the group, and each affected entry of the name with its versions joined (affectedVersions).
func renderAdvisory(a match.Adapter, name string, g advisoryGroup, served []string) osvAdvisory {
	h := g.head
	id := h.CanonicalID
	if id == "" {
		id = h.ID
	}
	summary := h.Summary
	switch {
	case summary == "" && h.Kind == advisory.KindMalicious:
		summary = "Malicious code in " + name
	case summary == "":
		summary = id
	}
	aliases := []string{}
	modified := time.Time{}
	var entries []osvAffected
	for _, r := range g.records {
		for _, x := range append(slices.Clone(r.Aliases), r.ID) {
			if x != id && !slices.Contains(aliases, x) {
				aliases = append(aliases, x)
			}
		}
		if r.Modified.After(modified) {
			modified = r.Modified
		}
		for _, e := range r.Affected {
			if e.Name == name {
				entries = append(entries, affectedOf(a, name, e, served))
			}
		}
	}
	slices.Sort(aliases)
	if entries == nil {
		entries = []osvAffected{}
	}
	out := osvAdvisory{
		ID: id, Summary: summary, Details: h.Details, Aliases: aliases, Modified: timeText(modified), Affected: entries,
		DatabaseSpecific: databaseSpecific{PubDisplayURL: advisory.URLOf(id, aliases)},
	}
	if !h.Published.IsZero() {
		out.Published = timeText(h.Published)
	}
	return out
}

// everyVersion is the range of an entry that affects every version, as OSV writes it.
func everyVersion() []advisory.Range {
	return []advisory.Range{{Type: advisory.RangeEcosystem, Events: []advisory.Event{{Kind: advisory.EventIntroduced, Version: "0"}}}}
}

// affectedOf is an affected entry of the answer (Q-PUB-27): the record's versions joined with the served versions its ranges affect,
// matched in pub's order, without repeats, in pub's order. The client reads versions alone, so a record of ranges alone reaches it too.
func affectedOf(a match.Adapter, name string, e advisory.Affected, served []string) osvAffected {
	ranges := e.Ranges
	if e.EveryVersion && len(ranges) == 0 {
		ranges = everyVersion()
	}
	if ranges == nil {
		ranges = []advisory.Range{}
	}
	versions := slices.Clone(e.Versions)
	m := match.Prepare(a, e)
	for _, v := range served {
		if m.Affects(v).Affected {
			versions = append(versions, v)
		}
	}
	slices.SortStableFunc(versions, pubver.CompareStrings)
	versions = slices.Compact(versions)
	if versions == nil {
		versions = []string{}
	}
	return osvAffected{Package: osvPackage{Ecosystem: advisoryEcosystem, Name: name}, Ranges: ranges, Versions: versions}
}
