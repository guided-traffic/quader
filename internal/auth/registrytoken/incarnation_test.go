package registrytoken

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/secrets"
)

// TestR_OCI_005_ARegistryTokenBelongsToOneIncarnationAndPayloadVersion3 (Q-OCI-282, Q-OCI-283): the keys of a registry token are
// derived from the ring and the installation's incarnation, so a copy restored with the same ring, or the installation after a
// restore, refuses a token of another life; a token of payload version 1 or 2 is malformed even under a MAC that verifies; scan and
// blob tokens are issued in version 3 and verify for their own lifetimes. Milliseconds, no I/O beyond two key files.
func TestR_OCI_005_ARegistryTokenBelongsToOneIncarnationAndPayloadVersion3(t *testing.T) {
	key := keyFile(t, t.TempDir(), "k1", 1)
	ring, err := secrets.Load(config.Secrets{EncryptionKeyFiles: []string{key}, ActiveKeyID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	s := signer(t, "k1", key)

	t.Run("a token signed under one incarnation is refused under another with the same ring", func(t *testing.T) {
		tok, err := s.Issue(patClaims())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Verify(tok, "default", t0); err != nil {
			t.Fatalf("under its own incarnation: %v", err)
		}
		copied, err := NewSigner(ring, "0192f0a1-0000-7000-8000-000000000002", 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := copied.Verify(tok, "default", t0); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("under another incarnation: %v, want the key unknown", err)
		}
	})

	t.Run("payload versions 1 and 2 are malformed, though the signer's own keys made their MAC and seal", func(t *testing.T) {
		for _, version := range []string{"1", "2"} {
			if _, err := s.Verify(oldToken(t, s, version, patClaims()), "default", t0); !errors.Is(err, ErrMalformed) {
				t.Errorf("version %s: %v, want malformed", version, err)
			}
		}
	})

	t.Run("scan and blob tokens are issued in version 3 and verify for their own lifetimes", func(t *testing.T) {
		scans, blobs := scanSigner(t), blobSigner(t)
		scan, _, err := scans.IssueScan(webRepo, "app", manifestDigest, t0)
		if err != nil {
			t.Fatal(err)
		}
		blob, _, err := blobs.IssueBlob(npmRepo, blobDigest, t0)
		if err != nil {
			t.Fatal(err)
		}
		// Both bounds are 10 minutes, twice oci.token_lifetime of the signer they derive from.
		late := t0.Add(10*time.Minute - time.Second)
		for name, c := range map[string]struct {
			tok string
			s   *Signer
		}{"scan": {scan.Reveal(), scans}, "blob": {blob.Reveal(), blobs}} {
			if p := payloadOf(t, c.tok); !bytes.HasPrefix(p, []byte("3:")) {
				t.Errorf("%s: payload %q", name, p)
			}
			if _, err := c.s.Verify(c.tok, ScanEndpoint, late); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

// oldToken writes the claims in payload version 1 ("1:<key id>:<claims>") or 2 (version 3's layout under the prefix 2), with the
// MAC, and for version 2 the seal, of the signer's own active key: what Verify read before Q-OCI-283.
func oldToken(t *testing.T, s *Signer, version string, c Claims) string {
	t.Helper()
	kid, key := s.keys.Active()
	w := wireOf(c)
	var payload []byte
	switch version {
	case "1":
		body, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		payload = []byte("1:" + kid + ":" + string(body))
	default:
		r, h := w.split()
		open, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		head := version + ":" + s.opaqueOf[kid] + ":" + string(open) + ":"
		sealedPart, err := s.seal(kid, []byte(head), plain)
		if err != nil {
			t.Fatal(err)
		}
		payload = append([]byte(head), sealedPart...)
	}
	signed := Prefix + b64(payload)
	return signed + "." + b64(mac(key, signed))
}
