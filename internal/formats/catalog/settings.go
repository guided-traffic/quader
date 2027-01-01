package catalog

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// The codes of a [SettingViolation]: the repository model answers SettingNotApplicable as the code of its 422 field error, and
// SettingInvalid by the field error its [SettingRule] names (R-REPO-008, R-API-009).
const (
	// SettingInvalid is a value the schema refuses: a wrong type, an unknown member,
	// a value outside an enum or a range.
	SettingInvalid = "invalid_value"
	// SettingNotApplicable is a member of the settings that the class of the
	// repository does not use (the schema's x-quader-classes).
	SettingNotApplicable = "not_applicable"
)

// The kinds of a [SettingRule].
const (
	RuleRequired      = "missing"        // a member the schema requires is missing (at the member's pointer)
	RuleOneOf         = "one_of"         // a value outside the schema's enum or const; Allowed lists them
	RuleRange         = "range"          // a number, a length or a count outside Min and Max, counted in Unit
	RuleDuplicate     = "unique"         // an entry a list of unique items holds twice
	RuleUnknownMember = "unknown_member" // a member the schema does not declare
	RuleNumber        = "number"         // a value that is no number where the schema takes one
	RuleURL           = "url"            // a value that is no URL where the schema's format asks for one
	RuleSyntax        = "syntax"         // a value outside the schema's pattern, format or type
)

// The units of a RuleRange.
const (
	UnitNumber     = "number"
	UnitCharacters = "characters"
	UnitEntries    = "entries"
)

// SettingRule is what a SettingInvalid finding refuses, in terms the repository model answers with the field error a screen words
// in its own language (R-API-009); the catalog is a leaf and builds no API error of its own.
type SettingRule struct {
	Kind     string
	Allowed  []string
	Min, Max *int64
	Unit     string
}

// SettingViolation is one finding of [Entry.ValidateSettings].
type SettingViolation struct {
	// Pointer is the JSON Pointer of the member inside the settings object ("" for the
	// object itself); the caller prefixes the name of the settings member.
	Pointer string
	Code    string
	Detail  string
	// Rule is what a finding of SettingInvalid refuses.
	Rule SettingRule
}

// settingsSchema is the compiled form of [Facts.SettingsSchema].
type settingsSchema struct {
	schema *jsonschema.Schema
	// classes holds the classes of the members that name some (x-quader-classes), by the
	// member's JSON Pointer inside the settings object ("/latestGuard", "/audit/providerURL");
	// a member that names none applies to every class its parent applies to.
	classes map[string][]Class
	// valueClasses holds the classes of the values of an enum that name some
	// (x-quader-enum-classes), by the member's pointer and the value as text: npm's audit
	// mode forward applies to remote and virtual repositories only.
	valueClasses map[string]map[string][]Class
}

// collectClasses reads x-quader-classes and x-quader-enum-classes of every member below
// the schema object decl, at any depth, into out, and refuses a member marked as a secret;
// pointer is decl's own pointer.
func collectClasses(id ID, decl map[string]any, pointer string, out *settingsSchema) error {
	props, _ := decl["properties"].(map[string]any)
	for name, p := range props {
		member, _ := p.(map[string]any)
		at := pointer + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
		// A format setting is stored as written and returned to every reader of the configuration, so a member marked as a secret
		// is refused: a credential belongs to the repository's sealed secrets (H-303).
		if member["writeOnly"] == true || member["format"] == "password" {
			return fmt.Errorf("%q: the settings member %q is marked as a secret; settings are stored and returned in clear, a secret is not a setting", id, at)
		}
		if list, ok := member["x-quader-classes"].([]any); ok {
			cs, err := classList(id, at, list)
			if err != nil {
				return err
			}
			out.classes[at] = cs
		}
		if byValue, ok := member["x-quader-enum-classes"].(map[string]any); ok {
			out.valueClasses[at] = map[string][]Class{}
			for value, v := range byValue {
				list, _ := v.([]any)
				cs, err := classList(id, at+" "+value, list)
				if err != nil {
					return err
				}
				out.valueClasses[at][value] = cs
			}
		}
		if err := collectClasses(id, member, at, out); err != nil {
			return err
		}
	}
	return nil
}

// classList is the classes of one annotation; a class that does not exist refuses the schema.
func classList(id ID, at string, list []any) ([]Class, error) {
	out := make([]Class, 0, len(list))
	for _, v := range list {
		c, _ := v.(string)
		if !Class(c).Valid() {
			return nil, fmt.Errorf("%q: the settings member %q applies to the class %q, which does not exist", id, at, c)
		}
		out = append(out, Class(c))
	}
	return out, nil
}

