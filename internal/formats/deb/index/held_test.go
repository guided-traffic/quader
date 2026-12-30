package index

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/formats/membertag"
)

// TestR_DEB_025_TheMergeKeepsAHeldParagraphAndDropsOneWhosePoolFileIsGone: after the members' current paragraphs, the previous merged
// index gives back, unchanged, the paragraph of a remote member's file that no member lists now and that the member still holds; one
// whose file the member no longer holds, one a member lists again, one of a member the build does not admit and one that names no member
// path stay out (Q-REPO-494). Data: six paragraphs of a few lines.
func TestR_DEB_025_TheMergeKeepsAHeldParagraphAndDropsOneWhosePoolFileIsGone(t *testing.T) {
	held := para("hello", "1.0", "amd64", "members/"+tagRemote+"/pool/main/h/hello/hello_1.0_amd64.deb")
	prev := strings.Join([]string{
		held,
		para("hello", "1.1", "amd64", "members/"+tagRemote+"/pool/main/h/hello/hello_1.1_amd64.deb"), // the cache lost the file
		para("hello", "2.0", "amd64", "members/"+tagRemote+"/pool/main/h/hello/hello_2.0_amd64.deb"), // the upstream lists it again
		para("tool", "1.0", "amd64", "members/"+tagLocal+"/pool/t/tool/tool_1.0_amd64.deb"),          // a local member's: not held
		para("stray", "1.0", "amd64", "pool/s/stray/stray_1.0_amd64.deb"),                            // no member path
		para("left", "1.0", "amd64", "members/"+membertag.Of(3)+"/pool/l/left/left_1.0_amd64.deb"),   // a member that left
	}, "\n")
	seen := NewSeen(0)
	var out Plain
	if _, err := MergeMember(context.Background(), &out, seen, tagRemote, strings.NewReader(para("hello", "2.0", "amd64", "pool/main/h/hello/hello_2.0_amd64.deb")), keepAll, nil); err != nil {
		t.Fatal(err)
	}
	var asked []string
	keep := func(member, _, _ string) bool { return member == tagRemote }
	holds := func(batch []HeldCandidate) ([]bool, error) {
		live := make([]bool, len(batch))
		for i, c := range batch {
			asked = append(asked, c.File.Path)
			live[i] = c.File.Path != "pool/main/h/hello/hello_1.1_amd64.deb" && c.File.SHA256 == strings.Repeat("a", 64)
		}
		return live, nil
	}
	got, err := MergeHeld(context.Background(), &out, seen, strings.NewReader(prev), keep, holds, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"pool/main/h/hello/hello_1.0_amd64.deb", "pool/main/h/hello/hello_1.1_amd64.deb"}; strings.Join(asked, " ") != strings.Join(want, " ") {
		t.Errorf("asked about %v, want %v: a paragraph listed now or of a member not admitted is not asked about", asked, want)
	}
	if len(got) != 1 || len(got[tagRemote]) != 1 || got[tagRemote][0].Path != "pool/main/h/hello/hello_1.0_amd64.deb" {
		t.Errorf("held files %+v, want hello 1.0 of debian", got)
	}
	var versions []string
	rd := control.NewReader(bytes.NewReader(out.Bytes()), false)
	for {
		p, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		versions = append(versions, p.Value("Package")+" "+p.Value("Version"))
	}
	if strings.Join(versions, ", ") != "hello 2.0, hello 1.0" {
		t.Errorf("merged index lists %v, want the current hello 2.0, then the held hello 1.0", versions)
	}
	if !strings.HasSuffix(string(out.Bytes()), held) {
		t.Errorf("the held paragraph is not written unchanged:\n%s", out.Bytes())
	}
}

// TestR_DEB_025_TheMergeListsARecordedFileNoMemberListsNow: a virtual repository that never listed a remote member's file (created, or
// the member added, after the upstream dropped it) lists it from the record of the cache (Q-DEB-13): the file's control paragraph, the
// member path as Filename and the Size, MD5sum and SHA256 of the stored file, after what the members list now. A version a member lists
// now, a second record of a kept version, a path that leaves the member and a paragraph outside the grammar stay out. Data: five control
// paragraphs of a few lines.
func TestR_DEB_025_TheMergeListsARecordedFileNoMemberListsNow(t *testing.T) {
	sum, md5 := strings.Repeat("b", 64), strings.Repeat("c", 32)
	ctl := func(version string) string {
		// The stored control paragraph; a Filename or Size in it is not the file's and is replaced.
		return "Package: hello\nVersion: " + version + "\nArchitecture: amd64\nDepends: libc6\nFilename: elsewhere.deb\nSize: 9\nDescription: greets\n"
	}
	files := []rows.RecordedFile{
		{ItemID: 1, Path: "pool/main/h/hello/hello_1.0_amd64.deb", Control: ctl("1.0"), Size: 42, MD5: md5, SHA256: sum},
		{ItemID: 2, Path: "pool/main/h/hello/hello_2.0_amd64.deb", Control: ctl("2.0"), Size: 43, MD5: md5, SHA256: sum}, // listed now
		{ItemID: 3, Path: "pool/main/h/hello/hello_1.0_amd64.deb", Control: ctl("1.0"), Size: 42, MD5: md5, SHA256: sum}, // kept once
		{ItemID: 4, Path: "pool/../../etc/hello_1.1_amd64.deb", Control: ctl("1.1"), Size: 42, MD5: md5, SHA256: sum},    // leaves the member
		{ItemID: 5, Path: "pool/main/h/hello/hello_1.2_amd64.deb", Control: "Package: Hello!\nVersion: 1.2\nArchitecture: amd64\n", Size: 1, MD5: md5, SHA256: sum},
	}
	seen := NewSeen(0)
	var out Plain
	if _, err := MergeMember(context.Background(), &out, seen, tagRemote, strings.NewReader(para("hello", "2.0", "amd64", "pool/main/h/hello/hello_2.0_amd64.deb")), keepAll, nil); err != nil {
		t.Fatal(err)
	}
	kept, err := MergeRecorded(&out, seen, tagRemote, files, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0] != (rows.HeldFile{Path: "pool/main/h/hello/hello_1.0_amd64.deb", SHA256: sum}) {
		t.Fatalf("kept %+v, want hello 1.0 of debian once", kept)
	}
	ps := paragraphs(t, out.Bytes())
	if len(ps) != 2 || ps[0].Value("Version") != "2.0" || ps[1].Value("Version") != "1.0" {
		t.Fatalf("merged index lists %d paragraphs, want the current hello 2.0, then the recorded hello 1.0:\n%s", len(ps), out.Bytes())
	}
	for field, want := range map[string]string{
		"Filename": "members/" + tagRemote + "/pool/main/h/hello/hello_1.0_amd64.deb", "Size": "42", "MD5sum": md5, "SHA256": sum,
		"Depends": "libc6", "Description": "greets",
	} {
		if v := ps[1].Value(field); v != want {
			t.Errorf("%s = %q, want %q", field, v, want)
		}
	}
}
