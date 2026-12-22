package repository

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
)

// memberProber records the format's member each unsaved probe carried and sends nothing.
type memberProber struct{ members []json.RawMessage }

func (p *memberProber) TestSaved(context.Context, Repository, RemoteSettings, string, outbound.Progress) outbound.TestResult {
	return outbound.TestResult{}
}

func (p *memberProber) TestUnsaved(_ context.Context, u UnsavedProbe, _ outbound.Progress) outbound.TestResult {
	p.members = append(p.members, u.FormatSettings)
	return outbound.TestResult{}
}

// testPEMKey is a public key in PEM, made at run time.
func testPEMKey(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// TestR_APK_017_TheUnsavedTestCarriesTheFormatsMember: the test of an unsaved section takes the format's settings member as settings
// (Q-API-601) and hands it to the probe for the stage Signature, validated like the member of a create with its errors below
// /settings; a preset's URL brings the preset's keys; a missing key is left to the stage, which says so; a format without a member
// refuses settings.
func TestR_APK_017_TheUnsavedTestCarriesTheFormatsMember(t *testing.T) {
	key := testPEMKey(t)
	presetKeys, _ := json.Marshal(map[string]string{"upstreamKeys": key})
	cat := remoteCatalog()
	cat.Register(catalog.Entry{Facts: catalog.Facts{
		ID: apkFormat, Classes: []Class{Remote}, Layout: apkFormat, ProtocolBasePath: "/api/apk/{project}/{key}/", PatternSubject: SubjectPath,
		SettingsSchema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","additionalProperties":false,
			"properties":{"upstreamKeys":{"type":"string"},"upstreamKeyList":{"type":"array","readOnly":true}}}`),
		UpstreamPresets: []catalog.UpstreamPreset{{ID: "distro", DisplayName: "Distro", URL: "https://distro.example.org/", Default: true, Settings: presetKeys}},
	}})
	p := &memberProber{}
	s := &Service{cat: cat}
	s.remote.Store(&RemoteDeps{Prober: p})
	test := func(body string) error {
		run, err := s.UpstreamTestUnsaved(t.Context(), Caller{}, []byte(body))
		if err == nil {
			run(t.Context(), nil)
		}
		return err
	}
	keyOf := func(i int) string {
		var m struct {
			UpstreamKeys string            `json:"upstreamKeys"`
			List         []json.RawMessage `json:"upstreamKeyList"`
		}
		_ = json.Unmarshal(p.members[i], &m)
		return m.UpstreamKeys
	}

	settings, _ := json.Marshal(map[string]string{"upstreamKeys": key})
	if err := test(`{"format":"apk","remote":{"url":"https://mirror.example.com/alpine/"},"settings":` + string(settings) + `}`); err != nil {
		t.Fatal(err)
	}
	if err := test(`{"format":"apk","remote":{"url":"https://distro.example.org/"}}`); err != nil {
		t.Fatal(err)
	}
	if err := test(`{"format":"apk","remote":{"url":"https://mirror.example.com/alpine/"}}`); err != nil {
		t.Fatalf("a section without keys: %v", err)
	}
	if len(p.members) != 3 || keyOf(0) != key || keyOf(1) != key || keyOf(2) != "" {
		t.Fatalf("the probes carried %q", p.members)
	}
	if !strings.Contains(string(p.members[0]), "upstreamKeyList") {
		t.Fatalf("the member carries no key list: %s", p.members[0])
	}

	err := test(`{"format":"apk","remote":{"url":"https://mirror.example.com/alpine/"},"settings":{"upstreamKeys":"not a key"}}`)
	if got := fieldsOf(err)["/settings/upstreamKeys"]; got != errs.ReasonPublicKey.String() {
		t.Errorf("a key that does not parse: %v", err)
	}
	err = test(`{"format":"npmlike","remote":{"url":"https://registry.example.com/"},"settings":{"x":1}}`)
	if got := fieldsOf(err)["/settings"]; got != errs.ReasonNotForKind.String() {
		t.Errorf("a format without a member: %v", err)
	}
	if len(p.members) != 3 {
		t.Fatalf("a refused section was probed: %d probes", len(p.members))
	}
}
