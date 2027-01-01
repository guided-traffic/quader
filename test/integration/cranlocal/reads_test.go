//go:build integration

package cranlocal

import (
	"bytes"
	"compress/gzip"
	"crypto/md5" //nolint:gosec // R's MD5sum of a package file, not a protection
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The columns of an index as R 4.6.2's write_PACKAGES writes them, then Quader's by name (formats/cran.md R-CRAN-005).
var (
	common     = []string{"Package", "Version", "Priority", "Depends", "Imports", "LinkingTo", "Suggests", "Enhances", "License", "License_is_FOSS", "License_restricts_use", "OS_type", "Archs", "MD5sum"}
	colsSource = append(append([]string{}, common...), "NeedsCompilation", "Published", "SHA256")
	colsBinary = append(append([]string{}, common...), "Built", "File", "Published", "SHA256")
)

// stored is a package file the test uploaded, at its directory.
type stored struct {
	dir  string
	spec crantest.Spec
}

func (s stored) path() string { return s.dir + "/" + crantest.File(s.spec) }

// on sends a request to a replica with the token as a Bearer token ("" for none) and the header pairs given.
func (e *env) on(r *testenv.Replica, method, p, token string, hdr ...string) testenv.Answer {
	e.t.Helper()
	return e.st.Do(r, method, base+p, token, nil, hdr...)
}

// published is the Published of a stored file: the commit's time in UTC as CRAN writes it.
func (e *env) published(s stored) string {
	e.t.Helper()
	return e.st.Text(`SELECT to_char(c.stored_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS') || ' UTC' FROM cran_files c
		JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.dir = $2 AND c.file = $3`, repo, s.dir, crantest.File(s.spec))
}

// expected is the index of the files given, each the newest of its name, by name: PACKAGES as the leaf renders it and the matrix of
// PACKAGES.rds before compression.
func (e *env) expected(binary bool, files ...stored) (plain string, matrix []byte) {
	e.t.Helper()
	cols := colsSource
	if binary {
		cols = colsBinary
	}
	m := rds.Matrix{Cols: cols, Cells: make([]rds.String, len(cols)*len(files))}
	var b strings.Builder
	for i, s := range files {
		body := crantest.Build(s.spec)
		md, sh := md5.Sum(body), sha256.Sum256(body) //nolint:gosec // see the import
		fields := map[string]string{
			"Package": s.spec.Name, "Version": s.spec.Version, "License": "MIT", "MD5sum": hex.EncodeToString(md[:]),
			"Published": e.published(s), "SHA256": hex.EncodeToString(sh[:]),
		}
		if !binary {
			// A source package's DESCRIPTION names no NeedsCompilation; the index has it from the package's src/ (Q-CRAN-60).
			fields["NeedsCompilation"] = "no"
			if s.spec.Src {
				fields["NeedsCompilation"] = "yes"
			}
		}
		if binary {
			fields["Built"] = "R " + s.spec.R + "; " + s.spec.Platform + "; 2026-12-20 10:11:19 UTC; " + s.spec.OSType
			fields["File"] = crantest.File(s.spec)
		}
		if i > 0 {
			b.WriteString("\n")
		}
		for c, col := range cols {
			v, ok := fields[col]
			if !ok {
				m.Cells[c*len(files)+i] = rds.NA
				continue
			}
			m.Cells[c*len(files)+i] = rds.Str(v)
			b.WriteString(col + ": " + v + "\n")
		}
		m.Rows = append(m.Rows, s.spec.Name)
	}
	v, err := m.Value()
	if err != nil {
		e.t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := rds.Encode(&buf, v); err != nil {
		e.t.Fatal(err)
	}
	return b.String(), buf.Bytes()
}

func inflate(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// forms reads the three files of a directory's index on a replica and holds them to the expected bytes, with their media types.
func (e *env) forms(r *testenv.Replica, token, dir, plain string, matrix []byte) {
	e.t.Helper()
	p := e.on(r, http.MethodGet, dir+"/PACKAGES", token)
	gz := e.on(r, http.MethodGet, dir+"/PACKAGES.gz", token)
	rd := e.on(r, http.MethodGet, dir+"/PACKAGES.rds", token)
	switch {
	case p.Status != http.StatusOK || gz.Status != http.StatusOK || rd.Status != http.StatusOK:
		e.t.Fatalf("%s: %d %d %d", dir, p.Status, gz.Status, rd.Status)
	case string(p.Body) != plain:
		e.t.Fatalf("%s/PACKAGES:\n%s\nwant\n%s", dir, p.Body, plain)
	case !bytes.Equal(inflate(e.t, gz.Body), p.Body):
		e.t.Fatalf("%s/PACKAGES.gz does not inflate to PACKAGES", dir)
	case !bytes.Equal(inflate(e.t, rd.Body), matrix):
		e.t.Fatalf("%s/PACKAGES.rds holds another matrix", dir)
	case p.Header.Get("Content-Type") != "text/plain; charset=utf-8" || gz.Header.Get("Content-Type") != "application/gzip" ||
		rd.Header.Get("Content-Type") != "application/octet-stream":
		e.t.Fatalf("%s: media types %q %q %q", dir, p.Header.Get("Content-Type"), gz.Header.Get("Content-Type"), rd.Header.Get("Content-Type"))
	}
}

// archive reads src/contrib/Meta/archive.rds on a replica and returns, per name, the row names of its data frame in their order.
func (e *env) archive(r *testenv.Replica, token string) map[string][]string {
	e.t.Helper()
	a := e.on(r, http.MethodGet, "src/contrib/Meta/archive.rds", token)
	if a.Status != http.StatusOK {
		e.t.Fatalf("archive.rds: %d %s", a.Status, a.Body)
	}
	v, err := rds.Read(e.t.Context(), bytes.NewReader(a.Body), rds.DefaultLimits())
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string][]string{}
	names := v.Attr("names")
	for i, frame := range v.Elems {
		var paths []string
		for _, s := range frame.Attr("row.names").Strings {
			paths = append(paths, s.Text)
		}
		out[names.Strings[i].Text] = paths
	}
	return out
}

// TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads: the three forms of the index byte for byte after uploads of two names, a second
// version and a macOS binary, each the newest of its name (R-CRAN-005, Q-CRAN-8); 304 to the ETag, HEAD, the headers of a private and
// of a public repository; a name a caller may not read absent from the index and archive.rds (R-CRAN-008); an empty Windows directory's
// empty index (Q-CRAN-10); three versions of a name, two in archive.rds oldest first and each at both paths, and the delete of the newest
// bringing the second back (R-CRAN-009); an upload read at once on another replica whose rendition cache held the index before it. One
// installation with two replicas, about forty requests of packages below 1 KB.
func TestR_CRAN_005_R_CRAN_008_R_CRAN_009_TheLocalsReads(t *testing.T) {
	e := newEnv(t)
	r2 := e.st.Start(t, testenv.ReplicaOptions{Name: "web-2"})
	v1 := stored{"src/contrib", crantest.Source("acmehello", "1.0.0")}
	v2 := stored{"src/contrib", crantest.Source("acmehello", "1.1.0")}
	v3 := stored{"src/contrib", crantest.Source("acmehello", "1.2.0")}
	stub := stored{"src/contrib", crantest.Source("tinystub", "0.2.0")}
	mac := stored{"bin/macosx/big-sur-arm64/contrib/4.6", crantest.MacOS("acmehello", "1.1.0", "4.6.2")}
	for _, s := range []stored{v1, stub, v2, mac} {
		if a := e.put(e.alice, s.path(), crantest.Build(s.spec)); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s: %d %s", s.path(), a.Status, a.Body)
		}
	}

	t.Run("the three forms", func(t *testing.T) {
		e := e.at(t)
		plain, matrix := e.expected(false, v2, stub)
		e.forms(e.r, e.carol, "src/contrib", plain, matrix)
		plain, matrix = e.expected(true, mac)
		e.forms(e.r, e.carol, mac.dir, plain, matrix)
	})

	t.Run("304, HEAD and the headers", func(t *testing.T) {
		e := e.at(t)
		a := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES.gz", e.carol)
		etag := a.Header.Get("ETag")
		if etag == "" || a.Header.Get("Cache-Control") != "no-cache" || a.Header.Get("Last-Modified") == "" {
			t.Fatalf("the headers of a private repository's index: %v", a.Header)
		}
		if n := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES.gz", e.carol, "If-None-Match", etag); n.Status != http.StatusNotModified || len(n.Body) != 0 {
			t.Fatalf("If-None-Match: %d", n.Status)
		}
		if h := e.on(e.r, http.MethodHead, "src/contrib/PACKAGES.gz", e.carol); h.Status != http.StatusOK || len(h.Body) != 0 ||
			h.Header.Get("Content-Length") != strconv.Itoa(len(a.Body)) || h.Header.Get("ETag") != etag {
			t.Fatalf("HEAD: %d, %d bytes, %v", h.Status, len(h.Body), h.Header)
		}
		pub := "/api/cran/" + project + "/" + public + "/src/contrib/PACKAGES"
		if p := e.st.Do(e.r, http.MethodGet, pub, "", nil); p.Status != http.StatusOK || p.Header.Get("Cache-Control") != "public, max-age=60" {
			t.Fatalf("an anonymous read of the public repository's index: %d %v", p.Status, p.Header)
		}
	})

	t.Run("a name the caller may not read", func(t *testing.T) {
		e := e.at(t)
		a := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.dave)
		if a.Status != http.StatusOK || !strings.HasPrefix(string(a.Body), "Package: acmehello\n") || strings.Contains(string(a.Body), "tinystub") {
			t.Fatalf("dave's index: %d\n%s", a.Status, a.Body)
		}
		if full := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.carol); full.Header.Get("ETag") == a.Header.Get("ETag") {
			t.Fatal("dave's index has the ETag of carol's")
		}
		if n := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.dave, "If-None-Match", a.Header.Get("ETag")); n.Status != http.StatusNotModified {
			t.Fatalf("dave's If-None-Match: %d", n.Status)
		}
		if n := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.carol, "If-None-Match", a.Header.Get("ETag")); n.Status != http.StatusOK {
			t.Fatalf("carol's request with dave's ETag: %d", n.Status)
		}
		if got := e.archive(e.r, e.dave); len(got) != 1 || len(got["acmehello"]) != 1 {
			t.Fatalf("dave's archive.rds: %v", got)
		}
		if a := e.on(e.r, http.MethodGet, stub.path(), e.dave); a.Status != http.StatusNotFound {
			t.Fatalf("dave's read of tinystub: %d", a.Status)
		}
	})

	t.Run("an empty Windows directory", func(t *testing.T) {
		e := e.at(t)
		p := e.on(e.r, http.MethodGet, "bin/windows/contrib/4.6/PACKAGES", e.carol)
		gz := e.on(e.r, http.MethodGet, "bin/windows/contrib/4.6/PACKAGES.gz", e.carol)
		rd := e.on(e.r, http.MethodGet, "bin/windows/contrib/4.6/PACKAGES.rds", e.carol)
		if p.Status != http.StatusOK || len(p.Body) != 0 || gz.Status != http.StatusOK || len(inflate(t, gz.Body)) != 0 || rd.Status != http.StatusOK {
			t.Fatalf("the empty index: %d %q, %d, %d", p.Status, p.Body, gz.Status, rd.Status)
		}
		v, err := rds.Read(e.t.Context(), bytes.NewReader(rd.Body), rds.DefaultLimits())
		if err != nil || v.Type != rds.Character || len(v.Strings) != 0 || len(v.Attr("dimnames").Elems[1].Strings) != len(colsBinary) {
			t.Fatalf("the empty PACKAGES.rds: %v %+v", err, v)
		}
	})

	t.Run("three versions and a delete", func(t *testing.T) {
		e := e.at(t)
		if a := e.put(e.alice, v3.path(), crantest.Build(v3.spec)); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s: %d %s", v3.path(), a.Status, a.Body)
		}
		plain, matrix := e.expected(false, v3, stub)
		e.forms(e.r, e.carol, "src/contrib", plain, matrix)
		if got := e.archive(e.r, e.carol)["acmehello"]; strings.Join(got, ",") != "acmehello/acmehello_1.0.0.tar.gz,acmehello/acmehello_1.1.0.tar.gz" {
			t.Fatalf("archive.rds of acmehello: %v", got)
		}
		for _, s := range []stored{v1, v2} {
			at := e.get(e.carol, s.path())
			arch := e.get(e.carol, "src/contrib/Archive/acmehello/"+crantest.File(s.spec))
			if at.Status != http.StatusOK || arch.Status != http.StatusOK || !bytes.Equal(at.Body, arch.Body) || !bytes.Equal(arch.Body, crantest.Build(s.spec)) {
				t.Fatalf("%s at both paths: %d %d", s.spec.Version, at.Status, arch.Status)
			}
		}
		refused(t, e.get(e.carol, "src/contrib/Archive/acmehello/acmehello_1.2.0.tar.gz"), http.StatusNotFound, "not_found", "")
		before := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.carol).Header.Get("ETag")

		items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(v3.path()), e.alice, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete of 1.2.0: %d %s", a.Status, a.Body)
		}
		plain, matrix = e.expected(false, v2, stub)
		e.forms(e.r, e.carol, "src/contrib", plain, matrix)
		if n := e.on(e.r, http.MethodGet, "src/contrib/PACKAGES", e.carol, "If-None-Match", before); n.Status != http.StatusOK {
			t.Fatalf("the ETag before the delete: %d", n.Status)
		}
		if got := e.archive(e.r, e.carol)["acmehello"]; strings.Join(got, ",") != "acmehello/acmehello_1.0.0.tar.gz" {
			t.Fatalf("archive.rds of acmehello after the delete: %v", got)
		}
		refused(t, e.get(e.carol, "src/contrib/Archive/acmehello/acmehello_1.1.0.tar.gz"), http.StatusNotFound, "not_found", "")
	})

	t.Run("an upload read at once on another replica", func(t *testing.T) {
		e := e.at(t)
		plain, matrix := e.expected(false, v2, stub)
		e.forms(r2, e.carol, "src/contrib", plain, matrix)
		next := stored{"src/contrib", crantest.Source("tinystub", "0.3.0")}
		if a := e.put(e.alice, next.path(), crantest.Build(next.spec)); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s: %d %s", next.path(), a.Status, a.Body)
		}
		plain, matrix = e.expected(false, v2, next)
		e.forms(r2, e.carol, "src/contrib", plain, matrix)
	})
}
