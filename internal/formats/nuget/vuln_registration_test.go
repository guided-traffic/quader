package nuget

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/nuget/nugettest"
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

// TestR_VULN_032_ARemotesEntriesListQuadersAdvisoriesInPlaceOfTheUpstreams: the upstream's registration lists an advisory of its own at
// 1.1.0 and none at 1.0.0, Quader's data one at 1.0.0 only. Where the remote serves Quader's vulnerability information (mode local by
// default) Quader's list takes the place of the upstream's member (Q-VULN-370): 1.0.0 lists Quader's advisory, 1.1.0 lists none, and the
// upstream's address is in no entry; in mode upstream every entry keeps what its upstream wrote. Milliseconds, the in-memory host and
// upstream, one registration of four versions.
func TestR_VULN_032_ARemotesEntriesListQuadersAdvisoriesInPlaceOfTheUpstreams(t *testing.T) {
	const ghsa = "GHSA-aaaa-bbbb-0095"
	data := newScanning(nugetAdvisory(ghsa, advisory.SeverityHigh, advisory.KindVulnerability,
		advisory.Affected{Name: "acme.widgets", Ranges: []advisory.Range{rangeOf(introduced("0"), fixedAt("1.1.0"))}}))
	m := &formattest.MemRemote{Docs: registrationUpstream([]string{"1.0.0", "1.1.0", "2.0.0"}, 64, true)}
	h := formattest.NewHost(New(), formattest.HostOptions{
		Class: formats.Remote, Remote: m, Data: nugettest.New(), BaseURL: "https://quader.example.com", Vulnerabilities: data,
	})
	const index = "v3/registration-semver2/acme.widgets/index.json"
	quaders := `"vulnerabilities":[{"advisoryUrl":"https://github.com/advisories/` + ghsa + `","severity":"2"}]`
	upstreams := `"vulnerabilities":[{"advisoryUrl":"https://adv.test/1","severity":"1"}]`

	entries := func(body string) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, leaf := range strings.Split(body, `"catalogEntry":`)[1:] {
			_, rest, _ := strings.Cut(leaf, `"version":"`)
			v, _, _ := strings.Cut(rest, `"`)
			out[v] = leaf
		}
		if len(out) != 3 {
			t.Fatalf("%d catalog entries, want 3: %s", len(out), body)
		}
		return out
	}

	r := rget(t, h, index)
	if r.Code != 200 {
		t.Fatalf("the remote's registration: %d %s", r.Code, r.Body.String())
	}
	got := entries(r.Body.String())
	if !strings.Contains(got["1.0.0"], quaders) {
		t.Errorf("1.0.0 does not list Quader's advisory: %s", got["1.0.0"])
	}
	if strings.Contains(r.Body.String(), "adv.test") || strings.Count(r.Body.String(), `"vulnerabilities"`) != 1 {
		t.Errorf("an entry keeps the upstream's list beside Quader's: %s", r.Body.String())
	}
	// The upstream's other members of the entry stay: only its vulnerabilities are Quader's to decide.
	if !strings.Contains(got["1.1.0"], `"deprecation":{"message":"use 2.0","reasons":["Legacy"]}`) || !strings.Contains(got["1.1.0"], `"packageHash":"h"`) {
		t.Errorf("1.1.0 lost the upstream's other members: %s", got["1.1.0"])
	}

	h.Repo().Config = []byte(`{"nuget":{"vulnerabilityInfo":"upstream"}}`)
	h.Repo().Version++
	r = rget(t, h, index)
	got = entries(r.Body.String())
	if !strings.Contains(got["1.1.0"], upstreams) || strings.Contains(r.Body.String(), ghsa) {
		t.Errorf("mode upstream: the entries do not keep the upstream's list alone: %s", r.Body.String())
	}
}
