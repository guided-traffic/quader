package version

import (
	"encoding/binary"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// SortKey is the stored sort key of a version (api-and-ui.md R-API-029, Q-API-429): bytes.Compare of the keys of two versions has the
// sign of Compare wherever Compare is not zero, and a string outside the grammar is versionkey.NotVersion. The encoding is the tokens in
// their order, each its class byte and its value, and the class of the end after the last, so that the end orders between a pre-release
// suffix and everything else as Compare orders it. A number after the first is one of two kinds: written with a leading zero it is a
// fraction compared by its text (1.01 < 1.1), else a number compared by its value, and every fraction orders before every number of the
// same place, since its text starts with the smallest digit.
func SortKey(s string) []byte {
	v, err := Parse(s)
	if err != nil {
		return versionkey.Of(nil, false, s)
	}
	var k []byte
	for _, t := range v.tokens {
		k = append(k, byte(t.class))
		switch t.class {
		case classNum:
			switch {
			case t.first:
				k = versionkey.Number(k, t.text)
			case t.text[0] == '0':
				k = versionkey.Text(append(k, 0), t.text)
			default:
				k = versionkey.Number(append(k, 1), t.text)
			}
		case classLetter, classHash:
			k = versionkey.Text(k, t.text)
		case classPre, classPost:
			has := byte(0)
			if t.hasNum {
				has = 1
			}
			k = binary.BigEndian.AppendUint64(append(k, t.rank, has), t.num)
		case classRev:
			k = binary.BigEndian.AppendUint64(k, t.num)
		}
	}
	return versionkey.Of(append(k, byte(classEnd)), true, s)
}
