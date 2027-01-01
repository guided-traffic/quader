//go:build integration

package debremote

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub"
)

func TestR_DEB_019_TheInReleaseIsPassedThroughByteForByteAndServedFromTheCache(t *testing.T) {
	e := newEnv(t)
	want := e.stubGet(inRelease)
	e.stub.Reset()

	a := e.get(rKeyed, suitePath+"InRelease")
	if a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	if sum(a.Body) != sum(want) {
		t.Errorf("the InRelease differs from the stub's file: %d bytes against %d", len(a.Body), len(want))
	}
	if got := a.Header.Get("ETag"); got != `"`+sum(want)+`"` {
		t.Errorf("ETag = %s", got)
	}
	// A second request within the period sends the stub nothing; a conditional request of the client is a 304.
	if b := e.get(rKeyed, suitePath+"InRelease", "If-None-Match", a.Header.Get("ETag")); b.Status != http.StatusNotModified {
		t.Errorf("conditional request = %d", b.Status)
	}
	if n := e.requests(inRelease); n != 1 {
		t.Errorf("the stub saw %d requests for the InRelease, want 1", n)
	}
	// The stored release names the files of the directory, and the directory is verified by the key a.
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND document = 'InRelease' AND verified_by IS NOT NULL
		AND release_date = (SELECT f.floor_date FROM deb_remote_floors f WHERE f.repo_id = $1 AND f.dir = 'dists/stable')`, e.repoID(rKeyed)); n != 1 {
		t.Errorf("verified InRelease rows = %d", n)
	}
	if n := e.rows("deb_remote_files", rKeyed); n < 10 {
		t.Errorf("the release lists %d files in deb_remote_files", n)
	}
}

func TestR_DEB_019_AReleaseAfterAPeriodIsRevalidatedWithOneConditionalRequest(t *testing.T) {
	e := newEnv(t)
	if a := e.get(rFast, suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	e.stub.Reset()
	time.Sleep(2500 * time.Millisecond)
	if a := e.get(rFast, suitePath+"InRelease"); a.Status != http.StatusOK {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	c := e.stub.Counts()
	if got := c.Conditional("release"); got != 1 || c.NotModified() != 1 {
		t.Errorf("conditional release requests %d, 304 answers %d, want one each", got, c.NotModified())
	}
}

// The verification of R-DEB-020, case by case, each in a repository of its own so that nothing is stored yet.
func TestR_DEB_020_ARepositoryWithKeysStoresAReleaseOnlyWhenAKeyOfTheSetVerifiesIt(t *testing.T) {
	cases := []struct {
		name    string
		mode    debstub.Mode
		status  int
		code    string
		stored  int64
		keyless bool
	}{
		{name: "signed by the key a", mode: debstub.Mode{}, status: http.StatusOK, stored: 1},
		{name: "signed by an unknown key", mode: debstub.Mode{SignWith: []string{"b"}}, status: http.StatusBadGateway, code: "deb_upstream_signature_invalid"},
		{name: "co-signed by a and an unknown key", mode: debstub.Mode{SignWith: []string{"a", "c"}}, status: http.StatusOK, stored: 1},
		{name: "signed with SHA-1 only", mode: debstub.Mode{SignHash: "sha1"}, status: http.StatusBadGateway, code: "deb_upstream_signature_invalid"},
		{name: "a broken signature", mode: debstub.Mode{BrokenSignature: true}, status: http.StatusBadGateway, code: "deb_upstream_signature_invalid"},
		{name: "a signature from the future", mode: debstub.Mode{SignatureSkewSeconds: 1200}, status: http.StatusBadGateway, code: "deb_upstream_signature_invalid"},
		{name: "a Date twenty minutes ahead", mode: debstub.Mode{Date: debstub.DateAhead}, status: http.StatusBadGateway, code: "deb_release_invalid"},
		{name: "a Valid-Until that has passed", mode: debstub.Mode{ValidUntil: debstub.ValidUntilPassed}, status: http.StatusBadGateway, code: "deb_release_invalid"},
		{name: "an InRelease without a Hash header", mode: debstub.Mode{NoHashHeader: true}, status: http.StatusOK, stored: 1},
		{name: "a broken signature without keys is stored", mode: debstub.Mode{BrokenSignature: true}, status: http.StatusOK, stored: 1, keyless: true},
		{name: "a Date twenty minutes ahead is refused without keys too", mode: debstub.Mode{Date: debstub.DateAhead}, status: http.StatusBadGateway, code: "deb_release_invalid", keyless: true},
	}
	e := newEnv(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			if err := e.stub.SetMode(c.mode); err != nil {
				t.Fatal(err)
			}
			repo := e.fresh(!c.keyless)
			a := e.get(repo, suitePath+"InRelease")
			if a.Status != c.status {
				t.Fatalf("%d %s", a.Status, a.Body)
			}
			if c.code != "" && a.Code(t) != c.code {
				t.Errorf("code = %s, want %s", a.Code(t), c.code)
			}
			if n := e.rows("deb_remote_releases", repo); n != c.stored {
				t.Errorf("stored release rows = %d, want %d", n, c.stored)
			}
		})
	}
	// Each refusal by a signature is counted, and its security event is written once for its repository (R-DEB-020, Q-DEB-146).
	refused := 0
	for _, c := range cases {
		if c.code == "deb_upstream_signature_invalid" {
			refused++
		}
	}
	m := e.r.Metrics(t)
	if n := seriesSum(m, "quader_deb_upstream_signature_failures_total{"); n != float64(refused) {
		t.Errorf("counted %v failed verifications, want %d:\n%s", n, refused, grepLines(m, "quader_deb_upstream_signature_failures_total"))
	}
	eventually(t, 30*time.Second, "the security events of the refused releases", func() bool {
		return e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'deb.upstream_signature_invalid'`) == int64(refused)
	})
}

