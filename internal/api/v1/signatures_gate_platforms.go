package v1

import (
	"context"
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
)

// The platforms of an image index on the member gate of a version's answer (R-SIG-073, R-SIG-074): each decided as the gate decides a
// pull of the platform's manifest by its digest (R-SIG-063), so that a refused index names the platforms a client still gets by digest.

// gatePlatform is one platform of an image index: file is its manifest as the first holder that stores it holds it (a virtual
// repository serves it from there), nil when no holder does.
type gatePlatform struct {
	platform string
	digest   [32]byte
	file     *gateFile
}

// ociManifestPath is the stored path of an image's manifest by its digest, the OCI format's layout (oci.ManifestPath, R-OCI-007), which
// the gate's classification reads (R-SIG-063).
func ociManifestPath(name string, digest [32]byte) string {
	return name + "/_manifests/sha256:" + hex.EncodeToString(digest[:])
}

// versionPlatforms are the platforms the index of an OCI version names, each with its manifest in the first holder that stores it.
func versionPlatforms(ctx context.Context, in sigVersion, holders []int64, lookup sigItemLookup) ([]gatePlatform, error) {
	d := in.detail
	if d.Format != "oci" || lookup == nil {
		return nil, nil
	}
	subs := ociPlatforms(d.Metadata["platforms"])
	out := make([]gatePlatform, 0, len(subs))
	for _, sub := range subs {
		p := gatePlatform{platform: sub.platform, digest: sub.digest}
		path := ociManifestPath(d.Name, sub.digest)
		for _, h := range holders {
			hr, known := in.topo.Repository(h)
			if !known {
				continue
			}
			it, ok, err := lookup(ctx, in.topo.Name(h), path)
			if err != nil {
				return nil, err
			}
			if ok && it.Digest == sub.digest {
				p.file = &gateFile{holder: hr, path: path, blob: sub.digest}
				break
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// withPlatforms is the files a gate judges for an entry: the entry's own, then the stored platforms' manifests.
func withPlatforms(fs []gateFile, plats []gatePlatform) []gateFile {
	all := fs[:len(fs):len(fs)]
	for _, p := range plats {
		if p.file != nil {
			all = append(all, *p.file)
		}
	}
	return all
}

// platformDecisions are the member platforms of the gate: got are the judgements of the stored platforms' manifests, in order.
func platformDecisions(plats []gatePlatform, got []sgate.Assessed) []gen.SignatureGatePlatform {
	out := make([]gen.SignatureGatePlatform, len(plats))
	k := 0
	for i, p := range plats {
		e := gen.SignatureGatePlatform{
			Platform: p.platform, Digest: "sha256:" + hex.EncodeToString(p.digest[:]), Decision: gen.SignatureGatePlatformDecisionNotStored,
		}
		if p.file != nil && k < len(got) {
			e.Decision, e.Reason, e.PassedBy = platformDecision(got[k])
			k++
		}
		out[i] = e
	}
	return out
}

// platformDecision is one platform's decision, its reason and what passed it.
func platformDecision(a sgate.Assessed) (gen.SignatureGatePlatformDecision, *gen.SignatureGateReason, *gen.SignatureGatePassedBy) {
	switch {
	case !a.Artifact:
		return gen.SignatureGatePlatformDecisionPass, nil, nil
	case a.Outcome == sgate.Refused:
		r := gen.SignatureGateReason(a.Reason)
		return gen.SignatureGatePlatformDecisionRefused, &r, nil
	case a.Outcome == sgate.Pending:
		return gen.SignatureGatePlatformDecisionPending, nil, nil
	case a.Released:
		return gen.SignatureGatePlatformDecisionPass, nil, &gen.SignatureGatePassedBy{Kind: gen.SignatureGatePassedByKindRelease}
	case a.Signature != 0:
		id := a.Signature
		return gen.SignatureGatePlatformDecisionPass, nil, &gen.SignatureGatePassedBy{Kind: gen.SignatureGatePassedByKindSignature, Signature: &id}
	}
	return gen.SignatureGatePlatformDecisionPass, nil, nil
}
