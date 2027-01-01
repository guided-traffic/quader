package repodata_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func docLimits() untrusted.Limits {
	l := untrusted.DefaultLimits()
	l.DocumentBytes = 16 << 20
	return l
}

// The repomd.xml Quader writes names its files without open-checksum and open-size, in a fixed order, and reads back; so does
// createrepo_c's.
func TestR_RPM_005_RepoMD(t *testing.T) {
	_, group := repodata.Attached("group", "comps.xml", []byte("<comps/>"), false, 7)
	_, groupZst := repodata.Attached("group_zst", "comps.xml", []byte("<comps/>"), true, 7)
	files := []repodata.Data{
		group,
		{Type: "other", Checksum: strings.Repeat("c", 64), Size: 3, Location: "repodata/c-other.xml.zst", Timestamp: 7},
		{Type: "primary", Checksum: strings.Repeat("a", 64), Size: 1, Location: "repodata/a-primary.xml.zst", Timestamp: 7},
		groupZst,
	}
	doc := repodata.RepoMD(7, files)
	if bytes.Contains(doc, []byte("open-")) {
		t.Errorf("repomd.xml holds open-checksum or open-size:\n%s", doc)
	}
	m, err := repodata.ReadRepoMD(doc, docLimits())
	if err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, d := range m.Data {
		types = append(types, d.Type)
	}
	if m.Revision != "7" || strings.Join(types, " ") != "primary other group group_zst" {
		t.Errorf("read back: revision %q, types %v", m.Revision, types)
	}
	if !strings.HasSuffix(groupZst.Location, "-comps.xml.zst") || !strings.HasSuffix(group.Location, "-comps.xml") {
		t.Errorf("attached locations %q, %q", group.Location, groupZst.Location)
	}
	cr, err := repodata.ReadRepoMD(testdata(t, "createrepo", "repomd.xml"), docLimits())
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := cr.Find("primary"); !ok || p.Size != 1059 || p.OpenSize != 3555 || p.ChecksumType != "sha256" || !strings.HasPrefix(p.Location, "repodata/") {
		t.Errorf("createrepo_c's primary: %+v", p)
	}
}

func TestR_RPM_016_UpstreamRepoMDIsChecked(t *testing.T) {
	data := func(typ, sumType, sum, href string) string {
		return fmt.Sprintf(`<data type="%s"><checksum type="%s">%s</checksum><location href="%s"/></data>`, typ, sumType, sum, href)
	}
	sha := strings.Repeat("a", 64)
	doc := func(body string) []byte {
		return []byte(`<repomd xmlns="http://linux.duke.edu/metadata/repo"><revision>1</revision>` + body + `</repomd>`)
	}
	for label, body := range map[string]string{
		"an absolute location":   data("primary", "sha256", sha, "/etc/passwd"),
		"a location above":       data("primary", "sha256", sha, "../x.xml.gz"),
		"a location with a host": data("primary", "sha256", sha, "https://example.com/x.xml.gz"),
		"md5":                    data("primary", "md5", strings.Repeat("a", 32), "repodata/x.xml.gz"),
		"a short checksum":       data("primary", "sha256", "abc", "repodata/x.xml.gz"),
		"two locations":          strings.Replace(data("primary", "sha256", sha, "repodata/a.xml.gz"), "</data>", `<location href="repodata/b.xml.gz"/></data>`, 1),
		"no location":            strings.Replace(data("primary", "sha256", sha, "repodata/a.xml.gz"), "location", "place", 1),
		"a type twice":           data("primary", "sha256", sha, "repodata/a.xml.gz") + data("primary", "sha256", sha, "repodata/b.xml.gz"),
	} {
		if _, err := repodata.ReadRepoMD(doc(body), docLimits()); !errors.Is(err, repodata.ErrInvalid) {
			t.Errorf("%s: err = %v", label, err)
		}
	}
	dtd := []byte(`<?xml version="1.0"?><!DOCTYPE r [<!ENTITY a "b">]>` + string(doc(data("primary", "sha256", sha, "repodata/a.xml.gz"))))
	if _, err := repodata.ReadRepoMD(dtd, docLimits()); err == nil {
		t.Error("a document type declaration was read")
	}
	if _, err := repodata.ReadRepoMD(doc(data("primary", "sha", strings.Repeat("b", 40), "repodata/a.xml.gz")), docLimits()); err != nil {
		t.Errorf("SHA-1 named sha: %v", err)
	}
}

func readRows(t *testing.T, r io.Reader, lim repodata.Limits) ([]repodata.PackageRow, error) {
	t.Helper()
	var rows []repodata.PackageRow
	_, err := repodata.ReadPrimary(r, lim, nil, func(p repodata.PackageRow) error {
		p.Raw = bytes.Clone(p.Raw)
		rows = append(rows, p)
		return nil
	})
	return rows, err
}

