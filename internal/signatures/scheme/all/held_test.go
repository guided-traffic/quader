package all

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/sigstore/sigstoretest"
)

// TestR_SIG_013_AResultTheRowCannotHoldIsMalformed: whatever scheme answers it, a result its row or a later read of the row would be
// refused for is malformed with the reason of the bound it breaks, without identifiers and evidence and with the count of the object's
// parts kept, and a result at the bounds passes as it is. One result per rule through a stub verifier, up to 48 KiB,
// milliseconds.
func TestR_SIG_013_AResultTheRowCannotHoldIsMalformed(t *testing.T) {
	const unreadable, tooLarge = signatures.ReasonContentUnreadable, signatures.ReasonLimitsExceeded
	signer := func(size int) json.RawMessage {
		return json.RawMessage(`{"subject":"` + strings.Repeat("s", size-len(`{"subject":""}`)) + `"}`)
	}
	bundle := func(doc string) *scheme.Evidence {
		return &scheme.Evidence{Sigstore: &scheme.SigstoreEvidence{Bundle: json.RawMessage(doc), DigestAlg: "sha256"}}
	}
	for _, tc := range []struct {
		name   string
		change func(o *scheme.Output)
		reason string // "" for a result that passes
	}{
		{"nothing unusual", func(*scheme.Output) {}, ""},
		{"a predicate type with U+0000", func(o *scheme.Output) { o.Result.PredicateType = "a\x00b" }, unreadable},
		{"a predicate type of 512 characters", func(o *scheme.Output) { o.Result.PredicateType = strings.Repeat("ü", 512) }, ""},
		{"a predicate type of 513 characters", func(o *scheme.Output) { o.Result.PredicateType = strings.Repeat("ü", 513) }, tooLarge},
		{"a signer with U+0000", func(o *scheme.Output) { o.Result.Signer = json.RawMessage(`{"subject":"a\u0000"}`) }, unreadable},
		{"a signer of 48 KiB", func(o *scheme.Output) { o.Result.Signer = signer(48 << 10) }, ""},
		{"a signer above 48 KiB", func(o *scheme.Output) { o.Result.Signer = signer(48<<10 + 1) }, tooLarge},
		{"a key identifier with U+0000", func(o *scheme.Output) { o.Result.KeyIDs = []string{"ab", "a\x00"} }, unreadable},
		{"a key identifier of 2,048 bytes", func(o *scheme.Output) { o.Result.KeyIDs = []string{strings.Repeat("k", 2048)} }, ""},
		{"a key identifier above 2,048 bytes", func(o *scheme.Output) { o.Result.KeyIDs = []string{strings.Repeat("k", 2049)} }, tooLarge},
		{"evidence with U+0000", func(o *scheme.Output) { o.Result.Evidence = []byte(`{"sigstore":{"bundle":{"x":"\u0000"}}}`) }, unreadable},
		{"evidence the job has yet to encode, with U+0000", func(o *scheme.Output) { o.Evidence = bundle(`{"x":"\u0000"}`) }, unreadable},
		{"evidence with half a surrogate pair", func(o *scheme.Output) { o.Evidence = bundle(`{"x":"\ud800"}`) }, unreadable},
		{"evidence with a number no database holds", func(o *scheme.Output) { o.Evidence = bundle(`{"x":1e999999}`) }, unreadable},
		{"evidence that is no UTF-8", func(o *scheme.Output) { o.Evidence = bundle("{\"x\":\"\xe9\"}") }, unreadable},
		{"ordinary evidence", func(o *scheme.Output) { o.Evidence = bundle(`{"x":"\\u0000"}`) }, ""},
		{"a claimed time after the year 9999", func(o *scheme.Output) { o.Result.ClaimedAt = time.Unix(1<<40, 0) }, unreadable},
		{"a claimed time before the year 1", func(o *scheme.Output) { o.Result.ClaimedAt = time.Unix(-1<<40, 0) }, unreadable},
		{"a proven time after the year 9999", func(o *scheme.Output) { o.Result.ProvenAt = time.Unix(1<<40, 0) }, unreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := scheme.Output{Parts: 3, Result: signatures.Result{
				State: signatures.StateValid, Role: signatures.RoleProvenance, KeyIDs: []string{"ab"}, SignedDigest: []byte{1}, DigestAlg: "sha256",
				PredicateType: "https://slsa.dev/provenance/v1", Signer: json.RawMessage(`{"subject":"CN=ci"}`),
			}}
			tc.change(&answer)
			out, err := run(t.Context(), scheme.Input{Role: signatures.RoleAttestation, Limits: scheme.DefaultLimits()}, 0,
				func(context.Context, scheme.Input) (scheme.Output, error) { return answer, nil })
			if err != nil {
				t.Fatal(err)
			}
			r := out.Result
			if tc.reason == "" {
				if r.State != signatures.StateValid || len(r.KeyIDs) == 0 || r.PredicateType != answer.Result.PredicateType {
					t.Fatalf("a result the row holds became %s (%s)", r.State, r.Reason)
				}
				return
			}
			if r.State != signatures.StateMalformed || r.Reason != tc.reason {
				t.Fatalf("%s (%s), want malformed (%s)", r.State, r.Reason, tc.reason)
			}
			if out.Evidence != nil || r.Evidence != nil || r.KeyIDs != nil || r.SignedDigest != nil || r.DigestAlg != "" || r.PredicateType != "" ||
				!r.ClaimedAt.IsZero() || !r.ProvenAt.IsZero() {
				t.Errorf("a refused result keeps what the row cannot hold or a block would match: %+v", r)
			}
			var s signatures.Signer
			if err := json.Unmarshal(r.Signer, &s); err != nil || s.Detail == "" || s.Subject != "" {
				t.Errorf("signer %s, want the sentence that says why alone", r.Signer)
			}
			if out.Parts != 3 || r.Role != signatures.RoleProvenance {
				t.Errorf("parts %d, role %s; want 3 and provenance", out.Parts, r.Role)
			}
		})
	}

	t.Run("a key identifier that is no UTF-8 does not refuse the signature", func(t *testing.T) {
		ids := []string{"0a1b", "CN=Caf\xe9|17"}
		out, err := run(t.Context(), scheme.Input{Limits: scheme.DefaultLimits()}, 0, func(context.Context, scheme.Input) (scheme.Output, error) {
			return scheme.Output{Result: signatures.Result{State: signatures.StateValid, Role: signatures.RolePublisher, KeyIDs: ids}}, nil
		})
		if err != nil || out.Result.State != signatures.StateValid {
			t.Fatalf("%s (%s), %v; want valid", out.Result.State, out.Result.Reason, err)
		}
		if want := []string{"0a1b", "CN=Caf\uFFFD|17"}; !slices.Equal(out.Result.KeyIDs, want) {
			t.Errorf("key identifiers %q, want %q", out.Result.KeyIDs, want)
		}
	})
}

