package deb

import (
	"context"
	"path"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameRenewer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member: an APT archive has no document
// per package, so the check reads the rows of the indexes the remote parsed, in the scope of the virtual repository that would serve
// the name (R-DEB-023, Q-DEB-37, Q-REPO-270). The scope is read from the virtual repository's settings: the suites, components and
// architectures it serves; the members a virtual repository merges are served in no other.
//
// The answer is served when a parsed row of an index in the scope lists the name, or when the remote holds a package file of it there,
// which a virtual repository lists after the upstream dropped the package (R-DEB-025, Q-DEB-105270). Else it is not known while a suite of
// the scope is neither settled by a stored release whose indexes of the scope are all parsed nor recorded absent (Q-DEB-41); the check then
// asks the remote to fetch and parse what is missing through the background path, so a retry decides, and the caller gets
// shadow_check_unavailable until then, unless each index that keeps the scope open was parsed before (NameAnswer.Former): those names
// answer until the parse of the renewed release ended. An offline remote serves only what it stores (R-REPO-048 step 3, Q-DEB-300): a scope
// of which it stores no unparsed index is known, and only a stored index waits for its parse, which needs no upstream. A question of stored
// rows alone asks for no fetch and no parse (formats.NameQuery.StoredOnly); it asks what a virtual repository lists already, so a held file
// of which no suite is recorded does not count there.
func (remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	var none formats.NameAnswer
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return none, err
	}
	scope := nameScope(q)
	a, err := st.ServesName(ctx, scope)
	if err != nil || a.Served {
		return formats.NameAnswer{Served: a.Served, Known: a.Served}, err
	}
	if held, err := st.HoldsName(ctx, scope); err != nil || held {
		return formats.NameAnswer{Served: held, Known: held}, err
	}
	out := formats.NameAnswer{Known: a.Known}
	if !q.Offline {
		for _, r := range a.Releases {
			out.Rests = append(out.Rests, formats.Path{Path: r})
		}
	}
	if a.Known {
		return out, nil
	}
	if q.Offline {
		if served, known, err := st.ServesStoredName(ctx, scope); err != nil || known {
			return formats.NameAnswer{Served: served, Known: known}, err
		}
	}
	for _, f := range a.Former {
		out.Former = append(out.Former, formats.FormerList{Path: formats.Path{Path: f.Path}, ParsedAt: f.ParsedAt})
	}
	if q.StoredOnly {
		return out, nil
	}
	if _, err := st.EnsureParsed(ctx, scope); err != nil {
		return none, err
	}
	return out, nil
}

// RenewNames implements [formats.NameRenewer]: the job of each suite whose release document is among docs asks for the release again, and
// then has the indexes of the scope parsed that the release lists anew (R-DEB-023).
func (remoteAdapter) RenewNames(ctx context.Context, h formats.Host, q formats.NameQuery, docs []formats.Path) error {
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return err
	}
	var dirs []string
	for _, d := range docs {
		if dir := path.Dir(d.Path); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	return st.RenewReleases(ctx, nameScope(q), dirs)
}

// nameScope is the scope of a question of the shadowing check: the suites, components and architectures the virtual repository serves.
func nameScope(q formats.NameQuery) rows.NameScope {
	via := SettingsOf(q.ViaSettings)
	return rows.NameScope{
		RepoID: q.Remote.ID, Name: q.Name, Suites: via.Suites, Components: via.Components, Architectures: via.Architectures,
		RecordedOnly: q.StoredOnly,
	}
}
