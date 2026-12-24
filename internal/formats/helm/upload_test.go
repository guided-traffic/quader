package helm

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

func newHost() *formattest.Host { return formattest.NewHost(New(), hostOptions()) }

// wantAnswer checks the status of an answer and, for a refusal, ChartMuseum's {"error": …} with the words of its detail (Q-HELM-22).
func wantAnswer(t *testing.T, r *formattest.Response, err error, status int, words string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != status || r.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q (%s), want %d", r.Code, r.Body.String(), r.Header().Get("Content-Type"), status)
	}
	if status == http.StatusCreated {
		if r.Body.String() != `{"saved":true}` {
			t.Fatalf("the answer of a stored upload is %q", r.Body.String())
		}
		return
	}
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil || !strings.Contains(body.Error, words) {
		t.Fatalf("the refusal %q does not say %q (%v)", r.Body.String(), words, err)
	}
}

func pushForm(h *formattest.Host, filename string, data []byte) (*formattest.Response, error) {
	ct, body := formOf(filename, data)
	return post(h, ct, body)
}

func versionsOf(t *testing.T, h *formattest.Host, name string) []string {
	t.Helper()
	vs, _, err := h.Packages().Versions(context.Background(), h.Ref(), name)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.Version + "=" + v.DisplayVersion
	}
	return out
}

