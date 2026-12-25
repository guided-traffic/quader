package pypi

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_PYPI_013_AFileAnUploadWouldRefuseIsMarked: a file a remote fetched is stored whatever its metadata says, and its property
// pypi.unread holds the code an upload of it answers: invalid_filename for metadata of another project or version, invalid_distribution
// for a file that is no archive or holds no metadata; it gives its version no fact. A file of its name has no such property. Unit,
// milliseconds; files of a few hundred bytes.
func TestR_PYPI_013_AFileAnUploadWouldRefuseIsMarked(t *testing.T) {
	const whl, tgz = "acme_tools-2.0.0-py3-none-any.whl", "acme_tools-2.0.0.tar.gz"
	for _, c := range []struct {
		name, file string
		body       []byte
		want       string
	}{
		{"a wheel of its name", whl, wheelOf("acme.tools", "2.0.0", "a"), ""},
		{"a source distribution of its name", tgz, sdistOf("acme_tools", "2.0.0", "a"), ""},
		{"a wheel of another project", whl, wheelSaying("acme_tools", "2.0.0", meta("other", "2.0.0"), "a"), errs.CodeInvalidFilename},
		{"a wheel of another version", whl, wheelSaying("acme_tools", "2.0.0", meta("acme-tools", "2.0.1"), "a"), errs.CodeInvalidFilename},
		{"a file that is no archive", whl, []byte("not a zip"), errs.CodeInvalidDistribution},
		{"a source distribution without its metadata", tgz, sdistOf("other", "2.0.0", "a")[:20], errs.CodeInvalidDistribution},
	} {
		h := formattest.NewHost(New(), formattest.HostOptions{Class: formats.Remote, Data: newTwin(), RemoteURL: upstreamIndex})
		ctx, p := context.Background(), formats.Path{Path: FilePath("acme-tools", c.file)}
		ins, err := h.Format().Remote().(formats.FillInspector).InspectFill(ctx, formats.RemoteContext{Repo: h.Repo()}, p, formattest.Spool(c.body))
		if err != nil {
			t.Fatalf("%s: InspectFill: %v", c.name, err)
		}
		cm, err := h.Fill(ctx, p, mediaDistribution, c.body, ins)
		if err != nil {
			t.Fatalf("%s: the fill: %v", c.name, err)
		}
		props, facts := h.ItemProperties(cm.Item.ID), len(twinOf(h).factsCalls())
		if props[propUnread] != c.want || props["pypi.version"] != "2.0.0" || (facts == 0) != (c.want != "") {
			t.Errorf("%s: properties %v, %d writes of facts; want pypi.unread %q", c.name, props, facts, c.want)
		}
	}
}
