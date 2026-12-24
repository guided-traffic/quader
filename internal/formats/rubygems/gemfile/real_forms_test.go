package gemfile

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Forms real gems have and gem build of today does not write, or not in every gem: gems below 4 KB built in the test.

// binary is s as Psych writes a string it holds as bytes.
func binary(s string) string { return `!binary "` + base64.StdEncoding.EncodeToString([]byte(s)) + `"` }

// sums is a checksums.yaml of data.tar.gz for the algorithms, each key as given and each digest !binary, as RubyGems 2 wrote it.
func sums(algoKeys ...string) string {
	d := newDigests()
	d.write(data)
	h, doc := d.hex(), "---\n"
	for i := 0; i < len(algoKeys); i += 2 {
		doc += algoKeys[i+1] + ":\n  data.tar.gz: !binary |-\n    " + base64.StdEncoding.EncodeToString([]byte(h[algoKeys[i]])) + "\n"
	}
	return doc
}

func TestR_GEMS_004_ABinaryKeyIsReadAsItsText(t *testing.T) {
	for name, doc := range map[string]string{
		"each algorithm": sums(SHA1, binary(SHA1), SHA512, binary(SHA512)),
		"one of two":     sums(SHA1, binary(SHA1), SHA512, SHA512),
		"YAML's own tag": sums(SHA256, `!!binary "U0hBMjU2"`),
	} {
		if g, err := read(t, sumGem(doc)(t)); err != nil || !g.Checksummed {
			t.Errorf("%s: checksummed %v, %v", name, g.Checksummed, err)
		}
	}
	g, err := read(t, gem(t, strings.Replace(minimal, "name:", binary("name")+":", 1)+"metadata:\n  "+binary("über")+": x\n"))
	if err != nil || g.Spec.Name != "acme" || g.Spec.MetadataValue("über") != "x" {
		t.Errorf("a member and a metadata key: %q, %v, %v", g.Spec.Name, g.Spec.Metadata, err)
	}

	for name, c := range map[string]struct {
		gem  func(*testing.T) []byte
		says string
	}{
		"an algorithm in both spellings":     {sumGem(sums(SHA1, SHA1, SHA1, binary(SHA1))), `names "SHA1" twice`},
		"a member in both spellings":         {yamlGem(minimal + binary("name") + ": other\n"), `names "name" twice`},
		"a metadata key in both spellings":   {yamlGem(minimal + "metadata:\n  a: x\n  " + binary("a") + ": y\n"), `names "a" twice`},
		"another algorithm":                  {sumGem(binary("MD5") + ":\n  data.tar.gz: x\n"), `the algorithm "MD5"`},
		"a key of broken base64":             {sumGem("!binary \"U0hB*\":\n  data.tar.gz: x\n"), "a key that is not a string"},
		"a merge key as bytes":               {yamlGem(minimal + binary("<<") + ":\n  name: other\n"), "a merge key"},
		"a merge key in quotes":              {yamlGem(minimal + "\"<<\":\n  name: other\n"), "a merge key"},
		"a merge key in quotes, in metadata": {yamlGem(minimal + "metadata:\n  \"<<\": {a: x}\n"), "a merge key"},
	} {
		if _, err := read(t, c.gem(t)); code(err) != errs.CodeRubyGemsInvalidGem || !strings.Contains(errString(err), c.says) {
			t.Errorf("%s: %v, want a refusal saying %q", name, err, c.says)
		}
	}
	_, err = read(t, sumGem(binary(SHA1)+":\n  data.tar.gz: "+strings.Repeat("0", 40)+"\n")(t))
	if !errors.Is(err, ErrChecksum) {
		t.Errorf("a wrong digest under a !binary name: %v, want ErrChecksum", err)
	}
}

func TestR_GEMS_004_ANilAddressKeepsItsPlace(t *testing.T) {
	a, c, empty := "a@example.com", "c@example.com", ""
	for doc, want := range map[string]struct {
		values []*string
		texts  []string
	}{
		"email:\n- \n- c@example.com\n":                {[]*string{nil, &c}, []string{c}},
		"email:\n- a@example.com\n- \n- c@example.com": {[]*string{&a, nil, &c}, []string{a, c}},
		"email:\n- \n":      {[]*string{nil}, []string{}},
		"email: ['', null]": {[]*string{&empty, nil}, []string{empty}},
	} {
		g, err := read(t, gem(t, minimal+doc))
		if e := g.Spec.Email; err != nil || !e.List || !slices.EqualFunc(e.Values, want.values, same) || !slices.Equal(e.Texts(), want.texts) {
			t.Errorf("%q: %d values, the texts %q, %v", doc, len(e.Values), e.Texts(), err)
		}
	}
	g, err := read(t, gem(t, minimal+"authors:\n- \n- A\nlicenses:\n- MIT\n- \n"))
	if err != nil || !slices.Equal(g.Spec.Authors, []string{"A"}) || !slices.Equal(g.Spec.Licenses, []string{"MIT"}) {
		t.Errorf("authors %q, licenses %q, %v", g.Spec.Authors, g.Spec.Licenses, err)
	}
	if _, err := read(t, gem(t, minimal+"cert_chain:\n- \n")); code(err) != errs.CodeRubyGemsInvalidGem || !strings.Contains(errString(err), "the cert_chain is not a string") {
		t.Errorf("a nil certificate: %v", err)
	}
}

// same reports whether a and b are both nil or the same text.
func same(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

func TestR_GEMS_004_AnEmptyPlatformIsRuby(t *testing.T) {
	g, err := read(t, gem(t, minimal+"platform: \"\"\n"))
	if err != nil || g.Spec.Platform != "ruby" || g.Spec.OriginalPlatform != "ruby" || g.FileName() != "acme-1.0.gem" {
		t.Errorf("%q, original %q, %s, %v", g.Spec.Platform, g.Spec.OriginalPlatform, g.FileName(), err)
	}
}

func TestR_GEMS_004_OneLineBreakMayEndAGem(t *testing.T) {
	whole := gem(t, minimal)
	readers := map[string]func([]byte) error{
		"Read": func(b []byte) error {
			g, err := read(t, b)
			if err == nil && g.Size != int64(len(b)) {
				t.Errorf("Read took %d of %d bytes", g.Size, len(b))
			}
			return err
		},
		"ReadSignatures": func(b []byte) error {
			_, err := ReadSignatures(context.Background(), bytes.NewReader(b), untrusted.Limits{})
			return err
		},
	}
	for name, read := range readers {
		if err := read(append(slices.Clone(whole), "\r\n"...)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, rest := range []string{"\n", "\r", "\r\n\r\n", "\r\n\x00", "\r\n" + string(whole)} {
			err := read(append(slices.Clone(whole), rest...))
			if code(err) != errs.CodeRubyGemsInvalidGem || !strings.Contains(errString(err), "data after its end") {
				t.Errorf("%s of a gem and %q: %v, want a refusal", name, rest[:min(len(rest), 4)], err)
			}
		}
	}
}
