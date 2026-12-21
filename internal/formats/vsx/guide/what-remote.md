A remote repository is a cache in front of an Open VSX registry, open-vsx.org or another. The first request for a `.vsix` fetches it, checks it against the upstream's SHA-256 and its signature, and stores it; later installs and updates are answered from Quader.

- A search of the editor's extensions view is asked of the upstream each time, so it finds nothing while the upstream cannot be reached. An install of an extension the repository holds works without the upstream.
- A version the upstream drops stays served once it is stored.
- The repository's delivery rules decide every extension by its ID: a blocked one is not in the gallery's answer, and an editor that reads the control manifest removes it where it is installed.
