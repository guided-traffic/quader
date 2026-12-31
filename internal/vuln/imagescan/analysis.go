package imagescan

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

// The scanner's answer to an analysis is untrusted input: an analyser that the image it read took over may have written it. The worker
// checks it in Go and keeps it as answered (R-VULN-043, Q-VULN-198): the detection parses it in a scanner pod, the kind of pod whose
// analyser parsed the whole image, so no rewrite protects a parser the worker runs (it runs none). The check protects what the worker does
// with the document: store it, count its packages, and send it back to a scanner. It reads the document while it arrives and holds only the
// scanner's gzip, which is what is stored (Q-VULN-403).
const (
	// maxBOMDepth bounds the nesting of the document, JSON objects and arrays together.
	maxBOMDepth = 32
	// maxBOMComponents bounds the components, nested ones included, counted while the document is walked.
	maxBOMComponents = 1_000_000
	// maxBOMToken bounds what the JSON decoder holds at once: one string, number or run of white space, and the member names on the path
	// to a value together (Q-VULN-404).
	maxBOMToken = int64(4) << 20
)

// analysisBounds are the bounds of an answer in bytes: its gzip, the document it unpacks to, and one token of the document. A unit test
// lowers them, so that it shows each with kilobytes.
type analysisBounds struct {
	stored, decoded, token int64
}

// answerBounds are the bounds of R-VULN-043.
var answerBounds = analysisBounds{stored: MaxStoredAnalysisBytes, decoded: MaxAnalysisBytes, token: maxBOMToken}

// analyserVersion is the grammar of an analyser version on the wire (Quader-Analyser-Version, the query of a detection) and in a row:
// at most MaxAnalyserVersion letters, digits and . + _ ~ - (R-VULN-043).
var analyserVersion = regexp.MustCompile(`^[A-Za-z0-9.+_~-]{1,192}$`)

// MaxAnalyserVersion bounds an analyser version in characters: Grype's names four libraries, of which three may be pseudo-versions
// (Q-VULN-16600, Q-VULN-64180).
const MaxAnalyserVersion = 192

// ValidAnalyserVersion reports whether v is an analyser version as a call may name it.
func ValidAnalyserVersion(v string) bool { return analyserVersion.MatchString(v) }

// keepAnalysis reads the body of an answer, one gzip member with nothing after it, checks the document while it arrives ([checkAnalysis])
// and returns the gzip as it was answered, the size of the document and its count of packages. A gzip above its bound is
// report_too_large, terminal, and is read no further; a body that is not one whole gzip member is analyser_failed. An error of the
// connection is returned as it is.
func keepAnalysis(body io.Reader, b analysisBounds) (Analysis, error) {
	wire := &keptBody{r: body, limit: b.stored}
	// The gzip reader reads from src and no further than its member, so what follows the member is still in src.
	src := bufio.NewReaderSize(wire, 32<<10)
	refused := func(detail string) (Analysis, error) {
		if wire.err != nil {
			return Analysis{}, wire.err
		}
		return Analysis{}, refusedBOM(detail)
	}
	zr, err := gzip.NewReader(src)
	if err != nil {
		return refused("the scanner's answer is not gzip")
	}
	zr.Multistream(false)
	decoded, packages, err := checkAnalysis(zr, b)
	var se *ScanError
	switch {
	case wire.err == nil && errors.As(err, &se):
		return Analysis{}, err
	case err != nil:
		return refused("the gzip of the scanner's answer is damaged: " + err.Error())
	}
	if _, err := src.ReadByte(); !errors.Is(err, io.EOF) {
		return refused("the scanner's answer holds data after its gzip")
	}
	return Analysis{Gzip: wire.bytes(), DecodedBytes: decoded, Packages: packages}, nil
}