// TestR_RPM_016_BothFormsOfPrimaryAreHeldToOneChecksum: what repomd.xml says of a file. Both forms of primary are held to the
// open-checksum of primary, or to that of the zchunk form where primary has none Quader reads; with none the zchunk form is unstated. One
// form alone and every other file are held to nothing, whatever their open-checksum. Unit, microseconds, documents of a few hundred bytes.
func TestR_RPM_016_BothFormsOfPrimaryAreHeldToOneChecksum(t *testing.T) {
	a, b, c := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 128)
	data := func(typ, sumType, sum string) string {
		return `<data type="` + typ + `"><checksum type="sha256">` + a + `</checksum><open-checksum type="` + sumType + `">` + sum +
			`</open-checksum><location href="repodata/` + typ + `"/></data>`
	}
	held := func(typ, sum string) repodata.Named { return repodata.Named{List: true, TextType: typ, Text: sum} }
	list, unstated := repodata.Named{List: true}, repodata.Named{List: true, Unstated: true}
	for label, tc := range map[string]struct {
		data string
		want map[string]repodata.Named
	}{
		"both forms, of one value": {
			data("primary", "sha256", a) + data("primary_zck", "sha256", a),
			map[string]repodata.Named{"primary": held("sha256", a), "primary_zck": held("sha256", a), "other": {}},
		},
		"the zchunk form first, of another value": {
			data("primary_zck", "sha256", b) + data("primary", "sha256", " "+strings.ToUpper(a)+"\n"),
			map[string]repodata.Named{"primary": held("sha256", a), "primary_zck": held("sha256", a)},
		},
		"the zchunk form of another type": {
			data("primary", "sha256", a) + data("primary_zck", "sha512", c),
			map[string]repodata.Named{"primary": held("sha256", a), "primary_zck": held("sha256", a)},
		},
		"none at primary": {
			data("primary", "", "") + data("primary_zck", "sha512", c),
			map[string]repodata.Named{"primary": held("sha512", c), "primary_zck": held("sha512", c)},
		},
		"a SHA-256 of another length at primary": {
			data("primary", "sha256", c) + data("primary_zck", "sha256", b),
			map[string]repodata.Named{"primary": held("sha256", b), "primary_zck": held("sha256", b)},
		},
		"none at either": {
			data("primary", "", "") + data("primary_zck", "", ""),
			map[string]repodata.Named{"primary": list, "primary_zck": unstated},
		},
		"MD5 at both": {
			data("primary", "md5", a[:32]) + data("primary_zck", "md5", a[:32]),
			map[string]repodata.Named{"primary": list, "primary_zck": unstated},
		},
		"primary alone":         {data("primary", "sha256", a), map[string]repodata.Named{"primary": list}},
		"the zchunk form alone": {data("primary_zck", "", ""), map[string]repodata.Named{"primary_zck": list}},
		"other files": {
			data("primary", "sha256", a) + data("filelists", "sha256", a) + data("filelists_zck", "sha256", b) +
				data("group", "sha256", a) + data("group_zck", "sha256", b),
			map[string]repodata.Named{"primary": list, "filelists": list, "filelists_zck": list, "group": {}, "group_zck": {}},
		},
	} {
		md, err := repodata.ReadRepoMD([]byte(`<repomd xmlns="http://linux.duke.edu/metadata/repo">`+tc.data+`</repomd>`), docLimits())
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		for typ, want := range tc.want {
			if got := md.Named("repodata/" + typ); got != want {
				t.Errorf("%s, %s: %+v; want %+v", label, typ, got, want)
			}
		}
	}
}

