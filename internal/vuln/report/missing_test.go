package report

import (
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-001, R-VULN-020: a version that is not checked names what it is missing whether or not its repository blocks it, so that the
// version page says why it is not checked: a package its advisory data, an image the state of its scan, nothing for a version that is
// checked, internal or not covered. Unit, microseconds.
func TestR_VULN_020_AVersionThatIsNotCheckedNamesWhatItIsMissing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		image bool
		e     vuln.Evaluation
		cause vuln.MissingCause
		want  vuln.MissingCause
	}{
		{"a package waiting for its data", false, vuln.EvaluationPendingData, "", vuln.MissingAdvisoryData},
		{"a checked package", false, vuln.EvaluationEvaluated, "", ""},
		{"an internal package", false, vuln.EvaluationInternal, "", ""},
		{"a package not covered", false, vuln.EvaluationNotCovered, "", ""},
		{"an image without a database", true, vuln.EvaluationPendingData, vuln.MissingImageDatabase, vuln.MissingImageDatabase},
		{"an image not scanned yet", true, vuln.EvaluationPendingScan, vuln.MissingImageNotScanned, vuln.MissingImageNotScanned},
		{"an image over the limits", true, vuln.EvaluationScanFailed, vuln.MissingImageOverLimits, vuln.MissingImageOverLimits},
		{"an image being scanned again", true, vuln.EvaluationPendingScan, "", ""},
		{"an image not covered", true, vuln.EvaluationNotCovered, vuln.MissingImageNotScanned, ""},
	} {
		if got := notChecked(tc.image, tc.e, tc.cause); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// R-VULN-021: the coverage counts a repository waiting for its data by what it waits for: a repository of images for the database for
// images, every other for its advisory data. Unit, microseconds.
func TestR_VULN_021_TheCoverageCountsARepositoryByWhatItWaitsFor(t *testing.T) {
	var c Coverage
	c.add(vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, "npm")
	c.add(vuln.EvaluationPendingData, vuln.CheckNoDatabase, advisory.EcosystemOCI)
	c.add(vuln.EvaluationEvaluated, vuln.CheckChecked, advisory.EcosystemOCI)
	c.add(vuln.EvaluationInternal, vuln.CheckInternal, "npm")
	c.add(vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned, "")
	want := Coverage{
		Evaluated: 1, PendingData: 1, PendingDatabase: 1, Internal: 1, NotCovered: 1,
		NotCoveredBy: []CoverageReason{{State: vuln.CheckFormatNotScanned, Count: 1}},
	}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("%+v, want %+v", c, want)
	}
}

// R-VULN-021, Q-VULN-343: a repository that is not covered is counted by the state that says why, as coverOf decides it from the
// repository's facts: a format without the adapter, the installation's scanning off (for a repository of images also the image
// scanning), an ecosystem the installation does not import (Q-VULN-344), the repository's own switch off, matchPublicAdvisories never,
// and a remote whose upstream is no public registry. Unit, microseconds; no data.
func TestR_VULN_021_ARepositoryThatIsNotCoveredIsCountedByWhy(t *testing.T) {
	on := coverFacts{Ecosystem: "npm", Installation: true, Imported: true, Repository: true, Complete: true}
	with := func(change func(*coverFacts)) coverFacts { f := on; change(&f); return f }
	for _, tc := range []struct {
		name string
		f    coverFacts
		want vuln.CheckState
	}{
		{"a format without the adapter", with(func(f *coverFacts) { f.Ecosystem = "" }), vuln.CheckFormatNotScanned},
		{"the installation's scanning off", with(func(f *coverFacts) { f.Installation = false }), vuln.CheckOffInstallation},
		{"the image scanning off", with(func(f *coverFacts) { f.Ecosystem, f.Imported = advisory.EcosystemOCI, false }), vuln.CheckOffInstallation},
		{"an ecosystem the installation does not import", with(func(f *coverFacts) { f.Imported, f.Complete = false, false }), vuln.CheckEcosystemNotImported},
		{"the repository's scanning off", with(func(f *coverFacts) { f.Repository = false }), vuln.CheckOffRepository},
		{"never matched", with(func(f *coverFacts) { f.Scope, f.MatchNever = evaluate.ScopeNotCovered, true }), vuln.CheckNotMatched},
		{"an upstream that is no public registry", with(func(f *coverFacts) { f.Scope = evaluate.ScopeNotCovered }), vuln.CheckUnknownUpstream},
	} {
		var c Coverage
		e, state := coverOf(tc.f)
		c.add(e, state, tc.f.Ecosystem)
		want := Coverage{NotCovered: 1, NotCoveredBy: []CoverageReason{{State: tc.want, Count: 1}}}
		if !reflect.DeepEqual(c, want) {
			t.Errorf("%s: %+v, want %+v", tc.name, c, want)
		}
	}
}

