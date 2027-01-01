package repository

import (
	"encoding/json"

	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
)

// weakensVulnerabilities lists what the new member does less than the stored one: scanning off, fewer public advisories
// matched (always above auto above never), the malicious block off, the block on missing data off.
func weakensVulnerabilities(cur, next vuln.Settings) []string {
	var out []string
	if cur.Enabled && !next.Enabled {
		out = append(out, "enabled")
	}
	if matchRank(next.MatchPublicAdvisories) < matchRank(cur.MatchPublicAdvisories) {
		out = append(out, "matchPublicAdvisories")
	}
	if cur.BlockMalicious && !next.BlockMalicious {
		out = append(out, "blockMalicious")
	}
	if cur.OnMissingData == vuln.MissingBlock && next.OnMissingData != vuln.MissingBlock {
		out = append(out, "onMissingData")
	}
	return out
}

func matchRank(m vuln.MatchPublic) int {
	switch m {
	case vuln.MatchAlways:
		return 2
	case vuln.MatchNever:
		return 0
	}
	return 1
}

// weakenedVulnerabilities is the members the write weakens, for the audit event. A document without the member is the
// defaults (a replace that leaves it out resets it; a patch carries the stored member into the new document).
func weakenedVulnerabilities(cur, nd *Document) []string {
	before, after := vuln.DefaultSettings(), vuln.DefaultSettings()
	if cur.Vulnerabilities != nil {
		before = *cur.Vulnerabilities
	}
	if nd.Vulnerabilities != nil {
		after = *nd.Vulnerabilities
	}
	return weakensVulnerabilities(before, after)
}

// weakenedDistribution reports whether a write of rpm.distribution takes an RPM repository out of the advisories it is matched against, or
// takes back that it holds that distribution's packages: the blocks they set lift, as with the scanning off (formats/rpm.md R-RPM-027,
// Q-RPM-85340). Each setting is read beside its own document's address, whose change alone is judged by [upstreamWidens].
func weakenedDistribution(cur, nd *Document) bool {
	if nd.Class == Virtual {
		return false
	}
	stored, next := rpmDistribution(cur), rpmDistribution(nd)
	if stored == next {
		return false
	}
	before := rpmkey.EcosystemOf(stored, storedUpstreamURL(cur.Class, cur.Remote))
	after := rpmkey.EcosystemOf(next, storedUpstreamURL(nd.Class, nd.Remote))
	return before != "" && (after != before || next == "")
}

// rpmDistribution is rpm.distribution of a document, "" for none.
func rpmDistribution(d *Document) string {
	var m struct {
		Distribution string `json:"distribution"`
	}
	_ = json.Unmarshal(d.RPM, &m) //nolint:errcheck // a member that does not read was refused by its validation
	return m.Distribution
}
