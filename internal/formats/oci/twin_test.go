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
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// twin is the in-memory twin of the data port for the tests of the handlers: the rows of the manifests a push wrote, the references,
// and the reads of the package view over the in-memory Host's items and package rows. The methods of the list
// and delete side are not built here (they panic on the embedded nil interface, which a test of that side replaces).
type twin struct {
	Store
	host *formattest.Host

	mu        sync.Mutex
	manifests map[mkey]rows.Manifest
	refs      map[mkey][]rows.Reference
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
	// configReads are the manifests whose configuration's or chart content layer's read a blob's commit queued (R-OCI-040, Q-OCI-348).
	configReads []mkey
	// attestations are the manifest digests AttestationReferrers names as Quader's attestation referrers (R-SIG-054).
	attestations map[[32]byte]bool
	// history holds the records of earlier images by tag and digest, renewed as the port renews them (R-OCI-058); earlier is what
	// EarlierImages answers, by version id.
	history map[historyKey]rows.TagReplaced
	earlier map[int64]rows.EarlierImages
	// depends are the calls of PutDependencies in order, "<repository id> <name>:<tag>" (R-API-086).
	depends []string
}

func (t *twin) PutDependencies(_ context.Context, _ formats.Tx, repoID int64, name, tag string, _ [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.depends = append(t.depends, fmt.Sprintf("%d %s:%s", repoID, name, tag))
	return nil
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

func (t *twin) EarlierImages(_ context.Context, ids []int64, limit, _ int) (map[int64]rows.EarlierImages, error) {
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
	return &twin{manifests: map[mkey]rows.Manifest{}, refs: map[mkey][]rows.Reference{}, calls: map[string]int{}}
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
	if m, ok := t.manifests[k]; ok {
		if m.LayersUnread && !in.LayersUnread {
			m.Attachment, m.Image, m.LayersUnread = in.Attachment, in.Image, false
			t.manifests[k] = m
		}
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

// ServeFacts reads the layers of the row's blobs, as the port's statement does.
func (t *twin) ServeFacts(_ context.Context, _ formats.Tx, repo int64, name string, d [32]byte, mediaTypes []string) (rows.ServeFacts, error) {
	t.note("ServeFacts")
	t.mu.Lock()
	defer t.mu.Unlock()
	m := t.manifests[mkey{repo, name, d}]
	out := rows.ServeFacts{LayersUnread: m.LayersUnread, SignaturesUnasked: t.unasked(mkey{repo, name, d}, m)}
	for _, l := range layersOf(m) {
		if out.Layer == nil && slices.Contains(mediaTypes, l.MediaType) {
			out.Layer = &rows.BlobDescriptor{Digest: l.Digest, MediaType: l.MediaType}
		}
	}
	return out, nil
}

// unasked is the port's answer whether the signatures of a top-level manifest of a remote were never asked for; the twin of a local
// repository is not told apart, and no read of one asks.
func (t *twin) unasked(k mkey, m rows.Manifest) bool {
	index := m.MediaType == manifest.MediaTypeImageIndex || m.MediaType == manifest.MediaTypeDockerList
	if m.Digest != k.digest || m.Attachment || m.LayersUnread || m.Subject != nil && !m.Image && !index && m.ConfigDigest == nil {
		return false
	}
	for of, refs := range t.refs {
		if of.name == k.name && slices.ContainsFunc(refs, func(r rows.Reference) bool { return r.Target == k.digest }) {
			return false
		}
	}
	return !slices.Contains(t.fetches, SignatureFetchTarget(k.name, digestText(k.digest)))
}

// layersOf are the layers a row keeps.
func layersOf(m rows.Manifest) []rows.BlobDescriptor {
	var ib rows.ImageBlobs
	if len(m.Blobs) == 0 || json.Unmarshal(m.Blobs, &ib) != nil {
		return nil
	}
	return ib.Layers
}

func (t *twin) WaitingLayers(_ context.Context, repo int64, name string, d [32]byte) ([]string, error) {
	t.note("WaitingLayers")
	t.mu.Lock()
	defer t.mu.Unlock()
	m := t.manifests[mkey{repo, name, d}]
	if !m.LayersUnread {
		return nil, nil
	}
	var out []string
	for _, l := range layersOf(m) {
		out = append(out, l.Digest)
	}
	return out, nil
}

func (t *twin) SettleLayers(_ context.Context, repo int64, name string, d [32]byte, attachment bool) error {
	t.note("SettleLayers")
	t.mu.Lock()
	defer t.mu.Unlock()
	k := mkey{repo, name, d}
	if m, ok := t.manifests[k]; ok && m.LayersUnread {
		m.Attachment, m.Image, m.LayersUnread = attachment, !attachment, false
		t.manifests[k] = m
	}
	return nil
}

func (t *twin) References(_ context.Context, _ formats.Tx, repo int64, name string, d [32]byte) ([]rows.Reference, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	refs, ok := t.refs[mkey{repo, name, d}]
	if !ok {
		refs = t.refs[manifestKey(name, d)] // seeded by putManifest, of the one repository under test
	}
	return append([]rows.Reference(nil), refs...), nil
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
		if _, ok := t.tagDigest(ctx, name, vs[i].Version); ok {
			out = append(out, vs[i].Version)
		}
	}
	return out, nil
}

func (t *twin) TagSizes(ctx context.Context, versionIDs []int64) (map[int64]rows.TagSize, error) {
	t.note("TagSizes")
	out := map[int64]rows.TagSize{}
	views, err := t.tagViews(ctx, versionIDs)
	for _, tv := range views {
		out[tv.VersionID] = tv.Sizes
	}
	return out, err
}

// NamedLatest is the statement OCINamedLatest over the twin: for each asked tag whose manifest is a build cache or that is a commit tag,
// the other tags of its name that are neither, releases highest first, then pre-releases, then the tags no order ranks newest first; a
// cache's commit tags after them, newest first.
func (t *twin) NamedLatest(ctx context.Context, versionIDs []int64, limit int) (map[int64][]string, error) {
	t.note("NamedLatest")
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
		case commitTag(tag):
			return -1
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
		named := slices.DeleteFunc(slices.Clone(others), func(v string) bool { return commitTag(v) })
		for _, v := range vs {
			if !containsID(versionIDs, int64(v.ID)) {
				continue
			}
			var got []string
			switch {
			case cache[v.Version]:
				got = others
			case commitTag(v.Version):
				got = named
			}
			if len(got) > limit {
				got = got[:limit]
			}
			if len(got) > 0 {
				out[int64(v.ID)] = got
			}
		}
	}
	return out, nil
}

func (t *twin) TagViews(ctx context.Context, versionIDs []int64, maxChildren int) ([]rows.TagView, error) {
	t.note("TagViews")
	views, err := t.tagViews(ctx, versionIDs)
	for i := range views {
		views[i].Children = views[i].Children[:min(len(views[i].Children), maxChildren)]
	}
	return views, err
}

// countOf counts children the way the statement of TagSizes counts them.
func countOf(contentSize int64, children []rows.Child) rows.TagSize {
	out := rows.TagSize{ContentSize: contentSize}
	for _, c := range children {
		out.Children++
		attestation := c.Platform == rows.AttestationPlatform
		if !attestation {
			out.Platforms++
		}
		if !c.Stored {
			continue
		}
		out.ChildrenStored++
		out.ChildrenSize += c.ContentSize
		if !attestation {
			out.PlatformsStored++
			out.PlatformsSize += c.ContentSize
		}
	}
	return out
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
			tv := rows.TagView{
				VersionID: int64(v.ID), Tag: v.Version, Digest: d, MediaType: m.MediaType, ArtifactType: m.ArtifactType, Image: m.Image,
				Size: m.Size,
			}
			t.mu.Lock()
			for _, r := range t.refs[mkey{repo, name, d}] {
				if r.Kind != rows.KindManifest {
					continue
				}
				c, stored := t.manifests[mkey{repo, name, r.Target}]
				tv.Children = append(tv.Children, rows.Child{Platform: r.Platform, Digest: r.Target, Stored: stored, MediaType: c.MediaType, Size: c.Size, ContentSize: c.ContentSize})
			}
			t.mu.Unlock()
			tv.Sizes = countOf(m.ContentSize, tv.Children)
			rank := func(c rows.Child) int {
				switch c.Platform {
				case rows.AttestationPlatform:
					return 2
				case "":
					return 1
				}
				return 0
			}
			sort.SliceStable(tv.Children, func(i, j int) bool {
				a, b := tv.Children[i], tv.Children[j]
				return rank(a) < rank(b) || rank(a) == rank(b) && a.Platform < b.Platform
			})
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

// TagFacts is the twin of the statement OCITagFacts: the tag's manifest row and the rows of the children it holds, in platform order and
// those the statement reads; its annotations are whole in a summary too.
func (t *twin) TagFacts(ctx context.Context, versionIDs []int64, full bool, maxChildren int) ([]rows.TagFacts, error) {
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
				f.Blobs, f.ConfigFacts, f.ChartFiles = m.Blobs, m.ConfigFacts, m.ChartFiles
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
		for i, c := range tv.Children {
			if !full && (len(tf.Children) == 1 || c.Platform == rows.AttestationPlatform) || full && i >= maxChildren {
				continue
			}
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

// QueueBlobReads is the twin of the data port's queueing of oci-describe: it records the manifests that wait for the blob as their
// configuration, as their chart's content layer or as their build cache's config, as the job's queue would hold them.
func (t *twin) QueueBlobReads(_ context.Context, _ formats.Tx, repo int64, name string, blob [32]byte) error {
	t.note("QueueBlobReads")
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, m := range t.manifests {
		if k.repo != repo || k.name != name {
			continue
		}
		if (m.ConfigDigest != nil && *m.ConfigDigest == blob && m.ConfigFacts == nil) ||
			(m.ChartLayer != nil && *m.ChartLayer == blob && m.ChartFiles == nil) ||
			(m.CacheConfigUnread != nil && *m.CacheConfigUnread == blob) {
			t.configReads = append(t.configReads, k)
		}
	}
	return nil
}
