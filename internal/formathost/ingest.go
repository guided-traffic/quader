package formathost

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/api/edge"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/uploads"
)

// spooled adapts a spooled body to formats.Spooled and remembers the digests the
// protocol announced, which the commit stores as the item's declared digests.
type spooled struct {
	s      *items.Spooled
	expect items.Expected
	// held is the assembled upload session s is the blob of (UploadSessions.Held, ADR-537): the commit that takes s ends it.
	held *uploads.HeldBlob
}

// close closes the spool, or the held session's blob and data key.
func (p *spooled) close() {
	if p.held != nil {
		p.held.Close()
		return
	}
	_ = p.s.Close()
}

var _ formats.Spooled = (*spooled)(nil)

func (p *spooled) Digests() formats.Digests {
	return formats.Digests{
		SHA256: append([]byte(nil), p.s.SHA256[:]...), SHA512: append([]byte(nil), p.s.SHA512[:]...),
		SHA1: append([]byte(nil), p.s.SHA1[:]...), MD5: append([]byte(nil), p.s.MD5[:]...),
	}
}

func (p *spooled) Size() int64 { return p.s.Size }

func (p *spooled) Open() (io.ReadCloser, error) { return io.NopCloser(p.s.Reader()), nil }

func (p *spooled) ReaderAt() (io.ReaderAt, error) {
	ra, ok := p.s.Section(0, p.s.Size).(io.ReaderAt)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The spooled body cannot be read at an offset.")
	}
	return ra, nil
}

// commitPayload is what travels from Ingest().Commit through the item store's
// CommitSpec.Payload to the hook: the request the commit belongs to, and the
// format's own inspection and payload.
type commitPayload struct {
	req        *formats.Request
	inspection *formats.Inspection
	payload    any
}

type ingestor struct{ h *Host }

