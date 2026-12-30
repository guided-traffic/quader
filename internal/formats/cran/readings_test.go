package cran

import (
	"bytes"
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CRAN_015_RemotesOfOneContentShareItsReading: two remotes that store the same source index read it once on a replica (Q-CRAN-13290):
// the second charges the memory guard nothing. Milliseconds; an index of one entry.
func TestR_CRAN_015_RemotesOfOneContentShareItsReading(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := h.FormatData(ID).(*twin)
	spec := crantest.Source(kitPackage, "1.10.0")
	one := []twinIndex{{path: dirSources + "/" + FilePackages, body: crantest.Index(crantest.Entry(spec, crantest.Build(spec), ""))}}
	tw.indexes[21], tw.indexes[22] = one, one
	charged := func(id int64) int64 {
		var work formattest.WorkLedger
		got, err := h.Format().(*Format).ViewCurrent(work.In(t.Context()), h, kitPackage, []formats.RepoRef{{ID: id, Class: formats.Remote, Format: ID}})
		if err != nil || got[id] != "1.10.0" {
			t.Fatalf("remote %d: %v, %v", id, got, err)
		}
		return work.Charged
	}
	if n := charged(21); n == 0 {
		t.Error("the first remote's index was read without a charge")
	}
	if n := charged(22); n != 0 {
		t.Errorf("the second remote's index, of the same content, was read again: %d bytes charged", n)
	}
}

// TestR_CRAN_015_AKeptReadingWeighsItsBytes: a kept index weighs its text, its entries and its fields, a kept archive.rds its packages,
// files and their paths (Q-CRAN-13290). Milliseconds; an index of three entries, under a kilobyte.
func TestR_CRAN_015_AKeptReadingWeighsItsBytes(t *testing.T) {
	var entries []string
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		s := crantest.Source(kitPackage, v)
		entries = append(entries, crantest.Entry(s, crantest.Build(s), ""))
	}
	doc := crantest.Index(entries...)
	var kept formattest.Readings
	dir := contribDir{kind: dirSource}
	x, err := loadIndex(t.Context(), &kept, dir, FilePackages, [32]byte{}, func(ctx context.Context) (*upstreamIndex, error) {
		return readUpstreamIndex(ctx, bytes.NewReader(doc), false, dir)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := int64(len(doc))
	for _, e := range x.entries {
		want += entryBytes + fieldBytes*int64(len(e.rec.Fields))
	}
	if _, got := kept.Held(readingIndex); len(x.entries) != 3 || got != want {
		t.Errorf("an index of %d entries and %d bytes of text weighs %d, want %d", len(x.entries), len(doc), got, want)
	}

	h := remoteHost(kitRemote(kitKept))
	a, _, err := h.Format().(*Format).upstreamArchiveOf(t.Context(), &formats.Request{Host: h, Repo: h.Repo()})
	if err != nil {
		t.Fatal(err)
	}
	want = 0
	for name, files := range a.pkgs {
		want += packageBytes + int64(len(name))
		for _, f := range files {
			want += archivedFileBytes + int64(len(f.Path))
		}
	}
	if _, got := h.Readings().(*formattest.Readings).Held(readingArchive); len(a.pkgs) == 0 || got != want {
		t.Errorf("an archive of %d packages weighs %d, want %d", len(a.pkgs), got, want)
	}
}
