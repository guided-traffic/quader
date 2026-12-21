package index

import (
	"errors"
	"fmt"
	"net/url"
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
	up, err := Read([]byte(upstreamFixture), testBase)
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
	up, err := Read([]byte(`{"apiVersion":"v1","entries":{"a":[{"apiVersion":"v2","name":"a","version":"0.1.0","urls":["a-0.1.0.tgz"]}]}}`), testBase)
	if err != nil || len(up.Entries) != 1 || up.Entries[0].Version != "0.1.0" {
		t.Fatalf("Read(JSON) = %+v, %v", up, err)
	}
}

// TestR_HELM_013_AnIndexOutsideTheBoundsIsRefusedWhole: no YAML, no apiVersion, entries that are no map, an alias bomb, more than
// 100,000 versions and more than 32 MiB refuse the whole index. Unit; texts of bytes, one of 500 KB (100,001 empty versions, the count
// is the point) and one zeroed buffer of 32 MiB and one byte, held once.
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
		"32 MiB + 1":      make([]byte, MaxUpstreamBytes+1),
	} {
		up, err := Read(doc, testBase)
		if !errors.Is(err, ErrUpstream) {
			t.Errorf("%s: Read = %+v, %v, want ErrUpstream", name, up, err)
		}
		// R-CUR-034: the two bounds are Quader's, which a remote's fill marks; the other refusals are the upstream's document.
		var b *BoundError
		want := map[string]BoundError{
			"100,001 entries": {Key: errs.BoundHelmIndexVersions, Limit: MaxUpstreamVersions, Value: MaxUpstreamVersions + 1},
			"32 MiB + 1":      {Key: errs.BoundHelmIndexBytes, Limit: MaxUpstreamBytes, Value: MaxUpstreamBytes + 1},
		}[name]
		if bounded := errors.As(err, &b); bounded != (want.Key != errs.BoundKey{}) || bounded && (b.Key != want.Key || b.Limit != want.Limit || b.Value != want.Value) {
			t.Errorf("%s: the bound %+v (%t), want %+v", name, b, bounded, want)
		}
	}
	if up, err := Read([]byte("apiVersion: v1\nentries:\n  a:\n"+strings.Repeat("  - {}\n", 1000)), testBase); err != nil || up.Skipped != 1000 {
		t.Errorf("1,000 invalid versions: %+v, %v, want them skipped", up, err)
	}
}

// TestR_HELM_013_ReadCostIsChargedPerByte: the charge of a parse is its node tree's share of each byte. Unit.
func TestR_HELM_013_ReadCostIsChargedPerByte(t *testing.T) {
	if got := ReadCost(MaxUpstreamBytes); got != 20*MaxUpstreamBytes {
		t.Errorf("ReadCost(32 MiB) = %d", got)
	}
}
