package testformat

import (
	"context"
	"path"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// The test format with scripts in its package files (formats.ScriptCarrier, api-and-ui.md R-UI-221): its publish hands every tarball's one
// script, scriptText, to the host.
const (
	// KeepsScripts makes the publish hook hand the script over, as a format that reads its files at ingestion does.
	KeepsScripts Option = "keeps-scripts"
	// CutsScripts makes it hand over the first line alone: check 40.
	CutsScripts Defect = "cuts-scripts"
)

const scriptText = "#!/bin/sh\necho ready\n"

// Carrier is the test format that names the files whose scripts the host keeps: Carrying wraps it, so only a variant that asks for one
// has the optional hook and every other runs no check of it.
type Carrier struct{ Format }

var _ formats.ScriptCarrier = Carrier{}

// Carrying returns the format with scripts.
func Carrying(f Format) Carrier { return Carrier{f} }

// ScriptFiles implements [formats.ScriptCarrier]: the one tarball of a version, labelled any.
func (Carrier) ScriptFiles(_ context.Context, _ formats.DataPorts, v formats.ViewVersion) (map[string]string, error) {
	return map[string]string{v.Package + "/-/" + path.Base(v.Package) + "-" + v.Version + ".tgz": "any"}, nil
}

func (f Format) setScripts(ctx context.Context, c formats.CommitEvent) error {
	if !f.has(string(KeepsScripts)) {
		return nil
	}
	text := scriptText
	if f.has(string(CutsScripts)) {
		text, _, _ = strings.Cut(text, "\n")
	}
	s, err := scripttext.Of("setup", true, int64(len(text)), strings.NewReader(text))
	if err != nil {
		return err
	}
	return c.Packages.SetScripts(ctx, c.Item, true, []scripttext.Script{s})
}

// ScriptsFixture is the fixture of check 40 for the format with scripts.
func ScriptsFixture() *formattest.ScriptsFixture {
	return &formattest.ScriptsFixture{
		Package: "left-pad", Version: "1.0.0", Label: "any",
		Seed: func(h *formattest.Host) error { return Publish(context.Background(), h, "left-pad", "1.0.0") },
		Want: []scripttext.Script{{Name: "setup", Kind: scripttext.Text, Size: int64(len(scriptText)), Lines: 2, Text: scriptText}},
	}
}
