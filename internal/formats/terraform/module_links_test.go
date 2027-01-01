package terraform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/test/gitstub"
)

// treeEntry is an entry of a repository in the cases of links: a file with a body, a folder (its name ends in "/") or a link to another.
type treeEntry struct{ name, body, link string }

// topDir is the directory codeload.github.com packs the tree of the cases below.
const topDir = "terraform-aws-network-" + moduleCommit + "/"

// packTree is the tar.gz of a repository's entries, each below top, a script (*.sh) with its executable bit.
func packTree(top string, es ...treeEntry) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range es {
		h := &tar.Header{Name: top + e.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e.body))}
		switch {
		case e.link != "":
			h.Typeflag, h.Linkname, h.Mode, h.Size = tar.TypeSymlink, e.link, 0o777, 0
		case strings.HasSuffix(e.name, "/"):
			h.Typeflag, h.Mode = tar.TypeDir, 0o755
		case strings.HasSuffix(e.name, ".sh"):
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(e.body))
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// gitArchived is the archive Quader stores of a Git commit of the same entries; Git keeps no empty folder.
func gitArchived(b gitBounds, es ...treeEntry) ([]byte, error) {
	var files []gitstub.File
	for _, e := range es {
		if !strings.HasSuffix(e.name, "/") {
			files = append(files, gitstub.File{Path: e.name, Content: e.body, Link: e.link, Executable: strings.HasSuffix(e.name, ".sh")})
		}
	}
	commit, objs := gitstub.Commit(files, "m")
	var all []gitstub.Object
	for _, o := range objs {
		all = append(all, o)
	}
	read, err := readPack(context.Background(), bytes.NewReader(gitstub.Pack(all)), b)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	_, err = treeArchive(context.Background(), read, commit, &out, b)
	return out.Bytes(), err
}

// stored lists an archive as "name mode content", sorted.
func stored(t *testing.T, archive []byte) []string {
	t.Helper()
	tr := tar.NewReader(mustGunzip(t, archive))
	var out []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			slices.Sort(out)
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			t.Errorf("%s is stored with the type %q", h.Name, h.Typeflag)
		}
		b, _ := io.ReadAll(tr)
		out = append(out, strings.TrimSpace(h.Name+" "+strconv.FormatInt(h.Mode, 8)+" "+string(b)))
	}
}

// wantRefused holds err to the 502 of an upstream's archive whose sentence says each of says and never GitHub's top directory.
func wantRefused(t *testing.T, name string, err error, says ...string) {
	t.Helper()
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.UpstreamFailed || strings.Contains(e.Detail, topDir[:len(topDir)-1]) {
		t.Errorf("%s: %v, want 502 without the top directory", name, err)
		return
	}
	for _, s := range says {
		if !strings.Contains(e.Detail, s) {
			t.Errorf("%s: %q, want it to say %q", name, e.Detail, s)
		}
	}
}

// chain is n links in a row, x01 to the file main.tf.
func chain(last string, n int) []treeEntry {
	es := []treeEntry{{name: "main.tf", body: "m"}}
	for i := 1; i <= n; i++ {
		to := fmt.Sprintf("c%02d", i+1)
		if i == n {
			to = "main.tf"
		}
		es = append(es, treeEntry{name: fmt.Sprintf("c%02d", i), link: to})
	}
	es[1].name = last
	return es
}

