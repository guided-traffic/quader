package terraform

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

const (
	fixtureZip = "testdata/provider/terraform-provider-inventory_0.3.0_linux_amd64.zip"
	// fixtureH1 is the h1: hash Terraform 1.15.8 wrote for the fixture (testdata/provider/README.md).
	fixtureH1 = "h1:dg9xJDB72hAZpUub/ISvdj368WnsggZcvdwBWL2RSDM="
)

func TestR_TF_006_TheH1HashOfAProviderZipIsTerraforms(t *testing.T) {
	data, err := os.ReadFile(fixtureZip)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := inspectProviderZip(context.Background(), bytes.NewReader(data), int64(len(data)), "inventory")
	if err != nil {
		t.Fatal(err)
	}
	if facts.H1 != fixtureH1 || facts.Executable != "terraform-provider-inventory_v0.3.0" || facts.Files != 3 {
		t.Errorf("facts = %+v, want %s, the executable and 3 files", facts, fixtureH1)
	}
}

func TestR_TF_006_TheH1HashLeavesDirectoriesOutAndIgnoresTheOrder(t *testing.T) {
	a := h1File{Name: "b", SHA256: [32]byte{1}}
	b := h1File{Name: "a/x", SHA256: [32]byte{2}}
	if h1Hash([]h1File{a, b}) != h1Hash([]h1File{b, a}) {
		t.Error("the hash depends on the order of the files")
	}
	if h1Hash([]h1File{a, b}) == h1Hash([]h1File{a, b, {Name: "a"}}) {
		t.Error("an added name does not change the hash")
	}
}

// zipEntry is one entry of a crafted zip.
type zipEntry struct {
	name string
	body string
	mode fs.FileMode
}

func craftZip(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Store}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// declareSize sets the uncompressed size of the first entry in the central directory, so the archive declares more than it holds.
func declareSize(t *testing.T, data []byte, size uint32) []byte {
	t.Helper()
	out := bytes.Clone(data)
	i := bytes.LastIndex(out, []byte{'P', 'K', 1, 2})
	if i < 0 {
		t.Fatal("no central directory record")
	}
	binary.LittleEndian.PutUint32(out[i+24:], size)
	return out
}

func TestR_TF_006_ACraftedProviderZipIsRefused(t *testing.T) {
	const exe = "terraform-provider-inventory_v0.3.0"
	many := make([]zipEntry, 0, 65)
	for i := range 65 {
		many = append(many, zipEntry{name: exe + strings.Repeat("x", i)})
	}
	tests := []struct {
		name string
		data []byte
		want func(error) bool
		text string
	}{
		{"not a zip", []byte("#!/bin/sh\necho not a zip\n"), untrusted.IsRefused, "not a zip"},
		{"a symbolic link", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: "link", body: "/etc/passwd", mode: fs.ModeSymlink | 0o777}), untrusted.IsRefused, "link"},
		{"a parent segment", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: "../evil", body: "x"}), untrusted.IsRefused, "relative path"},
		{"an inner parent segment", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: "docs/../../evil", body: "x"}), untrusted.IsRefused, "relative path"},
		{"an absolute name", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: "/tmp/evil", body: "x"}), untrusted.IsRefused, "relative path"},
		{"a backslash", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: `..\evil`, body: "x"}), untrusted.IsRefused, "relative path"},
		{"a file below a file", craftZip(t, zipEntry{name: exe, body: "x"}, zipEntry{name: "a", body: "x"}, zipEntry{name: "a/b", body: "x"}), untrusted.IsRefused, "below the file"},
		{"the executable of another type", craftZip(t, zipEntry{name: "terraform-provider-other_v0.3.0", body: "x"}), untrusted.IsRefused, "terraform-provider-inventory"},
		{"the executable only in a directory", craftZip(t, zipEntry{name: "bin/" + exe, body: "x"}), untrusted.IsRefused, "at its root"},
		{"a directory named as the executable", craftZip(t, zipEntry{name: exe + "/"}, zipEntry{name: exe + "/x", body: "x"}), untrusted.IsRefused, "at its root"},
		{"more entries than the bound", craftZip(t, many...), untrusted.IsTooLarge, "more than 64 entries"},
		{"a declared size above the bound", declareSize(t, craftZip(t, zipEntry{name: exe, body: "x"}), 3<<30), untrusted.IsTooLarge, "unpacks to more than"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := inspectProviderZip(context.Background(), bytes.NewReader(tc.data), int64(len(tc.data)), "inventory")
			if !tc.want(err) || !strings.Contains(err.Error(), tc.text) {
				t.Errorf("inspectProviderZip = %v, want a refusal naming %q", err, tc.text)
			}
		})
	}
}
