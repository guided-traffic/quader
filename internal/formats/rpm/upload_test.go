package rpm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

// newHost is a local repository over the twin; depth is its rpm.depth.
func newHost(t *testing.T, depth int) *formattest.Host {
	t.Helper()
	h := formattest.NewHost(New(), hostOptions())
	if depth > 0 {
		h.Repo().Config = []byte(`{"rpm":{"depth":` + string(rune('0'+depth)) + `}}`)
		twinOf(h).depth = depth
	}
	return h
}

// mustServe sends a request and holds its status and, for a refusal, the code its one line starts with.
func mustServe(t *testing.T, h *formattest.Host, method, p string, body []byte, status int, code string) *formattest.Response {
	t.Helper()
	var r *formattest.Response
	var err error
	if method == http.MethodPut {
		r, err = put(h, p, body)
	} else {
		r, err = h.Serve(context.Background(), method, p, nil, false)
	}
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != status {
		t.Fatalf("%s %s = %d %s; want %d", method, p, r.Code, r.Body.String(), status)
	}
	if code != "" && !strings.HasPrefix(r.Body.String(), code+": ") {
		t.Fatalf("%s %s answers %q; want the code %s", method, p, r.Body.String(), code)
	}
	return r
}

func onlyRow(t *testing.T, tw *twin) rows.Package {
	t.Helper()
	if len(tw.rows) != 1 {
		t.Fatalf("the twin holds %d rows; want 1", len(tw.rows))
	}
	for _, r := range tw.rows {
		return r
	}
	return rows.Package{}
}

// TestR_ARCH_028_TheSourcePackageOfAnRPMIsStorable: a SOURCERPM that is no UTF-8 is stored with U+FFFD in place of what the database
// refuses. Unit, a package of a few hundred bytes, microseconds.
func TestR_ARCH_028_TheSourcePackageOfAnRPMIsStorable(t *testing.T) {
	h := newHost(t, 2)
	body := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1", Arch: "x86_64", SourceRPM: "h\xe9llo-1.0-1.src.rpm"})
	mustServe(t, h, http.MethodPut, "el10/x86_64/hello-1.0-1.x86_64.rpm", body, http.StatusCreated, "")
	if row := onlyRow(t, twinOf(h)); row.SourceRPM != "h\uFFFDllo-1.0-1.src.rpm" {
		t.Errorf("the row's source package is %q", row.SourceRPM)
	}
}

