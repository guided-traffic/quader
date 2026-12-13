package gostub

// The modules of the integration area goremote (formats/go.md R-GO-010, R-GO-011), each of one file, its go.mod.
const (
	// Hello has two releases, a pseudo-version no list names and the query master, which names its first release.
	Hello = "gostub.example/pub/hello"
	// Big's zip lives on the storage host: the proxy host answers it with a redirect.
	Big = "gostub.example/pub/big"
	// Folders's zip holds a folder entry, which a remote refuses to store.
	Folders = "gostub.example/pub/folders"
	// Gone answers 410 Gone, Broken 500.
	Gone   = "gostub.example/pub/gone"
	Broken = "gostub.example/pub/broken"
	// Pseudo is Hello's pseudo-version.
	Pseudo = "v1.0.1-0.20261201100000-0123456789ab"
)

// Corpus is the modules of the area, the same bytes in every process.
func Corpus() []Module {
	return []Module{
		{
			Path:     Hello,
			Versions: []Version{{Version: "v1.0.0"}, {Version: Pseudo, Unlisted: true}, {Version: "v1.1.0"}},
			Queries:  map[string]string{"master": "v1.0.0"},
		},
		{Path: Big, Versions: []Version{{Version: "v1.0.0", Redirect: true}}},
		{Path: Folders, Versions: []Version{{Version: "v1.0.0", Folders: true}}},
		{Path: Gone, Status: 410},
		{Path: Broken, Status: 500},
	}
}
