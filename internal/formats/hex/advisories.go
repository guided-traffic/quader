package hex

import (
	"context"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-VULN-009, R-HEX-024): the
// scanning matches the stored releases of a Hex repository against the OSV records of the ecosystem "Hex" (the Erlang Ecosystem
// Foundation's CNA, EEF-, and the GitHub Advisory Database), whose package is the name as Hex writes it and whose versions are Elixir's.
//
// The same data reaches the client: Mix reads a package's advisories from packages/<name>, warns of them in deps.get and fails on them in
// hex.audit. Every class writes them from Quader's own data and sends nothing out (Q-HEX-34):
//
//	GET packages/<name>  ─▶ the releases the caller reads ─▶ advise ─▶ advisories, and each release's advisory_indexes
//	GET versions         ─▶ the releases the caller reads ─▶ withAdvisories ─▶ each package's with_advisories
//
// Both are empty while the installation does not answer from its own data (LocalByDefault: vulnerabilities.enabled and the OSV source not
// off) or the ecosystem's data is not complete (H-4464). Of a name internal for the repository (R-VULN-010) the releases copied from an
// upstream alone are marked; the public advisories are withheld from the repository's own.
var _ formats.VulnerabilityAdapter = (*Format)(nil)

// advisoryEcosystem is OSV's ecosystem of hex.pm [V-live].
const advisoryEcosystem = "Hex"

// osvAPIBase is where a record is read as JSON, Hex's api_url: hex.pm's own registry writes the same.
const osvAPIBase = "https://api.osv.dev/v1/vulns/"

// Ecosystem implements [formats.VulnerabilityAdapter].
func (*Format) Ecosystem() string { return advisoryEcosystem }

