package journeylog

import (
	"slices"
	"strings"
	"testing"
)

// TestR_HA_020_OnlyAChangedNetworkIsNoFailureOfTheUpgrade: which failed journey iterations the browser loop may set aside.
func TestR_HA_020_OnlyAChangedNetworkIsNoFailureOfTheUpgrade(t *testing.T) {
	const (
		login   = "PAGE-LOAD https://localhost/ui/en/login?auto_sign_in=false"
		repos   = "PAGE-LOAD https://localhost/ui/en/repositories"
		changed = "REQUEST-FAILED net::ERR_NETWORK_CHANGED GET https://localhost/ui/en/main-DC6CJ3LE.js"
		aborted = "REQUEST-FAILED net::ERR_ABORTED GET https://localhost/api/v1/system/replicas"
		reset   = "REQUEST-FAILED net::ERR_CONNECTION_RESET GET https://localhost/ui/en/main-DC6CJ3LE.js"
		gap     = "SERVER-ERROR 503 GET https://localhost/ui/en/login?auto_sign_in=false "
		skew    = "ASSET-SKEW https://localhost/ui/en/main-DC6CJ3LE.js quader-api-1"
		report  = "  ✘  1 [chromium] › upgrade/16-upgrade.spec.ts:9:5 › R-HA-020 (15.9s)\n    TimeoutError: locator.fill: Timeout 15000ms exceeded."
	)
	for name, c := range map[string]struct {
		out    []string
		want   bool
		causes []string
	}{
		"the scripts of the page it stopped on":       {[]string{login, changed, changed, report}, true, []string{changed, changed}},
		"the document itself":                         {[]string{login, repos, "REQUEST-FAILED net::ERR_NETWORK_CHANGED GET https://localhost/ui/en/repositories"}, true, []string{"REQUEST-FAILED net::ERR_NETWORK_CHANGED GET https://localhost/ui/en/repositories"}},
		"beside a request the page gave up":           {[]string{login, aborted, repos, changed, report}, true, []string{changed}},
		"no failed request":                           {[]string{login, report}, false, nil},
		"only requests the page gave up":              {[]string{login, aborted, report}, false, nil},
		"a change an earlier page survived":           {[]string{login, changed, repos, report}, false, []string{changed}},
		"beside a reset connection":                   {[]string{login, changed, reset, report}, false, []string{changed, reset}},
		"beside a 503 of the edge":                    {[]string{gap, login, changed, report}, false, []string{strings.TrimSpace(gap), changed}},
		"beside an asset of the other release":        {[]string{login, changed, skew, report}, false, []string{changed, skew}},
		"the error's name in the report's code frame": {[]string{login, "> 24 | // " + changed, report}, false, nil},
	} {
		out := strings.Join(c.out, "\n")
		if got := NetworkChanged(out); got != c.want {
			t.Errorf("%s: NetworkChanged = %v, want %v", name, got, c.want)
		}
		if got := Causes(out); !slices.Equal(got, c.causes) {
			t.Errorf("%s: Causes = %q, want %q", name, got, c.causes)
		}
	}
}
