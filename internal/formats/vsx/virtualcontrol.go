package vsx

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The control manifest of a virtual repository (R-VSX-033, Q-VSX-32). An editor removes what the manifest names, so it names only what the
// virtual serves nothing of:
//
//	a package rule of a remote member  ─▶ the plan of <id>: which remotes would be asked, claims and pin rules first
//	                                      ─▶ each of them delivers nothing of it, no local member holds it ─▶ "<id>"
//	a section <ns>.* of a remote member ─▶ the plan of a name below <ns>. no one publishes
//	                                      ─▶ each remote that would be asked blocks the section, no local member holds a name of it ─▶ "<ns>"
//	the open malicious findings of the members ─▶ every version the virtual lists is of a member whose every live version carries one,
//	                                      and is stored there ─▶ "<id>"
//
// A local member counts whether or not the caller may read it: what it holds is kept from the list, as its claim keeps the name from the
// remotes, for every caller.

// planProbe is the name below a publisher that the plan is asked for: claims and pin rules of the publisher's names cover it like any other.
const planProbe = "quader-publisher-probe"

// virtualControl answers a virtual repository's manifest.
func (f *Format) virtualControl(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	m := emptyManifest()
	if err := addBlocked(ctx, rq, st, &m); err != nil {
		return err
	}
	if err := f.addMalicious(ctx, rq, st, &m); err != nil {
		return err
	}
	m.sort()
	return writeAnswer(rq, w, m, controlCacheControl)
}

// remoteRule is a remote member of a plan with its rule set, nil for none.
type remoteRule struct {
	repo formats.RepoRef
	set  *rules.Set
}

// addBlocked adds the extensions and the publishers the rules of the remote members keep out of the virtual whole.
func addBlocked(ctx context.Context, rq *formats.Request, st Store, m *controlManifest) error {
	pkgs, publishers := blockedBy(rq)
	if len(pkgs) == 0 && len(publishers) == 0 {
		return nil
	}
	held, err := heldByLocals(ctx, rq, st, pkgs, publishers)
	if err != nil {
		return err
	}
	for _, e := range pkgs {
		if held[e.id()] {
			continue
		}
		asked, err := askedRemotes(ctx, rq, e)
		if err != nil {
			return err
		}
		if len(asked) > 0 && !slices.ContainsFunc(asked, func(r remoteRule) bool { return r.set == nil || r.set.Package(e.id()).Delivered }) {
			m.add(e.id(), upstreamTab(rq, asked[0].repo, e.id(), false))
		}
	}
	blocks := map[int64]publisherBlocks{}
	delivers := func(r remoteRule, ns string) bool {
		if _, ok := blocks[r.repo.ID]; !ok {
			blocks[r.repo.ID] = publisherBlocksOf(r.set)
		}
		return !blocks[r.repo.ID].whole(ns)
	}
	for _, ns := range publishers {
		if held[ns] {
			continue
		}
		asked, err := askedRemotes(ctx, rq, extension{ns: ns, name: planProbe})
		if err != nil {
			return err
		}
		if len(asked) > 0 && !slices.ContainsFunc(asked, func(r remoteRule) bool { return delivers(r, ns) }) {
			m.add(ns, upstreamTab(rq, asked[0].repo, ns, true))
		}
	}
	return nil
}

// blockedBy are the extensions and the publishers a rule of any remote member blocks, sorted.
func blockedBy(rq *formats.Request) (pkgs []extension, publishers []string) {
	for _, member := range rq.Repo.Members() {
		if member.Class != formats.Remote || member.Delivery() == nil {
			continue
		}
		ps, sections := member.Delivery().BlockedNames()
		for _, p := range ps {
			if id, err := names.ParseID(p); err == nil {
				pkgs = append(pkgs, extension{ns: names.Fold(id.Namespace), name: names.Fold(id.Name)})
			}
		}
		for _, s := range sections {
			if ns, ok := sectionPublisher(s); ok {
				publishers = append(publishers, ns)
			}
		}
	}
	slices.SortFunc(pkgs, func(a, b extension) int { return strings.Compare(a.id(), b.id()) })
	slices.Sort(publishers)
	return slices.Compact(pkgs), slices.Compact(publishers)
}

// askedRemotes are the remote members the virtual would ask for an extension, after its patterns, the pin rules and the claims.
func askedRemotes(ctx context.Context, rq *formats.Request, e extension) ([]remoteRule, error) {
	members, err := plannedMembers(ctx, rq, formats.Path{Path: e.document()}, formats.PathInfo{Kind: formats.PathMetadata, Package: e.id()})
	if err != nil {
		return nil, err
	}
	var out []remoteRule
	for _, m := range members {
		if m.Tier != formats.TierLocal {
			out = append(out, remoteRule{repo: m.Member, set: m.rq.Repo.Delivery()})
		}
	}
	return out, nil
}

// heldByLocals are, of the extensions and the publishers given, those of which a local member holds a live version.
func heldByLocals(ctx context.Context, rq *formats.Request, st Store, pkgs []extension, publishers []string) (map[string]bool, error) {
	ask, under := map[string]bool{}, map[string]bool{}
	for _, e := range pkgs {
		ask[e.id()] = true
	}
	for _, ns := range publishers {
		under[ns] = true
	}
	held := map[string]bool{}
	for _, member := range rq.Repo.Members() {
		if member.Class != formats.Local {
			continue
		}
		folded, err := st.Folded(ctx, nil, member.NumericID())
		if err != nil {
			return nil, err
		}
		folded = slices.DeleteFunc(folded, func(id string) bool {
			ns, _, _ := strings.Cut(id, ".")
			return !ask[id] && !under[ns]
		})
		if len(folded) == 0 {
			continue
		}
		ls, err := st.Extensions(ctx, nil, member.NumericID(), folded)
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			if len(l.Versions) > 0 {
				ns, _, _ := strings.Cut(l.Folded, ".")
				held[l.Folded], held[ns] = true, true
			}
		}
	}
	return held, nil
}

// addMalicious adds the extensions of which every version the virtual lists carries an open malicious finding. One whose merge cannot be
// read, or lacks a member that could not be asked, is not added: that member may hold a clean version.
func (f *Format) addMalicious(ctx context.Context, rq *formats.Request, st Store, m *controlManifest) error {
	members, err := f.searchMembers(ctx, rq)
	if err != nil {
		return err
	}
	in := map[string]map[string]bool{} // the extension's ID, the members whose every live version of it is malicious
	var order []extension
	for _, member := range members {
		ids, err := st.Malicious(ctx, member.Member.ID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			ns, name, _ := strings.Cut(id, ".")
			e, ok := parseFolded(ns, name)
			if !ok {
				continue
			}
			if in[id] == nil {
				in[id] = map[string]bool{}
				order = append(order, e)
			}
			in[id][member.Member.Name.String()] = true
		}
	}
	ls, err := readListings(ctx, rq, st, order)
	if err != nil {
		return err
	}
	for _, l := range ls.found {
		clean := slices.ContainsFunc(l.Versions, func(v rows.Version) bool { return len(v.Assets) == 0 || !in[l.Folded][l.from[platformVersion(v)]] })
		if !l.partial && !clean {
			m.add(l.Folded, extensionPage(rq, folded(l.Listed)))
		}
	}
	return nil
}
