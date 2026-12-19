package osvstub

import (
	"encoding/json"
	"time"
)

// EOLPath is the path of the end-of-life data of the runtimes (endoflife.date's /api/v1/products/full, R-VULN-056).
const EOLPath = "/api/v1/products/full"

// EOLRelease is a release line of the end-of-life data, in the document's shape; EOLFrom, Latest and Codename "" are null, and EOLFrom
// [EOLEnded] is a line the data marks ended without its day (isEol true, eolFrom null: Node.js 1 to 3).
type EOLRelease struct {
	Name, ReleaseDate, EOLFrom, Latest, Codename string
}

// EOLEnded is the EOLFrom of a line that has ended on a day the data does not name (vulnerability-scanning.md Q-VULN-379).
const EOLEnded = "ended"

// DefaultEOL is the stub's end-of-life data: the products the formats and Debian's suites name with a few lines each, dated as
// endoflife.date dated them on 2026-12-06 (eclipse-temurin on 2026-12-13, terraform and opentofu on 2026-12-14, ruby and php on 2026-12-19), and
// one product nobody keeps. Node.js 14, ansible-core 2.9 and 2.10, Kubernetes 1.19, Ruby 2.7 and Debian 10 have ended long ago, so a
// version or a suite that names only them is at its end of life whatever the day of the run. About 3 KB.
func DefaultEOL() map[string][]EOLRelease {
	return map[string][]EOLRelease{
		"nodejs": {
			{"26", "2026-05-05", "2029-04-30", "26.14.0", ""},
			{"24", "2025-05-06", "2028-04-30", "24.23.0", ""},
			{"20", "2023-04-18", "2026-04-30", "20.20.2", ""},
			{"14", "2020-04-21", "2023-04-30", "14.21.3", ""},
		},
		"dotnet":   {{"10", "2025-11-11", "2028-11-14", "10.0.15", ""}, {"8", "2023-11-14", "2026-11-10", "8.0.34", ""}, {"6", "2021-11-08", "2024-11-12", "6.0.36", ""}},
		"dotnetfx": {{"4.8.1", "2022-08-09", "", "", ""}, {"4.6.2", "2016-08-02", "2027-01-12", "", ""}, {"4.5", "2012-08-15", "2016-01-12", "", ""}},
		"ansible-core": {
			{"2.20", "2025-11-03", "2027-05-31", "2.20.12", ""}, {"2.10", "2020-08-13", "2022-05-23", "2.10.17", ""}, {"2.9", "2019-10-31", "2022-05-23", "2.9.27", ""},
		},
		"kubernetes": {{"1.35", "2025-12-17", "2027-02-28", "1.35.11", ""}, {"1.19", "2020-08-26", "2021-10-28", "1.19.16", ""}},
		"debian":     {{"12", "2023-06-10", "2028-06-30", "12.15", "Bookworm"}, {"10", "2019-07-06", "2024-06-30", "10.13", "Buster"}},
		"ubuntu":     {{"24.04", "2024-04-25", "2029-05-31", "24.04.5", "Noble Numbat"}, {"20.04", "2020-04-23", "2025-05-31", "20.04.6", "Focal Fossa"}},
		"python":     {{"3.14", "2025-10-07", "2030-10-31", "3.14.2", ""}},
		"ruby":       {{"4.0", "2025-12-25", "2029-03-31", "4.0.10", ""}, {"2.7", "2019-12-25", "2023-03-31", "2.7.8", ""}},
		"eclipse-temurin": {
			{"25", "2025-09-22", "2033-09-30", "25.0.5.1+2", ""}, {"22", "2024-03-20", "2024-09-17", "22.0.2+9", ""},
		},
		"terraform": {{"1.17", "2026-10-21", "", "1.17.3", ""}, {"1.5", "2023-06-12", "2024-01-17", "1.5.7", ""}},
		"opentofu":  {{"1.13", "2026-09-30", "2027-08-01", "1.13.11", ""}, {"1.6", "2024-01-09", "2025-01-09", "1.6.3", ""}},
		"php":       {{"8.4", "2024-11-21", "2028-12-31", "8.4.28", ""}, {"7.4", "2019-11-28", "2022-11-28", "7.4.33", ""}},
		"go":        {{"1.25", "2025-08-12", "", "1.25.5", ""}},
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
		Codename    *string `json:"codename"`
	}
	type product struct {
		Name     string    `json:"name"`
		Releases []release `json:"releases"`
	}
	var result []product
	for _, name := range []string{"ansible-core", "debian", "dotnet", "dotnetfx", "eclipse-temurin", "go", "kubernetes", "nodejs", "opentofu", "php", "python", "ruby", "terraform", "ubuntu"} {
		rs, ok := products[name]
		if !ok {
			continue
		}
		p := product{Name: name, Releases: []release{}}
		for _, r := range rs {
			out := release{Name: r.Name, ReleaseDate: r.ReleaseDate}
			switch r.EOLFrom {
			case "":
			case EOLEnded:
				out.IsEOL = true
			default:
				eol := r.EOLFrom
				out.EOLFrom = &eol
				out.IsEOL = eol <= at.Format(time.DateOnly)
			}
			if r.Latest != "" {
				out.Latest = &latest{Name: r.Latest}
			}
			if r.Codename != "" {
				codename := r.Codename
				out.Codename = &codename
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