// Spool implements [formats.Ingestor]: the repository's upload limit, the body
// length, the announced digests, one pass (R-STOR-004).
func (i ingestor) Spool(ctx context.Context, rq *formats.Request, body io.Reader, o formats.IngestOptions) (formats.Spooled, error) {
	limit, err := files.MaxUpload(*rq.Repo)
	if err != nil {
		return nil, err
	}
	// The properties of the header, and `annotate` for them, before a byte of the body is read (R-STOR-009).
	if st := stateOf(rq); st != nil {
		if _, err := i.h.deployProperties(ctx, rq, st); err != nil {
			return nil, err
		}
	}
	if o.MaxSize > 0 && (limit == 0 || o.MaxSize < limit) {
		limit = o.MaxSize
	}
	declared := o.Length
	if declared <= 0 {
		declared = -1 // unknown: the spool reads to the end (Q-ARCH-264)
	}
	if err := i.h.admitQuota(ctx, rq, *rq.Repo, declared); err != nil {
		return nil, err
	}
	exp := items.Expected{SHA256: o.Expect.SHA256, SHA512: o.Expect.SHA512, SHA1: o.Expect.SHA1, MD5: o.Expect.MD5}
	// the caller's bodies in flight share a part of the replica's spool (H-14)
	sp, err := i.h.o.Items.Spool(ctx, body, items.IngestOptions{
		ContentLength: declared, MaxSize: limit, Expect: exp, Caller: blob.UploaderOf(rq.Subject.UploaderKey()),
	})
	if err != nil {
		return nil, err
	}
	s := &spooled{s: sp, expect: exp}
	if st := stateOf(rq); st != nil {
		st.track(s)
	} else {
		_ = sp.Close()
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	return s, nil
}

// Bound implements [formats.Ingestor]: the repository's upload limit and the system's, as Spool takes them, counted as the body's bytes
// are read.
func (i ingestor) Bound(_ context.Context, rq *formats.Request, body io.Reader, length int64) (io.Reader, error) {
	limit, err := files.MaxUpload(*rq.Repo)
	if err != nil {
		return nil, err
	}
	if length <= 0 {
		length = -1
	}
	return i.h.o.Items.Bound(body, items.IngestOptions{ContentLength: length, MaxSize: limit})
}

// Stored implements [formats.Ingestor]: the digests of a live file of the request's repository, as Stat read them, stand for its
// content (blob.Hashed). The blob is live while the file is, so the commit's link round finds its row and writes no object; a blob a
// collection took meanwhile fails the commit, because a spool of digests has no bytes to write.
func (i ingestor) Stored(ctx context.Context, rq *formats.Request, it formats.Item) (formats.Spooled, error) {
	gone := errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	hd, ok := it.Handle.(handle)
	if !ok || it.Folder || it.Ref.Repo.ID != repoRef(*rq.Repo).ID || hd.it.Kind != items.KindFile || hd.it.ContentStatus != "ok" {
		return nil, gone
	}
	st := stateOf(rq)
	if st == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	if err := i.h.handsOutItem(st, it); err != nil {
		return nil, err
	}
	if err := i.h.admitQuota(ctx, rq, *rq.Repo, hd.it.Size); err != nil {
		return nil, err
	}
	d := blob.Digests{SHA256: hd.it.Digest, Size: hd.it.Size}
	copy(d.SHA1[:], hd.it.SHA1)
	copy(d.MD5[:], hd.it.MD5)
	copy(d.SHA512[:], hd.it.SHA512)
	s := &spooled{s: blob.Hashed(d)}
	st.track(s)
	return s, nil
}

// Link implements [formats.Ingestor]: the commit of an item with the content of the item named by from, with no body (R-STOR-008).
// The host resolves the source repository by its name, finds the item (through the members of a virtual repository, in order), and
// checks it: a live file whose blob the store serves, with no download block of the vulnerability scanning, and readable by the
// request's subject on a fresh index. Everything else is errs.NotFound, the answer for an item that does not exist, so a name or a
// path tells a caller nothing about a repository it may not read. The size and the digests are those of the blob row, read with the
// item. The commit runs as Commit does, on the same state of the request, held to the same decisions.
func (i ingestor) Link(ctx context.Context, rq *formats.Request, from formats.SourceRef, c formats.Commit) (formats.Committed, error) {
	st := stateOf(rq)
	if st == nil {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	if len(c.Companions) > 0 {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "A linked commit takes no companions.")
	}
	if _, err := i.h.deployProperties(ctx, rq, st); err != nil {
		return formats.Committed{}, err
	}
	src, err := i.h.linkSource(ctx, rq, from)
	if err != nil {
		return formats.Committed{}, err
	}
	props, err := i.h.decided(ctx, rq, st, c)
	if err != nil {
		return formats.Committed{}, err
	}
	// A link adds the content's size to the target's gross figure as an upload does (R-STOR-029, R-STOR-008).
	if err := i.h.admitQuota(ctx, rq, *rq.Repo, src.Size); err != nil {
		return formats.Committed{}, err
	}
	var d blob.Digests
	d.SHA256, d.Size = src.Digest, src.Size
	copy(d.SHA1[:], src.SHA1)
	copy(d.MD5[:], src.MD5)
	copy(d.SHA512[:], src.SHA512)
	res, err := i.h.o.Items.CommitLinked(ctx, items.CommitSpec{
		Repo: *rq.Repo, Path: c.Path, MediaType: c.MediaType,
		Origin: items.OriginUpload, CreateOnly: c.CreateOnly, MayOverwrite: c.MayOverwrite, MayReplace: c.MayReplace,
		Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
		Payload: &commitPayload{req: rq, inspection: c.Inspection, payload: c.Payload},
		Extra: func(ctx context.Context, tx meta.Tx, _ items.Ref) error {
			return st.record(ctx, tx, i.h.o.Decider, rq.Subject)
		},
		BeginCommit: func() { httpserver.BeginCommit(ctx) }, Properties: props,
	}, d)
	if errors.Is(err, items.ErrOverwriteDenied) {
		denied := c.Path.Path
		var od *items.OverwriteDeniedError
		if errors.As(err, &od) {
			denied = od.Path
		}
		return formats.Committed{}, errs.E(errs.Forbidden, errs.CodeForbidden,
			"The action overwrite is not permitted on "+rq.Repo.Name.String()+"/"+denied+".")
	}
	if err != nil {
		return formats.Committed{}, err
	}
	st.tellInFront(rq)
	if from.Mount && res.Created && src.RepoID != rq.Repo.NumericID() {
		// The source's log says who took the content; it does not say into which repository (R-OCI-012).
		i.h.o.Items.Served(ctx, items.ServedEvent{
			Item: src, Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx),
			Endpoint: rq.Subject.Endpoint, Delivery: items.DeliveryMount, Unit: i.h.downloadUnit(rq, src.Path),
		})
	}
	return formats.Committed{
		Item:    formats.ItemRef{ID: res.Item.ID, Repo: repoRef(*rq.Repo), Path: c.Path.Path},
		Created: res.Created, Overwritten: res.Overwritten, Identical: !res.Created,
	}, nil
}

