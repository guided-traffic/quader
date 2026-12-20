package all

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conan/pkgsign"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
)

// blobs is one stored blob as the worker reads it (scheme.Blobs).
type blobs map[[32]byte][]byte

func (b blobs) Content(_ context.Context, d [32]byte) (scheme.Content, error) {
	data, ok := b[d]
	if !ok {
		return nil, scheme.ErrBlobMissing
	}
	return content(data), nil
}

type content []byte

func (c content) Size() int64 { return int64(len(c)) }
func (c content) Bytes(limit int64) ([]byte, error) {
	if int64(len(c)) > limit {
		return nil, fmt.Errorf("the blob is larger than %d bytes", limit)
	}
	return c, nil
}
func (c content) Reader() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(c)), nil }
func (c content) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(c), nil }

// TestR_SIG_013_AnObjectInsideALargerProvenanceIsReadWithinTheBound: a PyPI provenance just over signatures.max_object_size (256 KiB)
// whose three attestations are each below it, as an upload's field of 256 KiB makes it with the publisher statement added
// (formats/pypi.md R-PYPI-027): the check the worker runs reads each attestation by its locator inside the stored provenance and finds
// it valid; none is refused as too large because the whole file is. Under a bound of 64 KiB, the same provenance is over four times
// the bound and its smallest attestation is refused (limits_exceeded). Unit, a virtual Sigstore, a provenance of about 270 KB built in
// the test, about 0.1 s.
func TestR_SIG_013_AnObjectInsideALargerProvenanceIsReadWithinTheBound(t *testing.T) {
	vs, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := vs.TrustedRoot()
	if err != nil {
		t.Fatal(err)
	}
	const (
		wheel     = "acme_tools-1.0-py3-none-any.whl"
		publisher = `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{}}`
	)
	subject := sha256.Sum256([]byte("PK\x03\x04 a wheel of acme-tools"))
	limit := scheme.DefaultLimits().MaxObjectSize
	// attestation is an SLSA provenance attestation of the wheel whose predicate carries pad bytes of build parameters, as a build with
	// many resolved dependencies writes it.
	attestation := func(pad int) json.RawMessage {
		stmt := fmt.Appendf(nil, `{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":%q,"digest":{"sha256":%q}}],`+
			`"predicateType":%q,"predicate":{"buildDefinition":{"externalParameters":{"notes":%q}}}}`,
			wheel, hex.EncodeToString(subject[:]), sigstoretest.PredicateSLSA, strings.Repeat("n", pad))
		sg, err := vs.Sign(sigstoretest.GitHub("acme/tools", "release.yml", "push"), stmt, time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		obj, err := sg.Attestation()
		if err != nil {
			t.Fatal(err)
		}
		return obj
	}
	// check is the worker's check of attestation a of a provenance stored as a blob, under signatures.max_object_size maxObject.
	check := func(prov []byte, atts []json.RawMessage, a int, maxObject int64) scheme.Output {
		t.Helper()
		digest := sha256.Sum256(prov)
		limits := scheme.DefaultLimits()
		limits.MaxObjectSize = maxObject
		out, err := Check(context.Background(), scheme.Input{
			Scheme: signatures.SchemePEP740, Role: signatures.RoleProvenance, ObjectSHA256: sha256.Sum256(atts[a]), ItemBlob: digest,
			Locator: "#/attestation_bundles/0/attestations/" + strconv.Itoa(a), ObjectSize: int64(len(atts[a])),
			Subject: subject, SubjectName: wheel, Publisher: []byte(publisher), Blobs: blobs{digest: prov},
			Roots: []scheme.SigstoreRoot{{AnchorID: 9, TrustedRoot: tr}}, Now: time.Now(), Limits: limits,
		}, 0)
		if err != nil {
			t.Fatalf("attestation %d: %v", a, err)
		}
		return out
	}
	provenance := func(atts ...json.RawMessage) []byte {
		prov, err := sigstoretest.Provenance(sigstoretest.ProvenanceBundle{Publisher: json.RawMessage(publisher), Attestations: atts})
		if err != nil {
			t.Fatal(err)
		}
		return prov
	}

	atts := []json.RawMessage{attestation(0), attestation(92_000), attestation(92_000)}
	prov := provenance(atts...)
	if int64(len(prov)) <= limit || int64(len(prov)) > limit+limit/16 {
		t.Fatalf("the provenance is %d bytes, want just over %d", len(prov), limit)
	}
	for a := range atts {
		if int64(len(atts[a])) >= limit {
			t.Fatalf("attestation %d is %d bytes, not below the bound", a, len(atts[a]))
		}
		if out := check(prov, atts, a, limit); out.Result.State != signatures.StateValid {
			t.Errorf("attestation %d of a provenance of %d bytes: %s (%s)", a, len(prov), out.Result.State, out.Result.Reason)
		}
	}

	t.Run("an attestation inside a document over four times the bound is refused", func(t *testing.T) {
		const small = 64 << 10
		if len(atts[0]) >= small || len(prov) <= 4*small {
			t.Fatalf("attestation 0 is %d bytes and the provenance %d, want below %d and over %d", len(atts[0]), len(prov), small, 4*small)
		}
		if out := check(prov, atts, 0, small); out.Result.State != signatures.StateMalformed || out.Result.Reason != signatures.ReasonLimitsExceeded {
			t.Errorf("attestation 0 under a bound of %d bytes: %s (%s)", small, out.Result.State, out.Result.Reason)
		}
	})
}

// TestR_CONAN_029_AConanPluginsSignatureIsUnsupportedUnderItsName: the file of a Conan package signing plugin answers scheme_unknown with
// the method and the provider of the part that was asked, and how many it names; an unreadable file is malformed, one past the bound is
// refused unread, and another object of an unknown scheme keeps no name. Under 1 KB.
func TestR_CONAN_029_AConanPluginsSignatureIsUnsupportedUnderItsName(t *testing.T) {
	check := func(body, media string, part int) (scheme.Output, signatures.Signer) {
		t.Helper()
		d := sha256.Sum256([]byte(body))
		out, err := Check(t.Context(), scheme.Input{
			Scheme: signatures.SchemeUnknown, Role: signatures.RolePublisher, MediaType: media, Part: part, ObjectSHA256: d, ItemBlob: d,
			ObjectSize: int64(len(body)), Subject: [32]byte{1}, Blobs: blobs{d: []byte(body)},
		}, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		var s signatures.Signer
		if len(out.Result.Signer) > 0 {
			if err := json.Unmarshal(out.Result.Signer, &s); err != nil {
				t.Fatal(err)
			}
		}
		return out, s
	}
	two := `{"signatures": [{"method": "openssl-dgst", "provider": "acme"}, {"method": "sigstore", "provider": "acme"}]}`
	for _, c := range []struct {
		name, body, media string
		part              int
		state             signatures.State
		scheme            string
		parts             int
	}{
		{"the first signature", two, pkgsign.MediaType, 0, signatures.StateUnsupported, "openssl-dgst (acme)", 2},
		{"the second", two, pkgsign.MediaType, 1, signatures.StateUnsupported, "sigstore (acme)", 2},
		{"a file that names none", "{}", pkgsign.MediaType, 0, signatures.StateUnsupported, "", 0},
		{"no JSON", "signed", pkgsign.MediaType, 0, signatures.StateMalformed, "", 0},
		{"another unknown object", two, "application/json", 0, signatures.StateUnsupported, "", 0},
	} {
		out, s := check(c.body, c.media, c.part)
		if out.Result.State != c.state || s.SchemeName != c.scheme || out.Parts != c.parts || out.Result.Role != signatures.RolePublisher || out.Evidence != nil {
			t.Errorf("%s: %s %s, %q, %d parts", c.name, out.Result.State, out.Result.Reason, s.SchemeName, out.Parts)
		}
	}
	if out, _ := check(strings.Repeat("x", int(scheme.DefaultLimits().MaxObjectSize)+1), pkgsign.MediaType, 0); out.Result.Reason != signatures.ReasonLimitsExceeded {
		t.Errorf("a file past the bound: %s %s", out.Result.State, out.Result.Reason)
	}
}
