package rawfiles

import (
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/items"
)

func TestR_STOR_008_TheFormOfADeployByChecksum(t *testing.T) {
	sha := items.Expected{SHA256: make([]byte, 32)}
	for _, c := range []struct {
		name    string
		headers map[string]string
		expect  items.Expected
		literal bool
		want    files.ChecksumMode
		bad     bool
	}{
		{"?1 is the explicit form", map[string]string{"Quader-Deploy-By-Checksum": "?1"}, sha, false, files.ChecksumExplicit, false},
		{"a parameter is ignored", map[string]string{"Quader-Deploy-By-Checksum": "?1;x=1"}, sha, false, files.ChecksumExplicit, false},
		{"?0 is an upload, also with Expect", map[string]string{"Quader-Deploy-By-Checksum": "?0", "Expect": "100-continue"}, sha, false, files.ChecksumNone, false},
		{"another value is 400", map[string]string{"Quader-Deploy-By-Checksum": "true"}, sha, false, files.ChecksumNone, true},
		{"Expect with a SHA-256 is the transparent form", map[string]string{"Expect": "100-Continue"}, sha, false, files.ChecksumTransparent, false},
		{"Expect without a SHA-256 is an upload", map[string]string{"Expect": "100-continue"}, items.Expected{}, false, files.ChecksumNone, false},
		{"the UI's content route takes neither form", map[string]string{"Quader-Deploy-By-Checksum": "?1"}, sha, true, files.ChecksumNone, false},
	} {
		r := httptest.NewRequest("PUT", "/files/it/generic-local/a.bin", nil)
		for k, v := range c.headers {
			r.Header.Set(k, v)
		}
		got, err := checksumMode(r, c.expect, c.literal)
		if got != c.want || (err != nil) != c.bad || (c.bad && errs.KindOf(err) != errs.Invalid) {
			t.Errorf("%s: %v, %v", c.name, got, err)
		}
	}
}
