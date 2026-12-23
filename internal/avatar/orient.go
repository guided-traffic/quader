package avatar

import (
	"encoding/binary"
	"image"
	"image/color"

	"golang.org/x/image/draw"
)

// A camera stores a photo as the sensor saw it and says in the EXIF orientation how to turn it. The stored pictures have no EXIF, and
// the numbers of a cut mean the picture a person sees, so the whole picture is turned before anything else is done with it.

// exifHeader begins the segment that holds the EXIF of a JPEG.
const exifHeader = "Exif\x00\x00"

// tiffOrientation reads tag 0x0112 from the first directory of a TIFF structure.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(t[2:]) != 42 {
		return 1
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 1
	}
	count := int(order.Uint16(t[ifd:]))
	for i := range count {
		e := ifd + 2 + 12*i
		if e+12 > len(t) {
			return 1
		}
		const tagOrientation, typeShort = 0x0112, 3
		if order.Uint16(t[e:]) != tagOrientation {
			continue
		}
		if order.Uint16(t[e+2:]) != typeShort || order.Uint32(t[e+4:]) != 1 {
			return 1
		}
		if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}

// upright returns the picture as a person sees it: turned as the EXIF orientation o says, 8 bits a channel, its colours not multiplied by
// their transparency. A picture that is all of this already is returned as it is.
func upright(src image.Image, o int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if s, ok := src.(*image.NRGBA); ok && o <= 1 && b.Min == (image.Point{}) {
		return s
	}
	size := image.Pt(w, h)
	if o >= 5 {
		size = image.Pt(h, w)
	}
	dst := image.NewNRGBA(image.Rectangle{Max: size})
	at, right, down := turn(dst, o, w, h)
	row := make([]byte, 4*w)
	for y := range h {
		readRow(row, src, b.Min.X, b.Min.Y+y)
		d := at + y*down
		for x := 0; x < len(row); x += 4 {
			copy(dst.Pix[d:d+4], row[x:x+4])
			d += right
		}
	}
	return dst
}

// turn returns where the first pixel of a stored picture of w by h pixels lies in the turned one, and the steps in dst.Pix to its right
// neighbour and to the one below it.
func turn(dst *image.NRGBA, o, w, h int) (at, right, down int) {
	const px = 4
	line := dst.Stride
	lastX, lastY := (w-1)*px, (h-1)*line
	if o >= 5 {
		lastX, lastY = (h-1)*px, (w-1)*line
	}
	switch o {
	case 2:
		return lastX, -px, line
	case 3:
		return lastX + lastY, -px, -line
	case 4:
		return lastY, px, -line
	case 5:
		return 0, line, px
	case 6:
		return lastX, line, -px
	case 7:
		return lastX + lastY, -line, -px
	case 8:
		return lastY, -line, px
	}
	return 0, px, line
}

// readRow writes the row of src that starts at x, y into dst as 4 bytes a pixel, red, green, blue and alpha, not multiplied.
func readRow(dst []byte, src image.Image, x, y int) {
	w := len(dst) / 4
	switch s := src.(type) {
	case *image.NRGBA:
		copy(dst, s.Pix[s.PixOffset(x, y):])
	case *image.NRGBA64:
		// The high byte of each channel, without the way through the multiplied form, which loses colour where the alpha is small.
		pix := s.Pix[s.PixOffset(x, y):]
		for i := range dst {
			dst[i] = pix[2*i]
		}
	case *image.YCbCr, *image.Gray, *image.Gray16, *image.RGBA64, *image.RGBA, *image.CMYK:
		// The decoders return these for opaque pictures alone, where the multiplied form is the plain one; draw has fast loops for them.
		line := image.RGBA{Pix: dst, Stride: len(dst), Rect: image.Rect(0, 0, w, 1)}
		draw.Draw(&line, line.Rect, src, image.Pt(x, y), draw.Src)
	default:
		for i := range w {
			c, _ := color.NRGBAModel.Convert(src.At(x+i, y)).(color.NRGBA)
			dst[4*i], dst[4*i+1], dst[4*i+2], dst[4*i+3] = c.R, c.G, c.B, c.A
		}
	}
}
