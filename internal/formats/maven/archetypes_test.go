package maven

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
)

// archetypeJAR is a JAR of about 150 bytes that holds an archetype's descriptor.
func archetypeJAR() []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	if _, err := z.Create("META-INF/maven/archetype-metadata.xml"); err != nil {
		panic(err)
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// describedPOM is a version's POM with a packaging and a description.
func describedPOM(group, artifact, version, packaging, description string) []byte {
	return bytes.Replace(pomOf(group, artifact, version), []byte("  <dependencies>"),
		[]byte("  <packaging>"+packaging+"</packaging><description>"+description+"</description>\n  <dependencies>"), 1)
}

// archetypeRelease is a seed step: a release of an archetype, its JAR and its POM of packaging jar with the description.
func archetypeRelease(group, artifact, version, description string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		p := folderOf(group, artifact, version) + "/" + artifact + "-" + version
		if err := deployed(p+".jar", archetypeJAR())(h); err != nil {
			return err
		}
		return deployed(p+".pom", describedPOM(group, artifact, version, "jar", description))(h)
	}
}

func seeded(t *testing.T, h *formattest.Host, seeds ...func(*formattest.Host) error) {
	t.Helper()
	for _, seed := range seeds {
		if err := seed(h); err != nil {
			t.Fatal(err)
		}
	}
}

// listed reads the catalogue in a body as "g:a:v" and " = description" where an entry has one.
func listed(t *testing.T, body []byte) []string {
	t.Helper()
	var out []string
	err := archetypes.Read(context.Background(), bytes.NewReader(body), archetypes.Limits{}, func(e archetypes.Entry) error {
		s := e.GroupID + ":" + e.ArtifactID + ":" + e.Version
		if e.Description != "" {
			s += " = " + e.Description
		}
		out = append(out, s)
		return nil
	})
	if err != nil {
		t.Fatalf("%v:\n%s", err, body)
	}
	return out
}

// wantArchetypes holds the host's catalogue to the entries, or to the one 404 for none.
func wantArchetypes(t *testing.T, h *formattest.Host, want ...string) *formattest.Response {
	t.Helper()
	r, err := get(h, archetypes.Name)
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		if r.Code != http.StatusNotFound || r.Body.String() != "not_found: The resource does not exist." {
			t.Fatalf("GET %s = %d %q, want the one 404", archetypes.Name, r.Code, r.Body)
		}
		return r
	}
	if r.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %q, want 200", archetypes.Name, r.Code, r.Body)
	}
	if got := listed(t, r.Body.Bytes()); !slices.Equal(got, want) {
		t.Fatalf("the catalogue lists\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return r
}

// TestR_MVN_4900_ALocalListsTheArchetypesItHolds: the descriptor in the JAR makes an archetype and not the POM's packaging; an artifact's
// versions stand newest first, a snapshot version once whatever its builds, a description on one line; the checksum files are the digests
// of the same bytes, the ETag their SHA-256, If-None-Match answers 304 and HEAD no body; a removed JAR leaves the list and its restore
// brings it back; a repository without an archetype answers 404. Unit through the routes over the twin; JARs of 150 bytes; milliseconds.
func TestR_MVN_4900_ALocalListsTheArchetypesItHolds(t *testing.T) {
	h := newHost()
	seeded(t, h, release("org.acme", "lib", "1.0"),
		deployed("org/acme/named/1.0/named-1.0.jar", jarOf("no descriptor")),
		deployed("org/acme/named/1.0/named-1.0.pom", describedPOM("org.acme", "named", "1.0", "maven-archetype", "no archetype")))
	wantArchetypes(t, h)

	seeded(t, h, archetypeRelease("org.acme", "service", "1.9", ""), archetypeRelease("org.acme", "service", "1.10", "A service\n    with &lt;REST&gt;"),
		archetypeRelease("org.acme", "service", "1.10-rc1", ""), archetypeRelease("com.example", "site", "2.0", "A site"))
	for _, b := range []string{"20261212.090000-6", "20261213.101500-7"} {
		seeded(t, h, deployed("org/acme/tool/4.3-SNAPSHOT/tool-4.3-"+b+".jar", archetypeJAR()))
	}
	want := []string{
		"com.example:site:2.0 = A site", "org.acme:service:1.10 = A service with <REST>", "org.acme:service:1.10-rc1", "org.acme:service:1.9",
		"org.acme:tool:4.3-SNAPSHOT",
	}
	r := wantArchetypes(t, h, want...)
	assertDocument(t, h, archetypes.Name, bytes.Clone(r.Body.Bytes()))
	sum := sha256.Sum256(r.Body.Bytes())
	if etag := r.Header().Get("ETag"); etag != `"`+hex.EncodeToString(sum[:])+`"` || string(read(t, h, archetypes.Name+".sha256")) != hex.EncodeToString(sum[:]) {
		t.Errorf("the ETag is %s, the .sha256 %s; want the body's SHA-256 %x", etag, read(t, h, archetypes.Name+".sha256"), sum)
	}
	if r.Header().Get("Content-Type") != documentType || r.Header().Get("Cache-Control") != documentCacheControl {
		t.Errorf("the headers are %v", r.Header())
	}
	head, err := h.Serve(context.Background(), http.MethodHead, archetypes.Name, nil, false)
	if err != nil || head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Length") != fmt.Sprint(r.Body.Len()) {
		t.Errorf("HEAD = %d, %d bytes, %v, %v", head.Code, head.Body.Len(), head.Header(), err)
	}

	const jar = "org/acme/service/1.10/service-1.10.jar"
	if err := h.Remove(context.Background(), nil, "trash", jar); err != nil {
		t.Fatal(err)
	}
	wantArchetypes(t, h, slices.Delete(slices.Clone(want), 1, 2)...)
	if err := h.Restore(context.Background(), nil, jar); err != nil {
		t.Fatal(err)
	}
	wantArchetypes(t, h, want...)
}

