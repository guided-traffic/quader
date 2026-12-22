import { FormatDescriptor, RepositoryClass } from '../../api/repositories-api';
import type { TableColumn } from '../../shared/ui/data-table';

/**
 * The columns every list of repositories shares (R-UI-292, Q-UI-2339): a project's list, the list of every project, a format's under
 * **Guides**, the search's **Repositories** and a project's at a Bastion. Each list picks the ones it shows; their least widths, their help
 * and which are facts of a compact card are the same wherever a repository is listed.
 *
 * **Repository**: the format's icon, the key and its description; 10 rem least, so the list stays a table as long as its columns fit
 * (Q-UI-2334). Where `prefer` it takes what the others leave (Q-UI-330); where not, it shares the room with the project by content.
 */
export function repositoryKeyColumn(prefer: boolean): TableColumn {
  return { id: 'key', label: $localize`:@@repo.col.repository:Repository`, width: '10rem', prefer };
}

/** **Project**: its mark and its name, 10 rem least; on a compact card a line of its own without its name (Q-UI-2337). */
export function repositoryProjectColumn(): TableColumn {
  return { id: 'project', label: $localize`:@@repo.col.project:Project`, width: '10rem', stackLabel: false };
}

/**
 * **Visibility** (R-UI-020, the owner's rule of 2026-12-02): the level of what the repository holds, its icon and its word, a column of
 * its own after the repository; its help says what each level means for every row. A fact of the compact card (R-UI-292).
 */
export function repositoryVisibilityColumn(): TableColumn {
  return {
    id: 'visibility',
    label: $localize`:@@projects.col.visibility:Visibility`,
    help: $localize`:@@repo.help.visibility:Who can read what the repository holds. Private: the project's members and whom a policy names. Internal: everyone signed in; external users only as members or through a policy. Public: anyone, also without signing in.`,
    // Longer than most of its values in German: it breaks at its translation's soft hyphen (Q-UI-2583).
    wrap: true,
    fact: true,
  };
}

/** **Class**: its icon and its name, as wide as its longest; a fact of the compact card (R-UI-292). */
export function repositoryClassColumn(): TableColumn {
  return {
    id: 'class',
    label: $localize`:@@repo.col.class:Class`,
    help: $localize`:@@repo.help.class:Local repositories hold what you upload, remote repositories fetch and cache from another registry, virtual repositories combine other repositories behind one address.`,
    fact: true,
  };
}

/** The row's actions (**Set up client**, and a menu where the list has one): icon buttons, as wide as they are, no name shown. */
export function repositoryActionsColumn(): TableColumn {
  return { id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true };
}

/**
 * **Set up client** of a row: the quiet icon button `terminal` (R-UI-292), this its tooltip, and `setupClientLabel` its accessible
 * name, which names the row's repository.
 */
export function setupClientTip(): string {
  return $localize`:@@repo.content.tab.setup:Set up client`;
}

export function setupClientLabel(key: string): string {
  return $localize`:@@repo.list.setup-for:Set up client for ${key}:key:`;
}

/** The classes of the repository document (`Repository.class` of the API), in the order a form offers them. */
export const CLASSES: readonly RepositoryClass[] = ['local', 'remote', 'virtual'];

/**
 * What a repository is shown as wherever its class is written (R-UI-033, Q-UI-1203): its class, or `system` for a repository of a
 * format that is system only (`systemOnly` of `GET /api/v1/formats`, R-CLAMAV-001). Such a repository is of the class `local` in the
 * API, but nobody publishes to it: the installation fills it. The catalog's fact decides, never a format's name.
 */
export type ShownClass = RepositoryClass | 'system';

/** The formats of the catalog as far as the shown class needs them. */
type CatalogFacts = readonly Pick<FormatDescriptor, 'name' | 'systemOnly'>[];

/** Whether the catalog marks the format system only; false while the catalog is not known. */
export function isSystemOnly(format: string | null | undefined, formats: CatalogFacts | null | undefined): boolean {
  return !!format && !!formats?.some((f) => f.name === format && f.systemOnly);
}

/** The shown class of a repository (its `class` and `format`), from the catalog's formats; its class while they are not known. */
export function shownClass(r: { readonly class: string; readonly format: string }, formats: CatalogFacts | null | undefined): string {
  return isSystemOnly(r.format, formats) ? 'system' : r.class;
}

/** The formats a person creates repositories of, in the catalog's order: every one that is not system only (Q-UI-1200). */
export function creatableFormats<T extends Pick<FormatDescriptor, 'systemOnly'>>(formats: readonly T[]): readonly T[] {
  return formats.filter((f) => !f.systemOnly);
}

