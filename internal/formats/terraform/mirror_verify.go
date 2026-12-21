package terraform

import (
	"fmt"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The verification of a remote's provider version (R-TF-016, Q-TF-14): the check the provider registry protocol leaves to the client and
// the network mirror protocol takes from it. A mirror client compares hashes only, so Quader does what Terraform does when it installs
// from a registry before it serves a zip: the signature over SHA256SUMS with the keys the upstream's download answer returned, then the
// zip's line in SHA256SUMS against the answer's shasum. The zip's bytes are compared with that SHA-256 by the remote engine while they
// are fetched (the digest BeforeArtifact announces), so an altered zip is never stored.

// verifiedRelease is what a verified SHA256SUMS says of a version: the SHA-256 of each file it names, and the fingerprint of the key whose
// signature verified, "" for an upstream that returned no keys.
type verifiedRelease struct {
	Sums     map[string][]byte
	SignedBy string
}

// verifyRelease verifies the SHA256SUMS of a version with its signature and the keys of the download answer dl, at now, and holds the
// zip dl names to its line. An upstream that returns no keys has its SHA256SUMS taken as it is (registry.opentofu.org for some
// providers): the version then carries no signature, and sig is not read.
func verifyRelease(dl upstreamDownload, sums, sig []byte, now time.Time) (verifiedRelease, error) {
	parsed, err := parseSums(sums)
	if err != nil {
		return verifiedRelease{}, err
	}
	out := verifiedRelease{Sums: parsed}
	if len(dl.Keys) > 0 {
		lim := openpgp.DefaultLimits()
		certs, err := openpgp.ParseCertificates([]byte(strings.Join(dl.Keys, "\n")), now, lim)
		if err != nil {
			return verifiedRelease{}, verifyRefused("the keys of the upstream's download answer cannot be read: " + err.Error())
		}
		signer, err := openpgp.VerifyDetached(sums, sig, certs, now, lim)
		if err != nil {
			return verifiedRelease{}, verifyRefused("the signature over SHA256SUMS does not verify with the keys the upstream returned (" +
				openpgp.Reason(err) + ")")
		}
		out.SignedBy = signer
	}
	line, ok := parsed[dl.Filename]
	switch {
	case !ok:
		return verifiedRelease{}, verifyRefused(fmt.Sprintf("the upstream's SHA256SUMS does not name %s", dl.Filename))
	case !sameBytes(line, dl.Shasum):
		return verifiedRelease{}, verifyRefused(fmt.Sprintf("the upstream's SHA256SUMS gives %s another SHA-256 than its download answer", dl.Filename))
	}
	return out, nil
}

// verifyRefused is the 502 of a version that did not verify: nothing of it is stored or served (R-TF-016).
func verifyRefused(detail string, opts ...errs.Option) error {
	return errs.E(errs.UpstreamFailed, errs.CodeTerraformUpstreamUnverified,
		"Quader did not take the provider version from the upstream: "+detail+".", opts...)
}