// TestR_RPM_009_AnUploadStoresThePackageWithItsRowAndFrames holds the publish of R-RPM-009 to its answer, its row with the three
// frames, its properties and the root's change mark, and serves the file back with its media type. Milliseconds; packages of a few
// hundred bytes.
func TestR_RPM_009_AnUploadStoresThePackageWithItsRowAndFrames(t *testing.T) {
	h := newHost(t, 2)
	body := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Arch: "x86_64", Epoch: 2, HasEpoch: true, SourceRPM: "hello-1.0-1.el10.src.rpm"})
	p := "el10/x86_64/sub/dir/hello-1.0-1.el10.x86_64.rpm"
	r := mustServe(t, h, http.MethodPut, p, body, http.StatusCreated, "")
	var a Answer
	if err := json.Unmarshal(r.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if a.Path != p || a.Root != "el10/x86_64" || a.NEVRA != "hello-2:1.0-1.el10.x86_64" || a.Name != "hello" || a.EVR != "2:1.0-1.el10" ||
		a.Arch != "x86_64" || len(a.SHA256) != 64 || a.Size != int64(len(body)) {
		t.Errorf("the answer is %+v", a)
	}
	tw := twinOf(h)
	row := onlyRow(t, tw)
	if row.Root != "el10/x86_64" || row.State != rows.StateLive || row.SourceRPM != "hello-1.0-1.el10.src.rpm" || row.Source ||
		len(row.Primary) == 0 || len(row.Filelists) == 0 || len(row.Other) == 0 {
		t.Errorf("the row is %+v", row)
	}
	if tw.changes[rootKey(1, "el10/x86_64")] != 1 || len(tw.published) != 1 {
		t.Errorf("changes %v, %d events", tw.changes, len(tw.published))
	}
	want := map[string]string{"rpm.name": "hello", "rpm.evr": "2:1.0-1.el10", "rpm.arch": "x86_64", "rpm.sourceRpm": "hello-1.0-1.el10.src.rpm"}
	if got := h.ItemProperties(row.ItemID); !maps.Equal(got, want) {
		t.Errorf("the properties are %v; want %v", got, want)
	}
	g := mustServe(t, h, http.MethodGet, p, nil, http.StatusOK, "")
	if !bytes.Equal(g.Body.Bytes(), body) || g.Header().Get("Content-Type") != MediaType || !strings.Contains(g.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("GET %s: %q %q", p, g.Header().Get("Content-Type"), g.Header().Get("Cache-Control"))
	}
	// A source package of the same <EVR> is another <NEVRA> and joins the version.
	src := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1.el10", Epoch: 2, HasEpoch: true, Source: true})
	mustServe(t, h, http.MethodPut, "el10/src/hello-1.0-1.el10.src.rpm", src, http.StatusCreated, "")
	if len(tw.rows) != 2 || len(tw.published) != 2 {
		t.Errorf("after the source package: %d rows, %d events", len(tw.rows), len(tw.published))
	}
}

// TestR_RPM_009_WhatAnUploadRefuses: a file that is no RPM, a name rpm refuses, a file name that is not the package's, a package above
// the folder depth, a write below repodata/, and an architecture and a version longer than the reader of the root's metadata takes
// (Q-RPM-209), and a description whose escaped form is longer than those readers take (Q-RPM-2900), named by the answer; nothing is
// stored. 53 KB at most, milliseconds.
func TestR_RPM_009_WhatAnUploadRefuses(t *testing.T) {
	h := newHost(t, 2)
	good := pkg("hello", "1.0", "1", "noarch")
	cases := []struct {
		name, path string
		body       []byte
		status     int
		code       string
	}{
		{"a text file", "el10/x86_64/x-1-1.noarch.rpm", []byte("this is not an RPM package"), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"a name rpm refuses", "el10/x86_64/x-1-1.noarch.rpm", rpmtest.Build(rpmtest.Spec{Name: "-x"}), http.StatusUnprocessableEntity, "rpm_name_invalid"},
		{"a version with a hyphen", "el10/x86_64/a-1-2-1.noarch.rpm", rpmtest.Build(rpmtest.Spec{Name: "a", Version: "1-2"}), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"an architecture that ends in a dot", "el10/x86_64/hello-1.0-1.noarch..rpm", pkg("hello", "1.0", "1", "noarch."), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"an architecture with a dot inside", "el10/x86_64/hello-1.0-1.no.arch.rpm", pkg("hello", "1.0", "1", "no.arch"), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"an architecture with a character no path takes", "el10/x86_64/hello-1.0-1.noarch.rpm", pkg("hello", "1.0", "1", "no arch"), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"an architecture of 65 bytes", "el10/x86_64/a-1-1." + strings.Repeat("a", 65) + ".rpm", pkg("a", "1", "1", strings.Repeat("a", 65)), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"a version of 257 bytes", "el10/x86_64/a-1-1.noarch.rpm", pkg("a", strings.Repeat("1", 257), "1", "noarch"), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"another file name", "el10/x86_64/world-1.0-1.noarch.rpm", good, http.StatusUnprocessableEntity, "rpm_file_name"},
		{"a vendor's file name", "el10/x86_64/hello_current_x86_64.rpm", good, http.StatusUnprocessableEntity, "rpm_file_name"},
		{"a tag twice with two values", "el10/x86_64/hello-1.0-1.noarch.rpm", twice("hello-1.0-1.src.rpm", "world-1.0-1.src.rpm"), http.StatusUnprocessableEntity, "rpm_malformed"},
		{"above the depth", "el10/hello-1.0-1.noarch.rpm", good, http.StatusUnprocessableEntity, "rpm_path_depth"},
		{"below repodata/", "el10/x86_64/repodata/hello-1.0-1.noarch.rpm", good, http.StatusConflict, "generated_item"},
	}
	for _, c := range cases {
		mustServe(t, h, http.MethodPut, c.path, c.body, c.status, c.code)
	}
	if r := mustServe(t, h, http.MethodPut, "el10/x86_64/world-1.0-1.noarch.rpm", good, http.StatusUnprocessableEntity, ""); !strings.Contains(r.Body.String(), "hello-1.0-1.noarch.rpm") {
		t.Errorf("the refusal of a file name names no file name: %s", r.Body.String())
	}
	large := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1", Arch: "noarch", Description: strings.Repeat("&", 53<<10)})
	if r := mustServe(t, h, http.MethodPut, "el10/x86_64/hello-1.0-1.noarch.rpm", large, http.StatusUnprocessableEntity, "rpm_malformed"); !strings.Contains(r.Body.String(), "the description takes more than 262144 bytes") {
		t.Errorf("the refusal of a description names it not: %s", r.Body.String())
	}
	if tw := twinOf(h); len(tw.rows) != 0 || len(tw.published) != 0 {
		t.Errorf("a refused upload wrote: %d rows", len(tw.rows))
	}
}

