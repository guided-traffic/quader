package oci

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// twin is the in-memory twin of the data port for the tests of the handlers: the rows of the manifests a push wrote, the references,
// the withheld marks, and the reads of the package view over the in-memory Host's items and package rows. The methods of the list
// and delete side are not built here (they panic on the embedded nil interface, which a test of that side replaces).
type twin struct {
	Store
	host *formattest.Host

	mu        sync.Mutex
	manifests map[mkey]rows.Manifest
	refs      map[mkey][]rows.Reference
	withheld  map[mkey]bool
	// lists is the state of the list and delete side (store_twin_test.go).
	lists *lists
	// calls counts the port's calls by name, for the tests that pin what a request asks.
	calls map[string]int
	// finds are the searches ViewFind was asked; findIDs its answer.
	finds   []findCall
	findIDs []int64
	// hideInTx names item paths the existence check inside a commit transaction does not find: a removal that wins the race.
	hideInTx map[string]bool
	// fetches are the targets of the background fetch of signatures the format queued (R-SIG-026).
	fetches []string
	// published are the versions package.published was recorded for (R-REPO-048).
	published []rows.Published
	// blobs are what OpenBlob reads, by digest.
	blobs map[[32]byte][]byte
	// configReads are the manifests whose configuration's read a blob's commit queued (R-OCI-040).
	configReads []mkey
	// attestations are the manifest digests AttestationReferrers names as Quader's attestation referrers (R-SIG-054).
	attestations map[[32]byte]bool
	// namesUnread makes NameWithheld answer as a replica that has not read its set of image names with a mark yet.
	namesUnread bool
	// history holds the records of earlier images by tag and digest, renewed as the port renews them (R-OCI-058); earlier is what
	// EarlierImages answers, by version id.
	history map[historyKey]rows.TagReplaced
	earlier map[int64]rows.EarlierImages
}

type historyKey struct {
	name, tag string
	digest    [32]byte
}

// RecordTagReplaced keeps one record per tag and digest, as the port's statement does, and only for a manifest the twin holds.
func (t *twin) RecordTagReplaced(_ context.Context, tx formats.Tx, in rows.TagReplaced) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.manifests[mkey{in.RepoID, in.Name, in.Digest}]; !ok {
		return nil
	}
	if t.history == nil {
		t.history = map[historyKey]rows.TagReplaced{}
	}
	k := historyKey{in.Name, in.Tag, in.Digest}
	prev, had := t.history[k]
	t.history[k] = in
	if rb, ok := tx.(rollbacker); ok {
		rb.OnRollback(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			if had {
				t.history[k] = prev
			} else {
				delete(t.history, k)
			}
		})
	}
	return nil
}

func (t *twin) EarlierImages(_ context.Context, ids []int64, limit int) (map[int64]rows.EarlierImages, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := map[int64]rows.EarlierImages{}
	for _, id := range ids {
		if e, ok := t.earlier[id]; ok {
			e.Images = e.Images[:min(len(e.Images), limit)]
			out[id] = e
		}
	}
	return out, nil
}

func (t *twin) RecordPublished(_ context.Context, _ formats.Tx, in rows.Published) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.published = append(t.published, in)
	return nil
}

type mkey struct {
	repo   int64
	name   string
	digest [32]byte
}

func newTwin() *twin {
	return &twin{manifests: map[mkey]rows.Manifest{}, refs: map[mkey][]rows.Reference{}, withheld: map[mkey]bool{}, calls: map[string]int{}}
}

func (t *twin) note(name string) {
	t.mu.Lock()
	t.calls[name]++
	t.mu.Unlock()
}

// rollbacker is the opaque transaction of the in-memory Host, which runs a function when the transaction ends without a commit.
type rollbacker interface{ OnRollback(func()) }

