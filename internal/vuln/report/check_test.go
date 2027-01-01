package report

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/evaluate"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-039, Q-VULN-274: a version that is not checked says why, from the repository alone, in the order a reader acts on it: what the
// version is (a format without the adapter, a virtual repository), the installation's switch (for an image also the image scanning's)
// and its import of the ecosystem's advisory data (Q-VULN-344), the repository's switch, the scope of R-VULN-010 (internal, never
// matched, an upstream that is no public registry), and the data of its ecosystem (an image the database for images, a package its
// advisory data). Unit, microseconds.
func TestR_VULN_039_ARepositorySaysWhyItsVersionsAreNotChecked(t *testing.T) {
	on := coverFacts{Ecosystem: "npm", Installation: true, Imported: true, Repository: true, Complete: true}
	image := on
	image.Ecosystem = advisory.EcosystemOCI
	with := func(f coverFacts, change func(*coverFacts)) coverFacts { change(&f); return f }
	for _, tc := range []struct {
		name  string
		f     coverFacts
		eval  vuln.Evaluation
		state vuln.CheckState
	}{
		{"a checked package", on, vuln.EvaluationEvaluated, vuln.CheckChecked},
		{"an image whose database is there", image, vuln.EvaluationEvaluated, vuln.CheckChecked},
		{"a format without the adapter", with(on, func(f *coverFacts) { f.Ecosystem = "" }), vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned},
		{"a virtual repository", with(on, func(f *coverFacts) { f.Virtual = true }), vuln.EvaluationNotCovered, vuln.CheckFormatNotScanned},
		{"the installation's scanning off", with(on, func(f *coverFacts) { f.Installation = false }), vuln.EvaluationNotCovered, vuln.CheckOffInstallation},
		{"the image scanning off", with(image, func(f *coverFacts) { f.Imported = false }), vuln.EvaluationNotCovered, vuln.CheckOffInstallation},
		{"the image scanning off, never waiting for its database", with(image, func(f *coverFacts) { f.Imported, f.Complete = false, false }), vuln.EvaluationNotCovered, vuln.CheckOffInstallation},
		{"an ecosystem the installation does not import", with(on, func(f *coverFacts) { f.Imported = false }), vuln.EvaluationNotCovered, vuln.CheckEcosystemNotImported},
		{"not imported, never waiting for its data", with(on, func(f *coverFacts) { f.Imported, f.Complete = false, false }), vuln.EvaluationNotCovered, vuln.CheckEcosystemNotImported},
		{"not imported before the repository's switch", with(on, func(f *coverFacts) { f.Imported, f.Repository = false, false }), vuln.EvaluationNotCovered, vuln.CheckEcosystemNotImported},
		{"the installation's switch before the import", with(on, func(f *coverFacts) { f.Imported, f.Installation = false, false }), vuln.EvaluationNotCovered, vuln.CheckOffInstallation},
		{"the repository's scanning off", with(on, func(f *coverFacts) { f.Repository = false }), vuln.EvaluationNotCovered, vuln.CheckOffRepository},
		{"an internal name", with(on, func(f *coverFacts) { f.Scope = evaluate.ScopeInternal }), vuln.EvaluationInternal, vuln.CheckInternal},
		{"never matched", with(on, func(f *coverFacts) { f.Scope, f.MatchNever = evaluate.ScopeNotCovered, true }), vuln.EvaluationNotCovered, vuln.CheckNotMatched},
		{"an upstream that is no public registry", with(on, func(f *coverFacts) { f.Scope = evaluate.ScopeNotCovered }), vuln.EvaluationNotCovered, vuln.CheckUnknownUpstream},
		{"a package without its advisory data", with(on, func(f *coverFacts) { f.Complete = false }), vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData},
		{"an image without the database", with(image, func(f *coverFacts) { f.Complete = false }), vuln.EvaluationPendingData, vuln.CheckNoDatabase},
		{"off before missing data", with(on, func(f *coverFacts) { f.Repository, f.Complete = false, false }), vuln.EvaluationNotCovered, vuln.CheckOffRepository},
	} {
		if eval, state := coverOf(tc.f); eval != tc.eval || state != tc.state {
			t.Errorf("%s: %s %s, want %s %s", tc.name, eval, state, tc.eval, tc.state)
		}
	}
}

