package formathost

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/packages/scripts"
)

// PackageScripts reads the scripts of the package files of the formats that carry any (formats.ScriptCarrier, R-UI-221): the rows are the
// host's, the files and their labels the format's.
type PackageScripts struct {
	db    meta.Runner
	by    map[string]formats.ScriptCarrier
	ports formats.DataPorts
}

// NewPackageScripts collects the carriers of the given formats.
func NewPackageScripts(fs []formats.Format, ports formats.DataPorts, db meta.Runner) *PackageScripts {
	p := &PackageScripts{db: db, by: map[string]formats.ScriptCarrier{}, ports: ports}
	for _, f := range fs {
		if c := formats.CapabilitiesOf(f).Scripts; c != nil {
			p.by[string(f.Descriptor().ID)] = c
		}
	}
	return p
}

// Carries reports whether the package files of a format carry scripts Quader keeps.
func (p *PackageScripts) Carries(format string) bool { return p.by[format] != nil }

// Scripts answers the scripts of one package file of a version in a repository (formats.PickScriptFile): the file at path, or the first
// without one, with the version's package files there. ok is false where the repository holds no such file.
func (p *PackageScripts) Scripts(ctx context.Context, repo formats.RepoRef, pkg, version, path string,
) (file formats.ScriptFile, files []formats.ScriptFile, list []scripttext.Script, ok bool, err error) {
	c := p.by[string(repo.Format)]
	if c == nil {
		return file, nil, nil, false, nil
	}
	var id int64
	var held []scripts.File
	if err := p.read(ctx, func(qs *q.Queries) (err error) {
		id, held, err = scripts.Files(ctx, qs, repo.ID, pkg, version)
		return err
	}); err != nil || len(held) == 0 {
		return file, nil, nil, false, err
	}
	// Outside the transaction: the format's port takes a connection of its own.
	labels, err := c.ScriptFiles(ctx, p.ports, formats.ViewVersion{ID: formats.VersionID(id), Repo: repo, Package: pkg, Version: version})
	if err != nil {
		return file, nil, nil, false, err
	}
	for _, f := range held {
		files = append(files, formats.ScriptFile{ItemID: f.ItemID, Path: f.Path, State: f.State})
	}
	if file, files, ok = formats.PickScriptFile(files, labels, path); !ok {
		return file, nil, nil, false, nil
	}
	err = p.read(ctx, func(qs *q.Queries) (err error) {
		file.State, list, err = scripts.Of(ctx, qs, file.ItemID)
		return err
	})
	return file, files, list, err == nil, err
}

func (p *PackageScripts) read(ctx context.Context, fn func(qs *q.Queries) error) error {
	return p.db.InTx(ctx, func(tx meta.Tx) error {
		qs, err := scripts.Queries(tx)
		if err != nil {
			return err
		}
		return fn(qs)
	})
}
