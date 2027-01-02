//go:build integration

package apkremote

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/apkstub"
)

// tree is an upstream of one architecture directory, apkstub.MainDir, signed with a key of its own: its index lists every package
// without its maintainer, so that it can list one whose maintainer no line of an index holds.
type tree struct {
	key   string // the public key in PEM
	files map[string][]byte

	mu    sync.Mutex
	asked map[string]int
}

func newTree(t *testing.T, pkgs ...[]byte) *tree {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	u := &tree{key: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), files: map[string][]byte{}, asked: map[string]int{}}
	infos := make([]apkfile.Info, 0, len(pkgs))
	for _, b := range pkgs {
		p, err := apkfile.Read(bytes.NewReader(b), untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		i := p.Info
		i.Maintainer, i.FileSize = "", int64(len(b))
		infos = append(infos, i)
		u.files[apkstub.MainDir+"/"+i.Name+"-"+i.Version+".apk"] = b
	}
	var index bytes.Buffer
	if err := apkindex.Write(&index, "test", "x86_64", infos, []apkindex.Signer{{KeyName: "tree.rsa.pub", Key: k}}, nil); err != nil {
		t.Fatal(err)
	}
	u.files[apkstub.MainDir+"/APKINDEX.tar.gz"] = index.Bytes()
	return u
}

func (u *tree) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	u.mu.Lock()
	u.asked[p]++
	u.mu.Unlock()
	b, ok := u.files[p]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write(b)
}

// requests is how often the file p was asked for.
func (u *tree) requests(p string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.asked[p]
}

// record is what the remote holds of a package file beside its bytes: the facts of its row and its properties, the stamp left out.
func (e *env) record(repo, p string) string {
	e.t.Helper()
	return e.st.Text(`SELECT jsonb_build_object('description', k.description, 'url', k.url, 'license', k.license, 'origin', k.origin,
			'maintainer', k.maintainer, 'commit', k.commit, 'built', k.build_time, 'installed', k.installed_size, 'depends', k.depends,
			'provides', k.provides, 'path', k.path, 'arch', k.arch, 'identity', encode(k.identity, 'hex'))::text || ' ' ||
			(SELECT string_agg(x.key || '=' || x.value, ' ' ORDER BY x.key) FROM item_properties x WHERE x.item_id = i.id AND x.key <> 'apk.unreadBy')
		FROM apk_packages k JOIN items i ON i.id = k.item_id JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, p)
}

// TestR_APK_015_R_STOR_019_WhatARemoteRecordsOfAMarkedPackage: a package whose entry no index holds is served byte for byte
// and stored with what names it alone, every text and list of its row empty (Q-APK-16631); a later release reads the stored files again
// without the upstream, keeps the mark of this one and gives the row of one it reads by now what a fetch gives it (Q-STOR-8750).
//
// Integration, in process against the stack; one package of about 600 bytes and one of 1.2 KB whose maintainer is a line
// of 127 KiB.
func TestR_APK_015_R_STOR_019_WhatARemoteRecordsOfAMarkedPackage(t *testing.T) {
	const (
		repo   = "apk-marked"
		marked = apkstub.MainDir + "/libcrypto3-3.5.0-r0.apk"
		read   = apkstub.MainDir + "/libssl3-3.5.0-r0.apk"
	)
	pkg := func(name, maintainer string) []byte {
		return apktest.Build(apktest.Spec{
			Name: name, Version: "3.5.0-r0", Arch: "x86_64", Origin: "openssl", Depends: []string{"musl"},
			Info: []string{"maintainer = " + maintainer},
		})
	}
	u := newTree(t, pkg("libcrypto3", strings.Repeat("m", apkindex.MaxLineBytes)), pkg("libssl3", "Someone <someone@example.com>"))
	srv := httptest.NewServer(u)
	t.Cleanup(srv.Close)
	e := newEnv(t)
	if a := e.api(http.MethodPost, reposPath, map[string]any{
		"key": repo, "class": "remote", "format": "apk", "remote": map[string]any{"url": srv.URL + "/"}, "apk": map[string]any{"upstreamKeys": u.key},
	}); a.Status != http.StatusCreated {
		t.Fatalf("create %s: %d %s", repo, a.Status, a.Body)
	}
	for _, p := range []string{marked, read} {
		if a := e.get(repo, p); a.Status != http.StatusOK || !bytes.Equal(a.Body, u.files[p]) {
			t.Fatalf("%s: %d, %d bytes, want the upstream's %d", p, a.Status, len(a.Body), len(u.files[p]))
		}
	}

	t.Run("R-APK-015 a marked package has what names it alone", func(t *testing.T) {
		e := e.at(t)
		if got := e.st.Text(`SELECT concat_ws('|', k.description, k.url, k.license, k.maintainer, k.commit, k.build_time, k.provider_priority,
				k.depends::text, k.provides::text, k.install_if::text, k.replaces::text, k.origin, k.name, k.version, k.state)
			FROM apk_packages k JOIN repositories r ON r.id = k.repo_id WHERE r.key = $1 AND k.name = 'libcrypto3'`, repo); got !=
			"|||||0|0|{}|{}|{}|{}|openssl|libcrypto3|3.5.0-r0|live" {
			t.Errorf("the row of the marked package: %s", got)
		}
		if got := e.record(repo, marked); !strings.Contains(got, " apk.unread=payload_too_large") {
			t.Errorf("the marked package has no mark: %s", got)
		}
		if got := e.record(repo, read); strings.Contains(got, "apk.unread") || !strings.Contains(got, `"maintainer": "Someone`) {
			t.Errorf("the record of the package that is read: %s", got)
		}
		if a := e.api(http.MethodGet, "/api/v1/packages/"+view.ID("apk", "libcrypto3")+"/versions/3.5.0-r0", nil); a.Status != http.StatusOK {
			t.Errorf("the page of the marked package: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-STOR-019 the stored files are read a second time", func(t *testing.T) {
		e := e.at(t)
		fetched, unread := e.record(repo, read), e.record(repo, marked)
		e.st.Exec(`UPDATE apk_packages k SET description = '', url = '', license = '', maintainer = '', build_time = 0, depends = '{}'
			FROM repositories r WHERE r.id = k.repo_id AND r.key = $1 AND k.name = 'libssl3'`, repo)
		if e.record(repo, read) == fetched {
			t.Fatal("the row does not stand as an older release left it")
		}
		out := e.st.ReadAgain(e.r, e.admin, repo, "apk.", read, marked)
		if out[read] != "taken" || out[marked] != "unread" {
			t.Errorf("the outcomes of the second read: %v, want taken and unread", out)
		}
		if got := e.record(repo, read); got != fetched {
			t.Errorf("after the second read: %s\nwant what the fetch left: %s", got, fetched)
		}
		if got := e.record(repo, marked); got != unread {
			t.Errorf("the marked package after the second read: %s\nwant %s", got, unread)
		}
		if n, m := u.requests(read), u.requests(marked); n != 1 || m != 1 {
			t.Errorf("the upstream was asked %d and %d times for the packages, want once each", n, m)
		}
	})
}
