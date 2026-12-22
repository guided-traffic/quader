import { DestroyRef, Signal, computed, effect, inject, resource, untracked } from '@angular/core';
import type { FormatDescriptor } from '../api/repositories-api';
import { valueOf } from '../shared/paged-resource';
import { typedName } from '../shared/sentence';
import { ReadAgain } from './read-again';
import { wellKnownName } from './upstream-project';

/**
 * The formats wherever a screen shows a format: it shows its name (**OCI (Docker)**, **NuGet**), never its key (`oci`), which stays in
 * addresses and filters (R-UI-006). A view reads it as one of its reads (R-UI-223): the main installation binds the read of
 * `GET /api/v1/formats` (`HttpFormatCatalog` of format-catalog-http.ts, `provideViewReads`), the Bastion's application its own table (R-UI-228).
 */
export abstract class FormatCatalog {
  /** The formats; one request for every caller of a page load. */
  abstract formats(): Promise<readonly FormatDescriptor[]>;
}


/**
 * The name of the format `key()` (its `displayName`), the key itself until the formats are read or for a format the installation
 * does not know. A read that failed is read again with the notice's back-off (R-UI-216): the key used to stand for the name until the
 * page was opened again. Called in an injection context.
 */
export function formatName(key: () => string | null | undefined): Signal<string> {
  const catalog = inject(FormatCatalog);
  const formats = resource({ loader: () => catalog.formats() });
  const again = new ReadAgain(() => formats.reload());
  effect(() => {
    const e = formats.error();
    untracked(() => (e ? again.failed(e) : formats.hasValue() && again.answered()));
  });
  inject(DestroyRef).onDestroy(() => again.answered());
  return computed(() => {
    const k = key() ?? '';
    return (valueOf(formats) ?? []).find((f) => f.name === k)?.displayName ?? k;
  });
}

/**
 * A format's name as the UI shows it (R-UI-272, Q-UI-1639): a name that is words of a language rather than a product's, `generic`,
 * `clamav`, `vsx` and `pub` ("Dart und Flutter (pub)"), in the reader's language; every other format's name is a product's
 * ("npm", "OCI (Docker)", "Debian (APT)") as the server sends it, and a format the server does not name its key.
 */
export function formatDisplayName(name: string, served: string | null | undefined): string {
  switch (name) {
    case 'generic':
      return $localize`:@@format.name.generic:Generic`;
    case 'clamav':
      return $localize`:@@format.name.clamav:ClamAV definitions`;
    case 'vsx':
      return $localize`:@@format.name.vsx:VS Code extensions`;
    case 'pub':
      return $localize`:@@format.name.pub:Dart and Flutter (pub)`;
    default:
      return served ?? name;
  }
}

/**
 * A format's name where it stands before a noun in a title or a sentence ("New npm repository", "npm settings", "The npm packages of
 * the name"): the name itself, but for the formats whose name is a plural, which name the thing in the singular there (formats/vsx.md
 * R-VSX-025, Q-UI-2513): "New VS Code extension repository", "Neues VS Code-Erweiterungs-Repository", and never "VS Code
 * extensions-Einstellungen". A no-break space holds "VS Code" together, so no title breaks inside it. `label` is the name a screen
 * already shows (`formatDisplayName`), kept for every other format. Generic's name is an adjective, which no title puts before a noun
 * this way: its titles are units of their own (`newRepositoryHeading` and the others below, Q-UI-2573).
 */
export function formatModifier(name: string, label: string): string {
  switch (name) {
    case 'vsx':
      return $localize`:@@format.modifier.vsx:VS\u00a0Code extension`;
    case 'clamav':
      return $localize`:@@format.modifier.clamav:ClamAV definition`;
    default:
      return label;
  }
}

/*
 * The titles that name a format (Q-UI-2513, Q-UI-2573), in one place so that format-titles.spec.ts reads every format's in English and
 * German: a format's name stands before the noun (`formatModifier`), Generic's as the adjective it is ("New generic repository",
 * "Neues generisches Repository", never "Neues Generisch-Repository"). `label` is the name the screen shows, `formatDisplayName`'s.
 *
 * A name of several words or with a parenthesis ("Dart und Flutter (pub)", "OCI (Docker)") is no first part of a German compound: it
 * stays as written (Q-UI-1639), so its German title names it after the noun ("Neues Repository für Dart und Flutter (pub)"), by a
 * unit of its own whose English is the same title (Q-UI-2565). A singular of a plural name (`formatModifier`) is a compound already.
 */

