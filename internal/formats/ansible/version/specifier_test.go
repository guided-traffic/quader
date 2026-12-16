package version

import "testing"

// TestR_VULN_038_ASpecifierOfRequiresAnsible: the PEP 440 specifier sets collections write into requires_ansible, judged on ansible-core's
// releases (the first and the newest of a line). Literals, microseconds.
func TestR_VULN_038_ASpecifierOfRequiresAnsible(t *testing.T) {
	for _, tc := range []struct {
		spec string
		in   []string
		out  []string
	}{
		{">=2.9,<2.11", []string{"2.9.0", "2.9.27", "2.10.0", "2.10.17"}, []string{"2.8.20", "2.11.0", "2.19.15"}},
		{">=2.14.0", []string{"2.14.0", "2.22.1"}, []string{"2.13.13", "2.9"}},
		{">2.15", []string{"2.15.1", "2.16.0"}, []string{"2.15.0", "2.15"}},
		{"<=2.12", []string{"2.12.0", "2.11.12"}, []string{"2.12.1"}},
		{"==2.15.*", []string{"2.15.0", "2.15.13"}, []string{"2.16.0", "2.14.18"}},
		{"!=2.13.*,>=2.12", []string{"2.12.0", "2.14.0"}, []string{"2.13.0", "2.11.0"}},
		{"~=2.14.1", []string{"2.14.1", "2.14.18"}, []string{"2.14.0", "2.15.0"}},
		{"~=2.14", []string{"2.14.0", "2.22.1"}, []string{"2.13.13", "3.0.0"}},
		{"==2.15.3", []string{"2.15.3"}, []string{"2.15.4"}},
		{" >= 2.15.0rc1 ", []string{"2.15.0"}, []string{"2.14.18"}},
		{"<2.16.0rc1", []string{"2.15.13"}, []string{"2.16.0"}},
		{"===2.15.0", []string{"2.15.0"}, []string{"2.15.0.0"}},
	} {
		s, err := ParseSpecifier(tc.spec)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		for _, v := range tc.in {
			if !s.Contains(v) {
				t.Errorf("%q does not contain %s", tc.spec, v)
			}
		}
		for _, v := range tc.out {
			if s.Contains(v) {
				t.Errorf("%q contains %s", tc.spec, v)
			}
		}
	}
	for _, bad := range []string{"", "  ", "2.9", ">=", ">=x.y", ">=2.9.*", "~=2", ">=2.9,", "1!2.0"} {
		if _, err := ParseSpecifier(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if s, _ := ParseSpecifier(">=2.9"); s.Contains("latest") {
		t.Error("a word is in a set")
	}
}

// TestR_VULN_038_ASpecifierBelowARelease: Below tells a requires_ansible that admits nothing from a release on, the ceiling the end of
// life of a runtime reads (vulnerability-scanning.md Q-VULN-378). Literals, microseconds.
func TestR_VULN_038_ASpecifierBelowARelease(t *testing.T) {
	for _, tc := range []struct {
		spec, at string
		below    bool
	}{
		{"<2.9", "2.9.0", true},
		{"<2.9.0rc1", "2.9.0", true},
		{"<2.10", "2.9.0", false},
		{"<=2.8.20", "2.9.0", true},
		{"<=2.9", "2.9.0", false},
		{"==2.8.*", "2.9.0", true},
		{"==2.*", "2.9.0", false},
		{"==2.8.3", "2.9.0", true},
		{"===2.8.3", "2.9.0", true},
		{"~=2.8.1", "2.9.0", true},
		{"~=2.8", "2.9.0", false},
		{">=2.5,<2.9", "2.9.0", true},
		{">=2.5", "2.9.0", false},
		{"!=2.8.*", "2.9.0", false},
	} {
		s, err := ParseSpecifier(tc.spec)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		if got := s.Below(tc.at); got != tc.below {
			t.Errorf("%q below %s: %v, want %v", tc.spec, tc.at, got, tc.below)
		}
	}
	if s, _ := ParseSpecifier("<2.9"); s.Below("not a version") {
		t.Error("below text that is no version")
	}
}
