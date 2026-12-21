import { safeHttpUrl } from '../../features/packages/package-links';
import { PackageDeliveryDecision } from '../../api/packages-api';
import { SignatureOrigin, SignatureVersionReport } from '../../api/signatures-api';
import { DependencyGroup, MetadataLink } from './version-metadata';

/*
 * A VS Code extension's version as its page shows it (formats/vsx.md R-VSX-025): the server's metadata of `kind: vsx-extension` (view.go of
 * the format), read from the extension's facts, the version's rows per target platform and the stored .vsix files. The display name, the
 * publisher with Open VSX's verified mark as the upstream's claim, the categories and the engine stand in the block of the extension; each
 * platform with its date and the signature of its stored .vsix; the extension pack and the dependencies in the one block of dependencies,
 * each with the decision of the remote's delivery rules (R-VSX-021). The extension's UUID and a signature's key ID are details with their
 * copy action, never a name (R-UI-283).
 */

const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const rec = (v: unknown): Record<string, unknown> => (typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const strs = (v: unknown): string[] => list(v).filter((s): s is string => typeof s === 'string' && s !== '');

/** Whether a version's metadata is a VS Code extension's. */
export function isVsxExtension(m: Record<string, unknown>): boolean {
  return m['kind'] === 'vsx-extension';
}

/** The check of a stored .vsix's signature (R-VSX-015): Open VSX's registry signature verified, none listed, or its key not served. */
export type VsxSignature = 'verified' | 'not_signed' | 'key_unavailable' | '';

/** One target platform of the version: its date, whether the upstream marks it a pre-release, and its stored .vsix with the signature. */
export interface VsxPlatform {
  readonly platform: string;
  /** RFC 3339; '' where the upstream named none. */
  readonly published: string;
  readonly preRelease: boolean;
  /** The upstream lists a signature of the platform's .vsix. */
  readonly signatureListed: boolean;
  /** The repository holds the platform's .vsix; a remote's once a client fetched it. */
  readonly stored: boolean;
  readonly signature: VsxSignature;
  readonly keyId: string;
}

/** The extension of a version: what its block shows. */
export interface VsxExtension {
  readonly id: string;
  readonly namespace: string;
  readonly displayName: string;
  readonly namespaceDisplayName: string;
  /** Open VSX's mark that the publisher owns the namespace: the upstream's claim, which Quader does not check. */
  readonly verified: boolean;
  readonly publishedBy: string;
  readonly categories: readonly string[];
  readonly uuid: string;
  /** The VS Code engine the version asks for (`^1.80.0`). */
  readonly engine: string;
  readonly preRelease: boolean;
  readonly platforms: readonly VsxPlatform[];
}

function signatureOf(v: unknown): VsxSignature {
  return v === 'verified' || v === 'not_signed' || v === 'key_unavailable' ? v : '';
}

/** The extension of a version's metadata; null for another format's or a list's row. */
export function vsxExtension(m: Record<string, unknown>): VsxExtension | null {
  if (!isVsxExtension(m)) return null;
  const e = rec(m['extension']);
  const v = rec(m['version']);
  return {
    id: str(e['id']),
    namespace: str(e['namespace']),
    displayName: str(e['displayName']),
    namespaceDisplayName: str(e['namespaceDisplayName']),
    verified: e['verified'] === true,
    publishedBy: str(e['publishedBy']),
    categories: strs(e['categories']),
    uuid: str(e['uuid']),
    engine: str(v['engine']),
    preRelease: v['preRelease'] === true,
    platforms: list(m['platforms'])
      .map(rec)
      .map(
        (p): VsxPlatform => ({
          platform: str(p['platform']),
          published: str(p['published']),
          preRelease: p['preRelease'] === true,
          signatureListed: p['signatureListed'] === true,
          stored: p['stored'] === true,
          signature: signatureOf(p['signature']),
          keyId: str(p['keyId']),
        }),
      )
      .filter((p) => p.platform !== ''),
  };
}

/** A repository's part in a version (R-VSX-034): who uploaded it to a local one, the members a virtual one has it from. */
export interface VsxHolder {
  readonly repository: string;
  readonly origin: SignatureOrigin | null;
  readonly members: readonly string[];
}

/**
 * The holders of a version whose block says something of them: a local repository's upload, and a virtual one's members that hold the
 * version and that the caller may read (R-REPO-019). A remote's copy is the upstream's, which the block's other facts are of.
 */
export function vsxHolders(report: SignatureVersionReport | undefined): VsxHolder[] {
  return (report?.repositories ?? []).flatMap((r): VsxHolder[] => {
    if (r.class === 'local' && r.origin) return [{ repository: r.repository, origin: r.origin, members: [] }];
    if (r.class === 'virtual' && r.members.length > 0) return [{ repository: r.repository, origin: null, members: r.members }];
    return [];
  });
}

/** The extension's addresses (R-VSX-025): its homepage, its source repository and its issue tracker, links where they are http or https. */
export function vsxLinks(m: Record<string, unknown>): MetadataLink[] {
  const e = rec(m['extension']);
  const entries: [string, unknown][] = [
    [$localize`:@@pkg.meta.homepage:Homepage`, e['homepage']],
    [$localize`:@@pkg.meta.source:Source repository`, e['repository']],
    [$localize`:@@pkg.meta.bugs:Issue tracker`, e['bugs']],
  ];
  return entries.flatMap(([label, value]): MetadataLink[] =>
    typeof value === 'string' && value.trim() !== '' ? [{ label, text: value, href: safeHttpUrl(value) }] : [],
  );
}

/** The IDs the version's pack and dependencies name, each once: the names whose decision the page asks a remote holder for. */
export function vsxNamed(m: Record<string, unknown>): string[] {
  if (!isVsxExtension(m)) return [];
  return [...new Set([...strs(m['pack']), ...strs(m['dependencies'])])];
}

/** The word of a remote's decision on an extension (R-VSX-021): delivered, blocked by a rule, or not allowed by the mode. */
export function decisionWord(d: PackageDeliveryDecision): string {
  if (d.delivered) return $localize`:@@vsx.decision.delivered:Delivered`;
  return d.reason === 'blocked' ? $localize`:@@vsx.decision.blocked:Blocked` : $localize`:@@vsx.decision.not-delivered:Not delivered`;
}

/**
 * The extension pack and the dependencies (R-VSX-025), one block of dependencies by the manifest's own words, `extensionPack` and
 * `extensionDependencies`: each extension with the decision of the remote's rules where the page read it, none while it reads or where it
 * has no remote to ask. A version that names neither has no block.
 */
export function vsxDependencies(m: Record<string, unknown>, decisions: ReadonlyMap<string, PackageDeliveryDecision>): DependencyGroup[] {
  if (!isVsxExtension(m)) return [];
  const group = (label: string, ids: string[]): DependencyGroup[] =>
    ids.length === 0
      ? []
      : [
          {
            label,
            text: null,
            entries: ids.map((id) => {
              const d = decisions.get(id);
              return { alternatives: [{ name: id, written: id, qualifiers: '' }], mark: d ? decisionWord(d) : null };
            }),
          },
        ];
  return [...group('extensionPack', strs(m['pack'])), ...group('extensionDependencies', strs(m['dependencies']))];
}
