package untrusted

import (
	"archive/tar"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
)

// EqualCopies passes over a second copy of a regular file whose name is spelled as the first and whose size and SHA-256 are the first's
// (Q-HELM-46): whichever of the two a client takes, it is the file handed out. It is the rule of a format whose own tool writes such
// archives and whose client reads them. A copy counts against Limits.Entries and the declared bytes and is held to every other rule. One
// of other content is refused with [CopiesDiffer]; another spelling of the name, a link and a directory stay a name used twice.
//
// The reader hashes every regular file, also one its caller passes over: what the caller leaves unread is read at the next Next, held to
// the cap of the inflated bytes as any content passed over, and neither to the ratio of an entry nor to Limits.UncompressedBytes.
func EqualCopies() TarOption { return equalCopies(0) }

// EqualCopiesAndModes is [EqualCopies] for a format whose client runs files of the archive (a source distribution's build): a second copy
// that is not executable as the first is stays a name used twice, since the tools that unpack a source distribution do not agree on
// which copy's executable bit holds.
func EqualCopiesAndModes() TarOption { return equalCopies(0o111) }

func equalCopies(mode int64) TarOption {
	return func(t *TarReader) {
		t.copies = &fileCopies{files: map[string]heldFile{}, mode: mode, sum: sha256.New(), buf: make([]byte, 32<<10)}
	}
}

// fileCopies is what the files of an archive hold, by their cleaned names. A nil one is the reader without the option: it knows no copy.
type fileCopies struct {
	files map[string]heldFile
	mode  int64  // the bits of the mode that belong to a file's identity
	key   string // the cleaned name of the file whose content passes, empty between two
	open  heldFile
	sum   hash.Hash
	buf   []byte
}

type heldFile struct {
	name string // as the archive spells it
	size int64
	mode int64 // the bits of fileCopies.mode
	sum  [sha256.Size]byte
}

// holds is whether h, whose cleaned name was used before, may be a copy of a file: its content then decides.
func (c *fileCopies) holds(key string, h *tar.Header) bool {
	if c == nil || h.Typeflag != tar.TypeReg {
		return false
	}
	first, ok := c.files[key]
	return ok && first.name == h.Name && first.mode == h.Mode&c.mode
}

// keeps is what the name costs beside its cleaned form, where the two differ.
func (c *fileCopies) keeps(key, name string) int64 {
	if c == nil || name == key {
		return 0
	}
	return int64(len(name))
}

// begin starts the hash of a file.
func (c *fileCopies) begin(key string, h *tar.Header) {
	if c != nil {
		c.sum.Reset()
		c.key, c.open = key, heldFile{name: h.Name, size: h.Size, mode: h.Mode & c.mode}
	}
}

// again is whether the file begun last is a second one of its name.
func (c *fileCopies) again() bool {
	if c == nil || c.key == "" {
		return false
	}
	_, ok := c.files[c.key]
	return ok
}

func (c *fileCopies) write(p []byte) {
	if c != nil {
		c.sum.Write(p)
	}
}

// settle ends the hash of the file begun last, reading what is left of it from r, and holds a copy against the first.
func (c *fileCopies) settle(r io.Reader) error {
	if c == nil || c.key == "" {
		return nil
	}
	first, copied := c.files[c.key]
	same := !copied || first.size == c.open.size
	if same {
		if _, err := io.CopyBuffer(c.sum, r, c.buf); err != nil {
			return err
		}
		c.sum.Sum(c.open.sum[:0])
		same = !copied || first.sum == c.open.sum
	}
	if !same {
		return Refused(fmt.Sprintf("the archive holds the file %q twice, and the two copies differ", shorten(c.open.name)),
			errs.WithCause(&CopiesDiffer{Name: c.open.name}))
	}
	c.files[c.key], c.key = c.open, ""
	return nil
}
