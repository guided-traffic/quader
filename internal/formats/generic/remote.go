package generic

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (R-GENERIC-009, R-GENERIC-013, R-GENERIC-021 to R-GENERIC-023): a file is fetched from the folder remote.url names the first time a
// client asks for it, as an artifact of the remote, with the type the upstream sent (Q-GENERIC-24), and follows the upstream's file while
// it is read (revisit.go, Q-GENERIC-3800).
// The format has no documents of its own; its one metadata document is the name a redirect gives a path (names.go, Q-GENERIC-42).

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct {
	formats.RemoteBase
	notes *notes
}

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.FactsGate     = remoteAdapter{}
	_ formats.RedirectNamer = remoteAdapter{}
)

// Remote returns the adapter of the remote class.
func (f Format) Remote() formats.RemoteAdapter { return remoteAdapter{notes: f.notes} }

// UpstreamRequest maps a path to its address below remote.url, segment by segment, each escaped again (R-GENERIC-009, Q-GENERIC-21):
// no query is ever sent. The question of a name is a HEAD, which the engine sends following redirects within the upstream's origin
// and then the one to another origin, for its digest alone (NamesByRedirect, Q-GENERIC-51), and repeats as a GET where the upstream takes
// no HEAD.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "generic: the remote has no upstream URL")
	}
	u, err := upstreamurl.Path(rc.Upstream, p.Path)
	if err != nil {
		return nil, err
	}
	method := http.MethodGet
	if variant == nameVariant {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	return req, nil
}

// AcceptResponse turns the answer to a name's question into the name (acceptName), and refuses a file's answer that came through a
// redirect to another path of the upstream's origin below remote.url (movedAnswer): that path names the file, which is stored under it.
// Every other answer is taken as it is: its type, the blocked types and the size are the engine's (R-REPO-040, R-REPO-042).
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	if resp.Request == nil {
		return nil
	}
	if resp.Request.Method == http.MethodHead {
		return acceptName(p.Path, resp)
	}
	if _, moved := targetOf(p.Path, firstRequest(resp.Request), lastWithinOrigin(resp.Request)); moved {
		return movedAnswer()
	}
	return nil
}

// PrepareFill holds a name to the path of a file of the repository before it is stored; the format has no other document.
func (remoteAdapter) PrepareFill(_ context.Context, _ formats.RemoteContext, _ formats.Path, variant string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	if variant != nameVariant {
		return formats.Prepared{}, nil
	}
	if size > maxNameBytes {
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The name of the path is longer than a path of the repository.",
			errs.WithBound(errs.BoundPathNameBytes, maxNameBytes, size))
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	n, err := parseName(doc)
	return formats.Prepared{Data: n}, err
}

// maxNameBytes bounds a name: a path of a repository (repository.MaxPathBytes, which a format cannot import), escaped, and a KiB and a
// half for what an answer states of the file: an entity tag of at most 1 KiB, as the engine keeps it, a digest, a time and a length.
const maxNameBytes = 3*2048 + 1536

// OnFill keeps the engine's order of fetches, and takes the file the upstream put in the place of a stored one (takeReplacement).
func (remoteAdapter) OnFill(ctx context.Context, _ formats.Tx, f formats.FillEvent) (formats.FillDecision, error) {
	if n, ok := f.Prepared.Data.(name); ok && f.Variant == nameVariant {
		return formats.FillByFetchTime, takeReplacement(ctx, f, n)
	}
	return formats.FillByFetchTime, nil
}

// Rewrite returns the stored document unchanged: a name is read by the handler and never served.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// ProbeContent is the file a HEAD named (R-GENERIC-023, Q-GENERIC-26): the background download stores that file alone.
func (remoteAdapter) ProbeContent(_ context.Context, _ discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	return formats.ProbeFiles(p), nil
}

// The SHA-256 a HEAD of a file the remote does not store answers (R-GENERIC-013, Q-GENERIC-50): the digest the upstream states in its
// answer to the question of the file's name, a HEAD that fetches no body and is sent under the remote's egress rules and credentials as
// every fetch; past a redirect to another origin, the digest that origin states, asked without a credential (Q-GENERIC-51). The name's
// document keeps it beside the target, and a HEAD answers it in Quader's own form, Repr-Digest. The GET that stores the file computes its
// own digest and never reads the stated one.
//
//	HEAD x, not stored ──▶ upstream HEAD x ──2xx, Repr-Digest or X-Checksum-Sha256──▶ name x → x, sha-256=:…: ──▶ 2xx with Repr-Digest
//	                       upstream HEAD x ──302──▶ HEAD at the other origin ──2xx, the same headers──▶ the same
//	GET x, not stored  ──▶ upstream GET x ──▶ stored with the digest Quader computed ──▶ 200 with the Repr-Digest of the stored bytes

// upstreamDigest reads the SHA-256 a 2xx answer of the upstream states for its file, as Repr-Digest: the member sha-256 of Repr-Digest
// (RFC 9530), else X-Checksum-Sha256 in hexadecimal. An answer with a content coding states the digest of the coded bytes, which are not
// the file Quader stores, and gives none; so does a value that is no SHA-256.
func upstreamDigest(resp *http.Response) string {
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return ""
	}
	h := resp.Header
	if coded(h) {
		return ""
	}
	for _, line := range h.Values("Repr-Digest") {
		for _, member := range strings.Split(line, ",") {
			if sum, ok := sha256Member(member); ok {
				return reprDigest(sum)
			}
		}
	}
	if sum, err := hex.DecodeString(strings.TrimSpace(h.Get("X-Checksum-Sha256"))); err == nil && len(sum) == sha256.Size {
		return reprDigest(sum)
	}
	return ""
}

// coded reports whether an answer's body has a content coding, so that what the answer states is of the coded bytes.
func coded(h http.Header) bool {
	ce := h.Get("Content-Encoding")
	return ce != "" && !strings.EqualFold(ce, "identity")
}

// sha256Member reads one member of a Repr-Digest dictionary that holds a SHA-256: sha-256=:<base64>:.
func sha256Member(member string) ([]byte, bool) {
	key, value, _ := strings.Cut(strings.TrimSpace(member), "=")
	if !strings.EqualFold(strings.TrimSpace(key), "sha-256") {
		return nil, false
	}
	v := strings.TrimSpace(value)
	if len(v) < 2 || v[0] != ':' || v[len(v)-1] != ':' {
		return nil, false
	}
	sum, err := base64.StdEncoding.DecodeString(v[1 : len(v)-1])
	return sum, err == nil && len(sum) == sha256.Size
}

// reprDigest is the Repr-Digest of a SHA-256, as Quader answers it for a stored file.
func reprDigest(sum []byte) string { return "sha-256=:" + base64.StdEncoding.EncodeToString(sum) + ":" }

// statedDigest adds the digest a name stated to the 2xx answer of the HEAD the engine forwards, unless the answer carries Quader's own:
// the file was stored meanwhile and is served from the store.
type statedDigest struct {
	http.ResponseWriter
	digest string
}

func (w *statedDigest) WriteHeader(code int) {
	if code >= 200 && code <= 299 && w.Header().Get("Repr-Digest") == "" {
		w.Header().Set("Repr-Digest", w.digest)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statedDigest) Unwrap() http.ResponseWriter { return w.ResponseWriter }