// TestR_TF_017_ALinkOfARepositoryIsStoredAsWhatItNames: in the archives Quader writes, of GitHub's archive and of a Git commit's tree
// alike, a link to a file is that file with its mode, a link to a folder that folder with everything below it, resolved step by step and
// through other links; a link whose target the repository's archive does not hold is left out, unless it is named as a configuration
// file, which refuses the archive, as does a link that leaves the repository or names a folder that holds it. The stored archive passes
// the strict check of an upload and is the same for the same bytes (R-TF-017, Q-TF-121). Milliseconds; archives and packs under 4 KiB.
func TestR_TF_017_ALinkOfARepositoryIsStoredAsWhatItNames(t *testing.T) {
	main := treeEntry{name: "main.tf", body: "m"}
	for _, tc := range []struct {
		name    string
		entries []treeEntry
		want    []string // the stored entries beside main.tf
		refused []string // what the refusal says
	}{
		{
			name: "a link before its target", entries: []treeEntry{main, {name: "a/"}, {name: "a/x.tf", link: "../z/run.sh"}, {name: "z/"}, {name: "z/run.sh", body: "r"}},
			want: []string{"a/ 755", "a/x.tf 755 r", "z/ 755", "z/run.sh 755 r"},
		},
		{name: "a link after its target", entries: []treeEntry{main, {name: "z.tf", link: "./main.tf"}}, want: []string{"z.tf 644 m"}},
		{name: "a link to an empty file", entries: []treeEntry{main, {name: "e", body: ""}, {name: "f", link: "e"}}, want: []string{"e 644", "f 644"}},
		{
			name: "a link to a folder with a subfolder", entries: []treeEntry{main, {name: "modules/"}, {name: "modules/net/"}, {name: "modules/net/main.tf", body: "n"}, {name: "profiles", link: "modules/"}},
			want: []string{"modules/ 755", "modules/net/ 755", "modules/net/main.tf 644 n", "profiles/ 755", "profiles/net/ 755", "profiles/net/main.tf 644 n"},
		},
		{
			name: "a linked folder that holds links", entries: []treeEntry{main, {name: "d/"}, {name: "d/gone", link: "nope"}, {name: "d/s", link: "../e"}, {name: "d/x.tf", link: "../main.tf"}, {name: "e/"}, {name: "e/f", body: "f"}, {name: "l", link: "d"}},
			want: []string{"d/ 755", "d/s/ 755", "d/s/f 644 f", "d/x.tf 644 m", "e/ 755", "e/f 644 f", "l/ 755", "l/s/ 755", "l/s/f 644 f", "l/x.tf 644 m"},
		},
		{name: "a link through another link", entries: []treeEntry{main, {name: "a", link: "b"}, {name: "b", link: "main.tf"}}, want: []string{"a 644 m", "b 644 m"}},
		{
			name: "a path through a linked folder and back", entries: []treeEntry{main, {name: "d/"}, {name: "d/s/"}, {name: "d/s/f", body: "f"}, {name: "e", link: "d/s"}, {name: "g", link: "e/../s/f"}},
			want: []string{"d/ 755", "d/s/ 755", "d/s/f 644 f", "e/ 755", "e/f 644 f", "g 644 f"},
		},
		{name: "a chain of 40", entries: chain("c01", 40)[:2], want: nil}, // replaced below
		{name: "no target", entries: []treeEntry{main, {name: "ci", link: "common/ci"}}},
		{name: "a file as a folder", entries: []treeEntry{main, {name: "x", link: "main.tf/"}, {name: "y", link: "main.tf/../main.tf"}}},
		{name: "a link to itself", entries: []treeEntry{main, {name: "x", link: "x"}}},
		{name: "a ring of two", entries: []treeEntry{main, {name: "x", link: "y"}, {name: "y", link: "x"}}},
		{
			name: "no target, a configuration file", entries: []treeEntry{main, {name: "p/"}, {name: "p/version.tf", link: "../common/version.tf"}},
			refused: []string{`"p/version.tf"`, `"../common/version.tf"`, "does not hold", "submodule"},
		},
		{name: "a link to itself, a configuration file", entries: []treeEntry{main, {name: "x.tofu", link: "x.tofu"}}, refused: []string{`"x.tofu"`, "does not hold"}},
		{name: "a ring of two, a configuration file", entries: []treeEntry{main, {name: "x.tf.json", link: "y"}, {name: "y", link: "x.tf.json"}}, refused: []string{`"x.tf.json" is a link to "y"`, "does not hold"}},
		{name: "a chain of 41, a configuration file", entries: chain("x.tf", 41), refused: []string{`"x.tf" is a link to "c02"`, "does not hold"}},
		{name: "an absolute target", entries: []treeEntry{main, {name: "x", link: "/etc/passwd"}}, refused: []string{`"x" is a link to the absolute path "/etc/passwd"`}},
		{name: "a target two above the root", entries: []treeEntry{main, {name: "x", link: "../../y"}}, refused: []string{`"x" is a link to "../../y"`, "leaves"}},
		{name: "a target beside the top directory", entries: []treeEntry{main, {name: "x", link: "../y"}}, refused: []string{`"x" is a link to "../y"`, "leaves the repository"}},
		{
			name: "a target that leaves through a link", entries: []treeEntry{main, {name: "d/"}, {name: "d/f", body: "f"}, {name: "g", link: "x/y/e/../../z"}, {name: "x/"}, {name: "x/y/"}, {name: "x/y/e", link: "../../d"}},
			refused: []string{`"g" is a link to "x/y/e/../../z"`, "leaves the repository"},
		},
		{name: "a link to its folder", entries: []treeEntry{main, {name: "a/"}, {name: "a/up", link: "."}}, refused: []string{`"a/up" is a link to "."`, "holds the link itself"}},
		{name: "a link to the root", entries: []treeEntry{main, {name: "a/"}, {name: "a/up", link: ".."}}, refused: []string{`"a/up" is a link to ".."`, "holds the link itself"}},
		{name: "two folders that hold a link to each other", entries: []treeEntry{main, {name: "a/"}, {name: "a/x", link: "../b"}, {name: "b/"}, {name: "b/y", link: "../a"}}, refused: []string{"holds the link itself"}},
	} {
		if tc.name == "a chain of 40" { // c01 follows 41 links and is left out, c02 follows 40
			tc.entries, tc.want = chain("c01", 41), nil
			for i := 2; i <= 41; i++ {
				tc.want = append(tc.want, fmt.Sprintf("c%02d 644 m", i))
			}
		}
		for writer, write := range map[string]func() ([]byte, error){
			"GitHub's archive": func() ([]byte, error) { return stripped(packTree(topDir, tc.entries...)) },
			"a Git commit": func() ([]byte, error) {
				b, err := gitArchived(defaultGitBounds, tc.entries...)
				return b, refusedGit(formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}, err)
			},
		} {
			out, err := write()
			if tc.refused != nil {
				wantRefused(t, tc.name+", "+writer, err, tc.refused...)
				continue
			}
			if err != nil {
				t.Errorf("%s, %s: %v", tc.name, writer, err)
				continue
			}
			want := append([]string{"main.tf 644 m"}, tc.want...)
			slices.Sort(want)
			if got := stored(t, out); !slices.Equal(got, want) {
				t.Errorf("%s, %s: stored %q, want %q", tc.name, writer, got, want)
			}
			if _, err := tarNames(context.Background(), bytes.NewReader(out), Format{}.Descriptor().Limits, nil); err != nil {
				t.Errorf("%s, %s: the stored archive fails the check of an upload: %v", tc.name, writer, err)
			}
			if again, err := write(); err != nil || !bytes.Equal(again, out) {
				t.Errorf("%s, %s: a second run gives other bytes (%v)", tc.name, writer, err)
			}
		}
	}
}