// twice is the package hello-1.0-1.noarch whose header names its source package in two entries.
func twice(first, second string) []byte {
	hdr := rpmtest.Header(63, []rpmtest.Entry{
		rpmtest.String(1000, "hello"), rpmtest.String(1001, "1.0"), rpmtest.String(1002, "1"), rpmtest.String(1022, "noarch"),
		rpmtest.String(1044, first), rpmtest.String(1044, second),
	})
	return rpmtest.FileOf(rpmtest.Lead("hello-1.0-1", false), rpmtest.Signature(hdr, nil), hdr, nil)
}

// TestR_RPM_009_AHeaderThatRepeatsAnEntryUploads: a package whose header repeats an entry unchanged is stored, and its row and its entry of
// primary name the value once. Unit, milliseconds, a package of a few hundred bytes.
func TestR_RPM_009_AHeaderThatRepeatsAnEntryUploads(t *testing.T) {
	h := newHost(t, 2)
	mustServe(t, h, http.MethodPut, "el10/x86_64/hello-1.0-1.noarch.rpm", twice("hello-1.0-1.src.rpm", "hello-1.0-1.src.rpm"), http.StatusCreated, "")
	row := onlyRow(t, twinOf(h))
	z, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	primary, err := z.DecodeAll(row.Primary, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(primary), "hello-1.0-1.src.rpm"); n != 1 || row.SourceRPM != "hello-1.0-1.src.rpm" {
		t.Errorf("the row names the source package %q, primary %d times", row.SourceRPM, n)
	}
}

