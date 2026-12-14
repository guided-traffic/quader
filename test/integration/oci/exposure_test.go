//go:build integration

package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The endpoint with exposure rules of R-OCI-057 on the installation of TestProtocol: customers, with a listener and a host of its own on
// every replica, which accepts the service account tokens bound to it (R-EP-010).
const (
	customersHost     = "registry.acme.test"
	customersEndpoint = `{"customers":{"listen":"127.0.0.1:0","base_url":"https://` + customersHost + `","surface":["packages"]}}`
)

// exposurePeople is the service account of the customer: it reads and deploys in the local repository and the virtual one over it,
// with a token bound to customers.
func exposurePeople(p *proto) {
	acme := p.st.ServiceAccount("customer-acme")
	p.st.Policy("p-customer-acme", []string{"read", "deploy"}, []string{repoLocal, repoVirt}, acme)
	p.quaderToken["customer-acme"] = p.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
}

// exposureRules: R-OCI-057. A rule on customers exposes expo/app of the local repository from 1.0 below 2: the tags list names 1.0 and
// neither 2.0 nor the signature tag of 2.0; 2.0's manifest and layer by digest answer 404 as what does not exist, 1.0's are served with
// its referrer, which the referrers list names; the catalog names expo/app alone; a push answers 403 DENIED. Through the default endpoint
// 2.0 is served. Manifests of bytes on the installation of TestProtocol.
func exposureRules(t *testing.T, p *proto) {
	pusher := p.as("pusher")
	const name = "expo/app"
	one, two := newImage("expo-1.0"), newImage("expo-2.0")
	want(t, p.pushImage(pusher, repoLocal, name, "1.0", one), http.StatusCreated, "")
	want(t, p.pushImage(pusher, repoLocal, name, "2.0", two), http.StatusCreated, "")
	empty := []byte("{}")
	want(t, p.uploadBlob(p.next(), pusher, repoLocal, name, empty), http.StatusCreated, "")
	signature := func(subject image) []byte {
		return fmt.Appendf(nil, `{"schemaVersion":2,"mediaType":%q,"artifactType":"application/vnd.dev.cosign.artifact.sig.v1+json",`+
			`"config":{"mediaType":"application/vnd.oci.empty.v1+json","digest":%q,"size":2},"layers":[{"mediaType":"application/vnd.oci.empty.v1+json","digest":%q,"size":2}],`+
			`"subject":{"mediaType":%q,"digest":%q,"size":%d}}`, manifestType, digestOf(empty), digestOf(empty), manifestType, subject.digest(), len(subject.manifest))
	}
	referrer := signature(one)
	want(t, p.putManifest(p.next(), pusher, repoLocal, name, digestOf(referrer), manifestType, referrer), http.StatusCreated, "")
	sigTag := "sha256-" + strings.TrimPrefix(two.digest(), "sha256:") + ".sig"
	want(t, p.putManifest(p.next(), pusher, repoLocal, name, sigTag, manifestType, signature(two)), http.StatusCreated, "")

	rule := fmt.Sprintf(`{"name":"expo-1","repository":%q,"packages":{"include":[%q],"exclude":[]},"versions":{"include":[],"exclude":[],"range":">=1.0 <2"},"prereleases":false}`,
		project+"/"+repoLocal, name)
	a := p.st.DoAt(p.reps[0].Addr("default"), testenv.DefaultHost, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", p.admin, rule)
	if a.Status != http.StatusCreated {
		t.Fatalf("create the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")
	acme := p.quaderToken["customer-acme"]
	at := func(method, path string, body []byte, h ...string) testenv.Answer {
		t.Helper()
		return customersCall(t, p, method, path, acme, body, append([]string{"Quader-Authz-Min-Epoch", epoch}, h...)...)
	}
	get := func(path string) testenv.Answer { return at(http.MethodGet, repo(repoLocal, name)+path, nil) }

	var tags struct {
		Tags []string `json:"tags"`
	}
	if a := get("/tags/list"); a.Status != http.StatusOK || json.Unmarshal(a.Body, &tags) != nil || !slices.Equal(tags.Tags, []string{"1.0"}) {
		t.Fatalf("the tags list on customers: %d %s, want 1.0 alone", a.Status, a.Body)
	}
	want(t, get("/manifests/"+two.digest()), http.StatusNotFound, "MANIFEST_UNKNOWN")
	want(t, get("/manifests/2.0"), http.StatusNotFound, "MANIFEST_UNKNOWN")
	want(t, get("/manifests/"+sigTag), http.StatusNotFound, "MANIFEST_UNKNOWN")
	want(t, get("/blobs/"+digestOf(two.layers[0])), http.StatusNotFound, "BLOB_UNKNOWN")
	want(t, get("/manifests/1.0"), http.StatusOK, "")
	want(t, get("/manifests/"+one.digest()), http.StatusOK, "")
	want(t, get("/blobs/"+digestOf(one.layers[0])), http.StatusOK, "")
	want(t, get("/manifests/"+digestOf(referrer)), http.StatusOK, "")
	listed := func(subject image) []string {
		t.Helper()
		var idx struct {
			Manifests []struct {
				Digest string `json:"digest"`
			} `json:"manifests"`
		}
		a := get("/referrers/" + subject.digest())
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &idx) != nil {
			t.Fatalf("referrers of %s: %d %s", subject.digest(), a.Status, a.Body)
		}
		var out []string
		for _, m := range idx.Manifests {
			out = append(out, m.Digest)
		}
		return out
	}
	if got := listed(one); !slices.Equal(got, []string{digestOf(referrer)}) {
		t.Fatalf("the referrers of 1.0 on customers: %v, want its signature", got)
	}
	if got := listed(two); len(got) != 0 {
		t.Fatalf("the referrers of 2.0 on customers: %v, want none", got)
	}
	var cat struct {
		Repositories []string `json:"repositories"`
	}
	if a := at(http.MethodGet, "/v2/_catalog", nil); a.Status != http.StatusOK || json.Unmarshal(a.Body, &cat) != nil ||
		!slices.Equal(cat.Repositories, []string{project + "/" + repoLocal + "/" + name}) {
		t.Fatalf("the catalog on customers: %d %s", a.Status, a.Body)
	}
	want(t, at(http.MethodPut, repo(repoLocal, name)+"/manifests/3.0", one.manifest, "Content-Type", manifestType), http.StatusForbidden, "DENIED")
	want(t, p.as1("reader", http.MethodGet, repo(repoLocal, name)+"/manifests/"+two.digest(), nil), http.StatusOK, "")
}

// exposureVirtual: R-OCI-057 through a virtual repository (Q-EP-11). A rule on customers exposes expo/virt of the virtual repository over
// the local one from 1.0 below 2: through the virtual the tags list names 1.0 alone, 1.0's manifest and layer are served, 2.0 by tag and
// by digest and its layer answer 404 as what does not exist; the local member, which no rule names, exposes nothing of the name on
// customers. Manifests of bytes on the installation of TestProtocol.
func exposureVirtual(t *testing.T, p *proto) {
	const name = "expo/virt"
	one, two := newImage("virt-1.0"), newImage("virt-2.0")
	want(t, p.pushImage(p.as("pusher"), repoLocal, name, "1.0", one), http.StatusCreated, "")
	want(t, p.pushImage(p.as("pusher"), repoLocal, name, "2.0", two), http.StatusCreated, "")
	rule := fmt.Sprintf(`{"name":"expo-virt","repository":%q,"packages":{"include":[%q],"exclude":[]},"versions":{"include":[],"exclude":[],"range":">=1.0 <2"},"prereleases":false}`,
		project+"/"+repoVirt, name)
	a := p.st.DoAt(p.reps[0].Addr("default"), testenv.DefaultHost, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", p.admin, rule)
	if a.Status != http.StatusCreated {
		t.Fatalf("create the rule: %d %s", a.Status, a.Body)
	}
	epoch := a.Header.Get("Quader-Authz-Epoch")
	get := func(r, path string) testenv.Answer {
		t.Helper()
		return customersCall(t, p, http.MethodGet, repo(r, name)+path, p.quaderToken["customer-acme"], nil, "Quader-Authz-Min-Epoch", epoch)
	}
	var tags struct {
		Tags []string `json:"tags"`
	}
	if a := get(repoVirt, "/tags/list"); a.Status != http.StatusOK || json.Unmarshal(a.Body, &tags) != nil || !slices.Equal(tags.Tags, []string{"1.0"}) {
		t.Fatalf("the tags list of the virtual on customers: %d %s, want 1.0 alone", a.Status, a.Body)
	}
	want(t, get(repoVirt, "/manifests/1.0"), http.StatusOK, "")
	want(t, get(repoVirt, "/blobs/"+digestOf(one.layers[0])), http.StatusOK, "")
	want(t, get(repoVirt, "/manifests/2.0"), http.StatusNotFound, "MANIFEST_UNKNOWN")
	want(t, get(repoVirt, "/manifests/"+two.digest()), http.StatusNotFound, "MANIFEST_UNKNOWN")
	want(t, get(repoVirt, "/blobs/"+digestOf(two.layers[0])), http.StatusNotFound, "BLOB_UNKNOWN")
	// The rule is the addressed repository's: the member's own address exposes nothing of the name, NAME_UNKNOWN while no rule names
	// the member and MANIFEST_UNKNOWN beside exposureRules' rule on it.
	want(t, get(repoLocal, "/manifests/1.0"), http.StatusNotFound, "")
}

// customersCall sends one request to the customers endpoint of the first replica with a token as the password of a Basic header.
func customersCall(t *testing.T, p *proto, method, path, token string, body []byte, h ...string) testenv.Answer {
	t.Helper()
	var rd io.Reader
	if body != nil {
		rd = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(context.Background(), method, "http://"+p.reps[0].Addr("customers")+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = customersHost
	req.SetBasicAuth("x", token)
	for i := 0; i+1 < len(h); i += 2 {
		req.Header.Set(h[i], h[i+1])
	}
	res, err := noRedirect.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}