// TestR_TF_017_AnArchivesLinksAreHeldToTheSharedReadersRules: what only a crafted archive of GitHub's or Mercurial's form holds: a link at
// the name of a folder with entries or of a file, an entry below a link, a hard link, each refused by the entry's name in the repository;
// the record Mercurial adds is no link's target, and a tree whose every link is left out holds nothing (R-TF-017, Q-TF-121, Q-ARCH-1597).
// Milliseconds; archives under 1 KiB.
func TestR_TF_017_AnArchivesLinksAreHeldToTheSharedReadersRules(t *testing.T) {
	main := treeEntry{name: "main.tf", body: "m"}
	d := treeEntry{name: "d/f", body: "f"}
	for name, tc := range map[string]struct {
		entries []treeEntry
		says    []string
	}{
		"a link at a folder's name": {[]treeEntry{main, {name: "foo/f", body: "f"}, d, {name: "foo", link: "d"}}, []string{`"foo" is a link to "d"`, "entries of its own"}},
		"a link at a file's name":   {[]treeEntry{main, d, {name: "d/f", link: "../main.tf"}}, []string{`the name "d/f" is used by two entries`}},
		"an entry below a link":     {[]treeEntry{main, d, {name: "foo", link: "d"}, {name: "foo/f", body: "f"}}, []string{`"foo/f" lies below the link "foo"`}},
		"a link that leaves the archive through a later one": {
			[]treeEntry{main, {name: "g", link: "d/up/../../z"}, {name: "d/up", link: ".."}}, []string{`"d/up" is a link through which the link "g" to "d/up/../../z" leaves the archive`},
		},
		"nothing but a link left out":  {[]treeEntry{{name: "ci", link: "common/ci"}}, []string{"nothing below its top directory"}},
		"a name longer than the bound": {[]treeEntry{main, {name: strings.Repeat("a/", 1500) + "f", body: "f"}, {name: strings.Repeat("b", 2000), link: "a"}}, []string{"4096 bytes"}},
	} {
		_, err := stripped(packTree(topDir, tc.entries...))
		wantRefused(t, name, err, tc.says...)
	}
	hard := tarGzOf(tar.Header{Name: topDir + "main.tf", Typeflag: tar.TypeReg}, tar.Header{Name: topDir + "l", Typeflag: tar.TypeLink, Linkname: topDir + "main.tf"})
	_, err := stripped(hard)
	wantRefused(t, "a hard link", err, `entry "l" is a hard link`)

	var out bytes.Buffer
	hg := packTree("net-0123456789ab/", treeEntry{name: hgArchival, body: "node: 0123456789ab"}, main, treeEntry{name: "a", link: hgArchival}, treeEntry{name: "b.tf", link: "main.tf"})
	left, err := repackModule(context.Background(), bytes.NewReader(hg), &out, Format{}.Descriptor().Limits, func(name string) bool { return name == hgArchival })
	if want := []string{"b.tf 644 m", "main.tf 644 m"}; err != nil || left != (leftOut{1, "a"}) || !slices.Equal(stored(t, out.Bytes()), want) {
		t.Errorf("a Mercurial archive: %v, left out %+v, stored %q", err, left, stored(t, out.Bytes()))
	}
}