// SourceRouter is the routing of a virtual repository (claims, pin rules, member patterns) as the link of a virtual source needs it;
// *repository.Routing implements it, and the composition root binds it as Deps.Refusal (a compile-time assertion in internal/app). Without it
// a virtual source is not linked. The derived request of the source carries the endpoint's name and no exposure view: the source is
// decided by the caller's index, and the exposure of the endpoint the mount arrived on is the target's.
type SourceRouter interface {
	Route(ctx context.Context, virtual repository.Repository, req repository.RouteRequest) (repository.Route, error)
}

// linkSource resolves the source of a link and checks what R-STOR-008 asks of it. The read of the source is decided as a read of
// that repository is: through [Host.Authorize] on a request derived for the source (the decision, the repository's include and
// exclude patterns and, for a remote repository, the refusal of a name a global claim covers), and for a virtual repository through
// the routing of the name and the per-member read check the virtual engine makes (R-AUTHZ-009 rules 2 and 3); the item found is then
// asked what its download would answer ([Host.linkable]), so a link can never check less than a read. The source must be a repository
// of the format of the target. Everything else is errs.NotFound.
func (h *Host) linkSource(ctx context.Context, rq *formats.Request, from formats.SourceRef) (items.Item, error) {
	gone := errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	if h.o.Repos == nil {
		return items.Item{}, errs.E(errs.Internal, errs.CodeInternal, "This host cannot resolve a repository by name.")
	}
	repo, err := h.o.Repos.ByName(ctx, from.Repo)
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return items.Item{}, gone
		}
		return items.Item{}, err
	}
	f, known := h.o.Formats(repo.Format)
	if !known || repo.Format != rq.Repo.Format || repo.Lifecycle == repository.Deleting || repo.Disabled {
		return items.Item{}, gone
	}
	// The read decision is the caller's on the named repository, on an index that knows it, before the item is looked up.
	idx, err := h.o.Decider.Begin(ctx, rq.Subject, from.Repo)
	if err != nil {
		// A replica whose authorization state has not learned the repository, or cannot confirm itself, refuses as every other refusal does:
		// the fallback of a mount is always safe, and a 5xx here would tell a repository that was just created from one that does not exist.
		if e, ok := errs.As(err); ok && (e.Code == errs.CodeAuthzStale || e.Code == errs.CodeAuthzEpochUnknown) {
			return items.Item{}, gone
		}
		return items.Item{}, err
	}
	info := f.Classify(formats.Path{Path: from.Path})
	srq := &formats.Request{
		Request: rq.Request, Repo: &repo, Route: &formats.Route{Name: "link.source", Kind: formats.Download},
		Subject: rq.Subject, Index: idx, Endpoint: formats.EndpointFacts{Name: rq.Endpoint.Name}, Host: h, Log: rq.Log,
	}
	read := formats.Target{Package: info.Package, Path: from.Path, Actions: []formats.Action{formats.ActionRead}}
	if err := h.Authorize(ctx, srq, read); err != nil {
		if k := errs.KindOf(err); k == errs.NotFound || k == errs.Forbidden || k == errs.Unauthenticated {
			return items.Item{}, gone
		}
		return items.Item{}, err
	}
	// A source with more than one spelling (a Docker Hub remote's `nginx` and `library/nginx`) is decided on each: an exclusion written for
	// either holds for a link (Q-OCI-129). PathsAllowed asks the decision point, the patterns and the claims and writes no audit event.
	sp := formats.CapabilitiesOf(f).SourceSpeller
	if sp != nil {
		for _, alt := range sp.SourceSpellings(upstreamURLOf(repo), formats.Path{Path: from.Path}) {
			ok, err := h.PathsAllowed(ctx, srq, formats.ActionRead, []string{alt.Path})
			if err != nil {
				return items.Item{}, err
			}
			if !ok[0] {
				return items.Item{}, gone
			}
		}
	}
	holders := []repository.Repository{repo}
	if repo.Class == repository.Virtual {
		if holders, err = h.routedMembers(ctx, srq, idx, repo, info.Package, from.Path); err != nil {
			return items.Item{}, err
		}
	}
	for _, m := range holders {
		ref, err := h.liveRef(ctx, repoRef(m))
		if err != nil {
			return items.Item{}, err
		}
		it, found, err := h.heldAt(ctx, srq, sp, m, ref, from.Path)
		if err != nil {
			return items.Item{}, err
		}
		if !found {
			continue
		}
		if it.Kind != items.KindFile || it.ContentStatus != "ok" || it.Block.FindingID != "" {
			return items.Item{}, gone
		}
		if ok, err := h.linkable(ctx, rq, srq, f, m, it); err != nil || !ok {
			if err != nil {
				return items.Item{}, err
			}
			return items.Item{}, gone
		}
		return it, nil
	}
	return items.Item{}, gone
}

