package hex

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
)

// TestR_HEX_018_TheHintsNameAnAddressThatIsNoHexRepository: a web page, with 200 or 404, and an address without names each get their hint,
// which names what to enter instead; a names file, a refusal and a server's failure get none. Microseconds, no data.
func TestR_HEX_018_TheHintsNameAnAddressThatIsNoHexRepository(t *testing.T) {
	const root = "https://hex.example.com/"
	for name, c := range map[string]struct {
		a    formats.ProbeAnswer
		code string
	}{
		"a page with 200":                {formats.ProbeAnswer{Status: http.StatusOK, ContentType: "text/html"}, HintWebPage},
		"the website's page for no page": {formats.ProbeAnswer{Status: http.StatusNotFound, ContentType: "text/html; charset=utf-8"}, HintWebPage},
		"404":                            {formats.ProbeAnswer{Status: http.StatusNotFound, ContentType: "text/plain"}, HintNoNames},
		"410":                            {formats.ProbeAnswer{Status: http.StatusGone, ContentType: "text/plain"}, HintNoNames},
		"names":                          {formats.ProbeAnswer{Status: http.StatusOK, ContentType: "binary/octet-stream"}, ""},
		"a refusal":                      {formats.ProbeAnswer{Status: http.StatusForbidden, ContentType: "text/html"}, ""},
		"a failure":                      {formats.ProbeAnswer{Status: http.StatusBadGateway, ContentType: "text/html"}, ""},
	} {
		c.a.Address = root + pathNames
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		if h.Code != c.code || ok != (c.code != "") {
			t.Errorf("%s: hint %q (%t), want %q", name, h.Code, ok, c.code)
		}
		if ok && (!strings.Contains(h.Message, root) || !strings.Contains(h.Message, "https://repo.hex.pm/")) {
			t.Errorf("%s: %q does not name the address and the one to enter", name, h.Message)
		}
	}
}

