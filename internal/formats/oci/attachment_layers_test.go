package oci

import (
	"archive/tar"
	"bytes"
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// tarLayer is an uncompressed archive of one small file, 1.5 KiB without the end marks.
func tarLayer(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	content := []byte("quader\n")
	if err := w.WriteHeader(&tar.Header{Name: "etc/motd", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(content))}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// rowOf is the row the twin holds of a manifest of the image name app.
func (fx *fixture) rowOf(body []byte) rows.Manifest {
	fx.t.Helper()
	m, ok := fx.twin.manifests[mkey{fx.h.Ref().ID, "app", hexOf(sha(body))}]
	if !ok {
		fx.t.Fatalf("no row of %s", sha(body))
	}
	return m
}

// TestR_SIG_063_APushReadsTheLayersUnderAnImageConfig: a manifest pushed under an image config whose layers have the types of a signature
// is an attachment when its stored layers are documents, and an artifact and an image when one is an archive or empty or when it has none;
// by digest and by tag. Unit, milliseconds, 1.5 KiB.
func TestR_SIG_063_APushReadsTheLayersUnderAnImageConfig(t *testing.T) {
	archive := tarLayer(t)
	for _, c := range []struct {
		what       string
		layers     [][]byte
		attachment bool
	}{
		{"a statement", [][]byte{sigDSSE}, true},
		{"an archive", [][]byte{archive}, false},
		{"an archive after a statement", [][]byte{sigDSSE, archive}, false},
		{"an empty layer", [][]byte{{}}, false},
		{"an empty layer after a statement", [][]byte{sigDSSE, {}}, false},
		{"no layer", nil, false},
	} {
		for _, byTag := range []bool{false, true} {
			fx := newFixture(t, formattest.HostOptions{Class: formats.Local})
			fx.blob("app", seedConfig)
			descs := make([]sigDesc, len(c.layers))
			for i, l := range c.layers {
				fx.blob("app", l)
				descs[i] = descOf("application/vnd.in-toto+json", l)
			}
			body := signatureManifest("application/vnd.in-toto+json", descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil, descs...)
			ref := sha(body)
			if byTag {
				ref = "1"
			}
			fx.wantStatus(fx.put("app/manifests/"+ref, body, ctImage), http.StatusCreated, "")
			if m := fx.rowOf(body); m.Attachment != c.attachment || m.Image == c.attachment || m.LayersUnread {
				t.Errorf("%s, pushed as %s: attachment %v, image %v, waits %v; want an attachment %v", c.what, ref, m.Attachment, m.Image, m.LayersUnread, c.attachment)
			}
		}
	}
}

// storingRemote is a remote that stores what the format fetches for itself, as the engine does; stored is told of each file.
type storingRemote struct {
	*formattest.MemRemote
	h      *formattest.Host
	stored func(path string, b []byte)
}

func (r *storingRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	b, err := r.MemRemote.FetchOwn(ctx, rq, p, d, keep)
	if err == nil {
		r.h.PutItem(p.Path, "application/octet-stream", r.Artifacts[p.Path])
		if r.stored != nil {
			r.stored(p.Path, r.Artifacts[p.Path])
		}
	}
	return b, err
}

// fetched are the files the format fetched for itself, in order.
func (r *storingRemote) fetched() []string {
	var out []string
	for _, a := range r.Asked() {
		if p, ok := strings.CutPrefix(a, "own "); ok {
			out = append(out, p)
		}
	}
	return out
}

// gatesAsked are both gates of a read: the image block notes what the manifest's row says when it is asked, the signature gate asks the
// format what the item is, twice, as one that waits for a check does.
type gatesAsked struct {
	formats.VulnerabilityData
	formats.SignatureVerdicts
	fx      *fixture
	body    []byte
	on      bool // the scanning is on
	scanned []rows.Manifest
	kinds   []formats.GateKind
}

func (g *gatesAsked) Enabled() bool { return g.on }

func (g *gatesAsked) RefuseImage(context.Context, *formats.Request, formats.RepoRef, string, [32]byte) error {
	g.scanned = append(g.scanned, g.fx.rowOf(g.body))
	return nil
}

func (g *gatesAsked) Refuse(ctx context.Context, _ *formats.Request, repo formats.RepoRef, path string, digest [32]byte) error {
	for range 2 {
		subs, err := g.fx.f.Signatures().Gate(ctx, g.fx.h, repo, []formats.GateItem{{Path: path, Blob: digest}})
		if err != nil {
			return err
		}
		g.kinds = append(g.kinds, subs[0].Kind)
	}
	return nil
}

// TestR_SIG_063_ARemoteReadsTheLayersBeforeBothGates: a remote's manifest that waits for its layers is read before the image block and the
// signature gate judge it: its layers are fetched once per request, in order and no further than the first archive or the first layer the
// upstream does not give, which leaves it waiting, an artifact and an image. Unit, milliseconds, 1.5 KiB.
func TestR_SIG_063_ARemoteReadsTheLayersBeforeBothGates(t *testing.T) {
	archive := tarLayer(t)
	for _, c := range []struct {
		what   string
		layers [][]byte
		lacks  int // the upstream does not give the first so many layers
		asks   int // the layers fetched
		kind   formats.GateKind
		waits  bool
	}{
		{"documents", [][]byte{sigPayload1, sigPayload2}, 0, 2, formats.GateAttachment, false},
		{"an archive before a document", [][]byte{archive, sigPayload1}, 0, 1, formats.GateArtifact, false},
		{"a layer the upstream lacks", [][]byte{sigPayload1}, 1, 1, formats.GateArtifact, true},
		{"a layer the upstream lacks before a document", [][]byte{sigPayload1, sigPayload2}, 1, 1, formats.GateArtifact, true},
		{"a layer the upstream lacks before an archive", [][]byte{sigPayload1, archive}, 1, 1, formats.GateArtifact, true},
	} {
		for _, scanning := range []bool{false, true} {
			descs, blobs, want := make([]sigDesc, len(c.layers)), map[string][]byte{}, []string{}
			for i, l := range c.layers {
				descs[i] = descOf(layerSimpleSigning, l)
				if i >= c.lacks {
					blobs[BlobPath("app", sha(l))] = l
				}
				if i < c.asks {
					want = append(want, BlobPath("app", sha(l)))
				}
			}
			body := signatureManifest("", descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil, descs...)
			g := &gatesAsked{VulnerabilityData: formats.NoVulnerabilityData(), SignatureVerdicts: formats.NoSignatureVerdicts, body: body, on: scanning}
			remote := &storingRemote{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{TagPath("app", "1"): body}, Artifacts: blobs}}
			fx := newFixture(t, formattest.HostOptions{Class: formats.Remote, Remote: remote, Vulnerabilities: g, Verdicts: g})
			remote.h, g.fx = fx.h, fx
			in := manifestInput(fx.h.Ref().ID, "app", parsed(t, body, ctImage), nil, manifest.CacheConfigUnread, manifest.LayersUnread)
			if err := fx.twin.PutManifest(context.Background(), nil, in); err != nil {
				t.Fatal(err)
			}
			fx.wantStatus(fx.get("app/manifests/1"), http.StatusOK, "")
			if !slices.Equal(g.kinds, []formats.GateKind{c.kind, c.kind}) {
				t.Errorf("%s, scanning %v: the signature gate judges %v, want %v", c.what, scanning, g.kinds, c.kind)
			}
			attachment := c.kind == formats.GateAttachment
			if m := fx.rowOf(body); m.Attachment != attachment || m.Image == attachment || m.LayersUnread != c.waits {
				t.Errorf("%s, scanning %v: attachment %v, image %v, waits %v", c.what, scanning, m.Attachment, m.Image, m.LayersUnread)
			}
			if scanning && (len(g.scanned) != 1 || g.scanned[0].Image == attachment) {
				t.Errorf("%s: the image block was asked of %+v, want an image %v", c.what, g.scanned, !attachment)
			}
			if got := remote.fetched(); !slices.Equal(got, want) {
				t.Errorf("%s, scanning %v: fetched %v, want %v", c.what, scanning, got, want)
			}
		}
	}
}

// unscanned refuses every image until it is scanned, and a manifest without a row as one.
type unscanned struct {
	formats.VulnerabilityData
	fx *fixture
}

func (unscanned) Enabled() bool { return true }

func (u unscanned) RefuseImage(_ context.Context, _ *formats.Request, repo formats.RepoRef, name string, digest [32]byte) error {
	m, held := u.fx.twin.manifests[mkey{repo.ID, name, digest}]
	if held && !m.Image {
		return nil
	}
	refusal := []errs.Option{errs.WithAwaitsScan()}
	if !held {
		refusal = append(refusal, errs.WithUnrecorded(func() {}))
	}
	return errs.E(errs.Forbidden, errs.CodeVulnerabilityDataMissing, "", refusal...)
}

// TestR_SIG_063_ARemoteServesASignatureItDidNotHoldByItsDigest: a remote whose images are refused until they are scanned is asked by digest
// for a signature manifest of the older layout it does not hold: the manifest and then its layer are fetched, once each, and it is answered
// as the attachment it is. Unit, milliseconds, bytes.
func TestR_SIG_063_ARemoteServesASignatureItDidNotHoldByItsDigest(t *testing.T) {
	body := signatureManifest("", descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil, descOf(layerSimpleSigning, sigPayload1))
	path, layer := ManifestPath("app", sha(body)), BlobPath("app", sha(sigPayload1))
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		remote := &storingRemote{MemRemote: &formattest.MemRemote{Artifacts: map[string][]byte{path: body, layer: sigPayload1}}}
		gate := &unscanned{VulnerabilityData: formats.NoVulnerabilityData()}
		fx := newFixture(t, formattest.HostOptions{Class: formats.Remote, Remote: remote, Vulnerabilities: gate})
		gate.fx, remote.h = fx, fx.h
		remote.stored = func(p string, b []byte) {
			if p != path {
				return
			}
			in := manifestInput(fx.h.Ref().ID, "app", parsed(t, b, ctImage), nil, manifest.CacheConfigUnread, manifest.LayersUnread)
			if err := fx.twin.PutManifest(t.Context(), nil, in); err != nil {
				t.Error(err)
			}
		}
		if a := fx.request(method, "app/manifests/"+sha(body), nil, ""); a.Code != http.StatusOK {
			t.Errorf("%s: %d %s, want 200", method, a.Code, a.Body)
		}
		if got, want := remote.fetched(), []string{path, layer}; !slices.Equal(got, want) {
			t.Errorf("%s: fetched %v, want %v", method, got, want)
		}
		if m := fx.rowOf(body); !m.Attachment || m.Image || m.LayersUnread {
			t.Errorf("%s: attachment %v, image %v, waits %v; want an attachment", method, m.Attachment, m.Image, m.LayersUnread)
		}
	}
}

