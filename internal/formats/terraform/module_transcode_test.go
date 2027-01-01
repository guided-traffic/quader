package terraform

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_TF_017_ATarXzOrTarBz2IsStoredAsTarGz: a location's tar.xz or tar.bz2 is transcoded into the tar.gz that is stored, with the same
// entries (Q-TF-110); the fetched bytes are held to the location's checksum, and an archive that expands past the format's bound or
// declares a dictionary past the readers' (Q-ARCH-1560) is refused. Microseconds; the testdata module (bz2 made with bzip2 1.0.8 from module.tar.gz), under 1 KiB.
func TestR_TF_017_ATarXzOrTarBz2IsStoredAsTarGz(t *testing.T) {
	ctx := context.Background()
	l := Format{}.Descriptor().Limits
	tarball, err := gzip.NewReader(bytes.NewReader(fixture("module.tar.gz")))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(tarball)
	var xzBuf bytes.Buffer
	xw, _ := xz.NewWriter(&xzBuf)
	_, _ = xw.Write(plain)
	_ = xw.Close()
	// The one block's header, 12 bytes after the stream's, declares a dictionary of 4 GiB.
	huge := bytes.Clone(xzBuf.Bytes())
	huge[bytes.Index(huge[12:24], []byte{0x21, 1})+14] = 40
	binary.LittleEndian.PutUint32(huge[20:], crc32.ChecksumIEEE(huge[12:20]))
	want, err := tarNames(ctx, bytes.NewReader(fixture("module.tar.gz")), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	sumOf := func(b []byte) []byte { s := sha256.Sum256(b); return s[:] }
	for _, tc := range []struct {
		name   string
		body   []byte
		note   packing
		limits untrusted.Limits
		ok     bool
	}{
		{"tar.xz", xzBuf.Bytes(), packing{packed: packedXz}, l, true},
		{"tar.bz2 with its checksum", fixture("module.tar.bz2"), packing{packed: packedBzip2, sha256: sumOf(fixture("module.tar.bz2"))}, l, true},
		{"tar.bz2 with another checksum", fixture("module.tar.bz2"), packing{packed: packedBzip2, sha256: sumOf(plain)}, l, false},
		{"a tar.gz named tar.xz", fixture("module.tar.gz"), packing{packed: packedXz}, l, false},
		{"a tar.xz that declares a dictionary of 4 GiB", huge, packing{packed: packedXz}, l, false},
		{"past the bound", xzBuf.Bytes(), packing{packed: packedXz}, untrusted.Limits{UncompressedBytes: 512}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := transcode(ctx, bytes.NewReader(tc.body), &out, tc.note, tc.limits)
			if !tc.ok {
				if codeOf(err) != CodeInvalidArchive {
					t.Fatalf("%v, want %s", err, CodeInvalidArchive)
				}
				return
			}
			got, err := tarNames(ctx, &out, l, nil)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("%v %v, want the tar.gz of %v", got, err, want)
			}
		})
	}
}

// TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfATarXz: a memory guard without room for the decoder of a tar.xz ends the rewrite with its own
// refusal, which the fetch hands on, and not with a 502 that calls the archive invalid (architecture.md Q-ARCH-219300). Milliseconds; an
// archive under 1 KiB.
func TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfATarXz(t *testing.T) {
	var b bytes.Buffer
	xw, err := xz.NewWriter(&b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write(make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	read := func(l *formattest.WorkLedger) error {
		r := transcodeArchive(nil, l, io.NopCloser(bytes.NewReader(b.Bytes())), packing{packed: packedXz}, Format{}.Descriptor().Limits, transferPath)
		_, err := io.Copy(io.Discard, r)
		return err
	}
	var room formattest.WorkLedger
	if err := read(&room); err != nil || room.Charged == 0 || room.Held != 0 {
		t.Errorf("with room: %d bytes charged, %d held, %v", room.Charged, room.Held, err)
	}
	if err := read(&formattest.WorkLedger{Refuse: true}); !untrusted.NoRoom(err) {
		t.Errorf("without room: %v, want the guard's refusal", err)
	}
}

// TestR_TF_017_AnUnencryptedSourceIsMarkedOnTheVersion: a module fetched over HTTP without TLS carries rows.PropertyUnencryptedSource,
// which the version's details show (Q-TF-109); one fetched over HTTPS does not. Microseconds; the testdata module, 271 bytes.
func TestR_TF_017_AnUnencryptedSourceIsMarkedOnTheVersion(t *testing.T) {
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}
	for loc, want := range map[string]string{
		"http://cdn.example.com/net.tar.gz?checksum=sha256:" + hexSum(fixture("module.tar.gz")): "true",
		"https://cdn.example.com/net.tar.gz":                                                    "",
	} {
		o := hostOptions()
		o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
		o.Data.(*memStore).documents = map[string][]byte{LocationPath(moduleUpstreamPkg, "1.0.0"): locationDoc(loc)}
		h := formattest.NewHost(Format{}, o)
		ins, err := (remoteAdapter{}).InspectFill(context.Background(), fillContext(h), path, formattest.Spool(fixture("module.tar.gz")))
		if err != nil || ins.Properties[rows.PropertyUnencryptedSource] != want {
			t.Errorf("%s: %v %v, want the mark %q", loc, err, ins, want)
		}
	}
}

func hexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok && e != nil {
		return e.Code
	}
	return ""
}

// TestR_TF_017_ASourcesRefusalNamesWhy: a 401 or 403 of a module's archive or refs is the source's refusal, 502
// terraform_module_source_refused naming the access a private source needs and a Mercurial server without archives (Q-TF-110); a 401 of
// any other path is the registry's and left to the engine.
func TestR_TF_017_ASourcesRefusalNamesWhy(t *testing.T) {
	for p, want := range map[string]string{
		ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz): errs.CodeTerraformModuleSourceRefused,
		RefsPath(moduleUpstreamPkg, "1.0.0"):                  errs.CodeTerraformModuleSourceRefused,
		LocationPath(moduleUpstreamPkg, "1.0.0"):              "",
	} {
		r := (remoteAdapter{}).ReadRefusal(formats.Path{Path: p}, http.StatusForbidden, nil)
		if got := codeOf(r.Err); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}
