package oci

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// Annotations of BuildKit's attestation manifests in an index: the entry names the manifest it attests, with the platform
// unknown/unknown, so a platform filter must follow the reference and not the platform (oci.md "Mirror discovery").
const (
	annotationReferenceDigest = "vnd.docker.reference.digest"
)

// MirrorPlan returns what a name needs in the mirror (R-REPO-051, oci.md "Mirror discovery"): the tags its tags list offers that
// oci.mirror selects, newest first, and for each tag the items below it. The tag documents are filled through Upstream.Document (a
// tag already stored costs a HEAD, an unchanged one no manifest GET), the manifests an index names through Upstream.Artifact. A name
// the upstream does not have is an empty plan. On Docker Hub a one-component name is the name below library/ (R-OCI-025).
func (a remoteAdapter) MirrorPlan(ctx context.Context, u discover.Upstream, name string) (discover.Plan, error) {
	plan := discover.Plan{Name: name}
	if !ValidName(name) {
		return plan, nil
	}
	upName := libraryName(u.Base().String(), name)
	tags, found, err := a.readTags(ctx, u, upName)
	if err != nil || !found {
		return plan, err
	}
	ms := mirrorMemberOf(u.Settings())
	bounds := discover.BoundsOf(u)
	delivers := discover.DeliveredBy(u)
	kept := 0
	for _, ct := range selectTags(tags, ms) {
		// The engine keeps the newest maxVersions of the tags the delivery rules deliver that are not prereleases, and every pinned
		// tag; a tag it would drop is not read, so that a tag outside the bound costs no manifest request (it stays available by
		// pull-through). A tag the rules do not deliver (outside the range of the image's allow, R-CUR-026) takes no place of the
		// newest (Q-CUR-226), and the engine's admission would refuse it. The bounds say which tag is a pre-release (Q-REPO-730).
		if !delivers(upName, ct.Tag) {
			continue
		}
		if !ct.Pinned {
			if bounds.LeavesOut(ct.Tag, false) || (bounds.MaxVersions > 0 && kept >= bounds.MaxVersions) {
				continue
			}
			kept++
		}
		// What the tag's items read (its child manifests, its signatures) is the tag's download (R-OPS-049).
		items, skip, err := a.tagItems(discover.ForVersion(ctx, ct.Tag), u, upName, ct, ms)
		if err != nil {
			return discover.Plan{}, err
		}
		if skip != nil {
			plan.Skipped = append(plan.Skipped, *skip)
		}
		plan.Items = append(plan.Items, items...)
	}
	return plan, nil
}

// tagItems returns the items of one tag: the blob entries of an index (R-OCI-053) and its child manifests that the platforms select, and
// of every selected image manifest its config and its layers, each with the size its descriptor announces. Every item carries the tag as its version. A tag
// the upstream no longer has has no items; one whose manifest the registry does not accept (Docker schema 1, a manifest that fails
// the reader) has none either and returns why as skip, which the mirror's status lists (Q-OCI-182): one such tag does not fail the
// name.
func (a remoteAdapter) tagItems(ctx context.Context, u discover.Upstream, name string, ct chosenTag, ms MirrorSettings) (items []discover.Item, skip *discover.Skip, err error) {
	doc, found, err := u.Document(ctx, TagPath(name, ct.Tag), "")
	if err != nil {
		if invalidManifest(err) {
			return nil, skipOf(ct.Tag, err), nil
		}
		return nil, nil, err
	}
	if !found {
		return nil, nil, nil
	}
	fm, err := a.f.readFetched(ctx, name, doc)
	if untrusted.NoRoom(err) {
		return nil, nil, err
	}
	if err != nil {
		return nil, skipOf(ct.Tag, err), nil
	}
	// The kept tag's manifest asks for its signatures as the background fetch does, and what it finds is stored now (signatures.md
	// R-SIG-025: "Referrers are not mirrored" is superseded).
	if !fm.attachment && !IsAttachmentTag(ct.Tag) {
		if err := fetchImageSignatures(ctx, u, name, fm.m.Digest, doc); err != nil {
			return nil, nil, err
		}
	}
	b := &itemBuilder{name: name, version: ct.Tag, pinned: ct.Pinned, at: map[string]int{}, read: map[string]bool{}}
	m := fm.m
	if m.Type == manifest.TypeImage {
		b.image(m)
		return b.items, nil, nil
	}
	if err := a.indexItems(ctx, u, b, name, doc, m, ms.Platforms, maxIndexDepth); err != nil {
		return nil, nil, err
	}
	return b.items, nil, nil
}

