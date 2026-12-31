package pypi

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // the upload form announces an MD5 (R-PYPI-009)
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// twin is the in-memory twin of the data port: the rows of pypi_files by repository, project and file name, the yanks by version row,
// and the published and yank events.
type twin struct {
	mu        sync.Mutex
	files     map[fileKey]rows.File
	order     []fileKey
	published []rows.Published
	yanks     map[int64]string
	yankLog   []rows.YankChange
	fetches   []fetchQueued
	clock     time.Time
	// pages are the project pages a remote stores, by repository and path, validated at pageAt and current for pageTTL after it on the
	// twin's clock; unheld the companions a remote has not stored although its row names their digest; upstream the remote's upstream,
	// nil for none (a copy out of a remote, Q-PYPI-61, Q-PYPI-62, Q-PYPI-64).
	pages    map[fileKey][]byte
	pageAt   map[fileKey]time.Time
	unheld   map[string]bool
	upstream *fakeUpstream
}

// pageTTL is the period of a remote's stored page in the twin: PyPI's default of cache.metadataTtlSeconds.
const pageTTL = 600 * time.Second

var _ Store = (*twin)(nil)

// fileKey is a row's key, as pypi_files keys it: kit check 31 copies between two repositories of one twin.
type fileKey struct {
	repo              int64
	project, filename string
}

