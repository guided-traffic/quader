package terraform

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/sha1" //nolint:gosec // G505: the trailer of a pack is SHA-1; it shows a damaged transfer and names nothing
	"encoding/binary"
	"errors"
	"hash"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/pjbgf/sha1cd"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/moduledoc"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
)

// The pack of a fetched commit (git_source.go) and the archive Quader stores of its tree (R-TF-017, Q-TF-102). The pack is read once, in
// memory and within gitBounds: every object is inflated, a delta is applied to its base, and every object is kept under the SHA-1 of its
// type, length and content, the id Git gives it. That SHA-1 detects a collision attack, and an object that shows one refuses the commit
// (Q-TF-15400). The archive is then written from the commit the request asked for, so every tree and file in it is the one that commit's
// id names:
//
//	pack:     PACK, version 2 or 3, n objects (commit, tree, blob, tag, offset delta, reference delta), SHA-1 of the pack
//	archive:  the commit's tree, each directory and regular file with mode 0755 or 0644 and the Unix epoch as its time
//
// A symbolic link is a blob of its target, and what it names stands in its place in the archive (module_links.go, Q-TF-121). A submodule
// (gitlink) refuses the archive: the clients' clone would fetch it, so the tree would not be the one they install.

// gitBounds are the bounds of one pack: its objects, the inflated bytes of all of them (held in memory) and the chain of deltas; and of
// the archive written of it: its entries and the bytes of its files, which a tree may name many times over.
type gitBounds struct {
	Objects    int
	Bytes      int64
	DeltaDepth int
	Entries    int
	Expanded   int64
}

// defaultGitBounds: the in-memory bound of a reader of untrusted input (R-ARCH-028's 64 MiB), the entries and expanded bytes of a module
// archive.
var defaultGitBounds = gitBounds{Objects: 200_000, Bytes: 64 << 20, DeltaDepth: 64, Entries: moduledoc.Limits.Entries, Expanded: moduledoc.Limits.StreamBytes}

// The object types of a pack.
const (
	objCommit   = 1
	objTree     = 2
	objBlob     = 3
	objTag      = 4
	objOfsDelta = 6
	objRefDelta = 7
)

// typeName is the name Git hashes an object of a whole type under; "" for a delta.
func typeName(typ int) string {
	switch typ {
	case objCommit:
		return "commit"
	case objTree:
		return "tree"
	case objBlob:
		return "blob"
	case objTag:
		return "tag"
	}
	return ""
}

// gitObject is an object of the pack: a whole one, or a delta to apply to its base.
type gitObject struct {
	typ     int
	data    []byte
	baseOff int64  // an offset delta's base, by its offset in the pack
	baseID  string // a reference delta's base, by its id
	off     int64
	id      string
	done    bool
}

// packReader reads the pack's bytes once, counting and hashing them, as the trailer's SHA-1 covers them.
type packReader struct {
	r   *bufio.Reader
	h   hash.Hash
	off int64
}

func (p *packReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.h.Write(b[:n])
	p.off += int64(n)
	return n, err
}

func (p *packReader) ReadByte() (byte, error) {
	c, err := p.r.ReadByte()
	if err == nil {
		p.h.Write([]byte{c})
		p.off++
	}
	return c, err
}

// readPack reads every object of a pack and resolves its deltas: the objects by their ids.
func readPack(ctx context.Context, r io.Reader, b gitBounds) (map[string]*gitObject, error) {
	pr := &packReader{r: bufio.NewReader(r), h: sha1.New()} //nolint:gosec // G401: see the import
	var head [12]byte
	if _, err := io.ReadFull(pr, head[:]); err != nil || string(head[:4]) != "PACK" {
		return nil, gitBroken("a pack that starts with PACK")
	}
	if v := binary.BigEndian.Uint32(head[4:8]); v != 2 && v != 3 {
		return nil, gitBroken("a pack of version 2 or 3")
	}
	n := binary.BigEndian.Uint32(head[8:12])
	if int64(n) > int64(b.Objects) {
		return nil, gitTooLarge("more than " + strconv.Itoa(b.Objects) + " objects")
	}
	byOff := make(map[int64]*gitObject, n)
	order := make([]*gitObject, 0, n)
	var total int64
	for range n {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		o, err := readObject(pr, b.Bytes-total)
		if err != nil {
			return nil, err
		}
		total += int64(len(o.data))
		byOff[o.off] = o
		order = append(order, o)
	}
	sum := pr.h.Sum(nil)
	var trailer [sha1.Size]byte
	if _, err := io.ReadFull(pr.r, trailer[:]); err != nil || !bytes.Equal(trailer[:], sum) {
		return nil, gitBroken("a pack whose trailer is the SHA-1 of its bytes")
	}
	if _, err := pr.r.ReadByte(); !errors.Is(err, io.EOF) {
		return nil, gitBroken("nothing after the pack's trailer")
	}
	return resolvePack(order, byOff, b, total, newObjectHash)
}

