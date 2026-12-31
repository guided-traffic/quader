package huggingface

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// A name the upstream moved (R-HF-002, Q-HF-7510). The Hub answers a request by a former name of a model or a dataset with a redirect to
// the same route under the current one. The former name is no package of the remote: what the redirect leads to is not stored under it, the
// name itself is, for the metadata period, and a client's request by it is answered with a redirect of the same form to the repository's own
// address. Each request is decided on the name it carries, so a rule holds for a former name and for the current one.
//
//	client                          Quader (remote)                                   upstream
//	…/imdb/revision/main  ───────▶  nothing known of the name ──────────────────▶  GET  api/datasets/imdb/revision/main
//	                                the chain names another ID: nothing stored ◀──  307 …/stanfordnlp/imdb/revision/main ─▶ 200
//	                                names/datasets/imdb = stanfordnlp/imdb ◀──────  HEAD api/datasets/imdb ─▶ 307 ─▶ 200
//	                      ◀───────  307 …/stanfordnlp/imdb/revision/main
//	…/imdb/tree/main      ───────▶  the stored name, no request
//	                      ◀───────  307 …/stanfordnlp/imdb/tree/main

// movedTo is the cause of the refusal of an answer that came under another name (moveOf): the package name the upstream has it under now.
type movedTo struct {
	pkg string
	// stored says that the remote's stored name says so, not the answer to another request.
	stored bool
}

func (m *movedTo) Error() string { return "the upstream has it under the name " + quote(m.pkg) }

func (m *movedTo) Unwrap() error { return errs.ErrUpstreamMoved }

// movedAway is the refusal of a request by a former name: the engine stores nothing of an answer AcceptResponse refuses with it, and
// redirectMoved turns it into the client's redirect. It reaches a reader as it is where no route answers: a background download, a read
// through Xet, whose address carries the current name.
func movedAway(former, current string, stored bool) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamPackageRenamed,
		"The upstream moved "+named(former)+" to the name "+quote(nameOf(current).id)+"; ask for it by that name.", errs.WithCause(&movedTo{pkg: current, stored: stored}))
}

// moveIn is the move a refusal of movedAway names, nil for any other error.
func moveIn(err error) *movedTo {
	var m *movedTo
	if errors.As(err, &m) {
		return m
	}
	return nil
}

// moveOf reads from the redirects behind an answer whether the upstream has the document or the file of s under another name: the last
// request within the upstream's origin whose path is the asked one with another ID. A redirect elsewhere (to api/resolve-cache, to the CDN)
// moves no name. An ID there that is none of the format's is the upstream's fault, 502.
func moveOf(s stored, last *http.Request) (string, error) {
	chain := upstreamurl.WithinOrigin(last)
	if len(chain) < 2 {
		return "", nil
	}
	n := nameOf(s.id)
	lead, tail := "/"+n.typ.apiDir()+"/", ""
	switch s.kind {
	case kindRevisionInfo:
		tail = "/" + opRevision + "/" + s.rev
	case kindListing:
		tail = "/" + opTree + "/" + s.commit
	case kindRefs:
		tail = "/" + opRefs
	case kindFile:
		lead, tail = "/"+strings.TrimSuffix(s.id, n.id), "/"+opResolve+"/"+s.commit+"/"+s.file
	}
	base, ok := strings.CutSuffix(chain[0].URL.Path, lead+n.id+tail)
	if !ok {
		return "", nil
	}
	current := ""
	for _, r := range chain[1:] {
		id, ok := strings.CutPrefix(strings.TrimSuffix(r.URL.Path, "/"), base+lead)
		if ok {
			id, ok = strings.CutSuffix(id, tail)
		}
		switch {
		case !ok || strings.Count(id, "/") > 1: // another route
		case !ValidID(id):
			return "", upstreamBroken("a redirect of " + named(s.id) + " to " + quote(id) + ", which is no name of a " + n.typ.word())
		case id == n.id:
			current = ""
		default:
			current = n.typ.pkg(id)
		}
	}
	return current, nil
}

// acceptName turns the upstream's answer to the question of a name into the stored name: the current ID, the asked one where nothing moved.
// The upstream's validators are dropped, so that the name is asked again in full after its period: a name may move again, or be given to
// a new repository.
func acceptName(pkg, current string, resp *http.Response) {
	if current == "" {
		current = pkg
	}
	doc := nameOf(current).id
	resp.Body = nameBody{Reader: strings.NewReader(doc), upstream: resp.Body}
	resp.ContentLength = int64(len(doc))
	resp.Header.Set("Content-Length", strconv.Itoa(len(doc)))
	resp.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp.Header.Del("Content-Encoding")
	dropValidators(resp.Header)
}

