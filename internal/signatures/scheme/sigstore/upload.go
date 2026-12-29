package sigstore

import (
	"context"
	"crypto/x509"
	"encoding/asn1"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"github.com/sigstore/sigstore/pkg/cryptoutils"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// The upload's check of a PEP 740 attestation (signatures.md R-SIG-081, Q-SIG-452, Q-SIG-453): the worker's check of the scheme pep740,
// run while the upload waits, with a stricter rule of time and trust. The worker's integrity check proves a time only where a root knows
// the log and leaves trust to the anchors' later judgement; an upload refused or accepted now has no later judgement, so the check also
// asks that a trust root of the repository's scope issued the certificate and that a log entry of the same root signs a time inside the
// certificate's validity. The steps, the first that fails deciding (formats/pypi.md R-PYPI-026's order):
//
//	1  the object parses within the bounds of R-SIG-013          malformed (content_unreadable, limits_exceeded), version_unsupported
//	2  the statement names the file and its SHA-256               subject_mismatch, digest_mismatch, version_unsupported
//	3  the upload's credential names a publisher                  publisher_unknown (R-SIG-082)
//	4  the chain, the signature, every log entry a root knows     chain_broken, signature_mismatch, log_entry_invalid
//	   a root of the scope issued the leaf                        chain_broken
//	   a log entry of that root signs a time the leaf is valid at log_entry_invalid
//	   the leaf names the publisher                               publisher_mismatch, publisher_unknown (R-SIG-080)
//
// It reads no blob and asks no service: the attestation is in.Raw and the roots are in.Roots.

// CheckUpload checks one PEP 740 attestation of an upload (in.Raw) against the trust roots of the repository's scope (in.Roots), held
// to in.Publisher, the statement written from the uploading CI job; an empty in.Publisher refuses it at step 3. The Output's state is
// valid or the first failing step's; an error is a check that could not run.
func CheckUpload(ctx context.Context, in scheme.Input) (scheme.Output, error) {
	in.Scheme, in.Limits = signatures.SchemePEP740, limitsOf(in.Limits)
	o, err := load(ctx, in)
	if err != nil {
		return refused(in, nil, err)
	}
	rd := read(o, in)
	if err := checkUpload(ctx, in, o, rd); err != nil {
		return refused(in, rd, err)
	}
	return answer(o, rd), nil
}

// checkUpload runs steps 2 to 4 of the upload's check on a parsed attestation.
func checkUpload(ctx context.Context, in scheme.Input, o *object, rd *reading) error {
	if err := checkContent(ctx, in, o); err != nil {
		return err
	}
	if len(in.Publisher) == 0 {
		return unsupported(signatures.ReasonPublisherUnknown,
			"the upload names no publisher: attestations are taken from the upload of a GitHub or GitLab CI job")
	}
	if err := checkSigned(in, o, rd); err != nil {
		return err
	}
	if err := anchored(o, roots(in.Roots)); err != nil {
		return err
	}
	return checkPublisher(o, in.Publisher)
}

// NoRootDetail is the detail of a certificate no root of the repository's scope issued.
const NoRootDetail = "no Sigstore trust root of this repository's scope issued the certificate"

// anchored holds the leaf to the roots of the scope: one of them issued it (chain_broken otherwise), and a log entry of that same root
// signs a time at which the leaf and its chain were valid (log_entry_invalid otherwise). An entry with an inclusion proof and no promise
// signs no time (sigstore-go trusts no integrated time without one), so it does not count.
func anchored(o *object, trusted []*root.TrustedRoot) error {
	leaf := o.leaf()
	if leaf == nil {
		return invalid(signatures.ReasonChainBroken, "the attestation is signed with a key, not with a certificate of a Sigstore authority")
	}
	leaf = withoutOtherNameSAN(leaf)
	issued := false
	for _, r := range trusted {
		if _, err := verify.VerifyLeafCertificate(leaf.NotBefore, leaf, r); err != nil {
			continue
		}
		issued = true
		times, err := verify.VerifyTlogEntry(o.b, r, 1, true)
		if err != nil {
			continue
		}
		for _, t := range times {
			if validAt(leaf, r, t.Time) {
				return nil
			}
		}
	}
	if !issued {
		return invalid(signatures.ReasonChainBroken, NoRootDetail)
	}
	return invalid(signatures.ReasonLogEntryInvalid,
		"no transparency log entry of the root that issued the certificate signs a time at which the certificate was valid")
}

// validAt reports whether r issued leaf with a chain valid at t.
func validAt(leaf *x509.Certificate, r *root.TrustedRoot, t time.Time) bool {
	_, err := verify.VerifyLeafCertificate(t, leaf, r)
	return err == nil
}

// withoutOtherNameSAN is leaf with Fulcio's critical OtherName alternative name marked handled, as sigstore-go's verifier does: Go's
// path validation refuses a certificate with an unhandled critical extension. The leaf itself is not changed.
func withoutOtherNameSAN(leaf *x509.Certificate) *x509.Certificate {
	var keep []asn1.ObjectIdentifier
	for _, oid := range leaf.UnhandledCriticalExtensions {
		if !oid.Equal(cryptoutils.SANOID) {
			keep = append(keep, oid)
		}
	}
	if len(keep) == len(leaf.UnhandledCriticalExtensions) {
		return leaf
	}
	c := *leaf
	c.UnhandledCriticalExtensions = keep
	return &c
}
