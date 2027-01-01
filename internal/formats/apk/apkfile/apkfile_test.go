package apkfile

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // G505: the identity of a v2 package is SHA-1 by the format
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// limits are the format's bounds of R-APK-001.
var limits = untrusted.Limits{Entries: 1000, UncompressedBytes: 64 << 20, Ratio: 100, ManifestEntryBytes: 1 << 20}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func alpineKey(t testing.TB) *rsa.PublicKey {
	t.Helper()
	blk, _ := pem.Decode(fixture(t, "alpine-6165ee59.rsa.pub"))
	k, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return k.(*rsa.PublicKey)
}

// TestR_APK_003_AlpinesPackagesRead: libjpeg-9f-r0.apk and kea-3.2.1-r1.apk of Alpine's v3.25 tree read with the identity Alpine's
// index names for them, their datahash checked, their signature member named, and the signature verifying with Alpine's key 6165ee59
// over the control member and with no other key.
func TestR_APK_003_AlpinesPackagesRead(t *testing.T) {
	alpine := alpineKey(t)
	for _, c := range []struct {
		file, checksum, name, ver, arch string
		depends                         []string
	}{
		{"libjpeg-9f-r0.apk", "Q13VUldBUyZjwWS1gQKnAhPvkOhZg=", "libjpeg", "9f-r0", "noarch", []string{"libjpeg-turbo"}},
		{"kea-3.2.1-r1.apk", "Q1uXlS4BrLlaHlpHgNcQMn16h27Kg=", "kea", "3.2.1-r1", "x86_64", []string{"kea-dhcp4", "kea-dhcp6"}},
	} {
		raw := fixture(t, c.file)
		p, err := Read(bytes.NewReader(raw), limits)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if p.Checksum() != c.checksum || p.Name != c.name || p.Version != c.ver || p.Arch != c.arch || p.FileSize != int64(len(raw)) {
			t.Errorf("%s: %+v", c.file, p.Info)
		}
		var deps []string
		for _, d := range p.Depends {
			deps = append(deps, d.String())
		}
		if !slices.Equal(deps, c.depends) {
			t.Errorf("%s: depends %v", c.file, deps)
		}
		if hex.EncodeToString(p.DataHash) != "b1dd88cdd8bf09af2539d0b345e647129d8fd55c92b6d824b6ecc53efd531028" {
			t.Errorf("%s: datahash %x", c.file, p.DataHash)
		}
		if len(p.Signatures) != 1 || p.Signatures[0].Type != SigRSA ||
			p.Signatures[0].KeyName != "alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub" {
			t.Fatalf("%s: signatures %+v", c.file, p.Signatures)
		}
		if err := p.Signatures[0].Verify(alpine, p.Control); err != nil {
			t.Errorf("%s: %v", c.file, err)
		}
		if err := p.Signatures[0].Verify(&testKey(t).PublicKey, p.Control); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: another key: %v", c.file, err)
		}
	}
	p, _ := Read(bytes.NewReader(fixture(t, "libjpeg-9f-r0.apk")), limits)
	if p.Origin != "jpeg" || p.License != "Public Domain" || p.Commit != "1e61e67f5ea9737205367af45a06991fb26075b0" ||
		p.BuildTime != 1782478507 || p.Maintainer != "Natanael Copa <ncopa@alpinelinux.org>" || p.URL != "https://www.ijg.org/" ||
		p.Description != "Wrapper for libjpeg-turbo" || p.Packager != "Buildozer <alpine-devel@lists.alpinelinux.org>" {
		t.Errorf("libjpeg's fields: %+v", p)
	}
}

var (
	keyOnce sync.Once
	key     *rsa.PrivateKey
	keyErr  error
)

// testKey is a 2,048-bit key generated once per test binary (R-APK-026).
func testKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	keyOnce.Do(func() { key, keyErr = rsa.GenerateKey(rand.Reader, 2048) })
	if keyErr != nil {
		t.Fatal(keyErr)
	}
	return key
}

