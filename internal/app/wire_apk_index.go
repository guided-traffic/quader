package app

import (
	"context"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	"github.com/guided-traffic/quader/internal/formats"
	apkformat "github.com/guided-traffic/quader/internal/formats/apk"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/items"
)

// startApkIndexer builds the indexer of the job apk-index (formats/alpine.md R-APK-009) on a replica that claims jobs and keeps it in
// the App, where the registry's handler and [App.ApkIndexer] find it. The publication port is the item store, which the files area builds
// later, so the builder asks for it when a build runs.
func (a *App) startApkIndexer(ports map[formats.ID]any) {
	st, ok := ports[apkformat.ID].(*apkdata.Store)
	if !ok {
		return
	}
	a.apkIndexer.set(&apkdata.Indexer{
		Store:   st,
		Observe: a.indexObserver(apkformat.ID),
		Publisher: func() items.Publisher {
			if s, ok := a.itemStore.get(); ok {
				return s
			}
			return nil
		},
		Log: a.log.With("component", "apk-index"),
	})
}

// ApkIndexer is this replica's builder of the apk indexes, or nil on a replica that claims no jobs.
func (a *App) ApkIndexer() *apkdata.Indexer {
	x, _ := a.apkIndexer.get()
	return x
}

// apkStore is the bound apk data port, false on a replica without the data ports.
func (a *App) apkStore() (*apkdata.Store, bool) {
	b := part[formatPortsArea](a.parts).bindings
	if b == nil {
		return nil, false
	}
	st, ok := b.Get(apkformat.ID).(*apkdata.Store)
	return st, ok
}

// apkIndex reads the index state of a local apk repository (R-APK-009, R-API-090): each architecture directory is a unit.
type apkIndex struct {
	st  *apkdata.Store
	max time.Duration
}

var _ v1.IndexStateService = apkIndex{}

func apkUnit(d rows.Dir) v1.IndexUnitState {
	return v1.IndexUnitState{
		Unit: d.Dir, ChangeSeq: d.ChangeSeq, PublishedSeq: d.BuiltSeq, Generation: d.Generation, PublishedAt: d.PublishedAt,
		State: d.State, Reason: d.Reason, SignedBy: d.SignedBy,
		Apk: &v1.ApkUnitFacts{Packages: d.Packages},
	}
}

// State lists the directories of the repository.
func (x apkIndex) State(ctx context.Context, repoID int64) ([]v1.IndexUnitState, error) {
	ds, err := x.st.Dirs(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make([]v1.IndexUnitState, len(ds))
	for i, d := range ds {
		out[i] = apkUnit(d)
	}
	return out, nil
}

// Wait waits for the directory's published number without holding a transaction.
func (x apkIndex) Wait(ctx context.Context, repoID int64, dir string, seq int64, max time.Duration) (v1.IndexUnitState, bool, error) {
	d, found, err := x.st.WaitDir(ctx, repoID, dir, seq, max)
	return apkUnit(d), found, err
}

// MaxWait is apk.index_wait_max.
func (x apkIndex) MaxWait() time.Duration { return x.max }
