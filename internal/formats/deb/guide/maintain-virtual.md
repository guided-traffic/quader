### Members and what a build says about them

`GET …/index` shows the state of each suite and, in `deb.memberReleases`, the `Date` of the release each remote member contributed; the member list on the repository's page shows it with its age. A member whose date stops moving is frozen on its last verified copy: its upstream is unreachable or serves releases no key verifies, and no build fails for it.

A build that cannot merge a member keeps the previous index and says why in `reason`. A caller who does not read the repository's configuration gets the code without the member:

| Reason | Meaning and remedy |
|---|---|
| `member_unverified: <member>` | The member's stored release was not verified by a current upstream key, or the member has no keys. Set `deb.upstreamKeys` on the member; the next build fetches and verifies the release anew. |
| `member_expired: <member>` | The member's release has a `Valid-Until` that has passed. The archive must publish a new release. If it no longer changes, switch on **Accept releases past their Valid-Until** in the member's settings. |
| `member_rollback: <member>` | The member's upstream serves a release older than one Quader already took from it. The build goes on once the upstream serves a newer release. To accept the older one, take the member out of the virtual repository and add it back. If the build fails again, the member itself refuses it: a remote repository takes no release older than the newest one it verified. Only a new remote repository starts without that date. |
| `member_unavailable: <member>` | The member could not be asked and Quader has no stored copy of its release. |
| `member_invalid: <member>` | An index of this member could not be read. Choose **Rebuild all indexes** at the member, then at this repository. |
| `member_withheld: <member>` | After a restore the member's index is being built again. If it stays, the member's own index state says why. |
| `no_signing_key` | The virtual repository has no primary signing key. |

### Uploads

An upload to the virtual repository goes to its deployment target (`405` `no_deploy_target` without one) and is listed in the virtual repository's index after the target has published and the virtual build has followed.

### The key

The virtual repository has its own signing key, rotated like a local repository's. Its clients trust that key and no member's.