// dropValidators takes the upstream's validators out of an answer, so that the document is fetched whole when its period ends. A 304 to a
// conditional request comes from the current name's address and says nothing of the redirect before it.
func dropValidators(h http.Header) {
	h.Del("ETag")
	h.Del("Last-Modified")
}

// nameBody reads a name in place of the upstream's body and closes the upstream's.
type nameBody struct {
	io.Reader
	upstream io.Closer
}

func (b nameBody) Close() error {
	if b.upstream == nil {
		return nil
	}
	return b.upstream.Close()
}

// checkName reads a stored name of the package pkg: the package name the upstream has it under.
func checkName(pkg string, doc []byte) (string, error) {
	if len(doc) > MaxIDBytes || !ValidID(string(doc)) {
		return "", upstreamBroken("a name that is none of a model or a dataset")
	}
	return nameOf(pkg).typ.pkg(string(doc)), nil
}

// storedName is the refusal of a name the remote knows to be a former one (movedAway), read before any document of the package: from the
// cache alone, one read, for a name that does not move, whose documents say it when it does. A stored move is asked again once its period
// ended, since the name may have been given to a new repository; the stored one holds while the upstream does not answer. A request that
// names a commit in rev is decided on the rules of that commit first, so a request they refuse reads nothing.
func storedName(ctx context.Context, rq *formats.Request, pkg, rev string, kind rules.RefusalKind) error {
	if commit, ok := CommitOf(rev); ok {
		if err := formats.Undelivered(rq, pkg, commit, kind); err != nil {
			return err
		}
	}
	cv := *rq
	cv.CacheView = true
	known := askName(ctx, &cv, pkg)
	if moveIn(known) == nil || rq.CacheView {
		return known
	}
	if now := askName(ctx, rq, pkg); now == nil || moveIn(now) != nil {
		return now
	}
	return known
}

// askName is the refusal movedAway of a name the upstream moved, nil for one it did not or does not have: the stored name within its
// period, else what the upstream answers now.
func askName(ctx context.Context, rq *formats.Request, pkg string) error {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: NamePath(pkg)}, "")
	b, found, err := documentBytes(ctx, doc, err)
	if err != nil || !found {
		return err
	}
	current, err := checkName(pkg, b)
	if err != nil || current == pkg {
		return err
	}
	return movedAway(pkg, current, true)
}

// redirectMoved answers a request by a former name with the redirect to its route under the current one. The handler refuses such a request
// with movedAway: from the stored name (storedName), or because the upstream answered under another name, which asks for the name so that
// the next request finds it stored; a failure of that question leaves what the refusal named. The upstream's refusal of a gated package
// says nothing of a move, so the name is asked before that refusal is answered (R-HF-004): a request it refuses has passed the rules.
func redirectMoved(h formats.HandlerFunc) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		err := h(ctx, rq, w)
		m := moveIn(err)
		if m == nil && isGated(err) {
			m = moveIn(askName(ctx, rq, rq.Params.Get(paramModel)))
		}
		if m == nil {
			return err
		}
		former := rq.Params.Get(paramModel)
		if !m.stored {
			if named := moveIn(askName(ctx, rq, former)); named != nil {
				m = named
			}
		}
		loc, ok := movedLocation(rq, former, m.pkg)
		if !ok {
			return err
		}
		w.Header().Set("Location", loc)
		w.Header().Set("Cache-Control", "no-store") // the answer is the caller's: another may not read the name
		w.WriteHeader(http.StatusTemporaryRedirect)
		return nil
	}
}

// movedLocation is the Location of a request by a former name, a relative reference with an absolute path as the Hub writes it: the path of
// the repository the client addressed, the request's own path with the current name in place of the former one, and its query.
func movedLocation(rq *formats.Request, former, current string) (string, bool) {
	base, err := url.Parse(addressedURL(rq))
	if err != nil {
		return "", false
	}
	n := nameOf(former)
	for _, lead := range []string{n.typ.apiDir() + "/", strings.TrimSuffix(former, n.id)} {
		rest, ok := strings.CutPrefix(rq.Escaped, lead+n.id)
		if !ok || rest != "" && rest[0] != '/' {
			continue
		}
		loc := base.EscapedPath() + lead + nameOf(current).id + rest
		if rq.URL.RawQuery != "" {
			loc += "?" + rq.URL.RawQuery
		}
		return loc, true
	}
	return "", false
}

// addressedURL is repoURL with the suffix of the cache view where the client addressed it (R-REPO-032).
func addressedURL(rq *formats.Request) string {
	if !rq.CacheView {
		return repoURL(rq)
	}
	r := rq.Addressed()
	r.Key += qname.CacheSuffix
	return strings.TrimSuffix(rq.Host.Links(rq).Registry(r), "/") + "/"
}
