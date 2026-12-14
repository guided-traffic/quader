package nugetstub

import "strings"

// The vulnerability information of NuGet 6.7 and later (VulnerabilityInfo/6.7.0), as nuget.org serves it: an index of two pages,
// a base and an update, at addresses of their own below a dated path, which the index's @updated dates. The service index lists
// it while Mode.Vulnerabilities is set; the pages are a few hundred bytes.

// Paths of the vulnerability information.
const (
	vulnIndexPath  = "/v3/vulnerabilities/index.json"
	vulnPagePrefix = "/v3-vulnerabilities/"
	vulnBasePath   = vulnPagePrefix + "2026.12.01/vulnerability.base.json"
	vulnUpdatePath = vulnPagePrefix + "2026.12.01/2026.12.13/vulnerability.update.json"
)

// The two pages, by the package IDs they name in lower case.
const (
	// VulnBasePage is the base page: an advisory against the first versions of newtonsoft.json.
	VulnBasePage = `{"newtonsoft.json":[{"severity":2,"url":"` + Advisory + `","versions":"[13.0.1, 13.0.3)"}]}`
	// VulnUpdatePage is the update page: an advisory against contoso.util.
	VulnUpdatePage = `{"contoso.util":[{"severity":1,"url":"https://github.com/advisories/GHSA-aaaa-aaaa-0102","versions":"(, 2.0.0]"}]}`
	// VulnBaseUpdated and VulnUpdateUpdated are the pages' @updated.
	VulnBaseUpdated   = "2026-12-01T00:00:00Z"
	VulnUpdateUpdated = "2026-12-13T10:00:00Z"
)

// vulnIndexDoc is the index, with the pages on the API host.
func vulnIndexDoc(b bases) []byte {
	return []byte(`[{"@name":"base","@id":"` + b.api + vulnBasePath + `","@updated":"` + VulnBaseUpdated + `","comment":"The base data"},` +
		`{"@name":"update","@id":"` + b.api + vulnUpdatePath + `","@updated":"` + VulnUpdateUpdated + `","comment":"The update"}]`)
}

// vulnDoc is the document of a path of the vulnerability information; ok is false for a path that is none.
func vulnDoc(escaped string, b bases) (body []byte, ok bool) {
	switch escaped {
	case vulnIndexPath:
		return vulnIndexDoc(b), true
	case vulnBasePath:
		return []byte(VulnBasePage), true
	case vulnUpdatePath:
		return []byte(VulnUpdatePage), true
	}
	return nil, false
}

// isVulnPath reports whether an escaped path is one of the vulnerability information.
func isVulnPath(escaped string) bool {
	return escaped == vulnIndexPath || strings.HasPrefix(escaped, vulnPagePrefix)
}
