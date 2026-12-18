package entry

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func read(doc string) (Entry, string, error) {
	e, err := Read([]byte(doc), untrusted.Limits{})
	var x *errs.Error
	if errors.As(err, &x) {
		if x.Code != errs.CodeComposerInvalidArchive {
			return e, "", err
		}
		return e, x.Detail, err
	}
	return e, "", err
}

// dropped names the members the entry does not keep and Read therefore does not check (Q-COMPOSER-15, Q-COMPOSER-33).
func dropped(msg string) bool {
	for _, p := range []string{"source.", "dist.", "transport-options "} {
		if strings.HasPrefix(msg, p) {
			return true
		}
	}
	return false
}

// R-COMPOSER-010: Composer's loader tests decide what a local reads of composer.json: every config of successProvider is read; every
// error of errorProvider refuses the archive with Composer's words, but those of members the entry drops; every warning of
// warningProvider drops what it names, the config passed on being the test's.
func TestR_COMPOSER_010_ComposerJSONIsCheckedAsComposersLoaderChecksIt(t *testing.T) {
	for i, doc := range loaderSuccess {
		if _, _, err := read(doc); err != nil {
			t.Errorf("successProvider %d: %v", i, err)
		}
	}
	for i, c := range loaderErrors {
		_, detail, err := read(c.config)
		checked := 0
		for _, want := range c.errors {
			if dropped(want) {
				if strings.Contains(detail, want) {
					t.Errorf("errorProvider %d: %q is reported for a member the entry drops", i, want)
				}
				continue
			}
			checked++
			if !strings.Contains(detail, want) {
				t.Errorf("errorProvider %d: %s\n  want %q\n  got  %v", i, c.config, want, err)
			}
		}
		if checked == 0 && err != nil {
			t.Errorf("errorProvider %d: %s refused for a member the entry drops: %v", i, c.config, err)
		}
	}
	for i, c := range loaderWarnings {
		e, _, err := read(c.config)
		if err != nil {
			t.Errorf("warningProvider %d: %v", i, err)
			continue
		}
		if got := string(e.Members.AppendJSON(nil)); c.passed != "" && got != c.passed {
			t.Errorf("warningProvider %d: %s\n  got  %s\n  want %s", i, c.config, got, c.passed)
		}
	}
}

// R-COMPOSER-010: the entry is the loader's keys in composer.json's order without those Quader writes and those no repository may set
// (Q-COMPOSER-15); a member whose value is null is left out; version is read, not kept.
func TestR_COMPOSER_010_TheEntryKeepsTheLoadersKeys(t *testing.T) {
	doc := `{"$schema":"x","description":"d","name":"acme/hello","version":"v1.2","version_normalized":"1.2.0.0","type":"library",
	  "keywords":["k"],"homepage":null,"license":"MIT","time":"2026-12-18 10:00:00","published-time":"2026-12-18","abandoned":true,
	  "source":{"type":"git","url":"https://example.org/x.git","reference":"main"},"dist":{"type":"zip","url":"https://example.org/x.zip"},
	  "notification-url":"https://example.org/n","installation-source":"dist","transport-options":{},"default-branch":true,
	  "require":{"php":">=8.1","acme/lib":"^1.0 || ^2.0"},"require-dev":{"acme/test":"*"},"conflict":{"acme/old":"<1"},
	  "provide":{"psr/log-implementation":"1.0"},"replace":{"acme/hello-legacy":"self.version"},"suggest":{"ext-intl":"for dates"},
	  "autoload":{"psr-4":{"Acme\\Hello\\":"src/"}},"autoload-dev":{"psr-4":{"Acme\\Tests\\":"tests/"}},"include-path":["lib/"],
	  "bin":["bin/hello"],"extra":{"branch-alias":{"dev-main":"1.x-dev"}},"authors":[{"name":"A"}],"support":{"issues":"https://example.org/i"},
	  "funding":[{"type":"custom","url":"https://example.org/f"}],"archive":{"exclude":["/tests"]},"scripts":{"test":"phpunit"},
	  "config":{"sort-packages":true},"repositories":[],"minimum-stability":"stable","prefer-stable":true}`
	e, _, err := read(doc)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, m := range e.Members {
		keys = append(keys, m.Key)
	}
	want := "description name type keywords license time require require-dev conflict provide replace suggest autoload autoload-dev " +
		"include-path bin extra authors support funding archive scripts"
	if strings.Join(keys, " ") != want || e.Name != "acme/hello" || e.Version != "v1.2" {
		t.Errorf("%q %q\n%s\nwant %s", e.Name, e.Version, strings.Join(keys, " "), want)
	}
	if lic, _ := e.Members.Get("license"); string(lic) != `["MIT"]` {
		t.Errorf("license %s, want the list the loader leaves", lic)
	}
	if a, _ := e.Members.Get("autoload"); string(a) != `{"psr-4":{"Acme\\Hello\\":"src/"}}` {
		t.Errorf("autoload %s", a)
	}
	if e, _, err := read(`{"name":"acme/hello","version":7}`); err != nil || e.Version != "7" {
		t.Errorf("an integer version: %q %v", e.Version, err)
	}
	if e, _, err := read(`{"name":"acme/hello"}`); err != nil || e.Version != "" {
		t.Errorf("no version: %q %v", e.Version, err)
	}
	// A list loses an element as PHP's array does: the others keep their keys, and json_encode writes an object.
	if e, _, err := read(`{"name":"acme/hello","bin":["../x","bin/ok"],"keywords":["ok","not ok!"]}`); err == nil {
		t.Errorf("a bin with ..: %v", e)
	}
	if e, _, err := read(`{"name":"acme/hello","keywords":["not ok!","ok"]}`); err != nil {
		t.Error(err)
	} else if k, _ := e.Members.Get("keywords"); string(k) != `{"1":"ok"}` {
		t.Errorf("keywords %s", k)
	}
}