// TestR_MVN_4900_ACatalogueListsWhatTheCallerMayFetch: a caller whose grants read one package is shown its archetypes, one who may read a
// version's JAR and not its POM is not shown it, and one who reads nothing gets the one 404; an endpoint's rules list the versions they
// expose. Unit through the routes over the twin; JARs of 150 bytes; milliseconds.
func TestR_MVN_4900_ACatalogueListsWhatTheCallerMayFetch(t *testing.T) {
	var allow func(t formats.Target) bool
	o := hostOptions()
	o.Allow = func(t formats.Target) error {
		if allow == nil || !slices.Contains(t.Actions, formats.ActionRead) || allow(t) {
			return nil
		}
		return authz.NotFound()
	}
	h := newHostOf(o)
	seeded(t, h, archetypeRelease("org.acme", "a", "1.0", ""), archetypeRelease("org.acme", "a", "2.0", ""), archetypeRelease("org.acme", "b", "1.0", ""))
	wantArchetypes(t, h, "org.acme:a:2.0", "org.acme:a:1.0", "org.acme:b:1.0")
	allow = func(t formats.Target) bool { return t.Package == "org.acme:b" || t.Package == "" && t.Path == "" }
	wantArchetypes(t, h, "org.acme:b:1.0")
	allow = func(t formats.Target) bool { return t.Path != "org/acme/a/2.0/a-2.0.pom" }
	wantArchetypes(t, h, "org.acme:a:1.0", "org.acme:b:1.0")
	allow = func(formats.Target) bool { return false }
	wantArchetypes(t, h)
	allow = nil
	h.UseEndpoint(t, customers, packagesInRange("[1.0,2.0)", "org.acme:a"))
	wantArchetypes(t, h, "org.acme:a:1.0")
	h.UseEndpoint(t, customers, packagesInRange("", "org.acme:none"))
	wantArchetypes(t, h)
}

// TestR_MVN_4900_ALargeCatalogueIsSentAsItIsRendered: a catalogue past the bytes pass 1 keeps is rendered again as it is sent, over several
// pages of rows; one that changed between the passes is broken off and never ends as the announced one. Unit; 3,000 rows in the twin, a
// catalogue of 460 KB; about 0.1 s.
func TestR_MVN_4900_ALargeCatalogueIsSentAsItIsRendered(t *testing.T) {
	h := newHost()
	tw := twinOf(h)
	add := func(i int) {
		a, v := fmt.Sprintf("archetype-%04d", i/3), fmt.Sprintf("1.%d", i%3)
		p := folderOf("org.acme", a, v) + "/" + a + "-" + v + ".jar"
		if err := tw.PutFile(context.Background(), nil, rows.File{
			RepoID: h.Ref().ID, Path: p, GroupID: "org.acme", ArtifactID: a, Version: v, Extension: "jar", Archetype: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3000 {
		add(i)
	}
	r, err := get(h, archetypes.Name)
	if err != nil || r.Code != http.StatusOK || r.Body.Len() <= archetypeBuffer {
		t.Fatalf("%d with %d bytes, %v; want more than %d", r.Code, r.Body.Len(), err, archetypeBuffer)
	}
	got := listed(t, r.Body.Bytes())
	if len(got) != 3000 || got[0] != "org.acme:archetype-0000:1.2" || got[2999] != "org.acme:archetype-0999:1.0" {
		t.Errorf("%d entries from %s to %s", len(got), got[0], got[len(got)-1])
	}
	if sum := sha256.Sum256(r.Body.Bytes()); r.Header().Get("ETag") != `"`+hex.EncodeToString(sum[:])+`"` || r.Header().Get("Content-Length") != fmt.Sprint(r.Body.Len()) {
		t.Errorf("the headers %v do not name the %d bytes sent", r.Header(), r.Body.Len())
	}

	for name, change := range map[string]func(){
		"another archetype": func() { add(3000) },
		"one of the same length less": func() {
			k := at("org/acme/archetype-0999/1.0/archetype-0999-1.0.jar")
			f := tw.files[k]
			f.Version = "1.7"
			tw.files[k] = f
		},
	} {
		src := func(ctx context.Context, emit func(archetypes.Entry) error) error {
			rq, err := h.NewRequest(ctx, http.MethodGet, archetypes.Name, nil)
			if err != nil {
				return err
			}
			return (&archetypePart{rq: rq}).held(ctx, tw, emit)
		}
		first, err := renderArchetypes(context.Background(), src, "")
		if err != nil {
			t.Fatal(err)
		}
		change()
		var sent bytes.Buffer
		s := &sameBytes{w: &sent, want: first, h: sha256.New()}
		if _, err = writeArchetypes(context.Background(), src, s); err == nil {
			err = s.close()
		}
		if err == nil || int64(sent.Len()) >= first.size {
			t.Errorf("%s between the passes: %d of %d bytes sent, %v; want an answer broken off", name, sent.Len(), first.size, err)
		}
	}
}
