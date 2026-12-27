`conan remove` needs delete on the repository; each revision goes to the trash can, where it can be restored with its old time:

```sh
conan remove "acme-hello/1.0.0" -r {{registryname .Key}} -c              # the version with every revision and binary
conan remove "acme-hello/1.0.0#<revision>" -r {{registryname .Key}} -c   # one recipe revision with its binaries
conan remove "acme-hello/1.0.0:*" -r {{registryname .Key}} -c            # every binary of the newest recipe revision
```

The next older revision is the latest again. A cleanup rule can keep the newest revisions of each version and delete the older ones by itself. A recipe deprecates itself with `deprecated` in its `conanfile.py`, which the version's page shows.{{if eq .Class "virtual"}} Through a virtual repository a removal goes to its deployment target.{{end}}
