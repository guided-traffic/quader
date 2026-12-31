// Package properties is the model of item properties (storage.md R-STOR-020, R-STOR-009): the rules of a key and a value, the
// namespaces Quader and the formats reserve, the JSON merge patch of the properties API, and the two ways a deploy carries
// properties, the header Quader-Properties (an RFC 8941 dictionary) and the matrix parameters of a /files/ address. It holds no
// state and reaches no store: the item store writes the rows (internal/items), the generic layer decides who may (internal/files),
// and the administrator's property sets are internal/properties/sets.
//
// A property is a key with a set of string values, on a file or a folder of a local or a remote repository; the repository root
// has no row and no properties. What a client writes is held to the same rules wherever it arrives, so the API, the header and the
// matrix parameters refuse the same keys and values.
package properties

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// The bounds of a key and a value (R-STOR-020), the CHECK constraints of item_properties (00002).
const (
	MaxKeyLength   = 255
	MaxValueLength = 2400
)

// QuaderPrefix is the namespace of the properties Quader maintains itself (R-STOR-020).
const QuaderPrefix = "quader."

// forbiddenInKey are the characters a key never holds: they separate a key from its values in the matrix parameters (`;` `=`
// `,`) and in the search's `property=key=value` (R-API-028), and `|` is kept free for a future list form.
const forbiddenInKey = "=,;|"

// Set is the properties of one item, or a part of them: each key with its values in a stable order, no value twice.
type Set map[string][]string

