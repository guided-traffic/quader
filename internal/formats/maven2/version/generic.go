package version

import (
	"cmp"
	"slices"
	"strings"
)

// The kinds of an item, valued as Maven Resolver's GenericVersion.Item values them: a pair of items of different kinds compares by these
// numbers. Resolver's KIND_INT (4) and KIND_BIGINT (5) are one kind here, a number kept as its digits without leading zeros: a number
// of fewer than ten digits is always smaller than one of ten or more, so the two kinds order as one.
type kind uint8

const (
	kindMin       kind = 0 // `min` as the last token: below every item of its run (a number item)
	kindQualifier kind = 2 // a known qualifier: alpha … sp
	kindString    kind = 3 // any other text, after every qualifier
	kindNumber    kind = 4 // digits
	kindMax       kind = 8 // `max` as the last token: above every item of its run (a number item)
)

// qualifier is the value of a known qualifier (Resolver's GenericQualifiers): below 0 a pre-release, 0 the release itself (the pad),
// above 0 a service pack.
func qualifier(text string) (int, bool) {
	switch text {
	case "alpha":
		return -5, true
	case "beta":
		return -4, true
	case "milestone":
		return -3, true
	case "rc", "cr":
		return -2, true
	case "snapshot":
		return -1, true
	case "ga", "final", "release":
		return 0, true
	case "sp":
		return 1, true
	}
	return 0, false
}

// item is one segment of a version.
type item struct {
	kind      kind
	digits    string // kindNumber: the digits without leading zeros, "0" for zero
	qualifier int    // kindQualifier
	text      string // kindString: lower case
}

// isNumber is Resolver's Item.isNumber: numbers, min and max are number items, qualifiers and strings are not.
func (it item) isNumber() bool {
	return it.kind == kindMin || it.kind == kindNumber || it.kind == kindMax
}

// padSign compares the item with the pad (0 among numbers, `ga` among qualifiers): Resolver's Item.compareTo(null).
func (it item) padSign() int {
	switch it.kind {
	case kindMin:
		return -1
	case kindNumber:
		if it.digits == "0" {
			return 0
		}
		return 1
	case kindQualifier:
		return cmp.Compare(it.qualifier, 0)
	}
	return 1 // kindString, kindMax
}

// compareItem is Resolver's Item.compareTo of two items: by kind, then by value.
func compareItem(a, b item) int {
	if a.kind != b.kind {
		return cmp.Compare(a.kind, b.kind)
	}
	switch a.kind {
	case kindNumber:
		return compareDigits(a.digits, b.digits)
	case kindQualifier:
		return cmp.Compare(a.qualifier, b.qualifier)
	case kindString:
		return strings.Compare(a.text, b.text)
	}
	return 0 // min and max
}

// compareDigits compares two numbers written without leading zeros.
func compareDigits(a, b string) int {
	if c := cmp.Compare(len(a), len(b)); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// parse splits a version into its items as Resolver's GenericVersion.Tokenizer does, and trims the padding.
func parse(v string) []item {
	if v == "" {
		v = "0"
	}
	var items []item
	for i := 0; i < len(v); {
		var t token
		t, i = next(v, i)
		items = append(items, t.item(i >= len(v)))
	}
	return trimPadding(items)
}

// token is one token of the tokenizer: its text and how it ended.
type token struct {
	text               string
	number             bool
	terminatedByNumber bool
}

// next reads the token at i and returns it with the index after it (Tokenizer.next): `.`, `-` and `_` and a change between digits and
// other characters end a token; an empty token is the number 0; leading zeros are dropped.
func next(v string, i int) (token, int) {
	state := -2 // -2 nothing read, -1 letters, 0 zeros so far, 1 a number
	start, end := i, len(v)
	terminated := false
	for ; i < len(v); i++ {
		c := v[i]
		if c == '.' || c == '-' || c == '_' {
			end = i
			i++
			break
		}
		if c >= '0' && c <= '9' {
			if state == -1 {
				end, terminated = i, true
				break
			}
			if state == 0 {
				start++
			}
			if state > 0 || c > '0' {
				state = 1
			} else {
				state = 0
			}
			continue
		}
		if state >= 0 {
			end = i
			break
		}
		state = -1
	}
	if end > start {
		return token{text: v[start:end], number: state >= 0, terminatedByNumber: terminated}, i
	}
	return token{text: "0", number: true}, i
}

// item is Tokenizer.toItem: a number, `min` or `max` as the last token, the short forms `a`, `b`, `m` directly before a number, a
// known qualifier, or a string.
func (t token) item(last bool) item {
	if t.number {
		return item{kind: kindNumber, digits: t.text}
	}
	if last {
		switch {
		case strings.EqualFold(t.text, "min"):
			return item{kind: kindMin}
		case strings.EqualFold(t.text, "max"):
			return item{kind: kindMax}
		}
	}
	text := t.text
	if t.terminatedByNumber && len(text) == 1 {
		switch text {
		case "a", "A":
			text = "alpha"
		case "b", "B":
			text = "beta"
		case "m", "M":
			text = "milestone"
		}
	}
	text = strings.ToLower(text)
	if q, ok := qualifier(text); ok {
		return item{kind: kindQualifier, qualifier: q}
	}
	return item{kind: kindString, text: text}
}

// trimPadding drops the pads at the end of each run of number items and of non-number items, but never the first item of a run
// unless it is the last of the version (GenericVersion.trimPadding, MRESOLVER-336): `1.0.0` is `1`, `1.0-ga-foo` is `1-ga-foo`.
func trimPadding(items []item) []item {
	number := 0 // 0 unset, 1 number, -1 not
	end := len(items) - 1
	for i := end; i > 0; i-- {
		it := items[i]
		if n := numberSign(it); n != number {
			end, number = i, n
		}
		if end == i && (i == len(items)-1 || items[i-1].isNumber() == it.isNumber()) && it.padSign() == 0 {
			items = slices.Delete(items, i, i+1)
			end--
		}
	}
	return items
}

func numberSign(it item) int {
	if it.isNumber() {
		return 1
	}
	return -1
}

// compareItems is GenericVersion.compareTo: item by item; where one version has a number item and the other a non-number item, the one
// that continues the run of the item before decides by its remaining items of that kind against the pad, and where one version ends,
// the other's remaining items against the pad decide.
func compareItems(a, b []item) int {
	number := true
	for i := 0; ; i++ {
		switch {
		case i >= len(a) && i >= len(b):
			return 0
		case i >= len(a):
			return -comparePadding(b, i, nil)
		case i >= len(b):
			return comparePadding(a, i, nil)
		}
		x, y := a[i], b[i]
		if x.isNumber() != y.isNumber() {
			if i == 0 {
				return compareItem(x, y)
			}
			if number == x.isNumber() {
				return comparePadding(a, i, &number)
			}
			return -comparePadding(b, i, &number)
		}
		if c := compareItem(x, y); c != 0 {
			return c
		}
		number = x.isNumber()
	}
}

// comparePadding compares items[index:] with the pad: the first item that is not the pad decides; with number set, items of the other
// kind are skipped.
func comparePadding(items []item, index int, number *bool) int {
	for _, it := range items[index:] {
		if number != nil && *number != it.isNumber() {
			continue
		}
		if c := it.padSign(); c != 0 {
			return c
		}
	}
	return 0
}
