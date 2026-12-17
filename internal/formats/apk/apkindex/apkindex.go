// Package apkindex reads and writes apk's v2 index, APKINDEX.tar.gz (formats/alpine.md R-APK-007): zero to eight signature members,
// each a gzip member of one tar entry .SIGN.<type>.<key file name> cut before the end-of-archive blocks, then the index member, a
// gzip member of a tar of DESCRIPTION and APKINDEX. A signature covers the bytes of the index member. APKINDEX is one entry per
// package, lines `<letter>:<value>`, an empty line after each. It is written from the manual pages and observed bytes, not from
// apk-tools' code (Q-APK-13), and imports only the standard library, errs, untrusted and the apk leaves.
package apkindex

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxDescriptionBytes is where the writer cuts a description (R-APK-007).
const MaxDescriptionBytes = 160

// Index is what the reading of a v2 index yields.
type Index struct {
	Description string
	Packages    []apkfile.Info
	Signatures  []apkfile.Signature
	// Signed holds the digests of the index member, the bytes every signature covers.
	Signed apkfile.Digests
	// memberAt is where the index member begins in the bytes Read read: the member a virtual repository signs again (Resign).
	memberAt int64
}

// ErrNoTrustedSignature is the error of an index that no RSA signature member verifies with a key of the set.
var ErrNoTrustedSignature = errors.New("no signature member verifies with a key of the set")

// Verify checks the index's signature members in their order with every key of the set: the name a member gives its key is a hint,
// and a pasted key has none (R-APK-016). It returns the index in keys of the first key that verifies the first member any key
// verifies. DSA members are skipped (H-4027).
func (ix *Index) Verify(keys []*rsa.PublicKey) (int, error) {
	for _, s := range ix.Signatures {
		for i, k := range keys {
			if s.Verify(k, ix.Signed) == nil {
				return i, nil
			}
		}
	}
	return -1, ErrNoTrustedSignature
}

// Read reads a v2 index from r within lim: the index member decompresses to at most UncompressedBytes and by at most Ratio:1, its
// tar holds DESCRIPTION and APKINDEX once each and nothing else. Every package must have a valid name, version and architecture and
// an identity (C:). A refusal is 422 content_refused (apkfile.InvalidIndex), a crossed bound 413, a failure of r is returned as it is.
func Read(r io.Reader, lim untrusted.Limits) (*Index, error) {
	lim = untrusted.DefaultLimits().Tighten(lim)
	m := apkfile.NewMembers(r)
	ix := &Index{}
	var text []byte
	for text == nil {
		body, err := m.Next()
		switch {
		case errors.Is(err, io.EOF):
			return nil, apkfile.InvalidIndex("there is no index member")
		case errors.Is(err, apkfile.ErrNotGzip):
			return nil, apkfile.InvalidIndex("a member is not gzip")
		case err != nil:
			return nil, err
		}
		bounded := untrusted.Limit(&ratio{r: body, m: m, ratio: int64(lim.Ratio)}, lim.UncompressedBytes)
		tr := tar.NewReader(bounded)
		h, err := tr.Next()
		if err != nil {
			return nil, refusal(err, "a member holds no tar entry")
		}
		if typ, key, ok := apkfile.ParseSignatureName(h.Name); ok {
			if len(ix.Signatures) == apkfile.MaxSignatures {
				return nil, apkfile.InvalidIndex(fmt.Sprintf("the index has more than %d signatures", apkfile.MaxSignatures))
			}
			sig, err := readSignature(tr, h, typ, key)
			if err != nil {
				return nil, err
			}
			ix.Signatures = append(ix.Signatures, sig)
			if err := drain(bounded); err != nil {
				return nil, err
			}
			m.Digests()
			continue
		}
		if ix.Description, text, err = readIndexMember(tr, h); err != nil {
			return nil, err
		}
		if err := drain(bounded); err != nil {
			return nil, err
		}
		ix.Signed = m.Digests()
		ix.memberAt = m.Consumed() - m.InMember()
	}
	if end, err := m.AtEnd(); err != nil || !end {
		if err != nil {
			return nil, err
		}
		return nil, apkfile.InvalidIndex("bytes follow the index member")
	}
	pkgs, err := parse(text)
	if err != nil {
		return nil, apkfile.InvalidIndex(err.Error())
	}
	ix.Packages = pkgs
	return ix, nil
}

