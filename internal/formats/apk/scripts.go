package apk

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

var _ formats.ScriptCarrier = (*Format)(nil)

// ScriptFiles implements [formats.ScriptCarrier] (R-APK-11560): the package files of a version by the architecture they stand in, with the
// folder where two files have one (a release branch each).
func (*Format) ScriptFiles(ctx context.Context, ports formats.DataPorts, v formats.ViewVersion) (map[string]string, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	got, err := st.ViewRows(ctx, []int64{int64(v.ID)})
	if err != nil {
		return nil, err
	}
	words := map[string]string{}
	for _, p := range got[int64(v.ID)] {
		words[p.Path] = p.Arch
	}
	return scripttext.Labels(words), nil
}
