package terraform

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/panics"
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
// The rewrite streams: nothing is kept in memory beyond tar's and gzip's buffers, and the bounds of the format (entries, expanded
// bytes, ratio) apply to the upstream's archive as they apply to an uploaded one.

// repackedModTime is the time every entry of a stored archive carries: the rewrite keeps no time of the upstream, so that the stored
// bytes depend on the tree alone.
var repackedModTime = time.Unix(0, 0).UTC()

// acceptGitHubArchive puts the rewrite around the body of a codeload answer. The rewritten archive has another length, so the announced
// one is dropped (formats.RemoteAdapter.AcceptResponse); the engine then holds the client's answer until the item is stored, and a
// refusal of the archive is a 502 before a byte reaches the client.
func acceptGitHubArchive(p formats.Path, resp *http.Response) {
	var log *slog.Logger // without a request a panic of the rewrite is contained, not logged
	if resp.Request != nil {
		log = observability.LoggerFrom(resp.Request.Context())
	}
	resp.Body = stripTopDirectory(log, resp.Body, Format{}.Descriptor().Limits, p, nil)
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("ETag")
	resp.Header.Set("Content-Type", "application/gzip")
}

// stripTopDirectory returns the rewritten archive of body as a reader; a refusal is the reader's error, and so is a panic of the
// rewrite, which log records. Closing the reader stops the rewrite and closes body.
func stripTopDirectory(log *slog.Logger, body io.ReadCloser, l untrusted.Limits, p formats.Path, skip func(name string) bool) io.ReadCloser {
	pr, pw := io.Pipe()
	var err error
	panics.Go(log, "the rewrite of a module archive of a Terraform remote", func() {
		err = repackModule(context.Background(), body, pw, l, skip)
	}, func(panicked error) {
		_ = body.Close()
		switch {
		case panicked != nil:
			err = errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's module archive could not be rewritten.", errs.WithCause(panicked))
		case err != nil:
			err = refusedArchive(p, err)
		}
		_ = pw.CloseWithError(err)
	})
	return pr
}

// repackModule writes the archive of r to w without its one top directory, and without the entries below it that skip names (nil for
// none: Mercurial's .hg_archival.txt, Q-TF-110). Every entry passes the rules of an uploaded archive (R-TF-004) and the bounds of l; an
// entry beside the top directory, or a file at the root, refuses the archive: it is not one of GitHub's or Mercurial's. So does
// a PAX global header other than the first one of `git archive` (Q-ARCH-1599).
func repackModule(ctx context.Context, r io.Reader, w io.Writer, l untrusted.Limits, skip func(name string) bool) error {
	actx, cancel := l.Context(ctx)
	defer cancel()
	t := untrusted.NewTarGz(actx, r, l, untrusted.GlobalHeaders())
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	top, entries := "", 0
	for {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name, err := entryName(e.Name, e.Dir)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		first, rest, _ := strings.Cut(name, "/")
		switch {
		case top == "":
			top = first
		case first != top:
			return invalidArchive("The archive has more than one entry at its root (" + quote(top) + " and " + quote(first) + "): a GitHub or Mercurial archive has one top directory.")
		}
		if rest == "" {
			if !e.Dir {
				return invalidArchive("The entry " + quote(name) + " lies at the archive's root: a GitHub or Mercurial archive has one top directory.")
			}
			continue
		}
		if skip != nil && skip(rest) {
			if _, err := t.Stream(io.Discard); err != nil {
				return err
			}
			continue
		}
		if err := copyEntry(t, tw, e, rest); err != nil {
			return err
		}
		entries++
	}
	if entries == 0 {
		return invalidArchive("The archive holds nothing below its top directory.")
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

// copyEntry writes one entry under its new name: a directory, or a regular file with its content and mode.
func copyEntry(t *untrusted.TarReader, tw *tar.Writer, e untrusted.Entry, name string) error {
	h := &tar.Header{Name: name, Mode: e.Mode & 0o777, ModTime: repackedModTime, Format: tar.FormatPAX}
	if e.Dir {
		h.Typeflag, h.Name = tar.TypeDir, name+"/"
		return tw.WriteHeader(h)
	}
	h.Typeflag, h.Size = tar.TypeReg, e.Size
	if err := tw.WriteHeader(h); err != nil {
		return err
	}
	_, err := t.Stream(tw)
	return err
}

// refusedArchive is the error of an upstream archive Quader refuses: 502 naming the rule, as the format's archive checks name it. A
// cancelled read stays what it is.
func refusedArchive(p formats.Path, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, io.ErrClosedPipe) {
		return err
	}
	s, _ := ParsePath(p.Path)
	m, _ := SplitPackage(s.Package)
	e := archiveError(err)
	var ee *errs.Error
	if asErr(e, &ee) && ee.Kind != errs.Internal {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream served an archive of "+m.Display()+" "+s.Version+" that Quader refuses: "+ee.Detail, errs.WithCause(err))
	}
	return e
}
