package oci

import (
	"context"
	"encoding/hex"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The probes of the format (repositories-and-proxy.md R-REPO-065, Q-OCI-224): the manifest of a tag, by GET or HEAD, names one
// image without fetching its content, the configs and layers; a HEAD of a manifest by digest names one image the same way; a HEAD of
// a blob names one file. A pull by digest and a GET of a blob fetch the content themselves and are none. A read of a manifest that is
// refused until the image is scanned is no probe either and starts the download all the same (formats.Probe.Held).
//
// The content of an index is its blob entries (R-OCI-053) and the manifests of the platforms of oci.platforms with their attestations,
// and of every image manifest its config and layers (Q-OCI-223). No URL a descriptor names is ever part of it (R-OCI-056).

// probes are the format's declaration of its probes (formats.Descriptor.Probes).
func probes() []formats.ProbeRoute {
	return []formats.ProbeRoute{
		{Route: routeManifestGetTag, Method: http.MethodGet, What: "the manifest of a tag"},
		{Route: routeManifestGetTag, Method: http.MethodHead, What: "a HEAD of the manifest of a tag"},
		{Route: routeManifestGetDgs, Method: http.MethodHead, What: "a HEAD of a manifest by its digest", File: true},
		{Route: routeBlobGet, Method: http.MethodHead, What: "a HEAD of a blob", File: true},
	}
}

// probeTag tells the host of the probe of a tag whose manifest the request was answered with. A manifest the registry does not read is
// no probe.
func (f *Format) probeTag(ctx context.Context, rq *formats.Request, name, tag string, digest [32]byte, body []byte) {
	if p, ok := f.tagProbe(ctx, rq, name, tag, digest, body); ok {
		rq.Host.Remote().Probed(ctx, rq, p)
	}
}

// tagProbe is what a tag names: the manifest under its digest (the fill entered it beside the tag) and what the manifest names, an image's
// config and layers or an index's blob entries and its manifests of the repository's platforms. ok is false for a manifest the registry
// does not read, and for one the replica has no room to read now: the next request asks again.
func (f *Format) tagProbe(ctx context.Context, rq *formats.Request, name, tag string, digest [32]byte, body []byte) (p formats.Probe, ok bool) {
	ref := "sha256:" + hex.EncodeToString(digest[:])
	b := &itemBuilder{name: name, version: tag, at: map[string]int{}}
	b.add(ManifestPath(name, ref), int64(len(body)))
	fm, err := f.readFetched(ctx, name, body)
	if err != nil {
		return p, false
	}
	switch fm.m.Type {
	case manifest.TypeImage:
		b.image(fm.m)
	case manifest.TypeIndex:
		children, err := selectChildren(body, fm.m, mirrorSettingsOf(rq.Repo.Config).Platforms)
		if err != nil {
			return p, false
		}
		b.indexBlobs(fm.m)
		for _, d := range children {
			b.manifest(d)
		}
	}
	return formats.Probe{
		Name: name, Version: tag, Files: probePaths(b.items), Document: formats.Path{Path: TagPath(name, tag)}, Digest: digest,
	}, true
}

// bringHeldTag starts the download of the image of a tag whose read was refused because the image is not scanned yet (R-REPO-065,
// Q-REPO-8570): the client got no manifest, so nothing else would bring the config and the layers the scan reads. Any other refusal
// starts nothing.
func (f *Format) bringHeldTag(ctx context.Context, rq *formats.Request, name, tag string, doc *formats.RemoteDocument, refusal error) {
	if !errs.AwaitsScan(refusal) {
		return
	}
	body, err := doc.Bytes(ctx)
	if err != nil {
		return
	}
	if p, ok := f.tagProbe(ctx, rq, name, tag, doc.Digest, body); ok {
		p.Held = true
		rq.Host.Remote().Probed(ctx, rq, p)
	}
}

// heldDigest asks the image block about a manifest by digest that a remote repository is about to serve; nil where the read goes on. "Not
// scanned yet" is said only of a manifest the repository or its upstream has (Q-OCI-70660), so a refusal of a manifest the repository had no
// row of (errs.Unrecorded) does not stand yet: one the cache does not hold by now is fetched and stored, into nobody's response, and the
// gate is asked again; that answer stands. An index or an artifact is no image and passes then. What the upstream lacks is a manifest the
// registry does not know, and where it cannot be asked the engine's answer stands, so that the walk of a virtual repository goes on as
// after every read.
func heldDigest(ctx context.Context, rq *formats.Request, name string, sum [32]byte) error {
	refusal := askImageBlock(ctx, rq, name, sum)
	if refusal == nil {
		return nil
	}
	digest := "sha256:" + hex.EncodeToString(sum[:])
	if errs.Unrecorded(refusal) != nil {
		p := formats.Path{Path: ManifestPath(name, digest)}
		// A stored manifest whose object is lost is held all the same: the download fills it again.
		if _, held, err := rq.Host.Remote().Cached(ctx, rq, p); err != nil && !errs.ContentLost(err) {
			return err
		} else if !held && err == nil {
			if _, err := rq.Host.Remote().FetchOwn(ctx, rq, p, formats.Digests{}, 0); err != nil {
				return missing(err, errManifestUnknown)
			}
		}
		// What was stored just now may wait for its layers, whose bytes say whether it is an image (R-SIG-063).
		if _, err := settleLayers(ctx, name, sum); err != nil {
			return err
		}
		if refusal = refuseBlockedImage(ctx, rq, name, sum); refusal == nil {
			return nil
		}
	}
	bringHeldDigest(ctx, rq, name, digest, refusal)
	return refusal
}

// bringHeldDigest is bringHeldTag for a read by digest, GET or HEAD: it names the manifest alone, which the repository may not hold yet;
// ProbeContent reads it and names the rest.
func bringHeldDigest(ctx context.Context, rq *formats.Request, name, digest string, refusal error) {
	if !errs.AwaitsScan(refusal) {
		return
	}
	rq.Host.Remote().Probed(ctx, rq, formats.Probe{
		Name: name, Version: digest, Files: []formats.Path{{Path: ManifestPath(name, digest)}}, Held: true,
	})
}

// probeFile tells the host of a HEAD of a manifest by digest or of a blob: the probe names that one file, whose content a manifest's
// expands to in ProbeContent.
func probeFile(ctx context.Context, rq *formats.Request, name, version, path string) {
	if rq.Method != http.MethodHead {
		return
	}
	rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: name, Version: version, Files: []formats.Path{{Path: path}}})
}

