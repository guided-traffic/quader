package rpm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// remoteTwin is the remote class's part of the twin: the snapshots of the roots by repository and root, the rows of their packages,
// and the parses the port was asked to enqueue (the roots to fetch of each, nil for none).
type remoteTwin struct {
	// storedVersions are the versions of the packages the remote stores, as their items have them.
	storedVersions []rows.PathVersion
	roots          map[string]rows.RemoteRoot
	// made is what the snapshots say of their upstream's going back, by root as roots is.
	made map[string]rows.WentBack
	// rollbacks counts the roots that went back, as the replica's counter does.
	rollbacks int
	pkgs      []rows.RemotePackage
	parses    [][]string
	// parsedAt is when the rows of a root were read, by root as roots is; later are the roots of which the remote stores a later repomd.xml
	// than the snapshot's, renewals the roots the port was asked to renew.
	parsedAt        map[string]time.Time
	later, renewals []string
	// leftOut are the names of the packages the parse of a root left out, by root as roots is.
	leftOut map[string][]string
	// stored are the paths of the files the remote stores, held the names it holds a live package file of below remoteRoot.
	stored, held []string
	// describe are the files the port was asked to queue the description of, "<item> <package>".
	describe []string
}

func (t *twin) RemoteStoresAny(_ context.Context, _ int64, paths []string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.ContainsFunc(paths, func(p string) bool { return slices.Contains(t.remote.stored, p) }), nil
}

func (t *twin) RemoteHoldsName(_ context.Context, _ int64, name string, roots []string) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Contains(t.remote.held, name) && slices.Contains(roots, remoteRoot), nil
}

func (t *twin) RemoteRoot(_ context.Context, _ formats.Tx, repoID int64, root string) (rows.RemoteRoot, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.remote.roots[rootKey(repoID, root)]
	return r, ok, nil
}

func (t *twin) PutRemoteRoot(_ context.Context, _ formats.Tx, repoID int64, _ string, r rows.RemoteRoot) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.remote.roots == nil {
		t.remote.roots = map[string]rows.RemoteRoot{}
	}
	k := rootKey(repoID, r.Root)
	old, ok := t.remote.roots[k]
	if ok && old.FetchedAt.After(r.FetchedAt) {
		return false, nil
	}
	if t.remote.made == nil {
		t.remote.made = map[string]rows.WentBack{}
	}
	made := t.remote.made[k]
	switch {
	case !ok:
		made = rows.WentBack{Newest: r.MadeAt}
	case r.MadeAt.IsZero():
	case r.MadeAt.Before(made.Newest):
		if !made.Set() {
			made.Since = time.Now()
			t.remote.rollbacks++
		}
	default:
		made = rows.WentBack{Newest: r.MadeAt}
	}
	t.remote.made[k] = made
	r.ParsedSHA256, r.Packages = old.ParsedSHA256, old.Packages
	t.remote.roots[k] = r
	if r.ParsedSHA256 != r.RepoMDSHA256 {
		t.remote.parses = append(t.remote.parses, nil)
	}
	return true, nil
}

func (t *twin) BindRollbackCounter(func(string)) {}

// wentBack is what the snapshot of a root says of its upstream's going back, as the port's RemoteRootStates does.
func (t *twin) wentBack(repoID int64, root string) rows.WentBack {
	t.mu.Lock()
	defer t.mu.Unlock()
	if w := t.remote.made[rootKey(repoID, root)]; w.Set() {
		return w
	}
	return rows.WentBack{}
}

func (t *twin) RefuseRemoteRoot(_ context.Context, repoID int64, root string, why rows.Refusal) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := rootKey(repoID, root)
	if r, ok := t.remote.roots[k]; ok {
		r.Refusal = why
		t.remote.roots[k] = r
	}
	return nil
}