// TestR_RPM_009_AFullFolderTakesNoPackage: an upload into a folder the port calls full answers the port's 409 as one line and stores
// nothing, another folder takes it, the bytes a path of the full folder holds answer 200 as before, and a restore from the trash is
// refused the same. What fills a folder is the data port's and repodata's to test. Milliseconds.
func TestR_RPM_009_AFullFolderTakesNoPackage(t *testing.T) {
	h := newHost(t, 1)
	tw := twinOf(h)
	stored := pkg("hello", "1.0", "1", "noarch")
	mustServe(t, h, http.MethodPut, "el10/hello-1.0-1.noarch.rpm", stored, http.StatusCreated, "")
	tw.full = map[string]error{"el10": errs.E(errs.Conflict, errs.CodeRPMRootFull, `The folder "el10" is full.`)}
	body := pkg("tool", "1.0", "1", "noarch")
	r := mustServe(t, h, http.MethodPut, "el10/tool-1.0-1.noarch.rpm", body, http.StatusConflict, "rpm_root_full")
	if got := r.Body.String(); got != "rpm_root_full: The folder \"el10\" is full." {
		t.Errorf("the client reads %q", got)
	}
	if len(tw.rows) != 1 || len(tw.published) != 1 || tw.changes[rootKey(1, "el10")] != 1 {
		t.Errorf("the refused upload left %d rows, %d events and the marks %v", len(tw.rows), len(tw.published), tw.changes)
	}
	mustServe(t, h, http.MethodGet, "el10/tool-1.0-1.noarch.rpm", nil, http.StatusNotFound, "")
	mustServe(t, h, http.MethodPut, "el10/hello-1.0-1.noarch.rpm", stored, http.StatusOK, "")
	mustServe(t, h, http.MethodPut, "el9/tool-1.0-1.noarch.rpm", body, http.StatusCreated, "")
	if err := h.Remove(context.Background(), nil, "trash", "el10/hello-1.0-1.noarch.rpm"); err != nil {
		t.Fatal(err)
	}
	if err := h.Restore(context.Background(), nil, "el10/hello-1.0-1.noarch.rpm"); err == nil || !strings.Contains(err.Error(), `"el10" is full`) {
		t.Errorf("the restore into the full folder: %v", err)
	}
}

// TestR_RPM_010_APackageOnce: the same bytes again answer 200 and write nothing; other bytes at the path 409; the same <NEVRA> under
// another path of the root 409 naming that path, under another root 201; a package in the trash keeps its path. Milliseconds.
func TestR_RPM_010_APackageOnce(t *testing.T) {
	h := newHost(t, 1)
	p := "el10/hello-1.0-1.noarch.rpm"
	body := pkg("hello", "1.0", "1", "noarch")
	mustServe(t, h, http.MethodPut, p, body, http.StatusCreated, "")
	mustServe(t, h, http.MethodPut, p, body, http.StatusOK, "")
	other := rpmtest.Build(rpmtest.Spec{Name: "hello", Version: "1.0", Release: "1", Arch: "noarch", Summary: "other bytes"})
	mustServe(t, h, http.MethodPut, p, other, http.StatusConflict, "rpm_package_exists")
	r := mustServe(t, h, http.MethodPut, "el10/sub/hello-1.0-1.noarch.rpm", other, http.StatusConflict, "rpm_nevra_exists")
	if !strings.Contains(r.Body.String(), p) {
		t.Errorf("the refusal names no path: %s", r.Body.String())
	}
	mustServe(t, h, http.MethodPut, "el9/hello-1.0-1.noarch.rpm", other, http.StatusCreated, "")
	if tw := twinOf(h); len(tw.rows) != 2 || len(tw.published) != 2 {
		t.Errorf("%d rows, %d events; want 2 each", len(tw.rows), len(tw.published))
	}
	if err := h.Remove(context.Background(), nil, "trash", p); err != nil {
		t.Fatal(err)
	}
	mustServe(t, h, http.MethodPut, p, body, http.StatusConflict, "rpm_package_exists")
}

