package erlterm

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
)

// verdict is one line of testdata/hex_core.txt: whether hex_core 0.22.0 read a case's terms and its metadata.
type verdict struct{ terms, metadata bool }

func verdicts(t testing.TB) map[string]verdict {
	t.Helper()
	f, err := os.Open("testdata/hex_core.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string]verdict{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 {
			t.Fatalf("line %q", sc.Text())
		}
		out[fields[0]] = verdict{terms: fields[1] == "ok", metadata: fields[2] == "ok"}
	}
	return out
}

func read(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// R-HEX-005: every case reads as hex_core 0.22.0 reads it: the terms it read are the terms of this reader, compared through
// Erlang/OTP 29.2's term_to_binary/1 of them; what it refused is refused. The differences are this reader's own, by their
// prefix: strict- is past a bound or a form Hex never writes, lax- an atom the client's runtime does not know, read as text.
func TestR_HEX_005_TheTermsAreThoseHexCoreReads(t *testing.T) {
	all := verdicts(t)
	if len(all) < 30 {
		t.Fatalf("%d cases", len(all))
	}
	for name, v := range all {
		forms, err := Parse(read(t, "testdata/cases/"+name), DefaultLimits())
		switch {
		case strings.HasPrefix(name, "strict-"):
			if !v.terms || !errors.Is(err, ErrTooLarge) && !errors.Is(err, ErrUnsupported) {
				t.Errorf("%s: hex_core %v, here %v", name, v.terms, err)
			}
		case strings.HasPrefix(name, "lax-"):
			if v.terms || err != nil {
				t.Errorf("%s: hex_core %v, here %v", name, v.terms, err)
			}
		case !v.terms:
			if !errors.Is(err, ErrSyntax) {
				t.Errorf("%s: read %#v, %v", name, forms, err)
			}
		default:
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			got, err := etf.Encode(etf.List(forms))
			if want := read(t, "testdata/etf/"+name+".etf"); err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s: %x, %v; hex_core %x", name, got, err, want)
			}
		}
	}
}

// R-HEX-005: a file is in key-value form where hex_core reads it as metadata, but for the two cases it reads and this reader
// refuses: a key written twice (hex_core takes the last) and a key that is no binary (Hex writes every key as one).
func TestR_HEX_005_ReadConfigTakesKeyValueFormsAlone(t *testing.T) {
	stricter := map[string]bool{"kv-duplicate-key.config": true, "kv-atom-key.config": true}
	for name, v := range verdicts(t) {
		if !v.terms || strings.HasPrefix(name, "strict-") {
			continue
		}
		_, err := ReadConfig(read(t, "testdata/cases/"+name), DefaultLimits())
		switch {
		case stricter[name]:
			if !v.metadata || !errors.Is(err, ErrNotKeyValue) {
				t.Errorf("%s: hex_core %v, here %v", name, v.metadata, err)
			}
		case v.metadata != (err == nil):
			t.Errorf("%s: hex_core %v, here %v", name, v.metadata, err)
		case err != nil && !errors.Is(err, ErrNotKeyValue):
			t.Errorf("%s: %v", name, err)
		}
	}
}

func field(t *testing.T, m etf.Map, key string) etf.Term {
	t.Helper()
	v, ok := m.Get(key)
	if !ok {
		t.Fatalf("no %s", key)
	}
	return v
}

