//go:build integration

package ociremote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_VULN_056_ARemotesChartTagNamesTheKubernetesItDeclares: a remote's tag has no version row, so a Helm chart's kubeVersion is read
// through the tag's manifest digest from the chart's facts, which the job oci-describe reads once the client fetched the config; the
// grade then names Kubernetes with its end of life beside N/A (Q-VULN-340). One web replica and one worker, a chart of a few hundred
// bytes; about 3 s.
func TestR_VULN_056_ARemotesChartTagNamesTheKubernetesItDeclares(t *testing.T) {
	e := newEnv(t, options{})
	const rChart = "oci-chart-eol"
	e.probeRepo(rChart, map[string]any{"downloadOnProbe": false})
	reader := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`), Name: "reader", Kind: "user"}
	e.st.Policy("chart-readers", []string{"read"}, []string{rChart}, reader)
	rep := e.start(1)[0]
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	e.st.Exec(`INSERT INTO runtime_eol_line (product, line, release_date, eol_from, latest) VALUES
		('kubernetes', '1.35', '2025-12-17', '2099-02-28', '1.35.11'), ('kubernetes', '1.19', '2020-08-26', '2021-10-28', '1.19.16')`)
	cfg, _ := json.Marshal(map[string]any{"apiVersion": "v2", "name": "web", "version": "0.3.0", "kubeVersion": "<1.20.0-0"})
	manifest, _ := e.stub.PutArtifact("charts/web", "0.3.0", "application/vnd.cncf.helm.config.v1+json", cfg,
		"application/vnd.cncf.helm.chart.content.v1.tar+gzip", []byte("chart"))
	if a := e.get(rep, rChart, "charts/web/manifests/0.3.0"); a.Status != 200 {
		t.Fatalf("GET of the tag: %d", a.Status)
	}
	e.fetched(rChart, manifest)
	sum := sha256.Sum256(cfg)
	e.blob(rep, rChart, "charts/web", "sha256:"+hex.EncodeToString(sum[:]))
	id := e.listing(rep, e.admin, rChart)["charts/web"]["id"].(string)
	path := "/api/v1/packages/" + id + "/versions/0.3.0/vulnerabilities?repository=" + url.QueryEscape(testenv.DefaultProject+"/"+rChart)
	testenv.WaitFor(t, "the chart's kubeVersion in its grade", 30*time.Second, func() bool {
		a := e.st.Do(rep, "GET", path, e.admin, nil)
		var v struct {
			Repositories []struct {
				Grade struct {
					Grade     string
					EndOfLife *struct{ Kind, Name string }
					Runtimes  []struct{ Product, Declared, State, Since string }
				}
			}
		}
		if a.Status != 200 || json.Unmarshal(a.Body, &v) != nil || len(v.Repositories) != 1 || len(v.Repositories[0].Grade.Runtimes) != 1 {
			return false
		}
		g := v.Repositories[0].Grade
		r := g.Runtimes[0]
		if g.Grade != "N/A" || g.EndOfLife == nil || g.EndOfLife.Kind != "runtime" || r.Product != "kubernetes" || r.Declared != "<1.20.0-0" ||
			r.State != "end_of_life" || r.Since != "2021-10-28" {
			t.Fatalf("the remote chart's grade: %s", a.Body)
		}
		return true
	})
}
