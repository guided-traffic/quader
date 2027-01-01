//go:build integration

package cranremote

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The packages of the stub's roots.
var (
	hello10 = crantest.Source("acmehello", "1.0.0")
	hello11 = crantest.Source("acmehello", "1.1.0")
	tool    = crantest.Source("acmetool", "2.0.0")
	tamper  = crantest.Source("acmetamper", "1.0.0")
	boot    = crantest.Source("acmeboot", "1.3-32")
	winBin  = crantest.Windows("acmehello", "1.1.0", "4.6.1")
)

const src = cranstub.Sources

// archived reads an answer as Meta/archive.rds: the row names of every archived file.
func archived(t *testing.T, body []byte) []string {
	t.Helper()
	a, err := rds.ReadArchive(t.Context(), bytes.NewReader(body), rds.DefaultLimits(), nil)
	if err != nil {
		t.Fatalf("archive.rds does not read: %v", err)
	}
	var out []string
	for _, p := range a {
		for _, f := range p.Files {
			out = append(out, f.Path)
		}
	}
	return out
}

// statuses counts the stub's answers of a status to GETs of paths that end in suffix.
func (e *tenv) statuses(status, suffix string) int {
	n := 0
	for _, en := range e.stub.Counts().Entries {
		if en.Method == http.MethodGet && strings.HasSuffix(en.Path, suffix) {
			n += en.Statuses[status]
		}
	}
	return n
}

