package rpm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// openedFiles are members' files that note which of them a build opened.
type openedFiles struct {
	memberFiles
	opened *[]string
}

func (f openedFiles) Open(ctx context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	*f.opened = append(*f.opened, repo.Name.Key+"/"+path)
	return f.memberFiles.Open(ctx, repo, path)
}

// oneRow is what a package of listsOf with a name of one letter counts in the merge.
const oneRow = 256 + 85 + int64(repodata.MemberPathBytes)

// TestR_RPM_019_APackageTwoMembersHoldCountsOnce: what a folder holds is what the merge takes, so a member and its copy, of the same
// packages or of other builds of them, merge where one of them fits. Unit, microseconds, two members of three packages.
func TestR_RPM_019_APackageTwoMembersHoldCountsOnce(t *testing.T) {
	same := func(n string) string { return fmt.Sprintf("%064x", n[0]) }
	for name, other := range map[string]func(string) string{"the same files": same, "other builds": func(n string) string { return fmt.Sprintf("%064x", 256+int(n[0])) }} {
		files := memberFiles{}
		listsOf(files, "a", same, "xyz")
		listsOf(files, "b", other, "xyz")
		lim := repodata.DefaultLimits()
		lim.KeptBytes = 3 * oneRow
		vb, in := virtualOf(lim, files)
		merged, err := mergeOf(t, vb, in)
		if err != nil || strings.Count(merged[repodata.Primary], "<package ") != 3 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestR_RPM_021_MembersTooLargeTogetherAreNamedWithWhatEachAdds: members past a bound they share end the merge with the bound and what each
// of those read adds, the largest first, the one that passed it with all it would add; the members after it are not read. Unit,
// microseconds, four members of up to three packages.
func TestR_RPM_021_MembersTooLargeTogetherAreNamedWithWhatEachAdds(t *testing.T) {
	files := memberFiles{}
	for key, names := range map[string]string{"a": "p", "b": "qrs", "c": "tu", "d": "v"} {
		listsOf(files, key, func(n string) string { return fmt.Sprintf("%064x", n[0]) }, names)
	}
	const entry = int64(len(`<package pkgid=""/>`) + 64 + 1)
	// A reader's bound holds the whole file; the merge's is that without the room for a head and an end.
	room := repodata.DefaultLimits().Bytes - repodata.DefaultLimits().MergedBytes()
	for _, c := range []struct {
		lower func(l *repodata.Limits)
		want  string
		not   []string // the files no build opens
	}{
		{
			func(l *repodata.Limits) { l.KeptBytes = 5 * oneRow },
			fmt.Sprintf("rows %d, os/b %d, os/c %d, os/a %d", 5*oneRow, 3*oneRow, 2*oneRow, oneRow),
			[]string{"d/primary.xml", "a/filelists.xml", "a/other.xml"},
		},
		{
			func(l *repodata.Limits) { l.KeptBytes = 3 * oneRow },
			fmt.Sprintf("rows %d, os/b %d, os/a %d", 3*oneRow, 3*oneRow, oneRow),
			[]string{"c/primary.xml", "d/primary.xml"},
		},
	} {
		lim := repodata.DefaultLimits()
		c.lower(&lim)
		vb, in := virtualOf(lim, files)
		var opened []string
		vb.x.Members = openedFiles{files, &opened}
		_, err := mergeOf(t, vb, in)
		if got, want := reasonOf(err), ReasonMembersTooLarge+": "+c.want; got != want {
			t.Errorf("the root says %q, want %q", got, want)
		}
		for _, f := range c.not {
			if slices.Contains(opened, f) {
				t.Errorf("%s: the merge read %s", c.want, f)
			}
		}
	}

	// The list of files: its bound below that of the longer primary, which follow does not look at.
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	choice, err := vb.primary(t.Context(), "", in, &unreadEntries{}, &repodata.Chunker{To: func([]byte, int) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	var opened []string
	vb.x.Members, vb.lim.Bytes = openedFiles{files, &opened}, room+4*entry-1
	_, err = vb.follow(t.Context(), "", in, choice, repodata.Filelists, &unreadEntries{}, &repodata.Chunker{To: func([]byte, int) error { return nil }})
	if got, want := reasonOf(err), fmt.Sprintf("members_too_large: filelists %d, os/b %d, os/a %d", 4*entry-1, 3*entry, entry); got != want {
		t.Errorf("the root says %q, want %q", got, want)
	}
	if want := []string{"a/filelists.xml", "b/filelists.xml"}; !slices.Equal(opened, want) {
		t.Errorf("the merge read %v, want %v", opened, want)
	}
}

// TestR_RPM_021_AReasonNamesAsManyMembersAsItHolds: the reason of a folder too large keeps to what the root's row takes of it: the largest
// members, then the number of the others, and no member that adds nothing. Microseconds.
func TestR_RPM_021_AReasonNamesAsManyMembersAsItHolds(t *testing.T) {
	s := &folderSize{what: repodata.ExcessRows, limit: 1 << 28}
	for i := range 40 {
		s.member(fmt.Sprintf("team-%02d/packages", i))
		s.add(int64(i) * 1_000_000)
	}
	reason := reasonOf(&memberError{reason: ReasonMembersTooLarge, detail: s.detail()})
	if len(reason) > maxReason || !strings.HasPrefix(reason, "members_too_large: rows 268435456, team-39/packages 39000000, team-38/packages 38000000, ") {
		t.Errorf("the reason of %d bytes: %s", len(reason), reason)
	}
	if named := strings.Count(reason, "/packages"); !strings.HasSuffix(reason, fmt.Sprintf(", +%d", 39-named)) {
		t.Errorf("the reason names %d of 39 members: %s", named, reason)
	}
	s = &folderSize{what: repodata.ExcessRows, limit: 1}
	s.member(strings.Repeat("a", maxReason))
	s.add(2)
	if got := s.detail(); got != "rows 1, +1" {
		t.Errorf("a name longer than the reason: %q", got)
	}
}

// TestR_RPM_021_ARefusedMergeIsMadeAgainWhenAnInputChanges: an automatic build of a folder whose members were too large together opens no
// list while they, the settings and the keys are the same and only records its check; a change of a member, of the members or their
// settings, and a full build merge again, and so does a build after any other failure. Unit, milliseconds, two members of one package.
func TestR_RPM_021_ARefusedMergeIsMadeAgainWhenAnInputChanges(t *testing.T) {
	files := memberFiles{}
	for _, key := range []string{"a", "b"} {
		onePackage(files, key)
		files[key+"/repodata/repomd.xml"] = `<repomd xmlns="http://linux.duke.edu/metadata/repo"><data type="primary">` +
			`<checksum type="sha256">` + strings.Repeat("0", 64) + `</checksum><location href="primary.xml"/></data></repomd>`
	}
	lim := repodata.DefaultLimits()
	lim.KeptBytes = oneRow
	key, db := newKey(t), &states{}
	// build runs the root's build with its row as the last one left it; change alters what the build finds.
	build := func(row q.RpmRootRow, full bool, change func(vb *virtualBuild)) (opened []string, err error) {
		vb, in := virtualOf(lim, files)
		vb.published = map[int64][]string{}
		for _, m := range in {
			vb.vr.Members = append(vb.vr.Members, m.m)
			vb.published[m.m.ID] = []string{""}
		}
		vb.x.Store, vb.x.Members = &Store{o: Options{Keys: key, DB: db}, Holds: indexjob.Holds{DB: &states{}}}, openedFiles{files, &opened}
		vb.x.Publisher = func() indexjob.Port { return indexjobtest.New(t) }
		vb.x.read = func(context.Context, int64, string, *indexjob.Spools) (rootInput, error) {
			return rootInput{row: row, now: time.Now(), found: true}, nil
		}
		if change != nil {
			change(vb)
		}
		_, err = vb.root(t.Context(), buildRepo{ref: vb.vr.Ref}, q.RpmDueRootsRow{ChangeSeq: 7}, full)
		return slices.DeleteFunc(opened, func(f string) bool { return strings.HasSuffix(f, "repomd.xml") }), err
	}
	first := q.RpmRootRow{ChangeSeq: 7, BuiltSeq: 6, Generation: 3, State: indexjob.StateCurrent}
	opened, err := build(first, false, nil)
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMembersTooLarge || me.refused == "" || len(opened) != 2 {
		t.Fatalf("the first build says %v and read %v", err, opened)
	}
	refused := first
	refused.State, refused.RefusedInputs = indexjob.StateFailed, me.refused

	db.n = 0
	if opened, err := build(refused, false, nil); err != nil || len(opened) != 0 || db.n != 1 {
		t.Errorf("a second look at the same inputs: %v, read %v, %d writes; want the check alone", err, opened, db.n)
	}
	otherwise := refused
	otherwise.RefusedInputs = ""
	for name, c := range map[string]struct {
		row    q.RpmRootRow
		full   bool
		change func(vb *virtualBuild)
	}{
		"a full build":                 {row: refused, full: true},
		"another failure before":       {row: otherwise},
		"other settings":               {row: refused, change: func(vb *virtualBuild) { vb.base = "other" }},
		"the members in another order": {row: refused, change: func(vb *virtualBuild) { slices.Reverse(vb.vr.Members) }},
		"a changed member": {row: refused, change: func(vb *virtualBuild) {
			changed := memberFiles{}
			for k, v := range files {
				changed[k] = v
			}
			changed["b/repodata/repomd.xml"] += "<!-- a new generation -->"
			vb.x.Members = openedFiles{changed, vb.x.Members.(openedFiles).opened}
		}},
	} {
		if opened, err := build(c.row, c.full, c.change); !strings.HasPrefix(reasonOf(err), ReasonMembersTooLarge) || len(opened) != 2 {
			t.Errorf("%s: %v, read %v; want the members merged again", name, err, opened)
		}
	}
}
