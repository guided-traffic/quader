// Package gemfile reads a .gem within R-ARCH-028's bounds (formats/rubygems.md R-GEMS-004): the plain tar of metadata.gz,
// data.tar.gz, checksums.yaml.gz and their signatures; the specification in metadata.gz, read from YAML's node tree against the closed
// list of RubyGems' classes; the digests checksums.yaml.gz names, checked against the entries as read. data.tar.gz is not unpacked:
// its digests are taken while it streams. Nothing is written and no entry name is a file-system path. After the tar's zeros the file ends,
// or one CR LF ends it (Q-GEMS-67).
//
//	.gem (tar) ─┬─ metadata.gz ────────▶ gunzip ─▶ YAML node tree ─▶ Spec
//	            ├─ data.tar.gz ────────▶ SHA-1, SHA-256, SHA-512
//	            ├─ checksums.yaml.gz ──▶ gunzip ─▶ digests ─▶ compared with the entries'
//	            └─ <entry>.sig ────────▶ kept for a later check of the signatures
//
// It is a leaf: it imports errs, workmem, internal/formats/untrusted, internal/formats/yamlscan, the RubyGems leaves names and gemver,
// go.yaml.in/yaml/v3 and the standard library only.
package gemfile

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1" //nolint:gosec // checksums.yaml.gz of RubyGems 2 names SHA1; it is compared, never trusted alone
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/yamlscan"
)

// The bounds of a .gem (R-GEMS-004).
const (
	// MaxEntries bounds the entries of the tar.
	MaxEntries = 16
	// MaxMetadataBytes bounds metadata.gz as it stands in the tar.
	MaxMetadataBytes = 1 << 20
	// MaxSpecBytes bounds metadata.gz gunzipped, the specification's YAML.
	MaxSpecBytes = 4 << 20
	// MaxChecksumsBytes bounds checksums.yaml.gz, in the tar and gunzipped.
	MaxChecksumsBytes = 64 << 10
	// MaxSignatureBytes bounds one <entry>.sig.
	MaxSignatureBytes = 64 << 10
	// maxChecksumIndicators bounds the YAML of checksums.yaml.gz: three algorithms of three entries need about twenty.
	maxChecksumIndicators = 64
)

// The entries a .gem holds.
const (
	Metadata  = "metadata.gz"
	Data      = "data.tar.gz"
	Checksums = "checksums.yaml.gz"
	sigSuffix = ".sig"
)

// The algorithms checksums.yaml.gz may name: RubyGems 2 wrote SHA1 and SHA512, RubyGems 3 and 4 write SHA256 and SHA512.
const (
	SHA1   = "SHA1"
	SHA256 = "SHA256"
	SHA512 = "SHA512"
)

// ErrChecksum is the cause of the refusal of a gem one of whose entries is not the digest checksums.yaml.gz names: the check of a
// gem's signatures tells it from a gem it does not read (R-GEMS-027).
var ErrChecksum = errors.New("gemfile: an entry's digest is not the one checksums.yaml.gz names")

// Entry is one digested entry of the tar.
type Entry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Digests are the entry's digests in lower-case hexadecimal by algorithm: SHA1, SHA256 and SHA512.
	Digests map[string]string `json:"digests"`
}

// Gem is what the read learned of a .gem.
type Gem struct {
	Spec Spec
	// SHA256 is the digest of the bytes read, the gem's checksum in the compact index.
	SHA256 [sha256.Size]byte
	// Size is the number of bytes read.
	Size int64
	// Entries are metadata.gz, data.tar.gz and checksums.yaml.gz as far as present, in the order of the tar.
	Entries []Entry
	// Signatures are the <entry>.sig entries by the entry they sign; they are kept, not checked.
	Signatures map[string][]byte
	// Checksummed is true when the gem holds checksums.yaml.gz, every digest of which matched.
	Checksummed bool
}

// Checksum is the gem's SHA-256 in lower-case hexadecimal.
func (g Gem) Checksum() string { return hex.EncodeToString(g.SHA256[:]) }

// FileName is <full>.gem of the specification's name, version and platform as RubyGems writes it today, the name `gem build` gives the
// file. A repository may keep it under another (R-GEMS-003).
func (g Gem) FileName() string { return g.Spec.Full().String() + ".gem" }

