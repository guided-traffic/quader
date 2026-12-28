package apk

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What a local repository serves of a directory's indexes on an endpoint with exposure rules (formats/alpine.md R-APK-025, Q-APK-74):
// the pair the job apk-index published, cut at the request to the packages the endpoint exposes and signed with the repository's key
// through the data port (Signers), as a virtual repository's merge is (R-APK-018): the cut is that merge with one member, the directory's
// own files, which lets in what the endpoint's view exposes. A pair every entry of which the view exposes is its files signed again,
// byte for byte the published ones. The cut is kept in the replica's rendition cache under the published files' digests, the keys and
// the endpoint's exposure fingerprint, so a build, a key change and a change of the rules each make a new one, and cut once per key in
// flight on a replica (Q-ARCH-1360); nothing is stored and no job runs. A virtual repository's merge reads the view itself (vmerge.keep).
//
//	GET <dir>/APKINDEX.tar.gz, Packages.adb ─▶ read check ─▶ the published pair's items, 503 while withheld ─▶ kept cut, or: read, cut by the view, signed
//	                                          ─▶ the asked file of the cut, its SHA-256 as ETag, dated as a merge (Q-APK-47)

// exposedRenderVersion is part of a kept cut's key: a change of what the cut writes or of how it is kept raises it.
const exposedRenderVersion = 1

// exposedKeep is what an endpoint lets into an index: on an endpoint with rules, the entries whose name and version its view exposes,
// none where the view is missing (an endpoint with rules whose view cannot be read exposes nothing, R-EP-018); nil elsewhere.
func exposedKeep(e formats.EndpointFacts) func(apkfile.Info) bool {
	if !e.Rules {
		return nil
	}
	v := e.Exposure
	return func(p apkfile.Info) bool { return v != nil && v.Package(p.Name) && v.Version(p.Name, p.Version) }
}

// serveExposedIndex answers GET and HEAD of an index of a local repository on an endpoint with exposure rules, after the read check: the
// asked file of the directory's cut, 404 where the job published none.
func (f *Format) serveExposedIndex(ctx context.Context, rq *formats.Request, w http.ResponseWriter, ap apkPath) error {
	gone := errs.NotFoundBecause("the directory has no index " + rq.Path.Path)
	family := indexFamily(ap.file)
	at := slices.Index(family, ap.file)
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	src := make([]*formats.Item, len(family))
	for j, name := range family {
		it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: ap.dir + "/" + name})
		if err != nil {
			return err
		}
		if found && !it.Folder {
			// The cut is made of the published pair, which no serve check guards here (Q-ARCH-1534).
			if err := indexhold.Check(ctx, rq.Host, ID, it.Ref, ap.dir); err != nil {
				return err
			}
			src[j] = &it
		}
	}
	if src[at] == nil {
		return gone
	}
	keys, err := st.Keys(ctx, rq.RepoRef().ID)
	if err != nil {
		return err
	}
	key := exposedKey(rq, ap.dir, src, keys)
	// One cut per key in flight on the replica: concurrent first requests wait for it and share it (Q-ARCH-1360).
	kept, err := rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) {
		return f.cutLocal(ctx, rq, st, ap.dir, family, src)
	})
	if err != nil {
		return err
	}
	when, files, ok := unpackCut(kept, len(family))
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "A kept cut of "+ap.dir+" does not read.")
	}
	if files[at] == nil {
		return gone
	}
	contentType := dirindex.MediaV3
	if ap.file == IndexV2 {
		contentType = dirindex.MediaV2
	}
	return writeDoc(rq, w, sha256.Sum256(files[at]), when, "", files[at], contentType)
}

// exposedKey is a kept cut's key: the repository, its settings, the directory, the published files' SHA-256 and items, the key files that
// sign, the endpoint and its exposure fingerprint.
func exposedKey(rq *formats.Request, dir string, src []*formats.Item, keys []rows.KeyFile) formats.RenditionKey {
	h := sha256.New()
	field := func(s string) {
		_, _ = io.WriteString(h, s)
		_, _ = h.Write([]byte{0})
	}
	for _, it := range src {
		if it == nil {
			field("-")
			continue
		}
		field(hex.EncodeToString(it.Digests.SHA256) + "/" + strconv.FormatInt(it.Ref.ID, 10))
	}
	for _, k := range keys {
		field(k.Name)
		field(k.Public)
	}
	return formats.RenditionKey{
		Repo: rq.RepoRef(), Package: dir, Variant: "exposed@" + hex.EncodeToString(h.Sum(nil)), Encoding: "identity",
		Endpoint: rq.Endpoint.Name, Exposure: rq.Endpoint.ExposureFingerprint, Settings: strconv.FormatInt(rq.Repo.Version, 10),
		RenderVersion: exposedRenderVersion,
	}
}

