package rows_test

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

func TestIndexBaseCutsTheCompressionOfPackagesAndSourcesOnly(t *testing.T) {
	for in, want := range map[string][2]string{
		"main/binary-amd64/Packages.xz": {"main/binary-amd64/Packages", ".xz"},
		"main/binary-amd64/Packages":    {"main/binary-amd64/Packages", ""},
		"main/source/Sources.gz":        {"main/source/Sources", ".gz"},
		"Packages.zst":                  {"Packages", ".zst"},
	} {
		base, suffix, ok := rows.IndexBase(in)
		if !ok || base != want[0] || suffix != want[1] {
			t.Errorf("%s = %q %q %v", in, base, suffix, ok)
		}
	}
	for _, in := range []string{"main/Contents-amd64.gz", "main/i18n/Translation-en.xz", "Release", "main/binary-amd64/Packages.lzma", "NotPackages.gz"} {
		if _, _, ok := rows.IndexBase(in); ok {
			t.Errorf("%s is an index", in)
		}
	}
}

func TestPreferredIndexesPicksTheSmallestVariantOnePerIndex(t *testing.T) {
	f := func(p string, b byte) rows.ReleaseFile { return rows.ReleaseFile{Path: p, SHA256: [32]byte{b}} }
	files := []rows.ReleaseFile{
		f("main/binary-amd64/Packages", 1), f("main/binary-amd64/Packages.gz", 2), f("main/binary-amd64/Packages.xz", 3),
		f("main/binary-arm64/Packages.gz", 4), f("main/binary-arm64/Packages.bz2", 5),
		f("main/source/Sources.xz", 6), f("main/binary-amd64/Packages.diff/Index", 7), f("main/Contents-amd64.gz", 8),
		f("main/binary-amd64/by-hash/SHA256/aa", 9),
	}
	got := rows.PreferredIndexes(files, false)
	if len(got) != 2 || got[0].Path != "main/binary-amd64/Packages" || got[0].File != "main/binary-amd64/Packages.xz" || got[0].SHA256 != [32]byte{3} ||
		got[1].Path != "main/binary-arm64/Packages" || got[1].File != "main/binary-arm64/Packages.gz" {
		t.Errorf("packages = %+v", got)
	}
	got = rows.PreferredIndexes(files, true)
	if len(got) != 3 || got[2].Path != "main/source/Sources" {
		t.Errorf("with sources = %+v", got)
	}
}

func TestInScopeFollowsComponentAndArchitecture(t *testing.T) {
	comps, archs := []string{"main"}, []string{"amd64"}
	for path, want := range map[string]bool{
		"main/binary-amd64/Packages":    true,
		"main/binary-all/Packages":      true,
		"main/binary-arm64/Packages":    false,
		"contrib/binary-amd64/Packages": false,
		"main/source/Sources":           true,
		"contrib/source/Sources":        false,
		"Packages":                      true,
		"main/dep11/Components":         false,
	} {
		if got := rows.InScope(path, comps, archs); got != want {
			t.Errorf("%s = %v, want %v", path, got, want)
		}
	}
	if _, ok := rows.FileOf([]rows.ReleaseFile{{Path: "a"}}, "a"); !ok {
		t.Error("FileOf does not find a listed path")
	}
}

