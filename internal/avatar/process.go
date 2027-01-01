// Package avatar is the picture of a user, a project or a repository (R-API-055): the processing of an uploaded image, the cut of the
// icon, and the store that keeps the result.
//
// The image is untrusted input. Process never stores or serves a byte of it: it decides the format by the content, bounds the
// dimensions before it decodes, decodes with the Go decoders, turns the picture upright and encodes two PNGs from the pixels alone:
// the whole picture (the source) and the square of the cut, scaled to a fixed size (the icon). What leaves Process has no metadata,
// no appended data and no second frame, whatever the upload carried.
package avatar

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/guided-traffic/quader/internal/workmem"
)

// The bounds of R-API-055 (Q-API-208). They are constants of the product: an operator cannot widen the input of an image
// decoder by configuration.
const (
	// MaxUpload is the largest request body Process takes, in bytes.
	MaxUpload = 1 << 20
	// OutputSide is the side of the stored square, in pixels. The UI shows the avatar at 32 px and at 96 px; 256 px keeps
	// it sharp on a display of twice the density.
	OutputSide = 256
	// MinSide is the shortest side an upload may have, in pixels.
	MinSide = 32
	// MaxPixels is the largest area an upload may declare, in pixels (1024 x 1024); the browser reduces a larger picture first.
	MaxPixels = 1 << 20
	// MaxDecodeBytes is the most memory one picture may need, estimated from the header (decodeCost): the decode, the upright copy, the
	// scaler and the two PNGs. Every picture of MaxPixels passes but a progressive JPEG of four components, and a progressive strip a few
	// pixels wide whose blocks the decoder pads fourfold.
	MaxDecodeBytes = 40 << 20
	// MaxConcurrent is the number of images one replica decodes at a time: it bounds the CPU the decoding takes. The memory of
	// each decode is charged to the replica's memory guard (architecture.md Q-ARCH-1080).
	MaxConcurrent = 2
	// MaxScans is the most scans (SOS segments) a JPEG may have. The decoder walks every block of the image once per
	// scan, so the number of scans multiplies the time; encoders write about ten for a progressive image.
	MaxScans = 64
	// MaxBlockVisits is the most work the scans of a JPEG may add up to, in visits of an 8 x 8 block: a scan visits every block of every
	// component it carries once, and an AC refinement scan counts twice (Q-UI-174). The number of scans alone does not bound the time:
	// with the same 64 scans, an image whose scans carry four components costs four times what a grey one does, and a scan of
	// end-of-block runs is a few bytes. It is 48 scans of a full component of MaxPixels.
	MaxBlockVisits = 3 << 18
	// DecodeTimeout is how long one decode may take; the decoders read their input as they go, through reads of at most
	// readChunk bytes, so a decode that exceeds it stops at its first read after the runtime has ended the context, which a replica
	// without CPU to spare does some milliseconds late. What the decoder does after its last read (the reconstruction of a JPEG) is
	// not stopped (H-640).
	DecodeTimeout = 5 * time.Second
	// BusyWait is how long a request waits for a decoding slot before it is told to try again.
	BusyWait = 2 * time.Second

	// MaxSource is the largest a stored source may be, in bytes: the bound of the table. The largest PNG of MaxPixels, whose deflate
	// gave up on every row, is 4 bytes a pixel and one a row (sourceCap).
	MaxSource = 5 << 20

	// ContentType is the media type of what Process returns, and of what the store serves.
	ContentType = "image/png"

	// sniffLen is the number of bytes http.DetectContentType reads.
	sniffLen = 512

	// readChunk is the most bytes one read of the decoder's input returns. The decoders fill a buffer of 4 KiB at a time, and
	// a progressive JPEG can carry a scan in a few bytes, so with larger reads all the scans of a small file run between two
	// reads and the deadline is never looked at.
	readChunk = 16
)

