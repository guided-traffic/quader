package rubygems

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

var _ formats.FileNamer = (*Format)(nil)

// FileNames implements [formats.FileNamer] (R-GEMS-024, R-UI-283): a .gem, or the .rz beside it, whose name ends in a content address is
// named by the platform and the Ruby its specification says it is built for (fileLabel). One statement for all files given, none for
// files without an address. A FileRef states no class, so a name with a capital is asked for by the key of either class (keyOf), and the
// file of the name as the path writes it answers.
func (f *Format) FileNames(ctx context.Context, ports formats.DataPorts, files []formats.FileRef, _ formats.Shown) (map[formats.FileRef]string, error) {
	type file struct{ repo, name, version, address string }
	asked := map[formats.FileRef]file{}
	seen := map[rows.VersionRef]bool{}
	var versions []rows.VersionRef
	for _, r := range files {
		full, ok := names.ParseGemPath(r.Path)
		if !ok {
			full, ok = names.ParseSpecPath(r.Path)
		}
		if !ok || !names.Address(full.Platform) {
			continue
		}
		asked[r] = file{repo: r.Repo.String(), name: full.Name, version: full.Version.String(), address: full.Platform}
		for _, class := range []formats.Class{formats.Local, formats.Remote} {
			v := rows.VersionRef{Repo: r.Repo.String(), Fold: keyOf(class, full.Name), Version: full.Version.String()}
			if !seen[v] {
				seen[v] = true
				versions = append(versions, v)
			}
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	held, err := st.AddressFiles(ctx, versions)
	if err != nil {
		return nil, err
	}
	labels := make(map[file]string, len(held))
	for i, l := range fileLabels(held) {
		labels[file{repo: held[i].Repo, name: held[i].Name, version: held[i].Version, address: held[i].Address}] = l
	}
	out := make(map[formats.FileRef]string, len(asked))
	for r, f := range asked {
		if l := labels[f]; l != "" {
			out[r] = l
		}
	}
	return out, nil
}

// fileLabels are the labels of files by their place in held. Two files of one version that read alike, which rubygems.org did not hold on
// 2026-12-24, are numbered in the order of held, the publish's, so that no two files of a version share a label.
func fileLabels(held []rows.AddressFile) map[int]string {
	type key struct {
		rows.VersionRef
		label string
	}
	alike := map[key][]int{}
	out := make(map[int]string, len(held))
	for i, f := range held {
		l := fileLabel(f)
		if l == "" {
			continue
		}
		out[i] = l
		k := key{VersionRef: f.VersionRef, label: l}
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

// fileLabel is what a file is for: its platform and the Ruby it needs, "arm64-darwin, Ruby 4.0"; the platform alone where the gem asks for
// no Ruby, "" where the specification names no platform.
func fileLabel(f rows.AddressFile) string {
	platform := platformName(f.Address, f.Platform)
	if platform == "" {
		return ""
	}
	var ruby gemver.Requirement
	if json.Unmarshal(f.RequiredRuby, &ruby) != nil || ruby.IsDefault() {
		return platform
	}
	return platform + ", Ruby " + rubyWords(ruby)
}

// rubyWords is a required Ruby as a person says it: "~> 4.0.0", every release of Ruby 4.0, is "4.0"; any other requirement stands as the
// gem writes it, ">= 3.2, < 4.1.dev".
func rubyWords(r gemver.Requirement) string {
	if series, ok := r.Series(); ok {
		return series
	}
	return r.String()
}
