package entry

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/composer/names"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// checker is ValidatingArrayLoader::load over the members a local's entry keeps: errors are collected in Composer's words, a warning
// drops what it names and is not reported, as Packagist keeps a package that has warnings. Each PCRE pattern of the loader that ends in
// "$" without the D flag also matches before a final newline; the ports spell that "\n?$".
type checker struct {
	cfg    *array
	errors []string
}

func (c *checker) errorf(format string, a ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, a...))
}

var (
	reType      = regexp.MustCompile(`^[A-Za-z0-9-]+\n?$`)
	reKeyword   = regexp.MustCompile(`^[\p{N}\p{L} ._-]+\n?$`)
	reLinkChars = regexp.MustCompile(`^[A-Za-z0-9_./-]+\n?$`)
	reDotDot    = regexp.MustCompile(`(?:^|[\\/])\.\.(?:[\\/]|$)`)
	reUnsafeBin = regexp.MustCompile("[*$`\"&^|<>()%!;\\x00-\\x1f\\x7f]")
)

// linkTypes are BasePackage::$supportedLinkTypes in their order.
var linkTypes = [...]string{"require", "conflict", "provide", "replace", "require-dev"}

func (c *checker) check() string {
	if c.validateString("name", true) {
		if err := names.Valid(c.cfg.get("name").text); err != nil {
			c.errorf("name : %s", detailOf(err))
		}
	}
	version := c.version()
	c.validateRegex("type", reType)
	c.validateString("target-dir")
	c.validateArray("extra")
	c.bin()
	c.validateArray("scripts")
	c.validateString("description")
	c.validateURL("homepage")
	c.validateFlatArray("keywords", reKeyword)
	c.time()
	c.license()
	c.authors()
	c.support()
	c.funding()
	c.phpExt()
	for _, t := range linkTypes {
		c.links(t)
	}
	c.suggest()
	c.autoload()
	c.validateFlatArray("include-path", nil)
	c.branchAlias()
	c.loaderTypes()
	return version
}

func detailOf(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return strings.TrimSuffix(e.Detail, ".")
	}
	return err.Error()
}

// validateString is ValidatingArrayLoader::validateString: a value that is no string is an error; a blank one is dropped, or an error
// when the member is mandatory.
func (c *checker) validateString(prop string, mandatory ...bool) bool {
	v := c.cfg.get(prop)
	if v != nil && v.kind != kNull && v.kind != kString {
		c.errorf("%s : should be a string, %s given", prop, v.typeName())
		c.cfg.unset(prop)
		return false
	}
	if v == nil || v.kind == kNull || phpTrim(v.text) == "" {
		if len(mandatory) > 0 && mandatory[0] {
			c.errorf("%s : must be present", prop)
		}
		c.cfg.unset(prop)
		return false
	}
	return true
}

func (c *checker) validateRegex(prop string, re *regexp.Regexp) {
	if c.validateString(prop) && !re.MatchString(c.cfg.get(prop).text) {
		c.cfg.unset(prop) // a warning
	}
}

// validateArray is ValidatingArrayLoader::validateArray: a value that is no array is an error; an empty one is dropped.
func (c *checker) validateArray(prop string) bool {
	return validateArrayIn(c, c.cfg, prop, prop)
}

func validateArrayIn(c *checker, a *array, key, path string) bool {
	v := a.get(key)
	if v != nil && v.kind != kNull && v.kind != kArray {
		c.errorf("%s : should be an array, %s given", path, v.typeName())
		a.unset(key)
		return false
	}
	if v == nil || v.kind == kNull || v.arr.len() == 0 {
		a.unset(key)
		return false
	}
	return true
}

// validateFlatArray is ValidatingArrayLoader::validateFlatArray: each element a string or a number, else an error; with re, an element
// that does not match is dropped.
func (c *checker) validateFlatArray(prop string, re *regexp.Regexp) {
	if !c.validateArray(prop) {
		return
	}
	a := c.cfg.get(prop).arr
	for _, k := range a.each() {
		v := a.get(k)
		if v.kind != kString && v.kind != kInt && v.kind != kFloat {
			c.errorf("%s.%s : must be a string or int, %s given", prop, k, v.typeName())
			a.unset(k)
			continue
		}
		if re != nil && !re.MatchString(v.text) {
			a.unset(k) // a warning
		}
	}
}

