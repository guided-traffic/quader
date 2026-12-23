package build_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// TestR_RPM_002_RootsAtTheDepth: a path's root is its first depth directories and a root is one of the depth when it has exactly that
// many; a path above the depth has none. Microseconds.
func TestR_RPM_002_RootsAtTheDepth(t *testing.T) {
	if r, h, ok := build.RootOf("el10/x86_64/sub/a.rpm", 2); !ok || r != "el10/x86_64" || h != "sub/a.rpm" {
		t.Fatalf("RootOf = %q %q %v", r, h, ok)
	}
	if r, h, ok := build.RootOf("a.rpm", 0); !ok || r != "" || h != "a.rpm" {
		t.Fatalf("RootOf at depth 0 = %q %q %v", r, h, ok)
	}
	if _, _, ok := build.RootOf("el10/a.rpm", 2); ok {
		t.Fatal("a path above the depth has a root")
	}
	for _, c := range []struct {
		root  string
		depth int
		want  bool
	}{{"", 0, true}, {"", 1, false}, {"el10", 1, true}, {"el10", 2, false}, {"el10/x86_64", 2, true}} {
		if got := build.AtDepth(c.root, c.depth); got != c.want {
			t.Errorf("AtDepth(%q, %d) = %v", c.root, c.depth, got)
		}
	}
	if build.Under("", "repodata/repomd.xml") != "repodata/repomd.xml" || build.Under("el10", "comps.xml") != "el10/comps.xml" {
		t.Fatal("Under")
	}
}

func frames(t *testing.T, names ...string) []build.Frames {
	t.Helper()
	var out []build.Frames
	for _, n := range names {
		data := rpmtest.Build(rpmtest.Spec{Name: n, Version: "1.0", Release: "1", Arch: "noarch", Summary: "s"})
		p, err := rpmfile.Read(t.Context(), bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		e, err := repodata.Render(p, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(data)), FileTime: 1, Href: n + ".rpm"})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Compress())
	}
	return out
}

func unzstd(t *testing.T, b []byte) string {
	t.Helper()
	zr, err := zstd.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestR_RPM_011_RenderAGeneration: a generation of three packages and a group file writes the three package files, the group file plain
// and compressed, each under its SHA-256, and a repomd.xml that names them all with the build's time; the map of the retention names
// the same paths. An empty root writes three files of no package. Packages of a few hundred bytes. Milliseconds.
func TestR_RPM_011_RenderAGeneration(t *testing.T) {
	at := time.Unix(1767225600, 0)
	comps := []byte("<comps><group><id>core</id></group></comps>\n")
	g, err := build.Render(frames(t, "a", "b", "c"), []build.Attached{{Name: repodata.NameComps, Body: comps}}, at)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Files) != 5 || len(g.Hashed) != 5 {
		t.Fatalf("%d files, %d hashed; want 5", len(g.Files), len(g.Hashed))
	}
	md := string(g.RepoMD)
	for _, typ := range []string{"primary", "filelists", "other", "group", "group_zst"} {
		if !strings.Contains(md, `<data type="`+typ+`">`) {
			t.Errorf("repomd.xml names no %s:\n%s", typ, md)
		}
	}
	if !strings.Contains(md, "<revision>1767225600</revision>") {
		t.Errorf("repomd.xml's revision is not the build's time:\n%s", md)
	}
	for _, f := range g.Files {
		sum := sha256.Sum256(f.Body)
		if g.Hashed[f.Path] != hex.EncodeToString(sum[:]) || !strings.Contains(f.Path, hex.EncodeToString(sum[:])) {
			t.Errorf("%s does not carry its SHA-256", f.Path)
		}
		if !strings.Contains(md, `href="`+f.Path+`"`) {
			t.Errorf("repomd.xml does not name %s", f.Path)
		}
		if strings.HasSuffix(f.Path, "-primary.xml.zst") && !strings.Contains(unzstd(t, f.Body), `packages="3"`) {
			t.Errorf("primary does not list three packages")
		}
	}
	empty, err := build.Render(nil, nil, at)
	if err != nil || len(empty.Files) != 3 || !strings.Contains(unzstd(t, empty.Files[0].Body), `packages="0"`) {
		t.Fatalf("an empty root: %v, %d files", err, len(empty.Files))
	}
}

// TestR_RPM_012_RetentionAndRetiredRoots: a build gives up the paths of the dropped generations that no kept one names, and a root a
// change of the depth left goes once rpm.metadata_keep has passed. Microseconds.
func TestR_RPM_012_RetentionAndRetiredRoots(t *testing.T) {
	kept := []indexbuild.Generation{{Number: 3, Files: map[string]string{"repodata/x-primary.xml.zst": "x", "repodata/s-other.xml.zst": "s"}}}
	dropped := []indexbuild.Generation{
		{Number: 1, Files: map[string]string{"repodata/a-primary.xml.zst": "a", "repodata/s-other.xml.zst": "s"}},
		{Number: 2, Files: map[string]string{"repodata/a-primary.xml.zst": "a", "repodata/b-filelists.xml.zst": "b"}},
	}
	if got := build.GivenUp(kept, dropped); !slices.Equal(got, []string{"repodata/a-primary.xml.zst", "repodata/b-filelists.xml.zst"}) {
		t.Fatalf("GivenUp = %v", got)
	}
	now := time.Unix(10_000, 0)
	if gone, wait := build.Retired(now.Add(-30*time.Minute), now, time.Hour); gone || wait != 30*time.Minute {
		t.Fatalf("Retired within keep = %v %v", gone, wait)
	}
	if gone, _ := build.Retired(now.Add(-time.Hour), now, time.Hour); !gone {
		t.Fatal("a root retired keep ago stays")
	}
	all := build.AllFiles(append(kept, dropped...))
	if !slices.Contains(all, build.RepoMD) || !slices.Contains(all, build.RepoMDSig) || len(all) != 6 {
		t.Fatalf("AllFiles = %v", all)
	}
}

// TestR_RPM_019_RenderAMergedGeneration: a virtual repository's root renders from the merged chunks as a local one's from its frames: the
// three package files counting the merged packages and the merged attached documents beside them. Microseconds; two tiny elements.
func TestR_RPM_019_RenderAMergedGeneration(t *testing.T) {
	var m build.Merged
	for k := range m {
		m[k] = &repodata.Chunker{}
		m[k].Add([]byte(`<package pkgid="` + strings.Repeat("a", 64) + `"/>`))
		m[k].Add([]byte(`<package pkgid="` + strings.Repeat("b", 64) + `"/>`))
		m[k].Flush()
	}
	g, err := build.RenderMerged(m, []build.Attached{{Name: repodata.NameComps, Body: []byte("<comps/>\n")}}, time.Unix(1767225600, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Files) != 5 {
		t.Fatalf("%d files, want 5", len(g.Files))
	}
	for _, f := range g.Files[:3] {
		if body := unzstd(t, f.Body); !strings.Contains(body, `packages="2"`) || strings.Count(body, "<package ") != 2 {
			t.Errorf("%s:\n%s", f.Path, body)
		}
	}
}
