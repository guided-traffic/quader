package helm

import (
	"bytes"
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The virtual class (formats/helm.md R-HELM-017, R-HELM-018). A virtual repository's index is one document for every chart, so no request
// is merged per package by the core's merged-metadata cache: the handler plans the members once for the index, reads each member's rows
// (a local member's versions, a remote member's upstream entries with what it stored) and takes each version from the first member that
// lists it (handlers_virtual.go). An archive and its provenance file are served from the member whose entry the index took; an upload
// goes to the deploy target, which the dispatcher redirects it to (R-REPO-021).
//
//	GET index.yaml ─▶ plan (members the caller reads, fill right) ─▶ per member: rows, less what claims, pins, patterns, rules keep away
//	               ─▶ pick: per (chart, canonical version) the first member in (tier, position) (Q-HELM-21) ─▶ each member's PathsAllowed
//	               ─▶ the streaming writer, relative URLs, the virtual's contextPath (Q-HELM-6, Q-HELM-8)

// virtualFacts are the descriptor's rows of the class virtual (R-HELM-001, R-HELM-017): the class, and priority members, so that a local
// chart's name keeps remotes away from it in the merge whatever the order of the member list.
func virtualFacts(d *formats.Descriptor) {
	d.Classes = append(d.Classes, formats.Virtual)
	d.PriorityMembers = true
}

// Virtual returns the format's virtual adapter.
func (f *Format) Virtual() formats.VirtualAdapter { return virtualAdapter{} }

// virtualAdapter is what the format contributes to the core's virtual resolution. The core resolves no path of a Helm virtual repository
// itself: the index and the files are the handler's (handlers_virtual.go), so Strategy names no path to merge and LocalDocument renders
// none. Merge applies the handler's rule (pick) to member documents of the form vdoc, the form the contract's per-request merge takes.
type virtualAdapter struct{}

var _ formats.VirtualAdapter = virtualAdapter{}

// Strategy: no path is merged by the core.
func (virtualAdapter) Strategy(formats.Path) formats.Strategy { return formats.FirstMatch }

// LocalDocument renders no document: the handler reads a local member's rows itself.
func (virtualAdapter) LocalDocument(context.Context, *formats.Request, formats.RepoRef, formats.Path, string) ([]byte, formats.RevSeq, bool, error) {
	return nil, 0, false, nil
}

// ArtifactPrefix: a remote keeps a chart's archives below `charts/<name>/`.
func (virtualAdapter) ArtifactPrefix(name string) string { return dirCharts + "/" + name + "/" }

// vdoc is a member's part and the merged result as Merge reads and writes them: the rows of the versions, a merged one naming its member.
type vdoc struct {
	Entries []vrow `json:"entries"`
}

// vrow is one version of a vdoc.
type vrow struct {
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Digest  string          `json:"digest,omitempty"`
	Created time.Time       `json:"created"`
	Chart   json.RawMessage `json:"chart"`
	Member  string          `json:"member,omitempty"`
}

// Merge takes each version from the first part in the resolution order that lists it (Q-HELM-21), as the handler's index does. A remote
// member's part loses the versions its delivery rules hold back (R-CUR-003) and, for a caller who may not fill it, those it has not
// cached (R-AUTHZ-008). A remote member whose part does not read is left out, with the versions it stored still listed (Q-REPO-494,
// Q-REPO-500).
func (virtualAdapter) Merge(ctx context.Context, rq *formats.Request, _ formats.Path, docs []formats.MemberDocument) (formats.MergeResult, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return formats.MergeResult{}, err
	}
	ordered := slices.Clone(docs)
	slices.SortStableFunc(ordered, func(x, y formats.MemberDocument) int {
		return cmp.Or(cmp.Compare(x.Tier, y.Tier), cmp.Compare(x.Position, y.Position))
	})
	var res formats.MergeResult
	parts := make([][]ventry, 0, len(ordered))
	for i, d := range ordered {
		part, err := docPart(d.Doc, i)
		if formats.LeavesOut(ctx, d, err) {
			held, herr := storedPart(ctx, st, d.Member.ID, i)
			if herr != nil {
				return formats.MergeResult{}, herr
			}
			res.LeftOut = append(res.LeftOut, formats.LeftOutMember{Member: d.Member, Cause: err, Held: len(held) > 0})
			part = held
		} else if err != nil {
			return formats.MergeResult{}, err
		}
		var set *rules.Set
		if d.Tier != formats.TierLocal {
			if mr := formats.MemberDelivery(rq, d.Member); mr != nil {
				set = mr.Set
			}
		}
		parts = append(parts, slices.DeleteFunc(part, func(e ventry) bool {
			return !delivers(set, e.row.Name, e.canon) || d.Tier != formats.TierLocal && d.Restricted && !d.CachedVersions[e.canon]
		}))
	}
	out := vdoc{Entries: []vrow{}}
	for _, e := range pick(parts) {
		out.Entries = append(out.Entries, vrow{
			Name: e.row.Name, Version: e.row.Display, Digest: digestHex(e.row.SHA256), Created: e.row.UploadedAt, Chart: e.row.Chart,
			Member: ordered[e.member].Member.Name.String(),
		})
	}
	doc, err := json.Marshal(out)
	if err != nil {
		return formats.MergeResult{}, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	res.Doc = doc
	return res, nil
}

// docPart reads a member document of the form vdoc as the part of the member at place i. A document that does not read is the member's
// failure, which leaves a remote member out.
func docPart(doc []byte, i int) ([]ventry, error) {
	var d vdoc
	if err := json.Unmarshal(doc, &d); err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "A member's part of a Helm index does not read.", errs.WithCause(err))
	}
	out := make([]ventry, 0, len(d.Entries))
	for _, r := range d.Entries {
		v, err := version.Parse(r.Version)
		if err != nil {
			continue
		}
		row := rows.IndexRow{Name: r.Name, Display: r.Version, Chart: r.Chart, UploadedAt: r.Created}
		if b, err := hex.DecodeString(r.Digest); err == nil && len(b) == len(row.SHA256) {
			copy(row.SHA256[:], b)
		}
		out = append(out, ventry{member: i, ver: v, canon: v.Canonical(), row: row})
	}
	return out, nil
}

