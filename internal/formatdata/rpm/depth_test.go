package rpm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// row is a package row at path with its primary frame rendered for href.
func row(t *testing.T, id int64, path, href, nevra, state string) q.RpmRerootRowsRow {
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
	return q.RpmRerootRowsRow{ItemID: id, Path: path, Nevra: nevra, State: state, PrimaryXml: e.Compress().Primary}
}

// TestR_RPM_002_ADepthChangeIsChecked: a change of the folder depth moves every row, live and trashed, to its root at the new depth; it
// is refused with rpm_depth_conflict naming how many packages lie above the new depth, and when two live packages of one <NEVRA> would
// share a new root. Three rows of a few hundred bytes. Milliseconds.
func TestR_RPM_002_ADepthChangeIsChecked(t *testing.T) {
	rs := []q.RpmRerootRowsRow{
		row(t, 1, "el10/x86_64/hello-1.0-1.noarch.rpm", "hello-1.0-1.noarch.rpm", "hello-0:1.0-1.noarch", rows.StateLive),
		row(t, 2, "el10/x86_64/sub/hello-1.0-1.noarch.rpm", "sub/hello-1.0-1.noarch.rpm", "hello-0:1.0-1.noarch", rows.StateTrashed),
	}
	out, err := reroot(rs, 1)
	if err != nil || len(out.ItemIds) != 2 || out.Roots[0] != "el10" || out.Roots[1] != "el10" {
		t.Fatalf("reroot to depth 1 = %+v, %v", out.Roots, err)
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

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}
