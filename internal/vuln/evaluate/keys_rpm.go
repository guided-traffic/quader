package evaluate

import (
	"context"
	"slices"

	rpmkey "github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/vuln"
	"github.com/guided-traffic/quader/internal/vuln/store"
)

// RPMKeys are the [Keys] of the ecosystems Rocky Linux and AlmaLinux (formats/rpm.md R-RPM-027, Q-RPM-32): a stored package is matched
// under "<major>/<name>" of the major release its release names, by the rule of internal/formats/rpm/advisorykey.
//
// OpenSUSEKeys are those of openSUSE (Q-RPM-13840, Q-RPM-13850): a stored package is matched under "<release>/<name>" of each release the
// paths of its files name, by its version without the epoch.
//
// A package that names no release is matched by nothing (no_release).
var (
	RPMKeys      Keys = rpmKeys{}
	OpenSUSEKeys Keys = rpmKeys{byPath: true}
)

type rpmKeys struct {
	// byPath says that the paths of a version's files name its release, not its <EVR>.
	byPath bool
}

func (r rpmKeys) Versions(ctx context.Context, ev *store.Eval, versions []store.StoredVersion) (map[int64][]Key, error) {
	out := map[int64][]Key{}
	if !r.byPath {
		for _, v := range versions {
			if k, ok := rpmkey.KeyOf(v.Name, v.Version); ok {
				out[v.VersionID] = []Key{{k, v.Version}}
			}
		}
		return out, nil
	}
	ids := make([]int64, 0, len(versions))
	byID := make(map[int64]store.StoredVersion, len(versions))
	for _, v := range versions {
		if _, seen := byID[v.VersionID]; !seen {
			ids = append(ids, v.VersionID)
			byID[v.VersionID] = v
		}
	}
	files, err := ev.RPMVersionFiles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		v := byID[f.VersionID]
		if k, version, ok := rpmkey.KeyIn(f.Ecosystem, f.Upstream, f.Path, v.Name, v.Version); ok && !slices.Contains(out[f.VersionID], Key{k, version}) {
			out[f.VersionID] = append(out[f.VersionID], Key{k, version})
		}
	}
	return out, nil
}

func (rpmKeys) Stored(_ context.Context, _ *store.Eval, names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		if _, name, ok := rpmkey.SplitKey(n); ok && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// Miss reads the package and the <EVR> the fill will store the file under (rpm's fillIdentity, Q-RPM-9830): those of the parsed row that
// names the path, whose <EVR> carries the epoch a file name cannot, else those the file's name says, which are assumed: the file's header
// decides them, and alone where the name says none (Q-RPM-85330). A question without a path reads the rows of the name and version.
func (rpmKeys) Miss(ctx context.Context, ev *store.Eval, repoID int64, m vuln.Miss) (MissKeys, error) {
	if m.Path == "" {
		listed, err := ev.RPMMissVersions(ctx, repoID, m.Name, m.Version)
		if err != nil {
			return MissKeys{}, err
		}
		return rpmMiss(m, listed), nil
	}
	at, err := ev.RPMMissAt(ctx, repoID, m.Path)
	if err != nil {
		return MissKeys{}, err
	}
	return rpmMiss(m, []store.RPMPackage{at}), nil
}

// rpmMiss is what a miss is matched under when listed are the parsed rows of its file. Without a row, or with one that names no package,
// it is the name and version of the miss, assumed where its path said them, and provisional where that says no version: nothing is compared
// until the file is stored.
func rpmMiss(m vuln.Miss, listed []store.RPMPackage) MissKeys {
	out := MissKeys{Name: m.Name}
	if m.Version != "" {
		out.Stored = []string{m.Version}
	}
	if len(listed) == 0 {
		listed = []store.RPMPackage{{Path: m.Path}}
	}
	for _, p := range listed {
		switch {
		case p.Name == "" && m.Version == "":
			out.Provisional = true
			continue
		case p.Name == "":
			p.Name, p.EVR, out.Assumed = m.Name, m.Version, m.Path != ""
		case m.Path != "":
			out.Version = p.EVR
		}
		out.Name = p.Name
		if !slices.Contains(out.Stored, p.EVR) {
			out.Stored = append(out.Stored, p.EVR)
		}
		if k, version, ok := rpmkey.KeyIn(p.Ecosystem, p.Upstream, p.Path, p.Name, p.EVR); ok && !slices.Contains(out.Keys, Key{k, version}) {
			out.Keys = append(out.Keys, Key{k, version})
		}
	}
	return out
}