// TestR_SIG_013_AHostileBundleIsMalformedBeforeItsRow: Sigstore bundles as a writer or an upstream can store them, read by the scheme's
// own verifier: the statement is read before anything is verified, so none of them needs a signature that holds. Bundles of a few hundred bytes, milliseconds.
func TestR_SIG_013_AHostileBundleIsMalformedBeforeItsRow(t *testing.T) {
	subject := sha256.Sum256([]byte("an image's manifest"))
	statement := func(predicateType string) string {
		return fmt.Sprintf(`{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":"app","digest":{"sha256":"%x"}}],"predicateType":"%s"}`, subject, predicateType)
	}
	bundle := func(statement, material string) []byte {
		return fmt.Appendf(nil, `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{"publicKey":{"hint":"a-key"}%s},`+
			`"dsseEnvelope":{"payload":"%s","payloadType":"application/vnd.in-toto+json","signatures":[{"sig":"%s"}]}}`,
			material, base64.StdEncoding.EncodeToString([]byte(statement)), base64.StdEncoding.EncodeToString([]byte("no signature")))
	}
	const slsa = "https://slsa.dev/provenance/v1"
	// logged is a bundle whose certificate signed the statement, with a log entry that states a time before the year 1; no root of the check knows
	// its log, so the time is the entry's own claim.
	vs, err := sigstoretest.New()
	if err != nil {
		t.Fatal(err)
	}
	sg, err := vs.SignLoggedAt(sigstoretest.GitHub("acme/tools", "release.yml", "push"), []byte(statement(slsa)), time.Now(), time.Unix(-1<<40, 0))
	if err != nil {
		t.Fatal(err)
	}
	logged, err := sg.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		raw    []byte
		state  signatures.State
		reason string
	}{
		{"an ordinary statement", bundle(statement(slsa), ""), signatures.StateNoKey, ""},
		{"U+0000 in the predicate type", bundle(statement(`a\u0000b`), ""), signatures.StateMalformed, signatures.ReasonContentUnreadable},
		{"a predicate type of 600 characters", bundle(statement(strings.Repeat("p", 600)), ""), signatures.StateMalformed, signatures.ReasonLimitsExceeded},
		{"U+0000 in a member the verifier skips", bundle(statement(slsa), `,"x":"\u0000"`), signatures.StateMalformed, signatures.ReasonContentUnreadable},
		{"a log entry of a time before the year 1", logged, signatures.StateMalformed, signatures.ReasonContentUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Check(t.Context(), scheme.Input{
				Scheme: signatures.SchemeSigstoreBundle, Role: signatures.RoleAttestation, Raw: tc.raw, ObjectSize: int64(len(tc.raw)),
				ObjectSHA256: sha256.Sum256(tc.raw), Subject: subject, Now: time.Now(),
			}, 0)
			if err != nil {
				t.Fatal(err)
			}
			if out.Result.State != tc.state || out.Result.Reason != tc.reason {
				t.Fatalf("%s (%s) %s, want %s (%s)", out.Result.State, out.Result.Reason, out.Result.Signer, tc.state, tc.reason)
			}
		})
	}
}
