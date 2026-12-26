package edge

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/items"
)

// A file a remote repository is still receiving is served as it arrives (repositories-and-proxy.md R-REPO-026): with the rules a stored
// file is served by, on the facts that are known before its last byte.

// ArrivingFile are those facts.
type ArrivingFile struct {
	// Path names the file for Content-Disposition.
	Path string
	// MediaType is the upstream's, "" for none.
	MediaType string
	// Size is the length the upstream announced.
	Size int64
	// SHA256 is the digest the file is held to before its last bytes leave, nil when none is known: the ETag.
	SHA256 []byte
}

// ArrivingAsk is what a request asks of a file that is not stored yet, as far as its headers alone tell.
type ArrivingAsk struct {
	// Tagged says that a header names an entity tag: only a file whose SHA-256 is known answers it.
	Tagged bool
	// Suffix is n of a request for the last n bytes (`bytes=-n`), 0 for any other.
	Suffix int64
}

// AsksArriving reads what r asks. ok is false for a request that only the stored file answers: HEAD, several ranges, and a condition on
// the modification time, which a file has once it is stored.
func AsksArriving(r *http.Request) (ask ArrivingAsk, ok bool) {
	h := r.Header
	if r.Method != http.MethodGet || h.Get("If-Modified-Since") != "" || h.Get("If-Unmodified-Since") != "" {
		return ask, false
	}
	ifRange := strings.TrimSpace(h.Get("If-Range"))
	if ifRange != "" && !strings.HasPrefix(ifRange, `"`) && !strings.HasPrefix(ifRange, "W/") {
		return ask, false // a date
	}
	spec := h.Get("Range")
	if strings.Contains(spec, ",") {
		return ask, false
	}
	ask.Tagged = ifRange != "" || h.Get("If-Match") != "" || h.Get("If-None-Match") != ""
	if _, last, found := strings.Cut(spec, "=-"); found {
		ask.Suffix, _ = strconv.ParseInt(strings.TrimSpace(last), 10, 64)
	}
	return ask, true
}

// ServeArriving is [ServeItem] for a file that is still arriving: open returns a body that waits for its bytes, and fails before its first
// one when the file is refused, which the caller answers. The answer carries no Last-Modified and no Repr-Digest, which the stored file
// has, and the ETag only of a known SHA-256. o.Link and o.Handover do not apply: there is no object yet.
func ServeArriving(w http.ResponseWriter, r *http.Request, f ArrivingFile, open func(*items.Range) (io.ReadCloser, error), o ServeOptions) error {
	hd := http.Header{}
	hd.Set("Accept-Ranges", "bytes")
	hd.Set("Cache-Control", CacheControl(r))
	it := items.Item{MediaType: f.MediaType}
	hd.Set("Content-Type", it.MediaTypeOrDefault())
	var etag string
	if len(f.SHA256) == len(it.Digest) {
		copy(it.Digest[:], f.SHA256)
		etag = it.ETag()
		hd.Set("ETag", etag)
	}
	o.Link, o.Handover = nil, nil
	return serveFile(w, r, file{path: f.Path, size: f.Size, etag: etag, header: hd, arriving: true}, open, o)
}