func (c *checker) validateURL(prop string) {
	if c.validateString(prop) && !filterURL(c.cfg.get(prop).text, "http", "https") {
		c.cfg.unset(prop) // a warning
	}
}

// bin: a string or a flat array; a path with a ".." segment or a character the proxies cannot hold is an error (BinaryInstaller's
// UNSAFE_PROXY_CHARS).
func (c *checker) bin() {
	v := c.cfg.get("bin")
	if v == nil || v.kind == kNull {
		return
	}
	if v.kind == kString {
		if c.validateString("bin") {
			if why := binError(v.text); why != "" {
				c.errorf("bin : invalid value (%s), %s", v.text, why)
				c.cfg.unset("bin")
			}
		}
		return
	}
	c.validateFlatArray("bin", nil)
	if v = c.cfg.get("bin"); !v.isArray() {
		return
	}
	for _, k := range v.arr.each() {
		if b := v.arr.get(k); b.kind == kString {
			if why := binError(b.text); why != "" {
				c.errorf("bin.%s : invalid value (%s), %s", k, b.text, why)
				v.arr.unset(k)
			}
		}
	}
}

func binError(bin string) string {
	if reDotDot.MatchString(bin) {
		return `must not contain a ".." path component`
	}
	if reUnsafeBin.MatchString(bin) {
		return "must not contain any of the characters *$`\"&^|<>()%!; nor control characters"
	}
	return ""
}

// time must be a date and time. Composer reads it with PHP's DateTime, which also takes relative phrases ("tomorrow"); Quader reads
// the forms a package's time is written in (Q-COMPOSER-33).
func (c *checker) time() {
	if c.validateString("time") {
		if s := c.cfg.get("time").text; !isTime(s) {
			c.errorf("time : invalid value (%s): it is no date and time of the form 2026-12-18, 2026-12-18 10:00:00 or RFC 3339", short(s))
			c.cfg.unset("time")
		}
	}
}

// license: a string or an array; an element that is no string is dropped and the rest becomes a list, as the loader leaves it. The
// SPDX check only warns and drops nothing.
func (c *checker) license() {
	v := c.cfg.get("license")
	if v == nil || v.kind == kNull {
		return
	}
	switch v.kind {
	case kString:
		list := newArray(false)
		list.add("0", v)
		c.cfg.replace("license", &value{kind: kArray, arr: list})
	case kArray:
		list := newArray(false)
		for _, k := range v.arr.each() {
			if e := v.arr.get(k); e.kind == kString {
				list.add(fmt.Sprint(list.len()), e)
			}
		}
		v.arr = list
	default:
		c.cfg.unset("license")
	}
}

func (c *checker) authors() {
	if !c.validateArray("authors") {
		return
	}
	a := c.cfg.get("authors").arr
	for _, k := range a.each() {
		author := a.get(k)
		if !author.isArray() {
			c.errorf("authors.%s : should be an array, %s given", k, author.typeName())
			a.unset(k)
			continue
		}
		c.stringMembers(author.arr, "authors."+k, "homepage", "email", "name", "role")
		if h := author.arr.get("homepage"); h.isString() && !filterURL(h.text, "http", "https") {
			author.arr.unset("homepage")
		}
		if e := author.arr.get("email"); e.isString() && !isEmail(e.text) {
			author.arr.unset("email")
		}
		if author.arr.len() == 0 {
			a.unset(k)
		}
	}
	if a.len() == 0 {
		c.cfg.unset("authors")
	}
}

// stringMembers reports each of keys that a is given as something other than a string, and drops it.
func (c *checker) stringMembers(a *array, path string, keys ...string) {
	for _, k := range keys {
		if a.isset(k) && a.get(k).kind != kString {
			c.errorf("%s.%s : invalid value, must be a string", path, k)
			a.unset(k)
		}
	}
}

func (c *checker) support() {
	if !c.validateArray("support") {
		return
	}
	s := c.cfg.get("support").arr
	c.stringMembers(s, "support", "issues", "forum", "wiki", "source", "email", "irc", "docs", "rss", "chat", "security")
	if e := s.get("email"); e.isString() && !isEmail(e.text) {
		s.unset("email")
	}
	if irc := s.get("irc"); irc.isString() && !filterURL(irc.text, "irc", "ircs") {
		s.unset("irc")
	}
	for _, k := range []string{"issues", "forum", "wiki", "source", "docs", "chat", "security"} {
		if u := s.get(k); u.isString() && !filterURL(u.text, "http", "https") {
			s.unset(k)
		}
	}
	if s.len() == 0 {
		c.cfg.unset("support")
	}
}

