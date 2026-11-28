// Package dist is the documentation site's styles, script and fonts as the binary embeds them (R-API-054): `npm run build:embed`
// in web/ builds the project docs (web/src/docs) and copies its hashed files here, which git ignores and release builds pick
// up. Without them, in a binary built without the web build, the site's pages load no stylesheet and no script.
package dist

import (
	"embed"
	"io/fs"
)

//go:embed all:*
var files embed.FS

// FS is the build, rooted as the files below /docs/_/.
func FS() fs.FS { return files }
