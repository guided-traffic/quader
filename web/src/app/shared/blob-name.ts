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
 * A file's name as a person knows it (R-UI-283): the last part of its path; a file named by its digest by the image it belongs to, an
 * image's manifest (`<image>/_manifests/sha256:<hex>`) as "Manifest of image web/app", a layer or its config
 * (`<image>/_blobs/sha256:<hex>`) as "Part of image web/app".
 */
export function fileWords(path: string): string {
  const parts = path.split('/').filter((p) => p !== '');
  const last = parts[parts.length - 1] ?? path;
  if (!/^sha256:[0-9a-f]{64}$/.test(last)) return last;
  const image = parts.slice(0, Math.max(0, parts.length - 2)).join('/');
  if (image === '') return aFile();
  return parts[parts.length - 2] === '_manifests'
    ? $localize`:@@blob.image-manifest:Manifest of image ${image}:image:`
    : $localize`:@@blob.image-part:Part of image ${image}:image:`;
}

/**
 * A path as a screen names it: the path itself, or for a file named by its digest (an image's layer, config or manifest) the image it
 * is part of, "Part of image platform/checkout-service" (R-UI-283); the link still opens the file, and the digest is a detail of it.
 */
export function pathWords(path: string): string {
  const last = path.slice(path.lastIndexOf('/') + 1);
  return /^sha256:[0-9a-f]{64}$/.test(last) ? fileWords(path) : path;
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
