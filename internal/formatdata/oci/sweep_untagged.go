package oci

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The manifest phase of oci-sweep (formats/oci.md R-OCI-018, R-OCI-019): the retention of untagged manifests in local repositories.
// Per image name, in a transaction under the lock of its package row (the lock a push takes first, R-OCI-007), the sweep reads the
// manifest graph, marks what no tag reaches and clears the mark of what a tag reaches again, and removes through the item store each root
// whose every unreachable manifest is due (untagged.go). A tag or a manifest in the trash reaches what it names until its entry leaves the
// trash (storage.md Q-STOR-744), so a restore finds its image whole. The storage hook cascades as for a person's delete: the children nothing else
// names, the referrers, the attachment tags, the event oci.manifest.deleted per manifest. The removal is journaled as a person's is, so
// a restored backup does not serve what the retention took (Q-OCI-359). The layers the removed
// manifests referenced fall to the blob phase, in the same run or the next. Every removing transaction reads the window again under the
// lock of the repository's settings; where it changed the phase leaves the repository (Q-ARCH-114060).

// MaxManifestsPerRun bounds the manifests one run removes, cascade included: the first run after an upgrade, or after the window of
// many marks ran out on the same day, removes at most this many and leaves the rest to the next hourly run (W-82, R3). A constant, not
// a setting: it bounds the length of a run and the burst of audit events, which no operator needs to tune.
const MaxManifestsPerRun = 10000

// untaggedRootsPerTx bounds the roots one transaction removes, so that a name with thousands of untagged manifests holds its lock for
// one batch at a time.
const untaggedRootsPerTx = 100

// untaggedNamesBatch is the number of image names read per statement.
const untaggedNamesBatch = 200

// untaggedBudget is what a run may still remove.
type untaggedBudget struct{ left int }

func (b *untaggedBudget) spent() bool { return b.left <= 0 }

// untaggedRepo is a repository of a run with the window the run chose for it.
type untaggedRepo struct {
	ref items.RepoRef
	// instance is the installation's retention the run read, window the one that counts for the repository.
	instance UntaggedRetention
	window   time.Duration
	// left is set when a removal found the retention changed: the phase removes nothing more in the repository.
	left bool
}

// untaggedWindow is the window of a repository whose document sets days, or the installation's for a value that is none.
func untaggedWindow(days int, instance UntaggedRetention) time.Duration {
	if ownRetention(days) {
		instance.Days = days
	}
	return instance.Window()
}

// ownRetention says whether days is a retention a repository may set.
func ownRetention(days int) bool { return days >= 1 && days <= MaxUntaggedRetentionDays }

// unchanged shares the lock of the repository's settings to the end of the transaction and reads the retention in the next statement: whether
// the run's window still counts for the repository. Without a value of its own it shares the installation's row too, once an administrator
// wrote one; a retention the configuration declares does not change while the process runs. A save that comes later waits for the
// transaction.
func (r *untaggedRepo) unchanged(ctx context.Context, tx meta.Tx, qs *q.Queries) (bool, error) {
	if err := cluster.LockSettings(ctx, tx, []int64{r.ref.ID}, false, "The settings of the repository are being changed"); err != nil {
		return false, err
	}
	days, err := qs.OCIUntaggedSetting(ctx, r.ref.ID)
	if err != nil {
		return false, err
	}
	instance := r.instance
	if !instance.Declared && len(days) == 1 && !ownRetention(int(days[0])) {
		rows, err := qs.OCIUntaggedInstallation(ctx, keyUntaggedRetention)
		if err != nil {
			return false, err
		}
		if instance, err = untaggedRetentionOf(rows); err != nil {
			return false, err
		}
	}
	return sameWindow(days, instance, r.window), nil
}

// sameWindow says whether days, the rows of OCIUntaggedSetting, and the installation's retention still give the window; no row is a repository
// that is gone.
func sameWindow(days []int32, instance UntaggedRetention, window time.Duration) bool {
	return len(days) == 1 && untaggedWindow(int(days[0]), instance) == window
}

