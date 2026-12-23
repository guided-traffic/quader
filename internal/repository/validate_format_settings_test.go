package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

const npmLikeSchema = `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "latestGuard":          {"type": "boolean", "x-quader-classes": ["local"]},
    "serveRemovedVersions": {"type": "boolean", "x-quader-classes": ["remote"]},
    "latestStrategy":       {"type": "string", "enum": ["highest-member-latest", "newest-published"], "x-quader-classes": ["virtual"]}
  }
}`

// settingsCatalog holds an npm-like format with a settings schema and the generic format,
// which has none.
func settingsCatalog() *catalog.Registry {
	r := testCatalog()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "npm", Classes: []Class{Local, Remote, Virtual}, Layout: "npm", ProtocolBasePath: "/api/npm/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true, PriorityMembers: true, PinsAndClaims: true,
		SettingsSchema: []byte(npmLikeSchema),
	}, Names: lower{}})
	return r
}

func settingsValidate(t *testing.T, body string) (Document, error) {
	t.Helper()
	d, err := DecodeDocument([]byte(body))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	_, v := validate(settingsCatalog(), &d, true)
	return d, v.err()
}

func TestFormatSettingsMember(t *testing.T) {
	t.Run("R-REPO-004 the member named after the format is accepted and read back", func(t *testing.T) {
		d, err := settingsValidate(t, `{"key":"npm-local","class":"local","format":"npm","npm":{"latestGuard":false}}`)
		if err != nil {
			t.Fatal(err)
		}
		if string(d.NPM) != `{"latestGuard":false}` {
			t.Fatalf("npm = %s", d.NPM)
		}
	})
	t.Run("R-REPO-004 the stored form is canonical: key order and spacing do not make two documents", func(t *testing.T) {
		a, err := settingsValidate(t, `{"key":"npm-v","class":"virtual","format":"npm","npm":{ "latestStrategy" : "newest-published" }}`)
		if err != nil {
			t.Fatal(err)
		}
		b := Document{Settings: Settings{NPM: json.RawMessage(`{"latestStrategy":"newest-published"}`)}}
		b.normalize()
		if string(a.NPM) != string(b.NPM) {
			t.Fatalf("%s != %s", a.NPM, b.NPM)
		}
		stored, err := a.marshalConfig()
		if err != nil {
			t.Fatal(err)
		}
		var back Document
		if err := json.Unmarshal(stored, &back.Settings); err != nil {
			t.Fatal(err)
		}
		back.normalize()
		if string(back.NPM) != string(a.NPM) {
			t.Fatalf("read back %s, stored %s", back.NPM, a.NPM)
		}
	})
	t.Run("R-REPO-008 a value the schema refuses answers 422 with the pointer of the field", func(t *testing.T) {
		_, err := settingsValidate(t, `{"key":"npm-v","class":"virtual","format":"npm","npm":{"latestStrategy":"oldest"}}`)
		if e, ok := errs.As(err); !ok || e.Status() != 422 {
			t.Fatalf("err = %v", err)
		}
		if f := fieldsOf(err)["/npm/latestStrategy"]; f != errs.FieldNotOneOf.String() {
			t.Fatalf("fields = %v", fieldsOf(err))
		}
	})
	t.Run("R-REPO-008 an unknown setting and a wrong type are refused, every one reported", func(t *testing.T) {
		_, err := settingsValidate(t, `{"key":"npm-l","class":"local","format":"npm","npm":{"latestGuard":"yes","guard":true}}`)
		got := fieldsOf(err)
		if got["/npm/latestGuard"] != errs.ReasonSyntax.String() || got["/npm/guard"] != errs.ReasonUnknownMember.String() {
			t.Fatalf("fields = %v", got)
		}
	})
	t.Run("R-REPO-004 a setting of another class is not applicable", func(t *testing.T) {
		_, err := settingsValidate(t, `{"key":"npm-r","class":"remote","format":"npm","remote":{"url":"https://registry.example.org/"},"npm":{"latestGuard":true}}`)
		if got := fieldsOf(err)["/npm/latestGuard"]; got != errs.ReasonNotForKind.String() {
			t.Fatalf("fields = %v (%v)", fieldsOf(err), err)
		}
	})
	t.Run("R-REPO-004 the member of one format is not applicable to a repository of another", func(t *testing.T) {
		_, err := settingsValidate(t, `{"key":"gen","class":"local","format":"generic","npm":{"latestGuard":true}}`)
		if got := fieldsOf(err)["/npm"]; got != errs.ReasonNotForKind.String() {
			t.Fatalf("fields = %v (%v)", fieldsOf(err), err)
		}
	})
	t.Run("R-REPO-011 a null member is an omitted one", func(t *testing.T) {
		d, err := settingsValidate(t, `{"key":"npm-l","class":"local","format":"npm","npm":null}`)
		if err != nil || len(d.NPM) != 0 {
			t.Fatalf("npm = %s, err = %v", d.NPM, err)
		}
	})
}

