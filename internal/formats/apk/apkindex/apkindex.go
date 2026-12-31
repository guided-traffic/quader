// Package apkindex reads and writes apk's v2 index, APKINDEX.tar.gz (formats/alpine.md R-APK-007): zero to eight signature members,
// each a gzip member of one tar entry .SIGN.<type>.<key file name> cut before the end-of-archive blocks, then the index member, a
// gzip member of a tar of DESCRIPTION and APKINDEX. A signature covers the bytes of the index member. APKINDEX is one entry per
// package, lines `<letter>:<value>`, an empty line after each. It is written from the manual pages and observed bytes, not from
// apk-tools' code (Q-APK-13), and imports only the standard library, errs, untrusted and the apk leaves.
package apkindex

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxDescriptionBytes is where the writer cuts a description (R-APK-007).
const MaxDescriptionBytes = 160

// The lines of an entry, their line feeds included (Q-APK-4660). Write puts a list on a further line of its letter where a line would pass
// listLineBytes, as Alpine's own indexes write a long one; a value that is no list and a single dependency are one line, of which apk 2.14.13
// and 3.0.12 read MaxLineBytes (run on 2026-12-25).
const (
	MaxLineBytes  = 127 << 10
	listLineBytes = 32 << 10
)

// Frame is a v2 index whose members were read and of whose entries nothing was: what a signature is verified over, and what is signed
// again (Resign).
type Frame struct {
	Signatures []apkfile.Signature
	// Signed holds the digests of the index member, the bytes every signature covers.
	Signed apkfile.Digests
	member []byte // the index member, compressed
}

// Index is a v2 index whose entries are decoded, with the frame it came in.
type Index struct {
	*Frame
	Description string
	Packages    []apkfile.Info
	// Skipped are the entries that do not read, which Packages leaves out.
	Skipped apkfile.Skipped
	// LongLines says that a line of the index is longer than MaxLineBytes: what Quader signs of it is written anew (R-APK-018).
	LongLines bool
}

// signatureMemberBytes is what a signature member decompresses to after its entry's header: the signature and the end of its tar, as in a
// package (apkfile).
const signatureMemberBytes = apkfile.MaxSignatureBytes + 4<<10

// ErrNoTrustedSignature is the error of an index that no RSA signature member verifies with a key of the set.
var ErrNoTrustedSignature = errors.New("no signature member verifies with a key of the set")

// Verify checks the index's signature members in their order with every key of the set: the name a member gives its key is a hint,
// and a pasted key has none (R-APK-016). It returns the index in keys of the first key that verifies the first member any key
// verifies. DSA members are skipped (H-4027).
func (x *Frame) Verify(keys []*rsa.PublicKey) (int, error) {
	for _, s := range x.Signatures {
		for i, k := range keys {
			if s.Verify(k, x.Signed) == nil {
				return i, nil
			}
		}
	}
	return -1, ErrNoTrustedSignature
}

