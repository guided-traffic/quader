package search

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The autocomplete resource (R-NUGET-011): two requests on one address. The q form completes a
// package ID, the id form lists the versions of one. Both are searches of R-NUGET-010 with terms
// the format builds itself, so the read scope, the patterns, the delivery rules of a remote and
// the merge of a virtual repository decide them as they decide a search; only the terms and the
// answer differ.

// Mode is what a request of the search road asks for.
type Mode int

const (
	// ModeSearch is the search of R-NUGET-010.
	ModeSearch Mode = iota
	// ModeNames is the q form of autocomplete: the IDs that complete q.
	ModeNames
	// ModeVersions is the id form of autocomplete: the versions of one ID.
	ModeVersions
)

// FieldName is the field of an autocomplete word (Q-NUGET-172): it matches the ID alone (the ID
// equals the word, starts with it, has an ID token that starts with it, or contains it) and
// ranks in that order. It is not a field of the query syntax (isField), so a user's search never
// reaches it: "name:x" in q of a search stays free text.
const FieldName = "name"

// ParseAutocomplete validates the query string of an autocomplete request (R-NUGET-011). A
// non-empty id selects the id form: its versions are one package's, so the page is the one
// package (skip 0, take 1) and skip, take and packageType are not read; an id that cannot be an
// ID matches nothing (NoMatch) and is answered with an empty list, never a 404. Otherwise q is
// split into words at white space, each folded like an ID and matched against the ID alone; the
// paging and the filters are those of a search (ParseParams), within the same bounds.
func ParseAutocomplete(v url.Values, l Limits) (Params, error) {
	if raw := v.Get("id"); raw != "" {
		rest := url.Values{"prerelease": v["prerelease"], "semVerLevel": v["semVerLevel"]}
		p, err := ParseParams(rest, l)
		if err != nil {
			return Params{}, err
		}
		p.Mode, p.Skip, p.Take = ModeVersions, 0, 1
		lower, ok := lookupID(raw)
		if !ok {
			p.NoMatch = true
			return p, nil
		}
		p.Terms = []rows.SearchTerm{{Field: FieldPackageID, Value: lower}}
		return p, nil
	}
	q := v.Get("q")
	if len(q) > MaxQueryBytes {
		return Params{}, bad("The query q is longer than " + strconv.Itoa(MaxQueryBytes) + " bytes.")
	}
	rest := url.Values{}
	for _, k := range []string{"skip", "take", "prerelease", "semVerLevel", "packageType"} {
		if vs, ok := v[k]; ok {
			rest[k] = vs
		}
	}
	p, err := ParseParams(rest, l)
	if err != nil {
		return Params{}, err
	}
	p.Mode = ModeNames
	words := strings.Fields(q)
	if len(words) > MaxTerms {
		return Params{}, bad("The query q holds more than " + strconv.Itoa(MaxTerms) + " words.")
	}
	for _, w := range words {
		p.Terms = append(p.Terms, rows.SearchTerm{Field: FieldName, Value: id.Lower(w)})
	}
	return p, nil
}

// lookupID is the lower-case form of an ID a client may ask for (R-NUGET-003): the upstream rule
// decides whether it can be an ID, and a form no client sends is none.
func lookupID(s string) (string, bool) {
	if id.ValidateUpstream(s) != nil {
		return "", false
	}
	l := id.Lower(s)
	return l, id.ClientForm(l)
}

// namesDocument is the answer of the q form; versionsDocument the answer of the id form, which
// has no count (the protocol's shapes).
type namesDocument struct {
	TotalHits int      `json:"totalHits"`
	Data      []string `json:"data"`
}

type versionsDocument struct {
	Data []string `json:"data"`
}

// RenderAutocomplete renders the answer of an autocomplete request: for the q form the count and
// the IDs of the hits in the casing the packages show; for the id form the versions of the hits in
// their full form (with build metadata), ascending by precedence. The hits of the id form are one
// package, its versions already ascending (rows.SearchHit.Listed).
func RenderAutocomplete(p Params, total int, hits []rows.SearchHit) ([]byte, error) {
	var doc any
	if p.Mode == ModeVersions {
		out := []string{}
		for _, h := range hits {
			for _, v := range h.Listed {
				out = append(out, v.FullVersion)
			}
		}
		doc = versionsDocument{Data: out}
	} else {
		out := make([]string, 0, len(hits))
		for _, h := range hits {
			out = append(out, h.DisplayName)
		}
		doc = namesDocument{TotalHits: total, Data: out}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return b, nil
}
