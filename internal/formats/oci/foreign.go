package oci

import (
	"context"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
)

// An image that names a foreign layer is not served (formats/oci.md R-OCI-056, Q-OCI-344 to Q-OCI-346): a client fetches such a layer
// from the addresses its descriptor names, never from the registry. The parser refuses the manifest wherever one enters (a push, a
// remote's fill, a mirror's plan, a probe, the link step of a virtual repository); a manifest stored before is refused here, by the
// layers its row records, before it is served, copied or restored.

// foreignRefusal is the refusal of a stored manifest whose row records a foreign layer, nil for one that records none. With a
// transaction it reads in it. waits says that the manifest waits for its layers to be read (rows.ServeFacts).
func foreignRefusal(ctx context.Context, st Store, tx formats.Tx, repoID int64, name string, digest [32]byte) (waits bool, err error) {
	facts, err := st.ServeFacts(ctx, tx, repoID, name, digest, manifest.ForeignMediaTypes())
	if err != nil {
		return false, err
	}
	if facts.Layer != nil {
		return false, manifest.ForeignLayerError(facts.Layer.Digest, facts.Layer.MediaType)
	}
	return facts.LayersUnread, nil
}

// refuseForeignImage refuses a stored manifest about to be served that names a foreign layer: a local repository answers as its push
// would (400 MANIFEST_INVALID), a remote as its fill would (502). It asks the data port one statement, whose answer waits it hands on.
func refuseForeignImage(ctx context.Context, rq *formats.Request, name string, digest [32]byte) (waits bool, err error) {
	st, err := storeOf(rq.Host)
	if err != nil {
		return false, err
	}
	waits, refusal := foreignRefusal(ctx, st, nil, rq.RepoRef().ID, name, digest)
	if refusal != nil && rq.Repo.Class == formats.Remote && errs.KindOf(refusal) == errs.Invalid {
		return false, upstreamRefused(refusal)
	}
	return waits, refusal
}

// upstreamRefused is a manifest of an upstream the parser refused: a bad upstream document, 502 with MANIFEST_INVALID and the parser's
// reason in the detail (R-OCI-022).
func upstreamRefused(err error) error {
	detail := "The upstream served a manifest the registry does not accept (MANIFEST_INVALID)"
	if e, ok := errs.As(err); ok && e.Detail != "" {
		detail += ": " + e.Detail
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, detail+".", errs.WithCause(err))
}
