package pypi

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // the upload form announces an MD5 (R-PYPI-009)
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

func newHost() *formattest.Host { return formattest.NewHost(New(), hostOptions()) }

// with replaces fields of a form, or drops one when value is "-".
func with(fields []field, name, value string) []field {
	out := make([]field, 0, len(fields))
	found := false
	for _, f := range fields {
		if f.name == name {
			found = true
			if value == "-" {
				continue
			}
			f.value = value
		}
		out = append(out, f)
	}
	if !found && value != "-" {
		out = append(out, field{name, value})
	}
	return out
}

// wantAnswer checks the status and the text line "<code>: …" of an answer (Q-PYPI-19).
func wantAnswer(t *testing.T, r *formattest.Response, err error, status int, code string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != status || !strings.HasPrefix(r.Body.String(), code+": ") || r.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("got %d %q (%s), want %d %s", r.Code, r.Body.String(), r.Header().Get("Content-Type"), status, code)
	}
}

func stat(t *testing.T, h *formattest.Host, p string) (formats.Item, bool) {
	t.Helper()
	it, ok, err := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: p})
	if err != nil {
		t.Fatal(err)
	}
	return it, ok
}

func read(t *testing.T, h *formattest.Host, p string) []byte {
	t.Helper()
	it, ok := stat(t, h, p)
	if !ok {
		t.Fatalf("%s is not stored", p)
	}
	rc, err := h.Items().Open(context.Background(), it)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func versionsOf(t *testing.T, h *formattest.Host, project string) []string {
	t.Helper()
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), project)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Version + "=" + v.DisplayVersion
	}
	return out
}

// TestR_PYPI_002_TheRoutesMatchTheirPaths: each path of R-PYPI-002's table matches its route; the spellings a page is redirected from
// match the redirect; nothing else below the repository matches.
func TestR_PYPI_002_TheRoutesMatchTheirPaths(t *testing.T) {
	f := New()
	for _, c := range []struct{ method, path, route string }{
		{http.MethodGet, "simple/", routeIndexGet},
		{http.MethodGet, "simple/six/", routeProjectGet},
		{http.MethodGet, "simple/Six/", routeProjectRedirect},
		{http.MethodGet, "simple/six", routeProjectRedirect},
		{http.MethodGet, "simple", routeProjectRedirect},
		{http.MethodHead, "packages/six/six-1.17.0-py2.py3-none-any.whl", routeFileGet},
		{http.MethodGet, "packages/torch/torch-2.5.1%2Bcu121-cp312-cp312-linux_x86_64.whl", routeFileGet},
		{http.MethodGet, "packages/six/six-1.17.0.tar.gz", routeFileGet},
		{http.MethodGet, "packages/six/six-1.17.0-py2.py3-none-any.whl.metadata", routeMetadataGet},
		{http.MethodGet, "packages/six/six-1.17.0-py2.py3-none-any.whl.provenance", routeProvenanceGet},
		{http.MethodHead, "packages/six/six-1.17.0.tar.gz.provenance", routeProvenanceGet},
		{http.MethodPost, "", routeUpload},
		{http.MethodPost, "/", routeUpload},
	} {
		r, _, err := f.Match(c.method, c.path)
		if err != nil || r.Name != c.route {
			t.Errorf("%s %s: %v %v, want %s", c.method, c.path, r, err, c.route)
		}
	}
	for _, p := range []string{
		"pypi/six/json", "packages/six/six-1.17.0.tar.gz.metadata", "packages/six/seven-1.0.tar.gz", "simple/-six/", "files/x",
		"packages/six/six-1.17.0.provenance", "packages/six/six-1.17.0.tar.gz.metadata.provenance",
	} {
		if r, _, err := f.Match(http.MethodGet, p); err == nil {
			t.Errorf("GET %s matches %s", p, r.Name)
		}
	}
}

// TestR_PYPI_002_ASpellingIsRedirectedToThePageOfTheProject: the redirect's Location is relative to the request's own path.
func TestR_PYPI_002_ASpellingIsRedirectedToThePageOfTheProject(t *testing.T) {
	h := newHost()
	for path, loc := range map[string]string{"simple": "simple/", "simple/Six": "six/", "simple/Zope.Interface/": "../zope-interface/"} {
		r, err := h.Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil || r.Code != http.StatusMovedPermanently || r.Header().Get("Location") != loc {
			t.Errorf("GET %s: %v %d %q, want 301 %q", path, err, r.Code, r.Header().Get("Location"), loc)
		}
	}
}