// cutLocal reads the published files of the family, cuts them by the endpoint's view and signs them with the repository's keys, and
// packs the cut with the time it is dated. The files are the repository's own, which the job signed; their signatures are not read.
func (f *Format) cutLocal(ctx context.Context, rq *formats.Request, st Store, dir string, family []string, src []*formats.Item) ([]byte, error) {
	files := make([]*indexFile, len(family))
	work := workmem.NewMeter(ctx, workStep)
	defer work.Release() // the merge below reads the entries, and the pack copies its files
	for j, it := range src {
		if it == nil {
			continue
		}
		if err := work.Add(min(it.Size, MaxDocumentBytes)); err != nil {
			return nil, err
		}
		doc, err := readItem(ctx, rq.Host, *it)
		if err != nil {
			return nil, err
		}
		if files[j], err = readOwn(doc, family[j] != IndexV2, work.Add); err != nil {
			return nil, err
		}
	}
	signers, err := st.Signers(ctx, rq.RepoRef().ID)
	if err != nil {
		return nil, err
	}
	if len(signers) == 0 {
		return nil, errs.E(errs.Unavailable, errs.CodeUnavailable,
			"The repository has no primary signing key to sign the indexes of an endpoint with exposure rules (R-APK-010).")
	}
	mg, err := mergeDirectory(ctx, dirindex.Description(rq.Repo.Name.String(), dir), dir, family,
		[]mergePart{{files: files, keep: exposedKeep(rq.Endpoint)}}, signers, work.Add)
	if err == nil && slices.Contains(mg.tooLarge, true) { // not reached: a cut takes no more than the published file it is cut from
		err = errs.E(errs.Internal, errs.CodeInternal, "The cut index of "+dir+" cannot be written.")
	}
	if err != nil {
		return nil, err
	}
	when := f.stamps.date(cutStampKey(rq, dir, family), mg.files, time.Now())
	return packCut(when, mg.files), nil
}

// cutStampKey names a directory's family on an endpoint in the replica's stamps (Q-APK-47): each endpoint's cut is dated on its own.
func cutStampKey(rq *formats.Request, dir string, family []string) string {
	return strconv.FormatInt(rq.RepoRef().ID, 10) + "@" + dir + "@" + family[0] + "@" + rq.Endpoint.Name + "@" + rq.Endpoint.ExposureFingerprint
}

// readItem reads a published index, of one above MaxDocumentBytes a byte more, which readOwn refuses.
func readItem(ctx context.Context, h formats.Host, it formats.Item) ([]byte, error) {
	rc, err := h.Items().Open(ctx, it)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(io.LimitReader(rc, MaxDocumentBytes+1))
}

// packCut is a cut as the rendition cache keeps it: the second it is dated, then each file as a length and its bytes, -1 for a file the
// directory does not have.
func packCut(when time.Time, files [][]byte) []byte {
	out := binary.AppendVarint(nil, when.Unix())
	for _, f := range files {
		n := int64(len(f))
		if f == nil {
			n = -1
		}
		out = binary.AppendVarint(out, n)
		out = append(out, f...)
	}
	return out
}

// unpackCut reads a kept cut of n files; ok is false for bytes packCut did not write.
func unpackCut(kept []byte, n int) (time.Time, [][]byte, bool) {
	unix, k := binary.Varint(kept)
	if k <= 0 {
		return time.Time{}, nil, false
	}
	kept = kept[k:]
	files := make([][]byte, 0, n)
	for range n {
		size, k := binary.Varint(kept)
		if k <= 0 || size < -1 || size > int64(len(kept)-k) {
			return time.Time{}, nil, false
		}
		kept = kept[k:]
		if size < 0 {
			files = append(files, nil)
			continue
		}
		files = append(files, kept[:size:size])
		kept = kept[size:]
	}
	return time.Unix(unix, 0).UTC(), files, len(kept) == 0
}
