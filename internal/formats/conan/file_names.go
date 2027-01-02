package conan

import (
	"context"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conaninfo"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/rows"
)

// The bounds of the binaries FileNames reads for one page of folders: a package's folder past them has no words.
const (
	maxNamedBinaries    = 2000
	maxNamedBinaryBytes = 4 << 20
)

var _ formats.FileNamer = (*Format)(nil)

// FileNames implements [formats.FileNamer] (R-CONAN-027, R-UI-283): the folder of a package, which the layout names by the package's ID,
// is named by its configuration as the version's page names the binary, "Linux · x86_64 · gcc 13 · Release". One statement for all folders
// given, none for other paths. A package of no settings and no options has no words, nor has a folder no finished package revision is in.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, _ formats.Shown) (map[formats.FileRef]string, error) {
	type binary struct {
		rows.RecipeRef
		id string
	}
	asked := map[formats.FileRef]binary{}
	seen := map[rows.RecipeRef]bool{}
	var recipes []rows.RecipeRef
	for _, r := range files {
		k, id, ok := parsePackageFolder(r.Path)
		if !ok {
			continue
		}
		k.Repo = r.Repo.String()
		asked[r] = binary{RecipeRef: k, id: id}
		if !seen[k] {
			seen[k] = true
			recipes = append(recipes, k)
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	held, err := st.FolderBinaries(ctx, recipes, maxNamedBinaries, maxNamedBinaryBytes)
	if err != nil {
		return nil, err
	}
	words := make(map[binary]string, len(held))
	for i, l := range binaryLabels(held) {
		words[binary{RecipeRef: held[i].RecipeRef, id: held[i].PackageID}] = l
	}
	out := make(map[formats.FileRef]string, len(asked))
	for r, b := range asked {
		if l := words[b]; l != "" {
			out[r] = l
		}
	}
	return out, nil
}

// parsePackageFolder reads the stored path of a package's folder, <name>/<version>/<user>/<channel>/<rrev>/package/<pkgid>; ok is false
// for any other path. The repository of the answer is the caller's to set.
func parsePackageFolder(p string) (k rows.RecipeRef, id string, ok bool) {
	parts := strings.Split(p, "/")
	if len(parts) != 7 || parts[5] != segPackage || !recipeRevision(parts[4]) || !packageID(parts[6]) {
		return rows.RecipeRef{}, "", false
	}
	ref, err := refs.FromPath(parts[0], parts[1], parts[2], parts[3])
	if err != nil {
		return rows.RecipeRef{}, "", false
	}
	return rows.RecipeRef{Name: ref.Name, Version: ref.VersionText(), RRev: parts[4]}, parts[6], true
}

// binaryLabels are the configurations of binaries by their place in held, each against the defaults of its own recipe revision. Binaries of
// one recipe revision that read alike are numbered in the order of held, so that no two of them share a name.
func binaryLabels(held []rows.FolderBinary) map[int]string {
	type key struct {
		rows.RecipeRef
		label string
	}
	alike := map[key][]int{}
	out := make(map[int]string, len(held))
	for i, b := range held {
		info, err := conaninfo.Parse(b.Conaninfo)
		if err != nil {
			continue
		}
		l := strings.Join(Configuration(info, readFacts(b.Recipe).DefaultOptions), " · ")
		if l == "" {
			continue
		}
		out[i] = l
		k := key{RecipeRef: b.RecipeRef, label: l}
		alike[k] = append(alike[k], i)
	}
	for _, same := range alike {
		if len(same) < 2 {
			continue
		}
		for n, i := range same {
			out[i] += " (" + strconv.Itoa(n+1) + ")"
		}
	}
	return out
}