// TestR_HEX_018_TheConnectionTestChecksNamesWithTheKeysOfTheForm: the stage keys reads the upstream's key lists for root keys and nothing
// for one public key, the stage names checks the whole file as a fill does and names the packages, the repository, the key by what it is
// and until when the list is current; each failure has its code and its sentence. Keys made for the test, files of a few hundred bytes.
func TestR_HEX_018_TheConnectionTestChecksNamesWithTheKeysOfTheForm(t *testing.T) {
	up, other := kitSigner(), hextest.NewSigner()
	now := time.Now()
	soon, month, year := now.Add(time.Hour), now.Add(30*24*time.Hour), now.Add(300*24*time.Hour)
	rooted, keyed := `{"upstreamRootKeys":`+jsonText(up.RootKeysPEM())+`}`, `{"upstreamPublicKey":`+jsonText(up.PublicKeyPEM())+`}`
	good := kitNames()
	elsewhere := (&registry.Names{Repository: "acme"}).Marshal()
	fresh := func(p []byte, at time.Time) http.Header {
		return http.Header{"X-Hex-Freshness": {up.FreshnessOf(p, at)}}
	}
	names := func(p []byte) []byte { return up.File(registry.ResourceNames, p) }
	lists := map[string][]byte{pathKeysIntermediate: up.IntermediateList(4, year), pathKeysSigning: up.SigningList(7, month)}
	without := func(path string, in []byte) map[string][]byte {
		out := map[string][]byte{pathKeysIntermediate: lists[pathKeysIntermediate], pathKeysSigning: lists[pathKeysSigning]}
		if delete(out, path); in != nil {
			out[path] = in
		}
		return out
	}

	for name, c := range map[string]struct {
		settings    string
		lists       map[string][]byte
		header      http.Header
		body        []byte
		stage, code string // the stage that fails and its code; "" for a pass
		says        string
		facts       []formats.ProbeFact // of the last stage run
	}{
		"root keys": {
			settings: rooted, lists: lists, header: fresh(good, soon), body: names(good),
			facts: []formats.ProbeFact{
				{Name: "packages", Value: "3"},
				{Name: "repositoryNamed", Value: "hexpm"},
				{Name: "verifiedBy", Value: "upstream_root_keys"},
				{Name: "currentUntil", Value: soon.UTC().Format("2006-01-02 15:04 UTC")},
			},
		},
		"one public key": {
			settings: keyed, body: names(good),
			facts: []formats.ProbeFact{
				{Name: "packages", Value: "3"},
				{Name: "repositoryNamed", Value: "hexpm"},
				{Name: "verifiedBy", Value: "upstream_public_key"},
				{Name: "currentUntil", Value: "not_stated"},
			},
		},
		"no key":                    {settings: `{}`, body: names(good), stage: StageKeys, code: ReasonKeyMissing, says: "no key to verify"},
		"no key lists":              {settings: rooted, body: names(good), stage: StageKeys, code: ReasonKeyListAbsent, says: "hex.upstreamPublicKey instead"},
		"key lists of other keys":   {settings: rooted, lists: without(pathKeysIntermediate, other.IntermediateList(4, year)), stage: StageKeys, code: ReasonKeyListUnverified, says: "hex.upstreamRootKeys", facts: []formats.ProbeFact{{Name: "expectedKey", Value: "upstream_root_keys"}}},
		"an expired key list":       {settings: rooted, lists: without(pathKeysSigning, up.SigningList(7, now.Add(-time.Hour))), stage: StageKeys, code: ReasonKeyListExpired, says: "expired at"},
		"a key list past its bound": {settings: rooted, lists: without(pathKeysSigning, make([]byte, registry.KeyListBytes+1)), stage: StageKeys, code: ReasonKeyListUnverified, says: "64 KiB"},
		"names another key signed": {
			settings: rooted, lists: lists, header: fresh(good, soon), body: other.File(registry.ResourceNames, good), stage: StageNames,
			code: ReasonNamesUnverified, says: "not signed by a key of its own key lists", facts: []formats.ProbeFact{{Name: "expectedKey", Value: "upstream_root_keys"}},
		},
		"names another public key signed": {
			settings: keyed, body: other.File(registry.ResourceNames, good), stage: StageNames, code: ReasonNamesUnverified,
			says: "hex.upstreamPublicKey", facts: []formats.ProbeFact{{Name: "expectedKey", Value: "upstream_public_key"}},
		},
		"unsigned names":      {settings: rooted, lists: lists, header: fresh(good, soon), body: registry.Gzip((&registry.Signed{Payload: good}).Marshal()), stage: StageNames, code: ReasonNamesUnverified, says: "not signed", facts: []formats.ProbeFact{{Name: "expectedKey", Value: "upstream_root_keys"}}},
		"names without proof": {settings: rooted, lists: lists, body: names(good), stage: StageNames, code: ReasonNamesNotCurrent, says: "x-hex-freshness"},
		"old names":           {settings: rooted, lists: lists, header: fresh(good, now.Add(-time.Hour)), body: names(good), stage: StageNames, code: ReasonNamesExpired, says: "was current until"},
		"another repository":  {settings: rooted, lists: lists, header: fresh(elsewhere, soon), body: names(elsewhere), stage: StageNames, code: ReasonOtherRepository, says: `names the repository "acme"`},
		"no list of packages": {settings: keyed, body: names([]byte{0xff}), stage: StageNames, code: ReasonNamesUnreadable, says: "does not read"},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []string
			run := formats.ProbeRun{
				Settings: []byte(c.settings),
				Answer:   formats.ProbeAnswer{Address: kitUpstream + pathNames, Status: http.StatusOK, Header: c.header, Body: c.body},
				Fetch: func(_ context.Context, rel string, _ io.Writer) (formats.ProbeAnswer, error) {
					asked = append(asked, rel)
					b, ok := c.lists[rel]
					if !ok {
						return formats.ProbeAnswer{Status: http.StatusNotFound}, nil
					}
					return formats.ProbeAnswer{Status: http.StatusOK, Body: b, Cut: len(b) > registry.KeyListBytes}, nil
				},
			}
			var v formats.ProbeVerdict
			var stage string
			for _, stage = range (remoteAdapter{}).ProbeStages() {
				if v = (remoteAdapter{}).ProbeStage(context.Background(), stage, run); v.Code != "" || v.Err != nil {
					break
				}
				run.Carry = v.Carry
			}
			if v.Err != nil || v.Code != c.code || c.code != "" && stage != c.stage || !strings.Contains(v.Message, c.says) {
				t.Errorf("stage %s: %q %q (%v), want %s %q saying %q", stage, v.Code, v.Message, v.Err, c.stage, c.code, c.says)
			}
			if !reflect.DeepEqual(v.Facts, c.facts) {
				t.Errorf("the facts %+v, want %+v", v.Facts, c.facts)
			}
			if c.settings == keyed && len(asked) != 0 {
				t.Errorf("a remote with one public key asked %v", asked)
			}
		})
	}
	if keys, err := keysOf(Settings{RootKeys: registry.HexPMRootKeysPEM()}); err != nil || keyName(keys) != "hexpm_root_keys" {
		t.Errorf("hex.pm's root keys are named %q, %v", keyName(keys), err)
	}
}
