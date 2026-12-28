package apk

import (
	"bytes"
	"crypto"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
)

// The merge of a virtual repository's directory (merge.go): which member wins a name and version, what a member's part lets in, and
// which key signs the result. The members' files are made in memory; no package file is read.

const mergeDir = "v3.25/main/x86_64"

// virtualSigner is the virtual repository's key in these tests: otherKey, which no member signs with.
func virtualSigner() []dirindex.Signer {
	return []dirindex.Signer{{KeyName: "apk-virtual-00000000.rsa.pub", Key: otherKey()}}
}

// readIndex opens and decodes an index file, whoever signed it.
func readIndex(doc []byte, v3 bool) (*indexFile, error) {
	f, err := openIndex(doc, v3, indexLimits, nil)
	if err != nil {
		return nil, err
	}
	return f.decode(nil)
}

// frameOf is the frame a decoded index came in.
func frameOf(f *indexFile) *indexFrame {
	if f.v3 != nil {
		return &indexFrame{v3: f.v3.Frame}
	}
	return &indexFrame{v2: f.v2.Frame}
}

// memberFiles reads a member's two files of the family; nil bytes leave a file out.
func memberFiles(t *testing.T, v2, v3 []byte) []*indexFile {
	t.Helper()
	out := make([]*indexFile, 2)
	for j, doc := range [][]byte{v2, v3} {
		if doc == nil {
			continue
		}
		f, err := readIndex(doc, j == 1)
		if err != nil {
			t.Fatalf("member file %d: %v", j, err)
		}
		out[j] = f
	}
	return out
}

// mergedEntries reads a merged file back and verifies it with the virtual repository's key, never with a member's; the entries are
// sorted, as a written index sorts them.
func mergedEntries(t *testing.T, doc []byte, v3 bool) (*indexFile, []string) {
	t.Helper()
	f, err := readIndex(doc, v3)
	if err != nil {
		t.Fatalf("the merged file does not read: %v", err)
	}
	virtualKeys, err := keysOf(keyMember(otherKey()))
	if err != nil {
		t.Fatal(err)
	}
	memberKeys, err := keysOf(keyMember(upstreamKey()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := frameOf(f).verify(virtualKeys); err != nil {
		t.Errorf("the virtual repository's key does not verify the merged file: %v", err)
	}
	if _, err := frameOf(f).verify(memberKeys); err == nil {
		t.Error("a member's key verifies the merged file")
	}
	var names []string
	for _, e := range f.entries() {
		names = append(names, e.Name+"-"+e.Version+"@"+string(e.Hash[:2]))
	}
	slices.Sort(names)
	return f, names
}

// TestR_APK_018_TheFirstMemberWinsANameAndVersionInBothIndexes: libfoo 1.0-r0 of both members is listed once, with the first member's
// identity, in both files, and a package only the second member's v2 index lists is listed from it; the files are written anew with the
// virtual repository's description and signed with its key.
func TestR_APK_018_TheFirstMemberWinsANameAndVersionInBothIndexes(t *testing.T) {
	foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	other := foo
	other.info.Hash = slices.Repeat([]byte{'B'}, len(foo.info.Hash))
	foo.info.Hash = slices.Repeat([]byte{'A'}, len(foo.info.Hash))
	bar := newRemotePkg("libbar", "1.0-r0", "x86_64")
	parts := []mergePart{
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), foo), indexV3(upstreamKey(), foo))},
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), other, bar), indexV3(upstreamKey(), other))},
	}
	mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), parts, virtualSigner(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if mg.winners[entryKey("libfoo", "1.0-r0")] != 0 || mg.winners[entryKey("libbar", "1.0-r0")] != 1 {
		t.Errorf("winners = %v, want libfoo from the first member and libbar from the second", mg.winners)
	}
	v2, names2 := mergedEntries(t, mg.files[0], false)
	if want := []string{"libbar-1.0-r0@" + string(bar.info.Hash[:2]), "libfoo-1.0-r0@AA"}; !slices.Equal(names2, want) {
		t.Errorf("APKINDEX.tar.gz lists %q, want %q", names2, want)
	}
	v3, names3 := mergedEntries(t, mg.files[1], true)
	if want := []string{"libfoo-1.0-r0@AA"}; !slices.Equal(names3, want) {
		t.Errorf("Packages.adb lists %q, want %q", names3, want)
	}
	if v2.v2.Description != "acme/apk-virtual "+mergeDir || v3.v3.Description != "acme/apk-virtual "+mergeDir {
		t.Errorf("descriptions %q and %q, want the virtual repository's", v2.v2.Description, v3.v3.Description)
	}
}

