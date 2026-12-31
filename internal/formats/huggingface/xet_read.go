package huggingface

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/huggingface/xet"
	"github.com/guided-traffic/quader/internal/malware/picklename"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Xet reads above the threshold (R-HF-033, R-HF-034, Q-HF-67, Q-HF-97 to Q-HF-101). The HEAD of a file larger than
// huggingface.xet_read_threshold names Quader's own Xet token route; the token's casUrl names the commit, and below it the
// reconstruction of a file of that commit by its SHA-256 lists links to xorbs that Quader synthesizes from the stored file: chunks of
// 65,536 bytes with scheme 0, 1,000 to a xorb, every offset arithmetic. Nothing is chunked or stored for Xet.
//
//	client                                   Quader
//	HEAD {id}/resolve/{rev}/f            ─▶  X-Xet-Hash: <sha256>, Link: <…/xet-read-token/{commit}>; rel="xet-auth"
//	GET  api/models/{id}/xet-read-token  ─▶  accessToken (a registry token of the kind Xet), exp, casUrl …/api/xet/read/{id}/{commit}
//	GET  {casUrl}/v2/reconstructions/h   ─▶  501, so hf_xet asks v1
//	GET  {casUrl}/v1/reconstructions/h   ─▶  terms and fetch_info, one per xorb, each url with a grant of 3,600 s
//	GET  {casUrl}/xorbs/h/{n}, Range     ─▶  [8-byte header][65,536 bytes] … read by range from the stored file

// DefaultXetReadThreshold is the threshold of a replica nobody bound: huggingface_hub's own limit of a plain-HTTP download
// (MAX_HTTP_DOWNLOAD_SIZE), the default of huggingface.xet_read_threshold.
const DefaultXetReadThreshold int64 = 50_000_000_000

// The geometry of a synthesized xorb (Q-HF-67) is the leaf's (xet.SynthChunkBytes, xet.SynthXorbChunks), which a Bastion shares
// (bastion.md Q-BAS-570); xetXorbDomain begins the input of a xorb's hash.
const xetXorbDomain = "quader xet xorb v1"

// The bound of a reconstruction's answer (R-HF-034, Q-HF-730): the xorbs it names, about 1.07 TB of a file and 13 MB of answer, whatever
// size a listing declares; and the work memory each is charged with, its term and its link as values and as text.
const (
	maxReconXorbs  = 16_384
	reconXorbBytes = 2 << 10
)

// The life of a xorb link's grant (R-HF-034) and the wait a link of a remote's file that is not stored yet names.
const (
	xetGrantTTL    = time.Hour
	xetRetryAfter  = 30 * time.Second
	headerXetHash  = "X-Xet-Hash"
	headerXetCAS   = "X-Xet-Cas-Url"
	headerXetToken = "X-Xet-Access-Token" //nolint:gosec // G101: the name of a header, not a credential
	headerXetExp   = "X-Xet-Token-Expiration"
)

// xetBindings holds huggingface.xet_read_threshold per Host: a process may hold several replicas, each bound by the composition root.
type xetBindings struct {
	thresholds sync.Map // formats.Host -> int64
}

// Bind gives the format the huggingface section of the configuration of the replica that owns the Host h (R-HF-033). It must be called
// once per Host, before the replica serves; a Host nobody bound reads by Xet above [DefaultXetReadThreshold].
func (f Format) Bind(h formats.Host, cfg *config.Config, _ *observability.Metrics) {
	if f.xet != nil {
		f.xet.thresholds.Store(h, int64(cfg.HuggingFace.XetReadThreshold))
	}
}

// xetThreshold is the threshold of the replica of h.
func (f Format) xetThreshold(h formats.Host) int64 {
	if f.xet != nil {
		if v, ok := f.xet.thresholds.Load(h); ok {
			return v.(int64)
		}
	}
	return DefaultXetReadThreshold
}

// writeXetSignals adds Quader's two Xet signals to the header of a file larger than the threshold (R-HF-033): its SHA-256 as X-Xet-Hash and
// the token route of its commit as Link rel="xet-auth". A file at or below the threshold gets neither (R-HF-008), and so does a file in
// git, which names no SHA-256 (Q-HF-97), and a file of a remote that passes files through, which keeps no copy for Xet to read: its
// client downloads it over HTTP (Q-HF-134). A dataset's file names its dataset's token route (R-HF-043, R-HF-045).
func (f Format) writeXetSignals(rq *formats.Request, h http.Header, id, commit string, e Entry) {
	if e.LFS == nil || e.FileSize() <= f.xetThreshold(rq.Host) || passesThrough(rq) {
		return
	}
	h.Set(headerXetHash, e.LFS.OID)
	h.Set("Link", "<"+repoURL(rq)+escapePath(InfoPath(id)+"/"+opXetReadToken+"/"+commit)+`>; rel="xet-auth"`)
}

