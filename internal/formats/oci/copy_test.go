package oci

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
)

// CopyManifests records the source's rows under the target's repository and name, as the port's statements do: a row the target
// records already stays.
func (t *twin) CopyManifests(_ context.Context, _ formats.Tx, in rows.ManifestCopy) error {
	t.note("CopyManifests")
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, d := range in.Digests {
		from, to := mkey{in.FromRepoID, in.FromName, d}, mkey{in.ToRepoID, in.ToName, d}
		m, ok := t.manifests[from]
		if _, have := t.manifests[to]; !ok || have {
			continue
		}
		m.RepoID, m.Name, m.Receipt = in.ToRepoID, in.ToName, false
		t.manifests[to] = m
		t.refs[to] = slices.Clone(t.refs[from])
	}
	return nil
}

// promoted is a local image of the shape R-OCI-059 copies: the tag 1.0 of app names an index of two platforms, each an image of a
// config and a layer of its own; the index carries a signature by referrer and one by cosign's .sig tag.
type promoted struct {
	index, amd, arm, referrer, cosign string
	blobs                             []string
}

func pushPromoted(t *testing.T, fx *fixture) promoted {
	t.Helper()
	var p promoted
	p.amd = childImage(fx, "amd64 layer")
	p.arm = childImage(fx, "arm64 layer")
	idx := indexOf(p.amd+" linux/amd64", p.arm+" linux/arm64")
	fx.wantStatus(fx.put("app/manifests/1.0", idx, ctIndex), http.StatusCreated, "")
	p.index = sha(idx)
	empty := []byte("{}")
	payload := []byte(`{"critical":{"type":"cosign container image signature"}}`)
	fx.blob("app", empty)
	fx.blob("app", payload)
	subject := descOf(ctIndex, idx)
	ref := signatureManifest("application/vnd.dev.cosign.artifact.sig.v1+json", descOf("application/vnd.oci.empty.v1+json", empty), &subject, nil,
		descOf("application/vnd.dev.cosign.simplesigning.v1+json", payload))
	fx.wantStatus(fx.put("app/manifests/"+sha(ref), ref, ctImage), http.StatusCreated, "")
	p.referrer = sha(ref)
	sig := signatureManifest("", descOf("application/vnd.oci.image.config.v1+json", empty), nil, nil,
		descOf("application/vnd.dev.cosign.simplesigning.v1+json", payload))
	p.cosign = sha(sig)
	fx.wantStatus(fx.put("app/manifests/sha256-"+strings.TrimPrefix(p.index, "sha256:")+".sig", sig, ctImage), http.StatusCreated, "")
	p.blobs = []string{sha(empty), sha(payload), sha([]byte("amd64 layer")), sha([]byte("arm64 layer"))}
	return p
}

// childImage pushes an image of a config and one layer by its digest, as a platform of an index is pushed, and returns the digest.
func childImage(fx *fixture, layerSeed string) string {
	fx.t.Helper()
	m := imageManifestBytes(fx.blob("app", []byte("{}")), fx.blob("app", []byte(layerSeed)))
	fx.wantStatus(fx.put("app/manifests/"+sha(m), m, ctImage), http.StatusCreated, "")
	return sha(m)
}

// seedRow records a manifest row with its references under the repository, as a remote's cache fill does.
func seedRow(tw *twin, repo int64, m rows.Manifest, refs ...rows.Reference) {
	tw.mu.Lock()
	defer tw.mu.Unlock()
	m.RepoID = repo
	k := mkey{repo, m.Name, m.Digest}
	tw.manifests[k] = m
	tw.refs[k] = refs
}

