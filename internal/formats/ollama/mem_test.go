package ollama

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
)

// twin is the in-memory twin of the data port: the rows of ollama_manifests and ollama_references by name and digest, and the items it
// reads through the Host it is bound to, as the PostgreSQL port reads the items table.
type twin struct {
	host *formattest.Host

	mu        sync.Mutex
	manifests map[mkey]rows.Manifest
	refs      map[mkey][]rows.Reference
	published []rows.Published
	remote    remoteTwin
	// deleted are the events ollama.manifest.deleted, tombstones the marks a replay wrote (R-OLL-020).
	deleted    []rows.ManifestDeleted
	restored   []rows.ManifestRestored
	tombstones map[mkey]bool
	// fileVersions are the version IDs StoredFile was asked by.
	fileVersions []int64
}

type mkey struct {
	name   string
	digest [32]byte
}

var _ Store = (*twin)(nil)

func newTwin() *twin {
	return &twin{manifests: map[mkey]rows.Manifest{}, refs: map[mkey][]rows.Reference{}, tombstones: map[mkey]bool{}}
}

func (t *twin) RecordManifestDeleted(_ context.Context, _ formats.Tx, in rows.ManifestDeleted) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.deleted = append(t.deleted, in)
	return nil
}

// journaled are the events ollama.manifest.deleted, "<name>@sha256:<digest>" in order.
func (t *twin) journaled() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, d := range t.deleted {
		out = append(out, fmt.Sprintf("%s@sha256:%x", d.Name, d.Digest))
	}
	return out
}

func (t *twin) RecordManifestRestored(_ context.Context, _ formats.Tx, in rows.ManifestRestored) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.restored = append(t.restored, in)
	return nil
}

// withhold writes the mark the journal replay writes.
func (t *twin) withhold(name string, d [32]byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tombstones[mkey{name, d}] = true
}

// NameWithheld answers known, as a replica that has read its set does.
func (t *twin) NameWithheld(_ int64, name string) (withheld, known bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k := range t.tombstones {
		if k.name == name {
			return true, true
		}
	}
	return false, true
}

func (t *twin) ItemWithheld(ctx context.Context, _ int64, name, path string) (bool, error) {
	it, ok, err := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: path})
	if err != nil || !ok || len(it.Digests.SHA256) != 32 {
		return false, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tombstones[mkey{name, [32]byte(it.Digests.SHA256)}], nil
}

func (t *twin) BlobServed(_ context.Context, _ int64, name string, blob [32]byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	marked := false
	for k := range t.tombstones {
		marked = marked || k.name == name
	}
	if !marked {
		return true, nil
	}
	for k, refs := range t.refs {
		if k.name == name && !t.tombstones[k] && slices.ContainsFunc(refs, func(r rows.Reference) bool { return r.Target == blob }) {
			return true, nil
		}
	}
	return false, nil
}

func (t *twin) WithheldAmong(_ context.Context, _ formats.Tx, _ int64, name string, ds [][32]byte) ([][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [][32]byte
	for _, d := range ds {
		if t.tombstones[mkey{name, d}] {
			out = append(out, d)
		}
	}
	return out, nil
}

func (t *twin) WithheldVersions(context.Context, []string) ([]int64, error) { return nil, nil }

func (t *twin) ExistingItems(ctx context.Context, _ formats.Tx, _ int64, paths []string) (map[string]int64, error) {
	out := map[string]int64{}
	if t.host == nil {
		return out, nil
	}
	for _, p := range paths {
		it, ok, err := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: p})
		if err != nil {
			return nil, err
		}
		if ok && !it.Folder {
			out[p] = it.Size
		}
	}
	return out, nil
}

func (t *twin) PutManifest(_ context.Context, _ formats.Tx, in rows.ManifestInput) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := mkey{in.Name, in.Digest}
	if _, ok := t.manifests[k]; ok {
		return nil
	}
	t.manifests[k] = in.Manifest
	t.refs[k] = append([]rows.Reference(nil), in.References...)
	return nil
}

func (t *twin) HasManifest(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.manifests[mkey{name, d}]
	return ok, nil
}

func (t *twin) References(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) ([]rows.Reference, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]rows.Reference(nil), t.refs[mkey{name, d}]...), nil
}