// sweepUntagged runs the manifest phase in one repository with its window, until the repository's retention changed. A name that fails does
// not keep the next one from its turn; the phase fails at its end.
func (s *Sweeper) sweepUntagged(ctx context.Context, rm layersweep.Remover, r *untaggedRepo, holds *layersweep.Holds, dry bool, budget *untaggedBudget) (SweepResult, error) {
	var res SweepResult
	var failed jobs.Failures
	after := ""
	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		var names []string
		if err := s.o.Store.read(ctx, nil, func(qs *q.Queries) error {
			var err error
			names, err = qs.OCIUntaggedNames(ctx, q.OCIUntaggedNamesParams{RepoID: r.ref.ID, AfterName: after, MaxRows: untaggedNamesBatch})
			return err
		}); err != nil {
			return res, err
		}
		for _, name := range names {
			got, err := s.untaggedName(ctx, rm, r, name, holds, dry, budget)
			res.add(got)
			if err != nil && !failed.Add(ctx, fmt.Errorf("%s: %w", name, err)) {
				return res, err
			}
			if res.Paused || r.left {
				return res, failed.Err()
			}
			after = name
		}
		if len(names) < untaggedNamesBatch {
			return res, failed.Err()
		}
	}
}

// untaggedName runs the phase for one image name: transactions of at most SweepOptions.Roots removals each, until no due root is left,
// the run's budget is spent, deletions are paused (ha-and-helm.md R-HA-025), the repository's retention changed, or a dry run has counted.
func (s *Sweeper) untaggedName(ctx context.Context, rm layersweep.Remover, r *untaggedRepo, name string, holds *layersweep.Holds, dry bool, budget *untaggedBudget) (SweepResult, error) {
	var res SweepResult
	ref := r.ref
	for first := true; ; first = false {
		var got SweepResult
		more, left := false, false
		err := s.o.DB.InTx(ctx, func(tx meta.Tx) error {
			got, more, left = SweepResult{}, false, false
			qs, err := txQueries(tx)
			if err != nil {
				return err
			}
			locked := true
			if !dry {
				if got.Paused, err = layersweep.Paused(ctx, tx); err != nil || got.Paused {
					return err
				}
				pkgs, err := qs.LockPackage(ctx, q.LockPackageParams{RepoID: ref.ID, Name: name})
				if err != nil {
					return err
				}
				// A name without a package row has no lock a push would wait for: it is marked, nothing of it is removed.
				locked = len(pkgs) == 1
			}
			// The children of an index without its row look as if nothing listed them. Those of an index in the trash can lie there with it.
			if held, err := holds.Check(ctx, tx, name, false); err != nil || held {
				return err
			}
			g, err := readGraph(ctx, qs, ref.ID, name)
			if err != nil {
				return err
			}
			now := s.o.Now()
			p := g.planUntagged(now, r.window)
			if first {
				got.ManifestsUnreachable = p.Unreachable
				got.ManifestsKept = p.Kept
			}
			if dry {
				got.ManifestsMarked = len(p.Mark)
				for _, d := range p.Remove {
					if budget.spent() {
						got.Bounded = true
						break
					}
					got.ManifestsRemoved += p.Below[d]
					budget.left -= p.Below[d]
				}
				return nil
			}
			if err := writeMarks(ctx, qs, ref.ID, name, now, p, &got); err != nil {
				return err
			}
			if !locked || len(p.Remove) == 0 {
				return nil
			}
			if same, err := r.unchanged(ctx, tx, qs); err != nil || !same {
				left = err == nil
				return err
			}
			before, err := qs.OCIUntaggedCount(ctx, q.OCIUntaggedCountParams{RepoID: ref.ID, Name: name})
			if err != nil {
				return err
			}
			for i, d := range p.Remove {
				if budget.spent() {
					got.Bounded = true
					break
				}
				if i == s.o.Roots {
					more = true
					break
				}
				if err := rm.RemoveIn(ctx, tx, items.RemoveSpec{Repo: ref, Paths: []string{manifestItemPath(name, d)}, Actor: layersweep.Actor, Journal: true}); err != nil {
					return err
				}
				budget.left -= p.Below[d]
			}
			after, err := qs.OCIUntaggedCount(ctx, q.OCIUntaggedCountParams{RepoID: ref.ID, Name: name})
			if err != nil {
				return err
			}
			got.ManifestsRemoved = int(before - after)
			return nil
		})
		var refused *errs.Error
		if errors.As(err, &refused) && refused.Code == errs.CodeOCIReferenced {
			// The hook found a reference the graph did not show (it cannot under the lock); the name stays as it is until the next run.
			s.o.Log.Warn("oci-sweep kept untagged manifests of a name the removal refused", "repository", ref.Name.String(), "name", name, "error", err)
			return res, nil
		}
		if err != nil {
			return res, err
		}
		res.add(got)
		r.left = left
		if got.ManifestsRemoved > 0 && s.o.ManifestsRemoved != nil {
			s.o.ManifestsRemoved(got.ManifestsRemoved)
		}
		if !more || budget.spent() {
			return res, nil
		}
	}
}

