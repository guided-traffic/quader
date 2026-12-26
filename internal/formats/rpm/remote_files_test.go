package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// unread is a body whose every read fails the test.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the body of an answer above the bound was read")
	return 0, io.EOF
}
func (unread) Close() error { return nil }

// treeFile sends the upstream's answer for a file through the adapter's two hooks, as the engine does before it stores anything.
func treeFile(p string, body []byte, announced int64) error {
	ad := New().remote.(remoteAdapter)
	resp := &http.Response{StatusCode: http.StatusOK, ContentLength: announced, Body: io.NopCloser(bytes.NewReader(body))}
	if err := ad.AcceptResponse(formats.Path{Path: p}, resp); err != nil {
		return err
	}
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	_, err = ad.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: p}, "", bytes.NewReader(got), int64(len(got)))
	return err
}

// TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles: of the files that are neither a package nor metadata a remote passes
// a public key block, whatever its name, and the texts .treeinfo and .discinfo; every other is the 404 that names the generic remote,
// and nothing of it is stored. repodata/repomd.xml.key is a key file by the same rule, four published ones among the cases. Unit,
// milliseconds, bytes; bodies of 256 KiB and a byte.
func TestR_RPM_015_ARemoteServesOfOtherFilesOnlyKeysAndTheTwoTextFiles(t *testing.T) {
	key := []byte(upstreamKey().public)
	secret, err := upstreamKey().key.SecretArmored()
	if err != nil {
		t.Fatal(err)
	}
	ini := []byte("[general]\nfamily = Rocky Linux\nversion = 10.0\n")
	listing := []byte("pub   4096R/FD431D51 2009-10-22\nuid                  Vendor (release key 2) <security@example.com>\n\n")
	script := []byte("#!/bin/sh\necho hello\n")
	large := bytes.Repeat([]byte("a"), maxTreeFileBytes+1)
	const beside = remoteRoot + "/repodata/" + RepoMDKey
	for _, c := range []struct {
		path   string
		body   []byte
		length int64 // 0 is the body's, -1 an answer that announces none
		served bool
	}{
		{path: "RPM-GPG-KEY-Rocky-10", body: key, served: true},
		{path: "linux/centos/gpg", body: key, served: true},
		{path: "keys/vendor.key", body: append(append([]byte{}, key...), key...), served: true},
		{path: remoteRoot + "/.treeinfo", body: ini, served: true},
		{path: remoteRoot + "/.discinfo", body: []byte("1795029236.592805\nRocky Linux 10.0\nx86_64\nALL\n"), length: -1, served: true},
		{path: ".vendor-key", body: key, served: true},
		{path: "RPM-GPG-KEY-vendor-release", body: append(append([]byte{}, listing...), key...), served: true},
		{path: "RPM-GPG-KEY-w", body: append(append([]byte{}, listing...), secret...)},
		{path: "RPM-GPG-KEY-v", body: append([]byte("-----BEGIN RSA PRIVATE KEY-----\n"), key...)},
		{path: "RPM-GPG-KEY-u", body: listing},
		{path: remoteRoot + "/images/boot.iso", body: []byte("\x00\x00CD001\x01\x00")},
		{path: "tools/run.sh", body: script},
		{path: "RPM-GPG-KEY-x", body: script},
		{path: "RPM-GPG-KEY-y", body: append(append([]byte{}, script...), key...)},
		{path: "RPM-GPG-KEY-z", body: secret},
		{path: remoteRoot + "/.treeinfo", body: []byte("\x7fELF\x02\x01\x01\x00")},
		{path: remoteRoot + "/.treeinfo", body: []byte("[general]\xff\xfe")},
		{path: ".composeinfo", body: ini},
		{path: "media.1/media", body: []byte("SUSE - openSUSE\n")},
		{path: "empty", body: nil},
		{path: remoteRoot + "/.treeinfo", body: large, length: -1},
		{path: beside, body: publishedKey(t, "opensuse.asc"), served: true},
		{path: beside, body: publishedKey(t, "suse-sle15.asc"), served: true},
		{path: beside, body: publishedKey(t, "suse-sle16.asc"), length: -1, served: true},
		{path: beside, body: publishedKey(t, "testdata/leap-15.6-repomd.xml.key"), served: true},
		{path: beside, body: []byte("<!DOCTYPE html><html><body>Not found</body></html>\n")},
		{path: beside, body: secret},
		{path: beside, body: append(append([]byte{}, key...), large...)},
		{path: beside, body: append(append([]byte{}, key...), large...), length: -1},
	} {
		if c.length == 0 {
			c.length = int64(len(c.body))
		}
		err := treeFile(c.path, c.body, c.length)
		if c.served {
			if err != nil {
				t.Errorf("%s (%d bytes): %v; want it served", c.path, len(c.body), err)
			}
			continue
		}
		wantNoTreeFile(t, c.path, err)
	}
	ad := New().remote.(remoteAdapter)
	wantNoTreeFile(t, "an announced length above the bound", ad.AcceptResponse(formats.Path{Path: "images/install.img"},
		&http.Response{StatusCode: http.StatusOK, ContentLength: maxTreeFileBytes + 1, Body: unread{t}}))
}

