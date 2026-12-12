package pypi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The attestations of an upload (R-PYPI-026, R-PYPI-027) against the host's check as a double (formattest.Attestations): what the format
// does with the field, the answer and the provenance. The check itself (the object, the statement, the chain, the publisher) is the
// platform's and its tests' (internal/signatures/upload, internal/signatures/scheme/sigstore); an upload through the real check is the
// integration area pypilocal's.

// ghPublisher is the statement the host writes for a GitHub Actions job of acme/tools running release.yml (signatures.md R-SIG-082).
const ghPublisher = `{"kind":"GitHub","repository":"acme/tools","workflow":"release.yml","environment":"","claims":{}}`

const (
	acmeWheel     = "acme_tools-1.0-py3-none-any.whl"
	predPublish   = "https://docs.pypi.org/attestations/publish/v1"
	predSLSA      = "https://slsa.dev/provenance/v1"
	spacedVersion = `{"version": 1, `
)

// attestationOf is a PEP 740 attestation object over a file, as the format reads it: its statement names the predicate, the file and its
// SHA-256; the certificate, the entry and the signature are placeholders no double reads. It is written with spaces, as Python's
// json.dumps writes it, so that a test sees the object kept byte for byte.
func attestationOf(predicate, file string, data []byte) []byte {
	sum := sha256.Sum256(data)
	stmt := fmt.Sprintf(`{"_type":"https://in-toto.io/Statement/v1","subject":[{"name":%q,"digest":{"sha256":%q}}],"predicateType":%q,"predicate":{}}`,
		file, hex.EncodeToString(sum[:]), predicate)
	return []byte(spacedVersion + `"verification_material": {"certificate": "AAEC", "transparency_entries": [{"logIndex": "1"}]}, ` +
		`"envelope": {"statement": "` + base64.StdEncoding.EncodeToString([]byte(stmt)) + `", "signature": "AAEC"}}`)
}

// attestationsField is the field as Twine writes it: json.dumps of the objects.
func attestationsField(atts ...[]byte) string {
	return "[" + string(bytes.Join(atts, []byte(", "))) + "]"
}

// attested uploads a file with the field attestations as Twine sends it.
func attested(h *formattest.Host, name, version, filename string, data []byte, atts string) (*formattest.Response, error) {
	ct, body := multipartOf(append(twineForm(name, version, filename, data), field{"attestations", atts}), filename, data)
	return post(h, ct, body)
}

// hostWith is a host whose check of attestations is the double.
func hostWith(v formats.SignatureVerdicts) *formattest.Host {
	o := hostOptions()
	o.Verdicts = v
	return formattest.NewHost(New(), o)
}

// TestR_PYPI_026_TheFieldIsBoundedAndSplit: the field is read up to 256 KiB (beyond, 413 attestations_too_large) and holds at most 8
// objects; what is no JSON array of objects is 400 attestation_invalid; an empty array is an upload without attestations. None of these
// reaches the check, and none stores a file. Unit, milliseconds, a wheel of a few hundred bytes and objects of a few hundred bytes (one of
// 256 KiB).
func TestR_PYPI_026_TheFieldIsBoundedAndSplit(t *testing.T) {
	data := wheelOf("acme-tools", "1.0", "x")
	att := attestationOf(predPublish, acmeWheel, data)
	nine := make([][]byte, 9)
	for i := range nine {
		nine[i] = att
	}
	for _, c := range []struct {
		name, field string
		status      int
		code        string
	}{
		{"a field longer than 256 KiB", attestationsField(append([]byte(spacedVersion+`"pad": "`), strings.Repeat("x", 256<<10)+`"}`...)), http.StatusRequestEntityTooLarge, "attestations_too_large"},
		{"nine objects", attestationsField(nine...), http.StatusBadRequest, "attestation_invalid"},
		{"no array", string(att), http.StatusBadRequest, "attestation_invalid"},
		{"an array of a number", "[1]", http.StatusBadRequest, "attestation_invalid"},
		{"no JSON", "[{", http.StatusBadRequest, "attestation_invalid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := &formattest.Attestations{Publisher: []byte(ghPublisher)}
			h := hostWith(v)
			r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, c.field)
			wantAnswer(t, r, err, c.status, c.code)
			if len(v.Calls()) != 0 {
				t.Fatal("a field the format refuses reached the check")
			}
			if _, ok := stat(t, h, FilePath("acme-tools", acmeWheel)); ok {
				t.Fatal("a refused upload stored its file")
			}
		})
	}
	t.Run("an empty array is no attestation", func(t *testing.T) {
		v := &formattest.Attestations{Publisher: []byte(ghPublisher)}
		h := hostWith(v)
		r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, "[]")
		if err != nil || r.Code != http.StatusOK || len(v.Calls()) != 0 {
			t.Fatalf("%v %d %q, %d checks", err, r.Code, r.Body.String(), len(v.Calls()))
		}
		if _, ok := stat(t, h, ProvenancePath("acme-tools", acmeWheel)); ok {
			t.Fatal("an upload without attestations has a provenance")
		}
	})
}

