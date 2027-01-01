package nuget

import (
	"fmt"
	"net/http"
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
// validator follows the data's epoch, a name internal for the repository lists none but at its versions copied from an upstream, and mode off leaves the member out.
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
	// Under the claim the entry of a version copied from an upstream lists the advisory, and no other affected version's; the validator
	// names the set.
	withheld := fx.get(index).Header().Get("ETag")
	data.advs[0].Affected[0].EveryVersion = true
	data.copies = map[string][]string{"acme.widgets": {"1.2.3"}}
	r := fx.get(index)
	if n := strings.Count(r.Body.String(), `"advisoryUrl"`); n != 1 || strings.Index(r.Body.String(), want) < strings.Index(r.Body.String(), `"version":"1.0.0"`) {
		t.Errorf("the advisory is listed %d times or not at the copy 1.2.3: %s", n, r.Body)
	}
	data.copies = map[string][]string{"acme.widgets": {"1.0.0"}}
	other := fx.get(index)
	if e := other.Header().Get("ETag"); e == withheld || e == r.Header().Get("ETag") || r.Header().Get("ETag") == withheld || other.Body.String() == r.Body.String() {
		t.Errorf("another set of copies: ETag %s, the sets before had %s and %s", e, r.Header().Get("ETag"), withheld)
	}
	data.copies = nil
	delete(data.internal, "acme.widgets")

	fx.host.Repo().Config = []byte(`{"nuget":{"vulnerabilityInfo":"off"}}`)
	fx.host.Repo().Serving++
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
	h.Repo().Serving++
	r = rget(t, h, index)
	got = entries(r.Body.String())
	if !strings.Contains(got["1.1.0"], upstreams) || strings.Contains(r.Body.String(), ghsa) {
		t.Errorf("mode upstream: the entries do not keep the upstream's list alone: %s", r.Body.String())
	}
}

// TestR_VULN_032_ARefusedCallerAsksForNoCopies: the versions copied from an upstream of a claimed name are asked for once the caller may
// read the package: an index and a page of an ID the caller may not read are the missing resource without that statement, in a local and
// in a virtual repository, and a caller who may read the ID asks once. In process, microseconds.
func TestR_VULN_032_ARefusedCallerAsksForNoCopies(t *testing.T) {
	const index, page = "v3/registration/acme.widgets/index.json", "v3/registration/acme.widgets/page/1.0.0/2.0.0.json"
	data := newScanning()
	data.internal["acme.widgets"] = true
	fx := vulnDocFixture(t, data)
	widgets(fx)
	if r := fx.get(index); r.Code != 200 || len(data.copiesAsked) != 1 {
		t.Errorf("a reader's index is %d after %d reads of the copies, want 200 after 1", r.Code, len(data.copiesAsked))
	}
	for _, class := range []formats.Class{formats.Local, formats.Virtual} {
		h := formattest.NewHost(New(), formattest.HostOptions{
			Class: class, Data: nugettest.New(), BaseURL: "https://quader.example.com", Vulnerabilities: data,
			Allow: func(formats.Target) error { return errNoSuchResource() },
		})
		for _, path := range []string{index, page} {
			data.copiesAsked = nil
			r, err := h.Serve(t.Context(), http.MethodGet, path, nil, false)
			if err != nil || r.Code != 404 || len(data.copiesAsked) != 0 {
				t.Errorf("%s, %s: a refused caller got %v, %v after %d reads of the copies, want 404 after none", class, path, r, err, len(data.copiesAsked))
			}
		}
	}
}

// countingOrder counts the comparisons of NuGet's order.
type countingOrder struct {
	*Format
	compared *int
}

func (c countingOrder) CompareVersions(a, b string) (int, error) {
	*c.compared++
	return c.Format.CompareVersions(a, b)
}

// TestR_VULN_032_TheAdvisoriesOfAnIDShareTheOrderOfTheirLists: advisories of one ID that list the same versions put them in order once,
// so a further one costs a registration no more than the reading of each of its versions. In process, a millisecond.
func TestR_VULN_032_TheAdvisoriesOfAnIDShareTheOrderOfTheirLists(t *testing.T) {
	const versions = 50
	var listed []string
	for i := range versions {
		listed = append(listed, fmt.Sprintf("1.%d.0", i*7%versions))
	}
	compared := func(advisories int) int {
		var found []advisory.Advisory
		for i := range advisories {
			found = append(found, nugetAdvisory(fmt.Sprintf("GHSA-aaaa-bbbb-%04d", i), advisory.SeverityHigh, advisory.KindVulnerability,
				advisory.Affected{Name: "acme.widgets", Versions: listed}))
		}
		n := 0
		list := regAdvisories(countingOrder{New(), &n}, "acme.widgets", found)
		for i := range versions {
			if got := affecting(list, fmt.Sprintf("1.%d.1", i)); len(got) != 0 {
				t.Fatalf("1.%d.1 has the advisories %v, want none", i, got)
			}
		}
		return n
	}
	if one, three := compared(1), compared(3); three > one+2*versions {
		t.Errorf("three advisories with one list cost %d comparisons, one costs %d", three, one)
	}
}