// TestR_APK_003_RefusedPackages: the refusals of R-APK-003, each 422 apk_package_invalid or 413.
func TestR_APK_003_RefusedPackages(t *testing.T) {
	real := fixture(t, "libjpeg-9f-r0.apk")
	members := split(t, real)
	changed := slices.Clone(real)
	changed[len(changed)-12] ^= 0x01 // a byte of the data member's deflate stream or trailer

	big := strings.Repeat("x", MaxSignatureBytes+1<<10)
	many := make([]entry, 0, 1001)
	for i := range 1000 {
		many = append(many, entry{fmt.Sprintf(".script%d", i), "#!/bin/sh\n"})
	}

	for _, c := range []struct {
		name   string
		file   []byte
		status int
	}{
		{"a changed data byte", changed, 422},
		{"the signature after the control member", slices.Concat(members[1], members[0], members[2]), 422},
		{"no control member", members[0], 422},
		{"no data member", slices.Concat(members[0], members[1]), 422},
		{"not gzip", []byte("not a package"), 422},
		{"a signature of 65 KiB", build(t, []entry{{".SIGN.RSA256.k.rsa.pub", big}}, info(""), nil), 413},
		{"a control member of 1,001 entries", build(t, nil, info(""), many), 413},
		{"nine signatures", build(t, sigs(9), info(""), nil), 422},
		{"an unknown signature type", build(t, []entry{{".SIGN.ED25519.k.pub", "sig"}}, info(""), nil), 422},
		{"two entries in a signature member", buildRaw(t, [][]entry{{{".SIGN.RSA.k", "a"}, {".SIGN.RSA.l", "b"}}}, info(""), nil), 422},
		{"no datahash", build(t, nil, "pkgname = a\npkgver = 1.0-r0\narch = noarch\n# no datahash\n", nil), 422},
		{"a v1 package without .PKGINFO", buildRaw(t, nil, "", []entry{{"usr/bin/x", "x"}}), 422},
		{"a name outside the grammar", build(t, nil, "pkgname = -a\npkgver = 1.0-r0\narch = x86_64\n", nil), 422},
		{"a version outside the grammar", build(t, nil, "pkgname = a\npkgver = 1.0-1\narch = x86_64\n", nil), 422},
		{"pkgname twice", build(t, nil, info("pkgname = b\n"), nil), 422},
		{"a line without ' = '", build(t, nil, info("broken\n"), nil), 422},
		{"a dependency without its version", build(t, nil, info("depend = a=\n"), nil), 422},
		{"an architecture outside the grammar", build(t, nil, "pkgname = a\npkgver = 1.0-r0\narch = x/y\n", nil), 422},
		{"a truncated file", real[:len(real)-20], 422},
	} {
		_, err := Read(bytes.NewReader(c.file), limits)
		t.Logf("%s: %v", c.name, err)
		var e *errs.Error
		if !errors.As(err, &e) || e.Status() != c.status {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if c.status == 422 && e.Code != errs.CodeAPKPackageInvalid {
			t.Errorf("%s: code %s", c.name, e.Code)
		}
	}
}

// headerBlock is a header block of type typ with its content, padded: an extension header, which archive/tar does not write by hand.
func headerBlock(t testing.TB, typ byte, name, body string) []byte {
	t.Helper()
	b := gunzip(t, member(t, []entry{{name, body}}, false))
	sum, err := strconv.ParseInt(string(b[148:154]), 8, 32)
	if err != nil {
		t.Fatal(err)
	}
	copy(b[148:], fmt.Sprintf("%06o", sum+int64(typ)-int64(b[156])))
	b[156] = typ
	return b
}

// zip is the gzip member of the blocks.
func zip(blocks ...[]byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(slices.Concat(blocks...))
	_ = zw.Close()
	return buf.Bytes()
}

func gunzip(t testing.TB, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestR_APK_003_AMemberIsReadBehindTheGuard: a signature or control member whose header blocks two readers could read differently is
// refused with the guard's sentence.
func TestR_APK_003_AMemberIsReadBehindTheGuard(t *testing.T) {
	plain := split(t, build(t, sigs(1), info(""), nil))
	control, sig := gunzip(t, plain[1]), gunzip(t, plain[0])
	const rename = "15 path=.other\n"
	pax := headerBlock(t, tar.TypeXHeader, "x", rename)
	const end = "the archive ends in an extension header"
	for _, c := range []struct {
		name, says string
		file       []byte
	}{
		{
			"a GNU long name beside a PAX header", `entry ".name" has a PAX header and a GNU long name`,
			zip(headerBlock(t, tar.TypeGNULongName, "././@LongLink", ".name\x00"), pax, control),
		},
		{"a global header", "the archive holds a PAX global header", zip(headerBlock(t, tar.TypeXGlobalHeader, "g", "13 comment=c\n"), control)},
		{"a sparse entry before another", "is a sparse file", zip(
			headerBlock(t, tar.TypeXHeader, "x", "22 GNU.sparse.major=1\n22 GNU.sparse.minor=0\n25 GNU.sparse.realsize=9\n"),
			headerBlock(t, tar.TypeReg, "s", "0\n"+strings.Repeat("\x00", 510)), control)},
		{"an extension header of type X", `is an extension header of type "X"`, zip(headerBlock(t, 'X', "x", rename), control)},
		{"one at the control member's end", end, zip(control, pax)},
		{"one at a signature member's end", end, slices.Concat(zip(sig, pax), plain[1])},
	} {
		_, err := Read(bytes.NewReader(slices.Concat(c.file, plain[2])), limits)
		var e *errs.Error
		if !errors.As(err, &e) || e.Code != errs.CodeAPKPackageInvalid || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", c.name, err, c.says)
		}
	}
}

// TestR_APK_003_AMemberHoldsEntriesOfTheTypes0To7: an entry of the old type or of a vendor's in a signature or control member refuses the
// package, whatever its name.
func TestR_APK_003_AMemberHoldsEntriesOfTheTypes0To7(t *testing.T) {
	plain := split(t, build(t, sigs(1), info(""), nil))
	control := gunzip(t, plain[1])
	for _, typ := range []byte{0, 'A'} {
		for _, c := range []struct {
			name, says string
			file       []byte
		}{
			{"a signature", "a signature is not a regular file", slices.Concat(zip(headerBlock(t, typ, ".SIGN.RSA.a.rsa.pub", "s")), plain[1])},
			{"a script", fmt.Sprintf(`entry ".post-install" has an unsupported type (%q)`, string(typ)), zip(headerBlock(t, typ, ".post-install", "s"), control)},
			{"another entry", fmt.Sprintf(`entry "a" has an unsupported type (%q)`, string(typ)), zip(headerBlock(t, typ, "a", "s"), control)},
			{".PKGINFO", fmt.Sprintf(`entry ".PKGINFO" has an unsupported type (%q)`, string(typ)), zip(headerBlock(t, typ, ".PKGINFO", info("")), control)},
		} {
			_, err := Read(bytes.NewReader(slices.Concat(c.file, plain[2])), limits)
			var e *errs.Error
			if !errors.As(err, &e) || e.Code != errs.CodeAPKPackageInvalid || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%s of the type %q: %v, want %q", c.name, typ, err, c.says)
			}
		}
	}
}