func (t *twin) ClearRemoteRootRefusal(_ context.Context, repoID int64, root string, repomd [32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := rootKey(repoID, root)
	if r, ok := t.remote.roots[k]; ok && r.RepoMDSHA256 == repomd {
		r.Refusal = rows.Refusal{}
		t.remote.roots[k] = r
	}
	return nil
}

func (t *twin) SetRemoteRootKeys(_ context.Context, repoID int64, root string, repomd, keys [32]byte, signedBy string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := rootKey(repoID, root)
	if r, ok := t.remote.roots[k]; ok && r.RepoMDSHA256 == repomd {
		r.KeysSHA256, r.SignedBy = keys, signedBy
		t.remote.roots[k] = r
	}
	return nil
}

func (t *twin) DropRemoteRoots(_ context.Context, _ formats.Tx, repoID int64, roots []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range roots {
		delete(t.remote.roots, rootKey(repoID, r))
	}
	t.remote.pkgs = slices.DeleteFunc(t.remote.pkgs, func(p rows.RemotePackage) bool { return slices.Contains(roots, p.Root) })
	return nil
}

func (t *twin) DropRemoteTree(_ context.Context, _ formats.Tx, repoID int64) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	maps.DeleteFunc(t.remote.roots, func(k string, _ rows.RemoteRoot) bool { return strings.HasPrefix(k, rootKey(repoID, "")) })
	t.remote.pkgs = nil
	return nil
}

func (t *twin) RemotePackageAt(_ context.Context, _ formats.Tx, _ int64, path string) ([]rows.RemotePackage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.RemotePackage
	for _, p := range t.remote.pkgs {
		if p.Path == path {
			out = append(out, p)
		}
	}
	return out, nil
}

func (t *twin) RemoteNameRows(_ context.Context, _ int64, name string, roots []string, limit int) ([]rows.RemotePackage, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.RemotePackage
	for _, p := range t.remote.pkgs {
		if p.Name == name && (len(roots) == 0 || slices.Contains(roots, p.Root)) && len(out) < limit {
			out = append(out, p)
		}
	}
	return out, nil
}

func (t *twin) RemoteSearch(_ context.Context, _ int64, roots, words []string, after string, limit int) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var names []string
	for _, p := range t.remote.pkgs {
		if p.Name <= after || slices.Contains(names, p.Name) || (len(roots) > 0 && !slices.Contains(roots, p.Root)) {
			continue
		}
		all := true
		for _, w := range words {
			all = all && strings.Contains(strings.ToLower(p.Name), strings.ToLower(w))
		}
		if all {
			names = append(names, p.Name)
		}
	}
	slices.Sort(names)
	return names[:min(len(names), limit)], nil
}

func (t *twin) RemoteRootsParsed(_ context.Context, repoID int64, roots []string, name string) ([]rows.RootParsed, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []rows.RootParsed
	for k, s := range t.remote.roots {
		if k == rootKey(repoID, s.Root) && (len(roots) == 0 || slices.Contains(roots, s.Root)) {
			out = append(out, rows.RootParsed{
				Root: s.Root, Parsed: s.Parsed(), Snapshot: true, Renewed: slices.Contains(t.remote.later, s.Root), ParsedAt: t.remote.parsedAt[k],
				Serves: slices.Contains(t.remote.leftOut[k], name) || slices.ContainsFunc(t.remote.pkgs, func(p rows.RemotePackage) bool {
					return p.Root == s.Root && p.Name == name
				}),
			})
		}
	}
	slices.SortFunc(out, func(a, b rows.RootParsed) int { return strings.Compare(a.Root, b.Root) })
	return out, nil
}

func (t *twin) EnqueueRemoteParse(_ context.Context, _ formats.Tx, _ int64, fetch []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.remote.parses = append(t.remote.parses, fetch)
	return nil
}

func (t *twin) RenewRemoteRoots(_ context.Context, _ int64, roots []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.remote.renewals = append(t.remote.renewals, roots...)
	return nil
}

func (t *twin) QueueDescribe(_ context.Context, _ formats.Tx, _, itemID int64, name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.remote.describe = append(t.remote.describe, fmt.Sprint(itemID, " ", name))
	return nil
}

// parsed stores rows of a root as the job rpm-remote-parse writes them, and marks the root's snapshot, if it has one, parsed.
func (t *twin) parsed(repoID int64, root string, ps ...rows.RemotePackage) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.remote.pkgs = slices.DeleteFunc(t.remote.pkgs, func(p rows.RemotePackage) bool { return p.Root == root })
	t.remote.pkgs = append(t.remote.pkgs, ps...)
	k := rootKey(repoID, root)
	if r, ok := t.remote.roots[k]; ok {
		r.ParsedSHA256, r.Packages = r.RepoMDSHA256, len(ps)
		t.remote.roots[k] = r
		if t.remote.parsedAt == nil {
			t.remote.parsedAt = map[string]time.Time{}
		}
		t.remote.parsedAt[k] = time.Now()
	}
}
