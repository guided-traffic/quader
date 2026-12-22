package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/qname"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// lower is the name rule of a package format whose names compare
// case-insensitively.
type lower struct{}

func (lower) Normalize(name string) (string, bool) { return strings.ToLower(name), name != "" }

// testCatalog holds the generic format as it registers itself, and an npm-like
// format with package names to exercise the members that the generic format
// refuses.
func testCatalog() *catalog.Registry {
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "generic", Classes: []Class{Local}, Layout: "generic", ProtocolBasePath: "/files/{project}/{key}/",
		PatternSubject: SubjectPath, Unlistable: true,
	}})
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "pkgfmt", DisplayName: "Pkgfmt", Classes: []Class{Local, Remote, Virtual}, Layout: "pkgfmt",
		ProtocolBasePath: "/api/pkgfmt/{project}/{key}/", PatternSubject: SubjectName, PackageNames: true, PriorityMembers: true,
		PinsAndClaims: true, RefusedKeys: []string{"noarch", "linux-64"}, RefusedKeysReason: "its clients read it as a subdir",
	}, Names: lower{}})
	return r
}

func decodeValidate(t *testing.T, body string, create bool) (Document, *validation, error) {
	t.Helper()
	d, err := DecodeDocument([]byte(body))
	if err != nil {
		return Document{}, nil, err
	}
	_, v := validate(testCatalog(), &d, create)
	return d, v, v.err()
}

func fieldsOf(err error) map[string]string {
	out := map[string]string{}
	if e, ok := errs.As(err); ok {
		for _, f := range e.Fields {
			out[f.Pointer] = f.Rule()
		}
	}
	return out
}

func TestValidateKeys(t *testing.T) {
	for _, key := range []string{"Npm", "a", "-x", "a..b", "x.", "npm~cache", "a b", strings.Repeat("a", 65), ""} {
		t.Run("R-REPO-002 refuses "+key, func(t *testing.T) {
			_, _, err := decodeValidate(t, `{"key":`+quote(key)+`,"class":"local","format":"generic"}`, true)
			if got := fieldsOf(err)["/key"]; got != errs.ReasonKey.String() {
				t.Fatalf("code = %q (%v), want key", got, err)
			}
			if e, _ := errs.As(err); e.Status() != 422 || e.Code != errs.CodeValidation {
				t.Fatalf("status %d code %q, want 422 validation_failed", e.Status(), e.Code)
			}
		})
	}
	for _, key := range []string{"npm-local", "a1", "x.y_z-1", strings.Repeat("a", 64)} {
		t.Run("R-REPO-002 accepts "+key, func(t *testing.T) {
			if _, _, err := decodeValidate(t, `{"key":`+quote(key)+`,"class":"local","format":"generic"}`, true); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, key := range ReservedKeys() {
		t.Run("R-REPO-002 reserved name "+key, func(t *testing.T) {
			_, _, err := decodeValidate(t, `{"key":`+quote(key)+`,"class":"local","format":"generic"}`, true)
			if got := fieldsOf(err)["/key"]; got != errs.ReasonReserved.String() {
				t.Fatalf("code = %q, want reserved", got)
			}
		})
	}
	t.Run("R-REPO-002 an update does not look at the key", func(t *testing.T) {
		if _, _, err := decodeValidate(t, `{"key":"A","class":"local","format":"generic"}`, false); err != nil {
			t.Fatal(err)
		}
	})
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// R-REPO-002, Q-CONDA-18: a repository is not created with a key its format refuses (catalog.Facts.RefusedKeys), 422 reserved_name
// with the format's reason; the same key is valid for another format, and a valid key for the format.
func TestR_REPO_002_AKeyItsFormatRefusesIsNotCreated(t *testing.T) {
	_, _, err := decodeValidate(t, `{"key":"linux-64","class":"local","format":"pkgfmt"}`, true)
	e, _ := errs.As(err)
	if fieldsOf(err)["/key"] != errs.ReasonReserved.String() || e.Status() != 422 || !strings.Contains(e.Fields[0].Detail, "its clients read it as a subdir") {
		t.Fatalf("a refused key: %v %+v", err, e)
	}
	for _, body := range []string{
		`{"key":"conda-local","class":"local","format":"pkgfmt"}`,
		`{"key":"linux-64","class":"local","format":"generic"}`,
	} {
		if _, _, err := decodeValidate(t, body, true); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
	}
}

func TestValidateClassAndFormat(t *testing.T) {
	t.Run("R-REPO-001 a create with class federated is not one of the classes", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"federated","format":"generic"}`, true)
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeValidation || fieldsOf(err)["/class"] != errs.FieldNotOneOf.String() || e.Status() != 422 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-REPO-003 an unknown format is refused as unknown", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"cobol"}`, true)
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeValidation || fieldsOf(err)["/format"] != errs.ReasonUnknown.String() || e.Status() != 422 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-REPO-003 R-GENERIC-001 the generic format supports the local class only", func(t *testing.T) {
		for _, class := range []string{"remote", "virtual"} {
			_, _, err := decodeValidate(t, `{"key":"x1","class":"`+class+`","format":"generic"}`, true)
			if got := fieldsOf(err)["/class"]; got != errs.ReasonUnsupportedClass.String() {
				t.Fatalf("%s: code %q, err %v", class, got, err)
			}
		}
		if _, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic"}`, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-REPO-008 all violations come in one pass", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"A","class":"local","format":"cobol","includePatterns":["a//b"]}`, true)
		e, _ := errs.As(err)
		if e == nil || e.Code != errs.CodeValidation || len(e.Fields) != 2 {
			t.Fatalf("err = %#v", e)
		}
		got := fieldsOf(err)
		if got["/key"] != errs.ReasonKey.String() || got["/format"] != errs.ReasonUnknown.String() {
			t.Fatalf("fields = %v", got)
		}
	})
	t.Run("R-REPO-006 R-GENERIC-003 layout is the format's and nothing else", func(t *testing.T) {
		d, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","layout":"generic"}`, true)
		if err != nil || d.Layout != "generic" {
			t.Fatalf("layout %q, err %v", d.Layout, err)
		}
		_, _, err = decodeValidate(t, `{"key":"x1","class":"local","format":"generic","layout":"maven-2"}`, true)
		if got := fieldsOf(err)["/layout"]; got != errs.FieldNotOneOf.String() {
			t.Fatalf("code %q, err %v", got, err)
		}
		d, _, _ = decodeValidate(t, `{"key":"x1","class":"local","format":"generic"}`, true)
		if d.Layout != "generic" {
			t.Fatalf("an omitted layout reads back as the format's, got %q", d.Layout)
		}
	})
}

