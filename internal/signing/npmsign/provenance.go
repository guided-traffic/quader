package npmsign

import (
	"context"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
)

// Provenance follows the signature job's verdicts of local provenance into the documents (signatures.md R-SIG-028, Q-SIG-103): a local
// document names dist.attestations for a version whose bundle the attestations endpoint serves, which the integrity verdict and the trust
// rows decide; the document and every cache of it (the rendition, the ETag, a virtual repository's merge) are keyed by the package's
// revision, so a write of such a verdict raises it. It needs nothing of the job signing: it runs with stage 1's job, whether Quader signs
// or not.
type Provenance struct {
	// Signals carries the signal that evicts merged metadata early after a raised revision (R-REPO-020); nil sends none.
	Signals Signaler
}

// Follow is called in the transaction that writes verdicts or trust rows of the signatures named, before it writes them: it locks the
// packages of local npm repositories with a version whose provenance bundle is among them, in id order, as a publish locks its package
// before it records signatures; the function it returns raises each package's revision and time.modified once, after the writes. A
// signature no local npm version holds costs the one statement and raises nothing.
func (p Provenance) Follow(ctx context.Context, tx meta.Tx, signatureIDs []int64) (func(context.Context) error, error) {
	none := func(context.Context) error { return nil }
	if len(signatureIDs) == 0 {
		return none, nil
	}
	qs, err := queries(tx)
	if err != nil {
		return nil, err
	}
	pkgs, err := qs.SigningNPMProvenancePackages(ctx, signatureIDs)
	if err != nil || len(pkgs) == 0 {
		return none, err
	}
	return func(ctx context.Context) error {
		for _, pkg := range pkgs {
			if err := raise(ctx, tx, qs, p.Signals, packages.Ref{ID: pkg.ID, RepoID: pkg.RepoID, Name: pkg.Name}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}
