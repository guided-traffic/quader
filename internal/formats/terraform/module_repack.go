package terraform

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/workmem"
)

// A GitHub archive is stored without its top directory (R-TF-017, Q-TF-61): codeload.github.com packs the tree of a ref below one
// directory <repo>-<ref>/, and Terraform and OpenTofu install a registry module by joining the subdirectory of X-Terraform-Get to the
// unpacked package as it is written, so a glob such as //* is never expanded there. The remote therefore rewrites the archive as it
// arrives: every entry below the top directory moves to the root, the top directory itself and the PAX global header that `git archive`
// writes first (Q-TF-65) are left out, and the result is the item the remote stores and serves. The answer of the download route is the
// stored archive's address without a subdirectory.
//
//	codeload.github.com:  pax_global_header, terraform-aws-network-1.0.0/, terraform-aws-network-1.0.0/main.tf, …
//	the stored item:      main.tf, …
//
// The rewrite streams, and the bounds of the format (entries, expanded bytes, the archive's ratio) apply to the upstream's archive as they apply to an
// uploaded one. A symbolic link becomes what it names (module_links.go, Q-TF-121), which may stand before or after it in the stream: the
// upstream's compressed bytes are kept while they pass, up to 64 MiB, and only when the archive holds a link they are read a second time
// for the contents of the copies. An archive without a link needs neither the kept bytes nor the bound.

// repackedModTime is the time every entry of a stored archive carries: the rewrite keeps no time of the upstream, so that the stored
// bytes depend on the tree alone.
var repackedModTime = time.Unix(0, 0).UTC()

// acceptGitHubArchive puts the rewrite around the body of a codeload answer. The rewritten archive has another length, so the announced
// one is dropped (formats.RemoteAdapter.AcceptResponse); the engine then holds the client's answer until the item is stored, and a
// refusal of the archive is a 502 before a byte reaches the client.
func acceptGitHubArchive(p formats.Path, resp *http.Response) {
	var log *slog.Logger // without a request a panic of the rewrite is contained, not logged
	var work workmem.Charger
	if resp.Request != nil {
		log, work = observability.LoggerFrom(resp.Request.Context()), workmem.From(resp.Request.Context())
	}
	resp.Body = stripTopDirectory(log, work, resp.Body, Format{}.Descriptor().Limits, p, nil)
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
	resp.Header.Set("Content-Type", "application/gzip")
}

// stripTopDirectory returns the rewritten archive of body as a reader; a refusal is the reader's error, and so is a panic of the
// rewrite, which log records. What the rewrite keeps of the entries is charged to work, nil for none. Closing the reader stops the
// rewrite and closes body.
func stripTopDirectory(log *slog.Logger, work workmem.Charger, body io.ReadCloser, l untrusted.Limits, p formats.Path, skip func(name string) bool) io.ReadCloser {
	pr, pw := io.Pipe()
	src := &arriving{ReadCloser: body}
	var err error
	panics.Go(log, "the rewrite of a module archive of a Terraform remote", func() {
		var left leftOut
		if left, err = repackModule(workmem.With(context.Background(), work), src, pw, l, skip); err == nil {
			logLeftOut(log, p, left)
		}
	}, func(panicked error) {
		_ = body.Close()
		switch {
		case panicked != nil:
			err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's module archive could not be rewritten.", errs.WithCause(panicked))
		case err != nil:
			err = refusedArchive(p, src.failure(err))
		}
		_ = pw.CloseWithError(err)
	})
	return pr
}

// repackModule writes the archive of r to w without its one top directory, and without the entries below it that skip names (nil for
// none: Mercurial's .hg_archival.txt, Q-TF-110), each link replaced by what it names (Q-TF-121); it answers the links it left out. Every
// entry passes the rules of an uploaded archive (R-TF-004) and the bounds of l; an entry beside the top directory, or a file at the root,
// refuses the archive: it is not one of GitHub's or Mercurial's. So does a PAX global header other than the first one of `git archive`
// (Q-ARCH-1599). An archive with a link is refused past l.UncompressedBytes of compressed bytes, the bound of what a reader holds in memory.
// The reader's time runs over the second pass alone: the first waits for the bytes of r, whose time is the transfer's (R-ARCH-028).
func repackModule(ctx context.Context, r io.Reader, w io.Writer, l untrusted.Limits, skip func(name string) bool) (leftOut, error) {
	l = untrusted.DefaultLimits().Tighten(l)
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	kept := &keptBody{max: l.UncompressedBytes}
	tree := newLinkTree(l.Entries, l.StreamBytes)
	top := newTopTar(ctx, io.TeeReader(r, kept), l, skip)
	defer top.t.Close()
	if err := repackEntries(top, tw, tree, kept); err != nil {
		return leftOut{}, err
	}
	var left leftOut
	written := len(tree.nodes)
	if len(tree.links) > 0 {
		actx, cancel := l.Context(ctx)
		defer cancel()
		copies, lost, err := tree.resolve(actx)
		if err != nil {
			return leftOut{}, err
		}
		again := newTopTar(actx, kept.reader(), l, skip)
		defer again.t.Close()
		if err := writeCopies(again, tw, copies); err != nil {
			return leftOut{}, err
		}
		left, written = lost, written+len(copies)
	}
	if written == 0 {
		return leftOut{}, invalidArchive("The archive holds nothing below its top directory.")
	}
	if err := tw.Close(); err != nil {
		return leftOut{}, err
	}
	return left, zw.Close()
}

