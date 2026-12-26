package rpm

import (
	"bytes"
	"context"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// What a remote serves of its upstream's tree beside packages and the files a repomd.xml names (R-RPM-016, Q-RPM-680, Q-RPM-6120): only
// what Quader has read as what it is. A document passes no malware gate, so a file nobody read never becomes one.
//
//	.treeinfo, .discinfo                       ─▶ a text of UTF-8 without NUL ─▶ text/plain
//	any other name, repodata/repomd.xml.key    ─▶ armored public key blocks   ─▶ those blocks alone, application/pgp-keys
//	anything else, or more than 256 KiB        ─▶ 404 rpm_not_found, nothing stored
//	comps.xml, modules.yaml, updateinfo.xml    ─▶ of its kind, as an upload   ─▶ text/xml, application/yaml; else 502, nothing stored
//	repodata/<file> no repomd.xml names        ─▶ 404 rpm_not_found, the upstream is not asked
//
// The adapter's hooks enforce it (UpstreamRequest, AcceptResponse, PrepareFill), which the remote's own route and a virtual repository's
// read of a remote member both pass.

// maxTreeFileBytes bounds a key file and a text file of a tree: the bound of the module that reads the keys (openpgp.DefaultLimits).
const maxTreeFileBytes = 256 << 10

// isTreeFile reports whether a path is held to checkTreeFile: any other file of the tree, and the key beside the metadata.
func isTreeFile(rp rpmPath) bool { return rp.kind == kindOther || isRepoMDKey(rp) }

// isTreeText reports whether a file is one of the two texts an installer reads at the top of a tree.
func isTreeText(file string) bool { return file == ".treeinfo" || file == ".discinfo" }

// treeFileMedia is the media type of a file checkTreeFile passed: what Quader read it as, never what the upstream called it.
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

// namedRepoMD is the repomd.xml of the stored snapshot that names a metadata file whose name carries no digest; without one, or where it
// names no such file, the file's 404.
func namedRepoMD(ctx context.Context, rc formats.RemoteContext, rp rpmPath) (*repodata.UpstreamRepoMD, error) {
	md, err := snapshotRepoMD(ctx, rc, rp.root)
	if err != nil {
		return nil, err
	}
	if len(md.At(rp.location())) == 0 {
		return nil, errs.E(errs.NotFound, errs.CodeRPMNotFound, "The folder's repomd.xml names no file "+strconv.Quote(rp.file)+
			", and an RPM remote serves only the files it names. The remote reads repomd.xml when a client asks for it, so ask for that first.")
	}
	return md, nil
}

// checkUpstreamDocument holds an attached document of the upstream's tree to its kind, as an upload is held (R-RPM-011).
func checkUpstreamDocument(ctx context.Context, p, name string, body io.Reader) error {
	return passedOn(p, repodata.CheckAttached(ctx, name, body, repodata.DefaultLimits()))
}

// checkTreeFile refuses the fetched bytes of a tree's file that are neither a key file nor, by its name, a text. A key file is read as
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
	if _, err := openpgp.ParseStoredArchiveKeys(b, openpgp.DefaultLimits(), openpgp.KeyPolicy{}); err != nil || bytes.HasPrefix(b, []byte("#!")) {
		return noTreeFile() // a program that carries a key is no key file
	}
	return nil
}

// treeFileBytes is what a client gets of a stored file checkTreeFile passed: a text as the upstream sent it, and of a key file the armored
// blocks, each byte for byte, without the text a distribution writes around them. Nobody has read that text, and no malware gate asks about
// a document (Q-RPM-1871). A key file without such text is the upstream's bytes.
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