// Integration, area cranremote: one installation, five remotes over the stub (CRAN's shape with a recommended package, an archived
// version and a binary; R-universe's shape without PACKAGES.gz and archive.rds, its entries named by SHA256; an index that does not
// parse; a root whose current version moves on; CRAN's again for the purge), packages of 300 to 700 bytes (R-CRAN-015 to R-CRAN-018). The
// stub's counts show each document asked once per period, a revalidation with the stored ETag, the three forms from one fetch, and each
// file asked once at the address its entry or the archive names; the rows show each file stored once at its directory.
func TestR_CRAN_015_ARemoteServesAnUpstreamRepository(t *testing.T) {
	e := newEnv(t)
	e.stub.SetRoot("cran", cranstub.Options{Tampered: []string{crantest.SourceFile(tamper)}}, cranstub.Root{
		Current: []crantest.Spec{hello11, tool, tamper}, Recommended: []crantest.Spec{boot}, Archived: []crantest.Spec{hello10},
		Binaries: []crantest.Spec{winBin},
	})
	e.stub.SetRoot("universe", cranstub.Options{NoGz: true, NoArchive: true, SHA256: true, Tampered: []string{crantest.SourceFile(tamper)}},
		cranstub.Root{Current: []crantest.Spec{hello11, tamper}})
	e.stub.SetRoot("broken", cranstub.Options{Broken: true}, cranstub.Root{Current: []crantest.Spec{hello11}})
	e.stub.SetRoot("moving", cranstub.Options{NoArchive: true}, cranstub.Root{Current: []crantest.Spec{hello10}})
	e.repo("cran-remote", "cran")
	e.repo("cran-universe", "universe")
	e.repo("cran-broken", "broken")
	e.repo("cran-moving", "moving")
	e.repo("cran-purge", "cran")
	uploader := catalogueRepos(e)
	markRepos(e)
	reader := fillRepos(e)
	e.start()

	t.Run("R-CRAN-016 the source index is fetched once as PACKAGES.gz and served in its three forms", func(t *testing.T) {
		e := e.at(t)
		plain := e.get("cran-remote", src+"/PACKAGES")
		gz := e.get("cran-remote", src+"/PACKAGES.gz")
		rdsForm := e.get("cran-remote", src+"/PACKAGES.rds")
		if plain.Status != http.StatusOK || gz.Status != http.StatusOK || rdsForm.Status != http.StatusOK {
			t.Fatalf("the forms: %d, %d, %d %s", plain.Status, gz.Status, rdsForm.Status, snippet(plain.Body))
		}
		for _, want := range []string{"Package: acmehello\nVersion: 1.1.0", "Package: acmetool", "Path: 4.7.0/Recommended"} {
			if !bytes.Contains(plain.Body, []byte(want)) {
				t.Errorf("PACKAGES lacks %q:\n%s", want, snippet(plain.Body))
			}
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz.Body))
		if err != nil {
			t.Fatal(err)
		}
		if b, err := io.ReadAll(zr); err != nil || !bytes.Equal(b, plain.Body) {
			t.Errorf("PACKAGES.gz is not PACKAGES (%v)", err)
		}
		if _, err := rds.Read(t.Context(), bytes.NewReader(rdsForm.Body), rds.DefaultLimits()); err != nil {
			t.Errorf("PACKAGES.rds does not read: %v", err)
		}
		if n, m, r := e.requests(cranstub.KindIndex, "/cran/"+src+"/PACKAGES.gz"), e.requests(cranstub.KindIndex, "/cran/"+src+"/PACKAGES"),
			e.requests(cranstub.KindIndexRDS, ""); n != 1 || m != 0 || r != 0 {
			t.Errorf("the upstream was asked %d times for PACKAGES.gz, %d for PACKAGES and %d for PACKAGES.rds, want once and never", n, m, r)
		}
	})

	t.Run("R-CRAN-015 a stale index is revalidated with its ETag", func(t *testing.T) {
		e := e.at(t)
		e.expire("cran-remote")
		if a := e.get("cran-remote", src+"/PACKAGES"); a.Status != http.StatusOK {
			t.Fatalf("PACKAGES: %d", a.Status)
		}
		if n := e.statuses("304", "/cran/"+src+"/PACKAGES.gz"); n != 1 {
			t.Errorf("the upstream answered 304 to %d revalidations, want 1", n)
		}
	})

	t.Run("R-CRAN-015 PACKAGES is read where PACKAGES.gz is 404, once", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("cran-universe", src+"/PACKAGES.gz"); a.Status != http.StatusOK || len(a.Body) == 0 {
				t.Fatalf("PACKAGES.gz: %d", a.Status)
			}
		}
		if n, m := e.requests(cranstub.KindIndex, "/universe/"+src+"/PACKAGES.gz"), e.requests(cranstub.KindIndex, "/universe/"+src+"/PACKAGES"); n != 1 || m != 1 {
			t.Errorf("the upstream was asked %d times for PACKAGES.gz and %d for PACKAGES, want once each", n, m)
		}
	})

	t.Run("R-CRAN-015 a directory the upstream does not serve is 404, remembered", func(t *testing.T) {
		e := e.at(t)
		dir := "bin/macosx/big-sur-arm64/contrib/4.6"
		for range 2 {
			if a := e.get("cran-remote", dir+"/PACKAGES"); a.Status != http.StatusNotFound {
				t.Fatalf("an index the upstream does not have: %d, want 404", a.Status)
			}
		}
		if n := e.requests(cranstub.KindIndex, "/cran/"+dir+"/PACKAGES.gz") + e.requests(cranstub.KindIndex, "/cran/"+dir+"/PACKAGES"); n != 2 {
			t.Errorf("the upstream was asked %d times for the directory's index, want twice (PACKAGES.gz, then PACKAGES)", n)
		}
	})

	t.Run("R-CRAN-015 an index that does not parse is 502", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("cran-broken", src+"/PACKAGES"); a.Status != http.StatusBadGateway {
			t.Errorf("an index that does not parse: %d, want 502 %s", a.Status, snippet(a.Body))
		}
	})

	t.Run("R-CRAN-017 a file is fetched once, held to its MD5sum and recorded", func(t *testing.T) {
		e := e.at(t)
		p := src + "/" + crantest.SourceFile(hello11)
		for range 2 {
			if a := e.get("cran-remote", p); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(hello11)) {
				t.Fatalf("the file: %d %s", a.Status, snippet(a.Body))
			}
		}
		if n := e.requests(cranstub.KindFile, "/cran/"+p); n != 1 {
			t.Errorf("the upstream was asked %d times for the file, want once", n)
		}
		if n, m := e.stored("cran-remote", p), e.rows("cran-remote", src, crantest.SourceFile(hello11)); n != 1 || m != 1 {
			t.Errorf("%d items and %d rows of the file, want one each", n, m)
		}
		e.st.CopiedOut(e.r, e.admin, "cran", "cran-remote", hello11.Name, hello11.Version)
	})

	t.Run("R-CRAN-017 a file whose bytes miss its entry's MD5sum or SHA256 is 502 and not stored", func(t *testing.T) {
		e := e.at(t)
		p := src + "/" + crantest.SourceFile(tamper)
		for _, repo := range []string{"cran-remote", "cran-universe"} {
			if a := e.get(repo, p); a.Status != http.StatusBadGateway {
				t.Errorf("%s: a tampered file: %d, want 502 %s", repo, a.Status, snippet(a.Body))
			}
			if n, m := e.stored(repo, p), e.rows(repo, src, crantest.SourceFile(tamper)); n != 0 || m != 0 {
				t.Errorf("%s: %d items and %d rows of a tampered file, want none", repo, n, m)
			}
		}
		if a := e.get("cran-universe", src+"/"+crantest.SourceFile(hello11)); a.Status != http.StatusOK {
			t.Errorf("a file held to its SHA256: %d %s", a.Status, snippet(a.Body))
		}
	})

	t.Run("R-CRAN-018 an archived file is fetched from Archive/ and stored once at its directory, unchecked", func(t *testing.T) {
		e := e.at(t)
		file := crantest.SourceFile(hello10)
		if a := e.get("cran-remote", src+"/Archive/acmehello/"+file); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(hello10)) {
			t.Fatalf("the archived file: %d %s", a.Status, snippet(a.Body))
		}
		if a := e.get("cran-remote", src+"/"+file); a.Status != http.StatusOK {
			t.Fatalf("the archived file at its directory: %d", a.Status)
		}
		if n := e.requests(cranstub.KindFile, "/"+file); n != 1 {
			t.Errorf("the upstream was asked %d times for the archived file, want once", n)
		}
		if n, m := e.stored("cran-remote", src+"/"+file), e.rows("cran-remote", src, file); n != 1 || m != 1 {
			t.Errorf("%d items and %d rows of the archived file, want one each", n, m)
		}
	})

	t.Run("R-CRAN-016 a file below an entry's Path is fetched there and stored at its directory", func(t *testing.T) {
		e := e.at(t)
		file := crantest.SourceFile(boot)
		if a := e.get("cran-remote", src+"/"+cranstub.Recommend+"/"+file); a.Status != http.StatusOK {
			t.Fatalf("the recommended file: %d %s", a.Status, snippet(a.Body))
		}
		if n := e.requests(cranstub.KindFile, "/cran/"+src+"/"+cranstub.Recommend+"/"+file); n != 1 {
			t.Errorf("the upstream was asked %d times for the file below its Path, want once", n)
		}
		if n := e.rows("cran-remote", src, file); n != 1 {
			t.Errorf("%d rows of the recommended file at src/contrib, want one", n)
		}
	})

	t.Run("R-CRAN-017 a binary is held to its entry", func(t *testing.T) {
		e := e.at(t)
		file := crantest.File(winBin)
		if a := e.get("cran-remote", cranstub.Binaries+"/"+file); a.Status != http.StatusOK {
			t.Fatalf("the binary: %d %s", a.Status, snippet(a.Body))
		}
		if n := e.rows("cran-remote", cranstub.Binaries, file); n != 1 {
			t.Errorf("%d rows of the binary, want one", n)
		}
	})

	t.Run("R-CRAN-018 Meta/archive.rds is the upstream's joined with the stored versions, or the stored ones alone", func(t *testing.T) {
		e := e.at(t)
		a := e.get("cran-remote", src+"/Meta/archive.rds")
		if a.Status != http.StatusOK {
			t.Fatalf("archive.rds: %d %s", a.Status, snippet(a.Body))
		}
		if got := archived(t, a.Body); len(got) != 1 || got[0] != "acmehello/"+crantest.SourceFile(hello10) {
			t.Errorf("archive.rds of the remote lists %v, want the upstream's acmehello 1.0.0", got)
		}
		if a := e.get("cran-universe", src+"/Meta/archive.rds"); a.Status != http.StatusOK || len(archived(t, a.Body)) != 0 {
			t.Errorf("archive.rds of an upstream without it: %d, want an empty list", a.Status)
		}
		if a := e.get("cran-moving", src+"/"+crantest.SourceFile(hello10)); a.Status != http.StatusOK {
			t.Fatalf("the current file: %d", a.Status)
		}
		e.stub.SetRoot("moving", cranstub.Options{NoArchive: true}, cranstub.Root{Current: []crantest.Spec{hello11}})
		e.expire("cran-moving")
		a = e.get("cran-moving", src+"/Meta/archive.rds")
		if got := archived(t, a.Body); len(got) != 1 || got[0] != "acmehello/"+crantest.SourceFile(hello10) {
			t.Errorf("archive.rds after the upstream moved on lists %v, want the stored acmehello 1.0.0", got)
		}
	})

	catalogueCases(t, e, uploader)
	markCase(t, e)
	fillCase(t, e, reader)

	t.Run("R-REPO-048 another upstream address drops the stored index with the update", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("cran-moving", src+"/PACKAGES"); a.Status != http.StatusOK {
			t.Fatalf("PACKAGES: %d", a.Status)
		}
		e.st.NamesAfterMove(e.r, e.admin, "cran-moving", formats.NameQuery{
			Remote: formats.RepoRef{ID: e.repoID("cran-moving"), Format: "cran"}, Name: "acmenowhere",
		}, testenv.NameNotServed, func() testenv.Answer { return e.get("cran-moving", src+"/"+crantest.SourceFile(hello11)) })
	})

	t.Run("R-CRAN-015 the purge of a restore empties a remote's cache, and the next request fetches again", func(t *testing.T) {
		e := e.at(t)
		p := src + "/" + crantest.SourceFile(tool)
		if a := e.get("cran-purge", p); a.Status != http.StatusOK {
			t.Fatalf("the file: %d", a.Status)
		}
		purgeAndRefetch(t, e, "cran-purge", "cran", p)
	})
}
