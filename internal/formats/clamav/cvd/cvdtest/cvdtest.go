// Package cvdtest builds ClamAV definition containers of a few hundred bytes for the tests (formats/clamav.md R-CLAMAV-009): ClamAV's
// header of 512 bytes with every field, the MD5 of the archive in field 6, and a gzip of a tar that holds the database's index
// (<db>.info, "name:size:sha256" per member) and the members; and the .cld freshclam writes after differences ([Local]). No test needs ClamAV's real databases, which no test may download
// (Q-MAL-90). The signature field holds what the caller passes, or with Signed the signature of the tests' Key: the containers verify
// against no key of ClamAV's.
package cvdtest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/md5" //nolint:gosec // the header's field 6 is the MD5 of the archive, ClamAV's legacy check; nothing here relies on it for security
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Member is one file of a container's archive.
type Member struct {
	Name string
	Body []byte
}

// Options are the fields of a container's header beside its database and version.
type Options struct {
	BuiltAt            time.Time
	Signatures         int
	FunctionalityLevel int
	Builder            string
	// DSig is field 7, the signature over the MD5; "X" when empty.
	DSig string
	// NoIndex leaves the member <db>.info out of the archive.
	NoIndex bool
}

// Container returns a container of the database db at version: the header, then the gzip of a tar holding <db>.info and the members.
func Container(db string, version int, o Options, members ...Member) []byte {
	archive := Archive(db, version, o, members...)
	return append(Header(db, version, o, archive), archive...)
}

// Archive is the archive of a container: the bytes after its header.
func Archive(db string, version int, o Options, members ...Member) []byte {
	o = defaults(o)
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	files := members
	if !o.NoIndex {
		files = append([]Member{{Name: db + ".info", Body: []byte(Index(version, o, members...) + "DSIG:X\n")}}, members...)
	}
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	for _, f := range files {
		_ = tw.WriteHeader(&tar.Header{Name: f.Name, Mode: 0o644, Size: int64(len(f.Body)), Format: tar.FormatUSTAR, ModTime: o.BuiltAt})
		_, _ = tw.Write(f.Body)
	}
	_ = tw.Close()
	return gzipped(tarBuf.Bytes())
}

// Index is a container's index (<db>.info) up to its DSIG line: the header's copy, whose MD5 and signature are X, and
// "name:size:sha256" per member, in the order given.
func Index(version int, o Options, members ...Member) string {
	o = defaults(o)
	var idx strings.Builder
	fmt.Fprintf(&idx, "ClamAV-VDB:%s:%d:%d:%d:X:X:%s:%d\n", o.BuiltAt.UTC().Format("02 Jan 2006 15-04 -0700"), version, o.Signatures,
		o.FunctionalityLevel, o.Builder, o.BuiltAt.Unix())
	for _, m := range members {
		sum := sha256.Sum256(m.Body)
		fmt.Fprintf(&idx, "%s:%d:%s\n", m.Name, len(m.Body), hex.EncodeToString(sum[:]))
	}
	return idx.String()
}

// Local returns the .cld of the database db at version as freshclam writes it after differences (libfreshclam buildcld, ClamAV 1.5.5):
// the header is the first line of the index padded with spaces to 512 bytes, so it names no MD5 and no signature; the archive is a tar
// in libclamav's own shape (tar_addfile: a header block with the name, the size and the checksum only, no end blocks) of COPYING, the
// index and the members, gzip-compressed with compressed (CompressLocalDatabase yes) and plain otherwise, freshclam's default. The
// index's DSIG line holds dsig, "X" when it is empty.
func Local(db string, version int, o Options, compressed bool, dsig string, members ...Member) []byte {
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	if dsig == "" {
		dsig = "X"
	}
	idx := Index(version, o, members...)
	files := append([]Member{
		{Name: "COPYING", Body: []byte("The tests' database of a few signatures.\n")},
		{Name: db + ".info", Body: []byte(idx + "DSIG:" + dsig + "\n")},
	}, members...)
	return local(idx[:strings.IndexByte(idx, '\n')], compressed, files)
}

// local is a .cld of the files in their order behind the header line padded to 512 bytes.
func local(headerLine string, compressed bool, files []Member) []byte {
	var archive bytes.Buffer
	for _, f := range files {
		hdr := make([]byte, 512)
		copy(hdr[:99], f.Name)
		copy(hdr[124:135], strconv.FormatInt(int64(len(f.Body)), 8))
		sum := 0
		for _, c := range hdr {
			sum += int(c)
		}
		copy(hdr[148:155], fmt.Sprintf("%06o", sum+256))
		archive.Write(hdr)
		archive.Write(f.Body)
		if r := len(f.Body) % 512; r != 0 {
			archive.Write(make([]byte, 512-r))
		}
	}
	body := archive.Bytes()
	if compressed {
		body = gzipped(body)
	}
	return append([]byte(headerLine+strings.Repeat(" ", 512-len(headerLine))), body...)
}

func gzipped(b []byte) []byte {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return gz.Bytes()
}

