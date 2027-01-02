import { AuditEvent, AuditGroup } from '../../api/audit-api';
import { filesCommands, repositoryCommands } from '../../core/project-links';
import { NamespaceRule, nameParts, namespaceCommands } from '../../views/packages/namespaces';
import { packageCommands, versionCommands } from '../packages/package-links';
import type { GroupSubject } from './audit-group';
import { pathHashes, storedPathWords } from '../../shared/folder-names';
import { HashFact, digestFact } from '../../shared/ui/hash-details';

/*
 * The target of a row of the audit log, part by part (api-and-ui.md R-UI-037, the owner's word of 2026-12-04): every part of its path
 * that has a page of its own is a link to it, the project, the repository, each level of a package's namespace, the package and its
 * version, a file's folder; a resource of the instance (a user, a group, a service account, a policy, a Bastion) is its name linking to
 * its page. The screen opens every one of them in a new tab, so the audit is not left. What has no page (a blob, a job's run) is text.
 */

/**
 * One part of a target: its text and its page, null where it has none; `sep` is what stands before it ("/", " "); `minor` marks a
 * version or a count, which stands muted beside the name.
 */
export interface TargetPart {
  readonly text: string;
  readonly link: readonly string[] | null;
  readonly sep: string;
  readonly minor?: boolean;
  /** A file's path or an identifier: it breaks anywhere and counts nothing in the log's least width. */
  readonly loose?: boolean;
  /**
   * A group's count ("3 versions", "and 2 more"): muted as a version is, but its words never break inside themselves, so its longest
   * word counts in the log's least width ("3 Versionen" stood as "3 Version" / "en" at 1,024 px in German).
   */
  readonly count?: boolean;
  /** A version, a tag or a digest beside a name: whole where it is short, in its pieces where it is long (`quader-version-text`). */
  readonly version?: boolean;
}

/**
 * A row's target in lines: the repository on the first, the package, the folder or the file in it on the second; or a resource of the
 * instance on one line with its kind under it.
 */
export interface Target {
  readonly lines: readonly (readonly TargetPart[])[];
  readonly kind: string | null;
}

const part = (
  text: string,
  link: readonly string[] | null,
  sep = '',
  minor = false,
  loose = false,
  count = false,
  version = false,
): TargetPart => ({
  text,
  link,
  sep,
  minor,
  loose,
  count,
  version,
});

/** A repository's parts: its project and its key, `<project>/<key>`. */
export function repositoryParts(ref: string): TargetPart[] {
  const at = ref.indexOf('/');
  if (at <= 0) return [part(ref, null)];
  const project = ref.slice(0, at);
  return [part(project, ['/projects', project]), part(ref.slice(at + 1), repositoryCommands(ref), '/')];
}

/**
 * A package's parts in its project: each level of its namespace by the format's rule (`platform` of `platform/release-tools`, `@acme`
 * of `@acme/ui`), then its name; without the format (not read yet, or a repository gone) the name is text.
 */
export function packageParts(project: string, format: string | null, rule: NamespaceRule | null, name: string, sep = '/'): TargetPart[] {
  if (!format) return [part(name, null, sep)];
  return nameParts(rule, name).map((p, i) =>
    part(
      p.text,
      p.namespace ? namespaceCommands(project, format, p.namespace) : packageCommands(project, format, name),
      i === 0 ? sep : (rule?.separator ?? '/'),
    ),
  );
}

/**
 * The target of a row of several events (R-OPS-055, R-OPS-056): the repository, the package (or the folder of files a group names
 * without a package) and, where the group names one version, the version linking to its page; where it names several, their count.
 */
export function groupTarget(
  e: AuditEvent,
  g: AuditGroup,
  format: string | null,
  rule: NamespaceRule | null,
  subject: Pick<GroupSubject, 'reference' | 'count'>,
): Target {
  const reference = subject.reference;
  const repository = e.repository ?? '';
  const project = repository.slice(0, Math.max(0, repository.indexOf('/')));
  const name = g.package ?? g.unit;
  const parts: TargetPart[] = [];
  if (g.package && project) {
    parts.push(...packageParts(project, format, rule, name, ''));
  } else if (repository) {
    parts.push(part(storedPathWords(name, format), filesCommands(repository, name.split('/')), '', false, true));
  } else {
    parts.push(part(name, null));
  }
  if (reference) {
    const single = g.version && g.versions <= 1 && g.units <= 1 && format && g.package && project;
    const link = single ? versionCommands(project, format, g.package!, g.version!) : null;
    parts.push(part(reference, link, ' ', true, false, subject.count, !subject.count));
  }
  return { lines: repository ? [repositoryParts(repository), parts] : [parts], kind: null };
}

