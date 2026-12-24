package observability

import "testing"

// TestR_OPS_013_ScrubJSONScrubsEveryStringValue: every string value of a stored JSON record passes the scrubber at any depth, numbers
// keep their text, and a record without a secret is answered byte for byte. A value is found however the document escapes it. Unit,
// microseconds, bytes.
func TestR_OPS_013_ScrubJSONScrubsEveryStringValue(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"no secret", `{"code":"failed", "n":1.50}`, `{"code":"failed", "n":1.50}`},
		{
			"user information and a signed query in a nested message",
			`{"code":"target","findings":[{"detail":"Put \"https://key:s3cr3t@store.example/b/o?X-Amz-Signature=abc&partNumber=2\": EOF"}],"n":1.50}`,
			`{"code":"target","findings":[{"detail":"Put \"https://key:[REDACTED]@store.example/b/o?X-Amz-Signature=[REDACTED]&partNumber=2\": EOF"}],"n":1.50}`,
		},
		{"a token", `{"message":"refused qdr_pat_abcdefghijkl <x>"}`, `{"message":"refused qdr_pat_[REDACTED] <x>"}`},
		{"a query behind an ampersand", `{"e":"a=1&password=x"}`, `{"e":"a=1&password=[REDACTED]"}`},
		{"an ampersand as json.Marshal writes it", `{"e":"a=1\u0026password=x"}`, `{"e":"a=1&password=[REDACTED]"}`},
		{"a query behind a semicolon", `{"e":"a=1;password=x"}`, `{"e":"a=1;password=[REDACTED]"}`},
		{"an escaped token", `{"e":["qdr\u005fpat\u005fabcdefghijkl"]}`, `{"e":["qdr_pat_[REDACTED]"]}`},
		{"empty", ``, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ScrubJSON([]byte(tc.in))
			if err != nil || string(got) != tc.want {
				t.Fatalf("ScrubJSON = %s, %v; want %s", got, err, tc.want)
			}
		})
	}
	for _, broken := range []string{`{"a":"?`, `{"a":"b`, `{"a":"b"} c`} {
		if got, err := ScrubJSON([]byte(broken)); err == nil {
			t.Errorf("the broken document %s was answered: %s", broken, got)
		}
	}
}
