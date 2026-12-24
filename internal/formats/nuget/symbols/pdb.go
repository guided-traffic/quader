package symbols

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// The identity of a .pdb as a debugger asks for it (R-NUGET-021): the Simple Symbol Query Protocol's key
// "<file>/<index>/<file>" of dotnet/symstore's key conventions, and for a Portable PDB the checksum of the PE/COFF PDB
// checksum entry that a debugger sends in SymbolChecksum. Every number of a .pdb is upstream or client input: each offset,
// count and size is checked against the file before it is used, and a file that breaks a rule is [ErrUnparseable], never a
// panic or an unbounded read (R-ARCH-028).

// ErrUnparseable: the streams of the .pdb cannot be read as its kind declares them. The job that indexes a symbol package
// records it as index_error "unparseable" (R-NUGET-021).
var ErrUnparseable = errors.New("the .pdb cannot be parsed")

// Identity is what the key of one .pdb is made of.
type Identity struct {
	Kind Kind
	// Index is the middle segment of the key, lower-cased: the GUID as 32 hexadecimal digits (.NET's Guid "N" format: the
	// first three fields as little-endian integers) followed by "ffffffff" for a Portable PDB, by the age in hexadecimal
	// without leading zeros for a Windows PDB.
	Index string
	// Checksum is the SHA-256 of a Portable PDB with its 20-byte PDB ID zeroed (the PE/COFF PDB checksum entry); nil for a
	// Windows PDB, whose checksum R-NUGET-021 does not check.
	Checksum []byte
}

