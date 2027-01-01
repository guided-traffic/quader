package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/meta"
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

// row is a package row at path whose entry names it href, sized as its upload counted it.
func row(t *testing.T, id int64, path, href, nevra, state string) q.RpmRerootRowsRow {
	t.Helper()
	s := render(t, href).Sums()
	return q.RpmRerootRowsRow{
		ItemID: id, Path: path, Root: strings.TrimSuffix(strings.TrimSuffix(path, href), "/"), Nevra: nevra, State: state,
		PrimaryBytes: s.Entries[0], FilelistsBytes: s.Entries[1], OtherBytes: s.Entries[2], KeptBytes: s.Kept,
		PrimaryFrame: s.Frames[0], FilelistsFrame: s.Frames[1], OtherFrame: s.Frames[2],
	}
}

// TestR_RPM_002_ADepthChangeIsChecked: a change of the folder depth is refused with rpm_depth_conflict naming how many packages, live or
// in the trash, lie above the new depth, and when two live packages of one <NEVRA> would share a new root. A taken one counts in each new
// root what its live packages will list there: the sizes of the entries rendered at the new location, and a frame no smaller than the one
// that stands or is written. Two rows, no frame. Milliseconds.
func TestR_RPM_002_ADepthChangeIsChecked(t *testing.T) {
	const at = "hello-1.0-1.noarch.rpm"
	rs := []q.RpmRerootRowsRow{
		row(t, 1, "el10/x86_64/"+at, at, "hello-0:1.0-1.noarch", rows.StateLive),
		row(t, 2, "el10/x86_64/sub/"+at, "sub/"+at, "hello-0:1.0-1.noarch", rows.StateTrashed),
	}
	for depth, c := range map[int]struct{ root, href string }{0: {"", "el10/x86_64/" + at}, 1: {"el10", "x86_64/" + at}, 2: {"el10/x86_64", at}} {
		out, err := reroot(rs, depth)
		if err != nil || len(out) != 1 {
			t.Fatalf("reroot to depth %d = %+v, %v; want one root", depth, out, err)
		}
		got, want := out[c.root], render(t, c.href).Sums()
		if got.Packages != 1 || got.Entries != want.Entries || got.Kept != want.Kept || got.Frames[1] != want.Frames[1] || got.Frames[2] != want.Frames[2] {
			t.Errorf("the root %q of the depth %d counts %+v, want %+v", c.root, depth, got, want)
		}
		if got.Frames[0] < want.Frames[0] {
			t.Errorf("the root %q of the depth %d counts a frame of %d bytes, below the %d written", c.root, depth, got.Frames[0], want.Frames[0])
		}
	}
	_, err := reroot(rs, 3)
	if codeOf(err) != errs.CodeRPMDepthConflict || !strings.Contains(err.Error(), "1 package lies above the depth 3") {
		t.Fatalf("reroot to depth 3: %v; want the conflict naming 1 package", err)
	}
	rs[1].State = rows.StateLive
	if _, err := reroot(rs, 1); codeOf(err) != errs.CodeRPMDepthConflict {
		t.Fatalf("two live packages of one NEVRA in one root: %v; want the conflict", err)
	}
}

// TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites: a batch of the move writes each row with the root, the frame and the sizes of a package
// rendered at its new location, to a shallower and to a deeper depth, and refuses a row above the depth. One frame. Milliseconds.
func TestR_RPM_002_AMovedRowIsTheOneAnUploadWrites(t *testing.T) {
	const name = "hello-1.0-1.noarch.rpm"
	path := "el10/x86_64/" + name
	for _, c := range []struct {
		from, href string
		depth      int
		root, to   string
	}{
		{"el10/x86_64", name, 1, "el10", "x86_64/" + name},
		{"el10/x86_64", name, 0, "", path},
		{"", path, 2, "el10/x86_64", name},
	} {
		old := render(t, c.href)
		got, err := relocated(t.Context(), 1, c.depth, []q.RpmRowsToMoveRow{{ItemID: 7, Path: path, Root: c.from, KeptBytes: old.Size.Kept, PrimaryXml: old.Primary}})
		if err != nil {
			t.Fatal(err)
		}
		want := render(t, c.to)
		if len(got.ItemIds) != 1 || got.ItemIds[0] != 7 || got.Roots[0] != c.root || !bytes.Equal(got.Frames[0], want.Primary) ||
			got.PrimaryBytes[0] != want.Size.Primary || got.KeptBytes[0] != want.Size.Kept {
			t.Errorf("from %q to the depth %d: the root %q with %d and %d bytes; want %q with %d and %d, and the frame rendered there",
				c.from, c.depth, got.Roots[0], got.PrimaryBytes[0], got.KeptBytes[0], c.root, want.Size.Primary, want.Size.Kept)
		}
	}
	if _, err := relocated(t.Context(), 1, 3, []q.RpmRowsToMoveRow{{Path: path}}); err == nil {
		t.Error("a row above the depth moved")
	}
	cut := render(t, name).Primary
	if _, err := relocated(t.Context(), 1, 1, []q.RpmRowsToMoveRow{{Path: path, PrimaryXml: cut[:len(cut)/2]}}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("a cut frame: %v, want the refusal with its cause", err)
	}
	// The move holds the locks of its transaction: a guard without room now refuses it at once (architecture.md Q-ARCH-219300).
	full := formattest.WorkLedger{Refuse: true, Err: context.DeadlineExceeded}
	_, err := relocated(full.In(t.Context()), 1, 1, []q.RpmRowsToMoveRow{{Path: path, PrimaryXml: render(t, name).Primary}})
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy || e.RetryAfter == 0 {
		t.Errorf("without room: %v, want the 503 of the move", err)
	}
}

// TestR_RPM_002_AWriteTheDepthOvertookRunsAgain: a write whose folder depth is another one at its commit is a concurrent change, which the
// runner answers with another attempt; one whose depth still holds goes on.
func TestR_RPM_002_AWriteTheDepthOvertookRunsAgain(t *testing.T) {
	if err := sameHeldDepth(1, 1); err != nil {
		t.Errorf("the depth that still holds: %v", err)
	}
	if err := sameHeldDepth(1, 0); !errors.Is(err, meta.ErrConcurrentChange) || codeOf(err) != errs.CodeUnavailable {
		t.Errorf("another depth: %v, want a concurrent change", err)
	}
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