// EnqueueSignatureFetchAgain records the targets of the provenance fetches a remote's fill queued.
func (t *twin) EnqueueSignatureFetchAgain(_ context.Context, _ formats.Tx, _ int64, target string, subject [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fetches = append(t.fetches, fetchQueued{target: target, subject: subject})
	return nil
}

// fetchQueued is one fetch a fill queued.
type fetchQueued struct {
	target  string
	subject [32]byte
}

func newTwin() *twin {
	return &twin{
		files: map[fileKey]rows.File{}, yanks: map[int64]string{}, clock: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
		pages: map[fileKey][]byte{}, pageAt: map[fileKey]time.Time{}, unheld: map[string]bool{},
	}
}

// StoredPage answers the page stored for the repository at path.
func (t *twin) StoredPage(ctx context.Context, repoID int64, path string, limit int64) ([]byte, [32]byte, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDocument(ctx, t.pages[fileKey{repo: repoID, filename: path}], limit)
}

func (t *twin) PageDigest(_ context.Context, _ formats.Tx, repoID int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.StoredDigest(t.pages[fileKey{repo: repoID, filename: path}]), nil
}

func (t *twin) HoldPageDigest(_ context.Context, tx formats.Tx, repoID int64, path string) ([32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return formattest.HeldDigest(tx, t.pages[fileKey{repo: repoID, filename: path}])
}

// StoredPageState answers whether the page at path is within pageTTL of its validation on the twin's clock.
func (t *twin) StoredPageState(_ context.Context, repoID int64, path string) (rows.PageState, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fileKey{repo: repoID, filename: path}
	if _, ok := t.pages[k]; !ok {
		return rows.PageState{}, nil
	}
	at := t.pageAt[k]
	return rows.PageState{Stored: true, Current: t.clock.Before(at.Add(pageTTL)), ValidatedAt: at}, nil
}

// BackgroundUpstream answers the fake upstream, an error without one.
func (t *twin) BackgroundUpstream(context.Context, int64) (discover.Upstream, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.upstream == nil {
		return nil, errors.New("no upstream")
	}
	return t.upstream, nil
}

// fakeUpstream is a remote's upstream as a copy asks it: it records the documents and artifacts asked, a page it is asked for is
// validated now, and an artifact it fills is stored (its path leaves the twin's unheld). A silent one never answers: each request waits
// for the end of its context. A page is renewed unless failed says why not, as the platform's upstream answers a copy.
type fakeUpstream struct {
	tw     *twin
	asked  []string
	silent bool
	failed error
}

func (u *fakeUpstream) Base() *url.URL            { return &url.URL{Scheme: "https", Host: "pypi.localhost"} }
func (u *fakeUpstream) Settings() json.RawMessage { return nil }
func (u *fakeUpstream) Get(context.Context, *url.URL, string, int64) (*discover.Response, error) {
	return nil, errors.New("not asked")
}

func (u *fakeUpstream) Document(ctx context.Context, path, _ string) ([]byte, bool, error) {
	if err := u.ask(ctx, "document "+path); err != nil {
		return nil, false, err
	}
	u.tw.mu.Lock()
	defer u.tw.mu.Unlock()
	for k := range u.tw.pages {
		if k.filename == path {
			u.tw.pageAt[k] = u.tw.clock
		}
	}
	return nil, true, nil
}

// Renew is Document as a copy's closure asks it (renewer).
func (u *fakeUpstream) Renew(ctx context.Context, path, variant string) (bool, error) {
	if u.failed != nil {
		return false, errors.Join(u.ask(ctx, "document "+path), u.failed)
	}
	_, found, err := u.Document(ctx, path, variant)
	return found, err
}

func (u *fakeUpstream) Artifact(ctx context.Context, path string, _ int64) ([]byte, bool, error) {
	if err := u.ask(ctx, "artifact "+path); err != nil {
		return nil, false, err
	}
	u.tw.mu.Lock()
	defer u.tw.mu.Unlock()
	delete(u.tw.unheld, path)
	return nil, true, nil
}

// ask records a request; a silent upstream then waits for the end of ctx and answers its error.
func (u *fakeUpstream) ask(ctx context.Context, what string) error {
	u.tw.mu.Lock()
	u.asked = append(u.asked, what)
	u.tw.mu.Unlock()
	if !u.silent {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

func (t *twin) File(_ context.Context, _ formats.Tx, repoID int64, project, filename string) (rows.File, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	f, ok := t.files[fileKey{repoID, project, filename}]
	return f, ok, nil
}

func (t *twin) PutFile(_ context.Context, _ formats.Tx, f rows.File) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	f.State = rows.StateLive
	k := fileKey{f.RepoID, f.Project, f.Filename}
	if held, ok := t.files[k]; ok && held.State == rows.StateLive && held.SHA256 == f.SHA256 { // a second read, as the statement has it
		f.UploadedAt, t.files[k] = held.UploadedAt, f
		return nil
	}
	t.clock = t.clock.Add(time.Second)
	f.UploadedAt = t.clock
	t.files[k] = f
	t.order = append(t.order, k)
	return nil
}

func (t *twin) SetCompanions(_ context.Context, _ formats.Tx, f rows.File) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fileKey{f.RepoID, f.Project, f.Filename}
	held, ok := t.files[k]
	if !ok || held.State != rows.StateLive || held.SHA256 != f.SHA256 {
		return false, nil
	}
	for _, c := range []struct{ held, brought **[32]byte }{{&held.CoreMetadata, &f.CoreMetadata}, {&held.Provenance, &f.Provenance}} {
		switch {
		case *c.brought == nil:
		case *c.held == nil:
			*c.held = *c.brought
		case **c.held != **c.brought:
			return false, nil
		}
	}
	t.files[k] = held
	return true, nil
}

func (t *twin) RemoveFile(_ context.Context, _ formats.Tx, repoID int64, project, filename, state string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fileKey{repoID, project, filename}
	f, ok := t.files[k]
	if !ok || f.State == rows.StateDeleted {
		return "", false, nil
	}
	f.State = state
	t.files[k] = f
	return f.Version, true, nil
}

func (t *twin) RestoreFile(_ context.Context, _ formats.Tx, repoID int64, project, filename string) (string, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := fileKey{repoID, project, filename}
	f, ok := t.files[k]
	if !ok || f.State != rows.StateTrashed {
		return "", false, nil
	}
	f.State = rows.StateLive
	t.files[k] = f
	return f.Version, true, nil
}

func (t *twin) LiveFiles(_ context.Context, _ formats.Tx, repoID int64, project, version string) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for k, f := range t.files {
		if k.repo == repoID && f.Project == project && f.Version == version && f.State == rows.StateLive {
			n++
		}
	}
	return n, nil
}

func (t *twin) StoredVersions(_ context.Context, repoID int64, project string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for i := len(t.order) - 1; i >= 0 && len(out) < limit; i-- {
		o := t.order[i]
		v := t.files[o].Version
		if o.repo != repoID || o.project != project || slices.Contains(out, v) {
			continue
		}
		for k, f := range t.files {
			if k.repo == repoID && f.Project == project && f.Version == v && f.State == rows.StateLive {
				out = append(out, v)
				break
			}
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

func (t *twin) ProjectFiles(_ context.Context, _ formats.Tx, repoID int64, project string) ([]rows.File, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.File
	for _, f := range t.files {
		if f.RepoID == repoID && f.Project == project && f.State == rows.StateLive {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b rows.File) int { return strings.Compare(a.Filename, b.Filename) })
	return out, nil
}

// HeldItems answers from the rows, as a local repository holds them: a live file and, beside it, the companions its row names.
func (t *twin) HeldItems(_ context.Context, repoID int64, paths []string) (map[string]bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[string]bool{}
	for k, f := range t.files {
		if k.repo != repoID || f.State != rows.StateLive {
			continue
		}
		held := []string{FilePath(f.Project, f.Filename)}
		if f.CoreMetadata != nil {
			held = append(held, MetadataPath(f.Project, f.Filename))
		}
		if f.Provenance != nil {
			held = append(held, ProvenancePath(f.Project, f.Filename))
		}
		for _, p := range held {
			if slices.Contains(paths, p) && !t.unheld[p] {
				out[p] = true
			}
		}
	}
	return out, nil
}

func (t *twin) LiveFilesOfRepo(_ context.Context, repoID int64) ([]rows.LiveFile, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.LiveFile
	for _, f := range t.files {
		if f.RepoID == repoID && f.State == rows.StateLive {
			out = append(out, rows.LiveFile{Project: f.Project, Filename: f.Filename})
		}
	}
	slices.SortFunc(out, func(a, b rows.LiveFile) int {
		return strings.Compare(a.Project+"\x00"+a.Filename, b.Project+"\x00"+b.Filename)
	})
	return out, nil
}

func (t *twin) Yanks(_ context.Context, ids []int64) (map[int64]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[int64]string{}
	for _, id := range ids {
		if r, ok := t.yanks[id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

func (t *twin) SetYank(_ context.Context, _ formats.Tx, c rows.YankChange) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	held, ok := t.yanks[c.VersionID]
	switch {
	case c.Yanked && ok && held == c.Reason, !c.Yanked && !ok:
		return false, nil
	case c.Yanked:
		t.yanks[c.VersionID] = c.Reason
	default:
		delete(t.yanks, c.VersionID)
	}
	t.yankLog = append(t.yankLog, c)
	return true, nil
}

// SetRemoteYanks writes the upstream's yanks of a remote's versions without an entry of the yank log, which records the events.
func (t *twin) SetRemoteYanks(_ context.Context, _ formats.Tx, yanked map[int64]string, unyanked []int64) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for id, r := range yanked {
		if held, ok := t.yanks[id]; !ok || held != r {
			t.yanks[id], changed = r, true
		}
	}
	for _, id := range unyanked {
		if _, ok := t.yanks[id]; ok {
			delete(t.yanks, id)
			changed = true
		}
	}
	return changed, nil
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

// readmeSample is the long description of every release, the fixture's wiki sample (R-PYPI-021, R-AUTHZ-034): no page of the simple
// index holds it; a file and its core metadata hold it as the artifact's.
const readmeSample = "A project of the tests."

// meta is a core metadata file of a few lines, with the long description in its body.
func meta(name, version string) string {
	return "Metadata-Version: 2.4\nName: " + name + "\nVersion: " + version + "\nSummary: The " + name + " project\nRequires-Python: >=3.9\n" +
		"Description-Content-Type: text/markdown\n\n# " + name + "\n\n" + readmeSample + "\n"
}

// wheelOf builds a wheel of a few hundred bytes whose .dist-info names the project and the version as a build tool writes them; seed
// makes its bytes its own.
func wheelOf(name, version, seed string) []byte {
	escaped := strings.NewReplacer("-", "_", ".", "_").Replace(name)
	return wheelSaying(escaped, version, meta(name, version), seed)
}

// wheelSaying is wheelOf with the core metadata given, for the .dist-info of the project as a file name escapes it.
func wheelSaying(escaped, version, metadata, seed string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(n, body string) {
		w, err := zw.Create(n)
		if err != nil {
			panic(err)
		}
		_, _ = io.WriteString(w, body)
	}
	add(escaped+"/__init__.py", "# "+seed+"\n")
	add(escaped+"-"+version+".dist-info/METADATA", metadata)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// sdistOf builds a source distribution of a few hundred bytes with its PKG-INFO at the top.
func sdistOf(name, version, seed string) []byte {
	var b bytes.Buffer
	gw := gzip.NewWriter(&b)
	tw := tar.NewWriter(gw)
	dir := name + "-" + version
	for _, e := range [][2]string{{dir + "/PKG-INFO", meta(name, version)}, {dir + "/setup.py", "# " + seed + "\n"}} {
		if err := tw.WriteHeader(&tar.Header{Name: e[0], Mode: 0o644, Size: int64(len(e[1])), Typeflag: tar.TypeReg}); err != nil {
			panic(err)
		}
		_, _ = io.WriteString(tw, e[1])
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	if err := gw.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// field is one field of an upload's form.
type field struct{ name, value string }

// twineForm is the form Twine sends for a file: the fields before the content, the three digests of Twine 6.1 and older (Twine 7
// sends no MD5), the content last.
func twineForm(name, version, filename string, data []byte) []field {
	sum, md := sha256.Sum256(data), md5.Sum(data) //nolint:gosec // see the import
	filetype := "sdist"
	if strings.HasSuffix(filename, ".whl") {
		filetype = "bdist_wheel"
	}
	return []field{
		{":action", "file_upload"},
		{"protocol_version", "1"},
		{"name", name},
		{"version", version},
		{"filetype", filetype},
		{"pyversion", "py3"},
		{"metadata_version", "2.4"},
		{"summary", "a project"},
		{"md5_digest", hex.EncodeToString(md[:])},
		{"sha256_digest", hex.EncodeToString(sum[:])},
		{"blake2_256_digest", strings.Repeat("0", 64)},
	}
}

// multipartOf writes the fields and the content as Twine does.
func multipartOf(fields []field, filename string, data []byte) (contentType string, body []byte) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, f := range fields {
		_ = mw.WriteField(f.name, f.value)
	}
	if filename != "" {
		w, err := mw.CreateFormFile("content", filename)
		if err != nil {
			panic(err)
		}
		_, _ = w.Write(data)
	}
	if err := mw.Close(); err != nil {
		panic(err)
	}
	return mw.FormDataContentType(), b.Bytes()
}

// post sends POST <repo> with a form.
func post(h *formattest.Host, contentType string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPost, "", bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", contentType)
		r.ContentLength = int64(len(body))
	})
}

// uploadFile uploads a file as Twine does and wants 200.
func uploadFile(name, version, filename string, data []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		ct, body := multipartOf(twineForm(name, version, filename, data), filename, data)
		r, err := post(h, ct, body)
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("upload %s: %d %s", filename, r.Code, r.Body.String())
		}
		return err
	}
}

// wheel and sdist upload the files of a version of a project, seeded with the version.
func wheel(name, version string) func(h *formattest.Host) error {
	file := strings.NewReplacer("-", "_", ".", "_").Replace(name) + "-" + version + "-py3-none-any.whl"
	return uploadFile(name, version, file, wheelOf(name, version, version))
}

func sdist(name, version string) func(h *formattest.Host) error {
	return uploadFile(name, version, name+"-"+version+".tar.gz", sdistOf(name, version, version))
}
