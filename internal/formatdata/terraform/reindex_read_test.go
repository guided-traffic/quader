package terraform

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// smallFiles is a blob store of small files by the first byte of their digest; a file it does not hold fails.
type smallFiles map[byte]string

func (f smallFiles) Open(_ context.Context, sha256 [32]byte, _ int64) (io.ReadCloser, error) {
	body, ok := f[sha256[0]]
	if !ok {
		return nil, errors.New("the object store does not answer")
	}
	return io.NopCloser(bytes.NewReader([]byte(body))), nil
}

// ReaderAt answers every module archive with the same zip, whose README is one line.
func (f smallFiles) ReaderAt(context.Context, []byte, int64) io.ReaderAt {
	return bytes.NewReader([]byte(f[0]))
}

func fileOf(b byte) *providerItem {
	sum := [32]byte{b}
	return &providerItem{TerraformProviderItemsAfterRow: q.TerraformProviderItemsAfterRow{Sha256: sum[:], Size: 1}}
}

// TestR_ARCH_019_AReindexStepReadsItsFilesBeforeItsTransaction: a step reads the files of whole versions in their order, up to its bound or
// to the first read that fails; the versions behind it say that they were not read, and a failure is told for its own file alone.
func TestR_ARCH_019_AReindexStepReadsItsFilesBeforeItsTransaction(t *testing.T) {
	needs := []providerNeeds{{sig: fileOf(1), manifest: fileOf(2)}, {}, {sig: fileOf(3)}, {sig: fileOf(4)}}
	for name, tt := range map[string]struct {
		blobs smallFiles
		limit int
		read  [4]bool
		err   bool // of the third version's file
	}{
		"within the bound":       {smallFiles{1: "a", 2: "b", 3: "c", 4: "d"}, 100, [4]bool{true, true, true, true}, false},
		"past the bound":         {smallFiles{1: "a", 2: "b", 3: "c", 4: "d"}, 1, [4]bool{true, true, false, false}, false},
		"a read that fails ends": {smallFiles{1: "a", 2: "b", 4: "d"}, 100, [4]bool{true, true, true, false}, true},
	} {
		t.Run(name, func(t *testing.T) {
			s := &Store{o: Options{Blobs: tt.blobs}}
			files := s.readProviders(t.Context(), needs, tt.limit)
			for i, n := range needs {
				if got := files.has(n); got != tt.read[i] {
					t.Errorf("version %d read: %t, want %t", i, got, tt.read[i])
				}
			}
			if _, _, err := files.small.of(needs[2].sig.Sha256); (err != nil) != tt.err {
				t.Errorf("the third version's file: %v, want a failure %t", err, tt.err)
			}
		})
	}
	t.Run("the modules' archives", func(t *testing.T) {
		var archive bytes.Buffer
		zw := zip.NewWriter(&archive)
		w, err := zw.Create("README.md")
		if err == nil {
			_, err = w.Write([]byte("# net"))
		}
		if err = errors.Join(err, zw.Close()); err != nil {
			t.Fatal(err)
		}
		s := &Store{o: Options{Ranges: smallFiles{0: archive.String()}}}
		list := make([]q.TerraformArchivesAfterRow, 2)
		for i, ver := range []string{"1.0.0", "1.1.0"} {
			list[i] = q.TerraformArchivesAfterRow{Path: "modules/acme/net/aws/" + ver + "/archive.zip", Sha256: fileOf(byte(i + 1)).Sha256, Size: int64(archive.Len())}
		}
		for limit, want := range map[int]bool{stepBytes: true, 1: false} {
			docs := s.moduleDocs(t.Context(), list, limit)
			if doc, ok, err := docs.of(list[0].Sha256); !ok || err != nil || doc.Readme.Text != "# net" {
				t.Errorf("the first archive: %+v %t %v", doc, ok, err)
			}
			if _, ok, _ := docs.of(list[1].Sha256); ok != want {
				t.Errorf("the second archive within %d bytes read: %t, want %t", limit, ok, want)
			}
		}
	})
}

// TestR_ARCH_019_ADocumentationArchiveWithoutRoomIsNotRefused (R-ARCH-005 step 4): an archive the reader refuses is a version without
// documentation; one the replica's memory has no room for now is the job's error, so its next attempt reads it. Unit tier, bytes.
func TestR_ARCH_019_ADocumentationArchiveWithoutRoomIsNotRefused(t *testing.T) {
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	err := tw.WriteHeader(&tar.Header{Name: "docs/index.md", Mode: 0o644, Size: 1})
	if err == nil {
		_, err = tw.Write([]byte("x"))
	}
	if err = errors.Join(err, tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	s := &Store{o: Options{Blobs: smallFiles{1: archive.String(), 2: "no archive"}}}
	room, full := formattest.WorkLedger{}, formattest.WorkLedger{Refuse: true}
	if set, err := s.readDocs(room.In(t.Context()), fileOf(1)); err != nil || set == nil || len(set.Pages) != 1 {
		t.Errorf("with room: %+v, %v", set, err)
	}
	if set, err := s.readDocs(full.In(t.Context()), fileOf(1)); !untrusted.NoRoom(err) || set != nil {
		t.Errorf("without room: %+v, %v, want server_busy", set, err)
	}
	if set, err := s.readDocs(room.In(t.Context()), fileOf(2)); err != nil || set != nil {
		t.Errorf("a file that is no archive: %+v, %v, want no documentation", set, err)
	}
}