// daysCatalog holds an oci-like format whose settings hold a whole number of days and one beside a list.
func daysCatalog() *catalog.Registry {
	r := testCatalog()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "oci", Classes: []Class{Local}, Layout: "oci", ProtocolBasePath: "/v2/{project}/{key}/",
		PatternSubject: SubjectName, PackageNames: true,
		SettingsSchema: []byte(`{"type":"object","additionalProperties":false,"properties":{
			"days":  {"type":"integer","minimum":1,"maximum":3650},
			"tiers": {"type":"array","items":{"type":"object","properties":{"days":{"type":"integer","minimum":1,"maximum":3650}}}}
		}}`),
	}, Names: lower{}})
	return r
}

// TestR_REPO_008_AWholeNumberOfASettingIsStoredAsAPlainInteger: JSON Schema takes 7.0 and 7e0 for the integer 7, so the settings of a
// format store it as 7 from a create and from a merge patch, at any depth: a statement's cast to int refuses the other spellings, and
// a reader in Go falls back to its default. A number that is not whole, or is above 2^53, stays as it was sent and the schema judges
// it. Bytes of data.
func TestR_REPO_008_AWholeNumberOfASettingIsStoredAsAPlainInteger(t *testing.T) {
	zeros := strings.Repeat("0", 5000)
	for _, c := range []struct {
		name, sent, stored string
		refused            bool
	}{
		{"plain", "7", "7", false},
		{"a fraction of zeros", "7.0", "7", false},
		{"an exponent of zero", "7e0", "7", false},
		{"an exponent", "36.5E+2", "3650", false},
		{"a negative exponent", "700e-2", "7", false},
		{"a very long whole number", "7." + zeros, "7", false},
		{"a long fraction its exponent makes whole", "0." + zeros + "7e5001", "7", false},
		{"no whole number", "7.5", "7.5", true},
		{"no whole number, very long", "7." + zeros + "1", "7." + zeros + "1", true},
		{"zero", "-0.0e9", "0", true},
		{"zero with an exponent no int holds", "0e99999999999999999999", "0", true},
		{"negative", "-7.0", "-7", true},
		{"the largest rewritten", "9007199254740992.0", "9007199254740992", true},
		{"above it", "9007199254740993.0", "9007199254740993.0", true},
		{"very large", "1e400000", "1e400000", true},
		{"an exponent no int holds", "7e99999999999999999999", "7e99999999999999999999", true},
		{"a negative exponent no int holds", "7e-99999999999999999999", "7e-99999999999999999999", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			member := `{"days":` + c.sent + `,"tiers":[{"days":` + c.sent + `}]}`
			want := `{"days":` + c.stored + `,"tiers":[{"days":` + c.stored + `}]}`
			head := `{"key":"images","class":"local","format":"oci"`
			created, err := DecodeDocument([]byte(head + `,"oci":` + member + `}`))
			if err != nil {
				t.Fatal(err)
			}
			current, err := DecodeDocument([]byte(head + `}`))
			if err != nil {
				t.Fatal(err)
			}
			patched, err := patchedDocument(current, func(cur []byte) ([]byte, error) {
				var doc map[string]json.RawMessage
				if err := json.Unmarshal(cur, &doc); err != nil {
					return nil, err
				}
				doc["oci"] = json.RawMessage(member)
				return json.Marshal(doc)
			})
			if err != nil {
				t.Fatal(err)
			}
			for how, d := range map[string]*Document{"create": &created, "patch": &patched} {
				if string(d.OCI) != want {
					t.Errorf("%s: stored %.80s, want %.80s", how, d.OCI, want)
				}
				_, v := validate(daysCatalog(), d, how == "create")
				if fields := fieldsOf(v.err()); (len(fields) == 2) != c.refused || !c.refused && v.err() != nil {
					t.Errorf("%s: %v, refused want %v", how, v.err(), c.refused)
				}
			}
		})
	}
}

func TestFormatMemberNames(t *testing.T) {
	t.Run("R-REPO-004 a format's settings member is no reserved member", func(t *testing.T) {
		if IsReservedMember("npm") || !HasFormatMember("npm") {
			t.Fatal("npm must be the settings member of the npm format")
		}
	})
	t.Run("R-REPO-004 the other members of the document are reserved", func(t *testing.T) {
		for _, m := range []string{"key", "class", "format", "layout", "description", "local", "remote", "virtual", "storage", "hideExistence"} {
			if !IsReservedMember(m) {
				t.Errorf("%q is a member of the document and not reserved", m)
			}
		}
		if IsReservedMember("nuget") || !HasFormatMember("nuget") {
			t.Error("nuget must be the settings member of the NuGet format")
		}
	})
}
