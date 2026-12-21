A local repository holds the Conan recipes and binaries your team uploads with `conan upload`, at the remote URL `{{trimslash .RegistryURL}}`. Conan 2 reads it; Conan 1 is not served.

- A recipe revision is complete when its manifest arrives, after its other files. Quader then checks the whole revision: the revision is the hash of its manifest, every file in the archives is named in the manifest, and a binary's package ID is the hash of its `conaninfo.txt`. Until then nothing of it is listed.
- A complete revision never changes. New content is a new revision; the same files again are accepted, so a retried CI job passes. Files below `metadata/` may be added later.
- A local repository serves your recipes alone. For ConanCenter's recipes through Quader as well, use {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository with this one and a remote of ConanCenter among its members{{end}}.
