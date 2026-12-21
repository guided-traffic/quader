import { Injectable, forwardRef, inject } from '@angular/core';
import { encodePath } from './refs';
import { readTopEntry } from './tar-gz';
import { ScreenPublish, TransferOptions, UploadTransfer } from './upload-transfer';
import { readZipEntry } from './zip-entry';

/*
 * The screens' upload of an R package file (formats/cran.md R-CRAN-013, Q-CRAN-16, Q-CRAN-62): the file's DESCRIPTION read in the browser,
 * the path R reads it at proposed from its Package, Version and Built, and the deploy through /files/ at that path. The server reads the
 * file again and holds it to the path (422 cran_wrong_path with the path that fits), so nothing here refuses a file the server takes.
 */

/** What the screen read of a package file's DESCRIPTION: its name, its version, and the R version and platform of a binary's Built. */
export interface CranFacts {
  readonly name: string;
  readonly version: string;
  /** The binary's Built, null for a source package. */
  readonly built: { readonly minor: string; readonly platform: string } | null;
}

/** The kinds of package file R reads (R-CRAN-004), each in its own tree of the repository (R-CRAN-002). */
export type CranKind = 'source' | 'windows' | 'macos' | 'custom';

/** What the path of an upload needs: the kind, the name and version, and the parts of a binary's directory. */
export interface CranTarget {
  readonly kind: CranKind;
  readonly name: string;
  readonly version: string;
  /** The R version a binary was built for, `4.6`; unused for a source package. */
  readonly minor: string;
  /** The build of a macOS binary (`sonoma-arm64`) or of an R 4.6 binary of another system (`noble-x86_64`). */
  readonly build: string;
  /** The system of an R 4.6 binary of another system than Windows and macOS (`linux`). */
  readonly system: string;
  /** The file's own name, which an R 4.6 binary of another system keeps (`<pkg>_<ver>_R_<platform>.tar.xz`). */
  readonly file: string;
}

/** The media type a package file is stored with (internal/formats/cran, `MediaType`): R names none. */
export const CRAN_MEDIA_TYPE = 'application/octet-stream';

/** The largest DESCRIPTION the screen reads: the server's own bound (1 MiB) refuses a larger one with its reason. */
const MAX_DESCRIPTION = 1 << 20;

/** The R version an R 4.6 binary the screen cannot read is proposed for: the release R's own tools build for today. */
export const CURRENT_R = '4.6';

@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCranApi) })
export abstract class CranApi {
  /**
   * The screens' upload of a package file at its path (R-CRAN-013): `POST …/upload-tokens` issues the caller's token of five minutes for
   * this repository, and the file goes with it as the raw body to `<path>` under the repository's `/files/` address, where the server runs
   * every check of the client's upload. The token is revoked once the upload answered, and is never shown, logged, stored or put into an
   * address. A refusal rejects with the `ApiError` of the files API's problem.
   */
  abstract publish(ref: string, file: File, path: string, options?: TransferOptions): Promise<string>;
}

@Injectable()
export class HttpCranApi extends CranApi {
  private readonly transfer = inject(UploadTransfer);
  private readonly tokens = inject(ScreenPublish);

  override async publish(ref: string, file: File, path: string, options: TransferOptions = {}): Promise<string> {
    const issued = await this.tokens.issue(ref);
    try {
      await this.transfer.sendForAnswer(
        'PUT',
        `${issued.publishPath}${encodePath(path)}`,
        file,
        { 'Content-Type': CRAN_MEDIA_TYPE, Authorization: `Bearer ${issued.token}` },
        options,
      );
      return path;
    } finally {
      // The token served one upload: it is revoked once it answered, failed or was cancelled (Q-ANS-140).
      this.tokens.revoke(issued);
    }
  }
}

/**
 * The kind of a package file by its name (R-CRAN-004): a `.tar.gz` is a source package unless its DESCRIPTION has Built, a `.zip` a
 * Windows binary, a `.tgz` a macOS binary, a `.tar.xz`, `.tar.bz2` or `.tar.zst` an R 4.6 binary of another system; null for another name.
 */
export function cranKind(file: string, facts: CranFacts | null): CranKind | null {
  if (/.\.tar\.gz$/.test(file)) return facts?.built ? 'custom' : 'source';
  if (/.\.zip$/.test(file)) return 'windows';
  if (/.\.tgz$/.test(file)) return 'macos';
  if (/.\.tar\.(?:xz|bz2|zst|zstd)$/.test(file)) return 'custom';
  return null;
}

/**
 * Reads the DESCRIPTION of a package file in the browser (Q-CRAN-62): `<pkg>/DESCRIPTION` of a gzip tar (`.tar.gz`, `.tgz`) or of a zip.
 * null for an archive the browser does not decompress (xz, bzip2, Zstandard), a file without a DESCRIPTION, or one without Package and
 * Version.
 */
export async function readCranFacts(file: File): Promise<CranFacts | null> {
  let bytes: Uint8Array | null = null;
  if (/\.(?:tar\.gz|tgz)$/.test(file.name)) bytes = await readTopEntry(file, 'DESCRIPTION', MAX_DESCRIPTION);
  else if (/\.zip$/.test(file.name)) bytes = await readZipEntry(file, describedBy, MAX_DESCRIPTION);
  return bytes ? descriptionFacts(new TextDecoder('latin1').decode(bytes)) : null;
}

