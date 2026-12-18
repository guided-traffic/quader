package names

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

const ruleSentence = ` is invalid, it should have a vendor name, a forward slash, and a package name. The vendor and package name can be words ` +
	`separated by -, . or _. The complete name should match "^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]?|-{0,2})[a-z0-9]+)*$".`

// R-COMPOSER-003: the names of successProvider and errorProvider of tests/Composer/Test/Package/Loader/ValidatingArrayLoaderTest.php
// at Composer's tag 2.11.4, with the sentences that test expects after "name : ".
func TestR_COMPOSER_003_NamesFollowComposersRule(t *testing.T) {
	for _, name := range []string{"foo/bar", "foo/bar-baz", "foo/bar--baz", "foo/b-ar--ba-z", "npm-asset/angular--core", "a/b"} {
		if err := Valid(name); err != nil {
			t.Errorf("Valid(%q) = %v", name, err)
		}
	}
	for _, c := range []struct{ name, want string }{
		{"foo", "foo" + ruleSentence},
		{"foo/-bar-", "foo/-bar-" + ruleSentence},
		{"foo/-bar", "foo/-bar" + ruleSentence},
		{"fo--oo/bar", "fo--oo/bar" + ruleSentence},
		{"fo-oo/bar__baz", "fo-oo/bar__baz" + ruleSentence},
		{"fo-oo/bar_.baz", "fo-oo/bar_.baz" + ruleSentence},
		{"foo/bar---baz", "foo/bar---baz" + ruleSentence},
		{"foo/bar.json", "foo/bar.json is invalid, package names can not end in .json, consider renaming it or perhaps using a -json suffix instead."},
		{"com1/foo", "com1/foo is reserved, package and vendor names can not match any of: nul, con, prn, aux, com1, com2, com3, com4, com5, com6, com7, com8, com9, lpt1, lpt2, lpt3, lpt4, lpt5, lpt6, lpt7, lpt8, lpt9."},
		{"Foo/Bar", "Foo/Bar is invalid, it should not contain uppercase characters. We suggest using foo/bar instead."},
		// The spec's example (R-COMPOSER-003) and Quader's own: a reserved package part in any case, and names Go's (?i) would fold.
		{"Acme/HelloWorld", "Acme/HelloWorld is invalid, it should not contain uppercase characters. We suggest using acme/hello-world instead."},
		{"acme/LPT9", "acme/LPT9 is reserved, package and vendor names can not match any of: nul, con, prn, aux, com1, com2, com3, com4, com5, com6, com7, com8, com9, lpt1, lpt2, lpt3, lpt4, lpt5, lpt6, lpt7, lpt8, lpt9."},
		{"acme/ſhop", "acme/ſhop" + ruleSentence},
		{"acme/\u212Aey", "acme/\u212Aey" + ruleSentence},
		{"acme/hello\n", "acme/hello\n" + ruleSentence},
	} {
		err := Valid(c.name)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeComposerInvalidName || e.Detail != c.want {
			t.Errorf("Valid(%q) = %v,\nwant %s", c.name, err, c.want)
		}
	}
	// A link's sentence (warningProvider: "require.Foo/Baz is invalid, … Please use foo/baz instead.").
	if got := NamingError("Foo/Baz", true); got != "Foo/Baz is invalid, it should not contain uppercase characters. Please use foo/baz instead." {
		t.Errorf("link: %s", got)
	}
}

// R-COMPOSER-003: platform packages are named by Composer's rule and are no package a repository holds; the bound of 214 bytes.
func TestR_COMPOSER_003_PlatformPackagesAndTheBound(t *testing.T) {
	for _, n := range []string{
		"php", "PHP-64bit", "php-zts", "hhvm", "ext-mbstring", "ext-pdo_mysql", "lib-icu-uc", "composer",
		"composer-plugin-api", "composer-runtime-api",
	} {
		if !IsPlatformPackage(n) || NamingError(n, true) != "" {
			t.Errorf("%s is a platform package", n)
		}
		if code(Valid(n)) != errs.CodeComposerInvalidName {
			t.Errorf("Valid(%q) accepts a platform package", n)
		}
	}
	for _, n := range []string{"php-foo", "ext-", "ext-a--b", "composer-api", "phpx"} {
		if IsPlatformPackage(n) {
			t.Errorf("%s is no platform package", n)
		}
	}
	name := "acme/" + strings.Repeat("a", MaxBytes-5)
	if err := Valid(name); err != nil {
		t.Errorf("a name of %d bytes: %v", len(name), err)
	}
	if code(Valid(name+"a")) != errs.CodeComposerInvalidName {
		t.Errorf("a name of %d bytes is accepted", len(name)+1)
	}
}

// R-COMPOSER-003: whatever the name, Valid answers nil or composer_invalid_name, and a name it accepts is in lower case.
func FuzzR_COMPOSER_003_Valid(f *testing.F) {
	for _, s := range []string{"acme/hello", "Acme/HelloWorld", "ext-json", "a/b.json", "con/x", "a//b", "-a/b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		err := Valid(name)
		if err != nil && code(err) != errs.CodeComposerInvalidName {
			t.Fatalf("Valid(%q) = %v", name, err)
		}
		if err == nil && (asciiLower(name) != name || !strings.Contains(name, "/")) {
			t.Fatalf("Valid(%q) accepted", name)
		}
		_ = Suggest(name)
	})
}