// createrepo_c's primary of the fixtures reads to the rows of R-RPM-016, each with its element's bytes as the file holds them.
func TestR_RPM_016_ReadPrimaryRows(t *testing.T) {
	golden := testdata(t, "createrepo", "primary.xml")
	rows, err := readRows(t, bytes.NewReader(golden), repodata.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	r := rows[0]
	if r.Name != "quader-hello" || r.Arch != "noarch" || r.EVR != (rpmver.EVR{Epoch: "2", Version: "1.0", Release: "1"}) || r.Size != 9425 ||
		r.ChecksumType != "sha256" || r.Checksum != "c508404cb5a536bf19161997f407a843623c193fa730cf5291d7e453761ae932" ||
		r.Location != "quader-hello-1.0-1.noarch.rpm" || rows[1].Arch != "src" {
		t.Errorf("rows: %+v", rows)
	}
	for _, row := range rows {
		if !bytes.HasPrefix(row.Raw, []byte(`<package type="rpm">`)) || !bytes.HasSuffix(row.Raw, []byte("</package>")) ||
			!bytes.Contains(golden, row.Raw) {
			t.Errorf("the raw element of %s is not the file's:\n%s", row.Arch, row.Raw)
		}
	}
	// The same through the zstd file a build writes and Decompress.
	var file bytes.Buffer
	w, _ := repodata.NewWriter(&file, repodata.Primary, 2)
	for _, f := range frames(t) {
		_ = w.Add(f.Primary)
	}
	d, _ := w.Close()
	dr, err := repodata.Decompress(t.Context(), &file, d.Location, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	again, err := readRows(t, dr, repodata.DefaultLimits())
	if err != nil || len(again) != 2 || again[0].Checksum != r.Checksum {
		t.Errorf("through zstd: %v, %+v", err, again)
	}
}

func primaryOf(pkgs ...string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<metadata xmlns="http://linux.duke.edu/metadata/common" xmlns:rpm="http://linux.duke.edu/metadata/rpm" packages="1">
` + strings.Join(pkgs, "\n") + "\n</metadata>"
}

func pkg(name, extra string) string {
	return `<package type="rpm"><name>` + name + `</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/>` +
		`<checksum type="sha256" pkgid="YES">` + strings.Repeat("a", 64) + `</checksum><size package="1" installed="1" archive="1"/>` +
		`<location href="a/` + name + `.rpm"/>` + extra + `</package>`
}

func TestR_RPM_016_ReadPrimaryBounds(t *testing.T) {
	lim := repodata.DefaultLimits()
	lim.Elements, lim.TokenBytes, lim.StringBytes, lim.ElementBytes, lim.Depth = 2, 4096, 64, 2048, 8
	long := strings.Repeat("x", 5000)
	for label, doc := range map[string]string{
		"three packages over a bound of two": primaryOf(pkg("a", ""), pkg("b", ""), pkg("c", "")),
		"a token past its bound":             primaryOf(pkg("a", "<format><rpm:license>"+long+"</rpm:license></format>")),
		"a comment past its bound":           primaryOf(pkg("a", "<!--"+long+"-->")),
		"a CDATA section with markup":        primaryOf(pkg("a", "<format><![CDATA["+strings.Repeat("<a>", 2000)+"]]></format>")),
		"a name past the string bound":       primaryOf(pkg(strings.Repeat("n", 65), "")),
		"an element past its bound":          primaryOf(pkg("a", "<format>"+strings.Repeat("<file>/x</file>", 200)+"</format>")),
		"nesting past the depth":             primaryOf(pkg("a", strings.Repeat("<f>", 9)+strings.Repeat("</f>", 9))),
		"an internal subset":                 `<!DOCTYPE metadata [<!ENTITY a "b">]>` + primaryOf(pkg("a", "")),
		"a location with a base":             strings.Replace(primaryOf(pkg("a", "")), `<location `, `<location xml:base="https://mirror.test/" `, 1),
		"another root":                       `<filelists xmlns="http://linux.duke.edu/metadata/filelists"/>`,
		"a location outside the root":        strings.Replace(primaryOf(pkg("a", "")), `href="a/a.rpm"`, `href="../a.rpm"`, 1),
		"an invalid name":                    primaryOf(pkg("-a", "")),
		"not well-formed":                    primaryOf(pkg("a", "<format>")),
	} {
		if _, err := readRows(t, strings.NewReader(doc), lim); !errors.Is(err, repodata.ErrInvalid) {
			t.Errorf("%s: err = %v", label, err)
		}
	}
	ok := `<!DOCTYPE metadata PUBLIC "x" "y.dtd"><!-- a comment -->` + primaryOf(pkg("a", "<!-- c --><format/>"), pkg("b", ""))
	if rows, err := readRows(t, strings.NewReader(ok), lim); err != nil || len(rows) != 2 {
		t.Errorf("a declaration without a subset and comments: %v, %d rows", err, len(rows))
	}
}

// FuzzR_RPM_016_ReadPrimary: whatever the bytes, the reader returns rows or an error, never panics, and every row it hands out has
// a valid name and a location inside the root, and an element that reads to the same row below the root of a merged file.
func FuzzR_RPM_016_ReadPrimary(f *testing.F) {
	const entry = "<format><rpm:provides><rpm:entry name=\"a\"/></rpm:provides></format>"
	f.Add(testdata(f, "createrepo", "primary.xml"))
	f.Add([]byte(primaryOf(pkg("a", entry))))
	f.Add([]byte(strings.ReplaceAll(primaryOf(pkg("a", entry), pkg("b", `<url xmlns="urn:x" xmlns:s="urn:x"><s:a/></url>`)), "rpm:", "r:")))
	f.Add([]byte(primaryOf(pkg("a", "<url>"+strings.Repeat("&amp;", 300)+"</url>"), pkg("b", ""))))
	f.Add([]byte(`<!DOCTYPE metadata [<!ENTITY a "b">]><metadata/>`))
	lim := repodata.DefaultLimits()
	lim.Bytes, lim.Elements, lim.ElementBytes, lim.TokenBytes = 1<<20, 100, 64<<10, 1<<10
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = repodata.ReadPrimary(bytes.NewReader(data), lim, func([]string, error) {}, func(p repodata.PackageRow) error {
			if !rpmver.ValidName(p.Name) || !repodata.RelativePath(p.Location) || len(p.Raw) == 0 {
				t.Fatalf("a row %+v", p)
			}
			merged, err := readRows(t, strings.NewReader(primaryOf(string(p.Raw))), lim)
			if err != nil || len(merged) != 1 || merged[0].Location != p.Location || merged[0].Checksum != p.Checksum || merged[0].EVR != p.EVR ||
				merged[0].LocationSpan != p.LocationSpan || !bytes.Equal(merged[0].Raw, p.Raw) {
				t.Fatalf("the element reads below a merged root to %+v, %v:\n%s", merged, err, p.Raw)
			}
			return nil
		})
	})
}
