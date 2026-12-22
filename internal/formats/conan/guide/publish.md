`conan create .` builds the recipe into conan's cache; `conan upload` sends the recipe and its binaries:

```sh
conan upload "acme-hello/1.0.0" -r {{registryname .Key}} -c
```

conan sends each revision file by file and its manifest last; Quader checks the revision when the manifest arrives and refuses one whose files are not what the manifest says. An upload that stopped half-way completes when run again. A revision conan finds on the remote already is skipped.{{if eq .Class "virtual"}} The virtual repository passes the upload to its deployment target. A revision a remote member already lists is skipped by conan as "already in server": upload it to the local repository's own URL, or use **Copy to…**.{{end}}

There is no upload on the page: conan writes the revision's files and their hashes itself.