// TestR_ARCH_028_TheCopiesOfLinksAreBounded: what links stand for counts with the tree's own entries and bytes and is met before the first
// copy is written: folders that double from link to link end at the entries, copies and a blob under many names at the bytes; the content
// of the targets is held to the reader's memory. The upstream's compressed bytes are kept up to the bound: an archive past it is refused
// with a link and stored without one (R-TF-017, Q-TF-121). Milliseconds; archives and packs under 4 KiB.
func TestR_ARCH_028_TheCopiesOfLinksAreBounded(t *testing.T) {
	doubling := []treeEntry{{name: "d00/"}, {name: "d00/f", body: "f"}}
	for i := 1; i < 25; i++ {
		before := fmt.Sprintf("../d%02d", i-1)
		doubling = append(doubling, treeEntry{name: fmt.Sprintf("d%02d/", i)}, treeEntry{name: fmt.Sprintf("d%02d/a", i), link: before}, treeEntry{name: fmt.Sprintf("d%02d/b", i), link: before})
	}
	body := strings.Repeat("0123456789", 10)
	copies := []treeEntry{{name: "f", body: body}, {name: "a", link: "f"}, {name: "b", link: "f"}}
	noise := make([]byte, 700)
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise)
	plain := []treeEntry{{name: "main.tf", body: string(noise)}}
	linked := append(slices.Clone(plain), treeEntry{name: "x", link: "main.tf"})
	for _, tc := range []struct {
		name    string
		entries []treeEntry
		l       untrusted.Limits
		b       gitBounds
		says    string // "" for a stored archive
	}{
		{"folders that double", doubling, untrusted.Limits{}, gitBounds{Entries: 10_000, Expanded: 1 << 30}, "more than 10000 entries"},
		{"copies past the bytes", copies, untrusted.Limits{StreamBytes: 250}, gitBounds{Entries: 10, Expanded: 250}, "larger than 250 bytes"},
		{"copies within the bytes", copies, untrusted.Limits{StreamBytes: 300}, gitBounds{Entries: 3, Expanded: 300}, ""},
		{"a blob under many names", []treeEntry{{name: "a", body: body}, {name: "b", body: body}, {name: "c", body: body}}, untrusted.Limits{StreamBytes: 250}, gitBounds{Entries: 10, Expanded: 250}, "more than 250 bytes|larger than 250 bytes"},
		{"targets past the memory", []treeEntry{{name: "f", body: strings.Repeat(body, 20)}, {name: "a", link: "f"}}, untrusted.Limits{UncompressedBytes: 1000}, gitBounds{}, "read into memory"},
		{"a kept body past the bound, with a link", linked, untrusted.Limits{UncompressedBytes: 500}, gitBounds{}, "holds a symbolic link and is larger than 500 bytes"},
		{"a body past the bound without a link", plain, untrusted.Limits{UncompressedBytes: 500}, gitBounds{}, ""},
	} {
		check := func(writer string, err error, wrote int) {
			switch {
			case tc.says == "" && err != nil:
				t.Errorf("%s, %s: %v", tc.name, writer, err)
			case tc.says != "" && (err == nil || !slices.ContainsFunc(strings.Split(tc.says, "|"), func(s string) bool { return strings.Contains(err.Error(), s) })):
				t.Errorf("%s, %s: %v, want %q", tc.name, writer, err, tc.says)
			case tc.says != "" && wrote > 4<<10:
				t.Errorf("%s, %s: %d bytes were written before the bound", tc.name, writer, wrote)
			}
		}
		var out bytes.Buffer
		_, err := repackModule(context.Background(), bytes.NewReader(packTree(topDir, tc.entries...)), &out, tc.l, nil)
		check("GitHub's archive", err, out.Len())
		if tc.b.Entries > 0 {
			tc.b.Objects, tc.b.Bytes, tc.b.DeltaDepth = 100, 1<<20, 1
			b, err := gitArchived(tc.b, tc.entries...)
			check("a Git commit", err, len(b))
		}
	}
}

