package gostub

// The modules of the integration area goremote (formats/go.md R-GO-010, R-GO-011), each of one file, its go.mod.
const (
	// Hello has two releases, a pseudo-version no list names and the query master, which names its first release.
	Hello = "gostub.example/pub/hello"
	// Big's zip lives on the storage host: the proxy host answers it with a redirect.
	Big = "gostub.example/pub/big"
	// Vendored's zip holds a vendored package and a folder entry, which a publish leaves out and a remote stores as they came.
	Vendored = "gostub.example/pub/vendored"
	// Gone answers 410 Gone, Broken 500.
	Gone   = "gostub.example/pub/gone"
	Broken = "gostub.example/pub/broken"
	// Pseudo is Hello's pseudo-version.
	Pseudo = "v1.0.1-0.20261201100000-0123456789ab"
	// The modules of the checksum database's tests (sumdb.go): Summed has two versions the database holds, Lie one it records with other
	// hashes, Streamed one like Lie whose zip of 96 KiB streams, Unsummed one it does not hold, Secret one below the private prefix
	// Private.
	Summed   = "gostub.example/pub/summed"
	Lie      = "gostub.example/pub/lie"
	Streamed = "gostub.example/pub/streamed"
	Unsummed = "gostub.example/pub/unsummed"
	Private  = "gostub.example/private"
	Secret   = Private + "/secret"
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
		{Path: Vendored, Versions: []Version{{Version: "v1.0.0", Vendored: true}}},
		{Path: Summed, Versions: []Version{{Version: "v1.0.0"}, {Version: "v1.1.0"}}},
		{Path: Lie, Versions: []Version{{Version: "v1.0.0", SumLie: true}}},
		{Path: Streamed, Versions: []Version{{Version: "v1.0.0", SumLie: true, Pad: 96 << 10}}},
		{Path: Unsummed, Versions: []Version{{Version: "v1.0.0", NotInSumDB: true}}},
		{Path: Secret, Versions: []Version{{Version: "v1.0.0"}}},
		{Path: Gone, Status: 410},
		{Path: Broken, Status: 500},
	}
}
