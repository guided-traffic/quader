package symbols

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

// Which PDBs an assembly names (R-NUGET-021): the CodeView entries of a PE file's debug directory, each the GUID and the age of the PDB
// the build wrote beside the assembly. The indexing of a symbol package holds each .pdb to them (Q-NUGET-34920). An assembly is client
// input: every offset and count is checked against the file before it is used, no buffer has a size the file states beyond the bounds
// below, and nothing but the headers, the debug directory and its CodeView records is read (R-ARCH-028).

// assemblyExtensions are the extensions of the files that carry a debug directory, in lower case.
func assemblyExtensions() []string { return []string{".dll", ".exe", ".winmd"} }

// IsAssembly reports whether an entry of a package is an assembly by its name.
func IsAssembly(entryPath string) bool {
	return slices.Contains(assemblyExtensions(), strings.ToLower(path.Ext(entryPath)))
}

// AssembliesBeside are the paths a build gives the assembly of the .pdb at entryPath.
func AssembliesBeside(entryPath string) []string {
	out := assemblyExtensions()
	for i, ext := range out {
		out[i] = strings.TrimSuffix(entryPath, path.Ext(entryPath)) + ext
	}
	return out
}

// The layout of a PE file up to its debug directory (the PE format, "Optional Header", "Section Table" and ".debug"), with the bounds of
// what is read of it: an image has at most 96 sections, and a build writes a handful of debug entries.
const (
	dosHeaderBytes    = 64
	coffHeaderBytes   = 4 + 20 // the signature "PE\0\0" and the COFF header
	sectionBytes      = 40
	maxSections       = 96
	debugEntryBytes   = 28
	maxDebugEntries   = 64
	codeViewBytes     = 24 // "RSDS", the GUID, the age; the path that follows is not read
	debugDirectory    = 6  // the index of the debug directory among the data directories
	debugTypeCodeView = 2
	// portableMinor is the minor version of a CodeView entry that names a Portable PDB ("PM").
	portableMinor = 0x504d
)

// errNoImage: the file breaks the layout of a PE file, or it has no debug directory.
var errNoImage = errors.New("the file is no PE image with a debug directory")

// AssemblyIndexes reads which PDBs the assembly in r, size bytes long, names, each as the [Identity.Index] of that PDB. A file that is no
// PE image, has no debug directory or breaks its layout names nothing, and so does a record that does; an error of r is returned as it is.
func AssemblyIndexes(r io.ReaderAt, size int64) ([]string, error) {
	f := image{r: r, size: size}
	entries, err := f.debugEntries()
	if err != nil {
		return nil, unlessBroken(err)
	}
	var out []string
	for e := range slices.Chunk(entries, debugEntryBytes) {
		index, err := f.codeView(e)
		if err := unlessBroken(err); err != nil {
			return nil, err
		}
		if index != "" {
			out = append(out, index)
		}
	}
	return out, nil
}

// unlessBroken keeps an error of the reader and drops the one of a file that breaks the layout.
func unlessBroken(err error) error {
	if errors.Is(err, errNoImage) {
		return nil
	}
	return err
}

// image is the PE file being read.
type image struct {
	r    io.ReaderAt
	size int64
}

// at reads n bytes at off, n within the bounds above; a range outside the file is errNoImage.
func (f image) at(off, n int64) ([]byte, error) {
	if off < 0 || off > f.size-n {
		return nil, errNoImage
	}
	buf := make([]byte, n)
	if m, err := f.r.ReadAt(buf, off); int64(m) < n {
		if errors.Is(err, io.EOF) {
			return nil, errNoImage
		}
		return nil, err
	}
	return buf, nil
}

// debugEntries reads the debug directory, a whole number of entries.
func (f image) debugEntries() ([]byte, error) {
	dos, err := f.at(0, dosHeaderBytes)
	if err != nil {
		return nil, err
	}
	pe := int64(binary.LittleEndian.Uint32(dos[60:]))
	if string(dos[:2]) != "MZ" {
		return nil, errNoImage
	}
	coff, err := f.at(pe, coffHeaderBytes)
	if err != nil {
		return nil, err
	}
	sections, optional := int64(binary.LittleEndian.Uint16(coff[6:])), int64(binary.LittleEndian.Uint16(coff[20:]))
	if string(coff[:4]) != "PE\x00\x00" || sections > maxSections {
		return nil, errNoImage
	}
	rva, n, err := f.debugAddress(pe+coffHeaderBytes, optional)
	if err != nil {
		return nil, err
	}
	if n -= n % debugEntryBytes; n == 0 || n > maxDebugEntries*debugEntryBytes {
		return nil, errNoImage
	}
	table, err := f.at(pe+coffHeaderBytes+optional, sections*sectionBytes)
	if err != nil {
		return nil, err
	}
	for s := range slices.Chunk(table, sectionBytes) {
		start, raw, off := int64(binary.LittleEndian.Uint32(s[12:])), int64(binary.LittleEndian.Uint32(s[16:])), int64(binary.LittleEndian.Uint32(s[20:]))
		if rva >= start && rva+n <= start+raw {
			return f.at(off+rva-start, n)
		}
	}
	return nil, errNoImage
}

// debugAddress reads the address and the size of the debug directory from the optional header at off, n bytes long.
func (f image) debugAddress(off, n int64) (rva, size int64, err error) {
	magic, err := f.at(off, 2)
	if err != nil {
		return 0, 0, err
	}
	var dirs int64 // where the data directories begin, after their count
	switch binary.LittleEndian.Uint16(magic) {
	case 0x10b: // PE32
		dirs = 96
	case 0x20b: // PE32+
		dirs = 112
	default:
		return 0, 0, errNoImage
	}
	end := dirs + (debugDirectory+1)*8
	if n < end {
		return 0, 0, errNoImage
	}
	h, err := f.at(off, end)
	if err != nil {
		return 0, 0, err
	}
	if binary.LittleEndian.Uint32(h[dirs-4:]) <= debugDirectory {
		return 0, 0, errNoImage
	}
	return int64(binary.LittleEndian.Uint32(h[end-8:])), int64(binary.LittleEndian.Uint32(h[end-4:])), nil
}

// codeView reads the index of the PDB one debug entry names, empty for an entry of another type. The age of a Portable PDB's index is the
// value the key conventions keep for it, so an entry that names a Windows PDB of that age names none.
func (f image) codeView(entry []byte) (string, error) {
	if binary.LittleEndian.Uint32(entry[12:]) != debugTypeCodeView || binary.LittleEndian.Uint32(entry[16:]) < codeViewBytes {
		return "", nil
	}
	rec, err := f.at(int64(binary.LittleEndian.Uint32(entry[24:])), codeViewBytes)
	if err != nil {
		return "", err
	}
	age := binary.LittleEndian.Uint32(rec[20:])
	switch {
	case string(rec[:4]) != "RSDS":
		return "", nil
	case binary.LittleEndian.Uint16(entry[10:]) == portableMinor:
		return guidN(rec[4:20]) + portableAge, nil
	case age == reservedAge:
		return "", nil
	}
	return guidN(rec[4:20]) + fmt.Sprintf("%x", age), nil
}
