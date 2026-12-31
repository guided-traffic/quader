package generic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// A name that moves (R-GENERIC-021, Q-GENERIC-42). A path the upstream answers with a redirect to another path of its own origin below
// the remote's URL is a name of that path: GitHub's releases/latest/download/<file> answers 302 to releases/download/<tag>/<file>. The
// file is stored under the target path, immutable as every file; the name is a metadata document of the requested path, the target's
// escaped path below the remote's URL, fresh for cache.metadataTtlSeconds and then asked again (R-REPO-027).
//
//	GET latest/x, nothing known   GET latest/x ──302──▶ v1/x ──302──▶ other origin   the answer names a move: nothing is stored
//	                              HEAD latest/x ──302──▶ v1/x ──302──▶ other origin   the name latest/x → v1/x is stored, with the
//	                                                                                  digest the other origin states (Q-GENERIC-51)
//	                              GET v1/x ──302──▶ other origin ──200──▶             the file is stored under v1/x
//	GET latest/x, name fresh      the stored file of v1/x, no upstream request
//	GET latest/x, name stale      HEAD latest/x as above: the same target renews the name, another one is fetched under its own path
//
// The first fetch of a name costs three upstream exchanges, one more where the upstream takes no HEAD and the question is repeated as a
// GET, every later one within the period none; a path that does not move costs one, as on every remote (R-GENERIC-009).

// nameVariant is the variant of the metadata document that holds the name a redirect gave a path.
const nameVariant = "name"

// maxNameHops bounds the names one request follows: a name whose target turned out to move itself is asked once more, and a chain of
// names stored before is followed this far (R-REPO-039's bound of redirects).
const maxNameHops = 5

// movedAnswer is the refusal AcceptResponse gives a file's answer that came through a redirect within the upstream's origin: the handler
// asks the name and serves its target. It reaches a client only where no handler asks (a background download of the path).
func movedAnswer() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamMoved,
		"The upstream answers this path with a redirect to another of its paths; the file is fetched under that path.", errs.WithCause(errs.ErrUpstreamMoved))
}

// isMoved reports whether a fetch was refused because its answer named a move.
func isMoved(err error) bool { return errors.Is(err, errs.ErrUpstreamMoved) }

// NamesByRedirect implements [formats.RedirectNamer]: the document of the variant nameVariant is a name.
func (remoteAdapter) NamesByRedirect(_ formats.Path, variant string) bool {
	return variant == nameVariant
}

// firstRequest is the request a chain of redirects started with: the remote's own request of the path.
func firstRequest(r *http.Request) *http.Request {
	for r.Response != nil && r.Response.Request != nil {
		r = r.Response.Request
	}
	return r
}

// lastWithinOrigin is the last request of the chain that ends in last whose every hop before it stayed in the origin of the first.
func lastWithinOrigin(last *http.Request) *http.Request {
	var chain []*http.Request
	for r := last; r != nil; {
		chain = append(chain, r)
		if r.Response == nil {
			break
		}
		r = r.Response.Request
	}
	first := chain[len(chain)-1]
	hop := first
	for i := len(chain) - 2; i >= 0; i-- {
		if !sameOrigin(chain[i].URL, first.URL) {
			break
		}
		hop = chain[i]
	}
	return hop
}

func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b)
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

// targetOf is the path of the repository the hop names, as an escaped path below the remote's URL; ok is false when the hop is the
// request of p itself or lies outside the remote's URL, so that it names nothing. The remote's URL is the first request's address
// without the escaped segments of p (upstreamurl.Path built it so).
func targetOf(p string, first, hop *http.Request) (escaped string, ok bool) {
	if hop == first {
		return "", false
	}
	suffix, err := upstreamurl.Path(&url.URL{}, p)
	if err != nil {
		return "", false
	}
	base, cut := strings.CutSuffix(first.URL.EscapedPath(), suffix.EscapedPath())
	if !cut {
		return "", false
	}
	rest, under := strings.CutPrefix(hop.URL.EscapedPath(), base+"/")
	if !under || rest == "" {
		return "", false
	}
	t, ok := filePath(rest)
	if !ok || t == p {
		return "", false
	}
	return rest, true
}