// TestR_PYPI_026_ARefusedAttestationRefusesTheUpload: the first refused attestation refuses the upload whole with its number, its detail
// and its reason, and nothing is stored: an upload whose credential names no publisher (step 3, publisher_unknown), and one whose second
// attestation the check refuses. Unit, milliseconds.
func TestR_PYPI_026_ARefusedAttestationRefusesTheUpload(t *testing.T) {
	data := wheelOf("acme-tools", "1.0", "x")
	field := attestationsField(attestationOf(predPublish, acmeWheel, data), attestationOf(predSLSA, acmeWheel, data))
	for _, c := range []struct {
		name string
		v    *formattest.Attestations
		want string
	}{
		{"a user's upload names no publisher", &formattest.Attestations{}, "attestation_invalid: Attestation 1: the upload names no publisher (publisher_unknown)."},
		{"the second attestation is another workflow's", &formattest.Attestations{
			Publisher: []byte(ghPublisher),
			Verdict: func(_ formats.AttestationCheck, i int) formats.AttestationVerdict {
				if i == 1 {
					return formats.AttestationVerdict{Reason: "publisher_mismatch", Detail: "signed by the workflow release.yml of acme/other"}
				}
				return formats.AttestationVerdict{}
			},
		}, "attestation_invalid: Attestation 2: signed by the workflow release.yml of acme/other (publisher_mismatch)."},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := hostWith(c.v)
			r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, field)
			wantAnswer(t, r, err, http.StatusBadRequest, "attestation_invalid")
			if got := strings.TrimSpace(r.Body.String()); got != c.want {
				t.Fatalf("the answer %q, want %q", got, c.want)
			}
			for _, p := range []string{FilePath("acme-tools", acmeWheel), MetadataPath("acme-tools", acmeWheel), ProvenancePath("acme-tools", acmeWheel)} {
				if _, ok := stat(t, h, p); ok {
					t.Fatalf("a refused upload stored %s", p)
				}
			}
			if got := versionsOf(t, h, "acme-tools"); len(got) != 0 {
				t.Fatalf("a refused upload made the versions %v", got)
			}
		})
	}
}