// linkable reports whether a download of the held item by the caller would be served at once (R-STOR-008): the format's serve-time
// check and the checks of the serve point (the malware gate, the vulnerability block, the holder's delivery rules, the signature gate),
// decided as a pull through the source decides them, with nothing recorded and nothing waited for (sgate.Serve.Hold, the question
// /files/ asks for a screen). A refusal and a check still pending both make the item not linkable, so a link never takes content its
// caller could not pull from the source at that moment. The format's check is asked of every source, the target's own repository
// included, because it decides per path.
// The checks of the serve point are not asked when the holder is the target itself: the link adds nothing its own serve point does
// not decide.
func (h *Host) linkable(ctx context.Context, rq, srq *formats.Request, f formats.Format, holder repository.Repository, it items.Item) (bool, error) {
	ref := repoRef(holder)
	if err := f.ServeCheck(ctx, h, ref, formats.ItemRef{ID: it.ID, Repo: ref, Path: it.Path, Facts: it.Facts}, formats.ServeStored); err != nil {
		if k := errs.KindOf(err); k == errs.NotFound || k == errs.Forbidden {
			return false, nil
		}
		return false, err
	}
	if holder.NumericID() == rq.Repo.NumericID() {
		return true, nil
	}
	srv, err := h.serveOf(ctx, srq, ref, it, true)
	if err != nil {
		return false, err
	}
	code, err := srv.Hold(ctx)
	return code == "", err
}

// heldAt looks the source up in a holder under its path and, for a remote holder, under the holder's own other spellings of it, each
// decided for the caller first: a Docker Hub member keeps the `nginx` a client typed as `library/nginx`, as a pull through the same
// virtual repository maps it per member (Q-OCI-129). Each lookup reads the rows the format's serve check decides on with the item
// (R-ARCH-027), so the check of linkable costs no statement of its own.
func (h *Host) heldAt(ctx context.Context, srq *formats.Request, sp formats.SourceSpeller, m repository.Repository, ref items.RepoRef, path string) (items.Item, bool, error) {
	ref.Facts = serveKeyOf(repoRef(m), formats.Path{Path: path})
	it, found, err := h.o.Items.Live(ctx, ref, path)
	if err != nil || found || sp == nil || m.Class != repository.Remote {
		return it, found, err
	}
	for _, alt := range sp.SourceSpellings(upstreamURLOf(m), formats.Path{Path: path}) {
		ok, err := h.PathsAllowed(ctx, srq, formats.ActionRead, []string{alt.Path})
		if err != nil {
			return items.Item{}, false, err
		}
		if !ok[0] {
			continue
		}
		ref.Facts = serveKeyOf(repoRef(m), alt)
		if it, found, err = h.o.Items.Live(ctx, ref, alt.Path); err != nil || found {
			return it, found, err
		}
	}
	return items.Item{}, false, nil
}