func (t *twin) ReferencedByAny(_ context.Context, _ formats.Tx, _ int64, name string, targets [][32]byte) (map[[32]byte][][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	asked := make(map[[32]byte]bool, len(targets))
	for _, d := range targets {
		asked[d] = true
	}
	out := map[[32]byte][][32]byte{}
	for k, refs := range t.refs {
		for _, r := range refs {
			if k.name == name && asked[r.Target] && !slices.Contains(out[r.Target], k.digest) {
				out[r.Target] = append(out[r.Target], k.digest)
			}
		}
	}
	for _, holders := range out {
		slices.SortFunc(holders, func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
	}
	return out, nil
}

func (t *twin) ManifestsAmong(_ context.Context, _ formats.Tx, _ int64, name string, ds [][32]byte) ([][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(ds), func(d [32]byte) bool { _, ok := t.manifests[mkey{name, d}]; return !ok }), nil
}

func (t *twin) TagsPointingAt(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) ([]string, error) {
	if t.host == nil {
		return nil, nil
	}
	var out []string
	for p, got := range t.host.LiveItems(name + "/" + dirTags + "/") {
		if got == d {
			out = append(out, strings.TrimPrefix(p, name+"/"+dirTags+"/"))
		}
	}
	slices.Sort(out)
	return out, nil
}

// TagTargets reads a tag item of the bound host, else a remote's listed tag by its document, as the PostgreSQL port reads the items
// table and the remote's cache entries.
func (t *twin) TagTargets(ctx context.Context, _ formats.Tx, _ int64, paths []string) (map[string][32]byte, error) {
	out := map[string][32]byte{}
	for _, p := range paths {
		if t.host != nil {
			it, ok, err := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: p})
			if err != nil {
				return nil, err
			}
			if ok && !it.Folder && len(it.Digests.SHA256) == 32 {
				out[p] = [32]byte(it.Digests.SHA256)
				continue
			}
		}
		t.mu.Lock()
		for _, v := range t.remote.versions {
			if TagPath(v.name, v.tag) == p {
				out[p] = sha256.Sum256(v.doc)
			}
		}
		t.mu.Unlock()
	}
	return out, nil
}

// CopyManifests writes the source's rows under the target name; the twin keeps one repository's rows, so a copy under the same name
// changes nothing.
func (t *twin) CopyManifests(_ context.Context, _ formats.Tx, in rows.ManifestCopy) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, d := range in.Digests {
		m, ok := t.manifests[mkey{in.FromName, d}]
		k := mkey{in.ToName, d}
		if _, have := t.manifests[k]; !ok || have {
			continue
		}
		m.Name, m.RepoID = in.ToName, in.ToRepoID
		t.manifests[k] = m
		t.refs[k] = append([]rows.Reference(nil), t.refs[mkey{in.FromName, d}]...)
	}
	return nil
}

func (t *twin) RemoveManifest(_ context.Context, _ formats.Tx, _ int64, name string, d [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.manifests, mkey{name, d})
	delete(t.refs, mkey{name, d})
	return nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, p rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, p)
	return nil
}

func (t *twin) StoredTags(ctx context.Context, _ int64, name string, limit int) ([]string, error) {
	if t.host == nil {
		return nil, nil
	}
	vs, _, err := t.host.Packages().Versions(ctx, t.host.Ref(), name)
	if err != nil {
		return nil, err
	}
	var out []string
	for i := len(vs) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, vs[i].Version)
	}
	return out, nil
}

// VersionSizes reads each name's versions from the bound host, the manifest each tag's item holds from the rows, and adds the children's
// rows of a list, as the PostgreSQL port's statement does; a remote's listed tag, by its negative ID, holds the manifest of its document.
func (t *twin) VersionSizes(ctx context.Context, versionIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	for _, id := range versionIDs {
		if v, ok := t.listedTag(id); ok {
			if n, found := t.modelSize(v.name, sha256.Sum256(v.doc)); found {
				out[id] = n
			}
		}
	}
	if t.host == nil {
		return out, nil
	}
	t.mu.Lock()
	names := map[string]bool{}
	for k := range t.manifests {
		names[k.name] = true
	}
	t.mu.Unlock()
	for name := range names {
		vs, _, err := t.host.Packages().Versions(ctx, t.host.Ref(), name)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if !slices.Contains(versionIDs, int64(v.ID)) {
				continue
			}
			it, ok, err := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: TagPath(name, v.Version)})
			if err != nil || !ok || len(it.Digests.SHA256) != 32 {
				return nil, err
			}
			if n, found := t.modelSize(name, [32]byte(it.Digests.SHA256)); found {
				out[int64(v.ID)] = n
			}
		}
	}
	return out, nil
}

// modelSize is the manifest's row with the config and the layers it names, and a list's children's rows the same.
func (t *twin) modelSize(name string, d [32]byte) (int64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	m, found := t.manifests[mkey{name, d}]
	if !found {
		return 0, false
	}
	n := m.Size + m.ContentSize
	for _, r := range t.refs[mkey{name, m.Digest}] {
		if c, ok := t.manifests[mkey{name, r.Target}]; ok && r.Kind == "child" {
			n += c.Size + c.ContentSize
		}
	}
	return n, true
}

