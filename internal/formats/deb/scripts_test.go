package deb

import (
	"bytes"
	"context"

	"github.com/guided-traffic/quader/internal/formats/deb/debfile"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/test/debstub/debgen"
)

// scriptsFixture is the package file of check 40 (R-DEB-3980): two maintainer scripts, stored in another order than a page names them
// in, and read as the job deb-contents reads the file.
func scriptsFixture() *formattest.ScriptsFixture {
	return &formattest.ScriptsFixture{
		Package: "hello", Version: "1.0-1", Label: "amd64",
		Seed: func(h *formattest.Host) error {
			spec := debgen.Hello("hello", "1.0-1", "amd64")
			spec.Scripts = []debgen.Script{{Name: "prerm", Text: "#!/bin/sh\n"}, {Name: "postinst", Text: "#!/bin/sh\r\necho ready"}}
			d, err := debgen.Build(spec)
			if err != nil {
				return err
			}
			return uploadDeb(h, "hello", "1.0-1", "stable", "amd64", d.Bytes)
		},
		Read: func(ctx context.Context, file []byte, pkg string) ([]scripttext.Script, bool, error) {
			c, err := debfile.ReadContents(ctx, bytes.NewReader(file), int64(len(file)), pkg)
			if err != nil {
				return nil, false, err
			}
			return c.Scripts, c.ScriptsRead, nil
		},
		Want: []scripttext.Script{
			{Name: "postinst", Kind: scripttext.Text, Size: 21, Lines: 2, Text: "#!/bin/sh\necho ready"},
			{Name: "prerm", Kind: scripttext.Text, Size: 10, Lines: 1, Text: "#!/bin/sh\n"},
		},
	}
}
