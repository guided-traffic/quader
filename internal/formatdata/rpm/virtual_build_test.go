package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// memberFiles holds the files of local members, "<key>/<path>", and allows every package to every member.
type memberFiles map[string]string

func (f memberFiles) Open(_ context.Context, repo items.RepoRef, path string) (io.ReadCloser, bool, error) {
	b, ok := f[repo.Name.Key+"/"+path]
	return io.NopCloser(strings.NewReader(b)), ok, nil
}

func (memberFiles) Virtual(context.Context, int64) (VirtualRepo, bool, error) {
	return VirtualRepo{}, false, nil
}

func (memberFiles) Allowed(context.Context, int64, string) (map[string]bool, error) {
	return map[string]bool{"os/a": true, "os/b": true, "os/c": true, "os/d": true}, nil
}

func (memberFiles) CatchUp(context.Context) error { return nil }

// readOrder records what a build reads of the repository model and, as the store's runner, of the claims; its second catch-up ends the
// build.
type readOrder struct {
	memberFiles
	steps []string
}

var errCaughtUpTwice = errors.New("the second catch-up")

func (r *readOrder) CatchUp(context.Context) error {
	r.steps = append(r.steps, "catch up")
	if len(r.steps) > 1 {
		return errCaughtUpTwice
	}
	return nil
}

func (r *readOrder) Virtual(context.Context, int64) (VirtualRepo, bool, error) {
	r.steps = append(r.steps, "repository")
	return VirtualRepo{Ref: items.RepoRef{ID: 9, Class: "virtual"}}, true, nil
}

func (r *readOrder) InTx(context.Context, func(meta.Tx) error) error {
	r.steps = append(r.steps, "database")
	return nil
}

// TestR_RPM_021_ABuildReadsTheRepositoryAndTheDigestBetweenTwoCatchUps: the replica has applied every change stored before the build read
// the repository, and every one stored before it read the claims' digest when it decides the first name. Unit tier, no data, microseconds.
func TestR_RPM_021_ABuildReadsTheRepositoryAndTheDigestBetweenTwoCatchUps(t *testing.T) {
	order := &readOrder{}
	x := &Indexer{Store: &Store{o: Options{DB: order}}, Virtual: order}
	err := x.buildVirtual(t.Context(), buildRepo{ref: items.RepoRef{ID: 9, Class: "virtual"}}, indexjob.Args{})
	if want := []string{"catch up", "repository", "database", "catch up"}; !errors.Is(err, errCaughtUpTwice) || !slices.Equal(order.steps, want) {
		t.Errorf("the build read %q and ended with %v, want %q and %v", order.steps, err, want, errCaughtUpTwice)
	}
}

// virtualOf is the build of a virtual repository os/all over the local members a and b, and c and d where they have files, whose top holds
// the files given, named by their type in repomd.xml, uncompressed.
func virtualOf(lim repodata.Limits, files memberFiles) (*virtualBuild, []memberInput) {
	vb := &virtualBuild{
		x: &Indexer{Members: files, Virtual: files}, vr: VirtualRepo{Ref: items.RepoRef{ID: 9, Name: qname.Repo{Project: "os", Key: "all"}}},
		allowed: map[string]map[string]bool{}, lim: lim,
	}
	var in []memberInput
	for i, key := range []string{"a", "b", "c", "d"} {
		if _, ok := files[key+"/primary.xml"]; !ok && i > 1 {
			continue
		}
		md := &repodata.UpstreamRepoMD{}
		for _, f := range []struct{ typ, location string }{
			{"primary", "primary.xml"}, {"filelists", "filelists.xml"}, {"other", "other.xml"}, {"modules", "modules.yaml"},
		} {
			if _, ok := files[key+"/"+f.location]; ok {
				md.Data = append(md.Data, repodata.UpstreamData{Type: f.typ, Location: f.location})
			}
		}
		in = append(in, memberInput{m: VirtualMember{
			ID: int64(i + 1), Key: key, Name: "os/" + key, Class: "local",
			Ref: items.RepoRef{ID: int64(i + 1), Name: qname.Repo{Project: "os", Key: key}},
		}, index: i, md: md})
	}
	return vb, in
}