// publishedKey is a key file as a distribution publishes it (package keys).
func publishedKey(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile("keys/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_RPM_016_OfRepodataARemoteAsksOnlyForWhatRepoMDNames: a file of repodata/ whose name carries no digest is asked for and stored
// where the folder's stored repomd.xml names it, held to its checksum; one it does not name is 404 before a request is built, and at the
// store too, as is every such file of a folder without a stored repomd.xml. repomd.xml, its signature, its key and a file whose name
// carries its digest are asked for as they are. Unit, milliseconds, bytes.
func TestR_RPM_016_OfRepodataARemoteAsksOnlyForWhatRepoMDNames(t *testing.T) {
	const dir = remoteRoot + "/repodata/"
	group := []byte("<comps/>")
	sum := sha256.Sum256(group)
	h, _ := remoteWorld(map[string][]byte{dir + RepoMD: []byte(`<repomd xmlns="http://linux.duke.edu/metadata/repo"><data type="group">` +
		`<checksum type="sha256">` + hex.EncodeToString(sum[:]) + `</checksum><location href="repodata/comps.xml"/></data></repomd>`)}, nil)
	if r := serve(t, h, dir+RepoMD); r.Code != http.StatusOK {
		t.Fatalf("repomd.xml = %d %s", r.Code, r.Body.String())
	}
	up, err := url.Parse(remoteUpstream)
	if err != nil {
		t.Fatal(err)
	}
	ad := New().remote
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: up, Data: twinOf(h)}
	hashed := dir + hex.EncodeToString(sum[:]) + "-comps.xml"
	for p, asked := range map[string]bool{
		dir + "comps.xml": true, dir + RepoMD: true, dir + RepoMDSig: true, dir + RepoMDKey: true, hashed: true,
		dir + "primary.xml.gz": false, dir + "notes.txt": false, dir + "comps.xml.gz": false,
		"other/repodata/comps.xml": false, "repodata/comps.xml": false,
	} {
		req, err := ad.UpstreamRequest(context.Background(), rc, formats.Path{Path: p}, "")
		if asked {
			if err != nil || req == nil || req.URL.String() != remoteUpstream+"/"+p {
				t.Errorf("%s: %v, %v; want a request", p, req, err)
			}
			continue
		}
		wantUnlisted(t, p+", asked for", err)
		if req != nil {
			t.Errorf("%s: a request was built", p)
		}
		_, err = ad.PrepareFill(context.Background(), rc, formats.Path{Path: p}, "", bytes.NewReader(group), int64(len(group)))
		wantUnlisted(t, p+", stored", err)
	}
	at := formats.Path{Path: dir + "comps.xml"}
	if _, err := ad.PrepareFill(context.Background(), rc, at, "", bytes.NewReader(group), int64(len(group))); err != nil {
		t.Errorf("a file repomd.xml names: %v", err)
	}
	_, err = ad.PrepareFill(context.Background(), rc, at, "", strings.NewReader("<Comps/>"), int64(len(group)))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamIntegrityMismatch {
		t.Errorf("a named file with other bytes: %v; want upstream_integrity_mismatch", err)
	}
}

func wantUnlisted(t *testing.T, what string, err error) {
	t.Helper()
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || e.Code != errs.CodeRPMNotFound || !strings.Contains(e.Detail, "repomd.xml") {
		t.Errorf("%s: %v; want 404 rpm_not_found naming repomd.xml", what, err)
	}
}

// TestR_RPM_015_AnAttachedDocumentOfAnUpstreamIsHeldToItsKind: a comps.xml, updateinfo.xml or modules.yaml beside an upstream's packages
// is stored when it is of the kind its name says, larger than a key file too; anything else is 502 with the rule it breaks, and one past
// a bound of Quader's names Quader. A read that fails is neither. Unit, milliseconds, bytes; one document of 256 KiB.
func TestR_RPM_015_AnAttachedDocumentOfAnUpstreamIsHeldToItsKind(t *testing.T) {
	half := strings.Repeat("a", maxTreeFileBytes/2)
	for _, c := range []struct{ file, body, broken string }{
		{file: "comps.xml", body: `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<!DOCTYPE comps PUBLIC "-//Red Hat, Inc.//DTD Comps info//EN" "comps.dtd">` + "\n<comps><group><id>core</id></group></comps>\n"},
		{file: "comps.xml", body: "<comps><!--" + half + "--><!--" + half + "--></comps>"},
		{file: "updateinfo.xml", body: "<updates><update><id>A-1</id></update></updates>"},
		{file: "modules.yaml", body: "---\ndocument: modulemd\nversion: 2\ndata: {name: a, stream: b}\n...\n"},
		{file: "comps.xml", body: "<updates/>", broken: "the root element is not comps"},
		{file: "comps.xml", body: "a text of no element\n", broken: "text outside the root element"},
		{file: "comps.xml", body: "", broken: "no root element"},
		{file: "updateinfo.xml", body: "<html/>", broken: "the root element is not updates"},
		{file: "updateinfo.xml", body: "\x00\x01", broken: "not well-formed XML"},
		{file: "modules.yaml", body: "---\ndocument: other\n", broken: "a document of the kind"},
		{file: "modules.yaml", body: "# a comment\n", broken: "no YAML document"},
	} {
		err := treeFile(remoteRoot+"/"+c.file, []byte(c.body), int64(len(c.body)))
		if c.broken != "" {
			refusedNaming(t, c.file+" "+strconv.Quote(c.body), err, c.broken)
		} else if err != nil {
			t.Errorf("%s of %d bytes: %v; want it stored", c.file, len(c.body), err)
		}
	}
	ad := New().remote
	broken := iotest.ErrReader(errors.New("the disk"))
	for _, file := range []string{"comps.xml", "modules.yaml"} {
		_, err := ad.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: file}, "", readerAt{broken}, 8)
		if errs.KindOf(err) != errs.Internal {
			t.Errorf("a spool that does not read, %s: %v; want no word about the upstream", file, err)
		}
	}
}