// R-VULN-039, Q-VULN-274 to Q-VULN-277: an image that its repository checks says the state of its scan, read per manifest, so that every
// tag of one image says the same: queued since its manifest was queued, being scanned while a call runs (within the call's deadline), no
// scanner when none is connected or the last call reached none, failed by its class with the code, not an image for another artifact,
// checked when every manifest is scanned; a cause of the repository stands as it is. Unit, microseconds.
func TestR_VULN_039_AnImageSaysTheStateOfItsScan(t *testing.T) {
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	at := func(ago time.Duration) *time.Time { t := now.Add(-ago); return &t }
	const bound = 26 * time.Minute
	scanned := ImageState{State: store.ImageScanScanned, Kind: store.ImageKindImage, Detected: true, Packages: 14}
	undetected := ImageState{State: store.ImageScanScanned, Kind: store.ImageKindImage, CreatedAt: at(2 * time.Hour)}
	queued := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(13 * time.Minute)}
	newer := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(2 * time.Minute)}
	noRow := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage}
	running := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(5 * time.Minute), StartedAt: at(20 * time.Second)}
	lost := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(time.Hour), StartedAt: at(40 * time.Minute)}
	busy := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(time.Minute), ErrorCode: "scanner_busy"}
	unreached := ImageState{State: store.ImageScanPending, Kind: store.ImageKindImage, CreatedAt: at(time.Minute), ErrorCode: "scanner_unavailable"}
	retried := ImageState{State: store.ImageScanFailed, Kind: store.ImageKindImage, ErrorCode: "timeout"}
	tooLarge := ImageState{State: store.ImageScanFailed, Kind: store.ImageKindImage, ErrorCode: "image_too_large", Judged: vuln.JudgedLimitsPrefix + "max_layers=128"}
	unreadable := ImageState{State: store.ImageScanFailed, Kind: store.ImageKindImage, ErrorCode: "layer_format", Judged: vuln.JudgedReleasePrefix + "0.1.0"}
	chart := ImageState{State: store.ImageScanPending, Kind: store.ImageKindOther}
	index := ImageState{State: store.ImageScanPending, Kind: store.ImageKindIndex}
	for _, tc := range []struct {
		name     string
		base     vuln.CheckState
		images   []ImageState
		presence Presence
		want     Check
	}{
		{"every manifest scanned", vuln.CheckChecked, []ImageState{scanned, scanned}, PresenceReady, Check{State: vuln.CheckChecked}},
		{"worked off while the images were not scanned", vuln.CheckChecked, []ImageState{scanned, undetected}, PresenceReady, Check{State: vuln.CheckQueued, Since: undetected.CreatedAt}},
		{"the same with no scanner connected", vuln.CheckChecked, []ImageState{undetected}, PresenceNone, Check{State: vuln.CheckNoScanner}},
		{"queued since the earliest manifest", vuln.CheckChecked, []ImageState{scanned, newer, queued}, PresenceReady, Check{State: vuln.CheckQueued, Since: queued.CreatedAt}},
		{"queued while the replica cannot tell", vuln.CheckChecked, []ImageState{queued}, PresenceUnknown, Check{State: vuln.CheckQueued, Since: queued.CreatedAt}},
		{"queued before discovery wrote its row", vuln.CheckChecked, []ImageState{noRow}, PresenceReady, Check{State: vuln.CheckQueued}},
		{"put off while every scanner is busy", vuln.CheckChecked, []ImageState{busy}, PresenceReady, Check{State: vuln.CheckQueued, Since: busy.CreatedAt, Code: "scanner_busy"}},
		{"an index none of whose platforms is stored", vuln.CheckChecked, []ImageState{index}, PresenceReady, Check{State: vuln.CheckQueued}},
		{"no manifest at all", vuln.CheckChecked, nil, PresenceReady, Check{State: vuln.CheckQueued}},
		{"a call runs", vuln.CheckChecked, []ImageState{queued, running}, PresenceReady, Check{State: vuln.CheckScanning, Since: running.StartedAt}},
		{"a lost call's mark is past its deadline", vuln.CheckChecked, []ImageState{lost}, PresenceReady, Check{State: vuln.CheckQueued, Since: lost.CreatedAt}},
		{"no scanner connected", vuln.CheckChecked, []ImageState{scanned, queued}, PresenceNone, Check{State: vuln.CheckNoScanner}},
		{"the last call reached no scanner", vuln.CheckChecked, []ImageState{unreached}, PresenceUnknown, Check{State: vuln.CheckNoScanner, Code: "scanner_unavailable"}},
		{"a failure that is tried again", vuln.CheckChecked, []ImageState{queued, retried}, PresenceReady, Check{State: vuln.CheckScanFailed, Code: "timeout"}},
		{"over the limits before a retry", vuln.CheckChecked, []ImageState{retried, tooLarge}, PresenceReady, Check{State: vuln.CheckOverLimits, Code: "image_too_large"}},
		{"unreadable", vuln.CheckChecked, []ImageState{unreadable, scanned}, PresenceNone, Check{State: vuln.CheckUnreadable, Code: "layer_format"}},
		{"another artifact than an image", vuln.CheckChecked, []ImageState{chart}, PresenceNone, Check{State: vuln.CheckNotAnImage}},
		// R-VULN-053, Q-VULN-298: without a database in use, "No database" only for what waits for one; a failure, a call that runs and
		// another artifact say their own state.
		{"without a database a waiting image waits for it", vuln.CheckNoDatabase, []ImageState{queued, busy}, PresenceNone, Check{State: vuln.CheckNoDatabase}},
		{"without a database a scanned image waits for it", vuln.CheckNoDatabase, []ImageState{scanned}, PresenceReady, Check{State: vuln.CheckNoDatabase}},
		{"without a database a failure says its class", vuln.CheckNoDatabase, []ImageState{queued, tooLarge}, PresenceReady, Check{State: vuln.CheckOverLimits, Code: "image_too_large"}},
		{"without a database an analysis that runs is scanning", vuln.CheckNoDatabase, []ImageState{running}, PresenceReady, Check{State: vuln.CheckScanning, Since: running.StartedAt}},
		{"without a database another artifact is no image", vuln.CheckNoDatabase, []ImageState{chart}, PresenceNone, Check{State: vuln.CheckNotAnImage}},
		{"the switch stands", vuln.CheckOffRepository, []ImageState{retried}, PresenceReady, Check{State: vuln.CheckOffRepository}},
	} {
		got := imageCheck(tc.base, tc.images, tc.presence, now, bound)
		if got.State != tc.want.State || got.Code != tc.want.Code || !sameTime(got.Since, tc.want.Since) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func sameTime(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Equal(*b))
}

