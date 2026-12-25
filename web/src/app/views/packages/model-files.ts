import { PackageFile } from '../../api/packages-api';

/*
 * The files of a Hugging Face commit on its page (formats/huggingface.md R-HF-014): every file of the commit's listing, as the format's
 * metadata names them (`filePrefix`, `files`, `fileCount`), each with the stored file of the version where the remote holds it. Pure
 * functions, so the rules are tested without a screen.
 */

/** One file of a commit's listing. */
export interface ModelFileRow {
  /** Its path in the model, as the client names it (`model-q4.gguf`, `onnx/model.onnx`). */
  readonly path: string;
  /** The path as the screen shows it (`shownPath`). */
  readonly shown: string;
  readonly sizeBytes: number;
  /** Its digest: the SHA-256 of a large file's content, the git blob ID of a small one. */
  readonly digest: string;
  readonly digestKind: 'sha256' | 'git-sha1';
  /** The stored file where the remote holds it, whose address is its download; null for a file the listing names that is not stored. */
  readonly stored: PackageFile | null;
}

/** The bidirectional controls, which show a text in another order than its characters have (the set of internal/bidi, R-ARCH-005). */
const BIDI_CONTROLS = /[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/g;

/**
 * A listing's path without its bidirectional controls. An upstream's listing may name a file with one (Q-HF-184), which Quader neither
 * serves nor stores; every other path of the product holds none.
 */
function shownPath(path: string): string {
  return path.replace(BIDI_CONTROLS, '');
}

/** The files of a commit's listing and how many the listing names: the page lists the first 1,000 by path (Q-HF-39). */
export interface ModelFiles {
  readonly rows: readonly ModelFileRow[];
  readonly count: number;
}

/**
 * The files of a commit from the format's metadata, matched with the version's stored files by their path below `filePrefix`; null
 * where the metadata names no listing (another format, or a commit whose listing the remote does not hold), so the page shows the
 * stored files as every format does.
 */
export function modelFiles(
  metadata: Readonly<Record<string, unknown>> | undefined,
  stored: readonly PackageFile[],
): ModelFiles | null {
  const prefix = metadata?.['filePrefix'];
  const raw = metadata?.['files'];
  if (typeof prefix !== 'string' || !Array.isArray(raw)) return null;
  const byPath = new Map(stored.map((f) => [f.path, f]));
  const rows = raw.flatMap((e: unknown): ModelFileRow[] => {
    if (typeof e !== 'object' || e === null) return [];
    const r = e as Record<string, unknown>;
    if (typeof r['path'] !== 'string' || typeof r['digest'] !== 'string') return [];
    return [
      {
        path: r['path'],
        shown: shownPath(r['path']),
        sizeBytes: typeof r['sizeBytes'] === 'number' ? r['sizeBytes'] : 0,
        digest: r['digest'],
        digestKind: r['digestKind'] === 'sha256' ? 'sha256' : 'git-sha1',
        stored: byPath.get(prefix + r['path']) ?? null,
      },
    ];
  });
  const count = typeof metadata?.['fileCount'] === 'number' ? metadata['fileCount'] : rows.length;
  return { rows, count: Math.max(count, rows.length) };
}
