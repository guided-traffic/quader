//go:build integration

package vulnfindings

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-VULN-015 (formats/rpm.md R-RPM-027, Q-RPM-9830): a package no parsed row names yet is not refused on the version of its file name, which
// states no epoch: it is fetched once, stored under its header's version and judged by it before its first client gets a byte. The fixed one
// is served from the stored item, the affected one answers 403 vulnerability_blocked and stays stored.
//
// Integration, in process against the stack; the upstream's host is dialled at a server of the test, so no name is resolved; two packages of
// 100 KiB, which is more than a small body the engine holds anyway; about 2 s.
func TestR_VULN_015_AnRPMPackageNoRowNamesIsJudgedByItsHeadersVersionBeforeItsFirstByte(t *testing.T) {
	data := make([]byte, 100<<10)
	rnd := rand.NewChaCha8([32]byte{})
	_, _ = rnd.Read(data)
	const name = "quader-test-epoch"
	file := func(version string) string { return "Packages/q/" + name + "-" + version + "-1.el9.x86_64.rpm" }
	files, asked := map[string][]byte{}, map[string]int{}
	for _, v := range []string{"1.0", "0.9"} {
		files["/"+file(v)] = rpmtest.Build(rpmtest.Spec{Name: name, Version: v, Release: "1.el9", Arch: "x86_64", Epoch: 2, HasEpoch: true, Payload: data})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		asked[r.URL.Path]++
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	at, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	st := testenv.NewStack(t, testenv.StackOptions{Name: "vulnfind"})
	rita := st.User("rita")
	st.Bind("admin", rita)
	e := &env{t: t, st: st, adm: st.Token(rita, scope.Scope{Inherit: true, Admin: true})}
	st.Repository("rpm-rocky", "remote", "rpm", remoteCfg("http://dl.rockylinux.org/", `{"matchPublicAdvisories":"always"}`))
	e.setComplete(rpmkey.RockyLinux, true)
	e.addAdvisory(rpmkey.RockyLinux, "MAL-2026-9403", "", "malicious", "critical")
	e.addAffected(rpmkey.RockyLinux, "MAL-2026-9403", 0, "9/"+name, fixedRange("ECOSYSTEM", "2:1.0-1.el9"), nil, false, nil)
	e.rep = st.Start(t, testenv.ReplicaOptions{
		Name: "rep-a", Role: "all", DialOverride: map[string]string{"dl.rockylinux.org:80": at.Host},
		Env: []string{`QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`},
	})

	for _, c := range []struct {
		name, version string
		blocked       bool
	}{
		{"the fixed version is served", "1.0", false},
		{"the affected version is refused", "0.9", true},
	} {
		t.Run("R-VULN-015 "+c.name, func(t *testing.T) {
			e := e.at(t)
			p := file(c.version)
			for i := range 2 {
				a := e.st.Do(e.rep, http.MethodGet, "/api/rpm/it/rpm-rocky/"+p, e.adm, nil)
				switch {
				case c.blocked && (a.Status != http.StatusForbidden || !bytes.HasPrefix(a.Body, []byte("vulnerability_blocked: "))):
					t.Errorf("answer %d: %d with %d bytes, want 403 vulnerability_blocked", i+1, a.Status, len(a.Body))
				case !c.blocked && (a.Status != http.StatusOK || !bytes.Equal(a.Body, files["/"+p])):
					t.Errorf("answer %d: %d %.200s, want the package", i+1, a.Status, a.Body)
				case !c.blocked && a.Header.Get("Last-Modified") == "":
					t.Errorf("answer %d does not come from the stored item", i+1)
				}
			}
			if n := asked["/"+p]; n != 1 {
				t.Errorf("the upstream was asked %d times, want once", n)
			}
			want := map[bool]int64{true: 1}[c.blocked]
			if got := e.findings("rpm-rocky", name, "2:"+c.version+"-1.el9", ""); got != want {
				t.Errorf("the stored version has %d findings, want %d", got, want)
			}
		})
	}
	var stored []string
	if err := json.Unmarshal([]byte(st.Text(`SELECT json_agg(pv.version ORDER BY pv.version)::text FROM package_versions pv
		JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id WHERE r.key = 'rpm-rocky'`)), &stored); err != nil || len(stored) != 2 {
		t.Errorf("stored %q (%v), want both versions with their epoch", stored, err)
	}
}