export function classLabel(cls: string): string {
  switch (cls) {
    case 'local':
      return $localize`:@@repo.class.local:Local`;
    case 'remote':
      return $localize`:@@repo.class.remote:Remote`;
    case 'virtual':
      return $localize`:@@repo.class.virtual:Virtual`;
    case 'system':
      return $localize`:@@repo.class.system:System`;
    default:
      return cls;
  }
}

export function classHelp(cls: string): string {
  switch (cls) {
    case 'local':
      return $localize`:@@repo.class.local.help:Holds content that is deployed to Quader.`;
    case 'remote':
      return $localize`:@@repo.class.remote.help:Caches content from an upstream registry.`;
    case 'virtual':
      return $localize`:@@repo.class.virtual.help:Presents several repositories under one address.`;
    case 'system':
      return $localize`:@@repo.class.system.help:Filled by this installation itself, on a schedule; nobody publishes to it.`;
    default:
      return '';
  }
}

/**
 * The warning at a class of a new repository whose class decides whom its clients trust, each saying only its class. Debian (R-DEB-029,
 * Q-DEB-13): a remote passes the archive's signed index, a virtual repository signs with its own key and lists what the archive dropped.
 * apk (R-APK-015, R-APK-018, Q-UI-2367): a remote passes the upstream's signed indexes, so its clients keep the keys their image holds; a
 * virtual repository signs its merged indexes with its own key. Null for every other class and format: only APT and apk refuse an index
 * that no key they trust signed, so no other format's class decides trust.
 */
export function classTrustHint(format: string | null | undefined, cls: string): string | null {
  if (format === 'apk') {
    switch (cls) {
      case 'remote':
        return $localize`:@@repo.class.apk.remote-hint:Clients keep trusting the keys of Alpine or OpenWrt their image already holds; the indexes pass through as the upstream signed them.`;
      case 'virtual':
        return $localize`:@@repo.class.apk.virtual-hint:Clients add this repository's key: it signs the indexes merged from the members.`;
      default:
        return null;
    }
  }
  if (format !== 'deb') return null;
  switch (cls) {
    case 'remote':
      return $localize`:@@repo.class.deb.remote-hint:Clients keep trusting the archive's own keys and see what it lists now; versions the archive dropped are not listed.`;
    case 'virtual':
      return $localize`:@@repo.class.deb.virtual-hint:Clients add this repository's key, and it also lists versions the archive dropped.`;
    default:
      return null;
  }
}

/**
 * The tooltip of a shown class where it stands as a badge or a cell (Q-UI-1203): what a system repository is; nothing for the classes
 * a person creates, which the column's help explains.
 */
export function classTip(cls: string): string {
  return cls === 'system' ? classHelp(cls) : '';
}

/** The icon of a class (a ligature of the icon font) wherever a class is written with its icon: the lists and a repository's header. */
export function classIcon(cls: string): string {
  switch (cls) {
    case 'local':
      return 'storage';
    case 'remote':
      return 'cloud_download';
    case 'system':
      // The icon of the caller System on the usage pages, the installation's own background work (callers.ts, Q-UI-1203); the admin
      // area's `dns` read like Local's `storage` at 20 px.
      return 'settings';
    default:
      return 'layers';
  }
}

/** The values of a list's filter by class: the three classes, and System where the catalog has a system-only format (Q-UI-1203). */
export function classFilterValues(formats: CatalogFacts | null | undefined): readonly ShownClass[] {
  return formats?.some((f) => f.systemOnly) ? [...CLASSES, 'system'] : CLASSES;
}

/**
 * The list request's `class` and `format` for a filter by shown class (Q-UI-1203): `system` is the class `local` of the system-only
 * formats, `local` the class `local` of every other format, so that a reader who filters for Local to find where to publish meets no
 * repository nobody publishes to. A chosen format narrows either. `null` when no repository can match (System with a format that is
 * not system only); the parameters as they are while the catalog is not known.
 */
export function classFilterQuery(
  cls: string | undefined,
  format: string | undefined,
  formats: CatalogFacts | null | undefined,
): { readonly class?: string; readonly format?: string } | null {
  if (cls !== 'local' && cls !== 'system') return { class: cls, format };
  const system = (formats ?? []).filter((f) => f.systemOnly).map((f) => f.name);
  if (cls === 'local' && system.length === 0) return { class: cls, format };
  const pool = (formats ?? []).filter((f) => !!f.systemOnly === (cls === 'system')).map((f) => f.name);
  const chosen = format ? pool.filter((f) => f === format) : pool;
  return chosen.length === 0 ? null : { class: 'local', format: chosen.join(',') };
}
