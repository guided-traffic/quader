package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
)

// R-RPM-016 (Q-RPM-59): a cached package is the version the row of its path names, also where the file's name gives none; the name alone
// says nothing then. Unit, microseconds, one row.
func TestR_RPM_016_ACachedPackageIsTheVersionItsRowNames(t *testing.T) {
	const file = "Packages/quader-test-rpm.rpm"
	f, tw, p := New(), newTwin(), formats.Path{Path: file}
	if info := f.Classify(p); info.Kind != formats.Content || info.Package != "" || info.Version != "" {
		t.Errorf("the path says %+v; want a package file of no version", info)
	}
	identity := func() [2]string {
		name, version, _, err := f.fillIdentity(context.Background(), nil, formats.CommitEvent{Path: p, Data: tw, Digests: digestsOf(nil), Inspection: &formats.Inspection{}})
		if err != nil {
			t.Fatal(err)
		}
		return [2]string{name, version}
	}
	if got := identity(); got != [2]string{} {
		t.Errorf("without a row the file is stored as %q; want no version", got)
	}
	tw.remote.pkgs = []rows.RemotePackage{{
		Path: file, Name: "quader-test-rpm", EVR: "1:1.0-1.el9", ChecksumType: "sha256", Checksum: digestsOf(nil).SHA256,
	}}
	if got := identity(); got != [2]string{"quader-test-rpm", "1:1.0-1.el9"} {
		t.Errorf("with a row the file is stored as %q; want the row's version", got)
	}
}

// digestsOf is what a row with a SHA-256 announces of body.
func digestsOf(body []byte) formats.Digests {
	sum := sha256.Sum256(body)
	return formats.Digests{SHA256: sum[:]}
}

