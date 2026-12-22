// Package layersweep is the frame of the sweep of files several owners share below one name: the config and the layers of the images of
// an OCI image name (formats/oci.md R-OCI-019) and of the models of an Ollama model name (formats/ollama.md R-OLL-020, Q-OLL-80). A
// removal leaves such a file while another manifest of the name names it, one in the trash can included, so the last removal can leave a
// file nobody names; a push that broke off before its manifest leaves the same. The sweep takes both.
//
// What stays the format's: its job, its repositories and the two statements that say which files no manifest names ([Source]). What holds
// for every format is here: one transaction per name that takes the lock a push takes first, the statement asked again under it, the
// removal through the item store with the format's own hook as the last word, the deletion pause, and the entry of the journal.
package layersweep

import (
	"context"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// Batch is the number of candidates read per statement, and the most files of one name removed in a transaction.
const Batch = 200

// Actor is the actor of a sweep's removals: a removal that no request asked for (Q-OCI-24).
var Actor = audit.Actor{Kind: "system", Name: "removal"}

// Remover removes files in the transaction of the caller; *items.Store implements it. The removal runs the storage hook of the
// format, so a file a sweep removes goes through the same refusals as one removed by hand.
type Remover interface {
	RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error
}

// Layer is a live file that no manifest of its name names: the name, the content's digest and the item's path.
type Layer struct {
	Name   string
	Digest [32]byte
	Path   string
}

// Source says which files of a repository no manifest of their name names. A manifest in the trash can counts, since a restore brings it
// back, and so does an upload session of the name that is not finished.
type Source interface {
	// UnnamedLayers lists up to limit of them that are older than before, in path order after the path after.
	UnnamedLayers(ctx context.Context, repoID int64, before time.Time, after string, limit int) ([]Layer, error)
	// StillUnnamed asks the same of one of them in the transaction that removes it, under the lock of its name.
	StillUnnamed(ctx context.Context, tx meta.Tx, repoID int64, l Layer, before time.Time) (bool, error)
}

// Sweep removes the files of one repository.
type Sweep struct {
	// DB opens the transaction of each removal.
	DB     meta.Runner
	Items  Remover
	Source Source
	// Referenced is the code the format's storage hook refuses a file with that a manifest names.
	Referenced string
	// Batch is the number of candidates read per statement; 0 is [Batch].
	Batch int
}

// Result is what a sweep did. In a dry run Removed is what it would have removed.
type Result struct {
	// Scanned is the number of candidates read, Kept those that a manifest, an upload session or a concurrent change took out of the
	// sweep between the scan and the removal.
	Scanned, Removed, Kept int
	// Paused is set when the deletion pause ended the sweep (ha-and-helm.md R-HA-025).
	Paused bool
}

// Paused reports the deletion pause in the transaction of a removal (ha-and-helm.md R-HA-025).
func Paused(ctx context.Context, tx meta.Tx) (bool, error) {
	ptx, ok := postgres.Unwrap(tx)
	if !ok {
		return false, errors.New("layersweep: the transaction is not one of internal/meta/postgres")
	}
	rows, err := q.New(ptx).DeletionsPaused(ctx)
	return len(rows) > 0, err
}

// Run sweeps the repository of what is older than before. The files of one name go in one transaction that first locks the package
// row of the name, as a manifest push does, and asks the source again: a push that committed a manifest between the scan and the
// removal keeps its files. The transaction writes one entry of the revocation journal for all of them, so a restored backup does not
// serve what the sweep took (Q-ARCH-1532). A dry run counts the candidates and removes nothing.
func (s Sweep) Run(ctx context.Context, repo items.RepoRef, before time.Time, dry bool) (Result, error) {
	var res Result
	limit := s.Batch
	if limit <= 0 {
		limit = Batch
	}
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		batch, err := s.Source.UnnamedLayers(ctx, repo.ID, before, after, limit)
		if err != nil {
			return res, err
		}
		res.Scanned += len(batch)
		if dry {
			res.Removed += len(batch) // what the run would remove, without the question asked again under the lock
		}
		for i := 0; i < len(batch) && !dry; {
			n := i + 1
			for n < len(batch) && batch[n].Name == batch[i].Name {
				n++
			}
			removed, paused, err := s.remove(ctx, repo, batch[i:n], before)
			res.Removed += removed
			if err != nil || paused {
				res.Paused = paused
				return res, err
			}
			res.Kept += n - i - removed
			i = n
		}
		if len(batch) < limit {
			return res, nil
		}
		after = batch[len(batch)-1].Path
	}
}

// remove removes files of one name in a transaction, under the lock of the name's package row, and says how many went and whether the
// deletion pause kept them.
func (s Sweep) remove(ctx context.Context, repo items.RepoRef, layers []Layer, before time.Time) (removed int, paused bool, err error) {
	err = s.DB.InTx(ctx, func(tx meta.Tx) error {
		var err error
		removed = 0
		if paused, err = Paused(ctx, tx); err != nil || paused {
			return err
		}
		ptx, _ := postgres.Unwrap(tx)
		// The lock every writer of the name takes first: a manifest push that names one of the files either committed its references
		// before this point or waits for the removal and finds the file gone, which it answers with MANIFEST_BLOB_UNKNOWN. A name that
		// holds only blobs has no package row, and none is made for it (a row without a version is a row nobody reads): the blob rows
		// arbitrate there. A push holds the rows of its layers FOR SHARE until its own rows are written, so the removal below waits for
		// it, and the hook then reads the references it committed and refuses (R-OCI-007, Q-OCI-61).
		if _, err := q.New(ptx).LockPackage(ctx, q.LockPackageParams{RepoID: repo.ID, Name: layers[0].Name}); err != nil {
			return err
		}
		var paths []string
		for _, l := range layers {
			still, err := s.Source.StillUnnamed(ctx, tx, repo.ID, l, before)
			if err != nil {
				return err
			}
			if still {
				paths = append(paths, l.Path)
			}
		}
		if len(paths) == 0 {
			return nil
		}
		if err := s.Items.RemoveIn(ctx, tx, items.RemoveSpec{Repo: repo, Paths: paths, Actor: Actor, Journal: true, Why: items.WhyUnreferenced}); err != nil {
			return err
		}
		removed = len(paths)
		return nil
	})
	var refused *errs.Error
	if !errors.As(err, &refused) || refused.Code != s.Referenced {
		if err != nil {
			removed = 0
		}
		return removed, paused, err
	}
	if len(layers) == 1 {
		// The hook of the removal found a reference a push committed while the removal waited for the file's row: the file stays.
		return 0, false, nil
	}
	total := 0
	for i := range layers { // one of them is named now; the others go on their own
		n, paused, err := s.remove(ctx, repo, layers[i:i+1], before)
		if total += n; err != nil || paused {
			return total, paused, err
		}
	}
	return total, false, nil
}
