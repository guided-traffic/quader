package cran

import (
	"context"
	"maps"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CRAN_024_TheCurrentVersionOfARemoteIsItsStoredIndexs: the version install.packages takes through a remote is the newest entry of
// the source index the remote stores, whatever it holds itself; a remote that stores no index, one whose index does not list the name
// and one whose index does not parse name none (Q-CRAN-120), and nothing is fetched. Milliseconds; indexes of one to three entries.
func TestR_CRAN_024_TheCurrentVersionOfARemoteIsItsStoredIndexs(t *testing.T) {
	h := remoteHost(&formattest.MemRemote{})
	tw := h.FormatData(ID).(*twin)
	index := func(specs ...crantest.Spec) []twinIndex {
		es := make([]string, len(specs))
		for i, s := range specs {
			es[i] = crantest.Entry(s, crantest.Build(s), "")
		}
		return []twinIndex{{path: dirSources + "/" + FilePackages, body: crantest.Index(es...)}}
	}
	const lists, twice, without, other, broken = 21, 22, 23, 24, 25
	tw.indexes[lists] = index(crantest.Source(kitPackage, "1.10.0"), crantest.Source(kitOther, "9.0.0"))
	tw.indexes[twice] = index(crantest.Source(kitPackage, "1.9.0"), crantest.Source(kitPackage, "1.10.0"), crantest.Source(kitPackage, "1.2.0"))
	tw.indexes[other] = index(crantest.Source(kitOther, "2.0.0"))
	tw.indexes[broken] = []twinIndex{{path: dirSources + "/" + FilePackagesGz, body: []byte("not gzip")}}
	var refs []formats.RepoRef
	for _, id := range []int64{lists, twice, without, other, broken} {
		refs = append(refs, formats.RepoRef{ID: id, Class: formats.Remote, Format: ID})
	}
	f := h.Format().(*Format)
	got, err := f.ViewCurrent(context.Background(), h, kitPackage, refs)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int64]string{lists: "1.10.0", twice: "1.10.0"}; !maps.Equal(got, want) {
		t.Errorf("the current versions are %v, want %v", got, want)
	}
	if len(tw.fills) != 0 {
		t.Errorf("fills %v, want none: the mark asks no upstream", tw.fills)
	}
}
