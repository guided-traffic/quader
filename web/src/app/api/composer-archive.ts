import { readZipEntry } from './zip-entry';

/*
 * What the screen reads of a Composer archive before it sends it (formats/composer.md R-COMPOSER-009, R-COMPOSER-025): the name and the
 * version its composer.json declares, only to address the upload at `<name>/<version>.zip` and to ask for the version where the archive
 * names none. The server reads the archive again and checks everything; nothing here refuses a file.
 */

/** The name and the version a Composer archive's composer.json declares; `version` is null where it names none. */
export interface ComposerManifest {
  readonly name: string;
  readonly version: string | null;
}

/** The largest composer.json the screen reads: the server's own bound refuses a larger one with its reason. */
const MAX_MANIFEST_BYTES = 1 << 20;

/**
 * Reads the composer.json of a zip as Composer finds it (R-COMPOSER-010): the one at the archive's root, else the one in its only
 * top-level folder, the folders macOS adds left out. `null` when the file is no zip the screen reads (`readZipEntry`), has no such
 * composer.json, or its `name` is no string.
 */
export async function readComposerManifest(file: Blob): Promise<ComposerManifest | null> {
  const bytes = await readZipEntry(file, pick, MAX_MANIFEST_BYTES);
  return bytes ? manifestOf(bytes) : null;
}

/** Composer's choice: composer.json at the root, else in the only top-level folder, `__MACOSX` and dot files left out. */
export function pick<T extends { readonly name: string }>(entries: readonly T[]): T | null {
  const root = entries.find((e) => e.name === 'composer.json');
  if (root) return root;
  const tops = new Set(
    entries.map((e) => e.name.split('/')[0] ?? '').filter((top) => top !== '' && top !== '__MACOSX' && !top.startsWith('.')),
  );
  if (tops.size !== 1) return null;
  const [top] = tops;
  return entries.find((e) => e.name === `${top}/composer.json`) ?? null;
}

function manifestOf(bytes: Uint8Array): ComposerManifest | null {
  let doc: unknown;
  try {
    doc = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    return null;
  }
  if (!doc || typeof doc !== 'object') return null;
  const { name, version } = doc as { name?: unknown; version?: unknown };
  if (typeof name !== 'string' || name.trim() === '') return null;
  const v = typeof version === 'string' ? version.trim() : '';
  // Composer reads a package's name in lower case (R-COMPOSER-003); the path's version is the one as written, which the server normalizes.
  return { name: name.trim().toLowerCase(), version: v === '' ? null : v };
}

/** The path of a version's archive in a Composer repository (R-COMPOSER-009): `acme/billing` 1.3.0 is `acme/billing/1.3.0.zip`. */
export function composerArchivePath(name: string, version: string): string {
  return `${name}/${version}.zip`;
}

/** The name and the version of an archive's path, `null` for a path of another shape. */
export function composerArchiveOf(path: string): { readonly name: string; readonly version: string } | null {
  const m = /^([^/]+\/[^/]+)\/([^/]+)\.zip$/.exec(path);
  return m ? { name: m[1]!, version: m[2]! } : null;
}
