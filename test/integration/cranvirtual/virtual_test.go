//go:build integration

package cranvirtual

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/test/cranstub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The packages: the stub's and the local's.
var (
	hello09 = crantest.Source("acmehello", "0.9.0")
	hello10 = crantest.Source("acmehello", "1.0.0")
	hello11 = crantest.Source("acmehello", "1.1.0")
	hello12 = crantest.Source("acmehello", "1.2.0")
	tool    = crantest.Source("acmetool", "2.0.0")
	toolOld = crantest.Source("acmetool", "1.0.0")
	extra   = crantest.Source("acmeextra", "1.0.0")
	claim   = crantest.Source(claimed, "1.0.0")
	boot    = crantest.Source("acmeboot", "1.3-32")
)

const src = cranstub.Sources

// listed reads a PACKAGES answer as "<name> <version>[ <path>]" per entry, in its order.
func listed(t *testing.T, a []byte) []string {
	t.Helper()
	var out []string
	for rec := range strings.SplitSeq(strings.TrimSpace(string(a)), "\n\n") {
		var name, version, path string
		for line := range strings.SplitSeq(rec, "\n") {
			k, v, _ := strings.Cut(line, ": ")
			switch k {
			case "Package":
				name = v
			case "Version":
				version = v
			case "Path":
				path = " " + v
			}
		}
		if name != "" {
			out = append(out, name+" "+version+path)
		}
	}
	return out
}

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