// pairs renders a closure as "source -> target" lines, refused items with their code, in order.
func pairs(items []formats.ClosureItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		line := it.Source + " -> " + it.Target
		if e, ok := errs.As(it.Refusal); ok {
			line += " !" + e.Code
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}

// TestR_OCI_059_ATagsClosureIsItsIndexChildrenBlobsReferrersAndAttachmentTags: the closure of a local tag names the tag item, every
// manifest of the index at every depth, each one's config and layers, the referrer of the index and the .sig tag with the manifest it
// names, each at its place under the target name, the tag as the target tag. Milliseconds, the in-memory host, bytes.
func TestR_OCI_059_ATagsClosureIsItsIndexChildrenBlobsReferrersAndAttachmentTags(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	p := pushPromoted(t, fx)
	got, err := fx.f.VersionClosure(t.Context(), fx.h, fx.h.Ref(), formats.CopyVersion{Package: "app", Version: "1.0", TargetPackage: "release/app", TargetVersion: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	sigTag := "sha256-" + strings.TrimPrefix(p.index, "sha256:") + ".sig"
	want := []string{
		"app/_tags/1.0 -> release/app/_tags/1.0.0",
		"app/_tags/" + sigTag + " -> release/app/_tags/" + sigTag,
	}
	for _, d := range []string{p.index, p.amd, p.arm, p.referrer, p.cosign} {
		want = append(want, ManifestPath("app", d)+" -> "+ManifestPath("release/app", d))
	}
	for _, d := range p.blobs {
		want = append(want, BlobPath("app", d)+" -> "+BlobPath("release/app", d))
	}
	slices.Sort(want)
	if g := pairs(got); !slices.Equal(g, want) {
		t.Fatalf("closure\n%s\nwant\n%s", strings.Join(g, "\n"), strings.Join(want, "\n"))
	}

	for _, tc := range []struct {
		v    formats.CopyVersion
		code string
	}{
		{formats.CopyVersion{Package: "app", Version: "1.0", TargetPackage: "App", TargetVersion: "1.0"}, errs.CodeOCINameInvalid},
		{formats.CopyVersion{Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: sigTag}, errs.CodeOCITagInvalid},
		{formats.CopyVersion{Package: "app", Version: sigTag, TargetPackage: "app", TargetVersion: sigTag}, errs.CodeNotFound},
		{formats.CopyVersion{Package: "app", Version: p.referrer, TargetPackage: "app", TargetVersion: "1.0"}, errs.CodeNotFound},
		{formats.CopyVersion{Package: "app", Version: "9.9", TargetPackage: "app", TargetVersion: "9.9"}, errs.CodeNotFound},
	} {
		_, err := fx.f.VersionClosure(t.Context(), fx.h, fx.h.Ref(), tc.v)
		if e, ok := errs.As(err); !ok || e.Code != tc.code {
			t.Errorf("%+v: %v, want %s", tc.v, err, tc.code)
		}
	}
}

// TestR_OCI_059_ACopyLeavesQuadersReceiptBehind: the closure of an attested image holds the image, a publisher's referrer and the config both
// share, and neither Quader's receipt nor its bundle, nor a tag that attaches the receipt to the image: the receipt says where the image was
// received, and the target gets its own. A version whose tag names the receipt itself is the copied content and stays whole. Unit, the
// in-memory host, bytes; milliseconds.
func TestR_OCI_059_ACopyLeavesQuadersReceiptBehind(t *testing.T) {
	a := newAttestedImage(t, formattest.HostOptions{Class: formats.Local})
	a.attest()
	receipt, _ := digestFromText(a.receipt)
	attached := "sha256-" + strings.TrimPrefix(digestText(a.image), "sha256:")
	a.twin.putTag("app", attached, receipt)
	a.twin.putTag("app", "receipt", receipt)
	closure := func(tag string) []string {
		t.Helper()
		got, err := a.f.VersionClosure(t.Context(), a.h, a.repo, formats.CopyVersion{Package: "app", Version: tag, TargetPackage: "app", TargetVersion: tag})
		if err != nil {
			t.Fatal(err)
		}
		return pairs(got)
	}
	same := func(paths ...string) []string {
		for i, p := range paths {
			paths[i] = p + " -> " + p
		}
		slices.Sort(paths)
		return paths
	}
	config := BlobPath("app", emptyConfigDigest)
	if got, want := closure("1.0"), same(TagPath("app", "1.0"), ManifestPath("app", digestText(a.image)), ManifestPath("app", a.publishers), config); !slices.Equal(got, want) {
		t.Errorf("the image's closure\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := closure("receipt"), same(TagPath("app", "receipt"), ManifestPath("app", a.receipt), config, BlobPath("app", a.receiptLayer)); !slices.Equal(got, want) {
		t.Errorf("the closure of the tag that names the receipt\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestR_OCI_059_ARemoteCopiesOnlyWhatItCached: a remote's tag is a cached document, so the target's tag is linked to the manifest item it
// names; a platform no client pulled is refused with oci_not_cached, and so is a layer of a cached platform the cache does not hold.
// Milliseconds, the in-memory host, bytes.
func TestR_OCI_059_ARemoteCopiesOnlyWhatItCached(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{Class: formats.Remote})
	cfg, layer := []byte("{}"), []byte("cached layer")
	amd := imageManifestBytes(sha(cfg), sha(layer))
	arm := imageManifestBytes(sha(cfg), sha([]byte("never pulled")))
	idx := indexOf(sha(amd)+" linux/amd64", sha(arm)+" linux/arm64")
	fx.h.PutItem(ManifestPath("app", sha(idx)), ctIndex, idx)
	fx.h.PutItem(ManifestPath("app", sha(amd)), ctImage, amd)
	fx.h.PutItem(BlobPath("app", sha(cfg)), "application/octet-stream", cfg)
	repo := fx.h.Ref().ID
	seedRow(fx.twin, repo, rows.Manifest{Name: "app", Digest: hexOf(sha(idx)), MediaType: ctIndex},
		rows.Reference{Target: hexOf(sha(amd)), Kind: rows.KindManifest}, rows.Reference{Target: hexOf(sha(arm)), Kind: rows.KindManifest})
	seedRow(fx.twin, repo, rows.Manifest{Name: "app", Digest: hexOf(sha(amd)), MediaType: ctImage},
		rows.Reference{Target: hexOf(sha(cfg)), Kind: rows.KindBlob}, rows.Reference{Target: hexOf(sha(layer)), Kind: rows.KindBlob})
	fx.twin.putTag("app", "1.0", hexOf(sha(idx)))

	got, err := fx.f.VersionClosure(t.Context(), fx.h, fx.h.Ref(), formats.CopyVersion{Package: "app", Version: "1.0", TargetPackage: "app", TargetVersion: "1.0"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		ManifestPath("app", sha(idx)) + " -> app/_tags/1.0",
		ManifestPath("app", sha(idx)) + " -> " + ManifestPath("app", sha(idx)),
		ManifestPath("app", sha(amd)) + " -> " + ManifestPath("app", sha(amd)),
		ManifestPath("app", sha(arm)) + " -> " + ManifestPath("app", sha(arm)) + " !" + errs.CodeOCINotCached,
		BlobPath("app", sha(cfg)) + " -> " + BlobPath("app", sha(cfg)),
		BlobPath("app", sha(layer)) + " -> " + BlobPath("app", sha(layer)) + " !" + errs.CodeOCINotCached,
	}
	slices.Sort(want)
	if g := pairs(got); !slices.Equal(g, want) {
		t.Fatalf("closure\n%s\nwant\n%s", strings.Join(g, "\n"), strings.Join(want, "\n"))
	}
}

// TestR_OCI_059_ACopiedTagIsAVersionOfTheTargetWithTheSourcesRows: OnItemsCopied in the target
// records the copied manifests' rows under the target name, gives the target tag a version led by its tag item, claims and auto-claims
// the name as a push does, records package.published naming the source, and a copy that moved the tag records the image it named.
// Milliseconds, the in-memory host, bytes.
func TestR_OCI_059_ACopiedTagIsAVersionOfTheTargetWithTheSourcesRows(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	p := pushPromoted(t, fx)
	closure, err := fx.f.VersionClosure(t.Context(), fx.h, fx.h.Ref(), formats.CopyVersion{Package: "app", Version: "1.0", TargetPackage: "release/app", TargetVersion: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	dst := formattest.NewHost(fx.f, formattest.HostOptions{Data: fx.twin, Resolver: proceedResolver{}, RepoKey: "release", RepoID: 2, FirstID: 1 << 20})
	src := fx.h.LiveItems("")
	ev := formats.CopyEvent{
		Source: fx.h.Ref(), Target: dst.Ref(), Package: "app", Version: "1.0", TargetPackage: "release/app", TargetVersion: "1.0.0",
		Actor: "11111111-1111-1111-1111-111111111111", Data: fx.twin,
	}
	for _, c := range closure {
		sum := src[c.Source]
		d := dst.PutItem(c.Target, "application/octet-stream", itemBytes(t, fx.h, c.Source))
		ev.Items = append(ev.Items, formats.CopiedItem{Source: formats.ItemRef{Repo: fx.h.Ref(), Path: c.Source}, Target: d, SHA256: sum[:], Size: 1})
	}
	// The copy runs on the caller's request; a push of the target tag stands in for it.
	rq, err := dst.NewRequest(t.Context(), http.MethodPut, "release/app/manifests/1.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	copyIt := func() error {
		return dst.WriteCopy(t.Context(), rq, func(tx formats.Tx, w formats.PackageWriter) error {
			ev.Packages = w
			return fx.f.OnItemsCopied(t.Context(), tx, ev)
		})
	}
	if err := copyIt(); err != nil {
		t.Fatalf("OnItemsCopied: %v", err)
	}
	for _, d := range []string{p.index, p.amd, p.arm, p.referrer, p.cosign} {
		m, ok, _ := fx.twin.Manifest(t.Context(), 2, "release/app", hexOf(d))
		if !ok || m.Name != "release/app" || m.RepoID != 2 {
			t.Errorf("the target records no row of %s: %+v", d, m)
		}
	}
	if refs, _ := fx.twin.References(t.Context(), nil, 2, "release/app", hexOf(p.index)); len(refs) != 2 {
		t.Errorf("the target's index names %d children, want 2", len(refs))
	}
	var versions []string
	for _, v := range dst.StoredVersions() {
		versions = append(versions, v.Package+":"+v.Version+" "+v.LeadPath)
	}
	if want := []string{"release/app:1.0.0 release/app/_tags/1.0.0"}; !slices.Equal(versions, want) {
		t.Errorf("the target's versions %v, want %v (an attachment tag is no version)", versions, want)
	}
	if dst.RevSeq("release/app") < 1 {
		t.Error("the copy raised no revision of the target's image name")
	}
	fx.twin.mu.Lock()
	published := slices.Clone(fx.twin.published)
	fx.twin.mu.Unlock()
	last := published[len(published)-1]
	if last.Name != "release/app" || last.Version != "1.0.0" || last.CopiedFrom != fx.h.Ref().Name.String() || last.Claim == "" {
		t.Errorf("package.published %+v, want release/app 1.0.0 copied from %s with the auto claim's outcome", last, fx.h.Ref().Name)
	}
	if n := len(dst.Claims()); n == 0 {
		t.Error("the copy claimed nothing of the name")
	}
	if n := len(fx.twin.depends); n == 0 || fx.twin.depends[n-1] != "2 release/app:1.0.0" {
		t.Errorf("the copy settled the dependencies of %v, want the target's tag last (R-API-086)", fx.twin.depends)
	}

	// A copy that moved the target's tag from another image records the image the tag named (R-OCI-058).
	for i := range ev.Items {
		if ev.Items[i].Target.Path == "release/app/_tags/1.0.0" {
			d := hexOf(p.amd)
			ev.Items[i].Replaced = d[:]
		}
	}
	if err := copyIt(); err != nil {
		t.Fatalf("the copy over the tag: %v", err)
	}
	fx.twin.mu.Lock()
	_, recorded := fx.twin.history[historyKey{"release/app", "1.0.0", hexOf(p.amd)}]
	fx.twin.mu.Unlock()
	if !recorded {
		t.Error("the copy over the tag recorded no earlier image of it")
	}
}

// TestR_OCI_059_ATagACopyMovedBelongsToItsVersion: a copy onto a tag the target holds leaves the tag's item with the tag's version, so a
// later deletion of the tag takes the version with it and records the image it named as an earlier one of the tag (R-OCI-058).
// Milliseconds, the in-memory host, two images of a few bytes.
func TestR_OCI_059_ATagACopyMovedBelongsToItsVersion(t *testing.T) {
	fx := newFixture(t, formattest.HostOptions{})
	_, was := fx.image("app", "stable", "one")
	moved, now := fx.image("app", "2.0", "two")
	sum := hexOf(now)
	old := hexOf(was)
	tag := fx.h.ReplaceByCopy(TagPath("app", "stable"), ctImage, moved)
	ev := formats.CopyEvent{
		Source: fx.h.Ref(), Target: fx.h.Ref(), Package: "app", Version: "2.0", TargetPackage: "app", TargetVersion: "stable", Data: fx.twin,
		Items: []formats.CopiedItem{{Target: tag, SHA256: sum[:], Size: int64(len(moved)), Replaced: old[:]}},
	}
	rq, err := fx.h.NewRequest(t.Context(), http.MethodPut, "app/manifests/stable", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := fx.h.WriteCopy(t.Context(), rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return fx.f.OnItemsCopied(t.Context(), tx, ev)
	}); err != nil {
		t.Fatalf("OnItemsCopied: %v", err)
	}
	if err := fx.h.Remove(t.Context(), nil, "delete", tag.Path); err != nil {
		t.Fatalf("the deletion of the tag: %v", err)
	}
	var versions []string
	for _, v := range fx.h.StoredVersions() {
		versions = append(versions, v.Version)
	}
	if want := []string{"2.0"}; !slices.Equal(versions, want) {
		t.Errorf("the versions after the deletion of the tag %v, want %v", versions, want)
	}
	fx.twin.mu.Lock()
	defer fx.twin.mu.Unlock()
	for _, d := range []string{was, now} {
		if _, ok := fx.twin.history[historyKey{"app", "stable", hexOf(d)}]; !ok {
			t.Errorf("the tag's history lacks %s", d)
		}
	}
}

// itemBytes reads the bytes of a live item of the host.
func itemBytes(t *testing.T, h *formattest.Host, path string) []byte {
	t.Helper()
	it, ok, err := h.Items().Stat(t.Context(), h.Ref(), formats.Path{Path: path})
	if err != nil || !ok {
		t.Fatalf("stat %s: %v %v", path, ok, err)
	}
	rc, err := h.Items().Open(t.Context(), it)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