// readObject reads one object's header and inflates its data, at most budget bytes.
func readObject(pr *packReader, budget int64) (*gitObject, error) {
	o := &gitObject{off: pr.off}
	c, err := pr.ReadByte()
	if err != nil {
		return nil, gitBroken("a pack that holds the objects it counts")
	}
	o.typ = int(c>>4) & 7
	size := int64(c & 0x0f)
	for shift := 4; c&0x80 != 0; shift += 7 {
		if c, err = pr.ReadByte(); err != nil || shift > 56 {
			return nil, gitBroken("an object header")
		}
		size |= int64(c&0x7f) << shift
	}
	switch o.typ {
	case objCommit, objTree, objBlob, objTag:
	case objOfsDelta:
		c, err := pr.ReadByte()
		if err != nil {
			return nil, gitBroken("an offset delta's base")
		}
		rel := int64(c & 0x7f)
		for c&0x80 != 0 {
			if c, err = pr.ReadByte(); err != nil || rel > 1<<48 {
				return nil, gitBroken("an offset delta's base")
			}
			rel = ((rel + 1) << 7) | int64(c&0x7f)
		}
		if rel <= 0 || rel > o.off {
			return nil, gitBroken("an offset delta whose base lies before it")
		}
		o.baseOff = o.off - rel
	case objRefDelta:
		var id [sha1.Size]byte
		if _, err := io.ReadFull(pr, id[:]); err != nil {
			return nil, gitBroken("a reference delta's base")
		}
		o.baseID = hexOID(id[:])
	default:
		return nil, gitBroken("an object of a known type")
	}
	if size > budget {
		return nil, gitTooLarge("more than the bound of a module's tree in memory")
	}
	zr, err := zlib.NewReader(pr)
	if err != nil {
		return nil, gitBroken("an object compressed with zlib")
	}
	o.data = make([]byte, size)
	if _, err := io.ReadFull(zr, o.data); err != nil {
		return nil, gitBroken("an object as long as its header says")
	}
	// The end of the zlib stream, its checksum included, so that the next object starts where this one ends.
	if k, err := zr.Read(make([]byte, 1)); k != 0 || !errors.Is(err, io.EOF) {
		return nil, gitBroken("an object as long as its header says")
	}
	return o, nil
}

// errNotYet is a reference delta whose base is a delta not resolved yet.
var errNotYet = errors.New("git: the base is not resolved yet")

// packResolver applies the deltas of a pack within its bounds and names its objects with newHash.
type packResolver struct {
	byOff   map[int64]*gitObject
	byID    map[string]*gitObject
	b       gitBounds
	budget  int64
	newHash func() sha1cd.CollisionResistantHash
}

// resolvePack applies every delta to its base and names every object by its id. An offset delta's base is known at once; a reference
// delta's base may be a delta itself, known by its id only once it is resolved, so the reference deltas are resolved in rounds, at most
// as many as a chain of deltas may be long.
func resolvePack(order []*gitObject, byOff map[int64]*gitObject, b gitBounds, total int64, newHash func() sha1cd.CollisionResistantHash) (map[string]*gitObject, error) {
	pr := &packResolver{byOff: byOff, byID: make(map[string]*gitObject, len(order)), b: b, budget: b.Bytes - total, newHash: newHash}
	pending := 0
	for _, o := range order {
		if o.typ == objOfsDelta || o.typ == objRefDelta {
			pending++
			continue
		}
		if err := pr.name(o); err != nil {
			return nil, err
		}
	}
	for round := 0; pending > 0; round++ {
		if round > b.DeltaDepth {
			return nil, gitBroken("a pack whose deltas name bases it holds, in chains of at most " + strconv.Itoa(b.DeltaDepth))
		}
		pending = 0
		for _, o := range order {
			err := pr.resolve(o, 0)
			switch {
			case errors.Is(err, errNotYet):
				pending++
			case err != nil:
				return nil, err
			}
		}
	}
	return pr.byID, nil
}