// The English translations a parse reads beside the Packages indexes (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-269): one
// per component, as its smallest variant, and only for the components a scope names. Unit tier, microseconds, no data.
func TestR_DEB_036_TheEnglishTranslationsAreParsedBesideThePackagesIndexes(t *testing.T) {
	f := func(p string, b byte) rows.ReleaseFile { return rows.ReleaseFile{Path: p, SHA256: [32]byte{b}} }
	files := []rows.ReleaseFile{
		f("main/binary-amd64/Packages.xz", 1), f("main/source/Sources.xz", 2),
		f("main/i18n/Translation-en", 3), f("main/i18n/Translation-en.bz2", 4), f("main/i18n/Translation-de.bz2", 5),
		f("contrib/i18n/Translation-en.xz", 6), f("main/i18n/by-hash/SHA256/aa", 7), f("main/i18n/Index", 8),
	}
	var got []string
	for _, ref := range rows.ParsedIndexes(files) {
		got = append(got, ref.File)
	}
	want := []string{"contrib/i18n/Translation-en.xz", "main/binary-amd64/Packages.xz", "main/i18n/Translation-en.bz2", "main/source/Sources.xz"}
	if !slices.Equal(got, want) {
		t.Fatalf("parsed = %q, want %q", got, want)
	}
	if s := rows.TranslationsInScope(files, []string{"main"}); len(s) != 1 || s[0].Path != "main/i18n/Translation-en" {
		t.Fatalf("the translations of main = %+v", s)
	}
	if !rows.IsTranslation("main/i18n/Translation-en") || rows.IsTranslation("main/i18n/Translation-de") || rows.IsTranslation("Translation-en") {
		t.Fatal("IsTranslation names another index")
	}
}

// TestR_DEB_022_TheIndexesThatListAPackageFile: the component's index of the file's architecture, the binary-all index of an
// architecture-independent file where the release lists one and the first architecture's where it does not, the top of a flat
// directory, and nothing of another component (Q-DEB-160). Unit, microseconds.
func TestR_DEB_022_TheIndexesThatListAPackageFile(t *testing.T) {
	f := func(p string) rows.ReleaseFile { return rows.ReleaseFile{Path: p} }
	debian := []rows.ReleaseFile{
		f("main/binary-all/Packages.xz"), f("main/binary-amd64/Packages.xz"), f("main/binary-arm64/Packages.xz"),
		f("main/debian-installer/binary-amd64/Packages.xz"), f("contrib/binary-amd64/Packages.xz"), f("main/source/Sources.xz"),
	}
	ubuntu := []rows.ReleaseFile{f("main/binary-i386/Packages.gz"), f("main/binary-amd64/Packages.gz")}
	flat := []rows.ReleaseFile{f("Packages.gz"), f("Packages")}
	paths := func(refs []rows.IndexRef) []string {
		var out []string
		for _, r := range refs {
			out = append(out, r.File)
		}
		return out
	}
	for _, c := range []struct {
		files []rows.ReleaseFile
		scope rows.FileScope
		want  []string
	}{
		{debian, rows.FileScope{Component: "main", Architecture: "arm64"}, []string{"main/binary-arm64/Packages.xz"}},
		{debian, rows.FileScope{Component: "main", Architecture: "all"}, []string{"main/binary-all/Packages.xz"}},
		{debian, rows.FileScope{Component: "main/debian-installer", Architecture: "amd64"}, []string{"main/debian-installer/binary-amd64/Packages.xz"}},
		{debian, rows.FileScope{Component: "non-free", Architecture: "amd64"}, nil},
		{debian, rows.FileScope{Architecture: "amd64"}, nil},
		{ubuntu, rows.FileScope{Component: "main", Architecture: "all"}, []string{"main/binary-amd64/Packages.gz"}},
		{flat, rows.FileScope{Architecture: "amd64"}, []string{"Packages.gz"}},
		{flat, rows.FileScope{Component: "main", Architecture: "amd64"}, nil},
		{debian, rows.FileScope{AnyComponent: true, Architecture: "arm64"}, []string{"main/binary-arm64/Packages.xz"}},
		{debian, rows.FileScope{AnyComponent: true, Architecture: "all"}, []string{
			"contrib/binary-amd64/Packages.xz", "main/binary-all/Packages.xz", "main/debian-installer/binary-amd64/Packages.xz",
		}},
		{ubuntu, rows.FileScope{AnyComponent: true}, []string{"main/binary-amd64/Packages.gz", "main/binary-i386/Packages.gz"}},
		{flat, rows.FileScope{AnyComponent: true}, []string{"Packages.gz"}},
	} {
		if got := paths(rows.IndexesForFile(c.files, c.scope)); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %v, want %v", c.scope, got, c.want)
		}
	}
}
