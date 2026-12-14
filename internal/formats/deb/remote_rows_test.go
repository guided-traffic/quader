package deb

import (
	"context"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_STOR_045_ARemovedIndexCopyTakesTheRowsOfItsIndex: the copies of an index the cache cleanup removes ask the data port to drop
// the rows of their index (storage.md R-STOR-045, Q-STOR-787, Q-STOR-788): a metadata entry of a Packages or English translation
// index by the index's path without its compression, a SHA-256 by-hash file by its directory and digest, a SHA-512 by-hash file by its
// directory and the SHA-256 of its stored bytes (formats/debian.md Q-DEB-165), a flat directory's and the flat root's ("") as well
// (Q-DEB-162). A release document, a patch index, another language's translation, a SHA-512 by-hash file whose removal names no SHA-256
// and a package file name no index's rows and drop nothing. Whether another stored copy keeps the rows is the SQL's
// (test/integration/debremote). Unit tier against the twin, no data.
func TestR_STOR_045_ARemovedIndexCopyTakesTheRowsOfItsIndex(t *testing.T) {
	ctx := context.Background()
	repo := formats.RepoRef{ID: 3, Class: formats.Remote, Format: ID}
	twin := newTwin()
	port := twinPort{twinStore: twin}
	rd, ok := New().Remote().(formats.DocumentRowsDropper)
	if !ok {
		t.Fatal("the remote adapter has no DocumentRowsDropper")
	}
	docs := []formats.RemovedDocument{}
	for _, p := range []string{
		"dists/stable/InRelease", "dists/stable/main/binary-amd64/Packages.xz", "dists/stable/main/i18n/Translation-en.bz2",
		"dists/stable/main/i18n/Translation-de.bz2", "dists/stable/main/binary-amd64/Packages.diff/Index", "Packages",
	} {
		docs = append(docs, formats.RemovedDocument{Path: formats.Path{Path: p}})
	}
	if err := rd.DropDocumentRows(ctx, nil, formats.RemovedDocuments{Repo: repo, Documents: docs, Data: port}); err != nil {
		t.Fatal(err)
	}
	want := []rows.RemovedIndex{
		{Base: "dists/stable/main/binary-amd64/Packages"}, {Base: "dists/stable/main/i18n/Translation-en"}, {Base: "Packages"},
	}
	if !slices.Equal(twin.Dropped, want) {
		t.Fatalf("the removed documents dropped %+v, want %+v", twin.Dropped, want)
	}

	twin.Dropped = nil
	sha256Hex, sha512Hex := strings.Repeat("ab", 32), strings.Repeat("cd", 64)
	stored := [32]byte{9, 9, 9}
	items := []formats.RemovedItem{}
	for i, p := range []string{
		"dists/stable/main/binary-amd64/by-hash/SHA256/" + sha256Hex, "dists/stable/main/binary-amd64/by-hash/SHA512/" + sha512Hex,
		"pool/main/h/hello/hello_1.0_amd64.deb", "binary/by-hash/SHA256/" + sha256Hex, "by-hash/SHA256/" + sha256Hex,
		"by-hash/SHA512/" + sha512Hex, "dists/stable/main/i18n/by-hash/SHA512/" + sha512Hex,
	} {
		it := formats.RemovedItem{Item: formats.ItemRef{ID: int64(i + 1), Path: p}}
		if strings.Contains(p, "/SHA512/") && !strings.Contains(p, "/i18n/") {
			it.SHA256 = stored[:]
		}
		items = append(items, it)
	}
	if err := New().OnItemsRemoved(ctx, nil, formats.ItemsEvent{Repo: repo, Items: items, Reason: "delete", Data: port}); err != nil {
		t.Fatal(err)
	}
	var sum [32]byte
	if _, err := hex.Decode(sum[:], []byte(sha256Hex)); err != nil {
		t.Fatal(err)
	}
	want = []rows.RemovedIndex{
		{Folder: "dists/stable/main/binary-amd64", SHA256: sum},
		{Folder: "dists/stable/main/binary-amd64", SHA256: stored},
		{Folder: "binary", SHA256: sum},
		{Folder: "", SHA256: sum},
		{Folder: "", SHA256: stored},
	}
	if !slices.Equal(twin.Dropped, want) {
		t.Fatalf("the removed files dropped %+v, want %+v", twin.Dropped, want)
	}
}