// readerAt reads through a reader whatever the offset.
type readerAt struct{ io.Reader }

func (r readerAt) ReadAt(p []byte, _ int64) (int, error) { return r.Read(p) }

func wantNoTreeFile(t *testing.T, what string, err error) {
	t.Helper()
	if e, ok := errs.As(err); !ok || e.Kind != errs.NotFound || e.Code != errs.CodeRPMNotFound || !strings.Contains(e.Detail, "generic remote") {
		t.Errorf("%s: %v; want 404 rpm_not_found naming the generic remote", what, err)
	}
}

// fileResolver answers a virtual repository's document with bytes.
type fileResolver struct {
	formattest.Resolver
	body []byte
}

func (r fileResolver) Metadata(context.Context, *formats.Request, formats.Path, formats.PathInfo, string) (*formats.Merged, error) {
	return &formats.Merged{Bytes: r.body}, nil
}

// htmlRemote is an upstream that calls every document a web page.
type htmlRemote struct{ *formattest.MemRemote }

func (r htmlRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	d, err := r.MemRemote.Metadata(ctx, rq, p, variant)
	if err == nil {
		d.MediaType = "text/html"
	}
	return d, err
}

// TestR_RPM_015_TheTypeOfATreesFileIsQuaders: a key file, .treeinfo and an attached document carry the media type of what Quader read
// them as, not the upstream's, on the remote and through a virtual repository, whose repomd.xml.key is its own; a metadata file is bytes.
// Unit, milliseconds, bytes.
func TestR_RPM_015_TheTypeOfATreesFileIsQuaders(t *testing.T) {
	key := []byte(upstreamKey().public)
	info := remoteRoot + "/.treeinfo"
	const dir = remoteRoot + "/repodata/"
	files := map[string][]byte{
		"RPM-GPG-KEY-Rocky-10": key, info: []byte("[general]\n"), dir + RepoMDKey: key, dir + "comps.xml.gz": []byte("bytes"),
		remoteRoot + "/comps.xml": []byte("<comps/>"), remoteRoot + "/updateinfo.xml": []byte("<updates/>"),
		remoteRoot + "/modules.yaml": []byte("document: modulemd\n"),
	}
	ro := hostOptions()
	ro.Class, ro.RemoteURL, ro.Remote = formats.Remote, remoteUpstream, htmlRemote{&formattest.MemRemote{Docs: files}}
	h := formattest.NewHost(New(), ro)
	for p, want := range map[string]string{
		"RPM-GPG-KEY-Rocky-10": KeyContentType, info: "text/plain; charset=utf-8", dir + RepoMDKey: KeyContentType,
		dir + "comps.xml.gz": "application/octet-stream", remoteRoot + "/comps.xml": "text/xml; charset=utf-8",
		remoteRoot + "/updateinfo.xml": "text/xml; charset=utf-8", remoteRoot + "/modules.yaml": "application/yaml",
	} {
		hosts := map[string]*formattest.Host{"remote": h}
		if !strings.HasPrefix(p, dir) {
			o := hostOptions()
			o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", fileResolver{body: files[p]}
			hosts["virtual"] = formattest.NewHost(New(), o)
		}
		for what, host := range hosts {
			r := serve(t, host, p)
			if got := r.Header().Get("Content-Type"); r.Code != http.StatusOK || got != want {
				t.Errorf("GET %s on a %s: %d %q; want 200 %q", p, what, r.Code, got, want)
			}
		}
	}
}