// remoteEntryHeaders adds the headers of a remote's file's listing entry to its GET's 200 (Q-HF-132), read from the commit's listing as
// its HEAD reads them, but only from what the remote stores: a GET asks the upstream for nothing but the file, and a cached file is
// served as cached (R-REPO-029). The client's HEAD before the GET has stored and cached the listing; a GET without one, or a listing that
// cannot be read, adds none, and the answer is the file without them.
func (f Format) remoteEntryHeaders(ctx context.Context, rq *formats.Request, id, commit, file string) func(http.Header) {
	return func(h http.Header) {
		cv := *rq
		cv.CacheView = true
		l, err := readListing(ctx, rq.Host, &cv, id, commit)
		if err != nil {
			return
		}
		if e, ok := l.Find(file); ok && e.IsFile() {
			f.writeEntryHeaders(rq, h, id, commit, e)
		}
	}
}

// repoURL is the URL of the repository the client addressed with its trailing slash, the base of every URL the Xet routes hand out: a
// virtual repository's through it, whichever member serves the model (R-HF-035).
func repoURL(rq *formats.Request) string {
	u := rq.Host.Links(rq).Registry(rq.Addressed())
	if !strings.HasSuffix(u, "/") {
		u += "/"
	}
	return u
}

// casURL is the casUrl of a read token (R-HF-029, Q-HF-98): the repository's URL, api/xet/read, the model and the commit.
func casURL(rq *formats.Request, id, commit string) string {
	return repoURL(rq) + escapePath(xetReadPath+"/"+id+"/"+commit)
}

// xetTokenAnswer is the body of a token answer that hf_xet reads.
type xetTokenAnswer struct {
	AccessToken string `json:"accessToken"`
	Exp         int64  `json:"exp"`
	CasURL      string `json:"casUrl"`
}

// xetReadToken is GET api/models/{id}/xet-read-token/{rev} (R-HF-029): a Xet token with pull on the model, in both forms, the body that
// hf_xet reads and the headers that huggingface_hub reads, with the casUrl of the commit the revision resolves to.
func (f Format) xetReadToken(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, rev := rq.Params.Get(paramModel), rq.Params.Get(paramRev)
	if err := authorize(ctx, rq, id, "", InfoPath(id), rules.KindDocument); err != nil {
		return err
	}
	var commit string
	if isLocal(rq) {
		_, lc, err := localCommitOf(ctx, rq, id, rev)
		if err != nil {
			return err
		}
		if err := formats.Undelivered(rq, id, lc.Commit, rules.KindDocument); err != nil {
			return err
		}
		commit = lc.Commit
	} else {
		if err := storedName(ctx, rq, id, rev, rules.KindDocument); err != nil {
			return err
		}
		c, err := commitOf(ctx, rq, id, rev)
		if err != nil {
			return err
		}
		commit = c
	}
	tok, exp, err := rq.Host.XetTokens().Issue(rq, id, false)
	if err != nil {
		return err
	}
	return writeXetToken(rq, w, xetTokenAnswer{AccessToken: tok, Exp: exp.Unix(), CasURL: casURL(rq, id, commit)})
}

// xetNoV2 is GET {casUrl}/v2/reconstructions/{id} (R-HF-034): 501 once the caller may read the model, on which hf_xet asks v1.
func (f Format) xetNoV2(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	id := rq.Params.Get(paramModel)
	if err := authorize(ctx, rq, id, "", InfoPath(id), rules.KindDocument); err != nil {
		return err
	}
	return errs.E(errs.NotImplemented, errs.CodeNotImplemented, "Quader answers reconstructions by v1.")
}

// xetFile is the file a Xet read names: a file of a commit of the model, found by its SHA-256 in the commit's listing.
type xetFile struct {
	id, commit string
	entry      Entry
	listing    *Listing
	// stored is the file's path in the repository, models/{id}/{commit}/{path}.
	stored string
}

