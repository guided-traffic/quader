package rpmver

import (
	"strings"
	"testing"
)

// rpmTable is rpm's own table of rpmvercmp (tests/rpmvercmp.at of rpm, the rows it runs): a, b and the sign of the comparison.
const rpmTable = `
1.0 1.0 0
1.0 2.0 -1
2.0 1.0 1
2.0.1 2.0.1 0
2.0 2.0.1 -1
2.0.1 2.0 1
2.0.1a 2.0.1a 0
2.0.1a 2.0.1 1
2.0.1 2.0.1a -1
5.5p1 5.5p1 0
5.5p1 5.5p2 -1
5.5p2 5.5p1 1
5.5p10 5.5p10 0
5.5p1 5.5p10 -1
5.5p10 5.5p1 1
10xyz 10.1xyz -1
10.1xyz 10xyz 1
xyz10 xyz10 0
xyz10 xyz10.1 -1
xyz10.1 xyz10 1
xyz.4 xyz.4 0
xyz.4 8 -1
8 xyz.4 1
xyz.4 2 -1
2 xyz.4 1
5.5p2 5.6p1 -1
5.6p1 5.5p2 1
5.6p1 6.5p1 -1
6.5p1 5.6p1 1
6.0.rc1 6.0 1
6.0 6.0.rc1 -1
10b2 10a1 1
10a2 10b2 -1
1.0aa 1.0aa 0
1.0a 1.0aa -1
1.0aa 1.0a 1
10.0001 10.0001 0
10.0001 10.1 0
10.1 10.0001 0
10.0001 10.0039 -1
10.0039 10.0001 1
4.999.9 5.0 -1
5.0 4.999.9 1
20101121 20101121 0
20101121 20101122 -1
20101122 20101121 1
2_0 2_0 0
2.0 2_0 0
2_0 2.0 0
a a 0
a+ a+ 0
a+ a_ 0
a_ a+ 0
+a +a 0
+a _a 0
_a +a 0
+_ +_ 0
_+ +_ 0
_+ _+ 0
+ _ 0
_ + 0
1.0~rc1 1.0~rc1 0
1.0~rc1 1.0 -1
1.0 1.0~rc1 1
1.0~rc1 1.0~rc2 -1
1.0~rc2 1.0~rc1 1
1.0~rc1~git123 1.0~rc1~git123 0
1.0~rc1~git123 1.0~rc1 -1
1.0~rc1 1.0~rc1~git123 1
1.0^ 1.0^ 0
1.0^ 1.0 1
1.0 1.0^ -1
1.0^git1 1.0^git1 0
1.0^git1 1.0 1
1.0 1.0^git1 -1
1.0^git1 1.0^git2 -1
1.0^git2 1.0^git1 1
1.0^git1 1.01 -1
1.01 1.0^git1 1
1.0^20160101 1.0^20160101 0
1.0^20160101 1.0.1 -1
1.0.1 1.0^20160101 1
1.0^20160101^git1 1.0^20160101^git1 0
1.0^20160102 1.0^20160101^git1 1
1.0^20160101^git1 1.0^20160102 -1
1.0~rc1^git1 1.0~rc1^git1 0
1.0~rc1^git1 1.0~rc1 1
1.0~rc1 1.0~rc1^git1 -1
1.0^git1~pre 1.0^git1~pre 0
1.0^git1 1.0^git1~pre 1
1.0^git1~pre 1.0^git1 -1
`

func TestR_RPM_004_RpmsOwnComparisonTable(t *testing.T) {
	rows := 0
	for _, line := range strings.Split(strings.TrimSpace(rpmTable), "\n") {
		f := strings.Fields(line)
		want := map[string]int{"-1": -1, "0": 0, "1": 1}[f[2]]
		if got := Compare(f[0], f[1]); got != want {
			t.Errorf("Compare(%q, %q) = %d, want %d", f[0], f[1], got, want)
		}
		rows++
	}
	if rows != 91 {
		t.Fatalf("the table has %d rows, want rpm's 91", rows)
	}
}

// The examples of R-RPM-004 and the order of whole <EVR>s.
func TestR_RPM_004_EVROrder(t *testing.T) {
	chain := []string{"0.9-1", "1.0~rc1-1", "1.0-1", "1.0-1.el10", "1.0-2", "1.0^git1-1", "1.0a-1", "1.0.1-1", "1:0.1-1", "1:9.9-1", "2:1.0-1"}
	for i, a := range chain {
		for j, b := range chain {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := CompareEVR(ParseEVR(a), ParseEVR(b)); got != want {
				t.Errorf("CompareEVR(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
	if CompareEVR(ParseEVR("0:1.0-1"), ParseEVR("1.0-1")) != 0 || CompareEVR(ParseEVR("00:1.0-1"), ParseEVR("0:1.0-1")) != 0 {
		t.Error("epoch 0 and no epoch are not equal")
	}
}

func TestR_RPM_004_EVRString(t *testing.T) {
	for in, want := range map[string]string{
		"0:1.0-1.el10":        "1.0-1.el10",
		"2:4.18.0-553.el8_10": "2:4.18.0-553.el8_10",
		"1.0":                 "1.0",
		"1.0-1-2":             "1.0-1-2",
		"x:1.0-1":             "x:1.0-1",
		"010:1.0-1":           "10:1.0-1",
	} {
		v := ParseEVR(in)
		if got := v.String(); got != want {
			t.Errorf("ParseEVR(%q).String() = %q, want %q", in, got, want)
		}
	}
	if v := ParseEVR("1.0-1-2"); v.Version != "1.0-1" || v.Release != "2" {
		t.Errorf("the release is not the part after the last hyphen: %+v", v)
	}
	if v := ParseEVR("x:1.0-1"); v.Epoch != "" || v.Version != "x:1.0" {
		t.Errorf("an epoch that is no number is part of the version: %+v", v)
	}
	if n := ParseEVR("4294967296:1").EpochNumber(); n != 0 {
		t.Errorf("an epoch past 32 bits = %d, want 0", n)
	}
}

func TestR_RPM_004_NameGrammar(t *testing.T) {
	for _, ok := range []string{"bash", "Foo", "foo", "python3.12-libs", "libstdc++", "a", "0ad", "x_y", strings.Repeat("a", 255)} {
		if !ValidName(ok) {
			t.Errorf("ValidName(%q) = false", ok)
		}
	}
	for _, bad := range []string{"", "-foo", ".foo", "_foo", "+foo", "foo bar", "foo/bar", "foo:bar", "f\x00", "grüße", strings.Repeat("a", 256)} {
		if ValidName(bad) {
			t.Errorf("ValidName(%q) = true", bad)
		}
	}
}
