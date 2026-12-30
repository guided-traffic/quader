package archtest

import (
	"slices"
	"strings"
	"testing"
)

// TestR_ARCH_008_TheDataPortsThatOpenAStoredBlobAreAList: the host hands out stored content only after an artifact decision, and a data
// port that opens a blob by its digest, or a stored file by its path, reads past it. Every such function is a line of blobReaders with what
// calls it, one that reads through stored.Row.Read as well. The fixture's functions that are not listed are found, a method value among
// them, and so is a line whose function opens nothing. A spooled body, an upstream's answer and the digest of a row are no stored blob. The
// typed load of the module is shared with the other checks of the package.
func TestR_ARCH_008_TheDataPortsThatOpenAStoredBlobAreAList(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "blobreaders"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckBlobReaders("example.test/fix", pkgs, map[string]string{"bad.Store.Listed": "a job", "good.Read": "a job"}) {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		want := []string{
			"R-ARCH-008 blobReaders good.Read",
			"R-ARCH-008 internal/formatdata/bad/bad.go bad.Store.File",
			"R-ARCH-008 internal/formatdata/bad/bad.go bad.Store.Part",
			"R-ARCH-008 internal/formatdata/bad/bad.go bad.Store.Through",
			"R-ARCH-008 internal/formatdata/bad/bad.go bad.Store.Whole",
			"R-ARCH-008 internal/formatdata/bad/bad.go bad.value",
			"R-ARCH-008 internal/formatdata/stored/stored.go stored.Row.Read",
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckBlobReaders(module, pkgs, blobReaders()))
	})
}

// TestR_ARCH_008_TheFunctionsThatPassAnUpstreamsAnswerOnAreAList: RemoteFetcher.Exchange returns an upstream's answer for any address,
// stores nothing and names no path the host could hold. Every function of a format that calls it is a line of upstreamExchangers with what
// it reads; the fixture's two that are not listed are found, a method value among them, and so is a line whose function calls it no more. An
// exchange of a token is none. The typed load is the one of the check above.
func TestR_ARCH_008_TheFunctionsThatPassAnUpstreamsAnswerOnAreAList(t *testing.T) {
	t.Run("the fixture", func(t *testing.T) {
		pkgs, err := LoadTyped(fixtureDir(t, "blobreaders"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range CheckUpstreamExchangers("example.test/fix", pkgs, map[string]string{"bad.Listed": "a list", "good.Token": "a token"}) {
			got = append(got, v.Rule+" "+v.From+" "+v.To)
		}
		want := []string{
			"R-ARCH-008 internal/formats/bad/bad.go bad.Answer",
			"R-ARCH-008 internal/formats/bad/bad.go bad.value",
			"R-ARCH-008 upstreamExchangers good.Token",
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckUpstreamExchangers(module, pkgs, upstreamExchangers()))
	})
}
