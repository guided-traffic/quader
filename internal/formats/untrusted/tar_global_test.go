package untrusted_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// gitArchive is a tar.gz as `git archive` writes it: a PAX global header with the commit first, then a directory and an executable file.
func gitArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range []tar.Header{
		{Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "0123abcd"}, Format: tar.FormatPAX},
		{Name: "repo-0123abcd/", Typeflag: tar.TypeDir, Mode: 0o775},
		{Name: "repo-0123abcd/run.sh", Typeflag: tar.TypeReg, Mode: 0o755, Size: 2},
	} {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			_, _ = tw.Write([]byte("x\n"))
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

// R-TF-017, Q-TF-65: with GlobalHeaders the PAX global header of `git archive` is passed over and counted against the entries, the
// other entries are handed out with their mode; without the option it is refused as an entry of an unsupported type.
func TestR_TF_017_APAXGlobalHeaderIsPassedOverWhenAdmitted(t *testing.T) {
	archive := gitArchive(t)
	tr := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}, untrusted.GlobalHeaders())
	var got []untrusted.Entry
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, e)
	}
	if len(got) != 2 || got[0].Name != "repo-0123abcd/" || !got[0].Dir || got[1].Name != "repo-0123abcd/run.sh" || got[1].Mode != 0o755 {
		t.Errorf("entries %+v, want the directory and the script with mode 755", got)
	}
	if tr.Entries() != 3 {
		t.Errorf("counted %d entries, want 3 with the global header", tr.Entries())
	}
	if _, err := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{Entries: 2}, untrusted.GlobalHeaders()).Next(); err != nil {
		t.Errorf("a bound of two entries refused the first: %v", err)
	}
	if _, err := untrusted.NewTarGz(context.Background(), bytes.NewReader(archive), untrusted.Limits{}).Next(); !untrusted.IsRefused(err) {
		t.Errorf("without the option: %v, want the global header refused", err)
	}
}
