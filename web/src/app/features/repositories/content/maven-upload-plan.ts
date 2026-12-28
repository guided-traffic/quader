import { UPLOAD_LIMIT_BYTES } from '../../../api/files-api';

/*
 * What Maven's screen upload sends where (formats/maven.md R-MVN-006, Q-MVN-50): the coordinates read from the POM as the server reads them
 * (R-MVN-007: the parent's group ID and version applied, `${…}` resolved from the POM alone, the same bounds), and each chosen file's path
 * of the Maven 2 layout (R-MVN-003). The server runs every check again; this reading only addresses the files and says before the upload
 * what cannot be sent.
 */

/** A POM's coordinates, resolved. */
export interface MavenCoordinates {
  readonly groupId: string;
  readonly artifactId: string;
  readonly version: string;
}

/** What the POM gave: its coordinates, or the sentence that says why they cannot be read. */
export type PomRead = { readonly ok: true; readonly coordinates: MavenCoordinates } | { readonly ok: false; readonly reason: string };

/** A file of the upload: sent to `path`, or not sent with the sentence that says why. */
export interface PlannedFile {
  readonly file: File;
  /** The path of the layout below the repository; empty for a file that is not sent. */
  readonly path: string;
  readonly pom: boolean;
  /** Why the file is not sent; empty for one that is. */
  readonly skipped: string;
}

/** The upload of one version: the POM's coordinates and the files in the order they go (the POM first), or why nothing goes. */
export type MavenPlan =
  | { readonly ok: true; readonly coordinates: MavenCoordinates; readonly files: readonly PlannedFile[] }
  | { readonly ok: false; readonly reason: string };

/** The server's bounds of a POM (R-ARCH-028's document bound) and of its `${…}` resolution (`pom.Max*` of internal/formats/maven/pom). */
export const POM_LIMIT_BYTES = 1024 * 1024;
const MAX_STEPS = 1000;
const MAX_DEPTH = 32;
const MAX_RESOLVED = 4096;

const CHECKSUM = /\.(sha1|md5|sha256|sha512)$/;
const FILE_NAME = /^[A-Za-z0-9._+-]{1,255}$/;
const GROUP_SEGMENT = /^[A-Za-z0-9_-]{1,255}$/;
const ARTIFACT = /^[A-Za-z0-9._-]{1,255}$/;
const VERSION = /^[A-Za-z0-9._+-]{1,128}$/;
const IDENTITY = ['groupId', 'artifactId', 'version'] as const;

/** A file the dialog takes as the version's POM: `<name>.pom` as the layout names it, or `pom.xml` as a project holds it. */
export function isPom(name: string): boolean {
  return name === 'pom.xml' || name.endsWith('.pom');
}

/** The path of a coordinates' version folder: the group's dots as slashes, then the artifact and the version. */
export function versionFolder(c: MavenCoordinates): string {
  return `${c.groupId.split('.').join('/')}/${c.artifactId}/${c.version}`;
}

/** Reads the POM's coordinates from its bytes: at most 1 MiB, declared UTF-8, ISO-8859-1 or US-ASCII (Q-MVN-26). */
export async function readPom(file: Blob): Promise<PomRead> {
  if (file.size > POM_LIMIT_BYTES) return refuse($localize`:@@maven.upload.pom.large:The POM is larger than 1\u00a0MiB.`);
  const bytes = new Uint8Array(await file.arrayBuffer());
  const declared = /^(?:\u00ef\u00bb\u00bf)?<\?xml[^>]*encoding\s*=\s*["']([^"']+)["']/.exec(new TextDecoder('latin1').decode(bytes.subarray(0, 200)))?.[1];
  const encoding = (declared ?? 'UTF-8').toUpperCase();
  if (!['UTF-8', 'UTF8', 'ISO-8859-1', 'US-ASCII'].includes(encoding)) {
    return refuse($localize`:@@maven.upload.pom.encoding:The POM is declared ${declared}:encoding:. Quader reads a POM in UTF-8, ISO-8859-1 or US-ASCII.`);
  }
  return coordinatesOf(new TextDecoder(encoding === 'ISO-8859-1' ? 'latin1' : 'utf-8').decode(bytes));
}

