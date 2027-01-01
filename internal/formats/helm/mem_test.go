package helm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// twin is the in-memory twin of the data port: the rows of helm_versions by repository, chart and canonical version, the revision, and
// the published events. One twin may serve several repositories, as the data port does (check 31's copy).
type twin struct {
	mu        sync.Mutex
	versions  map[vkey]rows.Version
	order     []vkey
	revision  int64
	changed   time.Time
	published []rows.Published
	// facts are the rows of the facts of the port (view.go), kept by facts_mem_test.go.
	facts twinFacts
	// entries are a remote's rows of its upstream index (remote_mem_test.go).
	entries map[rows.EntryKey]rows.RemoteEntry
	// puts counts the entries written.
	puts int

	// indexStored says that the remote holds its upstream index, fills counts the queued fills of it (remote_names_mem_test.go).
	indexStored bool
	fills       int
	// stored are the items of the files a case stored, by path.
	stored map[string]int64
}

var _ Store = (*twin)(nil)

// vkey is the key of a version's row: the repository, the chart's name and the canonical version.
type vkey struct {
	repo          int64
	name, version string
}

// live finds the live row of a chart version in any repository, for the reads of the facts that know a version by its id alone.
func (t *twin) live(name, version string) (rows.Version, vkey, bool) {
	for _, k := range t.order {
		if v := t.versions[k]; k.name == name && k.version == version && v.State == rows.StateLive {
			return v, k, true
		}
	}
	return rows.Version{}, vkey{}, false
}

func newTwin() *twin {
	return &twin{versions: map[vkey]rows.Version{}, entries: map[rows.EntryKey]rows.RemoteEntry{}}
}

func (t *twin) Version(_ context.Context, _ formats.Tx, repoID int64, name, version string) (rows.Version, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[vkey{repoID, name, version}]
	return v, ok, nil
}

func (t *twin) Confused(_ context.Context, _ formats.Tx, repoID int64, name, folded string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, v := range t.versions {
		if k.repo == repoID && v.Folded == folded && v.Name != name && v.State == rows.StateLive {
			return v.Name, true, nil
		}
	}
	return "", false, nil
}

func (t *twin) PutVersion(_ context.Context, _ formats.Tx, v rows.Version) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{v.RepoID, v.Name, v.Version}
	v.State = rows.StateLive
	t.versions[k] = v
	t.order = append(t.order, k)
	return nil
}

func (t *twin) CopyVersion(_ context.Context, _ formats.Tx, fromRepoID, toRepoID int64, name, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.versions[vkey{fromRepoID, name, version}]
	if !ok || v.State != rows.StateLive {
		return false, nil
	}
	k := vkey{toRepoID, name, version}
	v.RepoID = toRepoID
	if d := t.facts.deprecations[vkey{fromRepoID, name, version}]; d {
		t.facts.deprecations[k] = true
	}
	t.versions[k] = v
	t.order = append(t.order, k)
	return true, nil
}

func (t *twin) RemoveVersion(_ context.Context, _ formats.Tx, repoID int64, name, version, state string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, name, version}
	v, ok := t.versions[k]
	if !ok || v.State == rows.StateDeleted {
		return false, nil
	}
	v.State = state
	t.versions[k] = v
	return true, nil
}

func (t *twin) RestoreVersion(_ context.Context, _ formats.Tx, repoID int64, name, version string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := vkey{repoID, name, version}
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
	t.changed = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(t.revision) * time.Second) // a clock two hosts share
	return rows.Revision{Revision: t.revision, ChangedAt: t.changed}, nil
}

func (t *twin) Revision(context.Context, int64) (rows.Revision, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return rows.Revision{Revision: t.revision, ChangedAt: t.changed}, nil
}

// IndexRows hands the live rows by name, byte for byte, each chart's newest upload first, as the statement orders them.
func (t *twin) IndexRows(_ context.Context, repoID int64, begin func(rows.Revision) error, row func(*rows.IndexRow) error) error {
	t.mu.Lock()
	rev := rows.Revision{Revision: t.revision, ChangedAt: t.changed}
	var live []rows.Version
	for k, v := range t.versions {
		if k.repo == repoID && v.State == rows.StateLive {
			live = append(live, v)
		}
	}
	t.mu.Unlock()
	slices.SortFunc(live, func(a, b rows.Version) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := b.UploadedAt.Compare(a.UploadedAt); c != 0 {
			return c
		}
		return strings.Compare(a.Version, b.Version)
	})
	if err := begin(rev); err != nil {
		return err
	}
	var r rows.IndexRow
	for _, v := range live {
		r = rows.IndexRow{Name: v.Name, Display: v.Display, SHA256: v.SHA256, Chart: v.Chart, UploadedAt: v.UploadedAt}
		if err := row(&r); err != nil {
			return err
		}
	}
	return nil
}

