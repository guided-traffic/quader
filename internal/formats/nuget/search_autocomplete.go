package nuget

import (
	"context"
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/search"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
)

// The forwarded autocomplete of a remote repository (R-NUGET-011, R-NUGET-016): the upstream's
// autocomplete resource answers with bare strings, IDs for the q form and versions for the id
// form, where its search answers with package objects. What a caller sees of them is decided by
// the rules of the forwarded search (forwardedHit): the remote's patterns, its delivery rules, a
// claim or a pin rule, and the caller's read (Q-NUGET-174).

// forwardedName is one ID of an upstream's answer to the q form as this caller may see it; ok is
// false for one that is removed: a string that is no ID a client requests, one the remote's
// include and exclude patterns do not admit, one its delivery rules refuse whole, one a claim or
// a pin rule keeps away from the remote (addressed directly; a virtual repository decides that in
// its merge), and one of which the caller may read nothing. The answer names no version, so a
// row-level caller is asked about the package (MayRead with an empty version); the match rests on
// the ID alone and never on what a version says (Q-NUGET-174).
func (f *Format) forwardedName(ctx context.Context, s searchSource, scope formats.ReadScope, raw json.RawMessage) (rows.SearchHit, bool, error) {
	name, lower, ok := completedID(raw)
	if !ok || !s.call.Repo.Admits(lower, false) {
		return rows.SearchHit{}, false, nil
	}
	if set := formats.Delivery(s.call); set != nil && !set.Package(lower).Delivered {
		return rows.SearchHit{}, false, nil
	}
	if !s.merged {
		away, err := searchguard.KeepsPackage(ctx, s.rq, s.ref, lower)
		if err != nil || away {
			return rows.SearchHit{}, false, err
		}
	}
	switch scope.Shape(s.ref.Name) {
	case formats.ReadAll:
	case formats.ReadRows:
		if !scope.MayRead(s.ref.Name, lower, "") {
			return rows.SearchHit{}, false, nil
		}
	default:
		return rows.SearchHit{}, false, nil
	}
	return rows.SearchHit{LowerID: lower, DisplayName: name}, true, nil
}

// completedID reads one entry of an upstream's answer to the q form: the ID as the upstream wrote
// it and its lower-case form; ok is false for an entry that is no string or no ID a client requests.
func completedID(raw json.RawMessage) (name, lower string, ok bool) {
	if json.Unmarshal(raw, &name) != nil {
		return "", "", false
	}
	lower, ok = lowerID(name)
	return name, lower, ok
}

// forwardedVersions turns an upstream's answer to the id form into the one hit of that ID with
// the versions this caller may see (R-NUGET-011): the strings are read as the versions of an
// upstream search result (upstreamResult.hit: parsed, URL form, ascending, bounded by
// remote.MaxLeaves), forwardedHit applies the rules of the forwarded search to them with no term
// (the request matches the ID, never a version's text), and the request's pre-release and
// SemVer 2.0.0 filters are applied again, so an upstream that ignores them shows nothing the
// request did not ask for. No hit is an empty list.
func (f *Format) forwardedVersions(ctx context.Context, s searchSource, scope formats.ReadScope, p search.Params, up upstreamSearch) ([]rows.SearchHit, int, error) {
	if len(p.Terms) != 1 {
		return nil, 0, nil
	}
	type upVersion struct {
		Version string `json:"version"`
	}
	result := struct {
		ID       string      `json:"id"`
		Versions []upVersion `json:"versions"`
	}{ID: p.Terms[0].Value}
	for _, raw := range up.Data {
		var v string
		if json.Unmarshal(raw, &v) == nil {
			result.Versions = append(result.Versions, upVersion{Version: v})
		}
	}
	doc, err := json.Marshal(result)
	if err != nil {
		return nil, 0, internalError(err)
	}
	h, ok, err := f.forwardedHit(ctx, s, scope, nil, doc)
	if err != nil || !ok {
		return nil, 0, err
	}
	visible := h.Listed[:0:0]
	for _, v := range h.Listed {
		if (p.Prerelease || !v.IsPrerelease) && (p.SemVer2 || !v.IsSemver2) {
			visible = append(visible, v)
		}
	}
	if len(visible) == 0 {
		return nil, 0, nil
	}
	h.Listed, h.ListedTypes = visible, nil
	return []rows.SearchHit{h}, 1, nil
}
