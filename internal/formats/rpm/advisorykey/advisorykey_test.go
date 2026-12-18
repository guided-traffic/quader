package advisorykey

import "testing"

// The major release a stored package's release names (formats/rpm.md R-RPM-027): the digits after the last ".el" or "+el".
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
		{"2.0-1.fc41", ""},
		{"2.0-1.cell9", ""},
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
	for _, bad := range []string{"openssl", "el9/openssl", "9/", "", "0/openssl"} {
		if _, _, ok := SplitKey(bad); ok {
			t.Errorf("SplitKey(%q) is a key", bad)
		}
	}
}
