package rpmfile_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
)

var fixtures = []string{"quader-hello-1.0-1.noarch.rpm", "quader-hello-1.0-1.src.rpm"}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// query reads what rpm -qp --queryformat printed of a fixture (testdata/make-fixtures.sh): its single values and its list lines.
func query(t *testing.T, name string) (map[string]string, map[string][]string) {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "testdata", "createrepo", name+".query"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	one, many := map[string]string{}, map[string][]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), "=")
		switch k {
		case "file", "require", "provide", "changelog":
			many[k] = append(many[k], v)
		default:
			one[k] = v
		}
	}
	return one, many
}

// The fixtures rpmbuild wrote read to the values rpm -qp printed of them.
func TestR_RPM_003_FixturesReadAsRpmReadsThem(t *testing.T) {
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			p, err := rpmfile.Read(bytes.NewReader(fixture(t, name)))
			if err != nil {
				t.Fatal(err)
			}
			one, many := query(t, name)
			src := strings.HasSuffix(name, ".src.rpm")
			arch, srpm := one["arch"], one["sourcerpm"]
			if src {
				arch, srpm = "src", ""
			}
			got := map[string]string{
				"name": p.Name, "epoch": fmt.Sprint(p.Epoch), "version": p.Version, "release": p.Release, "arch": p.Arch,
				"sourcerpm": p.SourceRPM, "summary": p.Summary, "license": p.License, "vendor": p.Vendor, "group": p.Group,
				"packager": p.Packager, "url": p.URL, "buildhost": p.BuildHost, "buildtime": fmt.Sprint(p.BuildTime),
				"size": fmt.Sprint(p.InstalledSize), "archivesize": fmt.Sprint(p.ArchiveSize),
				"sha256header": p.Signatures.SHA256Header,
			}
			want := map[string]string{}
			for k, v := range one {
				want[k] = v
			}
			want["arch"], want["sourcerpm"] = arch, srpm
			for k, w := range want {
				if got[k] != w {
					t.Errorf("%s = %q, rpm printed %q", k, got[k], w)
				}
			}
			if p.Source != src || !p.HasEpoch {
				t.Errorf("Source = %v, HasEpoch = %v", p.Source, p.HasEpoch)
			}
			var files, requires, provides, changelog []string
			for _, f := range p.Files {
				files = append(files, fmt.Sprintf("%s %o %d", f.Path, f.Mode, f.Flags))
			}
			for _, d := range p.Requires {
				requires = append(requires, fmt.Sprintf("%s %d %s", d.Name, d.Flags, d.Version))
			}
			for _, d := range p.Provides {
				provides = append(provides, fmt.Sprintf("%s %d %s", d.Name, d.Flags, d.Version))
			}
			for _, c := range p.Changelog {
				changelog = append(changelog, fmt.Sprintf("%d %s", c.Time, c.Author))
			}
			for _, l := range []struct {
				key       string
				got, want []string
			}{
				{"file", files, many["file"]},
				{"require", requires, many["require"]},
				{"provide", provides, many["provide"]},
				{"changelog", changelog, many["changelog"][:rpmfile.ChangelogEntries]},
			} {
				if strings.Join(l.got, "\n") != strings.Join(l.want, "\n") {
					t.Errorf("%s:\n%s\nrpm printed:\n%s", l.key, strings.Join(l.got, "\n"), strings.Join(l.want, "\n"))
				}
			}
		})
	}
}

// The header's range is the header-range createrepo_c wrote for the fixtures.
func TestR_RPM_003_HeaderRange(t *testing.T) {
	primary, err := os.ReadFile(filepath.Join("..", "testdata", "createrepo", "primary.xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range fixtures {
		p, err := rpmfile.Read(bytes.NewReader(fixture(t, name)))
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`<location href="%s"/>`, name)
		i := bytes.Index(primary, []byte(want))
		rng := fmt.Sprintf(`<rpm:header-range start="%d" end="%d"/>`, p.HeaderStart, p.HeaderEnd)
		if i < 0 || !bytes.Contains(primary[i:min(len(primary), i+600)], []byte(rng)) {
			t.Errorf("%s: %s is not in createrepo_c's entry", name, rng)
		}
	}
}

