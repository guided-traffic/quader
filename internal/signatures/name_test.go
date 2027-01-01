package signatures

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"
)

// The attributes of the names below: a common name, an organization, a domain component, an e-mail address, and one without a word.
var (
	cn    = asn1.ObjectIdentifier{2, 5, 4, 3}
	o     = asn1.ObjectIdentifier{2, 5, 4, 10}
	dc    = asn1.ObjectIdentifier{0, 9, 2342, 19200300, 100, 1, 25}
	mail  = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}
	other = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 60, 2, 1, 3}
)

// named is the name a certificate with these attributes parses to, each attribute a part of its own, in their order.
func named(t *testing.T, attrs ...pkix.AttributeTypeAndValue) pkix.Name {
	t.Helper()
	var seq pkix.RDNSequence
	for _, a := range attrs {
		seq = append(seq, pkix.RelativeDistinguishedNameSET{a})
	}
	der, err := asn1.Marshal(seq)
	if err != nil {
		t.Fatal(err)
	}
	var read pkix.RDNSequence
	if _, err := asn1.Unmarshal(der, &read); err != nil {
		t.Fatal(err)
	}
	var n pkix.Name
	n.FillFromRDNSequence(&read)
	return n
}

func TestR_SIG_005_ADomainComponentAndAnEMailAddressAreNamedInWords(t *testing.T) {
	attr := func(id asn1.ObjectIdentifier, v any) pkix.AttributeTypeAndValue {
		return pkix.AttributeTypeAndValue{Type: id, Value: v}
	}
	jane := attr(cn, "jane")
	for _, c := range []struct {
		what, want string // want "" is the library's own text
		name       pkix.Name
	}{
		{"two domain components", "CN=jane,DC=example,DC=org", named(t, attr(dc, "org"), attr(dc, "example"), jane)},
		{"an e-mail address", "CN=jane,emailAddress=jane@example.org", named(t, attr(mail, "jane@example.org"), jane)},
		{
			"both, and an attribute the library has no word for",
			"CN=jane,DC=org,1.3.6.1.4.1.311.60.2.1.3=DE,emailAddress=jane@example.org",
			named(t, attr(mail, "jane@example.org"), attr(other, "DE"), attr(dc, "org"), jane),
		},
		{"a comma, a blank in front and an equals sign", `CN=jane,DC=\ a\,CN=root`, named(t, attr(dc, " a,CN=root"), jane)},
		{"a plus, a hash in front and a blank at the end", `DC=\#a\+b\ `, named(t, attr(dc, "#a+b "))},
		{"another script", "DC=münchen", named(t, attr(dc, "münchen"))},
		{"a control character", "", named(t, attr(dc, "a\nb"), jane)},
		{"a character that turns the direction of the text", "", named(t, attr(dc, "a\u202eb"), jane)},
		{"a value that is no text", "", named(t, attr(dc, 7), jane)},
		{"known attributes alone", "", named(t, attr(o, "Example GmbH"), attr(cn, "Jane, Example"))},
		{"no attribute", "", pkix.Name{}},
		{"a name made here", "", pkix.Name{CommonName: "jane", Organization: []string{"Example", "Other"}}},
	} {
		want := c.want
		if want == "" {
			want = c.name.String()
		}
		if got := NameText(c.name); got != want {
			t.Errorf("%s: %q, want %q", c.what, got, want)
		}
	}
}

func TestR_SIG_005_ANamesWordsReadAsNoOtherNames(t *testing.T) {
	type attrs = []pkix.AttributeTypeAndValue
	for _, pair := range [][2]attrs{
		{{{Type: dc, Value: "a,DC=b"}}, {{Type: dc, Value: "b"}, {Type: dc, Value: "a"}}},
		{{{Type: cn, Value: "a,DC=b"}}, {{Type: dc, Value: "b"}, {Type: cn, Value: "a"}}},
		{{{Type: dc, Value: "a"}}, {{Type: mail, Value: "a"}}},
		{{{Type: dc, Value: `a\`}, {Type: cn, Value: "b"}}, {{Type: dc, Value: `a\\`}, {Type: cn, Value: "b"}}},
		{{{Type: dc, Value: "a"}}, {{Type: dc, Value: "a\u200b"}}},
		{{{Type: dc, Value: "a"}}, {{Type: dc, Value: "a "}}},
	} {
		if a, b := NameText(named(t, pair[0]...)), NameText(named(t, pair[1]...)); a == b {
			t.Errorf("two names read %q", a)
		}
	}
}
