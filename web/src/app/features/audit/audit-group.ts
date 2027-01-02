import { AuditAct, AuditEvent, AuditGroup } from '../../api/audit-api';
import { formatSize } from '../packages/format-size';
import { elapsedText } from '../../shared/duration-text';
import { VersionWords, isDigest, versionWords } from '../../shared/upstream-downloads/download-subject';
import { MODEL_FORMAT } from '../../views/packages/model-commit';

/*
 * The words of a row of several events in the audit log (api-and-ui.md R-UI-037, operations-and-observability.md R-OPS-055, R-OPS-056):
 * what a person did (a download, a push, a publish, a delete), the unit it did it to, named as the top bar's downloads name it
 * (R-UI-211), its items and their bytes, and how long it took.
 */

/** The act a row names, in the words of the row's action (R-OPS-056): one word of what the person did, the unit beside it. */
export function actLabel(act: AuditAct): string {
  switch (act) {
    case 'download':
      return $localize`:@@audit.act.download:Downloaded`;
    case 'datakeys':
      return $localize`:@@audit.act.datakeys:Data keys handed`;
    case 'push':
      return $localize`:@@audit.act.push:Pushed`;
    case 'publish':
      return $localize`:@@audit.act.publish:Published`;
    case 'upload':
      return $localize`:@@audit.act.upload:Uploaded`;
    case 'delete':
      return $localize`:@@audit.act.delete:Deleted`;
    case 'writes':
      return $localize`:@@audit.act.writes:Writes allowed`;
    case 'reads':
      return $localize`:@@audit.act.reads:Reads allowed`;
  }
}

/**
 * A group's subject: its name, the reference muted beside it, whether that reference is words ("3 versions", "and 2 more", "by digest",
 * "Commit") rather than a version, and both in one line for a title.
 */
export interface GroupSubject {
  readonly name: string;
  readonly reference: string;
  readonly count: boolean;
  readonly title: string;
}

/**
 * A version of an event in the words of the row (R-UI-283): a model's commit "Commit", an image's tag that is a commit "Commit tag", each
 * with the hash it is written as; every other version as it is written. Without the `format`, which is not read yet or belongs to a
 * repository that is gone, a whole commit hash is a commit's.
 */
export function auditVersion(version: string, format: string | null): VersionWords {
  if (isDigest(version)) return { text: version, hash: null };
  return versionWords(format ?? (/^[0-9a-f]{40}$/.test(version) ? MODEL_FORMAT : ''), { version });
}

/**
 * What a group's row names: the package and its version or tag, muted beside it; several versions by their number (a delete of a
 * package of five versions); an image pulled by its digest, which names no tag, as pulled "by digest", its digest a detail of its items
 * (R-OPS-055, R-UI-283); a commit in the words of {@link auditVersion}, its hash a detail of the items too; the unit alone where the
 * events name no package (a folder of files); a run's removals of several units by the first and the number of the others (R-OPS-056).
 */
export function groupSubject(g: AuditGroup, format: string | null = null): GroupSubject {
  const name = g.package ?? g.unit;
  if (g.units > 1) {
    const reference = $localize`:@@audit.group.units:and ${g.units - 1}:count:\u00a0more`;
    return { name, reference, count: true, title: `${name} ${reference}` };
  }
  if (g.versions > 1) {
    const reference = $localize`:@@audit.group.versions:${g.versions}:count:\u00a0versions`;
    return { name, reference, count: true, title: `${name} ${reference}` };
  }
  if (g.version && !isDigest(g.version)) {
    const { text, hash } = auditVersion(g.version, format);
    return { name, reference: text, count: hash !== null, title: `${name} ${text}` };
  }
  // An image pulled by its digest names no tag: "by digest", the digest itself a detail of the row's items (R-UI-283), whether the
  // events carry it as the version or name no version at all.
  const first = g.first[0]?.sha256;
  if (g.package && (g.version || first)) {
    const reference = $localize`:@@audit.group.by-digest:by digest`;
    return { name, reference, count: true, title: `${name} ${reference}` };
  }
  return { name, reference: '', count: false, title: name };
}

/** The seconds from a group's first item to its last; 0 for a group of one item. */
export function groupSeconds(e: Pick<AuditEvent, 'occurredAt'>, g: Pick<AuditGroup, 'lastAt'>): number {
  return Math.max(0, (Date.parse(g.lastAt) - Date.parse(e.occurredAt)) / 1000);
}

/** The time a group took from its first item to its last (`12 s`, `< 1 s`), or null for a group of one item. */
export function groupTook(e: Pick<AuditEvent, 'occurredAt'>, g: AuditGroup): string | null {
  return g.items > 1 ? elapsedText(groupSeconds(e, g)) : null;
}

/** The bytes of a group's files (`48.1 MiB`), null where a file carries no size or the group holds none. */
export function groupSize(g: Pick<AuditGroup, 'size'>): string | null {
  return g.size === null ? null : formatSize(g.size);
}

/** The actions whose event is one file with its bytes; the other items of an act name a version, a manifest or a decision. */
const FILE_ACTIONS: readonly string[] = ['artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'artifact.deleted'];

/** Whether an item of a group is a file (its path and digest are the file's) rather than the event of a version or a decision. */
export function isFileItem(action: string): boolean {
  return FILE_ACTIONS.includes(action);
}