// resolve applies the delta o, and the deltas below it first.
func (pr *packResolver) resolve(o *gitObject, depth int) error {
	if o.done {
		return nil
	}
	if depth > pr.b.DeltaDepth {
		return gitBroken("a chain of at most " + strconv.Itoa(pr.b.DeltaDepth) + " deltas")
	}
	var base *gitObject
	if o.typ == objOfsDelta {
		var ok bool
		if base, ok = pr.byOff[o.baseOff]; !ok {
			return gitBroken("an offset delta whose base is an object of the pack")
		}
	} else if base = pr.byID[o.baseID]; base == nil {
		return errNotYet
	}
	if err := pr.resolve(base, depth+1); err != nil {
		return err
	}
	out, err := applyDelta(base.data, o.data, pr.budget)
	if err != nil {
		return err
	}
	pr.budget -= int64(len(out))
	o.typ, o.data = base.typ, out
	return pr.name(o)
}

// newObjectHash is the hash of Git's object ids: SHA-1 that also says whether what it hashed was made for a collision (Q-TF-15400).
func newObjectHash() sha1cd.CollisionResistantHash {
	return sha1cd.New().(sha1cd.CollisionResistantHash)
}

// name computes an object's id, the SHA-1 of "<type> <length>\x00" and its content, and keeps the object under it. An object made for a
// collision is refused: its id names another content as well.
func (pr *packResolver) name(o *gitObject) error {
	h := pr.newHash()
	h.Write([]byte(typeName(o.typ) + " " + strconv.Itoa(len(o.data)) + "\x00"))
	h.Write(o.data)
	sum, attack := h.CollisionResistantSum(nil)
	if attack {
		return &gitError{rule: true, detail: "The commit holds a " + typeName(o.typ) + " made for a SHA-1 collision, so its id does not say " +
			"which content it names."}
	}
	o.id, o.done = hexOID(sum), true
	pr.byID[o.id] = o
	return nil
}

// applyDelta builds a delta's target from its base: the base's and the target's lengths, then copy and insert instructions.
func applyDelta(base, delta []byte, budget int64) ([]byte, error) {
	r := bytes.NewReader(delta)
	src, err := binary.ReadUvarint(r)
	if err != nil || src != uint64(len(base)) {
		return nil, gitBroken("a delta whose base is as long as it says")
	}
	dst, err := binary.ReadUvarint(r)
	if err != nil {
		return nil, gitBroken("a delta's target length")
	}
	if budget < 0 || dst > uint64(budget) { //nolint:gosec // budget is not negative here
		return nil, gitTooLarge("more than the bound of a module's tree in memory")
	}
	out := make([]byte, 0, dst)
	for r.Len() > 0 {
		op, _ := r.ReadByte()
		switch {
		case op&0x80 != 0:
			var off, size uint64
			for i := range 4 {
				if op&(1<<i) != 0 {
					c, err := r.ReadByte()
					if err != nil {
						return nil, gitBroken("a delta's copy instruction")
					}
					off |= uint64(c) << (8 * i)
				}
			}
			for i := range 3 {
				if op&(0x10<<i) != 0 {
					c, err := r.ReadByte()
					if err != nil {
						return nil, gitBroken("a delta's copy instruction")
					}
					size |= uint64(c) << (8 * i)
				}
			}
			if size == 0 {
				size = 0x10000
			}
			if off+size > uint64(len(base)) || uint64(len(out))+size > dst {
				return nil, gitBroken("a delta that copies from inside its base")
			}
			out = append(out, base[off:off+size]...)
		case op != 0:
			if int(op) > r.Len() || uint64(len(out))+uint64(op) > dst {
				return nil, gitBroken("a delta's insert instruction")
			}
			chunk := make([]byte, op)
			_, _ = r.Read(chunk)
			out = append(out, chunk...)
		default:
			return nil, gitBroken("a delta without the reserved instruction 0")
		}
	}
	if uint64(len(out)) != dst {
		return nil, gitBroken("a delta whose target is as long as it says")
	}
	return out, nil
}

