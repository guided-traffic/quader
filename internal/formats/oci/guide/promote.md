Quader has no act of its own yet that copies an image into another repository: it comes with the copy of a version, for every format. Until then a client copies it through the registry, reading from the source and pushing to the target:

| Tool | Command | What it copies |
|---|---|---|
| ORAS | `oras cp -r <source> <target>` | the image with every platform, and with `-r` its referrers: signatures, SBOMs and attestations come along |
| Buildx | `docker buildx imagetools create --tag <target> <source>` | the image with every platform; its referrers stay behind |

A reference is `<host>/<project>/<repository>/<name>:<tag>`, so `<source>` and `<target>` differ in the repository and may differ in the name and the tag. The copy needs the permission to read the source and to deploy to the target, and to overwrite as well when the target's tag names another image already.
