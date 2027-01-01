package oci

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The fetch of a remote image's signatures (signatures.md R-SIG-025, R-SIG-026, Q-SIG-33, Q-SIG-99): what Quader asks an upstream
// for a top-level manifest that a fill or a mirror's pass stored, so that the badge of an image is right even if no client asked for
// its signatures. A job of the worker runs it for a client's pull (FetchSignatures), a mirror's plan for each kept tag; both store
// what they find through the upstream's Document and Artifact, so the commit hook detects it as it detects a client's fill.
//
//  1. GET referrers/<digest>: the referrers API.
//  2. HEAD of the tags sha256-<hex>.sig and sha256-<hex>.att (cosign's older layout): a HEAD costs no pull on Docker Hub.
//  3. Only when the API answered 404 (or 405): HEAD of the referrers tag sha256-<hex>, and GET of its index when it is there.
//  4. GET of at most signatures.remote.max_manifests_per_subject (4) signature or attestation manifests, signatures first: a referrer
//     by digest, an attachment tag as the tag's document.
//  5. GET of their layers up to signatures.max_object_size, at most maxFetchLayers per manifest; never an SBOM's.
//  6. A Helm chart's manifest: GET of its provenance layer (formats/oci.md R-OCI-060), which Helm without --verify never asks for.

// maxFetchLayers bounds the layers fetched of one signature manifest: cosign's older layout holds one signature per layer. The other
// bounds of a fetch are the configuration's (signatures.remote.max_manifests_per_subject, signatures.max_object_size), handed in the
// context of the run (formats.SignatureFetchLimitsFrom).
const maxFetchLayers = 8

var _ formats.SignatureFetcher = remoteAdapter{}

// FetchSignatures implements [formats.SignatureFetcher]: the target is "<image name>@sha256:<hex>", queued by the fill of a top-level
// manifest or by the refresh of its tag (R-SIG-026). A target of another form names nothing to fetch.
func (a remoteAdapter) FetchSignatures(ctx context.Context, u discover.Upstream, target string) error {
	name, dgst, ok := strings.Cut(target, "@")
	if !ok || !ValidName(name) || !ValidDigest(dgst) {
		return nil
	}
	return fetchImageSignatures(ctx, u, name, dgst, nil)
}

// SignatureFetchTarget is the target of the background fetch of a top-level manifest (R-SIG-026).
func SignatureFetchTarget(name, digest string) string { return name + "@" + digest }

// fetchRef is one signature or attestation manifest a fetch found: a referrer by digest, or an attachment tag.
type fetchRef struct {
	digest string // a referrer's manifest digest; "" for a tag
	tag    string // an attachment tag; "" for a referrer
	rank   int    // 0 a publisher's signature, 1 provenance, 2 another attestation, 3 an SBOM
	sbom   bool
}

// fetchImageSignatures asks the upstream for the signatures of the manifest dgst of the image name, and stores what it finds. doc is the
// manifest's bytes when the caller holds them (a mirror's plan); nil reads the stored manifest.
func fetchImageSignatures(ctx context.Context, u discover.Upstream, name, dgst string, doc []byte) error {
	hexPart := strings.TrimPrefix(dgst, "sha256:")
	base := u.Base()
	var refs []fetchRef
	res, err := u.Get(ctx, registryURL(base, name, "/referrers/"+dgst), manifest.MediaTypeImageIndex, MaxDocumentBytes)
	if err != nil {
		return err
	}
	noAPI := res.Status == http.StatusNotFound || res.Status == http.StatusMethodNotAllowed
	if res.Status == http.StatusOK {
		refs = append(refs, referrerRefs(res.Body)...)
	}
	for _, suffix := range []string{attachmentSuffixSig, attachmentSuffixAtt} {
		tag := attachmentTagPrefix + hexPart + suffix
		there, err := tagThere(ctx, u, name, tag)
		if err != nil {
			return err
		}
		if there {
			rank := 0
			if suffix == attachmentSuffixAtt {
				rank = 1
			}
			refs = append(refs, fetchRef{tag: tag, rank: rank})
		}
	}
	if noAPI {
		// The fallback of the distribution specification: the referrers tag holds the index the API would have answered.
		tag := attachmentTagPrefix + hexPart
		there, err := tagThere(ctx, u, name, tag)
		if err != nil {
			return err
		}
		if there {
			doc, found, err := u.Document(ctx, TagPath(name, tag), "")
			if err != nil {
				return err
			}
			if found {
				refs = append(refs, referrerRefs(doc)...)
			}
		}
	}
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].rank < refs[j].rank })
	if lim := formats.SignatureFetchLimitsFrom(ctx); len(refs) > lim.MaxManifests {
		refs = refs[:lim.MaxManifests]
	}
	for _, r := range refs {
		if err := fetchRefAndLayers(ctx, u, name, r); err != nil {
			return err
		}
	}
	return fetchChartProvenance(ctx, u, name, dgst, doc)
}

// maxChartManifest bounds the read of a stored manifest for its provenance layers: a chart's manifest of a config and two layers is
// about a kilobyte; a larger manifest (an index, an image of many layers) is read no further.
const maxChartManifest = 64 << 10

