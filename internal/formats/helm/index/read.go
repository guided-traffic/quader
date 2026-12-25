package index

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

// An upstream's index, as a remote reads it once at its fill (formats/helm.md R-HELM-013, Q-HELM-13, Q-HELM-3810): YAML or JSON (which the
// YAML module reads as YAML) as Helm's index loader reads it, within 128 MiB and 100,000 versions. The parse builds the YAML module's node
// tree, a batch of charts at a time (pieces.go); an index in another form than Helm writes is parsed whole, within 32 MiB. What a parse
// holds is charged to the replica's memory guard before it starts.
//
//	index.yaml ─▶ cut ─▶ yaml.Node per batch ─▶ apiVersion? ─▶ { name: [ entry, … ] } ─▶ chart.Reader.Entry per version ─▶ Upstream
//	                └─▶ another form: yaml.Node of the whole, at most 32 MiB
//
// An entry Helm's loader would skip (its chart fails Helm's validation), and one Quader cannot serve (no URL, a malformed digest, a key
// that is not its chart's name, a second spelling of a version, a URL that is not http or https), is left out and counted; a field Helm
// does not know is skipped, since Quader's own index writes only fields Helm knows.

// The bounds of an upstream index (Q-HELM-3810).
const (
	// MaxUpstreamBytes is the largest index a remote reads: above the 100 MiB Helm itself reads [V-doc].
	MaxUpstreamBytes = 128 << 20
	// MaxParsedBytes is the most of an index that is parsed at once: a chart's versions, or an index in another form than Helm writes.
	MaxParsedBytes = 32 << 20
	// batchBytes is how much of an index Helm wrote is parsed at a time, a larger chart aside.
	batchBytes = 1 << 20
	// MaxUpstreamVersions is Helm's MaxIndexEntries: an index of more versions is refused whole, as Helm refuses it.
	MaxUpstreamVersions = 100_000
	// parseCostFactor is the work memory of a parse per byte parsed at once: the node tree's 11 to 16 [V-live] and a margin.
	parseCostFactor = 20
	// holdCostFactor is the work memory per byte of the index beside a parse: the document, its entries and the rows and addresses a fill
	// builds from them, 3.1 to 3.7 [V-live].
	holdCostFactor = 4
)

// HoldCost is the work memory an index of n bytes takes while it is read, beside what Read charges itself; the caller charges it before
// it reads the document into memory (Q-HELM-3810).
func HoldCost(n int64) int64 { return holdCostFactor * n }

// Charge charges n bytes of work memory (workmem.Charge) until release is called.
type Charge func(n int64) (release func(), err error)

// ErrUpstream is the error every refused index wraps.
var ErrUpstream = errors.New("index: the upstream's index is not read")

// Upstream is an upstream's index as Read leaves it.
type Upstream struct {
	// Entries are the versions Quader serves, chart by chart, each chart's in its list's order.
	Entries []UpstreamEntry
	// Skipped counts the versions left out.
	Skipped int
}

// UpstreamEntry is one version of an upstream's index.
type UpstreamEntry struct {
	Chart chart.Metadata
	// Version is the version's canonical form, its identity in the repository (R-HELM-004).
	Version string
	// URL is the entry's first URL resolved against the repository's URL: an http or https URL.
	URL string
	// SHA256 is the archive's digest the entry names; HasDigest is false for an entry without one (H-3300).
	SHA256    [32]byte
	HasDigest bool
	// Created is the entry's `created`, zero when it has none or one that is no RFC 3339 time.
	Created time.Time
}

// refused is the error of an index refused whole.
func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUpstream, fmt.Sprintf(format, args...))
}

// BoundError is an index refused for a bound of Quader's (remote-curation.md R-CUR-034): what is counted, the bound and the count, to
// the first version past it where the walk stops there. A remote's fill marks its refusal with it, so a download names the bound as
// Quader's and does not retry it.
type BoundError struct {
	Key          errs.BoundKey
	Limit, Value int64
	text         string
}

func (e *BoundError) Error() string { return e.text }

// Read reads an upstream's index of at most MaxUpstreamBytes. An index that is no YAML, has no `apiVersion`, holds more than
// MaxUpstreamVersions versions or more YAML nodes than half its bytes (aliases followed, which bounds an alias bomb), or a part above
// MaxParsedBytes that is parsed at once, is refused whole. base is the repository's URL with its trailing slash, against which a relative
// URL resolves. charge is asked before a tree is built and its refusal returned as it is; nil charges nothing.
func Read(doc []byte, base *url.URL, charge Charge) (*Upstream, error) {
	return bounds{whole: MaxUpstreamBytes, parsed: MaxParsedBytes, batch: batchBytes}.read(doc, base, charge)
}

// bounds are the bytes of an index, those parsed at once, and those of a batch of charts.
type bounds struct{ whole, parsed, batch int }

// read is Read within b.
func (b bounds) read(doc []byte, base *url.URL, charge Charge) (*Upstream, error) {
	if len(doc) > b.whole {
		return nil, tooLarge(b.whole, len(doc), "it is larger than %d MiB")
	}
	if charge == nil {
		charge = func(int64) (func(), error) { return func() {}, nil }
	}
	parse := func(n int, by func() (*Upstream, error)) (*Upstream, error) {
		release, err := charge(parseCostFactor * int64(n))
		if err != nil {
			return nil, err
		}
		defer release()
		return by()
	}
	if p, ok := cut(doc, b.batch); ok && p.largest() <= b.parsed {
		up, err := parse(p.largest(), func() (*Upstream, error) { return p.read(len(doc), base) })
		if !errors.Is(err, errForm) {
			return up, err
		}
	}
	if len(doc) > b.parsed {
		return nil, tooLarge(b.parsed, len(doc), "it is larger than %d MiB and not a list of charts as `helm repo index` writes it, or one chart's versions are")
	}
	return parse(len(doc), func() (*Upstream, error) { return readWhole(doc, base) })
}