// Key is the symbol key of a file named name (the entry's last path segment) with this identity, lower-cased as every key
// is stored and compared (R-NUGET-021).
func (id Identity) Key(name string) string {
	file := strings.ToLower(path.Base(strings.ReplaceAll(name, `\`, "/")))
	return file + "/" + id.Index + "/" + file
}

// Folder is the folder of a version's extracted PDBs and of a remote's cached symbol files in the storage layout of
// R-NUGET-005.
const Folder = ".symbols"

// FilePath is the canonical path of a PDB extracted from a version's symbol package: "{lower_id}/{lower_version}/.symbols/"
// and the entry's path in the package (R-NUGET-005, R-NUGET-021). The entry path passed the name rules of the archive reader,
// so every segment is a valid path segment.
func FilePath(lowerID, lowerVersion, entryPath string) string {
	return lowerID + "/" + lowerVersion + "/" + Folder + "/" + entryPath
}

// IsPDB reports whether an entry of a symbol package is a .pdb by its name.
func IsPDB(entryPath string) bool { return strings.EqualFold(path.Ext(entryPath), ".pdb") }

// portableAge is the age segment of every Portable PDB's key (SSQP key conventions: UInt32.MaxValue in its place). A Windows PDB of
// that age ([reservedAge]) would take a Portable PDB's key, so none is read.
const (
	portableAge = "ffffffff"
	reservedAge = 0xFFFFFFFF
)

// Identify reads the identity of the .pdb in r, size bytes long. A file that is no PDB of either kind, or whose streams
// break their layout, is [ErrUnparseable]; an error of r is returned as it is, so that a caller tells a broken file from a
// read that may succeed later.
func Identify(ctx context.Context, r io.ReaderAt, size int64) (Identity, error) {
	head := make([]byte, min(size, int64(len(windowsMagic)+8)))
	if _, err := r.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return Identity{}, err
	}
	switch kind, ok := Sniff(head); {
	case !ok:
		return Identity{}, unparseable("the file is neither a Portable PDB nor a Windows PDB")
	case kind == Portable:
		return portable(ctx, r, size)
	default:
		return windows(ctx, r, size)
	}
}

func unparseable(detail string) error { return fmt.Errorf("%w: %s", ErrUnparseable, detail) }

// The bounds of a Portable PDB's metadata root (ECMA-335 II.24.2.1): a version string of at most 255 bytes and its NUL,
// rounded up to four, and stream headers of at most 32 name bytes each.
const (
	maxVersionLength = 256
	maxStreams       = 64
	streamHeaderMax  = 8 + 32
	pdbIDBytes       = 20
)

// portable reads the PDB ID at the start of the #Pdb stream and hashes the file with it zeroed.
func portable(ctx context.Context, r io.ReaderAt, size int64) (Identity, error) {
	rootMax := int64(16 + maxVersionLength + 4 + maxStreams*streamHeaderMax)
	root := make([]byte, min(size, rootMax))
	if _, err := r.ReadAt(root, 0); err != nil && !errors.Is(err, io.EOF) {
		return Identity{}, err
	}
	off, err := pdbStream(root, size)
	if err != nil {
		return Identity{}, err
	}
	pdbID := make([]byte, pdbIDBytes)
	if _, err := r.ReadAt(pdbID, off); err != nil {
		if errors.Is(err, io.EOF) {
			return Identity{}, unparseable("the #Pdb stream ends before its PDB ID")
		}
		return Identity{}, err
	}
	sum, err := zeroedSHA256(ctx, r, size, off)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Kind: Portable, Index: guidN(pdbID[:16]) + portableAge, Checksum: sum}, nil
}

// pdbStream finds the offset of the #Pdb stream in the metadata root, checked to hold a whole PDB ID within the file.
func pdbStream(root []byte, size int64) (int64, error) {
	if len(root) < 16 {
		return 0, unparseable("the metadata root is cut short")
	}
	vlen := int(binary.LittleEndian.Uint32(root[12:16]))
	if vlen > maxVersionLength || vlen%4 != 0 {
		return 0, unparseable("the metadata root's version length is out of bounds")
	}
	at := 16 + vlen
	if len(root) < at+4 {
		return 0, unparseable("the metadata root is cut short")
	}
	n := int(binary.LittleEndian.Uint16(root[at+2 : at+4]))
	if n == 0 || n > maxStreams {
		return 0, unparseable("the metadata root's stream count is out of bounds")
	}
	at += 4
	for range n {
		if len(root) < at+9 {
			return 0, unparseable("a stream header is cut short")
		}
		off, sz := int64(binary.LittleEndian.Uint32(root[at:])), int64(binary.LittleEndian.Uint32(root[at+4:]))
		rest := root[at+8:]
		end := bytes.IndexByte(rest[:min(len(rest), 32)], 0)
		if end < 0 {
			return 0, unparseable("a stream name is not terminated within 32 bytes")
		}
		if string(rest[:end]) == "#Pdb" {
			if sz < pdbIDBytes || off+pdbIDBytes > size {
				return 0, unparseable("the #Pdb stream is too short for its PDB ID")
			}
			return off, nil
		}
		at += 8 + (end+4)/4*4 // the name, its NUL and the padding to four bytes
	}
	return 0, unparseable("the metadata root has no #Pdb stream")
}

// zeroedSHA256 is the PE/COFF PDB checksum of a Portable PDB: SHA-256 over the whole file with the 20 bytes of the PDB ID at
// off read as zeroes.
func zeroedSHA256(ctx context.Context, r io.ReaderAt, size, off int64) ([]byte, error) {
	h := sha256.New()
	buf := make([]byte, 64<<10)
	for at := int64(0); at < size; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := r.ReadAt(buf[:min(int64(len(buf)), size-at)], at)
		if n == 0 && err != nil {
			if errors.Is(err, io.EOF) {
				return nil, unparseable("the file is shorter than its size")
			}
			return nil, err
		}
		chunk := buf[:n]
		// The part of the PDB ID within this chunk reads as zeroes.
		if lo, hi := max(off, at), min(off+pdbIDBytes, at+int64(n)); lo < hi {
			clear(chunk[lo-at : hi-at])
		}
		h.Write(chunk)
		at += int64(n)
	}
	return h.Sum(nil), nil
}

// The MSF 7.00 container of a Windows PDB (LLVM's "The MSF File Format"): a superblock, a block map naming the blocks of the
// stream directory, the directory naming the size and the blocks of every stream. Stream 1 is the PDB info stream with the
// signature GUID, stream 3 the DBI stream, whose age dotnet/symstore puts into the key when its header is valid.
const (
	superBlockBytes   = 56
	maxDirectoryBytes = 64 << 20
	maxMSFStreams     = 1 << 20
	nilStream         = 0xFFFFFFFF
	infoStream        = 1
	dbiStream         = 3
)

// windows reads the GUID of the PDB info stream and the age of the DBI stream (the info stream's when the DBI header is not
// valid), as dotnet/symstore's PDBFileKeyGenerator builds a key.
func windows(_ context.Context, r io.ReaderAt, size int64) (Identity, error) {
	sb := make([]byte, superBlockBytes)
	if _, err := r.ReadAt(sb, 0); err != nil {
		if errors.Is(err, io.EOF) {
			return Identity{}, unparseable("the MSF superblock is cut short")
		}
		return Identity{}, err
	}
	if string(sb[:len(windowsMagic)]) != windowsMagic || string(sb[len(windowsMagic):32]) != "\r\n\x1aDS\x00\x00\x00" {
		return Identity{}, unparseable("the MSF superblock's signature is damaged")
	}
	m := msf{r: r, size: size, block: int64(binary.LittleEndian.Uint32(sb[32:])), blocks: int64(binary.LittleEndian.Uint32(sb[40:]))}
	dirBytes := int64(binary.LittleEndian.Uint32(sb[44:]))
	mapAt := int64(binary.LittleEndian.Uint32(sb[52:]))
	switch m.block {
	case 512, 1024, 2048, 4096, 8192, 16384, 32768:
	default:
		return Identity{}, unparseable("the MSF block size is not one of the sizes an MSF container uses")
	}
	if dirBytes < 4 || dirBytes > maxDirectoryBytes {
		return Identity{}, unparseable("the MSF stream directory's size is out of bounds")
	}
	// The block map: the blocks of the directory, as one array from the block it starts in.
	dirBlocks := (dirBytes + m.block - 1) / m.block
	raw, err := m.readAt(mapAt*m.block, dirBlocks*4)
	if err != nil {
		return Identity{}, err
	}
	dir := stream{m: &m, size: dirBytes}
	for i := range dirBlocks {
		dir.blocks = append(dir.blocks, int64(binary.LittleEndian.Uint32(raw[i*4:])))
	}
	streams, err := directory(&dir, &m)
	if err != nil {
		return Identity{}, err
	}
	if len(streams) <= infoStream || streams[infoStream].size < 28 {
		return Identity{}, unparseable("the PDB info stream is missing or too short")
	}
	info, err := streams[infoStream].read(0, 28)
	if err != nil {
		return Identity{}, err
	}
	age := binary.LittleEndian.Uint32(info[8:12])
	if len(streams) > dbiStream && streams[dbiStream].size >= 12 {
		dbi, err := streams[dbiStream].read(0, 12)
		if err != nil {
			return Identity{}, err
		}
		if binary.LittleEndian.Uint32(dbi[0:4]) == 0xFFFFFFFF { // VersionSignature -1: a valid DBI header
			age = binary.LittleEndian.Uint32(dbi[8:12])
		}
	}
	if age == reservedAge {
		return Identity{}, unparseable("the age is the value the key conventions keep for a Portable PDB")
	}
	return Identity{Kind: Windows, Index: guidN(info[12:28]) + fmt.Sprintf("%x", age)}, nil
}

// msf is the container being read.
type msf struct {
	r             io.ReaderAt
	size          int64
	block, blocks int64
}

// readAt reads n bytes at off of the file, refusing a range outside it.
func (m *msf) readAt(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off+n > m.size {
		return nil, unparseable("an MSF structure lies outside the file")
	}
	buf := make([]byte, n)
	if _, err := m.r.ReadAt(buf, off); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, unparseable("the file is shorter than its size")
		}
		return nil, err
	}
	return buf, nil
}

// stream is one stream of the container: its size and the blocks it lies in.
type stream struct {
	m      *msf
	size   int64
	blocks []int64
}

// read reads n bytes at off of the stream, block by block.
func (s *stream) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off+n > s.size {
		return nil, unparseable("a read passes the end of an MSF stream")
	}
	out := make([]byte, 0, n)
	for n > 0 {
		i, in := off/s.m.block, off%s.m.block
		if i >= int64(len(s.blocks)) {
			return nil, unparseable("an MSF stream has fewer blocks than its size needs")
		}
		b := s.blocks[i]
		if b <= 0 || b >= s.m.blocks {
			return nil, unparseable("an MSF stream names a block outside the container")
		}
		take := min(n, s.m.block-in)
		chunk, err := s.m.readAt(b*s.m.block+in, take)
		if err != nil {
			return nil, err
		}
		out = append(out, chunk...)
		off, n = off+take, n-take
	}
	return out, nil
}

// directory reads the stream directory: the number of streams, their sizes and the blocks of each. Only the streams up to
// the DBI stream are kept; the blocks of the others are not read.
func directory(dir *stream, m *msf) ([]stream, error) {
	head, err := dir.read(0, 4)
	if err != nil {
		return nil, err
	}
	n := int64(binary.LittleEndian.Uint32(head))
	if n > maxMSFStreams || 4+n*4 > dir.size {
		return nil, unparseable("the MSF stream count is out of bounds")
	}
	sizes, err := dir.read(4, n*4)
	if err != nil {
		return nil, err
	}
	keep := min(n, dbiStream+1)
	out := make([]stream, keep)
	at := 4 + n*4
	for i := range keep {
		sz := int64(binary.LittleEndian.Uint32(sizes[i*4:]))
		if sz == nilStream {
			sz = 0
		}
		if sz > m.size {
			return nil, unparseable("an MSF stream is larger than the file")
		}
		count := (sz + m.block - 1) / m.block
		raw, err := dir.read(at, count*4)
		if err != nil {
			return nil, err
		}
		out[i] = stream{m: m, size: sz}
		for j := range count {
			out[i].blocks = append(out[i].blocks, int64(binary.LittleEndian.Uint32(raw[j*4:])))
		}
		at += count * 4
	}
	return out, nil
}

// guidN formats 16 GUID bytes as .NET's Guid.ToString("N") does: the first three fields as little-endian integers, the last
// eight bytes in order, lower-case and without separators.
func guidN(b []byte) string {
	return fmt.Sprintf("%08x%04x%04x%x", binary.LittleEndian.Uint32(b[0:4]), binary.LittleEndian.Uint16(b[4:6]),
		binary.LittleEndian.Uint16(b[6:8]), b[8:16])
}
