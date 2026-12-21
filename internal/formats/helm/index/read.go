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

// An upstream's index, as a remote reads it once at its fill (formats/helm.md R-HELM-013, Q-HELM-13, Q-HELM-14): YAML or JSON (which the
// YAML module reads as YAML) as Helm's index loader reads it, within 32 MiB and 100,000 versions. The parse builds the YAML module's node
// tree, about 16 bytes per byte of the index [V-live]; the caller charges ReadCost to the replica's memory guard before it calls Read.
//
//	index.yaml ─▶ yaml.Node ─▶ apiVersion? ─▶ entries: { name: [ entry, … ] } ─▶ chart.Reader.Entry per version ─▶ Upstream
//
// An entry Helm's loader would skip (its chart fails Helm's validation), and one Quader cannot serve (no URL, a malformed digest, a key
// that is not its chart's name, a second spelling of a version, a URL that is not http or https), is left out and counted; a field Helm does not know is skipped, since
// Quader's own index writes only fields Helm knows.

// The bounds of an upstream index (Q-HELM-14).
const (
	// MaxUpstreamBytes is the largest index a remote reads: Bitnami's 27.7 MB, the largest measured, fits [V-live].
	MaxUpstreamBytes = 32 << 20
	// MaxUpstreamVersions is Helm's MaxIndexEntries: an index of more versions is refused whole, as Helm refuses it.
	MaxUpstreamVersions = 100_000
	// readCostFactor is the work memory of a parse per byte of the index: the node tree's 16 [V-live] and the rows built from it.
	readCostFactor = 20
)

// ReadCost is the work memory Read holds for an index of n bytes, which the caller charges before it reads (Q-HELM-14).
func ReadCost(n int64) int64 { return readCostFactor * n }

// ErrUpstream is the error every refused index wraps.
var ErrUpstream = errors.New("index: the upstream's index is not read")

// Upstream is an upstream's index as Read leaves it.
type Upstream struct {
	// Entries are the versions Quader serves, by chart in the document's order and each chart's in its list's order.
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
// MaxUpstreamVersions versions or more YAML nodes than half its bytes (aliases followed, which bounds an alias bomb) is refused whole.
// base is the repository's URL with its trailing slash, against which a relative URL resolves.
func Read(doc []byte, base *url.URL) (*Upstream, error) {
	if len(doc) > MaxUpstreamBytes {
		over := &BoundError{
			Key: errs.BoundHelmIndexBytes, Limit: MaxUpstreamBytes, Value: int64(len(doc)),
			text: fmt.Sprintf("it is larger than %d MiB", MaxUpstreamBytes>>20),
		}
		return nil, fmt.Errorf("%w: %w", ErrUpstream, over)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil, refused("it is not YAML: %v", err)
	}
	if len(root.Content) == 0 {
		return nil, refused("it is empty")
	}
	r := chart.NewReader("index.yaml", len(doc)/2+1024)
	var (
		apiVersion string
		entries    *yaml.Node
	)
	err := r.Fields(root.Content[0], "", []string{"apiVersion", "entries"}, func(i int, v *yaml.Node) error {
		if i == 0 {
			s, err := r.Text(v, "apiVersion")
			apiVersion = s
			return err
		}
		entries = v
		return nil
	})
	if err != nil {
		return nil, refused("%v", err)
	}
	if apiVersion == "" {
		return nil, refused("it has no apiVersion")
	}
	up := &Upstream{}
	if entries == nil {
		return up, nil
	}
	read := upstreamRead{r: r, up: up, base: base, seen: map[string]bool{}}
	if err := r.Map(entries, "entries", read.chart); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	return up, nil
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