func TestDocumentMembers(t *testing.T) {
	t.Run("R-REPO-008 an unknown member is 400 malformed_request", func(t *testing.T) {
		_, err := DecodeDocument([]byte(`{"key":"x1","class":"local","format":"generic","excludePattern":["a"]}`))
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeInvalid || e.Status() != 400 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-GENERIC-012 the generic member is the format's settings member", func(t *testing.T) {
		d, err := DecodeDocument([]byte(`{"key":"x1","class":"local","format":"generic","generic":{"moduleLayout":"maven"}}`))
		if err != nil || string(d.Generic) != `{"moduleLayout":"maven"}` {
			t.Fatalf("member = %s, err = %v", d.Generic, err)
		}
	})
	t.Run("R-REPO-008 malformed JSON, wrong types, duplicates and trailing data are 400 malformed_request", func(t *testing.T) {
		for name, body := range map[string]string{
			"syntax":           `{"key":`,
			"empty":            ``,
			"not an object":    `[]`,
			"wrong type":       `{"key":"x1","disabled":"yes"}`,
			"duplicate":        `{"key":"x1","key":"x2"}`,
			"nested duplicate": `{"key":"x1","local":{"autoClaim":true,"autoClaim":false}}`,
			"trailing":         `{"key":"x1"} {}`,
		} {
			_, err := DecodeDocument([]byte(body))
			if e, _ := errs.As(err); e == nil || e.Code != errs.CodeInvalid || e.Status() != 400 {
				t.Errorf("%s: err = %v", name, err)
			}
		}
	})
	t.Run("R-REPO-004 defaults are filled and read back", func(t *testing.T) {
		d, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic"}`, true)
		if err != nil {
			t.Fatal(err)
		}
		cfg, _ := d.marshalConfig()
		want := `{"description":"","adminNotes":"","includePatterns":[],"excludePatterns":[],"disabled":false,"hideExistence":"inherit"}`
		if string(cfg) != want {
			t.Fatalf("config = %s\nwant     %s", cfg, want)
		}
	})
	t.Run("R-REPO-004 limits and enums", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","description":"`+strings.Repeat("d", 2001)+
			`","adminNotes":"`+strings.Repeat("n", 8001)+`","hideExistence":"maybe"}`, true)
		got := fieldsOf(err)
		if got["/description"] != errs.FieldOutOfRange.String() || got["/adminNotes"] != errs.FieldOutOfRange.String() || got["/hideExistence"] != errs.FieldNotOneOf.String() {
			t.Fatalf("fields = %v", got)
		}
		if _, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","description":"`+strings.Repeat("d", 2000)+`"}`, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-REPO-005 pattern limits and syntax are refused at the list or the pattern", func(t *testing.T) {
		many := make([]string, MaxPatterns+1)
		for i := range many {
			many[i] = "a"
		}
		list, _ := json.Marshal(many)
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","includePatterns":`+string(list)+`}`, true)
		if fieldsOf(err)["/includePatterns"] != errs.FieldOutOfRange.String() {
			t.Fatalf("err = %v", err)
		}
		_, _, err = decodeValidate(t, `{"key":"x1","class":"local","format":"generic","excludePatterns":["ok","a**b"]}`, true)
		if fieldsOf(err)["/excludePatterns/1"] != errs.ReasonPattern.String() {
			t.Fatalf("err = %v", err)
		}
		if _, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","includePatterns":["releases/**"],"excludePatterns":["**/*.pdb"]}`, true); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-REPO-004 a class section that does not match the class is not_applicable", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","virtual":{"members":[]},"remote":{"url":"https://example.org/"}}`, true)
		got := fieldsOf(err)
		if got["/virtual"] != errs.ReasonNotForKind.String() || got["/remote"] != errs.ReasonNotForKind.String() {
			t.Fatalf("fields = %v", got)
		}
	})
}

