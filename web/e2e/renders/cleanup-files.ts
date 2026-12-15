import { mainProject } from './seed';
import { npmRule } from './cleanup';

/*
 * A package's files under Files carry their version's cleanup mark (storage.md Q-STOR-803, api-and-ui.md H-3689, Q-UI-2153): the rule
 * stale-versions of the cleanup seed marks the older versions of @acme/build-helpers in npm-internal, so its tarball of 2.2.0 shows the
 * badge as a link to the version on its page and in its folder. Nothing is seeded here: the screens read what seedCleanup marked.
 */

/** The marked version whose tarball the screens show. */
export const markedTarball = { version: '2.2.0', folder: `${npmRule.package}/-` } as const;

/** The folder of the package's tarballs under the repository's Files. */
export const markedFolderPath = `/ui/projects/${mainProject}/repositories/${npmRule.repository}/files/${markedTarball.folder}`;

/** The page of the marked version's tarball. */
export const markedFilePath = `${markedFolderPath}/${npmRule.package.split('/').pop()}-${markedTarball.version}.tgz`;
