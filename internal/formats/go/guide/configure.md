`go env -w` keeps a setting for every project of your user:

- `go env -w GOPROXY={{.RegistryURL}}` sends every module request to this repository, and nowhere else.{{if ne .Class "remote"}}
- `go env -w GONOSUMDB=<prefixes>` names the prefixes of your organization's modules, comma-separated. The go command checks every other module against the public checksum database; yours are in none, and without this line it fails on them and tells sum.golang.org their paths.{{end}}

Left out on purpose:

- **Credentials in the `GOPROXY` URL**: they would stand in `go env`, in shell histories and in CI logs. The token goes into `~/.netrc`.
- **`GOPRIVATE`**: it also sets `GONOPROXY`, which makes the go command fetch those modules from their version control, past Quader.
- **`,direct`**: a module no member holds would come from its version control, past Quader's rules and scans.
- **`GOSUMDB=off`**: it turns the check off for every module, the public ones too.
- **`GOFLAGS=-mod=mod`**: it decides whether the go command may change `go.mod`, not where modules come from.

In CI, set them as variables of the job (`GOPROXY: {{.RegistryURL}}`) in place of `go env -w`.
