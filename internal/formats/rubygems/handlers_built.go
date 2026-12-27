package rubygems

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/qname"
)

// What a client reads of a built index (R-GEMS-020): versions, names and the specs files of a virtual repository and of a remote with
// delivery rules, served from the stored build.
//
//	request ─▶ the caller's read of the members ─▶ the remote members' versions brought up to date (their engines) ─▶ fingerprint
//	        ─▶ a build:  served as stored (ETag, Repr-Digest, Range), asked for again when the members moved on since
//	        │  a build made before a remote member's versions were stored: asked for at once and waited for as if none were there; the
//	        │            old one is served when it does not come in time
//	        │  none:     asked for; the request waits up to buildWait, then 503 with Retry-After
//	        └─ a caller whose names are filtered, or an endpoint that exposes a part: versions and names written from the build's state
//	           with the names and versions it may not see left out, without ETag, Repr-Digest and Range; no specs file (Q-GEMS-52)

// buildWait is how long a request without a build waits for the first one: below Bundler's timeout of 10 s [V-doc]. A variable so that
// a unit test waits a fraction of it.
var buildWait = 8 * time.Second

// buildPoll is how often a waiting request reads the build's row.
const buildPoll = 250 * time.Millisecond

// buildRetry is the Retry-After of a request that found no build in time, or one whose build failed.
const buildRetry = time.Minute

// handleBuilt is GET and HEAD of versions, names and a specs file of a repository that serves a build (builds).
func (f *Format) handleBuilt(ctx context.Context, rq *formats.Request, w http.ResponseWriter, contentType string) error {
	frq, show, refresh, err := f.builtAccess(ctx, rq)
	if err != nil {
		return err
	}
	file := rq.Path.Path
	if show != nil && file != pathVersions && file != pathNames {
		return errs.NotFoundBecause("the specs files of " + rq.Repo.Name.String() + " are served to a caller who may read every gem of it, " +
			"through no rule that narrows the gems; Bundler and gem install read the compact index")
	}
	b, err := currentBuild(ctx, frq, refresh)
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	if show != nil {
		return serveBuiltFiltered(ctx, w, rq, st, b, show)
	}
	blob, ok := b.Files[file]
	if !ok {
		return notFound("file " + file)
	}
	doc := &formats.RemoteDocument{
		Digest: blob.SHA256, Size: blob.Size,
		Open:      func(ctx context.Context) (io.ReadCloser, error) { return st.OpenBlob(ctx, blob, 0, blob.Size) },
		OpenRange: func(ctx context.Context, off, n int64) (io.ReadCloser, error) { return st.OpenBlob(ctx, blob, off, n) },
	}
	return serveStored(ctx, w, rq, doc, contentType)
}

// shown decides what a caller whose names are filtered is shown of a build: per name the entries it may see in the member the name is
// served from. nil entries leave the name out.
type shown func(member int64, name string, es []index.Entry) []index.Entry