// routedMembers are the members of a virtual source in the order a read consults them: those the routing admits for the name (claims,
// pin rules, the members' patterns) and the caller may use (MemberUsable, unaudited); a remote member also needs that a global claim
// does not refuse the name. A host without the routing fails closed.
func (h *Host) routedMembers(ctx context.Context, srq *formats.Request, idx *authz.Index, v repository.Repository, pkg, path string) ([]repository.Repository, error) {
	router, ok := h.o.Refusal.(SourceRouter)
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The content is not stored.")
	}
	route, err := router.Route(ctx, v, repository.RouteRequest{Name: pkg, Path: path})
	if err != nil {
		return nil, err
	}
	if !route.Admitted {
		return nil, nil
	}
	coord := h.coordinate(srq, formats.Target{Package: pkg, Path: path})
	var out []repository.Repository
	for _, m := range route.Members {
		usable, _ := h.o.Decider.MemberUsableOn(ctx, idx, srq.Subject, m.Name, coord)
		if !usable {
			continue
		}
		if m.Class == repository.Remote && h.o.Refusal != nil && pkg != "" {
			refused, err := h.o.Refusal.RemoteRefused(ctx, m, pkg, &v)
			if err != nil {
				return nil, err
			}
			if refused {
				continue
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// Commit implements [formats.Ingestor]: the item store's one commit with the
// origin Upload. The allowed write decisions of the request are recorded in its
// transaction, after the item row and before the storage hook, where the generic
// layer records them.
func (i ingestor) Commit(ctx context.Context, rq *formats.Request, sp formats.Spooled, c formats.Commit) (formats.Committed, error) {
	return i.commit(ctx, rq, sp, c, nil)
}

// commit is Commit with a step of the caller in the commit transaction, after the recorded write decisions: the upload sessions end
// theirs there, so that the item and the end of the session are one commit (R-STOR-011 Finalize).
func (i ingestor) commit(ctx context.Context, rq *formats.Request, sp formats.Spooled, c formats.Commit, also func(ctx context.Context, tx meta.Tx, ref items.Ref) error) (formats.Committed, error) {
	s, ok := sp.(*spooled)
	if !ok {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "The body was not spooled by this host.")
	}
	st := stateOf(rq)
	if st == nil {
		return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "The request was not prepared by the format dispatcher.")
	}
	// The body has arrived: the commit is held to the request's decisions, and they are decided again on the index of this moment
	// (R-AUTHZ-015, Q-ARCH-225). A request whose body another request spooled (an upload session's last request) reads its properties here.
	props, err := i.h.decided(ctx, rq, st, c)
	if err != nil {
		return formats.Committed{}, err
	}
	companions := make([]items.Companion, len(c.Companions))
	for n, cc := range c.Companions {
		cs, ok := cc.Spooled.(*spooled)
		if !ok {
			return formats.Committed{}, errs.E(errs.Internal, errs.CodeInternal, "The body was not spooled by this host.")
		}
		companions[n] = items.Companion{
			Path: cc.Path, Spooled: cs.s, MediaType: cc.MediaType, Declared: cs.expect, Verified: cs.expect, Generated: cc.Generated,
			Payload: &commitPayload{req: rq, payload: cc.Payload},
		}
	}
	// The upload sessions held for this commit end in its transaction (ADR-537).
	held := heldOf(s, c.Companions)
	// The checksum files the uploader sent before the file are checked in the commit (R-STOR-010).
	pending := i.h.pendingChecksums(rq, s.s)
	res, err := i.h.o.Items.Commit(ctx, items.CommitSpec{
		Repo: *rq.Repo, Path: c.Path, Spooled: s.s, MediaType: c.MediaType, Declared: s.expect, Verified: s.expect, Companions: companions,
		Origin: items.OriginUpload, CreateOnly: c.CreateOnly, MayOverwrite: c.MayOverwrite, MayReplace: c.MayReplace,
		Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx), Endpoint: rq.Subject.Endpoint,
		Payload: &commitPayload{req: rq, inspection: c.Inspection, payload: c.Payload},
		Extra: func(ctx context.Context, tx meta.Tx, ref items.Ref) error {
			if err := st.record(ctx, tx, i.h.o.Decider, rq.Subject); err != nil {
				return err
			}
			if pending != nil {
				if err := pending(ctx, tx, ref); err != nil {
					return err
				}
			}
			for _, hb := range held {
				if err := hb.End(ctx, tx, ref.ID); err != nil {
					return err
				}
			}
			if also != nil {
				return also(ctx, tx, ref)
			}
			return nil
		},
		BeginCommit: func() { httpserver.BeginCommit(ctx) }, Properties: props,
	})
	if errors.Is(err, items.ErrOverwriteDenied) {
		// The path appeared meanwhile: the format passed MayOverwrite=false because
		// it did not hold overwrite when it decided. The path is the one that holds the
		// other content, a companion's when the lead's is free.
		denied := c.Path.Path
		var od *items.OverwriteDeniedError
		if errors.As(err, &od) {
			denied = od.Path
		}
		return formats.Committed{}, errs.E(errs.Forbidden, errs.CodeForbidden,
			"The action overwrite is not permitted on "+rq.Repo.Name.String()+"/"+denied+".")
	}
	if err != nil {
		return formats.Committed{}, err
	}
	for _, hb := range held {
		hb.Done(ctx)
	}
	st.tellInFront(rq)
	out := formats.Committed{
		Item:    formats.ItemRef{ID: res.Item.ID, Repo: repoRef(*rq.Repo), Path: c.Path.Path},
		Created: res.Created, Overwritten: res.Overwritten, Identical: !res.Created,
	}
	for n, cr := range res.Companions {
		out.Companions = append(out.Companions, formats.ItemRef{ID: cr.Item.ID, Repo: repoRef(*rq.Repo), Path: c.Companions[n].Path.Path})
	}
	return out, nil
}