// tooLarge refuses an index of n bytes for a bound of limit bytes, which text names in MiB.
func tooLarge(limit, n int, text string) error {
	return fmt.Errorf("%w: %w", ErrUpstream, &BoundError{
		Key: errs.BoundHelmIndexBytes, Limit: int64(limit), Value: int64(n), text: fmt.Sprintf(text, limit>>20),
	})
}

// newRead starts the walk of an index of n bytes.
func newRead(n int, base *url.URL) *upstreamRead {
	return &upstreamRead{r: chart.NewReader("index.yaml", n/2+1024), up: &Upstream{}, base: base, seen: map[string]bool{}}
}

// read reads an index of n bytes batch by batch: the frame first, which must hold the marker alone as its one `entries`.
func (p *pieces) read(n int, base *url.URL) (*Upstream, error) {
	frame, err := p.frame()
	if err != nil {
		return nil, err
	}
	u := newRead(n, base)
	apiVersion, entries, err := u.document(frame)
	switch {
	case err != nil:
		return nil, errForm // what is wrong with the document is the whole read's to say
	case len(entries) != 1 || !unmark(entries[0]) || len(entries[0].Content) != 0:
		return nil, errForm
	case apiVersion == "":
		return nil, refused("it has no apiVersion")
	}
	for _, b := range p.batches {
		charts, err := p.batch(b)
		if err != nil {
			return nil, err
		}
		if err := u.r.Map(charts, "entries", u.chart); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
		}
	}
	return u.up, nil
}

// readWhole reads an index through the tree of the whole document.
func readWhole(doc []byte, base *url.URL) (*Upstream, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil, refused("it is not YAML: %v", err)
	}
	if len(root.Content) == 0 {
		return nil, refused("it is empty")
	}
	u := newRead(len(doc), base)
	apiVersion, entries, err := u.document(root.Content[0])
	if err != nil {
		return nil, err
	}
	if apiVersion == "" {
		return nil, refused("it has no apiVersion")
	}
	if len(entries) == 0 {
		return u.up, nil
	}
	if err := u.r.Map(entries[len(entries)-1], "entries", u.chart); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	return u.up, nil
}

// document reads the members of the index itself: its `apiVersion`, and its `entries`, of which the last counts.
func (u *upstreamRead) document(n *yaml.Node) (apiVersion string, entries []*yaml.Node, err error) {
	err = u.r.Fields(n, "", []string{"apiVersion", "entries"}, func(i int, v *yaml.Node) error {
		if i == 0 {
			s, err := u.r.Text(v, "apiVersion")
			apiVersion = s
			return err
		}
		entries = append(entries, v)
		return nil
	})
	if err != nil {
		return "", nil, refused("%v", err)
	}
	return apiVersion, entries, nil
}

// upstreamRead is the walk of one index's entries.
type upstreamRead struct {
	r        *chart.Reader
	up       *Upstream
	base     *url.URL
	versions int
	// seen are the versions taken, by name and canonical form.
	seen map[string]bool
}

// chart reads the versions of one chart's list.
func (u *upstreamRead) chart(name string, list *yaml.Node) error {
	return u.r.List(list, "entries."+name, func(i int, e *yaml.Node) error {
		u.versions++
		if u.versions > MaxUpstreamVersions {
			return &BoundError{
				Key: errs.BoundHelmIndexVersions, Limit: MaxUpstreamVersions, Value: int64(u.versions),
				text: fmt.Sprintf("it holds more than %d versions", MaxUpstreamVersions),
			}
		}
		m, x, err := u.r.Entry(e, fmt.Sprintf("entries.%s[%d]", name, i))
		switch {
		case errors.Is(err, chart.ErrBudget):
			return err
		case err != nil:
			u.up.Skipped++
			return nil //nolint:nilerr // an entry Helm skips is left out and counted
		}
		if v, ok := u.entry(name, m, x); ok {
			u.up.Entries = append(u.up.Entries, v)
		} else {
			u.up.Skipped++
		}
		return nil
	})
}

// entry is what Quader keeps of a valid entry; ok is false for one it cannot serve.
func (u *upstreamRead) entry(name string, m *chart.Metadata, x chart.IndexFields) (UpstreamEntry, bool) {
	if m.Name != name || len(x.URLs) == 0 || strings.TrimSpace(x.URLs[0]) == "" {
		return UpstreamEntry{}, false
	}
	v, err := version.Parse(m.Version)
	if err != nil {
		return UpstreamEntry{}, false
	}
	key := name + "\x00" + v.Canonical()
	if u.seen[key] {
		return UpstreamEntry{}, false
	}
	ref, err := url.Parse(strings.TrimSpace(x.URLs[0]))
	if err != nil {
		return UpstreamEntry{}, false
	}
	abs := u.base.ResolveReference(ref)
	if (abs.Scheme != "http" && abs.Scheme != "https") || abs.Host == "" {
		return UpstreamEntry{}, false
	}
	e := UpstreamEntry{Chart: *m, Version: v.Canonical(), URL: abs.String()}
	if d := strings.TrimSpace(x.Digest); d != "" {
		b, err := hex.DecodeString(d)
		if err != nil || len(b) != len(e.SHA256) {
			return UpstreamEntry{}, false
		}
		copy(e.SHA256[:], b)
		e.HasDigest = true
	}
	if t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(x.Created)); err == nil {
		e.Created = t.UTC()
	}
	u.seen[key] = true
	return e, true
}
