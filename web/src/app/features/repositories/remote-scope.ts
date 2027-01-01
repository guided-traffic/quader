import { Injectable, inject } from '@angular/core';
import { IndexStateApi } from '../../api/index-state-api';
import { collectAll } from '../../api/pagination';
import { RepositoriesApi, Repository, RepositoryClass, isConsumerView, repoRef } from '../../api/repositories-api';
import { upstreamKeyOf } from '../../core/upstream-project';
import { JsonObject } from '../../shared/merge-patch';
import { SettingSchema } from './settings-schema';

/*
 * What a virtual repository serves of its remote members, where the format has a setting that names it: Debian's suites (formats/debian.md
 * R-DEB-025) and RPM's paths (formats/rpm.md R-RPM-019). While the setting is empty, a remote member contributes nothing, so the forms
 * offer the members' names as its value and the repository's page says that it is empty (Q-UI-128540).
 */

/** The fragment of the settings page that opens the format's settings at the field. */
export const FORMAT_FRAGMENT = 'format';

/** The setting of each format that names what of the remote members is served. */
const SCOPE_SETTING: Readonly<Record<string, string>> = { deb: 'suites', rpm: 'paths' };

/** The setting of the format that names what of the remote members is served, or null for a format that serves them whole. */
export function scopeSettingOf(format: string | null | undefined): string | null {
  return SCOPE_SETTING[format ?? ''] ?? null;
}

/** The names the setting holds in a format member (`deb`, `rpm`) of a repository document or of a form. */
export function scopeNames(format: string | null | undefined, member: unknown): readonly string[] {
  const setting = scopeSettingOf(format);
  const value = setting && typeof member === 'object' && member !== null ? (member as JsonObject)[setting] : null;
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : [];
}

/** That nothing of the remote members is served, on the pages of the repository. */
export function scopeEmptyText(format: string): string {
  return format === 'rpm'
    ? $localize`:@@repo.scope.empty-rpm:No path is named in the settings, so nothing from the remote members is served.`
    : $localize`:@@repo.scope.empty-deb:No suite is named in the settings, so nothing from the remote members is served.`;
}

/** The words of the way from that sentence to the setting. */
export function scopeWayText(format: string): string {
  return format === 'rpm' ? $localize`:@@repo.scope.way-rpm:Name the paths` : $localize`:@@repo.scope.way-deb:Name the suites`;
}

/** What the members of a virtual repository offer for the setting. */
export interface MemberScope {
  /** A member, or a member of a virtual member, is a remote repository. */
  readonly remote: boolean;
  /** The names the members have, as values of the setting: those of the local members, those a remote is configured with, those it stores. */
  readonly names: readonly string[];
}

const NO_MEMBERS: MemberScope = { remote: false, names: [] };

/**
 * Reads what the members of a virtual repository have (Q-UI-128540), from what Quader stores: the index state of each member
 * (`GET …/index`: the published suites of a local one, the suites or roots a remote one stores) and a remote Debian repository's suites to
 * mirror. No upstream is asked. A member the caller may not read, or one whose state is not answered, offers nothing.
 *
 * A screen provides it, so what a member answered is kept as long as the screen is open.
 */
@Injectable()
export class RemoteScope {
  private readonly api = inject(RepositoriesApi);
  private readonly index = inject(IndexStateApi);
  private readonly read = new Map<string, Promise<readonly string[]>>();

  /** What the members `keys` of a virtual repository of the project and format have, as values the setting's schema takes. */
  async of(project: string, format: string, keys: readonly string[], schema: SettingSchema | null | undefined): Promise<MemberScope> {
    const setting = scopeSettingOf(format);
    if (setting === null || keys.length === 0) return NO_MEMBERS;
    const classes = await this.classes(project, format);
    const leaves = await this.leaves(project, keys, classes);
    const remotes = leaves.filter((k) => classOf(k, classes) === 'remote');
    if (remotes.length === 0) return NO_MEMBERS;
    // Every index of a local RPM member is served whatever the paths say; a Debian suite of a local member is offered because a remote's is
    // merged into it once the setting names it.
    const locals = format === 'deb' ? leaves.filter((k) => classOf(k, classes) === 'local') : [];
    const held = await Promise.all([...locals, ...remotes].map((k) => this.names(refOf(project, k), format, classOf(k, classes) === 'remote')));
    const allowed = schema?.properties?.[setting];
    const pattern = allowed?.items?.pattern;
    const takes = pattern === undefined ? () => true : (name: string) => new RegExp(pattern).test(name);
    const names = [...new Set(held.flat())].filter((n) => n !== '' && takes(n));
    return { remote: true, names: names.slice(0, allowed?.maxItems ?? names.length) };
  }

  /** Whether a stored virtual repository has a remote member, itself or through a virtual one. */
  async hasRemote(repo: Repository): Promise<boolean> {
    const project = repo.project ?? '';
    const keys = effectiveKeys(repo);
    if (keys.some((k) => upstreamKeyOf(k) !== null)) return true;
    if (keys.length === 0) return false;
    const classes = await this.classes(project, repo.format);
    return keys.some((k) => classOf(k, classes) === 'remote');
  }

  private async classes(project: string, format: string): Promise<ReadonlyMap<string, RepositoryClass>> {
    const all = await collectAll(this.api.list({ project, format }));
    return new Map(all.map((s) => [s.key, s.class] as const));
  }

  /** The local and remote members, each virtual one replaced by its stored expansion. */
  private async leaves(project: string, keys: readonly string[], classes: ReadonlyMap<string, RepositoryClass>): Promise<readonly string[]> {
    const lists = await Promise.all(
      keys.map(async (k) => {
        if (classOf(k, classes) !== 'virtual') return [k];
        try {
          const doc = (await this.api.get(refOf(project, k))).value;
          return isConsumerView(doc) ? [] : effectiveKeys(doc);
        } catch {
          return [];
        }
      }),
    );
    return [...new Set(lists.flat())];
  }

  private names(ref: string, format: string, remote: boolean): Promise<readonly string[]> {
    const known = this.read.get(ref);
    if (known) return known;
    const names = Promise.all([remote && format === 'deb' ? this.configured(ref) : [], this.stored(ref)]).then((l) => l.flat());
    this.read.set(ref, names);
    return names;
  }

  /** The suites a remote Debian repository mirrors. */
  private async configured(ref: string): Promise<readonly string[]> {
    try {
      const doc = (await this.api.get(ref)).value;
      return isConsumerView(doc) ? [] : (doc.deb?.mirror?.suites ?? []);
    } catch {
      return [];
    }
  }

  /** The units of a local repository's own index, or those a remote stores of its upstream's. */
  private async stored(ref: string): Promise<readonly string[]> {
    try {
      const state = await this.index.state(ref);
      return [...state.units, ...(state.upstream ?? [])].map((u) => u.unit);
    } catch {
      return [];
    }
  }
}

function refOf(project: string, key: string): string {
  return upstreamKeyOf(key) !== null ? key : repoRef(project, key);
}

function classOf(key: string, classes: ReadonlyMap<string, RepositoryClass>): RepositoryClass | undefined {
  return upstreamKeyOf(key) !== null ? 'remote' : classes.get(key);
}

/** The local and remote repositories a stored virtual repository is asked for, in order (R-REPO-018). */
function effectiveKeys(repo: Repository): readonly string[] {
  return (repo.virtual?.effectiveMembers ?? []).map((m) => m.key);
}
