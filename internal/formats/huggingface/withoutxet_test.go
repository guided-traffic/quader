package huggingface

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
)

// decodedWithoutXet is what withoutXet has to answer, as a decoded value: every member named xetHash deleted from the document's tree.
func decodedWithoutXet(t *testing.T, doc string) any {
	t.Helper()
	var drop func(v any) any
	drop = func(v any) any {
		switch x := v.(type) {
		case map[string]any:
			delete(x, "xetHash")
			for _, c := range x {
				drop(c)
			}
		case []any:
			for _, c := range x {
				drop(c)
			}
		}
		return v
	}
	return drop(decoded(t, doc))
}

func decoded(t *testing.T, doc string) (v any) {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(doc))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatalf("%s: %v", doc, err)
	}
	return v
}

// TestR_HF_008_AnInfoKeepsItsTextWithoutXetHash (Q-HF-188): every member whose name reads xetHash is left out with its comma, wherever it
// stands and however it is spelled, and the rest is the upstream's text, its order, numbers, escapes, spaces and repeated names included.
// Unit tier, microseconds, documents of a few bytes.
func TestR_HF_008_AnInfoKeepsItsTextWithoutXetHash(t *testing.T) {
	for name, tc := range map[string]struct{ doc, want string }{
		"none":                    {`{ "b" : 1.0 , "a":[ ] }`, `{ "b" : 1.0 , "a":[ ] }`},
		"first":                   {`{ "xetHash" : "1" , "a" : 2 }`, `{"a" : 2 }`},
		"last":                    {`{"a" : 2 , "xetHash":"1" }`, `{"a" : 2 }`},
		"between":                 {`{"b":1,"xetHash":"1","a":2}`, `{"b":1,"a":2}`},
		"only":                    {`{"xetHash":"1"}`, `{}`},
		"repeated":                {`{"xetHash":1,"xetHash":2,"a":3,"xetHash":4,"xetHash":5,"b":6,"xetHash":7}`, `{"a":3,"b":6}`},
		"only, repeated":          {`{"xetHash":1,"xetHash":2}`, `{}`},
		"nested":                  {`{"a":{"xetHash":"1","b":{"c":3,"xetHash":"2"}},"d":{"xetHash":"3"}}`, `{"a":{"b":{"c":3}},"d":{}}`},
		"in a list":               {`{"s":[{"r":"a","xetHash":"1"},{"xetHash":"2"},[{"xetHash":"3","r":"b"}]]}`, `{"s":[{"r":"a"},{},[{"r":"b"}]]}`},
		"with a value of members": {`{"xetHash":{"a":[1,{"xetHash":2}],"b":"}"},"c":[{"xetHash":[]}]}`, `{"c":[{}]}`},
		"with an escape":          {`{"xet\u0048ash":"1","\u0078\u0065\u0074\u0048\u0061\u0073\u0068":"2","a\n":"\u0048"}`, `{"a\n":"\u0048"}`},
		"another case":            {`{"XetHash":"1","xethash":"2","xetHash ":"3"}`, `{"XetHash":"1","xethash":"2","xetHash ":"3"}`},
		"as a text":               {`{"a":"xetHash","b":"\"xetHash\":\"1\"","c":["xetHash",", \"xetHash\""]}`, `{"a":"xetHash","b":"\"xetHash\":\"1\"","c":["xetHash",", \"xetHash\""]}`},
		"numbers and names":       {`{"n":1e400,"n":10000000000000000001,"xetHash":0,"<":"<&>"}` + "\n", `{"n":1e400,"n":10000000000000000001,"<":"<&>"}` + "\n"},
		"no object":               {`["xetHash",{"xetHash":1}]`, `["xetHash",{}]`},
	} {
		got, err := withoutXet(free(), []byte(tc.doc))
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %s, %v, want %s", name, got, err, tc.want)
			continue
		}
		if v, want := decoded(t, string(got)), decodedWithoutXet(t, tc.doc); !reflect.DeepEqual(v, want) {
			t.Errorf("%s: reads %v, want %v", name, v, want)
		}
	}
	for _, bad := range []string{``, `{`, `{"xetHash":`, `{"xetHash":"1"`, `{"xetHash" "1"}`, `{"a":1 "xetHash":2}`, `[1,`, `{"xetHash":1}{}`, `{"xetHash":1,}`, `{,"xetHash":1}`} {
		if got, err := withoutXet(free(), []byte(bad)); errs.KindOf(err) != errs.UpstreamFailed {
			t.Errorf("%s: %s, %v, want a 502", bad, got, err)
		}
	}
}

// TestR_HF_008_AnInfoOfAMillionBytesOfNothingCostsOneCopy (Q-HF-188): 1 MB of empty lists costs the copy of its text, and nothing where no
// member is left out; built as values it cost 56 MB. The pass takes nothing from a pool, so the bound holds under the race detector as it
// does without it. Unit tier, 1 MB made in the test, some 20 ms.
func TestR_HF_008_AnInfoOfAMillionBytesOfNothingCostsOneCopy(t *testing.T) {
	const slack = 64 << 10
	for tail, copies := range map[string]uint64{`]}`: 0, `],"xetHash":"0"}`: 1} {
		doc := append(append([]byte(`{"x":[[]`), bytes.Repeat([]byte(",[]"), 1<<20/3)...), tail...)
		var out []byte
		var err error
		used := crafted.Allocated(func() { out, err = withoutXet(free(), doc) })
		if err != nil || !bytes.HasSuffix(out, []byte("[]]}")) {
			t.Fatalf("%s: %v", tail, err)
		}
		if limit := copies*uint64(len(doc)) + slack; used > limit {
			t.Errorf("%s: %d bytes allocated for an info of %d, want at most %d", tail, used, len(doc), limit)
		}
	}
}