// Open reads the frame of the v2 index doc within lim: its signature members and the digests of its index member, which decompresses to
// at most UncompressedBytes and whose tar holds DESCRIPTION and APKINDEX, APKINDEX always, neither twice and nothing else. An index is held
// to its sizes and to no compression ratio, whoever wrote it (Q-APK-16630): lim's Ratio is not read. The tar of every member is held to the rules of the shared reader that a second reader could break (Q-APK-4662): the guard
// over its header blocks, and nothing but zeros after its end. It keeps none of what the index member holds. A refusal is 422 content_refused (apkfile.InvalidIndex), a crossed bound
// 413. The frame refers to doc.
func Open(doc []byte, lim untrusted.Limits) (*Frame, error) {
	lim = untrusted.DefaultLimits().Tighten(lim)
	m := apkfile.NewMembers(bytes.NewReader(doc))
	x := &Frame{}
	for x.member == nil {
		at := m.Consumed()
		body, err := m.Next()
		switch {
		case errors.Is(err, io.EOF):
			return nil, apkfile.InvalidIndex("there is no index member")
		case errors.Is(err, apkfile.ErrNotGzip):
			return nil, apkfile.InvalidIndex("a member is not gzip")
		case err != nil:
			return nil, err
		}
		b := &bounded{r: body, max: lim.UncompressedBytes, key: errs.BoundAPKIndexBytes}
		tr := untrusted.NewGuardedTar(b)
		h, err := tr.Next()
		if err != nil {
			return nil, refusal(err, "a member holds no tar entry")
		}
		typ, key, signature := apkfile.ParseSignatureName(h.Name)
		if signature {
			if len(x.Signatures) == apkfile.MaxSignatures {
				return nil, apkfile.InvalidIndex(fmt.Sprintf("the index has more than %d signatures", apkfile.MaxSignatures))
			}
			b.max, b.key = min(b.max, b.n+signatureMemberBytes), errs.BoundSignatureBytes
			sig, err := readSignature(tr, h, typ, key)
			if err != nil {
				return nil, err
			}
			x.Signatures = append(x.Signatures, sig)
		} else if err := walkMember(tr, h, nil); err != nil {
			return nil, err
		}
		if err := padding(b); err != nil {
			return nil, err
		}
		if d := m.Digests(); !signature {
			x.Signed, x.member = d, doc[at:m.Consumed()]
		}
	}
	if end, err := m.AtEnd(); err != nil || !end {
		if err != nil {
			return nil, err
		}
		return nil, apkfile.InvalidIndex("bytes follow the index member")
	}
	return x, nil
}

// Decode inflates the index member again and decodes its entries one at a time, spending what it builds from b: a caller that got the
// index from an upstream verifies it first (formats/alpine.md Q-APK-81). Every package has a valid name, version and architecture and an
// identity (C:); an entry that does not read is left out, alone, and counted in Skipped (Q-APK-8170). A refusal, of an index with entries
// of which none reads among them, is 422 content_refused, a spent budget 413.
func (x *Frame) Decode(b *apkfile.Budget) (*Index, error) {
	zr, err := gzip.NewReader(bytes.NewReader(x.member))
	if err != nil {
		return nil, refusal(err, "the index member cannot be read")
	}
	tr := untrusted.NewGuardedTar(zr)
	h, err := tr.Next()
	if err != nil {
		return nil, refusal(err, "the index member cannot be read")
	}
	ix := &Index{Frame: x}
	err = walkMember(tr, h, func(name string, size int64) (err error) {
		if name == "APKINDEX" {
			return ix.decodeEntries(tr, b)
		}
		if err := b.Spend(3 * size); err != nil { // the buffer, which grows to at most twice it, and the string
			return err
		}
		text, err := io.ReadAll(tr)
		ix.Description = string(text)
		return err
	})
	if err != nil {
		return nil, b.Refusal(err, apkfile.InvalidIndex)
	}
	return ix, nil
}

func readSignature(tr *untrusted.GuardedTar, h *tar.Header, typ, key string) (apkfile.Signature, error) {
	if h.Typeflag != tar.TypeReg {
		return apkfile.Signature{}, apkfile.InvalidIndex("a signature is not a regular file")
	}
	if h.Size > apkfile.MaxSignatureBytes {
		return apkfile.Signature{}, untrusted.TooLarge(fmt.Sprintf("a signature is larger than %d bytes", apkfile.MaxSignatureBytes),
			errs.WithBound(errs.BoundSignatureBytes, apkfile.MaxSignatureBytes, h.Size))
	}
	val, err := io.ReadAll(tr)
	if err != nil {
		return apkfile.Signature{}, refusal(err, "a signature member cannot be read")
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		if err != nil {
			return apkfile.Signature{}, refusal(err, "a signature member cannot be read")
		}
		return apkfile.Signature{}, apkfile.InvalidIndex("a signature member holds more than one entry")
	}
	return apkfile.Signature{Type: typ, KeyName: key, Value: val}, nil
}

