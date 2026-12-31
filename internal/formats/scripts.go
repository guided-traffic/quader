package formats

import (
	"cmp"
	"context"
	"slices"
	"strings"
)

// ScriptCarrier is the optional interface of a Format whose package files carry scripts that run on the machine that installs the package
// or builds with it (api-and-ui.md R-UI-221): a Debian package's maintainer scripts (formats/debian.md R-DEB-3980), an RPM
// package's scriptlets (formats/rpm.md R-RPM-8530), an apk package's install scripts (formats/alpine.md R-APK-11560), a Conda
// package's link scripts (formats/conda.md R-CONDA-11570). The format reads
// them of its package file, each through internal/formats/scripttext, and hands them to [PackageWriter.SetScripts], or its job writes
// them the same way (internal/packages/scripts); the host keeps them, answers them (`GET …/versions/{version}/scripts`) and shows them.
// Its view says what the version runs with [ScriptRuns]. Kit check 40 judges both. [CapabilitiesOf] finds it.
type ScriptCarrier interface {
	// ScriptFiles names the package files of a stored version, each path with the words that tell it from the version's others (its
	// architecture), from the format's own rows. A file that carries no scripts by its kind is absent, and so is one the format has no
	// row of yet. The words are the same in every language; "src", alone or before a space, names a source package.
	ScriptFiles(ctx context.Context, ports DataPorts, v ViewVersion) (map[string]string, error)
}

// ScriptFile is one package file of a version with the state of the reading of its scripts (scripttext.Pending, Read or Unread).
type ScriptFile struct {
	ItemID             int64
	Path, Label, State string
}

// sourceLast is 1 for a label of [ScriptCarrier] that names a source package, which no machine installs, and 0 for any other.
func sourceLast(label string) int {
	if word, _, _ := strings.Cut(label, " "); word == "src" {
		return 1
	}
	return 0
}

// PickScriptFile are the files of a version that labels, the answer of [ScriptCarrier], names, by their label and a source package after
// the others, and the one whose scripts are asked for: the file at path, or the first without one. ok is false where path names none of
// them, or the version has none.
func PickScriptFile(files []ScriptFile, labels map[string]string, path string) (picked ScriptFile, named []ScriptFile, ok bool) {
	for _, f := range files {
		if l, carries := labels[f.Path]; carries {
			f.Label = l
			named = append(named, f)
		}
	}
	slices.SortFunc(named, func(a, b ScriptFile) int {
		return cmp.Or(cmp.Compare(sourceLast(a.Label), sourceLast(b.Label)), strings.Compare(a.Label, b.Label), strings.Compare(a.Path, b.Path))
	})
	i := 0
	if path != "" {
		i = slices.IndexFunc(named, func(f ScriptFile) bool { return f.Path == path })
	}
	if i < 0 || i >= len(named) {
		return ScriptFile{}, named, false
	}
	return named[i], named, true
}

// ScriptRuns is what a version runs by the scripts of its package files ([ViewData.Runs]): nil while those of a file are not known, an
// empty list for files without a script, else the kind with the scripts' names.
func ScriptRuns(kind RunKind, names []string, known bool) []Run {
	switch {
	case !known:
		return nil
	case len(names) == 0:
		return []Run{}
	}
	return []Run{{Kind: kind, Names: names}}
}
