package pub

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// TestR_CUR_006_PubsCanonIsItsCanonicalForm: the canon a rule, a request and a question are folded with answers pub's canonical form, the
// same text for one that is canonical, and refuses what pub does not read and what is past the bound. Unit, strings of bytes.
func TestR_CUR_006_PubsCanonIsItsCanonicalForm(t *testing.T) {
	canon := New().Descriptor().VersionCanon
	for in, want := range map[string]string{
		"0.0.01": "0.0.1", "0.0.1": "0.0.1", "2026.01.05": "2026.1.5", " 1.2.03 ": "1.2.3",
		"1.0.0-01": "1.0.0-1", "1.0.0-beta.02": "1.0.0-beta.2", "1.0.0-0x10": "1.0.0-0x10", "1.0.0-Beta": "1.0.0-Beta",
		"1.0.0+2": "1.0.0+2", "1.0.0+02": "1.0.0+2",
		"": "", "1.0": "", "v1.0.0": "", "^1.0.0": "",
		"1.0.0-" + strings.Repeat("a", pubver.MaxLength): "",
	} {
		got, ok := canon.Canonical(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %t, want %q", in, got, ok, want)
		}
		if again, _ := canon.Canonical(got); again != got {
			t.Errorf("%q folded twice: %q, want %q", in, again, got)
		}
	}
}

// TestR_CUR_006_ARuleOfPubMeetsTheVersionInEverySpelling: a rule on a version typed with a leading zero, stored through the canon as the
// rules' store writes it, decides the version the listing names, and one on the listed text decides the version typed otherwise; build
// metadata is another version. Unit, two rules in memory.
func TestR_CUR_006_ARuleOfPubMeetsTheVersionInEverySpelling(t *testing.T) {
	canon := rules.Canon{Name: func(s string) (string, bool) { return s, true }, Version: versionCanon{}.Canonical}
	for _, typed := range []string{"0.0.01", "0.0.1"} {
		stored, ok := canon.Version(typed)
		if !ok {
			t.Fatalf("%s is no version", typed)
		}
		set, err := rules.Compile(remotecuration.AllExceptBlocked, 1,
			[]rules.Rule{{Kind: remotecuration.KindVersion, Name: kitPackage, Version: stored, Effect: remotecuration.Block}}, nil, canon)
		if err != nil {
			t.Fatal(err)
		}
		for asked, delivered := range map[string]bool{"0.0.1": false, "0.0.01": false, "0.0.1+1": true, "0.0.10": true} {
			if d := set.Decide(kitPackage, asked); d.Delivered != delivered {
				t.Errorf("a block of %s, asked for %s: delivered %t, want %t", typed, asked, d.Delivered, delivered)
			}
		}
	}
}

// listingUpstream answers the kit's package with one listing.
type listingUpstream struct {
	discover.Upstream
	doc []byte
}

func (u listingUpstream) Document(context.Context, string, string) ([]byte, bool, error) {
	return u.doc, true, nil
}

// TestR_PUB_017_TheCatalogueNamesAVersionInItsCanonicalForm: over a listing that writes versions with leading zeros the catalogue answers
// each version once, in its canonical form, the first listed for two texts of one version; a version typed in either spelling filters to
// it, over the pages too; a hit's newest version is canonical. Unit, a listing of five versions, about 2 KB.
func TestR_PUB_017_TheCatalogueNamesAVersionInItsCanonicalForm(t *testing.T) {
	ctx := context.Background()
	doc := strings.Replace(string(kitListing("0.0.01", "0.0.1", "1.0.0-beta.02", "1.0.0-01a", "1.01.0")), `"retracted":false`, `"retracted":true`, 2)
	u := listingUpstream{doc: []byte(doc)} // latest's object and that of 0.0.01 are retracted
	ask := func(filter string, limit int) (out []string) {
		t.Helper()
		rq := discover.VersionsRequest{Filter: filter, Limit: limit}
		for {
			p, err := remoteAdapter{}.Package(ctx, u, kitPackage, rq)
			if err != nil || !p.Found {
				t.Fatalf("the package for %q: %+v %v", filter, p, err)
			}
			for _, v := range p.Versions {
				if yanked := v.Flagged("yanked"); yanked != (v.Version == "0.0.1") {
					t.Errorf("%s is flagged yanked %t: the first listed of two texts is the version", v.Version, yanked)
				}
				out = append(out, v.Version)
			}
			if p.Done {
				if p.Total != len(out) {
					t.Errorf("the filter %q counts %d versions and answers %v", filter, p.Total, out)
				}
				return out
			}
			rq.Cursor = p.Cursor
		}
	}
	for _, c := range []struct {
		filter string
		want   []string
	}{
		{"", []string{"1.1.0", "1.0.0-beta.2", "1.0.0-01a", "0.0.1"}},
		{"0.0.01", []string{"0.0.1"}},
		{" 0.0.1 ", []string{"0.0.1"}},
		{"1.0.0-beta.02", []string{"1.0.0-beta.2"}},
		{"1.0.0-01", []string{"1.0.0-01a"}}, // the start of a listed text stays a filter
		{"1.0.0", []string{"1.0.0-beta.2", "1.0.0-01a"}},
		{"9.9.09", nil},
	} {
		for _, limit := range []int{0, 1} {
			if got := ask(c.filter, limit); !slices.Equal(got, c.want) {
				t.Errorf("the filter %q by pages of %d: %v, want %v", c.filter, limit, got, c.want)
			}
		}
	}
	hit, ok, err := pinnedHit(ctx, u, kitPackage, nil)
	if err != nil || !ok || hit.Latest != "1.1.0" {
		t.Errorf("the hit %+v %t %v, want its newest version 1.1.0", hit, ok, err)
	}
}

// TestR_PUB_017_AVersionsPlanReachesTheListedText: a version asked in its canonical form or in another spelling is planned at the address
// the upstream's listing gives it: its own text where it is listed, else the first listed version equal to it. Unit, two listings.
func TestR_PUB_017_AVersionsPlanReachesTheListedText(t *testing.T) {
	for _, c := range []struct {
		listed      []string
		asked, want string
	}{
		{[]string{"0.0.01", "1.0.0"}, "0.0.1", "0.0.01"},
		{[]string{"0.0.01", "1.0.0"}, "0.0.01", "0.0.01"},
		{[]string{"0.0.1", "1.0.0"}, " 0.0.01 ", "0.0.1"},
		{[]string{"0.0.01", "0.0.1"}, "0.0.1", "0.0.1"},
		{[]string{"0.0.01", "0.0.001"}, "0.0.1", "0.0.01"},
		{[]string{"0.0.01", "1.0.0"}, "0.0.2", ""},
		{[]string{"0.0.01", "1.0.0"}, "0.0.1+1", ""},
		{[]string{"0.0.01", "1.0.0"}, "0.0", ""},
	} {
		p, ok, err := remoteAdapter{}.VersionProbe(context.Background(), listingUpstream{doc: kitListing(c.listed...)}, kitPackage, c.asked)
		if err != nil || ok != (c.want != "") || p.Version != c.want {
			t.Errorf("%v asked for %q: %+v %t %v, want %q", c.listed, c.asked, p, ok, err, c.want)
			continue
		}
		if want := []formats.Path{{Path: archivePath(kitPackage, c.want)}}; ok && !slices.Equal(p.Files, want) {
			t.Errorf("%v asked for %q: %v, want %v", c.listed, c.asked, p.Files, want)
		}
	}
}
