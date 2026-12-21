A lockfile pins each recipe with its revision and the revision's time, as Quader states it:

```sh
conan lock create . -r {{registryname .Key}}
conan install . -r {{registryname .Key}} --lockfile=conan.lock
```

A revision's time never changes in Quader, so a lockfile made today reads the same pin tomorrow, also after newer revisions were uploaded.{{if eq .Class "virtual"}} The virtual repository lists the revisions of every member, so the pinned one is found wherever it is.{{end}} conan pins no binary: the install takes the latest binary of the pinned revision. No token is written into the lockfile.
