package good

import (
	"example.test/fix/internal/meta/postgres/q"
	"example.test/fix/internal/packages/scripts"
)

// Put is another package's function of the name.
func Put() {}

func job(qs *q.Queries) { scripts.Beside(qs, Put) }
