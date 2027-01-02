/** An item that holds a stored blob: its project, its repository's key and its path. */
export interface BlobHolder {
  readonly project: string;
  readonly repository: string;
  readonly path: string;
}

/** A file the screen cannot name: one the reader may not see, or that no item holds any more; its SHA-256 behind the button (R-UI-283). */
export function aFile(): string {
  return $localize`:@@blob.a-file:A file`;
}

/** The name of the checksums button of a file the screen cannot name. */
export function aFileChecksums(): string {
  return $localize`:@@blob.a-file.checksums:Checksums of the file`;
}

/**
 * The path of a gem's file at a content address in a RubyGems repository; another repository's own files keep their
 * names, and so does `acme-20251224.gem`, whose digits are its version. */
const GEM_FILE = /^(?:gems|quick\/Marshal\.4\.8)\/[^/]+-\d[0-9A-Za-z.]*-[0-9a-f]{8,64}\.gem(?:spec\.rz)?$/;

/** The content address at the end of a .gem's name, or of the .rz beside it: `acme-1.0-a6fa4896.gem` (formats/rubygems.md R-GEMS-003). */
const GEM_ADDRESS = /-[0-9a-f]{8,64}(\.gem(?:spec\.rz)?)$/;

/**
 * A folder of a Conan repository at or below a recipe's version, by the stored path of formats/conan.md:
 * `<name>/<version>[/<user>[/<channel>[/<rrev>[/export|/package[/<pkgid>[/<prev>]]]]]]`, the revisions and the package's ID by their
 * hashes, `_` for no user and channel. A file below them, and any other path, does not match.
 */
const CONAN_FOLDER =
  /^([^/]+)\/([^/]+)(?:\/([^/]+)(?:\/([^/]+)(?:\/[0-9a-f]{32}(?:[0-9a-f]{8})?(?:\/export|\/package(?:(\/[0-9a-f]{40})(?:\/[0-9a-f]{32})?)?)?)?)?)?$/;

/** A Conan folder by what a person knows: the recipe and its version, "acme/1.0.0@team/stable", or "Package of acme/1.0.0"; null for another path. */
function conanFolder(path: string): string | null {
  const folder = CONAN_FOLDER.exec(path);
  if (!folder) return null;
  const [, name, version, user, channel, binary] = folder;
  const owner = [user, channel].filter((p) => p && p !== '_').join('/');
  const recipe = `${name}/${version}${owner && `@${owner}`}`;
  return binary ? $localize`:@@blob.conan-package:Package of ${recipe}:recipe:` : recipe;
}

/** A manifest or a part of an image, or of an Ollama model, by its stored path (formats/oci.md R-OCI-007, formats/ollama.md R-OLL-005). */
const IMAGE_FILE = /^.+\/_(manifests|blobs)\/sha256:[0-9a-f]{64}$/;

/** Whether a path names a file an image or a model stores by its digest, which a screen names by what it is of ({@link fileTitle}). */
export function isImageFile(path: string): boolean {
  return IMAGE_FILE.test(path);
}

/**
 * A file's name outside its version (R-UI-283, Q-UI-2625): the last part of its path; a file whose upstream names it by a content address,
 * which the API gives a `label`, without the address and with what it is built for: "acme-1.0.gem, arm64-darwin, Ruby 4.0". The real name
 * is a detail of the file ({@link realName}). An image's manifest by the tags its `label` names, "Manifest of 1.4.0, latest", or by the tag
 * of its index and its platform; one without a label, and a layer or a config, by its image (Q-UI-158560, {@link fileWords}). With the repository's `format`, a folder of a Conan repository by its recipe and version,
 * "acme/1.0.0", or as "Package of acme/1.0.0" (Q-UI-142700): its last part is a revision's or a package's hash. What tells it from the
 * folders beside it is its `label` then, "Package of acme/1.0.0, Linux · x86_64" (folder-names.ts, Q-UI-143390).
 */
export function fileTitle(path: string, label?: string | null, format?: string): string {
  const conan = format === 'conan' ? conanFolder(path) : null;
  if (conan) return label ? `${conan}, ${label}` : conan;
  const image = IMAGE_FILE.exec(path);
  if (image) return label && image[1] === 'manifests' ? $localize`:@@blob.image-manifest-of:Manifest of ${label}:names:` : fileWords(path);
  const last = path.split('/').filter((p) => p !== '').pop() ?? path;
  return label ? `${last.replace(GEM_ADDRESS, '$1')}, ${label}` : last;
}

/**
 * A file's name as a person knows it (R-UI-283): the last part of its path; a file named by its digest by the image it belongs to, an
 * image's manifest (`<image>/_manifests/sha256:<hex>`) as "Manifest of image web/app", a layer or its config
 * (`<image>/_blobs/sha256:<hex>`) as "Part of image web/app"; a gem's file named by a content address, where the answer carries no label
 * of it, as "acme-1.0.gem, built for one Ruby version" (Q-UI-2625).
 */
export function fileWords(path: string): string {
  const parts = path.split('/').filter((p) => p !== '');
  const last = parts[parts.length - 1] ?? path;
  if (GEM_FILE.test(path)) {
    const gem = last.replace(GEM_ADDRESS, '$1');
    return $localize`:@@blob.one-ruby:${gem}:file:, built for one Ruby version`;
  }
  if (!/^sha256:[0-9a-f]{64}$/.test(last)) return last;
  const image = parts.slice(0, Math.max(0, parts.length - 2)).join('/');
  if (image === '') return aFile();
  return parts[parts.length - 2] === '_manifests'
    ? $localize`:@@blob.image-manifest:Manifest of image ${image}:image:`
    : $localize`:@@blob.image-part:Part of image ${image}:image:`;
}

/**
 * A path as a screen names it: the path itself, or for a file named by its digest (an image's layer, config or manifest) the image it
 * is part of, "Part of image platform/checkout-service", and for a gem's file named by a content address the words of
 * {@link fileWords} (R-UI-283); the link still opens the file, and the digest is a detail of it.
 */
export function pathWords(path: string): string {
  const last = path.slice(path.lastIndexOf('/') + 1);
  return /^sha256:[0-9a-f]{64}$/.test(last) || GEM_FILE.test(path) ? fileWords(path) : path;
}

/**
 * A file's whole path for a line that names it: its folder and {@link fileTitle} where the answer labels it, an image's file by its title
 * alone, whose folder says nothing more; else {@link pathWords}.
 */
export function pathTitle(path: string, label?: string | null): string {
  if (isImageFile(path)) return fileTitle(path, label);
  return label ? path.slice(0, path.lastIndexOf('/') + 1) + fileTitle(path, label) : pathWords(path);
}

/**
 * A stored blob named as a person knows it, never by its digest (R-UI-283): by the first item that holds it and its repository,
 * "inventory-0.3.0.tgz in web/npm-local", "Part of image web/app in web/docker-local"; a blob no item holds is "A blob no artifact
 * holds". The digest stands behind the screen's checksums button.
 */
export function blobName(holder: BlobHolder | null | undefined): string {
  if (!holder) return $localize`:@@blob.unheld:A blob no artifact holds`;
  const file = fileWords(holder.path);
  const repository = `${holder.project}/${holder.repository}`;
  return $localize`:@@blob.held:${file}:file: in ${repository}:repository:`;
}