// TestR_RPM_013_DeleteTrashesAndARestoreKeepsTheNEVRAOnce: DELETE trashes the package, its row and its version and marks the root
// changed; the path answers 404; a restore brings the row back, and is refused with 409 rpm_nevra_exists while another path of the root
// holds the <NEVRA>. A write or delete below repodata/ answers 409. Milliseconds.
func TestR_RPM_013_DeleteTrashesAndARestoreKeepsTheNEVRAOnce(t *testing.T) {
	h := newHost(t, 0)
	p := "a/hello-1.0-1.noarch.rpm"
	body := pkg("hello", "1.0", "1", "noarch")
	mustServe(t, h, http.MethodPut, p, body, http.StatusCreated, "")
	tw := twinOf(h)
	// The route's delete goes through the package writer, which trashes in production and removes for good in the kit's host.
	mustServe(t, h, http.MethodDelete, p, nil, http.StatusNoContent, "")
	if len(tw.rows) != 0 || tw.changes[rootKey(1, "")] != 2 {
		t.Errorf("after the delete: %d rows, changes %v", len(tw.rows), tw.changes)
	}
	mustServe(t, h, http.MethodGet, p, nil, http.StatusNotFound, "")
	mustServe(t, h, http.MethodDelete, p, nil, http.StatusNotFound, "")
	mustServe(t, h, http.MethodDelete, "repodata/repomd.xml", nil, http.StatusConflict, "generated_item")
	mustServe(t, h, http.MethodPut, p, body, http.StatusCreated, "")
	if err := h.Remove(context.Background(), nil, "trash", p); err != nil {
		t.Fatal(err)
	}
	if row := onlyRow(t, tw); row.State != rows.StateTrashed || tw.changes[rootKey(1, "")] != 4 {
		t.Errorf("after the trash: state %s, changes %v", row.State, tw.changes)
	}
	mustServe(t, h, http.MethodGet, p, nil, http.StatusNotFound, "")
	if err := h.Restore(context.Background(), nil, p); err != nil {
		t.Fatal(err)
	}
	if row := onlyRow(t, tw); row.State != rows.StateLive || tw.changes[rootKey(1, "")] != 5 {
		t.Errorf("after the restore: state %s, changes %v", row.State, tw.changes)
	}
	// The same <NEVRA> at another path of the root while the first is in the trash. Another architecture keeps the version live: of a version
	// that went to the trash and was published again the restore skips the files before it asks the format (storage.md R-STOR-023).
	mustServe(t, h, http.MethodPut, "a/hello-1.0-1.x86_64.rpm", pkg("hello", "1.0", "1", "x86_64"), http.StatusCreated, "")
	if err := h.Remove(context.Background(), nil, "trash", p); err != nil {
		t.Fatal(err)
	}
	mustServe(t, h, http.MethodPut, "b/hello-1.0-1.noarch.rpm", body, http.StatusCreated, "")
	err := h.Restore(context.Background(), nil, p)
	if err == nil || !strings.Contains(err.Error(), "b/hello-1.0-1.noarch.rpm") {
		t.Errorf("the restore of a <NEVRA> the root holds: %v", err)
	}
	// A removal for good takes the row along.
	if err := h.Remove(context.Background(), nil, "delete", "b/hello-1.0-1.noarch.rpm"); err != nil {
		t.Fatal(err)
	}
	for _, r := range tw.rows {
		if r.Path == "b/hello-1.0-1.noarch.rpm" {
			t.Errorf("a removal for good left the row %+v", r)
		}
	}
}