// filePath is the canonical path of a file the escaped path names, held to the rules of a client's path by the format's own route
// (R-ARCH-005): a path the format derives from an address its upstream gave names nothing stored unless a client could have sent it.
// ok is false for a folder and for a path that is not clean.
func filePath(escaped string) (string, bool) {
	if escaped == "" || strings.HasSuffix(escaped, "/") {
		return "", false
	}
	_, params, err := Format{}.Match(http.MethodGet, escaped)
	if err != nil || params.Get("path") == "" {
		return "", false
	}
	return params.Get("path"), true
}

// acceptName turns the answer to the question of a name into the document: the target's escaped path, or p's own when no hop within the
// origin named another path of the remote (the path does not move now), and below it what the answer states of the target's file (stated).
// The answer is the 2xx of the upstream's origin, or of the other origin its redirect leads
// to, which the engine follows under the rules of a redirect and with no credential (Q-GENERIC-51); where it refuses or fails that hop,
// the redirect is the answer and states nothing. The upstream's validators are dropped, so the name is asked again in full after its
// period.
func acceptName(p string, resp *http.Response) error {
	hop := lastWithinOrigin(resp.Request)
	target, ok := targetOf(p, firstRequest(resp.Request), hop)
	if !ok {
		suffix, err := upstreamurl.Path(&url.URL{}, p)
		if err != nil {
			return err
		}
		target = strings.TrimPrefix(suffix.EscapedPath(), "/")
	}
	doc := target + stated(resp)
	resp.Body = replacedBody{Reader: strings.NewReader(doc), orig: resp.Body}
	resp.ContentLength = int64(len(doc))
	h := resp.Header
	h.Set("Content-Length", strconv.Itoa(len(doc)))
	h.Set("Content-Type", "text/plain; charset=utf-8")
	for _, k := range []string{"ETag", "Last-Modified", "Content-Encoding", "Content-Range"} {
		h.Del(k)
	}
	return nil
}

// The lines of a name below its target, each absent where the answer states nothing of the kind.
const (
	nameETag     = "ETag: "
	nameModified = "Last-Modified: "
	nameLength   = "Content-Length: "
)

// stated are the lines of a name that say what a 2xx answer states of the target's file: its SHA-256 (upstreamDigest, R-GENERIC-013), its
// entity tag as the engine keeps it, the time of its last change and its length. An answer with a content coding states them of the coded
// bytes, which are not the file. A length of 0 is what an upstream that measures no file for a HEAD sends, and states none.
func stated(resp *http.Response) string {
	if resp.StatusCode < 200 || resp.StatusCode > 299 || coded(resp.Header) {
		return ""
	}
	var b strings.Builder
	line := func(key, value string) {
		if value != "" {
			b.WriteString("\n" + key + value)
		}
	}
	line("", upstreamDigest(resp))
	if tag := resp.Header.Get("ETag"); len(tag) <= maxNameTag {
		line(nameETag, tag)
	}
	if t, err := http.ParseTime(resp.Header.Get("Last-Modified")); err == nil {
		line(nameModified, t.UTC().Format(http.TimeFormat))
	}
	if resp.ContentLength > 0 {
		line(nameLength, strconv.FormatInt(resp.ContentLength, 10))
	}
	return b.String()
}

// maxNameTag is the longest entity tag the engine keeps of an answer (repositories-and-proxy.md Q-REPO-743).
const maxNameTag = 1 << 10

// replacedBody reads the document in place of the upstream's body and closes the upstream's.
type replacedBody struct {
	io.Reader
	orig io.ReadCloser
}

func (b replacedBody) Close() error {
	if b.orig == nil {
		return nil
	}
	return b.orig.Close()
}

// name is a stored name: the path of its target, and what the upstream stated of the target's file in the answer that named it: its
// SHA-256 as Repr-Digest ("" for none), its entity tag, the time of its last change and its length (0 for none).
type name struct {
	Target       string
	Digest       string
	ETag         string
	LastModified time.Time
	Size         int64
}