// xetFileOf finds the file of a Xet read (R-HF-034): read on the model and the delivery rules of the commit, the commit's listing, the
// file whose SHA-256 the path names, and read on that file. A file the caller may not read answers as a file the commit lacks
// (R-AUTHZ-016); a remote's file above the repository's limit is refused as its HEAD is (R-HF-011).
func xetFileOf(ctx context.Context, rq *formats.Request) (xetFile, error) {
	id, commit, sum := rq.Params.Get(paramModel), rq.Params.Get(paramRev), rq.Params.Get(paramXetHash)
	if err := authorize(ctx, rq, id, commit, InfoPath(id), rules.KindDocument); err != nil {
		return xetFile{}, err
	}
	var (
		l   *Listing
		err error
	)
	if isLocal(rq) {
		l, err = localListingOf(ctx, rq, id, commit)
	} else {
		l, err = readListing(ctx, rq.Host, rq, id, commit)
	}
	if err != nil {
		return xetFile{}, err
	}
	e, ok := entryBySHA256(l, sum)
	if !ok {
		return xetFile{}, noXetFile(commit, sum)
	}
	x := xetFile{id: id, commit: commit, entry: e, listing: l, stored: FilePath(id, commit, e.Path)}
	if err := authorize(ctx, rq, id, commit, x.stored, rules.KindArtifact); err != nil {
		if errs.KindOf(err) == errs.NotFound {
			return xetFile{}, noXetFile(commit, sum)
		}
		return xetFile{}, err
	}
	if !isLocal(rq) {
		if err := withinLimit(rq, e); err != nil {
			return xetFile{}, err
		}
	}
	return x, nil
}

// entryBySHA256 is the LFS file of a listing whose SHA-256 is sum.
func entryBySHA256(l *Listing, sum string) (Entry, bool) {
	for _, e := range l.Entries {
		if hasSHA256(e, sum) {
			return e, true
		}
	}
	return Entry{}, false
}

// hasSHA256 reports whether e is an LFS file whose SHA-256 is sum.
func hasSHA256(e Entry, sum string) bool { return e.IsFile() && e.LFS != nil && e.LFS.OID == sum }

// checkXetItem asks the checks of a download of the stored item of a Xet read, whose hash names the bytes and not which of the commit's
// files of them its client wants. The malware gate reads a verdict in two ways, for a pickle's name and for any other, and never more mildly
// for a pickle's; every other check decides by the bytes, the version or the package, which those files share. So two names are asked at the
// most, whatever number the listing gives the bytes: a pickle's name of it where the file's own is none, and the file's own. The pickle's is
// asked first and the item read again after it: the verdict its check waited for decides the second, which waits for none again.
func checkXetItem(ctx context.Context, rq *formats.Request, x xetFile, it formats.Item) error {
	if e, ok := pickleOfSameBytes(x); ok {
		named := it
		named.Ref.Path = FilePath(x.id, x.commit, e.Path)
		if err := rq.Host.Items().Check(ctx, rq, named); err != nil {
			return err
		}
		again, found, err := storedXetItem(ctx, rq, x)
		if err != nil {
			return err
		}
		if found && bytes.Equal(again.Digests.SHA256, it.Digests.SHA256) {
			it = again
		}
	}
	return rq.Host.Items().Check(ctx, rq, it)
}

// pickleOfSameBytes is the first file of the commit's listing that has the bytes of a Xet read's file and a pickle's name; ok is false where
// there is none, and where the file's own name is one.
func pickleOfSameBytes(x xetFile) (Entry, bool) {
	if picklename.Matches(x.entry.Path) {
		return Entry{}, false
	}
	for _, e := range x.listing.Entries {
		if hasSHA256(e, x.entry.LFS.OID) && picklename.Matches(e.Path) {
			return e, true
		}
	}
	return Entry{}, false
}

// noXetFile is the 404 of a SHA-256 the commit names no file by.
func noXetFile(commit, sum string) error {
	return errs.NotFoundBecause("the commit "+commit+" has no file of the SHA-256 "+sum, errs.WithHeader(headerErrorCode, codeEntryNotFound))
}

// The v1 answer of a reconstruction, as xet-core 1.8.2's QueryReconstructionResponse reads it (R-HF-034): a term per xorb the range
// touches, its chunk range with end exclusive, and per xorb hash one fetch entry whose url_range ends inclusive.
type reconstruction struct {
	OffsetIntoFirstRange int64                  `json:"offset_into_first_range"`
	Terms                []reconTerm            `json:"terms"`
	FetchInfo            map[string][]fetchInfo `json:"fetch_info"`
}

type reconTerm struct {
	Hash           string     `json:"hash"`
	UnpackedLength int64      `json:"unpacked_length"`
	Range          chunkRange `json:"range"`
}