/** The coordinates of a POM's text, as R-MVN-007 reads them; a POM that names them twice, misses one or cannot resolve one is refused. */
export function coordinatesOf(xml: string): PomRead {
  const doc = new DOMParser().parseFromString(xml, 'application/xml');
  if (doc.doctype !== null) return refuse($localize`:@@maven.upload.pom.doctype:The POM declares a document type, which Quader does not read.`);
  const root = doc.documentElement;
  if (doc.getElementsByTagName('parsererror').length > 0 || root?.localName !== 'project') {
    return refuse($localize`:@@maven.upload.pom.unreadable:The file is not the XML of a Maven project.`);
  }
  const own = fields(root);
  if ('twice' in own) return refuse($localize`:@@maven.upload.pom.twice:The POM names its ${own.twice}:element: twice.`);
  const parentElement = children(root, 'parent');
  if (parentElement.length > 1) return refuse($localize`:@@maven.upload.pom.twice:The POM names its ${'parent'}:element: twice.`);
  const parent = parentElement[0] ? fields(parentElement[0]) : {};
  if ('twice' in parent) return refuse($localize`:@@maven.upload.pom.twice:The POM names its ${`parent ${parent.twice}`}:element: twice.`);
  const properties: Record<string, string> = Object.create(null) as Record<string, string>;
  for (const block of children(root, 'properties')) {
    for (const p of Array.from(block.children)) properties[p.localName] = javaTrim(p.textContent ?? '');
  }
  const raw = {
    groupId: own.groupId || parent.groupId || '',
    artifactId: own.artifactId ?? '',
    version: own.version || parent.version || '',
  };
  const builtin: Record<string, string> = {
    'project.groupId': raw.groupId,
    'project.artifactId': raw.artifactId,
    'project.version': raw.version,
    'project.parent.groupId': parent.groupId ?? '',
    'project.parent.artifactId': parent.artifactId ?? '',
    'project.parent.version': parent.version ?? '',
  };
  const resolved: Record<string, string> = {};
  for (const name of IDENTITY) {
    if (raw[name] === '') {
      return refuse(
        name === 'artifactId'
          ? $localize`:@@maven.upload.pom.no-artifact:The POM names no artifactId.`
          : $localize`:@@maven.upload.pom.missing:The POM names no ${name}:element:, nor does its parent.`,
      );
    }
    const r = resolve(raw[name], builtin, properties);
    if (typeof r !== 'string') {
      return refuse($localize`:@@maven.upload.pom.property:The POM itself does not resolve the property ${r.unresolved}:property: of its ${name}:element:.`);
    }
    resolved[name] = r;
  }
  const c: MavenCoordinates = { groupId: resolved['groupId']!, artifactId: resolved['artifactId']!, version: resolved['version']! };
  const bad = !c.groupId.split('.').every((s) => GROUP_SEGMENT.test(s))
    ? ['groupId', c.groupId]
    : !ARTIFACT.test(c.artifactId) || c.artifactId === '.' || c.artifactId === '..'
      ? ['artifactId', c.artifactId]
      : !VERSION.test(c.version) || c.version.endsWith('.')
        ? ['version', c.version]
        : null;
  if (bad) return refuse($localize`:@@maven.upload.pom.invalid:The POM's ${bad[0]}:element: ${bad[1]}:value: is not one a Maven path can hold.`);
  if (c.version.endsWith('-SNAPSHOT')) {
    return refuse(
      $localize`:@@maven.upload.pom.snapshot:${c.version}:version: is a snapshot version. Its builds are numbered by mvn deploy or gradle publish; the screen uploads releases.`,
    );
  }
  return { ok: true, coordinates: c };
}

/**
 * The upload of the chosen files: exactly one POM, read; each other file sent to its version's folder when its name is the artifact's and
 * version's (`<a>-<v>.<ext>`, `<a>-<v>-<classifier>.<ext>`); the POM sent as `<a>-<v>.pom` whatever it is named (a project's `pom.xml`), and
 * a file named after the POM (`pom.xml.asc`) named after its new name. Checksum files and `maven-metadata.xml` are not sent: Quader
 * computes them (R-MVN-010, R-MVN-012), and the deploy only checks or discards them (Q-MVN-52).
 */
