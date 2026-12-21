package pkgfile

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
)

// A DESCRIPTION's Encoding names how its bytes are text (tools:::.read_description of src/library/tools/R/utils.R): "UTF-8" and
// "latin1" are the portable names of Writing R Extensions, "latin2" the one older packages name besides (formats/cran.md Q-CRAN-17).
// Quader keeps every value as UTF-8 and refuses what it cannot convert (Q-CRAN-47):
//
//	Encoding            read as                               refused
//	(none)              UTF-8 (ASCII is the rule R CMD check  bytes that are not UTF-8
//	                    holds a DESCRIPTION without one to)
//	UTF-8, utf8         UTF-8                                 bytes that are not UTF-8
//	latin1, ISO-8859-1  Windows-1252, as R reads latin1 on    the five bytes it leaves undefined
//	                    Windows: 0x80 to 0x9F are characters
//	latin2, ISO-8859-2  ISO-8859-2                            0x80 to 0x9F, its C1 control characters
//	any other           —                                     the file
//
// The names are compared without regard to case. No value keeps a control character: the DCF reader refuses the C0 ones in the bytes,
// and the conversion refuses the C1 ones (U+0080 to U+009F, in UTF-8 as well) the renderer would refuse later (dcf.Record.Check).

// decoder returns the charmap of an encoding by a name that names it, compared without regard to case; nil is UTF-8, and ok is false for
// a name Quader does not read.
func decoder(name string) (cm *charmap.Charmap, ok bool) {
	switch strings.ToLower(name) {
	case "utf-8", "utf8":
		return nil, true
	case "latin1", "iso-8859-1":
		return charmap.Windows1252, true
	case "latin2", "iso-8859-2":
		return charmap.ISO8859_2, true
	}
	return nil, false
}

// decode returns rec with every value in UTF-8, and the Encoding as written. A refusal is an [*Error] of [RuleEncoding] that names the
// field.
func decode(rec dcf.Record) (dcf.Record, string, error) {
	enc, named := rec.Get("Encoding")
	var cm *charmap.Charmap
	if named {
		var ok bool
		if cm, ok = decoder(enc); !ok {
			return dcf.Record{}, "", &Error{Rule: RuleEncoding, Reason: fmt.Sprintf("the Encoding %q is not one Quader reads (UTF-8, latin1 or latin2)", cut(enc))}
		}
	}
	out := dcf.Record{Fields: make([]dcf.Field, len(rec.Fields))}
	for i, f := range rec.Fields {
		v, why := f.Value, ""
		if cm != nil {
			v, why = decodeCharmap(cm, enc, v)
		}
		if why == "" {
			why = textProblem(v)
		}
		if why != "" {
			if !named {
				why += "; a DESCRIPTION that is not UTF-8 names its Encoding"
			}
			return dcf.Record{}, "", &Error{Rule: RuleEncoding, Reason: fmt.Sprintf("field %s: %s", f.Name, why)}
		}
		out.Fields[i] = dcf.Field{Name: f.Name, Value: v}
	}
	return out, enc, nil
}

// decodeCharmap converts a single-byte encoding to UTF-8: every byte is one character, so a value never grows past three times its
// bytes, and ASCII passes as it is. A byte the encoding leaves undefined, or holds for a C1 control character, is refused: the charmap
// decodes both to U+FFFD.
func decodeCharmap(cm *charmap.Charmap, enc, s string) (string, string) {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return s, ""
	}
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		r := cm.DecodeByte(s[i])
		if r == utf8.RuneError {
			return "", fmt.Sprintf("the byte 0x%02X is no character in %s", s[i], enc)
		}
		b.WriteRune(r)
	}
	return b.String(), ""
}

// textProblem says why a converted value is not text, "" when it is: bytes that are not UTF-8, or a C1 control character.
func textProblem(v string) string {
	if !utf8.ValidString(v) {
		return "the value is not valid UTF-8"
	}
	for _, r := range v {
		if r >= 0x80 && r < 0xa0 {
			return fmt.Sprintf("the value holds the control character U+%04X", r)
		}
	}
	return ""
}
