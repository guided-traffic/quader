package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// R-ARCH-028: with StopBefore the walk ends at the first header the function names, as io.EOF; that entry, a hard link here, is not
// refused, because it is never handed out, and nothing after it is read. Without the option the same archive is refused at the link.
// Microseconds; an archive of three entries.
func TestR_ARCH_028_AWalkStopsBeforeAnEntryItNeverHandsOut(t *testing.T) {
	archive := tarGz(t, func(tw *tar.Writer) {
		file(t, tw, "info/index.json", "{}")
		symlink(t, tw, "share/LICENSE", "info/index.json", tar.TypeLink)
		file(t, tw, "share/a.txt", "a")
	})
	walk := func(opts ...untrusted.TarOption) ([]string, error) {
		tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.DefaultLimits(), opts...)
		var names []string
		for {
			e, err := tr.Next()
			if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
				return names, nil
			}
			if err != nil {
				return names, err
			}
			names = append(names, e.Name)
		}
	}
	names, err := walk(untrusted.StopBefore(func(name string) bool { return !strings.HasPrefix(name, "info/") }))
	if err != nil || strings.Join(names, ",") != "info/index.json" {
		t.Fatalf("with StopBefore: %v, %v", names, err)
	}
	if _, err := walk(); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), "hard link") {
		t.Fatalf("without it: %v", err)
	}
}

// R-ARCH-028: an empty source is refused as no gzipped archive, and the refusal is no io.EOF: a walk that ends at io.EOF would
// take an empty upload for an archive without entries. No data.
func TestR_ARCH_028_AnEmptySourceIsNoArchive(t *testing.T) {
	_, err := untrusted.NewTarGz(context.Background(), strings.NewReader(""), untrusted.DefaultLimits()).Next()
	if !untrusted.IsRefused(err) || errors.Is(err, io.EOF) {
		t.Fatalf("an empty source: %v", err)
	}
}