// TestR_RPM_015_APublishedKeyFileReachesTheClientWithoutTheTextAroundIt: a key file with a listing before, between or after its armored
// blocks is served on the remote and through a virtual repository as those blocks, each byte for byte as the upstream wrote it, under
// the ETag of what is served; one without such text is the upstream's bytes (Q-RPM-680). Unit, milliseconds, a kilobyte.
func TestR_RPM_015_APublishedKeyFileReachesTheClientWithoutTheTextAroundIt(t *testing.T) {
	a := strings.Replace(strings.TrimSpace(upstreamKey().public), "BLOCK-----\n", "BLOCK-----\nVersion: Vendor 1.0\n", 1) + "\n"
	b := strings.TrimSpace(otherKey().public) + "\n"
	const listing = "pub   4096R/FD431D51 2009-10-22\nuid                  Vendor <security@example.com>\n\n"
	for name, c := range map[string]struct{ file, want string }{
		"text before the block": {listing + a, a},
		"text around two":       {listing + a + "\n" + listing + b + "Compare the fingerprint.\n", a + b},
		"no text":               {a + "\n\n" + b + "\n", a + "\n\n" + b + "\n"},
	} {
		files := map[string][]byte{"RPM-GPG-KEY-vendor": []byte(c.file)}
		ro := hostOptions()
		ro.Class, ro.RemoteURL, ro.Remote = formats.Remote, remoteUpstream, &formattest.MemRemote{Docs: files}
		vo := hostOptions()
		vo.Class, vo.RepoKey, vo.Resolver = formats.Virtual, "all", fileResolver{body: files["RPM-GPG-KEY-vendor"]}
		remote := serve(t, formattest.NewHost(New(), ro), "RPM-GPG-KEY-vendor")
		for what, r := range map[string]*formattest.Response{"remote": remote, "virtual": serve(t, formattest.NewHost(New(), vo), "RPM-GPG-KEY-vendor")} {
			if got := r.Body.String(); r.Code != http.StatusOK || got != c.want || r.Header().Get("Content-Length") != strconv.Itoa(len(c.want)) {
				t.Errorf("%s on a %s: %d\n%s\nwant\n%s", name, what, r.Code, got, c.want)
			}
		}
		if sum := sha256.Sum256([]byte(c.want)); remote.Header().Get("ETag") != `"`+hex.EncodeToString(sum[:])+`"` {
			t.Errorf("%s: the ETag %s is not of the served bytes", name, remote.Header().Get("ETag"))
		}
	}
}