// The refusals of Process. The API maps each to the status and code of R-API-055.
var (
	// ErrEmpty is an upload without a body.
	ErrEmpty = errors.New("avatar: the body is empty")
	// ErrTooLarge is an upload above MaxUpload.
	ErrTooLarge = errors.New("avatar: the body is larger than the limit")
	// ErrUnsupportedType is an upload whose declared type, or whose content, is not PNG, JPEG or WebP.
	ErrUnsupportedType = errors.New("avatar: the type is not image/png, image/jpeg or image/webp")
	// ErrTypeMismatch is an upload whose content is an image of another format than its declared type.
	ErrTypeMismatch = errors.New("avatar: the content is not the declared type")
	// ErrAnimated is an upload with more than one frame.
	ErrAnimated = errors.New("avatar: animated images are not accepted")
	// ErrDimensions is an upload whose size in pixels is outside the bounds.
	ErrDimensions = errors.New("avatar: the dimensions are outside the bounds")
	// ErrCorrupt is an upload that does not decode.
	ErrCorrupt = errors.New("avatar: the image does not decode")
	// ErrComplex is an upload whose header asks for more work than an image needs: more than MaxScans scans or MaxBlockVisits visits.
	ErrComplex = errors.New("avatar: the image has too many scans")
	// ErrBusy is a replica that could not process the image now: no decoding slot became free within BusyWait, or the decode of an image
	// within every bound exceeded DecodeTimeout, which takes a replica without CPU to spare (Q-API-7100).
	ErrBusy = errors.New("avatar: the replica is too busy to decode the image")
)

// Picture is what Process makes of an upload.
type Picture struct {
	// Source is the whole picture, upright, as a PNG of Width x Height pixels.
	Source        []byte
	Width, Height int
	// Icon is the square of Cut as a PNG of OutputSide x OutputSide pixels.
	Icon []byte
	// Cut is the cut that was made, which cuts the same square out of Source again (Cut.Place).
	Cut Cut
}

// Processor turns uploads into pictures. It bounds the decoding the replica does at one time.
type Processor struct {
	slots chan struct{}
	wait  time.Duration
	// bound gives a decode its context, which ends DecodeTimeout after the decode began. It is a wall clock: a test that is not about
	// the deadline takes a bound without one, since how long a decode takes there says how busy the machine is, not what is tested.
	bound func(context.Context) (context.Context, context.CancelFunc)
}

// NewProcessor returns a Processor that decodes MaxConcurrent images at a time.
func NewProcessor() *Processor { return newProcessor(MaxConcurrent, BusyWait) }

func newProcessor(n int, wait time.Duration) *Processor {
	return &Processor{slots: make(chan struct{}, n), wait: wait, bound: func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, DecodeTimeout)
	}}
}

// format is one of the accepted formats.
type format string

const (
	formatPNG  format = "image/png"
	formatJPEG format = "image/jpeg"
	formatWebP format = "image/webp"
)

// formatOf maps a media type to an accepted format; the parameters are ignored.
func formatOf(mediaType string) (format, bool) {
	mt, _, err := mime.ParseMediaType(mediaType)
	if err != nil {
		return "", false
	}
	switch f := format(strings.ToLower(mt)); f {
	case formatPNG, formatJPEG, formatWebP:
		return f, true
	}
	return "", false
}

// Sniff is the format of the content, by its first bytes: the declared type is a claim, the bytes are the evidence.
func sniff(data []byte) (format, bool) {
	return formatOf(http.DetectContentType(data[:min(len(data), sniffLen)]))
}

// Process returns the picture made of an upload. declared is the media type the client sent. The result is a function of the decoded
// pixels, of a JPEG's orientation and of the cut, so the same image and cut always yield the same bytes. A cut outside its range is
// ErrCut.
func (p *Processor) Process(ctx context.Context, declared string, data []byte, cut Cut) (Picture, error) {
	if len(cut.Refused()) > 0 {
		return Picture{}, ErrCut
	}
	f, err := check(declared, data)
	if err != nil {
		return Picture{}, err
	}
	img, release, err := p.load(ctx, f, data)
	if err != nil {
		return Picture{}, err
	}
	defer release()
	pic := Picture{Width: img.Rect.Dx(), Height: img.Rect.Dy()}
	if pic.Source, err = encode(img, sourceCap(pic.Width, pic.Height)); err != nil {
		return Picture{}, err
	}
	pic.Icon, pic.Cut, err = icon(img, cut)
	return pic, err
}

