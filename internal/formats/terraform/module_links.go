package terraform

import (
	"context"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The symbolic links of a repository (R-TF-017, Q-TF-121). A client that clones a repository has its links; one that unpacks an archive
// creates none. The archives Quader writes itself, of GitHub's and Mercurial's archive (module_repack.go) and of a Git commit's tree
// (git_pack.go), therefore hold in a link's place what the link names: linkTree is told the tree's names and answers which entries that
// are. It works on names alone; the writers fetch the contents.
//
//	modules/net/variables.tf -> ../../shared/variables.tf    the file, with its content and mode
//	profiles -> modules                                      the folder, with everything below it
//	ci -> common/ci (a Git submodule's folder)               left out: the repository's archive does not hold it
//	version.tf -> common/version.tf (the same)               refused: a missing configuration file changes a plan without an error
//	x -> ../y at the root, x -> /etc/passwd, a/up -> ..      refused

const (
	// maxLinkHops is how many links lie on the way to a link's target at most, as an operating system bounds them.
	maxLinkHops = 40
	// maxLinkTargets bounds the targets of a tree's links together (R-ARCH-028's 16 MiB), which are walked step by step.
	maxLinkTargets = 16 << 20
)

// treeNode is a file or a folder of a repository's tree.
type treeNode struct {
	dir        bool
	size, mode int64
}

// treeLink is a link of the tree and, once it was followed, where it leads.
type treeLink struct {
	name, target string
	followed     bool // or being followed: a link met again on its own way leads nowhere
	held         bool // the target is an entry of the tree: at, a file or a folder, over hops links
	at           string
	dir          bool
	hops         int
	open, clear  bool // refuseLoops
}

// linkTree is a repository's tree, within the bounds of the archive that is written of it, by the names of its entries, relative to its root and without a slash at the end; the root is "".
type linkTree struct {
	maxEntries int
	maxBytes   int64
	nodes      map[string]treeNode
	links      map[string]*treeLink
	names      []string
	bytes      int64 // the files' sizes together
	targets    int64
}

// linkCopy is an entry the stored archive holds in a link's place: a folder, or the file from under another name.
type linkCopy struct {
	name, from string
	node       treeNode
}

// leftOut are the links whose target the repository's archive does not hold: how many, and the first by name.
type leftOut struct {
	links int
	first string
}

func newLinkTree(maxEntries int, maxBytes int64) *linkTree {
	return &linkTree{maxEntries: maxEntries, maxBytes: maxBytes, nodes: map[string]treeNode{}, links: map[string]*treeLink{}}
}

// add records a file or a folder. The files' bytes are held to the bound here, before one is written.
func (t *linkTree) add(name string, n treeNode) error {
	if err := t.take(name); err != nil {
		return err
	}
	t.nodes[name] = n
	if t.bytes += n.size; t.bytes > t.maxBytes {
		return untrusted.TooLarge("the repository's files are larger than "+strconv.FormatInt(t.maxBytes, 10)+" bytes together",
			errs.WithBound(errs.BoundArchiveUnpackedBytes, t.maxBytes, t.bytes))
	}
	return nil
}

// addLink records a link to target, as the link spells it.
func (t *linkTree) addLink(name, target string) error {
	if err := t.take(name); err != nil {
		return err
	}
	if target == "" || len(target) > untrusted.MaxNameBytes || strings.ContainsRune(target, 0) {
		return invalidArchive("The entry " + quotePath(name) + " is a link without a usable target.")
	}
	if t.targets += int64(len(target)); t.targets > maxLinkTargets {
		return untrusted.TooLarge("the targets of the repository's links are larger than "+strconv.Itoa(maxLinkTargets)+" bytes together",
			errs.WithBound(errs.BoundArchiveNameBytes, maxLinkTargets, t.targets))
	}
	t.links[name] = &treeLink{name: name, target: target}
	return nil
}

func (t *linkTree) take(name string) error {
	_, node := t.nodes[name]
	if _, link := t.links[name]; node || link {
		return invalidArchive("The name " + quotePath(name) + " is used by two entries.")
	}
	if len(name) > untrusted.MaxNameBytes {
		return invalidArchive("The entry " + quotePath(name) + " has a name longer than " + strconv.Itoa(untrusted.MaxNameBytes) + " bytes.")
	}
	t.names = append(t.names, name)
	return nil
}

// resolve answers, by each link's name, the entries that stand in its place, folders before what they hold, and the links that are left
// out. Every refusal and bound is met here, before the first copy is written: the copies count with the tree's own entries and bytes.
func (t *linkTree) resolve(ctx context.Context) (map[string][]linkCopy, leftOut, error) {
	var left leftOut
	slices.Sort(t.names)
	var links []*treeLink
	for _, name := range t.names {
		if k := t.links[name]; k != nil {
			links = append(links, k)
		}
	}
	for _, k := range links {
		if err := untrusted.Ended(ctx); err != nil {
			return nil, left, err
		}
		if i, j := below(t.names, k.name); i < j {
			return nil, left, invalidArchive("The entry " + quotePath(k.name) + " is a link to " + quotePath(k.target) + " and a folder with entries of its own.")
		}
		if err := t.follow(k); err != nil {
			return nil, left, err
		}
		switch {
		case k.held:
			continue
		case isConfigFile(path.Base(k.name)):
			return nil, left, invalidArchive("The configuration file " + quotePath(k.name) + " is a link to " + quotePath(k.target) +
				", which the repository's archive does not hold (a Git submodule's files are not part of it).")
		case left.links == 0:
			left.first = k.name
		}
		left.links++
	}
	// A link that is left out is gone from here on, so that every name expand meets is an entry it writes and counts.
	t.names = slices.DeleteFunc(t.names, func(name string) bool { k := t.links[name]; return k != nil && !k.held })
	if err := refuseLoops(slices.DeleteFunc(links, func(k *treeLink) bool { return !k.held || !k.dir })); err != nil {
		return nil, left, err
	}
	copies := make(map[string][]linkCopy, len(t.links))
	entries, bytes := len(t.nodes), t.bytes
	for _, name := range t.names {
		k := t.links[name]
		if k == nil {
			continue
		}
		var out []linkCopy
		if err := t.expand(k, k.name, func(c linkCopy) error {
			if entries++; entries > t.maxEntries {
				return untrusted.TooLarge("the repository holds more than "+strconv.Itoa(t.maxEntries)+" entries with what its links name",
					errs.WithBound(errs.BoundArchiveEntries, int64(t.maxEntries), int64(entries)))
			}
			if bytes += c.node.size; bytes > t.maxBytes {
				return untrusted.TooLarge("the repository's files are larger than "+strconv.FormatInt(t.maxBytes, 10)+" bytes together with what its links name",
					errs.WithBound(errs.BoundArchiveUnpackedBytes, t.maxBytes, bytes))
			}
			if len(c.name) > untrusted.MaxNameBytes {
				return invalidArchive("The entry " + quotePath(k.name) + " is a link to " + quotePath(k.target) + ", where a name gets longer than " +
					strconv.Itoa(untrusted.MaxNameBytes) + " bytes.")
			}
			out = append(out, c)
			return nil
		}); err != nil {
			return nil, left, err
		}
		copies[name] = out
	}
	return copies, left, nil
}

// follow walks a link's target from the link's own folder, one step after the other, through the links it meets, as a file system opens
// it. Each link is walked once, whoever meets it. A step nothing is at, a step below a file, a ring and a way over more than maxLinkHops
// links leave the link without a target; a step above the root refuses the tree.
func (t *linkTree) follow(k *treeLink) error {
	if k.followed {
		return nil
	}
	k.followed = true
	if strings.HasPrefix(k.target, "/") {
		return invalidArchive("The entry " + quotePath(k.name) + " is a link to the absolute path " + quotePath(k.target) + ".")
	}
	at, dir, hops := parent(k.name), true, 1
	for step := range strings.SplitSeq(k.target, "/") {
		switch {
		case !dir:
			return nil
		case step == "" || step == ".":
			continue
		case step == ".." && at == "":
			return invalidArchive("The entry " + quotePath(k.name) + " is a link to " + quotePath(k.target) + ", which leaves the repository.")
		case step == "..":
			at = parent(at)
			continue
		}
		at = child(at, step)
		if next := t.links[at]; next != nil {
			if err := t.follow(next); err != nil {
				return err
			}
			if hops += next.hops; !next.held || hops > maxLinkHops {
				return nil
			}
			at, dir = next.at, next.dir
			continue
		}
		if n, ok := t.nodes[at]; ok {
			dir = n.dir
		} else if i, j := below(t.names, at); i == j {
			return nil
		}
	}
	k.held, k.at, k.dir, k.hops = true, at, dir, hops
	return nil
}

// refuseLoops refuses a link to a folder that holds the link itself, directly or through another link: what it names has no end. links are
// the links to folders, by name.
func refuseLoops(links []*treeLink) error {
	names := make([]string, len(links))
	for i, k := range links {
		names[i] = k.name
	}
	var walk func(k *treeLink) error
	walk = func(k *treeLink) error {
		k.open = true
		i, j := below(names, k.at)
		for _, next := range links[i:j] {
			if next.open {
				return invalidArchive("The entry " + quotePath(k.name) + " is a link to " + quotePath(k.target) + ", a folder that holds the link itself.")
			}
			if !next.clear {
				if err := walk(next); err != nil {
					return err
				}
			}
		}
		k.open, k.clear = false, true
		return nil
	}
	for _, k := range links {
		if !k.clear {
			if err := walk(k); err != nil {
				return err
			}
		}
	}
	return nil
}

// expand hands put what the link k names under the name at: a file, or a folder and what is below it, the links there expanded too.
func (t *linkTree) expand(k *treeLink, at string, put func(linkCopy) error) error {
	n, ok := t.nodes[k.at]
	if !ok {
		n = treeNode{dir: true, mode: 0o755} // a folder no entry names, as in a Mercurial archive
	}
	if err := put(linkCopy{name: at, from: k.at, node: n}); err != nil || !k.dir {
		return err
	}
	i, j := below(t.names, k.at)
	for _, name := range t.names[i:j] {
		to := at + name[len(k.at):]
		var err error
		if next := t.links[name]; next != nil {
			err = t.expand(next, to, put)
		} else {
			err = put(linkCopy{name: to, from: name, node: t.nodes[name]})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// below is the range of the sorted names that lie below the folder dir; every name lies below the root "".
func below(names []string, dir string) (int, int) {
	if dir == "" {
		return 0, len(names)
	}
	i, _ := slices.BinarySearch(names, dir+"/")
	j, _ := slices.BinarySearch(names, dir+"0") // "0" follows "/"
	return i, j
}

func child(dir, step string) string {
	if dir == "" {
		return step
	}
	return dir + "/" + step
}

func parent(name string) string {
	i := strings.LastIndexByte(name, '/')
	return name[:max(i, 0)]
}

// quotePath quotes a path of a repository or a link's target for a sentence that must show which file it is: whole up to 200 bytes.
func quotePath(s string) string {
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return strconv.Quote(s)
}

// logLeftOut says in one line that the stored archive of a module lacks links of its repository; log is nil without a request.
func logLeftOut(log *slog.Logger, p formats.Path, left leftOut) {
	if log == nil || left.links == 0 {
		return
	}
	s, _ := ParsePath(p.Path)
	log.Info("terraform: links of a module's repository were left out, its archive does not hold what they name",
		"module", s.Package, "version", s.Version, "links", left.links, "first", quotePath(left.first))
}