// skipOf is the skip of a tag whose manifest was refused, with the refusal's sentence: its detail, or its text. The reason is told by the
// words of the refusals (schema1Words, manifest.ForeignLayerWords), as invalidManifest tells the refusal itself: one another replica's
// fetch met arrives as its text.
func skipOf(tag string, err error) *discover.Skip {
	s := &discover.Skip{Version: tag, Why: discover.SkipNotAccepted, Reason: err.Error()}
	if ee, ok := errs.As(err); ok && ee.Detail != "" {
		s.Reason = ee.Detail
	}
	switch {
	case strings.Contains(s.Reason, schema1Words):
		s.Why = discover.SkipSchema1
	case strings.Contains(s.Reason, manifest.ForeignLayerWords):
		s.Why = discover.SkipForeignLayer
	}
	return s
}

// maxIndexDepth bounds the indexes a plan reads into: the tag's index and an index nested in it. Each level selects at most
// maxIndexChildren children with the same platforms.
const maxIndexDepth = 2

// indexItems adds the blob entries of an index and its selected children: each child manifest, the config and layers of an image child,
// and the blob entries and children of an index child while depth allows. A child is read and walked once per tag however many entries name it, so an upstream that
// repeats one child in every entry of every level costs one read per distinct child, not the product of the entries per level. A child
// the registry refuses (one that names a foreign layer, R-OCI-056, Q-OCI-345) is left out with what it names; the index and its other
// children stay.
func (a remoteAdapter) indexItems(ctx context.Context, u discover.Upstream, b *itemBuilder, name string, doc []byte, m *manifest.Manifest, platforms []string, depth int) error {
	children, err := selectChildren(doc, m, platforms)
	if err != nil {
		return err
	}
	b.indexBlobs(m)
	for _, d := range children {
		if b.read[d.Digest] {
			continue
		}
		b.read[d.Digest] = true
		body, found, err := u.Artifact(ctx, ManifestPath(name, d.Digest), MaxDocumentBytes)
		if err != nil {
			if invalidManifest(err) {
				continue
			}
			return err
		}
		if !found || body == nil {
			b.manifest(d)
			continue // the child is gone, or too large to read: its blobs cannot be named
		}
		child, err := a.f.readFetched(ctx, name, body)
		if untrusted.NoRoom(err) {
			return err
		}
		if err != nil {
			continue
		}
		b.manifest(d)
		switch {
		case child.m.Type == manifest.TypeImage:
			b.image(child.m)
		case depth > 1:
			if err := a.indexItems(ctx, u, b, name, body, child.m, platforms, depth-1); err != nil {
				return err
			}
		}
	}
	return nil
}

// invalidManifest reports whether err is the refusal of a fetched manifest that the registry does not accept (readFetched).
func invalidManifest(err error) bool {
	ee, ok := errs.As(err)
	return ok && strings.Contains(ee.Detail, "MANIFEST_INVALID")
}

// itemBuilder collects the items of one tag; a path is listed once per tag, and a child manifest is read once per tag (read, by
// digest).
type itemBuilder struct {
	name    string
	version string
	pinned  bool
	// at is the index of each path's item.
	at    map[string]int
	read  map[string]bool
	items []discover.Item
}

// add adds a path once; a size learned later (a probe's file named again by the manifest read below it) fills an item that had none, so
// a queue row's run knows its total before its files begin (remote-curation.md Q-CUR-338).
func (b *itemBuilder) add(path string, size int64) {
	if i, ok := b.at[path]; ok {
		if b.items[i].Size == 0 {
			b.items[i].Size = max(size, 0)
		}
		return
	}
	b.at[path] = len(b.items)
	b.items = append(b.items, discover.Item{Version: b.version, Path: path, Size: max(size, 0), Pinned: b.pinned})
}

// manifest adds a child manifest of an index.
func (b *itemBuilder) manifest(d manifest.Descriptor) {
	b.add(ManifestPath(b.name, d.Digest), d.Size)
}