// Keys returns the keys in byte order.
func (s Set) Keys() []string {
	out := make([]string, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// add appends a value to a key unless it holds it.
func (s Set) add(key, value string) {
	if !slices.Contains(s[key], value) {
		s[key] = append(s[key], value)
	}
}

// CheckKey returns why a key cannot be a property key, "" for a valid one: 1 to 255 characters, no control character, none that is not
// displayed, no space at an end and none of `= , ; |` (R-STOR-020).
func CheckKey(k string) string {
	if why := CheckStoredKey(k); why != "" {
		return why
	}
	if strings.ContainsFunc(k, isInvisible) {
		return "contains a character that is not displayed"
	}
	if strings.HasPrefix(k, " ") || strings.HasSuffix(k, " ") {
		return "starts or ends with a space"
	}
	return ""
}

// CheckStoredKey is CheckKey for a key a read, a search or a removal names, which may be stored from before a key with a character that is not
// displayed, or with a space at an end, was refused: such a key is named as it stands (storage.md Q-STOR-872).
func CheckStoredKey(k string) string {
	switch {
	case k == "":
		return "is empty"
	case !utf8.ValidString(k):
		return "is not valid UTF-8"
	case utf8.RuneCountInString(k) > MaxKeyLength:
		return fmt.Sprintf("is longer than %d characters", MaxKeyLength)
	case strings.ContainsAny(k, forbiddenInKey):
		return "contains one of = , ; |"
	case strings.ContainsFunc(k, isControl):
		return "contains a control character"
	}
	return ""
}

// CheckValue returns why a string cannot be a property value, "" for a valid one: at most 2,400 characters and no control
// character but tab (R-STOR-020). The empty string is a value. A bidirectional control is admitted, dates and numbers of right-to-left
// locales hold them; the screens draw it as a mark (storage.md Q-STOR-80000).
func CheckValue(v string) string {
	switch {
	case !utf8.ValidString(v):
		return "is not valid UTF-8"
	case utf8.RuneCountInString(v) > MaxValueLength:
		return fmt.Sprintf("is longer than %d characters", MaxValueLength)
	case strings.ContainsFunc(v, func(r rune) bool { return r != '\t' && isControl(r) }):
		return "contains a control character other than tab"
	}
	return ""
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }

// brailleBlank is the Braille pattern without a dot: a symbol by its category, drawn as nothing.
const brailleBlank = '\u2800'

// isInvisible reports whether r is drawn as nothing, or as a blank that is not the plain space: a format character or a line or paragraph
// separator (Unicode Cf, Zl, Zp: the bidirectional controls, the zero-width characters, U+FEFF), every other character Unicode calls
// default-ignorable, a variation selector, the blank Braille pattern, and every space but U+0020. A key is an identifier, so the joiners
// are refused too (storage.md Q-STOR-872). The web's KEY_HIDDEN (property-rules.ts) names the same properties from the
// browser's tables; the server decides.
func isInvisible(r rune) bool {
	return unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) ||
		r == brailleBlank || (r != ' ' && unicode.Is(unicode.Zs, r))
}

// Reserved is the set of namespaces no client writes: `quader.` and the namespace of every registered format (its
// PropertyPrefix, R-STOR-020, FMT-008). A format writes its own facts there through its storage hook and replaces them on its next
// write of the item, so a client's key below it would be lost, and a client could forge a fact the format states.
type Reserved struct {
	// prefixes are the namespaces with the owner each names, sorted by prefix.
	prefixes []reservedPrefix
}

type reservedPrefix struct {
	prefix string
	owner  string // "Quader" or the format's ID
}

// NewReserved returns the reserved namespaces: `quader.` and, for each format, its prefix. formats maps a format's ID to its
// PropertyPrefix; a format without one reserves nothing.
func NewReserved(formats map[string]string) Reserved {
	r := Reserved{prefixes: []reservedPrefix{{prefix: QuaderPrefix, owner: "Quader"}}}
	for id, p := range formats {
		if p == "" || p == QuaderPrefix {
			continue
		}
		r.prefixes = append(r.prefixes, reservedPrefix{prefix: p, owner: id})
	}
	sort.Slice(r.prefixes, func(i, j int) bool { return r.prefixes[i].prefix < r.prefixes[j].prefix })
	return r
}

// Prefixes returns the reserved namespaces in byte order, each ending in a dot.
func (r Reserved) Prefixes() []string {
	if len(r.prefixes) == 0 {
		return []string{QuaderPrefix}
	}
	out := make([]string, len(r.prefixes))
	for i, p := range r.prefixes {
		out[i] = p.prefix
	}
	return out
}

// Owner reports who writes the namespace a key is below: "Quader" or a format's ID; ok is false for a key a client may write. The
// letter case does not count, so that no client's key reads like one of the namespace (storage.md Q-STOR-872).
func (r Reserved) Owner(key string) (prefix, owner string, ok bool) {
	ps := r.prefixes
	if len(ps) == 0 {
		ps = []reservedPrefix{{prefix: QuaderPrefix, owner: "Quader"}}
	}
	for _, p := range ps {
		if hasPrefixFold(key, p.prefix) {
			return p.prefix, p.owner, true
		}
	}
	return "", "", false
}

// writes reports whether Quader or a format wrote the key: its first bytes are a reserved namespace as it is spelled. A stored key in
// another letter case is a client's from before the case stopped counting, and only a client removes it.
func (r Reserved) writes(key string) bool {
	return slices.ContainsFunc(r.Prefixes(), func(p string) bool { return strings.HasPrefix(key, p) })
}

// hasPrefixFold reports whether s begins with prefix under Unicode's simple case folding. It compares as many characters as prefix
// has, not as many bytes: the Kelvin sign folds to a k and is three bytes.
func hasPrefixFold(s, prefix string) bool {
	end, n := 0, utf8.RuneCountInString(prefix)
	for ; n > 0 && end < len(s); n-- {
		_, size := utf8.DecodeRuneInString(s[end:])
		end += size
	}
	return n == 0 && strings.EqualFold(s[:end], prefix)
}

// Refusal is the 422 reserved_property of a key below a reserved namespace, naming the key, the namespace and who writes it.
func (r Reserved) Refusal(key string) error {
	prefix, owner, ok := r.Owner(key)
	if !ok {
		return nil
	}
	who := "Quader maintains"
	if owner != "Quader" {
		who = "the " + owner + " format writes"
	}
	return errs.E(errs.Unprocessable, errs.CodeReservedProperty,
		fmt.Sprintf("The property %q is below %s, the namespace %s; it is shown and never written by a client. Choose a key outside the reserved namespaces %s.",
			key, prefix, who, strings.Join(r.Prefixes(), ", ")),
		errs.WithExtension("key", key), errs.WithExtension("namespace", prefix))
}
