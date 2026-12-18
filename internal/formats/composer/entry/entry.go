// Package entry reads a local's entry from a package's composer.json (formats/composer.md R-COMPOSER-010, Q-COMPOSER-15, Q-COMPOSER-33):
// the checks of Composer 2.11.4's ValidatingArrayLoader (src/Composer/Package/Loader/ValidatingArrayLoader.php) on the members the
// entry keeps, its errors refusing the archive and its warnings dropping what they name, as Packagist reads a package; then the keys
// Composer's ArrayLoader reads, without those Quader writes and those no repository may set. A leaf: it imports errs, the Composer
// leaves names, semver and minify, internal/formats/untrusted and the standard library.
package entry

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/minify"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Entry is what a version of a local holds of its composer.json.
type Entry struct {
	// Name is composer.json's name as written.
	Name string
	// Version is composer.json's version, an integer written in decimal; "" where it names none.
	Version string
	// Members are the kept members in composer.json's order, each as JSON (Q-COMPOSER-15).
	Members minify.Entry
}

// kept are the keys of ArrayLoader that a local's entry carries as composer.json gives them (Q-COMPOSER-15): not version,
// version_normalized, dist, published-time and abandoned, which Quader writes, nor source, notification-url, installation-source,
// transport-options and default-branch, which no repository may set; time is Quader's only where composer.json has none.
func kept(key string) bool {
	switch key {
	case "name", "type", "target-dir", "extra", "bin", "license", "time", "require", "require-dev", "conflict", "provide", "replace",
		"suggest", "autoload", "autoload-dev", "include-path", "php-ext", "homepage", "keywords", "description", "authors", "support",
		"funding", "archive", "scripts":
		return true
	}
	return false
}

// maxErrors bounds the errors a refusal names.
const maxErrors = 20

// Read reads composer.json, at most archive.MaxComposerJSON bytes as the archive leaf gives it, within the JSON bounds of l. A
// document that is not UTF-8, not a JSON object or crosses a bound, and one with an error of Composer's loader, is 422
// composer_invalid_archive naming each member in Composer's words ("name : must be present", "require.foo/bar : invalid version
// constraint (…)"). A member whose value is null is left out: Composer's loader reads none.
func Read(data []byte, l untrusted.Limits) (Entry, error) {
	if !utf8.Valid(data) {
		return Entry{}, refused("it is not UTF-8")
	}
	if err := untrusted.CheckJSON(data, l); err != nil {
		return Entry{}, refusedBy(err)
	}
	doc, err := decode(data)
	if err != nil {
		return Entry{}, refusedBy(err)
	}
	if !doc.isArray() || !doc.arr.object {
		return Entry{}, refused("it is not a JSON object")
	}
	c := &checker{cfg: doc.arr}
	version := c.check()
	if len(c.errors) > 0 {
		msgs := c.errors
		if len(msgs) > maxErrors {
			msgs = append(msgs[:maxErrors:maxErrors], "…")
		}
		return Entry{}, errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive,
			"The archive's composer.json is refused: "+strings.Join(msgs, "; ")+".")
	}
	e := Entry{Name: c.cfg.get("name").text, Version: version}
	for _, k := range c.cfg.each() {
		if v := c.cfg.get(k); kept(k) && v.kind != kNull {
			e.Members = append(e.Members, minify.Member{Key: k, Value: v.encode(nil)})
		}
	}
	return e, nil
}

func refused(why string) error {
	return errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive, "The archive's composer.json is refused: "+why+".")
}

func refusedBy(err error) error {
	var e *errs.Error
	if errors.As(err, &e) && e.Detail != "" {
		return errs.E(errs.Unprocessable, errs.CodeComposerInvalidArchive,
			"The archive's composer.json is refused: "+strings.TrimSuffix(e.Detail, ".")+".", errs.WithCause(err))
	}
	return refused("it does not read")
}

// version is the check of composer.json's version: a string or an integer that normalizes (Q-COMPOSER-33: Composer also casts a
// float or a boolean to a string, which turns "1.10" into "1.1" and true into "1").
func (c *checker) version() string {
	v := c.cfg.get("version")
	if v == nil || v.kind == kNull {
		return ""
	}
	if v.kind != kString && v.kind != kInt {
		c.errorf("version : should be a string, %s given", v.typeName())
		return ""
	}
	if _, err := semver.Normalize(v.text); err != nil {
		var e *errs.Error
		errors.As(err, &e)
		c.errorf("version : invalid value (%s): %s", short(v.text), e.Detail)
		return ""
	}
	return v.text
}

func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
