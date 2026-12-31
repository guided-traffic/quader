import { HashFact, digestFact } from './ui/hash-details';
import { TimeOptions, formatTime, isToday, stampSentence } from './time-format';

/*
 * An image's tag that is a hash is a detail, not a name (R-UI-283, formats/oci.md Q-OCI-356): a pipeline that tags each build with its
 * git commit gives tags no person reads as a version. The rule is the server's catalogue's (internal/formats/oci/commit_tag.go), applied
 * here to the tags the package screens list; one table of tags holds both to it (testdata/commit-tags.json beside it). Pure functions, so
 * the rule is tested without a screen.
 */

/**
 * Whether a tag is a hash: wholly 7 to 64 lowercase hexadecimal digits with at least one digit and one letter, a git commit short or
 * whole or a SHA-256, or `sha-` and 7 to 64 such digits, whatever they are (what docker/metadata-action writes). A hash inside another
 * name (`v1.2-abc1234`, `main-1a2b3c4`), a number (`20261219`) and a word (`deadbeef`) are names.
 */
export function isCommitTag(tag: string): boolean {
  return /^(?:sha-|(?=[0-9a-f]*[0-9])(?=[0-9a-f]*[a-f]))[0-9a-f]{7,64}$/.test(tag);
}

/** An image's tags split in the order given: the names a person reads, and the tags that are a hash. */
export function splitCommitTags(tags: readonly string[]): { readonly named: readonly string[]; readonly commits: readonly string[] } {
  return { named: tags.filter((t) => !isCommitTag(t)), commits: tags.filter(isCommitTag) };
}

/** Whether a name names an image, by its leading tag and its other tags; one only commit tags name is a build without a name (Q-UI-2395). */
export function hasNamedTag(row: { readonly version: string; readonly aliases?: readonly string[] | null }): boolean {
  return splitCommitTags([row.version, ...(row.aliases ?? [])]).named.length > 0;
}

/** A tag that is a hash as a fact of a detail card (`<quader-hash-details>`), whole, with its copy action. */
export function commitTagFact(tag: string): HashFact {
  return { label: $localize`:@@hash.commit-tag:Commit tag`, value: tag, copyLabel: $localize`:@@hash.copy-commit-tag:Copy commit tag` };
}

/**
 * The name of an image whose tag is a hash, where nothing else names it: "Commit tag from 19.12.2026 10:00" with the time it was pushed or
 * fetched in the reader's form, to the minute, "Commit tag from today 10:00" on the reader's today (German "Commit-Tag vom 19.12.2026
 * 10:00", "Commit-Tag von heute 10:00 Uhr", Q-UI-2418; today's word cased by the words before it, Q-UI-2419); "Commit tag" without one
 * (a row whose time stands under it). `options` name the form, the language, the zone and the time it is now, the reader's and the
 * clock's by default.
 */
export function commitTagName(at?: string | null, options: Pick<TimeOptions, 'format' | 'locale' | 'zone' | 'now'> = {}): string {
  if (formatTime(at, { ...options, part: 'stamp' }) === '') return $localize`:@@pkg.commit-tag.plain:Commit tag`;
  const now = options.now ?? Date.now();
  const today = isToday(at, { zone: options.zone, now });
  return stampSentence(
    at,
    (time) => (today ? $localize`:@@pkg.commit-tag.today:Commit tag from ${time}:today:` : $localize`:@@pkg.commit-tag.of:Commit tag from ${time}:date:`),
    { ...options, now },
  );
}

/** The label of the button that opens an image's commit tags: "Commit tags of portal/web". */
export function commitTagsOf(name: string): string {
  return $localize`:@@hash.commit-tags.of:Commit tags of ${name}:name:`;
}

/** An image's row: its leading tag, its other tags and its manifest's digest. */
interface ImageRow {
  readonly version: string;
  readonly aliases?: readonly string[] | null;
}

const hashesOf = new WeakMap<ImageRow, readonly HashFact[]>();

/**
 * The hashes of an image's row for its checksums button (Q-UI-1959): its manifest's digest, then its commit tags, each whole with its copy
 * action. One array per row, so that a screen that asks again within a check gets the same one.
 */
export function imageHashes(row: ImageRow, digest: string | null | undefined): readonly HashFact[] {
  let hashes = hashesOf.get(row);
  if (!hashes) {
    hashes = [...(digest ? [digestFact(digest)] : []), ...splitCommitTags([row.version, ...(row.aliases ?? [])]).commits.map(commitTagFact)];
    hashesOf.set(row, hashes);
  }
  return hashes;
}

/** What names an image's row: its first tag that is a name, else "Commit tag". */
export function imageTitle(row: ImageRow): string {
  return splitCommitTags([row.version, ...(row.aliases ?? [])]).named[0] ?? commitTagName();
}
