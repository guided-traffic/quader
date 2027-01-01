apk prints the status of a failed request and no body; `curl` shows the body, which carries a `code`.

| Message or answer | Cause and remedy |
|---|---|
| `UNTRUSTED signature` | The host lacks the key that signs the index: run the key step of the snippet again. After a promotion, a host that never fetched the next key fails here. apk 2.14 prints it as a warning and goes on without the repository. |
| `HTTP 401: Unauthorized` (Alpine), `wget: exited with error 8` (OpenWrt) | No credential, a revoked or expired token, or on Alpine a `machine` line of `/root/.netrc` that does not name the host of the line. |
| `HTTP 404` for `APKINDEX.tar.gz` or `Packages.adb` | No package stands in that architecture directory yet, its first build is still due, or the line names another directory than the one the packages stand in. |
| `HTTP 403` for a package | The repository's delivery rules refuse that version. Through a remote, use a virtual repository over it, whose index lists only what is delivered. |
| `HTTP 503` for a package | The package's malware check has not ended yet; apk does not retry. Run `apk add` again in a moment. |
| `HTTP 502`, `503` or `504` for a package of a virtual repository | A remote member could not be asked, and no other member lists the package. Run `apk add` again once that member's upstream answers. |
| `HTTP 502` for an index of a remote | No key of the repository's upstream keys verifies the upstream's index: the upstream changed its key, or the keys belong to another distribution. |
