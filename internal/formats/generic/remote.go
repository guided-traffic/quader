package generic

import (
	"context"
	"io"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (R-GENERIC-009, R-GENERIC-021 to R-GENERIC-023): a file is fetched from the folder remote.url names the first time a
// client asks for it, as an artifact of the remote, never revalidated (Q-GENERIC-23), with the type the upstream sent (Q-GENERIC-24).
// The format has no documents of its own; its one metadata document is the name a redirect gives a path (names.go, Q-GENERIC-42).

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct{ formats.RemoteBase }

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.RedirectNamer = remoteAdapter{}
)

// Remote returns the adapter of the remote class.
func (Format) Remote() formats.RemoteAdapter { return remoteAdapter{} }

// UpstreamRequest maps a path to its address below remote.url, segment by segment, each escaped again (R-GENERIC-009, Q-GENERIC-21):
// no query is ever sent. The question of a name is a HEAD, which the engine sends following redirects within the upstream's origin
// alone (NamesByRedirect).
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
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The name of the path is longer than a path of the repository.")
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	_, err := parseName(doc)
	return formats.Prepared{}, err
}

// maxNameBytes bounds a name: a path of at most 4 KiB, escaped.
const maxNameBytes = 3 * 4096

// OnFill keeps the engine's order of fetches: the format records nothing of a name in the fill.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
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
