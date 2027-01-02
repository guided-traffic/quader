// Package crate reads a .crate, the gzip-compressed tar a publish carries, within R-ARCH-028's bounds (formats/cargo.md R-CARGO-007):
// every entry below the folder <name>-<version>/, no link, at most [MaxEntries] entries, Cargo.toml at that folder's root of at most
// [MaxManifestBytes], whose [package] must name the publish's crate and version and whose dependencies and features the format holds the
// publish to. The SHA-256 of the bytes read is the index line's
// cksum. Nothing is unpacked and no entry name is a file-system path.
//
// It is a leaf: it imports errs, internal/formats/untrusted, github.com/BurntSushi/toml and the standard library only.
package crate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The bounds of a .crate (R-CARGO-007).
const (
	// MaxEntries bounds the entries of the tar in place of R-ARCH-028's default (Q-CARGO-15590): crates that carry a C or C++ library's
	// sources hold more. The walk keeps the names alone, which have a bound of their own and are charged to the request's work memory.
	MaxEntries = 50_000
	// MaxManifestBytes bounds Cargo.toml.
	MaxManifestBytes = 1 << 20
)

// Want is what the publish says of the .crate: the name and version the folder and the manifest must name, and the links and
// rust-version the manifest must name too where either side sets one.
type Want struct {
	Name, Version      string
	Links, RustVersion string
	// PathOnly says that a path alone asks, which names no links and no rust-version, so neither is compared.
	PathOnly bool
}

// Crate is what the read learned of a .crate.
type Crate struct {
	Manifest Manifest
	// SHA256 is the digest of the bytes read, the .crate's checksum.
	SHA256 [sha256.Size]byte
	// Size is the number of bytes read.
	Size int64
	// Entries is the number of tar entries.
	Entries int
}

// Cksum is the index line's cksum: the SHA-256 in lower-case hexadecimal.
func (c Crate) Cksum() string { return hex.EncodeToString(c.SHA256[:]) }

// Read reads the .crate in r to its end within l and the bounds of R-CARGO-007, and checks it against want: every entry below
// <name>-<version>/, no link, Cargo.toml there once and in one spelling, its [package] naming want (R-CARGO-007). A .crate it does not
// read is 400 cargo_invalid_crate naming the entry and the rule, a manifest that names something else 400 cargo_manifest_mismatch; the
// end of ctx and a failure of r pass through.
func Read(ctx context.Context, r io.Reader, l untrusted.Limits, want Want) (Crate, error) {
	l = l.Tighten(untrusted.Limits{ManifestEntryBytes: MaxManifestBytes})
	ctx, cancel := l.Context(ctx)
	defer cancel()
	h := sha256.New()
	counted := &counter{r: io.TeeReader(r, h)}
	reserved := untrusted.ReservedNames(untrusted.ReserveName(manifestPath(want)))
	tr := untrusted.NewTarGz(ctx, counted, l, reserved, untrusted.PassBounds(MaxEntries, 0))
	defer tr.Close()
	c, manifest, script, err := walk(ctx, tr, want)
	if err != nil {
		return Crate{}, refusal(ctx, err)
	}
	if manifest == nil {
		return Crate{}, invalidCrate("it holds no %s", manifestPath(want))
	}
	if c.Manifest, err = ParseManifest(manifest); err != nil {
		return Crate{}, err
	}
	c.Manifest.Code.atRoot(script)
	if err := c.Manifest.Check(want); err != nil {
		return Crate{}, err
	}
	copy(c.SHA256[:], h.Sum(nil))
	c.Size = counted.n
	return c, nil
}

// walk reads the entries to the end: the bytes of Cargo.toml, nil where the .crate holds none, and whether build.rs lies at the root.
func walk(ctx context.Context, tr *untrusted.TarReader, want Want) (c Crate, manifest []byte, script bool, err error) {
	root, wanted := folder(want), manifestPath(want)
	for {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return Crate{Entries: tr.Entries()}, manifest, script, nil
		}
		if err != nil {
			return Crate{}, nil, false, err
		}
		if err := untrusted.Ended(ctx); err != nil {
			return Crate{}, nil, false, err
		}
		name := strings.TrimSuffix(e.Name, "/")
		if name == root && !e.Dir || name != root && (!strings.HasPrefix(name, root+"/") || path.Clean(name) != name) {
			return Crate{}, nil, false, invalidCrate("the entry %q is not below %s/", cut(e.Name), root)
		}
		if name == wanted && !e.Dir {
			if manifest, err = tr.ReadEntry(MaxManifestBytes); err != nil {
				return Crate{}, nil, false, err
			}
		}
		script = script || name == root+"/"+buildScript && !e.Dir
	}
}

func folder(want Want) string { return want.Name + "-" + want.Version }

// manifestPath is the one Cargo.toml read; it has one spelling in the .crate (Q-ARCH-1586).
func manifestPath(want Want) string { return folder(want) + "/Cargo.toml" }

// refusal turns a bound or a structure the tar reader refuses into 400 cargo_invalid_crate; the format's own refusals, the end of the
// context and a failure of the source pass through.
func refusal(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	var e *errs.Error
	if errors.As(err, &e) && e.Code == errs.CodeCargoInvalidCrate {
		return err
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		detail := "it does not read"
		if errors.As(err, &e) && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return errs.E(errs.Invalid, errs.CodeCargoInvalidCrate, "The .crate is not one Quader reads: "+detail+".", errs.WithCause(err))
	}
	return err
}

func invalidCrate(format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeCargoInvalidCrate, "The .crate is not one Quader reads: "+fmt.Sprintf(format, a...)+".")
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

// cut shortens a string of the archive to a length an error detail can repeat.
func cut(s string) string {
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}
