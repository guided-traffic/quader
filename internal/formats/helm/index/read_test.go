package index

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// upstreamFixture is an upstream's index of two charts: what Quader serves of it, and six versions it leaves out.
const upstreamFixture = `apiVersion: v1
generated: "2026-12-01T10:00:00Z"
serverInfo: {contextPath: /charts}
entries:
  nginx:
  - {apiVersion: v2, name: nginx, version: 1.2.0, urls: [nginx-1.2.0.tgz], created: "2026-11-30T09:00:00.5Z",
     digest: ` + digestA + `, description: Web server, futureField: kept out}
  - {name: nginx, version: v1.1, urls: ["https://cdn.example.test/nginx-1.1.0.tgz", mirror.tgz], created: yesterday}
  - {name: nginx, version: 1.1.0, urls: [again.tgz]}
  - {name: nginx, version: 1.0.0, urls: []}
  - {name: nginx, version: 0.9.0, urls: [n.tgz], digest: not-hex}
  - {name: nginx, version: "1.0.0.0", urls: [n.tgz]}
  - {name: nginx, version: 0.8.0, urls: ["ftp://charts.example.test/n.tgz"]}
  redis:
  - {apiVersion: v2, name: other, version: 1.0.0, urls: [r.tgz]}
`

var testBase, _ = url.Parse("https://charts.example.test/repo/")

const digestA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// TestR_HELM_013_AnUpstreamIndexIsReadAsHelmReadsIt: the versions Helm's loader keeps and Quader can serve are read with their first
// URL resolved against the repository's, digest and creation time; a field Helm does not know is skipped; a version Helm skips, one
// without a URL, one with a malformed digest or a URL that is not http or https, a second spelling of a version and an entry under
// another chart's key are left out and counted. Unit, a text of 1 KB.
func TestR_HELM_013_AnUpstreamIndexIsReadAsHelmReadsIt(t *testing.T) {
	up, err := Read([]byte(upstreamFixture), testBase, nil)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if up.Skipped != 6 {
		t.Errorf("Skipped = %d, want 6", up.Skipped)
	}
	if len(up.Entries) != 2 {
		t.Fatalf("Entries = %+v, want two", up.Entries)
	}
	a, b := up.Entries[0], up.Entries[1]
	if a.Chart.Name != "nginx" || a.Version != "1.2.0" || a.URL != "https://charts.example.test/repo/nginx-1.2.0.tgz" || !a.HasDigest ||
		fmt.Sprintf("%x", a.SHA256) != digestA || a.Chart.Description != "Web server" ||
		!a.Created.Equal(time.Date(2026, 11, 30, 9, 0, 0, 5e8, time.UTC)) {
		t.Errorf("first entry = %+v", a)
	}
	if b.Chart.Version != "v1.1" || b.Version != "1.1.0" || b.URL != "https://cdn.example.test/nginx-1.1.0.tgz" || b.HasDigest ||
		!b.Created.IsZero() || b.Chart.APIVersion != "v1" {
		t.Errorf("second entry = %+v, want v1.1 as written, its first URL, no digest, no time and chart API v1", b)
	}
}

// TestR_HELM_013_AJSONIndexIsRead: an index written as JSON reads as the same YAML. Unit, a text of 150 bytes.
func TestR_HELM_013_AJSONIndexIsRead(t *testing.T) {
	up, err := Read([]byte(`{"apiVersion":"v1","entries":{"a":[{"apiVersion":"v2","name":"a","version":"0.1.0","urls":["a-0.1.0.tgz"]}]}}`), testBase, nil)
	if err != nil || len(up.Entries) != 1 || up.Entries[0].Version != "0.1.0" {
		t.Fatalf("Read(JSON) = %+v, %v", up, err)
	}
}

