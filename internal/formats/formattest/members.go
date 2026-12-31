package formattest

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// The reads of a virtual Host whose member is a Host of its own (HostOptions.members): the virtual Host decides every read, as the
// decision point decides a request, and the member's Host holds the items, the package rows and the upstream.

// at is the Host that holds the repository's items and rows and reaches its upstream: a member's own (HostOptions.members), or this one.
func (h *Host) at(repo formats.RepoRef) *Host {
	for _, m := range h.opts.members {
		if m.ref.Name == repo.Name {
			return m
		}
	}
	return h
}

// memberItems reads each item from the Host of its repository.
type memberItems struct{ itemStore }

func (s memberItems) of(repo formats.RepoRef) itemStore { return itemStore{s.h.at(repo)} }

func (s memberItems) Stat(ctx context.Context, repo formats.RepoRef, p formats.Path) (formats.Item, bool, error) {
	return s.of(repo).Stat(ctx, repo, p)
}

func (s memberItems) Serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, it formats.Item, mode formats.ServeMode) error {
	return s.of(it.Ref.Repo).Serve(ctx, rq, w, it, mode)
}

func (s memberItems) Check(ctx context.Context, rq *formats.Request, it formats.Item) error {
	return s.of(it.Ref.Repo).Check(ctx, rq, it)
}

func (s memberItems) RecordDownload(ctx context.Context, rq *formats.Request, it formats.Item) {
	s.of(it.Ref.Repo).RecordDownload(ctx, rq, it)
}

// memberPackages reads each package row from the Host of its repository.
type memberPackages struct{ h *Host }

func (s memberPackages) of(repo formats.RepoRef) packageStore { return packageStore{s.h.at(repo)} }

func (s memberPackages) Package(ctx context.Context, repo formats.RepoRef, name string) (formats.PackageRow, bool, error) {
	return s.of(repo).Package(ctx, repo, name)
}

func (s memberPackages) Versions(ctx context.Context, repo formats.RepoRef, name string) ([]formats.VersionRow, formats.RevSeq, error) {
	return s.of(repo).Versions(ctx, repo, name)
}

func (s memberPackages) RevSeqs(ctx context.Context, repos []formats.RepoRef, name string) (map[int64]formats.RevSeq, error) {
	out := make(map[int64]formats.RevSeq, len(repos))
	for _, r := range repos {
		revs, err := s.of(r).RevSeqs(ctx, []formats.RepoRef{r}, name)
		if err != nil {
			return nil, err
		}
		out[r.ID] = revs[r.ID]
	}
	return out, nil
}

// memberRemote reaches the upstream of the repository a request acts on, through that repository's Host.
type memberRemote struct{ h *Host }

func (r memberRemote) of(rq *formats.Request) formats.RemoteFetcher {
	if m := r.h.at(rq.RepoRef()); m != r.h {
		return m.Remote()
	}
	return unsupportedRemote{}
}

func (r memberRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	return r.of(rq).Metadata(ctx, rq, p, variant)
}

func (r memberRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, error) {
	return r.of(rq).MetadataSince(ctx, rq, p, variant, since)
}

func (r memberRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	return r.of(rq).Artifact(ctx, rq, p, d, w)
}

func (r memberRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	return r.of(rq).FetchOwn(ctx, rq, p, d, keep)
}

func (r memberRemote) Cached(ctx context.Context, rq *formats.Request, p formats.Path) (formats.Item, bool, error) {
	return r.of(rq).Cached(ctx, rq, p)
}

func (r memberRemote) EnsureCurrent(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	return r.of(rq).EnsureCurrent(ctx, rq, p, variant)
}

func (r memberRemote) EntryState(ctx context.Context, rq *formats.Request, p formats.Path) (formats.EntryState, error) {
	return r.of(rq).EntryState(ctx, rq, p)
}

func (r memberRemote) Exchange(ctx context.Context, rq *formats.Request, x formats.Exchange) (*http.Response, error) {
	return r.of(rq).Exchange(ctx, rq, x)
}

func (r memberRemote) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	return r.of(rq).Query(ctx, rq, q)
}

func (r memberRemote) Gate(ctx context.Context, rq *formats.Request, p formats.Path) error {
	return r.of(rq).Gate(ctx, rq, p)
}

func (r memberRemote) GateWith(ctx context.Context, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.ServeFacts, error) {
	return r.of(rq).GateWith(ctx, rq, p, have)
}

func (r memberRemote) Probed(ctx context.Context, rq *formats.Request, p formats.Probe) {
	r.of(rq).Probed(ctx, rq, p)
}

func (r memberRemote) IntegrityMismatch(ctx context.Context, rq *formats.Request, p formats.Path, sha256 []byte) {
	r.of(rq).IntegrityMismatch(ctx, rq, p, sha256)
}

func (r memberRemote) DownloadRefused(ctx context.Context, rq *formats.Request, p formats.Path, err error) {
	r.of(rq).DownloadRefused(ctx, rq, p, err)
}

