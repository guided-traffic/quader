package terraform

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The virtual class (R-TF-020). The virtual engine plans a request (the repository's patterns, the pin rules and namespace claims of
// R-REPO-023, the members each caller may read and fill) and caches the merged version lists by the members that took part; the format
// contributes the strategy per path, a local member's version list and the merge (this file), and the handlers that answer for the
// repository the client addressed (virtual_handlers.go, virtual_mirror.go).
//
// Two documents are merged, each at the canonical path a member answers it at: a module's version list at
// modules/<ns>/<name>/<system>/versions and a provider's at providers/<ns>/<type>/versions. The merge reads the members' answers in
// the protocol's shape and keeps each version's entry as its member wrote it. A remote member that serves modules (R-TF-017) brings the
// upstream's list it stored at the same path; the merge reads it as the remote answers it when addressed (remoteEntries): with the
// versions the remote holds and without those its delivery rules refuse.

// Format.Virtual is the adapter of the virtual class.
func (Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// mergedList is what a merged path names: a module's or a provider's version list.
type mergedList struct {
	pkg      string
	provider bool
}

// mergedListOf classifies a canonical path as a version list the virtual class merges.
func mergedListOf(p formats.Path) (mergedList, bool) {
	if s, ok := ParsePath(p.Path); ok && s.Document == fileVersions && s.Version == "" {
		return mergedList{pkg: s.Package}, true
	}
	if s, ok := ParseProviderPath(p.Path); ok && s.Document == fileVersions && s.Version == "" {
		return mergedList{pkg: s.Package, provider: true}, true
	}
	return mergedList{}, false
}

// Strategy: the version lists are merged over the members (R-TF-020); every other path names a download answer, an archive or a file
// of one version, which the first member that holds the version answers.
func (virtualAdapter) Strategy(p formats.Path) formats.Strategy {
	if _, ok := mergedListOf(p); ok {
		return formats.Merge
	}
	return formats.FirstMatch
}

// ArtifactPrefix is the directory a package's versions live in: a module's below modules/, a local provider's below providers/, a remote's
// provider below mirror/ (R-TF-004, R-TF-016).
func (virtualAdapter) ArtifactPrefix(name string) string {
	if _, ok := SplitPackage(name); ok {
		return dirModules + "/" + name + "/"
	}
	if _, ok := SplitProvider(name); ok {
		return dirProviders + "/" + name + "/"
	}
	if _, ok := SplitMirrorProvider(name); ok {
		return dirMirror + "/" + name + "/"
	}
	return ""
}

// LocalDocument renders a local member's version list from its generic version rows, as the member answers it when addressed, and
// returns the revision it was rendered at (R-ARCH-015). The revision is read before the rows, so a commit that raced the read can only
// make the recorded revision older than the document. A member without the package holds no document.
func (virtualAdapter) LocalDocument(ctx context.Context, rq *formats.Request, member formats.RepoRef, p formats.Path, _ string) ([]byte, formats.RevSeq, bool, error) {
	l, ok := mergedListOf(p)
	if !ok {
		return nil, 0, false, nil
	}
	row, found, err := rq.Host.Packages().Package(ctx, member, l.pkg)
	if err != nil || !found {
		return nil, 0, false, err
	}
	rev := row.Ref.RevSeq
	live, _, err := rq.Host.Packages().Versions(ctx, member, l.pkg)
	if err != nil {
		return nil, 0, false, err
	}
	var doc []byte
	if l.provider {
		doc, err = localProviderList(live)
	} else {
		doc, err = localModuleList(live)
	}
	if err != nil || doc == nil {
		return nil, rev, false, err
	}
	return doc, rev, true, nil
}

// localModuleList is a local repository's answer of a module's version list, newest first; nil when it holds no version.
func localModuleList(live []formats.VersionRow) ([]byte, error) {
	vs := make([]string, 0, len(live))
	for _, v := range live {
		vs = append(vs, v.Version)
	}
	if len(vs) == 0 {
		return nil, nil
	}
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	doc := versionsDocument{Modules: []moduleVersions{{Versions: make([]versionEntry, 0, len(vs))}}}
	for _, v := range vs {
		doc.Modules[0].Versions = append(doc.Modules[0].Versions, versionEntry{Version: v})
	}
	return json.Marshal(doc)
}

// localProviderList is a local repository's answer of a provider's version list, newest first; nil when it holds no version.
func localProviderList(live []formats.VersionRow) ([]byte, error) {
	docs := make([]providerVersionDoc, 0, len(live))
	for _, v := range live {
		if a, ok := providerAttributesOf(v.Attributes); ok {
			docs = append(docs, a.docOf(v.Version))
		}
	}
	if len(docs) == 0 {
		return nil, nil
	}
	slices.SortFunc(docs, func(a, b providerVersionDoc) int { return version.Compare(b.Version, a.Version) })
	return renderProviderVersions(docs)
}

// listEntry is one version of a member's list, kept as the member wrote it.
type listEntry struct {
	version string
	raw     json.RawMessage
}

// parseList reads the entries of a version list in the protocol's shape: {"modules":[{"versions":[…]}]} for a module,
// {"versions":[…]} for a provider. A document of another shape, or an entry that is no object with a version string, is a document the
// registry cannot read; an entry whose version is outside the grammar is passed over. The document is checked for its depth and its number
// of values before anything is built (Q-ARCH-1583); its versions are not counted, as a local member's list is one Quader rendered.
func parseList(doc []byte, provider bool) ([]listEntry, error) {
	var raws []json.RawMessage
	if provider {
		var d struct {
			Versions []json.RawMessage `json:"versions"`
		}
		if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{}, &d); err != nil {
			return nil, unreadableList(err)
		}
		raws = d.Versions
	} else {
		var d struct {
			Modules []struct {
				Versions []json.RawMessage `json:"versions"`
			} `json:"modules"`
		}
		if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{}, &d); err != nil {
			return nil, unreadableList(err)
		}
		for _, m := range d.Modules {
			raws = append(raws, m.Versions...)
		}
	}
	out := make([]listEntry, 0, len(raws))
	for _, r := range raws {
		var e struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(r, &e); err != nil {
			return nil, unreadableList(err)
		}
		v := strings.TrimPrefix(e.Version, "v")
		if !version.Valid(v) {
			// Outside the grammar of R-TF-003: Quader can neither store nor serve it, and a remote's own list leaves it out
			// (parseModuleVersions); the member's other versions stay.
			continue
		}
		out = append(out, listEntry{version: v, raw: r})
	}
	return out, nil
}

