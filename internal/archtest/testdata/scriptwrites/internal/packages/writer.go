package packages

import (
	"example.test/fix/internal/meta/postgres/q"
	"example.test/fix/internal/packages/scripts"
)

func SetScripts(qs *q.Queries) { scripts.Put(qs) }