// heldOf are the upload sessions held for a commit (ADR-537): of the lead and the companions, each once. They end in the lead's step
// of the commit transaction, which runs before the companions are linked and rolls back with them; a lead identical to the stored file
// links no companion and still ends them, which a format avoids by committing to a new path (Hugging Face's commit, CreateOnly).
func heldOf(lead *spooled, companions []formats.Companion) []*uploads.HeldBlob {
	var out []*uploads.HeldBlob
	seen := map[uuid.UUID]bool{}
	add := func(s *spooled) {
		if s != nil && s.held != nil && !seen[s.held.ID()] {
			seen[s.held.ID()] = true
			out = append(out, s.held)
		}
	}
	add(lead)
	for _, c := range companions {
		cs, _ := c.Spooled.(*spooled)
		add(cs)
	}
	return out
}

// Close implements [formats.Ingestor].
func (ingestor) Close(sp formats.Spooled) {
	if s, ok := sp.(*spooled); ok {
		s.close()
	}
}

type itemStore struct{ h *Host }

// handle is what Stat read: the item row, kept in formats.Item.Handle.
type handle struct{ it items.Item }

// Stat implements [formats.ItemStore].
func (s itemStore) Stat(ctx context.Context, repo formats.RepoRef, p formats.Path) (formats.Item, bool, error) {
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return formats.Item{}, false, err
	}
	ref, err := s.h.liveRef(ctx, repo)
	if err != nil {
		return formats.Item{}, false, err
	}
	ref.Facts = serveKeyOf(repo, p)
	it, found, err := s.h.o.Items.Live(ctx, ref, p.Path)
	if err != nil {
		return formats.Item{}, false, err
	}
	if !found {
		// A local repository that holds no item at the path holds none for any subject (R-BAS-013).
		if repo.Class == formats.Local {
			bastionmain.NoteMissing(ctx)
		}
		return formats.Item{}, false, nil
	}
	return itemOf(repo, it), true, nil
}

// Check implements [formats.ItemStore]: the three checks of R-SIG-069 decided for the item as for its download, which the malware gate
// asks on a download alone, with their wait and their records, and nothing served or counted (Q-SIG-241). The system read asks none, as
// at Serve. An item asked for under another path than it was read at is judged as a file of the same bytes there, by what its lookup read.
func (s itemStore) Check(ctx context.Context, rq *formats.Request, it formats.Item) error {
	if systemRead(rq) {
		return nil
	}
	row, err := s.row(ctx, it)
	if err != nil {
		return err
	}
	if it.Ref.Path != row.Path {
		row = row.Under(it.Ref.Path)
	}
	_, err = s.h.checks(ctx, rq, it.Ref.Repo, row, true)
	return err
}

// Serve implements [formats.ItemStore]: the format's serve-time check, then the
// conditional headers, Range, Repr-Digest and the streaming of the generic layer,
// and the download statistics.
func (s itemStore) Serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, it formats.Item, mode formats.ServeMode) error {
	return s.serve(ctx, rq, w, it, mode, toClient)
}

