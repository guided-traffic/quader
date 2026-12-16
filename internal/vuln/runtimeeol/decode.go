package runtimeeol

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of the end-of-life data (R-VULN-056), fixed: the document of endoflife.date's /api/v1/products/full held 490 products and
// 3.1 MB on 2026-12-06, the longest release list of any product 441 and that of a kept product 26 (Node.js). The JSON bounds are R-ARCH-028's
// (64 levels, 2,000,000 values; the document held 162,138).
const (
	// MaxDumpBytes is the largest document read, twenty times the measured one.
	MaxDumpBytes = 64 << 20
	// MaxProducts is the most products a document may list.
	MaxProducts = 2000
	// MaxReleases is the most release lines a kept product may list.
	MaxReleases = 1000
	maxText     = 64
	dayLayout   = "2006-01-02"
)

// linePattern is a release line's name: digits and dots, an optional suffix of letters and digits ("3.5-sp1").
var linePattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,7}([-.][A-Za-z0-9]+){0,4}$`)

// wireDump is the document of /api/v1/products/full.
type wireDump struct {
	Result *[]wireProduct `json:"result"`
}

type wireProduct struct {
	Name     string          `json:"name"`
	Releases json.RawMessage `json:"releases"`
}

type wireRelease struct {
	Name        string  `json:"name"`
	ReleaseDate *string `json:"releaseDate"`
	EOLFrom     *string `json:"eolFrom"`
	IsEOL       *bool   `json:"isEol"`
	Latest      *struct {
		Name string `json:"name"`
	} `json:"latest"`
	Codename *string `json:"codename"`
}

// Decode reads the end-of-life data (R-VULN-056) and returns the lines of the kept products, by product, in the document's order. A
// document beyond a bound, one that lacks a kept product, and a release of a kept product that breaks a rule (a name that is no line's,
// a date that is no day) are refused as a whole: the source is damaged, and the stored data stays as it was (the rule of the KEV
// catalog). The releases of the other products are not read.
func Decode(data []byte, keep []string) (map[string][]Line, error) {
	if len(data) > MaxDumpBytes {
		return nil, fmt.Errorf("the document is larger than %d bytes", MaxDumpBytes)
	}
	var w wireDump
	if err := untrusted.UnmarshalJSON(data, untrusted.DefaultLimits(), &w); err != nil {
		return nil, fmt.Errorf("the document is not valid JSON of the expected shape: %w", err)
	}
	if w.Result == nil {
		return nil, fmt.Errorf("the document has no result array")
	}
	if len(*w.Result) > MaxProducts {
		return nil, fmt.Errorf("the document lists more than %d products", MaxProducts)
	}
	out := map[string][]Line{}
	for _, p := range *w.Result {
		if !slices.Contains(keep, p.Name) {
			continue
		}
		if _, dup := out[p.Name]; dup {
			return nil, fmt.Errorf("the product %s is listed twice", p.Name)
		}
		lines, err := decodeReleases(p.Name, p.Releases)
		if err != nil {
			return nil, err
		}
		out[p.Name] = lines
	}
	for _, k := range keep {
		if _, ok := out[k]; !ok {
			return nil, fmt.Errorf("the document lists no product %s", k)
		}
	}
	return out, nil
}

func decodeReleases(product string, raw json.RawMessage) ([]Line, error) {
	var rs []wireRelease
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, fmt.Errorf("the releases of %s are not a list of releases", product)
	}
	if len(rs) == 0 || len(rs) > MaxReleases {
		return nil, fmt.Errorf("the product %s lists %d releases; between 1 and %d are read", product, len(rs), MaxReleases)
	}
	seen := map[string]bool{}
	out := make([]Line, 0, len(rs))
	for i, r := range rs {
		if !linePattern.MatchString(r.Name) || len(r.Name) > maxText || seen[r.Name] {
			return nil, fmt.Errorf("release %d of %s: %q is no release line's name, or it is listed twice", i, product, clip(r.Name))
		}
		seen[r.Name] = true
		l := Line{Product: product, Line: r.Name}
		var err error
		if l.ReleaseDate, err = day(r.ReleaseDate); err != nil {
			return nil, fmt.Errorf("release %s of %s: releaseDate %w", r.Name, product, err)
		}
		if l.EOLFrom, err = day(r.EOLFrom); err != nil {
			return nil, fmt.Errorf("release %s of %s: eolFrom %w", r.Name, product, err)
		}
		// A line the data marks ended without its day (Q-VULN-379); with a day, the day decides.
		l.Ended = r.EOLFrom == nil && r.IsEOL != nil && *r.IsEOL
		if r.Latest != nil {
			if r.Latest.Name == "" || len(r.Latest.Name) > maxText || !utf8.ValidString(r.Latest.Name) {
				return nil, fmt.Errorf("release %s of %s: latest.name %q is no version", r.Name, product, clip(r.Latest.Name))
			}
			l.Latest = r.Latest.Name
		}
		if r.Codename != nil {
			if len(*r.Codename) > maxText || !utf8.ValidString(*r.Codename) {
				return nil, fmt.Errorf("release %s of %s: codename %q is no codename", r.Name, product, clip(*r.Codename))
			}
			l.Codename = *r.Codename
		}
		out = append(out, l)
	}
	return out, nil
}

// day reads a date of the data; null is the zero time.
func day(s *string) (time.Time, error) {
	if s == nil {
		return time.Time{}, nil
	}
	t, err := time.Parse(dayLayout, *s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is no day", clip(*s))
	}
	return t, nil
}

func clip(s string) string {
	if len(s) > maxText {
		s = s[:maxText]
	}
	if !utf8.ValidString(s) {
		return "(not UTF-8)"
	}
	return s
}
