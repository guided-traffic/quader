import { zipOf } from './zip';

/**
 * R package files for the tests of what the screen reads of them (formats/cran.md R-CRAN-013): a `.tar.gz` or `.tgz` with
 * `<pkg>/DESCRIPTION`, a `.zip` with it, each a few hundred bytes. Bytes, not files of disk.
 */
export function description(name: string, version: string, built?: string): string {
  return `Package: ${name}\nVersion: ${version}\nTitle: Says Hello\nDescription: Says hello\n  to everyone.\nLicense: MIT\n${built ? `Built: ${built}\n` : ''}`;
}

/** A tar entry: a ustar header of 512 bytes and the content padded to the next block. */
function entry(name: string, content: string): Uint8Array {
  const data = new TextEncoder().encode(content);
  const header = new Uint8Array(512);
  const put = (at: number, s: string) => header.set(new TextEncoder().encode(s), at);
  put(0, name);
  put(100, '0000644\0');
  put(124, `${data.length.toString(8).padStart(11, '0')}\0`);
  put(156, '0');
  put(257, 'ustar\0');
  const out = new Uint8Array(512 + Math.ceil(data.length / 512) * 512);
  out.set(header);
  out.set(data, 512);
  return out;
}

/** A gzip tar of `<pkg>/DESCRIPTION` and `<pkg>/R/hello.R`, as R CMD build writes a source package. */
export async function cranTarGz(file: string, desc: string): Promise<File> {
  const top = desc.match(/^Package: (\S+)/m)?.[1] ?? 'pkg';
  const gzip = new CompressionStream('gzip');
  const writer = gzip.writable.getWriter();
  const parts = [entry(`${top}/DESCRIPTION`, desc), entry(`${top}/R/hello.R`, 'hello <- function() "Hello"\n'), new Uint8Array(1024)];
  void Promise.all(parts.map((p) => writer.write(p as Uint8Array<ArrayBuffer>))).then(() => writer.close());
  const out: BlobPart[] = [];
  const reader = gzip.readable.getReader();
  for (let r = await reader.read(); !r.done; r = await reader.read()) out.push(r.value);
  return new File(out, file);
}

/** A zip of `<pkg>/DESCRIPTION`, deflated, as R CMD INSTALL --build writes a Windows binary. */
export async function cranZip(file: string, desc: string): Promise<File> {
  const top = desc.match(/^Package: (\S+)/m)?.[1] ?? 'pkg';
  const zip = await zipOf([{ name: `${top}/DESCRIPTION`, text: desc, deflate: true }, { name: `${top}/R/${top}`, text: 'x' }]);
  return new File([zip], file);
}