// Recut cuts the icon anew out of a stored source: the same steps on the PNG Process made, so the same cut yields the bytes an upload
// with that cut yields.
func (p *Processor) Recut(ctx context.Context, source []byte, cut Cut) ([]byte, Cut, error) {
	if len(cut.Refused()) > 0 {
		return nil, Cut{}, ErrCut
	}
	img, release, err := p.load(ctx, formatPNG, source)
	if err != nil {
		return nil, Cut{}, err
	}
	defer release()
	return icon(img, cut)
}

// load reads the header, holds it against the bounds, takes a decoding slot, charges the estimate and returns the picture upright. The
// caller gives slot and charge back with release, after its last use of the memory the estimate names.
func (p *Processor) load(ctx context.Context, f format, data []byte) (*image.NRGBA, func(), error) {
	cfg, err := config(f, data)
	if err != nil {
		return nil, nil, err
	}
	if err := bounds(cfg); err != nil {
		return nil, nil, err
	}
	shape := jpegShape{orientation: 1}
	if f == formatJPEG {
		if shape, err = walkJPEG(data); err != nil {
			return nil, nil, err
		}
	}
	cost := decodeCost(f, cfg, shape, f == formatPNG && pngInterlaced(data))
	if cost > MaxDecodeBytes {
		return nil, nil, ErrDimensions
	}
	free, err := p.acquire(ctx)
	if err != nil {
		return nil, nil, err
	}
	// The estimate is charged to the replica's memory guard before the first pixel is allocated, and given back when the last PNG is
	// written (architecture.md Q-ARCH-1080); a charge that finds no room is the request's 503.
	uncharge, err := workmem.Charge(ctx, cost)
	if err != nil {
		free()
		return nil, nil, err
	}
	release := func() { uncharge(); free() }
	src, err := decode(ctx, f, data, p.bound)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		release()
		return nil, nil, err
	}
	return upright(src, shape.orientation), release, nil
}

// sourceCap is the size the buffer of the source's PNG is allocated with, once, so that it does not double while it grows: 4 bytes a
// pixel, a filter byte a row, and the headers of the chunks and of the deflate stream.
func sourceCap(w, h int) int { return 4*w*h + h + 64<<10 }

// encode writes the PNG of an image into a buffer of the given capacity. The level is the default one for the source and for the icon:
// at the best level the search for repetitions in a noise of a few colours costs seconds of CPU even for the icon's fixed square, and a
// photo's icon gets 2 to 6 percent smaller by it (Q-API-618).
func encode(img image.Image, capacity int) ([]byte, error) {
	out := bytes.NewBuffer(make([]byte, 0, capacity))
	if err := png.Encode(out, img); err != nil {
		return nil, fmt.Errorf("avatar: encode: %w", err)
	}
	return out.Bytes(), nil
}

// icon cuts the square out of the upright picture, scales it to OutputSide and encodes it.
func icon(img *image.NRGBA, cut Cut) ([]byte, Cut, error) {
	square, made := cut.Place(img.Rect.Dx(), img.Rect.Dy())
	dst := image.NewNRGBA(image.Rect(0, 0, OutputSide, OutputSide))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, square, draw.Src, nil)
	out, err := encode(dst, 0)
	return out, made, err
}

// check decides the format and refuses what is not an accepted still image, from the bytes alone.
func check(declared string, data []byte) (format, error) {
	if len(data) == 0 {
		return "", ErrEmpty
	}
	if len(data) > MaxUpload {
		return "", ErrTooLarge
	}
	want, ok := formatOf(declared)
	if !ok {
		return "", ErrUnsupportedType
	}
	got, ok := sniff(data)
	if !ok {
		return "", ErrUnsupportedType
	}
	if got != want {
		return "", ErrTypeMismatch
	}
	if animated(got, data) {
		return "", ErrAnimated
	}
	return got, nil
}

// config reads the size from the header, before anything is allocated for the pixels.
func config(f format, data []byte) (image.Config, error) {
	var (
		cfg image.Config
		err error
	)
	switch f {
	case formatPNG:
		cfg, err = png.DecodeConfig(bytes.NewReader(data))
	case formatJPEG:
		cfg, err = jpeg.DecodeConfig(bytes.NewReader(data))
	default:
		cfg, err = webp.DecodeConfig(bytes.NewReader(data))
	}
	if err != nil {
		return image.Config{}, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return cfg, nil
}

// bounds refuses a size outside the limits. The product is taken in 64 bits: a header can declare 2^31 x 2^31.
func bounds(cfg image.Config) error {
	if cfg.Width < MinSide || cfg.Height < MinSide || int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return ErrDimensions
	}
	return nil
}

