package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00214_file_search (api-and-ui.md Q-API-500): data. search_words holds the words of the names of files and
// packages that the similar rung of a search matches first; its triggers keep it in step with every writer, and a restore, which loads
// with the user triggers off, loads it as the snapshot held it.
func init() {
	tables.Register("search_words", tables.Data, tables.Options{})
}
