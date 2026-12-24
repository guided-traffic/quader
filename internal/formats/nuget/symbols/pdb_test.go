package symbols_test

import (
	"archive/zip"
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/nuget/symbols"
)

// debuggerView is what a debugger reads of an assembly to ask a symbol server for its PDB (dotnet/symstore's
// PEFileKeyGenerator): the CodeView entry's GUID, age and PDB path, and the PDB checksum entry. It is read here with the
// standard library's PE reader and its own few lines, independently of the parser under test.
type debuggerView struct {
	guid     [16]byte
	age      uint32
	pdbPath  string
	portable bool
	checksum string // "SHA256:<hex>" as SymbolChecksum carries it
}

func readDebuggerView(t *testing.T, dll []byte) debuggerView {
	t.Helper()
	f, err := pe.NewFile(bytes.NewReader(dll))
	if err != nil {
		t.Fatal(err)
	}
	var dd pe.DataDirectory
	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		dd = oh.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_DEBUG]
	case *pe.OptionalHeader64:
		dd = oh.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_DEBUG]
	}
	fileOff := func(rva uint32) int {
		for _, s := range f.Sections {
			if rva >= s.VirtualAddress && rva < s.VirtualAddress+s.VirtualSize {
				return int(rva - s.VirtualAddress + s.Offset)
			}
		}
		t.Fatalf("RVA %x lies in no section", rva)
		return 0
	}
	var v debuggerView
	at := fileOff(dd.VirtualAddress)
	for i := 0; i < int(dd.Size)/28; i++ {
		e := dll[at+i*28 : at+(i+1)*28]
		major, minor := binary.LittleEndian.Uint16(e[8:]), binary.LittleEndian.Uint16(e[10:])
		typ, size, ptr := binary.LittleEndian.Uint32(e[12:]), binary.LittleEndian.Uint32(e[16:]), binary.LittleEndian.Uint32(e[24:])
		data := dll[ptr : ptr+size]
		switch typ {
		case 2: // CodeView: "RSDS", GUID, age, path
			if string(data[:4]) != "RSDS" {
				t.Fatal("the CodeView entry is no RSDS record")
			}
			copy(v.guid[:], data[4:20])
			v.age = binary.LittleEndian.Uint32(data[20:24])
			v.pdbPath = strings.TrimRight(string(data[24:]), "\x00")
			v.portable = major == 0x0100 && minor == 0x504d // "PM": a Portable PDB
		case 19: // PDB checksum: the algorithm's name, NUL, the checksum
			name, sum, _ := bytes.Cut(data, []byte{0})
			v.checksum = string(name) + ":" + strings.ToUpper(hex.EncodeToString(sum))
		}
	}
	return v
}

// pdbOf takes the .pdb out of a symbol package.
func pdbOf(t *testing.T, snupkg []byte) (string, []byte) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(snupkg), int64(len(snupkg)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".pdb") {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			return f.Name, b
		}
	}
	t.Fatal("the symbol package holds no .pdb")
	return "", nil
}