// TestR_ARCH_028_AModulesRatioIsTheArchives: the upload, a remote's rewrite and the reindex hold the ratio of 100:1 over the archive
// (Q-ARCH-219290), whose allowance is lowered to 64 KiB. A README of zeros behind other content is read by all three, many small files of
// zeros are refused by all three. Milliseconds; archives under 70 KiB.
func TestR_ARCH_028_AModulesRatioIsTheArchives(t *testing.T) {
	noise := make([]byte, 64<<10)
	_, _ = rand.NewChaCha8([32]byte{}).Read(noise)
	main := treeEntry{name: "main.tf", body: "m"}
	small := []treeEntry{main}
	for i := range 40 {
		small = append(small, treeEntry{name: fmt.Sprintf("test/%d.bin", i), body: string(make([]byte, 127<<10))})
	}
	lim := Format{}.Descriptor().Limits.Tighten(untrusted.Limits{RatioAllowance: 64 << 10})
	for name, tc := range map[string]struct {
		entries []treeEntry
		says    string // "" for an archive that is read
	}{
		"a README of zeros behind other content": {[]treeEntry{main, {name: "a.bin", body: string(noise)}, {name: "README.md", body: "# net\n" + string(make([]byte, 1<<20))}}, ""},
		"many small files of zeros":              {small, "the archive unpacks to more than 100 times its packed bytes and 64 KiB at entry "},
	} {
		wrong := func(err error) bool {
			return (err == nil) != (tc.says == "") || err != nil && !strings.Contains(err.Error(), tc.says)
		}
		plain := packTree("", tc.entries...)
		_, doc, err := readArchive(context.Background(), memSource(plain), lim)
		if wrong(err) || err != nil && !untrusted.IsTooLarge(err) || err == nil && doc.Readme.Text != "# net\n" {
			t.Errorf("%s, the upload: %v, README %q", name, err, doc.Readme.Text)
		}
		if _, err := repackModule(context.Background(), bytes.NewReader(packTree(topDir, tc.entries...)), io.Discard, lim, nil); wrong(err) {
			t.Errorf("%s, the rewrite: %v", name, err)
		}
		if _, err := moduledoc.FromTarGz(context.Background(), bytes.NewReader(plain), lim, ""); wrong(err) {
			t.Errorf("%s, the reindex: %v", name, err)
		}
	}
}

