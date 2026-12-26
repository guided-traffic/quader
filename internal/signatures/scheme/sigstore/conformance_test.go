package sigstore

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// TestR_SIG_007_ARealEntryOfTheNewerLogByAP384KeyProvesItsTime: three genuine bundles of Sigstore's conformance suite, each signed by a
// key on P-384 and logged in the newer transparency log, verify with their entry and their timestamp, and their identity is known.
//
// The suite's artifact is not in the repository. The envelope names its SHA-256 and passes the whole check; a message signature names its
// SHA-384, which only the content gives, so those two start after the comparison with the subject, at the digest the bundle itself states:
// that a message signature matches its artifact is not shown here. Unit, milliseconds, 43 KB.
func TestR_SIG_007_ARealEntryOfTheNewerLogByAP384KeyProvesItsTime(t *testing.T) {
	id := Identity{Issuer: "https://accounts.google.com", Identity: "untrusted-sa@sigstore-conformance.iam.gserviceaccount.com"}
	for _, tc := range []struct {
		folder, stamped string
		// subject is the SHA-256 an envelope's statement names, "" for a message signature.
		subject string
	}{
		{"rekor2-dsse-sha256-subject-ephemeral-p384-key", "2026-12-15T17:41:57Z", "a0cfc71271d6e278e57cd332ff957c3f7043fdda354c4cbb190a30d56efa01bf"},
		{"rekor2-ephemeral-ecdsa-p384", "2026-12-08T21:44:08Z", ""},
		{"rekor2-server-ecdsa-p384", "2026-12-09T18:52:02Z", ""},
	} {
		t.Run(tc.folder, func(t *testing.T) {
			file := func(name string) []byte {
				b, err := os.ReadFile(filepath.Join("testdata", "conformance", tc.folder, name))
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			doc := file("trusted_root.json")
			in := scheme.Input{
				Scheme: signatures.SchemeSigstoreBundle, Role: signatures.RoleAttestation, Raw: file("bundle.sigstore.json"),
				Roots: []scheme.SigstoreRoot{{AnchorID: 1, TrustedRoot: doc}}, Limits: scheme.DefaultLimits(),
			}
			var out scheme.Output
			if tc.subject != "" {
				sum, err := hex.DecodeString(tc.subject)
				if err != nil {
					t.Fatal(err)
				}
				copy(in.Subject[:], sum)
				out = check(t, in)
				// The root knows the log: an entry whose proof leads to another tree is refused, not passed over.
				other := in
				other.Raw = regexp.MustCompile(`"hashes": *\["[^"]*"`).ReplaceAll(in.Raw, fmt.Appendf(nil, `"hashes":[%q`, base64.StdEncoding.EncodeToString(sum)))
				wantState(t, check(t, other), signatures.StateInvalid, signatures.ReasonLogEntryInvalid)
			} else {
				out = checkedFromItsOwnDigest(t, in)
			}
			wantState(t, out, signatures.StateValid, "")
			if at := out.Result.ProvenAt.Format(time.RFC3339); at != tc.stamped || out.Result.TimeProof != "timestamp" {
				t.Fatalf("proven at %s by %q, want %s by the timestamp", at, out.Result.TimeProof, tc.stamped)
			}
			if s := signerOf(t, out); s.Algorithm != "ECDSA P-384" || s.HashAlgorithm != "SHA-384" || len(s.Log) != 1 || s.Log[0].Proof != "proof" {
				t.Fatalf("signer %s", out.Result.Signer)
			}
			root, err := LoadRoot(doc)
			if err != nil {
				t.Fatal(err)
			}
			if j, err := Judge(out.Evidence.Sigstore, root, id); err != nil || !j.Known || j.ProvenAt.Format(time.RFC3339) != tc.stamped {
				t.Fatalf("judged %+v, %v", j, err)
			}
		})
	}
}

// checkedFromItsOwnDigest is Check without the comparison with the subject: the artifact's digest is the one the bundle states.
func checkedFromItsOwnDigest(t *testing.T, in scheme.Input) scheme.Output {
	t.Helper()
	o, err := load(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	rd := read(o, in)
	if err := checkAlgorithms(o, in.Limits); err != nil {
		t.Fatal(err)
	}
	o.artifactAlg, o.artifactDigest = "sha384", o.digest
	if err := checkSigned(in, o, rd); err != nil {
		t.Fatal(err)
	}
	return answer(o, rd)
}