// serve is Serve, and for another audience than the client the read of a file the format fetched for itself (fetch_own.go): every check and
// limit of Serve decides it, it records no download, and its bytes come from the store, never by a signed link or a handover. A file
// nobody reads is not opened.
func (s itemStore) serve(ctx context.Context, rq *formats.Request, w http.ResponseWriter, it formats.Item, mode formats.ServeMode, to audience) error {
	if err := s.h.handsOutItem(stateOf(rq), it); err != nil {
		return err
	}
	row, err := s.row(ctx, it)
	if err != nil {
		return err
	}
	// A blob marked missing is looked for again once per interval, and served when its object is back (Q-STOR-153).
	if row, err = s.h.o.Items.Usable(ctx, row); err != nil {
		bastionmain.NoteUnknown(ctx) // a serve-time refusal is never a negative entry (R-BAS-013)
		return err
	}
	if f, ok := s.h.o.Formats(rq.Repo.Format); ok {
		if err := f.ServeCheck(ctx, s.h, it.Ref.Repo, it.Ref, mode); err != nil {
			bastionmain.NoteUnknown(ctx)
			return err
		}
	}
	// The block of the vulnerability scanning comes after the format's own check, so that a version the caller may not
	// read stays the format's 404 (R-VULN-015); every route that serves a stored item passes here: the format's
	// downloads, the remote hit and the cache view, and every tier of virtual resolution.
	if systemRead(rq) {
		// The image scanning's pull is no delivery (system_read.go): no block gate, no download count; its bytes are recorded
		// under the subject system of the repository that served (Q-LIM-66).
		limits.FromContext(ctx).Served(row.RepoID)
		return edge.ServeItem(w, rq.Request, row,
			func(rng *items.Range) (io.ReadCloser, error) { return s.h.o.Items.Open(ctx, row, rng) },
			edge.ServeOptions{Buffer: s.h.o.DownloadBuffer})
	}
	// The malware gate (R-MAL-013), the vulnerability block (R-VULN-015) and the gate of signatures (R-SIG-064), after the format's own
	// check, decided together before one wait (R-SIG-069): an infected blob, a blocked version and an artifact without a verified
	// signature where one is required are refused, and what is not checked yet where a check is required waits. The system read above
	// asks no gate.
	decided, err := s.h.serveChecks(ctx, rq, it.Ref.Repo, row)
	if err != nil {
		bastionmain.NoteUnknown(ctx) // a refusal is never a negative entry (R-BAS-013)
		return err
	}
	// The download limits learn the repository that served (a virtual repository's member, R-LIM-006) and admit a download
	// before its status line (R-LIM-021): what is served says whether it is one (gatesDownload, R-LIM-007, R-LIM-036).
	charge := limits.FromContext(ctx)
	charge.Served(row.RepoID)
	var admit func() error
	if s.h.gatesDownload(rq, string(it.Ref.Repo.Format), row.Path) {
		bastionmain.NoteDownload(ctx) // a Bastion's statement of a HEAD takes no stored file out of the count (Q-BAS-96610)
		admit = func() error { return charge.Admit(ctx) }
	}
	// An object that cannot be opened is returned unwritten: the format's dispatcher answers it, and the remote engine
	// first fills the item of a remote repository again when its object is missing (R-STOR-027). Through a Bastion the
	// status line of an answer this serve counts carries Quader-Bastion-Counted (R-BAS-059, Q-BAS-186).
	o := edge.ServeOptions{Admit: admit, Buffer: s.h.o.DownloadBuffer}
	open := func(rng *items.Range) (io.ReadCloser, error) { return s.h.o.Items.Open(ctx, row, rng) }
	if to == toStore { // every check and limit passed: the object is not opened
		if admit == nil {
			return nil
		}
		return admit()
	}
	if to == toFormat {
		return edge.ServeItem(w, rq.Request, row, open, o)
	}
	if s.h.countsDownload(ctx, rq, row.Path) {
		w = bastionmain.CountingWriter(rq.Request, w)
		o.Served = func() {
			s.h.o.Items.Served(ctx, items.ServedEvent{
				Item: row, Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx),
				Endpoint: rq.Subject.Endpoint, CountStats: true, Unit: s.h.downloadUnit(rq, row.Path),
			})
		}
	}
	// A download whose conditions hold may be answered with a signed link of the object store instead (R-STOR-070), and a Bastion's
	// forward that offered one with a handover per blob (R-STOR-095); a Bastion's request never gets a link.
	s.linkOptions(ctx, rq, it, row, decided, &o)
	s.handoverOptions(ctx, rq, row, decided, &o)
	return edge.ServeItem(w, rq.Request, row, open, o)
}

// RecordDownload implements [formats.ItemStore]: the download statistics, the repository's activity and the audit event of a
// download the format answers itself (R-STOR-015, R-API-079). An item that cannot be read is not counted, nor is the read of a caller who
// may not download it (countsDownload). Through a Bastion the
// count is noted for the marking (R-BAS-059, Q-BAS-186), which reaches the answer when the format records the download before its
// status line, as OCI's remote tag does.
func (s itemStore) RecordDownload(ctx context.Context, rq *formats.Request, it formats.Item) {
	if systemRead(rq) || !s.h.countsDownload(ctx, rq, it.Ref.Path) {
		return // the image scanning's pull counts no download (system_read.go)
	}
	row, err := s.row(ctx, it)
	if err != nil {
		return
	}
	bastionmain.NoteCounted(ctx)
	s.h.o.Items.Served(ctx, items.ServedEvent{
		Item: row, Actor: edge.ActorFrom(caller.PrincipalFrom(ctx)), Source: caller.SourceFrom(ctx),
		Endpoint: rq.Subject.Endpoint, CountStats: true, Unit: s.h.downloadUnit(rq, row.Path),
	})
}