// TestR_PYPI_027_AnAttestedUploadKeepsItsProvenance: the check is handed the file's canonical path, name and SHA-256 and the objects as
// sent; the provenance of one bundle, the host's statement and the objects byte for byte is stored beside the file, linked to no
// version, recorded on the file's row and served with its media type. The same bytes again keep the first provenance, and are refused
// when an attestation fails (Q-PYPI-45). The provenance goes with its file, and a delete of it alone is 409. With signatures off the
// upload keeps none (Q-SIG-459). Unit, milliseconds, objects of a few hundred bytes.
func TestR_PYPI_027_AnAttestedUploadKeepsItsProvenance(t *testing.T) {
	ctx := context.Background()
	data := wheelOf("acme-tools", "1.0", "x")
	pub, slsa := attestationOf(predPublish, acmeWheel, data), attestationOf(predSLSA, acmeWheel, data)
	v := &formattest.Attestations{Publisher: []byte(ghPublisher)}
	h := hostWith(v)
	if r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(pub, slsa)); err != nil || r.Code != http.StatusOK {
		t.Fatalf("the attested upload: %v %d %q", err, r.Code, r.Body.String())
	}
	calls := v.Calls()
	if len(calls) != 1 || calls[0].Path != FilePath("acme-tools", acmeWheel) || calls[0].SubjectName != acmeWheel ||
		calls[0].Subject != sha256.Sum256(data) || !slices.EqualFunc(calls[0].Attestations, [][]byte{pub, slsa}, bytes.Equal) {
		t.Fatalf("the check was handed %+v", calls)
	}
	want := `{"version":1,"attestation_bundles":[{"publisher":` + ghPublisher + `,"attestations":[` + string(pub) + `,` + string(slsa) + `]}]}`
	prov := ProvenancePath("acme-tools", acmeWheel)
	if got := string(read(t, h, prov)); got != want {
		t.Fatalf("the provenance is\n%s\nwant\n%s", got, want)
	}
	it, _ := stat(t, h, prov)
	if it.Version != 0 || it.MediaType != mediaProvenance {
		t.Fatalf("the provenance item: version %d, media type %q", it.Version, it.MediaType)
	}
	row, _, _ := twinOf(h).File(ctx, nil, 0, "acme-tools", acmeWheel)
	if row.Provenance == nil || *row.Provenance != sha256.Sum256([]byte(want)) {
		t.Fatalf("the row records the provenance %v", row.Provenance)
	}
	r, err := h.Serve(ctx, http.MethodGet, prov, nil, false)
	if err != nil || r.Code != http.StatusOK || r.Body.String() != want || r.Header().Get("Content-Type") != mediaProvenance {
		t.Fatalf("GET of the provenance: %v %d %q %q", err, r.Code, r.Header().Get("Content-Type"), r.Body.String())
	}

	t.Run("the same bytes again keep the first provenance, and are refused for a failing attestation", func(t *testing.T) {
		if r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(pub)); err != nil || r.Code != http.StatusOK {
			t.Fatalf("the same bytes again: %v %d %q", err, r.Code, r.Body.String())
		}
		if got := string(read(t, h, prov)); got != want {
			t.Fatalf("the provenance changed to %s", got)
		}
		v.Verdict = func(formats.AttestationCheck, int) formats.AttestationVerdict {
			return formats.AttestationVerdict{Reason: "chain_broken", Detail: "issued by no Sigstore the repository's scope trusts"}
		}
		defer func() { v.Verdict = nil }()
		r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(pub))
		wantAnswer(t, r, err, http.StatusBadRequest, "attestation_invalid")
	})
	t.Run("a delete of the provenance alone is 409; it goes with its file", func(t *testing.T) {
		rq, err := h.NewRequest(ctx, http.MethodGet, "packages/acme-tools/"+acmeWheel, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Remove(ctx, rq, "delete", prov); !isCode(err, "conflict") {
			t.Fatalf("the delete of the provenance alone: %v", err)
		}
		if err := h.Remove(ctx, rq, "delete", FilePath("acme-tools", acmeWheel)); err != nil {
			t.Fatal(err)
		}
		if _, ok := stat(t, h, prov); ok {
			t.Fatal("the provenance outlived its file")
		}
	})
	t.Run("with signatures off nothing is checked and no provenance kept", func(t *testing.T) {
		h := newHost()
		if r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(pub)); err != nil || r.Code != http.StatusOK {
			t.Fatalf("%v %d %q", err, r.Code, r.Body.String())
		}
		if _, ok := stat(t, h, prov); ok {
			t.Fatal("an unchecked provenance was kept")
		}
		if row, _, _ := twinOf(h).File(ctx, nil, 0, "acme-tools", acmeWheel); row.Provenance != nil {
			t.Fatal("the row records a provenance that was not kept")
		}
	})
}