// builtAccess decides a caller's read of a build (R-GEMS-020, R-AUTHZ-016): the members it may read (the plan of the request, of the
// repository itself for a remote) and on each whether every name or some; show is nil for a caller who reads every member whole through
// an endpoint that exposes everything, whose answer is the stored file. refresh are the requests the remote members' versions are
// brought up to date through. A caller who reads no member gets the refusal of the path. The request returned decides the populate check
// of the remote members' versions anywhere in each (formats.Request.WithRepositoryFill), since a filtered caller's grants name gems.
func (f *Format) builtAccess(ctx context.Context, rq *formats.Request) (*formats.Request, shown, []*formats.Request, error) {
	rq = rq.WithRepositoryFill()
	readable := map[int64]qname.Repo{}
	var refresh []*formats.Request
	if rq.Repo.Class == formats.Remote {
		readable[rq.RepoRef().ID] = rq.Repo.Name
		refresh = append(refresh, rq)
	} else {
		plan, err := rq.Host.Resolver().Plan(ctx, rq, rq.Path, f.Classify(rq.Path))
		if err != nil {
			return nil, nil, nil, err
		}
		if !plan.Admitted {
			return nil, nil, nil, plan.Unknown(notFound("file " + rq.Path.Path))
		}
		for _, pm := range plan.Members {
			mrq, ok, err := memberRequest(rq, pm.Member.Name)
			if err != nil {
				return nil, nil, nil, err
			}
			if !ok {
				continue
			}
			readable[pm.Member.ID] = pm.Member.Name
			if pm.Tier == formats.TierRemote {
				refresh = append(refresh, mrq)
			}
		}
	}
	keys := slices.Collect(func(yield func(qname.Repo) bool) {
		for _, k := range readable {
			if !yield(k) {
				return
			}
		}
	})
	scope, err := rq.Host.Resolver().ReadScope(ctx, rq, keys)
	if err != nil {
		return nil, nil, nil, err
	}
	all, some := true, false
	for id, key := range readable {
		switch scope.Shape(key) {
		case formats.ReadAll:
			some = true
		case formats.ReadRows:
			all, some = false, true
		default:
			all = false
			delete(readable, id)
		}
	}
	if !some {
		if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: rq.Path.Path, Actions: []formats.Action{formats.ActionRead}}); err != nil {
			return nil, nil, nil, err
		}
		return nil, nil, nil, notFound("gem the caller may read")
	}
	for _, m := range buildMembers(rq) {
		if _, ok := readable[m.Ref.ID]; !ok {
			all = false
		}
	}
	view := endpointView(rq)
	if all && view == nil {
		return rq, nil, refresh, nil
	}
	return rq, func(member int64, name string, es []index.Entry) []index.Entry {
		key, ok := readable[member]
		if !ok || (view != nil && !view.Package(name)) || (scope.Shape(key) == formats.ReadRows && !scope.MayRead(key, name, "")) {
			return nil
		}
		if view == nil {
			return es
		}
		var out []index.Entry
		for _, e := range es {
			if view.Version(name, e.Version) {
				out = append(out, e)
			}
		}
		return out
	}, refresh, nil
}

// endpointView is the exposure of the request's endpoint (R-EP-018): nil when it exposes everything; an endpoint with rules whose view is
// missing exposes nothing. The repository's delivery rules are not part of it: the build applied them.
func endpointView(rq *formats.Request) formats.ExposureView {
	if rq.Endpoint.Exposure == nil && rq.Endpoint.Rules {
		return hidesAll{}
	}
	return rq.Endpoint.Exposure
}

type hidesAll struct{}

func (hidesAll) Package(string) bool         { return false }
func (hidesAll) Version(string, string) bool { return false }

