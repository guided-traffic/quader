package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// render writes the entries of the one package of these tests at href.
func render(t *testing.T, href string) repodata.Entries {
	t.Helper()
	data := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1", Arch: "noarch", Summary: "s"})
	p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	e, err := repodata.Render(p, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: href})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// row is a package row at path whose entry names it href.
func row(t *testing.T, id int64, path, href, nevra, state string) q.RpmRerootRowsRow {
	t.Helper()
	return q.RpmRerootRowsRow{
		ItemID: id, Path: path, Root: strings.TrimSuffix(strings.TrimSuffix(path, href), "/"), Nevra: nevra, State: state,
		KeptBytes: render(t, href).Size.Kept,
	}
}

// TestR_RPM_002_ADepthChangeIsChecked: a change of the folder depth moves every row, live and trashed, to its root at the new depth; it
// is refused with rpm_depth_conflict naming how many packages lie above the new depth, and when two live packages of one <NEVRA> would
// share a new root. Two rows, no frame. Milliseconds.
func TestR_RPM_002_ADepthChangeIsChecked(t *testing.T) {
	rs := []q.RpmRerootRowsRow{
		row(t, 1, "el10/x86_64/hello-1.0-1.noarch.rpm", "hello-1.0-1.noarch.rpm", "hello-0:1.0-1.noarch", rows.StateLive),
		row(t, 2, "el10/x86_64/sub/hello-1.0-1.noarch.rpm", "sub/hello-1.0-1.noarch.rpm", "hello-0:1.0-1.noarch", rows.StateTrashed),
	}
	out, err := reroot(rs, 1)
	if err != nil || len(out) != 2 || out[0].root != "el10" || out[1].root != "el10" ||
		out[0].href != "x86_64/hello-1.0-1.noarch.rpm" || out[1].href != "x86_64/sub/hello-1.0-1.noarch.rpm" {
		t.Fatalf("reroot to depth 1 = %+v, %v", out, err)
	}
	_, err = reroot(rs, 3)
	if codeOf(err) != errs.CodeRPMDepthConflict || !strings.Contains(err.Error(), "1 package lies above the depth 3") {
		t.Fatalf("reroot to depth 3: %v; want the conflict naming 1 package", err)
	}
	rs[1].State = rows.StateLive
	if _, err := reroot(rs, 1); codeOf(err) != errs.CodeRPMDepthConflict {
		t.Fatalf("two live packages of one NEVRA in one root: %v; want the conflict", err)
	}
}

// frameTable answers relocateRows with one frame for every item but gone, and keeps what it wrote. It fails a read of a batch before the
// one before it was written.
type frameTable struct {
	t       *testing.T
	frame   []byte
	gone    int64
	open    bool
	batches []int
	last    q.RpmRerootParams
}

func (f *frameTable) RpmPrimaryFrames(_ context.Context, arg q.RpmPrimaryFramesParams) ([]q.RpmPrimaryFramesRow, error) {
	if f.open {
		f.t.Error("the frames of a second batch are read while the first is held")
	}
	f.open = true
	var out []q.RpmPrimaryFramesRow
	for _, id := range arg.ItemIds {
		if id != f.gone {
			out = append(out, q.RpmPrimaryFramesRow{ItemID: id, PrimaryXml: f.frame})
		}
	}
	return out, nil
}

func (f *frameTable) RpmReroot(_ context.Context, arg q.RpmRerootParams) error {
	f.open, f.last = false, arg
	f.batches = append(f.batches, len(arg.ItemIds))
	return nil
}

// TestR_RPM_002_ADepthChangeHoldsOneBatchOfFrames: the rows move a batch at a time, the next batch's frames read once the one before is
// written; a moved row's frame, size and kept bytes are those of a package rendered at its new location (Q-RPM-4250), and a row removed
// meanwhile is left out. 501 rows that share one frame of a few hundred bytes, some 10 ms.
func TestR_RPM_002_ADepthChangeHoldsOneBatchOfFrames(t *testing.T) {
	const at, to = "hello-1.0-1.noarch.rpm", "x86_64/hello-1.0-1.noarch.rpm"
	rs := slices.Repeat([]q.RpmRerootRowsRow{row(t, 0, "el10/x86_64/"+at, at, "hello-0:1.0-1.noarch", rows.StateTrashed)}, rerootBatch+1)
	for i := range rs {
		rs[i].ItemID = int64(i)
	}
	moves, err := reroot(rs, 1)
	if err != nil {
		t.Fatal(err)
	}
	table := &frameTable{t: t, frame: render(t, at).Primary, gone: 7}
	if err := relocateRows(t.Context(), table, 1, moves); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(table.batches, []int{rerootBatch - 1, 1}) {
		t.Errorf("the batches wrote %v rows", table.batches)
	}
	want, got := render(t, to), table.last
	if got.ItemIds[0] != rerootBatch || got.Roots[0] != "el10" || !bytes.Equal(got.Frames[0], want.Primary) ||
		got.PrimaryBytes[0] != want.Size.Primary || got.KeptBytes[0] != want.Size.Kept {
		t.Errorf("the last row moved to %q with %d and %d bytes; want el10 with %d and %d, and the frame rendered there",
			got.Roots[0], got.PrimaryBytes[0], got.KeptBytes[0], want.Size.Primary, want.Size.Kept)
	}
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
