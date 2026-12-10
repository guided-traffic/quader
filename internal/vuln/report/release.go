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

// heldCover refines a repository's coverage by what it holds, for the summary (R-VULN-021, Q-VULN-346): a repository whose every version
// would say the same reason it is not matched is not covered by that reason, so that the coverage never counts as scanned a repository
// none of whose versions is. A Debian repository that lists files in suites none of which stands for a release says no_release; a
// repository of images whose manifests are none an image or an index says not_an_image. A repository the scanning would not match anyway,
// one that holds nothing, and one that holds something matched stay as coverOf decided. suites are the suites that list a file (nil for
// none); noImages that every manifest the repository holds is another artifact.
func heldCover(eval vuln.Evaluation, state vuln.CheckState, format string, suites []string, noImages bool) (vuln.Evaluation, vuln.CheckState) {
	switch {
	case format == debFormat && len(suites) > 0 && !advisorykey.Released(suites):
		return releaseCoverage(eval, state, true)
	case noImages && (state == vuln.CheckChecked || state == vuln.CheckNoDatabase):
		return vuln.EvaluationNotCovered, vuln.CheckNotAnImage
	}
	return eval, state
}

// matchable reports whether a repository's coverage is one that what it holds may refine (heldCover): it would be checked, or waits for
// its data.
func matchable(state vuln.CheckState) bool {
	return state == vuln.CheckChecked || state == vuln.CheckNoAdvisoryData || state == vuln.CheckNoDatabase
}

// held reads what heldCover needs of the repositories, one statement per format: the suites of the Debian repositories that list a file,
// and the repositories of images that hold no image.
func (s *Service) held(ctx context.Context, deb, oci []int64) (map[int64][]string, map[int64]bool, error) {
	suites, err := s.st.DebRepositorySuites(ctx, deb)
	if err != nil {
		return nil, nil, err
	}
	noImages, err := s.st.OCIRepositoriesWithoutImages(ctx, oci)
	if err != nil {
		return nil, nil, err
	}
	return suites, noImages, nil
}