func probePaths(items []discover.Item) []formats.Path {
	out := make([]formats.Path, len(items))
	for i, it := range items {
		out[i] = formats.Path{Path: it.Path}
	}
	return out
}

// ProbeContent implements [formats.RemoteAdapter] (R-REPO-065, Q-OCI-224): the files of the probe, and below every manifest among
// them what it names, read through u (u.Artifact stores the manifest it reads): an index's blob entries and its manifests of the
// platforms of oci.platforms with their attestations, an image's config and layers; a manifest the registry refuses (one that names a
// foreign layer, R-OCI-056) names nothing. Each item carries its size, a manifest's the length read and every other the one its
// descriptor names (remote-curation.md Q-CUR-338). An index of more than 1,000 children is refused as a mirror's plan refuses it; the
// content is cut at formats.ProbeFilesListed files.
func (a remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	platforms := mirrorMemberOf(u.Settings()).Platforms
	b := &itemBuilder{name: p.Name, version: p.Version, at: map[string]int{}}
	for _, f := range p.Files {
		b.add(f.Path, 0)
	}
	for i := 0; i < len(b.items) && len(b.items) < formats.ProbeFilesListed; i++ {
		path := b.items[i].Path
		name, kind, _, ok := splitLayout(path)
		if !ok || kind != dirManifests {
			continue
		}
		body, found, err := u.Artifact(ctx, path, MaxDocumentBytes)
		if err != nil {
			if invalidManifest(err) {
				continue
			}
			return nil, err
		}
		if !found || body == nil {
			continue // gone upstream, or too large to read: what it names cannot be found
		}
		b.add(path, int64(len(body)))
		fm, err := a.f.readFetched(ctx, name, body)
		if untrusted.NoRoom(err) {
			return nil, err
		}
		if err != nil {
			continue
		}
		b.name = name
		switch fm.m.Type {
		case manifest.TypeImage:
			b.image(fm.m)
		case manifest.TypeIndex:
			children, err := selectChildren(body, fm.m, platforms)
			if err != nil {
				return nil, err
			}
			b.indexBlobs(fm.m)
			for _, d := range children {
				b.manifest(d)
			}
		}
	}
	return b.items[:min(len(b.items), formats.ProbeFilesListed)], nil
}
