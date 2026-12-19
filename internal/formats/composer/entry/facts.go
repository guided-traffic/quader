package entry

import "strings"

// What the screens, the dependencies and the runtime read of a version's stored entry (formats/composer.md R-COMPOSER-025,
// R-COMPOSER-026): a local's members as its upload kept them or a remote's entry as its upstream wrote it. The entry is read as it stands
// and never refused: a member of another type than Composer's schema gives is left out, so that an upstream's entry Quader serves is
// shown as far as it reads.

// Facts are the members of an entry the screens and the extractors read, each in the entry's order.
type Facts struct {
	// Name is the entry's name as written; a local's entry holds none (its row does).
	Name, Description, Type, Homepage string
	// Time is the release time as the entry writes it.
	Time string
	// Readme is the path of the README composer.json names, relative to the package's root; "" for none.
	Readme   string
	Keywords []string
	// Licenses are the SPDX identifiers or expressions of license, a string or a list.
	Licenses []string
	Authors  []Author
	// Support are the members of support (issues, source, docs, …) whose value is a string, in their order.
	Support []Pair
	// Require, RequireDev, Provide, Replace and Conflict are the links of their members: a package name and its constraint.
	Require, RequireDev, Provide, Replace, Conflict []Pair
	// Suggest are the suggested packages, each with why.
	Suggest []Pair
	// Reference is the dist's reference of a remote's entry, "" for none.
	Reference string
}

// Author is a member of authors.
type Author struct {
	Name, Email, Homepage, Role string
}

// Pair is a key and its text: a link's package and constraint, a suggestion's package and reason, a support channel and its address.
type Pair struct {
	Key, Value string
}

// ReadFacts reads the facts of an entry, a JSON object; an entry that does not read has none.
func ReadFacts(raw []byte) Facts {
	v, err := decode(raw)
	if err != nil || !v.isArray() || !v.arr.object {
		return Facts{}
	}
	a := v.arr
	f := Facts{
		Name: text(a, "name"), Description: text(a, "description"), Type: text(a, "type"), Homepage: text(a, "homepage"),
		Time: text(a, "time"), Readme: text(a, "readme"),
		Keywords: texts(a.get("keywords")), Licenses: texts(a.get("license")),
		Support: pairs(a.get("support")), Require: pairs(a.get("require")), RequireDev: pairs(a.get("require-dev")),
		Provide: pairs(a.get("provide")), Replace: pairs(a.get("replace")), Conflict: pairs(a.get("conflict")),
		Suggest: pairs(a.get("suggest")),
	}
	if d := a.get("dist"); d.isArray() {
		f.Reference = text(d.arr, "reference")
	}
	if as := a.get("authors"); as.isArray() {
		for _, k := range as.arr.each() {
			if x := as.arr.get(k); x.isArray() {
				au := Author{Name: text(x.arr, "name"), Email: text(x.arr, "email"), Homepage: text(x.arr, "homepage"), Role: text(x.arr, "role")}
				if au != (Author{}) {
					f.Authors = append(f.Authors, au)
				}
			}
		}
	}
	return f
}

// IsPlatform reports whether a link names a platform package (php, php-64bit, ext-…, lib-…, composer-plugin-api, hhvm): every name
// without a vendor, which no repository holds (Composer's PlatformRepository).
func IsPlatform(name string) bool { return !strings.Contains(name, "/") }

// text is a member's string, "" for one of another type.
func text(a *array, key string) string {
	if v := a.get(key); v.isString() {
		return v.text
	}
	return ""
}

// texts is a string, or the strings of a list, in order.
func texts(v *value) []string {
	switch {
	case v.isString() && v.text != "":
		return []string{v.text}
	case !v.isArray():
		return nil
	}
	var out []string
	for _, k := range v.arr.each() {
		if x := v.arr.get(k); x.isString() && x.text != "" {
			out = append(out, x.text)
		}
	}
	return out
}

// pairs are an object's members whose value is a string, in order.
func pairs(v *value) []Pair {
	if !v.isArray() || !v.arr.object {
		return nil
	}
	var out []Pair
	for _, k := range v.arr.each() {
		if x := v.arr.get(k); x.isString() && k != "" {
			out = append(out, Pair{Key: k, Value: x.text})
		}
	}
	return out
}