// seriesSum adds the values of every line of a metrics text that starts with prefix.
func seriesSum(text, prefix string) float64 {
	var sum float64
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			if i := strings.LastIndexByte(l, ' '); i > 0 {
				v, _ := strconv.ParseFloat(l[i+1:], 64)
				sum += v
			}
		}
	}
	return sum
}

// A Release pair older than the floor is refused also while the object store takes no fills and the engine serves what it fetched
// without storing it (Q-DEB-173, H-2467): rFast's Release was never fetched, so its fetch during the outage is the engine's unstored
// document, which the record of the pair refuses by its Date.
func TestR_DEB_019_AnOlderReleaseDoesNotReplaceAVerifiedOneButReplacesAnUnverifiedOne(t *testing.T) {
	e := newEnvWith(t, envOptions{storeProxy: true})
	first := map[string][]byte{}
	for _, repo := range []string{rFast, rPlain} {
		a := e.get(repo, suitePath+"InRelease")
		if a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", repo, a.Status, a.Body)
		}
		first[repo] = a.Body
	}
	if err := e.stub.SetMode(debstub.Mode{Date: debstub.DateOlder}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond) // the period of rFast; rPlain keeps its 300 s, so it is changed by a stored copy below
	if a := e.get(rFast, suitePath+"InRelease"); a.Status != http.StatusOK || sum(a.Body) != sum(first[rFast]) {
		t.Errorf("the keyed remote served another release than the verified one: %d", a.Status)
	}
	if !strings.Contains(e.r.Metrics(t), "quader_deb_release_rollbacks_total") {
		t.Error("the rollback was not counted")
	}
	// The object store away: rFast's Release and Release.gpg, never fetched, are fetched and served without being stored; the pair
	// verifies, but its Date is older than the floor the InRelease set, so it is refused and nothing is recorded (Q-DEB-173, H-2467).
	e.store.SetDown(true)
	a := e.get(rFast, suitePath+"Release")
	e.store.SetDown(false)
	if a.Status != http.StatusBadGateway || a.Code(t) != "deb_release_invalid" {
		t.Errorf("the older Release during the outage: %d %s", a.Status, a.Body)
	}
	if !strings.Contains(e.r.Logs.String(), "a refreshed document is served and not stored") {
		t.Error("the Release was not served unstored: the test did not meet the outage")
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND document = 'Release'`, e.repoID(rFast)); n != 0 {
		t.Errorf("%d Release records", n)
	}
}

func TestR_DEB_019_ReleaseAndReleaseGpgAreOnePairAndVerifyBeforeTheyAreServed(t *testing.T) {
	e := newEnv(t)
	rel := e.get(rKeyed, suitePath+"Release")
	gpg := e.get(rKeyed, suitePath+"Release.gpg")
	if rel.Status != http.StatusOK || gpg.Status != http.StatusOK {
		t.Fatalf("Release %d, Release.gpg %d: %s %s", rel.Status, gpg.Status, rel.Body, gpg.Body)
	}
	if !strings.Contains(string(gpg.Body), "BEGIN PGP SIGNATURE") {
		t.Errorf("Release.gpg: %.60s", gpg.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND document = 'Release' AND verified_by IS NOT NULL`, e.repoID(rKeyed)); n != 1 {
		t.Errorf("the Release is recorded verified %d times", n)
	}
}

