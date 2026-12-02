package observability

import "testing"

// TestR_OPS_013_ScrubJSONScrubsEveryStringValue: every string value of a stored JSON record passes the scrubber at any depth, numbers
// keep their text, and a record without a substring the scrubber acts on is answered byte for byte. Unit, microseconds.
func TestR_OPS_013_ScrubJSONScrubsEveryStringValue(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"no trigger", `{"code":"failed", "n":1.50}`, `{"code":"failed", "n":1.50}`},
		{
			"user information and a signed query in a nested message",
			`{"code":"target","findings":[{"detail":"Put \"https://key:s3cr3t@store.example/b/o?X-Amz-Signature=abc&partNumber=2\": EOF"}],"n":1.50}`,
			`{"code":"target","findings":[{"detail":"Put \"https://key:[REDACTED]@store.example/b/o?X-Amz-Signature=[REDACTED]&partNumber=2\": EOF"}],"n":1.50}`,
		},
		{"a token", `{"message":"refused qdr_pat_abcdefghijkl <x>"}`, `{"message":"refused qdr_pat_[REDACTED] <x>"}`},
		{"empty", ``, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ScrubJSON([]byte(tc.in))
			if err != nil || string(got) != tc.want {
				t.Fatalf("ScrubJSON = %s, %v; want %s", got, err, tc.want)
			}
		})
	}
	if _, err := ScrubJSON([]byte(`{"a":"?`)); err == nil {
		t.Fatal("a broken document with a trigger was answered")
	}
}