// onePackage adds the metadata of one package, named and identified by its member's key, to files.
func onePackage(files memberFiles, key string) {
	id := strings.Repeat(key, 64)
	files[key+"/primary.xml"] = `<metadata xmlns="http://linux.duke.edu/metadata/common" packages="1"><package type="rpm"><name>` + key +
		`</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">` + id +
		`</checksum><size package="1"/><location href="p.rpm"/></package></metadata>`
	files[key+"/filelists.xml"] = `<filelists xmlns="http://linux.duke.edu/metadata/filelists"><package pkgid="` + id + `"/></filelists>`
	files[key+"/other.xml"] = `<otherdata xmlns="http://linux.duke.edu/metadata/other"><package pkgid="` + id + `"/></otherdata>`
}

// mergeOf merges the members of the top and returns its lists, decompressed, by their kind. Whatever the merge says, the spool is empty once
// its files are closed; after a merge it holds the three lists and nothing else.
func mergeOf(t *testing.T, vb *virtualBuild, in []memberInput) (out [3]string, err error) {
	t.Helper()
	return mergeWithin(t, t.Context(), vb, in)
}

// mergeWithin is mergeOf of a build that ends with ctx.
func mergeWithin(t *testing.T, ctx context.Context, vb *virtualBuild, in []memberInput) (out [3]string, err error) {
	t.Helper()
	port := indexjobtest.New(t)
	spools := indexjob.NewSpools(port, nil)
	defer func() {
		spools.Close()
		port.Empty("a merge")
	}()
	merged, _, err := vb.merge(ctx, "", in, spools)
	if err != nil {
		return out, err
	}
	var size int64
	for k, body := range merged.bodies {
		r, err := repodata.Decompress(t.Context(), body.Reader(), merged.data[k].Location, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(b), "<package "); !strings.Contains(string(b), fmt.Sprintf(` packages="%d"`, n)) {
			t.Errorf("the merged %s of %d packages states another number:\n%s", repodata.Kind(k).Type(), n, b)
		}
		out[k], size = string(b), size+body.Size
	}
	if port.Reserved() != size {
		t.Errorf("after a merge the spool holds %d bytes, its lists have %d", port.Reserved(), size)
	}
	return out, nil
}

// memberFailure is the member a merge names as the cause, and its message.
func memberFailure(t *testing.T, err error) (member, message string) {
	t.Helper()
	var me *memberError
	if !errors.As(err, &me) || me.reason != ReasonMemberInvalid || me.refused != "" {
		t.Fatalf("%v; want the reason %s", err, ReasonMemberInvalid)
	}
	return me.member, me.err.Error()
}

// TestR_RPM_019_TheMembersOfARootShareTheSumOfTheirRows: two members of one package each merge at the bound of their rows' sum
// (Q-RPM-209); one byte less, and the root says what each of them adds, since no member alone passed the bound; a member that passes it by
// itself is named. Three files of a few hundred bytes per member, microseconds.
func TestR_RPM_019_TheMembersOfARootShareTheSumOfTheirRows(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	onePackage(files, "b")
	// a, noarch, 0, 1, 1, sha256 and its 64 digits, p.rpm, and 256 beside them; in the merged list with the path of the member
	const row = 256 + 85 + int64(repodata.MemberPathBytes)
	lim := repodata.DefaultLimits()

	lim.KeptBytes = 2 * row
	vb, in := virtualOf(lim, files)
	merged, err := mergeOf(t, vb, in)
	if err != nil || strings.Count(merged[repodata.Primary], "<package ") != 2 {
		t.Fatalf("two members at the bound: %v", err)
	}

	lim.KeptBytes--
	vb, in = virtualOf(lim, files)
	_, err = mergeOf(t, vb, in)
	if got, want := reasonOf(err), "members_too_large: rows 731, os/a 366, os/b 366"; got != want {
		t.Errorf("two members past the bound together: the root says %q, want %q", got, want)
	}

	lim.KeptBytes = row
	files["b/primary.xml"] = strings.Replace(files["b/primary.xml"], "p.rpm", strings.Repeat("l", repodata.MemberPathBytes+2)+".rpm", 1)
	vb, in = virtualOf(lim, files)
	_, err = mergeOf(t, vb, in)
	if member, message := memberFailure(t, err); member != "os/b" {
		t.Errorf("a member past the bound by itself names %s: %s; want os/b", member, message)
	}
}