// fetched stores body at p of a remote as the engine does: the format's hook reads it, then the commit.
func fetched(t *testing.T, h *formattest.Host, p string, body []byte) {
	t.Helper()
	ctx, at, a := context.Background(), formats.Path{Path: p}, remoteAdapter{f: New()}
	var ins *formats.Inspection
	if a.InspectsFill(at) {
		var err error
		rc := formats.RemoteContext{Repo: h.Repo(), Data: h.FormatData(ID)}
		if ins, err = a.InspectFill(ctx, rc, at, formattest.Spool(body)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Fill(ctx, at, MediaType, body, ins); err != nil {
		t.Fatal(err)
	}
}

// R-RPM-016 (Q-RPM-59, Q-RPM-85330): a cached package is stored under what the parsed row of its path says of it where its bytes were held
// to the row's checksum, else under what its own header says, its epoch included, else under the row's or its file name's version; a file
// whose header does not read is stored and marked. Whatever named it, the fill queues its description (R-RPM-026), and the version goes with
// the file. Unit, milliseconds, packages of a few hundred bytes.
func TestR_RPM_016_ACachedPackageIsNamedByItsRowElseItsHeaderElseItsFileName(t *testing.T) {
	const name, file = "quader-tiny", "Packages/quader-tiny-1.0-1.noarch.rpm"
	epoch := func(e uint32) []byte { return rpmtest.Build(rpmtest.Spec{Epoch: e, HasEpoch: true}) }
	for _, c := range []struct {
		name, path string
		row        *rows.RemotePackage
		of         []byte // the bytes the row names, nil for the body
		held       bool
		body       []byte
		want, mark string
	}{
		{"held to its row: the row names it", file, &rows.RemotePackage{Name: name, EVR: "3:1.0-1"}, nil, true, epoch(2), "3:1.0-1", ""},
		{"held to its row, whose file name names no package", "Packages/current.rpm", &rows.RemotePackage{Name: name, EVR: "3:1.0-1"}, nil, true, epoch(2), "3:1.0-1", ""},
		{"held to its row, a file that is no package", file, &rows.RemotePackage{Name: name, EVR: "3:1.0-1"}, nil, true, []byte("no package"), "3:1.0-1", ""},
		{"a row nothing held it to: the header names it", file, &rows.RemotePackage{Name: "extra", EVR: "3:1.0-1"}, []byte("other bytes"), false, epoch(2), "2:1.0-1", ""},
		{"the row of its bytes, a file that is no package", file, &rows.RemotePackage{Name: name, EVR: "3:1.0-1"}, nil, false, []byte("no package"), "3:1.0-1", "rpm_malformed"},
		{"a row of other bytes, a file that is no package", file, &rows.RemotePackage{Name: "extra", EVR: "3:1.0-1"}, []byte("other bytes"), false, []byte("no package"), "1.0-1", "rpm_malformed"},
		{"no row: the header's epoch is part of the version", file, nil, nil, false, epoch(2), "2:1.0-1", ""},
		{"no row: a header of epoch 0", file, nil, nil, false, epoch(0), "1.0-1", ""},
		{"no row: a header without an epoch", file, nil, nil, false, rpmtest.Build(rpmtest.Spec{}), "1.0-1", ""},
		{"no row: a file whose name names no package", "Packages/current.rpm", nil, nil, false, epoch(2), "2:1.0-1", ""},
		{"no row: a file that is no package", file, nil, nil, false, []byte("no package"), "1.0-1", "rpm_malformed"},
		{"no row: a header whose name no package has", file, nil, nil, false, rpmtest.Build(rpmtest.Spec{Name: "-dash"}), "1.0-1", "rpm_name_invalid"},
	} {
		t.Run("R-RPM-016 "+c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class = formats.Remote
			h := formattest.NewHost(New(), o)
			if c.row != nil {
				c.row.Path, c.row.ChecksumType = c.path, "sha256"
				if c.row.Checksum = digestsOf(c.body).SHA256; c.of != nil {
					c.row.Checksum = digestsOf(c.of).SHA256
				}
				twinOf(h).parsed(h.Ref().ID, "", *c.row)
			}
			if c.held {
				if _, err := h.FillHeld(context.Background(), formats.Path{Path: c.path}, MediaType, c.body, nil, digestsOf(c.body)); err != nil {
					t.Fatal(err)
				}
			} else {
				fetched(t, h, c.path, c.body)
			}
			vs := h.StoredVersions()
			if len(vs) != 1 || vs[0].Package != name || vs[0].Version != c.want {
				t.Fatalf("stored as %+v, want %s %s", vs, name, c.want)
			}
			it, found, err := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: c.path})
			if err != nil || !found {
				t.Fatalf("the file: %t %v", found, err)
			}
			if got, want := twinOf(h).remote.describe, []string{fmt.Sprint(it.Ref.ID, " ", name)}; !slices.Equal(got, want) {
				t.Errorf("queued the description of %q, want %q", got, want)
			}
			if got := h.ItemProperties(it.Ref.ID)["rpm.unread"]; got != c.mark {
				t.Errorf("marked %q, want %q", got, c.mark)
			}
			if err := h.Remove(context.Background(), nil, "delete", c.path); err != nil {
				t.Fatal(err)
			}
			if vs := h.StoredVersions(); len(vs) != 0 {
				t.Errorf("the file is gone and %+v stays", vs)
			}
		})
	}
}

// R-RPM-016 (Q-RPM-20090): a package whose row was there when its fetch began and is gone at the commit is stored under its header's version:
// the commit that neither a row nor the header names asks for the header. Unit, milliseconds, one package of a few hundred bytes.
func TestR_RPM_016_APackageWhoseRowWentDuringItsFetchIsNamedByItsHeader(t *testing.T) {
	const file = "Packages/quader-tiny-1.0-1.noarch.rpm"
	o := hostOptions()
	o.Class = formats.Remote
	h := formattest.NewHost(New(), o)
	body := rpmtest.Build(rpmtest.Spec{Epoch: 2, HasEpoch: true})
	if _, err := h.Fill(context.Background(), formats.Path{Path: file}, MediaType, body, nil); err != nil {
		t.Fatal(err)
	}
	if vs := h.StoredVersions(); len(vs) != 1 || vs[0].Version != "2:1.0-1" {
		t.Errorf("stored as %+v, want the header's 2:1.0-1", vs)
	}
}

