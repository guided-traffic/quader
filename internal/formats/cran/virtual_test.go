package cran

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
)

// localPart is a local member's part: one entry per name, as the local's index renders it.
func localPart(nameVersions ...string) *vpart {
	x := newIndex(false)
	for i := 0; i+1 < len(nameVersions); i += 2 {
		x.names = append(x.names, nameVersions[i])
		x.records = append(x.records, dcf.Record{Fields: []dcf.Field{{Name: "Package", Value: nameVersions[i]}, {Name: "Version", Value: nameVersions[i+1]}}})
	}
	return partOf(x, false)
}

// entriesOf reads the plain form of an index as "<name> <version> [<Path>]" lines.
func entriesOf(t *testing.T, x *index) []string {
	t.Helper()
	b, err := x.plain()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range readRecords(t, b) {
		line := r.Value("Package") + " " + r.Value("Version")
		if p, ok := r.Get("Path"); ok {
			line += " " + p
		}
		out = append(out, line)
	}
	return out
}

// TestR_CRAN_020_TheMergeTakesEachNameFromOneMember: the merge of a virtual repository's members over fakes (R-CRAN-020, Q-CRAN-27,
// Q-CRAN-81). Four members in the resolution order: a local; a remote whose upstream lists a name a second time below a Path, a name the
// local holds too and a name the local claims without holding it; a remote that failed and brings no part; a remote the caller may not
// fill, whose part is what it stores. Each name comes whole from the first member that lists it and is not kept away: the local's
// acmehello over the remote's newer one, the remote's two entries of acmeboot with their Path, the claimed name from no remote, the
// restricted remote's stored version of acmetool and not its upstream's newer one. A caller whose read hides a name in its member loses
// it and is not given a later member's. archive.rds takes each name's archived files from the member the index takes it from, and a name
// only archived from the first member that lists it. Milliseconds; a few hundred bytes.
func TestR_CRAN_020_TheMergeTakesEachNameFromOneMember(t *testing.T) {
	ctx := context.Background()
	local := localPart("acmehello", "1.0.0")
	upstream := strings.Join([]string{
		"Package: acmehello\nVersion: 2.0.0\nMD5sum: 0123456789abcdef0123456789abcdef\n",
		"Package: acmeboot\nVersion: 1.3-32\n",
		"Package: acmeboot\nVersion: 1.3-32\nPath: 4.7.0/Recommended\n",
		"Package: acmeclaimed\nVersion: 9.9.9\n",
	}, "\n")
	x, err := readUpstreamIndex(ctx, strings.NewReader(upstream), false, contribDir{kind: dirSource})
	if err != nil {
		t.Fatal(err)
	}
	ix, err := servedIndex(x, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := partOf(ix, false)

	// The restricted remote's upstream lists acmetool 2.0.0 and acmenew; it stores acmetool 1.0.0 alone.
	ux, err := readUpstreamIndex(ctx, strings.NewReader("Package: acmetool\nVersion: 2.0.0\n\nPackage: acmenew\nVersion: 1.0.0\n"), false,
		contribDir{kind: dirSource})
	if err != nil {
		t.Fatal(err)
	}
	sx, err := storedIndex(ux, []*rows.File{heldRow(t, crantest.Source("acmetool", "1.0.0"))}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := entriesOf(t, sx); !slices.Equal(got, []string{"acmetool 1.0.0"}) {
		t.Fatalf("a caller who may not fill the remote sees %q, want what it stores alone", got)
	}
	restricted := partOf(sx, false)

	parts := []*vpart{local, remote, nil, restricted}
	claims := map[string]int{"acmeclaimed": 1} // the local's claim keeps the name from the first remote
	var asked []string
	away := func(i int, name string) bool {
		asked = append(asked, name)
		m, ok := claims[name]
		return ok && m == i
	}
	picks := choose(parts, away)
	got := entriesOf(t, mergedIndex(parts, picks, nil, false))
	want := []string{"acmeboot 1.3-32", "acmeboot 1.3-32 4.7.0/Recommended", "acmehello 1.0.0", "acmetool 1.0.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("the merged index lists %q, want %q", got, want)
	}
	if len(asked) != 4 {
		t.Fatalf("the claims were asked %d times (%q), want once per name and member until one serves it", len(asked), asked)
	}

	// A caller who may not read acmehello in the local does not get the remote's.
	hide := func(i int, name string) bool { return i != 0 || name != "acmehello" }
	got = entriesOf(t, mergedIndex(parts, picks, hide, false))
	if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "acmehello ") }) {
		t.Fatalf("a name hidden in the member it is taken from came from another: %q", got)
	}

	// Every member left out: the empty index, which R reads as a directory without packages (Q-CRAN-10).
	if got := entriesOf(t, mergedIndex([]*vpart{nil, nil}, choose([]*vpart{nil, nil}, away), nil, false)); len(got) != 0 {
		t.Fatalf("no part gives %q", got)
	}

	arch := func(names ...string) varchive {
		out := varchive{}
		for _, n := range names {
			out[n] = []rds.ArchivedFile{{Path: n + "/" + n + "_0.1.tar.gz", Size: 1, Mode: fileMode}}
		}
		return out
	}
	archives := []varchive{arch("acmehello"), arch("acmehello", "acmeboot", "acmeold"), nil, arch("acmeold", "acmegone")}
	claims["acmeold"] = 1
	a := mergedArchive(archives, picks, away, nil)
	var from []string
	for _, p := range a {
		from = append(from, p.Name)
	}
	// acmehello from the local, acmeboot from the remote; acmeold only archived, kept from the first remote by the claim, from the
	// restricted one; acmegone from the restricted one; acmetool's member archives nothing of it.
	if want := []string{"acmeboot", "acmegone", "acmehello", "acmeold"}; !slices.Equal(from, want) {
		t.Fatalf("archive.rds lists %q, want %q", from, want)
	}
}