// TestR_RPM_021_AListTooLargeToMergeFailsUnderAName: a local member's list larger than a stored file may be fails the root under the
// member's name, and a merged list past what one file may hold, with room for its head and end, with what each member adds; at each
// bound the members merge. A list never fails the build by itself, which would run it again. Three files of a few hundred bytes per
// member, microseconds.
func TestR_RPM_021_AListTooLargeToMergeFailsUnderAName(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	onePackage(files, "b")
	files["b/filelists.xml"] += strings.Repeat(" ", 1<<10)
	lim := repodata.DefaultLimits()
	lim.FileBytes = int64(len(files["b/filelists.xml"]))
	vb, in := virtualOf(lim, files)
	merged, err := mergeOf(t, vb, in)
	if err != nil {
		t.Fatalf("the members at the bound of a stored file: %v", err)
	}

	lim.FileBytes--
	vb, in = virtualOf(lim, files)
	_, err = mergeOf(t, vb, in)
	if member, message := memberFailure(t, err); member != "os/b" || !strings.Contains(message, fmt.Sprintf("its filelists.xml is larger than %d bytes", lim.FileBytes)) {
		t.Errorf("a member's file past the bound names %s: %s", member, message)
	}

	lim = repodata.DefaultLimits()
	lim.Bytes += int64(len(merged[repodata.Primary])-len(repodata.Primary.Head(2))-len(repodata.Primary.Tail())) - lim.MergedBytes()
	vb, in = virtualOf(lim, files)
	if _, err := mergeOf(t, vb, in); err != nil {
		t.Fatalf("a merged list at its bound: %v", err)
	}
	lim.Bytes--
	vb, in = virtualOf(lim, files)
	_, err = mergeOf(t, vb, in)
	each := (len(merged[repodata.Primary]) - len(repodata.Primary.Head(2)) - len(repodata.Primary.Tail())) / 2
	if got, want := reasonOf(err), fmt.Sprintf("members_too_large: primary %d, os/a %d, os/b %d", 2*each-1, each, each); got != want {
		t.Errorf("a merged list past the bound: the root says %q, want %q", got, want)
	}
}

// TestR_RPM_019_AMemberThatNamesTheZchunkFormsAloneIsMerged: a member whose repomd.xml names its lists in their zchunk form alone keeps its
// packages in the merge. Three files of a few hundred bytes, microseconds.
func TestR_RPM_019_AMemberThatNamesTheZchunkFormsAloneIsMerged(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	for i := range in[0].md.Data {
		in[0].md.Data[i].Type += "_zck" // the location's extension says how the file is compressed
	}
	merged, err := mergeOf(t, vb, in[:1])
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		if n := strings.Count(merged[k], "<package "); n != 1 {
			t.Errorf("the merged %s holds %d packages, want 1", k.Type(), n)
		}
	}
}

// TestR_RPM_020_AMembersDocumentIsReadWhenTheMergeComesToIt: the members' module files merge from their streams, one after the other; a
// document that does not read names the member that holds it, and a file that is gone its member too, not the virtual repository. Bytes,
// microseconds.
func TestR_RPM_020_AMembersDocumentIsReadWhenTheMergeComesToIt(t *testing.T) {
	files := memberFiles{
		"a/modules.yaml": "---\ndocument: modulemd\ndata: {name: a}\n...\n",
		"b/modules.yaml": "---\ndocument: modulemd\ndata: {name: b}\n...\n",
	}
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	out, err := vb.attached(t.Context(), "", in, &unreadEntries{})
	if err != nil || len(out) != 1 || out[0].Name != repodata.NameModules || !bytes.Equal(out[0].Body, []byte(files["a/modules.yaml"]+files["b/modules.yaml"])) {
		t.Fatalf("merged %+v, %v", out, err)
	}
	files["a/modules.yaml"] = "---\ndocument: modulemd\ndata: {name: [a]}\n"
	_, err = vb.attached(t.Context(), "", in, &unreadEntries{})
	if member, message := memberFailure(t, err); member != "os/a" || !strings.Contains(message, "name") {
		t.Errorf("a's document that does not read names %s: %s", member, message)
	}
	files["a/modules.yaml"] = "---\ndocument: modulemd\ndata: {name: a}\n"
	delete(files, "b/modules.yaml")
	_, err = vb.attached(t.Context(), "", in, &unreadEntries{})
	if member, message := memberFailure(t, err); member != "os/b" || !strings.Contains(message, "gone") {
		t.Errorf("b's file that is gone names %s: %s", member, message)
	}
}