// R-VULN-021, Q-VULN-343: the reasons add up to the repositories that are not covered, the most repositories first and a tie in the
// order coverOf decides them, and a repository that is covered adds no reason. Unit, microseconds; no data.
func TestR_VULN_021_TheReasonsAddUpToTheRepositoriesNotCovered(t *testing.T) {
	var c Coverage
	c.add(vuln.EvaluationNotCovered, vuln.CheckUnknownUpstream, "npm")
	c.add(vuln.EvaluationEvaluated, vuln.CheckChecked, "npm")
	c.add(vuln.EvaluationNotCovered, vuln.CheckOffRepository, "NuGet")
	c.add(vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned, "")
	c.add(vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned, "")
	c.add(vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, "npm")
	c.add(vuln.EvaluationNotCovered, vuln.CheckEcosystemNotImported, "NuGet")
	c.sortReasons()
	want := []CoverageReason{
		{State: vuln.CheckFormatNotScanned, Count: 2},
		{State: vuln.CheckEcosystemNotImported, Count: 1},
		{State: vuln.CheckOffRepository, Count: 1},
		{State: vuln.CheckUnknownUpstream, Count: 1},
	}
	if c.NotCovered != 5 || !reflect.DeepEqual(c.NotCoveredBy, want) {
		t.Errorf("%d %+v, want 5 %+v", c.NotCovered, c.NotCoveredBy, want)
	}
}

// R-VULN-021, Q-VULN-345: a reason the repository's own settings decide names its first three repositories in byte order, so that the
// report leads to their settings; a reason of the format or the installation names none. Unit, microseconds; no data.
func TestR_VULN_021_AReasonOfTheRepositorysSettingsNamesItsRepositories(t *testing.T) {
	var c Coverage
	for _, name := range []string{"web/npm-old", "ops/npm-a", "web/npm-b", "ops/npm-c"} {
		c.addNamed(vuln.EvaluationNotCovered, vuln.CheckOffRepository, "npm", name)
	}
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckUnknownUpstream, "npm", "web/npm-mirror")
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned, "", "web/files")
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckEcosystemNotImported, "NuGet", "web/nuget")
	c.addNamed(vuln.EvaluationEvaluated, vuln.CheckChecked, "npm", "web/npm")
	c.sortReasons()
	want := []CoverageReason{
		{State: vuln.CheckOffRepository, Count: 4, Repositories: []string{"ops/npm-a", "ops/npm-c", "web/npm-b"}},
		{State: vuln.CheckFormatNotScanned, Count: 1},
		{State: vuln.CheckEcosystemNotImported, Count: 1},
		{State: vuln.CheckUnknownUpstream, Count: 1, Repositories: []string{"web/npm-mirror"}},
	}
	if !reflect.DeepEqual(c.NotCoveredBy, want) {
		t.Errorf("%+v, want %+v", c.NotCoveredBy, want)
	}
}