// TestR_PYPI_028_ThePageNamesTheProvenanceAtItsAddress: a local repository's page names an attested wheel's provenance by its absolute
// URL on the base URL it was read through, in both forms, and a file without one by none; the file's own URL stays relative. Two
// in-memory hosts on two base URLs, a wheel and an sdist of a few hundred bytes, milliseconds.
func TestR_PYPI_028_ThePageNamesTheProvenanceAtItsAddress(t *testing.T) {
	data := wheelOf("acme-tools", "1.0", "x")
	for _, base := range []string{"https://quader.example.com", "https://pypi.internal.example:8443"} {
		o := hostOptions()
		o.Verdicts, o.BaseURL = &formattest.Attestations{Publisher: []byte(ghPublisher)}, base
		h := formattest.NewHost(New(), o)
		if r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(attestationOf(predPublish, acmeWheel, data))); err != nil || r.Code != http.StatusOK {
			t.Fatalf("the attested upload: %v %d %q", err, r.Code, r.Body.String())
		}
		if err := sdist("acme-tools", "1.0")(h); err != nil {
			t.Fatal(err)
		}
		name := h.Repo().Name
		want := base + "/api/pypi/" + name.Project + "/" + name.Key + "/packages/acme-tools/" + acmeWheel + ".provenance"
		got := map[string]any{}
		for _, f := range jsonPage(t, h, "acme-tools").Files {
			got[f["filename"].(string)] = f["provenance"]
			if !strings.HasPrefix(f["url"].(string), "../../packages/") {
				t.Errorf("a file's URL %v is not relative", f["url"])
			}
		}
		if got[acmeWheel] != want || got["acme-tools-1.0.tar.gz"] != nil {
			t.Errorf("on %s the JSON names the provenances %v, want the wheel's %s alone", base, got, want)
		}
		if page := get(t, h, "simple/acme-tools/", "", "").Body.String(); strings.Count(page, "data-provenance=") != 1 ||
			!strings.Contains(page, `data-provenance="`+want+`">`+acmeWheel+`<`) {
			t.Errorf("on %s the HTML names the provenance otherwise:\n%s", base, page)
		}
	}
}

