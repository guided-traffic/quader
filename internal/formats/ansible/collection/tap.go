package collection

import "github.com/guided-traffic/quader/internal/formats/untrusted"

// Tap lets a caller see the bytes of chosen members while the archive streams through its digest (R-ANS-034): the documentation
// generator reads the plugin sources, the README and the Markdown files of docs/ this way, in the one pass the reader makes (Q-ANS-30).
// The tap never changes what the reader accepts or refuses.
type Tap interface {
	// Wants reports whether the member with the cleaned archive name path, whose header declares size bytes, is wanted, and how many of
	// its first bytes at most; the rest of the member is streamed through the digest and dropped. The tap may count what it is to keep
	// against a budget of its own before a byte is read.
	Wants(path string, size int64) (maxBytes int64, ok bool)
	// Take receives the first bytes of a wanted member once the member has been read to its end. The slice is the tap's to keep.
	Take(path string, body []byte)
}

// Option changes how [ReadArchive] reads.
type Option func(*options)

type options struct{ tap Tap }

// WithTap gives the reader a [Tap]. A nil tap is the reader without one.
func WithTap(t Tap) Option { return func(o *options) { o.tap = t } }

// capWriter keeps the first max bytes written to it and discards the rest. It never fails, so the digest beside it is always complete. Its
// buffer is sized once from the header's size, so what the tap keeps is what it was promised and no more.
type capWriter struct {
	buf []byte
	max int64
}

func newCapWriter(n, size int64) *capWriter {
	return &capWriter{buf: make([]byte, 0, min(n, max(size, 0))), max: n}
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.max - int64(len(w.buf)); room > 0 {
		w.buf = append(w.buf, p[:min(int64(len(p)), room)]...)
	}
	return len(p), nil
}

// TapBytes is what a tap may keep of an archive read under lim: the bytes the bounds let one read hold in memory (R-ARCH-028), less what
// the reader holds itself at most (MANIFEST.json, FILES.json and meta/runtime.yml at their bounds). The reader and its tap together then
// stay within the one bound of an ingest.
func TapBytes(lim untrusted.Limits) int64 {
	return max(lim.UncompressedBytes-MaxManifestBytes-MaxFilesBytes-MaxRuntimeBytes, 0)
}
