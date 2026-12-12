package chart

import (
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Reader reads the YAML nodes of a chart repository's index as Helm's index loader reads them (formats/helm.md R-HELM-013, Q-HELM-26):
// through sigs.k8s.io/yaml as `Chart.yaml` is (decode.go), so an entry's chart fields read as a `Chart.yaml` of the same text, and every
// read takes the nodes it visits, aliases followed, from one budget for the whole index. The index's reader (internal/formats/helm/index)
// walks the document with it; the walk of the document itself is the index's.
type Reader struct {
	d decoder
	// entry are the fields of an index entry: the chart's, then Helm's `ChartVersion`'s (`removed` is read and dropped, as Helm 4
	// drops it).
	entry []string
}

// IndexFields are what an index entry says of its archive besides the chart's fields: `urls`, `digest` and `created` as written.
type IndexFields struct {
	URLs    []string
	Digest  string
	Created string
}

// ErrBudget is the error of a read past the budget of nodes: the whole index is refused, not the entry.
var ErrBudget = errors.New("chart: the YAML has more nodes than its budget, aliases followed")

// NewReader starts the reads of one index named file, which may visit at most maxNodes nodes.
func NewReader(file string, maxNodes int) *Reader {
	entry := append(make([]string, 0, len(metadataFields)+4), metadataFields[:]...)
	entry = append(entry, "urls", "digest", "created", "removed")
	return &Reader{d: decoder{file: file, max: maxNodes}, entry: entry}
}

// over reports whether the reads have gone past the budget.
func (r *Reader) over() bool { return r.d.nodes > r.d.max }

// budget turns a refusal of a read past the budget into ErrBudget.
func (r *Reader) budget(err error) error {
	if err != nil && r.over() {
		return fmt.Errorf("%w (%d)", ErrBudget, r.d.max)
	}
	return err
}

// Map walks a mapping as Helm's decode meets it (merge keys followed, the keys as text, the later of two equal keys last); a null
// is an empty map.
func (r *Reader) Map(n *yaml.Node, field string, each func(key string, v *yaml.Node) error) error {
	n, err := r.d.deref(n)
	if err != nil {
		return r.budget(err)
	}
	if isNull(n) {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return r.d.fail(field, "is not a map")
	}
	ps, err := r.d.pairs(n, field)
	if err != nil {
		return r.budget(err)
	}
	for _, p := range ps {
		if err := each(p.key, p.val); err != nil {
			return err
		}
	}
	return nil
}

// Fields walks a mapping's pairs whose keys name one of names, exactly or else without regard to case, as Helm's decode assigns a
// struct's fields.
func (r *Reader) Fields(n *yaml.Node, field string, names []string, set func(i int, v *yaml.Node) error) error {
	return r.budget(r.d.fields(n, field, names, set))
}

// List walks a sequence; a null is an empty list.
func (r *Reader) List(n *yaml.Node, field string, each func(i int, e *yaml.Node) error) error {
	return r.budget(r.d.list(n, field, func(int) {}, each))
}

// Text reads a scalar as Helm's decode reads it into a text field; a null is "".
func (r *Reader) Text(n *yaml.Node, field string) (string, error) {
	var s string
	err := r.d.text(n, field, &s)
	return s, r.budget(err)
}

// Entry reads one entry of an index's `entries` in one walk and validates its chart fields as Helm's index loader does (an entry
// without `apiVersion` is v1), with the stricter rules and the bounds of R-HELM-005. A *Error refuses the entry, which Helm skips;
// ErrBudget the whole index.
func (r *Reader) Entry(n *yaml.Node, field string) (*Metadata, IndexFields, error) {
	var x IndexFields
	m := &Metadata{}
	if err := r.d.notNull(n, field); err != nil {
		return nil, x, r.budget(err)
	}
	err := r.d.fields(n, field, r.entry, func(i int, v *yaml.Node) error {
		if i < len(metadataFields) {
			return r.d.metadataField(m, i, v)
		}
		name := field + "." + r.entry[i]
		switch r.entry[i] {
		case "urls":
			return r.d.texts(v, name, &x.URLs)
		case "digest":
			return r.d.text(v, name, &x.Digest)
		case "created":
			return r.d.text(v, name, &x.Created)
		}
		var removed bool
		return r.d.flag(v, name, &removed)
	})
	if err != nil {
		return nil, x, r.budget(err)
	}
	if m.APIVersion == "" {
		m.APIVersion = APIVersionV1
	}
	if err := m.validate(); err != nil {
		return nil, x, err
	}
	return m, x, nil
}