func (r memberRemote) MayAsk(ctx context.Context, rq *formats.Request, p formats.Path) bool {
	return r.of(rq).MayAsk(ctx, rq, p)
}

// memberResolver is the resolver of a virtual Host whose members are Hosts of their own, for a format whose virtual reads plan their
// members themselves (R-REPO-019). Plan answers the members, less those the caller may not read the coordinate in: the virtual engine
// decides that read per member, and it is no decision of the response the main installation notes (R-BAS-081). Artifact and Metadata
// answer from those same members, as the engine's tier walk and its merge do.
type memberResolver struct {
	Resolver
	h *Host
}

// Plan implements formats.Resolver.
func (p *memberResolver) Plan(_ context.Context, _ *formats.Request, path formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	return p.plan(path, info), nil
}

// plan are the members the caller may read the coordinate in, the local ones first. A path in no package that the handler filters by
// name (PathInfo.NameFiltered) is decided as anything in the member is, without the path.
func (p *memberResolver) plan(path formats.Path, info formats.PathInfo) *formats.VirtualPlan {
	out := &formats.VirtualPlan{Admitted: true}
	t := formats.Target{Package: info.Package, Version: info.Version, Path: path.Path, Actions: []formats.Action{formats.ActionRead}}
	if info.NameFiltered && info.Package == "" {
		t.Path = ""
	}
	if p.h.authorize(t) != nil {
		return out
	}
	for i, m := range p.h.opts.members {
		if p.h.ceilingAt(m.ref.Name, t) != nil {
			continue
		}
		pm := formats.PlannedMember{Member: m.ref, Tier: formats.TierLocal, Position: i}
		if m.ref.Class == formats.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		out.Members = append(out.Members, pm)
	}
	slices.SortStableFunc(out.Members, func(a, b formats.PlannedMember) int { return cmp.Compare(a.Tier, b.Tier) })
	return out
}

// KeepsAway implements formats.Resolver: no claim or pin keeps a name away from a member.
func (p *memberResolver) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// Artifact implements formats.Resolver: the first planned member that holds the file serves it.
func (p *memberResolver) Artifact(ctx context.Context, rq *formats.Request, path formats.Path, info formats.PathInfo, w http.ResponseWriter) error {
	for _, pm := range p.plan(path, info).Members {
		mrq, err := rq.Member(p.h.at(pm.Member).repo)
		if err != nil {
			return err
		}
		if pm.Tier != formats.TierLocal {
			if err = p.h.Remote().Artifact(ctx, mrq, path, formats.Digests{}, w); errs.IsMemberMiss(err) {
				continue
			}
			return err
		}
		it, ok, err := p.h.Items().Stat(ctx, pm.Member, path)
		if err != nil {
			return err
		}
		if ok {
			return p.h.Items().Serve(ctx, mrq, w, it, formats.ServeStored)
		}
	}
	return errs.NotFoundBecause("no member holds the file")
}

// Metadata implements formats.Resolver: the documents of the planned members, merged by the format's own adapter.
func (p *memberResolver) Metadata(ctx context.Context, rq *formats.Request, path formats.Path, info formats.PathInfo, variant string) (*formats.Merged, error) {
	va := p.h.f.Virtual()
	var parts []formats.MemberDocument
	for _, pm := range p.plan(path, info).Members {
		part := formats.MemberDocument{Member: pm.Member, Tier: pm.Tier, Position: pm.Position}
		if pm.Tier == formats.TierLocal {
			doc, _, found, err := va.LocalDocument(ctx, rq, pm.Member, path, variant)
			if err != nil {
				return nil, err
			}
			if !found {
				continue
			}
			part.Doc = doc
		} else {
			mrq, err := rq.Member(p.h.at(pm.Member).repo)
			if err != nil {
				return nil, err
			}
			d, err := p.h.Remote().Metadata(ctx, mrq, path, variant)
			if errs.IsMemberMiss(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if part.Doc, err = d.Bytes(ctx); err != nil {
				return nil, err
			}
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return nil, errs.NotFoundBecause("no member holds the document")
	}
	return mergeResolver{va: va, parts: parts}.Metadata(ctx, rq, path, info, variant)
}

// virtualOf is a Host of the virtual class with the options o over member, which keeps its own items, rows and upstream; the two share
// the member's data port, as repositories of one installation do.
func (r *run) virtualOf(o HostOptions, member *Host) *Host {
	res := &memberResolver{}
	o.Class, o.RepoID, o.RepoKey, o.Resolver, o.Data = formats.Virtual, virtualRepoID, "virtual", res, member.opts.Data
	o.members, o.Members = []*Host{member}, []repository.Repository{*member.repo}
	res.h = NewHost(r.f, o)
	return res.h
}

// virtualRepoID keeps the virtual Host's rows in a shared data port apart from its member's.
const virtualRepoID = 9000