// Header is the header of 512 bytes of a container whose archive is archive: every field, the archive's MD5 in field 6.
func Header(db string, version int, o Options, archive []byte) []byte {
	o = defaults(o)
	sum := md5.Sum(archive) //nolint:gosec // see the import
	h := fmt.Sprintf("ClamAV-VDB:%s:%d:%d:%d:%s:%s:%s:%d", o.BuiltAt.UTC().Format("02 Jan 2006 15-04 -0700"), version, o.Signatures,
		o.FunctionalityLevel, hex.EncodeToString(sum[:]), o.DSig, o.Builder, o.BuiltAt.Unix())
	out := make([]byte, 512)
	copy(out, h)
	for i := len(h); i < len(out); i++ {
		out[i] = ' '
	}
	_ = db
	return out
}

// testKey is the key of the legacy check the tests sign with, made once per process.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // G403: the size of ClamAV's legacy key; it signs the tests' containers only
	if err != nil {
		panic(err)
	}
	return k
})

// Key is the tests' key of ClamAV's legacy check. Its public part (N and E) is what a test hands the database task's seam for ClamAV's
// key (malware-scanning.md R-MAL-033); the containers Signed writes verify against it and against no key of ClamAV's.
func Key() *rsa.PrivateKey { return testKey() }

// sigAlphabet is the alphabet of the legacy signature's 6-bit digits, lowest digit first (libclamav/dsig.c cli_ndecode).
const sigAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+/"

// SignMD5 is the header's field 7 for an archive whose MD5 is md5hex (32 lower-case hexadecimal digits), signed with k the way
// ClamAV's signing service does it for the legacy check: the MD5 as a number raised to k's private exponent modulo its modulus,
// written in 6-bit digits from the lowest.
func SignMD5(k *rsa.PrivateKey, md5hex string) string {
	m, ok := new(big.Int).SetString(md5hex, 16)
	if !ok {
		panic("cvdtest: no MD5 " + md5hex)
	}
	return digits(new(big.Int).Exp(m, k.D, k.N))
}

// digits writes s in the 6-bit digits of a signature field, the lowest first.
func digits(s *big.Int) string {
	var b strings.Builder
	sixty3 := big.NewInt(63)
	for s.Sign() > 0 {
		b.WriteByte(sigAlphabet[new(big.Int).And(s, sixty3).Int64()])
		s.Rsh(s, 6)
	}
	return b.String()
}

// Signed is a container like Container whose header's signature is k's over the archive's MD5: what the updater offers once ClamAV
// signed it, for a key of the tests.
func Signed(k *rsa.PrivateKey, db string, version int, o Options, members ...Member) []byte {
	archive := Archive(db, version, o, members...)
	sum := md5.Sum(archive) //nolint:gosec // see the import
	o.DSig = SignMD5(k, hex.EncodeToString(sum[:]))
	return append(Header(db, version, o, archive), archive...)
}

// testIndexKey is the key of the index check the tests sign with, made once per process.
var testIndexKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// IndexKey is the tests' key of ClamAV's index check (2048 bits, as cli_versig2 needs). Its public part is what a test hands the
// database task's seam for ClamAV's key of the index; the indexes SignedLocal writes verify against it and against no key of ClamAV's.
func IndexKey() *rsa.PrivateKey { return testIndexKey() }

// SignIndex is the DSIG line's value for an index whose bytes before that line are idx, signed with k as ClamAV signs an index: RSA
// with the padding EMSA-PSS (SHA-256, MGF1 with SHA-256, a salt of 32 bytes) over the SHA-256 of idx, written in 6-bit digits from the
// lowest.
func SignIndex(k *rsa.PrivateKey, idx string) string {
	sum := sha256.Sum256([]byte(idx))
	sig, err := rsa.SignPSS(rand.Reader, k, crypto.SHA256, sum[:], &rsa.PSSOptions{SaltLength: 32})
	if err != nil {
		panic(err)
	}
	return digits(new(big.Int).SetBytes(sig))
}

// SignedLocal is a .cld like Local whose index carries k's signature: what freshclam leaves after ClamAV's differences, for a key of
// the tests.
func SignedLocal(k *rsa.PrivateKey, db string, version int, o Options, compressed bool, members ...Member) []byte {
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return Local(db, version, o, compressed, SignIndex(k, Index(version, o, members...)), members...)
}

// Sign is a detached signature file of n signatures: #clamsign-1.0 and n lines.
func Sign(n int) []byte {
	var b strings.Builder
	b.WriteString("#clamsign-1.0\n")
	for i := range n {
		fmt.Fprintf(&b, "%d:%s\n", i+1, strings.Repeat("A", 40))
	}
	return []byte(b.String())
}

func defaults(o Options) Options {
	if o.BuiltAt.IsZero() {
		o.BuiltAt = time.Date(2026, 11, 21, 8, 29, 0, 0, time.UTC)
	}
	if o.Builder == "" {
		o.Builder = "quader-test"
	}
	if o.FunctionalityLevel == 0 {
		o.FunctionalityLevel = 120
	}
	if o.DSig == "" {
		o.DSig = "X"
	}
	return o
}
