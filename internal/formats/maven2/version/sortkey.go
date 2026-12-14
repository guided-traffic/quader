package version

import "github.com/guided-traffic/quader/internal/formats/versionkey"

// The encoding of an item's value: a kind byte in the order of compareItem, then the value. Self-delimiting, so the bytes after it
// compare aligned.
const (
	encMin       = 0x01
	encQualifier = 0x02 // then the qualifier's value plus qualifierBias, one byte
	encString    = 0x03 // then versionkey.Text
	encNumber    = 0x04 // then versionkey.Number
	encMax       = 0x05

	qualifierBias = 8
)

// The classes of a position after the first. At a position where two versions agreed so far, compareItems decides by the class:
// an item that continues the run of the item before (cont), an item that starts a new run (new), or the end of the version. A
// continuing item below the pad sorts before every new run and the end, one above it after them; among new runs and the end, a new run
// whose items fall below the pad sorts before the end, one above it after. A pad item takes the side of the first item after it that is
// not the pad, which always exists after the first position (trimPadding); two pads of one class are equal items, so it carries no
// value.
const (
	classContBelow    = 0x01 // then the item
	classContPadBelow = 0x02
	classNewBelow     = 0x03 // then the item
	classNewPadBelow  = 0x04
	classEnd          = 0x05
	classNewPadAbove  = 0x06
	classNewAbove     = 0x07 // then the item
	classContPadAbove = 0x08
	classContAbove    = 0x09 // then the item
)

// SortKey is the stored sort key of a version (api-and-ui.md R-API-029): its bytewise order is Compare's. A string Check refuses is
// versionkey.NotVersion and its bytes; a version is the encoding of its items and its text, so two versions Order makes equal sort by
// their text, as Compare sorts them.
func SortKey(v string) []byte {
	if Check(v) != nil {
		return versionkey.Of(nil, false, v)
	}
	items := parse(v)
	k := appendItem(make([]byte, 0, 4*len(items)+8), items[0])
	for i := 1; i < len(items); i++ {
		it := items[i]
		cont := it.isNumber() == items[i-1].isNumber()
		sign := it.padSign()
		pad := sign == 0
		if pad {
			sign = firstNonPad(items[i+1:])
		}
		k = append(k, class(cont, pad, sign > 0))
		if !pad {
			k = appendItem(k, it)
		}
	}
	return versionkey.Of(append(k, classEnd), true, v)
}

// class returns the class byte of an item at a position after the first.
func class(cont, pad, above bool) byte {
	switch {
	case cont && pad && above:
		return classContPadAbove
	case cont && pad:
		return classContPadBelow
	case cont && above:
		return classContAbove
	case cont:
		return classContBelow
	case pad && above:
		return classNewPadAbove
	case pad:
		return classNewPadBelow
	case above:
		return classNewAbove
	}
	return classNewBelow
}

// firstNonPad is the sign against the pad of the first item that is not the pad; +1 when there is none, which trimPadding rules out
// after the first position.
func firstNonPad(items []item) int {
	for _, it := range items {
		if s := it.padSign(); s != 0 {
			return s
		}
	}
	return 1
}

func appendItem(k []byte, it item) []byte {
	switch it.kind {
	case kindMin:
		return append(k, encMin)
	case kindQualifier:
		return append(k, encQualifier, byte(it.qualifier+qualifierBias)) //nolint:gosec // -5 to 1, biased into a byte
	case kindString:
		return versionkey.Text(append(k, encString), it.text)
	case kindNumber:
		return versionkey.Number(append(k, encNumber), it.digits)
	}
	return append(k, encMax)
}
