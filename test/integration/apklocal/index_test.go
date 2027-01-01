//go:build integration

package apklocal

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const indexDir = "v3.25/main/x86_64"

func (e *env) api(path string) string {
	return "/api/v1/projects/" + project + "/repositories/" + repo + path
}

// dirSeq reads a directory's change_seq; 0 for a directory without a row.
func (e *env) dirSeq(dir string) int64 {
	e.t.Helper()
	return e.st.Number(`SELECT COALESCE(max(d.change_seq), 0) FROM apk_index_dirs d JOIN repositories r ON r.id = d.repo_id
		WHERE r.key = $1 AND d.dir = $2`, repo, dir)
}

// indexDelay is apk.index_delay as the stack's replicas read it from their environment.
func (e *env) indexDelay() time.Duration {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	return loaded.Config.Apk.IndexDelay
}

// unit is a directory as the shared index state answers it (R-API-090).
type unit struct {
	Unit         string   `json:"unit"`
	ChangeSeq    int64    `json:"changeSeq"`
	PublishedSeq int64    `json:"publishedSeq"`
	Generation   int64    `json:"generation"`
	State        string   `json:"state"`
	Reason       string   `json:"reason"`
	SignedBy     []string `json:"signedBy"`
	Apk          *struct {
		Packages int64 `json:"packages"`
	} `json:"apk"`
}

// waitDir reads the index state with waitFor until the directory published its current change_seq and returns its unit. A read the
// handler's bound cut is asked again.
func (e *env) waitDir(dir string) unit {
	e.t.Helper()
	seq := e.dirSeq(dir)
	for range 20 {
		a, _ := e.st.DoSetup(e.r, http.MethodGet, e.api("/index?waitFor="+dir+":"+strconv.FormatInt(seq, 10)), e.tokC, nil)
		if a.Status != http.StatusOK {
			e.t.Fatalf("index state = %d %s", a.Status, a.Body)
		}
		var body struct{ Units []unit }
		if err := json.Unmarshal(a.Body, &body); err != nil {
			e.t.Fatal(err)
		}
		for _, u := range body.Units {
			if u.Unit == dir && u.PublishedSeq >= seq {
				return u
			}
			if u.Unit == dir && u.State == "failed" {
				e.t.Fatalf("%s failed: %+v", dir, u)
			}
		}
	}
	e.t.Fatalf("%s did not publish change %d", dir, seq)
	return unit{}
}

// primaryKey gives the repository its first signing key. The stack seeds the repository by SQL, so the creation hook that generates
// the key did not run: a generated next key is promoted, which a repository without a primary allows (R-APK-012).
func (e *env) primaryKey() {
	e.t.Helper()
	keys := e.api("/signing-keys")
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"generate": true}); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("create the first key: %d %s", a.Status, a.Body)
	}
	if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(e.t, a, cut, "signing_key_state") {
		e.t.Fatalf("promote the first key: %d %s", a.Status, a.Body)
	}
}

// remove deletes a package of the directory through the items API.
func (e *env) remove(name string) {
	e.t.Helper()
	p := "/items?path=" + url.QueryEscape(indexDir+"/"+name)
	if a := e.st.Do(e.r, http.MethodDelete, e.api(p), e.tokA, nil); a.Status != http.StatusNoContent {
		e.t.Fatalf("delete %s = %d %s", name, a.Status, a.Body)
	}
}

// keys reads -/keys/ and every key file it names, as the setup's key command does (R-APK-011).
func (e *env) keys() (names []string, pubs []*rsa.PublicKey) {
	e.t.Helper()
	list := e.get(e.tokC, "-/keys/")
	if list.Status != http.StatusOK || list.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		e.t.Fatalf("-/keys/ = %d %s", list.Status, list.Body)
	}
	for _, n := range strings.Fields(string(list.Body)) {
		a := e.get(e.tokC, "-/keys/"+n)
		if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/x-pem-file" || a.Header.Get("ETag") == "" {
			e.t.Fatalf("-/keys/%s = %d %v", n, a.Status, a.Header)
		}
		block, _ := pem.Decode(a.Body)
		if block == nil || block.Type != "PUBLIC KEY" {
			e.t.Fatalf("-/keys/%s is no PEM public key: %s", n, a.Body)
		}
		pub, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			e.t.Fatal(err)
		}
		names, pubs = append(names, n), append(pubs, pub.(*rsa.PublicKey))
	}
	return names, pubs
}

