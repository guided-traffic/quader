package dependents

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestR_API_086_ARowIsKeptOnceWithinTheBoundsOfTheTable: a repeated row is one, an empty or overlong name and an overlong kind are no
// row, a range is cut at a character, and a version keeps at most maxPerItem rows. Unit, microseconds.
func TestR_API_086_ARowIsKeptOnceWithinTheBoundsOfTheTable(t *testing.T) {
	long := strings.Repeat("ü", maxRange+10)
	got := clean([]Dependency{
		{Name: "a", Range: "1"},
		{Name: " a ", Range: "1"},
		{Name: "a", Range: "1", Provides: true},
		{Name: ""},
		{Name: strings.Repeat("n", MaxName+1)},
		{Name: "b", Kind: strings.Repeat("k", maxKind+1)},
		{Name: "c", Range: long},
	})
	if len(got) != 3 || got[0].Name != "a" || !got[1].Provides || got[2].Name != "c" || utf8.RuneCountInString(got[2].Range) != maxRange {
		t.Fatalf("%+v", got)
	}
	many := make([]Dependency, maxPerItem+5)
	for i := range many {
		many[i] = Dependency{Name: "p" + strconv.Itoa(i)}
	}
	if n := len(clean(many)); n != maxPerItem {
		t.Fatalf("%d rows, want %d", n, maxPerItem)
	}
}

// TestR_API_086_ADependencyOnTheLongestNameIsKept: a name of 1,024 bytes, the longest a package has, is kept and one byte more is not,
// counted in bytes whatever the letters. Unit, strings of 2 KB, microseconds.
func TestR_API_086_ADependencyOnTheLongestNameIsKept(t *testing.T) {
	for _, letter := range []string{"n", "\U0001F600"} {
		longest := strings.Repeat(letter, MaxName/len(letter))
		if got := clean([]Dependency{{Name: longest}, {Name: longest + "n"}}); len(got) != 1 || got[0].Name != longest {
			t.Errorf("%d rows of a name of 1,024 bytes of %q and one of 1,025, want the first alone", len(got), letter)
		}
	}
}

// TestR_ARCH_028_TheTextOfADependencyIsCleaned: U+0000 and bytes that are no UTF-8, which the table's text columns refuse, become U+FFFD
// before a row is measured and compared: two spellings that clean to one row are one, and a range is cut to the table's characters. Unit,
// bytes, microseconds.
func TestR_ARCH_028_TheTextOfADependencyIsCleaned(t *testing.T) {
	got := clean([]Dependency{
		{Name: "a\x00", Kind: "k\xff", Range: "@ https://e.test/\x00"},
		{Name: "a\xff", Kind: "k\x00", Range: "@ https://e.test/\xe9"},
		{Name: strings.Repeat("\x00", MaxName/3)},
		{Name: strings.Repeat("\x00", MaxName/3+1)},
		{Name: "c", Range: strings.Repeat("\x00", maxRange+1)},
	})
	want := []Dependency{
		{Name: "a\uFFFD", Kind: "k\uFFFD", Range: "@ https://e.test/\uFFFD"},
		{Name: strings.Repeat("\uFFFD", MaxName/3)},
		{Name: "c", Range: strings.Repeat("\uFFFD", maxRange)},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("clean = %+v\nwant    %+v", got, want)
	}
}