// acquire waits for a decoding slot. A free slot is taken whatever the timer says: on a replica that got no CPU while it waited the slot
// and the timer are both ready, and select picks either.
func (p *Processor) acquire(ctx context.Context) (release func(), err error) {
	free := func() { <-p.slots }
	if p.tryAcquire() {
		return free, nil
	}
	timer := time.NewTimer(p.wait)
	defer timer.Stop()
	select {
	case p.slots <- struct{}{}:
		return free, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		if p.tryAcquire() {
			return free, nil
		}
		return nil, ErrBusy
	}
}

// tryAcquire takes a decoding slot when one is free now.
func (p *Processor) tryAcquire() bool {
	select {
	case p.slots <- struct{}{}:
		return true
	default:
		return false
	}
}

// decode runs the decoder of the format. A decoder that panics on a crafted file is an image that does not decode.
func decode(parent context.Context, f format, data []byte, bound func(context.Context) (context.Context, context.CancelFunc)) (img image.Image, err error) {
	ctx, cancel := bound(parent)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			img, err = nil, fmt.Errorf("%w: decoder panic: %v", ErrCorrupt, r)
		}
	}()
	r := &ctxReader{ctx: ctx, r: bytes.NewReader(data)}
	switch f {
	case formatPNG:
		img, err = png.Decode(r)
	case formatJPEG:
		img, err = jpeg.Decode(r)
	default:
		img, err = webp.Decode(r)
	}
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, decodeStopped(parent, cerr)
		}
		return nil, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	return img, nil
}

// decodeStopped is the error of a decode that the context ended: the request's own end (the client left) is passed on, the
// deadline of the decode is ErrBusy: what the checks before it accept needs a fraction of that time.
func decodeStopped(parent context.Context, err error) error {
	if perr := parent.Err(); perr != nil {
		return perr
	}
	return fmt.Errorf("%w: %w", ErrBusy, err)
}

// ctxReader fails a read once its context is done, so a decoder that works through the input stops at its first read after the runtime
// has ended the context. It asks the context, not the clock.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p[:min(len(p), readChunk)])
}

// animated reports whether the content holds more than one frame: an APNG (an acTL chunk before the image data) or a WebP
// with the animation flag. A JPEG has one image to the decoder.
func animated(f format, data []byte) bool {
	switch f {
	case formatPNG:
		return apngControl(data)
	case formatWebP:
		return webpAnimation(data)
	}
	return false
}

// apngControl walks the chunks of a PNG up to the first image data chunk and reports an animation control chunk.
func apngControl(data []byte) bool {
	const signature = 8
	for off := signature; off+8 <= len(data); {
		n := int(uint32(data[off])<<24 | uint32(data[off+1])<<16 | uint32(data[off+2])<<8 | uint32(data[off+3]))
		switch string(data[off+4 : off+8]) {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}
		if n < 0 || n > len(data) {
			return false
		}
		off += 8 + n + 4
	}
	return false
}

// webpAnimation reports the animation flag of the extended header, the chunk right after the RIFF header.
func webpAnimation(data []byte) bool {
	const flags = 20
	return len(data) > flags && string(data[12:16]) == "VP8X" && data[flags]&(1<<1) != 0
}

// jpegShape is what the marker walk learns of a JPEG without decoding it: the frame the decoder allocates by, the work of the scans and
// the orientation.
type jpegShape struct {
	progressive bool
	components  int
	// sampling is the sampling factors of each component, by its identifier's place in the frame header; 1 x 1 for a single component,
	// whatever its header says, as the decoder takes it.
	sampling [4]jpegComponent
	// width and height are the frame's sides, mcusX and mcusY the number of its coded units along each, whose sides are 8 pixels times the
	// largest sampling factors maxH and maxV.
	width, height, mcusX, mcusY, maxH, maxV int64
	scans                                   int
	// visits is the work of the scans, in block visits (MaxBlockVisits).
	visits int64
	// orientation is the EXIF orientation, 1 to 8.
	orientation int
}