// indexes reads both indexes of a directory and checks that each verifies with every key alone.
func (e *env) indexes(dir string, pubs []*rsa.PublicKey) (v2 *apkindex.Index, v3 *adb.Index) {
	e.t.Helper()
	a2, a3 := e.get(e.tokC, dir+"/APKINDEX.tar.gz"), e.get(e.tokC, dir+"/Packages.adb")
	if a2.Status != http.StatusOK || a3.Status != http.StatusOK {
		e.t.Fatalf("the indexes of %s = %d, %d", dir, a2.Status, a3.Status)
	}
	var err error
	if v2, err = apktest.ReadIndexV2(a2.Body); err != nil {
		e.t.Fatalf("APKINDEX.tar.gz: %v", err)
	}
	if v3, err = apktest.ReadIndexV3(a3.Body); err != nil {
		e.t.Fatalf("Packages.adb: %v", err)
	}
	for i, k := range pubs {
		if _, _, err := v2.Verify([]*rsa.PublicKey{k}); err != nil {
			e.t.Errorf("APKINDEX.tar.gz does not verify with key %d alone: %v", i, err)
		}
		if _, err := v3.Verify([]crypto.PublicKey{k}); err != nil {
			e.t.Errorf("Packages.adb does not verify with key %d alone: %v", i, err)
		}
	}
	return v2, v3
}

func names[T any](pkgs []T, name func(T) string) []string {
	out := make([]string, len(pkgs))
	for i, p := range pkgs {
		out[i] = name(p)
	}
	slices.Sort(out)
	return out
}

// TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys: a v2 and a v3 package uploaded together are listed by
// one build (the case is skipped, after its other checks, when the uploads took apk.index_delay or longer), the v2 one by both indexes
// and the v3 one by Packages.adb alone, and both indexes verify with the listed key in Go's crypto/rsa; a reader of one package reads its
// file but no index; the key list asks for read; a reindex rebuilds a directory whose generated items are gone; a next key co-signs both
// indexes, each verifying with either key; on an endpoint whose rule exposes libfoo below 2 both indexes of a directory list libfoo
// 1.0-r0 alone and verify with each key, the hidden files answer 404 (R-APK-025); a delete drops a package and the last one the
// directory's indexes (R-APK-006 to R-APK-012). One installation, two packages of 0.6 and 4.8 KB and three of about 575 bytes, two RSA
// keys of 4096 bits.
func TestR_APK_006_R_APK_009_R_APK_011_R_APK_012_TheIndexesFollowTheRowsAndTheKeys(t *testing.T) {
	e := newEnv(t)
	e.primaryKey()
	v3pkg, err := os.ReadFile("../../../internal/formats/apk/adb/testdata/464xlat-13.apk")
	if err != nil {
		t.Fatal(err)
	}
	v2pkg := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Origin: "foo"})

	t.Run("two uploads are one build of both indexes, signed by the listed key", func(t *testing.T) {
		e := e.at(t)
		// The build waits apk.index_delay after the directory's first change (R-APK-009): the two uploads are one build only when the
		// second commits within it. From the first request's start to the second's answer bounds the time between their commits.
		delay := e.indexDelay()
		start := time.Now()
		status(t, e.put(e.tokA, indexDir+"/libfoo-1.0-r0.apk", v2pkg), http.StatusCreated, "")
		up := e.put(e.tokA, indexDir+"/464xlat-13.apk", v3pkg)
		apart := time.Since(start)
		status(t, up, http.StatusCreated, "")
		var answer struct {
			Directory string
			ChangeSeq int64
		}
		if err := json.Unmarshal(up.Body, &answer); err != nil || answer.Directory != indexDir || answer.ChangeSeq != e.dirSeq(indexDir) {
			t.Errorf("the upload answers %s, want the directory and its change_seq %d", up.Body, e.dirSeq(indexDir))
		}
		u := e.waitDir(indexDir)
		if u.State != "current" || len(u.SignedBy) != 1 || u.Apk == nil || u.Apk.Packages != 2 {
			t.Errorf("the directory's state %+v, want current, one signer, two packages (R-APK-022)", u)
		}
		if apart < delay && u.Generation != 1 {
			t.Errorf("the uploads, %v apart within apk.index_delay %v, made generation %d, want one build", apart, delay, u.Generation)
		}
		keyNames, pubs := e.keys()
		if len(keyNames) != 1 || !strings.HasPrefix(keyNames[0], repo+"-") || !strings.HasSuffix(keyNames[0], ".rsa.pub") {
			t.Fatalf("the key list is %v", keyNames)
		}
		v2, v3 := e.indexes(indexDir, pubs)
		if got := names(v2.Packages, func(p apkfile.Info) string { return p.Name }); !slices.Equal(got, []string{"libfoo"}) {
			t.Errorf("APKINDEX.tar.gz lists %v", got)
		}
		if got := names(v3.Packages, func(p apkfile.Info) string { return p.Name }); !slices.Equal(got, []string{"464xlat", "libfoo"}) {
			t.Errorf("Packages.adb lists %v", got)
		}
		if v2.Description != project+"/"+repo+" v3.25/main" || len(v2.Signatures) != 1 || v2.Signatures[0].KeyName != keyNames[0] {
			t.Errorf("APKINDEX.tar.gz: description %q, signatures %+v", v2.Description, v2.Signatures)
		}
		if v3.PkgnameSpec != "x86_64/${name}-${version}.apk" {
			t.Errorf("Packages.adb: pkgname-spec %q", v3.PkgnameSpec)
		}
		again := e.send(http.MethodGet, base+indexDir+"/APKINDEX.tar.gz", e.tokC, nil)
		if lm := again.Header.Get("Last-Modified"); lm == "" {
			t.Errorf("the index carries no Last-Modified: %v", again.Header)
		}
		// A signed index is refused whole to a caller whose read depends on the package, and the refusal names no package
		// (authorization.md Q-AUTHZ-457); the package the caller reads is served.
		for _, p := range []string{indexDir + "/APKINDEX.tar.gz", indexDir + "/Packages.adb"} {
			a := e.get(e.tokN, p)
			if a.Status != http.StatusNotFound || bytes.Contains(a.Body, []byte("libfoo")) || bytes.Contains(a.Body, []byte("464xlat")) {
				t.Errorf("%s for a reader of libfoo alone: %d %s, want 404 naming no package", p, a.Status, a.Body)
			}
		}
		status(t, e.get(e.tokN, indexDir+"/libfoo-1.0-r0.apk"), http.StatusOK, "")
		status(t, e.get(e.tokN, indexDir+"/464xlat-13.apk"), http.StatusNotFound, "")
		if apart >= delay {
			t.Skipf("the uploads took %v, not within apk.index_delay %v: this run does not show that they are one build", apart, delay)
		}
	})

	t.Run("the keys ask for read", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("", "-/keys/"); a.Status != http.StatusUnauthorized && a.Status != http.StatusNotFound {
			t.Errorf("an anonymous key list = %d", a.Status)
		}
		if a := e.get("", indexDir+"/APKINDEX.tar.gz"); a.Status != http.StatusUnauthorized && a.Status != http.StatusNotFound {
			t.Errorf("an anonymous index = %d", a.Status)
		}
	})

	t.Run("a reindex rebuilds a directory whose generated items are gone", func(t *testing.T) {
		e := e.at(t)
		e.st.Exec(`DELETE FROM items i USING repositories r WHERE r.id = i.repo_id AND r.key = $1 AND i.path = ANY($2)`,
			repo, []string{indexDir + "/APKINDEX.tar.gz", indexDir + "/Packages.adb"})
		status(t, e.get(e.tokC, indexDir+"/APKINDEX.tar.gz"), http.StatusNotFound, "")
		a := e.st.Do(e.r, http.MethodPost, e.api("/reindex"), e.admin, nil)
		if a.Status != http.StatusAccepted {
			t.Fatalf("reindex = %d %s", a.Status, a.Body)
		}
		deadline := time.Now().Add(30 * time.Second)
		for e.get(e.tokC, indexDir+"/APKINDEX.tar.gz").Status != http.StatusOK {
			if time.Now().After(deadline) {
				t.Fatal("the reindex did not publish the indexes again")
			}
			time.Sleep(250 * time.Millisecond)
		}
		_, pubs := e.keys()
		e.indexes(indexDir, pubs)
	})

	t.Run("a next key co-signs both indexes", func(t *testing.T) {
		e := e.at(t)
		// What is asserted is the co-signing, not how long a key takes: the key is asked for as primaryKey asks for the first.
		a, cut := e.st.DoSetup(e.r, http.MethodPost, e.api("/signing-keys"), e.admin, map[string]any{"generate": true})
		if !testenv.SetupDone(t, a, cut, "signing_key_state") {
			t.Fatalf("the next key = %d %s", a.Status, a.Body)
		}
		u := e.waitDir(indexDir)
		keyNames, pubs := e.keys()
		if len(keyNames) != 2 || len(u.SignedBy) != 2 {
			t.Fatalf("keys %v, signed by %v", keyNames, u.SignedBy)
		}
		v2, _ := e.indexes(indexDir, pubs)
		if len(v2.Signatures) != 2 || v2.Signatures[0].KeyName != keyNames[0] || v2.Signatures[1].KeyName != keyNames[1] {
			t.Errorf("APKINDEX.tar.gz is signed by %+v, want %v in that order", v2.Signatures, keyNames)
		}
	})

	t.Run("R-APK-025 an endpoint with rules serves the indexes cut to what it exposes, signed by the repository's keys", func(t *testing.T) {
		e := e.at(t)
		const dir = "v3.25/community/x86_64"
		for _, p := range [][2]string{{"libfoo", "1.0-r0"}, {"libfoo", "2.0-r0"}, {"libbar", "1.0-r0"}} {
			status(t, e.put(e.tokA, dir+"/"+p[0]+"-"+p[1]+".apk", apktest.Package(p[0], p[1], "x86_64")), http.StatusCreated, "")
		}
		e.waitDir(dir)
		sa := e.st.ServiceAccount("customer-acme")
		e.st.Policy("apk-customer", []string{"read"}, []string{repo}, sa)
		tok := e.st.Token(sa, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := `{"name":"libfoo-below-2","repository":"` + project + "/" + repo + `","packages":{"include":["libfoo"]},"versions":{"range":"<2"}}`
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer {
			t.Helper()
			return e.customers(tok, p, "Quader-Authz-Min-Epoch", epoch)
		}
		keyNames, pubs := e.keys()
		if list := customers("-/keys/"); list.Status != http.StatusOK || strings.Join(strings.Fields(string(list.Body)), " ") != strings.Join(keyNames, " ") {
			t.Fatalf("-/keys/ on customers = %d %s, want %v", list.Status, list.Body, keyNames)
		}
		a2, a3 := customers(dir+"/APKINDEX.tar.gz"), customers(dir+"/Packages.adb")
		if a2.Status != http.StatusOK || a3.Status != http.StatusOK {
			t.Fatalf("the indexes on customers = %d %s, %d %s", a2.Status, a2.Body, a3.Status, a3.Body)
		}
		v2, err := apktest.ReadIndexV2(a2.Body)
		if err != nil {
			t.Fatal(err)
		}
		v3, err := apktest.ReadIndexV3(a3.Body)
		if err != nil {
			t.Fatal(err)
		}
		entries := func(es []apkfile.Info) []string {
			return names(es, func(p apkfile.Info) string { return p.Name + "-" + p.Version })
		}
		if got2, got3 := entries(v2.Packages), entries(v3.Packages); !slices.Equal(got2, []string{"libfoo-1.0-r0"}) || !slices.Equal(got3, got2) {
			t.Errorf("the indexes on customers list %v and %v, want libfoo-1.0-r0 alone", got2, got3)
		}
		for i, k := range pubs {
			if _, _, err := v2.Verify([]*rsa.PublicKey{k}); err != nil {
				t.Errorf("the cut APKINDEX.tar.gz does not verify with key %d alone: %v", i, err)
			}
			if _, err := v3.Verify([]crypto.PublicKey{k}); err != nil {
				t.Errorf("the cut Packages.adb does not verify with key %d alone: %v", i, err)
			}
		}
		if all, _ := e.indexes(dir, pubs); len(all.Packages) != 3 {
			t.Errorf("the default endpoint's index lists %d packages, want 3", len(all.Packages))
		}
		status(t, customers(dir+"/libfoo-1.0-r0.apk"), http.StatusOK, "")
		for _, p := range []string{dir + "/libfoo-2.0-r0.apk", dir + "/libbar-1.0-r0.apk"} {
			if a := customers(p); a.Status != http.StatusNotFound {
				t.Errorf("%s on customers = %d, want 404", p, a.Status)
			}
		}
	})

	t.Run("a delete drops the package and the last one the indexes", func(t *testing.T) {
		e := e.at(t)
		e.remove("libfoo-1.0-r0.apk")
		e.waitDir(indexDir)
		_, pubs := e.keys()
		v2, v3 := e.indexes(indexDir, pubs)
		if len(v2.Packages) != 0 || len(v3.Packages) != 1 || v3.Packages[0].Name != "464xlat" {
			t.Errorf("after the delete: v2 %d packages, v3 %+v", len(v2.Packages), v3.Packages)
		}
		e.remove("464xlat-13.apk")
		deadline := time.Now().Add(30 * time.Second)
		for e.get(e.tokC, indexDir+"/Packages.adb").Status != http.StatusNotFound || e.dirSeq(indexDir) != 0 {
			if time.Now().After(deadline) {
				t.Fatal("the directory without packages keeps its indexes")
			}
			time.Sleep(250 * time.Millisecond)
		}
		status(t, e.get(e.tokC, indexDir+"/APKINDEX.tar.gz"), http.StatusNotFound, "")
	})
}