// countingReader counts what the reader asked of it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func wantMalformed(t *testing.T, label string, data []byte) {
	t.Helper()
	_, err := rpmfile.Read(bytes.NewReader(data))
	var e *rpmfile.Error
	if !errors.Is(err, rpmfile.ErrMalformed) || !errors.As(err, &e) {
		t.Errorf("%s: err = %v, want ErrMalformed", label, err)
	}
}

func TestR_RPM_003_TruncatedFilesAreRefused(t *testing.T) {
	data := fixture(t, fixtures[0])
	p, err := rpmfile.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int64{0, 4, 95, 96, 100, 111, 112, 500, p.HeaderStart - 1, p.HeaderStart, p.HeaderStart + 16, p.HeaderEnd - 1} {
		wantMalformed(t, fmt.Sprintf("cut at %d", n), data[:n])
	}
	if _, err := rpmfile.Read(bytes.NewReader(data[:p.HeaderEnd])); err != nil {
		t.Errorf("the file cut after its header: %v", err)
	}
}

// setUint32 returns a copy of data with the 32-bit word at off set to v.
func setUint32(data []byte, off int, v uint32) []byte {
	out := bytes.Clone(data)
	binary.BigEndian.PutUint32(out[off:], v)
	return out
}

func tiny(t *testing.T) ([]byte, *rpmfile.Package) {
	t.Helper()
	data := rpmtest.Build(rpmtest.Spec{Requires: []rpmtest.Dependency{{Name: "bash", Flags: rpmfile.SenseGreater | rpmfile.SenseEqual, Version: "4"}}})
	p, err := rpmfile.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return data, p
}

