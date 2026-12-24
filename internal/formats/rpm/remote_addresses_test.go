package rpm

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// createrepo reads a fixture createrepo_c wrote (testdata/make-fixtures.sh).
func createrepo(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "createrepo", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func gzipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// refusedNaming checks the 502 of a file the remote does not pass on, and that its sentence names what refused it.
func refusedNaming(t *testing.T, label string, err error, names string) {
	t.Helper()
	if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !strings.Contains(e.Detail, names) {
		t.Errorf("%s: %v; want 502 upstream_error naming %s", label, err, names)
	}
}

// TestR_RPM_016_ARepoMDThatSendsItsClientsElsewhereIsNoSnapshot: a repomd.xml whose location has an xml:base, an absolute address or a
// path outside repodata/, where nothing examines the file, is refused with 502 and what it names; beside a stored snapshot that one stays
// served and the refusal is recorded. Milliseconds; a root of one package of a few hundred bytes.
func TestR_RPM_016_ARepoMDThatSendsItsClientsElsewhereIsNoSnapshot(t *testing.T) {
	const md = remoteRoot + "/repodata/" + RepoMD
	for label, c := range map[string]struct{ from, to, names string }{
		"an xml:base":                  {`<location href="`, `<location xml:base="https://packages.quader.invalid/" href="`, "https://packages.quader.invalid/"},
		"an absolute address":          {`<location href="`, `<location href="https://packages.quader.invalid/`, "https://packages.quader.invalid/"},
		"a file outside repodata/":     {`<location href="repodata/`, `<location href="other/`, "other/"},
		"a file Quader does not check": {`<location href="repodata/`, `<location href="repodata/repomd.xml.key" x="`, "repomd.xml.key"},
	} {
		files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
		good := files[md]
		bad := bytes.Replace(good, []byte(c.from), []byte(c.to), 1)
		if bytes.Equal(good, bad) {
			t.Fatalf("%s: the fixture's repomd.xml has no %s", label, c.from)
		}
		h, rm := remoteWorld(files, nil)
		if r := serve(t, h, md); r.Code != http.StatusOK {
			t.Fatalf("repomd.xml = %d %s", r.Code, r.Body.String())
		}
		rm.Docs[md] = bad
		if r := serve(t, h, md); r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), good) {
			t.Errorf("%s beside a stored snapshot = %d; want the stored one", label, r.Code)
		}
		if snap, _, _ := twinOf(h).RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot); !strings.Contains(snap.Refusal, c.names) {
			t.Errorf("%s: the refusal recorded %q; want it to name %s", label, snap.Refusal, c.names)
		}
		files[md] = bad
		h, _ = remoteWorld(files, nil)
		if r := serve(t, h, md); r.Code != http.StatusBadGateway || !strings.HasPrefix(r.Body.String(), errs.CodeUpstreamError+": ") ||
			!strings.Contains(r.Body.String(), c.names) {
			t.Errorf("%s, none stored = %d %q; want 502 naming %s", label, r.Code, r.Body.String(), c.names)
		}
	}
}

