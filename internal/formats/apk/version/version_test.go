package version

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// TestR_APK_005_TheOrderIsApkToolsOrder: the 200 pairs of testdata/order.txt, each with the answer of `apk version -t` of apk-tools
// 3.0.12 (testdata/make-order.sh), in both directions.
func TestR_APK_005_TheOrderIsApkToolsOrder(t *testing.T) {
	f, err := os.Open("testdata/order.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	want := map[string]int{"<": -1, "=": 0, ">": 1}
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 3 {
			t.Fatalf("line %q", sc.Text())
		}
		a, op, b := fields[0], fields[1], fields[2]
		w, ok := want[op]
		if !ok {
			t.Fatalf("line %q", sc.Text())
		}
		if !Valid(a) || !Valid(b) {
			t.Errorf("%q or %q is refused", a, b)
		}
		if got := Compare(a, b); got != w {
			t.Errorf("Compare(%q, %q) = %d, apk says %s", a, b, got, op)
		}
		if got := Compare(b, a); got != -w {
			t.Errorf("Compare(%q, %q) = %d, apk says the reverse of %s", b, a, got, op)
		}
		n++
	}
	if n != 200 {
		t.Fatalf("%d pairs, want 200", n)
	}
}

// TestR_APK_005_TheSpecsChain: the examples of R-APK-005.
func TestR_APK_005_TheSpecsChain(t *testing.T) {
	for _, chain := range [][]string{{"1.0_rc1", "1.0", "1.0_p1", "1.0a"}, {"1.0-r0", "1.0-r1"}, {"9f-r0", "9g-r0"}} {
		for i := 1; i < len(chain); i++ {
			if !Less(chain[i-1], chain[i]) || Less(chain[i], chain[i-1]) {
				t.Errorf("%q is not before %q", chain[i-1], chain[i])
			}
		}
	}
}

// TestR_APK_005_VersionsOutsideTheGrammarAreRefused: strings `apk version -c` of apk-tools 3.0.12 calls invalid, among them a number
// beyond 64 bits, and a version longer than MaxBytes.
func TestR_APK_005_VersionsOutsideTheGrammarAreRefused(t *testing.T) {
	for _, s := range []string{
		"", "1.0.", "a1", "1.0-r", "1.0_foo", "1.0~ABC", "1..0", "1.0-r1a", "1.0a1", "1.0ab", "1.0~", "1.0_p1-r1-r2",
		"1.0-r1_p1", "1.0~a_p1", "1_", "1.0_", ".1", "1.0A", "1-1", "1.0-R1", "1.0~abc~def", "1.0_rc1a", "1.0_P1", "v1.0",
		"18446744073709551616", "1.0-r18446744073709551616", "1.0_p18446744073709551616", "1" + strings.Repeat(".1", MaxBytes/2),
	} {
		if Valid(s) {
			t.Errorf("%q is taken", s)
		}
	}
	for _, s := range []string{"0", "9f-r0", "1.37.0-r30", "2.0_rc1~deadbeef-r2", "18446744073709551615", "1.0_alpha1_beta2_p", "11" + strings.Repeat(".1", MaxBytes/2-1)} {
		if !Valid(s) {
			t.Errorf("%q is refused", s)
		}
	}
	if Compare("x", "1") != -1 || Compare("1", "x") != 1 || Compare("x", "y") != -1 {
		t.Error("a string outside the grammar does not order first")
	}
}

// TestR_APK_004_Dependencies: the text form of every operator apk mkpkg of apk-tools 3.0.12 wrote for the dependencies
// "a b=1 c>2 d<3 d2>=4 d3<=5 e~6 f>~7 !g h><i", with the match values it stored (observed in its ADB block).
func TestR_APK_004_Dependencies(t *testing.T) {
	for _, c := range []struct {
		text    string
		match   uint32
		written bool
	}{
		{"a", 0, false},
		{"b=1", 0, false},
		{"c>2", 4, true},
		{"d<3", 2, true},
		{"d2>=4", 5, true},
		{"d3<=5", 3, true},
		{"e~6", 9, true},
		{"f>~7", 13, true},
		{"!g", 23, true},
		{"h><i", 6, true},
		{"so:libc.musl-x86_64.so.1", 0, false},
		{"!old<2", 18, true},
		{"eapol-test=2025.08.26~ca266cc2-r9", 0, false},
	} {
		d, err := ParseDependency(c.text)
		if err != nil {
			t.Fatalf("%q: %v", c.text, err)
		}
		if d.String() != c.text {
			t.Errorf("%q is written back as %q", c.text, d.String())
		}
		m, ok := d.Match()
		if m != c.match || ok != c.written {
			t.Errorf("%q: match %d %v, want %d %v", c.text, m, ok, c.match, c.written)
		}
		back, err := FromMatch(d.Name, d.Version, m, ok)
		if err != nil || back != d {
			t.Errorf("%q: read back as %+v, %v", c.text, back, err)
		}
	}
	for _, s := range []string{"", "!", "a=", "=1", "a=>1", "a b", "a=1=2", "a!=1"} {
		if _, err := ParseDependency(s); err == nil {
			t.Errorf("%q is taken", s)
		}
	}
	if _, err := FromMatch("a", "1", 7, true); err == nil {
		t.Error("a match no operator writes is taken")
	}
}

// TestR_APK_005_ADependencyReadsBackAsItWasTaken: every dependency FromMatch takes from a v3 file's fields is the one ParseDependency
// reads from its text, which is what a package's row keeps and an index is built from; a name that holds an operator is not taken, as its
// text would name another dependency or none (SR-115). Unit tier, microseconds.
func TestR_APK_005_ADependencyReadsBackAsItWasTaken(t *testing.T) {
	names := []string{"a", "so:libc.musl-x86_64.so.1", "cmd:[", "/bin/sh", "a+b", "a=", "a=1", "a<2", "a>", "a~1", "=", "a><b", "!a", "a b", ""}
	versions := []string{"", "1.0-r0", "2025.08.26~ca266cc2-r9", "~1", "Q1abc", "=1", "<1", "1>2"}
	taken := map[string]bool{}
	for _, name := range names {
		for _, ver := range versions {
			for match := range uint32(0x101) {
				d, err := FromMatch(name, ver, match, match != 0)
				if err != nil {
					continue
				}
				taken[name] = true
				if back, err := ParseDependency(d.String()); err != nil || back != d {
					t.Errorf("FromMatch(%q, %q, %d) is %+v, its text %q reads as %+v, %v", name, ver, match, d, d.String(), back, err)
				}
			}
		}
	}
	for i, name := range names {
		if want := i < 5; taken[name] != want {
			t.Errorf("the name %q is taken: %v, want %v", name, taken[name], want)
		}
	}
}
