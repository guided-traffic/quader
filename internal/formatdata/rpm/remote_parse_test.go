package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// TestR_RPM_016_ThePrimaryIsReadInTheFormTheRemoteHas: a root's primary is read, and its zchunk form where repomd.xml names that alone or
// the remote has that alone, as an offline one whose clients are dnf5; a primary that is there and refused is not passed over for it.
// Unit, microseconds, bytes.
func TestR_RPM_016_ThePrimaryIsReadInTheFormTheRemoteHas(t *testing.T) {
	offline := errs.E(errs.NotFound, errs.CodeNotCachedOffline, "The remote is offline.")
	refused := errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "It sends its clients elsewhere.")
	named := func(types ...string) *repodata.UpstreamRepoMD {
		md := &repodata.UpstreamRepoMD{}
		for _, typ := range types {
			sum := sha256.Sum256([]byte(typ))
			md.Data = append(md.Data, repodata.UpstreamData{Type: typ, ChecksumType: "sha256", Checksum: hex.EncodeToString(sum[:]), Location: "repodata/" + typ})
		}
		return md
	}
	for label, c := range map[string]struct {
		md     *repodata.UpstreamRepoMD
		has    string           // the files the remote has
		errs   map[string]error // what the read of a file answers in place of it
		want   string
		refuse string
	}{
		"both forms":               {md: named("primary_zck", "primary"), has: "primary primary_zck", want: "primary"},
		"the zchunk form alone":    {md: named("primary_zck", "primary_db"), has: "primary_zck", want: "primary_zck"},
		"the other one not stored": {md: named("primary", "primary_zck"), has: "primary_zck", errs: map[string]error{"primary": offline}, want: "primary_zck"},
		"the other one is a 404":   {md: named("primary", "primary_zck"), has: "primary_zck", want: "primary_zck"},
		"the other one refused":    {md: named("primary", "primary_zck"), has: "primary_zck", errs: map[string]error{"primary": refused}, refuse: "elsewhere"},
		"neither there":            {md: named("primary", "primary_zck"), refuse: "has no os/repodata/primary,"},
		"neither named":            {md: named("primary_db"), has: "primary_db", refuse: "names no primary"},
	} {
		read := func(_ context.Context, _ discover.Upstream, path string, _ int64) ([]byte, bool, error) {
			typ := strings.TrimPrefix(path, "os/repodata/")
			if err := c.errs[typ]; err != nil {
				return nil, false, err
			}
			for _, h := range strings.Fields(c.has) {
				if h == typ {
					return []byte(typ), true, nil
				}
			}
			return nil, false, nil
		}
		d, body, err := readPrimary(t.Context(), nil, read, "os", c.md)
		if c.refuse == "" && (err != nil || d.Type != c.want || string(body) != c.want) {
			t.Errorf("%s: %s, %q, %v; want %s", label, d.Type, body, err, c.want)
		}
		if c.refuse != "" && (err == nil || !strings.Contains(err.Error(), c.refuse)) {
			t.Errorf("%s: %q, %v; want %q", label, body, err, c.refuse)
		}
	}
}

// TestR_RPM_016_APackagePastTheBoundsOfAPathHasNoRow: a row's path is the root and the location. One past what a path of an RPM repository
// may have, which no request can name and rpm_remote_packages does not hold, is left out alone. Unit, microseconds, one KB.
func TestR_RPM_016_APackagePastTheBoundsOfAPathHasNoRow(t *testing.T) {
	for _, c := range []struct {
		name, root, location string
		ok                   bool
	}{
		{"of 1,024 bytes", "el10/x86_64", strings.Repeat("a", 1024-len("el10/x86_64/.rpm")) + ".rpm", true},
		{"of 1,025 bytes", "el10/x86_64", strings.Repeat("a", 1025-len("el10/x86_64/.rpm")) + ".rpm", false},
		{"in 16 directories", "el10/x86_64", strings.Repeat("d/", 14) + "a.rpm", true},
		{"in 17 directories", "el10/x86_64", strings.Repeat("d/", 15) + "a.rpm", false},
	} {
		if row, err := remoteRow(c.root, repodata.PackageRow{Name: "a", Location: c.location, ChecksumType: "sha256", Checksum: strings.Repeat("ab", 32)}); (err == nil) != c.ok {
			t.Errorf("a path %s: %d bytes, %v; want a row %t", c.name, len(row.Path), err, c.ok)
		}
	}
}

// writeSees is a database whose transaction calls seen and runs nothing.
type writeSees struct {
	meta.Runner
	seen func()
}

func (w writeSees) InTx(context.Context, func(meta.Tx) error) error { w.seen(); return nil }

// TestR_ARCH_005_APrimaryIsGivenBackBeforeItsRowsAreWritten: the primary a run was handed stays charged while it is parsed, and is given
// back before its rows are written. Unit, microseconds, a primary of 100 bytes.
func TestR_ARCH_005_APrimaryIsGivenBackBeforeItsRowsAreWritten(t *testing.T) {
	doc := []byte(`<?xml version="1.0"?><metadata xmlns="http://linux.duke.edu/metadata/common" packages="0"></metadata>`)
	sum := sha256.Sum256(doc)
	repomd := `<?xml version="1.0"?><repomd xmlns="http://linux.duke.edu/metadata/repo"><revision>1</revision><data type="primary"><checksum type="sha256">` +
		hex.EncodeToString(sum[:]) + `</checksum><location href="repodata/primary.xml"/></data></repomd>`
	var l formattest.WorkLedger
	writes := 0
	s := &Store{o: Options{DB: writeSees{seen: func() {
		if writes++; l.Held != 0 {
			t.Errorf("%d bytes of the primary held while its rows are written", l.Held)
		}
	}}}}
	read := func(ctx context.Context, _ discover.Upstream, _ string, _ int64) ([]byte, bool, error) {
		return doc, true, workmem.Take(ctx, func(ctx context.Context) error { return workmem.Hold(ctx, int64(len(doc))) })
	}
	_, size, err := s.parsePrimary(workmem.WithLast(l.In(t.Context())), nil, read, 7, q.RpmRemoteUnparsedRow{Repomd: []byte(repomd), RepomdSha256: sum[:]})
	if err != nil || writes != 1 || size != int64(len(doc)) || l.Charged != size {
		t.Errorf("%v, %d writes, a primary of %d bytes, %d charged", err, writes, size, l.Charged)
	}
}