func (t *twin) PutManifest(_ context.Context, tx formats.Tx, in rows.ManifestInput) error {
	t.note("PutManifest")
	k := mkey{in.RepoID, in.Name, in.Digest}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.manifests[k]; ok {
		return nil
	}
	stored := in.Manifest
	seen := map[[32]byte]bool{}
	var refs []rows.Reference
	var children bool
	var sum int64
	for _, r := range in.References {
		if !seen[r.Target] {
			seen[r.Target] = true
			refs = append(refs, r)
			if r.Kind == rows.KindManifest {
				children = true
				if sum > maxInt64-t.manifests[mkey{in.RepoID, in.Name, r.Target}].ContentSize {
					sum = maxInt64
				} else {
					sum += t.manifests[mkey{in.RepoID, in.Name, r.Target}].ContentSize
				}
			}
		}
	}
	if children {
		stored.ContentSize = sum
	}
	t.manifests[k] = stored
	t.refs[k] = refs
	if rb, ok := tx.(rollbacker); ok {
		rb.OnRollback(func() {
			t.mu.Lock()
			delete(t.manifests, k)
			delete(t.refs, k)
			t.mu.Unlock()
		})
	}
	return nil
}

func (t *twin) Manifest(_ context.Context, repo int64, name string, d [32]byte) (rows.Manifest, bool, error) {
	t.note("Manifest")
	t.mu.Lock()
	defer t.mu.Unlock()
	m, ok := t.manifests[mkey{repo, name, d}]
	return m, ok, nil
}

// LayerOfTypes reads the layers of the row's blobs, as the port's statement does.
func (t *twin) LayerOfTypes(_ context.Context, _ formats.Tx, repo int64, name string, d [32]byte, mediaTypes []string) (rows.BlobDescriptor, bool, error) {
	t.note("LayerOfTypes")
	t.mu.Lock()
	defer t.mu.Unlock()
	var ib rows.ImageBlobs
	if m, ok := t.manifests[mkey{repo, name, d}]; !ok || len(m.Blobs) == 0 || json.Unmarshal(m.Blobs, &ib) != nil {
		return rows.BlobDescriptor{}, false, nil
	}
	for _, l := range ib.Layers {
		for _, mt := range mediaTypes {
			if l.MediaType == mt {
				return rows.BlobDescriptor{Digest: l.Digest, MediaType: l.MediaType}, true, nil
			}
		}
	}
	return rows.BlobDescriptor{}, false, nil
}

func (t *twin) References(_ context.Context, _ formats.Tx, repo int64, name string, d [32]byte) ([]rows.Reference, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]rows.Reference(nil), t.refs[mkey{repo, name, d}]...), nil
}

func (t *twin) Tombstone(_ context.Context, repo int64, name string, d [32]byte) (rows.Tombstone, bool, error) {
	t.note("Tombstone")
	t.mu.Lock()
	defer t.mu.Unlock()
	return rows.Tombstone{RepoID: repo, Name: name, Digest: d}, t.withheld[mkey{repo, name, d}], nil
}

// NameWithheld answers from the marks, as the replica's set of names does once it is read; namesUnread makes it answer as a set not yet
// read does.
func (t *twin) NameWithheld(repo int64, name string) (bool, bool) {
	t.note("NameWithheld")
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.namesUnread {
		return false, false
	}
	for k, w := range t.withheld {
		if w && k.repo == repo && k.name == name {
			return true, true
		}
	}
	return false, true
}

func (t *twin) BlobServed(_ context.Context, repo int64, name string, blob [32]byte) (bool, error) {
	t.note("BlobServed")
	t.mu.Lock()
	defer t.mu.Unlock()
	marked := false
	for k, w := range t.withheld {
		marked = marked || (w && k.repo == repo && k.name == name)
	}
	if !marked {
		return true, nil
	}
	for k, refs := range t.refs {
		if k.repo != repo || k.name != name || t.withheld[k] {
			continue
		}
		for _, r := range refs {
			if r.Target == blob {
				return true, nil
			}
		}
	}
	return false, nil
}