func TestGenericSettings(t *testing.T) {
	na := map[string]string{
		"priority member":   `"priorityMember":true`,
		"package ownership": `"local":{"packageOwnership":"enforce"}`,
		"ownership domain":  `"local":{"ownershipDomain":"team"}`,
		"auto claim":        `"local":{"autoClaim":true}`,
	}
	pointers := map[string]string{
		"priority member": "/priorityMember", "package ownership": "/local/packageOwnership",
		"ownership domain": "/local/ownershipDomain", "auto claim": "/local/autoClaim",
	}
	for name, member := range na {
		t.Run("R-GENERIC-008 "+name+" is not applicable to a generic repository", func(t *testing.T) {
			_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic",`+member+`}`, true)
			if got := fieldsOf(err)[pointers[name]]; got != errs.ReasonNotForKind.String() {
				t.Fatalf("code %q, err %v", got, err)
			}
		})
	}
	t.Run("R-STOR-038 local.caps is no member of the document: a cleanup rule bounds versions, no repository cap", func(t *testing.T) {
		if _, err := DecodeDocument([]byte(`{"key":"x1","class":"local","format":"npm","local":{"caps":{"maxTagsPerImage":3}}}`)); err == nil {
			t.Fatal("a document with local.caps was read")
		}
	})
	t.Run("R-GENERIC-008 the shared members apply", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","description":"d","adminNotes":"n",
			"disabled":true,"hideExistence":"false","storage":{"maxUploadSize":10},
			"includePatterns":["a/**"],"excludePatterns":["b/**"]}`, true)
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R-GENERIC-008 storage must be an object", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","storage":"big"}`, true)
		if fieldsOf(err)["/storage"] == "" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("R-STOR-004 maxUploadSize must be a non-negative integer", func(t *testing.T) {
		for limit, ok := range map[string]bool{
			`0`: true, `1048576`: true, `1e9`: false, `1.5`: false, `-1`: false, `"10"`: false, `null`: false, `9223372036854775808`: false,
		} {
			_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"generic","storage":{"maxUploadSize":`+limit+`}}`, true)
			if got := fieldsOf(err)["/storage/maxUploadSize"] == ""; got != ok {
				t.Errorf("maxUploadSize %s: accepted = %v, want %v (err %v)", limit, got, ok, err)
			}
		}
	})
	t.Run("R-REPO-004 a format with package names takes the members the generic format refuses", func(t *testing.T) {
		_, _, err := decodeValidate(t, `{"key":"x1","class":"local","format":"pkgfmt","priorityMember":true,
			"local":{"packageOwnership":"enforce","autoClaim":true}}`, true)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = decodeValidate(t, `{"key":"x1","class":"local","format":"pkgfmt","local":{"packageOwnership":"sometimes"}}`, true)
		if fieldsOf(err)["/local/packageOwnership"] != errs.FieldNotOneOf.String() {
			t.Fatalf("err = %v", err)
		}
		_, _, err = decodeValidate(t, `{"key":"x1","class":"remote","format":"pkgfmt","local":{"packageOwnership":"off"}}`, true)
		if fieldsOf(err)["/local"] != errs.ReasonNotForKind.String() {
			t.Fatalf("err = %v", err)
		}
	})
}

// TestR_GENERIC_018_OnlyAnUnlistableFormatIsUnlisted: a format that declares its clients read no listing (catalog.Facts.Unlistable)
// takes unlisted, which reads back and reaches the consumer view; any other format refuses it with 422 not_applicable and a sentence
// that says why, and false is no member on any format.
func TestR_GENERIC_018_OnlyAnUnlistableFormatIsUnlisted(t *testing.T) {
	d, _, err := decodeValidate(t, `{"key":"files","class":"local","format":"generic","unlisted":true}`, true)
	if err != nil || !d.Unlisted {
		t.Fatalf("generic: %v, unlisted %v", err, d.Unlisted)
	}
	if v := d.ConsumerView("/files/{project}/{key}/", qname.Repo{Project: "it", Key: "files"}); !v.Unlisted {
		t.Fatal("the consumer view does not say that the repository is unlisted")
	}
	raw, _ := json.Marshal(d)
	if !strings.Contains(string(raw), `"unlisted":true`) {
		t.Fatalf("the document reads back without it: %s", raw)
	}
	_, _, err = decodeValidate(t, `{"key":"x1","class":"local","format":"pkgfmt","unlisted":true}`, true)
	e, _ := errs.As(err)
	if fieldsOf(err)["/unlisted"] != errs.ReasonNotForKind.String() || e == nil || !strings.Contains(e.Fields[0].Detail, "read the repository's listings") {
		t.Fatalf("pkgfmt: %v", err)
	}
	d, _, err = decodeValidate(t, `{"key":"x1","class":"local","format":"pkgfmt","unlisted":false}`, true)
	raw, _ = json.Marshal(d)
	if err != nil || strings.Contains(string(raw), "unlisted") {
		t.Fatalf("false on pkgfmt: %v, %s", err, raw)
	}
}

func TestConsumerView(t *testing.T) {
	t.Run("R-REPO-010 the consumer view has identity, description, layout, visibility, the Bastions, addresses and the disabled flag only", func(t *testing.T) {
		d, _, err := decodeValidate(t, `{"key":"files","class":"local","format":"generic","description":"d","adminNotes":"secret note","includePatterns":["a/**"]}`, true)
		if err != nil {
			t.Fatal(err)
		}
		d.Visibility = Visibility{Artifacts: LevelInternal, Wiki: LevelPrivate} // a column of the row, set by the reader
		raw, _ := json.Marshal(d.ConsumerView("/files/{project}/{key}/", qname.Repo{Project: "it", Key: "files"}))
		want := `{"key":"files","project":"it","class":"local","format":"generic","description":"d","layout":"generic","visibility":{"artifacts":"internal","wiki":"private"},"bastions":[],"addresses":["/files/it/files/"],"disabled":false,"signatureGate":false,"unlisted":false}`
		if string(raw) != want {
			t.Fatalf("view = %s", raw)
		}
		if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "includePatterns") {
			t.Fatal("the consumer view leaks configuration")
		}
		if d.WithoutAdminNotes().AdminNotes != "" || d.AdminNotes == "" {
			t.Fatal("WithoutAdminNotes must clear the copy only")
		}
	})
	t.Run("R-SIG-074 the consumer view says that the signature gate is on, and names none of its anchors", func(t *testing.T) {
		d, _, err := decodeValidate(t, `{"key":"files","class":"local","format":"generic","signatures":{"onlyVerified":true,"anchors":["installation/release-key"]}}`, true)
		if err != nil {
			t.Fatal(err)
		}
		v := d.ConsumerView("/files/{project}/{key}/", qname.Repo{Project: "it", Key: "files"})
		raw, _ := json.Marshal(v)
		if !v.SignatureGate || strings.Contains(string(raw), "release-key") || strings.Contains(string(raw), "anchors") {
			t.Fatalf("view = %s, want signatureGate true and no anchor", raw)
		}
	})
	t.Run("R-REPO-010 the protocol address comes first and the raw file address after it, which the UI labels by order", func(t *testing.T) {
		d, _, err := decodeValidate(t, `{"key":"npm-local","class":"local","format":"generic"}`, true)
		if err != nil {
			t.Fatal(err)
		}
		v := d.ConsumerView("/api/npm/{project}/{key}/", qname.Repo{Project: "it", Key: "npm-local"})
		if got := strings.Join(v.Addresses, " "); got != "/api/npm/it/npm-local/ /files/it/npm-local/" {
			t.Fatalf("addresses = %s", got)
		}
	})
}
