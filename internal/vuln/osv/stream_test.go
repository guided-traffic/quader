package osv_test

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/guided-traffic/quader/internal/vuln/advisory"
	"github.com/guided-traffic/quader/internal/vuln/match"
	"github.com/guided-traffic/quader/internal/vuln/osv"
)

const streamLimit = 8 << 20

// repeated is n comma-separated elements written by the format of one, which takes the element's number.
func repeated(n int, one string) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, one, i)
	}
	return b.String()
}

// affectedEntry is an entry of ecosystem that is affected below 2.0.
func affectedEntry(ecosystem, name, more string) string {
	return `{"package":{"ecosystem":"` + ecosystem + `","name":"` + name + `"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"2.0"}]}]` + more + `}`
}

// R-VULN-004, R-VULN-006: what is read as a stream is the record Decode gives, member by member: only the length of what was decoded
// differs, and a record that fails a rule fails it either way.
func TestR_VULN_004_AStreamedRecordIsTheRecordDecodeGives(t *testing.T) {
	for name, tt := range map[string]struct {
		body      string
		ecosystem string
		ad        match.Adapter
	}{
		"every member": {body: `{` + base + `, "schema_version":"1.7.3","published":"2026-09-01T00:00:00Z","withdrawn":null,"related":["CVE-1"],
			"aliases":["CVE-2026-0002","CVE-2026-0001","not valid!"],"upstream":["CVE-2026-0009"],"summary":"a \"title\" \u00e9 \ud83d\ude00","details":"text\n",
			"severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"}],"credits":[{"name":"x","contact":[[]]}],
			"references":[{"type":"WEB","url":"https://example.invalid/a"},{"type":"WEB","url":"ftp://example.invalid/b"}],
			"affected":[` + affectedEntry("npm", "One", `,"versions":["1.0","1.0","1.1"],"database_specific":{"a":[1,2.5e3,true,null]}`) + `,` +
			affectedEntry("PyPI", "two", `,"versions":["1.0"]`) + `,` + affectedEntry("npm", "not a name", "") + `,{"package":{"ecosystem":"npm","name":"all"},"versions":[]}],
			"database_specific":{"severity":"HIGH","cwe_ids":["CWE-79","x"],"padding":{"a":{"b":[{}]}}}}`},
		"no entry":          {body: `{` + base + `}`},
		"withdrawn":         {body: `{` + base + `,"withdrawn":"2026-10-02T00:00:00Z","affected":[]}`},
		"names of releases": {body: `{` + base + `,"affected":[` + affectedEntry("Debian:1", "foo", "") + `,` + affectedEntry("Debian:9", "foo", "") + `]}`, ecosystem: "Debian", ad: releaseAdapter{}},
		"lists of binaries": {
			body: `{` + base + `,"affected":[{"ecosystem_specific":{"binaries":["foo=1.2","bar=2"]},"package":{"name":"src","ecosystem":"Debian:1"},"ranges":[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"9"}]}]}]}`, ecosystem: "Debian", ad: binariesAdapter{},
		},
		"a wrong identifier":        {body: `{"id":"not valid!","modified":"2026-10-01T00:00:00Z"}`},
		"no modified":               {body: `{"id":"GHSA-aaaa-aaaa-0001"}`},
		"a member of another type":  {body: `{` + base + `,"summary":7}`},
		"a list of another type":    {body: `{` + base + `,"aliases":{"a":1}}`},
		"an ecosystem of no string": {body: `{` + base + `,"affected":[{"package":{"ecosystem":7,"name":"x"}}]}`},
		"an event of two keys":      {body: `{` + base + `,"affected":[{"package":{"ecosystem":"npm","name":"x"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0","fixed":"1"}]}]}]}`},
		"too many aliases":          {body: `{` + base + `,"aliases":[` + repeated(osv.MaxAliases+1, `"CVE-2026-%04d"`) + `]}`},
		"an array":                  {body: `[]`},
		"cut short":                 {body: `{` + base + `,"affected":[{"package"`},
		"data after the record":     {body: `{` + base + `} {}`},
		"nothing":                   {body: ``},
	} {
		t.Run(name, func(t *testing.T) {
			if tt.ad == nil {
				tt.ecosystem, tt.ad = "npm", numericAdapter{}
			}
			want, wantErr := osv.Decode([]byte(tt.body), tt.ecosystem, tt.ad)
			got, err := osv.DecodeStream(iotest.OneByteReader(strings.NewReader(tt.body)), tt.ecosystem, tt.ad, streamLimit)
			if errors.Is(err, osv.ErrRejected) != errors.Is(wantErr, osv.ErrRejected) || (err == nil) != (wantErr == nil) {
				t.Fatalf("read as a stream %v, whole %v", err, wantErr)
			}
			if err != nil {
				return
			}
			got.Size, want.Size = 0, 0
			if !reflect.DeepEqual(got, want) {
				t.Errorf("read as a stream\n%+v\nwhole\n%+v", got, want)
			}
		})
	}
}

