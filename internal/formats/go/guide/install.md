`go get <module>@<version>` adds a module to `go.mod`; without `@<version>` it takes the newest release. `go mod download` fetches what `go.mod` names, and `go list -m -versions <module>` lists the versions the repository serves.

A version's page names its `go get` line. Its hashes stand in its details: they are the lines `go.sum` records, and the go command checks every download against them.

A retracted version (a `retract` line in a later version's `go.mod`) is still served and taken when named; `go get` passes over it otherwise. A deprecated module carries its `// Deprecated:` text, which `go list -m -u` prints. Quader marks both on the module's pages.
