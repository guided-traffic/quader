package catalogue

import "encoding/json"

// The rank of a package's grade for the sort grade (api-and-ui.md Q-UI-373): the main installation's summary carries the grade of the
// newest version (R-VULN-039), and the Bastion orders by the rank of R-VULN-038 as the main installation's report computes it
// (internal/vuln/report Rank): the grade, N/A lowest, then the count that decides it. The Bastion imports nothing of the scanning
// (R-BAS-001), so the rule is written here once more; a test of internal/vuln/report holds the two equal.

// The thresholds of the grades (Q-VULN-159) and the step between two grades in the rank.
const (
	gradeAMaxLow      = 10
	gradeDMaxCritical = 5
	gradeRankStep     = 10_000_000
)

type gradeCounts struct {
	Critical int64 `json:"critical"`
	High     int64 `json:"high"`
	Medium   int64 `json:"medium"`
	Low      int64 `json:"low"`
	None     int64 `json:"none"`
	Unknown  int64 `json:"unknown"`
}

// summaryGrade is the part of a summary's vulnerabilityGrade the rank reads: its endOfLife, an image's OS or a package's runtime, is
// there or absent (R-VULN-038).
type summaryGrade struct {
	Grade     string          `json:"grade"`
	Open      gradeCounts     `json:"open"`
	EndOfLife json.RawMessage `json:"endOfLife"`
}

// gradePosition orders the grades: N/A lowest, then from the best to the worst; 0 for no grade.
func gradePosition(g string) int64 {
	for i, p := range [...]string{"N/A", "S", "A", "B", "C", "D", "E"} {
		if p == g {
			return int64(i) + 1
		}
	}
	return 0
}

// counted is the grade by the counts alone.
func (c gradeCounts) counted() string {
	low := c.Low + c.None + c.Unknown
	switch {
	case c.Critical > gradeDMaxCritical:
		return "E"
	case c.Critical > 0:
		return "D"
	case c.High > 0:
		return "C"
	case c.Medium > 0, low > gradeAMaxLow:
		return "B"
	case low > 0:
		return "A"
	}
	return "S"
}

// GradeRank is the rank of a summary's vulnerabilityGrade, worse higher; 0 for a summary without one.
func GradeRank(raw json.RawMessage) int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var g summaryGrade
	if json.Unmarshal(raw, &g) != nil {
		return 0
	}
	pos := gradePosition(g.Grade)
	if pos == 0 {
		return 0
	}
	c := g.Open
	var basis int64
	switch g.Grade {
	case "E", "D":
		basis = c.Critical
	case "C":
		if endOfLife := len(g.EndOfLife) > 0 && string(g.EndOfLife) != "null"; !endOfLife || c.counted() == "C" {
			basis = c.High
		}
	case "B":
		basis = c.Medium
		if basis == 0 {
			basis = c.Low + c.None + c.Unknown
		}
	case "A":
		basis = c.Low + c.None + c.Unknown
	}
	return pos*gradeRankStep + min(basis, gradeRankStep-1)
}