// TestR_APK_018_WhatAMemberLetsInIsAllItListsForTheMerge: a name a claim keeps from the second member is not listed from it, though it
// holds a higher version than the first, and the first member's lower version is.
func TestR_APK_018_WhatAMemberLetsInIsAllItListsForTheMerge(t *testing.T) {
	mine := newRemotePkg("libbar", "0.9-r0", "x86_64")
	theirs := newRemotePkg("libbar", "1.0-r0", "x86_64")
	tool := newRemotePkg("tool", "2.0-r0", "x86_64")
	claimed := func(e apkfile.Info) bool { return e.Name != "libbar" }
	parts := []mergePart{
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), mine), nil)},
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), theirs, tool), nil), keep: claimed},
	}
	mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), parts, virtualSigner(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, names := mergedEntries(t, mg.files[0], false)
	want := []string{"libbar-0.9-r0@" + string(mine.info.Hash[:2]), "tool-2.0-r0@" + string(tool.info.Hash[:2])}
	if !slices.Equal(names, want) {
		t.Errorf("APKINDEX.tar.gz lists %q, want %q", names, want)
	}
	if _, ok := mg.winners[entryKey("libbar", "1.0-r0")]; ok {
		t.Error("the claimed name's version of the second member won")
	}
	if mg.files[1] != nil {
		t.Error("a Packages.adb no member has was written")
	}
}

// TestR_APK_018_OneMembersIndexIsSignedAgainByteForByte: when one member alone has a file and every entry of it won, the file is its
// own, signed again with the virtual repository's key: the upstream's description and index stay as they were.
func TestR_APK_018_OneMembersIndexIsSignedAgainByteForByte(t *testing.T) {
	tool := newRemotePkg("tool", "2.0-r0", "x86_64")
	member := memberFiles(t, indexV2("x86_64", upstreamKey(), tool), indexV3(upstreamKey(), tool))
	parts := []mergePart{{files: []*indexFile{nil, nil}}, {files: member}}
	mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), parts, virtualSigner(), nil)
	if err != nil {
		t.Fatal(err)
	}
	v2, _ := mergedEntries(t, mg.files[0], false)
	if v2.v2.Description != "fake upstream" || v2.v2.Signed.SHA256 == nil || !bytes.Equal(v2.v2.Signed.SHA256, member[0].v2.Signed.SHA256) {
		t.Errorf("the v2 index member changed: %q", v2.v2.Description)
	}
	v3, _ := mergedEntries(t, mg.files[1], true)
	if v3.v3.Description != "fake upstream" {
		t.Errorf("the v3 index was written anew: %q", v3.v3.Description)
	}
}

