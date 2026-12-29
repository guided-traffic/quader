package bad

import (
	"example.test/fix/internal/meta/postgres/q"
	"example.test/fix/internal/packages/scripts"
)

func job(qs *q.Queries) { scripts.Put(qs) }

func statement(qs *q.Queries) { qs.ItemScriptsMark() }
