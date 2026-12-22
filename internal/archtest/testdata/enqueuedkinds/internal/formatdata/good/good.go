package good

import (
	"example.test/fix/internal/formatdata/indexjob"
	j "example.test/fix/internal/jobs"
)

const (
	ScanKind  = "scan"
	IndexKind = "good-index"
)

var (
	scan  = j.DeclareKind(ScanKind, j.KindSpec{})
	index = indexjob.DeclareKind(IndexKind)
)

func enqueue() {
	j.EnqueueTx(scan, j.EnqueueSpec{Kind: ScanKind})
	j.EnqueueTx(index, indexjob.Enqueue(IndexKind))
	j.EnqueueTx(scan, j.EnqueueSpec{DedupKey: "no kind"})
}
