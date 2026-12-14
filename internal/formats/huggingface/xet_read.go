package huggingface

import (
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
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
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

// The geometry of a synthesized xorb (Q-HF-67): within hf_xet's 128 KiB a chunk and 64 MiB a xorb.
const (
	xetChunkBytes = 65536
	xetXorbChunks = 1000
	// xetChunkSpan is a full chunk in a xorb, its header included.
	xetChunkSpan = xetChunkBytes + xet.ChunkHeaderSize
	// xetXorbDomain begins the input of a xorb's hash.
	xetXorbDomain = "quader xet xorb v1"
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

// writeXetSignals adds Quader's two Xet signals to the HEAD of a file larger than the threshold (R-HF-033): its SHA-256 as X-Xet-Hash and
// the token route of its commit as Link rel="xet-auth". A file at or below the threshold gets neither (R-HF-008), and so does a file in
// git, which names no SHA-256 (Q-HF-97).
func (f Format) writeXetSignals(rq *formats.Request, w http.ResponseWriter, id, commit string, e Entry) {
	if e.LFS == nil || e.FileSize() <= f.xetThreshold(rq.Host) {
		return
	}
	h := w.Header()
	h.Set(headerXetHash, e.LFS.OID)
	h.Set("Link", "<"+repoURL(rq)+escapePath(apiModels+"/"+id+"/"+opXetReadToken+"/"+commit)+`>; rel="xet-auth"`)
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
	if err := authorize(ctx, rq, id, "", ModelInfoPath(id), rules.KindDocument); err != nil {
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
	ans := xetTokenAnswer{AccessToken: tok, Exp: exp.Unix(), CasURL: casURL(rq, id, commit)}
	body, err := json.Marshal(ans) //nolint:gosec // G117: the answer of a token route is the token (R-HF-029)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a token answer does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set(headerXetCAS, ans.CasURL)
	h.Set(headerXetToken, tok)
	h.Set(headerXetExp, strconv.FormatInt(ans.Exp, 10))
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}

// xetNoV2 is GET {casUrl}/v2/reconstructions/{id} (R-HF-034): 501 once the caller may read the model, on which hf_xet asks v1.
func (f Format) xetNoV2(ctx context.Context, rq *formats.Request, _ http.ResponseWriter) error {
	id := rq.Params.Get(paramModel)
	if err := authorize(ctx, rq, id, "", ModelInfoPath(id), rules.KindDocument); err != nil {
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
	if err := authorize(ctx, rq, id, commit, ModelInfoPath(id), rules.KindDocument); err != nil {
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
		if e.IsFile() && e.LFS != nil && e.LFS.OID == sum {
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
// that starts at the file's first byte counts one download of the stored file (Q-HF-101).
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
	it, stored, err := storedXetItem(ctx, rq, x)
	if err != nil {
		return err
	}
	if !stored && !isLocal(rq) {
		// The xorbs read the stored file: its download starts with the reconstruction, not with the first xorb (Q-HF-99).
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: x.id, Version: x.commit, Files: []formats.Path{{Path: x.stored}}})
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

// reconstruct is the v1 answer for bytes first to last of a file of size bytes whose SHA-256 is sum (R-HF-034), the links named by
// xorbLink. It is arithmetic alone: chunk g of the file holds bytes 65,536·g up to 65,536·(g+1), the last one shorter, and xorb n holds
// chunks 1,000·n to 1,000·n + 999.
func reconstruct(size int64, sum string, first, last int64) reconstruction {
	ans := reconstruction{Terms: []reconTerm{}, FetchInfo: map[string][]fetchInfo{}}
	if size == 0 {
		return ans
	}
	ga, gb := first/xetChunkBytes, last/xetChunkBytes
	ans.OffsetIntoFirstRange = first - ga*xetChunkBytes
	for n := ga / xetXorbChunks; n <= gb/xetXorbChunks; n++ {
		base := n * xetXorbChunks
		ks, ke := max(ga, base)-base, min(gb, base+xetXorbChunks-1)-base+1
		start, end := (base+ks)*xetChunkBytes, min(size, (base+ke)*xetChunkBytes)
		lastLen := end - (base+ke-1)*xetChunkBytes
		hash := xorbHash(sum, n)
		r := chunkRange{Start: ks, End: ke}
		ans.Terms = append(ans.Terms, reconTerm{Hash: hash, UnpackedLength: end - start, Range: r})
		ans.FetchInfo[hash] = append(ans.FetchInfo[hash], fetchInfo{
			Range: r, URL: xorbLinkPath(sum, n),
			URLRange: chunkRange{Start: ks * xetChunkSpan, End: (ke-1)*xetChunkSpan + xet.ChunkHeaderSize + lastLen - 1},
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

// xorbCount is how many xorbs a file of size bytes has.
func xorbCount(size int64) int64 {
	chunks := (size + xetChunkBytes - 1) / xetChunkBytes
	return (chunks + xetXorbChunks - 1) / xetXorbChunks
}

// xorbSpan is where xorb n of a file of size bytes lies in the file (offset, length) and how long it is with its chunks' headers.
func xorbSpan(size, n int64) (offset, length, xorbBytes int64) {
	offset = n * xetXorbChunks * xetChunkBytes
	length = min(size-offset, xetXorbChunks*xetChunkBytes)
	chunks := (length + xetChunkBytes - 1) / xetChunkBytes
	return offset, length, length + chunks*xet.ChunkHeaderSize
}

// fileRange reads the Range header of a reconstruction against a file of size bytes (R-HF-034): none is the whole file; one range
// bytes=a-b, bytes=a- or bytes=-n; anything else, and a first byte at or past the end, answers 416 with the file's size.
func fileRange(header string, size int64) (first, last int64, err error) {
	if header == "" {
		return 0, max(size-1, 0), nil
	}
	first, last, ok := oneRange(header, size)
	if !ok {
		return 0, 0, errs.E(errs.RangeNotSatisfiable, errs.CodeRangeNotSatisfiable, "The range is not one range within the file.",
			errs.WithHeader("Content-Range", "bytes */"+strconv.FormatInt(size, 10)))
	}
	return first, last, nil
}

// oneRange reads one byte range of RFC 9110 section 14.1.2 against a body of size bytes, its last byte cut at the end.
func oneRange(header string, size int64) (first, last int64, ok bool) {
	spec, found := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !found || strings.Contains(spec, ",") || size <= 0 {
		return 0, 0, false
	}
	a, b, found := strings.Cut(strings.TrimSpace(spec), "-")
	if !found {
		return 0, 0, false
	}
	if a == "" {
		n, err := strconv.ParseInt(b, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		return max(size-n, 0), size - 1, true
	}
	first, err := strconv.ParseInt(a, 10, 64)
	if err != nil || first < 0 || first >= size {
		return 0, 0, false
	}
	last = size - 1
	if b != "" {
		l, err := strconv.ParseInt(b, 10, 64)
		if err != nil || l < first {
			return 0, 0, false
		}
		last = min(l, size-1)
	}
	return first, last, true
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

// xetXorb is GET {casUrl}/xorbs/{sha256}/{n} (R-HF-034): the bytes of the synthesized xorb n of the file, the one range of the Range
// header with 206, or the whole xorb with 200. The headers between its chunks are written here, the chunks' bytes read by one range from
// the stored file after the checks of a download (Items.Check). A remote's file that is not stored yet starts its background download
// (R-REPO-065) and answers 503 with Retry-After: 30 until it is (Q-HF-99).
func (f Format) xetXorb(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	x, err := xetFileOf(ctx, rq)
	if err != nil {
		return err
	}
	size := x.entry.FileSize()
	n, err := strconv.ParseInt(rq.Params.Get(paramXetChunk), 10, 64)
	if err != nil || n < 0 || n >= xorbCount(size) {
		return noXetFile(x.commit, x.entry.LFS.OID)
	}
	_, _, xorbBytes := xorbSpan(size, n)
	first, last, partial := int64(0), xorbBytes-1, false
	if h := rq.Header.Get("Range"); h != "" {
		var ok bool
		if first, last, ok = oneRange(h, xorbBytes); !ok {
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
	case !found:
		rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name: x.id, Version: x.commit, Files: []formats.Path{{Path: x.stored}}})
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "The file is being downloaded from the upstream; ask again.", errs.WithRetryAfter(xetRetryAfter))
	case it.Size != size:
		return errs.E(errs.Internal, errs.CodeInternal, fmt.Sprintf("huggingface: the stored file has %d bytes, its listing %d", it.Size, size))
	}
	if err := rq.Host.Items().Check(ctx, rq, it); err != nil {
		return err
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
	off, length := xorbFileRange(size, n, first, last)
	body := io.NopCloser(strings.NewReader(""))
	if length > 0 {
		if body, err = rq.Host.Items().OpenRange(ctx, it, off, length); err != nil {
			return err
		}
	}
	defer body.Close()
	w.WriteHeader(status)
	if err := writeXorb(w, body, size, n, first, last); err != nil {
		// The status line is out: the connection is cut (formats.ServeRoute), never a short body taken for a whole one.
		panic(http.ErrAbortHandler)
	}
	return nil
}

// xorbFileRange is the one range of the file whose bytes stand within bytes first to last of xorb n: from the first chunk byte at or
// after first to the last at or before last. length 0 when the range holds headers alone.
func xorbFileRange(size, n, first, last int64) (offset, length int64) {
	base, _, _ := xorbSpan(size, n)
	from, to := int64(-1), int64(-1)
	for k := first / xetChunkSpan; k <= last/xetChunkSpan; k++ {
		ds := k*xetChunkSpan + xet.ChunkHeaderSize
		l := chunkLen(size, n, k)
		a, b := max(first, ds), min(last, ds+l-1)
		if a > b {
			continue
		}
		if from < 0 {
			from = base + k*xetChunkBytes + (a - ds)
		}
		to = base + k*xetChunkBytes + (b - ds)
	}
	if from < 0 {
		return 0, 0
	}
	return from, to - from + 1
}

// chunkLen is the length of chunk k of xorb n of a file of size bytes.
func chunkLen(size, n, k int64) int64 {
	off := (n*xetXorbChunks + k) * xetChunkBytes
	return min(xetChunkBytes, size-off)
}

// writeXorb writes bytes first to last of xorb n to w: each chunk's 8-byte header of scheme 0 and its bytes, read in order from body,
// which holds the file's bytes of xorbFileRange.
func writeXorb(w io.Writer, body io.Reader, size, n, first, last int64) error {
	for k := first / xetChunkSpan; k <= last/xetChunkSpan; k++ {
		hs := k * xetChunkSpan
		l := chunkLen(size, n, k)
		head := xet.ChunkHeader{CompressedLen: uint32(l), Scheme: xet.SchemeNone, UncompressedLen: uint32(l)}.Append(nil) //nolint:gosec // G115: at most 65,536
		if a, b := max(first, hs), min(last, hs+xet.ChunkHeaderSize-1); a <= b {
			if _, err := w.Write(head[a-hs : b-hs+1]); err != nil {
				return err
			}
		}
		ds := hs + xet.ChunkHeaderSize
		if a, b := max(first, ds), min(last, ds+l-1); a <= b {
			if _, err := io.CopyN(w, body, b-a+1); err != nil {
				return err
			}
		}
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