// Read reads the .gem in r to its end within l tightened to the bounds of R-GEMS-004. A gem it does not read is
// 422 rubygems_invalid_gem naming the entry and the rule, a name, version, requirement or platform the specification holds that RubyGems'
// grammar refuses its own code of the same kind; the end of ctx, the request's memory guard and a failure of r pass through.
func Read(ctx context.Context, r io.Reader, l untrusted.Limits) (Gem, error) {
	l = l.Tighten(untrusted.Limits{
		Entries:            MaxEntries,
		UncompressedBytes:  MaxMetadataBytes + MaxChecksumsBytes + 3*MaxSignatureBytes,
		ManifestEntryBytes: MaxMetadataBytes,
	})
	ctx, cancel := l.Context(ctx)
	defer cancel()
	h := sha256.New()
	counted := &counter{r: io.TeeReader(r, h)}
	tr := untrusted.NewTarGz(ctx, counted, l, untrusted.Uncompressed(), untrusted.NoExtensionHeaders(), untrusted.LineBreakAtEnd())
	defer tr.Close()
	parts, err := walk(ctx, tr)
	if err != nil {
		return Gem{}, refusal(ctx, err)
	}
	g := Gem{Entries: parts.entries, Signatures: parts.sigs}
	if err := parts.complete(); err != nil {
		return Gem{}, err
	}
	if parts.checksums != nil {
		if err := verify(parts.checksums, parts.entries); err != nil {
			return Gem{}, err
		}
		g.Checksummed = true
	}
	doc, err := gunzip(parts.metadata, Metadata, MaxSpecBytes)
	if err != nil {
		return Gem{}, err
	}
	if g.Spec, err = parseSpec(ctx, doc); err != nil {
		return Gem{}, err
	}
	copy(g.SHA256[:], h.Sum(nil))
	g.Size = counted.n
	return g, nil
}

// ReadSignatures reads the <entry>.sig entries of the .gem in r by the entry they sign, within the bounds of [Read], and nothing else: the
// detector of a stored gem's signatures (R-GEMS-027) needs only to know which it holds. An entry no .gem holds refuses it as [Read] does.
func ReadSignatures(ctx context.Context, r io.Reader, l untrusted.Limits) (map[string][]byte, error) {
	l = l.Tighten(untrusted.Limits{Entries: MaxEntries, UncompressedBytes: 3 * MaxSignatureBytes})
	ctx, cancel := l.Context(ctx)
	defer cancel()
	tr := untrusted.NewTarGz(ctx, r, l, untrusted.Uncompressed(), untrusted.NoExtensionHeaders(), untrusted.LineBreakAtEnd())
	defer tr.Close()
	sigs := map[string][]byte{}
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return sigs, nil
		}
		if err != nil {
			return nil, refusal(ctx, err)
		}
		if e.Dir || e.Link || strings.Contains(e.Name, "/") {
			return nil, invalidGem("the entry %q is not a file at the root of the tar", cut(e.Name))
		}
		signed, isSig := strings.CutSuffix(e.Name, sigSuffix)
		switch {
		case isSig && known(signed):
			sig, err := tr.ReadEntry(MaxSignatureBytes)
			if err != nil {
				return nil, refusal(ctx, err)
			}
			sigs[signed] = sig
		case known(e.Name):
			if _, err := tr.Stream(io.Discard); err != nil {
				return nil, refusal(ctx, err)
			}
		default:
			return nil, invalidGem("the entry %q is none of %s, %s, %s and their signatures", cut(e.Name), Metadata, Data, Checksums)
		}
	}
}

// parts is what the walk over the tar collected.
type parts struct {
	entries   []Entry
	sigs      map[string][]byte
	metadata  []byte
	checksums []byte
}

func walk(ctx context.Context, tr *untrusted.TarReader) (parts, error) {
	p := parts{sigs: map[string][]byte{}}
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return p, nil
		}
		if err != nil {
			return parts{}, err
		}
		if err := untrusted.Ended(ctx); err != nil {
			return parts{}, err
		}
		if err := p.take(tr, e); err != nil {
			return parts{}, err
		}
	}
}

// take reads one entry: a known entry is digested and, but for data.tar.gz, kept; a signature kept; anything else refuses the gem.
func (p *parts) take(tr *untrusted.TarReader, e untrusted.Entry) error {
	if e.Dir || e.Link || strings.Contains(e.Name, "/") {
		return invalidGem("the entry %q is not a file at the root of the tar", cut(e.Name))
	}
	if signed, ok := strings.CutSuffix(e.Name, sigSuffix); ok && known(signed) {
		sig, err := tr.ReadEntry(MaxSignatureBytes)
		if err != nil {
			return err
		}
		p.sigs[signed] = sig
		return nil
	}
	d := newDigests()
	switch e.Name {
	case Metadata, Checksums:
		max := int64(MaxMetadataBytes)
		if e.Name == Checksums {
			max = MaxChecksumsBytes
		}
		b, err := tr.ReadEntry(max)
		if err != nil {
			return err
		}
		d.write(b)
		if e.Name == Metadata {
			p.metadata = b
		} else {
			p.checksums = b
		}
	case Data:
		if _, err := tr.Stream(d); err != nil {
			return err
		}
	default:
		return invalidGem("the entry %q is none of %s, %s, %s and their signatures", cut(e.Name), Metadata, Data, Checksums)
	}
	p.entries = append(p.entries, Entry{Name: e.Name, Size: d.n, Digests: d.hex()})
	return nil
}

