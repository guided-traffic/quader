package formattest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// nested is check 5's case of a virtual repository nested in another (repositories-and-proxy.md R-REPO-018): the members of each
// merge case are split between a virtual repository and the one that lists it before the remaining members. The outer repository's
// members are the flat list of the case's members in their order, never the nested repository, and the document served through it
// is the one served through a virtual repository that lists the same members directly. Both are served with a resolver that merges
// the parts of the request's own members in their order, as the core does; a format never sees the nested repository. A virtual
// read that plans its members itself (Resolver.Plan: OCI's manifests and tag lists, Debian's indexes, Helm's index) is not served
// whole by this resolver, as in partialMark: there the two answers are the same refusal and only the flat member list is judged.
// In process, the case's documents, milliseconds.
func (r *run) nested(va formats.VirtualAdapter, fx *MergeFixture) {
	for _, c := range fx.Cases {
		if len(c.Parts) < 2 || len(c.Sources) != len(c.Parts) {
			continue
		}
		leaves, parts := r.caseMembers(c)
		k := (len(leaves) + 1) / 2
		inner := repository.Assemble(repository.Repository{
			ID: "9000", Name: qname.Repo{Project: "it", Key: "nested-inner"}, Class: formats.Virtual, Format: string(r.d.ID),
			Lifecycle: repository.Active,
		}, leaves[:k], nil, 0)
		resolver := memberMerge{va: va, parts: parts}
		flat := r.classHost(formats.Virtual, func(o *HostOptions) { o.Members, o.Resolver = leaves, resolver })
		outer := r.classHost(formats.Virtual, func(o *HostOptions) {
			o.Members, o.Resolver = slices.Concat([]repository.Repository{inner}, leaves[k:]), resolver
		})
		if got, want := memberKeys(outer.repo.Members()), memberKeys(leaves); !slices.Equal(got, want) {
			r.failf("merge case %q: the members of a virtual repository that lists a nested one are %v, want the flat list %v (R-REPO-018)",
				c.Name, got, want)
			continue
		}
		path := orPath(c.Request, c.Path)
		a, errA := flat.Serve(context.Background(), http.MethodGet, path, nil, false)
		b, errB := outer.Serve(context.Background(), http.MethodGet, path, nil, false)
		switch {
		case (errA == nil) != (errB == nil):
			r.failf("merge case %q: served through a nested virtual repository it fails with %v, listed directly with %v (R-REPO-018)", c.Name, errB, errA)
		case errA != nil:
		case a.Code != b.Code || !bytes.Equal(a.Body.Bytes(), b.Body.Bytes()):
			r.failf("merge case %q: served through a nested virtual repository it answers %d (%d bytes), listed directly %d (%d bytes); "+
				"the nested repository resolves as the flat list of its members (R-REPO-018)", c.Name, b.Code, b.Body.Len(), a.Code, a.Body.Len())
		}
	}
}

// caseMembers are the repositories of a merge case's parts in the case's order, a local one for a part of the local tier and a
// remote one otherwise, and the parts by the repository's name. A part without a member's name gets one of its position.
func (r *run) caseMembers(c MergeCase) ([]repository.Repository, map[qname.Repo]formats.MemberDocument) {
	leaves := make([]repository.Repository, 0, len(c.Parts))
	parts := make(map[qname.Repo]formats.MemberDocument, len(c.Parts))
	for i, p := range c.Parts {
		name := p.Member.Name
		if name.Key == "" || parts[name].Doc != nil {
			name = qname.Repo{Project: "it", Key: "member-" + strconv.Itoa(i)}
		}
		id := p.Member.ID
		if id == 0 {
			id = int64(9100 + i)
		}
		class := formats.Remote
		if p.Tier == formats.TierLocal {
			class = formats.Local
		}
		leaves = append(leaves, repository.Repository{
			ID: strconv.FormatInt(id, 10), Name: name, Class: class, Format: string(r.d.ID), Lifecycle: repository.Active,
		})
		p.Member.Name, p.Member.ID = name, id
		parts[name] = p
	}
	return leaves, parts
}

func memberKeys(rs []repository.Repository) []string {
	out := make([]string, 0, len(rs))
	for _, m := range rs {
		out = append(out, m.Name.String())
	}
	return out
}

// memberMerge is the resolver of the nested case: Metadata merges, with the format's virtual adapter, the parts of the request's
// repository's members in their order, as the core merges the members its plan names.
type memberMerge struct {
	Resolver
	va    formats.VirtualAdapter
	parts map[qname.Repo]formats.MemberDocument
}

// Metadata implements formats.Resolver.
func (m memberMerge) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, _ formats.PathInfo, _ string) (*formats.Merged, error) {
	ms := rq.Repo.Members()
	parts := make([]formats.MemberDocument, 0, len(ms))
	for i, mem := range ms {
		part, ok := m.parts[mem.Name]
		if !ok {
			return nil, fmt.Errorf("%q is no member of the merge case", mem.Name)
		}
		part.Position = i
		parts = append(parts, part)
	}
	out, err := m.va.Merge(ctx, rq, p, parts)
	if err != nil {
		return nil, err
	}
	return &formats.Merged{Bytes: out.Doc, MergeFingerprint: sha256.Sum256(out.Doc)}, nil
}
