package good

import (
	"example.test/fix/internal/indexjob"
	"example.test/fix/internal/jobs"
)

var Scan = jobs.DeclareKind("scan", jobs.KindSpec{})

var (
	Verify = jobs.DeclareKind("verify", jobs.KindSpec{})
	index  = indexjob.DeclareKind("index")
)

func use() jobs.Kind { return index }