// compileSettings compiles the JSON Schema 2020-12 of a format's settings member
// (R-ARCH-008). The root must be an object that refuses members it does not list
// (additionalProperties false), because a settings document that silently drops a
// misspelt member leaves the operator believing it is in effect (R-REPO-008).
func compileSettings(id ID, raw []byte) (*settingsSchema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%q: the settings schema is no JSON: %w", id, err)
	}
	root, ok := doc.(map[string]any)
	if !ok || root["type"] != "object" || root["additionalProperties"] != false {
		return nil, fmt.Errorf(`%q: the settings schema must be an object schema with "additionalProperties": false`, id)
	}
	out := &settingsSchema{classes: map[string][]Class{}, valueClasses: map[string]map[string][]Class{}}
	if err := collectClasses(id, root, "", out); err != nil {
		return nil, err
	}
	url := "quader:formats/" + string(id) + "/settings.json"
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("%q: the settings schema is refused: %w", id, err)
	}
	if out.schema, err = c.Compile(url); err != nil {
		return nil, fmt.Errorf("%q: the settings schema does not compile: %w", id, err)
	}
	return out, nil
}

// HasSettings reports whether the format declares a settings schema.
func (e Entry) HasSettings() bool { return e.settings != nil }

// ValidateSettings checks the settings member of a repository document of the given
// class against the format's schema (R-ARCH-008, R-REPO-008): every violation is
// reported, not the first. A member whose schema names classes (x-quader-classes), at any
// depth, is not applicable to a repository of another class, and so is a value of an enum
// whose schema names classes for it (x-quader-enum-classes). A format without a settings
// schema takes no settings: any content is a violation. An empty member is valid.
func (e Entry) ValidateSettings(class Class, raw json.RawMessage) []SettingViolation {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil
	}
	if e.settings == nil {
		return []SettingViolation{{Code: SettingNotApplicable, Detail: fmt.Sprintf("the %s format has no settings", e.ID)}}
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return []SettingViolation{{Code: SettingInvalid, Detail: "must be a JSON object", Rule: SettingRule{Kind: RuleSyntax}}}
	}
	var out []SettingViolation
	if err := e.settings.schema.Validate(inst); err != nil {
		var verr *jsonschema.ValidationError
		if !errors.As(err, &verr) {
			return []SettingViolation{{Code: SettingInvalid, Detail: err.Error(), Rule: SettingRule{Kind: RuleSyntax}}}
		}
		for _, u := range verr.BasicOutput().Errors {
			if u.Error != nil {
				out = append(out, violationOf(u.InstanceLocation, u.Error))
			}
		}
	}
	return append(out, e.settings.notApplicable(class, inst, "")...)
}

// notApplicable reports the members of the instance value v at pointer, at any depth, that
// the class does not use, and the values of an enum it does not use; a member that is not
// applicable is reported once, not again for what it holds.
func (s *settingsSchema) notApplicable(class Class, v any, pointer string) []SettingViolation {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(obj))
	for name := range obj {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []SettingViolation
	for _, name := range names {
		at := pointer + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
		if cs, scoped := s.classes[at]; scoped && !hasClass(cs, class) {
			out = append(out, SettingViolation{
				Pointer: at, Code: SettingNotApplicable,
				Detail: "the setting applies to " + joinClasses(cs) + " repositories",
			})
			continue
		}
		if value, isText := obj[name].(string); isText {
			if cs, scoped := s.valueClasses[at][value]; scoped && !hasClass(cs, class) {
				out = append(out, SettingViolation{
					Pointer: at, Code: SettingNotApplicable,
					Detail: "the value " + value + " applies to " + joinClasses(cs) + " repositories",
				})
			}
		}
		out = append(out, s.notApplicable(class, obj[name], at)...)
	}
	return out
}

func hasClass(list []Class, c Class) bool {
	for _, k := range list {
		if k == c {
			return true
		}
	}
	return false
}

func joinClasses(list []Class) string {
	names := make([]string, len(list))
	for i, c := range list {
		names[i] = string(c)
	}
	return strings.Join(names, " and ")
}

// checkUpstreamEvidence refuses a [Facts.UpstreamEvidence] that names a member SettingsSchema does not declare at its top level, one
// twice, or any on a format without the class remote.
func checkUpstreamEvidence(f Facts) error {
	if len(f.UpstreamEvidence) == 0 {
		return nil
	}
	if !slices.Contains(f.Classes, Remote) {
		return fmt.Errorf("%q: UpstreamEvidence names settings a remote checks its upstream with, and the format has no class remote", f.ID)
	}
	var decl struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(f.SettingsSchema, &decl); err != nil {
		return fmt.Errorf("%q: UpstreamEvidence needs a settings schema: %w", f.ID, err)
	}
	for i, name := range f.UpstreamEvidence {
		if _, ok := decl.Properties[name]; !ok {
			return fmt.Errorf("%q: UpstreamEvidence names %q, which the settings schema does not declare", f.ID, name)
		}
		if slices.Contains(f.UpstreamEvidence[:i], name) {
			return fmt.Errorf("%q: UpstreamEvidence names %q twice", f.ID, name)
		}
	}
	return nil
}