// countingScanners counts the questions of the report.
type countingScanners struct {
	n int
	p Presence
}

func (c *countingScanners) ImageScanners(context.Context) (Presence, error) { c.n++; return c.p, nil }

// R-VULN-039, Q-VULN-277: the report asks whether a scanner is connected at most once per answer, and only for an answer with an image that
// waits for its scan: a list whose images are all scanned, failed or other artifacts costs no statement for it. Unit, microseconds.
func TestR_VULN_039_TheScannersAreAskedOncePerAnswerAndOnlyForAWaitingImage(t *testing.T) {
	c := &countingScanners{p: PresenceNone}
	o := &presenceOnce{s: c}
	for _, images := range [][]ImageState{
		{{State: store.ImageScanScanned, Detected: true}}, {{State: store.ImageScanFailed}}, {{State: store.ImageScanPending, Kind: store.ImageKindOther}},
	} {
		if p, _ := o.get(t.Context(), images); p != PresenceUnknown {
			t.Fatalf("asked for %+v", images)
		}
	}
	if c.n != 0 {
		t.Fatalf("%d questions without a waiting image", c.n)
	}
	if p, _ := (&presenceOnce{s: &countingScanners{p: PresenceNone}}).get(t.Context(), []ImageState{{State: store.ImageScanScanned}}); p != PresenceNone {
		t.Errorf("an image worked off without a detection waits: presence %v", p)
	}
	for range 3 {
		if p, _ := o.get(t.Context(), []ImageState{{State: store.ImageScanPending}}); p != PresenceNone {
			t.Fatalf("presence %v", p)
		}
	}
	if c.n != 1 {
		t.Fatalf("%d questions, want 1", c.n)
	}
}

// R-VULN-039, Q-DEB-149: a Debian version whose suites name no release is not covered, with its own state, where it would be checked or
// would wait for the data; a cause the repository decides stands. Unit, microseconds.
func TestR_VULN_039_ADebianVersionWithoutAReleaseSaysSo(t *testing.T) {
	for _, tc := range []struct {
		name       string
		eval       vuln.Evaluation
		state      vuln.CheckState
		unreleased bool
		wantEval   vuln.Evaluation
		wantState  vuln.CheckState
	}{
		{"checked, in a release", vuln.EvaluationEvaluated, vuln.CheckChecked, false, vuln.EvaluationEvaluated, vuln.CheckChecked},
		{"checked, in no release", vuln.EvaluationEvaluated, vuln.CheckChecked, true, vuln.EvaluationNotCovered, vuln.CheckNoRelease},
		{"waiting for data, in no release", vuln.EvaluationPendingData, vuln.CheckNoAdvisoryData, true, vuln.EvaluationNotCovered, vuln.CheckNoRelease},
		{"switched off, in no release", vuln.EvaluationNotCovered, vuln.CheckOffRepository, true, vuln.EvaluationNotCovered, vuln.CheckOffRepository},
		{"internal, in no release", vuln.EvaluationInternal, vuln.CheckInternal, true, vuln.EvaluationInternal, vuln.CheckInternal},
	} {
		eval, state := releaseCoverage(tc.eval, tc.state, tc.unreleased)
		if eval != tc.wantEval || state != tc.wantState {
			t.Errorf("%s: %s/%s, want %s/%s", tc.name, eval, state, tc.wantEval, tc.wantState)
		}
	}
}
