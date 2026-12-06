package osvstub

import (
	"encoding/json"
	"time"
)

// EOLPath is the path of the end-of-life data of the runtimes (endoflife.date's /api/v1/products/full, R-VULN-056).
const EOLPath = "/api/v1/products/full"

// EOLRelease is a release line of the end-of-life data, in the document's shape; EOLFrom and Latest "" are null.
type EOLRelease struct {
	Name, ReleaseDate, EOLFrom, Latest string
}

// DefaultEOL is the stub's end-of-life data: the four products the formats declare with a few lines each, dated as endoflife.date dated
// them on 2026-12-06, and one product nobody keeps. Node.js 14 and ansible-core 2.9 and 2.10 have ended long ago, so a version that needs
// only them is at its runtime's end of life whatever the day of the run. About 1.5 KB.
func DefaultEOL() map[string][]EOLRelease {
	return map[string][]EOLRelease{
		"nodejs": {
			{"26", "2026-05-05", "2029-04-30", "26.14.0"},
			{"24", "2025-05-06", "2028-04-30", "24.23.0"},
			{"20", "2023-04-18", "2026-04-30", "20.20.2"},
			{"14", "2020-04-21", "2023-04-30", "14.21.3"},
		},
		"dotnet":   {{"10", "2025-11-11", "2028-11-14", "10.0.15"}, {"8", "2023-11-14", "2026-11-10", "8.0.34"}, {"6", "2021-11-08", "2024-11-12", "6.0.36"}},
		"dotnetfx": {{"4.8.1", "2022-08-09", "", ""}, {"4.6.2", "2016-08-02", "2027-01-12", ""}, {"4.5", "2012-08-15", "2016-01-12", ""}},
		"ansible-core": {
			{"2.20", "2025-11-03", "2027-05-31", "2.20.12"}, {"2.10", "2020-08-13", "2022-05-23", "2.10.17"}, {"2.9", "2019-10-31", "2022-05-23", "2.9.27"},
		},
		"python": {{"3.14", "2025-10-07", "2030-10-31", "3.14.2"}},
	}
}

// eolBody renders the end-of-life data as the document of /api/v1/products/full, the products in a fixed order.
func eolBody(products map[string][]EOLRelease, at time.Time) []byte {
	type latest struct {
		Name string `json:"name"`
	}
	type release struct {
		Name        string  `json:"name"`
		ReleaseDate string  `json:"releaseDate"`
		IsEOL       bool    `json:"isEol"`
		EOLFrom     *string `json:"eolFrom"`
		Latest      *latest `json:"latest"`
	}
	type product struct {
		Name     string    `json:"name"`
		Releases []release `json:"releases"`
	}
	var result []product
	for _, name := range []string{"ansible-core", "dotnet", "dotnetfx", "nodejs", "python"} {
		rs, ok := products[name]
		if !ok {
			continue
		}
		p := product{Name: name, Releases: []release{}}
		for _, r := range rs {
			out := release{Name: r.Name, ReleaseDate: r.ReleaseDate}
			if r.EOLFrom != "" {
				eol := r.EOLFrom
				out.EOLFrom = &eol
				out.IsEOL = eol <= at.Format(time.DateOnly)
			}
			if r.Latest != "" {
				out.Latest = &latest{Name: r.Latest}
			}
			p.Releases = append(p.Releases, out)
		}
		result = append(result, p)
	}
	b, _ := json.Marshal(map[string]any{"schema_version": "1.2.1", "generated_at": at.Format(time.RFC3339), "total": len(result), "result": result})
	return b
}

// SetEOL replaces the end-of-life data the stub serves; nil serves DefaultEOL again.
func (s *Stub) SetEOL(products map[string][]EOLRelease) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if products == nil {
		products = DefaultEOL()
	}
	s.eol = products
	s.eolAt = s.next()
}

// EOLBody is the document the stub serves at EOLPath now, for a test that puts it into a mirror repository.
func (s *Stub) EOLBody() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return eolBody(s.eol, s.eolAt)
}
