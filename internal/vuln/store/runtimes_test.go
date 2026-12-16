package store

import (
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_VULN_056_AStoredLineKeepsItsEnd: a stored row becomes the line the verdict reads, its days at midnight UTC and a line the data
// marked ended without a day still ended (Q-VULN-379). Literals, microseconds.
func TestR_VULN_056_AStoredLineKeepsItsEnd(t *testing.T) {
	lines := LinesOf([]q.RuntimeEOLLinesRow{
		{Product: "nodejs", Line: "3", ReleaseDate: "2015-08-04", Ended: true, Latest: "3.3.1"},
		{Product: "nodejs", Line: "24", ReleaseDate: "2025-05-06", EolFrom: "2028-04-30", Latest: "24.23.0"},
	})
	n3, n24 := lines["nodejs"][0], lines["nodejs"][1]
	if !n3.Ended || !n3.EOLFrom.IsZero() || n3.ReleaseDate.Format("2006-01-02") != "2015-08-04" || n3.Latest != "3.3.1" {
		t.Errorf("node 3: %+v", n3)
	}
	if n24.Ended || n24.EOLFrom.Format("2006-01-02") != "2028-04-30" {
		t.Errorf("node 24: %+v", n24)
	}
}
