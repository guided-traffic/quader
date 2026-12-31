package terraform

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
)

// runCases are what applying a module runs (check 11, R-UI-221, R-TF-022): the provisioners of its resources and of its submodules', not
// those of an example. A provider and a module whose .tf files were not read say nothing.
func runCases() []formattest.RunCase {
	declares := func(provisioners ...string) *rows.Interface { return &rows.Interface{Provisioners: provisioners} }
	of := func(name string, class formats.Class, v rows.Version, want ...string) formattest.RunCase {
		m := newMem()
		v.RepoID, v.Name, v.Version = 7, "acme/network/aws", "1.0.0"
		if err := m.PutVersion(context.Background(), nil, v); err != nil {
			panic(err)
		}
		c := formattest.RunCase{
			Name: name, Ports: memPorts{m},
			Version: formats.ViewVersion{ID: 1, Repo: formats.RepoRef{ID: 7, Class: class}, Package: v.Name, Version: v.Version},
		}
		if len(want) > 0 {
			c.Want = []formats.Run{{Kind: formats.RunProvisioners, Names: want}}
		}
		return c
	}
	views := []rows.ModuleView{
		{Path: "examples/basic", Interface: declares("chef")}, {Path: "modules/a", Interface: declares("file", "local-exec")}, {Path: "modules/b"},
	}
	return []formattest.RunCase{
		of("the module's own", formats.Local, rows.Version{Kind: rows.KindModule, Interface: declares("local-exec")}, "local-exec"),
		of("a submodule's beside them, in a remote", formats.Remote,
			rows.Version{Kind: rows.KindModule, Interface: declares("local-exec", "remote-exec"), Views: views}, "file", "local-exec", "remote-exec"),
		of("an example's alone", formats.Local, rows.Version{Kind: rows.KindModule, Interface: declares(), Views: views[:1]}),
		of("files that were not read", formats.Remote, rows.Version{Kind: rows.KindModule}),
		of("a provider", formats.Local, rows.Version{Kind: rows.KindProvider}),
	}
}