func (c *checker) funding() {
	if !c.validateArray("funding") {
		return
	}
	f := c.cfg.get("funding").arr
	for _, k := range f.each() {
		opt := f.get(k)
		if !opt.isArray() {
			c.errorf("funding.%s : should be an array, %s given", k, opt.typeName())
			f.unset(k)
			continue
		}
		c.stringMembers(opt.arr, "funding."+k, "type", "url")
		if u := opt.arr.get("url"); u.isString() && !filterURL(u.text, "http", "https") {
			opt.arr.unset("url")
		}
		if opt.arr.len() == 0 {
			f.unset(k)
		}
	}
	if f.len() == 0 {
		c.cfg.unset("funding")
	}
}

// links checks one kind of link: no link to the package itself, a name of Composer's characters (Q-COMPOSER-33: also where Composer's
// name rule only warns), a constraint the semver leaf reads or "self.version", and no conflict with a package the package replaces.
func (c *checker) links(kind string) {
	if !c.validateArray(kind) {
		return
	}
	links := c.cfg.get(kind).arr
	name := ""
	if c.cfg.isset("name") && c.cfg.get("name").kind == kString {
		name = c.cfg.get("name").text
	}
	for _, pkg := range links.each() {
		if name != "" && strings.EqualFold(pkg, name) && isASCII(pkg) {
			c.errorf("%s.%s : a package cannot set a %s on itself", kind, pkg, kind)
			links.unset(pkg)
			continue
		}
		if !reLinkChars.MatchString(pkg) {
			c.errorf("%s.%s : invalid key, package names must be strings containing only [A-Za-z0-9_./-]", kind, pkg)
		}
		con := links.get(pkg)
		if con.kind != kString {
			c.errorf("%s.%s : invalid value, must be a string containing a version constraint", kind, pkg)
			links.unset(pkg)
			continue
		}
		if con.text != "self.version" {
			if _, err := semver.ParseConstraints(con.text); err != nil {
				c.errorf("%s.%s : invalid version constraint (%s)", kind, pkg, detailOf(err))
				links.unset(pkg)
				continue
			}
		}
		if kind == "conflict" && c.cfg.get("replace").isArray() && c.cfg.get("replace").arr.has(pkg) {
			c.errorf("%s.%s : you cannot conflict with a package that is also replaced, as replace already creates an implicit conflict rule",
				kind, pkg)
			links.unset(pkg)
		}
	}
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (c *checker) suggest() {
	if !c.validateArray("suggest") {
		return
	}
	s := c.cfg.get("suggest").arr
	for _, pkg := range s.each() {
		if s.get(pkg).kind != kString {
			c.errorf("suggest.%s : invalid value, must be a string describing why the package is suggested", pkg)
			s.unset(pkg)
		}
	}
}

var autoloadTypes = [...]string{"psr-0", "psr-4", "classmap", "files", "exclude-from-classmap"}

func (c *checker) autoload() {
	if c.validateArray("autoload") {
		a := c.cfg.get("autoload").arr
		for _, t := range a.each() {
			cfg := a.get(t)
			if !contains(autoloadTypes[:], t) {
				c.errorf("autoload : invalid value (%s), must be one of %s", t, strings.Join(autoloadTypes[:], ", "))
				a.unset(t)
			}
			if t == "psr-4" && cfg.isArray() {
				for _, ns := range cfg.arr.each() {
					if ns != "" && !strings.HasSuffix(ns, `\`) {
						c.errorf(`autoload.psr-4 : invalid value (%s), namespaces must end with a namespace separator, should be %s\\`, ns, ns)
					}
				}
			}
		}
	}
	if a := c.cfg.get("autoload"); a.isArray() && a.arr.isset("psr-4") && c.cfg.isset("target-dir") {
		c.errorf("target-dir : this can not be used together with the autoload.psr-4 setting, remove target-dir to upgrade to psr-4")
		a.arr.unset("psr-4")
	}
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// branchAlias checks extra.branch-alias: an array, each target a string ending in -dev that normalizes to a numeric branch and, where
// both are numeric, starts with its source's prefix; a target that fails is dropped.
func (c *checker) branchAlias() {
	extra := c.cfg.get("extra")
	if !extra.isArray() || !extra.arr.isset("branch-alias") {
		return
	}
	aliases := extra.arr.get("branch-alias")
	if !aliases.isArray() {
		c.errorf("extra.branch-alias : must be an array of versions => aliases")
		return
	}
	for _, src := range aliases.arr.each() {
		target := aliases.arr.get(src)
		if target.kind != kString || !strings.HasSuffix(target.text, "-dev") ||
			!strings.HasSuffix(semver.NormalizeBranch(strings.TrimSuffix(target.text, "-dev")), "-dev") {
			aliases.arr.unset(src)
			continue
		}
		sp, ok1 := semver.ParseNumericAliasPrefix(src)
		tp, ok2 := semver.ParseNumericAliasPrefix(target.text)
		if ok1 && ok2 && !strings.HasPrefix(strings.ToLower(tp), strings.ToLower(sp)) {
			aliases.arr.unset(src)
		}
	}
}

// loaderTypes refuses what ArrayLoader would fail on with a type error, which ValidatingArrayLoader does not check (Q-COMPOSER-33):
// autoload-dev that is no array, archive that is no array, archive.name that is no string, archive.exclude that is no array.
func (c *checker) loaderTypes() {
	if v := c.cfg.get("autoload-dev"); v != nil && v.kind != kNull && v.kind != kArray {
		c.errorf("autoload-dev : should be an array, %s given", v.typeName())
	}
	v := c.cfg.get("archive")
	if v == nil || v.kind == kNull {
		return
	}
	if v.kind != kArray {
		c.errorf("archive : should be an array, %s given", v.typeName())
		return
	}
	if n := v.arr.get("name"); !empty(n) && n.kind != kString {
		c.errorf("archive.name : should be a string, %s given", n.typeName())
	}
	if x := v.arr.get("exclude"); !empty(x) && x.kind != kArray {
		c.errorf("archive.exclude : should be an array, %s given", x.typeName())
	}
}

// empty is PHP's empty(): absent, null, false, 0, 0.0, "", "0" or an empty array.
func empty(v *value) bool {
	if v == nil {
		return true
	}
	switch v.kind {
	case kNull:
		return true
	case kBool:
		return !v.b
	case kInt, kFloat:
		return isZero(v.text)
	case kString:
		return v.text == "" || v.text == "0"
	}
	return v.arr.len() == 0
}

func isZero(num string) bool {
	mant, _, _ := strings.Cut(strings.ToLower(strings.TrimPrefix(num, "-")), "e")
	return strings.Trim(mant, "0.") == ""
}

// filterURL is ValidatingArrayLoader::filterUrl: "" passes; otherwise a scheme of the list, spelled as given, and a host.
func filterURL(s string, schemes ...string) bool {
	if s == "" {
		return true
	}
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok || !contains(schemes, scheme) || !strings.HasPrefix(rest, "//") {
		return false
	}
	host := strings.TrimPrefix(rest, "//")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	if i := strings.LastIndex(host, ":"); i >= 0 && !strings.HasSuffix(host, "]") {
		host = host[:i]
	}
	return host != ""
}

// isEmail stands in for PHP's FILTER_VALIDATE_EMAIL: one bare address of RFC 5322's form, a local part, "@" and a domain with a dot.
func isEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s && strings.Contains(s[strings.LastIndex(s, "@")+1:], ".")
}

func phpTrim(s string) string { return strings.Trim(s, " \t\n\r\x00\x0b") }

var reTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}(?:[T ][0-9]{2}:[0-9]{2}(?::[0-9]{2}(?:\.[0-9]{1,9})?)?)?` +
	`(?: ?(?:Z|UTC|[+-][0-9]{2}:?[0-9]{2}))?$`)

func isTime(s string) bool {
	if !reTime.MatchString(s) {
		return false
	}
	var y, m, d int
	if _, err := fmt.Sscanf(s[:10], "%4d-%2d-%2d", &y, &m, &d); err != nil {
		return false
	}
	return m >= 1 && m <= 12 && d >= 1 && d <= 31
}