// complete refuses a gem without its specification or its content, and a signature of an entry the gem does not hold.
func (p *parts) complete() error {
	present := map[string]bool{}
	for _, e := range p.entries {
		present[e.Name] = true
	}
	switch {
	case !present[Metadata]:
		return invalidGem("it holds no %s", Metadata)
	case !present[Data]:
		return invalidGem("it holds no %s", Data)
	}
	for signed := range p.sigs {
		if !present[signed] {
			return invalidGem("it holds %s%s but no %s", signed, sigSuffix, signed)
		}
	}
	return nil
}

func known(name string) bool { return name == Metadata || name == Data || name == Checksums }

// verify compares the digests checksums.yaml.gz names with the entries' as read, as Gem::Package#verify_checksums does: every
// algorithm it names must be one of SHA1, SHA256 and SHA512, and every entry it names one the gem holds with that digest.
func verify(gz []byte, entries []Entry) error {
	doc, err := gunzip(gz, Checksums, MaxChecksumsBytes)
	if err != nil {
		return err
	}
	if yamlscan.Indicators(doc) > maxChecksumIndicators {
		return invalidGem("%s names more than its three entries", Checksums)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil || root.Kind != yaml.DocumentNode || len(root.Content) != 1 {
		return invalidGem("%s is not a mapping of algorithms to digests", Checksums)
	}
	algos, order, err := fields(root.Content[0], Checksums, "!!map")
	if err != nil {
		return err
	}
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	sort.Strings(order)
	for _, algo := range order {
		if algo != SHA1 && algo != SHA256 && algo != SHA512 {
			return invalidGem("%s names the algorithm %q, which is none of SHA1, SHA256 and SHA512", Checksums, cut(algo))
		}
		files, list, err := fields(algos[algo], Checksums+"'s "+algo, "!!map")
		if err != nil {
			return err
		}
		for _, name := range list {
			want, err := str(files[name], Checksums+"'s "+algo+" of "+cut(name))
			if err != nil {
				return err
			}
			e, ok := byName[name]
			if !ok {
				return invalidGem("%s names %q, which the gem does not hold", Checksums, cut(name))
			}
			if e.Digests[algo] != strings.ToLower(want) {
				err := invalidGem("the %s of %s is not the one %s names", algo, name, Checksums)
				err.Err = ErrChecksum
				return err
			}
		}
	}
	return nil
}

// gunzip inflates one gzip member of at most max bytes; a second member, data after it, a broken stream or a checksum that does not
// match refuses the gem.
func gunzip(b []byte, name string, max int64) ([]byte, error) {
	br := bytes.NewReader(b)
	zr, err := gzip.NewReader(br)
	if err != nil {
		return nil, invalidGem("%s is not gzip", name)
	}
	zr.Multistream(false)
	out, err := untrusted.ReadAll(zr, max)
	switch {
	case untrusted.IsTooLarge(err):
		return nil, invalidGem("%s unpacks to more than %d bytes", name, max)
	case err != nil:
		return nil, invalidGem("%s is not gzip: %s", name, cut(err.Error()))
	case br.Len() > 0:
		return nil, invalidGem("%s holds data after its gzip stream", name)
	}
	return out, nil
}

// digests takes SHA-1, SHA-256 and SHA-512 of one entry at once: checksums.yaml.gz follows data.tar.gz in the tar and may name any of
// them.
type digests struct {
	sums map[string]hash.Hash
	n    int64
}

func newDigests() *digests {
	return &digests{sums: map[string]hash.Hash{SHA1: sha1.New(), SHA256: sha256.New(), SHA512: sha512.New()}} //nolint:gosec // see the import
}

func (d *digests) Write(b []byte) (int, error) {
	d.write(b)
	return len(b), nil
}

func (d *digests) write(b []byte) {
	for _, h := range d.sums {
		h.Write(b)
	}
	d.n += int64(len(b))
}

func (d *digests) hex() map[string]string {
	out := make(map[string]string, len(d.sums))
	for algo, h := range d.sums {
		out[algo] = hex.EncodeToString(h.Sum(nil))
	}
	return out
}

// refusal turns a bound or a structure the tar reader refuses into 422 rubygems_invalid_gem; the format's own refusals, the end of the
// context and a failure of the source pass through.
func refusal(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodeRubyGemsInvalidGem {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		detail := "it does not read"
		if errors.As(err, &e) && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidGem, "The .gem is not one Quader reads: "+detail+".", errs.WithCause(err))
	}
	return err
}

func invalidGem(format string, a ...any) *errs.Error {
	return errs.E(errs.Unprocessable, errs.CodeRubyGemsInvalidGem, "The .gem is not one Quader reads: "+fmt.Sprintf(format, a...)+".")
}

// counter counts the bytes the tar reader took from the source.
type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// cut shortens a string of the gem to a length an error detail can repeat.
func cut(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