func stored(t *testing.T, h *formattest.Host, p string) bool {
	t.Helper()
	_, ok, err := h.Items().Stat(context.Background(), h.Ref(), formats.Path{Path: p})
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// TestR_HELM_009_AnUploadStoresTheArchive: the push plugin's form and a raw body each store the archive at its canonical path with the
// chart's properties and the version as its Chart.yaml writes it, record the version's row with its facts and raise the repository's
// revision (R-HELM-005, R-HELM-006, R-HELM-009). Archives of a few hundred bytes; milliseconds.
func TestR_HELM_009_AnUploadStoresTheArchive(t *testing.T) {
	h := newHost()
	r, err := pushForm(h, "nginx-v1.2.tgz", chartOf("nginx", "v1.2", "a"))
	wantAnswer(t, r, err, http.StatusCreated, "")
	r, err = post(h, "application/octet-stream", chartOf("redis", "0.1.0+build.7", "b"))
	wantAnswer(t, r, err, http.StatusCreated, "")

	if !stored(t, h, "charts/nginx/nginx-v1.2.tgz") || !stored(t, h, "charts/redis/redis-0.1.0+build.7.tgz") {
		t.Fatal("an archive is not stored at its canonical path")
	}
	if got := versionsOf(t, h, "nginx"); len(got) != 1 || got[0] != "1.2.0=v1.2" {
		t.Fatalf("the versions of nginx are %v, want [1.2.0=v1.2]", got)
	}
	tw := twinOf(h)
	row, ok, _ := tw.Version(context.Background(), nil, 1, "nginx", "1.2.0")
	if !ok || row.Display != "v1.2" || row.State != rows.StateLive || row.Size == 0 || row.SHA256 == ([32]byte{}) {
		t.Fatalf("the version's row is %+v (%v)", row, ok)
	}
	var facts struct {
		Name, Version, AppVersion, KubeVersion string
	}
	if err := json.Unmarshal(row.Chart, &facts); err != nil || facts.Name != "nginx" || facts.AppVersion != "1.16.0" || facts.KubeVersion != ">=1.25.0-0" {
		t.Fatalf("the chart's facts are %s (%v)", row.Chart, err)
	}
	if tw.revision != 2 || len(tw.published) != 2 || tw.published[0].Claim == "" {
		t.Fatalf("revision %d, published %+v", tw.revision, tw.published)
	}
}

// TestR_HELM_009_TheRefusalsOfAnUpload: what is no chart archive, a form without its archive or with two, a file name other than the
// archive's, a version Helm refuses, a provenance file without its archive, one that is no signed message and one that names other
// bytes are refused in the error shape, and nothing is stored (R-HELM-005, R-HELM-009, R-HELM-023). Milliseconds.
func TestR_HELM_009_TheRefusalsOfAnUpload(t *testing.T) {
	two := func() (string, []byte) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for range 2 {
			w, _ := mw.CreateFormFile(fieldChart, "nginx-1.0.0.tgz")
			_, _ = w.Write(chartOf("nginx", "1.0.0", "x"))
		}
		_ = mw.Close()
		return mw.FormDataContentType(), b.Bytes()
	}
	field := func(name string) (string, []byte) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		_ = mw.WriteField("force", "true")
		w, _ := mw.CreateFormFile(name, "nginx-1.0.0.tgz.prov")
		_, _ = w.Write([]byte("-----BEGIN PGP SIGNED MESSAGE-----\n"))
		_ = mw.Close()
		return mw.FormDataContentType(), b.Bytes()
	}
	for _, c := range []struct {
		name   string
		send   func(h *formattest.Host) (*formattest.Response, error)
		status int
		words  string
	}{
		{
			"no archive", func(h *formattest.Host) (*formattest.Response, error) {
				return post(h, "application/gzip", []byte("not a gzip"))
			},
			http.StatusBadRequest, "no chart archive Quader reads",
		},
		{
			"a dependency packed twice in two versions", func(h *formattest.Host) (*formattest.Response, error) {
				return pushForm(h, "nginx-1.0.0.tgz", tarEntries([2]string{"nginx/charts/db/Chart.yaml", "version: 0.1.0\n"},
					[2]string{"nginx/charts/db/Chart.yaml", "version: 0.2.0\n"}))
			},
			http.StatusBadRequest, `"nginx/charts/db/Chart.yaml" twice, and the two copies differ. A dependency lies in charts/ both unpacked and as an archive`,
		},
		{
			"another file packed twice", func(h *formattest.Host) (*formattest.Response, error) {
				return pushForm(h, "nginx-1.0.0.tgz", tarEntries([2]string{"nginx/values.yaml", "a: 1\n"}, [2]string{"nginx/values.yaml", "a: 2\n"}))
			},
			http.StatusBadRequest, `Quader reads: the archive holds the file "nginx/values.yaml" twice, and the two copies differ.`,
		},
		{"no Chart.yaml", func(h *formattest.Host) (*formattest.Response, error) {
			return pushForm(h, "nginx-1.0.0.tgz", tarOf("nginx", map[string]string{"values.yaml": "a: 1\n"}))
		}, http.StatusBadRequest, "holds no Chart.yaml"},
		{"another file name", func(h *formattest.Host) (*formattest.Response, error) {
			return pushForm(h, "nginx-latest.tgz", chartOf("nginx", "1.0.0", "x"))
		}, http.StatusBadRequest, "nginx-1.0.0.tgz"},
		{"a version Helm refuses", func(h *formattest.Host) (*formattest.Response, error) {
			return pushForm(h, "", chartOf("nginx", "1.0.0.0", "x"))
		}, http.StatusBadRequest, "version"},
		{"a name Helm refuses", func(h *formattest.Host) (*formattest.Response, error) {
			return pushForm(h, "", chartOf("ngi nx", "1.0.0", "x"))
		}, http.StatusBadRequest, "name"},
		{
			"two archives", func(h *formattest.Host) (*formattest.Response, error) { ct, b := two(); return post(h, ct, b) },
			http.StatusBadRequest, "two parts chart",
		},
		{"a form without the part chart", func(h *formattest.Host) (*formattest.Response, error) {
			ct, b := field("archive")
			return post(h, ct, b)
		}, http.StatusBadRequest, "no part chart"},
		{
			"a provenance file without its archive", func(h *formattest.Host) (*formattest.Response, error) {
				ct, b := field(fieldProv)
				return post(h, ct, b)
			},
			http.StatusBadRequest, "no part chart",
		},
		{
			"a provenance file that is no signed message", func(h *formattest.Host) (*formattest.Response, error) {
				ct, b := formWithProv("nginx-1.0.0.tgz", chartOf("nginx", "1.0.0", "x"), []byte("-----BEGIN PGP SIGNED MESSAGE-----\n"))
				return post(h, ct, b)
			},
			http.StatusBadRequest, "cleartext-signed message",
		},
		{
			"a provenance file of other bytes", func(h *formattest.Host) (*formattest.Response, error) {
				ct, b := formWithProv("nginx-1.0.0.tgz", chartOf("nginx", "1.0.0", "x"), provFor("nginx", "1.0.0", chartOf("nginx", "1.0.0", "y")))
				return post(h, ct, b)
			},
			http.StatusBadRequest, "the archive's SHA-256 is",
		},
		{"a multipart body without its boundary", func(h *formattest.Host) (*formattest.Response, error) {
			return post(h, "multipart/form-data", []byte("--x\r\n"))
		}, http.StatusBadRequest, "boundary"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHost()
			r, err := c.send(h)
			wantAnswer(t, r, err, c.status, c.words)
			if len(twinOf(h).versions) != 0 || stored(t, h, ArchivePath("nginx", "1.0.0")) {
				t.Fatal("a refused upload stored something")
			}
		})
	}
}

