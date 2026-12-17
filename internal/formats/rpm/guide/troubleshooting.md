dnf and zypper show the status and the address of a failed request, not its body; `curl -i` shows the body's line, which carries a code.

| Message or answer | Cause and remedy |
|---|---|
| `Status code: 401` | No credential in the `.repo` file (zypper: in its credential file), or a revoked or expired token. |
| `Status code: 404` for `repodata/repomd.xml` | The address names no folder with an index: the folder has no package yet, its first build is still due, or `baseurl` names the wrong folder. |
| `Signing key not found`, `Bad GPG signature` | The key file is not this repository's, or the key was rotated and the host did not fetch the key file again. Run the first line of the snippet again. |
| `repomd.xml GPG signature verification error` right after an upload | The host read `repomd.xml` while a newer index was published. Run the command again. |
| A fresh signature is refused | The host's clock trails Quader's by more than about a minute. Correct the host's time. |
| `No match for argument` on dnf5 with no other message | dnf5 skipped the repository because it could not be read. Set `skip_if_unavailable=0` to see why. |
| `403` `rpm_members_unreadable` for `repomd.xml` of a virtual repository | Its metadata are one for every caller, so reading them needs `read` without package restriction on every member. |