func (t *twin) ExistingItems(ctx context.Context, tx formats.Tx, repo int64, paths []string) (map[string]int64, error) {
	t.note("ExistingItems")
	out := map[string]int64{}
	for _, p := range paths {
		if t.host == nil { // a twin seeded without a host (graph) holds every item its rows name
			out[p] = 0
			continue
		}
		if tx != nil && t.hideInTx[p] {
			continue
		}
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

func (t *twin) TrashedOnly(_ context.Context, _ formats.Tx, _ int64, paths []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, p := range paths {
		if t.host != nil && t.host.Trashed(p) {
			out[p] = true
		}
	}
	return out, nil
}

func (t *twin) WithheldAmong(_ context.Context, _ formats.Tx, repo int64, name string, ds [][32]byte) ([][32]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out [][32]byte
	for _, d := range ds {
		if t.withheld[mkey{repo, name, d}] {
			out = append(out, d)
		}
	}
	return out, nil
}

// tagDigest is the digest the tag item of a tag holds.
func (t *twin) tagDigest(ctx context.Context, name, tag string) ([32]byte, bool) {
	it, ok, _ := t.host.Items().Stat(ctx, t.host.Ref(), formats.Path{Path: TagPath(name, tag)})
	var d [32]byte
	if !ok {
		return d, false
	}
	copy(d[:], it.Digests.SHA256)
	return d, true
}

func (t *twin) StoredTags(ctx context.Context, repo int64, name string, limit int) ([]string, error) {
	if t.host == nil {
		return nil, nil
	}
	vs, _, err := t.host.Packages().Versions(ctx, t.host.Ref(), name)
	if err != nil {
		return nil, err
	}
	var out []string
	for i := len(vs) - 1; i >= 0 && len(out) < limit; i-- {
		if d, ok := t.tagDigest(ctx, name, vs[i].Version); ok && !t.isWithheld(repo, name, d) {
			out = append(out, vs[i].Version)
		}
	}
	return out, nil
}

func (t *twin) isWithheld(repo int64, name string, d [32]byte) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.withheld[mkey{repo, name, d}]
}

func (t *twin) WithheldVersions(ctx context.Context, _ []string) ([]int64, error) {
	if t.host == nil {
		return nil, nil
	}
	var out []int64
	for key := range t.withheld {
		vs, _, _ := t.host.Packages().Versions(ctx, t.host.Ref(), key.name)
		for _, v := range vs {
			if d, ok := t.tagDigest(ctx, key.name, v.Version); ok && d == key.digest {
				out = append(out, int64(v.ID))
			}
		}
	}
	return out, nil
}

func (t *twin) TagSizes(ctx context.Context, versionIDs []int64) (map[int64]rows.TagSize, error) {
	t.note("TagSizes")
	out := map[int64]rows.TagSize{}
	views, err := t.tagViews(ctx, versionIDs)
	for _, tv := range views {
		out[tv.VersionID] = rows.SizeOf(tv)
	}
	return out, err
}

// BuildCacheLatest is the statement OCIBuildCacheLatest over the twin: for each asked tag whose manifest is a build cache, the other
// tags of its name that are none, releases highest first, then pre-releases, then the tags no order ranks newest first.
func (t *twin) BuildCacheLatest(ctx context.Context, versionIDs []int64, limit int) (map[int64][]string, error) {
	t.note("BuildCacheLatest")
	if t.host == nil {
		return nil, nil
	}
	t.mu.Lock()
	names := map[string]int64{}
	for k := range t.manifests {
		names[k.name] = k.repo
	}
	t.mu.Unlock()
	a := viewAdapter{}
	class := func(tag string) int {
		switch {
		case !isVersion(tag):
			return 0
		case a.Prerelease(tag):
			return 1
		}
		return 2
	}
	out := map[int64][]string{}
	for name, repo := range names {
		vs, _, err := t.host.Packages().Versions(ctx, t.host.Ref(), name)
		if err != nil {
			return nil, err
		}
		cache := map[string]bool{}
		created := map[string]time.Time{}
		for _, v := range vs {
			d, _ := t.tagDigest(ctx, name, v.Version)
			t.mu.Lock()
			cache[v.Version] = t.manifests[mkey{repo, name, d}].ArtifactType == manifest.MediaTypeBuildCacheConfig
			t.mu.Unlock()
			created[v.Version] = v.CreatedAt
		}
		var others []string
		for _, v := range vs {
			if !cache[v.Version] {
				others = append(others, v.Version)
			}
		}
		sort.Slice(others, func(i, j int) bool {
			x, y := others[i], others[j]
			if cx, cy := class(x), class(y); cx != cy || cx > 0 {
				return cx > cy || (cx == cy && a.Compare(x, y) > 0)
			}
			return created[x].After(created[y]) || (created[x].Equal(created[y]) && x > y)
		})
		if len(others) > limit {
			others = others[:limit]
		}
		for _, v := range vs {
			if containsID(versionIDs, int64(v.ID)) && cache[v.Version] && len(others) > 0 {
				out[int64(v.ID)] = others
			}
		}
	}
	return out, nil
}

func (t *twin) TagViews(ctx context.Context, versionIDs []int64) ([]rows.TagView, error) {
	t.note("TagViews")
	return t.tagViews(ctx, versionIDs)
}

func (t *twin) tagViews(ctx context.Context, versionIDs []int64) ([]rows.TagView, error) {
	if t.host == nil {
		return nil, nil
	}
	t.mu.Lock()
	names := map[string]int64{}
	for k := range t.manifests {
		names[k.name] = k.repo
	}
	t.mu.Unlock()
	var out []rows.TagView
	for name, repo := range names {
		vs, _, err := t.host.Packages().Versions(ctx, t.host.Ref(), name)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			if !containsID(versionIDs, int64(v.ID)) {
				continue
			}
			d, ok := t.tagDigest(ctx, name, v.Version)
			t.mu.Lock()
			m, row := t.manifests[mkey{repo, name, d}]
			t.mu.Unlock()
			if !ok || !row {
				continue
			}
			tv := rows.TagView{VersionID: int64(v.ID), Tag: v.Version, Digest: d, MediaType: m.MediaType, ArtifactType: m.ArtifactType, Size: m.Size, ContentSize: m.ContentSize}
			t.mu.Lock()
			for _, r := range t.refs[mkey{repo, name, d}] {
				if r.Kind != rows.KindManifest {
					continue
				}
				c, stored := t.manifests[mkey{repo, name, r.Target}]
				tv.Children = append(tv.Children, rows.Child{Platform: r.Platform, Digest: r.Target, Stored: stored, MediaType: c.MediaType, Size: c.Size, ContentSize: c.ContentSize})
			}
			t.mu.Unlock()
			sort.SliceStable(tv.Children, func(i, j int) bool { return tv.Children[i].Platform < tv.Children[j].Platform })
			out = append(out, tv)
		}
	}
	return out, nil
}

