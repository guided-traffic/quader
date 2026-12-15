package imagescan

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
)

// Grype's JSON report (R-VULN-057), read as Trivy's is (R-VULN-048): untrusted input, within the same bounds, every identifier by the rule
// of R-VULN-006 and every text cleaned and cut, into the same detection. What is read:
//
//	matches[].vulnerability             the advisory: id, namespace, severity, description, urls, cvss, cwes and the fix
//	matches[].relatedVulnerabilities    the advisory's aliases, and its text and CVSS where the match's own entry has none
//	matches[].artifact                  the package of the image: type, name, version and, for a language package, where it lies
//	distro                              the distribution the detection matched against
//
// EPSS and KEV in the report are not read: KEV comes from Quader's own catalog as for every finding (R-VULN-008), and EPSS from the
// source epss when an operator switched it on (R-VULN-030).

type grypeReport struct {
	Matches    []grypeMatch `json:"matches"`
	Distro     *grypeDistro `json:"distro"`
	Descriptor struct {
		Name string `json:"name"`
	} `json:"descriptor"`
}

type grypeDistro struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type grypeMatch struct {
	Vulnerability grypeVulnerability   `json:"vulnerability"`
	Related       []grypeVulnerability `json:"relatedVulnerabilities"`
	Artifact      struct {
		Name      string `json:"name"`
		Version   string `json:"version"`
		Type      string `json:"type"`
		Locations []struct {
			Path string `json:"path"`
		} `json:"locations"`
	} `json:"artifact"`
}

type grypeVulnerability struct {
	ID          string      `json:"id"`
	Namespace   string      `json:"namespace"`
	Severity    string      `json:"severity"`
	Description string      `json:"description"`
	URLs        []string    `json:"urls"`
	DataSource  string      `json:"dataSource"`
	CVSS        []grypeCVSS `json:"cvss"`
	CWEs        []struct {
		CWE string `json:"cwe"`
	} `json:"cwes"`
	Fix struct {
		Versions []string `json:"versions"`
		State    string   `json:"state"`
	} `json:"fix"`
}

type grypeCVSS struct {
	Source  string `json:"source"`
	Type    string `json:"type"`
	Version string `json:"version"`
	Vector  string `json:"vector"`
	Metrics struct {
		BaseScore float64 `json:"baseScore"`
	} `json:"metrics"`
}

// osPackageType reports whether t is one of Syft's types of the packages of a distribution; every other type is a language package
// (class lang-pkgs).
func osPackageType(t string) bool {
	switch t {
	case "apk", "deb", "rpm", "alpm", "portage", "nix":
		return true
	}
	return false
}