// currentBuild is the build a request is served from (R-GEMS-020): the stored build, asked for again when the members' state moved on
// since (the old one is served meanwhile; a change of a local member, a setting or a claim asked for its build itself, Q-GEMS-19940);
// without one, the build is asked for and the request waits for it up to buildWait, then answers 503. The remote members' versions are
// brought up to date through refresh first, so that the state the build is asked for is current: a member whose upstream fails, or that
// the caller may not fill, keeps what it stored.
func currentBuild(ctx context.Context, rq *formats.Request, refresh []*formats.Request) (rows.Build, error) {
	for _, mrq := range refresh {
		_, err := mrq.Host.Remote().Metadata(ctx, mrq, formats.Path{Path: pathVersions}, "")
		if err != nil && ctx.Err() == nil && (errs.IsMemberFailure(err) || errs.IsMemberMiss(err)) {
			err = nil
		}
		if err != nil {
			return rows.Build{}, err
		}
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return rows.Build{}, err
	}
	claims, err := st.ClaimsFingerprint(ctx)
	if err != nil {
		return rows.Build{}, err
	}
	br := BuildRepoOf(rq)
	states, err := readStates(ctx, st, br.Members)
	if err != nil {
		return rows.Build{}, err
	}
	fp, _ := fingerprint(br, claims, states)
	id := rq.RepoRef().ID
	asked := false
	ask := func(now bool) error {
		if asked {
			return nil
		}
		asked = true
		return st.RequestBuild(ctx, id, now)
	}
	deadline := time.Now().Add(buildWait)
	for {
		b, found, err := st.Build(ctx, id)
		switch {
		case err != nil:
			return rows.Build{}, err
		case found && b.Built() && (b.Fingerprint == fp || b.Failed == fp || !lacksMember(b, states) || !time.Now().Before(deadline)):
			if b.Fingerprint != fp {
				err = ask(false)
			}
			return b, err
		case found && !b.Built() && b.Failed == fp:
			return rows.Build{}, errs.E(errs.Unavailable, errs.CodeUnavailable,
				"The index of "+rq.Repo.Name.String()+" could not be built: "+b.Failure, errs.WithRetryAfter(buildRetry))
		}
		if !asked {
			// The build is read again at once: a job that ran in the ask's own call has stored it.
			if err := ask(true); err != nil {
				return rows.Build{}, err
			}
			continue
		}
		if !time.Now().Before(deadline) {
			return rows.Build{}, errs.E(errs.Unavailable, errs.CodeUnavailable,
				"The index of "+rq.Repo.Name.String()+" is being built; try again in a minute.", errs.WithRetryAfter(buildRetry))
		}
		t := time.NewTimer(buildPoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return rows.Build{}, ctx.Err()
		case <-t.C:
		}
	}
}

// serveBuiltFiltered answers versions or names of a build to a caller whose names are filtered (Q-GEMS-52): written from the build's state
// while it is sent, a line per piece of a name with the entries the caller may see, without ETag, Repr-Digest and Range. A name with an
// entry left out carries zeroMD5, since its info as served to the caller is not its member's (Q-GEMS-25): a piece with more to come does so
// too, before that is known, and a client keeps the MD5 of the name's last line (Q-GEMS-56).
func serveBuiltFiltered(ctx context.Context, w http.ResponseWriter, rq *formats.Request, st Store, b rows.Build, show shown) error {
	blob, ok := b.Files[rows.BuildState]
	if !ok {
		return notFound("file " + rq.Path.Path)
	}
	rc, err := st.OpenBlob(ctx, blob, 0, blob.Size)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	h := w.Header()
	h.Set("Content-Type", mediaText)
	h.Set("Cache-Control", docCacheControl)
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	out := bufio.NewWriterSize(w, 64<<10)
	versions := rq.Path.Path == pathVersions
	if versions {
		_, _ = out.WriteString(index.VersionsHeader(b.CreatedAt))
	} else {
		_, _ = out.WriteString(index.Separator + "\n")
	}
	f := builtFilter{show: show, versions: versions}
	err = walkState(ctx, rc, func(l stateLine) error {
		line, err := f.line(l)
		if err != nil {
			return err
		}
		_, err = out.WriteString(line)
		return err
	})
	if err != nil {
		return err
	}
	return out.Flush()
}

// builtFilter writes the lines of versions, or of names, of a filtered caller from the pieces of a state in their order.
type builtFilter struct {
	show     shown
	versions bool
	// Of the name whose pieces are read: cut says that an entry was left out, listed that names has it, more that a piece follows.
	cut, listed, more bool
}

// line is what a piece of the state adds to the document, "" for nothing.
func (f *builtFilter) line(l stateLine) (string, error) {
	if !f.more {
		f.cut, f.listed = false, false
	}
	f.more = l.More
	all, err := stateEntries(l.Entries)
	if err != nil {
		return "", err
	}
	es := f.show(l.Member, l.Name, all)
	f.cut = f.cut || len(es) < len(all)
	switch {
	case len(es) == 0 || !f.versions && f.listed:
		return "", nil
	case !f.versions:
		f.listed = true
		return l.Name + "\n", nil
	}
	md5 := l.MD5
	if f.cut || l.More {
		md5 = zeroMD5
	}
	return index.VersionsLine{Name: l.Name, Versions: es, MD5: md5}.String() + "\n", nil
}