export async function planUpload(files: readonly File[]): Promise<MavenPlan> {
  const poms = files.filter((f) => isPom(f.name));
  if (poms.length === 0) return refuse($localize`:@@maven.upload.pom.none:Add the POM: Quader reads the coordinates of every file from it.`);
  if (poms.length > 1) return refuse($localize`:@@maven.upload.pom.several:Several POMs are chosen. Upload one version at a time, with its one POM.`);
  const pom = poms[0]!;
  const read = await readPom(pom);
  if (!read.ok) return read;
  const c = read.coordinates;
  const folder = versionFolder(c);
  const prefix = `${c.artifactId}-${c.version}`;
  const taken = new Set<string>();
  const plan = (file: File): PlannedFile => {
    const name = file === pom ? `${prefix}.pom` : file.name.startsWith(`${pom.name}.`) ? `${prefix}.pom${file.name.slice(pom.name.length)}` : file.name;
    const skip = (skipped: string): PlannedFile => ({ file, path: '', pom: false, skipped });
    if (CHECKSUM.test(name) || name.startsWith('maven-metadata')) {
      return skip($localize`:@@maven.upload.skip.computed:Not sent: Quader computes checksums and maven-metadata.xml itself.`);
    }
    if (file.size > UPLOAD_LIMIT_BYTES) {
      return skip(
        $localize`:@@upload.too-large:Larger than ${Math.floor(UPLOAD_LIMIT_BYTES / 1048576)}:limit:\u00a0MiB. Use a native client or curl for files this large.`,
      );
    }
    if (!name.startsWith(prefix) || !['.', '-'].includes(name.charAt(prefix.length))) {
      return skip($localize`:@@maven.upload.skip.foreign:Not sent: the name does not start with ${prefix}:prefix:, so it is no file of this version.`);
    }
    if (!FILE_NAME.test(name)) return skip($localize`:@@maven.upload.skip.name:Not sent: the name holds characters a Maven path does not take.`);
    if (taken.has(name)) return skip($localize`:@@maven.upload.skip.twice:Not sent: another chosen file has this name.`);
    taken.add(name);
    return { file, path: `${folder}/${name}`, pom: file === pom, skipped: '' };
  };
  // The POM goes first: a POM the server refuses stops the upload before a file of the version is stored (R-MVN-006).
  return { ok: true, coordinates: c, files: [pom, ...files.filter((f) => f !== pom)].map(plan) };
}

function refuse(reason: string): { readonly ok: false; readonly reason: string } {
  return { ok: false, reason };
}

/** The direct children of an element with a local name, whatever their namespace. */
function children(parent: Element, name: string): Element[] {
  return Array.from(parent.children).filter((e) => e.localName === name);
}

/** The identity's elements directly below `parent`, trimmed; `twice` names the first one given more than once (Q-MVN-28). */
function fields(parent: Element): Partial<Record<(typeof IDENTITY)[number], string>> | { readonly twice: string } {
  const out: Partial<Record<(typeof IDENTITY)[number], string>> = {};
  for (const name of IDENTITY) {
    const found = children(parent, name);
    if (found.length > 1) return { twice: name };
    if (found[0]) out[name] = javaTrim(found[0].textContent ?? '');
  }
  return out;
}

/** Java's String.trim, which Maven's reader applies: every character up to U+0020 at both ends. */
function javaTrim(s: string): string {
  let start = 0;
  let end = s.length;
  while (start < end && s.charCodeAt(start) <= 0x20) start++;
  while (end > start && s.charCodeAt(end - 1) <= 0x20) end--;
  return s.slice(start, end);
}

/**
 * Resolves `${name}` as the server's `pom.Resolve` does: `project.*` and `pom.*` from the coordinates, then the POM's own properties, each
 * value resolved in turn; a `${` without its `}` is text. A name it cannot resolve, a cycle or a bound crossed answers that name; a
 * result longer than the bound is left to the check of the coordinates' characters and length.
 */
function resolve(s: string, builtin: Readonly<Record<string, string>>, properties: Readonly<Record<string, string>>): string | { readonly unresolved: string } {
  let out = '';
  let steps = 0;
  const active = new Set<string>();
  const lookup = (name: string): string | undefined => {
    const key = name.startsWith('pom.') ? `project.${name.slice(4)}` : name;
    if (Object.hasOwn(builtin, key) && builtin[key] !== '') return builtin[key];
    return Object.hasOwn(properties, name) ? properties[name] : undefined;
  };
  const expand = (text: string, depth: number, within: string): string | null => {
    let rest = text;
    for (;;) {
      const i = rest.indexOf('${');
      const j = i >= 0 ? rest.indexOf('}', i + 2) : -1;
      out += j < 0 ? rest : rest.slice(0, i);
      if (out.length > MAX_RESOLVED) return within || null;
      if (j < 0) return null;
      const name = rest.slice(i + 2, j);
      rest = rest.slice(j + 1);
      steps++;
      const value = lookup(name);
      if (steps > MAX_STEPS || depth >= MAX_DEPTH || value === undefined || active.has(name)) return name;
      active.add(name);
      const failed = expand(value, depth + 1, name);
      if (failed !== null) return failed;
      active.delete(name);
    }
  };
  const failed = expand(s, 0, '');
  return failed === null ? out : { unresolved: failed };
}
