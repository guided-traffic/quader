package helm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// indexDoc is what a test reads of an index: the entries by chart, each with the fields Helm compares.
type indexDoc struct {
	APIVersion string `yaml:"apiVersion"`
	Entries    map[string][]struct {
		Version string   `yaml:"version"`
		Digest  string   `yaml:"digest"`
		URLs    []string `yaml:"urls"`
	} `yaml:"entries"`
	ServerInfo struct {
		ContextPath string `yaml:"contextPath"`
	} `yaml:"serverInfo"`
}

func getIndex(t *testing.T, h *formattest.Host, header ...string) (*formattest.Response, indexDoc) {
	t.Helper()
	r, err := h.Serve(context.Background(), http.MethodGet, fileIndex, nil, false, func(r *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc indexDoc
	if r.Code == http.StatusOK {
		if err := yaml.Unmarshal(r.Body.Bytes(), &doc); err != nil {
			t.Fatalf("the index does not read: %v\n%s", err, r.Body)
		}
	}
	return r, doc
}

func entryVersions(doc indexDoc, name string) []string {
	var out []string
	for _, e := range doc.Entries[name] {
		out = append(out, e.Version)
	}
	return out
}

// TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository: the index lists the live versions by chart, each chart's versions in R-HELM-004's
// order with the archive's URL and digest; it carries the headers of R-HELM-006, a matching If-None-Match answers 304, a removal through
// the chart repository API drops the version and moves the ETag, and a caller whose read excludes a chart's archives does not see it
// (R-HELM-007, R-AUTHZ-016). Milliseconds; archives of a few hundred bytes.
func TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository(t *testing.T) {
	ctx := context.Background()
	h := newHost()
	for _, s := range []func(*formattest.Host) error{push("nginx", "1.0.0"), push("nginx", "1.10.0"), push("nginx", "1.2.0-rc.1"), push("redis", "7.0.0")} {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	r, doc := getIndex(t, h)
	if r.Code != http.StatusOK || doc.APIVersion != "v1" {
		t.Fatalf("index: %d %s", r.Code, r.Body)
	}
	if got := strings.Join(entryVersions(doc, "nginx"), " "); got != "1.10.0 1.2.0-rc.1 1.0.0" {
		t.Fatalf("nginx's versions are %q, want R-HELM-004's order", got)
	}
	sum := sha256.Sum256(chartOf("redis", "7.0.0", "7.0.0"))
	if e := doc.Entries["redis"]; len(e) != 1 || e[0].Digest != hex.EncodeToString(sum[:]) || e[0].URLs[0] != "charts/redis/redis-7.0.0.tgz" {
		t.Fatalf("redis's entry is %+v", e)
	}
	if doc.ServerInfo.ContextPath == "" || strings.HasSuffix(doc.ServerInfo.ContextPath, "/") && doc.ServerInfo.ContextPath != "/" {
		t.Fatalf("serverInfo.contextPath is %q", doc.ServerInfo.ContextPath)
	}
	hd := r.Header()
	etag := hd.Get("ETag")
	if hd.Get("Content-Type") != mediaIndex || hd.Get("Cache-Control") != indexCacheControl || !strings.HasPrefix(etag, `"`) || hd.Get("Last-Modified") == "" {
		t.Fatalf("headers %v", hd)
	}
	if r, _ := getIndex(t, h, "If-None-Match", etag); r.Code != http.StatusNotModified || r.Header().Get("ETag") != etag || r.Body.Len() != 0 {
		t.Fatalf("If-None-Match of the ETag: %d %q", r.Code, r.Body)
	}
	// R-ARCH-012: the index is keyed by serving_version, which a changed description leaves.
	h.Repo().Version++
	if r, _ := getIndex(t, h, "If-None-Match", etag); r.Code != http.StatusNotModified {
		t.Fatalf("after config_version alone rose: %d, want 304", r.Code)
	}
	h.Repo().Serving++
	if r, _ := getIndex(t, h, "If-None-Match", etag); r.Code != http.StatusOK || r.Header().Get("ETag") == etag {
		t.Fatalf("after serving_version rose: %d %q", r.Code, r.Header().Get("ETag"))
	}
	h.Repo().Serving--

	del, err := h.Serve(ctx, http.MethodDelete, pathDeletePrefix+"nginx/1.10.0", nil, false)
	wantAnswer(t, del, err, http.StatusOK, "")
	if del.Body.String() != deleted {
		t.Fatalf("the delete answers %q", del.Body)
	}
	r, doc = getIndex(t, h, "If-None-Match", etag)
	if r.Code != http.StatusOK || r.Header().Get("ETag") == etag || strings.Join(entryVersions(doc, "nginx"), " ") != "1.2.0-rc.1 1.0.0" {
		t.Fatalf("after the delete: %d, ETag %q, nginx %v", r.Code, r.Header().Get("ETag"), entryVersions(doc, "nginx"))
	}

	// A caller who may not read redis's archives: the index leaves it out, and its validator follows what that caller sees.
	o := hostOptions()
	o.Allow = func(t formats.Target) error {
		if strings.HasPrefix(t.Path, "charts/redis/") && slices.Contains(t.Actions, formats.ActionRead) {
			return errs.E(errs.NotFound, errs.CodeNotFound, "not found")
		}
		return nil
	}
	h = formattest.NewHost(New(), o)
	for _, s := range []func(*formattest.Host) error{push("nginx", "1.0.0"), push("redis", "7.0.0")} {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	r, doc = getIndex(t, h)
	if r.Code != http.StatusOK || len(doc.Entries) != 1 || len(doc.Entries["nginx"]) != 1 {
		t.Fatalf("the filtered index: %d %s", r.Code, r.Body)
	}
	if r2, _ := getIndex(t, h, "If-None-Match", r.Header().Get("ETag")); r2.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match of the filtered index's ETag: %d", r2.Code)
	}
}

// shapeResolver answers the read scope's shape from shape and the rest of the scope from the kit's, so that one host serves a reader of
// the whole repository and a reader of some charts in turn.
type shapeResolver struct {
	proceedResolver
	shape *formats.ReadShape
}

func (r shapeResolver) ReadScope(ctx context.Context, rq *formats.Request, repos []qname.Repo) (formats.ReadScope, error) {
	s, err := r.proceedResolver.ReadScope(ctx, rq, repos)
	return shapeScope{ReadScope: s, shape: *r.shape}, err
}

type shapeScope struct {
	formats.ReadScope
	shape formats.ReadShape
}

func (s shapeScope) Shape(qname.Repo) formats.ReadShape { return s.shape }

// generatedOf is the index's `generated`.
func generatedOf(t *testing.T, r *formattest.Response) string {
	t.Helper()
	var doc struct {
		Generated string `yaml:"generated"`
	}
	if err := yaml.Unmarshal(r.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Generated
}

// TestR_HELM_006_ACallerWhoReadsSomeChartsGetsTheIndexOfThose: a caller whose grants name the chart nginx reads the index, which names
// nginx and nothing of redis: no entry, no name, and a `generated`, Last-Modified and ETag that a redis upload or removal does not move
// (Q-HELM-43, Q-HELM-44). Its rendering is never the rendition a reader of the whole repository is served from, in either order, and its
// read is decided once without a package, so the index belongs to no chart (R-BAS-081). A caller who reads no chart gets 404, and a
// provenance file stays its chart's. Unit, archives of a few hundred bytes, milliseconds.
func TestR_HELM_006_ACallerWhoReadsSomeChartsGetsTheIndexOfThose(t *testing.T) {
	ctx := context.Background()
	shape, onlyNginx := formats.ReadAll, false
	o := hostOptions()
	o.Resolver = shapeResolver{shape: &shape}
	o.Allow = func(tg formats.Target) error {
		other := tg.Package != "nginx" && (tg.Package != "" || tg.Path != "")
		if onlyNginx && other && slices.Contains(tg.Actions, formats.ActionRead) {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The caller may not read the chart.")
		}
		return nil
	}
	h := formattest.NewHost(New(), o)
	for _, s := range []func(*formattest.Host) error{pushSigned("nginx", "1.0.0"), pushSigned("redis", "7.0.0")} {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	asFull := func() { shape, onlyNginx = formats.ReadAll, false }
	asNarrow := func() { shape, onlyNginx = formats.ReadRows, true }

	// The reader of the whole repository first: its rendition is kept.
	full, doc := getIndex(t, h)
	if full.Code != http.StatusOK || len(doc.Entries["redis"]) != 1 {
		t.Fatalf("the whole index: %d %s", full.Code, full.Body)
	}

	asNarrow()
	r, doc := getIndex(t, h)
	if r.Code != http.StatusOK || len(doc.Entries) != 1 || len(doc.Entries["nginx"]) != 1 || strings.Contains(r.Body.String(), "redis") {
		t.Fatalf("the index of a reader of nginx: %d %s", r.Code, r.Body)
	}
	etag, modified, generated := r.Header().Get("ETag"), r.Header().Get("Last-Modified"), generatedOf(t, r)
	if etag == full.Header().Get("ETag") {
		t.Fatal("a reader of nginx is validated by the whole index's ETag")
	}
	nginx := ArchivePath("nginx", "1.0.0")
	var created struct {
		Entries map[string][]struct {
			Created string `yaml:"created"`
		} `yaml:"entries"`
	}
	if err := yaml.Unmarshal(r.Body.Bytes(), &created); err != nil || generated != created.Entries["nginx"][0].Created {
		t.Fatalf("generated %q, want nginx's created %v (%v)", generated, created.Entries["nginx"], err)
	}
	var shared bool
	for _, d := range h.Decisions() {
		shared = shared || d.Via == "Authorize" && d.Package == "" && d.Path == ""
	}
	if !shared {
		t.Errorf("no read was decided without a package, so the index would belong to a chart: %+v", h.Decisions())
	}

	// A provenance file is its chart's.
	for p, want := range map[string]int{nginx + suffixProvenance: http.StatusOK, ArchivePath("redis", "7.0.0") + suffixProvenance: http.StatusNotFound} {
		if r, err := h.Serve(ctx, http.MethodGet, p, nil, false); err != nil || r.Code != want {
			t.Errorf("GET %s: %v %d, want %d", p, err, r.Code, want)
		}
	}

	// A version of redis comes and one goes: nothing of what the reader of nginx sees moves.
	if err := push("redis", "7.1.0")(h); err != nil {
		t.Fatal(err)
	}
	del, err := h.Serve(ctx, http.MethodDelete, pathDeletePrefix+"redis/7.0.0", nil, false)
	wantAnswer(t, del, err, http.StatusOK, "")
	r, _ = getIndex(t, h, "If-None-Match", etag)
	if r.Code != http.StatusNotModified || r.Header().Get("ETag") != etag || r.Header().Get("Last-Modified") != modified {
		t.Fatalf("after redis moved: %d, ETag %q, Last-Modified %q; want 304, %q, %q", r.Code, r.Header().Get("ETag"),
			r.Header().Get("Last-Modified"), etag, modified)
	}
	if r, _ := getIndex(t, h); generatedOf(t, r) != generated {
		t.Errorf("after redis moved generated is %q, want %q", generatedOf(t, r), generated)
	}

	// The reader of the whole repository again: redis 7.1.0 and not the narrow rendering.
	asFull()
	if _, doc := getIndex(t, h); len(doc.Entries["redis"]) != 1 || doc.Entries["redis"][0].Version != "7.1.0" {
		t.Fatalf("the whole index after the narrow reader: %+v", doc.Entries)
	}
	asNarrow()
	if r, doc := getIndex(t, h); len(doc.Entries) != 1 || r.Header().Get("ETag") != etag {
		t.Fatalf("the reader of nginx after the whole index: %+v, ETag %q", doc.Entries, r.Header().Get("ETag"))
	}

	// A caller who reads no chart of the repository.
	shape = formats.ReadNone
	if r, _ := getIndex(t, h); r.Code != http.StatusNotFound {
		t.Errorf("a caller who reads no chart: %d, want 404", r.Code)
	}
}

// TestR_HELM_006_TheIndexOfAnEmptyRepository: `entries: {}`, which `helm repo add` takes, with an ETag and no Last-Modified. Milliseconds.
func TestR_HELM_006_TheIndexOfAnEmptyRepository(t *testing.T) {
	r, doc := getIndex(t, newHost())
	if r.Code != http.StatusOK || doc.APIVersion != "v1" || len(doc.Entries) != 0 || !strings.Contains(r.Body.String(), "entries: {}") {
		t.Fatalf("the empty index: %d %s", r.Code, r.Body)
	}
	if r.Header().Get("ETag") == "" || r.Header().Get("Last-Modified") != "" {
		t.Fatalf("headers %v", r.Header())
	}
}

// TestR_HELM_012_TheRemovalThroughTheChartRepositoryAPI: DELETE api/charts/<name>/<version> takes the archive and its provenance file, by
// the version as the address writes it or in any spelling of its canonical form; a version the repository does not hold is 404, and so
// is one removed already. Milliseconds.
func TestR_HELM_012_TheRemovalThroughTheChartRepositoryAPI(t *testing.T) {
	ctx := context.Background()
	h := newHost()
	if err := pushSigned("nginx", "1.0.0")(h); err != nil {
		t.Fatal(err)
	}
	archive := ArchivePath("nginx", "1.0.0")
	if !stored(t, h, archive) || !stored(t, h, archive+suffixProvenance) {
		t.Fatal("the upload with its provenance file did not store both")
	}
	r, err := h.Serve(ctx, http.MethodDelete, pathDeletePrefix+"nginx/v1.0.0", nil, false)
	wantAnswer(t, r, err, http.StatusOK, "")
	if stored(t, h, archive) || stored(t, h, archive+suffixProvenance) {
		t.Fatal("the delete left the archive or its provenance file")
	}
	for _, p := range []string{"nginx/1.0.0", "nginx/2.0.0", "other/1.0.0"} {
		r, err := h.Serve(ctx, http.MethodDelete, pathDeletePrefix+p, nil, false)
		wantAnswer(t, r, err, http.StatusNotFound, errs.DetailNotFound)
	}
}

// TestR_HELM_023_R_HELM_008_AProvenanceFile: api/prov stores a provenance file for a held version once (201, then 409), refuses one for a
// version the repository does not hold (404) and one that names other bytes (400); a PUT through /files/ beside the archive takes the same
// road; the stored file is served as text with the archive's caching, and a version without one answers 404 (R-HELM-008, R-HELM-009,
// R-HELM-010, R-HELM-011). Milliseconds; one Ed25519 key made in the test.
func TestR_HELM_023_R_HELM_008_AProvenanceFile(t *testing.T) {
	ctx := context.Background()
	h := newHost()
	for _, s := range []func(*formattest.Host) error{push("nginx", "1.0.0"), push("nginx", "1.1.0")} {
		if err := s(h); err != nil {
			t.Fatal(err)
		}
	}
	prov := provFor("nginx", "1.0.0", chartOf("nginx", "1.0.0", "1.0.0"))
	r, err := postProv(h, prov)
	wantAnswer(t, r, err, http.StatusCreated, "")
	r, err = postProv(h, prov)
	wantAnswer(t, r, err, http.StatusConflict, "published once")
	r, err = postProv(h, provFor("nginx", "3.0.0", chartOf("nginx", "3.0.0", "x")))
	wantAnswer(t, r, err, http.StatusNotFound, "upload its archive first")
	r, err = postProv(h, provFor("nginx", "1.1.0", chartOf("nginx", "1.1.0", "other bytes")))
	wantAnswer(t, r, err, http.StatusBadRequest, "the archive's SHA-256 is")

	got, err := h.Serve(ctx, http.MethodGet, ArchivePath("nginx", "1.0.0")+suffixProvenance, nil, false)
	if err != nil || got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), prov) {
		t.Fatalf("GET the provenance file: %v %d", err, got.Code)
	}
	if got.Header().Get("Content-Type") != mediaProvenance || got.Header().Get("Cache-Control") != archiveCacheControl {
		t.Fatalf("the provenance file's headers are %v", got.Header())
	}
	r, err = h.Serve(ctx, http.MethodGet, ArchivePath("nginx", "1.1.0")+suffixProvenance, nil, false)
	wantAnswer(t, r, err, http.StatusNotFound, errs.DetailNotFound)

	// PUT through /files/: beside the archive it signs, and nowhere else.
	f := New()
	deploy := func(p string, data []byte) error {
		rq, err := h.NewRequest(ctx, http.MethodPost, pathUploadCharts, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if rq.Path, err = repository.CleanPath(p); err != nil {
			t.Fatal(err)
		}
		rq.ContentLength = int64(len(data))
		_, err = f.RawDeploy(ctx, rq, formats.Digests{})
		return err
	}
	prov11 := provFor("nginx", "1.1.0", chartOf("nginx", "1.1.0", "1.1.0"))
	if err := deploy(ArchivePath("nginx", "1.0.0")+suffixProvenance, prov11); !hasCode(err, errs.CodeInvalidProvenance) {
		t.Fatalf("a provenance file beside another archive: %v", err)
	}
	if err := deploy(ArchivePath("nginx", "1.1.0")+suffixProvenance, prov11); err != nil {
		t.Fatalf("a provenance file beside its archive: %v", err)
	}
	if !stored(t, h, ArchivePath("nginx", "1.1.0")+suffixProvenance) {
		t.Fatal("the deploy stored nothing")
	}
}

func hasCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}