// TestR_APK_003_OnlyZerosFollowAMembersTar: the zeros that end or pad a signature's or the control member's tar are read over, any other byte
// after its end refuses the package (Q-APK-4662).
func TestR_APK_003_OnlyZerosFollowAMembersTar(t *testing.T) {
	plain := split(t, build(t, sigs(1), info(""), nil))
	sig, control, data := gunzip(t, plain[0]), gunzip(t, plain[1]), plain[2]
	zeros, other := make([]byte, 1<<10), []byte{1}
	for _, c := range []struct {
		name         string
		sig, control []byte
		refused      bool
	}{
		{"zeros after both", zip(sig, zeros), zip(control, zeros, zeros), false},
		{"a byte after the control member's tar", plain[0], zip(control, zeros, other), true},
		{"a byte after a signature's tar", zip(sig, zeros, other), plain[1], true},
	} {
		_, err := Read(bytes.NewReader(slices.Concat(c.sig, c.control, data)), limits)
		if !c.refused {
			if err != nil {
				t.Errorf("%s: %v, want it read", c.name, err)
			}
			continue
		}
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeAPKPackageInvalid || !strings.Contains(e.Detail, "a member holds data after the end of its tar") {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// TestR_APK_003_AKeysNameIsAFileName: the name a signature gives its key has at most the 255 bytes of a file name; a package signed under a
// longer one is refused.
func TestR_APK_003_AKeysNameIsAFileName(t *testing.T) {
	longest := strings.Repeat("k", 255)
	if typ, key, ok := ParseSignatureName(".SIGN.RSA256." + longest); !ok || typ != SigRSA256 || key != longest {
		t.Errorf("a name of 255 bytes: %q %d %v", typ, len(key), ok)
	}
	if _, _, ok := ParseSignatureName(".SIGN.RSA256." + longest + "k"); ok {
		t.Error("a name of 256 bytes is taken")
	}
	pkg, err := Read(bytes.NewReader(build(t, []entry{{".SIGN.RSA256." + longest, "s"}}, info(""), nil)), limits)
	if err != nil || len(pkg.Signatures) != 1 || pkg.Signatures[0].KeyName != longest {
		t.Errorf("a package signed under a name of 255 bytes: %v", err)
	}
	_, err = Read(bytes.NewReader(build(t, []entry{{".SIGN.RSA256." + longest + "k", "s"}}, info(""), nil)), limits)
	if e, _ := errs.As(err); e == nil || e.Code != errs.CodeAPKPackageInvalid {
		t.Errorf("a package signed under a name of 256 bytes: %v", err)
	}
}

// TestR_APK_003_NoFactComesFromTheDataMember: a .PKGINFO and a script among the data member's files change nothing of what is read.
func TestR_APK_003_NoFactComesFromTheDataMember(t *testing.T) {
	data := member(t, []entry{{"etc/a.conf", "a"}, {".PKGINFO", "pkgname = b\npkgdesc = data\n"}, {".post-install", "#!/bin/sh\n"}}, true)
	control := member(t, []entry{{".PKGINFO", info("pkgdesc = control\ndatahash = " + hex.EncodeToString(sha256Of(data)) + "\n")}}, false)
	p, err := Read(bytes.NewReader(slices.Concat(control, data)), limits)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "a" || p.Description != "control" || len(p.Scripts) != 0 {
		t.Errorf("name %q, description %q, scripts %v; want those of the control member", p.Name, p.Description, p.Scripts)
	}
}

// TestR_APK_003_ABuiltPackageReadsItsFields: a package with every field of .PKGINFO R-APK-003 reads, scripts and comments among
// them, and its identity is the SHA-1 of its control member.
func TestR_APK_003_ABuiltPackageReadsItsFields(t *testing.T) {
	file := build(t, nil, info("# a comment\nprovides = cmd:a=1.0-r0\nprovides = so:liba.so.1=1\nreplaces = b\ninstall_if = a=1.0-r0 docs\n"+
		"provider_priority = 10\ntriggers = /usr/share/a /usr/lib\ndepend = !c\ndepend = d>=2\nunknown = kept out\n"),
		[]entry{{".post-install", "#!/bin/sh\n"}, {".trigger", "#!/bin/sh\n"}})
	p, err := Read(bytes.NewReader(file), limits)
	if err != nil {
		t.Fatal(err)
	}
	str := func(ds []version.Dependency) string {
		var out []string
		for _, d := range ds {
			out = append(out, d.String())
		}
		return strings.Join(out, " ")
	}
	names := make([]string, 0, 2)
	for _, s := range p.Scripts {
		names = append(names, s.Name+" "+s.Text)
	}
	if str(p.Provides) != "cmd:a=1.0-r0 so:liba.so.1=1" || str(p.Replaces) != "b" || str(p.InstallIf) != "a=1.0-r0 docs" ||
		str(p.Depends) != "!c d>=2" || p.ProviderPriority != 10 || !slices.Equal(p.Triggers, []string{"/usr/share/a", "/usr/lib"}) ||
		!p.ScriptsRead || !slices.Equal(names, []string{"post-install #!/bin/sh\n", "trigger -- /usr/share/a, /usr/lib #!/bin/sh\n"}) || p.InstalledSize != 42 {
		t.Errorf("%+v", p)
	}
	members := split(t, file)
	if got := sha1Of(members[0]); !bytes.Equal(got, p.Hash) {
		t.Errorf("identity %x, want the SHA-1 of the control member %x", p.Hash, got)
	}
}

// TestR_APK_007_TheIdentityRoundTrips: the C: form of a SHA-1 and a SHA-256 identity, and what is not one.
func TestR_APK_007_TheIdentityRoundTrips(t *testing.T) {
	for _, s := range []string{"Q13VUldBUyZjwWS1gQKnAhPvkOhZg=", "Q2b+IVKLXOWLIkM1L+mLkPX6CbBbMw9cjk/JKRLE1Pqv8="} {
		b, err := ParseChecksum(s)
		if err != nil || (Info{Hash: b}).Checksum() != s {
			t.Errorf("%s: %x %v", s, b, err)
		}
	}
	for _, s := range []string{"", "Q1", "Q3VUldBUyZjwWS1gQKnAhPvkOhZg=", "Q1VUldBUyZjwWS1gQKnAhPvkOhZg", "Q2VUldBUyZjwWS1gQKnAhPvkOhZg="} {
		if _, err := ParseChecksum(s); err == nil {
			t.Errorf("%q is taken", s)
		}
	}
}

// TestR_APK_007_ASignatureMemberIsCut: the member Sign writes reads back as one entry with no end-of-archive blocks, and verifies.
func TestR_APK_007_ASignatureMemberIsCut(t *testing.T) {
	key := testKey(t)
	d := Digests{SHA256: sha256Of([]byte("index member"))}
	member, err := Sign(key, "alpine-local-1a2b3c4d.rsa.pub", d)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(member))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if len(plain) != 512+512 {
		t.Fatalf("the member holds %d bytes, want a header and one block of data", len(plain))
	}
	m := NewMembers(bytes.NewReader(member))
	body, err := m.Next()
	if err != nil {
		t.Fatal(err)
	}
	tr := untrusted.NewGuardedTar(body)
	h, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	sig, err := readSignature(tr, h, &bounded{r: body, m: m, max: 1 << 20, ratio: 100})
	if err != nil || sig.Type != SigRSA256 || sig.KeyName != "alpine-local-1a2b3c4d.rsa.pub" {
		t.Fatalf("%+v %v", sig, err)
	}
	if err := sig.Verify(&key.PublicKey, d); err != nil {
		t.Error(err)
	}
	if err := (Signature{Type: SigDSA}).Verify(&key.PublicKey, d); !errors.Is(err, ErrUnsupported) {
		t.Errorf("DSA: %v", err)
	}
}

// FuzzR_APK_003_Read: the reader never panics, and what it accepts has a valid name, version and architecture.
func FuzzR_APK_003_Read(f *testing.F) {
	f.Add(fixture(f, "libjpeg-9f-r0.apk"))
	f.Add(fixture(f, "kea-3.2.1-r1.apk"))
	f.Add(build(f, sigs(2), info("depend = a>1\n"), []entry{{".pre-install", "x"}}))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := Read(bytes.NewReader(b), limits)
		if err != nil {
			return
		}
		if p.Check() != nil || len(p.Hash) != 20 || len(p.DataHash) != 32 {
			t.Fatalf("accepted %+v", p.Info)
		}
	})
}

