package formats

import "context"

// SignatureCarriers is the optional interface of a format whose signature object is read together with other blobs it names: an OCI
// signature manifest, whose layer holds the envelope, the payload or the bundle (signatures.md Q-SIG-48). A remote stores the manifest
// before its layer, so the check of such a signature may find the layer missing and could not run; the core calls Carriers on every
// commit, in its transaction, and makes the checks of the objects it names due again (R-SIG-011). A format without it reads every
// signature from its object alone.
type SignatureCarriers interface {
	// Carriers answers the digests of the objects stored in ev's repository that name the committed content as a blob their signature
	// is read from, reading the format's data port ev.Data in tx; none for a commit that is no such blob.
	Carriers(ctx context.Context, tx Tx, ev CommitEvent) ([][32]byte, error)
}