func unreadableList(cause error) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "A member's version list is not a document the registry reads.", errs.WithCause(cause))
}

// Merge applies the per-version source rule (R-TF-020, R-REPO-020): the entry of a version comes from the lowest (tier, position) member
// that holds it, with every field that member wrote, and a remote member the caller may not fill supplies only the versions it has cached
// (R-AUTHZ-008). A remote member's part is its list as it answers it (remoteEntries); one whose list cannot be read is left out (ADR-325)
// with the versions it holds still listed (Q-REPO-500). The merged list is in the protocol's shape, newest first.
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, p formats.Path, parts []formats.MemberDocument) (formats.MergeResult, error) {
	l, ok := mergedListOf(p)
	if !ok {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "The path is no merged document of the Terraform format.")
	}
	var res formats.MergeResult
	type pick struct {
		entry listEntry
		part  formats.MemberDocument
	}
	won := map[string]pick{}
	offer := func(d formats.MemberDocument, es []listEntry) {
		for _, e := range es {
			if d.Restricted && !d.CachedVersions[e.version] {
				continue
			}
			if w, ok := won[e.version]; !ok || before(d, w.part) {
				won[e.version] = pick{entry: e, part: d}
			}
		}
	}
	for _, d := range parts {
		if len(d.Doc) == 0 {
			continue
		}
		es, err := parseList(d.Doc, l.provider)
		switch {
		case formats.LeavesOut(ctx, d, err):
			held, herr := remoteEntries(ctx, rq, d, l, nil)
			if herr != nil {
				return formats.MergeResult{}, herr
			}
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: err, Held: len(held) > 0})
			offer(d, held)
			continue
		case err != nil:
			return formats.MergeResult{}, err
		case d.Tier != formats.TierLocal:
			if es, err = remoteEntries(ctx, rq, d, l, es); err != nil {
				return formats.MergeResult{}, err
			}
		}
		offer(d, es)
	}
	vs := make([]string, 0, len(won))
	for v := range won {
		vs = append(vs, v)
	}
	slices.SortFunc(vs, func(a, b string) int { return version.Compare(b, a) })
	entries := make([]json.RawMessage, 0, len(vs))
	for _, v := range vs {
		entries = append(entries, won[v].entry.raw)
	}
	doc, err := renderList(entries, l.provider)
	if err != nil {
		return formats.MergeResult{}, err
	}
	res.Doc = doc
	return res, nil
}

