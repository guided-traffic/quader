package advisorykey

import "testing"

// The major release a stored package's release names (formats/rpm.md R-RPM-027): the digits after the last ".el", "+el" or "_el".
func TestR_RPM_027_APackageIsKeyedByTheMajorReleaseItsReleaseNames(t *testing.T) {
	for _, c := range []struct {
		evr, key string
	}{
		{"5.14.0-503.el9", "9/kernel-core"},
		{"1:3.0.7-27.el9", "9/kernel-core"},
		{"5.14.0-611.54.6.el9_7", "9/kernel-core"},
		{"6.12.0-55.el10", "10/kernel-core"},
		{"6.12.0-55.el10_1", "10/kernel-core"},
		{"1.2-3.module+el8.9.0+1234+abcd", "8/kernel-core"},
		{"12.22-9.module_el8.10.0+4249+5ffd6db7", "8/kernel-core"}, // AlmaLinux's spelling of a module build
		{"1:22.23.4-2.module_el9.9.0+346+1a8e7d65", "9/kernel-core"},
		{"1.14.1-9.module_el8.10.0+4171+d7eec01b.alma.1", "8/kernel-core"},
		{"2.0-1.fc41", ""},
		{"2.0-1.cell9", ""},
		{"2.0-1.model9", ""},
		{"2.0-1.module_el", ""},
		{"2.0", ""},
		{"2.0-1.el", ""},
	} {
		got, ok := KeyOf("kernel-core", c.evr)
		if got != c.key || ok != (c.key != "") {
			t.Errorf("KeyOf(%q) = %q, %v; want %q", c.evr, got, ok, c.key)
		}
	}
	if major, name, ok := SplitKey("10/openssl-libs"); !ok || major != "10" || name != "openssl-libs" {
		t.Errorf("SplitKey = %q, %q, %v", major, name, ok)
	}
	if release, name, ok := SplitKey("Leap 15.6/netty"); !ok || release != "Leap 15.6" || name != "netty" {
		t.Errorf("SplitKey = %q, %q, %v", release, name, ok)
	}
	for _, bad := range []string{"openssl", "el9/openssl", "9/", "", "0/openssl", "Leap 15.6 NonFree/opera", "Leap/netty"} {
		if _, _, ok := SplitKey(bad); ok {
			t.Errorf("SplitKey(%q) is a key", bad)
		}
	}
}

// The release of openSUSE the paths of its download hosts name (formats/rpm.md Q-RPM-13840), the upstream URL's path first: the layouts of
// real trees, and what names none.
func TestR_RPM_027_AnOpenSUSEPackageStandsInTheReleaseItsPathNames(t *testing.T) {
	const host = "https://downloadcontentcdn.opensuse.org/"
	for _, c := range []struct {
		upstream, path, release string
	}{
		{host, "distribution/leap/15.6/repo/oss/noarch/netty-4.1.108-1.1.noarch.rpm", "Leap 15.6"},
		{host, "update/leap/15.6/sle/noarch/netty-4.1.108-1.1.noarch.rpm", "Leap 15.6"},
		{host, "distribution/leap/16.0/repo/oss/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Leap 16.0"},
		{host, "distribution/leap-micro/5.5/product/repo/x/gpg2-2.5.16-1.1.x86_64.rpm", "Leap Micro 5.5"},
		{host, "update/tumbleweed/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Tumbleweed"},
		{host, "tumbleweed/repo/oss/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Tumbleweed"},
		{host + "update/leap/15.6/oss/", "x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Leap 15.6"},
		{"https://download.opensuse.org/distribution/leap", "15.6/repo/oss/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Leap 15.6"},
		// A mirror keeps the layout below a path of its own, and a local repository has no upstream.
		{"https://mirror.example/opensuse/", "tumbleweed/repo/oss/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Tumbleweed"},
		{"", "leap/15.6/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", "Leap 15.6"},
		{"", "x86_64/gpg2-2.5.16-1.1.x86_64.rpm", ""},
		{host, "tumbleweed/repo/non-oss/x86_64/opera-1.0-1.1.x86_64.rpm", ""},
		{host, "update/leap/15.6/non-oss/x86_64/opera-1.0-1.1.x86_64.rpm", ""},
		{host, "repositories/devel:/tools/openSUSE_Tumbleweed/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", ""},
		{host, "repositories/home:/someone/leap/15.6/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", ""},
		{host, "distribution/openSUSE-current/repo/oss/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", ""},
		{host, "leap/x86_64/gpg2-2.5.16-1.1.x86_64.rpm", ""},
	} {
		key, version, ok := KeyIn(OpenSUSE, c.upstream, c.path, "gpg2", "1:2.5.16-1.1")
		if want := c.release + "/gpg2"; ok != (c.release != "") || ok && (key != want || version != "2.5.16-1.1") {
			t.Errorf("KeyIn(%s, %s) = %q, %q, %v; want the release %q", c.upstream, c.path, key, version, ok, c.release)
		}
	}
	// Another ecosystem's package is keyed by its <EVR>, whatever its path says, with its epoch.
	if key, version, ok := KeyIn(RockyLinux, "https://dl.rockylinux.org/pub/rocky/", "leap/15.6/openssl-3.0.7-27.el9.x86_64.rpm", "openssl", "1:3.0.7-27.el9"); !ok ||
		key != "9/openssl" || version != "1:3.0.7-27.el9" {
		t.Errorf("a package of Rocky Linux: %q, %q, %v", key, version, ok)
	}
}

// TestR_RPM_027_AnEpochIsAlignedOnlyWhereItWasCut (Q-RPM-100050): a one-digit epoch of a record becomes the package's where that has two
// digits and ends in it, and nothing else changes. Unit, microseconds, strings.
func TestR_RPM_027_AnEpochIsAlignedOnlyWhereItWasCut(t *testing.T) {
	for _, c := range []struct{ stored, advisory, want string }{
		{"32:9.11-16.el8", "2:9.11-18.el8", "32:9.11-18.el8"},
		{"15:6.2.0-1.el8", "5:6.2.0-2.el8", "15:6.2.0-2.el8"},
		{"10:1.02-1.el9", "1.02-2.el9", "10:1.02-2.el9"}, // the last digit of 10 is 0, which is not written
		{"10:1.02-1.el9", "0:1.02-2.el9", "10:1.02-2.el9"},
		{"32:9.11-16.el8", "32:9.11-18.el8", "32:9.11-18.el8"}, // a record that names the whole epoch
		{"32:9.11-16.el8", "3:9.11-18.el8", "3:9.11-18.el8"},   // not its last digit
		{"32:9.11-16.el8", "12:9.11-18.el8", "12:9.11-18.el8"}, // two digits are no cut
		{"2:9.11-16.el8", "32:9.11-18.el8", "32:9.11-18.el8"},  // the record's epoch is never read as the shorter one
		{"02:9.11-16.el8", "2:9.11-18.el8", "2:9.11-18.el8"},   // 02 is 2
		{"9:1-1.el8", "10:1-1.el8", "10:1-1.el8"},
		{"2:1-1.el8", "1:1-2.el8", "1:1-2.el8"},
		{"1-1.el8", "1-2.el8", "1-2.el8"},
	} {
		if got := AlignEpoch(c.stored, c.advisory); got != c.want {
			t.Errorf("AlignEpoch(%q, %q) = %q, want %q", c.stored, c.advisory, got, c.want)
		}
	}
}
