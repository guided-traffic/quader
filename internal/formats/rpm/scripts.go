package rpm

import (
	"context"
	"path"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

var _ formats.ScriptCarrier = (*Format)(nil)

// maxRunNames is how many names of scripts a version's runs says; past it the kinds are named. The most scripts one package of
// [scripttext.MaxTexts]'s sample has are 16.
const maxRunNames = 32

// ScriptFiles implements [formats.ScriptCarrier] (R-RPM-8530): the package files of a version by their architecture, with the folder where
// two files have one. A source package is named where the version has no other file, where it holds a script and where its scripts are not
// read.
func (*Format) ScriptFiles(ctx context.Context, ports formats.DataPorts, v formats.ViewVersion) (map[string]string, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	files, err := st.ScriptFiles(ctx, v.Repo.ID, v.Package, v.Version)
	if err != nil {
		return nil, err
	}
	return scriptLabels(files), nil
}

func scriptLabels(files []rows.ScriptFile) map[string]string {
	files = slices.Clone(files)
	for i, f := range files {
		if f.Arch == "" {
			// A file whose header is not read yet, or is not described, says its architecture by its name (Q-RPM-42).
			_, _, _, arch, ok := fileForm(path.Base(f.Path))
			if !ok {
				arch = path.Base(f.Path)
			}
			if arch == "nosrc" { // a source package too, whose header is described as src
				arch = "src"
			}
			files[i].Arch, files[i].Source = arch, arch == "src"
		}
	}
	if slices.ContainsFunc(files, func(f rows.ScriptFile) bool { return !f.Source }) {
		files = slices.DeleteFunc(files, func(f rows.ScriptFile) bool { return f.Source && f.NoScripts })
	}
	count := map[string]int{}
	for _, f := range files {
		count[f.Arch]++
	}
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f.Path] = f.Arch
		if count[f.Arch] > 1 {
			out[f.Path] += " (/" + trimDot(path.Dir(f.Path)) + ")"
		}
	}
	return out
}

func trimDot(dir string) string {
	if dir == "." {
		return ""
	}
	return dir
}

// runsOf is what a version runs as root (R-RPM-8530): the names of its scripts, a trigger's with what it watches and without the versions,
// which the row of the script has; more than maxRunNames of them as their kinds, so that the list is whole for any number of files and
// triggers. It is nil while the scripts of a file are not known.
func runsOf(names []string, known bool) []formats.Run {
	out := eachOnce(names, rpmfile.WithoutVersions)
	if len(out) > maxRunNames {
		out = eachOnce(out, rpmfile.Kind)
	}
	return formats.ScriptRuns(formats.RunScriptlets, out, known)
}

// eachOnce are the names as as writes them, each where it stands first.
func eachOnce(names []string, as func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		if n = as(n); !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}
