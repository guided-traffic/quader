package archtest

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// decoderRule is the requirement the check holds: a stream of someone else's decodes with a dictionary or window of at most
// untrusted.MaxWindow, whatever its header declares (architecture.md R-ARCH-028, Q-ARCH-1560). The modules' own readers allocate what
// the header declares, so the code opens them through internal/formats/untrusted alone.
const decoderRule = "R-ARCH-028"

// DecoderPackages are the packages whose readers allocate a declared dictionary or window: every function and method of theirs whose name
// begins with NewReader opens one, and zstd.ZipDecompressor does.
var DecoderPackages = []string{"github.com/ulikunitz/xz", "github.com/ulikunitz/xz/lzma", "github.com/klauspost/compress/zstd"}

// decoderHome is the package that opens them, each with a bound.
const decoderHome = "internal/formats/untrusted"

// decoderTrees are the trees of the binary the check reads, and decoderExempt the repository's own tools among them.
var (
	decoderTrees  = []string{"internal", "cmd"}
	decoderExempt = []string{"internal/archtest", "internal/tools"}
)

// DecodersAllowed are the files outside untrusted that open a decoder, each with the reason. A file not listed is a violation, and so is
// an entry that names a file that opens none any more.
var DecodersAllowed = map[string]string{
	"internal/backup/format/bloblist.go":        "a backup's list of blobs, read with a window of at most 64 MiB",
	"internal/malware/modelcheck/compressed.go": "the LZMA container of a joblib file, which untrusted has no reader for, with a dictionary of at most 64 MiB",
	"internal/backup/restore/source.go":         "a backup's files, read without a bound (SR-159)",
	"internal/backup/storagekeys.go":            "a backup's storage keys, read without a bound (SR-159)",
	"internal/vuln/imagescan/layout.go":         "an image's layer, read with the module's bound of 512 MiB (SR-216)",
}

// CheckDecoders finds every file of the binary outside untrusted that names a function opening a decoder of the packages decoders, called
// or handed on, and that allowed does not list, and every entry of allowed that names no such file any more. Test doubles (a package whose
// last path element ends in "test") are none, and test files are not loaded.
func CheckDecoders(module string, pkgs []*packages.Package, decoders []string, allowed map[string]string) []Violation {
	var out []Violation
	opens := map[string]bool{}
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || r == decoderHome || !underAny(r, decoderTrees) || underAny(r, decoderExempt) || testDouble(r) {
			continue
		}
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			for _, name := range decodersOpened(p, f, decoders) {
				opens[file] = true
				if _, ok := allowed[file]; !ok {
					out = append(out, Violation{
						Rule: decoderRule, From: file, To: name,
						Detail: "the decoder allocates the dictionary or window the stream declares; read it through internal/formats/untrusted, which bounds it",
					})
				}
			}
		}
	}
	for _, file := range slices.Sorted(maps.Keys(allowed)) {
		if !opens[file] {
			out = append(out, Violation{Rule: decoderRule, From: file, Detail: "the allowance names a file that opens no decoder any more; remove it"})
		}
	}
	sortViolations(out)
	return out
}

// decodersOpened are the functions f names that open a decoder of the packages decoders, each once, sorted.
func decodersOpened(p *packages.Package, f *ast.File, decoders []string) []string {
	found := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		fn, ok := p.TypesInfo.Uses[id].(*types.Func)
		if ok && fn.Pkg() != nil && slices.Contains(decoders, fn.Pkg().Path()) &&
			(strings.HasPrefix(fn.Name(), "NewReader") || fn.Name() == "ZipDecompressor") {
			found[fn.Pkg().Path()+"."+fn.Name()] = true
		}
		return true
	})
	return slices.Sorted(maps.Keys(found))
}