// walkMember goes over the entries of an index member, the first being h, and holds them to what an index member is: DESCRIPTION and
// APKINDEX, regular files, APKINDEX always and neither twice. read, where it is not nil, is called for each with its name and its size,
// the content before it.
func walkMember(tr *untrusted.GuardedTar, h *tar.Header, read func(name string, size int64) error) error {
	seen := map[string]bool{}
	for {
		switch {
		case h.Name != "DESCRIPTION" && h.Name != "APKINDEX":
			return apkfile.InvalidIndex(fmt.Sprintf("the index member holds %q", short(h.Name)))
		case h.Typeflag != tar.TypeReg:
			return apkfile.InvalidIndex(h.Name + " is not a regular file")
		case seen[h.Name]:
			return apkfile.InvalidIndex("the index member holds " + h.Name + " twice")
		}
		seen[h.Name] = true
		if read != nil {
			if err := read(h.Name, h.Size); err != nil {
				return err
			}
		}
		var err error
		if h, err = tr.Next(); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return refusal(err, "the index member cannot be read")
		}
	}
	if !seen["APKINDEX"] {
		return apkfile.InvalidIndex("the index member holds no APKINDEX")
	}
	return nil
}

// decodeEntries decodes the entries of APKINDEX one at a time and notes whether a line is longer than MaxLineBytes. The list grows with
// them; the text of one entry is held at a time. An empty line ends an entry, so one that does not read says nothing about the next.
func (ix *Index) decodeEntries(r io.Reader, b *apkfile.Budget) error {
	er := &entryReader{br: bufio.NewReaderSize(r, 32<<10), budget: b}
	for n := 1; ; n++ {
		text, err := er.next()
		if errors.Is(err, io.EOF) {
			ix.LongLines = er.long
			return ix.Skipped.Refusal(len(ix.Packages))
		}
		if err != nil {
			return err
		}
		info, err := entry(text, b)
		switch {
		case b.Err() != nil:
			return b.Err()
		case err != nil:
			ix.Skipped.Skip(n, err)
		default:
			ix.Packages = append(ix.Packages, info)
		}
	}
}

// entryReader reads the entries of APKINDEX, each the lines up to an empty one, into one buffer, whose growth it spends.
type entryReader struct {
	br     *bufio.Reader
	budget *apkfile.Budget
	text   []byte
	long   bool // a line was longer than MaxLineBytes
}

// next returns the text of the next entry without its last line feed, valid until the next call; io.EOF after the last.
func (e *entryReader) next() ([]byte, error) {
	e.text = e.text[:0]
	for {
		at := len(e.text)
		err := e.line()
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		line := e.text[at:]
		e.long = e.long || len(line) > MaxLineBytes
		if err == nil && len(line) > 1 { // more than its line feed
			continue
		} else if err == nil {
			e.text = e.text[:at]
		}
		if len(e.text) > 0 {
			return bytes.TrimSuffix(e.text, []byte{'\n'}), nil
		}
		if err != nil {
			return nil, io.EOF
		}
	}
}

// line appends the next line with its line feed; io.EOF with what stands after the last one.
func (e *entryReader) line() error {
	for {
		part, err := e.br.ReadSlice('\n')
		if need := len(e.text) + len(part); need > cap(e.text) {
			room := max(2*cap(e.text), need)
			if err := e.budget.Spend(int64(room)); err != nil {
				return err
			}
			e.text = append(make([]byte, 0, room), e.text...)
		}
		e.text = append(e.text, part...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return err
		}
	}
}

// lists are the letters whose value is a list. Alpine's community index goes on with a list of more than 32 KiB on a further line of the
// same letter (ocaml-compiler-libs, rocq), and apk 3.0.12 reads the lines as one list (observed on 2026-12-23).
const lists = "Dpi"

