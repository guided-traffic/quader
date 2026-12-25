package untrusted_test

import (
	"bytes"
	"encoding/hex"
	"math"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func mp(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_ARCH_028_MsgpackWriterIsDeterministic: every value in MessagePack's shortest encoding, as the reference writers of CEP-16's
// shards write them (formats/conda.md R-CONDA-006, Q-CONDA-29), and a JSON value converted with its members in their order. Unit tier,
// a few hundred bytes, milliseconds.
func TestR_ARCH_028_MsgpackWriterIsDeterministic(t *testing.T) {
	for _, c := range []struct {
		name  string
		write func(w *untrusted.MsgpackWriter)
		want  string
	}{
		{"positive fixint", func(w *untrusted.MsgpackWriter) { w.Int(127) }, "7f"},
		{"uint8", func(w *untrusted.MsgpackWriter) { w.Int(128) }, "cc80"},
		{"uint16", func(w *untrusted.MsgpackWriter) { w.Int(256) }, "cd0100"},
		{"uint32, a file's size", func(w *untrusted.MsgpackWriter) { w.Int(153963) }, "ce0002596b"},
		{"uint64, a timestamp in ms", func(w *untrusted.MsgpackWriter) { w.Int(1638891318904) }, "cf0000017d9588ee78"},
		{"uint64 max", func(w *untrusted.MsgpackWriter) { w.Uint(math.MaxUint64) }, "cfffffffffffffffff"},
		{"negative fixint", func(w *untrusted.MsgpackWriter) { w.Int(-32) }, "e0"},
		{"int8", func(w *untrusted.MsgpackWriter) { w.Int(-33) }, "d0df"},
		{"int16", func(w *untrusted.MsgpackWriter) { w.Int(-129) }, "d1ff7f"},
		{"int32", func(w *untrusted.MsgpackWriter) { w.Int(-32769) }, "d2ffff7fff"},
		{"int64", func(w *untrusted.MsgpackWriter) { w.Int(math.MinInt64) }, "d38000000000000000"},
		{"fixstr", func(w *untrusted.MsgpackWriter) { w.String("rich") }, "a472696368"},
		{"str8 from 32 bytes", func(w *untrusted.MsgpackWriter) { w.String(strings.Repeat("a", 32)) }, "d920" + strings.Repeat("61", 32)},
		{"bin8", func(w *untrusted.MsgpackWriter) { w.Bin([]byte{1, 2}) }, "c4020102"},
		{"float64", func(w *untrusted.MsgpackWriter) { w.Float(1.5) }, "cb3ff8000000000000"},
		{"nil, true, false", func(w *untrusted.MsgpackWriter) { w.Nil(); w.Bool(true); w.Bool(false) }, "c0c3c2"},
		{"fixmap and fixarray", func(w *untrusted.MsgpackWriter) { w.MapHeader(15); w.ArrayHeader(15) }, "8f9f"},
		{"map16 and array16", func(w *untrusted.MsgpackWriter) { w.MapHeader(16); w.ArrayHeader(65535) }, "de0010dcffff"},
		{"map32", func(w *untrusted.MsgpackWriter) { w.MapHeader(65536) }, "df00010000"},
	} {
		var w untrusted.MsgpackWriter
		c.write(&w)
		if got := hex.EncodeToString(w.Bytes()); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}

	t.Run("R-CONDA-006 a JSON value keeps its members' order; numbers as Python's json reads them", func(t *testing.T) {
		var w untrusted.MsgpackWriter
		in := `{"weak":["a >=1"],"n":-1,"big":18446744073709551615,"f":1.0,"e":1e3,"z":null,"t":true}`
		if err := w.JSON([]byte(in), untrusted.Limits{}); err != nil {
			t.Fatal(err)
		}
		want := "87" + "a47765616b" + "91a5" + hex.EncodeToString([]byte("a >=1")) + "a16e" + "ff" +
			"a3626967" + "cfffffffffffffffff" + "a166" + "cb3ff0000000000000" + "a165" + "cb408f400000000000" +
			"a17a" + "c0" + "a174" + "c3"
		if got := hex.EncodeToString(w.Bytes()); got != want {
			t.Fatalf("got  %s\nwant %s", got, want)
		}
	})
	t.Run("R-ARCH-028 a JSON value Quader cannot write faithfully is refused", func(t *testing.T) {
		for _, in := range []string{`{"a":1,"a":2}`, `[{"x":[{"y":1,"y":1}]}]`, `18446744073709551616`, `-9223372036854775809`, `{"a":1} 2`, `{`, `]`} {
			var w untrusted.MsgpackWriter
			if err := w.JSON([]byte(in), untrusted.Limits{}); !untrusted.IsRefused(err) {
				t.Errorf("%s: %v, want refused", in, err)
			}
		}
		var w untrusted.MsgpackWriter
		if err := w.JSON([]byte(`[[[1]]]`), untrusted.Limits{JSONDepth: 2}); !untrusted.IsTooLarge(err) {
			t.Errorf("deep JSON: %v, want too large", err)
		}
	})
}

// TestR_ARCH_028_MsgpackReader: the reader reads what the writer wrote, and refuses a document past a bound before it reads a value
// of it: its size, its nesting, its number of values, and every length a header declares against what is left of the document (no
// allocation follows a declared length). Unit tier, documents of a few bytes to a few kilobytes, milliseconds.
func TestR_ARCH_028_MsgpackReader(t *testing.T) {
	var w untrusted.MsgpackWriter
	w.MapHeader(3)
	w.String("s")
	w.String("é")
	w.String("n")
	w.ArrayHeader(4)
	w.Int(-200)
	w.Int(math.MaxInt64)
	w.Uint(7)
	w.Raw(mp(t, "d5010203")) // a fixext 2 (type 1, two bytes), passed over
	w.String("b")
	w.Bin(bytes.Repeat([]byte{9}, 300))
	doc := w.Bytes()

	r, err := untrusted.NewMsgpackReader(doc, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := r.ReadMapHeader(); n != 3 || err != nil {
		t.Fatalf("map %d %v", n, err)
	}
	if k, _ := r.ReadString(); k != "s" {
		t.Fatalf("key %q", k)
	}
	if v, _ := r.ReadString(); v != "é" {
		t.Fatalf("value %q", v)
	}
	_, _ = r.ReadString()
	if n, _ := r.ReadArrayHeader(); n != 4 {
		t.Fatalf("array %d", n)
	}
	for _, want := range []int64{-200, math.MaxInt64, 7} {
		if v, err := r.ReadInt(); v != want || err != nil {
			t.Fatalf("int %d %v, want %d", v, err, want)
		}
	}
	if typ, _ := r.Peek(); typ != untrusted.MsgpackExt {
		t.Fatalf("peek %v", typ)
	}
	if raw, err := r.Skip(); hex.EncodeToString(raw) != "d5010203" || err != nil {
		t.Fatalf("skip %x %v", raw, err)
	}
	if _, err := r.ReadInt(); !untrusted.IsRefused(err) {
		t.Fatalf("a string read as an integer: %v", err)
	}

	t.Run("Skip returns a container with everything inside", func(t *testing.T) {
		r, _ := untrusted.NewMsgpackReader(doc, untrusted.Limits{})
		raw, err := r.Skip()
		if !bytes.Equal(raw, doc) || err != nil || !r.Done() {
			t.Fatalf("skip %d bytes of %d, %v", len(raw), len(doc), err)
		}
	})

	t.Run("R-ARCH-028 the bounds", func(t *testing.T) {
		nested := func(n int) []byte {
			var w untrusted.MsgpackWriter
			for range n {
				w.ArrayHeader(1)
			}
			w.Nil()
			return w.Bytes()
		}
		for _, c := range []struct {
			name string
			doc  []byte
			l    untrusted.Limits
		}{
			{"the document past its bound", doc, untrusted.Limits{DocumentBytes: int64(len(doc) - 1)}},
			{"nested deeper than the bound", nested(4), untrusted.Limits{JSONDepth: 3}},
			{"nested deeper than the default", nested(65), untrusted.Limits{}},
			{"more values than the bound", mp(t, "93 01 02 03"), untrusted.Limits{JSONMembers: 3}},
			{"an array32 that declares 4 G elements", mp(t, "dd ffffffff 00"), untrusted.Limits{}},
			{"a map32 that declares 2 G entries", mp(t, "df 7fffffff 00"), untrusted.Limits{}},
		} {
			if err := untrusted.CheckMsgpack(c.doc, c.l); !untrusted.IsTooLarge(err) {
				t.Errorf("%s: %v, want too large", c.name, err)
			}
		}
		if err := untrusted.CheckMsgpack(nested(3), untrusted.Limits{JSONDepth: 3}); err != nil {
			t.Errorf("nested to the bound: %v", err)
		}
	})
	t.Run("R-ARCH-028 MsgpackValues is the least bound the reader takes a document within", func(t *testing.T) {
		for _, d := range [][]byte{doc, mp(t, "c0"), mp(t, "93 01 02 03"), mp(t, "82a161c3a162dc0001c0")} {
			n, err := untrusted.MsgpackValues(d)
			if err != nil || untrusted.CheckMsgpack(d, untrusted.Limits{JSONMembers: n}) != nil {
				t.Errorf("%x: %d values, %v, and the reader does not take it within them", d, n, err)
			}
			if n > 1 && !untrusted.IsTooLarge(untrusted.CheckMsgpack(d, untrusted.Limits{JSONMembers: n - 1})) {
				t.Errorf("%x: %d values, and the reader takes it within one less", d, n)
			}
			if _, err := untrusted.MsgpackValues(d[:len(d)-1]); err == nil {
				t.Errorf("%x cut short: %v", d, err)
			}
		}
	})
	t.Run("R-ARCH-028 a document that is not one well-formed value", func(t *testing.T) {
		for name, d := range map[string]string{
			"empty":                                     "",
			"the byte 0xc1":                             "c1",
			"data after the value":                      "c0c0",
			"a str32 that declares 4 GiB in 6 bytes":    "dbffffffff61",
			"a bin8 cut short":                          "c40501",
			"an array that declares more than it holds": "dc0064 01",
			"a header cut short":                        "cd01",
			"an ext8 without its type":                  "c701",
		} {
			if err := untrusted.CheckMsgpack(mp(t, d), untrusted.Limits{}); !untrusted.IsRefused(err) {
				t.Errorf("%s: %v, want refused", name, err)
			}
		}
		r, err := untrusted.NewMsgpackReader(mp(t, "a2c328"), untrusted.Limits{}) // two bytes that are not UTF-8
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.ReadString(); !untrusted.IsRefused(err) {
			t.Errorf("a string that is not UTF-8: %v", err)
		}
		r, _ = untrusted.NewMsgpackReader(mp(t, "cfffffffffffffffff"), untrusted.Limits{})
		if _, err := r.ReadInt(); !untrusted.IsRefused(err) {
			t.Errorf("an integer past int64: %v", err)
		}
	})
	t.Run("DecodeMsgpack reads at most the document bound", func(t *testing.T) {
		if _, err := untrusted.DecodeMsgpack(bytes.NewReader(doc), untrusted.Limits{DocumentBytes: 10}); !untrusted.IsTooLarge(err) {
			t.Fatalf("%v, want too large", err)
		}
	})
}

// FuzzR_ARCH_028_Msgpack: a document CheckMsgpack admits is one value that Skip passes over to its end, and nothing panics.
func FuzzR_ARCH_028_Msgpack(f *testing.F) {
	for _, s := range []string{"c0", "93010203", "82a161c3a162dc0001c0", "dd ffffffff 00", "c701", "d5010203"} {
		f.Add(mp(f, s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := untrusted.NewMsgpackReader(data, untrusted.Limits{JSONMembers: 10_000})
		if err != nil {
			return
		}
		raw, err := r.Skip()
		if err != nil || !bytes.Equal(raw, data) || !r.Done() {
			t.Fatalf("a checked document of %d bytes skipped %d: %v", len(data), len(raw), err)
		}
	})
}
