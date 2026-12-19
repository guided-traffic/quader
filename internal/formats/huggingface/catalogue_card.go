package huggingface

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// What the tab Upstream shows of a model or a dataset the remote does not hold (remote-curation.md R-CUR-028, R-HF-018, R-HF-048): the
// card of the commit the lookup named, read through and not stored, its front matter stripped. The card is one request beyond the
// lookup: README.md at the commit, {id}/resolve/{commit}/README.md or datasets/{id}/resolve/{commit}/README.md, through the remote's
// account.

var _ discover.Documented = remoteAdapter{}

// Readme implements [discover.Documented]: the card of the commit version names. A commit is taken as it is; a branch or a tag, or ""
// for the default branch, resolves by its info, which the lookup read and the remote keeps while it is fresh. A package or a revision
// the upstream does not have, or a commit without a card, answers Found false; so does a card that is all front matter. The
// README names the version as it was asked for, never the commit a name resolved to. The card's relative images are files of its commit,
// which the remote does not hold: each shows its alternative text.
func (remoteAdapter) Readme(ctx context.Context, u discover.Upstream, name, version string) (discover.Readme, error) {
	r := discover.Readme{Version: version, RelativeImages: true}
	if !ValidPackage(name) {
		return r, nil
	}
	commit, err := cardCommit(ctx, u, name, version)
	if err != nil || commit == "" {
		return r, err
	}
	target, err := upstreamurl.Join(u.Base(), append(strings.Split(name, "/"), opResolve, commit, CardFile)...)
	if err != nil {
		return discover.Readme{}, err
	}
	resp, err := u.Get(ctx, target, "text/markdown, text/plain, */*", discover.MaxReadmeBytes)
	if host, refused := formats.UnreachedHost(err, target); refused {
		r.Unreachable = host
		return r, nil
	}
	if err != nil {
		return discover.Readme{}, err
	}
	switch {
	case resp.Status == http.StatusNotFound || resp.Status == http.StatusGone:
		return r, nil
	case resp.Status != http.StatusOK:
		return discover.Readme{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream answered "+http.StatusText(resp.Status)+" ("+strconv.Itoa(resp.Status)+") to the card of "+named(name)+".")
	}
	if text := cardText(string(resp.Body)); strings.TrimSpace(text) != "" {
		r.Found, r.Text = true, text
	}
	return discover.CutReadme(r), nil
}

// cardCommit is the commit whose card Readme reads: version itself when it is a commit, else the commit its info names; "" for a
// revision the format does not read or the upstream does not have.
func cardCommit(ctx context.Context, u discover.Upstream, name, version string) (string, error) {
	if commit, ok := CommitOf(version); ok {
		return commit, nil
	}
	path := InfoPath(name)
	if version != "" {
		if !ValidRevision(version) {
			return "", nil
		}
		path = RevisionInfoPath(name, version)
	}
	doc, found, err := u.Document(ctx, path, "")
	if err != nil || !found {
		return "", err
	}
	return infoCommit(doc)
}
