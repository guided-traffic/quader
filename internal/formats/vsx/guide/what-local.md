A local repository holds the extensions your team publishes, for the editors your team uses. ovsx publishes a `.vsix` to it as it does to open-vsx.org, and VSCodium, code-server, Kiro, Devin Desktop and Theia install from it.

- A version is published once per target platform. The same file again is accepted, so a retried pipeline passes; another file of the same version is refused.
- A version takes effect at once: the next search and the next update check of an editor see it.
- A version carries no registry signature and is shown with **No signature**, with who uploaded it. Who may publish is decided by the repository's members and claims.
- A local repository serves your extensions alone and asks no upstream. Public extensions come from a remote repository.
