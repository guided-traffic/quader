package testformat_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// TestR_CUR_011_KitCheck28: what a download ahead plans for a version names that version's files alone, storing it stores them and lists
// the version, a later download of it asks the upstream for no file, and only a declared probe hands the host a probe (remote-curation.md
// R-CUR-011, repositories-and-proxy.md R-REPO-065), and each file is held to what the gate announces for it, a SHA-256 or stronger where
// the format admits checksumPolicy require, and other bytes under its name are refused (R-REPO-041) as integrity (R-CUR-034). A version
// whose files leave the cache leaves the remote's list with them and comes back with the next fetch (api-and-ui.md R-API-081). The test
// format passes check 28, each of the defects fails it and no other check, a gap Fixture.Unchecked declares passes only while no digest
// binds the file, and a fixture that names a probe request the format does not declare, or exempts a probe it does not have, fails it. A
// mirror's plan that marks a pre-release by a rule of its own, or that reads the engine's bounds and leaves out by a rule of its own, fails
// it (architecture.md Q-ARCH-1509, repositories-and-proxy.md Q-REPO-730). A HEAD of a tarball declared a probe of one file and one declared
// a probe of the version pass it over a version of two files, and each fails it when its hand-off is the other's (ADR-552). That npm,
// NuGet, OCI, Debian and Ansible Galaxy pass it, and that generic and the ClamAV definitions skip it, is each format's
// TestR_ARCH_010_Conformance.
//
// The shared fixture's seed stores both versions, as the test format's documents are rendered from its rows; the fill of a plan runs
// only on a fixture whose seed stores the kept version alone, so the defect of the fill runs check 28 on that one and every other check
// on the shared fixture.
func TestR_CUR_011_KitCheck28(t *testing.T) {
	notInspect := slices.DeleteFunc(formattest.Checks(), func(c formattest.Check) bool { return c == formattest.CheckInspect })
	base := sharedFixture()
	fresh := base // a copy; Delivery is replaced, never written through
	d := *base.Delivery
	d.Seed = func(h *formattest.Host) error {
		return testformat.Publish(context.Background(), h, "left-pad", "1.0.0")
	}
	fresh.Delivery = &d
	check28 := func(rep formattest.Report) string {
		return strings.Join(rep.Result(formattest.CheckVersionPlan).Failures, "\n")
	}
	t.Run("R-CUR-011 the test format passes check 28 with the version stored and not stored", func(t *testing.T) {
		for _, fx := range []formattest.Fixture{base, fresh} {
			if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); got != "" {
				t.Fatalf("check 28 fails:\n%s", got)
			}
		}
	})
	for _, c := range []struct {
		name   string
		defect testformat.Defect
		fx     formattest.Fixture
		match  string
	}{
		{
			"R-CUR-011 a plan that names the files of every version", testformat.PlanNamesEveryVersion, base,
			`the download ahead of left-pad 2.0.0 names left-pad/-/left-pad-1.0.0.tgz as a file of the version "1.0.0"`,
		},
		{
			"R-CUR-011 a plan that reads another version's file", testformat.PlanReadsAnotherVersion, base,
			`storing what the download ahead plans for left-pad 2.0.0 stores left-pad/-/left-pad-1.0.0.tgz, a file of the version 1.0.0`,
		},
		{
			"R-REPO-065 a fill that lists no version", testformat.FillListsNoVersion, fresh,
			`left-pad 2.0.0 is not a version of the remote after the download ahead stored its plan`,
		},
		{
			"R-API-081 a remote that lists a version whose files left its cache", testformat.KeepsEmptiedVersions, base,
			`left-pad 2.0.0 is still a version of the remote after every file the download ahead stored of it left the cache`,
		},
		{
			"R-REPO-065 a GET of a file that hands over a probe", testformat.GetIsAProbe, base,
			`GET left-pad/-/left-pad-2.0.0.tgz (GET tf.tarball.get) is no declared probe and handed the host 1 probes`,
		},
		{
			"R-REPO-041 a gate that announces the digest of other bytes", testformat.GateAnnouncesOtherBytes, fresh,
			`the download ahead: storing left-pad/-/left-pad-2.0.0.tgz: the gate announces the SHA-256`,
		},
		{
			"R-REPO-041 a format that admits require and announces no digest", testformat.AdmitsRequireUnannounced, fresh,
			`the download ahead: storing left-pad/-/left-pad-2.0.0.tgz: the gate announces no SHA-256 or stronger digest for it`,
		},
		{
			"R-REPO-041 a file bound to another's digest by a check that does not read it on every road", testformat.BindsUnreadFill, fresh,
			`the download ahead: storing left-pad/-/left-pad-2.0.0.tgz: FillBinder binds it and the format declares it staged or unlisted`,
		},
		{
			"R-REPO-041 a fill that stores other bytes under a planned file's name", testformat.FillTakesOtherBytes, fresh,
			`the download ahead with other bytes stored left-pad/-/left-pad-2.0.0.tgz with its byte 0 of`,
		},
		{
			"R-CUR-034 a fill that refuses other bytes as the upstream's failure", testformat.FillRefusesAsUpstream, fresh,
			`R-CUR-034 a tampered file is integrity: the download ahead with other bytes: the format's fill check refused ` +
				`left-pad/-/left-pad-2.0.0.tgz with its byte 0 changed as upstream_error`,
		},
	} {
		t.Run(c.name+" fails check 28 and no other check", func(t *testing.T) {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...)
			failed := rep.Failed()
			if c.fx.Delivery != base.Delivery {
				failed = slices.DeleteFunc(failed, func(ch formattest.Check) bool { return ch == formattest.CheckVersionPlan })
				rep = formattest.EvaluateChecks(testformat.With(c.defect), c.fx, formattest.CheckVersionPlan)
				failed = append(failed, rep.Failed()...)
			}
			if !slices.Equal(failed, []formattest.Check{formattest.CheckVersionPlan}) {
				t.Fatalf("failed checks = %v, want check 28 alone:\n%v", failed, rep)
			}
			if got := check28(rep); !strings.Contains(got, c.match) {
				t.Fatalf("failures do not say %q:\n%s", c.match, got)
			}
		})
	}
	t.Run("R-REPO-041 a gap the fixture declares passes while no digest binds the file and fails once one refuses it", func(t *testing.T) {
		const tarball = "left-pad/-/left-pad-2.0.0.tgz"
		declared := fresh
		declared.Unchecked = map[string]string{tarball: "the test format's remote takes any bytes (H-0)"}
		for _, d := range []testformat.Defect{testformat.FillTakesOtherBytes, testformat.FillRefusesAsUpstream} {
			if got := check28(formattest.EvaluateChecks(testformat.With(d), declared, formattest.CheckVersionPlan)); got != "" {
				t.Fatalf("a gap the fixture declares fails check 28 under %s:\n%s", d, got)
			}
		}
		for _, c := range []struct {
			name      string
			unchecked map[string]string
			match     string
		}{
			{
				"a gap that is closed", declared.Unchecked,
				"Fixture.Unchecked says that no digest binds " + tarball + " (the test format's remote takes any bytes (H-0)), " +
					"and the kit's other bytes were refused as integrity (byte 0: the format's fill check: upstream_integrity_mismatch",
			},
			{"an entry without its gap", map[string]string{tarball: "any bytes"}, "Fixture.Unchecked names " + tarball + " without the H-<n>"},
			{
				"an entry of a file the plan does not fetch",
				map[string]string{"left-pad/-/left-pad-1.0.0.tgz": "H-0"},
				"Fixture.Unchecked names left-pad/-/left-pad-1.0.0.tgz, which the download ahead of left-pad 2.0.0 does not fetch",
			},
		} {
			fx := fresh
			fx.Unchecked = c.unchecked
			if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); !strings.Contains(got, c.match) {
				t.Errorf("%s: check 28 does not say %q:\n%s", c.name, c.match, got)
			}
		}
	})
	t.Run("R-REPO-065 a probe of one file and a probe of the version are told apart", func(t *testing.T) {
		probing := probingFixture(base)
		for _, o := range []testformat.Option{testformat.ProbesAFile, testformat.ProbesTheVersion} {
			if got := check28(formattest.EvaluateChecks(testformat.With(o), probing, formattest.CheckVersionPlan)); got != "" {
				t.Errorf("%s fails check 28:\n%s", o, got)
			}
		}
		for _, c := range []struct {
			defect testformat.Defect
			match  string
		}{
			{testformat.FileProbeTakesTheVersion, "(HEAD tf.tarball.get) is declared a probe of one file and names left-pad/-/left-pad-2.0.0.tgz.sig, " +
				"which a probe of its file left-pad/-/left-pad-2.0.0.tgz alone does not"},
			{testformat.VersionProbeTakesOneFile, "(HEAD tf.tarball.get) of left-pad 2.0.0 leaves out left-pad/-/left-pad-2.0.0.tgz.sig, which the version's plan names"},
		} {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), probing, formattest.CheckVersionPlan)
			if got := check28(rep); !strings.Contains(got, c.match) {
				t.Errorf("%s: check 28 does not say %q:\n%s", c.defect, c.match, got)
			}
			// The probes' declaration and the HEAD's hand-off change nothing another check reads.
			if failed := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...).Failed(); slices.ContainsFunc(failed, func(ch formattest.Check) bool { return ch != formattest.CheckVersionPlan }) {
				t.Errorf("%s fails other checks than 28: %v", c.defect, failed)
			}
		}
	})
	t.Run("R-REPO-051 a mirror's plan marks no pre-release of its own and leaves out by the engine's bounds alone", func(t *testing.T) {
		if got := check28(formattest.EvaluateChecks(testformat.With(testformat.Mirrors), base, formattest.CheckVersionPlan)); got != "" {
			t.Fatalf("the mirroring test format fails check 28:\n%s", got)
		}
		for _, c := range []struct {
			defect testformat.Defect
			match  string
		}{
			{testformat.PlanFlagsPrereleases, `a mirror pass marks left-pad/-/left-pad-2.0.0.tgz of "2.0.0" a pre-release, which its number is not, ` +
				`and the format declares no PrereleaseFlag`},
			{testformat.PlanFiltersByOwnRule, `under bounds that call every version a pre-release and include none, a mirror pass of left-pad that ` +
				`reads them plans left-pad/-/left-pad-2.0.0.tgz of "2.0.0": it leaves versions out by a pre-release rule of its own`},
		} {
			rep := formattest.EvaluateChecks(testformat.With(c.defect), base, notInspect...)
			if failed := rep.Failed(); !slices.Equal(failed, []formattest.Check{formattest.CheckVersionPlan}) {
				t.Errorf("%s: failed checks = %v, want check 28 alone:\n%v", c.defect, failed, rep)
			}
			if got := check28(rep); !strings.Contains(got, c.match) {
				t.Errorf("%s: check 28 does not say %q:\n%s", c.defect, c.match, got)
			}
		}
	})
	t.Run("R-REPO-065 a probe request of an undeclared probe and an exemption of no probe fail check 28", func(t *testing.T) {
		fx := base
		fx.UnsentProbes = map[string]string{"HEAD tf.tarball.get": "the test format declares no probe"}
		if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); !strings.Contains(got, "UnsentProbes exempts HEAD tf.tarball.get, which the format does not declare as a probe") {
			t.Fatalf("check 28 says:\n%s", got)
		}
		fx = base
		fx.Probes = []string{"no/such/route/at/all/-/x"}
		if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); !strings.Contains(got, "matches no route") {
			t.Fatalf("check 28 says:\n%s", got)
		}
	})
	t.Run("R-CUR-011 a download request the plans did not store fails check 28", func(t *testing.T) {
		fx := base
		fx.Download = []string{"left-pad/-/left-pad-1.0.0.tgz"} // seeded, so served; the plan of 2.0.0 stores it not, nor needs to
		if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); got != "" {
			t.Fatalf("a download request the remote holds fails check 28:\n%s", got)
		}
		empty := *base.Delivery
		empty.Seed = func(*formattest.Host) error { return nil }
		fx.Delivery = &empty
		// The test format serves a remote's file from what the repository stores, so the file the plan did not store answers 404.
		if got := check28(formattest.EvaluateChecks(testformat.New(), fx, formattest.CheckVersionPlan)); !strings.Contains(got,
			"(left-pad/-/left-pad-1.0.0.tgz) after the download ahead stored its plan answered 404, want 200") {
			t.Fatalf("check 28 says:\n%s", got)
		}
	})
}

// probingFixture is the shared fixture whose upstream holds a signature file beside each tarball: the second file of a version's plan
// under ProbesAFile and ProbesTheVersion.
func probingFixture(base formattest.Fixture) formattest.Fixture {
	d := *base.Delivery
	remote := d.Remote
	d.Remote = func() *formattest.MemRemote {
		up := remote()
		for _, v := range []string{"1.0.0", "2.0.0"} {
			up.Artifacts[testformat.SigPath("left-pad/-/left-pad-"+v+".tgz")] = testformat.SignatureSample()
		}
		return up
	}
	base.Delivery = &d
	return base
}
