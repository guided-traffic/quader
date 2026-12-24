package properties

import (
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func reserved() Reserved {
	return NewReserved(map[string]string{"npm": "npm.", "generic": "", "oci": "oci."})
}

func code(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

func TestR_STOR_020_KeysAndValues(t *testing.T) {
	for _, k := range []string{"stage", "build.number", "Qa Status", "ü", strings.Repeat("k", 255)} {
		if why := CheckKey(k); why != "" {
			t.Errorf("CheckKey(%q) = %q, want valid", k, why)
		}
	}
	for _, k := range []string{"", "a=b", "a,b", "a;b", "a|b", "a\nb", "a\x7fb", strings.Repeat("k", 256), "\xff"} {
		if CheckKey(k) == "" {
			t.Errorf("CheckKey(%q) is valid, want refused", k)
		}
	}
	// A key is read by people: a character that is not displayed, wherever it stands, makes two keys look alike.
	for _, k := range []string{"npm\u200b.x", "a\u200db", "a\u00adb", "\ufeffstage", "stage\u202e", "a\u2028b", "a\u2029b", "quader\u2060.x"} {
		if why := CheckKey(k); why != "contains a character that is not displayed" {
			t.Errorf("CheckKey(%q) = %q, want refused as not displayed", k, why)
		}
	}
	for _, v := range []string{"", "a\tb", "a=b,c;d|e", strings.Repeat("v", 2400)} {
		if why := CheckValue(v); why != "" {
			t.Errorf("CheckValue(%q) = %q, want valid", v, why)
		}
	}
	for _, v := range []string{"a\nb", "a\x00", strings.Repeat("v", 2401)} {
		if CheckValue(v) == "" {
			t.Errorf("CheckValue(%q) is valid, want refused", v)
		}
	}
}

func TestR_STOR_020_ReservedNamespacesComeFromTheFormats(t *testing.T) {
	r := reserved()
	if got, want := r.Prefixes(), []string{"npm.", "oci.", "quader."}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Prefixes = %v, want %v", got, want)
	}
	for k, owner := range map[string]string{"quader.x": "Quader", "npm.deprecated": "npm", "oci.tag": "oci"} {
		if _, got, ok := r.Owner(k); !ok || got != owner {
			t.Errorf("Owner(%q) = %q %v, want %q", k, got, ok, owner)
		}
	}
	// The letter case of a key opens no way into a namespace, the Kelvin sign for a k included.
	for k, want := range map[string]string{"Quader.x": "quader.", "NPM.x": "npm.", "quader.X": "quader.", "\u212aeep.x": "keep."} {
		if prefix, _, ok := NewReserved(map[string]string{"npm": "npm.", "keep": "keep."}).Owner(k); !ok || prefix != want {
			t.Errorf("Owner(%q) = %q %v, want below %q", k, prefix, ok, want)
		}
	}
	if err := r.Refusal("Npm.x"); code(err) != errs.CodeReservedProperty || !strings.Contains(err.Error(), `"Npm.x" is below npm.`) {
		t.Errorf("Refusal = %v", err)
	}
	for _, k := range []string{"npmx", "np", "npm", "build.name", "ü", "Qa Status", "my.npm.x", "Quaderx.y", "нpm.x"} {
		if prefix, _, ok := r.Owner(k); ok {
			t.Errorf("%q is a client's key, not one below %q", k, prefix)
		}
	}
	if err := r.Refusal("npm.x"); code(err) != errs.CodeReservedProperty || !strings.Contains(err.Error(), "npm format") {
		t.Errorf("Refusal = %v", err)
	}
	if _, _, ok := (Reserved{}).Owner("quader.y"); !ok {
		t.Error("the zero Reserved still reserves quader.")
	}
}

func TestR_STOR_020_MergePatch(t *testing.T) {
	ch, err := ParsePatch([]byte(`{"stage":"qa","targets":["linux","darwin","linux"],"obsolete":null,"empty":[]}`), reserved())
	if err != nil {
		t.Fatal(err)
	}
	if want := (Set{"stage": {"qa"}, "targets": {"linux", "darwin"}}); !reflect.DeepEqual(ch.Set, want) {
		t.Errorf("Set = %v, want %v", ch.Set, want)
	}
	if want := []string{"empty", "obsolete"}; !reflect.DeepEqual(ch.Remove, want) {
		t.Errorf("Remove = %v, want %v", ch.Remove, want)
	}
	for body, want := range map[string]string{
		`[]`:                     errs.CodeInvalid,
		`{"a":"1","a":"2"}`:      errs.CodeInvalid,
		`{"a":"1"} {}`:           errs.CodeInvalid,
		`{"a":1}`:                errs.CodeValidation,
		`{"a":["x",2]}`:          errs.CodeValidation,
		`{"a=b":"x"}`:            errs.CodeValidation,
		`{"a":"x\ny"}`:           errs.CodeValidation,
		`{"npm.deprecated":"x"}`: errs.CodeReservedProperty,
		`{"quader.x":null}`:      errs.CodeReservedProperty,
	} {
		if _, err := ParsePatch([]byte(body), reserved()); code(err) != want {
			t.Errorf("ParsePatch(%s) = %v, want %s", body, err, want)
		}
	}
	_, err = ParsePatch([]byte(`{"a/b~":1}`), reserved())
	if e, _ := errs.As(err); e == nil || len(e.Fields) != 1 || e.Fields[0].Pointer != "/a~1b~0" {
		t.Errorf("the pointer escapes the key: %+v", e)
	}
}

func TestR_API_026_KeysAreRepeatedNotCommaSeparated(t *testing.T) {
	got, err := ParseKeys([]string{"b", "a", "b"})
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("ParseKeys = %v %v", got, err)
	}
	if _, err := ParseKeys([]string{"a,b"}); code(err) != errs.CodeValidation {
		t.Errorf("a comma-separated list is refused: %v", err)
	}
}

