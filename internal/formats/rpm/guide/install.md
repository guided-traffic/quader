`dnf install` reads the metadata of every repository the host has, checks their signatures and installs the highest version among them. To install one exact version, name it: `dnf install hello-1.0-1.el10`, `zypper install hello=1.0-1.el10`. A name another repository of the host also offers is decided by version; claim the names of your own packages, so that no remote's package of the same name is merged with them.

`dnf makecache --refresh` reads the metadata again before `metadata_expire` has passed.