// ParseGrypeReport reads Grype's JSON report within limit bytes into a detection, one advisory per identifier with the components it
// affects, as ParseReport reads Trivy's.
func ParseGrypeReport(r io.Reader, limit int64) (Detection, error) {
	var rep grypeReport
	dec := json.NewDecoder(io.LimitReader(r, limit+1))
	if err := dec.Decode(&rep); err != nil {
		return Detection{}, fmt.Errorf("the analyser's report: %w", err)
	}
	if dec.More() {
		return Detection{}, fmt.Errorf("the analyser's report holds more than one document or exceeds %d bytes", limit)
	}
	if rep.Descriptor.Name != "grype" {
		return Detection{}, fmt.Errorf("the analyser's report is no report of grype (descriptor %q)", cut(rep.Descriptor.Name, 32))
	}
	det := Detection{}
	if rep.Distro != nil {
		det.OSFamily, det.OSName = cut(rep.Distro.Name, 64), cut(rep.Distro.Version, 64)
	}
	byID := map[string]*Advisory{}
	for _, m := range rep.Matches {
		if err := addGrypeMatch(byID, m); err != nil {
			return Detection{}, err
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	det.Advisories = make([]Advisory, 0, len(ids))
	for _, id := range ids {
		a := byID[id]
		sort.Slice(a.Components, func(i, j int) bool { return lessComponent(a.Components[i], a.Components[j]) })
		sort.Strings(a.Aliases)
		det.Advisories = append(det.Advisories, *a)
	}
	return det, nil
}

func addGrypeMatch(byID map[string]*Advisory, m grypeMatch) error {
	v := m.Vulnerability
	if !advisoryID.MatchString(v.ID) {
		return nil
	}
	a := byID[v.ID]
	if a == nil {
		if len(byID) >= maxAdvisories {
			return fmt.Errorf("the analyser's report names more than %d advisories", maxAdvisories)
		}
		a = newGrypeAdvisory(v, m.Related)
		byID[v.ID] = a
	}
	if len(a.Components) >= maxComponents {
		return nil
	}
	typ := cut(m.Artifact.Type, 64)
	c := Component{Type: typ, Class: "lang-pkgs", Name: cut(m.Artifact.Name, maxComponentField), Version: cut(m.Artifact.Version, maxComponentField)}
	if osPackageType(m.Artifact.Type) {
		c.Class = "os-pkgs"
	} else if len(m.Artifact.Locations) > 0 {
		c.Path = cut(m.Artifact.Locations[0].Path, maxComponentField)
	}
	c.FixState = grypeFixState(v.Fix.State)
	if c.FixState == "fixed" && len(v.Fix.Versions) > 0 {
		c.FixedVersion = cut(v.Fix.Versions[0], maxComponentField)
	}
	for _, have := range a.Components {
		if have == c {
			return nil
		}
	}
	a.Components = append(a.Components, c)
	return nil
}

func newGrypeAdvisory(v grypeVulnerability, related []grypeVulnerability) *Advisory {
	a := &Advisory{ID: v.ID, Severity: grypeSeverity(v.Severity), SeveritySource: sourceOfNamespace(v.Namespace), CVSSScore: -1}
	description := v.Description
	cvss := v.CVSS
	for _, r := range related {
		if r.ID == v.ID {
			if description == "" {
				description = r.Description
			}
			if len(cvss) == 0 {
				cvss = r.CVSS
			}
			continue
		}
		if advisoryID.MatchString(r.ID) && len(a.Aliases) < maxReferences && !contains(a.Aliases, r.ID) {
			a.Aliases = append(a.Aliases, r.ID)
		}
	}
	a.Description = cut(clean(description), maxDetailsBytes)
	a.Title = cut(clean(firstLine(description)), maxSummaryBytes)
	a.CVSSScore, a.CVSSVersion, a.CVSSVector = bestGrypeCVSS(cvss)
	urls := append([]string{v.DataSource}, v.URLs...)
	for _, u := range urls {
		if len(a.References) >= maxReferences {
			break
		}
		if (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) && !contains(a.References, u) {
			a.References = append(a.References, cut(u, 2048))
		}
	}
	for _, c := range v.CWEs {
		if len(a.CWEs) >= maxCWEs {
			break
		}
		if cweID.MatchString(c.CWE) && !contains(a.CWEs, c.CWE) {
			a.CWEs = append(a.CWEs, c.CWE)
		}
	}
	return a
}

// grypeSeverity maps Grype's level onto Quader's as severityOf does Trivy's; Grype's Negligible (a distribution's "unimportant") is low,
// as Trivy maps the same entry.
func grypeSeverity(s string) advisory.Severity {
	if strings.EqualFold(s, "Negligible") {
		return advisory.SeverityLow
	}
	return severityOf(s)
}

// sourceOfNamespace names the source of a match's severity by the namespace of its entry: "alpine" of "alpine:distro:alpine:3.12",
// "nvd" of "nvd:cpe", "github" of "github:language:go".
func sourceOfNamespace(ns string) string {
	if i := strings.IndexByte(ns, ':'); i >= 0 {
		ns = ns[:i]
	}
	return cut(ns, 64)
}

// bestGrypeCVSS picks the newest version among the primary scores, else among all; the order of the report breaks a tie, so two runs agree.
func bestGrypeCVSS(all []grypeCVSS) (float64, string, string) {
	best, bestRank := -1, -1
	for i, c := range all {
		if c.Metrics.BaseScore <= 0 || c.Metrics.BaseScore > 10 {
			continue
		}
		rank := cvssRank(c.Version)
		if strings.EqualFold(c.Type, "Primary") {
			rank += 10
		}
		if rank > bestRank {
			best, bestRank = i, rank
		}
	}
	if best < 0 {
		return -1, "", ""
	}
	c := all[best]
	ver := c.Version
	if cvssRank(ver) == 0 {
		ver = ""
	}
	return c.Metrics.BaseScore, ver, cut(c.Vector, 256)
}

func cvssRank(version string) int {
	switch version {
	case "4.0":
		return 4
	case "3.1":
		return 3
	case "3.0":
		return 2
	case "2.0":
		return 1
	}
	return 0
}

// grypeFixState maps Grype's fix state onto the component's: fixed, not-fixed, wont-fix, or empty for unknown.
func grypeFixState(s string) string {
	switch s {
	case "fixed", "not-fixed", "wont-fix":
		return s
	}
	return ""
}

// trivyFixState maps Trivy's status of a vulnerability onto the component's fix state.
func trivyFixState(s string) string {
	switch s {
	case "fixed":
		return "fixed"
	case "affected", "fix_deferred", "under_investigation":
		return "not-fixed"
	case "will_not_fix":
		return "wont-fix"
	}
	return ""
}