// TestR_HELM_010_AVersionIsPublishedOnce: a second upload of a canonical version answers 409 whatever its bytes, the spelling of its
// version and ?force; a version that differs in build metadata is another; a name that differs from a held chart's only by case is
// refused; a version in the trash is refused, and after a delete its tombstone takes the same bytes back and refuses other bytes
// (R-HELM-003, R-HELM-004, R-HELM-010, Q-HELM-3). Milliseconds.
func TestR_HELM_010_AVersionIsPublishedOnce(t *testing.T) {
	h := newHost()
	first := chartOf("nginx", "1.0.0", "first")
	upload := func(filename string, data []byte, query string) (*formattest.Response, error) {
		ct, body := formOf(filename, data)
		return h.Serve(context.Background(), http.MethodPost, pathUploadCharts+query, bytes.NewReader(body), false, func(r *http.Request) {
			r.Header.Set("Content-Type", ct)
			r.ContentLength = int64(len(body))
		})
	}
	r, err := upload("nginx-1.0.0.tgz", first, "")
	wantAnswer(t, r, err, http.StatusCreated, "")
	r, err = upload("nginx-1.0.0.tgz", first, "")
	wantAnswer(t, r, err, http.StatusConflict, "nginx 1.0.0 is published")
	r, err = upload("nginx-1.0.0.tgz", chartOf("nginx", "1.0.0", "other"), "?force=true")
	wantAnswer(t, r, err, http.StatusConflict, "never replaced")
	r, err = upload("nginx-v1.0.0.tgz", chartOf("nginx", "v1.0.0", "v"), "")
	wantAnswer(t, r, err, http.StatusConflict, "is published")
	r, err = upload("Nginx-2.0.0.tgz", chartOf("Nginx", "2.0.0", "case"), "")
	wantAnswer(t, r, err, http.StatusConflict, "only by case")
	plusA := chartOf("nginx", "1.0.0+a", "a")
	r, err = upload("nginx-1.0.0+a.tgz", plusA, "")
	wantAnswer(t, r, err, http.StatusCreated, "")
	r, err = upload("nginx-1.0.0+b.tgz", chartOf("nginx", "1.0.0+b", "b"), "")
	wantAnswer(t, r, err, http.StatusCreated, "")

	remove := func(reason, version string) {
		t.Helper()
		rq, err := h.NewRequest(context.Background(), http.MethodGet, ArchivePath("nginx", version), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Remove(context.Background(), rq, reason, ArchivePath("nginx", version)); err != nil {
			t.Fatal(err)
		}
	}
	remove("trash", "1.0.0")
	r, err = upload("nginx-1.0.0.tgz", first, "")
	wantAnswer(t, r, err, http.StatusConflict, "in the trash")
	if err := h.Restore(context.Background(), nil, ArchivePath("nginx", "1.0.0")); err != nil {
		t.Fatal(err)
	}
	if row, _, _ := twinOf(h).Version(context.Background(), nil, 1, "nginx", "1.0.0"); row.State != rows.StateLive {
		t.Fatalf("a restored version's row is %s", row.State)
	}
	remove("delete", "1.0.0+a")
	r, err = upload("nginx-1.0.0+a.tgz", chartOf("nginx", "1.0.0+a", "other"), "")
	wantAnswer(t, r, err, http.StatusConflict, "deleted")
	r, err = upload("nginx-1.0.0+a.tgz", plusA, "")
	wantAnswer(t, r, err, http.StatusCreated, "")
	if row, _, _ := twinOf(h).Version(context.Background(), nil, 1, "nginx", "1.0.0+a"); row.State != rows.StateLive {
		t.Fatalf("the version taken back from its tombstone has the row %s", row.State)
	}
}

// TestR_HELM_011_ADeployThroughFilesIsTheUpload: a PUT through /files/ at an archive's canonical path is the format's upload; at any other
// path, and to a folder, it answers 400 naming where the archive belongs (R-HELM-011). Milliseconds.
func TestR_HELM_011_ADeployThroughFilesIsTheUpload(t *testing.T) {
	h, f := newHost(), New()
	deploy := func(p string, folder bool, data []byte) (formats.Deployed, error) {
		rq, err := h.NewRequest(context.Background(), http.MethodPost, pathUploadCharts, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if rq.Path, err = repository.CleanPath(p); err != nil {
			t.Fatal(err)
		}
		rq.Path.Folder = folder
		rq.ContentLength = int64(len(data))
		return f.RawDeploy(context.Background(), rq, formats.Digests{})
	}
	data := chartOf("nginx", "1.0.0", "x")
	for _, c := range []struct {
		path   string
		folder bool
	}{{"nginx-1.0.0.tgz", false}, {"charts/nginx/other.tgz", false}, {"charts/nginx", true}} {
		_, err := deploy(c.path, c.folder, data)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeInvalidChart {
			t.Fatalf("a deploy to %s: %v, want 400 invalid_chart", c.path, err)
		}
	}
	// The screen reads the canonical path from the refusal (Q-HELM-36), whatever the file was called.
	for _, p := range []string{"nginx-1.0.0.tgz", "charts/nginx/other.tgz", "chart.tgz"} {
		_, err := deploy(p, false, data)
		if e, ok := errs.As(err); !ok || e.Extensions["canonicalPath"] != ArchivePath("nginx", "1.0.0") || !strings.Contains(e.Detail, ArchivePath("nginx", "1.0.0")) {
			t.Fatalf("the refusal of %s does not name the canonical path: %v", p, err)
		}
	}
	d, err := deploy(ArchivePath("nginx", "1.0.0"), false, data)
	if err != nil || d.Path != ArchivePath("nginx", "1.0.0") || !d.Created {
		t.Fatalf("deploy: %+v %v", d, err)
	}
	if got := versionsOf(t, h, "nginx"); len(got) != 1 {
		t.Fatalf("versions %v", got)
	}
}