// Integration, area cranvirtual: one installation, the stub's root of five names (one below a Path, one archived version), a local that
// claims a name it does not hold, a virtual repository over the two with the local as its deployment target and one without a target;
// packages of 300 to 700 bytes (R-CRAN-020, R-CRAN-021). The stub's counts show the index read once and a file asked only of the member
// that serves it, never for a name the local holds or claims.
func TestR_CRAN_020_AVirtualRepositoryMergesItsMembers(t *testing.T) {
	e := newEnv(t, func(s *cranstub.Server) {
		s.SetRoot("cran", cranstub.Options{}, cranstub.Root{
			Current: []crantest.Spec{hello11, tool, claim, extra}, Recommended: []crantest.Spec{boot}, Archived: []crantest.Spec{toolOld},
		})
	})

	t.Run("an upload through the virtual repository lands in its deployment target", func(t *testing.T) {
		e := e.at(t)
		for _, s := range []crantest.Spec{hello09, hello10} {
			p := src + "/" + crantest.SourceFile(s)
			if a := e.put(all, p, crantest.Build(s)); a.Status != http.StatusCreated || !strings.Contains(string(a.Body), " is in "+local+" at "+p) {
				t.Fatalf("upload of %s: %d %s", p, a.Status, snippet(a.Body))
			}
		}
	})

	var etag string
	t.Run("the index takes each name from the first member that holds it", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.admin, all, src+"/PACKAGES")
		want := []string{"acmeboot 1.3-32 4.7.0/Recommended", "acmeextra 1.0.0", "acmehello 1.0.0", "acmetool 2.0.0"}
		if got := listed(t, a.Body); a.Status != http.StatusOK || !slices.Equal(got, want) {
			t.Fatalf("got %d %q, want %q", a.Status, got, want)
		}
		if etag = a.Header.Get("ETag"); etag == "" || a.Header.Get("Cache-Status") != "" {
			t.Fatalf("ETag %q, Cache-Status %q", etag, a.Header.Get("Cache-Status"))
		}
		if a := e.get(e.admin, all, src+"/PACKAGES", "If-None-Match", etag); a.Status != http.StatusNotModified {
			t.Fatalf("a revalidation with the ETag: %d", a.Status)
		}
		if gz := e.get(e.admin, all, src+"/PACKAGES.gz"); gz.Status != http.StatusOK {
			t.Fatalf("PACKAGES.gz: %d", gz.Status)
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == cranstub.KindIndex }); n != 1 {
			t.Fatalf("the stub's index was asked %d times, want 1", n)
		}
	})

	t.Run("a file comes from the member that lists it", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct {
			p    string
			s    crantest.Spec
			from string
		}{
			{src + "/" + crantest.SourceFile(hello10), hello10, local},
			{src + "/" + crantest.SourceFile(tool), tool, remote},
			{src + "/" + cranstub.Recommend + "/" + crantest.SourceFile(boot), boot, remote},
		} {
			a := e.get(e.admin, all, c.p)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(c.s)) ||
				!strings.HasSuffix(a.Header.Get("Quader-Resolved-From"), c.from) {
				t.Fatalf("%s: %d from %q, want the file from %s", c.p, a.Status, a.Header.Get("Quader-Resolved-From"), c.from)
			}
		}
		if n := e.files(crantest.SourceFile(hello10)); n != 0 {
			t.Fatalf("the stub was asked %d times for the local's file", n)
		}
	})

	t.Run("a name the local holds or claims is never asked of the remote", func(t *testing.T) {
		e := e.at(t)
		for _, s := range []crantest.Spec{hello11, claim} {
			f := crantest.SourceFile(s)
			if a := e.get(e.admin, all, src+"/"+f); a.Status != http.StatusNotFound || e.files(f) != 0 {
				t.Fatalf("%s: got %d, the stub asked %d times; want 404 and none", f, a.Status, e.files(f))
			}
		}
	})

	t.Run("archive.rds takes each name from the member the index took it from", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.admin, all, src+"/Meta/archive.rds")
		want := []string{"acmehello/" + crantest.SourceFile(hello09), "acmetool/" + crantest.SourceFile(toolOld)}
		if got := archived(t, a.Body); a.Status != http.StatusOK || !slices.Equal(got, want) {
			t.Fatalf("got %d %q, want %q", a.Status, got, want)
		}
		for _, c := range []struct {
			s    crantest.Spec
			from string
		}{{hello09, local}, {toolOld, remote}} {
			p := src + "/Archive/" + c.s.Name + "/" + crantest.SourceFile(c.s)
			a := e.get(e.admin, all, p)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(c.s)) ||
				!strings.HasSuffix(a.Header.Get("Quader-Resolved-From"), c.from) {
				t.Fatalf("%s: %d from %q, want %s", p, a.Status, a.Header.Get("Quader-Resolved-From"), c.from)
			}
		}
	})

	t.Run("an upload through the virtual repository is in its next index", func(t *testing.T) {
		e := e.at(t)
		p := src + "/" + crantest.SourceFile(hello12)
		if a := e.put(all, p, crantest.Build(hello12)); a.Status != http.StatusCreated {
			t.Fatalf("upload: %d %s", a.Status, snippet(a.Body))
		}
		a := e.get(e.admin, all, src+"/PACKAGES", "If-None-Match", etag)
		if got := listed(t, a.Body); a.Status != http.StatusOK || !slices.Contains(got, "acmehello 1.2.0") {
			t.Fatalf("got %d %q, want acmehello 1.2.0", a.Status, got)
		}
	})

	t.Run("a claim set after the merge was kept takes effect without a member's change", func(t *testing.T) {
		e := e.at(t)
		claims := map[string]any{"claims": []any{
			map[string]any{"pattern": claimed, "scope": "members"}, map[string]any{"pattern": extra.Name, "scope": "members"},
		}}
		if a := e.st.Do(e.r, http.MethodPut, "/api/v1/projects/"+project+"/repositories/"+local+"/claims", e.admin, claims,
			"If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the claim: %d %s", a.Status, snippet(a.Body))
		}
		// The claim reaches the replica's claim index through the change feed, within a moment.
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			a := e.get(e.admin, all, src+"/PACKAGES")
			got := listed(t, a.Body)
			if a.Status == http.StatusOK && !slices.Contains(got, "acmeextra 1.0.0") {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("got %d %q, want no acmeextra under the claim", a.Status, got)
			}
		}
	})

	t.Run("a reader who may not fill the remote sees what it stores", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.reader, all, src+"/PACKAGES")
		want := []string{"acmeboot 1.3-32 4.7.0/Recommended", "acmehello 1.2.0", "acmetool 2.0.0"}
		if got := listed(t, a.Body); a.Status != http.StatusOK || !slices.Equal(got, want) {
			t.Fatalf("got %d %q, want %q", a.Status, got, want)
		}
		if a := e.get(e.reader, all, src+"/"+crantest.SourceFile(extra)); a.Status != http.StatusNotFound {
			t.Fatalf("a file the remote does not store: %d", a.Status)
		}
		if a := e.get(e.reader, all, src+"/"+crantest.SourceFile(tool)); a.Status != http.StatusOK || !bytes.Equal(a.Body, crantest.Build(tool)) {
			t.Fatalf("a file the remote stores: %d", a.Status)
		}
		if n := e.files(crantest.SourceFile(extra)); n != 0 {
			t.Fatalf("the stub was asked %d times for a file on the reader's behalf", n)
		}
	})

	t.Run("a virtual repository without a deployment target refuses an upload", func(t *testing.T) {
		e := e.at(t)
		p := src + "/" + crantest.SourceFile(extra)
		a := e.put(bare, p, crantest.Build(extra))
		want := "no_deploy_target: " + bare + " has no deployment target; upload to a local repository."
		if a.Status != http.StatusMethodNotAllowed || strings.TrimSpace(string(a.Body)) != want {
			t.Fatalf("got %d %q, want 405 %q", a.Status, a.Body, want)
		}
	})

	t.Run("a package the virtual repository's exclude pattern refuses is neither listed nor served", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+all, e.admin, map[string]any{"excludePatterns": []string{"acmeh*"}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the pattern: %d %s", a.Status, snippet(a.Body))
		}
		want := []string{"acmeboot 1.3-32 4.7.0/Recommended", "acmetool 2.0.0"}
		a := e.get(e.admin, all, src+"/PACKAGES")
		for deadline := time.Now().Add(10 * time.Second); !slices.Equal(listed(t, a.Body), want) && time.Now().Before(deadline); a = e.get(e.admin, all, src+"/PACKAGES") {
			time.Sleep(100 * time.Millisecond)
		}
		if got := listed(t, a.Body); a.Status != http.StatusOK || !slices.Equal(got, want) {
			t.Errorf("got %d %q, want %q", a.Status, got, want)
		}
		for s, code := range map[*crantest.Spec]int{&hello12: http.StatusNotFound, &tool: http.StatusOK} {
			if a := e.get(e.admin, all, src+"/"+crantest.SourceFile(*s)); a.Status != code {
				t.Errorf("%s: %d, want %d", s.Name, a.Status, code)
			}
		}
	})
}
