//go:build integration

package vulnfindings

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/test/apkstub"
)

// R-VULN-015 (formats/alpine.md R-APK-023, Q-APK-11880): an apk package whose index row names no origin is fetched once and judged by the
// origin its own data names before its first client gets a byte: a blocked one answers 403 vulnerability_blocked, an accepted one comes from
// the stored item. A package whose row names its origin is refused before it is fetched, or streams.
//
// Integration, in process against the stack and the stub's tree of apk; four packages of 100 KiB, which is more than a small body the
// engine holds anyway; about 2 s.
func TestR_VULN_015_AnApkPackageWithoutAnOriginInItsIndexIsJudgedBeforeItsFirstByte(t *testing.T) {
	e := newEnv(t, `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS=["127.0.0.1/32"]`)
	stub, err := apkstub.New()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	data := make([]byte, 100<<10)
	rnd := rand.NewChaCha8([32]byte{})
	_, _ = rnd.Read(data)
	add := func(name, origin string, listed bool) apkstub.Package {
		t.Helper()
		p := apkstub.Package{Dir: apkstub.MainDir, Name: name, Version: "1.0-r0"}
		pkg := apktest.Build(apktest.Spec{Name: name, Version: p.Version, Arch: "x86_64", Origin: origin, Data: string(data)})
		if err := stub.Add(p, pkg, listed); err != nil {
			t.Fatal(err)
		}
		return p
	}
	const mal, clean = "quader-test-apk-mal", "quader-test-apk"
	unlistedMal, unlistedClean := add("libqtm", mal, false), add("libqta", clean, false)
	listedMal, listedClean := add("libqtn", mal, true), add("libqtb", clean, true)

	e.setComplete(apkkey.Ecosystem, true)
	e.addAdvisory(apkkey.Ecosystem, "MAL-2026-9401", "", "malicious", "critical")
	e.addAffected(apkkey.Ecosystem, "MAL-2026-9401", 0, "v3.25/"+mal, everyVersionRange, nil, true, nil)
	if a := e.st.Do(e.rep, http.MethodPost, "/api/v1/projects/it/repositories", e.adm, map[string]any{
		"key": "apk-stub", "class": "remote", "format": "apk", "remote": map[string]any{"url": srv.URL + "/"},
		"apk": map[string]any{"upstreamKeys": stub.KeyPEM("a")}, "vulnerabilities": map[string]any{"matchPublicAdvisories": "always"},
	}); a.Status != http.StatusCreated {
		t.Fatalf("create: %d %s", a.Status, a.Body)
	}

	for _, c := range []struct {
		name    string
		p       apkstub.Package
		blocked bool
		fetched int
		// stored says that the first answer is the stored item's, which carries its validators; a streamed one has none.
		stored bool
	}{
		{"a blocked package whose row names no origin", unlistedMal, true, 1, false},
		{"an accepted package whose row names no origin", unlistedClean, false, 1, true},
		{"a blocked package whose row names its origin", listedMal, true, 0, false},
		{"an accepted package whose row names its origin", listedClean, false, 1, false},
	} {
		t.Run("R-VULN-015 "+c.name, func(t *testing.T) {
			e := e.at(t)
			for i := range 2 {
				a := e.st.Do(e.rep, http.MethodGet, "/api/apk/it/apk-stub/"+c.p.File(), e.adm, nil)
				var p struct{ Code string }
				switch {
				case c.blocked && (a.Status != http.StatusForbidden || json.Unmarshal(a.Body, &p) != nil || p.Code != "vulnerability_blocked"):
					t.Fatalf("answer %d: %d with %d bytes, want 403 vulnerability_blocked", i+1, a.Status, len(a.Body))
				case !c.blocked && (a.Status != http.StatusOK || !bytes.Equal(a.Body, stub.File(c.p.File()))):
					t.Fatalf("answer %d: %d with %d bytes, want the package", i+1, a.Status, len(a.Body))
				case !c.blocked && i == 0 && (a.Header.Get("Last-Modified") != "") != c.stored:
					t.Errorf("the first answer comes from the stored item: %v, want %v", !c.stored, c.stored)
				}
			}
			if n := stub.Counts().Requests(http.MethodGet, "/"+c.p.File()); n != c.fetched {
				t.Errorf("the upstream was asked %d times, want %d", n, c.fetched)
			}
		})
	}
}