// TestR_RPM_019_ARemoteMembersRefusedIndexFailsUnderItsName: a primary the remote member refuses, since it sends clients to another server,
// fails the root as metadata that do not read, which no retry changes, and names the member; an upstream that does not answer is another
// reason, which is retried. Microseconds, no data.
func TestR_RPM_019_ARemoteMembersRefusedIndexFailsUnderItsName(t *testing.T) {
	for want, cause := range map[string]error{
		ReasonMemberInvalid:     &repodata.ForeignAddress{File: "primary", Address: "https://packages.quader.invalid/"},
		ReasonMemberUnavailable: errors.New("connection refused"),
	} {
		vb, in := virtualOf(repodata.DefaultLimits(), memberFiles{"a/primary.xml": ""})
		in[0].m.Class, in[0].up = "remote", struct{ discover.Upstream }{}
		vb.x.Remote = &RemoteParse{Read: func(context.Context, discover.Upstream, string, int64) ([]byte, bool, error) {
			return nil, false, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The file is refused.", errs.WithCause(cause))
		}}
		_, err := mergeOf(t, vb, in)
		var me *memberError
		if !errors.As(err, &me) || me.reason != want || me.member != "os/a" {
			t.Errorf("%v: %v; want %s of os/a", cause, err, want)
		}
	}
}

// upstreamOf is the upstream of the remote member key in a test.
type upstreamOf struct {
	discover.Upstream
	key string
}

// remote makes the members in remote ones of upstreams that serve files, with the checksums of what they serve.
func remote(vb *virtualBuild, in []memberInput, files memberFiles) {
	for i := range in {
		in[i].m.Class, in[i].up = "remote", upstreamOf{key: in[i].m.Key}
		for j, d := range in[i].md.Data {
			sum := sha256.Sum256([]byte(files[in[i].m.Key+"/"+d.Location]))
			in[i].md.Data[j].ChecksumType, in[i].md.Data[j].Checksum = "sha256", hex.EncodeToString(sum[:])
		}
	}
	vb.x.Remote = &RemoteParse{Read: func(_ context.Context, up discover.Upstream, path string, _ int64) ([]byte, bool, error) {
		b, ok := files[up.(upstreamOf).key+"/"+path]
		return []byte(b), ok, nil
	}}
}

// listsOf are the three lists of a member that has the packages names, each as id identifies it; bad packages have an entry of a list
// that does not read, by "<list> <name>".
func listsOf(files memberFiles, key string, id func(name string) string, names string, bad ...string) {
	var primary, filelists, other string
	for _, n := range strings.Split(names, "") {
		arch, long := "noarch", strings.Repeat("x", 65)
		if slices.Contains(bad, "primary "+n) {
			arch = long
		}
		primary += `<package type="rpm"><name>` + n + `</name><arch>` + arch + `</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">` +
			id(n) + `</checksum><size package="1"/><location href="` + n + `.rpm"/></package>`
		entry := func(list string) string {
			switch {
			case slices.Contains(bad, list+" "+n):
				return `<package pkgid="` + id(n) + `"><file type="" type=""/></package>`
			case slices.Contains(bad, list+" "+n+" unnamed"):
				return `<package pkgid="` + long + `!"/>`
			case slices.Contains(bad, list+" "+n+" missing"):
				return ""
			}
			return `<package pkgid="` + id(n) + `"/>`
		}
		filelists, other = filelists+entry("filelists"), other+entry("other")
	}
	files[key+"/primary.xml"] = `<metadata xmlns="http://linux.duke.edu/metadata/common">` + primary + `</metadata>`
	files[key+"/filelists.xml"] = `<filelists xmlns="http://linux.duke.edu/metadata/filelists">` + filelists + `</filelists>`
	files[key+"/other.xml"] = `<otherdata xmlns="http://linux.duke.edu/metadata/other">` + other + `</otherdata>`
}