type chunkRange struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

type fetchInfo struct {
	Range    chunkRange `json:"range"`
	URL      string     `json:"url"`
	URLRange chunkRange `json:"url_range"`
}

// xetReconstruction is GET {casUrl}/v1/reconstructions/{sha256} (R-HF-034): the v1 answer for the whole file or for the one range of
// its Range header, each xorb's url a link of the xorb route with a download grant of the Quader token the Xet token narrows. A range
// that starts at the file's first byte counts one download of the stored file (Q-HF-101). What refuses the answer is asked before any of
// it is built (Q-HF-730).
func (f Format) xetReconstruction(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	x, err := xetFileOf(ctx, rq)
	if err != nil {
		return err
	}
	size := x.entry.FileSize()
	first, last, err := fileRange(rq.Header.Get("Range"), size)
	if err != nil {
		return err
	}
	xorbs, err := reconstructedXorbs(first, last)
	if err != nil {
		return err
	}
	it, stored, err := storedXetItem(ctx, rq, x)
	if err != nil {
		return err
	}
	if !stored && passesThrough(rq) {
		return errXetPassThrough()
	}
	release, err := workmem.Charge(ctx, xorbs*reconXorbBytes)
	if err != nil {
		return err
	}
	defer release()
	ans := reconstruct(size, x.entry.LFS.OID, first, last)
	base := casURL(rq, x.id, x.commit) + "/"
	for _, infos := range ans.FetchInfo {
		for i := range infos {
			link, err := rq.Host.DownloadGrants().URL(rq, base+infos[i].URL)
			if err != nil {
				return err
			}
			infos[i].URL = link
		}
	}
	if !stored && !isLocal(rq) {
		// The xorbs read the stored file: its download starts with the reconstruction, not with the first xorb (Q-HF-99), whatever
		// downloadOnProbe says, since the reconstruction downloads the file and is no probe (Q-HF-123).
		rq.Host.Remote().Probed(ctx, rq, xetDownload(x))
	}
	body, err := json.Marshal(ans)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a reconstruction does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, _ = w.Write(body)
	if first == 0 && stored {
		rq.Host.Items().RecordDownload(ctx, rq, it)
	}
	return nil
}

// reconstructedXorbs is the number of xorbs that bytes first to last of a file touch; more than maxReconXorbs are 413 (Q-HF-730): not
// 416, which a client may read as the end of the file, and not the upstream's failure, since the bound is Quader's.
func reconstructedXorbs(first, last int64) (int64, error) {
	const xorbBytes = xet.SynthXorbChunks * xet.SynthChunkBytes
	n := last/xorbBytes - first/xorbBytes + 1
	if n > maxReconXorbs {
		return 0, errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf(
			"The reconstruction names %d blocks of the file, and Quader answers at most %d at once: ask for a range of at most %d bytes of the file.",
			n, maxReconXorbs, int64(maxReconXorbs-1)*xorbBytes))
	}
	return n, nil
}

// reconstruct is the v1 answer for bytes first to last of a file of size bytes whose SHA-256 is sum (R-HF-034), the links named by
// xorbLink. It is arithmetic alone: chunk g of the file holds bytes 65,536·g up to 65,536·(g+1), the last one shorter, and xorb n holds
// chunks 1,000·n to 1,000·n + 999.
func reconstruct(size int64, sum string, first, last int64) reconstruction {
	ans := reconstruction{Terms: []reconTerm{}, FetchInfo: map[string][]fetchInfo{}}
	if size == 0 {
		return ans
	}
	ga, gb := first/xet.SynthChunkBytes, last/xet.SynthChunkBytes
	ans.OffsetIntoFirstRange = first - ga*xet.SynthChunkBytes
	for n := ga / xet.SynthXorbChunks; n <= gb/xet.SynthXorbChunks; n++ {
		base := n * xet.SynthXorbChunks
		ks, ke := max(ga, base)-base, min(gb, base+xet.SynthXorbChunks-1)-base+1
		start, end := (base+ks)*xet.SynthChunkBytes, min(size, (base+ke)*xet.SynthChunkBytes)
		lastLen := end - (base+ke-1)*xet.SynthChunkBytes
		hash := xorbHash(sum, n)
		r := chunkRange{Start: ks, End: ke}
		ans.Terms = append(ans.Terms, reconTerm{Hash: hash, UnpackedLength: end - start, Range: r})
		ans.FetchInfo[hash] = append(ans.FetchInfo[hash], fetchInfo{
			Range: r, URL: xorbLinkPath(sum, n),
			URLRange: chunkRange{Start: ks * xet.SynthChunkSpan, End: (ke-1)*xet.SynthChunkSpan + xet.ChunkHeaderSize + lastLen - 1},
		})
	}
	return ans
}

