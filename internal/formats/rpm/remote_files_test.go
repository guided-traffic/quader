package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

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
// and nothing of it is stored. Unit, milliseconds, bytes; one body of 256 KiB and a byte.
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
	// An attached document keeps its own rule: it is no other file.
	if err := treeFile(remoteRoot+"/comps.xml", large, int64(len(large))); err != nil {
		t.Errorf("comps.xml of 256 KiB and a byte: %v; want it served", err)
	}
}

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

// TestR_RPM_015_TheTypeOfATreesFileIsQuaders: a key file and .treeinfo carry the media type of what Quader read them as, not the
// upstream's, on the remote and through a virtual repository. Unit, milliseconds, bytes.
func TestR_RPM_015_TheTypeOfATreesFileIsQuaders(t *testing.T) {
	key := []byte(upstreamKey().public)
	info := remoteRoot + "/.treeinfo"
	files := map[string][]byte{"RPM-GPG-KEY-Rocky-10": key, info: []byte("[general]\n")}
	ro := hostOptions()
	ro.Class, ro.RemoteURL, ro.Remote = formats.Remote, remoteUpstream, htmlRemote{&formattest.MemRemote{Docs: files}}
	h := formattest.NewHost(New(), ro)
	for p, want := range map[string]string{"RPM-GPG-KEY-Rocky-10": KeyContentType, info: "text/plain; charset=utf-8"} {
		o := hostOptions()
		o.Class, o.RepoKey, o.Resolver = formats.Virtual, "all", fileResolver{body: files[p]}
		for what, host := range map[string]*formattest.Host{"remote": h, "virtual": formattest.NewHost(New(), o)} {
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