// TestR_RPM_016_AMetadataFileThatSendsItsClientsElsewhereIsNotStored: the primary createrepo_c writes with --baseurl is refused at its
// fill with 502 and the address, under a name that carries its digest, which streams to its client, and under one that does not; the one
// it writes without passes both ways; the same of the zchunk form. A package is not examined. Milliseconds; the fixtures, 1 to 2 KB each.
func TestR_RPM_016_AMetadataFileThatSendsItsClientsElsewhereIsNotStored(t *testing.T) {
	const address = "https://packages.quader.invalid/el10/"
	h, _ := remoteWorld(tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")), nil)
	rc := formats.RemoteContext{Repo: h.Repo(), Data: twinOf(h)}
	ad := New().remote
	hook, ok := ad.(formats.FillInspector)
	if !ok {
		t.Fatal("the remote examines no file whose name carries its digest")
	}
	fill := func(b []byte, name string) (inspected, prepared error) {
		sum := sha256.Sum256(b)
		p := formats.Path{Path: remoteRoot + "/repodata/" + hex.EncodeToString(sum[:]) + "-" + name}
		plain := formats.Path{Path: remoteRoot + "/repodata/" + name}
		if s, streams := ad.(formats.FillStreamer); !hook.InspectsFill(p) || !streams || !s.StreamsFill(p) || hook.InspectsFill(plain) {
			t.Error("a file whose name carries its digest is examined while it streams, any other by PrepareFill")
		}
		_, inspected = hook.InspectFill(context.Background(), rc, p, formattest.Spool(b))
		_, prepared = ad.PrepareFill(context.Background(), rc, plain, "", bytes.NewReader(b), int64(len(b)))
		return inspected, prepared
	}
	const gz, zck = "primary.xml.gz", "primary.xml.zck"
	for name, body := range map[string][]byte{gz: gzipped(t, createrepo(t, "primary-baseurl.xml")), zck: createrepo(t, "primary-baseurl.xml.zck")} {
		inspected, prepared := fill(body, name)
		refusedNaming(t, name+", its name carries its digest", inspected, address)
		refusedNaming(t, name+", its name does not", prepared, address)
	}
	for name, body := range map[string][]byte{gz: gzipped(t, createrepo(t, "primary.xml")), zck: createrepo(t, "primary.xml.zck")} {
		if inspected, prepared := fill(body, name); inspected != nil || prepared != nil {
			t.Errorf("%s without a base: %v, %v", name, inspected, prepared)
		}
	}
	if hook.InspectsFill(formats.Path{Path: remoteRoot + "/Packages/a-1-1.noarch.rpm"}) {
		t.Error("a package is examined as metadata")
	}
}

// TestR_RPM_016_AListThatIsNoXMLIsRefused: a file that is no XML is refused where the root's snapshot names it as primary, filelists or
// other or as the zchunk form of one, whatever its name says and whatever else it is named as, and passed on where it names it as anything
// else. Milliseconds, bytes.
func TestR_RPM_016_AListThatIsNoXMLIsRefused(t *testing.T) {
	h, _ := remoteWorld(tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")), nil)
	if r := serve(t, h, remoteRoot+"/repodata/"+RepoMD); r.Code != http.StatusOK {
		t.Fatalf("repomd.xml = %d %s", r.Code, r.Body.String())
	}
	tw := twinOf(h)
	snap, _, _ := tw.RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot)
	hook := New().remote.(formats.FillInspector)
	for typ, refused := range map[string]bool{
		"primary": true, "filelists": true, "other": true, "primary_zck": true, "filelists_zck": true, "other_zck": true,
		"primary_db": false, "updateinfo_zck": false, "productid": false,
	} {
		sum := strings.Repeat("ab", 32)
		data := func(typ string) string {
			return `<data type="` + typ + `"><checksum type="sha256">` + sum + `</checksum><location href="repodata/` + sum + `-x.xml"/></data>`
		}
		snap.RepoMD = []byte(`<repomd xmlns="http://linux.duke.edu/metadata/repo">` + data("susedata") + data(typ) + `</repomd>`)
		tw.remote.roots[rootKey(h.Ref().ID, remoteRoot)] = snap
		_, err := hook.InspectFill(context.Background(), formats.RemoteContext{Repo: h.Repo(), Data: tw},
			formats.Path{Path: remoteRoot + "/repodata/" + sum + "-x.xml"}, formattest.Spool([]byte("name: a")))
		if refused {
			refusedNaming(t, typ, err, "its content is no XML")
		} else if err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
}

// TestR_RPM_016_TheTwoFormsOfPrimaryAreOneText: where a root names primary and primary_zck, each is held at its fill to the one checksum
// repomd.xml states for the list's text; the form that is another text is refused with 502 and the reason, the other form and repomd.xml
// are served. Without a usable checksum the zchunk form alone is refused; a root of one form states nothing Quader holds it to. Each under
// a name with its digest, which streams, and without. Milliseconds; the fixtures, 1 to 2 KB each.
func TestR_RPM_016_TheTwoFormsOfPrimaryAreOneText(t *testing.T) {
	const (
		md       = remoteRoot + "/repodata/" + RepoMD
		pass     = ""
		another  = "its text is not the list its repomd.xml names"
		unstated = "no open-checksum"
	)
	list := createrepo(t, "primary.xml")
	other := bytes.ReplaceAll(list, []byte("quader-hello"), []byte("quader-other"))
	if bytes.Equal(list, other) {
		t.Fatal("the fixture has no package quader-hello")
	}
	open256 := func(b []byte) string {
		return fmt.Sprintf(`<open-checksum type="sha256">%x</open-checksum>`, sha256.Sum256(b))
	}
	open512 := func(b []byte) string {
		return fmt.Sprintf(`<open-checksum type="sha512">%x</open-checksum>`, sha512.Sum512(b))
	}
	const md5 = `<open-checksum type="md5">d41d8cd98f00b204e9800998ecf8427e</open-checksum>`
	type form struct {
		typ, name string
		body      []byte
		open      string // its open-checksum element
		want      string // what its refusal names
	}
	plain := func(text []byte, open, want string) form {
		return form{typ: "primary", name: "primary.xml.gz", body: gzipped(t, text), open: open, want: want}
	}
	zck := func(open, want string) form {
		return form{typ: "primary_zck", name: "primary.xml.zck", body: createrepo(t, "primary.xml.zck"), open: open, want: want}
	}
	ad := New().remote
	for label, forms := range map[string][]form{
		"one text":                                 {plain(list, open256(list), pass), zck(open256(list), pass)},
		"two texts, each stated":                   {plain(other, open256(other), pass), zck(open256(list), another)},
		"two texts, the plain one stated twice":    {plain(other, open256(other), pass), zck(open256(other), another)},
		"two texts, the zchunk one stated twice":   {plain(other, open256(list), another), zck(open256(list), pass)},
		"one text, stated by two types":            {plain(list, open256(list), pass), zck(open512(list), pass)},
		"one text, stated by SHA-512 and SHA-256":  {plain(list, open512(list), pass), zck(open256(list), pass)},
		"one text, not stated for the zchunk form": {plain(list, open256(list), pass), zck("", pass)},
		"one text, misstated for the zchunk form":  {plain(list, open256(list), pass), zck(open256(other), pass)},
		"one text, stated for the zchunk form":     {plain(list, "", pass), zck(open256(list), pass)},
		"two texts, stated for the zchunk form":    {plain(other, md5, another), zck(open256(list), pass)},
		"stated for neither":                       {plain(list, "", pass), zck("", unstated)},
		"stated by MD5 alone":                      {plain(list, md5, pass), zck(md5, unstated)},
		"the plain form alone, misstated":          {plain(list, open256(other), pass)},
		"the zchunk form alone, misstated":         {zck(open256(other), pass)},
	} {
		for _, hashed := range []bool{true, false} {
			doc := `<repomd xmlns="http://linux.duke.edu/metadata/repo">`
			paths := make([]string, len(forms))
			for i, f := range forms {
				sum := fmt.Sprintf("%x", sha256.Sum256(f.body))
				paths[i] = "repodata/" + f.name
				if hashed {
					paths[i] = "repodata/" + sum + "-" + f.name
				}
				doc += `<data type="` + f.typ + `"><checksum type="sha256">` + sum + `</checksum>` + f.open + `<location href="` + paths[i] + `"/></data>`
			}
			h, _ := remoteWorld(map[string][]byte{md: []byte(doc + `</repomd>`)}, nil)
			if r := serve(t, h, md); r.Code != http.StatusOK {
				t.Errorf("%s: repomd.xml = %d %s", label, r.Code, r.Body.String())
				continue
			}
			rc := formats.RemoteContext{Repo: h.Repo(), Data: twinOf(h)}
			for i, f := range forms {
				p := formats.Path{Path: remoteRoot + "/" + paths[i]}
				var err error
				if hashed {
					_, err = ad.(formats.FillInspector).InspectFill(context.Background(), rc, p, formattest.Spool(f.body))
				} else {
					_, err = ad.PrepareFill(context.Background(), rc, p, "", bytes.NewReader(f.body), int64(len(f.body)))
				}
				if at := fmt.Sprintf("%s, %s, its name with its digest %t", label, f.typ, hashed); f.want != pass {
					refusedNaming(t, at, err, f.want)
				} else if err != nil {
					t.Errorf("%s: %v", at, err)
				}
			}
		}
	}
}
