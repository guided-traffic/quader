package osv

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// R-VULN-004: a record is read up to MaxStream bytes and no further. The source starts just below the bound, so the test moves no data.
func TestR_VULN_004_ARecordIsReadUpToTheBoundOfTheStream(t *testing.T) {
	const text = `{"id":"GHSA-1"}`
	for over, want := range map[int64]bool{0: false, 1: true} {
		s := newStreamSource(strings.NewReader(text))
		s.n = MaxStream - int64(len(text)) + over
		if _, err := io.ReadAll(s); errors.Is(err, ErrRejected) != want {
			t.Errorf("%d bytes above the bound: %v", over, err)
		}
	}
}

// R-VULN-004: a string is cut at its bound and never inside an escape sequence, and the text around it stays as it is.
func TestR_VULN_004_ALongStringIsCutBetweenCharacters(t *testing.T) {
	for _, escape := range []string{`\u00e9`, `\\`, `\"`, `x`} {
		for shift := range len(escape) {
			long := strings.Repeat("a", shift) + strings.Repeat(escape, maxText/len(escape)+10)
			out, err := io.ReadAll(newStreamSource(strings.NewReader(`{"a": "` + long + `" ,"b":"` + escape + `"}`)))
			if err != nil {
				t.Fatal(err)
			}
			kept, ok := strings.CutPrefix(string(out), `{"a": "`)
			kept, tail, found := strings.Cut(kept, `" ,"b":"`)
			if !ok || !found || tail != escape+`"}` || !strings.HasPrefix(long, kept) || (len(kept)-shift)%len(escape) != 0 || len(kept) < maxText || len(kept) > maxText+len(escape) {
				t.Errorf("%s shifted by %d: %d bytes kept", escape, shift, len(kept))
			}
		}
	}
}