// StoredFile reads a live item of the bound host, as the PostgreSQL port reads the items table, and a remote's listed tag by its
// document. It records the version IDs it is asked by, which the view's tests compare with the version's.
func (t *twin) StoredFile(ctx context.Context, versionID int64, path string, max int64) ([]byte, int64, bool, error) {
	t.mu.Lock()
	t.fileVersions = append(t.fileVersions, versionID)
	t.mu.Unlock()
	if v, ok := t.listedTag(versionID); ok && path == TagPath(v.name, v.tag) {
		return v.doc[:min(max, int64(len(v.doc)))], int64(len(v.doc)), true, nil
	}
	if t.host == nil {
		return nil, 0, false, nil
	}
	it, ok, err := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: path})
	if err != nil || !ok || it.Folder {
		return nil, 0, false, err
	}
	rc, err := t.host.Items().Open(ctx, it)
	if err != nil {
		return nil, 0, false, err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, min(max, it.Size)))
	return body, it.Size, err == nil, err
}

// rowsOf are the digests of the manifest rows of a name, sorted.
func (t *twin) rowsOf(name string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for k := range t.manifests {
		if k.name == name {
			out = append(out, DigestText(k.digest))
		}
	}
	slices.Sort(out)
	return out
}

// proceedResolver lets every first version through the shadowing check.
type proceedResolver struct{ formattest.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// memSessions is the upload-session port as the host implements it, to the extent a format can tell: a session belongs to the binding it
// was started with, an offset other than the received count is a 416 that reports the count, a digest that is not the computed one is
// DIGEST_INVALID and stores nothing.
type memSessions struct {
	// UploadSessions stands for the calls of a session held for a later commit (ADR-537), which the format never makes.
	formats.UploadSessions
	h *formattest.Host

	mu       sync.Mutex
	sessions map[uuid.UUID]*memSession
	started  int
	// declared is the length the last start declared.
	declared int64
}

type memSession struct {
	binding string
	data    []byte
}

func newSessions() *memSessions { return &memSessions{sessions: map[uuid.UUID]*memSession{}} }

func (m *memSessions) find(ref formats.SessionRef) (*memSession, error) {
	s, ok := m.sessions[ref.ID]
	if !ok || s.binding != ref.Binding {
		return nil, errs.E(errs.NotFound, errs.CodeUploadUnknown, "The upload does not exist.")
	}
	return s, nil
}

func (m *memSessions) Start(_ context.Context, _ *formats.Request, target formats.RepoRef, binding string, declared int64) (formats.UploadSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.started++
	m.declared = declared
	id := uuid.New()
	m.sessions[id] = &memSession{binding: binding}
	return formats.UploadSession{ID: id, Target: target, Binding: binding, PartSize: 5 << 20}, nil
}

func (m *memSessions) Get(_ context.Context, _ *formats.Request, ref formats.SessionRef) (formats.UploadSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.find(ref)
	if err != nil {
		return formats.UploadSession{}, err
	}
	return formats.UploadSession{ID: ref.ID, Binding: s.binding, Received: int64(len(s.data))}, nil
}

func (m *memSessions) Append(_ context.Context, _ *formats.Request, ref formats.SessionRef, offset int64, body io.Reader) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.find(ref)
	if err != nil {
		return 0, err
	}
	if offset >= 0 && offset != int64(len(s.data)) {
		return int64(len(s.data)), errs.E(errs.RangeNotSatisfiable, errs.CodeUploadInvalid, "The chunk does not start at the received count.")
	}
	if body != nil {
		b, _ := io.ReadAll(body)
		s.data = append(s.data, b...)
	}
	return int64(len(s.data)), nil
}

func (m *memSessions) Finalize(_ context.Context, _ *formats.Request, ref formats.SessionRef, offset int64, sum [32]byte, last io.Reader, c formats.Commit) (formats.Committed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.find(ref)
	if err != nil {
		return formats.Committed{}, err
	}
	if offset >= 0 && offset != int64(len(s.data)) {
		return formats.Committed{Received: int64(len(s.data))}, errs.E(errs.RangeNotSatisfiable, errs.CodeUploadInvalid, "The chunk does not start at the received count.")
	}
	var b []byte
	if last != nil {
		b, _ = io.ReadAll(last)
	}
	all := append(append([]byte(nil), s.data...), b...)
	if sha256.Sum256(all) != sum {
		return formats.Committed{}, errs.E(errs.Invalid, errs.CodeUploadDigestInvalid, "The digest of the content differs from the digest the request names.")
	}
	m.h.PutItem(c.Path.Path, c.MediaType, all)
	delete(m.sessions, ref.ID)
	return formats.Committed{Created: true}, nil
}