// entry reads one entry, spending what it builds. Letters Quader does not read are ignored, as apk ignores them; a letter twice is
// refused, but for the lists.
func entry(text []byte, b *apkfile.Budget) (apkfile.Info, error) {
	var i apkfile.Info
	if err := b.Spend(int64(len(text)) + apkfile.InfoBytes); err != nil {
		return i, err
	}
	var seen [256]bool
	for line := range strings.SplitSeq(string(text), "\n") {
		if len(line) < 2 || line[1] != ':' {
			return i, fmt.Errorf("the line %q is not <letter>:<value>", short(line))
		}
		k, v := line[0], line[2:]
		if seen[k] && strings.IndexByte(lists, k) < 0 {
			return i, fmt.Errorf("the field %c: stands twice", k)
		}
		seen[k] = true
		if err := set(&i, k, v, b); err != nil {
			return i, fmt.Errorf("the field %c: %w", k, err)
		}
	}
	if i.Hash == nil {
		return i, errors.New("the entry has no identity (C:)")
	}
	return i, i.Check()
}

func set(i *apkfile.Info, k byte, v string, b *apkfile.Budget) error {
	var err error
	switch k {
	case 'C':
		i.Hash, err = apkfile.ParseChecksum(v)
	case 'P':
		i.Name = v
	case 'V':
		i.Version = v
	case 'A':
		i.Arch = v
	case 'S':
		i.FileSize, err = count(v)
	case 'I':
		i.InstalledSize, err = count(v)
	case 'T':
		i.Description = v
	case 'U':
		i.URL = v
	case 'L':
		i.License = v
	case 'o':
		i.Origin = v
	case 'm':
		i.Maintainer = v
	case 't':
		i.BuildTime, err = count(v)
	case 'c':
		i.Commit = v
	case 'k':
		i.ProviderPriority, err = count(v)
	case 'D':
		i.Depends, err = deps(i.Depends, v, b)
	case 'p':
		i.Provides, err = deps(i.Provides, v, b)
	case 'i':
		i.InstallIf, err = deps(i.InstallIf, v, b)
	}
	return err
}

func count(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a number", short(s))
	}
	return n, nil
}

// deps appends the dependencies of v to out.
func deps(out []version.Dependency, v string, b *apkfile.Budget) ([]version.Dependency, error) {
	for f := range strings.FieldsSeq(v) {
		if err := b.Spend(apkfile.DependencyBytes); err != nil {
			return nil, err
		}
		d, err := version.ParseDependency(f)
		if err != nil {
			return nil, fmt.Errorf("%q is not a dependency", short(f))
		}
		out = append(out, d)
	}
	return out, nil
}

func short(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}

// Signer is a key that signs an index, with the file name of its public key in /etc/apk/keys (R-APK-011).
type Signer struct {
	KeyName string
	Key     crypto.Signer
}

// Write writes a v2 index of pkgs for the architecture directory arch (R-APK-007): every entry with the directory's architecture as
// its A:, also a noarch package's, as Alpine writes it; the entries sorted by name and then by apk's version order; the fields in the
// order of apk-tools 3.0.12, each only when the package has a value but S: and I:, which are always written, a long list on several
// lines of its letter (Q-APK-4660); DESCRIPTION cut to 160 bytes; modification times 0 and owner root. Ahead of the index member one
// RSA256 signature member per signer, in their order, the active key's first during a rotation (R-APK-012). An entry with a LongLine is the
// caller's to keep out. charge is asked for the memory of the sorted list, the text and the index member before they are made, nil for
// nobody (formats/alpine.md Q-APK-45341); its error and w's are returned as they are. What reaches w is the caller's to charge.
func Write(w io.Writer, description, arch string, pkgs []apkfile.Info, signers []Signer, charge func(n int64) error) error {
	member, err := IndexMember(description, arch, pkgs, charge)
	if err != nil {
		return err
	}
	m := apkfile.NewMembers(bytes.NewReader(member))
	body, err := m.Next()
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		return err
	}
	d := m.Digests()
	for _, s := range signers {
		sig, err := apkfile.Sign(s.Key, s.KeyName, d)
		if err != nil {
			return err
		}
		if _, err := w.Write(sig); err != nil {
			return err
		}
	}
	_, err = w.Write(member)
	return err
}

