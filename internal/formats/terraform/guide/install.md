Run `init` in the directory of the configuration. The client asks the registry for the module's versions, picks the newest one the `version` constraint allows, asks for its download address and fetches the archive from there. A pre-release is chosen only when the constraint names it exactly.

`init` writes no hash of a module into `.terraform.lock.hcl`: pin a module by an exact `version` where every run must install the same bytes. A version is never replaced in this repository, so the same number always installs the same archive.