// gitTooLarge is a pack past a bound.
func gitTooLarge(what string) error {
	return &gitError{rule: true, detail: "The Git repository's commit is past a bound of Quader: " + what + "."}
}

// commitTree is the tree a commit names, peeling a tag first.
func commitTree(objs map[string]*gitObject, oid string) (string, error) {
	for range 8 {
		o, ok := objs[oid]
		if !ok {
			return "", gitBroken("a pack that holds the commit " + oid + " asked for")
		}
		first, _, _ := strings.Cut(string(o.data), "\n")
		switch o.typ {
		case objTag:
			id, ok := strings.CutPrefix(first, "object ")
			if !ok || !validOID(id) {
				return "", gitBroken("a tag that names its object")
			}
			oid = id
		case objCommit:
			id, ok := strings.CutPrefix(first, "tree ")
			if !ok || !validOID(id) {
				return "", gitBroken("a commit that names its tree")
			}
			return id, nil
		default:
			return "", gitBroken("a commit or a tag at the id asked for")
		}
	}
	return "", gitBroken("a chain of at most 8 tags")
}

// treeArchive writes the tree of the commit oid as a gzip-compressed tar archive: directories first in Git's order, every file with its
// mode, what a link names in the link's place, no submodule. The tree is read whole and held to the bounds before a byte is written. It
// answers the links it left out.
func treeArchive(ctx context.Context, objs map[string]*gitObject, oid string, w io.Writer, b gitBounds) (leftOut, error) {
	root, err := commitTree(objs, oid)
	if err != nil {
		return leftOut{}, err
	}
	g := &gitTree{objs: objs, b: b, tree: newLinkTree(b.Entries, b.Expanded), blobs: map[string][]byte{}}
	if err := g.read(ctx, root, "", 0); err != nil {
		return leftOut{}, err
	}
	copies, left, err := g.tree.resolve(ctx)
	if err != nil {
		return leftOut{}, gitTreeRefused(err)
	}
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	written := 0
	for _, name := range g.order {
		if err := ctx.Err(); err != nil {
			return leftOut{}, err
		}
		entries := copies[name]
		if n, ok := g.tree.nodes[name]; ok {
			entries = []linkCopy{{name: name, from: name, node: n}}
		}
		for _, e := range entries {
			if err := writeEntry(tw, e.name, e.node, g.blobs[e.from]); err != nil {
				return leftOut{}, err
			}
			written++
		}
	}
	if written == 0 {
		return leftOut{}, &gitError{rule: true, detail: "The commit's tree is empty: it holds no module."}
	}
	if err := tw.Close(); err != nil {
		return leftOut{}, err
	}
	return left, zw.Close()
}

// gitTree is a commit's tree as it is read from its objects: the names in Git's order, and each file's blob.
type gitTree struct {
	objs  map[string]*gitObject
	b     gitBounds
	tree  *linkTree
	order []string
	blobs map[string][]byte
}

