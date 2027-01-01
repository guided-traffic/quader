package evaluate

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// R-VULN-015 (formats/rpm.md R-RPM-027, Q-RPM-9830): the miss of an RPM file is matched as the package its fill stores: the parsed row's of
// its path, with the epoch, else the one its file name says; one of openSUSE in the release its path names, without the epoch (Q-RPM-13840,
// Q-RPM-13850). A version only the file's name says is assumed, and a file that neither says one of is compared once it is stored
// (Q-RPM-85330). Unit, microseconds, strings.
func TestR_VULN_015_AnRPMMissIsMatchedAsItsFillStoresIt(t *testing.T) {
	m := vuln.Miss{Name: "quader-test-rpm", Version: "1.0-1.el9", Path: "Packages/q/quader-test-rpm-1.0-1.el9.x86_64.rpm"}
	unnamed := vuln.Miss{Path: "Packages/q/quader-test-rpm.rpm"}
	const opensuse = "https://downloadcontentcdn.opensuse.org/"
	suse := vuln.Miss{Name: "quader-test-rpm", Version: "1.0-1.1", Path: "update/leap/15.6/oss/x86_64/quader-test-rpm-1.0-1.1.x86_64.rpm"}
	for _, c := range []struct {
		name   string
		m      vuln.Miss
		listed []store.RPMPackage
		want   MissKeys
	}{
		{
			"no row names the path", m, nil,
			MissKeys{Name: m.Name, Stored: []string{"1.0-1.el9"}, Keys: []Key{{"9/quader-test-rpm", "1.0-1.el9"}}, Assumed: true},
		},
		{
			"the row's epoch", m,
			[]store.RPMPackage{{Name: m.Name, EVR: "1:1.0-1.el9"}},
			MissKeys{Name: m.Name, Stored: []string{"1.0-1.el9", "1:1.0-1.el9"}, Keys: []Key{{"9/quader-test-rpm", "1:1.0-1.el9"}}, Version: "1:1.0-1.el9"},
		},
		{
			"the row of a file whose name says no version", unnamed,
			[]store.RPMPackage{{Name: m.Name, EVR: "1:1.0-1.el9", Path: unnamed.Path}},
			MissKeys{Name: m.Name, Stored: []string{"1:1.0-1.el9"}, Keys: []Key{{"9/quader-test-rpm", "1:1.0-1.el9"}}, Version: "1:1.0-1.el9"},
		},
		{
			"no row and no version in the name", unnamed,
			[]store.RPMPackage{{Path: unnamed.Path}},
			MissKeys{Provisional: true},
		},
		{
			"the row's name", m,
			[]store.RPMPackage{{Name: "quader-test-other", EVR: "1.0-1.el9"}},
			MissKeys{Name: "quader-test-other", Stored: []string{"1.0-1.el9"}, Keys: []Key{{"9/quader-test-other", "1.0-1.el9"}}, Version: "1.0-1.el9"},
		},
		{
			"a release that names no major release",
			vuln.Miss{Name: m.Name, Version: "1.0-1"},
			nil,
			MissKeys{Name: m.Name, Stored: []string{"1.0-1"}},
		},
		{
			"openSUSE: no row names the path, which names the release", suse,
			[]store.RPMPackage{{Path: suse.Path, Upstream: opensuse, Ecosystem: "openSUSE"}},
			MissKeys{Name: suse.Name, Stored: []string{"1.0-1.1"}, Keys: []Key{{"Leap 15.6/quader-test-rpm", "1.0-1.1"}}, Assumed: true},
		},
		{
			"openSUSE: the row's epoch is stored and not compared", suse,
			[]store.RPMPackage{{Name: suse.Name, EVR: "1:1.0-1.1", Path: suse.Path, Upstream: opensuse, Ecosystem: "openSUSE"}},
			MissKeys{Name: suse.Name, Stored: []string{"1.0-1.1", "1:1.0-1.1"}, Keys: []Key{{"Leap 15.6/quader-test-rpm", "1.0-1.1"}}, Version: "1:1.0-1.1"},
		},
		{
			"openSUSE: a project's own packages stand in no release", suse,
			[]store.RPMPackage{{Path: "repositories/devel/leap/15.6/x86_64/quader-test-rpm-1.0-1.1.x86_64.rpm", Upstream: opensuse, Ecosystem: "openSUSE"}},
			MissKeys{Name: suse.Name, Stored: []string{"1.0-1.1"}, Assumed: true},
		},
		{
			"openSUSE: neither a row nor a path",
			vuln.Miss{Name: suse.Name, Version: suse.Version},
			nil,
			MissKeys{Name: suse.Name, Stored: []string{"1.0-1.1"}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rpmMiss(c.m, c.listed); !sameMiss(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// R-VULN-015 (formats/rpm.md R-RPM-027): the findings a miss reads are those of the versions it may be stored as; of a version a file name
// said that is also a blocked one of the version with an epoch, whose file is therefore held for its judgement. Unit, microseconds, strings.
func TestR_VULN_015_AnAssumedVersionReadsTheBlockedFindingsOfItsEpochs(t *testing.T) {
	blocked := func(version string) store.Finding { return store.Finding{Version: version, Status: vuln.StatusBlocked} }
	evicted := store.Finding{
		Version: "2:1.0-1.el9", Status: vuln.StatusResolved, ResolvedReason: vuln.ResolvedVersionRemoved, BeforeResolution: vuln.StatusBlocked,
	}
	for _, c := range []struct {
		name    string
		f       store.Finding
		assumed bool
		want    bool
	}{
		{"the version itself", store.Finding{Version: "1.0-1.el9", Status: vuln.StatusNeedsTriage}, false, true},
		{"blocked with an epoch", blocked("2:1.0-1.el9"), true, true},
		{"removed while blocked with an epoch", evicted, true, true},
		{"untriaged with an epoch", store.Finding{Version: "2:1.0-1.el9", Status: vuln.StatusNeedsTriage}, true, false},
		{"another version", blocked("2:1.1-1.el9"), true, false},
		{"a row said the version", blocked("2:1.0-1.el9"), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := (MissKeys{Stored: []string{"1.0-1.el9"}, Assumed: c.assumed}).stores(&c.f); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

// R-VULN-015 (formats/alpine.md R-APK-023, Q-APK-11880): the miss of an apk file is provisional where its directory's index row names no
// origin, in a release branch alone: elsewhere nothing is matched. Unit, microseconds, strings.
func TestR_VULN_015_AnApkMissWithoutAnOriginIsProvisional(t *testing.T) {
	const dir, upstream = "v3.25/main/x86_64", "https://dl-cdn.alpinelinux.org/alpine/"
	m := vuln.Miss{Name: "libqta", Version: "1.0-r0", Path: dir + "/libqta-1.0-r0.apk"}
	named := store.ApkFile{Dir: dir, Origin: "quader-test-apk", Upstream: upstream}
	unnamed := store.ApkFile{Dir: dir, Upstream: upstream}
	edge := store.ApkFile{Dir: "edge/main/x86_64", Upstream: upstream}
	for _, c := range []struct {
		name    string
		path    string
		entries []store.ApkFile
		keys    []Key
		want    bool
	}{
		{"the row names the origin", m.Path, []store.ApkFile{named}, []Key{{"v3.25/quader-test-apk", "1.0-r0"}}, false},
		{"the row names none", m.Path, []store.ApkFile{unnamed}, []Key{{"v3.25/libqta", "1.0-r0"}}, true},
		{
			"one index of the directory names it, the other does not", m.Path,
			[]store.ApkFile{named, unnamed},
			[]Key{{"v3.25/quader-test-apk", "1.0-r0"}, {"v3.25/libqta", "1.0-r0"}},
			true,
		},
		{"another directory's row names none", "v3.24/main/x86_64/libqta-1.0-r0.apk", []store.ApkFile{unnamed}, []Key{{"v3.25/libqta", "1.0-r0"}}, false},
		{"a directory that names no branch", "edge/main/x86_64/libqta-1.0-r0.apk", []store.ApkFile{edge}, nil, false},
		{"a question without a path", "", []store.ApkFile{unnamed}, []Key{{"v3.25/libqta", "1.0-r0"}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			m.Path = c.path
			want := MissKeys{Name: m.Name, Stored: []string{m.Version}, Keys: c.keys, Provisional: c.want}
			if got := alpineMiss(m, c.entries); !sameMiss(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func sameMiss(a, b MissKeys) bool {
	return a.Name == b.Name && a.Version == b.Version && a.Provisional == b.Provisional && a.Assumed == b.Assumed && slices.Equal(a.Stored, b.Stored) && slices.Equal(a.Keys, b.Keys)
}
