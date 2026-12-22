package archtest

import (
	"go/ast"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/packages"
)

// indexHoldRule is the requirement the check enforces: an index a job builds is withheld after a restore's replay took a file out that
// it names (R-REPO-081, Q-ARCH-1534).
const indexHoldRule = "R-REPO-081"

// CheckIndexesWithheld finds a format whose data port raises index units with indexjob.Raiser and leaves out a part of withholding them:
// the raiser's Replay, a call of Raiser.Left where a file leaves, the restore fix-up's call of indexjob.HoldPending (Q-ARCH-1535), or the
// format's call of indexhold.Check. Without one of them an index restored from a backup names files the replay or a deletion just before
// the backup took out, until its next build. Test files are not loaded.
func CheckIndexesWithheld(module string, pkgs []*packages.Package) []Violation {
	type parts struct {
		file                          string
		raises, replay, left, pending bool
	}
	data, checks := map[string]*parts{}, map[string]bool{}
	raiser := module + "/internal/formatdata/indexjob.Raiser"
	for _, p := range pkgs {
		format := path.Base(p.PkgPath)
		isData := p.PkgPath == module+"/internal/formatdata/"+format
		if p.TypesInfo == nil || !isData && p.PkgPath != module+"/internal/formats/"+format {
			continue
		}
		if isData && data[format] == nil {
			data[format] = &parts{}
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if isData && namedType(p.TypesInfo.TypeOf(n)) == raiser {
						d := data[format]
						d.raises, d.file = true, syntaxFile(module, p, f)
						d.replay = d.replay || setsField(n, "Replay")
					}
				case *ast.CallExpr:
					fn := calleeOf(p.TypesInfo, n)
					switch {
					case fn == nil:
					case isData && fn.Name() == "Left" && fn.Pkg() != nil && fn.Pkg().Path() == module+"/internal/formatdata/indexjob":
						data[format].left = true
					case isData && fn.Name() == "HoldPending" && fn.Pkg() != nil && fn.Pkg().Path() == module+"/internal/formatdata/indexjob":
						data[format].pending = true
					case !isData && fn.Name() == "Check" && fn.Pkg() != nil && fn.Pkg().Path() == module+"/internal/formats/indexhold":
						checks[format] = true
					}
				}
				return true
			})
		}
	}
	var out []Violation
	for format, d := range data {
		if !d.raises {
			continue
		}
		miss := func(ok bool, to, detail string) {
			if !ok {
				out = append(out, Violation{Rule: indexHoldRule, From: d.file, To: to, Detail: detail})
			}
		}
		miss(d.replay, "Raiser.Replay", "set Replay from the options of the data port: a restore's replay withholds the units a file left")
		miss(d.left, "Raiser.Left", "name the units a removed file left with Raiser.Left: their published index still names the file after a restore")
		miss(d.pending, "indexjob.HoldPending", "withhold the units whose build was outstanding with indexjob.HoldPending, in a fix-up of internal/backup/fixup: a file deleted just before the backup is in no journal entry the replay applies")
		miss(checks[format], "indexhold.Check", "refuse the index files of a withheld unit with indexhold.Check in the ServeCheck of internal/formats/"+format)
	}
	sortViolations(out)
	return out
}

// namedType is the import path and name of a type, without its type arguments; "" for an unnamed one.
func namedType(t types.Type) string {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return ""
	}
	return n.Obj().Pkg().Path() + "." + n.Obj().Name()
}

// setsField reports whether a struct literal sets a field by its name.
func setsField(lit *ast.CompositeLit, name string) bool {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == name {
				return true
			}
		}
	}
	return false
}

// syntaxFile is a file of a package by its path below the module's root.
func syntaxFile(module string, p *packages.Package, f *ast.File) string {
	return strings.TrimPrefix(p.PkgPath, module+"/") + "/" + path.Base(p.Fset.Position(f.Pos()).Filename)
}