// R-HEX-005: hex.pm's jason 1.4.4 gives its name, version and its requirement in the older form, a list of property lists that
// each name their package.
func TestR_HEX_005_JasonsMetadataHasTheOlderRequirementForm(t *testing.T) {
	m, err := ReadConfig(read(t, "testdata/cases/jason-1.4.4.config"), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := m.Binary("name"); name != "jason" {
		t.Errorf("name %q", name)
	}
	if v, _ := m.Binary("version"); v != "1.4.4" {
		t.Errorf("version %q", v)
	}
	want := etf.List{etf.List{
		etf.Tuple{"name", "decimal"},
		etf.Tuple{"app", "decimal"},
		etf.Tuple{"optional", etf.Atom("true")},
		etf.Tuple{"requirement", "~> 1.0 or ~> 2.0"},
		etf.Tuple{"repository", "hexpm"},
	}}
	if got := field(t, m, "requirements"); !reflect.DeepEqual(got, want) {
		t.Errorf("requirements %#v", got)
	}
	if files, _ := field(t, m, "files").(etf.List); len(files) != 15 {
		t.Errorf("%d files", len(files))
	}
}

// R-HEX-005: what hex_tarball:create/2 of hex_core 0.22.0 writes, the call of mix hex.build: the newer requirement form
// {Name, PropertyList}, a UTF-8 binary with its escapes and a binary of bytes.
func TestR_HEX_005_HexCoresWriterHasTheNewerRequirementForm(t *testing.T) {
	m, err := ReadConfig(read(t, "testdata/cases/hex_core-create.config"), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := m.Binary("description"); d != "Grüße, \"quoted\", a tab\tand a backslash at the end\\" {
		t.Errorf("description %q", d)
	}
	reqs, _ := field(t, m, "requirements").(etf.List)
	want := etf.Tuple{"jason", etf.List{
		etf.Tuple{"app", "jason"},
		etf.Tuple{"optional", etf.Atom("false")},
		etf.Tuple{"repository", "hexpm"},
		etf.Tuple{"requirement", "~> 1.4"},
	}}
	if len(reqs) != 2 || !reflect.DeepEqual(reqs[1], want) {
		t.Errorf("requirements %#v", reqs)
	}
	want2 := etf.List{etf.Tuple{"bytes", "\x00\x01\xff"}, etf.Tuple{"count", int64(3)}}
	if got := field(t, m, "extra"); !reflect.DeepEqual(got, want2) {
		t.Errorf("extra %#v", got)
	}
}

// R-HEX-005: the bounds: a file past 128 KiB, a term nested past 32 levels, an atom past 255 characters, quoted or not.
func TestR_HEX_005_ParseRefusesPastItsBounds(t *testing.T) {
	lim := DefaultLimits()
	big := append([]byte(`{<<"a">>,<<"`), bytes.Repeat([]byte("x"), 128<<10)...)
	big = append(big, `">>}.`...)
	cases := map[string][]byte{
		"past 128 KiB":                       big,
		"nested past 32 levels":              read(t, "testdata/cases/strict-deep33.config"),
		"a quoted atom of 256 characters":    []byte("'" + strings.Repeat("a", 256) + "'."),
		"an unquoted atom of 256 characters": []byte(strings.Repeat("a", 256) + "."),
	}
	for name, data := range cases {
		forms, err := Parse(data, lim)
		if !errors.Is(err, ErrTooLarge) || errors.Is(err, ErrTooDeep) != (name == "nested past 32 levels") {
			t.Errorf("%s: %#v, %v", name, forms, err)
		}
	}
	if _, err := Parse([]byte(strings.Repeat("a", 255)+"."), lim); err != nil {
		t.Errorf("an atom of 255 characters: %v", err)
	}
	if forms, err := Parse([]byte("{-9223372036854775808, <<\"\"/utf8>>, \"\", #{}}."), lim); err != nil ||
		!reflect.DeepEqual(forms, []etf.Term{etf.Tuple{int64(-1 << 63), "", etf.List{}, etf.Map{}}}) {
		t.Errorf("%#v, %v", forms, err)
	}
	for _, bad := range []string{`<<"a"/utf8-big>>.`, `<<55296/utf8>>.`, `<<-1/utf8>>.`, `<<1/>>.`} {
		if _, err := Parse([]byte(bad), lim); err == nil {
			t.Errorf("%s read", bad)
		}
	}
}

// R-HEX-005: whatever the bytes, Parse returns terms or an error and never panics, and every term it returns encodes.
func FuzzR_HEX_005_Parse(f *testing.F) {
	for name := range verdicts(f) {
		f.Add(read(f, "testdata/cases/"+name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		forms, err := Parse(data, DefaultLimits())
		if err != nil {
			return
		}
		if _, err := etf.Encode(etf.List(forms)); err != nil {
			t.Fatalf("Encode(%#v): %v", forms, err)
		}
		_, _ = ReadConfig(data, DefaultLimits())
	})
}

// TestR_HEX_005_TheQuotedTextsBoundIsNeverReached lexes every text of up to seven of the characters the rule of quoted text tells apart:
// no text costs more than two visits a character, where lex allows four a byte. 336,000 texts, a tenth of a second.
func TestR_HEX_005_TheQuotedTextsBoundIsNeverReached(t *testing.T) {
	const most = 7
	src := make([]rune, 0, most)
	var each func()
	each = func() {
		l := lexer{src: src, budget: 4*len(src) + 64}
		for {
			if _, ok, err := l.next(); err != nil || !ok {
				break
			}
		}
		if used := 4*len(src) + 64 - l.budget; used > 2*len(src) {
			t.Fatalf("%q: %d visits of %d characters", string(src), used, len(src))
		}
		if len(src) == most {
			return
		}
		for _, c := range []rune{'\'', '"', '\\', '^', 'a', ' '} {
			src = append(src, c)
			each()
			src = src[:len(src)-1]
		}
	}
	each()
}
