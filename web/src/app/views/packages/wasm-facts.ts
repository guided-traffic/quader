/*
 * A WebAssembly component's or module's facts (formats/oci.md R-OCI-054): what its config of the CNCF layout says, read by the server
 * within bounds and given in `configs` of the version's metadata, which a reader who may not read the config does not get. The block
 * names the world it targets, its platform, author and time, and the interfaces it exports and imports; the kind's word says whether it
 * is a component or a plain module. Pure functions, so the rules are tested without a screen.
 */

/** A component's or module's facts as the page shows them. */
export interface WasmView {
  readonly component: boolean;
  /** The facts as label and value, the empty ones left out. */
  readonly facts: readonly (readonly [string, string])[];
  readonly created: string;
  readonly exports: readonly string[];
  readonly imports: readonly string[];
  /** Interfaces the server left out of the lists (more than it keeps). */
  readonly omitted: number;
}

const text = (v: unknown): string => (typeof v === 'string' ? v.trim() : '');
const record = (v: unknown): Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {};
const texts = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && x.trim() !== '') : []);

/** The word of a WebAssembly version's kind (R-OCI-054, Q-OCI-327): a component where its config names a world or an interface, else a module. */
export function wasmWord(component: boolean): string {
  return component ? $localize`:@@pkg.wasm.kind.component:WebAssembly component` : $localize`:@@pkg.wasm.kind.module:WebAssembly module`;
}

/** The facts of a version whose kind is wasm; null for anything else and for a config the reader may not see or the server did not read. */
export function wasmOf(m: Readonly<Record<string, unknown>>): WasmView | null {
  if (m['kind'] !== 'wasm') return null;
  const digest = typeof m['digest'] === 'string' ? m['digest'] : '';
  const w = record(record(record(m['configs'])[digest])['wasm']);
  if (Object.keys(w).length === 0) return null;
  // The server marks a component by its world or its interfaces: wkg writes `os` wasip2 for a core module too (Q-OCI-327).
  const component = w['component'] === true;
  const platform = [text(w['os']), text(w['architecture'])].filter((s) => s !== '').join(' / ');
  const facts: [string, string][] = [
    [$localize`:@@pkg.wasm.target:World`, text(w['target'])],
    [$localize`:@@pkg.wasm.platform:Platform`, platform],
    [$localize`:@@pkg.wasm.author:Author`, text(w['author'])],
  ];
  const omitted = record(w['omitted'])['other'];
  return {
    component,
    facts: facts.filter((f) => f[1] !== ''),
    created: Number.isNaN(Date.parse(text(w['created']))) ? '' : text(w['created']),
    exports: texts(w['exports']),
    imports: texts(w['imports']),
    omitted: typeof omitted === 'number' && omitted > 0 ? omitted : 0,
  };
}