func (t *twin) StoredFile(_ context.Context, _ formats.Tx, _ int64, path string) (int64, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	id, ok := t.stored[path]
	return id, ok, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, name string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		k := t.order[i]
		if k.repo == repoID && k.name == name && t.versions[k].State == rows.StateLive && !slices.Contains(out, k.version) {
			out = append(out, k.version)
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

// readmeSample is the body of every chart's README, the fixture's wiki sample (R-HELM-005, R-AUTHZ-034): no answer of the chart
// repository holds it, the gzipped archive included.
const readmeSample = "A chart of the tests."

// chartOf builds a chart archive of a few hundred bytes as helm package writes it: the chart's directory with its Chart.yaml, a
// values.yaml and a README; seed makes its bytes its own.
func chartOf(name, version, seed string) []byte {
	return tarOf(name, map[string]string{
		"Chart.yaml": chartYAML(name, version), "values.yaml": "# " + seed + "\nreplicaCount: 1\n", "README.md": "# " + name + "\n\n" + readmeSample + "\n",
	})
}

// tarOf builds a gzipped tar of the files below the directory dir.
func tarOf(dir string, files map[string]string) []byte {
	entries := make([][2]string, 0, len(files))
	for _, n := range slices.Sorted(maps.Keys(files)) {
		entries = append(entries, [2]string{dir + "/" + n, files[n]})
	}
	return tarEntries(entries...)
}

// tarEntries builds a gzipped tar of files, each a name and its content, in their order; a name may come twice.
func tarEntries(entries ...[2]string) []byte {
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e[0], Mode: 0o644, Size: int64(len(e[1])), Typeflag: tar.TypeReg}); err != nil {
			panic(err)
		}
		_, _ = tw.Write([]byte(e[1]))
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

// signer is a key of the tests, made once: an Ed25519 key, as `helm package --sign` takes one.
var signer = sync.OnceValue(func() *openpgp.Key {
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	secret, _, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		panic(err)
	}
	k, err := openpgp.ParseSecret(secret, nil, created.Add(time.Hour), openpgp.DefaultLimits())
	if err != nil {
		panic(err)
	}
	return k
})

// provFor signs a provenance file as `helm package --sign` writes it: the chart's metadata, `...`, and the archive's SHA-256 under files.
func provFor(name, version string, archive []byte) []byte {
	sum := sha256.Sum256(archive)
	return signText(chartYAML(name, version) + "...\nfiles:\n  " + name + "-" + version + ".tgz: sha256:" + hex.EncodeToString(sum[:]) + "\n")
}

// signed holds each text's signed message: a signature carries random bytes, and a case compares the digest of the file it stored.
var signedTexts sync.Map

// signText clear-signs text with the test's key, once per text.
func signText(text string) []byte {
	if msg, ok := signedTexts.Load(text); ok {
		return msg.([]byte)
	}
	msg, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{signer()}, time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC))
	if err == nil {
		got, _ := signedTexts.LoadOrStore(text, msg)
		msg = got.([]byte)
	}
	if err != nil {
		panic(err)
	}
	return msg
}

// formWithProv is the push plugin's form with the archive and its provenance file.
func formWithProv(filename string, data, prov []byte) (contentType string, body []byte) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, part := range []struct {
		field, file string
		data        []byte
	}{{fieldChart, filename, data}, {fieldProv, filename + suffixProvenance, prov}} {
		w, err := mw.CreateFormFile(part.field, part.file)
		if err != nil {
			panic(err)
		}
		_, _ = w.Write(part.data)
	}
	if err := mw.Close(); err != nil {
		panic(err)
	}
	return mw.FormDataContentType(), b.Bytes()
}

// pushSigned uploads a chart version with its provenance file and wants 201.
func pushSigned(name, version string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		archive := chartOf(name, version, version)
		prov := provFor(name, version, archive)
		twinOf(h).holdBlob(prov)
		ct, body := formWithProv(name+"-"+version+".tgz", archive, prov)
		r, err := post(h, ct, body)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("push %s %s with its provenance file: %d %s", name, version, r.Code, r.Body.String())
		}
		return err
	}
}

// postProv sends POST api/prov with the provenance file as the body.
func postProv(h *formattest.Host, prov []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPost, pathUploadProv, bytes.NewReader(prov), false, func(r *http.Request) {
		r.Header.Set("Content-Type", "application/octet-stream")
		r.ContentLength = int64(len(prov))
	})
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