/** The page of a service account by its stored name: `<project>/<name>` in its project, else the admin area's (Q-UI-129). */
export function serviceAccountCommands(name: string): string[] {
  const at = name.indexOf('/');
  return at < 0 ? ['/admin/service-accounts', name] : ['/projects', name.slice(0, at), 'service-accounts', name.slice(at + 1)];
}

/**
 * The target of a single event: a repository with its path (the file's page) or its package, else the resource the event is about by
 * its kind, its name linking to its page where the kind has one, its identifier where the event names no name.
 */
export function eventTarget(e: AuditEvent, format: string | null, rule: NamespaceRule | null): Target {
  const { type, id, name } = e.resource;
  if (e.repository) {
    const project = e.repository.slice(0, Math.max(0, e.repository.indexOf('/')));
    // A package's event names the package after the repository (`<project>/<key>/<name>`).
    const pkg = type === 'package' && name?.startsWith(e.repository + '/') ? name.slice(e.repository.length + 1) : null;
    const lines: TargetPart[][] = [repositoryParts(e.repository)];
    if (pkg && project) {
      lines.push(packageParts(project, format, rule, pkg, ''));
    } else if (e.path) {
      lines.push([part(storedPathWords(e.path, format), filesCommands(e.repository, e.path.split('/')), '', false, true)]);
    }
    return { lines, kind: null };
  }
  if (!type) return { lines: [], kind: null };
  const text = name || id || '';
  return { lines: text ? [[part(text, resourceCommands(type, name ?? null), '', false, !name)]] : [], kind: type };
}

/** The page of a resource of the instance by its kind and its name; null for a kind without a page or a resource without a name. */
export function resourceCommands(kind: string, name: string | null): string[] | null {
  if (!name) return kindPage(kind);
  switch (kind) {
    case 'user':
      return ['/admin/users', name];
    case 'group':
      return ['/admin/groups', name];
    case 'service_account':
      return serviceAccountCommands(name);
    case 'project':
      return ['/projects', name];
    case 'repository':
      return name.includes('/') ? repositoryCommands(name) : null;
    case 'permission_policy':
      return ['/admin/permissions', name];
    case 'bastion':
      return ['/admin/bastions', name];
    case 'ci_issuer':
      return ['/admin/ci', name];
    case 'exposure_rule': {
      // `<endpoint>/<rule>`.
      const at = name.indexOf('/');
      return at > 0 ? ['/admin/endpoints', name.slice(0, at), 'rules', name.slice(at + 1)] : null;
    }
    case 'settings':
      return name === 'auth' ? ['/admin/settings/auth'] : ['/admin/settings/general'];
  }
  return kindPage(kind);
}

/** The page a kind's resources are listed on, where a resource's own page is not reached by its name. */
function kindPage(kind: string): string[] | null {
  switch (kind) {
    case 'token':
      return ['/admin/tokens'];
    case 'signature_anchor':
    case 'signature_block':
    case 'signing_identity':
      return ['/admin/settings/signatures'];
    case 'vulnerability_source':
      return ['/admin/advisory-sources'];
    case 'task':
    case 'job':
      return ['/admin/system/jobs'];
    case 'role_binding':
      return ['/admin/roles'];
  }
  return null;
}

/**
 * The hashes an event's path holds, behind the button beside its words (R-UI-283): the digest an image's layer, config or manifest is named
 * by, the commit a model's file lies in, and a Conan file's revisions and package ID; none for a path a person named.
 */
export function auditPathHashes(path: string, format: string | null = null): readonly HashFact[] {
  const last = path.slice(path.lastIndexOf('/') + 1);
  return [...(/^(?:sha256:)?[0-9a-f]{64}$/.test(last) ? [digestFact(last)] : []), ...pathHashes(path, format)];
}