// TestR_APK_018_AnEntryOfAnotherPkgnameSpecIsLeftOutOfPackagesAdb: apk fetches every entry of a Packages.adb by its one pkgname-spec,
// so a second member's entry placed by another spec is left out of the merged Packages.adb; its v2 entry stays and the package stays
// the second member's.
func TestR_APK_018_AnEntryOfAnotherPkgnameSpecIsLeftOutOfPackagesAdb(t *testing.T) {
	foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	bar := newRemotePkg("libbar", "1.0-r0", "x86_64")
	var placed bytes.Buffer
	doc := adb.IndexDoc{Description: "fake upstream", PkgnameSpec: "${arch}/${name}-${version}.apk", Packages: infosOf([]remotePkg{bar})}
	if err := adb.WriteIndex(&placed, doc, []crypto.Signer{upstreamKey()}); err != nil {
		t.Fatal(err)
	}
	parts := []mergePart{
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), foo), indexV3(upstreamKey(), foo))},
		{files: memberFiles(t, indexV2("x86_64", upstreamKey(), bar), placed.Bytes())},
	}
	mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), parts, virtualSigner(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, names3 := mergedEntries(t, mg.files[1], true)
	if len(names3) != 1 || mg.dropped != 1 {
		t.Errorf("Packages.adb lists %q and dropped %d, want libfoo alone and one dropped", names3, mg.dropped)
	}
	_, names2 := mergedEntries(t, mg.files[0], false)
	if len(names2) != 2 || mg.winners[entryKey("libbar", "1.0-r0")] != 1 {
		t.Errorf("APKINDEX.tar.gz lists %q and winners are %v, want both and libbar from the second member", names2, mg.winners)
	}
}

// TestR_APK_018_AMergedV2IndexHoldsNoLineLongerThanApkReads: an entry of a member with such a line is left out of the merged v2 index and
// counted, the other packages stay; one member's file with a long line is written anew and not signed again. Unit tier, 130 KB in memory.
func TestR_APK_018_AMergedV2IndexHoldsNoLineLongerThanApkReads(t *testing.T) {
	foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	long := newRemotePkg("liblong", "1.0-r0", "x86_64")
	long.info.Description = strings.Repeat("x", apkindex.MaxLineBytes)
	alone := memberFiles(t, indexV2("x86_64", upstreamKey(), foo), nil)
	alone[0].v2.LongLines = true // as of a list the upstream wrote on one line
	for name, c := range map[string]struct {
		parts   []mergePart
		dropped int
	}{
		"an entry": {[]mergePart{
			{files: memberFiles(t, indexV2("x86_64", upstreamKey(), foo), nil)},
			{files: memberFiles(t, indexV2("x86_64", upstreamKey(), long), nil)},
		}, 1},
		"a list": {[]mergePart{{files: alone}}, 0},
	} {
		mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, indexFamily(IndexV2), c.parts, virtualSigner(), nil)
		if err != nil {
			t.Fatal(err)
		}
		f, names := mergedEntries(t, mg.files[0], false)
		if len(names) != 1 || f.v2.LongLines || mg.dropped != c.dropped || f.v2.Description != "acme/apk-virtual "+mergeDir {
			t.Errorf("%s: APKINDEX.tar.gz lists %q, long lines %t, %d dropped", name, names, f.v2.LongLines, mg.dropped)
		}
	}
}

// TestR_APK_018_AMergedPackagesAdbPastItsFormatIsRefusedAlone: the members' packages together pass what one Packages.adb holds, here
// lowered to what one of them takes. That file alone is marked; APKINDEX.tar.gz lists both packages and both have a member to be fetched
// from. Unit tier, two entries.
func TestR_APK_018_AMergedPackagesAdbPastItsFormatIsRefusedAlone(t *testing.T) {
	product := maxMergedV3
	t.Cleanup(func() { maxMergedV3 = product })
	foo, bar := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "1.0-r0", "x86_64")
	size, _, err := adb.EntrySize(foo.info)
	if err != nil {
		t.Fatal(err)
	}
	maxMergedV3 = int(size) + 100
	member := func(p remotePkg) mergePart {
		return mergePart{files: memberFiles(t, indexV2("x86_64", upstreamKey(), p), indexV3(upstreamKey(), p))}
	}
	family := indexFamily(IndexV3)
	mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, family, []mergePart{member(foo), member(bar)}, virtualSigner(), nil)
	if err != nil {
		t.Fatalf("the merge of the directory fails for one file: %v", err)
	}
	if !slices.Equal(mg.tooLarge, []bool{false, true}) || mg.files[1] != nil || len(mg.winners) != 2 {
		t.Fatalf("too large = %v, a Packages.adb of %d bytes, winners %v", mg.tooLarge, len(mg.files[1]), mg.winners)
	}
	if _, names := mergedEntries(t, mg.files[0], false); len(names) != 2 {
		t.Errorf("APKINDEX.tar.gz lists %q, want both packages", names)
	}

	// Without the second package the file is written.
	mg, err = mergeDirectory(t.Context(), "acme/apk-virtual "+mergeDir, mergeDir, family, []mergePart{member(foo), member(foo)}, virtualSigner(), nil)
	if err != nil || mg.tooLarge[1] || mg.files[1] == nil {
		t.Errorf("a Packages.adb within the bound: %v, too large %v", err, mg.tooLarge)
	}
}

