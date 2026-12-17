package apkfile

import (
	"bufio"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // G505: the identity of a v2 package is SHA-1 by the format (H-4025), and RSA signatures name it
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"hash"
	"io"
)

// Members splits a stream of concatenated gzip members at their boundaries, as a v2 package and a v2 index are written. It hands
// the gzip reader exactly the bytes of one member (it is an io.ByteReader, so the reader buffers nothing ahead) and hashes the
// compressed bytes of the current member while they are consumed.
type Members struct {
	br      *bufio.Reader
	n       int64 // bytes consumed from the source
	start   int64 // where the current member began
	pending []byte
	hashes  []hash.Hash
	zr      *gzip.Reader
}

// NewMembers reads the members of r.
func NewMembers(r io.Reader) *Members { return &Members{br: bufio.NewReaderSize(r, 32<<10)} }

// ReadByte is the byte the gzip reader consumes next.
func (m *Members) ReadByte() (byte, error) {
	b, err := m.br.ReadByte()
	if err == nil {
		m.n++
		if m.hashes != nil {
			m.pending = append(m.pending, b)
			if len(m.pending) >= 4096 {
				m.flush()
			}
		}
	}
	return b, err
}

// Read reads raw bytes, counted and hashed as ReadByte's.
func (m *Members) Read(p []byte) (int, error) {
	n, err := m.br.Read(p)
	m.n += int64(n)
	if m.hashes != nil && n > 0 {
		m.flush()
		for _, h := range m.hashes {
			h.Write(p[:n])
		}
	}
	return n, err
}

func (m *Members) flush() {
	for _, h := range m.hashes {
		h.Write(m.pending)
	}
	m.pending = m.pending[:0]
}

// Consumed is the number of bytes read from the source so far.
func (m *Members) Consumed() int64 { return m.n }

// InMember is the number of compressed bytes of the current member consumed so far.
func (m *Members) InMember() int64 { return m.n - m.start }

// AtEnd reports whether the source has no byte left.
func (m *Members) AtEnd() (bool, error) {
	_, err := m.br.Peek(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}
	return false, err
}

// Begin starts hashing the bytes that follow: the three digests when all is true, else SHA-256 alone.
func (m *Members) Begin(all bool) {
	m.start = m.n
	m.pending = m.pending[:0]
	if all {
		m.hashes = []hash.Hash{sha1.New(), sha256.New(), sha512.New()} //nolint:gosec // G401: see the import
	} else {
		m.hashes = []hash.Hash{sha256.New()}
	}
}

// Next begins the next member and returns its decompressed content, which ends where the member ends; io.EOF when the source has
// ended. A member that is not gzip is ErrNotGzip.
func (m *Members) Next() (io.Reader, error) {
	end, err := m.AtEnd()
	if err != nil {
		return nil, err
	}
	if end {
		return nil, io.EOF
	}
	m.Begin(true)
	if m.zr == nil {
		m.zr, err = gzip.NewReader(m)
	} else {
		err = m.zr.Reset(m)
	}
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, gzip.ErrHeader) {
			return nil, ErrNotGzip
		}
		return nil, err
	}
	m.zr.Multistream(false)
	return m.zr, nil
}

// ErrNotGzip is the error of a member that does not start with a gzip header.
var ErrNotGzip = errors.New("not a gzip member")

// Digests ends the hashing Begin or Next started and returns what was hashed: the bytes consumed since.
func (m *Members) Digests() Digests {
	m.flush()
	var d Digests
	if len(m.hashes) == 3 {
		d.SHA1, d.SHA256, d.SHA512 = m.hashes[0].Sum(nil), m.hashes[1].Sum(nil), m.hashes[2].Sum(nil)
	} else if len(m.hashes) == 1 {
		d.SHA256 = m.hashes[0].Sum(nil)
	}
	m.hashes = nil
	return d
}