// storedPart is the part of the member at place i from the versions it stored: what a remote keeps listing while its upstream cannot be
// read (Q-REPO-494), and all a caller who may not fill it sees of it (R-AUTHZ-008).
func storedPart(ctx context.Context, st Store, repoID int64, i int) ([]ventry, error) {
	var out []ventry
	err := st.IndexRows(ctx, repoID, func(rows.Revision) error {
		out = out[:0]
		return nil
	}, func(r *rows.IndexRow) error {
		if e, ok := entryAt(r, i); ok {
			out = append(out, e)
		}
		return nil
	})
	return out, err
}

// ventry is one version of a member's part: its row as the member lists it, the parsed version and the member's place in the resolution
// order.
type ventry struct {
	member int
	ver    version.Version
	canon  string
	row    rows.IndexRow
}

// entryAt is the entry of a row of the member at place i, its facts copied, since a port's row is not kept; ok is false for a version that
// does not parse, which no row holds.
func entryAt(r *rows.IndexRow, i int) (ventry, bool) {
	v, err := version.Parse(r.Display)
	if err != nil {
		return ventry{}, false
	}
	row := *r
	row.Chart = bytes.Clone(r.Chart)
	return ventry{member: i, ver: v, canon: v.Canonical(), row: row}, true
}

// pick is the per-version source rule of a virtual index (Q-HELM-21): the parts in resolution order, each version of a chart (its
// canonical form) taken from the first part that lists it, with that part's facts and digest; the result by chart name byte for byte and
// each chart's versions in R-HELM-004's order, as a local index writes them.
func pick(parts [][]ventry) []ventry {
	seen := map[rows.EntryKey]bool{}
	var out []ventry
	for _, part := range parts {
		for _, e := range part {
			k := rows.EntryKey{Name: e.row.Name, Version: e.canon}
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, e)
		}
	}
	slices.SortStableFunc(out, func(a, b ventry) int {
		if c := strings.Compare(a.row.Name, b.row.Name); c != 0 {
			return c
		}
		return version.Order(a.ver, a.row.UploadedAt, b.ver, b.row.UploadedAt)
	})
	return out
}

// delivers reports whether a remote member's delivery rules deliver a version; nil delivers everything (R-CUR-003).
func delivers(set *rules.Set, name, canon string) bool {
	return set == nil || set.Decide(name, canon).Delivered
}

// digestHex is a row's digest in hexadecimal, "" for a row without one (H-3300).
func digestHex(sum [32]byte) string {
	if sum == ([32]byte{}) {
		return ""
	}
	return hex.EncodeToString(sum[:])
}