// TestR_APK_018_AChangedMergeIsDatedAfterThePrevious: apk compares If-Modified-Since in whole seconds, so a merge whose bytes changed
// within the second of the previous one is dated a second after it; the same bytes made again keep their date (Q-APK-47).
func TestR_APK_018_AChangedMergeIsDatedAfterThePrevious(t *testing.T) {
	var b stampBook
	now := time.Date(2026, 12, 17, 12, 0, 0, 200e6, time.UTC)
	first := b.date("1@d@x", [][]byte{[]byte("a"), nil}, now)
	if same := b.date("1@d@x", [][]byte{[]byte("a"), nil}, now.Add(3*time.Second)); !same.Equal(first) {
		t.Errorf("the same bytes are dated %v, want %v", same, first)
	}
	changed := b.date("1@d@x", [][]byte{[]byte("b"), nil}, now.Add(500*time.Millisecond))
	if want := first.Add(time.Second); !changed.Equal(want) {
		t.Errorf("a change in the same second is dated %v, want %v", changed, want)
	}
	if other := b.date("1@d@x", [][]byte{[]byte("b"), {}}, now); !other.After(changed) {
		t.Errorf("a file that appeared is dated %v, not after %v", other, changed)
	}
}

// TestR_APK_018_AnOpenWrtFeedIsMergedAlone: OpenWrt's packages.adb is a family of its own (Q-APK-46): two members' feeds signed with
// an ECDSA P-256 key are merged into one packages.adb at OpenWrt's path, and one member's feed alone is signed again byte for byte; the
// virtual repository's key verifies both, the upstream's ECDSA key neither.
func TestR_APK_018_AnOpenWrtFeedIsMergedAlone(t *testing.T) {
	pkgs := openwrtPkgs(t)
	family := indexFamily(IndexOpenWrt)
	if !slices.Equal(family, []string{IndexOpenWrt}) {
		t.Fatalf("the family of packages.adb is %v", family)
	}
	feed := func(p ...remotePkg) []*indexFile {
		f, err := readIndex(openwrtIndex(t, p), true)
		if err != nil {
			t.Fatal(err)
		}
		return []*indexFile{f}
	}
	upstream, err := keysOf(ecdsaMember(openwrtKey()))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		parts       []mergePart
		names       int
		description string
	}{
		"two members":      {[]mergePart{{files: feed(pkgs[0])}, {files: feed(pkgs[1])}}, 2, "acme/apk-virtual " + openwrtFeed},
		"one member alone": {[]mergePart{{files: []*indexFile{nil}}, {files: feed(pkgs...)}}, 2, "OpenWrt base"},
	} {
		mg, err := mergeDirectory(t.Context(), "acme/apk-virtual "+openwrtFeed, openwrtFeed, family, c.parts, virtualSigner(), nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		f, names := mergedEntries(t, mg.files[0], true)
		if len(names) != c.names || f.v3.Description != c.description {
			t.Errorf("%s: packages.adb lists %q described %q, want %d described %q", name, names, f.v3.Description, c.names, c.description)
		}
		if _, err := frameOf(f).verify(upstream); err == nil {
			t.Errorf("%s: the upstream's ECDSA key verifies the merged feed", name)
		}
	}
}