// R-VULN-021, Q-VULN-346: a repository none of whose versions the scanning matches is not covered, by the reason each of its versions
// says: a Debian repository whose suites name no release and an apk repository whose directories name no branch the advisory data has an
// entry of (no_release, Q-APK-11840), an RPM remote whose packages name no release it has an entry of (Q-RPM-13860), a repository of images that holds only other artifacts
// (not_an_image); one with a release's suite or an image beside them, one that holds nothing, one of another format and one already
// not covered stay as they were. The reason names its repositories. Unit, microseconds; no data.
func TestR_VULN_021_ARepositoryNoneOfWhoseVersionsIsMatchedIsNotCovered(t *testing.T) {
	checked, waits := vuln.EvaluationEvaluated, vuln.EvaluationPendingData
	inData := func(branch string) bool { return branch == "v3.25" }
	inRPMData := func(eco, release string) bool {
		return eco == "Rocky Linux" && release == "9" || eco == "openSUSE" && release == "Leap 15.6"
	}
	places := func(format string, list []string) (out []store.RPMPackage) {
		for _, s := range list {
			if format == "rpm" {
				out = append(out, store.RPMPackage{EVR: "0-0" + s, Path: "os/Packages", Upstream: "https://dl.rockylinux.org/pub/rocky/", Ecosystem: "Rocky Linux"})
			} else {
				out = append(out, store.RPMPackage{EVR: "0-0", Path: s, Upstream: "https://downloadcontentcdn.opensuse.org/", Ecosystem: "openSUSE"})
			}
		}
		return out
	}
	for _, tc := range []struct {
		name     string
		e        vuln.Evaluation
		state    vuln.CheckState
		format   string
		suites   []string // a Debian repository's suites, an apk or openSUSE repository's directories, the ends of an RPM repository's releases
		noImages bool
		want     vuln.CheckState
	}{
		{"own suites only", checked, vuln.CheckChecked, "deb", []string{"stable", "acme-prod"}, false, vuln.CheckNoRelease},
		{"own suites while the data is incomplete", waits, vuln.CheckNoAdvisoryData, "deb", []string{"internal"}, false, vuln.CheckNoRelease},
		{"a release's suite beside its own", checked, vuln.CheckChecked, "deb", []string{"acme-prod", "bookworm-security"}, false, vuln.CheckChecked},
		{"no suite that lists a file", checked, vuln.CheckChecked, "deb", nil, false, vuln.CheckChecked},
		{"own suites of a repository not matched", vuln.EvaluationNotCovered, vuln.CheckNotMatched, "deb", []string{"stable"}, false, vuln.CheckNotMatched},
		{"charts only", checked, vuln.CheckChecked, "oci", nil, true, vuln.CheckNotAnImage},
		{"charts only while no database is in use", waits, vuln.CheckNoDatabase, "oci", nil, true, vuln.CheckNotAnImage},
		{"an image among them", checked, vuln.CheckChecked, "oci", nil, false, vuln.CheckChecked},
		{"npm", checked, vuln.CheckChecked, "npm", nil, false, vuln.CheckChecked},
		{"apk outside a branch only", checked, vuln.CheckChecked, "apk", []string{"edge/main/x86_64", "own/x86_64"}, false, vuln.CheckNoRelease},
		{"apk in a branch beside them", checked, vuln.CheckChecked, "apk", []string{"edge/main/x86_64", "v3.25/main/x86_64"}, false, vuln.CheckChecked},
		{"apk in a branch without advisories only", checked, vuln.CheckChecked, "apk", []string{"v3.0/main/x86_64", "own/v1.4/x86_64"}, false, vuln.CheckNoRelease},
		{"apk in a branch with advisories beside it", checked, vuln.CheckChecked, "apk", []string{"v3.0/main/x86_64", "v3.25/main/x86_64"}, false, vuln.CheckChecked},
		{"apk holding nothing", checked, vuln.CheckChecked, "apk", nil, false, vuln.CheckChecked},
		{"rpm of no release only", checked, vuln.CheckChecked, "rpm", []string{""}, false, vuln.CheckNoRelease},
		{"rpm of a release beside it", checked, vuln.CheckChecked, "rpm", []string{"", ".el9_7"}, false, vuln.CheckChecked},
		{"rpm of a release without advisories only", checked, vuln.CheckChecked, "rpm", []string{".el7"}, false, vuln.CheckNoRelease},
		{"rpm holding nothing", checked, vuln.CheckChecked, "rpm", nil, false, vuln.CheckChecked},
		{"openSUSE's projects only", checked, vuln.CheckChecked, "opensuse", []string{"repositories/devel/leap/15.6/x86_64"}, false, vuln.CheckNoRelease},
		{"openSUSE's release beside them", checked, vuln.CheckChecked, "opensuse", []string{"repositories/devel/x86_64", "update/leap/15.6/oss/x86_64"}, false, vuln.CheckChecked},
		{"openSUSE's release without advisories only", checked, vuln.CheckChecked, "opensuse", []string{"update/leap/42.3/oss/x86_64"}, false, vuln.CheckNoRelease},
	} {
		unreleased := tc.format == "deb" && debUnreleased(tc.suites) || tc.format == "apk" && apkUnreleased(store.ApkDirs{Dirs: tc.suites}, inData) ||
			(tc.format == "rpm" || tc.format == "opensuse") && rpmUnreleased(places(tc.format, tc.suites), inRPMData)
		e, state := heldCover(tc.e, tc.state, unreleased, tc.noImages)
		if state != tc.want || (tc.want == vuln.CheckNoRelease || tc.want == vuln.CheckNotAnImage) != (e == vuln.EvaluationNotCovered && tc.e != vuln.EvaluationNotCovered) {
			t.Errorf("%s: %s %s, want %s", tc.name, e, state, tc.want)
		}
	}
	var c Coverage
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckNoRelease, "Debian", "acme/apt")
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckNotAnImage, "OCI", "acme/charts")
	c.addNamed(vuln.EvaluationNotCovered, vuln.CheckNoRelease, "Debian", "acme/apt-test")
	c.sortReasons()
	want := []CoverageReason{
		{State: vuln.CheckNoRelease, Count: 2, Repositories: []string{"acme/apt", "acme/apt-test"}},
		{State: vuln.CheckNotAnImage, Count: 1, Repositories: []string{"acme/charts"}},
	}
	if c.NotCovered != 3 || !reflect.DeepEqual(c.NotCoveredBy, want) {
		t.Errorf("%d %+v, want 3 %+v", c.NotCovered, c.NotCoveredBy, want)
	}
}