func TestR_RPM_003_StructureOutsideTheBoundsIsRefused(t *testing.T) {
	data, p := tiny(t)
	h := int(p.HeaderStart)
	cases := map[string][]byte{
		"lead magic":                   setUint32(data, 0, 0),
		"lead major version 5":         append(append(bytes.Clone(data[:4]), 5), data[5:]...),
		"lead signature type 0":        setUint32(data, 76, 0),
		"header magic":                 setUint32(data, h, 0),
		"no index entries":             setUint32(data, h+8, 0),
		"one more index entry than 1M": setUint32(data, h+8, rpmfile.MaxIndexEntries+1),
		"a header of 33 MiB":           setUint32(data, h+12, 33<<20),
		"an offset outside the store":  setUint32(data, h+16+16*1+8, 1<<20),
		"a type of none":               setUint32(data, h+16+16*1+4, 0),
		"a type past rpm's":            setUint32(data, h+16+16*1+4, 10),
		"a count of zero":              setUint32(data, h+16+16*1+12, 0),
		"a string with a count of 2":   setUint32(data, h+16+16*1+12, 2),
	}
	for label, d := range cases {
		wantMalformed(t, label, d)
	}
	// A signature header that declares more than its bound is refused after its 16 bytes.
	big := setUint32(data, 96+12, 1<<20)
	c := &countingReader{r: bytes.NewReader(big)}
	if _, err := rpmfile.Read(c); !errors.Is(err, rpmfile.ErrMalformed) || c.n > 96+16+4096 {
		t.Errorf("a large signature header: err %v after %d bytes", err, c.n)
	}
	// A header of 33 MiB is refused without reading past its intro.
	c = &countingReader{r: io.MultiReader(bytes.NewReader(cases["a header of 33 MiB"]), zeros{})}
	if _, err := rpmfile.Read(c); !errors.Is(err, rpmfile.ErrMalformed) || c.n > int64(h)+16+4096 {
		t.Errorf("a header of 33 MiB: err %v after %d bytes", err, c.n)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// header wraps entries into a package file with a valid lead and signature header.
func header(entries ...rpmtest.Entry) []byte {
	hdr := rpmtest.Header(63, entries)
	return rpmtest.FileOf(rpmtest.Lead("x", false), rpmtest.Signature(hdr, nil), hdr, nil)
}

func identity() []rpmtest.Entry {
	return []rpmtest.Entry{
		rpmtest.String(1000, "x"), rpmtest.String(1001, "1"), rpmtest.String(1002, "1"), rpmtest.String(1022, "noarch"),
		rpmtest.String(1044, "x-1-1.src.rpm"),
	}
}

func TestR_RPM_003_TagsAreReadAsRpmtagDeclaresThem(t *testing.T) {
	long := strings.Repeat("a", rpmfile.MaxStringBytes+1)
	cases := map[string][]rpmtest.Entry{
		"no name":                     identity()[1:],
		"the name an INT32":           append(identity()[1:], rpmtest.Int32(1000, 1)),
		"the epoch a string":          append(identity(), rpmtest.String(1003, "1")),
		"a string past 64 KiB":        append(identity(), rpmtest.String(1004, long)),
		"a string without its NUL":    append(identity(), rpmtest.Entry{Tag: 1020, Type: rpmtest.TypeString, Data: []byte("abc"), Count: 1}),
		"more strings than the store": append(identity(), rpmtest.Entry{Tag: 1117, Type: rpmtest.TypeStringArray, Data: []byte("a\x00"), Count: 1 << 20}),
		"names without flags": append(identity(), rpmtest.Strings(1049, "a", "b"), rpmtest.Int32(1048, 0),
			rpmtest.Strings(1050, "", "")),
		"a directory index outside the list": append(identity(), rpmtest.Strings(1117, "a"), rpmtest.Strings(1118, "/"),
			rpmtest.Int32(1116, 1), rpmtest.Int16(1030, 0o100644), rpmtest.Int32(1037, 0)),
		"files without modes": append(identity(), rpmtest.Strings(1117, "a"), rpmtest.Strings(1118, "/"), rpmtest.Int32(1116, 0),
			rpmtest.Int32(1037, 0)),
		"old file names":            append(identity(), rpmtest.Strings(1027, "/a")),
		"a changelog without texts": append(identity(), rpmtest.Int32(1080, 1), rpmtest.Strings(1081, "a")),
	}
	for label, entries := range cases {
		wantMalformed(t, label, header(entries...))
	}
	// A misaligned INT32: rpmtest aligns, so the offset is moved by hand.
	data := header(append(identity(), rpmtest.Int32(1006, 7))...)
	p, err := rpmfile.Read(bytes.NewReader(data))
	if err != nil || p.BuildTime != 7 {
		t.Fatalf("the aligned build time: %v, %v", p, err)
	}
	h := int(p.HeaderStart)
	for i := range 8 {
		at := h + 16 + 16*i
		if binary.BigEndian.Uint32(data[at:]) == 1006 {
			wantMalformed(t, "a misaligned INT32", setUint32(data, at+8, binary.BigEndian.Uint32(data[at+8:])+1))
		}
	}
	// A tag twice.
	dup := rpmtest.Header(0, append(identity(), rpmtest.String(1000, "y")))
	wantMalformed(t, "a tag twice", rpmtest.FileOf(rpmtest.Lead("x", false), rpmtest.Signature(dup, nil), dup, nil))
}

func TestR_RPM_003_TheTestWriterReadsBack(t *testing.T) {
	data := rpmtest.Build(rpmtest.Spec{
		Name: "quader-tiny", HasEpoch: true, Epoch: 3, Arch: "x86_64", Summary: "tiny",
		Provides: []rpmtest.Dependency{{Name: "quader-tiny", Flags: rpmfile.SenseEqual, Version: "3:1.0-1"}},
		Files:    []rpmtest.File{{Path: "/usr/bin/tiny", Mode: 0o100755}, {Path: "/var/log/tiny", Mode: 0o100644, Flags: rpmfile.FileGhost}},
	})
	p, err := rpmfile.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "quader-tiny" || p.Epoch != 3 || p.Arch != "x86_64" || p.Summary != "tiny" || len(p.Provides) != 1 ||
		len(p.Files) != 2 || !p.Files[1].Ghost() || p.Files[0].Dir() || p.Signatures.SHA256Header == "" ||
		p.HeaderEnd != int64(len(data)-len("payload")) {
		t.Errorf("read back: %+v", p)
	}
	src, err := rpmfile.Read(bytes.NewReader(rpmtest.Build(rpmtest.Spec{Source: true, Arch: "x86_64"})))
	if err != nil || !src.Source || src.Arch != "src" {
		t.Errorf("a source package: %+v, %v", src, err)
	}
	if len(data) > 1024 {
		t.Errorf("a tiny package has %d bytes", len(data))
	}
}

// FuzzR_RPM_003_Read: whatever the bytes, Read and ReadSignatures return their answer or an ErrMalformed and never panic, and Read never
// reads more than the bounds allow.
func FuzzR_RPM_003_Read(f *testing.F) {
	for _, name := range fixtures {
		data := fixture(f, name)
		f.Add(data)
		f.Add(data[:len(data)/2])
	}
	for _, name := range []string{"signed/quader-hello-1.0-1.noarch.rpm", "signed/quader-six-1.0-1.noarch.rpm"} {
		f.Add(fixture(f, name))
	}
	small := rpmtest.Build(rpmtest.Spec{Requires: []rpmtest.Dependency{{Name: "bash"}}, Files: []rpmtest.File{{Path: "/etc/x", Mode: 0o40755}}})
	f.Add(small)
	f.Add(small[:120])
	f.Add([]byte{0xed, 0xab, 0xee, 0xdb, 3})
	limit := int64(rpmfile.LeadBytes + rpmfile.MaxSignatureBytes + 7 + rpmfile.MaxHeaderBytes)
	f.Fuzz(func(t *testing.T, data []byte) {
		if s, err := rpmfile.ReadSignatures(bytes.NewReader(data)); err == nil {
			_ = s.HeaderSignatures()
		} else if !errors.Is(err, rpmfile.ErrMalformed) {
			t.Fatalf("ReadSignatures: an error that is not ErrMalformed: %v", err)
		}
		c := &countingReader{r: bytes.NewReader(data)}
		p, err := rpmfile.Read(c)
		if c.n > limit {
			t.Fatalf("read %d bytes", c.n)
		}
		if err != nil {
			if !errors.Is(err, rpmfile.ErrMalformed) {
				t.Fatalf("an error that is not ErrMalformed: %v", err)
			}
			return
		}
		if p.HeaderEnd > int64(len(data)) || p.HeaderStart < rpmfile.LeadBytes+16 {
			t.Fatalf("an accepted package with a range %d-%d of %d bytes", p.HeaderStart, p.HeaderEnd, len(data))
		}
	})
}

// TestR_RPM_030_ThePayloadDigestsAreRead: the header's payload digests are read with their algorithm, PAYLOADSHA256's taken from
// PAYLOADDIGESTALGO (SHA-256 when absent, none Quader computes for another); a digest that is no hex of its length is malformed; a
// package of rpm before 4.14 names none (R-RPM-030). Unit, milliseconds, packages of a few hundred bytes.
func TestR_RPM_030_ThePayloadDigestsAreRead(t *testing.T) {
	payload := []byte("the payload")
	with := func(extra ...rpmtest.Entry) []byte {
		hdr := rpmtest.Header(63, append([]rpmtest.Entry{
			rpmtest.String(1000, "x"), rpmtest.String(1001, "1"), rpmtest.String(1002, "1"), rpmtest.String(1022, "noarch"),
			rpmtest.String(1044, "x-1-1.src.rpm"),
		}, extra...))
		return rpmtest.FileOf(rpmtest.Lead("x-1-1", false), rpmtest.Signature(hdr, payload), hdr, payload)
	}
	read := func(b []byte) ([]rpmfile.PayloadDigest, error) {
		p, err := rpmfile.Read(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		return p.PayloadDigests, nil
	}
	sum := sha256.Sum256(payload)
	sha := hex.EncodeToString(sum[:])
	if d, err := read(rpmtest.Build(rpmtest.Spec{Payload: payload, PayloadDigest: true})); err != nil || len(d) != 1 ||
		d[0] != (rpmfile.PayloadDigest{Algorithm: rpmfile.DigestSHA256, Hex: sha}) {
		t.Fatalf("PAYLOADSHA256: %v %v", d, err)
	}
	if d, err := read(with(rpmtest.Strings(5092, sha))); err != nil || len(d) != 1 || d[0].Algorithm != rpmfile.DigestSHA256 {
		t.Fatalf("PAYLOADSHA256 without its algorithm: %v %v", d, err)
	}
	if d, err := read(with(rpmtest.Strings(5092, sha+sha), rpmtest.Int32(5093, 10))); err != nil || len(d) != 1 || d[0].Algorithm != "" {
		t.Fatalf("PAYLOADDIGEST of SHA-512: %v %v", d, err)
	}
	if _, err := read(with(rpmtest.Strings(5092, "not hex"))); !errors.Is(err, rpmfile.ErrMalformed) {
		t.Fatalf("a digest that is no hex: %v", err)
	}
	if d, err := read(rpmtest.Build(rpmtest.Spec{Payload: payload})); err != nil || len(d) != 0 {
		t.Fatalf("no payload digest: %v %v", d, err)
	}
}
