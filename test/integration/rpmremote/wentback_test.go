//go:build integration

package rpmremote

import (
	"bytes"
	"net/http"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// wentBack: the stub serves a repomd.xml, then its earlier one, then the first again, each after the period of a second (R-RPM-017): the
// earlier one is served to clients and named in the index state, with the time the first one gives itself, and counted once; the first
// one ends it. It holds the statement that stores a pair. Metadata of about 2 KB; about 2.5 seconds.
func wentBack(e *env) {
	e.t.Helper()
	const repo = "rpm-back"
	e = e.alone() // the stub is its own: the subtests beside it read the shared one's metadata
	serve := func(newest bool) {
		e.t.Helper()
		if err := e.stub.Publish(newest); err != nil {
			e.t.Fatal(err)
		}
		testenv.WaitFor(e.t, "the upstream's repomd.xml", 10*time.Second, func() bool {
			a := e.get(repo, repoMD)
			return a.Status == http.StatusOK && bytes.Equal(a.Body, e.stub.File(repoMD))
		})
	}
	held := func() heldRoot {
		e.t.Helper()
		roots := e.heldRoots(repo)
		if len(roots) != 1 || roots[0].PublishedAt == nil {
			e.t.Fatalf("the index state: %+v, want the stub's root with its time", roots)
		}
		return roots[0]
	}
	e.create(repo, 1, "a")
	serve(true)
	newest := held()
	if newest.RPM.WentBack != nil {
		e.t.Fatalf("the first metadata: %+v, want no word of older ones", newest.RPM.WentBack)
	}
	serve(false)
	older := held()
	if w := older.RPM.WentBack; w == nil || !w.Newest.Equal(*newest.PublishedAt) || !w.Since.After(newest.StoredAt) || !older.PublishedAt.Before(w.Newest) {
		e.t.Errorf("the earlier metadata again: %+v of %s, want older ones than those of %s", w, older.PublishedAt, newest.PublishedAt)
	}
	if n := testenv.MetricValue(e.r.Metrics(e.t), `quader_rpm_index_rollbacks_total{repo="`+project+`/`+repo+`"}`); n != 1 {
		e.t.Errorf("counted %v, want one root that went back", n)
	}
	serve(true)
	if again := held(); again.RPM.WentBack != nil {
		e.t.Errorf("the newest metadata again: %+v, want no word of older ones", again.RPM.WentBack)
	}
}
