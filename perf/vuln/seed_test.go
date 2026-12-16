//go:build integration

package vulnperf

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/nuget"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/test/osvstub"
)

// TestR_VULN_028_TheSeededInstallation checks the setup of the run: 100,000 stored versions of the stated shape, named like
// the records of the dumps as the formats store a name, so that one version in ten has a record to match: 9,000 npm and
// 1,000 NuGet findings, 10,000 in all; and dumps of the stated sizes, 231,000 npm and 7,400 NuGet filler records and no
// filler in another ecosystem (R-VULN-028).
func TestR_VULN_028_TheSeededInstallation(t *testing.T) {
	in := newInstallation(t)
	n := func(q string, args ...any) int64 { return in.st.Number(q, args...) }
	if got := n(`SELECT count(*) FROM package_versions`); got != 100000 {
		t.Errorf("stored versions = %d, want 100000", got)
	}
	if got := n(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id WHERE r.format = 'npm'`); got != 90000 {
		t.Errorf("npm versions = %d, want 90000", got)
	}
	if got := n(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.format = 'npm'`); got != 9000 {
		t.Errorf("npm packages = %d, want 9000", got)
	}
	for _, repo := range []string{repoNPMLocal, repoNPMRemote} {
		if got := n(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1`, repo); got != 4500 {
			t.Errorf("%s has %d packages, want 4500", repo, got)
		}
	}

	// Every package row carries the folds its writer stores (packages.Folds, Q-HA-511), as the search reads them.
	var unfolded []string
	in.st.Query(`SELECT name, display_name, COALESCE(name_fold, ''), COALESCE(display_fold, ''), COALESCE(search_words, '') FROM packages`,
		func(rows pgx.Rows) error {
			var name, display string
			var got [3]string
			if err := rows.Scan(&name, &display, &got[0], &got[1], &got[2]); err != nil {
				return err
			}
			if nf, df, w := packages.Folds(name, display); got != [3]string{nf, df, w} {
				unfolded = append(unfolded, name)
			}
			return nil
		})
	if len(unfolded) > 0 {
		t.Errorf("%d package rows lack the folds their writer stores, the first %s", len(unfolded), unfolded[0])
	}

	// Every version row is keyed as the host's package writer keys it (R-API-029), so the reads that order by the stored key
	// take 1.<versionsPerPkg-1>.0 as every package's latest version, a release.
	last := "1." + strconv.Itoa(versionsPerPkg-1) + ".0"
	if got := n(`SELECT count(*) FROM (SELECT DISTINCT ON (package_id) version, prerelease FROM package_versions
		ORDER BY package_id, sort_key DESC) l WHERE l.version = $1 AND NOT l.prerelease`, last); got != npmPackages+nugetPackages {
		t.Errorf("%d packages have %s as their highest sort key, a release, want %d", got, last, npmPackages+nugetPackages)
	}

	// The dumps: npm's and NuGet's filler besides the fixture, and every other ecosystem of the source its fixture alone, so the
	// run imports the two dumps R-VULN-028 names and not a filler for every ecosystem the fixture holds (Q-VULN-382).
	fixture := osvstub.New(osvstub.Config{})
	fillers := map[string]int{"npm": npmFiller, "NuGet": nugetFiller}
	for _, eco := range osvstub.DefaultFixture().Ecosystems() {
		filler := fillers[eco]
		if got, want := len(in.stub.IDs(eco)), len(fixture.IDs(eco))+filler; got != want {
			t.Errorf("the %s dump holds %d records, want %d (%d filler records and the fixture)", eco, got, want, filler)
		}
	}

	// Every seeded name is the name a filler record's affected package gets from its format's adapter, so version 1.0.0 of
	// every package is affected by one record: the evaluation finds one version per package.
	type adapter interface{ AdvisoryName(string) (string, bool) }
	for _, tt := range []struct {
		eco string
		ad  adapter
		ids []string
	}{
		{"npm", &npm.Format{}, []string{"GHSA-fill-0000-0000", "GHSA-fill-4500-0000", "GHSA-fill-8999-0000"}},
		{"NuGet", &nuget.Format{}, []string{"GHSA-fill-0000-0000", "GHSA-fill-0500-0000", "GHSA-fill-0999-0000"}},
	} {
		for _, id := range tt.ids {
			raw, ok := in.stub.Record(tt.eco, id)
			if !ok {
				t.Fatalf("the %s dump has no record %s", tt.eco, id)
			}
			var rec struct {
				Affected []struct {
					Package struct {
						Name string `json:"name"`
					} `json:"package"`
				} `json:"affected"`
			}
			if err := json.Unmarshal(raw, &rec); err != nil || len(rec.Affected) != 1 {
				t.Fatalf("record %s: %v", id, err)
			}
			name, ok := tt.ad.AdvisoryName(rec.Affected[0].Package.Name)
			if !ok {
				t.Fatalf("the %s adapter refuses the name %q", tt.eco, rec.Affected[0].Package.Name)
			}
			if got := n(`SELECT count(*) FROM packages WHERE name = $1`, name); got != 1 {
				t.Errorf("%s record %s names %q, which %d seeded packages carry, want 1", tt.eco, id, name, got)
			}
		}
	}
	// A NuGet package is stored as a push stores it: the lower-cased ID as its name, the declared ID as its display name.
	if got := n(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id
		WHERE r.key = $1 AND p.name = lower(p.display_name) AND p.name <> p.display_name`, repoNuGet); got != nugetPackages {
		t.Errorf("%d NuGet packages carry the lower-cased ID as their name, want %d", got, nugetPackages)
	}
	if got := n(`SELECT count(*) FROM packages WHERE name = 'quader.test.filler0999' AND display_name = 'Quader.Test.Filler0999'`); got != 1 {
		t.Errorf("the last NuGet package is missing")
	}
}
