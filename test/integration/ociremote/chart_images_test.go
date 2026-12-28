//go:build integration

package ociremote

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// chartNaming is a chart archive of a few hundred bytes whose annotation names the images, one name per image: i0, i1, …
func chartNaming(t *testing.T, name string, images ...string) []byte {
	t.Helper()
	var text strings.Builder
	text.WriteString("apiVersion: v2\nname: " + name + "\nversion: 1.0.0\nannotations:\n  artifacthub.io/images: |\n")
	for _, img := range images {
		text.WriteString("    - image: " + img + "\n")
	}
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name + "/Chart.yaml", Mode: 0o644, Size: int64(text.Len()), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte(text.String()))
	if tw.Close() != nil || gz.Close() != nil {
		t.Fatal("the archive")
	}
	return b.Bytes()
}

// pushTag pushes an image of one config of a few bytes under a tag, as a client does, and returns its digest.
func (e *renv) pushTag(r *testenv.Replica, repo, name, tag, seed string) string {
	e.t.Helper()
	digest := func(b []byte) string { s := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(s[:]) }
	config := []byte(`{"architecture":"amd64","os":"linux","seed":"` + seed + `"}`)
	manifest, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json", "layers": []any{},
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(config), "size": len(config)},
	})
	base := "/v2/" + testenv.DefaultProject + "/" + repo + "/" + name
	tok := e.registryToken(r, e.admin, repo, name, "pull,push")
	if a := e.st.Do(r, http.MethodPost, base+"/blobs/uploads/?digest="+digest(config), tok, config, "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
		e.t.Fatalf("the config of %s: %d %s", name, a.Status, a.Body)
	}
	if a := e.st.Do(r, http.MethodPut, base+"/manifests/"+tag, tok, manifest, "Content-Type", "application/vnd.oci.image.manifest.v1+json"); a.Status != http.StatusCreated {
		e.t.Fatalf("push %s:%s: %d %s", name, tag, a.Status, a.Body)
	}
	return digest(manifest)
}