// writeMarks sets and clears the marks the plan names, counting what it set.
func writeMarks(ctx context.Context, qs *q.Queries, repoID int64, name string, now time.Time, p untaggedPlan, got *SweepResult) error {
	if len(p.Mark) > 0 {
		n, err := qs.OCIUntaggedMark(ctx, q.OCIUntaggedMarkParams{Since: stamp(now), RepoID: repoID, Name: name, Digests: digestBytes(p.Mark)})
		if err != nil {
			return err
		}
		got.ManifestsMarked = int(n)
	}
	if len(p.Clear) > 0 {
		if _, err := qs.OCIUntaggedClear(ctx, q.OCIUntaggedClearParams{RepoID: repoID, Name: name, Digests: digestBytes(p.Clear)}); err != nil {
			return err
		}
	}
	return nil
}

// manifestItemPath is the item path of a manifest by digest, "<name>/_manifests/sha256:<hex>" (R-OCI-007).
func manifestItemPath(name string, d [32]byte) string {
	return name + "/_manifests/sha256:" + hex.EncodeToString(d[:])
}

func digestBytes(ds [][32]byte) [][]byte {
	out := make([][]byte, len(ds))
	for i := range ds {
		out[i] = ds[i][:]
	}
	return out
}

// readGraph reads the manifest graph of one image name.
func readGraph(ctx context.Context, qs *q.Queries, repoID int64, name string) (nameGraph, error) {
	g := nameGraph{Manifests: map[[32]byte]graphManifest{}, Lists: map[[32]byte][][32]byte{}, Tags: map[string][32]byte{}, Held: map[[32]byte]bool{}}
	ms, err := qs.OCIUntaggedManifests(ctx, q.OCIUntaggedManifestsParams{RepoID: repoID, Name: name})
	if err != nil {
		return g, err
	}
	for _, m := range ms {
		d, ok := digestOf(m.Digest)
		if !ok {
			continue
		}
		gm := graphManifest{LastUse: time.UnixMicro(m.LastUseUs)}
		if m.UnreachableUs != 0 {
			gm.UnreachableSince = time.UnixMicro(m.UnreachableUs)
		}
		if sub, ok := digestOf(m.Subject); ok {
			gm.Subject = &sub
		}
		g.Manifests[d] = gm
		if m.Trashed {
			g.Held[d] = true
		}
	}
	edges, err := qs.OCIUntaggedEdges(ctx, q.OCIUntaggedEdgesParams{RepoID: repoID, Name: name})
	if err != nil {
		return g, err
	}
	for _, e := range edges {
		from, ok1 := digestOf(e.Manifest)
		to, ok2 := digestOf(e.Target)
		if ok1 && ok2 {
			g.Lists[from] = append(g.Lists[from], to)
		}
	}
	tags, err := qs.OCIUntaggedTags(ctx, q.OCIUntaggedTagsParams{RepoID: repoID, Name: name})
	if err != nil {
		return g, err
	}
	for _, t := range tags {
		d, ok := digestOf(t.Digest)
		switch {
		case !ok:
		case t.Trashed:
			g.Trashed = append(g.Trashed, trashedTag{Tag: t.Tag, Digest: d})
		default:
			g.Tags[t.Tag] = d
		}
	}
	return g, nil
}