// fetchChartProvenance stores the provenance layers of a Helm chart's manifest (formats/oci.md R-OCI-060): `helm pull` without --verify
// fetches the chart layer alone, so the provenance candidate the manifest names would find no blob. A layer of at most the bound the
// check reads costs one request and is stored as a client's pull stores it; its commit makes the waiting check due (R-SIG-011). A larger
// one is not fetched: the check refuses it unread. The manifest is the stored one, which costs no request; one that is no chart asks
// nothing more.
func fetchChartProvenance(ctx context.Context, u discover.Upstream, name, dgst string, doc []byte) error {
	if doc == nil {
		var err error
		if doc, _, err = u.Artifact(ctx, ManifestPath(name, dgst), maxChartManifest); err != nil || doc == nil {
			return err
		}
	}
	var m sigManifest
	if err := untrusted.UnmarshalJSON(doc, untrusted.Limits{JSONDepth: 32, JSONMembers: 100_000}, &m); err != nil {
		return nil //nolint:nilerr // a manifest that does not parse names no provenance layer
	}
	_, provs, _ := chartProvenance(m)
	for n, i := range provs {
		if n >= maxFetchLayers {
			break
		}
		if l := m.Layers[i]; l.Size <= chartarchive.MaxProvenanceBytes {
			if _, _, err := u.Artifact(ctx, BlobPath(name, l.Digest), chartarchive.MaxProvenanceBytes); err != nil {
				return err
			}
		}
	}
	return nil
}

// tagThere asks by HEAD whether the upstream has a tag of the image (a manifest the tag names).
func tagThere(ctx context.Context, u discover.Upstream, name, tag string) (bool, error) {
	res, err := discover.Head(ctx, u, registryURL(u.Base(), name, "/manifests/"+tag), acceptManifests)
	if err != nil {
		return false, err
	}
	return res.Status == http.StatusOK, nil
}

// referrerRefs reads the manifests a referrers index lists, each with its rank by its artifact type.
func referrerRefs(body []byte) []fetchRef {
	var idx sigManifest
	if err := untrusted.UnmarshalJSON(body, untrusted.Limits{JSONDepth: 32, JSONMembers: 100_000}, &idx); err != nil {
		return nil
	}
	var out []fetchRef
	for _, d := range idx.Manifests {
		if _, ok := manifest.ParseDigest(d.Digest); !ok {
			continue
		}
		_, role := descriptorKind(d)
		r := fetchRef{digest: d.Digest, rank: rankOf(role)}
		if sbomType(d.ArtifactType) {
			r.rank, r.sbom = 3, true
		}
		out = append(out, r)
	}
	return out
}

func rankOf(role string) int {
	switch role {
	case formats.SignatureRolePublisher:
		return 0
	case formats.SignatureRoleProvenance:
		return 1
	}
	return 2
}

// sbomType reports whether an artifact type is one of an SBOM (R-SIG-023): its layers are never fetched.
func sbomType(t string) bool {
	for _, p := range []string{"application/spdx", "text/spdx", "application/vnd.cyclonedx", "application/vnd.syft"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

type storesSignaturesKey struct{}

// storesSignatures reports whether a manifest is stored by the fetch of another one's signatures. Its own are not fetched then, so that an
// upstream cannot lengthen a chain of fetches; a client that asks for it by its digest queues them (readDigestBeforeServe).
func storesSignatures(ctx context.Context) bool { return ctx.Value(storesSignaturesKey{}) != nil }

// fetchRefAndLayers stores one signature or attestation manifest and the layers that hold its signature.
func fetchRefAndLayers(ctx context.Context, u discover.Upstream, name string, r fetchRef) error {
	ctx = context.WithValue(ctx, storesSignaturesKey{}, true)
	var (
		body  []byte
		found bool
		err   error
	)
	if r.tag != "" {
		body, found, err = u.Document(ctx, TagPath(name, r.tag), "")
	} else {
		body, found, err = u.Artifact(ctx, ManifestPath(name, r.digest), MaxDocumentBytes)
	}
	if err != nil || !found || body == nil || r.sbom {
		return err
	}
	var m sigManifest
	if err := untrusted.UnmarshalJSON(body, untrusted.Limits{JSONDepth: 32, JSONMembers: 100_000}, &m); err != nil {
		return nil //nolint:nilerr // a manifest that does not parse carries no layer to fetch; the detector judges it
	}
	art := m.ArtifactType
	if art == "" && m.Config != nil {
		art = m.Config.MediaType
	}
	if sbomType(art) {
		return nil
	}
	n, maxObject := 0, formats.SignatureFetchLimitsFrom(ctx).MaxObjectSize
	for _, l := range m.Layers {
		if n >= maxFetchLayers {
			break
		}
		if l.Size <= 0 || l.Size > maxObject || sbomType(l.MediaType) || !ValidDigest(l.Digest) {
			continue
		}
		n++
		if _, _, err := u.Artifact(ctx, BlobPath(name, l.Digest), maxObject); err != nil {
			return err
		}
	}
	return nil
}

// fetchesSignatures reports whether the signatures of a manifest a remote stored are fetched: of an image, a chart or an index, whether or
// not it names a subject, and of an artifact that names none; not of an attachment by its media types (R-SIG-063), and not of another artifact
// that a tool attached to an image. The data port reads the same of a row (OCIServeFacts).
func fetchesSignatures(m *manifest.Manifest) bool {
	if attachmentTypesOnly(m) {
		return false
	}
	return m.Subject == nil || m.Type == manifest.TypeIndex || IsImage(m, manifest.CacheConfigUnread, manifest.LayersUnread) ||
		m.Config != nil && manifest.ConfigKind(m.Config.MediaType) != ""
}
