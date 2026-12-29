package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the tables of 00400_item_scripts (api-and-ui.md R-UI-221, R-BAK-004): data. A format that reads its package files as
// they are stored keeps the scripts nowhere else, so an installation restored without them would say for good that they are being read.
func init() {
	tables.Register("item_script_reads", tables.Data, tables.Options{})
	tables.Register("item_scripts", tables.Data, tables.Options{})
}
