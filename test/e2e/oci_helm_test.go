//go:build e2e

package e2e

// Helm's case of the set oci (formats/oci.md R-OCI-060, Q-OCI-322): the runner's pinned helm, on the host in a home of its own
// (newHelmHome of helm_test.go), against a virtual repository of the set whose deploy target is its local member (upstreamRepos). It
// shows what only helm's own code does on the wire: its sign-in (an OAuth2 password grant before Basic), the provenance layer it pushes
// beside the chart, the `_` it writes for a version's `+` in a tag, and its choice of the highest version from the virtual repository's
// tags list when no version is named. What Quader makes of a chart (its kind, facts, README and values) is the integration tier's
// (test/integration/oci/chart_test.go).

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/helmstub"
)

// The media types of a chart's layers as helm pushes them (Helm v4 pkg/registry).
const (
	helmChartLayer      = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
	helmProvenanceLayer = "application/vnd.cncf.helm.chart.provenance.v1.prov"
)

// TestOCI_R_OCI_060_HelmPushesAndInstallsAChartThroughAVirtualRepository: `helm registry login` with the publisher's token on standard
// input; `helm push` of a chart at 0.1.0 and, with the `.prov` beside it, at 0.2.0+b.1 to the virtual repository, both landing in its
// deploy target, the second as the tag 0.2.0_b.1 with its provenance layer; `helm install --dry-run=client --verify` of the chart without
// --version takes 0.2.0+b.1 and verifies it against the key made for the test (formats/oci.md R-OCI-060).
//
// e2e, set oci: three repositories of upstreamRepos and four helm commands on the host, about 2 s after the set's fixture; a chart of about
// 340 bytes in two versions and one `.prov` of about 600 bytes built here.
func TestOCI_R_OCI_060_HelmPushesAndInstallsAChartThroughAVirtualRepository(t *testing.T) {
	fx := ociFx(t)
	repos := fx.upstreamRepos(t, "helm", nil)
	host := ociRegistryHost(t)
	chart := fx.name("chart")
	const older, newer, newerTag = "0.1.0", "0.2.0+b.1", "0.2.0_b.1"

	// The home's own Docker configuration: helm reads Docker's credentials where its own name none.
	h := newHelmHome(t)
	h.env = append(h.env, "DOCKER_CONFIG="+filepath.Join(h.dir, "docker"))
	first := helmstub.ChartArchive(chart, older, older)
	archive, prov, keyring := signedChart(t, chart, newer, newer)
	signed := chart + "-" + newer + ".tgz"
	h.write(t, map[string][]byte{
		chart + "-" + older + ".tgz": first,
		signed:                       archive,
		signed + ".prov":             prov,
		"publisher.asc":              keyring,
	})
	t.Logf("the chart's archives: %d and %d bytes, the .prov %d bytes", len(first), len(archive), len(prov))

	out := h.must(t, fx.token+"\n", "registry", "login", host, "--username", "quader", "--password-stdin", "--ca-file", cfg.caFile)
	if !strings.Contains(out, "Login Succeeded") {
		t.Fatalf("helm registry login:\n%s", out)
	}
	ref := "oci://" + host + "/" + repoRef(repos.all)
	for _, a := range []string{chart + "-" + older + ".tgz", signed} {
		out := h.must(t, "", "push", a, ref, "--ca-file", cfg.caFile)
		t.Logf("helm push %s:\n%s", a, out)
	}

	// Both versions are in the deploy target; the signed one under helm's tag, its chart and its provenance as two layers.
	fx.digestOf(t, repos.local, chart, older)
	r := fx.registry(t).do(http.MethodGet, "/v2/"+repoRef(repos.local)+"/"+chart+"/manifests/"+newerTag, nil, "Accept", ociManifestAccept).
		want(t, "the deploy target's manifest of "+chart+":"+newerTag, 200)
	var m struct {
		Layers []struct {
			MediaType string `json:"mediaType"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatal(err)
	}
	types := make([]string, 0, len(m.Layers))
	for _, l := range m.Layers {
		types = append(types, l.MediaType)
	}
	slices.Sort(types) // helm pushes the provenance layer first
	if !slices.Equal(types, []string{helmChartLayer, helmProvenanceLayer}) {
		t.Errorf("the layers of %s:%s are %v, want the chart and its provenance", chart, newerTag, types)
	}

	// Without --version helm reads the virtual repository's tags list and takes the highest version; --verify fails unless the provenance
	// layer is served and its signature and digest hold for the keyring.
	out = h.must(t, "", "install", "rel", ref+"/"+chart, "--dry-run=client", "--verify", "--keyring", "publisher.asc", "--ca-file", cfg.caFile)
	if !strings.Contains(out, "Pulled: "+host+"/"+repoRef(repos.all)+"/"+chart+":"+newerTag) || !strings.Contains(out, `source: "`+newer+`"`) {
		t.Errorf("helm install without --version did not take %s:\n%s", newer, tailLines(out, 30))
	}
}
