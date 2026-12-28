package nugettest

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
)

// Assembly is the smallest .dll that names PDBs as a build's does: the headers of a PE32 image, one section, and in it the debug directory
// with one CodeView entry per index, each a [symbols.Identity.Index]: 32 hexadecimal digits of the GUID, then the age, "ffffffff" for a
// Portable PDB. An index that does not read panics.
func Assembly(indexes ...string) []byte {
	const (
		pe, section = 64, 64 + 24 + 224 // the PE signature after the DOS header, the section table after the optional header
		at, rva     = 512, 0x2000       // where the section lies in the file and in memory
	)
	le := binary.LittleEndian
	u32 := func(n int) uint32 { return uint32(n) } //nolint:gosec // G115: offsets and sizes within a file of a few hundred bytes
	body := make([]byte, 28*len(indexes))
	for i, index := range indexes {
		rec := codeView(index)
		e := body[28*i:]
		if index[32:] == "ffffffff" {
			le.PutUint16(e[8:], 0x0100)
			le.PutUint16(e[10:], 0x504d) // "PM": a Portable PDB
			le.PutUint32(rec[20:], 1)
		}
		le.PutUint32(e[12:], 2) // CodeView
		le.PutUint32(e[16:], u32(len(rec)))
		le.PutUint32(e[20:], u32(rva+len(body)))
		le.PutUint32(e[24:], u32(at+len(body)))
		body = append(body, rec...)
	}
	f := make([]byte, at, at+len(body))
	copy(f, "MZ")
	le.PutUint32(f[60:], pe)
	copy(f[pe:], "PE\x00\x00")
	le.PutUint16(f[pe+4:], 0x14c) // i386, which stands for any CPU
	le.PutUint16(f[pe+6:], 1)     // one section
	le.PutUint16(f[pe+20:], 224)  // the optional header of a PE32 image
	optional := f[pe+24:]
	le.PutUint16(optional, 0x10b)
	le.PutUint32(optional[92:], 16) // the data directories, the debug directory the seventh
	le.PutUint32(optional[96+6*8:], rva)
	le.PutUint32(optional[96+6*8+4:], u32(28*len(indexes)))
	copy(f[section:], ".text")
	le.PutUint32(f[section+8:], u32(len(body)))
	le.PutUint32(f[section+12:], rva)
	le.PutUint32(f[section+16:], u32(len(body)))
	le.PutUint32(f[section+20:], at)
	return append(f, body...)
}

// codeView is the record of a CodeView entry: "RSDS", the GUID, the age and the PDB's name.
func codeView(index string) []byte {
	if len(index) < 33 {
		panic(fmt.Sprintf("nugettest: %q is no PDB index", index))
	}
	g, err := hex.DecodeString(index[:32])
	if err != nil {
		panic(err)
	}
	age, err := strconv.ParseUint(index[32:], 16, 32)
	if err != nil {
		panic(err)
	}
	// .NET's "N" form writes the first three fields as numbers, the file holds them little-endian.
	rec := append([]byte("RSDS"), g[3], g[2], g[1], g[0], g[5], g[4], g[7], g[6])
	rec = binary.LittleEndian.AppendUint32(append(rec, g[8:]...), uint32(age))
	return append(rec, "a.pdb\x00"...)
}
