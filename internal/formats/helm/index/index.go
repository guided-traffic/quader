// Package index is the model of a chart repository's `index.yaml` and its streaming writer (formats/helm.md R-HELM-006, R-HELM-007,
// Q-HELM-6, Q-HELM-7, Q-HELM-8). Every class builds its entries from rows (a local repository's versions, a remote's parsed upstream
// entries, a virtual repository's merge) and writes them here, so an index has the same bytes whatever host, endpoint or virtual
// repository it is read through: an archive's URL is relative, `charts/<name>/<archive>`.
//
//	Chart("a") ─ Entry(1.2.0) ─ Entry(1.1.0) ─ Chart("b") ─ Entry(…) ─ Close()
//	   │             │
//	   ▼             ▼
//	apiVersion: v1 / entries: / "a": / - apiVersion: "v2" … urls: … version: "1.2.0" … / generated: … / serverInfo: contextPath: …
//
// The writer builds no document tree: block YAML of a fixed shape, field names plain and in Helm's order, every string a JSON string
// literal (a YAML double-quoted scalar, so a chart named `true` or `1.0` stays a string), written through a buffer of 32 KiB. An entry
// written allocates nothing, so an index costs its bytes, not the 16 times them a tree of the YAML module costs. It is a leaf: it imports
// the standard library and the format's chart and version leaves only.
package index

import (
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

// Header is what an index says besides its entries.
type Header struct {
	// Generated is the time of the repository's revision the index renders.
	Generated time.Time
	// ContextPath is the repository's path on the host the request came to, `serverInfo.contextPath`, which the push plugin builds its
	// upload URL from (Q-HELM-8); "" leaves `serverInfo` out, as a remote's index does.
	ContextPath string
}

// Entry is one chart version of the index (R-HELM-007): the archive's `Chart.yaml` and what the repository adds.
type Entry struct {
	chart.Metadata
	// URL is the archive's address relative to the index, ArchiveURL.
	URL string
	// Digest is the archive's SHA-256 in hexadecimal, which Helm compares and keys its cache by; "" writes none.
	Digest string
	// Created is the time of the upload, written in UTC.
	Created time.Time
}

// Chart is one chart's entries, for Write and Sort.
type Chart struct {
	Name     string
	Versions []Entry
}

// ArchiveURL is an archive's address relative to the index (Q-HELM-2, Q-HELM-6): `charts/<name>/<name>-<version>.tgz`, the version as
// written. A valid name and version need no escaping, and Helm keeps a `+` literal in the path.
func ArchiveURL(name, version string) string {
	return "charts/" + name + "/" + chart.ArchiveName(name, version)
}

// Sort puts charts in the writer's order: by name, byte for byte, and each chart's versions in R-HELM-004's order (version.Order), so
// that identical rows give identical bytes.
func Sort(charts []Chart) {
	slices.SortFunc(charts, func(a, b Chart) int { return strings.Compare(a.Name, b.Name) })
	type keyed struct {
		v version.Version
		e Entry
	}
	for i := range charts {
		vs := charts[i].Versions
		ks := make([]keyed, len(vs))
		for j := range vs {
			// A version that does not parse is the zero Version, below every other: rows hold parsed versions only.
			v, _ := version.Parse(vs[j].Version)
			ks[j] = keyed{v, vs[j]}
		}
		slices.SortFunc(ks, func(a, b keyed) int {
			if c := version.Order(a.v, a.e.Created, b.v, b.e.Created); c != 0 {
				return c
			}
			return strings.Compare(a.e.Version, b.e.Version)
		})
		for j := range ks {
			vs[j] = ks[j].e
		}
	}
}

// Write sorts charts (Sort) and writes them as one index.
func Write(out io.Writer, h Header, charts []Chart) error {
	Sort(charts)
	w := NewWriter(out, h)
	for i := range charts {
		if err := w.Chart(charts[i].Name); err != nil {
			return err
		}
		for j := range charts[i].Versions {
			if err := w.Entry(&charts[i].Versions[j]); err != nil {
				return err
			}
		}
	}
	return w.Close()
}

// ErrOrder is the error of a chart named out of order or an entry outside a chart.
var ErrOrder = errors.New("index writer: charts must come in ascending order of name, each entry after its chart")

const flushAt = 32 << 10

// Writer writes one index as its charts and entries come. Charts come in ascending byte order of name, each chart's entries in the order
// the index lists them; a chart without an entry is not written.
type Writer struct {
	out     io.Writer
	h       Header
	buf     []byte
	err     error
	name    string // the current chart
	named   bool   // a chart was named
	written bool   // the current chart's key is written
	any     bool   // a chart's key is written
	first   bool   // the next field opens an entry's list item
	keys    []string
}

// NewWriter starts an index on out.
func NewWriter(out io.Writer, h Header) *Writer {
	w := &Writer{out: out, h: h, buf: make([]byte, 0, flushAt+4<<10)}
	w.buf = append(w.buf, "apiVersion: v1\nentries:"...)
	return w
}

// Chart starts the chart name; its entries follow.
func (w *Writer) Chart(name string) error {
	if w.err != nil {
		return w.err
	}
	if w.named && name <= w.name {
		w.err = ErrOrder
		return w.err
	}
	w.name, w.named, w.written = name, true, false
	return nil
}

// Entry writes one version of the current chart.
func (w *Writer) Entry(e *Entry) error {
	if w.err != nil {
		return w.err
	}
	if !w.named {
		w.err = ErrOrder
		return w.err
	}
	if !w.written {
		if !w.any {
			w.buf = append(w.buf, '\n')
		}
		w.buf = append(w.buf, "  "...)
		w.buf = appendQuoted(w.buf, w.name)
		w.buf = append(w.buf, ":\n"...)
		w.written, w.any = true, true
	}
	w.entry(e)
	if len(w.buf) >= flushAt {
		w.flush()
	}
	return w.err
}

// Generated sets the time Close writes as `generated`, in place of the header's: an index rendered for a caller whose read depends on
// the chart is dated by the newest entry it lists (formats/helm.md Q-HELM-44), which is known once the entries are written.
func (w *Writer) Generated(t time.Time) { w.h.Generated = t }

// Close writes what follows the entries and flushes the index.
func (w *Writer) Close() error {
	if w.err != nil {
		return w.err
	}
	if !w.any {
		w.buf = append(w.buf, " {}\n"...)
	}
	w.buf = append(w.buf, "generated: "...)
	w.buf = appendTime(w.buf, w.h.Generated)
	w.buf = append(w.buf, '\n')
	if w.h.ContextPath != "" {
		w.buf = append(w.buf, "serverInfo:\n  contextPath: "...)
		w.buf = appendQuoted(w.buf, w.h.ContextPath)
		w.buf = append(w.buf, '\n')
	}
	w.flush()
	if w.err == nil {
		w.err = errClosed
		return nil
	}
	return w.err
}

var errClosed = errors.New("index writer: closed")

func (w *Writer) flush() {
	if w.err != nil || len(w.buf) == 0 {
		return
	}
	if _, err := w.out.Write(w.buf); err != nil {
		w.err = err
	}
	w.buf = w.buf[:0]
}