// before reports whether a part comes before another by the source rule: tier, then position.
func before(a, b formats.MemberDocument) bool {
	if a.Tier != b.Tier {
		return a.Tier < b.Tier
	}
	return a.Position < b.Position
}

// renderList writes the merged entries in the protocol's shape, without HTML escaping.
func renderList(entries []json.RawMessage, provider bool) ([]byte, error) {
	if provider {
		return marshalProviderDoc(struct {
			Versions []json.RawMessage `json:"versions"`
		}{entries})
	}
	type module struct {
		Versions []json.RawMessage `json:"versions"`
	}
	return marshalProviderDoc(struct {
		Modules []module `json:"modules"`
	}{[]module{{entries}}})
}

// remoteEntries is a remote member's part as the member answers its list when addressed (remoteModuleVersions, R-TF-017): the entries of
// its document, then the versions it holds that the document lacks, an upstream's dropped version among them (Q-REPO-494), less every
// version its delivery rules refuse (R-TF-019, remote-curation.md R-CUR-003 point 3). A member left out has no entries: its part is what
// it holds, less what its rules refuse.
func remoteEntries(ctx context.Context, rq *formats.Request, d formats.MemberDocument, l mergedList, es []listEntry) ([]listEntry, error) {
	held, err := heldEntries(ctx, rq, d.Member, l)
	if err != nil {
		return nil, err
	}
	var set *rules.Set
	if mr := formats.MemberDelivery(rq, d.Member); mr != nil {
		set = mr.Set
	}
	return remoteList(l.pkg, slices.Concat(es, held), set), nil
}

// heldEntries are the versions a remote member holds of the package, read from its rows (R-TF-016), as entries of the list: a module's
// version alone, a provider's with its protocols and the platforms of its stored zips.
func heldEntries(ctx context.Context, rq *formats.Request, member formats.RepoRef, l mergedList) ([]listEntry, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	held, err := st.Held(ctx, member.ID, l.pkg)
	if err != nil {
		return nil, err
	}
	out := make([]listEntry, 0, len(held))
	for _, v := range held {
		var raw []byte
		if l.provider {
			raw, err = json.Marshal(providerVersionJSON{Version: v.Version, Protocols: v.Protocols, Platforms: heldPlatforms(v)})
		} else {
			raw, err = json.Marshal(versionEntry{Version: v.Version})
		}
		if err != nil {
			return nil, err
		}
		out = append(out, listEntry{version: v.Version, raw: raw})
	}
	return out, nil
}

// heldPlatforms are the platforms of a held provider version: one per stored zip, named terraform-provider-<type>_<version>_<os>_<arch>.zip.
func heldPlatforms(v rows.Version) []providerPlatformJSON {
	out := []providerPlatformJSON{}
	for _, f := range v.Files {
		base, ok := strings.CutSuffix(f.Name[strings.LastIndex(f.Name, "/")+1:], ".zip")
		if !ok {
			continue
		}
		_, plat, ok := strings.Cut(base, "_"+v.Version+"_")
		osName, arch, cut := strings.Cut(plat, "_")
		if ok && cut {
			out = append(out, providerPlatformJSON{OS: osName, Arch: arch})
		}
	}
	return out
}