// AdvisoryName implements [formats.VulnerabilityAdapter]: a record's package is the name as written (R-HEX-003); a name no Hex
// repository could hold is refused.
func (*Format) AdvisoryName(n string) (string, bool) {
	if hexver.ValidLegacyName(n) != nil {
		return "", false
	}
	return n, true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: a record's version in the form a release has, one written without its minor
// or its patch filled with zeros, as OSV's order of SEMVER events reads it (Q-HEX-81). A string that is no version is refused.
func (*Format) AdvisoryVersion(v string) (string, bool) {
	for strings.Count(v, ".") < 2 && !strings.ContainsAny(v, "-+") {
		v += ".0"
	}
	p, err := hexver.Parse(v)
	if err != nil {
		return "", false
	}
	return p.String(), true
}

// CompareVersions implements [formats.VulnerabilityAdapter] with Elixir's order (hexver.Compare, R-HEX-003).
func (*Format) CompareVersions(a, b string) (int, error) {
	x, err := hexver.Parse(a)
	if err != nil {
		return 0, err
	}
	y, err := hexver.Parse(b)
	if err != nil {
		return 0, err
	}
	return hexver.Compare(x, y), nil
}

// advise writes the advisories of the package into its Package: those that affect a release the message lists, and each release's
// indexes of them (R-HEX-024). An advisory of releases the caller does not see alone is left out.
func (f *Format) advise(ctx context.Context, rq *formats.Request, msg *registry.Package) error {
	found, copies, err := advisoriesOf(ctx, rq, []string{msg.Name})
	if err != nil {
		return err
	}
	groups := groupAdvisories(found[msg.Name])
	for j, affects := range prepareGroups(f, msg.Name, copies[msg.Name], groups) {
		at, hit := uint32(len(msg.Advisories)), false //nolint:gosec // G115: at most vuln/store's 50,000 rows
		for i := range msg.Releases {
			if affects(msg.Releases[i].Version) {
				msg.Releases[i].AdvisoryIndexes = append(msg.Releases[i].AdvisoryIndexes, at)
				hit = true
			}
		}
		if hit {
			msg.Advisories = append(msg.Advisories, renderAdvisory(msg.Name, groups[j]))
		}
	}
	return nil
}

// withAdvisories writes into each package of Versions the indexes of its releases an advisory affects (R-HEX-012, R-HEX-024).
func (f *Format) withAdvisories(ctx context.Context, rq *formats.Request, msg *registry.Versions) error {
	names := make([]string, len(msg.Packages))
	for i, p := range msg.Packages {
		names[i] = p.Name
	}
	found, copies, err := advisoriesOf(ctx, rq, names)
	if err != nil {
		return err
	}
	for i := range msg.Packages {
		p := &msg.Packages[i]
		affects := prepareGroups(f, p.Name, copies[p.Name], groupAdvisories(found[p.Name]))
		for j, v := range p.Versions {
			if slices.ContainsFunc(affects, func(a func(string) bool) bool { return a(v) }) {
				p.WithAdvisories = append(p.WithAdvisories, int32(j)) //nolint:gosec // G115: a package's releases, far below 2^31
			}
		}
	}
	return nil
}

// advisoriesOf reads the advisories of names the repository answers (the comment at the top of this file), those not withdrawn, by name.
// copies are, of each internal name among them, the releases copied from an upstream that the caller is served, the only ones its
// advisories are said of; an internal name without one is left out. One statement more, only where a claimed name has an advisory.
func advisoriesOf(ctx context.Context, rq *formats.Request, names []string) (found map[string][]advisory.Advisory, copies map[string][]string, err error) {
	d := rq.Host.Vulnerabilities()
	if len(names) == 0 || !d.LocalByDefault() || !d.State(advisoryEcosystem).Complete {
		return nil, nil, nil
	}
	found, err = d.ForNames(ctx, advisoryEcosystem, names)
	if err != nil || len(found) == 0 {
		return nil, nil, err
	}
	hit := slices.Sorted(maps.Keys(found))
	internal, err := d.InternalNames(ctx, ID, rq.Repo.Name, hit)
	if err != nil {
		return nil, nil, err
	}
	if claimed := slices.DeleteFunc(hit, func(n string) bool { return !internal[n] }); len(claimed) > 0 {
		if copies, err = d.UpstreamVersions(ctx, rq, ID, claimed); err != nil {
			return nil, nil, err
		}
	}
	for n, list := range found {
		if internal[n] && len(copies[n]) == 0 {
			delete(found, n)
			continue
		}
		found[n] = slices.DeleteFunc(slices.Clone(list), advisory.Advisory.IsWithdrawn)
	}
	return found, copies, nil
}

// advisoryGroup is the records of a package that share a canonical identifier, one advisory of the answer: a record of the EEF and
// GitHub's of the same CVE. The first is the record published under the canonical identifier where there is one.
type advisoryGroup []advisory.Advisory

// groupAdvisories groups records by canonical identifier, in the order of the identifiers their first records were published under.
func groupAdvisories(list []advisory.Advisory) []advisoryGroup {
	var out []advisoryGroup
	at := map[string]int{}
	for _, a := range list {
		i, ok := at[a.CanonicalID]
		switch {
		case !ok:
			at[a.CanonicalID] = len(out)
			out = append(out, advisoryGroup{a})
		case a.ID == a.CanonicalID:
			out[i] = slices.Insert(out[i], 0, a)
		default:
			out[i] = append(out[i], a)
		}
	}
	slices.SortFunc(out, func(x, y advisoryGroup) int { return strings.Compare(x[0].ID, y[0].ID) })
	return out
}

// prepareGroups returns each group's answer to "does it affect this version of the package": any entry of the name in any of its records,
// and where only is not empty (advisoriesOf, copies) none but its versions.
func prepareGroups(a match.Adapter, name string, only []string, groups []advisoryGroup) []func(version string) bool {
	entries := make([][]advisory.Affected, len(groups))
	for i, g := range groups {
		for _, r := range g {
			for _, e := range r.Affected {
				if e.Name == name {
					entries[i] = append(entries[i], e)
				}
			}
		}
	}
	out := make([]func(string) bool, len(groups))
	for i, prepared := range match.PrepareGroups(a, entries) {
		out[i] = func(v string) bool {
			if len(only) > 0 && !slices.Contains(only, v) {
				return false
			}
			return slices.ContainsFunc(prepared, func(e *match.Entry) bool { return e.Affects(v).Affected })
		}
	}
	return out
}

// severityOf is one of Quader's levels as Hex's AdvisorySeverity, nil for a level the record leaves unknown.
func severityOf(l advisory.Severity) *registry.Severity {
	var s registry.Severity
	switch l {
	case advisory.SeverityNone:
		s = registry.SeverityNone
	case advisory.SeverityLow:
		s = registry.SeverityLow
	case advisory.SeverityMedium:
		s = registry.SeverityMedium
	case advisory.SeverityHigh:
		s = registry.SeverityHigh
	case advisory.SeverityCritical:
		s = registry.SeverityCritical
	default:
		return nil
	}
	return &s
}

// renderAdvisory is one advisory of a Package (R-HEX-024): the first record's identifier, summary, severity and score, the other
// identifiers of the group as aliases, by which Mix folds an advisory's copies into one and matches ignore_advisories.
func renderAdvisory(name string, g advisoryGroup) registry.Advisory {
	h := g[0]
	out := registry.Advisory{ID: h.ID, Summary: h.Summary, APIURL: osvAPIBase + url.PathEscape(h.ID)}
	switch {
	case out.Summary != "":
	case h.Kind == advisory.KindMalicious:
		out.Summary = "Malicious code in " + name
	default:
		out.Summary = h.ID
	}
	for _, r := range g {
		for _, x := range append(slices.Clone(r.Aliases), r.ID, r.CanonicalID) {
			if x != "" && x != out.ID && !slices.Contains(out.Aliases, x) {
				out.Aliases = append(out.Aliases, x)
			}
		}
	}
	slices.Sort(out.Aliases)
	out.HTMLURL = advisory.URLOf(out.ID, out.Aliases)
	out.Severity = severityOf(h.Severity)
	if h.CVSS.Present() {
		score := float32(h.CVSS.Score)
		out.CVSSScore = &score
	}
	return out
}
