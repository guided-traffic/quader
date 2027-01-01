package repository

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"reflect"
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

// TestR_APK_017_AnOwnersUnsavedTestRunsWithTheStoredMember: a project Owner's test of a form sends the format's member as the repository
// holds it, with the members only a holder of repositories:write-config writes, and is run with them, in every format that has one: a
// test stores nothing. What decides where a request goes stays refused, and a finding of the format's member points below /settings.
// Milliseconds, bytes.
func TestR_APK_017_AnOwnersUnsavedTestRunsWithTheStoredMember(t *testing.T) {
	cat := remoteCatalog()
	register := func(id string) {
		if _, ok := cat.Lookup(id); ok {
			return
		}
		cat.Register(catalog.Entry{Facts: catalog.Facts{
			ID: catalog.ID(id), Classes: []Class{Remote}, Layout: id, ProtocolBasePath: "/api/" + id + "/{project}/{key}/", PatternSubject: SubjectPath,
			SettingsSchema: []byte(`{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","additionalProperties":false,
				"properties":{"mirror":{"type":"object"},"directories":{"type":"array","items":{"type":"string"}}}}`),
		}})
	}
	members := map[string]string{
		apkFormat: `{"directories":["x86_64","main/x86_64"],"mirror":{"directories":["x86_64"]}}`,
		debFormat: `{"mirror":{"suites":["stable"],"architectures":["arm64"]}}`,
		"oci":     `{"mirror":{"tags":["v1"]}}`,
	}
	p := &memberProber{}
	s := &Service{cat: cat}
	s.remote.Store(&RemoteDeps{Prober: p})
	for format, member := range members {
		register(format)
		t.Run(format, func(t *testing.T) {
			p.members = nil
			test := func(remote, settings string) error {
				run, err := s.UpstreamTestUnsaved(t.Context(), Caller{Restricted: true},
					[]byte(`{"format":"`+format+`","remote":`+remote+`,"settings":`+settings+`}`))
				if err == nil {
					run(t.Context(), nil)
				}
				return err
			}
			if err := test(`{"url":"https://mirror.example.com/a/"}`, member); err != nil {
				t.Fatalf("the test is refused: %v %v", err, fieldsOf(err))
			}
			var sent, want map[string]any
			_ = json.Unmarshal([]byte(member), &want)
			if len(p.members) != 1 || json.Unmarshal(p.members[0], &sent) != nil {
				t.Fatalf("the probes carried %q", p.members)
			}
			for name, v := range want {
				if !reflect.DeepEqual(sent[name], v) {
					t.Errorf("the probe carried %s, want %s %v", p.members[0], name, v)
				}
			}
			err := test(`{"url":"https://mirror.example.com/a/","privateAddresses":true}`, `"x"`)
			got := fieldsOf(err)
			if got["/remote/privateAddresses"] != errs.ReasonAdminOnly.String() {
				t.Errorf("private addresses: %v, want them refused to an Owner", got)
			}
			for pointer := range got {
				if strings.HasPrefix(pointer, "/"+format) {
					t.Errorf("a finding points at %s, which the body has not", pointer)
				}
			}
		})
	}
}
