package catalog

import (
	"strings"
	"testing"
)

const testSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "guard":    {"type": "boolean", "x-quader-classes": ["local"]},
    "strategy": {"type": "string", "enum": ["a", "b"], "x-quader-classes": ["virtual"]},
    "limit":    {"type": "integer", "minimum": 1},
    "audit": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "mode":     {"type": "string", "enum": ["local", "forward"], "x-quader-enum-classes": {"forward": ["remote", "virtual"]}},
        "provider": {"type": "string", "x-quader-classes": ["remote", "virtual"]}
      }
    }
  }
}`

func settingsEntry(t *testing.T, schema string) Entry {
	t.Helper()
	r := NewRegistry()
	e := valid("fmt")
	e.SettingsSchema = []byte(schema)
	r.Register(e)
	got, _ := r.Lookup("fmt")
	return got
}

func TestSettingsSchema(t *testing.T) {
	e := settingsEntry(t, testSchema)
	pointers := func(vs []SettingViolation) []string {
		var out []string
		for _, v := range vs {
			code := v.Code
			if code == SettingInvalid {
				code = v.Rule.Kind
			}
			out = append(out, v.Pointer+" "+code)
		}
		return out
	}

	t.Run("R-ARCH-008 a document that matches the schema has no violation", func(t *testing.T) {
		if vs := e.ValidateSettings(Local, []byte(`{"guard": true, "limit": 3}`)); len(vs) != 0 {
			t.Fatalf("violations: %v", vs)
		}
		if vs := e.ValidateSettings(Local, nil); len(vs) != 0 {
			t.Fatalf("an empty member has violations: %v", vs)
		}
		if vs := e.ValidateSettings(Local, []byte(`null`)); len(vs) != 0 {
			t.Fatalf("a null member has violations: %v", vs)
		}
	})
	t.Run("R-ARCH-008 R-REPO-008 every violation is reported with the pointer of its member", func(t *testing.T) {
		vs := e.ValidateSettings(Virtual, []byte(`{"strategy": "c", "limit": 0, "unknown": 1}`))
		got := strings.Join(pointers(vs), ", ")
		for _, want := range []string{"/strategy one_of", "/limit range", "/unknown unknown_member"} {
			if !strings.Contains(got, want) {
				t.Errorf("violations %q lack %q", got, want)
			}
		}
		for _, v := range vs {
			if v.Detail == "" {
				t.Errorf("a violation without a detail: %+v", v)
			}
		}
	})
	t.Run("R-ARCH-008 a wrong type is a violation at the member", func(t *testing.T) {
		vs := e.ValidateSettings(Local, []byte(`{"guard": "yes"}`))
		if got := strings.Join(pointers(vs), ", "); got != "/guard syntax" {
			t.Fatalf("violations: %q", got)
		}
	})
	t.Run("R-REPO-004 a member of another class is not applicable", func(t *testing.T) {
		vs := e.ValidateSettings(Remote, []byte(`{"guard": true, "strategy": "a", "limit": 2}`))
		if got := strings.Join(pointers(vs), ", "); got != "/guard not_applicable, /strategy not_applicable" {
			t.Fatalf("violations: %q", got)
		}
	})
	t.Run("R-REPO-004 a nested member and a value of an enum of another class are not applicable", func(t *testing.T) {
		vs := e.ValidateSettings(Local, []byte(`{"audit": {"mode": "forward", "provider": "https://a.example"}}`))
		if got := strings.Join(pointers(vs), ", "); got != "/audit/mode not_applicable, /audit/provider not_applicable" {
			t.Fatalf("violations: %q", got)
		}
		for _, v := range vs {
			if !strings.Contains(v.Detail, "remote and virtual") {
				t.Errorf("the detail does not name the classes: %+v", v)
			}
		}
		for _, class := range []Class{Remote, Virtual} {
			if vs := e.ValidateSettings(class, []byte(`{"audit": {"mode": "forward", "provider": "https://a.example"}}`)); len(vs) != 0 {
				t.Errorf("%s: violations %v", class, vs)
			}
		}
		if vs := e.ValidateSettings(Local, []byte(`{"audit": {"mode": "local"}}`)); len(vs) != 0 {
			t.Errorf("a value of every class is refused: %v", vs)
		}
	})
	t.Run("R-ARCH-008 content that is no object is refused", func(t *testing.T) {
		for _, raw := range []string{`[1]`, `"x"`, `{`} {
			if vs := e.ValidateSettings(Local, []byte(raw)); len(vs) == 0 {
				t.Errorf("%s was accepted", raw)
			}
		}
	})
	t.Run("R-ARCH-008 a format without a schema takes no settings", func(t *testing.T) {
		r := NewRegistry()
		r.Register(valid("plain"))
		plain, _ := r.Lookup("plain")
		if plain.HasSettings() {
			t.Fatal("HasSettings")
		}
		if vs := plain.ValidateSettings(Local, []byte(`{"a": 1}`)); len(vs) != 1 || vs[0].Code != SettingNotApplicable {
			t.Fatalf("violations: %v", vs)
		}
		if !e.HasSettings() {
			t.Fatal("a format with a schema reports none")
		}
	})
}

func TestSettingsSchemaRegistration(t *testing.T) {
	for name, schema := range map[string]string{
		"not json":                     `{`,
		"not an object schema":         `{"type": "string"}`,
		"unknown members allowed":      `{"type": "object", "properties": {}}`,
		"does not compile":             `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "nope"}}}`,
		"a class that is none":         `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "string", "x-quader-classes": ["cloud"]}}}`,
		"a nested class that is none":  `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "object", "properties": {"b": {"type": "string", "x-quader-classes": ["cloud"]}}}}}`,
		"a value's class that is none": `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "string", "enum": ["x"], "x-quader-enum-classes": {"x": ["cloud"]}}}}`,
		"additionalProperties yes":     `{"type": "object", "additionalProperties": true}`,
		"a write-only member":          `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "string", "writeOnly": true}}}`,
		"a nested password member":     `{"type": "object", "additionalProperties": false, "properties": {"a": {"type": "object", "properties": {"b": {"type": "string", "format": "password"}}}}}`,
	} {
		t.Run("R-ARCH-008 a settings schema that is "+name+" panics at registration", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Register accepted the schema")
				}
			}()
			e := valid("fmt")
			e.SettingsSchema = []byte(schema)
			NewRegistry().Register(e)
		})
	}
}

// TestR_REPO_011_UpstreamEvidenceNamesTopLevelSettingsOfARemote: a format declares as UpstreamEvidence only members of its settings schema,
// each once, and only with the class remote; a change of one of them, a member set or cleared, is a change, the same value written
// otherwise and a change of another member are none; the key the catalogue keeps its pages under differs exactly then.
func TestR_REPO_011_UpstreamEvidenceNamesTopLevelSettingsOfARemote(t *testing.T) {
	entry := func(classes []Class, evidence ...string) Entry {
		e := valid("fmt")
		e.Classes, e.SettingsSchema, e.UpstreamEvidence = classes, []byte(testSchema), evidence
		return e
	}
	for name, e := range map[string]Entry{
		"a member the schema lacks": entry([]Class{Local, Remote}, "key"),
		"a nested member":           entry([]Class{Local, Remote}, "mode"),
		"a member twice":            entry([]Class{Local, Remote}, "limit", "limit"),
		"no class remote":           entry([]Class{Local}, "limit"),
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Register accepted the declaration")
				}
			}()
			NewRegistry().Register(e)
		})
	}
	r := NewRegistry()
	r.Register(entry([]Class{Local, Remote}, "limit", "audit"))
	e, _ := r.Lookup("fmt")
	for _, c := range []struct {
		before, after string
		want          bool
	}{
		{`{"limit":1}`, `{"limit":2}`, true},
		{`{"limit":1}`, `{}`, true},
		{``, `{"audit":{"mode":"local"}}`, true},
		{`{"audit":{"mode":"local","provider":"x"}}`, `{"audit":{"provider":"x","mode":"local"}}`, false},
		{`{"limit":1}`, `{"limit":1,"guard":true}`, false},
		{``, `{}`, false},
	} {
		if got := e.UpstreamEvidenceChanged([]byte(c.before), []byte(c.after)); got != c.want {
			t.Errorf("%s → %s: %t, want %t", c.before, c.after, got, c.want)
		}
		if got := e.UpstreamEvidenceKey([]byte(c.before)) != e.UpstreamEvidenceKey([]byte(c.after)); got != c.want {
			t.Errorf("the keys of %s and %s differ: %t, want %t", c.before, c.after, got, c.want)
		}
	}
	other := valid("other")
	if other.UpstreamEvidenceChanged([]byte(`{"limit":1}`), []byte(`{"limit":2}`)) || other.UpstreamEvidenceKey([]byte(`{"limit":1}`)) != "" {
		t.Error("a format without UpstreamEvidence reports a change or names a key")
	}
}

// scopeSchema declares lists a virtual repository serves its remote members by, and what is none.
const scopeSchema = `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "suites":     {"type": "array", "default": [], "x-quader-classes": ["virtual"], "items": {"type": "string"}},
    "components": {"type": "array", "default": ["main"], "items": {"type": "string"}},
    "kept":       {"type": "array", "default": [], "x-quader-classes": ["remote"], "items": {"type": "string"}},
    "free":       {"type": "array", "x-quader-classes": ["virtual"], "items": {"type": "string"}},
    "sizes":      {"type": "array", "default": [], "x-quader-classes": ["virtual"], "items": {"type": "integer"}},
    "label":      {"type": "string", "default": "", "x-quader-classes": ["virtual"]}
  }
}`

// TestR_REPO_048_NameScopeNamesListsOfAVirtualRepository: a format declares as NameScope only lists of strings its settings schema gives a
// virtual repository, each once and with a default. The scope of a settings value has the defaults filled in and knows no order, and only an
// entry it has more is wider. Unit, no data.
func TestR_REPO_048_NameScopeNamesListsOfAVirtualRepository(t *testing.T) {
	entry := func(classes []Class, scope ...string) Entry {
		e := valid("fmt")
		e.Classes, e.SettingsSchema, e.NameScope = classes, []byte(scopeSchema), scope
		return e
	}
	all := []Class{Local, Remote, Virtual}
	noSchema := entry(all, "suites")
	noSchema.SettingsSchema = nil
	for name, e := range map[string]Entry{
		"a member the schema lacks":      entry(all, "archs"),
		"a list without a default":       entry(all, "free"),
		"a list of numbers":              entry(all, "sizes"),
		"a member that is no list":       entry(all, "label"),
		"a list of another class":        entry(all, "kept"),
		"a member twice":                 entry(all, "suites", "suites"),
		"a format without class virtual": entry([]Class{Local, Remote}, "components"),
		"no schema":                      noSchema,
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Register accepted the declaration")
				}
			}()
			NewRegistry().Register(e)
		})
	}
	r := NewRegistry()
	r.Register(entry(all, "suites", "components"))
	e, _ := r.Lookup("fmt")
	for _, c := range []struct {
		before, after string
		same, wider   bool
	}{
		{``, `{"suites":["a"]}`, false, true},
		{`{"suites":["a"]}`, `{"suites":["a","b"]}`, false, true},
		{`{"suites":["a"]}`, `{"suites":["b"]}`, false, true},
		{`{"suites":["a","b"]}`, `{"suites":["b"]}`, false, false},
		{`{"suites":["a","b"]}`, `{"suites":["b","a"]}`, true, false},
		{`{"suites":["a"]}`, `{"suites":["a"],"components":["main"]}`, true, false},
		{`{"suites":["a"]}`, `{"suites":["a"],"components":["contrib"]}`, false, true},
		{`{"suites":["a"]}`, `{"suites":["a"],"label":"x","kept":["y"]}`, true, false},
	} {
		before, after := e.ScopeOf([]byte(c.before)), e.ScopeOf([]byte(c.after))
		if got := before.String() == after.String(); got != c.same {
			t.Errorf("%s → %s: the same scope %t, want %t", c.before, c.after, got, c.same)
		}
		if got := after.Wider(before); got != c.wider {
			t.Errorf("%s → %s: wider %t, want %t", c.before, c.after, got, c.wider)
		}
	}
	if got := valid("other").ScopeOf([]byte(`{"suites":["a"]}`)); got != nil || got.String() != "" || got.Wider(nil) {
		t.Errorf("a format without NameScope has the scope %v", got)
	}
}