// TestR_NUGET_021_ThePortablePdbKeyAndChecksumAreTheOnesADebuggerAsksFor: the symbol package and the assembly a .NET 10 SDK
// built (testdata, 12 KB together): the key the parser derives from the .pdb is the key the assembly's CodeView entry leads a
// debugger to (the GUID in .NET's "N" form, FFFFFFFF in place of the age, the file name lower-cased), and the checksum is the
// one of the assembly's PDB checksum entry, which the debugger sends as SymbolChecksum.
func TestR_NUGET_021_ThePortablePdbKeyAndChecksumAreTheOnesADebuggerAsksFor(t *testing.T) {
	dll, err := os.ReadFile("testdata/Acme.Symbols.dll")
	if err != nil {
		t.Fatal(err)
	}
	snupkg, err := os.ReadFile("testdata/Acme.Symbols.1.0.0.snupkg")
	if err != nil {
		t.Fatal(err)
	}
	view := readDebuggerView(t, dll)
	if !view.portable || view.checksum == "" {
		t.Fatalf("the assembly does not point at a Portable PDB with a checksum: %+v", view)
	}
	name, pdb := pdbOf(t, snupkg)
	id, err := symbols.Identify(context.Background(), bytes.NewReader(pdb), int64(len(pdb)))
	if err != nil {
		t.Fatal(err)
	}
	file := strings.ToLower(view.pdbPath[strings.LastIndexAny(view.pdbPath, `/\`)+1:])
	g := view.guid
	want := file + "/" + strings.ToLower(hex.EncodeToString([]byte{g[3], g[2], g[1], g[0], g[5], g[4], g[7], g[6]})+hex.EncodeToString(g[8:])) + "ffffffff/" + file
	if got := id.Key(name); got != want || id.Kind != symbols.Portable {
		t.Fatalf("key %q (%s), the debugger asks for %q", got, id.Kind, want)
	}
	if got := "SHA256:" + strings.ToUpper(hex.EncodeToString(id.Checksum)); got != view.checksum {
		t.Fatalf("checksum %s, the assembly names %s", got, view.checksum)
	}
}

// msfFile builds a Windows PDB of 512-byte blocks: the superblock, two free block maps, the block map, the directory, the
// PDB info stream (stream 1) and, unless dbi is nil, the DBI stream (stream 3).
func msfFile(guid [16]byte, infoAge uint32, dbi []byte) []byte {
	const bs = 512
	blocks := 7
	f := make([]byte, blocks*bs)
	copy(f, "Microsoft C/C++ MSF 7.00\r\n\x1aDS\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint32(f[32:], bs)
	le.PutUint32(f[36:], 1)
	le.PutUint32(f[40:], uint32(blocks))
	streams := []uint32{0, 28, 0, uint32(len(dbi))}
	dir := le.AppendUint32(nil, uint32(len(streams)))
	for _, s := range streams {
		dir = le.AppendUint32(dir, s)
	}
	dir = le.AppendUint32(dir, 5) // stream 1 in block 5
	if len(dbi) > 0 {
		dir = le.AppendUint32(dir, 6) // stream 3 in block 6
	}
	le.PutUint32(f[44:], uint32(len(dir)))
	le.PutUint32(f[52:], 3)   // the block map is block 3
	le.PutUint32(f[3*bs:], 4) // the directory is block 4
	copy(f[4*bs:], dir)
	info := f[5*bs:]
	le.PutUint32(info[0:], 20000404)
	le.PutUint32(info[4:], 0x5f3c2a1b)
	le.PutUint32(info[8:], infoAge)
	copy(info[12:], guid[:])
	copy(f[6*bs:], dbi)
	return f
}

// TestR_NUGET_021_TheWindowsPdbKeyIsItsGuidAndTheDbiAge: a Windows PDB's key is the GUID of its info stream in .NET's "N"
// form followed by the age in hexadecimal without leading zeros, the DBI stream's age when its header is valid, else the info
// stream's, as dotnet/symstore's PDBFileKeyGenerator builds it.
func TestR_NUGET_021_TheWindowsPdbKeyIsItsGuidAndTheDbiAge(t *testing.T) {
	guid := [16]byte{0xf6, 0x72, 0x7b, 0x49, 0x0a, 0x39, 0xfc, 0x44, 0x87, 0x8e, 0x5a, 0x2d, 0x63, 0xb6, 0xcc, 0x4b}
	dbi := func(sig, age uint32) []byte {
		b := binary.LittleEndian.AppendUint32(nil, sig)
		b = binary.LittleEndian.AppendUint32(b, 19990903)
		return binary.LittleEndian.AppendUint32(b, age)
	}
	for _, c := range []struct {
		name string
		file []byte
		want string
	}{
		{"the DBI age", msfFile(guid, 3, dbi(0xFFFFFFFF, 0x72)), "497b72f6390a44fc878e5a2d63b6cc4b72"},
		{"an invalid DBI header leaves the info age", msfFile(guid, 3, dbi(7, 0x72)), "497b72f6390a44fc878e5a2d63b6cc4b3"},
		{"no DBI stream leaves the info age", msfFile(guid, 1, nil), "497b72f6390a44fc878e5a2d63b6cc4b1"},
	} {
		id, err := symbols.Identify(context.Background(), bytes.NewReader(c.file), int64(len(c.file)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if id.Kind != symbols.Windows || id.Index != c.want || id.Checksum != nil {
			t.Fatalf("%s: %+v, want index %s", c.name, id, c.want)
		}
		if got := id.Key(`lib\net48\Acme.Widgets.PDB`); got != "acme.widgets.pdb/"+c.want+"/acme.widgets.pdb" {
			t.Fatalf("%s: key %s", c.name, got)
		}
	}
}

// TestR_NUGET_021_ABrokenPdbIsUnparseable: a file whose signature is right and whose structure is not answers
// ErrUnparseable, never a panic or a read outside the file.
func TestR_NUGET_021_ABrokenPdbIsUnparseable(t *testing.T) {
	good := msfFile([16]byte{1}, 1, nil)
	cut := func(b []byte, n int) []byte { return append([]byte(nil), b[:n]...) }
	set := func(b []byte, off int, v uint32) []byte {
		c := append([]byte(nil), b...)
		binary.LittleEndian.PutUint32(c[off:], v)
		return c
	}
	portableNoPdb := append([]byte("BSJB\x01\x00\x01\x00\x00\x00\x00\x00\x04\x00\x00\x00v1\x00\x00\x00\x00\x01\x00"),
		[]byte("\x20\x00\x00\x00\x10\x00\x00\x00#~\x00\x00")...)
	for _, c := range []struct {
		name string
		file []byte
	}{
		{"a superblock cut short", cut(good, 40)},
		{"a block size no MSF uses", set(good, 32, 1000)},
		{"a directory larger than the file", set(good, 44, 1<<30)},
		{"a block map outside the file", set(good, 52, 900)},
		{"a stream in block 0", set(good, 4*512+20, 0)},
		{"a portable root without #Pdb", portableNoPdb},
		{"a portable root cut short", []byte("BSJB\x01\x00")},
		{"a portable version length out of bounds", set([]byte("BSJB\x01\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), 12, 4096)},
		{"no PDB at all", []byte("MZ\x90\x00 not a pdb")},
		{"a Windows PDB with the age of a Portable PDB's key", msfFile([16]byte{1}, 0xFFFFFFFF, nil)},
	} {
		_, err := symbols.Identify(context.Background(), bytes.NewReader(c.file), int64(len(c.file)))
		if !errors.Is(err, symbols.ErrUnparseable) {
			t.Fatalf("%s: %v, want ErrUnparseable", c.name, err)
		}
	}
}