func readSignature(tr *tar.Reader, h *tar.Header, typ, key string) (apkfile.Signature, error) {
	if h.Typeflag != tar.TypeReg {
		return apkfile.Signature{}, apkfile.InvalidIndex("a signature is not a regular file")
	}
	if h.Size > apkfile.MaxSignatureBytes {
		return apkfile.Signature{}, untrusted.TooLarge(fmt.Sprintf("a signature is larger than %d bytes", apkfile.MaxSignatureBytes))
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

// readIndexMember reads DESCRIPTION and APKINDEX, the first entry being h.
func readIndexMember(tr *tar.Reader, h *tar.Header) (string, []byte, error) {
	var desc, text []byte
	for {
		if h.Typeflag != tar.TypeReg {
			return "", nil, apkfile.InvalidIndex(fmt.Sprintf("%q is not a regular file", h.Name))
		}
		var to *[]byte
		switch h.Name {
		case "DESCRIPTION":
			to = &desc
		case "APKINDEX":
			to = &text
		default:
			return "", nil, apkfile.InvalidIndex(fmt.Sprintf("the index member holds %q", h.Name))
		}
		if *to != nil {
			return "", nil, apkfile.InvalidIndex(fmt.Sprintf("the index member holds %s twice", h.Name))
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return "", nil, refusal(err, "the index member cannot be read")
		}
		*to = b
		var next error
		if h, next = tr.Next(); errors.Is(next, io.EOF) {
			break
		} else if next != nil {
			return "", nil, refusal(next, "the index member cannot be read")
		}
	}
	if text == nil {
		return "", nil, apkfile.InvalidIndex("the index member holds no APKINDEX")
	}
	return string(desc), text, nil
}

// parse reads the entries of APKINDEX.
func parse(text []byte) ([]apkfile.Info, error) {
	var out []apkfile.Info
	for n, para := range bytes.Split(text, []byte("\n\n")) {
		para = bytes.Trim(para, "\n")
		if len(para) == 0 {
			continue
		}
		info, err := entry(string(para))
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", n+1, err)
		}
		out = append(out, info)
	}
	return out, nil
}

// entry reads one entry. Letters Quader does not read are ignored, as apk ignores them; a letter twice is refused.
func entry(para string) (apkfile.Info, error) {
	var i apkfile.Info
	seen := map[byte]bool{}
	for _, line := range strings.Split(para, "\n") {
		if len(line) < 2 || line[1] != ':' {
			return i, fmt.Errorf("the line %q is not <letter>:<value>", short(line))
		}
		k, v := line[0], line[2:]
		if seen[k] {
			return i, fmt.Errorf("the field %c: stands twice", k)
		}
		seen[k] = true
		if err := set(&i, k, v); err != nil {
			return i, fmt.Errorf("the field %c: %w", k, err)
		}
	}
	if i.Hash == nil {
		return i, errors.New("the entry has no identity (C:)")
	}
	return i, i.Check()
}

func set(i *apkfile.Info, k byte, v string) error {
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
		i.Depends, err = deps(v)
	case 'p':
		i.Provides, err = deps(v)
	case 'i':
		i.InstallIf, err = deps(v)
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

func deps(v string) ([]version.Dependency, error) {
	var out []version.Dependency
	for _, f := range strings.Fields(v) {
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
// order of apk-tools 3.0.12, each only when the package has a value but S: and I:, which are always written; DESCRIPTION cut to 160
// bytes; modification times 0 and owner root. Ahead of the index member one RSA256 signature member per signer, in their order, the
// active key's first during a rotation (R-APK-012).
func Write(w io.Writer, description, arch string, pkgs []apkfile.Info, signers []Signer) error {
	member, err := IndexMember(description, arch, pkgs)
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

// Resign writes the index doc, the bytes Read read into ix, signed by signers instead of its own signature members: the index member
// byte for byte, so that its description and every entry stay as they are, ahead of it one RSA256 signature member per signer in their
// order (formats/alpine.md R-APK-018). A doc whose index member is not the one Read read is refused.
func (ix *Index) Resign(w io.Writer, doc []byte, signers []Signer) error {
	if ix.memberAt < 0 || ix.memberAt > int64(len(doc)) {
		return errors.New("apkindex: the bytes are not the index that was read")
	}
	member := doc[ix.memberAt:]
	if sum := sha256.Sum256(member); !bytes.Equal(sum[:], ix.Signed.SHA256) {
		return errors.New("apkindex: the bytes are not the index that was read")
	}
	for _, s := range signers {
		sig, err := apkfile.Sign(s.Key, s.KeyName, ix.Signed)
		if err != nil {
			return err
		}
		if _, err := w.Write(sig); err != nil {
			return err
		}
	}
	_, err := w.Write(member)
	return err
}

// IndexMember writes the index member alone: a gzip member of a tar of DESCRIPTION and APKINDEX.
func IndexMember(description, arch string, pkgs []apkfile.Info) ([]byte, error) {
	if len(description) > MaxDescriptionBytes {
		description = description[:MaxDescriptionBytes]
	}
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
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
	var b bytes.Buffer
	for _, p := range sorted {
		line := func(k byte, v string) {
			if v != "" {
				b.WriteByte(k)
				b.WriteByte(':')
				b.WriteString(v)
				b.WriteByte('\n')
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
		line('D', joined(p.Depends))
		line('p', joined(p.Provides))
		line('i', joined(p.InstallIf))
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func joined(ds []version.Dependency) string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.String()
	}
	return strings.Join(out, " ")
}

// ratio fails a member that decompresses by more than ratio:1 of the compressed bytes consumed.
type ratio struct {
	r     io.Reader
	m     *apkfile.Members
	n     int64
	ratio int64
}

const ratioSlack = 128 << 10

func (r *ratio) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.n += int64(n)
	if r.n > r.ratio*r.m.InMember()+ratioSlack {
		return n, untrusted.TooLarge(fmt.Sprintf("the index compresses by more than %d:1", r.ratio))
	}
	return n, err
}

// drain reads a member to its end, where the gzip reader checks its trailer.
func drain(body io.Reader) error {
	if _, err := io.Copy(io.Discard, body); err != nil {
		return refusal(err, "a member is not valid gzip")
	}
	return nil
}

// refusal keeps a crossed bound and the failure of the source, and turns a broken archive or gzip stream into a refusal.
func refusal(err error, detail string) error {
	if untrusted.IsTooLarge(err) {
		return err
	}
	if apkfile.Broken(err) {
		return apkfile.InvalidIndex(detail)
	}
	return err
}
