package report

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// debFormat is the format whose versions are matched per release of Debian (formats/debian.md Q-DEB-149).
const debFormat = "deb"

// unreleased returns the holders of Debian packages whose files are published only in suites that name no release of Debian: Debian's
// advisories are matched per release, so such a version is not matched (R-VULN-039 no_release). Nil for another format; a holder
// without a live file is not in it.
func (s *Service) unreleased(ctx context.Context, format string, holders []store.Candidate) (map[holderKey]bool, error) {
	if format != debFormat || len(holders) == 0 {
		return nil, nil
	}
	suites, err := s.st.DebHolderSuites(ctx, holders)
	if err != nil {
		return nil, err
	}
	out := map[holderKey]bool{}
	for h, list := range suites {
		if !advisorykey.Released(list) {
			out[holderKey{h.RepoID, gradeKey{Name: h.Package, Version: h.Version}}] = true
		}
	}
	return out, nil
}

// releaseCoverage refines a Debian version's coverage by its release: a version the scanning would match, or would match once the data
// is complete, is not covered when no suite it is published in names a release (unreleased).
func releaseCoverage(eval vuln.Evaluation, state vuln.CheckState, unreleased bool) (vuln.Evaluation, vuln.CheckState) {
	if unreleased && (state == vuln.CheckChecked || state == vuln.CheckNoAdvisoryData) {
		return vuln.EvaluationNotCovered, vuln.CheckNoRelease
	}
	return eval, state
}
