package osv_test

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln/osv"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const epssHead = "#model_version:v2025.03.14,score_date:2026-12-14T00:00:00+0000\ncve,epss,percentile\n"

// TestR_VULN_030_DecodeEPSS: the file names its model and the day of its scores; a row that is not a CVE with two decimals from 0 to 1,
// a row listed twice and a file without the comment or the header refuse the whole file (Q-VULN-372).
func TestR_VULN_030_DecodeEPSS(t *testing.T) {
	good := epssHead + "CVE-2026-0001,0.94512,0.99987\r\nCVE-1999-0001,0.0118,0.78037\nCVE-2026-0002,0,1\nCVE-2026-" + strings.Repeat("1", 19) + ",0,1\n"
	for _, data := range [][]byte{gz(t, good), []byte(good)} {
		f, err := osv.DecodeEPSS(data)
		if err != nil {
			t.Fatal(err)
		}
		if f.ModelVersion != "v2025.03.14" || !f.ScoreDate.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("model %q, date %v", f.ModelVersion, f.ScoreDate)
		}
		want := []osv.EPSSScore{{"CVE-2026-0001", 94512, 99987}, {"CVE-1999-0001", 1180, 78037}, {"CVE-2026-0002", 0, 100000}, {"CVE-2026-" + strings.Repeat("1", 19), 0, 100000}}
		if len(f.Scores) != len(want) {
			t.Fatalf("scores %v", f.Scores)
		}
		for i := range want {
			if f.Scores[i] != want[i] {
				t.Errorf("row %d: %+v, want %+v", i, f.Scores[i], want[i])
			}
		}
	}
	for _, c := range []struct{ name, file, want string }{
		{"no comment", "cve,epss,percentile\nCVE-2026-0001,0.1,0.2\n", "line 1"},
		{"no model", "#score_date:2026-12-14T00:00:00+0000\ncve,epss,percentile\n", "no model version"},
		{"no date", "#model_version:v2025.03.14\ncve,epss,percentile\n", "no score date"},
		{"no header", "#model_version:v2025.03.14,score_date:2026-12-14\nCVE-2026-0001,0.1,0.2\n", "header"},
		{"empty", "", "no header"},
		{"malformed row", epssHead + "CVE-2026-0001,0.1\n", "line 3: the row has 2 fields"},
		{"no CVE", epssHead + "GHSA-aaaa-bbbb-cccc,0.1,0.2\n", "no CVE identifier"},
		{"20 digits", epssHead + "CVE-2026-" + strings.Repeat("1", 20) + ",0.1,0.2\n", "no CVE identifier"},
		{"score out of range", epssHead + "CVE-2026-0001,1.5,0.2\n", "outside 0 to 1"},
		{"negative percentile", epssHead + "CVE-2026-0001,0.1,-0.2\n", "not a decimal"},
		{"not a number", epssHead + "CVE-2026-0001,NaN,0.2\n", "not a decimal"},
		{"twice", epssHead + "CVE-2026-0001,0.1,0.2\nCVE-2026-0001,0.3,0.4\n", "listed twice"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := osv.DecodeEPSS(gz(t, c.file))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want %q", err, c.want)
			}
		})
	}
	if _, err := osv.DecodeEPSS(bytes.Repeat([]byte{0}, osv.MaxEPSSBytes+1)); err == nil {
		t.Error("a file above the bound was accepted")
	}
}
