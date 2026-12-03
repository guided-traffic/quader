package nuget

import (
	"context"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/merge"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The versions a remote repository holds (R-NUGET-015, repositories-and-proxy.md Q-REPO-494): a version whose package the remote
// cached stays in the version list and the registration the remote serves, also after the upstream stopped listing it or deleted the
// ID, so that a restore of an exact version keeps working. The documents are the stored upstream documents plus the held versions
// they do not list, read from the remote's own rows (nuget_version, written when the package was cached) in one indexed statement per
// document request, whose revision of the ID is part of the validator.

// heldOf reads the versions of an ID that a remote repository holds, and the fingerprint of what they may add to its documents: ""
// when it holds none, else "+" and the revision of the ID's package row, which every cached or removed version changes.
func heldOf(ctx context.Context, h formats.DataPorts, repoID int64, lowerID string) ([]rows.RegistrationVersion, string, error) {
	st, err := storeOf(h.FormatData(ID))
	if err != nil {
		return nil, "", err
	}
	pkg, found, err := st.Registration(ctx, repoID, lowerID)
	if err != nil || !found || len(pkg.Versions) == 0 {
		return nil, "", err
	}
	return pkg.Versions, "+" + strconv.FormatInt(pkg.Rev, 10), nil
}

// withHeldList is a version list with the held versions it lacks; the rendering orders and deduplicates by URL form.
func withHeldList(list []string, held []rows.RegistrationVersion) []string {
	if len(held) == 0 {
		return list
	}
	out := append([]string(nil), list...)
	for _, v := range held {
		out = append(out, v.LowerVersion)
	}
	return out
}

// withHeldRegistration is the versions of an upstream's registration with the held versions it lacks, as the remote's own rows
// describe them, ascending by precedence.
func withHeldRegistration(vs []remote.Version, held []rows.RegistrationVersion) []remote.Version {
	if len(held) == 0 {
		return vs
	}
	have := make(map[string]bool, len(vs))
	for _, v := range vs {
		if u, ok := urlForm(v.Row.LowerVersion); ok {
			have[u] = true
		}
	}
	out := append([]remote.Version(nil), vs...)
	added := false
	for _, r := range held {
		u, ok := urlForm(r.LowerVersion)
		if !ok || have[u] {
			continue
		}
		have[u] = true
		out = append(out, remote.Version{Row: r})
		added = true
	}
	if added {
		sort.SliceStable(out, func(i, j int) bool { return compareVersions(out[i].Row.LowerVersion, out[j].Row.LowerVersion) < 0 })
	}
	return out
}

// withHeldEntries is a remote member's entries of a merged registration with the held versions they lack.
func withHeldEntries(es []merge.Entry, held []rows.RegistrationVersion) []merge.Entry {
	have := make(map[string]bool, len(es))
	for _, e := range es {
		if u, ok := urlForm(e.Version); ok {
			have[u] = true
		}
	}
	for _, r := range held {
		if u, ok := urlForm(r.LowerVersion); ok && !have[u] {
			have[u] = true
			es = append(es, entryOf(r))
		}
	}
	return es
}

// withHeldFlat is a remote member's version list, as the merge reads it, with the held versions it lacks.
func withHeldFlat(doc []byte, held []rows.RegistrationVersion) ([]byte, error) {
	if len(held) == 0 {
		return doc, nil
	}
	list, err := remote.VersionList(doc, MaxDocumentBytes)
	if err != nil {
		return nil, err
	}
	out, err := document.VersionList(sortedURLForms(withHeldList(list, held)))
	if err != nil {
		return nil, internalError(err)
	}
	return out, nil
}