// R-COMPOSER-010: where Quader reads composer.json more strictly than Composer's loader (Q-COMPOSER-33), and the document's own bounds.
func TestR_COMPOSER_010_QuadersOwnChecks(t *testing.T) {
	for _, c := range []struct{ doc, want string }{
		{`{"name":"acme/hello","version":1.5}`, "version : should be a string, float given"},
		{`{"name":"acme/hello","version":true}`, "version : should be a string, bool given"},
		{`{"name":"acme/hello","version":"1.0.0.0.0"}`, `version : invalid value (1.0.0.0.0): Invalid version string "1.0.0.0.0"`},
		{`{"name":"acme/hello","require":{"Acme Lib":"^1"}}`, "require.Acme Lib : invalid key, package names must be strings containing only [A-Za-z0-9_./-]"},
		{`{"name":"acme/hello","require":{"acme/lib":"~>1"}}`, `require.acme/lib : invalid version constraint (Could not parse version constraint ~>1: Invalid operator "~>", you probably meant to use the "~" operator)`},
		{`{"name":"acme/hello","require":{"acme/hello":"*"}}`, "require.acme/hello : a package cannot set a require on itself"},
		{`{"name":"acme/hello","conflict":{"acme/x":"*"},"replace":{"acme/x":"*"}}`, "conflict.acme/x : you cannot conflict with a package that is also replaced"},
		{`{"name":"acme/hello","autoload-dev":"src"}`, "autoload-dev : should be an array, string given"},
		{`{"name":"acme/hello","archive":{"name":1}}`, "archive.name : should be a string, int given"},
		{`{"name":"acme/hello","archive":{"exclude":"x"}}`, "archive.exclude : should be an array, string given"},
		{`{"name":"acme/hello","time":"tomorrow"}`, "time : invalid value (tomorrow)"},
		{`{"name":"php"}`, "name : php is a platform package"},
		{`{"name":"Acme/HelloWorld"}`, "name : Acme/HelloWorld is invalid, it should not contain uppercase characters. We suggest using acme/hello-world instead"},
		{`{"name":"acme/` + strings.Repeat("a", 210) + `"}`, "is longer than 214 bytes"},
		{`{"version":"1.0"}`, "name : must be present"},
		{`{"name":"  "}`, "name : must be present"},
		{`{"name":"acme/hello","name":"acme/other"}`, `an object names the key "name" twice`},
		{`{"name":"acme/hello","extra":{"a":1,"a":2}}`, `an object names the key "a" twice`},
		{`["acme/hello"]`, "it is not a JSON object"},
		{`"acme/hello"`, "it is not a JSON object"},
		{`{"name":"acme/hello"} {}`, "the document holds data after its value"},
		{`{"name":"acme/hello"`, "the document is not valid JSON"},
		{"{\"name\":\"acme/hello\",\"description\":\"\xff\"}", "it is not UTF-8"},
		{`{"name":"acme/hello","extra":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}`, "nested deeper than 64 levels"},
	} {
		_, detail, err := read(c.doc)
		if !strings.Contains(detail, c.want) {
			t.Errorf("%.80s: %v,\nwant %s", c.doc, err, c.want)
		}
	}
	for _, s := range []string{"2026-12-18", "2026-12-18 10:00:00", "2026-12-18T10:00:00Z", "2026-12-18T10:00:00.123+01:00", "2026-12-18 10:00:00 UTC"} {
		if _, _, err := read(`{"name":"acme/hello","time":"` + s + `"}`); err != nil {
			t.Errorf("time %s: %v", s, err)
		}
	}
	// What Composer only warns about is dropped and the archive read: a link's upper case, an e-mail, a URL that is none.
	e, _, err := read(`{"name":"acme/hello","require":{"Acme/Lib":"^1"},"homepage":"ftp://x","support":{"email":"no","irc":"irc://x/y"},
		"authors":[{"email":"a@b"}],"type":"Not a type"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(e.Members.AppendJSON(nil)); got != `{"name":"acme/hello","require":{"Acme/Lib":"^1"},"support":{"irc":"irc://x/y"}}` {
		t.Errorf("warnings: %s", got)
	}
}

// R-COMPOSER-010: whatever composer.json holds, Read answers an entry or composer_invalid_archive and never panics; an entry it gives
// has a valid name and JSON members.
func FuzzR_COMPOSER_010_Read(f *testing.F) {
	f.Add(loaderSuccess[1])
	f.Add(`{"name":"acme/hello","bin":["../x"],"license":[1,"MIT"],"php-ext":{"os-families":[]},"type":"php-ext"}`)
	for _, c := range loaderErrors[:10] {
		f.Add(c.config)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		e, err := Read([]byte(doc), untrusted.Limits{})
		if err != nil {
			var x *errs.Error
			if !errors.As(err, &x) || x.Code != errs.CodeComposerInvalidArchive {
				t.Fatalf("%v", err)
			}
			return
		}
		if e.Name == "" || strings.ToLower(e.Name) != e.Name {
			t.Fatalf("name %q", e.Name)
		}
		if _, err := Read(e.Members.AppendJSON(nil), untrusted.Limits{}); err != nil && !strings.Contains(err.Error(), "twice") {
			t.Fatalf("the entry %s does not read again: %v", e.Members.AppendJSON(nil), err)
		}
	})
}
