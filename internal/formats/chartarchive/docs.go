package chartarchive

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Docs is what a chart's page shows of its README and values.yaml (formats/oci.md R-OCI-042, formats/helm.md R-HELM-021): read once, at
// the push, at a Helm remote's fill, or by OCI's job once the archive is stored, and kept as JSON with the chart's row
// (helm_versions.chart_files, oci_manifests.chart_files), so that a view reads the row and never the archive (Q-OCI-348). A text is at most MaxFileBytes of the
// archive's bytes; invalid UTF-8 becomes U+FFFD and JSON escapes a control character in six bytes, so a stored document stays below
// MaxDocsJSON, the bound of the columns' CHECK.
type Docs struct {
	Readme     string `json:"readme,omitempty"`
	ReadmeName string `json:"readmeName,omitempty"`
	ReadmeCut  bool   `json:"readmeCut,omitempty"`
	Values     string `json:"values,omitempty"`
	ValuesCut  bool   `json:"valuesCut,omitempty"`
	HasValues  bool   `json:"hasValues,omitempty"`
	// Unreadable says why the archive was not read to its end: UnreadableTooLarge or UnreadableInvalid; "" for one read whole.
	Unreadable string `json:"unreadable,omitempty"`
}

// The reasons of an archive that was not read to its end, the words a chart's page reads.
const (
	UnreadableTooLarge = "too-large"
	UnreadableInvalid  = "invalid"
)

// MaxDocsJSON bounds a stored Docs as JSON text: two texts of MaxFileBytes, each byte at most six once escaped, and the rest.
const MaxDocsJSON = 1 << 20

// DocsOf is the stored form of the files a walk read.
func DocsOf(f Files) Docs {
	d := Docs{
		Readme: f.Readme, ReadmeName: f.ReadmeName, ReadmeCut: f.ReadmeCut, Values: f.Values, ValuesCut: f.ValuesCut, HasValues: f.HasValues,
	}
	switch {
	case f.Err == nil:
	case untrusted.IsTooLarge(f.Err):
		d.Unreadable = UnreadableTooLarge
	default:
		d.Unreadable = UnreadableInvalid
	}
	return d
}

// JSON is the document a row keeps.
func (d Docs) JSON() []byte {
	raw, _ := json.Marshal(d) //nolint:errchkjson // strings and booleans always marshal
	return raw
}

// ParseDocs reads a row's document; ok is false for a row that holds none (the archive not read yet) or one that does not parse.
func ParseDocs(raw []byte) (Docs, bool) {
	if len(raw) == 0 {
		return Docs{}, false
	}
	var d Docs
	if json.Unmarshal(raw, &d) != nil {
		return Docs{}, false
	}
	return d, true
}

// ReadDocs reads the README and the values of the stored chart archive in r. err is a failure of r itself or of ctx, which says nothing
// of the chart: the caller keeps no result then and reads again. Anything the archive's content decides (a bound crossed, a structure
// refused, a broken gzip stream) is a Docs that says so.
func ReadDocs(ctx context.Context, r io.Reader) (Docs, error) {
	f, err := ReadStored(ctx, r, Readme|Values)
	if err != nil {
		return Docs{}, err
	}
	return DocsOf(f), nil
}

// ReadStored is [Read] of an archive in a spool or a blob store: err is a failure of r itself or of ctx, or the memory guard's refusal of
// what the reader keeps, which say nothing of the chart, and Files.Err what the archive's content decides, the reader's own time (untrusted.Limits.Context) among it.
func ReadStored(ctx context.Context, r io.Reader, want Member) (Files, error) {
	src := &source{r: r}
	f := Read(ctx, src, want)
	if src.err != nil {
		return Files{}, src.err
	}
	if err := untrusted.Interrupted(ctx); err != nil {
		return Files{}, err
	}
	if untrusted.NoRoom(f.Err) {
		return Files{}, f.Err
	}
	return f, nil
}

// source notes a failure of the stored blob's stream, which says nothing of the chart's content.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && s.err == nil {
		s.err = err
	}
	return n, err
}