// xorbLinkPath is the path of xorb n of a file below the casUrl, xorbs/{sha256}/{n}; the handler makes it absolute.
func xorbLinkPath(sum string, n int64) string {
	return xetXorbs + "/" + sum + "/" + strconv.FormatInt(n, 10)
}

// xorbHash is the hash of xorb n of the file whose SHA-256 is sum (Q-HF-67): the hexadecimal SHA-256 of "quader xet xorb v1", the
// file's SHA-256 (32 bytes) and n (8 bytes, big-endian). hf_xet keys its terms and its chunk cache by it and checks none of it.
func xorbHash(sum string, n int64) string {
	h := sha256.New()
	h.Write([]byte(xetXorbDomain))
	if d, err := hex.DecodeString(sum); err == nil {
		h.Write(d)
	}
	h.Write(binary.BigEndian.AppendUint64(nil, uint64(n))) //nolint:gosec // G115: n is a xorb's number, never negative
	return hex.EncodeToString(h.Sum(nil))
}

// fileRange reads the Range header of a reconstruction against a file of size bytes (R-HF-034): none is the whole file; one range
// bytes=a-b, bytes=a- or bytes=-n; anything else, and a first byte at or past the end, answers 416 with the file's size.
func fileRange(header string, size int64) (first, last int64, err error) {
	if header == "" {
		return 0, max(size-1, 0), nil
	}
	first, last, ok := xet.OneRange(header, size)
	if !ok {
		return 0, 0, errs.E(errs.RangeNotSatisfiable, errs.CodeRangeNotSatisfiable, "The range is not one range within the file.",
			errs.WithHeader("Content-Range", "bytes */"+strconv.FormatInt(size, 10)))
	}
	return first, last, nil
}

// storedXetItem is the stored item of a Xet read's file: a local repository's item, a remote's cached file; found false for a remote's
// file that is not stored yet.
func storedXetItem(ctx context.Context, rq *formats.Request, x xetFile) (formats.Item, bool, error) {
	if isLocal(rq) {
		it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: x.stored})
		return it, found && !it.Folder, err
	}
	return rq.Host.Remote().Cached(ctx, rq, formats.Path{Path: x.stored})
}

// passesThrough reports whether the repository of rq is a remote that passes files through (remote.cache.storeArtifacts false,
// R-REPO-044): it stores no file, so a Xet read has no copy to read and starts no download (Q-HF-134).
func passesThrough(rq *formats.Request) bool {
	if rq.Repo == nil {
		return false
	}
	s, ok := rq.Repo.Remote()
	return ok && !s.Cache.StoreArtifacts
}

// errXetPassThrough is a Xet read of a file a remote that passes files through does not store (Q-HF-134): the file is served over HTTP
// only, which the file's HEAD says by naming no Xet signal.
func errXetPassThrough() error {
	return errs.E(errs.Unprocessable, errs.CodeNotApplicable,
		"The repository passes files through and keeps no copy to read through Xet; download the file over HTTP.")
}

// xetDownload is what a reconstruction and a link of a remote's file not stored tell the host: the background download of the file,
// which downloadOnProbe does not hold back (Q-HF-123).
func xetDownload(x xetFile) formats.Probe {
	return formats.Probe{Name: x.id, Version: x.commit, Files: []formats.Path{{Path: x.stored}}, Download: true}
}

