A remote repository is a cache in front of a module proxy such as proxy.golang.org. The go command reads it as it reads the upstream: `GOPROXY={{.RegistryURL}}`.

- A module's list is fresh for ten minutes by default; then Quader asks the upstream again. A zip and a `go.mod` are fetched once and never change.
- A remote of proxy.golang.org checks every module against the checksum database sum.golang.org before it stores it, and refuses one whose hash is not the database's. A remote of another proxy checks nothing until an administrator sets its checksum database.
- A remote with a checksum database passes it through to the go command, which then verifies its modules without a connection of its own to sum.golang.org. A remote without one passes none, and the go command's check fails rather than go past Quader.
- A remote takes no uploads: it answers them with `405`.