// R-VULN-015, R-VULN-020: the version view holds an image as the gate of its pull does, while a platform image's detection has never
// finished, and names the cause an operator must act on first. Unit, microseconds.
func TestR_VULN_020_AnImageVersionNamesWhatItsPullIsMissing(t *testing.T) {
	scanned := ImageState{State: store.ImageScanScanned, Detected: true}
	rescanning := ImageState{State: store.ImageScanPending, Detected: true}
	pending := ImageState{State: store.ImageScanPending}
	retried := ImageState{State: store.ImageScanFailed, ErrorCode: "timeout"}
	unreadable := ImageState{State: store.ImageScanFailed, ErrorCode: "layer_format", Judged: vuln.JudgedReleasePrefix + "0.90.0"}
	for _, tc := range []struct {
		name     string
		images   []ImageState
		database bool
		want     vuln.MissingCause
	}{
		{"every platform detected", []ImageState{scanned, rescanning}, true, ""},
		{"no platform image stored yet", nil, true, vuln.MissingImageNotScanned},
		{"one not scanned yet", []ImageState{scanned, pending}, true, vuln.MissingImageNotScanned},
		{"a retry before a pending one", []ImageState{pending, retried}, true, vuln.MissingImageScanRetried},
		{"a terminal failure first", []ImageState{retried, unreadable, pending}, true, vuln.MissingImageUnreadable},
		{"no database", []ImageState{pending, unreadable}, false, vuln.MissingImageDatabase},
	} {
		if got := imageMissing(tc.images, tc.database); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