// Scope is what a virtual repository serves of its remote members, by the members of [Facts.NameScope]: each list sorted and without
// repeats, the default of the schema where the repository sets none.
type Scope map[string][]string

// nameScopeDefaults are the defaults of [Facts.NameScope]. It refuses a member that SettingsSchema does not declare at its top level, for
// the class virtual, as a list of strings with a default, one twice, or any on a format without the class virtual.
func nameScopeDefaults(f Facts) (Scope, error) {
	if len(f.NameScope) == 0 {
		return nil, nil //nolint:nilnil // a format that declares none has no scope
	}
	if !slices.Contains(f.Classes, Virtual) {
		return nil, fmt.Errorf("%q: NameScope names settings of a virtual repository, and the format has no class virtual", f.ID)
	}
	type list struct {
		Type  string `json:"type"`
		Items struct {
			Type string `json:"type"`
		} `json:"items"`
		Classes []Class   `json:"x-quader-classes"`
		Default *[]string `json:"default"`
	}
	var decl struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(f.SettingsSchema, &decl); err != nil {
		return nil, fmt.Errorf("%q: NameScope needs a settings schema: %w", f.ID, err)
	}
	out := make(Scope, len(f.NameScope))
	for _, name := range f.NameScope {
		if _, twice := out[name]; twice {
			return nil, fmt.Errorf("%q: NameScope names %q twice", f.ID, name)
		}
		var p list
		switch err := json.Unmarshal([]byte(cmp.Or(string(decl.Properties[name]), "{}")), &p); {
		case err != nil, p.Type != "array", p.Items.Type != "string", p.Default == nil:
			return nil, fmt.Errorf("%q: NameScope names %q, which the settings schema does not declare as a list of strings with a default", f.ID, name)
		case len(p.Classes) > 0 && !slices.Contains(p.Classes, Virtual):
			return nil, fmt.Errorf("%q: NameScope names %q, which the settings schema does not declare for the class virtual", f.ID, name)
		}
		out[name] = listSet(*p.Default)
	}
	return out, nil
}

// listSet is a list sorted and without repeats, never nil.
func listSet(list []string) []string {
	out := append([]string{}, list...)
	slices.Sort(out)
	return slices.Compact(out)
}

// ScopeOf is the scope of a virtual repository with this value of the format's settings member, nil for a format without
// [Facts.NameScope]. A list that does not decode counts as absent: only a row written around the service has one.
func (e Entry) ScopeOf(member json.RawMessage) Scope {
	if e.scope == nil {
		return nil
	}
	m, _ := settingMembers(member)
	out := make(Scope, len(e.scope))
	for name, def := range e.scope {
		var list []string
		if json.Unmarshal([]byte(cmp.Or(string(m[name]), "null")), &list) != nil || list == nil {
			out[name] = def
			continue
		}
		out[name] = listSet(list)
	}
	return out
}

// Wider reports whether s serves something of a list that before does not.
func (s Scope) Wider(before Scope) bool {
	for name, list := range s {
		for _, v := range list {
			if !slices.Contains(before[name], v) {
				return true
			}
		}
	}
	return false
}

// String is one text per scope, "" for none.
func (s Scope) String() string {
	if len(s) == 0 {
		return ""
	}
	b, err := json.Marshal(map[string][]string(s))
	if err != nil {
		return "" // unreachable: lists of strings encode
	}
	return string(b)
}

// UpstreamEvidenceChanged reports whether a member of [Facts.UpstreamEvidence] differs between two values of the format's settings member
// (repositories-and-proxy.md R-REPO-011): a member set in one and absent from the other differs, two values that decode to the same JSON do
// not. A value that does not decode differs from every other.
func (e Entry) UpstreamEvidenceChanged(before, after json.RawMessage) bool {
	if len(e.UpstreamEvidence) == 0 {
		return false
	}
	b, okB := settingMembers(before)
	a, okA := settingMembers(after)
	if !okB || !okA {
		return true
	}
	for _, name := range e.UpstreamEvidence {
		if !jsonEqual(b[name], a[name]) {
			return true
		}
	}
	return false
}

