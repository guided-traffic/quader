package anchors

import (
	"bytes"
	"crypto/x509"
	"fmt"
	"slices"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/signatures"
)

// AgreesWithPublicRoot refuses, at save, a Sigstore anchor's own trust root that names a timestamp authority of the public trusted_root.json
// in use and would not verify what that authority signs (R-SIG-015, Q-SIG-28250), with an [*Invalid]. The integrity check asks every root
// that knows an authority, so such a root would turn the authority's timestamps invalid in the whole installation. An own root that repeats
// the public entry, or that names another authority, agrees. Material of another kind or with the trust root public has nothing to compare.
func AgreesWithPublicRoot(kind string, m Material, public []byte) error {
	if kind != KindSigstore || m.Sigstore == nil || m.Sigstore.TrustRoot != TrustRootOwn {
		return nil
	}
	const ptr = "/sigstore/trustedRoot"
	own, err := root.NewTrustedRootFromJSON(m.Sigstore.TrustedRoot)
	if err != nil {
		return refuse(ptr, errs.ReasonTrustedRoot, "the trusted root does not parse as Sigstore's trusted_root.json: "+err.Error())
	}
	pub, err := root.NewTrustedRootFromJSON(public)
	if err != nil {
		return fmt.Errorf("the public Sigstore root in use does not parse: %w", err)
	}
	for _, p := range authoritiesOf(pub) {
		if p.Leaf == nil {
			continue
		}
		knows := func(a *root.SigstoreTimestampingAuthority) bool { return knowsAuthority(a, p.Leaf) }
		verifies := func(a *root.SigstoreTimestampingAuthority) bool { return verifiesLike(a, p) }
		if all := authoritiesOf(own); slices.ContainsFunc(all, knows) && !slices.ContainsFunc(all, verifies) {
			return refuse(ptr, errs.ReasonTrustedRoot, "the trusted root names the public timestamp authority "+signatures.NameText(p.Leaf.Subject)+
				" with another certificate chain or validity than Sigstore's public root, so the authority's timestamps would not verify")
		}
	}
	return nil
}

// authoritiesOf are the timestamp authorities of a trusted root.
func authoritiesOf(tr *root.TrustedRoot) []*root.SigstoreTimestampingAuthority {
	var out []*root.SigstoreTimestampingAuthority
	for _, t := range tr.TimestampingAuthorities() {
		if a, ok := t.(*root.SigstoreTimestampingAuthority); ok {
			out = append(out, a)
		}
	}
	return out
}

// knowsAuthority reports whether the integrity check takes a token signed by leaf for one of the authority a (internal/signatures/scheme/
// sigstore, knownBy): a names the certificate by its issuer, serial number and key, or names none and one of its certificates issued leaf.
func knowsAuthority(a *root.SigstoreTimestampingAuthority, leaf *x509.Certificate) bool {
	if a.Leaf != nil {
		return bytes.Equal(a.Leaf.RawIssuer, leaf.RawIssuer) && a.Leaf.SerialNumber.Cmp(leaf.SerialNumber) == 0 &&
			bytes.Equal(a.Leaf.RawSubjectPublicKeyInfo, leaf.RawSubjectPublicKeyInfo)
	}
	return slices.ContainsFunc(chainOf(a), func(c *x509.Certificate) bool { return leaf.CheckSignatureFrom(c) == nil })
}

// chainOf are the certificates a names above its leaf.
func chainOf(a *root.SigstoreTimestampingAuthority) []*x509.Certificate {
	if a.Root == nil {
		return a.Intermediates
	}
	return append(slices.Clone(a.Intermediates), a.Root)
}

// verifiesLike reports whether a verifies the public authority's tokens for as long as the public entry does: at the first and at the last
// moment the public entry's validity and its certificates allow, between which a's validity and its certificates' have no gap.
func verifiesLike(a, public *root.SigstoreTimestampingAuthority) bool {
	from, to := public.ValidityPeriodStart, public.ValidityPeriodEnd
	for _, c := range append(chainOf(public), public.Leaf) {
		if c.NotBefore.After(from) {
			from = c.NotBefore
		}
		if to.IsZero() || c.NotAfter.Before(to) {
			to = c.NotAfter
		}
	}
	return to.Before(from) || (verifiesAt(a, public.Leaf, from) && verifiesAt(a, public.Leaf, to))
}

// verifiesAt reports whether a verifies a token leaf signed at the time at, by the rules of sigstore-go: a names a root, no other leaf, a
// validity that holds the time, and leaf chains to the root for time stamping.
func verifiesAt(a *root.SigstoreTimestampingAuthority, leaf *x509.Certificate, at time.Time) bool {
	switch {
	case a.Root == nil, a.Leaf != nil && !a.Leaf.Equal(leaf):
		return false
	case !a.ValidityPeriodStart.IsZero() && at.Before(a.ValidityPeriodStart), !a.ValidityPeriodEnd.IsZero() && at.After(a.ValidityPeriodEnd):
		return false
	}
	roots, between := x509.NewCertPool(), x509.NewCertPool()
	roots.AddCert(a.Root)
	for _, c := range a.Intermediates {
		between.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: between, CurrentTime: at, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping},
	})
	return err == nil
}