func containsID(s []int64, x int64) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}

// fixture is a Host with the twin bound and helpers that push and pull as a client does.
type fixture struct {
	t    *testing.T
	f    *Format
	h    *formattest.Host
	twin *twin
}

func newFixture(t *testing.T, o formattest.HostOptions) *fixture {
	t.Helper()
	tw := newTwin()
	o.Data = tw
	if o.Resolver == nil {
		o.Resolver = proceedResolver{}
	}
	f := New()
	h := formattest.NewHost(f, o)
	tw.host = h
	return &fixture{t: t, f: f, h: h, twin: tw}
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	d := "sha256:" + hex.EncodeToString(s[:])
	sizes.Store(d, len(b))
	return d
}

// sizes are the lengths of the bytes sha was asked for, by digest, so that a manifest a test builds declares the sizes the items are
// stored with, as the push check demands (R-OCI-013).
var sizes sync.Map

// sizeOf is the length of the bytes of a digest sha computed, or otherwise for a digest of bytes no test made.
func sizeOf(digest string, otherwise int) int {
	if v, ok := sizes.Load(digest); ok {
		return v.(int)
	}
	return otherwise
}

// blob stores a blob item of an image name and returns its digest.
func (fx *fixture) blob(name string, data []byte) string {
	fx.t.Helper()
	d := sha(data)
	fx.h.PutItem(BlobPath(name, d), "application/octet-stream", data)
	return d
}

