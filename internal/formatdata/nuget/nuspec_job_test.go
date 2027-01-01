package nuget

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// keeping is the item store of an extraction: the spool of indexing and the paths committed.
type keeping struct {
	*indexing
	committed []string
}

func (k *keeping) Commit(_ context.Context, c items.CommitSpec) (items.CommitResult, error) {
	k.committed = append(k.committed, c.Path.Path)
	return items.CommitResult{}, nil
}

// failsOnce answers err once, to the first read that begins at the offset at, and reads on afterwards.
type failsOnce struct {
	io.ReaderAt
	at  int64
	err error
}

func (f *failsOnce) ReadAt(p []byte, off int64) (int, error) {
	if off == f.at && f.err != nil {
		err := f.err
		f.err = nil
		return 0, err
	}
	return f.ReaderAt.ReadAt(p, off)
}

// TestR_NUGET_005_AFailingObjectStoreIsNoUnreadablePackage: an object store that fails once while the .nuspec of a copied version is read
// fails that attempt, wherever in the package it fails; the next one stores the .nuspec, and nothing was warned of as unreadable. Bytes
// that are no package end as unreadable (Q-NUGET-193). Unit, a package of a few hundred bytes.
func TestR_NUGET_005_AFailingObjectStoreIsNoUnreadablePackage(t *testing.T) {
	pkg := archive(t, member{"lib/a.dll", []byte("a")})
	header, nuspec := int64(bytes.Index(pkg, []byte("lib/a.dll")))-30, int64(len("Acme.nuspec"))+30
	down := errors.New("the object store does not answer")
	extraction := func(r io.ReaderAt, size int) (*keeping, *levels, func() (NuspecResult, error)) {
		st, log := &keeping{indexing: newIndexing(t)}, &levels{}
		st.stored = map[byte]io.ReaderAt{1: r}
		x := &NuspecExtractor{Store: &Store{o: Options{Blobs: st}}, Log: slog.New(log)}
		row := q.NuGetNuspecTargetRow{BlobSha256: []byte{1}, Size: pgtype.Int8{Int64: int64(size), Valid: true}, LowerID: "acme", LowerVersion: "1.0.0"}
		return st, log, func() (NuspecResult, error) { return x.keep(context.Background(), st, row, 7, nil) }
	}
	for name, at := range map[string]int64{"the end record": 0, "a local header": header, "the .nuspec": nuspec} {
		t.Run(name, func(t *testing.T) {
			st, log, attempt := extraction(&failsOnce{bytes.NewReader(pkg), at, down}, len(pkg))
			if res, err := attempt(); !errors.Is(err, down) || len(st.committed) != 0 {
				t.Errorf("the attempt the store fails in: %q, %v, stored %v, want the failure", res.State, err, st.committed)
			}
			if res, err := attempt(); err != nil || res.State != NuspecStored || !slices.Equal(st.committed, []string{"acme/1.0.0/acme.nuspec"}) {
				t.Errorf("the next attempt: %q, %v, stored %v", res.State, err, st.committed)
			}
			if n := log.warnings(); n != 0 {
				t.Errorf("%d warnings of an unreadable package, want none", n)
			}
		})
	}
	st, log, attempt := extraction(bytes.NewReader([]byte("no package")), 10)
	if res, err := attempt(); err != nil || res.State != NuspecUnreadable || log.warnings() != 1 || len(st.committed) != 0 {
		t.Errorf("bytes that are no package: %q, %v, %d warnings", res.State, err, log.warnings())
	}
}
