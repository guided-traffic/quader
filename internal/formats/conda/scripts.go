package conda

import (
	"context"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// The link scripts of a package (R-CONDA-11570): the scripts conda and mamba run when they put the package into an environment or take it out
// of one.
//
//	upload, fill ─▶ their names, from the package's list of files, in the commit that stores the file; the job conda-link-scripts is queued
//	                for a package file that has one, and reads their texts from its payload
//	copy         ─▶ what the source knows of them, and the job where it waits for one too
//	view         ─▶ Runs, as soon as the names of every file are known; the page's texts are the host's

var _ formats.ScriptCarrier = (*Format)(nil)

// linkScripts are the link scripts a package file's list names; read is false where nothing is known of them.
type linkScripts struct {
	paths []string
	read  bool
}

// set writes the names of a stored file's link scripts in the transaction of the commit, and queues the reading of their texts.
func (l linkScripts) set(ctx context.Context, tx formats.Tx, st Store, w formats.PackageWriter, item formats.ItemRef, repoID int64, name string) error {
	if err := w.SetScripts(ctx, item, l.read, condapkg.PendingLinkScripts(l.paths)); err != nil || len(l.paths) == 0 {
		return err
	}
	return st.QueueLinkScripts(ctx, tx, repoID, name)
}

// copyScripts gives each copied file what is known of the link scripts of the file it is a copy of, texts included. A source file that is not
// read yet leaves the copy so too.
func copyScripts(ctx context.Context, tx formats.Tx, st Store, e formats.CopyEvent, files []copiedFile) error {
	waits := false
	for _, c := range files {
		state, list, err := st.LinkScripts(ctx, tx, c.it.Source.ID)
		if err != nil {
			return err
		}
		if state == scripttext.Pending {
			continue
		}
		if err := e.Packages.SetScripts(ctx, c.it.Target, state == scripttext.Read, list); err != nil {
			return err
		}
		waits = waits || slices.ContainsFunc(list, func(s scripttext.Script) bool { return s.Kind == scripttext.Awaited })
	}
	if !waits {
		return nil
	}
	return st.QueueLinkScripts(ctx, tx, e.Target.ID, e.TargetPackage)
}

// ScriptFiles implements [formats.ScriptCarrier] (R-CONDA-11570): the package files of a version by the subdir they lie in, with the build
// behind it where the subdir has more than one of them.
func (*Format) ScriptFiles(ctx context.Context, ports formats.DataPorts, v formats.ViewVersion) (map[string]string, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	files, err := st.ViewFiles(ctx, []int64{int64(v.ID)})
	if err != nil {
		return nil, err
	}
	return fileLabels(files), nil
}

func fileLabels(files []rows.ViewFile) map[string]string {
	type name struct{ label, ext string }
	names, subdirs, builds := make([]name, len(files)), map[string]int{}, map[string]int{}
	for i, f := range files {
		names[i].label = f.Subdir
		if fn, err := condapkg.ParseFileName(f.File); err == nil { // the file's own record passed it
			names[i] = name{f.Subdir + " " + fn.Build, fn.Type.Ext()}
		}
		subdirs[f.Subdir]++
		builds[names[i].label]++
	}
	out := make(map[string]string, len(files))
	for i, f := range files {
		label := f.Subdir
		if subdirs[f.Subdir] > 1 {
			label = names[i].label
		}
		if builds[label] > 1 { // one build in both forms of a package file
			label += " " + names[i].ext
		}
		out[f.Subdir+"/"+f.File] = label
	}
	return out
}