// request runs a request through the route table and the dispatcher's guarantees.
func (fx *fixture) request(method, path string, body []byte, ct string, mods ...func(*http.Request)) *formattest.Response {
	fx.t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	all := mods
	if ct != "" {
		all = append([]func(*http.Request){func(r *http.Request) { r.Header.Set("Content-Type", ct) }}, mods...)
	}
	all = append([]func(*http.Request){func(r *http.Request) {
		if body != nil {
			r.ContentLength = int64(len(body))
		}
	}}, all...)
	resp, err := fx.h.Serve(context.Background(), method, path, r, false, all...)
	if err != nil {
		fx.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func (fx *fixture) put(path string, body []byte, ct string, mods ...func(*http.Request)) *formattest.Response {
	fx.t.Helper()
	return fx.request(http.MethodPut, path, body, ct, mods...)
}

func (fx *fixture) get(path string, mods ...func(*http.Request)) *formattest.Response {
	fx.t.Helper()
	return fx.request(http.MethodGet, path, nil, "", mods...)
}

// errorCode is the code of the one entry of an error body, "" for a body that is none.
func errorCode(resp *formattest.Response) string {
	body := resp.Body.String()
	const key = `"code":"`
	i := strings.Index(body, key)
	if i < 0 {
		return ""
	}
	rest := body[i+len(key):]
	return rest[:strings.IndexByte(rest, '"')]
}

func (fx *fixture) wantStatus(resp *formattest.Response, status int, code string) {
	fx.t.Helper()
	if resp.Code != status || (code != "" && errorCode(resp) != code) {
		fx.t.Fatalf("status %d code %q, want %d %q: %s", resp.Code, errorCode(resp), status, code, resp.Body)
	}
}

// imageManifest builds an OCI image manifest over a config and layers (digest, size) and returns its bytes.
func imageManifestBytes(cfg string, layers ...string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, `{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{"mediaType":"application/vnd.oci.image.config.v1+json","digest":%q,"size":%d},"layers":[`, cfg, sizeOf(cfg, 2))
	for i, l := range layers {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"mediaType":"application/vnd.oci.image.layer.v1.tar+gzip","digest":%q,"size":%d}`, l, sizeOf(l, 3))
	}
	b.WriteString(`]}`)
	return []byte(b.String())
}

const (
	ctImage = "application/vnd.oci.image.manifest.v1+json"
	ctIndex = "application/vnd.oci.image.index.v1+json"
)

// image pushes a complete image (a config, a layer and a manifest) to the name under the reference and returns the manifest's bytes
// and digest.
func (fx *fixture) image(name, ref, layerSeed string) ([]byte, string) {
	fx.t.Helper()
	cfg := fx.blob(name, []byte("{}"))
	layer := fx.blob(name, []byte(layerSeed))
	m := imageManifestBytes(cfg, layer)
	resp := fx.put(name+"/manifests/"+ref, m, ctImage)
	fx.wantStatus(resp, http.StatusCreated, "")
	return m, sha(m)
}

// interleave registers fn as another client's request that completes after the push under test made its checks outside the
// transaction and before its transaction begins (formattest.Host.OnNextWrite). It fails the test when the callback fires before the
// checks of a push ran, which is what an earlier write added to a handler would cause: the race would then sit in front of the pre-check
// and the test would no longer exercise the decision in the transaction.
func (fx *fixture) interleave(fn func()) {
	fx.t.Helper()
	fx.twin.mu.Lock()
	before := fx.twin.calls["ExistingItems"]
	fx.twin.mu.Unlock()
	fx.h.OnNextWrite(func() {
		fx.twin.mu.Lock()
		after := fx.twin.calls["ExistingItems"]
		fx.twin.mu.Unlock()
		if after <= before {
			fx.t.Error("the interleaved request ran before the push made its checks outside the transaction")
		}
		fn()
	})
}

// proceedResolver is the virtual resolution of a host that has no virtual repository: the shadowing check lets a first push pass.
type proceedResolver struct{ formats.Resolver }

func (proceedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	return formats.ShadowOutcome{Proceed: true}, nil
}

// Resolved counts nothing.
func (proceedResolver) Resolved(*formats.Request, formats.ResolutionSource) {}

// TagFacts is the twin of the statement OCITagFacts: the tag's manifest row and the rows of the children it holds, in platform order.
func (t *twin) TagFacts(ctx context.Context, versionIDs []int64, full bool) ([]rows.TagFacts, error) {
	t.note("TagFacts")
	views, err := t.tagViews(ctx, versionIDs)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.TagFacts
	for _, tv := range views {
		name := ""
		for k := range t.manifests {
			if k.digest == tv.Digest {
				name = k.name
			}
		}
		of := func(platform string, m rows.Manifest) rows.ManifestFacts {
			f := rows.ManifestFacts{Platform: platform, Digest: m.Digest, Annotations: m.Annotations, ConfigDigest: m.ConfigDigest}
			if full {
				f.Blobs, f.ConfigFacts = m.Blobs, m.ConfigFacts
			}
			var cf rows.ConfigFacts
			if platform == "" && json.Unmarshal(m.ConfigFacts, &cf) == nil && cf.Chart != nil {
				f.ChartDeprecated = cf.Chart.Deprecated
			}
			return f
		}
		var repo int64
		for k := range t.manifests {
			if k.digest == tv.Digest && k.name == name {
				repo = k.repo
			}
		}
		tf := rows.TagFacts{VersionID: tv.VersionID, Image: of("", t.manifests[mkey{repo, name, tv.Digest}])}
		for _, c := range tv.Children {
			if m, ok := t.manifests[mkey{repo, name, c.Digest}]; ok {
				tf.Children = append(tf.Children, of(c.Platform, m))
			}
		}
		out = append(out, tf)
	}
	return out, nil
}

// ViewDeprecated finds nothing: the twin has no generic version ids of a repository's tags (see TagFacts).
func (t *twin) ViewDeprecated(context.Context, []string, int) ([]int64, error) { return nil, nil }

// ViewFind records the search it was asked and answers the ids of findIDs.
func (t *twin) ViewFind(_ context.Context, repos []string, text string, limit int) ([]int64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finds = append(t.finds, findCall{repos: repos, text: text, limit: limit})
	return t.findIDs, nil
}

// findCall is one ViewFind the twin was asked.
type findCall struct {
	repos []string
	text  string
	limit int
}

// QueueConfigRead is the twin of the data port's queueing of oci-describe: it records the manifests that wait for the blob as their
// configuration, as the job's queue would hold them.
func (t *twin) QueueConfigRead(_ context.Context, _ formats.Tx, repo int64, name string, config [32]byte) error {
	t.note("QueueConfigRead")
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, m := range t.manifests {
		if k.repo == repo && k.name == name && m.ConfigDigest != nil && *m.ConfigDigest == config && m.ConfigFacts == nil {
			t.configReads = append(t.configReads, k)
		}
	}
	return nil
}

// ChartFiles is the twin of the data port's chart reader: the files of the bytes a test put into blobs, read as a miss reads them.
func (t *twin) ChartFiles(ctx context.Context, sum [32]byte, _ int64) (chartarchive.Files, bool, error) {
	t.mu.Lock()
	b, ok := t.blobs[sum]
	t.mu.Unlock()
	if !ok {
		return chartarchive.Files{}, false, errs.E(errs.NotFound, errs.CodeNotFound, "no blob")
	}
	return chartarchive.Read(ctx, bytes.NewReader(b), chartarchive.Readme|chartarchive.Values), true, nil
}
