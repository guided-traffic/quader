package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx/openvsxkeys"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// TestR_VSX_022_ARemotesUpstreamKeysAreReadWhenTheyAreSaved: no keys, open-vsx.org's and up to eight keys with text around them pass; a
// text without a key, a key of another type, a private key, a cut block beside a good one and a ninth key are refused at
// /vsx/upstreamKeys. A local repository's member is not read. Unit, keys of a seed, under 1 KB.
func TestR_VSX_022_ARemotesUpstreamKeysAreReadWhenTheyAreSaved(t *testing.T) {
	keys := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.Write(vsxtest.NewKey(byte(i + 1)).PEM())
		}
		return b.String()
	}
	good := openvsxkeys.PEM()
	private := strings.ReplaceAll(good, "PUBLIC", "PRIVATE")
	for name, c := range map[string]struct {
		keys, want string
		class      Class
	}{
		"no keys":                 {"", "", Remote},
		"open-vsx.org's":          {good, "", Remote},
		"eight with text between": {"the registry's keys\n" + keys(sigzip.MaxKeys) + "end\n" + keys(1), "", Remote},
		"nine":                    {keys(sigzip.MaxKeys + 1), errs.AtMost("", 1, errs.UnitEntries).Rule(), Remote},
		"no key":                  {"not a key", errs.ReasonPublicKey.String(), Remote},
		"a P-256 key":             {testPEMKey(t), errs.ReasonPublicKey.String(), Remote},
		"a private key":           {private, errs.ReasonPublicKey.String(), Remote},
		"a cut block":             {good + good[:len(good)/2], errs.ReasonPublicKey.String(), Remote},
		"a local's":               {"not a key", "", Local},
	} {
		member, err := json.Marshal(map[string]string{"upstreamKeys": c.keys})
		if err != nil {
			t.Fatal(err)
		}
		v := &validation{}
		validateVSX(v, catalog.Entry{ID: vsxFormat}, &Document{Class: c.class, Format: vsxFormat, Settings: Settings{VSX: member}})
		got := ""
		if len(v.fields) > 0 {
			got = v.fields[0].Rule()
			if v.fields[0].Pointer != vsxKeysPointer {
				t.Errorf("%s: at %s", name, v.fields[0].Pointer)
			}
		}
		if got != c.want || len(v.fields) > 1 {
			t.Errorf("%s: %+v, want %q", name, v.fields, c.want)
		}
	}
}