// xetXorb is GET {casUrl}/xorbs/{sha256}/{n} (R-HF-034): the bytes of the synthesized xorb n of the file, the one range of the Range
// header with 206, or the whole xorb with 200. The headers between its chunks are written here, the chunks' bytes read by one range from
// the stored file after the checks of a download (Items.Check). A remote's file that is not stored yet starts its background download
// (R-REPO-065) and answers 503 with Retry-After: 30 until it is (Q-HF-99). A Bastion's forward that asks for the source
// (formats.Request.SourceMaxBytes) gets the stored file itself when it is within the ask.
func (f Format) xetXorb(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	x, err := xetFileOf(ctx, rq)
	if err != nil {
		return err
	}
	size := x.entry.FileSize()
	n, err := strconv.ParseInt(rq.Params.Get(paramXetChunk), 10, 64)
	if err != nil || n < 0 || n >= xet.SynthXorbCount(size) {
		return noXetFile(x.commit, x.entry.LFS.OID)
	}
	_, _, xorbBytes := xet.SynthXorbSpan(size, n)
	first, last, partial := int64(0), xorbBytes-1, false
	if h := rq.Header.Get("Range"); h != "" {
		var ok bool
		if first, last, ok = xet.OneRange(h, xorbBytes); !ok {
			return errs.E(errs.RangeNotSatisfiable, errs.CodeRangeNotSatisfiable, "The range is not one range within the xorb.",
				errs.WithHeader("Content-Range", "bytes */"+strconv.FormatInt(xorbBytes, 10)))
		}
		partial = true
	}
	it, found, err := storedXetItem(ctx, rq, x)
	switch {
	case err != nil:
		return err
	case !found && isLocal(rq):
		return noXetFile(x.commit, x.entry.LFS.OID)
	case !found && passesThrough(rq):
		return errXetPassThrough()
	case !found:
		rq.Host.Remote().Probed(ctx, rq, xetDownload(x))
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The file is being downloaded from the upstream; ask again.", errs.WithRetryAfter(xetRetryAfter))
	case it.Size != size:
		return errs.E(errs.Internal, errs.CodeInternal, fmt.Sprintf("huggingface: the stored file has %d bytes, its listing %d", it.Size, size))
	}
	// The checks of a download, the malware gate's included, which a ranged read does not ask by itself.
	if err := checkXetItem(ctx, rq, x, it); err != nil {
		return err
	}
	if rq.SourceMaxBytes > 0 && size <= rq.SourceMaxBytes {
		// A Bastion asks for the stored file and synthesizes the xorb itself (bastion.md Q-BAS-570): the file's 200, or its 304 for
		// the copy the Bastion keeps, without counting a download, which the reconstruction counted. The caller's range is the xorb's,
		// so the source is served whole.
		src := *rq
		src.Request = rq.Clone(ctx)
		src.Header.Del("Range")
		src.Header.Del("If-Range")
		return rq.Host.Items().Serve(ctx, &src, w, it, formats.ServeStored)
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.FormatInt(last-first+1, 10))
	status := http.StatusOK
	if partial {
		status = http.StatusPartialContent
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, last, xorbBytes))
	}
	if rq.Method == http.MethodHead {
		w.WriteHeader(status)
		return nil
	}
	off, length := xet.SynthFileRange(size, n, first, last)
	body := io.NopCloser(strings.NewReader(""))
	if length > 0 {
		if body, err = rq.Host.Items().OpenRange(ctx, it, off, length); err != nil {
			return err
		}
	}
	defer body.Close()
	w.WriteHeader(status)
	if err := xet.WriteSynthXorb(w, body, size, n, first, last); err != nil {
		// The status line is out: the connection is cut (formats.ServeRoute), never a short body taken for a whole one.
		panic(http.ErrAbortHandler)
	}
	return nil
}

// matchXetRead takes api/xet/read/{id}/{commit}/<tail> (R-HF-034, Q-HF-98): the model's one or two segments, the commit, then for
// v1/reconstructions/{sha256}, for v2/reconstructions/{id} or for xorbs/{sha256}/{n} the tail of its kind. The tail is read from the end,
// so a one-segment model of a remote reads as a two-segment one does.
func matchXetRead(kind string) func(string) (formats.Params, bool) {
	return func(escaped string) (formats.Params, bool) {
		rest, ok := strings.CutPrefix(escaped, xetReadPath+"/")
		if !ok {
			return nil, false
		}
		seg := strings.Split(rest, "/")
		if len(seg) < 5 || len(seg) > 6 {
			return nil, false
		}
		tail, commit := seg[len(seg)-3:], seg[len(seg)-4]
		id, err := url.PathUnescape(strings.Join(seg[:len(seg)-4], "/"))
		if err != nil || !ValidID(id) || !IsCommit(commit) {
			return nil, false
		}
		p := formats.Params{paramModel: id, paramRev: commit}
		switch {
		case kind == xetRecon && tail[0] == "v1" && tail[1] == "reconstructions" && hexOf(tail[2], 64):
			p[paramXetHash] = tail[2]
		case kind == xetReconV2 && tail[0] == "v2" && tail[1] == "reconstructions" && tail[2] != "":
		case kind == xetXorbs && tail[0] == xetXorbs && hexOf(tail[1], 64) && decimal(tail[2]):
			p[paramXetHash], p[paramXetChunk] = tail[1], tail[2]
		default:
			return nil, false
		}
		return p, true
	}
}
