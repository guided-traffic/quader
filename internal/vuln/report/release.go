package report

import (
	"context"

	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	debkey "github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The formats whose versions are matched per release: Debian's by the release a suite names (formats/debian.md Q-DEB-149), apk's by the
// branch a directory names (formats/alpine.md R-APK-023).
const (
	debFormat = "deb"
	apkFormat = "apk"
)

// unreleased returns the holders of Debian or apk packages that stand in no release: a Debian file published only in suites that name no
// release of Debian, an apk file only in directories that name no branch of Alpine. Their advisories are matched per release, so such a
// version is not matched (R-VULN-039 no_release). Nil for another format; a holder without a live file is not in it.
func (s *Service) unreleased(ctx context.Context, format string, holders []store.Candidate) (map[holderKey]bool, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	out := map[holderKey]bool{}
	add := func(h store.Candidate) {
		out[holderKey{h.RepoID, gradeKey{Name: h.Package, Version: h.Version}}] = true
	}
	switch format {
	case debFormat:
		suites, err := s.st.DebHolderSuites(ctx, holders)
		if err != nil {
			return nil, err
		}
		for h, list := range suites {
			if !debkey.Released(list) {
				add(h)
			}
		}
	case apkFormat:
		dirs, err := s.st.ApkHolderDirs(ctx, holders)
		if err != nil {
			return nil, err
		}
		for h, d := range dirs {
			if !apkkey.Released(d.Upstream, d.Dirs) {
				add(h)
			}
		}
	default:
		return nil, nil
	}
	return out, nil
}

// releaseCoverage refines a version's coverage by its release: a version the scanning would match, or would match once the data is
// complete, is not covered when it stands in no release (unreleased).
func releaseCoverage(eval vuln.Evaluation, state vuln.CheckState, unreleased bool) (vuln.Evaluation, vuln.CheckState) {
	if unreleased && (state == vuln.CheckChecked || state == vuln.CheckNoAdvisoryData) {
		return vuln.EvaluationNotCovered, vuln.CheckNoRelease
	}
	return eval, state
}

// heldCover refines a repository's coverage by what it holds, for the summary (R-VULN-021, Q-VULN-346): a repository whose every version
// would say the same reason it is not matched is not covered by that reason, so that the coverage never counts as scanned a repository
// none of whose versions is. A Debian or apk repository that holds files and none in a release says no_release (unreleased); a repository
// of images whose manifests are none an image or an index says not_an_image. A repository the scanning would not match anyway, one that
// holds nothing, and one that holds something matched stay as coverOf decided. noImages is that every manifest the repository holds is
// another artifact.
func heldCover(eval vuln.Evaluation, state vuln.CheckState, unreleased, noImages bool) (vuln.Evaluation, vuln.CheckState) {
	switch {
	case unreleased:
		return releaseCoverage(eval, state, true)
	case noImages && (state == vuln.CheckChecked || state == vuln.CheckNoDatabase):
		return vuln.EvaluationNotCovered, vuln.CheckNotAnImage
	}
	return eval, state
}

// debUnreleased reports whether a Debian repository's suites that list a file name none a release (nil: it lists none).
func debUnreleased(suites []string) bool { return len(suites) > 0 && !debkey.Released(suites) }

// apkUnreleased reports whether an apk repository's directories that hold a package name none a branch (none: it holds none).
func apkUnreleased(d store.ApkDirs) bool {
	return len(d.Dirs) > 0 && !apkkey.Released(d.Upstream, d.Dirs)
}

// matchable reports whether a repository's coverage is one that what it holds may refine (heldCover): it would be checked, or waits for
// its data.
func matchable(state vuln.CheckState) bool {
	return state == vuln.CheckChecked || state == vuln.CheckNoAdvisoryData || state == vuln.CheckNoDatabase
}

// held reads what heldCover needs of the repositories, one statement per format: which Debian and apk repositories hold files and none
// in a release, and which repositories of images hold no image.
func (s *Service) held(ctx context.Context, deb, apk, oci []int64) (unreleased, noImages map[int64]bool, err error) {
	suites, err := s.st.DebRepositorySuites(ctx, deb)
	if err != nil {
		return nil, nil, err
	}
	dirs, err := s.st.ApkRepositoryDirs(ctx, apk)
	if err != nil {
		return nil, nil, err
	}
	unreleased = map[int64]bool{}
	for id, list := range suites {
		unreleased[id] = debUnreleased(list)
	}
	for id, d := range dirs {
		unreleased[id] = apkUnreleased(d)
	}
	if noImages, err = s.st.OCIRepositoriesWithoutImages(ctx, oci); err != nil {
		return nil, nil, err
	}
	return unreleased, noImages, nil
}
