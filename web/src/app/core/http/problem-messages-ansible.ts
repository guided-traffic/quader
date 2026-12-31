/**
 * The codes a publish of an Ansible Galaxy collection is refused with before its archive was read (formats/ansible.md R-ANS-007,
 * R-ANS-008, R-ANS-061), those of a signature added to a version (signatures.md R-SIG-031) and that of the search in its documentation
 * (R-ANS-036): what the dialogs Upload collection and Add signature and the tab Documentation say in the reader's language; the notice keeps the server's own sentence, which names what was refused, among its facts
 * (R-UI-216).
 */
export function describeAnsibleProblem(code: string | null): string | null {
  switch (code) {
    case 'ansible_version_exists':
      return $localize`:@@problem.ansible_version_exists:This version of the collection is published already, with other content. A version cannot change: build the collection with a new version.`;
    case 'ansible_version_tombstoned':
      return $localize`:@@problem.ansible_version_tombstoned:This version of the collection was deleted, and its number is not taken again until someone who manages the repository clears its tombstone.`;
    case 'ansible_sha256_mismatch':
      return $localize`:@@problem.ansible_sha256_mismatch:The archive that arrived is not the one that was sent. Nothing was stored; upload it again.`;
    case 'ansible_invalid_request':
      return $localize`:@@problem.ansible_invalid_request:The server could not read the upload as a collection archive.`;
    case 'invalid_query':
      // The search in a version's documentation (R-ANS-036): its field holds the bound, so only an address made by hand asks this.
      return $localize`:@@problem.invalid_query:The search text must have 2\u00a0to\u00a0512\u00a0characters.`;
    case 'shadows_remote_package':
      return $localize`:@@problem.shadows_remote_package:A remote repository serves a package of this name to the same clients. A version published here is served to them in front of the remote repository's; that needs someone who manages the repository.`;
    case 'signature_invalid':
      return $localize`:@@problem.signature_invalid:The file is not a signature of this version: Quader takes one ASCII-armored OpenPGP signature of the collection's MANIFEST.json.`;
    case 'signature_limit_reached':
      return $localize`:@@problem.signature_limit_reached:This version holds 16\u00a0signatures, the most it takes. Remove one before adding another.`;
    default:
      return null;
  }
}