type entry struct{ name, body string }

// info is a .PKGINFO with the required fields, extra appended.
func info(extra string) string {
	return "pkgname = a\npkgver = 1.0-r0\narch = x86_64\nsize = 42\n" + extra
}

func sigs(n int) []entry {
	out := make([]entry, n)
	for i := range out {
		out[i] = entry{fmt.Sprintf(".SIGN.RSA.key%d.rsa.pub", i), "signature"}
	}
	return out
}

// build writes a v2 package: one member per signature, the control member (.PKGINFO with the datahash of the data member, then
// extra entries), the data member.
func build(t testing.TB, signatures []entry, pkginfo string, extra []entry) []byte {
	var per [][]entry
	for _, s := range signatures {
		per = append(per, []entry{s})
	}
	return buildRaw(t, per, pkginfo, extra)
}

func buildRaw(t testing.TB, signatures [][]entry, pkginfo string, extra []entry) []byte {
	t.Helper()
	data := member(t, []entry{{"usr/share/a/readme", "a"}}, true)
	var out []byte
	for _, s := range signatures {
		out = append(out, member(t, s, false)...)
	}
	var control []entry
	if pkginfo != "" {
		if !strings.Contains(pkginfo, "datahash") {
			pkginfo += "datahash = " + hex.EncodeToString(sha256Of(data)) + "\n"
		}
		control = append(control, entry{".PKGINFO", pkginfo})
	}
	control = append(control, extra...)
	out = append(out, member(t, control, false)...)
	return append(out, data...)
}

func member(t testing.TB, entries []entry, end bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	if end {
		err = tw.Close()
	} else {
		err = tw.Flush()
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// split cuts a file into its gzip members.
func split(t *testing.T, b []byte) [][]byte {
	t.Helper()
	m := NewMembers(bytes.NewReader(b))
	var out [][]byte
	last := int64(0)
	for {
		body, err := m.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, body); err != nil {
			t.Fatal(err)
		}
		out = append(out, b[last:m.Consumed()])
		last = m.Consumed()
	}
}

func sha1Of(b []byte) []byte {
	s := sha1.Sum(b) //nolint:gosec // G401: the identity of a v2 package is SHA-1 by the format
	return s[:]
}

func sha256Of(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}