// TestR_HELM_013_AnIndexOutsideTheBoundsIsRefusedWhole: no YAML, no apiVersion, entries that are no map, an alias bomb, more than
// 100,000 versions refuse the whole index. Unit; texts of bytes, one of 500 KB (100,001 empty versions, the count is the point).
func TestR_HELM_013_AnIndexOutsideTheBoundsIsRefusedWhole(t *testing.T) {
	var bomb strings.Builder
	bomb.WriteString("apiVersion: v1\nl0: &l0 {k: v}\n")
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&bomb, "l%d: &l%d {<<: [%s]}\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d,", i-1), 10), ","))
	}
	bomb.WriteString("entries: {a: [{<<: *l6, name: a}]}\n")
	for name, doc := range map[string][]byte{
		"no YAML":         []byte("apiVersion: [v1\n"),
		"empty":           nil,
		"no apiVersion":   []byte("entries: {}\n"),
		"entries no map":  []byte("apiVersion: v1\nentries: [a]\n"),
		"alias bomb":      []byte(bomb.String()),
		"100,001 entries": []byte("apiVersion: v1\nentries:\n  a:\n" + strings.Repeat("  - {}\n", MaxUpstreamVersions+1)),
	} {
		up, err := Read(doc, testBase, nil)
		if !errors.Is(err, ErrUpstream) {
			t.Errorf("%s: Read = %+v, %v, want ErrUpstream", name, up, err)
		}
		// R-CUR-034: the bound is Quader's, which a remote's fill marks; the other refusals are the upstream's document.
		var b *BoundError
		want := map[string]BoundError{
			"100,001 entries": {Key: errs.BoundHelmIndexVersions, Limit: MaxUpstreamVersions, Value: MaxUpstreamVersions + 1},
		}[name]
		if bounded := errors.As(err, &b); bounded != (want.Key != errs.BoundKey{}) || bounded && (b.Key != want.Key || b.Limit != want.Limit || b.Value != want.Value) {
			t.Errorf("%s: the bound %+v (%t), want %+v", name, b, bounded, want)
		}
	}
	if up, err := Read([]byte("apiVersion: v1\nentries:\n  a:\n"+strings.Repeat("  - {}\n", 1000)), testBase, nil); err != nil || up.Skipped != 1000 {
		t.Errorf("1,000 invalid versions: %+v, %v, want them skipped", up, err)
	}
}

// chartsOf is an index as Helm writes it: n charts of two versions each, then `generated`.
func chartsOf(n int) string {
	var b strings.Builder
	b.WriteString("apiVersion: v1\nentries:\n")
	for i := range n {
		fmt.Fprintf(&b, "  c%03d:\n", i)
		for _, v := range []string{"1.1.0", "1.0.0"} {
			fmt.Fprintf(&b, "  - apiVersion: v2\n    description: |-\n      Chart %d\n\n      entries:\n    name: c%03d\n    urls:\n    - c%03d-%s.tgz\n    version: %s\n",
				i, i, i, v, v)
		}
	}
	b.WriteString("generated: \"2026-12-01T10:00:00Z\"\n")
	return b.String()
}

// TestR_HELM_013_ALargeIndexIsReadChartByChart: an index in Helm's form that is larger than what is parsed at once is read whole, a batch
// of charts at a time, and the guard is asked for one batch's tree, not for the document's; one in another form (JSON, a chart larger than
// the bound) is refused for the bound, and one larger than an index may be for that; the guard's refusal comes back as it is. Unit: the
// bounds are lowered to 16 KB, 2 KB and 500 bytes, the texts have 3 to 20 KB.
func TestR_HELM_013_ALargeIndexIsReadChartByChart(t *testing.T) {
	bound := bounds{whole: 16 << 10, parsed: 2 << 10, batch: 500}
	doc := chartsOf(40)
	var most, open int64
	charge := func(n int64) (func(), error) {
		most, open = max(most, n), open+1
		return func() { open-- }, nil
	}
	up, err := bound.read([]byte(doc), testBase, charge)
	if err != nil || len(up.Entries) != 80 || up.Skipped != 0 {
		t.Fatalf("read(%d bytes) = %+v, %v, want 80 entries", len(doc), up, err)
	}
	if most == 0 || most > int64(parseCostFactor*2*bound.batch) || open != 0 {
		t.Errorf("the guard was asked for %d bytes at most, %d left open, want a batch's tree of about %d and none", most, open, parseCostFactor*bound.batch)
	}
	busy := errors.New("no room")
	if _, err := bound.read([]byte(doc), testBase, func(int64) (func(), error) { return nil, busy }); !errors.Is(err, busy) || errors.Is(err, ErrUpstream) {
		t.Errorf("read without room = %v, want the guard's refusal, not one of the index", err)
	}
	limits := map[string]int64{"larger than all": int64(bound.whole), "JSON": int64(bound.parsed), "one large chart": int64(bound.parsed)}
	for name, other := range map[string]string{
		"larger than all": chartsOf(100),
		"JSON":            `{"apiVersion":"v1","entries":{"a":[` + strings.Repeat(`{"version":"1"},`, 200) + `{}]}}`,
		"one large chart": "apiVersion: v1\nentries:\n  a:\n" + strings.Repeat("  - version: 1.0.0\n", 200),
	} {
		_, err := bound.read([]byte(other), testBase, nil)
		var b *BoundError
		if !errors.As(err, &b) || b.Key != errs.BoundHelmIndexBytes || b.Limit != limits[name] || b.Value != int64(len(other)) {
			t.Errorf("%s of %d bytes = %v, want the bound of %d", name, len(other), err, limits[name])
		}
	}
}

