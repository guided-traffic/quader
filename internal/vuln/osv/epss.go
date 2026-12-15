package osv

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// The bounds of the EPSS file (R-VULN-030, Q-VULN-372). The file of 2026-10-31 was 2.8 MB compressed with about 398,000 rows of about
// 32 bytes; the bounds leave room for some years of growth and stop a source that sends something else.
const (
	// MaxEPSSBytes bounds the file as fetched or stored in the mirror repository, compressed or not.
	MaxEPSSBytes = 32 << 20
	// MaxEPSSUncompressed bounds the CSV after decompression.
	MaxEPSSUncompressed = 128 << 20
	// MaxEPSSRows bounds the rows of scores.
	MaxEPSSRows = 2_000_000
	// EPSSScale is the resolution the EPSS scores and percentiles are stored and compared in: the file publishes five decimal places.
	EPSSScale = 100_000
)

// EPSSAttribution is the attribution of the exploit-probability scores that the UI and the API show beside them (R-VULN-030, Q-VULN-373):
// FIRST asks products that use the scores to name the source, and states no licence.
const EPSSAttribution = "Exploit Prediction Scoring System (EPSS) by FIRST, https://www.first.org/epss"

// EPSSSource is the attribution of the exploit-probability scores (R-VULN-030): FIRST publishes them without a stated licence.
func EPSSSource() advisory.Source {
	return advisory.Source{Name: "EPSS by FIRST", URL: "https://www.first.org/epss"}
}

// EPSSScore is one row of the EPSS file: a CVE, its probability of exploitation in the next 30 days and its percentile, both in
// units of 1/EPSSScale.
type EPSSScore struct {
	CVE               string
	Score, Percentile int32
}

// EPSSFile is the EPSS file as Quader keeps it: the model and the day the scores are of, and the scores.
type EPSSFile struct {
	// ModelVersion is the model the scores were produced under, for example v2025.03.14.
	ModelVersion string
	// ScoreDate is the day the scores are of.
	ScoreDate time.Time
	Scores    []EPSSScore
}

// DecodeEPSS validates and decodes the EPSS file (R-VULN-030): a gzip file (or the plain CSV a mirror repository may hold) whose first
// line is the comment `#model_version:<v>,score_date:<RFC 3339>`, whose second line is the header `cve,epss,percentile`, and whose
// every other line is a CVE identifier with two decimals from 0 to 1. A file that fails a rule is refused as a whole, as the KEV catalog
// is (Q-VULN-372): it is generated, so a violation says the source or the channel is damaged, and the last good scores stay.
func DecodeEPSS(data []byte) (EPSSFile, error) {
	if len(data) > MaxEPSSBytes {
		return EPSSFile{}, fmt.Errorf("the file is larger than %d bytes", MaxEPSSBytes)
	}
	var r io.Reader = bytes.NewReader(data)
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(r)
		if err != nil {
			return EPSSFile{}, fmt.Errorf("the file is not valid gzip: %w", err)
		}
		defer zr.Close()
		r = zr
	}
	lr := &io.LimitedReader{R: r, N: MaxEPSSUncompressed + 1}
	sc := bufio.NewScanner(lr)
	sc.Buffer(make([]byte, 0, 4096), 4096)
	var out EPSSFile
	line := 0
	seen := map[string]struct{}{}
	for sc.Scan() {
		line++
		text := strings.TrimSuffix(sc.Text(), "\r")
		switch line {
		case 1:
			var err error
			if out.ModelVersion, out.ScoreDate, err = epssComment(text); err != nil {
				return EPSSFile{}, err
			}
			continue
		case 2:
			if text != "cve,epss,percentile" {
				return EPSSFile{}, fmt.Errorf("line 2 is not the header cve,epss,percentile")
			}
			continue
		}
		if text == "" {
			continue
		}
		s, err := epssRow(text)
		if err != nil {
			return EPSSFile{}, fmt.Errorf("line %d: %w", line, err)
		}
		if _, dup := seen[s.CVE]; dup {
			return EPSSFile{}, fmt.Errorf("line %d: %s is listed twice", line, s.CVE)
		}
		seen[s.CVE] = struct{}{}
		if len(out.Scores) == MaxEPSSRows {
			return EPSSFile{}, fmt.Errorf("the file lists more than %d scores", MaxEPSSRows)
		}
		out.Scores = append(out.Scores, s)
	}
	if err := sc.Err(); err != nil {
		return EPSSFile{}, fmt.Errorf("line %d: %w", line+1, err)
	}
	if lr.N <= 0 {
		return EPSSFile{}, fmt.Errorf("the file is larger than %d bytes uncompressed", MaxEPSSUncompressed)
	}
	if line < 2 {
		return EPSSFile{}, fmt.Errorf("the file has no header")
	}
	return out, nil
}

// epssComment reads the first line, `#model_version:v2025.03.14,score_date:2025-03-16T00:00:00+0000`.
func epssComment(text string) (string, time.Time, error) {
	rest, ok := strings.CutPrefix(text, "#")
	if !ok {
		return "", time.Time{}, fmt.Errorf("line 1 is not the comment that names the model and the score date")
	}
	var model, date string
	for part := range strings.SplitSeq(rest, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), ":")
		switch k {
		case "model_version":
			model = v
		case "score_date":
			date = v
		}
	}
	if model == "" || len(model) > 64 || strings.ContainsFunc(model, invisible) {
		return "", time.Time{}, fmt.Errorf("line 1 names no model version")
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700", time.DateOnly} {
		if t, err := time.Parse(layout, date); err == nil {
			return model, t.UTC().Truncate(24 * time.Hour), nil
		}
	}
	return "", time.Time{}, fmt.Errorf("line 1 names no score date")
}

// epssRow reads one row of scores.
func epssRow(text string) (EPSSScore, error) {
	parts := strings.Split(text, ",")
	if len(parts) != 3 {
		return EPSSScore{}, fmt.Errorf("the row has %d fields, not 3", len(parts))
	}
	if !cvePattern.MatchString(parts[0]) {
		return EPSSScore{}, fmt.Errorf("%q is no CVE identifier", clip(parts[0]))
	}
	score, err := epssUnit(parts[1])
	if err != nil {
		return EPSSScore{}, fmt.Errorf("%s: the score %w", parts[0], err)
	}
	pct, err := epssUnit(parts[2])
	if err != nil {
		return EPSSScore{}, fmt.Errorf("%s: the percentile %w", parts[0], err)
	}
	return EPSSScore{CVE: parts[0], Score: score, Percentile: pct}, nil
}

// epssUnit reads a decimal from 0 to 1 in units of 1/EPSSScale, rounded half up.
func epssUnit(s string) (int32, error) {
	if s == "" || len(s) > 24 || strings.ContainsAny(s, "eEnN+-") {
		return 0, fmt.Errorf("%q is not a decimal", clip(s))
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a decimal", clip(s))
	}
	if v < 0 || v > 1 {
		return 0, fmt.Errorf("%s is outside 0 to 1", s)
	}
	return int32(v*EPSSScale + 0.5), nil
}