// TestR_PYPI_009_AWheelAndAnSdistAreStored: Twine's form of a wheel and of an sdist stores each at its canonical path, the version
// keyed by its canonical form and shown as the first file writes it, the project named as the first file's metadata spells it, the
// file's properties and its row.
func TestR_PYPI_009_AWheelAndAnSdistAreStored(t *testing.T) {
	h := newHost()
	if err := uploadFile("Foo.Bar", "1.0.0", "foo_bar-1.0.0-py3-none-any.whl", wheelOf("Foo.Bar", "1.0.0", "a"))(h); err != nil {
		t.Fatal(err)
	}
	if err := uploadFile("foo_bar", "1.0", "foo_bar-1.0.tar.gz", sdistOf("foo_bar", "1.0", "a"))(h); err != nil {
		t.Fatal(err)
	}
	if got := versionsOf(t, h, "foo-bar"); len(got) != 1 || got[0] != "1=1.0.0" {
		t.Fatalf("versions %v, want one version 1 shown as 1.0.0", got)
	}
	pkg, _, err := h.Packages().Package(context.Background(), h.Ref(), "foo-bar")
	if err != nil || pkg.DisplayName != "Foo.Bar" {
		t.Fatalf("package %+v %v, want the display name Foo.Bar", pkg, err)
	}
	for _, p := range []string{"packages/foo-bar/foo_bar-1.0.0-py3-none-any.whl", "packages/foo-bar/foo_bar-1.0.tar.gz"} {
		if _, ok := stat(t, h, p); !ok {
			t.Fatalf("%s is not stored", p)
		}
	}
	tw := twinOf(h)
	row, ok, _ := tw.File(context.Background(), nil, 0, "foo-bar", "foo_bar-1.0.0-py3-none-any.whl")
	if !ok || row.Version != "1" || row.Kind != rows.KindWheel || row.RequiresPython != ">=3.9" || row.CoreMetadata == nil {
		t.Fatalf("row %+v", row)
	}
	if len(tw.published) != 2 || tw.published[0].Project != "foo-bar" {
		t.Fatalf("published %+v", tw.published)
	}
}

// TestR_PYPI_009_TheFormIsChecked: what the form says is checked before anything is stored (R-PYPI-009): the action, the protocol, the
// digests (a wrong SHA-256 and a wrong MD5 each 400, none at all 400), the name, the version and the type against the file name and
// the metadata; MD5 is accepted in hexadecimal and in URL-safe base64 without padding.
func TestR_PYPI_009_TheFormIsChecked(t *testing.T) {
	data := wheelOf("six", "1.17.0", "x")
	const file = sixWheel
	base := twineForm("six", "1.17.0", file, data)
	md := md5.Sum(data) //nolint:gosec // see the import
	for name, c := range map[string]struct {
		fields []field
		file   string
		body   []byte
		status int
		code   string
	}{
		"submit is no upload":    {with(base, ":action", "submit"), file, data, 400, errs.CodeInvalid},
		"protocol 2":             {with(base, "protocol_version", "2"), file, data, 400, errs.CodeInvalid},
		"no content":             {base, "", nil, 400, errs.CodeInvalid},
		"no digest":              {with(with(base, "md5_digest", "-"), "sha256_digest", "-"), file, data, 400, errs.CodeDigestRequired},
		"a wrong SHA-256":        {with(base, "sha256_digest", strings.Repeat("ab", 32)), file, data, 400, errs.CodeDigestMismatch},
		"a wrong MD5":            {with(base, "md5_digest", strings.Repeat("ab", 16)), file, data, 400, errs.CodeDigestMismatch},
		"another project":        {with(base, "name", "seven"), file, data, 400, errs.CodeInvalidFilename},
		"another version":        {with(base, "version", "1.18.0"), file, data, 400, errs.CodeInvalidFilename},
		"a name refused":         {with(base, "name", "six."), file, data, 400, errs.CodeInvalidName},
		"a version refused":      {with(base, "version", "one"), file, data, 400, errs.CodeInvalidVersion},
		"an sdist as a wheel":    {with(base, "filetype", "sdist"), file, data, 400, errs.CodeInvalidFilename},
		"an egg":                 {base, "six-1.17.0-py3.12.egg", data, 400, errs.CodeInvalidFilename},
		"metadata of 1.18":       {twineForm("six", "1.17.0", file, wheelOf("six", "1.18.0", "x")), file, wheelOf("six", "1.18.0", "x"), 400, errs.CodeInvalidDistribution},
		"no archive":             {twineForm("six", "1.17.0", file, []byte("no zip")), file, []byte("no zip"), 400, errs.CodeInvalidDistribution},
		"MD5 in base64":          {with(with(base, "sha256_digest", "-"), "md5_digest", base64.RawURLEncoding.EncodeToString(md[:])), file, data, 200, ""},
		"SHA-256 alone accepted": {with(base, "md5_digest", "-"), file, data, 200, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost()
			ct, body := multipartOf(c.fields, c.file, c.body)
			r, err := post(h, ct, body)
			if c.status == http.StatusOK {
				if err != nil || r.Code != http.StatusOK || r.Body.String() != "OK" {
					t.Fatalf("got %v %d %q, want 200 OK", err, r.Code, r.Body.String())
				}
				return
			}
			wantAnswer(t, r, err, c.status, c.code)
			if _, ok := stat(t, h, FilePath("six", file)); ok {
				t.Fatal("a refused upload stored the file")
			}
		})
	}
	t.Run("a body that is no form", func(t *testing.T) {
		r, err := post(newHost(), "application/octet-stream", data)
		wantAnswer(t, r, err, 400, errs.CodeInvalid)
	})
}