// image adds the config and the layers of an image manifest; a layer with urls is held as every layer, and its urls are never fetched
// (R-OCI-056).
func (b *itemBuilder) image(m *manifest.Manifest) {
	if m.Config != nil {
		b.add(BlobPath(b.name, m.Config.Digest), m.Config.Size)
	}
	for _, l := range m.Layers {
		b.add(BlobPath(b.name, l.Digest), l.Size)
	}
}

// indexBlobs adds the entries of an index that are no manifest (Q-OCI-310: a build cache's layers and its cache config), whatever the
// platforms: the index needs every one.
func (b *itemBuilder) indexBlobs(m *manifest.Manifest) {
	for _, d := range m.Manifests {
		if !manifest.IsManifestType(d.MediaType) {
			b.add(BlobPath(b.name, d.Digest), d.Size)
		}
	}
}

// selectChildren returns the entries of an index whose manifests are mirrored (Q-OCI-181); an entry of no manifest type is a blob
// (indexBlobs) and none of them. With no platforms every manifest entry is. With platforms, an entry that names a platform is selected
// when one of them matches it, and an attestation entry (one whose vnd.docker.reference.digest annotation names an entry) when the entry
// it names is selected. An entry with neither is not.
func selectChildren(doc []byte, m *manifest.Manifest, platforms []string) ([]manifest.Descriptor, error) {
	if len(m.Manifests) > maxIndexChildren {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "too_many_children: an index names more than 1000 manifests",
			errs.WithBound(errs.BoundMirrorIndexManifests, maxIndexChildren, int64(len(m.Manifests))))
	}
	entries := make([]manifest.Descriptor, 0, len(m.Manifests))
	for _, d := range m.Manifests {
		if manifest.IsManifestType(d.MediaType) {
			entries = append(entries, d)
		}
	}
	if len(platforms) == 0 {
		return entries, nil
	}
	refs, err := attestationRefs(doc)
	if err != nil {
		return nil, err
	}
	picked := map[string]bool{}
	var out []manifest.Descriptor
	for _, d := range entries {
		if refs[d.Digest] == "" && platformSelected(platforms, d.Platform) {
			picked[d.Digest] = true
			out = append(out, d)
		}
	}
	for _, d := range entries {
		if ref := refs[d.Digest]; ref != "" && picked[ref] {
			out = append(out, d)
		}
	}
	return out, nil
}

// attestationRefs maps the digest of an index entry to the digest it attests, for the entries that carry the annotation. The parser of
// the manifest keeps no descriptor annotations, so the index is read once more for them.
func attestationRefs(doc []byte) (map[string]string, error) {
	var idx struct {
		Manifests []struct {
			Digest      string            `json:"digest"`
			Annotations map[string]string `json:"annotations"`
		} `json:"manifests"`
	}
	if err := untrusted.UnmarshalJSON(doc, untrusted.DefaultLimits().Tighten(untrusted.Limits{DocumentBytes: MaxDocumentBytes}), &idx); err != nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream's index cannot be read for its attestation entries.", errs.WithCause(err))
	}
	out := map[string]string{}
	for _, e := range idx.Manifests {
		if ref := e.Annotations[annotationReferenceDigest]; ref != "" {
			out[e.Digest] = ref
		}
	}
	return out, nil
}

// platformSelected reports whether the platform of an index entry is one of the wanted ones. `os/arch` matches every variant of the
// architecture; `os/arch/variant` matches that variant, and an entry without a variant is read as the architecture's default
// (arm64 is v8, arm is v7), as registries and clients write it (Q-OCI-181).
func platformSelected(want []string, p *manifest.Platform) bool {
	if p == nil {
		return false
	}
	variant := p.Variant
	if variant == "" {
		switch p.Architecture {
		case "arm64":
			variant = "v8"
		case "arm":
			variant = "v7"
		}
	}
	for _, w := range want {
		parts := strings.Split(w, "/")
		if len(parts) < 2 || parts[0] != p.OS || parts[1] != p.Architecture {
			continue
		}
		if len(parts) == 2 || parts[2] == variant || parts[2] == p.Variant {
			return true
		}
	}
	return false
}
