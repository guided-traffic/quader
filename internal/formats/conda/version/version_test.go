package version_test

import (
	"bytes"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// The tables below are read from conda's tests/models/test_version.py at the tag 26.11.0: test_version_order, test_openssl_convention,
// test_pep440 and test_hexrd, each list in conda's ascending order. Three versions of test_version_order are not CEP-26 versions and
// are refused instead (TestR_CONDA_003_AVersionIsHeldToCEP26).
var (
	versionOrder = []string{
		"0.4", "0.4.0", "0.4.1a.vc11", "0.4.1.rc", "0.4.1.vc11", "0.4.1", "0.5a1", "0.5b3", "0.5z", "0.5za", "0.5",
		"0.5_5", "0.9.6", "0.960923", "1.0", "1.0.4a3", "1.0.4b1", "1.0.4", "1.1dev1", "1.1_", "1.1a1", "1.1.dev1", "1.1.a1", "1.1",
		"1.1.post1", "1.1.1dev1", "1.1.1rc1", "1.1.1", "1.1.1post1", "1.1post1", "2g6", "2.0b1pr0", "2.2be.ta29", "2.2be5ta29",
		"2.2beta29", "2.2.0.1", "3.1.1.6", "3.2.p.r0", "3.2.pr0", "3.2.pr.1", "5.5.kw", "11g", "14.3.1", "14.3.1.post26.g9d75ca2",
		"1996.07.12", "1!0.4.1", "1!3.1.1.6", "2!0.4.1",
	}
	openssl = []string{
		"1.0.1dev", "1.0.1_", "1.0.1a", "1.0.1b", "1.0.1c", "1.0.1d", "1.0.1r", "1.0.1rc", "1.0.1rc1", "1.0.1rc2", "1.0.1s", "1.0.1",
		"1.0.1post.a", "1.0.1post.b", "1.0.1post.z", "1.0.1post.za", "1.0.2",
	}
	pep440 = []string{
		"1.0a1", "1.0a2.dev456", "1.0a12.dev456", "1.0a12", "1.0b1.dev456", "1.0b2", "1.0b2.post345.dev456", "1.0b2.post345",
		"1.0c1.dev456", "1.0c1", "1.0c3", "1.0rc2", "1.0.dev456", "1.0", "1.0.post456.dev34", "1.0.post456", "1.1.dev1",
		"1.2.r32+123456", "1.2.rev33+123456", "1.2+abc", "1.2+abc123def", "1.2+abc123", "1.2+123abc", "1.2+123abc456", "1.2+1234.abc",
		"1.2+123456",
		"1!1.0a1", "1!1.0a2.dev456", "1!1.0a12.dev456", "1!1.0a12", "1!1.0b1.dev456", "1!1.0b2", "1!1.0b2.post345.dev456",
		"1!1.0b2.post345", "1!1.0c1.dev456", "1!1.0c1", "1!1.0c3", "1!1.0rc2", "1!1.0.dev456", "1!1.0", "1!1.0.post456.dev34",
		"1!1.0.post456", "1!1.1.dev1", "1!1.2.r32+123456", "1!1.2.rev33+123456", "1!1.2+abc", "1!1.2+abc123def", "1!1.2+abc123",
		"1!1.2+123abc", "1!1.2+123abc456", "1!1.2+1234.abc", "1!1.2+123456",
	}
	hexrd = []string{"0.3.0.dev", "0.3.3"}
)

func parse(t *testing.T, s string) version.Version {
	t.Helper()
	v, err := version.Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return v
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// R-CONDA-003: conda's tables come out in conda's order, by Compare and by the key, and the key agrees with Compare on every pair of
// every table. Microseconds; strings.
func TestR_CONDA_003_VersionsOrderAsCondasVersionOrder(t *testing.T) {
	var all []version.Version
	for name, table := range map[string][]string{"version_order": versionOrder, "openssl": openssl, "pep440": pep440, "hexrd": hexrd} {
		vs := make([]version.Version, len(table))
		for i, s := range table {
			vs[i] = parse(t, s)
		}
		for i := range vs {
			for j := i + 1; j < len(vs); j++ {
				if version.Compare(vs[i], vs[j]) > 0 || version.Compare(vs[j], vs[i]) < 0 {
					t.Errorf("%s: %s sorts after %s", name, vs[i], vs[j])
				}
			}
		}
		all = append(all, vs...)
	}
	for _, a := range all {
		for _, b := range all {
			if got, want := sign(bytes.Compare(a.Key(), b.Key())), version.Compare(a, b); got != want {
				t.Errorf("key of %s vs %s: %d, Compare %d", a, b, got, want)
			}
		}
	}
}

// R-CONDA-003: the equalities and inequalities test_version_order asserts. Microseconds; strings.
func TestR_CONDA_003_EqualVersions(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		equal bool
	}{
		{"0.4", "0.4.0", true},
		{"0.4", "0.4.1", false},
		{"0.4.a1", "0.4.0a1", true},
		{"0.4.a1", "0.4.1a1", false},
		{"1.1", "1.1.0", true},
		{"1.1.0dev1", "1.1.dev1", true},
		{"1.1.0post1", "1.1.post1", true},
		{"1!1.0", "1!1.0.0", true},
		{"1.0+a", "1.0+a.0", true},
		{"1.0", "1.0+0", true},
		{"00.1", "0.1", true},
		{"0!1", "1", true},
	} {
		a, b := parse(t, c.a), parse(t, c.b)
		if got := version.Compare(a, b) == 0; got != c.equal {
			t.Errorf("%s == %s: %v", c.a, c.b, got)
		}
		if got := bytes.Equal(a.Key(), b.Key()); got != c.equal {
			t.Errorf("key of %s == %s: %v", c.a, c.b, got)
		}
		if c.equal && bytes.Equal(a.SortKey(), b.SortKey()) {
			t.Errorf("the sort keys of %s and %s are equal", c.a, c.b)
		}
	}
}

// R-CONDA-003: a version has CEP-26's characters and at most 64 of them, and is one VersionOrder reads: test_version_order's invalid
// strings, and its three versions that only VersionOrder reads (a capital letter, "-", "*"). Microseconds; strings.
func TestR_CONDA_003_AVersionIsHeldToCEP26(t *testing.T) {
	for _, s := range []string{
		"", "  ", "3.5&1", "5.5++", "5.5..mw", "!", "a!1.0", "a!b!1.0", // test_version_order
		"0.5C1", "0.5-5", "0.5*", // VersionOrder reads them, CEP-26 does not
		"+1", "1.0+", "1.0+a+b", "1.", ".1", "_1", "1!", "1.0+a_", "1-0", " 1.0", "1.0\x00",
		"1." + string(make([]byte, 63)),
	} {
		if version.Valid(s) {
			t.Errorf("%q is valid", s)
		}
	}
	long := "1"
	for len(long) < version.MaxLen {
		long += "0"
	}
	for _, s := range []string{"1", "1.0_", "1._", "1__", "1!1.0+abc.1", "2024.10.1", long} {
		if !version.Valid(s) {
			t.Errorf("%q is not valid", s)
		}
	}
	if version.Valid(long + "0") {
		t.Errorf("a version of 65 characters is valid")
	}
}

// R-API-029: the sort key of a string that is no version sorts before every version. Microseconds; strings.
func TestR_CONDA_003_TheSortKeyOfAStringThatIsNoVersion(t *testing.T) {
	if bytes.Compare(version.SortKeyOf("0.5C1"), version.SortKeyOf("0")) >= 0 {
		t.Error("a string that is no version sorts after a version")
	}
	if bytes.Compare(version.SortKeyOf("1.0"), version.SortKeyOf("1.0.post1")) >= 0 {
		t.Error("1.0 sorts after 1.0.post1")
	}
}

// FuzzR_CONDA_003_Order: whatever the strings, Parse never panics, a version's key agrees with Compare, and Compare is antisymmetric.
func FuzzR_CONDA_003_Order(f *testing.F) {
	for i, s := range versionOrder {
		f.Add(s, openssl[i%len(openssl)])
	}
	f.Add("1.0+a.0", "1.0+a")
	f.Add("1!0", "0!1_")
	f.Fuzz(func(t *testing.T, a, b string) {
		va, errA := version.Parse(a)
		vb, errB := version.Parse(b)
		if errA != nil || errB != nil {
			return
		}
		c := version.Compare(va, vb)
		if c != -version.Compare(vb, va) {
			t.Fatalf("Compare(%q, %q) is not antisymmetric", a, b)
		}
		if k := sign(bytes.Compare(va.Key(), vb.Key())); k != c {
			t.Fatalf("key of %q vs %q: %d, Compare %d", a, b, k, c)
		}
	})
}
