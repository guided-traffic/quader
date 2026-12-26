package report

import (
	"context"
	"iter"
	"maps"
	"slices"

	apkkey "github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	debkey "github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// The formats whose versions are matched per release: Debian's by the release a suite names (formats/debian.md Q-DEB-149), apk's by the
// branch a directory names (formats/alpine.md R-APK-023), an RPM remote's by the release its release or its path names (formats/rpm.md
// R-RPM-027).
const (
	debFormat = "deb"
	apkFormat = "apk"
	rpmFormat = "rpm"
)

// unreleased returns the holders of Debian, apk or RPM packages that stand in no release: a Debian file published only in suites that name
// no release of Debian, an apk file only in directories that name no branch the data has an entry of (apkBranches), an RPM that names no
// release the data has an entry of (rpmReleases). Their advisories are matched per release, so such a version is not matched (R-VULN-039
// no_release). Nil for another format; a holder without a live file is not in it. data is the state of the advisory data the answer is computed on.
func (s *Service) unreleased(ctx context.Context, format string, holders []store.Candidate, data map[string]DataInfo) (map[holderKey]bool, error) {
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
		has, err := s.apkBranches(ctx, data, maps.Values(dirs))
		if err != nil {
			return nil, err
		}
		for h, d := range dirs {
			if apkUnreleased(d, has) {
				add(h)
			}
		}
	case rpmFormat:
		files, err := s.st.RPMHolderFiles(ctx, holders)
		if err != nil {
			return nil, err
		}
		has, err := s.rpmReleases(ctx, data, maps.Values(files))
		if err != nil {
			return nil, err
		}
		for h, f := range files {
			if rpmUnreleased(f, has) {
				add(h)
			}
		}
	default:
		return nil, nil
	}
	return out, nil
}

// rpmReleases answers which releases of an RPM ecosystem its data covers: of those the packages name, the ones it has an entry of, in one
// statement per ecosystem (formats/rpm.md Q-RPM-13860). While an ecosystem's data is not complete every release of it counts as covered,
// as apkBranches says.
func (s *Service) rpmReleases(ctx context.Context, data map[string]DataInfo, held iter.Seq[[]store.RPMPackage]) (rpmCovered, error) {
	named := map[string]map[string]bool{}
	for packages := range held {
		for _, p := range packages {
			eco := rpmkey.EcosystemOfUpstream(p.Upstream)
			if r, ok := rpmkey.ReleaseIn(p.Upstream, p.Path, p.EVR); ok && data[eco].Complete {
				if named[eco] == nil {
					named[eco] = map[string]bool{}
				}
				named[eco][r] = true
			}
		}
	}
	covered := map[string]map[string]bool{}
	for eco, releases := range named {
		has, err := s.st.ReleasesWithEntries(ctx, eco, slices.Sorted(maps.Keys(releases)))
		if err != nil {
			return nil, err
		}
		covered[eco] = has
	}
	return func(ecosystem, release string) bool { return !data[ecosystem].Complete || covered[ecosystem][release] }, nil
}

// rpmCovered reports whether the data of an RPM ecosystem covers a release of it.
type rpmCovered func(ecosystem, release string) bool

// rpmUnreleased reports whether none of the places an RPM version, or a package of an RPM remote, stands in is in a release the data
// covers (false without a place: it holds none).
func rpmUnreleased(places []store.RPMPackage, has rpmCovered) bool {
	for _, p := range places {
		of := func(release string) bool { return has(rpmkey.EcosystemOfUpstream(p.Upstream), release) }
		if rpmkey.Released(p.Upstream, p.Path, p.EVR, of) {
			return false
		}
	}
	return len(places) > 0
}

// apkBranches answers which branches of the directories Alpine's data covers: those it has an entry of, in one statement however many
// directories (formats/alpine.md Q-APK-11840). While the data is not complete every branch counts as covered, so that a package in one
// says it waits for the data and not that it stands in no release.
func (s *Service) apkBranches(ctx context.Context, data map[string]DataInfo, dirs iter.Seq[store.ApkDirs]) (func(branch string) bool, error) {
	if !data[apkkey.Ecosystem].Complete {
		return func(string) bool { return true }, nil
	}
	named := map[string]bool{}
	for d := range dirs {
		for _, dir := range d.Dirs {
			if b, ok := apkkey.BranchOf(d.Upstream, dir); ok {
				named[b] = true
			}
		}
	}
	covered, err := s.st.ReleasesWithEntries(ctx, apkkey.Ecosystem, slices.Sorted(maps.Keys(named)))
	if err != nil {
		return nil, err
	}
	return func(branch string) bool { return covered[branch] }, nil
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
// none of whose versions is. A Debian, apk or RPM repository that holds files and none in a release says no_release (unreleased); a repository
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

// apkUnreleased reports whether none of the directories that hold an apk version, or a package of an apk repository, names a branch the
// data covers (false without a directory: it holds none).
func apkUnreleased(d store.ApkDirs, has func(branch string) bool) bool {
	return len(d.Dirs) > 0 && !apkkey.Released(d.Upstream, d.Dirs, has)
}

// matchable reports whether a repository's coverage is one that what it holds may refine (heldCover): it would be checked, or waits for
// its data.
func matchable(state vuln.CheckState) bool {
	return state == vuln.CheckChecked || state == vuln.CheckNoAdvisoryData || state == vuln.CheckNoDatabase
}

// heldIDs are the repositories what they hold may refine, by format.
type heldIDs struct{ deb, apk, rpm, oci []int64 }

// held reads what heldCover needs of the repositories, one statement per format, one for apk's branches and one per ecosystem of RPM:
// which Debian, apk and RPM repositories hold files and none in a release, and which repositories of images hold no image.
func (s *Service) held(ctx context.Context, ids heldIDs, data map[string]DataInfo) (unreleased, noImages map[int64]bool, err error) {
	suites, err := s.st.DebRepositorySuites(ctx, ids.deb)
	if err != nil {
		return nil, nil, err
	}
	dirs, err := s.st.ApkRepositoryDirs(ctx, ids.apk)
	if err != nil {
		return nil, nil, err
	}
	has, err := s.apkBranches(ctx, data, maps.Values(dirs))
	if err != nil {
		return nil, nil, err
	}
	places, err := s.st.RPMRepositoryPlaces(ctx, ids.rpm)
	if err != nil {
		return nil, nil, err
	}
	hasRPM, err := s.rpmReleases(ctx, data, maps.Values(places))
	if err != nil {
		return nil, nil, err
	}
	unreleased = map[int64]bool{}
	for id, list := range suites {
		unreleased[id] = debUnreleased(list)
	}
	for id, d := range dirs {
		unreleased[id] = apkUnreleased(d, has)
	}
	for id, p := range places {
		unreleased[id] = rpmUnreleased(p, hasRPM)
	}
	if noImages, err = s.st.OCIRepositoriesWithoutImages(ctx, ids.oci); err != nil {
		return nil, nil, err
	}
	return unreleased, noImages, nil
}