// TestR_PYPI_027_DetectNamesEachAttestationOfAProvenance:a provenance of two bundles and three attestations names three signatures of
// the file beside it, each a part of the provenance by its JSON pointer, its role by its predicate type, held to its bundle's publisher;
// a file names none. Unit, milliseconds.
func TestR_PYPI_027_DetectNamesEachAttestationOfAProvenance(t *testing.T) {
	data := []byte("an sdist")
	file := "acme-tools-1.0.tar.gz"
	a, b, c := attestationOf(predPublish, file, data), attestationOf(predSLSA, file, data), attestationOf(predPublish, file, []byte("x"))
	other := `{"kind": "GitLab", "repository": "group/tools", "workflow_filepath": ".gitlab-ci.yml", "environment": "", "claims": null}`
	doc := []byte(`{"version": 1, "attestation_bundles": [{"publisher": ` + ghPublisher + `, "attestations": [` + string(a) + `, ` + string(b) +
		`]}, {"publisher": ` + other + `, "attestations": [` + string(c) + `]}]}`)
	p := ProvenancePath("acme-tools", file)
	detect := func(path string, body []byte) []formats.SignatureCandidate {
		sum := sha256.Sum256(body)
		got, err := New().Signatures().Detect(context.Background(), formats.SignatureEvent{
			Repo: formats.RepoRef{Class: formats.Local}, Item: formats.ItemRef{ID: 1, Path: path}, Path: formats.Path{Path: path},
			Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(body),
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := detect(p, doc)
	compactOther := `{"kind":"GitLab","repository":"group/tools","workflow_filepath":".gitlab-ci.yml","environment":"","claims":null}`
	want := []struct {
		att           []byte
		pointer, role string
		publisher     string
	}{
		{a, "#/attestation_bundles/0/attestations/0", formats.SignatureRolePublisher, ghPublisher},
		{b, "#/attestation_bundles/0/attestations/1", formats.SignatureRoleProvenance, ghPublisher},
		{c, "#/attestation_bundles/1/attestations/0", formats.SignatureRolePublisher, compactOther},
	}
	if len(got) != len(want) {
		t.Fatalf("%d candidates, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Object.Path != p || g.Object.Locator != w.pointer || g.Object.SHA256 != sha256.Sum256(w.att) || g.Object.Size != int64(len(w.att)) ||
			g.SubjectPath != FilePath("acme-tools", file) || g.SubjectName != file || g.Role != w.role || string(g.Publisher) != w.publisher ||
			g.Source != formats.SignatureSourceSibling || g.SchemeHint != formats.SignatureSchemePEP740 || g.Location != p+w.pointer || g.Part != 0 {
			t.Errorf("candidate %d: %+v", i, g)
		}
	}
	if got := detect(FilePath("acme-tools", file), data); len(got) != 0 {
		t.Fatalf("a distribution file names %d signatures", len(got))
	}
}

// signatureCases are check 18's samples of the two kinds: an attested upload of a wheel whose provenance holds a publish attestation
// and an SLSA provenance.
func signatureCases() []formattest.SignatureCase {
	data := wheelOf("acme-tools", "1.0", "x")
	pub, slsa := attestationOf(predPublish, acmeWheel, data), attestationOf(predSLSA, acmeWheel, data)
	prov := ProvenancePath("acme-tools", acmeWheel)
	commit := func(h *formattest.Host) error {
		r, err := attested(h, "acme-tools", "1.0", acmeWheel, data, attestationsField(pub, slsa))
		if err == nil && r.Code != http.StatusOK {
			err = fmt.Errorf("the attested upload: %d %s", r.Code, r.Body.String())
		}
		return err
	}
	candidate := func(att []byte, pointer, role string) formats.SignatureCandidate {
		return formats.SignatureCandidate{
			Object:      formats.SignatureLocator{Path: prov, Locator: pointer, SHA256: sha256.Sum256(att)},
			SubjectPath: FilePath("acme-tools", acmeWheel), SubjectName: acmeWheel, Role: role, SchemeHint: formats.SignatureSchemePEP740,
			Source: formats.SignatureSourceSibling, Location: prov + pointer,
		}
	}
	return []formattest.SignatureCase{
		{
			Kind: "publish attestation", Path: prov, Commit: commit,
			Want: []formats.SignatureCandidate{candidate(pub, "#/attestation_bundles/0/attestations/0", formats.SignatureRolePublisher)},
		},
		{
			Kind: "provenance attestation", Path: prov, Commit: commit,
			Want: []formats.SignatureCandidate{candidate(slsa, "#/attestation_bundles/0/attestations/1", formats.SignatureRoleProvenance)},
		},
	}
}

// gateCases name the three kinds of R-SIG-063's row (Q-PYPI-47).
func gateCases() []formattest.GateCase {
	put := func(p string) func(h *formattest.Host) error {
		return func(h *formattest.Host) error {
			h.PutItem(p, "application/octet-stream", []byte("bytes of "+p))
			return nil
		}
	}
	return []formattest.GateCase{
		{Name: "a wheel is an artifact", Seed: put(FilePath("six", sixWheel)), Path: FilePath("six", sixWheel), Want: formats.GateArtifact, Attested: true},
		{Name: "an sdist is an artifact", Seed: put(FilePath("six", sixSdist)), Path: FilePath("six", sixSdist), Want: formats.GateArtifact, Attested: true},
		{Name: "a provenance is a signature file", Seed: put(ProvenancePath("six", sixSdist)), Path: ProvenancePath("six", sixSdist), Want: formats.GateSignatureFile},
		{Name: "a wheel's core metadata is none", Seed: put(MetadataPath("six", sixWheel)), Path: MetadataPath("six", sixWheel), Want: formats.GateNone},
	}
}

// attestedSix is a wheel of six uploaded with a publish attestation, for the kit's content case of the provenance.
func attestedSix(h *formattest.Host) error {
	data := wheelOf("six", "1.17.0", "1.17.0")
	r, err := attested(h, "six", "1.17.0", sixWheel, data, attestationsField(attestationOf(predPublish, sixWheel, data)))
	if err == nil && r.Code != http.StatusOK {
		err = fmt.Errorf("the attested upload: %d %s", r.Code, r.Body.String())
	}
	return err
}