// R-RPM-016 (Q-RPM-20090): a package held to a checksum is the version of the row with that checksum alone: where the row of its path names
// other bytes at the commit, its header names it. Unit, milliseconds, one package of a few hundred bytes.
func TestR_RPM_016_APackageHeldToAnotherRowsChecksumIsNamedByItsHeader(t *testing.T) {
	const file = "Packages/quader-tiny-1.0-1.noarch.rpm"
	o := hostOptions()
	o.Class = formats.Remote
	h := formattest.NewHost(New(), o)
	body := rpmtest.Build(rpmtest.Spec{Epoch: 2, HasEpoch: true})
	twinOf(h).parsed(h.Ref().ID, "", rows.RemotePackage{
		Path: file, Name: "extra", EVR: "3:1.0-1", ChecksumType: "sha256", Checksum: digestsOf([]byte("other bytes")).SHA256,
	})
	if _, err := h.FillHeld(context.Background(), formats.Path{Path: file}, MediaType, body, nil, digestsOf(body)); err != nil {
		t.Fatal(err)
	}
	if vs := h.StoredVersions(); len(vs) != 1 || vs[0].Package != "quader-tiny" || vs[0].Version != "2:1.0-1" {
		t.Errorf("stored as %+v, want the header's quader-tiny 2:1.0-1", vs)
	}
}

// R-RPM-016 (R-API-081): a cached version goes with its last file. Where its lead goes while another architecture's file is stored, that
// file leads it; one removal of both files takes it once. Unit, milliseconds, two packages of a few hundred bytes.
func TestR_RPM_016_ACachedVersionGoesWithItsLastFile(t *testing.T) {
	const arm, x86 = "Packages/quader-tiny-1.0-1.aarch64.rpm", "Packages/quader-tiny-1.0-1.x86_64.rpm"
	for _, c := range []struct {
		name     string
		removals [][]string
		leads    []string // the lead after each removal, "" for a version that is gone
	}{
		{"the first file, then the other", [][]string{{x86}, {arm}}, []string{arm, ""}},
		{"the other file, then the first", [][]string{{arm}, {x86}}, []string{x86, ""}},
		{"both at once", [][]string{{x86, arm}}, []string{""}},
	} {
		t.Run("R-RPM-016 "+c.name, func(t *testing.T) {
			o := hostOptions()
			o.Class = formats.Remote
			h := formattest.NewHost(New(), o)
			fetched(t, h, x86, rpmtest.Build(rpmtest.Spec{Arch: "x86_64"}))
			fetched(t, h, arm, rpmtest.Build(rpmtest.Spec{Arch: "aarch64"}))
			lead := func() string {
				vs := h.StoredVersions()
				if len(vs) == 0 {
					return ""
				}
				if len(vs) != 1 || vs[0].Version != "1.0-1" {
					t.Fatalf("stored as %+v, want the one version 1.0-1", vs)
				}
				return vs[0].LeadPath
			}
			if got := lead(); got != x86 {
				t.Fatalf("led by %q, want the first file fetched", got)
			}
			for i, paths := range c.removals {
				if err := h.Remove(context.Background(), nil, "delete", paths...); err != nil {
					t.Fatal(err)
				}
				if got := lead(); got != c.leads[i] {
					t.Errorf("without %v the version's lead is %q, want %q", paths, got, c.leads[i])
				}
			}
		})
	}
}

// R-RPM-016 (R-RPM-004): a package has one version whichever names it: its header and the primary's entry of it spell the same one. Unit,
// milliseconds.
func TestR_RPM_016_AHeaderAndARowSpellOneVersion(t *testing.T) {
	for want, spec := range map[string]rpmtest.Spec{
		"1.0-1": {}, "1.1-1": {Version: "1.1", HasEpoch: true}, "2:1.0~rc1-3.el10": {Version: "1.0~rc1", Release: "3.el10", Epoch: 2, HasEpoch: true},
	} {
		body := rpmtest.Build(spec)
		p, err := rpmfile.Read(context.Background(), bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		tree, err := rpmtree.Build([]rpmtree.Package{{Href: "a.rpm", Body: body}}, nil, time.Unix(1765000000, 0), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, err := repodata.Decompress(t.Context(), bytes.NewReader(tree.Files[tree.Primary]), tree.Primary, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{evrOf(p)}
		if _, err := repodata.ReadPrimary(r, repodata.DefaultLimits(), nil, func(p repodata.PackageRow) error {
			got = append(got, p.EVR.String())
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []string{want, want}) {
			t.Errorf("the header and the row say %q, want %s twice", got, want)
		}
	}
}