type jpegComponent struct {
	id   byte
	h, v int64
}

// padded is the area of the frame rounded up to whole coded units: what the decoder allocates for each component.
func (sh *jpegShape) padded() int64 { return sh.mcusX * 8 * sh.maxH * sh.mcusY * 8 * sh.maxV }

// frame reads a frame header. A header the decoder refuses (too short, more than four components, a sampling factor of 0) leaves what is
// missing at its smallest value.
func (sh *jpegShape) frame(marker byte, seg []byte) {
	sh.progressive = marker == 0xC2 || marker == 0xCA
	sh.maxH, sh.maxV = 1, 1
	if len(seg) < 6 {
		return
	}
	sh.components = int(seg[5])
	sh.height, sh.width = int64(seg[1])<<8|int64(seg[2]), int64(seg[3])<<8|int64(seg[4])
	for i := range min(sh.components, len(sh.sampling)) {
		c := jpegComponent{h: 1, v: 1}
		if at := 6 + 3*i; at+1 < len(seg) {
			c.id = seg[at]
			if sh.components > 1 {
				c.h, c.v = max(int64(seg[at+1]>>4), 1), max(int64(seg[at+1]&0x0f), 1)
			}
		}
		sh.sampling[i] = c
		sh.maxH, sh.maxV = max(sh.maxH, c.h), max(sh.maxV, c.v)
	}
	sh.mcusX, sh.mcusY = ceilDiv(sh.width, 8*sh.maxH), ceilDiv(sh.height, 8*sh.maxV)
}

func ceilDiv(a, b int64) int64 { return (a + b - 1) / b }

// scan counts one scan from its header. A scan of several components visits, in every coded unit, the blocks each of them has there; a
// scan of one component at most the blocks of the frame that is not padded. The refinement of AC coefficients walks the coded
// coefficients of the band in every block and counts twice.
func (sh *jpegShape) scan(seg []byte) error {
	if sh.scans++; sh.scans > MaxScans {
		return ErrComplex
	}
	n := 1
	if len(seg) > 0 && seg[0] > 0 {
		n = int(seg[0])
	}
	visits := ceilDiv(sh.width, 8) * ceilDiv(sh.height, 8)
	if n > 1 {
		visits = 0
		for i := range n {
			perUnit := sh.maxH * sh.maxV // a component the header does not name, which the decoder refuses
			for _, c := range sh.sampling[:min(sh.components, len(sh.sampling))] {
				if 1+2*i < len(seg) && c.id == seg[1+2*i] {
					perUnit = c.h * c.v
				}
			}
			visits += perUnit * sh.mcusX * sh.mcusY
		}
	}
	if i := 1 + 2*n; i+2 < len(seg) && seg[i] > 0 && seg[i+2]>>4 != 0 {
		visits *= 2
	}
	if sh.visits += visits; sh.visits > MaxBlockVisits {
		return ErrComplex
	}
	return nil
}

// walkJPEG reads the markers of a JPEG, stepping over the entropy-coded data of every scan, and returns its shape. More than MaxScans
// scans, or more than MaxBlockVisits visits, is ErrComplex. It follows image/jpeg (decode in reader.go) from marker to marker: a byte
// that is not 0xFF where a marker is expected is skipped as the decoder skips it, so no scan behind it goes uncounted (Q-UI-2613). It
// ends where the decoder ends: at the EOI and at a segment that is cut short, which is left to the decoder to refuse. The frame is the
// first frame header's, by which the decoder allocates; the decoder refuses a second one, and here it is ErrCorrupt before a slot is
// taken, so nothing in the file lowers what an earlier marker said (Q-API-626). The orientation is that of the first Exif segment before
// the first scan.
func walkJPEG(data []byte) (jpegShape, error) {
	sh := jpegShape{orientation: 1}
	framed, exif := false, false
	for off := 2; off+2 <= len(data); {
		if data[off] != 0xFF {
			off++
			continue
		}
		m := data[off+1]
		switch {
		case m == 0xFF:
			off++
			continue
		case m == 0x00 || m == 0x01 || m >= 0xD0 && m <= 0xD8:
			off += 2
			continue
		case m == 0xD9:
			return sh, nil
		}
		if off+4 > len(data) {
			return sh, nil
		}
		n := int(data[off+2])<<8 | int(data[off+3])
		if n < 2 || off+2+n > len(data) {
			return sh, nil
		}
		seg := data[off+4 : off+2+n]
		off += 2 + n
		switch {
		case isFrameHeader(m):
			if framed {
				return sh, fmt.Errorf("%w: a second frame header", ErrCorrupt)
			}
			framed = true
			sh.frame(m, seg)
		case m == 0xE1 && !exif && sh.scans == 0 && bytes.HasPrefix(seg, []byte(exifHeader)):
			exif = true
			sh.orientation = tiffOrientation(seg[len(exifHeader):])
		case m == 0xDA:
			if err := sh.scan(seg); err != nil {
				return sh, err
			}
			off = skipEntropy(data, off)
		}
	}
	return sh, nil
}