func (m *memSessions) Abort(_ context.Context, _ *formats.Request, ref formats.SessionRef) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.find(ref); err != nil {
		return err
	}
	delete(m.sessions, ref.ID)
	return nil
}

// hostOptions is a fresh host over the twin, the session port and a resolver that lets every push through.
func hostOptions() formattest.HostOptions {
	return formattest.HostOptions{Data: newTwin(), Resolver: proceedResolver{}, Uploads: newSessions()}
}

// bind gives the twin and the session port the Host they read and write items through.
func bind(h *formattest.Host) *twin {
	tw := h.FormatData(ID).(*twin)
	tw.host = h
	if up, ok := h.Uploads().(*memSessions); ok {
		up.h = h
	}
	return tw
}

// fixture is a bound Host with the helpers a client's requests need.
type fixture struct {
	t    *testing.T
	h    *formattest.Host
	twin *twin
	up   *memSessions
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	h := formattest.NewHost(New(), hostOptions())
	return &fixture{t: t, h: h, twin: bind(h), up: h.Uploads().(*memSessions)}
}

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

// blob is a config or a layer of a test model: bytes, its media type and its digest.
type blob struct {
	mediaType string
	data      []byte
}

func (b blob) digest() string { return digest(b.data) }

// model is a small model: a config and a GGUF layer and a template, of a few bytes each, with a seed that makes them its own.
func model(seed string) (cfg blob, layers []blob) {
	cfg = blob{"application/vnd.docker.container.image.v1+json", []byte(`{"model_format":"gguf","model_family":"llama","seed":"` + seed + `"}`)}
	layers = []blob{
		{"application/vnd.ollama.image.model", []byte("GGUF\x03\x00\x00\x00" + seed)},
		{"application/vnd.ollama.image.template", []byte("{{ .Prompt }} " + seed)},
	}
	return cfg, layers
}

// manifestOf is the JSON of a model's manifest, as Ollama writes it.
func manifestOf(cfg blob, layers []blob) []byte {
	type desc struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Size      int    `json:"size"`
	}
	ls := make([]desc, len(layers))
	for i, l := range layers {
		ls[i] = desc{l.mediaType, l.digest(), len(l.data)}
	}
	b, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": TypeModel,
		"config": desc{cfg.mediaType, cfg.digest(), len(cfg.data)}, "layers": ls,
	})
	if err != nil {
		panic(err)
	}
	return b
}

// listOf is the JSON of a model list naming the children by digest, with a runner and a format each.
func listOf(children ...[]byte) []byte {
	type child struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
		Runner    string `json:"runner"`
		Format    string `json:"format"`
	}
	cs := make([]child, len(children))
	for i, c := range children {
		cs[i] = child{TypeModel, digest(c), "llamarunner", "gguf"}
	}
	b, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": TypeList, "manifests": cs})
	if err != nil {
		panic(err)
	}
	return b
}

// putBlobs stores blobs under a name as an upload would.
func putBlobs(h *formattest.Host, name string, bs ...blob) {
	for _, b := range bs {
		h.PutItem(BlobPath(name, b.digest()), blobContentType, b.data)
	}
}

// pushManifest sends PUT <name>/manifests/<ref> with the body and its type.
func pushManifest(h *formattest.Host, name, ref, mediaType string, body []byte) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPut, "v2/"+name+"/manifests/"+ref, bytes.NewReader(body), false, func(r *http.Request) {
		r.Header.Set("Content-Type", mediaType)
		r.ContentLength = int64(len(body))
	})
}

// pushModel stores the blobs of the seed's model under the name and pushes its manifest as the tag, as `ollama push` does.
func pushModel(name, tag, seed string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		bind(h)
		cfg, layers := model(seed)
		putBlobs(h, name, append([]blob{cfg}, layers...)...)
		r, err := pushManifest(h, name, tag, TypeModel, manifestOf(cfg, layers))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("push %s:%s: %d %s", name, tag, r.Code, r.Body.String())
		}
		return err
	}
}

// pushList stores the blobs of the seed's model and the model itself as blobs of the name, as a list's child is stored (Q-OLL-8), and
// pushes a list naming it as the tag.
func pushList(name, tag, seed string) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		bind(h)
		cfg, layers := model(seed)
		child := manifestOf(cfg, layers)
		putBlobs(h, name, cfg, layers[0], layers[1], blob{data: child})
		r, err := pushManifest(h, name, tag, TypeList, listOf(child))
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("push %s:%s: %d %s", name, tag, r.Code, r.Body.String())
		}
		return err
	}
}
