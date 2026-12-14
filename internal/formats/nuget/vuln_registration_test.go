package nuget

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// vulnDocFixture is the document fixture of a local repository whose host has wired the scanning.
func vulnDocFixture(t *testing.T, data *scanning) *docFixture {
	t.Helper()
	f := New()
	st := newDocStore()
	h := formattest.NewHost(f, formattest.HostOptions{Data: st, BaseURL: "https://quader.example.com", Vulnerabilities: data})
	st.bind(h)
	return &docFixture{t: t, f: f, host: h, store: st}
}

// TestR_VULN_032_ARegistrationEntryCarriesTheAdvisoriesOfItsVersion: the catalog entry of an affected version's leaf in a page
// lists the advisory with its address and its severity as a string ("2" for high), a version outside the range lists none, the
// validator follows the data's epoch, a name internal for the repository lists none, and mode off leaves the member out.
func TestR_VULN_032_ARegistrationEntryCarriesTheAdvisoriesOfItsVersion(t *testing.T) {
	const ghsa = "GHSA-aaaa-bbbb-0032"
	data := newScanning(nugetAdvisory(ghsa, advisory.SeverityHigh, advisory.KindVulnerability,
		advisory.Affected{Name: "acme.widgets", Ranges: []advisory.Range{rangeOf(introduced("0"), fixedAt("1.2.0"))}}))
	fx := vulnDocFixture(t, data)
	widgets(fx)
	want := `"vulnerabilities":[{"advisoryUrl":"https://github.com/advisories/` + ghsa + `","severity":"2"}]`

	const index = "v3/registration/acme.widgets/index.json"
	resp := fx.get(index)
	body := resp.Body.String()
	if resp.Code != 200 || !strings.Contains(body, want) {
		t.Fatalf("index = %d %s, want %s", resp.Code, body, want)
	}
	// 1.0.0 is affected; 1.2.3 and 1.3.0-beta.1 lie beyond the fix; the first entry is 1.0.0's.
	if n := strings.Count(body, `"advisoryUrl"`); n != 1 || strings.Index(body, want) > strings.Index(body, `"version":"1.2.3"`) {
		t.Errorf("the advisory is listed %d times or not at 1.0.0: %s", n, body)
	}

	// A sync moves the epoch: the validator changes, and the advisories are read again.
	etag := resp.Header().Get("ETag")
	reads := data.forNames
	data.state.Epoch++
	again := fx.get(index)
	if again.Header().Get("ETag") == etag || data.forNames == reads {
		t.Errorf("after an epoch change: ETag %s (was %s), advisory reads %d (were %d)", again.Header().Get("ETag"), etag, data.forNames, reads)
	}

	data.internal["acme.widgets"] = true
	if r := fx.get(index); strings.Contains(r.Body.String(), "vulnerabilities") {
		t.Errorf("an internal name lists public advisories: %s", r.Body)
	}
	delete(data.internal, "acme.widgets")

	fx.host.Repo().Config = []byte(`{"nuget":{"vulnerabilityInfo":"off"}}`)
	fx.host.Repo().Version++
	if r := fx.get(index); strings.Contains(r.Body.String(), "vulnerabilities") {
		t.Errorf("mode off lists vulnerabilities: %s", r.Body)
	}
}