// TestR_TF_022_ALinkedFileIsDocumentedAsItsTarget: the version's page shows of an archive Quader wrote the README and the inputs of the
// files its links name, and of an archive stored as its upstream served it nothing for a link (R-TF-022, Q-TF-121, Q-TF-122). An HTTPS
// archive's contained link is stored unchanged; one that leaves the archive, an absolute one, a hard link and an entry below a link are
// refused. Milliseconds; archives under 1 KiB.
func TestR_TF_022_ALinkedFileIsDocumentedAsItsTarget(t *testing.T) {
	ctx := context.Background()
	entries := []treeEntry{
		{name: "README.md", link: "docs/intro.md"},
		{name: "docs/"},
		{name: "docs/intro.md", body: "# The module\n"},
		{name: "main.tf", body: "output \"x\" {}\n"},
		{name: "shared/"},
		{name: "shared/variables.tf", body: "variable \"zone\" {}\n"},
		{name: "variables.tf", link: "shared/variables.tf"},
	}
	inspect := func(loc string, archive []byte) (moduledoc.Module, error) {
		o := hostOptions()
		o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
		o.Data.(*memStore).documents = map[string][]byte{LocationPath(moduleUpstreamPkg, moduleGitHub): locationDoc(loc)}
		path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, moduleGitHub, ArchiveTarGz)}
		ins, err := (remoteAdapter{}).InspectFill(ctx, fillContext(formattest.NewHost(Format{}, o)), path, formattest.Spool(archive))
		if err != nil {
			return moduledoc.Module{}, err
		}
		return ins.Payload.(*remoteModuleArchive).doc, nil
	}
	written, err := stripped(packTree(topDir, entries...))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := inspect(moduleGitHubLoc, written)
	if err != nil || doc.Readme.Text != "# The module\n" || doc.Interface == nil || len(doc.Interface.Inputs) != 1 || len(doc.Interface.Outputs) != 1 {
		t.Errorf("a written archive documents %+v (%v), want the README and the input of the links' targets", doc, err)
	}

	const https = "https://cdn.example.com/net.tar.gz"
	doc, err = inspect(https, packTree("", entries...))
	if err != nil || doc.Readme.File != "" || doc.Interface == nil || len(doc.Interface.Inputs) != 0 || len(doc.Interface.Outputs) != 1 {
		t.Errorf("an archive stored as served documents %+v (%v), want nothing of its links", doc, err)
	}
	main := treeEntry{name: "main.tf", body: "m"}
	for name, b := range map[string][]byte{
		"an absolute target":   packTree("", main, treeEntry{name: "x", link: "/etc/passwd"}),
		"a target outside":     packTree("", main, treeEntry{name: "x", link: "../y"}),
		"an entry below links": packTree("", main, treeEntry{name: "d/f", body: "f"}, treeEntry{name: "l", link: "d"}, treeEntry{name: "l/f", body: "f"}),
		"a hard link":          tarGzOf(tar.Header{Name: "main.tf", Typeflag: tar.TypeReg}, tar.Header{Name: "l", Typeflag: tar.TypeLink, Linkname: "main.tf"}),
	} {
		if _, err := inspect(https, b); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s in an HTTPS archive: %v, want 502", name, err)
		}
	}
}

// TestR_ARCH_028_AReplicaWithoutRoomDoesNotRefuseTheUpstreamsArchive: the rewrite of an archive runs beside its request and is charged to it;
// a guard without room ends it with its own refusal and not with one of the archive. Unit, microseconds; an archive of one file.
func TestR_ARCH_028_AReplicaWithoutRoomDoesNotRefuseTheUpstreamsArchive(t *testing.T) {
	archive := packTree(topDir, treeEntry{name: "main.tf", body: "m"})
	rewrite := func(l *formattest.WorkLedger) error {
		rq := httptest.NewRequestWithContext(l.In(t.Context()), http.MethodGet, "https://"+codeloadHost+"/acme/net/legacy.tar.gz/v1.0.0", nil)
		resp := &http.Response{Request: rq, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(archive))}
		if err := acceptModuleArchive(formats.Path{Path: "acme/net/aws/1.0.0/archive"}, resp); err != nil {
			t.Fatal(err)
		}
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}
	if err := rewrite(&formattest.WorkLedger{Refuse: true}); !untrusted.NoRoom(err) {
		t.Errorf("%v, want the guard's refusal", err)
	}
	var room formattest.WorkLedger
	if err := rewrite(&room); err != nil || room.Charged == 0 {
		t.Errorf("%v, %d bytes charged", err, room.Charged)
	}
}