// TestR_SIG_063_ARowWrittenAgainWaitsForItsLayers: the row a stored manifest lost is written again without its layers read, so it is an
// artifact and an image, and the next read of the manifest settles it from the repository. Unit, milliseconds, bytes.
func TestR_SIG_063_ARowWrittenAgainWaitsForItsLayers(t *testing.T) {
	body := signatureManifest("", descOf(manifest.MediaTypeImageConfig, seedConfig), nil, nil, descOf(layerSimpleSigning, sigPayload1))
	g := &gatesAsked{VulnerabilityData: formats.NoVulnerabilityData(), SignatureVerdicts: formats.NoSignatureVerdicts, body: body}
	fx := newFixture(t, formattest.HostOptions{Class: formats.Local, Verdicts: g, Vulnerabilities: g})
	g.fx = fx
	fx.blob("app", seedConfig)
	fx.blob("app", sigPayload1)
	fx.wantStatus(fx.put("app/manifests/1", body, ctImage), http.StatusCreated, "")
	repo := fx.h.Ref()
	if err := fx.twin.RemoveManifest(t.Context(), nil, repo.ID, "app", hexOf(sha(body))); err != nil {
		t.Fatal(err)
	}
	if err := New().RecordStored(t.Context(), repo, ManifestPath("app", sha(body)), fx.twin,
		func(context.Context, string, int64) ([]byte, string, bool, error) { return body, ctImage, true, nil },
		func(ctx context.Context, fn func(formats.Tx, formats.PackageWriter) error) error {
			return fx.h.Write(ctx, nil, fn)
		}); err != nil {
		t.Fatal(err)
	}
	if m := fx.rowOf(body); m.Attachment || !m.Image || !m.LayersUnread {
		t.Errorf("written again: attachment %v, image %v, waits %v", m.Attachment, m.Image, m.LayersUnread)
	}
	g.on, g.kinds = true, nil
	fx.wantStatus(fx.get("app/manifests/"+sha(body)), http.StatusOK, "")
	if m := fx.rowOf(body); !m.Attachment || m.Image || m.LayersUnread {
		t.Errorf("read again: attachment %v, image %v, waits %v", m.Attachment, m.Image, m.LayersUnread)
	}
	if len(g.kinds) > 0 && !slices.Equal(g.kinds, []formats.GateKind{formats.GateAttachment, formats.GateAttachment}) {
		t.Errorf("read again it is judged as %v, want an attachment", g.kinds)
	}
}
