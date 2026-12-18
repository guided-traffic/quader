package composer

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// stampBook dates the documents a replica renders (Q-COMPOSER-4): a document is dated when its bytes are made, to the second, and at
// least a second after the date it gave the previous different bytes of the same document; the same bytes made again keep their date.
// Composer revalidates by If-Modified-Since alone, in whole seconds, so every change this replica serves is newer for it. Another replica
// dates by its own clock (H-4218). The book holds a digest and a date per document, nothing else.
type stampBook struct {
	mu sync.Mutex
	at map[string]stamp
}

type stamp struct {
	sum [32]byte
	at  time.Time
}

// maxStamps bounds the book: past it the book starts afresh, and a document is dated by the clock alone once.
const maxStamps = 1 << 14

// date is the Last-Modified of the bytes whose SHA-256 is sum, made now for the document key.
func (b *stampBook) date(key string, sum [32]byte, now time.Time) time.Time {
	now = now.UTC().Truncate(time.Second)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.at == nil || len(b.at) >= maxStamps {
		b.at = map[string]stamp{}
	}
	last, ok := b.at[key]
	switch {
	case ok && last.sum == sum:
		return last.at
	case ok && !now.After(last.at):
		now = last.at.Add(time.Second)
	}
	b.at[key] = stamp{sum: sum, at: now}
	return now
}

// notModified decides a conditional request of a document with the validator etag and the date modified (R-COMPOSER-005, RFC 9110
// section 13.2.2): If-None-Match first, which a Bastion sends, by the weak comparison; without it If-Modified-Since, which Composer
// sends, at or after the date.
func notModified(r *http.Request, etag string, modified time.Time) bool {
	if inm := r.Header.Get("If-None-Match"); inm != "" {
		return etagListed(inm, etag)
	}
	ims := r.Header.Get("If-Modified-Since")
	if ims == "" {
		return false
	}
	t, err := http.ParseTime(ims)
	return err == nil && !modified.After(t)
}

// etagListed reports whether an If-None-Match value names etag, with the weak comparison of RFC 9110 section 13.1.2, or is "*".
func etagListed(header, etag string) bool {
	want := strings.TrimPrefix(etag, "W/")
	for _, c := range strings.Split(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == want {
			return true
		}
	}
	return false
}

// acceptsGzip reports whether an Accept-Encoding header takes gzip: the coding or its alias listed with a quality above zero. A wildcard
// is not read as consent: a client that takes anything reads the identity coding too.
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(part, ";")
		coding = strings.ToLower(strings.TrimSpace(coding))
		if coding != "gzip" && coding != "x-gzip" {
			continue
		}
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = f
				}
			}
		}
		if q > 0 {
			return true
		}
	}
	return false
}
