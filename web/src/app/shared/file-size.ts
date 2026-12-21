import { formatSize } from '../features/packages/format-size';
import { Figure } from './ui/figure';

/** The size of the file whose name stands before it, "3.4 MiB", with the sentence that says so (R-UI-300). */
export function fileSize(bytes: number): Figure {
  const size = formatSize(bytes);
  return { text: size, tip: $localize`:@@file.size.tip:Size of the file: ${size}:size:` };
}

/**
 * The column help of a list of files whose size stands under its name, muted: said once for the list, so that no row's size is a tab stop
 * of its own (R-UI-300, Q-UI-2552).
 */
export function fileSizeHelp(): string {
  return $localize`:@@file.size.help:Under each name stands the size of the file.`;
}

/** The column help of a list of versions, as `fileSizeHelp`: a tag's size is its image's, a version's that of its files. */
export function versionSizeHelp(): string {
  return $localize`:@@version.size.help:Under each entry stands its size in this repository.`;
}