// parseName reads a stored name: the canonical path of its target, and below it the lines of stated.
func parseName(doc []byte) (name, error) {
	target, rest, _ := strings.Cut(string(doc), "\n")
	t, ok := filePath(target)
	n := name{Target: t}
	for line := range strings.Lines(rest) {
		ok = ok && n.read(strings.TrimSuffix(line, "\n"))
	}
	if !ok {
		return name{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The stored name of the path does not name a file of the repository.")
	}
	return n, nil
}

// read takes one line of stated into the name; false for a line that is none.
func (n *name) read(line string) bool {
	var err error
	if v, ok := strings.CutPrefix(line, nameETag); ok {
		n.ETag = v
	} else if v, ok := strings.CutPrefix(line, nameModified); ok {
		n.LastModified, err = http.ParseTime(v)
	} else if v, ok := strings.CutPrefix(line, nameLength); ok {
		n.Size, err = strconv.ParseInt(v, 10, 64)
	} else if _, ok := sha256Member(line); ok {
		n.Digest = line
	} else {
		return false
	}
	return err == nil
}

// askName reads the name of p: the stored one while it is fresh, else the upstream's answer to the question (Q-GENERIC-42). A path the
// upstream does not have is the 404 of a missing file.
func askName(ctx context.Context, rq *formats.Request, p string) (name, error) {
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: p}, nameVariant)
	if err != nil {
		return name{}, err
	}
	if doc.Status.Negative {
		return name{}, errs.UpstreamMissing(errs.WithHeader("Cache-Status", doc.Status.Header))
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return name{}, err
	}
	return parseName(b)
}

// resolve follows the names stored for p to the path whose file answers the request: p itself when the remote stores a file there or
// keeps no name for it (a path not yet asked, whose fetch tells a move by its answer), else the target of each name in turn. ask asks
// the name of p when the remote knows nothing of it: a HEAD's, which fetches no file whose answer could tell a move. The answer names
// the last path within the upstream's origin, so the target is not asked again. The digest is the one the last name stated, while the
// target's file is not stored: a stored file is answered with Quader's own.
func resolve(ctx context.Context, rq *formats.Request, p string, ask bool) (name, error) {
	digest := ""
	for hop := range maxNameHops {
		ask = ask && hop == 0
		_, stored, err := rq.Host.Remote().Cached(ctx, rq, formats.Path{Path: p})
		if lost(err) || (err == nil && stored) {
			return name{Target: p}, nil // a file whose stored object is lost is filled again by its own path (Q-REPO-202)
		}
		if err != nil {
			return name{}, err
		}
		st, err := rq.Host.Remote().EntryState(ctx, rq, formats.Path{Path: p})
		if err != nil || (!st.Stored && !ask) {
			return name{Target: p, Digest: digest}, err
		}
		n, err := askName(ctx, rq, p)
		if err != nil {
			return name{Target: p}, err
		}
		if n.Target == p {
			return n, nil
		}
		if err := authorizeRead(ctx, rq, n.Target); err != nil {
			return name{}, err
		}
		p, digest = n.Target, n.Digest
	}
	return name{}, tooManyNames()
}

// lost reports the refusal of a stored file whose stored copies cannot be read (Q-REPO-205).
func lost(err error) bool { return errs.ContentLost(err) }

// tooManyNames is the refusal of a chain of names longer than maxNameHops: Quader's bound, which a download names as Quader's and does
// not retry (remote-curation.md R-CUR-034); the chain is counted to the first name past the bound.
func tooManyNames() error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream redirects the path through more than 5 of its paths.",
		errs.WithBound(errs.BoundPathRedirects, maxNameHops, maxNameHops+1))
}

// isTooManyNames reports whether err is the refusal of tooManyNames.
func isTooManyNames(err error) bool {
	b, ok := errs.BoundOf(err)
	return ok && b.Key == errs.BoundPathRedirects
}
