package rpm

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
// it writes without passes both ways. A package is not examined. Milliseconds; the fixtures, 2 KB each.
func TestR_RPM_016_AMetadataFileThatSendsItsClientsElsewhereIsNotStored(t *testing.T) {
	const address = "https://packages.quader.invalid/el10/"
	h, _ := remoteWorld(tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")), nil)
	rc := formats.RemoteContext{Repo: h.Repo(), Data: twinOf(h)}
	ad := New().remote
	hook, ok := ad.(formats.FillInspector)
	if !ok {
		t.Fatal("the remote examines no file whose name carries its digest")
	}
	hashed := func(b []byte) formats.Path {
		sum := sha256.Sum256(b)
		return formats.Path{Path: remoteRoot + "/repodata/" + hex.EncodeToString(sum[:]) + "-primary.xml.gz"}
	}
	plain := formats.Path{Path: remoteRoot + "/repodata/primary.xml.gz"}
	fill := func(b []byte) (inspected, prepared error) {
		p := hashed(b)
		if s, streams := ad.(formats.FillStreamer); !hook.InspectsFill(p) || !streams || !s.StreamsFill(p) || hook.InspectsFill(plain) {
			t.Error("a file whose name carries its digest is examined while it streams, any other by PrepareFill")
		}
		_, inspected = hook.InspectFill(context.Background(), rc, p, formattest.Spool(b))
		_, prepared = ad.PrepareFill(context.Background(), rc, plain, "", bytes.NewReader(b), int64(len(b)))
		return inspected, prepared
	}
	inspected, prepared := fill(gzipped(t, createrepo(t, "primary-baseurl.xml")))
	refusedNaming(t, "its name carries its digest", inspected, address)
	refusedNaming(t, "its name does not", prepared, address)
	if inspected, prepared = fill(gzipped(t, createrepo(t, "primary.xml"))); inspected != nil || prepared != nil {
		t.Errorf("a primary without a base: %v, %v", inspected, prepared)
	}
	if hook.InspectsFill(formats.Path{Path: remoteRoot + "/Packages/a-1-1.noarch.rpm"}) {
		t.Error("a package is examined as metadata")
	}
}

// TestR_RPM_016_AnIndexInAnUnreadCompressionIsRefused: a file in a compression Quader does not read is refused where the root's snapshot
// names it as primary, filelists or other, whatever else it names it as, and passed on where it names it as anything else. Milliseconds,
// bytes.
func TestR_RPM_016_AnIndexInAnUnreadCompressionIsRefused(t *testing.T) {
	h, _ := remoteWorld(tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64")), nil)
	if r := serve(t, h, remoteRoot+"/repodata/"+RepoMD); r.Code != http.StatusOK {
		t.Fatalf("repomd.xml = %d %s", r.Code, r.Body.String())
	}
	tw := twinOf(h)
	snap, _, _ := tw.RemoteRoot(context.Background(), nil, h.Ref().ID, remoteRoot)
	hook := New().remote.(formats.FillInspector)
	for typ, refused := range map[string]bool{"primary": true, "filelists": true, "other": true, "productid": false} {
		sum := strings.Repeat("ab", 32)
		data := func(typ string) string {
			return `<data type="` + typ + `"><checksum type="sha256">` + sum + `</checksum><location href="repodata/` + sum + `-x.xml.lzma"/></data>`
		}
		snap.RepoMD = []byte(`<repomd xmlns="http://linux.duke.edu/metadata/repo">` + data("susedata") + data(typ) + `</repomd>`)
		tw.remote.roots[rootKey(h.Ref().ID, remoteRoot)] = snap
		_, err := hook.InspectFill(context.Background(), formats.RemoteContext{Repo: h.Repo(), Data: tw},
			formats.Path{Path: remoteRoot + "/repodata/" + sum + "-x.xml.lzma"}, formattest.Spool([]byte("]\x00\x00")))
		if refused {
			refusedNaming(t, typ, err, "a compression Quader does not read")
		} else if err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
}
