import { PackageVersionRef } from '../../api/packages-api';
import { UpstreamDownload } from '../../api/upstream-downloads-api';
import { commitName } from '../../views/packages/commit-name';
import { MODEL_FORMAT } from '../../views/packages/model-commit';
import { fileWords } from '../blob-name';
import { storedPathWords } from '../folder-names';
import { commitTagFact, commitTagName, isCommitTag } from '../commit-tag';
import { HashFact, commitHashFact, digestFact } from '../ui/hash-details';

/*
 * What a download from an upstream names (api-and-ui.md R-UI-211, R-UI-283): one rule for the downloads panel of the top bar, for a
 * remote repository's tab Downloads with its failure reports, and for the versions of its tab Upstream and its requests. Pure functions,
 * so the rule is tested without a screen.
 */

/** A digest with its algorithm (`sha256:<hex>`): an image asked for by its digest, a file named by its digest. */
export function isDigest(value: string): boolean {
  return /^[a-z0-9]+:[0-9a-f]{32,}$/.test(value);
}

/** The words beside an image asked for by its digest, which names no tag. */
export function byDigest(): string {
  return $localize`:@@upstream-downloads.by-digest:by digest`;
}

/** A version as a list that holds no version row carries it: what the API names a commit by (R-CUR-012), absent for every other. */
export interface VersionFacts {
  readonly version: string;
  readonly refs?: readonly PackageVersionRef[] | null;
  readonly committedAt?: string | null;
}

/** A version as a person reads it, and the hash it is written as behind the row's checksums button; null for a version that is none. */
export interface VersionWords {
  readonly text: string;
  readonly hash: HashFact | null;
}

/**
 * A version of a format as a person reads it (R-UI-283): an image asked for by its digest "by digest"; an image's tag that is a git commit
 * "Commit tag" (formats/oci.md Q-OCI-356); a model's commit by the branches and tags that name it, else by the ref it was stored through,
 * else by its date, else "Commit" (Q-UI-1960); every other version as it is written.
 */
export function versionWords(format: string, v: VersionFacts): VersionWords {
  if (isDigest(v.version)) return { text: byDigest(), hash: digestFact(v.version) };
  if (format === 'oci' && isCommitTag(v.version)) return { text: commitTagName(), hash: commitTagFact(v.version) };
  if (format === MODEL_FORMAT && /^[0-9a-f]{40}$/.test(v.version)) {
    return { text: commitName(v.refs, v.committedAt, null), hash: commitHashFact(v.version) };
  }
  return { text: v.version, hash: null };
}

/** `name version` in the words of the row, for the names of its controls and the sentences of its acts; the name alone without a version. */
export function versionSubject(format: string, name: string, v: VersionFacts): string {
  return v.version === '' ? name : `${name} ${versionWords(format, v).text}`;
}

/** What a row names and the hash behind its checksums button. */
export interface DownloadSubject {
  /** What stands as the row's name: the package or image, else the file as a person knows it. */
  readonly name: string;
  /** What stands muted beside the name: the version in its words, or nothing. */
  readonly detail: string;
  /** The hash the row's version or file is written as, behind the button; null for none (R-UI-283). */
  readonly hash: HashFact | null;
}

type Named = Pick<UpstreamDownload, 'name' | 'version' | 'path' | 'refs' | 'committedAt'> & { readonly repository: Pick<UpstreamDownload['repository'], 'format'> };

/**
 * What a row of the panel names (R-UI-211): the name and the version, else the name alone (an image whose tag is not known yet), else the
 * first file of a download of no package by its name, a file named by its digest by the image it is part of ("Part of image web/app").
 */
export function subjectOf(d: Named): DownloadSubject {
  if (d.name === '') {
    const last = d.path.split('/').filter((p) => p !== '').pop() ?? d.path;
    return { name: fileWords(d.path), detail: '', hash: isDigest(last) ? digestFact(last) : null };
  }
  const v = versionWords(d.repository.format, d);
  return { name: d.name, detail: v.text, hash: v.hash };
}

/** A row's subject as one text: its name and its version in their words. */
export function subjectText(s: DownloadSubject): string {
  return s.detail === '' ? s.name : `${s.name} ${s.detail}`;
}

/** The title of a row's subject: the name with the whole version, the file's path where no digest names it. */
export function subjectTitle(d: Named): string {
  const s = subjectOf(d);
  return d.name === '' && s.hash === null ? storedPathWords(d.path, d.repository.format) : subjectText(s);
}
