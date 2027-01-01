package signatures

import (
	"crypto/x509/pkix"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NameText is a certificate's name as a person reads it (R-SIG-005): what pkix.Name.String writes, in its order and with its escapes, with
// "DC=" and "emailAddress=" in place of their identifiers where the value is text that prints. It is for the eye alone: what is compared is
// the encoded name, and a signature's key ID "<issuer DN>|<serial>", which a block names (R-SIG-020), keeps the library's text.
func NameText(n pkix.Name) string {
	var seq pkix.RDNSequence
	if n.ExtraNames == nil { // a parsed name: the attributes the library has no field for stand before its fields, as in pkix.Name.String
		for _, a := range n.Names {
			if strings.HasPrefix(attributeText(a), a.Type.String()+"=") {
				seq = append(seq, pkix.RelativeDistinguishedNameSET{a})
			}
		}
	}
	seq = append(seq, n.ToRDNSequence()...)
	parts := make([]string, 0, len(seq))
	for _, rdn := range slices.Backward(seq) {
		if len(rdn) == 1 {
			parts = append(parts, wordText(rdn[0]))
			continue
		}
		parts = append(parts, pkix.RDNSequence{rdn}.String())
	}
	return strings.Join(parts, ",")
}

// attributeText is one attribute in the library's words.
func attributeText(a pkix.AttributeTypeAndValue) string {
	return pkix.RDNSequence{pkix.RelativeDistinguishedNameSET{a}}.String()
}

// wordText is attributeText with the attribute's word in place of its identifier, where it has one and its value prints.
func wordText(a pkix.AttributeTypeAndValue) string {
	text := attributeText(a)
	value, ok := a.Value.(string)
	if !ok || !prints(value) {
		return text
	}
	id := a.Type.String()
	switch id {
	case "0.9.2342.19200300.100.1.25": // a domain component (RFC 4519), as RubyGems' own tool names a signer
		return "DC" + strings.TrimPrefix(text, id)
	case "1.2.840.113549.1.9.1": // PKCS #9's e-mail address
		return "emailAddress" + strings.TrimPrefix(text, id)
	}
	return text
}

// prints reports whether every character of s shows: no control character and none that only steers the text around it.
func prints(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}