/** The zip's `<pkg>/DESCRIPTION`: the one top directory's, as R CMD INSTALL --build writes a Windows binary. */
function describedBy<T extends { readonly name: string }>(entries: readonly T[]): T | null {
  const found = entries.filter((e) => /^[^/]+\/DESCRIPTION$/.test(e.name));
  return found.length === 1 ? found[0]! : null;
}

/**
 * Package, Version and Built of a DESCRIPTION as R's DCF holds them (R-CRAN-004): a field is `Name: value`, a line that starts with a
 * blank continues it. The three fields are ASCII in every package R builds; the bytes are read as latin1 so that no byte stops the read.
 */
export function descriptionFacts(text: string): CranFacts | null {
  const fields = new Map<string, string>();
  let last = '';
  for (const line of text.split(/\r\n|\r|\n/)) {
    if (/^[ \t]/.test(line) && last !== '') {
      fields.set(last, `${fields.get(last)} ${line.trim()}`.trim());
      continue;
    }
    const m = /^([^:\s][^:]*):(.*)$/.exec(line);
    last = m ? m[1]! : '';
    if (m) fields.set(m[1]!, m[2]!.trim());
  }
  const name = fields.get('Package') ?? '';
  const version = fields.get('Version') ?? '';
  if (!/^[A-Za-z][A-Za-z0-9.]*$/.test(name) || !/^\d+([.-]\d+)+$/.test(version)) return null;
  return { name, version, built: builtOf(fields.get('Built')) };
}

/** The R minor version and the platform of Built, `R 4.6.2; aarch64-apple-darwin20; 2026-12-20 10:11:19 UTC; unix`. */
function builtOf(built: string | undefined): CranFacts['built'] {
  if (!built) return null;
  const [r, platform] = built.split(';').map((p) => p.trim());
  const m = /^R (\d+)\.(\d+)(?:\.\d+)?$/.exec(r ?? '');
  return m ? { minor: `${m[1]}.${m[2]}`, platform: platform ?? '' } : null;
}

/** The name and the version an R 4.6 binary's file name begins with, `<pkg>_<ver>_R_<platform>.tar.xz`; null for another name. */
export function cranFileName(file: string): { readonly name: string; readonly version: string } | null {
  const m = /^([A-Za-z][A-Za-z0-9.]*)_(\d+(?:[.-]\d+)+)(?:_[^/]*)?\.(?:tar\.(?:gz|xz|bz2|zst|zstd)|tgz|zip)$/.exec(file);
  return m ? { name: m[1]!, version: m[2]! } : null;
}

/**
 * The macOS builds R uses for an R version and a platform (Q-CRAN-16), the one CRAN serves first: for R 4.6 and later `sonoma-arm64` for
 * arm64, before `big-sur-arm64`; `big-sur-x86_64` for Intel; all three for a platform the screen does not know.
 */
export function macBuilds(minor: string, platform: string): readonly string[] {
  const arch = platform.split('-')[0] ?? '';
  const [major, sub] = minor.split('.').map(Number);
  const sonoma = (major ?? 0) > 4 || ((major ?? 0) === 4 && (sub ?? 0) >= 6);
  if (arch === 'aarch64' || arch === 'arm64') return sonoma ? ['sonoma-arm64', 'big-sur-arm64'] : ['big-sur-arm64'];
  if (arch === 'x86_64') return ['big-sur-x86_64'];
  return sonoma ? ['sonoma-arm64', 'big-sur-x86_64', 'big-sur-arm64'] : ['big-sur-arm64', 'big-sur-x86_64'];
}

/** Which part of a binary's directory cannot be a path R reads (R-CRAN-002), or null: the R version, the system or the build. */
export function cranTargetProblem(t: CranTarget): 'minor' | 'system' | 'build' | null {
  if (t.kind === 'source') return null;
  if (t.kind !== 'windows' && t.build !== '' && (!/^[a-z0-9][a-z0-9._-]{0,63}$/.test(t.build) || t.build === 'contrib')) return 'build';
  if (t.kind === 'custom' && t.system !== '' && (!/^[a-z][a-z0-9]{0,31}$/.test(t.system) || t.system === 'windows' || t.system === 'macosx')) {
    return 'system';
  }
  if (t.minor !== '' && !/^\d+\.\d+$/.test(t.minor)) return 'minor';
  return null;
}

/**
 * The path R reads the file at (R-CRAN-002): a source package `src/contrib/<pkg>_<ver>.tar.gz`, a Windows binary
 * `bin/windows/contrib/<x.y>/<pkg>_<ver>.zip`, a macOS binary `bin/macosx/<build>/contrib/<x.y>/<pkg>_<ver>.tgz`, an R 4.6 binary of
 * another system `bin/<system>/<build>/contrib/<x.y>/<file>`; null while a part is missing or no part of R's tree.
 */
export function cranPath(t: CranTarget): string | null {
  if (cranTargetProblem(t) !== null) return null;
  const stem = `${t.name}_${t.version}`;
  switch (t.kind) {
    case 'source':
      return `src/contrib/${stem}.tar.gz`;
    case 'windows':
      return t.minor ? `bin/windows/contrib/${t.minor}/${stem}.zip` : null;
    case 'macos':
      return t.minor && t.build ? `bin/macosx/${t.build}/contrib/${t.minor}/${stem}.tgz` : null;
    case 'custom':
      return t.minor && t.build && t.system ? `bin/${t.system}/${t.build}/contrib/${t.minor}/${t.file}` : null;
  }
}
