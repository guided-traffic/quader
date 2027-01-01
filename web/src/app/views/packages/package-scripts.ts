import { DecimalPipe, NgTemplateOutlet } from '@angular/common';
import { Component, computed, inject, input, linkedSignal, resource } from '@angular/core';
import { PackageReads } from '../../api/package-reads';
import { PackageVersionScripts } from '../../api/packages-api';
import { formatSize } from '../../features/packages/format-size';
import { live, refreshResource, slowingWhile } from '../../core/live-refresh';
import { CopyButton } from '../../shared/copy-button';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { Disclosure } from '../../shared/ui/disclosure';
import { Loading } from '../../shared/ui/loading';
import { BidiNote } from './bidi-note';
import { MaskedNote } from './masked-note';
import { ScriptWords } from './script-words';

/** What a long script shows before "Show the whole script": the page stays short, and what it shows is no scroll box (R-UI-215). */
const SCRIPT_LINES = 40;
const SCRIPT_CHARS = 4_000;

/** The program that runs a script unless the package names another. */
const SHELL = '/bin/sh';

/** The beginning of a long script, whole lines first and never half a character; null for one that is shown whole. */
function beginning(text: string): string | null {
  const lines = text.split('\n', SCRIPT_LINES + 1);
  // A line feed at the end closes the last line and begins no other.
  const long = lines.length > SCRIPT_LINES && lines.slice(0, SCRIPT_LINES).join('\n').length + 1 < text.length;
  if (!long && text.length <= SCRIPT_CHARS) return null;
  return lines
    .slice(0, SCRIPT_LINES)
    .join('\n')
    .slice(0, SCRIPT_CHARS)
    .replace(/[\uD800-\uDBFF]$/, '');
}

/** Which scripts are read: a version's, of its first package file until the person picks one (`file` with its `repository`). */
interface Wanted {
  readonly id: string;
  readonly version: string;
  readonly file?: string;
  readonly repository?: string;
}

/**
 * The scripts a version's package file carries (R-UI-221), which run on the machine that installs the package or builds with it: one
 * closed row per script, opened its text as plain text with a copy action. The text is the package's bytes in their order; what the
 * reader left out of it is said, and so is a mark in it (MaskedNote). A script Quader keeps no text of is named with the reason. A
 * version with several package files offers each by its label; where the reader holds the scripts of one file alone (a Bastion) that
 * file is named. What a format alone can say of its scripts are its `words` (script-words.ts).
 */
@Component({
  selector: 'quader-package-scripts',
  imports: [BidiNote, CopyButton, DecimalPipe, Disclosure, ErrorNotice, Loading, MaskedNote, NgTemplateOutlet],
  templateUrl: './package-scripts.html',
  styleUrl: './package-scripts.scss',
})
export class PackageScripts {
  private readonly api = inject(PackageReads);

  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  readonly words = input.required<ScriptWords>();
  /** The names over every file of the version, null while they are not known; with an empty list nothing is read. */
  readonly names = input<readonly string[] | null>(null);
  /** The rows are in sight: the texts are read once they are, and kept. */
  readonly active = input(true);

  private readonly key = computed(() => `${this.packageId()}\n${this.version()}`);
  private readonly seen = linkedSignal<{ key: string; active: boolean }, boolean>({
    source: () => ({ key: this.key(), active: this.active() }),
    computation: (now, before) => now.active || (before?.source.key === now.key && before.value),
  });
  /** The file the person picked, null for the version's first; another version starts at its first. */
  private readonly picked = linkedSignal<string, { file: string; repository: string } | null>({ source: this.key, computation: () => null });
  private readonly read = (w: Wanted): Promise<PackageVersionScripts | null> =>
    this.api.scripts(w.id, w.version, w.file === undefined ? {} : { file: w.file, repository: w.repository });
  private readonly wanted = computed<Wanted | undefined>(
    () => (this.seen() && this.names()?.length !== 0 ? { id: this.packageId(), version: this.version(), ...this.picked() } : undefined),
    { equal: (a, b) => a?.id === b?.id && a?.version === b?.version && a?.file === b?.file && a?.repository === b?.repository },
  );
  private readonly answer = resource({ params: () => this.wanted(), loader: ({ params }) => this.read(params) });
  protected readonly failure = failureOf(this.answer);
  /** The scripts of the file shown, never those of the one before it while they load. */
  protected readonly scripts = computed(() => valueOf(this.answer) ?? null);
  /** A Bastion's catalogue left the scripts out. */
  protected readonly omitted = computed(() => valueOf(this.answer) === null);
  /** The version's first answer, kept while another file loads: it names the files and the one it is about. */
  private readonly first = linkedSignal<{ key: string; answer: PackageVersionScripts | null }, PackageVersionScripts | null>({
    source: () => ({ key: this.key(), answer: this.scripts() }),
    computation: (now, before) => (before?.source.key === now.key ? before.value : null) ?? now.answer,
  });
  protected readonly files = computed(() => this.first()?.files ?? []);
  /** Whether the scripts of every file can be read, so that the person picks one. */
  protected readonly choice = this.api.filesOfEveryArchitecture;
  protected readonly file = computed(() => this.picked()?.file ?? this.first()?.file ?? '');
  protected readonly label = computed(() => this.files().find((f) => f.path === this.file())?.label ?? '');
  /** The long scripts the person opened whole, by their place in the file; another file starts folded. */
  private readonly whole = linkedSignal<string, ReadonlySet<string>>({ source: this.file, computation: () => new Set() });

  protected readonly rows = computed(() => {
    const words = this.words();
    return (this.scripts()?.items ?? []).map((script, i) => {
      const text = script.text ?? '';
      const begin = beginning(text);
      const key = `${this.key()}\n${this.file()}\n${i} ${script.name}`;
      const open = this.whole().has(key);
      const alone = script.kind === 'text' && text === '' ? script.interpreter : '';
      return {
        key,
        script,
        text,
        when: words.when(script.name),
        // The shell is what a reader expects; a program without a text is said in the text's place.
        runner: alone !== '' || script.interpreter === SHELL ? '' : script.interpreter,
        alone,
        long: begin !== null,
        open,
        shown: begin === null || open ? text : begin,
        copy: $localize`:@@pkg.scripts.copy:Copy ${script.name}:script:`,
      };
    });
  });
  protected readonly size = formatSize;

  constructor() {
    // A file or a text that is not read yet is read again until it is (R-UI-213).
    const pending = computed(() => this.scripts()?.state === 'pending' || !!this.scripts()?.items.some((s) => s.kind === 'pending'));
    live({
      reload: async () => {
        const w = this.wanted();
        if (w) await refreshResource(this.answer, () => this.read(w));
      },
      every: slowingWhile(pending),
      when: pending,
    });
  }

  protected onFile(file: string): void {
    this.picked.set({ file, repository: this.first()?.repository ?? '' });
  }

  protected toggle(key: string): void {
    const next = new Set(this.whole());
    if (!next.delete(key)) next.add(key);
    this.whole.set(next);
  }
}