// isFrameHeader reports a marker SOF0 to SOF15: 0xC0 to 0xCF without the Huffman tables, the reserved JPG and the arithmetic conditioning.
func isFrameHeader(m byte) bool { return m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC }

// skipEntropy returns the offset of the first marker after the entropy-coded data that starts at off: a 0xFF followed by
// neither 0x00 (a stuffed byte) nor a restart marker.
func skipEntropy(data []byte, off int) int {
	for off < len(data) {
		i := bytes.IndexByte(data[off:], 0xFF)
		if i < 0 || off+i+1 >= len(data) {
			return len(data)
		}
		off += i
		if n := data[off+1]; n == 0x00 || n >= 0xD0 && n <= 0xD7 {
			off += 2
			continue
		}
		return off
	}
	return off
}

// workBytes is the part of the estimate that does not grow with the picture: the weights of the scaler (at most 412 KiB), the icon and its
// encoder (1.7 MiB) and the encoder of the source (1.1 MiB), as measured with go1.27.5.
const workBytes = 13 << 18

// decodeCost estimates, from the header, the memory one picture needs: what the decoder allocates (decoderCost), the upright copy of 4
// bytes a pixel, the PNG of the source (sourceCap) with the rows its encoder filters, the scaler's buffer for the largest square
// (OutputSide x side x 32 bytes) and workBytes. It is a bound of everything Process allocates, not only of what is live at one time.
func decodeCost(f format, cfg image.Config, sh jpegShape, interlaced bool) int64 {
	w, h := int64(cfg.Width), int64(cfg.Height)
	return decoderCost(f, cfg, sh, interlaced) + 4*w*h + int64(sourceCap(cfg.Width, cfg.Height)) + 32*max(w, h) + OutputSide*min(w, h)*32 + workBytes
}

// decoderCost is what the decoder of the format allocates. A JPEG's decoder keeps the samples of every component for the frame padded to
// whole coded units, four bytes of coefficients beside each of them for a progressive one, and makes a second image of 4 bytes a pixel
// where the colours are converted, which is charged to every frame of three or four components. A PNG is four bytes a pixel, eight with 16
// bits per channel, and twice that when it is interlaced, because every pass is an image of its own. A WebP is taken at eight.
func decoderCost(f format, cfg image.Config, sh jpegShape, interlaced bool) int64 {
	px := int64(cfg.Width) * int64(cfg.Height)
	switch f {
	case formatPNG:
		if cfg.ColorModel == color.NRGBA64Model || cfg.ColorModel == color.RGBA64Model || cfg.ColorModel == color.Gray16Model {
			px *= 2
		}
		if interlaced {
			px *= 2
		}
		return 4 * px
	case formatJPEG:
		cost := int64(max(sh.components, 1)) * sh.padded()
		if sh.progressive {
			cost *= 5
		}
		if sh.components >= 3 {
			cost += 4 * px
		}
		return cost
	}
	return 8 * px
}

// pngInterlaced reports the interlace method of the header chunk, which config has read.
func pngInterlaced(data []byte) bool {
	const method = 8 + 8 + 12
	return len(data) > method && data[method] != 0
}