// repackEntries is the first pass: every file and folder is written as it passes, and the tree is told every name.
func repackEntries(t *topTar, tw *tar.Writer, tree *linkTree, kept *keptBody) error {
	for {
		e, name, err := t.next()
		end := errors.Is(err, io.EOF)
		if err != nil && !end {
			return err
		}
		if len(tree.links) > 0 && kept.over {
			return untrusted.TooLarge("the archive holds a symbolic link and is larger than "+strconv.FormatInt(kept.max, 10)+
				" bytes, up to which Quader reads what a link names", errs.WithBound(errs.BoundArchiveReadBytes, kept.max, max(kept.n, kept.max+1)))
		}
		switch {
		case end:
			return nil
		case e.Link:
			err = tree.addLink(name, e.Linkname)
		default:
			if err = tree.add(name, treeNode{dir: e.Dir, size: e.Size, mode: e.Mode}); err == nil {
				err = t.copyEntry(tw, e, name)
			}
		}
		if err != nil {
			return err
		}
	}
}

// writeCopies is the second pass, over the kept bytes: the folders first, in the order of the links' names, then each file's copies when
// the pass meets it. A file is held in memory once for all its copies, against the reader's bound of what is read into memory.
func writeCopies(t *topTar, tw *tar.Writer, copies map[string][]linkCopy) error {
	files := map[string][]linkCopy{}
	for _, link := range slices.Sorted(maps.Keys(copies)) {
		for _, c := range copies[link] {
			if !c.node.dir {
				files[c.from] = append(files[c.from], c)
			} else if err := writeEntry(tw, c.name, c.node, nil); err != nil {
				return err
			}
		}
	}
	for len(files) > 0 {
		e, name, err := t.next()
		if errors.Is(err, io.EOF) {
			return errs.E(errs.Internal, errs.CodeInternal, "terraform: the second pass over a module archive lacks a file of the first")
		}
		if err != nil {
			return err
		}
		if len(files[name]) == 0 {
			continue
		}
		data, err := t.t.ReadEntry(e.Size)
		if err != nil {
			return t.inRepository(err)
		}
		for _, c := range files[name] {
			if err := writeEntry(tw, c.name, c.node, data); err != nil {
				return err
			}
		}
		delete(files, name)
	}
	return nil
}

// writeEntry writes a folder, or a file with its content, under name.
func writeEntry(tw *tar.Writer, name string, n treeNode, data []byte) error {
	if err := tw.WriteHeader(entryHeader(name, n)); err != nil || n.dir {
		return err
	}
	_, err := tw.Write(data)
	return err
}

// entryHeader is the header of an entry of an archive Quader writes.
func entryHeader(name string, n treeNode) *tar.Header {
	h := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: n.mode & 0o777, Size: n.size, ModTime: repackedModTime, Format: tar.FormatPAX}
	if n.dir {
		h.Typeflag, h.Name, h.Size = tar.TypeDir, name+"/", 0
	}
	return h
}

// topTar reads an archive whose entries lie below one top directory, as the entries below it.
type topTar struct {
	t    *untrusted.TarReader
	skip func(name string) bool
	top  string
	last string // the name of the entry the reader met last, as the archive spells it
}

func newTopTar(ctx context.Context, r io.Reader, l untrusted.Limits, skip func(name string) bool) *topTar {
	a := &topTar{skip: skip}
	// StopBefore stops nothing here: it is shown every name before the reader judges the entry, so that a refusal can name it whole.
	a.t = untrusted.NewTarGz(ctx, r, l, untrusted.GlobalHeaders(), untrusted.ContainedSymlinks(),
		untrusted.StopBefore(func(name string) bool { a.last = name; return false }))
	return a
}