// TestR_PYPI_010_AFileNameIsPublishedOnce: the same bytes again answer 200 and change nothing; other bytes answer 409, also after the
// file was deleted, when the same bytes are taken again (R-PYPI-010, Q-PYPI-5).
func TestR_PYPI_010_AFileNameIsPublishedOnce(t *testing.T) {
	h := newHost()
	one, other := wheelOf("six", "1.17.0", "one"), wheelOf("six", "1.17.0", "other")
	up := func(data []byte) (*formattest.Response, error) {
		ct, body := multipartOf(twineForm("six", "1.17.0", sixWheel, data), sixWheel, data)
		return post(h, ct, body)
	}
	for range 2 {
		if r, err := up(one); err != nil || r.Code != http.StatusOK {
			t.Fatalf("the same bytes: %v %d %s", err, r.Code, r.Body.String())
		}
	}
	if n := len(twinOf(h).published); n != 1 {
		t.Fatalf("the same bytes again published %d times, want once", n)
	}
	r, err := up(other)
	wantAnswer(t, r, err, http.StatusConflict, errs.CodePyPIFileExists)
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "packages/six/"+sixWheel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(context.Background(), rq, "delete", FilePath("six", sixWheel)); err != nil {
		t.Fatal(err)
	}
	if got := versionsOf(t, h, "six"); len(got) != 0 {
		t.Fatalf("the version of its last file stays: %v", got)
	}
	r, err = up(other)
	wantAnswer(t, r, err, http.StatusConflict, errs.CodePyPIFileExists)
	if r, err := up(one); err != nil || r.Code != http.StatusOK {
		t.Fatalf("the same bytes after the delete: %v %d %s", err, r.Code, r.Body.String())
	}
	if got := versionsOf(t, h, "six"); len(got) != 1 {
		t.Fatalf("versions %v after the same bytes came back", got)
	}
}

// TestR_PYPI_008_AWheelsCoreMetadataIsStoredBesideIt: a wheel's METADATA is written byte for byte beside it, linked to no version; an
// sdist gets none; deleting the wheel takes it, and a version keeps its other file.
func TestR_PYPI_008_AWheelsCoreMetadataIsStoredBesideIt(t *testing.T) {
	h := newHost()
	for _, s := range []func(*formattest.Host) error{wheel("six", "1.17.0"), sdist("six", "1.17.0")} {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(read(t, h, MetadataPath("six", sixWheel))); got != meta("six", "1.17.0") {
		t.Fatalf("the core metadata is %q", got)
	}
	if it, _ := stat(t, h, MetadataPath("six", sixWheel)); it.Version != 0 {
		t.Fatal("the core metadata is linked to the version: a read of it would count as a fetch")
	}
	if _, ok := stat(t, h, MetadataPath("six", sixSdist)); ok {
		t.Fatal("an sdist got a core metadata file")
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, "packages/six/"+sixWheel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(context.Background(), rq, "delete", FilePath("six", sixWheel)); err != nil {
		t.Fatal(err)
	}
	if _, ok := stat(t, h, MetadataPath("six", sixWheel)); ok {
		t.Fatal("the core metadata outlived its wheel")
	}
	if got := versionsOf(t, h, "six"); len(got) != 1 {
		t.Fatalf("the version of the sdist went with the wheel: %v", got)
	}
}

// TestR_PYPI_011_ADeployThroughFilesIsTheUpload: a PUT through /files/ of a wheel's name is the format's upload, stored at its
// canonical path whatever path it named; any other name is 400 invalid_filename.
func TestR_PYPI_011_ADeployThroughFilesIsTheUpload(t *testing.T) {
	h, f := newHost(), New()
	deploy := func(p string, data []byte) (formats.Deployed, error) {
		rq, err := h.NewRequest(context.Background(), http.MethodPost, "", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if rq.Path, err = repository.CleanPath(p); err != nil {
			t.Fatal(err)
		}
		rq.ContentLength = int64(len(data))
		return f.RawDeploy(context.Background(), rq, formats.Digests{})
	}
	d, err := deploy("anything/"+sixWheel, wheelOf("six", "1.17.0", "x"))
	if err != nil || d.Path != FilePath("six", sixWheel) || !d.Created {
		t.Fatalf("deploy: %+v %v", d, err)
	}
	if got := versionsOf(t, h, "six"); len(got) != 1 {
		t.Fatalf("versions %v", got)
	}
	if _, err := deploy("docs/readme.md", []byte("x")); !isCode(err, errs.CodeInvalidFilename) {
		t.Fatalf("a file of another name: %v", err)
	}
}

func isCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
