package scripts

import "example.test/fix/internal/meta/postgres/q"

func Put(qs *q.Queries) {
	qs.ItemScriptsMark()
	qs.ItemScriptsPut()
}

func Beside(qs *q.Queries, own func()) {
	qs.ItemScriptsHold()
	own()
	Put(qs)
}
