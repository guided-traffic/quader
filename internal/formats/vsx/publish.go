package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
)

// The publish of a local repository (R-VSX-027, R-VSX-028), as `ovsx publish` sends it:
//
//	GET  api/version         ─▶ {"version":"1.5.0"}, the route's constant answer (Q-VSX-110): the token travels in the header alone
//	GET  api/-/size-limit    ─▶ {"maxSize"}, for a caller who may deploy
//	POST api/-/publish       ─▶ the body spooled, at most maxVSIXBytes ─▶ the archive and its identity (checks.go) ─▶ deploy on the name
//	                            ─▶ once per version and platform ─▶ ownership ─▶ shadowing of a first publish
//	                            ─▶ the commit, whose hook (hooks.go) runs again under the name's lock what makes it safe
//	                            ─▶ 201, Location, the version's document; a repeat of the same bytes answers the same

// pathPublish is the route of a publish, which the screen's upload uses too.
const (
	pathPublish   = "api/-/publish"
	pathSizeLimit = "api/-/size-limit"
)

var _ formats.ScreenPublisher = (*Format)(nil)

// ScreenPublish implements [formats.ScreenPublisher]: the page's upload sends a .vsix to the publish route (R-VSX-029); the format takes
// no second file and no deploy by path.
func (f *Format) ScreenPublish() (pkg, symbols string) { return pathPublish, "" }

// upload travels from the publish through the item store to OnCommit as the payload of the commit.
type upload struct {
	published
	// repoKey names the repository in the audit event, "<project>/<key>".
	repoKey       string
	shadowing     shadowing
	shadowSkipped bool
}

// handleSizeLimit is GET api/-/size-limit?namespace=&extension=: the bound ovsx holds a .vsix to before it sends one, for a caller who may
// deploy; where the query names an extension, who may deploy to it.
func (f *Format) handleSizeLimit(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	rq, err := writeTarget(ctx, rq)
	if err != nil {
		return err
	}
	t := formats.Target{Path: pathPublish, Actions: []formats.Action{formats.ActionDeploy}}
	q := rq.URL.Query()
	if e, ok := extensionOf(q.Get("namespace"), q.Get("extension")); ok {
		t.Package, t.Path = e.id(), e.document()
	}
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return err
	}
	return writeJSON(rq, w, struct {
		MaxSize int64 `json:"maxSize"`
	}{maxVSIXBytes})
}

// handlePublish is POST api/-/publish with the .vsix as the body, chunked or with a length (R-VSX-027): 201 with the version's URL and
// document. A token in the query never reaches it: the authentication stage refuses it (Q-VSX-112). A virtual stores in its deploy target and answers with its own addresses (R-VSX-032).
func (f *Format) handlePublish(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	st, err := portOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	links := rq.Host.Links(rq)
	if rq, err = writeTarget(ctx, rq); err != nil {
		return err
	}
	if rq.ContentLength > maxVSIXBytes {
		return vsixTooLarge(rq.ContentLength)
	}
	sp, err := rq.Host.Ingest().Spool(ctx, rq, &boundedBody{r: rq.Body}, formats.IngestOptions{MediaType: mediaVSIX, Length: rq.ContentLength})
	if err != nil {
		return bodyError(err)
	}
	p, err := f.readPublished(ctx, sp)
	if err != nil {
		return err
	}
	if err := f.store(ctx, rq, st, sp, p); err != nil {
		return err
	}
	return answerPublished(ctx, rq, w, st, links.Repository(), p)
}

// store runs the checks of every publish and commits the .vsix; nil for the same bytes stored before.
func (f *Format) store(ctx context.Context, rq *formats.Request, st Store, sp formats.Spooled, p published) error {
	repo, id := rq.RepoRef(), p.loc.ext.id()
	target := deployTarget(p.loc)
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	var sum [32]byte
	copy(sum[:], sp.Digests().SHA256)
	if repeat, err := admit(ctx, st, nil, repo.ID, p.loc, sum); err != nil || repeat {
		return err
	}
	live, _, err := rq.Host.Packages().Versions(ctx, repo, id)
	if err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	shadow, skipped, err := shadowCheck(ctx, rq, id, formats.OwnVersions(live))
	if err != nil {
		return err
	}
	_, err = rq.Host.Ingest().Commit(ctx, rq, sp, formats.Commit{
		Path: formats.Path{Path: p.loc.stored()}, MediaType: mediaVSIX, CreateOnly: true,
		Payload:    &upload{published: p, repoKey: rq.Repo.Name.String(), shadowing: shadow, shadowSkipped: skipped},
		Inspection: &formats.Inspection{Package: id, Version: p.loc.version, Properties: map[string]string{propPlatform: string(p.loc.platform)}},
	})
	if err != nil {
		// A version another publish stored meanwhile is the once-rule's to answer: the same bytes are a repeat.
		repeat, aerr := admit(ctx, st, nil, repo.ID, p.loc, sum)
		if aerr != nil {
			return aerr
		}
		if !repeat {
			return err
		}
	}
	return nil
}

