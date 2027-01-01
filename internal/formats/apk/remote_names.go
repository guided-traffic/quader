package apk

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

var (
	_ formats.NameServer  = remoteAdapter{}
	_ formats.NameIndexer = remoteAdapter{}
)

// ServesName answers the shadowing check of repositories-and-proxy.md R-REPO-048 for a remote member of a virtual repository
// (R-APK-019): an apk tree has no document per package, so the check reads what the remote holds of the name, the rows of the indexes it
// stored in any directory and the packages it stored. A name neither has is open while the remote stores no index of a directory a first
// publish has to have read, whichever directory the publish goes to (checkedDirs, Q-APK-8190): the check then has the remote fetch it
// (NameIndexes, Q-APK-53340), and one whose stored index is due renew it. A further directory is not asked (H-4036). An offline remote serves what
// it stores, and a question without a path names no directory; a path that is no package file's leaves the name open.
func (ra remoteAdapter) ServesName(ctx context.Context, h formats.Host, q formats.NameQuery) (formats.NameAnswer, error) {
	st, err := hostPort(h)
	if err != nil {
		return formats.NameAnswer{}, err
	}
	served := formats.NameAnswer{Served: true, Known: true}
	if es, err := st.RemoteNameEntries(ctx, q.Remote.ID, q.Name, nil); err != nil {
		return formats.NameAnswer{}, err
	} else if len(es) > 0 {
		return served, nil
	}
	if stored, err := st.StoredVersions(ctx, q.Remote.ID, q.Name, 1); err != nil {
		return formats.NameAnswer{}, err
	} else if len(stored) > 0 {
		return served, nil
	}
	if q.Offline {
		return formats.NameAnswer{Known: true}, nil
	}
	if q.Path == "" {
		out := formats.NameAnswer{Known: true}
		paths, err := st.RemoteIndexPaths(ctx, q.Remote.ID)
		for _, p := range paths {
			out.Rests = append(out.Rests, formats.Path{Path: p})
		}
		return out, err
	}
	if _, ok := checkedDirs(q); !ok {
		return formats.NameAnswer{}, nil
	}
	sets, err := ra.NameIndexes(ctx, h, q)
	return formats.AnswerOfSets(sets), err
}

// NameIndexes implements [formats.NameIndexer]: the indexes of each directory a first publish has to have read (checkedDirs), in the order
// a package file's fetch reads them (Q-APK-38), with the first of them the remote stores; none for an offline remote, a question without a
// path and a path that is no package file's.
func (remoteAdapter) NameIndexes(ctx context.Context, h formats.Host, q formats.NameQuery) ([]formats.IndexSet, error) {
	dirs, ok := checkedDirs(q)
	if q.Offline || !ok {
		return nil, nil
	}
	st, err := hostPort(h)
	if err != nil {
		return nil, err
	}
	stored, err := st.RemoteIndexPaths(ctx, q.Remote.ID)
	if err != nil {
		return nil, err
	}
	sets := make([]formats.IndexSet, len(dirs))
	for i, d := range dirs {
		for _, ix := range directoryIndexes(d) {
			sets[i].Paths = append(sets[i].Paths, formats.Path{Path: ix})
			if sets[i].Stored == "" && slices.Contains(stored, ix) {
				sets[i].Stored = ix
			}
		}
	}
	return sets, nil
}

// defaultArch is the architecture of the default directories (settings.schema.json, presets.go). OpenWrt's feeds name theirs inside the path.
const defaultArch = "x86_64"

// checkedDirs are the directories a name's first publish is compared with, each once: its own, then the remote's in effect (namedDirsOf),
// then, where no person named those, the default directories of the publish's architecture. An apk host reads every line of its
// repositories together, each in the directory of its architecture, so the directory of a publish does not say where the upstream lists
// the name (Q-APK-8190). A list a person set is taken as it is. ok is false for a path that is no package file's.
func checkedDirs(q formats.NameQuery) (dirs []string, ok bool) {
	ap, ok := parsePath(q.Path)
	if !ok || ap.kind != kindPackage {
		return nil, false
	}
	base, err := url.Parse(q.Upstream)
	if err != nil {
		base = nil // of no preset
	}
	named, own := namedDirsOf(q.RemoteSettings, base)
	dirs = []string{ap.dir}
	add := func(d string) {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	for _, d := range named {
		add(d)
	}
	for _, d := range named {
		if line, of := strings.CutSuffix(d, "/"+defaultArch); of && !own {
			add(line + "/" + ap.arch)
		}
	}
	return dirs, true
}