func TestR_STOR_009_Header(t *testing.T) {
	got, err := ParseHeader([]string{`ci.run="8812", targets=("linux" "darwin")`, `build.number=17, name=%"caf%c3%a9", tok=abc`})
	if err != nil {
		t.Fatal(err)
	}
	want := Set{"ci.run": {"8812"}, "targets": {"linux", "darwin"}, "build.number": {"17"}, "name": {"café"}, "tok": {"abc"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseHeader = %v, want %v", got, want)
	}
	if got, err := ParseHeader(nil); got != nil || err != nil {
		t.Errorf("no header is no properties: %v %v", got, err)
	}
	if got, _ := ParseHeader([]string{`a="1", a="2"`}); !reflect.DeepEqual(got, Set{"a": {"2"}}) {
		t.Errorf("the last value of a key wins: %v", got)
	}
	for _, bad := range []string{`a`, `A="x"`, `a="x";p=1`, `a=?1`, `a=:AA==:`, `a=("x";p)`, `a="x",`, `a="\q"`, `a=()`, `a="é"`, `a=%"%C3"`, `a="x" b="y"`} {
		if _, err := ParseHeader([]string{bad}); code(err) != errs.CodeInvalidHeader {
			t.Errorf("ParseHeader(%q) = %v, want invalid_header", bad, err)
		}
	}
}

func FuzzR_STOR_009_Header(f *testing.F) {
	for _, s := range []string{`ci.run="8812", targets=("linux" "darwin")`, `a=%"caf%c3%a9"`, `a=1.5, b=-3, c=tok/x`, `a=("x" "y" ), b="\""`, ``, `a`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		set, err := ParseHeader([]string{s})
		if err != nil {
			if code(err) != errs.CodeInvalidHeader {
				t.Fatalf("a refusal is invalid_header: %v", err)
			}
			return
		}
		for k, vs := range set {
			if CheckKey(k) != "" || len(vs) == 0 {
				t.Fatalf("an accepted key %q breaks the rules or has no value", k)
			}
			for _, v := range vs {
				if CheckValue(v) != "" {
					t.Fatalf("an accepted value %q breaks the rules", v)
				}
			}
		}
	})
}

func TestR_STOR_009_MatrixParameters(t *testing.T) {
	key, set, err := CutMatrix("maven-local;build.number=17;targets=linux,darwin;targets=win;v=a%2Cb%3Bc")
	if err != nil {
		t.Fatal(err)
	}
	if key != "maven-local" {
		t.Errorf("key = %q", key)
	}
	want := Set{"build.number": {"17"}, "targets": {"linux", "darwin", "win"}, "v": {"a,b;c"}}
	if !reflect.DeepEqual(set, want) {
		t.Errorf("set = %v, want %v", set, want)
	}
	if key, set, err := CutMatrix("generic-local"); key != "generic-local" || set != nil || err != nil {
		t.Errorf("no ; is no properties: %q %v %v", key, set, err)
	}
	for _, bad := range []string{"k;a", "k;;a=1", "k;a=1;", "k;=1", "k;a=%zz", "k;a%3Db=1"} {
		if _, _, err := CutMatrix(bad); code(err) != errs.CodeInvalid {
			t.Errorf("CutMatrix(%q) = %v, want malformed_request", bad, err)
		}
	}
	for _, c := range []struct {
		path string
		n    int
		want string
		set  Set
		bad  bool
	}{
		{"/files/web/generic-local;build.number=17/a/b.bin", 2, "/files/web/generic-local/a/b.bin", Set{"build.number": {"17"}}, false},
		{"/api/maven/web/maven-local;a=1/org/x.jar", 3, "/api/maven/web/maven-local/org/x.jar", Set{"a": {"1"}}, false},
		{"/api/maven/web/maven-local;a=1", 3, "/api/maven/web/maven-local", Set{"a": {"1"}}, false},
		{"/api/maven/web/maven-local;broken/org/x.jar", 3, "/api/maven/web/maven-local/org/x.jar", nil, true},
		{"/files/web/generic-local/a;b=c.txt", 2, "/files/web/generic-local/a;b=c.txt", nil, false},
		{"/files/web", 2, "/files/web", nil, false},
	} {
		got, set, err := CutPathMatrix(c.path, c.n)
		if got != c.want || !reflect.DeepEqual(set, c.set) || (err != nil) != c.bad {
			t.Errorf("CutPathMatrix(%q, %d) = %q %v %v, want %q %v bad %v", c.path, c.n, got, set, err, c.want, c.set, c.bad)
		}
	}
	if got := Merge(Set{"a": {"1"}}, Set{"a": {"2", "1"}, "b": {"x"}}); !reflect.DeepEqual(got, Set{"a": {"1", "2"}, "b": {"x"}}) {
		t.Errorf("Merge = %v", got)
	}
}