func TestR_DEB_019_APairThatDoesNotVerifyIsRefused(t *testing.T) {
	e := newEnv(t)
	if err := e.stub.SetMode(debstub.Mode{BrokenSignature: true}); err != nil {
		t.Fatal(err)
	}
	a := e.get(rKeyed, suitePath+"Release.gpg")
	if a.Status != http.StatusBadGateway || a.Code(t) != "deb_upstream_signature_invalid" {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND verified_by IS NOT NULL`, e.repoID(rKeyed)); n != 0 {
		t.Errorf("%d releases are recorded verified", n)
	}
}

func TestR_DEB_019_ASuiteTheUpstreamDoesNotHaveIsRecordedAbsent(t *testing.T) {
	e := newEnv(t)
	if err := e.stub.SetMode(debstub.Mode{NotFound: []string{"testing"}}); err != nil {
		t.Fatal(err)
	}
	if a := e.get(rAbsent, "dists/testing/InRelease"); a.Status != http.StatusNotFound {
		t.Fatalf("%d %s", a.Status, a.Body)
	}
	id := e.repoID(rAbsent)
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND dir = 'dists/testing' AND document = 'absent'`, id); n != 1 {
		t.Fatalf("absent records = %d", n)
	}
	// A later successful fetch deletes the record. It comes once the negative entry of the 404 has expired, after the not-found period of
	// the repository (2 s here, so that the test does not wait out the 60 s of the others).
	if err := e.stub.SetMode(debstub.Mode{}); err != nil {
		t.Fatal(err)
	}
	eventually(t, 20*time.Second, "the negative entry of 2 s to expire", func() bool {
		return e.get(rAbsent, "dists/testing/InRelease").Status == http.StatusOK
	})
	if n := e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND dir = 'dists/testing' AND document = 'absent'`, id); n != 0 {
		t.Errorf("the absent record stays: %d", n)
	}
}

func TestR_DEB_018_SigningKeyOfARemoteIsTheKeysOfTheUpstream(t *testing.T) {
	e := newEnv(t)
	a := e.get(rKeyed, "signing-key.asc")
	if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/pgp-keys" || !strings.Contains(string(a.Body), "BEGIN PGP PUBLIC KEY BLOCK") {
		t.Fatalf("%d %s %.40s", a.Status, a.Header.Get("Content-Type"), a.Body)
	}
	if b := e.get(rKeyed, "signing-key.asc", "If-None-Match", a.Header.Get("ETag")); b.Status != http.StatusNotModified {
		t.Errorf("conditional = %d", b.Status)
	}
	n := e.get(rPlain, "signing-key.asc")
	if n.Status != http.StatusNotFound || n.Code(t) != "deb_no_upstream_keys" {
		t.Errorf("a remote without keys = %d %s", n.Status, n.Body)
	}
}

// disabledAtTheSwitch switches deb.acceptExpiredReleases off while the remote is disabled, where no stored release can be read: the run takes
// every mark and succeeds. Once the remote is enabled its job verifies the stored suite within its date again, without a request to the
// upstream, and the release past its date is served no more.
func disabledAtTheSwitch(t *testing.T, e *denv, repo string) {
	get := func(suite string) int { return e.get(repo, "dists/"+suite+"/InRelease").Status }
	serve := func(suite, until string) {
		t.Helper()
		if err := e.stub.SetMode(debstub.Mode{ValidUntil: until}); err != nil {
			t.Fatal(err)
		}
		eventually(t, 5*time.Second, suite+" served", func() bool { return get(suite) == http.StatusOK })
	}
	e.patch(repo, map[string]any{"deb": map[string]any{"acceptExpiredReleases": true}})
	serve("testing", debstub.ValidUntilSixDays)
	serve("stable", debstub.ValidUntilPassed)
	e.patch(repo, map[string]any{"disabled": true})
	e.patch(repo, map[string]any{"deb": map[string]any{"acceptExpiredReleases": false}})
	id := e.repoID(repo)
	done := func() bool {
		return e.st.Number(`SELECT count(*) FROM job WHERE dedup_key = 'index:' || $1::bigint AND state <> 'succeeded'`, id) == 0
	}
	marks := func() string {
		return e.st.Text(`SELECT coalesce(string_agg(dir, ' ' ORDER BY dir), '') FROM deb_remote_releases WHERE repo_id = $1 AND verified_by IS NOT NULL`, id)
	}
	eventually(t, 10*time.Second, "the run over the disabled remote", done)
	if got := marks(); got != "" {
		t.Errorf("verified while the remote is disabled: %s", got)
	}
	e.stub.Reset()
	e.patch(repo, map[string]any{"disabled": false})
	eventually(t, 10*time.Second, "the suite within its date served after the enable", func() bool { return get("testing") == http.StatusOK })
	if n := e.stub.Counts().Total(); n != 0 {
		t.Errorf("the enable sent the upstream %d requests: %+v", n, e.stub.Counts().Entries)
	}
	if st := get("stable"); st != http.StatusBadGateway {
		t.Errorf("the release past its date after the enable: %d, want 502", st)
	}
	eventually(t, 10*time.Second, "the run after the enable", done)
	if got := marks(); got != "dists/testing" {
		t.Errorf("verified after the enable: %q, want the suite within its date alone", got)
	}
}

// TestR_DEB_019_ARemoteOfAnArchiveServesReleasesPastTheirValidUntil: a remote with keys refuses a release whose Valid-Until has passed, with
// the date and the setting that takes it. With deb.acceptExpiredReleases it serves the InRelease and the pair, and the repository carries the
// warning; a signature that does not verify is refused as before. Without the setting again the remote's job judges the dates of what is
// stored: the release past its date is served no more, the pair of it neither, and a suite within its date is served all the time, with its
// mark (Q-DEB-91000). In process, release documents of 6.5 KB, about 1 s past the stack.
func TestR_DEB_019_ARemoteOfAnArchiveServesReleasesPastTheirValidUntil(t *testing.T) {
	e := newEnv(t)
	set := func(repo string, on bool) string {
		t.Helper()
		st, _, raw := e.api(http.MethodPatch, reposPath+"/"+repo, map[string]any{"deb": map[string]any{"acceptExpiredReleases": on}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
		if st != http.StatusOK {
			t.Fatalf("acceptExpiredReleases %t: %d %s", on, st, raw)
		}
		return string(raw)
	}
	mode := func(m debstub.Mode) {
		t.Helper()
		if err := e.stub.SetMode(m); err != nil {
			t.Fatal(err)
		}
	}
	mode(debstub.Mode{ValidUntil: debstub.ValidUntilPassed})
	archive, broken := e.fresh(true), e.fresh(true)
	for _, doc := range []string{"InRelease", "Release"} {
		a := e.get(archive, suitePath+doc)
		if a.Status != http.StatusBadGateway || a.Code(t) != "deb_release_invalid" {
			t.Fatalf("%s: %d %s", doc, a.Status, a.Body)
		}
		for _, says := range []string{`"reason":"valid_until_passed"`, `"validUntil":"`, "The release of stable was valid until ", "(deb.acceptExpiredReleases)"} {
			if !strings.Contains(string(a.Body), says) {
				t.Errorf("%s: the refusal lacks %s: %s", doc, says, a.Body)
			}
		}
	}
	if raw := set(archive, true); !strings.Contains(raw, "deb_expired_releases_accepted") {
		t.Errorf("the answer carries no warning deb_expired_releases_accepted: %s", raw)
	}
	set(broken, true)
	// The replica that serves the read applies the change at its change note or its next poll (Q-REPO-606).
	eventually(t, 5*time.Second, "the release served", func() bool { return e.get(archive, suitePath+"InRelease").Status == http.StatusOK })
	for _, doc := range []string{"Release", "Release.gpg"} {
		if a := e.get(archive, suitePath+doc); a.Status != http.StatusOK {
			t.Errorf("%s with the setting: %d %s", doc, a.Status, a.Body)
		}
	}
	if v := e.verifiedBy(archive); v != e.fingerprint("a") {
		t.Errorf("the release is verified by %q, want the key a", v)
	}

	mode(debstub.Mode{ValidUntil: debstub.ValidUntilPassed, BrokenSignature: true})
	eventually(t, 5*time.Second, "the broken signature refused for itself", func() bool {
		a := e.get(broken, suitePath+"InRelease")
		return a.Status == http.StatusBadGateway && a.Code(t) == "deb_upstream_signature_invalid"
	})

	// A suite within its date beside the one past it.
	const current = "dists/testing/"
	mode(debstub.Mode{ValidUntil: debstub.ValidUntilSixDays})
	inDate := func(when string) {
		t.Helper()
		for _, doc := range []string{"InRelease", "Release"} {
			if a := e.get(archive, current+doc); a.Status != http.StatusOK {
				t.Fatalf("%s of the suite within its date, %s: %d %s", doc, when, a.Status, a.Body)
			}
		}
	}
	inDate("with the setting")
	mode(debstub.Mode{ValidUntil: debstub.ValidUntilPassed})

	// verified counts the stored documents of a suite that carry the mark of a key.
	verified := func(dir string) int64 {
		return e.st.Number(`SELECT count(*) FROM deb_remote_releases WHERE repo_id = $1 AND dir = $2 AND verified_by IS NOT NULL`, e.repoID(archive), dir)
	}
	set(archive, false)
	eventually(t, 10*time.Second, "the mark gone from the InRelease and the pair past their date", func() bool {
		inDate("while the job runs")
		if n := verified("dists/testing"); n != 2 {
			t.Fatalf("%d documents of the suite within its date are verified, want both", n)
		}
		return verified("dists/stable") == 0
	})
	inDate("after the job")
	eventually(t, 5*time.Second, "the release refused without the setting", func() bool {
		in, pair := e.get(archive, suitePath+"InRelease"), e.get(archive, suitePath+"Release")
		return in.Status == http.StatusBadGateway && pair.Status == http.StatusBadGateway && strings.Contains(string(pair.Body), "valid_until_passed")
	})
	t.Run("a remote that is disabled when the setting goes", func(t *testing.T) {
		e := e.at(t)
		disabledAtTheSwitch(t, e, e.fresh(true))
	})

	// The upstream down, nothing newer comes: the answer says why the stored release is not served.
	mode(debstub.Mode{Down: debstub.DownUnavailable})
	if a := e.get(archive, suitePath+"InRelease"); a.Status != http.StatusBadGateway || !strings.Contains(string(a.Body), "or its Valid-Until has passed") {
		t.Errorf("the stored release with the upstream down: %d %s", a.Status, a.Body)
	}
}
