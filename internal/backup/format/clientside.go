package format

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"filippo.io/age"
)

// ClientSideAge is manifest.encryption.clientSide of a backup whose table files are encrypted to age recipients (R-BAK-027).
const ClientSideAge = "age"

// maxKeyFile bounds a recipients or identity file: a few lines of keys and comments.
const maxKeyFile = 1 << 20

// The hybrid keys of age wrap a file's key with ML-KEM-768 and X25519 together. They are the only type a backup takes (Q-BAK-192): a
// backup is kept for years, and whoever copies the target today must not read it once X25519 is broken.
const (
	hybridKeygen      = "make a post-quantum key with age-keygen -pq (age 1.3 or newer)"
	classicalPublic   = "age1"
	hybridPublic      = "age1pq1"
	classicalIdentity = "AGE-SECRET-KEY-1"
)

// Recipients are the hybrid age recipients of backup.encryption.recipients_file (R-BAK-027): public keys only, so the backup pod
// holds nothing that decrypts what it writes (R-BAK-028).
type Recipients struct {
	list []age.Recipient
	keys []string
}

// LoadRecipients reads a recipients file.
func LoadRecipients(path string) (*Recipients, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the operator's configuration
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ParseRecipients(f)
}

// ParseRecipients parses one hybrid age recipient (age1pq1…) per line; blank lines and lines starting with # are skipped, as in the
// files of the age tool. A recipient listed twice counts once; at least one is required. A refused line is not repeated: it may be an
// identity put into the wrong file.
func ParseRecipients(r io.Reader) (*Recipients, error) {
	out := &Recipients{}
	err := keyLines(r, func(n int, line string) error {
		if strings.HasPrefix(line, classicalPublic) && !strings.HasPrefix(line, hybridPublic) {
			return fmt.Errorf("line %d is a classical age recipient (X25519), which a backup no longer takes: %s", n, hybridKeygen)
		}
		rec, err := age.ParseHybridRecipient(line)
		if err != nil {
			return fmt.Errorf("line %d is no age recipient of the post-quantum type (age1pq1…): %s", n, hybridKeygen)
		}
		if k := rec.String(); !slices.Contains(out.keys, k) {
			out.list, out.keys = append(out.list, rec), append(out.keys, k)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out.keys) == 0 {
		return nil, errors.New("the file lists no age recipient")
	}
	return out, nil
}

// Keys are the recipients' public keys, in the order of the file: what the manifest records.
func (r *Recipients) Keys() []string { return append([]string{}, r.keys...) }

// Encrypt returns a writer that encrypts what it is given to every recipient and writes the age file to w. Its Close writes the
// last chunk and must be called before w is closed.
func (r *Recipients) Encrypt(w io.Writer) (io.WriteCloser, error) { return age.Encrypt(w, r.list...) }

// Identities are the hybrid age identities of --identity-file (R-BAK-027): the private keys that open an encrypted backup.
type Identities struct {
	list []age.Identity
	keys []string // the public key of each, for the message that names what was given
}

// LoadIdentities reads an identity file, the output of age-keygen -pq.
func LoadIdentities(path string) (*Identities, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the operator's flag
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ParseIdentities(f)
}

// ParseIdentities parses one hybrid age identity (AGE-SECRET-KEY-PQ-1…) per line; blank lines and comments are skipped. At least one
// is required. A refused line is a secret and is not repeated.
func ParseIdentities(r io.Reader) (*Identities, error) {
	out := &Identities{}
	err := keyLines(r, func(n int, line string) error {
		if strings.HasPrefix(line, classicalIdentity) {
			return fmt.Errorf("line %d is a classical age identity (X25519), which opens no backup of this release: %s", n, hybridKeygen)
		}
		id, err := age.ParseHybridIdentity(line)
		if err != nil {
			return fmt.Errorf("line %d is no age identity of the post-quantum type (AGE-SECRET-KEY-PQ-1…): %s", n, hybridKeygen)
		}
		out.list, out.keys = append(out.list, id), append(out.keys, id.Recipient().String())
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out.list) == 0 {
		return nil, errors.New("the file holds no age identity")
	}
	return out, nil
}

// Keys are the public keys of the identities.
func (i *Identities) Keys() []string {
	if i == nil {
		return nil
	}
	return append([]string{}, i.keys...)
}

// Opens reports whether one of the identities is one of the backup's recipients. A backup that is not encrypted client-side needs
// none.
func (i *Identities) Opens(m *Manifest) bool {
	if m.Encryption.ClientSide == nil {
		return true
	}
	if i == nil {
		return false
	}
	for _, k := range i.keys {
		if slices.Contains(m.Encryption.Recipients, k) {
			return true
		}
	}
	return false
}

// Open returns the plain bytes of a table file of the backup m read from stored: stored itself for a backup without client-side
// encryption, the decrypted age file otherwise. It reads the age header from stored at once.
func (i *Identities) Open(m *Manifest, stored io.Reader) (io.Reader, error) {
	cs := m.Encryption.ClientSide
	switch {
	case cs == nil:
		return stored, nil
	case *cs != ClientSideAge:
		return nil, fmt.Errorf("backup %s is encrypted client-side with %q, which this binary does not know", m.BackupID, *cs)
	case i == nil:
		return nil, fmt.Errorf("backup %s is encrypted to the age recipients %s and no identity is given", m.BackupID, ShortKeys(m.Encryption.Recipients))
	}
	return age.Decrypt(stored, i.list...)
}

// ShortKeys lists public keys for a message, each by its two ends: a hybrid key has some 2,000 characters, and its first ones, which
// age-keygen writes into the identity file too, tell it from another.
func ShortKeys(keys []string) string {
	short := make([]string, len(keys))
	for i, k := range keys {
		if len(k) > 40 {
			k = k[:24] + "…" + k[len(k)-8:]
		}
		short[i] = k
	}
	return strings.Join(short, ", ")
}

// keyLines calls fn with every line of r that is neither blank nor a comment, trimmed, with its number.
func keyLines(r io.Reader, fn func(n int, line string) error) error {
	lr := &io.LimitedReader{R: r, N: maxKeyFile + 1}
	sc := bufio.NewScanner(lr)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := fn(n, line); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if lr.N == 0 {
		return fmt.Errorf("the file is longer than %d bytes", maxKeyFile)
	}
	return nil
}
