After the key and the line are in place, `apk update` fetches the index of every architecture directory the lines name and checks its signature, and `apk add` installs from it. To install one exact version, name it: `apk add hello=1.0-r0`.

apk installs the highest version among all of its repositories, so a package name that another line also offers is decided by version, not by the order of the lines. Claim the names of your own packages, so that no remote repository's package of the same name is merged with them.
