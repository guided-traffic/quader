package helm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
)

// twin is the in-memory twin of the data port: the rows of helm_versions by chart and canonical version, the repository's revision, and
// the published events.
type twin struct {
	mu        sync.Mutex
	versions  map[[2]string]rows.Version
	order     [][2]string
	revision  int64
	published []rows.Published
}

var _ Store = (*twin)(nil)

func newTwin() *twin { return &twin{versions: map[[2]string]rows.Version{}} }

func (t *twin) Version(_ context.Context, _ formats.Tx, _ int64, name, version string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[[2]string{name, version}]
	return v, ok, nil
}

func (t *twin) Confused(_ context.Context, _ formats.Tx, _ int64, name, folded string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, v := range t.versions {
		if v.Folded == folded && v.Name != name && v.State == rows.StateLive {
			return v.Name, true, nil
		}
	}
	return "", false, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := [2]string{v.Name, v.Version}
	v.State = rows.StateLive
	t.versions[k] = v
	t.order = append(t.order, k)
	return nil
}

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, _ int64, name, version, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := [2]string{name, version}
	v, ok := t.versions[k]
	if !ok || v.State == rows.StateDeleted {
		return false, nil
	}
	v.State = state
	t.versions[k] = v
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, _ int64, name, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := [2]string{name, version}
	v, ok := t.versions[k]
	if !ok || v.State != rows.StateTrashed {
		return false, nil
	}
	v.State = rows.StateLive
	t.versions[k] = v
	return true, nil
}

func (t *twin) RaiseRevision(context.Context, formats.Tx, int64) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.revision++
	return rows.Revision{Revision: t.revision, ChangedAt: time.Now()}, nil
}

func (t *twin) StoredVersions(_ context.Context, _ int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		k := t.order[i]
		if k[0] == name && t.versions[k].State == rows.StateLive && !slices.Contains(out, k[1]) {
			out = append(out, k[1])
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// hostOptions is a fresh host over the twin and a resolver that lets every upload through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}}
}

func twinOf(h *formattest.Host) *twin { return h.FormatData(ID).(*twin) }

// chartYAML is a Chart.yaml as helm create writes it, of a few lines.
func chartYAML(name, version string) string {
	return "apiVersion: v2\nname: " + name + "\ndescription: A Helm chart for Kubernetes\ntype: application\nversion: " + version +
		"\nappVersion: \"1.16.0\"\nkubeVersion: \">=1.25.0-0\"\n"
}

// chartOf builds a chart archive of a few hundred bytes as helm package writes it: the chart's directory with its Chart.yaml and a
// values.yaml; seed makes its bytes its own.
func chartOf(name, version, seed string) []byte {
	return tarOf(name, map[string]string{"Chart.yaml": chartYAML(name, version), "values.yaml": "# " + seed + "\nreplicaCount: 1\n"})
}

// tarOf builds a gzipped tar of the files below the directory dir.
func tarOf(dir string, files map[string]string) []byte {
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if err := tw.WriteHeader(&tar.Header{Name: dir + "/" + n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg}); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(files[n]))
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// formOf is the push plugin's form: the archive in the field chart under its file name.
func formOf(filename string, data []byte) (contentType string, body []byte) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	w, err := mw.CreateFormFile(fieldChart, filename)
	if err != nil {
		panic(err)
	}
	_, _ = w.Write(data)
	if err := mw.Close(); err != nil {
		panic(err)
	}
	return mw.FormDataContentType(), b.Bytes()
}

// post sends POST api/charts with a body of the content type.
func post(h *formattest.Host, contentType string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPost, pathUploadCharts, bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", contentType)
		r.ContentLength = int64(len(body))
	})
}

// push uploads a chart version as the push plugin does and wants 201.
func push(name, version string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		ct, body := formOf(name+"-"+version+".tgz", chartOf(name, version, version))
		r, err := post(h, ct, body)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("push %s %s: %d %s", name, version, r.Code, r.Body.String())
		}
		return err
	}
}