/** Whether the name before a noun is the name as shown and holds a space or a parenthesis, so German names it after the noun. */
function nameOfWords(name: string, label: string): boolean {
  return formatModifier(name, label) === label && /[\s()]/.test(label);
}

/** "New npm repository": the title of the creation form. */
export function newRepositoryHeading(name: string, label: string): string {
  if (name === 'generic') return $localize`:@@repo.create.heading.generic:New generic repository`;
  return nameOfWords(name, label)
    ? $localize`:@@repo.create.heading.words:New ${label}:format: repository`
    : $localize`:@@repo.create.heading:New ${formatModifier(name, label)}:format: repository`;
}

/** "New npm repository set" (R-UI-023): the title of a repository set's form. */
export function newSetHeading(name: string, label: string): string {
  if (name === 'generic') return $localize`:@@repo.set.heading.generic:New generic repository set`;
  return nameOfWords(name, label)
    ? $localize`:@@repo.set.heading.words:New ${label}:format: repository set`
    : $localize`:@@repo.set.heading:New ${formatModifier(name, label)}:format: repository set`;
}

/** "npm settings": the heading of the format's own settings, in the creation form and on a repository's page. */
export function formatSettingsHeading(name: string, label: string): string {
  if (name === 'generic') return $localize`:@@repo.settings.format-heading.generic:Generic repository settings`;
  return nameOfWords(name, label)
    ? $localize`:@@repo.settings.format-heading.words:${label}:format: settings`
    : $localize`:@@repo.settings.format-heading:${formatModifier(name, label)}:format: settings`;
}

/** "npm repositories": the title of a format's guide page. */
export function formatRepositoriesHeading(name: string, label: string): string {
  if (name === 'generic') return $localize`:@@guides.format.heading.generic:Generic repositories`;
  return nameOfWords(name, label)
    ? $localize`:@@guides.format.heading.words:${label}:format: repositories`
    : $localize`:@@guides.format.heading:${formatModifier(name, label)}:format: repositories`;
}

/*
 * The sentences of a namespace's page that name its format (R-UI-220, Q-UI-2579): as the titles, a name of several words or with a
 * parenthesis stands after the noun in German ("Die Pakete für OCI (Docker) des Namens …", "… in ein lokales Repository für Ansible
 * Galaxy …"), by a unit of its own whose English is the same sentence; every other name is the first part of the compound.
 */

/** "The npm packages of the name in acme that you may read": the description under a namespace's heading, in a project or across all. */
export function namespaceDescription(name: string, label: string, project: string | null): string {
  const format = formatModifier(name, label);
  if (nameOfWords(name, label)) {
    return project
      ? $localize`:@@ns.description.project.words:The ${format}:format: packages of the name in ${project}:project: that you may read.`
      : $localize`:@@ns.description.all.words:The ${format}:format: packages of the name in every project that you may read.`;
  }
  return project
    ? $localize`:@@ns.description.project:The ${format}:format: packages of the name in ${project}:project: that you may read.`
    : $localize`:@@ns.description.all:The ${format}:format: packages of the name in every project that you may read.`;
}

/**
 * "Whoever may publish into a local npm repository may publish a package whose name starts with @acme/ there. …": the lead of who may
 * publish into the name. `prefix` stands in it as a typed name (`typedName`), which the page shows as code.
 */
export function namespacePublishingIntro(name: string, label: string, prefix: string): string {
  const format = formatModifier(name, label);
  const start = typedName(prefix);
  return nameOfWords(name, label)
    ? $localize`:@@ns.publishing.intro.words:Whoever may publish into a local ${format}:format: repository may publish a package whose name starts with ${start}:prefix: there. Claims decide which repository a virtual repository serves such a name from.`
    : $localize`:@@ns.publishing.intro:Whoever may publish into a local ${format}:format: repository may publish a package whose name starts with ${start}:prefix: there. Claims decide which repository a virtual repository serves such a name from.`;
}

/**
 * The formats with the names the UI shows (R-UI-272): applied where the formats are read, the main installation's
 * `GET /api/v1/formats` and the Bastion's table, so every screen that shows a format's `displayName` shows the UI's words, and every
 * screen that shows an upstream preset (a button of a new remote, a failure that names the registry) its well-known repository's.
 */
export function withFormatWords(formats: readonly FormatDescriptor[]): readonly FormatDescriptor[] {
  return formats.map((f) => ({
    ...f,
    displayName: formatDisplayName(f.name, f.displayName),
    upstreamPresets: f.upstreamPresets.map((p) => ({ ...p, displayName: wellKnownName(p.id, p.displayName) })),
  }));
}