// Open implements [formats.ItemStore].
func (s itemStore) Open(ctx context.Context, it formats.Item) (io.ReadCloser, error) {
	if err := s.h.handsOutItem(stateIn(ctx), it); err != nil {
		return nil, err
	}
	row, err := s.row(ctx, it)
	if err != nil {
		return nil, err
	}
	return s.h.o.Items.Open(ctx, row, nil)
}

// OpenRange implements [formats.ItemStore]: length bytes from offset, as stored (H-11). A ranged read is a transfer of the request
// (usage-and-limits.md R-LIM-007): the download limits learn the repository that served and admit it before the format writes its
// status line, so a xorb meets the byte budgets, the parallel lease and the pacing as a file's download does (R-LIM-021, R-LIM-024).
func (s itemStore) OpenRange(ctx context.Context, it formats.Item, offset, length int64) (io.ReadCloser, error) {
	if offset < 0 || length <= 0 || offset+length > it.Size {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "formathost: a range outside the item's content")
	}
	if err := s.h.handsOutItem(stateIn(ctx), it); err != nil {
		return nil, err
	}
	row, err := s.row(ctx, it)
	if err != nil {
		return nil, err
	}
	charge := limits.FromContext(ctx)
	charge.Served(row.RepoID)
	if err := charge.Admit(ctx); err != nil {
		return nil, err
	}
	return s.h.o.Items.Open(ctx, row, &items.Range{Offset: offset, Length: length})
}

// row returns the item row of a formats.Item: the one Stat read, or a new read for
// an item that was built another way.
func (s itemStore) row(ctx context.Context, it formats.Item) (items.Item, error) {
	if h, ok := it.Handle.(handle); ok {
		return h.it, nil
	}
	if err := formats.RepositoryAllowed(ctx, it.Ref.Repo); err != nil {
		return items.Item{}, err
	}
	ref, err := s.h.liveRef(ctx, it.Ref.Repo)
	if err != nil {
		return items.Item{}, err
	}
	ref.Facts = serveKeyOf(it.Ref.Repo, formats.Path{Path: it.Ref.Path})
	row, found, err := s.h.o.Items.Live(ctx, ref, it.Ref.Path)
	if err != nil {
		return items.Item{}, err
	}
	if !found {
		return items.Item{}, errs.NotFoundBecause("the repository holds no live item at the path") // R-AUTHZ-016
	}
	return row, nil
}

type packageStore struct{ s *packages.Store }

func (p packageStore) Package(ctx context.Context, repo formats.RepoRef, name string) (formats.PackageRow, bool, error) {
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return formats.PackageRow{}, false, err
	}
	row, found, err := p.s.Package(ctx, repo.ID, name)
	if err != nil {
		return formats.PackageRow{}, false, err
	}
	if !found {
		// A local repository that holds no such package holds none for any subject (R-BAS-013).
		if repo.Class == formats.Local {
			bastionmain.NoteMissing(ctx)
		}
		return formats.PackageRow{}, false, nil
	}
	return formats.PackageRow{Ref: packageRef(repo, row.Ref), DisplayName: row.DisplayName, Attributes: row.Attributes}, true, nil
}

func (p packageStore) Versions(ctx context.Context, repo formats.RepoRef, name string) ([]formats.VersionRow, formats.RevSeq, error) {
	if err := formats.RepositoryAllowed(ctx, repo); err != nil {
		return nil, 0, err
	}
	vs, rev, err := p.s.Versions(ctx, repo.ID, name)
	return versionRows(vs), formats.RevSeq(rev), err
}

func (p packageStore) RevSeqs(ctx context.Context, repos []formats.RepoRef, name string) (map[int64]formats.RevSeq, error) {
	ids := make([]int64, len(repos))
	for i, r := range repos {
		if err := formats.RepositoryAllowed(ctx, r); err != nil {
			return nil, err
		}
		ids[i] = r.ID
	}
	revs, err := p.s.RevSeqs(ctx, ids, name)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]formats.RevSeq, len(revs))
	for id, r := range revs {
		out[id] = formats.RevSeq(r)
	}
	return out, nil
}

// upstreamURLOf is the upstream URL of a remote repository, "" for another class.
func upstreamURLOf(repo repository.Repository) string {
	if st, ok := repo.Remote(); ok {
		return st.URL
	}
	return ""
}