// read reads the entries of the tree object id below prefix.
func (g *gitTree) read(ctx context.Context, id, prefix string, depth int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if depth > 64 {
		return gitTooLarge("a tree deeper than 64 directories")
	}
	t, ok := g.objs[id]
	if !ok || t.typ != objTree {
		return gitBroken("a pack that holds every tree of the commit")
	}
	data := t.data
	for len(data) > 0 {
		sp := bytes.IndexByte(data, ' ')
		nul := bytes.IndexByte(data, 0)
		if sp < 0 || nul < sp || len(data) < nul+1+sha1.Size {
			return gitBroken("a tree entry")
		}
		mode, entry := string(data[:sp]), string(data[sp+1:nul])
		child := hexOID(data[nul+1 : nul+1+sha1.Size])
		data = data[nul+1+sha1.Size:]
		path := prefix + entry
		if entry == "" || entry == "." || entry == ".." || strings.EqualFold(entry, ".git") || strings.ContainsAny(entry, "/\\\x00") || hasControl(entry) {
			return &gitError{rule: true, detail: "The commit's tree has an entry named " + quote(path) + ", which no archive of Quader holds."}
		}
		if len(g.order) == g.b.Entries {
			return gitTooLarge("more than " + strconv.Itoa(g.b.Entries) + " entries")
		}
		g.order = append(g.order, path)
		if err := g.entry(path, mode, child); err != nil {
			return err
		}
		if mode == "40000" || mode == "040000" {
			if err := g.read(ctx, child, path+"/", depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// entry records one entry of a tree by its mode.
func (g *gitTree) entry(path, mode, id string) error {
	n := treeNode{mode: 0o644}
	switch mode {
	case "40000", "040000":
		return gitTreeRefused(g.tree.add(path, treeNode{dir: true, mode: 0o755}))
	case "160000":
		return &gitError{rule: true, detail: "The commit's tree has the submodule " + quote(path) + ", which the clients' clone fetches and Quader does not."}
	case "100644", "100664", "120000":
	case "100755":
		n.mode = 0o755
	default:
		return gitBroken("a tree entry of a known mode")
	}
	o, ok := g.objs[id]
	if !ok || o.typ != objBlob {
		return gitBroken("a pack that holds every file of the commit")
	}
	if mode == "120000" {
		return gitTreeRefused(g.tree.addLink(path, string(o.data)))
	}
	n.size, g.blobs[path] = int64(len(o.data)), o.data
	return gitTreeRefused(g.tree.add(path, n))
}

// gitTreeRefused is a refusal or a bound of the tree's links and files in the form of the Git answer's other refusals.
func gitTreeRefused(err error) error {
	var e *errs.Error
	if asErr(err, &e) {
		return &gitError{rule: true, detail: e.Detail}
	}
	return err
}

// because is what the 502 of e keeps of err: the cause, and the mark of a rule of Quader's (errs.WithOwnRule).
func (e *gitError) because(err error) []errs.Option {
	if e.rule {
		return []errs.Option{errs.WithCause(err), errs.WithOwnRule()}
	}
	return []errs.Option{errs.WithCause(err)}
}

// gitFailure is the 502 of a Git answer Quader cannot use, naming the rule; every other error stays what it is.
func gitFailure(err error) error {
	var g *gitError
	if errors.As(err, &g) {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, g.detail, g.because(err)...)
	}
	return err
}

// acceptGitPack puts the archive of the fetched commit's tree around a fetch answer (R-TF-017, Q-TF-102): the commit is the one the
// request asked for, read again from its body, and every object of the archive is named by that commit's id. The archive has no
// announced length, so the engine holds the client's answer until it is stored, and a refusal is a 502 before a byte reaches the client.
func acceptGitPack(p formats.Path, req *http.Request, resp *http.Response) error {
	want, ok := "", false
	if req.GetBody != nil {
		if rc, err := req.GetBody(); err == nil {
			body, _ := io.ReadAll(io.LimitReader(rc, 64<<10))
			_ = rc.Close()
			want, ok = wantOf(body)
		}
	}
	if !ok {
		_ = resp.Body.Close()
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: the fetch of a Git repository names no commit")
	}
	var log *slog.Logger
	if resp.Request != nil {
		log = observability.LoggerFrom(resp.Request.Context())
	}
	body := &arriving{ReadCloser: resp.Body}
	pr, pw := io.Pipe()
	var err error
	panics.Go(log, "the archive of a Git commit of a Terraform remote", func() {
		var left leftOut
		if left, err = gitArchive(context.Background(), body, pw, want, defaultGitBounds); err == nil {
			logLeftOut(log, p, left)
		}
	}, func(panicked error) {
		_ = body.Close()
		switch {
		case panicked != nil:
			err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The Git repository's commit could not be written as an archive.", errs.WithCause(panicked))
		case err != nil:
			err = refusedGit(p, body.failure(err))
		}
		_ = pw.CloseWithError(err)
	})
	resp.Body = pr
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
	resp.Header.Set("Content-Type", "application/gzip")
	return nil
}

// gitArchive reads a fetch answer and writes the archive of the commit want's tree.
func gitArchive(ctx context.Context, r io.Reader, w io.Writer, want string, b gitBounds) (leftOut, error) {
	pack, err := packOf(r)
	if err != nil {
		return leftOut{}, err
	}
	objs, err := readPack(ctx, pack, b)
	if err != nil {
		return leftOut{}, err
	}
	return treeArchive(ctx, objs, want, w, b)
}

// refusedGit is the error of a Git answer Quader refuses: 502 naming the module and the rule.
func refusedGit(p formats.Path, err error) error {
	var g *gitError
	if !errors.As(err, &g) {
		return err
	}
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The Git repository of "+m.Display()+" "+s.Version+" cannot be stored: "+g.detail, g.because(err)...)
}
