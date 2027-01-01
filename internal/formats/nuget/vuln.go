package nuget

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/id"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-VULN-009,
// ADR-150): the core finds it with formats.CapabilitiesOf. The scanning matches the stored versions of a NuGet repository
// against the OSV records of the ecosystem "NuGet"; names are the lowercased IDs and versions the normalized versions of
// R-NUGET-003, in NuGet's version precedence.
var _ formats.VulnerabilityAdapter = (*Format)(nil)

// Ecosystem implements [formats.VulnerabilityAdapter]: the OSV ecosystem of NuGet.
func (*Format) Ecosystem() string { return "NuGet" }

// AdvisoryName implements [formats.VulnerabilityAdapter]: the ID of an advisory is lowercased as the canonical name of a
// stored package is (R-NUGET-003). An ID that no repository could hold (the upstream rule of R-NUGET-003) is refused.
func (*Format) AdvisoryName(n string) (string, bool) {
	if id.ValidateUpstream(n) != nil {
		return "", false
	}
	lower := id.Lower(n)
	if !id.ClientForm(lower) {
		return "", false
	}
	return lower, true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: a version of an advisory is normalized as
// package_versions.version of NuGet is (R-NUGET-003): the normalized version without build metadata, lowercased
// (Version.URLForm). A string NuGet does not parse is refused.
func (*Format) AdvisoryVersion(v string) (string, bool) {
	parsed, err := version.Parse(v)
	if err != nil {
		return "", false
	}
	return parsed.URLForm(), true
}

// CompareVersions implements [formats.VulnerabilityAdapter] with NuGet's version precedence (R-NUGET-003).
func (*Format) CompareVersions(a, b string) (int, error) {
	x, err := version.Parse(a)
	if err != nil {
		return 0, err
	}
	y, err := version.Parse(b)
	if err != nil {
		return 0, err
	}
	return version.Compare(x, y), nil
}

// Registration entries carry the vulnerabilities of Quader's data (R-VULN-032), so the package screens of a client show them:
// wherever the repository serves Quader's vulnerability information (mode local) and the NuGet data is complete, every entry of
// every class lists the advisories that affect its version, and Quader's list takes the place of an upstream's member passed
// through (Q-VULN-370). Of a name internal for an audit through the repository (R-VULN-010) only the versions copied from an upstream that
// the caller may read list any. Elsewhere the entries keep
// what they had: a local package none, a remote's or a virtual repository's the upstream's.

// regVulns is the advisory data the registration documents of one ID render from, once read has said whether Quader's data decides them.
type regVulns struct {
	lowerID string
	kind    registrationKind
	// d is nil where Quader's data does not decide the entries' vulnerabilities.
	d        formats.VulnerabilityData
	internal bool
	// copies are, of an internal name, the versions copied from an upstream that the caller is served.
	copies []string
}

// read reads what the documents of the ID through the repository rq addresses depend on, and returns the input of their validator and
// rendition key: the data's epoch, whether the name is internal and which of its versions are named all the same, "" where Quader's data
// does not decide and for a nil v, a document without entries. A leaf document has no catalog entry (R-NUGET-009), so the data decides
// only the index and the pages. The caller has decided the read of the package: an internal name's copies cost one statement, and the
// answer is the package's (R-BAS-081). No other table is read: the state and the claims are the replica's (formats.VulnerabilityData).
func (v *regVulns) read(ctx context.Context, rq *formats.Request) (string, error) {
	if v == nil || v.kind == kindLeaf || vulnModeOf(rq) != VulnInfoLocal {
		return "", nil
	}
	d := rq.Host.Vulnerabilities()
	st := d.State(vulnEcosystem)
	if !st.Complete {
		return "", nil
	}
	internal, err := d.InternalNames(ctx, ID, rq.Repo.Name, []string{v.lowerID})
	if err != nil {
		return "", err
	}
	v.d, v.internal = d, internal[v.lowerID]
	input := "/vulnerabilities/" + strconv.FormatInt(st.Epoch, 10) + "/" + strconv.FormatBool(v.internal)
	if !v.internal {
		return input, nil
	}
	copies, err := d.UpstreamVersions(ctx, rq, ID, []string{v.lowerID})
	if err != nil {
		return "", err
	}
	v.copies = copies[v.lowerID]
	return input + copiesKey(copies), nil
}

// regVuln is an element of an entry's vulnerabilities: the advisory's address by the url rule of R-VULN-017 and its severity as
// the string of R-VULN-018's integer.
type regVuln struct {
	AdvisoryURL string `json:"advisoryUrl"`
	Severity    string `json:"severity"`
}

// regAdvisory is an advisory of the ID with its affected entries prepared for many versions.
type regAdvisory struct {
	vuln    regVuln
	entries []*match.Entry
}

// byVersion returns the vulnerabilities of each version, by its URL form, for registration.Doc.Vulnerabilities: nil where
// Quader's data does not decide, an empty map for a name without advisories and for an internal one without copies, whose other
// versions list none. It reads the advisories of the ID in one query.
func (v *regVulns) byVersion(ctx context.Context, vs []rows.RegistrationVersion) (map[string]json.RawMessage, error) {
	if v == nil || v.d == nil {
		return nil, nil
	}
	out := map[string]json.RawMessage{}
	if v.internal && len(v.copies) == 0 {
		return out, nil
	}
	found, err := v.d.ForNames(ctx, vulnEcosystem, []string{v.lowerID})
	if err != nil {
		return nil, err
	}
	list := regAdvisories((*Format)(nil), v.lowerID, found[v.lowerID])
	for _, rv := range vs {
		if v.internal && !slices.Contains(v.copies, rv.LowerVersion) {
			continue
		}
		hits := affecting(list, rv.LowerVersion)
		if len(hits) == 0 {
			continue
		}
		b, err := json.Marshal(hits)
		if err != nil {
			return nil, err
		}
		out[rv.LowerVersion] = b
	}
	return out, nil
}

// regAdvisories prepares the entries of the ID in the advisories, those of all of them together.
func regAdvisories(ad match.Adapter, lowerID string, found []advisory.Advisory) []regAdvisory {
	list, entries := make([]regAdvisory, len(found)), make([][]advisory.Affected, len(found))
	for i, a := range found {
		list[i].vuln = regVuln{AdvisoryURL: advisory.URLOf(a.CanonicalID, a.Aliases), Severity: strconv.Itoa(nugetSeverity(a))}
		for _, e := range a.Affected {
			if e.Name == lowerID {
				entries[i] = append(entries[i], e)
			}
		}
	}
	for i, prepared := range match.PrepareGroups(ad, entries) {
		list[i].entries = prepared
	}
	return list
}

// affecting lists the advisories one of whose entries affects the version, one per address with the highest severity, ordered by
// address.
func affecting(list []regAdvisory, ver string) []regVuln {
	byURL := map[string]regVuln{}
	for _, p := range list {
		for _, e := range p.entries {
			if !e.Affects(ver).Affected {
				continue
			}
			if old, ok := byURL[p.vuln.AdvisoryURL]; !ok || old.Severity < p.vuln.Severity {
				byURL[p.vuln.AdvisoryURL] = p.vuln
			}
			break
		}
	}
	out := make([]regVuln, 0, len(byURL))
	for _, rv := range byURL {
		out = append(out, rv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AdvisoryURL < out[j].AdvisoryURL })
	return out
}