// checkAnalysis checks a document while it is read, within the bounds of R-VULN-043, and counts its bytes and the image's packages (its
// library and application components, at any depth). A document above its bound is report_too_large; one that is not one JSON document,
// nests deeper than 32 levels, holds a token above its bound, is not CycloneDX, names no specVersion, or holds more than 1,000,000
// components is analyser_failed. An error of r is returned as it is.
func checkAnalysis(r io.Reader, b analysisBounds) (decoded int64, packages int, err error) {
	doc := &documentReader{r: r, limit: b.decoded, token: b.token}
	w := &bomWalker{dec: json.NewDecoder(doc), maxNames: b.token}
	err = w.document()
	if doc.err != nil && !errors.Is(doc.err, io.EOF) {
		// What ended the reading comes first: the decoder reports some of it as the end of the document.
		return 0, 0, doc.err
	}
	if err != nil {
		return 0, 0, err
	}
	return doc.n, w.packages, nil
}

func refusedBOM(detail string) error { return &ScanError{Code: CodeAnalyserFailed, Detail: detail} }

// keptBody reads the body of an answer and keeps every byte it read, up to limit. The bytes are collected in pieces and joined once: a
// buffer that grows would hold them twice at every step.
type keptBody struct {
	r        io.Reader
	limit, n int64
	pieces   [][]byte
	// err is what ended the reading before the end of the body: its bound or the connection.
	err error
}

// The size of a piece follows what is kept already, between these two.
const (
	minPiece = int64(32) << 10
	maxPiece = int64(1) << 20
)

func (k *keptBody) Read(p []byte) (int, error) {
	if k.err != nil {
		return 0, k.err
	}
	n, err := k.r.Read(p[:min(int64(len(p)), k.limit-k.n+1)])
	if k.n+int64(n) > k.limit {
		k.pieces, k.err = nil, &ScanError{
			Code: CodeReportTooLarge, Terminal: true,
			Detail: fmt.Sprintf("the analysis is more than the %d bytes compressed a stored analysis may hold", k.limit),
		}
		return 0, k.err
	}
	k.keep(p[:n])
	if err != nil && !errors.Is(err, io.EOF) {
		k.err = err
	}
	return n, err
}

func (k *keptBody) keep(p []byte) {
	for len(p) > 0 {
		last := len(k.pieces) - 1
		if last < 0 || len(k.pieces[last]) == cap(k.pieces[last]) {
			k.pieces = append(k.pieces, make([]byte, 0, min(max(k.n, minPiece), maxPiece)))
			last++
		}
		piece := k.pieces[last]
		n := copy(piece[len(piece):cap(piece)], p)
		k.pieces[last], p, k.n = piece[:len(piece)+n], p[n:], k.n+int64(n)
	}
}

func (k *keptBody) bytes() []byte { return bytes.Join(k.pieces, nil) }

// documentReader hands a document to the JSON decoder within two bounds: its size, and what the decoder has to hold at once. The decoder
// keeps a whole token in memory, with the white space before it, so the reader counts the bytes since the last structural character
// outside a string and ends before the decoder has buffered more than token of them.
type documentReader struct {
	r                 io.Reader
	limit, token      int64
	n, run            int64
	inString, escaped bool
	// err is what ended the reading, io.EOF included.
	err error
}

func (d *documentReader) Read(p []byte) (int, error) {
	if d.err != nil {
		return 0, d.err
	}
	n, err := d.r.Read(p[:min(int64(len(p)), d.limit-d.n+1)])
	d.n += int64(n)
	switch {
	case d.n > d.limit:
		// The scanner measures the document before it answers, so this answer is a defect of the scanner's and not final for the image.
		d.err = &ScanError{Code: CodeReportTooLarge, Detail: fmt.Sprintf("the analysis exceeds %d bytes", d.limit)}
	case !d.scan(p[:n]):
		d.err = refusedBOM(fmt.Sprintf("one string, number or run of white space of the analysis exceeds %d bytes", d.token))
	default:
		d.err = err
		return n, err
	}
	return 0, d.err
}

// scan follows the tokens of the document through p and reports whether each is within the bound.
func (d *documentReader) scan(p []byte) bool {
	for _, c := range p {
		d.run++
		switch {
		case d.escaped:
			d.escaped = false
		case d.inString:
			d.escaped, d.inString = c == '\\', c != '"'
		case c == '"':
			d.inString = true
		case c == '{', c == '}', c == '[', c == ']', c == ',', c == ':':
			d.run = 0
		}
		if d.run > d.token {
			return false
		}
	}
	return true
}

