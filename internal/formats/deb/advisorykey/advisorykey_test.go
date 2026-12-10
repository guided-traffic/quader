package advisorykey

import (
	"slices"
	"testing"
)

// The release a suite stands for (Q-DEB-149): the codename before the first "-" or "/", and nothing for a name that is no codename.
func TestR_VULN_009_DebianASuiteStandsForTheReleaseItsCodenameNames(t *testing.T) {
	for _, c := range []struct {
		suite, want string
		ok          bool
	}{
		{"bookworm", "bookworm", true},
		{"bookworm-security", "bookworm", true},
		{"Bookworm-Updates", "bookworm", true},
		{"trixie-backports", "trixie", true},
		{"buster/updates", "buster", true},
		{" bullseye ", "bullseye", true},
		{"stable", "", false},
		{"testing", "", false},
		{"sid", "", false},
		{"unstable", "", false},
		{"jammy", "", false},
		{"acme-prod", "", false},
		{"bookwormish", "", false},
		{"", "", false},
	} {
		got, ok := SuiteRelease(c.suite)
		if got != c.want || ok != c.ok {
			t.Errorf("SuiteRelease(%q) = %q, %v; want %q, %v", c.suite, got, ok, c.want, c.ok)
		}
	}
}

// The source package and source version of a binary package (Q-DEB-149): the Source field's name and the version in its parentheses,
// else the binary's own.
func TestR_VULN_009_DebianABinaryIsMatchedByItsSourcePackageAndSourceVersion(t *testing.T) {
	for _, c := range []struct {
		pkg, version, field, name, sourceVersion string
	}{
		{"libssl3", "3.0.11-1~deb12u2", "openssl (3.0.11-1~deb12u1)", "openssl", "3.0.11-1~deb12u1"},
		{"libssl3", "3.0.11-1~deb12u2", "openssl", "openssl", "3.0.11-1~deb12u2"},
		{"hello", "2.10-3", "", "hello", "2.10-3"},
		{"libfoo1", "1:2.0-1+b1", "foo (1:2.0-1)", "foo", "1:2.0-1"},
		{"bar", "1.0-1", "  baz ( 2.0-1 ) ", "baz", "2.0-1"},
		{"bar", "1.0-1", "baz ()", "baz", "1.0-1"},
	} {
		name, v := Source(c.pkg, c.version, c.field)
		if name != c.name || v != c.sourceVersion {
			t.Errorf("Source(%q, %q, %q) = %q, %q; want %q, %q", c.pkg, c.version, c.field, name, v, c.name, c.sourceVersion)
		}
	}
}

// The keys of a stored binary package (Q-DEB-149): one per release its suites name, none when no suite names one.
func TestR_VULN_009_DebianAPackageHasOneKeyPerReleaseOfItsSuites(t *testing.T) {
	for _, c := range []struct {
		name   string
		suites []string
		want   []Match
	}{
		{
			"a release and its security suite are one key",
			[]string{"bookworm", "bookworm-security", "stable"},
			[]Match{{"bookworm/openssl", "3.0.11-1~deb12u1"}},
		},
		{
			"two releases are two keys",
			[]string{"trixie", "bookworm-updates"},
			[]Match{{"trixie/openssl", "3.0.11-1~deb12u1"}, {"bookworm/openssl", "3.0.11-1~deb12u1"}},
		},
		{"an alias names no release", []string{"stable", "sid"}, nil},
		{"no suite", nil, nil},
	} {
		got := Keys("libssl3", "3.0.11-1~deb12u2", "openssl (3.0.11-1~deb12u1)", c.suites)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: Keys = %v, want %v", c.name, got, c.want)
		}
		if Released(c.suites) != (len(c.want) > 0) {
			t.Errorf("%s: Released = %v", c.name, Released(c.suites))
		}
	}
}

// An advisory entry's release (Q-DEB-149): OSV names it by its number, a key by its codename; a key splits back into both parts.
func TestR_VULN_009_DebianAnEntryOfAReleaseNumberIsKeyedByItsCodename(t *testing.T) {
	for _, c := range []struct {
		qualifier, want string
		ok              bool
	}{
		{"12", "bookworm", true},
		{"11", "bullseye", true},
		{"3.0", "woody", true},
		{"13", "trixie", true},
		{"99", "", false},
		{"bookworm", "", false},
		{"", "", false},
	} {
		got, ok := ReleaseOf(c.qualifier)
		if got != c.want || ok != c.ok {
			t.Errorf("ReleaseOf(%q) = %q, %v; want %q, %v", c.qualifier, got, ok, c.want, c.ok)
		}
	}
	if code, src, ok := SplitKey(Key("bookworm", "openssl")); !ok || code != "bookworm" || src != "openssl" {
		t.Errorf("SplitKey(bookworm/openssl) = %q, %q, %v", code, src, ok)
	}
	for _, bad := range []string{"openssl", "stable/openssl", "bookworm/", ""} {
		if _, _, ok := SplitKey(bad); ok {
			t.Errorf("SplitKey(%q) is a key", bad)
		}
	}
}