// UpstreamEvidenceKey names the values of the format's [Facts.UpstreamEvidence] in a value of its settings member: "" for a format that
// declares none, else a digest that differs between two values exactly where UpstreamEvidenceChanged reports a change. What a remote read
// from its upstream and keeps beside its cache (the catalogue's pages and parsed documents) is kept under it, so that a change of a key
// is a miss there too (repositories-and-proxy.md Q-REPO-720).
func (e Entry) UpstreamEvidenceKey(member json.RawMessage) string {
	if len(e.UpstreamEvidence) == 0 {
		return ""
	}
	h := sha256.New()
	m, ok := settingMembers(member)
	if !ok {
		h.Write([]byte("undecodable\x00"))
		h.Write(member)
	}
	for _, name := range e.UpstreamEvidence {
		v := canonicalJSON(m[name])
		fmt.Fprintf(h, "%s=%d:%s\x00", name, len(v), v)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// canonicalJSON is a JSON value re-encoded with its object members sorted; "" for an absent value or one that does not decode.
func canonicalJSON(raw json.RawMessage) string {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// settingMembers decodes the members of a settings value; an absent value has none.
func settingMembers(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	out := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return out, true
	}
	return out, json.Unmarshal(raw, &out) == nil
}

// jsonEqual compares two JSON values by what they decode to; an absent value equals only an absent one.
func jsonEqual(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	var va, vb any
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// violationOf is the finding of one error of the schema's validation at pointer: its rule from the error's kind, its detail the
// validator's English sentence.
func violationOf(pointer string, e *jsonschema.OutputError) SettingViolation {
	v := SettingViolation{Pointer: pointer, Code: SettingInvalid, Detail: e.String(), Rule: SettingRule{Kind: RuleSyntax}}
	switch k := e.Kind.(type) {
	case *kind.Required:
		if len(k.Missing) > 0 {
			v.Pointer = pointer + "/" + escapeMember(k.Missing[0])
		}
		v.Rule = SettingRule{Kind: RuleRequired}
	case *kind.AdditionalProperties:
		if len(k.Properties) > 0 {
			v.Pointer = pointer + "/" + escapeMember(k.Properties[0])
		}
		v.Rule = SettingRule{Kind: RuleUnknownMember}
	case *kind.Enum:
		v.Rule = SettingRule{Kind: RuleOneOf, Allowed: textsOf(k.Want...)}
	case *kind.Const:
		v.Rule = SettingRule{Kind: RuleOneOf, Allowed: textsOf(k.Want)}
	case *kind.MinLength:
		v.Rule = rangeRule(int64(k.Want), -1, UnitCharacters)
	case *kind.MaxLength:
		v.Rule = rangeRule(-1, int64(k.Want), UnitCharacters)
	case *kind.MinItems:
		v.Rule = rangeRule(int64(k.Want), -1, UnitEntries)
	case *kind.MaxItems:
		v.Rule = rangeRule(-1, int64(k.Want), UnitEntries)
	case *kind.Minimum:
		if k.Want.IsInt() && k.Want.Num().IsInt64() {
			v.Rule = rangeRule(k.Want.Num().Int64(), -1, UnitNumber)
		}
	case *kind.Maximum:
		if k.Want.IsInt() && k.Want.Num().IsInt64() {
			v.Rule = rangeRule(-1, k.Want.Num().Int64(), UnitNumber)
		}
	case *kind.UniqueItems:
		v.Pointer = pointer + "/" + strconv.Itoa(k.Duplicates[1])
		v.Rule = SettingRule{Kind: RuleDuplicate}
	case *kind.Type:
		if slices.Contains(k.Want, "integer") || slices.Contains(k.Want, "number") {
			v.Rule = SettingRule{Kind: RuleNumber}
		}
	case *kind.Format:
		if k.Want == "uri" || k.Want == "url" {
			v.Rule = SettingRule{Kind: RuleURL}
		}
	}
	return v
}

// rangeRule is a RuleRange with the bound lo or hi; -1 leaves a bound out.
func rangeRule(lo, hi int64, unit string) SettingRule {
	r := SettingRule{Kind: RuleRange, Unit: unit}
	if lo >= 0 {
		r.Min = &lo
	}
	if hi >= 0 {
		r.Max = &hi
	}
	return r
}

// textsOf is each value of an enum as the API names it: a string as it is, any other value as its JSON.
func textsOf(values ...any) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if s, ok := v.(string); ok {
			out = append(out, s)
			continue
		}
		b, _ := json.Marshal(v) //nolint:errcheck // a value the schema holds is JSON
		out = append(out, string(b))
	}
	return out
}

// escapeMember escapes a member's name for a JSON pointer (RFC 6901).
func escapeMember(name string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}