// deployTarget is the write of a version's .vsix.
func deployTarget(l location) formats.Target {
	return formats.Target{Package: l.ext.id(), Version: l.version, Path: l.stored(), Actions: []formats.Action{formats.ActionDeploy}}
}

// answerPublished answers a publish: 201, the version's URL and its document as R-VSX-010 renders it. A caller who may deploy and not
// read learns of the version it published and of no other. repo is the address the client publishes to.
func answerPublished(ctx context.Context, rq *formats.Request, w http.ResponseWriter, st Store, repo string, p published) error {
	ls, err := st.Extensions(ctx, nil, rq.RepoRef().ID, []string{p.loc.ext.id()})
	if err != nil {
		return err
	}
	at := -1
	if len(ls) == 1 {
		at = slices.IndexFunc(ls[0].Versions, func(v rows.Version) bool {
			return v.Version == p.loc.version && v.Platform == string(p.loc.platform)
		})
	}
	if at < 0 {
		return errs.E(errs.Conflict, errs.CodeConflict, "Extension "+versionName(p.loc)+" was removed while its publish was answered.")
	}
	l := ls[0]
	v := l.Versions[at]
	allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, []string{p.loc.ext.document()})
	if err != nil {
		return err
	}
	kept := []rows.Version{v}
	if len(allowed) == 1 && allowed[0] {
		if ks := keptVersions(rq, l); slices.ContainsFunc(ks, func(k rows.Version) bool { return k.Version == v.Version && k.Platform == v.Platform }) {
			kept = ks
		}
	}
	r, err := newRESTRenderer(ctx, rq, st, listing{Listed: l}, kept)
	if err != nil {
		return err
	}
	r.repo = repo
	tp := ""
	if p.loc.platform != platform.Universal {
		tp = string(p.loc.platform)
	}
	ns, name := spelled(l)
	w.Header().Set("Location", r.apiBase(ns, name, tp)+url.PathEscape(v.Version))
	return writeResult(w, http.StatusCreated, r.object(l, kept, v, objectOptions{tp: tp, links: true, downloads: true}))
}

// writeResult writes the JSON answer of a write.
func writeResult(w http.ResponseWriter, status int, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	h := w.Header()
	h.Set("Content-Type", mediaJSON)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}

// boundedBody is a request's body held to maxVSIXBytes: the byte past it ends the read with the bound's 413, so the spool never holds more.
type boundedBody struct {
	r io.Reader
	n int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	if int64(len(p)) > maxVSIXBytes-b.n+1 {
		p = p[:maxVSIXBytes-b.n+1]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	if b.n > maxVSIXBytes {
		return 0, vsixTooLarge(b.n)
	}
	return n, err
}

func vsixTooLarge(n int64) error {
	return tooLarge(errs.BoundVsixBytes, maxVSIXBytes, n, "The .vsix is larger than "+strconv.Itoa(maxVSIXBytes)+" bytes.")
}

// bodyError is the refusal of a body that could not be read to its end.
func bodyError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The request ended before the .vsix was complete.", errs.WithCause(err),
			errs.WithRetryAfter(time.Second))
	}
	return err
}

// shadowing is what the shadowing check found of a name's first publish, for the audit event of the commit.
type shadowing struct {
	undetermined bool
	shadowed     []rows.ShadowPair
}

// shadowCheck is the shadowing check of a name's first publish (R-REPO-048), with no transaction open. skipped says that the repository
// held a live version, so nothing was asked: the commit must not find the publish to be the first one then.
func shadowCheck(ctx context.Context, rq *formats.Request, name string, live int) (found shadowing, skipped bool, err error) {
	if live > 0 {
		return shadowing{}, true, nil
	}
	out, err := rq.Host.Resolver().ShadowCheck(ctx, rq, name)
	if err != nil {
		return shadowing{}, false, err
	}
	if !out.Proceed {
		if out.Refusal != nil {
			return shadowing{}, false, out.Refusal
		}
		return shadowing{}, false, errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
			"Whether a remote repository serves "+name+" could not be determined; try again.", errs.WithRetryAfter(out.RetryAfter))
	}
	s := shadowing{undetermined: out.Undetermined}
	for _, x := range out.Shadowed {
		s.shadowed = append(s.shadowed, rows.ShadowPair{Virtual: x.Virtual, Remote: x.Remote})
	}
	return s, false, nil
}

// retryLater is the 503 of a publish whose name lost its last version while it ran: the shadowing check was not asked.
func retryLater(name string) error {
	return errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable,
		name+" lost its last version while this publish ran; try again.", errs.WithRetryAfter(time.Second))
}
