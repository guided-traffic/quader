/*
 * What the screen reads of an npm package tarball before it sends it (formats/npm.md R-NPM-036, api-and-ui.md Q-UI-1879): the name and
 * the version its package.json declares, only to address the upload at the tarball's path, `<name>/-/<basename>-<version>.tgz`. The
 * server reads the tarball again and checks everything; nothing here refuses a file.
 */

import { readTopEntry } from './tar-gz';

/** The name and the version a tarball's package.json declares, cleaned as npm cleans them. */
export interface NpmTarballManifest {
  readonly name: string;
  readonly version: string;
}

/** The largest package.json the screen reads: the server's own limit refuses a larger one with its reason. */
const MAX_MANIFEST_BYTES = 1 << 20;

/**
 * Reads the package.json of a `.tgz` as npm pack writes one: a tar archive, compressed or not, whose entries share one first path
 * component, `package/` by custom. `null` when the file is no such archive, has no package.json at the top of that component, or its
 * name or version is no string: the upload then goes to a path the server corrects or refuses with the reason.
 */
export async function readNpmManifest(file: Blob): Promise<NpmTarballManifest | null> {
  const bytes = await readTopEntry(file, 'package.json', MAX_MANIFEST_BYTES);
  return bytes ? manifestOf(bytes) : null;
}

/** The path of a version's tarball in an npm repository (PKG-NPM-018): `@acme/ui` 1.3.0 is `@acme/ui/-/ui-1.3.0.tgz`. */
export function npmTarballPath(name: string, version: string): string {
  return `${name}/-/${name.split('/').pop()}-${version}.tgz`;
}

/** The name and the version of a tarball's path, `null` for a path of another shape. */
export function npmTarballOf(path: string): NpmTarballManifest | null {
  const at = path.indexOf('/-/');
  if (at <= 0 || !path.endsWith('.tgz')) return null;
  const name = path.slice(0, at);
  const prefix = `${name.split('/').pop()}-`;
  const file = path.slice(at + 3, -'.tgz'.length);
  if (!file.startsWith(prefix) || file.length === prefix.length) return null;
  return { name, version: file.slice(prefix.length) };
}

function manifestOf(bytes: Uint8Array): NpmTarballManifest | null {
  let doc: unknown;
  try {
    doc = JSON.parse(new TextDecoder().decode(bytes));
  } catch {
    return null;
  }
  if (!doc || typeof doc !== 'object') return null;
  const { name, version } = doc as { name?: unknown; version?: unknown };
  if (typeof name !== 'string' || typeof version !== 'string') return null;
  // npm's own cleaning (normalize-package-data, semver's clean): the name trimmed, the version without spaces and a leading `v` or `=`.
  return { name: name.trim(), version: version.trim().replace(/^[=v\s]+/, '') };
}