// piecesSeeds are indexes a cut could read otherwise than the whole: texts that look like a chart's line, anchors across charts, members
// that come twice, other indentations and ends of line.
var piecesSeeds = []string{
	upstreamFixture,
	chartsOf(3),
	"apiVersion: v1\nentries:\n    a:\n        - {name: a, version: 1.0.0, urls: [a.tgz]}\n    b:\n        - {name: b, version: 1.0.0, urls: [b.tgz]}",
	strings.ReplaceAll(chartsOf(2), "\n", "\r\n"),
	"apiVersion: v1\nentries:\n  a: &x\n  - {name: a, version: 1.0.0, urls: [a.tgz]}\n  b: *x\n",
	"apiVersion: v1\nentries:\n  a:\n  - {name: a, version: 1.0.0, urls: [a.tgz], description: \"x\n  b: y\n  c: z\"}\n  d:\n  - {name: d, version: 1.0.0, urls: [d.tgz]}\n",
	"apiVersion: v1\nentries:\n  a:\n  - {name: a, version: 1.0.0, urls: [a.tgz]}\nentries:\n  b:\n  - {name: b, version: 1.0.0, urls: [b.tgz]}\n",
	"apiVersion: v1\nx: \"\nentries:\n  a: 1\n\"\nentries:\n  b:\n  - {name: b, version: 1.0.0, urls: [b.tgz]}\n",
	"entries:\n  a:\n  - {name: a, version: 1.0.0, urls: [a.tgz]}\n  a:\n  - {name: a, version: 1.0.0, urls: [b.tgz]}\n  - {name: a, version: 1.1.0, urls: [b.tgz]}\napiVersion: v1\n",
	"apiVersion: v1\nentries:\n  a:\n  # none\n  b: null\n\n  <<: {c: [{name: c, version: 1.0.0, urls: [c.tgz]}]}\n",
	"apiVersion: v1\nentries:\n",
	"apiVersion: v1\nentries:\n  a: [\n  b: 1]\n",
	"entries:\n  a: []\n",
}

// FuzzR_HELM_013_PiecesReadAsTheWhole: an index read a chart at a time gives what the read of the whole document gives, the same entries
// and the same refusal, whatever its text. Unit; the seeds are 13 texts of up to 1 KB.
func FuzzR_HELM_013_PiecesReadAsTheWhole(f *testing.F) {
	for _, s := range piecesSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		if len(doc) > 8<<10 {
			return
		}
		cutUp, cutErr := bounds{whole: MaxUpstreamBytes, parsed: MaxParsedBytes, batch: 1}.read(doc, testBase, nil)
		whole, err := readWhole(doc, testBase)
		if (cutErr == nil) != (err == nil) {
			t.Fatalf("by charts: %v; whole: %v", cutErr, err)
		}
		if err != nil {
			return
		}
		order := func(a, b UpstreamEntry) int { return strings.Compare(a.Chart.Name, b.Chart.Name) }
		slices.SortStableFunc(cutUp.Entries, order)
		slices.SortStableFunc(whole.Entries, order)
		if !reflect.DeepEqual(cutUp, whole) {
			t.Fatalf("by charts: %+v\nwhole:     %+v", cutUp, whole)
		}
	})
}