// Resign writes the index signed by signers instead of its own signature members: the index member byte for byte, so that its description
// and every entry stay as they are, ahead of it one RSA256 signature member per signer in their order (formats/alpine.md R-APK-018).
func (x *Frame) Resign(w io.Writer, signers []Signer) error {
	for _, s := range signers {
		sig, err := apkfile.Sign(s.Key, s.KeyName, x.Signed)
		if err != nil {
			return err
		}
		if _, err := w.Write(sig); err != nil {
			return err
		}
	}
	_, err := w.Write(x.member)
	return err
}

// IndexMember writes the index member alone: a gzip member of a tar of DESCRIPTION and APKINDEX. charge is Write's.
func IndexMember(description, arch string, pkgs []apkfile.Info, charge func(n int64) error) ([]byte, error) {
	if len(description) > MaxDescriptionBytes {
		description = description[:MaxDescriptionBytes]
	}
	if err := apkfile.Charge(charge, textSize(arch, pkgs)+apkfile.InfoSize*int64(len(pkgs))); err != nil {
		return nil, err
	}
	buf := apkfile.NewBuffer(charge)
	zw, err := gzip.NewWriterLevel(buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(zw)
	for _, f := range []struct {
		name string
		data []byte
	}{{"DESCRIPTION", []byte(description)}, {"APKINDEX", Text(arch, pkgs)}} {
		h := &tar.Header{
			Name: f.name, Mode: 0o644, Size: int64(len(f.data)), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg,
			Uname: "root", Gname: "root", Format: tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Text writes APKINDEX: the entries of pkgs with A: set to arch, sorted by name and version.
func Text(arch string, pkgs []apkfile.Info) []byte {
	sorted := slices.Clone(pkgs)
	slices.SortStableFunc(sorted, func(a, b apkfile.Info) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return version.Compare(a.Version, b.Version)
	})
	b := bytes.NewBuffer(make([]byte, 0, textSize(arch, pkgs)))
	for _, p := range sorted {
		writeEntry(b, arch, p)
	}
	return b.Bytes()
}

// textSize is the size of Text.
func textSize(arch string, pkgs []apkfile.Info) (n int64) {
	for i := range pkgs {
		size, _ := EntrySize(arch, pkgs[i])
		n += size
	}
	return n
}

// entryWriter is where writeEntry writes: a buffer, or the counter of EntrySize.
type entryWriter interface {
	io.ByteWriter
	io.StringWriter
}

// writeEntry writes the entry of p with A: set to arch and the empty line that ends it, a long list on several lines.
func writeEntry(b entryWriter, arch string, p apkfile.Info) {
	line := func(k byte, v string) {
		if v != "" {
			_ = b.WriteByte(k)
			_ = b.WriteByte(':')
			_, _ = b.WriteString(v)
			_ = b.WriteByte('\n')
		}
	}
	list := func(k byte, ds []version.Dependency) {
		n := 0 // the bytes of the line that is open
		for _, d := range ds {
			s := d.String()
			if n > 0 && n+len(s)+2 > listLineBytes { // the space ahead of it and the line feed
				_ = b.WriteByte('\n')
				n = 0
			}
			if n == 0 {
				_ = b.WriteByte(k)
				_ = b.WriteByte(':')
				n = 2
			} else {
				_ = b.WriteByte(' ')
				n++
			}
			_, _ = b.WriteString(s)
			n += len(s)
		}
		if n > 0 {
			_ = b.WriteByte('\n')
		}
	}
	num := func(k byte, n int64, always bool) {
		if n != 0 || always {
			line(k, strconv.FormatInt(n, 10))
		}
	}
	line('C', p.Checksum())
	line('P', p.Name)
	line('V', p.Version)
	line('A', arch)
	num('S', p.FileSize, true)
	num('I', p.InstalledSize, true)
	line('T', p.Description)
	line('U', p.URL)
	line('L', p.License)
	line('o', p.Origin)
	line('m', p.Maintainer)
	num('t', p.BuildTime, false)
	line('c', p.Commit)
	num('k', p.ProviderPriority, false)
	list('D', p.Depends)
	list('p', p.Provides)
	list('i', p.InstallIf)
	_ = b.WriteByte('\n')
}

// EntrySize is what the entry of p takes of the index of the directory arch: its bytes in APKINDEX, the empty line included, and what
// Decode spends on it beside the buffer all entries share, which grows by doubling to less than four times the largest entry in all.
func EntrySize(arch string, p apkfile.Info) (size, decoded int64) {
	var n counted
	writeEntry(&n, arch, p)
	deps := len(p.Depends) + len(p.Provides) + len(p.InstallIf)
	return int64(n), int64(n) - 2 + apkfile.InfoBytes + apkfile.DependencyBytes*int64(deps) // entry gets no empty line and no last line feed
}

// counted counts what is written to it.
type counted int64

func (c *counted) WriteByte(byte) error { *c++; return nil }

func (c *counted) WriteString(s string) (int, error) { *c += counted(len(s)); return len(s), nil }

// LongLine finds the first line the entry of p would have that is longer than MaxLineBytes: its letter and its bytes. ok is false where
// there is none.
func LongLine(p apkfile.Info) (letter byte, size int, ok bool) {
	var m lineMeter
	writeEntry(&m, p.Arch, p)
	return m.long, m.size, m.long != 0
}

// lineMeter measures the lines of an entry writeEntry writes, whose first byte is the line's letter and whose last is its line feed.
type lineMeter struct {
	letter, long byte
	n, size      int
}

func (m *lineMeter) WriteByte(c byte) error {
	if m.n == 0 {
		m.letter = c
	}
	m.n++
	if c == '\n' {
		if m.n > MaxLineBytes && m.long == 0 {
			m.long, m.size = m.letter, m.n
		}
		m.n = 0
	}
	return nil
}

func (m *lineMeter) WriteString(s string) (int, error) { m.n += len(s); return len(s), nil }

// bounded fails a member that decompresses to more than max bytes, which the kind of the member lowers once its first header is read; key
// names the bound of that kind (remote-curation.md R-CUR-034).
type bounded struct {
	r      io.Reader
	n, max int64
	key    errs.BoundKey
}

func (b *bounded) Read(p []byte) (int, error) {
	if room := b.max - b.n + 1; int64(len(p)) > room { // one byte over is how an excess is noticed
		p = p[:max(room, 0)]
	}
	n, err := b.r.Read(p)
	b.n += int64(n)
	if b.n > b.max {
		return n, untrusted.TooLarge(fmt.Sprintf("a member decompresses to more than %d bytes", b.max), errs.WithBound(b.key, b.max, b.n))
	}
	return n, err
}

// padding reads what stands after a member's tar to the member's end, where the gzip reader checks its trailer: nothing but zeros.
func padding(body io.Reader) error {
	zeros, err := untrusted.OnlyZeros(body)
	switch {
	case err != nil:
		return refusal(err, "a member is not valid gzip")
	case !zeros:
		return apkfile.InvalidIndex("a member holds data after the end of its tar")
	}
	return nil
}

// refusal keeps a crossed bound and the failure of the source, and turns a broken archive or gzip stream into a refusal, as it does what the
// guard over the header blocks refused, with the guard's own sentence.
func refusal(err error, detail string) error {
	if untrusted.IsTooLarge(err) {
		return err
	}
	if e, ok := errs.As(err); ok && e.Code == untrusted.CodeRefused {
		return apkfile.InvalidIndex(e.Detail)
	}
	if apkfile.Broken(err) {
		return apkfile.InvalidIndex(detail)
	}
	return err
}
