package untrusted_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// A pass outside Inspect declares limits above the defaults of R-ARCH-028 (R-VULN-004 step 3: 1,000,000 entries, 4 GiB):
// NewZipDeclared uses them as given, and refuses a limit that is not finite.
func TestR_ARCH_028_ZipDeclaredLimits(t *testing.T) {
	ctx := context.Background()
	names := make([]string, 0, 12)
	for i := range 12 {
		names = append(names, string(rune('a'+i))+".json")
	}
	data := buildZip(t, names...)
	small := untrusted.Limits{Entries: 5, UncompressedBytes: 1 << 20, Ratio: 100, StreamBytes: 1 << 20, ManifestEntryBytes: 1 << 10}
	if _, err := untrusted.NewZipDeclared(ctx, bytes.NewReader(data), int64(len(data)), small); !untrusted.IsTooLarge(err) {
		t.Fatalf("12 entries against a limit of 5: %v, want too large", err)
	}
	wide := untrusted.Limits{Entries: 1_000_000, UncompressedBytes: 4 << 30, Ratio: 100, StreamBytes: 4 << 30, ManifestEntryBytes: 1 << 20}
	z, err := untrusted.NewZipDeclared(ctx, bytes.NewReader(data), int64(len(data)), wide)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(z.Entries()); got != 12 {
		t.Fatalf("entries = %d", got)
	}
	if _, err := z.ReadEntry(z.Entries()[0], 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := untrusted.NewZipDeclared(ctx, bytes.NewReader(data), int64(len(data)), untrusted.Limits{Entries: 10}); err == nil {
		t.Fatal("an unset limit was accepted")
	}
	// The names are 6 bytes each. A pass that declares no bound of them keeps the default's.
	wide.NameBytes = 12 * 6
	if _, err := untrusted.NewZipDeclared(ctx, bytes.NewReader(data), int64(len(data)), wide); err != nil {
		t.Fatalf("names of as many bytes as declared: %v", err)
	}
	wide.NameBytes--
	if _, err := untrusted.NewZipDeclared(ctx, bytes.NewReader(data), int64(len(data)), wide); !untrusted.IsTooLarge(err) ||
		!strings.Contains(err.Error(), "the entry names are larger than 71 bytes") {
		t.Fatalf("a byte more than declared: %v, want too large", err)
	}
	if got := untrusted.DefaultLimits().Tighten(untrusted.Limits{NameBytes: 1 << 30}).NameBytes; got != 16<<20 {
		t.Fatalf("a pass within the defaults takes %d bytes of names, want 16 MiB", got)
	}
}

// R-ARCH-028: a zip's names are counted as the archive holds them, every byte of them, since the reader keeps them so: "./" before a name
// and the slash a folder ends in count too. Unit, a zip of three empty entries.
func TestR_ARCH_028_AZipsNamesAreCountedAsTheArchiveHoldsThem(t *testing.T) {
	data := buildZip(t, "././././x", "d/", "y") // 9, 2 and 1 bytes
	l := untrusted.DefaultLimits()
	for bound, fits := range map[int64]bool{12: true, 11: false} {
		l.NameBytes = bound
		z, err := untrusted.NewZipDeclared(t.Context(), bytes.NewReader(data), int64(len(data)), l)
		if fits != (err == nil) || !fits && !untrusted.IsTooLarge(err) {
			t.Errorf("12 bytes of names within %d: %v", bound, err)
		}
		if err == nil {
			z.Close()
		}
	}
}