// TestR_RPM_016_APackageWithoutARowIsCounted: a package whose checksum is of a type a remote holds no file to, and one whose path no request
// can name, are left out alone and counted, and the first one's fault names it. Unit, microseconds, a primary of 2 KB.
func TestR_RPM_016_APackageWithoutARowIsCounted(t *testing.T) {
	entry := func(name, typ, sum, href string) string {
		return `<package type="rpm"><name>` + name + `</name><arch>noarch</arch><version epoch="0" ver="1.0" rel="1"/><checksum type="` + typ + `" pkgid="YES">` +
			sum + `</checksum><summary>s</summary><size package="1" installed="1" archive="1"/><location href="` + href + `"/><format/></package>`
	}
	hexOf := func(n int) string { return strings.Repeat("ab", n) }
	good := entry("kept", "sha256", hexOf(32), "kept.rpm")
	for _, c := range []struct{ name, other, fault string }{
		{"SHA-384", entry("other", "sha384", hexOf(48), "other.rpm"), "other in os: its checksum is of the type sha384, which a remote cannot hold a file to"},
		{"SHA-224", entry("other", "sha224", hexOf(28), "other.rpm"), "other in os: its checksum is of the type sha224, which a remote cannot hold a file to"},
		{"a deep path", entry("other", "sha256", hexOf(32), strings.Repeat("d/", 16)+"other.rpm"), "other in os: its path is longer than 1024 bytes or lies in more than 16 directories"},
	} {
		doc := `<?xml version="1.0"?><metadata xmlns="http://linux.duke.edu/metadata/common" xmlns:rpm="http://linux.duke.edu/metadata/rpm" packages="2">` + c.other + good + `</metadata>`
		got, unread, err := primaryRows(strings.NewReader(doc), "os")
		if err != nil || len(got) != 1 || got[0].Name != "kept" {
			t.Fatalf("%s: rows %+v, %v; want the row of the other package alone", c.name, got, err)
		}
		if unread.Count != 1 || unread.First.Error() != c.fault || !slices.Equal(unread.Names(), []string{"other"}) {
			t.Errorf("%s: %d left out, named %q, the first for %v; want other alone: %s", c.name, unread.Count, unread.Names(), unread.First, c.fault)
		}
	}
}

// brokenList is a primary of 2,000 packages that does not read at its end: a reader that goes on to it says so.
func brokenList(key string) string {
	files := memberFiles{}
	onePackage(files, key)
	head, tail, _ := strings.Cut(files[key+"/primary.xml"], "<package ")
	entry, _, _ := strings.Cut(tail, "</package>")
	return head + strings.Repeat("<package "+entry+"</package>", 2000) + "<package"
}

// TestR_ARCH_028_ThePrimaryOfARemoteIsReadAsLongAsItsRunLasts: a run that ended while the upstream's list came does not read the list to
// its end.
func TestR_ARCH_028_ThePrimaryOfARemoteIsReadAsLongAsItsRunLasts(t *testing.T) {
	body := []byte(brokenList("a"))
	sum := sha256.Sum256(body)
	repomd := `<repomd xmlns="http://linux.duke.edu/metadata/repo"><data type="primary"><checksum type="sha256">` + hex.EncodeToString(sum[:]) +
		`</checksum><location href="repodata/primary.xml"/></data></repomd>`
	for _, ends := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		_, _, err := (&Store{}).parsePrimary(ctx, nil, func(context.Context, discover.Upstream, string, int64) ([]byte, bool, error) {
			if ends {
				cancel()
			}
			return body, true, nil
		}, 1, q.RpmRemoteUnparsedRow{Repomd: []byte(repomd)})
		cancel()
		if err == nil || errors.Is(err, context.Canceled) != ends {
			t.Errorf("a run that ends %v: %v", ends, err)
		}
	}
}

// TestR_RPM_018_AnAnswerWithoutATimeRecordsNoAbsentRoot: a record is as old as the upstream's answer, and an answer of no known time leaves
// none (Q-REPO-206350). Unit, microseconds, no data.
func TestR_RPM_018_AnAnswerWithoutATimeRecordsNoAbsentRoot(t *testing.T) {
	n := 0
	s := &Store{o: Options{DB: writeSees{seen: func() { n++ }}}}
	for _, c := range []struct {
		asked time.Time
		want  int
	}{{time.Time{}, 0}, {time.Now(), 1}} {
		n = 0
		if err := s.MarkRemoteRootAbsent(t.Context(), 7, "https://rpm.example.com/", "os", c.asked); err != nil || n != c.want {
			t.Errorf("asked at %s: %v, %d transactions, want %d", c.asked, err, n, c.want)
		}
	}
}