// TestR_HELM_022_AChartsImagesLeadToTheVersionsHeldHere: the images a chart in a Helm repository names, resolved by the read of its
// version: at the installation's own address the repository itself, a virtual one through its member, a digest after its tag moved the
// version that has the digest now; a short name of Docker Hub and the stub's own address through the remotes that cached them; and
// nothing for an image nobody fetched, for one of the same name in another registry and for one in a repository the caller may not
// read, which are answered alike. Each held image carries its grade's state. Integration, area ociremote (the one environment with
// remotes and a registry behind them), one web replica, one chart and four images of a few hundred bytes, about 4 s.
func TestR_HELM_022_AChartsImagesLeadToTheVersionsHeldHere(t *testing.T) {
	e := newEnv(t, options{})
	const own = testenv.DefaultHost + "/" + testenv.DefaultProject + "/"
	e.st.Repository("charts", "local", "helm", "")
	e.st.Repository("images", "local", "oci", "{}")
	e.st.Repository("secret", "local", "oci", "{}")
	e.st.Repository("all", "virtual", "oci", "{}")
	e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id) SELECT v.id, 0, m.id FROM repositories v, repositories m
		WHERE v.key = 'all' AND m.key = 'images'`)
	carol := e.st.User("carol")
	e.st.Policy("chart-readers", []string{"read"}, []string{"charts", "images", "all", rAnon, rHub}, carol)
	tokC := e.st.Token(carol, scope.Default())
	web := e.start(1)[0]

	first := e.pushTag(web, "images", "acme/web", "1.0.0", "first")
	e.pushTag(web, "images", "acme/web", "1.1.0", "second")
	e.pushTag(web, "secret", "acme/api", "2.0.0", "secret")
	e.pull(web, rHub, "library/nginx", "1")
	e.pull(web, rAnon, "library/alpine", "3")
	stub, err := url.Parse(e.run.URL)
	if err != nil {
		t.Fatal(err)
	}
	named := []struct{ image, held, asAdmin string }{
		{own + "images/acme/web:1.1.0", "it/images acme/web 1.1.0", ""},
		{own + "all/acme/web:1.0.0", "it/images acme/web 1.0.0", ""},
		{own + "images/acme/web:1.1.0@" + first, "it/images acme/web 1.0.0", ""},
		{own + "images/acme/web@" + first, "it/images acme/web 1.0.0", ""},
		{own + "secret/acme/api:2.0.0", "", "it/secret acme/api 2.0.0"},
		{own + "images/acme/web:9.9.9", "", ""},
		{"nginx:1", "it/" + rHub + " library/nginx 1", ""},
		{"docker.io/library/nginx:2", "", ""},
		{stub.Host + "/library/alpine:3", "it/" + rAnon + " library/alpine 3", ""},
		{"ghcr.io/library/nginx:1", "", ""},
		{"docker.io/acme/web:1.1.0", "", ""},
		{"{{ .Values.image }}", "", ""},
	}
	var texts []string
	for _, n := range named {
		texts = append(texts, "\""+n.image+"\"")
	}
	path := "/files/" + testenv.DefaultProject + "/charts/charts/gateway/gateway-1.0.0.tgz"
	if a := e.st.Do(web, http.MethodPut, path, e.admin, chartNaming(t, "gateway", texts...), "Content-Type", "application/octet-stream"); a.Status != http.StatusCreated {
		t.Fatalf("the chart: %d %s", a.Status, a.Body)
	}

	type held struct {
		PackageID          string `json:"packageId"`
		Key                string `json:"key"`
		Version            string `json:"version"`
		Repository         string `json:"repository"`
		VulnerabilityGrade *struct {
			State string `json:"state"`
		} `json:"vulnerabilityGrade"`
	}
	read := func(token string) []string {
		t.Helper()
		a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+view.ID("helm", "gateway")+"/versions/1.0.0/images", token, nil)
		var body struct {
			Items []struct {
				Image string `json:"image"`
				Held  *held  `json:"held"`
			} `json:"items"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &body) != nil || len(body.Items) != len(named) {
			t.Fatalf("the images: %d %s", a.Status, a.Body)
		}
		out := make([]string, len(named))
		for i, it := range body.Items {
			if it.Image != named[i].image {
				t.Errorf("image %d is %q, want %q", i, it.Image, named[i].image)
			}
			if it.Held == nil {
				continue
			}
			out[i] = it.Held.Repository + " " + it.Held.Key + " " + it.Held.Version
			if it.Held.PackageID != view.ID("oci", it.Held.Key) {
				t.Errorf("%s: the package %q", it.Image, it.Held.PackageID)
			}
			if it.Held.VulnerabilityGrade == nil || it.Held.VulnerabilityGrade.State == "" {
				t.Errorf("%s: no grade: %s", it.Image, a.Body)
			}
		}
		return out
	}
	forCarol, forAdmin := read(tokC), read(e.admin)
	for i, n := range named {
		if forCarol[i] != n.held {
			t.Errorf("carol, %s: %q, want %q", n.image, forCarol[i], n.held)
		}
		if want := n.held + n.asAdmin; forAdmin[i] != want {
			t.Errorf("the administrator, %s: %q, want %q", n.image, forAdmin[i], want)
		}
	}
	// A version the caller may not read is answered as every read of a version answers it, and an image names none.
	if a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+view.ID("helm", "gateway")+"/versions/1.0.0/images", e.reader, nil); a.Status != http.StatusNotFound {
		t.Errorf("a reader of no chart: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(web, http.MethodGet, "/api/v1/packages/"+view.ID("oci", "acme/web")+"/versions/1.0.0/images", tokC, nil); a.Status != http.StatusOK ||
		strings.TrimSpace(string(a.Body)) != `{"items":[]}` {
		t.Errorf("the images of an image: %d %s", a.Status, a.Body)
	}
}