// next is the next entry below the top directory with its name there; io.EOF after the last.
func (a *topTar) next() (untrusted.Entry, string, error) {
	for {
		e, err := a.t.Next()
		if err != nil {
			return e, "", a.inRepository(err)
		}
		name, err := entryName(e.Name, e.Dir)
		if err != nil {
			return e, "", err
		}
		if name == "" {
			continue
		}
		first, rest, _ := strings.Cut(name, "/")
		switch {
		case a.top == "":
			a.top = first
		case first != a.top:
			return e, "", invalidArchive("The archive has more than one entry at its root (" + quote(a.top) + " and " + quote(first) + "): a GitHub or Mercurial archive has one top directory.")
		}
		switch {
		case rest == "" && !e.Dir:
			return e, "", invalidArchive("The entry " + quote(name) + " lies at the archive's root: a GitHub or Mercurial archive has one top directory.")
		case rest == "":
			continue
		case a.skip == nil || !a.skip(rest):
			return e, rest, nil
		case !e.Dir && !e.Link:
			if _, err := a.t.Stream(io.Discard); err != nil {
				return e, "", a.inRepository(err)
			}
		}
	}
}

// copyEntry writes the current entry under its new name: a directory, or a regular file with its content and mode.
func (a *topTar) copyEntry(tw *tar.Writer, e untrusted.Entry, name string) error {
	if err := tw.WriteHeader(entryHeader(name, treeNode{dir: e.Dir, size: e.Size, mode: e.Mode})); err != nil || e.Dir {
		return err
	}
	_, err := a.t.Stream(tw)
	return a.inRepository(err)
}

// inRepository says a refusal of the shared reader in the repository's words: the reader names an entry as the archive spells it, cut at 80
// bytes, of which GitHub's top directory takes most; here it is named whole and without that directory.
func (a *topTar) inRepository(err error) error {
	var e *errs.Error
	if !asErr(err, &e) {
		return err
	}
	_, name, below := strings.Cut(strings.TrimPrefix(a.last, "./"), "/")
	for _, lead := range [...]string{"entry ", "the name "} {
		said, ok := strings.CutPrefix(e.Detail, lead)
		quoted, bad := strconv.QuotedPrefix(said)
		if !ok || bad != nil || !below || name == "" {
			continue
		}
		rule := strings.Replace(said[len(quoted):], `the link "`+a.top+"/", `the link "`, 1) // the other entry a rule for links names
		return errs.E(e.Kind, e.Code, lead+quotePath(name)+rule, errs.WithCause(err))
	}
	return err
}

// keptBody keeps what is written to it, up to max bytes; past them it keeps nothing and says so.
type keptBody struct {
	max, n int64
	over   bool
	chunks [][]byte
}

// keptChunk is the size of a piece of the kept bytes: pieces hold no more than was written, where one growing slice would hold its double.
const keptChunk = 64 << 10

func (k *keptBody) Write(p []byte) (int, error) {
	n := len(p)
	if k.n += int64(n); k.n > k.max {
		k.over, k.chunks = true, nil
		return n, nil
	}
	for len(p) > 0 {
		if i := len(k.chunks) - 1; i < 0 || len(k.chunks[i]) == keptChunk {
			k.chunks = append(k.chunks, make([]byte, 0, keptChunk))
		}
		c := &k.chunks[len(k.chunks)-1]
		m := min(len(p), keptChunk-len(*c))
		*c, p = append(*c, p[:m]...), p[m:]
	}
	return n, nil
}

func (k *keptBody) reader() io.Reader {
	rs := make([]io.Reader, len(k.chunks))
	for i, c := range k.chunks {
		rs[i] = bytes.NewReader(c)
	}
	return io.MultiReader(rs...)
}

// refusedArchive is the error of an upstream archive Quader refuses: 502 naming the rule, as the format's archive checks name it. A
// cancelled read and one the replica has no room for stay what they are, and so does an error no reader typed: the transfer or the
// replica's copy failed, not the archive.
func refusedArchive(p formats.Path, err error) error {
	var typed *errs.Error
	if errors.Is(err, context.Canceled) || errors.Is(err, io.ErrClosedPipe) || untrusted.NoRoom(err) || !asErr(err, &typed) {
		return err
	}
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	e := archiveError(err)
	var ee *errs.Error
	if asErr(e, &ee) && ee.Kind != errs.Internal {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream served an archive of "+m.Display()+" "+s.Version+" that Quader refuses: "+ee.Detail, errs.WithCause(err), errs.WithOwnRule())
	}
	return e
}