// R-VULN-004: a record above its limit is applied with its names and ranges, whatever makes it long, and its long text is cut as in any
// record.
func TestR_VULN_004_ALongRecordKeepsItsNamesAndRanges(t *testing.T) {
	const limit, size = 16 << 10, 256 << 10
	entry := affectedEntry("npm", "widget", "")
	for name, body := range map[string]string{
		"a text":                      `{` + base + `,"details":"` + strings.Repeat(`x\"`, size/3) + `","affected":[` + entry + `]}`,
		"references":                  `{` + base + `,"references":[` + repeated(size/60, `{"type":"WEB","url":"https://example.invalid/%030d"}`) + `],"affected":[` + entry + `]}`,
		"a member that is not read":   `{` + base + `,"database_specific":{"x":["` + strings.Repeat("y", size) + `"]},"affected":[` + entry + `]}`,
		"white space":                 `{` + base + `,` + strings.Repeat(" \n", size/2) + `"affected":[` + entry + `]}`,
		"entries of other ecosystems": `{` + base + `,"affected":[` + repeated(size/90, `{"package":{"ecosystem":"PyPI","name":"other"},"versions":["%030d"]}`) + `,` + entry + `]}`,
	} {
		t.Run(name, func(t *testing.T) {
			rec, err := osv.DecodeStream(strings.NewReader(body), "npm", numericAdapter{}, limit)
			if err != nil {
				t.Fatal(err)
			}
			a := rec.Advisory
			if len(a.Affected) != 1 || a.Affected[0].Name != "widget" || len(a.Affected[0].Ranges) != 1 || a.Affected[0].Fixed[0] != "2.0" {
				t.Errorf("affected %+v", a.Affected)
			}
			if rec.LeftOut != 0 || rec.Size > 256<<10 || len(a.Details) > osv.MaxDetails {
				t.Errorf("%d versions left out, %d bytes kept, %d of details", rec.LeftOut, rec.Size, len(a.Details))
			}
		})
	}
}

// R-VULN-004: the listed versions are kept up to the limit and counted beyond it, and what follows them in the record is still read; an
// entry that lists versions keeps at least one of them, so it is never taken for one of every version. The digest of such a
// record changes with the limit, so that a raised limit writes it again.
func TestR_VULN_004_ListedVersionsBeyondTheLimitAreLeftOutAndCounted(t *testing.T) {
	const n, limit = 5_000, 16 << 10
	listed := `{` + base + `,"affected":[{"package":{"ecosystem":"npm","name":"first"},"versions":[` + repeated(n, `"1.%d"`) + `]},` +
		`{"package":{"ecosystem":"npm","name":"second"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"}]}],"versions":["3.1","3.2.1.1.1.1.1.1.1"]},` + affectedEntry("npm", "third", "") + `]}`
	decode := func(limit int64) *osv.Record {
		t.Helper()
		rec, err := osv.DecodeStream(strings.NewReader(listed), "npm", numericAdapter{}, limit)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	rec := decode(limit)
	a := rec.Advisory.Affected
	if len(a) != 3 || a[1].Name != "second" || a[2].Name != "third" || len(a[2].Ranges) != 1 {
		t.Fatalf("%d entries", len(a))
	}
	if kept := len(a[0].Versions); kept < 1_500 || kept+rec.LeftOut != n+1 || rec.Size > 2*limit {
		t.Errorf("%d versions kept, %d left out, %d bytes", kept, rec.LeftOut, rec.Size)
	}
	if len(a[1].Versions) != 1 || a[1].EveryVersion {
		t.Errorf("the second entry: %+v", a[1])
	}
	whole := decode(streamLimit)
	plain, err := osv.Decode([]byte(listed), "npm", numericAdapter{})
	if err != nil {
		t.Fatal(err)
	}
	if whole.LeftOut != 0 || len(whole.Advisory.Affected[0].Versions) != n || whole.SHA256 != plain.SHA256 {
		t.Errorf("under a limit that holds them: %d left out", whole.LeftOut)
	}
	if rec.SHA256 == plain.SHA256 || rec.SHA256 == decode(limit+4096).SHA256 {
		t.Error("the digest does not tell what is kept")
	}
}

// R-VULN-004: names and ranges are never cut: a record that holds more of them than its bound is rejected, and so is one that crosses
// a bound of the reader; an error of the source is not a rejection.
func TestR_VULN_004_WhatAStreamedRecordIsRejectedFor(t *testing.T) {
	many := `{` + base + `,"affected":[` + repeated(25, `{"package":{"ecosystem":"npm","name":"p%0100000d"},"versions":["1.0"]}`) + `]}`
	deep := `{` + base + `,"x":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}`
	for name, r := range map[string]io.Reader{
		"names":    strings.NewReader(many),
		"nesting":  strings.NewReader(deep),
		"a number": strings.NewReader(`{` + base + `,"x":` + strings.Repeat("1", 5000) + `}`),
	} {
		if _, err := osv.DecodeStream(r, "npm", numericAdapter{}, 1<<10); !errors.Is(err, osv.ErrRejected) {
			t.Errorf("%s: %v, want a rejection", name, err)
		}
	}
	broken := errors.New("the connection broke")
	_, err := osv.DecodeStream(io.MultiReader(strings.NewReader(`{`+base), iotest.ErrReader(broken)), "npm", numericAdapter{}, 1<<10)
	if !errors.Is(err, broken) || errors.Is(err, osv.ErrRejected) {
		t.Errorf("an error of the source: %v", err)
	}
}

// R-VULN-009: an entry without versions[] and with the one event introduced 0 is an every-version entry read as a stream too.
func TestR_VULN_009_AnEveryVersionEntryIsOneInAStream(t *testing.T) {
	rec, err := osv.DecodeStream(strings.NewReader(`{`+base+`,"affected":[{"package":{"ecosystem":"npm","name":"x"},"ranges":[{"type":"SEMVER","events":[{"introduced":"0"}]}]}]}`),
		"npm", numericAdapter{}, streamLimit)
	if err != nil || len(rec.Advisory.Affected) != 1 || !rec.Advisory.Affected[0].EveryVersion || rec.Advisory.Kind != advisory.KindVulnerability {
		t.Fatalf("%+v, %v", rec, err)
	}
}
