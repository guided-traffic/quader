### Delete a package

`DELETE` of a package's path removes it; the folder's next index no longer lists it. It goes to the trash can and can be restored.

### Groups, modules and advisories

A folder's `comps.xml`, `modules.yaml` and `updateinfo.xml` are uploaded by `PUT` to `<folder>/comps.xml` and so on, and listed in its index as groups, module streams and advisories. `DELETE` removes one.

### Signing keys

The repository signs with its primary key alone. To change it, create a next key: the key file then serves both keys. Every host fetches the key file again with the first line of the snippet, then the next key is promoted and signs. A host that still holds only the old key fails with `Signing key not found` (dnf 4.20, dnf5) or `Bad GPG signature` (older dnf) until it fetches the key file.

### The folder depth

A change of **Folder depth** is taken when every package lies at least as deep as the new depth. The index of every new folder is built at once, the old folders stay served for a while; change `baseurl` of every host to the new folders.
