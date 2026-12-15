A local repository is a module proxy for the modules your organization publishes: the go command reads it as it reads proxy.golang.org.

- One URL is all the go command needs: `GOPROXY={{.RegistryURL}}`.
- The go command has no publish. A pipeline zips a tag with `git archive` and sends the zip with `curl`; a person can upload it on the repository's page.
- A module version is published once: `go.sum` pins its hashes in every project that uses it. The same files again are answered `200`, other files `409`, for everybody.
- Quader reads the zip as the go command does and refuses one the go command would refuse; what the go command leaves out (another module's folder, `vendor/`) it leaves out too.
- Your modules are in no public checksum database: `GONOSUMDB` names their prefix, so the go command never asks a checksum database about them.
