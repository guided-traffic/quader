package cran

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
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
	b, err := x.form(t.Context(), FilePackages)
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
	got := entriesOf(t, mergedIndex(parts, picks, nil, contribDir{kind: dirSource}))
	want := []string{"acmeboot 1.3-32", "acmeboot 1.3-32 4.7.0/Recommended", "acmehello 1.0.0", "acmetool 1.0.0"}
	if !slices.Equal(got, want) {
		t.Fatalf("the merged index lists %q, want %q", got, want)
	}
	if len(asked) != 4 {
		t.Fatalf("the claims were asked %d times (%q), want once per name and member until one serves it", len(asked), asked)
	}

	// A caller who may not read acmehello in the local does not get the remote's.
	hide := func(i int, name string) bool { return i != 0 || name != "acmehello" }
	got = entriesOf(t, mergedIndex(parts, picks, hide, contribDir{kind: dirSource}))
	if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "acmehello ") }) {
		t.Fatalf("a name hidden in the member it is taken from came from another: %q", got)
	}

	// Every member left out: the empty index, which R reads as a directory without packages (Q-CRAN-10).
	if got := entriesOf(t, mergedIndex([]*vpart{nil, nil}, choose([]*vpart{nil, nil}, away), nil, contribDir{kind: dirSource})); len(got) != 0 {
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

// vLocalMember is the local member of check 35's virtual case.
var vLocalMember = formats.RepoRef{ID: 21, Name: qname.Repo{Project: "it", Key: "cran-local"}, Class: formats.Local, Format: ID}

// localPlan plans the virtual repository's local member for every path and keeps no name away from it (R-REPO-019, R-REPO-023).
type localPlan struct{ proceedResolver }

func (localPlan) Plan(context.Context, *formats.Request, formats.Path, formats.PathInfo) (*formats.VirtualPlan, error) {
	return &formats.VirtualPlan{Admitted: true, Members: []formats.PlannedMember{{Member: vLocalMember, Tier: formats.TierLocal}}}, nil
}

func (localPlan) KeepsAway(context.Context, *formats.Request, formats.RepoRef, string) (bool, error) {
	return false, nil
}

// exposedVirtual is check 35's virtual case (R-CRAN-020, R-CRAN-026): the source index of a virtual repository over a local member that
// holds acmeexposed 1.0.2 and 2.0, 2.0 hidden by the endpoint's rule, so the merged index names 1.0.2 as the newest the endpoint admits.
// The core merges no CRAN path (CheckMerge is skipped), so the format's own merge is held to the view here.
func exposedVirtual() *formattest.ExposedVirtual {
	versions := []string{"1.0.2", "2.0"}
	return &formattest.ExposedVirtual{
		Edit: func(o *formattest.HostOptions) {
			o.Resolver = localPlan{}
			o.Members = []repository.Repository{{
				ID: "21", Name: vLocalMember.Name, Class: vLocalMember.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
			}}
		},
		Seed: func(h *formattest.Host) error {
			st := h.FormatData(ID).(*twin)
			for i, v := range versions {
				s := crantest.Source("acmeexposed", v)
				p, err := pkgfile.ReadTar(context.Background(), bytes.NewReader(crantest.Build(s)), pkgfile.TarGz, untrusted.DefaultLimits())
				if err != nil {
					return err
				}
				st.mu.Lock()
				item := int64(1<<41) + int64(i) // of no other file of the host
				st.files[item] = rows.File{
					RepoID: vLocalMember.ID, ItemID: item, Dir: dirSources, File: crantest.SourceFile(s), Name: p.Name,
					Version: p.Version.String(), Canon: canonical(p.Version), Description: descriptionJSON(p), State: rows.StateLive,
				}
				st.mu.Unlock()
			}
			return nil
		},
		Package: "acmeexposed", Versions: versions, Hidden: "2.0", Documents: []string{"src/contrib/" + FilePackages},
	}
}

// TestR_CRAN_020_AReadThatStartsOverListsEachFileOnce: a remote's files of a directory, read again after a lost connection, stand once in
// what it stores, in what it still holds beside its upstream's index and in its archive. Unit, two files of a few hundred bytes.
func TestR_CRAN_020_AReadThatStartsOverListsEachFileOnce(t *testing.T) {
	st := newTwin()
	for i, sp := range []crantest.Spec{crantest.Source("acmehello", "1.0.0"), crantest.Source("acmetool", "1.0.0")} {
		st.files[int64(i+1)] = fileOf(t, int64(i+1), dirSources, crantest.SourceFile(sp), crantest.Build(sp))
	}
	repo := st.files[1].RepoID
	directory := func(begin func(rows.Revision) error, file func(*rows.File) error) error {
		return st.Directory(t.Context(), repo, dirSources, begin, file)
	}
	for lost := 0; lost <= 2; lost++ {
		st.lost = lost
		stored, err := storedFiles(directory, nil)
		if err != nil || len(stored) != 2 {
			t.Errorf("a read that starts over after %d files: %d stored files, %v, want 2", lost, len(stored), err)
		}
		held, err := heldFiles(t.Context(), st, repo, &upstreamIndex{dir: contribDir{kind: dirSource}, files: map[string]int{}}, nil, nil)
		if err != nil || len(held) != 2 {
			t.Errorf("a read that starts over after %d files: %d held files, %v, want 2", lost, len(held), err)
		}
		archived, n, err := filesByName(directory)
		if err != nil || n != 2 || len(archived["acmehello"]) != 1 || len(archived["acmetool"]) != 1 {
			t.Errorf("a read that starts over after %d files: %d files by name, %v, want 2", lost, n, err)
		}
	}
}
