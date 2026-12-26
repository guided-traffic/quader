package openpgp

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/rawkey/pki/pkitest"
)

// rInput is the check of an R package's signature as the job hands it: SHA256.sig as bytes, the package as the subject and its SHA256
// file as the content (R-CRAN-027).
func rInput(sig, pkg []byte, certs ...anchors.OpenPGPCertificate) scheme.Input {
	blobs := pkitest.NewBlobs()
	d := blobs.Put(pkg)
	return scheme.Input{
		Scheme: signatures.SchemeOpenPGP, Role: signatures.RolePublisher, Raw: sig, ObjectSize: int64(len(sig)), Subject: d, ContentBlob: d,
		ContentLocator: locatorRSHA256, Blobs: blobs, Keys: scheme.Keys{OpenPGP: certs}, Limits: scheme.DefaultLimits(), ReceivedAt: time.Now(),
	}
}

// TestR_CRAN_027_Signature: SHA256.sig of an R package is valid when a known key signed the package's SHA256 and every file is the one
// SHA256 names, of a source package and of each binary archive; a file changed after signing is invalid (digest_mismatch) whatever key is
// known; a hidden file beside the signed ones is unsupported (content_uncovered) and named, with or without a known key; an unknown key is
// no_key; a content that is no R package is malformed; a package above signatures.max_content_size is unsupported
// (limits_exceeded) and not read (formats/cran.md R-CRAN-027, Q-CRAN-61). Unit, milliseconds, packages of a few hundred bytes, a key made
// in the test.
func TestR_CRAN_027_Signature(t *testing.T) {
	k, cert := releaseKey(t)
	var sig []byte
	sign := func(sums []byte) []byte {
		sig = detached(t, k, sums)
		return sig
	}
	for _, s := range []crantest.Spec{
		crantest.Source("acmehello", "1.0.0"),
		crantest.Windows("acmehello", "1.0.0", "4.6.0"),
		crantest.MacOS("acmehello", "1.0.0", "4.6.0"),
		crantest.Linux("acmehello", "1.0.0", "4.6.0"),
	} {
		s.Sign = sign
		pkg := crantest.Build(s)
		t.Run(crantest.File(s), func(t *testing.T) {
			wantState(t, run(t, rInput(sig, pkg, cert)), signatures.StateValid, "")
		})
	}

	s := crantest.Source("acmehello", "1.0.0")
	s.Sign = sign
	pkg := crantest.Build(s)
	wantState(t, run(t, rInput(sig, pkg)), signatures.StateNoKey, "")

	s.Tamper = true
	tampered := crantest.Build(s)
	wantState(t, run(t, rInput(sig, tampered, cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	wantState(t, run(t, rInput(sig, tampered)), signatures.StateInvalid, signatures.ReasonDigestMismatch)

	wantState(t, run(t, rInput(sig, []byte("no R package"), cert)), signatures.StateMalformed, signatures.ReasonContentUnreadable)
	wantState(t, run(t, rInput(sig, crantest.Build(crantest.Source("acmehello", "1.0.0")), cert)), signatures.StateInvalid,
		signatures.ReasonDigestMismatch)

	// A hidden file, which SHA256 never names, added to a signed package: the signature holds and does not cover it.
	s.Tamper, s.Hidden = false, []string{".Rprofile"}
	hidden := crantest.Build(s)
	for name, in := range map[string]scheme.Input{"a known key": rInput(sig, hidden, cert), "an unknown key": rInput(sig, hidden)} {
		out := run(t, in)
		wantState(t, out, signatures.StateUnsupported, signatures.ReasonContentUncovered)
		if d := string(out.Result.Signer); !strings.Contains(d, `\".Rprofile\"`) || strings.Contains(d, "more") {
			t.Errorf("%s: the signer's detail names no hidden file, or more than there are: %s", name, d)
		}
	}
	s.Hidden = []string{"inst/.d/x", "vignettes/.install_extras", ".aspell/defaults.R", ".b"}
	if d := string(run(t, rInput(sig, crantest.Build(s), cert)).Result.Signer); !strings.Contains(d, ".aspell/defaults.R") ||
		!strings.Contains(d, "inst/.d/x") || strings.Contains(d, ".install_extras") || !strings.Contains(d, "and 1 more") {
		t.Errorf("the signer's detail of four hidden files: %s", d)
	}
	s.Tamper = true
	wantState(t, run(t, rInput(sig, crantest.Build(s), cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	s.Tamper = false
	wantState(t, run(t, rInput(detached(t, k, []byte("other sums")), hidden, cert)), signatures.StateInvalid, signatures.ReasonDigestMismatch)
	s.Hidden = nil

	big := rInput(sig, pkg, cert)
	big.Limits.MaxContentSize = int64(len(pkg)) - 1
	wantState(t, run(t, big), signatures.StateUnsupported, signatures.ReasonLimitsExceeded)

	if a, ok := pkgfile.Sniff(pkg); !ok || a != pkgfile.TarGz {
		t.Fatalf("Sniff of a source package: %v %t", a, ok)
	}
}
