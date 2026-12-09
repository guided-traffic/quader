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
