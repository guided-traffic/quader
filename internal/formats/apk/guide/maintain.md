### Delete a package

Deleting a package file removes it from its directory's indexes at the next build; `apk add` then no longer finds that version. The file goes to the trash can and comes back with its restore.

### Rotate the key

The repository's settings show its key. To change it, create a next key: from the next build both keys sign every index. Run the key step of the snippet again on every host, then promote the next key; a host that holds only the old key fails `apk update` from then on, and Quader cannot tell which hosts fetched the new file.
