package cran

import (
	"archive/zip"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

// osvRecords reads testdata/osv/all.zip, OSV's CRAN/all.zip as published (fetched 2026-12-21, 11,944 bytes, SHA-256
// f71c441293f040c6527e0cdaf1cd0196fbd1a23e4ceec1fd47e7f42bd6f3d1c4): the 14 records of the R Consortium's R advisory database
// (RConsortium/r-advisory-database, Apache-2.0), RSEC-2023-0 to RSEC-2026-1, each of one package, by their identifiers.
func osvRecords(t *testing.T) map[string]*osv.Record {
	t.Helper()
	z, err := zip.OpenReader("testdata/osv/all.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := map[string]*osv.Record{}
	for _, f := range z.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		rec, err := osv.Decode(b, advisoryEcosystem, &Format{})
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		out[rec.Advisory.ID] = rec
	}
	return out
}

// TestR_CRAN_025_TheAdvisoriesNameThePackageAsWrittenInRsOrder is R-CRAN-025's unit criterion of the advisories: the adapter names the
// ecosystem CRAN, a package by its name as written (R's names are case-sensitive) and refuses a name R refuses; it reads every one of
// the 14 records of OSV's CRAN/all.zip with every range evaluable, each version a record lists is affected and its fixed version is not,
// and versions compare in R's order, so 1.0-1 is 1.0.1 and a fourth part sorts within its patch. Each record's CVEs stand in upstream.
// A zip of 11,944 bytes, milliseconds.
func TestR_CRAN_025_TheAdvisoriesNameThePackageAsWrittenInRsOrder(t *testing.T) {
	f := &Format{}
	if f.Ecosystem() != "CRAN" {
		t.Errorf("Ecosystem = %q", f.Ecosystem())
	}
	for _, in := range []string{"readxl", "Matrix", "data.table", "R6"} {
		if got, ok := f.AdvisoryName(in); !ok || got != in {
			t.Errorf("AdvisoryName(%q) = %q, %v; want it as written", in, got, ok)
		}
	}
	for _, in := range []string{"", "a", "1abc", "read-xl", "readxl.", "read xl"} {
		if got, ok := f.AdvisoryName(in); ok {
			t.Errorf("AdvisoryName(%q) = %q, want refused", in, got)
		}
	}
	for _, in := range []string{"1.0", "1.0-1", "0.1-3", "1.2.2-2", "4.9.2.1"} {
		if got, ok := f.AdvisoryVersion(in); !ok || got != in {
			t.Errorf("AdvisoryVersion(%q) = %q, %v; want it as written", in, got, ok)
		}
	}
	for _, in := range []string{"", "1", "1.0a", "v1.0", " 1.0", "1..0"} {
		if got, ok := f.AdvisoryVersion(in); ok {
			t.Errorf("AdvisoryVersion(%q) = %q, want refused", in, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.0-1", "1.0.1", 0}, {"1.2.2-2", "1.2.2.1", 1}, {"0.1-9", "0.1.10", -1}, {"4.9.2.1", "4.9.3", -1}, {"1.0", "1.0.0", 0}} {
		if got, err := f.CompareVersions(c.a, c.b); err != nil || got != c.want {
			t.Errorf("CompareVersions(%s, %s) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}

	recs := osvRecords(t)
	if len(recs) != 14 {
		t.Fatalf("%d records, want 14", len(recs))
	}
	for id, rec := range recs {
		if len(rec.Advisory.Affected) != 1 || rec.Unevaluable != 0 || len(rec.Upstream) == 0 {
			t.Errorf("%s: affected %d, unevaluable %d, upstream %v; want one entry, all evaluable, its CVEs upstream", id,
				len(rec.Advisory.Affected), rec.Unevaluable, rec.Upstream)
			continue
		}
		e := match.Prepare(f, rec.Advisory.Affected[0])
		for _, v := range rec.Advisory.Affected[0].Versions {
			if !e.Affects(v).Affected {
				t.Errorf("%s: the listed version %s is not affected", id, v)
			}
		}
	}
	for _, c := range []struct {
		id, name, version string
		want              bool
	}{
		{"RSEC-2023-0", "readxl", "1.0.0", true},
		{"RSEC-2023-0", "readxl", "1.1.0", false},
		{"RSEC-2023-0", "readxl", "1.0.9.9000", true},
		{"RSEC-2023-4", "igraph", "1.2.2.1", true},
		{"RSEC-2023-4", "igraph", "1.2.2.2", false},
		{"RSEC-2023-4", "igraph", "0.7.0", false},
		{"RSEC-2026-1", "png", "0.1.8", true},
		{"RSEC-2026-1", "png", "0.1-9", false},
		{"RSEC-2026-1", "png", "0.1.10", false},
		{"RSEC-2026-0", "widgetframe", "9.9", true},
		{"RSEC-2023-3", "jsonlite", "1.0", true},
		{"RSEC-2023-3", "jsonlite", "0.9.11", false},
	} {
		rec := recs[c.id]
		if rec == nil || rec.Advisory.Affected[0].Name != c.name {
			t.Errorf("%s does not name %s", c.id, c.name)
			continue
		}
		if got := match.Affects(f, rec.Advisory.Affected[0], c.version).Affected; got != c.want {
			t.Errorf("%s %s %s: affected = %v, want %v", c.id, c.name, c.version, got, c.want)
		}
	}
	if e := (advisory.Affected{Versions: []string{"1.0-1"}}); !match.Affects(f, e, "1.0.1").Affected || match.Affects(f, e, "1.0.2").Affected {
		t.Error("a list that names 1.0-1 affects 1.0.1 and not 1.0.2")
	}
}
