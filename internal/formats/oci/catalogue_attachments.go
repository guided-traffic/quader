package oci

import (
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What the upstream catalogue makes of a tag named by a digest (formats/oci.md Q-OCI-353): the referrers tag sha256-<64 hex>, cosign's
// .sig, .att and .sbom after it, and every other word a publisher puts there (Bitnami's .metadata). Such a tag is an attachment of the
// image whose digest it names, not a release a person pulls: the catalogue lists it nowhere and counts it in no total, and where the
// upstream tells each tag's digest (Docker Hub's and Quay's APIs) the version it belongs to carries a flag that says what is attached.
// The grammar is wider than the attachment tag of R-SIG-024 (oci.IsAttachmentTag), which decides what the protocol and the signature
// checks do with a tag and stays as it is: this one decides only what the catalogue shows.

// The flags of a version that an attachment names (R-CUR-007): what a person reads beside the version, never the digest (R-UI-283).
const (
	flagSignature   = "signature"
	flagAttestation = "attestation"
	flagSBOM        = "sbom"
	flagAttachment  = "attachment"
)

// digestTag splits a tag named by a digest: the subject's 64 hexadecimal digits and what follows them, "" for the referrers tag. ok is
// false for every other tag, a version that happens to begin with sha256- included.
func digestTag(tag string) (hexPart, suffix string, ok bool) {
	rest, cut := strings.CutPrefix(tag, attachmentTagPrefix)
	if !cut || len(rest) < 64 {
		return "", "", false
	}
	hexPart, suffix = rest[:64], rest[64:]
	if _, valid := manifest.ParseDigest("sha256:" + hexPart); !valid {
		return "", "", false
	}
	if suffix != "" && (len(suffix) < 2 || suffix[0] != '.') {
		return "", "", false
	}
	return hexPart, suffix, true
}

// attachmentFlag is the flag of the version an attachment tag's suffix names.
func attachmentFlag(suffix string) string {
	switch suffix {
	case attachmentSuffixSig:
		return flagSignature
	case attachmentSuffixAtt:
		return flagAttestation
	case attachmentSuffixSBOM:
		return flagSBOM
	}
	return flagAttachment
}

// attachmentFlags is the order the flags stand in on a version.
var attachmentFlags = [...]string{flagSignature, flagAttestation, flagSBOM, flagAttachment}

// withoutDigestTags drops every tag named by a digest from an image's tags and gives each tag that remains the flags of the attachments
// that name its digest or the digest of one of its platforms' manifests (platforms: a platform manifest's digest, without its algorithm,
// to the tags of its index). Every tag of one digest gets them (latest beside 8.0.1); a tag whose digest the upstream does not tell gets
// none; an attachment of a digest no tag names is dropped with nothing to show.
func withoutDigestTags(all []discover.VersionFacts, platforms map[string][]string) []discover.VersionFacts {
	byDigest := map[string][]string{}
	for _, f := range all {
		if _, _, isAttachment := digestTag(f.Version); !isAttachment && f.Digest != "" {
			d := strings.TrimPrefix(f.Digest, "sha256:")
			byDigest[d] = append(byDigest[d], f.Version)
		}
	}
	of := map[string]map[string]bool{} // tag -> the flags its attachments give it
	kept := make([]discover.VersionFacts, 0, len(all))
	for _, f := range all {
		hexPart, suffix, ok := digestTag(f.Version)
		if !ok {
			kept = append(kept, f)
			continue
		}
		for _, tag := range append(slices.Clone(byDigest[hexPart]), platforms[hexPart]...) {
			if of[tag] == nil {
				of[tag] = map[string]bool{}
			}
			of[tag][attachmentFlag(suffix)] = true
		}
	}
	for i := range kept {
		for _, fl := range attachmentFlags {
			if of[kept[i].Version][fl] && !slices.Contains(kept[i].Flags, fl) {
				kept[i].Flags = append(kept[i].Flags, fl)
			}
		}
	}
	return kept
}