// TestR_RPM_006_TheKeyFilesServeTheCustodysBlock: signing-key.asc and every root's repomd.xml.key answer the same block with its ETag,
// the media type and the cache rule of R-RPM-006, 304 for the ETag, a HEAD without a body, and 404 when the keys are withheld.
// Milliseconds.
func TestR_RPM_006_TheKeyFilesServeTheCustodysBlock(t *testing.T) {
	h := newHost(t, 0)
	a := mustServe(t, h, http.MethodGet, SigningKeyFile, nil, http.StatusOK, "")
	b := mustServe(t, h, http.MethodGet, "el10/x86_64/repodata/"+RepoMDKey, nil, http.StatusOK, "")
	if a.Body.String() != testKeyBlock || b.Body.String() != testKeyBlock || a.Header().Get("ETag") == "" ||
		a.Header().Get("ETag") != b.Header().Get("ETag") || a.Header().Get("Content-Type") != KeyContentType ||
		a.Header().Get("Cache-Control") != "private, max-age=0, must-revalidate" {
		t.Errorf("the key files differ or lack their headers: %v / %v", a.Header(), b.Header())
	}
	r, err := h.Serve(context.Background(), http.MethodGet, SigningKeyFile, nil, false, func(rq *http.Request) {
		rq.Header.Set("If-None-Match", a.Header().Get("ETag"))
	})
	if err != nil || r.Code != http.StatusNotModified {
		t.Errorf("a GET with the ETag: %v %d", err, r.Code)
	}
	if hd := mustServe(t, h, http.MethodHead, SigningKeyFile, nil, http.StatusOK, ""); hd.Body.Len() != 0 || hd.Header().Get("Content-Length") != strconv.Itoa(len(testKeyBlock)) {
		t.Errorf("HEAD: %d bytes, Content-Length %q", hd.Body.Len(), hd.Header().Get("Content-Length"))
	}
	twinOf(h).keys = nil
	mustServe(t, h, http.MethodGet, SigningKeyFile, nil, http.StatusNotFound, "")
}

// TestR_RPM_014_ErrorsAreOneLineAndA401OffersBasic: every refusal is one line of text/plain, "<code>: <message>"; a 401 carries the
// Basic challenge zypper needs, whoever refused; a path outside the layout answers 404 rpm_not_found, and zypper's media.1/media 404.
// Milliseconds.
func TestR_RPM_014_ErrorsAreOneLineAndA401OffersBasic(t *testing.T) {
	o := hostOptions()
	o.Allow = func(formats.Target) error {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in.", errs.WithChallenge(`Bearer realm="quader"`))
	}
	h := formattest.NewHost(New(), o)
	r := mustServe(t, h, http.MethodGet, SigningKeyFile, nil, http.StatusUnauthorized, "")
	if r.Header().Get("WWW-Authenticate") != challenge || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/plain") ||
		strings.Count(r.Body.String(), "\n") != 0 {
		t.Errorf("the 401: %v %q", r.Header(), r.Body.String())
	}
	for _, p := range []string{"el10/.x/a.rpm", "el10/x86_64/", "repodata/sub/x.xml"} {
		_, _, err := New().Match(http.MethodGet, p)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeRPMNotFound {
			t.Errorf("Match(GET %s) = %v; want 404 rpm_not_found", p, err)
		}
	}
	// zypper's media.1/media is no file any class serves (Q-RPM-680).
	mustServe(t, formattest.NewHost(New(), hostOptions()), http.MethodGet, "media.1/media", nil, http.StatusNotFound, errs.CodeRPMNotFound)
}

// slowSpool is a spooled package whose file answers its first read after wait.
type slowSpool struct {
	formats.Spooled
	data []byte
	wait time.Duration
}

func (s slowSpool) Digests() formats.Digests { return formats.Digests{} }
func (s slowSpool) Size() int64              { return int64(len(s.data)) }

func (s slowSpool) Open() (io.ReadCloser, error) {
	return io.NopCloser(io.MultiReader(sleeper(s.wait), bytes.NewReader(s.data))), nil
}

type sleeper time.Duration

func (s sleeper) Read([]byte) (int, error) {
	time.Sleep(time.Duration(s))
	return 0, io.EOF
}

// The publish reads a package's header within the deadline of the limits (R-RPM-003, R-ARCH-028): a file that does not come in time
// ends the read with a refusal that names the time. The clock is the test's.
func TestR_RPM_003_ThePublishReadsWithinTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, err := New().read(t.Context(), slowSpool{data: rpmtest.Build(rpmtest.Spec{}), wait: time.Minute}, rpmPath{}, "", "x.rpm", 0)
		b, _ := errs.BoundOf(err)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeRPMMalformed || b.Key != errs.BoundReadSeconds {
			t.Errorf("err = %v, want %s at %s", err, errs.CodeRPMMalformed, errs.BoundReadSeconds)
		}
	})
}
