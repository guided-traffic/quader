package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/mirror/discover"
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
		if row, ok := remoteRow(c.root, repodata.PackageRow{Name: "a", Location: c.location, ChecksumType: "sha256", Checksum: strings.Repeat("ab", 32)}); ok != c.ok {
			t.Errorf("a path %s: row %t (%d bytes), want %t", c.name, ok, len(row.Path), c.ok)
		}
	}
}
