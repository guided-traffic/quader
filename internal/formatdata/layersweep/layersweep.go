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
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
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

// Manifest is a stored manifest that has no row: its item's path, and whether it lies in the trash can.
type Manifest struct {
	Path    string
	Trashed bool
}

// Source says which files of a repository no manifest of their name names. A manifest in the trash can counts, since a restore brings it
// back, and so does an upload session of the name that is not finished.
type Source interface {
	// UnnamedLayers lists up to limit of them that are older than before, in path order after the path after.
	UnnamedLayers(ctx context.Context, repoID int64, before time.Time, after string, limit int) ([]Layer, error)
	// Unrecorded lists the live manifests stored under the name that have no row, with trash also those in the trash can. With a
	// transaction it reads in it.
	Unrecorded(ctx context.Context, tx meta.Tx, repoID int64, name string, trash bool) ([]Manifest, error)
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
	// Holds are the names the sweep leaves whole.
	Holds *Holds
	// Batch is the number of candidates read per statement; 0 is [Batch].
	Batch int
}

// HeldRepository is a repository a run left in part, with the reason.
type HeldRepository struct {
	Repository string `json:"repository"`
	Reason     string `json:"reason"`
}

// Result is what a sweep did. In a dry run Removed is what it would have removed.
type Result struct {
	// Scanned is the number of candidates read, Kept those that a manifest, an upload session or a concurrent change took out of the
	// sweep between the scan and the removal, and those of a name in [Holds].
	Scanned, Removed, Kept int
	// Paused is set when the deletion pause ended the sweep (ha-and-helm.md R-HA-025).
	Paused bool
}

// Record reads a stored manifest without a row again and writes the row its bytes say (formathost.Hooks.RecordStored).
type Record func(ctx context.Context, repo items.RepoRef, path string) error

// Holds are the names of one repository a run leaves whole: a manifest stored there has no row, so nobody knows which files it names, and the
// sweep would remove them for good (Q-OCI-71, Q-OLL-80). Every phase of a run asks the same Holds, so a name is logged once. At its end the
// run reads those manifests again ([Holds.Heal], Q-OCI-362).
type Holds struct {
	Source Source
	Repo   items.RepoRef
	// Task is the job the log line names, Thing what a person pushes again: "image" or "model".
	Task, Thing string
	Log         *slog.Logger
	// Record writes the lost rows; nil leaves them to a person.
	Record Record

	names map[string][]Manifest
}

// Check reports whether the run leaves the name. In the transaction of a removal, after the lock of the name's package row, the answer holds
// until the transaction ends: every writer and every remover of a manifest's row takes that lock first. A nil transaction is a dry run. With
// trash a manifest in the trash can counts, which a removal of layers asks: its restore brings back a manifest, not the layers.
func (h *Holds) Check(ctx context.Context, tx meta.Tx, name string, trash bool) (bool, error) {
	if h.names[name] != nil {
		return true, nil
	}
	lost, err := h.Source.Unrecorded(ctx, tx, h.Repo.ID, name, trash)
	if err != nil || len(lost) == 0 {
		return false, err
	}
	if h.names == nil {
		h.names = map[string][]Manifest{}
	}
	h.names[name] = lost
	h.Log.Warn(h.Task+" left every file of a name: manifests stored there have no row, so the files they name are not known",
		"repository", h.Repo.Name.String(), "name", name, "manifests", len(lost))
	return true, nil
}

// Heal reads the live manifests again that made the run leave a name and writes their rows, so the next run sweeps the name. One in the
// trash can waits for its restore, and one that cannot be read again, or names a file that is gone, for a person.
func (h *Holds) Heal(ctx context.Context) {
	if h.Record == nil {
		return
	}
	for name, lost := range h.names {
		healed := ""
		h.names[name] = slices.DeleteFunc(lost, func(m Manifest) bool {
			if m.Trashed || ctx.Err() != nil {
				return m.Path == healed // the row of a live file is its trashed twin's too
			}
			log := h.Log.With("repository", h.Repo.Name.String(), "name", name, "manifest", m.Path)
			if err := h.Record(ctx, h.Repo, m.Path); err != nil {
				log.Warn(h.Task+" could not write the lost row of a stored manifest again", "help", "push the "+h.Thing+" again", "error", err)
				return false
			}
			log.Info(h.Task + " wrote the lost row of a stored manifest again")
			healed = m.Path
			return true
		})
	}
}

// Held is the entry of the run's result, none where no name was left. It names the names a person must act on, before those [Holds.Heal]
// left to the next run.
func (h *Holds) Held() []HeldRepository {
	if len(h.names) == 0 {
		return nil
	}
	var open, healed []string
	for name, lost := range h.names {
		if len(lost) == 0 {
			healed = append(healed, name)
		} else {
			open = append(open, name)
		}
	}
	names, reason := open, ": a manifest stored there has no row, so the files it names are not known. Push the "+h.Thing+" again; the log names each."
	if len(open) == 0 {
		names, reason = healed, ": a manifest stored there had no row. Its row is written again, and the next run removes what no manifest names."
	}
	slices.Sort(names)
	where := names[0]
	if n := len(names); n > 1 {
		where = strconv.Itoa(n) + " names, the first of them " + names[0]
	}
	return []HeldRepository{{Repository: h.Repo.Name.String(), Reason: "No file removed below " + where + reason}}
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
// serve what the sweep took (Q-ARCH-1532). A name where a manifest has no row keeps every file ([Holds]). A dry run counts the
// candidates and removes nothing. A name that fails does not keep the next one from being swept; the sweep fails at its end.
func (s Sweep) Run(ctx context.Context, repo items.RepoRef, before time.Time, dry bool) (Result, error) {
	var res Result
	var failed jobs.Failures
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
		for i := 0; i < len(batch); {
			n := i + 1
			for n < len(batch) && batch[n].Name == batch[i].Name {
				n++
			}
			var removed int
			var paused bool
			if dry { // what the run would remove, without the question asked again under the lock
				var held bool
				if held, err = s.Holds.Check(ctx, nil, batch[i].Name, true); err == nil && !held {
					removed = n - i
				}
			} else if s.Holds.names[batch[i].Name] == nil {
				removed, paused, err = s.remove(ctx, repo, batch[i:n], before)
			}
			res.Removed += removed
			if paused {
				res.Paused = true
				return res, failed.Err()
			}
			if err != nil {
				if !failed.Add(ctx, fmt.Errorf("%s: %w", batch[i].Name, err)) {
					return res, err
				}
				i = n
				continue
			}
			res.Kept += n - i - removed
			i = n
		}
		if len(batch) < limit {
			return res, failed.Err()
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
		if held, err := s.Holds.Check(ctx, tx, layers[0].Name, true); err != nil || held {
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
