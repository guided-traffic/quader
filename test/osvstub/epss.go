package osvstub

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"time"
)

// EPSSPath is the path of the daily EPSS file (epss.empiricalsecurity.com's epss_scores-current.csv.gz, R-VULN-030).
const EPSSPath = "/epss_scores-current.csv.gz"

// EPSSScore is one row of the EPSS file, the score and the percentile as the file writes them.
type EPSSScore struct {
	CVE, Score, Percentile string
}

// DefaultEPSS is the stub's EPSS file: the fixture's two CVEs (IDAliasCVE, the alias of GHSA-aaaa-bbbb-cccc, and a second one) and one
// nothing names, under the model and the day of the comment line. A few hundred bytes.
func DefaultEPSS() []EPSSScore {
	return []EPSSScore{
		{IDAliasCVE, "0.94512", "0.99987"},
		{"CVE-2026-0002", "0.00043", "0.12345"},
		{"CVE-1999-0001", "0.0118", "0.78037"},
	}
}

// epssBody renders the scores as the gzip file FIRST publishes: the comment that names the model and the day, the header, the rows.
func epssBody(rows []EPSSScore, at time.Time) []byte {
	var csv bytes.Buffer
	fmt.Fprintf(&csv, "#model_version:v2025.03.14,score_date:%sT00:00:00+0000\ncve,epss,percentile\n", at.Format(time.DateOnly))
	for _, r := range rows {
		fmt.Fprintf(&csv, "%s,%s,%s\n", r.CVE, r.Score, r.Percentile)
	}
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	zw.ModTime = at
	_, _ = zw.Write(csv.Bytes())
	_ = zw.Close()
	return out.Bytes()
}

// SetEPSS replaces the rows the stub serves at EPSSPath, as of the next day; nil serves DefaultEPSS again.
func (s *Stub) SetEPSS(rows []EPSSScore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rows == nil {
		rows = DefaultEPSS()
	}
	s.epss = rows
	s.epssAt = s.epssAt.AddDate(0, 0, 1)
}

// EPSSBody is the file the stub serves at EPSSPath now, for a test that puts it into a mirror repository.
func (s *Stub) EPSSBody() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return epssBody(s.epss, s.epssAt)
}
