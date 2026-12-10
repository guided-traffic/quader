//go:build integration

package vulnimage

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// coverageReasons reads the summary's reasons why repositories are not covered, by state, with the names each lists.
func (s *selection) coverageReasons() (evaluated, pending int, reasons map[string][]string) {
	s.t.Helper()
	a := s.do("GET", "/api/v1/vulnerabilities/summary", nil)
	var sum struct {
		Coverage struct {
			Evaluated, PendingDatabase int
			NotCoveredReasons          []struct {
				State        string
				Count        int
				Repositories []string
			}
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &sum) != nil {
		s.t.Fatalf("the summary: %d %s", a.Status, a.Body)
	}
	reasons = map[string][]string{}
	for _, r := range sum.Coverage.NotCoveredReasons {
		reasons[r.State] = r.Repositories
	}
	return sum.Coverage.Evaluated, sum.Coverage.PendingDatabase, reasons
}

// R-VULN-021, Q-VULN-346: a repository of images that holds only artifacts that are no image (a Helm chart) has nothing to scan, so the
// summary counts it not covered by not_an_image and names it, as each of its versions says; once it holds an image it counts as checked.
// Integration, about 2 s, a chart of bytes and an index of two platform images of bytes.
func TestR_VULN_021_ARepositoryOfImagesThatHoldsNoImageIsNotCovered(t *testing.T) {
	s := newSelection(t)
	cfg, chart := []byte(`{"name":"app","version":"0.1.0","apiVersion":"v2"}`), []byte("chart bytes")
	s.pushBlob("charts/app", cfg)
	s.pushBlob("charts/app", chart)
	s.pushManifest("charts/app", "0.1.0", manifestType, map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.cncf.helm.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.cncf.helm.chart.content.v1.tar+gzip", "digest": digestOf(chart), "size": len(chart)}},
	})
	evaluated, _, reasons := s.coverageReasons()
	if names := reasons["not_an_image"]; evaluated != 0 || len(names) != 1 || !strings.HasSuffix(names[0], "/"+repoKey) {
		t.Fatalf("a repository of charts only: evaluated %d, reasons %v, want not_an_image naming %s", evaluated, reasons, repoKey)
	}
	s.multiPlatform("library/ubuntu")
	evaluated, _, reasons = s.coverageReasons()
	if _, ok := reasons["not_an_image"]; ok || evaluated != 1 {
		t.Fatalf("with an image beside the chart: evaluated %d, reasons %v, want it checked", evaluated, reasons)
	}
}