// bomKind is what a value of the walk is: the document, the array of components of the document or of a component, one component, or
// anything else, which is walked and not read.
type bomKind int

const (
	bomOther bomKind = iota
	bomDoc
	bomComponents
	bomComponent
)

// bomWalker walks a document token by token, so that a document of many tiny components costs no memory per component.
type bomWalker struct {
	dec                  *json.Decoder
	format, spec         string
	components, packages int
	depth                int
	// names is the length of the member names on the path to the value in hand, which the decoder holds until the value ends; maxNames
	// bounds it.
	names, maxNames int64
}

// document walks the one document of the stream and checks what it says of itself.
func (w *bomWalker) document() error {
	tok, err := w.dec.Token()
	if err != nil {
		return refusedBOM("the analysis is not a JSON document: " + err.Error())
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return refusedBOM("the analysis is not a JSON object")
	}
	if err := w.object(bomDoc); err != nil {
		var se *ScanError
		if errors.As(err, &se) {
			return err
		}
		return refusedBOM("the analysis is not a JSON document: " + err.Error())
	}
	if _, err := w.dec.Token(); !errors.Is(err, io.EOF) {
		return refusedBOM("the analysis holds data after its document")
	}
	switch {
	case w.format != "CycloneDX":
		return refusedBOM(fmt.Sprintf("the analysis is no CycloneDX document (bomFormat %q)", cut(w.format, 64)))
	case w.spec == "":
		return refusedBOM("the analysis names no specVersion")
	}
	return nil
}

// enter counts an object or array whose opening character was read, before the walk goes into it.
func (w *bomWalker) enter() error {
	if w.depth++; w.depth > maxBOMDepth {
		return refusedBOM(fmt.Sprintf("the analysis is nested deeper than %d levels", maxBOMDepth))
	}
	return nil
}

// leave reads the closing character of an object or array.
func (w *bomWalker) leave() error {
	w.depth--
	_, err := w.dec.Token()
	return err
}

// object walks the members of an object whose opening brace was read.
func (w *bomWalker) object(kind bomKind) error {
	if err := w.enter(); err != nil {
		return err
	}
	for w.dec.More() {
		tok, err := w.dec.Token()
		if err != nil {
			return err
		}
		key, _ := tok.(string)
		if w.names += int64(len(key)); w.names > w.maxNames {
			return refusedBOM(fmt.Sprintf("the member names on the path to one value of the analysis exceed %d bytes", w.maxNames))
		}
		switch {
		case kind == bomDoc && key == "bomFormat":
			w.format, err = w.text()
		case kind == bomDoc && key == "specVersion":
			w.spec, err = w.text()
		case (kind == bomDoc || kind == bomComponent) && key == "components":
			err = w.value(bomComponents)
		case kind == bomComponent && key == "type":
			var typ string
			if typ, err = w.text(); typ == "library" || typ == "application" {
				w.packages++
			}
		default:
			err = w.value(bomOther)
		}
		if err != nil {
			return err
		}
		w.names -= int64(len(key))
	}
	return w.leave()
}

// array walks the elements of an array whose opening bracket was read; an element of an array of components is a component.
func (w *bomWalker) array(kind bomKind) error {
	if err := w.enter(); err != nil {
		return err
	}
	for w.dec.More() {
		elem := bomOther
		if kind == bomComponents {
			w.components++
			if w.components > maxBOMComponents {
				return refusedBOM(fmt.Sprintf("the analysis holds more than %d components", maxBOMComponents))
			}
			elem = bomComponent
		}
		if err := w.value(elem); err != nil {
			return err
		}
	}
	return w.leave()
}

// value walks one value.
func (w *bomWalker) value(kind bomKind) error {
	tok, err := w.dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); ok {
		if d == '{' {
			return w.object(kind)
		}
		return w.array(kind)
	}
	return nil
}

// text reads a value that should be a string; any other value is walked and reads as "".
func (w *bomWalker) text() (string, error) {
	tok, err := w.dec.Token()
	if err != nil {
		return "", err
	}
	switch t := tok.(type) {
	case string:
		return t, nil
	case json.Delim:
		if t == '{' {
			return "", w.object(bomOther)
		}
		return "", w.array(bomOther)
	}
	return "", nil
}
