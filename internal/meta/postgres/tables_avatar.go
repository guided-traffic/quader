package postgres

import "github.com/guided-traffic/quader/internal/backup/tables"

// Registration of the table of 00352_avatars (R-API-055, R-BAK-004, Q-API-625):
//
//   - avatars: data. The rows name the picture of a user, a project or a repository, the source and the icon; the blobs they reference
//     travel with them like the blobs of any other reference, and a restore brings the pictures back.
func init() {
	tables.Register("avatars", tables.Data, tables.Options{})
}
