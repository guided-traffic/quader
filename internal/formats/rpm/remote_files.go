package rpm

import (
	"bytes"
	"io"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What a remote serves of "any other path" of its upstream's tree (R-RPM-015, Q-RPM-680): only what Quader has read as what it is. A
// document passes no malware gate, so a file nobody read never becomes one.
//
//	.treeinfo, .discinfo ─▶ a text of UTF-8 without NUL  ─▶ text/plain
//	any other name       ─▶ armored public key blocks    ─▶ those blocks alone, application/pgp-keys
//	anything else, or more than 256 KiB ─▶ 404 rpm_not_found, nothing stored
//
// The adapter's two hooks enforce it (AcceptResponse, PrepareFill), which the remote's own route and a virtual repository's read of a
// remote member both pass.

// maxTreeFileBytes bounds a key file and a text file of a tree: the bound of the module that reads the keys (openpgp.DefaultLimits).
const maxTreeFileBytes = 256 << 10

// isTreeText reports whether a file is one of the two texts an installer reads at the top of a tree.
func isTreeText(file string) bool { return file == ".treeinfo" || file == ".discinfo" }

// treeFileMedia is the media type of an other file a remote passed: what Quader read it as, never what the upstream called it.
func treeFileMedia(file string) string {
	if isTreeText(file) {
		return "text/plain; charset=utf-8"
	}
	return KeyContentType
}

// noTreeFile is the 404 of a file a remote does not serve.
func noTreeFile() error {
	return errs.E(errs.NotFound, errs.CodeRPMNotFound, "An RPM remote serves packages, repository metadata, .treeinfo and key files. "+
		"Fetch other files of the tree through a generic remote.")
}

// checkTreeFile refuses the fetched bytes of an other file that are neither a key file nor, by its name, a text. A key file is read as
// rpm.upstreamKeys is (openpgp.ParseStoredArchiveKeys: text may stand around its blocks) and for its structure alone: whether it is valid and strong enough is the client's to judge.
func checkTreeFile(file string, body io.ReaderAt, size int64) error {
	if size > maxTreeFileBytes {
		return noTreeFile()
	}
	b, err := io.ReadAll(io.NewSectionReader(body, 0, size))
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The fetched document cannot be read.", errs.WithCause(err))
	}
	if isTreeText(file) {
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return noTreeFile()
		}
		return nil
	}
	if _, err := openpgp.ParseStoredArchiveKeys(b, openpgp.DefaultLimits()); err != nil || bytes.HasPrefix(b, []byte("#!")) {
		return noTreeFile() // a program that carries a key is no key file
	}
	return nil
}

// treeFileBytes is what a client gets of a stored other file: a text as the upstream sent it, and of a key file the armored blocks,
// each byte for byte, without the text a distribution writes around them. Nobody has read that text, and no malware gate asks about a
// document (Q-RPM-680). A key file without such text is the upstream's bytes.
func treeFileBytes(file string, stored []byte) ([]byte, error) {
	if isTreeText(file) {
		return stored, nil
	}
	blocks, err := openpgp.ArmoredBlocks(stored)
	if err != nil {
		return nil, noTreeFile()
	}
	return blocks, nil
}

// treeFileBody ends the read of an answer that announced no length once it is above the bound.
type treeFileBody struct {
	io.ReadCloser
	left int64
}

func (b *treeFileBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.left -= int64(n); b.left < 0 {
		return n, noTreeFile()
	}
	return n, err
}