// TestR_RPM_019_APackageOfARemoteMemberThatDoesNotReadCostsOnlyItself: a package whose entry in one of the three lists of a remote member
// does not read is in none of the merged lists, the others are, the next member's copy takes its place and the log counts it. A list that
// lacks more packages than it has unread entries, and the same fault in a local member's files, which Quader wrote, still fail the root
// under a name. Unit, microseconds, two members of up to three packages.
func TestR_RPM_019_APackageOfARemoteMemberThatDoesNotReadCostsOnlyItself(t *testing.T) {
	ids := map[string]func(string) string{ // b's copies of a's packages are other builds of them
		"a": func(n string) string { return fmt.Sprintf("%064x", n[0]) },
		"b": func(n string) string { return fmt.Sprintf("%064x", 256+int(n[0])) },
	}
	for label, c := range map[string]struct {
		a, b  []string // what does not read of a's packages x, y and z and of b's packages w and y
		local bool     // the members are local ones
		want  string   // the merged packages by member; the member a root fails under
		log   string
	}{
		"all read":                    {want: "ax ay az bw"},
		"primary":                     {a: []string{"primary y"}, want: "ax az bw by", log: "member=os/a file=primary entries=1"},
		"filelists":                   {a: []string{"filelists y"}, want: "ax az bw by", log: "member=os/a file=filelists entries=1"},
		"other":                       {a: []string{"other y"}, want: "ax az bw by", log: "member=os/a file=other entries=1"},
		"a pkgid that is none":        {a: []string{"other y unnamed"}, want: "ax az bw by", log: "member=os/a file=other entries=1"},
		"another package in each":     {a: []string{"primary x", "filelists y", "other z"}, want: "bw by", log: "member=os/a file=other entries=1"},
		"the next member's too":       {a: []string{"other y"}, b: []string{"other y"}, want: "ax az bw", log: "member=os/b file=other entries=1"},
		"the next member's unnamed":   {a: []string{"other y"}, b: []string{"other y unnamed"}, want: "os/all"},
		"more missing than unread":    {a: []string{"other x missing", "other y unnamed"}, want: "os/all"},
		"missing with none unread":    {a: []string{"filelists z missing"}, want: "os/all"},
		"primary of a local member":   {a: []string{"primary y"}, local: true, want: "os/a"},
		"filelists of a local member": {a: []string{"filelists y"}, local: true, want: "os/a"},
	} {
		files := memberFiles{}
		listsOf(files, "a", ids["a"], "xyz", c.a...)
		listsOf(files, "b", ids["b"], "wy", c.b...)
		vb, in := virtualOf(repodata.DefaultLimits(), files)
		if !c.local {
			remote(vb, in, files)
		}
		var log bytes.Buffer
		vb.x.Log = slog.New(slog.NewTextHandler(&log, nil))
		merged, err := mergeOf(t, vb, in)
		if strings.HasPrefix(c.want, "os/") {
			if member, message := memberFailure(t, err); member != c.want {
				t.Errorf("%s: the failure names %s: %s; want %s", label, member, message, c.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		for k, list := range merged {
			var got []string
			for m, id := range ids {
				for _, n := range []string{"w", "x", "y", "z"} {
					if strings.Contains(list, id(n)) {
						got = append(got, m+n)
					}
				}
			}
			slices.Sort(got)
			if strings.Join(got, " ") != c.want {
				t.Errorf("%s: the merged %s holds %v, want %s", label, repodata.Kind(k).Type(), got, c.want)
			}
		}
		if !strings.Contains(log.String(), c.log) || (c.log == "") != (log.Len() == 0) {
			t.Errorf("%s: the log says %q, want %q", label, &log, c.log)
		}
	}
}

// TestR_RPM_019_APackageWhosePathIsTooLongUnderItsMemberIsLeftOut: a package whose path with its member's prefix no request can name is in
// none of the merged lists, the next member's copy takes its place and the log counts it once a member, whether the location is too long or
// too deep and whatever the member's class; one at the bound stays. Unit, milliseconds, two members of up to three packages.
func TestR_RPM_019_APackageWhosePathIsTooLongUnderItsMemberIsLeftOut(t *testing.T) {
	ids := map[string]func(string) string{ // b's copy of a's package y is another build of it
		"a": func(n string) string { return fmt.Sprintf("%064x", n[0]) },
		"b": func(n string) string { return fmt.Sprintf("%064x", 256+int(n[0])) },
	}
	longest := rows.MaxPathBytes - repodata.MemberPathBytes
	for label, c := range map[string]struct {
		location string
		local    bool // the members are local ones
		fits     bool
	}{
		"the longest a remote may have": {location: strings.Repeat("l", repodata.MaxLocationBytes)},
		"a local member's":              {location: strings.Repeat("l", repodata.MaxLocationBytes), local: true},
		"one byte too long":             {location: strings.Repeat("l", longest+1)},
		"at the bound":                  {location: strings.Repeat("l", longest), fits: true},
		"one folder too deep":           {location: strings.Repeat("d/", rows.MaxDirs-1) + "y.rpm"},
		"as deep as a path may be":      {location: strings.Repeat("d/", rows.MaxDirs-2) + "y.rpm", fits: true},
	} {
		files := memberFiles{}
		listsOf(files, "a", ids["a"], "xyz")
		listsOf(files, "b", ids["b"], "y")
		files["a/primary.xml"] = strings.Replace(files["a/primary.xml"], `"y.rpm"`, `"`+c.location+`"`, 1)
		vb, in := virtualOf(repodata.DefaultLimits(), files)
		if !c.local {
			remote(vb, in, files)
		}
		var log bytes.Buffer
		vb.x.Log = slog.New(slog.NewTextHandler(&log, nil))
		merged, err := mergeOf(t, vb, in)
		if err != nil {
			t.Errorf("%s: %v", label, err)
			continue
		}
		for k, list := range merged {
			if fromA, fromB := strings.Contains(list, ids["a"]("y")), strings.Contains(list, ids["b"]("y")); fromA != c.fits || fromB == c.fits || strings.Count(list, "<package ") != 3 {
				t.Errorf("%s: the merged %s holds y of the first member: %t, of the next: %t, in %d packages", label, repodata.Kind(k).Type(), fromA, fromB, strings.Count(list, "<package "))
			}
		}
		if said := strings.Contains(log.String(), "member=os/a packages=1 first=y"); said == c.fits || strings.Count(log.String(), "\n") > 1 {
			t.Errorf("%s: the log says %q", label, &log)
		}
	}
}

// TestR_RPM_019_AMemberWithoutAPackageListFailsUnderItsName: a member whose repomd.xml names no primary Quader reads stops
// the root with its name in the state; without that member the root is merged. Unit, microseconds, two members of one package.
func TestR_RPM_019_AMemberWithoutAPackageListFailsUnderItsName(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	onePackage(files, "b")
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	in[1].md.Data = slices.DeleteFunc(in[1].md.Data, func(d repodata.UpstreamData) bool { return d.Type == "primary" })
	_, err := mergeOf(t, vb, in)
	if got := reasonOf(err); got != "member_invalid: os/b" {
		t.Errorf("the root says %q (%v)", got, err)
	}
	if merged, err := mergeOf(t, vb, in[:1]); err != nil || strings.Count(merged[repodata.Primary], "<package ") != 1 {
		t.Errorf("without the member: %v", err)
	}
}

// TestR_RPM_019_TheMergeLeavesOutWhatAMembersRulesRefuse: a block of one <EVR> of a remote member leaves that row out of the merge, an epoch
// told apart, keeps the member's other one, and the next member's copy takes its place in all three lists. Unit, microseconds, under 2 KB.
func TestR_RPM_019_TheMergeLeavesOutWhatAMembersRulesRefuse(t *testing.T) {
	ids := map[string]string{"a 1-1": strings.Repeat("1", 64), "a 1:1-1": strings.Repeat("2", 64), "b 1:1-1": strings.Repeat("3", 64)}
	files := memberFiles{}
	for key, epochs := range map[string][]string{"a": {"0", "1"}, "b": {"1"}} {
		var primary, entries string
		for _, epoch := range epochs {
			id := ids[key+map[string]string{"0": " 1-1", "1": " 1:1-1"}[epoch]]
			primary += `<package type="rpm"><name>tool</name><arch>noarch</arch><version epoch="` + epoch + `" ver="1" rel="1"/><checksum type="sha256" pkgid="YES">` +
				id + `</checksum><size package="1"/><location href="` + epoch + `.rpm"/></package>`
			entries += `<package pkgid="` + id + `"/>`
		}
		files[key+"/primary.xml"] = `<metadata xmlns="http://linux.duke.edu/metadata/common">` + primary + `</metadata>`
		files[key+"/filelists.xml"] = `<filelists xmlns="http://linux.duke.edu/metadata/filelists">` + entries + `</filelists>`
		files[key+"/other.xml"] = `<otherdata xmlns="http://linux.duke.edu/metadata/other">` + entries + `</otherdata>`
	}
	set, err := rules.Compile(rc.AllExceptBlocked, 1, []rules.Rule{{Kind: rc.KindVersion, Name: "tool", Version: "1:1-1", Effect: rc.Block}}, nil, rules.Canon{})
	if err != nil {
		t.Fatal(err)
	}
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	remote(vb, in, files)
	in[0].m.Delivery = set
	merged, err := mergeOf(t, vb, in)
	if err != nil {
		t.Fatal(err)
	}
	for k, list := range merged {
		for name, want := range map[string]bool{"a 1-1": true, "a 1:1-1": false, "b 1:1-1": true} {
			if strings.Contains(list, ids[name]) != want {
				t.Errorf("the merged %s lists %s: %v, want %v", repodata.Kind(k).Type(), name, !want, want)
			}
		}
	}
}

// TestR_EP_018_TheMergedPrimaryOfAVirtualRepositoryNamesNoMember: the merged lists and the repomd.xml of a root hold no key of a member; a
// package's location is members/<the member's tag>/<its href>, so the path tells the members apart and a member's rename moves none
// (R-RPM-019, Q-RPM-66). Unit, microseconds, two members of one package.
func TestR_EP_018_TheMergedPrimaryOfAVirtualRepositoryNamesNoMember(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	onePackage(files, "b")
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	for i, key := range []string{"team-rpm-local", "team-rpm-mirror"} { // words no list holds, unlike a and b
		for _, f := range []string{"/primary.xml", "/filelists.xml", "/other.xml"} {
			files[key+f] = files[in[i].m.Key+f]
		}
		in[i].m.Key, in[i].m.Ref.Name.Key = key, key
	}
	port := indexjobtest.New(t)
	spools := indexjob.NewSpools(port, nil)
	defer spools.Close()
	merged, attached, err := vb.merge(t.Context(), "", in, spools)
	if err != nil {
		t.Fatal(err)
	}
	texts := []string{string(assemble(merged, attached, time.Unix(1_700_000_000, 0)).RepoMD)}
	for k, body := range merged.bodies {
		r, err := repodata.Decompress(t.Context(), body.Reader(), merged.data[k].Location, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, string(b))
	}
	for _, text := range texts {
		if strings.Contains(text, "team-rpm") {
			t.Errorf("a file of the merge names a member:\n%s", text)
		}
	}
	for _, id := range []int64{1, 2} {
		if want := `<location href="members/` + membertag.Of(id) + `/p.rpm"/>`; !strings.Contains(texts[1+int(repodata.Primary)], want) {
			t.Errorf("the merged primary has no %s:\n%s", want, texts[1+int(repodata.Primary)])
		}
	}
}

// TestR_RPM_021_AFaultOfTheSpoolIsNoMembersFault: a merge whose lists the replica's spool does not take fails as itself, so that the job is
// retried, and never under a member's name, whichever of its files it was: primary's elements, filelists, other or primary. Two packages.
func TestR_RPM_021_AFaultOfTheSpoolIsNoMembersFault(t *testing.T) {
	files, full := memberFiles{}, errors.New("the spool is full")
	onePackage(files, "a")
	onePackage(files, "b")
	for n := 1; n <= 4; n++ {
		vb, in := virtualOf(repodata.DefaultLimits(), files)
		port := indexjobtest.New(t)
		port.SpoolErr = func(i int) error {
			if i == n {
				return full
			}
			return nil
		}
		spools := indexjob.NewSpools(port, nil)
		_, _, err := vb.merge(t.Context(), "", in, spools)
		var me *memberError
		if !errors.Is(err, full) || errors.As(err, &me) {
			t.Errorf("file %d: the merge says %v", n, err)
		}
		spools.Close()
		port.Empty("a merge the spool stopped")
	}
}

// TestR_RPM_021_AMergeHoldsNoList: once its members are read, a merge of 120 packages with descriptions of 4 KiB that hardly compress
// holds none of its lists, which are in the spool. 1.5 MiB of generated metadata, merged twice.
func TestR_RPM_021_AMergeHoldsNoList(t *testing.T) {
	files := memberFiles{}
	for m, key := range []string{"a", "b"} {
		var primary, ids strings.Builder
		for i := range 60 {
			id := fmt.Sprintf("%064x", m*60+i)
			fmt.Fprintf(&primary, `<package type="rpm"><name>%s%d</name><arch>noarch</arch><version epoch="0" ver="1" rel="1"/><checksum type="sha256" `+
				`pkgid="YES">%s</checksum><description>%s</description><location href="%d.rpm"/></package>`, key, i, id, noise(m*60+i, 4<<10), i)
			fmt.Fprintf(&ids, `<package pkgid="%s"><version epoch="0" ver="%s" rel="1"/></package>`, id, noise(-m*60-i-1, 4<<10))
		}
		files[key+"/primary.xml"] = string(repodata.Primary.Head(60)) + primary.String() + string(repodata.Primary.Tail())
		files[key+"/filelists.xml"] = string(repodata.Filelists.Head(60)) + ids.String() + string(repodata.Filelists.Tail())
		files[key+"/other.xml"] = string(repodata.Other.Head(60)) + ids.String() + string(repodata.Other.Tail())
	}
	port := indexjobtest.New(t)
	merge := func() (spooledLists, *indexjob.Spools) {
		vb, in := virtualOf(repodata.DefaultLimits(), files)
		spools := indexjob.NewSpools(port, nil)
		merged, _, err := vb.merge(t.Context(), "", in, spools)
		if err != nil {
			t.Fatal(err)
		}
		return merged, spools
	}
	_, first := merge() // the encoder every merge shares takes its window once
	first.Close()
	peak := indexjobtest.NewPeak()
	merged, spools := merge()
	defer spools.Close()
	peak.Sample()
	runtime.KeepAlive(files)
	var size int64
	for _, b := range merged.bodies {
		size += b.Size
	}
	t.Logf("held after the merge: %d KiB of lists of %d KiB", peak.Bytes()>>10, size>>10)
	if peak.Bytes() > size/3 {
		t.Errorf("a merge holds %d bytes once its lists of %d are written", peak.Bytes(), size)
	}
}

// noise is a text of n letters that hardly compresses.
func noise(seed, n int) string {
	r := rand.New(rand.NewPCG(uint64(seed), 1)) //nolint:gosec // the same text in every run
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a' + byte(r.IntN(26))
	}
	return string(b)
}

// TestR_ARCH_005_ALocalMembersFileIsChargedWhileItIsMerged (step 4, Q-ARCH-192350): the file of a local member a virtual build reads counts
// against the replica's memory until its list is merged. Unit tier, microseconds; two members with one package each.
func TestR_ARCH_005_ALocalMembersFileIsChargedWhileItIsMerged(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	onePackage(files, "b")
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	var l formattest.JobLedger
	held := []int64{}
	seen := memberSees{memberFiles: files, allowed: func() { held = append(held, l.Held) }}
	vb.x.Virtual = seen
	ctx := workmem.WithLast(l.In(t.Context()))
	var out repodata.Chunker
	out.To = func([]byte, int) error { return nil }
	if _, err := vb.primary(ctx, "", in, &unreadEntries{}, &out); err != nil {
		t.Fatal(err)
	}
	if len(held) != 2 || held[0] < int64(len(files["a/primary.xml"])) || held[1] != held[0] || l.Held != 0 {
		t.Errorf("held %v while the members were merged and %d after", held, l.Held)
	}
}

// memberSees is memberFiles whose answer about a package calls allowed.
type memberSees struct {
	memberFiles
	allowed func()
}

func (m memberSees) Allowed(ctx context.Context, id int64, name string) (map[string]bool, error) {
	m.allowed()
	return m.memberFiles.Allowed(ctx, id, name)
}

// endingFiles are the members' files of a build that ends when the first package is decided.
type endingFiles struct {
	memberFiles
	end context.CancelFunc
}

func (f endingFiles) Allowed(context.Context, int64, string) (map[string]bool, error) {
	f.end()
	return map[string]bool{"os/a": true, "os/b": true}, nil
}

// TestR_ARCH_028_AMembersListIsReadAsLongAsTheBuildLasts: a build that ended reads no member's list to its end, and its end is no fault of
// the member.
func TestR_ARCH_028_AMembersListIsReadAsLongAsTheBuildLasts(t *testing.T) {
	files := memberFiles{}
	onePackage(files, "a")
	files["a/primary.xml"] = brokenList("a")
	vb, in := virtualOf(repodata.DefaultLimits(), files)
	if _, err := mergeWithin(t, t.Context(), vb, in); err == nil {
		t.Fatal("a list that breaks off was merged")
	} else if member, _ := memberFailure(t, err); member != "os/a" {
		t.Fatalf("the fault names %q", member)
	}
	ctx, end := context.WithCancel(t.Context())
	defer end()
	vb.allowed, vb.x.Virtual = map[string]map[string]bool{}, endingFiles{files, end}
	var fault *memberError
	if _, err := mergeWithin(t, ctx, vb, in); !errors.Is(err, context.Canceled) || errors.As(err, &fault) {
		t.Fatalf("a build that ended: %v", err)
	}
}
