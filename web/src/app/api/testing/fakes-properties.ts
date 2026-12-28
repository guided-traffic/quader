import { Injectable, Provider } from '@angular/core';
import { ApiError } from '../problem';
import { ItemProperties, ItemPropertiesReach, LoadedPropertySet, PropertiesApi, PropertiesPatch, PropertySet, PropertySetInput, RepositoryPropertySet } from '../properties-api';

/** The namespaces the fake reserves, as an installation with the six formats does (Q-STOR-620). */
export const FAKE_RESERVED = ['ansible.', 'clamav.', 'deb.', 'npm.', 'nuget.', 'oci.', 'quader.', 'terraform.'];
/** The keys that describe one file of a version, as the Terraform format declares them (Q-UI-2065). */
export const FAKE_FILE_KEYS = ['terraform.arch', 'terraform.h1', 'terraform.os'];

/** A stored set: the CI's facts of a build, a free key and one of a list with a default. */
export function propertySet(over: Partial<PropertySet> = {}): PropertySet {
  return {
    name: 'build',
    description: 'What the CI records about a build.',
    properties: [
      { property: 'build.number', valueType: 'any', defaultValue: null, allowedValues: [] },
      { property: 'qa.status', valueType: 'single', defaultValue: 'pending', allowedValues: ['pending', 'passed', 'failed'] },
      { property: 'targets', valueType: 'multi', defaultValue: null, allowedValues: ['linux', 'darwin', 'windows'] },
    ],
    repositories: ['web-frontend/assets'],
    revision: 2,
    createdAt: '2026-12-01T09:00:00Z',
    updatedAt: '2026-12-06T10:00:00Z',
    ...over,
  };
}

/**
 * The properties in memory, by `<repository>\n<path>`: a read answers the stored keys (`{}` for an unknown item, `404` for a path in
 * `missing`), a change applies the merge patch, a virtual repository in `virtual` answers its member's with `resolvedFrom`. The sets are
 * a list; a replace needs the loaded `ETag`. `failure` makes the next call fail.
 */
@Injectable()
export class FakePropertiesApi extends PropertiesApi {
  readonly items = new Map<string, Record<string, string[]>>();
  /** A virtual repository → the member whose item it serves. */
  readonly virtual = new Map<string, string>();
  readonly missing = new Set<string>();
  /** The installation's sets; a repository has those whose `repositories` name it. */
  sets_: PropertySet[] = [propertySet()];
  /** How many items lie below a folder, by `<repository>\n<path>`; none for a folder not named. */
  readonly below = new Map<string, number>();
  /** The most items one recursive change writes. */
  limit = 100_000;
  failure: ApiError | null = null;
  readonly calls: { op: string; repository?: string; path?: string; body?: unknown; recursive?: boolean }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  async read(repository: string, path: string): Promise<ItemProperties> {
    this.calls.push({ op: 'read', repository, path });
    this.fail();
    const member = this.virtual.get(repository);
    const at = member ?? repository;
    if (this.missing.has(`${at}\n${path}`)) throw new ApiError(404, { code: 'not_found', detail: 'The resource does not exist.' }, null);
    const properties = this.items.get(`${at}\n${path}`) ?? {};
    return { path, properties, reservedPrefixes: FAKE_RESERVED, fileKeys: FAKE_FILE_KEYS, ...(member ? { resolvedFrom: member } : {}) };
  }

  async change(repository: string, path: string, patch: PropertiesPatch, recursive: boolean): Promise<void> {
    this.calls.push({ op: 'change', repository, path, body: patch, recursive });
    this.fail();
    const key = `${repository}\n${path}`;
    const now = { ...(this.items.get(key) ?? {}) };
    for (const [k, v] of Object.entries(patch)) {
      if (v === null || v.length === 0) delete now[k];
      else now[k] = [...v];
    }
    this.items.set(key, now);
  }

  async reach(repository: string, path: string): Promise<ItemPropertiesReach> {
    this.calls.push({ op: 'reach', repository, path });
    this.fail();
    const items = 1 + (this.below.get(`${repository}\n${path}`) ?? 0);
    return { path, items: Math.min(items, this.limit), limit: this.limit, tooMany: items > this.limit };
  }

  /** A repository's own answer: name, description and definitions, as the server gives it. */
  private ofRepository(repository: string): readonly RepositoryPropertySet[] {
    return this.sets_.filter((s) => s.repositories.includes(repository)).map(({ name, description, properties }) => ({ name, description, properties }));
  }

  async repositorySets(repository: string): Promise<readonly RepositoryPropertySet[]> {
    this.calls.push({ op: 'repositorySets', repository });
    this.fail();
    return this.ofRepository(repository);
  }

  async availableSets(repository: string): Promise<readonly RepositoryPropertySet[]> {
    this.calls.push({ op: 'availableSets', repository });
    this.fail();
    return this.sets_.map(({ name, description, properties }) => ({ name, description, properties }));
  }

  async setRepositorySets(repository: string, names: readonly string[]): Promise<readonly RepositoryPropertySet[]> {
    this.calls.push({ op: 'setRepositorySets', repository, body: names });
    this.fail();
    this.sets_ = this.sets_.map((s) => {
      const has = s.repositories.includes(repository);
      const wants = names.includes(s.name);
      if (has === wants) return s;
      const repositories = wants ? [...s.repositories, repository].sort() : s.repositories.filter((r) => r !== repository);
      return { ...s, repositories, revision: s.revision + 1 };
    });
    return this.ofRepository(repository);
  }

  async sets(): Promise<readonly PropertySet[]> {
    this.calls.push({ op: 'sets' });
    this.fail();
    return this.sets_;
  }

  private find(name: string): PropertySet {
    const s = this.sets_.find((x) => x.name === name);
    if (!s) throw new ApiError(404, { code: 'not_found', detail: 'The property set does not exist.' }, null);
    return s;
  }

  async set(name: string): Promise<LoadedPropertySet> {
    this.fail();
    const s = this.find(name);
    return { set: s, etag: `"${s.revision}"` };
  }

  async create(input: PropertySetInput): Promise<LoadedPropertySet> {
    this.calls.push({ op: 'create', body: input });
    this.fail();
    const s = propertySet({ ...input, description: input.description ?? '', repositories: [...(input.repositories ?? [])], revision: 1 });
    this.sets_ = [...this.sets_, s];
    return { set: s, etag: '"1"' };
  }

  async replace(name: string, input: PropertySetInput, etag: string): Promise<LoadedPropertySet> {
    this.calls.push({ op: 'replace', body: input });
    this.fail();
    const old = this.find(name);
    if (etag !== `"${old.revision}"`) throw new ApiError(412, { code: 'precondition_failed', detail: 'The set changed.' }, null);
    const s = { ...old, ...input, name, description: input.description ?? '', repositories: [...(input.repositories ?? [])], revision: old.revision + 1 };
    this.sets_ = this.sets_.map((x) => (x.name === name ? s : x));
    return { set: s, etag: `"${s.revision}"` };
  }

  async remove(name: string): Promise<void> {
    this.calls.push({ op: 'remove', body: name });
    this.fail();
    this.sets_ = this.sets_.filter((x) => x.name !== name);
  }
}

/** The fake of the properties; `provideFakeApis` spreads it. */
export function providePropertiesFakes(): Provider[] {
  return [{ provide: PropertiesApi, useClass: FakePropertiesApi }];
}
